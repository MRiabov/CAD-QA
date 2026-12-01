package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestAllocationPlansStepsSixToTen pins the planner half of Q9: when the
// support table carries steps above 5, the allocator writes targets at those
// steps instead of stopping at a scope maximum. The projection includes 15 and
// 20 to prove the step set is configurable, not a constant. The P0 support
// table has no such row, so this test supplies the projection directly and
// asserts the allocation, not a release.
func TestAllocationPlansStepsSixToTen(t *testing.T) {
	policy := testBalancePolicy(200)
	steps := []int{6, 7, 8, 9, 10, 15, 20}
	support := planSupport{
		steps:                steps,
		categoriesByStep:     map[int][]iocontracts.TargetCategory{},
		meaningsByStep:       map[int][]iocontracts.AnswerMeaning{},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{},
		clueTypesByStep:      map[int][]iocontracts.ClueType{},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
	}
	for _, step := range steps {
		support.categoriesByStep[step] = []iocontracts.TargetCategory{iocontracts.TargetSolidState}
		support.meaningsByStep[step] = []iocontracts.AnswerMeaning{iocontracts.AnswerVolume}
		support.formatsByStep[step] = []iocontracts.AnswerFormat{iocontracts.FormatNumber}
		support.clueTypesByStep[step] = []iocontracts.ClueType{iocontracts.ClueProperty}
		support.reductionFormsByStep[step] = []iocontracts.ClueReductionForm{iocontracts.ReductionFiltered}
	}
	releaseSteps := map[iocontracts.Split]map[int]int{
		iocontracts.SplitTrain:      {6: 4, 7: 4, 8: 4, 9: 4, 10: 4, 15: 4, 20: 4},
		iocontracts.SplitValidation: {10: 5, 20: 5},
		iocontracts.SplitTest:       {10: 5, 20: 5},
	}
	candidateSteps := map[iocontracts.Split]map[int]int{
		iocontracts.SplitTrain:      {6: 8, 7: 8, 8: 8, 9: 8, 10: 8, 15: 8, 20: 8},
		iocontracts.SplitValidation: {10: 10, 20: 10},
		iocontracts.SplitTest:       {10: 10, 20: 10},
	}
	allocation := allocateQuotaTargets(
		policy,
		support,
		releaseSteps,
		candidateSteps,
		map[iocontracts.Split]int{
			iocontracts.SplitTrain:      20,
			iocontracts.SplitValidation: 5,
			iocontracts.SplitTest:       5,
		},
		7,
		2,
	)
	targetsAtStep := map[int]int{}
	for _, target := range allocation.targets {
		if target.QuotaDimension == iocontracts.DimensionTargetCategory {
			targetsAtStep[target.TaskReasoningStepCount] += target.ReleaseTargetCount
		}
	}
	for _, step := range steps {
		if targetsAtStep[step] == 0 {
			t.Fatalf("allocation has no target at step %d: %v", step, targetsAtStep)
		}
	}
	// The step-10 task count reaches the allocation, independent of the
	// single-value share cap.
	for _, split := range []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest} {
		if allocation.releaseOccurrences[split][10] == 0 {
			t.Fatalf("allocator dropped step 10 at split %s", split)
		}
		if allocation.releaseOccurrences[split][20] == 0 {
			t.Fatalf("allocator dropped step 20 at split %s", split)
		}
	}
	// The clue and meaning targets also exist above step 5.
	if !hasTargetAt(allocation.targets, iocontracts.DimensionAnswerMeaning, 10) {
		t.Fatalf("allocation has no step-10 answer meaning target")
	}
	if !hasTargetAt(allocation.targets, iocontracts.DimensionClueType, 10) {
		t.Fatalf("allocation has no step-10 clue target")
	}
}

func hasTargetAt(targets []iocontracts.QuotaTarget, dimension iocontracts.QuotaDimension, step int) bool {
	for _, target := range targets {
		if target.QuotaDimension == dimension && target.TaskReasoningStepCount == step && target.CandidateTargetCount > 0 {
			return true
		}
	}
	return false
}
