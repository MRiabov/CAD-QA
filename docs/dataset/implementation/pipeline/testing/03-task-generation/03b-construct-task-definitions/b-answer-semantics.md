# 03b/b answer semantics — test contract

**Parent:** [`README.md`](README.md).

**Contract under test:**
[`../../../03-task-generation/03b-construct-task-definitions/b-answer-semantics.md`](../../../03-task-generation/03b-construct-task-definitions/b-answer-semantics.md).

## Tests

`test_03b_multiple_choice_pool` — a multiple-choice definition carries a labeled
pool that passes every P0 row of the check list: five to seven entries, labels
contiguous from `A`, answer values distinct under `same_answer`, the correct
label present, and descriptions distinct. An identity pool entry's candidate is
an entity answer, not a label or a number, and its `description_point` is the
graph's centroid measurement. A pool of five that repeats an answer value is
rejected, not trimmed to four. A pool with more than seven real candidates keeps
seven, keeps the gold candidate, and drops the largest-hash others; two runs
produce the same seven and the same labels, and an inserted gold candidate is
not forced into the last label because the label order uses a hash independent
of the selection hash. A pool whose identity entries share a centroid at the
stated coordinate precision, or whose subject has no centroid, is rejected by
`choice_pool_valid` rather than given prose. A non-identity pool whose entries
share every admissible fact is rejected the same way.

`test_03b_choice_set_shortcut` — a multiple-choice task whose last
(discriminating) clue is readable from the option text is rejected with
`choice_set_shortcut`. The pool is the penultimate set, so every option
satisfies the earlier clues; only the last clue selects among them. An identity
pool prints every candidate's centroid, so a last aggregation over X, Y, or Z
and a last property threshold or range over X, Y, or Z are rejected; the
2026-12-03 reviewed vertex task and the 2026-12-04 reviewed edge task are the
two cases. An extreme over a measurement the option text prints, such as volume
choices with a volume extreme, is rejected too. A property or aggregation over a
measure the choices do not print (area against identity centroids) is not
rejected, an earlier coordinate property is not rejected because every option
satisfies it, and a rank clue is not rejected because its entries print ordinal
positions. `Test03bChoicePoolRejectsCoordinateAggregation` covers the identity
aggregation case and the area control;
`Test03bChoicePoolRejectsCoordinateProperty` covers the identity property case,
the non-coordinate control, and the non-discriminating earlier property control.

`test_03b_choice_fact_rendering` — every non-identity `ChoiceFact` selects its
`dataset.choice.fact.<shape>` template, the rendered description is distinct
across entries, no fact is a variable name or states the answer value, and a
fact with no template is a render-time task defect. An identity description
selects `dataset.choice.fact.centroid`. The test reads the template IDs from
`prompts.yaml`, not from a Go map.

`test_03b_answer_uniqueness` — an answer-equivalent set that disagrees under
`same_answer` is rejected, and an identity answer with two entries is rejected
(`DS-REQ-15`).

`test_03b_rank_answer_penultimate_set` — a rank answer is the target's 1-based
position in the penultimate answer candidate set, the set before the last
target-identifying clue, not in the whole final state. A two-clue record leaves
six faces and answers 3; the one-clue record uses the whole state as its
penultimate set. A ranked set outside 2–10, a rank whose neighbour is inside the
clear-case margin, and a one-face set are rejected. The evidence names every
ranked member and its ordering measurement, and the answer-equivalent set is the
identified target. A set-to-set rank filter is not a supported clue, and the
last clue is not an aggregation on the answer's ordering measurement: its
ordinal and the penultimate set's size would state the answer position.

`test_03b_membership_uses_the_probe` — a membership task's `answer_parameter` is
the probe point, the answer is the probe classification, and the evidence
carries the point, the solid state, the distance to the nearest face, the
classifier, and the margin. A point inside the clear-case margin is not used.

`test_03b_position_parameter` — a Position answer's `answer_parameter` is
`position_point` with a `point_kind` (face centroid, edge length centroid,
vertex point, added/removed material center of mass, or solid-state centroid),
not coordinates. The resolver returns the declared point, `04` renders the
question from the parameter, and a parameter carrying coordinates is a schema
error, not a prompt leak. A closed edge is not a Position candidate; the
candidate-set filter is `test_03b_closed_edge_position` in
[`a-construction.md`](a-construction.md) (`DS-REQ-56`).

`test_03b_same_answer_precision` — the definition stores the exact measured
value, not its 4-significant-figure projection; a number answer compares equal
only at the release precision; a coordinate compares componentwise; a material
change compares the signed volume, so a cut answers a negative number. The
default grading tolerance is half a unit in the last place the release
projection reaches: `2` and `10` carry `0.0005` and `0.005`, not the `0.5` their
printed text suggests, and a value that rounds up a decade states the place of
the projected value. The tolerance is derived from the exact gold, not stored.

