# Answer semantics

**Parent:** [`README.md`](README.md).

## Answer step and answer format

The answer step produces the answer after the target is identified. It is absent
only when the answer is the target identity; otherwise it is one task reasoning
step.

The answer meaning determines the native answer format:

| Answer meaning | Native answer format |
|---|---|
| Identity | Multiple choice. |
| Volume, area, length, distance, angle | Number. |
| Count, rank | Integer. |
| Membership, validity | Yes or no. |
| Position | 3D coordinate. |
| Extent | Bounding box. |
| CadQuery workplane state | Structured object. |
| Material change | Number for a volume effect; integer for a count effect. |
| Topology change | Integer for a count change. |

Multiple choice is a presentation wrapper valid for every answer meaning when
the definition carries enough real choices. The native format is still recorded.
A format that cannot express the meaning is not used; for example, identity is
not returned as a number and position is not returned as a scalar.

The choice pool is a construction output (`TG-8`). Identity answers draw options
from the penultimate answer candidate set; numeric answers draw them from the
distinct answers of that set. Fewer than five real options rejects the task.
`04` renders the pool in the recorded order.

The answer must be produced by CadQuery execution or by an exact derivation from
the program and its geometry, with answer evidence (`DS-REQ-13`). A guessed or
approximate answer is not valid. The resolver stores the exact value it measured
or derived and does not round it. The release precision is a projection applied
when a consumer displays or scores the answer, never a rounding of the stored
value (`DS-REQ-14`).

### Multiple-choice choices

A pool entry is typed:

| Field | Meaning |
|---|---|
| `label` | The position label, `A` to `G`. |
| `candidate` | The answer value, in the canonical representation of the answer meaning. For an identity answer the candidate is an **entity answer**: the graph entity's ID and type, which is audit data. The text the option shows is the entry's rendered description, produced by `04` from `description_point` for an identity answer or from `distinguishing_facts` for a non-identity multiple-choice answer (`TG-8`). For a multiple-choice task `gold_answer` is the label that denotes it, not the candidate. |
| `subject_entity_key` | The entity the candidate describes, when the candidate is a value computed from an entity. It is null for a scalar target. Two numeric candidates with no distinct subject cannot be distinguished by a fact. |
| `description_point` | The candidate entity's `centroid` measurement in the program frame: the area centroid of a face, the length centroid of an edge, the position of a vertex, the center of mass of added or removed material or a solid state. Present exactly when the answer meaning is identity. The option text is rendered from it by `04`. |
| `distinguishing_facts` | The typed graph facts a non-identity multiple-choice description is rendered from. Empty for an identity entry. |
| `error_mode` | Why a P2 near-miss is wrong. Null in P0 and P1. |

`AnswerValue` has an `entity` group for an identity candidate: the CAD graph
entity ID and its entity type. The group is what lets an identity option be
represented at all; a label is a position, and a number is not an entity. It
carries no text: the option's consumer-facing text is the description `04`
renders from `description_point` for an identity answer or from
`distinguishing_facts` for a non-identity multiple-choice answer, and the answer
a consumer reads is the label (`DS-REQ-44`). `same_answer` on two entity answers
compares the entity identity.

An identity option's description is its `description_point`: the graph's
`centroid` measurement for the candidate entity, at the position-answer
coordinate precision (four significant figures). The centroid is a
geometric property, never a variable name or an internal identifier. Two entries
whose centroids print the same at that precision are the same option, so the
pool is rejected by `choice_pool_valid`; a subject with no centroid measurement
is rejected too. The pool is not padded with prose.

P1 keeps this identifier: a repeated centroid stays a rejection and an entry
does not gain a second property. The 2026-11-29 review measured 2.4% of identity
rows in that state, which the owner accepts as de minimis. If the rows now
rejected for a repeated centroid ever need a construction route, that route is
the multi-step reference (`P1-W7`), not an extra property in the option text.

A non-identity multiple-choice entry keeps the typed `distinguishing_facts`
union, not free text. Its groups are the same typed checks a clue uses: a
categorical feature, a measurement comparison, a named relation, or a provenance
expression. A fact is admissible only when it is true of the entry's subject,
false of at least one other pool entry's subject, and comes from the
definition's clue chain. A measurement fact whose measurement is the answer
measurement is not admissible: it would state the answer value. A choice whose
entries share every admissible fact is rejected by `choice_pool_valid`; it is
not padded with prose.

`03b` orders the pool by a stable *label* hash of
`(task_id, label_salt, candidate)`, where `label_salt` is the fixed ASCII
string `choice-label`, and assigns labels from the fixed alphabet `A` to `G` in
that order. The label hash is domain-separated from the selection hash below,
so a candidate's position does not depend on whether it was kept directly or
inserted to retain the gold candidate. The order and the labels are therefore
construction output: the correct answer is not always in the same position, no
render step chooses a position, and the pool is hashed with its labels.

