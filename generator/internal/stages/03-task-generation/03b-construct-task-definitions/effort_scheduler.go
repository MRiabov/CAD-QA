package construct_task_definitions

import (
	"math"
	"sort"
)

// setHarvestCaps stamps each program's final remaining task capacity on its
// requests. The pass's one harvest counter per program uses it as the hard cap
// even when two per-request harvest maps individually pass.
func (s *fillScheduler) setHarvestCaps(requests map[string][]constructionRequest, reservedCount map[string]int) {
	for programSHA256, programRequests := range requests {
		cap := s.programTaskCap - acceptedFromProgram(s.profiles, programSHA256) - reservedCount[programSHA256]
		if cap < 0 {
			cap = 0
		}
		for index := range programRequests {
			programRequests[index].harvestCap = cap
		}
	}
}

func harvestCount(steps map[int]int) int {
	total := 0
	for _, count := range steps {
		total += count
	}
	return total
}

// allocateProgramCeilings splits each program's remaining per-plan attempt
// ceiling across its batch requests by rank (TG-29). The batch appended a
// program's requests in rank order, so a slice is already ordered. Every floor
// is assigned before any extra is offered; the extra is capped by the request's
// cell ceiling. When the floors exceed the remaining ceiling, the rank decides
// the last floors and a defunded request records attempt_gate in the pass.
func (s *fillScheduler) allocateProgramCeilings(requests map[string][]constructionRequest) {
	ceiling := s.fill.ProgramAttemptCeiling
	if ceiling <= 0 {
		return
	}
	cellCeiling := int(math.Ceil(float64(ceiling) * s.fill.CellAttemptShare))
	for programSHA256, programRequests := range requests {
		remaining := ceiling - s.ledger.ProgramAttempts[programSHA256]
		if remaining < 0 {
			remaining = 0
		}
		floors := 0
		for _, request := range programRequests {
			floors += request.attemptBudget
		}
		if floors <= remaining {
			extra := remaining - floors
			for index := range programRequests {
				if programRequests[index].probe {
					continue
				}
				cap := maxIntValue(programRequests[index].attemptBudget, cellCeiling)
				take := cap - programRequests[index].attemptBudget
				if take > extra {
					take = extra
				}
				if take < 0 {
					take = 0
				}
				programRequests[index].attemptBudget += take
				extra -= take
			}
			continue
		}
		left := remaining
		for index := range programRequests {
			floor := programRequests[index].attemptBudget
			if floor > left {
				floor = left
			}
			programRequests[index].attemptBudget = floor
			left -= floor
		}
	}
}

// trimAttemptsToRunTotal bounds the batch's allocated witness budget by the run
// totals and returns the attempts left after the trim. Every attempt can spend
// one `search_budget`, so the expansion room counts in whole attempts: the batch
// as a whole cannot spend past `fill.max_total_expansions`.
//
// The trim is a water-fill from the top, not a cut of the lowest-ranked
// requests. A tail cut spends the whole room on the first few requests and
// leaves the rest of the cells unseen; on the 2026-12-01b dev samples that
// difference was 83 definitions against 304 at the same policy. Every request
// keeps its one attempt before any request keeps a second.
func (s *fillScheduler) trimAttemptsToRunTotal(requests map[string][]constructionRequest, spend runSpend) int {
	ordered := make([]*constructionRequest, 0)
	for programSHA256 := range requests {
		for index := range requests[programSHA256] {
			ordered = append(ordered, &requests[programSHA256][index])
		}
	}
	sort.Slice(ordered, func(left, right int) bool {
		return ordered[left].sequence < ordered[right].sequence
	})
	allocated := 0
	for _, request := range ordered {
		allocated += request.attemptBudget
	}
	room := s.fill.MaxTotalAttempts - spend.attempts
	if expansionRoom := (s.fill.MaxTotalExpansions - spend.expansions) / maxIntValue(1, s.fill.SearchBudget); expansionRoom < room {
		room = expansionRoom
	}
	if room < 0 {
		room = 0
	}
	if allocated <= room {
		return allocated
	}
	originals := make([]int, len(ordered))
	for index, request := range ordered {
		originals[index] = request.attemptBudget
	}
	share := room / maxIntValue(1, len(ordered))
	left := room
	for index, request := range ordered {
		budget := originals[index]
		if budget > share {
			budget = share
		}
		request.attemptBudget = budget
		left -= budget
	}
	// The share is a floor: hand the remainder back to the earliest requests
	// that still have room, one attempt at a time.
	for left > 0 {
		progressed := false
		for index, request := range ordered {
			if left == 0 {
				break
			}
			if request.attemptBudget < originals[index] {
				request.attemptBudget++
				left--
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return room - left
}
