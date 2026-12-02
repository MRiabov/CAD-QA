# 03a allocate task quotas — plan quantities and families

> Authoritative:
> `../../../03-task-generation/03a-allocate-task-quotas/README.md` Models:
> `../../models/03-task-generation.md`

This folder mirrors the authoritative `03a` folder. The boundary for this
pipeline stage is here; the four phases are the lettered sub-documents.

READ:

- `CadGraph` per active program from `02c`
- `ProgramMetadata` from `01a` → `source_id`, `source_collection`,
  `path_family`, `source_feature_tags`
- `ProgramSelection` from `01b` → `rows[].tier`,
  `rows[].cadevolve_program_family_id`, `SelectionPolicy`
- `balance.yaml` → the release policy, `candidate_oversampling`, and the step
  mix
- the support-table derivation → `supported_values` and the joint support rows;
  `03a` writes them to `support/support.parquet` and
  `support/joint-support.parquet`
- `TargetLedger`; empty on the first pass
- measured per-program capability profiles from a previous pass
- `ProgramReassignmentRequest` from `03c`, or a top-up target from the
  controller (`--add-tasks N` → `release_task_count = accepted + N`) on a new
  plan revision
- release targets → `release.tasks_min`, the release task floor; the candidate
  target is `release.tasks_min * candidate_oversampling`; implementation scope

WRITE:

- `TaskQuotaPlan` `(plan_version, seed, balance_policy_version)` → the fields
  declared in `../../models/03-task-generation.md`
- the initialized `TargetLedger` rows, with `accepted = 0` and
  `remaining = target`
- `support/support.parquet` → the task reasoning step support table;
  `TaskQuotaPlan.support_table_sha256` records its hash
- `support/joint-support.parquet` → the split-independent joint support rows;
  the plan intersects them with each split's census to form planned cells
- allocation details → the target ledger's `allocation_detail` with an
  `AllocationDetail` value (`coverage_infeasible`, `answer_meaning_infeasible`,
  `clue_coverage_infeasible`, `identity_quota_infeasible`, `cap_conflict`,
  `split_capacity_short`, `program_floor_short`, `quota_target_unassigned`)
- the plan is a target; it does not prove that the corpus can supply it

## Phases

| Doc | Phase |
|---|---|
| [`a-support-derivation.md`](a-support-derivation.md) | Derive the program capability census, the family capability profiles, and the supported values. |
| [`b-balance.md`](b-balance.md) | Load the balance policy and compute the conditional share. |
| [`c-quota-allocation.md`](c-quota-allocation.md) | Allocate release and candidate task reasoning step quotas and quota targets, assign splits, and initialize the target ledger. |
| [`d-replan.md`](d-replan.md) | Apply a `ProgramReassignmentRequest` as a residual plan revision. |

## Rules

- `03a` holds no balance number of its own.
- A fast-loop replan reuses `family_profiles`; a slow-loop round derives the
  census only for the added programs.
- `03c` reads the family roll-up for a first capability check and the measured
  capability profile for the program-level answer.
- The family is a split and isolation unit, not the quota unit; no family task
  quota, task reasoning step quota, or per-family target count is written.
- A plan revision is a new part keyed by `plan_version`; accepted definitions
  stay immutable.
