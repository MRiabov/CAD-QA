# 05 validate and export release — typed models

> Owning pipeline stage: `05` (Go). Contract:
> [`../../../05-validate-and-export-release.md`](../../05-validate-and-export-release.md).
> Checks:
> [`../../../05-validate-and-export-release/release-checks.md`](../../05-validate-and-export-release/release-checks.md).
> Manifest:
> [`../../../../requirements/release-dataset-contract.md`](../../../../requirements/release-dataset-contract.md).

## ReleaseArtifacts

```go
type ReleaseArtifacts struct { // the release directory, identity release_id
	ReleaseID          string                   `json:"release_id"`
	ReleaseTable       ReleaseTable             `json:"-"`
	Failures           []FailureRecord          `json:"-"`
	Manifest           ReleaseManifest          `json:"-"`
	DatasetCard        string                   `json:"-"`
	FamilySplitRegistry []FamilySplitRegistryRow `json:"-"`
}
```

The release directory is staged under `release/.tmp-<release_id>/` and renamed
to `release/<release_id>/`; `release/current` is replaced by an atomic symlink
rename.

## ReleaseManifest

```go
type ReleaseManifest struct { // JSON: manifest.json
	ReleaseID                         string              `json:"release_id"`
	SchemaVersion                     int                 `json:"schema_version"`
	CreatedAt                         string              `json:"created_at"`
	ImplementationScope               ImplementationScope `json:"implementation_scope"`
	GeneratorVersion                  string              `json:"generator_version"`
	UpstreamDatasetVersion            string              `json:"upstream_dataset_version"`
	ExternalDatasetManifestSHA256     string              `json:"external_dataset_manifest_sha256"`
	ReleaseTableSHA256                string              `json:"release_table_sha256"`
	ExternalBenchmarkID               *string             `json:"external_benchmark_id"`
	ExternalBenchmarkRevision         *string             `json:"external_benchmark_revision"`
	ExternalBenchmarkSplit            *string             `json:"external_benchmark_split"`
	ExternalBenchmarkProgramSetSHA256 *string             `json:"external_benchmark_program_set_sha256"`
	TaskCount                         int                 `json:"task_count"`
	SplitCounts                       map[Split]int       `json:"split_counts"`
	ProgramFamilyCount                int                 `json:"program_family_count"`
	ProgramFamilySplitCounts          map[Split]int       `json:"program_family_split_counts"`
	TaskReasoningStepCounts           map[int]int         `json:"task_reasoning_step_counts"`
	SplitTaskReasoningStepCounts      map[Split]map[int]int `json:"split_task_reasoning_step_counts"`
	WarmupTaskCount                   int                 `json:"warmup_task_count"`
	DistinctCADModelCount             int                 `json:"distinct_cad_model_count"`
	DistinctAnswerCount               int                 `json:"distinct_answer_count"`
	AnswerSetSHA256                   string              `json:"answer_set_sha256"`
	PromptTemplateVersion             string              `json:"prompt_template_version"`
	PromptsYAMLSHA256                 string              `json:"prompts_yaml_sha256"`
	ReleaseSeed                       RenderSeed          `json:"release_seed"`
	BalancePolicyVersion              int                 `json:"balance_policy_version"`
	BalancePolicySHA256               string              `json:"balance_policy_sha256"`
	ChecksPolicyVersion               int                 `json:"checks_policy_version"`
	ChecksPolicySHA256                string              `json:"checks_policy_sha256"`
	SupportSchemaVersion              *string             `json:"support_schema_version"`
	SupportTableSHA256                *string             `json:"support_table_sha256"`
	Checks                            []CheckReportRow    `json:"checks"`
	KnownMisses                       []KnownMiss         `json:"known_misses"`
	ReviewLedgerSHA256                *string             `json:"review_ledger_sha256"`
	AbsenceLedgerSHA256               *string             `json:"absence_ledger_sha256"`
	ResidualLedgerSHA256              *string             `json:"residual_ledger_sha256"`
	FamilySplitRegistrySHA256         *string             `json:"family_split_registry_sha256"`
	AcceptedAbsencesSHA256            *string             `json:"accepted_absences_sha256"`
	AcceptedAbsenceCount              int                 `json:"accepted_absence_count"`
	FailureCount                      int                 `json:"failure_count"`
}
```

