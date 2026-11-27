package iocontracts

import (
	"encoding/json"
	"testing"
)

// TestASTDocumentDecodesCanonicalDecimalStrings pins the reader side of
// `EX-27`: canonical JSON stores a double as its canonical decimal text, so the
// document decoder must accept a JSON string where the typed model has a
// double.
func TestASTDocumentDecodesCanonicalDecimalStrings(t *testing.T) {
	payload := `{
		"operations": [],
		"aliases": [],
		"workplanes": [{
			"workplane_id": "op:000000:0",
			"operation_id": "op:000000",
			"workplane_kind": "named",
			"named_plane": "xz",
			"origin": {"x": "0", "y": "-1.5", "z": "2.25"},
			"x_direction": {"x": "1", "y": "0", "z": "0"},
			"normal": {"x": "0", "y": "-1", "z": "0"},
			"frame_status": "explicit",
			"derived_from_workplane_id": null,
			"source_selector_id": null,
			"offset": "3.5",
			"tag": null,
			"args": [],
			"source_span": {"start_line": 1, "start_column": 0, "end_line": 1, "end_column": 1}
		}],
		"profiles": [],
		"paths": [],
		"selectors": []
	}`
	var document ASTDocument
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode document: %v", err)
	}
	if len(document.Workplanes) != 1 {
		t.Fatalf("workplanes = %d, want 1", len(document.Workplanes))
	}
	cadqueryWorkplane := document.Workplanes[0]
	if cadqueryWorkplane.Origin == nil || cadqueryWorkplane.Origin.Y != -1.5 || cadqueryWorkplane.Origin.Z != 2.25 {
		t.Fatalf("origin = %#v, want y -1.5 and z 2.25", cadqueryWorkplane.Origin)
	}
	if cadqueryWorkplane.XDirection == nil || cadqueryWorkplane.XDirection.X != 1 {
		t.Fatalf("x_direction = %#v, want x 1", cadqueryWorkplane.XDirection)
	}
	if cadqueryWorkplane.Normal == nil || cadqueryWorkplane.Normal.Y != -1 {
		t.Fatalf("normal = %#v, want y -1", cadqueryWorkplane.Normal)
	}
	if cadqueryWorkplane.Offset == nil || float64(*cadqueryWorkplane.Offset) != 3.5 {
		t.Fatalf("offset = %#v, want 3.5", cadqueryWorkplane.Offset)
	}
}

func TestASTDocumentDecodesJSONNumbers(t *testing.T) {
	payload := `{"x": 1.5, "y": 2, "z": -0.25}`
	var point Point3D
	if err := json.Unmarshal([]byte(payload), &point); err != nil {
		t.Fatalf("decode point: %v", err)
	}
	if point.X != 1.5 || point.Y != 2 || point.Z != -0.25 {
		t.Fatalf("point = %#v", point)
	}
}
