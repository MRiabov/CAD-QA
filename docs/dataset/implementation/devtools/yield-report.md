# Yield report tool

**Status:** `available`, contract written 2026-11-28. The tool measures
construction yield for `P0-W4b`; the tests in
`tests/manual_verification/test_yield_report.py` cover the draw, the counts, the
plan-version filter, budget exhaustion, and the sample-size gate. It closes the
report half of `MC-100`; the scope constants it reports against are owned by
[`scope-constants.md`](../scope-constants.md#5-construction-yield-report).

## 1. What the tool measures

One accepted definition may fill several quota targets, so a count of filled
targets is not a count of tasks. The yield report answers the capacity question
directly: on a 50–100-program draw of real accepted graphs, how many distinct
task definitions does one construction pass over one program produce, and how
many construction attempts does one accepted definition cost?

The report informs the owner's decision about pool expansion, budget revision,
or vocabulary cut. It is not a release gate and not a pass/fail check.

## 2. Invocation

```bash
uv run python tools/manual-verification/yield_report.py \
  --run-dir runs/run0001 \
  [--sample-size 100] \
  [--sample-seed cadqa-yield-v1] \
  [--output runs/manual_verification/yield-report]
```

`--run-dir` is required. `--sample-size` defaults to 100 and must be between 50
and 100; a smaller dry run is allowed with `--allow-small-sample`, and the
report records `sample_size` so the reader sees it is below the milestone
sample. `--sample-seed` defaults to `cadqa-yield-v1`. `--output` defaults to
`runs/manual_verification/yield-report/<run_id>/`.

The tool prints the run id, plan version, sample size, pool hash, and output
path before it exits.

## 3. Inputs

- `<run_dir>/run.json` for `run_id`, `implementation_scope`, the component
  versions, and the `scope_constants` file hash;
- `<run_dir>/03a-allocate-task-quotas/parts/` for the `TaskQuotaPlan` rows,
  including `plan_version`, `family_assignment`, `program_census`, and the
  release and candidate targets;
- `<run_dir>/03b-construct-task-definitions/parts/` for accepted
  `TaskDefinition` rows and their `provenance.plan_version` and
  `constructor_version`;
- `<run_dir>/03b-construct-task-definitions/failures/` for rejection counts and
  the target ledger for attempt counts;
- `<run_dir>/02c-build-cad-graph/parts/` only to confirm that a sampled program
  has an accepted graph.

A sampled program with no accepted graph is not in the sample: the sample is
drawn from the accepted graph set in the run, not from the selected pool. The
report's `pool_sha256` is the hash of that graph set.

## 4. Draw

The sample is 50–100 accepted graphs, drawn uniformly without replacement from
the run's accepted graph set:

```text
order = sort by sha256(utf8(sample_seed) || utf8(program_sha256)) ascending
draw  = first sample_size programs
```

The report records `sample_seed`, `pool_sha256`, `pool_size`, `sample_size`, and
`sample_kind` (`census` when every accepted graph is drawn). The draw is
reproducible from those fields.

## 5. What is counted

`accepted_definitions` counts distinct accepted `task_id` values in the
committed `03b` parts for the sampled programs at the plan version, after the
scheduler's overfill rule. A definition whose `provenance.plan_version` differs
is not counted: it was produced under a different plan and is not this pass's
output.

`attempt_count` is the construction attempt count the target ledger records for
the same `(family, task_reasoning_step_count)` groups and plan version. A
`budget_exhausted` program is one whose pass recorded a `construction_deficit`
with a stop detail (`attempt_gate`, `search_budget`,
`answer_candidates_exhausted`, or `no_cover`); its accepted count is a lower
bound, and the report says so.

The report computes:

```text
yield_per_program          = accepted_definitions / programs_attempted
attempts_per_accepted_task = attempt_count / accepted_definitions
group_yield                = accepted_definitions / programs_attempted
                             for one (family, task_reasoning_step_count)
```

A zero accepted count makes `attempts_per_accepted_task` null, not infinity. A
group with zero programs is omitted.

## 6. Output

The tool writes `report.json` at the output path with the schema in
[`scope-constants.md` §5](../scope-constants.md#5-construction-yield-report). It
writes atomically. The report is a run measurement, not a release file; `05`
does not read it and the release does not copy it.

## 7. Test contract

The tool's tests live in `tests/manual_verification/`:

- `test_yield_report_draw` — a synthetic accepted-graph set draws the recorded
  number of distinct programs in the recorded order, and the same seed
  reproduces the draw.
- `test_yield_report_counts` — two definitions for one program and one for a
  second give `yield_per_program = 1.5`, `group_yield` per family, and
  `attempts_per_accepted_task` from the ledger's attempt count.
- `test_yield_report_plan_version_filter` — a definition from an older plan
  version is not counted, and the report records the plan version it counted.
- `test_yield_report_budget_exhaustion` — a program with a construction stop
  detail is marked `budget_exhausted`, and the report does not call its accepted
  count final.
- `test_yield_report_sample_size` — a sample below 50 without
  `--allow-small-sample` exits non-zero and writes no report.

The tests use synthetic definition, ledger, and plan rows; they do not run
`03b`.

## 8. What this does not prove

- That the full release reaches 10,000 tasks. It gives the measured yield the
  owner uses to decide.
- That the sample is representative beyond the accepted graph set and seed.
- That a budget is the right budget. It reports against the scope-constants
  revision it names.
