# 05 validate and export release — adversarial integration test (TDD)

**Parent:** [`../00-testing-strategy.md`](00-testing-strategy.md).

**Contract under test:**
[`../../05-validate-and-export-release.md`](../05-validate-and-export-release.md),
with the checks in
[`../../05-validate-and-export-release/release-checks.md`](../05-validate-and-export-release/release-checks.md),
the columns in
[`../../../../requirements/release-dataset-contract.md`](../../../requirements/release-dataset-contract.md),
and the merge rules in [`../../../failure-record.md`](../../failure-record.md).

This folder mirrors the authoritative `05` folder. The test contract for this
pipeline stage is here; the coverage and balance check tests are in
[`release-checks.md`](05-validate-and-export-release/release-checks.md).

## Happy-path integration test (test-first, adversarial)

`test_05_export_happy_path_adversarial` — validates and exports a small release
and asserts the artifacts read back the way a dataset consumer reads them.

**Given** a release table of 12 tasks from 4 programs in 3 families, with 10 in
train, 1 in validation, and 1 in test, and at least one row per answer format. A
`release-checks.yaml` fixture with `validation_mode: full` names three checks:
one enforced and passing, one reported and missing, and one not applicable. An
external dataset manifest, the task reasoning step support table with its schema
version and hash, a `TaskQuotaPlan` that records the same support hash, a fixed
generator version, the three failure partitions, a target ledger, and dataset
release task review, absence, and geometry residual ledgers that meet the review
gate. No external benchmark set is supplied: it is a P1 input.

**When** `05` validates and exports.

**Then** assert the artifacts:

- `release.parquet` has 12 rows, every column the contract marks required, and
  unique `task_id`; every row's `definition_sha256` equals the definition it
  projects, so the review ledger can join it;
- `prompt_sha256` matches the test's recomputation from `prompt` for every row,
  and the answer-freedom scan records, but does not refuse, a row whose authored
  prompt prints the answer (`DS-ADR-29`);
- `clue_types` equals the clue type sequence of `clue_reduction_form_profile`,
  and `clue_operations` has the same length and order with every entry in the
  closed clue-operation vocabulary;
- every multiple-choice row has at least five entries, labels contiguous from
  `A`, candidates non-empty and distinct, `gold_answer.label` among the labels,
  and, when the evidence answer is text, that label's candidate equal to
  `answer_evidence.answer_equivalent_answer`; an identity row instead requires
  exactly one answer-equivalent entry (`DS-REQ-44`);
- every other row has an empty `choices` pool;
- each CADEvolve program family appears in exactly one split;
- `failures.parquet` groups by `failure_id`, sums `occurrence_count`, keeps the
  other columns including `disposition` equal, and is sorted by pipeline stage,
  program, task, and reason;
- the counts reconcile at every chain step: the count entering equals the count
  leaving plus the failures recorded there, and the step reports those failures
  by disposition; the task chain passes through `03d`, so `04` reconciles
  against the selected count rather than the constructed count, and an
  unselected candidate is neither a failure nor a release row; the program
  chain enters at the `01b` selected active set, so a policy with a reserve
  range and a fetched count above the selected count
  reconciles (`TestReserveRowsDoNotBreakFailureReconciliation`), while a program
  that leaves a step with neither a row nor a failure blocks
  (`TestLostProgramWithoutFailureRowFails`);
- `manifest.json` carries `release_id` as `cadqarel:<sha256>` over the release
  inputs, `release_table_sha256` over the finished file bytes, the declared
  `generator_version`, `upstream_dataset_version` and
  `external_dataset_manifest_sha256` copied verbatim, the balance and check
  policy versions and hashes, the prompt template version and `prompts.yaml`
  hash, the release seed, the support-table schema version and hash, and the
  support schema version and hash equal the plan's;
- the manifest's four benchmark fields are null, because P0 reads no benchmark
  set;
- the manifest records the hashes of the dataset release task review ledger, the
  dataset release absence ledger, and the dataset release geometry residual
  ledger, and the three ledgers are copied into the release as control
  documents;
- the dataset release absence ledger accounts for every program failure, every
  zero-count `MustExtractCapability` cell, and every target-ledger row with a
  remaining count;
- the dataset release geometry residual ledger has one row per drawn program and
  meets the `min(pool_size, 300)` size;
- the manifest's `checks` rows are sorted by check name, scope, and value, so a
  different parallel schedule produces the same bytes;
- every coverage and balance row carries the cell's `supported_cell` and
  `reason_code` copied from the support table, so a miss names whether the cell
  is feasible;
