# 03b/d fill scheduler — test contract

**Parent:** [`README.md`](README.md).

**Contract under test:**
[`../../../03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md`](../../../03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md).

## Tests

`test_03b_fill_round_ranking` — a pool with an unmet coverage floor, an
unbalanced cell, and a volume-only cell takes the coverage request first, the
balance request second, and the volume request last.

`test_03b_fairness_reservation` — a batch over many active programs gives the
first program at most `ceil(batch_size / active_programs)` requests; the
program's `share_penalty` rises as the batch reserves its work, and a later
program is picked instead of letting the first take the whole batch.

`test_03b_cell_watermark` — two requests for the same cell in one batch see the
reduced remaining count; the batch does not exceed `candidate_maximum` and does
not construct the same desired count twice.

`test_03b_meaning_allocation` — a program that supports two meanings and gets a
count of two produces one request per meaning; a count above the supported set
divides the remainder by the unreserved meaning deficit; the coverage unit goes
to the meaning with the largest remaining row, not the first enum value, so a
late meaning (extent) is not starved when the cell has fewer units than meanings
(`TG-39`); a meaning at its remaining count receives no further request, and the
allocation never exceeds the program's count.

`test_03b_stop_details` — a zero attempt gate records `attempt_gate`; a cover
search that hits `max_cover_expansions` records `search_budget`; a search that
exhausts its answer candidates records `answer_candidates_exhausted`; no cover
records `no_cover`; a validity rejection records `rejected_<check>`. `03c` does
not raise an attempt budget for a `search_budget` stop.

`test_03b_witness_continuation` — a request whose first candidate reaches
`max_cover_expansions` keeps trying the remaining candidates inside its attempt
budget; a later candidate with a chain is accepted and the request records no
stop. A request whose candidates all stop unresolved records `search_budget`
with the candidate count as its attempt count, not one.

`test_03b_candidate_order` — candidates are ordered by their fact-set size and
then by row order; a candidate with fewer facts than the smallest clue count the
step target admits is rejected without a search. The order changes which task a
quota reaches, not which chains exist.

`test_03b_run_total_scales_with_the_target` — a zero `max_total_expansions` or
`max_total_attempts` takes the per-candidate-task estimate times the plan's
candidate task target; a positive total overrides it, and a plan with no
candidate target keeps the unlimited default.

`test_03b_expansion_total_is_a_hard_bound` — a cap that affords three attempts
allocates three across the batch, so the run spend never passes
`max_total_expansions` even when every attempt hits its search cap.

`test_03b_budget_trim_keeps_every_request_seen` — a tight total is shared as a
water-fill: every request keeps at least its fair share of attempts before any
request keeps a second, and a room thinner than the batch gives one attempt to
the earliest requests rather than nothing to all of them.

`test_03b_ledger_update` — an accepted definition decrements every target it
fills; a rejected definition increments attempt and rejection counts and
decrements no target. The measured capability profile records the attempt count,
accepted count, measured maximum step, probe success rate, and expected
attempts.

`test_03b_part_residency` — a full sweep decodes each `02c` part once; the batch
is grouped by part, not by request, and live decoded parts stay within the
memory budget. A part is charged at eight times its Parquet bytes with a 64 MiB
floor, and a host whose available memory cannot be read falls back to the 4 GiB
budget.

`test_03b_shard_window_is_schedule_independent` — the same batch with `--jobs 1`
and `--jobs 4` writes byte-identical definition parts, so the concurrent shard
schedule does not change the rows or their order.

`test_03b_search_memo_reuse` — the same question asked in a second fill round or
a `03b` re-entry reads the memo and performs no second search; a changed quota
or request budget leaves the key unchanged, while a constructor version,
construction-limit, or construction-seed change invalidates it. A memo hit
skips the search but not the part decode; the test does not assert a
decode-free replay. A cross-run reuse constructs only definitions the first run
constructed, each with the same hash; it does not require the same count,
because a memo hit answers the question's target-step definition and does not
replay a shorter first-cover harvest.

`test_03b_proven_none_vs_unknown` — an exhausted search stores `proven_none`; a
search stopped by `max_cover_expansions` stores `unknown(budget)`. A later pass
with a larger cap retries the unknown; the same cap does not.

`test_03b_program_effort_ceiling` — a program with several requests cannot
exceed its per-plan effort ceiling. Every request receives its floor before any
request receives extra; the extra `R - sum(F_i)` is offered in rank order up to
the cell ceiling `max(F_i, ceil(C * fill.cell_attempt_share))`; when the floors
exceed the ceiling, the rank decides the last floors and a defunded request
records `attempt_gate` with zero attempts. A single request in a batch cannot
take the whole ceiling: the cell ceiling is a share of the plan ceiling, not a
share of the batch. The ledger's `program_attempts` persists across a `03b`
re-entry, and a memo hit spends no attempt. The rank, not the step order,
decides which requests get the last searches.