`release_id` is `cadqarel:<sha256>` over the canonical JSON of
`generator_version`, `implementation_scope`, `external_dataset_manifest_sha256`,
`balance_policy_sha256`, `prompt_template_version`, `prompts_yaml_sha256`, and
`release_seed`. `created_at` is not an input. The review gate records the hashes
of the `dataset release task review ledger`, the
`dataset release absence ledger`, and the
`dataset release geometry residual ledger`, and excludes them from the identity.
The accepted-absence document's hash and count are review provenance and are
excluded for the same reason. The external benchmark fields are validation
provenance and are excluded for the same reason. `support_schema_version` and
`support_table_sha256` are also validation provenance: the table is a run input
that `05` verifies, not a release artifact, so it is excluded from `release_id`.

The support-table fields and the three ledger hashes are null in a `skeleton`
export: it reads no support table and no ledger. The `full` validation mode
requires the support table; a policy with `review_gate: skipped` reads no task
review or residual ledger, so those two hashes are null, while the derived
absence-ledger hash is set. The accepted-absence fields are null and 0 when no
document is supplied. The external benchmark fields are null at P0 and set at
P1. `family_split_registry_sha256` is always set, because the registry is a
release output in both validation modes; it is release provenance and is
excluded from `release_id`.

## FamilySplitRegistryRow (Parquet)

`05` writes `family-split-registry.parquet` into every release, one row per
`cadevolve_program_family_id` in the release table, sorted by family id. It is
the durable split assignment a later cumulative release reads (`DA-8`).

```go
type FamilySplitRegistryRow struct {
	CadevolveProgramFamilyID string `parquet:"cadevolve_program_family_id"`
	Split                    Split  `parquet:"split"`
}
```

The release that first sees a family records its split. A later release honours
the previous registry instead of re-running the greedy balance over every
family, so a released family never moves from `train` to `test`.

## KnownMissInput (JSON)

`--known-misses` names a small JSON control document. It carries only the
decision; the measured counts are copied from the report row it accepts.

```go
type KnownMissInput struct {
	KnownMisses []KnownMissDecision `json:"known_misses"`
}

type KnownMissDecision struct {
	CheckID string `json:"check_id"`
	Scope   string `json:"scope"`
	Value   string `json:"value"`
	Reason  string `json:"reason"`
	Owner   string `json:"owner"`
}
```

A missing `check_id`, `scope`, `reason`, or `owner` is a usage error. An entry
that matches no enforced miss is an input error; an entry that matches a
`reported` or `deferred` row is also an input error, because those rows do not
block.

## AcceptedAbsenceInput (JSON)

`--accepted-absences` names the owner's accepted-absence document. It is review
provenance: `05` copies it into the release, records its hash and count in the
manifest, and excludes it from `release_id`.

```go
type AcceptedAbsenceInput struct {
	AcceptedAbsences []AcceptedAbsence `json:"accepted_absences"`
}

type AcceptedAbsence struct {
	PipelineStage   PipelineStage      `json:"pipeline_stage"`
	SubjectKind     AbsenceSubjectKind `json:"subject_kind"`
	SubjectIdentity string             `json:"subject_identity"`
	Reason          string             `json:"reason"`
	Owner           string             `json:"owner"`
}
```

The key is `(pipeline_stage, subject_kind, subject_identity)`, the same ledger
identity the absence ledger carries. An empty key field, reason, or owner is a
usage error, and a repeated key is an input error. An entry must match a derived
absence row, and that row must carry the `extractor_gap` disposition: an entry
that matches no row, or a capability, duplicate-program, or missing-identity
row, is an input error. An accepted row stays in the ledger; only its blocker
is removed.

