# 03c — Resolve deficits

**Parent:** [`03-task-generation.md`](../03-task-generation.md).

**Purpose:** respond to target-ledger deficits with the cheapest effective loop:
replanning the current data, or expanding the program pool.

## Input / output

- Input: the target ledger from `03b`, the current `TaskQuotaPlan`, the family
  capability profile roll-up and the measured per-program capability profile
  table (a separate Parquet table, not a ledger field), program metadata, and
  the `SelectionPolicy` from `01b` for `usable_floor`;
  plus the controller's current expansion round and the usable active program
  count at that round (active programs with a CAD graph).
- Output: a `ProgramReassignmentRequest`, a `ProgramRequest`, or an accepted
  miss.

`03c` is a controller, not a terminal reconciliation step. It does not render
anything and does not write dataset release rows. It writes only the target
ledger: every deficit row gets one `DeficitDecision` at the controller's plan
version, and every request or accepted miss is that decision's payload.

The target ledger replaces the deficit ledger (`TG-22`). A deficit is
`target - accepted`; `03c` reads the target row's remaining count and writes the
decision, not a second count document.

## Two loops

There are two distinct loops with different costs.

### Fast loop: replan current data

```text
03c ProgramReassignmentRequest
  → 03a residual replan
  → 03b resume
```

This loop uses the graphs and families already in the active pool. It does not
fetch or execute anything. `03a` can add capacity from an unassigned active
family or program, relax an internal target within its bounds, or try a
different program for a target. A reserve family has no graph and is not a
fast-loop capacity input.

### Slow loop: expand the program pool

```text
03c ProgramRequest
  → 01b supplemental selection
  → 01c fetch delta
  → 01d normalize delta
  → 02 build graphs for delta
  → 03a update family capability profiles and residual plan
  → 03b resume
```

This loop adds programs or families that were not in the current pool. It is the
only loop that pays fetch, normalization, and execution cost. Promotion of a
reserve program is the slow loop: reserve rows have no graph until promotion,
and the fast loop uses only the graphs of active programs.

## Stop rule

An expansion round adds at most 20% of the current program pool. After three
rounds, stop: every unfilled row of a class the slow loop serves records an
`AcceptedMiss`, and every other class keeps its ruling. The round's program
count is `max(1, floor(pool_size * expansion_growth_share_per_round))`, so a
120-program pool asks for 24, a 144-program pool for 28, and a 172-program pool
for 34. A round that would ask for more programs than the pool can still add
records the shortfall as part of the same request.

`AcceptedMiss` records the target, the remaining count, the `MissReason`, the
owner, the plan version, and the **supply identity** under which it was made.
The supply identity is the program SHA set, the graph identities, the
capability profile hash, the constructor version, and the support-table hash. A
construction underfill with no retryable stop detail is `unknown`, not a
terminal `no_request`; it stays schedulable (`TG-31`).

Every decision records the row's remaining count and supply identity, so `03b`
can tell a settled ruling from one whose demand or supply has since changed: a
row at or below the recorded count under the same supply is not scheduled
again; a row whose count grew (a top-up, a revised target, or a deleted
definition part) or whose supply changed is. When the supply identity changes,
every settled `no_request` and `accepted_miss` ruling for a construction or
capacity row is dropped; demand-side `plan_conflict` and structural rulings
stay. The round count and the growth cap are plan fields, not constants in
`03c`: `03a` stamps `expansion_rounds` and
`expansion_growth_share_per_round` from `expansion` in `balance.yaml`.

The controller does not re-resolve a settled ledger. When the ledger holds at
least one decision, none of them is a pending program request or reassignment,
and the supply identity is unchanged, a non-forced pass returns without
re-entering `03b`. A new program pool, a new constructor, or a new support table
is a reason to resolve again. A forced pass bypasses the guard.

## Deficit classes

`DeficitClass` is the closed set of obstacles a deficit can hit. It is owned
here: `03b` records a class directly, and `03c` classifies what `03a` reports.

| Class | Meaning | Response |
|---|---|---|
| `capability_deficit` | No program can construct the target’s joint cell. | A plan-time support/census miss; do not request more programs unless the pool has a new capability. Read the measured capability profiles only as the `TG-37` fallback. |
| `probe_deficit` | The bound state has no surviving point probe, so it supports no membership task. | Drop membership for that state and record the deficit. No request. |
| `capacity_deficit` | A capable program exists, but split capacity or the per-program 1% cap leaves no room. | `ProgramReassignmentRequest` to `03a` first; `ProgramRequest` when the active pool has no unassigned family or unused capacity for the target, or when a reserve row satisfies a metadata-visible target the active pool cannot. |
| `construction_deficit` | The request was underfilled or a search exhausted its budget. | A `raise_request_attempts` hint only when the stop detail is `attempt_gate`; `03b` applies it to that request, and the plan stores no family budget (`TG-23`). `search_budget` is a constructor-version change, not a retry; `answer_candidates_exhausted` and `no_cover` move the target or fix `03b`. |
| `constructor_deficit` | The constructor cannot express the target at all. | Fix `03b`; neither loop helps. |
| `plan_conflict` | A plan cap or bound blocks the target. | Reconcile the plan; expanding data will not remove the cap. |
| `structural_deficit` | No valid task can express the target at that task reasoning step count. | Fix the plan or the task-definition rules. |

