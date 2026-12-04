# Quota allocation

**Parent:** [`README.md`](README.md).

## Task quota plan

`release.tasks_min` is the release task floor and the exact release target the
plan allocates. The candidate pool is larger:

`candidate_task_target = release.tasks_min * candidate_oversampling`.

`candidate_oversampling` is a policy value in `balance.yaml`; the default is 2.
Both levels are targets, not guarantees. Accepted and remaining counts live in
the target ledger, not in the plan.

`TaskQuotaPlan` contains:

| Field | Meaning |
|---|---|
| `plan_version`, `parent_plan_version`, `seed` | Version, previous version, and deterministic ordering seed. |
| `balance_policy_version`, `balance_policy_sha256` | The balance policy the plan was computed from. A changed policy produces a new plan version. |
| `scope_constants_sha256` | The [`scope-constants`](../../../scope-constants.md) record the plan was computed under. |
| `support_schema_version`, `support_table_sha256` | The support table the plan was computed from. `05` requires the table it reads to match both. |
| `release_task_count`, `candidate_task_target`, `candidate_oversampling` | The two target totals and the factor between them. |
| `release_step_quotas`, `candidate_step_quotas` | Target task count per split and task reasoning step count at the release and candidate levels. |
| `quota_targets` | Target rows: task reasoning step count, quota dimension, dimension value, minimum, release target count, release maximum, candidate target count, candidate maximum, and priority. |
| `clue_quotas`, `clue_occurrences` | Planned clue occurrences per split and task reasoning step count, for the release and candidate levels. |
| `program_census` | The census of each active program, keyed by `program_sha256` and `graph_identity_sha256`, so `03b` reads it instead of deriving it again. |
| `family_profiles` | The union of the member programs' census capabilities and summed entity counts, `states_with_point_probe`, split status, program count, and task capacity. It is a roll-up, not a quota. |
| `family_assignment` | Family to split, program count, and task capacity. It carries no task quota, no task reasoning step quota, and no quota target. |
| `expansion_tier`, `expansion_rounds`, `expansion_growth_share_per_round` | Current data tier before a deficit triggers `03c`, and the stop rule stamped from `expansion` in `balance.yaml`. |
| `subset` | The warmup and main rule: `warmup` at task reasoning step count 1, `main` otherwise. `03b` stamps it on each definition. |
| `max_task_reasoning_step_count` | The highest step the plan targets: 5 for a 1–5 plan, up to 10 when the plan carries the 6–10 tail. It follows the positive `release_step_quota` rows, not a fixed scope constant; `03b` uses it as the upper bound beside the program's census bound. |

The plan stores immutable targets. The `TargetLedger` is the live JSON control
document keyed by `(split, task reasoning step count, quota dimension,
dimension value)`: `03a` initializes each row with `accepted = 0` and
`remaining = candidate_target_count`, except a row the supply check marks
`quota_target_unassigned` or `quota_target_infeasible`, which starts at
`remaining = 0`. `03b` updates the counts. The ledger also carries the deficit
class, allocation detail, attempt and rejection counts, the controller decision,
and the per-program attempt spend `program_attempts`, keyed by `program_sha256`,
so the per-program effort ceiling survives a `03b` re-entry. It also carries
`program_probes`, the per-program probe count in the plan revision. A new plan
revision initializes `program_attempts` empty, so each plan revision starts a
fresh per-program ceiling. `remaining` is against the candidate target; the
release remaining is `release_target_count - accepted` and is derived at
selection. The plan and the ledger are two views of one target; do not copy the
live counts into the plan.

## Quota targets

A quota target is a count target for one quota dimension value at one task
reasoning step count. It is not a complete task. For example, a task with a task
reasoning step count of 3, task target category `face`, answer meaning `area`,
answer format `number`, clue types `relation` and `property`, and clue reduction
forms `filtered` and none contributes to these quota targets:

- `(3, target_category, face)`;
- `(3, answer_meaning, area)`;
- `(3, answer_format, number)`;
- `(3, clue_type, relation)`;
- `(3, clue_type, property)`;
- `(3, clue_reduction_form, filtered)`;
- `(3, operation, centroid)`;
- `(3, operation, area)`.

The task is one task, counted in several quota targets. A quota target records:

- `minimum`: coverage requirement;
- `release_target_count`: desired release count;
- `release_maximum`: release balance or cap limit;
- `candidate_target_count`: desired candidate count;
- `candidate_maximum`: candidate fill cap;
- `priority`: coverage first, then balance, then volume.

