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
// selection. A program-floor request promotes reserve rows. A target request
// promotes the reserve rows whose metadata-visible constraint matches, then
// extends the selection for the rest; an extend request continues the existing
// deterministic hash order. An unselected candidate is never a reserve.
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
		// The family cap counts active programs only; a family at the cap can
		// still supply reserve rows.
		if row.Status == iocontracts.PoolActive {
			familyCount[row.CadevolveProgramFamilyID]++
		}
	}
	metadataByID := make(map[string]iocontracts.ProgramMetadata, len(input.MetadataRows))
	for _, metadata := range input.MetadataRows {
		metadataByID[metadata.CADEvolveID] = metadata
	}
	added := make([]iocontracts.ProgramSelectionRow, 0, requested)
	if input.Request.Reason == string(iocontracts.DetailProgramFloorShort) {
		added = promoteReserveRows(input.Selection.Rows, requested, nil, metadataByID, familyCount)
	} else {
		if input.Request.Mode == iocontracts.RequestTarget {
			if hasMetadataConstraint(input.Request) {
				added = promoteReserveRows(input.Selection.Rows, requested, &input.Request, metadataByID, familyCount)
			}
		}
		if len(added) < requested {
			extended, err := extendSelection(input, requested-len(added), existing, familyCount)
			if err != nil {
				return SupplementalOutput{}, err
			}
			added = append(added, extended...)
		}
	}
	if len(added) == 0 {
		// An empty delta is an accepted miss, not an empty re-entry: it writes no
		// part, so its part directory and marker stay consistent.
		return SupplementalOutput{Added: 0}, nil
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

// promoteReserveRows marks matching reserve rows active. A nil request promotes
// any reserve row, which is the program-floor case. A target request matches on
// the metadata-visible constraint it names; a row that matches no constraint is
// left for a later request.
func promoteReserveRows(
	rows []iocontracts.ProgramSelectionRow,
	requested int,
	request *iocontracts.ProgramRequest,
	metadataByID map[string]iocontracts.ProgramMetadata,
	familyCount map[string]int,
) []iocontracts.ProgramSelectionRow {
	promoted := make([]iocontracts.ProgramSelectionRow, 0, requested)
	for _, row := range rows {
		if len(promoted) >= requested {
			break
		}
		if row.Status != iocontracts.PoolReserve {
			continue
		}
		if request != nil && !reserveMatches(row, *request, metadataByID) {
			continue
		}
		row.Status = iocontracts.PoolActive
		promoted = append(promoted, row)
		familyCount[row.CadevolveProgramFamilyID]++
	}
	return promoted
}

// reserveMatches reports whether a reserve row satisfies one of the request's
// metadata-visible constraints. A request with no constraint names no target.
func reserveMatches(row iocontracts.ProgramSelectionRow, request iocontracts.ProgramRequest, metadataByID map[string]iocontracts.ProgramMetadata) bool {
	if slices.Contains(request.FamilyConstraints, row.CadevolveProgramFamilyID) {
		return true
	}
	if slices.Contains(request.Collections, string(row.UpstreamCollection)) {
		return true
	}
	if len(request.FeatureTags) == 0 {
		return false
	}
	metadata, ok := metadataByID[row.CADEvolveID]
	if !ok {
		return false
	}
	for _, tag := range metadata.FeatureTags {
		if slices.Contains(request.FeatureTags, tag) {
			return true
		}
	}
	return false
}

// extendSelection continues the per-collection hash order beyond the selected
// set. A target request keeps only candidates that satisfy its metadata-visible
// constraint; an extend request takes the next candidates in order.
func extendSelection(
	input SupplementalInput,
	requested int,
	existing map[string]bool,
	familyCount map[string]int,
) ([]iocontracts.ProgramSelectionRow, error) {
	policy := input.Selection.Policy
	exclusions, byCollection, err := buildCandidates(policy, input.MetadataRows)
	if err != nil {
		return nil, err
	}
	_ = exclusions
	added := make([]iocontracts.ProgramSelectionRow, 0, requested)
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
			if input.Request.Mode == iocontracts.RequestTarget && hasMetadataConstraint(input.Request) && !candidateMatches(item.metadata, family, input.Request) {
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
	return added, nil
}

// candidateMatches reports whether an unselected candidate satisfies one of the
// request's metadata-visible constraints.
func candidateMatches(metadata iocontracts.ProgramMetadata, family string, request iocontracts.ProgramRequest) bool {
	if slices.Contains(request.FamilyConstraints, family) {
		return true
	}
	if slices.Contains(request.Collections, string(metadata.UpstreamCollection)) {
		return true
	}
	for _, tag := range metadata.FeatureTags {
		if slices.Contains(request.FeatureTags, tag) {
			return true
		}
	}
	return false
}

// hasMetadataConstraint reports whether a request names a constraint `01b` can
// check without a graph.
func hasMetadataConstraint(request iocontracts.ProgramRequest) bool {
	return len(request.FamilyConstraints) > 0 || len(request.Collections) > 0 || len(request.FeatureTags) > 0
}

// supplementalIDs derive the stable delta and request IDs from the request
// identity, so the same request cannot write two delta parts. The metadata
// constraints and count are part of the identity: a later request for the same
// quota target but a different family set is a different delta, not an
// overwrite.
func supplementalIDs(request iocontracts.ProgramRequest, policyVersion int) (string, string, error) {
	identity, err := shared.SHA256Canonical(struct {
		PolicyVersion         int                         `json:"policy_version"`
		PlanVersion           int                         `json:"plan_version"`
		QuotaTarget           iocontracts.QuotaTargetRef  `json:"quota_target"`
		Reason                string                      `json:"reason"`
		MissingCapability     iocontracts.QuotaCapability `json:"missing_capability"`
		FamilyConstraints     []string                    `json:"family_constraints"`
		Collections           []string                    `json:"collections"`
		FeatureTags           []iocontracts.FeatureTag    `json:"feature_tags"`
		RequestedProgramCount int                         `json:"requested_program_count"`
	}{
		PolicyVersion:         policyVersion,
		PlanVersion:           request.PlanVersion,
		QuotaTarget:           request.QuotaTarget,
		Reason:                request.Reason,
		MissingCapability:     request.MissingCapability,
		FamilyConstraints:     request.FamilyConstraints,
		Collections:           request.Collections,
		FeatureTags:           request.FeatureTags,
		RequestedProgramCount: request.RequestedProgramCount,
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
