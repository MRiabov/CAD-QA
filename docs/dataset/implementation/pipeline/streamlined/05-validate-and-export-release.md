# 05 validate and export release — consumer artifacts

> Authoritative: `../05-validate-and-export-release.md`
> Models: `models/05-validate-and-export-release.md`
> Templates: `../../prompt-templates.md`
> Run contract: `../../run-contract.md`

This pipeline stage mirrors the authoritative `05` file and folder. The flow for
this pipeline stage is here; the coverage and balance arithmetic is in
[`release-checks.md`](05-validate-and-export-release/release-checks.md).

`05` reads `validation_mode` and `review_gate` from `release-checks.yaml`.
`skeleton` is the P0-W2 walking skeleton: it validates the table, reconciles
failures, and enforces `graph_completeness`, but runs only the checks the file
lists and reads no support table or review ledger. `full` adds the support-table
check and, unless the policy sets `review_gate: skipped`, the review gate. The
external benchmark transfer overlap is P1 only (`DS-ADR-19`).

READ:

- `ReleaseTable` from `04`
- `ReleaseSelection` from `03d` → the selected task ids the release table is
  filtered to
- `RenderConfig` passed to `04` and `05` → `PromptTemplateSet`, `release_seed`
- under the `full` validation mode, the task reasoning step support table from
  `03a`, and the `TaskQuotaPlan` field that records its hash
- `balance.yaml` and `release-checks.yaml`
- `ExternalDatasetManifest` from `01e`
- `GraphCompletenessReport` per program from `02c` → `disposition`, missing,
  orphan, and unclassified counts
- `ExternalBenchmarkProgramSet` from the release author (P1; `DS-ADR-16`):
  benchmark name, revision, declared split, normalization version, file hash,
  and one row per benchmark program with `normalized_program_text`,
  `program_sha256`, and the P1 `ast_normalized_sha256` and `final_shape_hash`
- failure partitions for each pipeline stage
- the target ledger from `03b`
- the run manifest; under the `full` validation mode, unless the policy sets
  `review_gate: skipped`, the dataset release task review ledger and the
  dataset release geometry residual ledger, at `--review-ledger` and
  `--residual-ledger`
- the owner's accepted misses, from `--known-misses`; each entry names a report
  row and its reason, and the measured counts are copied from the report
- the owner's accepted-absence document, from `--accepted-absences`; each entry
  names an `extractor_gap` ledger identity, its reason, and its owner

WRITE:

- `release.parquet`, `failures.parquet`, `manifest.json`, `dataset-card.md`
- `ReleaseArtifacts` `(release_id)`
- write the release into `release/.tmp-<release_id>/` and rename it to
  `release/<release_id>/`; replace `release/current` by an atomic symlink
  rename.
  `release_id` names the release inputs, not the selected rows, so a plan
  revision that selects a different set re-exports under the same id: replace
  the existing release atomically when its bytes differ, and leave it alone when
  they agree
- filter the release table to the `03d` selected task ids, and reconcile the
  rendered rows against that selection rather than the whole candidate pool
- failure partition `05_validate_and_export_release`

## 1 — Validate the release table

TRANSFORM:

- validate the release table schema and row counts, including a non-empty
  `definition_sha256` on every row; the review ledger keys on it
- the prompt is answer-free; a multiple-choice label is not answer data, because
  the prompt lists every label
