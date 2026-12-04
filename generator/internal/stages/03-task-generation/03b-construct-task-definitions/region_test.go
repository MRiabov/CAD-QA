package construct_task_definitions

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// regionProgram has one construction region on the final chain, one removed
// region on the final chain, and one construction region that is only a tool
// body. The tool body must not be a region candidate (DS-REQ-47).
const regionProgram = `import cadquery as cq

wp = cq.Workplane("XY")
box = wp.box(10, 10, 10)
cutter_wp = cq.Workplane("XY")
cutter = cutter_wp.cylinder(2, 20)
result = box.cut(cutter)
`

func regionGraph(t *testing.T) *graphView {
	t.Helper()
	directory, normalized := buildGraph(t, regionProgram)
	graph, err := loadGraph(directory, normalized.ProgramID, normalized.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	return graph
}

func Test03bRegionCandidateScope(t *testing.T) {
	parallelGraphTest(t)
	graph := regionGraph(t)

	if got, want := len(graph.candidates(iocontracts.TargetRegion)), 2; got != want {
		t.Fatalf("region candidates = %d, want %d (tool body excluded)", got, want)
	}
	if got, want := len(graph.regionCandidates(iocontracts.RegionAdded)), 1; got != want {
		t.Fatalf("added region candidates = %d, want %d", got, want)
	}
	if got, want := len(graph.regionCandidates(iocontracts.RegionRemoved)), 1; got != want {
		t.Fatalf("removed region candidates = %d, want %d", got, want)
	}
	for _, key := range graph.candidates(iocontracts.TargetRegion) {
		region := graph.nodes[key].Attributes.Region
		if region == nil || !region.InFinalChain {
			t.Fatalf("region candidate %s is not marked in_final_chain", key)
		}
	}
}

func Test03bRegionAreaIsNotATaskClue(t *testing.T) {
	for _, name := range acceptedMeasurementNames(iocontracts.TargetRegion) {
		if name == measurementArea {
			t.Fatal("region area is accepted as a task clue")
		}
	}
}

func Test03bRegionTargetCarriesSign(t *testing.T) {
	graph := regionGraph(t)
	removed := graph.regionCandidates(iocontracts.RegionRemoved)
	if len(removed) != 1 {
		t.Fatalf("removed region candidates = %d, want 1", len(removed))
	}

	binding, err := targetBindingFor(graph, iocontracts.TargetRegion, removed[0])
	if err != nil {
		t.Fatalf("region target binding: %v", err)
	}
	if binding.RegionSign == nil || *binding.RegionSign != iocontracts.RegionRemoved {
		t.Fatalf("region target sign = %v, want removed", binding.RegionSign)
	}

	face := graph.candidates(iocontracts.TargetFace)
	if len(face) == 0 {
		t.Fatal("the test graph has no face")
	}
	faceBinding, err := targetBindingFor(graph, iocontracts.TargetFace, face[0])
	if err != nil {
		t.Fatalf("face target binding: %v", err)
	}
	if faceBinding.RegionSign != nil {
		t.Fatalf("face target carries region sign %v", *faceBinding.RegionSign)
	}
}

// Test03bZeroClueRegionTargetIsRejected pins that an CAD feature-added region
// target needs a clue: a 0-clue CAD feature-added region task binds the first
// primitive's material, so its answer is readable from the program text.
// Construction stops with no_cover instead of writing the definition; a
// CAD feature-removed region may still bind directly.
func Test03bZeroClueRegionTargetIsRejected(t *testing.T) {
	programText := "import cadquery as cq\n\nwp = cq.Workplane(\"XY\")\nresult = wp.box(10, 20, 5)\n"
	graphDirectory, program := buildGraph(t, programText)
	graph, err := loadGraph(graphDirectory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           graphDirectory,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
	projected, err := pass.projection(iocontracts.TargetRegion, iocontracts.AnswerPosition, iocontracts.FormatCoordinate)
	if err != nil {
		t.Fatalf("project region answers: %v", err)
	}
	if projected.size() != 1 {
		t.Fatalf("region candidates = %d, want 1", projected.size())
	}
	builds := []struct {
		name string
		run  func() (iocontracts.TaskDefinition, *rejection, error)
	}{
		{"witness", func() (iocontracts.TaskDefinition, *rejection, error) {
			return pass.constructWitness(projected, 0, 0)
		}},
		{"given", func() (iocontracts.TaskDefinition, *rejection, error) {
			return pass.constructGiven(projected, nil)
		}},
	}
	for _, build := range builds {
		definition, rejected, err := build.run()
		if err != nil {
			t.Fatalf("%s: construct: %v", build.name, err)
		}
		if rejected == nil {
			t.Fatalf("%s: a 0-clue CAD feature-added region task was constructed as %s", build.name, definition.TaskID)
		}
		if rejected.reason != "no_cover" {
			t.Fatalf("%s: rejection = %q, want no_cover", build.name, rejected.reason)
		}
		if !strings.Contains(rejected.detail, "region") || !strings.Contains(rejected.detail, "clue") {
			t.Fatalf("%s: detail %q does not name the region target's missing clue", build.name, rejected.detail)
		}
	}
}
