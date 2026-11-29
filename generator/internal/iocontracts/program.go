package iocontracts

// File program.go declares the 01 external dataset ETL models.

// Tier is the CADEvolve tier a program belongs to. It is derived from
// source_subtree; it is never inferred from a collection or generator ID.
type Tier string

const (
	TierC Tier = "C"
	TierP Tier = "P"
)

// UpstreamCollection is a CADEvolve collection name.
type UpstreamCollection string

const (
	CollectionABCC          UpstreamCollection = "ABC-C"
	CollectionCADEvolveCore UpstreamCollection = "CADEvolve-C-core"
	CollectionShapeNetC     UpstreamCollection = "ShapeNet-C"
)

// FeatureTag is a CADEvolve cache feature tag.
type FeatureTag string

const (
	TagVoidCut              FeatureTag = "void_cut"
	TagKernelFaceSelector   FeatureTag = "kernel_face_selector"
	TagKernelEdgeSelector   FeatureTag = "kernel_edge_selector"
	TagKernelVertexSelector FeatureTag = "kernel_vertex_selector"
	TagProfilePolyline      FeatureTag = "profile_polyline"
	TagPathCurve            FeatureTag = "path_curve"
)

// ExclusionReason is the closed reason set for a selection exclusion. An
// exclusion is not a failure record.
type ExclusionReason string

const (
	ExclusionDuplicateHash  ExclusionReason = "duplicate_hash"
	ExclusionFamilyCap      ExclusionReason = "family_cap"
	ExclusionOutOfScopeTier ExclusionReason = "out_of_scope_tier"
	ExclusionNotSelected    ExclusionReason = "not_selected"
)

// ProgramPoolStatus marks a fetched program active or reserve.
type ProgramPoolStatus string

const (
	PoolActive  ProgramPoolStatus = "active"
	PoolReserve ProgramPoolStatus = "reserve"
)

// ProgramMetadata is the 01a projection of one cache row. It carries no
// program text.
type ProgramMetadata struct {
	CADEvolveID                 string             `parquet:"source_id"`
	NormalizedArchiveMemberPath string             `parquet:"normalized_archive_member_path"`
	UpstreamSubtree             string             `parquet:"source_subtree"`
	UpstreamCollection          UpstreamCollection `parquet:"source_collection"`
	PathFamily                  string             `parquet:"path_family"`
	FeatureTags                 []FeatureTag       `parquet:"source_feature_tags,list"`
	GeneratorID                 string             `parquet:"generator_id"`
	NormalizedSourceCodeHash    string             `parquet:"normalized_source_code_hash"`
}

// SelectionScope is the in-scope tier and collection set.
type SelectionScope struct {
	Tiers       []Tier               `json:"tiers"       yaml:"tiers"       parquet:"tiers"`
	Collections []UpstreamCollection `json:"collections" yaml:"collections" parquet:"collections"`
}

// CountRange is an inclusive count range.
type CountRange struct {
	Min int `json:"min" yaml:"min" parquet:"min"`
	Max int `json:"max" yaml:"max" parquet:"max"`
}

// SelectionPolicy carries every number the selection uses, so a test or a
// smaller run can inject its own.
type SelectionPolicy struct {
	Version           int            `json:"version"            yaml:"version"            parquet:"version"`
	Scope             SelectionScope `json:"scope"              yaml:"scope"              parquet:"scope"`
	Seed              int64          `json:"seed"               yaml:"seed"               parquet:"seed"`
	ActiveCount       int            `json:"active_count"       yaml:"active_count"       parquet:"active_count"`
	ReserveCount      CountRange     `json:"reserve_count"      yaml:"reserve_count"      parquet:"reserve_count"`
	FamilyCap         int            `json:"family_cap"         yaml:"family_cap"         parquet:"family_cap"`
	CollectionMinimum int            `json:"collection_minimum" yaml:"collection_minimum" parquet:"collection_minimum"`
	FeatureTagMinimum int            `json:"feature_tag_minimum" yaml:"feature_tag_minimum" parquet:"feature_tag_minimum"`
	TagList           []FeatureTag   `json:"tag_list"           yaml:"tag_list"           parquet:"tag_list"`
	UsableFloor       int            `json:"usable_floor"       yaml:"usable_floor"       parquet:"usable_floor"`
	// RequiredIDs are the coverage fixture programs the support table is derived
	// over. They are selected first and count toward active_count, so a run's
	// 02c output always contains their graphs.
	RequiredIDs []string `json:"required_ids" yaml:"required_ids" parquet:"required_ids"`
}

// ProgramSelectionRow is one selected program.
type ProgramSelectionRow struct {
	CADEvolveID              string             `parquet:"source_id"`
	Tier                     Tier               `parquet:"tier"`
	UpstreamCollection       UpstreamCollection `parquet:"source_collection"`
	CadevolveProgramFamilyID string             `parquet:"cadevolve_program_family_id"`
	Status                   ProgramPoolStatus  `parquet:"status"`
	DeltaID                  *string            `parquet:"delta_id,optional"`
}

