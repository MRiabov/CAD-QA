package allocate_task_quotas

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestFaceCensusAdmitsCountAngleAndDistance pins the P0 face meanings the
// constructor now resolves: a face count reads edge_count, a face–axis angle and
// a pair distance are bounded by the face candidate count. Without these bounds
// the plan would drop a cell the support table supports.
func TestFaceCensusAdmitsCountAngleAndDistance(t *testing.T) {
	graph := newCensusGraph(ProgramGraph{ProgramID: "cadqaprog:test", ProgramSHA256: "test"})
	graph.finalState = uuid.New()
	graph.finalStateScope = "final"
	graph.byEntityType[iocontracts.CADGraphEntityFace] = []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	faces := graph.candidates(iocontracts.TargetFace)
	for index, face := range faces {
		count := int64(4 + index)
		graph.measurements[measurementKey{subject: face, measurementKind: iocontracts.MeasureEdgeCount}] = censusMeasurement{integer: &count}
	}
	for _, meaning := range []iocontracts.AnswerMeaning{
		iocontracts.AnswerCount,
		iocontracts.AnswerAngle,
		iocontracts.AnswerDistance,
	} {
		bound, ok, err := stepBoundFor(graph, iocontracts.TargetFace, meaning, faces)
		if err != nil {
			t.Fatalf("%s: %v", meaning, err)
		}
		if !ok {
			t.Fatalf("the face census does not admit %s", meaning)
		}
		if bound.MaxSteps < 2 {
			t.Fatalf("%s max steps = %d, want a clue-bearing bound", meaning, bound.MaxSteps)
		}
	}
}
