# Evaluation runner

**Status:** `missing` — design contract, 2026-12-03. No runner code exists yet;
this doc is the contract the `eval/` package must satisfy, and the code is
written against it. The dataset-side evaluation material is
[`dataset/implementation/evaluation.md`](../../dataset/implementation/evaluation.md).

**Parent:** [`../requirements/prd.md`](../requirements/prd.md) owns the claim,
the modes, and the scale. The failure rule and the grading handoff are
[`report.md`](report.md). The decisions are [`EV-01` to `EV-08`](decisions.md).

## 1. Purpose

Run a set of CAD-QA tasks against an LLM model in one fixed LLM harness mode,
inside a sandbox, and write the responses file the grader consumes. The runner
is a batch tool. It does not train an LLM model, grade an answer, or read an
answer column.

The study needs three things from it, in order: an answer text per attempt, a
record of what happened when no answer was produced, and enough identity to
reproduce the run.

## 2. Inputs and outputs

| Input | Format | Meaning |
|---|---|---|
| prompt-only view | Parquet | `task_id`, `split`, `prompt`, `prompt_sha256`, `answer_format`, `answer_meaning`, `answer_schema_version`. |
| mode | flag | `no_tools`, `numpy`, or `cadquery`. |
| model config | TOML | Base URL, LLM model id, decoding, token cap, API-key environment variable name. |
| selection | flags | Split, limit, sample seed, task list, trial count. |
| mode environment | directory | Read-only Python environment for the mode; `no_tools` has none. |

The runner reads the release table only for scheduling metadata that the
prompt-only view does not carry, and drops every answer column before a task is
materialized ([`EV-07`](decisions.md)).

Outputs, under one run directory:

```text
eval/runs/<run_id>/
  manifest.json                  run identity and counts
  attempts.jsonl                 one line per attempt, including failures
  responses/trial-000.jsonl      grader input for trial 0
  responses/trial-001.jsonl      ...
  transcripts/<task_id>/<trial>.jsonl   full message trace
  grades/trial-000.parquet       written by the grader
  report.json                    failure rule output
```

`responses/` is per trial, not per run, so the grader keeps its
one-response-per-task contract ([`EV-03`](decisions.md)).

## 3. Provider

The runner calls LLM models through the `openai` Python SDK, configured with a
`base_url` ([`EV-08`](decisions.md)). OpenAI, OpenRouter, DeepSeek, and a local
vLLM server are the same client with a different base URL and API-key
environment variable. The runner does not adopt a per-vendor SDK.

`eval/configs/<name>.toml`:

| Field | Meaning |
|---|---|
| `base_url` | OpenAI-compatible endpoint. |
| `model` | LLM model id at that endpoint. |
| `api_key_env` | Environment variable holding the key; never the key itself. |
| `temperature`, `seed` | Decoding. `seed` is sent when the endpoint supports it. |
| `max_tokens` | Completion cap. |
| `request_timeout_s` | Per-request timeout. |

The client is constructed once per run, outside the sandbox. The request
carries the tool schemas and no provider-side tool. A 429 honours
`Retry-After`; a 5xx or network timeout is retried. Retries use exponential
backoff with jitter, at most three attempts; an exhausted retry is an
infrastructure failure. A 400, 401, 404, or 422 is not retried.

The completion's reported cost is read from the response usage object; the
field is provider-specific (OpenRouter returns `usage.cost`, and another
compatible endpoint may use a different usage field). The runner sums the
reported cost over the trial's completions into `cost_usd`. There is no local
price table. An endpoint that reports no cost is not eligible for a capped
study.

The study decodes at temperature 1 and a 128,000-token completion cap. The seed
is sent where the endpoint supports it and recorded either way. Temperature and
cap are part of the run identity.

## 4. Run identity and resume

Every attempt carries a run identity, and a resumed run skips an attempt whose
identity matches a completed line in `attempts.jsonl`:

| Field | Origin |
|---|---|
| `prompt_only_sha256` | The prompt-only view file. |
| `model` | Base URL and LLM model id. |
| `decoding` | Temperature, seed policy, token cap. |
| `mode` | LLM harness mode. |
| `mode_env_digest` | Hash of the mode environment manifest. |
| `system_prompt_sha256` | Fixed system prompt, answer instruction, and nudge. |
| `tool_schema_sha256` | The `shell` and `submit` schemas. |
| `task_set_sha256` | Sorted `task_id` list after selection. |
| `sandbox_policy_version` | The sandbox policy constant. |
| `code_commit` | `git rev-parse HEAD`, with a dirty marker. |

A run directory is immutable once complete. A changed identity starts a new
`run_id`; it never appends to an existing one.

## 5. Modes

| Mode | Tools exposed | Environment | Isolation |
|---|---|---|---|
| `no_tools` | `submit` | none | none; the API loop only |
| `numpy` | `shell`, `submit` | Python with NumPy, without CadQuery | sandbox, no network |
| `cadquery` | `shell`, `submit` | Python with CadQuery and OCP | sandbox, no network |

`no_tools` is one completion with nothing to call except `submit`: it has no
retry round, so a completion that does not submit is `no_submission`. Provider
side tools (code execution, web search, file access) are disabled in the
request and asserted absent in the response; a response that contains a
provider tool call is an infrastructure failure, not a trial result.

The mode environment decides the mode: `numpy` has no CadQuery installed and
the sandbox has no network, so the LLM model cannot obtain it. The tool
description says which libraries are available; it does not say which are
forbidden.

## 6. Tool loop

One trial is one message sequence:

1. The system message: the fixed system prompt plus the per-format answer
   instruction from `eval/prompts/`.
