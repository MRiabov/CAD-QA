// Package read_cadevolve_metadata implements 01a read CADEvolve metadata.
package read_cadevolve_metadata

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Input is one 01a pass.
type Input struct {
	CachePath              string
	ExpectedRevision       string
	ExpectedSchemaVersion  string
	OutputPath             string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// Output is the written metadata part.
type Output struct {
	PartPath string
	RowCount int64
}

// RequiredColumns are the cache columns the projection must carry.
var RequiredColumns = []string{
	"source_id",
	"normalized_archive_member_path",
	"source_subtree",
	"source_collection",
	"path_family",
	"source_feature_tags",
	"generator_id",
	"normalized_source_code_hash",
}

// Run reads every metadata row and writes one metadata part. It does not read
// program text and does not reject a row.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if err := verifyCacheMetadata(input); err != nil {
		return Output{}, err
	}
	rows, err := shared.ReadParquet[iocontracts.ProgramMetadata](input.CachePath)
	if err != nil {
		return Output{}, fmt.Errorf("read CADEvolve metadata: %w", err)
	}
	seen := make(map[string]struct{}, len(rows))
	for index, row := range rows {
		if strings.TrimSpace(row.CADEvolveID) == "" {
			return Output{}, fmt.Errorf("cache row %d has an empty source_id", index)
		}
		if _, duplicate := seen[row.CADEvolveID]; duplicate {
			return Output{}, fmt.Errorf("cache has a duplicate source_id %q", row.CADEvolveID)
		}
		seen[row.CADEvolveID] = struct{}{}
	}
	if err := shared.WriteParquetPart(input.OutputPath, rows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem01aReadCADEvolveMetadata,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          "cadqa-program-metadata-v2",
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return Output{}, err
	}
	return Output{PartPath: input.OutputPath, RowCount: int64(len(rows))}, nil
}

func verifyCacheMetadata(input Input) error {
	if _, err := os.Stat(input.CachePath); err != nil {
		return fmt.Errorf("stat CADEvolve cache %s: %w", input.CachePath, err)
	}
	metadata, err := shared.ReadArtifactMetadata(input.CachePath)
	if err != nil {
		// A cache without key/value metadata is the published cache; the
		// declared revision is the only revision evidence.
		return nil
	}
	if observed := metadata["cadqa.cache_revision"]; observed != "" && input.ExpectedRevision != "" && observed != input.ExpectedRevision {
		return fmt.Errorf("cache revision %q does not match declared %q", observed, input.ExpectedRevision)
	}
	if observed := metadata["cadqa.cache_schema_version"]; observed != "" && input.ExpectedSchemaVersion != "" && observed != input.ExpectedSchemaVersion {
		return fmt.Errorf("cache schema version %q does not match declared %q", observed, input.ExpectedSchemaVersion)
	}
	return nil
}
