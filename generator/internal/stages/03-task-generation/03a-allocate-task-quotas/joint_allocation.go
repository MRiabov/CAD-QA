package allocate_task_quotas

import (
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// allocateJointStep splits each admitted category's step count over the
// meanings that category can answer, then projects the answer-meaning rows from
// the cells. The category rows are the documented category allocation; a
// meaning can only receive tasks from a category whose cell the support table
// witnesses (c-quota-allocation.md#step-allocation-over-the-cells, TG-40).
func (a *planAllocation) allocateJointStep(
	policy shared.BalancePolicy,
	split iocontracts.Split,
	step int,
	cells []jointCell,
	releaseCategoryCounts, candidateCategoryCounts map[string]int,
	releaseTotal, candidateTotal, splitReleaseTarget, clueTypeCount int,
	seed int64,
	oversampling float64,
	meaningRelease, meaningCandidate *splitShareBudget,
) (int, int, []iocontracts.QuotaTarget) {
	categories := distinctCategories(cells)
	meanings := distinctMeanings(cells)
	key := fmt.Sprintf("joint|%s|%d", split, step)

	releaseCells := map[jointCell]int{}
	candidateCells := map[jointCell]int{}
	releaseCovered := map[jointCell]bool{}
	candidateCovered := map[jointCell]bool{}
	for _, category := range categories {
		categoryMeanings := meaningsOf(cells, category)
		shares := shared.ConditionalShares(policy, string(iocontracts.DimensionAnswerMeaning), answerMeaningStrings(categoryMeanings))
		releaseCounts, releaseCategoryCovered := allocateValues(
			releaseCategoryCounts[string(category)], answerMeaningStrings(categoryMeanings), shares, seed,
			key+"|release|"+string(category),
		)
		candidateCounts, candidateCategoryCovered := allocateValues(
			candidateCategoryCounts[string(category)], answerMeaningStrings(categoryMeanings), shares, seed,
			key+"|candidate|"+string(category),
		)
		for _, meaning := range categoryMeanings {
			cell := jointCell{category: category, meaning: meaning}
			releaseCells[cell] = releaseCounts[string(meaning)]
			candidateCells[cell] = candidateCounts[string(meaning)]
			releaseCovered[cell] = releaseCategoryCovered[string(meaning)]
			candidateCovered[cell] = candidateCategoryCovered[string(meaning)]
		}
	}

	releaseIdentityFloor, releaseOccurrences, releaseDetails := a.applyIdentityFloor(
		split, step, cells, releaseCells, releaseCovered, meanings, releaseTotal, clueTypeCount,
	)
	a.details = append(a.details, releaseDetails...)
	candidateIdentityFloor, candidateOccurrences, candidateDetails := a.applyIdentityFloor(
		split, step, cells, candidateCells, candidateCovered, meanings, candidateTotal, clueTypeCount,
	)
	a.details = append(a.details, candidateDetails...)

	if capsFeasible(meaningRelease, answerMeaningStrings(meanings), splitReleaseTarget) {
		a.repairMeaningCaps(split, step, cells, releaseCells, releaseCovered, meaningRelease, meanings, releaseIdentityFloor)
	}
	if capsFeasible(meaningCandidate, answerMeaningStrings(meanings), splitReleaseTarget) {
		a.repairMeaningCaps(split, step, cells, candidateCells, candidateCovered, meaningCandidate, meanings, candidateIdentityFloor)
	}

	releaseMeaning := projectMeanings(cells, releaseCells)
	candidateMeaning := projectMeanings(cells, candidateCells)
	for _, meaning := range answerMeaningStrings(meanings) {
		meaningRelease.commit(meaning, releaseMeaning[meaning])
		meaningCandidate.commit(meaning, candidateMeaning[meaning])
	}
	for _, value := range meaningRelease.newlyOver(answerMeaningStrings(meanings)) {
		a.details = append(a.details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, value),
			detail:      iocontracts.DetailCapConflict,
		})
	}

	return releaseOccurrences, candidateOccurrences,
		a.jointRows(policy, split, step, iocontracts.DimensionAnswerMeaning,
			answerMeaningStrings(meanings), releaseMeaning, candidateMeaning,
			releaseTotal, splitReleaseTarget, oversampling)
}

