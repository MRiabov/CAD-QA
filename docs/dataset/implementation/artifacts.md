# Dataset artifacts

**Status:** draft, 2026-10-21. This document defines who writes and reads each
dataset artifact, how artifacts are identified, and their storage format. Typed
pipeline stage I/O is in [`pipeline/io-contracts.md`](pipeline/io-contracts.md);
this document owns ownership, lifecycle, and format, not field definitions.

## Artifact ownership

| Artifact | Writer | Readers | Identity | Preferred format | Notes |
|---|---|---|---|---|---|
| CADEvolve Parquet cache | External | `01a` | Upstream dataset commit plus cache version | Parquet | Immutable external input. |
| Program metadata | `01a` | `01b`, `03a` | Cache revision plus metadata schema | Parquet | No program text. |
| Program selection | `01b` | `01c`, `01e` | Selection policy version plus seed | Parquet | Active and reserve IDs, supplemental deltas, `cadevolve_program_family_id`, counts, and exclusions. |
| Program pool | `01c` | `01d` | Selection identity plus cache revision | Parquet | Only selected rows, including program text and `cadevolve_program_family_id`. |
| Normalized program | `01d` | `02a`, `02b`, `02c`, `04` | `program_sha256` plus normalization version | Parquet | Carries `program_id`, `cadevolve_program_family_id`, and canonical text. |
| External dataset manifest | `01e` | `05`, dataset card | External dataset version | JSON | Counts, hashes, and rejected records. |
| External benchmark program set | Release authoring | `05` (P1) | Benchmark name, revision, split, normalization version, and file hash | Parquet | One row per program in the declared benchmark split: canonical text from the `01d` normalization, `program_sha256`, and the P1 AST-normalized and final shape hashes. An external input built by the release author, not a pipeline stage output; not committed. P1 only; P0 reads no benchmark set. |
| CadQuery program AST extraction result | `02a` | `02c` | Program hash, `ast_extractor` version, `ast_schema_version`, and canonicalization version | Parquet tables | No geometry measurements. |
| CadQuery program runtime extraction result | `02b` | `02c` | Program hash, AST result hash, extractor and schema versions, Python/CadQuery/OCP versions, limits, and environment | Parquet tables | Either runtime captures or a failure tombstone; no raw BRep. |
| CAD graph | `02c` | `03` | `graph_identity_sha256` (program hash, AST and runtime result hashes, graph schema, builder, tolerance policy, scope-constants hash, implementation scope) | Parquet tables | One graph per program, in a deterministic shard: `nodes.parquet`, `relations.parquet`, and `measurements.parquet`. |
| CAD graph completeness report | `02c` | `05`, reviewers | `graph_artifact_sha256` and `graph_artifact_hash_scheme` (content hash of the graph rows and the scheme that produced it) plus the `02c` identity inputs | Parquet | `completeness.parquet`, one `GraphCompletenessReport` per accepted graph, written next to the graph. Schema in [`pipeline/extraction/graph-completeness.md`](pipeline/extraction/graph-completeness.md#8-report). |
| Task quota plan | `03a` | `03b`, `03c` | Plan version, seed, balance policy version, and scope-constants hash | Parquet | Release and candidate targets, per-program census, family roll-up, and family split assignment. No live accepted counts and no family task quota. |
| Family-to-split registry | `05` | `03a` (P1-W3), auditors | `release_id` | Parquet | `family-split-registry.parquet`, one row per `cadevolve_program_family_id` in the release with its split. The durable assignment a later cumulative release honours, so a released family is never moved by a new greedy pass. A release control document; the manifest records `family_split_registry_sha256`, excluded from `release_id`. |
| Prompt templates | Prompt authoring | `04` | Template version plus file hash | YAML | `generator/config/prompts.yaml`; dataset prompt copy in one `dataset` namespace. Evaluation prompts are harness-owned and outside this file. Schema in [`prompt-templates.md`](prompt-templates.md); a missing, extra, or untyped placeholder is a validation error. |
| Balance policy | Release authoring | `03a`, `03b`, `03d`, `05` | Policy version plus file hash | YAML | `generator/config/<scope>/balance.yaml`; every tunable quota and balance number, including the fill scheduler's attempt and search budgets. Not a scope. |
| Check policy | Release authoring | `03d`, `05` | Policy version plus file hash | YAML | `generator/config/release-checks.yaml`; the release checks `03d` and `05` run through the shared evaluator. Not a scope. |
| Implementation-scope constants | Release authoring | `02b`, `02c`, `03a`, `03b` | Policy version plus file hash | YAML | `generator/config/<scope>/scope-constants.yaml` (P0 at the root, P1 under `p1/`); the graph limits, probe constants, construction limits, and import measurement. Schema in [`scope-constants.md`](scope-constants.md). |
| Task definition | `03b` | `03d`, `04` | Canonical task identity plus definition hash | Parquet | Persisted, answer-bearing candidate construction record; invalid definitions are rejected. A candidate is not a release row until `03d` selects it. |
| Target ledger | `03a`, `03b`, `03c` | `03b`, `03c`, `03d`, `05` | Plan version plus update sequence | JSON | Accepted, rejected, and remaining counts per `(split, step, dimension, value)`, the deficit class and allocation detail, the decision and its recorded remaining count, the stop detail, the plan content hash and `fill_complete` flag, the run spend, and the per-program `program_attempts` and `program_probes`. A `quota_target_unassigned` or `quota_target_infeasible` row starts at `remaining = 0` or at its supply. It replaces the deficit ledger (`TG-22`). |
| Program capability profile | `03b` | `03b`, `03c` | Program hash, graph identity, constructor version, and cell measurement inputs | Parquet | Measured maximum task reasoning step count, `probe_status`, attempt and accepted counts, probe success rate, and expected attempts. |
| Release selection | `03d` | `04`, `05` | Plan version, release seed, policy hash, target-ledger hash, and scope | JSON | Selected task IDs, unselected candidate IDs, the repair-swap count, and the per-target selection outcome. |
| Release table | `04` | `05` | `release_id` | Parquet | One row per task; prompt is answer-free; carries `cadevolve_program_family_id` and the labeled choice pool. |
| Dataset browser scene cache | Dataset browser tool | Reviewer | `program_sha256` plus `scene_version` | JSON | Regenerable review evidence under `runs/manual_verification/dataset_browser/cache/`; not a release file. |
| Dataset release task review ledger | Dataset browser tool | `05`, auditors | `(task_id, definition_sha256, prompt_sha256)` | Parquet | One row per task review verdict; append-only. The `P0-W4a` owner gate writes the same row for its rendered sample. A row covers a release cell when the same definition and prompt survive to the release. The tool writes it under `runs/`; `05` copies it into the release as a control document. Internal: recorded as `review_ledger_sha256` in the manifest and excluded from `release_id`. Schema in [`release-dataset-contract.md`](../requirements/release-dataset-contract.md#dataset-release-task-review-ledger). |
| Dataset release absence ledger | `05` | `05`, auditors | `(pipeline_stage, subject_kind, subject_identity)` | Parquet | One derived row per absent program, capability, or capacity; the disposition is copied from the upstream failure row and a capability row carries none, blocking by its existence. There is no human verdict. `05` copies it into the release as a control document and records `absence_ledger_sha256`; excluded from `release_id`. |
| Dataset release geometry residual ledger | Residual sample tool (`residual_sample.py`) | `05`, auditors | `(run_id, program_id)` | Parquet | One row per program drawn uniformly from the pinned dataset release program pool; any `mismatch` blocks. `05` copies it into the release as a control document and records `residual_ledger_sha256`; excluded from `release_id`. |
| Task reasoning step support table | `03a` | `03a`, `05`, reviewers | Constructor version, fixture set hash, implementation scope, and the plan's step set | Parquet | One derived table used to check coverage and to define the balance denominator; a run artifact, not a release file. `03a` writes it and `05` reads it. |
| Pipeline stage failure record | Every rejecting pipeline stage | `05` | `failure_id` | Parquet | One partition per pipeline stage. A sharded stage whose part directory is its cache entry (`02a`, `02c`) writes `failures.parquet` inside that part; every other rejecting stage writes Parquet parts under `failures/`. A failure row is a completed unit for resume. Schema in [`failure-record.md`](failure-record.md). |
| Run manifest | Orchestrator | Every pipeline stage, `status`, reviewers | `run_id` | JSON | Declared inputs, generator and component versions, policy file hashes, the run-level `TolerancePolicy`, and the local `run_number`. Written once before the first pipeline stage. Schema in [`run-contract.md`](run-contract.md). |
| Pipeline stage completion marker | Orchestrator, for each pipeline stage | Orchestrator, downstream pipeline stages, `status` | Pipeline stage identity plus `parts_sha256` | JSON | One per pipeline stage that writes an artifact. Written after the last Parquet part is durable. Schema in [`run-contract.md`](run-contract.md). |
| Tolerance policy | Release authoring | Orchestrator, `02c` | Policy version plus file hash | YAML | `generator/config/tolerance.yaml`; the six `TolerancePolicy` entries. Copied into the run manifest with `tolerance_policy_version` and `tolerance_policy_sha256`. |
| Run cache | Orchestrator | Pipeline stages | `artifact_identity_sha256` | Parquet parts | Optional shared cache under `<runs_root>/cache`. Not a release artifact and not part of `run_id`. |
| Release artifacts | `05` | Dataset consumers | `release_id` | Parquet, JSON, Markdown | `release.parquet`, `failures.parquet`, `manifest.json`, `dataset-card.md`, `family-split-registry.parquet`, and the three review ledgers. |
| Prompt-only view | `generator eval prompt-only` | Evaluation harness, auditors | `release_table_sha256` plus the prompt-only schema version | Parquet | Answer-free projection of `release.parquet`: `task_id`, `split`, `prompt`, `prompt_sha256`, `answer_format`, `answer_meaning`, and `answer_schema_version`. A serving artifact, never copied into the release and excluded from `release_id`. Contract in [`evaluation.md`](evaluation.md#2-prompt-only-view). |
| Evaluation responses | Evaluation harness | `generator eval grade` | Harness run | JSONL | One `{task_id, response}` per task; the harness owns production. Not a release artifact. |
| Evaluation grades | `generator eval grade` | Evaluators, auditors | Release table hash plus responses hash plus the grader version | Parquet | One row per release task with `status`, `detail`, and the parsed `submitted_answer`. Not a release artifact. Contract in [`evaluation.md`](evaluation.md#6-grader-output). |

`Failures` is one partition per rejecting pipeline stage. Each pipeline stage
writes its own partition, and `05` merges the partitions into
`failures.parquet`. The partition is the `failures/` parts plus the
`failures.parquet` inside every sharded part whose directory is a pipeline
stage's cache entry, so a cached shard carries its own rejections. The row
schema, dedupe key, merge, and reconciliation rules are in
[`failure-record.md`](failure-record.md).

Bulk run state is Parquet. A pipeline stage commits immutable Parquet parts as
units complete; a one-unit part is that unit's completion marker, and a sharded
part holds many units whose rows carry the unit key and content identity.
[`DS-ADR-07`](decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list)
owns unit identity, and `DS-ADR-08` owns shard membership;
[`run-contract.md`](run-contract.md) owns the persistence, flush, cache, and
resume rules. JSON is limited to the run manifest, pipeline stage completion
markers, the target ledger, and other small or rare control documents.
`DS-ADR-04` measured JSON text at 41x the Parquet size and 57x the read time for
the CAD graph.

## Format policy

- Parquet is the default for an artifact with many rows.
- Known schemas use typed nested structs and lists, not one JSON string per row.
- JSON is for small control documents and opaque versioned payloads that cannot
  be typed.
- The AST extraction result is the named exception (`EX-27`): one `ast_json`
  column with the Parquet JSON logical annotation on the one `ast_program` row,
  because the recursive expression tree has no finite typed Parquet form and the
  document is written once and read whole. This is not a general rule for other
  artifacts.
- JSONL is an optional inspection export, never a pipeline stage or release
  contract.
- Large tables are partitioned into deterministic shards; the release is one
  file.
- The schema version is recorded in Parquet metadata and the manifest.
- JSON parsing is not used on a bulk data path.

## Lifecycle rules

- An artifact has exactly one writer. The failure record is one partition per
  pipeline stage, so each partition has one writer; a sharded stage that writes
  `failures.parquet` inside its part is that part's only writer.
- A committed artifact is immutable for its identity. A unit recompute writes a
  new part and replaces the superseded part; a part is never edited in place.
  The completion marker for a pipeline stage names the current part set.
- Identity includes the input hash and every component version and policy hash
  that affects the output, and excludes scheduling inputs such as the plan
  version and family assignment (`DS-ADR-07`); the exact composition is in
  [`run-contract.md`](run-contract.md).
- A pipeline stage reads only the artifacts listed for it. It does not reach
  into another pipeline stage's private intermediate state.
- A rejected program or task is recorded with its pipeline stage and reason. It
  is never dropped silently.
- The prompt is the only LLM-facing artifact in the release. Answer columns stay
  out of the prompt.
- Python workers and Go dataset code exchange Parquet tables for bulk data; JSON
  is limited to small control documents. They do not share process memory.

## What is not here

- Field definitions: `pipeline/streamlined/models/`; pipeline stage input/output
  typed models: `pipeline/io-contracts.md`.
- Release columns and consumer rules:
  `../requirements/release-dataset-contract.md`.
- Table DDL and graph partitioning: `pipeline/extraction/graph-persistence.md`.
- Run directory layout and part paths: [`run-contract.md`](run-contract.md).
