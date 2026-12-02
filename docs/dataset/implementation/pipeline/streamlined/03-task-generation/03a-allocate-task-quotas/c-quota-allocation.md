# 03a/c quota allocation — targets, ledger, splits

> Authoritative:
> `../../../03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md`
> Models: `../../models/03-task-generation.md`

## 1 — Release and candidate targets

READ:

- `release.tasks_min`, `candidate_oversampling` from the policy
- `task_reasoning_step_share` and `dimensions` from the loaded policy
- `supported_values(s, d)`, the joint support rows from the derivation, and
  `conditional_share(s, d, v)`
- `program_census` → the split's eligible `(category, meaning, step)` bounds

TRANSFORM:

- `candidate_task_target = release.tasks_min * candidate_oversampling`
- normalize the step-share mapping over the plan's declared step set; a 1–5
  plan uses the 1–5 weights, normalized to 100%, and a plan that carries the
  6–10 tail normalizes the full mapping; there is no second mapping
- `split_release_task_target = largest_remainder(release.tasks_min, release.splits)`
- `split_candidate_task_target = largest_remainder(candidate_task_target, release.splits)`
- for each split:
  - `release_step_quota[split][s] = largest_remainder(split_release_task_target[split], normalized_share)`
  - `candidate_step_quota[split][s] = largest_remainder(split_candidate_task_target[split], normalized_share)`
  - `subset = warmup` at step 1, `main` otherwise
  - build the joint cell set for the split and step from the support derivation;
    keep a cell only when a program in the split has a census bound at that step
  - a supported cell with no eligible program is a plan-time
    `capability_deficit` with `remaining = 0`; it is not a task target
  - a category or meaning in no admitted cell gets a zero target with
    `quota_target_unassigned`; the marginal allocation sizes only admitted
    values and cannot demand an unadmitted pair
  - the marginal rows are sized as follows:
    - for each step `s` and share-bearing dimension `d`:
      - `release_target_count = 1 + largest_remainder(release_step_quota[split][s] - supported_value_count, conditional_share)`
      - `candidate_target_count` uses the same equation with
        `candidate_step_quota[split][s]`
    - answer format is the meaning's native format (`TG-35`); it is not
      allocated
    - clue type and clue reduction form are observed outputs (`TG-35`); the
      clue occurrence rows remain reporting rows
  - clue type uses the split's planned clue occurrence count at each level
  - clue reduction form is coverage-only in P0: one clue occurrence per
    supported form at each feasible step count
  - identity and clue floors follow the canonical equations at both levels;
    when the policy floors sum above the task reasoning step quota, record
    `coverage_infeasible` and carry minimum 0
  - bounds: release minimum and maximum from the policy at the split scope;
    candidate maximum is `ceil(candidate_oversampling * release_maximum)`
  - target category and answer meaning share one cap budget per split across
    their step rows; answer format is derived and reports a `cap_conflict`
    instead of moving units. Allocate the step rows high to low and cap
    a row at the dimension value's remaining budget minus the coverage floor the
    earlier steps cannot avoid (one per supporting step, or the whole Task
    reasoning step quota when the dimension value is the only supported value
    there). Move removed units to a supported value with slack in the same step;
    a dimension value still over its budget records `cap_conflict` and the task
    reasoning step total is kept
- `supported_value_count > available task or clue count` →
  `coverage_infeasible`; never drop a supported value
- a task-count target (category or meaning) above the cell's supply
  (`sum over eligible programs of min(candidate supply, remaining program capacity)`)
  → `quota_target_infeasible` with `remaining = supply`; no eligible program →
  `quota_target_unassigned` with `remaining = 0`; the plan target stays. Answer
  format is not checked here: it is bounded by the meaning. Clue and
  reduction-form rows are occurrence targets and are not checked by this
  formula.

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
- on a plan revision, pin every family with accepted tasks to its previous
  split before the greedy runs; only families without accepted tasks are
  ordered, and their capacity is added on top of the pinned total
- `split_capacity[split] = sum(family_capacity)`; zero or below target →
  `split_capacity_short`
- `usable_program_count` below `policy.usable_floor` → record
  `program_floor_short` against `(split, 0, target_category, pool)`
- no family task quota, family task reasoning step quota, or per-family target
  count: the family is the split and isolation unit, not the quota unit
- no family-and-step construction attempt budget; the program effort ceiling
  and per-request budgets belong to `03b`

WRITE:

- the family split assignment and the initial target ledger rows

## 3 — Acceptance

TRANSFORM:

- accept the plan only when each split's `release_step_quota` sums to its
  `split_release_task_target`, the split task targets sum to
  `release.tasks_min`, each split's `candidate_step_quota` sums to its
  `split_candidate_task_target`, every supported value has a target row (zero
  for a value no admitted cell carries, with `quota_target_unassigned`), every
  value is inside its bounds or a conflict is recorded, every family
  has exactly one split, every split capacity reaches its target or
  `split_capacity_short` is recorded, every target has a capable program or
  `quota_target_unassigned` is recorded, and every task-count target's new
  demand is within its cell supply or `quota_target_infeasible` is recorded
- the plan is a target; the target ledger carries what construction accepted

WRITE:

- the plan and the initialized target ledger
