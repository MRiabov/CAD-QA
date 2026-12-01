# Pipeline stage interfaces

**Status:** draft, 2026-10-21. This is the authoritative typed I/O contract
between pipeline stages. Pipeline stage docs describe why and how; they do not
restate these interfaces. If a pipeline stage doc disagrees with this file, this
file wins.

This file covers stage boundaries only. Sub-step boundaries are owned by the
parent document, which defines the sub-step typed models and artifacts without
restating the parent interface.

Typed model names are declared with their fields in
[`streamlined/models/`](streamlined/models/README.md). This file owns the
boundary between pipeline stages; the typed model declarations own the field
set.

## Stages

| Pipeline stage | Responsibility | Input model | Output model |
|---|---|---|---|
| `01-external-dataset-etl` | Read and normalize the CADEvolve Parquet cache. | CADEvolve Parquet cache | `NormalizedProgram`, `ExternalDatasetManifest` |
| `02-execute-cadquery-and-build-graph` | Extract AST structure, execute CadQuery, build the graph. | `NormalizedProgram` | `CadGraph` |
| `03-task-generation` | Allocate release and candidate targets, fill the candidate pool, resolve deficits, and select the release sample. | `CadGraph` | `TaskDefinition`, `ReleaseSelection` |
| `04-render-prompt-and-choices` | Render the selected prompt and choices. | `TaskDefinition`, `ReleaseSelection`, `NormalizedProgram`, `RenderConfig` | `ReleaseTable` |
| `05-validate-and-export-release` | Validate and export the release dataset. | `ReleaseTable`, `ReleaseSelection`, `RenderConfig` | `ReleaseArtifacts` |

`RenderConfig` is the rendering control input: the validated `PromptTemplateSet`
and the release `RenderSeed` (a stable integer). It is not an artifact; the same
value is passed to `04` and `05`.

Pipeline stage rows list the primary typed inputs and outputs. `05` also reads
the task reasoning step support table, the `TaskQuotaPlan` support hash,
`balance.yaml`, `release-checks.yaml`, the `scope-constants` record, the
external dataset manifest, the failure partitions, the target ledger, and the
owner's accepted-miss document from `--known-misses`; its Inputs section lists
them. Under the `full` validation mode it also reads the task and residual
dataset release review ledgers and the owner's accepted-absence document from
`--accepted-absences`; `05` writes the absence ledger itself. It writes
the family-to-split registry next to the release. The external benchmark program
set and the transfer overlap are P1.

## Sub-steps

| Pipeline stage | Sub-steps |
|---|---|
| `01` | `01a` read metadata, `01b` select pool, `01c` fetch pool, `01d` normalize programs, `01e` write manifest. |
| `02` | `02a` AST extraction, `02b` execute CadQuery, `02c` build graph. |
| `03` | `03a` allocate release and candidate targets, `03b` fill the candidate pool, `03c` resolve deficits by replanning or expanding data, `03d` select the release sample. |

Sub-steps have their own typed models and I/O tables in their parent document.
Their field sets are declared in
[`streamlined/models/`](streamlined/models/README.md).

## Contract invariants

- A pipeline stage output is immutable once written for a given input and
  version.
- A `NormalizedProgram` has canonical text, a normalization version, and a
  stable program hash.
- `CadQueryRuntimeExtractionResult` is either runtime captures or a failure
  tombstone. Failure is data, not an exception across a pipeline stage boundary.
- A `TaskDefinition` is the persisted, answer-bearing construction record. It
  has exactly one gold answer; ambiguous definitions are rejected. A candidate
  definition is not a release row until `03d` selects it.
- The `TargetLedger` is the single count document for a target: it carries
  accepted and remaining counts, the measured profile, and the decision. It
  replaces the deficit ledger (`TG-22`).
- `03d` selects the release set before `04`, through the shared release-check
  evaluator (`TG-19`, `TG-21`). Selection never drops a supported value or a
  task to make a bound hold; an impossible bound is `infeasible`, and a
  satisfiable shortfall is a miss the owner may accept.
- A `PromptTemplateSet` is validated before rendering. Every template ID is
  unique, every placeholder is declared with a form, and every variant uses
  exactly the declared placeholders. A missing, extra, or untyped placeholder is
  a release defect.
- A `RenderConfig` carries the validated `PromptTemplateSet` and the release
  `RenderSeed`. `04` derives the task render seed from the release seed and
  `task_id`; the derivation is part of the `04` version, identified by the
  manifest's `generator_version`. The release manifest records the release seed,
  the template version, and the template file hash.
- A `ReleaseTable` has one row per task, an answer-free prompt, and exactly one
  answer set per task. Rendering does not change the task definition.
- Answer columns never appear in the prompt.
