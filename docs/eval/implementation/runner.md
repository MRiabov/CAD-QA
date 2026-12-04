# Evaluation runner

**Status:** `exists` — runner package, unit tests, and live provider runs,
2026-12-04. The scripted provider, all three modes, ledger/resume, grading
handoff, and report are implemented. `no_tools`, `numpy`, and `cadquery` were
each exercised against a live OpenAI-compatible endpoint over six attempts;
one `cadquery` answer graded `correct`. The submit tool is typed and selected by
`answer_format` ([`EV-19`](decisions.md)); the live check above ran under the
superseded text tool. Canary promotion is `[missing]`. The dataset-side
evaluation material is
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
| release table | Parquet | Scheduling metadata only: `task_id`, `split`, `task_reasoning_step_count`, `target_category`, `clue_types`, `answer_format`, `answer_meaning`. No answer column is selected. |
| mode | flag | `no_tools`, `numpy`, or `cadquery`. |
| model config | TOML | Base URL, LLM model id, decoding, token cap, API-key environment variable name. |
| selection | flags | Split, limit, sample seed, task list, trial count. |
| mode environment | directory | Read-only Python environment for the mode; `no_tools` has none. |

The runner reads the release table only for scheduling metadata that the
prompt-only view does not carry, and drops every answer column before a task is
materialized ([`EV-07`](decisions.md)). The release path is optional only for a
scripted smoke run; a real run passes it.

Selection is deterministic. An explicit task list is validated and used after
sorting. Otherwise the runner filters the split and takes a seeded round-robin
over `(answer_meaning, task_reasoning_step_count)` strata; inside a stratum the
order is target category, answer format, a seeded order, then task id. The
selected ids and their hash are in the manifest.

Outputs, under one run directory:

```text
eval/runs/<run_id>/
  manifest.json                  run identity and counts
  attempts.jsonl                 one line per attempt, including failures
  responses/trial-000.jsonl      grader input for trial 0
  responses/trial-001.jsonl      ...
  transcripts/<task_id>/<trial>.jsonl   full message trace, append-only
  traces/<task_id>/<trial>.jsonl        session trace, written by `eval traces`
  traces/README.md               dataset card for that export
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
| `reasoning_effort` | Optional `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, or `max`, sent as the request's `reasoning_effort`. Unset leaves the endpoint default; a study run pins it. |
| `service_tier` | Optional `default`, `flex`, or `priority`. Unset means the endpoint's standard tier. |
| `stream` | Optional, default `true`. A streamed request accumulates content, reasoning, tool-call fragments, usage, and the served tier from the chunk deltas. `false` keeps the one-shot response path. |

The client is constructed once per run, outside the sandbox. The request
carries the tool schemas and no provider-side tool. A 429 honours
`Retry-After`; a 5xx or network timeout is retried. Retries use exponential
backoff with jitter, at most three attempts; an exhausted retry is an
infrastructure failure. A 400, 401, 404, or 422 is not retried.

A completion streams by default: the runner asks for `stream: true` and
`stream_options: {include_usage: true}`, then accumulates content, reasoning,
tool-call fragments keyed by index, usage, and the served tier. Streaming makes
the LLM model's work observable while it runs, so a request that stalls after
emitting reasoning is distinguishable from one the endpoint never started:
a failed stream carries the reasoning and content received so far into the
attempt reason, and the runner records both as an `assistant` transcript entry
before the `error` entry. A successful stream produces the same `Completion` as
a one-shot response. `stream = false` keeps the one-shot path for an endpoint
that does not implement `stream_options`.

