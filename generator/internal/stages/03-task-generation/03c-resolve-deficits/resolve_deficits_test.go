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

func target(step int, dimension iocontracts.QuotaDimension, value string) iocontracts.QuotaTargetRef {
	return iocontracts.QuotaTargetRef{
		TaskReasoningStepCount: step,
		QuotaDimension:         dimension,
		DimensionValue:         value,
	}
}

func entry(step int, dimension iocontracts.QuotaDimension, value, family string, remaining int) iocontracts.DeficitEntry {
	return iocontracts.DeficitEntry{
		QuotaTarget:              target(step, dimension, value),
		CadevolveProgramFamilyID: strPointer(family),
		AcceptedCount:            0,
		RemainingCount:           remaining,
	}
}

func testPlan() iocontracts.TaskQuotaPlan {
	return iocontracts.TaskQuotaPlan{
		PlanVersion:                  3,
		ExpansionRounds:              3,
		ExpansionGrowthSharePerRound: 0.2,
		FamilyProfiles: map[string]iocontracts.FamilyProfile{
			"fam-a": {
				CadevolveProgramFamilyID: "fam-a",
				TargetCategories:         []iocontracts.TargetCategory{iocontracts.TargetFace, iocontracts.TargetEdge},
				AnswerMeanings:           []iocontracts.AnswerMeaning{iocontracts.AnswerCount},
				AnswerFormats:            []iocontracts.AnswerFormat{iocontracts.FormatNumber, iocontracts.FormatInteger},
				ClueConstructors: []iocontracts.ClueConstructor{{
					ClueType: iocontracts.ClueProperty,
				}},
				FamilyTaskCapacity: 200,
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
			"fam-a": {CadevolveProgramFamilyID: "fam-a", TaskQuota: 100},
			"fam-b": {CadevolveProgramFamilyID: "fam-b", TaskQuota: 50},
		},
	}
}

// Test03cHappyPathAdversarial resolves the four deficits from the testing
// contract and asserts the control record each one produces.
func Test03cHappyPathAdversarial(t *testing.T) {
	face := entry(2, iocontracts.DimensionTargetCategory, "face", "fam-a", 40)
	face.AllocationDetail = detailPointer(iocontracts.DetailFamilyQuotaShort)

	area := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 30)
	area.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)

	membership := entry(1, iocontracts.DimensionClueType, "membership", "fam-a", 5)
	membership.DeficitClass = classPointer(iocontracts.DeficitProbe)

	choice := entry(3, iocontracts.DimensionAnswerFormat, "multiple_choice", "fam-a", 7)
	choice.AllocationDetail = detailPointer(iocontracts.DetailCapConflict)

	ledger := iocontracts.DeficitLedger{
		PlanVersion: 3,
		Entries:     []iocontracts.DeficitEntry{choice, area, face, membership},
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
	faceDecision := byValue["target_category=face"]
	if faceDecision.DecisionKind != iocontracts.DecisionReassignment || faceDecision.Reassignment == nil {
		t.Fatalf("face decision = %+v, want a reassignment", faceDecision)
	}
	if faceDecision.Reassignment.RequestedChange.ChangeKind != iocontracts.ReassignmentAddFamilyQuota ||
		faceDecision.Reassignment.RequestedChange.Count != 40 {
		t.Fatalf("face change = %+v", faceDecision.Reassignment.RequestedChange)
	}
	if faceDecision.Reassignment.PlanVersion != 3 {
		t.Fatalf("face plan version = %d", faceDecision.Reassignment.PlanVersion)
	}

	areaDecision := byValue["answer_meaning=area"]
	if areaDecision.DecisionKind != iocontracts.DecisionProgramRequest || areaDecision.ProgramRequest == nil {
		t.Fatalf("area decision = %+v, want a program request", areaDecision)
	}
	if areaDecision.ProgramRequest.MissingCapability.Value != "area" ||
		areaDecision.ProgramRequest.MissingCapability.Dimension != iocontracts.DimensionAnswerMeaning {
		t.Fatalf("area capability = %+v", areaDecision.ProgramRequest.MissingCapability)
	}
	if areaDecision.ProgramRequest.RequestedProgramCount != 24 {
		t.Fatalf("area program count = %d, want 24", areaDecision.ProgramRequest.RequestedProgramCount)
	}
	if areaDecision.ProgramRequest.RemainingCounts["answer_meaning=area"] != 30 {
		t.Fatalf("area remaining counts = %v", areaDecision.ProgramRequest.RemainingCounts)
	}

	membershipDecision := byValue["clue_type=membership"]
	if membershipDecision.DecisionKind != iocontracts.DecisionNoRequest {
		t.Fatalf("membership decision = %+v, want a local no-request ruling", membershipDecision)
	}

	choiceDecision := byValue["answer_format=multiple_choice"]
	if choiceDecision.DecisionKind != iocontracts.DecisionNoRequest || choiceDecision.DeficitClass != iocontracts.DeficitPlanConflict {
		t.Fatalf("multiple-choice decision = %+v, want plan_conflict and no request", choiceDecision)
	}

	if output.Next == nil || output.Next.DecisionKind != iocontracts.DecisionReassignment {
		t.Fatalf("next action = %+v, want the face reassignment first", output.Next)
	}
	// The reassignment is on current graphs, so it does not consume the round
	// the area request would use.
	if output.Ledger.ExpansionRound != 0 {
		t.Fatalf("expansion round = %d after a fast action, want 0", output.Ledger.ExpansionRound)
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
		{iocontracts.DetailFamilyQuotaShort, iocontracts.DeficitCapacity},
		{iocontracts.DetailFamilyTargetConflict, iocontracts.DeficitCapacity},
		{iocontracts.DetailProgramFloorShort, iocontracts.DeficitCapacity},
		{iocontracts.DetailQuotaTargetUnassigned, iocontracts.DeficitCapacity},
		{iocontracts.DetailConstructionBudget, iocontracts.DeficitConstruction},
	}
	for _, tc := range cases {
		t.Run(string(tc.detail), func(t *testing.T) {
			value := "area"
			if tc.detail == iocontracts.DetailQuotaTargetUnassigned {
				value = "count"
			}
			deficit := entry(2, iocontracts.DimensionAnswerMeaning, value, "fam-a", 1)
			deficit.AllocationDetail = detailPointer(tc.detail)
			got, err := Classify(deficit, plan.FamilyProfiles)
			if err != nil {
				t.Fatalf("classify: %v", err)
			}
			if got != tc.want {
				t.Fatalf("class = %q, want %q", got, tc.want)
			}
		})
	}
}

