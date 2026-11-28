package read_cadevolve_metadata

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestRunPreservesFeatureTags pins the one column that a PyArrow-written cache
// does not round-trip by struct inference: the file stores source_feature_tags as
// a three-level LIST, and a Go field without the `list` tag infers as `repeated`,
// so every row reads as empty and 01b's tag reservations have nothing to select.
func TestRunPreservesFeatureTags(t *testing.T) {
	cachePath := filepath.Join("testdata", "feature-tags.parquet")
	outputPath := filepath.Join(t.TempDir(), "program-metadata.parquet")
	output, err := Run(context.Background(), Input{
		CachePath:              cachePath,
		OutputPath:             outputPath,
		ArtifactIdentitySHA256: iocontracts.Sha256("identity"),
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("run 01a: %v", err)
	}
	if output.RowCount != 3 {
		t.Fatalf("row count %d, want 3", output.RowCount)
	}
	rows, err := shared.ReadParquet[iocontracts.ProgramMetadata](outputPath)
	if err != nil {
		t.Fatalf("read 01a part: %v", err)
	}
	byID := map[string]iocontracts.ProgramMetadata{}
	for _, row := range rows {
		byID[row.CADEvolveID] = row
	}
	tags := byID["with-tags"].FeatureTags
	if len(tags) != 2 || tags[0] != iocontracts.TagVoidCut || tags[1] != iocontracts.TagPathCurve {
		t.Fatalf("with-tags carries %v, want [void_cut path_curve]", tags)
	}
	if len(byID["empty-tags"].FeatureTags) != 0 {
		t.Fatalf("empty-tags carries %v, want none", byID["empty-tags"].FeatureTags)
	}
	if len(byID["null-tags"].FeatureTags) != 0 {
		t.Fatalf("null-tags carries %v, want none", byID["null-tags"].FeatureTags)
	}
}
