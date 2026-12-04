package allocate_task_quotas

import (
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// allocationDetail is one plan-level obstacle recorded on the live target
// ledger row. The plan stores immutable targets; the detail tells 03c which
// class the underfilled row belongs to.
type allocationDetail struct {
	quotaTarget iocontracts.QuotaTargetRef
	detail      iocontracts.AllocationDetail
}

// planAllocation is the allocator's output before the plan and the ledger are
// written.
type planAllocation struct {
	targets              []iocontracts.QuotaTarget
	clueQuotas           []iocontracts.ClueQuota
	releaseOccurrences   map[iocontracts.Split]map[int]int
	candidateOccurrences map[iocontracts.Split]map[int]int
	details              []allocationDetail
}

// allocateQuotaTargets plans the independent quota dimensions at the release
// and candidate levels (c-quota-allocation.md). A task contributes to one value
// in each dimension; there is no full cross-product.
func allocateQuotaTargets(
	policy shared.BalancePolicy,
	support planSupport,
	releaseSteps map[iocontracts.Split]map[int]int,
	candidateSteps map[iocontracts.Split]map[int]int,
	splitRelease map[iocontracts.Split]int,
	seed int64,
	oversampling float64,
) planAllocation {
	allocation := planAllocation{
		releaseOccurrences:   map[iocontracts.Split]map[int]int{},
		candidateOccurrences: map[iocontracts.Split]map[int]int{},
	}
	for _, split := range splitOrder() {
		allocation.releaseOccurrences[split] = map[int]int{}
		allocation.candidateOccurrences[split] = map[int]int{}
	}
	for _, split := range splitOrder() {
		releaseTarget := splitRelease[split]
		categorySupport, categoryValues := supportedByStep(support.steps, support.categoriesByStep)
		meaningSupport, meaningValues := supportedByStep(support.steps, support.meaningsByStep)
		categoryRelease := newSplitShareBudget(policy, iocontracts.DimensionTargetCategory,
			categoryValues, support.steps, releaseSteps[split], categorySupport, releaseTarget, 1)
		categoryCandidate := newSplitShareBudget(policy, iocontracts.DimensionTargetCategory,
			categoryValues, support.steps, candidateSteps[split], categorySupport, releaseTarget, oversampling)
		meaningRelease := newSplitShareBudget(policy, iocontracts.DimensionAnswerMeaning,
			meaningValues, support.steps, releaseSteps[split], meaningSupport, releaseTarget, 1)
		meaningCandidate := newSplitShareBudget(policy, iocontracts.DimensionAnswerMeaning,
			meaningValues, support.steps, candidateSteps[split], meaningSupport, releaseTarget, oversampling)
		// Allocate the highest step first: its quota is the part the earlier
		// rows cannot move elsewhere when it is the only supported value. The
		// budget then keeps one unit per earlier supported step in reserve, so
		// coverage at a low step cannot push a value over its split cap.
		for index := len(support.steps) - 1; index >= 0; index-- {
			step := support.steps[index]
			releaseTotal := releaseSteps[split][step]
			candidateTotal := candidateSteps[split][step]
			categories := support.categoriesByStep[step]
			meanings := support.meaningsByStep[step]
			droppedCategories := []iocontracts.TargetCategory{}
			droppedMeanings := []iocontracts.AnswerMeaning{}
			cells := []jointCell(nil)
			if len(support.jointByStep) > 0 {
				var droppedCategoryDetails, droppedMeaningDetails []allocationDetail
				categories, droppedCategories = admittedCategories(support, split, step)
				meanings, droppedMeanings = admittedMeanings(support, split, step)
				cells = plannedCells(support, split, step)
				for _, category := range droppedCategories {
					droppedCategoryDetails = append(droppedCategoryDetails, allocationDetail{
						quotaTarget: quotaRef(split, step, iocontracts.DimensionTargetCategory, string(category)),
						detail:      iocontracts.DetailQuotaTargetUnassigned,
					})
				}
				for _, meaning := range droppedMeanings {
					droppedMeaningDetails = append(droppedMeaningDetails, allocationDetail{
						quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, string(meaning)),
						detail:      iocontracts.DetailQuotaTargetUnassigned,
					})
				}
				allocation.details = append(allocation.details, droppedCategoryDetails...)
				allocation.details = append(allocation.details, droppedMeaningDetails...)
			}
			clueTypes := support.clueTypesByStep[step]
			forms := support.reductionFormsByStep[step]
			categoryTargets := allocation.shareTargets(
				policy, split, step, iocontracts.DimensionTargetCategory,
				targetCategoryStrings(categories),
				releaseTotal, candidateTotal, releaseTarget, releaseTarget,
				releaseTarget, seed, oversampling,
				categoryRelease, categoryCandidate,
			)
			var releaseOcc, candidateOcc int
			var meaningTargets []iocontracts.QuotaTarget
			switch {
			case len(cells) > 0:
				releaseCounts, candidateCounts := targetCounts(categoryTargets)
				releaseOcc, candidateOcc, meaningTargets = allocation.allocateJointStep(
					policy, split, step, cells, releaseCounts, candidateCounts,
					releaseTotal, candidateTotal, releaseTarget, len(clueTypes),
					seed, oversampling,
					meaningRelease, meaningCandidate,
				)
			case len(support.jointByStep) == 0:
				var details []allocationDetail
				releaseOcc, candidateOcc, meaningTargets, details = allocateMeaningTargets(
					policy, split, step, meanings, len(clueTypes),
					releaseTotal, candidateTotal, releaseTarget, seed, oversampling,
					meaningRelease, meaningCandidate,
				)
				allocation.details = append(allocation.details, details...)
			}
			allocation.releaseOccurrences[split][step] = releaseOcc
			allocation.candidateOccurrences[split][step] = candidateOcc
			allocation.targets = append(allocation.targets, categoryTargets...)
			allocation.targets = append(allocation.targets, meaningTargets...)
			formatTargets, formatDetails := derivedFormatTargets(
				policy, split, step, answerFormatStrings(support.formatsByStep[step]),
				meaningTargets, releaseTarget, releaseTarget, oversampling,
			)
			allocation.targets = append(allocation.targets, formatTargets...)
			allocation.details = append(allocation.details, formatDetails...)
			if releaseOcc > 0 {
				allocation.targets = append(allocation.targets, allocation.shareTargets(
					policy, split, step, iocontracts.DimensionClueType,
					clueTypeStrings(clueTypes),
					releaseOcc, candidateOcc, releaseOcc, releaseOcc,
					releaseTarget, seed, oversampling,
					nil, nil,
				)...)
				if releaseOcc < len(clueTypes) {
					allocation.details = append(allocation.details, allocationDetail{
						quotaTarget: quotaRef(split, step, iocontracts.DimensionClueType, string(clueTypes[0])),
						detail:      iocontracts.DetailCoverageInfeasible,
					})
				}
				allocation.targets = append(allocation.targets, allocation.reductionFormTargets(
					split, step, forms, releaseOcc, candidateOcc,
				)...)
			}
			operations := admittedOperations(support, split, step)
			releaseOps := releaseTotal * maxInt(step-1, 0)
			candidateOps := candidateTotal * maxInt(step-1, 0)
			if releaseOps > 0 && len(operations) > 0 {
				allocation.targets = append(allocation.targets, allocation.shareTargets(
					policy, split, step, iocontracts.DimensionOperation,
					operationStrings(operations),
					releaseOps, candidateOps, releaseOps, releaseOps,
					releaseTarget, seed, oversampling,
					nil, nil,
				)...)
				if releaseOps < len(operations) {
					allocation.details = append(allocation.details, allocationDetail{
						quotaTarget: quotaRef(split, step, iocontracts.DimensionOperation, string(operations[0])),
						detail:      iocontracts.DetailCoverageInfeasible,
					})
				}
			}
			allocation.targets = append(allocation.targets, capabilityMissTargets(split, step, droppedCategories, droppedMeanings)...)
		}
		allocation.details = append(allocation.details, formatCapConflicts(policy, allocation.targets, split, releaseTarget)...)
	}
	allocation.clueQuotas = clueQuotaRows(allocation.targets)
	return allocation
}

