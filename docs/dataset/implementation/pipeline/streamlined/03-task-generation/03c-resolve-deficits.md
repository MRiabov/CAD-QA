# 03c resolve deficits — cheapest effective loop

> Authoritative: `../../03-task-generation/03c-resolve-deficits.md`
> Models: `../models/03-task-generation.md`

READ:

- `DeficitLedger` from `03b`
- `TaskQuotaPlan` → `family_profiles`, `plan_version`, `expansion_tier`,
  `expansion_rounds`, `expansion_growth_share_per_round`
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
  - `split_capacity_short`, `family_quota_short`, `family_quota_target_conflict`
    → `capacity_deficit`
  - `quota_target_family_unassigned` → `capability_deficit` when no family
    profile has the capability, otherwise `capacity_deficit`
  - `construction_budget` → `construction_deficit`
- `DeficitClass` is closed:
  `capability_deficit, probe_deficit, capacity_deficit, construction_deficit, constructor_deficit, plan_conflict, structural_deficit`
- capability lookup: read `family_profiles`; at least one family has the
  capability → `capacity_deficit`; no family has it → `capability_deficit`; a
  capability that yields no valid task is a `construction_deficit` or
  `constructor_deficit`
- `capacity_deficit` → `ProgramReassignmentRequest` first; `ProgramRequest` only
  when the split itself is short
- `construction_deficit` → `ProgramReassignmentRequest` to raise the attempt
  budget; a persistent high rate is a `03b` fix
- `program_floor_short` → `capacity_deficit` against the synthetic target
  `(0, target_category, pool)`, which the controller records before resolving;
  promote reserve programs until `policy.usable_floor` is met or the reserve is
  exhausted; an exhausted reserve records an `AcceptedMiss`
- `constructor_deficit`, `plan_conflict`, and `structural_deficit` → neither
  loop helps; fix `03b` or the plan
- `probe_deficit` is per state: drop membership for that state and record it;
  escalate only when no family profile reports a state with a surviving probe
- escalation order: `ProgramReassignmentRequest` to `03a`, then `ProgramRequest`
  to `01b`, then accept the miss
- a retry that adds no task ends that class's retries: compare the deficit count
  before and after the reassignment re-runs `03b`; an unchanged count spends the
  remaining retry budget of the class in one ledger write, so the next
  resolution escalates to a `ProgramRequest` instead of retrying entry by entry
- fast loop: `03a` residual replan → `03b` resume; no fetch, normalize, or
  execute
- slow loop: `01b` supplemental selection → `01c` fetch delta → `01d` normalize
  delta → `02` build graphs for delta → `03a` update family profiles and
  residual plan → `03b` resume
- a promoted reserve program enters the slow loop at `01d` normalize; it is
  already fetched, so it skips `01b` and `01c`
- an expansion round adds at most `expansion_growth_share_per_round` of the
  current program pool, as `max(1, floor(pool_size * share))`; after
  `expansion_rounds` rounds stop and record an `AcceptedMiss`
- the round count and growth cap come from `expansion` in `balance.yaml`,
  stamped into the plan by `03a`
- stop when the deficit is filled, the expansion budget is reached, the deficit
  is structurally infeasible, or the owner accepts the miss
- record every request, delta, and accepted miss with its plan version
- write one `DeficitDecision` per ledger entry, ordered by step, dimension,
  value, then family; replace an earlier decision set for the same plan
  version; a `no_request` ruling is a decision too
- a round carries at most one `ProgramRequest`; later entries share it and
  record a `no_request` decision
- render nothing and write no release rows

WRITE:

- the `DeficitLedger` read from `03b`, with `decisions` written for its plan
  version and `update_sequence` incremented; it is the only artifact `03c`
  writes
- `ProgramReassignmentRequest` → originating quota target, current family
  assignment and quota, accepted and remaining counts, unassigned families or
  unused capacity, a typed `ReassignmentChange` (raise an attempt budget or add
  family Task reasoning step quota), retry budget, plan version
- `ProgramRequest` → originating quota target, missing `QuotaCapability`,
  accepted and remaining counts, useful feature tags, collections or family
  constraints, `extend | target`, requested program count, maximum graph-build
  budget, reason, plan version
- `AcceptedMiss` → quota target, remaining count, reason, owner, plan version
