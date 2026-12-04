<!-- dont-say: allow-file -->

# Task balancing redesign — work list, 2026-11-30

**Status:** working plan, 2026-11-30. This is the order and state half of the
task-balancing work; the defect analysis is in
[`task-balancing-diagnosis.md`](task-balancing-diagnosis.md) and the design is
in [`task-balancing-redesign.md`](task-balancing-redesign.md). It owns no
contract. A behaviour change named here is written into its owning doc before
it is implemented.

## 1. Work list

`RB<n>` is a work-item ID local to this plan: the balancing work item series.
It is not a dataset priority label and not an implementation-plan milestone.
`P0-W<n>` and its letter checkpoints are the milestones in
[`plans/nov/21/dataset-implementation-plan.md`](../21/dataset-implementation-plan.md).
`RB1`–`RB12` are defined below; §2 maps each to its owning docs.

The sections are numbered in discovery order, not implementation order. The
sequence is:

0. **Baseline.** The 2026-11-30 forward revert put every non-doc path back on
   `main`: `generator/` is byte-identical to `main`, and the docs remain the
   design input. The earlier partial implementation (RB3, RB4, a partial RB5,
   and a provisional `03d`) is not a baseline to build on.
1. **RB3 and RB4** start again from `main`. Then **RB5**: the candidate and
   release target levels, the ranked request list, the round loop, meaning
   allocation, the `TG-24` reassignment, and the RB1/RB2 invariants.
2. **RB6:** the 6–10 scheduler and ledger assertion, then the measurement run.
3. **RB8:** the `03d` release selection, the soft clue rows, the bounded
   repair, and the shared evaluator; then **RB12:** parity.
4. **RB9:** dev mode; **RB10:** reproducibility; **RB11:** top-up.
5. **RB7:** measured-capacity pool sizing. It needs RB6's measurement and RB5's
   candidate task target; it is deferred until after RB11 so the dev loop
   settles first.
6. **RB1 and RB2:** fallback only. They are not scheduled while RB5's scheduler
   is the normal path.

The order is a sequence, not a dependency claim: an item may move earlier when
its listed dependencies are done.

### RB dependency graph and parallel waves

Each item's **Depends on:** line is authoritative; the graph and waves below are
a derived view of those lines and add no new dependency. A wave is a set of
items that can run concurrently once the previous wave is complete.

```mermaid
graph TD
  RB3["RB3 — stop details, costs.json"] --> RB4["RB4 — measured step count"]
  RB3 --> RB5
  RB4 --> RB5["RB5 — target ledger, fill scheduler"]
  RB5 --> RB6["RB6 — 6–10 assertion, measurement run"]
  RB5 --> RB8["RB8 — 03d selection, shared evaluator"]
  RB6 --> RB7["RB7 — lazy supply, pool sizing"]
  RB8 --> RB9["RB9 — dev mode"]
  RB8 --> RB10["RB10 — reproducible, cacheable"]
  RB8 --> RB12["RB12 — release-check parity"]
  RB9 --> RB11["RB11 — incremental top-up"]
  RB10 --> RB11
  RB1["RB1 — family arithmetic"] -.->|invariant in| RB5
  RB2["RB2 — shape selection"] -.->|invariant in| RB5
  RB1 -.->|fallback only| RB2
```

**Hard prerequisites.** `RB3 -> RB4 -> RB5` is a serial trunk. RB5 consumes RB3
and RB4 and encodes RB1 and RB2 as invariant tests, so those two are not
separate work. After RB5 the chain forks: RB6 and RB8 are independent (RB6 needs
RB4 and RB5, RB8 needs RB5), and after RB8 the items RB9, RB10, and RB12 are
independent. RB11 is the only item blocked by two others, RB9 and RB10. RB7 is
unblocked once RB6 is done and may run beside RB9, RB10, and RB12, but §1 defers
it until after RB11 so the dev loop settles first.

**Critical path.** `RB3 -> RB4 -> RB5 -> RB8 -> RB9 (or RB10) -> RB11`. RB6 and
RB7 form a side branch off RB5. Parallel work shortens the schedule only in the
two windows after RB5 and after RB8; it cannot shorten the trunk.

| Wave | Concurrent items | Blocked by |
|---|---|---|
| 0 | RB3 | none |
| 1 | RB4 | RB3 |
| 2 | RB5 | RB3, RB4 |
| 3 | RB6, RB8 | RB5 (RB6 also RB4) |
| 4 | RB7, RB9, RB10, RB12 | RB6 for RB7; RB8 for the rest |
| 5 | RB11 | RB9, RB10 |

**What limits concurrency.** Parallel agents must not edit the same files. The
expected collisions, read from the file areas each item names, are:

| File or area | Items | Note |
|---|---|---|
| `generator/config/<scope>/balance.yaml` | RB5, RB6, RB8, RB10 | RB6 and RB8 add keys |
| `generator/config/release-checks.yaml` | RB5, RB8, RB12 | shared evaluator rows |
| Run manifest and `run.json` | RB9, RB10, RB11 | serialize these |
| `03b` package | RB3, RB4, RB5, RB10, RB11 | RB4 and RB5 overlap |
| `01b` and `01c` program pool | RB7, RB9 | RB7 deferred past RB11 |

Because of these, useful concurrency is about three agents: the serial trunk
plus two independent tracks after RB5. RB1 and RB2 are fallback work and are not
scheduled; RB5 carries their invariants.

**Orchestrator assignment.** Give one agent the trunk `RB3 -> RB4 -> RB5`; it
is a single handoff-free chain and RB5 is the long pole. Then run one agent on
RB6 (launch its full-pool measurement so its wall-clock overlaps the other
track) and one on RB8. After RB8, run RB9 and RB10 in series on one agent
because both add manifest fields, and run RB12 beside them. RB11 follows RB9 and
RB10. RB7 follows RB6 and is held until RB11 completes.

### RB1 — Correct the family allocation arithmetic

**State:** proposed, as an invariant and fallback. **Depends on:** none.

This is not the first step of the redesign: RB5's scheduler bypasses family
quotas and fills the global ledger directly. Keep RB1's sum, cap, and
shape-selection invariants inside RB5. The old-code fix is a fallback only if
RB5 is abandoned; once RB5 lands, the family allocation is a retired report and
RB1 is not scheduled.

- Fix `perProgramTaskQuota` so it is a ceiling, not the desired average. The
  ceiling is the 1 % cap; the release target is demand. Do not allocate the
  pool's capacity as the quota.
- Fix `familyStepQuotas` so the sum of family task reasoning step quotas equals
  the global quota, or stop using family step quotas for construction and let
  the scheduler fill the global quotas directly.
- Fix `familyDimensionTargets` to use largest-remainder over the family's task
  reasoning step quota, with no per-family coverage floor, `sum(counts) <=
  task reasoning step quota`, and the global `minimum` and `maximum` carried
  through.
- Add a test that asserts the sum invariants over a synthetic pool with mixed
  family sizes.

**Pass condition:** over `run0002`'s pool, the family task reasoning step
quotas sum to the global quotas within the plan's rounding rule, and no family
target count exceeds its family task reasoning step quota.

### RB2 — Stop lexical shape selection

**State:** proposed, invariant in RB5; the old-code fix is fallback.
**Depends on:** none as an invariant; the fallback fix follows RB1.

If RB5 lands first, this becomes the fallback path for a plan without a target
ledger: rank shapes by remaining coverage and balance instead of sorted order.
Keep it as a testable invariant even when the scheduler is the normal path.

- Replace `requestsFor`'s cross-product and `distributeQuota` with a selection
  that ranks shapes by the target ledger's remaining coverage and balance
  deficits.
- Keep the construction attempt budget per request.
- Record the actual shape contribution, not the intended cross-product.

**Pass condition:** a synthetic pool where the alphabetically first cell is at
its cap and a later cell is at its floor produces the later cell, and a
synthetic pool with no cap room overfills nothing.

### RB3 — Separate the stop details

**State:** implemented on branch `task-balancing`; the Go package tests and the
end-to-end suite pin the closed stop details and their classification.
**Depends on:** none.

- Add the closed allocation details `attempt_gate`, `search_budget`,
  `answer_candidates_exhausted`, and the existing `no_cover`.
- Make `03c` map `search_budget` to a search-cap change, `attempt_gate` to an
  attempt-budget change, and `answer_candidates_exhausted` to a move or miss.
