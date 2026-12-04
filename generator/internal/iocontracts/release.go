package iocontracts

import "github.com/google/uuid"

// File release.go declares the 04 render and 05 validate models, and the
// release contract documents.

// PromptTemplateSet is the validated prompts.yaml model.
type PromptTemplateSet struct {
	Version    string                     `json:"version"`
	FileSHA256 Sha256                     `json:"file_sha256"`
	Namespaces map[string]PromptNamespace `json:"namespaces"`
}

// PromptNamespace is one namespace of the prompt template file.
type PromptNamespace struct {
	Labels    map[string]map[string]string `json:"labels"`
	Templates map[string]PromptTemplate    `json:"templates"`
}

// PromptTemplate is one template with variants and typed placeholders.
type PromptTemplate struct {
	Variants     []string                   `json:"variants"`
	Placeholders map[string]PlaceholderForm `json:"placeholders"`
}

// PlaceholderForm is a typed placeholder form.
type PlaceholderForm string

const (
	PlaceholderText         PlaceholderForm = "text"
	PlaceholderNumber       PlaceholderForm = "number"
	PlaceholderInteger      PlaceholderForm = "integer"
	PlaceholderBoolean      PlaceholderForm = "boolean"
	PlaceholderCoordinate   PlaceholderForm = "coordinate"
	PlaceholderReference    PlaceholderForm = "reference"
	PlaceholderList         PlaceholderForm = "list"
	PlaceholderNumberedList PlaceholderForm = "numbered_list"
	PlaceholderCode         PlaceholderForm = "code"
)

// RenderSeed is the release-level render seed.
type RenderSeed int64

// RenderConfig is the control input passed to 04 and 05.
type RenderConfig struct {
	PromptTemplateSet PromptTemplateSet `json:"prompt_template_set"`
	ReleaseSeed       RenderSeed        `json:"release_seed"`
}

// ReleaseRow is one release.parquet row. The release table is one row per
// task; it has no release_id column.
type ReleaseRow struct {
	TaskID                   string                   `parquet:"task_id"`
	DefinitionSHA256         string                   `parquet:"definition_sha256"`
	Split                    Split                    `parquet:"split"`
	Subset                   Subset                   `parquet:"subset"`
	Prompt                   string                   `parquet:"prompt"`
	PromptSHA256             string                   `parquet:"prompt_sha256"`
	ProgramID                string                   `parquet:"program_id"`
	ProgramSHA256            string                   `parquet:"program_sha256"`
	CadevolveProgramFamilyID string                   `parquet:"cadevolve_program_family_id"`
	TaskReasoningStepCount   int                      `parquet:"task_reasoning_step_count"`
	TargetCategory           TargetCategory           `parquet:"target_category"`
	ClueTypes                []ClueType               `parquet:"clue_types"`
	ClueReductionFormProfile []ClueReductionFormEntry `parquet:"clue_reduction_form_profile"`
	ClueOperations           []ClueOperation          `parquet:"clue_operations"`
	AnswerFormat             AnswerFormat             `parquet:"answer_format"`
	Choices                  []ReleaseChoice          `parquet:"choices"`
	AnswerMeaning            AnswerMeaning            `parquet:"answer_meaning"`
	GeometryRequired         bool                     `parquet:"geometry_required"`
	GoldAnswer               AnswerValue              `parquet:"gold_answer"`
	Tolerance                *AnswerTolerance         `parquet:"tolerance,optional"`
	ScoringRule              ScoringRule              `parquet:"scoring_rule"`
	AnswerSchemaVersion      string                   `parquet:"answer_schema_version"`
	AnswerSHA256             string                   `parquet:"answer_sha256"`
	AnswerEvidence           ReleaseAnswerEvidence    `parquet:"answer_evidence"`
}

// ReleaseChoice is one multiple-choice pool entry in the release table.
type ReleaseChoice struct {
	Label     string `parquet:"label"`
	Candidate string `parquet:"candidate"`
}

