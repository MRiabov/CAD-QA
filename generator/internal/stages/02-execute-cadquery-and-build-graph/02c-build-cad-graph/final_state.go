package build_cad_graph

import (
	"fmt"
	"slices"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// InvalidFinalStateError reports a program whose final solid state is invalid.
// The shape is the program's own geometry, so 02c rejects the program as a
// corpus defect (EX-32); no graph is assembled from the state.
type InvalidFinalStateError struct {
	StateID     string
	OperationID string
}

// Error implements error.
func (e *InvalidFinalStateError) Error() string {
	return fmt.Sprintf(
		"final state %s from operation %s has isValid() false",
		e.StateID,
		e.OperationID,
	)
}

// orderedStates returns the solid states in operation order. Operation IDs are
// zero-padded ordinals, so their lexical order is the program's execution
// order. The last element is the final state the graph marks final.
func orderedStates(states []iocontracts.RuntimeStateRow) []iocontracts.RuntimeStateRow {
	ordered := slices.Clone(states)
	slices.SortFunc(ordered, func(left, right iocontracts.RuntimeStateRow) int {
		return compareStrings(left.OperationID, right.OperationID)
	})
	return ordered
}

// checkFinalStateValidity rejects a program whose final solid state is invalid.
// Only the final state is checked: P0 tasks bind the final state only (DS-REQ-08),
// and an invalid intermediate state is not a state an answer can name.
func checkFinalStateValidity(states []iocontracts.RuntimeStateRow) error {
	final, ok := finalState(states)
	if !ok {
		return fmt.Errorf("runtime has no solid state")
	}
	if !final.IsValid {
		return &InvalidFinalStateError{
			StateID:     final.StateID,
			OperationID: final.OperationID,
		}
	}
	return nil
}

// finalState returns the last state in operation order. It reports false only
// when the program has no state.
func finalState(states []iocontracts.RuntimeStateRow) (iocontracts.RuntimeStateRow, bool) {
	if len(states) == 0 {
		return iocontracts.RuntimeStateRow{}, false
	}
	ordered := orderedStates(states)
	return ordered[len(ordered)-1], true
}
