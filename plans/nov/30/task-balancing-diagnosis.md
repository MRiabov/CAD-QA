<!-- dont-say: allow-file -->

# Task balancing diagnosis, 2026-11-30

**Status:** working plan, 2026-11-30. This file owns the defect analysis of the
task quota plan and the constructor. The proposed design is in
[`task-balancing-redesign.md`](task-balancing-redesign.md); order and state are
in [`task-balancing-work-list.md`](task-balancing-work-list.md). It owns no
contract. A behaviour change named here is written into its owning doc before
it is implemented.

## Summary

- The family task reasoning step quotas do not sum to the global quotas. The
  plan asks for 1,192 step-1 tasks against a 500 target, and its family step-5
  quotas sum to 1,220 against a 1,500 target. The plan cannot reach its own
  high-step target.
- The per-family independent quota targets break their own sum rule and drop
  the global caps. A family with one task can be assigned six target-category
  targets and five answer-meaning targets.
- The per-program task quota is the desired average, not a ceiling. The pool
  has 10,944 task slots for 10,000 tasks, so the selection policy's oversampling
  is neutralized. Measured yield is not 6 per program: the small-pool runs
  produced 4–57 (15–57, mean 36, in `w6a-render-e2e`; 4–22 in
  `p0-w4a-sample`), and the 100-task cap did not bind. The pool is not the
  bottleneck. The 50-per-program figure is a hypothesis.
- `03b` chooses the first shapes in lexical order, not the shapes the target
  ledger needs. That is the direct cause of the edge, length, and number
  dominance. The absent values are `operation`, `membership`, `volume`, and
  `extent`; `solid_state` itself is present and step 1 is solid-state-dominant.
- Construction attempt budgets are shared across task reasoning step counts
  and consumed in step order, and the search cap is recorded as the same
  `construction_budget` detail as the attempt-budget gate.
- The task reasoning step count is inferred from a count, not measured. But the
  run does not prove the programs are shallow: step 5 was never allocated its
  global target, most programs had one or two attempts, and 918 of the 998
  step-5 `construction_budget` entries stopped before one rejection. Re-measure
  before lowering the target, and plan for steps 1–10 because the system will
  need them.
- The W6b review reports 51 enforced misses over `run0002` and 48 over
  `run0007`. The plan's success criteria are those enforced checks, not only the
  deferred caps. The answer-format cap is enforced; the target-category cap is
  deferred; the answer-meaning range is deferred and `infeasible` at seven
  supported meanings.
- The 10,000 release is a selective sample. Plan a larger candidate pool,
  construct it, and select the release set under the balance constraints. The
  candidate target is a policy value, not the 10,000 floor.
- The dev loop does not need that. It can target a small sample and a small
  pool; the same scheduler and ledger run with smaller numbers. It can also top
  up an existing set: ask for 1,000 more tasks and fill only the delta, reusing
  every accepted definition. A dev run can supply a custom balance policy, so
  the sample can focus on one rare target category, clue type, answer meaning,
  answer format, or task reasoning step count.
- The replacement is a measured target ledger plus deterministic fill rounds:
  capacity is a ceiling, the scheduler fills the scarce independent quota
  targets, and the constructor reports the measured maximum task reasoning step
  count and the actual clue types. Adaptivity is data-driven, not
  timing-driven, so the same inputs still reproduce the same run and still
  cache-hit.

## 1. What was read

The analysis is based on these sources, in this order.

- Requirements and contracts: `docs/dataset/requirements/PRD.md` sections 4,
  6, 7.2, and 8; `task-structure.md`; `planning-math.md`;
  `pipeline/03-task-generation.md`; the `03a` sub-documents;
  `03b-construct-task-definitions/a-construction.md`;
  `03c-resolve-deficits.md`; `05-validate-and-export-release/release-checks.md`.
- Code: `allocate_task_quotas.go`, `quotas.go`, `census.go`, `residual.go`,
  `requests.go`, `pass.go`, `construction.go`, `cover.go`, `deficit.go`, and
  `run/controller.go`.
- Artifacts: the plan, release, deficit ledger, and diagnosis under
  `runs/manual_verification/p0-dev-pass-2026-11-30/`. These are run artifacts,
  not committed.
- The W6b release-check review `plans/nov/30/w6b-release-check-pass.md` (on
  `main` at `f2e933e`) — the check report over `run0002` (51 enforced misses)
  with `run0007` (48) for comparison.

