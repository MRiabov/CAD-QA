package allocate_task_quotas

import (
	"fmt"
	"math"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// ApplyReassignment returns the next plan revision after one fast-loop change.
// The prior plan is not mutated: the maps and the attempt-budget slice are
// copied before the change, so the caller's accepted revision stays valid.
func ApplyReassignment(plan iocontracts.TaskQuotaPlan, change iocontracts.ReassignmentChange, attemptMultiplier float64) (iocontracts.TaskQuotaPlan, error) {
	next := plan
	next.FamilyAssignment = make(map[string]iocontracts.FamilyAssignment, len(plan.FamilyAssignment))
	for family, assignment := range plan.FamilyAssignment {
		steps := make(map[int]int, len(assignment.TaskReasoningStepQuotas))
		for step, quota := range assignment.TaskReasoningStepQuotas {
			steps[step] = quota
		}
		assignment.TaskReasoningStepQuotas = steps
		next.FamilyAssignment[family] = assignment
	}
	next.TaskReasoningStepQuotas = make(map[int]int, len(plan.TaskReasoningStepQuotas))
	for step, quota := range plan.TaskReasoningStepQuotas {
		next.TaskReasoningStepQuotas[step] = quota
	}
	next.ConstructionAttemptBudgets = append([]iocontracts.ConstructionAttemptBudget{}, plan.ConstructionAttemptBudgets...)
	parent := plan.PlanVersion
	next.PlanVersion = plan.PlanVersion + 1
	next.ParentPlanVersion = &parent

	if change.CadevolveProgramFamilyID == "" {
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("reassignment change names no family")
	}
	if change.TaskReasoningStepCount < 1 {
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("reassignment change has task reasoning step %d", change.TaskReasoningStepCount)
	}
	if change.Count < 1 {
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("reassignment change has count %d", change.Count)
	}
	assignment, ok := next.FamilyAssignment[change.CadevolveProgramFamilyID]
	if !ok {
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("reassignment change names family %s, which has no assignment", change.CadevolveProgramFamilyID)
	}
	budgetIndex := -1
	for index, budget := range next.ConstructionAttemptBudgets {
		if budget.CadevolveProgramFamilyID == change.CadevolveProgramFamilyID &&
			budget.TaskReasoningStepCount == change.TaskReasoningStepCount {
			budgetIndex = index
			break
		}
	}
	switch change.ChangeKind {
	case iocontracts.ReassignmentRaiseAttemptBudget:
		if budgetIndex < 0 {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("family %s has no construction attempt budget at step %d", change.CadevolveProgramFamilyID, change.TaskReasoningStepCount)
		}
		next.ConstructionAttemptBudgets[budgetIndex].AttemptBudget += change.Count
	case iocontracts.ReassignmentAddFamilyQuota:
		if !familyHasStepTargets(assignment, change.TaskReasoningStepCount) {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("family %s has no quota targets at step %d", change.CadevolveProgramFamilyID, change.TaskReasoningStepCount)
		}
		assignment.TaskReasoningStepQuotas[change.TaskReasoningStepCount] += change.Count
		assignment.TaskQuota += change.Count
		next.FamilyAssignment[change.CadevolveProgramFamilyID] = assignment
		next.TaskReasoningStepQuotas[change.TaskReasoningStepCount] += change.Count
		extra := int(math.Ceil(float64(change.Count) * attemptMultiplier))
		if budgetIndex >= 0 {
			next.ConstructionAttemptBudgets[budgetIndex].AttemptBudget += maxInt(1, extra)
		} else {
			next.ConstructionAttemptBudgets = append(next.ConstructionAttemptBudgets, iocontracts.ConstructionAttemptBudget{
				CadevolveProgramFamilyID: change.CadevolveProgramFamilyID,
				TaskReasoningStepCount:   change.TaskReasoningStepCount,
				AttemptBudget:            maxInt(1, extra),
			})
		}
	default:
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("reassignment change kind %q is not in the closed set", change.ChangeKind)
	}
	return next, nil
}

func familyHasStepTargets(assignment iocontracts.FamilyAssignment, step int) bool {
	for _, target := range assignment.QuotaTargets {
		if target.TaskReasoningStepCount == step {
			return true
		}
	}
	return false
}
