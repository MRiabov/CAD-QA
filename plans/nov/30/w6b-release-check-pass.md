<!-- dont-say: allow-file -->

# W6b release-check pass over run0007, 2026-11-30

**Status:** review record, 2026-11-30. It records what the production
`release-checks.yaml` reports over the largest available real release and why
`05` refuses it. The release is repository-external state, so the run is named
rather than committed.

## Run

- Run directory:
  `runs/manual_verification/w5-plan-full-pool/runs/run0007`
- Release: `release/current` (8,132 tasks, 1,214 accepted graphs)
- Implementation scope: `p0`
- Production policy: `generator/config/release-checks.yaml`
- Replay: `TestReplay05FullOverPoolRun`, which runs the whole `05` stage into a
  temporary release root and asserts the check gate refuses the release with no
  manifest
- Check evaluator: `TestReleaseChecksOverPoolRun`, which names every enforced
  miss

```bash
CADQA_W6B_RUN_DIR=runs/manual_verification/w5-plan-full-pool/runs/run0007 \
  (cd generator && go test -count=1 \
    ./internal/stages/05-validate-and-export-release/ \
    -run 'TestReleaseChecksOverPoolRun|TestReplay05FullOverPoolRun' -v)
```

## Result

The policy emits **168 report rows and 48 enforced misses across 18 checks**.
A miss is one report row whose rule does not hold. One check emits several rows
when it is scoped per step count, per split, or per dimension value, so 48
misses do not mean 48 checks.

`05` therefore refuses the release at the check gate and writes no manifest.
That is the contract working: the rows are the owner's known-miss or replan
input, not a reason to bypass the gate.

| Check | Miss rows | What the check means |
|---|---:|---|
| `answer_format_step_mix` | 10 | At each step count, every answer format's share is between 0.5x and 2x its reference share. |
| `test_step_share` | 5 | The test split's step-count mix follows the release step-share target. |
| `step_share` | 5 | The release's step-count mix follows `task_reasoning_step_share`. |
| `test_answer_format_share_range` | 4 | In the test split, each answer format is inside the min/max share range. |
| `answer_format_share_range` | 4 | In the release, each answer format is inside the min/max share range. |
| `target_category_coverage` | 3 | At each step count, every supported target category appears. |
| `answer_meaning_coverage` | 3 | At each step count, every supported answer meaning appears. |
| `answer_format_coverage` | 3 | At each step count, every supported answer format appears. |
| `clue_type_coverage` | 2 | At each step count, every supported clue type appears, and no unsupported one does. |
| `test_target_category_coverage` | 1 | The test split contains every supported target category. |
| `test_clue_type_coverage` | 1 | The test split contains every supported clue type. |
| `test_answer_meaning_coverage` | 1 | The test split contains every supported answer meaning. |
| `test_answer_format_coverage` | 1 | The test split contains every supported answer format. |
| `steps_three_or_more_share` | 1 | At least 80% of tasks have three or more steps. |
| `step_count_range_p0` | 1 | The release's step set is exactly `{1,2,3,4,5}`. |
| `release_task_count` | 1 | The release has at least 10,000 tasks. |
| `extraction_capability_coverage` | 1 | Every declared P0 capability cell is realized by an accepted graph. |
| `clue_reduction_form_coverage` | 1 | At each step count, every supported clue reduction form appears. |

## Evidence on the release rows

These spot checks come from the release table and the `03a` support table, not
from the report:

- 8,132 tasks: below the 10,000 floor.
- Step counts: `{1: 924, 2: 1304, 3: 4254, 4: 1650}`, so step 5 is absent and
  the step mix is far from the policy target.
- Answer formats: `number` 4,241 / 8,132 = 52%, above the 25% cap;
  `coordinate` 2,136 / 8,132 = 26%; `boolean` and `bounding_box` have one task
  each.
- `provenance` clue rows appear at step 2 in all three splits, but the P0
  support table has no `provenance` clue-type row, so the converter emitted a
  P1 clue under P0 scope.
- The six declared derived capability cells are absent from every accepted
  graph's completeness report.
- The test split has 1,198 tasks and its own step mix
  `{1: 136, 2: 189, 3: 626, 4: 247}`; the per-split rows name its gaps.

## Why this is not a W6b defect

The checks measure the release the policy names. This run is a partial W5 plan
pass, not a release candidate: it is below the task floor, has no five-step
task, and predates the constructor's coverage fixes. The check code is expected
to report those facts, and `05` is expected to refuse export. Closing the W6b
pass condition needs a release-ready run or the owner's `known_misses`
document; it is not a reason to relax the checks.

## What this does not prove

- That a future release passes. The check report is data.
- That the review gate passes. That is `P0-W6c`.
- That the `--from 05` CLI path works. The orchestrator still refuses the
  `full` validation mode until the W6c review gate; this replay calls the same
  `05` entry point directly with the run's recorded inputs.
