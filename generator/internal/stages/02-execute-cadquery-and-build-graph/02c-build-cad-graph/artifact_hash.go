package build_cad_graph

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"io"
	"math"
	"slices"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// GraphArtifactHashScheme names the byte scheme of graph_artifact_sha256. It is
// the first item in the digested stream and the item the completeness report
// records, so a hash is never read as if another scheme had produced it. A
// change to the encoding or to the fields the digest covers is a new scheme
// value: every recorded graph artifact hash changes, and no stored hash is
// migrated (DS-ADR-27).
const GraphArtifactHashScheme = "cadqa-graph-artifact-hash-v1"

// ArtifactSHA256 returns the content hash of one program's graph rows. The
// stream is the scheme value, then the nodes, relations, and measurements
// tables in that order, each as its table name, its row count, and its rows in
// the hash order that sortGraphRows defines. The writer feeds SHA-256 as it
// walks the rows, so the hash holds no copy of the graph and never builds an
// intermediate document (graph-persistence.md#graph-artifact-hash). Rows must
// already be in the hash order; finalize sorts them first with sortGraphRows,
// and a reader re-sorts a persisted part the same way.
func ArtifactSHA256(
	nodes []iocontracts.CADGraphEntity,
	relations []iocontracts.GraphRelation,
	measurements []iocontracts.GraphMeasurement,
) iocontracts.Sha256 {
	writer := newArtifactHashWriter()
	writer.stringValue(GraphArtifactHashScheme)
	writer.stringValue("nodes")
	writer.rowCount(len(nodes))
	for _, entity := range nodes {
		writer.entity(entity)
	}
	writer.stringValue("relations")
	writer.rowCount(len(relations))
	for _, relation := range relations {
		writer.relation(relation)
	}
	writer.stringValue("measurements")
	writer.rowCount(len(measurements))
	for _, measurement := range measurements {
		writer.measurement(measurement)
	}
	return writer.finish()
}

// sortGraphRows puts one program's rows in the hash order: nodes by CAD graph
// entity type then local identity, relations by CAD graph relation type then
// endpoint bytes, measurements by measurement type, subject bytes, and
// measurement identity. This is also the order finalize writes rows in.
func sortGraphRows(
	nodes []iocontracts.CADGraphEntity,
	relations []iocontracts.GraphRelation,
	measurements []iocontracts.GraphMeasurement,
) {
	slices.SortFunc(nodes, func(left, right iocontracts.CADGraphEntity) int {
		if left.EntityType != right.EntityType {
			return compareStrings(string(left.EntityType), string(right.EntityType))
		}
		return compareStrings(left.LocalID, right.LocalID)
	})
	slices.SortFunc(relations, func(left, right iocontracts.GraphRelation) int {
		if left.RelationType != right.RelationType {
			return compareStrings(string(left.RelationType), string(right.RelationType))
		}
		if order := bytes.Compare(left.FromEntityKey[:], right.FromEntityKey[:]); order != 0 {
			return order
		}
		return bytes.Compare(left.ToEntityKey[:], right.ToEntityKey[:])
	})
	slices.SortFunc(measurements, func(left, right iocontracts.GraphMeasurement) int {
		if left.MeasurementType != right.MeasurementType {
			return compareStrings(string(left.MeasurementType), string(right.MeasurementType))
		}
		if order := bytes.Compare(left.SubjectEntityKey[:], right.SubjectEntityKey[:]); order != 0 {
			return order
		}
		return bytes.Compare(left.MeasurementID[:], right.MeasurementID[:])
	})
}

// artifactHashWriter is the typed stream the graph artifact hash digests. The
// scratch buffer batches small writes; a string larger than the buffer is
// written directly, so the buffer never grows to hold one long selector
// expression.
type artifactHashWriter struct {
	digest  hash.Hash
	scratch []byte
}

func newArtifactHashWriter() *artifactHashWriter {
	return &artifactHashWriter{digest: sha256.New(), scratch: make([]byte, 0, 4096)}
}

func (w *artifactHashWriter) finish() iocontracts.Sha256 {
	w.flush()
	return iocontracts.Sha256(hex.EncodeToString(w.digest.Sum(nil)))
}

