# 03c resolve deficits — adversarial integration test (TDD)

**Parent:** [`00-testing-strategy.md`](../00-testing-strategy.md).

**Contract under test:**
[`../03-task-generation/03c-resolve-deficits.md`](../../03-task-generation/03c-resolve-deficits.md),
with the deficit classes in
[`../03-task-generation/README.md`](../../03-task-generation/README.md).

## Happy-path integration test (test-first, adversarial)

`test_03c_deficits_happy_path_adversarial` — resolves a ledger with four
deficits and asserts the control records read back through the readers `03a`,
`01b`, and `05` use.

**Given** a plan over 120 programs with 3 expansion rounds and a 20% growth cap,
and a ledger with:

- `(2, target_category, face)` short by 40, where a capable program has spare
  split capacity;
- `(3, answer_meaning, area)` short by 30, where no measured capability profile
  has `area`;
- `(1, answer_meaning, membership)` short by 5, where one state lost its point
  probe and every other family has a probe;
- `(3, answer_format, multiple_choice)` blocked by a plan cap.

**When** `03c` resolves them.

**Then** assert the control records:

- the `face` deficit becomes one `ProgramReassignmentRequest` and no
  `ProgramRequest`, because the capability is present and the plan did not use
  it;
- the `area` deficit becomes one `ProgramRequest` naming `area` as the missing
  capability, with the plan version, the remaining counts, the number of
  programs, and the graph-build budget;
- the round requests at most 24 programs, then at most 28, then at most 34, each
  recomputed by the test from the plan's growth cap and the pool size at that
  round;
- after the third round the `area` target gets one `AcceptedMiss` with the quota
  target, the remaining count, the reason, the owner, and the plan version, and
  no fourth round is requested;
- the `membership` deficit is dropped for that one state with no request,
  because a per-state missing probe stays local;
- the `multiple_choice` deficit is a `plan_conflict` with no request at all:
  neither loop removes a cap;
- every record carries the plan version it was produced against.

`test_03c_classification_table` — one table drives every allocation detail to
its class: `coverage_infeasible`, `answer_meaning_infeasible`,
`clue_coverage_infeasible`, and `identity_quota_infeasible` to
`structural_deficit`; `cap_conflict` to `plan_conflict`; `split_capacity_short`
and `program_floor_short` to `capacity_deficit`; `quota_target_unassigned` to
`capability_deficit` or `capacity_deficit` depending on the measured capability
profiles; and `attempt_gate`, `search_budget`, `answer_candidates_exhausted`,
and `no_cover` to `construction_deficit`. `quota_target_unassigned` is always
`capability_deficit`: the plan marks it from the joint support and the pool
census, so a measured profile cannot turn it into a capacity row.

`test_03c_capability_fallback_is_three_valued` — a cell that passed plan-time
support and census maps to `Positive`, `Negative`, or `Unknown`. A capability
profile with `accepted_count > 0` is `Positive` and the row is
`capacity_deficit`; every eligible program attempted and ending in terminal
`no_cover` is `Negative` and the row is `capability_deficit`; a budget cut,
attempt gate, validity rejection, missing attempt, or stale capability profile
is `Unknown` and stays a construction retry, never a capability stop. A
capability profile row with 0 accepted is not positive. The lookup reads the
measured capability profile, not the graphs.

`test_03c_supply_identity_invalidates_settled_rulings` — a ledger with settled
`no_request` and `accepted_miss` rows and an unchanged remaining count is
re-resolved when a promoted program changes the supply identity; the
construction and capacity rulings drop and `03b` is re-entered. A
`plan_conflict` ruling survives. A resume with the same supply identity still
returns without re-entering `03b`.

`test_03c_census_is_a_filter_not_an_oracle` — a family capability profile
reports `area` and construction still yields zero accepted definitions with stop
detail `attempt_gate`. The class is `construction_deficit`, the response raises
the attempt budget, and no `ProgramRequest` is emitted: a capability that is
present but produces nothing is a constructor or validity problem, not a
data-supply problem.

`test_03c_witness_exhausted_construction_is_not_retried` — the same construction
deficit with `answer_candidates_exhausted` or `no_cover` exhausted its candidate
set. It records a `no_request` ruling and no attempt-budget raise, because a
larger budget cannot add a candidate that does not exist.

`test_03c_retry_counts_only_the_applied_entry` — two deficits each request a
reassignment in one resolve. Only the entry the controller applies has its retry
counter incremented; the second keeps its retry for a later pass. The test rules
out the pass that records a retry for both entries while applying one plan
revision.

`test_03c_spend_class_retries` — the controller spends a class's retries after a
reassignment adds nothing. Every remaining entry of that class is at the retry
budget in one ledger write; an entry of another class keeps its retry.

`test_03c_escalation_order` — a deficit that a reassignment fixes produces no
fetch. A deficit whose split has no capable family at all produces a
`ProgramRequest` without a reassignment first. The test asserts the recorded
attempts, not just the final outcome.

`test_03c_round_budget_comes_from_the_plan` — a plan with one round and a 50%
growth cap stops after one round and requests up to half the pool. The same
ledger against the default plan takes three rounds. A constant in `03c` fails
both.