`test_03b_distance_reads_the_clue_reference` — a distance task whose
`reference_clue_id` names a clue that binds a three-face set resolves to the
smallest stored `distance` between the bound target and any member of that set,
and its evidence names the target, the nearest member, and the measurement row.
A distance or angle task whose definition has a null `reference_clue_id`, or
whose named clue bound no set, is rejected with `answer_reference_missing`, not
resolved to zero. A reference set holding one member supplies that member. The
distance comes from the graph, so the resolver never calls the kernel. The
clue search, not only a pinned oracle chain, constructs the chain and
re-projects each bound reference set as the pair answer; the pair projection
decides cover and necessity, and a chain whose clue states the pair value is
rejected.

`test_03b_count_on_face_reads_edge_count` — Count on a face target reads the
stored `edge_count`, and the question renders `edges`, not `faces`. A solid
state still reads `face_count` and a CadQuery selector result `selected_count`.

`test_03b_provenance_expression` — a provenance clue's check carries a typed
operation method or CadQuery profile kind, never an operation or CadQuery
profile graph ID, an operation order, or a program line. The clue matches every
candidate with that expression, `04` renders the label from
`dataset.provenance.operation_label` or `.profile_label`, and a definition that
stores an ID or a position is a schema error.

**TDD pin:** pins the choice pool, answer uniqueness, membership and position
parameters, `same_answer`, the pair-answer reference clue, and the provenance
expression before `03b` exists.

## Implementation map

`03b-M3` constructs the full answer vocabulary, so the rows below are carried by
`03b` tests or recorded as a later milestone's work.

| Contract test | Implementation |
|---|---|
| `test_03b_multiple_choice_pool` | `Test03bMultipleChoicePoolSelection` covers the >7 selection, the kept gold label, contiguous labels, and determinism; `Test03bGoldLabelDoesNotTrackSelection` covers a gold candidate inserted after falling outside the kept seven, which must not take the last label more often than the label hash dictates; `Test03bTaskConstructionOracleRecords` constructs the identity record and asserts a 5–7 entry pool with an entity candidate, a centroid `description_point` per entry, and distinct centroid keys. `Test03bChoicePoolRejectsSmallPenultimate` covers the five-entry floor; `Test03bChoicePoolRejectsSharedCentroid` covers a concentric-edge pool. |
| `test_03b_choice_set_shortcut` | `Test03bChoicePoolRejectsCoordinateAggregation` covers an identity pool with a coordinate aggregation (rejected) and an area aggregation (accepted); `Test03bChoicePoolRejectsCoordinateProperty` covers a last coordinate property (rejected), a non-coordinate property (accepted), and an earlier non-discriminating coordinate property (accepted). |
| `test_03b_choice_fact_rendering` | the fact construction is covered here; the template rendering is `04` work and its test is `TestChoiceFactRenders*` in `04` render prompt and choices (`P0-W6a`). |
| `test_03b_answer_uniqueness` | `Test03bTaskConstructionOracleRecords` asserts every record's answer-equivalent set agrees under `same_answer` and that an identity answer holds one entity; `Test03bValidityRecordIsComplete` covers the `answer_unique` check. |
| `test_03b_rank_answer_penultimate_set` | `Test03bRankAnswerUsesThePenultimateSet` pins the penultimate rank and the one-face rejection; `Test03bRankAnswerRejectsATiedPosition` pins the clear-case margin; `Test03bRankSearchKeepsThePenultimateSet` pins the P1 search's rank-aware necessity; `Test03bRankFactsExcludeTheAnswerMeasurementAggregation` pins the no-own-ordering-aggregation rule and `Test03bFeatureRankChainDoesNotEndInAVolumeAggregation` pins the reviewed feature chain; `Test03bP1TaskConstructionOracleRecords` constructs `face-rank-by-area-two-clue` and `face-rank-by-area`. |
| `test_03b_membership_uses_the_probe` | `Test03bTaskConstructionOracleRecords` asserts the membership record's `membership_point` parameter, the probe point, and the point-probe evidence. |
| `test_03b_position_parameter` | `Test03bTaskConstructionOracleRecords` asserts every Position record carries `position_point` with a point kind and no coordinates. |
| `test_03b_same_answer_precision` | `TestExactAnswerNumber` covers exact storage and the four-significant-figure projection with its derived tolerance; `TestSameAnswerPrecision` covers componentwise coordinates and the signed material change. |
| `test_03b_distance_reads_the_clue_reference` | `Test03bTaskConstructionOracleRecords` asserts each pair answer carries a `reference_clue_id` that names a clue with a bound set; `TestSupportTableOverCoverageFixtures` pins that the pair search observes distance at steps 3–5 on the coverage fixtures. |
| `test_03b_count_on_face_reads_edge_count` | `Test03bCountOnFaceReadsTheEdgeCount` pins the face count measurement and answer values. |
| `test_03b_provenance_expression` | `Test03bTaskConstructionOracleRecords` asserts every provenance clue carries a typed operation or CadQuery profile expression. |

## What this does not prove

- That the chain covers the wrong answers. That is
  [`a-construction.md`](a-construction.md).
