# BREP projection tool

**Status:** `available`, contract written 2026-11-28 and run on the full
`P0-W3a` slice the same day. The result is a no-go for the projection
([`DS-ADR-25`](../decisions.md#ds-adr-25--a-persisted-shape-does-not-re-project-the-runtime-capture)).
The tool is the determinism and cost check for `O4` of
[`extraction-rerun-optimization.md`](../../../../plans/nov-28/extraction-rerun-optimization.md#4-work-items).
It does not change a pipeline stage; it measures whether a state's persisted
shape can stand in for the executed shape in the shape-derived runtime tables.

## 1. What the tool measures

`02b` captures a state by executing the program and reading the live OCC shape.
If the shape itself were persisted, a later extraction revision could re-derive
the shape-derived tables from the persisted shape without executing the program.
The plan's cost objection is already answered: a final state's BREP is 29–577 KB
raw, 3.8–51.8 KB at zstd-19, with 5–29 ms write and 1.2–13 ms read.

The remaining question is determinism. The tool answers it:

- export every solid state of a program to BREP, read each BREP back, and
  re-derive the shape-derived runtime tables with the same capture functions the
  `02b` worker uses;
- compare each re-derived table, row for row, against the tables the same
  execution produced;
- record the write and read time, the raw and compressed size, and the per-table
  result.

A table that differs is a no-go for the projection. The tool reports the first
differing row and the field that differs; it is a measurement, not a pass/fail
check, so it does not exit non-zero on a difference.

**Measured result, 2026-11-28.** On the full `P0-W3a` slice, 99 programs passed
the AST extractor and 95 executed and re-projected; 85 of the 95 produced at
least one different table and 10 matched. `runtime_pair_distances` differed in
72 programs, `runtime_states` in 52, `runtime_effects` in 45, `runtime_regions`
in 39, `runtime_point_probes` in 22, and `runtime_entities` and
`runtime_topology` in 18 each. One program failed re-projection because its
region boolean difference produced no solid. The run wrote 1,306 state BREPs,
30.3 MB raw and 6.18 MB at zstd-19, in 2.4 s of write and 1.3 s of read. The
cost is affordable: a clean 5-program run measured 69 state BREPs at 1.56 MB
raw and 0.30 MB compressed, 75 ms of write and 38 ms of read, and the
full-slice timing totals are an upper bound because another extraction ran
concurrently. The round-trip is not byte-identical
([`DS-ADR-25`](../decisions.md#ds-adr-25--a-persisted-shape-does-not-re-project-the-runtime-capture)).

## 2. Invocation

```bash
uv run python tools/manual-verification/brep_projection.py \
  --run-dir runs/manual_verification/p0-w3a-slice/runs/run0004 \
  [--limit 100] \
  [--program-id cadqaprog:<sha256>] \
  [--output runs/manual_verification/brep-projection/<run_id>]
```

`--run-dir` is required and is a run directory that has completed `02a` and
`02b`. `--limit` defaults to every AST-accepted program in the run and is for a
dry run. `--program-id` selects one program and may be repeated. `--output`
defaults to `runs/manual_verification/brep-projection/<run_id>/`.

The tool prints the run id, the program count, and the output path before it
writes the report.

## 3. Inputs

- `<run_dir>/run.json` for `run_id`, `run_number`, `implementation_scope`, the
  component versions, and the policy hashes;
- `<run_dir>/01d-normalize-programs/parts/*.parquet` for the normalized program
  rows (`program_id`, `program_sha256`, `normalization_version`,
  `canonical_text`);
- `<run_dir>/02a-extract-cadquery-ast/parts/*/ast_program.parquet` for the AST
  rows; the tool reads `ast_status`, `ast_schema_version`, and `ast_json`
  exactly as `02b` does;
- `generator/config/scope-constants.yaml` for the five runtime constants and the
  version in the manifest.

The tool does not read the `02b` parts: it compares the re-projection against
the execution it performs in the same process, so a stale or mixed-vintage part
cannot make the check pass or fail.

## 4. What is re-projected

A state's BREP is written for every operation whose AST row is state-producing
and whose value is a solid state, the same predicate `02b` uses. The tool
re-derives, in the same order `02b` emits them:

- `runtime_states`, `runtime_entities`, and `runtime_topology` from
  `capture_entities`, `capture_topology`, and the state row;
- `runtime_effects`, including `volume_change`;
- `runtime_regions` from each effect's before and after state shapes;
- `runtime_point_probes` for the bindable states;
- `runtime_pair_distances` from the re-derived entities and lookup.

`runtime_workplanes`, `runtime_selectors`, `runtime_profile_areas`, and
`runtime_recordings` are execution-bound: they depend on the fluent chain and
the sketch, not on the solid shape. The report lists them as `execution_bound`
and does not compare them.

The report recomputes the `02b` `runtime_hash` over the re-projected material
and compares it with the executed row's hash. That is the same hash the release
identity uses, so a matching hash plus per-table equality is the determinism
claim; a matching hash alone is not, because it would hide two compensating
differences.

## 5. Output

The tool writes `report.json` at the output path, atomically:

- `run_id`, `run_number`, `implementation_scope`, `generator_versions`;
- `programs_attempted`, `programs_compared`, `programs_failed`,
  `programs_skipped`;
- `tables`: one entry per runtime table with `status` (`identical`, `differs`,
  or `execution_bound`) and `rows`;
- `brep`: total raw bytes, total zstd-19 bytes when `zstandard` is importable,
  `write_ms` and `read_ms` totals and per-program values;
- `first_difference`: `program_id`, `table`, `row_index`, `field`, `executed`,
  and `re_projected`, or null.

It writes the exported BREPs under `<output>/brep/<program_sha256>/<state>.brep`
so a failing row can be replayed. BREPs are measurements, not artifacts; the
output path is under `runs/manual_verification/` and is not committed.

## 6. Test contract

The tool's tests live in `tests/manual_verification/`:

- `test_brep_projection_identical` — a program in the fixture slice re-projects
  every shape-derived table identically and reports a matching `runtime_hash`;
- `test_brep_projection_reports_a_difference` — a deliberately perturbed BREP
  (or a stubbed read-back shape) produces `status: differs` with the first
  differing row and field, and the tool still exits zero;
- `test_brep_projection_skips_rejections` — an AST-rejected or
  execution-rejected program is counted in `programs_skipped`, not compared;
- `test_brep_projection_output_schema` — the report has every field in §5 and
  writes atomically.

The tests do not run the full 100-program slice; they use one small program and
a synthetic rejection row.

## 7. What this does not prove

- That every program in the pool round-trips. It measures the programs the
  invocation names; the `P0-W3a` slice is the iteration pass.
- That a later OCP version reads the BREP identically. A BREP is
  kernel-version-bound, so the execution key must include the OCP version, and a
  kernel bump is a full execution pass.
- That the shape-derived set is complete for a future revision. A new
  shape-derived table or column is a new comparison; the tool lists what it
  compares.
- That selectors, workplanes, or profile areas may be re-projected. They are
  execution-bound and the tool says so.
