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

// regionReference builds one filtered region reference of the declared sign.
func regionReference(sign iocontracts.RegionSign, predicate *iocontracts.PropertyCheck) iocontracts.BindingRef {
	category := string(iocontracts.TargetRegion)
	form := string(iocontracts.ReductionFiltered)
	return iocontracts.BindingRef{
		ValueKind:         "filtered",
		ClueReductionForm: &form,
		Category:          &category,
		RegionSign:        &sign,
		Predicate:         predicate,
	}
}

// regionVolumeGreaterThan is a measurement condition the added box satisfies
// and the thin removed region does not.
func regionVolumeGreaterThan(value string) *iocontracts.PropertyCheck {
	threshold := value
	return &iocontracts.PropertyCheck{
		Measurement: measurementVolume,
		Comparator:  comparatorGT,
		Threshold:   &threshold,
	}
}

// Test03bRegionReferenceCarriesSign pins that a region reference resolves only
// the eligible regions of its declared sign. A removed reference must never
// fall back to added material, even when its measurement condition matches only
// the added region (DS-REQ-47, reference-forms.md).
func Test03bRegionReferenceCarriesSign(t *testing.T) {
	parallelGraphTest(t)
	graph := regionGraph(t)

	for _, sign := range []iocontracts.RegionSign{iocontracts.RegionAdded, iocontracts.RegionRemoved} {
		members, err := graph.referenceSet(regionReference(sign, nil))
		if err != nil {
			t.Fatalf("%s reference: %v", sign, err)
		}
		want := graph.regionCandidates(sign)
		if len(members) != len(want) {
			t.Fatalf("%s reference members = %d, want %d", sign, len(members), len(want))
		}
		for _, member := range members {
			region := graph.nodes[member].Attributes.Region
			if region == nil || region.RegionSign != sign {
				t.Fatalf("%s reference contains a region of sign %v", sign, region)
			}
		}
	}

	// The box has volume 1000 and the cut removes about 126; this condition
	// matches only the added box.
	removed, err := graph.referenceSet(regionReference(iocontracts.RegionRemoved, regionVolumeGreaterThan("500")))
	if err != nil {
		t.Fatalf("removed reference with a condition: %v", err)
	}
	if len(removed) != 0 {
		t.Fatalf("removed reference with an added-only condition has %d members, want 0", len(removed))
	}
	added, err := graph.referenceSet(regionReference(iocontracts.RegionAdded, regionVolumeGreaterThan("500")))
	if err != nil {
		t.Fatalf("added reference with a condition: %v", err)
	}
	if len(added) != 1 {
		t.Fatalf("added reference with the matching condition has %d members, want 1", len(added))
	}
}

// Test03bRegionReferenceRequiresSign pins that a region reference states its
// sign; an unsigned region reference is a construction defect, not a set that
// silently mixes added and removed material.
func Test03bRegionReferenceRequiresSign(t *testing.T) {
	parallelGraphTest(t)
	graph := regionGraph(t)
	category := string(iocontracts.TargetRegion)
	_, err := graph.referenceSet(iocontracts.BindingRef{ValueKind: "filtered", Category: &category})
	if err == nil || !strings.Contains(err.Error(), "region sign") {
		t.Fatalf("region reference without a sign returned %v, want a region-sign error", err)
	}
}

// Test03bRemovedRegionComparisonExcludesAddedMaterial pins the consequence for
// a comparison clue: a removed reference whose condition matches only added
// material has no member to compare against, so the clue cannot be built from
// the added box.
func Test03bRemovedRegionComparisonExcludesAddedMaterial(t *testing.T) {
	parallelGraphTest(t)
	graph := regionGraph(t)
	projection, err := projectAnswers(graph, iocontracts.TargetRegion, iocontracts.AnswerPosition, iocontracts.FormatCoordinate)
	if err != nil {
		t.Fatalf("project region answers: %v", err)
	}
	check := iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
		Measurement: measurementCentroidX,
		Comparator:  comparatorGT,
		Reference:   regionReference(iocontracts.RegionRemoved, regionVolumeGreaterThan("500")),
	}}
	if _, err := evaluateCheckFor(graph, projection, check, nil); err == nil {
		t.Fatal("a removed reference that matches only added material produced a comparison")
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
