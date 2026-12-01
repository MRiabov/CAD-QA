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
		for _, step := range support.steps {
			releaseTotal := releaseSteps[split][step]
			candidateTotal := candidateSteps[split][step]
			releaseTarget := splitRelease[split]
			meanings := support.meaningsByStep[step]
			clueTypes := support.clueTypesByStep[step]
			forms := support.reductionFormsByStep[step]
			releaseOcc, candidateOcc, meaningTargets, details := allocateMeaningTargets(
				policy, split, step, meanings, len(clueTypes),
				releaseTotal, candidateTotal, releaseTarget, seed, oversampling,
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
			)...)
			allocation.targets = append(allocation.targets, allocation.shareTargets(
				policy, split, step, iocontracts.DimensionAnswerFormat,
				answerFormatStrings(support.formatsByStep[step]),
				releaseTotal, candidateTotal, releaseTarget, releaseTarget,
				releaseTarget, seed, oversampling,
			)...)
			if releaseOcc > 0 {
				allocation.targets = append(allocation.targets, allocation.shareTargets(
					policy, split, step, iocontracts.DimensionClueType,
					clueTypeStrings(clueTypes),
					releaseOcc, candidateOcc, releaseOcc, releaseOcc,
					releaseTarget, seed, oversampling,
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
// the release count by the oversampling factor (c-quota-allocation.md).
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

	minimums := map[string]int{}
	releaseMaxima := map[string]int{}
	candidateMaxima := map[string]int{}
	for _, value := range sorted {
		minimum, releaseMaximum, candidateMaximum := dimensionBounds(
			policy, dimension, value, releaseCounts[value],
			releaseDenominator, splitReleaseTarget, oversampling,
		)
		minimums[value] = minimum
		releaseMaxima[value] = releaseMaximum
		candidateMaxima[value] = candidateMaximum
	}
	clampedRelease, releaseConflict := clampToBounds(releaseCounts, releaseMaxima)
	clampedCandidate, candidateConflict := clampToBounds(candidateCounts, candidateMaxima)
	if releaseConflict || candidateConflict {
		a.details = append(a.details, allocationDetail{
			quotaTarget: quotaRef(split, step, dimension, sorted[0]),
			detail:      iocontracts.DetailCapConflict,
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
			ReleaseTargetCount:     clampedRelease[value],
			ReleaseMaximum:         releaseMaxima[value],
			CandidateTargetCount:   clampedCandidate[value],
			CandidateMaximum:       candidateMaxima[value],
			Priority:               priorityFor(clampedRelease[value], minimums[value], releaseMaxima[value]),
		})
	}
	return targets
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

	releaseBaseline := releaseTotal * (step - 1)
	candidateBaseline := candidateTotal * (step - 1)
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
	releaseOccurrences := releaseBaseline + releaseIdentity
	candidateOccurrences := candidateBaseline + candidateIdentity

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
	clampedRelease, releaseConflict := clampToBounds(releaseCounts, releaseMaxima)
	clampedCandidate, candidateConflict := clampToBounds(candidateCounts, candidateMaxima)
	if releaseConflict || candidateConflict {
		details = append(details, allocationDetail{
			quotaTarget: quotaRef(split, step, iocontracts.DimensionAnswerMeaning, values[0]),
			detail:      iocontracts.DetailCapConflict,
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
			ReleaseTargetCount:     clampedRelease[value],
			ReleaseMaximum:         releaseMaxima[value],
			CandidateTargetCount:   clampedCandidate[value],
			CandidateMaximum:       candidateMaxima[value],
			Priority:               priorityFor(clampedRelease[value], minimums[value], releaseMaxima[value]),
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