Plan the **joint cell**, then project the marginal rows. The joint cell is
`(split, task_reasoning_step_count, target_category, answer_meaning)`. It is the
smallest unit the constructor resolves, and it is the unit the support table
measures (`TG-32`). The task reasoning step quota is allocated over the joint
cells. The quota rows are projections:

- target category and answer meaning are sums over cells;
- answer format is the meaning’s native format, not an independent input
  (`TG-35`);
- clue type and clue reduction form are observed outputs, not fill demand
  (`TG-35`);
- operation is a balance row over clue-operation occurrences, not a task
  dimension of the joint cell. It is the marginal over the tasks that fill a
  cell: the target is a weighted share of the operations the step supports, and
  one task contributes every operation its clues apply.

This is not the five-way cross-product. The joint cell is two-dimensional, and
the format and clue rows are projections of it. A task contributes to one
target category, one answer meaning, one task reasoning step count, and the
format its meaning implies; its clues supply the observed clue rows.

Clue quotas are reporting rows over clue occurrences, because one task has
several task clues. They are not a construction request.

Operation quotas are the balance row over operation occurrences. Unlike the
clue row, they steer the fill: the request carries the underfilled operations
and the cover search tries their facts first. They still reserve no task; the
task cell remains the demand unit.

## Allocation equations

Define `largest_remainder(total, weights, seed, key)` as: normalize the weights,
floor each weighted share, then distribute the remaining units one at a time to
the largest fractional remainders; break ties by `sha256(seed || key)`. It
returns one integer count per weight, and the counts sum exactly to `total`.

### Task reasoning step quotas

There is one step-share mapping. Filter it to the plan's declared step set, then
normalize those weights to one. Allocate the split totals first, then each
split's task reasoning step quotas:

```text
split_release_task_target[split] =
    largest_remainder(release.tasks_min, release.splits)
split_candidate_task_target[split] =
    largest_remainder(candidate_task_target, release.splits)

release_step_quota[split][s] =
    largest_remainder(split_release_task_target[split],
                      normalize_over_plan_steps(task_reasoning_step_share))
candidate_step_quota[split][s] =
    largest_remainder(split_candidate_task_target[split],
                      normalize_over_plan_steps(task_reasoning_step_share))
```

The default mapping is 5 / 10 / 30 / 25 / 15 for steps 1–5 plus the 6–10
tail. The plan's step set is the set of steps the release declares: a 1–5 plan
normalizes the 1–5 weights to 100%, and a plan that carries the 6–10 tail
normalizes the full mapping and allocates a quota at every one of those steps.
The `task_reasoning_step_share_p0_fallback` mapping is retired. Do not select a
different mapping for a 1–5 plan; the declared step set, not a second policy,
chooses the values. A plan that needs the 7–9 evaluation tiers therefore
declares them and allocates them like any other step; the 6–10 release gate
decides whether the release ships them. `release_step_quota[split][1]` is the
warmup quota. Allocate the exact task counts; do not round each step
independently and leave a residual. The global task reasoning step quota is
the sum over splits, and the split task reasoning step quotas sum to the split
task target.

A step in the declared set must have a supported row in the **implemented**
support table ([`a-support-derivation.md`](a-support-derivation.md)). A plan
that declares 7–9 uses the 6–10 support vocabulary and rows through its highest
step; a declared step above the implemented table is an input error, not a
shortfall. `implementation_scope` is metadata, not a filter (`TG-33`).

### Joint cell allocation

For each split and step, build the joint cell set from the support derivation
(`a-support-derivation.md`) and keep a cell only when at least one program in
the split has a census bound at that step. A cell with support but no eligible
program is a plan-time `capability_deficit`; it is not a task target (`TG-32`).

The admitted cells decide which values the step may demand: a category or answer
meaning that appears in no admitted cell gets a zero target with
`quota_target_unassigned` and is reported by the coverage check. The Task
reasoning step quota is allocated over the admitted cells, and the marginal rows
are their projections. A category and an answer meaning that never pair are
therefore never demanded, and a meaning can never be planned beyond the cells
that host it. This is the defect the independent allocation had:
`answer_meaning`'s residual could ask for more `extent` tasks than the
`solid_state` category had slots, and the fill could only underfill one row or
steal the other row's slots.

