package build_cad_graph

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestEdgeCentroidIsTheRuntimeCurveCentroid pins the edge centroid to the
// runtime extraction value. A curved edge's center of mass is not the midpoint
// of its endpoints; deriving it from the chord stored the wrong measurement on
// every arc while the edge identity matched.
func TestEdgeCentroidIsTheRuntimeCurveCentroid(t *testing.T) {
	subject := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	curveCentroid := iocontracts.Point3D{X: -50, Y: 14.642254764, Z: 0.642254764}
	b := &builder{
		graph: graph{entityKeys: map[string]uuid.UUID{"ent:arc": subject}},
		records: extraction{
			Entities: []iocontracts.RuntimeEntityRow{
				{
					EntityKey:      "ent:arc",
					EntityCategory: "edge",
					Fingerprint: iocontracts.CADTopologyIdentity{
						Start:    &iocontracts.Point3D{X: -50, Y: 23, Z: -14},
						End:      &iocontracts.Point3D{X: -50, Y: 0, Z: 9},
						Length:   floatPointer(36.128315516),
						Centroid: &curveCentroid,
					},
				},
			},
		},
	}

	if err := b.entityMeasurements(); err != nil {
		t.Fatalf("entity measurements: %v", err)
	}

	var got *iocontracts.GraphMeasurement
	for index := range b.Measurements {
		if b.Measurements[index].MeasurementType == iocontracts.MeasureCentroid {
			got = &b.Measurements[index]
		}
	}
	if got == nil {
		t.Fatal("no centroid measurement")
	}
	if got.Value.Point == nil {
		t.Fatal("centroid value has no point")
	}
	if *got.Value.Point != curveCentroid {
		t.Fatalf("centroid = %+v, want the runtime curve centroid %+v", *got.Value.Point, curveCentroid)
	}
	if got.EvidenceRule != "runtime_entity_measurement" {
		t.Fatalf("evidence rule = %s, want runtime_entity_measurement", got.EvidenceRule)
	}
	if got.Value.Point.Y == 11.5 {
		t.Fatal("centroid is the chord midpoint, not the curve's center of mass")
	}
}

func floatPointer(value float64) *float64 {
	return &value
}