- the release directory has no `support/` directory;
- every number in `dataset-card.md` equals the manifest's value;
- `manifest.json` is the last file written, so a directory without it is not a
  release.

`test_05_multiple_choice_pool` — five doctored pools each block and name the
check: a repeated answer value under `same_answer`, a gap in the labels, a label
outside `A` to `G`, a gold label absent from the pool, and a correct label whose
value disagrees with the evidence set.

`test_05_answer_freedom` — the answer-freedom scan covers the frame line, the
question, and the clue list, and not the program text or the choice list. A
numeric answer that is one of the program's literals passes; the same value in
the question or in a clue line returns an advisory naming the row, and the
export continues (`DS-ADR-29`). An answer of `12` does not match a `120` in the
text. A multiple-choice row passes with its gold label and value in the choice
list; a question that states the choice value behind the label returns an
advisory. A prompt with no fenced block is checked whole, so the rule does not
depend on the shell always rendering a program.

`test_05_answer_hash_is_not_recomputed` — changing a non-answer column leaves
`answer_sha256` unchanged, and changing the answer text changes
`release_table_sha256` while leaving `answer_sha256` unchanged. A second answer
serializer in `05` would break the first assertion.

`test_05_plain_decimal_text` — a row whose prompt states `1e-09`, whose
`choices[].candidate` is `2.238e+04`, whose `gold_answer.number_text` is
`1.235e-05`, or whose evidence margin is exponent form blocks and names the row
and the column; the same row with `0.000000001`, `22380`, `0.00001235`, and a
plain margin exports. The check runs in `skeleton` mode too, because it is a
release table rule, not a policy check.

`test_05_release_id_is_stable` — a re-export over the same inputs keeps
`release_id` and changes only `created_at`; a changed `release-checks.yaml`
version changes the recorded checks policy version and hash but not
`release_id`. The test recomputes the id from the documented inputs.

`test_05_per_split_checks` — a test split missing one supported clue type
blocks at scope `split_test`; a test split whose step mix omits a step count
blocks through the per-split `share_target`, even though the per-split coverage
union passes; the same rows at release scope pass. The report carries one row
per requested split and no `split_train` row when `splits: [test]` narrows it.

`test_05_known_misses` — an entry in the `--known-misses` document accepts the
matching enforced miss, and the manifest copies the report's measured counts and
bounds; an entry with no reason or no owner is a usage error; an entry naming no
enforced miss, or matching a `reported`/`deferred` row, blocks as an input
error.

`test_05_family_split_registry` — the release has
`family-split-registry.parquet` with one row per family, sorted by family id,
each carrying the split the release row carries; the manifest records its hash;
a re-export over the same inputs writes the same bytes. A family split across
two splits is already a release-table defect, so the registry cannot hide it.

`test_05_dataset_card` — every number in `dataset-card.md` equals the manifest
value; the card carries the per-split task reasoning step distribution, names
the test split, states an answer convention for every answer meaning in the
release, lists every known miss with its reason, and names the regeneration
inputs and entry point.

`test_05_answer_columns` — the typed answer columns (`answer_format`,
`answer_meaning`, `gold_answer`, `scoring_rule`, `choices`, `answer_evidence`,
`answer_sha256`) survive a Parquet write and read unchanged,
and the grader scores the same row's gold answer as `correct` and a near miss as
`incorrect`. This pins the answer-column review: the consumer columns are the
ones the grader reads.

**TDD pin:** pins the projection rechecks, the choice-pool recheck, split
isolation, the failure merge, the count reconciliation, the manifest fields, the
sorted check rows, the validation-mode check set, the three review gates, and
the manifest-last rule before `05` exists.

## Failure-mode tests

- `test_05_missing_column` — a release table without
  `clue_reduction_form_profile` blocks and names the column; no manifest is
  written. The same test covers a `clue_operations` sequence that does not
  match the clue count.
- `test_05_count_mismatch` — a step with 10 entering, 8 leaving, and 1 failure
  blocks and names the step and the three counts, because a failure row cannot
  report its own absence.
- `test_05_selection_reconciliation` — a candidate pool of 12 with 10 selected
  renders and exports 10 rows, and the two unselected candidates produce no
  failure; a selection count above the constructed count blocks.
- `test_05_validation_mode_checks` — a `skeleton` policy with no checks, no
  support table, and no ledgers exports, and a non-zero `graph_completeness`
  count still blocks. The same inputs with `validation_mode: full` block as
  missing required inputs.
