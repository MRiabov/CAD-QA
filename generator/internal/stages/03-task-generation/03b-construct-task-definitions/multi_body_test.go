package construct_task_definitions

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestStateIsMultiBodyReadsFaceComponents pins that a compound is detected by
// the connected components of the face adjacent_to graph. The graph has no body
// entity, so two faces that no adjacency chain connects belong to different
// bodies (prompt-content.md section 1.1).
func TestStateIsMultiBodyReadsFaceComponents(t *testing.T) {
	faces := []syntheticFace{
		{area: 10, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 10, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 10, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 10, faceSurfaceKind: iocontracts.FaceSurfacePlane},
	}

	oneBody, keys := syntheticGraph(t, faces)
	linkFaces(oneBody, keys[0], keys[1])
	linkFaces(oneBody, keys[1], keys[2])
	linkFaces(oneBody, keys[2], keys[3])
	if oneBody.stateIsMultiBody() {
		t.Fatal("a connected face graph was reported as multi-body")
	}

	twoBodies, keys := syntheticGraph(t, faces)
	linkFaces(twoBodies, keys[0], keys[1])
	linkFaces(twoBodies, keys[2], keys[3])
	if !twoBodies.stateIsMultiBody() {
		t.Fatal("two disconnected face components were reported as one body")
	}

	singleFace, _ := syntheticGraph(t, faces[:1])
	if singleFace.stateIsMultiBody() {
		t.Fatal("a one-face state was reported as multi-body")
	}
}

// linkFaces stores one adjacent_to relation in both index directions, as the
// graph reader does for a symmetric relation.
func linkFaces(graph *graphView, first, second uuid.UUID) {
	graph.forward[relationKey{entity: first, relation: iocontracts.RelAdjacentTo}] = append(
		graph.forward[relationKey{entity: first, relation: iocontracts.RelAdjacentTo}], second,
	)
	graph.reverse[relationKey{entity: second, relation: iocontracts.RelAdjacentTo}] = append(
		graph.reverse[relationKey{entity: second, relation: iocontracts.RelAdjacentTo}], first,
	)
}
