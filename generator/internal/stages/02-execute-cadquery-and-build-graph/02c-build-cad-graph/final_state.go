package build_cad_graph

import (
	"fmt"
	"slices"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// degenerateVolumeTolerance is the absolute residue at or below which a final
// solid has no three-dimensional interior. It matches the residue the builder
// already uses for a volume-neutral effect; a zero-volume body and its rounding
// noise are far below it.
const degenerateVolumeTolerance = 1e-9

// degenerateExtentTolerance is the absolute residue at or below which a
// bounding-box extent has no length on that axis. It is the same millimetre
// residue as the volume tolerance, in a different unit.
const degenerateExtentTolerance = 1e-9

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

// DegenerateFinalStateError reports a program whose final solid state has no
// three-dimensional interior: its volume is at or below the absolute volume
// tolerance, or one bounding-box extent is at or below the absolute extent
// tolerance. The shape is the program's own geometry, so 02c rejects the
// program as a corpus defect (EX-34); no graph is assembled from the state.
type DegenerateFinalStateError struct {
	StateID     string
	OperationID string
	Volume      float64
	BBoxMin     iocontracts.Point3D
	BBoxMax     iocontracts.Point3D
}

// Error implements error.
func (e *DegenerateFinalStateError) Error() string {
	return fmt.Sprintf(
		"final state %s from operation %s is degenerate: volume %g, bbox min %v max %v",
		e.StateID,
		e.OperationID,
		e.Volume,
		e.BBoxMin,
		e.BBoxMax,
	)
}

// checkFinalStateDegeneracy rejects a program whose final solid state has no
// three-dimensional interior. Only the final state is checked: P0 tasks bind
// the final state only (DS-REQ-08), so an intermediate degenerate state is not
// a task target. The check runs after validity, so a final state that is both
// invalid and degenerate is invalid_final_state.
func checkFinalStateDegeneracy(states []iocontracts.RuntimeStateRow) error {
	final, ok := finalState(states)
	if !ok {
		return fmt.Errorf("runtime has no solid state")
	}
	extents := [3]float64{
		final.BBoxMax.X - final.BBoxMin.X,
		final.BBoxMax.Y - final.BBoxMin.Y,
		final.BBoxMax.Z - final.BBoxMin.Z,
	}
	degenerate := &DegenerateFinalStateError{
		StateID:     final.StateID,
		OperationID: final.OperationID,
		Volume:      final.Volume,
		BBoxMin:     final.BBoxMin,
		BBoxMax:     final.BBoxMax,
	}
	if final.Volume <= degenerateVolumeTolerance {
		return degenerate
	}
	for _, extent := range extents {
		if extent <= degenerateExtentTolerance {
			return degenerate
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
