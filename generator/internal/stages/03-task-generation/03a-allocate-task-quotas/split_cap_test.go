package allocate_task_quotas

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// splitCapSupport is the 2026-12-01b dev sample's support projection: seven task
// reasoning steps, with the high steps narrowing to one target category, one
// answer meaning, and one answer format. It is the structure that makes the
// per-split cap bind (UF-3).
func splitCapSupport() planSupport {
	support := planSupport{
		steps:                []int{1, 2, 3, 4, 5, 6, 7},
		categoriesByStep:     map[int][]iocontracts.TargetCategory{},
		meaningsByStep:       map[int][]iocontracts.AnswerMeaning{},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{},
		clueTypesByStep:      map[int][]iocontracts.ClueType{},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
	}
	edge := iocontracts.TargetEdge
	face := iocontracts.TargetFace
	operation := iocontracts.TargetOperation
	region := iocontracts.TargetRegion
	vertex := iocontracts.TargetVertex
	solid := iocontracts.TargetSolidState
	cadQueryProfile := iocontracts.TargetCadQueryProfile
	support.categoriesByStep[1] = []iocontracts.TargetCategory{edge, face, operation, region, solid}
	support.categoriesByStep[2] = []iocontracts.TargetCategory{cadQueryProfile, edge, face, operation, region, vertex}
	support.categoriesByStep[3] = []iocontracts.TargetCategory{edge, face, operation, region, vertex}
	support.categoriesByStep[4] = []iocontracts.TargetCategory{edge, face, region, vertex}
	support.categoriesByStep[5] = []iocontracts.TargetCategory{edge, face, vertex}
	support.categoriesByStep[6] = []iocontracts.TargetCategory{edge, face}
	support.categoriesByStep[7] = []iocontracts.TargetCategory{edge}

	position := iocontracts.AnswerPosition
	identity := iocontracts.AnswerIdentity
	support.meaningsByStep[1] = []iocontracts.AnswerMeaning{
		iocontracts.AnswerCount, iocontracts.AnswerExtent, identity,
		iocontracts.AnswerMaterialChange, iocontracts.AnswerMembership, position,
		iocontracts.AnswerTopologyChange, iocontracts.AnswerVolume,
	}
	support.meaningsByStep[2] = []iocontracts.AnswerMeaning{
		iocontracts.AnswerArea, identity, iocontracts.AnswerLength,
		iocontracts.AnswerMaterialChange, position, iocontracts.AnswerTopologyChange,
		iocontracts.AnswerVolume,
	}
	support.meaningsByStep[3] = support.meaningsByStep[2]
	support.meaningsByStep[4] = []iocontracts.AnswerMeaning{
		iocontracts.AnswerArea, identity, iocontracts.AnswerLength, position,
	}
	support.meaningsByStep[5] = []iocontracts.AnswerMeaning{iocontracts.AnswerArea, iocontracts.AnswerLength, position}
	support.meaningsByStep[6] = []iocontracts.AnswerMeaning{position}
	support.meaningsByStep[7] = []iocontracts.AnswerMeaning{position}

	coordinate := iocontracts.FormatCoordinate
	number := iocontracts.FormatNumber
	support.formatsByStep[1] = []iocontracts.AnswerFormat{
		iocontracts.FormatBoolean, iocontracts.FormatBoundingBox, coordinate,
		iocontracts.FormatInteger, iocontracts.FormatMultipleChoice, number,
	}
	support.formatsByStep[2] = []iocontracts.AnswerFormat{
		coordinate, iocontracts.FormatInteger, iocontracts.FormatMultipleChoice, number,
	}
	support.formatsByStep[3] = support.formatsByStep[2]
	support.formatsByStep[4] = []iocontracts.AnswerFormat{coordinate, iocontracts.FormatMultipleChoice, number}
	support.formatsByStep[5] = []iocontracts.AnswerFormat{coordinate, number}
	support.formatsByStep[6] = []iocontracts.AnswerFormat{coordinate}
	support.formatsByStep[7] = []iocontracts.AnswerFormat{coordinate}

	support.clueTypesByStep[1] = []iocontracts.ClueType{iocontracts.ClueComparison, iocontracts.ClueProperty}
	for step := 2; step <= 6; step++ {
		support.clueTypesByStep[step] = []iocontracts.ClueType{
			iocontracts.ClueComparison, iocontracts.ClueProperty, iocontracts.ClueRelation,
		}
	}
	support.clueTypesByStep[7] = []iocontracts.ClueType{iocontracts.ClueComparison, iocontracts.ClueRelation}
	for _, step := range support.steps {
		support.reductionFormsByStep[step] = []iocontracts.ClueReductionForm{
			iocontracts.ReductionFiltered, iocontracts.ReductionSelectedInEarlierClue,
		}
	}
	return support
}

func splitCapSteps() (map[iocontracts.Split]map[int]int, map[iocontracts.Split]int) {
	train := map[int]int{1: 18, 2: 36, 3: 109, 4: 91, 5: 55, 6: 26, 7: 15}
	small := map[int]int{1: 4, 2: 8, 3: 23, 4: 20, 5: 12, 6: 5, 7: 3}
	return map[iocontracts.Split]map[int]int{
		iocontracts.SplitTrain:      train,
		iocontracts.SplitValidation: small,
		iocontracts.SplitTest:       small,
	}, map[iocontracts.Split]int{
		iocontracts.SplitTrain:      350,
		iocontracts.SplitValidation: 76,
		iocontracts.SplitTest:       76,
	}
}

