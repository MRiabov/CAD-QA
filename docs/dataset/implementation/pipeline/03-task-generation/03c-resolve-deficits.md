# 03c — Resolve deficits

**Parent:** [`03-task-generation.md`](../03-task-generation.md).

**Purpose:** respond to quota deficits with the cheapest effective loop:
replanning the current data, or expanding the program pool.

## Input / output

- Input: the deficit ledger from `03b`, the current `TaskQuotaPlan`, current
  family profiles, program metadata, and the `SelectionPolicy` from `01b` for
  `usable_floor`; plus the controller's current expansion round and the usable
  active program count at that round (active programs with a CAD graph).
- Output: a `ProgramReassignmentRequest`, a `ProgramRequest`, or an accepted
  miss.

`03c` is a controller, not a terminal reconciliation step. It does not render
anything and does not write dataset release rows. It writes only
`03b`'s deficit ledger: every entry gets one `DeficitDecision` at the
controller's plan version, and every request or accepted miss is that
decision's payload.

## Two loops

There are two distinct loops with different costs.

### Fast loop: replan current data

```text
03c ProgramReassignmentRequest
  → 03a residual replan
  → 03b resume
```

This loop uses the graphs and families already in the pool. It does not fetch or
execute anything. `03a` can move quota to unassigned families, relax an internal
family quota, or try a different family for a quota target.

### Slow loop: expand the program pool

```text
03c ProgramRequest
  → 01b supplemental selection
  → 01c fetch delta
  → 01d normalize delta
  → 02 build graphs for delta
  → 03a update family profiles and residual plan
  → 03b resume
```

This loop adds programs or families that were not in the current pool. It is the
only loop that pays fetch, normalization, and execution cost. Promotion of a
reserve program is the slow loop: reserve rows have no graph until promotion,
and the fast loop uses only the graphs of active programs.

## Stop rule

