package resolve_deficits

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func strPointer(value string) *string { return &value }

func classPointer(class iocontracts.DeficitClass) *iocontracts.DeficitClass {
	return &class
}

func detailPointer(detail iocontracts.AllocationDetail) *iocontracts.AllocationDetail {
	return &detail
}

func target(split iocontracts.Split, step int, dimension iocontracts.QuotaDimension, value string) iocontracts.QuotaTargetRef {
	return iocontracts.QuotaTargetRef{
		Split:                  split,
		TaskReasoningStepCount: step,
		QuotaDimension:         dimension,
		DimensionValue:         value,
	}
}

func row(split iocontracts.Split, step int, dimension iocontracts.QuotaDimension, value, family string, remaining int) iocontracts.TargetRow {
	ref := target(split, step, dimension, value)
	targetRow := iocontracts.TargetRow{
		PipelineStage:            iocontracts.Stem03bConstructTaskDefinitions,
		QuotaTarget:              ref,
		CadevolveProgramFamilyID: strPointer(family),
		AcceptedCount:            0,
		RemainingCount:           remaining,
	}
	return targetRow
}

func testPlan() iocontracts.TaskQuotaPlan {
	return iocontracts.TaskQuotaPlan{
		PlanVersion:                  3,
		ReleaseTaskCount:             120,
		ExpansionRounds:              3,
		ExpansionGrowthSharePerRound: 0.2,
		FamilyProfiles: map[string]iocontracts.FamilyProfile{
			"fam-a": {
				CadevolveProgramFamilyID: "fam-a",
				TargetCategories:         []iocontracts.TargetCategory{iocontracts.TargetFace, iocontracts.TargetEdge},
				AnswerMeanings:           []iocontracts.AnswerMeaning{iocontracts.AnswerCount},
				AnswerFormats:            []iocontracts.AnswerFormat{iocontracts.FormatNumber, iocontracts.FormatInteger},
				ClueConstructors:         []iocontracts.ClueConstructor{{ClueType: iocontracts.ClueProperty}},
				FamilyTaskCapacity:       200,
			},
			"fam-b": {
				CadevolveProgramFamilyID: "fam-b",
				TargetCategories:         []iocontracts.TargetCategory{iocontracts.TargetFace},
				AnswerMeanings:           []iocontracts.AnswerMeaning{iocontracts.AnswerCount},
				AnswerFormats:            []iocontracts.AnswerFormat{iocontracts.FormatInteger},
				ClueConstructors:         []iocontracts.ClueConstructor{{ClueType: iocontracts.ClueRelation}},
				StatesWithPointProbe:     1,
				FamilyTaskCapacity:       100,
			},
		},
		FamilyAssignment: map[string]iocontracts.FamilyAssignment{
			"fam-a": {CadevolveProgramFamilyID: "fam-a", Split: iocontracts.SplitTrain, ProgramCount: 2, FamilyTaskCapacity: 200},
			"fam-b": {CadevolveProgramFamilyID: "fam-b", Split: iocontracts.SplitValidation, ProgramCount: 1, FamilyTaskCapacity: 100},
		},
	}
}

