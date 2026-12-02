package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func renderOneFact(t *testing.T, dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory, fact iocontracts.ChoiceFact) string {
	t.Helper()
	phrase, err := renderChoiceFact(dataset, category, iocontracts.TargetBinding{}, fact, 0, nil)
	if err != nil {
		t.Fatalf("render choice fact: %v", err)
	}
	return phrase
}

func TestChoiceFactRendersAFacePosition(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind:   "categorical",
		Categorical: &iocontracts.CategoricalCheck{Feature: "position", Value: "max_z"},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face touching the top of the axis-aligned bounding box"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersAFaceSurfaceKind(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind:   "categorical",
		Categorical: &iocontracts.CategoricalCheck{Feature: "face_surface_kind", Value: "plane"},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	if phrase != "the planar face" {
		t.Fatalf("phrase = %q", phrase)
	}
}

func TestChoiceFactRendersAMeasurementThreshold(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind:   "measurement",
		Measurement: &iocontracts.PropertyCheck{Measurement: "area", Comparator: "gt", Threshold: stringPointer("10")},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face whose area is greater than 10"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersAMeasurementRange(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind: "measurement",
		Measurement: &iocontracts.PropertyCheck{
			Measurement: "area", Comparator: "between",
			Range: &iocontracts.ValueRange{Minimum: "10", Maximum: "20"},
		},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face whose area is between 10 and 20"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersADirection(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind: "measurement",
		Measurement: &iocontracts.PropertyCheck{
			Measurement: "angle", Comparator: "lt", Threshold: stringPointer("45"),
			Axis: stringPointer("+z"),
		},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face whose outward normal is less than 45 degrees from +z"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersAComparisonWithAnIndefiniteReference(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind: "comparison",
		Comparison: &iocontracts.ComparisonCheck{
			Measurement: "area", Comparator: "lt",
			Reference: filteredReference("face", "position", "max_z"),
		},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face whose area is less than the area of a face touching the top of the axis-aligned bounding box"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersANamedRelation(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind: "relation",
		Relation: &iocontracts.RelationCheck{
			RelationType: "has_edge", Direction: "object_to_subject",
			Object: filteredReference("face", "surface_kind", "cylinder"),
		},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetEdge, fact)

	want := "the edge that is an edge of a cylindrical face"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersAMeasuredAngleRelation(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind: "angle_relation",
		AngleRelation: &iocontracts.AngleRelationCheck{
			Measurement: "angle", Comparator: "lt", Threshold: "45",
			Object: filteredReference("face", "position", "max_z"),
		},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face at an angle less than 45 degrees from a face touching the top of the axis-aligned bounding box"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersAProvenanceOperation(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind: "provenance",
		Provenance: &iocontracts.ProvenanceCheck{
			ValueKind: "operation", Method: stringPointer("box"), ProgramLine: 4,
		},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face created by the box operation on program line 4"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceFactRendersAProvenanceCadQueryProfile(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind: "provenance",
		Provenance: &iocontracts.ProvenanceCheck{
			ValueKind: "profile", CadQueryProfileKind: stringPointer("circle"), ProgramLine: 4,
		},
	}

	phrase := renderOneFact(t, dataset, iocontracts.TargetFace, fact)

	want := "the face built from the circular CadQuery profile on program line 4"
	if phrase != want {
		t.Fatalf("phrase = %q, want %q", phrase, want)
	}
}

func TestChoiceDescriptionJoinsItsFactsInOrder(t *testing.T) {
	dataset := testDataset(t)
	entry := iocontracts.ChoicePoolEntry{
		Label: "A",
		DistinguishingFacts: []iocontracts.ChoiceFact{
			{ValueKind: "categorical", Categorical: &iocontracts.CategoricalCheck{Feature: "face_surface_kind", Value: "plane"}},
			{ValueKind: "categorical", Categorical: &iocontracts.CategoricalCheck{Feature: "position", Value: "max_z"}},
		},
	}

	description, err := renderChoiceDescription(dataset, iocontracts.TargetFace, iocontracts.TargetBinding{}, entry, 0, nil)
	if err != nil {
		t.Fatalf("render description: %v", err)
	}

	want := "the planar face and the face touching the top of the axis-aligned bounding box"
	if description != want {
		t.Fatalf("description = %q, want %q", description, want)
	}
}

