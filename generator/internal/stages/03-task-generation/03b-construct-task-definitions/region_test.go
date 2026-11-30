package construct_task_definitions

import (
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
