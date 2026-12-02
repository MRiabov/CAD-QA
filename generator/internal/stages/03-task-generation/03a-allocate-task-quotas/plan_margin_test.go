package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03aPlanMarginsFitTheTaskReasoningStepQuota pins the joint-demand rule: when the
// policy's per-value minima sum above a step's task quota, the plan records
// the step infeasible instead of writing minima no task set can meet.
func Test03aPlanMarginsFitTheTaskReasoningStepQuota(t *testing.T) {
	support := planSupport{
		steps: []int{1},
		categoriesByStep: map[int][]iocontracts.TargetCategory{
			1: {iocontracts.TargetFace},
		},
		meaningsByStep: map[int][]iocontracts.AnswerMeaning{
			1: {
				iocontracts.AnswerIdentity, iocontracts.AnswerVolume, iocontracts.AnswerArea,
				iocontracts.AnswerLength, iocontracts.AnswerPosition, iocontracts.AnswerCount,
			},
		},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{1: {iocontracts.FormatNumber, iocontracts.FormatMultipleChoice}},
		clueTypesByStep:      map[int][]iocontracts.ClueType{1: {iocontracts.ClueProperty}},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
	}
	// 18 tasks against six meanings whose 1% floor of a 350-task split is 4
	// each: the minima sum to 24, so the step cannot satisfy them.
	allocation := allocateQuotaTargets(
		testBalancePolicy(500),
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {1: 18}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {1: 36}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	minimums := 0
	for _, target := range allocation.targets {
		if target.Split != iocontracts.SplitTrain || target.TaskReasoningStepCount != 1 ||
			target.QuotaDimension != iocontracts.DimensionAnswerMeaning {
			continue
		}
		minimums += target.Minimum
	}
	if minimums > 18 {
		t.Fatalf("meaning minima sum to %d, over the step quota 18", minimums)
	}
	found := false
	for _, detail := range allocation.details {
		if detail.detail == iocontracts.DetailCoverageInfeasible &&
			detail.quotaTarget.QuotaDimension == iocontracts.DimensionAnswerMeaning {
			found = true
		}
	}
	if !found {
		t.Fatalf("a step whose minima cannot fit recorded no coverage_infeasible: %+v", allocation.details)
	}
}
