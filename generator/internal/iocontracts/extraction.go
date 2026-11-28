package iocontracts

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// File extraction.go declares the 02a AST and 02b runtime artifact rows. The
// walking skeleton writes the columns 02c and 03b read; the full expression
// tree projection belongs to the 02a depth work (P0-W3).

// ASTSchemaVersion is the 02a schema version.
const ASTSchemaVersion = "cadqa-ast-v2"

// RuntimeSchemaVersion is the 02b schema version.
const RuntimeSchemaVersion = "cadqa-runtime-v3"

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
	ProgramID                 string    `json:"program_id" parquet:"program_id"`
	ProgramSHA256             string    `json:"program_sha256" parquet:"program_sha256"`
	NormalizationVersion      string    `json:"normalization_version" parquet:"normalization_version"`
	ExtractorVersion          string    `json:"extractor_version" parquet:"extractor_version"`
	ASTSchemaVersion          string    `json:"ast_schema_version" parquet:"ast_schema_version"`
	CanonicalizationVersion   string    `json:"canonicalization_version" parquet:"canonicalization_version"`
	ASTStatus                 ASTStatus `json:"ast_status" parquet:"ast_status"`
	ImportAlias               *string   `json:"import_alias" parquet:"import_alias,optional"`
	ASTExtractionResultSHA256 *string   `json:"ast_extraction_result_sha256" parquet:"ast_extraction_result_sha256,optional"`
	FailureKind               *string   `json:"failure_kind" parquet:"failure_kind,optional"`
	FailureMessage            *string   `json:"failure_message" parquet:"failure_message,optional"`
	FailureLine               *int64    `json:"failure_line" parquet:"failure_line,optional"`
	ASTJSON                   *string   `json:"ast_json" parquet:"ast_json,optional,json"`
}

// ASTDocument is the canonical ast_json document.
type ASTDocument struct {
	Operations []ASTOperationRow `json:"operations"`
	Aliases    []ASTAliasRow     `json:"aliases"`
	Workplanes []ASTWorkplaneRow `json:"workplanes"`
	Profiles   []ASTProfileRow   `json:"profiles"`
	Paths      []ASTPathRow      `json:"paths"`
	Selectors  []ASTSelectorRow  `json:"selectors"`
}

// ASTOperationRow is one document operation member.
type ASTOperationRow struct {
	OperationID      string   `json:"operation_id"`
	Order            int64    `json:"order"`
	ProgramLine      int64    `json:"source_line"`
	TextSpan         TextSpan `json:"source_span"`
	ResultVar        string   `json:"result_var"`
	Method           string   `json:"method"`
	OperationKind    string   `json:"operation_kind"`
	ReceiverVar      *string  `json:"receiver_var"`
	InputVars        []string `json:"input_vars"`
	IsStateProducing bool     `json:"is_state_producing"`
	FeatureKind      *string  `json:"feature_kind"`
	SolidKind        *string  `json:"solid_kind"`
}

// ASTAliasRow is one document alias member.
type ASTAliasRow struct {
	AliasID     string   `json:"alias_id"`
	AliasKind   string   `json:"alias_kind"`
	Order       int64    `json:"order"`
	ProgramLine int64    `json:"source_line"`
	ResultVar   string   `json:"result_var"`
	TargetVar   *string  `json:"target_var"`
	TextSpan    TextSpan `json:"source_span"`
}

// ASTWorkplaneRow is one document CadQuery workplane member.
type ASTWorkplaneRow struct {
	CadQueryWorkplaneID            string                `json:"workplane_id"`
	OperationID                    string                `json:"operation_id"`
	CadQueryWorkplaneKind          CadQueryWorkplaneKind `json:"workplane_kind"`
	NamedPlane                     *NamedPlane           `json:"named_plane"`
	Origin                         *Point3D              `json:"origin"`
	XDirection                     *Vector3D             `json:"x_direction"`
	Normal                         *Vector3D             `json:"normal"`
	FrameStatus                    string                `json:"frame_status"`
	DerivedFromCadQueryWorkplaneID *string               `json:"derived_from_workplane_id"`
	UpstreamCadQuerySelectorID     *string               `json:"source_selector_id"`
	Offset                         *CanonicalDouble      `json:"offset"`
	Tag                            *string               `json:"tag"`
	TextSpan                       TextSpan              `json:"source_span"`
}

// ASTProfileRow is one document CadQuery profile member.
type ASTProfileRow struct {
	CadQueryProfileID   string              `json:"profile_id"`
	OperationID         string              `json:"operation_id"`
	CadQueryProfileKind CadQueryProfileKind `json:"profile_kind"`
	Points              []Point2D           `json:"points"`
	IsClosed            bool                `json:"is_closed"`
	CadQueryWorkplaneID *string             `json:"workplane_id"`
	TextSpan            TextSpan            `json:"source_span"`
}

// Point2D is a point on a sketch plane.
type Point2D struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// CanonicalDouble is a double read from canonical JSON. Canonical JSON stores
// every double as its canonical decimal text (`canonicalization.md`), so the
// decoder accepts a JSON string as well as a JSON number.
type CanonicalDouble float64

