package construct_task_definitions

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// supportFixtureGraph writes one synthetic 02c-style part with a solid state,
// six faces, and twelve edges, and returns the support fixture that names it.
func supportFixtureGraph(t *testing.T, root string) SupportFixture {
	return supportFixtureGraphFor(t, root, strings.Repeat("a", 64), "synthetic-box")
}

// supportFixtureGraphFor is supportFixtureGraph with a caller-chosen program
// hash and fixture id, so a test can derive over more than one fixture.
func supportFixtureGraphFor(t *testing.T, root, programSHA, fixtureID string) SupportFixture {
	t.Helper()
	programID := "cadqaprog:" + programSHA
	identity := "graph-" + programSHA
	stateID := "state-0"
	state := supportUUID(programSHA + "|state")
	name := func(suffix string) uuid.UUID { return supportUUID(programSHA + "|" + suffix) }
	nodes := []iocontracts.CADGraphEntity{
		{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: name("script"),
			EntityType: iocontracts.CADGraphEntityCadQueryScript, LocalID: "script",
			Attributes: iocontracts.CADGraphEntityAttributes{CadQueryScript: &iocontracts.CadQueryScriptAttributes{
				ProgramSHA256: programSHA, GraphIdentitySHA256: identity,
			}},
		},
		{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: state,
			EntityType: iocontracts.CADGraphEntitySolidState, LocalID: stateID, StateID: &stateID,
			Attributes: iocontracts.CADGraphEntityAttributes{SolidState: &iocontracts.SolidStateAttributes{
				IsFinal: true, IsSolid: true,
			}},
		},
	}
	measurements := []iocontracts.GraphMeasurement{
		supportScalarMeasurement(programID, state, iocontracts.MeasureVolume, 24),
	}
	faces := []uuid.UUID{}
	for index := 0; index < 6; index++ {
		key := name(fmt.Sprintf("face|%d", index))
		faces = append(faces, key)
		nodes = append(nodes, iocontracts.CADGraphEntity{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: key,
			EntityType: iocontracts.CADGraphEntityFace, LocalID: fmt.Sprintf("face-%d", index), StateID: &stateID,
			Attributes: iocontracts.CADGraphEntityAttributes{Face: &iocontracts.FaceAttributes{
				FaceSurfaceKind: iocontracts.FaceSurfacePlane,
				Position:        []iocontracts.FramePosition{iocontracts.PositionMaxZ},
			}},
		})
		measurements = append(measurements, supportScalarMeasurement(programID, key, iocontracts.MeasureArea, float64(4+index)))
	}
	edges := []uuid.UUID{}
	for index := 0; index < 12; index++ {
		key := name(fmt.Sprintf("edge|%d", index))
		edges = append(edges, key)
		nodes = append(nodes, iocontracts.CADGraphEntity{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: key,
			EntityType: iocontracts.CADGraphEntityEdge, LocalID: fmt.Sprintf("edge-%d", index), StateID: &stateID,
			Attributes: iocontracts.CADGraphEntityAttributes{Edge: &iocontracts.EdgeAttributes{
				EdgeCurveKind: iocontracts.CurveLine,
			}},
		})
		measurements = append(measurements, supportScalarMeasurement(programID, key, iocontracts.MeasureLength, float64(2+index)))
	}
	relations := []iocontracts.GraphRelation{
		supportRelation(programID, faces[0], edges[0], iocontracts.RelHasEdge),
		supportRelation(programID, faces[0], faces[1], iocontracts.RelAdjacentTo),
	}
	directory := filepath.Join(root, "support-fixture-"+fixtureID)
	supportWritePart(t, filepath.Join(directory, "nodes.parquet"), nodes)
	supportWritePart(t, filepath.Join(directory, "relations.parquet"), relations)
	supportWritePart(t, filepath.Join(directory, "measurements.parquet"), measurements)
	return SupportFixture{
		FixtureID:                fixtureID,
		ProgramID:                programID,
		ProgramSHA256:            programSHA,
		CadevolveProgramFamilyID: "support-family",
		GraphDirectory:           directory,
	}
}

