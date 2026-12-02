package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Test03bTaskReasoningStepQuotaIsAFillDimension pins TG-34: a split whose step-1 quota is
// met does not keep scoring step 1 while step 2 is underfilled, even though the
// split total is short.
func Test03bTaskReasoningStepQuotaIsAFillDimension(t *testing.T) {
	program := supplyTestProgram("alpha")
	plan := schedulerPlan([]ProgramGraph{program}, 10)
	plan.CandidateStepQuotas = map[iocontracts.Split]map[int]int{
		iocontracts.SplitTrain: {1: 5, 2: 5},
	}
	plan.ProgramCensus[0].Census.MaxTaskReasoningStepCount = []iocontracts.TaskStepBound{{
		TargetCategory: iocontracts.TargetSolidState,
		AnswerMeaning:  iocontracts.AnswerVolume,
		MaxSteps:       2,
	}}
	stepTwo := iocontracts.QuotaTarget{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 2,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(iocontracts.TargetSolidState),
		Minimum:                1,
		ReleaseTargetCount:     5,
		ReleaseMaximum:         5,
		CandidateTargetCount:   5,
		CandidateMaximum:       5,
		Priority:               iocontracts.PriorityBalance,
	}
	plan.QuotaTargets = append(plan.QuotaTargets, stepTwo)
	ledger := schedulerLedger(plan)
	for index := range ledger.Rows {
		row := &ledger.Rows[index]
		if row.QuotaTarget.QuotaDimension == iocontracts.DimensionTargetCategory &&
			row.QuotaTarget.TaskReasoningStepCount == 1 {
			row.AcceptedCount = row.RemainingCount
			row.RemainingCount = 0
		}
	}
	censuses := map[string]iocontracts.ProgramCapabilityCensus{program.ProgramSHA256: plan.ProgramCensus[0].Census}
	scheduler := newFillScheduler(
		plan, &ledger, []ProgramGraph{program}, censuses, nil,
		normalizedFill(shared.FillBalancePolicy{BatchSize: 16}, 0), 7, 2000, 2,
	)
	stepOne := fillCellKey{split: iocontracts.SplitTrain, step: 1, category: iocontracts.TargetSolidState}
	if _, ok := scheduler.cellRemaining[stepOne]; ok {
		t.Fatalf("a met step-1 quota was still scored")
	}
	stepTwoKey := fillCellKey{split: iocontracts.SplitTrain, step: 2, category: iocontracts.TargetSolidState}
	if scheduler.cellRemaining[stepTwoKey] != 5 {
		t.Fatalf("step-2 remaining = %d, want 5", scheduler.cellRemaining[stepTwoKey])
	}
}
