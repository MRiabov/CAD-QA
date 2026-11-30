# 03b construct task definitions — adversarial integration test (TDD)

**Parent:** [`../../00-testing-strategy.md`](../../00-testing-strategy.md).

**Contract under test:**
[`../../../03-task-generation/03b-construct-task-definitions/README.md`](../../../03-task-generation/03b-construct-task-definitions/README.md).

This folder mirrors the authoritative `03b` folder. The test contract for this
pipeline stage is here; the phase tests are the lettered sub-documents.

## Test inventory

| Doc | Test contract |
|---|---|
| [`a-construction.md`](a-construction.md) | Golden record, validity record, redundant clues, probe deficits, target ambiguity, answer groups, prompt identity, the necessary-clue bound, and one-pass answer projection. |
| [`b-answer-semantics.md`](b-answer-semantics.md) | Answer resolution, choice pool, answer uniqueness. |
| [`c-definition-identity.md`](c-definition-identity.md) | Duplicate identity and definition immutability. |
| [`d-fill-scheduler.md`](d-fill-scheduler.md) | Fill-round ranking, fairness, budgets, stop details, ledger updates, and determinism. |

## Dev cache

The dev cache contract is
[`../../../03-task-generation/03b-construct-task-definitions/README.md#dev-cache`](../../../03-task-generation/03b-construct-task-definitions/README.md#dev-cache).
The Go tests beside the package and the run package own it:

- `dev_cache_test.go` in the `03b` package pins the dev key: the graph identity,
  the request set, a schema version, and the vocabulary version each move it,
  while a unit is returned from an entry the fake cache holds without indexing
  or constructing its graph, and a miss constructs and stores.
- `dev_cache_definition_test.go` in the run package pins the entry layout
  (`definitions.parquet`, `failures.parquet`, `deficits.json`, and the
  `provenance.json` traits), a rule that selects the units whose trait it names
  and holds the units whose trait it excludes, and the undeclared case: a
  constructor version move no rule names reuses the entry and writes the atoms
  to the run log.

`TestPipelineEndToEndDevCacheReuses03bUnits` in the run package is the
end-to-end case, with only the external dataset standing in for the production
pool: the first dev pass over the three-program fixture pool constructs every
program, and a forced second pass reuses every unit, reports
`units_reused` equal to the program count with `units_recomputed` zero, and
rewrites the same definition hashes.

A measured run over the real pool is the acceptance check these tests do not
replace: change the constructor for a handful of units, run `generator run`, and
read `units_reused`, `units_recomputed`, and the `dev cache recompute` lines on
the finish line.

The golden-record test in [`a-construction.md`](a-construction.md) is the happy
path at pipeline stage level: it reads the persisted `TaskDefinition` back
through the reader `04` uses and compares it per
[`../../golden/README.md`](../../golden/README.md).

## Task-construction oracles

The hand-authored gold set in
[`../../oracles/task-construction/`](../../oracles/task-construction/) is the
independent happy path. Each record carries a task description, a gold answer,
and a gold query that reproduces the answer with plain CadQuery. When `03b`
lands, the test constructs each oracle's task from its program and task
description and compares the answer, the clue chain, and the evidence.

A mismatch is a defect in the graph, the constructor, or the contract. It is not
a reason to edit the oracle. A `proposed` oracle is a warning; a `verified`
oracle gates the milestone.

## What this does not prove

- That the prompt renders. That is
  [`../../04-render-prompt-and-choices.md`](../../04-render-prompt-and-choices.md).
- That the release is balanced. That is `03d` selection and
  [`../../05-validate-and-export-release.md`](../../05-validate-and-export-release.md).
- That a value is supported. That is
  [`../../00-support-tables.md`](../../00-support-tables.md).
- That every release row is true. The task-construction oracles pin the
  supported vocabulary, and the review gate samples the release.
