package build_cad_graph

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestFeatureUsesOnlyItsOwnSketch pins the `uses` rule against `assemble`: a
// feature has a `uses` relation to the CadQuery profile its operation consumes,
// not to every CadQuery profile on the receiver chain. A second-level sketch is
// drawn after the first level's solid operation, so that operation consumed the
// first sketch and the later cut cannot read it. The cut still resolves the
// CadQuery workplane the sketch sits on, including one below the consuming
// operation.
func TestFeatureUsesOnlyItsOwnSketch(t *testing.T) {
	records := sketchChainRecords()
	built, err := assemble(records, Input{
		ProgramID:           "cadqaprog:test",
		ProgramSHA256:       "program",
		ImplementationScope: iocontracts.ScopeP0,
		GraphBuilderVersion: "test",
	})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}

	extrudeFeature := built.entityKeys["op:000003:feature"]
	cutFeature := built.entityKeys["op:000007:feature"]
	holeFeature := built.entityKeys["op:000008:feature"]
	firstProfile := built.cadQueryProfileKeys["profile:first"]
	secondProfile := built.cadQueryProfileKeys["profile:second"]
	firstWorkplane := built.entityKeys["workplane:first"]
	secondWorkplane := built.entityKeys["workplane:second"]

	usesProfiles := map[uuid.UUID]map[uuid.UUID]bool{}
	usesWorkplanes := map[uuid.UUID]map[uuid.UUID]bool{}
	for _, relation := range built.Relations {
		if relation.RelationType != iocontracts.RelUses {
			continue
		}
		target := relation.ToEntityKey
		switch built.entityTypesByKey(target) {
		case iocontracts.CADGraphEntityCadQueryProfile:
			if usesProfiles[relation.FromEntityKey] == nil {
				usesProfiles[relation.FromEntityKey] = map[uuid.UUID]bool{}
			}
			usesProfiles[relation.FromEntityKey][target] = true
		case iocontracts.CADGraphEntityCadQueryWorkplane:
			if usesWorkplanes[relation.FromEntityKey] == nil {
				usesWorkplanes[relation.FromEntityKey] = map[uuid.UUID]bool{}
			}
			usesWorkplanes[relation.FromEntityKey][target] = true
		}
	}

	if got := usesProfiles[extrudeFeature]; len(got) != 1 || !got[firstProfile] {
		t.Fatalf("the extrude feature uses %v, want only the first sketch profile", got)
	}
	if got := usesProfiles[cutFeature]; len(got) != 1 || !got[secondProfile] {
		t.Fatalf("the cut feature uses %v, want only its own sketch profile", got)
	}
	if got := usesProfiles[holeFeature]; len(got) != 0 {
		t.Fatalf("the hole feature uses %v, want no CadQuery profile", got)
	}
	if got := usesWorkplanes[extrudeFeature]; len(got) != 1 || !got[firstWorkplane] {
		t.Fatalf("the extrude feature uses workplanes %v, want only the first", got)
	}
	if got := usesWorkplanes[cutFeature]; len(got) != 1 || !got[secondWorkplane] {
		t.Fatalf("the cut feature uses workplanes %v, want only the nearest, second", got)
	}
	if got := usesWorkplanes[holeFeature]; len(got) != 1 || !got[firstWorkplane] {
		t.Fatalf("the hole feature uses workplanes %v, want the workplane below the block", got)
	}
}

// TestChainStopsAtTheConsumingOperation pins the derivation both the builder and
// the completeness report read, so the two cannot drift apart.
func TestChainStopsAtTheConsumingOperation(t *testing.T) {
	records := sketchChainRecords()

	cut := chainOf(records, records.Ops[6])
	if cut.cadQueryWorkplaneID != "workplane:second" {
		t.Fatalf("cut workplane = %q, want workplane:second", cut.cadQueryWorkplaneID)
	}
	if len(cut.cadQueryProfileIDs) != 1 || cut.cadQueryProfileIDs[0] != "profile:second" {
		t.Fatalf("cut profiles = %v, want [profile:second]", cut.cadQueryProfileIDs)
	}

	hole := chainOf(records, records.Ops[7])
	if hole.cadQueryWorkplaneID != "workplane:first" {
		t.Fatalf("hole workplane = %q, want workplane:first", hole.cadQueryWorkplaneID)
	}
	if len(hole.cadQueryProfileIDs) != 0 {
		t.Fatalf("hole profiles = %v, want none", hole.cadQueryProfileIDs)
	}
}