// allocateValues splits one category's task count over the meanings it can
// answer: one task per meaning when the count allows it, then the remainder by
// the meanings' conditional shares. When the count is smaller than the meaning
// set, the highest-share meanings take the units and the rest record a
// coverage miss through their zero count.
func allocateValues(
	total int,
	values []string,
	shares map[string]float64,
	seed int64,
	key string,
) (map[string]int, map[string]bool) {
	counts := map[string]int{}
	covered := map[string]bool{}
	if total <= 0 || len(values) == 0 {
		return counts, covered
	}
	ordered := append([]string(nil), values...)
	sort.SliceStable(ordered, func(left, right int) bool {
		if shares[ordered[left]] != shares[ordered[right]] {
			return shares[ordered[left]] > shares[ordered[right]]
		}
		return tieBreak(seed, key+"|"+ordered[left]) < tieBreak(seed, key+"|"+ordered[right])
	})
	cover := total
	if cover > len(ordered) {
		cover = len(ordered)
	}
	for _, value := range ordered[:cover] {
		counts[value] = 1
		covered[value] = true
	}
	left := total - cover
	if left <= 0 {
		return counts, covered
	}
	remainders := largestRemainder(left, shares, seed, key)
	for _, value := range values {
		counts[value] += remainders[value]
	}
	return counts, covered
}

// applyIdentityFloor moves tasks into identity cells until the step's identity
// count reaches the clue floor. It only moves inside one category, so the
// category projection does not change. It returns the floor the later cap
// repair may not take below.
func (a *planAllocation) applyIdentityFloor(
	split iocontracts.Split,
	step int,
	cells []jointCell,
	counts map[jointCell]int,
	covered map[jointCell]bool,
	meanings []iocontracts.AnswerMeaning,
	total, clueTypeCount int,
) (int, int, []allocationDetail) {
	answerClues := step / 2
	identityClues := (step + 1) / 2
	baseline := total * answerClues
	clueFloor := maxInt(0, clueTypeCount-baseline)
	details := []allocationDetail{}
	admitted := containsMeaning(meanings, iocontracts.AnswerIdentity)
	if !admitted && clueFloor > 0 {
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, string(meanings[0])),
			detail:      iocontracts.DetailClueCoverageInfeasible,
		})
	}
	identity := projectMeanings(cells, counts)[string(iocontracts.AnswerIdentity)]
	floor := 0
	if admitted {
		floor = maxInt(1, clueFloor)
	}
	if identity < floor {
		identity += moveToIdentity(cells, counts, covered, floor-identity)
		if identity < floor {
			details = append(details, allocationDetail{
				quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerIdentity)),
				detail:      iocontracts.DetailClueCoverageInfeasible,
			})
		}
	}
	if identity > total {
		identity = total
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerIdentity)),
			detail:      iocontracts.DetailIdentityQuotaInfeasible,
		})
	}
	occurrences := baseline + identity*(identityClues-answerClues)
	return floor, occurrences, details
}

// moveToIdentity transfers units from other meanings of the same category into
// the category's identity cell. A donor cell stays at or above its one-task
// floor. It returns the number of units moved.
func moveToIdentity(cells []jointCell, counts map[jointCell]int, covered map[jointCell]bool, need int) int {
	moved := 0
	for moved < need {
		donor := -1
		for index, cell := range cells {
			if cell.meaning == iocontracts.AnswerIdentity || counts[cell] <= 1 {
				continue
			}
			if !hasCell(cells, cell.category, iocontracts.AnswerIdentity) {
				continue
			}
			if donor < 0 || counts[cell] > counts[cells[donor]] ||
				(counts[cell] == counts[cells[donor]] && cellLess(cell, cells[donor])) {
				donor = index
			}
		}
		if donor < 0 {
			break
		}
		target := jointCell{category: cells[donor].category, meaning: iocontracts.AnswerIdentity}
		counts[cells[donor]]--
		counts[target]++
		covered[target] = true
		moved++
	}
	return moved
}