func TestChoiceDescriptionRendersTheCentroid(t *testing.T) {
	dataset := testDataset(t)
	entry := iocontracts.ChoicePoolEntry{
		Label:            "A",
		DescriptionPoint: &iocontracts.Point3D{X: 0, Y: -10.000001, Z: 2.5},
	}

	description, err := renderChoiceDescription(dataset, iocontracts.TargetEdge, iocontracts.TargetBinding{}, entry, 0, nil)
	if err != nil {
		t.Fatalf("render description: %v", err)
	}

	want := "the edge whose length centroid is (0, -10, 2.5)"
	if description != want {
		t.Fatalf("description = %q, want %q", description, want)
	}
}

// TestChoiceDescriptionNamesTheCentroidMeasure pins DS-REQ-47 on the identity
// option: the description names the category's centroid, never a bare
// "centroid".
func TestChoiceDescriptionNamesTheCentroidMeasure(t *testing.T) {
	dataset := testDataset(t)
	removed := iocontracts.RegionRemoved
	entry := iocontracts.ChoicePoolEntry{
		Label:            "A",
		DescriptionPoint: &iocontracts.Point3D{X: 1, Y: 2, Z: 3},
	}
	cases := []struct {
		name     string
		category iocontracts.TargetCategory
		binding  iocontracts.TargetBinding
		want     string
	}{
		{"face", iocontracts.TargetFace, iocontracts.TargetBinding{}, "the face whose area centroid is (1, 2, 3)"},
		{"edge", iocontracts.TargetEdge, iocontracts.TargetBinding{}, "the edge whose length centroid is (1, 2, 3)"},
		{"vertex", iocontracts.TargetVertex, iocontracts.TargetBinding{}, "the vertex whose position is (1, 2, 3)"},
		{"region", iocontracts.TargetRegion, iocontracts.TargetBinding{RegionSign: &removed}, "the removed material whose center of mass is (1, 2, 3)"},
		{"solid state", iocontracts.TargetSolidState, iocontracts.TargetBinding{}, "the solid state whose center of mass is (1, 2, 3)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			description, err := renderChoiceDescription(dataset, tc.category, tc.binding, entry, 0, nil)
			if err != nil {
				t.Fatalf("render description: %v", err)
			}
			if description != tc.want {
				t.Fatalf("description = %q, want %q", description, tc.want)
			}
		})
	}
	if _, err := renderChoiceDescription(dataset, iocontracts.TargetOperation, iocontracts.TargetBinding{}, entry, 0, nil); err == nil {
		t.Fatal("an operation choice rendered a centroid without a measure")
	}
}

func TestChoiceBlockStopsOnARepeatedCentroid(t *testing.T) {
	dataset := testDataset(t)
	point := iocontracts.Point3D{X: 0, Y: 0, Z: 2.5}
	pool := make([]iocontracts.ChoicePoolEntry, 0, 5)
	for index := 0; index < 5; index++ {
		pool = append(pool, iocontracts.ChoicePoolEntry{
			Label:            choiceLabel(index),
			Candidate:        iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
			DescriptionPoint: &point,
		})
	}
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetEdge,
		AnswerFormat:   iocontracts.FormatMultipleChoice,
		ChoicePool:     pool,
	}

	_, _, err := renderChoiceBlock(dataset, definition, 0)

	if err == nil || !strings.Contains(err.Error(), "same description") {
		t.Fatalf("a repeated centroid rendered: %v", err)
	}
}

func TestChoiceBlockStopsOnAMissingCentroidTemplate(t *testing.T) {
	dataset := testDataset(t)
	delete(dataset.Templates, "dataset.choice.fact.centroid")
	point := iocontracts.Point3D{X: 0, Y: 0, Z: 2.5}
	pool := []iocontracts.ChoicePoolEntry{{
		Label:            "A",
		Candidate:        iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
		DescriptionPoint: &point,
	}}
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetEdge,
		AnswerFormat:   iocontracts.FormatMultipleChoice,
		ChoicePool:     pool,
	}

	_, _, err := renderChoiceBlock(dataset, definition, 0)

	if err == nil || !strings.Contains(err.Error(), "dataset.choice.fact.centroid") {
		t.Fatalf("a missing centroid template rendered: %v", err)
	}
}