// Test03cCapabilityLookup maps one detail to two classes depending on whether a
// family profile carries the capability.
func Test03cCapabilityLookup(t *testing.T) {
	deficit := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 30)
	deficit.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)
	withCapability := testPlan()
	familyProfile := withCapability.FamilyProfiles["fam-a"]
	familyProfile.AnswerMeanings = append(familyProfile.AnswerMeanings, iocontracts.AnswerArea)
	withCapability.FamilyProfiles["fam-a"] = familyProfile
	got, err := Classify(deficit, withCapability.FamilyProfiles)
	if err != nil {
		t.Fatalf("classify with capability: %v", err)
	}
	if got != iocontracts.DeficitCapacity {
		t.Fatalf("class with capability = %q, want capacity_deficit", got)
	}

	withoutCapability := testPlan()
	for family, familyProfile := range withoutCapability.FamilyProfiles {
		familyProfile.AnswerMeanings = []iocontracts.AnswerMeaning{iocontracts.AnswerCount}
		withoutCapability.FamilyProfiles[family] = familyProfile
	}
	got, err = Classify(deficit, withoutCapability.FamilyProfiles)
	if err != nil {
		t.Fatalf("classify without capability: %v", err)
	}
	if got != iocontracts.DeficitCapability {
		t.Fatalf("class without capability = %q, want capability_deficit", got)
	}
}