// ReleaseAnswerEvidence is the release projection of AnswerEvidence: the count
// and shared answer, not the full set.
type ReleaseAnswerEvidence struct {
	EvidenceKind           EvidenceKind      `parquet:"evidence_kind"`
	EvidenceRule           string            `parquet:"evidence_rule"`
	EvidenceRefs           []EvidenceRef     `parquet:"evidence_refs"`
	AnswerEquivalentCount  int64             `parquet:"answer_equivalent_count"`
	AnswerEquivalentAnswer AnswerValue       `parquet:"answer_equivalent_answer"`
	PointProbe             *AnswerPointProbe `parquet:"point_probe,optional"`
}

// ReleaseTable is release.parquet: one row per task, in the release contract
// column order. The file has no release_id column; release_id belongs to the
// release manifest.
type ReleaseTable []ReleaseRow

// ReleaseManifest is manifest.json.
type ReleaseManifest struct {
	ReleaseID                         string                `json:"release_id"`
	SchemaVersion                     int                   `json:"schema_version"`
	CreatedAt                         string                `json:"created_at"`
	ImplementationScope               ImplementationScope   `json:"implementation_scope"`
	RunMode                           RunMode               `json:"run_mode"`
	DevSample                         *DevSample            `json:"dev_sample"`
	GeneratorVersion                  string                `json:"generator_version"`
	UpstreamDatasetVersion            string                `json:"upstream_dataset_version"`
	ExternalDatasetManifestSHA256     string                `json:"external_dataset_manifest_sha256"`
	ReleaseTableSHA256                string                `json:"release_table_sha256"`
	ExternalBenchmarkID               *string               `json:"external_benchmark_id"`
	ExternalBenchmarkRevision         *string               `json:"external_benchmark_revision"`
	ExternalBenchmarkSplit            *string               `json:"external_benchmark_split"`
	ExternalBenchmarkProgramSetSHA256 *string               `json:"external_benchmark_program_set_sha256"`
	TaskCount                         int                   `json:"task_count"`
	SplitCounts                       map[Split]int         `json:"split_counts"`
	ProgramFamilyCount                int                   `json:"program_family_count"`
	ProgramFamilySplitCounts          map[Split]int         `json:"program_family_split_counts"`
	TaskReasoningStepCounts           map[int]int           `json:"task_reasoning_step_counts"`
	SplitTaskReasoningStepCounts      map[Split]map[int]int `json:"split_task_reasoning_step_counts"`
	WarmupTaskCount                   int                   `json:"warmup_task_count"`
	DistinctCADModelCount             int                   `json:"distinct_cad_model_count"`
	DistinctAnswerCount               int                   `json:"distinct_answer_count"`
	AnswerSetSHA256                   string                `json:"answer_set_sha256"`
	PromptTemplateVersion             string                `json:"prompt_template_version"`
	PromptsYAMLSHA256                 string                `json:"prompts_yaml_sha256"`
	ReleaseSeed                       RenderSeed            `json:"release_seed"`
	BalancePolicyVersion              int                   `json:"balance_policy_version"`
	BalancePolicySHA256               string                `json:"balance_policy_sha256"`
	ChecksPolicyVersion               int                   `json:"checks_policy_version"`
	ChecksPolicySHA256                string                `json:"checks_policy_sha256"`
	SupportSchemaVersion              *string               `json:"support_schema_version"`
	SupportTableSHA256                *string               `json:"support_table_sha256"`
	Checks                            []CheckReportRow      `json:"checks"`
	KnownMisses                       []KnownMiss           `json:"known_misses"`
	ReviewLedgerSHA256                *string               `json:"review_ledger_sha256"`
	AbsenceLedgerSHA256               *string               `json:"absence_ledger_sha256"`
	ResidualLedgerSHA256              *string               `json:"residual_ledger_sha256"`
	FamilySplitRegistrySHA256         *string               `json:"family_split_registry_sha256"`
	AcceptedAbsencesSHA256            *string               `json:"accepted_absences_sha256"`
	AcceptedAbsenceCount              int                   `json:"accepted_absence_count"`
	FailureCount                      int                   `json:"failure_count"`
}

// CheckOutcome is a release check's outcome.
type CheckOutcome string

