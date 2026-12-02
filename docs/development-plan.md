# Development plan

**Status:** active, 2026-10-07. Based on the plan
`plans/oct/7/restructure-docs.md`. This is the project-level plan (what to build
and in what order); the restructure plan is about how the docs are organised. A
live, owner-facing checklist lives in `_audit/owner-audit-todo.md`.

## Goal

Complete the project: an immutable, verified benchmark; refreshed baselines; a
small LLM model that beats its base and the baselines without collapsing
reasoning (H2, P0); a measured transfer to BenchCAD (H3, P1); and, as a P2
stretch, a tuned model that beats its teacher on the same harness.

## How work proceeds

- Phases run in order. Each has a pass condition;
  **no GPU budget is spent before the audit is green.**
- Every task carries a priority: **P0** thesis-critical, **P1**
  thesis-important, **P2** venue extras (may never execute).
- Every result names its environment pin, seed, dataset revision, and exact
  command.
- Every LLM model call records reasoning, output, and tool call distinctly.

**Phases and priorities are different axes.** `Phase 0`–`Phase 6` are the
schedule. `P0`–`P2` are requirement scopes; in the dataset they are also the
implementation order (`DS-ADR-01`), and the generator's work items are numbered
by them (`P0-W2` and so on; `P0-W1` is the historical contract-close-out name,
not a work item). They are different number spaces.

## Current scope (2026-12-01)

The owner recorded that the deliverable is the dataset submission due
2026-12-04, and that no LLM model is trained and no transfer evaluation is run.
`Phase 2`–`Phase 4` are not on the current path: they stay in this file as
design, not as scheduled work, and their pass conditions are not submission
criteria. `Phase 5` still applies, scoped to the dataset release. The
dataset-side evaluation material (`generator eval`) remains a release
deliverable because a consumer scores answers with it
([`evaluation.md`](dataset/implementation/evaluation.md)); it does not invoke an
LLM model.

