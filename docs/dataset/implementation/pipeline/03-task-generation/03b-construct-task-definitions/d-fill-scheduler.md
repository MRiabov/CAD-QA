# Fill scheduler

**Parent:** [`README.md`](README.md).

**Purpose:** choose the next construction work from the target ledger and the
measured capability profiles, run it in bounded fill rounds, and update the
ledger after each batch.

The scheduler is the fill loop. It is not a DAG and it is not a separate
pipeline stage: it lives in `03b`, or in a small package that `03b` calls
(`TG-20`).

## Input / output

- Input: the `TaskQuotaPlan` target rows, the live `TargetLedger`, the measured
  per-program capability profiles, the `CadGraph` parts, and the `fill` policy.
- Output: construction requests, accepted `TaskDefinition` rows, updated
  `TargetLedger` counts and decisions, the updated per-program capability
  profile table, and the failure rows.

The scheduler fills the candidate target. The ledger's `remaining` is
`candidate_target_count - accepted`; the release remaining is derived by `03d`.

The scheduler fills candidate targets. It does not enforce the release contract;
`03d` select release tasks does that.

## Round

A round scores the current deficits, builds one bounded batch by repeatedly
taking the best request and reserving it, constructs that batch grouped by `02c`
part, and re-scores. Reservation is part of the scoring: a program's rank falls
as the batch assigns it work, so the first programs scored cannot take a whole
common cell before the later programs are considered.

```text
for fill_round in 1..fill.max_rounds:
    deficits = target_ledger.remaining_candidate()
    candidates = score(deficits, capability_profiles, pool)
    batch = []
    while len(batch) < fill.batch_size and candidates:
        request = best(candidates)
        count = desired_count(request)       # from the current unreserved remaining
        if count <= 0 or would_exceed_candidate_maximum(request, count):
            remove request from candidates
            continue
        batch.append(request.with_count(count))
        reserve(request, count)              # cell remaining -= count; program reserved += count
        rescore(request.program, candidates)
    for part in group_by_02c_part(batch):
        decode the part once
        for request in part:
            construct with request.attempt_budget and request.search_budget
        for each accepted definition:
            target_ledger.accept(definition)
            program capability profile.update(definition, attempt_count)
    persist accepted definitions, target ledger, capability profiles
    if target_ledger.satisfied or total_budget_spent or no_positive_request:
        break
```

`score` produces one candidate per program, cell, and task reasoning step
count, carrying the plan target rows the request would fill. A program with no
measured capability profile for a cell uses its census bound and the prior
values `probe_success_rate = 0.5` and `expected_attempts = 1` for that round.
The pass writes the program capability profile after construction, so the next
round uses the measured values.

`fill.exploration_budget` applies only when a measured capability profile
exists: a step above `measured_max_task_reasoning_step_count` is allowed up to
`measured_max_task_reasoning_step_count + fill.exploration_budget`. With no
capability profile, the upper bound is
`min(census_max_task_reasoning_step_count, max_task_reasoning_step_count)`.

## Request shape

```text
request = {
  program, split,
  target_category, answer_meaning, answer_format,
  task_reasoning_step_count,
  preferred_clue_types,     // optional soft hint
  desired_count,
  attempt_budget,           // construction attempts for this request
  search_budget             // max cover-search expansions for this request
}
```