func TestSupportTableObservesTheConstructor(t *testing.T) {
	fixture := supportFixtureGraph(t, t.TempDir())
	output, err := DeriveSupportTable(context.Background(), SupportInput{
		Fixtures:         []SupportFixture{fixture},
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1, 2, 3, 4, 5},
		Seed:             7,
		PlanVersion:      3,
		Limits:           testSupportLimits(),
		FixtureSetSHA256: "fixture-set-sha",
	})
	if err != nil {
		t.Fatalf("derive support table: %v", err)
	}
	values, err := iocontracts.SupportVocabulary(iocontracts.ScopeP0)
	if err != nil {
		t.Fatalf("support vocabulary: %v", err)
	}
	steps, err := iocontracts.SupportStepCounts([]int{1, 2, 3, 4, 5})
	if err != nil {
		t.Fatalf("support step counts: %v", err)
	}
	if got, want := len(output.Rows), len(values)*len(steps); got != want {
		t.Fatalf("rows = %d, want %d", got, want)
	}
	supported := map[string]bool{}
	for _, row := range output.Rows {
		if row.Supported {
			if row.ReasonCode != nil {
				t.Fatalf("supported row %s/%s/%d carries reason %s", row.Dimension, row.Value, row.TaskReasoningStepCount, *row.ReasonCode)
			}
			if row.WitnessProgramSHA256 == nil || *row.WitnessProgramSHA256 != fixture.ProgramSHA256 {
				t.Fatalf("supported row %s/%s/%d has no fixture witness", row.Dimension, row.Value, row.TaskReasoningStepCount)
			}
			supported[fmt.Sprintf("%s|%s|%d", row.Dimension, row.Value, row.TaskReasoningStepCount)] = true
			continue
		}
		if row.ReasonCode == nil {
			t.Fatalf("unsupported row %s/%s/%d carries no reason", row.Dimension, row.Value, row.TaskReasoningStepCount)
		}
		if row.WitnessProgramSHA256 != nil {
			t.Fatalf("unsupported row %s/%s/%d carries a witness", row.Dimension, row.Value, row.TaskReasoningStepCount)
		}
	}
	// The fixture has one final solid state with a volume, so the constructor
	// must produce that one-step cell. This pins the probe to the constructor's
	// output rather than to the census alone.
	if !supported[string(iocontracts.SupportTargetCategory)+"|"+string(iocontracts.TargetSolidState)+"|1"] {
		t.Fatalf("the solid_state/volume fixture did not support (target_category, solid_state) at step 1")
	}
	if !supported[string(iocontracts.SupportAnswerMeaning)+"|"+string(iocontracts.AnswerVolume)+"|1"] {
		t.Fatalf("the solid_state/volume fixture did not support (answer_meaning, volume) at step 1")
	}
}

