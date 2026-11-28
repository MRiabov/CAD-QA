package build_cad_graph

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestVolumeNeutralOperationsNameAZeroChange(t *testing.T) {
	zero, changed := 0.0, -12.5
	neutral := volumeNeutralOperations([]iocontracts.RuntimeEffectRow{
		{OperationID: "op:000001", VolumeChange: &zero},
		{OperationID: "op:000002", VolumeChange: &changed},
		{OperationID: "op:000003", VolumeChange: nil},
	})

	if !neutral["op:000001"] {
		t.Fatal("a zero volume change was not volume-neutral")
	}
	if neutral["op:000002"] || neutral["op:000003"] {
		t.Fatalf("neutral = %v, want only op:000001", neutral)
	}
}

func TestExpectedCountsSkipAVolumeNeutralOperation(t *testing.T) {
	featureKind := "remove_material"
	zero := 0.0
	records := extraction{
		Ops: []iocontracts.ASTOperationRow{
			{OperationID: "op:000001", IsStateProducing: true, FeatureKind: &featureKind},
		},
		Effects: []iocontracts.RuntimeEffectRow{
			{OperationID: "op:000001", VolumeChange: &zero},
		},
	}

	nodes, relations, _ := expectedCounts(records)

	if nodes[iocontracts.CADGraphEntityRegion] != 0 {
		t.Fatalf("expected regions = %d, want 0", nodes[iocontracts.CADGraphEntityRegion])
	}
	if relations[relationIdentity{RelationKind: iocontracts.RelRemovesMaterial, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityRegion}] != 0 {
		t.Fatalf("expected removes_material = %d, want 0", relations[relationIdentity{RelationKind: iocontracts.RelRemovesMaterial, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityRegion}])
	}
}

func TestExpectedCountsKeepAChangingOperation(t *testing.T) {
	featureKind := "remove_material"
	changed := -12.5
	records := extraction{
		Ops: []iocontracts.ASTOperationRow{
			{OperationID: "op:000001", IsStateProducing: true, FeatureKind: &featureKind},
		},
		Effects: []iocontracts.RuntimeEffectRow{
			{OperationID: "op:000001", VolumeChange: &changed},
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
		t.Fatalf("expected removes_material = %d, want 1", relations[relationIdentity{RelationKind: iocontracts.RelRemovesMaterial, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityRegion}])
	}
}

func TestExpectedCountsKeepARegionRowAtZeroVolumeChange(t *testing.T) {
	featureKind := "remove_material"
	zero := 0.0
	records := extraction{
		Ops: []iocontracts.ASTOperationRow{
			{OperationID: "op:000001", IsStateProducing: true, FeatureKind: &featureKind},
		},
		Effects: []iocontracts.RuntimeEffectRow{
			{OperationID: "op:000001", VolumeChange: &zero},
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
		t.Fatalf("expected removes_material = %d, want 1", relations[relationIdentity{RelationKind: iocontracts.RelRemovesMaterial, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityRegion}])
	}
}