// formatCapConflicts records a split-wide cap violation for a derived format
// row. A format's count is the meaning projection, so the plan cannot move
// units between formats; it reports the conflict and keeps the derived counts
// (TG-35).
func formatCapConflicts(
	policy shared.BalancePolicy,
	targets []iocontracts.QuotaTarget,
	split iocontracts.Split,
	splitReleaseTarget int,
) []allocationDetail {
	maxShare := policy.Dimensions[string(iocontracts.DimensionAnswerFormat)].Max
	if maxShare == nil {
		return nil
	}
	cap := shared.FloorShare(*maxShare, splitReleaseTarget)
	totals := map[string]int{}
	lowest := map[string]iocontracts.QuotaTarget{}
	for _, target := range targets {
		if target.Split != split || target.QuotaDimension != iocontracts.DimensionAnswerFormat {
			continue
		}
		totals[target.DimensionValue] += target.ReleaseTargetCount
		if existing, ok := lowest[target.DimensionValue]; !ok || target.TaskReasoningStepCount < existing.TaskReasoningStepCount {
			lowest[target.DimensionValue] = target
		}
	}
	details := []allocationDetail{}
	for value, total := range totals {
		if total <= cap {
			continue
		}
		target := lowest[value]
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, target.TaskReasoningStepCount, iocontracts.DimensionAnswerFormat, value),
			detail:      iocontracts.DetailCapConflict,
		})
	}
	return details
}

