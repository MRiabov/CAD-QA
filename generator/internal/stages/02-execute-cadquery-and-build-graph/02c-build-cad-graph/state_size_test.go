package build_cad_graph

import (
	"errors"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestStateSizeRejectsTheFirstSolidStateAboveTheBound(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "state:op:000001", IsSolid: true, FaceCount: 4, EdgeCount: 6, VertexCount: 4},
		{StateID: "state:op:000002", IsSolid: true, FaceCount: 40, EdgeCount: 60, VertexCount: 40},
	}

	err := checkStateSize(states, 100)

	var sizeError *StateSizeError
	if !errors.As(err, &sizeError) {
		t.Fatalf("error = %v, want a StateSizeError", err)
	}
	if sizeError.StateID != "state:op:000002" {
		t.Fatalf("state = %s, want the state above the bound", sizeError.StateID)
	}
	if sizeError.EntityCount != 140 || sizeError.Limit != 100 {
		t.Fatalf("error = %+v, want 140 above 100", sizeError)
	}
}

func TestStateSizeAdmitsAStateAtTheBound(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "state:op:000001", IsSolid: true, FaceCount: 40, EdgeCount: 60, VertexCount: 40},
	}

	if err := checkStateSize(states, 140); err != nil {
		t.Fatalf("a state at the bound was rejected: %v", err)
	}
}

func TestStateSizeIgnoresANonSolidState(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "state:op:000001", IsSolid: false, FaceCount: 400, EdgeCount: 600, VertexCount: 400},
	}

	if err := checkStateSize(states, 100); err != nil {
		t.Fatalf("a non-solid state was counted: %v", err)
	}
}

func TestStateSizeRequiresAPositiveBound(t *testing.T) {
	if err := checkStateSize(nil, 0); err == nil {
		t.Fatal("a zero max_state_entities was accepted")
	}
}
