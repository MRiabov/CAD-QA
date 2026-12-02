package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestPreferredOperationsRanksNormalizedDeficit pins the steering order: the
// ratio, not the raw remaining count, decides, a filled operation is omitted,
// and a tie follows the declared order.
func TestPreferredOperationsRanksNormalizedDeficit(t *testing.T) {
	base := iocontracts.QuotaTargetRef{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 3,
		QuotaDimension:         iocontracts.DimensionOperation,
	}
	targets := []iocontracts.QuotaTarget{}
	rows := []iocontracts.TargetRow{}
	add := func(operation string, target, remaining int) {
		ref := base
		ref.DimensionValue = operation
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  ref.Split,
			TaskReasoningStepCount: ref.TaskReasoningStepCount,
			QuotaDimension:         ref.QuotaDimension,
			DimensionValue:         ref.DimensionValue,
			CandidateTargetCount:   target,
		})
		rows = append(rows, iocontracts.TargetRow{QuotaTarget: ref, RemainingCount: remaining})
	}
	add("centroid", 100, 20)
	add("length", 10, 9)
	add("angle", 10, 9)
	add("volume", 10, 0)
	ledger := iocontracts.TargetLedger{Rows: rows}
	scheduler := &fillScheduler{
		plan: iocontracts.TaskQuotaPlan{QuotaTargets: targets},
		rows: rowIndexPointers(ledger.Rows),
		fill: shared.FillBalancePolicy{OperationPreference: []iocontracts.ClueOperation{iocontracts.OperationLength, iocontracts.OperationAngle}},
	}
	got := scheduler.preferredOperations(fillCellKey{split: iocontracts.SplitTrain, step: 3, category: iocontracts.TargetFace})
	want := []iocontracts.ClueOperation{
		iocontracts.OperationLength,
		iocontracts.OperationAngle,
		iocontracts.OperationCentroid,
	}
	if len(got) != len(want) {
		t.Fatalf("preferred operations = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("preferred operations = %v, want %v", got, want)
		}
	}
}