// sketchChainRecords is a valid graph input with two sketch levels: a block is
// extruded from the first sketch, a face of it is picked, a CadQuery workplane
// is derived from that face, and the second sketch is cut through. A hole on
// the same face consumes no sketch of its own.
func sketchChainRecords() extraction {
	add := "add_material"
	remove := "remove_material"
	return extraction{
		Program: iocontracts.ASTProgramRow{
			ProgramID:                 "cadqaprog:test",
			ProgramSHA256:             "program",
			NormalizationVersion:      "1",
			ExtractorVersion:          "1",
			ASTSchemaVersion:          iocontracts.ASTSchemaVersion,
			CanonicalizationVersion:   "1",
			ASTStatus:                 iocontracts.ASTStatusSuccess,
			ASTExtractionResultSHA256: ptr("ast"),
		},
		Runtime: iocontracts.RuntimeProgramRow{
			ProgramID:                     "cadqaprog:test",
			ProgramSHA256:                 "program",
			RuntimeStatus:                 iocontracts.RuntimeStatusSuccess,
			RuntimeExtractionResultSHA256: ptr("runtime"),
		},
		Ops: []iocontracts.ASTOperationRow{
			{OperationID: "op:000001", Order: 0, ResultVar: "wp", Method: "Workplane", OperationKind: "workplane"},
			{OperationID: "op:000002", Order: 1, ResultVar: "s1", ReceiverVar: ptr("wp"), Method: "rect", OperationKind: "profile"},
			{OperationID: "op:000003", Order: 2, ResultVar: "block", ReceiverVar: ptr("s1"), Method: "extrude", OperationKind: "add_material", IsStateProducing: true, FeatureKind: &add},
			{OperationID: "op:000004", Order: 3, ResultVar: "top", ReceiverVar: ptr("block"), Method: "faces", OperationKind: "selection"},
			{OperationID: "op:000005", Order: 4, ResultVar: "w1", ReceiverVar: ptr("top"), Method: "workplane", OperationKind: "workplane"},
			{OperationID: "op:000006", Order: 5, ResultVar: "s2", ReceiverVar: ptr("w1"), Method: "rect", OperationKind: "profile"},
			{OperationID: "op:000007", Order: 6, ResultVar: "cut", ReceiverVar: ptr("s2"), Method: "cutThruAll", OperationKind: "remove_material", IsStateProducing: true, FeatureKind: &remove},
			{OperationID: "op:000008", Order: 7, ResultVar: "hole", ReceiverVar: ptr("top"), Method: "hole", OperationKind: "remove_material", IsStateProducing: true, FeatureKind: &remove},
		},
		CadQueryWorkplanes: []iocontracts.ASTWorkplaneRow{
			{CadQueryWorkplaneID: "workplane:first", OperationID: "op:000001", CadQueryWorkplaneKind: iocontracts.CadQueryWorkplaneNamed},
			{CadQueryWorkplaneID: "workplane:second", OperationID: "op:000005", CadQueryWorkplaneKind: iocontracts.CadQueryWorkplaneFace, DerivedFromCadQueryWorkplaneID: ptr("workplane:first")},
		},
		Profiles: []iocontracts.ASTProfileRow{
			{CadQueryProfileID: "profile:first", OperationID: "op:000002", CadQueryProfileKind: iocontracts.CadQueryProfileRectangle, IsClosed: true, CadQueryWorkplaneID: ptr("workplane:first")},
			{CadQueryProfileID: "profile:second", OperationID: "op:000006", CadQueryProfileKind: iocontracts.CadQueryProfileRectangle, IsClosed: true, CadQueryWorkplaneID: ptr("workplane:second")},
		},
		CadQueryProfileAreas: []iocontracts.RuntimeProfileAreaRow{
			{CadQueryProfileID: "profile:first", OperationID: "op:000002", Area: 100},
			{CadQueryProfileID: "profile:second", OperationID: "op:000006", Area: 4},
		},
		States: []iocontracts.RuntimeStateRow{
			{StateID: "state:block", OperationID: "op:000003", IsSolid: true, IsValid: true, Volume: 1000, FaceCount: 6},
			{StateID: "state:cut", OperationID: "op:000007", IsSolid: true, IsValid: true, Volume: 996, FaceCount: 7},
			{StateID: "state:hole", OperationID: "op:000008", IsSolid: true, IsValid: true, Volume: 992, FaceCount: 8},
		},
		Effects: []iocontracts.RuntimeEffectRow{
			{EffectID: "effect:block", OperationID: "op:000003", AfterStateID: "state:block"},
			{EffectID: "effect:cut", OperationID: "op:000007", BeforeStateID: ptr("state:block"), AfterStateID: "state:cut", VolumeChange: ptr(-4.0)},
			{EffectID: "effect:hole", OperationID: "op:000008", BeforeStateID: ptr("state:cut"), AfterStateID: "state:hole", VolumeChange: ptr(-4.0)},
		},
		Regions: []iocontracts.RuntimeRegionRow{
			{RegionID: "region:block", OperationID: "op:000003", RegionSign: "added", AfterStateID: "state:block", Volume: 1000, Area: 600},
			{RegionID: "region:cut", OperationID: "op:000007", RegionSign: "removed", BeforeStateID: ptr("state:block"), AfterStateID: "state:cut", Volume: 4, Area: 4},
			{RegionID: "region:hole", OperationID: "op:000008", RegionSign: "removed", BeforeStateID: ptr("state:cut"), AfterStateID: "state:hole", Volume: 4, Area: 4},
		},
	}
}

// entityTypesByKey returns the CAD graph entity kind for a graph entity key, so
// a test can tell a `uses` CadQuery profile from a `uses` CadQuery workplane
// without knowing the ID scheme.
func (g graph) entityTypesByKey(key uuid.UUID) iocontracts.CADGraphEntityType {
	for _, graphEntity := range g.Nodes {
		if graphEntity.EntityKey == key {
			return graphEntity.EntityType
		}
	}
	return ""
}
