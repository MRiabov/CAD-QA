package allocate_task_quotas

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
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
		graphRelation(programID, keys.faces[1], keys.edges[0], iocontracts.RelHasEdge),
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

// testBalancePolicy is a small readable policy for the plan tests.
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
			CandidateOversampling:   2,
			RepairSwaps:             10,
			Splits: map[shared.Split]float64{
				shared.SplitTrain:      0.70,
				shared.SplitValidation: 0.15,
				shared.SplitTest:       0.15,
			},
			DistinctAnswerMin:     1,
			CorrectAnswerMaxShare: 0.01,
		},
		TaskReasoningStepShare: map[int]float64{1: 0.05, 2: 0.10, 3: 0.30, 4: 0.25, 5: 0.15, 6: 0.07, 7: 0.04, 8: 0.02, 9: 0.01, 10: 0.01},
		Expansion:              shared.ExpansionBalancePolicy{Rounds: 3, GrowthSharePerRound: 0.20},
		Fill: shared.FillBalancePolicy{
			BatchSize: 64, MaxRounds: 5, MaxTotalAttempts: 10000, MaxTotalExpansions: 100000,
			AttemptBudget: 2, SearchBudget: 2000, ExplorationBudget: 1,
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

func planFixture(t *testing.T, tasks int) (string, iocontracts.TaskQuotaPlan, shared.BalancePolicy) {
	t.Helper()
	root := t.TempDir()
	programs := []ProgramGraph{}
	for _, spec := range []graphSpec{
		{programSHA: "program-a", family: "family-a", volume: 24, faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6}, pointProbe: true},
		{programSHA: "program-b", family: "family-b", volume: 30, faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{2, 3, 4}},
		{programSHA: "program-c", family: "family-c", volume: 12, faceAreas: []float64{1, 2, 3}, edgeLengths: []float64{1, 1, 2}},
	} {
		program, _ := writeGraphFixture(t, root, spec)
		programs = append(programs, program)
	}
	policy := testBalancePolicy(tasks)
	path := filepath.Join(root, "plan.parquet")
	if _, err := Run(context.Background(), withSupport(t, root, Input{
		Programs:               programs,
		Balance:                policy,
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             path,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, programs)); err != nil {
		t.Fatalf("run 03a: %v", err)
	}
	return root, readPlan(t, path), policy
}

// TestPlanAllocatesReleaseAndCandidateTargets pins the two target levels:
// release.tasks_min is the release target, the candidate target is the
// oversampled pool, and each split's step quotas sum exactly to its target.
func TestPlanAllocatesReleaseAndCandidateTargets(t *testing.T) {
	_, plan, policy := planFixture(t, 3000)
	if plan.ReleaseTaskCount != policy.Release.TasksMin {
		t.Fatalf("release_task_count = %d, want %d", plan.ReleaseTaskCount, policy.Release.TasksMin)
	}
	wantCandidate := candidateTaskTarget(policy.Release.TasksMin, policy.Release.CandidateOversampling)
	if plan.CandidateTaskTarget != wantCandidate || plan.CandidateOversampling != 2 {
		t.Fatalf("candidate target = %d (oversampling %g), want %d", plan.CandidateTaskTarget, plan.CandidateOversampling, wantCandidate)
	}
	releaseSplitTotal := 0
	candidateSplitTotal := 0
	planMaxStep := 0
	for _, split := range splitOrder() {
		releaseTotal := 0
		for step, quota := range plan.ReleaseStepQuotas[split] {
			releaseTotal += quota
			if step > planMaxStep {
				planMaxStep = step
			}
		}
		candidateTotal := 0
		for step, quota := range plan.CandidateStepQuotas[split] {
			candidateTotal += quota
			if step > planMaxStep {
				planMaxStep = step
			}
		}
		releaseSplitTotal += releaseTotal
		candidateSplitTotal += candidateTotal
	}
	if releaseSplitTotal != policy.Release.TasksMin {
		t.Fatalf("release step quotas sum to %d, want %d", releaseSplitTotal, policy.Release.TasksMin)
	}
	if candidateSplitTotal != wantCandidate {
		t.Fatalf("candidate step quotas sum to %d, want %d", candidateSplitTotal, wantCandidate)
	}
	if plan.MaxTaskReasoningStepCount != planMaxStep {
		t.Fatalf("max step = %d, want the highest planned step %d", plan.MaxTaskReasoningStepCount, planMaxStep)
	}
	// The in-scope weights are the 5/10/30/25/15 proportions normalized to 100%.
	if shares, err := stepShares(policy, []int{1, 2, 3, 4, 5}); err != nil {
		t.Fatalf("step shares: %v", err)
	} else if got := shares[5]; got < 0.176 || got > 0.177 {
		t.Fatalf("normalized step 5 share = %f, want about 0.1765", got)
	}
}

// TestPlanAssignsFamilyTaskCapacityNotQuota pins TG-20/TG-22: a family gets a split
// and a capacity, never a task quota, Task reasoning step quota, or attempt budget.
func TestPlanAssignsFamilyTaskCapacityNotQuota(t *testing.T) {
	_, plan, policy := planFixture(t, 3000)
	if len(plan.FamilyAssignment) != len(plan.FamilyProfiles) {
		t.Fatalf("family_assignment has %d entries, family_profiles has %d", len(plan.FamilyAssignment), len(plan.FamilyProfiles))
	}
	cap := programTaskCap(policy)
	for family, assignment := range plan.FamilyAssignment {
		capabilityProfile, ok := plan.FamilyProfiles[family]
		if !ok {
			t.Fatalf("family %s has no capabilityProfile", family)
		}
		if capabilityProfile.Split == nil || *capabilityProfile.Split != assignment.Split {
			t.Fatalf("family %s split = %v, assignment = %s", family, capabilityProfile.Split, assignment.Split)
		}
		if assignment.FamilyTaskCapacity != assignment.ProgramCount*cap {
			t.Fatalf("family %s capacity = %d, want %d", family, assignment.FamilyTaskCapacity, assignment.ProgramCount*cap)
		}
		if capabilityProfile.FamilyTaskCapacity != assignment.FamilyTaskCapacity {
			t.Fatalf("family %s capabilityProfile capacity = %d, assignment = %d", family, capabilityProfile.FamilyTaskCapacity, assignment.FamilyTaskCapacity)
		}
	}
	if got := programTaskCap(policy); got != 30 {
		t.Fatalf("program task cap = %d, want 30 (1%% of 3000)", got)
	}
}

// TestTargetLedgerInitializesOneRowPerTarget pins the single-count contract:
// the plan holds the target and the ledger holds one live row with accepted = 0
// and remaining = candidate target.
func TestTargetLedgerInitializesOneRowPerTarget(t *testing.T) {
	root, plan, _ := planFixture(t, 3000)
	ledger, err := readTargetLedger(filepath.Join(root, "target-ledger.json"))
	if err != nil {
		t.Fatalf("read target ledger: %v", err)
	}
	if ledger.PlanVersion != plan.PlanVersion {
		t.Fatalf("ledger plan version = %d, want %d", ledger.PlanVersion, plan.PlanVersion)
	}
	if ledger.ProgramAttempts == nil || len(ledger.ProgramAttempts) != 0 {
		t.Fatalf("ledger starts with program_attempts %v, want an empty map", ledger.ProgramAttempts)
	}
	seen := map[iocontracts.QuotaTargetRef]struct{}{}
	targets := map[iocontracts.QuotaTargetRef]iocontracts.QuotaTarget{}
	for _, target := range plan.QuotaTargets {
		if target.CandidateTargetCount <= 0 {
			continue
		}
		ref := quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue)
		targets[ref] = target
	}
	for _, row := range ledger.Rows {
		if _, duplicate := seen[row.QuotaTarget]; duplicate {
			t.Fatalf("ledger repeats target %+v", row.QuotaTarget)
		}
		seen[row.QuotaTarget] = struct{}{}
		target, ok := targets[row.QuotaTarget]
		if !ok {
			t.Fatalf("ledger row %+v has no plan target", row.QuotaTarget)
		}
		if row.AcceptedCount != 0 {
			t.Fatalf("ledger row %+v starts at accepted %d, want 0", row.QuotaTarget, row.AcceptedCount)
		}
		if row.RemainingCount > target.CandidateTargetCount {
			t.Fatalf("ledger row %+v starts at remaining %d, above its candidate target %d", row.QuotaTarget, row.RemainingCount, target.CandidateTargetCount)
		}
		if row.RemainingCount != target.CandidateTargetCount && row.AllocationDetail == nil {
			t.Fatalf("ledger row %+v is capped at %d without an allocation detail", row.QuotaTarget, row.RemainingCount)
		}
	}
	if len(ledger.Rows) != len(targets) {
		t.Fatalf("ledger has %d rows, plan has %d candidate targets", len(ledger.Rows), len(targets))
	}
}