// admittedCategories filters a step's supported categories to those that appear
// in a planned joint cell for the split. A category with no constructible
// partner is not a task target; it keeps a zero target so the plan and the
// coverage check name it instead of silently dropping it.
func admittedCategories(support planSupport, split iocontracts.Split, step int) ([]iocontracts.TargetCategory, []iocontracts.TargetCategory) {
	cells := plannedCells(support, split, step)
	admitted := map[iocontracts.TargetCategory]bool{}
	for _, cell := range cells {
		admitted[cell.category] = true
	}
	kept := []iocontracts.TargetCategory{}
	dropped := []iocontracts.TargetCategory{}
	for _, category := range support.categoriesByStep[step] {
		if admitted[category] {
			kept = append(kept, category)
			continue
		}
		dropped = append(dropped, category)
	}
	return kept, dropped
}

// admittedMeanings is the answer-meaning half of admittedCategories.
func admittedMeanings(support planSupport, split iocontracts.Split, step int) ([]iocontracts.AnswerMeaning, []iocontracts.AnswerMeaning) {
	cells := plannedCells(support, split, step)
	admitted := map[iocontracts.AnswerMeaning]bool{}
	for _, cell := range cells {
		admitted[cell.meaning] = true
	}
	kept := []iocontracts.AnswerMeaning{}
	dropped := []iocontracts.AnswerMeaning{}
	for _, meaning := range support.meaningsByStep[step] {
		if admitted[meaning] {
			kept = append(kept, meaning)
			continue
		}
		dropped = append(dropped, meaning)
	}
	return kept, dropped
}

// admittedOperations is the union of the admitted cells' witness operations at
// one step. An operation no admitted witness carries has no target at that
// step; it is reported unproven rather than demanded. A plan without joint rows
// falls back to the step's union, which is the pre-joint behavior.
func admittedOperations(support planSupport, split iocontracts.Split, step int) []iocontracts.ClueOperation {
	cells := plannedCells(support, split, step)
	if len(cells) == 0 {
		return append([]iocontracts.ClueOperation(nil), support.operationsByStep[step]...)
	}
	operations := []iocontracts.ClueOperation{}
	for _, cell := range cells {
		for _, operation := range support.operationsByCell[step][cell] {
			operations = appendUniqueValue(operations, operation)
		}
	}
	return operations
}