// Test03cHappyPathAdversarial resolves four rows and asserts the control record
// each one produces, including the closed reassignment kinds.
func Test03cHappyPathAdversarial(t *testing.T) {
	capacity := row(iocontracts.SplitTrain, 2, iocontracts.DimensionTargetCategory, "face", "fam-a", 40)
	capacity.AllocationDetail = detailPointer(iocontracts.DetailSplitCapacityShort)

	capability := row(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 30)
	capability.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)

	probe := row(iocontracts.SplitTrain, 1, iocontracts.DimensionClueType, "membership", "fam-a", 5)
	probe.DeficitClass = classPointer(iocontracts.DeficitProbe)

	conflict := row(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerFormat, "multiple_choice", "fam-a", 7)
	conflict.AllocationDetail = detailPointer(iocontracts.DetailCapConflict)

	ledger := iocontracts.TargetLedger{
		PlanVersion: 3,
		Rows:        []iocontracts.TargetRow{conflict, capability, capacity, probe},
	}
	output, err := Resolve(context.Background(), Input{
		Ledger:       ledger,
		Plan:         testPlan(),
		ProgramCount: 120,
		Round:        0,
		RetryBudget:  1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(output.Ledger.Decisions) != 4 {
		t.Fatalf("decisions = %d, want 4", len(output.Ledger.Decisions))
	}
	if output.Ledger.UpdateSequence != 1 {
		t.Fatalf("update sequence = %d, want 1", output.Ledger.UpdateSequence)
	}
	byValue := map[string]iocontracts.DeficitDecision{}
	for _, decision := range output.Ledger.Decisions {
		byValue[string(decision.QuotaTarget.QuotaDimension)+"="+decision.QuotaTarget.DimensionValue] = decision
	}
	// A capacity deficit on current graphs is a reassignment, not a fetch.
	capacityDecision := byValue["target_category=face"]
	if capacityDecision.DecisionKind != iocontracts.DecisionReassignment || capacityDecision.Reassignment == nil {
		t.Fatalf("capacity decision = %+v, want a reassignment", capacityDecision)
	}
	if capacityDecision.Reassignment.RequestedChange.ChangeKind != iocontracts.ReassignmentAddFamilyTaskCapacity ||
		capacityDecision.Reassignment.RequestedChange.Count != 40 {
		t.Fatalf("capacity change = %+v", capacityDecision.Reassignment.RequestedChange)
	}
	if capacityDecision.Reassignment.PlanVersion != 3 {
		t.Fatalf("capacity plan version = %d", capacityDecision.Reassignment.PlanVersion)
	}
	// The area capability is absent from every capabilityProfile, so it is a program
	// request shaped by the round growth cap.
	capabilityDecision := byValue["answer_meaning=area"]
	if capabilityDecision.DecisionKind != iocontracts.DecisionProgramRequest || capabilityDecision.ProgramRequest == nil {
		t.Fatalf("capability decision = %+v, want a program request", capabilityDecision)
	}
	if capabilityDecision.ProgramRequest.MissingCapability.Value != "area" ||
		capabilityDecision.ProgramRequest.MissingCapability.Dimension != iocontracts.DimensionAnswerMeaning {
		t.Fatalf("capability = %+v", capabilityDecision.ProgramRequest.MissingCapability)
	}
	if capabilityDecision.ProgramRequest.RequestedProgramCount != 24 {
		t.Fatalf("program count = %d, want 24", capabilityDecision.ProgramRequest.RequestedProgramCount)
	}
	if capabilityDecision.ProgramRequest.RemainingCounts["answer_meaning=area"] != 30 {
		t.Fatalf("remaining counts = %v", capabilityDecision.ProgramRequest.RemainingCounts)
	}
	// A local probe deficit is a no-request ruling.
	if got := byValue["clue_type=membership"]; got.DecisionKind != iocontracts.DecisionNoRequest {
		t.Fatalf("probe decision = %+v, want no_request", got)
	}
	// A plan cap is not repairable by expanding data.
	conflictDecision := byValue["answer_format=multiple_choice"]
	if conflictDecision.DecisionKind != iocontracts.DecisionNoRequest || conflictDecision.DeficitClass != iocontracts.DeficitPlanConflict {
		t.Fatalf("conflict decision = %+v, want plan_conflict no_request", conflictDecision)
	}
	if len(output.Reassignments) == 0 || output.Reassignments[0].DecisionKind != iocontracts.DecisionReassignment {
		t.Fatalf("reassignments = %+v, want the capacity reassignment first", output.Reassignments)
	}
	if output.Next != nil {
		t.Fatalf("next action = %+v, want the fast changes batched", output.Next)
	}
	if output.Ledger.ExpansionRound != 0 {
		t.Fatalf("expansion round = %d after a fast action, want 0", output.Ledger.ExpansionRound)
	}
}

// Test03cTargetRequestNamesMetadataFamilies pins RB7's request shape: a program
// request names the metadata-visible families that can supply the row, so 01b
// can promote a reserve program before it extends the selection.
func Test03cTargetRequestNamesMetadataFamilies(t *testing.T) {
	plan := testPlan()
	cases := []struct {
		name string
		row  iocontracts.TargetRow
		want []string
	}{
		{
			name: "target category",
			row:  row(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "face", "", 4),
			want: []string{"fam-a"},
		},
		{
			name: "answer meaning",
			row:  row(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "count", "", 4),
			want: []string{"fam-a"},
		},
		{
			name: "clue type",
			row:  row(iocontracts.SplitValidation, 3, iocontracts.DimensionClueType, "relation", "", 4),
			want: []string{"fam-b"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := requestFamilies(plan, test.row)
			if len(got) != len(test.want) {
				t.Fatalf("families = %v, want %v", got, test.want)
			}
			for index := range got {
				if got[index] != test.want[index] {
					t.Fatalf("families = %v, want %v", got, test.want)
				}
			}
		})
	}

	// A split-capacity row names every family in the split.
	capacity := row(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "face", "", 4)
	capacity.AllocationDetail = detailPointer(iocontracts.DetailSplitCapacityShort)
	if got := requestFamilies(plan, capacity); len(got) != 1 || got[0] != "fam-a" {
		t.Fatalf("split families = %v, want [fam-a]", got)
	}
}

// Test03cProgramRequestCarriesTheFamilyConstraint pins the request mode: a
// capacity deficit with no free family task capacity asks 01b to target the
// capable family rather than extend the hash order.
func Test03cProgramRequestCarriesTheFamilyConstraint(t *testing.T) {
	plan := testPlan()
	assignment := plan.FamilyAssignment["fam-a"]
	assignment.FamilyTaskCapacity = 0
	plan.FamilyAssignment["fam-a"] = assignment
	targetRow := row(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "edge", "", 10)
	targetRow.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.TargetLedger{PlanVersion: 3, Rows: []iocontracts.TargetRow{targetRow}},
		Plan:         plan,
		ProgramCount: 120,
		RetryBudget:  0,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if output.Next == nil || output.Next.ProgramRequest == nil {
		t.Fatalf("next = %+v, want a program request", output.Next)
	}
	request := output.Next.ProgramRequest
	if request.Mode != iocontracts.RequestTarget {
		t.Fatalf("mode = %q, want target", request.Mode)
	}
	if len(request.FamilyConstraints) != 1 || request.FamilyConstraints[0] != "fam-a" {
		t.Fatalf("family constraints = %v, want [fam-a]", request.FamilyConstraints)
	}
}

// Test03cConstructionStopDetails pins RB3: only `attempt_gate` raises the attempt
// budget; a search cap and a candidate exhaustion are not cheap retries.
func Test03cConstructionStopDetails(t *testing.T) {
	plan := testPlan()
	cases := []struct {
		detail         iocontracts.AllocationDetail
		wantKind       iocontracts.DeficitDecisionKind
		wantChangeKind iocontracts.ReassignmentKind
	}{
		{iocontracts.DetailAttemptGate, iocontracts.DecisionReassignment, iocontracts.ReassignmentRaiseRequestAttempts},
		{iocontracts.DetailSearchBudget, iocontracts.DecisionNoRequest, ""},
		{iocontracts.DetailAnswerCandidatesExhausted, iocontracts.DecisionNoRequest, ""},
		{iocontracts.DetailNoCover, iocontracts.DecisionNoRequest, ""},
		{iocontracts.AllocationDetail("rejected_clue_narrows"), iocontracts.DecisionNoRequest, ""},
	}
	for _, test := range cases {
		t.Run(string(test.detail), func(t *testing.T) {
			targetRow := row(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "face", "fam-a", 2)
			targetRow.AllocationDetail = detailPointer(test.detail)
			targetRow.AttemptCount = 2
			output, err := Resolve(context.Background(), Input{
				Ledger:      iocontracts.TargetLedger{PlanVersion: 3, Rows: []iocontracts.TargetRow{targetRow}},
				Plan:        plan,
				RetryBudget: 1,
			})
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			if len(output.Ledger.Decisions) != 1 {
				t.Fatalf("decisions = %d, want 1", len(output.Ledger.Decisions))
			}
			decision := output.Ledger.Decisions[0]
			if decision.DecisionKind != test.wantKind {
				t.Fatalf("kind = %q, want %q (%s)", decision.DecisionKind, test.wantKind, decision.Note)
			}
			if test.wantChangeKind != "" {
				if decision.Reassignment == nil || decision.Reassignment.RequestedChange.ChangeKind != test.wantChangeKind {
					t.Fatalf("change = %+v, want %q", decision.Reassignment, test.wantChangeKind)
				}
			}
			if decision.DecisionKind == iocontracts.DecisionProgramRequest {
				t.Fatalf("a construction stop did not become a program request")
			}
		})
	}
}

// Test03cClassificationTable drives every allocation detail to its class.
func Test03cClassificationTable(t *testing.T) {
	plan := testPlan()
	cases := []struct {
		detail iocontracts.AllocationDetail
		want   iocontracts.DeficitClass
	}{
		{iocontracts.DetailCoverageInfeasible, iocontracts.DeficitStructural},
		{iocontracts.DetailAnswerMeaningInfeasible, iocontracts.DeficitStructural},
		{iocontracts.DetailClueCoverageInfeasible, iocontracts.DeficitStructural},
		{iocontracts.DetailIdentityQuotaInfeasible, iocontracts.DeficitStructural},
		{iocontracts.DetailCapConflict, iocontracts.DeficitPlanConflict},
		{iocontracts.DetailSplitCapacityShort, iocontracts.DeficitCapacity},
		{iocontracts.DetailProgramFloorShort, iocontracts.DeficitCapacity},
		{iocontracts.DetailQuotaTargetUnassigned, iocontracts.DeficitCapacity},
		{iocontracts.DetailQuotaTargetInfeasible, iocontracts.DeficitCapacity},
		{iocontracts.DetailAttemptGate, iocontracts.DeficitConstruction},
		{iocontracts.DetailSearchBudget, iocontracts.DeficitConstruction},
		{iocontracts.DetailAnswerCandidatesExhausted, iocontracts.DeficitConstruction},
		{iocontracts.DetailNoCover, iocontracts.DeficitConstruction},
	}
	measured := []iocontracts.ProgramCapabilityProfile{{
		ProgramSHA256:    "p1",
		TargetCategory:   iocontracts.TargetFace,
		AnswerMeaning:    iocontracts.AnswerCount,
		AcceptedCount:    1,
		AttemptCount:     1,
		ProbeSuccessRate: 1,
		ExpectedAttempts: 1,
	}}
	for _, test := range cases {
		t.Run(string(test.detail), func(t *testing.T) {
			targetRow := row(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "count", "fam-a", 1)
			targetRow.AllocationDetail = detailPointer(test.detail)
			got, err := Classify(targetRow, plan.FamilyProfiles, measured)
			if err != nil {
				t.Fatalf("classify: %v", err)
			}
			if got != test.want {
				t.Fatalf("class = %q, want %q", got, test.want)
			}
		})
	}
	// An unassigned capability no capabilityProfile carries is a capability deficit, not a
	// capacity one.
	unassigned := row(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "missing", "fam-a", 1)
	unassigned.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)
	got, err := Classify(unassigned, plan.FamilyProfiles, measured)
	if err != nil {
		t.Fatalf("classify missing: %v", err)
	}
	if got != iocontracts.DeficitCapability {
		t.Fatalf("missing capability class = %q, want capability_deficit", got)
	}
}

