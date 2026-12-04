package allocate_task_quotas

import (
	"sort"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// jointStepSupport is a two-category, three-meaning full cross-product at one
// step. Every cell has the same weight, so the projection is exact.
func jointStepSupport(t *testing.T) planSupport {
	t.Helper()
	categories := []iocontracts.TargetCategory{iocontracts.TargetFace, iocontracts.TargetEdge}
	meanings := []iocontracts.AnswerMeaning{
		iocontracts.AnswerArea, iocontracts.AnswerIdentity, iocontracts.AnswerVolume,
	}
	return capBoundSupportFrom(t, map[int][]jointCell{
		3: crossCells(categories, meanings),
	}, map[int][]iocontracts.TargetCategory{3: categories},
		map[int][]iocontracts.AnswerMeaning{3: meanings},
		map[int][]iocontracts.ClueType{3: {iocontracts.ClueProperty}})
}

// capBoundSupport is the P1 shape that made the independent marginal
// allocation over-ask extent: six solid-state meanings at step 1 (extent is
// one of them and has no other cell), and eight meanings sharing steps 2-9
// under one split-wide 10% meaning cap.
func capBoundSupport(t *testing.T) planSupport {
	t.Helper()
	solid := iocontracts.TargetSolidState
	face := iocontracts.TargetFace
	edge := iocontracts.TargetEdge
	region := iocontracts.TargetRegion
	vertex := iocontracts.TargetVertex
	count := iocontracts.AnswerCount
	extent := iocontracts.AnswerExtent
	identity := iocontracts.AnswerIdentity
	membership := iocontracts.AnswerMembership
	position := iocontracts.AnswerPosition
	volume := iocontracts.AnswerVolume
	angle := iocontracts.AnswerAngle
	area := iocontracts.AnswerArea
	length := iocontracts.AnswerLength
	rank := iocontracts.AnswerRank
	distance := iocontracts.AnswerDistance

	cells := map[int][]jointCell{
		1: {
			{solid, count}, {solid, extent}, {solid, identity},
			{solid, membership}, {solid, position}, {solid, volume},
			{face, identity}, {edge, identity}, {region, identity}, {vertex, identity},
		},
	}
	categories := map[int][]iocontracts.TargetCategory{
		1: {solid, face, edge, region, vertex},
	}
	meanings := map[int][]iocontracts.AnswerMeaning{
		1: {count, extent, identity, membership, position, volume},
	}
	feature := iocontracts.TargetFeature
	for step := 2; step <= 9; step++ {
		stepCategories := []iocontracts.TargetCategory{face, edge, region, vertex}
		stepMeanings := []iocontracts.AnswerMeaning{
			angle, area, count, identity, length, position, rank, volume,
		}
		if step <= 3 {
			stepCategories = []iocontracts.TargetCategory{face, edge, feature, region, vertex}
		}
		if step >= 8 {
			stepCategories = []iocontracts.TargetCategory{face, edge, region}
			stepMeanings = []iocontracts.AnswerMeaning{
				angle, area, count, distance, identity, length, position, rank, volume,
			}
		}
		cells[step] = crossCells(stepCategories, stepMeanings)
		categories[step] = stepCategories
		meanings[step] = stepMeanings
	}
	clueTypes := map[int][]iocontracts.ClueType{}
	for step := 1; step <= 9; step++ {
		clueTypes[step] = []iocontracts.ClueType{
			iocontracts.ClueProperty, iocontracts.ClueRelation, iocontracts.ClueAggregation,
		}
	}
	return capBoundSupportFrom(t, cells, categories, meanings, clueTypes)
}

func capBoundSupportFrom(
	t *testing.T,
	cells map[int][]jointCell,
	categories map[int][]iocontracts.TargetCategory,
	meanings map[int][]iocontracts.AnswerMeaning,
	clueTypes map[int][]iocontracts.ClueType,
) planSupport {
	t.Helper()
	support := planSupport{
		steps:                []int{},
		categoriesByStep:     categories,
		meaningsByStep:       meanings,
		formatsByStep:        map[int][]iocontracts.AnswerFormat{},
		clueTypesByStep:      clueTypes,
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
		jointByStep:          cells,
	}
	for step := range cells {
		support.steps = append(support.steps, step)
	}
	sort.Ints(support.steps)
	for step, stepMeanings := range meanings {
		formats := []iocontracts.AnswerFormat{}
		for _, meaning := range stepMeanings {
			format, ok := nativeAnswerFormat(meaning)
			if ok && !containsValue(formats, format) {
				formats = append(formats, format)
			}
		}
		support.formatsByStep[step] = formats
	}
	return support
}

func crossCells(categories []iocontracts.TargetCategory, meanings []iocontracts.AnswerMeaning) []jointCell {
	cells := []jointCell{}
	for _, category := range categories {
		for _, meaning := range meanings {
			cells = append(cells, jointCell{category: category, meaning: meaning})
		}
	}
	return cells
}

func stepRows(
	t *testing.T,
	allocation planAllocation,
	split iocontracts.Split,
	step int,
	dimension iocontracts.QuotaDimension,
) map[string]iocontracts.QuotaTarget {
	t.Helper()
	rows := map[string]iocontracts.QuotaTarget{}
	for _, target := range allocation.targets {
		if target.Split != split || target.TaskReasoningStepCount != step || target.QuotaDimension != dimension {
			continue
		}
		rows[target.DimensionValue] = target
	}
	return rows
}

func sumTargets(rows map[string]iocontracts.QuotaTarget) int {
	total := 0
	for _, row := range rows {
		total += row.ReleaseTargetCount
	}
	return total
}

// Test03aJointAllocationProjectsTheCells pins the allocation rule: every cell
// takes its coverage task, the remainder is weight-based, and the category and
// meaning rows are the cell sums.
func Test03aJointAllocationProjectsTheCells(t *testing.T) {
	support := jointStepSupport(t)
	allocation := allocateQuotaTargets(
		testBalancePolicy(500),
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 6}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 12}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	categories := stepRows(t, allocation, iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory)
	meanings := stepRows(t, allocation, iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning)
	formats := stepRows(t, allocation, iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerFormat)
	if sumTargets(categories) != 6 {
		t.Fatalf("category rows sum to %d, want 6", sumTargets(categories))
	}
	if sumTargets(meanings) != 6 {
		t.Fatalf("meaning rows sum to %d, want 6", sumTargets(meanings))
	}
	for value, row := range categories {
		if row.ReleaseTargetCount != 3 {
			t.Fatalf("category %s got %d, want 3", value, row.ReleaseTargetCount)
		}
	}
	for value, row := range meanings {
		if row.ReleaseTargetCount != 2 {
			t.Fatalf("meaning %s got %d, want 2", value, row.ReleaseTargetCount)
		}
	}
	if formats[string(iocontracts.FormatNumber)].ReleaseTargetCount != 4 {
		t.Fatalf("number format got %d, want area+volume = 4", formats[string(iocontracts.FormatNumber)].ReleaseTargetCount)
	}
	if formats[string(iocontracts.FormatMultipleChoice)].ReleaseTargetCount != 2 {
		t.Fatalf("multiple_choice format got %d, want identity = 2", formats[string(iocontracts.FormatMultipleChoice)].ReleaseTargetCount)
	}
}

