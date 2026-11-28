package shared

// Typed worker requests and results for the 02a and 02b Python stages. The
// canonical language-neutral form is contracts/worker/v1/<worker module>.schema.json;
// these structs are the Go side of the same documents.

// S02aExtractCadqueryAstRequest is the 02a request.
type S02aExtractCadqueryAstRequest struct {
	NormalizedPartPaths    []string `json:"normalized_part_paths"`
	OutputDirectory        string   `json:"output_directory"`
	ShardIndex             int      `json:"shard_index"`
	ShardCount             int      `json:"shard_count"`
	FlushIntervalMs        int      `json:"flush_interval_ms,omitempty"`
	FlushRows              int      `json:"flush_rows,omitempty"`
	ArtifactIdentitySHA256 string   `json:"artifact_identity_sha256,omitempty"`
	GeneratorVersion       string   `json:"generator_version,omitempty"`
}

// S02aExtractCadqueryAstResult is the 02a result.
type S02aExtractCadqueryAstResult struct {
	ASTPartDirectory string `json:"ast_part_directory"`
	FailurePartPath  string `json:"failure_part_path"`
	SuccessCount     int    `json:"success_count"`
	FailureCount     int    `json:"failure_count"`
	ASTSchemaVersion string `json:"ast_schema_version"`
}

// S02bExecuteCadqueryRequest is the 02b request.
type S02bExecuteCadqueryRequest struct {
	NormalizedPartPath       string  `json:"normalized_part_path"`
	ASTPartDirectory         string  `json:"ast_part_directory"`
	OutputDirectory          string  `json:"output_directory"`
	TimeoutSeconds           int64   `json:"timeout_seconds"`
	MemoryLimitBytes         int64   `json:"memory_limit_bytes"`
	ImplementationScope      string  `json:"implementation_scope"`
	MaxAnchorClassSize       int     `json:"max_anchor_class_size"`
	ProbeGridMM              float64 `json:"probe_grid_mm"`
	ProbeSamplingToleranceMM float64 `json:"probe_sampling_tolerance_mm"`
	ProbeOffsetLimitMM       float64 `json:"probe_offset_limit_mm"`
	ProbeAttemptLimit        int     `json:"probe_attempt_limit"`
	ArtifactIdentitySHA256   string  `json:"artifact_identity_sha256,omitempty"`
	GeneratorVersion         string  `json:"generator_version,omitempty"`
}

// S02bExecuteCadqueryResult is the 02b result.
type S02bExecuteCadqueryResult struct {
	RuntimePartDirectory string `json:"runtime_part_directory"`
	FailurePartPath      string `json:"failure_part_path"`
	RuntimeStatus        string `json:"runtime_status"`
	WorkerReadyMS        *int64 `json:"worker_ready_ms,omitempty"`
	ExecutionWallMS      *int64 `json:"execution_wall_ms,omitempty"`
	CPUMs                *int64 `json:"cpu_ms,omitempty"`
	PeakRSSBytes         *int64 `json:"peak_rss_bytes,omitempty"`
}
