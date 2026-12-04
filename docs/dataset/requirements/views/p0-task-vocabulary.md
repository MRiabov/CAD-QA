# P0 task vocabulary matrix

**Status:** derived view, 2026-11-29. Closes `MC-95`. It enumerates every P0
value of the five task dimensions in
[`task-structure.md`](../task-structure.md) section 2 and task reasoning step
counts 1–5, and names the P0 task vocabulary evidence for each value toward the
first release.
`Feature` and `Provenance` moved to P1 on 2026-11-29
([`DS-REQ-43`](../decisions.md#ds-req-43--feature-identity-and-the-provenance-clue-are-p1)).

This view owns no rule. [`task-structure.md`](../task-structure.md) defines each
value and its priority,
[`DS-REQ-42`](../decisions.md#ds-req-42--every-p0-task-vocabulary-value-has-evidence)
owns the rule that every value has evidence, and the two deferrals, and
[`capability-coverage.md`](capability-coverage.md) owns which answer meaning a
category can carry. If this view disagrees with a requirement, the requirement
is right.

## How to read a row

- **Value** — one P0 value of one dimension, as the requirement marks it.
- **P0 task vocabulary evidence** — a verified
  [task-construction oracle](../../implementation/pipeline/testing/oracles/task-construction/README.md),
  the constructed golden record at `P0-W6a` for the one cell whose expected
  artifact exists only after construction, or a recorded deferral that names the
  release adding that vocabulary value. The evidence shows that the
  vocabulary value is constructible, and it is what the `P0-W4b` pass condition
  counts.
- **Work item** — no P0 task vocabulary evidence yet. A work item is not a scope
  decision: the vocabulary value stays in P0 and `P0-W4b` fails until a record
  lands.

A record covers one task cell, so it carries its target category, its clue types
and clue reduction forms, its answer meaning, its answer format, and its task
reasoning step count. One record therefore carries several rows below. The
matrix is not a Cartesian product, and no row asks for a combination that
`task-structure.md` forbids (see [Structural limits](#structural-limits)).

A golden record is not P0 task vocabulary evidence, with the one exception
`DS-REQ-42` records: a constructed golden record carries a cell whose expected
artifact exists only after construction. The multiple-choice pool is that
artifact, so `Identity` and `Multiple choice` are carried by the constructed
golden record at `P0-W6a`. For every other row a golden record still pins only
what the constructor did, so accepting one would return the task vocabulary to
the observational support table, which is the defect `DS-REQ-42` removes.

## Answer meanings — 10 in P0

| Answer meaning | P0 task vocabulary evidence | Status |
|---|---|---|
| Identity | the constructed golden record at [`P0-W6a`](../../../../plans/nov/21/dataset-implementation-plan.md#p0-w6a--04-full-projection-prompts-and-choices) | Deferred to construction: identity's only native format is multiple choice, so its answer is the constructed pool. The `box-identity-top-face` oracle is rejected and is not P0 task vocabulary evidence; it answers with `max_z`, the `position` value of its own clue, not an entity candidate, and an identity answer must be a choice label (`DS-REQ-44`). |
| Volume | [`box-volume`](../../implementation/pipeline/testing/oracles/task-construction/box-volume.json) | Covered by the verified `box-volume` record; the `box-with-hole-region-volume` record is rejected because its removed volume is computable from the program text (shortcut resistance), so the region cell is a gap. |
| Area | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json), [`box-with-hole-hole-floor-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-hole-floor-area.json), [`box-with-hole-face-area-earlier-clue`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-face-area-earlier-clue.json) | Covered by the top-face, hole-floor, and earlier-clue records; the `box-with-hole-profile-area` record is rejected because its answer is a 2D sketch area computable from the program text (shortcut resistance). <!-- dont-say: allow --> |
| Length | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json) | Covered by the verified three-step record, after the 2026-12-01 seam-filter rewrite changed its narrowing counts and the 2026-12-01 condition-count measure changed its step count. |
| Distance | [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json) | Covered by a verified record. |
| Angle | [`box-chamfer-slant-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-chamfer-slant-angle.json) | Covered by a verified record. It replaces `box-top-front-angle`, which the top-face/hole-floor angle made non-unique. |
| Count | [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json) | Covered by a verified record. |
| Membership | [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-membership-outside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-outside.json) | Covered, both labels. The outside record is verified. The inside record is stale after `DS-REQ-55` moved its point from the state centroid to the inside probe next to a face; its gold query passes and owner re-verification is pending. |
| Position | [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json), [`box-vertex-position`](../../implementation/pipeline/testing/oracles/task-construction/box-vertex-position.json) | Covered; the face-centroid and vertex records are verified. The `stacked-vertex-position-step-8` record now measures eight reasoning steps and is P1 tail evidence, not a P0 row. |
| Extent | [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json) | Covered by a verified record. |
| Material change | [`box-with-hole-material-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-material-change.json) | Deferred to P2 (`DS-REQ-54`); the verified record stays review history. P1 reads the material magnitude through a feature or region volume. |
| Topology change | [`box-with-hole-topology-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-topology-change.json) | Deferred to P2 (`DS-REQ-54`); the verified record stays review history. The topology delta is the P2 operation reading. |

Every non-rejected P0 record is `verified`. Four records are rejected review
history: `box-identity-top-face` (the answer is an internal position value, not
a choice label, `DS-REQ-44`), `box-with-hole-edge-length-earlier-clue` (an
ordering predicate is P1 aggregation, not a P0 comparison), and
`box-with-hole-profile-area` and `box-with-hole-region-volume` (program-text
shortcuts). A rejected record is not P0 task vocabulary evidence; its row is
uncovered until a replacement lands. A stale record is re-derived and
re-verified, not reused.

## Answer formats — 6 in P0

| Answer format | P0 task vocabulary evidence | Status |
|---|---|---|
| Multiple choice | the constructed golden record at [`P0-W6a`](../../../../plans/nov/21/dataset-implementation-plan.md#p0-w6a--04-full-projection-prompts-and-choices) | Deferred to construction: the lettered pool is a `03b` output, so no pre-construction oracle can carry this row. The `box-identity-top-face` oracle is rejected and is not P0 task vocabulary evidence. |
| Number | the Volume, Area, Length, Distance, and Angle records | Covered |
| Integer | [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json) | Covered |
| Yes or no | [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-membership-outside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-outside.json) | Covered, both labels |
| 3D coordinate | [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json) | Covered |
| Bounding box | [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json) | Covered |

## Clue types — 3 in P0

| Clue type | P0 task vocabulary evidence | Status |
|---|---|---|
| Property | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json), [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json), [`box-vertex-position`](../../implementation/pipeline/testing/oracles/task-construction/box-vertex-position.json), [`box-chamfer-slant-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-chamfer-slant-angle.json) | Covered: a measured range, a categorical feature, a centroid threshold, and a direction measured as an angle |
| Relation | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json), [`box-bottom-face-area-by-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-bottom-face-area-by-angle.json), [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json) | Covered: a named relation and a measured angle |
| Comparison | [`box-with-hole-hole-floor-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-hole-floor-area.json) | Covered by the verified hole-floor record: a comparison against a filtered set. |

`Provenance` is P1
([`DS-REQ-43`](../decisions.md#ds-req-43--feature-identity-and-the-provenance-clue-are-p1)).
The graph carries a creating operation only on a feature, and a fair feature
question needs a feature measurement and an aggregation, so all three values
move together.

## Clue reduction forms — 2 in P0

| Clue reduction form | P0 task vocabulary evidence | Status |
|---|---|---|
| `filtered` | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json), [`box-bottom-face-area-by-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-bottom-face-area-by-angle.json), [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json), [`box-chamfer-slant-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-chamfer-slant-angle.json), [`box-with-hole-hole-floor-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-hole-floor-area.json) | Covered |
| `selected_in_earlier_clue` | [`box-with-hole-face-area-earlier-clue`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-face-area-earlier-clue.json) | Covered by the verified four-step face-area record whose relation clue reads the set the first clue left. The rejected `box-with-hole-edge-length-earlier-clue` comparison chain is review history and not P0 task vocabulary evidence; its "second largest" reading is P1 aggregation, not a P0 replacement. |

## Target categories — 7 in P0

| Category | P0 task vocabulary evidence | Status |
|---|---|---|
| Operation | [`box-with-hole-material-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-material-change.json), [`box-with-hole-topology-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-topology-change.json) | Covered |
| Solid state | [`box-volume`](../../implementation/pipeline/testing/oracles/task-construction/box-volume.json), [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json), [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json) | Covered |
| Face | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json), [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json), [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json), [`box-chamfer-slant-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-chamfer-slant-angle.json), [`box-with-hole-hole-floor-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-hole-floor-area.json), [`box-with-hole-face-area-earlier-clue`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-face-area-earlier-clue.json) | Covered |
| Edge | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json) | Covered |
| Vertex | [`box-vertex-position`](../../implementation/pipeline/testing/oracles/task-construction/box-vertex-position.json) | Covered by the verified record at step count 4. The `stacked-vertex-position-step-8` record is P1 tail evidence. |
| CadQuery profile | [`box-with-hole-profile-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-profile-area.json) | Uncovered: the record is rejected because its answer is a 2D sketch area computable from the program text (shortcut resistance). The profile's only answer meaning is that area, so the cell needs a shape-derived profile reading before a record can land (`DS-REQ-49`). <!-- dont-say: allow --> |
| Region | [`box-with-hole-region-volume`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-region-volume.json) | Uncovered: the record is rejected because its removed volume, `pi * 2^2 * 2`, is computable from the program text without the built shape (shortcut resistance), so no accepted region record remains. The target is the removed material and the question names it ([`capability-coverage.md`](capability-coverage.md#p0-categories), `DS-REQ-47`). The 2026-11-30 audit measured 22 0-clue CAD feature-added region/position rows in `run0002`, built before `DS-REQ-47`: the answer was the first primitive's center of mass. A 0-clue CAD feature-added region target is now rejected as a construction-only shortcut; a shape-derived region task is still a P0 gap, and a clue alone does not rescue a literal volume ([`shortcut-resistance.md`](../shortcut-resistance.md#gold-task-review)). |

A seam edge or a pure seam endpoint of a periodic surface is not a task target
or a reference, so an edge or vertex prompt states the seam rule
(`task-structure.md` §2.1, `graph-content.md` §2.3). Every other B-rep edge and
vertex is a candidate; a vertex where a fillet joins the solid, or where the
seam meets an edge outside the seam's face, stays a candidate.

### Deferred to P1

The P1 values and their evidence are in the
[P1 task vocabulary matrix](p1-task-vocabulary.md).

| Category | Deferral | Why |
|---|---|---|
| Feature | [`DS-REQ-43`](../decisions.md#ds-req-43--feature-identity-and-the-provenance-clue-are-p1) | A feature carries identity, and a fair identity answer needs a feature measurement and an aggregation, which is P1. The one record that carried it asked which feature a program line created and had no shape-dependent step, so the owner rejected it. |
| CadQuery workplane | [`DS-REQ-42`](../decisions.md#ds-req-42--every-p0-task-vocabulary-value-has-evidence) | Every fair P0 question about a frame reads the frame the program declares rather than the built shape, so the task would count against the shape-required target `R-4`. The P1 form is a face-derived workplane, whose frame is measured from the built face; the program-stated frame is rejected (`DS-REQ-49`). |
| Scalar value | [`DS-REQ-42`](../decisions.md#ds-req-42--every-p0-task-vocabulary-value-has-evidence) | `task-structure.md` already records that no P0 task uses it: P0 records the entity as the target, and a scalar target is a second category of task target. Its P0 mark was a leftover. |

## Task reasoning step counts — 1–5 in P0

| Step count | P0 task vocabulary evidence | Status |
|---|---|---|
| 1 | [`box-volume`](../../implementation/pipeline/testing/oracles/task-construction/box-volume.json), [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json), [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-membership-outside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-outside.json), [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json), [`box-with-hole-material-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-material-change.json), [`box-with-hole-topology-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-topology-change.json) | Covered <!-- dont-say: allow --> |
| 2 | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json), [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json) | Covered: one property clue and one answer step. |
| 3 | [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json), [`box-bottom-face-area-by-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-bottom-face-area-by-angle.json), [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json) | Covered: one clue step, one reference condition step, and one answer step. |
| 4 | [`box-vertex-position`](../../implementation/pipeline/testing/oracles/task-construction/box-vertex-position.json), [`box-with-hole-hole-floor-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-hole-floor-area.json), [`box-with-hole-face-area-earlier-clue`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-face-area-earlier-clue.json) | Covered; the vertex, hole-floor, and earlier-clue face records are verified. |
| 5 | [`box-chamfer-slant-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-chamfer-slant-angle.json) | Covered by the verified record: two clue steps, two reference condition steps, and one answer step. |

Steps 6–10 are P1 and gated by the dataset PRD section 6.1, so they have no row
here. The `stacked-vertex-position-step-8` record measures eight steps under the
condition-count measure and is P1 tail evidence.

## Structural limits

These limits say which combinations the requirement forbids, so no row asks for
one. They are requirements, not this view's rules.

- A property clue is about the target alone, so it carries no clue reduction
  form (`task-structure.md` section 2.2).
- A comparison clue compares with a filtered reference set, so it cannot carry
  `selected_in_earlier_clue`: the set an earlier clue left makes the comparison
  the ordering predicate "not the extreme" (P1 aggregation) (`task-structure.md`
  section 2.2).
- `selected_in_earlier_clue` needs an earlier task clue, so it cannot appear at
  task reasoning step count 1.
- `aggregated` is P1 and `cross_state` is P2, so neither is a P0 row.
- An answer meaning reaches only the categories listed in
  [`capability-coverage.md`](capability-coverage.md#p0-answer-meanings). A
  region is a target or a reference (the prompt names it added or removed
  material, `DS-REQ-47`), a feature carries identity (P1), and a CadQuery
  profile carries Area and identity.
- A pair answer, `Distance` or an `Angle` between two entities, reads the
  reference set a clue bound, so it cannot appear in a task with no reference
  clue (`task-structure.md` section 2.2).
- A categorical property clue applies only to a face, so no other category
  carries one.

## The `P0-W4b` pass condition

[`P0-W4b`](../../../../plans/nov/21/dataset-implementation-plan.md#p0-w4b--full-p0-task-vocabulary-multiple-choice-and-yield-03b-m3)
passes the vocabulary half when every row above has its P0 task vocabulary
evidence: a verified task-construction oracle, the constructed golden record at
`P0-W6a` for the pool cell, or the recorded deferral. An uncovered row is a
missing P0 capability, not a release `known_miss`, and no support-table row
closes it.

This is enforced by the `P0-W4b` pass condition, not by a runtime release check:
`05` reads the release tables and the support table, not test data, so it cannot
read an oracle. The matrix is reviewed before the milestone is called complete,
and a row that loses its P0 task vocabulary evidence reopens the milestone.

A new P0 value, or a new value inside the P0 scope of an existing dimension,
adds a row here in the same change that adds it to `task-structure.md`. A value
moved out of P0 changes its row to a deferral and records why.
