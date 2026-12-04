# 03b/d fill scheduler — bounded rounds

> Authoritative:
> `../../../03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md`
> Models: `../../models/03-task-generation.md`

## Fill round

READ:

- `TaskQuotaPlan` → release and candidate targets
- `TargetLedger` → candidate remaining counts, decisions
- the measured `ProgramCapabilityProfile` Parquet table → measured maximum
  step, probe success rate, expected attempts
- `fill` policy → `max_rounds`, `batch_size`, `max_total_attempts`,
  `max_total_expansions`, `attempt_budget`, `search_budget`,
  `exploration_budget`
- `max_task_reasoning_step_count` → the highest step in the policy's planned
  set (5 for P0, 10 for P1, 15 or 20 when configured); 7–9 are release- and
  evaluation-critical
- `CadGraph` parts from `02c`

TRANSFORM:

- before the first round, compare the plan content hash (the plan without its
  version) with the ledger's; when it matches and `fill_complete` is true,
  report the accepted task IDs and construct nothing — a version-only replan is
  a no-op, a changed plan runs
- for each fill round, score the current deficits and build one batch by
  repeatedly taking the best request and reserving it:
  - score one candidate per `(program, cell, step)` carrying the plan rows it
    would fill with a positive candidate deficit; a row with a settled ruling
    (`accepted_miss` or `no_request`) at the same or a higher remaining count
    under the same supply identity is not scheduled again. The supply identity
    is the program SHA set, the graph identities, the measured capability
    evidence (maximum, probe status, completion status), the constructor
    version, and the support-table hash, never the accepted or attempt counts;
    a changed identity drops the settled construction and capacity rulings,
    while demand-side rulings stay (`TG-31`)
  - a construction underfill with no retryable stop detail is `unknown`, not a
    settled `no_request`, and is scored in the next round
  - skip a cell whose split step target is met; the scheduler tracks
    `candidate_step_remaining[split][step]`, not only the split total (`TG-34`)
  - skip a step more than `fill.exploration_budget` above the measured maximum
    only when the capability profile row's completion status is a complete
    `no_cover`; a `search_budget` or `attempt_gate` cell is `unknown` and stays
    eligible for a larger per-request budget (`TG-36`); a cell with no measured
    profile this round uses its census bound, and the prior
    `probe_success_rate = 0.5` and `expected_attempts = 1`
  - skip a program at its 1% task cap or a split at its target
  - rank with the shared deficit-fill core
    (`../../../03-task-generation/algorithm/deficit-fill.md`): tier, then
    `normalized_deficit / (1 + share_penalty) - soft_penalty`, then the
    consumer tie-breaks; `03b` uses `candidate_target_count` as the target,
    named rows as credit, no soft rows before construction, and accepted plus
    reserved per program for the penalty
  - then `probe_success_rate` descending, `expected_attempts` ascending, and
    `sha256(plan_seed || program_sha256 || quota_dimension || dimension_value ||
    step)` ascending
  - take at most `max(1, ceil(batch_size / active_programs))` requests per
    program
- build one request's candidates in ascending order of the number of facts true
  of them, then row order; a candidate with fewer facts than the smallest clue
  count the step target admits is
  rejected without a search
- a candidate whose search reaches `max_cover_expansions` is unresolved and the
  request continues with the next candidate inside its attempt budget; record
  `search_budget` only when the request ends with an unmet quota and at least
  one candidate unresolved, and `no_cover` only when every candidate was
  resolved
- derive a zero `max_total_attempts` or `max_total_expansions` from the
  candidate task target times `fill.attempts_per_candidate_task` or
  `fill.expansions_per_candidate_task`; a positive total overrides
