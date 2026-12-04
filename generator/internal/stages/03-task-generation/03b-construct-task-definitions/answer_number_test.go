package construct_task_definitions

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestExactAnswerNumber pins DS-REQ-14: the stored answer is the exact value and
// the release projects it to four significant figures for display and scoring.
// The tolerance is half a unit in the last place the projection reaches. The expected
// text is the Python oracle prelude's `canon`, which formats at `.4g` and then
// writes the digits in full; the exact text is the shortest round-trip decimal.
func TestExactAnswerNumber(t *testing.T) {
	cases := []struct {
		value     float64
		exact     string
		text      string
		tolerance string
	}{
		{1000, "1000", "1000", "0.5"},
		{25.1327412287, "25.1327412287", "25.13", "0.005"},
		{907291.958356732, "907291.958356732", "907300", "50"},
		{1336300.57099905, "1336300.57099905", "1336000", "500"},
		{0.000012345678, "0.000012345678", "0.00001235", "0.000000005"},
		{1e-9, "0.000000001", "0.000000001", "0.0000000000005"},
		{2, "2", "2", "0.0005"},
		{5, "5", "5", "0.0005"},
		{-1, "-1", "-1", "0.0005"},
		{10, "10", "10", "0.005"},
		{0.5, "0.5", "0.5", "0.00005"},
		{0.00012, "0.00012", "0.00012", "0.00000005"},
		// The stated place is that of the projected value, not of the input.
		{9.9999, "9.9999", "10", "0.005"},
	}
	for _, testCase := range cases {
		if exact := exactAnswerText(testCase.value); exact != testCase.exact {
			t.Fatalf("%v exact text is %q, want %q", testCase.value, exact, testCase.exact)
		}
		text := canonicalAnswerText(testCase.value)
		tolerance := shared.HalfUnitDecimalText(testCase.value, shared.AnswerSignificantFigures)
		if text != testCase.text {
			t.Fatalf("%v projects as %q, want %q", testCase.value, text, testCase.text)
		}
		if strings.ContainsAny(text, "eE") || strings.ContainsAny(tolerance, "eE") {
			t.Fatalf("%v kept an exponent in %q or %q", testCase.value, text, tolerance)
		}
		if tolerance != testCase.tolerance {
			t.Fatalf("%v tolerance is %q, want %q", testCase.value, tolerance, testCase.tolerance)
		}
	}
}

// TestAnswerToleranceTracksTheStatedPrecision pins the B3 regression: at four
// significant figures no tolerance exceeds 0.05% of the projected answer it grades,
// so a coarse printed place cannot widen the grader.
func TestAnswerToleranceTracksTheStatedPrecision(t *testing.T) {
	for _, value := range []float64{1, 2, 5, 9.9999, 10, 123.4, 0.001, 1e6, -25.13} {
		tolerance, err := strconv.ParseFloat(shared.HalfUnitDecimalText(value, shared.AnswerSignificantFigures), 64)
		if err != nil {
			t.Fatalf("%v tolerance does not parse: %v", value, err)
		}
		projected, err := strconv.ParseFloat(canonicalAnswerText(value), 64)
		if err != nil {
			t.Fatalf("%v projected text does not parse: %v", value, err)
		}
		limit := 0.0005 * math.Abs(projected)
		if tolerance > limit {
			t.Fatalf("%v tolerance is %v, which exceeds 0.05%% of the answer (%v)", value, tolerance, limit)
		}
	}
}

// TestSameAnswerPrecision pins the same_answer comparison: a coordinate
// compares componentwise at four significant figures, and a material change
// keeps its sign, so a cut and an add are different answers.
func TestSameAnswerPrecision(t *testing.T) {
	left := iocontracts.Point3D{X: 1.234567, Y: -10, Z: 0.0000000001}
	right := iocontracts.Point3D{X: 1.234568, Y: -10, Z: 0}
	if pointKey(left) != pointKey(right) {
		t.Fatalf("two points that agree at four significant figures compare unequal: %q vs %q", pointKey(left), pointKey(right))
	}
	third := iocontracts.Point3D{X: 1.24, Y: -10, Z: 0}
	if pointKey(left) == pointKey(third) {
		t.Fatalf("a point differing in one component compares equal")
	}
	if canonicalAnswerText(-25.1327) != "-25.13" {
		t.Fatalf("a material change lost its sign: %q", canonicalAnswerText(-25.1327))
	}
	if canonicalAnswerText(-25.1327) == canonicalAnswerText(25.1327) {
		t.Fatalf("a cut and an add compare equal")
	}
}
