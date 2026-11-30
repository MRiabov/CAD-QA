# Failure record

**Status:** draft, 2026-11-20; failure disposition added 2026-11-25. Owns the
row schema for a rejected program or task.

**Parent:** [`artifacts.md`](artifacts.md).

**Requirement:** R-19 — every rejected program or task is reported with a
reason, and the counts add up.

## Role

A **failure record** is one row per distinct rejection. Each rejecting
pipeline stage writes its own partition; `05` validate and export release merges
the partitions into `failures.parquet`.

A rejection is data, not an exception across a pipeline stage boundary. A
pipeline stage that cannot process an input records the rejection and continues.
A rejection never fails its shard or the other units in it: the writer commits
the units that succeeded and the failure partition records the rest.

Every row carries a `disposition` that says why the rejection is legitimate: the
contract intended it at the declared scope, the input is a corpus defect, or a
pipeline stage failed on a supported construct (`DS-ADR-17`). The disposition is
what separates expected scope attrition from a defect in the generator.

## What is a rejection

A rejection is an input a pipeline stage was asked to process and refused: a
program that fails extraction, or a task definition that fails construction or
release validation.

These are not rejections and get no row:

- a program excluded by `01b` select program pool — it is recorded as an
  exclusion in the program selection artifact;
- a valid candidate definition that does not fill a quota target — it is not an
  input to the release;
- an unmet quota target — it is a deficit in the `DeficitLedger`;
- a plan conflict or a structural infeasibility — also a deficit;
- a missing cache row — it is an integrity error, recorded in the manifest and
  backfilled.

## Writers

