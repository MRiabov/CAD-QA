# 00 end to end — full-pipeline test (TDD)

**Parent:** [`00-testing-strategy.md`](00-testing-strategy.md).

**Contract under test:** [`../00-end-to-end.md`](../00-end-to-end.md) and
[`../io-contracts.md`](../io-contracts.md).

## The test

`test_pipeline_end_to_end` — runs every pipeline stage from `01a` read CADEvolve
metadata to `05` validate and export release on the fixture pool, through the
production entry point, and asserts the release artifacts read back through the
reader a dataset consumer uses.

**Given** a pipeline fixture pool in `fixtures/pipeline-pool.json`: three
CADEvolve rows copied once into the repository as metadata, program text, and
typed packets for the `01c` fetch that replace the network, plus the small-run
`SelectionPolicy` the fixture names and the
`fixtures/release-checks-skeleton.yaml` policy (`validation_mode: skeleton`, no
checks). The test writes the three-row `cadevolve_sources.parquet` into a
temporary directory and passes it as `--external-dataset`, so the downloaded
cache is not a precondition. It supplies no external benchmark set, no support
table, and no review ledger: those are `P1-W2`, `P0-W5`, and `P0-W6` inputs.
Nothing else is mocked: CadQuery and OCP execute, the graph is built,
definitions are constructed, prompts are rendered, and the release is exported.

**When** the chain runs once with a fixed `release_seed` in a temporary runs
root; it allocates `run0001`. The end-to-end cases run in parallel, and each
owns its runs root, cache, external dataset copy, and support fixture set, so no
case observes another's run.

**Then** assert:

- every program in the coverage-fixture set either contributes at least one
  constructed task or has one failure row naming its pipeline stage and reason;
  the first pool program is the AST-rejection fixture and is not in that set, so
  it may contribute no task. The program chain reconciles from `01c` to `02c`,
  and the task chain reconciles from `03b` through `03d` and `04` to the
  exported table;
- the release selection names every exported `task_id`; an unselected candidate
  is in the candidate pool and not in the release;
- a program request that adds no program records an accepted miss and does not
  re-run `02b`; the timing report still has one executed row per program;
- every release row has a non-empty answer-free `prompt` whose `prompt_sha256`
  recomputes from its bytes, one `answer_sha256`, and one answer set;
- each constructed task's release row carries the definition's `gold_answer`
  unchanged, and that value equals the graph measurement its target entity
  carries for the answer meaning: the final solid state's volume, the target
  face's area, or, when the sample constructs one, the target edge's length.
  Every row is an M2 shape, so its `task_reasoning_step_count` is 1–3 and its
  clue list accounts for the remaining steps;
- the constructed set covers the two M2 target/answer groups this fixture pool
  carries: `solid_state`/`volume` and `face`/`area`. The pool's only non-seam
  edges are closed circular rims, so it cannot cover `edge`/`position`
  (`DS-REQ-56`) and these cylinder programs construct no `edge`/`length` task;
  edge length stays covered by the box-with-hole golden record and the edge
  oracle;
- each CADEvolve program family sits in exactly one split, and no `task_id`
  appears twice;
- every multiple-choice row carries a `choices` pool whose correct label denotes
  the answer value in its evidence;
- `manifest.json` records the generator version, the scope, the balance and
  check policy versions and hashes, the prompt template version and
  `prompts.yaml` hash, and the release seed;
- the W2 export enforces release-table validation, failure reconciliation, and
  `graph_completeness`; the manifest carries one `graph_completeness` row and it
  is a pass;
- the W2 export runs no release-check suite, no review gate, and no transfer
  overlap; the manifest's support-table and review-ledger hashes are null, and
  its four benchmark fields are null;
- `release.parquet`, `failures.parquet`, `manifest.json`, and `dataset-card.md`
  are all written, and no `support/` directory or ledger file is written;
- `run0001/run.json` exists, its `run_number` is 1, and its `run_id` recomputes
  from the canonical manifest body without the `run_id`, `run_number`, and
  `execution_environment` fields;
- a second run with the same inputs and the same runs root reuses `run0001`,
  writes byte-identical `release.parquet` and the same `release_id`, executes no
  unit, writes no part, and leaves every pipeline stage completion marker
  unchanged;
- a replan — a new plan version with the same content — reruns `03b`, re-runs
  `03d` over the same candidate pool, appends no definition part, leaves the
  accepted definition parts byte-identical, and leaves the selected set, `04`,
  and the release unchanged.

**TDD pin:** pins the program-to-task count reconciliation, the M2 group
coverage, each M2 answer against its graph measurement, split isolation, the
skeleton validation mode's check set, and the manifest fields before any
pipeline stage exists.

## Failure-mode tests

- `test_pipeline_missing_template` — a `prompts.yaml` without a required
  template stops the run before any release row is written, and names the
  template.
- `test_pipeline_known_miss` — an enforced check miss blocks the export until it
  is recorded in `known_misses`; with the entry the export proceeds and the
  manifest carries the reason.
- `test_pipeline_no_partial_release` — a failure in `05` leaves no
  `release.parquet` behind, only the failure partition.
- `test_pipeline_resume_after_interrupt` — a `SIGINT` after a fixed number of
  `02b` units leaves committed parts and no `02b` pipeline stage completion
  marker. The next run executes only the remaining programs and completes the
  release. The execution counter proves the completed units were not retried.

## What this does not prove

- That a task definition matches a golden record. That is the `03b` construction
  test, which starts at `03b-M2`.
- That the release meets its targets. That is the check policy, run by `05` and
  reported in the manifest; the W2 skeleton validation mode does not run it.
- That a task is natural or well worded. That is the review gate; the W2
  skeleton validation mode does not run it.
- That the release is free of benchmark overlap. That is the P1 transfer check;
  P0 makes no R-16 claim.
- That the dataset trains well. That is a training experiment, not a test.
