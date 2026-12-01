package iocontracts

// File run.go declares the run manifest and the generator pipeline stage completion
// marker. Runtime execution of the run lives in internal/run.

// RunManifestSchemaVersion is the run.json schema version.
const RunManifestSchemaVersion = 1

// RunMode is the run's declared mode. A dev sample carries its own thresholds
// and is never exported as a release.
type RunMode string

const (
	RunModeRelease   RunMode = "release"
	RunModeDevSample RunMode = "dev_sample"
)

// DevSample records the dev sample numbers in the manifest. It is null for a
// release run.
type DevSample struct {
	TaskTarget            int     `json:"task_target"`
	ProgramCount          int     `json:"program_count"`
	CandidateOversampling float64 `json:"candidate_oversampling"`
	CadModelMaxShare      float64 `json:"cad_model_max_share"`
}

// ExternalDatasetRef names the pinned CADEvolve Parquet cache.
type ExternalDatasetRef struct {
	URI           string `json:"uri"`
	Revision      string `json:"revision"`
	SchemaVersion string `json:"schema_version"`
}

// SelectionRef carries the effective selection policy and its canonical hash.
type SelectionRef struct {
	Policy       SelectionPolicy `json:"policy"`
	PolicySHA256 Sha256          `json:"policy_sha256"`
}

// SupportFixtures identifies the committed coverage fixture set the support
// table is derived from.
type SupportFixtures struct {
	FixtureSetSHA256 Sha256 `json:"fixture_set_sha256"`
	Count            int    `json:"count"`
}

// ExternalBenchmark names the pinned external benchmark program set.
type ExternalBenchmark struct {
	URI              string `json:"uri"`
	ID               string `json:"id"`
	Revision         string `json:"revision"`
	Split            string `json:"split"`
	ProgramSetSHA256 Sha256 `json:"program_set_sha256"`
}

// ExecutionEnvironment is the 02b environment class, not a machine. It enters
// the 02b unit identity, never run_id. It carries no environment_id: the runtime
// schema derives that as the canonical hash of these five fields.
type ExecutionEnvironment struct {
	OSArch             string `json:"os_arch"`
	TimeoutSeconds     int    `json:"timeout_seconds"`
	MemoryLimitBytes   int64  `json:"memory_limit_bytes"`
	WorkerPreload      bool   `json:"worker_preload"`
	WorkerRequestLimit int    `json:"worker_request_limit"`
}

// ComponentVersions pins every component whose behaviour changes an artifact.
type ComponentVersions struct {
	MetadataReader                    string `json:"metadata_reader"`
	Selection                         string `json:"selection"`
	Fetcher                           string `json:"fetcher"`
	Normalization                     string `json:"normalization"`
	ExternalDatasetManifestSchema     string `json:"external_dataset_manifest_schema"`
	ExternalBenchmarkProgramSetSchema string `json:"external_benchmark_program_set_schema"`
	ASTExtractor                      string `json:"ast_extractor"`
	RuntimeExtractor                  string `json:"runtime_extractor"`
	Canonicalization                  string `json:"canonicalization"`
	GraphBuilder                      string `json:"graph_builder"`
	Planner                           string `json:"planner"`
	Constructor                       string `json:"constructor"`
	SupportDerivation                 string `json:"support_derivation"`
	DeficitController                 string `json:"deficit_controller"`
	Renderer                          string `json:"renderer"`
	Exporter                          string `json:"exporter"`
	GraphSchema                       string `json:"graph_schema"`
	TaskDefinitionSchema              string `json:"task_definition_schema"`
	ReleaseSchema                     string `json:"release_schema"`
	CadQuery                          string `json:"cadquery"`
	OCP                               string `json:"ocp"`
	Python                            string `json:"python"`
	Go                                string `json:"go"`
}

// PolicyFileRef is one policy file's declared version and file hash.
type PolicyFileRef struct {
	Version int    `json:"version"`
	SHA256  Sha256 `json:"sha256"`
}

// TolerancePolicyFileRef carries only the tolerance policy file hash. The policy
// version is the top-level tolerance_policy_version, because the canonical
// policy object has its own tolerance_policy_sha256.
type TolerancePolicyFileRef struct {
	SHA256 Sha256 `json:"sha256"`
}

// PolicyFiles records the five policy inputs by version and file hash.
type PolicyFiles struct {
	Balance        PolicyFileRef          `json:"balance"`
	Checks         PolicyFileRef          `json:"checks"`
	Prompts        PromptFileRef          `json:"prompts"`
	Tolerance      TolerancePolicyFileRef `json:"tolerance"`
	ScopeConstants PolicyFileRef          `json:"scope_constants"`
}

// PromptFileRef carries the prompts.yaml reference. The prompt file declares a
// string template version, unlike the integer balance and check policy
// versions.
type PromptFileRef struct {
	Version string `json:"version"`
	SHA256  Sha256 `json:"sha256"`
}