`test_03b_target_first_harvest_budget` — a program with a step-9 target and a
step-3 target spends its reserved effort on the step-9 search first. A step-3
task harvested from a first-cover dead end updates only the step-3 row and
leaves the step-9 remaining count unchanged. A full step-3 row does not cause a
second search. Two requests to the same program share one harvest-accepted
counter, so their accepted harvests sum to no more than the program's
remaining task capacity; the scheduler's per-request reservation is a
watermark, not an independent budget.

`test_03b_prune_infeasible_cell` — a question whose census bound is below the
step, whose cell has no answerable candidate, or whose graph lacks the fact
type is not sent to the constructor and spends no attempt; the row records
`quota_target_unassigned`. A question whose step target admits no clue count
inside the graph's necessary-clue bound, or whose witness has fewer true facts
than the smallest admitted clue count, records `no_cover` and
`rejected(no_cover)` in the memo without an attempt. A filtered question is not
`proven_none`.

`test_03b_no_ladder_in_normal_pass` — a failed request records its stop detail
and does not run a ladder of extra searches; capability measurement is a
separate bounded probe.

`test_03b_bounded_probe` — a program with measured maximum 5 and census bound 7
probes at 6 with one witness. A cover at 6 sets the measured maximum to 6 and
`probe_status = measured`; a complete search that finds no cover sets
`probe_status = no_cover` and leaves the measured maximum at 5; a cap-stopped
search sets `probe_status = search_budget` and leaves it at 5, and the cell
stays eligible (`TG-36`). The probe spends one attempt and writes no definition.

`test_03b_determinism_and_warm` — the same initial state and seed produce the
same batches; a warm run starts from the final ledger and capability profiles
and continues from the remaining targets instead of replaying the cold batches.

`test_03b_plan_content_idempotence` — a pass with the same plan content reports
the accepted task IDs and appends no part when only the plan version moved; a
changed plan content runs the fill.

`test_03b_scheduler_and_ledger_at_6_10` — a plan whose step quotas are
6–10, 15, and 20, whose `max_task_reasoning_step_count` is 20, and whose census
admits them schedules one request per step and decrements only the step-10 rows
when a step-10 definition is accepted. The plan cap follows the highest
positive quota, and a step above it is never scheduled, even when the census
reports more distinct answers. The test asserts the scheduler and the ledger,
not a release: a P0 policy's support table has no row above step 5, and a plan
that declares 7–9 needs a policy whose declared step set includes them and a
support table with supported rows there. Steps 7–9 are release- and
evaluation-critical; step 10 is optional.

`test_03b_promoted_program_is_scheduled` — a plan revision adds a program and
leaves every settled row's remaining count unchanged. The settled `no_request`
and `accepted_miss` rulings for construction and capacity rows drop because the
supply identity changed, and the next pass scores the new program. A resume with
the same supply identity still does not retry a settled row. A demand-side
`plan_conflict` ruling survives the supply change.

`test_03b_step_quota_is_a_fill_dimension` — a split at its step-3 target is not
scored at step 3 while step 2 is underfilled and the split total is short. The
scheduler tracks `candidate_step_remaining[split][step]` and decrements it on
acceptance; the split total is the sum of its step rows, not a substitute for
them.

`test_03b_budget_cut_does_not_cap_the_cell` — a cell whose last search stopped
at `search_budget` or `attempt_gate` keeps its prior measured maximum and
remains eligible; a later pass retries it with a larger per-request budget. Only
a complete `no_cover` after all candidates were searched sets the hard maximum.

`test_03b_unknown_construction_is_not_settled` — a construction underfill with
no retryable stop detail records `unknown` and is scored in the next round; it
is not recorded as a settled `no_request`.

`test_03b_operation_preference` — every candidate fact names its clue
operation; the three centroid axes are one centroid operation, a volume change
is a volume operation, and an angle relation and an angle property are the same
angle operation. The request lists the step's underfilled operation rows ranked
by `remaining / candidate_target`; a filled row is omitted, and a tie follows
`fill.operation_preference` then the vocabulary order. The cover search tries a
preferred operation's facts before the broad-to-narrow order and falls back
when no fact carries it. The dev key and the question memo key include the
preference, so a changed order is not answered from a unit or memo built under
another order.

## Implementation map