**More than seven real options.** The penultimate answer candidate set can hold
more than seven entries. The selection is deterministic and keeps the gold
candidate:

1. reduce the candidate set to distinct answers under `same_answer`;
2. if the set has at most seven, keep it whole;
3. otherwise sort by `sha256(task_id, canonical_answer)` ascending and keep the
   first seven;
4. if the gold candidate is not among the seven, replace the kept candidate with
   the largest selection hash with the gold candidate;
5. sort the kept seven by `sha256(task_id, "choice-label", canonical_answer)`
   and assign labels `A` to `G`.

Selection and labelling use different hashes: the selection hash decides which
candidates are kept, and the label hash decides their positions. Re-sorting the
kept set by the selection hash would put an inserted gold candidate last by
construction, because the candidate it replaced held the largest kept hash.

The replacement is visible in the ledger only as the pool the definition
carries; the dropped real options are not padding and are not an error. A set
with fewer than five distinct real options still rejects the task.

For a multiple-choice task, `gold_answer` is the label. A label is a position,
not an answer: the answer value is the `candidate` the label denotes, and
`answer_evidence` records it. `05` validate and export release counts the
candidate, not the label, when it counts distinct answers.

The pool checks run at construction, on the pool:

| Check | Holds when |
|---|---|
| Pool size | At least five entries and at most seven, because the alphabet ends at `G`. Seven is the goal. |
| Correct choice | `gold_answer` is one of the pool labels, and the gold candidate is in the pool. |
| Answer space | Every `candidate` is a valid answer under `answer_format`: an entity of the same target category for identity, the same unit and release-precision projection for a number, the same frame for a coordinate, and the documented fields for a structured answer. |
| Distinctness | No two entries hold the same answer under `same_answer`. |
| Real candidates | Every entry comes from the penultimate answer candidate set. None is padding. |
| Description basis | An identity entry's `description_point` is the graph's `centroid` measurement of its subject; a non-identity entry's `distinguishing_facts` are typed geometric or construction facts from the graph, not free text. |
| Description identifies | Identity entries have distinct centroids at the release coordinate precision; no two non-identity entries share the same `distinguishing_facts`. |
| Description cleanliness | No description is a variable name or an internal identifier, and no description states the answer value. |
| Labels | Labels are contiguous from `A`, with no repeat. |
| P2 near-miss | Every near-miss fails at least one task clue or the answer step, and its `error_mode` is recorded (`DS-REQ-25`). |

The first nine rows are P0. The P2 row is deferred.

`04` renders the descriptions and checks the rendered choice block: one line per
pool entry, in the pool's order, with the pool's labels; the description text
distinct across entries; and no description stating the answer value. A mismatch
is a defect in the template or the renderer, not a reason to reject the task.

`04` renders an identity description from the entry's `description_point` with
`dataset.choice.fact.centroid`, one phrase per entry, then wraps it by
`dataset.choice.description`. It renders a non-identity description from the
entry's typed facts, one fact phrase per fact, joined with " and " in the
entry's recorded fact order, then wrapped by `dataset.choice.description`. The
fact phrase template is `dataset.choice.fact.<shape>`, where the shape is the
fact's check shape, exactly as a clue selects its template: the categorical
feature, the property predicate, the named or measured-angle relation, or the
provenance expression. A provenance fact's `provenance_label` comes from
`dataset.provenance.operation_label` or `.profile_label`, so both expression
kinds render. `03b` does not render prose and does not pre-render the
description. A fact with no template is a render-time task defect, not a
fallback to the fact's raw identifier.

`05` rechecks the released pool in the `choices` column: the entry count, the
labels, `same_answer` distinctness, that `gold_answer` is one of the labels, and
that the label's `candidate` is the answer in `answer_evidence`'s
answer-equivalent set. It does not recheck the construction facts, because the
release does not carry the graph.

### Choice-set shortcut