// TestSupportDerivationRunsTheScopeGates pins that the support probe runs the
// same scope-only validity gates as the release constructor. The synthetic
// fixture has a final solid state with no producing operation, so a P1 shortcut
// evaluation cannot resolve the chain and rejects the shape-required volume
// definition. A P0 derivation records the same cell because it does not run
// R-5; the scope, not the fixture, is what turns support off.
func TestSupportDerivationRunsTheScopeGates(t *testing.T) {
	fixture := supportFixtureGraph(t, t.TempDir())
	input := SupportInput{
		Fixtures:         []SupportFixture{fixture},
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1},
		Seed:             7,
		PlanVersion:      3,
		Limits:           testSupportLimits(),
		FixtureSetSHA256: "fixture-set-sha",
	}
	p0, err := DeriveSupportTable(context.Background(), input)
	if err != nil {
		t.Fatalf("P0 derivation: %v", err)
	}
	input.Scope = iocontracts.ScopeP1
	p1, err := DeriveSupportTable(context.Background(), input)
	if err != nil {
		t.Fatalf("P1 derivation: %v", err)
	}
	find := func(output SupportOutput, dimension iocontracts.SupportDimension, value string) (iocontracts.TaskReasoningStepSupportRow, bool) {
		for _, row := range output.Rows {
			if row.Dimension == dimension && row.Value == value && row.TaskReasoningStepCount == 1 {
				return row, true
			}
		}
		return iocontracts.TaskReasoningStepSupportRow{}, false
	}
	for _, cell := range []struct {
		dimension iocontracts.SupportDimension
		value     string
	}{
		{iocontracts.SupportTargetCategory, string(iocontracts.TargetSolidState)},
		{iocontracts.SupportAnswerMeaning, string(iocontracts.AnswerVolume)},
	} {
		row, ok := find(p0, cell.dimension, cell.value)
		if !ok || !row.Supported {
			t.Fatalf("P0 %s/%s at step 1 is not supported, so the scope test has no baseline", cell.dimension, cell.value)
		}
		row, ok = find(p1, cell.dimension, cell.value)
		if !ok {
			t.Fatalf("P1 has no %s/%s row at step 1", cell.dimension, cell.value)
		}
		if row.Supported {
			t.Fatalf("P1 supported %s/%s at step 1 with a witness the shortcut_resistance gate rejects", cell.dimension, cell.value)
		}
	}
}

func TestSupportTableIsDeterministic(t *testing.T) {
	fixture := supportFixtureGraph(t, t.TempDir())
	input := SupportInput{
		Fixtures:         []SupportFixture{fixture},
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1, 2, 3, 4, 5},
		Seed:             7,
		PlanVersion:      3,
		Limits:           testSupportLimits(),
		FixtureSetSHA256: "fixture-set-sha",
	}
	first, err := DeriveSupportTable(context.Background(), input)
	if err != nil {
		t.Fatalf("first derivation: %v", err)
	}
	second, err := DeriveSupportTable(context.Background(), input)
	if err != nil {
		t.Fatalf("second derivation: %v", err)
	}
	if !reflect.DeepEqual(first.Rows, second.Rows) {
		t.Fatalf("the support table depends on the run")
	}
}

// TestSupportDerivationIsIndependentOfJobs pins the concurrency contract: a
// fixture is an independent unit, the merge keeps the smallest witness, and the
// schedule does not decide a row.
func TestSupportDerivationIsIndependentOfJobs(t *testing.T) {
	fixtures := []SupportFixture{
		supportFixtureGraphFor(t, t.TempDir(), strings.Repeat("c", 64), "box-c"),
		supportFixtureGraphFor(t, t.TempDir(), strings.Repeat("a", 64), "box-a"),
	}
	input := SupportInput{
		Fixtures:         fixtures,
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1, 2, 3},
		Seed:             7,
		PlanVersion:      3,
		Limits:           testSupportLimits(),
		FixtureSetSHA256: "fixture-set-sha",
	}
	serialInput := input
	serialInput.Jobs = 1
	serial, err := DeriveSupportTable(context.Background(), serialInput)
	if err != nil {
		t.Fatalf("serial derivation: %v", err)
	}
	parallelInput := input
	parallelInput.Jobs = len(fixtures) + 1
	parallel, err := DeriveSupportTable(context.Background(), parallelInput)
	if err != nil {
		t.Fatalf("parallel derivation: %v", err)
	}
	if !reflect.DeepEqual(serial.Rows, parallel.Rows) {
		t.Fatalf("the support table depends on --jobs")
	}
	if !reflect.DeepEqual(serial.JointRows, parallel.JointRows) {
		t.Fatalf("the joint support table depends on --jobs")
	}
}

