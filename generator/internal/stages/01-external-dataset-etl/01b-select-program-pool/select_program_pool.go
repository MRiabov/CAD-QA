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
	exclusions, byCollection, err := buildCandidates(input.Policy, input.MetadataRows)
	if err != nil {
		return Output{}, err
	}

	familyCount := map[string]int{}
	active := make([]iocontracts.ProgramSelectionRow, 0, input.Policy.ActiveCount)
	reserve := make([]iocontracts.ProgramSelectionRow, 0, input.Policy.ReserveCount.Max)
	// The policy fills in four passes with a fixed precedence: tag minima, then
	// collection minima, then a proportional split of the remaining seats, then
	// the reserve. The hard cap holds at every pass; a lower-priority target never
	// pushes the active set past it.
	chosen := make(map[string]bool, input.Policy.ActiveCount)
	activeTags := make(map[string][]iocontracts.FeatureTag, input.Policy.ActiveCount)
	familyOf := func(item candidate) string { return deriveFamily(item.metadata, item.tier) }
	addActive := func(item candidate) bool {
		cadevolveID := item.metadata.CADEvolveID
		if chosen[cadevolveID] || len(active) >= input.Policy.ActiveCount {
			return false
		}
		family := familyOf(item)
		if familyCount[family] >= input.Policy.FamilyCap {
			exclusions = append(exclusions, iocontracts.ExclusionRow{
				CADEvolveID:        cadevolveID,
				UpstreamCollection: item.metadata.UpstreamCollection,
				Reason:             iocontracts.ExclusionFamilyCap,
			})
			return false
		}
		familyCount[family]++
		chosen[cadevolveID] = true
		activeTags[cadevolveID] = item.metadata.FeatureTags
		active = append(active, selectionRow(item, family, iocontracts.PoolActive))
		return true
	}
	// The required programs are the coverage fixture set: select them before
	// every other pass, so the run's 02c output always holds the graphs the
	// support table is an observation over. A required program counts toward
	// active_count and the family cap like any other row; a policy that cannot
	// seat one is an input error, not a silent exclusion.
	byID := make(map[string]candidate, len(input.Policy.RequiredIDs))
	for _, collection := range input.Policy.Scope.Collections {
		for _, item := range byCollection[collection] {
			byID[item.metadata.CADEvolveID] = item
		}
	}
	for _, cadevolveID := range input.Policy.RequiredIDs {
		item, ok := byID[cadevolveID]
		if !ok {
			return Output{}, fmt.Errorf("required program %s is not in scope or was excluded as a duplicate", cadevolveID)
		}
		if !addActive(item) {
			return Output{}, fmt.Errorf("required program %s does not fit the active count or the family cap", cadevolveID)
		}
	}
	activeIn := func(collection iocontracts.UpstreamCollection) int {
		count := 0
		for _, item := range byCollection[collection] {
			if chosen[item.metadata.CADEvolveID] {
				count++
			}
		}
		return count
	}
	activeWithTag := func(tag iocontracts.FeatureTag) int {
		count := 0
		for _, tags := range activeTags {
			if slices.Contains(tags, tag) {
				count++
			}
		}
		return count
	}

	// The tag minima pass reserves seats for every declared tag. A program may
	// count toward several tags, so an already-selected program counts before
	// any new row is taken.
	for _, tag := range input.Policy.TagList {
		taken := activeWithTag(tag)
		for _, collection := range input.Policy.Scope.Collections {
			for _, item := range byCollection[collection] {
				if taken >= input.Policy.FeatureTagMinimum || len(active) >= input.Policy.ActiveCount {
					break
				}
				if chosen[item.metadata.CADEvolveID] || !slices.Contains(item.metadata.FeatureTags, tag) {
					continue
				}
				if addActive(item) {
					taken++
				}
			}
		}
	}
	// The collection minimum pass fills each collection to its declared minimum.
	for _, collection := range input.Policy.Scope.Collections {
		have := activeIn(collection)
		for _, item := range byCollection[collection] {
			if have >= input.Policy.CollectionMinimum || len(active) >= input.Policy.ActiveCount {
				break
			}
			if chosen[item.metadata.CADEvolveID] {
				continue
			}
			if addActive(item) {
				have++
			}
		}
	}
	// The remaining seats split by collection size; a quota that cannot be filled
	// spills to the other collections in policy order.
	remaining := input.Policy.ActiveCount - len(active)
	if remaining > 0 {
		weights := make([]int, len(input.Policy.Scope.Collections))
		for index, collection := range input.Policy.Scope.Collections {
			weights[index] = len(byCollection[collection])
		}
		quotas := proportionalQuotas(weights, remaining)
		for index, collection := range input.Policy.Scope.Collections {
			taken := 0
			for _, item := range byCollection[collection] {
				if taken >= quotas[index] || len(active) >= input.Policy.ActiveCount {
					break
				}
				if chosen[item.metadata.CADEvolveID] {
					continue
				}
				if addActive(item) {
					taken++
				}
			}
		}
		for _, item := range allCandidates(byCollection, input.Policy.Scope.Collections) {
			if len(active) >= input.Policy.ActiveCount {
				break
			}
			if chosen[item.metadata.CADEvolveID] {
				continue
			}
			addActive(item)
		}
	}
	// Reserve rows fill after the active set.
	reserveChosen := make(map[string]bool, input.Policy.ReserveCount.Max)
	for _, item := range allCandidates(byCollection, input.Policy.Scope.Collections) {
		if len(reserve) >= input.Policy.ReserveCount.Max {
			break
		}
		cadevolveID := item.metadata.CADEvolveID
		if chosen[cadevolveID] || reserveChosen[cadevolveID] {
			continue
		}
		reserveChosen[cadevolveID] = true
		reserve = append(reserve, selectionRow(item, familyOf(item), iocontracts.PoolReserve))
	}
	// Every remaining eligible row is not_selected.
	for _, item := range allCandidates(byCollection, input.Policy.Scope.Collections) {
		if chosen[item.metadata.CADEvolveID] || reserveChosen[item.metadata.CADEvolveID] {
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

// proportionalQuotas splits slots across weights by largest remainder. A quota
// never exceeds its weight: a collection cannot lend seats it does not have.
func proportionalQuotas(weights []int, slots int) []int {
	quotas := make([]int, len(weights))
	total := 0
	for _, weight := range weights {
		total += weight
	}
	if total == 0 || slots <= 0 {
		return quotas
	}
	remainders := make([]int64, len(weights))
	used := 0
	for index, weight := range weights {
		product := int64(slots) * int64(weight)
		quotas[index] = int(product / int64(total))
		used += quotas[index]
		remainders[index] = product % int64(total)
	}
	for used < slots {
		best := -1
		for index := range weights {
			if quotas[index] >= weights[index] {
				continue
			}
			if best == -1 || remainders[index] > remainders[best] {
				best = index
			}
		}
		if best == -1 {
			break
		}
		quotas[best]++
		used++
		remainders[best] = -1
	}
	return quotas
}