### Capability is a cell, and the classifier is a fallback

The plan should already remove an unconstructible joint cell: a supported cell
with no program in the split is a plan-time `capability_deficit` (`TG-32`). The
runtime classifier is a fallback for a cell that passed plan-time support and
census and still failed. It reads the measured per-program capability profile as
a three-valued proof (`TG-37`):

- `Positive`: a capability profile for the same `(category, meaning, step)` with
  `accepted_count > 0`, or a measured step at or above the requested step.
- `Negative`: every eligible program was attempted at the requested step and
  ended in terminal `no_cover` after all candidates were searched.
- `Unknown`: no attempt, a budget cut, an attempt gate, a validity rejection,
  or a stale capability profile.

Only `Negative` is `capability_deficit`; `Unknown` stays a construction retry or
probe. The row's own `AllocationDetail` is the strongest evidence. The family
roll-up is a union, not a capability proof: it says some member can do
something, not which member or which pairing. A capability profile row with 0
accepted is not positive capability.

### Classifying an allocation detail

`03a` records the allocation detail that produced the deficit; it does not
choose the class. The mapping is:

| Allocation detail | Class |
|---|---|
| `coverage_infeasible`, `answer_meaning_infeasible`, `clue_coverage_infeasible`, `identity_quota_infeasible` | `structural_deficit` |
| `cap_conflict` | `plan_conflict` |
| `split_capacity_short`, `program_floor_short` | `capacity_deficit` |
| `quota_target_infeasible` | `capacity_deficit`; the programs have the capability but not the remaining task capacity |
| `quota_target_unassigned` | `capability_deficit` when no measured capability profile has the capability, otherwise `capacity_deficit` |
| `attempt_gate` | `construction_deficit` |
| `search_budget` | `construction_deficit`; the response is the constructor-version change, not a cheap retry |
| `answer_candidates_exhausted`, `no_cover` | `construction_deficit`; move the target or fix `03b` |

### Capability lookup

`capability_deficit` and `capacity_deficit` differ only in whether the pool has
the capability, so the capability profiles decide:

1. Read the family roll-up for a first check, then the measured per-program
   capability profile for the target's capability.
2. At least one program has it: `capacity_deficit`. The graph exists and the
   plan did not use it.
3. No program has it: `capability_deficit`. The request carries the missing
   capability and the plan version it was checked against.

The census is a filter, not an oracle. A capability that is present but yields
no valid task is a `construction_deficit` or a `constructor_deficit`, not a
`capability_deficit`.

### Program-floor row

A pool below `policy.usable_floor` is a `capacity_deficit` with detail
`program_floor_short`. The controller records it in the ledger against the
synthetic target `(split, 0, target_category, pool)` before it resolves, because
the floor is a selection-policy input rather than a task cell. Its response is a
`ProgramRequest` with reason `program_floor_short`, not a selection of new
programs: `01b` answers with a delta that promotes fetched reserve rows to
active, `01c` moves them into the pool without selecting a new program, and
`01d` normalizes them. The entry is removed when the active count reaches the
floor.

### Probe deficits stay local

A missing probe is per state. `03b` records `probe_deficit` and drops membership
for that state; one state without a probe is not a reason to fetch programs.

`03c` escalates only when no measured capability profile reports a state with a
surviving probe. Then every membership target is a `capability_deficit`, and the
request asks for programs whose graphs contain a probe.

A pair that is not emitted is not a deficit class. A pair outside the pair
emission rule is not a candidate, and a state above `max_state_entities` is
rejected at graph construction, so neither reaches `03c`. An underfilled pair
target is classified by the capability profiles like any other target.

## ProgramReassignmentRequest

Use `ProgramReassignmentRequest` when the current graphs can supply the deficit
but the current plan does not use them.

It contains:

- the originating target: split, task reasoning step count, quota dimension,
  dimension value;
- the current family assignment and the target that is blocked;
- accepted and remaining counts for the affected targets and task reasoning
  step counts;