// TestLoadGraphReadsOneProgramFromAPart pins the streamed loader: a part holds
// sibling programs, and a fixture's view must hold only its own rows. A
// whole-part read would let a fixture derive against another program's graph.
func TestLoadGraphReadsOneProgramFromAPart(t *testing.T) {
	first := supportFixtureGraphFor(t, t.TempDir(), strings.Repeat("a", 64), "box-a")
	second := supportFixtureGraphFor(t, t.TempDir(), strings.Repeat("b", 64), "box-b")
	ownNodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(first.GraphDirectory, "nodes.parquet"))
	if err != nil {
		t.Fatalf("read own nodes: %v", err)
	}
	mergeRows := func(name string) {
		t.Helper()
		path := filepath.Join(first.GraphDirectory, name+".parquet")
		siblingPart := filepath.Join(second.GraphDirectory, name+".parquet")
		switch name {
		case "nodes":
			existing, err := shared.ReadParquet[iocontracts.CADGraphEntity](path)
			if err != nil {
				t.Fatalf("read nodes: %v", err)
			}
			added, err := shared.ReadParquet[iocontracts.CADGraphEntity](siblingPart)
			if err != nil {
				t.Fatalf("read sibling nodes: %v", err)
			}
			supportWritePart(t, path, append(existing, added...))
		case "relations":
			existing, err := shared.ReadParquet[iocontracts.GraphRelation](path)
			if err != nil {
				t.Fatalf("read relations: %v", err)
			}
			added, err := shared.ReadParquet[iocontracts.GraphRelation](siblingPart)
			if err != nil {
				t.Fatalf("read sibling relations: %v", err)
			}
			supportWritePart(t, path, append(existing, added...))
		case "measurements":
			existing, err := shared.ReadParquet[iocontracts.GraphMeasurement](path)
			if err != nil {
				t.Fatalf("read measurements: %v", err)
			}
			added, err := shared.ReadParquet[iocontracts.GraphMeasurement](siblingPart)
			if err != nil {
				t.Fatalf("read sibling measurements: %v", err)
			}
			supportWritePart(t, path, append(existing, added...))
		}
	}
	for _, name := range []string{"nodes", "relations", "measurements"} {
		mergeRows(name)
	}
	view, err := loadGraph(first.GraphDirectory, first.ProgramID, first.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	if len(view.nodes) != len(ownNodes) {
		t.Fatalf("view holds %d nodes, want the fixture's %d", len(view.nodes), len(ownNodes))
	}
	for _, entity := range view.nodes {
		if entity.ProgramID != first.ProgramID {
			t.Fatalf("view holds a %s row from %s", entity.EntityType, entity.ProgramID)
		}
	}
}

func TestSupportTableNamesAMissingFixtureGraph(t *testing.T) {
	_, err := DeriveSupportTable(context.Background(), SupportInput{
		Fixtures: []SupportFixture{{
			FixtureID:                "missing-fixture",
			ProgramID:                "cadqaprog:missing",
			ProgramSHA256:            strings.Repeat("b", 64),
			CadevolveProgramFamilyID: "support-family",
			GraphDirectory:           filepath.Join(t.TempDir(), "absent"),
		}},
		Scope:       iocontracts.ScopeP0,
		Steps:       []int{1, 2, 3, 4, 5},
		Seed:        7,
		PlanVersion: 3,
		Limits:      testSupportLimits(),
	})
	if err == nil || !strings.Contains(err.Error(), "missing-fixture") {
		t.Fatalf("error = %v, want one naming missing-fixture", err)
	}
}

func testSupportLimits() shared.ConstructionLimits {
	return shared.ConstructionLimits{Candidates: 50, Facts: 64, Expansions: 2000, Rechecks: 64}
}

func supportUUID(name string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name))
}

func supportScalarMeasurement(programID string, subject uuid.UUID, measurementKind iocontracts.MeasurementType, value float64) iocontracts.GraphMeasurement {
	unit := iocontracts.UnitMillimetre
	switch measurementKind {
	case iocontracts.MeasureVolume:
		unit = iocontracts.UnitCubicMillimetre
	case iocontracts.MeasureArea:
		unit = iocontracts.UnitSquareMillimetre
	}
	return iocontracts.GraphMeasurement{
		ProgramID: programID, GraphSchemaVersion: "test",
		MeasurementID:    supportUUID(programID + "|" + subject.String() + "|" + string(measurementKind)),
		SubjectEntityKey: subject, MeasurementType: measurementKind,
		Value:        iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueScalar, Scalar: &value},
		Unit:         unit,
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: "test",
	}
}

