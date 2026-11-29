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
	targets := []iocontracts.QuotaTarget{
		{
			TaskReasoningStepCount: 1,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         string(iocontracts.TargetSolidState),
			Minimum:                1, QuotaTargetCount: 1, Maximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
		{
			TaskReasoningStepCount: 1,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         string(iocontracts.AnswerMembership),
			Minimum:                1, QuotaTargetCount: 1, Maximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
		{
			TaskReasoningStepCount: 1,
			QuotaDimension:         iocontracts.DimensionAnswerFormat,
			DimensionValue:         string(iocontracts.FormatBoolean),
			Minimum:                1, QuotaTargetCount: 1, Maximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
	}
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:          1,
		BalancePolicyVersion: 1,
		QuotaTargets:         targets,
		FamilyAssignment: map[string]iocontracts.FamilyAssignment{
			"fixture-family": {
				CadevolveProgramFamilyID: "fixture-family",
				Split:                    iocontracts.SplitTrain,
				TaskQuota:                1,
				TaskReasoningStepQuotas:  map[int]int{1: 1},
				QuotaTargets:             targets,
			},
		},
		ConstructionAttemptBudgets: []iocontracts.ConstructionAttemptBudget{{
			CadevolveProgramFamilyID: "fixture-family",
			TaskReasoningStepCount:   1,
			AttemptBudget:            4,
		}},
		ProgramCensus: []iocontracts.ProgramCensusEntry{{
			ProgramSHA256:       graph.programSHA256,
			GraphIdentitySHA256: graph.identity,
			Census: iocontracts.ProgramCapabilityCensus{
				TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetSolidState},
				AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerMembership},
				MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
					TargetCategory: iocontracts.TargetSolidState,
					AnswerMeaning:  iocontracts.AnswerMembership,
					MaxSteps:       1,
				}},
				StatesWithPointProbe: 0,
			},
		}},
		Subset: map[int]iocontracts.Subset{1: iocontracts.SubsetWarmup},
	}

	outcome, err := constructProgramOnGraph(program, Input{Plan: plan, ConstructionSeed: 1}, graph, plan.ProgramCensus[0].Census, 1, 0)
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	if len(outcome.definitions) != 0 {
		t.Fatalf("a membership task was accepted without a point probe")
	}
	if len(outcome.failures) != 0 {
		t.Fatalf("a probe deficit wrote %d failure rows, want none", len(outcome.failures))
	}
	if len(outcome.deficits) != 1 {
		t.Fatalf("deficits = %d, want one probe deficit", len(outcome.deficits))
	}
	deficit := outcome.deficits[0]
	if deficit.DeficitClass == nil || *deficit.DeficitClass != iocontracts.DeficitProbe {
		t.Fatalf("deficit class = %v, want probe_deficit", deficit.DeficitClass)
	}
	if deficit.RemainingCount != 1 {
		t.Fatalf("remaining count = %d, want 1", deficit.RemainingCount)
	}
}
