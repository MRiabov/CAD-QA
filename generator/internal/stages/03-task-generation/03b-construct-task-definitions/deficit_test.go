package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bProbeDeficit pins the failure-mode rule: a membership request on a
// state with no surviving point probe is a probe deficit. No definition was
// attempted, so it writes no failure row and accepts no membership task.
func Test03bProbeDeficit(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
	})
	if graph.hasPointProbe() {
		t.Fatalf("the synthetic state has a point probe")
	}
	program := ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:          1,
		BalancePolicyVersion: 1,
		Subset:               map[int]iocontracts.Subset{1: iocontracts.SubsetWarmup},
	}
	request := constructionRequest{
		programSHA256: graph.programSHA256,
		family:        "fixture-family",
		split:         iocontracts.SplitTrain,
		category:      iocontracts.TargetSolidState,
		meaning:       iocontracts.AnswerMembership,
		format:        iocontracts.FormatBoolean,
		steps:         1,
		quota:         1,
		attemptBudget: 4,
	}
	outcome, err := constructProgramOnGraph(program, Input{Plan: plan, ConstructionSeed: 1}, graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	if len(outcome.definitions) != 0 {
		t.Fatalf("a membership task was accepted without a point probe")
	}
	if len(outcome.failures) != 0 {
		t.Fatalf("a probe deficit wrote %d failure rows, want none", len(outcome.failures))
	}
	if len(outcome.stops) != 1 {
		t.Fatalf("stops = %d, want one probe stop", len(outcome.stops))
	}
	stop := outcome.stops[0]
	if !stop.probeDeficit {
		t.Fatalf("stop is not a probe deficit: %+v", stop)
	}
	if stop.remaining != 1 {
		t.Fatalf("remaining count = %d, want 1", stop.remaining)
	}
}
