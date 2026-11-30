package iocontracts

import "github.com/google/uuid"

// File graph.go declares the 02c CAD graph models. The persisted graph is three
// Parquet tables: nodes, relations, and measurements.

// Point3D is a point in the program frame.
type Point3D struct {
	X float64 `json:"x" parquet:"x"`
	Y float64 `json:"y" parquet:"y"`
	Z float64 `json:"z" parquet:"z"`
}

// Vector3D is a direction in the program frame.
type Vector3D struct {
	X float64 `json:"x" parquet:"x"`
	Y float64 `json:"y" parquet:"y"`
	Z float64 `json:"z" parquet:"z"`
}

// BoundingBox is an axis-aligned bounding box.
type BoundingBox struct {
	Min Point3D `json:"min" parquet:"min"`
	Max Point3D `json:"max" parquet:"max"`
}

// BoundingBoxChange is a before/after bounding box.
type BoundingBoxChange struct {
	Before BoundingBox `json:"before" parquet:"before"`
	After  BoundingBox `json:"after"  parquet:"after"`
}

// TopologyDelta is a signed count change.
type TopologyDelta struct {
	FaceDelta   int64 `json:"face_delta"   parquet:"face_delta"`
	EdgeDelta   int64 `json:"edge_delta"   parquet:"edge_delta"`
	VertexDelta int64 `json:"vertex_delta" parquet:"vertex_delta"`
}

// CadQueryWorkplaneFrame is a measured CadQuery cadQueryWorkplane frame.
type CadQueryWorkplaneFrame struct {
	Origin     Point3D  `json:"origin"      parquet:"origin"`
	XDirection Vector3D `json:"x_direction" parquet:"x_direction"`
	Normal     Vector3D `json:"normal"      parquet:"normal"`
}

// CADGraphEntityType is the closed CAD graph graphEntity valueKind set.
type CADGraphEntityType string

const (
	CADGraphEntityCadQueryScript         CADGraphEntityType = "cadquery_program"
	CADGraphEntityOperation              CADGraphEntityType = "operation"
	CADGraphEntityFeature                CADGraphEntityType = "feature"
	CADGraphEntitySolidState             CADGraphEntityType = "solid_state"
	CADGraphEntityPointProbe             CADGraphEntityType = "point_probe"
	CADGraphEntityFace                   CADGraphEntityType = "face"
	CADGraphEntityEdge                   CADGraphEntityType = "edge"
	CADGraphEntityVertex                 CADGraphEntityType = "vertex"
	CADGraphEntityEdgeEndpoint           CADGraphEntityType = "edge_endpoint"
	CADGraphEntityCadQueryProfile        CADGraphEntityType = "cadquery_profile"
	CADGraphEntityCadQueryWorkplane      CADGraphEntityType = "cadquery_workplane"
	CADGraphEntityCadQueryPath           CADGraphEntityType = "cadquery_path"
	CADGraphEntityCadQueryPathPoint      CADGraphEntityType = "cadquery_path_point"
	CADGraphEntityCadQueryPathSegment    CADGraphEntityType = "cadquery_path_segment"
	CADGraphEntityRegion                 CADGraphEntityType = "region"
	CADGraphEntityCadQuerySelectorResult CADGraphEntityType = "cadquery_selector_result"
)

// CADGraphEntityPair is the synthetic subject of a stored pair residue
// measurement. It is never a CAD graph entity type: a pair distance row attaches to its two
// measured entities, and the completeness report names their measurement
// subject `pair` (graph-completeness.md §5).
const CADGraphEntityPair CADGraphEntityType = "pair"

// RelationType is the closed relation valueKind set.
type RelationType string

const (
	RelBefore          RelationType = "before"
	RelAfter           RelationType = "after"
	RelCreates         RelationType = "creates"
	RelUses            RelationType = "uses"
	RelDerivedFrom     RelationType = "derived_from"
	RelHasFace         RelationType = "has_face"
	RelHasEdge         RelationType = "has_edge"
	RelHasVertex       RelationType = "has_vertex"
	RelAdjacentTo      RelationType = "adjacent_to"
	RelHasPointProbe   RelationType = "has_point_probe"
	RelEndpointOf      RelationType = "endpoint_of"
	RelSameAs          RelationType = "same_as"
	RelSelectedFrom    RelationType = "selected_from"
	RelSelectedBy      RelationType = "selected_by"
	RelAddsMaterial    RelationType = "adds_material"
	RelRemovesMaterial RelationType = "removes_material"
	RelPartOf          RelationType = "part_of"
	RelCoplanarWith    RelationType = "coplanar_with"
	RelCoaxialWith     RelationType = "coaxial_with"
)

