# Pipeline stage 05 — Validate and export release

**Purpose:** validate the release and write the consumer artifacts.

**Input/output contract:** [`io-contracts.md`](io-contracts.md).

Consumer contract:
[`../../requirements/release-dataset-contract.md`](../../requirements/release-dataset-contract.md).
Artifact ownership: [`../artifacts.md`](../artifacts.md).
Coverage and balance checks:
[`05-validate-and-export-release/release-checks.md`](05-validate-and-export-release/release-checks.md).

## Inputs

- `ReleaseTable` from `04` render prompt and choices.
- The `RenderConfig` passed to `04` render prompt and choices.
- The `ReleaseSelection` from `03d` select release tasks. `05` filters the
  release table to its selected task ids and reconciles the rendered rows
  against that selection, so a re-selection that drops tasks cannot leave a
  stale earlier revision in the export.
- The task reasoning step support table from `03a` allocate task quotas, with
  its schema version and hash, and the `TaskQuotaPlan` that records the hash it
  planned against. This input is required by the `full` validation mode and is
  not read by the `skeleton` validation mode.
- `generator/config/<scope>/balance.yaml` and
  `generator/config/release-checks.yaml`.
- The external dataset manifest from `01e` write external dataset manifest.
- The per-program `GraphCompletenessReport` set from `02c` build CAD graph.
- The `ExternalBenchmarkProgramSet` from the release author, for the P1 transfer
  overlap check. `05` does not read it at P0 or in the `skeleton` validation
  mode. It is pinned by benchmark name, revision, split, normalization version,
  and file hash; the typed declaration is in
  [`streamlined/models/05-validate-and-export-release.md`](streamlined/models/05-validate-and-export-release.md),
  and the artifact row is in [`../artifacts.md`](../artifacts.md).
- The per-pipeline-stage failure partitions.
- The target ledger from `03b` construct task definitions.
- The run manifest, for the generator version, the release seed, the policy
  versions and hashes, the tolerance policy hash, and the
  [`scope-constants`](../scope-constants.md) version and hash.
