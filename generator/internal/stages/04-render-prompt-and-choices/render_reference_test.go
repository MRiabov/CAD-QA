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
