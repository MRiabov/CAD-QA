# CAD graph construction

**Parent:** [`02c — Build CAD graph`](../02c-build-cad-graph.md).

**Purpose:** define the deterministic mapping from the extraction contract to
the CAD graph (`EX-19`). Table schemas are in
[`graph-persistence.md`](graph-persistence.md);
this document defines which rows and relations are created.

## Inputs

- `CadQueryAstExtractionResult` from
  [`README.md`](README.md);
- `CadQueryRuntimeExtractionResult` from `02b`;
- program metadata from `01d`.

Reject the pair if either hash or any required reference is missing.

## IDs

Extraction IDs are local identities. Graph IDs are UUIDv5 values derived by the
rules in [`graph-persistence.md`](graph-persistence.md).

| CAD graph entity category | `local_id` | From |
|---|---|---|
| `cadquery_program` | `program` | Program row. |
| `operation` | `operation_id` | Every call operation. |
| `feature` | `operation_id` | Every solid state producing operation. |
| `solid_state` | `state_id` | Every shape snapshot. |
| `face` | `entity_id` | Face entity row. |
| `edge` | `entity_id` | Edge entity row. |
| `vertex` | `entity_id` | Vertex entity row. |
| `edge_endpoint` | `<edge_local_id>:start` or `:end` | Edge endpoints. |
| `cadquery_profile` | `profile_id` | CadQuery profile in the AST extraction result. |
| `cadquery_workplane` | `workplane_id` | CadQuery workplane in the AST extraction result and measured. |
| `region` | `<feature_local_id>:added` or `:removed` | Feature effect region. |
| `cadquery_selector_result` (P1) | `selector_result_id` | CadQuery selector result from the runtime extraction result. |
| `point_probe` | `probe_id` | Runtime point probe. |

An alias has no CAD graph entity. It is consumed when resolving the target
binding.

## CAD graph entity construction

1. Create one `cadquery_program` CAD graph entity with the program hashes,
   normalization version, extractor version, and CadQuery program runtime
   extraction result hash.
2. Create one `operation` CAD graph entity for every AST call operation. Use the
   AST extraction result's `operation_kind`, `method`, `order`, `source_line`,
   and `result_var`.
3. Create one `feature` CAD graph entity for every solid state producing
   operation. Use the `feature_kind` from the AST extraction result.
4. Create one `solid_state` CAD graph entity for every Shape snapshot. Set
   `is_final` on the last Shape snapshot in operation order.
5. Create face, edge, vertex, and edge-endpoint CAD graph entities from every
   state entity table.
6. Create CadQuery profile and CadQuery workplane CAD graph entities from the
   AST and runtime records. In P1, also create a CadQuery selector-result CAD
   graph entity for each runtime selector result.
7. Create one `region` CAD graph entity for every solid state producing
   operation that has a runtime region row. The row's `region_sign` is the
   direction of the material difference, not the AST feature kind:
   - a first state with no before state is `added` and its region is the after
     state;
   - a positive measured change prefers `added` and the after state minus the
     before state;
   - a negative measured change prefers `removed` and the before state minus
     the after state;
   - a zero measured change has no region row.
   When the preferred difference has no solid and the opposite does, the
   opposite is the region and its sign; a compound receiver can be invalid, so
   its change is not a reliable direction. This is the rule for `add_material`,
   `remove_material`, `construction`, and every `modify` that changes material,
   including `fillet`, `chamfer`, `shell`, `split`, and `intersect`. A transform
   or `clean` that changes no material has no region. The AST feature kind stays
   on the feature entity; the region sign is the measured difference. A
   non-zero change with no runtime region row is a contract defect, and a zero
   change with a row is the same. Set `in_final_chain` from the runtime effect
   chain: true when the region's after state is the final solid state or an
   ancestor of it, false for a tool body that no final state contains
   (`DS-REQ-47`).
8. Create one `point_probe` CAD graph entity for every runtime point probe. Copy
   the probe index, classification, and classifier; attach the probe point and
   distance as measurements.

## Relation construction

Create relations in this order; all endpoints must exist.

### Program and provenance

