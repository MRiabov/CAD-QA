package construct_task_definitions

import (
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// chainSearch is one bounded search for a chain of exactly `clues` clues whose
// reference conditions total `referenceSteps` and that leaves only the witness's
// answer group (TG-10, TG-13). "Exactly" is the contract: every clue must
// narrow and be necessary, so a chain that covers the wrong answers with fewer
// clue steps is a different, shorter task, and a chain with more steps would
// need a redundant clue.
type chainSearch struct {
	witness        int
	clues          int
	referenceSteps int
	references     int
	maxReference   int
	possible       mask
	projection     *projection
	answerGroup    mask
	expansions     int
	maxExpansions  int
	exhausted      bool
	answerStep     int
	wanted         map[int]bool
	harvests       map[int][]evaluatedClue
	order          []evaluatedClue
	chosen         []evaluatedClue
}

// searchChain returns a chain whose clue and reference condition steps total
// `clueSteps` and that excludes every row outside the witness's answer group.
// The returned chain is in search order; the caller reorders it canonically.
// exhausted reports that a cost constant stopped the search before it proved
// that no chain exists. expansions is the number of set intersections the
// search evaluated, so the cost measurement can record the observed
// `max_cover_expansions`.
func searchChain(possible, answerGroup mask, facts []evaluatedClue, projection *projection, witness, clueSteps, maxExpansions int) ([]evaluatedClue, bool, int) {
	target, _, exhausted, expansions := searchChainWithHarvest(
		possible, answerGroup, facts, projection, witness, clueSteps, maxExpansions, 0, nil, nil,
	)
	return target, exhausted, expansions
}

// searchChainWithHarvest is searchChain plus demand-gated first-cover harvests.
// A branch that covers before the target is a dead end for the target, so it
// may fill a shorter step row without reducing the target row.
//
// The target is a number of clue and reference condition steps. The search
// tries clue counts from the largest the bound allows down to the smallest that
// can still reach the target with one reference condition per clue, and within
// one clue count it requires exactly the missing number of reference-carrying
// clues. The expansion budget is shared across the attempts.
func searchChainWithHarvest(possible, answerGroup mask, facts []evaluatedClue, projection *projection, witness, clueSteps, maxExpansions, answerStep int, wanted map[int]bool, preferredOperations []iocontracts.ClueOperation) ([]evaluatedClue, map[int][]evaluatedClue, bool, int) {
	maxClues, minClues, ok := clueStepBounds(projection, clueSteps)
	if !ok {
		return nil, nil, false, 0
	}
	ordered := make([]evaluatedClue, len(facts))
	copy(ordered, facts)
	// Broad-to-narrow search order, with the policy's operation preference
	// first: a fact whose operation the policy names earlier is tried before a
	// fact whose operation is later or unnamed. Within one operation the widest
	// extension still comes first and the tie-break is the stable hash, so the
	// preference reorders the vocabulary without filtering it
	// (d-fill-scheduler.md#request-shape).
	rank := operationRanks(preferredOperations)
	rankOf := func(fact evaluatedClue) int {
		if position, ok := rank[fact.fact.operation]; ok {
			return position
		}
		return len(preferredOperations)
	}
	sort.SliceStable(ordered, func(left, right int) bool {
		leftRank := rankOf(ordered[left])
		rightRank := rankOf(ordered[right])
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		leftCount := ordered[left].extension.count()
		rightCount := ordered[right].extension.count()
		if leftCount != rightCount {
			return leftCount > rightCount
		}
		return ordered[left].hash < ordered[right].hash
	})
	harvests := map[int][]evaluatedClue{}
	expansions := 0
	maxReference := 1
	for _, fact := range ordered {
		if steps := fact.fact.clueReferenceSteps(); steps > maxReference {
			maxReference = steps
		}
	}
	for clues := maxClues; clues >= minClues; clues-- {
		search := &chainSearch{
			witness:        witness,
			clues:          clues,
			referenceSteps: clueSteps - clues,
			maxReference:   maxReference,
			possible:       possible,
			projection:     projection,
			answerGroup:    answerGroup,
			expansions:     expansions,
			maxExpansions:  maxExpansions,
			answerStep:     answerStep,
			wanted:         wanted,
			harvests:       harvests,
			order:          ordered,
			chosen:         make([]evaluatedClue, 0, clues),
		}
		used := make([]bool, len(ordered))
		if search.descend(possible, used) {
			result := make([]evaluatedClue, len(search.chosen))
			copy(result, search.chosen)
			return result, search.harvests, false, search.expansions
		}
		expansions = search.expansions
		if search.exhausted {
			return nil, harvests, true, expansions
		}
	}
	return nil, harvests, false, expansions
}

// operationRanks maps each preferred operation to its policy position.
func operationRanks(preferred []iocontracts.ClueOperation) map[iocontracts.ClueOperation]int {
	ranks := make(map[iocontracts.ClueOperation]int, len(preferred))
	for index, operation := range preferred {
		if _, seen := ranks[operation]; !seen {
			ranks[operation] = index
		}
	}
	return ranks
}

// cluesNecessary decides the clue_necessary rule over the chosen chain: removing
// a clue must leave at least two distinct answers, or change the answer
// (DS-REQ-34, TG-1). Enforcing it here keeps the search from returning a padded
// chain that the validity gate would only reject afterwards.
func (s *chainSearch) cluesNecessary(final mask) bool {
	rankAware := s.projection.meaning == iocontracts.AnswerRank && s.projection.rankAware
	gold := s.projection.rows[s.witness].text
	if rankAware {
		var ok bool
		gold, ok = s.projection.answerTextForChain(s.witness, s.possible, s.chosen)
		if !ok {
			return false
		}
	}
	for skipped := range s.chosen {
		reduced := make([]evaluatedClue, 0, len(s.chosen)-1)
		for index, clue := range s.chosen {
			if index != skipped {
				reduced = append(reduced, clue)
			}
		}
		remaining := applyClues(s.possible, reduced)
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
			if len(indices) == 0 {
				continue
			}
			if rankAware {
				if indices[0] != s.witness {
					continue
				}
				answer, ok := s.projection.answerTextForChain(s.witness, s.possible, reduced)
				if !ok || answer != gold {
					continue
				}
			} else if s.projection.rows[indices[0]].text != gold {
				continue
			}
		}
		return false
	}
	return true
}