2. The user message: the prompt-only `prompt`, verbatim.
3. Alternating assistant text and tool calls until `submit` is called or a
   limit is reached.

| Tool | Argument | Result |
|---|---|---|
| `shell` | `command: string` | `exit_code`, `stdout`, `stderr`, `timed_out`; each stream capped at 64 KiB, truncated with a marker |
| `submit` | `answer: string` | Ends the trial; the string is written verbatim as `response` |

`submit` takes text, not a typed value, so the runner never parses an answer
and a wrong shape stays visible as `unparseable` in the grade
([`EV-02`](decisions.md)).

A shell call that times out or exits non-zero is a tool result returned to the
LLM model; it may try again. It is not an attempt failure.

Limits per trial: 10 tool calls, 128,000 output tokens per completion, 30 s per
shell call, and 900 s wall clock. `numpy` and `cadquery` spend the tool budget
and may resubmit inside it; `no_tools` makes one completion. A trial that
reaches a limit ends as `no_submission` and its response is the last assistant
text, so the grader still scores it `unparseable` or `missing` rather than the
run losing the row.

The transcript records every assistant text, tool call, tool result, token
count, and timestamp. It never contains the gold answer, the tolerance, the
scoring rule, or the choices.

## 7. Sandbox

The `shell` tool is the only place untrusted code runs. The API call stays in
the trusted runner process, outside the sandbox.

| Control | Value |
|---|---|
| Backend | `llm-sandbox` with the `bubblewrap` backend |
| Network | none |
| Host filesystem | `/usr`, `/bin`, `/lib`, `/lib64`, and the mode environment read-only |
| Workspace | private, writable, created per trial and discarded |
| Host home, host `/tmp`, credentials | not mounted |
| CPU time | 60 s per shell call |
| Address space | 2 GiB per process |
| Open files | 256 |
| File size | 100 MiB |
| Output | 64 KiB per stream |

The runner wraps the whole run in a systemd user scope with `MemoryMax` and
`TasksMax` because `llm-sandbox` has no process-count limit and no aggregate
cgroup memory limit ([`EV-06`](decisions.md)). The custom
`bwrap + systemd-run + prlimit` recipe is the fallback if a per-call process
limit becomes necessary.

The two mode environments are built from the dataset's Python 3.12 and
`uv.lock`, not a second version set. `cadquery` is the `cadquery` extra
(`cadquery` 2.8.0 with OCP, imported and a solid built in the dataset
environment on 2026-12-03); `numpy` is the same lock without that extra. The
runner's own environment carries `openai` and `llm-sandbox`; neither is mounted
into a mode environment, and the sandbox never receives the API key.
`mode_env_digest` hashes the interpreter version and the resolved lockfile.

One sandbox session serves one trial. Session startup is measured on the pilot;
if it is not negligible against the LLM model latency, the runner keeps one
session per worker and resets the workspace instead.

## 8. Attempts

An attempt is one `(task_id, trial, mode)` execution. One line in
`attempts.jsonl`:

| Field | Meaning |
|---|---|
| `task_id`, `trial`, `mode` | Attempt key |
| `status` | `completed`, `no_submission`, or `infrastructure_failure` |
| `reason` | Empty, or the classified cause |
| `retry_index` | 0 for the first launch |
| `started_at`, `duration_ms` | Timing |
| `tool_calls`, `prompt_tokens`, `completion_tokens` | Use |
| `cost_usd` | Provider-reported cost from the completion usage, summed over the trial |
| `response` | The answer text for an LLM model outcome; empty otherwise |

An infrastructure failure is a provider error after retries, a sandbox that
cannot start, or a runner error. It is retried up to three times with backoff,
recorded at each index, and excluded from the success rate
([`EV-04`](decisions.md)). An LLM model timeout, a reached limit, or a
malformed submission is an LLM model outcome, not an infrastructure failure.

Attempts run concurrently under a provider-aware bound (`--workers`); the
budget in the PRD assumes 60, as in the October runs. Every attempt is flushed
and fsynced as it completes, so an interrupted run resumes from the ledger.

## 9. CLI

```bash
uv run python -m eval run \
  --prompt-only runs/run0001/evaluation/prompt-only.parquet \
  --mode numpy \
  --model eval/configs/example.toml \
  --split test \
  --trials 10 \
  --limit 50 \
  --sample-seed 7 \
  --max-cost-usd 40 \
  --out eval/runs/<run_id>
```

`--max-cost-usd` is a hard stop: when the cumulative reported cost reaches it,
no further attempt is launched and the run reports what completed; unlaunched
attempts are absent, not failed.

Exit code 0 means the run completed and every attempt reached an LLM model
outcome or an exhausted retry. A configuration error, an unreadable input, an
unknown `task_id`, or a grader defect exits 1. A low score is data and exits 0.

## 10. Verification

```bash
uv run pytest -q eval/tests
uv run python -m eval run --provider scripted --mode no_tools --limit 2 \
  --out /tmp/opencode/eval-smoke
```

The second command uses a scripted provider that calls `submit`; it needs no
network, no LLM model, and no API key.

## 11. Resolved questions

No open questions remain.

- **Q1.** The release does not add a task-family column. The analysis unit is
  the predicate/operation slice; `answer_meaning` and `answer_format` are
  projections. **Resolved 2026-12-03.**
- **Q2.** The provider tool surface is asserted per response only: a provider
  tool call in a `no_tools` response is an infrastructure failure. There is no
  provider capability probe. **Resolved 2026-12-03.**
- **Q3.** CadQuery is viable on Python 3.12: `cadquery` 2.8.0 and OCP import
  and build a solid in the dataset environment (checked 2026-12-03). The pinned
  eval environment and the sandbox smoke test remain E3. **Resolved
  2026-12-03.**