// Test03cCensusIsAFilterNotAnOracle keeps a present capability that constructs
// nothing a construction problem rather than a data-supply problem.
func Test03cCensusIsAFilterNotAnOracle(t *testing.T) {
	deficit := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 3)
	deficit.DeficitClass = classPointer(iocontracts.DeficitConstruction)
	deficit.AllocationDetail = detailPointer(iocontracts.DetailConstructionBudget)
	deficit.AttemptCount = 4
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         testPlan(),
		ProgramCount: 120,
		RetryBudget:  1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	decision := output.Ledger.Decisions[0]
	if decision.DecisionKind != iocontracts.DecisionReassignment || decision.Reassignment == nil {
		t.Fatalf("decision = %+v, want an attempt-budget reassignment", decision)
	}
	if decision.Reassignment.RequestedChange.ChangeKind != iocontracts.ReassignmentRaiseAttemptBudget {
		t.Fatalf("change = %+v", decision.Reassignment.RequestedChange)
	}
	for _, candidate := range output.Ledger.Decisions {
		if candidate.DecisionKind == iocontracts.DecisionProgramRequest {
			t.Fatalf("a present capability produced a program request")
		}
	}
}

// Test03cWitnessExhaustedConstructionIsNotRetried keeps a construction deficit
// that ran out of candidates out of the attempt-budget loop: a larger budget
// cannot add a candidate that does not exist.
func Test03cWitnessExhaustedConstructionIsNotRetried(t *testing.T) {
	deficit := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 3)
	deficit.DeficitClass = classPointer(iocontracts.DeficitConstruction)
	deficit.AttemptCount = 4
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         testPlan(),
		ProgramCount: 120,
		RetryBudget:  1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	decision := output.Ledger.Decisions[0]
	if decision.DecisionKind != iocontracts.DecisionNoRequest {
		t.Fatalf("decision = %+v, want a no-request ruling", decision)
	}
	if decision.Note == "" {
		t.Fatalf("witness-exhausted construction deficit recorded no reason")
	}
	if output.Next != nil {
		t.Fatalf("witness-exhausted construction deficit produced an action: %+v", output.Next)
	}
	if len(output.Ledger.Reassignments) != 0 {
		t.Fatalf("witness-exhausted construction deficit recorded a retry: %+v", output.Ledger.Reassignments)
	}
}

// Test03cRetryCountsOnlyTheAppliedEntry records the retry of the one entry the
// controller acts on. The other decision keeps its retry for a later pass,
// because its change did not run.
func Test03cRetryCountsOnlyTheAppliedEntry(t *testing.T) {
	first := entry(2, iocontracts.DimensionTargetCategory, "face", "fam-a", 2)
	first.DeficitClass = classPointer(iocontracts.DeficitConstruction)
	first.AllocationDetail = detailPointer(iocontracts.DetailConstructionBudget)
	first.AttemptCount = 2
	second := entry(3, iocontracts.DimensionTargetCategory, "edge", "fam-a", 2)
	second.DeficitClass = classPointer(iocontracts.DeficitConstruction)
	second.AllocationDetail = detailPointer(iocontracts.DetailConstructionBudget)
	second.AttemptCount = 2
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{second, first}},
		Plan:         testPlan(),
		ProgramCount: 120,
		RetryBudget:  1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if output.Next == nil || output.Next.QuotaTarget != first.QuotaTarget {
		t.Fatalf("next = %+v, want the lower-step entry first", output.Next)
	}
	if got := output.Ledger.Reassignments[TargetKey(first)]; got != 1 {
		t.Fatalf("applied entry retries = %d, want 1", got)
	}
	if got, ok := output.Ledger.Reassignments[TargetKey(second)]; ok {
		t.Fatalf("unapplied entry recorded %d retries", got)
	}
}

// Test03cSpendClassRetries spends one class's retries after its retry added
// nothing and leaves another class's retries alone.
func Test03cSpendClassRetries(t *testing.T) {
	construction := entry(2, iocontracts.DimensionTargetCategory, "face", "fam-a", 2)
	construction.DeficitClass = classPointer(iocontracts.DeficitConstruction)
	capacity := entry(3, iocontracts.DimensionTargetCategory, "edge", "fam-a", 4)
	capacity.AllocationDetail = detailPointer(iocontracts.DetailFamilyQuotaShort)
	ledger := iocontracts.DeficitLedger{Entries: []iocontracts.DeficitEntry{construction, capacity}}
	SpendClassRetries(&ledger, testPlan().FamilyProfiles, iocontracts.DeficitConstruction, 1)
	if got := ledger.Reassignments[TargetKey(construction)]; got != 1 {
		t.Fatalf("construction retries = %d, want 1", got)
	}
	if got, ok := ledger.Reassignments[TargetKey(capacity)]; ok {
		t.Fatalf("capacity retries were spent on a construction retry: %d", got)
	}
	if got := RemainingTotal(ledger); got != 6 {
		t.Fatalf("remaining total = %d, want 6", got)
	}
}