func (w *artifactHashWriter) flush() {
	if len(w.scratch) > 0 {
		_, _ = w.digest.Write(w.scratch)
		w.scratch = w.scratch[:0]
	}
}

func (w *artifactHashWriter) bytes(value []byte) {
	if len(value) > cap(w.scratch) {
		w.flush()
		_, _ = w.digest.Write(value)
		return
	}
	if len(w.scratch)+len(value) > cap(w.scratch) {
		w.flush()
	}
	w.scratch = append(w.scratch, value...)
}

func (w *artifactHashWriter) u8(value uint8) {
	var encoded [1]byte
	encoded[0] = value
	w.bytes(encoded[:])
}

func (w *artifactHashWriter) u32(value uint32) {
	var encoded [4]byte
	binary.BigEndian.PutUint32(encoded[:], value)
	w.bytes(encoded[:])
}

func (w *artifactHashWriter) u64(value uint64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], value)
	w.bytes(encoded[:])
}

// rowCount is the row count of one graph table.
func (w *artifactHashWriter) rowCount(count int) {
	w.u64(uint64(count))
}

// listCount is the element count of one list field.
func (w *artifactHashWriter) listCount(count int) {
	w.u32(uint32(count))
}

func (w *artifactHashWriter) boolean(value bool) {
	if value {
		w.u8(1)
		return
	}
	w.u8(0)
}

// stringValue is a u32 byte length and the UTF-8 bytes. It carries every
// string field, every closed enum value, and the table and scheme names. The
// bytes are appended without an intermediate []byte, so a string field does
// not allocate.
func (w *artifactHashWriter) stringValue(value string) {
	w.u32(uint32(len(value)))
	if len(value) > cap(w.scratch) {
		w.flush()
		_, _ = io.WriteString(w.digest, value)
		return
	}
	if len(w.scratch)+len(value) > cap(w.scratch) {
		w.flush()
	}
	w.scratch = append(w.scratch, value...)
}

func (w *artifactHashWriter) optionalString(value *string) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.stringValue(*value)
}

// float64 writes the IEEE-754 bits big-endian. The digest covers a stored
// measurement exactly; it does not round through decimal text.
func (w *artifactHashWriter) float64(value float64) {
	w.u64(math.Float64bits(value))
}

func (w *artifactHashWriter) int64Value(value int64) {
	w.u64(uint64(value))
}

func (w *artifactHashWriter) optionalInt64(value *int64) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.int64Value(*value)
}

func (w *artifactHashWriter) optionalFloat64(value *float64) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.float64(*value)
}

func (w *artifactHashWriter) optionalBool(value *bool) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.boolean(*value)
}

func (w *artifactHashWriter) uuidValue(value uuid.UUID) {
	w.bytes(value[:])
}

func (w *artifactHashWriter) optionalUUID(value *uuid.UUID) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.uuidValue(*value)
}

func (w *artifactHashWriter) point(value iocontracts.Point3D) {
	w.float64(value.X)
	w.float64(value.Y)
	w.float64(value.Z)
}

func (w *artifactHashWriter) optionalPoint(value *iocontracts.Point3D) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.point(*value)
}

func (w *artifactHashWriter) vector(value iocontracts.Vector3D) {
	w.float64(value.X)
	w.float64(value.Y)
	w.float64(value.Z)
}

func (w *artifactHashWriter) optionalVector(value *iocontracts.Vector3D) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.vector(*value)
}

func (w *artifactHashWriter) boundingBox(value iocontracts.BoundingBox) {
	w.point(value.Min)
	w.point(value.Max)
}

func (w *artifactHashWriter) optionalBoundingBox(value *iocontracts.BoundingBox) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.boundingBox(*value)
}

func (w *artifactHashWriter) boundingBoxChange(value iocontracts.BoundingBoxChange) {
	w.boundingBox(value.Before)
	w.boundingBox(value.After)
}

func (w *artifactHashWriter) optionalBoundingBoxChange(value *iocontracts.BoundingBoxChange) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.boundingBoxChange(*value)
}