The plan-and-mix evidence is `run0002` (6,803 tasks), produced in `skeleton`
mode. The check baseline is the W6b replay of the production
`release-checks.yaml`: 51 enforced misses over `run0002` and 48 over `run0007`.
The two releases are different; do not compare their counts directly. `run0002`
is still the right object for the plan/mix analysis because it is the only
full-pool pass that planned task reasoning step count 5.

## 2. The current chain

```text
03a
  global task reasoning step quotas
    -> per-family task quota
    -> per-family task reasoning step quotas
    -> per-family independent quota targets
03b
  family independent quota targets
    -> target category and answer meaning cross-product
    -> first shapes in lexical order
    -> cover search at the requested task reasoning step count
03c
  underfilled quota target
    -> raise construction attempt budget, or request programs
```

The important structural fact is that `03b` reads
`assignment.QuotaTargets`, not the plan's global `QuotaTargets`. The global
plan is a report; the family assignment is the construction contract. That is
why the global balance targets can look reasonable while the release is not.

## 3. Defect analysis

### D1 — The family task reasoning step quotas do not sum to the global quotas

`03a` computes the global task reasoning step quotas from
`task_reasoning_step_share` over the steps the support table marks supported.
For `run0002` that is 500 / 1,500 / 4,000 / 2,500 / 1,500.

`quotas.go::familyStepQuotas` then renormalizes the global shares over each
family's supported steps and runs `largestRemainder` on that family's task
quota. A family with 8 tasks gets `1 / 1 / 3 / 2 / 1`; a family with 9 gets
`1 / 1 / 4 / 2 / 1`. Summed over 1,204 families:

| Task reasoning step count | Global target | Sum of family quotas | Release |
|---:|---:|---:|---:|
| 1 | 500 | **1,192** | 1,192 |
| 2 | 1,500 | **1,237** | 1,167 |
| 3 | 4,000 | **3,926** | 3,415 |
| 4 | 2,500 | **2,425** | 850 |
| 5 | 1,500 | **1,220** | 179 |

Two consequences follow.

1. The plan cannot reach the global step 5 target even if every family fills
   its quota, because the family quotas sum to 1,220.
2. The plan overfills step 1 and step 2 at the family level, so construction is
   asked to produce tasks the global mix does not want, while high-step work is
   rationed.

The current code has no equation that makes the family quotas a partition of
the global quotas. A two-level allocation needs a two-dimensional allocation:
first the global step count over families that can reach it, then the family
quota over its steps. The code does the second step independently per family
and never checks the first.

### D2 — The family independent quota targets violate their own contract

`c-quota-allocation.md` says a family's target counts sum to no more than
`family_task_reasoning_step_quota[family][step]`. The code does not enforce
that.

`quotas.go::familyDimensionTargets` calls `coverageCounts(total, shares)`.
When `total < len(values)`, `coverageCounts` returns one for every value. A
family with a task reasoning step quota of 1 and six supported target
categories therefore gets six `target_category` targets summing to 6. A family
with one task and five supported answer meanings gets five meaning targets
summing to 5.

The release shows the same problem in the other direction: the family target
maximum is `max(1, total)`, so the global caps never reach construction.

Observed release shares, with the check disposition:

| Dimension | Value | Release count | Share | Check disposition |
|---|---|---:|---:|---|
| target category | edge | 4,409 | 64.8 % | `target_category_share_cap` is deferred; R-12 goal, not the enforced gate |
| answer meaning | length | 1,985 | 29.2 % | `answer_meaning_share_range` is deferred and `infeasible` at seven meanings; missing coverage is the real miss |
| answer format | number | 3,301 | 48.5 % | `answer_format_share_range` is enforced; this is a real miss |

The answer-format cap is the enforced one. The target-category cap and the
answer-meaning range are deferred; with seven supported meanings, seven times
10 % is below 100 %, so the answer-meaning maximum is `infeasible` and the real
defect is missing coverage (`volume`, `membership`, `extent`, and others), not
the share. Do not lump the three together.

Also, 40 families have a task reasoning step quota of 1 at step 5 but no
step-5 target. The audit checked this: 39 of the 40 have step-5 deficit entries
and one has a step-5 release task. The defect is not invisibility.
`requests.go::shapesAt` falls back to the census when the plan names no target
category or answer meaning at a step, so a missing target makes the constructor
invent shapes from the whole census. That is worse than a silent miss: the plan
loses control of the shape.

