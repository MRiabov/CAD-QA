# Release dataset contract

**Status:** draft, 2026-10-21. This document is the consumer contract for the
**release dataset** only. It does not define external datasets, the CADEvolve
dataset, LLM reasoning-output datasets, training artifacts, or evaluation
responses.

A release dataset is the tasks and answers produced by one implementation scope,
validated and versioned for release. It is one table with task and answer
columns (`DS-REQ-20`). The LLM model sees the prompt column only; the answer
columns are for training, scoring, and audit (`DS-REQ-22`).

## 1. Scope

A release dataset contains the tasks produced by one generator implementation
scope. The first release implements the P0 scope; later releases add P1 and P2
values and are cumulative. P0/P1/P2 are implementation order, not row labels
(`DS-ADR-01`): a task is never P0, P1, or P2, and the release table has no
task-priority column.

The release dataset is not:

- an external dataset such as CADEvolve or BenchCAD;
- an LLM reasoning-output dataset, LLM model output, or training artifact;
- an upstream program collection;
- an evaluation response file.

Those artifacts may feed or use a release dataset. They do not share its
structure.

## 2. Required artifacts

A release directory contains:

| Artifact | Role | Rows |
|---|---|---|
| `release.parquet` | Release table: prompt and answer columns. | One per task. |
| `manifest.json` | Release counts, versions, hashes, split counts, and coverage summaries. | One file. |
| `dataset-card.md` | Human-readable dataset card: scope, counts, splits, provenance, that `prompt` is the user message, and the answer conventions per answer meaning — the angle convention, the positive material-volume magnitude, the signed material change, the declared position point and topology category, the membership boundary rule, and the answer precision. | One file. |
| `failures.parquet` | Rejected programs and tasks with reasons. | One per rejection; may be empty. |

Internal control documents are copied into the release but are not consumer
artifacts: `review-ledger.parquet`, `absence-ledger.parquet`,
`residual-ledger.parquet`, and, when the owner supplies one,
`accepted-absences.json`. They record review provenance and are excluded from
`release_id`.

The task reasoning step support table is not a release file. It is a derived run
artifact read by `03a` and `05`; the manifest records its schema version and
hash, and every coverage and balance row in `checks` records the cell's
`supported_cell` and `reason_code`. Shipping the matrix would duplicate an input
and would not add task data.

A P0-W2 `skeleton` export is an internal walking-skeleton artifact, not a
consumer release: it has no support table, no review ledgers, and no benchmark
fields, and its manifest records those hashes as null. The `full` validation
mode makes them required. R-16 and the external benchmark program set are P1
(`DS-ADR-19`).

### Dataset release review ledgers