- Preserve `costs.json` across re-entry; append per plan version and carry
  reused cost samples forward.

**Pass condition:** the ledger distinguishes the four cases on a synthetic
batch, and `03c` does not raise an attempt budget for a search-cap stop.

Raising `max_cover_expansions` changes the constructor version and invalidates
the definitions it affects. The search budget is an owner/policy value set
before the pass; `03c` may record that a higher search budget is needed, but it
cannot apply one as a cheap retry.

### RB4 — Measure the achieved task reasoning step count

**State:** implemented on branch `task-balancing`; the measured maximum and its
probe are written by `03b` and read by the fill scheduler. The 6-10 measurement
run stays RB6; the bounded probe that replaces the removed ladder is F6.
**Depends on:** RB3.

- `03b` reports `measured_max_task_reasoning_step_count` for a failed high-step
  request.
- Store the per-program capability profile and probe success rate.
- The next plan or fill round uses `measured_max_task_reasoning_step_count`
  before requesting a task reasoning step count; RB5's fill scheduler is the
  consumer.
- Add an exploration budget for one task reasoning step above the measured
  maximum.

**Pass condition:** on a synthetic pool with one high-step program and one
low-step program, `03b` records the measured maximum and probe rate for each
program, and a failed high-step request names the measured maximum. The routing
assertion — the high-step target moves to the high-step program — is in RB5's
scheduler test.

### RB5 — Add the target ledger and fill scheduler

**State:** implemented on branch `task-balancing`: the target ledger, the
candidate and release target levels, the ranked request list, meaning
allocation, the round loop, `preferred_clue_types`, the `TG-24` reassignment,
and the RB1/RB2 invariant tests. A settled deficit ruling now records the
remaining count it settled and survives a resume, so a rerun does not retry it.
Release-check parity is RB12. The outstanding RB5 follow-ups are F1–F5 in §1's
follow-up table.
**Depends on:** RB3, RB4, and the docs/contract pass; RB1/RB2 are invariants
encoded in this slice, not separate prerequisites.

- Add the per-split target ledger and the deterministic fill rounds.
- Replace the deficit ledger with the target ledger (Q14); a deficit is
  `target - accepted`, so there is no second count document.
- Normalize the step-share target over the in-scope steps in both `03a` and
  `05`; use the even 5 / 10 / 30 / 25 / 15 proportions and retire the P0
  fallback (Q12).
- Encode RB1/RB2's sum, cap, and shape-selection invariants as tests on the new
  ledger; do not port the old family arithmetic into the scheduler.
- Make each ledger row mirror a `05` report row: split, task reasoning step
  count, dimension, and value. Include the per-step answer-format mix and the
  per-split coverage rows, not only the global totals.
- Add `candidate_oversampling` to `balance.yaml` and compute
  `candidate_task_target = release.tasks_min * candidate_oversampling`.
- Give the target ledger candidate and release levels, including
  `candidate_maximum` and `release_maximum`.
