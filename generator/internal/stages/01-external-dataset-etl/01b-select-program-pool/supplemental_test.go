package select_program_pool

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func supplementalRequest(count int, reason string) iocontracts.ProgramRequest {
	return iocontracts.ProgramRequest{
		QuotaTarget:           iocontracts.QuotaTargetRef{TaskReasoningStepCount: 3, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: "area"},
		MissingCapability:     iocontracts.QuotaCapability{Dimension: iocontracts.DimensionAnswerMeaning, Value: "area"},
		Mode:                  iocontracts.RequestExtend,
		RequestedProgramCount: count,
		MaxGraphBuildBudget:   count,
		Reason:                reason,
		PlanVersion:           3,
	}
}

func readSelectionPart(t *testing.T, path string) iocontracts.ProgramSelection {
	t.Helper()
	rows, err := shared.ReadParquet[iocontracts.ProgramSelection](path)
	if err != nil {
		t.Fatalf("read selection part: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("selection part has %d rows, want 1", len(rows))
	}
	return rows[0]
}

// TestSupplementalSelectionExtendsTheOrder adds new programs without touching
// the immutable initial selection.
func TestSupplementalSelectionExtendsTheOrder(t *testing.T) {
	policy := testPolicy(7, 2)
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 2}
	initialPath := filepath.Join(t.TempDir(), "program-selection-initial.parquet")
	if _, err := Run(context.Background(), Input{
		MetadataRows:           requiredFixtureRows(),
		Policy:                 policy,
		OutputPath:             initialPath,
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	}); err != nil {
		t.Fatalf("initial selection: %v", err)
	}
	before, err := os.ReadFile(initialPath)
	if err != nil {
		t.Fatalf("read initial part: %v", err)
	}
	initial := readSelectionPart(t, initialPath)

	deltaPath := filepath.Join(t.TempDir(), "program-selection-delta.parquet")
	output, err := RunSupplemental(context.Background(), SupplementalInput{
		MetadataRows:           requiredFixtureRows(),
		Selection:              initial,
		Request:                supplementalRequest(1, "capability_deficit"),
		OutputDirectory:        filepath.Dir(deltaPath),
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("supplemental selection: %v", err)
	}
	if output.Added != 1 {
		t.Fatalf("added = %d, want 1", output.Added)
	}
	delta := readSelectionPart(t, output.PartPath)
	if len(delta.Rows) != 1 || len(delta.Deltas) != 1 {
		t.Fatalf("delta rows/deltas = %d/%d, want 1/1", len(delta.Rows), len(delta.Deltas))
	}
	original := map[string]bool{}
	for _, id := range initial.ActiveIDs {
		original[id] = true
	}
	for _, id := range initial.ReserveIDs {
		original[id] = true
	}
	for _, row := range delta.Rows {
		if original[row.CADEvolveID] {
			t.Fatalf("delta repeats initial program %s", row.CADEvolveID)
		}
		if row.Status != iocontracts.PoolActive {
			t.Fatalf("delta row status = %q", row.Status)
		}
	}
	after, err := os.ReadFile(initialPath)
	if err != nil {
		t.Fatalf("reread initial part: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("the initial selection changed")
	}
}

// TestSupplementalDeltaIDIsStable makes the same request write the same part.
func TestSupplementalDeltaIDIsStable(t *testing.T) {
	policy := testPolicy(7, 2)
	initial := runSelection(t, requiredFixtureRows(), policy)
	run := func() iocontracts.ProgramSelectionDelta {
		output, err := RunSupplemental(context.Background(), SupplementalInput{
			MetadataRows:           requiredFixtureRows(),
			Selection:              initial,
			Request:                supplementalRequest(1, "capability_deficit"),
			OutputDirectory:        t.TempDir(),
			ArtifactIdentitySHA256: iocontracts.Sha256("test"),
			GeneratorVersion:       "test",
		})
		if err != nil {
			t.Fatalf("supplemental selection: %v", err)
		}
		return output.Delta
	}
	first, second := run(), run()
	if first.DeltaID != second.DeltaID || first.RequestID != second.RequestID {
		t.Fatalf("delta ids %q/%q and %q/%q differ", first.DeltaID, second.DeltaID, first.RequestID, second.RequestID)
	}
	if first.AddedIDs[0] != second.AddedIDs[0] {
		t.Fatalf("added ids differ: %v vs %v", first.AddedIDs, second.AddedIDs)
	}
}

// TestSupplementalPromotesReserveRows makes a program-floor request activate
// reserve rows instead of selecting new programs.
func TestSupplementalPromotesReserveRows(t *testing.T) {
	policy := testPolicy(7, 2)
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 2}
	initial := runSelection(t, requiredFixtureRows(), policy)
	if len(initial.ReserveIDs) == 0 {
		t.Fatalf("the fixture selected no reserve rows")
	}
	output, err := RunSupplemental(context.Background(), SupplementalInput{
		MetadataRows:           requiredFixtureRows(),
		Selection:              initial,
		Request:                supplementalRequest(1, string(iocontracts.DetailProgramFloorShort)),
		OutputDirectory:        t.TempDir(),
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("promotion: %v", err)
	}
	if output.Added != 1 {
		t.Fatalf("added = %d, want 1 promoted reserve row", output.Added)
	}
	delta := readSelectionPart(t, output.PartPath)
	if delta.Rows[0].Status != iocontracts.PoolActive {
		t.Fatalf("promoted status = %q, want active", delta.Rows[0].Status)
	}
	if delta.Rows[0].CADEvolveID != initial.ReserveIDs[0] {
		t.Fatalf("promoted %s, want reserve %s", delta.Rows[0].CADEvolveID, initial.ReserveIDs[0])
	}
}
