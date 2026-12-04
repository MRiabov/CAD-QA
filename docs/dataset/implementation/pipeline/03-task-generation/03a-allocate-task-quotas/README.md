# 03a — Allocate task quotas

**Parent:** [`../README.md`](../README.md).

**Purpose:** allocate the release and candidate task targets, assign program
families to splits, and emit the task quota plan and the initial target ledger
before task definitions are generated.

**Input/output contract:** [`../../io-contracts.md`](../../io-contracts.md).

## Input / output

- Input: CAD graphs for the selected program pool, `ProgramMetadata` from `01a`
  and `ProgramSelection` from `01b`, the support-table derivation, the balance
  policy (`generator/config/<scope>/balance.yaml`), the current target ledger
  (empty on the first plan),
  the committed accepted task definitions from `03b` (empty on the first plan,
  used by the supply check's per-program remaining capacity and to pin a
  family's split when the plan that named it is gone), the measured
  per-program capability profiles from a previous pass,
  `ProgramReassignmentRequest` records from `03c`, and a top-up target from the
  controller (`--add-tasks N` → `release_task_count = accepted + N`).
- Output: `TaskQuotaPlan`, the initialized `TargetLedger`, the derived task
  reasoning step support table at `support/support.parquet`, and the joint
  support table at `support/joint-support.parquet`.

The plan's `seed` is the run's `plan_seed`; the run manifest records it. A plan
revision is a new Parquet part keyed by `plan_version`, and resume reads the
current revision. The target ledger is the JSON control document that carries
the live accepted, remaining, and decision counts; `03b` updates it and `03c`
resolves it. See
[`../../../run-contract.md`](../../../run-contract.md#4-incremental-parquet-persistence)
and [`c-quota-allocation.md`](c-quota-allocation.md#task-quota-plan).

## Documents

| Doc | Contract |
|---|---|
| [`a-support-derivation.md`](a-support-derivation.md) | The support-table derivation and the program capability census. |
| [`b-balance.md`](b-balance.md) | The balance policy and the conditional share. |
| [`c-quota-allocation.md`](c-quota-allocation.md) | The plan, the release and candidate targets, the target ledger, split assignment, and program capacity. |
| [`d-replan.md`](d-replan.md) | Residual replanning and the deficit details `03a` records. |

## Resolved questions

- **Q1.** *Resolved 2026-10-21.* Use quota planning, not enumerate-and-cut.
  Select and sample into a task quota plan (`TG-5`).
- **Q3.** *Resolved 2026-10-21.* Allocate the conditional release share from the
  global quota shares before task construction, then fill from available data.
- **Q2.** *Resolved 2026-11-30.* The program family is a split and isolation
  unit, not the quota unit. The plan assigns a split and a capacity to each
  family; the scheduler selects programs against the split's target ledger
  (`TG-20`, `TG-22`).

## Not here

Task definition validity, clue predicates, answer resolution, the fill
scheduler, prompt rendering, release selection, and dataset release validation.
