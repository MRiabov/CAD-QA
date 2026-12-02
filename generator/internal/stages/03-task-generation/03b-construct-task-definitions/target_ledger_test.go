package construct_task_definitions

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func ledgerTestPlan() iocontracts.TaskQuotaPlan {
	return iocontracts.TaskQuotaPlan{
		PlanVersion:               3,
		ReleaseTaskCount:          100,
		CandidateStepQuotas:       map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {2: 3}},
		MaxTaskReasoningStepCount: 5,
		QuotaTargets: []iocontracts.QuotaTarget{
			{Split: iocontracts.SplitTrain, TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: "face", Minimum: 1, ReleaseTargetCount: 2, ReleaseMaximum: 2, CandidateTargetCount: 3, CandidateMaximum: 4, Priority: iocontracts.PriorityBalance},
			{Split: iocontracts.SplitTrain, TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: "area", Minimum: 1, ReleaseTargetCount: 2, ReleaseMaximum: 4, CandidateTargetCount: 3, CandidateMaximum: 6, Priority: iocontracts.PriorityBalance},
			{Split: iocontracts.SplitTrain, TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionAnswerFormat, DimensionValue: "number", Minimum: 1, ReleaseTargetCount: 2, ReleaseMaximum: 4, CandidateTargetCount: 3, CandidateMaximum: 6, Priority: iocontracts.PriorityBalance},
			{Split: iocontracts.SplitTrain, TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionClueType, DimensionValue: "relation", Minimum: 1, ReleaseTargetCount: 2, ReleaseMaximum: 4, CandidateTargetCount: 3, CandidateMaximum: 6, Priority: iocontracts.PriorityCoverage},
		},
	}
}

func ledgerTestDefinition() iocontracts.TaskDefinition {
	form := iocontracts.ReductionFiltered
	return iocontracts.TaskDefinition{
		TaskID:                 "cadqatask:one",
		DefinitionSHA256:       "definition-sha",
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 2,
		TargetCategory:         iocontracts.TargetFace,
		AnswerMeaning:          iocontracts.AnswerArea,
		AnswerFormat:           iocontracts.FormatNumber,
		TaskClues:              []iocontracts.TaskClue{{ClueType: iocontracts.ClueRelation}},
		ClueReductionFormProfile: []iocontracts.ClueReductionFormEntry{
			{ClueType: iocontracts.ClueRelation, ClueReductionForm: &form},
		},
	}
}

// TestTargetLedgerCountsOneDefinitionOnce pins the single-count rule: one
// accepted definition decrements each row it fills exactly once, even when the
// row's dimension carries the same value twice.
func TestTargetLedgerCountsOneDefinitionOnce(t *testing.T) {
	plan := ledgerTestPlan()
	ledger := iocontracts.TargetLedger{PlanVersion: plan.PlanVersion, Reassignments: map[string]int{}}
	ensureLedgerRows(&ledger, plan)
	definition := ledgerTestDefinition()
	applyAcceptedDefinitions(&ledger, plan, []iocontracts.TaskDefinition{definition, definition})
	for _, row := range ledger.Rows {
		if row.AcceptedCount > 1 {
			t.Fatalf("row %+v counts one definition twice: accepted %d", row.QuotaTarget, row.AcceptedCount)
		}
		if row.RemainingCount != candidateTargetFor(plan, row.QuotaTarget)-row.AcceptedCount {
			t.Fatalf("row %+v remaining %d disagrees with candidate target", row.QuotaTarget, row.RemainingCount)
		}
	}
	category := quotaRef(plan.QuotaTargets[0])
	for _, row := range ledger.Rows {
		if row.QuotaTarget == category && row.AcceptedCount != 1 {
			t.Fatalf("category row accepted = %d, want 1", row.AcceptedCount)
		}
	}
}

// TestTargetLedgerReconcilesCommittedDefinitions pins the resume rule: a pass
// resets the live counts and replays the committed set instead of adding to a
// stale count.
func TestTargetLedgerReconcilesCommittedDefinitions(t *testing.T) {
	plan := ledgerTestPlan()
	ledger := iocontracts.TargetLedger{PlanVersion: plan.PlanVersion, Reassignments: map[string]int{}}
	ensureLedgerRows(&ledger, plan)
	applyAcceptedDefinitions(&ledger, plan, []iocontracts.TaskDefinition{ledgerTestDefinition()})
	reconcileLedgerAccepted(&ledger, plan, []iocontracts.TaskDefinition{ledgerTestDefinition()})
	for _, row := range ledger.Rows {
		if row.AcceptedCount > 1 {
			t.Fatalf("reconcile double-counted %+v", row.QuotaTarget)
		}
	}
	empty := iocontracts.TargetLedger{PlanVersion: plan.PlanVersion, Reassignments: map[string]int{}}
	ensureLedgerRows(&empty, plan)
	reconcileLedgerAccepted(&empty, plan, nil)
	for _, row := range empty.Rows {
		if row.AcceptedCount != 0 || row.RemainingCount != candidateTargetFor(plan, row.QuotaTarget) {
			t.Fatalf("empty reconcile left %+v", row)
		}
	}
}

