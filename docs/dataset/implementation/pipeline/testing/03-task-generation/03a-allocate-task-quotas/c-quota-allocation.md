# 03a/c quota allocation — test contract

**Parent:** [`README.md`](README.md).

**Contract under test:**
[`../../../03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md`](../../../03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md).

## Happy-path integration test (test-first, adversarial)

`test_03a_plan_happy_path_adversarial` — plans a release over the graph fixture
and asserts the persisted `TaskQuotaPlan` and the initialized `TargetLedger`
that `03b` reads.

**Given** four CADEvolve program families with 40, 30, 30, and 20 programs, and
a balance policy fixture that is deliberately small and readable: 1,000 release
tasks, candidate oversampling 2, step shares 0.25, 0.25, and 0.50, split shares
0.70, 0.15, and 0.15, answer meaning shares 0.20 for identity, 0.50 for length,
and 0.30 for area, and caps wide enough to be feasible. The support-table
derivation over the fixture marks two task target categories, two answer
formats, three answer meanings, and three clue types at step count 3, and one
clue reduction form at step count 1 and three at step count 3. The graphs
support every value the fixture marks.

**When** `03a` plans with a fixed seed.

**Then** assert the persisted plan and ledger:

- the global step sums are 250, 250, and 500, and sum to 1,000; each split's
  step map sums to its split task target (700, 150, and 150), and the test
  recomputes each split map with its own `largest_remainder`;
- the candidate global step sums are 500, 500, and 1,000, and sum to 2,000; each
  split candidate map sums to its split candidate target;
- the step count 3 release target counts summed over splits are 250 for each of
  the two task target categories, 100 for identity, 250 for length, and 150 for
  area; each split's rows sum to its step-3 quota;
- the identity count is the adjusted one: the global planned clue occurrences at
  step count 3 are 600, which is 500 tasks times one clue at the answer-step
  minimum plus 100 identity tasks adding one clue each (step 3 admits at most
  two clue steps per answer task and three per identity task, and the minimum is
  what the budget guarantees); each split's occurrences are recomputed from its
  task reasoning step quota;
- the answer-format rows are the native formats of the meaning rows, so they
  cannot disagree with the meaning counts (`TG-35`);
- the three clue types share the split's clue occurrences, and the split is the
  one the test recomputes with its own `largest_remainder`, not one read back
  from the plan;
- each clue reduction form has a target count of 1 at every step count where it
  is marked, and no share is computed for it: reduction form is coverage-only in
  P0;
- a value the support fixture does not mark at a step count has no quota target
  at that step count;
- every quota target's release minimum and maximum follow the documented
  rounding, and its candidate maximum is `ceil(2 * release_maximum)`;
- the split task targets are 700, 150, and 150;
- every family sits in exactly one split; no family carries a task quota, task
  reasoning step quota, or per-family target count;
- `program_task_cap` is 10 (1% of 1,000), so the four families have capacities
  400, 300, 300, and 200, and each split's capacity reaches its target;
- the target ledger has one row per `(split, step, dimension, value)`, with
  `accepted = 0` and `remaining = candidate_target_count`, except a row the
  supply check caps at `min(candidate_target_count, supply)` and a row marked
  `quota_target_unassigned` starts at 0;
- `family_profiles` carries the union of the member programs' capabilities, the
  summed entity counts, the states with a surviving point probe, and the census
  `max_task_reasoning_step_count`, and no census table is written anywhere.

The test carries its own `largest_remainder`. A plan that agrees with itself
through a shared helper proves nothing about the equation.

`test_03a_joint_cell_is_the_allocation` — two cells whose marginal category and
meaning rows are each supported at a step, but which no single witness supports,
are not planned. The task reasoning step quota is allocated over the surviving
joint cells, and
the category and meaning rows are their sums, not an independent allocation. A
supported joint cell with no program in the split records `capability_deficit`
with `remaining = 0` and writes no `03b` request.

The test also pins the projections:

- the category counts sum to the Task reasoning step quota, and the meaning
  counts sum to the same quota, at the release and candidate levels;
- every category row equals the sum of its cells and every meaning row equals
  the sum of its cells;
- the answer-format row equals the sum of the meaning rows whose native format
  it is;
- a category with fewer tasks than its meanings gives the highest-share
  meanings the units and records `coverage_infeasible` on the rest;
- a meaning whose only cell is a category with fewer slots than the category's
  meanings cannot receive more tasks than that category's cells. The regression
  case is the P1 step-1 solid-state cell: `extent` is supported only on
  `solid_state` at step 1, so its target can never exceed the number of
  `solid_state` tasks at that step, at 500 or 10,000 tasks;
