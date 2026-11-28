package shared

import (
	"math"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestPointPointDistance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		left  iocontracts.Point3D
		right iocontracts.Point3D
		want  float64
	}{
		{name: "three four five", left: iocontracts.Point3D{}, right: iocontracts.Point3D{X: 3, Y: 4}, want: 5},
		{name: "same point", left: iocontracts.Point3D{X: 1, Y: 2, Z: 3}, right: iocontracts.Point3D{X: 1, Y: 2, Z: 3}, want: 0},
		{name: "three dimensions", left: iocontracts.Point3D{}, right: iocontracts.Point3D{X: 1, Y: 2, Z: 2}, want: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got := PointPointDistance(test.left, test.right)
			if math.Abs(got-test.want) > 1e-12 {
				t.Fatalf("distance = %.12f, want %.12f", got, test.want)
			}
			if reversed := PointPointDistance(test.right, test.left); math.Abs(reversed-got) > 1e-12 {
				t.Fatalf("distance is not symmetric: %.12f vs %.12f", got, reversed)
			}
		})
	}
}

func TestPointSegmentDistance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		point iocontracts.Point3D
		start iocontracts.Point3D
		end   iocontracts.Point3D
		want  float64
	}{
		{
			name:  "perpendicular foot inside",
			point: iocontracts.Point3D{},
			start: iocontracts.Point3D{X: 1, Y: -1},
			end:   iocontracts.Point3D{X: 1, Y: 1},
			want:  1,
		},
		{
			name:  "foot before start",
			point: iocontracts.Point3D{X: -1},
			start: iocontracts.Point3D{Y: -1},
			end:   iocontracts.Point3D{Y: 1},
			want:  1,
		},
		{
			name:  "foot after end",
			point: iocontracts.Point3D{X: 2},
			start: iocontracts.Point3D{Y: -1},
			end:   iocontracts.Point3D{Y: 1},
			want:  2,
		},
		{
			name:  "point on segment",
			point: iocontracts.Point3D{},
			start: iocontracts.Point3D{Y: -1},
			end:   iocontracts.Point3D{Y: 1},
			want:  0,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := PointSegmentDistance(test.point, test.start, test.end)
			if err != nil {
				t.Fatalf("PointSegmentDistance: %v", err)
			}
			if math.Abs(got-test.want) > 1e-12 {
				t.Fatalf("distance = %.12f, want %.12f", got, test.want)
			}
		})
	}
}

func TestPointSegmentDistanceRejectsDegenerateSegment(t *testing.T) {
	t.Parallel()
	point := iocontracts.Point3D{X: 1, Y: 2}
	if _, err := PointSegmentDistance(point, iocontracts.Point3D{}, iocontracts.Point3D{}); err == nil {
		t.Fatal("a zero-length segment must be rejected")
	}
}

func TestSegmentSegmentDistance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                 string
		leftStart, leftEnd   iocontracts.Point3D
		rightStart, rightEnd iocontracts.Point3D
		want                 float64
	}{
		{
			name:       "parallel",
			leftStart:  iocontracts.Point3D{},
			leftEnd:    iocontracts.Point3D{X: 1},
			rightStart: iocontracts.Point3D{Y: 1},
			rightEnd:   iocontracts.Point3D{X: 1, Y: 1},
			want:       1,
		},
		{
			name:       "crossing",
			leftStart:  iocontracts.Point3D{},
			leftEnd:    iocontracts.Point3D{X: 1},
			rightStart: iocontracts.Point3D{X: 0.5, Y: -1},
			rightEnd:   iocontracts.Point3D{X: 0.5, Y: 1},
			want:       0,
		},
		{
			name:       "skew",
			leftStart:  iocontracts.Point3D{},
			leftEnd:    iocontracts.Point3D{X: 1},
			rightStart: iocontracts.Point3D{Y: 1, Z: 1},
			rightEnd:   iocontracts.Point3D{X: 1, Y: 1, Z: 1},
			want:       math.Sqrt2,
		},
		{
			name:       "touching at endpoint",
			leftStart:  iocontracts.Point3D{},
			leftEnd:    iocontracts.Point3D{X: 1},
			rightStart: iocontracts.Point3D{X: 1},
			rightEnd:   iocontracts.Point3D{X: 1, Y: 1},
			want:       0,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := SegmentSegmentDistance(test.leftStart, test.leftEnd, test.rightStart, test.rightEnd)
			if err != nil {
				t.Fatalf("SegmentSegmentDistance: %v", err)
			}
			if math.Abs(got-test.want) > 1e-12 {
				t.Fatalf("distance = %.12f, want %.12f", got, test.want)
			}
			reversed, err := SegmentSegmentDistance(test.rightStart, test.rightEnd, test.leftStart, test.leftEnd)
			if err != nil {
				t.Fatalf("SegmentSegmentDistance reversed: %v", err)
			}
			if math.Abs(reversed-got) > 1e-12 {
				t.Fatalf("distance is not symmetric: %.12f vs %.12f", got, reversed)
			}
		})
	}
}

func TestSegmentSegmentDistanceRejectsDegenerateSegment(t *testing.T) {
	t.Parallel()
	point := iocontracts.Point3D{X: 1, Y: 2}
	if _, err := SegmentSegmentDistance(point, point, iocontracts.Point3D{}, iocontracts.Point3D{X: 1}); err == nil {
		t.Fatal("a zero-length left segment must be rejected")
	}
	if _, err := SegmentSegmentDistance(iocontracts.Point3D{}, iocontracts.Point3D{X: 1}, point, point); err == nil {
		t.Fatal("a zero-length right segment must be rejected")
	}
}
