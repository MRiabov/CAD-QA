package construct_task_definitions

import (
	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// stateIsMultiBody reports whether the bound solid state is a compound of more
// than one body. The graph has no body entity, so two faces belong to the same
// body when a chain of adjacent_to relations connects them: a solid's face
// adjacency graph is connected, and a compound's is not. A state whose faces
// split into more than one component is multi-body, and its prompt says so in
// the conventions block (prompt-content.md section 1.1).
func (g *graphView) stateIsMultiBody() bool {
	faces := g.candidates(iocontracts.TargetFace)
	if len(faces) < 2 {
		return false
	}
	seen := make(map[uuid.UUID]struct{}, len(faces))
	stack := []uuid.UUID{faces[0]}
	seen[faces[0]] = struct{}{}
	for len(stack) > 0 {
		face := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, neighbour := range g.related(face, iocontracts.RelAdjacentTo, "") {
			if _, ok := seen[neighbour]; ok {
				continue
			}
			if _, ok := g.nodes[neighbour]; !ok {
				continue
			}
			seen[neighbour] = struct{}{}
			stack = append(stack, neighbour)
		}
	}
	return len(seen) != len(faces)
}