// Test03cRecordsAMissAtTheStopRule pins the stop rule: at the final expansion
// round an unfilled capability is an accepted miss, not another request.
func Test03cRecordsAMissAtTheStopRule(t *testing.T) {
	targetRow := row(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 12)
	targetRow.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)
	plan := testPlan()
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.TargetLedger{PlanVersion: 3, Rows: []iocontracts.TargetRow{targetRow}},
		Plan:         plan,
		ProgramCount: 120,
		Round:        plan.ExpansionRounds,
		RetryBudget:  1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	decision := output.Ledger.Decisions[0]
	if decision.DecisionKind != iocontracts.DecisionAcceptedMiss || decision.Miss == nil {
		t.Fatalf("decision = %+v, want an accepted miss", decision)
	}
	if decision.Miss.RemainingCount != 12 || decision.Miss.Reason != "expansion_rounds_exhausted" {
		t.Fatalf("miss = %+v", decision.Miss)
	}
	if output.Next != nil {
		t.Fatalf("next action = %+v after the stop rule", output.Next)
	}
}

// Test03cRetryAccounting pins the progress rule: only an applied reassignment
// records a retry, and a class whose retry added nothing spends the whole class.
func Test03cRetryAccounting(t *testing.T) {
	targetRow := row(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "face", "fam-a", 2)
	targetRow.AllocationDetail = detailPointer(iocontracts.DetailAttemptGate)
	ledger := iocontracts.TargetLedger{PlanVersion: 3, Rows: []iocontracts.TargetRow{targetRow}}
	output, err := Resolve(context.Background(), Input{Ledger: ledger, Plan: testPlan(), RetryBudget: 1})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got := output.Ledger.Reassignments[TargetKey(targetRow)]; got != 1 {
		t.Fatalf("applied retry = %d, want 1", got)
	}
	before := RemainingTotal(output.Ledger)
	SpendClassRetries(&output.Ledger, testPlan(), nil, iocontracts.DeficitConstruction, 1)
	if got := output.Ledger.Reassignments[TargetKey(targetRow)]; got != 1 {
		t.Fatalf("class retry = %d, want 1", got)
	}
	if RemainingTotal(output.Ledger) != before {
		t.Fatalf("spending retries changed the remaining total")
	}
	// With the retry spent, the next resolution no longer raises the budget.
	next, err := Resolve(context.Background(), Input{Ledger: output.Ledger, Plan: testPlan(), RetryBudget: 1})
	if err != nil {
		t.Fatalf("second resolve: %v", err)
	}
	if got := next.Ledger.Decisions[0].DecisionKind; got != iocontracts.DecisionNoRequest {
		t.Fatalf("second decision = %q, want no_request", got)
	}
}

