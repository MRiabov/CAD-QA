# Missing contracts

**Status:** ephemeral audit backlog, 2026-11-20; reopened 2026-11-25 and
2026-11-27 for the P0-W2 audit. This is not a source of truth. Each entry names
an absent or contradictory contract. When the contract is written into its owner
doc, delete the entry. Open questions remain in
[`open-questions.md`](open-questions.md).

The **Product** sections are the decisions only the owner can make; they are
collected as questions at the top. The **Technical** sections are contracts a
coding agent can close from the decisions already recorded.

Each technical section opens with a work order, most unblocking first. The order
is dependency order, not importance: an entry can start once its prerequisite
lands, and the tests run alongside the milestone they cover.

Two entries are open, `MC-75` and `MC-76`, from the 2026-11-27 P0-W2
implementation pass; both need an owner decision. The 2026-11-27 P0-W2 audit
entries closed in the 2026-11-27 W2-scope pass. `MC-68`, `MC-69`, and `MC-72`
closed on 2026-11-27 in the P0-W2 test-contract pass. `MC-70` closed on
2026-11-27 with `DS-ADR-18`, and `MC-73` closed in the pair-answer oracle pass.
P1 and P2 are empty. `MC-22`, `MC-49`, `MC-50`, `MC-63`, `MC-65`, and `MC-66`
closed on 2026-11-25, and `MC-64` and `MC-67` closed on 2026-11-27. The
previously closed entries below are unchanged.

## Decisions needed from the owner

1. **Does `03b`/`04` row-level identity block W2, or does it wait?** (`MC-75`)
   The contract is settled in `DS-ADR-07`, but the code keys both pipeline
   stages on the `03a` plan part hash, so a replan recomputes every accepted
   task. The recommendation is `P0-W3`; say so if W2 must carry it.
2. **Which exit code does a `run_id` mismatch use, and does it name the
   differing input?** (`MC-76`) The run contract says 1 in §2, §7 step 3, and
   the code-1 row of §9.4, and 2 in the CLI section and the code-2 row; the
   binary always exits 2 and names both `run_id`s, never the differing input.
   The recommendation is exit 1; confirm it or name the other code.

## P0

### Product (P0)

None. Both owner questions concern how an already-accepted contract is
implemented, not a new capability.

### Technical (P0)

Work order:

1. `MC-76` — the exit code, a one-line alignment once the code is chosen.
2. `MC-75` — the identity change; it needs a new resume rule before it needs
   code.

#### MC-75 — `03b` and `04` do not implement `DS-ADR-07`

