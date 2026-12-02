package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestTaskReasoningStepsCountConditions pins each row of the accounting table in
// task-structure.md section 2.2: a clue step is one condition, an inline
// reference is one more condition, and an earlier-clue reference states no new
// condition because that clue already counted it.
func TestTaskReasoningStepsCountConditions(t *testing.T) {
	earlier := "clue-1"
	filtered := &iocontracts.BindingRef{ValueKind: "filtered"}
	fromEarlier := &iocontracts.BindingRef{
		ValueKind: "selected_in_earlier_clue",
		ClueID:    &earlier,
	}
	cases := []struct {
		name      string
		chain     []evaluatedClue
		answer    int
		wantSteps int
	}{
		{
			name:      "no clue and one answer step",
			answer:    1,
			wantSteps: 1,
		},
		{
			name:      "one property clue and one answer step",
			chain:     []evaluatedClue{{}},
			answer:    1,
			wantSteps: 2,
		},
		{
			name:      "one relation clue with a filtered reference and one answer step",
			chain:     []evaluatedClue{{fact: factSpec{reference: filtered}}},
			answer:    1,
			wantSteps: 3,
		},
		{
			name: "three clues where the last reads an earlier clue's set",
			chain: []evaluatedClue{
				{},
				{},
				{fact: factSpec{reference: fromEarlier}},
			},
			answer:    1,
			wantSteps: 4,
		},
		{
			name: "one target clue reading a two-condition named set and one answer step",
			chain: []evaluatedClue{{fact: factSpec{
				reference: filtered,
				namedSet:  &namedSetSpec{label: "R1", clues: []namedSetClue{{}}},
			}}},
			answer:    1,
			wantSteps: 4,
		},
		{
			name: "one target clue reading a three-condition named set and one answer step",
			chain: []evaluatedClue{{fact: factSpec{
				reference: filtered,
				namedSet:  &namedSetSpec{label: "R1", clues: []namedSetClue{{}, {}}},
			}}},
			answer:    1,
			wantSteps: 5,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			steps := chainClueStepCount(testCase.chain) + testCase.answer
			if steps != testCase.wantSteps {
				t.Fatalf("task reasoning steps = %d, want %d", steps, testCase.wantSteps)
			}
		})
	}
}

func TestReferenceConditionSteps(t *testing.T) {
	earlier := "clue-1"
	cases := []struct {
		name      string
		reference *iocontracts.BindingRef
		want      int
	}{
		{name: "no reference", reference: nil, want: 0},
		{name: "filtered reference", reference: &iocontracts.BindingRef{ValueKind: "filtered"}, want: 1},
		{name: "earlier clue reference", reference: &iocontracts.BindingRef{ValueKind: "selected_in_earlier_clue", ClueID: &earlier}, want: 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := referenceConditionSteps(testCase.reference); got != testCase.want {
				t.Fatalf("reference condition steps = %d, want %d", got, testCase.want)
			}
		})
	}
}

// TestClueStepCapacityFollowsTheTargetCategory pins that the named-set step
// allowance is only granted to a category that can read a set: a face, edge, or
// vertex cell advertises the set capacity, while a solid state or operation cell
// keeps the inline-reference bound.
func TestClueStepCapacityFollowsTheTargetCategory(t *testing.T) {
	face := &projection{category: iocontracts.TargetFace}
	solid := &projection{category: iocontracts.TargetSolidState}
	if got, want := maxClueStepCapacity(face, 2), 8; got != want {
		t.Fatalf("face capacity for two clues = %d, want %d", got, want)
	}
	if got, want := maxClueStepCapacity(solid, 2), 4; got != want {
		t.Fatalf("solid-state capacity for two clues = %d, want %d", got, want)
	}
	if got, want := minimumCluesForSteps(face, 8), 2; got != want {
		t.Fatalf("face clues for eight steps = %d, want %d", got, want)
	}
	if got, want := minimumCluesForSteps(solid, 8), 4; got != want {
		t.Fatalf("solid-state clues for eight steps = %d, want %d", got, want)
	}
}