// repairMeaningCaps moves tasks between meanings of one category when a
// meaning is over its split cap. Keeping the category fixed preserves the
// category projection; a move must fill a cell that is below its weight-based
// count, so the repair does not trade a cap violation for a share distortion.
func (a *planAllocation) repairMeaningCaps(
	split iocontracts.Split,
	step int,
	cells []jointCell,
	counts map[jointCell]int,
	covered map[jointCell]bool,
	meaningBudget *splitShareBudget,
	meanings []iocontracts.AnswerMeaning,
	identityFloor int,
) {
	ideal := make(map[jointCell]int, len(counts))
	for cell, count := range counts {
		ideal[cell] = count
	}
	projection := projectMeanings(cells, counts)
	blocked := map[string]bool{}
	guard := 0
	for guard <= sumCounts(counts)+len(cells)+1 {
		guard++
		value, over := firstOverMeaning(step, projection, meaningBudget, meanings, blocked)
		if !over {
			return
		}
		if !moveMeaningToSlack(cells, counts, covered, ideal, projection, value, step, meaningBudget, identityFloor) {
			blocked[value] = true
			a.details = append(a.details, allocationDetail{
				quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, value),
				detail:      iocontracts.DetailCapConflict,
			})
		}
	}
}

func firstOverMeaning(
	step int,
	projection map[string]int,
	budget *splitShareBudget,
	meanings []iocontracts.AnswerMeaning,
	blocked map[string]bool,
) (string, bool) {
	value := ""
	excess := 0
	for _, meaning := range answerMeaningStrings(meanings) {
		if blocked[meaning] {
			continue
		}
		room, ok := budget.room(step, meaning)
		if !ok || projection[meaning] <= room {
			continue
		}
		if excess == 0 || projection[meaning]-room > excess {
			value, excess = meaning, projection[meaning]-room
		}
	}
	return value, excess > 0
}

// moveMeaningToSlack finds one donor cell of an over-cap meaning and a
// recipient cell in the same category whose meaning has room and whose
// weight-based count is above its current count.
func moveMeaningToSlack(
	cells []jointCell,
	counts map[jointCell]int,
	covered map[jointCell]bool,
	ideal map[jointCell]int,
	projection map[string]int,
	value string,
	step int,
	budget *splitShareBudget,
	identityFloor int,
) bool {
	donors := make([]jointCell, 0, len(cells))
	for _, cell := range cells {
		if string(cell.meaning) != value || counts[cell] <= 1 {
			continue
		}
		if cell.meaning == iocontracts.AnswerIdentity && projection[value] <= identityFloor {
			continue
		}
		donors = append(donors, cell)
	}
	sort.SliceStable(donors, func(left, right int) bool {
		if counts[donors[left]] != counts[donors[right]] {
			return counts[donors[left]] > counts[donors[right]]
		}
		return cellLess(donors[left], donors[right])
	})
	for _, donor := range donors {
		recipient := jointCell{}
		bestDeficit := 0
		for _, cell := range cells {
			if cell.category != donor.category || cell.meaning == donor.meaning {
				continue
			}
			room, ok := budget.room(step, string(cell.meaning))
			if ok && projection[string(cell.meaning)] >= room {
				continue
			}
			deficit := ideal[cell] - counts[cell]
			if deficit <= 0 {
				continue
			}
			if deficit > bestDeficit || (deficit == bestDeficit && cellLess(cell, recipient)) {
				recipient = cell
				bestDeficit = deficit
			}
		}
		if bestDeficit == 0 {
			continue
		}
		counts[donor]--
		counts[recipient]++
		covered[recipient] = true
		projection[string(donor.meaning)]--
		projection[string(recipient.meaning)]++
		return true
	}
	return false
}

// capsFeasible reports whether the supported values' caps can cover the split
// target. A dimension with no cap on a value is always feasible.
func capsFeasible(budget *splitShareBudget, values []string, target int) bool {
	sum := 0
	for _, value := range values {
		capacity, ok := budget.capacity(value)
		if !ok {
			return true
		}
		sum += capacity
	}
	return sum >= target
}

