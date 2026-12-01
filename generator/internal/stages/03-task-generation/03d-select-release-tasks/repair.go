package select_release_tasks

import (
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// swapPlan is one accepted one-for-one repair.
type swapPlan struct {
	// remove and add are candidate positions. The swap keeps the split task
	// count because both definitions are in the same split.
	remove int
	add    int
	// improvement is how many soft-violation counts the swap removes.
	improvement int
	// hash is the stable hash of the added task id, the repair's tie-break.
	hash string
}

// repair runs the bounded one-for-one swap after the passes. A swap is accepted
// only when it lowers the soft clue-row violation, does not make any row fall
// below its minimum, keeps every hard-row maximum, and keeps the split task
// count. It takes the largest improvement, tie-broken by the stable hash, until
// no improving swap exists or `release.repair_swaps` swaps have run.
func (s *state) repair() int {
	limit := s.input.Balance.Release.RepairSwaps
	if limit <= 0 {
		return 0
	}
	swaps := 0
	for swaps < limit {
		plan, ok := s.bestSwap()
		if !ok {
			break
		}
		s.applySwap(plan)
		swaps++
	}
	return swaps
}

// bestSwap returns the largest improving swap, tie-broken by hash.
func (s *state) bestSwap() (swapPlan, bool) {
	removeSet := make([]int, 0, len(s.candidates))
	for position := range s.candidates {
		if s.selected[position] && s.overfillsSoftRow(position) {
			removeSet = append(removeSet, position)
		}
	}
	if len(removeSet) == 0 {
		return swapPlan{}, false
	}
	// Candidates are hash-ordered, so each split's add list is in tie-break
	// order and an equal improvement keeps the earliest one.
	addBySplit := map[iocontracts.Split][]int{}
	for position := range s.candidates {
		if s.selected[position] {
			continue
		}
		entry := s.candidates[position]
		if s.identityCount[entry.Identity] > 0 {
			continue
		}
		addBySplit[entry.Definition.Split] = append(addBySplit[entry.Definition.Split], position)
	}
	best := swapPlan{improvement: 0}
	for _, remove := range removeSet {
		for _, add := range addBySplit[s.candidates[remove].Definition.Split] {
			improvement, ok := s.swapGain(remove, add)
			if !ok || improvement <= 0 {
				continue
			}
			hash := s.candidates[add].Hash
			if improvement > best.improvement || (improvement == best.improvement && hash < best.hash) {
				best = swapPlan{remove: remove, add: add, improvement: improvement, hash: hash}
			}
		}
	}
	return best, best.improvement > 0
}

// overfillsSoftRow reports whether a selected candidate contributes to a soft
// row above its maximum.
func (s *state) overfillsSoftRow(position int) bool {
	for _, contribution := range s.candidates[position].Contributions {
		row := s.rows[contribution.Row]
		if row.Rule == rowSoft && row.Maximum > 0 && s.counts[contribution.Row] > row.Maximum {
			return true
		}
	}
	return false
}

// swapGain returns how many soft-violation counts one swap removes and whether
// it is admissible. An inadmissible swap lowers no violation: it would break a
// minimum or a hard maximum.
func (s *state) swapGain(remove, add int) (int, bool) {
	deltas := map[int]int{}
	for _, contribution := range s.candidates[remove].Contributions {
		deltas[contribution.Row] -= contribution.Count
	}
	for _, contribution := range s.candidates[add].Contributions {
		deltas[contribution.Row] += contribution.Count
	}
	rows := make([]int, 0, len(deltas))
	for position := range deltas {
		rows = append(rows, position)
	}
	sort.Ints(rows)
	improvement := 0
	for _, position := range rows {
		row := s.rows[position]
		before := s.counts[position]
		after := before + deltas[position]
		if after < row.Minimum {
			return 0, false
		}
		if row.Rule == rowHard && row.Maximum > 0 && after > row.Maximum {
			return 0, false
		}
		if row.Rule == rowSoft {
			improvement += row.softViolation(before) - row.softViolation(after)
		}
	}
	return improvement, true
}

// applySwap replaces one selected candidate with one unselected candidate. It
// keeps every count the outcomes read consistent.
func (s *state) applySwap(plan swapPlan) {
	removed := s.candidates[plan.remove]
	added := s.candidates[plan.add]
	s.selected[plan.remove] = false
	s.selected[plan.add] = true
	for index, position := range s.order {
		if position == plan.remove {
			s.order[index] = plan.add
			break
		}
	}
	s.identityCount[removed.Identity]--
	s.identityCount[added.Identity]++
	s.programCount[removed.Definition.ProgramID]--
	s.programCount[added.Definition.ProgramID]++
	if s.programCount[removed.Definition.ProgramID] <= 0 {
		delete(s.programCount, removed.Definition.ProgramID)
		delete(s.programsInSet, removed.Definition.ProgramID)
	}
	if _, present := s.programsInSet[added.Definition.ProgramID]; !present {
		s.programsInSet[added.Definition.ProgramID] = struct{}{}
	}
	for _, contribution := range removed.Contributions {
		s.counts[contribution.Row] -= contribution.Count
	}
	for _, contribution := range added.Contributions {
		s.counts[contribution.Row] += contribution.Count
	}
	s.dirtyAll()
}
