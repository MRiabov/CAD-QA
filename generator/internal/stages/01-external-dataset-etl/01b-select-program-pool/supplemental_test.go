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

// TestTargetRequestPromotesMatchingReserve pins RB7: a target request whose
// metadata-visible constraint a reserve row satisfies promotes that row instead
// of selecting an unrelated program.
func TestTargetRequestPromotesMatchingReserve(t *testing.T) {
	policy := testPolicy(7, 2)
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 3}
	initial := runSelection(t, requiredFixtureRows(), policy)
	if len(initial.ReserveIDs) == 0 {
		t.Fatalf("the fixture selected no reserve rows")
	}
	reserveID := initial.ReserveIDs[0]
	family := ""
	for _, row := range initial.Rows {
		if row.CADEvolveID == reserveID {
			family = row.CadevolveProgramFamilyID
		}
	}
	if family == "" {
		t.Fatalf("reserve row %s has no family", reserveID)
	}
	request := supplementalRequest(1, string(iocontracts.DetailSplitCapacityShort))
	request.Mode = iocontracts.RequestTarget
	request.FamilyConstraints = []string{family}
	output, err := RunSupplemental(context.Background(), SupplementalInput{
		MetadataRows:           requiredFixtureRows(),
		Selection:              initial,
		Request:                request,
		OutputDirectory:        t.TempDir(),
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("target request: %v", err)
	}
	if output.Added != 1 {
		t.Fatalf("added = %d, want the one matching reserve row", output.Added)
	}
	delta := readSelectionPart(t, output.PartPath)
	if delta.Rows[0].CADEvolveID != reserveID {
		t.Fatalf("promoted %s, want reserve %s", delta.Rows[0].CADEvolveID, reserveID)
	}
	if delta.Rows[0].Status != iocontracts.PoolActive {
		t.Fatalf("promoted status = %q, want active", delta.Rows[0].Status)
	}
}

// TestTargetRequestPromotesThenExtends pins the two-step answer: a target
// request promotes every matching reserve row first, then extends the hash
// order for the rest of the count.
func TestTargetRequestPromotesThenExtends(t *testing.T) {
	policy := testPolicy(7, 1)
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 1}
	initial := runSelection(t, requiredFixtureRows(), policy)
	if len(initial.ActiveIDs) != 1 || len(initial.ReserveIDs) != 1 {
		t.Fatalf("active/reserve = %d/%d, want 1/1", len(initial.ActiveIDs), len(initial.ReserveIDs))
	}
	request := supplementalRequest(2, string(iocontracts.DetailSplitCapacityShort))
	request.Mode = iocontracts.RequestTarget
	request.Collections = []string{string(iocontracts.CollectionABCC)}
	output, err := RunSupplemental(context.Background(), SupplementalInput{
		MetadataRows:           requiredFixtureRows(),
		Selection:              initial,
		Request:                request,
		OutputDirectory:        t.TempDir(),
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("target request: %v", err)
	}
	if output.Added != 2 {
		t.Fatalf("added = %d, want the reserve row plus one extended program", output.Added)
	}
	delta := readSelectionPart(t, output.PartPath)
	seen := map[string]bool{}
	for _, row := range delta.Rows {
		seen[row.CADEvolveID] = true
		if row.Status != iocontracts.PoolActive {
			t.Fatalf("delta row status = %q, want active", row.Status)
		}
	}
	if !seen[initial.ReserveIDs[0]] {
		t.Fatalf("delta did not promote reserve %s", initial.ReserveIDs[0])
	}
	if len(seen) != 2 {
		t.Fatalf("delta has %d distinct rows, want 2", len(seen))
	}
}