The three internal control documents have the schemas below. The
[dataset browser](../implementation/devtools/dataset-browser.md) writes the task
review ledger; `05` derives the absence ledger from the failure partitions, the
`GraphCompletenessReport` set, and the target ledger; `residual_sample.py`
writes the geometry residual ledger. Only the task review ledger carries a human
verdict. The review gate invariants for all three are in
[`05` validate and export release](../implementation/pipeline/05-validate-and-export-release.md#review-gate).

All three use the UUID v5 namespace
`uuid5(URL namespace, "https://github.com/MRiabov/CAD-QA/dataset-review-ledger")`.

#### Dataset release task review ledger

| Column | Format | Null | Meaning |
|---|---|---|---|
| `task_id` | string | no | The reviewed task. |
| `definition_sha256` | string | no | The definition content the reviewer saw. |
| `prompt_sha256` | string | no | The rendered prompt the reviewer read. |
| `verdict` | enum `pending`, `pass`, `defect` | no | `pending` is not an approval. |
| `reviewer` | string | no | Who made the judgement. |
| `reviewed_at` | timestamp | no | When. Human provenance, not release identity. |
| `defect_note` | string | yes | Required when `verdict` is `defect`. |
| `scene_sha256` | string | yes | SHA-256 of the canonical scene payload the reviewer saw. |
| `scene_version` | integer | yes | The tessellation version that produced the scene. |

The key is `(task_id, definition_sha256, prompt_sha256)`. A row with a different
key is a different review. The ledger is append-only within a run; a later row
supersedes an earlier row with the same key, and the latest row wins. `pending`
never satisfies the review gate.

The `P0-W4a` owner gate writes the same row for its rendered sample: the sample
is an ordinary set of task rows, so a row covers a release cell exactly when the
same definition and prompt survive to the release.

`definition_sha256` covers the answer and `answer_evidence`; `prompt_sha256`
covers the rendered wording. A task whose content or wording changes gets a new
key and needs a new review. A task reproduced with the same inputs keeps its key
and its prior verdict.

A run directory starts with no review ledger, so a new run would otherwise
discard a verdict whose task content did not change. A run's ledger may be
seeded with rows **carried** from an earlier run. A carried row is a copy, not a
shared file: the new run owns its ledger, and the row keeps its original
`reviewer` and `reviewed_at`. It is evidence exactly when its key matches a
release row, so the content-addressed key keeps a carried approval from speaking
about changed content. A carried row whose key matches no current release row is
inert: it is kept, it covers no cell, and it blocks nothing. Seeding the ledger
is a person-run step,
[`carry_review_ledger.py`](../implementation/devtools/review-ledger-carry.md),
and `05` itself never carries rows.

`scene_sha256` covers the canonical scene payload: the tessellated geometry, the
clue colours, and the labels. The browser serves that scene from
`program_sha256`, the `TaskDefinition`, the CAD graph, and `scene_version`, so
the ledger names the scene without a render file.

#### Dataset release absence ledger

The task review ledger can only speak about tasks that became release rows. The
absence ledger speaks about the subjects that did not: a rejected program, a
declared capability no accepted graph realizes, or a quota target whose deficit
remains. It is exhaustive, not sampled: one row per absent subject, keyed
`(pipeline_stage, subject_kind, subject_identity)`.

The row is derived, not judged. `disposition` is the upstream failure row's
`FailureDisposition`; a program row always carries one, and an extraction or
capacity row carries null when no failure row defines one. The ledger has no
verdict and no reviewer, and the browser shows it read-only. A capability row
blocks the export by its existence: it is this ledger's copy of the miss
`extraction_capability_coverage` reports, so the review gate reads the row, not
a disposition on it.

| Column | Format | Null | Meaning |
|---|---|---|---|
| `ledger_id` | UUID v5 | no | Deterministic identity of the key. |
| `run_id` | string | no | The run the upstream artifacts belong to. |
| `release_id` | string | no | The release the ledger is evidence for. |
| `pipeline_stage` | enum | no | The upstream pipeline stage that dropped the subject, in the `failure-record.md` pipeline stage names. |
| `subject_kind` | enum `program`, `capability`, `capacity` | no | Which kind of absence. |
| `subject_identity` | string | no | The canonical identity below. |
| `deficit_class` | enum | yes | `DeficitClass` for a task or capacity absence; null for a program or extraction capability. |
| `reason_code` | string | yes | The upstream failure reason or deficit detail; null when the absence comes from the completeness report. |
| `disposition` | enum `FailureDisposition` | yes | The upstream failure row's disposition; null when no failure row defines one. |
| `evidence` | string | no | Canonical reference: `failure:<failure_id>`, `completeness:<cell>`, or `deficit:<entry key>`. |
| `evidence_sha256` | string | yes | Hash of the evidence artifact, when it has bytes. |

The identity is canonical per subject kind:

- `program:<program_id>@<input_sha256>` — one rejected program. `input_sha256`
  is the hash the rejecting pipeline stage records (`raw_program_sha256` for
  `01d`, `program_sha256` for `02a`–`02c`), and `program_id` is that pipeline
  stage's program identity, so a `01d` row reads
  `cadqaprog:<raw_program_sha256>`. A pipeline stage rejects a program once, so
  a program has one row per pipeline stage; two failure rows for one program at
  one pipeline stage block the export instead of choosing a disposition.
- `extraction:<cell>` — one must-extract capability cell whose
  `actual_count` is zero across the report set. Its `pipeline_stage` is
  `02c_build_cad_graph`, taken from the report that carries the cell.
- `capability:<quota_target>@<family>@<task_reasoning_step_count>@<deficit_class>`
  — one task-shape deficit from the target ledger. `<quota_target>` is the
  canonical `QuotaTargetRef` text (`<quota_dimension>=<dimension_value>`);
  `<family>` is `cadevolve_program_family_id`, or `unassigned` when null;
  `<deficit_class>` is `unclassified` when the entry's class is null.
- `capacity:<quota_target>@<family>@<task_reasoning_step_count>` — one capacity
  deficit from the target ledger.

A selected ID missing from the pinned cache is not a subject: it is an integrity
error, recorded in the run manifest with the cache revision and backfilled from
reserve, not a rejection
([`01c`](../implementation/pipeline/01c-fetch-program-pool.md#missing-ids)). It
gets no absence row because it has no failure row and no input hash.

`ledger_id` is `uuid5(namespace, key)` over the canonical JSON of
`(pipeline_stage, subject_kind, subject_identity)`.

#### Dataset release geometry residual ledger

The task review ledger is stratified by what we already know to look for; the
absence ledger is exhaustive over what we know is missing. Neither can find a
defect class nobody named. The geometry residual ledger draws programs uniformly
from the normalized programs of the pinned dataset release program pool and runs
the CAD graph kernel-oracle differential, so the release carries a stated bound
on the share of the pool with a detectable defect.

`residual_sample.py` writes one row per drawn program, in draw order. A mismatch
is not dispositioned: the review gate blocks every mismatch, so a legitimate
mismatch is fixed in the differential contract or the generator, not waived in
the ledger.

| Column | Format | Null | Meaning |
|---|---|---|---|
| `ledger_id` | UUID v5 | no | Deterministic identity of `(run_id, program_id)`. |
| `run_id` | string | no | The run the pinned dataset release program pool belongs to. |
| `release_id` | string | no | The release the ledger is evidence for. |
| `draw_index` | integer | no | Zero-based position in the draw order. |
| `program_id` | string | no | The drawn program. |
| `program_sha256` | string | no | Its normalized-program hash. |
| `status` | enum `match`, `mismatch` | no | The CAD graph kernel-oracle differential result. |
| `mismatch_count` | integer | no | Compared rows outside tolerance or missing/orphan. |
| `mismatch_kinds` | list of string | no | The compared row kinds that disagreed; empty on a match. |
| `evidence` | string | yes | The differential report for the program. |
| `sample_seed` | string | no | The seed that orders the draw. |
| `pool_sha256` | string | no | SHA-256 over the canonical JSON of the sorted `[program_id, program_sha256]` pairs. |
| `pool_size` | integer | no | Programs in the pinned dataset release program pool. |
| `sample_size` | integer | no | Programs in the draw. |
| `sample_kind` | enum `sample`, `census` | no | `census` when every pool program is drawn. |
| `bound_p` | decimal string | no | The policy bound, `0.01`. |
| `draw_sha256` | string | no | SHA-256 over the canonical JSON of the drawn `[program_id, program_sha256]` pairs in draw order. |
| `differential_version` | string | no | The differential implementation. |
| `tolerance_policy_sha256` | string | no | The tolerance policy the comparison used. |

`ledger_id` is `uuid5(namespace, key)` over the canonical JSON of
`(run_id, program_id)`.

The draw is uniform without replacement: sort the pinned dataset release program
pool by `sha256(utf8(sample_seed) || utf8(program_id))` ascending and take the
first `sample_size`, where `||` is concatenation with no separator and
`sample_size = min(pool_size, ceil(3 / bound_p))`. At `bound_p = 0.01` that is
300 programs. A census is allowed and preferred when the CAD graph
kernel-oracle differential is affordable; it replaces the statistical bound
with an exact result for the pool.

`05` does not read the pool, so the reviewer verifies the draw against the `01c`
artifact; `pool_sha256`, `sample_seed`, and `draw_sha256` make that check
reproducible. `05` checks the ledger's arithmetic and row set.

The differential compares the persisted graph with a plain CadQuery and OCP
recomputation of the final solid state: entity counts by entity kind, incidence,
and the P0 measurements in the measurement catalog, under the run tolerance
policy. It does not compare AST provenance, feature effects, selectors, or pair
relations; the completeness report owns their presence, the extraction-graph
oracle set calibrates the rule table, and a per-cell verified set is deferred to
`P2-W4` in the implementation plan.

With `sample_kind = sample` and no mismatch, the 95% upper confidence bound on
the share of the pinned dataset release program pool with a detectable
differential mismatch is `3 / sample_size`, which is `bound_p` at the policy
size. A census makes the result exact for the pool.

#### Dataset release geometry residual-defect sampling policy

**Decision (owner, 2026-11-27):** `bound_p = 0.01` at 95% confidence, so the
dataset release geometry residual-defect sample is `min(pool_size, 300)`
programs. The bound is on defects the kernel differential can detect. A defect
class the differential cannot see is outside the claim, which is why the absence
review is exhaustive and the task review is stratified rather than random.

`release.parquet` is the release dataset. It contains the gold answer because
the release is used for training, scoring, and audit. The `prompt` column is the
only LLM-facing column; the evaluation harness selects that column and does not
pass the answer columns to the LLM model.

`prompt` is the user message. The dataset supplies no system prompt; a harness
may add one (`DS-REQ-24`).

Parquet is canonical. JSONL is an optional export for inspection; it is not a
second release format. Structured fields with a fixed schema use nested Parquet
column types, including the answer value and answer evidence.
Canonical JSON text is limited to an opaque payload that has no typed schema; in
P0 that is the `structured` CadQuery workplane-state answer only.

## 3. Row count

For the first release (P0 implementation scope):

| Property | Target |
|---|---|
| Tasks | At least 10,000 |
| Answer sets | Exactly one per task, in the same row |
| Distinct CAD programs | At least 1,000 |
| Training / validation / test | Approximately 70% / 15% / 15% |
| One task reasoning step | 5% target |
| Three or more task reasoning steps | At least 80% |

The release table has one row per task, and every row has exactly one answer
set. `task_id` is unique within a release. One CAD program may produce many
tasks, so `program_id` repeats. One CADEvolve program family may contain many
programs, so `cadevolve_program_family_id` also repeats.

Later releases add P1 and P2 values and are cumulative. Their exact counts are
recorded in `manifest.json`.
No CAD model and no correct answer is above 1% of tasks.

## 4. Release table columns

`release.parquet` has one row per task.

### Answer value schema

The answer columns are typed Parquet structs, not JSON text (`DS-REQ-23`). A
tagged union
carries exactly one non-null group matching `kind`, the same pattern the CAD
graph uses for `MeasurementValue`. `Point3D`, `BoundingBox`, and `EvidenceRef`
are the structs from the CAD graph schema.

```text
AnswerValue = STRUCT<
  kind: STRING,
  label: STRING | NULL,
  number_text: STRING | NULL,
  integer: INT64 | NULL,
  boolean: BOOLEAN | NULL,
  point: Point3D | NULL,
  bounding_box: BoundingBox | NULL,
  structured: STRING | NULL,
  entity: STRUCT<
    node_id: UUID,
    node_type: STRING
  > | NULL
>

AnswerEvidence = STRUCT<
  evidence_kind: STRING,
  evidence_rule: STRING,
  evidence_refs: LIST<EvidenceRef>,
  answer_equivalent_count: INT64,
  answer_equivalent_answer: AnswerValue,
  point_probe: STRUCT<
    point: Point3D,
    location: STRING,
    distance_to_face_surface: STRING,
    classifier: STRING,
    margin: STRING
  > | NULL
>
```

`AnswerValueKind`: `label`, `number`, `integer`, `boolean`, `point`,
`bounding_box`, `structured`, `entity`.

- `label` is a multiple-choice position, `A` to `G`.
- `number` carries `number_text`, the exact measured or derived value as
  canonical decimal text. It is text, not a binary float, so Go and Python
  cannot disagree on formatting. It is plain decimal notation with no exponent
  (`DS-REQ-14`): a value of `1e-09` is written `0.000000001`. The text is the
  shortest decimal that round-trips to the kernel value; it is never rounded to
  the release precision. A consumer projects it at that precision to display or
  score it.
- `integer` carries `integer`; `boolean` carries `boolean`.
- `point` carries `point`; `bounding_box` carries `bounding_box`.
- `entity` carries the audit identity of an identity answer: the CAD graph
  entity ID and its entity type. It holds no text. The answer the LLM model
  returns is the multiple-choice label, and the option text it read is the
  `choices` column (`DS-REQ-44`). The entity ID is audit data and is never
  rendered into the prompt.
- `structured` carries `structured`, canonical JSON text for the
  CadQuery workplane-state answer. It is the only JSON text in the answer
  columns, and its shape is versioned by `answer_schema_version`.

`AnswerEvidence` carries the rule and references, the number of entries in the
answer-equivalent set, and the shared answer value. It does not carry the full
set: the set can hold one entry per candidate, so its size is bounded only by
`max_state_entities`. The full set stays in the task definition, and `05` reads
it from there when it needs to recheck uniqueness.

| Column | Format | Required | Meaning | Carries |
|---|---|---|---|---|
| `task_id` | string | yes | Stable release key. It must not encode the answer. | `TaskDefinition.task_id` |
| `definition_sha256` | string | yes | Hash of the task definition this row projects. The review ledger keys a verdict on it, so a changed definition cannot reuse a stale review. | `TaskDefinition.definition_sha256`, copied |
| `split` | enum `train`, `validation`, `test` | yes | Split assignment. The same CADEvolve program family stays in one split. | `TaskDefinition.split` |
| `prompt` | string | yes | Dataset user message: program text, question, task clues, and choices. A harness adds its own system prompt, answer instruction, and submission tool. | Rendered by `04` render prompt and choices |
| `prompt_sha256` | string | yes | Content hash of `prompt`. | SHA-256 of the `prompt` UTF-8 bytes |
| `program_id` | string | yes | Stable program key shared by tasks from the same CadQuery program. | `TaskDefinition.program_id` |
| `program_sha256` | string | yes | Hash of the normalized CadQuery program text. | `TaskDefinition.program_sha256` |
| `cadevolve_program_family_id` | string | yes | Stable program family used as the split unit: a CADEvolve generator family or a CADEvolve-predicted ABC/ShapeNet mesh family. | `TaskDefinition.cadevolve_program_family_id` |
| `task_reasoning_step_count` | integer | yes | Number of task clue steps plus reference condition steps plus the task answer step, if any. | `TaskDefinition.task_reasoning_step_count` |
| `target_category` | enum | yes | Task target category. | `TaskDefinition.target_category` |
| `clue_types` | list of enum | yes | Ordered task clue types; empty for a task with no task clue. | The clue type sequence of `clue_reduction_form_profile` |
| `clue_reduction_form_profile` | list of struct `{clue_type, clue_reduction_form}` | yes | Ordered clue type and clue reduction form of every task clue, one entry per `clue_types` entry. `clue_reduction_form` is null for a clue that carries no reference (`DS-REQ-19`). | `TaskDefinition.clue_reduction_form_profile` |
| `clue_operations` | list of enum | yes | Ordered clue operation of every task clue, one entry per `clue_types` entry. The release review gate and the evaluation report read it as the predicate slice; it is empty exactly when `clue_types` is empty. | The clue operation of `TaskDefinition.task_clues[].check` |
| `answer_format` | enum | yes | Format the LLM model must return. | `TaskDefinition.answer_format` |
| `choices` | list of struct `{label, candidate}`, both strings | yes | The multiple-choice pool: the position label and the description the prompt shows for that option. An identity choice's `candidate` is that rendered, measure-qualified centroid description, never the entity ID. Empty for every other answer format. | `TaskDefinition.choice_pool`, label and choice description |
| `answer_meaning` | enum | yes | What the answer is about. | `TaskDefinition.answer_meaning` |
| `geometry_required` | boolean | yes | Whether at least one task reasoning step (a task clue step, a reference condition step, or the task answer step) depends on the built shape. | `TaskDefinition.geometry_required` |
| `gold_answer` | `AnswerValue` struct | yes | The gold answer, tagged by `kind`. A numeric value is exact, not rounded to the release precision. | `TaskDefinition.gold_answer` |
| `scoring_rule` | enum `exact`, `numeric_tolerance`, `structured_exact` | yes | How the answer is checked. The grading tolerance is derived from the release precision, not stored. | `TaskDefinition.scoring_rule` |
| `answer_schema_version` | string | yes | Version of the answer representation. | `TaskDefinition.answer_schema_version` |
| `answer_sha256` | string | yes | Hash of the canonical answer and scoring fields. | `TaskDefinition.answer_sha256`, copied |
| `answer_evidence` | `AnswerEvidence` struct | yes | Measured or derived evidence: the rule, references, the answer-equivalent count and shared answer, and the point probe. | `TaskDefinition.answer_evidence`, with the full set removed |

The `Carries` column says what the column is, not how it is produced: a column
carries a `TaskDefinition` field unchanged, the part of a field the release
needs, or a value that `04` render prompt and choices computes from the
definition. `04` writes every column of the release table.

`04` copies the typed answer value and answer evidence unchanged and never
re-serializes or recomputes an answer value. `03b` construct task definitions
already produced them, and a second serializer could format a number
differently. A choice candidate that is not an entity is the answer value
rendered at the release precision; `04` renders it from the exact value and
does not write that text back into the definition.

`clue_types` is the clue type sequence of `clue_reduction_form_profile`, not a
second derivation from `task_clues`. `clue_operations` is the operation sequence
of the same `task_clues`, so all three columns have the same length and order.
The three columns then cannot disagree, and `05` validate and export release
still checks them, because a release file can be corrupted after it is written.

`prompt_sha256` is SHA-256 over the UTF-8 bytes of the `prompt` string, with no
normalization and no added trailing newline. A consumer that normalizes the
prompt before hashing it gets a different value.

The columns before `gold_answer` identify the task, the answer space, and
the fields selection, review, and reporting need. The answer columns hold the
gold answer, scoring fields, and answer evidence. `prompt` is the only
LLM-facing column; every other column stays out of the LLM model input.

`answer_sha256` is computed by
[`03b` construct task definitions](../implementation/pipeline/03-task-generation/03b-construct-task-definitions/README.md)
from the definition's answer and scoring fields, and copied by `04` render
prompt and choices. Export does not recompute it. The hash covers a fixed set of
answer fields in a canonical form, so recomputing it in `04` would be a second
implementation of that canonical form, and a mismatch would be ambiguous between
a changed answer column and two serializers that drifted. `release_table_sha256`
protects the exported bytes, and `answer_sha256` identifies the answer across
releases.

Question text, task clues, and choice descriptions are not duplicated as
separate columns. They are part of `prompt`, which is the dataset user message.
A harness adds its system prompt, answer instruction, and submission tool from
the answer metadata without changing the row, so `prompt_sha256` still
identifies the dataset content. A structured prompt record can be regenerated
for audit if needed. The `choices` column is not a copy of the rendered choice
lines: it holds the label and the option text, which is the rendered,
measure-qualified centroid description for an identity choice and the answer
value for another format.

A label is a position, not an answer. For a multiple-choice row,
`gold_answer.label` is the label the LLM model must return, and `choices` maps
every label to the option text the prompt shows — the rendered,
measure-qualified centroid description for an identity choice, the answer value
for another format. The entity an identity choice denotes stays in the answer
columns' audit `entity` group, not in `choices`, so the answer value is
recoverable from the release while the option text remains reader-facing. The
description basis — the centroid `description_point` for an identity choice, the
typed distinguishing facts otherwise — stays in the task definition, because the
release does not need it.

The `prompt` column is answer-free. It must not contain the answer value the
label denotes, content derived from that answer value, hidden entity
identifiers, or scoring data. A multiple-choice label is not answer data: the
prompt lists every label, and which one is correct is not stated.

`gold_answer` is checked against `answer_format`:

- multiple choice: `kind` is `label`, and `label` is the chosen label. The
  label's answer value is in `choices`;
- number: `kind` is `number`, and `number_text` is the exact measured or
  derived value as canonical decimal text;
- integer: `kind` is `integer`;
- yes or no: `kind` is `boolean`;
- 3D coordinate: `kind` is `point`, with exact components;
- bounding box: `kind` is `bounding_box`, with exact components;
- structured object: `kind` is `structured`, with canonical JSON text.

The release states one numeric precision, four significant figures, in its card.
A numeric answer is stored exactly and projected to that precision for display
and scoring. The default grading tolerance is half a unit in the last stated
place, so it is derived from the exact value and the release precision; it is
not a release column. A scorer that uses a numeric tolerance must centre it on
the projected gold value, not on the exact value, so it accepts exactly the
values that render as the gold answer. `same_answer` uses the same projection
(`DS-REQ-15`), and a task cannot pass construction answer uniqueness and fail
scoring.

P2 choice audit: P2 implementation
adds `choice_audit_json` for multiple-choice tasks. It records the correct
label, each distractor's error mode, and which task clue or answer step it
fails. The P0 and P1 scopes do not require this column.

Answer evidence is nested in the answer columns because the first release has
10,000 tasks. The release carries the set's size and shared answer, not the full
answer-equivalent set, so a row cannot grow with the candidate count. The full
set stays in the task definition; split it into a separate table only if a
consumer needs it in bulk.

## 5. Who consumes it

The release dataset is one artifact, but consumers read different columns:

- **Training:** reads `prompt` and the answer columns; the training recipe
  excludes the test split.
- **Evaluation:** passes only `prompt` to the LLM model; the scorer reads the
  answer columns.
- **Audit and review:** reads all columns.
- **Publishing:** the release includes answers. The held-out property comes from
  the split rule, not from hiding answer columns.

If a consumer needs a file without answers, derive a prompt-only view from the
release table. That view is a serving artifact, not the canonical release
dataset. The shipped view, the harness response interface, and the grader are
[`evaluation.md`](../implementation/evaluation.md).

## 6. One table is enough

One Parquet table is enough. Parquet supports nested lists and structs, so
prompt metadata, clue types, choices, and answer evidence do not need extra
tables.

The task reasoning step support table is a different artifact at a different
grain: one row per dimension value and task reasoning step count, not one row
per task. It stays a run input and is not part of this table.

A separate answer table is not required (`DS-REQ-21`). The release must contain
answers for
training and scoring, and the evaluation harness selects the prompt column. The
file boundary is not the leak boundary; column selection is.

A program table is not needed initially: program text repeats inside `prompt`,
and `program_id` plus `program_sha256` support grouping and split checks. Add a
program table only if the repeated text becomes a storage or review problem.
Likewise, add an answer evidence table only if answer evidence becomes too large
for one row.

## 7. Manifest

`manifest.json` records:

| Field | Value |
|---|---|
| `release_id` | `cadqarel:<sha256>` over the release inputs. |
| `schema_version` | The manifest schema version. |
| `created_at` | UTC timestamp of the export. It is not part of `release_id`. |
| `implementation_scope` | The release implementation scope; `P0` for the first release. |
| `generator_version` | The declared generator version. |
| `upstream_dataset_version` | `cache_revision` from the external dataset manifest, verbatim. |
| `external_dataset_manifest_sha256` | SHA-256 of the external dataset manifest. |
| `release_table_sha256` | SHA-256 of the `release.parquet` file bytes. |
| `external_benchmark_id`, `external_benchmark_revision`, `external_benchmark_split` | The transfer benchmark, its revision, and the declared split (R-16). P1 only; null at P0. |
| `external_benchmark_program_set_sha256` | SHA-256 of the external benchmark program set file. P1 only; null at P0. |
| `task_count`, `split_counts` | Tasks in the release, and tasks per `split`. |
| `program_family_count`, `program_family_split_counts` | CADEvolve program families in the release, and per `split`. |
| `task_reasoning_step_counts` | Tasks per `task_reasoning_step_count`. |
| `split_task_reasoning_step_counts` | Tasks per `task_reasoning_step_count` inside each `split`, so a split's step mix is auditable without the release table. |
| `distinct_cad_model_count` | Distinct `program_id` values. A CAD model is one program. |
| `distinct_answer_count` | Distinct correct answers, the same set `answer_set_sha256` hashes. |
| `answer_set_sha256` | SHA-256 over the sorted distinct correct answers. |
| `prompt_template_version`, `prompts_yaml_sha256`, `release_seed` | The template set version and file hash, and the seed `04` rendered from. |
| `balance_policy_version`, `balance_policy_sha256` | The balance policy version and file hash. |
| `checks_policy_version`, `checks_policy_sha256` | The check policy version and file hash. |
| `scope_constants_version`, `scope_constants_sha256` | The implementation-scope constants record's version and file hash. Validation provenance, excluded from `release_id`. |
| `support_schema_version`, `support_table_sha256` | Schema version and file hash of the derived task reasoning step support table that `05` checked the release against. It is not a release file. Null in a `skeleton` export. |
| `checks` | One or more rows per coverage and balance check in [`05` validate and export release](../implementation/pipeline/05-validate-and-export-release/release-checks.md). |
| `known_misses` | The `checks` misses the owner accepted, with their reasons. |
| `failure_count` | Rows in `failures.parquet`. |
| `review_ledger_sha256` | SHA-256 of the dataset release task review ledger. Null in a `skeleton` export and under a `full` policy with `review_gate: skipped`. |
| `absence_ledger_sha256` | SHA-256 of the dataset release absence ledger. Null in a `skeleton` export, which derives no absence ledger. |
| `residual_ledger_sha256` | SHA-256 of the dataset release geometry residual ledger. Null in a `skeleton` export and under a `full` policy with `review_gate: skipped`. |
| `family_split_registry_sha256` | SHA-256 of the release's family-to-split registry (`DA-8`). It pins the durable `cadevolve_program_family_id -> split` assignment the next cumulative release reads. Excluded from `release_id`. |
| `accepted_absences_sha256`, `accepted_absence_count` | SHA-256 of the owner's accepted-absence document and the number of entries it accepts. Null and 0 when no document is supplied, including every `skeleton` export. |

The manifest is not a table. It describes the release and is never passed to
the LLM model.

### 7.1 Release identity

`release_id` is `cadqarel:<sha256>` over the canonical JSON of the release
inputs:

| Input | What it pins |
|---|---|
| `generator_version` | The generator rules. |
| `implementation_scope` | Which requirement values the release implements. |
| `external_dataset_manifest_sha256` | The program pool and the upstream dataset. |
| `balance_policy_sha256` | The quota and balance policy. |
| `prompt_template_version`, `prompts_yaml_sha256` | The LLM-facing copy. |
| `release_seed` | The wording and order choices. |

The same inputs give the same id, so two runs of the same generation are the
same release. `created_at` is not an input, so re-exporting a generation keeps
its id.

The external benchmark fields are not identity inputs. They are P1 validation
provenance: the benchmark set changes no release row, only whether the transfer
overlap check passes. `05` records them in the P1 manifest and excludes them
from `release_id`, as it does the three dataset release review ledger hashes and
the family-to-split registry hash, which summarizes rows the identity already
pins. The run manifest pins the benchmark fields because they are declared run
inputs, so they are part of `run_id`
([`run-contract.md`](../implementation/run-contract.md#2-run-identity-and-the-run-manifest)).

The id names the generation, not the bytes. A table that differs while every
input matches is a generator defect: the fix is a `generator_version` bump, not
a new id. Byte integrity is `release_table_sha256`, which is a file hash and is
deliberately not the identity, because two Parquet writers emit different bytes
for the same rows.

### 7.2 Generator version

`generator_version` is a declared version string for the generator code, in the
form `cadqa-generator/<major>.<minor>.<patch>`, bumped when the generator's
behaviour changes. It is a constant in the code.

- It is not the git commit. A commit changes for docs, tests, and unrelated
  pipeline stages, and keying a release on it makes every commit look like a new
  generator.
- The component versions are what make a missed bump visible, and they stay on
  the artifacts that carry them: the graph schema version on the graph,
  `constructor_version` and `definition_schema_version` on each definition, and
  `answer_schema_version` on each release row. `05` validate and export release
  records the template and balance policy versions itself, because it also
  records their file hashes.
- A dirty working tree does not block the export. The declared version is the
  contract; the working tree is not.

A behaviour change without a version bump is a defect, and the release identity
inherits it. Recording the git commit instead would make every documentation and
test commit look like a new generator, which is the wrong trade for a dataset.

### 7.3 Answer set summary

`answer_set_sha256` is SHA-256 over the sorted, deduplicated correct answers of
the release. It uses the same answer identity as the `distinct_answer_count`
check in `05`: `(answer_format, answer_meaning, gold_answer)`. Each answer is
encoded as the canonical JSON array of those three values, with `gold_answer` in
its canonical text form. The count and the
digest therefore describe the same set.

It is not a summary of the per-row `answer_sha256` column. That column covers
the answer and the scoring fields per task; `answer_set_sha256` answers "did the
set of distinct answers change between two releases" without shipping either
table.

## 8. Dataset card

`dataset-card.md` is human-readable. Every number in it is copied from
`manifest.json`, never recomputed, so the card and the manifest cannot disagree.

| Section | Content |
|---|---|
| What this is | The dataset name, `release_id`, implementation scope, task count, and what a task asks for in one paragraph. |
| What a task is | The prompt parts, the conventions block, and that `prompt` is the user message with no system prompt or answer instruction supplied by the dataset. |
| Columns | The release table columns, that `prompt` is the only LLM-facing column, and that the answer columns are for training, scoring, and audit. |
| Counts and splits | Task count, tasks per task reasoning step count, split counts, the per-split task reasoning step distribution, distinct CAD models, and distinct correct answers. Names the test set (R-14). |
| Answer conventions | The table below. |
| Provenance | `generator_version`, `upstream_dataset_version`, the selection identity, `balance_policy_version`, `prompt_template_version`, `release_seed`, the support-table schema version and hash, and the family-to-split registry hash. |
| Known misses | Every entry in `known_misses`, with its reason, or a statement that the release has none. |
| Regenerating this release | The inputs listed under Provenance, the entry point at [`../implementation/pipeline/00-end-to-end.md`](../implementation/pipeline/00-end-to-end.md), and the step that rebuilds each artifact from them (R-18). |

The conventions block is stated as: `+x` is right, `+y` is back, `+z` is up, and
faces, edges, and vertices are those of the task's solid state (P0: the final
solid state).

The answer conventions table is required for every answer meaning present in the
release:

| Convention | The card states |
|---|---|
| Angle | Two planar faces: the angle between the outward normals, 0–180°. A planar face and a directed program axis: the angle between the outward normal and the axis, 0–180°. Two edges: the acute angle between the lines, 0–90°. A curved face has no single outward normal and is not part of an angle; a cylindrical face's axis is not an angle operand. Degrees. Parallel and perpendicular are renderings of 0 or 180° and 90° (`DS-REQ-36`), not separate values. |
| Distance | The shortest distance between the two entities' geometry, at their closest points, or from the point to the nearest point of the entity. Millimetres; 0 when they touch or intersect. Never the distance between centroids. |
| Material change | Signed: added material is positive, a cut is negative. |
| Volume of added or removed material | A positive magnitude; not signed. Only a material change is signed: added material is positive and removed material is negative. |
| Position | The point the question declares: a face area centroid, an edge length centroid, a vertex point, an added or removed material center of mass, or a solid state center of mass. A centroid is the measure-weighted center: the volume centroid (the center of mass under uniform density) for a solid state or added/removed material, the area centroid for a face, the length centroid for an edge, and the point for a vertex. The center of the bounding box is a different point and is never this answer. |
| Topology change | The signed change in the entity category the question declares. |
| Membership | Inside or outside. A point within the clear-case margin of a face surface is not used, so "on the boundary" is never an answer. |
| Answer precision | Four significant figures (`DS-REQ-14`). The gold value is stored exactly and projected to this precision for display and scoring. The precision is stated once for the release, not per task. |
| Units | No per-row unit column. CadQuery is unitless; the graph declares a measurement unit for tolerance selection, and the card states the convention once: 1 CAD unit = 1 mm, areas mm², volumes mm³, angles degrees. |

## 9. Generation pipeline

Dataset generation starts at
[`../implementation/pipeline/00-end-to-end.md`](../implementation/pipeline/00-end-to-end.md).
