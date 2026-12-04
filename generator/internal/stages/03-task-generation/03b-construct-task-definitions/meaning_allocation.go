package construct_task_definitions

import (
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// meaningAllocation is one meaning and the count the batch reserves for it.
type meaningAllocation struct {
	meaning iocontracts.AnswerMeaning
	format  iocontracts.AnswerFormat
	quota   int
}

// allocateMeanings splits one program's cell count over the meanings it can
// construct: one unit per supported meaning in descending meaning deficit, then
// the remainder by the unreserved meaning deficit.
func (s *fillScheduler) allocateMeanings(candidate *scheduledCandidate, count int) []meaningAllocation {
	if count <= 0 || len(candidate.meanings) == 0 {
		return nil
	}
	allocations := make([]meaningAllocation, 0, len(candidate.meanings))
	left := count
	quotas := make([]int, len(candidate.meanings))
	caps := make([]int, len(candidate.meanings))
	for index, meaning := range candidate.meanings {
		ref := iocontracts.QuotaTargetRef{Split: candidate.cell.split, TaskReasoningStepCount: candidate.cell.step, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: string(meaning)}
		cap := count
		if row, ok := s.rows[ref]; ok {
			reserved := s.reserved[ref]
			cap = maxIntValue(0, row.RemainingCount-reserved)
			if target, ok := s.targets[ref]; ok && target.CandidateMaximum > 0 {
				cap = minIntValue(cap, maxIntValue(0, target.CandidateMaximum-s.workingAccepted[ref]))
			}
		}
		caps[index] = cap
	}
	// Coverage first: one unit per supported meaning, largest unreserved
	// meaning deficit first. The enum order is only the tie-break, so a meaning
	// late in the enum cannot be starved by an earlier meaning whose row is
	// already filled.
	order := make([]int, len(candidate.meanings))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(leftIndex, rightIndex int) bool {
		leftDeficit := s.meaningDeficit(candidate, candidate.meanings[order[leftIndex]], caps[order[leftIndex]])
		rightDeficit := s.meaningDeficit(candidate, candidate.meanings[order[rightIndex]], caps[order[rightIndex]])
		if leftDeficit != rightDeficit {
			return leftDeficit > rightDeficit
		}
		return answerMeaningOrder(candidate.meanings[order[leftIndex]]) < answerMeaningOrder(candidate.meanings[order[rightIndex]])
	})
	for _, index := range order {
		if left == 0 {
			break
		}
		if caps[index] <= 0 {
			continue
		}
		quotas[index] = 1
		left--
	}
	// The remainder follows the unreserved meaning deficit.
	if left > 0 {
		weights := make([]int, len(candidate.meanings))
		total := 0
		for index, meaning := range candidate.meanings {
			ref := iocontracts.QuotaTargetRef{Split: candidate.cell.split, TaskReasoningStepCount: candidate.cell.step, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: string(meaning)}
			weight := 1
			if row, ok := s.rows[ref]; ok {
				weight = maxIntValue(0, row.RemainingCount-s.reserved[ref])
			}
			if weight > caps[index] {
				weight = caps[index]
			}
			weights[index] = weight
			total += weight
		}
		if total <= 0 {
			for index := range weights {
				if caps[index] > quotas[index] {
					weights[index] = 1
					total++
				}
			}
		}
		if total > 0 {
			base := make([]int, len(weights))
			remainders := make([]int, len(weights))
			assigned := 0
			for index, weight := range weights {
				base[index] = left * weight / total
				if base[index] > caps[index]-quotas[index] {
					base[index] = maxIntValue(0, caps[index]-quotas[index])
				}
				quotas[index] += base[index]
				assigned += base[index]
				remainders[index] = left * weight % total
			}
			for assigned < left {
				best := -1
				for index := range quotas {
					if quotas[index] >= caps[index] {
						continue
					}
					if best < 0 || remainders[index] > remainders[best] {
						best = index
					}
				}
				if best < 0 {
					break
				}
				quotas[best]++
				assigned++
				remainders[best] = -1
			}
		}
	}
	for index, meaning := range candidate.meanings {
		if quotas[index] <= 0 {
			continue
		}
		format, err := nativeAnswerFormat(meaning)
		if err != nil {
			continue
		}
		allocations = append(allocations, meaningAllocation{meaning: meaning, format: format, quota: quotas[index]})
	}
	return allocations
}

// meaningDeficit is the meaning row's unreserved remaining count, or the
// allocatable count when the plan has no row for the meaning.
func (s *fillScheduler) meaningDeficit(candidate *scheduledCandidate, meaning iocontracts.AnswerMeaning, cap int) int {
	ref := iocontracts.QuotaTargetRef{Split: candidate.cell.split, TaskReasoningStepCount: candidate.cell.step, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: string(meaning)}
	if row, ok := s.rows[ref]; ok {
		return maxIntValue(0, row.RemainingCount-s.reserved[ref])
	}
	return cap
}
