<!-- dont-say: allow-file -->

# Evaluation architecture — discussion record, 2026-11-30

**Status:** working plan, 2026-11-30. Implementation update 2026-12-03:
`E4`–`E8` exist and are tested for the scripted path and were exercised live in
all three modes; `E2`'s sandbox adapter and `E3`'s two mode environments are
verified; `E9` (canary and promotion) remains. This file
records the
evaluation architecture discussion: what was decided in conversation, what was
tested on the host, and what is still open. It owns no contract. The canonical
evaluation material contract remains
[`evaluation.md`](../../../docs/dataset/implementation/evaluation.md); the
runner contract is
[`runner.md`](../../../docs/eval/implementation/runner.md).

**Why now.** The dataset P0 work is close to a release, and the owner does not
plan to train a model. Evaluation therefore stops being "does training on
CAD-QA improve a model" and becomes "how do agents and models perform on the
CAD-QA tasks." The old evaluation plan's training arms, dose-response, and
transfer claims do not apply as written. The dataset-side evaluation material
landed as `P0-W6d`; the layer that actually invokes an agent is missing.

## 1. What `P0-W6d` is

`P0-W6d` — "Evaluation material and grader" — is the dataset-side half of
evaluation. It is closed. It does **not** call an LLM, an API, or an agent.

In scope:

- `generator eval prompt-only` — projects `release.parquet` onto the answer-free
  serving columns (`task_id`, `split`, `prompt`, `prompt_sha256`,
  `answer_format`, `answer_meaning`, `answer_schema_version`).
- `generator eval grade` — reads `release.parquet` and a `responses.jsonl`,
  parses each response by its `answer_format`, compares it with the gold answer
  using the row's `scoring_rule` and `tolerance`, and writes `grades.parquet`.
- The submission contract: one response per task, statuses `correct`,
  `incorrect`, `unparseable`, `missing`; wrong answers exit 0, malformed input
  exits 1.
- Tests in `generator/internal/evaluation/` and the `generator eval` CLI test in
  `generator/internal/run/`.
- The decision `DS-ADR-20` and the contract
  [`evaluation.md`](../../../docs/dataset/implementation/evaluation.md).

Out of scope, explicitly:

- LLM model invocation, prompts, system prompt, answer instruction, submit
  tools, compute modes.
- Task materialization for an agent.
- Running agents, collecting transcripts, retries, run records.
- Any report beyond the grade summary.

The plan text is internally inconsistent about the home. The `P0-W6d` paragraph
says "implement it in the train-and-eval tree" and "does not belong under
`generator/` or `docs/dataset/implementation/`"; the same section's **Landed**
paragraph says it landed as `generator eval` with its contract in
`docs/dataset/implementation/evaluation.md`. `file-trees.md` repeats the
contradiction. `DS-ADR-20` (2026-11-27) is the decision that moved the view and
the grader into `generator`; the earlier paragraph was not reconciled.

This mismatch is a documentation defect, not an accidental scope change. It is
recorded here as an open cleanup item, not silently rewritten.

## 2. What to keep from the old evaluation design

`docs/train-and-eval/` is tagged `stale` because the code it describes was
deleted. Its evaluation half is design input, not current truth.

| Keep | Why |
|---|---|
| One deterministic scorer, answer parsing, tolerance, statuses | The contract is already rebuilt in `generator eval grade`; it is the comparison construction and scoring must share. |
| Answer-free prompt view | It is the public half of the public/private split and the only artifact an agent-side process should read. |
| LLM harness mode as a tool-access condition | `numpy` (compute without a CAD kernel), `no_tools`, `cadquery` (upper bound) remains the useful experimental axis. |
| Per-format submit tools | They force the answer shape and keep parsing out of the model loop. Add the missing `boolean` tool. |
| Metrics and hygiene | Accuracy, unparseable and missing rates, per-hop/format/target slices, pass@1 with a CI, chance correction, held-out-only rows, no answer leakage, oracle is a key-path check only, every number names its slice. |
| Baseline thinking | A key-path oracle submission, shortcut baselines, and a kernel-assisted upper bound are still useful as plumbing and floor checks. |
| Old Harbor materializer as a shape reference | Task directories, timeouts, provider pinning, and answer-file conversion are useful prior art. Do not revive its copied grader. |