## ExternalBenchmarkProgramSet (Parquet)

The release author supplies this file; no pipeline stage writes it. One row per
program in the declared benchmark split. The field names are the Parquet column
names.

```go
type ExternalBenchmarkProgramSet struct {
	BenchmarkProgramID    string  `json:"benchmark_program_id"`
	Split                 string  `json:"split"`
	NormalizationVersion  string  `json:"normalization_version"`
	NormalizedProgramText string  `json:"normalized_program_text"`
	ProgramSHA256         string  `json:"program_sha256"`
	ASTNormalizedSHA256   *string `json:"ast_normalized_sha256"` // P1; null at P0
	FinalShapeHash        *string `json:"final_shape_hash"`      // P1; null at P0
}
```

`program_sha256` and `normalized_program_text` use the `01d` definition, so an
equal text with a different hash is a corrupt set. `ast_normalized_sha256` and
`final_shape_hash` are the P1 same-CAD-model evidence (PRD Q7 Option B): the
hash after AST variable-name and formatting normalization, and the final state's
canonical shape hash from `02b`. The P1 audit requires them; at P0 they are null
and `05` compares `program_sha256` only. The file schema version is in the
Parquet metadata and is compared with
`component_versions.external_benchmark_program_set_schema`; the file hash is in
the run manifest. Neither is a column.

## Review ledgers (Parquet)