func splitTotals(allocation planAllocation, split iocontracts.Split, dimension iocontracts.QuotaDimension) map[string]int {
	totals := map[string]int{}
	for _, target := range allocation.targets {
		if target.Split != split || target.QuotaDimension != dimension {
			continue
		}
		totals[target.DimensionValue] += target.ReleaseTargetCount
	}
	return totals
}

// TestSplitCapIsOneBudgetPerSplit pins UF-3: a cap that is a share of the split
// task target is one budget shared by the dimension's step rows, not a fresh
// budget per row. Target category and answer format are feasible over this
// support projection, so every value stays inside floor(0.25 * Split task target);
// the answer meaning projection cannot satisfy 10% because steps 6 and 7 take
// only position, so the conflict is recorded without dropping a step's units.
func TestSplitCapIsOneBudgetPerSplit(t *testing.T) {
	policy := testBalancePolicy(500)
	steps, splits := splitCapSteps()
	allocation := allocateQuotaTargets(policy, splitCapSupport(), steps, steps, splits, 20261128, 1)

	for _, split := range splitOrder() {
		cap := splits[split] / 4
		for value, total := range splitTotals(allocation, split, iocontracts.DimensionTargetCategory) {
			if total > cap {
				t.Fatalf("%s category %s totals %d, over the split cap %d", split, value, total, cap)
			}
		}
	}

	train := splitTotals(allocation, iocontracts.SplitTrain, iocontracts.DimensionTargetCategory)
	if train[string(iocontracts.TargetEdge)] != 87 {
		t.Fatalf("edge total = %d, want the 25%% cap 87: %v", train[string(iocontracts.TargetEdge)], train)
	}
	// Format is derived from meaning (TG-35), so its split total is the
	// meaning projection, not an independently budgeted count. A format over
	// its cap is a recorded conflict, not a moved unit.
	wantFormats := map[string]int{}
	for meaning, count := range splitTotals(allocation, iocontracts.SplitTrain, iocontracts.DimensionAnswerMeaning) {
		format, ok := nativeAnswerFormat(iocontracts.AnswerMeaning(meaning))
		if !ok {
			t.Fatalf("meaning %s has no native format", meaning)
		}
		wantFormats[string(format)] += count
	}
	trainFormats := splitTotals(allocation, iocontracts.SplitTrain, iocontracts.DimensionAnswerFormat)
	for format, want := range wantFormats {
		if trainFormats[format] != want {
			t.Fatalf("format %s = %d, want the meaning projection %d", format, trainFormats[format], want)
		}
	}
	if trainFormats[string(iocontracts.FormatNumber)] > 87 {
		found := false
		for _, detail := range allocation.details {
			if detail.detail == iocontracts.DetailCapConflict && detail.quotaTarget.DimensionValue == string(iocontracts.FormatNumber) {
				found = true
			}
		}
		if !found {
			t.Fatalf("number is over its split cap with no cap_conflict")
		}
	}

	// Every train step still fills its task quota: the cap moves units, it does
	// not drop them.
	perStep := map[int]int{}
	for _, target := range allocation.targets {
		if target.Split != iocontracts.SplitTrain || target.QuotaDimension != iocontracts.DimensionAnswerMeaning {
			continue
		}
		perStep[target.TaskReasoningStepCount] += target.ReleaseTargetCount
	}
	for step, quota := range steps[iocontracts.SplitTrain] {
		if perStep[step] != quota {
			t.Fatalf("train step %d meanings sum to %d, want the step quota %d", step, perStep[step], quota)
		}
	}

	conflicts := map[string]bool{}
	for _, detail := range allocation.details {
		if detail.detail != iocontracts.DetailCapConflict {
			continue
		}
		conflicts[detail.quotaTarget.DimensionValue] = true
	}
	if !conflicts[string(iocontracts.AnswerPosition)] {
		t.Fatal("answer meaning position is over its 10% cap but no cap_conflict was recorded")
	}
	if conflicts[string(iocontracts.TargetEdge)] {
		t.Fatal("edge is inside its 25% cap but a cap_conflict was recorded")
	}
}

// TestSplitCapReservesEarlierSoleStep pins the reserve rule: a higher step that
// has another supported value cannot spend a value's whole budget when an
// earlier step can take only that value.
func TestSplitCapReservesEarlierSoleStep(t *testing.T) {
	budget := newSplitShareBudget(
		testBalancePolicy(500), iocontracts.DimensionTargetCategory,
		[]string{"a", "b"}, []int{1, 2}, map[int]int{1: 10, 2: 10},
		map[int][]string{1: []string{"a"}, 2: []string{"a", "b"}}, 60, 1,
	)
	// cap = floor(0.25 * 60) = 15; step 1 takes all 10 of `a`, so step 2 may
	// give `a` five at most.
	counts, over := budget.apply(2, map[string]int{"a": 10, "b": 0}, map[string]int{"a": 1, "b": 1})
	if len(over) != 0 {
		t.Fatalf("step 2 recorded a conflict it can avoid: %v", over)
	}
	if counts["a"] != 5 {
		t.Fatalf("step 2 kept %d units for a, want 5 after reserving step 1", counts["a"])
	}
	if counts["b"] != 5 {
		t.Fatalf("step 2 gave b %d units, want the 5 moved off a", counts["b"])
	}
	stepOne, over := budget.apply(1, map[string]int{"a": 10}, map[string]int{"a": 1})
	if len(over) != 0 {
		t.Fatalf("step 1 is exactly at the cap but recorded a conflict: %v", over)
	}
	if stepOne["a"] != 10 {
		t.Fatalf("step 1 kept %d units for a, want its whole sole-value quota 10", stepOne["a"])
	}
}