| Drop | Why |
|---|---|
| Fine-tuning tree (SFT, teacher sampling, rejection sampling, GRPO, reward, RL gate, serving) | No model training. |
| Training cadence and checkpoint selection (periodic/phase-end/final, 64-row subsets, three seeds per training arm, MDE for training-arm comparisons) | These are properties of a training run, not a benchmark run. |
| H2a/H2b, H3-as-training-transfer, H4 dose-response | They need trained arms; they are not evaluable without training. H3 survives only as optional "evaluate agents on external benchmarks." |
| Model-specific tool-call token formats (gemma, LFM2.5) | A tool-loop harness controls its own protocol; the base model's native tokens are irrelevant. |
| Three independent scorers | Superseded by `generator eval grade`. |
| Old numbers and paths (708/1159, 54/205, `train_and_eval/...`) | Stale; read the current release manifest. |

The keepable parts are already implemented or are contract ideas. The old docs
should not be cited as current; if a section is reused, rewrite it into a
current contract.

## 3. Execution model

Evaluation is a batch run of a model plus a tool loop over the answer-free task
set, followed by `generator eval grade`. It is not a training loop and it does
not use Harbor, Docker, or a cloud runner for P0.

### 3.1 Modes

A mode is the tool set plus the environment. One mode, one environment, one
`python`.

| Mode | Tools exposed | Environment | Compute isolation |
|---|---|---|---|
| `no_tools` | `submit_*` only | none | none; API process only |
| `numpy` | `bash`, `submit_answer` | Python + NumPy; no CadQuery; no network | bwrap or equivalent |
| `cadquery` | `bash`, `submit_answer` | Python + CadQuery/OCP; no network | bwrap or equivalent |

`no_tools` is a **tool-calling loop**, not a CLI agent. The loop has nothing to
call except submission; that is the condition. Provider-side tools (code
interpreter, web search) must be disabled or the mode is not `no_tools`.

For `numpy` and `cadquery`, the model calls `shell(command)` and then a
`submit_*` tool. There is no `answer.json` and no file-based submission in this
contract. The harness serializes the submit call into the existing
`responses.jsonl` line:

```json
{"task_id": "cadqatask:...", "response": "{\"answer\": 25.13}"}
```

`generator eval grade` does not change.

The earlier "CLI agent" idea (opencode, Codex, Claude Code writing an answer
file) is dropped for P0. A third-party CLI agent has its own loop and would not
use our submit tool unless it were exposed over MCP; that is a separate adapter
and a different unit of measurement.

### 3.2 Submit tool