Read the Goal above against this scope: the verified benchmark release is the
current deliverable; the training result (H2) and the transfer (H3) are not. The
dataset work list and its submission cut are in
[`plans/nov/21/dataset-implementation-plan.md`](../plans/nov/21/dataset-implementation-plan.md#submission-scope--dataset-only-2026-12-01).
The dataset requirements PRD keeps its training rationale: training and transfer
would be a separate paper, and the dataset submission does not depend on them.

## Phase 0 — Trust audit (no GPU) [P0]

Establish what the code actually does, so later numbers are trustworthy. The
owner-facing checklist is `_audit/owner-audit-todo.md` (group C); the program is
`plans/oct/8/trust-audit.md`.

- Highest-risk items: the grader
  (`train_and_eval/grading/grade.py::grade_public_private`) versus the reward
  (`train_and_eval/...::reward_cadqa`); `run_code` sandbox isolation; vLLM
  versus transformers output parity; SFT prompt masking; the environment pins.
- Consolidate one runnable verification command per pipeline step (see
  `docs/dataset/requirements/PRD.md`,
  `train-and-eval/fine-tuning/requirements.md`).

**Pass condition:** every load-bearing component is `verified` or explicitly
`blocked`.

## Phase 0a — Repo restructure (mechanical) [P1; fan-out implemented]

**Done (2026-10-08).** `cad_qa/` is renamed to `dataset/` (generation only), and
all training/evaluation logic — `cad_qa/evaluation/` →
`train_and_eval/grading/`, the eval CLI, and the Harbor runner/grader — lives in
`train_and_eval/`. The two packages are coupled only by the rows IO contract.
Folder fan-out CI is implemented in `tools/ci_cd/check_fanout.py` and wired into
pre-commit and the `quality-and-plan` CI job.

The `train_and_eval/` tree is currently deleted from the working tree. That is a
working state, not a scope decision: the training and evaluation stack remains
part of the project, and whether it is rewritten, replaced, or retired is the
owner's later call. The evaluation contract stays with
[`train-and-eval/evaluation/`](train-and-eval/evaluation/README.md), not with
the dataset generator.

## Phase 0b — Prior-art code mining [P1]

Survey established open-source training/RL/data pipelines and pick a base to
learn from or build on. See `prior-art.md`. Pass condition: the base-pipeline
decision is recorded (FT-D11) before Phase 3 design.

## Phase 1 — Freeze the benchmark [P0]

- Freeze the dataset actually used for the submission (first run ~1–2k rows)
  with a group-safe held-out split. The regenerated ~10,000-row
  `benchmark-release` tier is a **contingency** for scale/public release, not a
  prerequisite for the submission; the 1,445-row release is superseded. (A
  public benchmark-release claim still follows the release requirements in
  `docs/dataset/requirements/PRD.md`.)
- Build and freeze the held-out test; assert no train/test row or CadQuery
  program overlap.
- Close the 1-step synthesis gap and run the 6–10 pilot. The release ladder is
  `{1..10}`: 1–5 P0, 6–10 P1 gated by the selection pilot and manual review
  (dataset PRD §6.1). 0-step is not used.
- Fix `json`/`number` teacher coverage (training path; not a submission
  criterion).
- Publish with tagged revision hashes.

**Pass condition:** immutable test set with group-safe splits; the
`benchmark-release` report's failing gates are recorded as known limitations.

Phase 1 implements the dataset requirement scope in priority order. The ordered
work lists, exit criteria, and the requirement-to-item mapping are in
[`plans/nov/21/dataset-implementation-plan.md`](../plans/nov/21/dataset-implementation-plan.md).

- The `P0` list ends with the first real release: task reasoning steps 1–5, the
  P0 task vocabulary, and the P0 checks.
- The `P1` list adds the 6–10 tiers behind the section 6.1 release gate, the P1
  task vocabulary, cumulative split preservation, the P1 balance bounds, and
  publication.

## Phase 2 — Refresh baselines [P1; `no_tools`/`cadquery` P2]

Run cost-effective models on the primary `numpy` harness over the hard slice;
log every call; grade with the audited grader. Re-run or retire the stale
shortcut baselines. See `train-and-eval/evaluation/baselines.md`. This is the
LLM-model R-5 claim; the dataset-side floor is the P1 `03b` R-5 quality gate in
[`plans/nov/21/dataset-implementation-plan.md`](../plans/nov/21/dataset-implementation-plan.md#p1-work-list).

**Pass condition:** baseline tables reproducible; grader verified; outputs
archived.

## Phase 3 — Reasoning-preserving fine-tuning [SFT P0; GRPO P1]

Design first (FT-D11 plus `train-and-eval/fine-tuning/pipeline/00-overview.md`):

- format via constrained decoding where possible;
- prompt-masked SFT, bounded epochs, if SFT is used;
- on-policy reasoning (student rejection sampling and/or GRPO) with shaped
  reward, release-hop `{1..10}` tier gating (1–5 P0, 6–10 P1), entropy
  monitoring, and checkpoints.

Pilot on the lowest main tiers (hops 1–2) before scaling; the 6–10 tiers need
their own pilot and manual review before they enter the release.
**Pass condition:** full held-out-test number; improvement over base and
baselines; H3 transfer reported.

## Phase 4 — Evaluation and analysis [core P0; `no_tools`/`cadquery` P2]

base / SFT / RL on the primary `numpy` harness, by hop and answer format;
learning curve; reasoning length; transfer to a second dataset; error taxonomy.

## Phase 5 — Write [thesis P0; venue-grade paper P2]

Fill the manuscript with real numbers, tables, and figures; verify citations;
add the audit as the thesis validation appendix.

## Phase 6 — Clean code [P2]

Declared names match the glossary. The checker reports them by default, and
`tools/ci_cd/dont_say_names_baseline.txt` is at **0**: a new incomplete name
fails the check rather than joining a backlog.

```bash
uv run python tools/ci_cd/check_dont_say.py \
  --ratchet tools/ci_cd/dont_say_baseline.txt \
  --names-ratchet tools/ci_cd/dont_say_names_baseline.txt
```

The remaining prose hits are the docs sweep, tracked in
`_audit/dont-say-worklist.md`.

## Cross-cutting rules

- **Reproducibility.** Move the environment pins out of the gitignored `runs/`
  into tracked files; emit a run manifest (env, seed, dataset revision, command,
  checksums) per result.
- **LLM logging.** Reasoning, output, and tool call recorded distinctly,
  everywhere.
- **No silent data loss.** Rejected rows and failed runs are recorded.
- **Monitoring.** GPU/API jobs checked every ~3–5 minutes; artifacts preserved
  before teardown.

## Open questions

See `_audit/owner-audit-todo.md`. This doc adopts decisions as they resolve.

## Resolved questions

None yet.