// MeasurementType is the closed measurement valueKind set.
type MeasurementType string

const (
	MeasureVolume                 MeasurementType = "volume"
	MeasureArea                   MeasurementType = "area"
	MeasureLength                 MeasurementType = "length"
	MeasureDistance               MeasurementType = "distance"
	MeasureBoundingBox            MeasurementType = "bounding_box"
	MeasureCentroid               MeasurementType = "centroid"
	MeasureProbePoint             MeasurementType = "probe_point"
	MeasureDistanceToFaceSurface  MeasurementType = "distance_to_face_surface"
	MeasureFaceCount              MeasurementType = "face_count"
	MeasureEdgeCount              MeasurementType = "edge_count"
	MeasureVertexCount            MeasurementType = "vertex_count"
	MeasureSelectedCount          MeasurementType = "selected_count"
	MeasureValidity               MeasurementType = "validity"
	MeasureVolumeChange           MeasurementType = "volume_change"
	MeasureBoundingBoxChange      MeasurementType = "bounding_box_change"
	MeasureTopologyChange         MeasurementType = "topology_change"
	MeasureCadQueryWorkplaneFrame MeasurementType = "workplane_frame"
)

// EvidenceKind is how a relation or measurement was obtained.
type EvidenceKind string

const (
	EvidenceDerived  EvidenceKind = "derived"
	EvidenceMeasured EvidenceKind = "measured"
)

// MeasurementValueKind is the closed measurement value discriminator.
type MeasurementValueKind string

const (
	MeasurementValueScalar            MeasurementValueKind = "scalar"
	MeasurementValueInteger           MeasurementValueKind = "integer"
	MeasurementValueBoolean           MeasurementValueKind = "boolean"
	MeasurementValuePoint             MeasurementValueKind = "point"
	MeasurementValueBoundingBox       MeasurementValueKind = "bounding_box"
	MeasurementValueBoundingBoxChange MeasurementValueKind = "bounding_box_change"
	MeasurementValueTopologyDelta     MeasurementValueKind = "topology_delta"
	MeasurementValueWorkplaneFrame    MeasurementValueKind = "workplane_frame"
)

// MeasurementValue is a tagged union; exactly one group matches ValueKind.
type MeasurementValue struct {
	ValueKind              MeasurementValueKind    `parquet:"kind"`
	Scalar                 *float64                `parquet:"scalar,optional"`
	Integer                *int64                  `parquet:"integer,optional"`
	Boolean                *bool                   `parquet:"boolean,optional"`
	Point                  *Point3D                `parquet:"point,optional"`
	BoundingBox            *BoundingBox            `parquet:"bounding_box,optional"`
	BoundingBoxChange      *BoundingBoxChange      `parquet:"bounding_box_change,optional"`
	TopologyDelta          *TopologyDelta          `parquet:"topology_delta,optional"`
	CadQueryWorkplaneFrame *CadQueryWorkplaneFrame `parquet:"workplane_frame,optional"`
}

// EvidenceRefKind is the closed evidence reference valueKind set.
type EvidenceRefKind string

const (
	EvidenceRefGraphEntity     EvidenceRefKind = "node"
	EvidenceRefMeasurement     EvidenceRefKind = "measurement"
	EvidenceRefOperation       EvidenceRefKind = "operation"
	EvidenceRefProgramLine     EvidenceRefKind = "source_line"
	EvidenceRefRuntimeArtifact EvidenceRefKind = "runtime_artifact"
)

// EntityEvidenceRef names a graph graphEntity.
type EntityEvidenceRef struct {
	EntityKey uuid.UUID `parquet:"node_id"`
}

// MeasurementEvidenceRef names a measurement row.
type MeasurementEvidenceRef struct {
	MeasurementID uuid.UUID `parquet:"measurement_id"`
}

