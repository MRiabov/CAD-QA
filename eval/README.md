# Evaluation runner

The runner invokes an LLM model on the answer-free prompt-only view and writes
the responses the existing grader consumes. It is a consumer tool: it never
imports `generator` code and never owns release state. The contract is
[`docs/eval/implementation/runner.md`](../docs/eval/implementation/runner.md);
the report contract is
[`docs/eval/implementation/report.md`](../docs/eval/implementation/report.md).

## Install

```bash
uv sync --extra eval
```

The `eval` extra adds `openai` and `llm-sandbox`. The scripted provider and the
unit tests need neither.

## Smoke test

```bash
uv run python -m eval run \
  --provider scripted --mode no_tools \
  --prompt-only runs/run0001/evaluation/prompt-only.parquet \
  --trials 1 --limit 2 --out /tmp/opencode/eval-smoke
```

This needs no network, model, or API key. With `--release` it also grades and
writes `report.json`; without it the run writes the manifest, attempts, and
responses only.

## Real run

```bash
uv run python -m eval run \
  --prompt-only runs/run0001/evaluation/prompt-only.parquet \
  --release runs/run0001/releases/<release_id>/release.parquet \
  --mode numpy \
  --model eval/configs/example.toml \
  --mode-env ~/.local/share/cadqa/envs/numpy \
  --split test --trials 10 --limit 72 \
  --max-cost-usd 40 \
  --out eval/runs/<run_id>
```

`--provider openai` is the default. The model config names the API-key
environment variable; the key is never stored. For a batch study set
`service_tier = "flex"` in the model config: the endpoint bills that work
cheaper and may hold a request for up to ten minutes before answering 429, which
the runner retries. Completions stream by default, so reasoning and partial
output are recorded even if the connection fails mid-completion; set
`stream = false` for an endpoint that does not support stream options.
Attempts run 100 at a time by default;
`--llm-concurrency` changes that, and `--shell-concurrency` separately bounds
concurrent bash executions across the run (default 8). A tool-mode trial has
ten tool-use turns plus one forced submission turn: the last turn offers only
the row's `submit_*` tool, forces that tool, and uses a 120 s timeout, so a
trial that runs out of turns or wall clock still gets one final answer.

## Mode environments

The two compute modes need a prepared, read-only Python 3.12 environment built
from this repository's `uv.lock`. Build once:

```bash
ENVS=~/.local/share/cadqa/envs
uv venv --python 3.12 "$ENVS/numpy"
uv pip install --python "$ENVS/numpy/bin/python" 'numpy==2.5.5'
UV_PROJECT_ENVIRONMENT="$ENVS/cadquery" uv sync --no-install-project \
  --no-default-groups --extra cadquery --python 3.12
```

The `numpy` environment has NumPy and no CadQuery; the `cadquery` environment
has CadQuery and OCP. Both are mounted read-only, get no network, and carry a
`pip` shim that refuses installs, so the model cannot change its environment.

## Traces

A run keeps its own append-only transcript under `transcripts/`. That is the
record, and a review tool reads it directly. When a run is to be published,
`traces` exports it to the Hub's
[session trace format](https://huggingface.co/docs/hub/en/session-traces-format)
under `traces/`, one file per trial, carrying the LLM model's reasoning, its
tool calls, and each command's output. `traces/README.md` is a dataset card, so
the directory uploads as a Hub dataset and opens in the trace viewer:

```bash
uv run python -m eval traces --run eval/runs/<run_id>
```

The dataset browser reads the transcripts directly, beside the task they
answer, when it is started with `--eval-run <dir>`; see
[`dataset-browser.md`](../docs/dataset/implementation/devtools/dataset-browser.md#eval-traces).

## Tests

```bash
uv run pytest -q eval/tests
```

## Current limits

- The runner runs the requested `--trials`; the five-trial canary and promotion
  are not automated yet.
- The sandbox limits each command, not the run as a whole: there is no aggregate
  cgroup memory or process-count cap yet.
- The predicate/operation report slice reads the release's `clue_operations`
  column; a legacy release without it reports the slice as missing.
