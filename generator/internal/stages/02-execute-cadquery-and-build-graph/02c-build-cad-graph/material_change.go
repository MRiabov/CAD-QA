package build_cad_graph

import (
	"math"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// volumeTolerance is the residue below which an effect is volume-neutral. The
// runtime rounds volume changes to canonical decimals, so an exact zero is
// expected; the tolerance absorbs the rounding of a large difference.
const volumeTolerance = 1e-9

// volumeNeutralOperations names the operations whose material change is zero.
// They keep their AST feature kind, but they create no region entity and no
// material-change relation: an operation that changes no material is a modify
// for region purposes.
func volumeNeutralOperations(effects []iocontracts.RuntimeEffectRow) map[string]bool {
	neutral := make(map[string]bool, len(effects))
	for _, effect := range effects {
		if effect.VolumeChange == nil {
			continue
		}
		if math.Abs(*effect.VolumeChange) < volumeTolerance {
			neutral[effect.OperationID] = true
		}
	}
	return neutral
}
