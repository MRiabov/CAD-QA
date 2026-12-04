# CAD-QA configuration manual

**Status:** working reference, 2026-12-03. This is the human walkthrough for
reproducing the CAD-QA dataset and the LLM model evaluation. It is written for a
reviewer who has the repository and wants the shortest path from a clean
checkout to the artifacts. The tool contract is
[`docs/dataset/implementation/devtools/reproduction.md`](../../docs/dataset/implementation/devtools/reproduction.md);
the run contract is
[`docs/dataset/implementation/run-contract.md`](../../docs/dataset/implementation/run-contract.md).

Everything below is one command. Run every command from the repository root.
The tool fills in the policy paths, seeds, shard count, fixture paths, and
output directories, and prints the artifacts it wrote. Generation and evaluation
are command-line steps; the read-only reading surface for their output is the
[dataset browser](../../docs/dataset/implementation/devtools/dataset-browser.md),
started with `review`.

---

## 0. What you can reproduce

| Path | What it runs | Needs | Time |
|---|---|---|---|
| Quickstart | A real three-program run of the whole pipeline, then the scripted LLM evaluation on five tasks. Not an oracle and not a release. | Nothing beyond the install. No network, no API key. | About one minute. |
| Dev sample | The production scheduler and task constructor on a pinned 100-program slice, 500-task target. | About 25 MB from Hugging Face. | About 8 minutes on a 4-job host with a cold cache; about 16 minutes for the full-pool path. |
| LLM model evaluation | The Python evaluation runner on a release, with the scripted provider or a real OpenAI-compatible endpoint. | A release; for a real LLM model, an API key. | Minutes for the scripted provider; the LLM model's latency for a real run. |
| Review | The dataset browser on a run or an exported release. | A run or release from one of the paths above. | Until stopped with Ctrl-C. |
| Verify | A read-only structural summary of a run or release. | A run or release directory. | Seconds. |