func (value *CanonicalDouble) UnmarshalJSON(data []byte) error {
	decoded, err := decodeCanonicalDouble(data)
	if err != nil {
		return err
	}
	*value = CanonicalDouble(decoded)
	return nil
}

func decodeCanonicalDouble(data []byte) (float64, error) {
	text := strings.TrimSpace(string(data))
	if text == "null" {
		return 0, nil
	}
	if strings.HasPrefix(text, `"`) {
		var decoded string
		if err := json.Unmarshal(data, &decoded); err != nil {
			return 0, err
		}
		text = decoded
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, fmt.Errorf("decode canonical double %q: %w", text, err)
	}
	return value, nil
}

func (point *Point2D) UnmarshalJSON(data []byte) error {
	var decoded struct {
		X CanonicalDouble `json:"x"`
		Y CanonicalDouble `json:"y"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	point.X, point.Y = float64(decoded.X), float64(decoded.Y)
	return nil
}

func (point *Point3D) UnmarshalJSON(data []byte) error {
	var decoded struct {
		X CanonicalDouble `json:"x"`
		Y CanonicalDouble `json:"y"`
		Z CanonicalDouble `json:"z"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	point.X, point.Y, point.Z = float64(decoded.X), float64(decoded.Y), float64(decoded.Z)
	return nil
}

func (vector *Vector3D) UnmarshalJSON(data []byte) error {
	var decoded struct {
		X CanonicalDouble `json:"x"`
		Y CanonicalDouble `json:"y"`
		Z CanonicalDouble `json:"z"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	vector.X, vector.Y, vector.Z = float64(decoded.X), float64(decoded.Y), float64(decoded.Z)
	return nil
}

// ASTPathRow is one document CadQuery path member.
type ASTPathRow struct {
	PathID              string   `json:"path_id"`
	OperationID         string   `json:"operation_id"`
	PathKind            PathKind `json:"path_kind"`
	IsClosed            bool     `json:"is_closed"`
	CadQueryWorkplaneID *string  `json:"workplane_id"`
	TextSpan            TextSpan `json:"source_span"`
}

// ASTSelectorRow is one document CadQuery selector member.
type ASTSelectorRow struct {
	CadQuerySelectorID         string               `json:"selector_id"`
	OperationID                string               `json:"operation_id"`
	CadQuerySelectorKind       CadQuerySelectorKind `json:"selector_kind"`
	SelectedEntityCategory     string               `json:"selected_entity_category"`
	CadQuerySelectorExpression *string              `json:"selector_expression"`
	ReceiverVar                string               `json:"receiver_var"`
	TextSpan                   TextSpan             `json:"source_span"`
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

// RuntimeTimingRow is one 02b timings.parquet row. It is a run-level
// measurement report: it is excluded from the runtime result hash and from the
// 02b unit identity.
type RuntimeTimingRow struct {
	TimingSchemaVersion string `parquet:"timing_schema_version"`
	ProgramID           string `parquet:"program_id"`
	ProgramSHA256       string `parquet:"program_sha256"`
	Status              string `parquet:"status"`
	CacheStatus         string `parquet:"cache_status"`
	WorkerReadyMS       *int64 `parquet:"worker_ready_ms,optional"`
	ImportMS            *int64 `parquet:"import_ms,optional"`
	ExecutionWallMS     *int64 `parquet:"execution_wall_ms,optional"`
	CPUMs               *int64 `parquet:"cpu_ms,optional"`
	PeakRSSBytes        *int64 `parquet:"peak_rss_bytes,optional"`
	TimeoutSeconds      int64  `parquet:"timeout_seconds"`
	MemoryLimitBytes    int64  `parquet:"memory_limit_bytes"`
	EnvironmentID       string `parquet:"environment_id"`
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
	SelectedEntityIDs        []string `parquet:"selected_entity_ids,list"`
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

// RuntimeRegionRow is one runtime_regions row.
type RuntimeRegionRow struct {
	ProgramID     string  `parquet:"program_id"`
	ProgramSHA256 string  `parquet:"program_sha256"`
	RegionID      string  `parquet:"region_id"`
	OperationID   string  `parquet:"operation_id"`
	RegionSign    string  `parquet:"region_sign"`
	BeforeStateID *string `parquet:"before_state_id,optional"`
	AfterStateID  string  `parquet:"after_state_id"`
	Volume        float64 `parquet:"volume"`
	Area          float64 `parquet:"area"`
	BBoxMin       Point3D `parquet:"bbox_min"`
	BBoxMax       Point3D `parquet:"bbox_max"`
	Centroid      Point3D `parquet:"centroid"`
}

// RuntimeProfileAreaRow is one runtime_profile_areas row.
type RuntimeProfileAreaRow struct {
	ProgramID         string  `parquet:"program_id"`
	ProgramSHA256     string  `parquet:"program_sha256"`
	CadQueryProfileID string  `parquet:"profile_id"`
	OperationID       string  `parquet:"operation_id"`
	Area              float64 `parquet:"area"`
	KernelCall        string  `parquet:"kernel_call"`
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
