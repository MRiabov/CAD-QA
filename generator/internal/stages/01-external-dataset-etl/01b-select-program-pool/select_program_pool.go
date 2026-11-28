// Package select_program_pool implements 01b select program pool.
package select_program_pool

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Input is one 01b pass.
type Input struct {
	MetadataRows           []iocontracts.ProgramMetadata
	Policy                 iocontracts.SelectionPolicy
	OutputPath             string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// Output is the written selection part.
type Output struct {
	PartPath string
	Active   int
	Reserve  int
	Excluded int
}

type candidate struct {
	metadata iocontracts.ProgramMetadata
	tier     iocontracts.Tier
	order    string
}

var sampleSuffix = regexp.MustCompile(`_[0-9]+$`)
var abcVariantSuffix = regexp.MustCompile(`_trimesh_[0-9]+$`)
var nonAlphanumeric = regexp.MustCompile(`[^a-z0-9]`)

// Run applies the selection policy to the metadata rows.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if err := shared.ValidateSelectionPolicy(input.Policy); err != nil {
		return Output{}, err
	}
	inScope := map[iocontracts.UpstreamCollection]bool{}
	for _, collection := range input.Policy.Scope.Collections {
		inScope[collection] = true
	}
	inScopeTier := map[iocontracts.Tier]bool{}
	for _, tier := range input.Policy.Scope.Tiers {
		inScopeTier[tier] = true
	}

	exclusions := make([]iocontracts.ExclusionRow, 0)
	byCollection := map[iocontracts.UpstreamCollection][]candidate{}
	for _, metadata := range input.MetadataRows {
		tier, err := deriveTier(metadata.UpstreamSubtree)
		if err != nil {
			return Output{}, fmt.Errorf("source_id %s: %w", metadata.CADEvolveID, err)
		}
		if !inScope[metadata.UpstreamCollection] || !inScopeTier[tier] {
			exclusions = append(exclusions, iocontracts.ExclusionRow{
				CADEvolveID:        metadata.CADEvolveID,
				UpstreamCollection: metadata.UpstreamCollection,
				Reason:             iocontracts.ExclusionOutOfScopeTier,
			})
			continue
		}
		byCollection[metadata.UpstreamCollection] = append(byCollection[metadata.UpstreamCollection], candidate{
			metadata: metadata,
			tier:     tier,
			order:    selectionOrder(input.Policy.Seed, metadata.CADEvolveID),
		})
	}

	familyCount := map[string]int{}
	active := make([]iocontracts.ProgramSelectionRow, 0, input.Policy.ActiveCount)
	reserve := make([]iocontracts.ProgramSelectionRow, 0, input.Policy.ReserveCount.Max)
	// Walk the policy's collection order, not the map: duplicate exclusions are
	// emitted inside this loop, and ranging a map permutes them between runs, so
	// the same input produced different part bytes.
	processed := make([]iocontracts.UpstreamCollection, 0, len(input.Policy.Scope.Collections))
	for _, collection := range input.Policy.Scope.Collections {
		if slices.Contains(processed, collection) {
			continue
		}
		processed = append(processed, collection)
		candidates := byCollection[collection]
		if len(candidates) == 0 {
			continue
		}
		slices.SortFunc(candidates, func(left, right candidate) int {
			return strings.Compare(left.order, right.order)
		})
		// Deduplicate by normalized program text hash within one collection. The
		// survivor keeps the position of the hash's first row in `order`, so the
		// hash indexes that row instead of the id: a duplicate then costs one
		// lookup, where searching `unique` for the previous survivor was
		// quadratic in the duplicate count and dominated a full-pool selection.
		survivorIndex := map[string]int{}
		unique := candidates[:0]
		for _, item := range candidates {
			hash := item.metadata.NormalizedSourceCodeHash
			if hash == "" {
				unique = append(unique, item)
				continue
			}
			index, seen := survivorIndex[hash]
			if !seen {
				survivorIndex[hash] = len(unique)
				unique = append(unique, item)
				continue
			}
			kept := unique[index].metadata.CADEvolveID
			if item.metadata.CADEvolveID < kept {
				// This row is the survivor; the earlier one becomes the exclusion.
				exclusions = append(exclusions, iocontracts.ExclusionRow{
					CADEvolveID:        kept,
					UpstreamCollection: collection,
					Reason:             iocontracts.ExclusionDuplicateHash,
				})
				unique[index] = item
				continue
			}
			exclusions = append(exclusions, iocontracts.ExclusionRow{
				CADEvolveID:        item.metadata.CADEvolveID,
				UpstreamCollection: collection,
				Reason:             iocontracts.ExclusionDuplicateHash,
			})
		}
		byCollection[collection] = unique
	}

	// Fill each in-scope collection to its minimum first, then proportionally.
	for _, collection := range input.Policy.Scope.Collections {
		candidates := byCollection[collection]
		taken := 0
		for _, item := range candidates {
			if len(active) >= input.Policy.ActiveCount {
				break
			}
			if taken >= input.Policy.CollectionMinimum {
				break
			}
			family := deriveFamily(item.metadata, item.tier)
			if familyCount[family] >= input.Policy.FamilyCap {
				exclusions = append(exclusions, iocontracts.ExclusionRow{
					CADEvolveID:        item.metadata.CADEvolveID,
					UpstreamCollection: collection,
					Reason:             iocontracts.ExclusionFamilyCap,
				})
				continue
			}
			familyCount[family]++
			taken++
			active = append(active, selectionRow(item, family, iocontracts.PoolActive))
		}
	}
	// Then fill the remaining slots in the same per-collection order.
	for _, item := range allCandidates(byCollection, input.Policy.Scope.Collections) {
		if len(active) >= input.Policy.ActiveCount {
			break
		}
		if containsCADEvolveID(active, item.metadata.CADEvolveID) {
			continue
		}
		family := deriveFamily(item.metadata, item.tier)
		if familyCount[family] >= input.Policy.FamilyCap {
			exclusions = append(exclusions, iocontracts.ExclusionRow{
				CADEvolveID:        item.metadata.CADEvolveID,
				UpstreamCollection: item.metadata.UpstreamCollection,
				Reason:             iocontracts.ExclusionFamilyCap,
			})
			continue
		}
		familyCount[family]++
		active = append(active, selectionRow(item, family, iocontracts.PoolActive))
	}
	// Reserve rows fill after the active set.
	for _, item := range allCandidates(byCollection, input.Policy.Scope.Collections) {
		if len(reserve) >= input.Policy.ReserveCount.Max {
			break
		}
		if containsCADEvolveID(active, item.metadata.CADEvolveID) || containsCADEvolveID(reserve, item.metadata.CADEvolveID) {
			continue
		}
		reserve = append(reserve, selectionRow(item, deriveFamily(item.metadata, item.tier), iocontracts.PoolReserve))
	}
	// Every remaining eligible row is not_selected.
	for _, item := range allCandidates(byCollection, input.Policy.Scope.Collections) {
		if containsCADEvolveID(active, item.metadata.CADEvolveID) || containsCADEvolveID(reserve, item.metadata.CADEvolveID) {
			continue
		}
		exclusions = append(exclusions, iocontracts.ExclusionRow{
			CADEvolveID:        item.metadata.CADEvolveID,
			UpstreamCollection: item.metadata.UpstreamCollection,
			Reason:             iocontracts.ExclusionNotSelected,
		})
	}

	activeIDs := make([]string, 0, len(active))
	for _, row := range active {
		activeIDs = append(activeIDs, row.CADEvolveID)
	}
	reserveIDs := make([]string, 0, len(reserve))
	for _, row := range reserve {
		reserveIDs = append(reserveIDs, row.CADEvolveID)
	}
	collectionCounts := map[string]int{}
	familyCounts := map[string]int{}
	for _, row := range active {
		collectionCounts[string(row.UpstreamCollection)]++
		familyCounts[row.CadevolveProgramFamilyID]++
	}
	selection := iocontracts.ProgramSelection{
		Policy:           input.Policy,
		Seed:             input.Policy.Seed,
		ActiveIDs:        activeIDs,
		ReserveIDs:       reserveIDs,
		Rows:             append(active, reserve...),
		Deltas:           nil,
		Exclusions:       exclusions,
		CollectionCounts: collectionCounts,
		FamilyCounts:     familyCounts,
	}
	if err := shared.WriteParquetPart(input.OutputPath, []iocontracts.ProgramSelection{selection}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem01bSelectProgramPool,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          "cadqa-program-selection-v1",
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return Output{}, err
	}
	return Output{
		PartPath: input.OutputPath,
		Active:   len(active),
		Reserve:  len(reserve),
		Excluded: len(exclusions),
	}, nil
}

