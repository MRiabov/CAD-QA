package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func supplyTestProgram(name string) ProgramGraph {
	return ProgramGraph{
		ProgramID:                "cadqaprog:" + name,
		ProgramSHA256:            name + "-sha256",
		CadevolveProgramFamilyID: "family-" + name,
		Split:                    iocontracts.SplitTrain,
	}
}

// TestSupplyIdentityCoversTheSupplySet pins the identity inputs: the same plan
// and profiles hash the same, while a promoted program, a graph change, a new
// support table, or a changed measured cell hashes differently.
func TestSupplyIdentityCoversTheSupplySet(t *testing.T) {
	program := supplyTestProgram("alpha")
	plan := schedulerPlan([]ProgramGraph{program}, 5)
	base := SupplyIdentity(plan, nil)
	if base == "" {
		t.Fatalf("supply identity is empty")
	}
	if again := SupplyIdentity(plan, nil); again != base {
		t.Fatalf("identity is not deterministic: %q then %q", base, again)
	}

	promoted := plan
	promoted.ProgramCensus = append(append([]iocontracts.ProgramCensusEntry(nil), plan.ProgramCensus...), schedulerCensus(supplyTestProgram("beta")))
	if SupplyIdentity(promoted, nil) == base {
		t.Fatalf("a promoted program did not change the identity")
	}

	regraphed := plan
	regraphed.ProgramCensus = []iocontracts.ProgramCensusEntry{plan.ProgramCensus[0]}
	regraphed.ProgramCensus[0].GraphIdentitySHA256 = "graph-rebuilt"
	if SupplyIdentity(regraphed, nil) == base {
		t.Fatalf("a graph change did not change the identity")
	}

	resupported := plan
	resupported.SupportTableSHA256 = "support-v2"
	if SupplyIdentity(resupported, nil) == base {
		t.Fatalf("a support-table change did not change the identity")
	}

	profiles := []iocontracts.ProgramCapabilityProfile{{
		ProgramSHA256:                     program.ProgramSHA256,
		GraphIdentitySHA256:               "graph-" + program.ProgramSHA256,
		ConstructorVersion:                ConstructorVersion,
		TargetCategory:                    iocontracts.TargetSolidState,
		AnswerMeaning:                     iocontracts.AnswerVolume,
		MeasuredMaxTaskReasoningStepCount: 1,
		ProbeStatus:                       iocontracts.ProbeMeasured,
		AcceptedCount:                     2,
	}}
	measuredIdentity := SupplyIdentity(plan, profiles)
	if measuredIdentity == base {
		t.Fatalf("a measured profile did not change the identity")
	}
	// Yield (accepted and attempt counts) is not supply: a pass that only
	// constructs more tasks must not reopen every settled ruling.
	profiles[0].AcceptedCount = 3
	if SupplyIdentity(plan, profiles) != measuredIdentity {
		t.Fatalf("a yield count changed the supply identity")
	}
	profiles[0].MeasuredMaxTaskReasoningStepCount = 2
	if SupplyIdentity(plan, profiles) == measuredIdentity {
		t.Fatalf("a new measured maximum did not change the identity")
	}
}

// TestInvalidateSettledRulingsScopesToSupply pins TG-31: a new program reopens
// a settled no-request construction row, while a demand-side plan conflict and
// a ruling made under the same supply stay.
func TestInvalidateSettledRulingsScopesToSupply(t *testing.T) {
	plan := schedulerPlan([]ProgramGraph{supplyTestProgram("alpha")}, 5)
	ledger := schedulerLedger(plan)
	category := plan.QuotaTargets[0]
	ledger.SupplyIdentity = "supply-old"
	ledger.Decisions = []iocontracts.DeficitDecision{
		{
			DecisionKind:   iocontracts.DecisionNoRequest,
			QuotaTarget:    quotaRefFor(category),
			DeficitClass:   iocontracts.DeficitConstruction,
			RemainingCount: ledger.Rows[0].RemainingCount,
			SupplyIdentity: "supply-old",
		},
		{
			DecisionKind:   iocontracts.DecisionAcceptedMiss,
			QuotaTarget:    quotaRefFor(plan.QuotaTargets[1]),
			DeficitClass:   iocontracts.DeficitPlanConflict,
			RemainingCount: 2,
			SupplyIdentity: "supply-old",
		},
	}

	invalidateSettledRulings(&ledger, "supply-new")
	if len(ledger.Decisions) != 1 {
		t.Fatalf("decisions after a supply change = %+v, want the plan conflict only", ledger.Decisions)
	}
	if ledger.Decisions[0].DeficitClass != iocontracts.DeficitPlanConflict {
		t.Fatalf("kept decision class = %q, want the demand-side conflict", ledger.Decisions[0].DeficitClass)
	}

	ledger.Decisions = append(ledger.Decisions, iocontracts.DeficitDecision{
		DecisionKind:   iocontracts.DecisionNoRequest,
		QuotaTarget:    quotaRefFor(category),
		DeficitClass:   iocontracts.DeficitConstruction,
		RemainingCount: 1,
		SupplyIdentity: "supply-new",
	})
	invalidateSettledRulings(&ledger, "supply-new")
	if len(ledger.Decisions) != 2 {
		t.Fatalf("a same-supply ruling was dropped: %+v", ledger.Decisions)
	}
}

// Test03bPromotedProgramIsScheduled pins the run0003 regression: a settled
// construction row with an unchanged remaining count is scored again after the
// plan promotes a program.
func Test03bPromotedProgramIsScheduled(t *testing.T) {
	alpha := supplyTestProgram("alpha")
	beta := supplyTestProgram("beta")
	plan := schedulerPlan([]ProgramGraph{alpha}, 5)
	ledger := schedulerLedger(plan)
	oldSupply := SupplyIdentity(plan, nil)
	ledger.SupplyIdentity = oldSupply
	ledger.Decisions = []iocontracts.DeficitDecision{{
		DecisionKind:   iocontracts.DecisionNoRequest,
		QuotaTarget:    ledger.Rows[0].QuotaTarget,
		DeficitClass:   iocontracts.DeficitConstruction,
		RemainingCount: ledger.Rows[0].RemainingCount,
		SupplyIdentity: oldSupply,
	}}
	fill := normalizedFill(shared.FillBalancePolicy{BatchSize: 16}, 0)
	censuses := map[string]iocontracts.ProgramCapabilityCensus{alpha.ProgramSHA256: schedulerCensus(alpha).Census}
	requests, _ := scheduleFillBatch(plan, &ledger, []ProgramGraph{alpha}, censuses, nil, fill, 7, 2000, 1, runSpend{})
	if total := requestQuotaTotal(requests); total != 0 {
		t.Fatalf("the settled row scheduled %d tasks under unchanged supply", total)
	}

	promoted := plan
	promoted.ProgramCensus = append(append([]iocontracts.ProgramCensusEntry(nil), plan.ProgramCensus...), schedulerCensus(beta))
	newSupply := SupplyIdentity(promoted, nil)
	invalidateSettledRulings(&ledger, newSupply)
	ledger.SupplyIdentity = newSupply
	censuses[beta.ProgramSHA256] = schedulerCensus(beta).Census
	requests, _ = scheduleFillBatch(promoted, &ledger, []ProgramGraph{alpha, beta}, censuses, nil, fill, 7, 2000, 1, runSpend{})
	if total := requestQuotaTotal(requests); total == 0 {
		t.Fatalf("the promoted program was not scheduled after the supply change")
	}
}