// RunIdentity is the part of the manifest that run_id hashes. It deliberately
// omits run_id, run_number, and execution_environment.
type RunIdentity struct {
	SchemaVersion             int                 `json:"schema_version"`
	GeneratorVersion          string              `json:"generator_version"`
	ImplementationScope       ImplementationScope `json:"implementation_scope"`
	RunMode                   RunMode             `json:"run_mode"`
	DevSample                 *DevSample          `json:"dev_sample"`
	MaxTaskReasoningStepCount int                 `json:"max_task_reasoning_step_count"`
	ExternalDataset           ExternalDatasetRef  `json:"external_dataset"`
	Selection                 SelectionRef        `json:"selection"`
	PlanSeed                  int64               `json:"plan_seed"`
	ReleaseSeed               int64               `json:"release_seed"`
	JournalShardCount         int                 `json:"journal_shard_count"`
	ExternalBenchmark         *ExternalBenchmark  `json:"external_benchmark"`
	SupportFixtures           SupportFixtures     `json:"support_fixtures"`
	ComponentVersions         ComponentVersions   `json:"component_versions"`
	TolerancePolicy           TolerancePolicy     `json:"tolerance_policy"`
	TolerancePolicyVersion    int                 `json:"tolerance_policy_version"`
	TolerancePolicySHA256     Sha256              `json:"tolerance_policy_sha256"`
	PolicyFiles               PolicyFiles         `json:"policy_files"`
}

// RunManifest is run.json. The orchestrator writes it once before the first
// pipeline stage and never edits it.
type RunManifest struct {
	RunID                     string               `json:"run_id"`
	RunNumber                 int                  `json:"run_number"`
	SchemaVersion             int                  `json:"schema_version"`
	GeneratorVersion          string               `json:"generator_version"`
	ImplementationScope       ImplementationScope  `json:"implementation_scope"`
	RunMode                   RunMode              `json:"run_mode"`
	DevSample                 *DevSample           `json:"dev_sample"`
	MaxTaskReasoningStepCount int                  `json:"max_task_reasoning_step_count"`
	ExternalDataset           ExternalDatasetRef   `json:"external_dataset"`
	Selection                 SelectionRef         `json:"selection"`
	PlanSeed                  int64                `json:"plan_seed"`
	ReleaseSeed               int64                `json:"release_seed"`
	JournalShardCount         int                  `json:"journal_shard_count"`
	ExternalBenchmark         *ExternalBenchmark   `json:"external_benchmark"`
	SupportFixtures           SupportFixtures      `json:"support_fixtures"`
	ComponentVersions         ComponentVersions    `json:"component_versions"`
	ExecutionEnvironment      ExecutionEnvironment `json:"execution_environment"`
	TolerancePolicy           TolerancePolicy      `json:"tolerance_policy"`
	TolerancePolicyVersion    int                  `json:"tolerance_policy_version"`
	TolerancePolicySHA256     Sha256               `json:"tolerance_policy_sha256"`
	PolicyFiles               PolicyFiles          `json:"policy_files"`
}

// Identity returns the part of the manifest that run_id hashes.
func (m RunManifest) Identity() RunIdentity {
	return RunIdentity{
		SchemaVersion:             m.SchemaVersion,
		GeneratorVersion:          m.GeneratorVersion,
		ImplementationScope:       m.ImplementationScope,
		RunMode:                   m.RunMode,
		DevSample:                 m.DevSample,
		MaxTaskReasoningStepCount: m.MaxTaskReasoningStepCount,
		ExternalDataset:           m.ExternalDataset,
		Selection:                 m.Selection,
		PlanSeed:                  m.PlanSeed,
		ReleaseSeed:               m.ReleaseSeed,
		JournalShardCount:         m.JournalShardCount,
		ExternalBenchmark:         m.ExternalBenchmark,
		SupportFixtures:           m.SupportFixtures,
		ComponentVersions:         m.ComponentVersions,
		TolerancePolicy:           m.TolerancePolicy,
		TolerancePolicyVersion:    m.TolerancePolicyVersion,
		TolerancePolicySHA256:     m.TolerancePolicySHA256,
		PolicyFiles:               m.PolicyFiles,
	}
}

// PipelineStageCompletionMarker is the one completion marker document for a
// pipeline stage. It is written only when that pipeline stage is complete and
// is never edited.
type PipelineStageCompletionMarker struct {
	PipelineStage               PipelineStageStem `json:"pipeline_stage"`
	PipelineStageIdentitySHA256 Sha256            `json:"stage_identity_sha256"`
	PartsSHA256                 Sha256            `json:"parts_sha256"`
	PartCount                   int               `json:"part_count"`
	RowCount                    int64             `json:"row_count"`
	FailurePartsSHA256          *Sha256           `json:"failure_parts_sha256"`
	FailureCount                int               `json:"failure_count"`
	Outputs                     map[string]string `json:"outputs"`
	Complete                    bool              `json:"complete"`
}