### D3 — Capacity is the exact average, so the oversampling is neutralized

`allocate_task_quotas.go::Run` calls
`perProgramTaskQuota(release.tasks_min, len(programs))`. The function is:

```text
min(floor(0.01 * release.tasks_min), ceil(release.tasks_min / usable_programs))
```

With 10,000 tasks and 1,216 programs with a graph, that is 9. The family task
capacity is `program_count * 9`, so the pool capacity is 10,944 against a
10,000 target: 944 spare tasks, or 8.6 %.

The selection policy is larger than that: 1,500 active programs, a 1,000
usable floor, and 300–450 reserve. The quota model throws the oversampling
away by treating the observed usable count as the denominator and by making
capacity equal the desired average.

The second half is worse: `allocateFamilyQuotas` allocates the split task
target proportional to capacity. Doubling `per_program_task_quota` would
double every family's capacity and leave its allocated quota roughly
unchanged, because the target is still 10,000. A headroom multiplier only
helps if the fill loop is allowed to give a capable family more than its
proportional share. That is the design change this plan proposes; the
multiplier alone is not enough.

Observed release: median 6 tasks per program, maximum 9. That is not the
constructor's ceiling. The small-pool runs produced 15–57 definitions per
program in `w6a-render-e2e` (mean 36) and 4–22 in `p0-w4a-sample`; the maximum
was 57. The 100-task cap did not bind. The 50-per-program figure is a
hypothesis, not an observation. At the observed mean of 36, 1,216 programs
would be about 43,800 candidate definitions; at the observed maximum of 57,
about 69,000. Either way the pool is not the bottleneck. The plan asks for 9
and a specific mix; construction fills that mix, not the pool's capacity. The
shortfall is planning, not existence.

### D4 — `03b` chooses task shapes by lexical order, not by deficit

`requests.go::requestsFor` builds `shapesAt`, which iterates target categories
and answer meanings in sorted order. `requests.go::distributeQuota` then gives
the first `quota` shapes one unit each. A family with a task reasoning step
quota of 3 and 30 possible shapes gets the first three shapes, not the three
that are scarce.

That is why the release is dominated by alphabetically early target categories
and answer meanings. `operation`, `membership`, `volume`, and `extent` are
missing; `region` and `vertex` are sparse at specific steps. `solid_state`
itself is present (1,028 tasks), and step 1 is solid-state-dominant, not
edge-dominant. The global plan says "cover these"; the constructor says "take
the first few shapes".

This is also why the task reasoning step count analysis in the 2026-11-30
review is incomplete. The constructor is not choosing the highest-step or the
most scarce cell; it is choosing the first cell in a list. A construction
failure at step 5 may be a failure of the chosen cell, not of the program's
task reasoning step count.

### D5 — The construction attempt budget is a shared pool consumed in step order

`pass.go::constructProgramOnGraph` computes one `attemptLimit` as the sum of
`share.attemptsPerProgram[step]` over all requests. The shared counter is
consumed by requests in ascending task reasoning step count. A program's
low-step requests can spend the whole pass budget before its high-step request
runs.

For a single-program family with a task reasoning step quota of 1 at step 5,
the step-5 attempt budget is `ceil(1 * 1.5) = 2`. That is not enough to
distinguish "no chain exists" from "the search was cut off".

The deficit ledger confirms the ambiguity:

- 2,999 of 3,197 remaining tasks are `construction_budget`.
- There are 1,025 step-5 entries; 998 are `construction_budget`, and 918 of
  those 998 have `rejected_count: 0`.
- 1,594 entries have `attempt_count: 1`.
- `pass.go::deficitFor` assigns `construction_budget` both when
  `!pass.canAttempt()` (the attempt budget gate) and when
  `cover.go::searchChain` hits `max_cover_expansions` (the search cap).
- `03c` responds with `ReassignmentRaiseAttemptBudget`, which does nothing for
  the search cap.

The ledger cannot tell "not allowed to try", "tried and the search was cut
off", and "tried all candidates and proved no chain". That is a diagnostic
defect, not only a reporting nicety, because `03c` chooses the wrong repair.

### D6 — Capability is open-loop