- The owner's accepted misses, from `--known-misses` (default: none). The file
  is the small JSON control document in
  [`streamlined/models/05-validate-and-export-release.md`](streamlined/models/05-validate-and-export-release.md#knownmissinput-json);
  its entries name a report row and its reason, and `05` copies the measured
  counts from the report.
- Under the `full` validation mode, the dataset release task review ledger from
  the [dataset browser](../devtools/dataset-browser.md), read from
  `--review-ledger` (default
  `<run_dir>/05-validate-and-export-release/review-ledger.parquet`), and the
  dataset release geometry residual ledger from the residual sample tool, read
  from `--residual-ledger` (default
  `<run_dir>/05-validate-and-export-release/residual-ledger.parquet`). A
  policy with `review_gate: skipped` reads neither. `05` derives the dataset
  release absence ledger itself.
- Under the `full` validation mode, the owner's accepted-absence document from
  `--accepted-absences` (default: none). The file is the small JSON control
  document in
  [`streamlined/models/05-validate-and-export-release.md`](streamlined/models/05-validate-and-export-release.md#acceptedabsenceinput-json);
  it carries a reason and owner for each `extractor_gap` ledger identity the
  owner accepts.

## Validation modes

`05` reads `validation_mode` from `release-checks.yaml`: `full` (the default) or
`skeleton`. The validation mode is release-validation provenance, identified by
the check policy version and file hash; it changes which checks run, not which
release rows are written.

| Validation check | `skeleton` (P0-W2) | `full` (P0-W5/W6, P1) |
|---|---|---|
| Release table validation, projection rechecks, split isolation | enforced | enforced |
| Answer-freedom scan ([`DS-ADR-29`](../decisions.md#ds-adr-29--answer-freedom-is-advisory-and-the-constructor-owns-derivable-leaks)) | reported | reported |
| Failure-partition merge and count reconciliation | enforced | enforced |
| `graph_completeness` | enforced | enforced |
| `release-checks.yaml` checks | only the checks the file lists; the W2 fixture lists none | every check in the file |
| Task reasoning step support table | not read; the manifest hash fields are null | required; schema version and hash must equal the plan's |
| Review gate (task review, absence, residual ledgers) | not run; the manifest ledger hashes are null | enforced unless the policy sets `review_gate: skipped` |
| External benchmark transfer overlap (R-16) | not run | not run at P0; P1 only |

A `skeleton` export is an internal P0-W2 walking-skeleton artifact, not a
consumer release: it carries no support table, no review ledgers, and makes no
R-16 claim. `P0-W5` supplies the support table, `P0-W6` supplies the review
gate, and `P1-W2` supplies the benchmark set and the transfer overlap. The
`full` validation mode requires the support table, so it cannot silently omit a
check the skeleton skips.

The answer-freedom scan is advisory under both validation modes
([`DS-ADR-29`](../decisions.md#ds-adr-29--answer-freedom-is-advisory-and-the-constructor-owns-derivable-leaks)).
A row whose authored prompt prints the answer value is named in a warning and
the export continues. The constructor's target-clue filter, its pair-chain
check, and `shortcut_resistance` decide whether the answer is derivable; the
scan is a reviewer pointer, not a leak decision.

A `full` policy may declare `review_gate: skipped` when the review gate's inputs
cannot exist yet, as a fresh dev sample's cannot. The check rows still run and
the support table is still verified; `05` still derives and writes the absence
ledger for the browser, but none of the three ledgers block the export. It
does not read the task review or geometry residual ledger, so those two manifest
hashes are null. The derived absence ledger is review provenance, so its hash is
recorded. The policy is the declaration, not
the run mode, and a release policy that omits `review_gate` keeps the review
gate required. `--accepted-absences` is review-gate input, so naming it with
`review_gate: skipped` is an input error rather than a silently ignored
document.

## Scope

- Validate the release table schema and row counts, including the required
  `definition_sha256` that the review key uses. The table is the union of
  `04`'s revision parts; `05` deduplicates by `task_id` and keeps the highest
  revision sequence, so the exported table has one row per task.
- Check that the authored prompt text is answer-free. The prompt has parts
  ([`prompt-content.md` §1](../../requirements/prompt-content.md#1-prompt-parts)):
  the conventions block (including every conditional convention
  sentence that applies), the program text, the question, the clue list, and the
  choice list. The program text is
  input the LLM model has to reason about, and a numeric answer that happens to
  appear among the program's own literals is not a leak; the choice list is
  answer data, and `choice_pool_valid` is the check that keeps it honest. The
  checked region is the prompt with the fenced program block removed and with a
  line the choice list contributes removed, which leaves the conventions block,
  the question, and the clue list. The answer is compared by its
  canonical text; a label answer is compared by the answer value that label
  stands for, because a label is an index into the choice list and can never be
  unique in the text.
- Check that an edge or vertex target prompt states the seam rule
  ([`prompt-content.md` §1.2](../../requirements/prompt-content.md#12-seam-convention)).
  Like the frame convention, the check is fixed phrases, and both must appear in
  the conventions block before the program fence: the sentence that a seam is
  not an edge or a vertex, and the consequence that a seam is never a candidate,
  a reference, or part of an answer. A row whose prompt omits either phrase, or
  states it after the program, is refused. The candidate filter and the sentence
  ship together, so a release cannot name a curved surface's seam as an edge or
  a vertex (`graph-content.md` section 2.3).
- Check that a face–face or face–axis angle prompt states the face-angle
  convention
  ([`prompt-content.md` §1.1](../../requirements/prompt-content.md#11-conventions-block)).
  The condition is a face target with an angle answer or an angle clue; a
  row whose prompt omits the sentence from the conventions block is refused.
  The sentence defines the outward-normal reading and says a curved face is not
  part of an angle (`graph-content.md` §4). An edge–edge angle does not carry
  it, because its measure is the acute angle between the lines.
- Check that a region target prompt states the material-word definition
  ([`prompt-content.md` §1.1](../../requirements/prompt-content.md#11-conventions-block)).
  Like the seam rule, the check is a fixed phrase: a row whose prompt omits it
  is refused, so a release cannot ask for "the target added material" before
  defining added material (`DS-REQ-47`).
- Check that a `Volume` prompt over added or removed material states the
  material-volume sign sentence
  ([`prompt-content.md` §1.1](../../requirements/prompt-content.md#11-conventions-block)).
  Like the seam rule, the check is a fixed phrase: a row whose prompt omits it
  is refused. The sentence keeps a feature's positive removed volume from being
  answered as the operation's negative `Material change` (`DS-REQ-48`).
- Check that a row whose answer-equivalent count exceeds one states the
  answer-equivalent target sentence
  ([`prompt-content.md` §1.1](../../requirements/prompt-content.md#11-conventions-block)).
  Like the seam rule, the check is a fixed phrase in the conventions block: a
  row whose prompt omits it is refused. The sentence says the target is one
  representative and the answer is not a total over every matching candidate,
  so a solver cannot read the definite target phrase as the whole set
  (`DS-REQ-15`). A row with count one is not checked for it.
- Check `task_id` uniqueness and exactly one answer set per row.
- Check that every number a release row writes is plain decimal text with
  no exponent (`DS-REQ-14`): the prompt outside the program fence, every
  `choices[].candidate`, `gold_answer.number_text`, and the numeric evidence
  text a row carries. An exponent form blocks and names the row and the
  column, so a renderer that reintroduces `1e-09` cannot ship it.
- Check the release projection: recompute `prompt_sha256` from the `prompt`
  bytes, check `clue_types` and `clue_operations` against
  `clue_reduction_form_profile` (same length, same clue-type order, a known
  operation on every entry), check
  `gold_answer` against `answer_format`. A numeric gold value is exact text;
  the release precision is projected at display and scoring time, so there is no
  per-row tolerance. For a multiple-choice row, recheck the `choices` pool: at
  least five entries, labels contiguous from `A` with no repeat, candidates
  non-empty and distinct, `gold_answer.label` one of the labels, and, when the
  evidence answer is text, that label's candidate equal to
  `answer_evidence.answer_equivalent_answer`. An identity row's evidence answer
  is an entity and its candidates are the rendered choice descriptions, so that
  equality is undefined there; the identity row instead requires exactly one
  answer-equivalent entry (`DS-REQ-44`).
  Every other row has an empty `choices` pool.
  `05` does not recompute `answer_sha256`;
  `release_table_sha256` covers the answer columns.
- Recheck split isolation by CADEvolve program family on the final release
  table. `03a` assigns the split; `03b` stamps it; `04` carries it.
- Run every check listed in `generator/config/release-checks.yaml`, as the
  semantics in
  [`05-validate-and-export-release/release-checks.md`](05-validate-and-export-release/release-checks.md)
  define them, and block the export on a miss the owner has not accepted.
  The P0 policy includes the releases' per-split coverage and balance rows for
  the `test` split (`DA-6`): every supported value appears in the test split,
  and the test split's answer-format and step mixes are measured against the
  same policy as the release. The report scope is `split_test`.
- Write the family-to-split registry (`DA-8`) as
  `family-split-registry.parquet`, one row per
  `cadevolve_program_family_id` in the release with its split, sorted by family
  id. It is the durable split assignment a later cumulative release reads, so a
  released family is never moved by a new greedy balancing pass. The release
  records its SHA-256 as `family_split_registry_sha256`; the field is release
  provenance and is excluded from `release_id`.
- Aggregate the `GraphCompletenessReport` set into the `graph_completeness`
  check. A non-zero missing, orphan, or unclassified count is an enforced miss,
  and so is a report whose disposition is not `complete` (including
  `contract_gap` and `corpus_defect`).
  The same set is the observed side of `extraction_capability_coverage`, which
  blocks the export when a declared P0 extraction capability has no accepted
  graph.
- Merge the per-pipeline-stage failure partitions and reconcile the counts
  (R-19).
- At P1, check the transfer overlap against the `ExternalBenchmarkProgramSet`
  (R-16). P0 runs no transfer overlap and reads no benchmark set; the P0 release
  makes no R-16 claim. At P1, a release row whose `program_sha256` appears in
  the set is a blocking miss, and a miss names the benchmark program and the
  release tasks. The P1 same-CAD-model comparison (PRD Q7 Option B) is not part
  of `05`: it reads the CAD graph and the runtime extraction, which `05` does
  not, so it runs as a P1 audit over the release table, the graph, and the set.
  The check is a validity check, not a policy check: it is never accepted into
  `known_misses`.
- At P1, record the benchmark identity, revision, split, and program-set hash in
  `manifest.json`. `05` validates the set it reads against the run manifest
  before it runs the check. At P0 all four benchmark fields are null.
- Under the `full` validation mode, hold the review gate before export against
  the three ledgers (R-17) unless the policy declares `review_gate: skipped`.
  The dataset release task review ledger requires a current `pass` per
  distinct review predicate, answer meaning, and answer format. The dataset
  release absence ledger
  is derived from the failure partitions, the `GraphCompletenessReport` set, and
  the target ledger, and blocks on a missing key, on a capability row, or on an
  `extractor_gap` disposition the owner has not accepted. A capability row
  blocks by its existence because it is this ledger's copy of the miss
  `extraction_capability_coverage` reports, and it carries no disposition for
  the review gate to read. The dataset release geometry residual ledger requires
  the `min(pool_size, 300)` draw and no mismatch. A gap, a `defect`, an
  unaccepted `extractor_gap`, or a `mismatch` blocks the export. The owner's
  accepted-absence document is keyed by ledger identity
  `(pipeline_stage, subject_kind, subject_identity)`, carries a reason and
  owner per entry, and an entry that matches no row is an input error; it can
  accept an `extractor_gap` row only, never a capability, duplicate, or
  missing-identity row.
- Under the `full` validation mode, copy the three dataset release review
  ledgers, and the accepted-absence document when one is supplied, into the
  release as internal control documents.
- Write `release.parquet`, `failures.parquet`, `manifest.json`,
  `dataset-card.md`, and `family-split-registry.parquet`.
- Under the `full` validation mode, require the support table's schema version
  and SHA-256 to equal the ones recorded in the `TaskQuotaPlan`, and record both
  in the manifest. A mismatch is an input error and blocks the export. Do not
  copy the table into the release: the coverage and balance rows carry its
  per-cell `supported_cell` and `reason_code` instead.
- Confirm the prompt template file validates against its
  [schema](../prompt-templates.md), then record the prompt template version,
  `prompts.yaml` hash, and `RenderConfig.release_seed` in the manifest. A
  missing, extra, or untyped placeholder blocks the export.
- Record the balance policy version and `balance.yaml` hash in the manifest,
  and the check policy version and `release-checks.yaml` hash next to them.

## Language and parallelism

- **Go:** validation, manifest, and export.
- Independent validation checks are parallel per row, program, or program
  family, up to `--jobs`.
- The final release write and manifest assembly are single writer steps. The
  support-table check reads the `03a` artifact; it writes no file.
- Parallel validation results are reduced into one summary before export, sorted
  by check name, scope, and value, so the manifest hash does not depend on the
  parallel schedule.

## Failure record

Each rejecting stage appends to its own failure partition. `05` merges them into
`failures.parquet`: group by `failure_id`, sum `occurrence_count`, require the
other columns including `disposition` to agree, and sort by pipeline stage,
program, task, and reason. The schema and the merge rules are in
[`../failure-record.md`](../failure-record.md).

`05`'s own closed reason set is the validation rule that rejected the row, plus
`internal`. A rule rejection is `by_design`: the contract intends to reject a
row that fails a declared release rule. An `internal` failure is
`extractor_gap`.

`05` also reconciles the counts. For each chain step, the count entering the
step must equal the count leaving it plus the failures recorded at that step,
counted by `disposition`. A mismatch blocks the export and names the step and
the counts, because a failure row cannot report its own absence.

The program chain enters at `01b` select program pool, the active set the policy
selected, not at `01c` fetch program pool. `01c` also fetches the reserve rows,
and `01d` neither normalizes nor graphs a reserve row until `03c` promotes one
([`01c-fetch-program-pool.md`](01c-fetch-program-pool.md#reserve)), so the
fetched count is legitimately larger than the normalized count. Anchoring the
chain on `01c` failed every policy with a reserve range (`run0007`: 1,950
fetched, 1,500 normalized, 0 recorded).

`03b` is the program-to-task boundary. The program chain ends at `02c`: `01d` to
`02c` each enter programs and leave programs or one failure row. `03b` enters
programs and leaves accepted definitions; its failure rows count rejected
construction attempts, not programs, so they are not subtracted from the
program count. The task chain starts at `03b`: `03d` selects the release set
from `03b`'s accepted count, `04` reconciles its rows against the selected
count, and `05` checks the exported table against `04`'s rows. An unselected
candidate is neither a failure nor a release row, so it is not subtracted from
the selected count.

## Balance policy

`05` reads the same `generator/config/<scope>/balance.yaml` as `03a` allocate
task quotas. It does not hold balance numbers of its own.

- Validate the file: known keys only, `task_reasoning_step_share` and
  `release.splits` sum to 1 within `1e-9`, every share in `(0, 1]`,
  `release.share_tolerance` in `[0, 1)`, and `min <= max` when both are present.
- Record `version` and the file `sha256` in `manifest.json`.
- Compare the release against the file, with the checks in
  [`05-validate-and-export-release/release-checks.md`](05-validate-and-export-release/release-checks.md).
  `release.share_tolerance` and `release.distinct_answer_min` are read only
  here.

A release that departs from the requirement defaults is valid as long as it is
checked against the policy it names. The manifest makes the departure visible.

## Review gate

The review gate runs under the `full` validation mode and follows the policy's
`review_gate` field. The `skeleton` validation mode reads no ledger and copies
none, and its manifest ledger hashes are null. A `full` policy with
`review_gate: skipped` derives and writes the absence ledger but reads no task
review or residual ledger; its review and residual hashes are null.

The [dataset browser](../devtools/dataset-browser.md) selects the task sample
and records the reviewer's verdicts in the dataset release task review ledger.
A fresh run is reviewable before its release exists: the browser's `--run`
input reads the `04` rendered parts, filtered by `03d` when a selection exists,
which is the candidate table `05` will export. `05` derives the dataset release
absence ledger from its own inputs and reads the task and geometry residual
ledgers; it never renders.

A run's ledger starts empty; seeding it with rows whose task content survived
from an earlier run is the
[ledger carry step](../devtools/review-ledger-carry.md), run before export.
`05` reads whatever ledger the run owns and never carries rows itself.

A **review predicate** is one clue's clue type, clue operation, and clue
reduction form; the triple is the unit the review gate covers
([`glossary.md#review-predicate`](../../../glossary.md#review-predicate)). A
release row contributes one review predicate per task clue, zipped from
`clue_types`, `clue_operations`, and `clue_reduction_form_profile` in the same
order. A row with no clue contributes the one `none` predicate.

The review sample also covers every distinct `answer_meaning` and every distinct
`answer_format` in the release. It is not a cross product: one `pass` on a task
covers every predicate and answer value that task carries. The task reasoning
step count is not a review dimension, and the support table is not an input:
the release already contains only the rows the constructor supported, so the
review covers what the release carries rather than what the table would allow.

A predicate, answer meaning, or answer format is covered when at least one task
carrying it has a current `pass` whose `(definition_sha256, prompt_sha256)`
matches the release row. A `defect` blocks until the task is re-reviewed. The
6–10 tier task target is not part of the human review gate; the per-step
coverage and balance release checks (R-8, R-7, R-12) remain composition checks
and are not the human review (`DS-REQ-52`).

Each sampled task carries:

- the prompt text;
- the final solid state with the target and every clue-bound entity in a
  distinct colour, labelled with its clue number, in the browser's 3D view;
- the gold answer.

The reviewer checks that each highlighted entity is the one the clue names, that
the answer matches the geometry, and that the wording is clear. The interactive
scene does the work that re-deriving the task would otherwise take, and the
browser records the scene hash rather than a render file.

**Dataset release task review ledger.** `05` blocks the export unless every
review predicate, answer meaning, and answer format has a current `pass` whose
`(definition_sha256, prompt_sha256)` matches the release row. A `defect` blocks
until the task is re-reviewed. `05` reads every row. A row covers a predicate or
answer value only when its `(definition_sha256, prompt_sha256)` matches the
release row, so the `P0-W4a` sample's rows count exactly when the same
definition and prompt survive to the release.

**Dataset release absence ledger.** `05` derives the expected absence key set
from the failure partitions, the `GraphCompletenessReport` set, and the deficit
ledger, and writes one derived row per key. A missing key blocks. A capability
row blocks by its existence, because it is the ledger's copy of the miss
`extraction_capability_coverage` reports; it carries no disposition. A program
or capacity row whose upstream `disposition` is `extractor_gap` blocks unless
the owner's accepted-absence document names its ledger identity; the document
and its validation rule are in the review-gate bullet above. There is
no human verdict on this ledger: its disposition is copied from the upstream
artifact, and a capacity deficit the owner accepts is recorded in
`known_misses`, not as a review row.

`05` writes the derived ledger to
`<run_dir>/05-validate-and-export-release/absence-ledger.parquet` before it
evaluates the review gate, and copies those bytes into the release when the
review gate passes, so a blocked run still exposes the ledger to the dataset
browser. A program subject comes only from a program-unit pipeline stage (`01d`,
`02a`, `02b`, `02c`); a `03b` failure is a rejected task and is accounted for by
the target ledger. A target row whose class is `capacity_deficit` is a
`capacity` subject; every other class is a task-shape `capability` subject and
carries the class in its identity.

**Dataset release geometry residual ledger.** `05` checks that this ledger names
the run and the pinned dataset release program pool, draws at least
`min(pool_size, 300)` programs at `bound_p = 0.01`, has one row per drawn
program, and carries no `mismatch`. Any mismatch blocks; it is not waived by a
disposition. The bound is on detectable CAD graph kernel-oracle differential
mismatches, not on every defect
([`release-dataset-contract.md`](../../requirements/release-dataset-contract.md#dataset-release-geometry-residual-ledger)).

The three ledgers are internal control documents and are not consumer artifacts.
`05` copies them into the release and records their hashes.

## External benchmark program set

This input and the overlap check are P1 (`DS-ADR-19`). P0 has no benchmark set,
and the `skeleton` validation mode does not read one.

The benchmark program set is an external input (`DS-ADR-16`). It is not an
artifact of `01` external dataset ETL and it is not a pipeline stage output. The
release author builds it from the benchmark's declared split with the pinned
`01d` normalization, and at P1 with the `02a` and `02b` extraction, so its
hashes are comparable to the release. The P1 columns are the reference-side
evidence for the same-CAD-model audit, so the audit does not re-normalize or
re-execute the benchmark. The built file is not committed; the
`--external-benchmark` flag supplies its path, and the orchestrator records the
URI and the SHA-256 of its bytes in the run manifest.

`05` validates the set before the check:

- the file hash equals `external_benchmark.program_set_sha256`;
- the file's schema version equals
  `component_versions.external_benchmark_program_set_schema`;
- every row names the declared split;
- every row carries the same normalization version as
  `component_versions.normalization` in the run manifest.

A mismatch is an input error, not a miss: the pinned input is not the input the
run names. The set must cover its declared split completely; that is the
release author's obligation, and the identity, revision, split, and hash in the
manifest make it auditable. A benchmark program that cannot be normalized is
not dropped from the set, because a partially covered set cannot support the
R-16 claim.

## Manifest and dataset card

The manifest fields are in the
[release contract](../../requirements/release-dataset-contract.md) section 7,
and the card outline is section 8. `05` owns both.

- Compute `release_id` from the release inputs before writing the manifest. It
  is the release identity, so it is computed once and never patched afterwards.
- Compute `release_table_sha256` from the finished `release.parquet` file, and
  record it next to `release_id`. One is the identity, the other is byte
  integrity, and they change for different reasons.
- Record `generator_version` from the generator's declared version constant. It
  is not derived from git, and a dirty working tree does not block the export.
- Record `scope_constants_version` and `scope_constants_sha256` from the run's
  [`scope-constants`](../scope-constants.md) record. They are validation
  provenance, not generation inputs, and are excluded from `release_id`: the
  record already enters `run_id`, and it changes no release row by itself.
- Under the `full` validation mode, record `support_schema_version` and
  `support_table_sha256` from the verified `03a` artifact. They are validation
  provenance, not generation inputs, so they are excluded from `release_id` like
  the three review-ledger hashes. The `skeleton` validation mode records both as
  null.
- Under the `full` validation mode, record `review_ledger_sha256`,
  `absence_ledger_sha256`, and `residual_ledger_sha256` from the three ledgers.
  They are excluded from the `release_id` inputs: they are review provenance,
  not generation inputs, so re-reviewing a release does not change its identity.
  The `skeleton` validation mode records all three as null. A `full` policy with
  `review_gate: skipped` records the derived absence ledger hash and null review
  and residual hashes. When the owner supplies an accepted-absence document,
  record `accepted_absences_sha256` and `accepted_absence_count`; they are
  review provenance and excluded from `release_id` in the same way.
- At P1, record `external_benchmark_id`, `external_benchmark_revision`,
  `external_benchmark_split`, and `external_benchmark_program_set_sha256` from
  the validated set and the run manifest. They are validation provenance, not
  generation inputs, so they are excluded from `release_id` like the three
  dataset release review ledger hashes. A different set is a different declared
  run input and changes `run_id` (`run-contract.md`), not the release identity.
  At P0 all four fields are null.
- Copy `upstream_dataset_version` and `external_dataset_manifest_sha256` from
  the external dataset manifest. `05` does not reinterpret either value.
- Record `distinct_answer_count` next to `answer_set_sha256`: both describe the
  same sorted `(answer_format, answer_meaning, gold_answer)` set.
- Record `split_task_reasoning_step_counts`, the per-split task reasoning step
  distribution, so the test split's mix is auditable from the manifest without
  reading the release table (`DA-6`).
- Write the dataset card from the manifest. Every number in the card is copied,
  so a card that disagrees with the manifest is a defect, not a second opinion.
  The card states the per-split step distribution, names the test split, states
  the answer conventions for the answer meanings in the release from the
  resolver rules in `03b` construct task definitions, lists every accepted miss
  with its reason, and names the inputs and entry point that regenerate the
  release.

The manifest is the marker that the release is complete. `05` writes it last,
after the checks and the review gate pass, so a release directory without a
manifest is not a release. The run-level execution contract — the run manifest,
Parquet parts, pipeline stage completion markers, resume, and atomic directory
replacement — is [`../run-contract.md`](../run-contract.md). `05` writes the
release into `release/.tmp-<release_id>/` and renames it to
`release/<release_id>/`; `release/current` is replaced by an atomic symlink
rename. `release_id` names the release inputs, not the selected rows, so a plan
revision that selects a different set re-exports under the same id: the
committed directory is replaced atomically when its bytes differ and left
untouched when they agree. The release table is filtered to the `03d`
selected task ids, and 04's rendered rows are reconciled against that selection
instead of the whole candidate pool. The orchestrator writes the `05` pipeline
stage completion marker after the release directory is durable. A failed export
leaves the previous `current` and no visible `release.parquet` in a new release
directory.

## Not here

Task generation, answer resolution, choice generation, and task quota planning.
