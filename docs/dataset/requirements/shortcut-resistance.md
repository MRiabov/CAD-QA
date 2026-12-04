# Shortcut resistance

**Status:** accepted, 2026-12-04; the gold-task review was added 2026-12-02 and
the choice-set property form 2026-12-04. P1 requirement spec for R-5. The `03b`
quality gate is implemented by `evaluateShortcutResistance` and
`Test03bShortcutResistance*`.

## Purpose

Define what the dataset checks when it claims R-5 shortcut resistance. The check
is a `03b` quality gate: a definition that fails it is a failure row, not a
persisted task. The examples are in
[`views/shortcut-resistance.md`](views/shortcut-resistance.md).

## Scope

- P1. The P0 release does not claim R-5 and does not run the quality gate.
- Shape-required tasks only: `geometry_required = true`.
- A construction-time quality gate in `03b`, not a release pipeline stage and
  not a `05` check.
- The LLM-model consequence — that an LLM model cannot answer by shortcut — is
  the Phase 2 baseline, not this check.
- The P1 design gold set under
  [`implementation/pipeline/testing/oracles/task-construction/p1/`](../implementation/pipeline/testing/oracles/task-construction/p1/README.md)
  is held to this floor. A current record carries its verdict under
  `shortcut_resistance`, and a shape-required record whose verdict is not `pass`
  is rejected even when its gold query passes. A rejected or stale record keeps
  its verdict as review history.
