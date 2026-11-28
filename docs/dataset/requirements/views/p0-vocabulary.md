# P0 vocabulary matrix

**Status:** derived view, 2026-11-28. Closes `MC-95`. It enumerates every P0
value of the five task dimensions in
[`task-structure.md`](../task-structure.md) section 2 and task reasoning step
counts 1–5, and names the carrier of each value toward the first release.

This view owns no rule. [`task-structure.md`](../task-structure.md) defines each
value and its priority,
[`DS-REQ-42`](../decisions.md#ds-req-42--every-p0-vocabulary-value-has-a-carrier)
owns the carrier rule and the two deferrals, and
[`capability-coverage.md`](capability-coverage.md) owns which answer meaning a
category can carry. If this view disagrees with a requirement, the requirement
is right.

## How to read a row

- **Value** — one P0 value of one dimension, as the requirement marks it.
- **Carrier** — a verified
  [task-construction oracle](../../implementation/pipeline/testing/oracles/task-construction/README.md),
  or a recorded deferral that names the release adding that vocabulary value.
  The carrier is the evidence that the vocabulary value is constructible, and it
  is what the `P0-W4b` pass condition counts.
- **Work item** — no carrier yet. A work item is not a scope decision: the
  vocabulary value stays in P0 and `P0-W4b` fails until a record lands.

A record covers one task cell, so it carries its target category, its clue types
and clue reduction forms, its answer meaning, its answer format, and its task
reasoning step count. One record therefore carries several rows below. The
matrix is not a Cartesian product, and no row asks for a combination that
`task-structure.md` forbids (see [Structural limits](#structural-limits)).

A golden record is not a carrier. It pins what the constructor did, so accepting
one as vocabulary evidence would return the vocabulary to the observational
support table, which is the defect `DS-REQ-42` removes.

## Answer meanings — 12 in P0

| Answer meaning | Carrier | Status |
|---|---|---|
| Identity | — | **Work item.** An identity task answered as a multiple-choice label over a program whose penultimate answer candidate set leaves at least five real candidates. The representation is settled: the pool candidate is an entity answer, the >7 selection and typed distinguishing facts are in `b-answer-semantics.md` (`MC-97`); the record is still missing. |
| Volume | [`box-volume`](../../implementation/pipeline/testing/oracles/task-construction/box-volume.json) | Covered |
| Area | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json) | Covered |
| Length | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json) | Covered |
| Distance | [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json) | Covered |
| Angle | [`box-top-front-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-top-front-angle.json) | Covered |
| Count | [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json) | Covered |
| Membership | [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-membership-outside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-outside.json) | Covered, both labels |
| Position | [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json) | Covered; the target-category work items add the vertex and region parameters |
| Extent | [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json) | Covered |
| Material change | [`box-with-hole-material-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-material-change.json) | Covered |
| Topology change | [`box-with-hole-topology-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-topology-change.json) | Covered |

## Answer formats — 6 in P0

| Answer format | Carrier | Status |
|---|---|---|
| Multiple choice | — | **Work item.** Carried by the identity record in the answer-meaning table; the choices are the penultimate answer candidate set under `MC-15`. |
| Number | the Volume, Area, Length, Distance, Angle, and Material change records | Covered |
| Integer | [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json), [`box-with-hole-topology-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-topology-change.json) | Covered |
| Yes or no | [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-membership-outside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-outside.json) | Covered, both labels |
| 3D coordinate | [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json) | Covered |
| Bounding box | [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json) | Covered |

## Clue types — 4 in P0

| Clue type | Carrier | Status |
|---|---|---|
| Property | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json), [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json), [`box-top-front-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-top-front-angle.json) | Covered: a measured value, a categorical feature, and a direction measured as an angle |
| Relation | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json), [`box-bottom-face-area-by-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-bottom-face-area-by-angle.json), [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json) | Covered: a named relation and a measured angle |
| Comparison | [`box-top-front-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-top-front-angle.json) | Covered |
| Provenance | — | **Work item.** A provenance clue that names the operation creating the target, or the CadQuery profile its feature uses. |

## Clue reduction forms — 2 in P0

| Clue reduction form | Carrier | Status |
|---|---|---|
| `filtered` | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json), [`box-bottom-face-area-by-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-bottom-face-area-by-angle.json), [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json), [`box-top-front-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-top-front-angle.json) | Covered |
| `selected_in_earlier_clue` | — | **Work item.** A clue chain whose second reference reads the set the first clue bound. It cannot appear at step count 1, and its record also carries the step-count rows for 4 and 5. |

## Target categories — 8 in P0

| Category | Carrier | Status |
|---|---|---|
| Operation | [`box-with-hole-material-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-material-change.json), [`box-with-hole-topology-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-topology-change.json) | Covered |
| Solid state | [`box-volume`](../../implementation/pipeline/testing/oracles/task-construction/box-volume.json), [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json), [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json) | Covered |
| Face | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json), [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json), [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json), [`box-top-front-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-top-front-angle.json) | Covered |
| Edge | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json) | Covered |
| Feature | — | **Work item.** A feature target answered as identity, reached by the provenance clue that names the operation creating it. |
| Vertex | — | **Work item.** A vertex target answered as Position (the vertex point), reached by the containment clue or by a measurement clue on its centroid ([`reference-forms.md`](reference-forms.md#an-edge-and-a-vertex)). |
| CadQuery profile | — | **Work item.** A CadQuery profile target answered as Area. |
| Region | — | **Work item.** A region target answered as Volume or Position; no reference phrase names a region, so the question names the target ([`capability-coverage.md`](capability-coverage.md#p0-categories)). |

### Deferred to P1

| Category | Deferral | Why |
|---|---|---|
| CadQuery workplane | [`DS-REQ-42`](../decisions.md#ds-req-42--every-p0-vocabulary-value-has-a-carrier) | Every fair question about a frame reads the frame the program declares rather than the built shape, so the task would count against the shape-required target `R-4`. The answer meanings that could read a frame are P1 or absent. |
| Scalar value | [`DS-REQ-42`](../decisions.md#ds-req-42--every-p0-vocabulary-value-has-a-carrier) | `task-structure.md` already records that no P0 task uses it: P0 records the entity as the target, and a scalar target is a second category of task target. Its P0 mark was a leftover. |

## Task reasoning step counts — 1–5 in P0

| Step count | Carrier | Status |
|---|---|---|
| 1 | [`box-volume`](../../implementation/pipeline/testing/oracles/task-construction/box-volume.json), [`box-face-count`](../../implementation/pipeline/testing/oracles/task-construction/box-face-count.json), [`box-membership-inside`](../../implementation/pipeline/testing/oracles/task-construction/box-membership-inside.json), [`box-extent`](../../implementation/pipeline/testing/oracles/task-construction/box-extent.json), [`box-with-hole-material-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-material-change.json), [`box-with-hole-topology-change`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-topology-change.json) | Covered |
| 2 | [`box-with-hole-top-face-area`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-area.json), [`box-with-hole-top-face-centroid`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json), [`box-top-bottom-distance`](../../implementation/pipeline/testing/oracles/task-construction/box-top-bottom-distance.json) | Covered |
| 3 | [`box-with-hole-edge-length`](../../implementation/pipeline/testing/oracles/task-construction/box-with-hole-edge-length.json), [`box-top-front-angle`](../../implementation/pipeline/testing/oracles/task-construction/box-top-front-angle.json) | Covered |
| 4 | — | **Work item.** Four clue steps need a program whose answer candidate set leaves at least five distinct answers (`task-structure.md` section 2.2). |
| 5 | — | **Work item.** Five clue steps need at least six distinct answers under the same rule. |

Steps 6–10 are P1 and gated by the dataset PRD section 6.1, so they have no row
here.

## Structural limits

These limits say which combinations the requirement forbids, so no row asks for
one. They are requirements, not this view's rules.

- A property clue is about the target alone, so it carries no clue reduction
  form (`task-structure.md` section 2.2).
- `selected_in_earlier_clue` needs an earlier task clue, so it cannot appear at
  task reasoning step count 1.
- `aggregated` is P1 and `cross_state` is P2, so neither is a P0 row.
- An answer meaning reaches only the categories listed in
  [`capability-coverage.md`](capability-coverage.md#p0-answer-meanings). A
  region is a target only, a feature carries identity, and a CadQuery profile
  carries Area and identity.
- A pair answer, `Distance` or an `Angle` between two entities, reads the
  reference set a clue bound, so it cannot appear in a task with no reference
  clue (`task-structure.md` section 2.2).
- A categorical property clue applies only to a face, so no other category
  carries one.

## The `P0-W4b` pass condition

[`P0-W4b`](../../../../plans/nov-21/dataset-implementation-plan.md#p0-w4b--full-p0-vocabulary-multiple-choice-and-yield-03b-m3)
passes the vocabulary half when every row above has its carrier: a verified
task-construction oracle, or the recorded deferral. An uncovered row is a
missing P0 capability, not a release `known_miss`, and no support-table row
closes it.

This is enforced by the `P0-W4b` pass condition, not by a runtime release check:
`05` reads the release tables and the support table, not test data, so it cannot
read an oracle. The matrix is reviewed before the milestone is called complete,
and a row that loses its carrier reopens the milestone.

A new P0 value, or a new value inside the P0 scope of an existing dimension,
adds a row here in the same change that adds it to `task-structure.md`. A value
moved out of P0 changes its row to a deferral and records why.