// Test03cEscalationOrder uses a reassignment when the plan has spare capacity
// and a program request only when the split itself is short.
func Test03cEscalationOrder(t *testing.T) {
	reassign := entry(2, iocontracts.DimensionTargetCategory, "face", "fam-a", 10)
	reassign.AllocationDetail = detailPointer(iocontracts.DetailFamilyQuotaShort)
	splitShort := entry(2, iocontracts.DimensionTargetCategory, "edge", "fam-a", 10)
	splitShort.AllocationDetail = detailPointer(iocontracts.DetailSplitCapacityShort)

	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{reassign, splitShort}},
		Plan:         testPlan(),
		ProgramCount: 120,
		Round:        0,
		RetryBudget:  1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	byValue := map[string]iocontracts.DeficitDecisionKind{}
	for _, decision := range output.Ledger.Decisions {
		byValue[decision.QuotaTarget.DimensionValue] = decision.DecisionKind
	}
	if byValue["face"] != iocontracts.DecisionReassignment {
		t.Fatalf("face decision = %q, want a reassignment", byValue["face"])
	}
	if byValue["edge"] != iocontracts.DecisionProgramRequest {
		t.Fatalf("edge decision = %q, want a program request", byValue["edge"])
	}
}

// Test03cRoundBudgetComesFromThePlan pins the growth cap and the stop rule to
// the plan fields, not to constants.
func Test03cRoundBudgetComesFromThePlan(t *testing.T) {
	deficit := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 30)
	deficit.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)

	cases := []struct {
		pool  int
		round int
		want  int
	}{
		{120, 0, 24},
		{144, 1, 28},
		{172, 2, 34},
	}
	for _, tc := range cases {
		output, err := Resolve(context.Background(), Input{
			Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
			Plan:         testPlan(),
			ProgramCount: tc.pool,
			Round:        tc.round,
		})
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		request := output.Ledger.Decisions[0].ProgramRequest
		if request == nil || request.RequestedProgramCount != tc.want {
			t.Fatalf("pool %d round %d requested %+v, want %d", tc.pool, tc.round, request, tc.want)
		}
	}

	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         testPlan(),
		ProgramCount: 202,
		Round:        3,
	})
	if err != nil {
		t.Fatalf("resolve after the third round: %v", err)
	}
	decision := output.Ledger.Decisions[0]
	if decision.DecisionKind != iocontracts.DecisionAcceptedMiss || decision.Miss == nil {
		t.Fatalf("decision after the third round = %+v, want an accepted miss", decision)
	}
	if decision.Miss.Reason != "expansion_rounds_exhausted" || decision.Miss.RemainingCount != 30 {
		t.Fatalf("miss = %+v", decision.Miss)
	}

	tight := testPlan()
	tight.ExpansionRounds = 1
	tight.ExpansionGrowthSharePerRound = 0.5
	output, err = Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         tight,
		ProgramCount: 120,
		Round:        0,
	})
	if err != nil {
		t.Fatalf("resolve tight plan: %v", err)
	}
	if got := output.Ledger.Decisions[0].ProgramRequest; got == nil || got.RequestedProgramCount != 60 {
		t.Fatalf("one-round 50%% request = %+v, want 60", got)
	}
	output, err = Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         tight,
		ProgramCount: 180,
		Round:        1,
	})
	if err != nil {
		t.Fatalf("resolve tight plan stop: %v", err)
	}
	if output.Ledger.Decisions[0].DecisionKind != iocontracts.DecisionAcceptedMiss {
		t.Fatalf("tight plan did not stop after one round: %+v", output.Ledger.Decisions[0])
	}
}