- `before` and `after` for consecutive operations in `order`.
- `creates` from an operation to its feature.
- `creates` from an operation to its solid state.
- `uses` from a feature to every CadQuery profile and CadQuery workplane used by
  its operation. The CadQuery profiles are the pending sketch the operation
  consumes: a CadQuery profile drawn before the nearest solid state producing
  operation on the receiver chain was consumed by that operation, so a
  second-level feature has a `uses` relation only to its own sketch and none to
  a first-level feature's CadQuery profile
  ([`EX-33`](decisions.md#ex-33--a-cadquery-profile-is-the-sketchs-pending-wire-set)).
  The CadQuery workplane is the nearest workplane record on the receiver chain,
  which may sit below that operation.
- `derived_from` from a CadQuery profile to its CadQuery workplane.

### Topology

- `has_face` from a solid state to every face in its entity table.
- `has_edge` from a face to every edge returned by the topology `face_has_edge`
  record.
- `has_vertex` from an edge to every vertex returned by the topology
  `edge_has_vertex` record.
- `adjacent_to` for every topology `face_adjacent_to_face` record.
- `endpoint_of` from each edge endpoint to its edge.

### Selection

P1: a P0 graph carries no CadQuery selector result entity and no selection
relation (`DS-REQ-40`).

- `selected_from` from a CadQuery selector result to its state.
- `selected_by` from every selected face, edge, or vertex to its CadQuery
  CadQuery selector result.
- `has_point_probe` from a solid state to every point probe of that state.

### Material change

- `adds_material` from a feature to its `added` region.
- `removes_material` from a feature to its `removed` region.
- `part_of` from each region to its feature.

Do not create a relation whose endpoint is missing. A missing endpoint rejects
the graph; it is not dropped.

Every relation carries CAD graph evidence: `evidence_kind`, `evidence_rule`, and
`evidence_refs`. A derived relation names the exact rule and the elements it
read. A relation whose evidence is missing rejects the graph.

## Emission rules

Per-entity measurements are emitted for every entity in their scope. A missing
row rejects the graph.

Pair relations and pair measurements are emitted only when the pair matches the
pair emission rule in
[`graph-content.md` §4.1](../../../requirements/graph-content.md#41-emission-rules).
A pair that is not emitted produces no row. It is not recorded as missing, and
it must not be guessed.

### Reference classes

A reference class is derived per bindable solid state from the extraction
records. A state outside the release implementation scope emits no pair rows
(`graph-content.md` §4.1). A class is the set of faces in one state that share
one label of one mechanism; it is derived whole and never reduced to a member.

| Mechanism | Derivation | Stored label |
|---|---|---|
| Face surface kind | The `face_surface_kind` of the face. | The `FaceSurfaceKind` value, for example `cylinder`. |
| Position | Every face that lies in an extreme plane of the state bounding box: all its points share that extreme's coordinate on one program axis. A face whose extent merely spans the extreme does not lie in the plane. | `min_x`, `max_x`, `min_y`, `max_y`, `min_z`, `max_z`; a face carries every extreme plane it lies in. |
| Provenance | The face first appears in the state of one operation: its `fingerprint_sha256` is absent from the previous state's entity table. | The operation id. |

The first state has no previous state, so every face in it counts as new. A
face carries one label per mechanism; a reference class is the set of faces that
share a label. The stored label is the graph value. `04` renders prompt wording
from it; the graph stores no English.

The outward normal is a face attribute, not a reference class: a planar face
stores the unit direction that points out of the solid. It is a continuous
vector, so no orientation label is derived from it and no axis is stored. A clue
about direction measures the angle between that vector and the axis the clue
names. It is a clue condition, not a pair endpoint. A pair angle between two
faces or two straight edges is a derived predicate (`DS-REQ-39`), not a relation
and not a pair row.

A face can carry several labels, and a label may select no face or several
faces. A label is not a relation and creates no row. Pair emission emits a
reference class whole when its member count is within `max_anchor_class_size`;
clue evaluation reads the set in every case.

### Pair rows

The P0 stored pair kind is the dense measurement `distance` for the kernel-only
residue: a pair with a face or a curved edge (`EX-25`, `DS-REQ-41`). `angle` is
a derived predicate and emits no row (`DS-REQ-39`). A vertex or straight-edge
`distance` is also derived and emits no row.
The P1 pair kinds are the sparse relations `coplanar_with` and `coaxial_with`.
`adjacent_to` is sparse by the same rule and is created from the topology
records, so it needs no separate emission step and no reference class. Any other
pair kind is not emitted.

A sparse pair kind is emitted for every true pair of the declared endpoint
entity kinds in a bindable state, with the endpoints in canonical id order. A
dense pair kind is emitted for each reference class in a bindable state whose
member count is at most `max_anchor_class_size`, times the candidate endpoints
of the declared endpoint entity kind in the same state; then:

1. drop a pair whose two endpoints are the same entity;
2. reduce to unordered pairs, so a pair of two class members appears once;
3. emit one row per remaining pair, with the endpoints in canonical id order.

A reference class over `max_anchor_class_size` emits no rows of a dense kind.
The class is not reduced: a partial class would make a clue's truth depend on
which members were dropped, because an absent pair row is indistinguishable from
a pair that does not hold. The omission is not written as a row, because the
member count and the constant reproduce it; a task clue that needs the class is
rejected at `03b` with that reason.

The row uses the relation or measurement id from
[`graph-persistence.md`](graph-persistence.md), which already includes the
program, the element name, and both endpoints. A measurement row carries the
measured value, unit, and tolerance; a relation row carries its `tolerance` and
CAD graph
evidence.

`distance` is measured by the kernel for the residue: `02c` copies each
`PairDistance` from the runtime extraction result to one `measurements.parquet`
row with `evidence_kind = measured` and `evidence_rule` equal to the row's
`kernel_call` ([`runtime-schema.md`](runtime-schema.md#runtime_pair_distances)).
`angle` and the vertex/straight-edge `distance` are not pair rows; `03b`
evaluates their exact rules from the stored primitives (`DS-REQ-39`,
`DS-REQ-41`). A runtime pair the emission rule does not draw is an orphan; a
pair the rule draws that the runtime result lacks is a missing row, because
`02b` captures the same rule over the same state. `02c` orders the two endpoints
by `node_id` before it forms the measurement identity, so a pair two classes
both draw, or a pair copied from a class whose member was the second side, still
gets one id. The relation `tolerance` is null unless the relation is
`coplanar_with` or `coaxial_with`, as
[`graph-persistence.md`](graph-persistence.md) defines.

An empty candidate set emits no rows. So does a reference class over
`max_anchor_class_size`. Neither is an error and neither is a gap.

### State size

The entity count of a solid state is its faces plus edges plus vertices. Regions
belong to features, not to the state, and are not counted.

When the count exceeds `max_state_entities`, reject the program: no graph is
emitted for it, and the failure records the state, the count, and the limit. Do
not truncate the state and do not emit a partial graph, because a task that
references the dropped entities would look unanswerable rather than invalid.
`max_state_entities` is the implementation-scope constant defined in
[`graph-content.md` §4.1](../../../requirements/graph-content.md#41-emission-rules);
read the recorded number and do not recompute it per run.

A reference class over `max_anchor_class_size` does not reject the program. It
emits no dense pair rows, and a clue that needs it is rejected at construction.
Only the state entity count rejects a program.

## Measurement construction

Use the measurement catalog in [`graph-persistence.md`](graph-persistence.md).
Every measurement carries `evidence_kind`, `evidence_rule`, and `evidence_refs`
from [`cadquery/features/evidence.md`](cadquery/features/evidence.md).

From the CadQuery program runtime extraction result:

- solid state: `volume`, `bounding_box`, `centroid`, `face_count`,
  `edge_count`, `vertex_count`, `validity`;
- face: `area`, `centroid`;
- edge: `length`, `centroid`; an edge has no `bounding_box` (`DS-ADR-24`);
- vertex: `centroid`;
- face `edge_count` and `vertex_count`: derived from the topology records, as
  the number of distinct `face_has_edge` edges and the number of distinct
  vertices reached by those edges;
- region: `volume`, `area`, `centroid`, copied from the
  `runtime_regions` row for the same producing operation and sign. The region
  value is measured by `02b`'s boolean difference; `02c` does not derive it from
  the consecutive states;
- CadQuery profile: `area`, copied from the `runtime_profile_areas` row whose
  `profile_id` matches, for a closed profile; an open profile has no area row;
- CadQuery selector result (P1): `selected_count`;
- point probe: `probe_point`, `distance_to_face_surface`;
- CadQuery workplane: `workplane_frame`;
- Solid state effect delta on the operation: `volume_change`,
  `bounding_box_change`, `topology_change`.

From the CadQuery program AST extraction result, create only exact derived
measurements for operation counts or literal facts that the catalog allows. Do
not derive geometry from method names. A region, or a closed CadQuery profile,
with no matching runtime row is a missing required measurement and rejects the
graph; it is not filled from an AST formula.

A measurement `tolerance` is null unless the run policy or the record supplies
an override. Do not write a per-program tolerance policy.

## CadQuery selector mapping

P1: a P0 graph builds no CadQuery selector result entity, so a P0 `02c` pass
consumes no runtime CadQuery selector result (`DS-REQ-40`).

- Copy `selector_id`, `selected_entity_category`, `state_id`, and
  `selected_entity_ids` from the runtime result.
- Create `selected_by` relations only for face, edge, and vertex entities.
- The `selected_count` measurement equals the number of membership edges.
- A selected entity ID that cannot be resolved in the state entity table rejects
  the graph.

## CadQuery workplane mapping

- Create one `cadquery_workplane` CAD graph entity for every CadQuery workplane
  in the AST extraction result.
- Attach the measured `workplane_frame` when the runtime result provides it.
- An AST frame that is `unknown` is not a measurement; do not invent one.
- A runtime frame without a CadQuery workplane in the AST extraction result
  rejects the graph.

## Operation solid state effect deltas

The effect is measured on the operation that produces the state, not on the
feature it creates. A feature's material-change volume is the `volume` of its
region (`DS-REQ-48`).

- Create one effect measurement set for every solid state producing operation
  with a captured effect.
- A solid state producing operation without an effect rejects the graph.
- A non-solid state producing operation has no effect measurements.

## Ordering and duplicate handling

- CAD graph entities, relations, and measurements are sorted by their graph keys
  before writing.
- Duplicate `node_id`, `relation_id`, or `measurement_id` is a graph error, not
  a merge.
- A duplicate extraction row is rejected; it is not resolved by last-write-wins.

## Validation

Reject before writing when:

- an AST operation has no runtime recording;
- a solid state producing operation has no state or effect;
- a CadQuery selector result has no state or a selected ID outside that state
  (P1);
- a point probe has no state, its probe index is not 0 or 1, or the state's two
  probes carry the same label;
- a CadQuery workplane frame has no AST record;
- a measurement or relation endpoint is missing;
- a relation carries a non-null `tolerance` outside the geometry-classification
  relations, or is missing a relation evidence field;
- a graph ID is not deterministic from its documented components;
- an extraction entity or measurement has an unknown schema version.