- a feasible meaning cap moves a task between meanings of one category, never
  below a covered cell's one task, and leaves the step total unchanged; an
  infeasible cap (`sum(cap[m]) < split target`, the P1 eight-meaning case)
  records `cap_conflict` and keeps the joint counts instead of dumping the
  residue onto a meaning with room;
- the identity floor moves tasks inside the same category only, and an
  unreachable floor records `clue_coverage_infeasible`;
- a support table without joint rows still produces the pre-joint marginal
  counts (the fallback).

`test_03a_format_is_derived_from_meaning` — the answer-format rows equal the
native format of the meaning rows; a fixture whose meaning and format shares
would disagree cannot produce a format row that contradicts its meaning. A
meaning with a multiple-choice answer produces a multiple-choice format row with
the same count.

`test_03a_candidate_level` — a candidate target of 2,000 with the same shares
produces candidate targets that sum to 2,000, and each candidate maximum is at
least its candidate target.

`test_03a_split_capacity_short` — 80 programs and 10,000 tasks give a
`program_task_cap` of 100, so the families can carry at most 8,000 tasks; the
plan records `split_capacity_short` and does not invent a per-family quota. This
is the reason `programs_min` is 1,000: below 100 programs the 1% cap alone makes
the release size unreachable.

`test_03a_deterministic` — the same seed and policy produce a byte-identical
plan and ledger; a changed seed changes the tie-breaks and therefore the plan.

`test_03a_step_six_to_ten` — a support table that carries steps 6–10 produces
targets at every one of those steps and sets `max_task_reasoning_step_count` to
the highest targeted step, so the allocator does not stop at the 1–5 set and
does not normalize the tail away. The test supplies the wider table directly; a
policy whose declared step set stops at 5 cannot declare those steps.

**TDD pin:** pins the release and candidate task reasoning step quotas, the
identity adjustment and its clue occurrences, the coverage floor of one, the
reduction-form coverage rule, the bound rounding, the candidate maximum, the
split task targets, the 1% cap, and the absence of family quotas before `03a`
exists.

## Failure-mode tests

- `test_03a_coverage_infeasible` — a step count with fewer tasks than supported
  values records `coverage_infeasible` and drops no supported value.
- `test_03a_cap_conflict` — a cap that no value has slack for records
  `cap_conflict`, and the plan does not silently exceed the cap.
- `test_03a_split_cap_budget` — one split's target-category, answer-format, or
  answer-meaning rows share a single cap budget. A step that would take a value
  over the split cap moves units to a supported value with slack in the same
  step, and a later step that can take only one value reserves that step's
  floor before the earlier rows spend it. The sum over a split's step rows of
  each value is at most `floor(dimensions.<dimension>.max * split target)`
  when the support structure can satisfy it. A support structure that cannot
  satisfy the cap (one meaning is the only supported value across steps whose
  share alone exceeds the cap) records `cap_conflict` and keeps every step
  total.
- `test_03a_meaning_targets_fill_the_task_reasoning_step_quota` — a step's
  supported meaning targets sum to the Task reasoning step quota when the Split
  task target is the cap denominator; steps with one, seven, and eight meanings
  are covered.
- `test_03a_split_capacity_short` — a split with no capable family records
  `split_capacity_short` and leaves the split unfilled, rather than moving a
  family across splits.
- `test_03a_quota_target_unassigned` — a target whose value no program in the
  split supports at the step count records `quota_target_unassigned`, sets the
  ledger remaining to 0, and keeps the plan target.
- `test_03a_quota_target_infeasible` — two programs with three face candidates
  and a cap of 10 give a step-3 face supply of 6; a target of 8 records
  `quota_target_infeasible` with remaining 0 and the plan target 8, while a
  target of 5 passes. A multiple-choice target is unassigned when every
  category has fewer than five candidates. A clue-type row with the same count
  is not marked infeasible: its target is an occurrence count. The test also
  covers a revision: the accepted-in-cell count lowers the new demand and the
  accepted-by-program count lowers the remaining capacity. The test asserts the
  `capacity_deficit` class of the detail.
- `test_03a_step_bound_routing` — a program whose census
  `max_task_reasoning_step_count` for a target category and answer meaning is
  below a target's step count is not eligible for that target. When no program
  supports the step count, the plan records `coverage_infeasible` instead of
  assigning an attempt that cannot succeed.

## What this does not prove

- That a replan preserves accepted work. That is
  [`d-replan.md`](d-replan.md).
- That a task can be constructed. That is
  [`../03b-construct-task-definitions/README.md`](../03b-construct-task-definitions/README.md).
- That the release selection leaves a valid release. That is
  [`../03d-select-release-tasks.md`](../03d-select-release-tasks.md).
