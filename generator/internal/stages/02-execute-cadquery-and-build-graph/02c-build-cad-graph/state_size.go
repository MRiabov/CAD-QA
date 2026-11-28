package build_cad_graph

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// StateSizeError reports a solid state above the implementation-scope entity
// bound. The program is valid at a wider scope, so 02c rejects it instead of
// truncating the state or emitting a partial graph.
type StateSizeError struct {
	StateID     string
	EntityCount int
	Limit       int
}

// Error implements error.
func (e *StateSizeError) Error() string {
	return fmt.Sprintf(
		"state %s has %d entities, above max_state_entities %d",
		e.StateID,
		e.EntityCount,
		e.Limit,
	)
}

// checkStateSize rejects the first solid state above the entity bound. Faces,
// edges, and vertices are the graph entities of a state, so their sum is the
// count the bound names.
func checkStateSize(states []iocontracts.RuntimeStateRow, limit int) error {
	if limit <= 0 {
		return fmt.Errorf("max_state_entities is %d, want a positive value", limit)
	}
	for _, state := range states {
		if !state.IsSolid {
			continue
		}
		count := state.FaceCount + state.EdgeCount + state.VertexCount
		if count > int64(limit) {
			return &StateSizeError{
				StateID:     state.StateID,
				EntityCount: int(count),
				Limit:       limit,
			}
		}
	}
	return nil
}