func supportRelation(programID string, from, to uuid.UUID, relationKind iocontracts.RelationType) iocontracts.GraphRelation {
	return iocontracts.GraphRelation{
		ProgramID: programID, GraphSchemaVersion: "test",
		RelationID:    supportUUID(programID + "|" + from.String() + "|" + to.String() + "|" + string(relationKind)),
		FromEntityKey: from, ToEntityKey: to, RelationType: relationKind,
		EvidenceKind: iocontracts.EvidenceDerived,
		EvidenceRule: "test",
	}
}

func supportWritePart[T any](t *testing.T, path string, rows []T) {
	t.Helper()
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem02cBuildCADGraph,
		SchemaVersion:    "test",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// TestSupportReasonUsesTheCensusStepBound pins the structural upper bound: a
// cell above the highest step its census allows is too_high, not an open
// construction gap. The lower-bound and reference reasons keep their existing
// precedence.
func TestSupportReasonUsesTheCensusStepBound(t *testing.T) {
	censuses := []iocontracts.ProgramCapabilityCensus{{
		EntityCounts: map[iocontracts.TargetCategory]int{
			iocontracts.TargetSolidState: 1,
			iocontracts.TargetFace:       6,
			iocontracts.TargetEdge:       8,
		},
		MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{
			{TargetCategory: iocontracts.TargetSolidState, AnswerMeaning: iocontracts.AnswerCount, MaxSteps: 1},
			{TargetCategory: iocontracts.TargetSolidState, AnswerMeaning: iocontracts.AnswerExtent, MaxSteps: 1},
			{TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerArea, MaxSteps: 5},
			{TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerDistance, MaxSteps: 5},
		},
	}}
	cases := []struct {
		name  string
		value iocontracts.SupportValue
		step  int
		want  iocontracts.SupportReason
	}{
		{
			name:  "solid state above its one answer",
			value: iocontracts.SupportValue{Dimension: iocontracts.SupportTargetCategory, Value: string(iocontracts.TargetSolidState)},
			step:  2,
			want:  iocontracts.SupportReasonStepTooHigh,
		},
		{
			name:  "extent above its solid-state answer",
			value: iocontracts.SupportValue{Dimension: iocontracts.SupportAnswerMeaning, Value: string(iocontracts.AnswerExtent)},
			step:  2,
			want:  iocontracts.SupportReasonStepTooHigh,
		},
		{
			name:  "clue type above every constructible step",
			value: iocontracts.SupportValue{Dimension: iocontracts.SupportClueType, Value: string(iocontracts.ClueProvenance)},
			step:  6,
			want:  iocontracts.SupportReasonStepTooHigh,
		},
		{
			name:  "distance below its reference condition",
			value: iocontracts.SupportValue{Dimension: iocontracts.SupportAnswerMeaning, Value: string(iocontracts.AnswerDistance)},
			step:  2,
			want:  iocontracts.SupportReasonReferenceEntity,
		},
		{
			name:  "length below the step a clue needs",
			value: iocontracts.SupportValue{Dimension: iocontracts.SupportAnswerMeaning, Value: string(iocontracts.AnswerLength)},
			step:  1,
			want:  iocontracts.SupportReasonStepTooLow,
		},
		{
			name:  "category no fixture carries",
			value: iocontracts.SupportValue{Dimension: iocontracts.SupportTargetCategory, Value: string(iocontracts.TargetCadQuerySelectorResult)},
			step:  1,
			want:  iocontracts.SupportReasonTargetNotIdentifiable,
		},
	}
	for _, testCase := range cases {
		got, err := supportReasonFor(testCase.value, testCase.step, iocontracts.ScopeP1, censuses)
		if err != nil {
			t.Fatalf("%s: %v", testCase.name, err)
		}
		if got != testCase.want {
			t.Fatalf("%s: reason = %s, want %s", testCase.name, got, testCase.want)
		}
	}
}