// OperationEvidenceRef names an extraction operation.
type OperationEvidenceRef struct {
	OperationID string `parquet:"operation_id"`
}

// ProgramLineEvidenceRef names a one-based program line.
type ProgramLineEvidenceRef struct {
	ProgramLine int64 `parquet:"source_line"`
}

// RuntimeArtifactEvidenceRef names a runtime artifact field.
type RuntimeArtifactEvidenceRef struct {
	ArtifactURI   string  `parquet:"artifact_uri"`
	ArtifactField *string `parquet:"artifact_field,optional"`
}

// EvidenceRef is a tagged union; exactly one group matches ValueKind.
type EvidenceRef struct {
	ValueKind       EvidenceRefKind             `parquet:"kind"`
	GraphEntity     *EntityEvidenceRef          `parquet:"node,optional"`
	Measurement     *MeasurementEvidenceRef     `parquet:"measurement,optional"`
	Operation       *OperationEvidenceRef       `parquet:"operation,optional"`
	ProgramLine     *ProgramLineEvidenceRef     `parquet:"source_line,optional"`
	RuntimeArtifact *RuntimeArtifactEvidenceRef `parquet:"runtime_artifact,optional"`
}

// FaceSurfaceKind is a face's geometric surface category.
type FaceSurfaceKind string

const (
	FaceSurfacePlane    FaceSurfaceKind = "plane"
	FaceSurfaceCylinder FaceSurfaceKind = "cylinder"
	FaceSurfaceCone     FaceSurfaceKind = "cone"
	FaceSurfaceSphere   FaceSurfaceKind = "sphere"
	FaceSurfaceTorus    FaceSurfaceKind = "torus"
	FaceSurfaceBSpline  FaceSurfaceKind = "bspline"
	FaceSurfaceOther    FaceSurfaceKind = "other"
)

// LabeledFaceSurfaceKind reports whether a face surface kind has a label in
// prompts.yaml. `other` has no adjective, so a clue or a choice that names it
// is a render-time task defect (prompt-templates.md, "A label table is not a
// vocabulary of allowed graph values").
func LabeledFaceSurfaceKind(faceSurfaceKind FaceSurfaceKind) bool {
	return faceSurfaceKind != FaceSurfaceOther
}

// FramePosition is one extreme plane of the state bounding box.
type FramePosition string

const (
	PositionMinX FramePosition = "min_x"
	PositionMaxX FramePosition = "max_x"
	PositionMinY FramePosition = "min_y"
	PositionMaxY FramePosition = "max_y"
	PositionMinZ FramePosition = "min_z"
	PositionMaxZ FramePosition = "max_z"
)

// EdgeCurveKind is an edge's geometric curve category.
type EdgeCurveKind string

const (
	CurveLine      EdgeCurveKind = "line"
	CurveCircle    EdgeCurveKind = "circle"
	CurveEllipse   EdgeCurveKind = "ellipse"
	CurveHyperbola EdgeCurveKind = "hyperbola"
	CurveParabola  EdgeCurveKind = "parabola"
	CurveBSpline   EdgeCurveKind = "bspline"
	CurveOther     EdgeCurveKind = "other"
)

// EdgeEnd is an edge endpoint side.
type EdgeEnd string

const (
	EdgeEndStart EdgeEnd = "start"
	EdgeEndEnd   EdgeEnd = "end"
)

// CadQueryProfileKind is a CadQuery cadQueryProfile category.
type CadQueryProfileKind string

const (
	CadQueryProfileRectangle CadQueryProfileKind = "rectangle"
	CadQueryProfileCircle    CadQueryProfileKind = "circle"
	CadQueryProfileEllipse   CadQueryProfileKind = "ellipse"
	CadQueryProfilePolygon   CadQueryProfileKind = "polygon"
	CadQueryProfileSlot      CadQueryProfileKind = "slot"
	CadQueryProfileOther     CadQueryProfileKind = "other"
)

// LabeledCadQueryProfileKind reports whether a CadQuery profile kind has a
// label in prompts.yaml. See LabeledFaceSurfaceKind.
func LabeledCadQueryProfileKind(cadqueryProfileKind CadQueryProfileKind) bool {
	return cadqueryProfileKind != CadQueryProfileOther
}