// TestChoiceBlockRendersTheRecordedOrder pins the pool order and labels, the
// per-line prefix, and the identity candidate carrying its centroid description.
func TestChoiceBlockRendersTheRecordedOrder(t *testing.T) {
	dataset := testDataset(t)
	points := []iocontracts.Point3D{
		{X: 0, Y: 0, Z: 2.5},
		{X: 0, Y: 0, Z: -2.5},
		{X: 5, Y: 0, Z: 0},
		{X: -5, Y: 0, Z: 0},
		{X: 0, Y: 10, Z: 0},
	}
	pool := make([]iocontracts.ChoicePoolEntry, 0, len(points))
	for index := range points {
		pool = append(pool, iocontracts.ChoicePoolEntry{
			Label: choiceLabel(index),
			Candidate: iocontracts.AnswerValue{
				ValueKind: "entity",
				Entity:    &iocontracts.EntityAnswer{},
			},
			DescriptionPoint: &points[index],
		})
	}
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetFace,
		AnswerFormat:   iocontracts.FormatMultipleChoice,
		ChoicePool:     pool,
	}

	lines, descriptions, err := renderChoiceBlock(dataset, definition, 0)
	if err != nil {
		t.Fatalf("render block: %v", err)
	}

	if len(lines) != len(pool) || len(descriptions) != len(pool) {
		t.Fatalf("block rendered %d lines and %d descriptions for %d entries", len(lines), len(descriptions), len(pool))
	}
	for index, line := range lines {
		if !strings.HasPrefix(line, choiceLabel(index)+". ") {
			t.Fatalf("line %d = %q", index+1, line)
		}
		candidate, err := choiceCandidateText(pool[index], descriptions[index])
		if err != nil {
			t.Fatalf("candidate %d: %v", index+1, err)
		}
		if candidate != descriptions[index] {
			t.Fatalf("candidate %d = %q, description = %q", index+1, candidate, descriptions[index])
		}
		if !strings.HasSuffix(line, candidate) {
			t.Fatalf("line %d = %q does not end in its description %q", index+1, line, candidate)
		}
	}
}

func TestChoiceBlockStopsOnARepeatedDescription(t *testing.T) {
	dataset := testDataset(t)
	fact := iocontracts.ChoiceFact{
		ValueKind:   "categorical",
		Categorical: &iocontracts.CategoricalCheck{Feature: "position", Value: "max_z"},
	}
	pool := make([]iocontracts.ChoicePoolEntry, 0, 5)
	for index := 0; index < 5; index++ {
		pool = append(pool, iocontracts.ChoicePoolEntry{
			Label:               choiceLabel(index),
			Candidate:           iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
			DistinguishingFacts: []iocontracts.ChoiceFact{fact},
		})
	}
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetFace,
		AnswerFormat:   iocontracts.FormatMultipleChoice,
		ChoicePool:     pool,
	}

	_, _, err := renderChoiceBlock(dataset, definition, 0)

	if err == nil || !strings.Contains(err.Error(), "same description") {
		t.Fatalf("a repeated description rendered: %v", err)
	}
}

func TestChoiceBlockStopsOnAMissingFactTemplate(t *testing.T) {
	dataset := testDataset(t)
	delete(dataset.Templates, "dataset.choice.fact.categorical.position")
	pool := []iocontracts.ChoicePoolEntry{{
		Label:     "A",
		Candidate: iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
		DistinguishingFacts: []iocontracts.ChoiceFact{{
			ValueKind:   "categorical",
			Categorical: &iocontracts.CategoricalCheck{Feature: "position", Value: "max_z"},
		}},
	}}
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetFace,
		AnswerFormat:   iocontracts.FormatMultipleChoice,
		ChoicePool:     pool,
	}

	_, _, err := renderChoiceBlock(dataset, definition, 0)

	if err == nil || !strings.Contains(err.Error(), "dataset.choice.fact.categorical.position") {
		t.Fatalf("a missing fact template rendered: %v", err)
	}
}

func TestChoiceBlockIsEmptyForAnotherFormat(t *testing.T) {
	dataset := testDataset(t)
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetSolidState,
		AnswerFormat:   iocontracts.FormatNumber,
	}

	lines, descriptions, err := renderChoiceBlock(dataset, definition, 0)
	if err != nil {
		t.Fatalf("render block: %v", err)
	}
	if len(lines) != 0 || len(descriptions) != 0 {
		t.Fatalf("a numeric task rendered %d choice lines", len(lines))
	}
}

// choiceLabel is the fixed choice alphabet position for index.
func choiceLabel(index int) string {
	return string(rune('A' + index))
}