| Pipeline stage | Subject | Reason set owner |
|---|---|---|
| `01d` normalize programs | program | `01d` |
| `02a` extract CadQuery AST | program | [`pipeline/extraction/validation.md`](pipeline/extraction/validation.md) AST reasons |
| `02b` execute CadQuery | program | [`pipeline/extraction/validation.md`](pipeline/extraction/validation.md) runtime reasons |
| `02c` build CAD graph | program | [`pipeline/extraction/validation.md`](pipeline/extraction/validation.md#graph-assembly-failure-reasons) graph assembly reasons |
| `03b` construct task definitions | task | `03b` |
| `05` validate and export release | task | `05` |

`04` render prompt and choices does not write a row, because rendering must not
reject a definition.

Each pipeline stage owns its closed reason set. Each reason in that set names
the `FailureDisposition` it carries. This document does not define a second
reason list, so a new reason and its disposition are added in one place.

## Row

| Column | Format | Null | Meaning |
|---|---|---|---|
| `failure_id` | UUID v5 | no | Deterministic identity of the dedupe key. |
| `pipeline_stage` | enum | no | Which pipeline stage rejected the input. |
| `program_id` | string | no | The program the input belongs to: `cadqaprog:<program_sha256>`, or `cadqaprog:<raw_program_sha256>` for a `01d` rejection, which precedes normalization. |
| `task_id` | string | yes | The task, when the subject is a task. |
| `input_sha256` | string | yes | The hash a pipeline stage uses for the input: `program_sha256`, `definition_sha256`, or `answer_sha256`. |
| `reason_code` | string | no | One member of the rejecting pipeline stage's reason set. |
| `disposition` | enum | no | One member of `FailureDisposition`, named by `reason_code`. |
| `detail` | string | no | Deterministic message, at most 500 characters. |
| `program_line` | integer | yes | Program line, when known. |
| `program_span` | struct | yes | Start and end column, when known. |
| `occurrence_count` | integer | no | How many times this exact rejection occurred. At least 1. |

The subject is the task when `task_id` is set, and the program otherwise. Every
task rejection belongs to a normalized program, so `program_id` is present
whenever `task_id` is set. A `01d` rejection precedes normalization, so its
`program_id` is `cadqaprog:<raw_program_sha256>` and its `input_sha256` is the
same raw hash; the `pipeline_stage` column says which identity form it carries,
so the two cases remain unambiguous without a discriminator column.

`pipeline_stage` values are pipeline stage names in snake case:
`01d_normalize_programs`, `02a_extract_cadquery_ast`, `02b_execute_cadquery`,
`02c_build_cad_graph`, `03b_construct_task_definitions`, and
`05_validate_and_export_release`.

## Failure disposition

`FailureDisposition` is the closed set that says why a rejection is legitimate:

| Disposition | Meaning |
|---|---|
| `by_design` | The contract intends the rejection at the declared scope. The input is valid at a wider scope, or the declared scope of a pipeline stage excludes it: a chained CadQuery call, a `wires` or `solids` CadQuery selector, a module shape the contract excludes, a definition that fails a declared validity rule, or a solid state above `max_state_entities`. |
| `corpus_defect` | The input is an invalid CadQuery program, or a runtime result the contract excludes: a syntax error, a method that is not CadQuery, a CadQuery exception, a timeout, a non-solid result, an invalid final solid state, or a degenerate final solid state. |
| `extractor_gap` | The input is a supported construct a pipeline stage failed to capture or process: an internal error, a recorder failure, an unmapped entity, or a graph assembly invariant that a correct extractor would satisfy. |

A disposition is a function of `(pipeline_stage, reason_code)`: the rejecting
pipeline stage's reason set names the disposition each reason carries, so it is
not part of the dedupe key. Two rows that share a key but disagree on
`disposition` are a defect that blocks the merge, like any other non-key column.

`extractor_gap` is a defect in the generator, not a property of the corpus. A
clean run records none, and `05` counts it separately from the two legitimate
dispositions so a scope exclusion is never read as an extractor failure.

`failure_id` is `uuid5(namespace, key)` over the canonical JSON of the dedupe
key, using the serialization rules in `03b` construct task definitions. That
keeps it identical across Python and Go. The namespace is the UUID v5 of
`https://github.com/MRiabov/CAD-QA/failure-record` under the URL namespace, so
both languages compute the same ID without sharing a constant.

## Dedupe key

```text
(pipeline_stage, program_id, task_id, input_sha256, reason_code)
```

Two rejections with the same key are the same rejection. `detail`,
`disposition`, `program_line`, and `program_span` are not in the key because
they are a function of the key: the same input rejected for the same reason in
the same pipeline stage produces the same message and the same disposition. A
merge that finds two different details or dispositions for one key is a defect,
not a new row.

## No run state in a row

A row carries no timestamp, host, attempt index, or pipeline stage version.
Those make the export non-reproducible and the dedupe unstable. The run manifest
records the versions for the whole run; see
[`run-contract.md`](run-contract.md#2-run-identity-and-the-run-manifest).
`occurrence_count` carries the repetition.

## Persistence and resume

A rejecting pipeline stage writes its failure rows with the same flush rule as
its success parts: after each rejected unit, or at most every 30 seconds. When a
pipeline stage's shard part directory is also its cache entry (`02a`, `02c`),
the failure rows are `failures.parquet` inside that part; otherwise they are
Parquet parts under `failures/`. A failure row is a completed unit. Resume reads
the failure partition — the `failures/` parts plus every `failures.parquet`
inside a success part directory — and does not retry the unit. The flush also
makes the part's `failures.parquet` complete for the rows it holds.

`occurrence_count` increases only when the unit is attempted again, which
happens only under `--force`. A forced pipeline stage replaces its failure
partition, because the previous attempt's rejections no longer describe the
current output. The append-only rule in this document applies within one
attempt. The persistence, flush, cache, and resume rules are in
[`run-contract.md`](run-contract.md#4-incremental-parquet-persistence).

## Merge and order

Each pipeline stage writes its own partition and never rewrites it within one
attempt. `05` merges:

1. group rows by `failure_id`;
2. sum `occurrence_count`;
3. require every other column, including `disposition`, to agree, and fail the
   export when it does not;
4. sort by `pipeline_stage`, then `program_id`, then `task_id` with nulls first,
   then `reason_code`.

`05` writes the merged rows once as `failures.parquet`.

## Reconciliation

R-19 requires the counts to add up. `05` checks each chain step: the count
entering the step equals the count leaving it plus the failures recorded at that
step.

| Chain | Steps |
|---|---|
| Programs | selected, fetched, normalized, AST accepted, runtime accepted, graphed |
| Tasks | attempted, constructed, rendered, exported |

A mismatch blocks the export and names the step, the entering count, the leaving
count, and the recorded rejections. `05` reports the recorded rejections at each
step split by `disposition`, so the reconciliation shows how much of the loss is
`by_design`, how much is `corpus_defect`, and how much is `extractor_gap`. `05`
cannot write a row for its own missing rows, so the mismatch is reported in the
export failure instead.

## Aggregation

`05` records the rejection counts in `manifest.json`, summed from
`occurrence_count`, by pipeline stage, reason, and disposition, separately for
programs and tasks. The counts are computed from `failures.parquet`, so the
manifest cannot disagree with the file.
