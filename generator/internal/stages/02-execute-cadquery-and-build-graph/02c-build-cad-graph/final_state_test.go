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