func (w *artifactHashWriter) topologyDelta(value iocontracts.TopologyDelta) {
	w.int64Value(value.FaceDelta)
	w.int64Value(value.EdgeDelta)
	w.int64Value(value.VertexDelta)
}

func (w *artifactHashWriter) optionalTopologyDelta(value *iocontracts.TopologyDelta) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.topologyDelta(*value)
}

func (w *artifactHashWriter) cadQueryWorkplaneFrame(value iocontracts.CadQueryWorkplaneFrame) {
	w.point(value.Origin)
	w.vector(value.XDirection)
	w.vector(value.Normal)
}

func (w *artifactHashWriter) optionalCadQueryWorkplaneFrame(value *iocontracts.CadQueryWorkplaneFrame) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.cadQueryWorkplaneFrame(*value)
}

func (w *artifactHashWriter) tolerance(value iocontracts.Tolerance) {
	w.stringValue(string(value.ValueKind))
	w.optionalFloat64(value.Value)
	if value.Unit == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.stringValue(string(*value.Unit))
}

func (w *artifactHashWriter) optionalTolerance(value *iocontracts.Tolerance) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.tolerance(*value)
}

func (w *artifactHashWriter) entity(value iocontracts.CADGraphEntity) {
	w.stringValue(value.ProgramID)
	w.stringValue(value.GraphSchemaVersion)
	w.uuidValue(value.EntityKey)
	w.stringValue(string(value.EntityType))
	w.stringValue(value.LocalID)
	w.optionalString(value.StateID)
	w.optionalString(value.OperationID)
	w.stringValue(value.Label)
	w.entityAttributes(value.Attributes)
}

func (w *artifactHashWriter) entityAttributes(value iocontracts.CADGraphEntityAttributes) {
	w.optionalScriptAttributes(value.CadQueryScript)
	w.optionalOperationAttributes(value.Operation)
	w.optionalFeatureAttributes(value.Feature)
	w.optionalStateAttributes(value.SolidState)
	w.optionalProbeAttributes(value.PointProbe)
	w.optionalFaceAttributes(value.Face)
	w.optionalEdgeAttributes(value.Edge)
	w.optionalVertexAttributes(value.Vertex)
	w.optionalEndpointAttributes(value.EdgeEndpoint)
	w.optionalCadQueryProfileAttributes(value.CadQueryProfile)
	w.optionalCadQueryWorkplaneAttributes(value.CadQueryWorkplane)
	w.optionalCadQueryPathAttributes(value.CadQueryPath)
	w.optionalCadQueryPathPointAttributes(value.CadQueryPathPoint)
	w.optionalCadQueryPathSegmentAttributes(value.CadQueryPathSegment)
	w.optionalRegionAttributes(value.Region)
	w.optionalCadQuerySelectorResultAttributes(value.CadQuerySelectorResult)
}

func (w *artifactHashWriter) scriptAttributes(value iocontracts.CadQueryScriptAttributes) {
	w.stringValue(value.ProgramSHA256)
	w.stringValue(value.NormalizationVersion)
	w.stringValue(value.ExtractorVersion)
	w.stringValue(value.RuntimeExtractionResultSHA256)
	w.stringValue(value.GraphIdentitySHA256)
}

func (w *artifactHashWriter) optionalScriptAttributes(value *iocontracts.CadQueryScriptAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.scriptAttributes(*value)
}

func (w *artifactHashWriter) operationAttributes(value iocontracts.OperationAttributes) {
	w.stringValue(value.OperationKind)
	w.stringValue(value.Method)
	w.int64Value(value.Order)
	w.int64Value(value.ProgramLine)
	w.optionalString(value.ResultVar)
}

func (w *artifactHashWriter) optionalOperationAttributes(value *iocontracts.OperationAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.operationAttributes(*value)
}

func (w *artifactHashWriter) featureAttributes(value iocontracts.FeatureAttributes) {
	w.stringValue(value.FeatureKind)
}

func (w *artifactHashWriter) optionalFeatureAttributes(value *iocontracts.FeatureAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.featureAttributes(*value)
}

