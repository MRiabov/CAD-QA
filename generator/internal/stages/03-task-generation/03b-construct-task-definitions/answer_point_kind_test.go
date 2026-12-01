package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestPositionPointKindNamesTheMeasure pins DS-REQ-47 on the answer parameter:
// a Position point kind names the measure the answer reads. An edge answers its
// length centroid, which coincides with the midpoint only on a straight edge, so
// the declared kind is not a midpoint.
func TestPositionPointKindNamesTheMeasure(t *testing.T) {
	cases := []struct {
		category  iocontracts.TargetCategory
		pointKind string
	}{
		{iocontracts.TargetFace, "face_centroid"},
		{iocontracts.TargetEdge, "edge_centroid"},
		{iocontracts.TargetVertex, "vertex_point"},
		{iocontracts.TargetRegion, "region_centroid"},
		{iocontracts.TargetSolidState, "solid_state_centroid"},
	}
	for _, testCase := range cases {
		support, ok := answerSupportFor(testCase.category, iocontracts.AnswerPosition)
		if !ok {
			t.Fatalf("%s has no Position support", testCase.category)
		}
		if support.pointKind != testCase.pointKind {
			t.Fatalf("%s point kind = %q, want %q", testCase.category, support.pointKind, testCase.pointKind)
		}
	}
}
