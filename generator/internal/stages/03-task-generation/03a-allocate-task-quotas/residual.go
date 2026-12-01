package allocate_task_quotas

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// ApplyReassignment returns the next plan revision after one fast-loop change.
// The prior plan is not mutated: the maps and target rows are copied before the
// change, so the caller's accepted revision stays valid. The plan stores no
// family task quota, family task reasoning step quota, or family attempt budget
// (TG-23, TG-24).
func ApplyReassignment(plan iocontracts.TaskQuotaPlan, request iocontracts.ProgramReassignmentRequest) (iocontracts.TaskQuotaPlan, error) {
	change := request.RequestedChange
	next := plan
	next.FamilyAssignment = make(map[string]iocontracts.FamilyAssignment, len(plan.FamilyAssignment))
	for family, assignment := range plan.FamilyAssignment {
		next.FamilyAssignment[family] = assignment
	}
	next.FamilyProfiles = make(map[string]iocontracts.FamilyProfile, len(plan.FamilyProfiles))
	for family, capabilityProfile := range plan.FamilyProfiles {
		next.FamilyProfiles[family] = capabilityProfile
	}
	next.QuotaTargets = append([]iocontracts.QuotaTarget{}, plan.QuotaTargets...)
	next.ClueQuotas = append([]iocontracts.ClueQuota{}, plan.ClueQuotas...)
	parent := plan.PlanVersion

	switch change.ChangeKind {
	case iocontracts.ReassignmentAddFamilyTaskCapacity:
		if change.CadevolveProgramFamilyID == "" {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("add_family_capacity names no family")
		}
		if change.Count < 1 {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("add_family_capacity has count %d", change.Count)
		}
		assignment, ok := next.FamilyAssignment[change.CadevolveProgramFamilyID]
		if !ok {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("family %s has no assignment", change.CadevolveProgramFamilyID)
		}
		assignment.FamilyTaskCapacity += change.Count
		next.FamilyAssignment[assignment.CadevolveProgramFamilyID] = assignment
		capabilityProfile := next.FamilyProfiles[assignment.CadevolveProgramFamilyID]
		capabilityProfile.FamilyTaskCapacity = assignment.FamilyTaskCapacity
		next.FamilyProfiles[assignment.CadevolveProgramFamilyID] = capabilityProfile
	case iocontracts.ReassignmentRelaxTarget:
		if change.Count < 1 {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("relax_target has count %d", change.Count)
		}
		index := -1
		for targetIndex, target := range next.QuotaTargets {
			if target.Split != request.QuotaTarget.Split ||
				target.TaskReasoningStepCount != request.QuotaTarget.TaskReasoningStepCount ||
				target.QuotaDimension != request.QuotaTarget.QuotaDimension ||
				target.DimensionValue != request.QuotaTarget.DimensionValue {
				continue
			}
			index = targetIndex
			break
		}
		if index < 0 {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("relax_target names an unknown quota target %+v", request.QuotaTarget)
		}
		next.QuotaTargets[index].ReleaseMaximum += change.Count
		next.QuotaTargets[index].CandidateMaximum += change.Count
		next.QuotaTargets[index].ReleaseTargetCount += change.Count
		next.QuotaTargets[index].CandidateTargetCount += change.Count
	case iocontracts.ReassignmentRaiseRequestAttempts:
		if change.CadevolveProgramFamilyID == "" {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("raise_request_attempts names no family")
		}
		// The hint is applied by 03b from the ledger decision; the plan content is
		// unchanged and only the revision moves.
	case iocontracts.ReassignmentNoChange:
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("no_change is not a plan change")
	default:
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("reassignment change kind %q is not in the closed set", change.ChangeKind)
	}
	next.PlanVersion = plan.PlanVersion + 1
	next.ParentPlanVersion = &parent
	return next, nil
}

// ApplyReassignments returns one plan revision that carries every fast-loop
// change in the batch. Each change is applied in order; the revision moves by
// one regardless of how many changes it carries, because 03b reads every
// raise-request-attempts hint from the ledger in one re-entry.
func ApplyReassignments(plan iocontracts.TaskQuotaPlan, requests []iocontracts.ProgramReassignmentRequest) (iocontracts.TaskQuotaPlan, error) {
	if len(requests) == 0 {
		return plan, nil
	}
	next := plan
	for _, request := range requests {
		var err error
		next, err = ApplyReassignment(next, request)
		if err != nil {
			return iocontracts.TaskQuotaPlan{}, err
		}
	}
	next.PlanVersion = plan.PlanVersion + 1
	parent := plan.PlanVersion
	next.ParentPlanVersion = &parent
	return next, nil
}
