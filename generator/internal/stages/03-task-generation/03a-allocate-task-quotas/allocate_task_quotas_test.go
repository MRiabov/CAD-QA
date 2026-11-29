package allocate_task_quotas

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// graphSpec describes one synthetic CAD graph the plan tests read.
type graphSpec struct {
	programID   string
	programSHA  string
	identity    string
	family      string
	volume      float64
	faceAreas   []float64
	edgeLengths []float64
	pointProbe  bool
	extent      *iocontracts.BoundingBox
}

// graphKeys is the entity set of one synthetic graph.
type graphKeys struct {
	state uuid.UUID
	faces []uuid.UUID
	edges []uuid.UUID
}

func fixtureKey(name string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name))
}

func fixtureProgramID(spec graphSpec) string {
	if spec.programID != "" {
		return spec.programID
	}
	return "cadqaprog:" + spec.programSHA
}

func fixtureIdentity(spec graphSpec) string {
	if spec.identity != "" {
		return spec.identity
	}
	return "graph-" + spec.programSHA
}

// programGraphFor names the shard directory a fixture program lives in.
func programGraphFor(spec graphSpec, directory string) ProgramGraph {
	return ProgramGraph{
		ProgramID:                fixtureProgramID(spec),
		ProgramSHA256:            spec.programSHA,
		CadevolveProgramFamilyID: spec.family,
		GraphDirectory:           directory,
	}
}

