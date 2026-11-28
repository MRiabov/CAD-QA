// Package fetch_program_pool implements 01c fetch program pool.
package fetch_program_pool

import (
	"context"
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Input is one 01c pass.
type Input struct {
	Selection              iocontracts.ProgramSelection
	CachePath              string
	CacheRevision          string
	OutputPath             string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// Output is the written pool part.
type Output struct {
	PartPath string
	RowCount int
	Missing  int
}

type cacheRow struct {
	CADEvolveID                 string                         `parquet:"source_id"`
	NormalizedArchiveMemberPath string                         `parquet:"normalized_archive_member_path"`
	UpstreamSubtree             string                         `parquet:"source_subtree"`
	UpstreamCollection          iocontracts.UpstreamCollection `parquet:"source_collection"`
	PathFamily                  string                         `parquet:"path_family"`
	FeatureTags                 []iocontracts.FeatureTag       `parquet:"source_feature_tags"`
	GeneratorID                 string                         `parquet:"generator_id"`
	NormalizedSourceCodeHash    string                         `parquet:"normalized_source_code_hash"`
	ProgramText                 string                         `parquet:"normalized_code"`
}

// Run fetches the selected rows with their program text and marks active and
// reserve rows.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	rows, err := shared.ReadParquet[cacheRow](input.CachePath)
	if err != nil {
		return Output{}, fmt.Errorf("read CADEvolve program text: %w", err)
	}
	byID := make(map[string]cacheRow, len(rows))
	for _, row := range rows {
		byID[row.CADEvolveID] = row
	}
	selectionRows := make(map[string]iocontracts.ProgramSelectionRow, len(input.Selection.Rows))
	for _, row := range input.Selection.Rows {
		selectionRows[row.CADEvolveID] = row
	}
	poolRows := make([]iocontracts.ProgramPoolRow, 0, len(input.Selection.ActiveIDs)+len(input.Selection.ReserveIDs))
	missing := make([]iocontracts.MissingProgramID, 0)
	for _, cacheID := range append(append([]string{}, input.Selection.ActiveIDs...), input.Selection.ReserveIDs...) {
		selected, ok := selectionRows[cacheID]
		if !ok {
			return Output{}, fmt.Errorf("selection names %q without a selection row", cacheID)
		}
		row, ok := byID[cacheID]
		if !ok {
			missing = append(missing, iocontracts.MissingProgramID{
				CADEvolveID:   cacheID,
				CacheRevision: input.CacheRevision,
			})
			continue
		}
		poolRows = append(poolRows, iocontracts.ProgramPoolRow{
			CADEvolveID:                 row.CADEvolveID,
			NormalizedArchiveMemberPath: row.NormalizedArchiveMemberPath,
			UpstreamSubtree:             row.UpstreamSubtree,
			UpstreamCollection:          row.UpstreamCollection,
			PathFamily:                  row.PathFamily,
			FeatureTags:                 row.FeatureTags,
			GeneratorID:                 row.GeneratorID,
			NormalizedSourceCodeHash:    row.NormalizedSourceCodeHash,
			ProgramText:                 row.ProgramText,
			Tier:                        selected.Tier,
			CadevolveProgramFamilyID:    selected.CadevolveProgramFamilyID,
			Status:                      selected.Status,
			DeltaID:                     selected.DeltaID,
		})
	}
	pool := iocontracts.ProgramPool{Rows: poolRows, MissingIDs: missing}
	if err := shared.WriteParquetPart(input.OutputPath, []iocontracts.ProgramPool{pool}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem01cFetchProgramPool,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          "cadqa-program-pool-v2",
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return Output{}, err
	}
	return Output{PartPath: input.OutputPath, RowCount: len(poolRows), Missing: len(missing)}, nil
}

// ReadSelection reads the 01b selection part.
func ReadSelection(path string) (iocontracts.ProgramSelection, error) {
	rows, err := shared.ReadParquet[iocontracts.ProgramSelection](path)
	if err != nil {
		return iocontracts.ProgramSelection{}, err
	}
	if len(rows) != 1 {
		return iocontracts.ProgramSelection{}, fmt.Errorf("selection part %s has %d rows, want 1", path, len(rows))
	}
	return rows[0], nil
}
