package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// solidStateMeaningScheduler is the step-1 solid-state cell from the P1 mixed
// run: extent carries the largest remaining meaning row, but it is late in the
// AnswerMeaning enum.
func solidStateMeaningScheduler() *fillScheduler {
	cell := fillCellKey{
		split:    iocontracts.SplitTrain,
		step:     1,
		category: iocontracts.TargetSolidState,
	}
	remaining := map[iocontracts.AnswerMeaning]int{
		iocontracts.AnswerVolume:     1,
		iocontracts.AnswerCount:      1,
		iocontracts.AnswerMembership: 5,
		iocontracts.AnswerPosition:   1,
		iocontracts.AnswerExtent:     6,
	}
	rows := map[iocontracts.QuotaTargetRef]*iocontracts.TargetRow{}
	for meaning, count := range remaining {
		ref := iocontracts.QuotaTargetRef{
			Split:                  cell.split,
			TaskReasoningStepCount: cell.step,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         string(meaning),
		}
		rows[ref] = &iocontracts.TargetRow{
			QuotaTarget:    ref,
			RemainingCount: count,
		}
	}
	return &fillScheduler{rows: rows}
}

func solidStateMeaningCandidate() *scheduledCandidate {
	return &scheduledCandidate{
		cell: fillCellKey{
			split:    iocontracts.SplitTrain,
			step:     1,
			category: iocontracts.TargetSolidState,
		},
		meanings: []iocontracts.AnswerMeaning{
			iocontracts.AnswerVolume,
			iocontracts.AnswerCount,
			iocontracts.AnswerMembership,
			iocontracts.AnswerPosition,
			iocontracts.AnswerExtent,
		},
	}
}

func allocatedMeaningQuotas(allocations []meaningAllocation) map[iocontracts.AnswerMeaning]int {
	quotas := map[iocontracts.AnswerMeaning]int{}
	for _, allocation := range allocations {
		quotas[allocation.meaning] = allocation.quota
	}
	return quotas
}

// TestAllocateMeaningsTakesTheLargestMeaningDeficitFirst pins the fix for the
// P1 mixed run's zero extent tasks: the coverage pass must spend the first unit
// on the meaning with the largest remaining row, not on the first enum value.
func TestAllocateMeaningsTakesTheLargestMeaningDeficitFirst(t *testing.T) {
	scheduler := solidStateMeaningScheduler()
	candidate := solidStateMeaningCandidate()

	allocations := scheduler.allocateMeanings(candidate, 1)
	if len(allocations) != 1 {
		t.Fatalf("one task allocated to %d meanings", len(allocations))
	}
	if allocations[0].meaning != iocontracts.AnswerExtent {
		t.Fatalf("one task went to %q, want extent", allocations[0].meaning)
	}
}

// TestAllocateMeaningsCoversEveryMeaningWhenTheCellHasRoom pins the coverage
// rule: a cell with as many units as supported meanings gives each one a unit,
// even when the meaning is last in the enum.
func TestAllocateMeaningsCoversEveryMeaningWhenTheCellHasRoom(t *testing.T) {
	scheduler := solidStateMeaningScheduler()
	candidate := solidStateMeaningCandidate()

	quotas := allocatedMeaningQuotas(scheduler.allocateMeanings(candidate, len(candidate.meanings)))
	for _, meaning := range candidate.meanings {
		if quotas[meaning] != 1 {
			t.Fatalf("meaning %q got %d tasks, want 1 (all quotas %v)", meaning, quotas[meaning], quotas)
		}
	}
}

// TestAllocateMeaningsCoversTheLargestDeficitsBeforeTheRemainder pins the
// four-unit case: extent and membership have the two largest rows and must both
// appear before the one-unit meanings take a slot.
func TestAllocateMeaningsCoversTheLargestDeficitsBeforeTheRemainder(t *testing.T) {
	scheduler := solidStateMeaningScheduler()
	candidate := solidStateMeaningCandidate()

	quotas := allocatedMeaningQuotas(scheduler.allocateMeanings(candidate, 4))
	if quotas[iocontracts.AnswerExtent] != 1 {
		t.Fatalf("extent got %d tasks, want 1 (all quotas %v)", quotas[iocontracts.AnswerExtent], quotas)
	}
	if quotas[iocontracts.AnswerMembership] != 1 {
		t.Fatalf("membership got %d tasks, want 1 (all quotas %v)", quotas[iocontracts.AnswerMembership], quotas)
	}
}