`service_tier` is the OpenAI-compatible scheduling field, not a vendor
extension: DeepInfra and OpenAI both accept it. `flex` is the tier a
non-interactive study wants, because the work can wait: DeepInfra bills it at
0.8x and may hold a request for up to ten minutes before answering 429, which
the retry rule already covers. An endpoint that does not support the tier
silently serves the standard tier, so the tier the response reports back is
recorded on each transcript entry and the requested tier is part of the run
identity.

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
| `model` | Base URL, LLM model id, and the requested scheduling tier. |
| `decoding` | Temperature, seed policy, token cap, and pinned reasoning effort. |
| `mode` | LLM harness mode. |
| `trials` | Trials per task. |
| `max_tool_turns` | Tool-use turns per tool-mode trial. Default 10. |
| `max_shell_calls` | Optional total bash-execution cap per trial; unset means only the turn budget bounds calls. |
| `mode_env_digest` | Hash of the mode environment manifest. |
| `system_prompt_sha256` | The prompt set: the system template, every mode text, the forced-submission text, the nudge, and every answer instruction. |
| `tool_schema_sha256` | The `bash` schema and every `submit_*` schema the selected rows use, keyed by answer format and, for `structured`, by answer schema version and answer meaning. |
| `task_set_sha256` | Sorted `task_id` list after selection. |
| `sandbox_policy_version` | The sandbox policy constant. |
| `code_commit` | `git rev-parse HEAD`, with a dirty marker. |

A run directory is immutable once complete. A changed identity starts a new
`run_id`; it never appends to an existing one.

## 5. Modes

| Mode | Tools exposed | Environment | Isolation |
|---|---|---|---|
| `no_tools` | `submit_*` | none | none; the API loop only |
| `numpy` | `bash`, `submit_*` | Python with NumPy, without CadQuery | sandbox, no network |
| `cadquery` | `bash`, `submit_*` | Python with CadQuery and OCP | sandbox, no network |

The tool surface follows the common agent convention rather than a bespoke
envelope: one shell tool named `bash` taking a single `command` string, and one
terminal `submit_*` tool per answer format whose arguments are typed. The runner
selects the submit tool deterministically from the row's `answer_format`; the
LLM model never chooses among submit tools. A trial harness that a reader has to
learn before trusting the numbers is the failure this avoids.

`no_tools` is one completion with nothing to call except the row's `submit_*`
tool: it has no retry round, so a completion that does not submit is
`no_submission`.
Provider side tools (code execution, web search, file access) are disabled in
the request and asserted absent in the response; a response that contains a
provider tool call is an infrastructure failure, not a trial result.

The mode environment decides the mode: `numpy` has no CadQuery installed and
the sandbox has no network, so the LLM model cannot obtain it. The mode text is
prompt data: it says which libraries are available, that `numpy` is optional
rather than required, and that CadQuery must not be searched for, imported, or
installed in `numpy` mode. The mode text is part of `system_prompt_sha256`.

## 6. Tool loop

One trial is one message sequence:

1. The system message: the fixed system prompt plus the per-format answer
   instruction from `eval/prompts/`.
2. The user message: the prompt-only `prompt`, verbatim.
3. Alternating assistant text and tool calls until the row's `submit_*` tool is
   called or a limit is reached.

| Tool | Arguments | Result |
|---|---|---|
| `bash` | `command: string` | Terminal text: `stdout`, then `stderr`, then `[exit code N]` when non-zero and `[timed out after 30 s]` on a timeout; each stream capped at 64 KiB, truncated with a marker |
| `submit_choice` | `label: string` | Ends the trial; the runner writes `{"answer": "<label>"}` as `response` |
| `submit_number` | `value: number` | Ends the trial; the runner writes `{"answer": <number>}` as `response` |
| `submit_integer` | `value: integer` | Ends the trial; the runner writes `{"answer": <integer>}` as `response` |
| `submit_boolean` | `value: boolean` | Ends the trial; the runner writes `{"answer": <boolean>}` as `response` |
| `submit_coordinate` | `x, y, z: number` | Ends the trial; the runner writes `{"answer": [x, y, z]}` as `response` |
| `submit_bbox` | `min, max: [number, number, number]` | Ends the trial; the runner writes `{"answer": {"min": [...], "max": [...]}}` as `response` |
| `submit_structured` | schema fields | Ends the trial; the runner writes `{"answer": <structured object>}` as `response` |