// ProgramSelectionDelta is one supplemental selection. The original selection
// is immutable.
type ProgramSelectionDelta struct {
	DeltaID       string   `parquet:"delta_id"`
	RequestID     string   `parquet:"request_id"`
	PolicyVersion int      `parquet:"policy_version"`
	AddedIDs      []string `parquet:"added_ids"`
	Reason        string   `parquet:"reason"`
}

// ExclusionRow is one excluded cache row.
type ExclusionRow struct {
	CADEvolveID        string             `parquet:"source_id"`
	UpstreamCollection UpstreamCollection `parquet:"source_collection"`
	Reason             ExclusionReason    `parquet:"reason"`
}

// ProgramSelection is the 01b artifact. The base selection is one row; a
// supplemental delta is a separate part.
type ProgramSelection struct {
	Policy           SelectionPolicy         `parquet:"policy"`
	Seed             int64                   `parquet:"seed"`
	ActiveIDs        []string                `parquet:"active_ids"`
	ReserveIDs       []string                `parquet:"reserve_ids"`
	Rows             []ProgramSelectionRow   `parquet:"rows"`
	Deltas           []ProgramSelectionDelta `parquet:"deltas"`
	Exclusions       []ExclusionRow          `parquet:"exclusions"`
	CollectionCounts map[string]int          `parquet:"collection_counts"`
	FamilyCounts     map[string]int          `parquet:"family_counts"`
}

// ProgramPoolRow is one fetched cache row. It embeds the 01a metadata and adds
// the normalized code text the fetch reads.
type ProgramPoolRow struct {
	CADEvolveID                 string             `parquet:"source_id"`
	NormalizedArchiveMemberPath string             `parquet:"normalized_archive_member_path"`
	UpstreamSubtree             string             `parquet:"source_subtree"`
	UpstreamCollection          UpstreamCollection `parquet:"source_collection"`
	PathFamily                  string             `parquet:"path_family"`
	FeatureTags                 []FeatureTag       `parquet:"source_feature_tags,list"`
	GeneratorID                 string             `parquet:"generator_id"`
	NormalizedSourceCodeHash    string             `parquet:"normalized_source_code_hash"`
	ProgramText                 string             `parquet:"program_text"`
	Tier                        Tier               `parquet:"tier"`
	CadevolveProgramFamilyID    string             `parquet:"cadevolve_program_family_id"`
	Status                      ProgramPoolStatus  `parquet:"status"`
	DeltaID                     *string            `parquet:"delta_id,optional"`
}

// MissingProgramID records a selected ID absent from the pinned cache.
type MissingProgramID struct {
	CADEvolveID   string `parquet:"source_id"`
	CacheRevision string `parquet:"cache_revision"`
}

// ProgramPool is the 01c artifact: fetched rows plus the missing-ID record.
type ProgramPool struct {
	Rows       []ProgramPoolRow   `parquet:"rows"`
	MissingIDs []MissingProgramID `parquet:"missing_ids"`
}

// NormalizedProgram is one canonical program. Identity is
// (program_sha256, normalization_version).
type NormalizedProgram struct {
	ProgramID                string `parquet:"program_id"`
	ProgramSHA256            string `parquet:"program_sha256"`
	RawProgramSHA256         string `parquet:"raw_program_sha256"`
	NormalizationVersion     string `parquet:"normalization_version"`
	CanonicalText            string `parquet:"canonical_text"`
	CadevolveProgramFamilyID string `parquet:"cadevolve_program_family_id"`
}

// ManifestStatus is the external dataset manifest status.
type ManifestStatus string

const (
	ManifestComplete   ManifestStatus = "complete"
	ManifestIncomplete ManifestStatus = "incomplete"
)

// ExternalDatasetManifest is the 01e control document. It is not the release
// manifest.
type ExternalDatasetManifest struct {
	ManifestVersion        int                        `json:"manifest_version"`
	CreatedAt              string                     `json:"created_at"`
	Status                 ManifestStatus             `json:"status"`
	CacheRevision          string                     `json:"cache_revision"`
	CacheURI               string                     `json:"cache_uri"`
	CacheSchemaVersion     string                     `json:"cache_schema_version"`
	SelectionPolicyVersion int                        `json:"selection_policy_version"`
	Seed                   int64                      `json:"seed"`
	ActiveCount            int                        `json:"active_count"`
	ReserveCount           int                        `json:"reserve_count"`
	Exclusions             map[ExclusionReason]int    `json:"exclusions"`
	CountsByTier           map[Tier]int               `json:"counts_by_tier"`
	CountsByCollection     map[UpstreamCollection]int `json:"counts_by_collection"`
	CountsByFamily         map[string]int             `json:"counts_by_family"`
	NormalizedProgramCount int                        `json:"normalized_program_count"`
	DistinctProgramCount   int                        `json:"distinct_program_count"`
	NormalizationVersion   string                     `json:"normalization_version"`
	InputHashSummary       string                     `json:"input_hash_summary"`
	OutputHashSummary      string                     `json:"output_hash_summary"`
	RejectionCounts        map[string]int             `json:"rejection_counts"`
	RejectionReasons       map[string]int             `json:"rejection_reasons"`
}

// ProgramRef is the minimal program identity a downstream pipelineStage needs.
type ProgramRef struct {
	ProgramID     string `parquet:"program_id"`
	ProgramSHA256 string `parquet:"program_sha256"`
}
