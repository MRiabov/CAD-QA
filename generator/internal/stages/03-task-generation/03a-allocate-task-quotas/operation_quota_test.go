package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// operationTestSupport has one admitted cell with two operations. A second cell
// carries a third operation but no program in the split, so it must not create
// a target.
func operationTestSupport() planSupport {
	faceArea := jointCell{category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea}
	edgeLength := jointCell{category: iocontracts.TargetEdge, meaning: iocontracts.AnswerLength}
	return planSupport{
		steps:                []int{3},
		categoriesByStep:     map[int][]iocontracts.TargetCategory{3: {iocontracts.TargetFace, iocontracts.TargetEdge}},
		meaningsByStep:       map[int][]iocontracts.AnswerMeaning{3: {iocontracts.AnswerArea, iocontracts.AnswerLength}},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{3: {iocontracts.FormatNumber}},
		clueTypesByStep:      map[int][]iocontracts.ClueType{3: {iocontracts.ClueProperty}},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
		jointByStep: map[int][]jointCell{
			3: {faceArea, edgeLength},
		},
		operationsByCell: map[int]map[jointCell][]iocontracts.ClueOperation{
			3: {
				faceArea:   {iocontracts.OperationCentroid, iocontracts.OperationArea},
				edgeLength: {iocontracts.OperationLength},
			},
		},
		operationsByStep: map[int][]iocontracts.ClueOperation{
			3: {iocontracts.OperationCentroid, iocontracts.OperationArea, iocontracts.OperationLength},
		},
		censusBySplit: map[iocontracts.Split][]iocontracts.ProgramCapabilityCensus{
			iocontracts.SplitTrain: {{
				MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
					TargetCategory: iocontracts.TargetFace,
					AnswerMeaning:  iocontracts.AnswerArea,
					MaxSteps:       3,
				}},
			}},
		},
	}
}

// Test03aOperationTargetsFollowTheWeights pins the operation quota row: the
// operation volume is step-1 per task, the weights normalize over the supported
// operations, and the row carries a coverage floor.
func Test03aOperationTargetsFollowTheWeights(t *testing.T) {
	policy := testBalancePolicy(500)
	policy.Dimensions["operation"] = shared.DimensionBalancePolicy{
		Values: map[string]shared.ValueBalancePolicy{
			string(iocontracts.OperationCentroid): {Target: &shared.DimensionTarget{Share: 3}},
			string(iocontracts.OperationArea):     {Target: &shared.DimensionTarget{Share: 1}},
		},
	}
	allocation := allocateQuotaTargets(
		policy,
		operationTestSupport(),
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 60}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 120}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	targets := map[iocontracts.QuotaTargetRef]iocontracts.QuotaTarget{}
	for _, target := range allocation.targets {
		targets[quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue)] = target
	}
	centroid := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionOperation, "centroid")]
	area := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionOperation, "area")]
	if centroid.ReleaseTargetCount == 0 || area.ReleaseTargetCount == 0 {
		t.Fatalf("operation targets = centroid %d, area %d; want both", centroid.ReleaseTargetCount, area.ReleaseTargetCount)
	}
	if centroid.ReleaseTargetCount <= area.ReleaseTargetCount {
		t.Fatalf("centroid %d does not outweigh area %d at weight 3:1", centroid.ReleaseTargetCount, area.ReleaseTargetCount)
	}
	if got := centroid.ReleaseTargetCount + area.ReleaseTargetCount; got > 120 {
		t.Fatalf("operation targets sum to %d, above the 120-operation volume", got)
	}
	for _, target := range []iocontracts.QuotaTarget{centroid, area} {
		if target.Minimum < 1 {
			t.Fatalf("%s coverage floor = %d, want at least 1", target.DimensionValue, target.Minimum)
		}
		if target.ReleaseMaximum < target.ReleaseTargetCount {
			t.Fatalf("%s maximum %d is below its target %d", target.DimensionValue, target.ReleaseMaximum, target.ReleaseTargetCount)
		}
	}
	if _, ok := targets[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionOperation, "length")]; ok {
		t.Fatal("length got a target from a cell with no program in the split")
	}
}
