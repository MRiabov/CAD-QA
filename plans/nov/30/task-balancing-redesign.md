<!-- dont-say: allow-file -->

# Task balancing redesign — design, 2026-11-30

**Status:** working plan, 2026-11-30. This file owns the design half of the
task-balancing work: the supply and demand models, the fill scheduler, the
construction contract, dev mode, and reproducibility. The defect analysis is in
[`task-balancing-diagnosis.md`](task-balancing-diagnosis.md); order and state
are in [`task-balancing-work-list.md`](task-balancing-work-list.md). It owns no
contract. A behaviour change named here is written into its owning doc before
it is implemented.

## 1. Design

### 1.1 Principles

1. **Separate supply, demand, and allocation.** Supply is what a program has
   actually produced. Demand is the release's independent quota targets.
   Allocation is a scheduler that repeatedly picks work to reduce the largest
   deficit.
2. **Capacity is a ceiling, not a quota.** The task target is demand; the
   pool's measured yield is supply; the gap is filled by scheduling or by
   expanding the pool.
3. **Measure the task reasoning step count; do not infer it from a count.**
   Keep the census `max_task_reasoning_step_count` as a cheap upper-bound
   filter, but only ask for a step count the constructor has demonstrated for
   that program and cell.
4. **Fill iteratively.** One fill round informs the next. This is still quota
   planning, not enumerate-and-cut: the quota exists, but the fill is adaptive.
5. **Clue type and clue reduction form are outputs, not request inputs.**
   Target category, answer meaning, answer format, and task reasoning step
   count can be requested. Clue types and clue reduction forms are consequences
   of the chain. The ledger records what was produced, and release selection
   balances the observed counts. A `preferred_clue_types` request is a soft
   hint, not a guarantee.

Principle 1 supersedes `TG-6`, which says task generation is supply-driven by
default and a cell-level demand query is a last resort. Demand-led fill over
measured supply is the accepted design (Q16), recorded as `TG-20`. `01b` stays
metadata-based, and pool expansion still goes through the existing slow loop.

### 1.2 Supply model

For each program, target category, answer meaning, and task reasoning step
count, store:

```text
census_max_task_reasoning_step_count    graph-derived upper bound
measured_max_task_reasoning_step_count  longest chain actually constructed
attempt_count
accepted_count
probe_success_rate                      smoothed (accepted + 1) / (attempts + 2)
expected_attempts                       attempts or cover-search expansions
```

These are per program, not per family. The program family stays a split and
isolation unit. The family union is useful as a roll-up for `03c`, but it is
lossy for scheduling: it says "some member can do this", not "which member and
how many tasks".

The existing `ProgramCapabilityCensus` is the graph-derived upper bound. The
measured profile is the construction-derived lower bound and yield; it is a
separate table keyed by program hash, graph identity, constructor version, and
the cell's measurement inputs. `FamilyProfile` stays a roll-up. Do not duplicate
the census fields in the profile.

Capacity is a ceiling, and the observed ceiling is high. `w6a-render-e2e`
produced 15–57 definitions per program (mean 36); `p0-w4a-sample` produced
4–22; the observed maximum was 57. The 100-task, 1 % cap did not bind. With
1,216 programs that is tens of thousands of candidate definitions, not 10,944.
The release target is not the pool's capacity.

```text
per_program_cap = floor(release.cad_model_max_share * release.tasks_min)
pool_capacity   = sum over programs of per_program_cap
```

The 1 % cap is 100 tasks at a 10,000 release and is the only hard per-program
cap. Do not add a lower practical cap: the measured yield is already under it,
and the diminishing-return weight is a score, not a cap. If per-program
diversity is wanted later, downsample at release selection; that is a selection
policy, not a fill constraint.

The pool is expanded only when the measured pool capacity is below the
candidate target, not when the release floor is above the current plan. This is
where the selection policy's 1,500 active and 300–450 reserve become a supply
budget rather than a number that gets divided away.

### 1.3 Demand model

