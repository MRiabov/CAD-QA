# 03b — Construct task definitions

**Parent:** [`../README.md`](../README.md).

**Purpose:** construct persisted task definitions into the task quota plan: task
target, ordered task clues, task answer step, gold answer, validity record, and
canonical identity.

**Input/output contract:** [`../../io-contracts.md`](../../io-contracts.md).

## Input / output

- Input: `CadGraph`, `TaskQuotaPlan`, the current `TargetLedger`, the measured
  per-program capability profiles, and the `fill` policy.
- Output: `TaskDefinition` records for the candidate pool, the updated
  `TargetLedger` with accepted, remaining, and decision counts, the measured
  `ProgramCapabilityProfile` table, and the failure rows. The program capability
  profile is a separate Parquet table, not a ledger field: the ledger carries
  counts and decisions, and the program capability profile carries what
  construction measured per program and cell
  ([`glossary.md`](../../../../../glossary.md)).

`03b` fills the candidate targets. It does not choose the release set; that is
`03d` select release tasks.

The records are Parquet shard parts. A `03b` row is one task and its identity is
content, not the plan or the `03a` part hash: resume reads the committed
parts and skips a `task_id` already present with the same `definition_sha256`; a
rejected `task_id` is in the failure partition and is also skipped. A `task_id`
whose `definition_sha256` changed is superseded by the later revision, not
rewritten in place. A later revision appends a part instead of rewriting an
accepted definition. The decision is
[`DS-ADR-07`](../../../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list);
the persistence and resume rules are in
[`../../../run-contract.md`](../../../run-contract.md#4-incremental-parquet-persistence).

## Task definition

A `TaskDefinition` is the complete, answer-bearing construction record for one
task. It is not prompt text and not a loose task tuple. It is what `04` renders.

| Field | Meaning |
|---|---|
| `task_id` | `cadqatask:<sha256>` over the canonical task identity. It does not encode the gold answer. |
| `definition_sha256` | Hash of the canonical task content and the inputs that change it. Assignment is excluded. The provenance block is not hashed as a block, but the provenance inputs that change the content are covered. |
| `answer_sha256` | Hash of the answer and scoring fields, computed at construction and copied by `04`. It excludes `answer_evidence`. |
| `program_id`, `program_sha256` | CadQuery program identity. |
| `cadevolve_program_family_id` | Program family used for split isolation. |
| `split` | Split assigned by `03a`. |
| `graph_schema_version`, `definition_schema_version` | Versions needed to reproduce the definition. |
| `state_scope` | Which solid state the task binds: `final`, or one `intermediate` state named by `state_operation` (`DS-REQ-08`). |
| `target_state_multi_body` | Whether the bound state is a compound of more than one body, derived from the connected components of its face `adjacent_to` graph. `04` renders the multi-body convention when it is true (`prompt-content.md` section 1.1). |
| `possible_answer_count` | The size of the initial possible-answer set for the target category in the state scope, before any task clue narrows it. |
| `target_category` | Task target category from `requirements/task-structure.md`. |
| `target_binding` | The concrete graph entity the task asks about. P0 binds an entity; a scalar measurement-instance binding is deferred. |
| `reference_sets` | The named reference sets a multi-step reference binds: label, category, state scope, one declaration condition, the declared member count, and the set clue ids. Empty when the task binds no named set. |
| `task_clues` | Ordered typed task clues, including every set clue. |
| `clue_reduction_form_profile` | The ordered `(clue_type, clue_reduction_form)` pair for every clue. Derived from `task_clues`. |
| `answer_meaning`, `task_answer_step` | What the answer is about and the step that produces it. |
| `answer_parameter` | The declared point kind for a position (`position_point`, not coordinates), the point for a membership, the category for a topology change, the directed axis for a face–axis angle, null otherwise. |
| `reference_clue_id` | For a `Distance` or pair `Angle` answer, the clue whose bound set the answer reads. Null for every other meaning and for a named reference set, which uses `reference_set_label`. Part of `definition_sha256`. |
| `reference_set_label` | For a pair answer that reads a named reference set, the set's label. Null otherwise. Part of `definition_sha256`. |
| `native_answer_format`, `answer_format` | The meaning's native format and the format the prompt will request. |
| `gold_answer`, `scoring_rule` | Answer data. `gold_answer` is an `AnswerValue` and uses canonical decimal text for an exact number; `scoring_rule` selects exact, numeric, or structured comparison. The definition carries no tolerance: the tolerance is derived from the exact answer and the release precision. CadQuery is unitless, so the answer has no unit field. |
| `answer_schema_version` | Version of the answer representation: the answer formats, the canonical text rules, and the answer evidence shape. Hashed by `answer_sha256`. |
| `answer_evidence` | Typed `AnswerEvidence`: rule, references, the answer-equivalent count and shared answer, and the point probe. The full set stays in the definition; `04` copies the count and shared answer into the release column. |
| `choice_pool` | The ordered, labeled options when multiple choice is planned: label, answer value (an entity answer for identity), the subject entity, the identity description point (the subject's centroid) or the non-identity typed distinguishing facts, and the P2 error mode. Empty otherwise. |
| `task_clue_step_count`, `task_reasoning_step_count` | Step accounting. `task_clue_step_count` counts clue steps and reference condition steps; `task_reasoning_step_count` adds the answer step when one is present. |
| `geometry_required` | Whether at least one task reasoning step (a task clue step, a reference condition step, or the task answer step) depends on the built shape. Derived from the solution sequence in [`a-construction.md#geometry-requirement`](a-construction.md#geometry-requirement). |
| `validity_record` | Typed check results and the answer-uniqueness result. A P1 `shortcut_resistance` entry carries the dependency operation count, the topology flag, the verdict, and the reason; no dependency chain is stored. |
| `provenance` | Constructor version, seed, and input versions. Assignment, not content. |

The P1 R-5 quality gate is defined in
[`a-construction.md#shortcut-resistance`](a-construction.md#shortcut-resistance);
its requirement is
[`requirements/shortcut-resistance.md`](../../../../requirements/shortcut-resistance.md).
A P0 run records no `shortcut_resistance` entry.

The definition must be sufficient to reproduce the task without re-running task
construction. `04` may render text, but it must not reorder or relabel the
choice pool, bind a new target, compute the answer, or decide validity.

## Documents

| Doc | Contract |
|---|---|
| [`a-construction.md`](a-construction.md) | Graph boundary, target binding, clue schema, validity, step accounting, and the search algorithm. |
| [`b-answer-semantics.md`](b-answer-semantics.md) | Answer step, format, multiple-choice pool, resolver, evidence, and equality. |
| [`c-definition-identity.md`](c-definition-identity.md) | Canonical order, serialization, the three hashes, and provenance. |
| [`d-fill-scheduler.md`](d-fill-scheduler.md) | The fill rounds, request shape, program effort ceiling, search memo, fairness, stop details, and the target-ledger update. |

## Dev cache

A `03b` pass over the pool is 384.8 s on the reference host, above the 30-second
threshold the dev cache uses (`DR3` of
[`plans/nov/29/dev-reuse-and-declared-invalidation.md`](../../../../../../plans/nov/29/dev-reuse-and-declared-invalidation.md)),
so `03b` has a dev namespace beside `02b`. `generator run` is a dev run and
`--exact` never reads a dev entry. A dev run is not a certification pass: a
reused row keeps the provenance it was constructed under (`DS-ADR-07`,
[`../../../run-contract.md`](../../../run-contract.md#8-cache)).

The dev unit is one program's construction pass, not one task. The exact unit is
one task's definition and resume still skips it by `task_id` and
`definition_sha256`, but a construction pass cannot be split into tasks without
re-running the search it exists to avoid (`TG-10`). A dev entry holds what the
pass produced for that program: the accepted definitions, the rejection rows,
and the deficits it left, so a reused unit contributes the same rows a
constructed one would. A reused unit records no construction cost sample,
because it did not search.

The dev key is the canonical hash of:

- `program_sha256` and the program's unmodified `graph_identity_sha256`. The
  graph identity already names the graph builder, the graph schema, the
  tolerance policy, the scope constants, and the implementation scope
  (`GraphIdentity` in `02c`), so a graph change is a new key;
- the request set for the program: the target cells, desired counts, per-request
  attempt and search budgets, preferred clue types, and the split;
- the definition and answer schema versions, and the constructor vocabulary
  version.

The unit is one program. A changed request set rewrites the key and re-runs the
program's pass; accepted definitions are still reused by `task_id` and
`definition_sha256`.

The search memo is the per-question form
([`d-fill-scheduler.md#search-memo`](d-fill-scheduler.md#search-memo)): it is
keyed by the question, not by the request set, and holds the witness outcome
(`definition`, `rejected`, `proven_none`, `unknown`). It is cap-neutral and is
shared across rounds, re-entries, and plan revisions; the dev cache stays the
program-level demand unit.

It does not name `constructor_version`, the construction seed, or the search
limits. Those are atoms a declared invalidation rule narrows, so a constructor
code change recomputes the units whose criteria match and reuses the rest.

The constructor vocabulary version moves only when the closed fact, clue, and
answer vocabulary or the choice-pool rule changes, because that changes the set
of things a definition can say. A search, validity, or serialization change
bumps `constructor_version` alone. A vocabulary change bumps both, as `TG-13`
requires, and it is the one full pass the dev cache cannot avoid (`TG-17`).

A dev entry is `<cache_dir>/03b-construct-task-definitions/dev/<dev_key>/`:
`entry/definitions.parquet` and `entry/failures.parquet` hold the unit's rows,
and `provenance.json` and `deficits.json` sit beside them. A lookup reads the
entry instead of linking it into the run, because the pass merges a unit's
definitions into its shard parts rather than writing one part per program
([`../../../run-contract.md`](../../../run-contract.md#4-incremental-parquet-persistence)).
A corrupt or unreadable entry is removed, and an entry without its
`provenance.json` or `deficits.json` is incomplete: either way the unit is
constructed again rather than reused with rows whose deficits vanished.

### Declared invalidation

A rule for this pipeline stage ships in `generator/config/invalidations/` in the
same commit as the change it describes. It names one atom and `when` criteria
over the constructible traits of the definitions the unit's dev entry holds.

The atoms are `constructor_version` and `construction_seed`. The criteria are:

| Criterion | Trait |
|---|---|
| `target_categories_any` | `target_category` of an accepted definition. |
| `answer_meanings_any` | `answer_meaning` of an accepted definition. |
| `answer_formats_any` | `answer_format` of an accepted definition. |
| `clue_types_any` | `clue_type` of a task clue. |
| `measurements_any` | The measurement a property clue reads, such as `face_area`. |
| `has_deficit` | Whether the unit left an underfilled request. |
| `programs_any` | The program hashes the rule names outright. |

```yaml
schema_version: 1
id: property-threshold-face-area
pipeline_stage: 03b-construct-task-definitions
change:
  atom: constructor_version
  from: 03b-m3-v3
  to: 03b-m3-v4
when:
  measurements_any: [face_area]
reason: the property threshold can land on the answer of a face-area clue
```

A unit is recomputed when its provenance holds `from`, the run holds `to`, and
its traits satisfy `when`; the matched rule and atom are logged and the entry is
replaced. A criterion its entry does not record is an input error, and so is an
atom of another pipeline stage
([`02b`](../../02b-execute-cadquery.md#declared-invalidation)).
An atom transition no rule names is undeclared: the unit is reused and the
finish line names the atoms, so a code change cannot pass unrecorded. The rule
is a work list, not content: it changes which units recompute, never a unit's
rows.

`units_reused` and `units_recomputed` on the finish line count the decisions per
program. A structural change — a graph identity, a plan input,
a schema version, or the vocabulary version — rewrites the dev key, so every
unit recomputes.

## Open questions

- **Q6** (P2). How are plausible, deterministic near-miss choices generated and
  validated?
  - **Recommendation:** start from the correct task solution and apply one
    controlled error: an adjacent entity, the wrong solid state, the wrong
    operation, a swapped comparison, a different measurement, or an off-by-one
    count. Validate against the graph, then add each near miss to the pool
    before the pool is ordered. For a multi-step task, a near miss should
    satisfy most task clues and fail at least one. Record its `error_mode`. P0
    and P1 do not require this audit.

- **Q7** (P2). Does the dev reuse pass still pay the `02c` part decode when
  every unit of the part is reused? The dev key names the graph identity, which
  the pass reads from the decoded part, so a fully reused part decodes its rows
  for no construction. The plan's `program_census` names the same identities, so
  a probe of the dev entries before the decode would answer a whole part; it is
  unmeasured, and it trusts a plan entry the decode would otherwise re-check.
  - **Recommendation:** measure a fully reused pass first. Add the probe only if
    the decode is the dominant remaining term, and re-check the plan entry
    against the decoded identity whenever the part is decoded anyway.

## Resolved questions

- **Q2.** *Resolved 2026-10-21.* Option B: atomic predicates. Each relation or
  property is one task clue and one task clue step. A list item that states a
  relation and a property is split into two task clues. A chain is not one task
  clue; it is one task clue per step. `task-structure.md` Q10 (2026-12-01)
  revises it to one target plus named reference sets, with each set clue and
  each target clue one step; the 2026-12-01 condition-count measure makes the
  declaration's defining condition a reference condition step too. Task clues
  are rendered as numbered list items, not prose.

- **Q4.** *Resolved 2026-10-21.* Multiple choice is valid for every answer
  meaning; it is a presentation wrapper, not a separate answer meaning. The
  native answer format is recorded with the answer meaning; multiple choice may
  be used when enough choices can be generated.

- **Q5.** *Resolved 2026-10-21.* A task is a duplicate when its canonical task
  identity is identical. Answer format, multiple-choice choices, and prompt
  wording are excluded because multiple choice is a presentation wrapper. The
  harness answer instruction is not definition content.

## Not here

Task quota planning, data expansion, prompt rendering, choice rendering, and
export. The construction test contract is in
[`../../testing/03-task-generation/03b-construct-task-definitions/README.md`](../../testing/03-task-generation/03b-construct-task-definitions/README.md),
and the golden record format is in
[`../../testing/golden/README.md`](../../testing/golden/README.md).
