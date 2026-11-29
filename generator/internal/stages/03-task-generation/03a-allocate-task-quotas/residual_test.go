package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func residualPlan() iocontracts.TaskQuotaPlan {
	return iocontracts.TaskQuotaPlan{
		PlanVersion:             3,
		TaskReasoningStepQuotas: map[int]int{2: 10},
		FamilyAssignment: map[string]iocontracts.FamilyAssignment{
			"fam-a": {
				CadevolveProgramFamilyID: "fam-a",
				TaskQuota:                10,
				TaskReasoningStepQuotas:  map[int]int{2: 10},
				QuotaTargets: []iocontracts.QuotaTarget{{
					TaskReasoningStepCount: 2,
					QuotaDimension:         iocontracts.DimensionTargetCategory,
					DimensionValue:         "face",
				}},
			},
		},
		ConstructionAttemptBudgets: []iocontracts.ConstructionAttemptBudget{{
			CadevolveProgramFamilyID: "fam-a",
			TaskReasoningStepCount:   2,
			AttemptBudget:            15,
		}},
	}
}

// TestApplyReassignmentAddsFamilyQuota moves capacity into a family and raises
// its attempt budget in the same change.
func TestApplyReassignmentAddsFamilyQuota(t *testing.T) {
	plan, err := ApplyReassignment(residualPlan(), iocontracts.ReassignmentChange{
		ChangeKind:               iocontracts.ReassignmentAddFamilyQuota,
		CadevolveProgramFamilyID: "fam-a",
		TaskReasoningStepCount:   2,
		Count:                    4,
	}, 1.5)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if plan.PlanVersion != 4 || plan.ParentPlanVersion == nil || *plan.ParentPlanVersion != 3 {
		t.Fatalf("revision = %d parent %v, want 4 after 3", plan.PlanVersion, plan.ParentPlanVersion)
	}
	assignment := plan.FamilyAssignment["fam-a"]
	if assignment.TaskQuota != 14 || assignment.TaskReasoningStepQuotas[2] != 14 {
		t.Fatalf("family quota = %+v", assignment)
	}
	if plan.TaskReasoningStepQuotas[2] != 14 {
		t.Fatalf("global step quota = %d, want 14", plan.TaskReasoningStepQuotas[2])
	}
	if got := plan.ConstructionAttemptBudgets[0].AttemptBudget; got != 21 {
		t.Fatalf("attempt budget = %d, want 21", got)
	}
}

// TestApplyReassignmentRaisesAttemptBudget leaves quota alone.
func TestApplyReassignmentRaisesAttemptBudget(t *testing.T) {
	plan, err := ApplyReassignment(residualPlan(), iocontracts.ReassignmentChange{
		ChangeKind:               iocontracts.ReassignmentRaiseAttemptBudget,
		CadevolveProgramFamilyID: "fam-a",
		TaskReasoningStepCount:   2,
		Count:                    5,
	}, 1.5)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if plan.FamilyAssignment["fam-a"].TaskQuota != 10 {
		t.Fatalf("quota changed: %+v", plan.FamilyAssignment["fam-a"])
	}
	if got := plan.ConstructionAttemptBudgets[0].AttemptBudget; got != 20 {
		t.Fatalf("attempt budget = %d, want 20", got)
	}
}

// TestApplyReassignmentRejectsUnknownTargets keeps a bad request a defect.
func TestApplyReassignmentRejectsUnknownTargets(t *testing.T) {
	cases := []iocontracts.ReassignmentChange{
		{ChangeKind: iocontracts.ReassignmentAddFamilyQuota, CadevolveProgramFamilyID: "missing", TaskReasoningStepCount: 2, Count: 1},
		{ChangeKind: iocontracts.ReassignmentAddFamilyQuota, CadevolveProgramFamilyID: "fam-a", TaskReasoningStepCount: 4, Count: 1},
		{ChangeKind: iocontracts.ReassignmentAddFamilyQuota, CadevolveProgramFamilyID: "fam-a", TaskReasoningStepCount: 2, Count: 0},
		{ChangeKind: "bogus", CadevolveProgramFamilyID: "fam-a", TaskReasoningStepCount: 2, Count: 1},
	}
	for _, change := range cases {
		if _, err := ApplyReassignment(residualPlan(), change, 1.5); err == nil {
			t.Fatalf("change %+v was accepted", change)
		}
	}
}