// CadQueryWorkplaneKind is a CadQuery cadQueryWorkplane category.
type CadQueryWorkplaneKind string

const (
	CadQueryWorkplaneNamed  CadQueryWorkplaneKind = "named"
	CadQueryWorkplaneCustom CadQueryWorkplaneKind = "custom"
	CadQueryWorkplaneFace   CadQueryWorkplaneKind = "face"
)

// NamedPlane is a named CadQuery plane.
type NamedPlane string

const (
	NamedPlaneXY NamedPlane = "xy"
	NamedPlaneYZ NamedPlane = "yz"
	NamedPlaneXZ NamedPlane = "xz"
)

// PathKind is a CadQuery path category.
type PathKind string

const (
	PathLine     PathKind = "line"
	PathPolyline PathKind = "polyline"
	PathSpline   PathKind = "spline"
	PathArc      PathKind = "arc"
	PathHelix    PathKind = "helix"
	PathOther    PathKind = "other"
)

// PathSegmentKind is one path segment category.
type PathSegmentKind string

const (
	SegmentLine   PathSegmentKind = "line"
	SegmentArc    PathSegmentKind = "arc"
	SegmentSpline PathSegmentKind = "spline"
	SegmentOther  PathSegmentKind = "other"
)

// RegionSign is an added or removed region.
type RegionSign string

const (
	RegionAdded   RegionSign = "added"
	RegionRemoved RegionSign = "removed"
)

// CadQuerySelectorKind is a CadQuery selector category.
type CadQuerySelectorKind string

const (
	CadQuerySelectorString   CadQuerySelectorKind = "string"
	CadQuerySelectorCall     CadQuerySelectorKind = "call"
	CadQuerySelectorFilter   CadQuerySelectorKind = "filter"
	CadQuerySelectorImplicit CadQuerySelectorKind = "implicit"
)

// ProbeClassifier is the point-probe classifier.
type ProbeClassifier string

const (
	ProbeClassifierIsInside ProbeClassifier = "is_inside"
)

// CADGraphEntityAttributes is a tagged union; exactly one group matches EntityType.
type CADGraphEntityAttributes struct {
	CadQueryScript         *CadQueryScriptAttributes         `parquet:"cadquery_program,optional"`
	Operation              *OperationAttributes              `parquet:"operation,optional"`
	Feature                *FeatureAttributes                `parquet:"feature,optional"`
	SolidState             *SolidStateAttributes             `parquet:"solid_state,optional"`
	PointProbe             *PointProbeAttributes             `parquet:"point_probe,optional"`
	Face                   *FaceAttributes                   `parquet:"face,optional"`
	Edge                   *EdgeAttributes                   `parquet:"edge,optional"`
	Vertex                 *VertexAttributes                 `parquet:"vertex,optional"`
	EdgeEndpoint           *EdgeEndpointAttributes           `parquet:"edge_endpoint,optional"`
	CadQueryProfile        *CadQueryProfileAttributes        `parquet:"cadquery_profile,optional"`
	CadQueryWorkplane      *CadQueryWorkplaneAttributes      `parquet:"cadquery_workplane,optional"`
	CadQueryPath           *CadQueryPathAttributes           `parquet:"cadquery_path,optional"`
	CadQueryPathPoint      *CadQueryPathPointAttributes      `parquet:"cadquery_path_point,optional"`
	CadQueryPathSegment    *CadQueryPathSegmentAttributes    `parquet:"cadquery_path_segment,optional"`
	Region                 *RegionAttributes                 `parquet:"region,optional"`
	CadQuerySelectorResult *CadQuerySelectorResultAttributes `parquet:"cadquery_selector_result,optional"`
}

// CadQueryScriptAttributes are the program graphEntity attributes.
type CadQueryScriptAttributes struct {
	ProgramSHA256                 string `parquet:"program_sha256"`
	NormalizationVersion          string `parquet:"normalization_version"`
	ExtractorVersion              string `parquet:"extractor_version"`
	RuntimeExtractionResultSHA256 string `parquet:"runtime_extraction_result_sha256"`
	GraphIdentitySHA256           string `parquet:"graph_identity_sha256"`
}