- an edge or vertex row's prompt states, in the conventions block before the
  program, that a curved surface's seam is not a target and that a seam is never
  a candidate, a reference, or part of an answer; the check is fixed phrases,
  and a prompt without them is refused
  ([`prompt-content.md` §1.2](../../../requirements/prompt-content.md#12-seam-convention))
- a face–face or face–axis angle row's prompt states, in the conventions block
  before the program, the face-angle convention: an angle uses outward normals
  and a curved face is not part of it. The check is fixed phrases, and a prompt
  without them is refused
  ([`prompt-content.md` §1.1](../../../requirements/prompt-content.md#11-conventions-block))
- a `Volume` row over added or removed material states the material-volume sign
  sentence; the check is a fixed phrase, and a prompt without it is refused
  ([`prompt-content.md` §1.1](../../../requirements/prompt-content.md#11-conventions-block))
- a row whose answer-equivalent count exceeds one states, in the conventions
  block before the program, that the target is one representative and the answer
  is not a total over every matching candidate; the check is a fixed phrase, and
  a prompt without it is refused
  ([`prompt-content.md` §1.1](../../../requirements/prompt-content.md#11-conventions-block))
- `task_id` is unique; exactly one answer set per row
- recompute `prompt_sha256` from the `prompt` bytes
- `clue_types` and `clue_operations` have one entry per
  `clue_reduction_form_profile` entry, same order and same clue type, and every
  operation is a member of the closed clue-operation vocabulary
- check `gold_answer` against `answer_format`; a numeric gold value is exact
  text, and the release precision is projected at display and scoring time, so
  there is no per-row tolerance
- for a multiple-choice row, recheck `choices`: at least five entries, labels
  contiguous from `A` with no repeat, candidates non-empty and distinct,
  `gold_answer.label` one of the labels, and, when the evidence answer is text,
  that label's candidate equal to `answer_evidence.answer_equivalent_answer`;
  an identity row instead requires exactly one answer-equivalent entry
  (`DS-REQ-44`); every other row has an empty `choices` pool
- do not recompute `answer_sha256`; `release_table_sha256` covers the answer
  columns
- recheck split isolation by `cadevolve_program_family_id` on the final table

WRITE:

- (none)

## 2 — Coverage and balance

TRANSFORM:

- run every check the policy lists; under `skeleton` the list may be empty
- validate `balance.yaml` with the `03a` rules; `release.share_tolerance` is in
  `[0, 1)`
- `release.distinct_answer_min` is read only here, for the P1 distinct-answer
  check
- validate `release-checks.yaml`: an unknown field, an unknown `arithmetic`, a
  duplicate `id`, or a bound reference that does not resolve in `balance.yaml`
  stops the export before any check runs
- aggregate the `GraphCompletenessReport` set into one `graph_completeness`
  check row; a non-zero missing, orphan, or unclassified count is an enforced
  miss
- run every check listed in `release-checks.yaml` with the arithmetic semantics
  in [`release-checks.md`](05-validate-and-export-release/release-checks.md); a
  check not in the file is not run, and a report row whose check is not in the
  file is a defect
- `scope: per_split` emits one row per split, `split_<name>`; `splits` narrows
  it. Per-split coverage unions the step counts in that split, and a per-split
  `share_target` on `task_reasoning_step_count` checks the split's step mix.
  The P0 policy checks the `test` split this way (`DA-6`)
- `05` holds no share of its own
- never drop a task to make a share fit

WRITE:

- (none)

## 3 — Failures and reconciliation

TRANSFORM:

- merge failure partitions: group by `failure_id`, sum `occurrence_count`,
  require every other column including `disposition` to agree, sort by
  `pipeline_stage`, `program_id`, `task_id` (nulls first), `reason_code`
- a disagreement on a non-key column blocks the export
- reconcile each chain: entering count = leaving count + failures at that step,
  counted by `disposition`; programs = selected, fetched, normalized, AST
  accepted, runtime accepted, graphed; tasks = attempted, constructed, selected,
  rendered, exported; an unselected candidate is not a failure and not a release
  row, so `03d` counts the selected set before `04` renders it
- the program chain enters at the `01b` selected active set, not at the `01c`
  fetched pool: `01c` also fetches the reserve rows, and `01d` neither
  normalizes nor graphs a reserve row until `03c` promotes one, so the fetched
  count is legitimately larger and is not part of the chain
- a mismatch blocks the export and names the step and counts
- aggregate rejection counts from `failures.parquet` by pipeline stage, reason,
  and disposition, separately for programs and tasks
- `05`'s own reason set is the validation rule that rejected the row, plus
  `internal`; a rule rejection is `by_design` and `internal` is `extractor_gap`

WRITE:

- (none)

## 4 — Review gate

TRANSFORM:

- this step runs under the `full` validation mode; `skeleton` reads no ledger
- a policy with `review_gate: skipped` derives and writes the absence ledger,
  but no review ledger blocks the export; it reads no task review or residual
  ledger
- dataset release task review ledger: require a current `pass` for every
  distinct review predicate, every distinct answer meaning, and every distinct
  answer format the release carries; a `defect` or a missing review unit blocks
  the export
- a review predicate is `(clue type, clue operation, clue reduction form)`; a
  row with no clue contributes the one `none` predicate; `05` zips
  `clue_types`, `clue_operations`, and `clue_reduction_form_profile` in release
  row order and does not read the support table
- one current pass covers every predicate, answer meaning, and answer format
  the task carries; the sample is not a cross product, the task reasoning step
  count is not a review dimension, and there is no tier target
- the per-step coverage and balance release checks (R-8, R-7, R-12) are
  composition checks and are unchanged
- each sampled task carries the prompt, the final solid state with the target
  and every clue-bound entity in a distinct colour and labelled with its clue
  number in the dataset browser's 3D view, and the gold answer
- dataset release absence ledger: derive it from the failure partitions, the
  `GraphCompletenessReport` set, and the target ledger, one row per expected
  key; a missing key, a capability row, or an upstream `disposition` of
  `extractor_gap` blocks unless the owner's accepted-absence document names the
  row's ledger identity; the ledger carries no human verdict
- owner accepted-absence document: one entry per accepted `extractor_gap` row,
  keyed by `(pipeline_stage, subject_kind, subject_identity)`, with a reason and
  owner; an entry that matches no row is an input error, and it never accepts a
  capability, duplicate, or missing-identity row
- dataset release geometry residual ledger: require it to name the run and the
  pinned dataset release program pool, meet `sample_size >= min(pool_size, 300)`
  at `bound_p = 0.01`, hold one row per drawn program, and carry no `mismatch`;
  a short sample, a missing row, or any mismatch blocks

WRITE:

- (none)

## 5 — Export

TRANSFORM:

- re-validate `prompts.yaml` against the template sub-document; a missing,
  extra, or untyped placeholder blocks the export before any file is written
- `release_id = cadqarel:<sha256>` over the canonical JSON of
  `generator_version, implementation_scope, external_dataset_manifest_sha256, balance_policy_sha256, prompt_template_version, prompts_yaml_sha256, release_seed`;
  computed once, never patched, and `created_at` is not an input
- `release_table_sha256` from the finished `release.parquet`
- `generator_version` from the declared version constant; not derived from git
- copy `upstream_dataset_version` and `external_dataset_manifest_sha256` from
  the external dataset manifest
- record `balance_policy_version`, `balance_policy_sha256`,
  `checks_policy_version`, and `checks_policy_sha256`
- record prompt template version, `prompts.yaml` SHA-256, and
  `RenderConfig.release_seed`
- write `family-split-registry.parquet`, one row per family in the release with
  its split, sorted by family id; record `family_split_registry_sha256`, which
  is release provenance and is excluded from `release_id`
- record `distinct_answer_count` and `split_task_reasoning_step_counts`; every
  card number is copied from the manifest
- under the `full` validation mode, require the support table schema version and
  hash to equal the plan's, and record both in the manifest; never copy the
  table into the release. `skeleton` records both as null
- at P1, validate the benchmark set against the run manifest: file hash equals
  `external_benchmark.program_set_sha256`, the schema version equals
  `component_versions.external_benchmark_program_set_schema`, every row names
  the declared split, and every row carries `component_versions.normalization`;
  a mismatch is an input error
- at P1, transfer overlap (R-16): a release row whose `program_sha256` is in the
  set blocks; name the benchmark program and the release tasks; never accept a
  miss into `known_misses`. The P1 same-CAD-model comparison is a graph-reading
  audit, not part of `05`; the set carries `ast_normalized_sha256` and
  `final_shape_hash` for it. P0 runs no overlap check
- at P1, record the benchmark identity, revision, split, and program-set hash as
  validation provenance, excluded from `release_id`; at P0 they are null
- under the `full` validation mode, record `review_ledger_sha256`,
  `absence_ledger_sha256`, and `residual_ledger_sha256`; they are review
  provenance and are excluded from `release_id`. `skeleton` records all three as
  null
- under the `full` validation mode, copy the three ledgers into the release as
  internal control documents
- write the dataset card from the manifest; every number is copied
- write `manifest.json` last, after the checks and the review gate pass
- `manifest.json` fields, per the release contract section 7: `release_id`,
  `schema_version`, `created_at`, `implementation_scope`, `generator_version`,
  `upstream_dataset_version`, `external_dataset_manifest_sha256`,
  `release_table_sha256`, `external_benchmark_id`,
  `external_benchmark_revision`, `external_benchmark_split`,
  `external_benchmark_program_set_sha256`, `task_count`, `split_counts`,
  `program_family_count`, `program_family_split_counts`,
  `task_reasoning_step_counts`, `split_task_reasoning_step_counts`,
  `distinct_cad_model_count`, `distinct_answer_count`,
  `answer_set_sha256`, `prompt_template_version`, `prompts_yaml_sha256`,
  `release_seed`, `balance_policy_version`, `balance_policy_sha256`,
  `checks_policy_version`, `checks_policy_sha256`, `review_ledger_sha256`,
  `absence_ledger_sha256`, `residual_ledger_sha256`,
  `family_split_registry_sha256`, `support_schema_version`,
  `support_table_sha256`, `checks`, `known_misses`, `failure_count`

WRITE:

- `ReleaseArtifacts` `(release_id)` → `release.parquet`, `failures.parquet`,
  `manifest.json`, `dataset-card.md`, `family-split-registry.parquet`; under the
  `full` validation mode also `review-ledger.parquet`,
  `absence-ledger.parquet`, `residual-ledger.parquet`
- `ReleaseManifest` → the fields above
- the release directory is staged and renamed; `release/current` is replaced
  atomically