// graphFixtureRows builds the three graph tables of one synthetic program.
func graphFixtureRows(spec graphSpec) ([]iocontracts.CADGraphEntity, []iocontracts.GraphRelation, []iocontracts.GraphMeasurement, graphKeys) {
	programID := fixtureProgramID(spec)
	identity := fixtureIdentity(spec)
	stateID := "state-" + spec.programSHA
	state := fixtureKey(spec.programSHA + "|state")
	keys := graphKeys{state: state}
	nodes := []iocontracts.CADGraphEntity{
		{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: fixtureKey(spec.programSHA + "|script"),
			EntityType: iocontracts.CADGraphEntityCadQueryScript, LocalID: "script",
			Attributes: iocontracts.CADGraphEntityAttributes{CadQueryScript: &iocontracts.CadQueryScriptAttributes{
				ProgramSHA256: spec.programSHA, GraphIdentitySHA256: identity,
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
	measurements := []iocontracts.GraphMeasurement{scalarMeasurement(programID, state, iocontracts.MeasureVolume, spec.volume)}
	if spec.extent != nil {
		measurements = append(measurements, boxMeasurement(programID, state, *spec.extent))
	}
	for index, area := range spec.faceAreas {
		key := fixtureKey(fmt.Sprintf("%s|face|%d", spec.programSHA, index))
		keys.faces = append(keys.faces, key)
		nodes = append(nodes, iocontracts.CADGraphEntity{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: key,
			EntityType: iocontracts.CADGraphEntityFace, LocalID: fmt.Sprintf("face-%d", index), StateID: &stateID,
			Attributes: iocontracts.CADGraphEntityAttributes{Face: &iocontracts.FaceAttributes{
				FaceSurfaceKind: iocontracts.FaceSurfacePlane,
				Position:        []iocontracts.FramePosition{iocontracts.PositionMaxZ},
			}},
		})
		measurements = append(measurements, scalarMeasurement(programID, key, iocontracts.MeasureArea, area))
	}
	for index, length := range spec.edgeLengths {
		key := fixtureKey(fmt.Sprintf("%s|edge|%d", spec.programSHA, index))
		keys.edges = append(keys.edges, key)
		nodes = append(nodes, iocontracts.CADGraphEntity{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: key,
			EntityType: iocontracts.CADGraphEntityEdge, LocalID: fmt.Sprintf("edge-%d", index), StateID: &stateID,
			Attributes: iocontracts.CADGraphEntityAttributes{Edge: &iocontracts.EdgeAttributes{
				EdgeCurveKind: iocontracts.CurveLine,
			}},
		})
		measurements = append(measurements, scalarMeasurement(programID, key, iocontracts.MeasureLength, length))
	}
	relations := []iocontracts.GraphRelation{
		graphRelation(programID, keys.faces[0], keys.edges[0], iocontracts.RelHasEdge),
		graphRelation(programID, keys.faces[0], keys.faces[1], iocontracts.RelAdjacentTo),
	}
	if spec.pointProbe {
		probe := fixtureKey(spec.programSHA + "|probe")
		nodes = append(nodes, iocontracts.CADGraphEntity{
			ProgramID: programID, GraphSchemaVersion: "test", EntityKey: probe,
			EntityType: iocontracts.CADGraphEntityPointProbe, LocalID: "probe",
			Attributes: iocontracts.CADGraphEntityAttributes{PointProbe: &iocontracts.PointProbeAttributes{
				ProbeIndex: 0, IsInside: true, Classifier: iocontracts.ProbeClassifierIsInside,
			}},
		})
		relations = append(relations, graphRelation(programID, state, probe, iocontracts.RelHasPointProbe))
	}
	return nodes, relations, measurements, keys
}

// writeGraphFixture writes one program into its own 02c-style part.
func writeGraphFixture(t *testing.T, root string, spec graphSpec) (ProgramGraph, graphKeys) {
	t.Helper()
	nodes, relations, measurements, keys := graphFixtureRows(spec)
	directory := filepath.Join(root, spec.programSHA)
	writeGraphPart(t, filepath.Join(directory, "nodes.parquet"), nodes)
	writeGraphPart(t, filepath.Join(directory, "relations.parquet"), relations)
	writeGraphPart(t, filepath.Join(directory, "measurements.parquet"), measurements)
	return programGraphFor(spec, directory), keys
}

// writeGraphShardFixture writes several programs into one 02c-style shard part,
// which is how 02c lays out a full pool.
func writeGraphShardFixture(t *testing.T, root, name string, specs []graphSpec) (string, []ProgramGraph) {
	t.Helper()
	directory := filepath.Join(root, name)
	var nodes []iocontracts.CADGraphEntity
	var relations []iocontracts.GraphRelation
	var measurements []iocontracts.GraphMeasurement
	programs := make([]ProgramGraph, 0, len(specs))
	for _, spec := range specs {
		specNodes, specRelations, specMeasurements, _ := graphFixtureRows(spec)
		nodes = append(nodes, specNodes...)
		relations = append(relations, specRelations...)
		measurements = append(measurements, specMeasurements...)
		programs = append(programs, programGraphFor(spec, directory))
	}
	writeGraphPart(t, filepath.Join(directory, "nodes.parquet"), nodes)
	writeGraphPart(t, filepath.Join(directory, "relations.parquet"), relations)
	writeGraphPart(t, filepath.Join(directory, "measurements.parquet"), measurements)
	return directory, programs
}

func scalarMeasurement(programID string, subject uuid.UUID, measurementKind iocontracts.MeasurementType, value float64) iocontracts.GraphMeasurement {
	return iocontracts.GraphMeasurement{
		ProgramID: programID, GraphSchemaVersion: "test",
		MeasurementID:    fixtureKey(programID + "|" + subject.String() + "|" + string(measurementKind)),
		SubjectEntityKey: subject, MeasurementType: measurementKind,
		Value:        iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueScalar, Scalar: &value},
		Unit:         unitForMeasurement(measurementKind),
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: "test",
	}
}

func boxMeasurement(programID string, subject uuid.UUID, box iocontracts.BoundingBox) iocontracts.GraphMeasurement {
	return iocontracts.GraphMeasurement{
		ProgramID: programID, GraphSchemaVersion: "test",
		MeasurementID:    fixtureKey(programID + "|" + subject.String() + "|bounding_box"),
		SubjectEntityKey: subject, MeasurementType: iocontracts.MeasureBoundingBox,
		Value:        iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueBoundingBox, BoundingBox: &box},
		Unit:         iocontracts.UnitMillimetre,
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: "test",
	}
}

func unitForMeasurement(measurementKind iocontracts.MeasurementType) iocontracts.MeasurementUnit {
	switch measurementKind {
	case iocontracts.MeasureVolume:
		return iocontracts.UnitCubicMillimetre
	case iocontracts.MeasureArea:
		return iocontracts.UnitSquareMillimetre
	default:
		return iocontracts.UnitMillimetre
	}
}

func graphRelation(programID string, from, to uuid.UUID, relationKind iocontracts.RelationType) iocontracts.GraphRelation {
	return iocontracts.GraphRelation{
		ProgramID: programID, GraphSchemaVersion: "test",
		RelationID: from, FromEntityKey: from, ToEntityKey: to, RelationType: relationKind,
		EvidenceKind: iocontracts.EvidenceDerived, EvidenceRule: "test",
	}
}

func writeGraphPart[T any](t *testing.T, path string, rows []T) {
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

func floatPtr(value float64) *float64 { return &value }

// testBalancePolicy is a small readable policy for the M2 plan tests.
func testBalancePolicy(tasks int) shared.BalancePolicy {
	return shared.BalancePolicy{
		Version: 1,
		Release: shared.ReleaseBalancePolicy{
			TasksMin:                tasks,
			ProgramsMin:             1,
			BuiltShapeMinShare:      0.95,
			ThreeOrMoreStepMinShare: 0.80,
			CadModelMaxShare:        0.01,
			ShareTolerance:          0.01,
			Splits: map[shared.Split]float64{
				shared.SplitTrain:      0.70,
				shared.SplitValidation: 0.15,
				shared.SplitTest:       0.15,
			},
			DistinctAnswerMin:     1,
			CorrectAnswerMaxShare: 0.01,
		},
		TaskReasoningStepShare:           map[int]float64{1: 0.05, 2: 0.10, 3: 0.30, 4: 0.25, 5: 0.15, 6: 0.07, 7: 0.04, 8: 0.02, 9: 0.01, 10: 0.01},
		TaskReasoningStepShareP0Fallback: map[int]float64{1: 0.05, 2: 0.15, 3: 0.40, 4: 0.25, 5: 0.15},
		Expansion:                        shared.ExpansionBalancePolicy{Rounds: 3, GrowthSharePerRound: 0.20},
		Construction: shared.ConstructionBalancePolicy{
			AttemptMultiplier:              1.5,
			HighRejectionAttemptMultiplier: 2.0,
		},
		Dimensions: map[string]shared.DimensionBalancePolicy{
			"target_category": {Max: floatPtr(0.25)},
			"clue_type":       {Max: floatPtr(0.25)},
			"answer_format":   {Min: floatPtr(0.05), Max: floatPtr(0.25)},
			"answer_meaning":  {Min: floatPtr(0.01), Max: floatPtr(0.10)},
			"clue_reduction_form": {
				Severe: &shared.SevereBalancePolicy{Below: 0.25, Above: 4.0},
				Target: &shared.DimensionTarget{Equal: true},
			},
		},
	}
}

func readPlan(t *testing.T, path string) iocontracts.TaskQuotaPlan {
	t.Helper()
	rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](path)
	if err != nil {
		t.Fatalf("read plan: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("plan part has %d rows, want 1", len(rows))
	}
	return rows[0]
}

func TestCensusDerivation(t *testing.T) {
	root := t.TempDir()
	program, keys := writeGraphFixture(t, root, graphSpec{
		programSHA:  "census-program",
		family:      "family-a",
		volume:      24,
		faceAreas:   []float64{4, 6, 8},
		edgeLengths: []float64{4, 5, 6},
		pointProbe:  true,
	})
	graphs, err := loadShardCensusGraphs(context.Background(), program.GraphDirectory, []ProgramGraph{program})
	if err != nil {
		t.Fatalf("load census graph: %v", err)
	}
	census, err := deriveCensus(graphs[program.ProgramSHA256])
	if err != nil {
		t.Fatalf("derive census: %v", err)
	}
	if got, want := census.TargetCategories, []iocontracts.TargetCategory{
		iocontracts.TargetSolidState, iocontracts.TargetFace, iocontracts.TargetEdge,
	}; !equalSlice(got, want) {
		t.Fatalf("target_categories = %v, want %v", got, want)
	}
	if got, want := census.AnswerMeanings, []iocontracts.AnswerMeaning{
		iocontracts.AnswerArea, iocontracts.AnswerLength, iocontracts.AnswerMembership,
		iocontracts.AnswerVolume,
	}; !equalSlice(got, want) {
		t.Fatalf("answer_meanings = %v, want %v", got, want)
	}
	if census.EntityCounts[iocontracts.TargetSolidState] != 1 ||
		census.EntityCounts[iocontracts.TargetFace] != len(keys.faces) ||
		census.EntityCounts[iocontracts.TargetEdge] != len(keys.edges) {
		t.Fatalf("entity_counts = %v", census.EntityCounts)
	}
	assertBound(t, census, iocontracts.TargetSolidState, iocontracts.AnswerVolume, 1)
	assertBound(t, census, iocontracts.TargetSolidState, iocontracts.AnswerMembership, 1)
	assertBound(t, census, iocontracts.TargetFace, iocontracts.AnswerArea, 3)
	assertBound(t, census, iocontracts.TargetEdge, iocontracts.AnswerLength, 3)
	if census.StatesWithPointProbe != 1 {
		t.Fatalf("states_with_point_probe = %d, want 1", census.StatesWithPointProbe)
	}
	if got := len(census.ClueConstructors); got != 6 {
		t.Fatalf("clue_constructors = %d, want 6: %v", got, census.ClueConstructors)
	}
}

// TestCensusIdentityStepsExcludeTheAnswerStep pins the identity bound: the
// choice is the answer step, so n candidates carry at most n-1 clue steps.
func TestCensusIdentityStepsExcludeTheAnswerStep(t *testing.T) {
	root := t.TempDir()
	program, keys := writeGraphFixture(t, root, graphSpec{
		programSHA:  "identity-steps",
		family:      "family-a",
		volume:      24,
		faceAreas:   []float64{1, 2, 3, 4, 5},
		edgeLengths: []float64{4},
	})
	graph, err := loadShardCensusGraphs(context.Background(), program.GraphDirectory, []ProgramGraph{program})
	if err != nil {
		t.Fatalf("load census graph: %v", err)
	}
	if len(keys.faces) != 5 {
		t.Fatalf("fixture has %d faces, want 5", len(keys.faces))
	}
	census, err := deriveCensus(graph[program.ProgramSHA256])
	if err != nil {
		t.Fatalf("derive census: %v", err)
	}
	assertBound(t, census, iocontracts.TargetFace, iocontracts.AnswerIdentity, 4)
}

// TestCensusReadsTheBoundingBoxArm pins the shard projection: the loader keeps
// the bounding box arm, so an extent answer still produces a step bound.
func TestCensusReadsTheBoundingBoxArm(t *testing.T) {
	root := t.TempDir()
	box := iocontracts.BoundingBox{
		Min: iocontracts.Point3D{X: -1, Y: -2, Z: -3},
		Max: iocontracts.Point3D{X: 1, Y: 2, Z: 3},
	}
	program, _ := writeGraphFixture(t, root, graphSpec{
		programSHA:  "extent-program",
		family:      "family-a",
		volume:      24,
		faceAreas:   []float64{1, 2},
		edgeLengths: []float64{1},
		extent:      &box,
	})
	graphs, err := loadShardCensusGraphs(context.Background(), program.GraphDirectory, []ProgramGraph{program})
	if err != nil {
		t.Fatalf("load census graph: %v", err)
	}
	census, err := deriveCensus(graphs[program.ProgramSHA256])
	if err != nil {
		t.Fatalf("derive census: %v", err)
	}
	assertBound(t, census, iocontracts.TargetSolidState, iocontracts.AnswerExtent, 1)
}

func TestPlanKeepsTheP0CellsAtTheirSupportedSteps(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{}
	for _, spec := range []graphSpec{
		{programSHA: "program-a", family: "family-a", volume: 24, faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6}},
		{programSHA: "program-b", family: "family-b", volume: 30, faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{2, 3, 4}},
		{programSHA: "program-c", family: "family-c", volume: 12, faceAreas: []float64{1, 2, 3}, edgeLengths: []float64{1, 1, 2}},
	} {
		program, _ := writeGraphFixture(t, root, spec)
		programs = append(programs, program)
	}
	policy := testBalancePolicy(3000)
	path := filepath.Join(root, "plan.parquet")
	output, err := Run(context.Background(), Input{
		Programs:               programs,
		Balance:                policy,
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             path,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("run 03a: %v", err)
	}
	if output.FamilyCount != 3 {
		t.Fatalf("family_count = %d, want 3", output.FamilyCount)
	}
	plan := readPlan(t, path)
	if plan.PlanVersion != PlanVersion || plan.ParentPlanVersion == nil || *plan.ParentPlanVersion != ParentPlanVersion {
		t.Fatalf("plan version = %d, parent = %v", plan.PlanVersion, plan.ParentPlanVersion)
	}
	total := 0
	for step, quota := range plan.TaskReasoningStepQuotas {
		total += quota
		if step < 1 || step > p0MaxPlanStep {
			t.Fatalf("plan names step %d above the P0 maximum", step)
		}
	}
	if total != policy.Release.TasksMin {
		t.Fatalf("step quotas sum to %d, want %d", total, policy.Release.TasksMin)
	}
	assertP0Cells(t, plan.QuotaTargets)
	if got := len(plan.ProgramCensus); got != 3 {
		t.Fatalf("program_census = %d entries, want 3", got)
	}
	for _, entry := range plan.ProgramCensus {
		if entry.GraphIdentitySHA256 == "" {
			t.Fatalf("census entry %s has no graph identity", entry.ProgramSHA256)
		}
		if len(entry.Census.MaxTaskReasoningStepCount) == 0 {
			t.Fatalf("census entry %s has no step bounds", entry.ProgramSHA256)
		}
	}
	assertFamilyAssignments(t, plan, policy)
	if plan.Subset[1] != iocontracts.SubsetWarmup || plan.Subset[2] != iocontracts.SubsetMain || plan.Subset[3] != iocontracts.SubsetMain {
		t.Fatalf("subset = %v", plan.Subset)
	}
}

func TestPlanRespectsTheCensusStepBound(t *testing.T) {
	root := t.TempDir()
	twoArea, _ := writeGraphFixture(t, root, graphSpec{
		programSHA: "two-area", family: "two-area-family", volume: 10,
		faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{1, 2, 3},
	})
	path := filepath.Join(root, "plan.parquet")
	if _, err := Run(context.Background(), Input{
		Programs:               []ProgramGraph{twoArea},
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             path,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}); err != nil {
		t.Fatalf("run 03a: %v", err)
	}
	plan := readPlan(t, path)
	assignment := plan.FamilyAssignment["two-area-family"]
	for _, target := range assignment.QuotaTargets {
		if target.TaskReasoningStepCount != 3 {
			continue
		}
		if target.QuotaDimension == iocontracts.DimensionAnswerMeaning && target.DimensionValue == string(iocontracts.AnswerArea) {
			t.Fatalf("the family's two distinct face areas produced a step-3 area target")
		}
		if target.QuotaDimension == iocontracts.DimensionTargetCategory && target.DimensionValue == string(iocontracts.TargetFace) {
			t.Fatalf("the family's two distinct face areas produced a step-3 face target")
		}
	}
	edgeAtThree := false
	for _, target := range assignment.QuotaTargets {
		if target.TaskReasoningStepCount == 3 &&
			target.QuotaDimension == iocontracts.DimensionAnswerMeaning &&
			target.DimensionValue == string(iocontracts.AnswerLength) {
			edgeAtThree = true
		}
	}
	if !edgeAtThree {
		t.Fatalf("the family's three distinct edge lengths produced no step-3 length target")
	}
}

func TestPlanIsDeterministic(t *testing.T) {
	root := t.TempDir()
	program, _ := writeGraphFixture(t, root, graphSpec{
		programSHA: "deterministic", family: "family-a", volume: 24,
		faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6},
	})
	path := filepath.Join(root, "plan.parquet")
	input := Input{
		Programs:               []ProgramGraph{program},
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             path,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}
	if _, err := Run(context.Background(), input); err != nil {
		t.Fatalf("first run: %v", err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read first plan: %v", err)
	}
	if _, err := Run(context.Background(), input); err != nil {
		t.Fatalf("second run: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read second plan: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("the same inputs produced different plan bytes")
	}
	changed := input
	changed.PlanSeed = 8
	if _, err := Run(context.Background(), changed); err != nil {
		t.Fatalf("seeded run: %v", err)
	}
	third, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded plan: %v", err)
	}
	if bytes.Equal(first, third) {
		t.Fatalf("a changed seed produced the same plan bytes")
	}
}

func TestPerProgramTaskQuota(t *testing.T) {
	cases := []struct {
		tasks   int
		usable  int
		want    int
		comment string
	}{
		{10000, 80, 100, "the one-percent cap binds"},
		{10000, 3, 100, "the one-percent cap binds over a small pool"},
		{3000, 3, 30, "the one-percent cap binds"},
		{300, 3, 3, "the average term binds"},
	}
	for _, test := range cases {
		if got := perProgramTaskQuota(test.tasks, test.usable); got != test.want {
			t.Fatalf("perProgramTaskQuota(%d, %d) = %d, want %d (%s)", test.tasks, test.usable, got, test.want, test.comment)
		}
	}
}

func TestLargestRemainderSumsToTotal(t *testing.T) {
	weights := map[string]float64{"train": 0.70, "validation": 0.15, "test": 0.15}
	counts := largestRemainder(10001, weights, 7, "split")
	total := 0
	for _, count := range counts {
		total += count
	}
	if total != 10001 {
		t.Fatalf("largest remainder allocated %d, want 10001", total)
	}
	again := largestRemainder(10001, weights, 7, "split")
	for key, count := range counts {
		if again[key] != count {
			t.Fatalf("largest remainder is not deterministic: %v then %v", counts, again)
		}
	}
}

func assertP0Cells(t *testing.T, targets []iocontracts.QuotaTarget) {
	t.Helper()
	byStep := map[int]map[string][]string{}
	for _, target := range targets {
		if target.TaskReasoningStepCount < 1 || target.TaskReasoningStepCount > p0MaxPlanStep {
			t.Fatalf("quota target step %d is outside the P0 range", target.TaskReasoningStepCount)
		}
		switch target.QuotaDimension {
		case iocontracts.DimensionTargetCategory:
			if !isP0Category(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 category %q", target.DimensionValue)
			}
		case iocontracts.DimensionAnswerMeaning:
			if !isP0Meaning(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 answer meaning %q", target.DimensionValue)
			}
		case iocontracts.DimensionAnswerFormat:
			if !isP0Format(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 answer format %q", target.DimensionValue)
			}
		case iocontracts.DimensionClueType:
			if !isP0ClueType(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 clue type %q", target.DimensionValue)
			}
		case iocontracts.DimensionClueReductionForm:
			if target.DimensionValue != string(iocontracts.ReductionFiltered) &&
				target.DimensionValue != string(iocontracts.ReductionSelectedInEarlierClue) {
				t.Fatalf("quota target names non-P0 clue reduction form %q", target.DimensionValue)
			}
		}
		step := byStep[target.TaskReasoningStepCount]
		if step == nil {
			step = map[string][]string{}
			byStep[target.TaskReasoningStepCount] = step
		}
		step[string(target.QuotaDimension)] = append(step[string(target.QuotaDimension)], target.DimensionValue)
	}
	assertValues(t, byStep[1][string(iocontracts.DimensionTargetCategory)], []string{string(iocontracts.TargetSolidState)})
	assertValues(t, byStep[1][string(iocontracts.DimensionAnswerMeaning)], []string{string(iocontracts.AnswerVolume)})
	assertValues(t, byStep[1][string(iocontracts.DimensionAnswerFormat)], []string{string(iocontracts.FormatNumber)})
	assertValues(t, byStep[2][string(iocontracts.DimensionTargetCategory)], []string{string(iocontracts.TargetEdge), string(iocontracts.TargetFace)})
	assertValues(t, byStep[2][string(iocontracts.DimensionAnswerMeaning)], []string{string(iocontracts.AnswerArea), string(iocontracts.AnswerLength)})
	assertValues(t, byStep[3][string(iocontracts.DimensionTargetCategory)], []string{string(iocontracts.TargetEdge), string(iocontracts.TargetFace)})
	assertValues(t, byStep[3][string(iocontracts.DimensionAnswerMeaning)], []string{string(iocontracts.AnswerArea), string(iocontracts.AnswerLength)})
	assertValues(t, byStep[2][string(iocontracts.DimensionClueType)], []string{
		string(iocontracts.ClueComparison), string(iocontracts.ClueProperty), string(iocontracts.ClueRelation),
	})
	assertValues(t, byStep[2][string(iocontracts.DimensionClueReductionForm)], []string{
		string(iocontracts.ReductionFiltered), string(iocontracts.ReductionSelectedInEarlierClue),
	})
	if len(byStep[1][string(iocontracts.DimensionClueType)]) != 0 {
		t.Fatalf("step 1 carries clue type targets: %v", byStep[1])
	}
}

func assertFamilyAssignments(t *testing.T, plan iocontracts.TaskQuotaPlan, policy shared.BalancePolicy) {
	t.Helper()
	if len(plan.FamilyAssignment) != len(plan.FamilyProfiles) {
		t.Fatalf("family_assignment has %d entries, family_profiles has %d", len(plan.FamilyAssignment), len(plan.FamilyProfiles))
	}
	splitFamilies := map[iocontracts.Split]int{}
	for family, assignment := range plan.FamilyAssignment {
		splitFamilies[assignment.Split]++
		familyProfile, ok := plan.FamilyProfiles[family]
		if !ok {
			t.Fatalf("family %s has no family profile", family)
		}
		if familyProfile.Split == nil || *familyProfile.Split != assignment.Split {
			t.Fatalf("family %s split = %v, assignment = %s", family, familyProfile.Split, assignment.Split)
		}
		if assignment.TaskQuota > familyProfile.FamilyTaskCapacity {
			t.Fatalf("family %s task quota %d exceeds capacity %d", family, assignment.TaskQuota, familyProfile.FamilyTaskCapacity)
		}
		stepTotal := 0
		for step, quota := range assignment.TaskReasoningStepQuotas {
			stepTotal += quota
			budget := 0
			for _, entry := range plan.ConstructionAttemptBudgets {
				if entry.CadevolveProgramFamilyID == family && entry.TaskReasoningStepCount == step {
					budget = entry.AttemptBudget
				}
			}
			want := attemptBudget(quota, policy.Construction.AttemptMultiplier)
			if budget != want {
				t.Fatalf("family %s step %d budget = %d, want %d", family, step, budget, want)
			}
		}
		if stepTotal != assignment.TaskQuota {
			t.Fatalf("family %s step quotas sum to %d, task quota is %d", family, stepTotal, assignment.TaskQuota)
		}
	}
	for _, split := range splitOrder() {
		if splitFamilies[split] == 0 {
			t.Fatalf("split %s has no family: %v", split, splitFamilies)
		}
	}
	for _, quota := range plan.ClueQuotas {
		found := false
		for _, target := range plan.QuotaTargets {
			if target.TaskReasoningStepCount != quota.TaskReasoningStepCount ||
				target.QuotaDimension != iocontracts.DimensionClueType ||
				target.DimensionValue != string(quota.ClueType) {
				continue
			}
			found = true
			if target.Minimum != quota.Minimum || target.QuotaTargetCount != quota.TargetCount || target.Maximum != quota.Maximum {
				t.Fatalf("clue quota %v disagrees with its target %v", quota, target)
			}
		}
		if !found {
			t.Fatalf("clue quota %v has no clue type target", quota)
		}
	}
}

func assertBound(t *testing.T, census iocontracts.ProgramCapabilityCensus, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, want int) {
	t.Helper()
	for _, bound := range census.MaxTaskReasoningStepCount {
		if bound.TargetCategory == category && bound.AnswerMeaning == meaning {
			if bound.MaxSteps != want {
				t.Fatalf("%s/%s max steps = %d, want %d", category, meaning, bound.MaxSteps, want)
			}
			return
		}
	}
	t.Fatalf("census has no %s/%s bound", category, meaning)
}

func assertValues(t *testing.T, got, want []string) {
	t.Helper()
	sorted := append([]string(nil), got...)
	sort.Strings(sorted)
	if !equalSlice(sorted, want) {
		t.Fatalf("values = %v, want %v", sorted, want)
	}
}

func isP0Category(value string) bool {
	switch iocontracts.TargetCategory(value) {
	case iocontracts.TargetSolidState, iocontracts.TargetFace, iocontracts.TargetEdge,
		iocontracts.TargetVertex, iocontracts.TargetFeature, iocontracts.TargetOperation,
		iocontracts.TargetCadQueryProfile, iocontracts.TargetRegion:
		return true
	default:
		return false
	}
}

func isP0Meaning(value string) bool {
	switch iocontracts.AnswerMeaning(value) {
	case iocontracts.AnswerIdentity, iocontracts.AnswerVolume, iocontracts.AnswerArea,
		iocontracts.AnswerLength, iocontracts.AnswerCount, iocontracts.AnswerMembership,
		iocontracts.AnswerPosition, iocontracts.AnswerExtent,
		iocontracts.AnswerMaterialChange, iocontracts.AnswerTopologyChange:
		return true
	default:
		return false
	}
}

func isP0Format(value string) bool {
	switch iocontracts.AnswerFormat(value) {
	case iocontracts.FormatNumber, iocontracts.FormatInteger, iocontracts.FormatBoolean,
		iocontracts.FormatCoordinate, iocontracts.FormatBoundingBox,
		iocontracts.FormatMultipleChoice:
		return true
	default:
		return false
	}
}

func isP0ClueType(value string) bool {
	switch iocontracts.ClueType(value) {
	case iocontracts.ClueProperty, iocontracts.ClueRelation,
		iocontracts.ClueComparison, iocontracts.ClueProvenance:
		return true
	default:
		return false
	}
}

func equalSlice[T comparable](left, right []T) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
