package validate_and_export_release

import "github.com/MRiabov/CAD-QA/generator/internal/iocontracts"

// CapabilityCellKind is the must-extract cell kind.
type CapabilityCellKind string

const (
	CapabilityEntity      CapabilityCellKind = "entity"
	CapabilityRelation    CapabilityCellKind = "relation"
	CapabilityMeasurement CapabilityCellKind = "measurement"
	CapabilityDerived     CapabilityCellKind = "derived"
)

// MustExtractCapability is one declared P0 extraction capability cell. The cell
// text is the identity the completeness report row and the absence ledger use;
// the group fields are redundant with it so an evaluator can match a report row
// field by field.
type MustExtractCapability struct {
	Cell            string
	CellKind        CapabilityCellKind
	EntityKind      *iocontracts.CADGraphEntityType
	RelationKind    *iocontracts.RelationType
	SubjectKind     *iocontracts.CADGraphEntityType
	ObjectKind      *iocontracts.CADGraphEntityType
	MeasurementKind *iocontracts.MeasurementType
	Predicate       *string
	Form            *string
}

// MustExtractCapabilities returns the P0 must-extract capability set: the
// vocabulary the extraction contract declares at P0 (validation.md §The
// must-extract capability set). Derived predicates are declared but carry no
// stored row and no completeness row at P0, so an absence derivation does not
// treat them as subjects.
func MustExtractCapabilities() []MustExtractCapability {
	capabilities := []MustExtractCapability{
		entityCapability(iocontracts.CADGraphEntityCadQueryScript),
		entityCapability(iocontracts.CADGraphEntityOperation),
		entityCapability(iocontracts.CADGraphEntityFeature),
		entityCapability(iocontracts.CADGraphEntitySolidState),
		entityCapability(iocontracts.CADGraphEntityFace),
		entityCapability(iocontracts.CADGraphEntityEdge),
		entityCapability(iocontracts.CADGraphEntityVertex),
		entityCapability(iocontracts.CADGraphEntityCadQueryProfile),
		entityCapability(iocontracts.CADGraphEntityCadQueryWorkplane),
		entityCapability(iocontracts.CADGraphEntityRegion),
		entityCapability(iocontracts.CADGraphEntityPointProbe),
	}
	operation := iocontracts.CADGraphEntityOperation
	feature := iocontracts.CADGraphEntityFeature
	capabilities = append(capabilities,
		relationCapability(iocontracts.RelBefore, operation, operation),
		relationCapability(iocontracts.RelAfter, operation, operation),
		relationCapability(iocontracts.RelCreates, operation, feature),
		relationCapability(iocontracts.RelCreates, operation, iocontracts.CADGraphEntitySolidState),
		relationCapability(iocontracts.RelUses, feature, iocontracts.CADGraphEntityCadQueryProfile),
		relationCapability(iocontracts.RelUses, feature, iocontracts.CADGraphEntityCadQueryWorkplane),
		relationCapability(iocontracts.RelDerivedFrom, iocontracts.CADGraphEntityCadQueryProfile, iocontracts.CADGraphEntityCadQueryWorkplane),
		relationCapability(iocontracts.RelHasFace, iocontracts.CADGraphEntitySolidState, iocontracts.CADGraphEntityFace),
		relationCapability(iocontracts.RelHasEdge, iocontracts.CADGraphEntityFace, iocontracts.CADGraphEntityEdge),
		relationCapability(iocontracts.RelHasVertex, iocontracts.CADGraphEntityEdge, iocontracts.CADGraphEntityVertex),
		relationCapability(iocontracts.RelAdjacentTo, iocontracts.CADGraphEntityFace, iocontracts.CADGraphEntityFace),
		relationCapability(iocontracts.RelHasPointProbe, iocontracts.CADGraphEntitySolidState, iocontracts.CADGraphEntityPointProbe),
		relationCapability(iocontracts.RelAddsMaterial, feature, iocontracts.CADGraphEntityRegion),
		relationCapability(iocontracts.RelRemovesMaterial, feature, iocontracts.CADGraphEntityRegion),
		relationCapability(iocontracts.RelPartOf, iocontracts.CADGraphEntityRegion, feature),
	)
	for _, valueKind := range []iocontracts.MeasurementType{
		iocontracts.MeasureVolume,
		iocontracts.MeasureBoundingBox,
		iocontracts.MeasureCentroid,
		iocontracts.MeasureFaceCount,
		iocontracts.MeasureEdgeCount,
		iocontracts.MeasureVertexCount,
	} {
		capabilities = append(capabilities, measurementCapability(iocontracts.CADGraphEntitySolidState, valueKind))
	}
	for _, valueKind := range []iocontracts.MeasurementType{
		iocontracts.MeasureArea,
		iocontracts.MeasureCentroid,
		iocontracts.MeasureEdgeCount,
		iocontracts.MeasureVertexCount,
	} {
		capabilities = append(capabilities, measurementCapability(iocontracts.CADGraphEntityFace, valueKind))
	}
	for _, valueKind := range []iocontracts.MeasurementType{
		iocontracts.MeasureLength,
		iocontracts.MeasureCentroid,
	} {
		capabilities = append(capabilities, measurementCapability(iocontracts.CADGraphEntityEdge, valueKind))
	}
	for _, valueKind := range []iocontracts.MeasurementType{
		iocontracts.MeasureVolume,
		iocontracts.MeasureArea,
		iocontracts.MeasureCentroid,
	} {
		capabilities = append(capabilities, measurementCapability(iocontracts.CADGraphEntityRegion, valueKind))
	}
	for _, valueKind := range []iocontracts.MeasurementType{
		iocontracts.MeasureProbePoint,
		iocontracts.MeasureDistanceToFaceSurface,
	} {
		capabilities = append(capabilities, measurementCapability(iocontracts.CADGraphEntityPointProbe, valueKind))
	}
	capabilities = append(capabilities,
		measurementCapability(iocontracts.CADGraphEntityVertex, iocontracts.MeasureCentroid),
		measurementCapability(iocontracts.CADGraphEntityCadQueryProfile, iocontracts.MeasureArea),
		measurementCapability(iocontracts.CADGraphEntityOperation, iocontracts.MeasureVolumeChange),
		measurementCapability(iocontracts.CADGraphEntityOperation, iocontracts.MeasureTopologyChange),
		measurementCapability(iocontracts.CADGraphEntityPair, iocontracts.MeasureDistance),
	)
	capabilities = append(capabilities,
		derivedCapability("angle", "face-face"),
		derivedCapability("angle", "face-axis"),
		derivedCapability("angle", "edge-edge"),
		derivedCapability("distance", "vertex-vertex"),
		derivedCapability("distance", "vertex-edge"),
		derivedCapability("distance", "edge-edge"),
	)
	return capabilities
}

