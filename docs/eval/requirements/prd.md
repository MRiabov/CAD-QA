# PRD — CAD-QA evaluation

**Status:** draft for owner review, 2026-12-01.

**What this document is.** The product requirements for evaluating LLM models
on the CAD-QA release. It states what the measurement must show, at what scale,
and what counts as done. It does not describe how the runner is built; that is
[`../implementation/runner.md`](../implementation/runner.md).

**Parent.** [`../../PRD.md`](../../PRD.md) owns the project's research
questions. This document makes the evaluation half concrete now that no LLM
model is trained.

**Supersedes.** The training-arm evaluation in
[`evaluation/plan.md`](../../train-and-eval/evaluation/plan.md) (H1–H4,
dose-response, transfer). That design assumed trained arms; this one does not.

---

## 1. What the user gets

- A reproducible measurement of how a set of LLM models performs on the CAD-QA
  release, in three access conditions.
- A failure-mode result: which task cells fail consistently, and which failure
  changes when compute or a CAD kernel is available.
- Evidence that the grader gives a clean, deterministic reward on the same
  tasks: one answer text, one score, no LLM judge.
- A reusable local runner, not a hosted service: no Docker, no Harbor, no cloud
  runner, no training.

The result is a failure study with a usable reward, not a leaderboard. A
leaderboard number would hide exactly the variation the paper is about.

## 2. The claim

The paper makes three measurable statements.

1. **Some cells fail consistently.** Over 10 trials in a cell, the success rate
   is below `0.40` (strong failure) or below `0.70` (consistent failure).
2. **The failure depends on access.** The same task can fail with no tools,
   fail with NumPy, and pass with CadQuery, or fail in every mode. The pattern
   across the three LLM harness modes is the result, not the average over them.
3. **The reward is usable.** The grader is deterministic, and the set is not
   saturated: cells with a mixed pass rate exist, so a policy has something to
   learn; all-fail cells are hard but inert, and all-pass cells are saturated
   and carry no signal.

## 3. Unit of analysis and the five axes

A task is one CAD-QA release row: one `task_id`, one prompt, one program, and a
mixture of clue types. A family is a group of tasks that share a value on one
of the five task dimensions in
[`task-structure.md`](../../dataset/requirements/task-structure.md#2-the-dimensions-of-a-task):

| Axis | Per task | P0 values | Study use |
|---|---|---|---|
| Task target category | single | 7 | marginal cell |
| Clue type | one per clue, so a multiset | 3 | overlapping group, diagnostic |
| Answer meaning | single | 12 | marginal cell, primary family |
| Answer format | single | 6 | marginal cell |
| Task reasoning step count | single | 1–10 (P0 1–5) | marginal cell; the study uses 7/8/9 plus a step-1 control |

Clue type is the mixed input. A five-step task carries five clue types, so a
clue-type family overlaps the others and cannot partition the set. It is
reported as presence (`tasks containing a property clue`, and so on), never as
a disjoint cell.

The primary family for the failure claim is `answer_meaning`: it is
single-valued and names a capability a reader recognises, such as centroid
estimation under `position`. The other single-valued axes are secondary cells.
An intersection of two axes is descriptive unless it holds at least five tasks.

A cell is the attempts sharing one mode and one task group. A trial is one task
answered in one mode at one trial index; an attempt is one launch of a trial,
retried only on an infrastructure failure.

The study volume selects tasks to cover the axes, not to fill their Cartesian
product. The selection enforces, within each answer meaning, a spread across
target category, answer format, and the study's step set (7/8/9 plus the step-1
control), plus a minimum task count per clue type. The selected `task_id` set
and its axis counts are recorded in the run manifest.

## 4. Access conditions

An LLM harness mode is the tool set plus the environment. One mode, one
environment, one `python`.

| Mode | Tools | Environment | The question it answers |
|---|---|---|---|
| `no_tools` | `submit` | none | Can the LLM model answer from the prompt alone? |
| `numpy` | `shell`, `submit` | Python and NumPy, no CadQuery, no network | Does arithmetic or scripting compute limit the answer? |
| `cadquery` | `shell`, `submit` | Python, CadQuery, and OCP, no network | Does the remaining failure need the CAD kernel, or does it persist? |

`no_tools` is a tool-calling loop with nothing to call except submission. It is
not a chat-only condition and not a CLI agent.

