// Package write_external_dataset_manifest implements 01e.
package write_external_dataset_manifest

import (
	"context"
	"fmt"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Input is one 01e pass.
type Input struct {
	Selection              iocontracts.ProgramSelection
	Normalized             []iocontracts.NormalizedProgram
	Failures               []shared.FailureRecord
	CacheRevision          string
	CacheURI               string
	CacheSchema            string
	NormalizationVersion   string
	OutputPath             string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// Output is the written manifest.
type Output struct {
	Path   string
	Status iocontracts.ManifestStatus
	Hash   iocontracts.Sha256
}

// Run writes the external dataset manifest. It is small control metadata, so
// it is JSON.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	exclusions := map[iocontracts.ExclusionReason]int{}
	for _, row := range input.Selection.Exclusions {
		exclusions[row.Reason]++
	}
	byTier := map[iocontracts.Tier]int{}
	byCollection := map[iocontracts.UpstreamCollection]int{}
	byFamily := map[string]int{}
	distinct := map[string]struct{}{}
	for _, program := range input.Normalized {
		distinct[program.ProgramID] = struct{}{}
		byFamily[program.CadevolveProgramFamilyID]++
	}
	// Tier and collection are not on NormalizedProgram; the selection row is
	// the authority for both and the normalized count is keyed by program.
	for _, row := range input.Selection.Rows {
		if row.Status != iocontracts.PoolActive {
			continue
		}
		byTier[row.Tier]++
		byCollection[row.UpstreamCollection]++
	}
	rejectionReasons := map[string]int{}
	for _, failure := range input.Failures {
		rejectionReasons[failure.ReasonCode]++
	}
	rejectionCounts := map[string]int{
		"failures": len(input.Failures),
	}
	status := iocontracts.ManifestComplete
	if len(input.Failures) > 0 {
		status = iocontracts.ManifestIncomplete
	}
	manifest := iocontracts.ExternalDatasetManifest{
		ManifestVersion:        1,
		CreatedAt:              time.Now().UTC().Format(time.RFC3339),
		Status:                 status,
		CacheRevision:          input.CacheRevision,
		CacheURI:               input.CacheURI,
		CacheSchemaVersion:     input.CacheSchema,
		SelectionPolicyVersion: input.Selection.Policy.Version,
		Seed:                   input.Selection.Seed,
		ActiveCount:            input.Selection.Policy.ActiveCount,
		ReserveCount:           input.Selection.Policy.ReserveCount.Max,
		Exclusions:             exclusions,
		CountsByTier:           byTier,
		CountsByCollection:     byCollection,
		CountsByFamily:         byFamily,
		NormalizedProgramCount: len(input.Normalized),
		DistinctProgramCount:   len(distinct),
		NormalizationVersion:   input.NormalizationVersion,
		InputHashSummary:       string(input.ArtifactIdentitySHA256),
		OutputHashSummary:      "",
		RejectionCounts:        rejectionCounts,
		RejectionReasons:       rejectionReasons,
	}
	if err := shared.WriteJSONAtomic(input.OutputPath, manifest); err != nil {
		return Output{}, err
	}
	hash, err := shared.ExternalDatasetManifestSHA256(manifest)
	if err != nil {
		return Output{}, fmt.Errorf("hash external dataset manifest: %w", err)
	}
	return Output{Path: input.OutputPath, Status: status, Hash: hash}, nil
}
