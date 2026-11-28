package shared

import (
	"fmt"
	"math"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// DerivedAngleRuleVersion names the exact rule that evaluates a derived angle.
// It is part of the constructor identity, so a rule change makes a new task from
// the same graph instead of reinterpreting an accepted one (DS-REQ-39).
//
// The rule lives here, not in a pipeline package, because 02c's completeness
// check, 03b's clue and answer evaluation, and 05's recheck must all read the
// same functions; a copy in each package would let the rule drift.
const DerivedAngleRuleVersion = "cadqa-derived-angle-v1"

// AngleForm is the P0 shape of a derived angle. The form is also the suffix of
// the must-extract cell identity `derived:angle@<form>`.
type AngleForm string

const (
	// AngleFormFaceFace is the angle between two planar faces' outward normals.
	AngleFormFaceFace AngleForm = "face-face"
	// AngleFormFaceAxis is the angle between a planar face's outward normal and
	// a directed program axis.
	AngleFormFaceAxis AngleForm = "face-axis"
	// AngleFormEdgeEdge is the acute angle between two straight edges.
	AngleFormEdgeEdge AngleForm = "edge-edge"
)

// ProgramAxis is a directed program axis. The sign is part of the direction: +z
// and -z are different labels (DS-REQ-30).
type ProgramAxis string

const (
	AxisPlusX  ProgramAxis = "+x"
	AxisMinusX ProgramAxis = "-x"
	AxisPlusY  ProgramAxis = "+y"
	AxisMinusY ProgramAxis = "-y"
	AxisPlusZ  ProgramAxis = "+z"
	AxisMinusZ ProgramAxis = "-z"
)

// zeroVectorTolerance rejects a direction that carries no orientation. It is
// far below the graph's 1e-6 relative geometric tolerance, so a real direction
// is never rejected by it.
const zeroVectorTolerance = 1e-12

// AngleBetweenVectors returns the undirected angle between two vectors in
// degrees, in [0, 180]. It normalizes both inputs, so an unnormalized normal is
// not a defect. It uses atan2(|a x b|, a . b) rather than acos(a . b): acos is
// ill-conditioned near 0 and 180 degrees, where the answer would lose precision.
func AngleBetweenVectors(left, right iocontracts.Vector3D) (float64, error) {
	leftUnit, err := unitVector(left)
	if err != nil {
		return 0, fmt.Errorf("left angle operand: %w", err)
	}
	rightUnit, err := unitVector(right)
	if err != nil {
		return 0, fmt.Errorf("right angle operand: %w", err)
	}

	dot := leftUnit.X*rightUnit.X + leftUnit.Y*rightUnit.Y + leftUnit.Z*rightUnit.Z
	cross := iocontracts.Vector3D{
		X: leftUnit.Y*rightUnit.Z - leftUnit.Z*rightUnit.Y,
		Y: leftUnit.Z*rightUnit.X - leftUnit.X*rightUnit.Z,
		Z: leftUnit.X*rightUnit.Y - leftUnit.Y*rightUnit.X,
	}
	crossLength := math.Hypot(math.Hypot(cross.X, cross.Y), cross.Z)
	return math.Atan2(crossLength, dot) * 180 / math.Pi, nil
}

// AcuteAngleBetweenLines returns the acute angle between two lines in degrees,
// in [0, 90]. Two edges are compared as lines, so the direction sign does not
// matter.
func AcuteAngleBetweenLines(left, right iocontracts.Vector3D) (float64, error) {
	angle, err := AngleBetweenVectors(left, right)
	if err != nil {
		return 0, err
	}
	if angle > 90 {
		angle = 180 - angle
	}
	return angle, nil
}

// EdgeDirection returns the direction of a straight edge from its start to its
// end. It is not normalized; the angle functions normalize it.
func EdgeDirection(start, end iocontracts.Point3D) (iocontracts.Vector3D, error) {
	direction := iocontracts.Vector3D{
		X: end.X - start.X,
		Y: end.Y - start.Y,
		Z: end.Z - start.Z,
	}
	if _, err := unitVector(direction); err != nil {
		return iocontracts.Vector3D{}, fmt.Errorf("edge direction: %w", err)
	}
	return direction, nil
}

// FaceFaceAngle is the angle between two planar faces' outward normals, in
// degrees, in [0, 180].
func FaceFaceAngle(left, right iocontracts.Vector3D) (float64, error) {
	return AngleBetweenVectors(left, right)
}

// FaceAxisAngle is the angle between a planar face's outward normal and a
// directed program axis, in degrees, in [0, 180]. The axis sign is significant.
func FaceAxisAngle(normal iocontracts.Vector3D, axis ProgramAxis) (float64, error) {
	axisVector, err := axis.Vector()
	if err != nil {
		return 0, err
	}
	return AngleBetweenVectors(normal, axisVector)
}

// EdgeEdgeAngle is the acute angle between two straight edges, in degrees, in
// [0, 90].
func EdgeEdgeAngle(leftStart, leftEnd, rightStart, rightEnd iocontracts.Point3D) (float64, error) {
	left, err := EdgeDirection(leftStart, leftEnd)
	if err != nil {
		return 0, fmt.Errorf("left edge: %w", err)
	}
	right, err := EdgeDirection(rightStart, rightEnd)
	if err != nil {
		return 0, fmt.Errorf("right edge: %w", err)
	}
	return AcuteAngleBetweenLines(left, right)
}

// Vector returns the unit vector of a directed program axis.
func (axis ProgramAxis) Vector() (iocontracts.Vector3D, error) {
	switch axis {
	case AxisPlusX:
		return iocontracts.Vector3D{X: 1}, nil
	case AxisMinusX:
		return iocontracts.Vector3D{X: -1}, nil
	case AxisPlusY:
		return iocontracts.Vector3D{Y: 1}, nil
	case AxisMinusY:
		return iocontracts.Vector3D{Y: -1}, nil
	case AxisPlusZ:
		return iocontracts.Vector3D{Z: 1}, nil
	case AxisMinusZ:
		return iocontracts.Vector3D{Z: -1}, nil
	default:
		return iocontracts.Vector3D{}, fmt.Errorf("unknown program axis %q", axis)
	}
}

func unitVector(vector iocontracts.Vector3D) (iocontracts.Vector3D, error) {
	length := math.Hypot(math.Hypot(vector.X, vector.Y), vector.Z)
	if length < zeroVectorTolerance {
		return iocontracts.Vector3D{}, fmt.Errorf("direction has zero length")
	}
	return iocontracts.Vector3D{
		X: vector.X / length,
		Y: vector.Y / length,
		Z: vector.Z / length,
	}, nil
}