Only the row's submit tool is in its tool list, so the LLM model cannot submit
a coordinate for a number row. The typed arguments are serialized into the
existing response envelope; the grader still parses the envelope and owns the
score. The `submit_structured` schema is built at runtime from a registry keyed
by `(answer_schema_version, answer_meaning)`; an unknown key is a configuration
error before the run starts, not a fallback.

Commands run as `/bin/bash -c`, so bash syntax (`[[ ]]`, arrays, `pipefail`)
works; `llm-sandbox` would otherwise start every command with `/bin/sh`, which
is `dash` on this host and would make a normal bash tool look broken. Each call
starts in `/sandbox` with a fresh environment: exported variables, a directory
change, and background jobs do not carry to the next call, while files in
`/sandbox` persist for the trial. The tool description states this so the LLM
model does not spend turns discovering it.

One assistant message may carry any number of tool calls. Every `bash` call in
it is one batch and runs concurrently, with up to eight sandbox sessions sharing
the trial workspace; the results are appended as tool messages in call order.
The budget counts assistant tool-use turns, not calls: a turn may issue as many
`bash` calls as it needs. A `submit_*` call in the batch ends the trial and
the other calls in that message are recorded but not run. A process-wide
`ShellPool` caps concurrent bash executions at `--shell-concurrency` (default
8), so the attempt pool can be much larger; the per-message eight is the inner
bound. A trial's sandbox opens lazily on its first bash call, so an attempt
waiting on the LLM model holds no terminal.

The prompt data lives in `eval/prompts/prompts.yaml`: a system template with a
`{tools}` slot, one mode text per mode, a forced-submission text, one answer
instruction per answer format, and a nudge with `{remaining}` and `{budget}`.
The system prompt and the per-format instruction are the first two messages.
The nudge is appended after eight tool-use turns and when the LLM model returns
text without a tool call. The whole prompt set, including the mode text, is
hashed into `system_prompt_sha256`; the tool schemas are hashed separately.
The system text requires the answer to arrive as a `submit_*` tool call and
states that a text answer is not a submission. A `no_tools` completion that
writes only text is therefore a `no_submission` attempt whose recorded response
is that text; the grader still reads the text when it scores the attempt.