- trim the batch's whole allocated attempt budget to
  `min(max_total_attempts − attempts_spent, (max_total_expansions −
  expansions_spent) ÷ search_budget)`, as a water-fill that gives every request
  its first attempt before any request keeps a second, so the run total is a
  hard bound and a trimmed batch covers every cell it can
  - `desired_count = min(cell unreserved remaining, ceil(cell remaining /
    eligible programs))`, bounded by the program's remaining 1% cap; `eligible
    programs` are the programs with a census or profile for the cell, below
    their 1% cap, and in a split whose task target is not met; reserve it
    against the cell and the program before the next pick
  - skip a request whose count would take its split, step, target category,
    answer meaning, or answer format above `candidate_maximum`; clue rows are
    observed after construction and never reject a definition
  - every request gets its floor (`fill.attempt_budget`, raised to the
    decision's `count` when the ledger carries a `raise_request_attempts`
    decision for the target) before any request gets extra; the extra is
    offered in rank order up to the cell ceiling
    `max(F_i, ceil(C * fill.cell_attempt_share))`, and when the floors exceed
    the ceiling the rank decides the last floors and a defunded request records
    `attempt_gate` with no attempt; the per-program spend is persisted in the
    ledger's `program_attempts` (zero ceiling is unlimited)
  - `search_budget = fill.search_budget`
  - a question already answered in the search memo (`definition`, `rejected`,
    `proven_none`, `unknown`) is not searched again; `quota` and the request
    budgets are not part of the question key. A memo hit skips the search, not
    the part decode, and returns the target-step definition, not a shorter
    first-cover harvest
  - skip a question the census bound, the candidate count, or the fact
    vocabulary already rules out; the cell-level filters record
    `quota_target_unassigned`, the clue-bound and fact-count filters record
    `no_cover`, and a filtered question is `rejected`, not `proven_none`; the
    skip spends no attempt
  - a first cover below the target is a dead end for the target; emit it at its
    own step only up to the smallest remaining category, answer meaning, and
    answer format count, capped by the program's remaining task capacity; the
    pass keeps one harvest-accepted counter per program, so two requests cannot
    sum above that capacity; never reduce the target row; a full sub-slice
    produces no extra search
  - the target request's reserved effort is not spent on a first-cover harvest
  - split a program's count over its supported meanings by unreserved meaning
    deficit, with `AnswerMeaning` order as the tie-break: one unit per meaning
    first, then the remaining deficit by largest remainder; a meaning row caps
    its share at its remaining count and `candidate_maximum`; the request uses
    the meaning's native format
    (`b-answer-semantics.md#answer-step-and-answer-format`; `TG-39`)
  - group the batch by `02c` part; decode each part once and keep decoded parts
    live within half of available memory (eight times their Parquet bytes), with
    `--jobs` programs constructing in total across them
- on an accepted definition:
  - decrement `remaining` on every target it fills
  - decrement the split's `candidate_step_remaining` for the accepted step
  - update the program capability profile: measured maximum step, attempt count,
    accepted count, probe success rate, expected attempts, and the cell's
    completion status and last stop
- on a rejection: increment attempt and rejection counts; do not decrement a
  target
- stop on candidate target satisfied, the run total (persisted across
  re-entries) spent, no positive request, or `max_rounds`

WRITE:

- candidate `TaskDefinition` rows
- the updated `TargetLedger`, including the stop detail (`attempt_gate`,
  `search_budget`, `answer_candidates_exhausted`, `no_cover`,
  `rejected_<check>`)
- the measured `ProgramCapabilityProfile` Parquet table; it is a separate part,
  not a ledger row

## Rules

- The budget is per request, not per family and step; the run totals bound the
  whole fill.
- The per-program accepted and reserved counts live in the capability profile
  table, not in the target ledger; the ledger stays one row per quota target.
- The scheduler ranks by the normalized deficit and the share penalty, not by
  the number of supporting programs; scarcity is not a separate sort key
  (`TG-25`).
- Raising `max_cover_expansions` changes `constructor_version`; it is not a
  cheap retry.
- The scheduler is deterministic: stable hashes, fixed seeds, count budgets, no
  wall-clock.
- The scheduler and the ledger are step-count agnostic; the plan's
  `max_task_reasoning_step_count` bounds a run, and a step above it is never
  scheduled. The contract test asserts steps 6–10 and 20, not a release; 7–9
  are release- and evaluation-critical once the support table and gate carry
  those tiers, and step 10 is optional.
- A settled ruling is scoped to a supply identity, not to a remaining count
  alone; a promoted program or a new support table is a reason to score the row
  again (`TG-31`).
- The task reasoning step quota is a fill dimension beside the split total; the
  two are not interchangeable (`TG-34`).
- A measured maximum is a hard ceiling only after a complete `no_cover`; a
  budget cut is `unknown` and does not remove the cell (`TG-36`).
- A warm run continues from the remaining ledger; it does not replay the cold
  batches.
- The scheduler fills candidate targets; `03d` selects the release.
