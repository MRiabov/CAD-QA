# 03d select release tasks — test contract

**Parent:** [`../00-testing-strategy.md`](../00-testing-strategy.md).

**Contract under test:**
[`../../03-task-generation/03d-select-release-tasks.md`](../../03-task-generation/03d-select-release-tasks.md).

## Tests

`test_03d_selects_release_from_candidate_pool` — a candidate pool of 2,000
definitions over the fixture selects 1,000 release rows, leaves the other 1,000
as unselected candidates, and records no failure for them.

`test_03d_coverage_before_balance_before_volume` — the selection fills an unmet
coverage floor before it fixes an overrepresented answer format, and fixes the
format before it adds volume.

`test_03d_coverage_minimum_pass` — a surplus of easy cells and one scarce cell
below its `minimum` selects the scarce cell first by the coverage deficit, even
when the surplus cell would improve the balance; a split that reaches its
release target stops its coverage pass. No candidate is selected twice.

`test_03d_balance_ranks_by_deficit` — two candidates both fill the same
below-target answer-format cell; the one that also fills the underfilled clue
row and does not worsen the overfilled clue row is selected first. Hash order
alone would take the other. The test asserts the selected order, not only the
final totals.

`test_03d_release_caps` — the candidate pool may exceed a release cap, but the
selected release does not: a candidate target above `release_maximum` is
allowed; the selection skips a candidate that would push a named row above its
maximum; a selected release above it fails the selection test.

`test_03d_infeasible_and_known_miss` — a bound the coverage floor makes
impossible is `infeasible` and does not block; a satisfiable shortfall is
recorded as a proposed `known_miss`, and the selection never accepts it without
the owner.

`test_03d_release_check_set` — the selected release satisfies the per-step
answer-format mix, the per-split coverage and step mix, the 80% floor, the exact
P0 step set, the clue-type and clue-reduction-form shares, the 10,000 floor, and
the 1,000-program floor.

`test_03d_clue_repair` — after the passes, a selected candidate and an
unselected candidate in the same split differ in their clue rows; the swap
does not make any row fall below its minimum, keeps every hard-row maximum,
and keeps the split task count, lowers the clue-row soft violation, and records
`repair_swaps > 0`. The final check passes.

`test_03d_repair_preserves_coverage` — the only improving swap would push a
row below its minimum, so the repair rejects it; the selection records the
residual as `infeasible` or a proposed `known_miss`, never a silent coverage
drop.

`test_03d_prompt_identity_unique` — two candidates with the same prompt identity
do not both enter the release; one is selected and the other is unselected.

`test_03d_deterministic` — the same candidate pool, seed, and policy produce the
same selected set; a changed seed changes only the tie-breaks.

`test_03d_before_04` — the selection writes the `ReleaseSelection` before any
`04` call; a missing template stops `04` and is not treated as a task to
backfill.

## Implementation map

| Contract test | Implementation |
|---|---|
| `test_03d_selects_release_from_candidate_pool` | `TestSelectsTheReleaseSampleFromTheCandidatePool`. |
| `test_03d_coverage_before_balance_before_volume` | missing. |
| `test_03d_coverage_minimum_pass` | missing. |
| `test_03d_balance_ranks_by_deficit` | missing. |
| `test_03d_release_caps` | `fitsRelease` gates on the release maximum; a dedicated test is missing. |
| `test_03d_infeasible_and_known_miss` | missing. |
| `test_03d_release_check_set` | missing. |
| `test_03d_clue_repair` | missing. |
| `test_03d_repair_preserves_coverage` | missing. |
| `test_03d_prompt_identity_unique` | missing. |
| `test_03d_deterministic` | missing. |
| `test_03d_before_04` | `TestPipelineEndToEnd` asserts the selection record exists before the release rows; a focused test is missing. |

## What this does not prove

- That a task is valid. That is
  [`03b-construct-task-definitions/README.md`](03b-construct-task-definitions/README.md).
- That the release exports. That is
  [`../../05-validate-and-export-release.md`](../../05-validate-and-export-release.md).
