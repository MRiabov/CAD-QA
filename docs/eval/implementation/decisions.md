# Evaluation decisions

**Status:** active, 2026-12-03. Decisions for the evaluation runner under
`eval/`. The requirements are
[`../requirements/prd.md`](../requirements/prd.md), the contracts are
[`runner.md`](runner.md) and [`report.md`](report.md), and the dataset-side
evaluation material stays in
[`evaluation.md`](../../dataset/implementation/evaluation.md).

## EV-01 — The runner is a consumer tool under `eval/`

- **Status:** accepted (2026-12-01).
- **Context:** `DS-ADR-20` keeps LLM model invocation and compute modes out of
  the dataset pipeline and leaves model invocation external to it. The
  paper's
  failure-mode numbers must still be reproducible from the repository, and the
  runner needs a Python sandbox library and Python provider SDKs. The generator
  is Go and owns the dataset pipeline.
- **Decision:** the runner is a Python package at the repository root, `eval/`.
  It reads `prompt-only.parquet`, runs the tool loop, writes the responses files
  and the attempts ledger, and shells out to `generator eval grade`. It never
  imports `generator` code and never writes a release artifact.
- **Consequences:** `DS-ADR-20` is unchanged, because its boundary is the
  dataset pipeline, not the repository. The runner is a tool, so the Python-only
  rule for pipeline stages does not apply to it; its tests live in
  `eval/tests/`. A change to scoring is still a `generator` change.

## EV-02 — One `submit_answer` tool takes the answer as text

