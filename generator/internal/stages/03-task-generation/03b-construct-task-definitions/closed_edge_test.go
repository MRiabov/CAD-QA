package construct_task_definitions

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestClosedEdgeIsNotAPositionCandidate pins DS-REQ-56 on the Position
// candidates: a closed edge is not a Position candidate, while an open edge of
// the same state is. The closed edge stays a Length candidate and an Identity
// candidate, because those readings use the full edge or the entity itself.
func TestClosedEdgeIsNotAPositionCandidate(t *testing.T) {
	t.Parallel()
	graph, _ := syntheticGraph(t, nil)
	stateID := graph.finalStateID()

	addEdge := func(closed bool, centroid iocontracts.Point3D) uuid.UUID {
		key := uuid.New()
		graph.nodes[key] = iocontracts.CADGraphEntity{
			ProgramID:          graph.programID,
			GraphSchemaVersion: graph.schemaVersion,
			EntityKey:          key,
			EntityType:         iocontracts.CADGraphEntityEdge,
			LocalID:            key.String(),
			StateID:            &stateID,
			Label:              key.String(),
			Attributes: iocontracts.CADGraphEntityAttributes{
				Edge: &iocontracts.EdgeAttributes{IsClosed: closed},
			},
		}
		graph.byEntityType[iocontracts.CADGraphEntityEdge] = append(
			graph.byEntityType[iocontracts.CADGraphEntityEdge], key)
		graph.measurements[measurementKey{subject: key, measurementKind: iocontracts.MeasureCentroid}] = iocontracts.GraphMeasurement{
			ProgramID:        graph.programID,
			MeasurementID:    uuid.New(),
			SubjectEntityKey: key,
			MeasurementType:  iocontracts.MeasureCentroid,
			Value: iocontracts.MeasurementValue{
				ValueKind: iocontracts.MeasurementValuePoint,
				Point:     &centroid,
			},
			Unit: iocontracts.UnitMillimetre,
		}
		length := 10.0
		graph.measurements[measurementKey{subject: key, measurementKind: iocontracts.MeasureLength}] = iocontracts.GraphMeasurement{
			ProgramID:        graph.programID,
			MeasurementID:    uuid.New(),
			SubjectEntityKey: key,
			MeasurementType:  iocontracts.MeasureLength,
			Value: iocontracts.MeasurementValue{
				ValueKind: iocontracts.MeasurementValueScalar,
				Scalar:    &length,
			},
			Unit: iocontracts.UnitMillimetre,
		}
		return key
	}

	open := addEdge(false, iocontracts.Point3D{X: 1})
	closed := addEdge(true, iocontracts.Point3D{Z: -2})

	position, err := projectAnswers(graph, iocontracts.TargetEdge, iocontracts.AnswerPosition, iocontracts.FormatCoordinate)
	if err != nil {
		t.Fatalf("project edge positions: %v", err)
	}
	if position.size() != 1 {
		t.Fatalf("Position candidates = %d, want only the open edge", position.size())
	}
	if position.rows[0].entityKey != open {
		t.Fatalf("Position candidate = %s, want the open edge %s", position.rows[0].entityKey, open)
	}

	length, err := projectAnswers(graph, iocontracts.TargetEdge, iocontracts.AnswerLength, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project edge lengths: %v", err)
	}
	if length.size() != 2 {
		t.Fatalf("Length candidates = %d, want both edges", length.size())
	}
	if length.indexOf(closed) < 0 {
		t.Fatalf("the closed edge %s is not a Length candidate", closed)
	}

	identity, err := projectAnswers(graph, iocontracts.TargetEdge, iocontracts.AnswerIdentity, iocontracts.FormatMultipleChoice)
	if err != nil {
		t.Fatalf("project edge identities: %v", err)
	}
	if identity.indexOf(closed) < 0 {
		t.Fatalf("the closed edge %s is not an Identity candidate", closed)
	}
}

// TestClosedEdgePositionProgramHasNoPositionCandidate is the regression for the
// 2026-12-04 review. The program builds two stacked cylinders; the cskHole is a
// no-op, so the final state's non-seam edges are four closed circles. The edge
// Position cell has no answerable candidate, while the edge Length cell keeps
// all four.
func TestClosedEdgePositionProgramHasNoPositionCandidate(t *testing.T) {
	parallelGraphTest(t)
	program := "import cadquery as cq\n\n" +
		"wp1 = cq.Workplane(\"XY\", origin=(0, 0, -31))\n" +
		"wp2 = wp1.circle(100)\n" +
		"wp3 = wp2.extrude(24)\n" +
		"wp4 = wp3.faces(\">Z\")\n" +
		"wp5 = wp4.workplane()\n" +
		"wp6 = wp5.circle(26)\n" +
		"wp7 = wp6.extrude(39)\n" +
		"wp8 = wp7.faces(\">Z\")\n" +
		"wp9 = wp8.workplane()\n" +
		"wp10 = wp9.pushPoints([[63, 0], [0, 63], [-63, 0], [0, -63]])\n" +
		"wp11 = wp10.cskHole(23, 42, 116, 24)\n" +
		"result = wp11\n"
	graphDirectory, programInfo := buildGraph(t, program)
	graph, err := loadGraph(graphDirectory, programInfo.ProgramID, programInfo.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}

	if _, err := projectAnswers(graph, iocontracts.TargetEdge, iocontracts.AnswerPosition, iocontracts.FormatCoordinate); !errors.Is(err, errNoAnswerableCandidate) {
		t.Fatalf("edge Position projection returned %v, want errNoAnswerableCandidate", err)
	}

	length, err := projectAnswers(graph, iocontracts.TargetEdge, iocontracts.AnswerLength, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project edge lengths: %v", err)
	}
	if length.size() != 4 {
		t.Fatalf("Length candidates = %d, want the four closed circles", length.size())
	}
	for _, row := range length.rows {
		edge := graph.nodes[row.entityKey].Attributes.Edge
		if edge == nil || !edge.IsClosed {
			t.Fatalf("Length candidate %s is not a closed edge", row.entityKey)
		}
	}
}
