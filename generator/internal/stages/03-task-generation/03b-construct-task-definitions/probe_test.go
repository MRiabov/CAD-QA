package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Test03bBoundedProbeCandidates pins the probe scheduling rule: a demand step
// above the measured maximum asks for one probe at measured_max + 1, a proven
// none blocks it, and the ledger's program_probes bounds the steps at
// fill.exploration_budget.
func Test03bBoundedProbeCandidates(t *testing.T) {
	program := ProgramGraph{
		ProgramSHA256:            "program-a",
		CadevolveProgramFamilyID: "family-a",
		Split:                    iocontracts.SplitTrain,
	}
	census := iocontracts.ProgramCapabilityCensus{
		TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetFace},
		AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerArea},
		MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{
			{TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerArea, MaxSteps: 7},
		},
	}
	key := fillCellKey{split: iocontracts.SplitTrain, step: 7, category: iocontracts.TargetFace}
	measuredKey := capabilityProfileKeyOf("program-a", "graph-a", iocontracts.TargetFace, iocontracts.AnswerArea)
	newScheduler := func(status iocontracts.ProbeStatus, probes int) *fillScheduler {
		return &fillScheduler{
			plan: iocontracts.TaskQuotaPlan{
				ProgramCensus: []iocontracts.ProgramCensusEntry{{
					ProgramSHA256:       "program-a",
					GraphIdentitySHA256: "graph-a",
				}},
				QuotaTargets: []iocontracts.QuotaTarget{{
					Split:                  iocontracts.SplitTrain,
					TaskReasoningStepCount: 7,
					QuotaDimension:         iocontracts.DimensionAnswerMeaning,
					DimensionValue:         string(iocontracts.AnswerArea),
					CandidateTargetCount:   3,
				}},
			},
			ledger: &iocontracts.TargetLedger{ProgramProbes: map[string]int{"program-a": probes}},
			profiles: map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile{
				measuredKey: {MeasuredMaxTaskReasoningStepCount: 5, ProbeStatus: status},
			},
			fill:    shared.FillBalancePolicy{ExplorationBudget: 1},
			maxStep: 10,
		}
	}

	candidates := newScheduler(iocontracts.ProbeNotRun, 0).probeCandidates(program, census, key)
	if len(candidates) != 1 || !candidates[0].probe || candidates[0].probeStep != 6 {
		t.Fatalf("probe candidates = %+v, want one probe at step 6", candidates)
	}
	if candidates := newScheduler(iocontracts.ProbeNotRun, 1).probeCandidates(program, census, key); len(candidates) != 0 {
		t.Fatalf("budget-spent probe candidates = %+v, want none", candidates)
	}
	if candidates := newScheduler(iocontracts.ProbeNone, 0).probeCandidates(program, census, key); len(candidates) != 0 {
		t.Fatalf("proven-none probe candidates = %+v, want none", candidates)
	}
}

// Test03bBoundedProbeWritesNoDefinition pins the probe pass: one attempt, no
// definition, and a probe status on the measured cell.
func Test03bBoundedProbeWritesNoDefinition(t *testing.T) {
	program, graph := budgetTestProgram(t)
	request := constructionRequest{
		programSHA256: program.ProgramSHA256,
		family:        program.CadevolveProgramFamilyID,
		split:         program.Split,
		category:      iocontracts.TargetFace,
		meaning:       iocontracts.AnswerArea,
		format:        iocontracts.FormatNumber,
		steps:         2,
		quota:         0,
		attemptBudget: 1,
		searchBudget:  2000,
		probe:         true,
	}
	outcome, err := constructProgramOnGraph(program, Input{
		Plan:             budgetTestPlan(),
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 10},
		Limits:           testConstructionLimits,
	}, graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("probe pass: %v", err)
	}
	if len(outcome.definitions) != 0 {
		t.Fatalf("probe wrote %d definitions, want none", len(outcome.definitions))
	}
	if outcome.attempts != 1 {
		t.Fatalf("probe attempts = %d, want 1", outcome.attempts)
	}
	counter := outcome.counts[capabilityCell{category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea}]
	if counter == nil || counter.probeStatus == iocontracts.ProbeNotRun || counter.probeStatus == "" {
		t.Fatalf("probe status = %+v, want a measured or none result", counter)
	}
}