#### Step allocation over the cells

For one split and step, let the Task reasoning step quota be `Q` and the
admitted cells be `C`. The allocation has two parts: the documented category
allocation sizes each category, then that category's count is split over the
meanings it can answer.

1. **Category count.** The admitted categories are allocated as any
   share-bearing task dimension: one task per category, then the remainder by
   `conditional_share(s, target_category, c)`, under the split's category cap.
   The category row is this count.
2. **Within-category split.** For a category with count `k` and admitted
   meanings `M(c)`, if `k >= |M(c)|` every meaning takes one task; otherwise the
   `k` meanings with the largest
   `conditional_share(s, answer_meaning, m)` renormalized over `M(c)` take one,
   ties by `sha256(seed || key || category || meaning)`. The rest take zero and
   their meaning row records `coverage_infeasible`. The remainder
   `k - covered` follows `largest_remainder` over the same shares.
3. **Identity floor.** Compute `release_identity_tasks[split][s]` from the clue
   equations below. If the projected identity count is below it, move tasks
   into identity cells from other cells of the same category, never below a
   covered cell's one task. If the floor cannot be reached, record
   `clue_coverage_infeasible`.
4. **Meaning cap.** The meaning cap is one budget per split. Before repairing
   it, check whether the supported meanings' caps can cover the Split task
   target (`sum(cap[m]) >= split_release_task_target`). When they cannot — for
   example eight meanings at 10% carry at most 80% of the split while steps 2–9
   hold 95% of it — no joint allocation can satisfy the cap. Record
   `cap_conflict` on the rows that cross it and keep the cell counts; do not
   move units to a meaning that happens to have room, because that is the
   residue dump that over-asked `extent`. When the caps are feasible, move a
   task out of an over-cap meaning's cell, never below a covered cell's one
   task, into a cell of the same category whose meaning has room and whose
   weight-based count the cell has not reached. Keeping the category fixed
   preserves the category projection; the step total does not change.
5. **Candidate level.** Repeat steps 1–4 with `candidate_step_quota` and the
   candidate budgets. Do not multiply the release cell counts by
   `candidate_oversampling`.

Project the rows from the cell counts:

- `target_category(c)` is the category count from step 1; it is also the sum of
  the category's cells;
- `answer_meaning(m) = sum over c of cell(c, m)`;
- `answer_format(f) = sum over the meanings whose native format is f of answer_meaning`;
- `clue_occurrences` from the projected identity count and the clue equations
  below; clue type and clue reduction form are observed-output rows (`TG-35`).

The meaning marginal is therefore a real sum over the support: when a category
can answer only some meanings, those meanings receive that category's tasks and
the marginal shows the support shape. The independent allocation could instead
ask a category for a meaning it cannot answer, which is the defect this section
removes.

A supported category or meaning that received no task keeps a row with count 0
and `coverage_infeasible`. A value the support table marks but no admitted cell
carries keeps a zero row with `quota_target_unassigned`.

A support table without joint rows (a hand-built package test, or a table
written before the joint derivation) takes the pre-joint fallback described
below. The derivation always writes joint rows for a production support table,
so the fallback is not a second production rule.

### Marginal fallback and clue type

The equations in this section size the marginal rows independently. They are
the fallback when the support table has no joint rows, and they size clue type,
which has no target-and-answer cell:

- `supported_values(s, d)` is the output of the support-table derivation; see
  [`a-support-derivation.md`](a-support-derivation.md). A value supported
  globally but by no program in the split is `quota_target_unassigned` for that
  split, not a missing row.
