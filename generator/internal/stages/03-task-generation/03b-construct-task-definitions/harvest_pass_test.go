package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Test03bHarvestAtPassLevel pins the pass-level harvest: a four-step request
// whose branches first cover at three and two steps emits those shorter tasks,
// leaves the four-step target as a deficit, and fills only the rows at the
// harvest's own step count.
func Test03bHarvestAtPassLevel(t *testing.T) {
	faces := []syntheticFace{}
	for index := 0; index < 8; index++ {
		faces = append(faces, syntheticFace{area: float64(10 + index*10), faceSurfaceKind: iocontracts.FaceSurfacePlane})
	}
	graph, _ := syntheticGraph(t, faces)
	program := ProgramGraph{ProgramID: graph.programID, ProgramSHA256: graph.programSHA256, CadevolveProgramFamilyID: "f", Split: iocontracts.SplitTrain}
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:          1,
		BalancePolicyVersion: 1,
		Subset:               map[int]iocontracts.Subset{2: iocontracts.SubsetMain, 3: iocontracts.SubsetMain, 4: iocontracts.SubsetMain},
	}
	for _, step := range []int{2, 3, 4} {
		for _, dimension := range []struct {
			dimension iocontracts.QuotaDimension
			value     string
		}{
			{iocontracts.DimensionTargetCategory, string(iocontracts.TargetFace)},
			{iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerArea)},
			{iocontracts.DimensionAnswerFormat, string(iocontracts.FormatNumber)},
		} {
			plan.QuotaTargets = append(plan.QuotaTargets, iocontracts.QuotaTarget{
				Split:                  iocontracts.SplitTrain,
				TaskReasoningStepCount: step,
				QuotaDimension:         dimension.dimension,
				DimensionValue:         dimension.value,
				CandidateTargetCount:   10,
			})
		}
	}
	request := constructionRequest{
		programSHA256: program.ProgramSHA256, family: program.CadevolveProgramFamilyID, split: program.Split,
		category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea, format: iocontracts.FormatNumber,
		steps: 4, quota: 1, attemptBudget: 100, searchBudget: 100000,
		harvestSteps: map[int]int{2: 1, 3: 1}, harvestCap: 10,
	}
	outcome, err := constructProgramOnGraph(program, Input{
		Plan:             plan,
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 100},
		Limits:           testConstructionLimits,
	}, graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	steps := map[int]int{}
	for _, definition := range outcome.definitions {
		steps[definition.TaskReasoningStepCount]++
	}
	if steps[2] != 1 || steps[3] != 1 || steps[4] != 0 {
		t.Fatalf("harvest steps = %v, want one each at 2 and 3 and none at 4", steps)
	}
	if len(outcome.stops) != 1 || outcome.stops[0].detail != iocontracts.DetailNoCover || outcome.stops[0].remaining != 1 {
		t.Fatalf("stops = %+v, want one no_cover for the four-step target", outcome.stops)
	}

	ledger := iocontracts.TargetLedger{}
	for _, target := range plan.QuotaTargets {
		ledger.Rows = append(ledger.Rows, iocontracts.TargetRow{
			PipelineStage:  iocontracts.Stem03aAllocateTaskQuotas,
			QuotaTarget:    iocontracts.QuotaTargetRef{Split: target.Split, TaskReasoningStepCount: target.TaskReasoningStepCount, QuotaDimension: target.QuotaDimension, DimensionValue: target.DimensionValue},
			RemainingCount: target.CandidateTargetCount,
		})
	}
	applyAcceptedDefinitions(&ledger, plan, outcome.definitions)
	for _, row := range ledger.Rows {
		if row.QuotaTarget.QuotaDimension != iocontracts.DimensionTargetCategory || row.QuotaTarget.DimensionValue != string(iocontracts.TargetFace) {
			continue
		}
		want := 1
		if row.QuotaTarget.TaskReasoningStepCount == 4 {
			want = 0
		}
		if row.AcceptedCount != want {
			t.Fatalf("step-%d face accepted = %d, want %d", row.QuotaTarget.TaskReasoningStepCount, row.AcceptedCount, want)
		}
	}
}

// Test03bHarvestCapacityAcrossRequests pins the per-program harvest counter: two
// requests whose harvest maps each allow a task still accept only the program's
// remaining capacity in total.
func Test03bHarvestCapacityAcrossRequests(t *testing.T) {
	faces := []syntheticFace{}
	for index := 0; index < 8; index++ {
		faces = append(faces, syntheticFace{area: float64(10 + index*10), faceSurfaceKind: iocontracts.FaceSurfacePlane})
	}
	graph, _ := syntheticGraph(t, faces)
	program := ProgramGraph{ProgramID: graph.programID, ProgramSHA256: graph.programSHA256, CadevolveProgramFamilyID: "f", Split: iocontracts.SplitTrain}
	request := func(steps int) constructionRequest {
		return constructionRequest{
			programSHA256: program.ProgramSHA256, family: program.CadevolveProgramFamilyID, split: program.Split,
			category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea, format: iocontracts.FormatNumber,
			steps: steps, quota: 1, attemptBudget: 100, searchBudget: 100000,
			harvestSteps: map[int]int{2: 1, 3: 1, 4: 1}, harvestCap: 1,
		}
	}
	outcome, err := constructProgramOnGraph(program, Input{
		Plan:             iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1, Subset: map[int]iocontracts.Subset{2: iocontracts.SubsetMain, 3: iocontracts.SubsetMain, 4: iocontracts.SubsetMain, 5: iocontracts.SubsetMain}},
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 100},
		Limits:           testConstructionLimits,
	}, graph, []constructionRequest{request(4), request(5)})
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	harvests := 0
	for _, definition := range outcome.definitions {
		if definition.TaskReasoningStepCount < 4 {
			harvests++
		}
	}
	if harvests > 1 {
		t.Fatalf("accepted %d harvests, want the program cap 1", harvests)
	}
}