- `test_05_review_gate` — a release missing one answer format, one answer
  meaning, or one review predicate blocks, and a `defect` verdict records its
  note and blocks. A `pending` verdict is not an approval, a review whose
  `(definition_sha256, prompt_sha256)` key no longer matches the release row
  does not cover it, and a later pass supersedes an earlier defect for the same
  key. One pass covers every predicate and answer value the task carries, and
  two tasks at the same step count need no review tier beyond the one predicate
  and answer value they share. A row with no clue requires only the `none`
  predicate.
- `test_05_skipped_review_gate` — a `full` policy with `review_gate: skipped`
  runs its check rows and exports with no task review or residual ledger, writes
  the derived absence ledger, and records its hash with null review and residual
  hashes; the same policy with an accepted-absence document is an input error.
- `test_05_absence_ledger_gap` — a program failure with no absence row, a
  zero-count capability cell with no row, and a target-ledger row with a
  remaining count and no row each block; a capability row blocks by its
  existence, an `extractor_gap` program or capacity row blocks, and the ledger
  carries no human verdict column. The owner's accepted-absence document
  removes the blocker of a matching `extractor_gap` row and keeps the row; an
  entry that matches no row, or a capability, duplicate-program, or
  missing-identity row, is an input error.
- `test_05_residual_sample_short` — a 299-program draw from a pool of 300 or
  more blocks; a full census passes; any `mismatch` blocks, and the ledger has
  no disposition column to waive it. A ledger naming another run, another
  release, or a pool smaller than the release's program set blocks.
- `test_05_region_material_definition` — a region-target row whose prompt omits
  "Added material is the material a CadQuery operation's result contains" blocks
  and names the material definition; a prompt that still carries the earlier
  circular sentence blocks the same way; the same row with the paragraph
  passes, and a non-region target is not checked for it.
- `test_05_material_volume_sign_convention` — a feature or region row whose
  `answer_meaning` is `volume` and whose prompt omits "The volume of added or
  removed material is a positive magnitude" blocks and names the material-volume
  sign convention, whether the sentence is absent or stated after the program;
  the same row with the sentence in the conventions block passes; a solid-state
  volume row and a non-volume row are not checked for it.
- `test_05_face_angle_convention` — a face-target row with an angle answer or an
  angle clue whose prompt omits the face-angle convention blocks and names it;
  the same row with the sentence in the conventions block passes; a face row
  with no angle clue or answer, and an edge–edge angle row, are not checked for
  it.
- `test_05_answer_equivalent_convention` — a row whose answer-equivalent count
  is two and whose prompt omits the answer-equivalent target sentence blocks and
  names the convention; the same row with the sentence in the conventions block
  passes; a row with count one is not checked for it.
- `test_05_no_partial_release` — a block after `release.parquet` is written
  leaves no `manifest.json` and no `dataset-card.md`, so the directory is not a
  release.
- `test_05_support_table_mismatch` — a support table whose hash or schema
  version differs from the plan's blocks as an input error before any check
  runs.

## Pool verification (pre-release)

`05`'s `full` mode is wired as of `P0-W6c`, so the absence derivation also has
a synthetic full-export test in the Go suite, and the real-run replay exercises
the same derivation over a pool run. The pre-release derivation check skips when
the run directory is absent, because run state is repository-external:

```bash
CADQA_W3C_RUN_DIR=runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002 \
CADQA_W3C_ABSENCE_OUT=runs/manual_verification/p0-w3c-absence/absence-w10 \
  (cd generator && go test -count=1 \
    ./internal/stages/05-validate-and-export-release/ \
    -run TestAbsenceLedgerOverPoolRun)
```

`TestAbsenceLedgerOverPoolRun` derives the ledger from the run's failure
partitions and `GraphCompletenessReport` set, and asserts the invariants the
contract fixes: one program row per failure record, a reason on every program
row, every declared must-extract cell realized, one blocker per `extractor_gap`
row, and a blocked ledger exactly when an `extractor_gap` row exists. The
failure distribution is not pinned because it belongs to the pool run, not to
the code. With `CADQA_W3C_ABSENCE_OUT` set it writes `absence-ledger.parquet`,
which is the file the dataset browser reads. The 2026-11-30 derivation produces
284 program rows and 19 `extractor_gap` blockers.

