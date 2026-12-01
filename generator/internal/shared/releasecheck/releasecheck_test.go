package releasecheck

import "testing"

func intPointer(value int) *int { return &value }

// TestIntervalInfeasible pins the three ways the coverage floor makes an
// interval bound impossible (release-checks.md#when-a-bound-is-infeasible).
func TestIntervalInfeasible(t *testing.T) {
	cases := []struct {
		name           string
		supported      int
		minimum        int
		maximum        int
		denominator    int
		wantInfeasible bool
	}{
		{"feasible", 3, 1, 4, 10, false},
		{"single value max below min", 1, 2, 1, 10, true},
		{"every value needs two but the cap forbids", 3, 2, 1, 10, true},
		{"minimums exceed the denominator", 4, 3, 3, 10, true},
		{"maximums cannot cover every value", 6, 1, 1, 10, true},
		{"no supported value", 0, 1, 0, 10, true},
		{"zero denominator with feasible bounds", 1, 0, 1, 0, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := IntervalInfeasible(testCase.supported, testCase.minimum, testCase.maximum, testCase.denominator)
			if got != testCase.wantInfeasible {
				t.Fatalf("IntervalInfeasible(%d, %d, %d, %d) = %v, want %v",
					testCase.supported, testCase.minimum, testCase.maximum, testCase.denominator,
					got, testCase.wantInfeasible)
			}
		})
	}
}

func TestMixInfeasible(t *testing.T) {
	if MixInfeasible([]int{1, 1, 1}, 3) {
		t.Fatal("a mix that exactly fills the denominator is feasible")
	}
	if !MixInfeasible([]int{2, 2}, 3) {
		t.Fatal("a mix whose minimums sum above the denominator is infeasible")
	}
	if MixInfeasible(nil, 0) {
		t.Fatal("an empty mix at a zero denominator is not infeasible")
	}
}

// TestBoundInfeasibleTestsEachSide pins the first infeasibility test for a
// one-sided bound: a cap that leaves every supported value at most
// `maximum_count` cannot cover the denominator, and a floor that gives every
// value at least `minimum_count` cannot fit inside it. The clue type cap is the
// live case: three clue types capped at 25% each can cover only 75%.
func TestBoundInfeasibleTestsEachSide(t *testing.T) {
	if BoundInfeasible(nil, intPointer(4), 3, 10) {
		t.Fatal("three values capped at four can cover ten tasks")
	}
	if !BoundInfeasible(nil, intPointer(1), 3, 10) {
		t.Fatal("three values capped at one cannot cover ten tasks")
	}
	if BoundInfeasible(intPointer(3), intPointer(4), 3, 10) {
		t.Fatal("three values between three and four can cover ten tasks")
	}
	if !BoundInfeasible(intPointer(4), nil, 3, 10) {
		t.Fatal("three values at four each cannot fit inside ten tasks")
	}
	if !BoundInfeasible(intPointer(2), intPointer(1), 3, 10) {
		t.Fatal("a cap below its floor is infeasible")
	}
	if BoundInfeasible(nil, nil, 3, 10) {
		t.Fatal("no bound is not infeasible")
	}
	if !BoundInfeasible(nil, MaximumCountPointer(0.25, 100), 3, 100) {
		t.Fatal("three clue types capped at 25% cannot cover the clues")
	}
}

func MaximumCountPointer(share float64, denominator int) *int {
	count := MaximumCount(share, denominator)
	return &count
}

// TestBoundConversionMatchesTheSharedRule pins the rounding direction the plan
// and the report share, so a count inside the range is inside it in shares too.
func TestBoundConversionMatchesTheSharedRule(t *testing.T) {
	if got := MinimumCount(0.05, 10000); got != 500 {
		t.Fatalf("MinimumCount(0.05, 10000) = %d, want 500", got)
	}
	if got := MaximumCount(0.25, 10000); got != 2500 {
		t.Fatalf("MaximumCount(0.25, 10000) = %d, want 2500", got)
	}
	if got := MinimumCount(0.0, 3); got != 0 {
		t.Fatalf("MinimumCount(0, 3) = %d, want 0", got)
	}
	if got := MaximumCount(0.25, 3); got != 0 {
		t.Fatalf("MaximumCount(0.25, 3) = %d, want 0", got)
	}
}
