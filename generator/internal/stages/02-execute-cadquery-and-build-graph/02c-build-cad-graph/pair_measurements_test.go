package build_cad_graph

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestPairMeasurementsCopyDistanceAndOrderByEntityKey implements the 02c side of
// graph-construction.md: a runtime pair row becomes one `distance` measurement,
// and the measurement identity orders the endpoints by CAD graph entity key so the stored
// identity does not depend on the runtime pair's emission order.
func TestPairMeasurementsCopyDistanceAndOrderByEntityKey(t *testing.T) {
	low := uuid.MustParse("00000000-0000-5000-8000-000000000001")
	high := uuid.MustParse("00000000-0000-5000-8000-000000000002")
	newBuilder := func(subject, object string) *builder {
		return &builder{
			graph: graph{entityKeys: map[string]uuid.UUID{
				"entity:low":  low,
				"entity:high": high,
			}},
			programID:     "cadqaprog:test",
			programSHA256: "c0ffee",
			records: extraction{Pairs: []iocontracts.RuntimePairDistanceRow{
				{
					PairID:           "pair:state:entity:high:entity:low",
					StateID:          "state:op:000001",
					SubjectEntityKey: subject,
					ObjectEntityKey:  object,
					SubjectCategory:  "face",
					ObjectCategory:   "edge",
					Distance:         2.5,
					KernelCall:       "BRepExtrema_ExtCF",
				},
			}},
		}
	}

	forward := newBuilder("entity:low", "entity:high")
	if err := forward.pairMeasurements(); err != nil {
		t.Fatalf("pair measurements: %v", err)
	}
	reversed := newBuilder("entity:high", "entity:low")
	if err := reversed.pairMeasurements(); err != nil {
		t.Fatalf("reversed pair measurements: %v", err)
	}

	if len(forward.Measurements) != 1 || len(reversed.Measurements) != 1 {
		t.Fatalf("measurements = %d and %d, want 1 each", len(forward.Measurements), len(reversed.Measurements))
	}
	first := forward.Measurements[0]
	second := reversed.Measurements[0]
	if first.MeasurementType != iocontracts.MeasureDistance {
		t.Fatalf("measurement type = %q, want distance", first.MeasurementType)
	}
	if first.SubjectEntityKey != low || first.ObjectEntityKey == nil || *first.ObjectEntityKey != high {
		t.Fatalf("measurement endpoints = %s -> %v, want low -> high", first.SubjectEntityKey, first.ObjectEntityKey)
	}
	if first.MeasurementID != second.MeasurementID {
		t.Fatalf("measurement id depends on the runtime pair order: %s != %s", first.MeasurementID, second.MeasurementID)
	}
	if first.Value.Scalar == nil || *first.Value.Scalar != 2.5 {
		t.Fatalf("measurement value = %+v, want 2.5", first.Value)
	}
	if first.EvidenceRule != "runtime_pair_distance" {
		t.Fatalf("evidence rule = %q, want runtime_pair_distance", first.EvidenceRule)
	}
}
