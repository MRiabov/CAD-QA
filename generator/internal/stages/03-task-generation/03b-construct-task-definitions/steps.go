package construct_task_definitions

import "github.com/MRiabov/CAD-QA/generator/internal/iocontracts"

// referenceConditionSteps is the number of task reasoning steps one clue
// reference contributes. A condition a clue states is one step; a reference to
// the set an earlier clue left states no new condition, because that clue
// counted it. A named reference set's conditions are counted at its declaration
// and its set clues, which are task clues, so reading the set adds none;
// referenceConditionSteps therefore returns 0 for such a binding once the P1
// named-set contract lands.
func referenceConditionSteps(reference *iocontracts.BindingRef) int {
	if reference == nil {
		return 0
	}
	if reference.ClueID != nil {
		return 0
	}
	return 1
}

// clueStepCount is the number of task reasoning steps one clue contributes: its
// own condition plus the conditions of the reference it names.
func clueStepCount(clue evaluatedClue) int {
	return 1 + referenceConditionSteps(clue.fact.reference)
}

// chainClueStepCount is the number of clue and reference condition steps a
// decided chain contributes. The answer step is added by the caller.
func chainClueStepCount(chain []evaluatedClue) int {
	steps := 0
	for _, clue := range chain {
		steps += clueStepCount(clue)
	}
	return steps
}

// clueStepBounds returns the clue-count range a target clue-step count admits.
// In the P0 vocabulary each clue contributes one step plus at most one inline
// reference condition, so s clue steps need between ceil(s/2) and s clues; the
// upper bound is also the graph's necessary-clue bound of task-structure.md
// section 2.2. The caller handles s == 0 as the direct-binding case.
func clueStepBounds(projected *projection, clueSteps int) (maxClues, minClues int, ok bool) {
	if clueSteps < 1 {
		return 0, 0, false
	}
	maxClues = clueSteps
	if bound := maximumClueSteps(projected); maxClues > bound {
		maxClues = bound
	}
	minClues = (clueSteps + 1) / 2
	return maxClues, minClues, minClues <= maxClues
}

// maximumClueStepCount is the longest clue and reference condition chain the
// projection can support: every one of its m - 1 necessary clues may carry one
// inline reference condition.
func maximumClueStepCount(projected *projection) int {
	return 2 * maximumClueSteps(projected)
}

// maximumTaskSteps is the census's upper bound on task reasoning step count for
// one projection: the longest clue and reference condition chain plus the
// answer step, floored at 1 so a census bound is never zero.
func maximumTaskSteps(projected *projection) int {
	steps := maximumClueStepCount(projected) + answerStepCount(projected.meaning)
	if steps < 1 {
		return 1
	}
	return steps
}
