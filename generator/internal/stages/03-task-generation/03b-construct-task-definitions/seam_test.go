package construct_task_definitions

import (
	"testing"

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
				if graph.isSeamVertex(vertex) {
					t.Fatalf("a seam endpoint is a candidate")
				}
			}
		})
	}
}
