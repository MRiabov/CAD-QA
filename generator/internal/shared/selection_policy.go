package shared

import (
	"bytes"
	"fmt"
	"os"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"gopkg.in/yaml.v3"
)

// LoadSelectionPolicy reads a YAML or JSON selection policy file. Unknown
// fields are a load error.
func LoadSelectionPolicy(path string) (iocontracts.SelectionPolicy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return iocontracts.SelectionPolicy{}, fmt.Errorf("read selection policy %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var policy iocontracts.SelectionPolicy
	if err := decoder.Decode(&policy); err != nil {
		return iocontracts.SelectionPolicy{}, fmt.Errorf("decode selection policy %s: %w", path, err)
	}
	if err := ValidateSelectionPolicy(policy); err != nil {
		return iocontracts.SelectionPolicy{}, fmt.Errorf("validate selection policy %s: %w", path, err)
	}
	return policy, nil
}

// ValidateSelectionPolicy reports whether the selection policy is usable.
func ValidateSelectionPolicy(p iocontracts.SelectionPolicy) error {
	if p.Version < 1 {
		return fmt.Errorf("version is %d, minimum is 1", p.Version)
	}
	if len(p.Scope.Tiers) == 0 {
		return fmt.Errorf("scope.tiers is empty")
	}
	for _, tier := range p.Scope.Tiers {
		if tier != iocontracts.TierC && tier != iocontracts.TierP {
			return fmt.Errorf("unknown tier %q", tier)
		}
	}
	if len(p.Scope.Collections) == 0 {
		return fmt.Errorf("scope.collections is empty")
	}
	for _, collection := range p.Scope.Collections {
		switch collection {
		case iocontracts.CollectionABCC, iocontracts.CollectionCADEvolveCore, iocontracts.CollectionShapeNetC:
		default:
			return fmt.Errorf("unknown collection %q", collection)
		}
	}
	if p.ActiveCount < 1 {
		return fmt.Errorf("active_count is %d, minimum is 1", p.ActiveCount)
	}
	if p.ReserveCount.Min < 0 || p.ReserveCount.Max < p.ReserveCount.Min {
		return fmt.Errorf("reserve_count %d-%d is invalid", p.ReserveCount.Min, p.ReserveCount.Max)
	}
	if p.FamilyCap < 1 {
		return fmt.Errorf("family_cap is %d, minimum is 1", p.FamilyCap)
	}
	if p.CollectionMinimum < 0 {
		return fmt.Errorf("collection_minimum is %d, minimum is 0", p.CollectionMinimum)
	}
	if p.FeatureTagMinimum < 0 {
		return fmt.Errorf("feature_tag_minimum is %d, minimum is 0", p.FeatureTagMinimum)
	}
	if p.UsableFloor < 0 {
		return fmt.Errorf("usable_floor is %d, minimum is 0", p.UsableFloor)
	}
	for _, tag := range p.TagList {
		switch tag {
		case iocontracts.TagVoidCut,
			iocontracts.TagKernelFaceSelector,
			iocontracts.TagKernelEdgeSelector,
			iocontracts.TagKernelVertexSelector,
			iocontracts.TagProfilePolyline,
			iocontracts.TagPathCurve:
		default:
			return fmt.Errorf("unknown feature tag %q", tag)
		}
	}
	return nil
}