// TestTargetLedgerWritesEachPlanVersionOnce pins the write rule: a rewrite
// increments the update sequence and keeps the controller's decisions, while a
// replan replaces the rows.
func TestTargetLedgerWritesEachPlanVersionOnce(t *testing.T) {
	plan := ledgerTestPlan()
	path := filepath.Join(t.TempDir(), TargetLedgerFileName)
	ledger := iocontracts.TargetLedger{PlanVersion: plan.PlanVersion, Reassignments: map[string]int{}}
	ensureLedgerRows(&ledger, plan)
	ledger.Decisions = []iocontracts.DeficitDecision{{
		DecisionKind: iocontracts.DecisionNoRequest,
		QuotaTarget:  quotaRef(plan.QuotaTargets[0]),
		DeficitClass: iocontracts.DeficitConstruction,
		Note:         "constructor fix",
	}}
	if err := writeTargetLedger(path, ledger); err != nil {
		t.Fatalf("write ledger: %v", err)
	}
	first, err := readTargetLedger(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if first.UpdateSequence != 1 || len(first.Rows) != len(plan.QuotaTargets) {
		t.Fatalf("ledger = seq %d rows %d", first.UpdateSequence, len(first.Rows))
	}
	if len(first.Decisions) != 1 || first.Decisions[0].Note != "constructor fix" {
		t.Fatalf("decisions were not preserved: %+v", first.Decisions)
	}
	if err := writeTargetLedger(path, first); err != nil {
		t.Fatalf("rewrite ledger: %v", err)
	}
	second, err := readTargetLedger(path)
	if err != nil {
		t.Fatalf("read rewritten ledger: %v", err)
	}
	if second.UpdateSequence != 2 {
		t.Fatalf("update sequence = %d, want 2", second.UpdateSequence)
	}
}

func quotaRef(target iocontracts.QuotaTarget) iocontracts.QuotaTargetRef {
	return quotaRefFor(target)
}

// TestStopDetailsAreDistinct pins RB3: the four construction stops and the
// rejected-check detail are separate closed values, not one construction budget.
func TestStopDetailsAreDistinct(t *testing.T) {
	request := constructionRequest{
		split:    iocontracts.SplitTrain,
		category: iocontracts.TargetFace,
		steps:    3,
	}
	cases := []struct {
		stop constructionStop
		want iocontracts.AllocationDetail
	}{
		{stopAttemptGate, iocontracts.DetailAttemptGate},
		{stopSearchBudget, iocontracts.DetailSearchBudget},
		{stopAnswerCandidatesExhausted, iocontracts.AllocationDetail("rejected_clue_narrows")},
		{stopNoCover, iocontracts.DetailNoCover},
	}
	seen := map[iocontracts.AllocationDetail]struct{}{}
	for _, test := range cases {
		rejections := []rejection{}
		if test.stop == stopAnswerCandidatesExhausted {
			rejections = append(rejections, rejection{reason: "clue_narrows"})
		}
		row := stopFor(request, 0, rejections, 3, 2, test.stop)
		if row.detail != test.want {
			t.Fatalf("stop %q produced detail %q, want %q", test.stop, row.detail, test.want)
		}
		if _, duplicate := seen[row.detail]; duplicate {
			t.Fatalf("detail %q is not distinct", row.detail)
		}
		seen[row.detail] = struct{}{}
		if row.class != iocontracts.DeficitConstruction {
			t.Fatalf("stop %q class = %q", test.stop, row.class)
		}
	}
}

// TestConstructionCostsMergeByPlanVersion pins RB3's costs.json rule: a re-entry
// into one plan keeps a reused cell's sample and replaces a recomputed cell, and
// a new plan version appends an entry.
func TestConstructionCostsMergeByPlanVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), CostsFileName)
	first := []ConstructionCostSample{{
		ProgramSHA256: "a", TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerArea,
		TaskReasoningStepCount: 2, Candidates: 3, Facts: 4, Expansions: 5, Rechecks: 2,
	}}
	if err := recordConstructionCosts(path, 3, first); err != nil {
		t.Fatalf("record first: %v", err)
	}
	reused := []ConstructionCostSample{
		first[0],
		{ProgramSHA256: "b", TargetCategory: iocontracts.TargetEdge, AnswerMeaning: iocontracts.AnswerLength, TaskReasoningStepCount: 2, Candidates: 1},
	}
	if err := recordConstructionCosts(path, 3, reused); err != nil {
		t.Fatalf("record same plan: %v", err)
	}
	document, err := readConstructionCosts(path)
	if err != nil {
		t.Fatalf("read costs: %v", err)
	}
	if len(document.Plans) != 1 || len(document.Plans[0].Samples) != 2 {
		t.Fatalf("same-plan merge = %+v", document.Plans)
	}
	if err := recordConstructionCosts(path, 4, []ConstructionCostSample{{ProgramSHA256: "c", TaskReasoningStepCount: 1}}); err != nil {
		t.Fatalf("record new plan: %v", err)
	}
	document, err = readConstructionCosts(path)
	if err != nil {
		t.Fatalf("read costs: %v", err)
	}
	if len(document.Plans) != 2 || document.Plans[1].PlanVersion != 4 {
		t.Fatalf("new-plan append = %+v", document.Plans)
	}
	if document.Plans[0].ConstructorVersion != ConstructorVersion {
		t.Fatalf("plan 3 constructor version = %q", document.Plans[0].ConstructorVersion)
	}
	_ = shared.WriteJSONAtomic
}

