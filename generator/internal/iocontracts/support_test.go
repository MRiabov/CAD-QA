package iocontracts

import "testing"

func TestSupportStepCountsAreTheConfiguredSet(t *testing.T) {
	steps, err := SupportStepCounts([]int{20, 1, 15, 15})
	if err != nil {
		t.Fatalf("support step counts: %v", err)
	}
	want := []int{1, 15, 20}
	if len(steps) != len(want) {
		t.Fatalf("steps = %v, want %v", steps, want)
	}
	for index := range want {
		if steps[index] != want[index] {
			t.Fatalf("steps = %v, want %v", steps, want)
		}
	}
}

func TestSupportVocabularyIsDeclaredForEveryScope(t *testing.T) {
	for _, scope := range []ImplementationScope{ScopeP0, ScopeP1, ScopeP2} {
		if _, err := SupportVocabulary(scope); err != nil {
			t.Fatalf("%s vocabulary: %v", scope, err)
		}
	}
}