func TestPlanQuotaTargetsAreInsideTheirBounds(t *testing.T) {
	_, plan, _ := planFixture(t, 3000)
	for _, target := range plan.QuotaTargets {
		if target.ReleaseTargetCount < target.Minimum {
			t.Fatalf("target %+v release count %d is below minimum %d", target, target.ReleaseTargetCount, target.Minimum)
		}
		if target.ReleaseMaximum < target.Minimum {
			t.Fatalf("target %+v release maximum %d is below minimum %d", target, target.ReleaseMaximum, target.Minimum)
		}
		if target.CandidateMaximum < target.ReleaseMaximum {
			t.Fatalf("target %+v candidate maximum %d is below release maximum %d", target, target.CandidateMaximum, target.ReleaseMaximum)
		}
		if target.CandidateTargetCount <= 0 {
			t.Fatalf("target %+v has no candidate target", target)
		}
		if target.Priority != iocontracts.PriorityCoverage &&
			target.Priority != iocontracts.PriorityBalance &&
			target.Priority != iocontracts.PriorityVolume {
			t.Fatalf("target %+v has priority %q", target, target.Priority)
		}
	}
}

func TestClueOccurrenceBudgetCoversTheSupportedClueTypes(t *testing.T) {
	root, plan, _ := planFixture(t, 3000)
	supportRows, err := shared.ReadParquet[iocontracts.TaskReasoningStepSupportRow](filepath.Join(root, "support", "support.parquet"))
	if err != nil {
		t.Fatalf("read support table: %v", err)
	}
	supportedByStep := map[int]int{}
	for _, row := range supportRows {
		if row.Supported && row.Dimension == iocontracts.SupportClueType {
			supportedByStep[int(row.TaskReasoningStepCount)]++
		}
	}
	for _, split := range splitOrder() {
		for step, occurrences := range plan.ReleaseClueOccurrences[split] {
			if step == 1 {
				if occurrences != 0 {
					t.Fatalf("step 1 planned %d clue occurrences, want 0", occurrences)
				}
				continue
			}
			baseline := plan.ReleaseStepQuotas[split][step] * (step / 2)
			if occurrences < baseline {
				t.Fatalf("split %s step %d occurrences %d are below the answer-step baseline %d", split, step, occurrences, baseline)
			}
		}
	}
	if len(plan.ClueQuotas) == 0 {
		t.Fatal("plan has no clue quota rows")
	}
	for _, quota := range plan.ClueQuotas {
		if quota.CandidateMaximum < quota.ReleaseMaximum {
			t.Fatalf("clue quota %+v has candidate maximum below release maximum", quota)
		}
	}
}