const (
	CheckOutcomePass          CheckOutcome = "pass"
	CheckOutcomeMiss          CheckOutcome = "miss"
	CheckOutcomeInfeasible    CheckOutcome = "infeasible"
	CheckOutcomeNotApplicable CheckOutcome = "not_applicable"
	CheckOutcomeDeferred      CheckOutcome = "deferred"
)

// CheckReportRow is one coverage or balance report row. The coverage and
// set_equal row carries value lists; the balance row carries counts. Both
// carry the support-table cell provenance when they name one cell.
//
// The four set fields are sorted, so the report does not depend on map
// iteration order (05-validate-and-export-release/release-checks.md#the-report).
type CheckReportRow struct {
	CheckID       string       `json:"check_id"`
	Arithmetic    string       `json:"arithmetic"`
	Scope         string       `json:"scope"`
	Dimension     string       `json:"dimension"`
	Value         string       `json:"value"`
	SupportedCell *bool        `json:"supported_cell"`
	ReasonCode    *string      `json:"reason_code"`
	Supported     []string     `json:"supported"`
	Observed      []string     `json:"observed"`
	Missing       []string     `json:"missing"`
	Unexpected    []string     `json:"unexpected"`
	Count         *int         `json:"count"`
	Denominator   *int         `json:"denominator"`
	MinimumCount  *int         `json:"minimum_count"`
	MaximumCount  *int         `json:"maximum_count"`
	Outcome       CheckOutcome `json:"outcome"`
	Disposition   string       `json:"disposition"`
	Detail        string       `json:"detail"`
}

// KnownMiss is one accepted miss.
type KnownMiss struct {
	CheckID      string `json:"check_id"`
	Scope        string `json:"scope"`
	Value        string `json:"value"`
	Count        *int   `json:"count"`
	Denominator  *int   `json:"denominator"`
	MinimumCount *int   `json:"minimum_count"`
	MaximumCount *int   `json:"maximum_count"`
	Reason       string `json:"reason"`
	Owner        string `json:"owner"`
}

// ReleaseArtifacts is the release directory.
type ReleaseArtifacts struct {
	ReleaseID           string
	ReleaseTable        ReleaseTable
	Failures            []FailureRow
	Manifest            ReleaseManifest
	DatasetCard         string
	FamilySplitRegistry []FamilySplitRegistryRow
}

// FamilySplitRegistryRow is one family-to-split registry row. The registry is
// the durable assignment a later cumulative release honours (DA-8).
type FamilySplitRegistryRow struct {
	CadevolveProgramFamilyID string `parquet:"cadevolve_program_family_id"`
	Split                    Split  `parquet:"split"`
}

// FailureRow is the release projection of a pipeline failure row. The full
// failure record and merge live in internal/shared.
type FailureRow struct {
	FailureID       string  `parquet:"failure_id"`
	PipelineStage   string  `parquet:"pipeline_stage"`
	ProgramID       string  `parquet:"program_id"`
	TaskID          *string `parquet:"task_id,optional"`
	InputSHA256     *string `parquet:"input_sha256,optional"`
	ReasonCode      string  `parquet:"reason_code"`
	Disposition     string  `parquet:"disposition"`
	Detail          string  `parquet:"detail"`
	ProgramLine     *int64  `parquet:"program_line,optional"`
	OccurrenceCount int64   `parquet:"occurrence_count"`
}

// ExternalBenchmarkProgramSet is one row of the external benchmark program
// set. The release author supplies the file; no pipeline stage writes it.
type ExternalBenchmarkProgramSet struct {
	BenchmarkProgramID    string  `parquet:"benchmark_program_id"`
	Split                 string  `parquet:"split"`
	NormalizationVersion  string  `parquet:"normalization_version"`
	NormalizedProgramText string  `parquet:"normalized_program_text"`
	ProgramSHA256         string  `parquet:"program_sha256"`
	ASTNormalizedSHA256   *string `parquet:"ast_normalized_sha256,optional"`
	FinalShapeHash        *string `parquet:"final_shape_hash,optional"`
}

// TaskReviewVerdict is a reviewer's verdict on one sampled task.
type TaskReviewVerdict string

const (
	TaskReviewPending TaskReviewVerdict = "pending"
	TaskReviewPass    TaskReviewVerdict = "pass"
	TaskReviewDefect  TaskReviewVerdict = "defect"
)

