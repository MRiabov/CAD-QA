# 02c — Build CAD graph

**Parent:**
[`02-execute-cadquery-and-build-graph.md`](02-execute-cadquery-and-build-graph.md).

**Purpose:** combine the CadQuery program AST extraction result and CadQuery
program runtime extraction result into the CAD graph.

This is the `02c` contract. The graph contract has a large fanout, so its
construction algorithm and persistence schema live in the
[`extraction/`](extraction/README.md) supporting docs.

## Input / output

- Input: `CadQueryAstExtractionResult`, `CadQueryRuntimeExtractionResult`,
  `NormalizedProgram`, the run-level `TolerancePolicy` with its version and
  hash, the release `implementation_scope`, and the `ImplementationScope` record
  from [`scope-constants.md`](../scope-constants.md). The program's graph
  identity names the program, the AST and runtime extraction result hashes, the
  graph schema, rule-set, and graph builder versions, the tolerance policy hash,
  the scope-constants digest `02c` reads, and the implementation scope, and the
  report compares values under the policy. The graph identity is the program's
  unit identity and cache key; a shard's key is the hash of its sorted unit
  identities and the graph artifact hash scheme, because the shard stores those
  artifact hashes
  ([`run-contract.md#6-pipeline-stage-identity`](../run-contract.md#6-pipeline-stage-identity)).
- Output: `CadGraph` and one `GraphCompletenessReport` per program, persisted as
  `nodes.parquet`, `relations.parquet`, `measurements.parquet`, and
  `completeness.parquet` in the graph part. The graph part also carries
  `failures.parquet`, the shard's shared `FailureRecord` rows, because the shard
  part directory is the cache entry and a cached shard must restore its
  rejections with its graphs.

`02c` reads the program's `ast_program` row and decodes `ast_json` into
`CadQueryAstDocument`; it rejects the same rows `02b` rejects
([`extraction/ast-schema.md`](extraction/ast-schema.md#reader-rejection)). It
joins the document members to the runtime rows on `operation_id`, with
`program_id` taken from the row.

A failure tombstone from `02b` never enters graph assembly as a measurable
state. The `02c` contract emits one complete graph per program or rejects the
pair; it does not emit a partial graph.

## Supporting contracts

| Document | Responsibility |
|---|---|
| [`extraction/graph-construction.md`](extraction/graph-construction.md) | Deterministic mapping from extraction records to CAD graph entities, relations, and measurements. |
| [`extraction/graph-persistence.md`](extraction/graph-persistence.md) | CAD graph tables, IDs, attributes, enums, tolerances, and evidence fields. |
| [`extraction/graph-completeness.md`](extraction/graph-completeness.md) | Required rows, expectation sources, and the per-program completeness report. |

Every task target, task clue reference, answer value, and piece of answer
evidence must resolve to a CAD graph element. A missing graph element rejects
the task; it is not guessed or softened.

Point probes are graph entities. They are copied from the runtime result and
attached to their solid state; a probe with no state is a graph defect.

A missing graph element for a task-facing reference is `extractor_gap`: the
graph builder failed to assemble an element the extraction contract supports.

## Language and parallelism

- **Go:** graph assembly and persistence.
- Programs are independent; graph assembly runs in parallel per program, and a
  pipeline stage runs up to `min(--jobs, journal_shard_count)` shard passes at a
  time (`DS-ADR-10`,
  [`run-contract.md#45-concurrency`](../run-contract.md#45-concurrency)). One
  pass owns one shard and does not move to another.
- Parallel outputs merge by `program_id`.
- Graph assembly does not mutate shared state.
- A program is assembled in memory and added to its shard; the shard part is
  written once, when the pass has its complete composition. A per-program part
  is not a step in the pass: it buys at most one shard rebuild on an interrupted
  pass and costs a write, a cache copy, and a read on every program. A cache
  entry is optional, never a release artifact.
- A consumer that fills a target ledger reads one `02c` part at a time. The part
  is the decode unit: a fill batch is scored globally but constructed per part
  (`TG-16`).

## Failure boundary

The pair is rejected when extraction hashes do not match, a required reference
is missing, a relation or measurement endpoint does not resolve, an extraction
schema version is unknown, a graph ID is not deterministic from its documented
components, a solid state exceeds the implementation-scope `max_state_entities`
constant, or the final solid state is invalid or degenerate. A rejection writes
a failure row with the reason and its disposition from the closed reason set in
[`extraction/validation.md`](extraction/validation.md#graph-assembly-failure-reasons).

Every rejection in this boundary is `extractor_gap` except three. The
`max_state_entities` bound is `state_size_limit` and `by_design`: the program
is valid at a wider scope and the contract intends the rejection. An invalid
final state is `invalid_final_state` and `corpus_defect`: the program's own
geometry is degenerate, so no extractor change can make it valid, and the
absence ledger accounts for it without blocking the export (`EX-32`,
[`extraction/decisions.md`](extraction/decisions.md#ex-32--an-invalid-final-solid-is-a-corpus-defect)).
A degenerate final state is `degenerate_final_state` and `corpus_defect`: its
volume is at or below the absolute volume tolerance, or a bounding-box extent is
at or below the same tolerance, so the state has no three-dimensional interior
to measure (`EX-34`,
[`extraction/decisions.md`](extraction/decisions.md#ex-34--a-degenerate-final-solid-is-a-corpus-defect)).
The check runs after the invalid-final-state check and before the state-size
bound, so a program that is both invalid and degenerate is
`invalid_final_state`.
A correct extractor reproduces every other rejection in this boundary, so a
hash, reference, endpoint, schema, or determinism failure is a graph assembly
defect.

A reference class over `max_anchor_class_size` does not reject the program: it
emits no dense pair rows, and a task clue that needs it is rejected at
construction (`DS-REQ-37`).

## Memory

Graph assembly holds one program at a time; the parallel degree is `--jobs`,
capped by `journal_shard_count` (`DS-ADR-10`), so peak memory is the per-program
working set times that degree. The representation is `DS-ADR-14`: columns and
dense handles inside the process, `uuid.UUID` only at the persistence boundary.

Two constants bound the rows a program can produce: `max_state_entities` and
`max_anchor_class_size`, read from the
[`scope-constants`](../scope-constants.md) record. Neither is a byte budget, and
neither is a memory bound. The per-program working set is measured once per
implementation scope from the selected pool, recorded with its distribution, and
read by planning the way those two constants are read.

Measured 2026-11-28 on the `P0-W3b` pool at `9713e43`: one program's assembled
tables are 0.6 MiB (p50), 2.6 MiB (p90), and 15 MiB (maximum across 1,311
graphs). The former hash materialized the canonical JSON of those tables — 4.3
MiB (p50), 19.4 MiB (p90), and 123 MiB (maximum), about three copies at once —
at 30 ms per MB, 312 s serial across the pool, the largest identified single
term inside the `02c` pipeline stage. The typed stream of
[`graph-persistence.md#graph-artifact-hash`](extraction/graph-persistence.md#graph-artifact-hash)
replaces it (`DS-ADR-27`): measured 2026-11-30 on the same 1,311 stored graphs
(16 parts, 16,621,279 rows), the canonical JSON hash takes 371.6 s serial and
the typed stream 18.0 s serial. The hash holds no text copy of the graph, so
the builder's working set is the assembled tables times the concurrent passes
and the hash adds no per-program copy. At the contract concurrency of four
passes, that working set stays under 2 GiB.

## Completeness

Rejection is not completeness. A graph that builds without a dangling endpoint
can still be missing a required node, relation, or measurement. The expected
set, its sources, and the per-program completeness report are defined in
[`extraction/graph-completeness.md`](extraction/graph-completeness.md).

Emission is scope-gated where a new entity would change a P0 graph. At P1 and
later the builder emits one `cadquery_selector_result` CAD graph entity per
evaluated CadQuery selector, its `selected_from` state link, one `selected_by`
link per selected entity, and its `selected_count` measurement; a P0 graph
expects none (`DS-REQ-40`). The completeness expectation is derived from the
same `implementation_scope`, so a P0 report cannot demand a P1 cell.

## Not here

AST extraction and CadQuery execution (`02a`/`02b`), task construction (`03`),
prompt rendering, and release validation.

## Open questions

None.

## Resolved questions

- **Q1.** *Resolved 2026-11-28.* `angle` is a derived predicate, not a pair row
  (`DS-REQ-39`). The two straight-edge form is derived from the endpoint
  vertices' `centroid` rows reached through `has_vertex`; a curved-edge angle
  is P1 and needs a stored direction primitive. The path-tangent form was
  withdrawn with the path categories (`DS-REQ-50`). `02c` emits no `angle` row,
  so no edge reference class is needed.
