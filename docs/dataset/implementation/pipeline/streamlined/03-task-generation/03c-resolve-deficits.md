# 03c resolve deficits — cheapest effective loop

> Authoritative: `../../03-task-generation/03c-resolve-deficits.md`
> Models: `../models/03-task-generation.md`

READ:

- the `TargetLedger` from `03b`
- `TaskQuotaPlan` → `family_profiles`, `plan_version`, `expansion_tier`,
  `expansion_rounds`, `expansion_growth_share_per_round`
- the measured per-program capability profile table (a separate Parquet table,
  not a ledger field)
- `ProgramMetadata`
- `SelectionPolicy` → `usable_floor`
- the controller's current expansion round and the usable active program count
  at that round

TRANSFORM:

- `03b` records a `DeficitClass` directly; `03c` classifies each `03a`
  allocation detail by this table:
  - `coverage_infeasible`, `answer_meaning_infeasible`,
    `clue_coverage_infeasible`, `identity_quota_infeasible` →
    `structural_deficit`
  - `cap_conflict` → `plan_conflict`
  - `split_capacity_short`, `program_floor_short` → `capacity_deficit`
  - `quota_target_unassigned` → `capability_deficit` when no measured capability
    profile has the capability, otherwise `capacity_deficit`
  - `attempt_gate`, `search_budget`, `answer_candidates_exhausted`, `no_cover` →
    `construction_deficit`
- `DeficitClass` is closed:
  `capability_deficit, probe_deficit, capacity_deficit, construction_deficit,
  constructor_deficit, plan_conflict, structural_deficit`
- `MissReason` is closed: `no_eligible_program, no_spare_capacity,
  reserve_exhausted, expansion_rounds_exhausted`
- capability lookup: read the family roll-up for a first check, then the
  measured per-program capability profile; at least one program has the
  capability → `capacity_deficit`; none → `capability_deficit`; a capability
  that yields no valid task is a `construction_deficit` or `constructor_deficit`
- `capacity_deficit` → `ProgramReassignmentRequest` first; `ProgramRequest` when
  the active pool has no unassigned family or unused capacity for the target,
  or when a reserve row satisfies a metadata-visible target the active pool
  cannot; the request names the split's families (split-capacity short) or the
  families whose roll-up reports the capability, and `01b` promotes a matching
  reserve row before it extends the selection
- a `ProgramSelectionDelta` that adds no program stops the loop; do not re-enter
  `01c`, `01d`, `02a`, `02b`, or `02c` for an empty delta. The miss is per row
  by the row's own class, not by the request's outcome: `capability_deficit` →
  `no_eligible_program`, `capacity_deficit` → `no_spare_capacity`, the
  program-floor row → `reserve_exhausted`; every other class keeps its
  `no_request` ruling
- `construction_deficit` with `attempt_gate` → a `raise_request_attempts`
  reassignment whose `count` is the new per-request attempt budget; `03b` reads
  it from the decision, and the plan stores no family budget (`TG-23`, `TG-24`)
- `search_budget` is a `scope-constants` and `constructor_version` change, not a
  cheap retry; `answer_candidates_exhausted`/`no_cover` move the target or fix
  `03b`
- `program_floor_short` → `capacity_deficit` against the synthetic target
  `(split, 0, target_category, pool)`, which the controller records before
  resolving; promote reserve programs until `policy.usable_floor` is met or the
  reserve is exhausted; an exhausted reserve records an `AcceptedMiss`
- `constructor_deficit`, `plan_conflict`, and `structural_deficit` → neither
  loop helps; fix `03b` or the plan
- `probe_deficit` is per state: drop membership for that state and record it;
  escalate only when no measured capability profile reports a state with a
  surviving probe
- escalation order: `ProgramReassignmentRequest` to `03a`, then `ProgramRequest`
  to `01b`, then accept the miss
- a retry that adds no task ends that class's retries: compare the remaining
  count before and after the reassignment re-runs `03b`; an unchanged count
  spends the remaining retry budget of the class in one ledger write, so the
  next resolution escalates to a `ProgramRequest` instead of retrying row by row
- fast loop: `03a` residual replan → `03b` resume; no fetch, normalize, or
  execute
- slow loop: `01b` supplemental selection → `01c` fetch delta → `01d` normalize
  delta → `02` build graphs for delta → `03a` update family capability profiles
  and residual plan → `03b` resume
- a promoted reserve program enters the slow loop at `01b`: the
  `program_floor_short` request's delta marks fetched reserve rows active;
  `01c` moves them into the pool without selecting a new program, and `01d`/`02`
  normalize and graph them
- an expansion round adds at most `expansion_growth_share_per_round` of the
  current program pool, as `max(1, floor(pool_size * share))`; after
  `expansion_rounds` rounds stop and record an `AcceptedMiss`
- the round count and growth cap come from `expansion` in `balance.yaml`,
  stamped into the plan by `03a`
- stop when the deficit is filled, the expansion budget is reached, the deficit
  is structurally infeasible, or the owner accepts the miss
- every decision records the row's remaining count, so `03b` does not retry a
  settled row at the same demand;
- a settled ledger — at least one decision and no pending program request or
  reassignment — returns without re-entering `03b`; a forced pass bypasses the
  guard
- record every request, delta, and accepted miss with its plan version
- write one `DeficitDecision` per ledger row, ordered by step, dimension, value,
  split, then program; replace an earlier decision set for the same plan
  version; a `no_request` ruling is a decision too
- a round carries at most one `ProgramRequest`; later rows share it and record a
  `no_request` decision
- render nothing and write no release rows

WRITE:

- the `TargetLedger` read from `03b`, with `decisions` written for its plan
  version and `update_sequence` incremented; it is the only artifact `03c`
  writes
- `ProgramReassignmentRequest` → originating target, current family assignment,
  accepted and remaining counts, unassigned families and unused capacity, a
  typed `ReassignmentChange` with one closed change kind:
  - `add_family_capacity` — add an unassigned family or program to the split;
    `03a` applies it
  - `relax_target` — relax a target within its plan bounds; `03a` applies it
  - `raise_request_attempts` — raise that request's attempt budget; `03b`
    applies it, not the plan (`TG-23`, `TG-24`)
  - `no_change` — the request cannot be applied
- retry budget and plan version
- `ProgramRequest` → originating target, missing `QuotaCapability`, accepted and
  remaining counts, useful feature tags, collections or family constraints,
  `extend | target`, requested program count, maximum graph-build budget,
  reason, plan version
- `AcceptedMiss` → target, remaining count, `MissReason`, owner, plan version
