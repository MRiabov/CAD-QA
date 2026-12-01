# Evaluation report

**Status:** `missing` — design contract, 2026-12-01. No report code exists yet.
The runner that produces its inputs is [`runner.md`](runner.md); the claim it
serves is [`../requirements/prd.md`](../requirements/prd.md).

This doc owns the grading handoff, the failure rule, and the report shape. The
runner never scores an answer, and the report never re-parses one.

## 1. Grading handoff

```bash
uv run python -m eval grade --run eval/runs/<run_id> \
  --release runs/run0001/releases/<release_id>/release.parquet
```

The runner shells out to `generator eval grade` once per
`responses/trial-NNN.jsonl` and writes `grades/trial-NNN.parquet`. It does not
reimplement parsing, tolerance, or `same_answer`; the grader is the only owner
of the score. A missing response line is `missing`, not an infrastructure
failure.

The join key is `task_id` plus the trial file. The attempt ledger contributes
the status and the cost; the grade contributes `correct`, `incorrect`,
`unparseable`, or `missing`.

## 2. Failure rule

The study asks where the LLM model fails, so the unit is a cell, not the overall
accuracy. A cell is a set of attempts sharing a mode and a declared task slice.

For a cell with `n` LLM model outcomes (completed plus `no_submission`,
excluding infrastructure failures):

| Success rate | Reading |
|---|---|
| `< 0.40` | strong failure |
| `0.40` to `0.70` | consistent failure |
| `>= 0.70` | not a failure |

The default trial count is 10 per task. A cell with fewer than 10 LLM model
outcomes is reported as `underpowered` and cannot enter the failure set
([`EV-05`](decisions.md)).

`correct` is the only success. `incorrect`, `unparseable`, and `missing` are
failures. The rule is applied per mode; the mode transition matrix is the
result, and the thresholds only decide which cells enter it.

### 2.1 Canary screen

A cell is first run at five trials. A cell at or above `0.70` over five trials
is not escalated: it keeps five outcomes, is reported as `not escalated`, and
does not enter the failure table. A cell below `0.70` gets five more trials and
is judged at ten. The ten-outcome requirement still applies to a failure
claim; the canary only decides where the extra trials are spent.

A dropped cell is not a pass at ten. At five trials a 4/5 result is compatible
with a true rate near `0.4`, so the report prints the five-trial interval next
to the label. The canary is a spending rule, not a result.

## 3. Cells and slices

A cell is one mode plus a task group on one of the five axes
([`../requirements/prd.md`](../requirements/prd.md#3-unit-of-analysis-and-the-five-axes)).
The declared slices are:

| Axis | Per task | Cell rule |
|---|---|---|
| `answer_meaning` | single | primary family; at least 5 tasks |
| Task target category | single | secondary; at least 5 tasks |
| `answer_format` | single | secondary; at least 5 tasks |
| Task reasoning step count | single | secondary; at least 5 tasks |
| Clue type | one per clue, a multiset | presence only, overlapping, never a disjoint cell |

A single task is also a cell, for the per-task failure list.

A cell with fewer than five tasks is descriptive and is not a family cell: even
with five trials per task, the task draw is too narrow to stand for the axis
value. The family claim uses the primary family; the other axes support it and
are reported with their intervals. A clue-type row counts tasks that contain
that clue type, so the rows overlap and do not sum to the task count.

## 4. Mode transition

Each task is paired by `task_id` across the three LLM harness modes. The report
prints a transition table per task set:

| Pattern | Reading |
|---|---|
| `no_tools` fail, `numpy` pass | Arithmetic or scripting compute is the limit. |
| `numpy` fail, `cadquery` pass | The task needs the CAD kernel, not just arithmetic. |
| `no_tools` fail, `numpy` fail, `cadquery` fail | Reasoning, entity selection, or representation; the interesting set. |
| Pass in every mode | Saturated; not evidence of a failure. |

The all-mode-fail set is the candidate reward pool. The mixed set is where the
mode change carries information. A task that fails in every mode but has a
mixed pass rate across trials is reported with its interval, not as a hard
failure, because 10 trials cannot distinguish `0.1` from `0.35`.

## 5. Open questions

- **Q1.** The release has no task-family column. Is a family axis added to the
  release, or does the study stay with the existing slices? Blocks the
  family-level failure table.
- **Q2.** Is a paired significance test part of the report, or are the cells
  reported descriptively with intervals? At 10 trials per cell, most cells are
  too small for a confirmatory test.
- **Q3.** Is a small RL demonstration in scope, or is the reward claim argued
  from determinism plus the mixed-pass-rate pool?
