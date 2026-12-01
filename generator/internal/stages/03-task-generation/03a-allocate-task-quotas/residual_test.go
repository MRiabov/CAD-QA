package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func residualPlan() iocontracts.TaskQuotaPlan {
	return iocontracts.TaskQuotaPlan{
		PlanVersion: 3,
		FamilyAssignment: map[string]iocontracts.FamilyAssignment{
			"fam-a": {CadevolveProgramFamilyID: "fam-a", Split: iocontracts.SplitTrain, ProgramCount: 2, FamilyTaskCapacity: 20},
		},
		FamilyProfiles: map[string]iocontracts.FamilyProfile{
			"fam-a": {CadevolveProgramFamilyID: "fam-a", FamilyTaskCapacity: 20},
		},
		QuotaTargets: []iocontracts.QuotaTarget{{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 2,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         "face",
			Minimum:                1,
			ReleaseTargetCount:     10,
			ReleaseMaximum:         12,
			CandidateTargetCount:   20,
			CandidateMaximum:       24,
			Priority:               iocontracts.PriorityBalance,
		}},
	}
}

func residualRequest(change iocontracts.ReassignmentChange) iocontracts.ProgramReassignmentRequest {
	return iocontracts.ProgramReassignmentRequest{
		QuotaTarget: iocontracts.QuotaTargetRef{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 2,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         "face",
		},
		RequestedChange: change,
	}
}

// TestApplyReassignmentAddsFamilyTaskCapacity moves capacity into a family without
// creating a family task quota (TG-20, TG-22).
func TestApplyReassignmentAddsFamilyTaskCapacity(t *testing.T) {
	plan, err := ApplyReassignment(residualPlan(), residualRequest(iocontracts.ReassignmentChange{
		ChangeKind:               iocontracts.ReassignmentAddFamilyTaskCapacity,
		CadevolveProgramFamilyID: "fam-a",
		TaskReasoningStepCount:   2,
		Count:                    4,
	}))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if plan.PlanVersion != 4 || plan.ParentPlanVersion == nil || *plan.ParentPlanVersion != 3 {
		t.Fatalf("revision = %d parent %v, want 4 after 3", plan.PlanVersion, plan.ParentPlanVersion)
	}
	if got := plan.FamilyAssignment["fam-a"].FamilyTaskCapacity; got != 24 {
		t.Fatalf("family capacity = %d, want 24", got)
	}
	if got := plan.QuotaTargets[0].ReleaseTargetCount; got != 10 {
		t.Fatalf("family capacity change altered the quota target count: %d", got)
	}
}

// TestApplyReassignmentRelaxesOneTarget raises a target within the plan.
func TestApplyReassignmentRelaxesOneTarget(t *testing.T) {
	plan, err := ApplyReassignment(residualPlan(), residualRequest(iocontracts.ReassignmentChange{
		ChangeKind: iocontracts.ReassignmentRelaxTarget,
		Count:      4,
	}))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	target := plan.QuotaTargets[0]
	if target.ReleaseMaximum != 16 || target.CandidateMaximum != 28 ||
		target.ReleaseTargetCount != 14 || target.CandidateTargetCount != 24 {
		t.Fatalf("relaxed target = %+v", target)
	}
}

// TestApplyReassignmentRaiseAttemptsLeavesThePlanContent pins TG-23: the attempt
// hint lives in the ledger decision, not in a plan family budget.
func TestApplyReassignmentRaiseAttemptsLeavesThePlanContent(t *testing.T) {
	plan, err := ApplyReassignment(residualPlan(), residualRequest(iocontracts.ReassignmentChange{
		ChangeKind:               iocontracts.ReassignmentRaiseRequestAttempts,
		CadevolveProgramFamilyID: "fam-a",
		TaskReasoningStepCount:   2,
		Count:                    5,
	}))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if plan.PlanVersion != 4 {
		t.Fatalf("plan version = %d, want 4", plan.PlanVersion)
	}
	if plan.QuotaTargets[0] != residualPlan().QuotaTargets[0] {
		t.Fatalf("raise_request_attempts changed the quota target: %+v", plan.QuotaTargets[0])
	}
}

// TestApplyReassignmentRejectsUnknownTargets keeps a bad request a defect.
func TestApplyReassignmentRejectsUnknownTargets(t *testing.T) {
	unknownTarget := residualRequest(iocontracts.ReassignmentChange{
		ChangeKind: iocontracts.ReassignmentRelaxTarget,
		Count:      1,
	})
	unknownTarget.QuotaTarget.DimensionValue = "missing"
	cases := []iocontracts.ProgramReassignmentRequest{
		residualRequest(iocontracts.ReassignmentChange{ChangeKind: iocontracts.ReassignmentAddFamilyTaskCapacity, CadevolveProgramFamilyID: "missing", TaskReasoningStepCount: 2, Count: 1}),
		residualRequest(iocontracts.ReassignmentChange{ChangeKind: iocontracts.ReassignmentAddFamilyTaskCapacity, CadevolveProgramFamilyID: "fam-a", TaskReasoningStepCount: 2, Count: 0}),
		unknownTarget,
		residualRequest(iocontracts.ReassignmentChange{ChangeKind: iocontracts.ReassignmentNoChange}),
		residualRequest(iocontracts.ReassignmentChange{ChangeKind: "bogus", CadevolveProgramFamilyID: "fam-a", TaskReasoningStepCount: 2, Count: 1}),
	}
	for _, request := range cases {
		if _, err := ApplyReassignment(residualPlan(), request); err == nil {
			t.Fatalf("change %+v was accepted", request.RequestedChange)
		}
	}
}