| Contract test | Implementation |
|---|---|
| `test_03b_fill_round_ranking` | `TestFillSchedulerSpendsTheBudgetOnCoverageFirst` covers the tier order and the run budget; the round loop, the adjusted-deficit rank, and reservation are missing. |
| `test_03b_fairness_reservation` | missing. |
| `test_03b_cell_watermark` | missing. |
| `test_03b_meaning_allocation` | `TestFillSchedulerSpreadsMeanings`. |
| `test_03b_stop_details` | `Test03bDeficitStopDetails` and `Test03cConstructionStopDetails`. |
| `test_03b_ledger_update` | `TestWriteTargetLedgerAppliesAcceptedDefinition`. |
| `test_03b_part_residency` | `TestPartitionGraphRowsGroupsOneShardByProgram` and `TestGroupProgramsByShardKeepsInputIndexes`. |
| `test_03b_search_memo_reuse` | `Test03bSearchMemoReuse` covers the persisted replay with no second search; `Test03bSearchMemoKeyIgnoresDemand` covers the quota and budget exclusion and the limit and seed invalidation; `TestPipelineEndToEndQuestionMemoReusesASecondRun` covers the shared-cache path across two run directories. |
| `test_03b_proven_none_vs_unknown` | `Test03bProvenNoneVsUnknown` covers the exhausted-search miss, the cap-stopped unknown, and the larger-cap retry; `Test03bQuestionMemoClassification` pins the status mapping. |
| `test_03b_program_effort_ceiling` | `Test03bProgramEffortWaterFill` covers the floor-then-extra water-fill, the cell ceiling, the rank-decided last floors, and the unlimited case; `Test03bProgramAttemptCeilingStopsThePass` covers the hard ceiling; `Test03bProgramAttemptCeilingSurvivesReentry` covers the persisted `program_attempts` spend. |
| `test_03b_target_first_harvest_budget` | `Test03bHarvestAtPassLevel` covers the pass-level harvest and the no-substitution row; `Test03bHarvestCapacityAcrossRequests` covers the per-program harvest counter across two requests; `TestHarvestStepsUseTheExactRows` covers the exact-row and program-capacity gate. |
| `test_03b_prune_infeasible_cell` | `Test03bPruneInfeasibleCell` covers the no-candidate row and the necessary-clue bound with no attempt. |
| `test_03b_no_ladder_in_normal_pass` | `Test03bFailedRequestDoesNotLadder`. |
| `test_03b_witness_continuation` | `Test03bRequestContinuesPastAStoppedCandidate` covers the all-candidates sweep and the single `search_budget` stop. |
| `test_03b_run_total_scales_with_the_target` | `Test03bRunTotalScalesWithTheCandidateTarget`. |
| `test_03b_expansion_total_is_a_hard_bound` | `Test03bExpansionTotalIsAHardBound`. |
| `test_03b_budget_trim_keeps_every_request_seen` | `Test03bBudgetTrimKeepsEveryRequestSeen`. |
| `test_03b_candidate_order` | `Test03bCandidateOrderPrefersTheSmallestFactSet`. |
| `test_03b_bounded_probe` | `Test03bBoundedProbeCandidates` covers the probe step, the proven-none block, and the `program_probes` budget; `Test03bBoundedProbeWritesNoDefinition` covers one attempt and no definition. The cap-stopped `unknown_budget` mapping is the same search-budget path as `Test03bProvenNoneVsUnknown`; a golden graph that forces the cap is still missing. |
| `test_03b_determinism_and_warm` | `TestRowResumeAppendsARevisionAndSupersedes` and `TestPipelineEndToEndDevCacheReuses03bUnits` cover the row and dev-unit resume; `TestSchedulerColdRunIsDeterministic` and `TestSchedulerWarmRunContinuesFromTheAcceptedSet` cover the two determinism claims. |
| `test_03b_plan_content_idempotence` | `TestSchedulerWarmRunContinuesFromTheAcceptedSet` covers the same-content no-op; `TestPipelineEndToEnd`'s replan subtest covers a version-only replan at the end-to-end level. |
| `test_03b_scheduler_and_ledger_at_6_10` | `TestSchedulerAndLedgerAtStepsSixToTen` and `TestSchedulerRefusesStepsAboveThePlanMaximum`. |
| `test_03b_promoted_program_is_scheduled` | `Test03bPromotedProgramIsScheduled` (scheduler) and `Test03bRunUsesAPromotedProgramAfterSupplyChange` (pass boundary). |
| `test_03b_step_quota_is_a_fill_dimension` | `Test03bStepQuotaIsAFillDimension`. |
| `test_03b_budget_cut_does_not_cap_the_cell` | `TestUpperBoundHonorsCompletionStatus` covers the completion status; the probe's demanded-step path is pinned by the same rule. |
| `test_03b_unknown_construction_is_not_settled` | missing; the construction stop now records a completion status, but the ledger-side `unknown` ruling is still TG-31's follow-up. |
| `test_03b_operation_preference` | `TestOperationOfCollapsesParameters`, `TestFactVocabularyNamesAnOperation`, `TestCoverSearchPrefersTheOperationOrder`, and `TestCoverSearchFallsBackWhenThePreferenceIsImpossible`; the dev-key assertion is in `Test03bDevKeyNamesTheStructuralInputs`. |

## What this does not prove

- That a task is valid. That is [`a-construction.md`](a-construction.md).
- That the release selection is valid. That is
  [`../03d-select-release-tasks.md`](../03d-select-release-tasks.md).
