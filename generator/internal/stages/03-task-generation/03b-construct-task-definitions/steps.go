package construct_task_definitions

import "github.com/MRiabov/CAD-QA/generator/internal/iocontracts"

// referenceConditionSteps is the number of task reasoning steps one inline clue
// reference contributes. A condition a clue states is one step; a reference to
// the set an earlier clue left states no new condition, because that clue
// counted it. A named reference set is counted by factSpec.clueReferenceSteps,
// because its declaration and set clues contribute c steps rather than one.
func referenceConditionSteps(reference *iocontracts.BindingRef) int {
	if reference == nil {
		return 0
	}
	if reference.Aggregation != nil {
		// The reduction is its own condition even when its base set is an
		// earlier clue's set: "the largest of the faces from clue 1" states the
		// extreme, and the base clue counted only the base condition.
		return 1
	}
	if reference.ClueID != nil {
		return 0
	}
	return 1
}

// clueStepCount is the number of task reasoning steps one clue contributes: its
// own condition plus the conditions of the reference it names.
func clueStepCount(clue evaluatedClue) int {
	return 1 + clue.fact.clueReferenceSteps()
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
// A clue contributes one step plus its reference conditions. In the P0
// vocabulary an inline reference contributes one, so s clue steps need between
// ceil(s/2) and s clues; a named reference set contributes c steps and lowers
// the minimum. The upper bound is also the graph's necessary-clue bound of
// task-structure.md section 2.2. The caller handles s == 0 as the direct-binding
// case.
func clueStepBounds(projected *projection, clueSteps int) (maxClues, minClues int, ok bool) {
	if clueSteps < 1 {
		return 0, 0, false
	}
	maxClues = clueSteps
	if bound := maximumClueSteps(projected); maxClues > bound {
		maxClues = bound
	}
	minClues = minimumCluesForSteps(projected, clueSteps)
	return maxClues, minClues, minClues <= maxClues
}

// maxClueStepCapacity is the most clue steps k clues can state. Each clue
// states one condition and may carry one inline reference condition; when the
// target category can read a named set, up to maxNamedSetDeclarations clues may
// read one instead, whose declaration and up to maxNamedSetClues set clues
// replace that inline reference, so each reader adds maxNamedSetClues steps.
// The bound does not count the aggregated read's extra reduction step; that is
// a coverage gap, not a false bound (UF-16).
func maxClueStepCapacity(projected *projection, clues int) int {
	if clues < 0 {
		return 0
	}
	steps := 2 * clues
	if projected == nil || len(namedSetCategories(projected.category)) == 0 {
		return steps
	}
	readers := maxNamedSetDeclarations
	if clues < readers {
		readers = clues
	}
	return steps + readers*maxNamedSetClues
}

// minimumCluesForSteps is the fewest clues that can state a given number of
// clue and reference condition steps. The caller handles 0 steps separately.
func minimumCluesForSteps(projected *projection, clueSteps int) int {
	for clues := 1; clues <= clueSteps; clues++ {
		if maxClueStepCapacity(projected, clues) >= clueSteps {
			return clues
		}
	}
	return clueSteps
}

// maximumClueStepCount is the longest clue and reference condition chain the
// projection can support, at the implemented vocabulary's most capable form.
func maximumClueStepCount(projected *projection) int {
	return maxClueStepCapacity(projected, maximumClueSteps(projected))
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
