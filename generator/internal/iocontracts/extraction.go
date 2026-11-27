package iocontracts

// File extraction.go declares the 02a AST and 02b runtime artifact rows. The
// walking skeleton writes the columns 02c and 03b read; the full expression
// tree projection belongs to the 02a depth work (P0-W3).

// ASTSchemaVersion is the 02a schema version.
const ASTSchemaVersion = "cadqa-ast-v1"

// RuntimeSchemaVersion is the 02b schema version.
const RuntimeSchemaVersion = "cadqa-runtime-v2"

// CanonicalizationVersion is the extraction canonicalization version.
const CanonicalizationVersion = "cadqa-extract-canonicalization-v1"

// ASTStatus is the 02a terminal result.
type ASTStatus string

const (
	ASTStatusSuccess ASTStatus = "success"
	ASTStatusFailure ASTStatus = "failure"
)

// RuntimeStatus is the 02b terminal result.
type RuntimeStatus string

const (
	RuntimeStatusSuccess RuntimeStatus = "success"
	RuntimeStatusFailure RuntimeStatus = "failure"
)

// TextSpan is a one-based program text span. The end position is exclusive.
type TextSpan struct {
	StartLine   int64 `json:"start_line"   parquet:"start_line"`
	StartColumn int64 `json:"start_column" parquet:"start_column"`
	EndLine     int64 `json:"end_line"     parquet:"end_line"`
	EndColumn   int64 `json:"end_column"   parquet:"end_column"`
}

// ASTProgramRow is the ast_program row.
type ASTProgramRow struct {
	ProgramID                 string    `parquet:"program_id"`
	ProgramSHA256             string    `parquet:"program_sha256"`
	NormalizationVersion      string    `parquet:"normalization_version"`
	ExtractorVersion          string    `parquet:"extractor_version"`
	ASTSchemaVersion          string    `parquet:"ast_schema_version"`
	CanonicalizationVersion   string    `parquet:"canonicalization_version"`
	ASTStatus                 ASTStatus `parquet:"ast_status"`
	ImportAlias               *string   `parquet:"import_alias,optional"`
	ASTExtractionResultSHA256 *string   `parquet:"ast_extraction_result_sha256,optional"`
	FailureKind               *string   `parquet:"failure_kind,optional"`
	FailureMessage            *string   `parquet:"failure_message,optional"`
	FailureLine               *int64    `parquet:"failure_line,optional"`
}

// ASTOperationRow is one ast_operations row.
type ASTOperationRow struct {
	ProgramID        string   `parquet:"program_id"`
	ProgramSHA256    string   `parquet:"program_sha256"`
	OperationID      string   `parquet:"operation_id"`
	Order            int64    `parquet:"order"`
	ProgramLine      int64    `parquet:"source_line"`
	TextSpan         TextSpan `parquet:"source_span"`
	ResultVar        string   `parquet:"result_var"`
	Method           string   `parquet:"method"`
	OperationKind    string   `parquet:"operation_kind"`
	ReceiverVar      *string  `parquet:"receiver_var,optional"`
	InputVars        []string `parquet:"input_vars"`
	IsStateProducing bool     `parquet:"is_state_producing"`
	FeatureKind      *string  `parquet:"feature_kind,optional"`
	SolidKind        *string  `parquet:"solid_kind,optional"`
}

// ASTAliasRow is one ast_aliases row.
type ASTAliasRow struct {
	ProgramID     string   `parquet:"program_id"`
	ProgramSHA256 string   `parquet:"program_sha256"`
	AliasID       string   `parquet:"alias_id"`
	AliasKind     string   `parquet:"alias_kind"`
	Order         int64    `parquet:"order"`
	ProgramLine   int64    `parquet:"source_line"`
	ResultVar     string   `parquet:"result_var"`
	TargetVar     *string  `parquet:"target_var,optional"`
	TextSpan      TextSpan `parquet:"source_span"`
}