An expansion round adds at most 20% of the current program pool. After three
rounds, stop and record an `AcceptedMiss` for each unfilled quota target. The
round's program count is `max(1, floor(pool_size *
expansion_growth_share_per_round))`, so a 120-program pool asks for 24, a
144-program pool for 28, and a 172-program pool for 34. A round that would ask
for more programs than the pool can still add records the shortfall as part of
the same request.

`AcceptedMiss` records the quota target, the remaining count, the reason, the
owner, and the plan version. The controller records `owner` as `dataset owner`
when the stop rule ends the loop; an explicit owner acceptance replaces it. The
round count and the growth cap are plan fields, not constants in `03c`: `03a`
allocate task quotas stamps `expansion_rounds` and
`expansion_growth_share_per_round` from `expansion` in `balance.yaml`.

## Deficit classes

`DeficitClass` is the closed set of obstacles a deficit can hit. It is owned
here: `03b` records a class directly, and `03c` classifies what `03a` reports.

| Class | Meaning | Response |
|---|---|---|
| `capability_deficit` | No family profile has the capability the quota target needs. | Read `family_profiles` in the plan, then `ProgramRequest` to `01b`. |
| `probe_deficit` | The bound state has no surviving point probe, so it supports no membership task. | Drop membership for that state and record the deficit. No request. |
| `capacity_deficit` | A capable program exists, but family quota, split capacity, or assignment leaves no room. | `ProgramReassignmentRequest` to `03a`; `ProgramRequest` only when the split itself is short. |
| `construction_deficit` | The construction batch was underfilled or a search exhausted its cost budget. The allocation detail `construction_budget` marks the second case: the attempt gate closed before the candidate set did. | `ProgramReassignmentRequest` to raise the attempt budget only when the detail is `construction_budget`; witness exhaustion and a persistent high rate are a `03b` fix. |
| `constructor_deficit` | The constructor cannot express the target at all. | Fix `03b`; neither loop helps. |
| `plan_conflict` | A plan cap or bound blocks the target. | Reconcile the plan; expanding data will not remove the cap. |
| `structural_deficit` | No valid task can express the target at that task reasoning step count. | Fix the plan or the task-definition rules. |

### Classifying an allocation detail

`03a` records the allocation detail that produced the deficit; it does not
choose the class. The mapping is:

| Allocation detail | Class |
|---|---|
| `coverage_infeasible`, `answer_meaning_infeasible`, `clue_coverage_infeasible`, `identity_quota_infeasible` | `structural_deficit` |
| `cap_conflict` | `plan_conflict` |
| `split_capacity_short`, `family_quota_short`, `family_quota_target_conflict` | `capacity_deficit` |
| `quota_target_family_unassigned` | `capability_deficit` when no family profile has the capability, otherwise `capacity_deficit` |
| `program_floor_short` | `capacity_deficit`; promote reserve programs through the slow loop until `policy.usable_floor` is met or the reserve is exhausted |
| `construction_budget` | `construction_deficit` |

### Capability lookup

`capability_deficit` and `capacity_deficit` differ only in whether the pool has
the capability, so the family profiles decide:

1. Read `family_profiles` in the plan for the quota target's capability. Each
   entry is the union of its member programs' census capabilities, so a
   capability absent from every entry is absent from every program.
2. At least one family has it: `capacity_deficit`. The graph exists and the plan
   did not use it.
3. No family has it: `capability_deficit`. The request carries the missing
   capability and the plan version it was checked against.

The census is a filter, not an oracle. A capability that is present but yields
no valid task is a `construction_deficit` or a `constructor_deficit`, not a
`capability_deficit`.

### Program-floor row

A pool below `policy.usable_floor` is a `capacity_deficit` with detail
`program_floor_short`. The controller records it in the ledger against the
synthetic target `(0, target_category, pool)` before it resolves, because the
floor is a selection-policy input rather than a task cell. Its response is a
promotion of reserve programs, not a supplemental selection: the reserve rows
are already fetched. The entry is removed when the active count reaches the
floor.

### Probe deficits stay local

A missing probe is per state. `03b` records `probe_deficit` and drops membership
for that state; one state without a probe is not a reason to fetch programs.

`03c` escalates only when no family profile reports a state with a surviving
probe. Then every membership quota target is a `capability_deficit`, and the
request asks for programs whose graphs contain a probe.

A pair that is not emitted is not a deficit class. A pair outside the pair
emission rule is not a candidate, and a state above `max_state_entities` is
rejected at graph construction, so neither reaches `03c`. An underfilled pair
target is classified by the family profiles like any other target.

## ProgramReassignmentRequest

Use `ProgramReassignmentRequest` when the current graphs can supply the deficit
but the current plan does not use them.

It contains:

- the originating quota target: task reasoning step count, quota dimension,
  dimension value;
- the current family assignment and quota that block the quota target;
- accepted and remaining counts for the affected quota targets, families, and
  task reasoning step counts;
- unassigned families or unused capacity that could help;
- the requested change: a typed `ReassignmentChange` that either raises one
  family's construction attempt budget at one step count or adds one family's
  Task reasoning step quota by a count;
- the retry budget;
- the plan version.

`03a` applies the residual change, increments the plan version, and returns
control to `03b`. It does not fetch, normalize, or execute.

### Retry accounting

Only the entry whose reassignment the controller applies has its retry counted.
A decision the controller does not act on keeps its retry for a later pass, so
no entry records a retry for a change that did not run.

Progress is the total remaining count over the ledger's entries, measured before
the reassignment re-runs `03b` and again after it. If the total does not fall,
the retry added nothing: the controller spends the retry budget of every
remaining entry in that class in one ledger write. A capacity class then
escalates to a `ProgramRequest` on the next resolution; a construction class
records the `03b` fix. This is the only place the controller spends retries for
entries whose own change did not run.

A construction deficit is asked for a larger attempt budget only when its
allocation detail is `construction_budget`: the search stopped because the
attempt gate closed, not because its candidate set ran out. The two kinds of
exhaustion are
[`TG-10`](decisions.md#tg-10--one-construction-pass-per-program-budgeted-per-family-and-step).
A deficit without that detail exhausted its candidates, so a larger budget
cannot add one; it records the `03b` fix instead of paying another `03b` pass.

The re-entry is the normal `03b` pass over the whole pool, not a partial pass.
The dev cache avoids constructing a unit whose key did not move, but `03b`
still decodes every graph part because the dev key names the graph identity that
lives in the decoded graph. One no-op re-entry therefore costs a pipeline-stage
pass. The controller reports each re-entry on a `pipeline stage re-entry
finish` log line with `duration_ms`, `units_reused`, and `units_recomputed`.
That line is the measurement of this cost. Making the re-entry incremental is
`O11` in the
[extraction rerun plan](../../../../../plans/nov/28/extraction-rerun-optimization.md#4-work-items).

## ProgramRequest

Use `ProgramRequest` when the current pool cannot supply the deficit.

It contains:

- the originating quota target: task reasoning step count, quota dimension,
  dimension value;
- the missing graph capability as a `QuotaCapability` (the quota dimension and
  value no family profile carries); a capability is not a clue constructor,
  because an answer meaning or format has no constructor of its own;
- accepted and remaining counts for the affected quota targets, families, and
  task reasoning step counts;
- useful feature tags, collections, or family constraints;
- whether to extend the existing selection order or target metadata;
- the number of programs requested;
- the maximum graph-build budget;
- the request reason and plan version.

`01b` answers with an immutable `ProgramSelectionDelta`. It does not replace the
original selection. Existing family split assignments stay fixed; a new program
in an assigned family inherits its split. A genuinely new family is assigned in
`03a` before generation.

## Escalation order

`03c` tries the cheapest response first:

1. `ProgramReassignmentRequest` to `03a`; adjust family assignment or
   construction attempt budget using current graphs.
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

The controller writes one `DeficitDecision` per ledger entry, ordered by task
reasoning step count, quota dimension, dimension value, then family. It
replaces an earlier decision set for the same plan version, so rerunning the
controller is deterministic. An entry whose response is "no request" records
that ruling instead of disappearing, so a `constructor_deficit` or a local
`probe_deficit` is visible in the ledger.

A round carries at most one `ProgramRequest`. Entries that would each add
programs share that request; the first by the order above names the capability
and the rest record a `no_request` decision that points at it. Reassignments
are not round-scoped and one entry may produce one.

When the stop rule ends the loop, the entry's decision is the `AcceptedMiss`,
not a request, and the operator sees it in the ledger that `05` reads.

## Not here

Task construction, prompt rendering, release validation, and export.
