# 03b construct task definitions — answer-bearing records

> Authoritative:
> `../../../03-task-generation/03b-construct-task-definitions/README.md` Models:
> `../../models/03-task-generation.md`

This folder mirrors the authoritative `03b` folder. The boundary for this
pipeline stage is here; the four phases are the lettered sub-documents.

READ:

- `CadGraph` from `02c`
- `TaskQuotaPlan` from `03a` → release and candidate targets, `program_census`,
  `family_assignment`
- the `TargetLedger` and the measured per-program capability profile table on
  resume; empty on the first run
- `fill` policy → `max_rounds`, `batch_size`, `max_total_attempts`,
  `max_total_expansions`, `attempt_budget`, `search_budget`,
  `exploration_budget`
- dev cache → one program's dev entry, when the run is a dev run and no declared
  invalidation rule selects that program; the key, entry, and rules are in the
  [authoritative dev cache contract](../../../03-task-generation/03b-construct-task-definitions/README.md#dev-cache)

WRITE:

- `TaskDefinition` Parquet `(task_id)` → candidate definitions with the fields
  declared in `../../models/03-task-generation.md`
- `choice_pool` is empty for every non-multiple-choice task
- `TargetLedger` `(plan_version, update sequence)` → accepted, rejected,
  attempt, and remaining counts by `(split, task reasoning step count, quota
  dimension, value)` and family; the rejection reason; a `DeficitClass` value
  (`probe_deficit`, `construction_deficit`) and the allocation detail where
  known
- the measured `ProgramCapabilityProfile` Parquet table → one row per program
  and cell: measured maximum step, attempt and accepted counts, probe success
  rate, expected attempts. The program capability profile is not a ledger row
- failure partition `03b_construct_task_definitions`
- dev cache → one dev entry per constructed program: its definitions, rejection
  rows, deficits, and provenance

## Phases

| Doc | Phase |
|---|---|
| [`a-construction.md`](a-construction.md) | Bind the target, build the clue chain, run the validity gates, and search for a definition. |
| [`b-answer-semantics.md`](b-answer-semantics.md) | Resolve the answer, build the choice pool, and define answer equality. |
| [`c-definition-identity.md`](c-definition-identity.md) | Canonical order, serialization, the three hashes, and provenance. |
| [`d-fill-scheduler.md`](d-fill-scheduler.md) | Score the target ledger, take a bounded batch, and update the ledger and capability profiles. |

## Rules

- The definition is complete enough to reproduce the task without re-running
  construction; `04` renders it and never recomputes an answer.
- A rejected definition writes a failure row and consumes no quota.
- An underfilled target is a deficit for `03c`; the fill scheduler does not loop
  forever inside one request.
- `03b` fills candidate targets; `03d` selects the release set.
