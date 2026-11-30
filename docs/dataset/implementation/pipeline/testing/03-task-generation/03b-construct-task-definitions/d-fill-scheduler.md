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
divides the remainder by the unreserved meaning deficit; a meaning at its
remaining count receives no further request, and the allocation never exceeds
the program's count.

`test_03b_stop_details` — a zero attempt gate records `attempt_gate`; a cover
search that hits `max_cover_expansions` records `search_budget`; a search that
exhausts its answer candidates records `answer_candidates_exhausted`; no cover
records `no_cover`; a validity rejection records `rejected_<check>`. `03c` does
not raise an attempt budget for a `search_budget` stop.

`test_03b_ledger_update` — an accepted definition decrements every target it
fills; a rejected definition increments attempt and rejection counts and
decrements no target. The measured capability profile records the attempt count,
accepted count, measured maximum step, probe success rate, and expected
attempts.

`test_03b_part_residency` — a full sweep decodes each `02c` part once and holds
one part at a time; the batch is grouped by part, not by request.

`test_03b_determinism_and_warm` — the same initial state and seed produce the
same batches; a warm run starts from the final ledger and capability profiles
and continues from the remaining targets instead of replaying the cold batches.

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
| `test_03b_determinism_and_warm` | `TestRowResumeAppendsARevisionAndSupersedes` and `TestPipelineEndToEndDevCacheReuses03bUnits` cover the row and dev-unit resume; a scheduler warm-continuation test is missing. |

## What this does not prove

- That a task is valid. That is [`a-construction.md`](a-construction.md).
- That the release selection is valid. That is
  [`../03d-select-release-tasks.md`](../03d-select-release-tasks.md).
