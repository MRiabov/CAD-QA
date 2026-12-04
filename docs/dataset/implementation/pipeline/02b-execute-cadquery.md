# 02b — Execute CadQuery

**Parent:**
[`02-execute-cadquery-and-build-graph.md`](02-execute-cadquery-and-build-graph.md).

**Execution and resume:** [`../run-contract.md`](../run-contract.md).

**Purpose:** run the normalized program and capture shape snapshots and selector
results, or a failure tombstone when execution fails.

## Input / output

- Input: normalized program text, `CadQueryAstExtractionResult`, the
  implementation scope, which names the solid states a task can bind, and the
  [`scope-constants`](../scope-constants.md) record, which supplies the probe
  constants and the preload measurement. The scope is input because the dense
  pair set and the point probes are captured per bindable state, and measuring a
  state no task can bind would spend the execution budget for rows `02c` would
  drop (`graph-content.md` §4.1, `EX-26`).
- Output: `CadQueryRuntimeExtractionResult`, either success or a failure
  tombstone.

`02b` reads the program's `ast_program` row and decodes `ast_json` into
`CadQueryAstDocument`. It rejects an unknown `ast_schema_version`, a success row
with no document, a failure row with a document, or a document that does not
validate against `CadQueryAstDocument`
([`extraction/ast-schema.md`](extraction/ast-schema.md#reader-rejection)).

## Execution boundary

- Run each program in a fresh child process forked from a worker whose
  `preload()` hook has imported CadQuery and OCP. This is process isolation for
  crash cleanup and resource control, not a security sandbox (`EX-14`); the
  library import is worker startup, not per-program work. See
  [`extraction/cadquery/algorithm/runtime.md`](extraction/cadquery/algorithm/runtime.md#execution-boundary).
- The preload exists because the CadQuery/OCP import costs 2.1–2.8 s and about
  450 MiB of resident memory on the reference host (`EX-22`). Measure it once
  per implementation scope and record it in the
  [`scope-constants`](../scope-constants.md) record; do not re-measure it per
  program. The record's `import_measurement` supplies the two numbers and the
  distribution.
- The probe grid, sampling tolerance, offset limit, and attempt limit are read
  from the same record; they are not local defaults (`MC-84`).
- Treat CADEvolve programs as trusted build inputs; do not add a network,
  filesystem, or prompt-injection boundary.
- Pin the CadQuery and OCP versions and record them in the result.
- Use stable defaults: 60 seconds wall clock and a 2 GiB address-space budget
  per child process. The 60-second clock starts at the child's ready signal. The
  budget is added to the child's inherited preload address space at fork, so the
  preload is not charged twice
  ([`EX-30`](extraction/decisions.md#ex-30--a-forked-child-reports-through-a-status-document-and-the-parent-commits)).
  A changed limit is a new execution environment and a new cache key.
- A child that does not signal ready within 10 seconds is killed and recorded as
  an `internal` failure. The ready timeout is a fixed constant, outside the
  60-second execution budget.
- The worker's ready document reports the preload duration and the resident set
  after the preload. The orchestrator copies them into the timing report as
  `import_ms`; they are startup, not program execution.
- Kill the child on timeout and record a `timeout` failure. A memory-limit
  failure records a `memory` failure: a child that dies of a memory signal while
  the address-space limit is in force is a memory failure, not an internal
  crash.
- A worker has one child in flight at a time. The child count is
  `--cadquery-jobs` (default `--jobs`), also capped by `journal_shard_count` and
  the memory bound
  ([`run-contract.md`](../run-contract.md#45-concurrency)). A CadQuery child
  already saturates a core, so the logic `--jobs` bound does not multiply
  execution children.
- Execute only the accepted AST subset from `02a`.
- Execute top-level statements in program order.

## Success result

`CadQueryRuntimeExtractionSuccess` contains:

- `program_id`, `program_sha256`, `ast_extraction_result_sha256`, and the
  environment record;
- `operation_recordings`: one per AST operation;
- `shape_snapshots`: one per solid-producing assignment;
- `workplane_frames`: one per workplane-producing operation;
- `selector_results`: one per evaluated CadQuery selector;
- `effect_deltas`: before/after state pairs and measured deltas;
- `regions`: one row per added or removed region, with its volume, area,
  bounding box, and centroid;
- `profile_areas`: one area per closed CadQuery profile;
- `point_probes`: one or two classified points per **bindable** solid state,
  written as `runtime_point_probes`. An unbindable state is not probed
  (`EX-26`); its Shape snapshot and entity table are still captured. A `p0`
  scope probes the final state only. A `p1` or `p2` scope probes every solid
  state, because the intermediate state a task binds is chosen when the task is
  constructed (`DS-REQ-10`), so `02b` cannot name it;
- `pair_distances`: one row per emitted `distance` pair in each bindable state,
  written as `runtime_pair_distances`;
- `final_state_id`;
- `runtime_extraction_result_sha256`.

Each `ShapeSnapshot` contains:

- `state_id` and `operation_id`;
- `shape_hash`;
- `is_solid`, `is_valid`;
- `volume`, `bbox_min`, `bbox_max`, and `centroid`;
- `face_count`, `edge_count`, and `vertex_count`;
- `entity_table_ref`, the canonical entity table for this state.

The entity table carries one row per face, edge, and vertex with a stable
`entity_id` and its `fingerprint_sha256`. The ID is a hash of `state_id`, entity
category, and the canonical geometric fingerprint; `fingerprint_sha256` is the
hash of that fingerprint:

- vertex: point;
- edge: endpoints and length;
- face: centroid, area, normal, and bounding box.

Raw kernel handles are internal to the child process and are never persisted.
Two entities in one state with the same fingerprint are a collision; reject the
program as ambiguous topology.

Each `CadQuerySelectorResult` contains:

- `selector_result_id` and `selector_id`;
- `state_id`;
- `selected_entity_ids`, the stable entity IDs;
- `count`.

Each `PointProbe` contains:

- `probe_id`, `state_id`, and `probe_index`;
- `point`, in the program frame;
- `is_inside`, the `is_inside(state, point)` classification;
- `distance_to_face_surface`, measured to the nearest face;
- `classifier` and the `margin` the probe was tested against;
- `source_span`, when known.

A probe within the clear-case margin is not emitted. Probe 0 is a seeded point
next to the state surface, kept only when it classifies inside; probe 1 is drawn
the same way and kept only when it classifies outside. Both are drawn by the
algorithm in
[`extraction/cadquery/algorithm/runtime.md#point-probes`](extraction/cadquery/algorithm/runtime.md#point-probes).
Neither probe is confined to the bounding box, and the state centroid is not a
probe.

Each `CadFeatureSolidStateEffectDelta` contains:

- `operation_id`;
- `before_state_id` and `after_state_id`;
- volume change, bounding-box change, and topology counts.

### Regions and CadQuery profile areas

`02b` is the only pipeline stage that can measure the material a feature adds or
removes, and the only pipeline stage that can measure a CadQuery profile's area.
`02c` is Go and cannot import CadQuery, so it copies these rows rather than
deriving them (`MC-85`).

A **region** is the material one solid state producing operation changes. Its
sign is the direction of the material difference, not the AST feature kind. The
measured `volume_change` chooses the preferred direction:

| Operation | Region solid |
|---|---|
| a first state, with no before state | the after state, `added` |
| a positive measured volume change | the after state minus the before state, `added` |
| a negative measured volume change | the before state minus the after state, `removed` |
| a zero measured volume change | no region |

When the preferred direction produces no solid but the opposite direction does,
the opposite is the material the operation changed; a compound receiver can be
invalid, so its volume change is not a reliable direction. The region takes that
opposite sign. This is the rule for every solid state producing operation.
`add_material`, `remove_material`, `construction`, and `modify` are AST feature
kinds, not region signs: a `fillet` or `chamfer` that removes material is a
`removed` region, a `shell`, `split`, or `intersect` that removes material is a
`removed` region, and a fillet on a concave edge that adds material is an
`added` region. A transform or `clean` that changes no material has no region.
The AST feature kind stays on the feature entity; the region sign is the
measured difference. A change whose magnitude is below `1e-9` cubic millimetres
is kernel noise and is zero; this is the same threshold as the
degenerate-final-state volume (`EX-34`) and `02c`'s `material_change.go`.

`02b` computes the region with the kernel's boolean difference in the direction
of the measured change, then measures the region solid's `volume`, `area`,
`bounding_box`, and `centroid`. `area` is the total surface area of the region
solid, not the area of one face. A boolean difference that fails, or whose
difference yields no solid while the volume change is non-zero, is a
`geometry_capture` failure. A zero change has no region row, and its effect
records a zero volume change. The row is written as `runtime_regions` and keyed
by `region:<operation_id>:<sign>`; `02c` maps it to the graph's region entity by
the producing operation and the same sign. A runtime region row is authoritative
for a non-zero change; `02c` uses its sign and does not re-derive it from the
AST feature kind.

**Worked example.** A state holds a 2 mm cube (8 cubic millimetres) and a
later state holds a 5 mm cube that contains it. The operation is `add_material`,
so its region is the later state minus the earlier state: 125 - 8 = 117 cubic
millimetres, the shell between the two cubes. Cutting the 2 mm cube out of the
5 mm cube is the opposite case: the operation is `remove_material`, the state
before it holds 125 cubic millimetres, the state after it holds 117, and the
region is 125 - 117 = 8 cubic millimetres. In both cases the region is the
material the operation changes, never the whole state. A fillet that removes
128 cubic millimetres is the same case as the cut: the before state minus the
after state is its removed region, even though the AST feature kind is `modify`.

A **CadQuery profile area** is the area the sketch's pending wires enclose on
its CadQuery workplane, before the solid-producing operation consumes them.
`02b` measures the run's whole wire set at the sketch's closing call — its last
call that adds a wire — and builds one face from all the wires, so an
overlapping wire counts once and a contained wire is a hole. The measured set is
the wires that lie on the closing call's CadQuery workplane:
`workplane(offset=)` keeps the receiver's wires in the same CadQuery context,
and a wire the context still holds from a receiver on another plane is not part
of this run's area. It writes one `runtime_profile_areas` row keyed by the AST
`profile_id`. A wire set the kernel cannot turn into a valid positive-area face
is a `geometry_capture` failure: a closure the contract cannot measure is not
silently given an area of zero. A face the kernel returns with
`isValid() == False`, or whose area rounds to a non-positive value, does not
bound a measurable region; a self-intersecting or self-touching closed wire is
the observed case. An open run has no row. A construction call
(`forConstruction`) adds no wire and is not a CadQuery profile (`EX-28`), and
neither is a point set (`pushPoints`).

### Execution timing report

The orchestrator writes the per-program timing table
`<run_dir>/02b-execute-cadquery/timings.parquet` after each pass. It is a
measurement report, not part of the runtime result: it is excluded from
`runtime_extraction_result_sha256` and from the `02b` unit identity, and it does
not enter a graph or a definition. Its row schema is
[`scope-constants.md` §4](../scope-constants.md#4-per-program-execution-timing-table).
A cache hit writes a row with null timings; a failure writes the time it took to
fail. Import and worker-ready time are separate from `execution_wall_ms`.

### Pair distances

`02b` measures the dense residue of `distance` pairs (a pair with a face or a
curved edge), because the emission rule is defined on a reference class of the
state's face attributes and the kernel is only available in Python. A vertex or
straight-edge pair is derived in `03b` and is not captured here (`DS-REQ-41`).
`02c` is Go and cannot import CadQuery, so it can copy the rows but not produce
them
([`extraction/graph-construction.md`](extraction/graph-construction.md#pair-rows),
[`python-and-golang.md`](../python-and-golang.md)).

The captured set is the emission rule of
[`graph-content.md` §4.1](../../requirements/graph-content.md#41-emission-rules)
applied to each bindable state:

- the reference classes are the face classes: one per face surface kind and one
  per bounding-box extreme plane a face lies in, both read from the entity
  table;
- the candidate endpoints are every face and every edge of the same state;
- a class whose member count exceeds `max_anchor_class_size` emits no rows;
- a pair of one entity with itself is dropped, and the two endpoints are ordered
  canonically by `entity_id`.

Each row is the exact minimum over the extrema the kernel returns for the pair,
in millimetres. A pair the kernel reports as touching or intersecting is `0.0`,
not a missing row. A kernel call that does not complete fails the program with
`cadquery_exception`; it is never recorded as a guessed or sentinel value. The
row names the kernel call that produced it, and `02c` copies that name as the
measurement evidence rule.

`02c` orders the two endpoints by `node_id` before it forms the measurement
identity, so the identity does not depend on which side happened to be the class
member
([`graph-persistence.md`](extraction/graph-persistence.md#graph-id-derivation)).
`02b`'s `entity_id` order makes each unordered pair appear once; it is not the
stored order.

The cost is measured, not assumed: on the selected program pool the full emitted
set costs 38.5 ms at the median, 185 ms at p90, and 811 ms at the worst sampled
program, against the 60-second child limit (`EX-25`). The generic distance
dispatcher is 20–3,000 times slower per pair and must not be used.

## Field contracts

The complete runtime algorithm is in
[`extraction/cadquery/algorithm/runtime.md`](extraction/cadquery/algorithm/runtime.md).
Field sets and canonical rules are in
[`extraction/cadquery/features/states.md`](extraction/cadquery/features/states.md),
[`extraction/cadquery/features/entities.md`](extraction/cadquery/features/entities.md),
[`extraction/cadquery/features/topology.md`](extraction/cadquery/features/topology.md),
[`extraction/cadquery/features/selectors.md`](extraction/cadquery/features/selectors.md),
[`extraction/cadquery/features/effects.md`](extraction/cadquery/features/effects.md),
[`extraction/cadquery/features/evidence.md`](extraction/cadquery/features/evidence.md),
[`extraction/canonicalization.md`](extraction/canonicalization.md),
[`extraction/runtime-schema.md`](extraction/runtime-schema.md),
[`extraction/cadquery/algorithm/geometry-classification.md`](extraction/cadquery/algorithm/geometry-classification.md),
and [`extraction/validation.md`](extraction/validation.md).

## Failure tombstone

`FailureTombstone` contains:

- `program_id`, `program_sha256`, `operation_id` when known, and `error_kind`;
- `error_kind` from [`extraction/validation.md`](extraction/validation.md),
  including `timeout`, `memory`, `cadquery_exception`, `recorder`,
  `non_solid_result`, `geometry_capture`, `missing_state`, and
  `fingerprint_collision`;
- `message`, `source_line`, and `source_span` when known;
- environment record;
- `cache_key`.

A failed result is never passed to graph assembly as a measurable state.

## Caching

The cache key includes the normalized program hash,
`ast_extraction_result_sha256`, extractor, `ast_schema_version`,
`runtime_schema_version`, and canonicalization versions, CadQuery and OCP
versions, the execution environment, timeout, memory limit, the implementation
scope, the digest of the five scope constants `02b` reads, and the capture-plan
digest. The five constants are `max_anchor_class_size`, `probe_grid_mm`,
`probe_sampling_tolerance_mm`, `probe_offset_limit_mm`, and
`probe_attempt_limit`; `max_state_entities` is a graph-construction constant and
is not part of this identity
([`scope-constants.md`](../scope-constants.md#1-what-this-record-is)). The
capture plan is the capture families the program's AST and scope select — the
captured state count and whether the program exercises a CadQuery selector,
CadQuery workplane, or CadQuery profile — so a scope change invalidates only the
programs whose plan changed. The unit identity names this digest and the
capture-plan digest, not the whole policy-file hash and the global
`implementation_scope`: a `max_state_entities` bump, a construction-constant
bump, or a P0 → P1 change that leaves a program's captured state set unchanged
does not rewrite its unit key.

### Dev cache

`generator run` defaults to a dev cache; `--exact` selects the exact key above.
The dev key is the canonical hash of the program, the AST extraction result, the
`runtime_schema` and `canonicalization` versions, and a dev-key schema version.
It does not name the extractor versions, the scope-constants values, the
execution limits, the execution environment, or `implementation_scope`.

A dev entry is stored under
`<cache_dir>/02b-execute-cadquery/dev/<dev_key>/entry/`, with a
`provenance.json` beside it recording the run, component versions, the five
scope constants, the capture plan, and the runtime status. A dev lookup tries
the dev key, then the exact key, then a bounded legacy exact key for the
pre-`O3b` composition. A hit at the second or third step is promoted into the
dev namespace; the exact entry is not rewritten. A missing legacy entry is a
miss, not an error.

A dev hit reuses the entry unless a declared invalidation rule demands a
recompute; the rules are a separate change, so with no rule a dev run reuses. A
dev hit is a declared reuse under the dev key, not the exact-mode byte-identical
recompute guarantee. An exact run never reads a dev entry. The dev key is not
part of `runtime_extraction_result_sha256` and does not rewrite the part
identity.

### Declared invalidation

A change ships its declaration in `generator/config/invalidations/<id>.yaml`;
`--invalidations` names the directory. A rule names a `pipeline_stage`, a
`change.atom` with `from` and `to`, and `when` criteria. The atoms are the
component and schema versions, the execution environment, the implementation
scope, and the five scope constants; the criteria are the AST methods,
operation kinds, feature kinds, capture families, state count, runtime status,
and the topology counts of any captured state. CadQuery workplane, CadQuery
selector, and CadQuery profile are capture-family values.

A rule matches a unit when the entry's provenance has `from`, the run has `to`,
and the selection record satisfies `when`; the unit is recomputed on a match.
An atom transition a rule names is declared: the units the rule's `when`
excludes are reused with no report. An atom transition no rule names is
undeclared: the unit is reused and the finish line names the atoms, so a code
change cannot pass unrecorded. A rule is a work list, not content: it changes
which units recompute, never a unit's rows. A malformed rule is an input error.
A missing rule directory is no rules.

The atom and criterion vocabularies are per pipeline stage and closed: an atom
is a fact that pipeline stage's provenance records, and a criterion is a field
its selection record fills. A rule that names another pipeline stage's atom or
criterion is an input error, because it could never select a unit. The lists are
the `pipelineStageInvalidationAtoms` and `pipelineStageInvalidationCriteria`
tables in `generator/internal/run/invalidation.go`; a pipeline stage that gains
a dev namespace adds its own entries there and its step doc names them.

```yaml
schema_version: 1
id: probe-curved-faces
pipeline_stage: 02b-execute-cadquery
change:
  atom: runtime_extractor
  from: "5"
  to: "6"
when:
  ast_methods_any: [cutBlind]
  any_state:
    face_count_gte: 8
reason: point-probe sampling changed for curved faces
```

### Dry run

`--dry-run` stops after `02b` and writes `dev-reuse-plan.json` into the `02b`
run directory. It starts no worker and writes no part, cache entry, or pipeline
stage marker, so the plan costs no execution time and leaves the next run's
work unchanged. Each entry names the program, its decision (`reuse`,
`recompute`, or `undeclared`), the origin of a reuse (`run`, `dev`, `exact`, or
`legacy`), the declared rule and atom of a recompute, and the changed atoms of
an undeclared reuse. The document carries the same totals as the finish line:
`reuse` includes `undeclared`, and `miss` counts a recompute no rule caused.
The plan always describes a dev run, whatever the cache mode.

A failure tombstone is reusable for the same key. A change to the CadQuery
program AST extraction result, either schema version, or canonicalization is a
cache miss.

The cache location, lookup, and resume rule are in
[`../run-contract.md`](../run-contract.md#8-cache). The run directory stores
one runtime result per program; a committed result, including a failure
tombstone, is not recomputed unless it is forced.

## Resolved questions

- **Sandbox.** *Resolved 2026-10-21.* No security sandbox. Run each program in a
  child process with a timeout and memory limit. CADEvolve programs are trusted
  build inputs, so network and filesystem isolation are not requirements.
- **Execution limits.** *Resolved 2026-10-21, raised 2026-12-02.* Use 60
  seconds and 2 GiB per child as stable defaults. The 30-second limit rejected a
  varying set of programs under host load: identical 2026-12-02 P1 dev runs
  recorded one to six `timeout` failures, which changed the accepted pool and
  every count downstream. The ready timeout stays 10 seconds, and a changed
  limit remains a new execution environment and a new cache key.
- **Entity identity.** *Resolved 2026-10-21.* Do not persist kernel handles. Use
  the stable geometric entity ID emitted by `02b`; reject fingerprint
  collisions.
- **CadQuery selector failure.** *Resolved 2026-10-21.* A CadQuery selector
  exception rejects the whole program. A valid CadQuery selector with zero
  matches is a successful result with count 0.
- **Runtime capture algorithm.** *Resolved 2026-10-22.* The exact
  instrumentation ABI, capture classes, state/CadQuery selector/entity/effect
  algorithms, final-state rule, and failure taxonomy are in
  [`extraction/cadquery/algorithm/runtime.md`](extraction/cadquery/algorithm/runtime.md).
