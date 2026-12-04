package construct_task_definitions

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestSeamArtifactsAreNotCandidates pins the task-layer seam filter. Each case
// is a box with one through hole, so the final solid has fifteen B-rep edges,
// one of them the hole's seam, and ten vertices, two of them the seam's
// endpoints. The candidate sets keep every other edge and vertex, including the
// eight box corners.
//
// The drafted case is the periodic-face generality check: a tapered hole is a
// cone rather than a cylinder, and the filter reads the graph's face incidence
// rather than the geometric type of the face, so the seam disappears from the
// answer candidate set the same way.
func TestSeamArtifactsAreNotCandidates(t *testing.T) {
	parallelGraphTest(t)
	cases := []struct {
		name     string
		program  string
		edges    int
		vertices int
	}{
		{
			name: "straight through hole",
			program: "import cadquery as cq\n\n" +
				"wp = cq.Workplane(\"XY\")\n" +
				"box = wp.box(10, 20, 5)\n" +
				"wp2 = cq.Workplane(\"XY\")\n" +
				"circle = wp2.circle(2)\n" +
				"hole = circle.extrude(10)\n" +
				"result = box.cut(hole)\n",
			edges:    14,
			vertices: 8,
		},
		{
			name: "drafted through hole",
			program: "import cadquery as cq\n\n" +
				"wp = cq.Workplane(\"XY\")\n" +
				"box = wp.box(10, 20, 5)\n" +
				"base = cq.Workplane(\"XY\")\n" +
				"lower_plane = base.workplane(offset=-3)\n" +
				"profile = lower_plane.circle(2)\n" +
				"upper_plane = profile.workplane(offset=6)\n" +
				"upper = upper_plane.circle(3)\n" +
				"hole = upper.loft()\n" +
				"result = box.cut(hole)\n",
			edges:    14,
			vertices: 8,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			graphDirectory, program := buildGraph(t, testCase.program)
			graph, err := loadGraph(graphDirectory, program.ProgramID, program.ProgramSHA256)
			if err != nil {
				t.Fatalf("load graph: %v", err)
			}

			edges := graph.candidates(iocontracts.TargetEdge)
			vertices := graph.candidates(iocontracts.TargetVertex)
			if len(edges) != testCase.edges {
				t.Fatalf("edge candidates = %d, want %d of 15 B-rep edges", len(edges), testCase.edges)
			}
			if len(vertices) != testCase.vertices {
				t.Fatalf("vertex candidates = %d, want %d of 10 B-rep vertices", len(vertices), testCase.vertices)
			}
			for _, edge := range edges {
				if graph.isSeamEdge(edge) {
					t.Fatalf("a seam edge is a candidate")
				}
			}
			for _, vertex := range vertices {
				if graph.isPureSeamVertex(vertex) {
					t.Fatalf("a pure seam endpoint is a candidate")
				}
			}
		})
	}
}

// TestSeamVertexAtGenuineJunctionStaysCandidate pins the refined seam rule: a
// seam endpoint is a pure artifact only when every other incident edge lies on
// the seam edge's single face. A seam endpoint that meets an edge on another
// face is a real junction and stays a candidate.
func TestSeamVertexAtGenuineJunctionStaysCandidate(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		name    string
		genuine bool
	}{
		{name: "genuine junction", genuine: true},
		{name: "pure seam endpoint", genuine: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			const stateID = "state-final"
			stateKey := uuid.New()
			vertexKey := uuid.New()
			periodicFace := uuid.New()
			seamEdge := uuid.New()
			otherEdge := uuid.New()
			nodes := map[uuid.UUID]iocontracts.CADGraphEntity{
				stateKey:  {EntityKey: stateKey, EntityType: iocontracts.CADGraphEntitySolidState, StateID: ptrString(stateID)},
				vertexKey: {EntityKey: vertexKey, EntityType: iocontracts.CADGraphEntityVertex, StateID: ptrString(stateID)},
				seamEdge:  {EntityKey: seamEdge, EntityType: iocontracts.CADGraphEntityEdge, StateID: ptrString(stateID)},
				otherEdge: {EntityKey: otherEdge, EntityType: iocontracts.CADGraphEntityEdge, StateID: ptrString(stateID)},
			}
			graph := &graphView{
				nodes:        nodes,
				byEntityType: map[iocontracts.CADGraphEntityType][]uuid.UUID{iocontracts.CADGraphEntityVertex: {vertexKey}},
				forward:      map[relationKey][]uuid.UUID{},
				reverse:      map[relationKey][]uuid.UUID{},
				finalState:   nodes[stateKey],
				state:        nodes[stateKey],
			}
			addRelation := func(from, to uuid.UUID, relation iocontracts.RelationType) {
				graph.forward[relationKey{entity: from, relation: relation}] = append(
					graph.forward[relationKey{entity: from, relation: relation}], to)
				graph.reverse[relationKey{entity: to, relation: relation}] = append(
					graph.reverse[relationKey{entity: to, relation: relation}], from)
			}
			addRelation(periodicFace, seamEdge, iocontracts.RelHasEdge)
			// The pure case keeps the second edge on the periodic face. The
			// genuine case puts it on two other faces, so it is a real junction.
			if testCase.genuine {
				addRelation(uuid.New(), otherEdge, iocontracts.RelHasEdge)
				addRelation(uuid.New(), otherEdge, iocontracts.RelHasEdge)
			} else {
				addRelation(uuid.New(), otherEdge, iocontracts.RelHasEdge)
				addRelation(periodicFace, otherEdge, iocontracts.RelHasEdge)
			}
			addRelation(seamEdge, vertexKey, iocontracts.RelHasVertex)
			addRelation(otherEdge, vertexKey, iocontracts.RelHasVertex)

			if got := graph.isPureSeamVertex(vertexKey); got != !testCase.genuine {
				t.Fatalf("isPureSeamVertex = %v, want %v", got, !testCase.genuine)
			}
			wantCandidates := 0
			if testCase.genuine {
				wantCandidates = 1
			}
			if got := len(graph.candidates(iocontracts.TargetVertex)); got != wantCandidates {
				t.Fatalf("vertex candidates = %d, want %d", got, wantCandidates)
			}
		})
	}
}

