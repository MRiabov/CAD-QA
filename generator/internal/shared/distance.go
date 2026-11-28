package shared

import (
	"fmt"
	"math"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// DerivedDistanceRuleVersion names the exact rule that evaluates a derived
// distance. It is part of the 03b constructor identity, so a rule change makes a
// new task from the same graph instead of reinterpreting an accepted one
// (DS-REQ-40).
const DerivedDistanceRuleVersion = "cadqa-derived-distance-v1"

// DistanceForm is the P0 shape of a derived distance. The form is also the
// suffix of the must-extract cell identity `derived:distance@<form>`.
type DistanceForm string

const (
	// DistanceFormVertexVertex is the distance between two vertices.
	DistanceFormVertexVertex DistanceForm = "vertex-vertex"
	// DistanceFormVertexEdge is the distance between a vertex and a straight
	// edge.
	DistanceFormVertexEdge DistanceForm = "vertex-edge"
	// DistanceFormEdgeEdge is the distance between two straight edges.
	DistanceFormEdgeEdge DistanceForm = "edge-edge"
)

// PointPointDistance returns the Euclidean distance between two points. It is
// exact in the stored coordinates, with no kernel call.
func PointPointDistance(left, right iocontracts.Point3D) float64 {
	return vectorLength(subtractPoints(right, left))
}

// PointSegmentDistance returns the shortest distance from a point to a straight
// segment. The closest point is the perpendicular foot when it falls on the
// segment, and the nearer endpoint otherwise. A zero-length segment is a graph
// defect and is rejected.
func PointSegmentDistance(point, start, end iocontracts.Point3D) (float64, error) {
	segment := subtractPoints(end, start)
	segmentLengthSquared := dotVector(segment, segment)
	if segmentLengthSquared < zeroVectorTolerance*zeroVectorTolerance {
		return 0, fmt.Errorf("segment has zero length")
	}
	toPoint := subtractPoints(point, start)
	position := dotVector(toPoint, segment) / segmentLengthSquared
	position = math.Max(0, math.Min(1, position))
	closest := addPoints(start, scaleVector(segment, position))
	return vectorLength(subtractPoints(point, closest)), nil
}

// SegmentSegmentDistance returns the shortest distance between two straight
// segments. It is 0 when they intersect or touch. A zero-length segment is a
// graph defect and is rejected.
func SegmentSegmentDistance(
	leftStart, leftEnd, rightStart, rightEnd iocontracts.Point3D,
) (float64, error) {
	left := subtractPoints(leftEnd, leftStart)
	right := subtractPoints(rightEnd, rightStart)
	between := subtractPoints(leftStart, rightStart)
	leftLengthSquared := dotVector(left, left)
	rightLengthSquared := dotVector(right, right)
	if leftLengthSquared < zeroVectorTolerance*zeroVectorTolerance {
		return 0, fmt.Errorf("left segment has zero length")
	}
	if rightLengthSquared < zeroVectorTolerance*zeroVectorTolerance {
		return 0, fmt.Errorf("right segment has zero length")
	}

	leftPosition := 0.0
	rightPosition := 0.0

	leftDotRight := dotVector(left, right)
	leftDotBetween := dotVector(left, between)
	rightDotBetween := dotVector(right, between)

	denominator := leftLengthSquared*rightLengthSquared - leftDotRight*leftDotRight
	if math.Abs(denominator) > zeroVectorTolerance {
		leftPosition = clampUnit(
			(leftDotRight*rightDotBetween - leftDotBetween*rightLengthSquared) / denominator,
		)
	}
	rightPosition = (leftDotRight*leftPosition + rightDotBetween) / rightLengthSquared
	if rightPosition < 0 {
		rightPosition = 0
		leftPosition = clampUnit(-leftDotBetween / leftLengthSquared)
	} else if rightPosition > 1 {
		rightPosition = 1
		leftPosition = clampUnit((leftDotRight - leftDotBetween) / leftLengthSquared)
	}

	leftClosest := addPoints(leftStart, scaleVector(left, leftPosition))
	rightClosest := addPoints(rightStart, scaleVector(right, rightPosition))
	return vectorLength(subtractPoints(leftClosest, rightClosest)), nil
}

func clampUnit(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}

func subtractPoints(left, right iocontracts.Point3D) iocontracts.Vector3D {
	return iocontracts.Vector3D{
		X: left.X - right.X,
		Y: left.Y - right.Y,
		Z: left.Z - right.Z,
	}
}

func addPoints(point iocontracts.Point3D, vector iocontracts.Vector3D) iocontracts.Point3D {
	return iocontracts.Point3D{
		X: point.X + vector.X,
		Y: point.Y + vector.Y,
		Z: point.Z + vector.Z,
	}
}

func scaleVector(vector iocontracts.Vector3D, factor float64) iocontracts.Vector3D {
	return iocontracts.Vector3D{
		X: vector.X * factor,
		Y: vector.Y * factor,
		Z: vector.Z * factor,
	}
}

func dotVector(left, right iocontracts.Vector3D) float64 {
	return left.X*right.X + left.Y*right.Y + left.Z*right.Z
}

func vectorLength(vector iocontracts.Vector3D) float64 {
	return math.Hypot(math.Hypot(vector.X, vector.Y), vector.Z)
}
