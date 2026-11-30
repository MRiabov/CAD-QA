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
- `max_task_reasoning_step_count` → the run's implementation-scope step cap: 5
  for P0, up to 10 for a declared P1 preview
- `CadGraph` parts from `02c`

TRANSFORM:

- for each fill round, score the current deficits and build one batch by
  repeatedly taking the best request and reserving it:
  - score one candidate per `(program, cell, step)` carrying the plan rows it
    would fill with a positive candidate deficit
  - skip a step more than `fill.exploration_budget` above the measured maximum
    when a capability profile row exists; a cell with no measured profile this
    round uses its census bound, and the prior `probe_success_rate = 0.5` and
    `expected_attempts = 1`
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
  - `desired_count = min(cell unreserved remaining, ceil(cell remaining /
    eligible programs))`, bounded by the program's remaining 1% cap; `eligible
    programs` are the programs with a census or profile for the cell, below
    their 1% cap, and in a split whose task target is not met; reserve it
    against the cell and the program before the next pick
  - skip a request whose count would take its split, step, target category,
    answer meaning, or answer format above `candidate_maximum`; clue rows are
    observed after construction and never reject a definition
  - `attempt_budget = fill.attempt_budget`, raised to the decision's `count`
    when the ledger carries a `raise_request_attempts` decision for the target
    (`TG-23`, `TG-24`)
  - `search_budget = fill.search_budget`
  - split a program's count over its supported meanings in `AnswerMeaning`
    order: one unit per meaning first, then the unreserved meaning deficit by
    largest remainder; a meaning row caps its share at its remaining count and
    `candidate_maximum`; the request uses the meaning's native format
    (`b-answer-semantics.md#answer-step-and-answer-format`)
  - group the batch by `02c` part; decode one part at a time
- on an accepted definition:
  - decrement `remaining` on every target it fills
  - update the program capability profile: measured maximum step, attempt count,
    accepted count, probe success rate, expected attempts
- on a rejection: increment attempt and rejection counts; do not decrement a
  target
- stop on candidate target satisfied, run total spent, no positive request, or
  `max_rounds`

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
- A warm run continues from the remaining ledger; it does not replay the cold
  batches.
- The scheduler fills candidate targets; `03d` selects the release.
