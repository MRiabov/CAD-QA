package allocate_task_quotas

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestReplanPinsFamilyWithAcceptedWork pins the isolation rule: a family with
// an accepted task keeps the split the previous plan gave it, even when the
// greedy assignment of the new family set would place it elsewhere
// (d-replan.md#replanning-after-a-deficit).
func TestReplanPinsFamilyWithAcceptedWork(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{}
	for _, spec := range []graphSpec{
		{programSHA: "program-a", family: "family-a", volume: 24, faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6}, pointProbe: true},
		{programSHA: "program-b", family: "family-b", volume: 30, faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{2, 3, 4}},
	} {
		program, _ := writeGraphFixture(t, root, spec)
		programs = append(programs, program)
	}
	balance := testBalancePolicy(500)
	initialPath := filepath.Join(root, "task-quota-plan-3.parquet")
	input := withSupport(t, root, Input{
		Programs:               programs,
		Balance:                balance,
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             initialPath,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, programs)
	if _, err := Run(context.Background(), input); err != nil {
		t.Fatalf("initial plan: %v", err)
	}
	initial := readPlan(t, initialPath)
	pinned := iocontracts.SplitTest
	if initial.FamilyAssignment["family-a"].Split == pinned {
		pinned = iocontracts.SplitTrain
	}

	parent := PlanVersion
	revision := input
	revision.OutputPath = filepath.Join(root, "task-quota-plan-4.parquet")
	revision.PlanVersion = PlanVersion + 1
	revision.ParentPlanVersion = &parent
	revision.PreviousFamilyAssignment = map[string]iocontracts.Split{"family-a": pinned}
	revision.AcceptedTasks = []AcceptedTask{{
		ProgramSHA256:          "program-a",
		Split:                  pinned,
		TaskReasoningStepCount: 1,
		TargetCategory:         iocontracts.TargetEdge,
		AnswerMeaning:          iocontracts.AnswerLength,
		AnswerFormat:           iocontracts.FormatNumber,
	}}
	if _, err := Run(context.Background(), revision); err != nil {
		t.Fatalf("revision plan: %v", err)
	}
	revised := readPlan(t, revision.OutputPath)
	if revised.FamilyAssignment["family-a"].Split != pinned {
		t.Fatalf("family-a split = %q, want the pinned %q",
			revised.FamilyAssignment["family-a"].Split, pinned)
	}
}

// TestResumedPlanPinsFamilyFromAcceptedDefinitions pins the resume rule: when
// the plan revision a family's accepted tasks were built against is gone, the
// definitions are still the durable record of the family's split, so a
// re-derivation over a larger program pool cannot move it into a second split
// (UF-10, d-replan.md#replanning-after-a-deficit).
func TestResumedPlanPinsFamilyFromAcceptedDefinitions(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{}
	for _, spec := range []graphSpec{
		{programSHA: "program-a", family: "family-a", volume: 24, faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6}, pointProbe: true},
		{programSHA: "program-b", family: "family-b", volume: 30, faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{2, 3, 4}},
	} {
		program, _ := writeGraphFixture(t, root, spec)
		programs = append(programs, program)
	}
	input := withSupport(t, root, Input{
		Programs:               programs,
		Balance:                testBalancePolicy(500),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             filepath.Join(root, "task-quota-plan-3.parquet"),
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, programs)
	if _, err := Run(context.Background(), input); err != nil {
		t.Fatalf("initial plan: %v", err)
	}
	original := readPlan(t, input.OutputPath).FamilyAssignment["family-a"].Split
	pinned := iocontracts.SplitTest
	if original == pinned {
		pinned = iocontracts.SplitTrain
	}

	resumed := input
	resumed.AcceptedTasks = []AcceptedTask{{
		ProgramSHA256:          "program-a",
		Split:                  pinned,
		TaskReasoningStepCount: 1,
		TargetCategory:         iocontracts.TargetEdge,
		AnswerMeaning:          iocontracts.AnswerLength,
		AnswerFormat:           iocontracts.FormatNumber,
	}}
	if _, err := Run(context.Background(), resumed); err != nil {
		t.Fatalf("resumed plan: %v", err)
	}
	plan := readPlan(t, resumed.OutputPath)
	if plan.FamilyAssignment["family-a"].Split != pinned {
		t.Fatalf("family-a split = %q, want the accepted %q",
			plan.FamilyAssignment["family-a"].Split, pinned)
	}
}