One `submit(answer: string)` tool, not one tool per `answer_format`
([`EV-02`](../../../docs/eval/implementation/decisions.md#ev-02--one-submit_answer-tool-takes-the-answer-as-text)).
The string is written verbatim as the response, so the runner never parses an
answer and a wrong shape stays visible as `unparseable` in the grade.

The model reasons in text, calls `shell` when it needs compute, and ends with a
submit call. If it ends without one, the attempt is `no_submission` and the
grader scores the last assistant text as `unparseable` or `missing`.

### 3.3 Mode environments

A mode environment is a prebuilt, pinned Python environment, not a Docker image:

```text
/home/<user>/.local/share/cadqa/envs/numpy/
/home/<user>/.local/share/cadqa/envs/cadquery/
```

Each is created with `uv venv` and a lockfile, installed once, and mounted
read-only. The shell's `python` is `<env>/bin/python`, so `PATH` decides the
mode. The other environment is not mounted, and the host Python has neither
NumPy nor CadQuery.

Tested: a venv created with the system Python 3.14 and NumPy 2.5.5, bound at
`/env`, reports `sys.prefix=/env` and imports NumPy from
`/env/lib/python3.14/site-packages`. The system Python reports
`ModuleNotFoundError: No module named 'numpy'`. CadQuery installation and import
in a `cadquery` environment are `[unverified — needs cadquery env]`; a dry-run
resolution succeeds on Python 3.14.

If a venv's `bin/python` points at a uv-managed Python under
`~/.local/share/uv`, that Python directory must also be mounted at its original
path. Invoke `python -m ...` rather than a `bin/` script whose shebang embeds
the creation path.

## 4. Sandbox and isolation

Requirement: run model-generated shell without Docker, Harbor, or a cloud
runner, on the local host, with no network in the compute modes. The shell tool
is the only place untrusted code executes; the API call stays in the trusted
harness.

### 4.1 Tested custom `bwrap` recipe

Host facts: Linux 7.0.0-44-generic; `bwrap` 0.11.1; systemd 259; cgroup v2;
`/dev/kvm` present. `bwrap` works despite
`kernel.apparmor_restrict_unprivileged_userns=1`.

Tested envelope:

```bash
systemd-run --user --scope --quiet \
  -p MemoryMax=2G -p MemorySwapMax=0 -p TasksMax=64 -p CPUQuota=100% \
  -- prlimit --cpu=60 --fsize=104857600 --nofile=256 --core=0 \
  -- bwrap --unshare-all --die-with-parent --new-session --clearenv \
       --ro-bind /usr /usr --ro-bind /lib /lib --ro-bind /lib64 /lib64 \
       --symlink usr/bin /bin \
       --ro-bind /etc/ld.so.cache /etc/ld.so.cache \
       --ro-bind "$ENV_DIR" /env \
       --bind "$WORKSPACE" /workspace \
       --proc /proc --dev /dev --tmpfs /tmp --tmpfs /home --tmpfs /root \
       --setenv PATH /env/bin:/usr/bin:/bin \
       --setenv HOME /tmp --setenv LANG C.UTF-8 --setenv PYTHONNOUSERSITE 1 \
       --chdir /workspace \
       -- /bin/bash --noprofile --norc -c "$COMMAND"
```

Verified:

- `--unshare-net`: `socket.create_connection(("1.1.1.1", 53))` fails with
  `Network is unreachable`.
- `/usr` is read-only; writing `/usr/evil` fails; the bound workspace is
  writable.
- `systemd-run -p MemoryMax=64M` kills a 200 MB touch with exit 137;
  `TasksMax=4` rejects extra forks; `prlimit --as=128M` raises `MemoryError`.
- Scope startup is about 19 ms, so per-shell-call scopes are viable at the
  intended scale.

This recipe is the fallback and the reference for what "safe subprocess" means:
namespaces plus cgroups plus rlimits, with the API key and host home outside.

### 4.2 Tested `llm-sandbox` spike

[`llm-sandbox`](https://github.com/vndee/llm-sandbox) is MIT, Python, and has
`bubblewrap` and `nsjail` backends that need no Docker. It was installed into a
temporary venv and pointed at the prebuilt NumPy environment:

```python
from llm_sandbox import LocalSandboxConfig, SandboxSession
from llm_sandbox.local.config import DEFAULT_READ_ONLY_PATHS

ENV = "/home/<user>/.local/share/cadqa/envs/numpy"
config = LocalSandboxConfig(
    network="none",
    read_only_paths=(*DEFAULT_READ_ONLY_PATHS, ENV),
    python_executable=f"{ENV}/bin/python",
    env={"PATH": f"{ENV}/bin:/usr/bin:/bin", "PYTHONNOUSERSITE": "1"},
    cpu_time_limit=10,
    file_size_limit=64 * 1024 * 1024,
    open_files_limit=256,
    max_output_bytes=64 * 1024,
)
with SandboxSession(
    backend="bubblewrap",
    lang="python",
    sandbox_config=config,
    skip_environment_setup=True,
    execution_timeout=15.0,
) as session:
    result = session.execute_command(
        "python -c 'import numpy; print(numpy.__version__)'"
    )
```

Verified:

- NumPy imports from the prebuilt env; `sys.prefix` is that env.
- `import cadquery` fails in the NumPy env.
- Network is unreachable.
- The workspace is a private `/sandbox`; `execute_command` works and files
  persist across commands in a session.
- `skip_environment_setup=True` avoids creating a venv per session.

Constraints:

- `read_only_paths` rejects `/tmp` paths, so mode environments must live outside
  `/tmp` (for example under `~/.local/share/cadqa/` or `/opt/`).
- There is no process-count limit and no aggregate cgroup memory in
  `LocalSandboxConfig`; resource limits are per-process `prlimit` values.
- There are no arbitrary writable host mounts; the private workspace is filled
  and drained with `copy_to_runtime()` / `copy_from_runtime()`.
- Local backends have no pooling or interactive sessions; files persist, but
  processes and interpreter state do not.
- Seccomp is a denylist, not an allowlist; `is_safe()` is advisory and does not
  block execution. The backend isolation is the boundary.

### 4.3 Other open-source options

| Option | What it gives | Fit |
|---|---|---|
| `bubblewrap` | unprivileged namespaces, no built-in policy | the primitive; already tested |
| `nsjail` | one jailed process per command, cgroups, rlimits, seccomp, config files | the closest single-binary replacement for the custom recipe; not installed here, needs a build |
| `llm-sandbox` | the custom recipe as a Python library | closest off-the-shelf fit; see constraints above |
| `microsandbox` | local microVMs via libkrun, Python SDK, KVM present | stronger boundary; more overhead than P0 needs |
| E2B / Firecracker | microVM sandboxes, open-source runtime, hosted/self-host | overkill for local 1500-trial runs |
| `jai` | host-native bwrap wrapper for CLI agents | setuid/sudo and opinionated; not a benchmark harness |
| `firejail` | setuid profile sandbox | desktop-oriented, not programmatic |

**Proposed choice (not accepted):** use `llm-sandbox` as the P0 execution layer
because it already packages the tested policy and avoids reimplementing a
sandbox. Keep the custom `bwrap` recipe as the fallback if a per-command
process-count limit or aggregate memory limit becomes a hard requirement. Do not
adopt microVM or cloud orchestration at this scale.

## 5. Scaling to about 1500 trials

Working assumption: a full evaluation pass is about 1500 task trials, roughly
the PRD's 10k release at 70/15/15 (`~750` validation + `~750` test). It must be
confirmed whether 1500 means tasks or attempts; the answer changes the response
schema and the statistics.

What 1500 makes non-negotiable:

- **An attempts ledger separate from the score.** Infrastructure failures
  (timeout, OOM, API error, container failure) are not model failures. Retry
  them and exclude them from the denominator with a recorded reason; never let
  them become `missing` or `incorrect`.
- **Resume.** Per-task completion records, atomic writes, and skip-completed are
  required for a multi-hour run.
- **Warm workers.** A fresh sandbox per task is acceptable only if startup is
  cheap; otherwise reuse a worker and reset a task-scoped workspace. The custom
  recipe's per-call scope is about 19 ms; `llm-sandbox`'s per-session startup
  must be measured.
- **Provider-aware concurrency.** The bottleneck is usually RPM/TPM, not CPU.
- **Pinned identities.** Container/sandbox policy version, mode environment
  hash, model version, instruction hash, prompt-only hash, task-set hash,
  temperature/seed, and code commit.
- **Transcript storage.** 1500 transcripts are modest; full tool traces can be
  gigabytes. Decide retention and compression.
- **Statistics.** Pair comparisons by task; use McNemar/bootstrap over the
  shared task set. Per-hop cells are small at this `n` and should be reported
  descriptively, not as confirmatory tests.

The 1500 number also rules out running the full mode-by-model matrix blindly:
`1500 × 3 modes × M models` grows linearly in cost and time. Start with
`no_tools` on the test split, then spend on `numpy`/`cadquery` subsets.

### 5.1 The failure rule

The owner fixed the definition on 2026-12-01: a cell fails when, across 10
trials, the success rate is below `0.40` (strong failure) or below `0.70`
(consistent failure). The operational form, the denominator, and the
`underpowered` case are in the report contract
([`Failure rule`](../../../docs/eval/implementation/report.md)); the
rule is [`EV-05`](../../../docs/eval/implementation/decisions.md).

A family is a cell on one of the five task axes, not a release column; the
primary family is `answer_meaning` because it is single-valued
([`EV-11`](../../../docs/eval/implementation/decisions.md)). Clue type is a
multiset and is reported as presence only. `1500` is treated as attempts.

A five-trial canary screens every cell first; only a cell below `0.70` is
escalated to ten trials
([`EV-10`](../../../docs/eval/implementation/decisions.md)).
The study volume is 72 tasks (12 answer-meaning families × 6) at step
counts 7, 8, and 9 with a 12-task step-1 control; the high tiers are measured,
not extrapolated. The $40 cap is enforced by the runner.

### 5.2 Build the loop first

The discussion is settled enough to implement. The transition matrix, failure
taxonomy, and intervals are computed from the attempts ledger after a run; they
do not gate the loop. `E1` is done, and `E2`, `E3`, and the live-provider check
are verified. The next work is `E9` (the canary and promotion).

## 6. Open decisions

| ID | Decision | State |
|---|---|---|
| `E-D1` | `llm-sandbox` vs the custom `bwrap` adapter | accepted: `llm-sandbox`, `bwrap` fallback ([`EV-06`](../../../docs/eval/implementation/decisions.md#ev-06--llm-sandbox-is-the-sandbox-and-bwrap-is-the-fallback)) |
| `E-D2` | Unit under test: model plus our tool loop, or third-party CLI agents | accepted: LLM model plus our tool loop; CLI agents a separate adapter |
| `E-D3` | Is "no CAD kernel" environment-enforced (no CadQuery, no network) or transcript-audited? | accepted: environment-enforced |
| `E-D4` | Do 1500 trials mean tasks or attempts? How many trials per task? | accepted: attempts; 10 trials per cell ([`EV-05`](../../../docs/eval/implementation/decisions.md#ev-05--a-cell-fails-below-a-success-rate-over-ten-trials)) |
| `E-D5` | Where does the runner live, and in which language? | accepted: `eval/`, Python ([`EV-01`](../../../docs/eval/implementation/decisions.md#ev-01--the-runner-is-a-consumer-tool-under-eval)) |
| `E-D6` | Does the prompt-only view and grader stay in `generator` (`DS-ADR-20`), or move to a consumer tool? | accepted: stay in `generator`; the runner uses the `generator eval` CLI |
| `E-D7` | What claim does the benchmark make: leaderboard, kernel-vs-no-kernel experiment, or external transfer? | accepted: studied failure modes plus a usable verifier, not a leaderboard |
| `E-D8` | Is the CadQuery environment viable on the chosen Python and host libraries? | open; `[unverified — needs cadquery env]` |

## 7. Work list

| ID | Work | Pass condition |
|---|---|---|
| `E1` | Write the runner contract (modes, tools, materialization, attempts, run record) | Done 2026-12-01: [`docs/eval/implementation/runner.md`](../../../docs/eval/implementation/runner.md) names every artifact and its schema. |
| `E2` | Build the sandbox adapter (`llm-sandbox` or custom `bwrap`) | Partly done 2026-12-03: the `llm-sandbox` bubblewrap adapter is in [`eval/sandbox`](../../../eval/sandbox/llm_sandbox.py) and enforces no network, a read-only host, per-command CPU, address-space, open-file, file-size, and output caps; a 3 GiB allocation fails inside it. Open: an aggregate process-count and memory cap for the whole run, which [`runner.md#7-sandbox`](../../../docs/eval/implementation/runner.md#7-sandbox) marks `[missing]`. |
| `E3` | Build the two mode environments with pinned lockfiles | Done 2026-12-03: `numpy` (Python 3.12, NumPy 2.5.5) imports NumPy and cannot import CadQuery; `cadquery` (Python 3.12, CadQuery 2.8.0) imports CadQuery and builds a box; both are read-only mounts with install-disabling `pip` shims. |
| `E4` | Materialize task directories from `prompt-only.parquet` | Done 2026-12-03 in the contract's shape: the runner builds the system instruction and user prompt in memory and never writes a task directory, so no gold or private column can leak; [`runner.md#6-tool-loop`](../../../docs/eval/implementation/runner.md#6-tool-loop) is authoritative. |
| `E5` | Implement the tool loop and the `bash` / `submit_answer` tools | Done 2026-12-03: a scripted model calls `bash`, then `submit_answer`, and the answer text is written to `responses/trial-000.jsonl`; several calls in one message run as one batch. |
| `E6` | Add attempts ledger, run manifest, and resume | Done 2026-12-03: an interrupted run resumes without repeating a terminal attempt, and infrastructure failures are separate rows. |
| `E7` | Wire `generator eval grade` and the report | Done 2026-12-03: a live run produced `grades/trial-000.parquet` through the Go grader and a `report.json` with the slices in [`report.md#3-cells-and-slices`](../../../docs/eval/implementation/report.md#3-cells-and-slices), which supersedes this row's slice list. |
| `E8` | Add an end-to-end test with a fake agent | Done 2026-12-03: the scripted-provider tests cover correct, incorrect, unparseable, and missing outcomes with no network and no real model. |
| `E9` | Run the canary (72 tasks × 3 modes × 5 trials), promote failing cells, then report | Measured time, tokens, and failure rates replace the estimates; spend stays under $40. |
| `E10` | Publish each trial's trace in the Hub session trace format | Done 2026-12-03: `eval traces` projects the transcript and ledger into `traces/` (`harness` `cadqa.eval`), with the reasoning captured per completion ([`EV-12`](../../../docs/eval/implementation/decisions.md#ev-12--a-trials-trace-is-published-in-the-hubs-session-trace-format), [`runner.md#61`](../../../docs/eval/implementation/runner.md#61-published-session-trace)). |

## 8. Evidence

Host and versions at the time of the discussion:

- Linux 7.0.0-44-generic; `bwrap` 0.11.1; systemd 259; cgroup v2; Go 1.27.4.
- `/dev/kvm` present; `podman` and `docker` present but not used.
- `bubblewrap` works unprivileged despite the AppArmor restriction because the
  installed binary is allowed; `unshare -Urn` alone fails with
  `write failed /proc/self/uid_map: Operation not permitted`.
- `llm-sandbox` was installed into a temporary venv and run against
  `/home/<user>/.local/share/cadqa/envs/numpy`; the results above are from that
  run.

The temporary spike scripts are not repository artifacts. The recipe and the
observed results are recorded here so the spike can be reproduced.

## 9. Non-goals

- Training or fine-tuning a model.
- Reviving Harbor or the old `train_and_eval/` tree.
- Docker or a container daemon for P0.
- Cloud or microVM orchestration before a local 1500-trial run works.
- Deciding the benchmark claim in this plan; that belongs in the current
  requirements/evaluation contract.