`desired_count` is the smaller of the cell's unreserved remaining count and
`ceil(cell remaining / eligible programs)`, bounded by the program's remaining
1% cap; `eligible programs` is defined in
[Ranking and fairness](#ranking-and-fairness). The batch reserves that count
against the cell as it builds, so a later request sees the reduced remaining
count.

`preferred_clue_types` is a soft hint, not a guarantee. Clue type and clue
reduction form are outputs; selection balances the observed counts.

## Meaning allocation

A program's cell count is not one meaning's request. The scheduler lists the
meanings the program can construct for the target category and step — census
support for the meaning, a native answer format, and a measured maximum at or
above the step (or the census bound when no capability profile exists) — and
allocates the count over them in the enum order of `AnswerMeaning`:

1. one unit per supported meaning, in that order, until the count is exhausted;
2. the remainder by the unreserved meaning deficit, using largest remainder with
   the same order as the tie-break;
3. a meaning row caps its allocation at its remaining count and its
   `candidate_maximum`. When the ledger has no meaning row, the category
   remaining is the only limit and the meanings share the count.

The native answer format of a meaning is the one in
[`b-answer-semantics.md#answer-step-and-answer-format`](b-answer-semantics.md#answer-step-and-answer-format);
a meaning whose native format is unsupported is not in the list. The request
names that format.

The allocation is deterministic and never exceeds the cell's count, the
program's 1% cap, or the cell's reserved watermark. Coverage here is a
construction heuristic: it keeps every meaning reachable, and the release still
balances the observed counts at selection (`03d`).

## Ranking and fairness

The rank is the shared deficit-fill rank
([`algorithm/deficit-fill.md`](../algorithm/deficit-fill.md)): tier, then score,
then the consumer's tie-breaks, then the stable hash. `03b` supplies:

- `target` is `candidate_target_count`; `remaining` is the candidate remaining;
- the credit is the request's named rows (split, step, target category, answer
  meaning, and answer format); clue rows are outputs and do not set the tier or
  the credit;
- there are no soft rows before construction; `candidate_maximum` is the hard
  admission rule;
- `accepted_from_program` is the sum of the program's `accepted_count` over the
  capability profile rows, and `reserved_from_program` is the count the current
  batch has reserved for it; `average_accepted_per_program` is the total
  accepted divided by `max(1, active programs in the pool)`;
- the tie-breaks are `probe_success_rate` descending, `expected_attempts`
  ascending, and `sha256(plan_seed || program_sha256 || quota_dimension ||
  dimension_value || step)` ascending.

A program's score falls as the batch assigns it work. `share_penalty` is a score
weight, not a cap; the only hard per-program cap is the 1% cap
(`release.cad_model_max_share`). The hash is a deterministic tie-break, not a
fairness mechanism.

A batch takes at most
`max(1, ceil(fill.batch_size / active_programs))` requests per program. A rare
cell has few eligible programs, so those programs get a larger `desired_count`;
a common cell spreads across many programs. `eligible programs` are the
programs with a census or measured profile for the cell, below their own 1% cap,
and in a split whose task target is not met. `desired_count` is the smaller of
the cell's unreserved remaining count and
`ceil(cell remaining / eligible programs)`, bounded by the program's remaining
1% cap. The batch reserves that count as it builds, so a later request sees the
reduced remaining count.

A request is skipped when its count would take any of its split, step, target
category, answer meaning, or answer format values above that value's
`candidate_maximum`. Clue rows are observed after construction; they are
recorded on the accepted definition and never reject it. `03d` balances the
observed clue mix at selection.

## Budgets and stop details

The construction attempt budget is per request, not one shared program pool
consumed in step order. The run carries `fill.max_total_attempts` and
`fill.max_total_expansions`; `total_budget_spent` is true when either is
reached.

A request's attempt budget starts at `fill.attempt_budget`. When the target
ledger carries a `raise_request_attempts` decision for that target
(`03c` resolve deficits), the request uses the decision's `count` instead when
it is higher. The hint is read from the decision, never from a plan family
budget (`TG-23`, `TG-24`).

The cover-search expansion cap is a separate budget. A request that hits it
records `search_budget`. Raising `max_cover_expansions` is a
`scope-constants` change and a `constructor_version` change; it invalidates
definitions and is an owner or policy action, not a cheap `03c` retry.

Distinct stop details, not one `construction_budget`:

- `attempt_gate` — the request's construction attempt budget was zero or closed;
- `search_budget` — the cover-search expansion cap was hit;
- `answer_candidates_exhausted` — all answer candidates were tried;
- `no_cover` — the search proved no chain at that length;
- `rejected_<check>` — a validity rule rejected the definition.

The distinction is what lets `03c` know whether to raise an attempt budget,
raise a search cap, move the target to another program, or accept the miss.

## Ledger update

An accepted definition decrements the `remaining` count of every target it
fills: its split, task reasoning step count, target category, answer meaning,
answer format, clue types, and clue reduction forms. A rejected attempt
increments the rejection count and the attempt count; it does not decrement a
target.

The per-program capability profile records
`measured_max_task_reasoning_step_count`, `attempt_count`, `accepted_count`,
`probe_success_rate`, and `expected_attempts`. It is the home of the
per-program accepted counts `share_penalty` reads; the target ledger stays one
row per quota target. The capability profile identity is the row's key columns:
`program_sha256`, `graph_identity_sha256`, `constructor_version`,
`target_category`, and `answer_meaning`. Policy, seed, target, split, and family
are not identity (`DS-ADR-07`).

## Part residency

`fill.batch_size` is a count, not wall-clock. The batch is grouped by `02c`
part: scoring is global, construction is per part, and one part is decoded at a
time (`TG-16`). A full sweep decodes each part once; the decode cost is
`parts × sweeps`, not `requests × parts`.

## Determinism and resume

The scheduler is deterministic: the rank fixes the order, the stable hash is
the final tie-break, seeds and count budgets are fixed, and there is no
wall-clock. The same initial state and seed produce the same
batches.

Cold-run determinism and warm-run continuation are different claims. A warm run
starts from the final capability profiles and the accepted set, so it continues
from the remaining deficits; it does not replay the cold batches. The cache
identity is the accepted set, the remaining ledger, the capability profile
identity, and the request set.

## Not here

Quota allocation (`03a`), deficit classification and pool expansion (`03c`), and
release selection (`03d`).