func (w *artifactHashWriter) stateAttributes(value iocontracts.SolidStateAttributes) {
	w.int64Value(value.SequenceIndex)
	w.boolean(value.IsFinal)
	w.boolean(value.IsSolid)
	w.optionalString(value.ShapeHash)
}

func (w *artifactHashWriter) optionalStateAttributes(value *iocontracts.SolidStateAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.stateAttributes(*value)
}

func (w *artifactHashWriter) probeAttributes(value iocontracts.PointProbeAttributes) {
	w.int64Value(int64(value.ProbeIndex))
	w.boolean(value.IsInside)
	w.stringValue(string(value.Classifier))
	w.float64(value.Margin)
}

func (w *artifactHashWriter) optionalProbeAttributes(value *iocontracts.PointProbeAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.probeAttributes(*value)
}

func (w *artifactHashWriter) faceAttributes(value iocontracts.FaceAttributes) {
	w.stringValue(value.FingerprintSHA256)
	w.stringValue(string(value.FaceSurfaceKind))
	w.optionalVector(value.OutwardNormal)
	w.listCount(len(value.Position))
	for _, position := range value.Position {
		w.stringValue(string(position))
	}
}

func (w *artifactHashWriter) optionalFaceAttributes(value *iocontracts.FaceAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.faceAttributes(*value)
}

func (w *artifactHashWriter) edgeAttributes(value iocontracts.EdgeAttributes) {
	w.stringValue(value.FingerprintSHA256)
	w.stringValue(string(value.EdgeCurveKind))
	w.boolean(value.IsClosed)
}

func (w *artifactHashWriter) optionalEdgeAttributes(value *iocontracts.EdgeAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.edgeAttributes(*value)
}

func (w *artifactHashWriter) vertexAttributes(value iocontracts.VertexAttributes) {
	w.stringValue(value.FingerprintSHA256)
}

func (w *artifactHashWriter) optionalVertexAttributes(value *iocontracts.VertexAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.vertexAttributes(*value)
}

func (w *artifactHashWriter) endpointAttributes(value iocontracts.EdgeEndpointAttributes) {
	w.stringValue(string(value.End))
}

func (w *artifactHashWriter) optionalEndpointAttributes(value *iocontracts.EdgeEndpointAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.endpointAttributes(*value)
}

func (w *artifactHashWriter) cadQueryProfileAttributes(value iocontracts.CadQueryProfileAttributes) {
	w.stringValue(string(value.CadQueryProfileKind))
	w.boolean(value.IsClosed)
}

func (w *artifactHashWriter) optionalCadQueryProfileAttributes(value *iocontracts.CadQueryProfileAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.cadQueryProfileAttributes(*value)
}

func (w *artifactHashWriter) cadQueryWorkplaneAttributes(value iocontracts.CadQueryWorkplaneAttributes) {
	w.stringValue(string(value.CadQueryWorkplaneKind))
	if value.NamedPlane == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.stringValue(string(*value.NamedPlane))
}

func (w *artifactHashWriter) optionalCadQueryWorkplaneAttributes(value *iocontracts.CadQueryWorkplaneAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.cadQueryWorkplaneAttributes(*value)
}

func (w *artifactHashWriter) cadQueryPathAttributes(value iocontracts.CadQueryPathAttributes) {
	w.stringValue(string(value.PathKind))
	w.boolean(value.IsClosed)
}

func (w *artifactHashWriter) optionalCadQueryPathAttributes(value *iocontracts.CadQueryPathAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.cadQueryPathAttributes(*value)
}

func (w *artifactHashWriter) cadQueryPathPointAttributes(value iocontracts.CadQueryPathPointAttributes) {
	w.int64Value(value.Index)
}

func (w *artifactHashWriter) optionalCadQueryPathPointAttributes(value *iocontracts.CadQueryPathPointAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.cadQueryPathPointAttributes(*value)
}

func (w *artifactHashWriter) cadQueryPathSegmentAttributes(value iocontracts.CadQueryPathSegmentAttributes) {
	w.int64Value(value.Index)
	w.stringValue(string(value.SegmentKind))
}

func (w *artifactHashWriter) optionalCadQueryPathSegmentAttributes(value *iocontracts.CadQueryPathSegmentAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.cadQueryPathSegmentAttributes(*value)
}

