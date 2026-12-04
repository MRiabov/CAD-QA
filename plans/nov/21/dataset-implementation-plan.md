# Dataset implementation plan — 2026-11-21

**Status:** working plan, updated 2026-12-01 against commit `6bb9b93`. The P0
implementation items are closed: `P0-W2` through `P0-W6d` are done, and the 19
extractor-gap rows from `P0-W3c` remain owner-waived. `P0-W7` (the first P0
release) is open and blocked on the P1 balance module: the P0 release cannot yet
realize and sample every target category — `operation` is the current example —
so the release sign-off waits on the mix the balance work spreads. The owner
deferred the full `P0-W4a` definition review on 2026-11-28 after a partial scene
check; the waiver is recorded in the W4a section, and the deferred review closed
through the W6a/W6c checkpoints. The contract close-out that preceded `P0-W2` is
documentation work recorded in the owner docs, not a work item in this plan.

On 2026-12-01 the owner recorded that the deliverable is the dataset submission
due 2026-12-04, with no LLM model training and no transfer evaluation. That
retires the training-only P1 items and reprices the rest; the decision and the
resulting item states are in
[Submission scope — dataset only](#submission-scope--dataset-only-2026-12-01).

This document owns the order in which the replacement dataset generator is
built, keyed by the requirement scope each work item implements. It does not own
any contract: every change it schedules is written into the owner document named
in the tables below. Each pipeline stage contract is owned by
[`docs/dataset/implementation/pipeline/`](../../../docs/dataset/implementation/pipeline/00-end-to-end.md),
the file layout by
[`file-trees.md`](../../../docs/dataset/implementation/file-trees.md), and the
execution rules by
[`run-contract.md`](../../../docs/dataset/implementation/run-contract.md).

It exists because three fragments implied three different orders:
`file-trees.md` §Bootstrap order is bottom-up per pipeline stage,
`plans/nov/19/03b-task-construction-design.md` §Milestones is depth-first inside
`03b` only, and `plans/nov/21/dataset-architecture-audit.md` §Recommended
pre-implementation order is about documents, not code.

This is an implementation plan. Documentation and contract edits are not work
items here: a contract or decision must already exist in its owner document
before a work item starts, and a missing contract blocks the item rather than
becoming a documentation task in this plan. The contract close-out recorded
below is a prerequisite, not a work item; `P0-W1` is only its historical name.

## Scoping rule

`P0`, `P1`, and `P2` are the requirement scopes in
[`PRD.md` section 8](../../../docs/dataset/requirements/PRD.md#8-size-and-mix-of-the-benchmark-dataset-release)
and
[`DS-ADR-01`](../../../docs/dataset/implementation/decisions.md#ds-adr-01--p0p1p2-are-implementation-order-not-task-labels):
implementation order for requirements and generation inputs. This plan is keyed
by them and by nothing else.

- `P0` is the first release: task reasoning steps 1–5, the P0 task vocabulary,
  and the P0 checks. It ends with a release that meets the PRD's P0 targets or
  records each miss as a `known_miss`.
- `P1` adds the 6–10 tiers behind the
  PRD section 6.1 release gate, the P1 task vocabulary, cumulative split
  preservation, the P1 balance bounds, and publication. It is the primary
  submission path and does not wait for the P0 release; `P0` is the safety-net
  deliverable. See
  [Submission scope](#submission-scope--dataset-only-2026-12-01).
- `P2` may never execute.

Work items are numbered `P0-W2`–`P0-W7`, `P1-W1`–`P1-W7`, and `P2-W1`–`P2-W7`.
`P0-W1` is the historical name of the closed contract close-out and is not a
work item. `W` is a work item and the number is dependency order within the
scope. The suffix is deliberately not `T` or `M`: `task` already means a CAD-QA
dataset task (`task_id`, `TaskDefinition`), and `M` is the `03b-M1`–`03b-M5`
milestone series inside `03b`.

A lower-case letter suffix (`P0-W3a`) is a checkpoint inside one work item: it
has its own pass condition and, where the owner is in the loop, its own review
artifact. It is not a new requirement scope, and the parent number stays fixed
so existing references to `P0-W3`–`P0-W7` remain valid.

The project schedule is a different axis: `Phase 0`–`Phase 6` in
[`docs/development-plan.md`](../../../docs/development-plan.md) are the research
plan over months. `Phase 1` consumes the `P0` work list and then the `P1` work
list; the later phases consume the release. `Phase N` is a schedule phase and
`PN` is a requirement scope, so they are never the same number space.

## Naming the batches

A batch has a stable code and a spoken name. The code is the key: it never
changes, and it is what tables, the coverage matrix, and other documents cite.
The name is what a person reads and says.

| Code | Fully qualified name |
|---|---|
| `P0-W2` | Walking skeleton: one release row per fixture program |
| `P0-W3a` | Extraction and execution depth on a 100-program slice |
| `P0-W3b` | Graph completeness and oracle calibration on the full program pool |
| `P0-W3c` | Absence, rejection, and residual accounting |
| `P0-W4a` | Clue search and the first golden records (`03b-M2`) |
| `P0-W4b` | Full P0 task vocabulary, multiple choice, and yield (`03b-M3`) |
| `P0-W5` | Quota allocation and deficit accounting (`03a`, `03c`) |
| `P0-W6a` | `04` full projection: prompts and choices |
| `P0-W6b` | `05` full validation and release contracts |
| `P0-W6c` | Review queue, ledgers, and the export gate |
| `P0-W6d` | Evaluation material and grader |
| `P0-W7` | First P0 release: tag, manifest, and sign-off |
| `P1-W1` | Reasoning-step tiers 6–10 behind the PRD section 6.1 release gate |
| `P1-W2` | External benchmark program set and transfer overlap audit |
| `P1-W3` | Cumulative releases and P1 balance bounds |
| `P1-W4` | License, attribution, and publication |
| `P1-W5` | Shortcut-resistance quality gate over the answer dependency chain |
| `P1-W6` | P1 task vocabulary: aggregation and provenance |
| `P1-W7` | Multi-step references |
| `P2-W1` | Near-miss multiple-choice distractors (`Q6`) |
| `P2-W2` | Arbitrary Python control flow in P-tier programs |
| `P2-W3` | Kernel-assisted evaluation upper bound |
| `P2-W4` | Per-cell verified extraction oracles |
| `P2-W5` | Perturbation-robust gold queries |
| `P2-W6` | Seam-artifact edge and vertex filter |
| `P2-W7` | Operation target and signed effect answers |

The name has no short form. "Full-pool completeness" is not a name: it does not
say what is complete or which pool, and the reader has to ask. Say graph
completeness and oracle calibration on the full program pool. A name that is
ambiguous with another batch is replaced with a longer one, never abbreviated.

An agent reports to the owner by name, with the code in parentheses on first
mention:

- in chat, a checkpoint note, or a handoff: "Graph completeness and oracle
  calibration on the full program pool (`P0-W3b`) is done; the full pool
  reconciles.";
- in a commit subject: `P0-W3b — graph completeness and oracle calibration on
  the full program pool: ...`;
- never a bare code. "w3b", "W6d", or "the W4 track" is a reporting defect: the
  owner cannot act on a label that does not say what the batch is.

The code alone is allowed in the work list, the coverage table, the `03b`
milestone mapping, and cross-document references, where the table supplies the
name. Every work-list Goal cell opens with its batch's name, so the name and the
work list cannot drift.

## Ordering inside P0

**A vertical walking skeleton first, then DAG-order depth, with `02` and `03b`
concurrent.**

Neither a pure DAG order nor hardest-first is right, because the DAG has two
independent risk poles and strict DAG order serializes them:

| Risk | Where it lives | What it decides |
|---|---|---|
| Technical | `02a`/`02b`: CadQuery/OCP execution, entity identity, topology, tolerance | Whether the graph can be built at the stated cost and precision |
| Design | `03b`: construction, uniqueness, clue search, answer equality | Whether 10,000 unambiguous tasks exist at all |

DAG order answers the second question last, which is the project-scale version
of the failure recorded in
[`plans/nov/20/vocabulary-scope-risk.md`](../20/vocabulary-scope-risk.md):
breadth-first work with no feedback signal. Hardest-first alone is also wrong:
`03b` cannot be debugged without a graph and a release row, and `02b` built
without a consumer produces graph fields nothing reads.

The DAG is still the right *filling-in* order: the skeleton is one pass through
every pipeline stage, then each track deepens in dependency order. Extraction
and execution depth on a 100-program slice (`P0-W3a`) and clue search and the
first golden records (`P0-W4a`) run concurrently because `03b`'s input contract
(the graph tables and the runtime schema) is already fixed, so it can be built
against golden fixtures and graphs from a handful of programs. Start `P0-W3a`
first and `P0-W4a` roughly a week later, so `02c`'s schema is real before `03b`
depends on it.

## P0 work list

| Work item | Requirements | Goal | Pass condition | State |
|---|---|---|---|---|
| `P0-W2` | R-18, R-19 | Walking skeleton: one release row per fixture program | `test_pipeline_end_to_end` green on the fixture pool; a rerun is a no-op with byte-identical output | Closed; the two oracle records remain `proposed` calibration data (`P2-W4`) |
| `P0-W3a` | R-1, R-4, R-19 | Extraction and execution depth on a 100-program slice: AST, CadQuery runtime, CAD graph, census | Extraction validation and persistence tests green on the slice; per-program time and memory recorded | Done 2026-11-28; owner `pass`, merged as `09bebd2` |
| `P0-W3b` | R-1, R-4, R-19 | Graph completeness and oracle calibration on the full program pool: the expected-relation table, the per-program report, and the calibration sample | Full pool reconciles; completeness report has no unexplained row; every declared must-extract cell is realized by at least one accepted graph | Done 2026-11-28; full pool reconciles 1,311 graphs / 157 runtime / 28 AST / 4 graph rejections of 1,500, zero unexplained completeness rows, all declared cells realized; the hard-geometry oracle sample is calibration evidence, open for `P2-W4` |
| `P0-W3c` | R-19 | Absence, rejection, and residual accounting | Every absence has a ledger row and blocks where the contract says; residual sample meets the release bound | Done 2026-11-30 for the accounting contract — the current pool ledger accounts for all 284 failure rows with 19 `extractor_gap` blockers (12 `missing_state`, 5 `fingerprint_collision`, 2 `internal`), and the `v2` residual sample is 300/300 clean over the 1,216-program release pool at `cadqa-graph-rules-w10`; the `03b` deficit ledger is derived at scale (2,653 construction deficits, all `no_request`); the owner waived the 19 rows on 2026-11-30 (1.3% of 1,475 programs, inside the 5% budget), and `P0-W6c`'s gate reads the accepted-absence document; the full-mode wiring and the review gate are `P0-W6c` |
| `P0-W4a` | R-1, R-2, R-4, R-6–R-9, R-15, R-17, R-19 | Clue search and the first golden records (`03b-M2`): construction plumbing, the `TG-10` rules, and the owner definition gate | Golden records match; property tests hold; owner accepts 15–30 definitions | Deferred 2026-11-28 — the owner waived the full definition review after a partial scene check; `P0-W4b` may proceed, and the deferred review moves to the W6a/W6c checkpoints |
| `P0-W4b` | R-1–R-4, R-6–R-9, R-15, R-17, R-19 | Full P0 task vocabulary, multiple choice, and yield (`03b-M3`) | Every matrix row carries a verified oracle, the constructed golden record, or a recorded deferral; property tests hold; limits measured; yield measured | Closed 2026-12-01 — vocabulary, property tests, limits, and yield measured; the five records and the two rejected records are review history; `Identity` and `Multiple choice` are carried by the `P0-W6a` constructed golden record. The 2026-12-02 region rejection leaves the CadQuery profile and region rows uncovered, so whether the item reopens is the open question `P0-W4b closure with uncovered rows` |
| `P0-W5` | R-7–R-10, R-13, R-15 | Quota allocation and deficit accounting (`03a`, `03c`) | A planned release over the real pool with reconciled counts and a deficit ledger | Closed 2026-12-01 — the support table, the plan projection, the deficit ledger, the `03c` fast and slow loops, and the real-pool plan revision are implemented; the full-pool plan cost is measured and fixed (`03a` census bounded and filtered, `O9` of the nov-28 rerun plan) |
| `P0-W6a` | R-6, R-7, R-17 | `04` full projection: prompts and choices | Prompt and choice tests pass; the constructed identity golden record carries `Identity` and `Multiple choice`; sample row is answer-free | Closed 2026-12-01 — clue, reference, provenance, and choice-description rendering and their tests landed; the constructed identity golden record is pinned and compared; the owner's pool review against `prompt-content.md` §5 closed with the item |
| `P0-W6b` | R-1–R-4, R-6–R-10, R-13–R-15, R-17–R-19 | `05` full validation and release contracts | Every P0 check green or `known_miss`; export blocks on an extraction gap | Closed 2026-12-01 — the checks landed, the pass condition is met, and the `full` export path is wired by `P0-W6c` |
| `P0-W6c` | R-14, R-17, R-19 | Review queue, ledgers, and the export gate | Missing review cell blocks export; absence and residual ledgers reconcile | Closed 2026-12-01 — browser queue, clue colours, `pending`, ledger views, review-coverage view, and ledger carry landed; `04` carries `definition_sha256`; `05` reads all three ledgers and the accepted-absence document, writes the absence ledger before the review gate, and the orchestrator accepts `full` |
| `P0-W6d` | R-1–R-3 | Evaluation material and grader | Grader scores a gold row and a near-miss correctly | Closed |
| `P0-W7` | R-14, R-17–R-19 | First P0 release: tag, manifest, and sign-off | Tagged release revision and run manifest; the release is the safety-net submission artifact | Open — the operation target is deferred to P2 (`DS-REQ-54`), so the remaining blocker is the mix, not that category; sign-off waits on the P1 balance module (owner target 2026-12-02) that spreads the mix |

State is as of 2026-12-01. The P0 implementation items are closed: `P0-W2`
through `P0-W6d` are done, and the contract close-out that preceded `P0-W2` is
documentation work recorded in the owner docs, not a work item in this plan.
The two extraction-graph oracles W2 named remain `proposed` calibration data;
per-cell verification is `P2-W4`. `P0-W3` is done: `MC-75`'s row-level resume
landed in `aab1512`, and `P0-W3a` started with the 02a allowlist and call
contract, the point-probe rule (`EX-26`), and the fixture sets. CadQuery
selector capture in `02b` now
evaluates selectors at their call point and records the selected entity IDs, so
the `box-with-hole` golden record builds its graph. The Go orchestrator reads
`scope-constants.yaml` into the run manifest and supplies the probe constants
and `max_anchor_class_size` to `02b`; `02b` captures the dense face-face and
face-edge distance residue with the specialized extrema classes, and `02c`
copies those rows as `distance` measurements. `02b` also measures the added,
removed, or construction region solid and each closed CadQuery profile's sketch
face; `02c` copies them as the region and `cadquery_profile` area measurements,
and a construction sketch no longer becomes an `AstProfile` member (`EX-28`,
`EX-29`). The runtime table set changed, so `runtime_schema_version` is
`cadqa-runtime-v3`. `02b` forks one child per program, starts the 30-second
clock at the child's ready signal, bounds the child's address space above the
preloaded baseline, and records CPU and peak resident set; the orchestrator
writes the per-program `timings.parquet`, and the worker ready document carries
the preload measurement (`EX-30`). `02a` now projects the typed expression tree,
accepts the narrow `filter` predicate and `transformed`, and records the filter
predicate on the CadQuery selector (`MC-111`). `P0-W6d`
landed the prompt-only view and grader in `generator/internal/evaluation/`, with
the contract in
[`evaluation.md`](../../../docs/dataset/implementation/evaluation.md).

The five `03b` construction milestones in
[`plans/nov/19/03b-task-construction-design.md`](../19/03b-task-construction-design.md#milestones)
are local to `03b` and are numbered `03b-M1`–`03b-M5`:

| `03b` milestone | Lands in |
|---|---|
| `03b-M1` plumbing | `P0-W2` |
| `03b-M2` clue search | `P0-W4a` |
| `03b-M3` full vocabulary | `P0-W4b` |
| `03b-M4` scheduler | `P0-W4b` → `P0-W5` |
| `03b-M5` first release | `P0-W6b`/`P0-W6c` → `P0-W7` |

## Contract close-out — documentation prerequisite (not a work item)

This section records the contract close-out that preceded the implementation
items. It is not scheduled, estimated, or closed as work in this plan: the owner
documents are the source of truth, and the implementation items below start only
when their contracts already exist. The shared `FailureRecord` struct followed
its contract change in the same change, as `MC-65` did with its disposition
column.

No contract-close-out item remains open, and no `MC-*` entry is open at this
update.
`DA-4`, `DA-15`, `DA-13`, and `DA-5` closed between
the audit and 2026-11-25 and are listed below; `DA-7` / `MC-63` closed by
re-scoping R-5 to P1, `MC-66` closed by the must-extract capability set,
`MC-65` closed by the failure disposition, `MC-64` closed by the dataset
release absence and geometry residual ledgers, and `MC-67` closed by the
pair-distance contract and its measured capture cost.

Closed since the audit's contract close-out table:

- `MC-66` — the must-extract capability set and its release check are written:
  `MustExtractCapability` in `extraction/validation.md` is the closed P0 cell
  set, and `extraction_capability_coverage` blocks the export when a declared
  cell has no accepted graph. The `P0-W3b` pass condition can be evaluated.
- `MC-65` — `FailureDisposition` is the closed `by_design`, `corpus_defect`,
  `extractor_gap` set in `failure-record.md`; every rejecting pipeline stage's
  reason set names the disposition its reasons carry, `05` counts by disposition
  during reconciliation, and the Go `FailureRecord` struct and its merge test
  carry the column. The decision is `DS-ADR-17`.
- `MC-64` — the review gate has three ledgers: the dataset release task review
  ledger over the sampled matrix, an exhaustive dataset release absence ledger
  over every absent program, capability, or capacity, and a uniform dataset
  release geometry residual ledger of `min(pool_size, 300)` programs at
  `bound_p = 0.01` run through the CAD graph kernel-oracle differential. `05`
  derives the expected absence key set and blocks on a gap, a capability row, or
  an `extractor_gap`; the manifest records the three ledger hashes. The ledger
  schemas are in
  [`release-dataset-contract.md`](../../../docs/dataset/requirements/release-dataset-contract.md#dataset-release-review-ledgers),
  the frontend is
  [`devtools/dataset-browser.md`](../../../docs/dataset/implementation/devtools/dataset-browser.md),
  and the review gate is
  [`05` validate and export release](../../../docs/dataset/implementation/pipeline/05-validate-and-export-release.md#review-gate).
- `DA-4` / `MC-53` — `DS-REQ-15` makes `same_answer` the construction comparison
  and the grader's comparison, and `b-answer-semantics.md` rechecks the
  answer-equivalent set against it.
- `MC-22` / `DA-15` — `geometry_required` is derived from the answer meaning and
  the clue type in `a-construction.md`; `release-checks.yaml` selects
  `value: true` in `built_shape_share_floor`, so the 95% floor is executable.
- `DA-7` / `MC-63` — R-5 is re-scoped to P1. `03b` runs the P1
  `shortcut_resistance` quality gate over the answer dependency chain; the
  requirement is
  [`requirements/shortcut-resistance.md`](../../../docs/dataset/requirements/shortcut-resistance.md)
  and the implementation is `P1-W5`. The P0 release makes no R-5 claim.
- `DA-13` / `MC-44` — the support-table derivation is written in
  `task-step-support.md` and `testing/00-support-tables.md`. The coverage
  fixtures are programs, so they are `P0-W3a` artifacts, not a missing contract.
- `DA-5` — the `release_id` inputs are the table in
  `release-dataset-contract.md` §7.1, and the `P0-W2` manifest writer records
  the final field set.
- `MC-50` — closed in `30c66b5`; pair emission is bounded per reference class
  (`DS-REQ-37`), which schedules `02c` and `03b` work in `P0-W3a` and `P0-W4a`.
- `MC-49` / `DS-ADR-16` — closed in `059e8fb`; the P0 exact-text overlap check
  belongs to `05` in `P0-W6b`.
- `DS-ADR-15` — `982423e` makes run wall time a CadQuery-execution budget; the
  `P0-W3a` measurement certifies it.

The performance findings `PA-1`–`PA-14` are closed as decisions in `ef3ac58`:
`EX-22` to `DS-ADR-09` and the run-contract rewrite carry them. `P0-W2`
implements the run-time ones, and `aab1512` implements `PA-2`'s row-level
identity; the construction-cost findings land in `P0-W4b`.

Closed before the audit list was written: `DA-1` by `run-contract.md`, and
`DA-3`'s data path by the review ledger in `01578d8`; the browser scene and
approval are `P0-W6c` code, not a contract-close-out gap.
The graph completeness contract and the extraction-graph oracle format are
written; their implementation is `P0-W3b` work, and per-cell verified oracles
are `P2-W4`.

Deferred, and deliberately not closed in the contract close-out:

| Item | Lands in | Reason |
|---|---|---|
| `DA-2` evaluation material and grader | `P0-W6d` | It is a deliverable, not a generator input; the prompt-only view is `04`'s projection |
| `DA-6` per-split coverage and balance | `P0-W6b` | The checks are `05` code and their bounds depend on what `03b` can construct |
| `DA-8` family-to-split registry | `P0-W6b` writer, `P1-W3` reader | The writer must exist before the first release; only the second release reads it |
| `DA-9` license and attribution | `P1-W4` | Publication blocker, not a first-release blocker |
| `MC-49` external benchmark program set (the artifact, not its contract) | `P1-W2` | R-16 is P1; `05` runs the overlap check only at P1 (`DS-ADR-19`) |
| Construction cost constants | `P0-W4b` | `TG-10` sets the budget and cover-search rules; the provisional numbers need one measured pass over the pool |
| Release answer column review | `P0-W6b` | `ef3ac58` makes the answer columns typed consumer-facing Parquet; confirm them before the first published release |

The rule this table encodes: **if a decision does not unblock the next work
item, defer it to the item that consumes it.** This is the mitigation from
`vocabulary-scope-risk.md` applied at project scale.

## P0-W2 — walking skeleton: one release row per fixture program

Each fixture program produces one release row through the production entry
point. The point is not the rows; it is that every seam is exercised while it is
still cheap to change.

**Landed in `cf2df98`.** The run-contract code half, the sharded writer, the
`Run`/`Status`/`List` interface, every pipeline stage on the fixture pool, and
the dataset browser's review-ledger write exist. `TestPipelineEndToEnd` is green
at `4254272` (29.5 s), including the no-op rerun, forced pipeline stage, corrupt
part, rejection, shared-cache, and interrupt cases. The owner reviewed the three
skeleton rows and recorded `pass`; the two extraction-graph oracles remain
`proposed` calibration data, and per-cell verification is `P2-W4`.

**Go.**

- The run-contract code half landed: `internal/shared/run_manifest.go`,
  `run_state.go` (lock, pipeline stage markers, part scan), `cache_index.go`,
  and `parquet_writer.go`.
- The writer is the sharded part writer from `DS-ADR-08`: a unit belongs to
  `sha256(pass_key) mod journal_shard_count`, the default is 16, and
  `journal_shard_count` is part of `run_id`. `02b` stays one unit per part.
- A shard is a container, not a transaction (`DS-ADR-09`): a rejection, timeout,
  or crash is a failure row for that unit and the shard commits the rest; a
  shard with no successes writes no part.
- `internal/run` `Run`, `Status`, and `List` replaced the `ErrNotImplemented`
  returns.
- Unit identity follows `DS-ADR-07`: content, not assignment. A `03b` unit is
  keyed by the program and the graph identity, and the `03a` plan is not an
  input.
- The worker bridge types each request and response per pipeline stage
  (`_typed_request`, `_typed_result`); keep that rule as each pipeline stage
  deepens. Do not design all pipeline stages' models up front.

**Pipeline stages.**

- `01a`–`01e` on the committed three-row pipeline fixture pool from
  `docs/dataset/implementation/pipeline/testing/fixtures/pipeline-pool.json`;
  the test writes the small `cadevolve_sources.parquet` into a temporary
  directory, so the downloaded cache is not a precondition.
- `02a`/`02b`/`02c` on the same fixture pool. The box-with-hole program is not a
  chain input: its graph and `GraphCompletenessReport` are built by the `02c`
  test, and the extraction-graph oracles are direct `02c` checks.
- `02c` writes the `GraphCompletenessReport` for each graph it builds from
  [`extraction/graph-completeness.md`](../../../docs/dataset/implementation/pipeline/extraction/graph-completeness.md);
  the expected set comes from the upstream extraction records and the contract
  rules, not from the graph. The oracle set calibrates those rules.
- The two extraction-graph oracles (`box-with-hole`, `rotated-box`) are checked
  in under
  [`testing/oracles/extraction-graph/`](../../../docs/dataset/implementation/pipeline/testing/oracles/extraction-graph/)
  and remain `proposed` calibration data; per-cell verification is `P2-W4`.
- `03a` emits a one-cell plan covering the three fixture programs, typed from
  its own doc even though the allocation is trivial.
- `03b` landed the plumbing milestone (`03b-M1`) from
  `plans/nov/19/03b-task-construction-design.md`: final solid state target,
  volume answer, number format, one step, no clue search. The W2 test asserts
  the row structurally against the graph measurement; golden records start at
  `03b-M2`.
- `04` renders from `prompts.yaml`; `05` exports `release.parquet`,
  `failures.parquet`, `manifest.json`, and the dataset card. The support table
  and its `05` assertion belong to `P0-W5`; the W2 export does not require them.
- `tools/manual-verification/dataset_browser.py` opens the skeleton row: the
  final solid state, the prompt text, and the gold answer. It is the owner's
  first verification point and the same tool serves `P0-W4a`. Its approval
  action appends the verdict to the dataset release task review ledger at the
  path the release contract defines; that is an edit to the existing browser,
  and the schema is the one `P0-W6c`'s review queue consumes.

**Pass condition (met at `4254272`).**
[`TestPipelineEndToEnd`](../../../generator/internal/run/end_to_end_test.go)
implements `test_pipeline_end_to_end` from `testing/00-end-to-end.md` and is
green on the fixture pool; a second run with the same inputs executes no unit,
writes no part, and produces byte-identical `release.parquet`;
`generator status` reports the completion marker and part counts for each
pipeline stage. The test runs the CadQuery worker from the repository virtualenv
and fails rather than skips when CadQuery is absent.

**Scope, and what replaces it.** The skeleton is deliberately thin. Each thin
part has an owner later in the plan; a skeleton behaviour that is not in this
table is part of the contract and is not replaced later.

| Skeleton behaviour | Replaced by | Failure if left |
|---|---|---|
| `01` runs on a three-row committed fixture pool | `P0-W3b` full pool | the fixture hides fetch, selection, and normalization failures |
| `03a` emits a one-cell plan with no quota competition | `P0-W5` quota allocation | the typed plan bakes in one cell and the fixture's program set |
| `03b-M1`: final solid state, volume answer, number format, one step | `P0-W4a`/`P0-W4b` `03b-M2`/`M3` | the constructor grows a path that the `box-volume` oracle later disagrees with |
| `05` exports under the `skeleton` validation mode: table validation, reconciliation, and `graph_completeness` only | `P0-W6b` `full` validation mode with the P0 checks, support table, and review gate | the skeleton export is mistaken for a consumer release |
| The chain's `GraphCompletenessReport` covers a fixture-pool program; box-with-hole's is the `02c` test | `P0-W3b` whole pool | the report shape is the acceptance gate, and it is untested on hard geometry |
| No family-to-split registry | `P0-W6b` writer, `P1-W3` reader | the first release becomes the migration |
| No sampled review queue, only `dataset_browser` and the dataset release task review ledger; the `skeleton` validation mode does not read it | `P0-W6c` three-ledger gate and `P0-W6b` `full` validation mode | the ledger schemas change after rows exist |
| No graph persistence tuning; one part per `02b` unit | contract, not a shortcut (`DS-ADR-07`/`DS-ADR-09`) | none; this one is not replaced |

**Test contract settled.** `03b-M1` is one-step volume with no clue search, so
the W2 end-to-end test asserts the constructed row structurally: the release
carries the definition's `gold_answer` unchanged, equal to the final solid
state's measured volume in the graph, with one possible answer, one reasoning
step, and no clues. It does not compare a golden record. Golden records start at
`03b-M2`;
[`golden/box-with-hole.json`](../../../docs/dataset/implementation/pipeline/testing/golden/box-with-hole.json)
remains the `02a`/`02b`/`02c` fixture and the `P0-W4a` construction record. The
fixture pool is the committed three-row CADEvolve copy in
`testing/fixtures/pipeline-pool.json`, and box-with-hole is a direct
`02c`/oracle test program, not a chain input.

**Why first.** Artifact identities, the Parquet schema across the Go/Python
boundary, the worker protocol, resume, and failure reconciliation are the
expensive things to change later. It also converts "the documents are the
deliverable" into a running binary.

## P0-W3 — extraction and execution depth (`02a`–`02c`)

Started first of the two concurrent tracks. `MC-75`'s row-level resume landed in
`aab1512`; `P0-W3a` and `P0-W3b` are done, and `P0-W3c`'s accounting contract
is done with the extractor-gap decision open at protocol seam 5.

### P0-W3a — extraction and execution depth on a 100-program slice

- The coverage and rejection fixture set, which is also the support table's
  input.
- `02a`: the full allowlist, method signatures, shape derivation, and the
  CadQuery selector, CadQuery workplane, CadQuery profile, solid, and expression
  features.
- `02b`: the long-lived worker that preloads CadQuery/OCP and forks a child per
  program (`EX-22`), runtime capture, topology, states, point probes, tolerance
  handling, and failure tombstones. The child writes under `.tmp-` and the
  parent validates and renames; the 30-second limit starts at the child's ready
  signal.
- `02c`: graph construction and persistence, bindable-state pair emission and
  `implementation_scope` in the graph identity (`DS-REQ-10`), the capability
  census, the fingerprint copy instead of a recompute (`DS-ADR-08`), and the
  pair-emission bound per reference class (`DS-REQ-37`, `MC-50`): a dense class
  is emitted whole or not at all, and the bound is measured from the pool.
- `02b` also captures the dense pair distances with the specialized extrema
  classes, while CadQuery is warm, and `02c` copies them (`EX-25`); the measured
  cost is 38.5 ms at the median and 811 ms at the worst of 40 sampled programs,
  inside the `DS-ADR-15` budget. `02b` also measures the region solid and the
  CadQuery profile area, and `02c` copies them (`MC-85`).
- The `ImplementationScope` record and the per-program timing table from
  [`scope-constants.md`](../../../docs/dataset/implementation/scope-constants.md)
  (`MC-84`).
- Shard parts for `01d`, `02a`, and `02c`; `02b` stays one unit per part
  (`DS-ADR-08`).
- The `02b` point-probe scope is settled by `EX-26`: probes follow the
  bindable-state rule of `DS-REQ-10`, so P0 probes the final state only and a
  P1/P2 scope adds the newly bindable state's probes.

**Pass condition.** The extraction validation and graph persistence tests pass
on a 100-program slice; every program either has a graph or one failure row and
the counts reconcile; a replan reuses every accepted definition and prompt
(`MC-75`, landed in `aab1512`); the per-program timing table reports CadQuery
execution wall clock against the `DS-ADR-15` budget with import time separate,
and CPU and peak memory; the scope-constants record carries the measured limits
and the import measurement; and the point-probe rule is settled.

### P0-W3b — graph completeness and oracle calibration on the full program pool

- The completeness contract: the expected-relation table and the per-program
  `GraphCompletenessReport` with missing, orphan, and unclassified counts. The
  production check is projection-only; the kernel oracle stays a dev-mode
  calibration path, not a pipeline stage.
- The extraction-graph oracle set: a calibration sample over the hard-geometry
  classes (rotated, tangent, thin wall, multi-solid, seam, spline), starting
  from the two committed records. The set is not a per-cell gate at P0; per-cell
  verified oracles are `P2-W4`.

**Pass condition.** The extraction validation and graph persistence tests pass
on the full active pool; every program either has a graph or one failure row and
the counts reconcile; the graph report is comparable to the pre-rebuild
measurements (677,937 CAD graph entities and 20,135,608 CAD graph relations for
1,000 programs); the completeness report has no unexplained missing, orphan, or
unclassified row; and every declared must-extract cell is realized by at least
one accepted graph. The blocking coverage check lands in `P0-W6b`.

**Iteration and certification.** The 100-program slice is the iteration pass
for an extraction revision; debug the revision there. The full active pool is
the certification pass, recorded once per revision in the work item. A second
full-pool pass inside one work item needs a recorded pool-only defect — one the
slice cannot reproduce — or an owner waiver, and the waiver is recorded with
the verdict. The pass condition above is evaluated on the certification pass,
at the pinned revision.

### P0-W3c — absence, rejection, and residual accounting

- The absence review: every absent program, capability, or capacity gets a row
  in the dataset release absence ledger; a program row carries its failure
  reason and disposition.
- The residual random sample: `min(pool_size, 300)` programs at
  `bound_p = 0.01`, drawn uniformly from the pinned dataset release program pool
  and run through the kernel-oracle differential; `residual_sample.py` writes
  the ledger.

**Landed.** `05` derives the ledger from the failure partitions, the
`GraphCompletenessReport` set, and the deficit ledger; it writes the ledger
before the review gate and blocks on a capability cell, an `extractor_gap` row,
a duplicate program rejection, or a missing program identity. `02c` report rows
carry `relation:<relation_kind>@<subject_kind>-><object_kind>` and
`measurement:distance@pair`, so a capability cell is readable from the artifact
alone.

**Landed.** `residual_sample.py` implements the written contract: the pool, the
uniform draw, the census, the `cadqa-graph-differential-v1` compared set, the
ledger, and the release-id mirror pinned to the `05` helper by a shared fixture.

The derivation is exercised by `TestAbsenceLedgerOverPoolRun`, an env-gated Go
test in the `05` package: the pool run is repository-external state, so the test
skips without `CADQA_W3C_RUN_DIR` and writes the ledger when
`CADQA_W3C_ABSENCE_OUT` is set. The `full` release path that calls the
derivation is still `P0-W6b`; `05` continues to reject `full` until that work
lands.

**Pool ledger, derived 2026-11-28.** Over
`runs/manual_verification/p0-w3c-absence/runs/run0001` the run has 1,273
accepted graphs and 199 failure rows (196 at `02b`, 3 at `02c`). The ledger has
one `absence-program` row per failure, zero `absence-capability` rows, zero
`absence-capacity` rows, and 36 `extractor_gap` blockers
(`fingerprint_collision` 23, `missing_state` 12, `internal` 1), so it blocks the
export as the review gate requires. The `02c` reports carry the must-extract
cell identity, and every declared cell is realized, so no capability row exists
to block.

The run is new because `graph_builder` moved 4 to 5, which changes the run id;
the `02c` rules changed too, so every graph recomputes. `02b` did not need to
recompute: the runtime extraction result hash is identical for 1,269 of the
1,273 accepted programs. It recomputed 1,304 units anyway because the run was
pointed at `runs/cache` instead of the W3b run's warm cache at
`runs/manual_verification/p0-w3b-full-pool/runs/cache` (1,628 `02b` entries), so
the 17-second hardlink restore in `e7cec50` never applied.

That cold cache also changed the failure set. The run has 38 more `timeout`
rejections than W3b (71 vs 31): those are programs W3b captured successfully and
this run re-executed, while 28 programs W3b rejected at `02a` now normalize and
proceed. With the W3b cache selected they would have restored, not timed out.
The 199 rows account for this run correctly, but the 71 timeouts are an artifact
of the cold cache and concurrent load, not a corpus change; `P0-W3b` should not
read the delta as a revision result.

**Pool ledger at the current rule set, derived 2026-11-30.** Over
`runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002` (`graph_builder`
7, `02c` recomputed at `cadqa-graph-rules-w10`) the chain reconciles 1,500
normalized programs through `02a` (25 rejected, 1,475 accepted), `02b` (213
rejected, 1,262 accepted), and `02c` (46 rejected, 1,216 accepted): 284 failure
rows, 213 at `02b`, 46 at `02c`, and 25 at `02a`. The ledger has one
`absence-program` row
per failure, zero `absence-capability` rows, zero `absence-capacity` rows in the
pool derivation (it passes no deficit ledger), and 19 `extractor_gap` blockers:
`missing_state` 12, `fingerprint_collision` 5, `internal` 2. The other 265 rows
are `corpus_defect` (240) and `by_design` (25), and every declared must-extract
cell is realized. The ledger is at
`runs/manual_verification/p0-w3c-absence/absence-w10/absence-ledger.parquet`.

**Owner waiver, 2026-11-30.** The owner accepted the 19 `extractor_gap` rows
without row-level review: they are 1.3% of the 1,475 programs entering `02b`,
each reason class is under 1% of that input, and the waiver is inside the
failure budget. The 19 rows are 12 `missing_state` (a CadQuery selector on a
sketch workplane that has no solid state, used as a sweep path), 5
`fingerprint_collision` (coincident faces or edges; all five final solids are
invalid), and 2 `internal` (`decimal.InvalidOperation` from a kernel-returned
centroid of `5e99`). The rows stay in the absence ledger. `P0-W6c`'s review gate
accepts them through an accepted-absence document keyed by ledger identity, so
an unaccepted gap still blocks and an acceptance that matches no row is an
input error; the document, not the ledger,
carries the decision. The prepared document for the 19 current identities is
`runs/manual_verification/p0-w3c-absence/absence-w10/accepted-absences.json`.
The accounting half is complete: the residual sample is clean at differential
`v2`, the `03b` deficit ledger is derived at scale from the task layer, and the
absence ledger accounts for every failure row. The `full` release path that
calls the derivation and the three-ledger review gate remain `P0-W6b`/`P0-W6c`.

The `03b` deficit ledger over the same run holds 2,653 entries, all
`construction_deficit` with a positive remaining count, and `03c` ruled every
one `no_request` because the attempt search exhausted its construction
candidates. A full-mode `05` would add 2,653
`capability:<quota target>@<family>@<step>` rows for them; they are task-shape
deficits, not program absences, and do not block through `extractor_gap`.

**Warm cache for the next run.** The W3b cache at
`runs/manual_verification/p0-w3b-full-pool/runs/cache` holds 1,628 `02b` entries
and 1,367 `02c` graph entries (15 GB). It is under the primary checkout, not
this worktree. The next extraction-optimization worktree must pass it as
`--cache-dir`; `O5a` in the rerun plan is the guard that stops a cold cache from
silently re-executing.

**Residual sample, 2026-11-28 (v1, 300/300).** The completed sample has 189
mismatches. 188 are `edge_bounding_box`, which `DS-ADR-24` removes. One program,
`cadqaprog:407908b5a98a741d625217faa0c1c2e2d288fecf0cb2281ebddfee5bc0b42749`
at draw index 216, has a face-identity mismatch: `missing_face` 2,
`orphan_face` 4, `orphan_has_edge`, and `state_face_count` 101 vs 103.

That mismatch is diagnosed in
[`validation.md#invalid-final-state`](../../../docs/dataset/implementation/pipeline/extraction/validation.md#invalid-final-state):
the program's final fillet returns an invalid shape (`is_valid = false`), and
repeated fresh executions of its canonical text produce
100–103 faces, with edges 294, vertices 196, and volume
779,245.851871 unchanged. `02b` recorded the 103-face split; the differential
reproduced 101 faces. `02c` is faithful to the recorded state, so this is kernel
nondeterminism on an invalid solid, not a graph-builder defect.

The class is larger than one program: 82 of the 1,273 accepted graphs have an
invalid final state, and 25 of the 300 drawn programs are invalid. The owner
ruled on 2026-11-28 that an invalid final solid is degenerate corpus input, not
a generator defect: `02c` rejects it as `invalid_final_state` (`corpus_defect`),
the accepted-graph and residual pools carry only valid final states, and the
differential does not compare `is_valid` because pool membership is the validity
rule (`EX-32`,
[`decisions.md`](../../../docs/dataset/implementation/pipeline/extraction/decisions.md#ex-32--an-invalid-final-solid-is-a-corpus-defect)).

**Owner waiver, 2026-11-28.** `invalid_final_state` rejects 82 of the 1,276
programs entering `02c` (6.4%), above the 5% failure budget. The owner waived
the budget for this reason: the input is degenerate, not a generator defect, and
the budget is a review trigger, not a release gate. The waiver covers no other
reason and is recorded with this checkpoint verdict. The rejection is not a
residual block: it removes the invalid shapes from the pool and is accounted for
by the absence ledger. The ledger and its 300 `v1` reports are at
`runs/manual_verification/p0-w3c-absence/residual-sample/`.

**Residual sample, 2026-11-30 (v2, 300/300).** Over
`runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002`, whose `02c`
recomputed every graph at `cadqa-graph-rules-w10` (`graph_builder` 7), the
release pool is 1,216 programs. The `min(1216, 300)` draw at `bound_p = 0.01`
with seed `cadqa-residual-v1` has `pool_sha256 989e87da…` and
`draw_sha256 f4cc9e15…`; all 300 programs match under
`cadqa-graph-differential-v2`, with zero mismatches. The ledger, `draw.json`,
and the 300 differential reports are at
`runs/manual_verification/p0-w3c-absence/residual-sample-v2/`, and the Go
reader test reads the ledger back. The tool now takes the release table from
`release/current/release.parquet`, the path `05` actually writes, so `draw.json`
records `pool: release` rather than silently falling back to the accepted-graph
set.

**Defects the differential exposed.** Two independent problems sit behind the
curved-edge mismatches, and the first is fixed here:

1. `02c` derived an edge centroid as the midpoint of its chord and stored it as
   a derived measurement, while `02b` had already put the curve's center of mass
   in the edge fingerprint. A straight edge hides the difference; every arc
   carried two different centroids for one entity. The measurement now copies
   `fingerprint.centroid` (`TestEdgeCentroidIsTheRuntimeCurveCentroid`).
2. The `bounding_box` row had no task consumer outside the solid state. The
   edge had no runtime field, so `02c` stored the chord box, which is wrong for
   an arc and degenerate for a closed circle; the face and region rows had no
   verified task either. The owner decided on 2026-11-28 that only the solid
   state has a bounding box (`DS-ADR-24`). The face, edge, and region rows leave
   the measurement catalog, the must-extract set, the builder, and the
   differential; the graph rule set moves to `w8` and the differential to `v2`.

The fingerprint field list itself is now consistent:
[`canonicalization.md`](../../../docs/dataset/implementation/pipeline/extraction/canonicalization.md)
names `centroid` like
[`entities.md`](../../../docs/dataset/implementation/pipeline/extraction/cadquery/features/entities.md)
and the builder.

**Pass condition.** Every absent program, capability, or capacity has a dataset
release absence ledger row; every program row carries its failure reason and
disposition; and the residual sample meets `min(pool_size, 300)` at
`bound_p = 0.01` and records no residual defect.

## P0-W4 — `03b` depth

Started roughly a week after `P0-W3a`.

**Input: the gold matrix is complete.** The owner approved the hand-authored set
on 2026-11-25 and accepted the three re-verified records on 2026-11-27; it is
recorded outside the oracle files: the eight P0 prompts in
[`prompt-examples.md`](../../../docs/dataset/requirements/views/prompt-examples.md#p0)
(including the comparison and provenance clue types), every P0 reference form in
[`reference-forms.md`](../../../docs/dataset/requirements/views/reference-forms.md#p0),
and the clue strings in
[`clue-list.md`](../../../docs/dataset/requirements/views/clue-list.md#p0).
Thirteen cases also have an executable record under
[`oracles/task-construction/`](../../../docs/dataset/implementation/pipeline/testing/oracles/task-construction/README.md),
with a gold query that runs without generator code; all thirteen are `verified`
as the oracle README records. `03b` matches the records by answer, clue chain,
and evidence, and treats an approved worked example as the gold for a cell with
no record. §9 of the oracle README counts records only; it is reworded when
`03b` lands so a missing record does not read as a missing vocabulary cell.

### P0-W4a — clue search and the first golden records (`03b-M2`)

- The `TG-10` construction rules first: one attempt budget per (CADEvolve
  program family, task reasoning step count), one program pass per revision with
  the census from the plan, and count-based cover-search scope constants. These
  rules are what keep a 10,000-task release from becoming 10^5 cover searches.
- The clue-search milestone (`03b-M2`).
- Golden records per M2 task shape: one for each valid target/answer pair —
  `solid_state`/`volume`, `face`/`area`, and `edge`/`length` — and the property
  tests for those shapes: every accepted task is answer-unique under the
  `same_answer` predicate (`DS-REQ-15`), every clue narrows, and every clue is
  true of all final possible answers. The set is enumerated in
  [`golden/README.md`](../../../docs/dataset/implementation/pipeline/testing/golden/README.md#7-the-m2-record-set).
- The owner reviews a rendered sample of 15–30 constructed definitions on real
  graphs, at least one per target/answer group. The sample takes the accepted
  `TaskDefinition` rows at the run's current plan version, groups them by
  `(target_category, answer_meaning)`, orders each group by `sha256(plan_seed ||
  task_id)`, takes at least one from every group and fills to 30; fewer than 15
  shows all and records the shortfall. `04` and the `prompts.yaml` templates
  exist from `P0-W2`, so the sample is rendered and exported by `05` in
  `skeleton` mode and reviewed as ordinary task rows in the Tasks view. There is
  no separate definitions view and no separate review kind; this is the
  quality gate before the full vocabulary (`MC-101`).

**Pass condition.** The M2 golden records match; the property tests hold for the
M2 shapes; and the owner accepts the 15–30 constructed definitions.

**Code closure.** The constructor's M2 tail is implemented: the five named tests
that were missing (`test_03b_validity_record_is_complete`,
`test_03b_geometry_required`, `test_03b_clue_capability`,
`test_03b_answer_projection_once`, `test_03b_probe_deficit`) pass, and the three
partial rows (constructed-row `predicate_margin`, the disagreeing-answer
`prompt_ambiguous` group, and the `m`-distinct-answer necessary-clue bound) have
named cases. The implementation map in the
[`03b` construction test contract](../../../docs/dataset/implementation/pipeline/testing/03-task-generation/03b-construct-task-definitions/a-construction.md#implementation-map)
is the inventory. What remains is the owner checkpoint, not constructor code:
the 15–30 rendered definitions.

**The sample's plan width.** `P0-W4a` does not own production quota allocation;
`P0-W5` does. The one-cell `03a` plan is the W2 skeleton and is replaced by
`P0-W5`. The sample therefore takes the **first `P0-W5` plan revision**, which
is M2-only: it names `solid_state`/`volume`, `face`/`area`, and `edge`/`length`
over the available graphs and only the cells `03b` implements at this milestone.
That revision supplies the sample; it is not a throwaway tool and not the full
expansion. `P0-W4a` stays `Open` until the owner records `pass` or waives the
sample from that revision; the full `P0-W5` plan and the expansion/deficit loop
follow the full `P0-W4b` vocabulary.

**Owner waiver (2026-11-28).** The owner waived the full 15–30 definition
review for this revision. The sample cannot yet be judged as a finished task:
`04` is still the skeleton renderer and does not render the clue sentences, so
the prompt names the target without the conditions that identify it. The owner
did inspect the 3D scene indicators for the sample — the target and clue-bound
entities are highlighted and matched expectations — but that is a partial check,
not the definition review the pass condition names.

The waiver is not a `pass`. The M2 golden records and property tests remain the
mechanical evidence for the accepted definitions. The deferred review is folded
into the `P0-W6a` first-rendered-prompts checkpoint, where the clue sentences
and choices exist, and into the `P0-W6c` blocking review gate; it stays recorded
here until one of those checkpoints closes it. `P0-W4b` may proceed on this
waiver.

**State.** The M2-only `03a` revision (`plan_version` 2, parent 1, seed 7) is
implemented. It derives the program capability census from the graph tables and
writes only the M2 cells. It plans the `task_reasoning_step_share_p0_fallback`
mix over the step counts those cells support (1–3); the 6–10 tail is P1. The
sample run uses the eight deterministic fixtures (three `pipeline-pool.json`
programs and five `coverage-fixtures.json` programs) through `01a`–`05` in
`skeleton` mode with the production `balance.yaml`. The plan's per-program
census matches the eight graphs, and the accepted set is 97 definitions: 8
`solid_state`/`volume`, 44 `face`/`area`, and 45 `edge`/`length`.
The sample rule selects 30 rows (8 volume, 11 area, 11 length); there is no
shortfall. The run is under
`runs/manual_verification/p0-w4a-sample/` with the selected task IDs in
`sample.json`; the browser serves the release in its Tasks view, and the owner's
verdict writes the task review ledger. The owner waived the full review on
2026-11-28 after the partial scene check; the deferred review is recorded above.

**CadQuery selector capture landed.** `02a` accepts the record's program, `02b`
now evaluates the CadQuery selector at its call point and records the selected
entity IDs against the receiver state, and `02c` records face positions against
the state bounding box, so the record's `max_z` reference resolves the way the
contract says. The golden end-to-end test builds the graph and compares the
definition. Two defects surfaced once the graph built and are fixed here: the
answer tolerance was derived from the first candidate's text instead of the gold
answer's, and `02b` classified a CadQuery workplane from its `val()` instead of
from the runtime value. The remaining `P0-W3a` CadQuery selector scope is the
`filter`/`transformed` expression projection, which the record does not use.

### P0-W4b — full P0 task vocabulary, multiple choice, and yield (`03b-M3`)

**Entry.** The owner waived the full `P0-W4a` definition review on 2026-11-28
after a partial scene check; see the W4a waiver. The M2 mechanical evidence
stands, and the deferred definition review moves to the `P0-W6a`/`P0-W6c`
checkpoints, so this item may proceed.

- The full-vocabulary milestone (`03b-M3`): every P0 value in the
  [P0 task vocabulary matrix](../../../docs/dataset/requirements/views/p0-task-vocabulary.md)
  — 12 answer meanings, 6 answer formats, 3 clue types, 2 clue reduction forms,
  7 target categories, at task reasoning step counts 1–5. Aggregation is P1 and
  the P2 extras stay out; `CadQuery workplane`, `Scalar value`, `Feature`, and
  `Provenance` are P1 (`DS-REQ-42`, `DS-REQ-43`).
- The matrix rows that have no record yet: identity with a multiple-choice
  answer (resolved by `MC-97`), `selected_in_earlier_clue`, the vertex, CadQuery
  profile, and region targets, and task reasoning step counts 4 and 5. Each is
  a record; none is a reason to shrink the vocabulary.
- A hand-authored task-construction oracle for every matrix row, and the
  property tests across the set: every accepted task is answer-unique under the
  `same_answer` predicate (`DS-REQ-15`), every clue narrows, and every clue is
  true of all final possible answers.
- The multiple-choice pool from the penultimate answer candidate set, under
  `MC-15`, with the entity candidate, the >7 selection rule, and typed
  distinguishing facts in `b-answer-semantics.md`.
- The provisional construction limits (200 candidates, 64 facts, 20,000
  expansions, 64 rechecks) are measured and either confirmed or replaced in the
  [`scope-constants`](../../../docs/dataset/implementation/scope-constants.md)
  record.
- **Yield per program is measured on 50–100 real graphs** by the
  [`yield report`](../../../docs/dataset/implementation/devtools/yield-report.md).
  That number, not a schedule estimate, decides whether 10,000 tasks are
  reachable, how much expansion `03c` must do, and whether the P0 task
  vocabulary needs to shrink.

**State.** The vocabulary half is implemented: `03b` resolves every P0 answer
meaning on the category set in
[`capability-coverage.md`](../../../docs/dataset/requirements/views/capability-coverage.md),
builds the multiple-choice pool from the penultimate answer candidate set, and
reads the four construction limits from the scope-constants record; `03a` plans
the full P0 task vocabulary from the census. The twenty-one records carry every
matrix row (fourteen verified, seven proposed), and
`Test03bTaskConstructionOracleRecords` asserts `same_answer`, narrowing, and
clue truth over each constructed task.

The 2026-11-28 rewrite split the review into two categories. Six records —
`box-bottom-face-area-by-angle`, `box-extent`, `box-face-count`,
`box-membership-inside`, `box-top-bottom-distance`, and `box-volume` — carried
content the owner had accepted on 2026-11-25 and were reset only because the
program was rewritten into the two top-level assignments `02a` accepts. The
owner checked the rewrite and accepted all six; the old and new programs produce
the same volume, area, bounding box, and face, edge, and vertex counts, and the
gold query prints the recorded stdout. The remaining nine are new or changed
content and carry the review: `box-chamfer-slant-angle`,
`box-vertex-position`,
`box-with-hole-edge-length-earlier-clue`, `box-with-hole-hole-floor-area`
(replacing the renamed `box-top-front-angle`), `box-with-hole-profile-area`,
`box-with-hole-region-volume`, `stacked-vertex-position-step-8`, and
`box-membership-outside`, whose probe point moved from (1, 1, 3) to
(1.2, -5.5, 3.1) with the answer still `false`.

The owner rejected the third clue of `box-with-hole-edge-length-earlier-clue`
on 2026-11-29: a comparison against the set the earlier clue left is the
ordering predicate "not the maximum", so it is P1 aggregation and not a P0
comparison. The P0 `selected_in_earlier_clue` row moves to
`box-with-hole-face-area-earlier-clue`, a four-step face-area task whose
relation clue reads the set the first clue left through `adjacent_to`. The
rejected record stays checked in as review history.

The 2026-11-28 measurement run over the 100-program `P0-W3a` pool (89 accepted
graphs, plan version 3) accepted 4,190 definitions: **47.1 per program**, at
**9.16 attempts per accepted task**. The plan asked for 8,900 tasks and left
forty-one quota targets underfilled. The count is not a balanced mix: steps
3–5 are 66.8% of tasks against the 80% floor, and step 5 is 2.4% against 15%;
edge (31.4%) and face (30.9%) exceed the 25% target-category cap; coordinate
(41.5%) and number (36.1%) exceed the 25% answer-format cap; position (41.5%),
identity (16.1%), area (14.9%), and length (12.3%) exceed the 10% answer-meaning
cap; comparison (42.1%) and property (36.8%) exceed the 25% clue-type cap.
Feature and operation definitions are 0%, and every clue is `filtered`, so
`selected_in_earlier_clue` is 0% although the plan gives it an equal share. The
47.1-per-program figure is therefore a capacity upper bound for the easy mix,
not a balanced-release estimate. The four construction limits were measured
on that run
(`scope-constants` version 5) and all four values stay: the candidate bound
truncated 12.8% of attempts, the fact bound was reached on 54.6%, the expansion
bound on 3.8%, and the recheck bound never bound. The run and its yield report
are under `runs/manual_verification/p0-w4b-yield/`.

`box-six-features-identity` was rejected on 2026-11-29: it answered a question
about a program line and had no shape-dependent step, and a fair feature
question needs a feature measurement and an aggregation. `Feature` and
`Provenance` moved to P1 (`DS-REQ-43`) and the record was removed. The item
stays open on the semantic review of the eight new or changed records and the
rejected identity answer. The review is recorded in the dataset browser: gold
mode's `Oracle verdict` control
writes `accept` and `reject` into the record's `verification` block through the
same `accept_oracle`/`reject_oracle` helpers the CLI uses, and its review queue
lists the unreviewed records first, so a set this size is reviewed without one
CLI call per record. A rejection writes `verification.rejection` and leaves the
record `proposed`. `box-identity-top-face` was rejected on 2026-11-29: its
answer value is `max_z`, the `position` value of its own clue, not a
reader-facing option. The identity answer needs an entity
candidate, and the A–G label is a `03b` construction output, so the record is
not P0 task vocabulary evidence. `Identity` and `Multiple choice` move to the
constructed golden record at `P0-W6a` under the `DS-REQ-42` exception, where the
pool is constructed and its `choices` compared; the rejected oracle stays as
review history.

**Pass condition.** Every row of the P0 task vocabulary matrix carries a
verified task-construction oracle, the `P0-W6a` constructed golden record, or a
recorded deferral; the property tests hold; the construction limits are measured
and either confirmed or replaced; and yield per program is measured on 50–100
real graphs.

## P0-W5 — quota allocation and deficit accounting (`03a`, `03c`)

- `03a`: quota allocation, the conditional share, the support table
  (`support/support.parquet`), the split assignment, and the warmup label.
- `03c`: the seven deficit classes, the fast and slow loops, the three-round
  20% stop rule, and the deficit ledger.

**The M2-only revision was the `P0-W4a` sample.** Its first `03a` revision
named only `solid_state`/`volume`, `face`/`area`, and `edge`/`length`, because a
plan revision that names a cell `03b` does not implement produces `internal`
failure rows, not tasks. `P0-W4b` implements the full P0 task vocabulary, so
the plan revision names every P0 cell the support table marks supported at step
counts 1–5 (`PlanVersion` 3). The support table and its
`support/support.parquet` artifact are derived and written by `03a`; the
expected `pipeline/testing/support-table.json`, the deficit ledger, the
controller, and one exercised slow-loop round are in place.

**Pass condition.** A planned release over the real pool with counts reconciled
at every pipeline stage, a deficit ledger, and one exercised slow-loop round.

**State.** The full P0 plan revision (`PlanVersion` 3) is implemented: `03a`
derives the census, derives the support table over the coverage fixture set,
writes `support/support.parquet` before the plan, and projects the plan from the
table. `01b` pins each fixture `source_id` into the active pool, so the fixture
graphs are in the run's `02c` output; a fixture with no accepted graph fails
`03a` and names it. `05` verifies the table against the plan in full mode, and
the P0 expected table and its witness tier exist. `03b` writes the ledger;
`03c` classifies every entry, records a typed decision, runs the fast replan,
and drives the slow loop through supplemental selection to a fresh plan
revision. `TestSlowLoopExpandsThePool` exercises one expansion round end to
end. The fast loop reassigns each target once before escalating.

**Plan cost.** The 11-minute full-pool plan was the census decode, not the
allocation. Each `02c` table decoded as one slice of a whole part, every row was
retained, and a part cost 1.2 GiB resident, so the `--jobs` memory bound
admitted one part at a time. `03a` now reads each table in bounded chunks and
keeps only the rows a census answer reads
([`a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#decode-cost)).
Over the real 1,273-graph pool the census takes 34 s and allocates 7.1 GiB at
`--jobs 1` (55 s and 45 GiB before) and 10–14 s at `--jobs 8`; one 94-program
part peaks at 246 MiB. The allocation is linear in families and is not the cost
([`O9`](../28/extraction-rerun-optimization.md)).

**Deferred run.** A current-revision plan run over the real pool was stopped
after `02b` had re-executed 908 of 1,472 programs. The `P0-W4b` construction
limit bump moved `scope-constants` to version 5, and `02b`'s unit identity
hashes that whole file, so the pass was paying a full execution pass for
constants `02b` never reads (`O3b` of the rerun plan, open). `O3b` replaces
every `02b` key, so the plan run is cheaper at the revision after it; the
stopped run's completed units stay in the shared cache until then.

**Mix.** The `P0-W4b` yield run shows the plan is not yet constructible at its
balance bounds: no feature or operation identity task, no
`selected_in_earlier_clue` clue, and underfilled steps 4–5. The expected table
makes the same gaps explicit: six fixtures reach step 4, and `distance`,
`angle`, step 5, and `selected_in_earlier_clue` stay unsupported. The
constructor search, not the fixture set, is the limit for step 5 and the
earlier-clue reduction form; pair answers need a reference-binding path. `03b`
and `03c`
close these before a balanced release.

## P0-W6 — `04`, `05`, and the release contracts

### P0-W6a — `04` full projection: prompts and choices

- `04`: the full projection — the question, the clue list, the provenance
  labels, and the multiple-choice block; only the `dataset` namespace exists.
- The constructed identity golden record: `03b` constructs the identity task
  from `box-identity-top-face`'s program and task description and pins the pool.
  It carries the `Identity` and `Multiple choice` rows (`DS-REQ-42`), and the
  golden-record test compares its `choices` and `gold_answer`.

**Pass condition.** The prompt and choice tests pass; the constructed identity
golden record's `choices` are compared, and the owner checks the pool against
`prompt-content.md` §5; a sample row is answer-free and its `prompt_sha256`
recomputes from the rendered bytes.

**State.** The renderer and its tests are implemented, the
`box-identity-top-face` golden record is checked in, and the construction test
iterates every record; the owner's pool review is the remaining pass item.

### P0-W6b — `05` full validation and release contracts

- `05`: the `full` validation mode with the P0 release checks, including
  per-split coverage and balance (`DA-6`), `release_id` (`DA-5`), the
  family-to-split registry writer (`DA-8`), the dataset card, and the
  answer-column review. The external benchmark set and its overlap check are P1
  (`P1-W2`, `DS-ADR-19`).
- The `extraction_capability_coverage` check: a must-extract capability with
  zero accepted graphs fails the release.

**Pass condition.** A release built from the real pool with every P0 check green
or recorded as a `known_miss` with a reason; export blocks when a must-extract
capability has no accepted graph.

**State.** The evaluator, the per-split `test` rows (`DA-6`), the
`--known-misses` document, the family-to-split registry writer (`DA-8`), the
full dataset card, and the answer-column test are implemented. The production
policy over today's current-rule-set
`runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002` (6,803 tasks,
1,216 accepted graphs) reports 172 rows and 51 enforced misses; the larger
earlier `runs/manual_verification/w5-plan-full-pool/runs/run0007` (8,132 tasks,
1,214 accepted graphs) reports 168 rows and 48. Both are partial plan passes,
not release-ready: below the 10,000-task floor, far from the answer-format and
step mixes, with unwritten derived capability cells and test-split gaps. The
env-gated `TestReleaseChecksOverPoolRun` names every miss, and
`TestReplay05FullOverPoolRun` runs the whole stage over the named run and
confirms it refuses the release at the check gate with no manifest. The full
table and the row evidence are in
[`w6b-release-check-pass.md`](../30/w6b-release-check-pass.md). The pass
condition
therefore still needs a release-ready run or the owner's accepted misses. The
`full` validation mode is wired (the review gate that reads the three ledgers is
`P0-W6c`), so the blocker is the release itself, not the export path. The
owner's answer-column sign-off is the remaining review on this item.

### P0-W6c — review queue, ledgers, and the export gate

- The dataset browser's review queue and its sampled matrix, per
  [`devtools/dataset-browser.md`](../../../docs/dataset/implementation/devtools/dataset-browser.md);
  the browser and its ledger write already exist from `P0-W2`, and `P0-W6c` adds
  the coverage-gap queue, the clue-coloured scene, and the `pending` rows.
- The dataset release absence and geometry residual ledgers from `P0-W3c`, and
  the release gate that derives the expected absence key set and requires the
  dataset release geometry residual-defect sample to meet
  `min(pool_size, 300)` at `bound_p = 0.01`, so an open extraction gap blocks
  export even when the release rows look complete.
- The owner's accepted-absence document, keyed by ledger identity
  `(pipeline_stage, subject_kind, subject_identity)`, with a reason and owner
  for the acceptance. The review gate accepts an `extractor_gap` row only when a
  matching entry exists; a `capability`, `duplicate_program_failure`, or
  `missing_identity` row is never acceptable, and an entry that matches no row
  is an input error. The document is a release control document, and the
  manifest records its hash and the accepted count.

**Pass condition.** Export blocks when a review-gate cell is missing; the
release gate derives the expected absence key set and blocks on an absence gap
or an `extractor_gap` the owner has not accepted; and the residual sample meets
`min(pool_size, 300)` at `bound_p = 0.01`.

**State.** The code is implemented. The browser half is the review queue and its
matrix, the clue-coloured scene with labels, the `pending` verdict, and the
read-only absence and residual ledger views. The `05` release gate now reads
`--review-ledger`, `--residual-ledger`, and `--accepted-absences`, derives and
writes the absence ledger before the review gate, and refuses the export on a
missing review cell, a `defect`, a short or mismatched residual sample, or an
unaccepted absence blocker. `04` copies `definition_sha256` into the release
table, so the review key is the released definition, and the orchestrator no
longer refuses the `full` validation mode. The owner waived the 19
`extractor_gap` rows of the 2026-11-30 derivation, so the accepted-absence
document is a review-gate input, not an open review. The checkpoint itself still
needs a release-ready run or the owner's accepted misses: the current pool run
is refused at the release-check gate before the review gate, so the full-mode
evidence rests on the synthetic `TestRunFullExportWritesTheThreeReviewLedgers`
and the unit gate tests until the balancing work produces a clean release; the
W6b replay still reaches the release-check gate after the column patch.

### P0-W6d — evaluation material and grader

**Owner:** train-and-eval. The evaluation material and grader are not
dataset-generator code; this item is listed here only because the first `P0`
release depends on it. Implement it in the train-and-eval tree, and keep its
contract in
[`docs/train-and-eval/evaluation/`](../../../docs/train-and-eval/evaluation/README.md).
It is not a dataset work item and does not belong under `generator/` or
`docs/dataset/implementation/`.

- The evaluation material and grader (`DA-2`), including the prompt-only view,
  answer parsing per format, and the tolerance semantics from `DA-4`.

**Pass condition.** The grader scores a gold row and a near-miss correctly.

**Landed.** `generator eval prompt-only` and `generator eval grade` read an
exported release table without a run lock. The contract is
[`evaluation.md`](../../../docs/dataset/implementation/evaluation.md); the LLM
model invocation harness stays external (`DS-ADR-20`).

## P0-W7 — first P0 release: tag, manifest, and sign-off

Tag the release revision, record the run manifest, and make the release the
safety-net submission artifact: it is a complete release on its own if the P1
tiers do not clear their section 6.1 release gate. The primary submission path
is the P1 work list. Everything after P0-W7 is the existing project plan, not
this one; after the 2026-12-01 scope change the handoff target is the release
directory and its dataset card, not `docs/development-plan.md` Phase 2.

**State (2026-12-01).** The release is blocked on sample coverage, not on the
P0 implementation: the P0 mix cannot yet realize and review every target
category, with `operation` the current example. The P1 balance module that
spreads the task mix across the supported categories unblocks the review, so
`P0-W7` waits on that P1 work rather than on a new P0 item. The owner targets
the balance module for 2026-12-02.

## Submission scope — dataset only (2026-12-01)

The owner recorded on 2026-12-01 that the deliverable is the dataset submission
due 2026-12-04, and that no LLM model is trained and no transfer evaluation is
run. The decision is in
[`docs/development-plan.md`](../../../docs/development-plan.md#current-scope-2026-12-01).
The dataset-side evaluation material (`P0-W6d`) stays as the scoring half of the
release; the training and baseline phases it was priced against are not on the
current path.

What the scope change settles:

- **`P1-W2` has no consumer.** R-16 exists to keep a transfer evaluation
  uncontaminated. With no transfer evaluation there is nothing to protect. The
  item keeps its code so it is not re-invented; whether it is withdrawn or moved
  to `P2` is in
  [`open-questions.md`](../../../docs/dataset/implementation/open-questions.md).
- **`P1-W4` stays a publication item.** The submission is internal, so licence
  and attribution are not a 2026-12-04 blocker; they remain required before the
  release leaves the owner's control.
- **`P1-W1` and `P1-W6` are on the primary path.** The submission target is
  the P1 work list; the P0 release is the safety-net deliverable built in
  parallel. Both items are scope extensions, not rewrites.
- **The release claims the highest contiguous tier that passes PRD section
  6.1, and the target is 1–10.** A tier that fails its section 6.1 release
  gate is reported as not covered; the plan does not pre-claim a tier fallback.
  Steps 1–9 are measured as supported; step 10 is undecided on the search cap,
  and `P1-W7` is one route to it.
- **P0 is the safety-net deliverable.** If the P1 tiers do not clear their
  section 6.1 release gate, the P0 release (steps 1–5) is a complete
  submission on its own; `step_count_range_p0` enforces that fallback's exact
  step set. The primary target remains the highest contiguous tier up to 10.
- **The P1 balance bounds stay in scope** (`P1-W3`, bounds half), because they
  are what a consumer checks. The cumulative-release half has no second release
  to serve and is not on the submission path.
- **`P1-W5` is reported, not blocking.** The dependency-chain rule still
  refuses a shortcut definition at construction time, and the release report
  states the rejection count (`R-5`), but the submission does not hold the
  export on a new threshold.

## P1 work list

`P1` does not wait for `P0-W7`: the P1 work list is the primary submission
path, and `P0-W7` is the safety-net release produced in parallel. Each item
names the requirement it adds.

| Work item | Requirements | Goal |
|---|---|---|
| `P1-W1` | R-9 (6–10), R-17 | Reasoning-step tiers 6–10 behind the PRD section 6.1 release gate: a synthesis pilot, at least two real candidates, 30 reviewed tasks per tier or every task, and a test row per tier |
| `P1-W2` | R-16 | External benchmark program set and transfer overlap audit: the exact-text overlap check and the same-CAD-model audit (`MC-49`, `DS-ADR-19`). No consumer after 2026-12-01 |
| `P1-W3` | R-11, R-12 | Cumulative releases and P1 balance bounds (PRD sections 8 and 10): honour the family-to-split registry and the 70/15/15 split proportions, and add the P1 bounds — no CAD model above 1%, no target category above 25%, no clue type above 25% or outside half–twice its supported share, answer meanings 1–10% and within half–twice, clue reduction forms at an equal share, at least 1,000 distinct answers, and no correct answer above 1% |
| `P1-W4` | R-18 | License, attribution, publication, and the reproduction and review documentation (PRD section 11): `DA-9`, the public dataset card, and the tagged revision |
| `P1-W5` | R-5 | Shortcut-resistance quality gate over the answer dependency chain: the standalone dependency-chain function, the `shortcut_resistance` validity rule, and the P1 rejection count. It may move to P2 if the graph parts are not retained or the threshold check is not worth its cost |
| `P1-W6` | R-1, R-2, R-6–R-8, R-17, R-19 | P1 task vocabulary: the aggregation (extreme and rank) and provenance clues, their target categories, answer meanings, clue reduction forms, and answer formats; one named intermediate solid state; the P1 reference phrases, including CadQuery selector result and the aggregated edge and vertex form; and the P1 graph inputs the tasks read (`coplanar_with`, `coaxial_with`, perimeter, CadQuery workplane frame, CadQuery selector count, and bounding-box change). After the 6–10 tiers are proven; it may run in parallel instead |
| `P1-W7` | R-1, R-2, R-9, R-17, R-19 | Multi-step references: a clue narrows a set that is not the target and a later clue refers to the set it left, so a chain can exceed one relation hop. Last P1 item; the stretch still aimed at step 10, which the condition-count measure leaves `unknown_budget`, while steps 8 and 9 no longer need it |

`P1-W1` reuses `P0-W4b`'s constructor and `P0-W6b`'s checks; it is a scope
extension, not a rewrite. A tier that fails its release gate is reported as not
covered, and the release claims the highest contiguous tier that passed.

`P1-W2` is retained as a code, not as work. R-16 protects a transfer
evaluation, and the 2026-12-01 scope change removes the evaluation; the item's
disposition (withdrawn or moved to `P2`) is tracked in
[`open-questions.md`](../../../docs/dataset/implementation/open-questions.md).

`P1-W6` is the home the P1 vocabulary was missing: `task-structure.md` section 2
marks Aggregation and Provenance as P1, and `03b` and `04` carry the typed
contract but refuse to construct or render it. It adds the values, not a new
axis: aggregation's extreme and rank forms and its `aggregated` reduction form,
provenance's operation and CadQuery-profile forms, the P1 target categories,
`Rank` and `CadQuery workplane state`, the `Structured object` answer format,
one named intermediate solid state (`DS-REQ-08`), and a prompt template and
renderer branch for each. `cross_state` stays excluded
in P0 and P1 (`task-structure.md` section 2.2). The reference phrase for
CadQuery selector result and the aggregated edge and vertex form are missing
(`views/reference-forms.md` section P1); they ship with the templates, not as a
separate item.

`P1-W6` does not construct the program-stated CadQuery workplane frame or the
CadQuery profile area or perimeter; they are program-construction shortcuts
(`DS-REQ-49`). The CadQuery workplane cell is not a permanent gap: the accepted
form is a face-derived CadQuery workplane, a face proxy whose frame is measured
from the built face. The missing artifact is a face-derived gold record. The
path categories are withdrawn (`DS-REQ-50`); the CadQuery profile cell stays a
gap until a shape-derived reading lands.

`P1-W7` is the multi-step reference: `task-structure.md` section 2.2 defines it
as one target plus named reference sets, and section 9 Q10 settles the step that
narrows a set which is not the target. The 2026-12-01 support table supported
steps 1–7 and marked every step-8 to step-10 row `unknown_budget`, so 8–10 were
undecided on the 20k cap rather than proven absent: the rows that read as absent
were a search defect (the request ended at the first candidate that reached the
cap, in row order), and fixing it moved the table from six steps to seven. The
condition-count measure supported steps 8 and 9 on 2026-12-01. The owner adopted
`max_construction_facts: 1024` on 2026-12-03 (P1 scope constants version 6),
which supports 9 and 10 at the shipped 20,000-expansion budget; the remaining
`unknown_budget` rows are the search-budget work, and `P1-W7` adds the axis past
the target's distinct-answer bound. The
cause is mainly positional: most facts fix one centroid
coordinate, and a second threshold on the same axis is subsumed by the first
(`DS-REQ-34`), so X, Y, and Z each buy about one necessary clue. The owner
records the multi-step reference as P1, last in order, as the path that can
extend the ladder to 10; it is not on the 2026-12-04 submission path.

The constructor is now built (`named_reference_sets.go`): a pass enumerates up
to two declared sets, each with one or two set clues, and reads a set with a
relation, comparison, or measured angle. The persisted definition carries
`reference_sets` with the declaration and the declared count, the set clues are
numbered before their reader, and `04` renders the reference-set preamble, one
clue chain per subject with continuous numbering, and the `face R1` /
`the face R1 from clue <n>` phrases. The support derivation over the
fourteen-fixture coverage set supports the form at steps 4–10 of its steps
1–10; step 3 is `unknown_budget` and steps 1–2 are `prior_candidates_required`.
`TestNamedReferenceSetSupportAtStepSeven` pins the step-7 witness on
`gusseted-lattice`. The dev-sample cross-check closed 2026-12-03: the mixed P1
dev sample
`runs/manual_verification/p1-mixed-main-2026-12-03/runs/run0001` constructs 17
named-set tasks, four at step 7 and seven at steps 8–9, and its support table
records the form supported at step 7 on the same `gusseted-lattice` witness.
The entry is deleted from
[`open-questions.md`](../../../docs/dataset/implementation/open-questions.md).

**State (2026-12-03).** `P1-W5` is implemented: `03b` evaluates
`evaluateShortcutResistance` for a P1 or P2 run, records the count, topology
flag, verdict, and reason, and rejects a shape-required definition whose verdict
is `fail` or `unknown`. The requirement, the closed topology list, and the
`r5-v1` policy are in
[`shortcut-resistance.md`](../../../docs/dataset/requirements/shortcut-resistance.md).

**State (2026-12-02).** `P1-W1` has the scheduler and ledger assertion at 6–10
scheduled as `RB6` in
[`task-balancing-work-list.md`](../30/task-balancing-work-list.md). The
2026-12-02 condition-count derivation supports steps 1–9 and leaves step 10
`unknown_budget` at the 20,000-expansion cap; `P1-W7` is no longer the route to
8 and 9, and step 10 waits on it or a larger cap. The target mix stays 1–10,
with `P1-W1` for the tiers. `P1-W2` has no consumer.
`P1-W3`'s bounds are typed in `generator/config/release-checks.yaml`; the three
R-12 share rows are `enforced` since 2026-12-01, and their current outcomes
are in
[`task-balancing-work-list.md`](../30/task-balancing-work-list.md#r-12-enforcement--2026-12-01).
Its registry writer is part of `P0-W6b` and its cumulative reader is unbuilt.
The same balance work unblocks `P0-W7`: the P0 release cannot sample every
target category, `operation` among them, until the mix is spread.
`P1-W4` is not a submission blocker. `P1-W5` is implemented (2026-12-03).
`P1-W6` is partial:
the aggregation extreme and rank clues, the aggregated reference, the rank
answer, and the feature removed-material volume answer are constructed and
rendered, and their verified gold records are constructor oracles. One named
intermediate solid state binds through `state_operation`, and its verified
record constructs. The P1 graph emits CadQuery selector results with
`selected_by` and `selected_count`, and the chained selector record constructs
on that graph. The remaining P1-W6 cells are the gaps the
[P1 matrix](../../../docs/dataset/requirements/views/p1-task-vocabulary.md)
names: the face-derived CadQuery workplane, `coplanar_with`, `coaxial_with`,
perimeter, bounding-box change, edge endpoint, CadQuery program, scalar value,
the curved-edge angle pair, and the nine-step chain. The search-side gaps are
`UF-14` and `UF-12`. `P1-W7`'s constructor is built and its rendering is
described above. The P1 design gold set is
[`task-construction/p1/`](../../../docs/dataset/implementation/pipeline/testing/oracles/task-construction/p1/):
eleven verified records (ten under `p1/` and `vertex-position-step-8` in the
parent) carrying the
[P1 task vocabulary matrix](../../../docs/dataset/requirements/views/p1-task-vocabulary.md),
with ten rejected or stale records kept as review history. The records are
design evidence, not constructor oracles, until the constructor reproduces them;
the verified face, feature, intermediate-state, and selector records already
construct through `03b`. The remaining evidence is one 7-step task on the dev
sample recorded in the support table
([`open-questions.md`](../../../docs/dataset/implementation/open-questions.md)).
([`open-questions.md`](../../../docs/dataset/implementation/open-questions.md)).
The step measure is the condition count
([`condition-count-step-measure.md`](../../dec/01/condition-count-step-measure.md));
the support table and the dev mix are measured under it.

## P2 work list

`P2` may never execute, and none of it may delay `P0` or `P1`.

| Work item | Requirements | Goal |
|---|---|---|
| `P2-W1` | R-3 | Near-miss multiple-choice distractors (`Q6` in `03b`) |
| `P2-W2` | — | Arbitrary Python control flow in P-tier programs (`02a` open question) |
| `P2-W3` | R-22 | Kernel-assisted evaluation upper bound (`cadquery` LLM harness) |
| `P2-W4` | R-19 | Per-cell verified extraction oracles: a `cells` list carrying the must-extract cell identity on each extraction-graph oracle, and a `verified` record for every cell. `verified` means the emission rule, the count identities, and the named witnesses were checked, not that every row was read. Promote to `P0`/`P1` when owner or agent manual review finds persistent, recurring extraction failures — the same cell wrong or absent across programs. A one-off defect is fixed as a defect and does not promote `P2-W4`. |
| `P2-W5` | R-1, R-2 | Perturbation-robust gold queries: each task-construction oracle carries a small set of perturbed programs as hidden test data, and its gold query must print the predicted answer on every one of them. The normalized program keeps its literals (`01d` does not rename variables), so a perturbation is one numeric argument substituted in the AST and re-normalized, or a rigid transform of the built shape; the variant is a program of its own with its own `program_sha256`. The expected answer is predicted from the perturbation rather than recomputed by the query, so the check cannot agree with itself: a translation leaves volume, area, length, angle, and count unchanged and shifts position and extent; a uniform scale of `k` multiplies volume by `k³`, area by `k²`, and length by `k`, and leaves angle and count unchanged. A variant that changes a clue's truth is a different task and is rejected, not recorded. The set exists because a query that selects its target by the answer value — `[v for v in result.vertices().vals() if canon(v.Center().x) == "-5" ...]`, then printing that coordinate — prints the expected line on the base program and passes both the record check and human review, while it proves no identification at all; it fails the first translated variant. The condition lands in the task-construction oracle contract (`docs/dataset/implementation/pipeline/testing/oracles/task-construction/README.md` §3.7) as a record field for the perturbations and their predicted answers. |
| `P2-W6` | R-1 | **Seam-artifact filter (done 2026-12-01):** the owner chose every B-rep edge and vertex except a periodic surface's seam. `03b` derives a seam edge from the graph's `has_edge` sources and filters it and its endpoints from targets, references, and narrowing counts; `04` states the rule in the edge and vertex prompt; `05` refuses a release whose edge or vertex prompt omits it. No extractor field is added: the seam is a graph-derivable property, and every B-rep entity stays in the graph. A "bogus" face has no rule and is not filtered. The worked example is `stacked-vertex-position-step-8`, which narrows 16 to 8 to 4 to 2 to 1 after the six seam endpoints leave the answer candidate set. |
| `P2-W7` | R-8 | **Operation target and signed effect answers (deferred 2026-12-04 by `DS-REQ-54`):** restore the `operation` target with `material_change` (signed volume), `topology_change` (signed face, edge, or vertex delta), and a candidate `area_change` (signed area delta, `DS-REQ-51`) on a P2 before/after scope. P1 reads the material magnitude through a feature or region volume instead. Closing the item needs the target phrase and operation candidates (`MC-116`), a prompt-safe operation description (`KI-DS-REQ-21`), and the support, construction, and rendering work. |

## P0 requirement coverage

Every P0 requirement has at least one work item. A requirement with no item is a
planning defect, not a scheduling choice.

| Requirement | Work items |
|---|---|
| R-1 answers are correct | `P0-W3a`, `P0-W3b`, `P0-W4a`, `P0-W4b`, `P0-W6b`, `P0-W6d` |
| R-2 exactly one correct answer | `P0-W4a`, `P0-W4b`, `P0-W6d` |
| R-3 multiple choice is fair | `P0-W4b`, `P0-W6b`, `P0-W6d` |
| R-4 at least 95% require the built shape | `P0-W3a`, `P0-W3b`, `P0-W4a`, `P0-W4b`, `P0-W6b` |
| R-6 no answer leakage | `P0-W4a`, `P0-W4b`, `P0-W6a`, `P0-W6b` |
| R-7 answer-format coverage and balance | `P0-W4a`, `P0-W4b`, `P0-W5`, `P0-W6a`, `P0-W6b` |
| R-8 coverage of categories, clue types, forms, meanings | `P0-W4a`, `P0-W4b`, `P0-W5`, `P0-W6b` |
| R-9 steps 1–5 | `P0-W4a`, `P0-W4b`, `P0-W5`, `P0-W6b` |
| R-10 at least 1,000 CAD models | `P0-W5`, `P0-W6b` |
| R-13 splits do not overlap | `P0-W5`, `P0-W6b` |
| R-14 the test set is never trained on | `P0-W6b`, `P0-W6c`, `P0-W7` |
| R-15 the warmup subset is labeled | `P0-W4a`, `P0-W4b`, `P0-W5`, `P0-W6b` |
| R-17 a careful human understands every task | `P0-W2`, `P0-W4a`, `P0-W4b`, `P0-W6a`, `P0-W6c`, `P0-W7` |
| R-18 the dataset is reproducible | `P0-W2`, `P0-W6b`, `P0-W7` |
| R-19 nothing disappears silently | `P0-W2`, `P0-W3a`, `P0-W3b`, `P0-W3c`, `P0-W4a`, `P0-W4b`, `P0-W5`, `P0-W6b`, `P0-W6c` |

## P1 requirement coverage

Every P1 requirement and every P1 generation input has a work item, or a
recorded reason it needs none. A P1 requirement with no row is a planning
defect, not a scheduling choice.

| Requirement or input | Work items |
|---|---|
| R-5 trivial shortcuts | `P1-W5` |
| R-9 steps 6–10 | `P1-W1` (the tiers), `P1-W7` (the chain) |
| R-10 no CAD model above 1% | `P1-W3` |
| R-11 varied answers | `P1-W3` |
| R-12 balance at every step count | `P1-W3` |
| R-16 transfer contamination | `P1-W2` (retired; no consumer) |
| R-17 review up to 10 steps | `P1-W1` |
| R-18 reproduction, licence, publication | `P1-W4` |
| R-21 fast iteration | Satisfied by the dev sample, the top-up, and the review-ledger carry; no item |
| PRD section 10 split proportions | `P1-W3` |
| PRD section 11 documentation deliverable | `P1-W4` |
| P1 task vocabulary (task-structure section 2) | `P1-W6` |
| P1 graph inputs (graph-content sections 2–4) | `P1-W6` |
| Multi-step reference (task-structure section 2.2 and Q10) | `P1-W7` |

## Owner verification points

The owner is not in the loop for code or mechanical checks; the tests own those.
The owner is in the loop for three judgements: whether a task reads as a
question a careful person can answer, whether the answer is the right answer,
and whether a miss is acceptable. Extraction correctness is a mechanical claim
at P0: the completeness report and `extraction_capability_coverage` own it. A
per-cell verified oracle is `P2-W4`; it is promoted only when owner or agent
manual review finds persistent, recurring extraction failures.
[`manual-verification-protocol.md`](manual-verification-protocol.md) turns these
points into passes and names the seams they do not cover.

| Work item | Checkpoint | What the owner verifies | Frontend | Blocks | Time |
|---|---|---|---|---|---|
| `P0-W2` (done 2026-11-27) | the skeleton row | Does the prompt read as a question, and is the answer defensible? This is the first point at which the wording pipeline can be judged. | the dataset browser Tasks view on the skeleton row, and the recorded `pass` rows in the dataset release task review ledger | nothing; done | ~15 min |
| `P0-W3a` | the 100-program slice | Per-program graph entities, relations, measurements, and pair rows; the timing and import distributions against the `DS-ADR-15` budget; ten rejected programs with their reasons and dispositions. | the `02b` timing table, the scope-constants record, and the failure rows; a graph-only browser view is not contracted yet, so the graph itself is read from the completeness report | `P0-W3b` over the full pool | ~1–2 h |
| `P0-W3b` | the full-pool completeness report | Does every missing, orphan, or unclassified row have a contract sentence? The box-with-hole and rotated-box oracle records are offered as calibration evidence, not a release-gate requirement. | completeness report; the oracle records when consulted | `P0-W4a` | ~1 h |
| `P0-W3c` | the absence and residual ledgers | Does every absence account for an upstream subject, and does the sample contain a residual defect? | the dataset browser's read-only absence and residual ledger views; the absence view can hold the pre-release derivation before the first `05` export | `P0-W5` and the `P0-W6c` review gate | per the sampling policy |
| `P0-W4a` | the rendered definition sample | The quality gate before scale: 15–30 constructed definitions on real graphs, rendered through `04` and `05` `skeleton`, at least one per M2 target/answer group (`solid_state`/`volume`, `face`/`area`, `edge`/`length`). The owner waived the full review on 2026-11-28 because the skeleton prompt does not render clues; the deferred review moves to `P0-W6a`. | the dataset browser Tasks view over the rendered sample and its task review rows | `P0-W4b` (waived 2026-11-28; W4b may proceed); the sample comes from the first M2-only `P0-W5` plan revision | ~1–2 h |
| `P0-W4b` | the full-vocabulary sample and yield | Does every matrix row have a real definition or a recorded deferral, and does the yield number support the release task count? | the dataset browser sample (definitions mode until `P0-W6a` renders prompts) and the [yield report](../../../docs/dataset/implementation/devtools/yield-report.md) | `P0-W5` | ~1–2 h |
| `P0-W5` | the deficit ledger | Accept or reject each miss and each expansion round. `known_misses` is an owner decision. | deficit ledger and plan | `P0-W6b` | ~30 min |
| `P0-W6a` | the first rendered prompts | Does each prompt read as a question, is the answer absent, and do the clue-bound entities resolve to the labelled scene entities? | the dataset browser Tasks view on the rendered release and its task review rows | `P0-W6b` | ~1 h |
| `P0-W6b` | the release checks and answer columns | Does every P0 check report a real pass or a justified `known_miss`, and are the answer columns the ones the grader uses? | release manifest and dataset card; the dataset browser for the sampled rows | `P0-W7` | ~1 h |
| `P0-W6c` | the blocking review gate | Every required sampling cell has a current `pass`; a `defect` blocks the export. | the dataset browser review queue and the task review ledger | export | per the sampling matrix |
| `P0-W7` | release sign-off | Manifest, dataset card, `known_misses`, `release_id`. | release directory; the dataset browser for one last sample | publication | ~1 h |
| `P1-W1` | the per-tier PRD gate | The PRD section 6.1 release gate per tier: 30 tasks reviewed, or every task. | the dataset browser review queue and the task review ledger | the tier release | per tier |

### Review checkpoints are blocking

A checkpoint is an intermediate artifact the owner reviews before the work item
spends its next expensive step. At a checkpoint the implementing agent stops,
names the artifact path, gives one command that opens it, and lists the three or
four things to look at. The owner records `pass`, `defect`, or `pending`. A
`pass` is a review-ledger row when the artifact is a task row, and a dated note
next to the artifact otherwise. `pending` is not a pass and does not unblock the
next step. A `defect` becomes a named fix or work item, not a silent retry. An
agent that skips a checkpoint, or reports a checkpoint as passed without the
owner's verdict, has broken this protocol.

A checkpoint the owner cannot review may be waived only by the owner. The waiver
is recorded in this plan, names what was checked, what was not, and where the
deferred review is picked up. It unblocks the next work item but does not
satisfy the pass condition; the waived review stays visible in the plan until a
later checkpoint closes it.

A checkpoint artifact is reviewed in the dataset browser — the Vite app in
`tools/manual-verification/dataset-browser/` — not in a data file. The agent
starts the app, opens the artifact's view, and gives the one command that does
it. The owner is never asked to read a Parquet table, a parts directory, or a
JSON document: a review presented that way has not been prepared.

A view the browser does not implement is a blocking gap and a work item, not
owner homework, unless the owner agreed in advance to an interim form and this
plan records the agreement and its reason. The extraction checkpoints are report
reviews today under that rule. An agent does not choose the interim form, and
does not turn a deferred view into a data-file handoff.

The checkpoint for a work item is named in the table above; a work item with no
checkpoint is a mechanical change whose tests own it. The extraction checkpoints
(`P0-W3a`/`P0-W3b`) are the report reviews the previous paragraph allows,
because the browser has no graph-only input: it renders task rows, not a bare
`02c` graph. A graph-only input mode is a work item if the owner wants those
reviews in the frontend.

- The `P0-W2` skeleton review is complete: the owner recorded `pass` on the
  three rows on 2026-11-27. The two extraction-graph oracles it named remain
  `proposed` calibration records; per-cell verification is `P2-W4`.
- The `P0-W4a` sample needs no separate view: `04` and the `prompts.yaml`
  templates exist from `P0-W2`, so the sample is rendered and reviewed as
  ordinary task rows. The earlier `--definitions-only` input is withdrawn; a
  definitions Parquet handed to the owner is a protocol break, not a checkpoint.
- `P0-W2` and `P0-W4a` are cheap, and they are where definition and wording
  defects are fixed while the prompt copy and the constructor are still moving.
  W4a's full wording review is deferred to `P0-W6a` because the skeleton does
  not render clues; do not defer it further to `P0-W6c`: a defect there costs a
  re-render, a new `prompt_sha256`, and a fresh review of that cell.
- The dataset release task review ledger is written from `P0-W2` on by the
  dataset browser's approval action, so no owner judgement is throwaway.
  `tools/manual-verification/dataset_browser.py` and the ledger are the one
  human review frontend in
  [`devtools/dataset-browser.md`](../../../docs/dataset/implementation/devtools/dataset-browser.md);
  the coverage-gap queue with the full matrix lands in `P0-W6c`.
- `P0-W3b`'s oracle records are calibration evidence, not a release-gate
  requirement: a `proposed` record is not evidence until a human verifies it,
  and a verified record the checker disagrees with is a checker defect. A
  recurring failure is the signal that promotes `P2-W4`; a one-off failure is
  fixed as a defect.

## Related plans

| Document | Owns |
|---|---|
| [`docs/development-plan.md`](../../../docs/development-plan.md) | Project phases 0–6, the schedule. `Phase 1` consumes the `P0` list, then the `P1` list. |
| This document | The `P0`/`P1`/`P2` work lists and where each contract gap lands. |
| [`plans/nov/19/03b-task-construction-design.md`](../19/03b-task-construction-design.md) | The `03b` construction algorithm and `03b-M1`–`03b-M5`. |
| [`plans/nov/21/dataset-architecture-audit.md`](dataset-architecture-audit.md) | The `DA-*` findings this plan schedules. |
| [`plans/nov/21/performance-audit.md`](performance-audit.md) | The `PA-*` findings, closed as decisions in `ef3ac58`; `PA-2`'s implementation gap closed in `aab1512`. |
| [`docs/dataset/implementation/missing-contracts.md`](../../../docs/dataset/implementation/missing-contracts.md) | The live `MC-*` backlog. |
| [`docs/dataset/requirements/decisions.md`](../../../docs/dataset/requirements/decisions.md) | The `DS-REQ-*` decisions every work item implements. |
| [`docs/dataset/implementation/decisions.md`](../../../docs/dataset/implementation/decisions.md) | The `DS-ADR-*` decisions every work item implements. |

## What is already done

The scaffold and `P0-W2` are green
(`(cd generator && go test -count=1 ./...)`, `uv run pytest`):

- `generator/main.go`, `generator/internal/run/` — flags, pipeline stage
  selection, exit codes, usage, the `Run`/`Status`/`List` interface, resume,
  forced recompute, and the `03b`/`04` revision-part resume (`MC-75`,
  `aab1512`);
- `generator/internal/shared/` — typed artifact tables, the failure record and
  its merge, the run manifest and lock, the sharded part writer, the cache
  index, the `balance.yaml`, `release-checks.yaml`, and `tolerance.yaml`
  loaders, the worker bridge, and the checked-in worker JSON Schema;
- `generator/python/cadqa_dataset_generator/` — the worker protocol with typed
  per-pipeline-stage request and response, plus `01d`, `02a`, and `02b`;
- the implemented pipeline stages on the fixture pool: `01a`–`01e`, `02a`–`02c`
  with a `GraphCompletenessReport` per program, the `03a` one-cell plan,
  `03b-M1`, `04`, and the `05` `skeleton` export;
- `TestPipelineEndToEnd` in `generator/internal/run`, implementing
  `testing/00-end-to-end.md`, including the rerun, forced pipeline stage,
  corrupt part, rejection, shared-cache, and interrupt cases;
- the test contracts for every pipeline stage, the golden record,
  `prompts.yaml`, and `tolerance.yaml`;
- the graph completeness contract, the extraction-graph oracle format and two
  `proposed` records, the oracle builder, and the task-construction oracle set
  with its schema, runner, and verifier (all thirteen records `verified`);
- `tools/manual-verification/dataset_browser.py`, its frontend, the dataset
  release task review ledger write, the coverage-gap review queue and its
  review-cell matrix, the clue-coloured scene with labels, the `pending`
  verdict, and the read-only absence and geometry residual ledger views.

So `P0-W3` is not "make the chain run"; it is depth on the real pool. `P0-W3a`
is the extraction and execution slice; `P0-W3b` is the full-pool completeness
and oracle calibration; `P0-W3c` is absence and residual accounting. The
row-level resume already landed in `aab1512`. Do not grow `03`–`05` past their
`P0-W2` bodies before `P0-W4b`: a body that guesses its typed models is a second
schema to maintain.

## What not to do

- **Do not harden `01` beyond the fixture pool before `P0-W3a`.** Its only
  consumer is `02`; rejection cases should be driven by real pool failures in
  `P0-W3a`.
- **Do not build `05`'s full check suite before `03b`.** The `superseded` bound
  logic exists because construction can make a bound impossible; the checks and
  the constructor are tuned together.
- **Do not fix `graph_schema_version` before `DS-REQ-10` is implemented.** A
  schema change after `P0-W3a` invalidates every graph and every `03b` unit.
- **Do not design all typed models in one pass.** The docs own the models; the
  code derives them one pipeline stage at a time.
- **Do not run the real pool without resume.** `P0-W2` proves it with the
  interrupt test; a `P0-W3b` pass that bypasses it turns a 12.5-hour execution
  into a single-point failure.
- **Do not pull `P1` work into `P0`.** The 6–10 tiers, the P1 task vocabulary,
  and the P1 balance bounds wait for the P0 release; only the family-to-split
  registry writer is early, because the first release would otherwise become the
  migration. The 2026-12-01 submission scope names the one exception: the tier
  and vocabulary work may run alongside the release.
- **Do not read `missing-contracts.md` as the status of the contract
  close-out.** It is explicitly ephemeral and tracks the entries someone
  remembered to file. The contract close-out is closed and no `MC-*` entry is
  open at this update. The owner document is still the only evidence that a
  contract exists.

## Quality gates

These are the numbers that decide whether the plan still holds. Record each in
the run manifest or the work-item note.

| Quality gate | Work item | Kills the plan if |
|---|---|---|
| Tasks per program on real graphs | `P0-W4b` | The yield cannot reach 10,000 tasks within the 20%/3-round expansion |
| Per-program execution wall clock and peak memory | `P0-W3b` | The full pool does not fit the available machine time |
| `03b` attempts per accepted task | `P0-W4b` | It exceeds the `TG-10` budget |
| Construction limits (candidates, facts, expansions, rechecks) | `P0-W4b` | The measured pass cannot fill the quota targets within them |
| Realized must-extract cells | `P0-W3b` | A declared must-extract cell appears in no accepted graph's completeness report |
| Completeness report on the 100-program slice | `P0-W3b` | A missing, orphan, or unclassified row has no disposition |
| Absence ledger rows | `P0-W3c` | An absent program has no ledger row or no disposition |
| Time from a program change to a new reviewable row | `P0-W6` | It requires a full corpus rerun (`R-21`) |
| Import cost as a share of the execution budget | `P0-W3a` | It stays at 7–9% per program after `EX-22` |
| P0 requirement coverage | Contract close-out, then the work list | A P0 requirement has no work item in the coverage table |
