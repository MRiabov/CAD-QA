package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Test03bPruneInfeasibleCell pins the pre-constructor filters: a cell with no
// candidate records quota_target_unassigned, and a clue count above the graph's
// necessary-clue bound records no_cover without spending an attempt.
func Test03bPruneInfeasibleCell(t *testing.T) {
	program, graph := budgetTestProgram(t)
	run := func(request constructionRequest) programOutcome {
		t.Helper()
		outcome, err := constructProgramOnGraph(program, Input{
			Plan:             budgetTestPlan(),
			ConstructionSeed: 1,
			Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 100},
			Limits:           testConstructionLimits,
		}, graph, []constructionRequest{request})
		if err != nil {
			t.Fatalf("program pass: %v", err)
		}
		return outcome
	}

	noCandidate := constructionRequest{
		programSHA256: program.ProgramSHA256,
		family:        program.CadevolveProgramFamilyID,
		split:         program.Split,
		category:      iocontracts.TargetEdge,
		meaning:       iocontracts.AnswerLength,
		format:        iocontracts.FormatNumber,
		steps:         3,
		quota:         1,
		attemptBudget: 20,
		searchBudget:  2000,
	}
	outcome := run(noCandidate)
	if outcome.attempts != 0 {
		t.Fatalf("no-candidate attempts = %d, want 0", outcome.attempts)
	}
	if len(outcome.stops) != 1 || outcome.stops[0].detail != iocontracts.DetailQuotaTargetUnassigned {
		t.Fatalf("no-candidate stops = %+v, want quota_target_unassigned", outcome.stops)
	}

	tooLong := noCandidate
	tooLong.category = iocontracts.TargetFace
	tooLong.meaning = iocontracts.AnswerArea
	tooLong.steps = 10
	outcome = run(tooLong)
	if outcome.attempts != 0 {
		t.Fatalf("clue-bound attempts = %d, want 0", outcome.attempts)
	}
	if len(outcome.stops) != 1 || outcome.stops[0].detail != iocontracts.DetailNoCover {
		t.Fatalf("clue-bound stops = %+v, want no_cover", outcome.stops)
	}
	if outcome.stops[0].rejected == 0 {
		t.Fatalf("clue-bound stop = %+v, want a recorded no_cover rejection", outcome.stops[0])
	}
}