func TestPlanIsDeterministic(t *testing.T) {
	root := t.TempDir()
	program, _ := writeGraphFixture(t, root, graphSpec{
		programSHA: "deterministic", family: "family-a", volume: 24,
		faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6},
	})
	path := filepath.Join(root, "plan.parquet")
	input := withSupport(t, root, Input{
		Programs:               []ProgramGraph{program},
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             path,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, []ProgramGraph{program})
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

func TestAssignFamilySplitsPinsFamiliesWithAcceptedWork(t *testing.T) {
	families := []string{"family-a", "family-b", "family-c", "family-d"}
	capacities := map[string]int{"family-a": 40, "family-b": 30, "family-c": 30, "family-d": 20}
	targets := map[iocontracts.Split]int{
		iocontracts.SplitTrain:      70,
		iocontracts.SplitValidation: 15,
		iocontracts.SplitTest:       15,
	}
	assignment := assignFamilySplits(families, capacities, targets, 7, map[string]iocontracts.Split{
		"family-a": iocontracts.SplitTest,
	})
	if assignment["family-a"] != iocontracts.SplitTest {
		t.Fatalf("pinned family-a split = %q, want test", assignment["family-a"])
	}
	for _, family := range families {
		if _, ok := assignment[family]; !ok {
			t.Fatalf("family %s has no split", family)
		}
	}
}

func TestStepSharesNormalizeTheInScopeWeights(t *testing.T) {
	policy := testBalancePolicy(3000)
	shares, err := stepShares(policy, []int{1, 2, 3, 4, 5})
	if err != nil {
		t.Fatalf("step shares: %v", err)
	}
	total := 0.0
	for _, share := range shares {
		total += share
	}
	if total < 1-1e-9 || total > 1+1e-9 {
		t.Fatalf("in-scope shares sum to %g, want 1", total)
	}
	if _, err := stepShares(policy, []int{5, 6}); err != nil {
		t.Fatalf("P1 tail shares: %v", err)
	}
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
	if census.EntityCounts[iocontracts.TargetSolidState] != 1 ||
		census.EntityCounts[iocontracts.TargetFace] != len(keys.faces) ||
		census.EntityCounts[iocontracts.TargetEdge] != len(keys.edges) {
		t.Fatalf("entity_counts = %v", census.EntityCounts)
	}
	assertBound(t, census, iocontracts.TargetSolidState, iocontracts.AnswerVolume, 1)
	assertBound(t, census, iocontracts.TargetSolidState, iocontracts.AnswerMembership, 1)
	assertBound(t, census, iocontracts.TargetFace, iocontracts.AnswerArea, 9)
	assertBound(t, census, iocontracts.TargetEdge, iocontracts.AnswerLength, 9)
	if census.StatesWithPointProbe != 1 {
		t.Fatalf("states_with_point_probe = %d, want 1", census.StatesWithPointProbe)
	}
}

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
	assertBound(t, census, iocontracts.TargetFace, iocontracts.AnswerIdentity, 12)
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
