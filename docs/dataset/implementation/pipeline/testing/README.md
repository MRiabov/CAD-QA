# Pipeline test contracts

One test contract per pipeline stage, named with the file stem of the doc it
tests. Contract text stays in its pipeline stage doc; the test doc says what the
test does and what it must not accept.

The shared rules — the integration level, what is real and what is mocked, the
assert-from-the-artifact rule, and the test-first order — are in
[`00-testing-strategy.md`](00-testing-strategy.md).

## Mirror rule

This folder mirrors the authoritative `../` folder structure exactly, and
mirrors [`../streamlined/`](../streamlined/) one-for-one. A pipeline stage that
is a folder there is a folder here, and its lettered sub-documents have the same
names:

```text
pipeline/03-task-generation/03a-allocate-task-quotas/README.md
pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md
testing/03-task-generation/03a-allocate-task-quotas/README.md
testing/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md
```

`tools/ci_cd/check-doc-mirror` enforces the rule for both `testing/` and
`streamlined/`. `decisions.md`, `algorithm/`, and `extraction/` are excluded:
they own rationale and field mechanics, not a pipeline stage contract.
`fixtures/`, `golden/`, and `oracles/` are additions; the test docs own their
paths.

## Contracts

| Test doc | Pipeline stage | Status |
|---|---|---|
| [`00-testing-strategy.md`](00-testing-strategy.md) | The shared rules and the inventory. | rules |
| [`00-end-to-end.md`](00-end-to-end.md) | The whole chain, `01a` to `05`. | partial |
| [`00-run-contract.md`](00-run-contract.md) | The run manifest, Parquet parts, resume, cache, and exit codes, a cross-cutting contract. | partial |
| [`00-support-tables.md`](00-support-tables.md) | The support table, a cross-cutting observation. | enforced |
| [Typed model declarations](00-declaration-audit.md) | The typed model index, field resolution, and pipeline stage boundary audit. | contract-only |
| [`01a-read-cadevolve-metadata.md`](01a-read-cadevolve-metadata.md) | `01a` read CADEvolve metadata. | enforced |
| [`01b-select-program-pool.md`](01b-select-program-pool.md) | `01b` select program pool. | partial |
| [`01c-fetch-program-pool.md`](01c-fetch-program-pool.md) | `01c` fetch program pool. | partial |
| [`01d-normalize-programs.md`](01d-normalize-programs.md) | `01d` normalize programs. | partial |
| [`01e-write-external-dataset-manifest.md`](01e-write-external-dataset-manifest.md) | `01e` write external dataset manifest. | partial |
| [`02a-extract-cadquery-ast.md`](02a-extract-cadquery-ast.md) | `02a` extract CadQuery AST. | partial |
| [`02b-execute-cadquery.md`](02b-execute-cadquery.md) | `02b` execute CadQuery. | partial |
| [`02c-build-cad-graph.md`](02c-build-cad-graph.md) | `02c` build CAD graph. | enforced |
| [`03-task-generation/03a-allocate-task-quotas/README.md`](03-task-generation/03a-allocate-task-quotas/README.md) | `03a` allocate task quotas. | enforced |
| [`03-task-generation/03b-construct-task-definitions/README.md`](03-task-generation/03b-construct-task-definitions/README.md) | `03b` construct task definitions. | partial |
| [`03-task-generation/03c-resolve-deficits.md`](03-task-generation/03c-resolve-deficits.md) | `03c` resolve deficits. | partial |
| [`03-task-generation/03d-select-release-tasks.md`](03-task-generation/03d-select-release-tasks.md) | `03d` select release tasks. | partial |
| [`04-render-prompt-and-choices.md`](04-render-prompt-and-choices.md) | `04` render prompt and choices. | enforced |
| [`05-validate-and-export-release.md`](05-validate-and-export-release.md) | `05` validate and export release. | enforced |

`enforced` means at least one named test exists and pins the contract; the
remaining named tests extend it. `partial` means the contract is implemented and
tested in part, and the named tests that do not exist yet are the work list.
`contract-only` means no test pins the doc yet. `rules` is a policy document,
not a test contract.

The group docs (`01`, `02`, `03`) are overviews; the tests pin the sub-steps.
A status moves up only when the named test is in the suite and passes.

## Typed model declarations

The typed models every test asserts are declared once in
[`../streamlined/models/`](../streamlined/models/README.md). A test that reads a
field the declaration does not carry is a missing contract, not a test detail.

The declarations are hand-checked against pipeline stage docs today. The
[`00-testing-strategy.md`](00-testing-strategy.md#typed-model-and-structure-checks)
section records what is automated and what is not.

## Fixtures and records

| Path | Holds |
|---|---|
| [`fixtures/`](fixtures/) | Coverage fixtures and rejection fixtures: programs plus their `program_sha256`. |
| [`golden/`](golden/) | Golden records: the record format and one pinned construction result. |
| [`oracles/`](oracles/) | Oracles: pinned pipeline stage outputs, one directory per oracle kind. |
