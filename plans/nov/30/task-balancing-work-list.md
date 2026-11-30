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
| `generator/config/balance.yaml` | RB5, RB6, RB8, RB10 | RB6 and RB8 add keys |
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

**State:** proposed. The 2026-11-30 branch implementation was forward-reverted
on 2026-11-30; the code starts from `main`. **Depends on:** none.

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

**State:** proposed. The 2026-11-30 branch implementation was forward-reverted
on 2026-11-30; the code starts from `main`. The 6-10 measurement run stays RB6.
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

**State:** proposed. The earlier target ledger, split/step-share
normalisation, and first fill pass were forward-reverted on 2026-11-30; the
code starts from `main`. The slice includes the candidate and release target
levels, the ranked request list (tier, normalized deficit, probe rate, share
penalty, fairness bound, cell watermark), meaning allocation, the round loop,
`preferred_clue_types`, the `TG-24` reassignment, and the RB1/RB2 invariant
tests. Release-check parity is RB12.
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

**State:** proposed. **Depends on:** RB4, RB5. The 6–10 assertion is a
scheduler and ledger test, so it needs RB5's ledger.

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

**State:** proposed. **Depends on:** RB6, RB5. The candidate task target it
compares against is RB5's `release.tasks_min * candidate_oversampling`.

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

**State:** proposed. The earlier provisional `03d` was forward-reverted on
2026-11-30; the code starts from `main`. The slice consumes the candidate and
release target levels RB5 builds, and adds the shared deficit-fill rank, the
coverage, balance, and volume passes, the bounded repair, the shared
release-check evaluator with the `infeasible` and `known_miss` records, the
release-check set, and one definition per prompt identity. The parity test stays
RB12. **Depends on:** RB5.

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

**State:** proposed. **Depends on:** RB5, RB8.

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

**State:** proposed. **Depends on:** RB5, RB8.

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

**State:** proposed. **Depends on:** RB9, RB10.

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

**State:** proposed. **Depends on:** RB5, RB8.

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
| `generator/config/balance.yaml` | New capacity, candidate oversampling, step-range, scheduler, per-request attempt/search budget, and `release.repair_swaps` keys; one even step-share mapping with the P0 fallback retired; the dev policy is a separate file with the same schema. |
| `generator/config/release-checks.yaml` | The `candidate_maximum` and `release_maximum` split; normalize the step-share target over the release scope; the `infeasible` and `known_misses` path the selection shares. A new `release-checks-dev.yaml` carries the dev thresholds and the release-only `not_applicable` rows. |
| `05-validate-and-export-release/release-checks.md` | The ledger-to-check mapping; normalize the step-share target over the in-scope steps; the selection enforces the same rows; the extraction capability exception. |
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
| Q6 | `candidate_oversampling = 2` is a policy value, not a constant. | [`generator/config/balance.yaml`](../../../generator/config/balance.yaml), [`03a/b-balance.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md) |
| Q7 | Release selection is `03d`, the final `03` sub-step before `04`; the `03d` mirrors are required. | [`TG-21`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md), [`03d-select-release-tasks.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03d-select-release-tasks.md) |
| Q8 | The dev sample is 500 tasks from the first 100 programs of the stable hash slice (the pool below 100, at least 50) with no candidate oversampling. | [`devtools/dev-sample.md`](../../../docs/dataset/implementation/devtools/dev-sample.md) |
| Q9 | Assert the scheduler and ledger at 6–10 in this work batch; a real 6–10 release run stays a declared P1 preview. | `RB6` in this file |
| Q10 | The custom dev policy is a YAML file with the same schema and loader as `balance.yaml`; it has no separate CLI target-override language. | [`devtools/dev-sample.md`](../../../docs/dataset/implementation/devtools/dev-sample.md) |
| Q11 | Keep the current `run_id` anchoring; a dev top-up stays in the same run as a new plan revision. The meaning of `run_id` across separate parts stays a known structural issue. | [`run-contract.md` §9.1.1](../../../docs/dataset/implementation/run-contract.md#911-dev-sample-mode-and-top-up) |
| Q12 | Steps 1–5 use 5 / 10 / 30 / 25 / 15, normalized over the in-scope steps; the separate P0 fallback mapping is retired. | [`planning-math.md`](../../../docs/dataset/implementation/planning-math.md), [`03a/c-quota-allocation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md) |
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