// Test03cDecisionsSerializeAsTheLedgerDocument pins the JSON control document:
// rows and decisions round-trip, and a decision carries one payload.
func Test03cDecisionsSerializeAsTheLedgerDocument(t *testing.T) {
	targetRow := row(iocontracts.SplitTrain, 2, iocontracts.DimensionTargetCategory, "face", "fam-a", 1)
	targetRow.AllocationDetail = detailPointer(iocontracts.DetailAttemptGate)
	output, err := Resolve(context.Background(), Input{
		Ledger: iocontracts.TargetLedger{PlanVersion: 3, Rows: []iocontracts.TargetRow{targetRow}},
		Plan:   testPlan(), RetryBudget: 1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	data, err := json.Marshal(output.Ledger)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded iocontracts.TargetLedger
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(decoded.Rows) != 1 || len(decoded.Decisions) != 1 {
		t.Fatalf("round trip = %d rows, %d decisions", len(decoded.Rows), len(decoded.Decisions))
	}
}

// TestRemainingRowsSkipsOperationRows pins the steering boundary: an
// underfilled operation row is reported, not resolved by a program or capacity
// request.
func TestRemainingRowsSkipsOperationRows(t *testing.T) {
	operation := iocontracts.TargetRow{
		QuotaTarget: iocontracts.QuotaTargetRef{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 3,
			QuotaDimension:         iocontracts.DimensionOperation,
			DimensionValue:         "angle",
		},
		RemainingCount: 4,
	}
	clue := iocontracts.TargetRow{
		QuotaTarget: iocontracts.QuotaTargetRef{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 3,
			QuotaDimension:         iocontracts.DimensionClueType,
			DimensionValue:         "property",
		},
		RemainingCount: 2,
	}
	got := remainingRows([]iocontracts.TargetRow{operation, clue})
	if len(got) != 1 || got[0].QuotaTarget != clue.QuotaTarget {
		t.Fatalf("remaining rows = %+v, want only the clue row", got)
	}
}
