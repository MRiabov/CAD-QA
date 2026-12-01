package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func budgetTestProgram(t *testing.T) (ProgramGraph, *graphView) {
	t.Helper()
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 150, faceSurfaceKind: iocontracts.FaceSurfacePlane},
	})
	return ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}, graph
}

func budgetTestPlan() iocontracts.TaskQuotaPlan {
	return iocontracts.TaskQuotaPlan{
		PlanVersion:          1,
		BalancePolicyVersion: 1,
		Subset: map[int]iocontracts.Subset{
			1: iocontracts.SubsetWarmup,
			2: iocontracts.SubsetMain,
		},
	}
}

// Test03bProgramAttemptCeilingStopsThePass pins the per-program ceiling: a
// request with a larger per-request budget still stops at the program ceiling
// with attempt_gate, and the pass does not spend the extra witnesses.
func Test03bProgramAttemptCeilingStopsThePass(t *testing.T) {
	program, graph := budgetTestProgram(t)
	request := constructionRequest{
		programSHA256: program.ProgramSHA256,
		family:        program.CadevolveProgramFamilyID,
		split:         program.Split,
		category:      iocontracts.TargetFace,
		meaning:       iocontracts.AnswerArea,
		format:        iocontracts.FormatNumber,
		steps:         3,
		quota:         5,
		attemptBudget: 20,
		searchBudget:  2000,
	}
	outcome, err := constructProgramOnGraph(program, Input{
		Plan:             budgetTestPlan(),
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 1},
		Limits:           testConstructionLimits,
	}, graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	if len(outcome.stops) != 1 {
		t.Fatalf("stops = %d, want one attempt-gate stop: %+v", len(outcome.stops), outcome.stops)
	}
	stop := outcome.stops[0]
	if stop.detail != stopAttemptGate.detail() {
		t.Fatalf("stop detail = %q, want %q", stop.detail, stopAttemptGate.detail())
	}
	if stop.attempts > 1 {
		t.Fatalf("attempts = %d, want at most the program ceiling 1", stop.attempts)
	}
}

// Test03bFailedRequestDoesNotLadder pins the normal failure path: a failed
// request spends its witness attempts and records the stop, without a second
// ladder of shorter searches.
func Test03bFailedRequestDoesNotLadder(t *testing.T) {
	program, graph := budgetTestProgram(t)
	request := constructionRequest{
		programSHA256: program.ProgramSHA256,
		family:        program.CadevolveProgramFamilyID,
		split:         program.Split,
		category:      iocontracts.TargetFace,
		meaning:       iocontracts.AnswerArea,
		format:        iocontracts.FormatNumber,
		steps:         6,
		quota:         1,
		attemptBudget: 20,
		searchBudget:  2000,
	}
	outcome, err := constructProgramOnGraph(program, Input{
		Plan:             budgetTestPlan(),
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 200},
		Limits:           testConstructionLimits,
	}, graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	if len(outcome.stops) != 1 {
		t.Fatalf("stops = %d, want one stop", len(outcome.stops))
	}
	stop := outcome.stops[0]
	if stop.detail != stopNoCover.detail() &&
		stop.detail != stopSearchBudget.detail() &&
		stop.detail != stopAnswerCandidatesExhausted.detail() {
		t.Fatalf("stop detail = %q, want no_cover, search_budget, or answer_candidates_exhausted", stop.detail)
	}
	if stop.attempts > 3 {
		t.Fatalf("attempts = %d, want at most the three witnesses (no ladder)", stop.attempts)
	}
}

// Test03bProgramEffortWaterFill pins the per-program effort allocation: every
// request receives its floor before any extra, the extra follows the rank and
// the cell ceiling, and when the floors exceed the remaining ceiling the rank
// decides which requests are funded.
func Test03bProgramEffortWaterFill(t *testing.T) {
	newScheduler := func(spent int) *fillScheduler {
		return &fillScheduler{
			fill: shared.FillBalancePolicy{ProgramAttemptCeiling: 10, CellAttemptShare: 0.5},
			ledger: &iocontracts.TargetLedger{
				ProgramAttempts: map[string]int{"p": spent},
			},
		}
	}
	floors := []int{2, 2, 2}
	requests := func() map[string][]constructionRequest {
		return map[string][]constructionRequest{"p": {
			{programSHA256: "p", attemptBudget: floors[0], sequence: 0},
			{programSHA256: "p", attemptBudget: floors[1], sequence: 1},
			{programSHA256: "p", attemptBudget: floors[2], sequence: 2},
		}}
	}
	budgets := func(requests map[string][]constructionRequest) []int {
		result := make([]int, 3)
		for index, request := range requests["p"] {
			result[index] = request.attemptBudget
		}
		return result
	}

	scheduler := newScheduler(0)
	batch := requests()
	scheduler.allocateProgramCeilings(batch)
	if got := budgets(batch); got[0] != 5 || got[1] != 3 || got[2] != 2 {
		t.Fatalf("extra water-fill = %v, want [5 3 2]", got)
	}

	scheduler = newScheduler(5)
	batch = requests()
	batch["p"][0].attemptBudget = 4
	batch["p"][1].attemptBudget = 4
	batch["p"][2].attemptBudget = 4
	scheduler.allocateProgramCeilings(batch)
	if got := budgets(batch); got[0] != 4 || got[1] != 1 || got[2] != 0 {
		t.Fatalf("floor water-fill = %v, want [4 1 0]", got)
	}

	scheduler = newScheduler(0)
	single := map[string][]constructionRequest{"p": {{programSHA256: "p", attemptBudget: 2, sequence: 0}}}
	scheduler.allocateProgramCeilings(single)
	if got := single["p"][0].attemptBudget; got != 5 {
		t.Fatalf("single request budget = %d, want the cell ceiling 5", got)
	}

	scheduler = &fillScheduler{
		fill:   shared.FillBalancePolicy{ProgramAttemptCeiling: 0},
		ledger: &iocontracts.TargetLedger{ProgramAttempts: map[string]int{}},
	}
	batch = requests()
	scheduler.allocateProgramCeilings(batch)
	if got := budgets(batch); got[0] != 2 || got[1] != 2 || got[2] != 2 {
		t.Fatalf("unlimited ceiling = %v, want the floors [2 2 2]", got)
	}
}

// Test03bProgramAttemptCeilingSurvivesReentry pins the persisted spend: a
// program that already spent its plan-revision ceiling records attempt_gate
// with no attempt on the next pass.
func Test03bProgramAttemptCeilingSurvivesReentry(t *testing.T) {
	program, graph := budgetTestProgram(t)
	request := constructionRequest{
		programSHA256: program.ProgramSHA256,
		family:        program.CadevolveProgramFamilyID,
		split:         program.Split,
		category:      iocontracts.TargetFace,
		meaning:       iocontracts.AnswerArea,
		format:        iocontracts.FormatNumber,
		steps:         3,
		quota:         1,
		attemptBudget: 20,
		searchBudget:  2000,
	}
	outcome, err := constructProgramOnGraph(program, Input{
		Plan:             budgetTestPlan(),
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 1},
		Limits:           testConstructionLimits,
		programAttempts:  map[string]int{program.ProgramSHA256: 1},
	}, graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	if outcome.attempts != 0 {
		t.Fatalf("attempts = %d, want none after the ceiling was spent", outcome.attempts)
	}
	if len(outcome.stops) != 1 || outcome.stops[0].detail != stopAttemptGate.detail() {
		t.Fatalf("stops = %+v, want one attempt_gate", outcome.stops)
	}
}
