package construct_task_definitions

import (
	"fmt"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// highStepPlan is one train-split cell repeated at steps 6 through 10. The plan
// carries the same category, meaning, and format at every step so a request can
// be attributed to a step count without a release support table.
func highStepPlan(program ProgramGraph, steps []int, perStep int) iocontracts.TaskQuotaPlan {
	targets := make([]iocontracts.QuotaTarget, 0, len(steps)*3)
	stepQuotas := map[int]int{}
	for _, step := range steps {
		stepQuotas[step] = perStep
		for _, entry := range []struct {
			dimension iocontracts.QuotaDimension
			value     string
		}{
			{iocontracts.DimensionTargetCategory, string(iocontracts.TargetSolidState)},
			{iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerVolume)},
			{iocontracts.DimensionAnswerFormat, string(iocontracts.FormatNumber)},
		} {
			targets = append(targets, iocontracts.QuotaTarget{
				Split:                  iocontracts.SplitTrain,
				TaskReasoningStepCount: step,
				QuotaDimension:         entry.dimension,
				DimensionValue:         entry.value,
				Minimum:                1,
				ReleaseTargetCount:     perStep,
				ReleaseMaximum:         perStep,
				CandidateTargetCount:   perStep,
				CandidateMaximum:       perStep,
				Priority:               iocontracts.PriorityCoverage,
			})
		}
	}
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:               3,
		BalancePolicyVersion:      1,
		ReleaseTaskCount:          len(steps) * perStep,
		CandidateTaskTarget:       len(steps) * perStep,
		CandidateOversampling:     1,
		CandidateStepQuotas:       map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: stepQuotas},
		QuotaTargets:              targets,
		MaxTaskReasoningStepCount: steps[len(steps)-1],
		FamilyAssignment:          map[string]iocontracts.FamilyAssignment{},
		Subset:                    map[int]iocontracts.Subset{},
	}
	census := schedulerCensus(program)
	census.Census.MaxTaskReasoningStepCount = []iocontracts.TaskStepBound{{
		TargetCategory: iocontracts.TargetSolidState,
		AnswerMeaning:  iocontracts.AnswerVolume,
		MaxSteps:       steps[len(steps)-1],
	}}
	plan.ProgramCensus = []iocontracts.ProgramCensusEntry{census}
	plan.FamilyAssignment[program.CadevolveProgramFamilyID] = iocontracts.FamilyAssignment{
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		ProgramCount:             1,
		FamilyTaskCapacity:       len(steps) * perStep,
	}
	return plan
}

// highStepDefinition is one accepted definition at one step in the high-step
// plan's cell.
func highStepDefinition(step int) iocontracts.TaskDefinition {
	return iocontracts.TaskDefinition{
		TaskID:                 fmt.Sprintf("cadqatask:high-step-%d", step),
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: step,
		TargetCategory:         iocontracts.TargetSolidState,
		AnswerMeaning:          iocontracts.AnswerVolume,
		AnswerFormat:           iocontracts.FormatNumber,
	}
}

