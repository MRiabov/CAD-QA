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
    allocate_program_ceilings(batch)         # rank water-fill; sets request.attempt_budget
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

`score` produces one candidate per program, cell, and task reasoning step count,
carrying the plan target rows the request would fill. A row is not scored only
while its remaining count is at or below a ruling recorded for the same
**supply identity**. The supply identity is the program SHA set, the graph
identities, the measured capability evidence (maximum, probe status, completion
status), the constructor version, and the support-table hash. It does not
include the accepted or attempt counts: construction yield is not supply, or a
pass that only builds more tasks would reopen every settled ruling. A resume or
a plan revision that keeps the same target and the same supply must not retry a
settled deficit. A row whose remaining count grew — a top-up, a revised target,
or a deleted definition part — is scored again. When the supply identity
changes, every settled `no_request` and `accepted_miss` ruling for a
construction or capacity row is dropped; demand-side `plan_conflict` and
structural rulings stay. A construction underfill with no retryable stop detail
is `unknown`, not a settled `no_request`, and is scored in the next round
(`TG-31`). A program with no measured capability profile for a cell uses its
census bound and the prior values `probe_success_rate = 0.5` and
`expected_attempts = 1` for that round. The pass writes the program capability
profile after construction, so the next round uses the measured values.

The split task reasoning step quota is a fill dimension, not only a split total.
The scheduler tracks `candidate_step_remaining[split][step]` from
`candidate_step_quotas`, decrements it on acceptance, and does not score a cell
whose split step target is met. An easy high step therefore cannot crowd out an
underfilled lower step before selection (`TG-34`). The split total is the sum of
its step rows.

