# Unimplemented fixes

**Status:** ephemeral ledger, 2026-11-30. A fix listed here is already written
into the docs — a contract was patched or a decision was recorded — but the code
does not implement it. The entry is smaller than a plan work item and is not a
contract, an open question, or a missing contract. The owning document is
authoritative; if its contract changes, the entry changes or is deleted.

## What belongs here

- a doc sentence that states a behaviour the code contradicts;
- a decided wording, guard, or field the code does not produce;
- a doc-only fix that needs no new milestone, dataset revision, or decision.

## What does not

- an absent or contradictory contract:
  [`missing-contracts.md`](missing-contracts.md);
- a decision the owner has not made: [`open-questions.md`](open-questions.md);
- work that needs a milestone, a schema change, or a new pipeline stage: the
  implementation plan.

## Lifecycle

One entry per gap, numbered `UF-N`. An entry names the owning doc, the doc
sentence, the code location, the observed behaviour, the verification that
would close it, and its status. Statuses:

- `open` — the doc is decided and the code is missing;
- `blocked` — an open question or missing contract decides whether the doc
  stands;
- `withdrawn` — the doc changed instead of the code.

Delete an entry when the verification passes; do not keep closed entries as
history. A fix that needs a milestone belongs in the plan, with at most a
one-line pointer here.

## Open

### UF-7 — Operation value answers are never supported

**Owner docs:**
[capability coverage](../requirements/views/capability-coverage.md#p0-answer-meanings),
[support derivation](pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md),
and [`task-structure.md`](../requirements/task-structure.md) §§2.1 and 2.4.
**Status:** blocked on
[`MC-116`](missing-contracts.md#mc-116--the-operation-target-phrase-and-candidate-set-are-undefined).

`capability-coverage.md` gives `operation` the `material_change` and
`topology_change` answer meanings, read from `volume_change` and
`topology_change`; `support-table.json` supports both at steps 1–3; and
`task-structure.md` makes Operation a P0 target and both meanings P0. The code
never offers the cell:

- `censusGraph.candidates` in the `03a` census
  (`generator/internal/stages/03-task-generation/03a-allocate-task-quotas/`)
  returns every operation entity. Operation entities carry no `state_id`, so
  the final-state filter removes none of the CadQuery workplane, CadQuery
  selector, sketch, or path operations.
- `stepBoundFor` then calls `measurementAnswerText` for every candidate.
  `volume_change` and `topology_change` are written only on the operations that
  produce a solid state. One unmeasured operation then rejects the cell for the
  whole program.
- `answerMeaningsForCategory` does list `operation` with the two meanings,
  but the census never emits them; `03b`’s capability profiles carry
  `operation` only with `identity`.

**Observed (run0003).** The release exports 0 operation targets, 0
`material_change`, and 0 `topology_change`. The target ledger has 49 unfilled
`operation` target slots and `capability_deficit` decisions for both meanings.
No program of the 130 in the run has every operation measured, so no program can
offer either cell. The `operation + identity` cell is also unaccepted (27
profiles, 0 accepted attempts); the missing prompt-safe operation description is
tracked by `KI-DS-REQ-21` in
[`dataset-kernel-known-issues.md`](../../../plans/nov/19/dataset-kernel-known-issues.md#ki-ds-req-21--taskdefinition-has-no-prompt-safe-entity-description),
and that is a second blocker, not the cause of the zero for those two answer
meanings.

**Verification.** `MC-116` fixes the operation target phrase and candidate set.
A program whose operation set mixes CadQuery workplane, CadQuery selector, and
solid-producing operations then reports `operation + material_change` and
`operation + topology_change` in its census; `03b` constructs at least one task
for each; the target ledger’s `capability_deficit` rows for the two meanings
disappear.
