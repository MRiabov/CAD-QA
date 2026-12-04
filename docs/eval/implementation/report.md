# Evaluation report

**Status:** `exists` — report builder and unit tests, 2026-12-03. The runner
that produces its inputs is [`runner.md`](runner.md); the claim it serves is
[`../requirements/prd.md`](../requirements/prd.md).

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
`unparseable`, or `missing`. The ledger decides the denominator: a grade
`missing` is excluded when the ledger's terminal status is
`infrastructure_failure`; a missing line from a `no_submission` is an LLM model
outcome and stays in the denominator.

## 2. Failure rule

The study asks where the LLM model fails, so the unit is a cell, not the overall
accuracy. A cell is a set of attempts sharing a mode and a declared task slice.

A cell's rate is the mean of its per-task rates, because the task is the
sampling unit and the trials only pin each task's own rate. The outcome count is
reported separately.

For a cell with `n` LLM model outcomes (completed plus `no_submission`,
excluding infrastructure failures):

| Success rate | Reading |
|---|---|
| `< 0.40` | strong failure |
| `0.40` to `0.70` | consistent failure |
| `>= 0.70` | not a failure |

The default trial count is 10 per task. A cell with fewer than five tasks or
fewer than ten LLM model outcomes is reported as `underpowered` and cannot enter
the failure set ([`EV-05`](decisions.md), [`EV-11`](decisions.md)).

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

A cell is one mode plus a declared slice
([`../requirements/prd.md`](../requirements/prd.md#3-unit-of-analysis-and-the-slices)).
The declared slices are:

| Slice | Per task | Cell rule |
|---|---|---|
| Clue predicate / clue operation | a multiset, one per predicate and reference condition | primary analysis; at least 5 tasks contain it |
| `answer_meaning` | single | projection; at least 5 tasks |
| `answer_format` | single | projection; at least 5 tasks |
| Task reasoning step count | single | projection; at least 5 tasks |
| Task target category | single | coverage only; not a failure cell |
| Clue type | one per clue, a multiset | presence/diagnostic; overlapping, never a disjoint cell |

The predicate/operation slice needs the clue-operation multiset. The release
carries `clue_operations` beside `clue_types` and
`clue_reduction_form_profile`, so the report reads that column; the prompt-only
view and the runner never carry it. A legacy release without the column reports
the slice as missing.

A single task is also a cell, for the per-task failure list.

A task is a multiset of predicates, so a predicate or operation row counts the
tasks that contain it and the rows overlap; they do not sum to the task count.
A predicate failure is a consistency diagnostic, not an identified cause,
because one task carries several predicates. The single-valued slices are
projections of the same rows: a result on one is a projection result, not a
family result. `target_category` is coverage and is not a failure cell.

A cell with fewer than five tasks is descriptive and is not a slice cell: even
with five trials per task, the task draw is too narrow to stand for the slice
value. The primary analysis uses the predicate/operation slices; the projections
support it and are reported with their intervals.

## 4. Mode transition

Each task is paired by `task_id` across the three LLM harness modes. A task
passes a mode when its per-task rate is at least `0.5`; a task with no outcomes
in a mode is `unknown`. The report prints a transition table per task set:

| Pattern | Reading |
|---|---|
| `no_tools` fail, `numpy` pass | Arithmetic or scripting compute is the limit. |
| `numpy` fail, `cadquery` pass | The task needs the CAD kernel, not just arithmetic. |
| `no_tools` fail, `numpy` fail, `cadquery` fail | Reasoning, entity selection, or representation; the interesting set. |
| Pass in every mode | Saturated; not evidence of a failure. |

The all-mode-fail set is the mixed-pass-rate pool: its tasks are hard in every
mode, and those with a mixed pass rate across trials are where the pass rate
carries signal. The mixed set is where the mode change carries information. A
task that fails in every mode but has a mixed pass rate across trials is
reported with its interval, not as a hard failure, because 10 trials cannot
distinguish `0.1` from `0.35`.

`report.json` carries `run_ids`, `generated_at`, the cells, the transition rows,
total tasks, outcomes, and correct, and the summed cost.

## 5. Resolved questions

No open questions remain.

- **Q1.** The release does not add a task-family column; the analysis unit is
  the predicate/operation slice, with the single-valued slices as projections.
  **Resolved 2026-12-03.**
- **Q2.** The report stays descriptive with intervals; there is no paired
  significance test in this cut, because 10 trials per cell is too small for a
  confirmatory test. **Resolved 2026-12-03.**
- **Q3.** No RL demonstration; the reward claim is the pass rate over the
  mixed-pass-rate pool. **Resolved 2026-12-03.**
