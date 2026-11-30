# CAD graph persistence

**Parent:** [`02c — Build CAD graph`](../02c-build-cad-graph.md).

**Purpose:** define the persisted CAD graph: its tables, IDs, attributes,
enums, tolerances, and evidence fields. The deterministic mapping from
extraction records is in [`graph-construction.md`](graph-construction.md).

## Graph tables

`CadGraph` is three logical Parquet tables: `nodes.parquet`,
`relations.parquet`, and `measurements.parquet`. The graph for one program is
the subset of rows whose `program_id` matches; the tables are one logical table
each, stored as Parquet shard parts. A program's rows are a partition within a
shard, not a separate table. Every row carries `program_id` and
`graph_schema_version`. `graph_schema_version` is constant across the artifact.
Physical partitioning and file paths are artifact concerns in
[`../../artifacts.md`](../../artifacts.md); the part layout and resume rule are
in
[`../../run-contract.md`](../../run-contract.md#3-run-directory).

Parquet and Arrow types are used, not a SQL dialect. `UUID` is
`FIXED_LEN_BYTE_ARRAY(16)` with the UUID logical type. `STRING` is UTF-8.
`LIST<T>` and `STRUCT<...>` are the standard three-level list and nested group
encodings.

Parquet has no `LowCardinality` logical type. The equivalent is dictionary
encoding (`RLE_DICTIONARY`), which is an encoding rather than a logical type.
Parquet's `ENUM` logical annotation is still a string and carries neither the
enum value set nor a compact code. Closed enum columns here are `STRING` with a
closed value set and must use dictionary encoding. This maps to
`LowCardinality(String)` in a columnar store that supports the column type. Join
keys are UUID, never enum strings.

### `nodes.parquet`

| Column | Parquet type | Null | Meaning |
|---|---|---|---|
| `program_id` | `STRING` | not null | `cadqaprog:<program_sha256>`. |
| `graph_schema_version` | `STRING` | not null | Constant across the artifact. |
| `node_id` | `UUID` | not null | Deterministic UUIDv5 of `(program_id, node_type, local_id)`. |
| `node_type` | `STRING` enum `GraphNodeType` | not null | Graph entity category. |
| `local_id` | `STRING` | not null | Stable ID within the program and node type. |
| `state_id` | `STRING` | nullable | Containing or selected solid state, when the CAD graph entity type requires one. |
| `operation_id` | `STRING` | nullable | Creating or evaluated operation, when the CAD graph entity type requires one. |
| `label` | `STRING` | not null | Display string; not used for identity or binding. |
| `attributes` | `STRUCT` tagged union | not null | Exactly one group is non-null and matches `node_type`. |

### `relations.parquet`

| Column | Parquet type | Null | Meaning |
|---|---|---|---|
| `program_id` | `STRING` | not null | `cadqaprog:<program_sha256>`. |
| `graph_schema_version` | `STRING` | not null | Constant across the artifact. |
| `relation_id` | `UUID` | not null | Deterministic UUIDv5 of the relation identity. |
| `relation_type` | `STRING` enum from `graph-content.md` | not null | Relation category. |
| `from_node_id` | `UUID` | not null | Existing `nodes.parquet.node_id`. |
| `to_node_id` | `UUID` | not null | Existing `nodes.parquet.node_id`. |
| `tolerance` | `Tolerance` | nullable | Null means inherit the run tolerance policy; otherwise an override. |
| `evidence_kind` | `STRING` enum `derived`, `measured` | not null | How the relation was obtained. |
| `evidence_rule` | `STRING` | not null | Exact rule or kernel operation used. |
| `evidence_refs` | `LIST<EvidenceRef>` | not null | References that reproduce the relation. |

Only the geometry-classification relations — `coplanar_with` and
`coaxial_with` — carry a `tolerance`.
Every other relation has a null `tolerance`, because it is derived from records
rather than from a geometric comparison. A null relation `tolerance` inherits
the run policy's `unitless` entry, because a geometric comparison is
dimensionless.

A panic in one program's graph assembly is recovered at the program boundary and
recorded as an `internal` failure for that program; it does not stop the shard.
Every relation carries CAD graph evidence. A derived relation sets
`evidence_kind` to `derived`, names the exact predicate in `evidence_rule`, and
lists the graph elements it read in `evidence_refs`; the endpoints are already
`from_node_id` and `to_node_id`. A measured relation, if one is added, sets
`evidence_kind` to `measured` and names the kernel call.

### `measurements.parquet`

| Column | Parquet type | Null | Meaning |
|---|---|---|---|
| `program_id` | `STRING` | not null | `cadqaprog:<program_sha256>`. |
| `graph_schema_version` | `STRING` | not null | Constant across the artifact. |
| `measurement_id` | `UUID` | not null | Deterministic UUIDv5 of `(program_id, subject_node_id, object_node_id or "", measurement_type)`. |
| `subject_node_id` | `UUID` | not null | Existing `nodes.parquet.node_id`. |
| `object_node_id` | `UUID` | nullable | Existing `nodes.parquet.node_id`; null for a one-entity measurement. |
| `measurement_type` | `STRING` enum `MeasurementType` | not null | Measurement category. |
| `value` | `MeasurementValue` | not null | Typed measurement value. |
| `unit` | `STRING` enum `MeasurementUnit` | not null | Unit or stated frame; use `unitless` when there is no unit. |
| `evidence_kind` | `STRING` enum `derived`, `measured` | not null | How the measurement was obtained. |
| `evidence_rule` | `STRING` | not null | Exact rule or kernel operation used. |
| `evidence_refs` | `LIST<EvidenceRef>` | not null | References that reproduce the measurement. |
| `tolerance` | `Tolerance` | nullable | Null means inherit the run tolerance policy; otherwise an override. |

### Measurement value types

These are closed tagged unions. A row with zero or several non-null groups
rejects the graph.

| Value type | Fields |
|---|---|
| `Point3D` | `x: double`, `y: double`, `z: double` |
| `Vector3D` | `x: double`, `y: double`, `z: double` |
| `BoundingBox` | `min: Point3D`, `max: Point3D` |
| `BoundingBoxChange` | `before: BoundingBox`, `after: BoundingBox` |
| `TopologyDelta` | `face_delta: int64`, `edge_delta: int64`, `vertex_delta: int64` |
| `WorkplaneFrame` | `origin: Point3D`, `x_direction: Vector3D`, `normal: Vector3D` |
| `MeasurementValue` | `kind: MeasurementValueKind`; exactly one non-null group: `scalar: double`, `integer: int64`, `boolean: bool`, `point: Point3D`, `bounding_box: BoundingBox`, `bounding_box_change: BoundingBoxChange`, `topology_delta: TopologyDelta`, `workplane_frame: WorkplaneFrame` |

`MeasurementValueKind`: `scalar`, `integer`, `boolean`, `point`,
`bounding_box`, `bounding_box_change`, `topology_delta`, `workplane_frame`.

`MeasurementUnit`: `millimetre`, `square_millimetre`, `cubic_millimetre`,
`degree`, `radian`, `unitless`.

#### Measurement type catalog

| `measurement_type` | Value kind | Unit | Subject | Object |
|---|---|---|---|---|
| `volume` | `scalar` | `cubic_millimetre` | `solid_state`, `region` | null |
| `area` | `scalar` | `square_millimetre` | `face`, `cadquery_profile`, `region` | null |
| `length` | `scalar` | `millimetre` | `edge`, `cadquery_path_segment` | null |
| `distance` | `scalar` | `millimetre` | `face`, `edge` | `face`, `edge` |
| `bounding_box` | `bounding_box` | `millimetre` | `solid_state` | null |
| `centroid` | `point` | `millimetre` | `solid_state`, `face`, `edge`, `vertex`, `region` | null |
| `probe_point` | `point` | `millimetre` | `point_probe` | null |
| `distance_to_face_surface` | `scalar` | `millimetre` | `point_probe` | null |
| `face_count` | `integer` | `unitless` | `solid_state` | null |
| `edge_count` | `integer` | `unitless` | `solid_state`, `face` | null |
| `vertex_count` | `integer` | `unitless` | `solid_state`, `face` | null |
| `selected_count` | `integer` | `unitless` | `cadquery_selector_result` | null |
| `validity` | `boolean` | `unitless` | `solid_state` | null |
| `volume_change` | `scalar` | `cubic_millimetre` | `operation` | null |
| `bounding_box_change` | `bounding_box_change` | `millimetre` | `operation` | null |
| `topology_change` | `topology_delta` | `unitless` | `operation` | null |
| `workplane_frame` | `workplane_frame` | `millimetre` | `cadquery_workplane` | null |

The catalog is the stored measurement vocabulary. `angle` is not in it: it is a
derived predicate evaluated at read time from the attributes and measurements
already listed (`DS-REQ-39`). A curved-edge angle and the path tangent are P1
and need a stored direction or tangent primitive; that is P1 schema work, not a
P0 row. Removing `angle` predates the first artifact that could carry the
measurement type and changes no column or value group, so it does not change
`graph_schema_version`.

`distance` is in the catalog only for the measured residue: a pair with a face
or a curved edge. A vertex–vertex, vertex–straight-edge, or
straight-edge–straight-edge distance is a derived predicate and has no row
(`DS-REQ-41`).

For `workplane_frame`, `unit` describes the origin; the direction components are
unitless.

#### Tolerance

| Tolerance type | Fields |
|---|---|
| `Tolerance` | `kind: ToleranceKind`, `value: double \| null`, `unit: MeasurementUnit \| null` |
| `TolerancePolicy` | `millimetre: Tolerance`, `square_millimetre: Tolerance`, `cubic_millimetre: Tolerance`, `degree: Tolerance`, `radian: Tolerance`, `unitless: Tolerance` |

`ToleranceKind`: `exact`, `absolute`, `relative`.

- `exact`: `value` and `unit` are null.
- `absolute`: `value` is non-negative and `unit` is required and is not
  `unitless`.
- `relative`: `value` is a non-negative fraction and `unit` is null.

`TolerancePolicy` is resolved once per run, not per measurement and not per
program. It is stored once in the run manifest with `tolerance_policy_version`
and `tolerance_policy_sha256`; every graph artifact in the run reads the same
policy. The run manifest is defined in
[`../../run-contract.md`](../../run-contract.md#2-run-identity-and-the-run-manifest).
A measurement `tolerance` of null inherits the policy entry for its
`unit`; a non-null value overrides it. Counts and validity are exact by default
through the `unitless` policy. A literal length may carry an `exact` override.

Answer-scoring tolerance is not this tolerance type. It belongs to the task
definition and the release `tolerance` field.

#### CAD graph evidence references

| Evidence reference type | Fields |
|---|---|
| `EvidenceRef` | `kind: EvidenceRefKind`; exactly one non-null group: `node: NodeEvidenceRef`, `measurement: MeasurementEvidenceRef`, `operation: OperationEvidenceRef`, `source_line: SourceLineEvidenceRef`, `runtime_artifact: RuntimeArtifactEvidenceRef` |
| `NodeEvidenceRef` | `node_id: UUID` |
| `MeasurementEvidenceRef` | `measurement_id: UUID` |
| `OperationEvidenceRef` | `operation_id: STRING` |
| `SourceLineEvidenceRef` | `source_line: int64` |
| `RuntimeArtifactEvidenceRef` | `artifact_uri: STRING`, `artifact_field: STRING \| null` |

`EvidenceRefKind`: `node`, `measurement`, `operation`, `source_line`,
`runtime_artifact`.

### Parquet struct declarations

The schema tables above are the field lists. The nested Parquet groups are
written out here so the physical schema is unambiguous. `TolerancePolicy` is not
a Parquet column; it is a run-manifest model listed with the tolerance types.

```text
NodeAttributes = STRUCT<
  cadquery_program: CadQueryProgramAttributes | NULL,
  operation: OperationAttributes | NULL,
  feature: FeatureAttributes | NULL,
  solid_state: SolidStateAttributes | NULL,
  point_probe: PointProbeAttributes | NULL,
  face: FaceAttributes | NULL,
  edge: EdgeAttributes | NULL,
  vertex: VertexAttributes | NULL,
  edge_endpoint: EdgeEndpointAttributes | NULL,
  cadquery_profile: CadQueryProfileAttributes | NULL,
  cadquery_workplane: CadQueryWorkplaneAttributes | NULL,
  cadquery_path: CadQueryPathAttributes | NULL,
  cadquery_path_point: CadQueryPathPointAttributes | NULL,
  cadquery_path_segment: CadQueryPathSegmentAttributes | NULL,
  region: RegionAttributes | NULL,
  cadquery_selector_result: CadQuerySelectorResultAttributes | NULL
>

Point3D = STRUCT<x: DOUBLE, y: DOUBLE, z: DOUBLE>
Vector3D = STRUCT<x: DOUBLE, y: DOUBLE, z: DOUBLE>
BoundingBox = STRUCT<min: Point3D, max: Point3D>
BoundingBoxChange = STRUCT<before: BoundingBox, after: BoundingBox>
TopologyDelta = STRUCT<face_delta: INT64, edge_delta: INT64, vertex_delta: INT64>
WorkplaneFrame = STRUCT<origin: Point3D, x_direction: Vector3D, normal: Vector3D>

MeasurementValue = STRUCT<
  kind: STRING,
  scalar: DOUBLE | NULL,
  integer: INT64 | NULL,
  boolean: BOOLEAN | NULL,
  point: Point3D | NULL,
  bounding_box: BoundingBox | NULL,
  bounding_box_change: BoundingBoxChange | NULL,
  topology_delta: TopologyDelta | NULL,
  workplane_frame: WorkplaneFrame | NULL
>

Tolerance = STRUCT<
  kind: STRING,
  value: DOUBLE | NULL,
  unit: STRING | NULL
>

NodeEvidenceRef = STRUCT<node_id: UUID>
MeasurementEvidenceRef = STRUCT<measurement_id: UUID>
OperationEvidenceRef = STRUCT<operation_id: STRING>
SourceLineEvidenceRef = STRUCT<source_line: INT64>
RuntimeArtifactEvidenceRef = STRUCT<artifact_uri: STRING, artifact_field: STRING | NULL>

EvidenceRef = STRUCT<
  kind: STRING,
  node: NodeEvidenceRef | NULL,
  measurement: MeasurementEvidenceRef | NULL,
  operation: OperationEvidenceRef | NULL,
  source_line: SourceLineEvidenceRef | NULL,
  runtime_artifact: RuntimeArtifactEvidenceRef | NULL
>
```

### Encoding requirements

| Columns | Encoding | Reason |
|---|---|---|
| `node_type`, `relation_type`, `measurement_type`, `evidence_kind`, `unit`, `MeasurementValue.kind`, `Tolerance.kind`, `EvidenceRef.kind` | dictionary (`RLE_DICTIONARY`) required | Closed low-cardinality enums. |
| `graph_schema_version` | dictionary required | Repeated low-cardinality value. |
| `program_id`, `state_id`, `operation_id` | dictionary recommended | Repeated within a program's row groups. |
| `node_id`, `relation_id`, `measurement_id` | none; fixed-width UUID | Identity columns. Each value is one row's own key: it is read and compared as an id, so a dictionary index would add a decode step and save nothing. |
| `from_node_id`, `to_node_id`, `subject_node_id`, `object_node_id` | dictionary (`RLE_DICTIONARY`) required | Endpoint columns. A column chunk holds one program with at most `max_state_entities` entities, so the dictionary has a few hundred entries and the index is about nine bits against sixteen bytes. |
| `label`, `selector_expression`, `evidence_rule` | plain | High-cardinality text. |

A columnar store may expose a closed string enum as `LowCardinality(String)`.
`Enum8` or `Enum16` is optional; it is that store's storage choice, not part of
the Parquet contract. The graph is served from Parquet and no analytics store is
chosen; adopting one needs its own decision ([`DS-ADR-04`](../../decisions.md)).

### Row order

A complete part is written in a stable sort order, as
[`run-contract.md`](../../run-contract.md#3-run-directory) requires. The order
is `(program_id, relation_type, from_node_id, to_node_id)` for
`relations.parquet` and
`(program_id, state_id, subject_node_id, object_node_id, measurement_type)` for
`measurements.parquet`, comparing the id bytes rather than a derived index.

The leading endpoint therefore repeats across a run of rows, so its dictionary
index is a run and the trailing endpoint delta-encodes within it. A reader that
needs another order applies its own, because the sort is a storage property and
not part of the row contract.

## Run-level tolerance policy

`TolerancePolicy` is resolved once per run. It is not derived per program and is
not stored on each measurement. The run manifest carries the policy,
`tolerance_policy_version`, and `tolerance_policy_sha256`; every graph artifact
in the run references the same policy. The manifest and the policy file are in
[`../../run-contract.md`](../../run-contract.md#11-tolerance-policy).

The policy is part of the graph artifact identity. A change to any tolerance is
a new policy version and a new graph artifact; it never edits an existing graph.
Measurement `tolerance` null inherits the policy; a non-null value overrides it.

This policy covers measurement precision only. A relation row carries its own
`tolerance` column: null inherits the policy's `unitless` entry, and a non-null
value overrides it. The relation tolerance is excluded from `relation_id`.
Answer-scoring tolerance remains the task definition's `Tolerance` and the
release `tolerance` field.

## Table scope

- `nodes.parquet` is the only table that stores graph entities. `node_type` is
  the closed discriminator; an unknown value rejects the graph.
- `relations.parquet` stores relations. It stores no graph entity attributes.
- `measurements.parquet` stores measurements. A measurement is a graph element,
  not a graph entity: it has a `measurement_id` and never a `node_id`.
- A graph entity never appears as a measurement row, and a measurement never
  appears as a CAD graph entity row. `graph-content.md` lists Measurement as an
  entity category; in storage it is a `measurements.parquet` row, not a CAD
  graph entity.
- `state_id` and `operation_id` are scope columns, not attributes. Their
  nullability is defined per node type below.
- `attributes` is one Parquet struct with one nullable group per node type.
  Exactly one group is non-null, and its field name equals `node_type`. A row
  with zero or several non-null groups rejects the graph.
- `label` is a non-empty display string. It is stable but not unique, and it is
  never used for identity, binding, or prompt text.

## Graph ID derivation

`program_id` remains a string of the form `cadqaprog:<program_sha256>`. It is a
domain key used by the release contract, not a graph-local UUID.

Every graph-local ID is a native 16-byte UUID stored in Parquet as the `UUID`
logical type, which is physically `FIXED_LEN_BYTE_ARRAY(16)`. The IDs are
deterministic UUIDv5 values, not random UUIDv4 or time-ordered UUIDv7 values.
The namespace is:

```text
CADQA_GRAPH_ID_NAMESPACE =
  UUIDv5(NAMESPACE_DNS, "cad-qa.graph")
  = 09097f5d-9da1-540a-8bf7-20aed4f8a370
```

The UUIDv5 name is the UTF-8 encoding of the canonical components joined by one
NUL byte (`0x00`), with no trailing NUL. No component may contain a NUL byte. A
null optional component is encoded as the empty component.

| ID | ID type | Canonical components |
|---|---|---|
| `node_id` | UUID | `program_id`, `node_type`, `local_id` |
| `relation_id` | UUID | `program_id`, `relation_type`, `from_node_id`, `to_node_id` |
| `measurement_id` | UUID | `program_id`, `subject_node_id`, `object_node_id or ""`, `measurement_type` |
| `program_id` | str | `cadqaprog:<program_sha256>` |
| `local_id` | str | Defined per node type below. |
| `state_id`, `operation_id`, `entity_id`, `selector_result_id` | str | Stable IDs from `02a` or `02b`. |

`from_node_id`, `to_node_id`, `subject_node_id`, and `object_node_id` are
canonical lowercase hyphenated UUID strings when they are used as UUIDv5 name
components. Measurement identity follows `graph-content.md`: the subject or pair
plus the measurement name. The measurement value, unit, tolerance, and CAD graph
evidence do not participate in `measurement_id`. The relation tolerance and CAD
graph evidence do not participate in `relation_id` either.

`node_id` is not parsed. `node_type` and `local_id` are separate columns, so the
readable identity components remain available for debugging and filtering.

Go carries graph-local IDs as a 16-byte UUID value, such as `uuid.UUID` from
`github.com/google/uuid`, not as a `string`. The Parquet boundary must read and
write the UUID logical type directly. Do not convert an ID to text for storage,
map keys, comparisons, or joins. Convert to canonical lowercase hyphenated text
only when forming a UUIDv5 name component or writing inspection output.
`program_id` and the `02a`/`02b` IDs remain strings.

## CAD graph entity types and local identity

`local_id` is defined as follows. `node_id` is derived from it, `program_id`,
and `node_type` as specified in [Graph ID derivation](#graph-id-derivation).
`ordinal` is a zero-based position in the AST extraction list for the creating
operation. `index` and `sequence_index` are zero-based. `source_line` is
one-based.

| `node_type` | `local_id` | `state_id` | `operation_id` |
|---|---|---|---|
| `cadquery_program` | `program` | null | null |
| `operation` | `operation_id` | null | the same `operation_id` |
| `feature` | `operation_id` | null | creating operation |
| `solid_state` | `state_id` | the same `state_id` | producing operation |
| `face` | `entity_id` from `02b` | containing solid state | producing operation of that state |
| `edge` | `entity_id` from `02b` | containing solid state | producing operation of that state |
| `vertex` | `entity_id` from `02b` | containing solid state | producing operation of that state |
| `edge_endpoint` | `{edge_local_id}:{start\|end}` | state of the edge | producing operation of that state |
| `cadquery_profile` | `{operation_id}:{ordinal}` | null | creating operation |
| `cadquery_workplane` | `{operation_id}:{ordinal}` | null | creating or using operation |
| `cadquery_path` | `{operation_id}:{ordinal}` | null | creating operation |
| `cadquery_path_point` | `{path_local_id}:{ordinal}` | null | creating operation of the path |
| `cadquery_path_segment` | `{path_local_id}:{ordinal}` | null | creating operation of the path |
| `region` | `{feature_local_id}:{added\|removed}` | state after the feature | creating operation of the feature |
| `cadquery_selector_result` | `selector_result_id` from `02b` | selected state | evaluated operation |
| `point_probe` | `probe_id` from `02b` | probed solid state | producing operation of that state |

## CAD graph entity attributes

`GraphNodeType` is the closed enum of the `node_type` values in the table above.
`NodeAttributes` is a tagged union with one group per `GraphNodeType` value. The
group named by `node_type` is the only non-null group. `Sha256` is 64 lowercase
hexadecimal characters; `str` is a non-empty UTF-8 string; an ordinal, index, or
count is a non-negative 64-bit integer.

| `node_type` | Attributes struct | Fields |
|---|---|---|
| `cadquery_program` | `CadQueryProgramAttributes` | `program_sha256: Sha256`, `normalization_version: str`, `extractor_version: str`, `runtime_extraction_result_sha256: Sha256`, `graph_identity_sha256: Sha256` |
| `operation` | `OperationAttributes` | `operation_kind: OperationKind`, `method: str`, `order: int`, `source_line: int`, `result_var: str \| None` |
| `feature` | `FeatureAttributes` | `feature_kind: FeatureKind` |
| `solid_state` | `SolidStateAttributes` | `sequence_index: int`, `is_final: bool`, `is_solid: bool`, `shape_hash: Sha256 \| None` |
| `point_probe` | `PointProbeAttributes` | `probe_index: int`, `is_inside: bool`, `classifier: ProbeClassifier`, `margin: float` |
| `face` | `FaceAttributes` | `fingerprint_sha256: Sha256`, `face_surface_kind: FaceSurfaceKind`, `outward_normal: Vector3D \| None`, `position: LIST<FramePosition>` |
| `edge` | `EdgeAttributes` | `fingerprint_sha256: Sha256`, `edge_curve_kind: EdgeCurveKind`, `is_closed: bool` |
| `vertex` | `VertexAttributes` | `fingerprint_sha256: Sha256` |
| `edge_endpoint` | `EdgeEndpointAttributes` | `end: EdgeEnd` |
| `cadquery_profile` | `CadQueryProfileAttributes` | `profile_kind: ProfileKind`, `is_closed: bool` |
| `cadquery_workplane` | `CadQueryWorkplaneAttributes` | `workplane_kind: WorkplaneKind`, `named_plane: NamedPlane \| None` |
| `cadquery_path` | `CadQueryPathAttributes` | `path_kind: PathKind`, `is_closed: bool` |
| `cadquery_path_point` | `CadQueryPathPointAttributes` | `index: int` |
| `cadquery_path_segment` | `CadQueryPathSegmentAttributes` | `index: int`, `segment_kind: PathSegmentKind` |
| `region` | `RegionAttributes` | `region_sign: RegionSign`, `in_final_chain: bool` |
| `cadquery_selector_result` | `CadQuerySelectorResultAttributes` | `selector_id: str`, `selector_expression: str \| None`, `selector_kind: SelectorKind`, `source_line: int` |

### Attribute enums

| Enum | Values |
|---|---|
| `OperationKind` | `workplane`, `sketch`, `path`, `solid`, `cadquery_selector`, `boolean`, `assembly`, `modifier`, `transform`, `accessor` |
| `FeatureKind` | `add_material`, `remove_material`, `modify`, `construction` |
| `FaceSurfaceKind` | `plane`, `cylinder`, `cone`, `sphere`, `torus`, `bspline`, `other` |
| `FramePosition` | `min_x`, `max_x`, `min_y`, `max_y`, `min_z`, `max_z` |
| `EdgeCurveKind` | `line`, `circle`, `ellipse`, `hyperbola`, `parabola`, `bspline`, `other` |
| `EdgeEnd` | `start`, `end` |
| `ProbeClassifier` | `is_inside` |
| `ProfileKind` | `rectangle`, `circle`, `ellipse`, `polygon`, `slot`, `other` |
| `WorkplaneKind` | `named`, `custom`, `face` |
| `NamedPlane` | `xy`, `yz`, `xz` |
| `PathKind` | `line`, `polyline`, `spline`, `arc`, `helix`, `other` |
| `PathSegmentKind` | `line`, `arc`, `spline`, `other` |
| `RegionSign` | `added`, `removed` |
| `SelectorKind` | `string`, `call`, `filter`, `implicit` |

`FaceSurfaceKind` names the geometric surface of a face; `FaceKind` would
conflate the entity category with its geometry. `EdgeCurveKind` names the curve
of an edge. These names are a graph schema change from an earlier `SurfaceKind`
/ `CurveKind` draft.

### Attribute rules

- The attribute groups are closed structs. An unknown field rejects the graph;
  it is not ignored.
- Attributes carry identity, classification, and scope only. Numeric geometry,
  counts, distances, angles, bounding boxes, validity, and volume changes are
  measurements, not attributes.
- `fingerprint_sha256` is the SHA-256 of the canonical geometric fingerprint
  that `02b` uses to derive `entity_id`. `02b` emits it with `entity_id`; `02c`
  copies it. It is an audit value, not a measurement. `02c` recomputes it only
  under `--force`, and a mismatch between the attribute hash, the entity table,
  and `entity_id` rejects the graph.
- `runtime_extraction_result_sha256` is produced by `02b` and copied by `02c`.
  `02c` verifies it under `--force`; it does not recompute it on the normal
  path.
- `graph_identity_sha256` is the `02c` unit identity for the program:
  `(ast_extraction_result_sha256, runtime_extraction_result_sha256, graph_schema_version, graph_builder version, graph_rule_set_version, tolerance policy hash, scope_constants_sha256, implementation_scope)`.
  It is the per-program identity downstream stages use, so a shard file hash
  never leaks into `03b`'s identity. It is not a hash of the graph rows and
  never hashes a float.
- `shape_hash` is the shape identity hash from `02b`. It is not a measurement.
- `is_final` is true for exactly one solid-state CAD graph entity when the graph
  has at least one solid state.
- `is_closed` is the closed flag reported by the origin graph entity. `02c` does
  not recompute it from geometry.
- `outward_normal` is null when the face is not planar; otherwise it is the unit
  direction that points out of the solid. It is a continuous vector, not one of
  six axes; a prompt renders the axis wording from it.
- `position` is a list: a face carries every bounding-box extreme plane it lies
  in, and several faces may carry the same extreme plane.
- `result_var` is internal provenance. It is never rendered into a prompt.
- `selector_expression` is the CadQuery selector expression, or null when the
  CadQuery selector is implicit (`faces()` with no argument) or a
  `NearestToPointSelector`. A null is the absence of an expression, not an empty
  string and not a sentinel
  ([`selectors.md`](ast/features/selectors.md#ast-cadquery-selectors),
  `DS-REQ-40`).
- A null optional field means the measurement value is absent. Empty strings and
  sentinel values such as `-1` are invalid.

### Validation invariants

- `node_type` matches the one non-null `attributes` group, and `node_id` uses
  the `local_id` from the table above.
- `state_id` and `operation_id` follow the table above exactly.
- `sequence_index` is unique and strictly increases with operation order.
- Every relation endpoint is an existing `node_id`; every measurement subject
  and every non-null object is an existing `node_id`; a missing reference
  rejects the graph.
- Every P0 CAD graph entity category has a row when the AST extraction result or
  CadQuery program runtime extraction result has an instance. P1 categories may
  be absent in a P0 graph.
- `MeasurementValue`, `Tolerance`, and `EvidenceRef` each have exactly one
  non-null group matching their `kind`.
- `measurement_type` determines the measurement value kind and `unit` through
  the catalog; a mismatch rejects the graph.
- Every `cadquery_program` CAD graph entity carries `graph_identity_sha256`, and
  it equals the `02c` unit identity recomputed from the program's inputs.
- `TolerancePolicy`, `tolerance_policy_version`, and `tolerance_policy_sha256`
  are present in the run manifest, as
  [`../../run-contract.md`](../../run-contract.md#2-run-identity-and-the-run-manifest)
  requires.
- `Tolerance` obeys its `exact`, `absolute`, and `relative` field rules.
- A change to a CAD graph entity type, attribute field, measurement type, enum
  value, or measurement value field is a `graph_schema_version` change. Readers
  reject an unknown version.

## Relation identity

- `relation_id` is the UUIDv5 of
  `(program_id, relation_type, from_node_id, to_node_id)` as defined in
  [Graph ID derivation](#graph-id-derivation).

In P1, the graph includes a `cadquery_selector_result` CAD graph entity for each
`CadQuerySelectorResult`. `selected_by` relations link a CAD graph entity to its
CadQuery selector result; `selected_from` links the CadQuery selector result to
its state. The CadQuery selector result carries a count measurement equal to the
number of `selected_by` edges. A P0 graph carries no CadQuery selector result
entity, so its P0 completeness report expects none (`DS-REQ-40`).

## Graph artifact hash

`graph_artifact_sha256` is the SHA-256 of a typed byte stream over one program's
three tables. The scheme is `cadqa-graph-artifact-hash-v1`
(`DS-ADR-27`), and the completeness report records it in
`graph_artifact_hash_scheme`. A scheme value is never inferred from the hash: a
reader either knows the recorded scheme or cannot compare the hash.

The stream is, in order:

1. the scheme value;
2. `nodes`, its row count, and each CAD graph entity;
3. `relations`, the relation row count, and each relation;
4. `measurements`, the measurement row count, and each measurement.

The scheme value and the three table names are strings. A row count is an
unsigned 64-bit big-endian integer. A row is its fields in declaration order,
and the encoding of each value is:

| Value | Bytes |
|---|---|
| signed or unsigned integer | 8 bytes, big-endian; a signed value is two's complement |
| boolean | 1 byte, `0` or `1` |
| `float64` | the IEEE-754 bits, 8 bytes big-endian |
| string and closed enum | 4-byte big-endian byte length, then the UTF-8 bytes |
| `uuid.UUID` | its 16 bytes |
| optional field | 1 presence byte, then the field value when present |
| list | 4-byte element count, then each element |
| struct | its fields in declaration order |
| tagged union | its discriminator string, then every group as an optional field in declaration order; `attributes` is discriminated by the row's `node_type` |

A list has no null form: a nil and an empty list both encode element count zero.
The digest therefore reproduces from the persisted rows, where an absent
optional list reads back as an empty list. A `float64` is hashed as its stored
bits, never as decimal text.

The hash order is the builder's order, not the part's storage order
([Row order](#row-order) is a storage property):

- `nodes.parquet` rows by CAD graph entity type, then `local_id`;
- `relations.parquet` rows by CAD graph relation type, then the `from_node_id`
  bytes, then the `to_node_id` bytes;
- `measurements.parquet` rows by `measurement_type`, then the
  `subject_node_id` bytes, then the `measurement_id` bytes.

A reader that recomputes the digest sorts each program's rows into that order
first. Every row field, including `program_id` and `graph_schema_version`, is
part of the stream.

## Behavior

The deterministic node, relation, and measurement mapping is in
[`graph-construction.md`](graph-construction.md).

- Join operations to Shape snapshots by `operation_id`.
- Create CAD graph entities for each shape snapshot and relation records for
  operation order, containment, adjacency, provenance, and measurements.
- Map `selected_entity_ids` to CAD graph entities in the same shape snapshot
  (P1; a P0 graph carries no CadQuery selector result rows).
- Attach CAD graph evidence at the same time as each measurement: derived or
  measured, the rule, and references.
- Compute CAD feature solid state effect deltas from before/after shape
  snapshots.
- Skip failure tombstones; tasks that need the failed output are rejected.
- Reject ambiguous topology rather than guessing.

## Resolved questions

- **Q2.** *Resolved 2026-10-21.* Option C. Store a CadQuery selector-result
  entity plus `selected_by` membership edges. The result entity carries the set
  identity, its `selected_from` solid state, and its count; the edges carry
  membership for graph traversal. Both come from one extraction, and the graph
  builder enforces one invariant: the result count equals the number of its
  membership edges.

- **Q3.** *Resolved 2026-10-21.* Option C. Derive a measurement only when the
  program text fixes it and no later operation can change it: literals,
  operation counts, and similar syntax facts. Measure geometry and topology from
  CadQuery execution, including selector membership. CAD graph evidence records
  whether a measurement was derived or measured, the exact rule, and the
  references.

- **CAD topology identity.** *Resolved 2026-10-21.* CAD topology entities use
  the stable geometric `entity_id` from `02b`. Kernel handles are not persisted.

- **CadQuery selector mapping.** *Resolved 2026-10-21.* A selected entity ID
  that cannot be mapped to a CAD graph entity rejects the graph. The CadQuery
  selector count invariant must hold; do not drop a partial selector result.

- **Graph ID type.** *Resolved 2026-10-22.* Graph-local IDs use deterministic
  UUIDv5 stored as native Parquet UUID values. `node_id`, `relation_id`, and
  `measurement_id` are 16-byte fixed-width keys for joins; `program_id` and the
  `02a`/`02b` IDs stay strings. Random UUIDv4 is rejected because it would break
  deterministic reruns, cache hits, and duplicate detection.

- **Measurement value and type catalog.** *Resolved 2026-10-22.* Measurement
  values are a tagged union of scalar, integer, boolean, point, bounding box,
  bounding-box change, topology delta, and workplane frame. Measurement types
  are the closed catalog above. Tolerances are a run-level `TolerancePolicy`
  stored once in the run manifest, with per-measurement overrides. CAD graph
  evidence references are a tagged union of CAD graph entity, measurement,
  operation, program line, and runtime extraction artifact. Answer-scoring
  tolerance remains separate.

- **Extraction input contract.** *Resolved 2026-10-22.* `02c` consumes the
  complete `CadQueryAstExtractionResult` and `CadQueryRuntimeExtractionResult`
  from [`README.md`](README.md). The AST and runtime algorithms, canonical
  ordering, and cross-boundary validation are owned by that contract. P0/P1
  CadQuery selectors are limited to face, edge, and vertex membership.

- **Typed graph attributes and table scope.** *Resolved 2026-10-22.* Option A.
  Keep the three-table layout. Store all graph entities in `nodes.parquet`, with
  a closed `node_type` discriminator and a tagged `NodeAttributes` union whose
  one non-null group matches the discriminator. Define `local_id`, scope
  columns, and one typed attribute struct for every entity category in
  `graph-content.md`. Attributes carry identity, classification, and scope;
  geometry values remain in `measurements.parquet` with CAD graph evidence. This
  makes the schema typed, keeps one entity identity per row, and prevents an
  untyped property bag.