// Test03aExtentCannotExceedItsSolidStateCell is the regression for the
// 2026-12-03 dev sample: the independent meaning allocation asked for six
// extent tasks at step 1 train while the solid-state category had four slots.
// The cell projection can never ask a meaning for more tasks than the cells
// that host it.
func Test03aExtentCannotExceedItsSolidStateCell(t *testing.T) {
	support := capBoundSupport(t)
	releaseSteps := map[int]int{1: 17, 2: 35, 3: 70, 4: 53, 5: 35, 6: 35, 7: 35, 8: 35, 9: 35}
	candidateSteps := map[int]int{}
	for step, count := range releaseSteps {
		candidateSteps[step] = count * 2
	}
	allocation := allocateQuotaTargets(
		testBalancePolicy(500),
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: releaseSteps},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: candidateSteps},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	categories := stepRows(t, allocation, iocontracts.SplitTrain, 1, iocontracts.DimensionTargetCategory)
	meanings := stepRows(t, allocation, iocontracts.SplitTrain, 1, iocontracts.DimensionAnswerMeaning)
	if sumTargets(categories) != 17 || sumTargets(meanings) != 17 {
		t.Fatalf("step rows sum to %d/%d, want 17", sumTargets(categories), sumTargets(meanings))
	}
	solid := categories[string(iocontracts.TargetSolidState)].ReleaseTargetCount
	extent := meanings[string(iocontracts.AnswerExtent)].ReleaseTargetCount
	if extent > solid {
		t.Fatalf("extent target %d exceeds its solid_state cell %d", extent, solid)
	}
	if extent == 0 {
		found := false
		for _, detail := range allocation.details {
			if detail.detail == iocontracts.DetailCoverageInfeasible &&
				detail.quotaTarget.QuotaDimension == iocontracts.DimensionAnswerMeaning &&
				detail.quotaTarget.DimensionValue == string(iocontracts.AnswerExtent) {
				found = true
			}
		}
		if !found {
			t.Fatalf("extent got no task and no coverage_infeasible detail")
		}
	}
	for _, step := range support.steps {
		stepCategories := stepRows(t, allocation, iocontracts.SplitTrain, step, iocontracts.DimensionTargetCategory)
		stepMeanings := stepRows(t, allocation, iocontracts.SplitTrain, step, iocontracts.DimensionAnswerMeaning)
		if sumTargets(stepCategories) != releaseSteps[step] || sumTargets(stepMeanings) != releaseSteps[step] {
			t.Fatalf("step %d rows sum to %d/%d, want %d",
				step, sumTargets(stepCategories), sumTargets(stepMeanings), releaseSteps[step])
		}
	}
}