// capabilityMissTargets writes a zero target for a value the joint support did
// not admit at this step. The row exists so the coverage check reports the
// missing value and 03c classifies it as a plan-time capability miss.
func capabilityMissTargets(
	split iocontracts.Split,
	step int,
	categories []iocontracts.TargetCategory,
	meanings []iocontracts.AnswerMeaning,
) []iocontracts.QuotaTarget {
	targets := make([]iocontracts.QuotaTarget, 0, len(categories)+len(meanings))
	for _, category := range categories {
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  split,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         string(category),
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	for _, meaning := range meanings {
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  split,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         string(meaning),
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	return targets
}

// derivedFormatTargets publishes the answer-format rows as a projection of the
// meaning targets: every answer meaning has one native format, so a format is
// not an independent degree of freedom (TG-35). The row keeps its split cap for
// reporting and the release check, but its count comes from the meanings.
func derivedFormatTargets(
	policy shared.BalancePolicy,
	split iocontracts.Split,
	step int,
	formats []string,
	meaningTargets []iocontracts.QuotaTarget,
	releaseDenominator, splitReleaseTarget int,
	oversampling float64,
) ([]iocontracts.QuotaTarget, []allocationDetail) {
	if len(formats) == 0 || len(meaningTargets) == 0 {
		return nil, nil
	}
	releaseCounts := map[iocontracts.AnswerFormat]int{}
	candidateCounts := map[iocontracts.AnswerFormat]int{}
	for _, target := range meaningTargets {
		format, ok := nativeAnswerFormat(iocontracts.AnswerMeaning(target.DimensionValue))
		if !ok {
			continue
		}
		releaseCounts[format] += target.ReleaseTargetCount
		candidateCounts[format] += target.CandidateTargetCount
	}
	sorted := append([]string(nil), formats...)
	sort.Strings(sorted)
	targets := make([]iocontracts.QuotaTarget, 0, len(sorted))
	details := []allocationDetail{}
	for _, value := range sorted {
		format := iocontracts.AnswerFormat(value)
		releaseCount := releaseCounts[format]
		_, releaseMaximum, candidateMaximum := dimensionBounds(
			policy, iocontracts.DimensionAnswerFormat, value, releaseCount,
			releaseDenominator, splitReleaseTarget, oversampling,
		)
		if releaseCount > releaseMaximum {
			details = append(details, allocationDetail{
				quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerFormat, value),
				detail:      iocontracts.DetailCapConflict,
			})
		}
		// A format row is derived, not demanded: its minimum is zero and its
		// maximum stays the policy cap for the release check.
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  split,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionAnswerFormat,
			DimensionValue:         value,
			Minimum:                0,
			ReleaseTargetCount:     releaseCount,
			ReleaseMaximum:         releaseMaximum,
			CandidateTargetCount:   candidateCounts[format],
			CandidateMaximum:       candidateMaximum,
			Priority:               iocontracts.PriorityBalance,
		})
	}
	return targets, details
}