func allCandidates(
	byCollection map[iocontracts.UpstreamCollection][]candidate,
	collections []iocontracts.UpstreamCollection,
) []candidate {
	var all []candidate
	for _, collection := range collections {
		all = append(all, byCollection[collection]...)
	}
	return all
}

func selectionRow(item candidate, family string, status iocontracts.ProgramPoolStatus) iocontracts.ProgramSelectionRow {
	return iocontracts.ProgramSelectionRow{
		CADEvolveID:              item.metadata.CADEvolveID,
		Tier:                     item.tier,
		UpstreamCollection:       item.metadata.UpstreamCollection,
		CadevolveProgramFamilyID: family,
		Status:                   status,
	}
}

func containsCADEvolveID(rows []iocontracts.ProgramSelectionRow, cacheID string) bool {
	for _, row := range rows {
		if row.CADEvolveID == cacheID {
			return true
		}
	}
	return false
}

func selectionOrder(seed int64, cacheID string) string {
	digest := sha256.Sum256([]byte(strconv.FormatInt(seed, 10) + cacheID))
	return hex.EncodeToString(digest[:])
}

func deriveTier(subtree string) (iocontracts.Tier, error) {
	switch subtree {
	case "CADEvolve-C":
		return iocontracts.TierC, nil
	case "CADEvolve-P":
		return iocontracts.TierP, nil
	default:
		return "", fmt.Errorf("source_subtree %q is not CADEvolve-C or CADEvolve-P", subtree)
	}
}

