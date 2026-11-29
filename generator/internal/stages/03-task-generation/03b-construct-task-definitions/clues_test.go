package construct_task_definitions

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bAdjacentToReadsBothStoredOrientations pins the symmetric reading of
// adjacent_to. The topology emitter writes one row per unordered face pair, so
// the stored orientation depends on the entity UUIDs; a clue must not inherit
// that artifact. The test stores one row from the first face to the second and
// checks that each face reads the other in both directions.
func Test03bAdjacentToReadsBothStoredOrientations(t *testing.T) {
	graph, keys := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 25, faceSurfaceKind: iocontracts.FaceSurfaceCylinder},
	})
	first, second := keys[0], keys[1]
	graph.forward[relationKey{entity: first, relation: iocontracts.RelAdjacentTo}] = []uuid.UUID{second}
	graph.reverse[relationKey{entity: second, relation: iocontracts.RelAdjacentTo}] = []uuid.UUID{first}

	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project answers: %v", err)
	}
	clueID := "clue-1"
	for _, direction := range []string{"subject_to_object", "object_to_subject"} {
		for _, pair := range [][2]uuid.UUID{{first, second}, {second, first}} {
			target, reference := pair[0], pair[1]
			check := iocontracts.RelationCheck{
				RelationType: string(iocontracts.RelAdjacentTo),
				Direction:    direction,
				Object:       iocontracts.BindingRef{ValueKind: "selected_in_earlier_clue", ClueID: &clueID},
			}
			extension, err := evaluateRelation(graph, projected, check, map[string][]uuid.UUID{clueID: {reference}})
			if err != nil {
				t.Fatalf("evaluate %s %s: %v", direction, target, err)
			}
			if index := projected.indexOf(target); index < 0 || !extension.has(index) {
				t.Fatalf("adjacent_to did not read the %s row from the other endpoint in direction %s", target, direction)
			}
		}
	}
}

// Test03bComparisonAgainstAnEarlierClueIsRejected pins the P0 structural limit:
// the set an earlier clue left makes a comparison an ordering predicate, so a
// pinned chain that uses it is rejected with a named by-design reason.
func Test03bComparisonAgainstAnEarlierClueIsRejected(t *testing.T) {
	clueID := "clue-1"
	rejected := rejectUnsupportedClueCombinations([]iocontracts.TaskClue{{
		ClueID:   "clue-2",
		Order:    2,
		ClueType: iocontracts.ClueComparison,
		Check: iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
			Measurement: measurementLength,
			Comparator:  comparatorLT,
			Reference:   iocontracts.BindingRef{ValueKind: "selected_in_earlier_clue", ClueID: &clueID},
		}},
	}})
	if rejected == nil {
		t.Fatalf("a comparison against an earlier clue's set was accepted")
	}
	if rejected.reason != "unsupported_clue_combination" {
		t.Fatalf("rejection reason = %q, want unsupported_clue_combination", rejected.reason)
	}
}