The full 10,000-task release is a production run, not a reviewer run. It is
described in [section 8](#8-the-production-release) and is not part of the
one-command path.

---

## 1. Requirements

| Component | Version | Why |
|---|---|---|
| Python | 3.12 | The worker and the evaluation runner. |
| Go | 1.27.4 | The generator binary. The tool builds it. |
| CadQuery | 2.8.0 | `02b` execute CadQuery. |
| OCP | 7.8.0 | CadQuery's kernel. |
| `uv` | current | The repository's Python environment. |

The repository's `uv.lock` pins the Python packages. The tool records the
versions it observed in the run manifest; a different CadQuery or OCP version is
a different `02b` execution environment, and the run recomputes those units.

## 2. Install

From the repository root:

```bash
uv sync --extra cadquery --extra eval
```

`cadquery` installs the CAD kernel. `eval` installs the evaluation runner's
client and sandbox. The default install has neither, so a run without this step
stops at the first `02b` worker request with an import error.

The tool builds the generator with `go build` on its first run and caches the
binary under the output directory. If Go is not on `PATH`, build once and pass
`--generator`:

```bash
(cd generator && go build -o /tmp/cadqa-generator .)
uv run python tools/manual-verification/reproduce.py quickstart --generator /tmp/cadqa-generator
```

The generator starts its Python worker with `CADQA_PYTHON` when it is set, and
otherwise with the repository virtual environment. The tool sets
`CADQA_PYTHON` to the interpreter that runs it, so a worktree without its own
`.venv` still uses the environment you installed.

---

## 3. Step 1 — quickstart run

```bash
uv run python tools/manual-verification/reproduce.py quickstart
```

This is the first command to run after the install. It runs the whole pipeline
on three real CADEvolve programs, writes the prompt-only view, and runs the
scripted LLM evaluation on five tasks.

It is a trial run, not an oracle and not a release. An oracle is a checked-in
expected record that a person verifies and a checker compares against; the
generator never reads one. The quickstart produces the tasks itself, live, from
the committed three-program fixture pool, so it shows that every pipeline stage
runs and gives a real task set to open in the browser. Whether the tasks are
good is what the gold oracles and the dev sample are for.

What it produces under `runs/manual_verification/reproduction/quickstart/`:

```text
generator
inputs/cadevolve_sources.parquet
inputs/selection-policy.yaml
inputs/coverage-fixtures.json
runs/run0001/                      the run directory
prompt-only.parquet                25 rows
eval/                              attempts, responses, grades, report.json
```

The quickstart's release has 25 rows and 5 failure rows. All 25 rows are in the
`train` split: the two program families in the exported rows both landed there,
and the split rule keeps a family in one split. The scripted provider submits a
fixed answer, so the report is `underpowered` with a 0.0 pass rate; that is
expected.
The point of the quickstart is that the runner, the ledger, the responses file,
the grader, and the report writer all complete.

The quickstart uses the skeleton check policy
([`release-checks-skeleton.yaml`](../../docs/dataset/implementation/pipeline/testing/fixtures/release-checks-skeleton.yaml)),
which has no check rows. It exports a release table without running the
production release checks. That is deliberate: three programs cannot meet a
10,000-task release, and the quickstart proves the mechanics, not the release
contract.

If the command prints a JSON summary with `"row_count": 25` and
`"eval_report"`, the quickstart passed. Keep the printed paths; they are the
artifacts to inspect. The summary's `review_command` opens the quickstart run in
the dataset browser:

```bash
uv run python tools/manual-verification/reproduce.py review --run \
  runs/manual_verification/reproduction/quickstart/runs/run0001
```

The quickstart's tasks, the review queue, the distribution counts, and the five
scripted attempts are then readable as one view;
[section 6](#6-step-4--review-in-the-dataset-browser) describes what each view
answers.

---

## 4. Step 2 — pinned dev sample

```bash
uv run python tools/manual-verification/reproduce.py dev-sample
```

This is the production path with the dev thresholds: the same selection, task
quota plan, task constructor, prompt renderer, and release exporter, with a
500-task target over 100 programs. The manifest mode is `dev_sample`; the output
is never a release.

### The input slice

The command does not download the 508 MB CADEvolve cache. It reads
[`tools/manual-verification/repro/dev-sample-pool.json`](repro/dev-sample-pool.json),
which pins 100 programs to the CADEvolve Parquet file at Hugging Face revision
`8add14c5e069c73a1aa5c1449ae24c00278d3e0f`. Each program records its Parquet
row group, so the tool issues HTTP range requests for the 93 row groups that
contain the selection (about 25 MB) and reads no other row group.

The selected program text is verified against the pinned
`normalized_source_code_hash`. If the upstream file or revision moves, the
tool stops and names the drifted program instead of silently sampling different
program text.

If the owner publishes the small pool as a dataset file, pass `--pool-repo
<repo>` (and `--pool-revision <revision>` when it is not the default branch) to
download that one file instead of fetching row groups. The pinned manifest names
the expected pool file.

The selection policy is
[`tools/manual-verification/repro/dev-sample-selection.yaml`](repro/dev-sample-selection.yaml).
Its six `required_ids` are the committed coverage fixture set, so the support
table is derived over the same CAD graphs in every run.

### What it produces

Under `runs/manual_verification/reproduction/dev-sample/`:

```text
generator
inputs/cadevolve_sources.parquet  100 programs
runs/run0001/                     the run directory
```

The run uses the shared cache under `runs/cache/`; pass `--no-cache` for a cold
run.

The command ends with a JSON summary of the release: `release_id`, `task_count`,
`failure_count`, `row_count`, `distinct_task_count`, the split counts, the
answer-format counts, and the task-reasoning-step counts. The full release table
is at `runs/run0001/release/current/release.parquet`. The summary's
`review_command` opens the same run in the dataset browser, with the support
table, the derived ledgers, and the run's CAD graph already attached:

```bash
uv run python tools/manual-verification/reproduce.py review --run \
  runs/manual_verification/reproduction/dev-sample/runs/run0001
```

That is the pass to read the dataset rather than its counts: the review queue
orders the uncovered predicates and answer values, Distribution shows the
composition at every task reasoning step count, and opening a task shows the
prompt, the answer, and the final solid state with the target and the clue-bound
entities in colour.

### Expected size and timing

On 2026-12-03 the pinned 100-program sample exported 434 rows from 452
constructed definitions, with 142 failure rows, in about seven minutes on a
4-job host with a cold cache. The split counts were 302 train, 69 validation,
and 63 test. The task-reasoning-step counts were 19 / 57 / 154 / 133 / 71 at
steps 1–5. The command prints the same summary.

On 2026-12-04 the full-pool path (`--pool data/cadevolve_sources.parquet`,
P0, 4 jobs) reached `05` in 15m51s on a shared cache whose `02b` entries covered
only 14 of the 98 executable programs. The initial pass took 8m12s; the rest
was `03c` running three expansion rounds and adding 57 programs. The dominant
stages were `02b` execute CadQuery (2m27s for 84 executions), `03a` allocate
task quotas (2m47s), and `03b` construct task definitions (2m0s, plus 32s in
its first re-entry). The per-round `03c` stages cost another 5m30s. A pinned
100-program run has no supplemental programs to fetch, so it stops after the
initial pass and keeps the roughly eight-minute time above.

A second full-pool pass on the same host, with the 100-program slice's `02b`
and `02c` entries warm and `03b` recomputed, reached `05` in 9m43s. `02b`
reused 98 units in 7.7s and `02c` reused 83 in 1.1s; `03b` still spent 2m12s
constructing definitions, and the three `03c` expansion rounds made up the
remaining 5m40s.

The recorded full-pool dev sample at `runs/dev-condition-count/run0003` exported
352 rows from 362 definitions. Its selection parts name 156 programs: the 100
initial programs plus 56 supplemental programs that `03c` added to fill
deficits. The pinned slice
holds only the initial 100, so `03a` spreads the 500-task target over 100
programs and `03c` has no supplemental programs to request. The pinned sample is
therefore a self-contained 100-program sample, not a copy of `run0003`. It
reproduces the selected programs and every pipeline stage; its plan and task
counts are its own.

To reproduce the recorded full-pool run, pass the full cache and let `03c`
expand the pool:

```bash
uv run python tools/manual-verification/reproduce.py dev-sample \
  --pool data/cadevolve_sources.parquet
```

That run reads the 508 MB cache and takes longer. It is the exact path; the
pinned slice is the fast path. Check the cache's SHA-256 against the pin in
[section 11](#11-provenance-pins): the published cache carries no revision
metadata, so the generator cannot check that file for you.

### If the run stops

The run directory is resumable. Run the same command with `--keep`; the
generator skips every completed unit and continues from the first incomplete
pipeline stage.

```bash
uv run python tools/manual-verification/reproduce.py dev-sample --keep
```

The shared cache under `runs/cache/` is safe to delete. A lost cache entry is
a recomputation, not a failure.

---

## 5. Step 3 — LLM model evaluation

The evaluation runner invokes an LLM model on the answer-free prompt-only view
and writes the responses the grader reads. Its contract is
[`docs/eval/implementation/runner.md`](../../docs/eval/implementation/runner.md)
and its own quickstart is [`eval/README.md`](../../eval/README.md).

### Scripted provider

The quickstart already runs the scripted provider on five tasks. To run it on
another release:

```bash
uv run python tools/manual-verification/reproduce.py eval \
  --release <release.parquet> \
  --provider scripted --trials 1 --limit 5
```

This needs no network and no API key. It proves the run directory, the attempt
ledger, the responses file, the grader, and the report. It is not a score: the
scripted provider returns a fixed answer.

### A real OpenAI-compatible endpoint

```bash
export OPENAI_API_KEY=...
uv run python tools/manual-verification/reproduce.py eval \
  --release <release.parquet> \
  --provider openai \
  --base-url https://api.openai.com/v1 \
  --model-name <model-id> \
  --api-key-env OPENAI_API_KEY \
  --trials 10 --limit 72 --max-cost-usd 40
```

`--base-url` and `--model-name` write a temporary model configuration under the
output directory. The key is read from the named environment variable and is
never written to the run directory. A documented endpoint and decoding
configuration is
[`eval/configs/example.toml`](../../eval/configs/example.toml); pass it with
`--model-config` instead of the endpoint flags when the study pins reasoning
effort or a service tier.

The default split is `test` when the release has one, otherwise the split with
the most rows. Pass `--split train`, `--split validation`, or `--split test` to
pin it. The default mode is `no_tools`, which matches the P0 setting: the LLM
model reads the program text and has no CadQuery access. The `numpy` and
`cadquery` LLM harness modes need a prepared read-only mode environment; see
[`eval/README.md`](../../eval/README.md#mode-environments).

The run writes under `runs/manual_verification/reproduction/eval/`:

```text
generator
prompt-only.parquet
eval/
  manifest.json
  attempts.jsonl
  responses/trial-000.jsonl
  transcripts/<task_id>/000.jsonl
  grades/trial-000.parquet
  report.json
```

`report.json` holds the pass-rate cells. The transcripts hold the LLM model's
messages, its tool calls, and each tool result; export them to the Hub session
trace format with `python -m eval traces --run <eval-run>` when a run is to be
published.

The summary's `review_command` opens the release in the dataset browser with
this evaluation run attached:

```bash
uv run python tools/manual-verification/reproduce.py review \
  --release <release.parquet> --eval-run <eval-run>
```

The task list then marks the tasks the run attempted, and the `Traces` pane
shows one session per attempt: the system prompt, the task prompt, the LLM
model's reasoning, each tool call and its output, and the grade. A pass or fail
is the projection of the grade, not a second score. This is the fastest way to
read why a scripted run is `underpowered` or which task a real model failed.

### Prebuilt outputs on Hugging Face

A reviewer who does not want to regenerate the dataset can run only the
evaluation against artifacts the owner publishes. The recommended layout is one
dataset repository with two files and one session trace directory:

```text
<owner>/cadqa-repro
  dev-sample/
    release.parquet
    prompt-only.parquet
    manifest.json
  eval-traces/
    ...
```

Download the release and prompt-only view, then run:

```bash
hf download <owner>/cadqa-repro dev-sample/release.parquet \
  dev-sample/prompt-only.parquet --repo-type dataset --local-dir /tmp/cadqa
uv run python tools/manual-verification/reproduce.py eval \
  --release /tmp/cadqa/dev-sample/release.parquet \
  --prompt-only /tmp/cadqa/dev-sample/prompt-only.parquet \
  --provider openai --base-url <endpoint> --model-name <model-id> \
  --api-key-env OPENAI_API_KEY --trials 10
```

The session trace directory is the published record of a completed evaluation
run. It is not an input to the runner; it is the evidence a reviewer reads
beside the report.

---

## 6. Step 4 — review in the dataset browser

The browser is the reading surface for every artifact above. It reads a run's
rendered rows or an exported release and never the checked-in gold records, and
it never runs the generator or the evaluation. Its own contract is
[`dataset-browser.md`](../../docs/dataset/implementation/devtools/dataset-browser.md).

```bash
uv run python tools/manual-verification/reproduce.py review
```

With no input flag the command opens the newest reproduction run. Pass `--run`
or `--release` to choose one, `--open` to open the URL when the server is
listening, and `--port` to move it off 8765. It prints the URL before it starts
serving; Ctrl-C stops it.

The command derives the browser flags the run already answers: the `02c` CAD
graph for the clue colours, the `03a` support table and the derived ledgers, the
`03a` target ledger and the `03d` release selection, and the `<output>/eval`
directory the same reproduction wrote plus the shared
`reproduction/eval/eval` directory the default `eval` output writes, for the
eval trace pane. `--eval-run` adds another evaluation run, `--web-dist` and
`--cache-dir` move the built app and the scene cache, and `--no-build` serves
the API without building the app.

The views answer different questions:

| View | Read it for |
|---|---|
| Tasks | The prompt, the gold answer, and the final solid state with the target in the target colour and the clue-bound entities in theirs. The `solution` toggle hides the answer overlay, so the prompt can be read without the answer. |
| Review queue | The next task to review, ordered by uncovered review predicate and then by uncovered answer type. |
| Review coverage | How much review work is left: one row per review predicate, answer meaning, and answer format, its verdicts, and the current defect tasks. |
| Distribution | What the input contains, counted along every filter dimension and at every task reasoning step count. It copies the counts as a Markdown message for an agent. |
| Support table | What the generator can construct at every dimension value and step count, with the reason each unsupported cell carries. |
| Eval traces | The configured evaluation run's attempts: grade, reasoning, tool calls, and output, beside the task. |
| Other | The absence ledger, geometry residual ledger, live target ledger, and release selection. These are read-only. |

A release row's verdict is `pass`, `pending`, or `defect`, and a `defect` needs
a note. The browser appends each verdict to the run's task review ledger under
`05-validate-and-export-release/review-ledger.parquet`, which is the ledger `05`
reads; `--reviewer` names the reviewer. A `pending` row records that the task
was looked at without a decision, and it never covers a predicate or answer
value.

For a first pass on the quickstart or dev sample, open the review queue, work
the uncovered predicates and answer values, and use Distribution to see which
composition the release actually carries. The scene cache is under
`runs/manual_verification/dataset_browser/cache/`; deleting it costs a
re-tessellation, not a run.

---

## 7. Step 5 — verify a run

```bash
uv run python tools/manual-verification/reproduce.py verify \
  --run runs/manual_verification/reproduction/dev-sample/runs/run0001
```

The command prints the release identity, the task and failure counts, the number
of distinct task ids, and the split, answer-format, and task-reasoning-step
distributions. It exits 1 when the release table is empty, when a task id
appears twice, or when the release manifest's `task_count` disagrees with the
table. A zero exit code is a structural check, not a release verdict: the
release checks are the `05` pipeline stage's report.

The same summary is at the end of `quickstart` and `dev-sample`, so a separate
`verify` is only needed when inspecting an existing run. It is a structural
gate, not the reading pass: open the run with `review` to read the tasks.

---

## 8. The production release

The production release is one `generator run` with the release policies, the
full active pool, and the review and residual ledgers that the release check
policy requires. It is not a reviewer run: the release target is 10,000 tasks
over at least 1,000 programs, and the wall time is dominated by `02b` CadQuery
execution.

The release path is:

```bash
(cd generator && go build -o /tmp/cadqa-generator .)
/tmp/cadqa-generator run \
  --external-dataset <cadevolve_sources.parquet> \
  --external-dataset-revision sha256:957313d5bfd1320b393ef458046d2f5308875131c6b593311fe05119b7e14a44 \
  --selection-policy <release-selection.yaml> \
  --plan-seed <seed> --release-seed <seed> \
  --scope p0 \
  --runs-root runs/release \
  --cache-dir runs/cache \
  --review-ledger <review-ledger.parquet> \
  --residual-ledger <residual-ledger.parquet> \
  --jobs <n>
```

The run-contract document owns every flag and the exit codes
([`run-contract.md` §9.1](../../docs/dataset/implementation/run-contract.md#91-run)).
The production selection policy, the review ledger, and the residual ledger are
owner inputs; they are not committed fixtures. A release without them stops at
`05` on the review gate, by design.

The dev sample is the right place to test a policy or a constructor change. A
full release is the certification pass, recorded once per extraction revision.

---

## 9. What is deterministic, and what is not

A rerun with the same inputs, declared versions, and `journal_shard_count`
produces byte-identical parts and the same `run_id`
([`run-contract.md` §1](../../docs/dataset/implementation/run-contract.md#1-principle-a-run-is-incremental)).
A second `quickstart --keep` run on 2026-12-03 skipped every pipeline stage and
left `release.parquet` at the same SHA-256. The following are expected to differ
across the reviewer paths:

| Difference | Why |
|---|---|
| `run_id` between a sliced-pool run and a full-pool run | `run_id` covers the declared external dataset manifest, and the slice covers 100 programs. |
| `release_id` between the two | It covers the release table and its manifest, including the external dataset manifest hash. |
| Wall time | The cache state, the host's CPU count, and CadQuery's execution time. |
| `02b` units on a different CadQuery, OCP, or Python version | The execution environment is part of the `02b` unit identity. |

The same pinned slice, seeds, and policy files produce the same task rows. The
`dev-sample` command prints the counts to compare; the release table is the
artifact to diff.

A fresh recompute is not always bitwise identical. Two fresh pinned-slice runs
on 2026-12-03 agreed on all 434 task ids, prompts, and gold answers, but six
rows carried a different `definition_sha256`: the measured volume of one solid
state differed in the last decimal place and the shape hash changed with it. The
difference is below the tolerance policy and does not change the question or the
answer. A `--keep` resume reuses the committed parts and is byte-identical; a
forced recompute of the same program can differ in its provenance hash.

The cache is not part of `run_id` or `release_id`. A cache hit is an
optimization; a miss is a recomputation.

---

## 10. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `cannot find the Go toolchain` or `go: command not found` | Go is not installed or not on `PATH`. | Install Go 1.27.4, or pass `--generator <prebuilt>`. |
| `ModuleNotFoundError: cadquery` | The environment was synced without the CAD extra. | `uv sync --extra cadquery --extra eval`. |
| `set OPENAI_API_KEY` | The endpoint's key variable is not set. | Export the variable named by `--api-key-env`, or pass a model configuration that names its own. |
| `the selection produced no tasks` | The requested split has no rows. | Pass `--split` with a split the release has; the tool prints the split it chose. |
| `pinned source code hash drifted` | The Hugging Face revision moved or the cache file changed. | Use the pinned revision in `dev-sample-pool.json`, or regenerate the pinned manifest with `prepare-pool`. |
| The run stops at `02b` | CadQuery or OCP failed to import, or memory is short. | Check the worker stderr in the log; lower `--jobs`; the run resumes with `--keep`. |
| `Address already in use` when `review` starts | Another dataset browser is on the port. | Keep it and open its URL, or pass `--port <n>`. |
| The browser's task list shows a neutral scene | No CAD graph was attached, so no entity can carry a clue colour. | Pass `--graph <run>/02c-build-cad-graph/parts`; `review --run` does this from the run directory. |
| `Web app ... (not built)` in the `review` banner | `dataset-browser/dist` is missing and the command could not build it, or `--no-build` was passed. | `cd tools/manual-verification/dataset-browser && pnpm install && pnpm build`, or drop `--no-build`. |
| The `Traces` pane is absent in `review` | The browser started without `--eval-run`. | Pass `--eval-run <eval-run>`; a reproduction output's own `eval/` directory is added automatically. |

---

## 11. Provenance pins

| Pin | Value | Home |
|---|---|---|
| CADEvolve dataset repository | `MRiabov/cadevolve-parquet` | Hugging Face |
| CADEvolve revision | `8add14c5e069c73a1aa5c1449ae24c00278d3e0f` | [`dev-sample-pool.json`](repro/dev-sample-pool.json) |
| CADEvolve file SHA-256 | `957313d5bfd1320b393ef458046d2f5308875131c6b593311fe05119b7e14a44` | [`dev-sample-pool.json`](repro/dev-sample-pool.json) |
| Generator version | `cadqa-generator/0.1.0` | `generator/internal/run/cli.go` |
| Python | 3.12 | `pyproject.toml` |
| CadQuery | 2.8.0 | `uv.lock` |
| OCP | 7.8.0 | `uv.lock` |
| Prompt template | `cadqa_prompt_v21` | `generator/config/prompts.yaml` |
| Balance policy | version 1 | `generator/config/balance.yaml` |
| Scope constants | version 5 | `generator/config/scope-constants.yaml` |
| Tolerance policy | version 1 | `generator/config/tolerance.yaml` |

The run manifest records the hashes it observed, so a release names the policy
files and component versions that produced it.

---

## Appendix A — output map

```text
runs/manual_verification/reproduction/
  quickstart/
    generator
    inputs/
    runs/run0001/
    prompt-only.parquet
    eval/
  dev-sample/
    generator
    inputs/cadevolve_sources.parquet
    runs/run0001/
  eval/
    generator
    prompt-only.parquet
    eval/
```

Every path is gitignored. The tracked inputs are the fixture pool, the pinned
pool manifest, the selection policy, and the policy files under
`generator/config/`.

## Appendix B — owner: refresh the pinned pool

When the selection policy or the selected programs change, regenerate the pinned
manifest and the small pool from a local CADEvolve cache and a run's `01b`
initial selection part:

```bash
uv run python tools/manual-verification/reproduce.py prepare-pool \
  --full-cache data/cadevolve_sources.parquet \
  --selection runs/<run>/01b-select-program-pool/parts/program-selection-initial.parquet \
  --manifest tools/manual-verification/repro/dev-sample-pool.json \
  --pool /tmp/cadqa/dev-sample-pool.parquet
```

The command prints the `hf upload` command for the small pool. `dev-sample`
uses the pinned manifest's row groups by default; pass `--pool-repo` to use an
uploaded pool instead.