The option list can answer the last clue by itself. The pool is the canonical
penultimate set (`TG-8`), so every entry already satisfies every clue but the
last; the last canonical clue is the one that leaves the gold unique. `03b`
rejects a definition whose last clue is readable from the entry descriptions
with the `choice_set_shortcut` failure reason before the pool is persisted; the
rule is in
[`shortcut-resistance.md`](../../../../requirements/shortcut-resistance.md#choice-set-shortcut).
An earlier clue is not read against the options because every entry satisfies
it, so it does not select among them.

An identity entry prints the candidate's centroid point, so a last clue that is
a property threshold or range over X, Y, or Z, or an aggregation that takes the
extreme or order of the printed coordinates, is answered by the options. The
solver reads the answer from the options; it does not need the program, and for
an edge or vertex target it does not need the seam rule that removed a candidate
from the option list.

A non-identity entry prints the answer value, so an extreme over the answer's
own measurement is the largest or smallest option. A rank answer's entries print
ordinal positions, not the ranked measurement, so a rank clue is not exposed and
is not rejected by this rule. A property or aggregation over a measure the
entries do not print, such as an area property when identity entries print
centroids, is not a choice-set shortcut.

### Answer resolver

The resolver turns the bound target and the penultimate answer candidate set
into the answer value and its evidence:

```text
resolve_answer(answer_meaning, bound_target, answer_parameter, reference_set, penultimate_set)
  -> (answer_value, answer_evidence)
```

| Answer meaning | Answer value | Evidence |
|---|---|---|
| Identity | The entity the whole answer-equivalent set shares. | The set and the binding. |
| Volume | The volume of the bound solid state, or of the region the bound feature adds or removes. | Kernel volume of the solid state or region. |
| Area | The area of the bound face or CadQuery profile. | Kernel area. |
| Length | The length of the bound edge. | Kernel length. |
| Distance | The smallest `distance` between the bound target and any member of `reference_set`; a single-member set supplies that member. It is the measured residue row or the derived vertex/straight-edge predicate (`DS-REQ-41`). | The `distance` measurement row for that pair, or the derived rule and its primitive references. |
| Angle | The derived angle for the form the definition names, with the convention in `graph-content.md`. | The derived rule and its primitive references. |
| Rank | The target's 1-based position in the penultimate answer candidate set, ordered by the declared measurement and direction. | The ranked set, each member's ordering measurement, and the target. |
| Count | The number of entities in the bound set: `face_count` on a solid state, `edge_count` on a face, and `selected_count` on a CadQuery selector result. | The integer measurement row. |
| Membership | Inside or outside, from the point probe. | Probe classification. |
| Position | The declared point: face area centroid, edge length centroid, vertex point, added/removed material center of mass, or solid state center of mass. | Kernel point or graph centroid. |
| Extent | The minimum and maximum corner of the bounding box in the program frame. | Graph bounding box. |
| Material change | The signed volume or count the bound operation adds or removes. | Signed volume change or feature count. |
| Topology change | The signed change in the declared category. | Topology change. |

Position on an edge is the length centroid of an open edge. A closed edge is
not a Position candidate: its closure point is arbitrary, and a kernel may split
it into arcs there, so the selected edge and its centroid move with the
representation (`DS-REQ-56`). The filter is in the Position answer candidate
set, not in the resolver: the graph keeps the closed edge and its centroid
measurement, and a Length, Identity, or Rank reading still uses them.

The `Area` row keeps a CadQuery profile because the resolver supports the
measurement, but it is not a constructible target reading: a CadQuery profile's
area is a program-construction shortcut (`DS-REQ-49`). The same applies to a
program-stated `CadQuery workplane state`. The path categories are withdrawn
(`DS-REQ-50`). A target category with no other accepted reading is a gap until
a shape-derived subject exists.

When the task is multiple choice, `gold_answer` is the pool label whose
`candidate` equals this answer value, not the answer value itself. The answer
value stays in `answer_evidence` and in `choice_pool`.

`reference_set` is the bound reference of the task's clue
([`task-structure.md` §2.2](../../../../requirements/task-structure.md#22-task-clue)),
and it is null for every meaning that declares no pair. A pair answer names the
clue it reads in `TaskDefinition.reference_clue_id`; the resolver resolves that
clue's `result.bound_entities` as the set. The clue ID is part of the definition
content and `definition_sha256`, so a definition cannot silently change which
clue supplied the set. It is not an answer parameter, and a pair answer with a
null `reference_clue_id`, or one whose clue bound no set, is rejected with
`answer_reference_missing`, not resolved. The answer evidence names the target,
the reference member the pair read, and the measurement row or, for a derived
predicate, the rule and its primitive references, so the answer is reproducible
from the artifact and the rule. The clue search constructs the chain and then
re-projects every candidate reference set as the pair answer; the pair
projection, not the target's default projection, decides cover and necessity
(`a-construction.md`).

`answer_parameter` is null for every meaning that declares nothing. It carries
the declared point kind for a position, the point for a membership, the category
for a topology change, the directed axis for a face–axis angle, and the ordering
measurement and direction for a rank (`DS-REQ-39`). A position answer's
parameter is `position_point` with a
`point_kind` — face area centroid, edge length centroid, vertex point,
added/removed material center of mass, or solid-state center of mass — not the
coordinates.
The coordinates come from the resolver and stay in `answer_evidence`; putting
them in the parameter would render the answer into the prompt. A material change
declares no parameter: its sign carries the direction, so a cut answers a
negative number.

The membership point is both the question parameter and the point the probe
classifies, bound once. `04` renders the question from `answer_parameter`, so it
does not parse the evidence to find the point.

P1 and P2 meanings get a row when their implementation scope is built. The
resolver never guesses: a missing target or a missing graph measurement rejects
the task rather than producing an approximate answer.

### Membership answers

A membership answer is computed by `is_inside(solid_state, point)`. The point
comes from a point probe in the graph (`graph-content.md` section 2.2); the task
definition copies its coordinates and its classification, so `03b` never needs a
kernel. The answer is inside or outside. A point within the geometric clear-case
margin of the face surface is not used, because "on the boundary" is a third
case that the binary answer cannot express. The classification is measured
evidence and records the point, the solid state hash, and the classifier.

### Rank answers

A rank answer is a position, not a reduction. The clues identify the target, and
the answer is the target's 1-based position in the **penultimate answer
candidate set**: the set the last target-identifying clue found. `03b` ranks
that set by the declared measurement and direction, so the answer lies between 1
and the set size and the ranked set holds 2–10 entities. The question names the
set ("of the faces that remain before the last clue") and the order, so every
input is stated. The answer is never a rank of the whole final state: with
several clues that set is larger than the ranked set, and ranking it asks for
work the clues did not require (`task-structure.md` section 2.2). The last clue
is not an aggregation on the answer's own ordering measurement: that clue would
select the target by the scalar the answer orders, so its ordinal and the
penultimate set's size would state the answer position without reading the
shape. An aggregation on another measurement may identify the target, because
the answer's ordering measurement is still unstated.

The answer parameter is `rank`, carrying the ordering measurement and the
direction. The evidence names every ranked member and its ordering measurement,
so the position is reproducible without the chain; the answer-equivalent set is
the identified target, because the rank is one answer rather than one answer per
ranked member. A rank clue that narrows a set to a set (for example, "keep the
top 50% by area") is deliberately not supported and is rejected at construction.

### Answer evidence

`answer_evidence` is one typed record:

| Field | Meaning |
|---|---|
| `evidence_kind` | `measured` or `derived`, from `graph-content.md` section 4.3. |
| `evidence_rule` | The rule that produced the answer. |
| `evidence_refs` | The graph entity, relation, and measurement references the rule used. |
| `answer_equivalent_set` | The final possible-answer set: one entry per remaining candidate, with its subject and its answer. |
| `point_probe` | The point, its classification, the solid state reference, the distance to the nearest face, the classifier, and the margin it was tested against. Null unless the answer is membership. |

`answer_equivalent_set` is stored so answer uniqueness can be rechecked from the
definition alone, without the graph. The release does not carry the full set; it
carries `answer_equivalent_count` and `answer_equivalent_answer`. Both the
entries and the shared answer are exact values; equality is their projection at
the release precision under `same_answer`. An identity answer
requires exactly one entry, and a rank answer does too, because the rank is one
answer for the identified target rather than one answer per ranked member. An
entry's subject is a `node_id` for an entity target and the measurement name for
a scalar target.

### Answer equality

`same_answer(left_answer, right_answer)` is the comparison used for answer
uniqueness and for scoring (`DS-REQ-15`). It is not a margin; it is canonical
equality at the release precision. The exact answers are compared through their
projection, so two exact values that project to the same canonical text are the
same answer.

| Answer meaning | `same_answer(left_answer, right_answer)` |
|---|---|
| identity | the two answers are the same entity |
| volume, area, length, distance, angle | same canonical string at the release precision |
| count, rank | same integer |
| membership | same label: inside or outside |
| validity | same boolean |
| position | same point at the release precision, component by component |
| extent | same minimum and maximum corner at the release precision |
| CadQuery workplane state | same origin and frame at the release precision |
| material change | same added and removed volume at the release precision |
| topology change | same face, edge, and vertex counts, and the same changed set |

The precision comes from the answer format and the release convention:

| Answer format | Precision |
|---|---|
| integer, count, rank | exact integer equality |
| number, coordinate, bounding box | canonical projection, 4 significant figures |
| yes or no, membership, validity | label equality |
| structured object | componentwise under the same rules |

## Open questions

None.

## Resolved questions

- **Q1.** *Resolved 2026-12-01.* P1 keeps the centroid-only identifier: a pool
  whose identity entries share a centroid stays rejected by `choice_pool_valid`,
  and an entry does not gain a second property. The owner accepts the measured
  2.4% of identity rows as de minimis, and the construction route for those
  rows, if one is ever needed, is the multi-step reference (`P1-W7`), not an
  expanded option description. `04`, `prompt-templates.md`, and the `03b` test
  contract already carry the centroid-only description, so this resolution
  changes no other contract.
