# Training and evaluation

**Status:** `stale` for code, 2026-11-21. The code this tree describes was
deleted from the working tree with the pre-rebuild generator. The tag
`before-deleting-the-old-generator-and-harness` preserves it in history.

The deletion is not a decision to scrap the training and evaluation stack. The
stack remains part of the project; whether it is rewritten, replaced, or
retired, and when, is the owner's later decision as a developer. These
documents are kept as design input for that work, not as a record of a
closed scope:

- [`datasets.md`](datasets.md) — how a dataset release reaches training and
  evaluation.
- [`fine-tuning/`](fine-tuning/) — the fine-tuning plan and its decisions.
- [`evaluation/`](evaluation/) — the evaluation plan and harness.

Read them as a record of a design, not as a description of code that exists.
Where they name a module under `train_and_eval/` or `dataset/`, that module is
gone. The current dataset contract is in
[`../dataset/requirements/`](../dataset/requirements/).