// TestTargetRequestWithoutAMatchAddsNoUnrelatedProgram pins the miss rule: a
// constrained target request does not spend the fetch on a program that cannot
// satisfy the named constraint.
func TestTargetRequestWithoutAMatchAddsNoUnrelatedProgram(t *testing.T) {
	policy := testPolicy(7, 1)
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 1}
	initial := runSelection(t, requiredFixtureRows(), policy)
	request := supplementalRequest(1, string(iocontracts.DetailSplitCapacityShort))
	request.Mode = iocontracts.RequestTarget
	request.FamilyConstraints = []string{"abc:no-such-program"}
	output, err := RunSupplemental(context.Background(), SupplementalInput{
		MetadataRows:           requiredFixtureRows(),
		Selection:              initial,
		Request:                request,
		OutputDirectory:        t.TempDir(),
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("target request: %v", err)
	}
	if output.Added != 0 {
		t.Fatalf("added = %d, want 0", output.Added)
	}
}

// TestSupplementalDeltaIDIncludesTheConstraint pins the identity rule: a
// different metadata constraint on the same quota target is a different delta.
func TestSupplementalDeltaIDIncludesTheConstraint(t *testing.T) {
	policy := testPolicy(7, 2)
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 3}
	initial := runSelection(t, requiredFixtureRows(), policy)
	run := func(family string) string {
		request := supplementalRequest(1, string(iocontracts.DetailSplitCapacityShort))
		request.Mode = iocontracts.RequestTarget
		request.FamilyConstraints = []string{family}
		output, err := RunSupplemental(context.Background(), SupplementalInput{
			MetadataRows:           requiredFixtureRows(),
			Selection:              initial,
			Request:                request,
			OutputDirectory:        t.TempDir(),
			ArtifactIdentitySHA256: iocontracts.Sha256("test"),
			GeneratorVersion:       "test",
		})
		if err != nil {
			t.Fatalf("target request: %v", err)
		}
		return output.Delta.DeltaID
	}
	first := run(familyOfReserve(t, initial, initial.ReserveIDs[0]))
	second := run(familyOfReserve(t, initial, initial.ReserveIDs[1]))
	if first == second {
		t.Fatalf("different constraints produced the same delta id %q", first)
	}
}

// familyOfReserve returns the family of one reserve row.
func familyOfReserve(t *testing.T, selection iocontracts.ProgramSelection, cadevolveID string) string {
	t.Helper()
	for _, row := range selection.Rows {
		if row.CADEvolveID == cadevolveID {
			return row.CadevolveProgramFamilyID
		}
	}
	t.Fatalf("selection has no row for %s", cadevolveID)
	return ""
}

// TestTargetRequestPromotesByFeatureTag pins the third metadata-visible
// constraint: a reserve row whose cache feature tag matches the request is
// promoted even when its family and collection do not name the target.
func TestTargetRequestPromotesByFeatureTag(t *testing.T) {
	rows := requiredFixtureRows()
	rows = append(rows, testMetadata("prog-tagged", "hash-tagged"))
	for index := range rows {
		if rows[index].CADEvolveID == "prog-tagged" {
			rows[index].FeatureTags = []iocontracts.FeatureTag{iocontracts.TagVoidCut}
		}
	}
	policy := testPolicy(7, 1)
	policy.RequiredIDs = []string{"prog-a"}
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 5}
	initial := runSelection(t, rows, policy)
	found := false
	for _, id := range initial.ReserveIDs {
		if id == "prog-tagged" {
			found = true
		}
	}
	if !found {
		t.Fatalf("prog-tagged is not a reserve row: %v", initial.ReserveIDs)
	}
	request := supplementalRequest(1, string(iocontracts.DetailSplitCapacityShort))
	request.Mode = iocontracts.RequestTarget
	request.FeatureTags = []iocontracts.FeatureTag{iocontracts.TagVoidCut}
	output, err := RunSupplemental(context.Background(), SupplementalInput{
		MetadataRows:           rows,
		Selection:              initial,
		Request:                request,
		OutputDirectory:        t.TempDir(),
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("target request: %v", err)
	}
	if output.Added != 1 {
		t.Fatalf("added = %d, want the tagged reserve row", output.Added)
	}
	delta := readSelectionPart(t, output.PartPath)
	if delta.Rows[0].CADEvolveID != "prog-tagged" {
		t.Fatalf("promoted %s, want prog-tagged", delta.Rows[0].CADEvolveID)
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