// ASTWorkplaneRow is one ast_workplanes row.
type ASTWorkplaneRow struct {
	ProgramID                      string                `parquet:"program_id"`
	ProgramSHA256                  string                `parquet:"program_sha256"`
	CadQueryWorkplaneID            string                `parquet:"workplane_id"`
	OperationID                    string                `parquet:"operation_id"`
	CadQueryWorkplaneKind          CadQueryWorkplaneKind `parquet:"workplane_kind"`
	NamedPlane                     *NamedPlane           `parquet:"named_plane,optional"`
	Origin                         *Point3D              `parquet:"origin,optional"`
	XDirection                     *Vector3D             `parquet:"x_direction,optional"`
	Normal                         *Vector3D             `parquet:"normal,optional"`
	FrameStatus                    string                `parquet:"frame_status"`
	DerivedFromCadQueryWorkplaneID *string               `parquet:"derived_from_workplane_id,optional"`
	UpstreamCadQuerySelectorID     *string               `parquet:"source_selector_id,optional"`
	Offset                         *float64              `parquet:"offset,optional"`
	Tag                            *string               `parquet:"tag,optional"`
	TextSpan                       TextSpan              `parquet:"source_span"`
}

// ASTProfileRow is one ast_profiles row.
type ASTProfileRow struct {
	ProgramID           string              `parquet:"program_id"`
	ProgramSHA256       string              `parquet:"program_sha256"`
	CadQueryProfileID   string              `parquet:"profile_id"`
	OperationID         string              `parquet:"operation_id"`
	CadQueryProfileKind CadQueryProfileKind `parquet:"profile_kind"`
	Points              []Point2D           `parquet:"points"`
	IsClosed            bool                `parquet:"is_closed"`
	CadQueryWorkplaneID *string             `parquet:"workplane_id,optional"`
	TextSpan            TextSpan            `parquet:"source_span"`
}

// Point2D is a point on a sketch plane.
type Point2D struct {
	X float64 `json:"x" parquet:"x"`
	Y float64 `json:"y" parquet:"y"`
}

// ASTPathRow is one ast_paths row.
type ASTPathRow struct {
	ProgramID           string   `parquet:"program_id"`
	ProgramSHA256       string   `parquet:"program_sha256"`
	PathID              string   `parquet:"path_id"`
	OperationID         string   `parquet:"operation_id"`
	PathKind            PathKind `parquet:"path_kind"`
	IsClosed            bool     `parquet:"is_closed"`
	CadQueryWorkplaneID *string  `parquet:"workplane_id,optional"`
	TextSpan            TextSpan `parquet:"source_span"`
}

// ASTSelectorRow is one ast_selectors row.
type ASTSelectorRow struct {
	ProgramID                  string               `parquet:"program_id"`
	ProgramSHA256              string               `parquet:"program_sha256"`
	CadQuerySelectorID         string               `parquet:"selector_id"`
	OperationID                string               `parquet:"operation_id"`
	CadQuerySelectorKind       CadQuerySelectorKind `parquet:"selector_kind"`
	SelectedEntityCategory     string               `parquet:"selected_entity_category"`
	CadQuerySelectorExpression *string              `parquet:"selector_expression,optional"`
	ReceiverVar                string               `parquet:"receiver_var"`
	TextSpan                   TextSpan             `parquet:"source_span"`
}

// ASTFailureRow is one ast_failures row.
type ASTFailureRow struct {
	ProgramID     string `parquet:"program_id"`
	ProgramSHA256 string `parquet:"program_sha256"`
	FailureKind   string `parquet:"failure_kind"`
	Message       string `parquet:"message"`
	ProgramLine   *int64 `parquet:"source_line,optional"`
}

// RuntimeProgramRow is the runtime_program row.
type RuntimeProgramRow struct {
	ProgramID                     string        `parquet:"program_id"`
	ProgramSHA256                 string        `parquet:"program_sha256"`
	NormalizationVersion          string        `parquet:"normalization_version"`
	ExtractorVersion              string        `parquet:"extractor_version"`
	RuntimeSchemaVersion          string        `parquet:"runtime_schema_version"`
	CanonicalizationVersion       string        `parquet:"canonicalization_version"`
	ASTExtractionResultSHA256     string        `parquet:"ast_extraction_result_sha256"`
	RuntimeStatus                 RuntimeStatus `parquet:"runtime_status"`
	RuntimeExtractionResultSHA256 *string       `parquet:"runtime_extraction_result_sha256,optional"`
	PythonVersion                 string        `parquet:"python_version"`
	CadQueryVersion               string        `parquet:"cadquery_version"`
	OCPVersion                    string        `parquet:"ocp_version"`
	TimeoutSeconds                int64         `parquet:"timeout_seconds"`
	MemoryBytes                   int64         `parquet:"memory_bytes"`
	EnvironmentID                 string        `parquet:"environment_id"`
	CacheKey                      string        `parquet:"cache_key"`
}

