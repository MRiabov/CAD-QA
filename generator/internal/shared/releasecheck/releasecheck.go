// Package releasecheck holds the one bound conversion and the three infeasible
// tests that `03a` allocate task quotas, `03d` select release tasks, and `05`
// validate and export release share (TG-19).
//
// A caller that reimplements the arithmetic is a defect: the plan, the
// selection, and the report would disagree about what an impossible bound
// means. The outcome set and what a miss costs stay in
// `05-validate-and-export-release/release-checks.md`; this package owns only
// the counts.
package releasecheck

import (
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// MinimumCount converts a lower-bound share to an integer count. A lower bound
// rounds up, so a count inside the range is also inside it in shares.
func MinimumCount(share float64, denominator int) int {
	return shared.CeilShare(share, denominator)
}

// MaximumCount converts an upper-bound share to an integer count. An upper
// bound rounds down, for the same reason.
func MaximumCount(share float64, denominator int) int {
	return shared.FloorShare(share, denominator)
}

// SingleInfeasible is the third test: an upper bound below the coverage floor.
// Coverage requires one task per supported value and the upper bound forbids
// it, so the upper bound is the part that cannot hold.
func SingleInfeasible(minimumCount, maximumCount int) bool {
	return maximumCount < minimumCount
}

// IntervalInfeasible is the first test: every supported value needs at least
// one task and their counts sum to the denominator, so an interval that no
// assignment satisfies is impossible. It includes the single-value test.
func IntervalInfeasible(supportedValues, minimumCount, maximumCount, denominator int) bool {
	if SingleInfeasible(minimumCount, maximumCount) {
		return true
	}
	if supportedValues < 1 || denominator <= 0 {
		return false
	}
	return supportedValues*maximumCount < denominator ||
		supportedValues*minimumCount > denominator
}

// MixInfeasible is the second test: a per-step or per-split mix whose minimum
// counts sum above the denominator cannot be assigned.
func MixInfeasible(minimumCounts []int, denominator int) bool {
	total := 0
	for _, count := range minimumCounts {
		total += count
	}
	return total > denominator
}

// BoundInfeasible applies the interval test to one resolved pair of bounds. A
// one-sided bound is still tested on its own side: a cap that leaves every
// supported value at most `maximum_count` cannot cover the denominator, and a
// floor that gives every value at least `minimum_count` cannot fit inside it.
// It is the nil-safe form a report row uses.
func BoundInfeasible(minimumCount, maximumCount *int, supportedValues, denominator int) bool {
	if supportedValues < 1 || denominator <= 0 {
		return false
	}
	if minimumCount == nil && maximumCount == nil {
		return false
	}
	if minimumCount != nil && maximumCount != nil && SingleInfeasible(*minimumCount, *maximumCount) {
		return true
	}
	if maximumCount != nil && supportedValues*(*maximumCount) < denominator {
		return true
	}
	return minimumCount != nil && supportedValues*(*minimumCount) > denominator
}
