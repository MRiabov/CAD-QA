package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03aFormatIsDerivedFromMeaning pins TG-35: an answer format has one
// native meaning, so its target is the meaning count and cannot be allocated
// independently.
func Test03aFormatIsDerivedFromMeaning(t *testing.T) {
	support := planSupport{
		steps:                []int{3},
		categoriesByStep:     map[int][]iocontracts.TargetCategory{3: {iocontracts.TargetFace}},
		meaningsByStep:       map[int][]iocontracts.AnswerMeaning{3: {iocontracts.AnswerArea, iocontracts.AnswerIdentity}},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{3: {iocontracts.FormatNumber, iocontracts.FormatMultipleChoice}},
		clueTypesByStep:      map[int][]iocontracts.ClueType{3: {iocontracts.ClueProperty}},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
	}
	allocation := allocateQuotaTargets(
		testBalancePolicy(500),
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 100}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 200}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	counts := map[iocontracts.QuotaTargetRef]int{}
	for _, target := range allocation.targets {
		if target.Split != iocontracts.SplitTrain || target.TaskReasoningStepCount != 3 {
			continue
		}
		counts[quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue)] = target.ReleaseTargetCount
	}
	area := counts[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerArea))]
	identity := counts[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerIdentity))]
	number := counts[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerFormat, string(iocontracts.FormatNumber))]
	choice := counts[quotaRef(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerFormat, string(iocontracts.FormatMultipleChoice))]
	if number != area {
		t.Fatalf("number = %d, want the area count %d", number, area)
	}
	if choice != identity {
		t.Fatalf("multiple_choice = %d, want the identity count %d", choice, identity)
	}
	if number+choice != 100 {
		t.Fatalf("format rows sum to %d, want the step quota 100", number+choice)
	}
	for _, target := range allocation.targets {
		if target.QuotaDimension == iocontracts.DimensionAnswerFormat && target.Minimum != 0 {
			t.Fatalf("derived format row %s has minimum %d, want 0", target.DimensionValue, target.Minimum)
		}
	}
}