The tenth tool-use turn is followed by one submission turn: the runner appends
the forced-submission text and sends only the row's `submit_*` schema with
`tool_choice` forced to that function and a 120 s request timeout. The same
turn runs after the wall clock stops the tool loop, so every tool-mode trial
gets one final chance to answer. A submission turn that still does not call the
row's `submit_*` tool ends the attempt as `no_submission`, with `submission turn
did not submit` appended to why the loop stopped. The forced turn has its own
completion in the transcript and its tokens and cost are added to the trial.

The runner does not parse an answer. It serializes the submit tool's typed
arguments into the response envelope, so a provider that ignored the schema is
the only way a wrong shape reaches the grade as `unparseable`
([`EV-19`](decisions.md)). The instruction names the row's submit tool and its
arguments; the tool schema carries the shape.

A bash call that times out or exits non-zero is a tool result returned to the
LLM model; it may try again. It is not an attempt failure.

Limits per trial: `--max-tool-turns` tool-use turns (default 10) plus one
submission turn, 128,000 output tokens per completion, 30 s per bash call, and
900 s wall clock. `--max-shell-calls` optionally caps the total bash executions
in a trial, so a one-turn budget can be exactly one command rather than one
message that happens to contain several. `numpy` and `cadquery` spend the
tool-turn budget and may resubmit inside it; `no_tools` makes one completion. A
tool-mode trial that reaches a limit still gets the submission turn; if that
turn does not submit, the attempt ends as `no_submission` and its response is
the last assistant text, so the grader still scores it `unparseable` or
`missing` rather than the run losing the row.

The transcript records every assistant text, its reasoning, tool call, tool
result, token count, cost, timestamp, and the service tier the endpoint reported
for each completion. It never contains the gold answer, the tolerance, the
scoring rule, or the choices.

### 6.1 Published session trace

`transcripts/` is the run's append-only evidence and the format a review tool
reads. `python -m eval traces --run <dir>` exports each terminal trial from it,
and from the attempts ledger, into the Hub's
[Session Trace Simple Format](https://huggingface.co/docs/hub/en/session-traces-format)
under `traces/`, so a released run opens in the Hub trace viewer and in any
reader of that format with no bespoke parser. A run never exports on its own:
the transcript is the record, and publishing is a decision. Because the
projection is one-way and deterministic, the export is not a second record, and
re-running it costs nothing beyond the copy. The export covers the attempts
that reached a terminal state, so a stopped or resumed run can be published at
any point.

| Element | Content |
|---|---|
| `session` header | `harness` `cadqa.eval`, an id of `run/task/trial`, and the task, trial, mode, status, LLM model, tokens, cost, duration, and response; the classified reason when the attempt has one |
| `system`, `user` message | The system prompt, the task prompt, and a nudge (`kind` `nudge`) |
| `assistant` message | The visible text, `reasoningContent` when the endpoint returned reasoning, `toolCalls`, and that completion's tokens, cost, and served tier; a failed stream contributes the partial content and reasoning it received |
| `tool` message | The command's terminal text with `toolCallId`, plus `exitCode` and `timedOut` |
| `error` message | A `system` message with `kind` `error` and the failure reason, after the partial `assistant` message when a stream had produced output |

The format's own fields are the ones its viewer reads; the runner's fields sit
beside them and a viewer that does not know them ignores them, which is what
makes the same file useful to a local review tool. A retried attempt appended a
second system message to the trial transcript, so it becomes a second session
(`trial-NNN.retry-N.jsonl`) whose header carries that attempt's status.

Reasoning is read from the streamed delta rather than from a provider
extension: `reasoning_content` fragments on vLLM-style endpoints (DeepInfra,
DeepSeek), `reasoning` on OpenRouter, or the text blocks of
`reasoning_details`. A completion that returns none records none. The one-shot
path reads the same fields from the response message, but an endpoint that
streams its thinking may omit it from the non-streamed message. Verified
against the endpoint on 2026-12-03: a streamed `low` request to
`DeepSeek-V4.1-Flash-1017` returned 88 reasoning characters and
`reasoning_tokens` 24, where the one-shot response had returned none and put
the thinking into the visible text; `deepseek-ai/DeepSeek-R1-0528` returned
3,345 characters of `reasoning_content` in the one-shot message.

`traces/README.md` is a dataset card, so `traces/` is a Hub dataset directory
ready to upload. A session trace holds the prompt, the reasoning, the output,
the commands, and their output; it holds no gold answer, choice list, tolerance,
or scoring rule, for the reason the transcript holds none
([`EV-07`](decisions.md)). A session trace is JSONL because the viewer reads
JSONL, not because it is a table: no run state depends on the export, so it is
regenerated rather than migrated
([`EV-12`](decisions.md)).

## 7. Sandbox

The `bash` tool is the only place untrusted code runs. The API call stays in
the trusted runner process, outside the sandbox.

| Control | Value |
|---|---|
| Backend | `llm-sandbox` with the `bubblewrap` backend |
| Network | none |
| Host filesystem | `/usr`, `/bin`, `/lib`, `/lib64`, and the mode environment read-only |
| Workspace | private, writable, created per trial and discarded |
| Host home, host `/tmp`, credentials | not mounted |
| CPU time | 60 s per bash call |
| Address space | 2 GiB per process |
| Open files | 256 |
| File size | 100 MiB |
| Output | 64 KiB per stream |

The limits in the table are per-command `prlimit` values that `llm-sandbox`
applies to the child; `bwrap` also gives every call a fresh PID namespace, so a
background process cannot survive it. There is no aggregate cgroup memory or
process-count limit across a run, and no systemd user scope yet:
`MemoryMax`/`TasksMax` and the `bwrap + systemd-run + prlimit` recipe are
`[missing]` ([`EV-06`](decisions.md)). The address-space limit is verified by a
3 GiB allocation failing with `MemoryError` inside the `numpy` environment while
CadQuery still imports and builds a box inside the `cadquery` environment.

`llm-sandbox` serialises commands inside one session, so a batch of parallel
calls opens one session per call and rebinds it to the first session's workspace
and `/tmp`, which is what makes the calls see one `/sandbox`. The first session
stays the trial's session and outlives the batch; the peers are closed when
their command returns. This is the one place the adapter depends on a session
field rather than a supported call, so a `llm-sandbox` upgrade that changes
session internals is a sandbox-policy change. Bubblewrap session startup is
serialised inside the runner process: concurrent seccomp BPF export fails under
high attempt concurrency, so new sessions queue for startup and then run
concurrently. A sandbox is created on its first `bash` call, and the run's
`ShellPool` bounds concurrent command executions independently of the attempt
pool.

The two mode environments are built from the dataset's Python 3.12 and
`uv.lock`, not a second version set. `cadquery` is the `cadquery` extra
(`cadquery` 2.8.0 with OCP, imported and a solid built in the dataset
environment on 2026-12-03); `numpy` is the same lock without that extra. The
runner's own environment carries `openai` and `llm-sandbox`; neither is mounted
into a mode environment, and the sandbox never receives the API key. Both the
mode environment and the interpreter root its `bin/python` resolves to are
read-only mounts, so a uv-managed Python is visible at its original path.
`mode_env_digest` hashes the interpreter version and the resolved lockfile.

The build, once, on the host:

```bash
ENVS=~/.local/share/cadqa/envs
uv venv --python 3.12 "$ENVS/numpy"
uv pip install --python "$ENVS/numpy/bin/python" 'numpy==2.5.5'
UV_PROJECT_ENVIRONMENT="$ENVS/cadquery" uv sync --no-install-project \
  --no-default-groups --extra cadquery --python 3.12
