# Shortcut resistance view

**Status:** derived view, 2026-11-25; reviewed by the owner 2026-11-25. The
conservative passes and the threshold examples are accepted. The gold-task
review examples were added 2026-12-02. The choice-set property example was added
2026-12-04.

A worked table of what the `03b` shortcut-resistance check accepts and rejects.
Every rule here comes from
[`../shortcut-resistance.md`](../shortcut-resistance.md); the implementation is
the P1 quality gate in
[`../../implementation/pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md`](../../implementation/pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md).

This view owns no rule and no open question. If it disagrees with the
requirements doc, the requirements doc is right. A missing example is a question
for the requirements doc, not a rule to add here.

The check is a **floor**, not a proof. A `pass` means the answer depends on an
operation chain or a topology predicate; it does not mean an LLM model cannot
answer. The Phase 2 baseline measures that.

## How to read a row

| Column | Meaning |
|---|---|
| Chain | The operations that produce or change the measured subject, in program order. |
| Count | The number of distinct operations in the chain. |
| Topology | Whether the chain contains a topology-changing operation, or the subject is a CadQuery selector result over one. |
| Verdict | `pass`, `fail`, `not_applicable`, or `unknown`. |

`dependency_operation_min` is provisionally 3. `unknown` fails closed.

## Examples

| Example | Program (abbreviated) | Answer | Chain | Count | Topology | Verdict | Why |
|---|---|---|---|---|---|---|---|
| Box volume | `box(10, 20, 5)` | volume `1000` | `box` | 1 | no | `fail` | One operation; the literals determine the answer. |
| Box face area | `box(10, 20, 5)`, face facing +z | area `200` | `box` | 1 | no | `fail` | One operation; the face area is a literal product. |
| CadQuery profile area, 0-clue | `circle(2)` | area `12.57` | `circle` | 1 | no | `fail` | The CadQuery profile is a 2D sketch; the area is the literal from the radius. |
| Region center of mass, 0-clue | `box(10, 20, 5)` at the origin | center of mass `(0, 0, 0)` | `box` | 1 | no | `fail` | The added material is the first primitive; its center of mass is the CadQuery workplane origin. |
| Cylinder volume | `cylinder(2, 10)` | volume `125.66` | `cylinder` | 1 | no | `fail` | One primitive; closed form from the arguments. |
| Translated box volume | `box(10, 20, 5).translate((5, 0, 0))` | volume `1000` | `box`, `translate` | 2 | no | `fail` | A move does not change topology; the volume is still literal. |
| Box with a hole, volume | `box(10, 20, 5).faces(">Z").hole(2)` | volume `937.17` | `box`, `hole` | 2 | yes | `pass` | The removed material changes topology, so the floor passes it. The volume is still closed-form; the Phase 2 baseline is the real test. |
| Box with a hole, circular edge length | `box(10, 20, 5).faces(">Z").hole(2)`, circular edge | length `12.57` | `box`, `hole` | 2 | yes | `pass` | Same reason: the hole is a topology change. This is a known false pass of the floor. |
| Boolean chain volume | five stacked cuts and unions | volume | the five operations | 5 | yes | `pass` | The answer depends on the chain and the topology changes. |
| Face count after cuts | `box(...).cut(...).cut(...)`, face count | count | the three operations | 3 | yes | `pass` | A topology count is not in the text. |
| Translation chain volume | three `translate` calls after a box | volume `1000` | `box`, `translate`, `translate` | 3 | no | `pass` | Depth alone reaches the threshold. This is a known conservative pass. |
| Operation count | any program, "how many cuts?" | count | no shape subject | — | — | `not_applicable` | `geometry_required` is false; R-5 does not apply. |
| Provenance identity | any program, "which operation is last?" | identity | no shape subject | — | — | `not_applicable` | The answer is operation order, not the built shape. |
| Missing provenance | a shape-required task whose subject has no operation id | measurement | unresolved | — | — | `unknown` | Fail closed; this is a miss, not a pass. |
| Closure cap | a chain above `max_dependency_operations` | measurement | truncated | cap | — | `unknown` | Fail closed; the chain is not stored. |

## What the examples show

- A single primitive, or a move-only chain below the threshold, fails.
- A topology change passes even when the answer is a closed form. That is the
  deliberate conservatism: the dependency walk cannot tell `2π·2` from a
  topology count without becoming a symbolic engine.