The three modes run on the same task set, paired by `task_id`. The transition
between modes is what separates a compute failure from a geometry failure from a
reasoning failure.

## 5. Requirements

| ID | Requirement | Why |
|---|---|---|
| `E-R1` | The runner reads the prompt-only view and never passes an answer column, choice pool, tolerance, or gold answer to the LLM model. | A leak invalidates every failure claim. |
| `E-R2` | The answer is a `submit` tool call. There is no answer file and no final-text scrape. | The submission is the measured interface. |
| `E-R3` | `shell` runs in a sandbox: no network, read-only mode environment, private writable workspace, no host home, no credentials, bounded CPU, memory, files, and output. | The generated code is untrusted. |
| `E-R4` | Every attempt is a ledger row with a status. An infrastructure failure is retried, recorded, and excluded from the success rate. | A provider outage must not read as a hard task. |
| `E-R5` | The grader owns the score. The runner writes one responses file per trial and shells out to `generator eval grade`. | One scoring predicate, no second implementation. |
| `E-R6` | A run is identified by its prompt-only hash, LLM model, decoding, mode, mode environment, prompts, tool schemas, task set, sandbox policy, and code commit. | Reproduce or discard. |
| `E-R7` | The failure rule and the slice set are fixed before the run. | A threshold chosen after the numbers is not evidence. |
| `E-R8` | A run resumes after an interruption without repeating a completed attempt. | A 1500-attempt run outlives one session. |
| `E-R9` | Token, tool-call, turn, and wall-clock budgets are per trial and recorded. | Cost is a real constraint. |

## 6. Deliverables

1. The runner at `eval/`, with the mode environments and the prompts as data.
2. A run directory: manifest, attempts ledger, transcripts, per-trial responses,
   per-trial grades, report.
3. A report that applies the failure rule per cell and prints the mode
   transition matrix.
4. Tests: a scripted-provider end to end test, a leakage test, a sandbox test,
   and a failure-rule test.
5. One pilot run and one study run on the declared task set.

## 7. Scale and budget

The study is capped at **$40** of provider spend. The runner enforces the cap:
when the cumulative reported cost reaches it, no further attempt is launched
and the run reports what completed. A cap that lives only in a spreadsheet is
not a cap.

Study settings, fixed before the run:

| Setting | Value |
|---|---|
| Temperature | 1 |
| Seed | Sent where the endpoint supports it; recorded either way |
| Output tokens per completion | 128,000 |
| Tool calls per trial | 10 (`numpy`, `cadquery`); 0 (`no_tools`) |
| Retry round | none (`no_tools`); tool calls are the retry (`numpy`, `cadquery`) |
| Trials per task | 10 |

`no_tools` is one completion: there is no tool to call, so a completion that
does not submit is `no_submission` and is not retried. `numpy` and `cadquery`
may call the tool up to ten times and can resubmit inside that budget.

### 7.1 Measured cost of the October runs

The 2026-10-22 step-9 runs used a close harness: the same submit-in-a-tool-loop
shape, 60 workers, temperature 0, and one cheap reasoning LLM model, on 60
step-9 tasks. They are the budget basis.

| Arm | Correct | Input tok/attempt | Output tok/attempt | Cost/attempt | Wall/attempt |
|---|---|---|---|---|---|
| `numpy`, 64k cap, one round | 60.0% | 1,444 | 40,429 | $0.024 | 193 s |
| `numpy`, with one retry round | 56.7% | 4,247 | 73,481 | $0.044 | 237 s |
| `cadquery`, 32k cap | 88.3% | 21,218 | 6,742 | $0.005 | 216 s |

Output tokens dominate. The LLM model spends about 40k output tokens thinking
in `numpy` and about 7k when it can call the kernel; the `cadquery` arm is five
times cheaper per attempt despite six tool calls. The same 60 tasks moved from
60.0% to 88.3% when the kernel was available, which is the mode effect the
study measures. In the 64k `numpy` run, 21 of 60 attempts (35%) ended with no
submit call at all: the interface-failure bucket is real and must be reported,
not excluded.

### 7.2 Canary and promotion

The study runs in two passes on 72 tasks: 12 answer-meaning families with six
tasks each, balanced across target category and answer format, at step counts
7, 8, and 9 with a 12-task step-1 control (20 per high tier).