- unassigned families or unused capacity that could help;
- the requested change: a typed `ReassignmentChange` with one closed
  `change_kind`:
  - `add_family_capacity` — add an unassigned active family or program to the
    split; `03a` applies it. A reserve family is promoted through `01b`/`01c`,
    not this change;
  - `relax_target` — relax one target within its plan bounds. `03a` applies it;
  - `raise_request_attempts` — raise the construction attempt budget for that
    request. `03b` reads it from the ledger decision and applies it; it is a
    hint, not a plan field (`TG-23`, `TG-24`);
  - `no_change` — record that the request cannot be applied;
- the retry budget;
- the plan version.

`03a` applies only the plan changes (`add_family_capacity`, `relax_target`),
increments the plan version, and returns control to `03b`. It stores no family
task quota, family task reasoning step quota, or family attempt budget. A
`raise_request_attempts` change also takes a new plan version, because the
controller re-enters `03b` through the plan revision, but the plan content is
otherwise unchanged and accepted definitions stay immutable. A `no_change`
request keeps the current plan version. It does not fetch, normalize, or
execute.

### Retry accounting

Only the row whose reassignment the controller applies has its retry counted. A
decision the controller does not act on keeps its retry for a later pass, so no
row records a retry for a change that did not run.

Progress is the total remaining count over the ledger rows, measured before the
reassignment re-runs `03b` and again after it. If the total does not fall, the
retry added nothing: the controller spends the retry budget of every remaining
row in that class in one ledger write. A capacity class then escalates to a
`ProgramRequest` on the next resolution; a construction class records the `03b`
fix. This is the only place the controller spends retries for rows whose own
change did not run.