// OperationAttributes are the operation graphEntity attributes.
type OperationAttributes struct {
	OperationKind string  `parquet:"operation_kind"`
	Method        string  `parquet:"method"`
	Order         int64   `parquet:"order"`
	ProgramLine   int64   `parquet:"source_line"`
	ResultVar     *string `parquet:"result_var,optional"`
}

// FeatureAttributes are the feature graphEntity attributes.
type FeatureAttributes struct {
	FeatureKind string `parquet:"feature_kind"`
}

// SolidStateAttributes are the solid-state graphEntity attributes.
type SolidStateAttributes struct {
	SequenceIndex int64   `parquet:"sequence_index"`
	IsFinal       bool    `parquet:"is_final"`
	IsSolid       bool    `parquet:"is_solid"`
	ShapeHash     *string `parquet:"shape_hash,optional"`
}

// PointProbeAttributes are the point-probe graphEntity attributes.
type PointProbeAttributes struct {
	ProbeIndex int             `parquet:"probe_index"`
	IsInside   bool            `parquet:"is_inside"`
	Classifier ProbeClassifier `parquet:"classifier"`
	Margin     float64         `parquet:"margin"`
}

// FaceAttributes are the face graphEntity attributes.
type FaceAttributes struct {
	FingerprintSHA256 string          `parquet:"fingerprint_sha256"`
	FaceSurfaceKind   FaceSurfaceKind `parquet:"face_surface_kind"`
	OutwardNormal     *Vector3D       `parquet:"outward_normal,optional"`
	Position          []FramePosition `parquet:"position"`
}

// EdgeAttributes are the edge graphEntity attributes.
type EdgeAttributes struct {
	FingerprintSHA256 string        `parquet:"fingerprint_sha256"`
	EdgeCurveKind     EdgeCurveKind `parquet:"edge_curve_kind"`
	IsClosed          bool          `parquet:"is_closed"`
}

// VertexAttributes are the vertex graphEntity attributes.
type VertexAttributes struct {
	FingerprintSHA256 string `parquet:"fingerprint_sha256"`
}

// EdgeEndpointAttributes are the edge-endpoint graphEntity attributes.
type EdgeEndpointAttributes struct {
	End EdgeEnd `parquet:"end"`
}

// CadQueryProfileAttributes are the cadQueryProfile graphEntity attributes.
type CadQueryProfileAttributes struct {
	CadQueryProfileKind CadQueryProfileKind `parquet:"profile_kind"`
	IsClosed            bool                `parquet:"is_closed"`
}

// CadQueryWorkplaneAttributes are the cadQueryWorkplane graphEntity attributes.
type CadQueryWorkplaneAttributes struct {
	CadQueryWorkplaneKind CadQueryWorkplaneKind `parquet:"workplane_kind"`
	NamedPlane            *NamedPlane           `parquet:"named_plane,optional"`
}

// CadQueryPathAttributes are the path graphEntity attributes.
type CadQueryPathAttributes struct {
	PathKind PathKind `parquet:"path_kind"`
	IsClosed bool     `parquet:"is_closed"`
}

// CadQueryPathPointAttributes are the path-point graphEntity attributes.
type CadQueryPathPointAttributes struct {
	Index int64 `parquet:"index"`
}

// CadQueryPathSegmentAttributes are the path-segment graphEntity attributes.
type CadQueryPathSegmentAttributes struct {
	Index       int64           `parquet:"index"`
	SegmentKind PathSegmentKind `parquet:"segment_kind"`
}

// RegionAttributes are the region graphEntity attributes.
type RegionAttributes struct {
	RegionSign RegionSign `parquet:"region_sign"`
	// InFinalChain is true when the region's after state is the final solid
	// state or an ancestor of it. A tool body that no final state contains is
	// false, and 03b excludes it from the region answer candidate set
	// (DS-REQ-47).
	InFinalChain bool `parquet:"in_final_chain"`
}

// CadQuerySelectorResultAttributes are the CadQuery selector result graph entity attributes.
// The expression is null for an implicit selector or a NearestToPointSelector
// (DS-REQ-40).
type CadQuerySelectorResultAttributes struct {
	CadQuerySelectorID         string               `parquet:"selector_id"`
	CadQuerySelectorExpression *string              `parquet:"selector_expression,optional"`
	CadQuerySelectorKind       CadQuerySelectorKind `parquet:"selector_kind"`
	ProgramLine                int64                `parquet:"source_line"`
}