- **Status:** superseded by
  [`EV-19`](#ev-19--the-submit-tool-is-typed-and-selected-by-answer_format)
  (2026-12-04). Kept as the record of the first runner arm.
- **Context:** per-format submit tools (`submit_label`, `submit_bbox`, …) force
  the answer shape at the tool schema, so a malformed answer is a tool error.
  The study wants the interface failure to be visible in the grade, and the
  grader already parses every format.
- **Decision:** one tool, `submit_answer(answer: string)`. Its argument is
  written verbatim as the `response` line of the responses file. The runner does
  not parse, normalize, or validate the answer.
- **Consequences:** `unparseable` reflects the LLM model's answer, not the
  runner's schema. The answer instruction, not the tool schema, tells the LLM
  model
  the expected shape. A future typed-tool experiment is a separate runner arm,
  not a change to this loop.

## EV-03 — One responses file per trial

- **Status:** accepted (2026-12-01).
- **Context:** the grader contract allows one response per `task_id`. The study
  needs 10 trials per task, so a single responses file cannot hold them without
  a trial dimension in the grader.
- **Decision:** a run writes `responses/trial-NNN.jsonl`, one file per trial
  index, each with at most one line per task. Grading and analysis treat the
  files as separate passes and join them by `task_id`.
- **Consequences:** the grader is unchanged. Paired and per-task analysis joins
  `grades/trial-NNN.parquet` by `task_id`; a missing task in one trial is
  `missing` for that trial and an infrastructure outcome in the ledger.

## EV-04 — Infrastructure failures are not LLM model failures

- **Status:** accepted (2026-12-01).
- **Context:** at 10 trials over a few hundred tasks, one provider outage
  shifts a cell's success rate enough to change its failure reading.
- **Decision:** every attempt has a status. `infrastructure_failure` covers a
  provider error after retries, a sandbox that cannot start, and a runner error;
  it is retried up to three times with exponential backoff and jitter, recorded,
  and excluded from the success-rate denominator. A 429 honours `Retry-After`;
  a 5xx or network timeout is retried; a 400, 401, 404, or 422 is not. An LLM
  model timeout, a reached limit, and a malformed submission are LLM model
  outcomes.
- **Consequences:** the success rate has an explicit denominator, and a resumed
  run does not double-count. A run with a high infrastructure rate is reported
  as such rather than read as a hard task set.

## EV-05 — A cell fails below a success rate over ten trials

- **Status:** accepted (2026-12-01), owner.
- **Context:** the paper claims agents fail consistently on some tasks. That
  needs an operational rule fixed before the run, not chosen after seeing the
  numbers.
- **Decision:** a cell is a mode plus a declared task slice. Over 10 trials,
  a success rate below `0.40` is a strong failure, `0.40` to `0.70` is a
  consistent failure, and `0.70` or above is not a failure. A cell with fewer
  than 10 LLM model outcomes is `underpowered` and is not a failure.
  `correct` is
  the only success.
- **Consequences:** the default trial count is 10. The slice columns must be
  declared in the run manifest before the run, so a slice cannot be chosen to
  fit a result. The mode transition matrix, not the overall accuracy, is the
  reported result.

## EV-06 — `llm-sandbox` is the sandbox, and `bwrap` is the fallback

- **Status:** accepted (2026-12-01).
- **Context:** the tested `bwrap + systemd-run + prlimit` envelope works, and
  the `llm-sandbox` bubblewrap backend was spiked on the same host with the
  NumPy environment. `llm-sandbox` has no process-count limit and no aggregate
  cgroup memory, but it packages the rest of the policy.
- **Decision:** use `llm-sandbox` with the `bubblewrap` backend, one session per
  trial, network off, read-only mode environment, private workspace. Commands
  run under `/bin/bash`, not the library's `/bin/sh`, because the agent is told
  it has a bash tool. Wrap the run in a systemd user scope with `MemoryMax` and
  `TasksMax` for the missing aggregate limits; that scope is `[missing]`
  ([`runner.md#7`](runner.md#7-sandbox)). Keep the custom `bwrap` wrapper as the
  fallback if a per-call process limit is needed.
- **Consequences:** the sandbox policy is versioned and hashed into the run
  identity. Adopting the custom wrapper later is an adapter change, not a change
  to the runner contract.

## EV-07 — The LLM model sees only the prompt-only row

- **Status:** accepted (2026-12-01).
- **Context:** the prompt-only view is the answer-free serving artifact. The
  runner may need release columns for scheduling that the view does not carry,
  and a leak would invalidate every failure claim.
- **Decision:** the message sent to the LLM model contains the prompt-only
  `prompt`, the runner's system prompt, and the per-format answer instruction.
  Release columns read for scheduling are reduced to `task_id` and the declared
  slice values before materialization, and no answer column, choice pool,
  tolerance, scoring rule, or gold answer is read into the task context or the
  transcript.
- **Consequences:** leakage is a code-review and test concern, not an LLM model
  behavior. The transcript test asserts that the serialized task context has
  no answer column.

## EV-08 — The provider layer is the `openai` SDK with a configurable base URL

- **Status:** accepted (2026-12-01).
- **Context:** OpenAI, OpenRouter, DeepSeek, and a local vLLM server expose
  OpenAI-compatible chat completions. A per-vendor SDK duplicates the request
  path and the tool-call encoding, and the study compares LLM models, not
  vendor SDKs.
- **Decision:** the runner uses the `openai` Python SDK. `base_url` selects the
  endpoint, `model` selects the LLM model id, and `api_key_env` names the
  environment variable that holds the key. The key is never written to a config
  file, a manifest, or a transcript.
- **Consequences:** one request path and one tool-call shape for every endpoint.
  A vendor-only feature is out of scope unless the endpoint exposes it through
  the compatible API. A changed client or decoding setting is a run-identity
  change, not a scoring change.

## EV-09 — The study decodes at temperature 1 under a hard cost cap

- **Status:** accepted (2026-12-01), owner.
- **Context:** the October runs used temperature 0, which collapses ten trials
  into one sample. The study needs trial-to-trial variation to say a cell fails
  consistently. At the same time the budget is fixed at $40, and a 128k output
  cap makes an unbounded run able to spend it quickly.
- **Decision:** the study settings are fixed before the run: temperature 1; the
  seed is sent where the endpoint supports it and recorded either way; 128,000
  output tokens per completion; up to 10 tool-use turns in `numpy` and
  `cadquery`, where one turn may issue any number of bash calls; no retry round
  in `no_tools`; the endpoint's reasoning effort pinned explicitly when it
  exposes one, because an unset effort is a provider default and not a stable
  study setting; and a $40 provider-spend cap enforced by the runner. The cap
  is the provider-reported cost from the response usage (OpenRouter returns
  `usage.cost`; another endpoint may use a different field), summed over the
  trial's completions. There is no local price table, and an endpoint that
  reports no cost is not eligible for a capped study. Reaching the cap stops the
  run and leaves later attempts unlaunched.
- **Consequences:** a per-task rate becomes a sample, so ten trials estimate a
  distribution rather than repeat one answer. The settings are part of the run
  identity, so a run at another temperature is a different run, not a resume.
  The cap is a stopping rule, and the report states how many attempts it
  removed.

## EV-10 — A five-trial canary screens cells before the ten-trial run

- **Status:** accepted (2026-12-01), owner.
- **Context:** ten trials on every cell spends the budget before it is known
  that the cell fails at all. The study should stop spending on a slice once
  the slice clears a short run, and spend the saved trials on breadth.
- **Decision:** every cell gets five trials. A cell at or above `0.70` is not
  escalated and keeps five outcomes; a cell below `0.70` gets five more and is
  judged at ten. The canary trials are the first five of the promoted cell, so
  promotion is five additional trials, not a rerun.
- **Consequences:** the failure table contains only cells with ten outcomes,
  and a cleared cell is reported as `not escalated`, with its five-trial
  interval, never as a pass at ten. The promotion spend is the part the cost
  cap truncates first.

## EV-11 — The analysis unit is the predicate multiset

- **Status:** accepted (2026-12-03), owner. This supersedes the 2026-12-01
  family-cell form.
- **Context:** a task is a multiset of clue predicates and reference
  conditions, not one label. "Task family" has no release column and no clean
  definition; the balance row is the predicate multiset, and its operation
  marginal is the clue-operation counts. A single-valued axis is a projection
  of that multiset, not a capability family.
- **Decision:** the analysis unit is the clue-predicate/clue-operation slice. A
  predicate or operation row counts the tasks that contain it; rows overlap and
  do not sum to the task count. `answer_meaning`, `answer_format`, and the task
  reasoning step count are single-valued projections reported as secondary
  cells. `target_category` is coverage only and is not a failure cell. Clue type
  remains a presence-only diagnostic. A slice cell holds at least five tasks;
  an intersection of two projections is descriptive unless it reaches that
  count.
- **Consequences:** the report can claim a consistent-failure slice for a
  predicate or operation, and a projection result for a single-valued axis, but
  not a "family" result. A task carries several predicates, so a predicate
  failure is a consistency diagnostic, not an identified cause. The task
  selection covers the slices rather than their Cartesian product, and the
  slice counts are recorded in the run manifest.

## EV-12 — A trial's trace is published in the Hub's session trace format

- **Status:** accepted (2026-12-03), owner.
- **Context:** the failure claims rest on traces a reader must be able to
  inspect, the traces are to be released, and a review tool is wanted that shows
  the LLM model's reasoning next to the call it led to. A bespoke format would
  need its own loader and viewer before anyone could check a claim. The Hub's
  Session Trace Simple Format is JSONL, carries `reasoningContent` and
  `toolCalls`, and renders in the Hub trace viewer.
- **Decision:** each trial is projected into one STS-Format file under `traces/`
  with `harness` `cadqa.eval`, from the append-only transcript and the attempts
  ledger. The projection is deterministic and derived: it is an export, not a
  second record, and `eval traces` produces it. A run never exports on its own,
  because the transcript is the record and publishing is a decision. The
  endpoint's reasoning is captured on the completion and on the assistant
  transcript entry so it reaches the session trace.
- **Consequences:** a released run needs no converter and no viewer work, and
  the runner's extra fields (tokens, cost, served tier, exit code) ride beside
  the format's own, ignored by a viewer that does not know them. A projection
  change is a contract change in [`runner.md`](runner.md) and a test change, not
  a data migration, because no run state depends on the export. The transcript
  and the session trace stay JSONL for different reasons: the transcript is
  per-event control state written while the run works, and the session trace is
  the format the viewer reads; neither is bulk table state.

## EV-13 — Terminal concurrency is capped independently of LLM concurrency

- **Status:** accepted (2026-12-03), owner.
- **Context:** the attempt bound (`--workers`) originally controlled both the
  LLM model calls and the sandbox work. The LLM model call dominates a trial's
  wall time, while terminal execution is short and much more
  resource-sensitive.
  At 32 and 100 concurrent numpy attempts, bubblewrap seccomp BPF export failed
  with `Operation canceled (code -125)`, and lowering the attempt bound fixed
  the sandbox but also throttled the LLM model calls.
- **Decision:** keep the attempt pool separate from terminal capacity.
  `--llm-concurrency` bounds attempts (default 100); `--shell-concurrency`
  bounds concurrent bash executions through one `ShellPool` shared by the run
  (default 8). A sandbox session is created lazily on the first bash call, so
  an attempt waiting on the LLM model, or never using tools, holds no terminal.
  Bubblewrap session startup is serialised and executions take a pool slot.
- **Consequences:** a high attempt bound no longer multiplies live sandbox
  sessions, and terminal capacity is a resource guard rather than an LLM model
  condition. The per-message batch is still capped at eight; the global pool is
  the outer bound. A run that needs more terminal throughput raises
  `--shell-concurrency`, not the attempt bound.

## EV-14 — A completion is streamed, and a failed stream keeps what it received

- **Status:** accepted (2026-12-03), owner.
- **Context:** a one-shot request gives no evidence until it finishes. When a
  flex request stalled, the runner saw only an infrastructure failure and could
  not tell whether the LLM model had reasoned and the endpoint stalled, or the
  endpoint had not started the completion. The one-shot response also hid
  reasoning that the endpoint exposes only as stream deltas: a streamed `low`
  request to `DeepSeek-V4.1-Flash-1017` returned 88 reasoning characters and
  `reasoning_tokens` 24 where the one-shot response had returned none.
- **Decision:** stream completions by default (`stream = true`), request
  `stream_options: {include_usage: true}`, and accumulate content, reasoning,
  tool-call fragments, usage, and the served tier from the deltas. A stream
  failure raises a provider error carrying the reasoning and content received
  so far; the runner records them as an `assistant` transcript entry before the
  `error` entry, and the attempt reason names both counts. `stream = false`
  keeps the one-shot path for an endpoint that does not implement stream
  options.
- **Consequences:** a stalled run is diagnosable from its own transcript, and
  reasoning that the endpoint only streams is no longer lost. Streaming does
  not change the resulting `Completion`, so the study's decoding identity is
  unchanged except for the recorded `stream` flag. Per-chunk tool calls are
  reassembled by index, so a call split across chunks parses once.

## EV-15 — A tool-mode trial ends with a forced submission turn

- **Status:** accepted (2026-12-03), owner.
- **Context:** the ten-tool-turn budget was followed by an eleventh completion
  that still carried the `bash` tool. An LLM model that kept debugging called
  `bash`, got `tool turn budget exhausted`, and the loop ended with an empty
  response. In the 2026-12-03 numpy canary, 11 of 30 trials ended that way:
  9 hit the turn budget or wall clock and 2 were sandbox retries, while the 19
  that submitted were 17 correct. A `no_submission` therefore mixed "ran out
  of budget" with "could not answer", and the unsubmitted rows were scored
  `unparseable` rather than as LLM model answers.
- **Decision:** a tool-mode trial has ten tool-use turns plus one submission
  turn. The submission turn sends only the `submit_answer` schema, forces
  `tool_choice` to that function, and uses a 120 s request timeout. It runs
  after the tenth tool-use turn, and also after the wall clock stops the tool
  loop, so a trial cut short by either limit still gets one final answer
  attempt. Its completion is recorded in the transcript and its tokens and cost
  are added to the trial. If it still does not call `submit_answer`, the
  attempt is `no_submission` with `submission turn did not submit` in the
  reason.
- **Consequences:** a tool-mode `no_submission` now means the forced turn
  failed, not that the tool budget ended. Accuracy is measured on an answer
  whenever the LLM model can produce one, and the cost of the extra turn is
  bounded by the 120 s timeout. A forced answer is not a better answer: it is
  recorded like any other completion, and a wrong or unparseable answer still
  scores as such.

## EV-16 — Mode prompt text is data and part of the run identity

- **Status:** accepted (2026-12-03), owner.
- **Context:** `mode_tool_text` was Python code, while
  `system_prompt_sha256` hashed only `prompts.yaml`. A change to the numpy
  wording would not change the run identity, so a resume could silently mix two
  prompts. The numpy wording also told the LLM model "there is no CadQuery"
  while the system template said "the user gives you a CadQuery program"; the
  2026-12-03 traces show every numpy failure opening with a CadQuery/OCP
  discovery command, and one attempt spending 12 of 14 calls searching for a
  library that could not be installed.
- **Decision:** the per-mode text and the forced-submission text live in
  `prompts.yaml` and are fields of `PromptSet`, so `prompt_set_sha256` covers
  them. The numpy text says the tool is optional, CadQuery and OCP are absent
  and must not be searched for, imported, or installed, the program is a
  description of the solid rather than something executable, and the LLM model
  should reserve the last two tool turns for `submit_answer`. The prompt set is
  version 3.
- **Consequences:** a prompt change always starts a new run identity; it cannot
  resume an older run with mixed text. The numpy canary becomes a clean
  prompt experiment against the earlier streamed run. The wording remains
  reviewable data, not code.

## EV-17 — The tool-turn budget and shell-call cap are run settings

- **Status:** accepted (2026-12-03), owner.
- **Context:** ten tool-use turns is the study default, not a property of the
  harness. A one-call cadquery experiment needs one bash execution plus the
  forced submission turn, and a one-turn budget can still carry several bash
  calls in one assistant message. Editing the constant for the experiment would
  make the result depend on a build, and a resumed run could not tell the two
  budgets apart.
- **Decision:** `max_tool_turns` and `max_shell_calls` are `RunRequest` fields,
  `RunIdentity` fields, and CLI flags. `max_tool_turns` defaults to ten and
  counts tool-use turns; `max_shell_calls` is unset by default and caps total
  bash executions in a trial. Both are recorded in the run identity, so a
  budget change starts a new run. `--prompts` selects an alternate prompt set,
  whose hash is already part of `system_prompt_sha256`.
- **Consequences:** the one-call cadquery run is a separate identity and cannot
  resume a ten-turn run. The shell cap counts executions, not messages, so the
  experiment is exactly one CQ call and one forced submission call. The default
  study keeps ten turns and no shell cap, and an explicit `--max-shell-calls`
  refusal is a tool result the LLM model reads, not an attempt failure.

## EV-18 — The answer must arrive as a `submit_answer` tool call

- **Status:** accepted (2026-12-03), owner.
- **Context:** the 2026-12-03 Hy4-flash `no_tools` canary scored 24/30 by the
  grader but reached only 11/30 `completed` attempts: 19 trials wrote the JSON
  answer as message text instead of calling `submit_answer`, so the harness
  recorded them as `no_submission`. MiMo-V2.6-Flash mostly followed the tool
  convention (28/30). Both rows were graded from the recorded text, which made
  the no-submission count and the correctness count describe different things.
- **Decision:** the system prompt states that the answer must arrive as the
  `submit_answer` tool call and that a text answer is not a submission, and the
  `no_tools` mode text says to submit through that tool. The prompt set is
  version 4.
- **Consequences:** a text-only completion stays a `no_submission` attempt, and
  the grader still scores its recorded text, so both the behavioural count and
  the correctness count remain available. The version bump changes
  `system_prompt_sha256`, so a resume cannot mix the two prompt sets. This does
  not change the tool schema, the grading rule, or the answer parsing.

## EV-19 — The submit tool is typed and selected by `answer_format`

- **Status:** accepted (2026-12-04), owner.
- **Context:** the dataset contract already says `answer_format` selects the
  harness's submit tool
  ([`evaluation.md`](../../dataset/implementation/evaluation.md#2-prompt-only-view)),
  and the previous harness used typed `submit_label`, `submit_number`,
  `submit_coordinate`, and `submit_bbox` tools. `EV-02` replaced them with one
  `submit_answer(answer: string)`, so a correct answer must be JSON-encoded
  inside a JSON string. That adds a second task — JSON syntax — to a benchmark
  whose claim is about CAD reasoning, and a serialization slip is graded
  `unparseable` rather than `incorrect`. The prompt-only view already carries
  `answer_format`, so the runner can select the tool without reading an answer.
- **Decision:** one submit tool per `AnswerFormat`, selected deterministically
  by the runner from the row's `answer_format`, never by the LLM model:
  `submit_choice`, `submit_number`, `submit_integer`, `submit_boolean`,
  `submit_coordinate`, `submit_bbox`, and `submit_structured`. The tool takes
  typed arguments; `submit_coordinate` takes `x`, `y`, and `z`, and
  `submit_bbox` takes `min` and `max` arrays. The runner serializes the typed
  arguments into the existing `{"answer": ...}` response envelope, so the
  grader contract is unchanged. The forced submission turn exposes and forces
  only the row's submit tool. For `structured`, the runner builds the tool
  schema at runtime from a registry keyed by
  `(answer_schema_version, answer_meaning)`; an unknown key is a configuration
  error before the run, not a fallback. The prompt set is version 5.
- **Consequences:** the tool schema hash covers every submit schema the selected
  rows use, keyed by answer format and, for `structured`, by answer schema
  version and meaning. A run under the old text tool is a different arm and
  cannot resume or be compared with this one without saying so. `unparseable`
  now means a provider that ignored the schema, not a JSON envelope the LLM
  model was asked to hand-write. A `structured` meaning added without a registry
  entry stops the run at selection.

## EV-20 — The harness prompt does not name the dataset

- **Status:** accepted (2026-12-04), owner.
- **Context:** the system prompt is written into every published session trace
  ([`runner.md`](runner.md#4-run-identity-and-resume) and `E-R10`), and the
  dataset is about to be public. “You are solving a CAD-QA task” adds no
  information to “the user gives you a CadQuery program and a question about
  it”, but it names the benchmark, gives the LLM model an eval cue, and becomes
  a permanent fingerprint in the released traces and any training data derived
  from them.
- **Decision:** the system prompt describes the work, not the dataset. The
  opening sentence is “The user gives you a CadQuery program and a question
  about it.” The prompt does not contain the dataset or benchmark name. The
  prompt set is version 5, the same bump as `EV-19`.
- **Consequences:** the prompt hash changes, so version-4 runs remain a separate
  arm. The benchmark is still identifiable from its public artifacts; the
  prompt itself no longer supplies the label.
