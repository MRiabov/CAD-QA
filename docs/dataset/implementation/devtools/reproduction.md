# Reproduction CLI

**Status:** `available`, 2026-12-03.

**Purpose:** run the dataset generator and the LLM model evaluation from a
short, defaulted command, so a reviewer can reproduce the work without staging
ten environment variables or downloading the 508 MB CADEvolve cache.

The tool is
[`tools/manual-verification/reproduce.py`](../../../../tools/manual-verification/reproduce.py).
The step-by-step walkthrough is
[`tools/manual-verification/configuration-manual.md`](../../../../tools/manual-verification/configuration-manual.md).
This document owns the tool contract; the walkthrough owns the commands a
person types.

## Invocation

```bash
uv sync --extra cadquery --extra eval
uv run python tools/manual-verification/reproduce.py quickstart
uv run python tools/manual-verification/reproduce.py dev-sample
uv run python tools/manual-verification/reproduce.py eval --release <release.parquet>
uv run python tools/manual-verification/reproduce.py review --run <run_dir>
uv run python tools/manual-verification/reproduce.py verify --run <run_dir>
```

Every command has a default for every input. `--help` lists the overrides.

## Commands

| Command | What it does | Network | Wall time |
|---|---|---|---|
| `quickstart` | Runs `01a`–`05` on the committed three-program fixture pool, writes the prompt-only view, and runs the scripted LLM evaluation on five tasks. | none | about one minute |
| `dev-sample` | Runs `01a`–`05` in `--dev-sample` mode over the pinned 100-program CADEvolve slice and the 500-task target. | Hugging Face range reads, about 25 MB | about eight minutes on a 4-job host with a cold cache; about 16 minutes for the full-pool path with `03c` expansion rounds, or about 10 minutes with `02b`/`02c` warm |
| `eval` | Runs the Python evaluation runner against a release. The scripted provider is the default; `--provider openai` uses an OpenAI-compatible endpoint and the key in the named environment variable. | none for scripted; the endpoint for openai | minutes for the scripted provider; the LLM model's latency for openai |
| `review` | Serves a run or an exported release in the dataset browser, deriving the CAD graph, support table, ledgers, and the reproduction's evaluation runs from the input. | none | until stopped with Ctrl-C |
| `verify` | Reads a run or release and prints the counts, split, answer-format, and task-reasoning-step distributions. Exits 1 on an empty table, duplicate task ids, or a manifest count that disagrees with the table. | none | seconds |
| `prepare-pool` | Owner-only: slices a local CADEvolve cache to a run's selected programs, writes the pinned manifest and the small pool, and prints the Hugging Face upload command. | none | seconds after the cache is local |

## Inputs

The `quickstart` command reads only committed fixtures:

- [`pipeline-pool.json`](../pipeline/testing/fixtures/pipeline-pool.json), the
  three-program fixture pool;
- [`release-checks-skeleton.yaml`](../pipeline/testing/fixtures/release-checks-skeleton.yaml),
  the check policy with no check rows;
- [`coverage-fixtures.json`](../pipeline/testing/fixtures/coverage-fixtures.json),
  the coverage fixture set;
- the policy files under `generator/config/`.

