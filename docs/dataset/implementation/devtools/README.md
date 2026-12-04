# Developer tools

**Status:** draft, 2026-11-21. This directory documents developer tools that are
not pipeline stages: owner-run checks, renderers, benchmarks, and doc checkers.

A tool here is not part of the release and is not imported by the generator. A
tool whose output becomes load-bearing moves into the package and gets a test
contract; it does not stay here.

## What belongs here

- tools whose output a person reads or judges: 3D scenes, sampled slices,
  review ledgers;
- benchmarks and one-off measurements that support a decision;
- repository checkers that enforce a doc or code convention.

## What does not belong here

- pipeline stage behaviour and I/O contracts: [`../pipeline/`](../pipeline/);
- release artifacts and their columns:
  [`../../requirements/release-dataset-contract.md`](../../requirements/release-dataset-contract.md);
- requirements-level decisions:
  [`../../requirements/decisions.md`](../../requirements/decisions.md);
- implementation decisions that span pipeline stages:
  [`../decisions.md`](../decisions.md).

## Conventions

- One document per tool, named after the tool.
- A tool document states: purpose, status (`planned`, `missing`, or
  `available`), invocation, inputs, outputs and where they are written, the
  human step it supports, and what it does not prove.
- Code lives under `tools/ci_cd/` when CI or pre-commit invokes it, and under
  `tools/manual-verification/` when a person runs it by hand. Neither is
  imported by the generator.
- Output is written under `runs/manual_verification/<tool>/` or another
  gitignored path. No scene cache, sample, or ledger is committed.
- A tool builds against the contracts in `docs/`, never against the code being
  replaced.
- The tool prints the inputs it used next to the output path. A scene without
  the prompt it came from is not verifiable.
- A tool that runs CadQuery over many items executes them in one process and
  imports the kernel once. A cold `import cadquery` costs seconds and hundreds
  of megabytes ([measurement
  log](../../../../plans/nov/21/performance-audit.md#measurement-log)), while a
  hand-written oracle query's geometry costs a fraction of a second, so one
  process per item pays that import once per item for no gain. Keep items
  isolated by giving each a fresh namespace and catching its failure as a row,
  and enforce the per-item deadline from the parent. The trade-off is that a
  program that corrupts the interpreter can affect the items after it:
  acceptable for checked-in, reviewed test data, not for generated programs,
  which run in the `02b` worker.

## Manual verification

A manual verification script is a tool whose check needs human judgement: is the
highlighted entity the one the clue names, does this prompt read clearly, does
this answer match the geometry. An automated check cannot make that judgement.

- One file per check, named `<verb>_<object>.py`.
- Run it by hand: `uv run python tools/manual-verification/<name>.py --help`.
- Take the dataset path and a row selector as arguments; never hardcode a run.
- A script that becomes load-bearing moves into the package and gets a test.

The one human review frontend is the [dataset browser](dataset-browser.md). It
lists, filters, and opens release tasks or gold oracles, orders the review queue
by coverage gap, shows the coverage aggregation of the queue's cells, and
records a release row's verdict in the dataset release task review ledger. The
absence and geometry residual ledgers are derived and machine-checked; the
browser shows them read-only under its `Other` menu and never asks for a verdict
on them. The [ledger carry tool](review-ledger-carry.md) seeds a new run's
ledger with rows carried from an earlier run, so a run directory boundary does
not discard a review of unchanged content.

## Tools

| Tool | What it does | Status |
|---|---|---|
| [`dataset-browser.md`](dataset-browser.md) | Lists, filters, and opens release tasks or gold oracles; orders the review queue by coverage gap, shows the review-coverage cell view, records a verdict in the task review ledger, and shows the derived absence and residual ledgers read-only. | `available` for release and gold |
| [`review-ledger-carry.md`](review-ledger-carry.md) | Copies the rows of an earlier run's task review ledger into a new run's ledger, keeping the content-addressed rows that still match, and reports the matched, inert, and defect rows. | `available` |
| [`brep-projection.md`](brep-projection.md) | Re-derives the shape-derived runtime tables from persisted BREP and compares them with the executed capture, as the `O4` determinism and cost check. | `available`; the result is a no-go (`DS-ADR-25`) |
| [`residual-sample.md`](residual-sample.md) | Draws the pinned pool sample, runs the CAD graph kernel-oracle differential, and writes the dataset release geometry residual ledger. | `available`; the `v1` sample ran, and the `v2` draw waits on the current `02c` rule set |
| [`yield-report.md`](yield-report.md) | Measures accepted definitions per program, per family, and per step count on a 50–100-program draw, and writes the construction yield report. | `available` |
| [`dev-sample.md`](dev-sample.md) | Runs the production scheduler and selection on a 500-task, 100-program sample (the pool below 100, at least 50), with a custom policy and `--add-tasks` top-up; marks the output `dev_sample`, never a release. | `contract` |
| [`reproduction.md`](reproduction.md) | Runs a defaulted three-program quickstart, the pinned 100-program dev sample, the scripted or real LLM model evaluation, a release summary, and the dataset browser on any of those outputs; fetches only the pinned CADEvolve row groups. | `available` |
| [`check-release-findings.md`](check-release-findings.md) | Recomputes a review record's release-wide numbers and, for one task, the region, direction, and program geometry behind them. | `available` |
| Don't-say checker | Enforces the glossary's Don't-say table and the identifier renames. | `available`; see [`../../../docs-conventions.md`](../../../docs-conventions.md) |
