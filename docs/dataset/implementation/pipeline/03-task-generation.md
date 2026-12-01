# Pipeline stage 03 — Task generation

**Purpose:** allocate release and candidate targets, fill them with valid task
definitions, resolve true deficits, and select the release sample.

**Input/output contract:** [`io-contracts.md`](io-contracts.md).

## Sub-steps

| Sub-step | Responsibility | Doc |
|---|---|---|
| `03a` | Allocate release and candidate targets, assign families to splits, initialize the target ledger, and write the task quota plan. | [`03a-allocate-task-quotas/README.md`](03-task-generation/03a-allocate-task-quotas/README.md) |
| `03b` | Fill the candidate targets in deterministic rounds, validate task definitions, and update the target ledger and measured profiles. | [`03b-construct-task-definitions/README.md`](03-task-generation/03b-construct-task-definitions/README.md) |
| `03c` | Resolve deficits by reassigning current capacity or expanding program data. | [`03c-resolve-deficits.md`](03-task-generation/03c-resolve-deficits.md) |
| `03d` | Select the release set from the candidate pool and record unselected candidates. | [`03d-select-release-tasks.md`](03-task-generation/03d-select-release-tasks.md) |

## Sub-step contracts

| Sub-step | Input model | Output model | Persisted artifact |
|---|---|---|---|
| `03a` | `CadGraph`, `ProgramMetadata`, `ProgramSelection`, release targets, the current `TargetLedger`, committed accepted `TaskDefinition` rows, measured profiles, `ProgramReassignmentRequest` | `TaskQuotaPlan`, `TargetLedger` | Task quota plan Parquet, target ledger JSON, and the support table Parquet. |
| `03b` | `CadGraph`, `TaskQuotaPlan`, `TargetLedger` | `TaskDefinition`, `TargetLedger` | Candidate task definitions Parquet, the measured capability profile Parquet, failure records, and the updated target ledger. |
| `03c` | `TargetLedger`, `TaskQuotaPlan`, family roll-up, measured profiles, `ProgramMetadata`, `SelectionPolicy` | `ProgramReassignmentRequest`, `ProgramRequest`, or `AcceptedMiss` | Control records and ledger decisions. |
| `03d` | Candidate `TaskDefinition` rows, `TargetLedger`, release policy, release seed | `ReleaseSelection` | Selection JSON and the selected/unselected task lists. |

The sub-step docs own the fields and algorithms. This table owns which model and
artifact crosses each sub-step boundary.

## Flow

```text
03a allocate or residual replan
  → 03b fill rounds
  → if a target remains: 03c
      fast: ProgramReassignmentRequest → 03a → 03b
      slow: ProgramRequest → 01b → 01c/01d/02 → 03a → 03b
  → 03d select release
```

`03c` is a bounded loop back, not a terminal reconciliation step. It stops when
the deficit is filled, the expansion budget is exhausted, or the remaining miss
is accepted and recorded. The fill loop is a loop, not a DAG (`TG-20`).

## Language and parallelism

- **Go:** `03a`, `03b`, `03c`, and `03d`; no Python is needed after graph
  construction.
- `03a` target allocation is one global reduction pass and is not
  parallelizable. The capability census that feeds it is a per-program map:
  each `02c` shard part is decoded once and yields the census of every program
  it holds, and shard parts run concurrently up to `min(--jobs, part count)`.
  Family profile building may be parallel per family, with one merge step. The
  merge order is `program_sha256`, so the plan does not depend on the schedule.
- `03b` construction is parallel per program. A fill round decodes one `02c`
  part at a time and runs up to `--jobs` programs of that part against the
  decode; one round holds one part at a time because the decoded rows are the
  memory bound (`TG-16`). A program's census, capability profile, projection,
  clues, and answer read the same view. Accepted definitions are merged with
  deterministic ordering.
- `03c` is a serial controller. Its delegated `01b`/`01c`/`01d`/`02` work is
  parallel inside those stages.
- `03d` selection is a serial, deterministic deficit fill over the candidate
  pool, with a bounded swap repair.

## No full enumeration

The valid-task set is not materialized. `03` fills a target ledger with task
definitions, with deterministic ordering, deduplication, and bounded rounds. A
target that cannot be filled is a deficit, not a reason to enumerate the whole
space. The release is a deficit-led subset of the candidate pool (`TG-21`,
`TG-26`).

## Task definition

The persisted `TaskDefinition` record, target binding, clue predicates, answer
resolution, validity, and canonical identity are defined in
[`03b-construct-task-definitions/README.md`](03-task-generation/03b-construct-task-definitions/README.md).

## Not here

Prompt rendering, choice rendering, release validation, and export.