func (w *artifactHashWriter) regionAttributes(value iocontracts.RegionAttributes) {
	w.stringValue(string(value.RegionSign))
	w.boolean(value.InFinalChain)
}

func (w *artifactHashWriter) optionalRegionAttributes(value *iocontracts.RegionAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.regionAttributes(*value)
}

func (w *artifactHashWriter) cadQuerySelectorResultAttributes(value iocontracts.CadQuerySelectorResultAttributes) {
	w.stringValue(value.CadQuerySelectorID)
	w.optionalString(value.CadQuerySelectorExpression)
	w.stringValue(string(value.CadQuerySelectorKind))
	w.int64Value(value.ProgramLine)
}

func (w *artifactHashWriter) optionalCadQuerySelectorResultAttributes(value *iocontracts.CadQuerySelectorResultAttributes) {
	if value == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.cadQuerySelectorResultAttributes(*value)
}

func (w *artifactHashWriter) relation(value iocontracts.GraphRelation) {
	w.stringValue(value.ProgramID)
	w.stringValue(value.GraphSchemaVersion)
	w.uuidValue(value.RelationID)
	w.stringValue(string(value.RelationType))
	w.uuidValue(value.FromEntityKey)
	w.uuidValue(value.ToEntityKey)
	w.optionalTolerance(value.Tolerance)
	w.stringValue(string(value.EvidenceKind))
	w.stringValue(value.EvidenceRule)
	w.evidenceRefs(value.EvidenceRefs)
}

func (w *artifactHashWriter) measurement(value iocontracts.GraphMeasurement) {
	w.stringValue(value.ProgramID)
	w.stringValue(value.GraphSchemaVersion)
	w.uuidValue(value.MeasurementID)
	w.uuidValue(value.SubjectEntityKey)
	w.optionalUUID(value.ObjectEntityKey)
	w.stringValue(string(value.MeasurementType))
	w.measurementValue(value.Value)
	w.stringValue(string(value.Unit))
	w.stringValue(string(value.EvidenceKind))
	w.stringValue(value.EvidenceRule)
	w.evidenceRefs(value.EvidenceRefs)
	w.optionalTolerance(value.Tolerance)
}

func (w *artifactHashWriter) measurementValue(value iocontracts.MeasurementValue) {
	w.stringValue(string(value.ValueKind))
	w.optionalFloat64(value.Scalar)
	w.optionalInt64(value.Integer)
	w.optionalBool(value.Boolean)
	w.optionalPoint(value.Point)
	w.optionalBoundingBox(value.BoundingBox)
	w.optionalBoundingBoxChange(value.BoundingBoxChange)
	w.optionalTopologyDelta(value.TopologyDelta)
	w.optionalCadQueryWorkplaneFrame(value.CadQueryWorkplaneFrame)
}

func (w *artifactHashWriter) evidenceRefs(value []iocontracts.EvidenceRef) {
	w.listCount(len(value))
	for _, evidence := range value {
		w.evidenceRef(evidence)
	}
}

func (w *artifactHashWriter) evidenceRef(value iocontracts.EvidenceRef) {
	w.stringValue(string(value.ValueKind))
	if value.GraphEntity == nil {
		w.u8(0)
	} else {
		w.u8(1)
		w.uuidValue(value.GraphEntity.EntityKey)
	}
	if value.Measurement == nil {
		w.u8(0)
	} else {
		w.u8(1)
		w.uuidValue(value.Measurement.MeasurementID)
	}
	if value.Operation == nil {
		w.u8(0)
	} else {
		w.u8(1)
		w.stringValue(value.Operation.OperationID)
	}
	if value.ProgramLine == nil {
		w.u8(0)
	} else {
		w.u8(1)
		w.int64Value(value.ProgramLine.ProgramLine)
	}
	if value.RuntimeArtifact == nil {
		w.u8(0)
		return
	}
	w.u8(1)
	w.stringValue(value.RuntimeArtifact.ArtifactURI)
	w.optionalString(value.RuntimeArtifact.ArtifactField)
}