[`run-contract.md` §6](run-contract.md#content-identity-and-assignment) states
the `03b` identity as `(program_sha256, graph_identity_sha256,
task_definition_schema, constructor, construction_seed, quota_target_key)` and
says in as many words that "the `03a` plan part hash is not an input"; `04` is
keyed by `definition_sha256` and the render inputs. The orchestrator instead
hashes every prerequisite's parts into one pipeline stage identity
(`environment.pipelineStageIdentity`) and stamps that identity on every part
(`cadqa.artifact_identity_sha256`), so `03b`'s identity contains the `03a` plan
part hash and the whole `02c` parts hash, and `04`'s contains the whole `03b`
parts hash. `removeStaleParts` deletes every part whose stored identity differs,
so a replan or one changed program graph deletes and recomputes every accepted
definition and prompt.

The audit finding, with its one bare term qualified to match
[`glossary.md`](../../glossary.md), was:

> The plan says a `03b` unit is keyed by the program and graph identity, and
> the `03a` plan is not an input. The code uses one pipeline stage identity
> that includes the plan part hash and the `02c` part hash, and stores it on
> every part. A correct fix needs row-level resume (`task_id` +
> `definition_sha256`) and a rule that invalidates downstream rows when a
> forced upstream changes; without that rule, removing the prerequisite hash
> would make `03b` skip silently. I stopped rather than ship half of it.
>
> Options: defer to W4/W5 with that invalidation rule, or authorize the larger
> redesign now.

Closing it needs five pieces, none of them implemented: (a) a pipeline stage
marker identity that covers the work list and the upstream content identities,
so a replan or a graph change recomputes without invalidating accepted parts;
(b) a per-part identity that is the hash of the sorted row identities rather
than its enclosing pipeline stage identity; (c) an append-only revision part
(`shard-<nn>-<sequence>-<sha256>.parquet`) that never rewrites an accepted row;
(d) a row-level resume key for `03b` and `04` — `task_id` with a matching
content hash is accepted, a missing `task_id` is new work; and (e) the rule for
an upstream content change, where the same `task_id` appears with a different
`definition_sha256`: the later revision supersedes the earlier row for every
reader, and `05` deduplicates the union it exports.

**Recommendation:** write rule (e) into
[`run-contract.md` §6](run-contract.md#content-identity-and-assignment) now, and
implement (a) through (d) in `P0-W3`. Nothing in W2 needs to change: the current
recompute is deterministic, so a replan costs time, not correctness, and the
three-program fixture hides that cost. W3 is the first work item where the full
pool makes it visible, it already replaces the fixture pool, and it changes `02a`
depth, so the graph identity moves anyway. Until then, treat a replan as a full
`03b`/`04` recompute and add no fast loop that assumes accepted rows survive one.

#### MC-76 — a `run_id` mismatch has two exit codes and no field diagnostic

[`run-contract.md` §2](run-contract.md#2-run-identity-and-the-run-manifest)
says a recomputed `run_id` that differs from the stored value "exits 1 and names
the first field that differs", §7 step 3 repeats it, and the code-1 row of §9.4
lists "manifest mismatch". The CLI section says a `--run-dir` whose `run.json`
does not match the current `run_id` "exits 2", and the code-2 row of §9.4 lists
a `--run-dir` path "that is missing or has a different `run_id`".
`test_run_contract_manifest_mismatch` asserts exit 1 with the field name.

The binary implements neither the code-1 rule nor the field diagnostic. Both
mismatches it can detect are usage errors. A `--run-dir` whose stored `run_id`
differs from the request exits 2 with "--run-dir … has run_id X, want Y".
`ReadRunManifest` also recomputes a stored manifest against itself and raises
`ManifestMismatchError` with `Field: "run_id"` when the file is inconsistent,
which `resolveRunDirectory` maps to exit 2 as well; that check never sees the
request, so "the first declared input that changed" cannot come out of it. No Go
test exercises either path, and the name lives only in the testing doc.

No artifact changes either way: the mismatch aborts before any pipeline stage,
so every row, part, and release stays as it was. The defect is a contradictory
contract plus a diagnostic the contract promises and the code does not produce.
Exit 2 itself is not imaginary: `generator` with no arguments, an unknown flag,
and a `--run-dir` basename outside `run<NNNN>` all return it.

**Recommendation:** make exit 1 the only code for a `run_id` disagreement and
reserve exit 2 for a malformed invocation — a missing directory, a basename that
is not `run<NNNN>`, or `--new-run` with `--run-dir`. One check cannot tell "the
operator named the wrong run" from "an input changed since the run was
allocated": both are the stored `run.json` disagreeing with the recomputed
identity, and only the operator can decide which happened. Exit 2 promises a
fixable command line, which is wrong when the fix is a new run. Alongside it,
have `resolveRunDirectory` compare the request with the stored manifest field by
field and name the first difference, which is the diagnostic §2 already
promises. Then §2, §7 step 3, and the code-1 row of §9.4 stay as written, the CLI
paragraph and the code-2 row drop the `run_id` sentence,
`test_run_contract_run_directory_allocation` expects 1, and
`test_run_contract_manifest_mismatch` gets a Go test. If the owner prefers 2, §2,
§7 step 3, the code-1 row, and `test_run_contract_manifest_mismatch` change
instead, but the field diagnostic should stay either way.

## P1

### Product (P1)

None.

### Technical (P1)

None. `MC-22` closed in the 2026-11-25 geometry-required pass and `MC-49`
closed in the 2026-11-25 benchmark-program-set pass.

## Closed in the 2026-11-27 W2-scope pass

- `MC-71` — the P0-W2 `05` check set is written as the `skeleton` validation
  mode in `05`: table validation, failure reconciliation, and
  `graph_completeness` are enforced; the check file may list no checks; the
  support table and the three review ledgers are not read and their manifest
  hashes are null. The `full` validation mode adds the check suite, support table, and
  review gate. The transfer overlap and the benchmark set move to P1
  (`DS-ADR-19`), so no P0 run needs `--external-benchmark`. The W2 end-to-end
  test names the skeleton check set. The dataset browser and `05` share the task
  review ledger path `<run_dir>/05-validate-and-export-release/review-ledger.parquet`,
  exposed as `--review-ledger`; `--residual-ledger` is the matching residual
  path.
- `MC-74` — `ReleaseTable` is `[]ReleaseRow` with no `release_id` column;
  `PolicyFiles.Tolerance` is a hash-only `TolerancePolicyFileRef`;
  `ExecutionEnvironment` no longer carries `environment_id`, which the runtime
  schema derives from the environment class; and `TaskReviewLedgerRow`,
  `AbsenceLedgerRow`, and `ResidualLedgerRow` are declared in the `05` models.
  `DS-ADR-16`'s P0 check is superseded by `DS-ADR-19`.

## Closed in the 2026-11-27 P0-W2 test-contract pass

- `MC-68` — the W2 end-to-end test asserts the one-step volume row against the
  graph measurement and does not compare a golden record; golden records start at
  `03b-M2`. The stale `answer.tolerance` sentence was corrected, and the record's
  `answer_unit` was removed with the unit column.
- `MC-69` — the W2 chain runs on the committed three-row pipeline fixture pool
  from `testing/fixtures/pipeline-pool.json`, with the small-run
  `SelectionPolicy` named in the test doc. Box-with-hole is a direct
  `02c`/oracle test program, not a chain input.
- `MC-72` — the release has no `answer_unit` column; the answer identity is
  `(answer_format, answer_meaning, gold_answer)`, and no prompt renders a unit.
  The dead `label.unit` table was removed.

## Closed in the 2026-11-27 pair-answer oracle pass

- `MC-73` — pair answers have one shape. The oracles README now names the clue's
  bound reference set as the pair endpoint and lists three answer-parameter
  variants: membership point, position point, and topology category. The oracle
  schema rejects `distance_reference` and `angle_reference` and requires a
  reference-binding clue for a `Distance` or `Angle` answer.
  `box-top-bottom-distance` and `box-top-front-angle` were rebuilt with a null
  answer parameter and a clue-bound reference; the angle record also satisfies
  `DS-REQ-34` on the box-with-hole program. The contract is
  [`task-structure.md`](../requirements/task-structure.md#9-resolved-questions)
  §9 Q3 and the [`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-resolver)
  answer resolver.

## Closed in the 2026-11-27 pair-distance pass

- `MC-67` — `distance` declares its endpoint entity kinds and has a producer.
  [`graph-content.md`](../requirements/graph-content.md) §4.1 declares a face and
  an edge, and because a reference class is always a face class the emitted rows
  are face–face and face–edge; an edge–edge pair needs an edge reference class,
  which P0 does not have (`02c` Q1). `02b` captures the dense set while the state
  and CadQuery are in hand, written as `runtime_pair_distances`
  ([`02b-execute-cadquery.md`](pipeline/02b-execute-cadquery.md#pair-distances),
  [`runtime-schema.md`](pipeline/extraction/runtime-schema.md#runtime_pair_distances),
  `runtime_schema_version` v2), and `02c` copies each row as a measured `distance`
  measurement with the kernel name as its evidence rule. The cost is measured
  rather than argued: the full emitted set is 38.5 ms at the median, 185 ms at
  p90, and 811 ms at the worst of 40 sampled programs, against the 30-second
  child limit, and the specialized extrema classes are 20–3,000 times faster per
  pair than the generic dispatcher (`EX-25`). The consumer the entry did not name
  was also missing: no P0 binding joined the target to a second entity.
  `task-structure.md` §9 Q3 resolves it — a clue binds its reference set, a pair
  answer reads the nearest member, and no task narrows a second set.

## Closed in the 2026-11-27 review-ledger pass

- `MC-64` — the review gate has three ledgers. The dataset release task review
  ledger is the sampled matrix in the
  [`05` review gate](pipeline/05-validate-and-export-release.md#review-gate),
  recorded through the one human review frontend, the
  [dataset browser](devtools/dataset-browser.md). The dataset release absence
  ledger is exhaustive over every upstream absence: one derived row per absent
  program, capability, or capacity, keyed
  `(pipeline_stage, subject_kind, subject_identity)`, with the upstream
  `FailureDisposition` and its evidence; it carries no human verdict. The
  dataset release geometry residual ledger is a uniform draw from the pinned
  dataset release program pool,
  `min(pool_size, 300)` programs at `bound_p = 0.01` and 95% confidence, each run
  through the CAD graph kernel-oracle differential; any mismatch blocks. `05`
  derives the expected absence key set from the failure partitions, the
  `GraphCompletenessReport` set, and the deficit ledger, and blocks on a missing
  row or an `extractor_gap`; it blocks a short geometry residual-defect sample or
  any mismatch. The manifest records `review_ledger_sha256`,
  `absence_ledger_sha256`, and `residual_ledger_sha256`, and the three ledgers
  are internal control documents. `residual_sample.py` writes the residual
  ledger and `05` writes the absence ledger.

## Closed in the 2026-11-25 failure-disposition pass

- `MC-65` — a rejection carries a typed `FailureDisposition` in
  [`failure-record.md`](failure-record.md#failure-disposition): `by_design` is a
  rejection the contract intends at the declared scope, `corpus_defect` is
  invalid CadQuery program or a runtime result the contract excludes, and
  `extractor_gap` is a supported construct a pipeline stage failed to capture.
  Every rejecting pipeline stage's closed reason set names the disposition its
  reasons carry:
  `01d` in [`01d-normalize-programs.md`](pipeline/01d-normalize-programs.md#failures),
  `02a`/`02b`/`02c` in
  [`extraction/validation.md`](pipeline/extraction/validation.md#ast-validation)
  and [`02c-build-cad-graph.md`](pipeline/02c-build-cad-graph.md#failure-boundary),
  `03b` in
  [`a-construction.md`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#failure-reasons),
  and `05` in
  [`05-validate-and-export-release.md`](pipeline/05-validate-and-export-release.md#failure-record).
  The disposition is a function of `(pipeline_stage, reason_code)`, so it stays
  out of the dedupe key and the merge requires it to agree. `05` counts by
  disposition during reconciliation and aggregation, and the Go `FailureRecord`
  struct, validation, merge comparison, and Parquet round trip carry the column.
  The decision is `DS-ADR-17`.

## Closed in the 2026-11-25 extraction-capability-coverage pass

- `MC-66` — the must-extract capability set is `MustExtractCapability` in
  [`extraction/validation.md`](pipeline/extraction/validation.md#the-must-extract-capability-set):
  the closed P0 set of entity, relation, and measurement cells, taken from the P0
  marks of the completeness tables and never from the census. A cell is covered
  when at least one accepted program's `GraphCompletenessReport` carries it with
  `actual_count > 0`, and the report row identity is the cell identity.
  `extraction_capability_coverage` is an enforced release-scope `set_equal` check
  in [`release-checks.yaml`](../../../generator/config/release-checks.yaml) over the declared set
  and the realized declared cells; a miss blocks the export
  ([`release-checks.md`](pipeline/05-validate-and-export-release/release-checks.md#extraction-capability-coverage)).
  The census and `capability_deficit` stay a quota-planning tool. The decision is
  `EX-24`, and the support-table derivation now says that
  `no_valid_construction` does not distinguish a grammar limit from a capability
  no fixture graph carries.

## Closed in the 2026-11-25 benchmark-program-set pass

- `MC-49` — the external benchmark program set is an artifact in
  [`artifacts.md`](artifacts.md), written by the release author and identified by
  benchmark name, revision, split, normalization version, and file hash. Its
  typed declaration is `ExternalBenchmarkProgramSet` in
  [`05` validate and export release](pipeline/streamlined/models/05-validate-and-export-release.md#externalbenchmarkprogramset-parquet).
  `05` validates it against the run manifest's `external_benchmark` and blocks
  the P1 exact-text overlap; the P0 part of this rule is superseded by
  `DS-ADR-19`. The P1 same-CAD-model comparison is a graph-reading
  audit over the same set. The release manifest records the identity, revision,
  split, and hash as validation provenance excluded from `release_id`. The
  decision is `DS-ADR-16`.

## Closed in the 2026-11-25 shortcut-resistance pass

- `MC-63` — R-5 is re-scoped to P1 and measured by a `03b` quality gate, not a
  release check. `shortcut_resistance` resolves the answer dependency chain from
  the CAD graph, records the operation count and topology flag, and rejects a
  shape-required definition whose chain is below `dependency_operation_min` with
  no topology dependency. An unresolved chain is `unknown` and also rejects. The
  quality gate stores no chain, adds no `TaskDefinition` or release column, and does not
  build a symbolic CAD engine. The P0 release makes no R-5 claim; the Phase 2
  baseline measures the LLM-model consequence. `P1-W5` owns the implementation; the
  requirement is [`requirements/shortcut-resistance.md`](../requirements/shortcut-resistance.md)
  and the worked examples are
  [`requirements/views/shortcut-resistance.md`](../requirements/views/shortcut-resistance.md).

## Closed in the 2026-11-25 geometry-required pass

- `MC-22` — `geometry_required` is "at least one task reasoning step (a task
  clue step or the task answer step) depends on the built shape". The clue-only
  definition was false for a 0-clue 1-step task, contradicting the accepted
  `box-volume` and `box-membership-inside` records. `R-4` is restated the same
  way. `03b` derives the flag from `answer_meaning` and `clue_type`: an answer
  step reads the built shape for every meaning except `Identity` and
  `CadQuery workplane state`, and a clue step reads it for every clue type
  except `provenance`.
  `geometry_required_recorded` checks the stored flag against that derivation.
  The 95% floor is executable: `built_shape_share_floor` selects `value: true`,
  and the policy schema now defines `value` and `minimum_value`; the sibling
  `steps_three_or_more_share` selects `minimum_value: 3`. `box-volume` stays true
  under this dependency rule; shortcut resistance is R-5 and is measured by the
  baseline report, not by this field.

## Closed in the 2026-11-25 pair-emission pass

- `MC-50` — a reference is a set, and pair emission emits every member of a
  reference class up to one bound. `DS-REQ-37` states the rule:
  `graph-content.md` §4.1 splits pair kinds into sparse (every true pair, no
  reference restriction) and dense (each reference class within
  `max_anchor_class_size`), emits a class whole or not at all, and records the
  constant as a reference-vocabulary bound measured from the pool, provisionally
  8. `named entity` is retired in favour of **reference class**. `BindingRef`
  carries the set expression — category, the one condition the phrase names, the
  reduction form, the aggregation, and the state scope — and not a resolved
  entity, so a definition's identity does not depend on the graph's entities. The
  same pass marks `DS-ADR-04`'s graph size figures stale, requires dictionary
  encoding on the endpoint columns, fixes the pair-row sort order, and records
  the per-program assembly representation as `DS-ADR-14`.

## Closed in the 2026-11-21 run-contract pass

- `MC-29` — the run-level execution contract is
  [`run-contract.md`](run-contract.md). A run is one durable directory with a
  `run.json` manifest: `run_id`, generator and component versions, policy file
  hashes, and the run-level `TolerancePolicy`. New runs are allocated as
  `<runs_root>/run<NNNN>`; the number is local and excluded from `run_id`, and
  `generator list` reads the manifests in order. Each pipeline stage commits
  immutable Parquet parts as units complete; the part is the unit's completion
  marker, and resume reads the committed parts and skips completed units. Bulk
  state is Parquet; JSON is limited to the run manifest, pipeline stage
  completion markers, the deficit ledger, and other small or rare control
  documents. A unit is flushed when it completes, or at most every 30 seconds,
  asynchronously through one writer per pipeline stage. The contract also defines
  the shared cache, the run lock, the command-line interface, the exit codes, and
  partial-run cleanup. The run manifest and pipeline stage completion markers
  are rows in [`artifacts.md`](artifacts.md); the contract is its own document
  because it is larger than the artifact table, and `artifacts.md` keeps the
  ownership and format rows.

## Closed in the 2026-11-20 streamlined pass

- `MC-20` — `03a` allocate task quotas counts one program per `program_id`. When
  two selection rows share a `program_id`, the row with the lexicographically
  smallest `source_id` is used and its family is the program's family; the other
  row is excluded from the plan and the conflict is recorded. `01b` still keeps
  both rows for collection accounting, and one `program_id` now produces one
  family and one set of `task_id` values.
- `MC-18` — the post-execution program floor is data. `03a` records a
  `capacity_deficit` with detail `program_floor_short` when
  `usable_program_count` is below `policy.usable_floor`; `03c` promotes reserve
  programs through the slow loop, and an exhausted reserve records an
  `AcceptedMiss` that the `programs_min` check turns into a blocked export.

## Closed or merged in the 2026-11-20 pass

- `MC-41` — the construction test contract is
  `pipeline/testing/03-task-generation/03b-construct-task-definitions/README.md`: a definition tier that re-evaluates
  every validity rule the definition decides, a graph tier for pair emission,
  point probes, and the clear-case margin, and an end-to-end tier that constructs
  the golden record and compares its counts against the graph. `03b` now names
  every validity rule and owns its failure reason set, so a skipped rule is a
  visible defect rather than an absent check. Rejection fixtures are kept apart
  from coverage fixtures, so a degenerate program cannot make a support-table
  cell look supported.
- `MC-15` — multiple choice is checked against a named list of nine P0 rules and
  one P2 rule. `choice_pool` is typed and labeled at construction, so a label is
  a position and `gold_answer` is a label before the definition is hashed. The
  release table carries a `choices` column of label and answer value, so `05`
  rechecks the pool without parsing the prompt, and a label counts by the answer
  value it denotes. It absorbs `MC-24`.
- `MC-42` — the golden record is a versioned JSON file per task, defined in
  `pipeline/testing/golden/README.md` with the program, construction input,
  task description, canonical clue sequence, answer, and evidence. The first
  record is `pipeline/testing/golden/box-with-hole.json`; the `03b` Go test
  validates the format (`missing` until the constructor lands). The box-with-hole
  chain is three steps, not the plan's four: the BRep seam edge changes the
  counts, and the plan's comparison is redundant.
- `MC-11` — `04` takes `NormalizedProgram` and `RenderConfig` (the validated
  `PromptTemplateSet` plus the release `RenderSeed`). The task render seed is
  derived from the release seed and `task_id`, and the manifest records the
  release seed with the template version and file hash.
- `MC-26` — release contract section 7 is a field table with `release_id`,
  `generator_version`, `upstream_dataset_version`, the external-manifest hash,
  and the benchmark identity fields; `release_id` is `cadqarel:<sha256>` over the
  release inputs, with `release_table_sha256` kept separately for byte integrity.
  Section 8 is the dataset card
  outline, including the answer conventions. `05` owns both and writes the card
  from the manifest. The benchmark program set the fields name is `MC-49`.
- `MC-12` — `04` render prompt and choices owns the projection, and the release
  contract carries one `Carries` row per column. Answer text is copied, never
  re-serialized; `clue_types` comes from `clue_reduction_form_profile`;
  `prompt_sha256` is over the `prompt` UTF-8 bytes; `answer_sha256` is copied and
  not recomputed. `answer_schema_version` is now a `TaskDefinition` field, which
  `answer_sha256` already hashed.
- `MC-25` — `prompts.yaml` and its schema are written in `prompt-templates.md`;
  the Go `04` loader test validates the file (`missing` until `04` lands, and
  there is no Python prompt-template contract). The file carries template
  IDs, typed placeholders, and label tables in one `dataset` namespace; evaluation
  prompts are harness-owned and outside this file. `04` rejects a missing, extra,
  or untyped placeholder.
- `MC-13` — `05-validate-and-export-release/release-checks.md` lists one check
  per requirement statement, with its scope, bound, and first-release
  disposition.
  A miss blocks export until the owner accepts it into `known_misses`; a bound
  that coverage makes impossible is `superseded` rather than a miss. The
  conditional release share is one implementation, called by `03a` and `05`.
- `MC-38` — the release table carries `clue_reduction_form_profile`, and
  `support/` carries five tables including `clue-reduction-form-by-step.json`.
  `04` copies it from the definition, and `05` reads it for clue reduction form
  coverage.
- `MC-46` — dissolved. The census is a typed function of the graph, not an
  artifact: `03a` derives it and stores the union per family in
  `family_profiles`, `03b` derives it per program, and `03c` reads the plan.
  `TG-9` supersedes the sentence in `TG-6` that says `02c` emits the census.
- `MC-44` — feasibility is the constructor's output over a committed coverage
  fixture set, not an abstraction of the grammar. The contract is written in
  `task-step-support.md`, and the structural and witness tiers are in
  `pipeline/testing/00-support-tables.md`. Fixtures are programs, so no Parquet
  enters the repository. The fixture programs and `support-table.json` are
  implementation artifacts and do not exist yet.
- `MC-14` — `failure-record.md` owns the row schema, the dedupe key, the merge,
  the order, the reconciliation rule, and the aggregation. The record is one
  partition per rejecting pipeline stage, merged by `05`.
- `MC-40` — `DeficitClass` is a closed set of seven classes in `03c` resolve
  deficits, `03a` records the allocation detail instead of a class, and the
  census decides between a capability and a capacity deficit. A probe deficit
  stays local to its state; a pair that is not emitted is not a class.
- `MC-37` — the definition fields are written: `state_scope`,
  `clue_reduction_form_profile`, `answer_parameter`, and `geometry_required` are
  fields; `answer_evidence` carries `answer_equivalent_set` and `point_probe`;
  `validity_record` is typed.
- `MC-09` — canonical JSON, three hash inputs, and the provenance block are
  written in `03b`, with `TG-3` recording why assignment is excluded from
  `definition_sha256`.
- `MC-16` — dissolved. The implementation-scope filter is the support-table
  derivation: it takes `implementation_scope` from the requirement marks, so a
  value above the release scope has no row and is neither planned nor accepted.
  `03a` calls the same derivation, and `05` reads the persisted tables. No
  separate scope file or filter exists.
- `MC-48` — resolved in favour of the derivation. `03a` does not read the
  tables as data; it calls the derivation that writes them, and `TG-4` now says
  so. The plan and the QA projection cannot disagree.
- `MC-31` — the slow loop in `03c` resolve deficits includes `01d` normalize
  programs; the flow line in `00` end to end was the defect and is fixed.
- `MC-17` — reserve rows are fetched but not normalized or graphed; promotion is
  the slow loop, in `01c`, `01d`, and `03c`.
- `MC-23` — the stop rule is three rounds with a 20% growth cap and an
  `AcceptedMiss`, in `03c`.
- `MC-45` — the P1 balance row is an equal share among supported forms, in
  `task-structure.md`.
- `MC-27` — the benchmark is pinned in the manifest, in `05`, and the transfer
  comparison is PRD Q7. The entry's Q1 reference was a misnumbering; no Q1 was
  retired.
- `MC-28` — the owner reviews a P0 sample behind a blocking gate, in `05`.
- `MC-47` — a scalar target is defined as a measurement instance but is deferred;
  a measurement of an entity records the entity as the target, in
  `task-structure.md` and `03b`.
- `MC-35` — the relation row now carries `tolerance` and CAD graph evidence,
  both excluded from `relation_id`, in `graph-persistence.md`.
- `MC-43` — the named-endpoint derivation, the pair rows, and the state-size
  rejection are written in `graph-construction.md`.
- `MC-08` — the resolver table is written in `03b` construct task definitions,
  with the angle, position, material-change, and topology-change conventions.
  The dataset card now has to state them for consumers.
- `MC-39` — clue reduction form is coverage-only in P0, with one clue occurrence
  per supported form per step count and no share; `03a` allocate task quotas now
  says so.
- `MC-36` — the state entity limit is a scope constant measured once per
  implementation scope, and the rule is written in `graph-content.md` section
  4.1. The first number is produced when the P0 pool is selected, which is plan
  work rather than a missing contract.
- `MC-32` — the external manifest has no link field; the repo-wide link check
  passes.
- `MC-34` — the implementation README now lists the test contract folder and the
  streamlined folder.
- `MC-19` — merged into `MC-18`; both named the same backfill path.
- `MC-24` — merged into `MC-15`; both named multiple-choice fairness.
- `MC-10` — merged into `MC-09`; identity and provenance are one reproducibility
  contract.
