package build_cad_graph

import (
	"errors"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestFinalStateRejectsAnInvalidLastState(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "state:op:000001", OperationID: "op:000001", IsValid: false},
		{StateID: "state:op:000002", OperationID: "op:000002", IsValid: true},
		{StateID: "state:op:000003", OperationID: "op:000003", IsValid: false},
	}

	err := checkFinalStateValidity(states)

	var invalid *InvalidFinalStateError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want an InvalidFinalStateError", err)
	}
	if invalid.StateID != "state:op:000003" || invalid.OperationID != "op:000003" {
		t.Fatalf("error = %+v, want the last state in operation order", invalid)
	}
}

func TestFinalStateAdmitsAnInvalidIntermediateState(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "state:op:000001", OperationID: "op:000001", IsValid: false},
		{StateID: "state:op:000002", OperationID: "op:000002", IsValid: true},
	}

	if err := checkFinalStateValidity(states); err != nil {
		t.Fatalf("a valid final state was rejected for an intermediate state: %v", err)
	}
}

func TestFinalStateUsesOperationOrderNotRowOrder(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "state:op:000003", OperationID: "op:000003", IsValid: false},
		{StateID: "state:op:000001", OperationID: "op:000001", IsValid: true},
	}

	err := checkFinalStateValidity(states)

	var invalid *InvalidFinalStateError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want the final state by operation order", err)
	}
	if invalid.StateID != "state:op:000003" {
		t.Fatalf("state = %s, want the highest operation ID", invalid.StateID)
	}
}

func TestFinalStateRequiresAState(t *testing.T) {
	if err := checkFinalStateValidity(nil); err == nil {
		t.Fatal("a program with no state was accepted")
	}
}

func TestFinalStateRejectsAZeroVolumeLastState(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "state:op:000001", OperationID: "op:000001", IsValid: true},
		{
			StateID:     "state:op:000002",
			OperationID: "op:000002",
			IsValid:     true,
			Volume:      0,
			BBoxMin:     iocontracts.Point3D{X: -100, Y: 0, Z: -100},
			BBoxMax:     iocontracts.Point3D{X: 100, Y: 0, Z: 100},
		},
	}

	err := checkFinalStateDegeneracy(states)

	var degenerate *DegenerateFinalStateError
	if !errors.As(err, &degenerate) {
		t.Fatalf("error = %v, want a DegenerateFinalStateError", err)
	}
	if degenerate.StateID != "state:op:000002" || degenerate.OperationID != "op:000002" {
		t.Fatalf("error = %+v, want the last state in operation order", degenerate)
	}
	if degenerate.Volume != 0 || degenerate.BBoxMax.Y != 0 {
		t.Fatalf("error = %+v, want the measured volume and box", degenerate)
	}
}

func TestFinalStateRejectsAZeroExtentBox(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{{
		StateID:     "state:op:000001",
		OperationID: "op:000001",
		IsValid:     true,
		Volume:      10,
		BBoxMin:     iocontracts.Point3D{X: 0, Y: 5, Z: 0},
		BBoxMax:     iocontracts.Point3D{X: 2, Y: 5, Z: 2},
	}}

	err := checkFinalStateDegeneracy(states)

	var degenerate *DegenerateFinalStateError
	if !errors.As(err, &degenerate) {
		t.Fatalf("error = %v, want a DegenerateFinalStateError", err)
	}
}

func TestFinalStateAdmitsADegenerateIntermediateState(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{
			StateID:     "state:op:000001",
			OperationID: "op:000001",
			IsValid:     true,
			Volume:      0,
			BBoxMin:     iocontracts.Point3D{X: -1, Y: 0, Z: -1},
			BBoxMax:     iocontracts.Point3D{X: 1, Y: 0, Z: 1},
		},
		{
			StateID:     "state:op:000002",
			OperationID: "op:000002",
			IsValid:     true,
			Volume:      100,
			BBoxMin:     iocontracts.Point3D{X: -1, Y: -1, Z: -1},
			BBoxMax:     iocontracts.Point3D{X: 1, Y: 1, Z: 1},
		},
	}

	if err := checkFinalStateDegeneracy(states); err != nil {
		t.Fatalf("a non-degenerate final state was rejected for an intermediate state: %v", err)
	}
}

func TestFinalStateAdmitsANormalSolid(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{{
		StateID:     "state:op:000001",
		OperationID: "op:000001",
		IsValid:     true,
		Volume:      8,
		BBoxMin:     iocontracts.Point3D{X: 0, Y: 0, Z: 0},
		BBoxMax:     iocontracts.Point3D{X: 2, Y: 2, Z: 2},
	}}

	if err := checkFinalStateDegeneracy(states); err != nil {
		t.Fatalf("a normal solid was rejected: %v", err)
	}
}