// TestSchedulerAndLedgerAtStepsSixToTen pins Q9: the scheduler and ledger are
// asserted above step 5, not the release. The plan targets steps 6 through 10,
// the census admits them, and accepted definitions decrement only the rows they
// name. The P0 release still stops at step 5 by the support table and the P1
// release gate, so this test asserts the scheduler and ledger, not a release
// run.
func TestSchedulerAndLedgerAtStepsSixToTen(t *testing.T) {
	program := ProgramGraph{
		ProgramID:                "cadqaprog:alpha",
		ProgramSHA256:            "alpha-sha256",
		CadevolveProgramFamilyID: "family-alpha",
		Split:                    iocontracts.SplitTrain,
	}
	steps := []int{6, 7, 8, 9, 10, 15, 20}
	plan := highStepPlan(program, steps, 2)
	ledger := schedulerLedger(plan)
	censuses := map[string]iocontracts.ProgramCapabilityCensus{
		program.ProgramSHA256: plan.ProgramCensus[0].Census,
	}
	fill := normalizedFill(shared.FillBalancePolicy{BatchSize: 32, MaxRounds: 1}, 0)
	spend := runSpend{}
	requests, _ := scheduleFillBatch(
		plan, &ledger, []ProgramGraph{program}, censuses, nil, fill, 7, 100, steps[len(steps)-1], spend,
	)
	requested := map[int]int{}
	for _, programRequests := range requests {
		for _, request := range programRequests {
			requested[request.steps] += request.quota
		}
	}
	for _, step := range steps {
		if requested[step] != 2 {
			t.Fatalf("step %d requested %d, want 2 (requested %v)", step, requested[step], requested)
		}
	}
	for step := range requested {
		if step < 6 || step > 20 {
			t.Fatalf("scheduler requested step %d outside the configured steps", step)
		}
	}

	// One accepted step-10 definition decrements the step-10 rows only.
	applyAcceptedDefinitions(&ledger, plan, []iocontracts.TaskDefinition{highStepDefinition(10)})
	for _, row := range ledger.Rows {
		want := plan.QuotaTargets[0].CandidateTargetCount
		if row.QuotaTarget.TaskReasoningStepCount == 10 {
			want--
		}
		if row.QuotaTarget.TaskReasoningStepCount == 10 && row.RemainingCount != want {
			t.Fatalf("step-10 row %+v remaining = %d, want %d", row.QuotaTarget, row.RemainingCount, want)
		}
		if row.QuotaTarget.TaskReasoningStepCount != 10 && row.RemainingCount != want {
			t.Fatalf("step-%d row %+v changed to remaining %d", row.QuotaTarget.TaskReasoningStepCount, row.QuotaTarget, row.RemainingCount)
		}
	}

	// The next batch asks for the remaining step-10 count and never re-asks a
	// step above the plan maximum.
	again, _ := scheduleFillBatch(
		plan, &ledger, []ProgramGraph{program}, censuses, nil, fill, 7, 100, steps[len(steps)-1], spend,
	)
	stepTen := 0
	for _, programRequests := range again {
		for _, request := range programRequests {
			if request.steps == 10 {
				stepTen += request.quota
			}
			if request.steps > steps[len(steps)-1] {
				t.Fatalf("scheduler requested step %d above the plan maximum", request.steps)
			}
		}
	}
	if stepTen != 1 {
		t.Fatalf("step 10 requested %d after one acceptance, want 1", stepTen)
	}
}

// TestSchedulerRefusesStepsAboveThePlanMaximum pins the other half of the
// bound: a plan that stops at step 10 never schedules step 11, even when the
// census reports more distinct answers.
func TestSchedulerRefusesStepsAboveThePlanMaximum(t *testing.T) {
	program := ProgramGraph{
		ProgramID:                "cadqaprog:alpha",
		ProgramSHA256:            "alpha-sha256",
		CadevolveProgramFamilyID: "family-alpha",
		Split:                    iocontracts.SplitTrain,
	}
	plan := highStepPlan(program, []int{10, 11}, 1)
	ledger := schedulerLedger(plan)
	censuses := map[string]iocontracts.ProgramCapabilityCensus{
		program.ProgramSHA256: plan.ProgramCensus[0].Census,
	}
	fill := normalizedFill(shared.FillBalancePolicy{BatchSize: 8, MaxRounds: 1}, 0)
	spend := runSpend{}
	requests, _ := scheduleFillBatch(
		plan, &ledger, []ProgramGraph{program}, censuses, nil, fill, 7, 100, 10, spend,
	)
	for _, programRequests := range requests {
		for _, request := range programRequests {
			if request.steps > 10 {
				t.Fatalf("scheduler requested step %d above max_step 10", request.steps)
			}
		}
	}
}
