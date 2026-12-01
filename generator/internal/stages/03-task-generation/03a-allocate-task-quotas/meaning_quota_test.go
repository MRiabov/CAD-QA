package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestMeaningTargetsFillTheTaskReasoningStepQuota pins the release bound
// placement: the answer-meaning cap is a share of the Split task target, not of
// the Task reasoning step quota
// (c-quota-allocation.md#coverage-bounds-and-plan-caps). With that denominator,
// a step with seven supported meanings could plan only 82 of 114 tasks,
// leaving a third of the step unnamed.
func TestMeaningTargetsFillTheTaskReasoningStepQuota(t *testing.T) {
	policy := testBalancePolicy(500)
	cases := []struct {
		step     int
		meanings []iocontracts.AnswerMeaning
		quota    int
	}{
		{1, []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity,
			iocontracts.AnswerVolume,
			iocontracts.AnswerArea,
			iocontracts.AnswerLength,
			iocontracts.AnswerPosition,
			iocontracts.AnswerCount,
			iocontracts.AnswerExtent,
			iocontracts.AnswerMembership,
		}, 19},
		{3, []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity,
			iocontracts.AnswerVolume,
			iocontracts.AnswerArea,
			iocontracts.AnswerLength,
			iocontracts.AnswerPosition,
			iocontracts.AnswerMaterialChange,
			iocontracts.AnswerTopologyChange,
		}, 114},
		{6, []iocontracts.AnswerMeaning{iocontracts.AnswerPosition}, 27},
	}
	for _, testCase := range cases {
		support := planSupport{
			steps:                []int{testCase.step},
			categoriesByStep:     map[int][]iocontracts.TargetCategory{},
			meaningsByStep:       map[int][]iocontracts.AnswerMeaning{testCase.step: testCase.meanings},
			formatsByStep:        map[int][]iocontracts.AnswerFormat{},
			clueTypesByStep:      map[int][]iocontracts.ClueType{},
			reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
		}
		support.categoriesByStep[testCase.step] = []iocontracts.TargetCategory{
			iocontracts.TargetEdge, iocontracts.TargetFace, iocontracts.TargetOperation,
			iocontracts.TargetRegion, iocontracts.TargetVertex,
		}
		support.formatsByStep[testCase.step] = []iocontracts.AnswerFormat{
			iocontracts.FormatNumber, iocontracts.FormatMultipleChoice, iocontracts.FormatCoordinate,
		}
		support.clueTypesByStep[testCase.step] = []iocontracts.ClueType{
			iocontracts.ClueProperty, iocontracts.ClueComparison, iocontracts.ClueRelation,
		}
		support.reductionFormsByStep[testCase.step] = []iocontracts.ClueReductionForm{iocontracts.ReductionFiltered}
		allocation := allocateQuotaTargets(
			policy,
			support,
			map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {testCase.step: testCase.quota}},
			map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {testCase.step: testCase.quota * 2}},
			map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
			7,
			2,
		)
		sum := 0
		for _, target := range allocation.targets {
			if target.Split != iocontracts.SplitTrain ||
				target.TaskReasoningStepCount != testCase.step ||
				target.QuotaDimension != iocontracts.DimensionAnswerMeaning {
				continue
			}
			sum += target.ReleaseTargetCount
		}
		if sum != testCase.quota {
			t.Fatalf("step %d meanings sum to %d, want the Task reasoning step quota %d", testCase.step, sum, testCase.quota)
		}
	}
}