The derivation's unit tests are `TestAbsenceLedgerRecordsEveryRejectedProgram`,
`TestAbsenceLedgerBlocksAnExtractorGap`,
`TestAbsenceLedgerCapabilityCellWithoutGraph`,
`TestAbsenceLedgerRequiresEveryDeclaredCell`,
`TestAbsenceLedgerDuplicateProgramFailureBlocks`,
`TestAbsenceLedgerIgnoresTaskFailures`, and
`TestAbsenceLedgerCapacityFromDeficit`. The full-mode review gate's tests are
`TestReviewGateRequiresACurrentPassForEveryCell`,
`TestReviewGateDefectBlocksAReleaseRow`,
`TestReviewGateStaleKeyDoesNotCoverTheRow`,
`TestReviewGateLatestVerdictWins`,
`TestReviewGateSixToTenTierCountsTasks`,
`TestAcceptedAbsenceWaivesAnExtractorGapRow`,
`TestAcceptedAbsenceRejectsACapabilityRow`,
`TestAcceptedAbsenceMatchingNoRowIsAnInputError`,
`TestAcceptedAbsenceRequiresReasonOwnerAndUniqueKey`,
`TestResidualLedgerAcceptsACleanDraw`,
`TestResidualLedgerShortSampleBlocks`,
`TestResidualLedgerMismatchBlocks`,
`TestResidualLedgerRejectsAnImpossibleDraw`, and
`TestResidualLedgerNamesTheRunReleaseAndPool`. The end-to-end wiring is
`TestRunFullExportWritesTheThreeReviewLedgers` and
`TestRunFullExportBlocksWithoutAReviewPass`: the first exports a small release
with all three ledgers and checks the manifest hashes and artifact copies, the
second removes the pass and asserts no manifest is written, and
`TestRunFullExportRecordsAnAcceptedAbsence` waives an `extractor_gap` row and
checks the accepted-document hash, count, copy, and retained ledger row.

The dataset release geometry residual ledger is written by
[`residual_sample.py`](../../devtools/residual-sample.md), not by `05`, and has
its own test contract. A pre-release run does not produce it.

### Release-check pass over a real release

The production policy also runs over a real release without the `full` export
gate, so the W6b checks are exercised before the review gate lands:

```bash
CADQA_W6B_RUN_DIR=runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002 \
  (cd generator && go test -count=1 \
    ./internal/stages/05-validate-and-export-release/ \
    -run TestReleaseChecksOverPoolRun -v)
```

`TestReleaseChecksOverPoolRun` reads the release table, the `03a` support table,
and the `02c` completeness set, evaluates `release-checks.yaml` with every
disposition reported, and logs every enforced miss for the owner's known-miss
decision. It asserts that every listed check emits a row and the report is
sorted; a miss is data, not a test failure. Over today's current-rule-set
`run0002` (6,803 tasks, 1,216 accepted graphs) the production policy emits 172
rows and 51 enforced misses; the larger earlier `run0007` (8,132 tasks, 1,214
accepted graphs) emits 168 rows and 48. Both runs are partial plan passes, not
release-ready: below the 10,000-task floor, far from the answer-format and step
mixes, missing the six derived capability cells because `02c` does not write
`derived_rows` yet, and with test-split gaps. That is the contract working;
each row is the owner's known-miss or replan input.

`TestReplay05FullOverPoolRun` runs the whole pipeline stage `05` over the same
run into a temporary release root. It asserts that `05` refuses the release at
the check gate and writes no manifest, so the replay pins the blocking path on
real data without a release-ready run. The named run predates the required
`definition_sha256` release column, so the replay patches that column from the
`03b` definitions before it calls `05`; it does not rewrite the run. The
recorded table and row evidence are in
[`w6b-release-check-pass.md`](../../../../../plans/nov/30/w6b-release-check-pass.md).

## P1 transfer overlap (not P0)

These tests run only at P1, when the release reads an external benchmark set.

- `test_05_transfer_overlap_p1` — a benchmark program's exact normalized text in
  the release blocks, naming the benchmark program and the release tasks; the
  same family with different text does not block.
- `test_05_benchmark_set_mismatch` — a file whose hash differs from
  `external_benchmark.program_set_sha256`, a schema-version mismatch, a split
  other than the declared one, and a normalization-version mismatch each block
  as an input error before the check runs; no manifest is written.
- `test_05_benchmark_provenance` — the manifest records the benchmark identity,
  revision, split, and program-set hash, and `release_id` does not change when
  only the benchmark set changes.

## What this does not prove

- That the prompt renders correctly. That is
  [`../04-render-prompt-and-choices.md`](../04-render-prompt-and-choices.md).
- That the plan is balanced. That is
  [`../03-task-generation/03a-allocate-task-quotas/README.md`](../03-task-generation/03a-allocate-task-quotas/README.md).
- That the release trains well. That is a training experiment.
- That the transfer overlap finds a benchmark program at P0. P0 runs no
  overlap check; the P1 same-CAD-model audit reads the CAD graph, so it is not
  part of `05` either. `05` proves the P1 exact-text check only when P1 supplies
  the set.
