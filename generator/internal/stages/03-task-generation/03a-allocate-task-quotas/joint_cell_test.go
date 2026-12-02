package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// jointTestSupport is a hand-built support projection with one constructible
// joint pair and two marginal values that never pair with it.
func jointTestSupport() planSupport {
	support := planSupport{
		steps:                []int{3},
		categoriesByStep:     map[int][]iocontracts.TargetCategory{3: {iocontracts.TargetFace, iocontracts.TargetOperation}},
		meaningsByStep:       map[int][]iocontracts.AnswerMeaning{3: {iocontracts.AnswerArea, iocontracts.AnswerVolume}},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{3: {iocontracts.FormatNumber}},
		clueTypesByStep:      map[int][]iocontracts.ClueType{3: {iocontracts.ClueProperty}},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
		jointByStep: map[int][]jointCell{
			3: {{category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea}},
		},
		censusBySplit: map[iocontracts.Split][]iocontracts.ProgramCapabilityCensus{
			iocontracts.SplitTrain: {{
				MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
					TargetCategory: iocontracts.TargetFace,
					AnswerMeaning:  iocontracts.AnswerArea,
					MaxSteps:       3,
				}},
			}},
		},
	}
	return support
}

// Test03aJointCellAdmitsOnlyConstructiblePairs pins TG-32: a category or answer
// meaning that the support table cannot pair at the step is not a task target,
// even when its marginal row is supported.
func Test03aJointCellAdmitsOnlyConstructiblePairs(t *testing.T) {
	policy := testBalancePolicy(500)
	support := jointTestSupport()
	allocation := allocateQuotaTargets(
		policy,
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 60}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 120}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	targets := map[iocontracts.QuotaTargetRef]iocontracts.QuotaTarget{}
	for _, target := range allocation.targets {
		targets[quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue)] = target
	}
	face := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "face")]
	operation := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "operation")]
	area := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "area")]
	volume := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "volume")]
	if face.CandidateTargetCount == 0 {
		t.Fatalf("the constructible face cell got no target")
	}
	if area.CandidateTargetCount == 0 {
		t.Fatalf("the constructible area cell got no target")
	}
	if operation.CandidateTargetCount != 0 {
		t.Fatalf("operation got %d candidate tasks with no joint cell", operation.CandidateTargetCount)
	}
	if volume.CandidateTargetCount != 0 {
		t.Fatalf("volume got %d candidate tasks with no joint cell", volume.CandidateTargetCount)
	}
	details := detailMap(allocation.details)
	if details[quotaRef(operation.Split, operation.TaskReasoningStepCount, operation.QuotaDimension, operation.DimensionValue)] != iocontracts.DetailQuotaTargetUnassigned {
		t.Fatalf("operation detail = %q, want quota_target_unassigned", details[quotaRef(operation.Split, operation.TaskReasoningStepCount, operation.QuotaDimension, operation.DimensionValue)])
	}
	if details[quotaRef(volume.Split, volume.TaskReasoningStepCount, volume.QuotaDimension, volume.DimensionValue)] != iocontracts.DetailQuotaTargetUnassigned {
		t.Fatalf("volume detail = %q, want quota_target_unassigned", details[quotaRef(volume.Split, volume.TaskReasoningStepCount, volume.QuotaDimension, volume.DimensionValue)])
	}
}

// Test03aJointCellNeedsAProgramInTheSplit pins the pool half: a supported pair
// with no program in the split is a plan-time capability miss, not a request.
func Test03aJointCellNeedsAProgramInTheSplit(t *testing.T) {
	policy := testBalancePolicy(500)
	support := jointTestSupport()
	support.censusBySplit[iocontracts.SplitTrain] = []iocontracts.ProgramCapabilityCensus{{
		MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
			TargetCategory: iocontracts.TargetFace,
			AnswerMeaning:  iocontracts.AnswerVolume,
			MaxSteps:       3,
		}},
	}}
	allocation := allocateQuotaTargets(
		policy,
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 60}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 120}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	targets := map[iocontracts.QuotaTargetRef]iocontracts.QuotaTarget{}
	for _, target := range allocation.targets {
		targets[quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue)] = target
	}
	face := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, "face")]
	area := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, "area")]
	if face.CandidateTargetCount != 0 || area.CandidateTargetCount != 0 {
		t.Fatalf("a joint cell with no eligible program was planned: face %d area %d",
			face.CandidateTargetCount, area.CandidateTargetCount)
	}
}
