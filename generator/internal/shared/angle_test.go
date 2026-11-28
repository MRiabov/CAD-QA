package shared

import (
	"math"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestAngleBetweenVectors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		left  iocontracts.Vector3D
		right iocontracts.Vector3D
		want  float64
	}{
		{name: "same", left: iocontracts.Vector3D{Z: 1}, right: iocontracts.Vector3D{Z: 1}, want: 0},
		{name: "orthogonal", left: iocontracts.Vector3D{Z: 1}, right: iocontracts.Vector3D{X: 1}, want: 90},
		{name: "opposite", left: iocontracts.Vector3D{Z: 1}, right: iocontracts.Vector3D{Z: -1}, want: 180},
		{name: "diagonal", left: iocontracts.Vector3D{X: 1}, right: iocontracts.Vector3D{X: 1, Y: 1}, want: 45},
		{
			name:  "unnormalized inputs",
			left:  iocontracts.Vector3D{Z: 2},
			right: iocontracts.Vector3D{X: 3, Z: 3},
			want:  45,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := AngleBetweenVectors(test.left, test.right)
			if err != nil {
				t.Fatalf("AngleBetweenVectors: %v", err)
			}
			if math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("angle = %.12f, want %.12f", got, test.want)
			}
			reversed, err := AngleBetweenVectors(test.right, test.left)
			if err != nil {
				t.Fatalf("AngleBetweenVectors reversed: %v", err)
			}
			if math.Abs(reversed-got) > 1e-12 {
				t.Fatalf("angle is not symmetric: %.12f vs %.12f", got, reversed)
			}
		})
	}
}

func TestAngleBetweenVectorsNearDegenerate(t *testing.T) {
	t.Parallel()
	// atan2(|a x b|, a . b) keeps this angle; acos(a . b) would round it to 0.
	left := iocontracts.Vector3D{X: 1}
	right := iocontracts.Vector3D{X: 1, Y: 1e-7}
	want := 1e-7 * 180 / math.Pi
	got, err := AngleBetweenVectors(left, right)
	if err != nil {
		t.Fatalf("AngleBetweenVectors: %v", err)
	}
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("angle = %.12g degrees, want %.12g", got, want)
	}
}

func TestAngleBetweenVectorsRejectsZero(t *testing.T) {
	t.Parallel()
	if _, err := AngleBetweenVectors(iocontracts.Vector3D{}, iocontracts.Vector3D{Z: 1}); err == nil {
		t.Fatal("a zero direction must be rejected")
	}
}

func TestAcuteAngleBetweenLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		left  iocontracts.Vector3D
		right iocontracts.Vector3D
		want  float64
	}{
		{name: "same line", left: iocontracts.Vector3D{X: 1}, right: iocontracts.Vector3D{X: -1}, want: 0},
		{name: "perpendicular", left: iocontracts.Vector3D{X: 1}, right: iocontracts.Vector3D{Y: 1}, want: 90},
		{name: "forty five", left: iocontracts.Vector3D{X: 1}, right: iocontracts.Vector3D{X: -1, Y: 1}, want: 45},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := AcuteAngleBetweenLines(test.left, test.right)
			if err != nil {
				t.Fatalf("AcuteAngleBetweenLines: %v", err)
			}
			if math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("angle = %.12f, want %.12f", got, test.want)
			}
			if got < 0 || got > 90 {
				t.Fatalf("angle %.12f is outside [0, 90]", got)
			}
		})
	}
}

func TestFaceAxisAngle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		normal iocontracts.Vector3D
		axis   ProgramAxis
		want   float64
	}{
		{normal: iocontracts.Vector3D{Z: 1}, axis: AxisPlusZ, want: 0},
		{normal: iocontracts.Vector3D{Z: 1}, axis: AxisMinusZ, want: 180},
		{normal: iocontracts.Vector3D{Z: 1}, axis: AxisPlusX, want: 90},
		{normal: iocontracts.Vector3D{X: 1}, axis: AxisMinusX, want: 180},
	}
	for _, test := range tests {
		got, err := FaceAxisAngle(test.normal, test.axis)
		if err != nil {
			t.Fatalf("FaceAxisAngle(%v, %s): %v", test.normal, test.axis, err)
		}
		if math.Abs(got-test.want) > 1e-9 {
			t.Fatalf("FaceAxisAngle(%v, %s) = %.12f, want %.12f", test.normal, test.axis, got, test.want)
		}
	}
	if _, err := FaceAxisAngle(iocontracts.Vector3D{Z: 1}, ProgramAxis("+w")); err == nil {
		t.Fatal("an unknown program axis must be rejected")
	}
}

func TestEdgeEdgeAngle(t *testing.T) {
	t.Parallel()
	origin := iocontracts.Point3D{}
	tests := []struct {
		name                 string
		leftStart, leftEnd   iocontracts.Point3D
		rightStart, rightEnd iocontracts.Point3D
		want                 float64
	}{
		{
			name:      "perpendicular",
			leftStart: origin, leftEnd: iocontracts.Point3D{X: 2},
			rightStart: origin, rightEnd: iocontracts.Point3D{Y: 3},
			want: 90,
		},
		{
			name:      "same line",
			leftStart: origin, leftEnd: iocontracts.Point3D{X: 2},
			rightStart: iocontracts.Point3D{X: 5}, rightEnd: iocontracts.Point3D{X: 1},
			want: 0,
		},
		{
			name:      "diagonal",
			leftStart: origin, leftEnd: iocontracts.Point3D{X: 1},
			rightStart: origin, rightEnd: iocontracts.Point3D{X: 1, Y: 1},
			want: 45,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := EdgeEdgeAngle(test.leftStart, test.leftEnd, test.rightStart, test.rightEnd)
			if err != nil {
				t.Fatalf("EdgeEdgeAngle: %v", err)
			}
			if math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("angle = %.12f, want %.12f", got, test.want)
			}
			if got < 0 || got > 90 {
				t.Fatalf("angle %.12f is outside [0, 90]", got)
			}
		})
	}
}

func TestEdgeEdgeAngleRejectsZeroLengthEdge(t *testing.T) {
	t.Parallel()
	point := iocontracts.Point3D{X: 1, Y: 2, Z: 3}
	if _, err := EdgeEdgeAngle(point, point, iocontracts.Point3D{}, iocontracts.Point3D{X: 1}); err == nil {
		t.Fatal("a zero-length edge must be rejected")
	}
}

func TestProgramAxisVector(t *testing.T) {
	t.Parallel()
	tests := map[ProgramAxis]iocontracts.Vector3D{
		AxisPlusX:  {X: 1},
		AxisMinusX: {X: -1},
		AxisPlusY:  {Y: 1},
		AxisMinusY: {Y: -1},
		AxisPlusZ:  {Z: 1},
		AxisMinusZ: {Z: -1},
	}
	for axis, want := range tests {
		got, err := axis.Vector()
		if err != nil {
			t.Fatalf("Vector(%s): %v", axis, err)
		}
		if got != want {
			t.Fatalf("Vector(%s) = %v, want %v", axis, got, want)
		}
	}
}