`census.go::stepBoundFor` gives identity `len(members) - 1` and a value answer
the number of distinct answers. That is a necessary upper bound: with `m`
distinct answers you cannot need more than `m - 1` clues. It is not an
existence proof: it does not say a chain of that length exists.

`family_probe_success_rate` is hardcoded to 1.0; no probe runs. The support
table is derived from six coverage fixtures. In `run0002`, all eight step-5
cells are witnessed by one fixture (`02aa1604…`, the gusseted lattice), which
witnesses 81 of 88 supported rows overall. The plan then gives every one of
1,198 families a step-5 quota because the table says step 5 is supported
globally.

The support table is a feasibility observation over a fixture set. It is not a
statement about the pool's supply. The plan uses it as if it were.

### D7 — Cost samples are lost on re-entry

`construct_task_definitions.go::Run` writes `costs.json` only when the pass
produced cost samples, and it overwrites the file. A re-entry with reused units
has no samples, so the first full pass's cost distribution is not retained.
`run0002`, a fully cached re-entry, has no `costs.json` at all. The next pass
therefore cannot use the measured search cost to choose a budget.

### 3.8 Release-check evidence

The W6b review (`plans/nov/30/w6b-release-check-pass.md`) over `run0002` reports
172 rows and 51 enforced misses across 18 checks. `run0002` is the same
current-rule-set run the rest of this plan analyses; the review also records
`run0007` (168 rows, 48 misses) for comparison. The misses are not all the
same kind of target; classify them before using them as a ledger:

- `answer_format_step_mix` (12), `answer_format_share_range` (3), and
  `test_answer_format_share_range` (3) are genuine balancing targets.
- `step_share` (5) and `test_step_share` (5) are mix targets the owner may
  accept as `known_misses`.
- `target_category_coverage` (5), `answer_meaning_coverage` (4),
  `answer_format_coverage` (3), `clue_type_coverage` (3),
  `clue_reduction_form_coverage` (1), and the four `test_*_coverage` rows are
  coverage targets. Some are per split.
- `release_task_count` (1) is volume.
- `extraction_capability_coverage` (1) is a graph capability miss, not a task
  generation target; the scheduler records it and `03c` expands the pool.

The plan uses the P0 fallback mix (5 / 15 / 40 / 25 / 15), while `05`'s
`step_share` check reads `task_reasoning_step_share` (5 / 10 / 30 / 25 / 15).
The run did not set the policy to the fallback and bump the version. The two
baselines do not describe the same target; which side moves is an owner
decision.

Three implications for the design:

- The target ledger should be the pre-flight version of the balancing checks.
  Each ledger row is a report row, so the scheduler and `05` cannot disagree
  about what "filled" means. Today `03a::dimensionBounds` and `05::boundsFor`
  are separate arithmetic; a work item must share the bounds, dispositions, and
  the `infeasible` rule.
- The scopes are not all release-level. `answer_format_step_mix` is per task
  reasoning step count, and the `test_*` rows are per split. The ledger must
  carry split and step on every row, not only a global total.
- `extraction_capability_coverage` is not a balancing target. It is a graph
  capability miss; the scheduler records it and `03c` expands the pool. The
  scheduler must not pretend a task can create a capability the graphs lack.

## 4. What this means for the task reasoning step count question

The step-count analysis in the 2026-11-30 review is partly right and partly
overstated.

Right:

- The census bound is not a task reasoning step count promise.
- The probe success rate hook exists and never ran.
- A count of distinct answers is not a sequence of discriminations.

Overstated:

- The run does not show that the programs cannot chain. It shows that the plan
  never allocated the global step-5 target (family sum 1,220 against 1,500),
  gave most programs one or two attempts, and cut off 918 step-5 entries
  before recording a single rejection.
- The previous pass hit `max_cover_expansions` on 28.6 % of step-4 attempts, so
  the search cap was already binding at step 4 before step 5 was planned.
- A construction failure on a lexically early cell is not evidence about the
  program's highest-step cell.

The correct experiment is not "lower the step-5 target because the programs are
shallow". It is "give step 5 its own per-request budget, raise the expansion
cap, and measure the achieved task reasoning step count over the current pool".
Then decide whether the 1,500 target is reachable, a recorded miss, or a reason
to expand the pool.

The replacement design is in
[`task-balancing-redesign.md`](task-balancing-redesign.md); the work list,
owning docs, and open questions are in
[`task-balancing-work-list.md`](task-balancing-work-list.md).