// RuntimeRecordingRow is one runtime_recordings row.
type RuntimeRecordingRow struct {
	ProgramID                string   `parquet:"program_id"`
	ProgramSHA256            string   `parquet:"program_sha256"`
	OperationID              string   `parquet:"operation_id"`
	ResultVar                string   `parquet:"result_var"`
	ResultKind               string   `parquet:"result_kind"`
	StateID                  *string  `parquet:"state_id,optional"`
	CadQuerySelectorResultID *string  `parquet:"selector_result_id,optional"`
	TextSpan                 TextSpan `parquet:"source_span"`
}

// CADTopologyIdentity is the canonical geometry of one entity.
type CADTopologyIdentity struct {
	Point    *Point3D     `parquet:"point,optional"`
	Start    *Point3D     `parquet:"start,optional"`
	End      *Point3D     `parquet:"end,optional"`
	Length   *float64     `parquet:"length,optional"`
	Centroid *Point3D     `parquet:"centroid,optional"`
	Area     *float64     `parquet:"area,optional"`
	Normal   *Vector3D    `parquet:"normal,optional"`
	BBox     *BoundingBox `parquet:"bbox,optional"`
}

// RuntimeEntityRow is one runtime_entities row.
type RuntimeEntityRow struct {
	ProgramID         string              `parquet:"program_id"`
	ProgramSHA256     string              `parquet:"program_sha256"`
	StateID           string              `parquet:"state_id"`
	EntityKey         string              `parquet:"entity_id"`
	EntityCategory    string              `parquet:"entity_category"`
	Fingerprint       CADTopologyIdentity `parquet:"fingerprint"`
	FingerprintSHA256 string              `parquet:"fingerprint_sha256"`
	FaceSurfaceKind   *string             `parquet:"face_surface_kind,optional"`
	EdgeCurveKind     *string             `parquet:"edge_curve_kind,optional"`
	IsClosed          *bool               `parquet:"is_closed,optional"`
}

// RuntimeStateRow is one runtime_states row.
type RuntimeStateRow struct {
	ProgramID      string   `parquet:"program_id"`
	ProgramSHA256  string   `parquet:"program_sha256"`
	StateID        string   `parquet:"state_id"`
	OperationID    string   `parquet:"operation_id"`
	ShapeHash      string   `parquet:"shape_hash"`
	IsSolid        bool     `parquet:"is_solid"`
	IsValid        bool     `parquet:"is_valid"`
	Volume         float64  `parquet:"volume"`
	BBoxMin        Point3D  `parquet:"bbox_min"`
	BBoxMax        Point3D  `parquet:"bbox_max"`
	Centroid       Point3D  `parquet:"centroid"`
	FaceCount      int64    `parquet:"face_count"`
	EdgeCount      int64    `parquet:"edge_count"`
	VertexCount    int64    `parquet:"vertex_count"`
	EntityTableRef string   `parquet:"entity_table_ref"`
	TextSpan       TextSpan `parquet:"source_span"`
}

// RuntimeTopologyRow is one runtime_topology row.
type RuntimeTopologyRow struct {
	ProgramID     string `parquet:"program_id"`
	ProgramSHA256 string `parquet:"program_sha256"`
	TopologyID    string `parquet:"topology_id"`
	StateID       string `parquet:"state_id"`
	RelationKind  string `parquet:"relation_kind"`
	FromEntityKey string `parquet:"from_entity_id"`
	ToEntityKey   string `parquet:"to_entity_id"`
}

