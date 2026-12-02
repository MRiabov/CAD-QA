package iocontracts

import "testing"

// TestOperationsOfCheckCountsTheReferencePredicate pins the operation counting
// rule: a comparison applies its compared measurement and the measured
// predicate that defines its reference set, while a categorical filter names an
// attribute and applies no operation.
func TestOperationsOfCheckCountsTheReferencePredicate(t *testing.T) {
	comparison := ClueCheck{Comparison: &ComparisonCheck{
		Measurement: MeasurementCentroidZ,
		Comparator:  "lt",
		Reference: BindingRef{
			ValueKind: "filtered",
			Predicate: &PropertyCheck{Measurement: MeasurementArea, Comparator: "gt"},
		},
	}}
	got := OperationsOfCheck(comparison)
	want := []ClueOperation{OperationCentroid, OperationArea}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("comparison operations = %v, want %v", got, want)
	}

	filtered := ClueCheck{Relation: &RelationCheck{
		RelationType: string(RelHasEdge),
		Direction:    "object_to_subject",
		Object: BindingRef{
			ValueKind:       "filtered",
			FaceSurfaceKind: pointer("cylinder"),
		},
	}}
	if got := OperationsOfCheck(filtered); len(got) != 1 || got[0] != OperationHasEdge {
		t.Fatalf("categorical-filter relation operations = %v, want [has_edge]", got)
	}
}

// TestOperationOfCollapsesParameters pins the unit: axes and item are
// parameters of one operation, not separate rows.
func TestOperationOfCollapsesParameters(t *testing.T) {
	for _, measurement := range []string{MeasurementCentroidX, MeasurementCentroidY, MeasurementCentroidZ} {
		if got := OperationOfMeasurement(measurement); got != OperationCentroid {
			t.Fatalf("%s operation = %q, want centroid", measurement, got)
		}
	}
	if got := OperationOfMeasurement(MeasurementVolumeChange); got != OperationVolume {
		t.Fatalf("volume change operation = %q, want volume", got)
	}
	if got := OperationOfMeasurement(MeasurementFaceCount); got != "" {
		t.Fatalf("count operation = %q, want the empty operation", got)
	}
}

func pointer[T any](value T) *T { return &value }
