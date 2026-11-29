package select_program_pool

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// buildCandidates filters the metadata by scope and tier, orders every
// collection by the policy seed, and deduplicates by normalized program text
// hash. The result is the candidate list every selection pass reads.
func buildCandidates(policy iocontracts.SelectionPolicy, metadataRows []iocontracts.ProgramMetadata) ([]iocontracts.ExclusionRow, map[iocontracts.UpstreamCollection][]candidate, error) {
	inScope := map[iocontracts.UpstreamCollection]bool{}
	for _, collection := range policy.Scope.Collections {
		inScope[collection] = true
	}
	inScopeTier := map[iocontracts.Tier]bool{}
	for _, tier := range policy.Scope.Tiers {
		inScopeTier[tier] = true
	}
	exclusions := make([]iocontracts.ExclusionRow, 0)
	byCollection := map[iocontracts.UpstreamCollection][]candidate{}
	for _, metadata := range metadataRows {
		tier, err := deriveTier(metadata.UpstreamSubtree)
		if err != nil {
			return nil, nil, fmt.Errorf("source_id %s: %w", metadata.CADEvolveID, err)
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
			order:    selectionOrder(policy.Seed, metadata.CADEvolveID),
		})
	}
	// Walk the policy's collection order, not the map: duplicate exclusions are
	// emitted inside this loop, and ranging a map permutes them between runs, so
	// the same input produced different part bytes.
	processed := make([]iocontracts.UpstreamCollection, 0, len(policy.Scope.Collections))
	for _, collection := range policy.Scope.Collections {
		if slices.Contains(processed, collection) {
			continue
		}
		processed = append(processed, collection)
		candidates := byCollection[collection]
		if len(candidates) == 0 {
			continue
		}
		sort.SliceStable(candidates, func(left, right int) bool {
			return candidates[left].order < candidates[right].order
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
		sort.SliceStable(unique, func(left, right int) bool {
			return unique[left].order < unique[right].order
		})
		byCollection[collection] = unique
	}
	return exclusions, byCollection, nil
}

// SupplementalInput is one 01b supplemental selection: the current selection
// and the controller's program request.
type SupplementalInput struct {
	MetadataRows           []iocontracts.ProgramMetadata
	Selection              iocontracts.ProgramSelection
	Request                iocontracts.ProgramRequest
	OutputDirectory        string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// SupplementalOutput is the written delta part.
type SupplementalOutput struct {
	PartPath string
	Delta    iocontracts.ProgramSelectionDelta
	Added    int
}

// RunSupplemental appends a ProgramSelectionDelta to the immutable initial
// selection. Extend continues the existing deterministic hash order; a
// program-floor request promotes reserve rows instead of selecting new ones.
func RunSupplemental(ctx context.Context, input SupplementalInput) (SupplementalOutput, error) {
	if err := ctx.Err(); err != nil {
		return SupplementalOutput{}, err
	}
	policy := input.Selection.Policy
	if err := shared.ValidateSelectionPolicy(policy); err != nil {
		return SupplementalOutput{}, err
	}
	requested := input.Request.RequestedProgramCount
	if requested < 1 {
		return SupplementalOutput{}, fmt.Errorf("program request asks for %d programs", requested)
	}
	existing := map[string]bool{}
	familyCount := map[string]int{}
	for _, row := range input.Selection.Rows {
		existing[row.CADEvolveID] = true
		familyCount[row.CadevolveProgramFamilyID]++
	}
	added := make([]iocontracts.ProgramSelectionRow, 0, requested)
	if input.Request.Reason == string(iocontracts.DetailProgramFloorShort) {
		for _, row := range input.Selection.Rows {
			if row.Status != iocontracts.PoolReserve || len(added) >= requested {
				continue
			}
			row.Status = iocontracts.PoolActive
			added = append(added, row)
		}
	} else {
		exclusions, byCollection, err := buildCandidates(policy, input.MetadataRows)
		if err != nil {
			return SupplementalOutput{}, err
		}
		_ = exclusions
		for _, collection := range policy.Scope.Collections {
			for _, item := range byCollection[collection] {
				if len(added) >= requested {
					break
				}
				cadevolveID := item.metadata.CADEvolveID
				if existing[cadevolveID] {
					continue
				}
				family := deriveFamily(item.metadata, item.tier)
				if familyCount[family] >= policy.FamilyCap {
					continue
				}
				existing[cadevolveID] = true
				familyCount[family]++
				added = append(added, selectionRow(item, family, iocontracts.PoolActive))
			}
			if len(added) >= requested {
				break
			}
		}
	}
	deltaID, requestID, err := supplementalIDs(input.Request, input.Selection.Policy.Version)
	if err != nil {
		return SupplementalOutput{}, err
	}
	addedIDs := make([]string, 0, len(added))
	for index := range added {
		added[index].DeltaID = &deltaID
		addedIDs = append(addedIDs, added[index].CADEvolveID)
	}
	delta := iocontracts.ProgramSelectionDelta{
		DeltaID:       deltaID,
		RequestID:     requestID,
		PolicyVersion: input.Selection.Policy.Version,
		AddedIDs:      addedIDs,
		Reason:        input.Request.Reason,
	}
	selection := iocontracts.ProgramSelection{
		Policy:           policy,
		Seed:             policy.Seed,
		ActiveIDs:        addedIDs,
		Rows:             added,
		Deltas:           []iocontracts.ProgramSelectionDelta{delta},
		CollectionCounts: map[string]int{},
		FamilyCounts:     map[string]int{},
	}
	for _, row := range added {
		selection.CollectionCounts[string(row.UpstreamCollection)]++
		selection.FamilyCounts[row.CadevolveProgramFamilyID]++
	}
	partPath := filepath.Join(input.OutputDirectory, selectionPartPath(deltaID))
	if err := shared.WriteParquetPart(partPath, []iocontracts.ProgramSelection{selection}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem01bSelectProgramPool,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          "cadqa-program-selection-v1",
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return SupplementalOutput{}, err
	}
	return SupplementalOutput{PartPath: partPath, Delta: delta, Added: len(added)}, nil
}

// supplementalIDs derive the stable delta and request IDs from the request
// identity, so the same request cannot write two delta parts.
func supplementalIDs(request iocontracts.ProgramRequest, policyVersion int) (string, string, error) {
	identity, err := shared.SHA256Canonical(struct {
		PolicyVersion int                        `json:"policy_version"`
		PlanVersion   int                        `json:"plan_version"`
		QuotaTarget   iocontracts.QuotaTargetRef `json:"quota_target"`
		Reason        string                     `json:"reason"`
	}{
		PolicyVersion: policyVersion,
		PlanVersion:   request.PlanVersion,
		QuotaTarget:   request.QuotaTarget,
		Reason:        request.Reason,
	})
	if err != nil {
		return "", "", err
	}
	short := string(identity)
	if len(short) > 24 {
		short = short[:24]
	}
	return "delta-" + short, "request-" + short, nil
}

// selectionPartPath is the delta part name. The initial selection keeps its
// `initial` name; a delta is named after the stable delta ID.
func selectionPartPath(deltaID string) string {
	return "program-selection-" + strings.TrimPrefix(deltaID, "delta-") + ".parquet"
}
