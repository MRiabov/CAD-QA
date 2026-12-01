# CAD-QA documentation

**Status:** being restructured (2026-10-07). The conventions below are the
target pattern; the existing docs (`implementation_status.md`, handoffs,
runbooks, this directory's older files) are being migrated or retired. See
`plans/oct/7/restructure-docs.md` for the plan and `development-context.md` for
the current state.

This directory is the canonical documentation for CAD-QA: a benchmark for
reasoning over procedural CAD programs (CadQuery), and a small-LLM-model
fine-tuning effort on top of it.

## Reading order

1. **`docs-conventions.md`** — how docs are structured and written. Read first.
2. **`PRD.md`** — what the project is for: questions, claims, deliverables,
   evaluation.
3. **`glossary.md`** — the canonical vocabulary. If a term is unclear anywhere
   else, it is defined here.
4. **`development-context.md`** — where the project actually is today, and its
   history.
5. **`development-plan.md`** — the phased route to completion.
6. **`general-architecture/`** — cross-cutting engineering contracts, starting
   with CI/CD.
7. **`prior-art.md`** — mined open-source training/RL/data pipelines.
8. **`research/`** — external study notes and citations for related work.
9. **`dataset/requirements/PRD.md`** — what the replacement dataset generator
   must produce. The old pipeline docs are archived.
10. **`dataset/implementation/`** — implementation docs for the dataset
    generator, including the generation pipeline.
11. **`train-and-eval/datasets.md`** — the dataset → DatasetRole assignment.
12. **`train-and-eval/fine-tuning/`** — the training pipeline.
13. **`eval/implementation/runner.md`** — the LLM model evaluation runner. The
    older `train-and-eval/evaluation/` design is stale input for it.

## Canonical references

| What you need | Where |
|---|---|
| How to write a doc | `docs-conventions.md` |
| Why the project exists | `PRD.md` |
| What a term means | `glossary.md` |
| What is true right now | `development-context.md` |
| What happens next | `development-plan.md` |
| What CI runs, and when | `general-architecture/ci-cd.md` |
| What the dataset generator must produce | `dataset/requirements/PRD.md` |
| How the release dataset is laid out | `dataset/requirements/release-dataset-contract.md` |
| How the release dataset is produced | `dataset/implementation/pipeline/00-end-to-end.md` |
| How the LLM model is trained | `train-and-eval/fine-tuning/training.md` |
| Which data we train on, and in what order | `train-and-eval/fine-tuning/data.md` |
| The post-training loop (SFT → RL-readiness gate → RL) | `train-and-eval/fine-tuning/system.md` |
| How models are evaluated | `eval/implementation/runner.md` |
| The evaluation design the rebuild replaced | `train-and-eval/evaluation/plan.md` |
| Which dataset serves which role | `train-and-eval/datasets.md` |
| Paper citations and study notes | `research/` |
| Past experiments | `experiments/` |
| Decisions | `train-and-eval/fine-tuning/decisions.md`; `dataset/requirements/decisions.md`; `dataset/implementation/decisions.md` |
| The written paper | `paper/CA2_Riabov_final.md` (with `paper/CA2_Riabov_final.tex`) |

## Conventions in one line

Layered docs (WHY / WHAT / CONTRACT / STATUS), one home per fact, stable anchors
never line numbers, one concept per word, and a glossary that governs both docs
and code.

## Archived material

The pre-restructure docs — the status log, handoffs, RL checkpoints, runbooks,
analysis reports, the paper draft, and the agent training trace previews — now
live under `_archive/`. They are **raw material**, not current specs; the docs
above supersede them. `implementation_status.md` is retired.