// TestTopUpRevisionCarriesAcceptedCountsAndTheParent pins the top-up contract:
// --add-tasks N raises the absolute release target, the candidate target follows
// the oversampling factor, the plan names its parent revision, and an accepted
// count survives the revision so the remaining target is the delta
// (d-replan.md#top-up).
func TestTopUpRevisionCarriesAcceptedCountsAndTheParent(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{}
	for _, spec := range []graphSpec{
		{programSHA: "program-a", family: "family-a", volume: 24, faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6}, pointProbe: true},
		{programSHA: "program-b", family: "family-b", volume: 30, faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{2, 3, 4}},
	} {
		program, _ := writeGraphFixture(t, root, spec)
		programs = append(programs, program)
	}
	balance := testBalancePolicy(500)
	initialPath := filepath.Join(root, "task-quota-plan-3.parquet")
	input := withSupport(t, root, Input{
		Programs:               programs,
		Balance:                balance,
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             initialPath,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, programs)
	if _, err := Run(context.Background(), input); err != nil {
		t.Fatalf("initial plan: %v", err)
	}
	initialBytes, err := os.ReadFile(initialPath)
	if err != nil {
		t.Fatalf("read initial plan: %v", err)
	}

	ledger, err := readTargetLedger(input.TargetLedgerPath)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	for index := range ledger.Rows {
		ledger.Rows[index].AcceptedCount = 1
		ledger.Rows[index].RemainingCount = maxInt(0, ledger.Rows[index].RemainingCount-1)
	}
	ledger.ExpansionRound = 3
	if err := writeTargetLedger(input.TargetLedgerPath, ledger); err != nil {
		t.Fatalf("write ledger: %v", err)
	}

	parent := PlanVersion
	topUp := input
	topUp.OutputPath = filepath.Join(root, "task-quota-plan-4.parquet")
	topUp.PlanVersion = PlanVersion + 1
	topUp.ParentPlanVersion = &parent
	topUp.ReleaseTaskCount = 1500
	topUp.ResetExpansionRound = true
	if _, err := Run(context.Background(), topUp); err != nil {
		t.Fatalf("top-up plan: %v", err)
	}
	plan := readPlan(t, topUp.OutputPath)
	if plan.ReleaseTaskCount != 1500 {
		t.Fatalf("release_task_count = %d, want 1500", plan.ReleaseTaskCount)
	}
	wantCandidate := candidateTaskTarget(1500, balance.Release.CandidateOversampling)
	if plan.CandidateTaskTarget != wantCandidate {
		t.Fatalf("candidate_task_target = %d, want %d", plan.CandidateTaskTarget, wantCandidate)
	}
	if plan.PlanVersion != PlanVersion+1 || plan.ParentPlanVersion == nil || *plan.ParentPlanVersion != PlanVersion {
		t.Fatalf("plan version %d parent %v, want %d and %d",
			plan.PlanVersion, plan.ParentPlanVersion, PlanVersion+1, PlanVersion)
	}

	revised, err := readTargetLedger(input.TargetLedgerPath)
	if err != nil {
		t.Fatalf("read revised ledger: %v", err)
	}
	if revised.PlanVersion != plan.PlanVersion {
		t.Fatalf("ledger plan version = %d, want %d", revised.PlanVersion, plan.PlanVersion)
	}
	if revised.ExpansionRound != 0 {
		t.Fatalf("top-up expansion round = %d, want a fresh 0", revised.ExpansionRound)
	}
	for _, row := range revised.Rows {
		want := maxInt(0, candidateTargetFor(plan, row.QuotaTarget)-1)
		if row.AcceptedCount != 1 {
			t.Fatalf("row %v accepted = %d, want the carried 1", row.QuotaTarget, row.AcceptedCount)
		}
		if row.RemainingCount > want {
			t.Fatalf("row %v remaining = %d, want at most %d", row.QuotaTarget, row.RemainingCount, want)
		}
		if row.RemainingCount != want && row.AllocationDetail == nil {
			t.Fatalf("row %v is capped at %d without an allocation detail", row.QuotaTarget, row.RemainingCount)
		}
	}
	afterBytes, err := os.ReadFile(initialPath)
	if err != nil {
		t.Fatalf("read initial plan: %v", err)
	}
	if !bytes.Equal(initialBytes, afterBytes) {
		t.Fatal("the top-up rewrote the initial plan part")
	}
}