// shareTargets allocates one share-bearing dimension at both levels. The release
// and candidate counts are computed from their own totals, never by multiplying
// the release count by the oversampling factor (c-quota-allocation.md). A
// budget is nil for a dimension whose cap is per step (clue type).
func (a *planAllocation) shareTargets(
	policy shared.BalancePolicy,
	split iocontracts.Split,
	step int,
	dimension iocontracts.QuotaDimension,
	values []string,
	releaseTotal, candidateTotal int,
	releaseDenominator, candidateDenominator int,
	splitReleaseTarget int,
	seed int64,
	oversampling float64,
	releaseBudget, candidateBudget *splitShareBudget,
) []iocontracts.QuotaTarget {
	if len(values) == 0 {
		return nil
	}
	sorted := append([]string(nil), values...)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	shares := shared.ConditionalShares(policy, string(dimension), sorted)
	key := fmt.Sprintf("dimension|%s|%s|%d", split, dimension, step)
	releaseCounts := coverageCounts(releaseTotal, shares, seed, key)
	candidateCounts := coverageCounts(candidateTotal, shares, seed, key)
	releaseCounts = a.applyBudget(releaseBudget, split, step, dimension, releaseCounts, positiveFloors(releaseCounts))
	candidateCounts = a.applyBudget(candidateBudget, split, step, dimension, candidateCounts, positiveFloors(candidateCounts))

	minimums := map[string]int{}
	releaseMaxima := map[string]int{}
	candidateMaxima := map[string]int{}
	for _, value := range sorted {
		minimum, releaseMaximum, candidateMaximum := dimensionBounds(
			policy, dimension, value, releaseCounts[value],
			releaseDenominator, splitReleaseTarget, oversampling,
		)
		if releaseCounts[value] > releaseMaximum {
			a.details = append(a.details, allocationDetail{
				quotaTarget: quotaRef(split, step, dimension, value),
				detail:      iocontracts.DetailCapConflict,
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

// applyBudget caps one step row against its split budget and records the values
// whose split total has just crossed the cap. A nil budget leaves the counts
// alone, which is how the per-step clue type cap works.
func (a *planAllocation) applyBudget(
	budget *splitShareBudget,
	split iocontracts.Split,
	step int,
	dimension iocontracts.QuotaDimension,
	counts, floors map[string]int,
) map[string]int {
	if budget == nil {
		return counts
	}
	capped, over := budget.apply(step, counts, floors)
	for _, value := range over {
		a.details = append(a.details, allocationDetail{
			quotaTarget: quotaRef(split, step, dimension, value),
			detail:      iocontracts.DetailCapConflict,
		})
	}
	return capped
}

// positiveFloors keeps a value's one-task floor only when the step's coverage
// allocation gave it a task. A value the quota could not cover keeps zero, so
// the split budget does not write more units than the step holds.
func positiveFloors(counts map[string]int) map[string]int {
	floors := map[string]int{}
	for value, count := range counts {
		if count > 0 {
			floors[value] = 1
		}
	}
	return floors
}

// reductionFormTargets names the supported reduction forms as a coverage floor
// of one clue occurrence each. Clue reduction form has no balance share in P0
// (DS-REQ-18).
func (a *planAllocation) reductionFormTargets(
	split iocontracts.Split,
	step int,
	forms []iocontracts.ClueReductionForm,
	releaseOccurrences, candidateOccurrences int,
) []iocontracts.QuotaTarget {
	targets := make([]iocontracts.QuotaTarget, 0, len(forms))
	for _, form := range forms {
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  split,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionClueReductionForm,
			DimensionValue:         string(form),
			Minimum:                1,
			ReleaseTargetCount:     1,
			ReleaseMaximum:         maxInt(1, releaseOccurrences),
			CandidateTargetCount:   1,
			CandidateMaximum:       maxInt(1, candidateOccurrences),
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	return targets
}

// allocateMeaningTargets plans the answer meaning dimension with the identity
// adjustment: an identity answer is the only meaning that can add a clue
// occurrence at task reasoning step count 1, so it takes the clue coverage floor
// before the remaining meanings share the rest of the Task reasoning step quota.
func allocateMeaningTargets(
	policy shared.BalancePolicy,
	split iocontracts.Split,
	step int,
	meanings []iocontracts.AnswerMeaning,
	supportedClueCount, releaseTotal, candidateTotal, splitReleaseTarget int,
	seed int64, oversampling float64,
	releaseBudget, candidateBudget *splitShareBudget,
) (int, int, []iocontracts.QuotaTarget, []allocationDetail) {
	if len(meanings) == 0 {
		return 0, 0, nil, nil
	}
	sorted := append([]iocontracts.AnswerMeaning(nil), meanings...)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	values := answerMeaningStrings(sorted)
	shares := shared.ConditionalShares(policy, string(iocontracts.DimensionAnswerMeaning), values)
	key := fmt.Sprintf("dimension|%s|answer_meaning|%d", split, step)
	releaseCounts := coverageCounts(releaseTotal, shares, seed, key)
	candidateCounts := coverageCounts(candidateTotal, shares, seed, key)

	details := []allocationDetail{}
	identityIndex := -1
	for index, value := range values {
		if iocontracts.AnswerMeaning(value) == iocontracts.AnswerIdentity {
			identityIndex = index
			break
		}
	}
	identityFloor := 0
	if identityIndex >= 0 {
		identityFloor = 1
	}

	// An answer-step task at step `step` has `step-1` clue and reference
	// condition steps, so it holds at least ceil((step-1)/2) clues; an identity
	// task has `step` such steps and at least ceil(step/2). An identity task
	// replaces an answer-step task, so it adds the difference (0 or 1).
	answerClues := step / 2
	identityClues := (step + 1) / 2
	releaseBaseline := releaseTotal * answerClues
	candidateBaseline := candidateTotal * answerClues
	releaseClueFloor := maxInt(0, supportedClueCount-releaseBaseline)
	candidateClueFloor := maxInt(0, supportedClueCount-candidateBaseline)

	releaseIdentity := 0
	candidateIdentity := 0
	if identityIndex >= 0 {
		releaseIdentity = maxInt(releaseCounts[values[identityIndex]], identityFloor)
		releaseIdentity = maxInt(releaseIdentity, releaseClueFloor)
		candidateIdentity = maxInt(candidateCounts[values[identityIndex]], identityFloor)
		candidateIdentity = maxInt(candidateIdentity, candidateClueFloor)
	}
	if releaseIdentity > releaseTotal {
		releaseIdentity = releaseTotal
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerIdentity)),
			detail:      iocontracts.DetailIdentityQuotaInfeasible,
		})
	}
	if candidateIdentity > candidateTotal {
		candidateIdentity = candidateTotal
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerIdentity)),
			detail:      iocontracts.DetailIdentityQuotaInfeasible,
		})
	}
	if identityIndex < 0 && releaseClueFloor > 0 {
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, values[0]),
			detail:      iocontracts.DetailClueCoverageInfeasible,
		})
	}
	releaseOccurrences := releaseBaseline + releaseIdentity*(identityClues-answerClues)
	candidateOccurrences := candidateBaseline + candidateIdentity*(identityClues-answerClues)

	remainingRelease := releaseTotal - releaseIdentity
	remainingCandidate := candidateTotal - candidateIdentity
	others := make([]string, 0, len(values))
	for _, value := range values {
		if iocontracts.AnswerMeaning(value) != iocontracts.AnswerIdentity {
			others = append(others, value)
		}
	}
	if len(others) > 0 {
		if remainingRelease < len(others) {
			details = append(details, allocationDetail{
				quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, others[0]),
				detail:      iocontracts.DetailAnswerMeaningInfeasible,
			})
			for _, value := range others {
				releaseCounts[value] = 1
			}
		} else {
			remainingShares := shared.ConditionalShares(policy, string(iocontracts.DimensionAnswerMeaning), others)
			counts := largestRemainder(remainingRelease-len(others), remainingShares, seed, key+"|remaining")
			for _, value := range others {
				releaseCounts[value] = 1 + counts[value]
			}
		}
		remainingShares := shared.ConditionalShares(policy, string(iocontracts.DimensionAnswerMeaning), others)
		if remainingCandidate < len(others) {
			for _, value := range others {
				candidateCounts[value] = 1
			}
		} else {
			counts := largestRemainder(remainingCandidate-len(others), remainingShares, seed, key+"|candidate-remaining")
			for _, value := range others {
				candidateCounts[value] = 1 + counts[value]
			}
		}
	}
	if identityIndex >= 0 {
		releaseCounts[values[identityIndex]] = releaseIdentity
		candidateCounts[values[identityIndex]] = candidateIdentity
	}

	// The cap is one budget per split, so a step allocates against what the
	// later steps cannot avoid (c-quota-allocation.md#coverage-bounds-and-plan-caps).
	// The identity clue floor is a floor the cap cannot remove.
	floors := make(map[string]int, len(values))
	candidateFloors := make(map[string]int, len(values))
	for _, value := range values {
		floors[value] = 1
		candidateFloors[value] = 1
	}
	if identityIndex >= 0 {
		floors[values[identityIndex]] = maxInt(1, releaseClueFloor)
		candidateFloors[values[identityIndex]] = maxInt(1, candidateClueFloor)
	}
	if releaseBudget != nil {
		capped, over := releaseBudget.apply(step, releaseCounts, floors)
		releaseCounts = capped
		for _, value := range over {
			details = append(details, allocationDetail{
				quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, value),
				detail:      iocontracts.DetailCapConflict,
			})
		}
	}
	if candidateBudget != nil {
		capped, over := candidateBudget.apply(step, candidateCounts, candidateFloors)
		candidateCounts = capped
		for _, value := range over {
			details = append(details, allocationDetail{
				quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, value),
				detail:      iocontracts.DetailCapConflict,
			})
		}
	}
	if identityIndex >= 0 {
		releaseIdentity = releaseCounts[values[identityIndex]]
		candidateIdentity = candidateCounts[values[identityIndex]]
	}
	releaseOccurrences = releaseBaseline + releaseIdentity
	candidateOccurrences = candidateBaseline + candidateIdentity

	minimums := map[string]int{}
	releaseMaxima := map[string]int{}
	candidateMaxima := map[string]int{}
	for _, value := range values {
		minimum, releaseMaximum, candidateMaximum := dimensionBounds(
			policy, iocontracts.DimensionAnswerMeaning, value,
			releaseCounts[value], releaseTotal, splitReleaseTarget, oversampling,
		)
		if identityIndex >= 0 && iocontracts.AnswerMeaning(value) == iocontracts.AnswerIdentity &&
			releaseIdentity > releaseMaximum {
			releaseMaximum = releaseIdentity
			candidateMaximum = maxInt(candidateMaximum, candidateIdentity)
			details = append(details, allocationDetail{
				quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, value),
				detail:      iocontracts.DetailCapConflict,
			})
		}
		minimums[value] = minimum
		releaseMaxima[value] = releaseMaximum
		candidateMaxima[value] = candidateMaximum
	}
	if clampMinimums(minimums, releaseTotal) {
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, values[0]),
			detail:      iocontracts.DetailCoverageInfeasible,
		})
	}
	targets := make([]iocontracts.QuotaTarget, 0, len(values))
	for _, value := range values {
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  split,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         value,
			Minimum:                minimums[value],
			ReleaseTargetCount:     releaseCounts[value],
			ReleaseMaximum:         releaseMaxima[value],
			CandidateTargetCount:   candidateCounts[value],
			CandidateMaximum:       candidateMaxima[value],
			Priority:               priorityFor(releaseCounts[value], minimums[value], releaseMaxima[value]),
		})
	}
	return releaseOccurrences, candidateOccurrences, targets, details
}