- Carry `candidate_maximum` (the scheduler's overfill cap) and
  `release_maximum` (the PRD cap selection enforces) on every row. One maximum
  cannot serve both a 2× candidate pool and the release.
- Use one bound arithmetic for `03a`, the ledger, and `05`: `minimum`,
  `release_maximum`, and `candidate_maximum`; do not keep a second
  `03a::dimensionBounds`. The `infeasible` rule and the evaluator extraction
  are RB8.
- Rank requests by coverage, then balance, then volume, with a normalized
  deficit and a per-program diminishing-return factor inside a tier. The factor
  uses accepted plus in-batch reserved counts, and a request uses the cell's
  unreserved remaining count, so a batch does not let the first programs take
  the whole deficit or overshoot a cap.
- Enforce the 1 % per-program hard cap (the only per-program cap), the
  per-program per-batch fairness bound, `candidate_maximum` on every dimension
  value, and the run totals `max_total_attempts` / `max_total_expansions`.
- Carry `preferred_clue_types` from the ledger deficit into the request as a
  soft hint, and record the actual clue types; selection balances the observed
  counts (Q4).
- Allocate each request's answer meaning from the cell's remaining meaning
  deficit, not from the program's first supported meaning.
- Apply the closed `TG-24` reassignment for a capacity deficit: one of
  `add_family_capacity`, `relax_target`, `raise_request_attempts`, or
  `no_change`. `03a` applies the plan change, `03b` reads the request-attempt
  hint, and the plan stores no family budget.
- Record a per-target miss with the owning dimension value, remaining count,
  stop detail, and plan version.

**Pass condition:** a full-pool run fills the independent quota targets in the
declared priority order, does not exceed a `candidate_maximum`, records the
remaining miss with the right stop detail, and keeps the target ledger as the
single count document. The step-share target normalizes to 100% over the
in-scope steps.

### RB6 — Re-measure the task reasoning step count question before changing the mix

**State:** implemented on branch `task-balancing`: the allocator writes targets
from whatever step rows the support projection carries, the fill scheduler and
the target ledger are asserted at steps 6–10
(`TestSchedulerAndLedgerAtStepsSixToTen`,
`TestSchedulerRefusesStepsAboveThePlanMaximum`,
`TestAllocationPlansStepsSixToTen`), and the full-pool measurement is in
Appendix C. The assertion is the scheduler and the ledger, not a release: the
P0 support vocabulary stops at step 5, so a real 6–10 release remains a
declared P1 preview. The step-5 target decision remains the owner's; Appendix C
records the measurement it uses. **Depends on:** RB4, RB5. The 6–10 assertion
is a scheduler and ledger test, so it needs RB5's ledger.

- Re-run the full pool with a per-request attempt budget and a higher
  `max_cover_expansions`.
- Measure the achieved task reasoning step count through 10, by target
  category and answer meaning. The P0 release may stop at 5, but the system
  must not need a rewrite for 6–10.
- Add the 6–10 assertion this work batch requires (Q9): a scheduler and ledger
  test above step 5. A real 6–10 run needs the support table and P1 gate
  extended, so the test must say whether it asserts the scheduler or the
  release.
- Decide whether the step-5 target is reachable, a recorded miss, or a reason
  to expand the pool. This is an owner decision, not an agent change.

**Pass condition:** the 6–10 scheduler and ledger assertion passes, the run
produces a measured task reasoning step count distribution through the highest
supported step, and the high-step target has a recorded decision. A real 6–10
release run is recorded as a P1 preview, not inferred.

### RB7 — Lazy supply and pool sizing

**State:** implemented on branch `task-balancing`: the initial pool is sized by
the selection policy, not a task-yield estimate; a target `ProgramRequest`
carries the metadata-visible family constraints `03c` derives, and `01b`
promotes matching reserve rows before it extends the hash order; the family cap
counts active programs only; reserve and unselected rows stay out of `01d`/`02`.
The docs `01b`/`01c` own the rule and `03c` names the request shape. **Depends
on:** RB6, RB5. The candidate task target it compares against is RB5's
`release.tasks_min * candidate_oversampling`.

- Do not size the pool from a guessed 6-task yield. The measured yield is 15–57
  per program in `w6a-render-e2e` (mean 36) and 4–22 in `p0-w4a-sample`; the 1 %
  cap is 100 and did not bind. Use the measured capability profiles.
- Expand the pool only when the target ledger has a `capacity_deficit` against
  the candidate target after the fill rounds, not when the release floor is
  above the current plan and not from a yield estimate.
- Promote reserve programs only when a specific independent quota target is
  short, not only when the usable floor is short. Reserve here is the `01c`
  program reserve, not the unselected candidates.
- Graph the initial active set once; graph each promoted or supplemental
  program when it enters. Never graph the reserve or an unselected candidate.

**Pass condition:** a pool that cannot reach the candidate target records a
`capacity_deficit` and promotes reserve programs or expands; a pool that reaches
it does not fetch or graph reserve or supplemental programs beyond the active
set.

### RB8 — Add selective sampling and release selection

**State:** implemented on branch `task-balancing`: the shared deficit-fill
rank, the coverage, balance, and volume passes, the bounded repair, the shared
release-check evaluator with the `infeasible` and `known_miss` records, the
release-check set, and one definition per prompt identity. `04` renders the
selected set and `05` filters and reconciles against it; the release id names
the release inputs, so a changed selection replaces the release directory under
the same id. The parity test is RB12. **Depends on:** RB5.

- Add the release selection step `03d`, the final `03` sub-step (Q7): fill the
  release target ledger with the shared deficit-fill rank (coverage, then
  balance, then volume); clue type and clue reduction form are soft scores, not
  hard vetoes; a bounded one-for-one swap repairs a residual clue-row
  violation; enforce `release_maximum` through the shared evaluator; a bound
  the coverage floor makes impossible is `infeasible` and a satisfiable
  shortfall is a miss the owner may accept as a `known_miss` (Q15); one
  definition per prompt identity; deterministic hash tie-break; record leftovers
  as unselected candidates, not failures.
- Enforce the release check set: per-step answer-format mix, per-split coverage
  and step mix, the 80 % three-or-more-step floor, the exact P0 step set
  including step 5, the 10,000 task floor, and the 1,000-program floor.
- Filter by implementation scope. A dev custom policy may request P1 values,
  but a release selection keeps only P0 values.
- Keep selection before `04`, not inside `05` (Q13). The renderability guarantee
  is already the contract: `04` never rejects a task definition, and a missing
  template is a `prompts.yaml` defect that stops the run. No backfill path is
  needed; rerun `04` after a fix.

**Pass condition:** a synthetic candidate pool with surplus easy cells and
scarce hard cells selects the scarce hard cell before the easy cell by the
release deficit; a clue-row imbalance is repaired by a swap that preserves
coverage; the release is inside the caps and the check set, or the Q15
`infeasible`/`known_miss` disposition is recorded; the unselected candidate is
recorded; and `05` has nothing to drop except extraction capability misses.

### RB9 — Add the dev iteration mode

**State:** implemented on branch `task-balancing`; a dev sample runs the same
scheduler, constructor, and selection code and marks its output `dev_sample`.
Under the full checks policy its `05` still holds the review gate (the dev
sample is a review aid, and the gate wants reviewed tasks and a residual draw);
a skeleton policy completes the export. **Depends on:** RB5, RB8.

- Add a run mode with a 500-task target, a 100-program slice (the pool below
  100, at least 50), and no candidate oversampling (Q8).
- Reuse the same scheduler, target ledger, constructor, and selection code.
- Accept a custom `BalancePolicy` YAML file with the same schema and loader,
  record its version and hash, and mark the output as a dev sample (Q10).
- Give dev mode its own `tasks_min`, `programs_min`, `active_count`, and
  `usable_floor`; run `05` through its normal path with
  `generator/config/release-checks-dev.yaml`, which uses the same schema and
  marks the release-only rows `not_applicable`. A 500-task sample fails the
  release `release_task_count` and `programs_min` rows by construction.
- Do not promote reserve or build the full graph pool in this mode. Reserve here
  is the `01c` program reserve.
- Record the mode, target, program count, and oversampling in the manifest.

**Pass condition:** a dev run produces the requested small sample from the
small program slice, does not build the full pool, and its output is marked as
a dev sample, not a release candidate. A custom policy can focus the sample on
one rare target and records a precise miss when no program can fill it.

### RB10 — Make the scheduler reproducible and cacheable

**State:** implemented on branch `task-balancing`: the scheduler inputs are
recorded, the capability profile is content-keyed, and a warm run reuses the
accepted definitions. The remaining memo decode cost is F7. **Depends on:**
RB5, RB8.

- Record the scheduler inputs: the run inputs in `run.json` (seeds, the
  maximum task reasoning step count, and the balance and scope-constants policy
  hashes, which carry candidate oversampling and the fill budgets) and the
  constructor version from `component_versions`. The live target ledger hash is
  not a run input; record it in the `03d` `ReleaseSelection` and its pipeline
  stage identity. They are not all cache identity.
- Key the capability profile by `program_sha256`, `graph_identity_sha256`,
  `constructor_version`, `target_category`, and `answer_meaning`. Exclude
  policy, seed, target, split, and family (`DS-ADR-07`).
- `definitionDevKeyDocument.Requests` and `.Steps` already exist, so a changed
  request set already recomputes that program. The real work is the new request
  fields (attempt and search budgets, preferred clue types). The unit stays per
  program (`TG-23`); per-request units are a `TG-10`/`TG-16` change.
- Sort keys and use stable hashes; no wall-clock or random numbers in the
  schedule.
- Test cold-run determinism (same initial state produces the same batches) and
  warm-run continuation (a warm run starts from final profiles and the accepted
  set, so it does not replay the cold batches). Test that an unchanged target
  reuses accepted definitions and a changed target recomputes only the affected
  requests.

**Pass condition:** the reproducibility test passes, and a warm run reports the
expected reused and recomputed units.

### RB11 — Incremental top-up

**State:** implemented on branch `task-balancing`; the top-up delta is a new
plan revision and the accepted parts stay byte-identical. **Depends on:** RB9,
RB10.

- Add `--add-tasks N` that raises the release target by `N`; the candidate
  target is the new release target times `candidate_oversampling`. In a dev
  sample the accepted count equals the release target and oversampling is 1, so
  this is the `accepted + N` case.
- Fill only the remaining deficits. Do not ask for already accepted shapes.
- Reuse accepted definitions by `task_id` and `definition_sha256`. The `03b`
  program pass may re-run for the new request set, because the dev key covers
  the whole program pass and its request set; per-request units would avoid
  that and are a `TG-10`/`TG-16` change.
- Append new definitions to a new part sequence; never rewrite an old part.
- Make the top-up work with a custom dev policy: the delta is measured against
  that policy, and the accepted definitions are reused.
- Re-run selection over the combined candidate pool when needed; it is cheap and
  deterministic, and it does not recompute a task.

**Pass condition:** starting from 500 accepted tasks, a top-up of 1,000 adds
only the 1,000 delta, leaves the first 500 `task_id`s and parts byte-identical,
and is idempotent when repeated. A custom-policy top-up fills the rare item
until the requested count or a precise miss.

### RB12 — Release-check parity

**State:** implemented on branch `task-balancing`; the parity test runs the
selection and the `05` evaluator over the same synthetic pool. **Depends on:**
RB5, RB8.

- Add a test that fills a synthetic candidate pool to the target ledger, runs
  the release selection, and evaluates the same checks `05` evaluates.
- Assert the Q15 disposition: no enforced miss except
  `extraction_capability_coverage` and any recorded capability miss; an
  `infeasible` bound and an owner-accepted `known_miss` are the only other
  permitted non-passes, and both are recorded by the shared evaluator that `05`
  uses.
- Include the per-split and per-step rows, the 80 % floor, the exact P0 step
  set, and the 10,000 floor.
- Include the jointly infeasible case: a coverage floor plus a cap that cannot
  both hold must produce the contract's `infeasible` or `known_misses` record,
  not an endless selection loop and not a silent coverage drop.

**Pass condition:** the parity test is green on a synthetic release the
scheduler filled, and it fails when the selection is bypassed, a cap is
removed, or an infeasible pair is not recorded.

### RB13 — Fill run totals scale with the target

**State:** implemented on branch `task-balancing` (2026-12-01). **Depends on:**
RB5, RB6.

The run totals were constants (`max_total_attempts: 200000`,
`max_total_expansions: 20000000`), sized on the 500-task dev sample. The
2026-12-01b dev sample spent 20.4M expansions for 304 definitions, so the same
constant would stop a 10,000-task release after a few hundred tasks.

- A zero `max_total_attempts` or `max_total_expansions` takes
  `fill.attempts_per_candidate_task` or `fill.expansions_per_candidate_task`
  times the plan's candidate task target; a positive total overrides it.
- The committed estimates are 10 attempts and 100,000 expansions per candidate
  task, against a measured 7–9 attempts and 67,000–98,000 expansions per
  definition on the 2026-12-01 and 2026-12-01b dev samples.
- The expansion total bounds candidate searches, not requests. An attempt spends
  at most one `search_budget`, so the batch's allocated attempt budget is
  trimmed to
  `min(max_total_attempts − attempts_spent, (max_total_expansions −
  expansions_spent) ÷ search_budget)`. The trim is a water-fill: every request
  keeps its first attempt before any request keeps a second, and the remainder
  goes to the earliest requests that still have room.
- Reserving `attempt_budget × search_budget` per request at admission was tried
  on 2026-12-01 and reverted: the worst case is 400k per request against a
  measured ~3k, so a 50M total admitted ~125 requests and the run built 83
  definitions (cold question memo) and 115 (warm) where the old admission built
  304. Definitions follow the cells a batch covers, not the attempts one cell
  spends.

**Pass condition:** a plan with a candidate target derives its totals from the
estimates; the batch's allocated attempt budget never exceeds either run total;
the trim gives every request its first attempt before any request keeps a
second. `Test03bRunTotalScalesWithTheCandidateTarget`,
`Test03bExpansionTotalIsAHardBound`, and
`Test03bBudgetTrimKeepsEveryRequestSeen` pin them. The 2026-12-01e dev sample at
the derived totals built 339 definitions and selected 337, against 304 and 299
before the change, in 6m25s.

### Outstanding follow-ups — 2026-12-01

RB3–RB12 are implemented on the branch. All F1–F7 are implemented or closed by
contract; the only remaining gap is the golden-graph test for the cap-stopped
probe mapping, recorded in the testing doc. The
authoritative gap, owner doc, and closing check are in
[`unimplemented-fixes.md`](../../../docs/dataset/implementation/unimplemented-fixes.md);
this table owns only order and state. They are follow-ups inside RB4, RB5, and
RB10, not new RB items, and none reopens a completed RB pass condition.

| Follow-up | Parent | State | Closes when |
|---|---|---|---|
| `F1` 03a plan-time supply check | RB5 | implemented: the per-row task-count bound caps an infeasible row at its supply | `test_03a_quota_target_infeasible` (passes) |
| `F2` 03b rank-allocated program effort | RB5 | implemented: floors, rank water-fill, cell ceiling, and persisted `program_attempts` | `test_03b_program_effort_ceiling` (passes) |
| `F3` 03b prune before the constructor | RB5 | implemented: the no-candidate, no-fact, and clue-bound filters run before the attempt | `test_03b_prune_infeasible_cell` (passes) |
| `F4` Pass-level harvest coverage | RB5 | implemented and tested: the pass emits the harvested definitions and fills only their own rows | `test_03b_harvest_not_target_substitution` (passes) |
| `F5` Harvest capacity across requests | RB5 | implemented: the scheduler reserves a watermark and the pass keeps one counter per program | `test_03b_target_first_harvest_budget` (passes) |
| `F6` Bounded maximum-step probe | RB4, RB6 | implemented: one probe at `measured_max + 1`, `probe_status`, and the `program_probes` budget | `test_03b_bounded_probe` (passes) |
| `F7` Memo hit still decodes the graph | RB10 | resolved by contract: a memo hit skips the search; the part decode is one sweep and the no-decode claim is removed | no code check; the doc correction is the closure |

`F1`–`F7` are done. The last batch was the constructor-quality pass: the supply
check fails an infeasible cell before construction, the rank split protects a
high-step request, and the probe supplies a measured maximum instead of the
census bound. `F3` and `F4` are the next constructor-quality pass; `F5` is the
next cache and efficiency pass. This order is a sequence, not a dependency
claim: `F1`–`F5` are independent, and `F6` needs only the capability profile row
shape, which is already live.

### T1 — Rebuild each 03b test graph once, not once per record

**State:** implemented, 2026-12-01. **Depends on:** none. This is test-tier
cost, not a behaviour gap; `F1`–`F6` do not wait for it.

The `03b` contract tier — `Test03bGoldenRecordContract`,
`Test03bTaskConstructionOracleRecords`, `TestSupportTableOverCoverageFixtures`,
and the acceptance, property, region, and choice-pool tests — rebuilds the graph
through `02a`/`02b`/`02c` for every record it constructs. There are 30
`buildGraph` sites over 10 distinct programs: the plain box program is built 11
times and the box-with-hole program 10. Each site starts two fresh Python
workers, and `import cadquery` alone takes 2.2 s here, so the tier spends about
96 of the package's roughly 140 seconds re-importing OCP and re-executing the
same shapes.

- Memo `buildGraph` lazily for the life of the test binary, keyed by the program
  text hash, the `02a`/`02b`/`02c` version, and the scope-constants hash,
  writing into a package-scoped temp directory instead of a per-test
  `t.TempDir()`. The 30 builds become 10, and the geometry tier drops from
  about 96 s to about 32 s. Lazy, not an eager `TestMain` preflight: an eager
  setup would make `-run TestX` pay every build and would turn a graph failure
  into a whole-binary setup failure.
- Do **not** run the tier in parallel. The tests pin constructor and
  cover-search arithmetic, where an interleaved failure is much harder to read
  than a slow pass; deterministic failure output is worth more than the wall
  clock.
- Add a `testing.Short()` skip for the geometry tier, so the scheduler and
  ledger tests run in under a second and the full tier stays in the Go gate.
- Do not cache the graph across runs. A disk cache keyed by the same inputs
  would remove the remaining ~32 s on a warm machine, and it is rejected: a warm
  hit that misses one input hides a graph-schema change, which is the failure
  this tier exists to catch. Fresh-by-construction stays.
- No contract change is needed. The test doc's rule that the graph under test is
  `02c`'s graph and not a checked-in copy still holds: one memoized rebuild per
  distinct program is still `02c`'s graph. `03b` reads only typed Parquet, so a
  committed graph part per program is the alternative, and it is rejected for
  the same staleness reason.

**Pass condition:** the geometry tier finishes in about 35 s and the whole
`03b` package in about 75 s on this 8-core machine, `-short` finishes in under
5 s, the assertions are unchanged, and a graph-schema or scope-constants change
still fails the tier rather than passing against a cached graph.

**Result (2026-12-01):** the `03b` package runs in 45 s cold and 0.36 s under
`-short` on this machine. The memo key covers the program text hash, the
AST/runtime/graph schema versions, the graph rule-set version, the
normalization version, the implementation scope, and the scope-constants hash;
`TestGraphFixtureKeyNamesEveryInput` pins the dynamic inputs.

**Revision (2026-12-04):** the cross-run rejection is reversed, and the
no-parallel rule is superseded. The objection was a warm hit that misses one
input; the answer is a key over the content of every production input, not a
manually maintained list of them. A graph entry is keyed by `graphFixtureKey`
plus a hash of the `02` pipeline stage code, the Python worker tree, the worker
contract, the dependency lock, and the Go runtime; a support entry is keyed by
`SupportCacheKey` plus a hash of the `03` pipeline stage code. The test's own
build request is pinned by one version constant, so editing an assertion does
not rebuild every graph. A changed input is a different key, so nothing is
hidden; an unchanged input is a hardlink restore, so the tier stops paying
for the graph builds and the derivation on every invocation. The tier still
runs its assertion every time, `-count=1` stays, and a CI control job runs the
cold derivation with
`CADQA_TEST_CACHE=off` so the cache itself cannot become the only thing
tested. The contract is
[`00-testing-strategy.md#fixture-cache`](../../../docs/dataset/implementation/pipeline/testing/00-testing-strategy.md#fixture-cache).

### D1 — Multi-step references

**State:** owned by `P1-W7`
([implementation plan](../21/dataset-implementation-plan.md#p1-work-list)),
last in P1 order. **Owner doc:**
[`task-structure.md`](../../../docs/dataset/requirements/task-structure.md#22-task-clue)
section 2.2 and section 9 Q10. The contract is written (2026-12-01); the
constructor is unbuilt.

The 8–10 tiers are unbuilt. Steps 1–7 are supported since `c4ed1a2`: the
derivation now sweeps a request's candidates cheapest-first and treats a
candidate that stops on the expansion cap as unresolved, so the table carries
22 / 21 / 20 / 15 / 12 / 8 / 6 rows at steps 1–7. Steps 8–10 carry no supported
row and are `unknown_budget` on every cell: the 20k cap stopped every candidate
without a decision, so the table no longer claims a grammar limit there.

The tail therefore has two prices. Raising `max_cover_expansions` is a
`scope-constants` and `constructor_version` change that invalidates definitions,
and the multi-step reference adds the axis instead. Both are owner calls;
`P1-W7` is the requirements contract, and the cap increase is the measurement
that would say whether the multi-step reference is even needed for step 8.

The ceiling is the clue vocabulary: the current contract lets a clue read the
set an earlier clue left, but not the set the clue matched, so a relation chain
stops after one hop. The resolution is a clue that narrows a set which is not
the target, with a later clue referring to the set it left: multi-step
references, now the named reference set contract in section 2.2 and Q10.

This was a requirements contract change, not an `03a` or `03b` fix. The contract
has landed (2026-12-01) and the constructor is the remaining work. Until it
lands, the P1 step set stops at the supported maximum, and a declared step with
no supported row stays the `03a` input-error question recorded in
[`a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#open-questions).
The diagnosis and the two probes are in that open question.

**Closes when:** the multi-step-reference contract is written in
`task-structure.md`, its prompt phrase and binding are in `prompt-content.md`,
and one 7-step task is constructed on the dev sample and recorded in the
support table. The first two are done (2026-12-01); the construction is the
remaining condition.

## 2. Owning docs to change before code

| Doc | Change |
|---|---|
| `docs/dataset/implementation/planning-math.md` | Capacity versus allocation; the target ledger; the fill rounds; the invariant that family step quotas sum to the global quotas; one step-share target normalized over the in-scope steps. |
| `03a-allocate-task-quotas/c-quota-allocation.md` | Replace the per-family coverage-floor equations and the proportional family quota with the capacity and fill model; use the even 5 / 10 / 30 / 25 / 15 proportions and retire the P0 fallback; define the global-to-program task reasoning step allocation. |
| `03a-allocate-task-quotas/a-support-derivation.md` | Separate support (global feasibility) from supply (per-program measured task reasoning step count). |
| `algorithm/program-capability-census.md` | State that `max_task_reasoning_step_count` is an upper bound; add the measured maximum task reasoning step count and probe success rate. |
| `03b-construct-task-definitions/a-construction.md` | Per-request construction attempt and search budgets; the measured maximum task reasoning step count; deficit-led shape selection; clue-type steering; the distinct stop details. |
| `03c-resolve-deficits.md` | The deficit-only controller reading and writing the target ledger; a deficit is `target - accepted`; the new stop details; the program-reserve trigger; the stop rule; the search-budget escalation limit. |
| New `algorithm/deficit-fill.md` | The shared rank and driver: tier, normalized deficit, per-program share penalty, soft-row penalty, hash tie-break, termination, and the two consumers. |
| New `03d-select-release-tasks.md` | The release deficit fill before `04`, the soft clue rows, the bounded repair, the unselected candidates, and the determinism rule. The `04` renderability guarantee means no backfill path is needed. |
| `pipeline/03-task-generation.md`, `pipeline/00-end-to-end.md`, and `pipeline/io-contracts.md` | The new `03d` sub-step and the candidate-to-release IO contract. |
| `run-contract.md` | The dev-sample mode, the custom dev policy, `--add-tasks`, the top-up manifest fields, the candidate oversampling factor, and the scheduler inputs. |
| New `devtools/dev-sample.md` | The dev run mode, the custom policy, the top-up, the dev-mode `05` settings, and the "dev sample, never a release" rule. |
| `generator/config/<scope>/balance.yaml` | New capacity, candidate oversampling, step-range, scheduler, per-request attempt/search budget, and `release.repair_swaps` keys; one even step-share mapping with the P0 fallback retired; the dev policy is a separate file with the same schema. |
| `generator/config/release-checks.yaml` | The `candidate_maximum` and `release_maximum` split; normalize the step-share target over the plan's declared step set; the `infeasible` and `known_misses` path the selection shares. A new `release-checks-dev.yaml` carries the dev thresholds and the release-only `not_applicable` rows. |
| `05-validate-and-export-release/release-checks.md` | The ledger-to-check mapping; normalize the step-share target over the plan's step set; the selection enforces the same rows; the extraction capability exception. |
| `docs/dataset/implementation/pipeline/03-task-generation/decisions.md` | New decisions extending or superseding `TG-5`, `TG-6` (`TG-20`), `TG-10`, `TG-16`, and `TG-18`; `TG-19` already records the shared evaluator, and `TG-26` records the shared deficit-fill core. |
| `docs/dataset/implementation/pipeline/01b-select-program-pool.md` | RB7's measured-capacity pool sizing and the difference between program reserve and unselected candidates. |
| `docs/dataset/implementation/pipeline/01c-fetch-program-pool.md` | RB7 and RB9's promotion rule and lazy graph build. |
| `docs/dataset/implementation/pipeline/02-execute-cadquery-and-build-graph/02c-build-cad-graph.md` | The per-part decode unit the fill batch uses. |
| `docs/dataset/implementation/algorithm/program-capability-census.md` | The census is an upper bound; the profile is the measured lower bound; `FamilyProfile` is a roll-up. |
| `docs/glossary.md` | The new terms before they enter a contract: target ledger, candidate task target, release task target, program capability profile, fill round, unselected candidate. |
| `docs/dataset/implementation/open-questions.md` | Mirror any follow-up questions that arise; Q1–Q17 are answered here. |
| `docs/dataset/implementation/missing-contracts.md` | The absent selection contract, dev-mode `05` contract, and total construction budget, with a recommendation. |
| `docs/dataset/implementation/file-trees.md` | Any new scheduler package or `03d` directory. |

Every changed `03a`, `03b`, `03c`, and `03d` doc also needs its mirror under
`pipeline/streamlined/` and `pipeline/testing/`; the doc-mirror gate fails
without it. The `03d` mirror is required (Q7 chose a new stage).

**State:** the 2026-11-30 docs consistency pass on
`task-balancing-docs-consistency` applied this table. The requirement
terminology, the typed-model index, and the pipeline docs now name demand-led
construction and `03d`, and `05` reconciles the task chain through the
selection.

**State (streamlined pass):** the 2026-11-30 streamlined pass made the
capability-profile home, the `TG-24` reassignment record, the fill ranking
arithmetic, the selection accept rule, RB7's measured-capacity sizing in
`01b`/`01c`, and the dev/top-up manifest fields explicit. The `03a`/`03c` code
still carries the pre-`TG-23` family quotas and the
`raise_attempt_budget`/`add_family_quota` kinds; that is the first RB5 slice.

`TG-6` said task generation is supply-driven by default and a cell-level demand
query is a last resort. Q16 accepts the reversal: demand-led fill over measured
supply is the design, and `TG-20` records the supersession. It must not arrive
as an implicit code change.

Adding `03d` is a new pipeline stage, so it also needs the doc mirrors under
`pipeline/streamlined/03-task-generation/03d-…` and
`pipeline/testing/03-task-generation/03d-…`, plus its row in
`pipeline/00-end-to-end.md` and `pipeline/io-contracts.md`. Q7 chose the new
stage, so the mirror is required and the doc-mirror gate will block the work
otherwise.

The `03` control flow is a loop (fill rounds plus the `03c` back-edge). The
pipeline docs currently call the stage graph a DAG; where the `03` loop is in
scope, name it the `03` control flow or the fill loop, not a DAG. A repo-wide
rename of the remaining stage-map prose is a separate docs pass.

## 3. Decision index

`Q<n>` is a stable label used by the design
([`task-balancing-redesign.md`](task-balancing-redesign.md)) and the owning
docs. Every question below was answered by the owner on 2026-11-30; the answer
lives in the owning doc, and this table only indexes it. The plan holds no open
question. An unresolved follow-up is recorded in the doc that owns it and
mirrored in
[`open-questions.md`](../../../docs/dataset/implementation/open-questions.md);
it joins this table only after it is answered.

| Q | Decision | Home |
|---|---|---|
| Q1 | The fill loop lives in `03b`, or in a scheduler package that `03b` calls; `03c` stays the deficit controller. | [`03b/d-fill-scheduler.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md) |
| Q2 | The family is a split and isolation unit, not a quota unit; its union is a roll-up for `03c`. | [`03a/c-quota-allocation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md), [`planning-math.md`](../../../docs/dataset/implementation/planning-math.md) |
| Q3 | No per-program cap exists below the 1 % hard cap; the diminishing-return weight is a score, not a cap. Per-program diversity, if wanted later, is a release-selection downsample. | [`03b/d-fill-scheduler.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md) |
| Q4 | Clue type and clue reduction form are balanced at selection from observed candidates; `preferred_clue_types` is a soft construction hint. | [`03d-select-release-tasks.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03d-select-release-tasks.md), [`03b/d-fill-scheduler.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md) |
| Q5 | The support table is a QA and feasibility baseline, not a per-family supply promise; allocation reads the measured capability profiles and the target ledger. | [`03a/a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md) |
| Q6 | `candidate_oversampling = 2` is a policy value, not a constant. | [`generator/config/p0/balance.yaml`](../../../generator/config/p0/balance.yaml), [`03a/b-balance.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md) |
| Q7 | Release selection is `03d`, the final `03` sub-step before `04`; the `03d` mirrors are required. | [`TG-21`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md), [`03d-select-release-tasks.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03d-select-release-tasks.md) |
| Q8 | The dev sample is 500 tasks from the first 100 programs of the stable hash slice (the pool below 100, at least 50) with no candidate oversampling. | [`devtools/dev-sample.md`](../../../docs/dataset/implementation/devtools/dev-sample.md) |
| Q9 | Assert the scheduler and ledger at 6–10 in this work batch; a real 6–10 release run stays a declared P1 preview. | `RB6` in this file |
| Q10 | The custom dev policy is a YAML file with the same schema and loader as `balance.yaml`; it has no separate CLI target-override language. | [`devtools/dev-sample.md`](../../../docs/dataset/implementation/devtools/dev-sample.md) |
| Q11 | Keep the current `run_id` anchoring; a dev top-up stays in the same run as a new plan revision. The meaning of `run_id` across separate parts stays a known structural issue. | [`run-contract.md` §9.1.1](../../../docs/dataset/implementation/run-contract.md#911-dev-sample-mode-and-top-up) |
| Q12 | Steps 1–5 use 5 / 10 / 30 / 25 / 15, normalized over the policy's declared step set; the separate P0 fallback mapping is retired. | [`planning-math.md`](../../../docs/dataset/implementation/planning-math.md), [`03a/c-quota-allocation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md) |
| Q13 | Selection runs before `04`; there is no backfill path, and rerunning `04` after a fix is cheap. | [`TG-21`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md), [`03d` §Why selection is before `04`](../../../docs/dataset/implementation/pipeline/03-task-generation/03d-select-release-tasks.md#why-selection-is-before-04) |
| Q14 | The target ledger replaces the deficit ledger; a deficit is `target - accepted`. | [`TG-22`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md) |
| Q15 | `03d` enforces release bounds through the same evaluator, outcome set, and `infeasible` rule as `03a` and `05`; it proposes but never accepts a `known_miss`. | [`TG-19`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md) |
| Q16 | Task generation is demand-led over measured supply; `TG-20` supersedes `TG-6`. | [`TG-20`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md) |
| Q17 | The owner delegates the order to §1: RB3, RB4, RB5, then RB6, RB8, RB12, RB9, RB10, RB11, RB7. RB1/RB2 are invariants inside RB5; the old-code fixes are fallback only if RB5 is abandoned. | §1 of this file |

## Appendix A — Run numbers

`p0-dev-pass-2026-11-30` `run0002`, skeleton validation mode:

- release: 6,803 tasks over 1,216 programs, 1,204 program families;
- splits: train 4,742, validation 1,045, test 1,016;
- plan: 10,000 tasks, 1,216 programs with a graph, 1,204 families, 1,192
  single-program families and 12 two-program families;
- per-program task quota: 9; family task capacity sum: 10,944; allocated:
  10,000;
- release tasks per program: median 6, maximum 9;
- task reasoning step mix: 1,192 / 1,167 / 3,415 / 850 / 179;
- deficit ledger: 2,999 of 3,197 remaining are `construction_budget`; 918 of
  the 998 step-5 `construction_budget` entries have zero rejections; 1,594
  entries have one attempt.

Small-pool runs, for the capacity comparison:

| Run | Programs | Plan per program | Produced | Per program |
|---|---:|---:|---:|---:|
| `w6a-render-e2e` | 8 | 100 | 290 | 15–57, mean 36 |
| `p0-w4a-sample` | 8 | 100 | 97 | 4–22 |

The 8-program pool is capped by the 1 % rule at 100 per program, so it cannot
reach 10,000. That is a sample-size limit, not a constructor limit. The 100-task
cap did not bind, so the 50-per-program figure is a hypothesis, not an
observation. At the observed mean of 36, the full pool's 1,216 programs would
give about 43,800 candidate definitions; at the observed maximum of 57, about
69,000. Either way the plan treats the 10,000 release as a selection and the
pool as abundant.

## Appendix B — Reproduction

```bash
# Plan and ledger
uv run python - <<'PY'
import pyarrow.parquet as pq
p = "runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002/03a-allocate-task-quotas/parts/task-quota-plan-3.parquet"
row = pq.read_table(p).to_pylist()[0]
print(row["task_reasoning_step_quotas"])
PY

# Release mix
uv run python - <<'PY'
import pyarrow.parquet as pq
p = "runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002/release/current/release.parquet"
rows = pq.read_table(p).to_pylist()
from collections import Counter
print(Counter(r["task_reasoning_step_count"] for r in rows))
print(Counter(r["target_category"] for r in rows))
PY
```

The diagnostic record is
`runs/manual_verification/p0-dev-pass-2026-11-30/diagnosis.md` (run artifact,
not committed).

## Appendix C — RB6 measurement

The full-pool measurement is
`runs/manual_verification/task-balancing-measure/run0001`, run
`cadqarun:341040f31319a497647e86e5d64699aec24861db53d0601e7d2dcc8156fb8270`.
It is a measurement run, not a release: P0 scope, a 500-task release target, a
500-task candidate target (`candidate_oversampling = 1`), 1,500 selected active
programs, 450 reserve programs, and 1,216 usable graphs. The measurement inputs
are the per-request `fill.attempt_budget = 20` and
`fill.search_budget = 20,000`, and a measurement-only scope-constants copy with
`max_cover_expansions = 50,000` (version 6, not committed). The run uses one
fill round and a 5,000,000-expansion total so the measurement ends in one
session.

| Step | Planned | Accepted | Accepted share |
|---:|---:|---:|---:|
| 1 | 29 | 9 | 8.4% |
| 2 | 59 | 22 | 20.6% |
| 3 | 177 | 44 | 41.1% |
| 4 | 147 | 18 | 16.8% |
| 5 | 88 | 14 | 13.1% |
| total | 500 | 107 | 100% |

The accepted cells are in the run's `03b` parts. Step 5 is produced only by
`edge` + `length` (7) and `edge` + `position` (7); step 4 is spread over `edge`,
`face`, and `vertex`. The remaining ledger counts are 78 / 122 / 558 / 658 /
333 by step. The largest remaining details at step 5 are 92 `cap_conflict` and
241 rows with no allocation detail; step 4 adds 42 `search_budget` and 149
`cap_conflict`.

This run fills 107 of 500 tasks. The small target, the per-dimension caps, and
the one-round 5M expansion budget dominate it, so it measures capability at
full pool size rather than a release-size projection. It is not evidence that
the release is short.

The dev sample `task-balancing-dev/run0002` measured 189 tasks: 10 / 28 / 58 /
64 / 29 by step, or 5.3% / 14.8% / 30.7% / 33.9% / 15.3%. Step 5 reached 15.3%
against the 17.6% normalized P0 share (15/85), so the step-5 target is
reachable in the dev sample; the old full-pool run's 2.6% step-5 share is the
state RB6 was written against.

RB7 was also exercised by the same run. After the fill rounds, `03c` recorded a
capacity deficit and requested one program. The supplemental delta promoted
reserve `src_ca214178a2a800fd` (family
`abc:00020477_7cca6039c4264c968692f42f`) instead of selecting a new program.
The `02c` re-entry reported `units_reused: 1216` and `units_recomputed: 1`, so
only the promoted program was graphed; the other 449 reserve rows were never
normalized or graphed. The loop stopped at `expansion_round = 1`.

The step-5 target decision is the owner's. The measured options are: keep the
15/85 step-5 share with no pool expansion (the dev sample supports it),
record a release-scale miss after a 10,000-task run, or expand the pool. This
plan records the numbers; it does not choose.

## P1 dev run — 2026-12-01

The first P1 dev sample is
`runs/manual_verification/p1-dev-pass-2026-12-01/runs/run0003` (skeleton checks;
the earlier `run0001` and `run0002` are the same inputs before the family fix
and before the skeleton export). It selected 118 programs and produced 194
candidate definitions, 189 selected tasks, and 24 failure rows in 8m24s on the
first pass; the warm skeleton pass took 4m46s.

The release step mix is 9 / 23 / 66 / 65 / 21 / 5 for steps 1–6. **No task at
step 7–10 was planned or constructed.** The support table supported 22 / 21 /
20 / 14 / 8 / 6 rows at steps 1–6 and zero at steps 7–10; every step-7 cell read
`no_valid_construction`, so `03a` wrote `max_task_reasoning_step_count = 6` and
normalized the step shares over 1–6, and the P1 tail never reached `03b`.

That reading is superseded for step 7 by `c4ed1a2`. The zero at step 7 was
partly a search defect: a request ended at the first candidate whose cover
search reached the expansion cap, and the candidates were tried in row order.
With the request sweeping its candidates cheapest-first, the derivation
supports steps 1–7 (22 / 21 / 20 / 15 / 12 / 8 / 6 rows) and marks every step-8
to step-10 row `unknown_budget` — undecided on the 20k cap, not proven absent.
`run0003` predates the fix, so its step mix is the pre-fix state, not the P1
ceiling.

This is not a search-cost regression. `03a` took 15–17 s including the ten-step
support derivation, `03b` took 10–31 s per pass, and the 03b question memo
reported 285 hits against 613 searches in the first pass. The dominant repeated
cost is outside `03`: the three `03c` slow-loop rounds re-enter `02b` for 3–9
promoted programs, and each re-entry costs 9–41 s, mostly worker startup. The
existing 02b/02c caches are reused (108 of 117 02b units in `run0002`, 105 of
105 in the warm pass, and 93 of 93 graphs in the warm pass).

A targeted diagnostic on `gusseted-lattice` edge/position raised the search
budget from 20k to 2M expansions for steps 7–10, in row order from the first
candidate. Every run consumed its whole budget and produced no definition, while
the cell has 64 facts available. Read as a statement about that cell in that
order, it says the first candidates are expensive; it is not a proof that no
chain exists, and the cheapest-first order produces the 6-clue chain at the
default cap. The order-bound reading is what made the ceiling look like a
vocabulary limit at 6.

A second probe ran three cells on the dev sample's largest graph
(`ce4c2291…`, 1,665 edges and 698 faces) at steps 5–7 with 20k and 200k
expansions, in row order. No step-6 or step-7 cell produced a definition; the
only success was edge-length step 5, from 4,008 expansions. A graph over four
times the size of the gusseted lattice does not make the chain appear in row
order either, which is the same order effect rather than a fixture limit. The
cause of an 8-step ceiling is still the clue contract as far as anyone can see:
a clue must be necessary, facts on one measurement nest and subsume each other,
and a relation chain stops after one hop because the set a clue matched never
becomes a reference. The cause is mainly positional: most facts fix one
coordinate, and a second threshold on the same axis is subsumed by the first, so
X, Y, and Z each buy about one clue. That bounds the axes near seven, which is
where the table stops; it is a hypothesis for 8–10, not a measurement. The
likely resolution is multi-step references, now `P1-W7` in the
[implementation plan](../21/dataset-implementation-plan.md#p1-work-list) — which
is a requirements contract. The work item is
[D1](#d1--multi-step-references); the diagnosis is in
[`a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#open-questions).

The run also exposed a family-isolation defect: `03a` re-assigned every family
from the recomputed capacity set on each plan revision, so seven families ended
up in two splits and `05` rejected the release. `49bf3b5` pins a family with
accepted tasks to its previous split and adds the assignment and revision
tests. `run0003` passes the family check.

A fresh dev sample cannot pass the **full** validation mode: `05` requires the
task review and residual ledgers, which only a review pass writes. `run0002`
stopped there; `run0003` used `release-checks-skeleton.yaml` so the row set
could be opened in the dataset browser. The dev sample doc says `05` runs its
normal path; it does not yet say which checks file a browsable dev sample uses.
The 8–10 support question is recorded in
[`a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#open-questions).

## P1 dev release skew — 2026-12-01

The optimization pass is closed on the owner's 2026-12-01 call. The caches, the
`03b` question memo, and the test-tier graph memo hold; the dev pass is 8m24s
cold and 4m46s warm. The full-run limit is not the cached stages. The run spent
18,952,587 expansions over three fill rounds and `budget_spent` is false, so the
stop was the round and eligible-program limits, not the expansion cap. At about
97,700 expansions per definition, a 10,000-task release at
`candidate_oversampling: 2` is 20,000 candidates and about 2.0 billion
expansions, roughly 100 times the dev spend: the cap, the rounds, and the
meaning demand have to scale together before a full pass.

The released mix is not the planned mix. The plan targets 500 tasks and `03b`
built 194; `03d` selected 189 of them, so the release inherits the candidate
pool's composition.

| Dimension | Plan (of 500) | Release (of 189) |
|---|---|---|
| target category edge | 211 (42.0%) | 101 (53.4%) |
| target category face | 94 (18.8%) | 30 (15.9%) |
| target category operation | 47 (9.4%) | 0 |
| target category vertex | 88 (17.6%) | 34 (18.0%) |
| answer meaning identity | 71 (14.2%) | 59 (31.2%) |
| answer meaning position | 82 (16.4%) | 51 (27.0%) |
| answer meaning length | 58 (11.6%) | 45 (23.8%) |
| clue comparison | 342 clues | 258 (49.8%) |
| clue centroid coordinate | not measured | 315 of 518 (60.8%) |

Every category and meaning is underfilled in absolute terms; face falls further
short than edge and operation does not appear at all, so the shares of what did
get built move toward edge, identity, position, and length. Edge is the largest
supplier, not a met category: 101 of its 211 target, and its share comes from
the cheap length and identity cells at steps 2–4, not from the expensive
position cells.

The dev release carries 77 programs, at most 5 tasks each and 2.5 on average.
That artifact predates the 2026-12-01 dev-share change: dev mode set
`release.tasks_min` to 500 but left `release.cad_model_max_share` at 1%, so
`program_task_cap` was 5. Dev mode now sets the share to 5%, or 25 tasks at the
500-task target, and records it in the manifest; a release keeps 1% (100 tasks
at 10,000). The fill scheduler still divides each cell's remaining demand by
its eligible program count, so every program takes about one task per cell; the
cap is a ceiling, not a sampling target. A re-run is needed to measure how far
the 25-task cap changes the sample.

The causes are recorded where the contract lives. The meaning-ceiling and
operation-facts causes below were fixed after this run (`a84f456`); the
target-category cap arithmetic and the `R-12` dispositions remain open:

- **Answer-meaning demand ceiling.** The meaning rows assigned 12 / 24 / 82 /
  60 / 29 / 14 tasks at steps 1–6, 330 of the 500 target. The per-meaning
  bounds — the 10% release cap and the half-target minimum — left 28–49% of each
  step with no meaning row. The cap denominator is now the split task target,
  not the step quota, so the meaning rows fill each step; the 330 is the
  pre-fix number.
- **Search budget and cell yield.** The run spent 94.8% of the reservation cap
  over three rounds but `budget_spent` is false; the stop was the round and
  eligible-program limit. The 18,952,587 total is not broken down by cell: the
  cost artifact holds only the last pass (about 660k), where edge spends 334k
  for 103 definitions (~3.2k each), face 184k for 30 (~6.1k), and vertex 142k
  for 34 (~4.2k). The probed high-step position and area cells do run to the
  20k cap without a definition, but their share of the run total is not
  recorded, so the pool is not evidence that one category was queued ahead of
  another. `03a` recorded 199 `no_eligible_program` misses; the pool was 194 of
  the 330 the pre-fix meaning rows demanded, so the per-split coverage floors
  and the identity clue floor dominate the shares at 38% of the planned size.
  This is supply and yield, not selection order.
- **Target-category cap arithmetic.** The 25% cap is applied to every step row
  with the split total as its denominator, so a split can reach six times the
  cap. The plan's own edge target is 42%. Recorded in
  [`unimplemented-fixes.md`](../../../docs/dataset/implementation/unimplemented-fixes.md).
- **Operation facts.** The operation cell had one usable fact per program and no
  definition in any plan version. `volume_change` is on the operation nodes, but
  one candidate without the measurement dropped it for the whole cell, leaving
  only provenance facts of extension 1. Fixed: a candidate without the
  measurement is now not selected by that fact, and the cell keeps the
  measurement for the other candidates.
- **Policy coverage.** `R-12` is P1, but the three share rows in
  `release-checks.yaml` are `deferred`, and the policy has no dimension over the
  clue's measurement. The centroid share is invisible to every row. The
  measurement dimension is `03a/b-balance.md` Q1; enabling the `R-12` rows is
  the owner's call.
- **Selection scope.** `03d` keeps P0 values whatever the requested scope. This
  is inert while `SupportVocabulary` ignores its scope argument, but it is the
  wrong rule for a P1 release.

The work items are the two `unimplemented-fixes` entries (cap arithmetic,
operation facts), the two owner decisions (`R-12` enforcement and the
measurement dimension), and budget sizing before the first full run.

## P1 dev release — 2026-12-01

The 2026-12-01 numbers above predate the meaning-ceiling, operation-facts, and
budget fixes. The sample below is the current dev release number.

`runs/manual_verification/p1-dev-pass-2026-12-01e/runs/run0001` runs the same
inputs, seeds, and selection as `p1-dev-pass-2026-12-01b`, on branch
`task-balancing` at the fair-trim fix. It builds 339 definitions, selects 337,
runs 6m25s, and spends 1,463,095 expansions of a derived 50M total over 1,107
attempts and four plan revisions.

| Step count | Plan (of 500) | Release share | Plan share |
|---|---|---|---|
| 1 | 26 | 3.8% | 5.2% |
| 2 | 52 | 10.9% | 10.4% |
| 3 | 155 | 29.8% | 31.3% |
| 4 | 131 | 28.6% | 26.0% |
| 5 | 79 | 18.3% | 15.6% |
| 6 | 36 | 7.4% | 7.3% |
| 7 | 21 | 1.2% | 4.2% |

At least three steps is 85.8% of the release, above the 80% floor. The largest
drift is step 7 at 3.0pp, so a `05` run would fail `share_tolerance` (1pp) on
the step rows, as `UF-3` predicts.

`05` reached the P1 path for the first time on 2026-12-01: `04` renders in
349 ms and `05` itself runs in under a second on the resumed run. It stops at
the review gate, which under `full` mode needs the dataset browser's task
review ledger and the residual sample ledger; each is a human-review artifact,
so no release row was evaluated. That is `dev-sample` Q1 in
[`open-questions.md`](../../../docs/dataset/implementation/open-questions.md).
The external-benchmark requirement that had blocked every P1 run from reaching
`05` was removed the same day (`DS-ADR-19` amended); the one `extractor_gap`
absence in this pool (`02b`, `missing_state`) was accepted by the owner in
`accepted-absences.json` beside the run.

The category mix moved toward the plan but three cells still build nothing:

| Dimension value | Plan | Release |
|---|---|---|
| target category edge | 144 | 109 (32.3%) |
| target category face | 125 | 107 (31.8%) |
| target category vertex | 99 | 63 (18.7%) |
| target category region | 74 | 49 (14.5%) |
| target category operation | 46 | 0 |
| answer meaning position | 150 | 114 (33.8%) |
| answer meaning area | 89 | 73 (21.7%) |
| answer meaning length | 86 | 63 (18.7%) |
| answer meaning identity | 68 | 53 (15.7%) |
| answer meaning material_change | 33 | 0 |
| answer meaning topology_change | 36 | 0 |
| answer meaning extent | 5 | 0 |
| answer meaning membership | 5 | 0 |

The release ends with 206 accepted misses, all `no_eligible_program`, which is
125 of the 502 planned targets that produced nothing. Every program's census
lists `operation` in `target_categories`, so the blanket reason hides whether
those rows had an eligible program and no cover. The controller now records the
miss per row by the row's own class
([`03c` Q1](../../../docs/dataset/implementation/pipeline/03-task-generation/03c-resolve-deficits.md#q1--does-an-empty-program-delta-miss-every-remaining-row)),
so a capacity-limited row is `no_spare_capacity` in the next release; this
sample predates that reading and cannot be re-read.

## Fill totals and the reservation regression — 2026-12-01

The run totals are derived from the candidate task target (`RB13`). The first
attempt at a hard bound reserved `attempt_budget × search_budget` per request,
which is 400k against a measured ~3k per attempt; the batch closed after about
125 requests and the same policy built 83 definitions cold and 115 warm, against
304 under the old admission. The fair-trim fix (`8e1077b`) covers the batch
instead: 339 definitions at 1.46M expansions, so the cap is not binding at dev
scale and the estimate (100,000 per candidate task) is about twenty times the
measured spend per task. The exact numbers are in `RB13`.

Two dev-loop follow-ups are open, neither a branch blocker:

- `DevSampleProgramCount` is a Go constant in `mode.go`, so changing the 100
  program slice is a rebuild, not a config edit. A dev sizing measurement wants
  it beside the other dev values.
- The 100,000-expansion estimate is provisional: the dev sample spends about
  4,300 per candidate task and never reaches the cap, so only a release-scale
  run validates it. Sizing a release from the dev number would understate the
  cost of a pool that keeps its options open.

## R-12 enforcement — 2026-12-01

The three R-12 release rows are no longer `deferred`:
`answer_meaning_share_range`, `target_category_share_cap`, and
`clue_type_share_cap` are `enforced` in
`release-checks.yaml`; the dev checks file keeps them `reported`. The plan-side
half is the split budget in
[`c-quota-allocation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md#coverage-bounds-and-plan-caps):
the target category, answer format, and answer meaning caps are one budget per
split across the step rows, so the plan no longer plans 39% coordinate against a
25% cap or 30% position against a 10% cap. `TestSplitCapIsOneBudgetPerSplit`
pins the target-category case and the answer-meaning conflict.

The arithmetic on the current support projection is why the rows need `P1-W6`
and `P1-W7`, not a bound change:

- **Clue type.** `R-12` caps a clue type at 25% of the clues. The P0 vocabulary
  has three clue types (property, relation, comparison), and three values
  cannot each stay at or below 25% of a partition: `3 x 25% < 100%`. The row is
  `infeasible` today, not a miss. `P1-W6` adds aggregation and provenance, so
  the P1 vocabulary has five types and `5 x 25% = 125%`; the cap becomes
  feasible.
- **Answer meaning.** Each meaning is 1-10% of tasks. On the 2026-12-01b
  projection the train split's steps 4 and 5 take 146 tasks among four meanings
  (area, identity, length, position), and four meanings at 10% of 350 cover only
  140: those steps alone cannot be filled inside the cap. Steps 6 and 7 support
  only position, so position is at least 41 tasks of 350 (11.7%) before any
  other step. `P1-W6` adds the P1 meanings (rank and CadQuery workplane state,
  with their formats), and `P1-W7` makes 8-10 constructible, so both sets widen.
  Until then the row is a miss on the built release, not an infeasible bound.
- **Target category** is feasible on the current projection: the step-5 to
  step-7 sets are edge/face/vertex, edge/face, and edge, and the 25% budget is
  enough. The plan now caps edge at 87 of the train split's 350 (25%) and moves
  the removed units into operation, region, and vertex. The 2026-12-01e release
  was built from the old plan (144 edge, 39% coordinate, 150 position), so it
  still misses; the next run measures the corrected plan.

The corrected plan's dev run is
`runs/manual_verification/uf3-r12-2026-12-01`. On the same inputs and seeds as
`p1-dev-pass-2026-12-01e` the plan caps every target category and answer format
at 87 of the train split's 350 (24.9%); answer meaning still records 10
`cap_conflict` rows for the feasibility reason above. The build then falls from
339 to 268 definitions and the selection from 337 to 266, and the release is
34.6% edge, 31.2% face, 30.5% coordinate, and 30.5% position. Step 3 falls to
16.2% of the release against the 31.3% plan and step 4 rises to 35.0%.

That regression is the dev sample's construction, not the cap arithmetic: a dev
sample sets candidate oversampling to 1, so the cap binds the candidate pool and
the release at the same count, and the units moved off edge land in operation,
region, and vertex cells the current vocabulary builds little of. A release uses
`candidate_oversampling: 2`, so the pool keeps the productive cells while the
release selects against the cap. The supply for the other cells is what `P1-W6`
(the P1 categories, meanings, clue types, and formats) and `P1-W7` (the
multi-step reference that makes 8-10 constructible) add.
