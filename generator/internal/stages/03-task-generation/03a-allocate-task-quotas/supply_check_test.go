package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03aQuotaTargetInfeasible pins the per-row task-count supply check. Two
// programs with three face candidates and a cap of 10 give a step-3 face supply
// of 6: a target of 8 is infeasible and capped at 6, a target of 5 passes, and
// a clue-type row with the same count is an occurrence target and is not
// checked. A multiple-choice target is unassigned when every category has fewer
// than five candidates.
func Test03aQuotaTargetInfeasible(t *testing.T) {
	programs := []ProgramGraph{
		{ProgramSHA256: "program-a", CadevolveProgramFamilyID: "family-a"},
		{ProgramSHA256: "program-b", CadevolveProgramFamilyID: "family-b"},
	}
	entries := map[string]iocontracts.ProgramCensusEntry{}
	for _, program := range programs {
		entries[program.ProgramSHA256] = iocontracts.ProgramCensusEntry{
			ProgramSHA256: program.ProgramSHA256,
			Census: iocontracts.ProgramCapabilityCensus{
				TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetFace},
				AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerArea},
				MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{
					{TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerArea, MaxSteps: 3},
				},
				EntityCounts: map[iocontracts.TargetCategory]int{iocontracts.TargetFace: 3},
			},
		}
	}
	assignment := map[string]iocontracts.Split{
		"family-a": iocontracts.SplitTrain,
		"family-b": iocontracts.SplitTrain,
	}
	faceRef := quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, string(iocontracts.TargetFace))

	targets := []iocontracts.QuotaTarget{
		{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 3,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         string(iocontracts.TargetFace),
			CandidateTargetCount:   8,
		},
		{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 3,
			QuotaDimension:         iocontracts.DimensionClueType,
			DimensionValue:         string(iocontracts.ClueProperty),
			CandidateTargetCount:   8,
		},
	}
	details, remaining := supplyCheck(PlanVersion, targets, programs, assignment, entries, 10, nil, nil)
	if len(details) != 1 || details[0].detail != iocontracts.DetailQuotaTargetInfeasible {
		t.Fatalf("details = %+v, want one quota_target_infeasible", details)
	}
	if remaining[faceRef] != 6 {
		t.Fatalf("face remaining = %d, want the supply 6", remaining[faceRef])
	}
	clueRef := quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionClueType, string(iocontracts.ClueProperty))
	if _, checked := remaining[clueRef]; checked {
		t.Fatalf("clue-type row was checked by the task-count supply formula")
	}

	targets[0].CandidateTargetCount = 5
	details, remaining = supplyCheck(PlanVersion, targets, programs, assignment, entries, 10, nil, nil)
	if len(details) != 0 || remaining[faceRef] != 5 {
		t.Fatalf("feasible row details = %+v remaining = %d, want none/5", details, remaining[faceRef])
	}

	// An answer-format row is the meaning's native format (TG-35), so the
	// supply check does not turn it into a second demand: the candidate counts
	// the meanings already bound it.
	choice := targets[:1]
	choice[0].QuotaDimension = iocontracts.DimensionAnswerFormat
	choice[0].DimensionValue = string(iocontracts.FormatMultipleChoice)
	choice[0].CandidateTargetCount = 1
	details, remaining = supplyCheck(PlanVersion, choice, programs, assignment, entries, 10, nil, nil)
	choiceRef := quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerFormat, string(iocontracts.FormatMultipleChoice))
	if len(details) != 0 {
		t.Fatalf("a derived format row was supply-checked: %+v", details)
	}
	if _, checked := remaining[choiceRef]; checked {
		t.Fatalf("a derived format row got a supply remaining count")
	}
}

// Test03aSupplyCheckBoundsARevision pins the revision side: the accepted count
// in the cell lowers the new demand, and the accepted count per program lowers
// the remaining capacity.
func Test03aSupplyCheckBoundsARevision(t *testing.T) {
	programs := []ProgramGraph{
		{ProgramSHA256: "program-a", CadevolveProgramFamilyID: "family-a"},
		{ProgramSHA256: "program-b", CadevolveProgramFamilyID: "family-b"},
	}
	entries := map[string]iocontracts.ProgramCensusEntry{}
	for _, program := range programs {
		entries[program.ProgramSHA256] = iocontracts.ProgramCensusEntry{
			ProgramSHA256: program.ProgramSHA256,
			Census: iocontracts.ProgramCapabilityCensus{
				TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetFace},
				AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerArea},
				MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{
					{TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerArea, MaxSteps: 3},
				},
				EntityCounts: map[iocontracts.TargetCategory]int{iocontracts.TargetFace: 3},
			},
		}
	}
	assignment := map[string]iocontracts.Split{
		"family-a": iocontracts.SplitTrain,
		"family-b": iocontracts.SplitTrain,
	}
	faceRef := quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory, string(iocontracts.TargetFace))
	target := iocontracts.QuotaTarget{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 3,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(iocontracts.TargetFace),
		CandidateTargetCount:   8,
	}
	acceptedInCell := map[iocontracts.QuotaTargetRef]int{faceRef: 4}
	details, remaining := supplyCheck(PlanVersion+1, []iocontracts.QuotaTarget{target}, programs, assignment, entries, 10, nil, acceptedInCell)
	if len(details) != 0 || remaining[faceRef] != 4 {
		t.Fatalf("revision details = %+v remaining = %d, want none/4", details, remaining[faceRef])
	}

	acceptedByProgram := map[string]int{"program-a": 10}
	details, remaining = supplyCheck(PlanVersion+1, []iocontracts.QuotaTarget{target}, programs, assignment, entries, 10, acceptedByProgram, nil)
	if len(details) != 1 || details[0].detail != iocontracts.DetailQuotaTargetInfeasible {
		t.Fatalf("revision details = %+v, want one quota_target_infeasible", details)
	}
	if remaining[faceRef] != 3 {
		t.Fatalf("revision remaining = %d, want the one program's supply 3", remaining[faceRef])
	}
}