// stepCount is the task reasoning step count of the chosen chain before the
// answer step is added for a harvest comparison.
func (s *chainSearch) stepCount() int {
	return len(s.chosen) + s.references + s.answerStep
}

// usesNamedSet reports whether the chosen chain already reads one set. A chain
// may bind several independent sets; this implementation constructs one reader
// per set.
func (s *chainSearch) usesNamedSet(label string) bool {
	for _, clue := range s.chosen {
		if clue.fact.namedSet != nil && clue.fact.namedSet.label == label {
			return true
		}
	}
	return false
}

// harvest records one first-cover chain for a shorter step only when the
// scheduler said that row still has demand. The row is separate from the
// target; the target search continues on other branches.
func (s *chainSearch) harvest(current mask) {
	if len(s.wanted) == 0 {
		return
	}
	step := s.stepCount()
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
	if depth == s.clues {
		if s.references != s.referenceSteps {
			return false
		}
		// Candidates outside the witness's answer group must all be excluded;
		// candidates that remain and share the answer are the answer-equivalent
		// set (DS-REQ-15).
		if !s.answerGroup.covers(current) {
			return false
		}
		return s.cluesNecessary(current)
	}
	if s.answerGroup.covers(current) {
		s.harvest(current)
		return false
	}
	remaining := s.clues - depth
	for index, fact := range s.order {
		if used[index] {
			continue
		}
		if fact.fact.namedSet != nil && s.usesNamedSet(fact.fact.namedSet.label) {
			// One reader per declared set: a second read adds no set condition
			// and would double-count or badly account the set's steps.
			continue
		}
		reference := fact.fact.clueReferenceSteps()
		if s.references+reference > s.referenceSteps {
			continue
		}
		if s.references+reference+(remaining-1)*s.maxReference < s.referenceSteps {
			continue
		}
		next := current.with(fact.apply(current))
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
		s.references += reference
		if s.descend(next, used) {
			return true
		}
		s.references -= reference
		s.chosen = s.chosen[:len(s.chosen)-1]
		used[index] = false
	}
	return false
}