// RuntimeWorkplaneRow is one runtime_workplanes row.
type RuntimeWorkplaneRow struct {
	ProgramID             string                `parquet:"program_id"`
	ProgramSHA256         string                `parquet:"program_sha256"`
	CadQueryWorkplaneID   string                `parquet:"workplane_id"`
	OperationID           string                `parquet:"operation_id"`
	Origin                Point3D               `parquet:"origin"`
	XDirection            Vector3D              `parquet:"x_direction"`
	Normal                Vector3D              `parquet:"normal"`
	CadQueryWorkplaneKind CadQueryWorkplaneKind `parquet:"workplane_kind"`
	NamedPlane            *NamedPlane           `parquet:"named_plane,optional"`
	TextSpan              TextSpan              `parquet:"source_span"`
}

// RuntimeSelectorRow is one runtime_selectors row.
type RuntimeSelectorRow struct {
	ProgramID                string   `parquet:"program_id"`
	ProgramSHA256            string   `parquet:"program_sha256"`
	CadQuerySelectorResultID string   `parquet:"selector_result_id"`
	CadQuerySelectorID       string   `parquet:"selector_id"`
	SelectedEntityCategory   string   `parquet:"selected_entity_category"`
	StateID                  string   `parquet:"state_id"`
	SelectedEntityIDs        []string `parquet:"selected_entity_ids"`
	Count                    int64    `parquet:"count"`
	TextSpan                 TextSpan `parquet:"source_span"`
}

// RuntimePointProbeRow is one runtime_point_probes row.
type RuntimePointProbeRow struct {
	ProgramID             string    `parquet:"program_id"`
	ProgramSHA256         string    `parquet:"program_sha256"`
	ProbeID               string    `parquet:"probe_id"`
	StateID               string    `parquet:"state_id"`
	ProbeIndex            int64     `parquet:"probe_index"`
	Point                 Point3D   `parquet:"point"`
	IsInside              bool      `parquet:"is_inside"`
	DistanceToFaceSurface float64   `parquet:"distance_to_face_surface"`
	Classifier            string    `parquet:"classifier"`
	Margin                float64   `parquet:"margin"`
	TextSpan              *TextSpan `parquet:"source_span,optional"`
}

// RuntimePairDistanceRow is one runtime_pair_distances row.
type RuntimePairDistanceRow struct {
	ProgramID        string  `parquet:"program_id"`
	ProgramSHA256    string  `parquet:"program_sha256"`
	PairID           string  `parquet:"pair_id"`
	StateID          string  `parquet:"state_id"`
	SubjectEntityKey string  `parquet:"subject_entity_id"`
	ObjectEntityKey  string  `parquet:"object_entity_id"`
	SubjectCategory  string  `parquet:"subject_category"`
	ObjectCategory   string  `parquet:"object_category"`
	Distance         float64 `parquet:"distance"`
	KernelCall       string  `parquet:"kernel_call"`
}

// RuntimeEffectRow is one runtime_effects row.
type RuntimeEffectRow struct {
	ProgramID      string             `parquet:"program_id"`
	ProgramSHA256  string             `parquet:"program_sha256"`
	EffectID       string             `parquet:"effect_id"`
	OperationID    string             `parquet:"operation_id"`
	BeforeStateID  *string            `parquet:"before_state_id,optional"`
	AfterStateID   string             `parquet:"after_state_id"`
	VolumeChange   *float64           `parquet:"volume_change,optional"`
	BBoxChange     *BoundingBoxChange `parquet:"bbox_change,optional"`
	TopologyChange *TopologyDelta     `parquet:"topology_change,optional"`
}

// RuntimeFailureRow is one runtime_failures row.
type RuntimeFailureRow struct {
	ProgramID     string    `parquet:"program_id"`
	ProgramSHA256 string    `parquet:"program_sha256"`
	ErrorKind     string    `parquet:"error_kind"`
	OperationID   *string   `parquet:"operation_id,optional"`
	Message       string    `parquet:"message"`
	ProgramLine   *int64    `parquet:"source_line,optional"`
	TextSpan      *TextSpan `parquet:"source_span,optional"`
	CacheKey      string    `parquet:"cache_key"`
}