- `conditional_share(s, d, v)` is defined in
  [`b-balance.md`](b-balance.md#conditional-share).
- `release_target_count(split, s, d, v) = 1 + largest_remainder(release_step_quota[split][s] - supported_value_count, conditional_share(s, d, v))`.
- `candidate_target_count(split, s, d, v)` uses the same equation with
  `candidate_step_quota[split][s]` and the same share. Do not multiply the
  release count by the factor: the rounding would not sum to the candidate
  task reasoning step quota.

For clue type, replace the task reasoning step quota with
`release_planned_clue_occurrences[split][s]` or
`candidate_planned_clue_occurrences[split][s]` and `supported_value_count` with
the number of supported clue types. The target rows are per split; the release
check reads the same split rows.

The `+1` is the coverage minimum and is taken before the remainder allocation.
This guarantees at least one task per supported task target category and answer
meaning, and at least one clue occurrence for each supported clue type. Answer
format has no separate coverage floor: every meaning it carries already has one.
When the policy floors sum above the step's task reasoning quota, no task set
can meet them: the step records `coverage_infeasible` and its rows carry minimum
0, so the next stage does not chase an impossible floor. Clue reduction form
gets the same coverage floor without a share: its target count is one clue
occurrence per supported form at each step count where the task-definition rules
mark it feasible.

In the cell path, the target-category, answer-meaning, and answer-format rows
are projections of the cell counts; the fallback above is the only independent
allocation. Allocate the operation row as a marginal over the planned operation
volume of the tasks that fill the cells. Do
not divide the task reasoning step quota by three and do not create a full task
target category × clue type × clue reduction form × answer meaning × answer
format cross-product. The two-dimensional joint cell is the allocation; the
other rows are projections (`TG-32`, `TG-35`).

If `supported_value_count` exceeds the available task or clue count, record
`coverage_infeasible`; do not drop a supported value. A feasibility conflict
cannot be repaired by `03c`.

### Clue occurrence budget

An answer-step task at task reasoning step count `s` has `s - 1` clue and
reference condition steps, so it holds at least `ceil((s - 1) / 2)` task clues:
a clue with an inline reference contributes two steps and a clue without one
contributes one. A named reference set can hold one target clue plus `c` set
conditions, so a reading task's minimum is lower; this baseline is a safe
over-estimate for the clue occurrences. An identity answer task has `s` clue and
reference condition steps and at least `ceil(s / 2)` task clues. Start from the
minimum clue count
per task for each split:

`release_baseline_clue_occurrences[split][s] = release_step_quota[split][s] * ceil((s - 1) / 2)`.

`release_identity_tasks[split][s] = max(release_target_count(split, s, answer_meaning, identity), identity_floor, clue_floor)`

where `identity_floor` is 1 when identity is supported and 0 otherwise, and
`clue_floor = max(0, supported_clue_count - release_baseline_clue_occurrences[split][s])`.
If identity is not supported and `clue_floor` is positive, record
`clue_coverage_infeasible`. If
`release_identity_tasks[split][s] > release_step_quota[split][s]`, record
`identity_quota_infeasible`.

`release_planned_clue_occurrences[split][s] = release_baseline_clue_occurrences[split][s] + release_identity_tasks[split][s] * (ceil(s / 2) - ceil((s - 1) / 2))`.

An identity task replaces an answer-step task, so it adds the difference between
the two minimum clue counts; that difference is 0 on an even step count and 1 on
an odd one.

Adjust the identity answer-meaning release target count to
`release_identity_tasks[split][s]`. Let
`remaining_task_quota = release_step_quota[split][s] - release_identity_tasks[split][s]`
and `remaining_supported_count` be the number of other supported answer
meanings. For each remaining answer meaning, use:

`release_target_count = 1 + largest_remainder(remaining_task_quota - remaining_supported_count, remaining_conditional_share)`,

where `remaining_conditional_share` is the answer meaning's global share
normalized over the remaining supported answer meanings. If
`remaining_task_quota < remaining_supported_count`, record
`answer_meaning_infeasible`.

This adjustment is the only exception to the equal/global-share target. It
exists because an identity answer is the only answer meaning that can add a clue
occurrence at task reasoning step count 1.

Compute the candidate clue budget with the same equations, replacing
`release_step_quota[split][s]` with `candidate_step_quota[split][s]` and the
release counts with the candidate counts. The candidate pool may include
identity tasks beyond the release adjustment; selection may leave them
unselected.

### Operation occurrence budget

The operation volume is the number of predicate occurrences the step's tasks
carry, not the number of clues. An answer-step task at task reasoning step
count `s` carries `s - 1` clue and reference condition steps, and each step
contributes one operation, so the planned volume is

`release_planned_operation_occurrences[split][s] = release_step_quota[split][s] * (s - 1)`.

The operation target is a share of that volume:
`target_count(op) = largest_remainder(share(op), release_planned_operation_occurrences)`,
where `share(op)` is the owner weight normalized over the operations the step
supports. A reference predicate is its own operation, so the count is the
predicate count, not the clue count.

An operation is in the supported set only when an admitted joint witness at
that step applied it. An operation with no witness has no target; the plan
writes no row and the release reports it unproven.

### Coverage bounds and plan caps

Each quota target records `minimum`, `release_maximum`, and
`candidate_maximum`. The release-level numbers come from `dimensions` in
`balance.yaml`; the half and twice bounds are the per-step balance rule and stay
in the equations. A lower bound rounds up and an upper bound rounds down, so an
accepted count is inside the range in shares too.

The bounds below are per split; the global release bound is the sum over splits,
and `05` checks both the split rows and the global row. `release_target_count`
and `release_planned_clue_occurrences` below are the split values.

The cap denominator is the Split task target, not the Task reasoning step
quota. That is what lets a step with few supported meanings fill its Task
reasoning step quota: at step 3, seven meanings at the 10% cap cover up to 70%
of the Split task target, above the step's 30% quota. A step-quota denominator
would cap the whole step at 70% of its own quota, and the plan would advertise a
task target its meaning rows cannot reach. The plan acceptance list checks that
the Task reasoning step quotas sum to the
task target; the meaning rows are expected to fill each step, not to reproduce a
shortfall.

- task target category: `minimum = 1`; no task-reasoning-step balance bound;
  release maximum
  `floor(dimensions.target_category.max * split_release_task_target[split])`;
  candidate maximum `ceil(candidate_oversampling * release_maximum)`.
- answer format: `minimum = max(1, ceil(0.5 * release_target_count))`;
  `release_maximum = min(floor(2 * release_target_count), floor(dimensions.answer_format.max * split_release_task_target[split]))`;
  plan minimum
  `ceil(dimensions.answer_format.min * split_release_task_target[split])`;
  candidate maximum `ceil(candidate_oversampling * release_maximum)`.
- answer meaning: `minimum = max(1, ceil(0.5 * release_target_count))`;
  `release_maximum = min(floor(2 * release_target_count), floor(dimensions.answer_meaning.max * split_release_task_target[split]))`;
  plan minimum
  `ceil(dimensions.answer_meaning.min * split_release_task_target[split])`;
  candidate maximum `ceil(candidate_oversampling * release_maximum)`.
- clue type: `minimum = 1`;
  `release_maximum = floor(dimensions.clue_type.max * release_planned_clue_occurrences[split][s])`;
  candidate maximum `ceil(candidate_oversampling * release_maximum)`.

The target category, answer format, and answer meaning caps are one budget per
split, shared by every step row of that dimension. The clue type cap is per
step, because its denominator is that step's planned clue occurrences.

In the cell path, the category count is the shared-cap dimension's step row and
keeps the existing high-to-low budget. The meaning cap is checked after the
within-category splits; a feasible cap moves units between meanings of the same
category, so the category row and the step total do not change. When the
support structure makes the meaning cap impossible — for example eight meanings
each capped at 10% of the split must carry 95% of it — the conflict is the
record and the plan does not invent support.

In the fallback path, `03a` allocates the dimension one step count at a time
and gives a row at most the dimension value's remaining budget minus the
coverage floor the earlier steps cannot avoid: one per step where the dimension
value is supported, or the whole Task reasoning step quota when it is the only
supported value there. Units a cap removes move to a supported value with slack
in the same step, so the step total does not change.

The target count is the desired count; the minimum and maximum are acceptance
bounds. A candidate target may exceed a release cap up to `candidate_maximum`;
the selection enforces `release_maximum`.

## Program capacity and split assignment

`program_task_cap = floor(release.cad_model_max_share * release.tasks_min)`.
This is the 1% cap: a ceiling on one program's release tasks, not a quota. A
dev sample overrides the share to 5%, so a 500-task sample caps one program at
25 tasks (`dev-sample.md#mode`).

`family_capacity = program_count * program_task_cap`.

Split is a hard partition. Compute

`split_task_target = largest_remainder(release.tasks_min, release.splits)`.

Assign each CADEvolve program family to exactly one split with deterministic
greedy balancing. A family is atomic and cannot cross splits. Order families by
`family_capacity` descending, then by `sha256(seed || family_id)`. Assign each
family to the split with the largest positive
`split_task_target - split_capacity_assigned`; break ties in train, validation,
test order. If every split is at or above its target, assign to the split with
the largest remaining capacity need. This is a bin-packing heuristic, not an
optimum.

`split_capacity[split] = sum(family_capacity)` over families assigned to that
split. If `split_capacity[split]` is zero, or below `split_task_target[split]`,
record `split_capacity_short`; `03c` may promote reserve programs or expand the
pool. Do not move a family across splits to repair the target. On a plan
revision, pin every family that has accepted tasks to the split the previous
plan gave it before the greedy runs; only families without accepted tasks enter
the ordering, and their capacity is assigned on top of the pinned total
([`d-replan.md`](d-replan.md#replanning-after-a-deficit)).

`active_programs_with_graph` counts one program per `program_id`. Two selection
rows can share a `program_id` when the same normalized text appears in two
collections, because `01d` normalize programs gives identical bytes one
identity. The row with the lexicographically smallest `source_id` is used and
its family is the program's family; the other row is excluded from the plan and
the conflict is recorded, because `task_id` is keyed on `program_sha256` and two
families for one program would put one task in two splits.

When `usable_program_count` is below `policy.usable_floor` from `01b`, `03c`
records a `capacity_deficit` entry with detail `program_floor_short` against the
synthetic target `(split, 0, target_category, pool)`. The row is not a task
cell: it names the pool, and step 0 keeps it out of the 1–5 task vocabulary.
`03c` resolves it by promoting reserve programs through the slow loop; when the
reserve is exhausted and the floor is still missed, it records an `AcceptedMiss`
and the `programs_min` check blocks the export.

There is no family task quota, family task reasoning step quota, or per-family
quota-target allocation. The family is the split and isolation unit; the
scheduler selects programs, and the target ledger is global to the split. The
previous `per_program_task_quota` and `family_step_quotas` equations are retired
(`TG-20`, `TG-22`).

## Plan acceptance

The allocator is complete only when all of these hold:

- each split's `release_step_quotas` sums to its
  `split_release_task_target`;
- the split release targets sum to `release.tasks_min`;
- each split's `candidate_step_quotas` sums to its
  `split_candidate_task_target`;
- the split candidate targets sum to `candidate_task_target`;
- every supported value has a target count of at least 1 at both levels;
- every answer format, answer meaning, clue type, clue reduction form, and task
  target category is within its bounds, or a conflict is recorded;
- every family has exactly one split and a family task capacity;
- every split's capacity reaches its task target, or `split_capacity_short` is
  recorded;
- every quota target has at least one capable program in its split, or
  `quota_target_unassigned` is recorded;
- every task-count quota target's new demand is at most the cell's supply, or
  `quota_target_infeasible` is recorded and the row is sent with `remaining =
  supply`.

The plan is a target; it does not prove that the corpus can supply it. The
census is an upper bound, so a cell that passes the supply check is still not
proven; a cell that fails is infeasible and must not become a construction
request. The target ledger records what construction actually accepted.

### Supply check

A **cell** is one `QuotaTargetRef`: split, task reasoning step count, quota
dimension, and dimension value. The supply check applies to the two task-count
dimensions: target category and answer meaning. Answer format is the meaning's
native format and is already bounded by the meaning supply (`TG-35`). A
clue type and a clue reduction form are **occurrence** dimensions: their target
counts clue occurrences, not tasks, and their supply is the clue list of the
tasks that fill the parent cell. They are not construction requests and are not
checked by this formula.

A program is **eligible** for a cell when:

- its family is assigned to the cell's split; and
- its census supports the cell's dimension value at the cell's step count: for
  a target category or answer meaning, a `max_task_reasoning_step_count` entry
  for that category or meaning with `max_steps >= step`; for an answer format,
  a supported meaning whose native format is that format, or `multiple_choice`
  when a category has at least the five-entry choice-pool minimum.

The program's **candidate supply** for the cell is:

- target category `c`: `entity_counts[c]`;
- answer meaning `m`: the sum of `entity_counts[c]` over the categories with a
  `max_task_reasoning_step_count` entry for `m` at the cell's step count;
- answer format `f`: the sum of `entity_counts[c]` over the categories with a
  supported meaning whose native format is `f`, or, for `multiple_choice`, over
  the categories with at least the choice-pool minimum and a supported meaning.

The program's **remaining task capacity** is
`max(0, program_task_cap - accepted_by_program)`, where `program_task_cap` is
the 1% cap and `accepted_by_program` is the number of committed `03b`
definitions with that program hash. The initial plan has no accepted
definitions, so the capacity is the cap.

The cell's **supply** is the sum over eligible programs of
`min(candidate supply, remaining task capacity)`.

The cell's **new demand** is its candidate target count on the initial plan, or
`max(0, candidate_target_count - accepted_in_cell)` on a revision, where
`accepted_in_cell` is the existing ledger row's accepted count.

| Condition | Allocation detail | Ledger remaining |
|---|---|---|
| no eligible program | `quota_target_unassigned` | 0 |
| eligible program, new demand > supply | `quota_target_infeasible` | `supply` |
| otherwise | none | new demand |

A row with `remaining = 0` is not sent to `03b`; an infeasible row is sent with
its supply as the remainder, so the feasible part is constructed and the rest
is reported. The plan target is unchanged, so `05` reports the target and the
recorded obstacle. The ledger is the work list; the plan is the target. A
revision keeps the accepted tasks in the cell; the check bounds only the new
demand against the remaining program capacity.

`quota_target_unassigned` and `quota_target_infeasible` are cell-level and take
precedence over `split_capacity_short`, which is a split-level approximation. A
row already marked `coverage_infeasible`, `answer_meaning_infeasible`,
`clue_coverage_infeasible`, `identity_quota_infeasible`, or `cap_conflict`
keeps that detail; when its supply is short the row still gets
`remaining = 0`, so it is not constructed, but the more specific allocation
detail is not replaced.

Worked example: a split holds two programs, each with three face candidates and
a 1% cap of 10. The step-3 face target is 8. The supply is
`min(3, 10) + min(3, 10) = 6`, below the new demand 8, so the row records
`quota_target_infeasible` and its remaining is 0; the plan target stays 8. A
step-3 face target of 5 passes. A target of 8 records `quota_target_infeasible`
with `remaining = 6`: the supply is the constructible part. A multiple-choice
target is unassigned when every category in the split has fewer than five
candidates.

The check is per row and necessary, not sufficient for the marginal rows. The
authoritative check is the **joint cell**: a cell is planned only when the
support derivation supports the `(category, meaning, step)` pair and at least
one program in the split has a census bound at that step (`TG-32`). A cell with
support but no eligible program is a plan-time `capability_deficit` with
`remaining = 0`; it is not sent to `03b`. The marginal rows are projections of
the planned cells, so a set of rows that pass individually cannot become a
jointly short plan. The census is an upper bound and the measured capability
profile is the lower bound; the target ledger records what construction
accepted.

`quota_target_infeasible` classifies as `capacity_deficit` in `03c`: the
cell's programs can do the work, but the pool does not have enough remaining
task capacity. The response is pool expansion or a target relaxation, not a
construction retry.

## Construction budgets

Per-request construction attempt and cover-search budgets are owned by `03b`
and the fill scheduler, not by `03a`. The plan carries no family-and-step
attempt budget. The request fields and the run totals are defined in
[`../03b-construct-task-definitions/d-fill-scheduler.md`](../03b-construct-task-definitions/d-fill-scheduler.md).
The family-level `construction.attempt_multiplier` and
`construction.high_rejection_attempt_multiplier` keys are retired from the plan
policy; the scheduler's per-request budget policy replaces them.

## Family capability profiles

Build a family capability profile from the graphs in the selected pool:

- CADEvolve program family and program count;
- split status;
- available task target categories;
- available clue predicates and relations;
- available measurements and answer meanings;
- available answer formats;
- census `max_task_reasoning_step_count`, the upper bound per target category
  and answer meaning;
- `states_with_point_probe`, the states with at least one surviving point
  probe, so a membership target has a program to go to;
- task capacity, the sum of the member programs' 1% caps.

The family capability profile is a roll-up for `03c`. It is lossy for
scheduling: it says "some member can do this", not "which member and how many
tasks". The measured per-program capability profile is a separate Parquet table,
not a ledger field, and is keyed by program hash, graph identity, constructor
version, and the cell's measurement inputs (`TG-20`). Profiles describe
capability, not a list of all tasks.

## Family assignment order

The equations above define family task capacity, split task targets, and split
assignment. This order is normative:

1. Treat each CADEvolve program family as atomic.
2. Assign families to train, validation, and test before task construction.
3. Order families by capacity descending, then by `sha256(seed || family_id)`.
4. Fill each split task target with families while preserving family isolation.
5. Keep a reserve of families for `03c`.

A family receives a split and a capacity, not a task quota or a set of quota
targets. `03b` stamps the family ID, split, and subset on each definition; `05`
rechecks family isolation on the final release table.