It is a real three-program run, not an oracle and not a release: it writes the
tasks the generator produced, and nothing in it is a hand-verified expected
record. An oracle is a checked-in expected record a checker compares against,
and the generator never reads it
([`oracles/README.md`](../pipeline/testing/oracles/README.md#what-an-oracle-is)).

The `dev-sample` command reads
[`dev-sample-pool.json`](../../../../tools/manual-verification/repro/dev-sample-pool.json),
which pins 100 programs to the CADEvolve Parquet cache at Hugging Face revision
`8add14c5e069c73a1aa5c1449ae24c00278d3e0f`. Each row names its Parquet row
group, so the tool fetches only the 93 row groups that hold the selection
instead of the whole file. The selected program text is checked against the
pinned `normalized_source_code_hash`; a moved upstream revision stops the run
instead of producing a different sample. A reviewer can pass a local pool with
`--pool`, or a small uploaded pool with `--pool-repo`.

## Outputs

Every command writes under
`runs/manual_verification/reproduction/<command>/` unless `--out` names another
directory:

```text
quickstart/
  generator                  built generator binary
  inputs/
    cadevolve_sources.parquet
    selection-policy.yaml
    coverage-fixtures.json
  runs/run0001/              the run directory
  prompt-only.parquet
  eval/                      the evaluation run, grades, and report
dev-sample/
  generator
  inputs/cadevolve_sources.parquet
  runs/run0001/
eval/
  generator
  prompt-only.parquet
  eval/
```

The dev sample uses the shared cache under `runs/cache/`; `--no-cache` disables
it. `runs/` is gitignored; the tool never writes an artifact into the tracked
tree.

## Review

`review` is the reading surface for every other command's output. It starts the
[dataset browser](dataset-browser.md) on a run or an exported release and prints
the URL. Both inputs carry release tasks; a gold record is not a review input,
and the browser's own `--oracles` mode serves the oracle workflow instead.

```bash
uv run python tools/manual-verification/reproduce.py review --run <run_dir>
uv run python tools/manual-verification/reproduce.py review --release <release_dir>
```

Without an input flag it opens the most recently written run under
`runs/manual_verification/reproduction/`. `quickstart`, `dev-sample`, and `eval`
therefore print a ready-to-paste `review_command` in their JSON summary, so the
path from a finished command to the review is one copy. `--open` opens the URL
once the server is listening, and `--port` moves it off the default 8765.

The command derives the paths the browser otherwise asks for:

- `--graph` from `<run_dir>/02c-build-cad-graph/parts`, so a run with a CAD
  graph colours the clue-bound entities and labels the clues;
- `--eval-run` from the `<output>/eval` directory and its one-level
  subdirectories that the same reproduction output wrote, plus the shared
  `runs/manual_verification/reproduction/eval/eval` directory that the default
  `eval` output writes, so the eval trace pane opens beside the tasks;
- the definitions, support table, absence and residual ledgers, target ledger,
  and release selection from the run directory, through the browser's own
  defaults. A run or release outside a reproduction output opens with only the
  input; the browser's direct flags add those paths when they live elsewhere.

`--eval-run` adds or overrides evaluation runs. `--web-dist` and `--cache-dir`
move the built app and the scene cache. When `dataset-browser/dist` is missing,
the command installs the app's dependencies when they are absent and builds it
with `pnpm`; `--no-build` serves the API without building, and a missing `pnpm`
stops with the build command to run.

The browser runs no pipeline stage and no evaluation. It reads the row set,
executes the served program to tessellate its final solid state, caches one
scene per program and definition, and appends a release row's verdict to the
run's task review ledger. The evaluation run stays the `eval` command's output;
the eval trace pane only reads it. The browser's own document owns the views and
the ledger rule.

## What it does not prove

- A dev sample is not a release. Its manifest mode is `dev_sample`, its check
  policy is the dev policy, and the release counts are far below a release.
- A sliced pool is not the full CADEvolve pool. The initial selection is the
  same 100 programs, but `03a` spreads the task target over those 100 instead of
  the full pool, and `03c` has no supplemental programs to request. The pinned
  sample is a self-contained 100-program dev sample; its plan, task counts,
  external dataset manifest hash, `run_id`, and `release_id` differ from the
  recorded full-pool run. The selected programs and the dataset pipeline stages
  are the reproducible claim. Pass the full cache with `--pool` for the exact
  run.
- The scripted provider does not answer the questions. It proves the runner,
  the ledger, the responses file, the grader handoff, and the report writer.
  A real score needs `--provider openai`.
- The tool does not train or fine-tune an LLM model.

## Test

[`tests/manual_verification/test_reproduce.py`](../../../../tests/manual_verification/test_reproduce.py)
covers the fixture input builder, the split choice, the pinned manifest, the
command-line defaults, and the review target and browser argument derivation.
The tests do not run CadQuery; the quickstart command is the end-to-end check.