The three internal control documents have the schemas in the
[release contract §2](../../../../requirements/release-dataset-contract.md#dataset-release-review-ledgers).
Each uses the UUID v5 namespace
`uuid5(URL namespace, "https://github.com/MRiabov/CAD-QA/dataset-review-ledger")`.
The dataset browser writes the task review ledger, `05` derives and writes the
absence ledger, and `residual_sample.py` writes the geometry residual ledger.

```go
type TaskReviewVerdict string

const (
	TaskReviewPending TaskReviewVerdict = "pending"
	TaskReviewPass    TaskReviewVerdict = "pass"
	TaskReviewDefect  TaskReviewVerdict = "defect"
)

type TaskReviewLedgerRow struct { // Parquet: review-ledger.parquet
	TaskID           string            `parquet:"task_id"`
	DefinitionSHA256 Sha256            `parquet:"definition_sha256"`
	PromptSHA256     Sha256            `parquet:"prompt_sha256"`
	Verdict          TaskReviewVerdict `parquet:"verdict"`
	Reviewer         string            `parquet:"reviewer"`
	ReviewedAt       string            `parquet:"reviewed_at"` // RFC 3339 UTC
	DefectNote       *string           `parquet:"defect_note"`
	SceneSHA256      *Sha256           `parquet:"scene_sha256"`
	SceneVersion     *int              `parquet:"scene_version"`
}

type AbsenceSubjectKind string

const (
	AbsenceProgram    AbsenceSubjectKind = "program"
	AbsenceCapability AbsenceSubjectKind = "capability"
	AbsenceCapacity   AbsenceSubjectKind = "capacity"
)

type AbsenceLedgerRow struct { // Parquet: absence-ledger.parquet
	LedgerID        uuid.UUID              `parquet:"ledger_id"` // UUIDv5 of the key
	RunID           string                 `parquet:"run_id"`
	ReleaseID       string                 `parquet:"release_id"`
	PipelineStage   PipelineStage          `parquet:"pipeline_stage"`
	SubjectKind     AbsenceSubjectKind     `parquet:"subject_kind"`
	SubjectIdentity string                 `parquet:"subject_identity"`
	DeficitClass    *DeficitClass          `parquet:"deficit_class"`
	ReasonCode      *string                `parquet:"reason_code"`
	Disposition     *FailureDisposition    `parquet:"disposition"`
	Evidence        string                 `parquet:"evidence"`
	EvidenceSHA256  *Sha256                `parquet:"evidence_sha256"`
}

type ResidualStatus string

const (
	ResidualMatch    ResidualStatus = "match"
	ResidualMismatch ResidualStatus = "mismatch"
)

type ResidualSampleKind string

const (
	ResidualSample ResidualSampleKind = "sample"
	ResidualCensus ResidualSampleKind = "census"
)

type ResidualLedgerRow struct { // Parquet: residual-ledger.parquet
	LedgerID            uuid.UUID          `parquet:"ledger_id"` // UUIDv5 of (run_id, program_id)
	RunID               string             `parquet:"run_id"`
	ReleaseID           string             `parquet:"release_id"`
	DrawIndex           int                `parquet:"draw_index"`
	ProgramID           string             `parquet:"program_id"`
	ProgramSHA256       Sha256             `parquet:"program_sha256"`
	Status              ResidualStatus     `parquet:"status"`
	MismatchCount       int                `parquet:"mismatch_count"`
	MismatchKinds       []string           `parquet:"mismatch_kinds"`
	Evidence            *string            `parquet:"evidence"`
	SampleSeed          string             `parquet:"sample_seed"`
	PoolSHA256          Sha256             `parquet:"pool_sha256"`
	PoolSize            int                `parquet:"pool_size"`
	SampleSize          int                `parquet:"sample_size"`
	SampleKind          ResidualSampleKind `parquet:"sample_kind"`
	BoundP              string             `parquet:"bound_p"` // decimal text, "0.01"
	DrawSHA256          Sha256             `parquet:"draw_sha256"`
	DifferentialVersion string             `parquet:"differential_version"`
	TolerancePolicySHA256 Sha256           `parquet:"tolerance_policy_sha256"`
}
```

`TaskReviewLedgerRow.ReviewedAt` is provenance, not release identity. The task
review key is `(task_id, definition_sha256, prompt_sha256)`; the ledger is
append-only, so the last row for that key wins and `pending` never satisfies the
review gate. The `P0-W4a` owner review writes the same row for its rendered
sample. `AbsenceLedgerRow` and
`ResidualLedgerRow` carry no human verdict. `AbsenceLedgerRow.Disposition` is
copied from the upstream failure row and is null when no failure row defines
one, which is every capability row; those rows block by their existence.

## MustExtractCapability

The declared extraction-capability set is one typed slice the `05` package
owns; the evaluator in
[`release-checks.md`](../../05-validate-and-export-release/release-checks.md#evaluator)
builds the observed set from the accepted `GraphCompletenessReport` rows.

```go
type MustExtractCapability struct {
	Cell            string                   `json:"cell"`
	CellKind        CapabilityCellKind       `json:"kind"`
	EntityKind      *CADGraphEntityType      `json:"entity_kind"`
	RelationKind    *RelationType            `json:"relation_kind"`
	SubjectKind     *CADGraphEntityType      `json:"subject_kind"`
	ObjectKind      *CADGraphEntityType      `json:"object_kind"`
	MeasurementKind *MeasurementType         `json:"measurement_kind"`
	Predicate       *string                  `json:"predicate"`
	Form            *string                  `json:"form"`
}

type CapabilityCellKind string

const (
	CapabilityEntity      CapabilityCellKind = "entity"
	CapabilityRelation    CapabilityCellKind = "relation"
	CapabilityMeasurement CapabilityCellKind = "measurement"
	CapabilityDerived     CapabilityCellKind = "derived"
)
```

`Cell` is the canonical text the report and the absence ledger use. The group
fields are redundant with `Cell` by design: the evaluator matches a report row
field by field, and a cell whose text disagrees with its fields is a contract
defect, not a value to compare.

## CheckReport

```go
type CheckReport struct {
	Rows []CheckReportRow `json:"rows"`
}

type CheckOutcome string

const (
	CheckOutcomePass          CheckOutcome = "pass"
	CheckOutcomeMiss          CheckOutcome = "miss"
	CheckOutcomeInfeasible    CheckOutcome = "infeasible"
	CheckOutcomeNotApplicable CheckOutcome = "not_applicable"
	CheckOutcomeDeferred      CheckOutcome = "deferred"
)

type CheckReportRow struct {
	CheckID       string       `json:"check_id"`
	Arithmetic    string       `json:"arithmetic"` // coverage | count_floor | share_range | relative_range | share_target | set_equal
	Scope         string       `json:"scope"`      // "release", "step_<n>", or "split_<name>"
	Dimension     string       `json:"dimension"`
	Value         string       `json:"value"`
	SupportedCell *bool        `json:"supported_cell"` // copied from the support table; null when the check has no support cell
	ReasonCode    *string      `json:"reason_code"`    // copied from the support table; null when supported or not applicable
	Supported     []string     `json:"supported"`      // the coverage or set_equal supported values, sorted
	Observed      []string     `json:"observed"`       // the coverage or set_equal observed values, sorted
	Missing       []string     `json:"missing"`        // supported minus observed
	Unexpected    []string     `json:"unexpected"`     // observed minus supported
	Count         *int         `json:"count"`          // the balance row's integer count
	Denominator   *int         `json:"denominator"`    // the counted population; null when the dimension has none
	MinimumCount  *int         `json:"minimum_count"`
	MaximumCount  *int         `json:"maximum_count"`
	Outcome       CheckOutcome `json:"outcome"`
	Disposition   string       `json:"disposition"` // enforced | reported | deferred
	Detail        string       `json:"detail"`
}

type KnownMiss struct {
	CheckID      string `json:"check_id"`
	Scope        string `json:"scope"`
	Value        string `json:"value"`
	Count        *int   `json:"count"`         // copied from the miss the owner accepted
	Denominator  *int   `json:"denominator"`
	MinimumCount *int   `json:"minimum_count"`
	MaximumCount *int   `json:"maximum_count"`
	Reason       string `json:"reason"`
	Owner        string `json:"owner"`
}
```

A report row whose check is not listed in `release-checks.yaml` is a defect. The
rows are sorted by check name, scope, and value before the manifest is written,
and the supported, observed, missing, and unexpected lists are sorted as well,
so the report does not depend on map iteration order.

## TaskReasoningStepSupportRow (Parquet)

`03a` writes the table to
`<run>/03a-allocate-task-quotas/support/support.parquet`. It is a run input to
`05`, not a release file: `05` verifies it against the plan and records its
schema version and hash, but never copies it into the release. One row per
dimension value and task reasoning step count.

```go
type TaskReasoningStepSupportRow struct {
	Dimension              SupportDimension     `json:"dimension"`
	Value                  string               `json:"dimension_value"`
	TaskReasoningStepCount int16                `json:"task_reasoning_step_count"`
	Supported              bool                 `json:"supported"`
	ImplementationScope    ImplementationScope  `json:"implementation_scope"`
	ReasonCode             *SupportReason       `json:"reason_code"`
	WitnessProgramSHA256   *string              `json:"witness_program_sha256"`
}

type SupportDimension string // target_category | clue_type | clue_reduction_form | answer_meaning | answer_format

type SupportReason string // the closed set in task-step-support.md
```

`ReasonCode` and `WitnessProgramSHA256` are mutually exclusive by `Supported`:
a supported row carries the witness fixture and a null reason, an unsupported
row carries a reason and a null witness. The table carries no target share,
quota, or task count; those are `balance.yaml` and `checks`. Table metadata is
`schema_version`, `vocabulary_version`, `constructor_version`,
`derivation_version`, `implementation_scope`, and `fixture_set_sha256`. The file
SHA-256 is the identity recorded in the plan and the manifest.

The expected table is `pipeline/testing/support-table.json`, reviewed and
scope-independent; the Parquet row above is the produced, scope-filtered form.
