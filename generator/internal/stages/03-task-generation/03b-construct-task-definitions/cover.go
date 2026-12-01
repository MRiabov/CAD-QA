package construct_task_definitions

import (
	"sort"
)

// chainSearch is one bounded search for a chain of exactly `length` facts that
// leaves only the witness's answer group (TG-10, TG-13). "Exactly" is the
// contract: every clue must narrow and be necessary, so a chain that covers the
// wrong answers with fewer clues is a different, shorter task, and a longer one
// would need a redundant clue.
type chainSearch struct {
	witness       int
	length        int
	possible      mask
	projection    *projection
	answerGroup   mask
	expansions    int
	maxExpansions int
	exhausted     bool
	answerStep    int
	wanted        map[int]bool
	harvests      map[int][]evaluatedClue
	order         []evaluatedClue
	chosen        []evaluatedClue
}

// searchChain returns a chain of exactly `length` facts that excludes every row
// outside the witness's answer group. The returned chain is in search order;
// the caller reorders it canonically. exhausted reports that a cost constant
// stopped the search before it proved that no chain exists. expansions is the
// number of set intersections the search evaluated, so the cost measurement can
// record the observed `max_cover_expansions`.
func searchChain(possible, answerGroup mask, facts []evaluatedClue, projection *projection, witness, length, maxExpansions int) ([]evaluatedClue, bool, int) {
	target, _, exhausted, expansions := searchChainWithHarvest(
		possible, answerGroup, facts, projection, witness, length, maxExpansions, 0, nil,
	)
	return target, exhausted, expansions
}

// searchChainWithHarvest is searchChain plus demand-gated first-cover harvests.
// A branch that covers before the target is a dead end for the target, so it
// may fill a shorter step row without reducing the target row.
func searchChainWithHarvest(possible, answerGroup mask, facts []evaluatedClue, projection *projection, witness, length, maxExpansions, answerStep int, wanted map[int]bool) ([]evaluatedClue, map[int][]evaluatedClue, bool, int) {
	if length < 1 {
		return nil, nil, false, 0
	}
	ordered := make([]evaluatedClue, len(facts))
	copy(ordered, facts)
	// Broad-to-narrow search order: the widest extension first, so the broadest
	// discriminating clue is preferred and the tie-break is the stable hash.
	sort.SliceStable(ordered, func(left, right int) bool {
		leftCount := ordered[left].extension.count()
		rightCount := ordered[right].extension.count()
		if leftCount != rightCount {
			return leftCount > rightCount
		}
		return ordered[left].hash < ordered[right].hash
	})
	search := &chainSearch{
		witness:       witness,
		length:        length,
		possible:      possible,
		projection:    projection,
		answerGroup:   answerGroup,
		maxExpansions: maxExpansions,
		answerStep:    answerStep,
		wanted:        wanted,
		harvests:      map[int][]evaluatedClue{},
		order:         ordered,
		chosen:        make([]evaluatedClue, 0, length),
	}
	used := make([]bool, len(ordered))
	if search.descend(possible, used) {
		result := make([]evaluatedClue, len(search.chosen))
		copy(result, search.chosen)
		return result, search.harvests, false, search.expansions
	}
	return nil, search.harvests, search.exhausted, search.expansions
}

// cluesNecessary decides the clue_necessary rule over the chosen chain: removing
// a clue must leave at least two distinct answers, or change the answer
// (DS-REQ-34, TG-1). Enforcing it here keeps the search from returning a padded
// chain that the validity gate would only reject afterwards.
func (s *chainSearch) cluesNecessary(final mask) bool {
	gold := s.projection.rows[s.witness].text
	for skipped := range s.chosen {
		remaining := s.possible.clone()
		for index, clue := range s.chosen {
			if index != skipped {
				remaining = remaining.with(clue.extension)
			}
		}
		s.expansions++
		if s.maxExpansions > 0 && s.expansions > s.maxExpansions {
			s.exhausted = true
			return false
		}
		distinct := s.projection.distinctAnswers(remaining)
		if distinct >= 2 {
			continue
		}
		if distinct == 1 {
			indices := remaining.indices()
			if len(indices) > 0 && s.projection.rows[indices[0]].text != gold {
				continue
			}
		}
		return false
	}
	return true
}

// harvest records one first-cover chain for a shorter step only when the
// scheduler said that row still has demand. The row is separate from the
// target; the target search continues on other branches.
func (s *chainSearch) harvest(current mask, depth int) {
	if len(s.wanted) == 0 {
		return
	}
	step := depth + s.answerStep
	if !s.wanted[step] {
		return
	}
	if _, ok := s.harvests[step]; ok {
		return
	}
	if !s.cluesNecessary(current) {
		return
	}
	chain := make([]evaluatedClue, len(s.chosen))
	copy(chain, s.chosen)
	s.harvests[step] = chain
}

// descend searches one depth level. It stops at the first completed chain, so
// the result is deterministic for a fixed fact order.
func (s *chainSearch) descend(current mask, used []bool) bool {
	if s.exhausted {
		return false
	}
	depth := len(s.chosen)
	if depth == s.length {
		// Candidates outside the witness's answer group must all be excluded;
		// candidates that remain and share the answer are the answer-equivalent
		// set (DS-REQ-15).
		if !s.answerGroup.covers(current) {
			return false
		}
		return s.cluesNecessary(current)
	}
	if s.answerGroup.covers(current) {
		s.harvest(current, depth)
		return false
	}
	remaining := s.length - depth
	for index, fact := range s.order {
		if used[index] {
			continue
		}
		next := current.with(fact.extension)
		if next.equal(current) || !next.has(s.witness) {
			continue
		}
		// Every remaining clue must remove at least one candidate, so the
		// surviving set must be able to shrink one more time per clue. A set
		// that already covers the answer group is the exception: descend once to
		// harvest the first cover, then prune it as a target dead end.
		if next.count()-1 < remaining-1 && !s.answerGroup.covers(next) {
			continue
		}
		s.expansions++
		if s.maxExpansions > 0 && s.expansions > s.maxExpansions {
			s.exhausted = true
			return false
		}
		used[index] = true
		s.chosen = append(s.chosen, fact)
		if s.descend(next, used) {
			return true
		}
		s.chosen = s.chosen[:len(s.chosen)-1]
		used[index] = false
	}
	return false
}