`test_03c_settled_ledger_is_not_re_resolved` — a ledger whose rows already
carry decisions and none is a pending program request or reassignment does not
re-enter `03b` on a non-forced pass. A ledger with a pending request re-enters,
and a forced pass re-enters even when the ledger is settled.

`test_03c_program_floor_promotes_reserve` — an active pool below
`policy.usable_floor` becomes a `program_floor_short` capacity row against the
synthetic target `(split, 0, target_category, pool)`, and its response is a
`ProgramRequest` with reason `program_floor_short`, answered by a delta that
promotes fetched reserve rows to active rather than selecting new programs. An
exhausted reserve records an `AcceptedMiss`.

`test_03c_target_request_names_families` — a `ProgramRequest` names the
metadata-visible family constraints of its row: every family in the split for a
`split_capacity_short` row, and the families whose roll-up reports the
capability for a capacity row. A capability row names the missing capability
and asks for a program that has it. A request with a
constraint uses `mode = target`; a request with no metadata-visible constraint
uses `mode = extend`.

**TDD pin:** pins the seven-class mapping, the capability lookup, the local
probe rule, the escalation order, and the round budget before `03c` exists.

## Failure-mode tests

- `test_03c_structural_deficit_is_not_a_data_request` — a `structural_deficit`
  emits neither request and is recorded against the plan, because no program
  can make an infeasible step count feasible.
- `test_03c_delta_keeps_the_selection_immutable` — a `ProgramSelectionDelta`
  leaves the original selection byte-identical, a program in an assigned family
  inherits its split, and a new family is assigned in `03a` before generation.
- `test_03c_owner_accepts_the_miss` — an accepted miss stops the loop before the
  budget is spent and records the owner.
- `test_03c_no_render_no_export` — `03c` writes no release row and no prompt;
  the release artifacts are absent after every loop.
- `test_03c_empty_delta_misses_per_row` — a `ProgramSelectionDelta` that adds
  no program stops the loop and records the miss per row by the row's own
  class: `capability_deficit` → `no_eligible_program`, `capacity_deficit` →
  `no_spare_capacity`, and the program-floor row → `reserve_exhausted`. A
  `construction_deficit`, `plan_conflict`, `structural_deficit`, or
  `probe_deficit` row keeps its `no_request` ruling and note, so the empty
  delta does not overwrite a cause it did not answer. The controller does not
  re-enter `01c`, `01d`, `02a`, `02b`, or `02c` for the empty delta; the `02b`
  timing report still has one executed row per program.

`TestSlowLoopExpandsThePool` — a deficit whose retry adds no task does not
repeat the retry per entry; the controller measures the total remaining count
before and after the re-entry, spends the class's retry budget when it did not
fall, and escalates to a program request, which is the pool expansion the test
asserts. The alternative it rules out is the loop that re-enters `03b` once per
entry and never reaches the request.

## Implementation map

| Contract test | Implementation |
|---|---|
| `test_03c_deficits_happy_path_adversarial` | `Test03cHappyPathAdversarial`. |
| `test_03c_classification_table` | `Test03cClassificationTable`. |
| `test_03c_capability_lookup` | `Test03cCapabilityLookup`. |
| `test_03c_census_is_a_filter_not_an_oracle` | `Test03cCensusIsAFilterNotAnOracle`. |
| `test_03c_witness_exhausted_construction_is_not_retried` | `Test03cWitnessExhaustedConstructionIsNotRetried`. |
| `test_03c_retry_counts_only_the_applied_entry` | `Test03cRetryCountsOnlyTheAppliedEntry`. |
| `test_03c_spend_class_retries` | `Test03cSpendClassRetries`. |
| `test_03c_escalation_order` | `Test03cEscalationOrder`. |
| `test_03c_round_budget_comes_from_the_plan` | `Test03cRoundBudgetComesFromThePlan`. |
| `test_03c_settled_ledger_is_not_re_resolved` | missing; the controller still tests `expansion_round > 0`. |
| `test_03c_program_floor_promotes_reserve` | `Test03cProgramFloorPromotesReserve`. |
| `test_03c_target_request_names_families` | `Test03cTargetRequestNamesMetadataFamilies` and `Test03cProgramRequestCarriesTheFamilyConstraint`. |
| `test_03c_structural_deficit_is_not_a_data_request` | `Test03cStructuralDeficitIsNotADataRequest`. |
| `test_03c_delta_keeps_the_selection_immutable` | missing. |
| `test_03c_owner_accepts_the_miss` | `Test03cOwnerAcceptsTheMiss`. |
| `test_03c_no_render_no_export` | `Test03cNoRenderNoExport`. |
| `TestSlowLoopExpandsThePool` | `TestSlowLoopExpandsThePool`. |
| `test_03c_empty_delta_misses_per_row` | `Test03cEmptyDeltaMissesPerRow`. |

## What this does not prove

- That the residual plan is right. That is
  [`03a-allocate-task-quotas.md`](03a-allocate-task-quotas/README.md).
- That a definition can be constructed. That is
  [`03b-construct-task-definitions.md`](03b-construct-task-definitions/README.md).
- That the release is complete. That is `05-validate-and-export-release.md`.