- The hand-authored gold set is also reviewed under
  [Gold-task review](#gold-task-review), which applies to P0 records as well as
  P1. That review is a test-data criterion, not a release check; the P0 release
  still makes no R-5 claim.

## What is checked

### Answer dependency chain

The **answer dependency chain** is the set of distinct operations that produce
or change the measured answer subject:

- the operation that produced the subject's containing state;
- every earlier solid state producing operation in that state's sequence, from
  the first state to the containing state;
- every operation that produced the state in which the subject's fingerprint
  changed.

The chain is resolved from the CAD graph's operation provenance. It is not a
symbolic interpretation of the program, and it does not evaluate geometry.

The **subject's containing state** is the solid state the measured entity
belongs to: a face, edge, vertex, region, feature, operation, or CadQuery
selector result resolves to the state it was recorded in; a solid-state subject
is the state itself. The chain is the state chain of that containing state: the
operation that produced it and every earlier solid state producing operation
in the state sequence.

P0 and P1 use independent topology per solid state and no cross-state entity
identity (`graph-content.md` Q1), so an entity in an earlier state is a
different entity with its own fingerprint. A "change to the subject's
fingerprint" is therefore a new entity in a new state, and the operation that
produced that state is the operation in the chain. The check does not link
entities across states; the state-sequence prefix is the conservative floor,
because it cannot miss an ancestor operation. The cost is the known false pass
of a multi-operation closed form, which the P1 report states rather than hides.

### Topology dependency

The topology dependency is true when the chain contains an operation from the
closed topology-changing class, or when the subject is a CadQuery selector
result over an entity produced by one. The class is a policy list, versioned
with the check.

### Verdict

| Verdict | Condition |
|---|---|
| `not_applicable` | `geometry_required = false`; R-5 does not apply. |
| `unknown` | The subject or chain cannot be resolved, or the chain exceeds `max_dependency_operations`. |
| `fail` | The chain has fewer than `dependency_operation_min` operations and no topology dependency. |
| `pass` | The chain has at least `dependency_operation_min` operations, or a topology dependency. |

`unknown` fails closed: a shape-required definition whose chain cannot be
resolved is rejected with that reason, not accepted.

### Rejection

A `fail` or `unknown` on a shape-required definition rejects the definition. The
failure row names `shortcut_resistance` and records the dependency operation
count, the topology flag, and the reason. The definition is not passed to `04`
and is not persisted. The P1 release report counts the rejections and states the
threshold; the accepted set is all-pass by construction.

A release built without the quality gate (the P0 release) can be measured
afterwards by the same function as a report; that report is a view, not a
pipeline stage, and does not change the release.

## Choice-set shortcut

The answer format can itself give the answer away. A **choice-set shortcut** is
a multiple-choice task whose option list answers the task without the program.
The pool is the penultimate answer candidate set (`TG-8`), so every option
already satisfies every clue but the last; the last clue is the one that leaves
the gold unique among the options. Only that last clue is checked: an earlier
clue holds for every option, so reading it does not select among them. The
option list answers the task when the last clue is a predicate over a value the
option text prints:

- **Identity choices** print every candidate's centroid point (section 5 of
  [`prompt-content.md`](prompt-content.md#5-multiple-choice-choices)). A last
  clue that is a property threshold or range over X, Y, or Z, or an aggregation
  that takes the extreme or order of the printed coordinates, is answered by
  reading the options. The solver does not need the program, and for an edge or
  vertex target it does not need the seam rule that removed a candidate from the
  option list in the first place.
- **Measurement choices** print the answer value, so a last clue that is an
  extreme or order over the answer's own measurement is the largest or smallest
  option.

`03b` rejects such a definition with the `choice_set_shortcut` reason before it
is persisted; `04` never renders it. The rule applies to every run, P0
included: it is a choice-pool validity rule, not the structural R-5 floor. A
rank answer's options are ordinal positions, not the ranked measurement, so a
rank clue is not exposed by the options and is not rejected by this rule. A
property or aggregation over a measure the choices do not print, such as an area
property when identity choices print centroids, is not a choice-set shortcut.

## Gold-task review

The R-5 gate above is structural: it measures dependency depth and does not
inspect the program text. A hand-authored gold record is also reviewed for the
shortcuts the floor cannot see, because a gold record is evidence that a
vocabulary cell can carry a fair task. The review applies to the P0 and P1 gold
sets; it is a test-data criterion, not a release check, and the P0 release still
makes no R-5 claim.

A record is rejected under this review when any of these holds:

- **Literal-answer shortcut.** The answer is a closed form of the program's
  literal arguments, so it is readable from the program text without the built
  shape. A topology change does not rescue it: the blind cut
  `box(10, 20, 5).faces(">Z").workplane().circle(2).cutBlind(-2)` removes
  `pi * 2^2 * 2 = 25.13`, and the chain has two operations and a topology
  change, yet the removed volume is still a literal product.
- **Program-construction shortcut.** The subject exists only as program
  construction, not as a shape measurement: a CadQuery profile's area or
  perimeter or a **program-stated** CadQuery workplane's frame. The answer is
  the construction's own argument, so the task is rejected even when several
  operations surround it. A face-derived workplane is shape-derived, not
  construction-only: its frame is measured from the built face (`DS-REQ-49`).
  The path categories are withdrawn with the shortcut (`DS-REQ-50`).

When a target category's only available answer reading is the
program-construction case, the category has no accepted form and is not
constructible. The P0 and P1 matrices record its cells as gaps, and neither
`03b` nor `P1-W6` substitutes a clue-bearing version of the rejected form
(`DS-REQ-49`). A shape-derived reading is a new capability, not a rescue by a
clue. The CadQuery workplane category is the example: its program-stated frame
is construction-only, while its face-derived frame is shape-derived and
eligible. A face-derived workplane is not exempt from the structural floor: its
answer dependency chain is the chain that produces the face it is derived from
and its state, so a CadQuery workplane on a single-primitive face is still a
one-operation task and fails.
Face-derived is a shape dependency, not extra depth. The literal-answer case is
different: a new gold record with a literal
answer is rejected, but the P0 baseline `box-volume` and
`box-with-hole-material-change` remain P0 evidence because P0 makes no R-5
claim.

A target that CADEvolve would prune is not a shortcut case; it is rejected by
the target-eligibility rule in
[`task-structure.md`](task-structure.md#a-target-survives-program-normalization).

The review does not re-open an already accepted record by itself; the owner
opens a record for review, and a rejected record stays as review history
(see Rejection). The P0 baseline `box-volume` record remains the P0 Volume
evidence; `box-with-hole-material-change` remains review history for the P2
Material change reading (`DS-REQ-54`); a new record with a literal answer is
rejected under this review.

## What is not checked

- Whether an LLM model can answer the task. That is the Phase 2 shortcut
  baseline.
- Whether a text-only formula exists for the answer, beyond the gold-task
  review. The structural quality gate does not build a symbolic CAD engine; it
  measures dependency depth, so a multi-operation closed form can pass the
  quality gate. The
  gold-task review above catches the listed literal-answer and
  program-construction cases by hand; `03b` does not.
- Every possible shortcut. The check is a conservative floor: a multi-operation
  closed form can pass. The P1 report says so; it does not claim a proof.
- The correctness of the graph provenance. That is graph completeness
  ([`../implementation/pipeline/extraction/graph-completeness.md`](../implementation/pipeline/extraction/graph-completeness.md)).
- The correctness or uniqueness of the answer. Those are R-1 and R-2.

## Policy

- `dependency_operation_min` is provisional `3`. It is part of the check
  version, not a PRD constant; the P1 report records the distribution so the
  threshold can move without a graph rebuild.
- `max_dependency_operations` is `64`. A chain above it is `unknown` with
  reason `closure_cap`.
- The topology-changing operation class is the closed list
  `union`, `cut`, `intersect`, `combine`, `fuse`, `add`, `cutBlind`,
  `cutThruAll`, `hole`, `cskHole`, `cboreHole`, `fillet`, `chamfer`, `shell`,
  `split`, `clean`, and `rarray`. These are the boolean operations, the
  state-producing modifiers that add, remove, merge, split, or reorder
  boundary entities, and the assembly operations that merge solids. Primitive
  and other solid construction (`box`, `cylinder`, `sphere`, `extrude`, `loft`,
  `sweep`, `revolve`, `twistExtrude`, `text`), transforms (`translate`,
  `rotate`, `mirror`), workplanes, sketches, paths, selectors, and accessors are
  not in the class. Adding a method is a check-version change, not a silent
  edit.
- The check version `r5-v1` covers the operation floor, the walk cap, the
  topology class, the closure rule, the verdict spelling, and the validity
  detail shape. The validity detail is the stable string
  `verdict=<verdict> count=<n> topology=<true|false> reason=<code>`.
- The P1 and P2 gates run only when the run's `implementation_scope` is `p1` or
  `p2`; a P0 run records no entry.

## Storage and cost

- The check adds one small validity detail per definition: the dependency
  operation count, the topology flag, the verdict, and a short reason. The chain
  and operation ids are never stored.
- A hand-authored gold record carries the same four fields under
  `shortcut_resistance`
  ([`testing/oracles/task-construction/README.md`](../implementation/pipeline/testing/oracles/task-construction/README.md#11-the-p1-gold-set)),
  so the set's floor is reviewable before `03b` runs. The fields are an
  expectation, not a pipeline artifact.
- `03b` already reads the `CadGraph`, so the check adds one graph walk per
  candidate definition, linear in the subject's state chain. It does not
  execute CadQuery.
- A rejected definition is a failure row, not a `TaskDefinition`; the P0 release
  schema is unchanged.

## Acceptance

The check is accepted when:

- a shape-required definition with a failing verdict is a failure row naming
  `shortcut_resistance`, not a persisted definition;
- a non-shape definition records `not_applicable` and is not rejected by this
  check;
- `unknown` rejects and is never treated as `pass`;
- the validity detail records the count, the topology flag, the verdict, and the
  reason, and no dependency chain;
- the same definition, graph identity, and check version produce the same
  verdict;
- a non-rejected P1 gold record carries a `shortcut_resistance` verdict, a
  shape-required record's verdict is `pass` and is consistent with the floor
  (at least `dependency_operation_min` operations or a topology dependency), and
  a non-shape record's verdict is `not_applicable`;
- a gold record rejected under the gold-task review names that reason in its
  rejection and is not vocabulary evidence.

**Verification.** `Test03bShortcutResistanceVerdicts` pins the four verdicts and
the chain arithmetic, `Test03bShortcutResistanceSubjectStates` pins the subject
resolution, and `Test03bShortcutResistanceRejectsAtConstruction` pins the
failure row, the accepted detail, and the P0 absence.

## Open questions

- **Q1.** Is `dependency_operation_min = 3` the right threshold, or should it be
  set from the Phase 2 baseline?
- **Q3.** Does the P1 release report use the rejection count as a release gate,
  or only report it?
- **Q4.** Does a rejected definition feed back into `03b`'s cover search, or
  only into the target ledger? The first changes the accepted set; the second
  does not.
- **Q5.** Does the gold-task review's construction-only prohibition become a
  `03b` eligibility rule, or stay a manual test-data criterion? The two
  literal-answer and program-construction cases are currently rejected by hand
  and `03b` does not see them; a target category with no shape-derived reading
  is recorded as a gap instead. `P1-W6` needs the answer before it can decide
  whether a constructor attempt on such a cell is a failure row or simply not a
  request.

## Resolved questions

- **Q2.** Resolved 2026-12-03. The closed topology-changing list is the
  `Policy` list, and adding a method is a check-version change.

## Decisions

- `DS-REQ-38` records that R-5 is P1 and that this quality gate is its dataset
  check.