| Part | Design | Attempts | Estimate |
|---|---|---|---|
| Canary | 72 tasks × 3 modes × 5 trials | 1,080 | ~$19 |
| Promotion | 5 more trials on each cell below 0.70 | ~540 | ~$12 |
| Total | | ~1,620 | ~$31 |

The canary is the screen. A cell (mode × task slice) at or above `0.70` over
its five trials is not promoted, and no more money is spent on that slice. A
cell below `0.70` gets the other five trials, and only those cells enter the
failure table. The canary trials are the first five of a promoted cell, not a
separate sample.

The promotion count is an estimate. From the October rates, a `numpy` cell is
promoted about 66% of the time, a `no_tools` cell about 71%, and a `cadquery`
cell about 11%; that is about 7.4 extra attempts per task. If every cell is
promoted, the run is 2,160 attempts and about $38, still under the cap. If
fewer cells fail, it finishes under budget. A five-trial promotion block starts
only if the remaining cap covers its estimated cost, so the cap truncates
promotion, never the canary.

Step counts: the study starts where failures are cheapest to find, at 7, 8,
and 9, and keeps a 12-task step-1 control so a reader can see that the easy
tier still passes. The high tiers are measured, not extrapolated. The
release-side prerequisite is that the test split carries those tiers at the
per-tier counts `DS-REQ-26` requires; the release report states them. The
default 9-step share (1%) leaves 15 test tasks at a 15% test split, below the
study's 20-per-tier design; the distribution fix is open (Q4), not a planning
rule in `03`.

At 7–9 steps every task carries seven to nine clues, so clue-type presence is
saturated and stops discriminating. The family axis at those tiers is
`answer_meaning`, and the other axes are secondary, as in section 3.

At 60 workers this is about two hours. The cap, not the wall clock, is the
binding constraint.

The 72 tasks are a stratified sample, not a probability sample of the release.
They support a claim about where failures occur and how the modes differ; they
do not support a release-level accuracy. A family cell of six tasks estimates
existence, not prevalence: its rate carries roughly ±0.2 even with ten trials
per task, because the task is the sampling unit and the trials only pin each
task's own rate.

What the volume buys: 12 family cells per mode with six tasks each, 30 canary
outcomes per family cell (60 when promoted); 72 per-task cells per mode at five
trials; a paired mode contrast on 72 tasks; and ten trials on every cell that
shows a failure. What it does not buy: a second LLM model, ten trials on cells
the canary clears, a tenth-step tier, or intersections of two axes with more
than one or two tasks. All are stated as limitations.

Two caveats. The numbers are for `deepseek/deepseek-v4.1-flash-1017` at its
measured prices; a frontier LLM model is 20 times the output price and cannot
fit this cap. And the canary is a screen, not a verdict: a cell at 4/5 is
dropped from promotion although its interval still includes a real failure, so
a dropped cell is reported as "not escalated at five trials", never as "passes
at ten".

## 8. Definition of done

- The scripted-provider test produces a responses file, grades it, and reports a
  cell whose success rate crosses a threshold.
- The leakage test fails if an answer column reaches a task context or a
  transcript.
- The sandbox test shows no network, no write outside the workspace, and a
  bounded output.
- An interrupted run resumes at the next unfinished attempt.
- A pilot run produces a report that names its cells, denominators, and
  underpowered cells.

## 9. Non-goals

- Training, fine-tuning, RL, or checkpoint selection.
- A leaderboard, a ranking, or a single headline accuracy.
- Harbor, Docker, a container daemon, or a cloud runner.
- External benchmarks and transfer claims.
- LLM-model-specific tool-call token formats.
- An LLM judge or a learned reward function.

## 10. Open questions

- **Q1.** The release has no task-family column. Is a family axis added to the
  release, or does the study stay with the existing slices? Blocks the
  family-level failure table.
- **Q2.** Is a small RL demonstration in scope, or is the reward claim argued
  from determinism and a mixed-pass-rate pool? Changes the budget, not the
  runner.
- **Q3.** Is the CadQuery mode environment viable on the chosen Python and host
  libraries? `[unverified — needs cadquery env]`.
- **Q4.** The default step shares do not fill the 7–9 study tiers. At a 15%
  test split the 9-step share (1%) leaves 15 test tasks against the study's 20,
  so either the release grows, the high-tier shares rise, or the 9-step cell is
  reported as underpowered. The owner fixes the distribution; `03` does not
  compensate for it in the plan.
