package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestCanonicalAnswerNumber pins DS-REQ-14: four significant figures and half a
// unit in the last stated place. The expected text is Python's format(value, ".4g"),
// which the task-construction oracle prelude uses.
func TestCanonicalAnswerNumber(t *testing.T) {
	cases := []struct {
		value     float64
		text      string
		tolerance string
	}{
		{1000, "1000", "0.5"},
		{25.1327412287, "25.13", "0.005"},
		{907291.958356732, "9.073e+05", "50"},
		{1336300.57099905, "1.336e+06", "500"},
		{0.000012345678, "1.235e-05", "0.000000005"},
	}
	for _, testCase := range cases {
		text := canonicalAnswerText(testCase.value)
		tolerance := halfUnitText(text)
		if text != testCase.text {
			t.Fatalf("%v formats as %q, want %q", testCase.value, text, testCase.text)
		}
		if tolerance != testCase.tolerance {
			t.Fatalf("%v tolerance is %q, want %q", testCase.value, tolerance, testCase.tolerance)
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
