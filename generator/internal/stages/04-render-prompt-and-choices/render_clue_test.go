package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func renderOneClue(t *testing.T, dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory, clue iocontracts.TaskClue) string {
	t.Helper()
	rendered, err := renderClue(dataset, category, iocontracts.TargetBinding{}, clue, 0, nil)
	if err != nil {
		t.Fatalf("render clue: %v", err)
	}
	return rendered
}

func targetClue(check iocontracts.ClueCheck, refs int) iocontracts.TaskClue {
	return iocontracts.TaskClue{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueProperty,
		Subject:  iocontracts.BindingRef{ValueKind: "target"},
		Check:    check,
		Result:   iocontracts.ClueResult{EvidenceRefs: evidenceRefs(refs)},
	}
}

func TestSelectedByClueReadsAsAVerb(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
		RelationType: string(iocontracts.RelSelectedBy),
		Direction:    "object_to_subject",
		Object:       filteredReference("edge", "", ""),
	}}, 1)
	clue.ClueType = iocontracts.ClueRelation

	rendered := renderOneClue(t, dataset, iocontracts.TargetCadQuerySelectorResult, clue)
	if rendered != "The target CadQuery selector result selected the edge." {
		t.Fatalf("clue = %q", rendered)
	}
}

func TestClueRendersAMeasurementThreshold(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "volume",
		Comparator:  "lt",
		Threshold:   stringPointer("995"),
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetSolidState, clue)

	want := "The volume of the final solid state is less than 995."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAMeasurementRange(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "area",
		Comparator:  "between",
		Range:       &iocontracts.ValueRange{Minimum: "10", Maximum: "20"},
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The area of the target face lies between 10 and 20."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersADirection(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "angle",
		Comparator:  "lt",
		Threshold:   stringPointer("45"),
		Axis:        stringPointer("+z"),
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The angle between the outward normal of the target face and +z is less than 45 degrees."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAFacePosition(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
		Feature: "position",
		Value:   "max_z",
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The target face touches the top of the axis-aligned bounding box."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAFaceSurfaceKind(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
		Feature: "face_surface_kind",
		Value:   "plane",
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The target face is planar."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersANamedRelationWithItsDeterminer(t *testing.T) {
	dataset := testDataset(t)
	one := targetClue(iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
		RelationType: "has_edge",
		Direction:    "object_to_subject",
		Object:       filteredReference("face", "surface_kind", "cylinder"),
	}}, 1)

	wantOne := "The target edge is an edge of the cylindrical face."
	if rendered := renderOneClue(t, dataset, iocontracts.TargetEdge, one); rendered != wantOne {
		t.Fatalf("clue = %q, want %q", rendered, wantOne)
	}

	many := targetClue(iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
		RelationType: "has_edge",
		Direction:    "object_to_subject",
		Object:       filteredReference("face", "surface_kind", "cylinder"),
	}}, 3)
	wantMany := "The target edge is an edge of a cylindrical face."
	if rendered := renderOneClue(t, dataset, iocontracts.TargetEdge, many); rendered != wantMany {
		t.Fatalf("clue = %q, want %q", rendered, wantMany)
	}
}

func TestClueRendersAnEarlierClueReference(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
		RelationType: "has_edge",
		Direction:    "object_to_subject",
		Object:       earlierClueReference("face", "clue-1"),
	}}, 2)

	rendered := renderOneClue(t, dataset, iocontracts.TargetEdge, clue)

	want := "The target edge is an edge of the faces from clue 1."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAMeasuredAngleRelation(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{AngleRelation: &iocontracts.AngleRelationCheck{
		Measurement: "angle",
		Comparator:  "lt",
		Threshold:   "45",
		Object:      filteredReference("face", "position", "max_z"),
	}}, 1)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The angle between the target face and the face touching the top of the axis-aligned bounding box is less than 45 degrees."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAComparison(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
		Measurement: "area",
		Comparator:  "lt",
		Reference:   filteredReference("face", "position", "min_z"),
	}}, 1)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The area of the target face is less than the area of the face touching the bottom of the axis-aligned bounding box."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAProvenanceOperation(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Provenance: &iocontracts.ProvenanceCheck{
		ValueKind: "operation",
		Method:    stringPointer("box"),
		Unique:    true,
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The target face was created by the box operation."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAnIndefiniteProvenanceOperation(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Provenance: &iocontracts.ProvenanceCheck{
		ValueKind: "operation",
		Method:    stringPointer("cutThruAll"),
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFeature, clue)

	want := "The target feature was created by a cutThruAll operation."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueRendersAProvenanceCadQueryProfile(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Provenance: &iocontracts.ProvenanceCheck{
		ValueKind:           "profile",
		CadQueryProfileKind: stringPointer("circle"),
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The target face uses a circular CadQuery profile."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
}

func TestClueStopsOnAMissingReferenceEvidence(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
		RelationType: "has_edge",
		Direction:    "object_to_subject",
		Object:       filteredReference("face", "surface_kind", "cylinder"),
	}}, 0)

	_, err := renderClue(dataset, iocontracts.TargetEdge, iocontracts.TargetBinding{}, clue, 0, nil)

	if err == nil || !strings.Contains(err.Error(), "reference evidence") {
		t.Fatalf("a reference clue with no evidence rendered: %v", err)
	}
}

func TestClueRendersAnAggregation(t *testing.T) {
	dataset := testDataset(t)
	extreme := "max"
	clue := targetClue(iocontracts.ClueCheck{Aggregation: &iocontracts.AggregationCheck{
		Scope:           "remaining",
		AggregationKind: "extreme",
		Measurement:     "area",
		Extreme:         &extreme,
	}}, 0)

	rendered, err := renderClue(dataset, iocontracts.TargetFace, iocontracts.TargetBinding{}, clue, 0, nil)
	if err != nil {
		t.Fatalf("an aggregation clue did not render: %v", err)
	}
	if !strings.Contains(rendered, "largest area") || !strings.Contains(rendered, "remaining faces") {
		t.Fatalf("an aggregation clue rendered %q", rendered)
	}
}
