package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func regionReference(sign iocontracts.RegionSign, predicate *iocontracts.PropertyCheck) iocontracts.BindingRef {
	category := string(iocontracts.TargetRegion)
	form := string(iocontracts.ReductionFiltered)
	return iocontracts.BindingRef{
		ValueKind:         "filtered",
		Category:          &category,
		RegionSign:        &sign,
		ClueReductionForm: &form,
		Predicate:         predicate,
	}
}

func Test04RegionTargetPhrase(t *testing.T) {
	dataset := testDataset(t)
	sign := iocontracts.RegionRemoved
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetRegion,
		TargetBinding:  iocontracts.TargetBinding{ValueKind: "entity", RegionSign: &sign},
		AnswerMeaning:  iocontracts.AnswerVolume,
	}

	question, err := renderQuestion(dataset, definition, 0)
	if err != nil {
		t.Fatalf("render question: %v", err)
	}
	want := "What is the volume of the target removed material?"
	if question != want {
		t.Fatalf("question = %q, want %q", question, want)
	}
	if strings.Contains(question, "region") {
		t.Fatalf("region target question says region: %q", question)
	}
}

func Test04RegionTargetRequiresSign(t *testing.T) {
	dataset := testDataset(t)
	_, err := targetCategoryKey(iocontracts.TargetRegion, iocontracts.TargetBinding{})
	if err == nil || !strings.Contains(err.Error(), "region sign") {
		t.Fatalf("region target without a sign did not stop the render: %v", err)
	}

	unsigned := regionReference(iocontracts.RegionAdded, nil)
	unsigned.RegionSign = nil
	_, err = regionMaterialPhrase(dataset, unsigned)
	if err == nil || !strings.Contains(err.Error(), "region sign") {
		t.Fatalf("region reference without a sign did not stop the render: %v", err)
	}
}

func Test04RegionMaterialPhrase(t *testing.T) {
	dataset := testDataset(t)
	clue := iocontracts.TaskClue{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueComparison,
		Subject:  iocontracts.BindingRef{ValueKind: "target"},
		Check: iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
			Measurement: "centroid_x",
			Comparator:  "gt",
			Reference: regionReference(iocontracts.RegionRemoved, &iocontracts.PropertyCheck{
				Measurement: "centroid_y",
				Comparator:  "lt",
				Threshold:   stringPointer("52.5"),
			}),
		}},
		Result: iocontracts.ClueResult{EvidenceRefs: evidenceRefs(1)},
	}

	rendered, err := renderClue(dataset, iocontracts.TargetEdge, iocontracts.TargetBinding{}, clue, 0, nil)
	if err != nil {
		t.Fatalf("render clue: %v", err)
	}
	want := "The length centroid X coordinate of the target edge is greater than the center of mass X coordinate of the material a CadQuery operation removes whose center of mass Y coordinate is less than 52.5."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
	if strings.Contains(rendered, "region") {
		t.Fatalf("region reference clue says region: %q", rendered)
	}
}

func Test04CentroidMeasureLabel(t *testing.T) {
	dataset := testDataset(t)
	cases := []struct {
		category    iocontracts.TargetCategory
		measurement string
		want        string
	}{
		{iocontracts.TargetFace, "centroid_x", "area centroid X coordinate"},
		{iocontracts.TargetEdge, "centroid_y", "length centroid Y coordinate"},
		{iocontracts.TargetVertex, "centroid_z", "Z coordinate"},
		{iocontracts.TargetRegion, "centroid_x", "center of mass X coordinate"},
		{iocontracts.TargetSolidState, "centroid_y", "center of mass Y coordinate"},
	}
	for _, tc := range cases {
		got, err := metricLabel(dataset, tc.category, tc.measurement)
		if err != nil {
			t.Fatalf("%s/%s: %v", tc.category, tc.measurement, err)
		}
		if got != tc.want {
			t.Fatalf("%s/%s = %q, want %q", tc.category, tc.measurement, got, tc.want)
		}
	}
}