func entityCapability(entityKind iocontracts.CADGraphEntityType) MustExtractCapability {
	return MustExtractCapability{
		Cell:       "entity:" + string(entityKind),
		CellKind:   CapabilityEntity,
		EntityKind: &entityKind,
	}
}

func relationCapability(relationKind iocontracts.RelationType, subject, object iocontracts.CADGraphEntityType) MustExtractCapability {
	subjectKind := subject
	objectKind := object
	return MustExtractCapability{
		Cell:         "relation:" + string(relationKind) + "@" + string(subject) + "->" + string(object),
		CellKind:     CapabilityRelation,
		RelationKind: &relationKind,
		SubjectKind:  &subjectKind,
		ObjectKind:   &objectKind,
	}
}

func measurementCapability(subject iocontracts.CADGraphEntityType, measurementKind iocontracts.MeasurementType) MustExtractCapability {
	subjectKind := subject
	return MustExtractCapability{
		Cell:            "measurement:" + string(measurementKind) + "@" + string(subject),
		CellKind:        CapabilityMeasurement,
		MeasurementKind: &measurementKind,
		SubjectKind:     &subjectKind,
	}
}

func derivedCapability(predicate, form string) MustExtractCapability {
	predicateText := predicate
	formText := form
	return MustExtractCapability{
		Cell:      "derived:" + predicate + "@" + form,
		CellKind:  CapabilityDerived,
		Predicate: &predicateText,
		Form:      &formText,
	}
}
