package construct_task_definitions

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestCanonicalAnswerNumber pins DS-REQ-14: four significant figures, plain
// decimal text with no exponent, and half a unit in the last place the stated
// precision reaches. The expected text is the Python oracle prelude's `canon`,
// which formats at `.4g` and then writes the digits in full. The tolerance
// comes from the rounded value, never from the printed text, so a value whose
// zeros canonical text strips still states a fourth significant figure.
func TestCanonicalAnswerNumber(t *testing.T) {
	cases := []struct {
		value     float64
		text      string
		tolerance string
	}{
		{1000, "1000", "0.5"},
		{25.1327412287, "25.13", "0.005"},
		{907291.958356732, "907300", "50"},
		{1336300.57099905, "1336000", "500"},
		{0.000012345678, "0.00001235", "0.000000005"},
		{1e-9, "0.000000001", "0.0000000000005"},
		{2, "2", "0.0005"},
		{5, "5", "0.0005"},
		{-1, "-1", "0.0005"},
		{10, "10", "0.005"},
		{0.5, "0.5", "0.00005"},
		{0.00012, "0.00012", "0.00000005"},
		// The stated place is that of the rounded value, not of the input.
		{9.9999, "10", "0.005"},
	}
	for _, testCase := range cases {
		text := canonicalAnswerText(testCase.value)
		tolerance := toleranceText(testCase.value)
		if text != testCase.text {
			t.Fatalf("%v formats as %q, want %q", testCase.value, text, testCase.text)
		}
		if strings.ContainsAny(text, "eE") {
			t.Fatalf("%v kept an exponent in %q", testCase.value, text)
		}
		if tolerance != testCase.tolerance {
			t.Fatalf("%v tolerance is %q, want %q", testCase.value, tolerance, testCase.tolerance)
		}
	}
}

// TestAnswerToleranceTracksTheStatedPrecision pins the B3 regression: at four
// significant figures no tolerance exceeds 0.05% of the answer it grades, so a
// coarse printed place cannot widen the grader. The bound is measured against
// the rounded answer, which is what the dataset stores.
func TestAnswerToleranceTracksTheStatedPrecision(t *testing.T) {
	for _, value := range []float64{1, 2, 5, 9.9999, 10, 123.4, 0.001, 1e6, -25.13} {
		text := toleranceText(value)
		tolerance, err := strconv.ParseFloat(text, 64)
		if err != nil {
			t.Fatalf("%v tolerance %q does not parse: %v", value, text, err)
		}
		rounded, err := strconv.ParseFloat(canonicalAnswerText(value), 64)
		if err != nil {
			t.Fatalf("%v canonical text does not parse: %v", value, err)
		}
		limit := 0.0005 * math.Abs(rounded)
		if tolerance > limit {
			t.Fatalf("%v tolerance is %q, which exceeds 0.05%% of the answer (%v)", value, text, limit)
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
	// A coordinate carries one tolerance, the coarsest of its components. Here
	// Y = -10 states the hundredths place (0.005) while Z states a far finer
	// one, and the printed Z at answer precision is "0".
	if tolerance := coarsestToleranceText(left.X, left.Y, left.Z); tolerance != "0.005" {
		t.Fatalf("point tolerance is %q, want %q", tolerance, "0.005")
	}
	box := iocontracts.BoundingBox{
		Min: iocontracts.Point3D{X: 0, Y: -1, Z: 0.5},
		Max: iocontracts.Point3D{X: 1.5, Y: 2, Z: 3},
	}
	if tolerance := coarsestToleranceText(
		box.Min.X, box.Min.Y, box.Min.Z, box.Max.X, box.Max.Y, box.Max.Z,
	); tolerance != "0.0005" {
		t.Fatalf("bounding-box tolerance is %q, want %q", tolerance, "0.0005")
	}
}
