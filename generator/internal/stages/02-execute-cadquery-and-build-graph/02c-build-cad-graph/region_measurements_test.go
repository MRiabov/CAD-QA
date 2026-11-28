package build_cad_graph

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestRegionMeasurementsCopyTheMeasuredSolid implements the 02c side of
// graph-construction.md: a runtime region row becomes volume, area, bounding
// box, and centroid measurements on the matching region entity.
func TestRegionMeasurementsCopyTheMeasuredSolid(t *testing.T) {
	regionKey := uuid.MustParse("00000000-0000-5000-8000-000000000011")
	b := &builder{
		graph: graph{entityKeys: map[string]uuid.UUID{"op:000001:region": regionKey}},
		records: extraction{Regions: []iocontracts.RuntimeRegionRow{
			{
				RegionID:     "region:op:000001:removed",
				OperationID:  "op:000001",
				RegionSign:   "removed",
				AfterStateID: "state:op:000001",
				Volume:       25.132741229,
				Area:         50.265482457,
				BBoxMin:      iocontracts.Point3D{X: -2, Y: -2, Z: 0.5},
				BBoxMax:      iocontracts.Point3D{X: 2, Y: 2, Z: 2.5},
				Centroid:     iocontracts.Point3D{X: 0, Y: 0, Z: 1.5},
			},
		}},
	}

	if err := b.regionMeasurements(); err != nil {
		t.Fatalf("region measurements: %v", err)
	}
	if len(b.Measurements) != 4 {
		t.Fatalf("measurements = %d, want 4", len(b.Measurements))
	}
	byMeasurementType := map[iocontracts.MeasurementType]iocontracts.GraphMeasurement{}
	for _, measurement := range b.Measurements {
		if measurement.SubjectEntityKey != regionKey {
			t.Fatalf("measurement subject = %s, want %s", measurement.SubjectEntityKey, regionKey)
		}
		if measurement.EvidenceRule != "runtime_region_measurement" {
			t.Fatalf("evidence rule = %q, want runtime_region_measurement", measurement.EvidenceRule)
		}
		byMeasurementType[measurement.MeasurementType] = measurement
	}
	volume, ok := byMeasurementType[iocontracts.MeasureVolume]
	if !ok || volume.Value.Scalar == nil || *volume.Value.Scalar != 25.132741229 {
		t.Fatalf("volume measurement = %+v, want 25.132741229", volume)
	}
	area, ok := byMeasurementType[iocontracts.MeasureArea]
	if !ok || area.Unit != iocontracts.UnitSquareMillimetre {
		t.Fatalf("area measurement = %+v, want square millimetres", area)
	}
	if _, ok := byMeasurementType[iocontracts.MeasureBoundingBox]; !ok {
		t.Fatal("region has no bounding-box measurement")
	}
	if _, ok := byMeasurementType[iocontracts.MeasureCentroid]; !ok {
		t.Fatal("region has no centroid measurement")
	}
}

// TestProfileAreaMeasurementCopiesTheRuntimeRow implements the 02c side of
// graph-construction.md: the sketch face area measured by 02b is the
// cadquery_profile area measurement.
func TestProfileAreaMeasurementCopiesTheRuntimeRow(t *testing.T) {
	cadQueryProfileKey := uuid.MustParse("00000000-0000-5000-8000-000000000012")
	b := &builder{
		graph: graph{entityKeys: map[string]uuid.UUID{"op:000002:0": cadQueryProfileKey}},
		records: extraction{CadQueryProfileAreas: []iocontracts.RuntimeProfileAreaRow{
			{
				CadQueryProfileID: "op:000002:0",
				OperationID:       "op:000002",
				Area:              12.566370614,
				KernelCall:        "BRepGProp.SurfaceProperties",
			},
		}},
	}

	if err := b.cadQueryProfileAreaMeasurements(); err != nil {
		t.Fatalf("profile area measurements: %v", err)
	}
	if len(b.Measurements) != 1 {
		t.Fatalf("measurements = %d, want 1", len(b.Measurements))
	}
	measurement := b.Measurements[0]
	if measurement.MeasurementType != iocontracts.MeasureArea {
		t.Fatalf("measurement type = %q, want area", measurement.MeasurementType)
	}
	if measurement.SubjectEntityKey != cadQueryProfileKey {
		t.Fatalf("measurement subject = %s, want %s", measurement.SubjectEntityKey, cadQueryProfileKey)
	}
	if measurement.Value.Scalar == nil || *measurement.Value.Scalar != 12.566370614 {
		t.Fatalf("measurement value = %+v, want 12.566370614", measurement.Value)
	}
	if measurement.Unit != iocontracts.UnitSquareMillimetre {
		t.Fatalf("measurement unit = %q, want square millimetres", measurement.Unit)
	}
	if measurement.EvidenceRule != "runtime_profile_area" {
		t.Fatalf("evidence rule = %q, want runtime_profile_area", measurement.EvidenceRule)
	}
}

func TestConstructionFeatureHasAnAddedRegion(t *testing.T) {
	sign, ok := regionSign("construction")
	if !ok || sign != iocontracts.RegionAdded {
		t.Fatalf("construction region = %q, %v, want added", sign, ok)
	}
}
