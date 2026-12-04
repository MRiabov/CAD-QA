# Pipeline stage 02 — Execute CadQuery and build graph

**Purpose:** turn a normalized CadQuery program into the CAD graph that task
clues and answers can be checked against.

**Input/output contract:** [`io-contracts.md`](io-contracts.md).

**Extraction field contracts:** [`extraction/README.md`](extraction/README.md).

## Sub-steps

| Step | Responsibility | Doc |
|---|---|---|
| `02a` | Extract CadQuery AST structure without execution. | [`02a-extract-cadquery-ast.md`](02a-extract-cadquery-ast.md) |
| `02b` | Execute CadQuery and capture snapshots or a failure tombstone. | [`02b-execute-cadquery.md`](02b-execute-cadquery.md) |
| `02c` | Build graph entities, relations, measurements, and CAD graph evidence. | [`02c-build-cad-graph.md`](02c-build-cad-graph.md) |

## Sub-step contracts

| Sub-step | Input model | Output model | Persisted artifact |
|---|---|---|---|
| `02a` | `NormalizedProgram` | `CadQueryAstExtractionResult` | `ast_program.parquet` (one table with `ast_json`) and `failures.parquet` in the shard part. |
| `02b` | `NormalizedProgram`, `CadQueryAstExtractionResult` | `CadQueryRuntimeExtractionResult` | `runtime_*` tables or a `FailureTombstone`. |
| `02c` | `CadQueryAstExtractionResult`, `CadQueryRuntimeExtractionResult`, `NormalizedProgram`, `TolerancePolicy`, `implementation_scope` | `CadGraph`, `GraphCompletenessReport` | `nodes.parquet`, `relations.parquet`, `measurements.parquet`, `completeness.parquet`, and `failures.parquet` in the shard part. |

The sub-step docs own the fields and algorithms. This table owns which model and
artifact crosses each sub-step boundary.

## Language and parallelism

- **Python:** `02a` AST extraction and `02b` CadQuery execution.
- **Go:** `02c` graph construction.
- Pipeline stage 02 is one fused pipeline: for each program, `02a`, then `02b`,
  then `02c`, before the next program in the shard starts. The three sub-steps
  are not independent parallel steps (`DS-ADR-11`).
- The pass is the shard
  ([`run-contract.md`](../run-contract.md#45-concurrency)). A pass processes the
  programs of its shard one at a time in stable `program_sha256` order; the
  number of concurrent shards is a pipeline stage's concurrency bound, and `02b`
  has a separate child bound, `--cadquery-jobs`, plus the memory cap.
- `02b` forks one child at a time per worker. The number of concurrent children
  is `--cadquery-jobs` (default `--jobs`), also capped by the shard count and
  the memory bound. It is separate from the logic bound so raising `--jobs`
  does not multiply OCP processes. Do not oversubscribe it.
- Parallel graph outputs are merged by `program_id`; graph construction does not
  mutate shared state.
- The per-sub-step parts and `stage.json` markers remain. A sub-step marker is
  written when every shard has finished that sub-step; a default resume skips
  `02a` for a program whose `02a` is complete.

## Why three steps

AST extraction is cheap and can succeed when execution fails. Execution is
expensive and cacheable. Graph assembly needs both. CAD graph evidence is part
of graph assembly, not a separate pipeline stage: a measurement without CAD
graph evidence is not a graph measurement.

A failure is a CadQuery program runtime extraction result, not a separate
pipeline stage: the execution boundary returns either snapshots or a failure
tombstone, and `02b` also writes one failure record row for the partition.

## Resolved gap: silent program loss (2026-11-30)

`05` reconcile counts every program that enters a pipeline stage and refuses
the export
when the count does not close. On `run0007` it closed at `01d` → `02a` → `02b`
and failed past that point:

| pipeline stage | entered | left | recorded failures |
|---|---|---|---|
| `02a` extract CadQuery AST | 1500 | 1475 | 0 |
| `02b` execute CadQuery | 1475 | 1290 | 185 |
| `02c` build CAD graph | 1290 | 1214 | 0 |

`01d` holds 1,500 distinct programs, so this is not duplicate collapse, and the
rejections themselves are written correctly:
`ast_program.parquet` carried 25 rows with `ast_status: failure`. What was
missing was the failure partition, so `02a` reported `failure_count: 0` and `05`
read an unexplained gap. A forced `--no-cache` rerun on 2026-11-29 produced
`02a` 1,475 rows with **25 failures** and `02c` 1,214 rows with **76 failures**,
and `05` then exported the release.

The defect was in the cache, not in a pipeline stage. `02a` wrote its failure
records to `<stage>/failures/<shard>.parquet`, outside the per-shard part
directory, while the directory cache stored and restored only the part. A cache
hit therefore returned a shard's `ast_program` rows with its rejection rows but
without the failure records, and `02a` reported none. `02c` was short 76
programs for the same class of reason.

The fix is the part layout: `02a` and `02c` write `failures.parquet` inside the
shard part directory, so the shard's cache entry carries every table it
produced. `ScanPipelineStageParts` reads that file as part of the failure
partition, a part without it is not complete, and a cache entry without it is
rejected and rebuilt rather than reused. The legacy `<stage>/failures/` files
are removed by the next pass of those stages. Tracked as `O10` in
[`extraction-rerun-optimization.md`](../../../../plans/nov/28/extraction-rerun-optimization.md#11-the-rerun-budget).