- The threshold is visible. Two moves fail; three moves pass. That is why the
  threshold is a policy constant and the P1 report records the distribution.
- Non-shape tasks are out of scope, not failures.
- An unresolved chain rejects. The check never treats missing provenance as
  evidence of shortcut resistance.

## Gold-task review examples

The structural gate does not inspect the program text, so these records are
rejected by the gold-task review in the requirement
([`../shortcut-resistance.md`](../shortcut-resistance.md#gold-task-review)), not
by a failing verdict in the table above. The floor can pass them, especially
when a topology change is present.

| Record | Program (abbreviated) | Answer | Why it is rejected |
|---|---|---|---|
| `box-with-hole-region-volume` | `box(10, 20, 5)`; `circle(2).cutBlind(-2)` | removed volume `25.13` | Literal `pi * 2^2 * 2`. The chain is `box` and `cutBlind` (2 operations, topology change), so the floor passes, but the built shape is not needed. |
| `box-with-hole-profile-area` | `circle(2)` | area `12.57` | The CadQuery profile is a 2D sketch; `pi * 2^2` is the literal from the radius. |
| `path-segment-length` | a line sweep path | length `10` | A path segment is program construction; the length is the `lineTo` literal. |
| `cadquery-workplane-frame` | `cq.Workplane("XY", origin=(1, 2, 3))` | origin, x direction, normal | The program states the frame; the answer is a text lookup with zero clues. |

A target category whose only reading is one of these constructions is not a
task target; a clue does not rescue it (`DS-REQ-49`). The path categories are
withdrawn (`DS-REQ-50`). A category that may still gain a shape-derived reading
stays a gap.
A face-derived workplane frame is shape-derived, not construction-only: its
frame is measured from the built face. It is still subject to the structural
floor, and a single-primitive face is a one-operation task.
`cadquery-selector-result-count-pocketed-box` is not a shortcut case: it is
rejected by the target-eligibility rule in
[`../task-structure.md`](../task-structure.md#a-target-survives-program-normalization),
because the unused `faces()` CadQuery selector does not survive program
normalization.

## Choice-set examples

The shortcut-resistance gate in
[Choice-set shortcut](../shortcut-resistance.md#choice-set-shortcut) reads the
choice descriptions against the clue's aggregation.

| Task shape | Choices print | Clue | Verdict |
|---|---|---|---|
| Identity vertex | every candidate's position | the largest X among the remaining vertices | `choice_set_shortcut`; the options give the maximum |
| Identity face | every candidate's area centroid | the second largest X among the remaining faces | `choice_set_shortcut`; the options give the order |
| Identity edge | every candidate's length centroid | the Y coordinate is greater than `48.84` | `choice_set_shortcut`; the option with Y `49` is the only one above the threshold |
| Identity face | every candidate's area centroid | the largest area among the remaining faces | accepted; the options do not print area |
| Identity edge | every candidate's length centroid | the length is greater than `20` | accepted; the options do not print length |
| Measurement volume | each candidate's volume | the largest volume among the remaining features | `choice_set_shortcut`; the options give the extreme |

The 2026-12-03 P1 mixed run's
`cadqatask:030189fb0ab36b331d8c8d5246ad4cf7477a382b9d6fbb8000989992ee2a49d7`
is the identity-vertex example: its six choices are the six non-seam vertices,
and the answer is simply the option with the largest printed X. Its
`cadqatask:03d1d3847eab2d4b4e5d5e2bc7ebc77eab8209874ddf6cf90463c19a632a0333`
is the identity-edge property example: all seven choices satisfy
`centroid_z < -21.25`, and exactly one printed option satisfies
`centroid_y > 48.84`, so the two literal predicates select the answer from the
option list. The threshold is the canonical midpoint between that option's Y and
the nearest other option's Y, which is why it separates them.

The 2026-12-03 extent-fill run's
`cadqatask:2b03d33fea4a8e7a8ff8768ac8c5e4a9b1586f126f8a7e110d93a5ac3a2c54dd`
is the range form: all seven choices have Y `-47`, and exactly one printed
vertex lies in Z `-89.75` to `-66.25`.

## What this view does not decide

- Whether the threshold should stay at 3. The requirements doc owns that.
- Whether a P1 release uses the rejection count as a release gate. The plan owns
  that.
- Whether an LLM model can derive a `pass`. The Phase 2 baseline owns that.