// TestTargetLedgerCountsOperationOccurrences pins the balance unit: the
// operation row counts predicate occurrences, while the clue-type row stays one
// per definition.
func TestTargetLedgerCountsOperationOccurrences(t *testing.T) {
	plan := ledgerTestPlan()
	plan.QuotaTargets = append(plan.QuotaTargets,
		iocontracts.QuotaTarget{Split: iocontracts.SplitTrain, TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionOperation, DimensionValue: "centroid", Minimum: 1, ReleaseTargetCount: 3, ReleaseMaximum: 5, CandidateTargetCount: 5, CandidateMaximum: 8, Priority: iocontracts.PriorityBalance},
		iocontracts.QuotaTarget{Split: iocontracts.SplitTrain, TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionOperation, DimensionValue: "area", Minimum: 1, ReleaseTargetCount: 2, ReleaseMaximum: 4, CandidateTargetCount: 3, CandidateMaximum: 6, Priority: iocontracts.PriorityBalance},
		iocontracts.QuotaTarget{Split: iocontracts.SplitTrain, TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionClueType, DimensionValue: "property", Minimum: 1, ReleaseTargetCount: 2, ReleaseMaximum: 4, CandidateTargetCount: 3, CandidateMaximum: 6, Priority: iocontracts.PriorityCoverage},
	)
	ledger := iocontracts.TargetLedger{PlanVersion: plan.PlanVersion, Reassignments: map[string]int{}}
	definition := ledgerTestDefinition()
	definition.TaskClues = []iocontracts.TaskClue{
		{ClueType: iocontracts.ClueProperty, Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{Measurement: iocontracts.MeasurementCentroidX}}},
		{ClueType: iocontracts.ClueProperty, Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{Measurement: iocontracts.MeasurementCentroidY}}},
		{ClueType: iocontracts.ClueProperty, Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{Measurement: iocontracts.MeasurementArea}}},
	}
	definition.ClueReductionFormProfile = []iocontracts.ClueReductionFormEntry{
		{ClueType: iocontracts.ClueProperty},
		{ClueType: iocontracts.ClueProperty},
		{ClueType: iocontracts.ClueProperty},
	}
	applyAcceptedDefinitions(&ledger, plan, []iocontracts.TaskDefinition{definition})
	rows := map[iocontracts.QuotaTargetRef]iocontracts.TargetRow{}
	for _, row := range ledger.Rows {
		rows[row.QuotaTarget] = row
	}
	centroid := rows[quotaRefFor(plan.QuotaTargets[4])]
	area := rows[quotaRefFor(plan.QuotaTargets[5])]
	property := rows[quotaRefFor(plan.QuotaTargets[6])]
	if centroid.AcceptedCount != 2 {
		t.Fatalf("centroid accepted = %d, want 2 occurrences", centroid.AcceptedCount)
	}
	if area.AcceptedCount != 1 {
		t.Fatalf("area accepted = %d, want 1 occurrence", area.AcceptedCount)
	}
	if property.AcceptedCount != 1 {
		t.Fatalf("property clue type accepted = %d, want 1", property.AcceptedCount)
	}
}
