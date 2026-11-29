# Extraction artifacts

**Parent:** [`extraction/README.md`](README.md).

This document defines the logical tables emitted by `02a` and `02b`. Physical
paths and partitioning belong to [`../../artifacts.md`](../../artifacts.md);
field definitions remain in the linked field docs.

## Common columns

Every table carries:

- `program_id`: `cadqaprog:<program_sha256>`;
- `program_sha256`;
- `normalization_version`;
- `extractor_version`;
- `ast_schema_version` or `runtime_schema_version`;
- `canonicalization_version`.

No table carries timestamps, hostnames, process IDs, or kernel handles.

## `02a` AST extraction table

| Table | Key | Contents |
|---|---|---|
| `ast_program` | `program_id` | Program identity, versions, import alias, AST status, `ast_extraction_result_sha256`, failure detail, and the canonical AST document. |

The AST extraction result is one `ast_json` document on the `ast_program` row
(`EX-27`), not nested Parquet structs and not a JSONL export. The document
members are `operations`, `aliases`, `workplanes`, `profiles`, `paths`, and
`selectors`; their field meanings are in the `ast/` documents, and the exact
columns and document encoding are in [`ast-schema.md`](ast-schema.md).

An AST rejection writes one `ast_program` row with `ast_status = failure`, no
`ast_json`, and the failure columns. It writes no document members. The shared
`FailureRecord` partition records the rejection for reconciliation.

## `02b` runtime tables

| Table | Key | Contents |
|---|---|---|
| `runtime_program` | `program_id` | Environment, CadQuery program AST extraction result hash, runtime status, `runtime_extraction_result_sha256`. |
| `runtime_recordings` | `(program_id, operation_id)` | One row per AST operation: result kind, state, CadQuery selector result, program span. |
| `runtime_states` | `(program_id, state_id)` | Shape snapshot: shape hash, validity, solid flag, volume, bbox, centroid, counts. |
| `runtime_entities` | `(program_id, state_id, entity_id)` | Entity table: category, fingerprint, fingerprint hash, face surface and edge curve category. |
| `runtime_topology` | `(program_id, topology_id)` | Face-edge, edge-vertex, face-face, and state incidence records. |
| `runtime_workplanes` | `(program_id, workplane_id)` | Measured origin, x direction, normal, CadQuery workplane category, named plane. |
| `runtime_selectors` | `(program_id, selector_result_id)` | CadQuery selector in the AST extraction result, state, selected entity IDs, count. |
| `runtime_point_probes` | `(program_id, probe_id)` | Bindable-state probes: point, classification, distance to the nearest face, classifier, and margin. |
| `runtime_pair_distances` | `(program_id, pair_id)` | One measured `distance` pair per emitted reference-class pair of the residue (a pair with a face or a curved edge) in each bindable state. |
| `runtime_effects` | `(program_id, effect_id)` | Before/after states and measured deltas. |
| `runtime_regions` | `(program_id, region_id)` | Added/removed region solid: sign, before/after states, volume, area, bbox, centroid. |
| `runtime_profile_areas` | `(program_id, profile_id)` | Enclosed area of the sketch's pending wires, per CadQuery profile, with the kernel call. |
| `runtime_failures` | `(program_id)` | Runtime tombstone: error category, message, operation, program span, cache key. |

Exact runtime columns and nested models are in
[`runtime-schema.md`](runtime-schema.md).

The `02b` run also writes `timings.parquet` next to the parts. It is a
measurement report, not a runtime result table, and is outside the runtime hash
([`scope-constants.md`](../../scope-constants.md#4-per-program-execution-timing-table)).

`runtime_recordings` is the join table between AST operations and runtime
capture. It is written even when a later operation fails; the failure record
marks the terminal operation. A failed execution still writes no state or
CadQuery selector row for the failed operation.

## Identity

- `ast_extraction_result_sha256` is the canonical hash of the AST program
  envelope and its document (`ast-schema.md#ast-extraction-result-hash`). The
  `02a` unit identity is
  `(program_sha256, extractor_version, ast_schema_version, canonicalization_version)`.
- `runtime_extraction_result_sha256` is the canonical hash of the complete
  runtime extraction result, including sorted recordings, states, entities,
  topology, frames, selectors, point probes, pair distances, effects, and final
  state.
- `cache_key` is defined in
  [`cadquery/algorithm/runtime.md`](cadquery/algorithm/runtime.md).
- `entity_table_ref` is `entity:<state_id>`. The `runtime_entities` rows for
  that state are the table.

A reader must reject a missing table, mismatched hash, unknown schema version,
or row whose `program_id` does not match the artifact.

## Physical shape policy

- AST extraction is one Parquet table with a JSON document column; runtime
  tables are Parquet.
- Large tables may be partitioned by `program_id`.
- One program's rows are merged by `program_id`; parallel writers never append
  to a shared file.
- Raw BRep geometry and kernel objects are not persisted (`EX-9`).
- `runtime_states` and `runtime_entities` are sufficient for `02c` and for
  inspection. If a debugging export of a shape is needed, it is a separate,
  non-pipeline artifact.
- Failures are copied into the release-level `failures.parquet` by `05`; the
  extraction tables remain the authoritative record.

## Schema change rules

A change to a table name, key, column, nested field, enum value, fingerprint
field, hash input, or ordering rule changes the relevant schema version. Readers
reject an unknown version. A change to an existing table is never applied in
place.
