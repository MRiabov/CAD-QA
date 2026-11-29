package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bAnswerProjectionOnce is the counting-reader test: one pass reads each
// candidate's answer once per answer meaning, independent of the number of
// witnesses the cover search examines.
func Test03bAnswerProjectionOnce(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 400, faceSurfaceKind: iocontracts.FaceSurfacePlane},
	})
	for _, length := range []float64{10, 20, 30, 40} {
		addSyntheticEdge(t, graph, length)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 7, 0, testConstructionLimits)

	cells := []struct {
		category iocontracts.TargetCategory
		meaning  iocontracts.AnswerMeaning
	}{
		{iocontracts.TargetFace, iocontracts.AnswerArea},
		{iocontracts.TargetEdge, iocontracts.AnswerLength},
	}
	for _, cell := range cells {
		t.Run(string(cell.category)+"-"+string(cell.meaning), func(t *testing.T) {
			format := nativeFormatFor(cell.meaning)
			projected, err := pass.projection(cell.category, cell.meaning, format)
			if err != nil {
				t.Fatalf("project: %v", err)
			}
			cached, err := pass.projection(cell.category, cell.meaning, format)
			if err != nil {
				t.Fatalf("project again: %v", err)
			}
			if projected != cached {
				t.Fatalf("the pass recomputed the projection instead of reusing it")
			}
			support, ok := answerSupportFor(cell.category, cell.meaning)
			if !ok {
				t.Fatalf("no answer measurement for %s/%s", cell.category, cell.meaning)
			}
			name := string(support.measurement)

			// Examine every witness. Some are rejected; the projection and the
			// answer read must not depend on how many are.
			for witness := range projected.rows {
				if _, _, err := pass.constructWitness(projected, witness, 1); err != nil {
					t.Fatalf("construct witness %d: %v", witness, err)
				}
			}

			total := 0
			for _, row := range projected.rows {
				reads := graph.measureReadCount(row.entityKey, name)
				if reads != 1 {
					t.Fatalf("entity %s read %s %d times, want once", row.entityKey, name, reads)
				}
				total += reads
			}
			if total != projected.size() {
				t.Fatalf("the pass read %s %d times for %d candidates", name, total, projected.size())
			}
		})
	}
}