// jointRows writes the projected answer-meaning rows. The count is already the
// sum of the cells; this function only adds the bounds, the coverage floor, and
// the conflict details.
func (a *planAllocation) jointRows(
	policy shared.BalancePolicy,
	split iocontracts.Split,
	step int,
	dimension iocontracts.QuotaDimension,
	values []string,
	releaseCounts, candidateCounts map[string]int,
	releaseTotal, splitReleaseTarget int,
	oversampling float64,
) []iocontracts.QuotaTarget {
	if len(values) == 0 {
		return nil
	}
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	minimums := map[string]int{}
	releaseMaxima := map[string]int{}
	candidateMaxima := map[string]int{}
	for _, value := range sorted {
		minimum, releaseMaximum, candidateMaximum := dimensionBounds(
			policy, dimension, value, releaseCounts[value],
			splitReleaseTarget, splitReleaseTarget, oversampling,
		)
		if releaseCounts[value] > releaseMaximum {
			a.details = append(a.details, allocationDetail{
				quotaTarget: quotaRef(split, step, dimension, value),
				detail:      iocontracts.DetailCapConflict,
			})
		}
		if releaseCounts[value] == 0 {
			a.details = append(a.details, allocationDetail{
				quotaTarget: quotaRef(split, step, dimension, value),
				detail:      iocontracts.DetailCoverageInfeasible,
			})
		}
		minimums[value] = minimum
		releaseMaxima[value] = releaseMaximum
		candidateMaxima[value] = candidateMaximum
	}
	if clampMinimums(minimums, releaseTotal) {
		a.details = append(a.details, allocationDetail{
			quotaTarget: quotaRef(split, step, dimension, sorted[0]),
			detail:      iocontracts.DetailCoverageInfeasible,
		})
	}
	targets := make([]iocontracts.QuotaTarget, 0, len(sorted))
	for _, value := range sorted {
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  split,
			TaskReasoningStepCount: step,
			QuotaDimension:         dimension,
			DimensionValue:         value,
			Minimum:                minimums[value],
			ReleaseTargetCount:     releaseCounts[value],
			ReleaseMaximum:         releaseMaxima[value],
			CandidateTargetCount:   candidateCounts[value],
			CandidateMaximum:       candidateMaxima[value],
			Priority:               priorityFor(releaseCounts[value], minimums[value], releaseMaxima[value]),
		})
	}
	return targets
}

func projectMeanings(cells []jointCell, counts map[jointCell]int) map[string]int {
	projection := map[string]int{}
	for _, cell := range cells {
		projection[string(cell.meaning)] += counts[cell]
	}
	return projection
}

func distinctCategories(cells []jointCell) []iocontracts.TargetCategory {
	values := []iocontracts.TargetCategory{}
	for _, cell := range cells {
		if !containsValue(values, cell.category) {
			values = append(values, cell.category)
		}
	}
	sort.Slice(values, func(left, right int) bool { return values[left] < values[right] })
	return values
}

func distinctMeanings(cells []jointCell) []iocontracts.AnswerMeaning {
	values := []iocontracts.AnswerMeaning{}
	for _, cell := range cells {
		if !containsValue(values, cell.meaning) {
			values = append(values, cell.meaning)
		}
	}
	sort.Slice(values, func(left, right int) bool { return values[left] < values[right] })
	return values
}

func meaningsOf(cells []jointCell, category iocontracts.TargetCategory) []iocontracts.AnswerMeaning {
	values := []iocontracts.AnswerMeaning{}
	for _, cell := range cells {
		if cell.category == category && !containsValue(values, cell.meaning) {
			values = append(values, cell.meaning)
		}
	}
	sort.Slice(values, func(left, right int) bool { return values[left] < values[right] })
	return values
}

func containsMeaning(values []iocontracts.AnswerMeaning, want iocontracts.AnswerMeaning) bool {
	return containsValue(values, want)
}

func hasCell(cells []jointCell, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) bool {
	for _, cell := range cells {
		if cell.category == category && cell.meaning == meaning {
			return true
		}
	}
	return false
}

func cellLess(left, right jointCell) bool {
	if left.category != right.category {
		return left.category < right.category
	}
	return left.meaning < right.meaning
}

func sumCounts(counts map[jointCell]int) int {
	total := 0
	for _, count := range counts {
		total += count
	}
	return total
}

func targetCounts(targets []iocontracts.QuotaTarget) (map[string]int, map[string]int) {
	release := map[string]int{}
	candidate := map[string]int{}
	for _, target := range targets {
		release[target.DimensionValue] = target.ReleaseTargetCount
		candidate[target.DimensionValue] = target.CandidateTargetCount
	}
	return release, candidate
}
