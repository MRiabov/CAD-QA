package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bGeometryRequired recomputes the shape dependency from the solution
// sequence, pins the two 1-step value-answer examples, and checks that a stored
// value which disagrees fails `geometry_required_recorded`.
func Test03bGeometryRequired(t *testing.T) {
	provenance := []iocontracts.TaskClue{{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueProvenance,
		Check:    iocontracts.ClueCheck{Provenance: &iocontracts.ProvenanceCheck{}},
	}}
	property := []iocontracts.TaskClue{{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueProperty,
		Check:    iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{Feature: featureFaceSurfaceKind, Value: "plane"}},
	}}

	cases := []struct {
		name    string
		clues   []iocontracts.TaskClue
		meaning iocontracts.AnswerMeaning
		want    bool
	}{
		{"the 1-step volume answer reads the built solid", nil, iocontracts.AnswerVolume, true},
		{"the 1-step membership probe reads the built solid", nil, iocontracts.AnswerMembership, true},
		{"a provenance-only identity task states no shape fact", provenance, iocontracts.AnswerIdentity, false},
		{"a provenance-only workplane task states no shape fact", provenance, iocontracts.AnswerWorkplaneState, false},
		{"a property clue reads the built shape", property, iocontracts.AnswerIdentity, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := geometryRequired(c.clues, c.meaning); got != c.want {
				t.Fatalf("geometryRequired = %t, want %t", got, c.want)
			}
		})
	}

	t.Run("a stored value that disagrees fails the rule", func(t *testing.T) {
		rejected := checkGeometryRequiredRecorded(false, nil, iocontracts.AnswerVolume)
		if rejected == nil || rejected.reason != "geometry_required_recorded" {
			t.Fatalf("rejection = %#v, want geometry_required_recorded", rejected)
		}
		if rejected := checkGeometryRequiredRecorded(true, nil, iocontracts.AnswerVolume); rejected != nil {
			t.Fatalf("an agreeing stored value was rejected: %#v", rejected)
		}
		if rejected := checkGeometryRequiredRecorded(false, provenance, iocontracts.AnswerIdentity); rejected != nil {
			t.Fatalf("an agreeing false value was rejected: %#v", rejected)
		}
	})

	t.Run("the constructed 0-clue volume definition is true", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		projected := mustProject(t, graph, iocontracts.TargetSolidState, iocontracts.AnswerVolume)
		pass := newConstructionPass(graph, ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
		definition, rejected, err := pass.constructWitness(projected, 0, 0)
		if err != nil {
			t.Fatalf("construct: %v", err)
		}
		if rejected != nil {
			t.Fatalf("the 0-clue volume task was rejected as %s: %s", rejected.reason, rejected.detail)
		}
		if len(definition.TaskClues) != 0 {
			t.Fatalf("the 0-clue task carries %d clues", len(definition.TaskClues))
		}
		if !definition.GeometryRequired {
			t.Fatalf("a volume answer does not require the built shape")
		}
		if rejected := checkGeometryRequiredRecorded(definition.GeometryRequired, definition.TaskClues, definition.AnswerMeaning); rejected != nil {
			t.Fatalf("the constructed definition fails geometry_required_recorded: %s", rejected.detail)
		}
	})
}