// TestSeamVertexAtGenuineJunctionBreaksRankTie pins the consequence of keeping
// a genuine junction: the two symmetric tangency vertices are both candidates
// at the same Y, so the fifth-largest-Y rank no longer selects one entity and
// the clue is rejected instead of using the seam side as a tie-break.
func TestSeamVertexAtGenuineJunctionBreaksRankTie(t *testing.T) {
	t.Parallel()
	graph, _ := syntheticGraph(t, nil)
	stateID := graph.finalStateID()
	addVertex := func(y float64) uuid.UUID {
		key := uuid.New()
		graph.nodes[key] = iocontracts.CADGraphEntity{
			ProgramID:          graph.programID,
			GraphSchemaVersion: graph.schemaVersion,
			EntityKey:          key,
			EntityType:         iocontracts.CADGraphEntityVertex,
			LocalID:            key.String(),
			StateID:            &stateID,
			Label:              key.String(),
			Attributes:         iocontracts.CADGraphEntityAttributes{Vertex: &iocontracts.VertexAttributes{}},
		}
		graph.byEntityType[iocontracts.CADGraphEntityVertex] = append(graph.byEntityType[iocontracts.CADGraphEntityVertex], key)
		graph.measurements[measurementKey{subject: key, measurementKind: iocontracts.MeasureCentroid}] = iocontracts.GraphMeasurement{
			ProgramID:        graph.programID,
			MeasurementID:    uuid.New(),
			SubjectEntityKey: key,
			MeasurementType:  iocontracts.MeasureCentroid,
			Value: iocontracts.MeasurementValue{
				ValueKind: iocontracts.MeasurementValuePoint,
				Point:     &iocontracts.Point3D{X: 0, Y: y, Z: 0},
			},
			Unit: iocontracts.UnitMillimetre,
		}
		return key
	}
	for range 4 {
		addVertex(60)
	}
	tangency := addVertex(25)
	addVertex(25)
	// Make one tangency a genuine seam junction: its seam edge has one face,
	// while the other incident edge has two faces outside the seam's face.
	periodicFace := uuid.New()
	seamEdge := uuid.New()
	otherEdge := uuid.New()
	addSyntheticRelation(graph, periodicFace, seamEdge, iocontracts.RelHasEdge)
	addSyntheticRelation(graph, uuid.New(), otherEdge, iocontracts.RelHasEdge)
	addSyntheticRelation(graph, uuid.New(), otherEdge, iocontracts.RelHasEdge)
	addSyntheticRelation(graph, seamEdge, tangency, iocontracts.RelHasVertex)
	addSyntheticRelation(graph, otherEdge, tangency, iocontracts.RelHasVertex)

	projected, err := projectAnswers(graph, iocontracts.TargetVertex, iocontracts.AnswerPosition, iocontracts.FormatCoordinate)
	if err != nil {
		t.Fatalf("project vertex positions: %v", err)
	}
	rank := 5
	_, err = evaluateCheck(graph, projected, iocontracts.ClueCheck{Aggregation: &iocontracts.AggregationCheck{
		Scope:           "remaining",
		AggregationKind: "rank",
		Measurement:     measurementCentroidY,
		Rank:            &rank,
	}})
	if err == nil || !strings.Contains(err.Error(), "clear-case margin") {
		t.Fatalf("a tied fifth-largest-Y rank returned %v, want a clear-case margin rejection", err)
	}
}

func ptrString(value string) *string {
	return &value
}