`fill.exploration_budget` authorizes a probe, not a target above the measured
maximum. The scheduler probes `probe_step = measured_max + 1` up to the budget,
and schedules a target at that step only after `probe_status = measured`
([`a-construction.md#bounded-maximum-step-probe`](a-construction.md#bounded-maximum-step-probe)).
With no capability profile, the upper bound is
`min(census_max_task_reasoning_step_count, max_task_reasoning_step_count)` and
the first attempt is a normal request.

## Request shape

```text
request = {
  program, split,
  target_category, answer_meaning, answer_format,
  task_reasoning_step_count,
  preferred_clue_types,     // optional soft hint
  preferred_operations,     // optional soft hint, ranked by the operation rows
  desired_count,
  attempt_budget,           // construction attempts for this request
  search_budget,            // max cover-search expansions for this request
  probe_step                // optional bounded measurement; writes no definition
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

`preferred_operations` is the operation soft hint. It lists the step's
operation rows with a positive remaining count, highest normalized deficit
first (`remaining / max(1, candidate_target)`), and omits a filled operation, so
the cover search stops promoting it. Ties follow `fill.operation_preference`
(the declared order), then the vocabulary order. A fact whose clue operation
([`glossary.md`](../../../../../glossary.md#clue-operation)) appears earlier in
the list is tried before one whose operation is later or absent; within one
operation the broad-to-narrow extension order and the stable hash still decide.
The request carries no target and writes no ledger row: the operation row in the
plan is the target, and the ledger is its live remaining count. The mechanism,
the pilot that preceded it, and the deferred rewrite are in
[`plans/dec/02/operation-balance-final.md`](../../../../../../plans/dec/02/operation-balance-final.md).

## Meaning allocation

A program's cell count is not one meaning's request. The scheduler lists the
meanings the program can construct for the target category and step — census
support for the meaning, a native answer format, and a measured maximum at or
above the step (or the census bound when no capability profile exists) — and
allocates the count over them in descending unreserved meaning deficit, with
`AnswerMeaning` enum order as the tie-break:

1. one unit per supported meaning, largest deficit first, until the count is
   exhausted;
2. the remainder by the unreserved meaning deficit, using largest remainder with
   the same order as the tie-break;
3. a meaning row caps its allocation at its remaining count and its
   `candidate_maximum`. When the ledger has no meaning row, the category
   remaining is the only limit and the meanings share the count.

The deficit order reads the same live remaining count as the rank. It keeps a
meaning with a large remaining row from being starved by an earlier enum value
whose row is already filled (`TG-39`).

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

### Per-program effort allocation

The run owns one attempt ceiling per program per plan revision,
`C = fill.program_attempt_ceiling`; zero is unlimited. The ceiling is one
counter per program, not a per-request budget and not consumed in step order.
`03b` persists the actual attempts in the target ledger's `program_attempts`
map, keyed by `program_sha256`, so a later pass sees
`R = C - spent(program)`. `03a` initializes the map empty, so a new plan
revision starts a fresh ceiling; a `03b` re-entry within the same plan
preserves the spend, and a forced recompute resets it. The run total
`fill.max_total_attempts` still bounds the whole run across plan revisions.
`03c` preserves `program_attempts` when it writes its decisions; only `03a`
resets it for a new plan revision.

The scheduler builds a batch in two phases:

1. **Select requests and floors.** The candidate selection, rank, and
   reservation are unchanged. Each selected request carries a floor
   `F_i = fill.attempt_budget`, or the higher `count` of a
   `raise_request_attempts` decision for its target.
2. **Allocate the program's remaining ceiling by rank.** For each program,
   order its batch requests by the same rank key (tier, score, probe rate,
   expected attempts, stable hash). Let `R = C - spent(program)` and
   `S = sum(F_i)`.
   - `C = 0`: `budget_i = F_i`; the per-request floor is the only bound.
   - `C > 0`: a request's cell ceiling is
     `K_i = max(F_i, ceil(C * fill.cell_attempt_share))`. The share is a
     policy value in `(0, 1]`; it stops one cell from spending the whole
     program ceiling, including when the cell is the only request in a batch.
   - `S <= R`: every request gets `F_i`. The extra `E = R - S` is offered in
     rank order, one request at a time, and each request takes up to
     `K_i - F_i` extra. Its budget is `F_i` plus the extra it receives; extra
     no request can take stays for a later batch.
   - `S > R`: the floors do not fit. In rank order, each request takes
     `min(F_i, remaining_R)` and the rest get zero. The rank decides the last
     floors; a request with a zero budget records `attempt_gate` without a
     construction attempt.

The cell ceiling `K_i` is the "one cell cannot spend the whole program's
effort" rule. The rank decides who receives the extra first; a low-step request
cannot consume a high-step request's floor, because every floor is assigned
before any extra is offered. When the floors themselves exceed the ceiling, the
rank decides which requests are funded, and a defunded request is an
`attempt_gate` that `03c` may raise. `fill.cell_attempt_share` is a positive
share at most 1; the committed default is 0.5. The policy loader rejects a
non-positive or greater-than-one share, because it would disable the cell
ceiling or make it unschedulable.

The pass receives the program's remaining ceiling and the per-request budget.
It stops a request at its budget and the program at the remaining ceiling,
whichever is lower. A memo hit spends no attempt. The capability profile's
`attempt_count` and the ledger's `program_attempts` are updated from actual
attempts, not from the reserved budget.

The run totals are `fill.max_total_attempts` and `fill.max_total_expansions`,
and the spend persists across `03b` re-entries; `total_budget_spent` is true
when the run total is reached, not when one pass reaches a local cap.

Both totals scale with the plan's candidate task target. A zero total takes
`fill.attempts_per_candidate_task × candidate task target` or
`fill.expansions_per_candidate_task × candidate task target`; a positive total
overrides the derivation. A constant total cannot serve both samples: 20M
expansions covered the 500-task dev sample and would stop a 10,000-task release
after a few hundred tasks. The committed estimates are 10 attempts and 100,000
expansions per candidate task, against a measured 7–9 attempts and 67,000–98,000
expansions per definition on the 2026-12-01 and 2026-12-01b dev samples.

The expansion total bounds candidate searches, not requests. A request may spend
up to `attempt_budget × search_budget`, and an attempt spends at most one
`search_budget`, so the expansion room counts in whole attempts: the batch's
allocated attempt budget is trimmed to
`min(max_total_attempts − attempts_spent, (max_total_expansions −
expansions_spent) ÷ search_budget)`. The run therefore cannot spend past either
total, and a batch that is trimmed reports `total_budget_spent`.

The trim is a water-fill, not a cut of the lowest-ranked requests. Every request
keeps its first attempt — or as many requests as the room affords get one —
before any request keeps a second, and the remainder goes to the earliest
requests that still have room. The alternative, reserving the worst case
(`attempt_budget × search_budget`) per request at admission, closes the batch
after about 125 requests against a 50M total; on the 2026-12-01b dev samples a
tail cut built 83 definitions where the fair trim built 304 at the same policy,
because
definitions follow the number of cells the batch covers, not the attempts one
cell spends.

Until 2026-12-01 the total was an estimate: admission reserved one
`search_budget` per request and the pass could spend more, so the 2026-12-01b
dev sample finished at 20.4M against a 20M total.

The target request's reserved effort is not spent on a first-cover harvest: the
harvest uses work the target branch already did before it became a dead end,
and opens no second search.

The cover-search expansion cap is a separate budget. Raising
`max_cover_expansions` is a `scope-constants` change and a `constructor_version`
change; it invalidates definitions and is an owner or policy action, not a
cheap `03c` retry.

The cap bounds one candidate's search, not the request. A candidate whose
search reaches it is unresolved — the question memo stores `unknown` — and the
request continues with the next candidate inside its attempt budget. The
request records `search_budget` only when it ends with an unmet quota and at
least one candidate unresolved; a request whose candidates were all resolved
records `no_cover` when none holds a chain. Reaching the cap for the first
candidate is therefore not a statement about the cell.

A request tries its candidates in ascending order of the number of facts true of
them, then in row order. A candidate with fewer facts than the requested clue
count is rejected without a search, so the cheapest rejections and the smallest
searches come first. The order is deterministic, and it changes no chain that
exists: the same candidates are tried, in a different order.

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
`measured_max_task_reasoning_step_count`, `probe_status`, `attempt_count`,
`accepted_count`, `probe_success_rate`, `expected_attempts`, and the cell's
**completion status and last stop** (`measured`, `no_cover`, `search_budget`,
`attempt_gate`, `rejected_<check>`, or `not_attempted`). It is the home of the
per-program accepted counts `share_penalty` reads; the target ledger stays one
row per quota target. A measured maximum is a hard ceiling only after a complete
`no_cover` at the requested step; a budget-cut cell is `unknown` and remains
eligible for a larger per-request budget (`TG-36`). The capability profile
identity is the row's key columns: `program_sha256`,
`graph_identity_sha256`, `constructor_version`, `target_category`, and
`answer_meaning`. Policy, seed, target, split, and family are not identity
(`DS-ADR-07`).

## Part residency

`fill.batch_size` is a count, not wall-clock. The batch is grouped by `02c`
part: scoring is global and construction is per part; each part is decoded once
per sweep and decoded parts stay live and construct concurrently within half of
available memory, charged at eight times their Parquet bytes (`TG-16`,
`TG-38`). A full sweep
decodes each part once; the decode cost is
`parts × sweeps`, not `requests × parts`. A memo hit needs no search, but the
batch still decodes the part once per sweep. A decode-free replay is not part
of this contract: the census does not carry the per-cell answerable-candidate
count, so the scheduler cannot enumerate the projection's answer-equivalent set
without decoding. If the decode becomes a measured bottleneck, add that count
to the census and revisit the replay. The census is cached by graph identity,
so a warm replan does not re-derive it.

## Search memo

A search result is cached by the question, not by the demand. A question names
the program, graph identity, constructor version, construction limits,
construction seed, target category, answer meaning, answer format, step count,
and witness. The seed is in the question because it chooses the choice pool and
is part of the definition identity. The answer is one of `definition`,
`rejected(reason)`, `proven_none`, or `unknown(budget)`.
`quota`, the request budgets, and the plan's target counts are not part of the
question: they change how many tasks are wanted, not whether a chain exists. A
memo hit answers the question's target-step definition; a shorter first-cover
harvest is an opportunistic by-product of the search, so a reused question is
not required to reproduce it. Every definition a reused run does construct is
the stored definition unchanged.

`proven_none` is stored only when the search exhausted the candidate space. A
search stopped by the expansion cap is `unknown`, not a miss, so a later pass
with a larger cap can retry it. The memo accepts no row, so it is cap-neutral
and is shared across fill rounds, `03b` re-entries, plan revisions, and runs
through the shared cache. The pass loads it once at start-up and answers from
memory, never one Parquet point read per hit.

### Prune before the constructor

The pass applies these filters before it takes a construction attempt. A
filtered question writes a rejection row and a memo `rejected(reason)`; it does
not search, does not increment the request attempt count, does not spend the
program ceiling, and is not `proven_none` (which is reserved for an exhausted
search).

1. **Census bound below the step.** The scheduler already drops a request whose
   `censusSupports` is false, so the pass never receives it. If a stale request
   reaches the pass, its cell records `quota_target_unassigned` and no attempt.
2. **The cell has no answerable candidate.** When the projection has no
   answerable candidate for the target category and answer meaning, the request
   records `quota_target_unassigned` and no attempt. The seam filter is one
   cause: a program whose only edges are seams has an empty edge candidate set.
   The closed-edge Position filter is another: a program whose only non-seam
   edges are closed has no Position edge candidate (`DS-REQ-56`). A projection
   failure that is not a no-candidate condition is an internal failure, not a
   filter.
3. **The graph has no fact type the answer meaning reads.** When the cell's
   evaluated fact set is empty, the request records `quota_target_unassigned`
   and no attempt.
4. **The graph's necessary-clue bound is below the smallest clue count the
   step target admits.** The target admits clue counts from
   `ceil(clue_steps / 2)` to `min(clue_steps, maximumClueSteps)`; when that
   range is empty, the witness records `no_cover` with no attempt. The bound
   is a structural property of the distinct answers, not a search result.
5. **The witness has fewer true facts than the smallest clue count the step
   target admits.** The witness records `no_cover` with no attempt; the memo
   stores `rejected(no_cover)`, so a later pass does not repeat it.

Filters 1–3 are request-level and record their detail once on the row. Filters
4–5 are question-level. A `no_cover` from a filter is a structural rejection,
not `proven_none`.

### Harvest capacity

A harvest is a shorter task salvaged from a first-cover dead end. Its capacity
is a per-program budget, not a per-request one. The scheduler computes the
program's remaining task capacity after the target quotas and the harvest
reservations already made for the program, and gives the request the smallest
of that remainder and the category, answer-meaning, and answer-format row
capacities. The reservation is a watermark: a later request in the same batch
sees the reduced remainder.

The pass keeps one harvest-accepted counter per program across the batch's
requests. It increments the counter when a harvested definition is accepted and
stops at the program's remaining capacity, so the sum of accepted harvests
cannot exceed the program's remaining task capacity even when a request's map
overstates its share. The harvested task fills its own rows and never the
target row. An unused reservation is released at the end of the batch; the next
round recomputes it from the ledger.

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

A pass is idempotent per plan content. The target ledger records the plan
content hash — the plan without its version — and a `fill_complete` flag. A
pass that sees the same content reports the accepted task IDs and constructs
nothing, even when the plan version moved; a changed plan content clears the
flag and runs. This is what lets a version-only replan rerun `03b` without
appending definitions.

## Steps six to ten

The scheduler supports every step count in the policy's step set. The plan's
`max_task_reasoning_step_count` is the bound and follows the plan's positive
step quotas: a 1–5 plan stops at 5, a 7–9 plan sets 9, and a 15- or 20-step
plan sets that step. Nothing in the scheduler or the ledger is step-count
specific: a step-6, step-20, or step-15 candidate is scored, reserved,
constructed, and accepted by the same rules as step 1.

Steps 7–9 are release- and evaluation-critical, not a preview: the evaluation
study samples 20 tasks per tier at 7/8/9 from the release
([eval PRD](../../../../../eval/requirements/prd.md)), and the 6–10 release
gate (`PRD` §6.1) applies to any tier the study uses. Step 10 is optional and
is not part of the study. The P0 support table has no row above 5, so the 7–9
tiers need the 6–10 support vocabulary and the 6–10 release gate before a plan
can target them and a release can ship them.

The scheduler and ledger at 6–10 are asserted by
`test_03b_scheduler_and_ledger_at_6_10` (Q9); that is a contract test over a
plan whose targets are steps 6–10, not a release run. The 7–9 supply is a
measured probe over the pool, not an inventory: it reports, per tier and cell,
chains found, expansions used, and the `unknown` share. A step above the plan
maximum is never scheduled, even when the census reports more distinct
answers.

## Not here

Quota allocation (`03a`), deficit classification and pool expansion (`03c`), and
release selection (`03d`).