```

Both environments carry `pip` and `pip3` shims that print one line and exit
non-zero, because nothing is installable offline and the host `pip` otherwise
answers with an unrelated externally-managed-environment error. The shim is
verified inside the sandbox with `pip install cadquery` on both environments.

Verified on the host inside the sandbox on 2026-12-03: the `numpy` environment
imports NumPy 2.5.5, fails `import cadquery`, and cannot resolve a host name;
the `cadquery` environment imports CadQuery 2.8.0, builds a unit box, and does
not see the API-key variable; only the mode environment is visible under the
host home path, and the workspace persists between calls in one session.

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
cannot start, or a runner error. It is retried up to three times with
exponential backoff and jitter, recorded at each index, and excluded from the
success rate
([`EV-04`](decisions.md)). A non-retryable error writes one row whose `reason`
starts with `non-retryable:` and is not retried again on resume. An LLM model
timeout, a reached limit, or a malformed submission is an LLM model outcome, not
an infrastructure failure.

One observed provider shape sits inside that rule: on 2026-12-03 DeepInfra
answered a trial's first completion with HTTP 400 and
`Invalid structured outputs: 'triggers'`. That message names the provider's
tool-argument decoder, not a request field: the runner sends `tools` and
`tool_choice` and never a `response_format` or a JSON schema. Replaying the
three exact failing bodies succeeded 12 of 12 times, including concurrently,
and a 30-way probe with and without `tools` returned no 400, so the failure is
inside the provider's generation and not in the request the runner shapes. The
row is `non-retryable` because a 400 is not a retry condition, so the attempt
is excluded from the rate and the task is absent from that cell. A
message-matched retry was not added: it would be fragile, and the retry rule is
[`EV-04`](decisions.md), not a runner choice.

`manifest.json` records the run identity, `status` (`running`, `complete`, or
`stopped`), timestamps, input paths, mode, trials, the selected task ids,
attempt counts, cost, and `stopped_reason`. `stopped` means the cost cap ended
the run and later attempts are absent, not failed.

Attempts run concurrently under `--llm-concurrency`. The CLI default is 100,
which sits inside the endpoint's per-LLM-model concurrency rather than at its
ceiling: a DeepInfra deployment answers about 200 concurrent requests. Terminal
work is bounded separately by `--shell-concurrency` (default 8): a process-wide
`ShellPool` caps concurrent bash executions across every attempt, and a sandbox
opens on its first bash call, so raising the attempt bound does not multiply
live `bwrap` sessions. The cost
cap is a shared stop: when the cumulative reported cost reaches it, no new
attempt is launched; attempts already in flight finish and the manifest status
is `stopped`. The runner runs the requested `--trials` uniformly; the five-trial
canary and the promotion block are `[missing]` as an automated pass, and the
report labels a five-trial cell `not_escalated`. Every attempt is flushed and
fsynced as it completes, so an interrupted run resumes from the ledger.

## 9. CLI

```bash
uv run python -m eval run \
  --prompt-only runs/run0001/evaluation/prompt-only.parquet \
  --release runs/run0001/releases/<release_id>/release.parquet \
  --mode numpy \
  --model eval/configs/example.toml \
  --mode-env ~/.local/share/cadqa/envs/numpy \
  --split test \
  --trials 10 \
  --limit 50 \
  --sample-seed 7 \
  --max-cost-usd 40 \
  --out eval/runs/<run_id>
