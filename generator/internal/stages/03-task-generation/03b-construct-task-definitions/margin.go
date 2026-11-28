package construct_task_definitions

import (
	"math"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// clearCaseRange is the two-range decision boundary of one predicate operand
// (a-construction.md#clear-case-margin):
//
//	tolerance = geometric_tolerance * d
//	margin    = 100 * tolerance
//
// `d` is the size of the entity the predicate is about, read from the graph.
type clearCaseRange struct {
	Tolerance float64
	Margin    float64
}

// clearCaseRangeFor returns the tolerance and margin ranges of one operand size.
func clearCaseRangeFor(geometricTolerance, size float64) clearCaseRange {
	tolerance := geometricTolerance * size
	return clearCaseRange{Tolerance: tolerance, Margin: 100 * tolerance}
}

// zeroToleranceDecision is the three-way result of a zero-tolerance predicate.
type zeroToleranceDecision string

const (
	zeroDecidedTrue  zeroToleranceDecision = "true"
	zeroDecidedFalse zeroToleranceDecision = "false"
	zeroUndecided    zeroToleranceDecision = "undecided"
)

// decideZeroTolerance decides a predicate whose true case is "operand is zero".
// Kernel noise inside `tolerance` stays true, a value at or beyond `margin` is
// false, and a value between the ranges is undecided and fails predicate_margin.
func decideZeroTolerance(operand float64, ranges clearCaseRange) zeroToleranceDecision {
	distance := math.Abs(operand)
	switch {
	case distance <= ranges.Tolerance:
		return zeroDecidedTrue
	case distance >= ranges.Margin:
		return zeroDecidedFalse
	default:
		return zeroUndecided
	}
}

// thresholdDistance is the smallest absolute distance between a stated
// threshold and the candidate values it separates.
func thresholdDistance(threshold float64, values []float64) (float64, bool) {
	distance := math.Inf(1)
	for _, value := range values {
		if candidate := math.Abs(value - threshold); candidate < distance {
			distance = candidate
		}
	}
	if math.IsInf(distance, 1) {
		return 0, false
	}
	return distance, true
}

// thresholdDecided reports whether a threshold clue is decided: the threshold
// must be at least the clear-case margin from every candidate value it
// separates.
func thresholdDecided(threshold float64, values []float64, ranges clearCaseRange) (bool, float64) {
	distance, ok := thresholdDistance(threshold, values)
	if !ok {
		return false, 0
	}
	return distance >= ranges.Margin, distance
}

// recordedProbeMargin returns the margin a point probe was tested against. A
// membership answer reads this recorded value instead of re-deriving it.
func recordedProbeMargin(probe *iocontracts.AnswerPointProbe) (string, bool) {
	if probe == nil || probe.Margin == "" {
		return "", false
	}
	return probe.Margin, true
}