// TaskReviewLedgerRow is one dataset release task review ledger row.
type TaskReviewLedgerRow struct {
	TaskID           string            `parquet:"task_id"`
	DefinitionSHA256 Sha256            `parquet:"definition_sha256"`
	PromptSHA256     Sha256            `parquet:"prompt_sha256"`
	Verdict          TaskReviewVerdict `parquet:"verdict"`
	Reviewer         string            `parquet:"reviewer"`
	ReviewedAt       string            `parquet:"reviewed_at"`
	DefectNote       *string           `parquet:"defect_note,optional"`
	SceneSHA256      *Sha256           `parquet:"scene_sha256,optional"`
	SceneVersion     *int              `parquet:"scene_version,optional"`
}

// DatasetReviewLedgerNamespace is the UUID v5 namespace for the three dataset
// release review ledgers. It is derived from a fixed project URL so every writer
// computes the same ID without sharing a magic constant.
var DatasetReviewLedgerNamespace = uuid.NewSHA1(
	uuid.NameSpaceURL,
	[]byte("https://github.com/MRiabov/CAD-QA/dataset-review-ledger"),
)

// AbsenceSubjectKind is the valueKind of key an absence ledger row records.
type AbsenceSubjectKind string

const (
	AbsenceProgram    AbsenceSubjectKind = "program"
	AbsenceCapability AbsenceSubjectKind = "capability"
	AbsenceCapacity   AbsenceSubjectKind = "capacity"
)

// AbsenceLedgerRow is one derived dataset release absence ledger row.
type AbsenceLedgerRow struct {
	LedgerID        uuid.UUID           `parquet:"ledger_id"`
	RunID           string              `parquet:"run_id"`
	ReleaseID       string              `parquet:"release_id"`
	PipelineStage   PipelineStage       `parquet:"pipeline_stage"`
	SubjectKind     AbsenceSubjectKind  `parquet:"subject_kind"`
	SubjectIdentity string              `parquet:"subject_identity"`
	DeficitClass    *DeficitClass       `parquet:"deficit_class,optional"`
	ReasonCode      *string             `parquet:"reason_code,optional"`
	Disposition     *FailureDisposition `parquet:"disposition,optional"`
	Evidence        string              `parquet:"evidence"`
	EvidenceSHA256  *Sha256             `parquet:"evidence_sha256,optional"`
}

// ResidualStatus is the result of one geometry residual draw.
type ResidualStatus string

const (
	ResidualMatch    ResidualStatus = "match"
	ResidualMismatch ResidualStatus = "mismatch"
)

// ResidualSampleKind says whether a residual ledger row is sampled or a census.
type ResidualSampleKind string

const (
	ResidualSample ResidualSampleKind = "sample"
	ResidualCensus ResidualSampleKind = "census"
)

// ResidualLedgerRow is one dataset release geometry residual ledger row.
type ResidualLedgerRow struct {
	LedgerID              uuid.UUID          `parquet:"ledger_id"`
	RunID                 string             `parquet:"run_id"`
	ReleaseID             string             `parquet:"release_id"`
	DrawIndex             int                `parquet:"draw_index"`
	ProgramID             string             `parquet:"program_id"`
	ProgramSHA256         Sha256             `parquet:"program_sha256"`
	Status                ResidualStatus     `parquet:"status"`
	MismatchCount         int                `parquet:"mismatch_count"`
	MismatchKinds         []string           `parquet:"mismatch_kinds,list"`
	Evidence              *string            `parquet:"evidence,optional"`
	SampleSeed            string             `parquet:"sample_seed"`
	PoolSHA256            Sha256             `parquet:"pool_sha256"`
	PoolSize              int                `parquet:"pool_size"`
	SampleSize            int                `parquet:"sample_size"`
	SampleKind            ResidualSampleKind `parquet:"sample_kind"`
	BoundP                string             `parquet:"bound_p"`
	DrawSHA256            Sha256             `parquet:"draw_sha256"`
	DifferentialVersion   string             `parquet:"differential_version"`
	TolerancePolicySHA256 Sha256             `parquet:"tolerance_policy_sha256"`
}