A construction deficit is asked for a larger attempt budget only when its stop
detail is `attempt_gate`: the request stopped because the attempt gate closed,
not because its candidate set ran out. The two kinds of exhaustion are
[`TG-23`](decisions.md#tg-23--the-construction-budget-is-per-request).
A deficit with `answer_candidates_exhausted` or `no_cover` exhausted its
candidates, so a larger budget cannot add one; it records the `03b` fix instead
of paying another pass. `search_budget` is a `scope-constants` and
`constructor_version` change; `03c` may record that a higher search budget is
needed, but it cannot apply one as a cheap retry (`d-fill-scheduler.md`).

The re-entry is the normal `03b` pass over the whole pool, not a partial pass.
The dev cache avoids constructing a unit whose key did not move, but `03b` still
decodes every graph part because the dev key names the graph identity that lives
in the decoded graph. One no-op re-entry therefore costs a pipeline-stage pass.
The controller reports each re-entry on a `pipeline stage re-entry finish` log
line with `duration_ms`, `units_reused`, and `units_recomputed`. That line is
the measurement of this cost. Making the re-entry incremental is `O11` in the
[extraction rerun plan](../../../../../plans/nov/28/extraction-rerun-optimization.md#4-work-items).

## ProgramRequest

Use `ProgramRequest` when the current pool cannot supply the deficit.

It contains:

- the originating target: split, task reasoning step count, quota dimension,
  dimension value;
- the missing graph capability as a `QuotaCapability` (the quota dimension and
  value no measured capability profile carries); a capability is not a clue
  constructor, because an answer meaning or format has no constructor of its
  own;
- accepted and remaining counts for the affected targets and task reasoning
  step counts;
- the metadata-visible family constraints: the split's families for a
  `split_capacity_short` row, or the families in the row's split, plus any
  unassigned family, whose roll-up reports the missing capability. A family
  already assigned to another split is not a constraint for this row. A
  metadata constraint the plan cannot name stays empty, and the request extends
  the hash order instead;
- useful feature tags, collections, or family constraints;
- whether to extend the existing selection order or target metadata;
- the number of programs requested;
- the maximum graph-build budget;
- the request reason and plan version.

`01b` answers with an immutable `ProgramSelectionDelta`. It does not replace the
original selection. Existing family split assignments stay fixed; a new program
in an assigned family inherits its split. A genuinely new family is assigned in
`03a` before generation.

A delta that adds no program is an accepted miss, not an empty re-entry. The
controller does not run `01c`, `01d`, `02a`, `02b`, or `02c` for an empty
delta: an empty re-entry would rewrite a timing report and a pipeline stage
marker without changing a row. The empty delta stops the loop and fills no row.

The miss is recorded per row, and the reason is the row's own obstacle, not the
request's outcome. A `ProgramRequest` names one missing capability and a set of
metadata constraints, but `01b` cannot filter on a graph capability, because a
capability is not metadata; the selection it can answer is over families,
collections, tags, and the hash order. Its empty delta therefore says the pool
cannot grow under that constraint. A `capability_deficit` row already means no
measured capability profile reports the capability, and a `capacity_deficit`
row already means one does but the plan has no capacity left. The empty delta
does not change either reading, so it must not replace one with the other:

| Row class | Accepted-miss reason | Reading |
|---|---|---|
| `capability_deficit` | `no_eligible_program` | No family roll-up or program capability profile reports the capability. |
| `capacity_deficit` | `no_spare_capacity` | A capable program exists, but the plan has no capacity left for it. |
| program-floor row | `reserve_exhausted` | The reserve the floor request expected to promote was not there. |
| every other class | unchanged `no_request` ruling | The row was never waiting on a program; its note names the `03c` or `03b` fix. |

The pool-cannot-grow fact is recorded once, as a note on the requesting row's
decision; a miss reason states only its own row's obstacle. A `capacity_deficit`
row therefore reads as capacity-limited whether or not its family set was the
one the request searched.

Only the classes the slow loop serves (`capability_deficit` and
`capacity_deficit`, including the synthetic program-floor row) take the miss.
A `construction_deficit`, `plan_conflict`, `structural_deficit`,
`constructor_deficit`, or `probe_deficit` row keeps the ruling `03c` already
recorded for it; the empty delta is not evidence about that row.

`MissReason` is the closed reason set, so a report can count reasons without
string matching: `no_eligible_program`, `no_spare_capacity`,
`reserve_exhausted`, and `expansion_rounds_exhausted`. The last is the round
budget ending the loop in §Stop rule, not an empty delta.

## Escalation order

`03c` tries the cheapest response first:

1. `ProgramReassignmentRequest` to `03a`; adjust split capacity or a target
   within its bounds using current graphs.
2. `ProgramRequest` to `01b`; expand the program pool.
3. Accept and record the miss.

The fast loop comes first because reassigning existing families is cheaper than
fetching and executing more programs. The slow loop is used only when the
current pool truly lacks the capability or capacity.

## Stop conditions

The loop stops when:

- the deficit is filled;
- the expansion budget is reached;
- the remaining deficit is structurally infeasible;
- the owner accepts the miss.

Every request, delta, and accepted miss is recorded with its plan version.

## Decisions and ordering

The controller writes one `DeficitDecision` per ledger row, ordered by task
reasoning step count, quota dimension, dimension value, split, then program.
It replaces an earlier decision set for the same plan version, so rerunning the
controller is deterministic. A row whose response is "no request" records that
ruling instead of disappearing, so a `constructor_deficit` or a local
`probe_deficit` is visible in the ledger.

A round carries at most one `ProgramRequest`. Rows that would each add programs
share that request; the first by the order above names the capability and the
rest record a `no_request` decision that points at it. Reassignments are not
round-scoped and one row may produce one.

When the stop rule ends the loop, a row the loop was serving records the
`AcceptedMiss` instead of a request, and a row of another class keeps its
`no_request` ruling; the operator sees both in the ledger that `05` reads.

## Not here

Task construction, prompt rendering, release selection, release validation, and
export.

## Resolved questions

### Q1 — Does an empty program delta miss every remaining row?

**Question.** When `01b`'s supplemental selection adds no program, does the
`no_eligible_program` accepted miss apply to the row that requested the
programs, to every row of the same capability, or to every row still in
deficit?

**Resolved 2026-12-01: per row, by the row's own deficit class.** The empty
delta stops the loop and is not itself a per-row cause (§ProgramRequest). Only
the rows the slow loop serves take an accepted miss, and each takes the reason
its class gives it: `no_eligible_program` for `capability_deficit`,
`no_spare_capacity` for `capacity_deficit`, and `reserve_exhausted` for the
program-floor row. Every other class keeps its `no_request` ruling.

The ruling rests on what `01b` can answer. The request names a missing
capability, but supplemental selection filters on metadata-visible families,
collections, tags, and the hash order, because a graph capability is not
metadata. An empty delta therefore proves the pool cannot grow under that
constraint, not that the requested capability is absent. The class already
carries that distinction: `capability_deficit` means no program has the
capability, and `capacity_deficit` means one does. Copying the request's
outcome onto every remaining row made the ledger unable to separate the two.

The loop still stops on the first empty delta: no further re-entry changes a
row, because the pool that was searched cannot grow. That is the stop reason,
and it does not require every row to share one cause.

**Cost of the previous reading.** The 2026-12-01e dev sample
(`p1-dev-pass-2026-12-01e`) ended with 206 accepted miss rows, all
`no_eligible_program`, including the 46 `operation` targets, while every
program's census lists `operation` in `target_categories`. The blanket reason
hid whether those rows had an eligible program and no cover, which is the
supply distinction the P1 skew analysis reads.

**Consequences.**
[`task-balancing-work-list.md`](../../../../../plans/nov/30/task-balancing-work-list.md#p1-dev-release--2026-12-01)
records the dev sample against the old reading; its ledger cannot be re-read.
The next dev release reports capacity misses separately from supply misses.
