package render_prompt_and_choices

import (
	"regexp"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// exponentNumber matches a number in exponent form, the text DS-REQ-14
// forbids in a prompt.
var exponentNumber = regexp.MustCompile(`[0-9][eE][-+]?[0-9]`)

// TestClueRendersPlainDecimalText pins DS-REQ-14 on a rendered clue: a
// threshold the definition stores as plain text is written in full, and a small
// magnitude is not turned back into `1e-09`.
func TestClueRendersPlainDecimalText(t *testing.T) {
	dataset := testDataset(t)
	clue := targetClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "volume",
		Comparator:  "lt",
		Threshold:   stringPointer("0.000000001"),
	}}, 0)

	rendered := renderOneClue(t, dataset, iocontracts.TargetSolidState, clue)

	want := "The volume of the target solid state is less than 0.000000001."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
	if exponentNumber.MatchString(rendered) {
		t.Fatalf("clue kept an exponent: %q", rendered)
	}
}

// TestCoordinatesRenderWithoutAnExponent pins DS-REQ-14 on the coordinate
// placeholders: a probe point keeps its recorded digits, a choice centroid is
// written at the answer precision, and neither uses an exponent.
func TestCoordinatesRenderWithoutAnExponent(t *testing.T) {
	if got, want := coordinateText(iocontracts.Point3D{X: 1e-9, Y: -2.959e-05, Z: 26.5}), "(0.000000001, -0.00002959, 26.5)"; got != want {
		t.Fatalf("coordinate text = %q, want %q", got, want)
	}
	if got, want := canonicalCoordinateText(1e-9), "0.000000001"; got != want {
		t.Fatalf("choice centroid = %q, want %q", got, want)
	}
	point := iocontracts.Point3D{X: 1e-9, Y: 2.2384e4, Z: 0}
	if got, want := canonicalAnswerText(iocontracts.AnswerValue{ValueKind: "point", Point: &point}), "0.000000001 22380 0"; got != want {
		t.Fatalf("point candidate = %q, want %q", got, want)
	}
}