// DeriveFamily derives cadevolve_program_family_id from path_family only.
func DeriveFamily(metadata iocontracts.ProgramMetadata, tier iocontracts.Tier) string {
	return deriveFamily(metadata, tier)
}

func deriveFamily(metadata iocontracts.ProgramMetadata, tier iocontracts.Tier) string {
	component := ""
	if metadata.PathFamily != "" {
		parts := strings.Split(metadata.PathFamily, "/")
		component = parts[len(parts)-1]
	}
	component = strings.TrimSuffix(component, ".py")
	if component == "" {
		return "unknown:" + metadata.CADEvolveID
	}
	switch metadata.UpstreamCollection {
	case iocontracts.CollectionCADEvolveCore:
		component = sampleSuffix.ReplaceAllString(component, "")
		component = strings.ToLower(component)
		component = nonAlphanumeric.ReplaceAllString(component, "")
		if component == "" {
			return "unknown:" + metadata.CADEvolveID
		}
		return "cadevolve:" + component
	case iocontracts.CollectionABCC:
		component = abcVariantSuffix.ReplaceAllString(component, "")
		if component == "" {
			return "unknown:" + metadata.CADEvolveID
		}
		return "abc:" + component
	case iocontracts.CollectionShapeNetC:
		return "shapenet:" + component
	default:
		return "unknown:" + metadata.CADEvolveID
	}
}
