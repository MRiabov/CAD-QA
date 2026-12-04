# 02b execute CadQuery — runtime captures or tombstone

> Authoritative: `../02b-execute-cadquery.md`
> Models: `models/02-execute-cadquery-and-build-graph.md`

READ:

- `NormalizedProgram` → `program_id, program_sha256, canonical_text`
- `CadQueryAstExtractionResult` → `ast_extraction_result_sha256`, operations
- `ImplementationScope` → the bindable solid states; the dense pair set is
  captured per bindable state, so measuring a state no task can bind would spend
  the execution budget for rows `02c` drops
- the [`scope-constants`](../../scope-constants.md) record → the probe grid,
  sampling tolerance, offset and attempt limits, and the preload measurement
- cache → committed result for the computed cache key, when present; the cache
  location and resume rule are in
  [`../../run-contract.md`](../../run-contract.md#8-cache)

## 1 — Execute and capture

TRANSFORM:

- cache key =
  `program_sha256 + ast_extraction_result_sha256 + extractor version + ast_schema_version + runtime_schema_version + canonicalization version + CadQuery version + OCP version + execution environment + timeout + memory limit + runtime constants digest + capture-plan digest`;
  the runtime digest names the five scope constants `02b` reads, and the capture
  plan is the captured state count plus whether the program exercises a CadQuery
  selector, CadQuery workplane, or CadQuery profile; a hit returns the stored
  result
- `generator run` defaults to a dev cache keyed by program, AST result, and
  structural schema; `--exact` uses the full key above and never reads a dev
  entry
- a declared invalidation rule in `generator/config/invalidations/` forces a
  matching dev unit to recompute; `--invalidations` names another directory;
  the atom and criterion vocabularies are per pipeline stage and closed, so a
  rule that names another pipeline stage's atom or criterion is an input error
- `--dry-run` writes the `02b` reuse/recompute plan and stops after `02b`
  without executing a unit
- run each program in a child Python process (`EX-14`); 60 seconds wall clock
  and 2 GiB address space; a changed limit is a new execution environment and a
  new cache key
- the child count is `--cadquery-jobs` (default `--jobs`), separate from the
  logic `--jobs` bound, and is also capped by `journal_shard_count` and the
  memory bound
- kill on timeout → `timeout`; memory-limit failure → `memory`
- pin and record the CadQuery and OCP versions
- execute top-level statements in program order; only the accepted `02a` subset
- capture one `ShapeSnapshot` per solid-producing assignment:
  `state_id, operation_id, shape_hash, is_solid, is_valid, volume, bbox_min, bbox_max, centroid, face_count, edge_count, vertex_count, entity_table_ref`;
  a zero-volume body still contains a solid, so it is captured with
  `is_solid = true`; `02c` judges whether the final state is degenerate
- build the entity table with one row per face, edge, and vertex;
  `entity_id = hash(state_id, category, canonical geometric fingerprint)`
- fingerprint: vertex = point; edge = endpoints and length; face = centroid,
  area, normal, and bounding box
- two entities in one state with the same fingerprint → `fingerprint_collision`;
  reject the program
- capture one `CadQuerySelectorResult` per evaluated selector:
  `selector_result_id, selector_id, state_id, selected_entity_ids, count`; zero
  matches is success; a CadQuery selector exception rejects the program
- capture one `CadFeatureSolidStateEffectDelta` per operation:
  `operation_id, before_state_id, after_state_id, volume change, bounding-box change, topology counts`
- capture one `Region` per solid state producing operation with a non-zero
  measured volume change, plus one per first state:
  `region_id, operation_id, region_sign, before_state_id, after_state_id,
  volume, area, bbox, centroid`;
  the sign is the direction of the material difference, not the AST feature
  kind; a first state is the after state and is `added`, a positive change
  prefers after minus before and is `added`, and a negative change prefers
  before minus after and is `removed`; when the preferred difference has no
  solid and the opposite does, the opposite is the region; this includes a
  material-changing `modify` such as a `fillet`, `chamfer`, `shell`, `split`,
  or `intersect`
- capture one `ProfileArea` per closed CadQuery profile:
  `profile_id, operation_id, area, kernel_call`; the area is the face built
  from the wires that lie on the closing call's CadQuery workplane, so a wire a
  receiver keeps from another plane is not part of the run, and a wire set the
  kernel cannot turn into a valid positive-area face is a `geometry_capture`
  failure; an open profile has no row
- capture one or two `PointProbe` per bindable solid state:
  `probe_id, state_id, probe_index, point, is_inside, distance_to_face_surface, classifier, margin`;
  an inside probe and an outside probe, each a seeded point next to the state
  surface and each redrawn until its label holds; the first probe carries
  `inside` and the second `outside` when both survive; do not emit a probe
  within the clear-case margin; never confine a probe to the bounding box, and
  do not use the state centroid as a probe
- capture one `PairDistance` per emitted measured-residue `distance` pair (a
  pair with a face or a curved edge) in each bindable state:
  `state_id, subject_entity_id, object_entity_id, subject_category, object_category, distance, kernel_call`;
  the classes are the face surface kind and the bounding-box extreme plane, the
  candidates are every face and every edge, a class over `max_anchor_class_size`
  emits nothing, a self-pair is dropped, the pair is unordered with endpoints in
  canonical `entity_id` order, a touching pair is `0.0`, and a kernel call that
  does not complete is a `cadquery_exception`
- set `final_state_id`
- never persist raw kernel handles or BRep

WRITE:

- `CadQueryRuntimeExtractionSuccess` `(cache_key)` →
  `program_id, program_sha256, ast_extraction_result_sha256, environment record, operation_recordings, shape_snapshots, workplane_frames, selector_results, effect_deltas, regions, profile_areas, point_probes, pair_distances, final_state_id, runtime_extraction_result_sha256`
- `runtime_*` Parquet tables
- `timings.parquet`, the per-program execution timing report; it is outside the
  runtime hash and the unit identity
  ([`scope-constants.md`](../../scope-constants.md#4-per-program-execution-timing-table))
- one runtime result per program in `parts/<program_sha256>/`; a committed
  result, including a tombstone, is not recomputed unless forced

## 2 — Failure tombstone

TRANSFORM:

- on failure emit `FailureTombstone`:
  `program_id, program_sha256, operation_id when known, error_kind, message, source_line when known, source_span when known, environment record, cache_key`
- `error_kind` is one of
  `timeout, memory, cadquery_exception, recorder, result_kind, non_solid_result, missing_state, missing_shape, unmapped_entity, fingerprint_collision, no_state, geometry_capture, internal`;
  the failure row carries that error kind's disposition from
  `../extraction/validation.md`
- a failed result is never passed to graph assembly as a measurable state
- a tombstone is reusable for the same cache key

WRITE:

- `CadQueryRuntimeExtractionResult` `(cache_key)` →
  `CadQueryRuntimeExtractionSuccess` captures or `FailureTombstone`
- `runtime_*` Parquet tables; no raw kernel handles and no BRep
- failure partition `02b_execute_cadquery`