Replace the current split between global plan targets and family targets with
one live target ledger:

```text
(split, task_reasoning_step_count, dimension, value)
  -> supported, minimum,
     candidate_target, candidate_maximum,
     release_target, release_maximum,
     accepted, remaining, priority
```

Dimensions:

- target category;
- clue type;
- clue reduction form (coverage-only in P0);
- answer meaning;
- answer format;
- task reasoning step count.

**Task reasoning step mix (Q12).** There is one target: the even default
proportions 5 / 10 / 30 / 25 / 15 for steps 1–5. Do not switch to the
`task_reasoning_step_share_p0_fallback` 5 / 15 / 40 / 25 / 15. The default 1–5
weights sum to 85% because the 6–10 P1 tail is the other 15%; for a 1–5 plan,
`03a` and `05` both normalize the declared 1–5 weights to 100% (about
5.9 / 11.8 / 35.3 / 29.4 / 17.6). The policy carries one mapping, not two, and
the plan's step set comes from the policy, not the scope
([`DS-ADR-28`](../../../docs/dataset/implementation/decisions.md#ds-adr-28--task-reasoning-step-counts-are-policy-values-not-scope-constants)).

A candidate pool needs two maxima. `candidate_maximum` is the cap the scheduler
uses while filling the candidate pool; it may be looser than the release cap.
`release_maximum` is the PRD cap the selection enforces. One maximum cannot
serve both: if it is the release cap, a 2× candidate pool can never exceed it
and the selection has no choice.

The ledger should be the same independent-target view `05` checks. Today it is
not: `03a::dimensionBounds` and `05::boundsFor` are separate arithmetic, and the
`infeasible` rule exists only in the check evaluator. A work item must share the
bounds, dispositions, and the `infeasible` rule so the plan and the report
cannot disagree.

Clue type and clue reduction form rows are marked `observed`. They are updated
after each construction batch from the task's actual clues, and release
selection balances those observed counts. A `preferred_clue_types` request is a
soft construction hint, not a target. This avoids a full target category × clue
type × clue reduction form × answer meaning × answer format cross-product, which
the requirements explicitly forbid.

Split is a hard partition. Keep one ledger per split, or a global ledger with a
split column; either way the scheduler enforces `release.splits` and the
per-split coverage and balance targets, not only the global totals.

The target ledger replaces the existing `DeficitLedger` (Q14). A deficit is
`target - accepted`, so a separate deficit document would duplicate the target.
The ledger row carries the target, accepted, remaining, priority, deficit class,
and allocation detail; `03c` reads and writes that row. `DeficitDecision`
attaches to the row, or to a decision log keyed by the row, not to a second
count document.

The ledger is the pre-flight version of the balancing rows in the `05` report:
one row per `(split, step, dimension, value)` is one check row. The scheduler
fills what the checks measure; the selection in §1.4 enforces the caps and the
contract's acceptance path.

### 1.4 Selective sampling and release selection

The 10,000-task release is a selected subset, not the generated set. The
system should plan a candidate target above the release floor, construct the
candidate pool, and select the release set from it. That is bounded
oversampling, not full enumeration. It does, however, add a post-construction
selection step, which `TG-5` currently forbids. Decision: `03d` is the final
`03` sub-step and `TG-5` is superseded; record the supersession in
`03-task-generation/decisions.md`.

```text
candidate_task_target = release.tasks_min * candidate_oversampling
```

`candidate_oversampling` is a policy value, not a constant. The owner set the
starting value to 2; the first release run measures whether 1.5 or 3 is more
honest, and a later run may sample more.

The target ledger carries two levels:

- **candidate targets** — what to construct, at `release target * factor`;
- **release targets** — the PRD floors and caps, which the selection must meet.

`03b` fills the candidate targets. A selection step then takes the accepted
candidate definitions and chooses the release set. It uses the same
deficit-fill rank as `03b` (`TG-26`): tier, then the normalized release
deficit, then the per-program share penalty, then the stable hash.

- coverage floors first, then balance, then volume;
- within a phase, rank by the release deficit the candidate closes; the hash
  is the tie-break, not the selection order;
- balance the observed clue types and clue reduction forms from the candidate
  pool; they are outputs, so clue rows are soft scores, not hard vetoes;
- after the passes, a bounded one-for-one swap repairs a residual clue-row
  violation while preserving coverage minima and hard maxima;
- enforce the release check set, not only the global caps: per-step answer
  format mix, per-split coverage and step mix, the 80 % three-or-more-step
  floor, the exact P0 step set including step 5, the 10,000 task floor, and the
  1,000-program floor (`distinct_cad_model_count`);
- enforce release maxima; whether "never exceed" is strict or follows the
  contract's `infeasible` and `known_misses` path was Q15, answered as the
  contract path (`TG-19`);
- filter by implementation scope: a dev custom policy may request P1 values, but
  a release selection keeps only P0 values;
- one definition per prompt identity;
- deterministic; the stable hash and seed are the final tie-break;
- record every candidate left out as an unselected candidate, not as a failure.

Selection uses the same `infeasible` and `known_misses` machinery as `05`
(`TG-19`). "Never exceed a cap" is stricter than the release contract: coverage
floors and caps can be jointly infeasible, and a release may pass with an
owner-approved known miss. Selection takes the contract path: it records the
miss and its disposition, and it does not loop forever or silently drop
coverage. The strict rule is rejected because coverage is already an enforced
check, so the cap row must not add a second, unactionable blocker.

The selected set is what `04` renders and `05` validates. `05` still never drops
a task to make a share fit: selection happens before export, not inside the
release check. This is the distinction between "the release is a selected
subset" and "the validator rewrites the release".

Selection runs before `04` (Q13), and the "third option" is already the
contract: `04` does not reject a task definition, and a missing template or an
invalid placeholder is a `prompts.yaml` contract defect that stops the run
rather than a task to backfill. `03b` builds only facts with a template, so its
vocabulary is renderable by construction. If a render defect appears, fix the
cause and rerun `04`; `04` is cheap and the unselected candidates are never
needed for backfill.

The selection step is a new pipeline boundary, not part of the fill scheduler.
Its home is `03d-select-release-tasks`, the final `03` sub-step between `03b`
and `04` (Q7). This is a contract change, not an implementation detail.

### 1.5 Scheduler

The scheduler is the missing component: a deterministic, count-budgeted loop
that picks the next work. It is iterative by construction: each fill round
scores the current state, takes a bounded batch, constructs it, updates the
target ledger and capability profiles, and then scores again. It is not one
global pass over the pool.

```text
for fill_round in 1..max_fill_rounds:
    deficits = target_ledger.remaining()
    requests = []
    for program in pool:
        for cell in program.capability_profile:
            upper = min(cell.census_max_task_reasoning_step_count,
                        max_task_reasoning_step_count)
            for step in 1..upper:
                if step > cell.measured_max_task_reasoning_step_count
                   and program.exploration_budget == 0:
                    continue
                if program.task_cap_reached or split_target_met:
                    continue
                tier, deficit = ranked_deficit(deficits, program, cell, step)
                if deficit <= 0:
                    continue
                requests.append((
                    tier,
                    deficit / (1 + program.share_penalty),
                    cell.probe_success_rate,
                    cell.expected_attempts,
                    stable_hash(seed, program, cell, step),
                    program, cell, step,
                    attempt_budget, search_budget))
    batch = take_top(requests, fill_batch_size)  # grouped by 02c part
    for request in batch:
        construct with request.attempt_budget and request.search_budget
        for accepted definition:
            target_ledger.accept(definition)
            program.capability_profile.update(definition, attempt_count)
    persist accepted definitions, target ledger, capability profiles
    if target_ledger.satisfied or total_budget_spent or no_positive_request:
        break
```

Rules:

- Coverage first, then balance, then volume, matching `TG-2`. This is a
  lexicographic `tier`, not a weighted sum: tier 0 is an unmet coverage floor,
  tier 1 is a balance deficit, tier 2 is volume. Within a tier, use the
  normalized deficit, then probe success rate, then expected attempts, then the
  stable hash.
- `share_penalty` is the diminishing-return factor:
  `(accepted_from_program + reserved_from_program) /
  average_accepted_per_program`. It uses counts reserved in the current batch,
  not only counts already accepted, so the first programs in a batch do not take
  the whole deficit before the later ones are scored. Use
  `max(1, average_accepted_per_program)` so the first round is defined. It is a
  score weight, not a cap; the 1 % cap remains the only hard per-program cap.
- A batch takes at most `max(1, ceil(fill_batch_size / active_programs))`
  requests per program. A request's `desired_count` is the cell's unreserved
  remaining count divided by the eligible programs, bounded by the program's
  remaining 1 % cap, and the batch reserves that count against the cell as it
  builds. For a rare cell, the few eligible programs get a larger desired count;
  for a common cell, the work spreads. This is a scheduling fairness bound, not
  a task cap.
- The reservation is a watermark, not an estimate: a later request in the same
  batch sees the reduced remaining count. Without it, several programs each
  read the same deficit and the batch overshoots `candidate_maximum` or wastes
  construction. The stable hash is a deterministic tie-break, not a fairness
  mechanism; a fixed order without reservation is deterministic unfairness.
- A request is skipped if any dimension value would exceed its
  `candidate_maximum`. This is the overfill rule the current `03b` does not
  enforce.
- The construction attempt budget is per request, not one shared program pool
  consumed in step order. The request carries `attempt_budget` and
  `search_budget`; the run carries `max_total_attempts` and
  `max_total_expansions`. `total_budget_spent` is true when either run cap is
  reached.
- The cover-search expansion cap is a separate budget. A request that hits it
  records `search_budget`. Raising that cap is a `scope-constants` change and a
  `constructor_version` change; it invalidates definitions, so it is an
  owner/policy action, not a cheap `03c` retry.
- `fill_batch_size` is a count, not wall-clock. The batch is grouped by `02c`
  part: scoring is global, construction is per part, and one part is decoded at
  a time (`TG-16`). A full sweep decodes each part once; the decode cost is
  `parts × sweeps`, not `requests × parts`.
- Re-rank after every batch. This is the "if the release lacks region tasks,
  look for region-capable programs" loop, generalized to every independent
  quota target.
- The scheduler is deterministic: the rank fixes the order, the stable hash is
  the final tie-break, seeds and count budgets are fixed, and there is no
  wall-clock. The same initial state and seed produce the same batches; a warm
  run is a continuation, not a replay (§1.9).
- Steps 1–10 are supported from the start, and this work batch asserts the
  scheduler and ledger at 6–10 (Q9). The P0 release still measures 1–5; a real
  6–10 run is a P1 preview gated by PRD §6.1, because the support table and
  `p0MaxPlanStep` stop at 5.

**On ordering.** A global deficit plus a fixed program order would let the first
programs in a batch take every common cell. The scheduler guards three places:
the score (accepted plus reserved counts), the batch composition (the
per-program request bound), and the cell (the unreserved watermark). Coverage
may still concentrate on the few programs that can fill a rare cell; that is
intended. If the selected release is still too concentrated for the dataset's
diversity goal, selection can downsample per program (Q3). A greedy fill can
also fail `distinct_cad_model_count` by putting too few programs in the release;
the fairness bound and the selection floor prevent that.

**On `expected_cost`.** The earlier draft multiplied the score by a cost term.
That term meant construction attempts or cover-search expansions, not CPU or
wall-clock, and it was a bad name. The scheduler does not need it in the primary
rank: the independent quota target deficit is the goal, the per-request budget
bounds the effort, and `expected_attempts` is only a deterministic tie-break
between requests that fill the same deficit. Do not build a CPU or wall-clock
cost model into the scheduler; that would make the schedule depend on the
machine.

**On implementation complexity.** The scheduler is iterative, not a single
pass. Each fill round scores the current programs and capability profiles once,
takes a bounded batch, constructs it, updates the target ledger and the
profiles, and then re-scores. A round is tens of thousands of scores at the full
pool, which is trivial next to a graph decode or a construction search. The
total is bounded by `max_fill_rounds × programs × cells`; both the round count
and the batch size are counts, so the cost is predictable. Keep it as slices
with sorted keys and stable hashes; a database or a query planner would add a
dependency without changing the cost. If profiling ever shows the re-score is
hot, an incremental priority queue is a local optimization, not a requirement
for the first implementation. The performance budget belongs to the decode and
the constructor, not to the scheduler.

**On control flow.** The fill loop lives in `03b`, or in a small fill
scheduler package that `03b` calls, not in `03c` (Q1). `03c` stays the deficit
controller: it handles a true capability or capacity miss, not every fill
round. The flow is `03a targets -> 03b fill rounds -> 03c only if a target
remains -> 03a/03b`. That avoids the surprising `03a -> 03c -> 03b` control
path and avoids paying a pipeline-stage entry per batch. This is a loop, not a
DAG; name it the fill loop, and do not describe the `03` control flow as a
DAG. The new selection step is `03d-select-release-tasks`, not the scheduler.

### 1.6 Capability measurement

Two options, in order of extra work.

**Option A — feedback from the normal pass (recommended first).** When `03b`
searches for a chain at the requested step count and fails, it records the
longest chain it did find for that program and cell, not only a `no_cover` row.
A failed search at length `L` does not reveal the longest chain, so Option A
must search a ladder (`L`, `L-1`, …) or record the best partial cover. The next
fill round moves the high-step quota to programs that demonstrated it. This
reuses the search the constructor already performs.

**Option B — bounded pilot probe.** For each program and cell the scheduler is
considering, run a small deterministic probe at
`min(census_max_task_reasoning_step_count, max_task_reasoning_step_count)` and
step down until it finds a chain. Record the measured maximum task reasoning
step count. This is more reliable but needs extra searches; use it only for
cells with high uncertainty or high demand.

Either way:

- `census_max_task_reasoning_step_count` remains an upper-bound filter.
- Only request a task reasoning step count at or below
  `measured_max_task_reasoning_step_count`. Allow a small
  `exploration_budget` above it.
- Round 1 has no measured value. Bootstrap from the census maximum with a small
  exploration budget, or run Option B first. The pseudocode's `for step in
  1..upper` plus the `step > measured` check is live only because of this
  bootstrap; without it the exploration branch is dead.
- `probe_success_rate` becomes measured, replacing the hardcoded 1.0.
- The support table stays a global feasibility and QA baseline; it is not a
  per-family supply promise. Allocation uses the measured capability profiles
  and the target ledger, not the table.

### 1.7 Construction contract

`03b` should accept a request shape, not a lexical cross-product:

```text
request = {
  program, split,
  target_category, answer_meaning, answer_format,
  task_reasoning_step_count,
  preferred_clue_types,     // optional, from the target ledger deficit
  desired_count,
  attempt_budget,           // construction attempts for this request
  search_budget             // max cover-search expansions for this request
}
```

The run carries `max_total_attempts` and `max_total_expansions`. Without those
two totals the scheduler has no stop rule: a cell that always fails would be
retried every round. `total_budget_spent` means either total is reached.

It chooses facts and clues to satisfy that shape, and reports:

- actual target category, answer meaning, answer format, and task reasoning
  step count;
- actual clue types and clue reduction forms;
- attempt count, cover-search expansions, rejection counts;
- `measured_max_task_reasoning_step_count`;
- a precise stop detail.

Distinct stop details, not one `construction_budget`:

- `attempt_gate` — the request's construction attempt budget was zero or closed.
- `search_budget` — `max_cover_expansions` was hit.
- `answer_candidates_exhausted` — all answer candidates were tried.
- `no_cover` — the search proved no chain at that length.
- `rejected_<check>` — a validity rule rejected the definition.

That distinction is what lets `03c` know whether to raise an attempt budget,
raise a search cap, move the target to another program, or accept the miss.

### 1.8 Dev iteration mode

The full release is not the dev target. A dev run should be allowed to say "I
want 500 tasks from 100 programs, no oversampling" and get exactly that; a pool
below 100 is used whole, and fewer than 50 is a dev input error.

Add a run mode with a small target and a small pool:

```text
dev_sample_task_target   = 500   (owner-set)
dev_sample_program_count = 100   (first 100; the pool below 100, at least 50)
dev_candidate_oversampling = 1
```

The same scheduler, target ledger, constructor, and selection code run in both
modes. Only the numbers change. Do not build a second dev path that diverges
from the release path; that is how a dev-only bug survives to the release.

**Custom dev policy.** The dev run supplies its own `BalancePolicy` YAML file.
It uses the same schema and loader as `balance.yaml`; an unknown key still
fails, and there is no separate CLI target-override language (Q10). The policy
is a run input, and its version and hash go in the manifest.

This is how to test one rare dataset item extensively. Set the task reasoning
step shares and independent quota targets to the item of interest, for example
`target_category=region`, `answer_meaning=volume`,
`task_reasoning_step_count=5`, and `clue_reduction_form=filtered`, and ask for
1,000 tasks. A P1 preview may use a higher step count, for example step 10 with
`selected_in_earlier_clue`, but the run must declare the preview. The scheduler
restricts the request set to programs whose measured capability can fill it and
records a precise miss if none can.

A custom dev policy may deliberately violate release coverage and balance. That
is allowed in dev; the output is marked as a dev sample and is never exported as
a release. It changes demand, not validity: the task definition rules still
apply, and an invalid definition is still a failure row.

The dev run should not promote reserve programs or build the full graph pool.
It takes a deterministic slice of the selected programs by the same stable hash
order. If 500 tasks cannot cover every cell, that is fine: the dev review wants
a readable sample, not a balanced release. The release run is the one that pays
for oversampling and full-pool coverage.

The run manifest records the mode, target, program count, and oversampling
factor, so a dev output is never mistaken for a release candidate.

**Dev mode and `05`.** A 500-task sample fails the release
`release_task_count` and `programs_min` rows by construction. Dev mode carries
its own `tasks_min`, `programs_min`, `active_count`, and `usable_floor`, and
runs `05` through its normal path with a dev `--checks` file that uses those
thresholds and marks the release-only rows `not_applicable`. There is no
dev-only validation code. The output is marked `dev_sample` in the manifest and
is never exported as a release.

#### Incremental top-up

The dev loop should be able to say "add 1,000 tasks to the 500 I already
accepted" without recomputing the first 500.

Most of the mechanism already exists:

- accepted definitions are immutable while their content inputs are unchanged
  (`TG-3`, `DS-ADR-07`);
- `03b` reads the committed parts, skips an accepted `task_id` whose
  `definition_sha256` agrees, and merges rather than rewrites;
- a later plan revision appends a new part; it does not rewrite the old one.

The new piece is making the delta explicit:

- `--add-tasks N` raises the release target by `N`; the candidate target is the
  new release target times `candidate_oversampling`. In a dev sample the
  accepted count equals the release target and oversampling is 1, so this is the
  `accepted + N` case.
- The scheduler ranks only the remaining deficits. It does not ask for the
  already accepted shapes again.
- For each program, the construction request set is the new requests only. The
  `03b` dev key covers the whole program pass and its request set, so a changed
  request set re-runs that program's pass. The accepted definitions inside it
  are still reused by `task_id` and `definition_sha256`; the search is not.
  Per-request construction units would avoid the re-run and are a `TG-10` /
  `TG-16` change, not part of this delta.
- New accepted definitions go to a new part sequence. Old parts are not
  rewritten.
- Selection may re-run over the combined candidate pool; that is cheap and
  deterministic. It may move an old task between the release and the unselected
  candidates, but it does not recompute it.

The top-up is a new plan revision, not a new constructor. If the policy, seed,
or target changes so that the old definitions are no longer valid, the normal
invalidation rules apply. A dev top-up that changes only the task count does not
invalidate them.

With a custom dev policy, the delta is measured against that policy's target
ledger. The accepted definitions are reused; the new requests fill the remaining
rare-item count. That is the intended loop for testing one item: accept 500,
ask for 1,000 more, keep the same target, and never recompute the first 500.
The balance policy is not part of `definition_sha256`, so a changed policy
changes the demand and the selection, not the identity of an accepted
definition.

Decision (Q11): keep the current `run_id` anchoring. A dev top-up lives in the
same run with a new plan revision, because the accepted parts are already there
and the point is to avoid recomputing them. The ill-defined run identity is a
known structural issue and is not redesigned in this work.

### 1.9 Reproducibility and cache hits

The adaptive scheduler is deterministic if its state is explicit. It is
adaptive in the sense that the next batch depends on the previous results, not
in the sense that it depends on timing, machine load, or map iteration order.

What makes a rerun hit the cache:

- **Definition identity excludes assignment.** `definition_sha256` already
  excludes plan version, family, split, and subset (`TG-3`, `DS-ADR-07`), so a
  replan reuses accepted definitions and only fills the remaining targets.
- **Capability profiles are content-keyed.** Key them by program hash, graph
  identity, constructor version, and the cell's measurement inputs. Do not key
  them by policy, seed, target, split, or family: those are scheduling inputs,
  and `DS-ADR-07` says scheduling inputs are not identity. A changed policy or
  target changes demand, not what a program can construct.
- **The per-program construction unit already carries its request set.**
  `definitionDevKeyDocument.Requests` and `.Steps` exist in `TG-17`, so a
  changed request set already recomputes that program. The new work is the
  request fields (attempt and search budgets, preferred clue types) and the
  question of whether the unit stays per program or becomes per request.
- **Scheduler inputs are declared.** Target ledger hash, policy hash, seed,
  candidate oversampling, maximum task reasoning step count, and constructor
  version belong in the run manifest. They are not all cache identity: the
  policy and seed select work, the program hash and request set key it.
- **Ordering is stable.** Sort keys; use the stable hash for ties; never use
  wall-clock or random numbers in the schedule.

Two determinism claims, not one:

- **Cold-run determinism.** From the same initial state, target ledger, policy,
  seed, and constructor version, two runs choose the same batches and accept
  the same definitions.
- **Warm-run continuation.** A warm run starts from the final profiles and the
  accepted set, so it does not replay the cold batches; it continues from the
  remaining deficits. The cache identity is the accepted set, the remaining
  ledger, the profile identity, and the request set. A warm run that reproduced
  the cold batches would be a bug, because it would redo accepted work.

A changed target or oversampling factor changes the demand, so it is a new plan
and the affected units recompute. That is the correct behaviour, not a
reproducibility failure.

### 1.10 Persistence and determinism

- Accepted definitions: Parquet, as now.
- Program capability profiles: Parquet, keyed by program hash, graph identity,
  constructor version, and the cell's measurement inputs. Exclude policy, seed,
  target, split, and family (`DS-ADR-07`). This is bulk state, so Parquet, not
  JSON.
- Target ledger and scheduler state: JSON control document; it replaces the
  deficit ledger (Q14).
- Resume: read the target ledger and accepted definitions, skip accepted
  `task_id`s, continue from the remaining targets.
- Determinism: stable hashes, fixed seeds, count budgets, no wall-clock.
- `costs.json` appends per plan version and carries reused units' original
  cost samples forward, instead of being overwritten.

## 2. Work list

The work list, owning-doc changes, questions and decisions, and run
appendices are in
[`task-balancing-work-list.md`](task-balancing-work-list.md). This file owns the
design; the diagnosis owns the analysis, and the work list owns order and
state.
