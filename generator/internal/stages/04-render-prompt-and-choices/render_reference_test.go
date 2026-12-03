package render_prompt_and_choices

import (
	"regexp"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

var wrongIndefiniteArticle = regexp.MustCompile(`\ba [aeiou]`)

func TestIndefiniteArticleFollowsTheFirstSound(t *testing.T) {
	cases := []struct {
		phrase string
		want   string
	}{
		{"edge", "an"},
		{"edge whose length is greater than 2", "an"},
		{"operation", "an"},
		{"face", "a"},
		{"cylindrical face", "a"},
		{"B-spline surface", "a"},
		{"uniform face", "a"},
		{"hour", "a"},
		{"X coordinate", "an"},
		{"x-axis", "an"},
	}
	for _, testCase := range cases {
		if got := indefiniteArticle(testCase.phrase); got != testCase.want {
			t.Errorf("indefiniteArticle(%q) = %q, want %q", testCase.phrase, got, testCase.want)
		}
	}
}

func TestAggregatedReferenceRendersTheReduction(t *testing.T) {
	dataset := testDataset(t)
	category := "face"
	clueID := "clue-1"
	form := string(iocontracts.ReductionAggregated)
	extreme := "max"
	extremeBinding := iocontracts.BindingRef{
		ValueKind:         "filtered",
		Category:          &category,
		ClueID:            &clueID,
		ClueReductionForm: &form,
		Aggregation: &iocontracts.AggregationCheck{
			Scope: "reference", AggregationKind: "extreme", Measurement: "area", Extreme: &extreme,
		},
	}
	phrase, err := referencePhrase(dataset, extremeBinding, iocontracts.ReductionAggregated, 2, false, nil)
	if err != nil {
		t.Fatalf("render the extreme reference: %v", err)
	}
	if phrase != "the largest of the faces from clue 1" {
		t.Fatalf("extreme reference = %q", phrase)
	}
	rank := 2
	rankBinding := extremeBinding
	rankBinding.Aggregation = &iocontracts.AggregationCheck{
		Scope: "reference", AggregationKind: "rank", Measurement: "area", Rank: &rank,
	}
	phrase, err = referencePhrase(dataset, rankBinding, iocontracts.ReductionAggregated, 2, false, nil)
	if err != nil {
		t.Fatalf("render the rank reference: %v", err)
	}
	if phrase != "the second largest of the faces from clue 1" {
		t.Fatalf("rank reference = %q", phrase)
	}
	label := "R1"
	namedBinding := iocontracts.BindingRef{
		ValueKind:         "reference_set",
		Category:          &category,
		ReferenceSetLabel: &label,
		ClueReductionForm: &form,
		Aggregation: &iocontracts.AggregationCheck{
			Scope: "reference", AggregationKind: "rank", Measurement: "area", Rank: &rank,
		},
	}
	phrase, err = referencePhrase(dataset, namedBinding, iocontracts.ReductionAggregated, 1, false, nil)
	if err != nil {
		t.Fatalf("render the named-set rank reference: %v", err)
	}
	if phrase != "the second largest of the faces in R1" {
		t.Fatalf("named-set rank reference = %q", phrase)
	}
	namedBinding.Aggregation = &iocontracts.AggregationCheck{
		Scope: "reference", AggregationKind: "extreme", Measurement: "area", Extreme: &extreme,
	}
	phrase, err = referencePhrase(dataset, namedBinding, iocontracts.ReductionAggregated, 1, false, nil)
	if err != nil {
		t.Fatalf("render the named-set extreme reference: %v", err)
	}
	if phrase != "the largest of the faces in R1" {
		t.Fatalf("named-set extreme reference = %q", phrase)
	}
}

func TestClueRendersAnIndefiniteVowelArticle(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
		RelationType: "adjacent_to",
		Direction:    "subject_to_object",
		Object:       filteredReference("edge", "", ""),
	}}, 3)

	rendered := renderOneClue(t, dataset, iocontracts.TargetFace, clue)

	want := "The target face is adjacent to an edge."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
	if location := wrongIndefiniteArticle.FindString(strings.ToLower(rendered)); location != "" {
		t.Fatalf("clue carries the wrong indefinite article: %q", location)
	}
}
