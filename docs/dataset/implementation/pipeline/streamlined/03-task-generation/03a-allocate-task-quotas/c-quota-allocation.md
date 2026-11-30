# 03a/c quota allocation — targets, ledger, splits

> Authoritative:
> `../../../03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md`
> Models: `../../models/03-task-generation.md`

## 1 — Release and candidate targets

READ:

- `release.tasks_min`, `candidate_oversampling` from the policy
- `task_reasoning_step_share` and `dimensions` from the loaded policy
- `supported_values(s, d)` and `conditional_share(s, d, v)`

TRANSFORM:

- `candidate_task_target = release.tasks_min * candidate_oversampling`
- normalize the step-share mapping over the release scope; a P0 release uses
  the in-scope 1–5 weights, normalized to 100%; there is no second P0 mapping
- `split_release_task_target = largest_remainder(release.tasks_min, release.splits)`
- `split_candidate_task_target = largest_remainder(candidate_task_target, release.splits)`
- for each split:
  - `release_step_quota[split][s] = largest_remainder(split_release_task_target[split], normalized_share)`
  - `candidate_step_quota[split][s] = largest_remainder(split_candidate_task_target[split], normalized_share)`
  - `subset = warmup` at step 1, `main` otherwise
  - for each step `s` and share-bearing dimension `d`:
    - `release_target_count = 1 + largest_remainder(release_step_quota[split][s] - supported_value_count, conditional_share)`
    - `candidate_target_count` uses the same equation with
      `candidate_step_quota[split][s]`
  - clue type uses the split's planned clue occurrence count at each level
  - clue reduction form is coverage-only in P0: one clue occurrence per
    supported form at each feasible step count
  - identity and clue floors follow the canonical equations at both levels
  - bounds: release minimum and maximum from the policy at the split scope;
    candidate maximum is `ceil(candidate_oversampling * release_maximum)`
- `supported_value_count > available task or clue count` →
  `coverage_infeasible`; never drop a supported value
- a release target over its cap → move units to slack; no slack →
  `cap_conflict`

WRITE:

- the target rows in `TaskQuotaPlan`

## 2 — Program capacity and split assignment

READ:

- `program_census`, `family_profiles`, `family_assignment`
- `release.splits`, `release.cad_model_max_share`
- `SelectionPolicy.usable_floor`

TRANSFORM:

- `program_task_cap = floor(release.cad_model_max_share * release.tasks_min)`;
  it is a ceiling, not a quota
- `family_capacity = program_count * program_task_cap`
- `split_task_target = largest_remainder(release.tasks_min, release.splits)`
- assign each family atomically to one split, ordered by capacity descending
  then `sha256(seed || family_id)`, to the split with the largest positive
  target-minus-capacity deficit; ties in train, validation, test order
- `split_capacity[split] = sum(family_capacity)`; zero or below target →
  `split_capacity_short`
- `usable_program_count` below `policy.usable_floor` → record
  `program_floor_short` against `(split, 0, target_category, pool)`
- no family task quota, family task reasoning step quota, or per-family target
  count: the family is the split and isolation unit, not the quota unit
- no family-and-step construction attempt budget; per-request budgets belong to
  `03b`

WRITE:

- the family split assignment and the initial target ledger rows

## 3 — Acceptance

TRANSFORM:

- accept the plan only when each split's `release_step_quota` sums to its
  `split_release_task_target`, the split task targets sum to
  `release.tasks_min`, each split's `candidate_step_quota` sums to its
  `split_candidate_task_target`, every supported value has a target of at least
  1, every value is inside its bounds or a conflict is recorded, every family
  has exactly one split, every split capacity reaches its target or
  `split_capacity_short` is recorded, and every target has a capable program or
  `quota_target_unassigned` is recorded
- the plan is a target; the target ledger carries what construction accepted

WRITE:

- the plan and the initialized target ledger
