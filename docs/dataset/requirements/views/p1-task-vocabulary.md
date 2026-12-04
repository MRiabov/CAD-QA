# P1 task vocabulary matrix

**Status:** derived view, 2026-12-02. Enumerates every P1 value of the five task
dimensions in [`task-structure.md`](../task-structure.md) section 2 and the P1
task reasoning step counts 6–10, and names the hand-authored gold task evidence
for each value. The evidence is the P1 gold set under
[`oracles/task-construction/p1/`](../../implementation/pipeline/testing/oracles/task-construction/p1/).
Each record's `verification` block is its current verdict, and the gold queries
pass. The verified face and feature records are constructor oracles: `03b`
constructs them, and `Test03bP1TaskConstructionOracleRecords` pins them. The
named-set records wait on `P1-W7`; the intermediate-state and CadQuery selector
result cells are constructor oracles, and the CadQuery workplane cells still
wait on their constructor support.

This view owns no rule. [`task-structure.md`](../task-structure.md) defines each
value and its priority,
[`DS-REQ-42`](../decisions.md#ds-req-42--every-p0-task-vocabulary-value-has-evidence)
owns the evidence rule the P1 matrix follows, and
[`capability-coverage.md`](capability-coverage.md) owns which answer meaning a
category can carry. If this view disagrees with a requirement, the requirement
is right.

## How to read a row

- **Value** — one P1 value of one dimension, as the requirement marks it.
- **Evidence** — a gold task under `task-construction/p1/` whose task cell
  carries that vocabulary value, or a recorded gap that names the missing
  contract and the work item that adds it. A verified record is the review
  artifact; it becomes release evidence when the P1 constructor reproduces it.
  A rejected or stale record is review history, not evidence.
- **Status** — `verified` (the owner accepted the record; the P1 constructor
  still has to reproduce it), `proposed` (machine-checked, with no owner
  verdict), or `gap` (no accepted record; the row names the work item). A
  rejected record leaves its cell a gap.

A record covers one task cell, so it carries its target category, clue types,
clue reduction forms, answer meaning, answer format, and task reasoning step
count. The matrix is not a Cartesian product, and no row asks for a combination
that `task-structure.md` forbids.

## Task targets — P1

| Category | Evidence | Status |
|---|---|---|
| CadQuery program | — | Gap: no fair answer meaning or graph measurement for a whole program; a count over operations is not a graph measurement. `P1-W6` |
| Feature | [`feature-clipped-largest-removed-volume`](../../implementation/pipeline/testing/oracles/task-construction/p1/feature-clipped-largest-removed-volume.json), [`feature-clipped-cutblind-provenance`](../../implementation/pipeline/testing/oracles/task-construction/p1/feature-clipped-cutblind-provenance.json), [`feature-clipped-circle-cadquery-profile-provenance`](../../implementation/pipeline/testing/oracles/task-construction/p1/feature-clipped-circle-cadquery-profile-provenance.json) | Verified: a `Volume` answer over the feature's removed region, with aggregation extreme, provenance operation, and provenance CadQuery profile. `03b` constructs the records. A `modify` operation that changes material is also a feature with a material-change region and is eligible on the same rule (`EX-36`); the verified records use `cutBlind`, and a fillet or chamfer feature record is not yet in the gold set |
| Edge endpoint | — | Gap: the target phrase exists, but no answer meaning names an edge endpoint's point; `PositionPointKind` has no edge-endpoint point kind. `P1-W6` |
| CadQuery workplane | — | Gap: the only record is `cadquery-workplane-frame`, rejected on 2026-12-02 as a construction-only shortcut — the program states the frame, so origin, x direction, and normal are read from the program text with zero clues (`DS-REQ-49`). The accepted form is a face-derived workplane, a face proxy whose frame is measured from the built face; a gold record for that form is missing. The record still has to pass R-5: a CadQuery workplane on a single-primitive face is a one-operation task. `P1-W6` |
| Path | — | Withdrawn: a path is the curve an operation consumes as its path argument, so it exists in the program, not in the built shape (`DS-REQ-50`). |
| Path point | — | Withdrawn with the path category; a point on a path is program construction (`DS-REQ-50`). |
| Path segment | — | Withdrawn with the path category; `path-segment-length` is rejected review history, and no replacement record is owed (`DS-REQ-50`). |
| CadQuery selector result | [`cadquery-selector-result-chained-count`](../../implementation/pipeline/testing/oracles/task-construction/p1/cadquery-selector-result-chained-count.json) | Verified: a 3-step chained CadQuery selector target on the named intermediate state after the box operation, whose `selected_by` relation clue leaves one of two CadQuery selector results. `03b` constructs the record on a P1 graph, and `02c` emits the CadQuery selector result entity, `selected_by`, and `selected_count`. `cadquery-selector-result-count-pocketed-box` was rejected on 2026-12-02 as unrealistic — `selected = result.faces()` feeds nothing, so a realistic program prunes the CadQuery selector — so the 0-clue CadQuery selector count cell is a gap ([target eligibility](../task-structure.md#a-target-survives-program-normalization)). `cadquery-selector-result-count` is stale because its count came from the single box primitive. The question does not restate the state; the fixed frame convention names it. The frame state sentence and the `selected_by` prompt label are implemented; the CadQuery selector result reference phrase is still missing (`UF-13`) |
| Scalar value | — | Gap: the record format and question template for a measurement-instance target are not settled; the P1 scalar answer resolver is unbuilt. `P1-W6` |

The `Operation` target is deferred to P2 (`DS-REQ-54`). P1 expresses an
operation's material effect as a feature or region target whose volume is the
added or removed material; the signed volume, topology, and area deltas are the
P2 operation readings.

## Clue types — P1

| Clue type | Evidence | Status |
|---|---|---|
| Aggregation, extreme | [`feature-clipped-largest-removed-volume`](../../implementation/pipeline/testing/oracles/task-construction/p1/feature-clipped-largest-removed-volume.json) | Verified: the largest removed-material volume among the remaining features. `03b` constructs the record |
| Aggregation, rank | [`face-second-largest-area`](../../implementation/pipeline/testing/oracles/task-construction/p1/face-second-largest-area.json) | Verified: the second largest area among the remaining faces. `03b` constructs the record |
| Provenance, operation | [`feature-clipped-cutblind-provenance`](../../implementation/pipeline/testing/oracles/task-construction/p1/feature-clipped-cutblind-provenance.json) | Verified: created by the `cutBlind` operation, with a clipped cut |
| Provenance, CadQuery profile | [`feature-clipped-circle-cadquery-profile-provenance`](../../implementation/pipeline/testing/oracles/task-construction/p1/feature-clipped-circle-cadquery-profile-provenance.json) | Verified: uses a circular CadQuery profile, with an overlapping through cut |

## Clue reduction forms — P1

| Form | Evidence | Status |
|---|---|---|
| `named_reference_set` | [`face-named-set-nearest-step-6`](../../implementation/pipeline/testing/oracles/task-construction/p1/face-named-set-nearest-step-6.json) | Verified: a declared face set `R1`, narrowed by its own set clues and read by a later target clue |
| `aggregated` | [`face-adjacent-to-largest`](../../implementation/pipeline/testing/oracles/task-construction/p1/face-adjacent-to-largest.json) | Verified: the largest of the faces an earlier clue left. `03b` constructs the record; the search path is `UF-14` |

## Answer formats — P1

| Format | Evidence | Status |
|---|---|---|
| Structured object | — | Gap: the only structured-answer record, `cadquery-workplane-frame`, was rejected on 2026-12-02 as a construction-only shortcut; no accepted structured-answer record exists. The face-derived workplane frame is the defined form, and its gold record is missing. `P1-W6` |

## Answer meanings — P1

| Answer meaning | Evidence | Status |
|---|---|---|
| Rank | [`face-rank-by-area-two-clue`](../../implementation/pipeline/testing/oracles/task-construction/p1/face-rank-by-area-two-clue.json) | Verified: the target's 1-based position in the penultimate answer candidate set. The two-clue record leaves six faces and answers 3; the one-clue [`face-rank-by-area`](../../implementation/pipeline/testing/oracles/task-construction/p1/face-rank-by-area.json) is the same form with the whole state as the penultimate set. `03b` constructs both |
| CadQuery workplane state | — | Gap: `cadquery-workplane-frame` was rejected on 2026-12-02 as a construction-only shortcut; the stated frame is read from the program text (`DS-REQ-49`). The accepted answer is the frame of a face-derived workplane, measured from the built face; a gold record is missing. `P1-W6` |
| Angle, curved-edge pair | — | Gap: no record exercises a curved-edge pair. `P1-W6` |

## Task reasoning step counts — P1

| Step count | Evidence | Status |
|---|---|---|
| 6 | [`face-named-set-nearest-step-6`](../../implementation/pipeline/testing/oracles/task-construction/p1/face-named-set-nearest-step-6.json) | Verified: one named set with one declaration and one set clue |
| 7 | [`stacked-vertex-position-step-7`](../../implementation/pipeline/testing/oracles/task-construction/p1/stacked-vertex-position-step-7.json) | Verified: a seven-step vertex task with four necessary clues and two removed-material reference conditions. The rejected `face-named-set-nearest-step-7` has no replacement: its flat-reference defect is fixed by the grouped presentation in `prompt-content.md` §4.3, the named-set form is covered at step 6, and a second necessary set clue on this shape would need a reader the shape cannot carry. |
| 8 | [`stacked-vertex-position-step-8`](../../implementation/pipeline/testing/oracles/task-construction/stacked-vertex-position-step-8.json) | Verified: the P0 vocabulary record measures eight steps under the condition-count measure and is P1 tail evidence |
| 9 | — | Gap: `stacked-vertex-position-step-9` was rejected on 2026-12-02. The reviewer's seam report was a scene defect — the gold scene now filters seam edges and seam endpoints like `03b` — and the ninth clue, `Y < 0`, was implied by the later `Y < CoM Y` comparison, so the chain had eight necessary steps. A nine-step gold record is still missing. Generated supply exists: the 2026-12-03 step-9 run at the 1,024-fact cap constructs 83 nine-step tasks (12 test). |
| 10 | — | `unknown_budget` at the 20,000-expansion cap at 64 facts. A 1,024-fact cap supports 12 marginal rows at step 10 on the fixture set (2026-12-03), so the tier is constructible; a gold record is missing, and the fact cap is 1,024 (adopted 2026-12-03). |

Steps 1–5 are P0 and are recorded in the
[P0 task vocabulary matrix](p0-task-vocabulary.md). The P1 records at steps 1–3
above exercise P1 vocabulary that is not a step-count tier: the feature,
CadQuery workplane, CadQuery selector result, rank, and
provenance cells.

## P1 graph inputs

| Input | Evidence | Status |
|---|---|---|
| `coplanar_with` | — | Gap: the relation is P1 in `graph-content.md`, but `02c` does not emit it and no gold task exercises it. `P1-W6` |
| `coaxial_with` | — | Gap: the relation is P1 in `graph-content.md`, but `02c` does not emit it and no gold task exercises it. `P1-W6` |
| Perimeter | — | Gap: a CadQuery profile's perimeter is a program-construction reading, like its area, so no fair task exists until a shape-derived profile reading lands (`DS-REQ-49`). `P1-W6` |
| CadQuery workplane frame | — | Gap: `cadquery-workplane-frame` was rejected on 2026-12-02 as a construction-only shortcut; the program-stated frame is read from the program text. A face-derived workplane frame is measured from the built face and is the accepted reader; a gold record is missing (`DS-REQ-49`). `P1-W6` |
| CadQuery selector count | [`cadquery-selector-result-chained-count`](../../implementation/pipeline/testing/oracles/task-construction/p1/cadquery-selector-result-chained-count.json) | Verified: the selected entity count over a chained CadQuery selector on the named intermediate state after the box operation. `cadquery-selector-result-count` is stale because its count came from the single box primitive, and `cadquery-selector-result-count-pocketed-box` is rejected as unrealistic because an unused `faces()` CadQuery selector is pruned, so the 0-clue cell is a gap |
| Selected entity (`selected_by`) | [`cadquery-selector-result-chained-count`](../../implementation/pipeline/testing/oracles/task-construction/p1/cadquery-selector-result-chained-count.json) | Verified: a relation clue reads the edge the target CadQuery selector result selected; the `selected_by` prompt label is implemented |
| Bounding-box change | — | Deferred to P2 with the operation target (`DS-REQ-54`). |

## Structural limits

The limits are requirements, not this view's rules; the authoritative list is
[`task-structure.md`](../task-structure.md) section 2.2.

- `cross_state` is P2, so no P1 record uses it.
- A target category whose only answer reading is program construction is a gap;
  a clue does not rescue it (`DS-REQ-49`).
- A provenance clue is single-valued and binds no reference set; a set-derived
  provenance is not a reference form (`Q7`).
- An aggregation clue on the target's remaining set has no clue reduction form;
  `aggregated` is the form of a reference that reduces a set to one entity.
- A rank clue uses the ordinals second through fifth; a rank answer reports the
  target's 1-based position in the penultimate answer candidate set, 1..|S|; a
  ranked set holds 2–10 entities.
- A rank clue selects one entity. A set-to-set rank filter ("keep the top 50%
  by area") is deliberately not supported because it is too difficult for an
  LLM; the constructor rejects it.
- A named reference set is independent and is read, not traversed; one set clue
  does not read another named set.
- A property clue is about the target alone, so it has no clue reduction form.

## The P1 gold set

The set holds twenty-two hand-authored records counted as P1 evidence: eleven
verified records (ten under `p1/` and `stacked-vertex-position-step-8` in the
parent), ten rejected records, and one stale record. It also carries one
agent-authored regression record, `face-rank-by-area-two-clue`, which pins the
penultimate-set rank answer and is not counted as hand-authored design evidence.
`cadquery-workplane-state`
was rejected and its replacement `cadquery-workplane-frame` was rejected on
2026-12-02 as a construction-only shortcut, so the program-stated workplane form
has no record. The accepted face-derived workplane form has no gold record yet,
so the CadQuery workplane cell is a gap (`DS-REQ-49`). The three
operation-effect feature records —
`feature-largest-removed-volume`, `feature-cutblind-provenance`, and
`feature-circular-cadquery-profile-provenance` — are superseded by the three
verified `feature-clipped-*` records. `intermediate-state-volume` is superseded
by `intermediate-state-volume-after-cut`.
`cadquery-selector-result-count-pocketed-box` was rejected on 2026-12-02 as
unrealistic: its `faces()` CadQuery selector feeds nothing, so a realistic
program prunes it, and the 0-clue CadQuery selector count cell is a gap. The
stale `cadquery-selector-result-count` is therefore superseded by
`cadquery-selector-result-chained-count`, whose chained CadQuery selector feeds
the final shape. `face-named-set-nearest-step-7` has no
replacement; the named-set form is covered at step 6.
`stacked-vertex-position-step-9` has no nine-step replacement; its row is a gap,
and `stacked-vertex-position-step-7` is a seven-step task.
`path-segment-length` has no replacement; its categories are withdrawn
(`DS-REQ-50`). A rejected or stale
record stays as review history. Every gold query passes and every record
validates against the task-construction oracle schema. The owner reviewed the
set, so each record's `verification` block is its current verdict; re-read them
in the browser:

```bash
(cd tools/manual-verification/dataset-browser && pnpm install && pnpm build)
uv run python tools/manual-verification/dataset_browser.py \
  --oracles docs/dataset/implementation/pipeline/testing/oracles/task-construction \
  --oracles-recursive
```

The review asks the same three questions as P0: does the task read as a question
a careful person can answer, is the answer the right answer, and is the clue
chain true and necessary. It also asks whether the task passes the P1 shortcut
floor: a shape-required record's answer cannot be read from the program text
([`shortcut-resistance.md`](../shortcut-resistance.md)). The named-set records
additionally ask whether the declaration is clear, whether each set clue shrinks
the set, and whether the later clue reads the set rather than traversing from
it.

A verified record is accepted design evidence. It becomes release evidence when
the P1 constructor reproduces it; until then it is design evidence and does not
block a release. The P1 constructor is `P1-W6` (vocabulary) and `P1-W7`
(multi-step reference); `P1-W7`'s constructor is built and `P1-W6` is not.

## The P1 evidence rule

The matrix applies the `DS-REQ-42` rule to P1: every P1 value the release ships
has a verified gold task, or a recorded gap that names the work item adding it.
An uncovered row is a missing P1 capability, not a release `known_miss`. A new
P1 value adds a row here in the same change that adds it to `task-structure.md`;
a value moved out of P1 changes its row to a gap and records why.

This view is reviewed before `P1-W6` or `P1-W7` is called complete. The P1
release also needs the per-tier PRD section 6.1 review gate
([`P1-W1`](../../../../plans/nov/21/dataset-implementation-plan.md#p1-work-list)),
which is separate from this vocabulary check.
