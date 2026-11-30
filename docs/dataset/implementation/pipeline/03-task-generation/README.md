# Task generation module

**Status:** draft, 2026-11-30. Working contract for pipeline stage `03`.

This document is the entry point for the `03` task-generation module. It states
what the module consumes, what it produces, how the sub-steps divide the work,
and where each contract lives. The sub-step input/output table stays in
[`../03-task-generation.md`](../03-task-generation.md).

Task generation is a module rather than a single step because it owns four
sub-steps, a fill loop, a search, a validity contract, and a
candidate-to-release selection (`DS-REQ-28`, `TG-20`, `TG-21`). `03a` and `03b`
are folders: each holds the contract for its pipeline stage in `README.md` and
its sub-documents under lettered names (`a-`, `b-`, `c-`, `d-`). The capability
census and the measured capability profile live in `algorithm/`, and decisions
scoped to this module live in `decisions.md`.

## Input

- `CadGraph` from `02c`, one per active program;
- `ProgramMetadata` from `01a`;
- `ProgramSelection` from `01b`, including family, split, and program tier;
- dataset release targets from the release contract;
- the release implementation scope;
- the current `TargetLedger` from a previous pass, empty on the first pass;
- the measured per-program capability profiles from a previous pass, empty on
  the first pass;
- `ProgramReassignmentRequest` when `03c` chose the fast loop.

## Output

- `TaskDefinition` records, one per accepted candidate task, with the answer
  evidence and the answer-equivalent set;
- `TargetLedger`, carrying every target's accepted and remaining count, the
  measured per-program capability profile, and the deficit/decision record;
- a `ReleaseSelection` naming the selected `task_id`s and the unselected
  candidates;
- control records from `03c`: `ProgramReassignmentRequest`, `ProgramRequest`,
  or `AcceptedMiss`.

The release set is a deficit-led subset of the candidate pool. The candidate
definitions are not all release rows.

## Process

```text
CadGraph ──► 03a allocate targets ──► TaskQuotaPlan + TargetLedger
                                         │
                                         ▼
                                    03b fill rounds ──► TaskDefinition + TargetLedger
                                         │
                                         ▼
                                    target remains? ──► 03c
                                                          ├── fast: reassign ──► 03a
                                                          ├── slow: request programs ──► 01b
                                                          └── accept the miss
                                         │
                                         ▼
                                    03d select release ──► ReleaseSelection
```

The fill loop is bounded. It stops when the candidate target is filled, the run
budget is exhausted, or no request has a positive expected return. The `03c`
loop is bounded by the expansion rule. `03d` runs once after the loop settles.

## Documents

| Doc | Contract |
|---|---|
| [`03a-allocate-task-quotas/README.md`](03a-allocate-task-quotas/README.md) | Target allocation, the plan, the initial target ledger, and split assignment. |
| [`03a-allocate-task-quotas/a-support-derivation.md`](03a-allocate-task-quotas/a-support-derivation.md) | The support-table derivation, the census, and the measured capability profile. |
| [`03a-allocate-task-quotas/b-balance.md`](03a-allocate-task-quotas/b-balance.md) | The balance policy and the conditional share. |
| [`03a-allocate-task-quotas/c-quota-allocation.md`](03a-allocate-task-quotas/c-quota-allocation.md) | The plan, release and candidate targets, the ledger, program capacity, and split assignment. |
| [`03a-allocate-task-quotas/d-replan.md`](03a-allocate-task-quotas/d-replan.md) | Residual replanning and the allocation details `03a` records. |
| [`03b-construct-task-definitions/README.md`](03b-construct-task-definitions/README.md) | Task validity, identity, step accounting, and the candidate pool. |
| [`03b-construct-task-definitions/a-construction.md`](03b-construct-task-definitions/a-construction.md) | Graph boundary, target binding, clue schema, validity, and the search algorithm. |
| [`03b-construct-task-definitions/b-answer-semantics.md`](03b-construct-task-definitions/b-answer-semantics.md) | Answer step, format, multiple-choice pool, resolver, evidence, and equality. |
| [`03b-construct-task-definitions/c-definition-identity.md`](03b-construct-task-definitions/c-definition-identity.md) | Canonical order, serialization, the three hashes, and provenance. |
| [`03b-construct-task-definitions/d-fill-scheduler.md`](03b-construct-task-definitions/d-fill-scheduler.md) | The fill rounds, request shape, budgets, fairness, and stop details. |
| [`03c-resolve-deficits.md`](03c-resolve-deficits.md) | Deficit classification, reassignment, and program requests. |
| [`03d-select-release-tasks.md`](03d-select-release-tasks.md) | The release deficit fill, the soft clue rows, the bounded repair, unselected candidates, and determinism. |
| [`decisions.md`](decisions.md) | Decisions scoped to this module. |

## Algorithm

| Doc | Contract |
|---|---|
| [`algorithm/program-capability-census.md`](algorithm/program-capability-census.md) | Per-program summary of the task shapes its graph can support, and the measured capability profile. |
| [`algorithm/deficit-fill.md`](algorithm/deficit-fill.md) | The shared rank and driver for construction and release selection. |

The clue model itself is in
[`03b-construct-task-definitions/README.md`](03b-construct-task-definitions/README.md):
the clue types, the reference binding, and the clue reduction form. The
vocabulary is owned by `docs/dataset/requirements/task-structure.md`; this
module references it and does not restate it.
