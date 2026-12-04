# Capability coverage

**Status:** derived view, 2026-11-25. What each P0 graph capability can be asked
about, and which capabilities no P0 task reads yet. Every rule comes from
[`graph-content.md`](../graph-content.md) sections 2–4,
[`task-structure.md`](../task-structure.md) section 2.4,
[`prompt-content.md`](../prompt-content.md) section 4, and the two phrase views.
This view owns no rule: if it disagrees with a requirement, the requirement is
right, and an empty "read by" cell is a gap to settle in the requirement, not a
permission to skip the capability.

## How to read a row

A capability is read three ways:

- **answer** — an answer meaning reads it
  ([`task-structure.md`](../task-structure.md#241-answer-meaning-and-the-graph));
- **clue** — a clue string names or compares it
  ([`clue-list.md`](clue-list.md));
- **reference** — a phrase names the category
  ([`reference-forms.md`](reference-forms.md)).

A measurement with a `label.metric` row is also readable by the property and
comparison clues on a target of its subject: "The target face has an area
greater than 10". The table below names the answer meaning, which is the reader
the requirement fixes.

A capability with no reader is still required. The extraction contract declares
it as a
[`MustExtractCapability`](../../implementation/pipeline/extraction/validation.md#the-must-extract-capability-set)
cell, and `extraction_capability_coverage` fails the release when no accepted
graph carries it. This view is the other half: whether a task can reach it once
the graph has it.

## P0 answer meanings

| Answer meaning | Reads | Categories |
|---|---|---|
| Identity | The task target binding. | every target category |
| Volume | `volume` | solid state, region, feature (its material-change region, P1) |
| Area | `area` | face; a CadQuery profile's area is a program-construction shortcut and has no accepted task reading (`DS-REQ-49`). Region area is stored but has no accepted task reading (`DS-REQ-51`). |
| Length | `length` | edge |
| Distance | `distance`, or the derived distance predicate | the bound target and the nearest member of a clue's reference set |
| Angle | the derived `angle` predicate | two faces, two straight edges, a face and a directed axis |
| Count | `face_count`, `edge_count`, `vertex_count` | solid state, face |
| Membership | `is_inside` with a point or point probe | solid state |
| Position | `centroid` | face, edge, vertex, region, solid state |
| Extent | `bounding_box` | solid state |

`Material change`, `Topology change`, and a signed operation `Area change` are
P2 on an `operation` target (`DS-REQ-54`, `DS-REQ-51`). P1 reads the added or
removed material magnitude through a feature or region volume.

## P0 measurements by subject

| Subject | Measurement | Answer meaning |
|---|---|---|
| solid state | `volume` | Volume |
| solid state | `bounding_box` | Extent |
| solid state | `centroid` | Position: the center of mass |
| solid state | `face_count`, `edge_count`, `vertex_count` | Count |
| face | `area` | Area |
| face | `centroid` | Position: the area centroid, and the comparison clue on a centroid coordinate |
| face | `edge_count`, `vertex_count` | Count |
| edge | `length` | Length |
| edge | `centroid` | Position: the length centroid of an open edge, which is the midpoint of a straight edge; a closed edge is not a Position candidate (`DS-REQ-56`) |
| vertex | `centroid` | Position: the vertex point |
| CadQuery profile | `area` | Area, construction-only: no accepted task reading (`DS-REQ-49`) |
| region | `volume` | Volume; target or reference condition |
| region | `area` | Stored; no accepted task reading (`DS-REQ-51`) |
| region | `centroid` | Position: the center of mass; target or reference condition |
| point probe | `probe_point` | Membership: the point literal |
| point probe | `distance_to_face_surface` | none: the clear-case margin evidence |
| pair | `distance` | Distance |

The operation `volume_change`, `topology_change`, and a future `area_change` are
P2 (`DS-REQ-54`; `DS-REQ-51` names the area change as a candidate).

Two P0 rows in the requirement's measurement table are reads, not stored
measurements: a planar face's `outward_normal` is a face attribute, and a
`centroid` coordinate is a component of the stored `centroid` point. They appear
as clue and answer vocabulary but not as completeness rows or coverage cells
(`MC-93`).

`angle` is a derived predicate, not a measurement: it reads the face
`outward_normal`, the vertex `centroid` rows of a straight edge, and the named
axis (`DS-REQ-39`). Its P0 forms are two faces, two straight edges, and a face
and a directed axis; the curved-edge form is P1.

`distance` is stored only for the measured residue: a pair with a face or a
curved edge. A vertex–vertex, vertex–straight-edge, or
straight-edge–straight-edge distance is a derived predicate (`DS-REQ-41`).

P1 rows are not listed: `selected_count`, `workplane_frame`,
`bounding_box_change`, and `perimeter`.

`centroid` is the measure-weighted center; for a solid state or region the
volume centroid is the center of mass under uniform density. The center of the
bounding box is the midpoint of `bounding_box`, an exact derivation and a
different point; no answer meaning reads it, so a prompt that asks for a center
names which one. A closed edge's centroid is stored and an identity option can
print it, but it is not a Position reading because the kernel can split the
closed curve at its arbitrary closure point (`DS-REQ-56`). `distance` on a pair
is the shortest distance between the two entities' geometry, at their closest
points, not the distance between their
centroids. It is derived for two vertices or two straight edges and measured by
the kernel for a pair with a face or a curved edge (`DS-REQ-41`).

## P0 relations

| Relation | Read by |
|---|---|
| `before`, `after` | reference form: the `<method>` operation that appears last in the program |
| `creates` (operation to feature, operation to solid state) | provenance clue: created by the operation |
| `uses` (feature to CadQuery profile) | provenance clue: uses the CadQuery profile |
| `uses` (feature to CadQuery workplane) | no reader: a CadQuery workplane is not a clue discriminator |
| `derived_from` (CadQuery profile to CadQuery workplane) | no P0 reader; a face-derived workplane frame is the P1 reader, and the program-stated frame is rejected (`DS-REQ-49`) |
| `has_face` | no clue: the target category and the count read the state |
| `has_edge`, `has_vertex` | containment clue |
| `adjacent_to` | relation clue: is adjacent to |
| `has_point_probe` | no clue: it supplies the membership point |
| `adds_material`, `removes_material` | read by `Volume` on the feature's material-change region (P1); Material change reads the operation's volume change (P2, `DS-REQ-54`) |
| `part_of` | no reader |

## P0 categories

| Category | Target | Reference phrase | Reached by a clue |
|---|---|---|---|
| Face | yes | yes | yes |
| Edge | yes | yes | yes |
| Vertex | yes | none | yes, by containment or its own centroid |
| Solid state | yes | `the final solid state` | no: the final state is the target |
| Operation | P2 (`DS-REQ-54`) | yes | yes, by its effects only |
| CadQuery profile | yes | yes, except `other` | no accepted reader: the CadQuery profile area is a program-construction shortcut; gap (`DS-REQ-49`) |
| CadQuery workplane | P1 (`DS-REQ-42`) | none | yes, through the clues on the face it is derived from; the frame is measured from the built face (`DS-REQ-49`) |
| Region | yes | yes, added or removed material | yes, by a property clue on the target |
| Feature | yes | none | yes, by provenance or aggregation (P1) |
| CadQuery program | no | none | no |
| Point probe | no: it supplies the membership point | none | no |

The region row's "reached by a property clue" is the only P0 form for added
material: `03b` rejects a 0-clue CAD feature-added region target as a
construction-only shortcut. `run0002` has 22 such rows, and every one is a
construction-only added region (`DS-REQ-47` names them); they do not recur. The
0-clue removed-material volume record is not an added-material target, but it
was rejected on 2026-12-02 because its volume is computable from the program
text; the region cell is a gap until a shape-derived region task exists. A
clue-bearing task is not automatically shape-derived
([`shortcut-resistance.md`](../shortcut-resistance.md#gold-task-review)).

## Gaps recorded here

- A region reference names added or removed material, never the graph noun
  (`DS-REQ-47`). A region target carries a property clue; a vertex is reached by
  containment or by its own centroid. No reference phrase names a feature or the
  operation that created a face or edge. A feature is reached by a provenance or
  aggregation clue, not by a reference phrase.
- Vertex, CadQuery profile, and region are P0; the vertex record is verified,
  and the CadQuery profile and region records are rejected because their answers
  are computable from the program text (shortcut resistance), so both are gaps.
  The CadQuery profile's only answer meaning is its area, which is a
  program-construction shortcut, so the missing capability is a shape-derived
  profile reading (`DS-REQ-49`). The target questions are written, the
  construction is `03b` work, and the
  [P0 task vocabulary matrix](p0-task-vocabulary.md) names each one's record.
  The 2026-11-30 audit
  measured the 22 0-clue CAD feature-added region rows in `run0002`; `03b` now
  rejects a 0-clue CAD feature-added region target as a construction-only
  shortcut, so an CAD feature-added region target carries a clue. A feature
  target is P1
  ([`DS-REQ-43`](../decisions.md#ds-req-43--feature-identity-and-the-provenance-clue-are-p1)).
  A CadQuery workplane is P1 (`DS-REQ-42`); its accepted reader is a
  face-derived workplane frame, and the program-stated frame is rejected
  (`DS-REQ-49`). A gold record for that form is missing.
- `distance_to_face_surface` is evidence, not an answer: membership reads its
  point, not its distance.
- `distance` on a pair is the closest-point distance, over the endpoint kinds
  `graph-content.md` section 4.1 declares; `02b` captures the dense residue (a
  pair with a face or a curved edge) and `02c` copies it (`EX-25`), while the
  vertex/straight-edge subset is derived in `03b` (`DS-REQ-41`). A distance
  answer reads the reference set of a task clue, so a task with no clue that
  names a reference cannot ask for one (`task-structure.md` section 2.2).
- `derived_from`, `part_of`, `adds_material`, `removes_material`, and the
  CadQuery workplane `uses` have no clue. Material change reads the operation's
  volume change and is P2 (`DS-REQ-54`), so the region relations stay graph
  facts for now.
