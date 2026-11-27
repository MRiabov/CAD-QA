package build_cad_graph

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// graphNamespace makes graph IDs stable across runs and machines.
var graphNamespace = uuid.NewSHA1(
	uuid.NameSpaceURL,
	[]byte("https://github.com/MRiabov/CAD-QA/cad-graph"),
)

func stableUUID(value any) (uuid.UUID, error) {
	payload, err := shared.CanonicalJSONBytes(value)
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.NewSHA1(graphNamespace, payload), nil
}

func entityKey(programSHA256 string, entityType iocontracts.CADGraphEntityType, localID string) (uuid.UUID, error) {
	return stableUUID(struct {
		ProgramSHA256 string                         `json:"program_sha256"`
		EntityType    iocontracts.CADGraphEntityType `json:"node_type"`
		LocalID       string                         `json:"local_id"`
	}{programSHA256, entityType, localID})
}

func relationID(programSHA256 string, relationType iocontracts.RelationType, from, to uuid.UUID) (uuid.UUID, error) {
	return stableUUID(struct {
		ProgramSHA256 string                   `json:"program_sha256"`
		RelationType  iocontracts.RelationType `json:"relation_type"`
		From          uuid.UUID                `json:"from"`
		To            uuid.UUID                `json:"to"`
	}{programSHA256, relationType, from, to})
}

func measurementID(programSHA256 string, subject uuid.UUID, object *uuid.UUID, valueKind iocontracts.MeasurementType) (uuid.UUID, error) {
	return stableUUID(struct {
		ProgramSHA256 string                      `json:"program_sha256"`
		Subject       uuid.UUID                   `json:"subject"`
		Object        *uuid.UUID                  `json:"object"`
		ValueKind     iocontracts.MeasurementType `json:"kind"`
	}{programSHA256, subject, object, valueKind})
}

func mustScalar(value float64) *float64 { return &value }

func mustInteger(value int64) *int64 { return &value }

func mustBoolean(value bool) *bool { return &value }

func scalarValue(value float64) iocontracts.MeasurementValue {
	return iocontracts.MeasurementValue{
		ValueKind: iocontracts.MeasurementValueScalar,
		Scalar:    mustScalar(value),
	}
}

func integerValue(value int64) iocontracts.MeasurementValue {
	return iocontracts.MeasurementValue{
		ValueKind: iocontracts.MeasurementValueInteger,
		Integer:   mustInteger(value),
	}
}

func pointValue(value iocontracts.Point3D) iocontracts.MeasurementValue {
	return iocontracts.MeasurementValue{
		ValueKind: iocontracts.MeasurementValuePoint,
		Point:     &value,
	}
}

func boundingBoxValue(value iocontracts.BoundingBox) iocontracts.MeasurementValue {
	return iocontracts.MeasurementValue{
		ValueKind:   iocontracts.MeasurementValueBoundingBox,
		BoundingBox: &value,
	}
}

func topologyValue(value iocontracts.TopologyDelta) iocontracts.MeasurementValue {
	return iocontracts.MeasurementValue{
		ValueKind:     iocontracts.MeasurementValueTopologyDelta,
		TopologyDelta: &value,
	}
}

func operationRef(operationID string) iocontracts.EvidenceRef {
	return iocontracts.EvidenceRef{
		ValueKind: iocontracts.EvidenceRefOperation,
		Operation: &iocontracts.OperationEvidenceRef{OperationID: operationID},
	}
}

func graphEntityRef(id uuid.UUID) iocontracts.EvidenceRef {
	return iocontracts.EvidenceRef{
		ValueKind:   iocontracts.EvidenceRefGraphEntity,
		GraphEntity: &iocontracts.EntityEvidenceRef{EntityKey: id},
	}
}

func measurementRef(id uuid.UUID) iocontracts.EvidenceRef {
	return iocontracts.EvidenceRef{
		ValueKind:   iocontracts.EvidenceRefMeasurement,
		Measurement: &iocontracts.MeasurementEvidenceRef{MeasurementID: id},
	}
}

func requireNode(ids map[string]uuid.UUID, localID string) (uuid.UUID, error) {
	id, ok := ids[localID]
	if !ok {
		return uuid.Nil, fmt.Errorf("graph node %q does not resolve", localID)
	}
	return id, nil
}
