package run

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	resolve_deficits "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03c-resolve-deficits"
)

// Test03cEmptyDeltaMissesPerRow pins the 03c Q1 ruling: an empty program delta
// stops the loop, but the miss reason belongs to the row's own deficit class,
// not to the request that happened to come back empty. A row of a class the
// slow loop does not serve keeps its no-request ruling.
func Test03cEmptyDeltaMissesPerRow(t *testing.T) {
	capability := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 3,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(iocontracts.TargetOperation),
	}
	capacity := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 2,
		QuotaDimension:         iocontracts.DimensionAnswerMeaning,
		DimensionValue:         string(iocontracts.AnswerArea),
	}
	construction := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 1,
		QuotaDimension:         iocontracts.DimensionClueType,
		DimensionValue:         "position",
	}
	planConflict := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 1,
		QuotaDimension:         iocontracts.DimensionAnswerFormat,
		DimensionValue:         string(iocontracts.FormatMultipleChoice),
	}
	probe := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 1,
		QuotaDimension:         iocontracts.DimensionClueType,
		DimensionValue:         "membership",
	}
	request := iocontracts.DeficitDecision{
		DecisionKind:   iocontracts.DecisionProgramRequest,
		QuotaTarget:    capability,
		DeficitClass:   iocontracts.DeficitCapability,
		RemainingCount: 9,
		ProgramRequest: &iocontracts.ProgramRequest{
			QuotaTarget: capability,
			Reason:      string(iocontracts.DeficitCapability),
		},
	}
	ledger := iocontracts.TargetLedger{
		PlanVersion: 7,
		Decisions: []iocontracts.DeficitDecision{
			request,
			{
				DecisionKind:   iocontracts.DecisionNoRequest,
				QuotaTarget:    capacity,
				DeficitClass:   iocontracts.DeficitCapacity,
				RemainingCount: 4,
				Note:           "this row shares the round's program request",
			},
			{
				DecisionKind:   iocontracts.DecisionNoRequest,
				QuotaTarget:    construction,
				DeficitClass:   iocontracts.DeficitConstruction,
				RemainingCount: 2,
				Note:           "the construction retry budget is spent; a persistent rejection rate is a 03b fix",
			},
			{
				DecisionKind:   iocontracts.DecisionNoRequest,
				QuotaTarget:    planConflict,
				DeficitClass:   iocontracts.DeficitPlanConflict,
				RemainingCount: 3,
				Note:           "a plan cap or bound blocks the target; expanding data cannot remove it",
			},
			{
				DecisionKind:   iocontracts.DecisionNoRequest,
				QuotaTarget:    probe,
				DeficitClass:   iocontracts.DeficitProbe,
				RemainingCount: 1,
				Note:           "the bound state has no point probe",
			},
		},
	}
	// 03c stamps every decision with the supply it was resolved under before
	// the controller converts a capacity or capability row into a miss.
	for index := range ledger.Decisions {
		ledger.Decisions[index].SupplyIdentity = "supply-x"
	}
	environment := &environment{runDir: t.TempDir()}
	if err := environment.recordUnmetRequest(ledger, request); err != nil {
		t.Fatalf("record unmet request: %v", err)
	}
	written, err := environment.readTargetLedger()
	if err != nil {
		t.Fatalf("read target ledger: %v", err)
	}
	byTarget := map[iocontracts.QuotaTargetRef]iocontracts.DeficitDecision{}
	for _, decision := range written.Decisions {
		byTarget[decision.QuotaTarget] = decision
	}

	assertMiss(t, byTarget[capability], iocontracts.MissReasonNoEligibleProgram)
	assertMiss(t, byTarget[capacity], iocontracts.MissReasonNoSpareCapacity)
	for _, target := range []iocontracts.QuotaTargetRef{capability, capacity} {
		decision := byTarget[target]
		if decision.Miss.SupplyIdentity != "supply-x" {
			t.Fatalf("%s miss supply identity = %q, want the decision's supply-x", decision.QuotaTarget.DimensionValue, decision.Miss.SupplyIdentity)
		}
	}
	if note := byTarget[capability].Note; note != "the round's program request added no program" {
		t.Fatalf("requesting row note = %q, want the round's empty-delta fact", note)
	}
	for target, want := range map[iocontracts.QuotaTargetRef]string{
		construction: "the construction retry budget is spent; a persistent rejection rate is a 03b fix",
		planConflict: "a plan cap or bound blocks the target; expanding data cannot remove it",
		probe:        "the bound state has no point probe",
	} {
		decision := byTarget[target]
		if decision.DecisionKind != iocontracts.DecisionNoRequest {
			t.Fatalf("%s decision kind = %q, want no_request", decision.QuotaTarget.DimensionValue, decision.DecisionKind)
		}
		if decision.Miss != nil {
			t.Fatalf("%s carries a miss the request did not answer", decision.QuotaTarget.DimensionValue)
		}
		if decision.Note != want {
			t.Fatalf("%s note = %q, want %q", decision.QuotaTarget.DimensionValue, decision.Note, want)
		}
	}
}

// Test03cEmptyFloorDeltaExhaustsTheReserve pins the program-floor reading: the
// floor row sorts first, so it issued the empty request, and the miss says the
// reserve was gone rather than that the pool lacks the capability.
func Test03cEmptyFloorDeltaExhaustsTheReserve(t *testing.T) {
	request := iocontracts.DeficitDecision{
		DecisionKind:   iocontracts.DecisionProgramRequest,
		QuotaTarget:    iocontracts.ProgramFloorTarget,
		DeficitClass:   iocontracts.DeficitCapacity,
		RemainingCount: 12,
		ProgramRequest: &iocontracts.ProgramRequest{
			QuotaTarget: iocontracts.ProgramFloorTarget,
			Reason:      string(iocontracts.DetailProgramFloorShort),
		},
	}
	ledger := iocontracts.TargetLedger{
		PlanVersion: 4,
		Decisions:   []iocontracts.DeficitDecision{request},
	}
	environment := &environment{runDir: t.TempDir()}
	if err := environment.recordUnmetRequest(ledger, request); err != nil {
		t.Fatalf("record unmet request: %v", err)
	}
	written, err := environment.readTargetLedger()
	if err != nil {
		t.Fatalf("read target ledger: %v", err)
	}
	assertMiss(t, written.Decisions[0], iocontracts.MissReasonReserveExhausted)
}

func assertMiss(t *testing.T, decision iocontracts.DeficitDecision, reason iocontracts.MissReason) {
	t.Helper()
	if decision.DecisionKind != iocontracts.DecisionAcceptedMiss {
		t.Fatalf("%s decision kind = %q, want accepted_miss", decision.QuotaTarget.DimensionValue, decision.DecisionKind)
	}
	if decision.Miss == nil {
		t.Fatalf("%s accepted miss has no payload", decision.QuotaTarget.DimensionValue)
	}
	if decision.Miss.Reason != reason {
		t.Fatalf("%s miss reason = %q, want %q", decision.QuotaTarget.DimensionValue, decision.Miss.Reason, reason)
	}
	if decision.Miss.Owner != resolve_deficits.DefaultMissOwner {
		t.Fatalf("%s miss owner = %q", decision.QuotaTarget.DimensionValue, decision.Miss.Owner)
	}
}
