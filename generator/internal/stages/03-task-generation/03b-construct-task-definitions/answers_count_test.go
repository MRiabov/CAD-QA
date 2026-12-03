package construct_task_definitions

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bCountOnFaceReadsTheEdgeCount pins the face form of the Count answer:
// the resolver reads edge_count, not face_count or a set size, and the question
// therefore names edges.
func Test03bCountOnFaceReadsTheEdgeCount(t *testing.T) {
	three, five := int64(3), int64(5)
	graph, keys := syntheticGraph(t, []syntheticFace{
		{area: 10, edgeCount: &three, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 20, edgeCount: &five, faceSurfaceKind: iocontracts.FaceSurfacePlane},
	})
	support, ok := answerSupportFor(iocontracts.TargetFace, iocontracts.AnswerCount)
	if !ok {
		t.Fatal("Count is not resolvable for a face target")
	}
	if support.measurement != iocontracts.MeasureEdgeCount {
		t.Fatalf("Count measurement = %q, want %q", support.measurement, iocontracts.MeasureEdgeCount)
	}
	if support.evidenceRule != "edge_count" {
		t.Fatalf("Count evidence rule = %q, want edge_count", support.evidenceRule)
	}
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerCount, iocontracts.FormatInteger)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if len(projected.rows) != len(keys) {
		t.Fatalf("rows = %d, want %d", len(projected.rows), len(keys))
	}
	want := map[uuid.UUID]int64{}
	for index, key := range keys {
		want[key] = int64(3)
		if index == 1 {
			want[key] = 5
		}
	}
	for _, row := range projected.rows {
		value := want[row.entityKey]
		if row.answer.Integer == nil || *row.answer.Integer != value {
			t.Fatalf("answer for %s = %+v, want %d", row.entityKey, row.answer, value)
		}
	}
}
