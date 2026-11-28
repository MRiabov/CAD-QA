# 03b — Construct task definitions

**Parent:** [`../README.md`](../README.md).

**Purpose:** construct persisted task definitions into the task quota plan: task
target, ordered task clues, task answer step, gold answer, validity record, and
canonical identity.

**Input/output contract:** [`../../io-contracts.md`](../../io-contracts.md).

## Input / output

- Input: `CadGraph`, `TaskQuotaPlan`, and the current `DeficitLedger` on resume
  (empty on the first run).
- Output: `TaskDefinition` records and the updated `DeficitLedger`.

The records are Parquet shard parts. A `03b` unit is one task and its identity is
content, not the plan or the `03a` part hash: resume reads the committed parts and
skips a `task_id` already present with the same `definition_sha256`; a rejected
`task_id` is in the failure partition and is also skipped. A `task_id` whose
`definition_sha256` changed is superseded by the later revision, not rewritten in
place. A later revision appends a part instead of rewriting an accepted
definition. The decision is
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
| `split`, `subset` | Split and warmup/main label assigned by `03a`. |
| `graph_schema_version`, `definition_schema_version` | Versions needed to reproduce the definition. |
| `state_scope` | Which solid states the task may refer to. `final` in P0 (`DS-REQ-08`). |
| `possible_answer_count` | The size of the initial possible-answer set for the target category in the state scope, before any task clue narrows it. |
| `target_category` | Task target category from `requirements/task-structure.md`. |
| `target_binding` | The concrete graph entity the task asks about. P0 binds an entity; a scalar measurement-instance binding is deferred. |
| `task_clues` | Ordered typed task clues. |
| `clue_reduction_form_profile` | The ordered `(clue_type, clue_reduction_form)` pair for every clue. Derived from `task_clues`. |
| `answer_meaning`, `task_answer_step` | What the answer is about and the step that produces it. |
| `answer_parameter` | The declared point kind for a position (`position_point`, not coordinates), the point for a membership, the category for a topology change, the directed axis for a face–axis angle, null otherwise. |
| `reference_clue_id` | For a `Distance` or pair `Angle` answer, the clue whose bound set the answer reads. Null for every other meaning. Part of `definition_sha256`. |
| `native_answer_format`, `answer_format` | The meaning's native format and the format the prompt will request. |
| `gold_answer`, `tolerance`, `scoring_rule` | Answer data. `gold_answer` is an `AnswerValue` and `tolerance` is a `Tolerance`; both use canonical decimal text for numbers and match the release columns. CadQuery is unitless, so the answer has no unit field. |
| `answer_schema_version` | Version of the answer representation: the answer formats, the canonical text rules, and the answer evidence shape. Hashed by `answer_sha256`. |
| `answer_evidence` | Typed `AnswerEvidence`: rule, references, the answer-equivalent count and shared answer, and the point probe. The full set stays in the definition; `04` copies the count and shared answer into the release column. |
| `choice_pool` | The ordered, labeled options when multiple choice is planned: label, answer value (an entity answer for identity), the subject entity, typed distinguishing facts, and the P2 error mode. Empty otherwise. |
| `task_clue_step_count`, `task_reasoning_step_count` | Step accounting. |
| `geometry_required` | Whether at least one task reasoning step (a task clue step or the task answer step) depends on the built shape. Derived from the solution sequence in [`a-construction.md#geometry-requirement`](a-construction.md#geometry-requirement). |
| `validity_record` | Typed check results and the answer-uniqueness result. A P1 `shortcut_resistance` entry carries the dependency operation count, the topology flag, the verdict, and the reason; no dependency chain is stored. |
| `provenance` | Constructor version, seed, and input versions. Assignment, not content. |

The P1 R-5 quality gate is defined in
[`a-construction.md#shortcut-resistance`](a-construction.md#shortcut-resistance);
its requirement is
[`requirements/shortcut-resistance.md`](../../../../requirements/shortcut-resistance.md).
A P0 run records no `shortcut_resistance` entry.

The definition must be sufficient to reproduce the task without re-running task
construction. `04` may render text, but it must not reorder or relabel the choice
pool, bind a new target, compute the answer, or decide validity.

## Documents

| Doc | Contract |
|---|---|
| [`a-construction.md`](a-construction.md) | Graph boundary, target binding, clue schema, validity, step accounting, attempt budget, and the search algorithm. |
| [`b-answer-semantics.md`](b-answer-semantics.md) | Answer step, format, multiple-choice pool, resolver, evidence, and equality. |
| [`c-definition-identity.md`](c-definition-identity.md) | Canonical order, serialization, the three hashes, and provenance. |

## Open questions

- **Q6** (P2). How are plausible, deterministic near-miss choices generated and
  validated?
  - **Recommendation:** start from the correct task solution and apply one
    controlled error: an adjacent entity, the wrong solid state, the wrong
    operation, a swapped comparison, a different measurement, or an off-by-one
    count. Validate against the graph, then add each near miss to the pool before
    the pool is ordered. For a multi-step task, a near miss should satisfy most
    task clues and fail at least one. Record its `error_mode`. P0 and P1 do not
    require this audit.

## Resolved questions

- **Q2.** *Resolved 2026-10-21.* Option B: atomic predicates. Each relation or
  property is one task clue and one task clue step. A list item that states a
  relation and a property is split into two task clues. A chain is not one task
  clue; it is a P2 ordered sequence of relation task clues, one step per
  relation. Task clues are rendered as numbered list items, not prose.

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
[`../../testing/03-task-generation/03b-construct-task-definitions/README.md`](../../testing/03-task-generation/03b-construct-task-definitions/README.md), and the
golden record format is in [`../../testing/golden/README.md`](../../testing/golden/README.md).
