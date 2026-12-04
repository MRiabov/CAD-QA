package build_cad_graph

import (
	"fmt"
	"math"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// volumeTolerance is the residue below which an effect is volume-neutral. It
// matches `VOLUME_TOLERANCE` in 02b's s02b_regions.py; a rotation or translate
// can move a shape by a few 1e-11 cubic millimetres of kernel noise without
// changing its material.
const volumeTolerance = 1e-9

// hasMaterialChange reports whether an effect is expected to have a region. A
// first state adds its whole material. Every later state has a region when its
// measured volume change is non-zero. The region row itself carries the sign:
// 02b resolves it from the material difference, not from the AST feature kind,
// so a fillet or chamfer that removes material is a removed region like any
// other operation (EX-36). A zero change is volume-neutral and has no region.
func hasMaterialChange(effect iocontracts.RuntimeEffectRow) (bool, error) {
	if effect.BeforeStateID == nil {
		if effect.VolumeChange != nil {
			return false, fmt.Errorf("effect %q has no before state but a volume change", effect.EffectID)
		}
		return true, nil
	}
	if effect.VolumeChange == nil {
		return false, fmt.Errorf("effect %q has a before state but no volume change", effect.EffectID)
	}
	return math.Abs(*effect.VolumeChange) >= volumeTolerance, nil
}
