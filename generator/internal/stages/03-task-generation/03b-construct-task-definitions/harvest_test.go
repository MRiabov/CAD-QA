package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestHarvestStepsUseTheExactRows pins the product gate: a harvest is allowed
// only up to the remaining count on the category, answer meaning, and answer
// format rows at that step, and up to the program's remaining task capacity.
func TestHarvestStepsUseTheExactRows(t *testing.T) {
	category := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 5,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(iocontracts.TargetFace),
	}
	meaning := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 5,
		QuotaDimension:         iocontracts.DimensionAnswerMeaning,
		DimensionValue:         string(iocontracts.AnswerArea),
	}
	format := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 5,
		QuotaDimension:         iocontracts.DimensionAnswerFormat,
		DimensionValue:         string(iocontracts.FormatNumber),
	}
	stepSeven := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 7,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(iocontracts.TargetFace),
	}
	scheduler := &fillScheduler{
		rows: map[iocontracts.QuotaTargetRef]*iocontracts.TargetRow{
			category:  {QuotaTarget: category, RemainingCount: 5},
			meaning:   {QuotaTarget: meaning, RemainingCount: 2},
			format:    {QuotaTarget: format, RemainingCount: 4},
			stepSeven: {QuotaTarget: stepSeven, RemainingCount: 1},
		},
		reserved: map[iocontracts.QuotaTargetRef]int{},
	}
	cells := map[fillCellKey]int{
		{split: iocontracts.SplitTrain, step: 5, category: iocontracts.TargetFace}: 5,
		{split: iocontracts.SplitTrain, step: 7, category: iocontracts.TargetFace}: 1,
		{split: iocontracts.SplitTrain, step: 9, category: iocontracts.TargetFace}: 3,
	}
	got := scheduler.harvestStepsFor(
		fillCellKey{split: iocontracts.SplitTrain, step: 9, category: iocontracts.TargetFace},
		iocontracts.AnswerArea,
		iocontracts.FormatNumber,
		cells,
		10,
	)
	if got[5] != 2 {
		t.Fatalf("step-5 harvest capacity = %d, want the answer-meaning row's 2", got[5])
	}
	if got[7] != 1 {
		t.Fatalf("step-7 harvest capacity = %d, want 1", got[7])
	}
	if _, ok := got[9]; ok {
		t.Fatalf("the target step is in the harvest map: %v", got)
	}

	scheduler.reserved[meaning] = 1
	got = scheduler.harvestStepsFor(
		fillCellKey{split: iocontracts.SplitTrain, step: 9, category: iocontracts.TargetFace},
		iocontracts.AnswerArea,
		iocontracts.FormatNumber,
		cells,
		10,
	)
	if got[5] != 1 {
		t.Fatalf("reserved step-5 harvest capacity = %d, want 1", got[5])
	}

	got = scheduler.harvestStepsFor(
		fillCellKey{split: iocontracts.SplitTrain, step: 9, category: iocontracts.TargetFace},
		iocontracts.AnswerArea,
		iocontracts.FormatNumber,
		cells,
		1,
	)
	if got[5] != 1 || got[7] != 1 {
		t.Fatalf("program-capped harvest = %v, want every step capped at 1", got)
	}
}