// Test03aJointAllocationKeepsTheStepTotalWhenTheQuotaIsSmallerThanTheCells
// pins the coverage rule: when the Task reasoning step quota cannot cover every cell, the largest
// weight cells take the units and the uncovered rows record coverage_infeasible.
func Test03aJointAllocationKeepsTheStepTotalWhenTheQuotaIsSmallerThanTheCells(t *testing.T) {
	support := jointStepSupport(t)
	allocation := allocateQuotaTargets(
		testBalancePolicy(500),
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 4}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 8}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	categories := stepRows(t, allocation, iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory)
	meanings := stepRows(t, allocation, iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning)
	if sumTargets(categories) != 4 || sumTargets(meanings) != 4 {
		t.Fatalf("category/meaning rows sum to %d/%d, want 4", sumTargets(categories), sumTargets(meanings))
	}
	found := false
	for _, detail := range allocation.details {
		if detail.detail == iocontracts.DetailCoverageInfeasible {
			found = true
		}
	}
	if !found {
		t.Fatalf("a quota below the cell count recorded no coverage_infeasible: %+v", allocation.details)
	}
}

// Test03aCandidateLevelProjectsFromItsOwnCells pins that the candidate counts
// come from the candidate Task reasoning step quota, not from doubling the
// release counts.
func Test03aCandidateLevelProjectsFromItsOwnCells(t *testing.T) {
	support := jointStepSupport(t)
	allocation := allocateQuotaTargets(
		testBalancePolicy(500),
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 6}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 13}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	meanings := stepRows(t, allocation, iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerMeaning)
	candidate := 0
	for _, row := range meanings {
		candidate += row.CandidateTargetCount
	}
	if candidate != 13 {
		t.Fatalf("candidate meaning rows sum to %d, want 13", candidate)
	}
}

// Test03aCategoryQuotaBelowCategoryCountKeepsTheStepTotal pins that a step
// quota smaller than the category set drops a category to zero instead of
// letting the coverage floor write more tasks than the step holds.
func Test03aCategoryQuotaBelowCategoryCountKeepsTheStepTotal(t *testing.T) {
	categories := []iocontracts.TargetCategory{iocontracts.TargetFace, iocontracts.TargetEdge}
	meanings := []iocontracts.AnswerMeaning{iocontracts.AnswerArea}
	support := capBoundSupportFrom(t, map[int][]jointCell{
		3: crossCells(categories, meanings),
	}, map[int][]iocontracts.TargetCategory{3: categories},
		map[int][]iocontracts.AnswerMeaning{3: meanings},
		map[int][]iocontracts.ClueType{3: {iocontracts.ClueProperty}})
	allocation := allocateQuotaTargets(
		testBalancePolicy(500),
		support,
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 1}},
		map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {3: 2}},
		map[iocontracts.Split]int{iocontracts.SplitTrain: 350},
		7,
		2,
	)
	rows := stepRows(t, allocation, iocontracts.SplitTrain, 3, iocontracts.DimensionTargetCategory)
	if sumTargets(rows) != 1 {
		t.Fatalf("category rows sum to %d, want the step quota 1", sumTargets(rows))
	}
	zeroes := 0
	for _, row := range rows {
		if row.ReleaseTargetCount == 0 {
			zeroes++
		}
	}
	if zeroes != 1 {
		t.Fatalf("%d categories got zero, want 1", zeroes)
	}
	found := false
	for _, detail := range allocation.details {
		if detail.detail == iocontracts.DetailCoverageInfeasible {
			found = true
		}
	}
	if !found {
		t.Fatalf("a quota below the category count recorded no coverage_infeasible")
	}
}