```

`--provider openai` is the default; `--provider scripted` uses the
deterministic smoke provider. `--task-list` replaces the sampled selection with
an explicit file. `--generator` names the `generator` binary used for grading.
`--no-grade` stops after the responses files. `--llm-concurrency` is the
concurrent attempt bound; `--shell-concurrency` is the process-wide
bash-execution bound (default 8). `--max-tool-turns` sets the tool-use budget
(default 10); `--max-shell-calls` caps total bash executions in a trial;
`--prompts` reads an alternate prompt set, whose hash becomes the run identity.
`--out` defaults to `eval/runs/<mode>-<utc>`.

`--max-cost-usd` is a hard stop: when the cumulative reported cost reaches it,
no further attempt is launched and the run reports what completed; unlaunched
attempts are absent, not failed.

Exit code 0 means the run completed and every attempt reached an LLM model
outcome or an exhausted retry. A configuration error, an unreadable input, an
unknown `task_id`, or a grader defect exits 1. A low score is data and exits 0.

## 10. Verification

```bash
uv run pytest -q eval/tests
uv run python -m eval run --provider scripted --mode no_tools \
  --prompt-only runs/run0001/evaluation/prompt-only.parquet \
  --trials 1 --limit 2 --out /tmp/opencode/eval-smoke
```

The second command uses a scripted provider that calls the row's `submit_*`
tool; it needs no network, no LLM model, and no API key. Add `--release` to
grade and write the report. The pass condition is a manifest with one attempt
per task and the two trial-000 response lines.

The live check on 2026-12-03 used a DeepInfra OpenAI-compatible endpoint
(`deepseek-ai/DeepSeek-V4.1-Flash-1017`), the `p1-dev-pass-bjd` release view,
and six attempts over the three modes: four `completed`, one `no_submission`,
one `infrastructure_failure`. It exercised the provider call, the sandbox
`bash` tool in both compute modes, the grading handoff to
`generator eval grade`, and the report. Of the four responses, one graded
`correct`, one `incorrect`, and two `unparseable`. The runs are under
`/tmp/opencode/eval-deepinfra/`; they are not committed artifacts.

A 20-task `numpy` run on the same endpoint with the default worker bound and
the `flex` tier returned 20 graded outcomes (4 `correct`, 10 `incorrect`, 6
`unparseable`) and 5 `no_submission` in 802 s for $0.025; every completion
reported `flex`. Under the former 10-bash-call budget, most attempts spent 8 to
10 of the 10 calls, which is where the study's budget goes before either cost
or concurrency binds.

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