// CADGraphEntity is one nodes.parquet row.
type CADGraphEntity struct {
	ProgramID          string                   `parquet:"program_id"`
	GraphSchemaVersion string                   `parquet:"graph_schema_version"`
	EntityKey          uuid.UUID                `parquet:"node_id"`
	EntityType         CADGraphEntityType       `parquet:"node_type"`
	LocalID            string                   `parquet:"local_id"`
	StateID            *string                  `parquet:"state_id,optional"`
	OperationID        *string                  `parquet:"operation_id,optional"`
	Label              string                   `parquet:"label"`
	Attributes         CADGraphEntityAttributes `parquet:"attributes"`
}

// GraphRelation is one relations.parquet row.
type GraphRelation struct {
	ProgramID          string        `parquet:"program_id"`
	GraphSchemaVersion string        `parquet:"graph_schema_version"`
	RelationID         uuid.UUID     `parquet:"relation_id"`
	RelationType       RelationType  `parquet:"relation_type"`
	FromEntityKey      uuid.UUID     `parquet:"from_node_id"`
	ToEntityKey        uuid.UUID     `parquet:"to_node_id"`
	Tolerance          *Tolerance    `parquet:"tolerance,optional"`
	EvidenceKind       EvidenceKind  `parquet:"evidence_kind"`
	EvidenceRule       string        `parquet:"evidence_rule"`
	EvidenceRefs       []EvidenceRef `parquet:"evidence_refs"`
}

// GraphMeasurement is one measurements.parquet row.
type GraphMeasurement struct {
	ProgramID          string           `parquet:"program_id"`
	GraphSchemaVersion string           `parquet:"graph_schema_version"`
	MeasurementID      uuid.UUID        `parquet:"measurement_id"`
	SubjectEntityKey   uuid.UUID        `parquet:"subject_node_id"`
	ObjectEntityKey    *uuid.UUID       `parquet:"object_node_id,optional"`
	MeasurementType    MeasurementType  `parquet:"measurement_type"`
	Value              MeasurementValue `parquet:"value"`
	Unit               MeasurementUnit  `parquet:"unit"`
	EvidenceKind       EvidenceKind     `parquet:"evidence_kind"`
	EvidenceRule       string           `parquet:"evidence_rule"`
	EvidenceRefs       []EvidenceRef    `parquet:"evidence_refs"`
	Tolerance          *Tolerance       `parquet:"tolerance,optional"`
}

// CADGraph is the logical aggregate of the three Parquet tables.
type CADGraph struct {
	ProgramID          string             `parquet:"program_id"`
	GraphSchemaVersion string             `parquet:"graph_schema_version"`
	Nodes              []CADGraphEntity   `parquet:"nodes"`
	Relations          []GraphRelation    `parquet:"relations"`
	Measurements       []GraphMeasurement `parquet:"measurements"`
}

// CompletenessDisposition is the completeness report outcome.
type CompletenessDisposition string

const (
	CompletenessComplete     CompletenessDisposition = "complete"
	CompletenessExtractorGap CompletenessDisposition = "extractor_gap"
	CompletenessCorpusDefect CompletenessDisposition = "corpus_defect"
	CompletenessContractGap  CompletenessDisposition = "contract_gap"
	CompletenessUnclassified CompletenessDisposition = "unclassified"
)

// ExpectedOrigin names where a completeness expectation came from.
type ExpectedOrigin string

const (
	ExpectedContractRule   ExpectedOrigin = "contract_rule"
	ExpectedUpstreamRecord ExpectedOrigin = "upstream_record"
	ExpectedEmissionRule   ExpectedOrigin = "emission_rule"
	ExpectedKernelOracle   ExpectedOrigin = "kernel_oracle"
	ExpectedGraphArtifact  ExpectedOrigin = "graph_artifact"
)

// EndpointPairEvidence is one missing or orphan endpoint pair.
type EndpointPairEvidence struct {
	SubjectEntityKey uuid.UUID     `parquet:"subject_node_id"`
	ObjectEntityKey  *uuid.UUID    `parquet:"object_node_id,optional"`
	EvidenceRefs     []EvidenceRef `parquet:"evidence_refs"`
}

