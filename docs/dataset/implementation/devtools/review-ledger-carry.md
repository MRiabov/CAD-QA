# Review ledger carry

**Status:** available, 2026-11-30. Seeds a run's dataset release task review
ledger with the rows an earlier run already reviewed.

## Why this exists

The task review ledger lives inside a run directory, and any declared-input
change allocates a new run directory (`run-contract.md`). A `prompts.yaml` edit,
a component version bump, or a new plan seed therefore starts a new run with an
empty ledger, even when most task content is byte-identical. The review gate's
key is content-addressed — `(task_id, definition_sha256, prompt_sha256)` — so a
row whose key still matches a release row is evidence for exactly the content
the reviewer saw. Copying those rows forward preserves the judgement; a row
whose key no longer matches stays inert.

## Invocation

```bash
uv run python tools/manual-verification/carry_review_ledger.py \
  --from runs/run0007/05-validate-and-export-release/review-ledger.parquet \
  --run-dir runs/run0008
```

Run it before opening the [dataset browser](dataset-browser.md), or while the
browser is closed: both append to the same ledger. `--to` overrides the target
ledger path (default
`<run_dir>/05-validate-and-export-release/review-ledger.parquet`). `--release`
names the release table used to count matching keys; without it the tool looks
for a `release.parquet` under the run's `05` directory and, when none exists
yet, still merges but reports matching as unknown. The release table carries the
prompt hash only, so `--definitions` supplies the `03b` definition parts the
other half of the key comes from; it defaults to the run's
`03b-construct-task-definitions` directory. Without both, the merge still
happens and matching is unknown. `--dry-run` prints the report and writes
nothing.

## Merge rule

- Read the earlier ledger and the target ledger when it exists.
- Group rows by `(task_id, definition_sha256, prompt_sha256)` and keep the row
  with the later `reviewed_at`; on equal timestamps the target ledger's row
  wins. This is the same "a later row supersedes an earlier row" rule the review
  gate applies, made deterministic across two files.
- Sort the written rows by `reviewed_at`, then by key, so a rerun with the same
  inputs writes byte-identical bytes.
- Write atomically to the target path; the earlier ledger is never modified.

A carried row keeps its original `reviewer` and `reviewed_at`. The target run
owns the copied ledger; the two runs never share a file.

## Report

The tool prints the input and output paths and:

- rows in the earlier ledger and rows already in the target;
- rows written, and how many rows a later row with the same key collapsed;
- rows whose key matches a current release row, and rows that match none
  (inert, kept, covering nothing);
- current `defect` tasks among the matching rows, because a carried defect still
  blocks the export until the task is re-reviewed.

## What it does not do

- It does not re-render, re-execute, or re-review a task.
- It does not merge gold records; a gold verdict lives in the record's own JSON.
- It does not copy the ledger into a release; `05` does that at export.
- It does not decide whether a scene still looks like the reviewed one. The key
  covers definition and prompt bytes, and a carried row carries its original
  `scene_sha256`; a graph change that leaves those hashes unchanged is not
  detected here.

## What it does not prove

A carried pass proves the reviewer approved the same definition and prompt
bytes, not that the current 3D scene is the one they saw. Treat a carried row as
prior evidence whose scene can be re-checked by opening the task, not as a fresh
review of the current render.
