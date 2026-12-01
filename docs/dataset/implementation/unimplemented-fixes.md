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

### UF-1 — a 0-clue question does not name the target by a condition

**Owner docs:**
[`task-structure.md`](../requirements/task-structure.md#21-task-target) §2.1 and
[`reference-forms.md`](../requirements/views/reference-forms.md#the-task-target)
§The task target.
**Status:** blocked by `task-structure.md` Q9.

The doc says a target carries a condition; a category with one member is not a
reference, and a task with no clue carries the condition in the question. The
reference-forms example is `the circular CadQuery profile`, not `the target
CadQuery profile`.

The code does not implement it. `04` fills the `target_label` placeholder from
`target_category` in `render_question.go::questionValues`, and every question
template in `generator/config/prompts.yaml` renders the shell
`the target {{target_label}}`. There is no 0-clue condition path.

The 2026-11-30 release (`run0002`) has 1,052 0-clue rows that are not CadQuery
profile tasks, and every one uses the shell:

| Target | Answer | Rows | Rendered phrase |
|---|---|---:|---|
| Solid state | Count | 1,028 | `the target solid state` |
| Region | Position | 22 | `the target region` |
| Face | Area | 1 | `the target face` |
| Edge | Position | 1 | `the target edge` |

The 140 0-clue CadQuery profile/area rows in the same release are removed by
the 2026-11-30 rejection on the next run.

The 22 region rows say `the target region` because `run0002` predates
`DS-REQ-47`. That decision fixes the wording to `the target added material`, so
the surviving gap for them is this entry's missing condition; their
construction-only answer is the P1 floor
([`docs/experiments/2026-11-30-zero-clue-task-audit.md`](../../experiments/2026-11-30-zero-clue-task-audit.md)).

**Why not a plan item.** A renderer and template change; no new stage, schema,
or dataset revision.

**Verification.** A rendered 0-clue task whose category has one candidate names
that candidate's condition (for example `the torus face`), and a rendered
0-clue task whose category has several candidates is rejected or names a
condition that selects one.

**Blocked by.** Q9 asks whether the condition rule stays. If it is withdrawn,
withdraw this entry and record the shell as the contract.

### UF-2 — the final solid state is named "the target solid state"

**Owner doc:**
[`task-structure.md`](../requirements/task-structure.md#21-task-target) §2.1.
**Status:** blocked by `task-structure.md` Q9.

The doc says the question says `the final solid state`, and the
`the target solid state` shell is allowed only for that state. The code renders
`the target solid state` for all 1,028 0-clue count rows in `run0002`. Each of
those programs has 2–76 solid-state nodes, so `target` does not tell the reader
which state the count is on.

**Why not a plan item.** A template variant or a special case in `04`.

**Verification.** A 0-clue solid-state count task renders `the final solid
state`.

**Blocked by.** Q9 decides whether any qualification stays. The final-state
wording can ship independently if Q9 keeps it.
