package build_cad_graph

import (
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestCadQuerySelectorExpressionRoundTripsAsNull pins the DS-REQ-40 schema
// shape: an implicit CadQuery selector and a NearestToPointSelector carry no
// expression, so the column is nullable and a null survives the Parquet part
// instead of degrading to an empty string. The P0 builder emits none of these
// entities, so this test writes the P1 row directly.
func TestCadQuerySelectorExpressionRoundTripsAsNull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes.parquet")
	rows := []iocontracts.CADGraphEntity{{
		ProgramID:          "cadqaprog:selector-expression",
		GraphSchemaVersion: GraphSchemaVersion,
		EntityKey:          uuid.New(),
		EntityType:         iocontracts.CADGraphEntityCadQuerySelectorResult,
		LocalID:            "selector-result-implicit",
		Label:              "implicit selector",
		Attributes: iocontracts.CADGraphEntityAttributes{
			CadQuerySelectorResult: &iocontracts.CadQuerySelectorResultAttributes{
				CadQuerySelectorID:         "selector-implicit",
				CadQuerySelectorExpression: nil,
				CadQuerySelectorKind:       iocontracts.CadQuerySelectorImplicit,
				ProgramLine:                1,
			},
		},
	}}
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02cBuildCADGraph,
		ArtifactIdentitySHA256: "identity",
		SchemaVersion:          GraphSchemaVersion,
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write nodes part: %v", err)
	}
	read, err := shared.ReadParquet[iocontracts.CADGraphEntity](path)
	if err != nil {
		t.Fatalf("read nodes part: %v", err)
	}
	if len(read) != 1 {
		t.Fatalf("rows = %d, want 1", len(read))
	}
	attributes := read[0].Attributes.CadQuerySelectorResult
	if attributes == nil {
		t.Fatalf("selector-result attributes did not round-trip")
	}
	if attributes.CadQuerySelectorExpression != nil {
		t.Fatalf("selector_expression = %q, want null", *attributes.CadQuerySelectorExpression)
	}
}