// clampMinimums keeps a step's coverage minima inside its task reasoning step
// quota. When the
// policy floors sum above the quota, no task set can meet them; the caller
// records coverage_infeasible and the rows carry no false hard floor (TG-32,
// c-quota-allocation.md#quota-target-counts).
func clampMinimums(minimums map[string]int, releaseTotal int) bool {
	total := 0
	for _, minimum := range minimums {
		total += minimum
	}
	if total <= releaseTotal {
		return false
	}
	for value := range minimums {
		minimums[value] = 0
	}
	return true
}

func quotaRef(split iocontracts.Split, step int, dimension iocontracts.QuotaDimension, value string) iocontracts.QuotaTargetRef {
	return iocontracts.QuotaTargetRef{
		Split:                  split,
		TaskReasoningStepCount: step,
		QuotaDimension:         dimension,
		DimensionValue:         value,
	}
}

// clueQuotaRows is the clue-occurrence view of the clue type targets. It reads
// the same targets the plan publishes, so the two views cannot disagree.
func clueQuotaRows(targets []iocontracts.QuotaTarget) []iocontracts.ClueQuota {
	rows := []iocontracts.ClueQuota{}
	for _, target := range targets {
		if target.QuotaDimension != iocontracts.DimensionClueType {
			continue
		}
		rows = append(rows, iocontracts.ClueQuota{
			Split:                  target.Split,
			TaskReasoningStepCount: target.TaskReasoningStepCount,
			ClueType:               iocontracts.ClueType(target.DimensionValue),
			Minimum:                target.Minimum,
			ReleaseTargetCount:     target.ReleaseTargetCount,
			ReleaseMaximum:         target.ReleaseMaximum,
			CandidateTargetCount:   target.CandidateTargetCount,
			CandidateMaximum:       target.CandidateMaximum,
		})
	}
	return rows
}
