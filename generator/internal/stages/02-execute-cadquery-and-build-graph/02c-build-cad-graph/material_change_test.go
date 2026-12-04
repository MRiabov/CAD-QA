package build_cad_graph

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestHasMaterialChange(t *testing.T) {
	before := "state:op:000001"
	positive, negative, zero, noise := 12.5, -12.5, 0.0, 5.8e-11

	cases := []struct {
		name   string
		effect iocontracts.RuntimeEffectRow
		change bool
		fails  bool
	}{
		{
			name:   "first state adds its whole material",
			effect: iocontracts.RuntimeEffectRow{EffectID: "effect:op:000001"},
			change: true,
		},
		{
			name:   "positive change has a region",
			effect: iocontracts.RuntimeEffectRow{EffectID: "effect:op:000002", BeforeStateID: &before, VolumeChange: &positive},
			change: true,
		},
		{
			name:   "negative change has a region",
			effect: iocontracts.RuntimeEffectRow{EffectID: "effect:op:000003", BeforeStateID: &before, VolumeChange: &negative},
			change: true,
		},
		{
			name:   "zero change has no region",
			effect: iocontracts.RuntimeEffectRow{EffectID: "effect:op:000004", BeforeStateID: &before, VolumeChange: &zero},
		},
		{
			name:   "kernel noise has no region",
			effect: iocontracts.RuntimeEffectRow{EffectID: "effect:op:000007", BeforeStateID: &before, VolumeChange: &noise},
		},
		{
			name:   "before state without a volume change is a defect",
			effect: iocontracts.RuntimeEffectRow{EffectID: "effect:op:000005", BeforeStateID: &before},
			fails:  true,
		},
		{
			name:   "first state with a volume change is a defect",
			effect: iocontracts.RuntimeEffectRow{EffectID: "effect:op:000006", VolumeChange: &positive},
			fails:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			change, err := hasMaterialChange(tc.effect)
			if tc.fails {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("material change: %v", err)
			}
			if change != tc.change {
				t.Fatalf("change = %v, want %v", change, tc.change)
			}
		})
	}
}

func TestExpectedCountsUseTheRegionSignNotTheFeatureKind(t *testing.T) {
	featureKind := "modify"
	changed := -12.5
	records := extraction{
		Ops: []iocontracts.ASTOperationRow{
			{OperationID: "op:000001", IsStateProducing: true, FeatureKind: &featureKind},
		},
		Effects: []iocontracts.RuntimeEffectRow{
			{OperationID: "op:000001", BeforeStateID: ptr("state:op:000000"), VolumeChange: &changed},
		},
		Regions: []iocontracts.RuntimeRegionRow{
			{OperationID: "op:000001", RegionSign: "removed"},
		},
	}

	nodes, relations, _ := expectedCounts(records)

	if nodes[iocontracts.CADGraphEntityRegion] != 1 {
		t.Fatalf("expected regions = %d, want 1", nodes[iocontracts.CADGraphEntityRegion])
	}
	if relations[relationIdentity{RelationKind: iocontracts.RelRemovesMaterial, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityRegion}] != 1 {
		t.Fatalf("expected removes_material = 1")
	}
	if relations[relationIdentity{RelationKind: iocontracts.RelAddsMaterial, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityRegion}] != 0 {
		t.Fatalf("expected adds_material = 0")
	}
}

func TestExpectedCountsSkipAZeroChange(t *testing.T) {
	featureKind := "remove_material"
	zero := 0.0
	records := extraction{
		Ops: []iocontracts.ASTOperationRow{
			{OperationID: "op:000001", IsStateProducing: true, FeatureKind: &featureKind},
		},
		Effects: []iocontracts.RuntimeEffectRow{
			{OperationID: "op:000001", BeforeStateID: ptr("state:op:000000"), VolumeChange: &zero},
		},
	}

	nodes, relations, _ := expectedCounts(records)

	if nodes[iocontracts.CADGraphEntityRegion] != 0 {
		t.Fatalf("expected regions = %d, want 0", nodes[iocontracts.CADGraphEntityRegion])
	}
	if relations[relationIdentity{RelationKind: iocontracts.RelRemovesMaterial, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityRegion}] != 0 {
		t.Fatalf("expected removes_material = 0")
	}
}

func ptr[T any](value T) *T {
	return &value
}
