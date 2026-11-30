<!-- dont-say: allow-file -->

# W6b release-check pass over a real release, 2026-11-30

**Status:** review record, 2026-11-30. It records what the production
`release-checks.yaml` reports over the current-rule-set run and the largest
earlier run, and why `05` refuses both. Run state is repository-external, so
the runs are named rather than committed.

## Runs

The primary run is today's current-rule-set pass; the second is the larger
earlier pass, kept because its task count is closer to the release target.

| Run | Tasks | Accepted graphs | Check rows | Enforced misses |
|---|---:|---:|---:|---:|
| `runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002` | 6,803 | 1,216 | 172 | 51 |
| `runs/manual_verification/w5-plan-full-pool/runs/run0007` | 8,132 | 1,214 | 168 | 48 |

Both are `p0` scope and use `generator/config/release-checks.yaml`. The replay
`TestReplay05FullOverPoolRun` runs the whole `05` stage into a temporary release
root; `TestReleaseChecksOverPoolRun` names every enforced miss.

```bash
CADQA_W6B_RUN_DIR=runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002 \
  (cd generator && go test -count=1 \
    ./internal/stages/05-validate-and-export-release/ \
    -run 'TestReleaseChecksOverPoolRun|TestReplay05FullOverPoolRun' -v)
```

## Result

A miss is one report row whose rule does not hold. One check emits several rows
when it is scoped per step count, per split, or per dimension value, so the miss
count is not a check count.

| Check | run0002 | run0007 | What the check means |
|---|---:|---:|---|
| `answer_format_step_mix` | 12 | 10 | At each step count, every answer format's share is between 0.5x and 2x its reference share. |
| `test_step_share` | 5 | 5 | The test split's step-count mix follows the release step-share target. |
| `step_share` | 5 | 5 | The release's step-count mix follows `task_reasoning_step_share`. |
| `target_category_coverage` | 5 | 3 | At each step count, every supported target category appears. |
| `answer_meaning_coverage` | 4 | 3 | At each step count, every supported answer meaning appears. |
| `test_answer_format_share_range` | 3 | 4 | In the test split, each answer format is inside the min/max share range. |
| `clue_type_coverage` | 3 | 2 | At each step count, every supported clue type appears, and no unsupported one does. |
| `answer_format_share_range` | 3 | 4 | In the release, each answer format is inside the min/max share range. |
| `answer_format_coverage` | 3 | 3 | At each step count, every supported answer format appears. |
| `test_target_category_coverage` | 1 | 1 | The test split contains every supported target category. |
| `test_clue_type_coverage` | 1 | 1 | The test split contains every supported clue type. |
| `test_answer_meaning_coverage` | 1 | 1 | The test split contains every supported answer meaning. |
| `test_answer_format_coverage` | 1 | 1 | The test split contains every supported answer format. |
| `steps_three_or_more_share` | 1 | 1 | At least 80% of tasks have three or more steps. |
| `step_count_range_p0` | 0 | 1 | The release's step set is exactly `{1,2,3,4,5}`. |
| `release_task_count` | 1 | 1 | The release has at least 10,000 tasks. |
| `extraction_capability_coverage` | 1 | 1 | Every declared P0 capability cell is realized by an accepted graph. |
| `clue_reduction_form_coverage` | 1 | 1 | At each step count, every supported clue reduction form appears. |

`05` refuses both releases at the check gate and writes no manifest. That is
the contract working: the rows are the owner's known-miss or replan input, not
a reason to bypass the gate.

## Evidence on the run0002 release rows

These spot checks come from the release table and the `03a` support table, not
from the report:

- 6,803 tasks: below the 10,000 floor.
- Step counts: `{1: 1192, 2: 1167, 3: 3415, 4: 850, 5: 179}`. The step mix is
  far from the policy target, although step 5 is present.
- Answer formats: `number` 3,301 / 6,803 = 48.5%, above the 25% cap;
  `coordinate` 1,320 (19.4%), `multiple_choice` 1,154 (17.0%), `integer` 1,028
  (15.1%); `boolean` and `bounding_box` have zero tasks.
- `provenance` clue rows appear at step 2 in all three splits (105 train, 24
  validation, 30 test), but the P0 support table has no `provenance` clue-type
  row, so the constructor emitted a P1 clue under P0 scope. `relation` rows at
  step 5 (81 train, 21 validation, 24 test) are the same defect.
- The six declared derived capability cells are absent from every accepted
  graph's completeness report.
- The test split has 1,016 tasks and step mix
  `{1: 178, 2: 178, 3: 511, 4: 117, 5: 32}`; the per-split rows name its gaps.

For comparison, `run0007` has 8,132 tasks and no step-5 task; `number` is
4,241 / 8,132 = 52% and `coordinate` is 2,136 / 8,132 = 26%. The same class of
gaps appears, with `step_count_range_p0` as an extra miss.

## Why this is not a W6b defect

The checks measure the release the policy names. Both runs are partial plan
passes, not release candidates: they are below the task floor, their answer
format and step mixes are far from the policy targets, and they predate the
constructor's coverage and derived-capability fixes. The check code is expected
to report those facts, and `05` is expected to refuse export. Closing the W6b
pass condition needs a release-ready run or the owner's `known_misses`
document; it is not a reason to relax the checks.

## What this does not prove

- That a future release passes. The check report is data.
- That the review gate passes. That is `P0-W6c`.
- That the `--from 05` CLI path works. At the time of this replay the
  orchestrator refused the `full` validation mode until the W6c review gate;
  `P0-W6c` later removed that refusal, and this replay calls the same `05` entry
  point directly with the run's recorded inputs.