// RelationCompleteness is one relation-valueKind report row.
type RelationCompleteness struct {
	RelationKind      RelationType           `parquet:"relation_kind"`
	SubjectKind       CADGraphEntityType     `parquet:"subject_kind"`
	ObjectKind        CADGraphEntityType     `parquet:"object_kind"`
	ExpectedCount     int64                  `parquet:"expected_count"`
	ActualCount       int64                  `parquet:"actual_count"`
	MissingCount      int64                  `parquet:"missing_count"`
	OrphanCount       int64                  `parquet:"orphan_count"`
	UnclassifiedCount int64                  `parquet:"unclassified_count"`
	ExpectedOrigin    ExpectedOrigin         `parquet:"expected_source"`
	ActualOrigin      ExpectedOrigin         `parquet:"actual_source"`
	MissingPairs      []EndpointPairEvidence `parquet:"missing_pairs"`
	OrphanPairs       []EndpointPairEvidence `parquet:"orphan_pairs"`
}

// CADGraphEntityCompleteness is one graphEntity-valueKind report row.
type CADGraphEntityCompleteness struct {
	EntityType        CADGraphEntityType `parquet:"node_kind"`
	ExpectedCount     int64              `parquet:"expected_count"`
	ActualCount       int64              `parquet:"actual_count"`
	MissingCount      int64              `parquet:"missing_count"`
	OrphanCount       int64              `parquet:"orphan_count"`
	UnclassifiedCount int64              `parquet:"unclassified_count"`
	ExpectedOrigin    ExpectedOrigin     `parquet:"expected_source"`
	ActualOrigin      ExpectedOrigin     `parquet:"actual_source"`
}

// MeasurementCompleteness is one measurement-valueKind report row.
type MeasurementCompleteness struct {
	SubjectKind       CADGraphEntityType `parquet:"subject_kind"`
	MeasurementKind   MeasurementType    `parquet:"measurement_kind"`
	ExpectedCount     int64              `parquet:"expected_count"`
	ActualCount       int64              `parquet:"actual_count"`
	MissingCount      int64              `parquet:"missing_count"`
	OrphanCount       int64              `parquet:"orphan_count"`
	UnclassifiedCount int64              `parquet:"unclassified_count"`
	ExpectedOrigin    ExpectedOrigin     `parquet:"expected_source"`
	ActualOrigin      ExpectedOrigin     `parquet:"actual_source"`
}

// DerivedPredicateCompleteness is one derived-predicate completeness row. A
// derived predicate is not a stored graph row, so it has no expected or actual
// count: it is complete when every primitive reference exists and the rule
// version is the constructor version
// (extraction/graph-completeness.md#8-1-derived-predicates).
type DerivedPredicateCompleteness struct {
	Predicate     string                  `parquet:"predicate"`
	Form          string                  `parquet:"form"`
	RuleVersion   string                  `parquet:"rule_version"`
	PrimitiveRefs []EvidenceRef           `parquet:"primitive_refs"`
	Present       bool                    `parquet:"present"`
	Disposition   CompletenessDisposition `parquet:"disposition"`
}

// GraphCompletenessReport is written by 02c next to the graph.
type GraphCompletenessReport struct {
	ProgramID               string                         `parquet:"program_id"`
	GraphArtifactSHA256     string                         `parquet:"graph_artifact_sha256"`
	GraphArtifactHashScheme string                         `parquet:"graph_artifact_hash_scheme"`
	ExtractorVersion        string                         `parquet:"extractor_version"`
	CanonicalizationVersion string                         `parquet:"canonicalization_version"`
	TolerancePolicyVersion  int                            `parquet:"tolerance_policy_version"`
	TolerancePolicySHA256   string                         `parquet:"tolerance_policy_sha256"`
	Rows                    []RelationCompleteness         `parquet:"rows"`
	EntityRows              []CADGraphEntityCompleteness   `parquet:"node_rows"`
	MeasurementRows         []MeasurementCompleteness      `parquet:"measurement_rows"`
	DerivedRows             []DerivedPredicateCompleteness `parquet:"derived_rows"`
	Disposition             CompletenessDisposition        `parquet:"disposition"`
}