// Test03cStructuralDeficitIsNotADataRequest keeps an infeasible step count out
// of both loops.
func Test03cStructuralDeficitIsNotADataRequest(t *testing.T) {
	deficit := entry(5, iocontracts.DimensionTargetCategory, "face", "fam-a", 2)
	deficit.AllocationDetail = detailPointer(iocontracts.DetailCoverageInfeasible)
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         testPlan(),
		ProgramCount: 120,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	decision := output.Ledger.Decisions[0]
	if decision.DecisionKind != iocontracts.DecisionNoRequest || decision.DeficitClass != iocontracts.DeficitStructural {
		t.Fatalf("structural decision = %+v", decision)
	}
	if output.Next != nil {
		t.Fatalf("structural deficit produced a next action: %+v", output.Next)
	}
}

// Test03cOwnerAcceptsTheMiss records the owner on an accepted miss.
func Test03cOwnerAcceptsTheMiss(t *testing.T) {
	deficit := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 30)
	deficit.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         testPlan(),
		ProgramCount: 202,
		Round:        3,
		Owner:        "owner@example",
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if output.Ledger.Decisions[0].Miss.Owner != "owner@example" {
		t.Fatalf("miss owner = %q", output.Ledger.Decisions[0].Miss.Owner)
	}
}

// Test03cNoRenderNoExport pins the controller to the ledger: the only field
// that changes is the ledger document, and it carries no release rows.
func Test03cNoRenderNoExport(t *testing.T) {
	deficit := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 30)
	deficit.AllocationDetail = detailPointer(iocontracts.DetailQuotaTargetUnassigned)
	output, err := Resolve(context.Background(), Input{
		Ledger:       iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:         testPlan(),
		ProgramCount: 120,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	data, err := json.Marshal(output.Ledger)
	if err != nil {
		t.Fatalf("marshal ledger: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal ledger: %v", err)
	}
	for _, forbidden := range []string{"prompt", "choices", "release"} {
		if _, ok := decoded[forbidden]; ok {
			t.Fatalf("ledger carries a %s field", forbidden)
		}
	}
}

// Test03cConservativeWhenNoDetail keeps an unclassifiable entry an error rather
// than guessing a class.
func Test03cConservativeWhenNoDetail(t *testing.T) {
	deficit := entry(3, iocontracts.DimensionAnswerMeaning, "area", "fam-a", 30)
	if _, err := Classify(deficit, testPlan().FamilyProfiles); err == nil {
		t.Fatalf("an entry with no class and no detail was classified")
	}
}

// Test03cProgramFloorPromotesReserve keeps a pool-floor deficit a promotion of
// already-fetched reserve rows rather than a new selection.
func Test03cProgramFloorPromotesReserve(t *testing.T) {
	deficit := iocontracts.DeficitEntry{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		QuotaTarget:      iocontracts.ProgramFloorTarget,
		AcceptedCount:    2,
		RemainingCount:   1,
		AllocationDetail: detailPointer(iocontracts.DetailProgramFloorShort),
	}
	output, err := Resolve(context.Background(), Input{
		Ledger:           iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:             testPlan(),
		Policy:           iocontracts.SelectionPolicy{UsableFloor: 3},
		ProgramCount:     2,
		ReserveAvailable: 1,
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	decision := output.Ledger.Decisions[0]
	if decision.DecisionKind != iocontracts.DecisionProgramRequest || decision.ProgramRequest == nil {
		t.Fatalf("decision = %+v, want a promotion request", decision)
	}
	if decision.ProgramRequest.RequestedProgramCount != 1 || decision.ProgramRequest.Reason != string(iocontracts.DetailProgramFloorShort) {
		t.Fatalf("request = %+v", decision.ProgramRequest)
	}
	if decision.ProgramRequest.Mode != iocontracts.RequestExtend {
		t.Fatalf("request mode = %q", decision.ProgramRequest.Mode)
	}

	exhausted, err := Resolve(context.Background(), Input{
		Ledger:           iocontracts.DeficitLedger{PlanVersion: 3, Entries: []iocontracts.DeficitEntry{deficit}},
		Plan:             testPlan(),
		Policy:           iocontracts.SelectionPolicy{UsableFloor: 3},
		ProgramCount:     2,
		ReserveAvailable: 0,
	})
	if err != nil {
		t.Fatalf("resolve exhausted reserve: %v", err)
	}
	if exhausted.Ledger.Decisions[0].DecisionKind != iocontracts.DecisionAcceptedMiss {
		t.Fatalf("exhausted reserve decision = %+v, want an accepted miss", exhausted.Ledger.Decisions[0])
	}
}
