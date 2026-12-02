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
		formatSupport, formatValues := supportedByStep(support.steps, support.formatsByStep)
		meaningSupport, meaningValues := supportedByStep(support.steps, support.meaningsByStep)
		categoryRelease := newSplitShareBudget(policy, iocontracts.DimensionTargetCategory,
			categoryValues, support.steps, releaseSteps[split], categorySupport, releaseTarget, 1)
		categoryCandidate := newSplitShareBudget(policy, iocontracts.DimensionTargetCategory,
			categoryValues, support.steps, candidateSteps[split], categorySupport, releaseTarget, oversampling)
		formatRelease := newSplitShareBudget(policy, iocontracts.DimensionAnswerFormat,
			formatValues, support.steps, releaseSteps[split], formatSupport, releaseTarget, 1)
		formatCandidate := newSplitShareBudget(policy, iocontracts.DimensionAnswerFormat,
			formatValues, support.steps, candidateSteps[split], formatSupport, releaseTarget, oversampling)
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
			meanings := support.meaningsByStep[step]
			clueTypes := support.clueTypesByStep[step]
			forms := support.reductionFormsByStep[step]
			releaseOcc, candidateOcc, meaningTargets, details := allocateMeaningTargets(
				policy, split, step, meanings, len(clueTypes),
				releaseTotal, candidateTotal, releaseTarget, seed, oversampling,
				meaningRelease, meaningCandidate,
			)
			allocation.releaseOccurrences[split][step] = releaseOcc
			allocation.candidateOccurrences[split][step] = candidateOcc
			allocation.targets = append(allocation.targets, meaningTargets...)
			allocation.details = append(allocation.details, details...)

			allocation.targets = append(allocation.targets, allocation.shareTargets(
				policy, split, step, iocontracts.DimensionTargetCategory,
				targetCategoryStrings(support.categoriesByStep[step]),
				releaseTotal, candidateTotal, releaseTarget, releaseTarget,
				releaseTarget, seed, oversampling,
				categoryRelease, categoryCandidate,
			)...)
			allocation.targets = append(allocation.targets, allocation.shareTargets(
				policy, split, step, iocontracts.DimensionAnswerFormat,
				answerFormatStrings(support.formatsByStep[step]),
				releaseTotal, candidateTotal, releaseTarget, releaseTarget,
				releaseTarget, seed, oversampling,
				formatRelease, formatCandidate,
			)...)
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
		}
	}
	allocation.clueQuotas = clueQuotaRows(allocation.targets)
	return allocation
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
	floors := map[string]int{}
	for _, value := range sorted {
		floors[value] = 1
	}
	releaseCounts = a.applyBudget(releaseBudget, split, step, dimension, releaseCounts, floors)
	candidateCounts = a.applyBudget(candidateBudget, split, step, dimension, candidateCounts, floors)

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
