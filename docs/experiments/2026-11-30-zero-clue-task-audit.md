# Zero-clue task audit: shortcuts and unnamed targets

Date: 2026-11-30 · Status: completed for release `run0002` (6,803 rows). The
audit covers every 0-clue task in that release; it does not change the
release. **Resolved 2026-12-01:** `task-structure.md` Q9 withdrew the
target-condition rule, so the missing condition is no longer a defect; the
prompt now names the final-state scope and a solid-state target says `the final
solid state`, and a 0-clue CAD feature-added region target is rejected. The
measurements below are unchanged.

**Superseded in part.** `DS-REQ-47` landed later on 2026-11-30 and closed
`MC-113`: a region target is `the target added material` or `the target removed
material`, a region reference names the material an operation adds or removes,
and a region candidate must lie on the final state's chain. `run0002` predates
that decision, so the region rows below describe the old wording. What the
decision does not fix is the missing condition in a 0-clue question
(`unimplemented-fixes.md` UF-1) or the construction-only answer (the P1 floor).

## Purpose

The 0-clue CadQuery profile/area task was rejected on 2026-11-30 because its
answer is a 2D sketch property and the target is named only as "the target
CadQuery profile". This audit asks whether the other 0-clue tasks have the same
two defects:

1. **Shortcut.** The answer does not depend on the built 3D shape; it can be
   read from the program text.
2. **Unnamed target.** The question names the target only by its category, and
   the category does not resolve to one entity without a condition.

It also applies the P1 shortcut-resistance floor as a lens. P0 does not run that
quality gate
([`shortcut-resistance.md`](../dataset/requirements/shortcut-resistance.md)), so
a `fail` below is evidence for a decision, not a P0 release gate result.

## Setup

- Release:
  `runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002/release/current/release.parquet`.
- Graph:
  `runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002/02c-build-cad-graph/parts/*/nodes.parquet`.
- Selection: rows with `clue_types = []`.
- Target state: the solid state with the largest operation order in the
  program; a face, edge, or vertex candidate is in that state when its
  `state_id` equals that state's `state_id`.
- The method is a read-only pass over the two Parquet tables; no pipeline stage
  was run.

## Results

`run0002` has 1,192 0-clue rows:

| Target | Answer | Rows | Answer depends on the built state? | Target named by a condition? |
|---|---|---:|---|---|
| CadQuery profile | Area | 140 | no: 2D sketch area | no: "the target CadQuery profile" |
| Solid state | Count | 1,028 | yes: stored face count | no: "the target solid state" |
| Region | Position | 22 | no: first CadQuery workplane origin | no: "the target region" |
| Face | Area | 1 | yes: torus area | no: "the target face" |
| Edge | Position | 1 | yes: edge midpoint | no: "the target edge" |

The 140 CadQuery profile rows are removed by the 2026-11-30 rejection on the
next run. The remaining 1,052 rows are audited below.

### Region/position: the same shortcut class as CadQuery profile

All 22 region rows are 0-clue and ask for "the target region". Every one targets
`op:000001:region` with `region_sign: added`: the first primitive's added
material. That CAD graph entity has `state_id = null`, so it is
construction-only and not an entity of the final state (`DS-REQ-08`).

- Twenty-one gold answers are exactly `(0, 0, 0)`.
- The twenty-second is `(0, 0, -1)`, the first CadQuery workplane's origin in
  `Workplane("XY", origin=(0, 0, -1))`.
- In every case the first operation is a `box` or `cylinder` at that origin.

The answer is the first CadQuery workplane origin, readable from the program
text without building the shape. This is the same construction-only shortcut as
the rejected CadQuery profile task. It is independent of the naming gap:
`DS-REQ-47` now names the material, but the answer still does not depend on the
built shape, and a 0-clue question still carries no condition until `UF-1`
lands.

The P1 floor also fails it: the added region's chain is the first operation,
the count is one, and there is no topology change.

### Solid state/count: a naming gap at scale, not a shortcut

All 1,028 rows ask for the number of faces and render "the target solid
state". The programs have between 2 and 76 solid-state nodes; the final state is
the only in-scope one. The prompt does not say "final", so the reader has to
infer which state "the target" means.

The answer itself is a stored `face_count` on the final state, so it depends on
the built shape. Applying the P1 floor:

- 1,024 rows come from a chain with a topology change (cut, hole, union,
  fillet, or chamfer) or at least three solid-state-producing operations, so
  the floor passes them.
- Four rows are a construction-only chain with no topology change: gold `6` and
  `5` come from two extrudes, and `3` and `8` come from an extrude plus a loft.
  The floor fails these four as closed-form counts.

The class is therefore mostly valid but misnamed. No broad rejection is
recommended; the naming gap is tracked as `UF-2` and Q9.

### Face/area and edge/position: one row each

- **Face/area** (`cadqatask:5d0ef372…`): `moveTo(92, 0)`, `circle(8)`,
  `revolve(360)`. The final state has one torus face, area `2.906e+04`. The
  target is unique, but the question names it only as "the target face". The
  chain is one operation, so the P1 floor fails it as a closed-form area. It is
  both unnamed and a shortcut.
- **Edge/position** (`cadqatask:293b1502…`): a 33-state sphere-union program.
  The target edge is in the final state and the question asks for its midpoint,
  `(63.661977237, 0, 0)`. The graph reports one edge in that state, so the
  target is unique in the answer candidate set, but it is named only as "the
  target edge". The chain is deep and topology-changing, so the P1 floor passes
  it. The graph also reports one face in that final state for a union of a
  sphere with a holed sphere; that count is suspicious and should be checked
  against `02b`/`02c` separately.

## Interpretation

- The singular dataset-breaking class is **region/position**: 22 rows, all
  construction-only, 22 of 22 answers equal to the first CadQuery workplane
  origin. It is the same defect as the rejected CadQuery profile task. Its
  naming half is fixed by `DS-REQ-47`; the remaining fixes are the missing
  condition (`UF-1`) and, at the P1 gate, the construction-only answer.
- The 1,028 solid-state count rows are not a shortcut class, but they are
  misnamed at scale. The fix is the `the final solid state` wording, not a
  rejection.
- The face/area singleton is a P1-floor shortcut and is unnamed. The
  edge/position singleton is unnamed but not a shortcut.
- The 0-clue profile rejection takes 140 rows out of the next release;
  rejecting 0-clue region targets would remove 22; rejecting the face singleton
  would remove 1. The solid-state rows stay.

## Recommended actions

1. Keep `DS-REQ-47`'s naming and implement `UF-1`, so a 0-clue region question
   carries its condition. If the owner wants that class out of the P0 release
   first, reject a 0-clue region target the way the 0-clue CadQuery profile
   target is rejected; the audit's evidence supports the rejection for the
   first primitive's added material, not for removed material.
2. Decide Q9. If the condition rule stays, implement `UF-1` and name or reject
   the face/edge singletons. If it is withdrawn, record the target shell as the
   contract and keep the 1,028 count rows as they are.
3. Fix `UF-2` independently if Q9 keeps the final-state wording.
4. Check the edge program's final-state face and edge counts in `02b`/`02c`;
   one face for a union of a sphere with a holed sphere is not plausible.

## Evidence

- Release:
  `runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002/release/current/release.parquet`
- Graph:
  `runs/manual_verification/p0-dev-pass-2026-11-30/runs/run0002/02c-build-cad-graph/parts/`
- Related contracts: `task-structure.md` §2.1 and Q9,
  `views/reference-forms.md` §The task target,
  `views/shortcut-resistance.md`, `DS-REQ-47`, and `unimplemented-fixes.md`
  UF-1–UF-2.
