# Task structure

**Status:** draft, 2026-10-21. This document defines how a CAD-QA task is
described. It replaces the flat task list in the PRD.

This document owns the task vocabulary and the task-level reading of the graph.
The graph entity, relation, and measurement kinds are defined in
[`graph-content.md`](graph-content.md); this document does not repeat their
closed value sets. The prompt that renders a task is defined in
[`prompt-content.md`](prompt-content.md).

A **task** is one dataset instance: a CadQuery program, a task target, a set of
task clues, and one answer. A **question** is only the interrogative sentence in
the prompt; it is not the whole task (`DS-REQ-02`).

## 1. Why a flat list is wrong

The previous list mixed several different things:

- "Direct lookup" described task reasoning step count.
- "Give a coordinate" described an answer format.
- "Measure a distance" described a measurement.
- "Follow a chain" described a chain of task clues.
- "Locate by property" described how the task target is found.

Those are not peers. Treating them as one list makes some tasks look
similar when they are not, and hides gaps.

A task is a combination of separate dimensions. Once the dimensions are
separate, every task can be described precisely, and the dataset can be
checked for real coverage instead of counting labels.

Each value below has a priority. P0 values are required for the first release,
P1 values strengthen it, and P2 values are optional. Priority is implementation
order for that input; it is not a task label. A task that uses a later-priority
value belongs to a later release scope, not to a different task category.

## 2. The dimensions of a task

### 2.1 Task target

The task target is the entity or value the task asks about.

| Task target category | What it is | Priority |
|---|---|---|
| CadQuery program | The program as a whole. | P1 |
| Operation | One modeling call in the program. | P2 (`DS-REQ-54`) |
| Feature | The modeling feature an operation creates or changes. | P1 |
| Solid state | The shape after an operation, including the final shape. | P0 |
| Face | A face of a solid state. | P0 |
| Edge | A B-rep edge of a solid state, excluding a seam edge. | P0 |
| Vertex | A B-rep vertex of a solid state, excluding a pure seam endpoint. | P0 |
| Edge endpoint | One end of an edge. | P1 |
| CadQuery profile | The two-dimensional shape a sketch draws. | P0 |
| CadQuery workplane | The frame a sketch or feature is built on. | P1 |
| Region | The material a feature adds, or the material it removes. The prompt calls an added region **added material** and a removed region **removed material**; it never uses the graph noun (`DS-REQ-47`). | P0 |
| CadQuery selector result | The entities a CadQuery selector actually selected. | P1 |
| Scalar value | A measurement instance whose value is the answer. The subject need not be unique. | P1 |

The `Priority` column is the priority of a category as a task target. It is not
the graph-input priority in [`graph-content.md`](graph-content.md) section 2: a
CadQuery program is a P0 graph input because every graph entity belongs to one,
and a P1 task target because a question about a whole program ships later.

An edge or vertex target is never a seam of a curved surface. A **seam edge**
is an edge with one adjacent face: the kernel stores the seam of a periodic
surface as one edge rather than two. A **pure seam endpoint** is a vertex on a
seam edge whose other incident edges all lie on that seam edge's single face:
the vertex exists only because the periodic surface's parameterization closes.
These are representation artifacts, not geometry. A clue never names one, and a
target, a reference set, and a narrowing count hold the other B-rep edges and
vertices. The filter applies where the candidate set is built, so a reference
and a count read the same set (section 2.2). Every other B-rep edge and vertex
is a candidate; in particular, a vertex where a fillet joins the solid stays a
candidate. A vertex where the seam meets an edge outside the seam's face is a
genuine junction and stays a candidate too; a hole boundary tangent to a rim is
the worked case. A pure seam endpoint is excluded even when it is a singular tip
of one face: a full cone's apex has no other incident edge, so it is a pure seam
endpoint and is not a target. The rule is deliberately conservative, because a
tip cannot be told from a smooth pole such as a sphere's pole without a
local-geometry measurement the graph does not carry.

A **closed edge** is an edge whose start and end are the same point: the closure
of a periodic curve, such as a full circle. It is not a seam edge, because it
bounds two faces rather than one. A closed edge stays an edge candidate for
`Length`, `Identity`, `Rank`, and every clue and reference, but it is not a
`Position` candidate. A Position answer reads one B-rep edge's length centroid,
and the kernel may place the closure point anywhere or split the closed curve
into arcs there, so the selected edge and its centroid move with the
representation. `03b` filters a closed edge out of the Position answer candidate
set, and an aggregation over a centroid coordinate therefore cannot select one
(`DS-REQ-56`). The graph keeps every closed edge and its `is_closed` attribute.

#### A target survives program normalization

CADEvolve prunes an operation or a CadQuery selector with no dataflow consumer,
so the program pool never keeps an unused CadQuery selector or a dead
operation. A target, the operation that produced it, and the CadQuery selector
that selected it are candidates only when they are on the dataflow that produces
the final shape or a measurement the task reads. A task about a construct the
pool prunes is unrealistic: it describes a program the dataset cannot contain,
so the target is not a candidate. This is why the
`cadquery-selector-result-count-pocketed-box` record is rejected:
`selected = result.faces()` feeds nothing.

A task has exactly one task target category. If the answer is a measurement
taken from an entity, the entity is the task target and the measurement is the
answer. The task target category is not the answer format.

In P0 a value answer records the entity as the target. The answer-equivalent set
may hold several entities that share that answer value (`DS-REQ-15`), and the
kept definition binds the first witness in stable candidate order (`DS-REQ-35`).
The scalar value row is defined but deferred to P1: a scalar target enters when
a question names a measurement whose subject is not an entity category
(`DS-REQ-42`).

A state that an earlier operation produced is not a candidate. The candidate set
is the entities of the target category in the bound state scope, and `DS-REQ-08`
fixes that scope: the final state in P0, one named intermediate state in P1, the
pair in P2. A task never chooses among the states the program passed through.

A candidate must be able to carry the answer meaning. An entity with no value
for the meaning's measurement is not a possible answer, so the possible-answer
set is the entities of the target category in the scope that can carry the
answer, not every entity of the category. This is the set `03b`'s
`answerCandidates` builds and the set `possible_answer_count` counts.

A feature target's `Volume` answer is the volume of the region the feature
`adds_material` or `removes_material`. The region carries the volume; the
operation's `Volume change` is the operation's `Material change` answer and
is not a feature measurement. A feature question names `the target feature`
and says added or removed material; the feature kind and its region make the
answer unique (`DS-REQ-48`).

A target is identified, not narrowed. The question names the target category and
the state scope; a P0 shape entity is an entity of the final solid state
(`DS-REQ-08`), and the prompt states that scope once in its fixed frame
convention (`prompt-content.md` §1.1). The final solid state itself is named
`the final solid state`; every other category keeps the `the target <category>`
shell. A 0-clue task is constructed only when the category has exactly one
candidate in that scope, so the phrase determines the target
([`03b` construction](../implementation/pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md)).
A category with several candidates needs a task clue; it cannot be a 0-clue
task.

A condition that removes candidates is a task clue. It is numbered, counts as a
task reasoning step, and never appears in the question. A category with one
member is not a clue reference: a clue reference is a set reduced by the clue,
not a set that happens to have one member (`DS-REQ-29`). The target phrase is
different: it identifies the one entity the question is about, and that binding
always resolves to exactly one entity. A scope that holds one candidate
therefore identifies the target without a condition.

A scalar target is a measurement instance: a subject, a measurement, and a
value. The subject may be an entity or a solid state. The candidate set is every
instance of the declared measurement in the state scope. A task clue narrows the
instances by constraining the subject or the measurement value. The answer is
the measurement value, and instances that share it are answer-equivalent, so the
subject need not resolve to one entity.

A count is a stored measurement such as `face_count`, `edge_count`, or
`vertex_count` on a solid state. A count over an arbitrary set that is not a
stored measurement is not a scalar target in P0.

### 2.2 Task clue

A task clue is one numbered list item in the prompt that states a condition the
answer must satisfy. A task clue is not a hint and not an example. It is a
condition that can be checked against the graph.

Every task clue has one of these clue types:

| Task clue type | What it says | Priority |
|---|---|---|
| Property | The task target has a measurement with a stated value or range, or a categorical feature with a stated value. | P0 |
| Relation | The task target stands in a named relation to another entity, or in a measured angle to one. | P0 |
| Comparison | The task target's measurement compares to a reference measurement. | P0 |
| Aggregation | The task target is the extreme or the rank of a set. | P1 |
| Provenance | The task target was created by an operation or uses a CadQuery profile. | P1 |

A provenance clue is single-valued: it names one operation or one CadQuery
profile, has no clue reduction form, and binds no reference set. It names an
operation by its method, or a CadQuery profile by its CadQuery profile kind; it
never cites a program line or an operation order. A set-derived provenance, such
as "the operation that created the faces from clue 2", is not a reference form:
it would derive a set of creating operations from the referenced set, which
traverses from it rather than reading it. Q10 does not admit that step: a named
reference set is read, not traversed, so a set-derived provenance does not ship.

A property clue has one of two shapes:

- a **measurement** — a number with a unit, compared with a comparator: area,
  length, distance, angle, volume, volume change, topology change, a
  centroid coordinate, or perimeter (P1). A direction is measured as the angle
  between the outward normal and a program axis (`DS-REQ-30`); it is not a
  categorical value. A count is not a property clue: it is an answer meaning
  (`DS-REQ-45`);
- a **categorical feature** — a closed value compared for equality. Both
  categorical features apply to a face. Their values and meanings are defined in
  [`graph-content.md`](graph-content.md) section 2.1 and are not repeated here:
  the face surface kind, and the position as the bounding-box extremes the face
  touches. Position is set-valued, because several coplanar faces may touch one
  extreme. A direction is not a categorical feature; it is measured above.

A relation clue has one of two shapes:

- a **named relation** — a relation from [`graph-content.md`](graph-content.md)
  section 3, such as `adjacent_to` or `has_edge`;
- a **measured angle** — the `Angle` measurement between the target and a
  reference, with a comparator and a threshold. Parallel and perpendicular are
  renderings of 0 or 180 degrees and 90 degrees (`DS-REQ-36`), not separate
  relations.

A measured-angle relation is one condition, not a relation combined with a
property.

A task clue narrows through geometry or through an earlier task clue. It does
not resolve its target by a pre-registered unique name whose result is
independent of the candidate set; that is a lookup, not a reasoning step. A
computed selection, such as the third from the left or the largest, may leave
one entity because the one is derived from the set.

An extreme aggregation measures the target's remaining set by one per-entity
scalar the target category carries: a feature's added- or removed-material
volume (`DS-REQ-48`), a face's area, or an edge's length. The feature metric is
the volume of the region the feature adds or removes, not the operation's
signed `Volume change`. A rank is a computed selection with a
declared order. It orders the candidate set by one **ordering measurement** and
one **direction**. The ordering measurement is a single per-entity scalar of
the target category: `area` on a face, `length` on an edge, or a `centroid` X,
Y, or Z coordinate on a face, an edge, or a vertex. A count, a pair measurement,
a tuple such as topology change, a volume change, and orientation do not order a
rank. The direction is `largest` or `smallest`, and the ordinal is 1-based.

The ordering measurement and direction are declared in the clue or the
question, so every input is stated. A set has no order of its own: program
order, creation order, and path order are not rank orders. The program-order
phrase for an operation is a reference form, not a rank order.

A rank **clue** reduces the target's remaining set to exactly one entity. A
rank **answer** reports a position instead: the clues identify the target, and
the answer is the target's 1-based position in the **penultimate answer
candidate set**, the set before the last target-identifying clue. The last clue
identifies the target; the rank is read in the set that clue found, so the
answer is between 1 and that set's size. The question names the set ("of the
<category plural> that remain before the last clue") and the declared order. A
rank answer never orders the whole final state: with several clues that set is
larger than the ranked set, and ranking it asks for work the clues did not
require. The last clue is not an aggregation on the rank answer's own ordering
measurement: that clue would select the target by the scalar the answer orders,
so its ordinal and the penultimate set's size would state the answer position
without reading the shape. An aggregation on another measurement may identify
the target, because the answer's ordering measurement is still unstated.

Construction chooses the `(ordering measurement, direction, ordinal)` triple. A
triple is admissible only when the ordinal selects exactly one entity and the
adjacent values in the sorted order clear the clear-case margin
([`graph-content.md`](graph-content.md) section 4.2). Among the admissible
triples, construction prefers the largest minimum adjacent gap and balances the
measurement and direction across tasks; the chosen triple is recorded in the
clue and its evidence. A set with no admissible triple produces no rank task: it
is not truncated to fit and it gets no secondary tie-break. A rank clue uses the
ordinals second through fifth from the declared direction, because the first
ordinal is the extreme aggregation. A rank answer reports an ordinal from 1 to
the ranked set's size. A ranked set holds between two and ten entities.

A rank step never narrows a set to a set. A condition such as "keep the top 50%
of the faces by area" is a set-to-set rank filter; following several such
intermediate sets is deliberately not supported. It is representable, but it is
too difficult for an LLM to solve reliably, so the constructor rejects the task
rather than emitting it. A rank clue selects one entity; a rank answer reports
the target's position in the penultimate set.

A task clue with a reference is also described by its **clue reduction form**:
how the reference set is reduced from the entities of the graph. A clue with no
reference has no form; a property clue is one, because it is about the target
alone.

| Clue reduction form | Reference | Priority |
|---|---|---|
| `filtered` | The entities of a category that satisfy conditions. | P0 |
| `selected_in_earlier_clue` | The set an earlier task clue left. | P0 |
| `named_reference_set` | The set a declared named reference set holds after its clues. | P1 |
| `aggregated` | A set reduced to one entity by an extreme or rank. | P1 |
| `cross_state` | The before/after solid state pair. | P2 |

All five reduce a set; none creates one. The reference is a set, not a single
entity. A relation or comparison is true when at least one member of the
reference set satisfies it; a clue states "every" only when it says so. A
reference is not free: its conditions are task reasoning steps (section 2.5).
An inline reference states one condition and adds one step to the clue that
names it. A reference to an earlier clue's set adds none, because that clue
counted the condition already. A named reference set's declaration condition
adds one step and each set clue adds one, so a named set with `c` conditions
adds `c` steps; a read of the set adds none, because the set's conditions are
already counted. A named reference set's set clues are separate task clues and
count as their own steps. A reference set of a category uses the target
category's candidate definition: an edge or vertex reference holds no seam
artifact, and a narrowing count over the reference counts that same set.

Not every clue type can carry every reduction form. These combinations cannot
exist, so no task uses one:

| Combination | Why it cannot exist |
|---|---|
| property with any form | A property clue is about the target alone and has no reference. |
| comparison with `selected_in_earlier_clue` | The set an earlier clue left makes the comparison the ordering predicate "not the maximum" (or, for `gt`, "not the minimum"); that is a P1 aggregation clue, not a comparison clue. |
| aggregation with `aggregated` | That is an aggregation over an aggregate, and it is written as two clues. |
| `selected_in_earlier_clue` at task reasoning step count 1 | It needs an earlier task clue. |
| `named_reference_set` at task reasoning step count 1 | It needs at least one set clue, so the task has more than one step. |
| `cross_state` in P0 and P1 | It needs a second solid state, and P0 and P1 use the final state only (`DS-REQ-08`). |

A comparison task clue compares the target with a filtered reference set
(`DS-REQ-07`). Its metric is a measurement a property clue may state, so a
count is not a comparison metric either (`DS-REQ-45`). If the reference set has
several members, the clue is read
existentially unless it says "every remaining entity". It does not compare with
the set an earlier clue left: with that reference the existential reading says
only that the target is not the maximum, and the "every" reading says it is
below the minimum, so the clue is ordering and belongs to P1 aggregation. A
named reference set is a different reference: it is declared and narrowed on its
own, so a comparison with it is an ordinary comparison, not a comparison with
the target's earlier set.

A task clue states one condition. A list item that combines a named relation
with a property is two task clues and is split into two list items; a
measured-angle relation is already one condition.

A multi-step reference is not a task clue type. It is the P1 form of a task that
binds one or more **named reference sets** in addition to the target: sets that
are not the task target, each narrowed by its own task clues and read by later
task clues. Each set clue and each target clue is one task clue and one task
clue step, and a clue's reference conditions add their own steps (section 2.5),
so a multi-step reference can exceed the one-hop limit of a relation clue. It
still has exactly one target and one answer.

**Named reference sets.** A multi-step reference task binds one or more named
reference sets in addition to the target. A named reference set is a set of
entities that is not the task target: it is declared in the prompt with a label,
a category over the bound state, and one defining condition, narrowed by its own
task clues, and read by later task clues or the answer step. A later clue may
read the set directly or reduce it by an extreme or rank; the reduction is the
`aggregated` reference form with the named set as its base. An aggregated read
orders the set by its category's size scalar — a face set by area, an edge set
by length — because the reference phrase states the direction and the ordinal
but not the measurement. A vertex set has no size scalar, so an aggregated read
of one does not exist (Q12). It never becomes a target, and the task never asks
for it.

A named reference set is declared before the target clues run, as `DS-REQ-08`
binds the state scope before them. The declaration names the label, the
category, and one condition, so it is a named `filtered` reference: its base set
is the entities of that category in the state scope that satisfy the condition.
The declaration is not a task clue, but its condition is a reference condition
and one task reasoning step, like the one condition a filtered reference states.
In the prompt, a named set is one clue chain. The chain opens with the
declaration condition because the set is undefined before it; each set clue then
narrows it (`prompt-content.md` §4.3).
Labels are `R1`, `R2`, and so on, in declaration order.

A **set clue** is a task clue whose subject is a named reference set rather than
the target. It uses the clue types and wording of a target clue, read against
the set; a provenance clue is single-valued and never narrows a set (Q7). Each
set clue must strictly shrink its set: a condition that leaves the same members
is not a set clue. A set with no set clues is a filtered reference under a
label; construction uses the plain filtered form when the reference is read
once. A set with `c` conditions therefore contributes `c` task reasoning steps:
its defining condition, which is not a task clue, and each set clue, which is
one. A read of the set adds no further step, because the set's conditions are
already counted. A
task may bind several sets, but they are independent bases: a set clue narrows
the set it names and does not read another named set, and one clue reads one
set. That exclusion is deliberate, not a gap: reading one set from another is
the first step toward a set-to-set join, so it is a separate contract. The flat
form keeps the typed model local: a set clue's reference is an ordinary
reference until that contract lands.

A later clue or the answer step names a set by its label: `face R1`. When it
must say which version of the set it reads, it also cites the last set clue that
narrowed it: `the face R1 from clue <n>`, where the number is the presented item
number (`prompt-content.md` §4.3). The reference form is
`named_reference_set`, and the set is read existentially, like any reference.

A named reference set is read, not traversed. A reference resolves or measures a
member of the set; it does not derive another set from it. A set-derived
provenance, such as "the operation that created face R1", is not a reference
form and does not ship with a multi-step reference (Q7).

A target clue narrows the set of possible answers: it leaves fewer candidates
than it found. A set clue narrows its set the same way. A condition that does
not narrow is not a task clue. The canonical term for the condition is **task
clue**.

Narrowing is local to the clue's position in the chain and does not make the
clue necessary. Every task clue must also be **necessary**: removing it and
running the remaining clues in order must leave at least two distinct answers,
or change the answer (`DS-REQ-34`). Distinct answers are compared with
`same_answer` at the task's precision (`DS-REQ-15`), so an answer-equivalent set
is one answer and not two. A clue that passes neither test is redundant: the
task is shortened by dropping it, never kept at its length to reach a task
reasoning step count. Removing a clue that a later clue refers to by
`selected_in_earlier_clue` changes that reference set, which is the case the "or
change the answer" half covers. A set clue is necessary only when removing it
changes the final answer: a set that shrinks without changing what a later clue
or the answer step reads is redundant.

A necessary clue needs a wrong answer that survives every other clue; otherwise
removing the clue already leaves one answer. In a task whose references are
conditions, each target clue therefore consumes one distinct wrong answer. A
candidate set with `m` distinct answers supports at most `m - 1` target clues. A
reference condition does not narrow the target candidate set, so it consumes no
wrong answer and adds a step without changing that bound. The step count of a
chain is its target clues plus its reference condition steps plus the answer
step when the answer is a value, so it can exceed `m` while the target's clue
chain stays within `m - 1`. A later clue that refers to an earlier clue's set is
the exception: removing the clue changes that set, and the "or change the
answer" half applies.

A set clue does not narrow the target candidate set, so it does not consume one
of the target's `m - 1` steps. It is bounded by its own set: the defining
condition and each set clue must remove at least one member, so a set that holds
`s` members after its defining condition supports at most `s - 1` set clues.
That is why a multi-step reference can exceed the bound the target's distinct
answers set.

In P0 that set is the task target, and a task has one. P1 adds named reference
sets (defined above): a set that is not the target itself, narrowed by its own
clues, and read by later clues. A set's members may include the target: the set
is a reference the task reads, not a filter on which entity the target can be.
The clue already records the set it narrowed and how far it narrowed it, so the
addition is a declaration and a binding rather than a new clue contract.

A clue that names a reference also **binds** it. The bound set is the reference
the clue evaluated, and the answer step may read it: a pair answer — `Distance`,
or `Angle` between two entities — takes the distance, or the angle, between the
bound target and the nearest member of that set, so a set with several members
still yields one number and a set with one member supplies that member. An angle
to a program axis reads the axis the clue already names, not a set. The binding
never becomes a target, so the task keeps one target. An ordinary bound
reference is read-only: no later clue narrows it. A named reference set is the
declared exception, defined above. A pair answer whose task binds no reference
is not generated.

A task may also need a **task answer step** after the task target is identified,
such as reporting the volume of the selected solid state. A task answer step is
not a task clue and is not written as one. It belongs in the harness's answer
instruction, not the dataset prompt.

### 2.3 Answer format

The answer format is what the LLM model must return.

| Answer format | What the LLM model returns | Priority |
|---|---|---|
| Multiple choice | One label from a short list of choices. | P0 |
| Number | One finite numeric value. | P0 |
| Integer | One whole number. | P0 |
| Yes or no | One boolean value. | P0 |
| 3D coordinate | One point. | P0 |
| Bounding box | One minimum corner and one maximum corner of an axis-aligned bounding box. | P0 |
| Structured object | One small object with named fields. | P1 |

The answer format is independent of the task target and the task clue. A task
about a face can have a multiple-choice answer, a coordinate answer, or a
bounding-box answer.

### 2.4 Answer meaning

The answer meaning is what the answer is about, independent of how it is
returned. The answer format says "number" or "boolean"; the answer meaning says
"volume" or "membership" (`DS-REQ-12`).

| Answer meaning | What it describes | Priority |
|---|---|---|
| Identity | Which entity is the answer. | P0 |
| Volume | The volume of a shape, or of the region a feature adds or removes (P1 for a feature target). | P0 |
| Area | An area. | P0 |
| Length | A length. | P0 |
| Distance | A distance between two entities or a point and an entity. A vertex or straight-edge pair is derived; a pair with a face or a curved edge is measured by the kernel (`DS-REQ-41`). | P0 |
| Angle | A derived angle between two planar faces, two straight edges, or a planar face and a directed program axis; P1: a curved edge. Two faces use outward normals, two straight edges the acute angle between the lines. A curved face has no single outward normal, so it is not an angle target or reference; a cylindrical face's axis is not an angle operand (Q13). It is a derived predicate, not a stored measurement row (`DS-REQ-39`). | P0 |
| Count | A number of entities. | P0 |
| Rank | A position in an ordered set. | P1 |
| Membership | Whether a point is inside the solid state. Points within tolerance of a face surface are not used. | P0 |
| Position | A point location in space, declared by the question: a face centroid, an edge length centroid, a vertex point, an added/removed material center of mass, or a solid state centroid. | P0 |
| Extent | The minimum and maximum corners of the axis-aligned bounding box. | P0 |
| CadQuery workplane state | The frame of a CadQuery workplane: origin, local x direction, and normal, all in the program frame. | P1 |
| Material change | Material added or removed, as a signed volume or count. A cut answers negative. | P2 (`DS-REQ-54`) |
| Topology change | A change in face, edge, or vertex counts. The question declares the category; the answer is the signed delta for that category. | P2 (`DS-REQ-54`) |
| Validity | Whether a shape is valid. | P2 |

Position, membership, topology change, and a face–axis angle declare a parameter
in the question: the declared point kind for a position (face centroid, edge
length centroid, vertex point, added/removed material center of mass, or
solid-state centroid), the point for a membership, the category for a topology
change, and the directed axis for a face–axis angle. A position parameter is a
point kind, not coordinates; the coordinates are the answer. The parameter is
part of the task definition and the answer evidence, not a convention the
resolver picks. A material change declares no parameter; its sign carries the
direction.

The answer meaning is not the answer format. A volume can be returned as a
number; a membership result can be returned as yes or no; an identity is
returned as a multiple-choice label; a position can be
returned as a 3D coordinate; an extent can be returned as a bounding box.

#### 2.4.1 Answer meaning and the graph

An answer meaning is not a graph measurement; it is the task-level reading of
one. The graph element that supplies each meaning is fixed here so the two
vocabularies cannot drift. The measurement definitions are in
[`graph-content.md`](graph-content.md) section 4.

| Answer meaning | Graph element | Declared parameter |
|---|---|---|
| Identity | The task target binding. | none |
| Volume | `Volume` of a solid state or region, or of the region a feature adds or removes (`DS-REQ-48`). | none |
| Area | `Area` of a face or CadQuery profile. | none |
| Length | `Length` of an edge. | none |
| Distance | `Distance` between the bound target and a clue's bound reference set, measured or derived (`DS-REQ-41`). | none |
| Angle | `Angle`, a derived predicate (`DS-REQ-39`). | the directed axis for the face–axis form; none for a pair |
| Count | `Count`, or a stored count such as `face_count`. | the counted entity kind |
| Rank | A 1-based position in a reference set ordered by one measurement and one direction. Derived by the task, not a stored measurement. | the ordering measurement and direction |
| Membership | The `is_inside` predicate on a solid state. | the point or point probe |
| Position | `Centroid` of the task target entity or solid state. | face centroid, edge length centroid, vertex point, added/removed material center of mass, or solid state centroid |
| Extent | `Bounding box`. | none |
| CadQuery workplane state | `CadQuery workplane frame`: origin, local x direction, and normal. | none |
| Material change | `Volume change`. | none; the sign carries add or remove |
| Topology change | `Topology change`. | face, edge, or vertex |
| Validity | `Validity`. | none |

`Rank` orders a reference set by one ordering measurement and one direction;
section 2.2 fixes the measurement set, the direction words, and how
construction avoids a tie. `Position` on an edge reads the edge centroid, which
is the length centroid and coincides with the midpoint only for a straight edge.
A curved edge's Position answer is that length centroid, and the question names
it as one. A closed edge is not a Position candidate: its start and end are the
same parameterization point, so the kernel can split it into arcs and move the
length centroid of the selected edge (`DS-REQ-56`). A closed edge still has a
Length reading, which is the length of the full edge.

An answer meaning is a graph reading, not a construction lookup. A subject whose
only available reading is its own program construction is not a task target: a
CadQuery profile's `Area` or `Perimeter` and a
program-stated CadQuery workplane's frame are program-construction shortcuts. A
target category with no other accepted reading is a gap until a shape-derived
reading exists; a clue does not rescue it (`DS-REQ-49`,
`shortcut-resistance.md`).
A feature's added or removed material volume is a magnitude; the operation's
`Material change` is the signed effect, and the two are never interchanged
(`DS-REQ-48`). The operation target and its signed volume, topology, and area
deltas are P2 (`DS-REQ-54`); P1 reads the material magnitude through a feature
or region target, and a signed operation area change remains a P2 candidate
(`DS-REQ-51`).

### 2.5 Task reasoning step count

Task reasoning step count is the number of task reasoning steps a task requires
(`DS-REQ-16`). A step is one condition the solver must establish, not one clue
statement:

- **Task clue step**: applies one task clue — a target clue or a set clue — and
  reduces the set of possible answers, or narrows a named reference set the
  answer depends on.
- **Reference condition step**: establishes one condition a clue's reference
  states. An inline reference states one condition and contributes one step.
  A named reference set's declaration condition is one step and each set clue is
  one, so the set contributes `c` steps for `c` conditions; reading the set adds
  none. A reference to an earlier clue's set adds none, because that clue
  counted the condition.
- **Task answer step**: produces the answer once the task target is identified.
- **Task reasoning step**: a task clue step, a reference condition step, or a
  task answer step.

The step count is the number of task clue steps plus the number of reference
condition steps plus one if the task needs a task answer step. For example:

- A task that names the target and asks for its volume has one task answer
  step, so step count 1.
- A task with one property clue and a count answer has one task clue step and
  one task answer step, so step count 2. A property clue is about the target
  alone and has no reference, so it adds no reference condition step.
- A task with one relation clue whose reference is a filtered set, and an area
  answer, has one task clue step, one reference condition step, and one task
  answer step, so step count 3.
- A task with a two-condition named reference set, one target clue reading it,
  and a count answer has one target clue step, two reference condition steps
  (the declaration and the set clue), and one task answer step, so step count 4.

The step count is computed from the actual task solution sequence, not from a
label. The lowest step count in the release is 1; there are no 0-step tasks
(`DS-REQ-11`).

The thesis release targets step counts 1 through 10 (`DS-REQ-26`). Steps 1
through 5 are P0; steps 6 through 10 are P1 and enter the release only when the
6–10 release gate in the dataset PRD section 6.1 passes. If the release gate
fails, the release is 1 through 5 and every result names that range.

## 3. There are no task types or task patterns

The dataset is not organized into task families, task types, or task patterns.
There is no fixed set of question shapes to instantiate. A task is produced by
choosing a task target, a set of task clues, and an answer format from the CAD
graph.

Enumerating every combination of target, clue type, answer meaning, answer
format, and task reasoning step count would be limiting and useless: it would
ask an engineer to write logic for each possible combination. The generator
composes these dimensions instead (`DS-REQ-03`).

The task's properties are recorded for different reasons:

| Property | Role |
|---|---|
| Task target category | Coverage and release diversity |
| Task clue type | Coverage and balance |
| Clue operation | Balance target mix at each task reasoning step count |
| Clue reduction form | Coverage in P0; balance target in P1 |
| Answer meaning | Coverage and balance |
| Answer format | Coverage and balance |
| Task reasoning step count | Coverage and mix across task reasoning step counts |
| Uniqueness rule | Quality |
| Geometry requirement | Quality |

Those properties do not create separate generation paths. A new combination of
properties does not require a new code path.

Coverage and balance are checked **at each task reasoning step count**
(`DS-REQ-17`), not only over the whole release. A global target may not be met
by concentrating a value at one task reasoning step count. The technical
specification records a **task reasoning step support table** that states which
values can occur at each step count.

## 4. Describing a task

A task description must be precise enough that two people would build the same
task from it. It must state:

- the task target category;
- each task clue in order, with placeholders for sampled values;
- the answer format;
- the answer meaning;
- the task answer step, if any;
- the task reasoning step count;
- the uniqueness rule;
- the geometry requirement.

For example, a measure task is described like this:

```text
Task target: a face of the final solid state.
Task clue 1: the target face is adjacent to a face facing +z.
Task clue 2: the angle between the target face and a face facing +x is 90 degrees.
Task clue 3: among the faces that satisfy task clues 1 and 2, the largest.
Answer: the area of the target face, as a number.
Task reasoning step count: 6 (three task clue steps, two reference condition
            steps, and one task answer step). Clues 1 and 2 each name a filtered
            reference, so each adds one reference condition step; clue 3 reads
            the set an earlier clue left and adds none.
Uniqueness: the three task clues leave exactly one face, and the largest area is
            achieved by exactly one of them. Otherwise the task is rejected.
Geometry requirement: at least one task reasoning step (a task clue step, a
                    reference condition step, or the task answer step) depends on
                    the built shape, not only on the program text.
```

This is a task description, not an example. The directions, the face
descriptions, and the area value are chosen when a task is built. A task that
does not satisfy the uniqueness rule is not generated.

## 5. Coverage

Coverage is checked at each task reasoning step count and per release
implementation scope. The first release checks P0 values; later releases add P1
and P2 values. For each step count in the release, the dataset must contain:

- every task target category supported at that task reasoning step count;
- every task clue type supported at that task reasoning step count;
- every clue reduction form supported at that task reasoning step count, for
  task clues that carry a reference;
- every answer meaning supported at that task reasoning step count;
- every answer format supported at that task reasoning step count;

A **task reasoning step support table** records which values the constructor
produced at least one valid definition for at each step count, and a reason when
it produced none. The table is derived from the constructor over the coverage
fixture set; it is not authored as an independent input, and it is not a
description of what the task grammar permits. It is a run artifact, versioned
with the generator; the checked-in expected table is the reviewed oracle, and
the release records the produced table's schema version and hash.

Support is an observation. A value the constructor can produce but no fixture
shows is not required by a release, and that is the cost of having one
implementation instead of a second description of the grammar. The fixture set
follows the vocabulary: a new value adds a fixture, or a row that names the
missing capability.

Support is separate from implementation priority. A value deferred to P1 or P2
has no row in the P0 table, and that is not a gap in the current release. A
value in the release implementation scope that a fixture supports and the
release omits is a gap.

Coverage is reported at each task reasoning step count and per dimension. Global
coverage is the union of the task reasoning step count reports; it does not
replace them. A value that appears only at step count 5 does not cover step
count 2.

## 6. Balance

Balance is also checked at each task reasoning step count and per release
implementation scope. The release-level targets remain, but they may not be met
by concentrating a value at one task reasoning step count. A release balances
only the values it implements.

| Dimension | Coverage at each task reasoning step count | Balance at each task reasoning step count | Release balance |
|---|---|---|---|
| Task target category | Every supported category appears. | None; coverage only. | No category above 25% of tasks. |
| Answer format | Every supported format appears. | Between half and twice its conditional release share. | Each format 5-25% of tasks. |
| Answer meaning | Every supported meaning appears. | Between half and twice its conditional release share. | Each meaning 1-10% of tasks. |
| Clue type | Every supported clue type appears. | Between half and twice its conditional release share. | No clue type above 25% of task clues. |
| Clue operation | Every supported operation appears. | Between half and twice its conditional release share. | The weighted operation mix at each task reasoning step count. |
| Clue reduction form | Every supported form appears. | Between half and twice its conditional release share. | Equal share among the supported forms. |

Answer format and answer meaning shares are over tasks. Clue type shares are
over task clues, because one task can contain several task clues. Clue
operation shares are over clue-operation occurrences: one task applies every
operation its clues carry, including a reference predicate, and the conditional
release share is the owner weight normalized over the operations the step
supports. The weighted share replaces the equal-share default for this row; the
half-to-twice range still applies to that share. The release check for this row
is deferred in the 2026-12-02 generator cut: until it lands, the mix is enforced
in fill and selection and reported from the definitions, not by `05`.

The numbers in this table are the defaults. The release instance is the root
`balance.yaml`, which records the policy that produced a release.

Clue reduction form is coverage-only in P0. Its P1 balance target is an equal
share among the supported forms, and the row is in the table above.
Coverage-only is a concession, not a good property: coverage guarantees that
each supported form appears, not that the forms are usefully mixed, so a release
can concentrate one form and still pass.

The balance check for clue reduction form is still computed in P0 and reported
without blocking. If a supported form falls below a quarter or above four times
its conditional release share, the imbalance is severe and balancing is promoted
into P0 for that release: the release is rebalanced, or the miss is recorded
with its reason. The quarter and four-times bounds are provisional and tuned
with the first release.

The **conditional release share** of a value at a task reasoning step count is
its share among the values supported at that step count, not its share of the
whole release. This makes the check possible when a step count supports only
some values. For example, if `identity` is 5% of the release and is supported at
step count 1, it may not become more than 10% of step count 1 tasks.

Absolute release percentages are not used for one task reasoning step count
because support sets differ. If step count 1 supports only two answer formats,
requiring every format to be 5-25% of step count 1 tasks would make the targets
impossible to satisfy. The conditional share compares like with like.

A step count with zero or one supported value for a dimension is coverage-only
for that dimension; there is no mix to balance. If half of a value's conditional
release share is less than one task, one task satisfies the lower bound.

Task target categories are not percentage-balanced at each task reasoning step
count because their availability differs by step count. The release-level 25%
cap prevents one task target category from dominating the whole dataset.

Coverage and balance at each task reasoning step count can conflict, for example
when an answer format can express only a few answer meanings. A conflict is
reported with the affected values; it is not resolved by silently dropping
coverage.

## 7. What a task is not

- An answer format alone, such as "coordinate task".
- A measurement alone, such as "volume task".
- A task target alone, such as "face task".
- A task reasoning step count alone, such as "task with a task reasoning step
  count of 3".

Those are properties of a task. A task must state the task target, task clues,
answer format, answer meaning, and task reasoning step count that tie them
together.

## 8. Open questions

- **Q11.**
  *Which shape-derived reading closes the CadQuery profile cell?* The 2026-12-02
  review rejected the CadQuery profile area as a program-construction shortcut
  (`DS-REQ-49`). The path half is settled: the `Path`, `Path point`, and
  `Path segment` categories are withdrawn because a path is the program argument
  an operation consumes and nothing in the built shape proxies it (`DS-REQ-50`).
  A CadQuery profile still has a possible shape-derived form: the face the
  sketch becomes in the built shape. Whether that form is enough, or the
  category is withdrawn too, is the owner's call. The P0 and P1 matrices and the
  plan follow the answer.

- **Q12.**
  *Which scalar orders an aggregated reference over a vertex set?*
  `reference-forms.md` gives an aggregated reference over "the edges or
  vertices", but the reference phrase states only the direction and ordinal, not
  the measurement. A face set is ordered by area and an edge set by length; a
  vertex has no size scalar, and its centroid X, Y, and Z coordinates are not
  interchangeable, so "the second largest of the vertices in R1" has no single
  reading. The constructor therefore emits no aggregated read of a vertex set,
  and a vertex named set keeps its comparison reader. The owner decides whether
  an aggregated vertex read exists and, if it does, which scalar the phrase
  names; until then the view's vertex row is not exercised.

- **Q13.**
  *Should a cylindrical face's axis be an angle operand?* The current `Angle`
  forms read planar face outward normals, straight edges, and directed program
  axes. A cylindrical face has no single outward normal, and its axis is not a
  graph entity or measurement, so no task compares a hole's axis to a face or
  to `+z`. That omission is a known limitation, not a hidden prompt rule: a
  cylinder-axis angle would need a stored axis or direction primitive, a new
  angle form, and a phrase naming the axis. Whether the vocabulary adds that P2
  form is the owner's call; until then the face-angle convention states that a
  curved face is not part of an angle.

## 9. Resolved questions

- **Q1.** *Resolved 2026-10-21: Option C.* A comparison task clue may name both
  entities or refer to a set bound by an earlier task clue. Every reference set
  is either filtered from the graph or already bound by an earlier clue. A
  reference is a set; the clue holds when at least one member of it satisfies
  the comparison, and it states "every" only when it says so. Prefer a reference
  to an earlier clue for multi-step tasks and a filtered reference for a
  self-contained one-step task. This is the same composition pattern as
  BrowseComp: a later step can build on an earlier result without restating it.

  ```text
  The area of a face facing +z is larger than the area of a face facing -z.
  ```

  ```text
  1. The target face is a face facing +z.
  2. The area of the target face is larger than the area of every other face
     from clue 1.
  ```

- **Q2.** *Resolved 2026-11-25: record the entity.* A task that measures an
  entity records the entity as the target. The answer-equivalent set may hold
  several equal-answer entities, and the kept definition binds the first witness
  in stable candidate order (`DS-REQ-35`). A scalar target is defined but
  deferred to P1 (`DS-REQ-42`); no P0 task uses it. This keeps the prompt label
  on the entity category and avoids a target category that changes the release
  schema.

- **Q3.** *Resolved 2026-11-27: one target, one bound reference.* No P0 task
  narrows a second set. A clue's reference set is bound by its clue and may be
  read by a pair answer, and that is all the binding does: it never becomes a
  target and no later clue narrows it, so the task keeps one target. `Distance`
  and `Angle` read the bound set existentially, taking the nearest member, so a
  reference with several members still yields one number. The two-set join the
  previous generator used (`parameterized_<target>_reference_<...>_distance` and
  `..._spatial_relation_chain_extreme` in
  [`../../_archive/implementation_status.md`](../../_archive/implementation_status.md))
  stays P1 or P2: it needs a step that narrows a set which is not the target,
  and that step is still undecided. The question names the bound reference; it
  cites the clue by category only when that category identifies one set, and
  otherwise names the reference phrase
  ([`prompt-content.md`](prompt-content.md#3-question)).

- **Q4.** *Is a CadQuery workplane a task target category in the first release?*
  *Resolved 2026-11-28: P1.* As a target it supports an identity answer, which
  is a multiple-choice label, or the `CadQuery workplane state` answer at P1: an
  origin, an x direction, and a normal that the program already states. Neither
  one reads the built shape, so the task is close to reading comprehension and
  counts against `R-4`. A frame derived from a face could carry a shape
  condition, but no phrase names one, and a named frame is the program's frame
  in almost every case, so naming it selects everything. The fair answers are
  about the frame — where its origin lies, how its normal is oriented, and how
  far it sits from another frame — and none is expressible today.
  `CadQuery workplane state` carries the origin, local x direction, and normal,
  and the P1 question template names all three components. The 2026-11-28
  reading used a CadQuery workplane whose frame the program states — a named
  workplane such as `XY` or `YZ`, or an explicit `cq.Plane` with `xDir` and
  `normal` — because a face-derived workplane's local x direction is a CadQuery
  construction choice rather than a program fact. *Amended 2026-12-02:* the
  program-stated frame is rejected as a construction-only shortcut. The frame is
  stated by the program text, so its origin, x direction, and normal are read
  with zero geometry and zero clues (`shortcut-resistance.md` gold review,
  `DS-REQ-49`). *The accepted P1 form is a face-derived CadQuery workplane.* A
  `workplane()` call on a face — `top.workplane()`, or the same call with a
  `centerOption` — is a face proxy: its frame is measured from the built face,
  with the CadQuery workplane's measured origin, its measured local x axis, and
  the face normal. The face is identified by the usual face clues, so the
  CadQuery workplane inherits the face candidate set and step machinery. A
  face-derived CadQuery workplane is created directly on a face
  (`faces(...).workplane()`), including a `centerOption` that chooses the face's
  origin; a CadQuery workplane whose `origin` or `offset` argument moves the
  frame is program construction, not this form. The frame is shape-derived
  because it is measured from the built face, and the local x direction is the
  measured CadQuery workplane axis, not a program literal. The task still has to
  pass the structural shortcut floor: the CadQuery workplane's dependency chain
  is the chain of the face it is derived from, so a face-derived CadQuery
  workplane on a single primitive is still a one-operation task. Face-derived is
  a shape dependency, not extra depth. The target phrase and the
  `CadQuery workplane state` answer apply to this form; `P1-W6` constructs it,
  and the missing artifact is a face-derived gold record. The program-stated
  form stays rejected. `Position` has no CadQuery workplane origin parameter,
  and `Angle` covers two faces, two edges, or a planar face and
  a program axis, with no CadQuery workplane scope. The row therefore leaves P0;
  P1 carries the face-derived form with the `CadQuery workplane state` answer
  and its question template (`DS-REQ-42`, `DS-REQ-49`).

- **Q5.** *Is a count a clue?* *Resolved 2026-11-29: no.* A count can narrow,
  so the question is not whether it can remove a candidate but whether it earns
  what a clue type costs. It does not: on the pool's programs a count is usually
  constant across the candidate category, and where it narrows it duplicates an
  existing clue, while a clue type owes a verified golden record and a coverage
  cell at every task reasoning step count (`DS-REQ-42`). `Count` stays an answer
  meaning, and `clue-list.md` has no count row by design (`DS-REQ-45`).

- **Q6.** *Which direction words may a rank clue use, and does a set need a
  stated order?* *Resolved 2026-11-30: measurement-sorted, selectively chosen.*
  A rank orders its candidate set by one ordering measurement and one direction,
  both declared in the clue or the question. A set has no order of its own:
  program order, creation order, and path order are not rank orders, so every
  input to the task is stated. The direction words are `largest` and `smallest`;
  the ordinals are second through fifth for a clue and first through the ranked
  set's size for an answer; the ordinal is 1-based. The ordering measurement is
  a per-entity scalar: `area` on a face, `length` on an edge, or a `centroid` X,
  Y, or Z coordinate on a face, edge, or vertex. A count, a pair measurement, a
  tuple, a volume change, and orientation do not order a rank. Construction
  chooses the `(measurement, direction, ordinal)` triple, admits it only when
  the ordinal selects one entity and the adjacent values clear the clear-case
  margin, prefers the largest minimum adjacent gap, and balances the
  measurement and direction across tasks. A tie-degenerate set produces no
  rank task and gets no secondary order. A ranked set holds 2–10 entities.
  The clue, question, and `aggregated` reference strings are in
  `clue-list.md`, `prompt-content.md`, and `reference-forms.md`; the terms are
  in `glossary.md`. No aggregation template ships until P1 aggregation is
  implemented.

  **Revised 2026-12-03: the answer ranks the penultimate set.** A rank clue
  still selects one entity, but a rank answer reports the target's position in
  the penultimate answer candidate set, not in the whole final state. The last
  clue identifies the target; the answer is between 1 and the ranked set's
  size, and the set holds 2–10 entities. The question names the set, and the
  answer is never read from the whole final state. A rank clue that narrows a
  set to a set (for example, "keep the top 50% of the faces by area") is
  deliberately not supported: it is too difficult for an LLM, and the
  constructor rejects it.

- **Q7.** *May a provenance clue point at a second set?* *Resolved 2026-12-01:
  single-valued.* A provenance clue names one operation or one CadQuery
  profile; it has no clue reduction form and binds no reference set. A
  set-derived provenance, such as "the operation that created the faces from
  clue 2", is a traversal: it derives the creating operations of the referenced
  set, and the reference grammar reads a set without traversing from it. Q10
  settles the multi-step-reference contract without traversal, so a set-derived
  provenance does not ship; it would need its own decision. The
  face creator is already a derived
  reference-class label (`graph-content.md` §4.1), but `creates` still reaches
  only features and solid states. Read existentially, the set form is the
  single-valued clue when the set has one creating operation and a weak union
  when it has several, so it adds no discriminating power before the multi-step
  reference needs it.

- **Q8.** *Is a target vertex a geometric corner or any B-rep vertex?*
  *Resolved 2026-12-01: every B-rep vertex, except a pure seam endpoint.
  Refined 2026-12-04: only a pure seam endpoint is excluded; a seam endpoint at
  a genuine junction stays a candidate.* The
  owner accepted all B-rep vertices because the LLM model knows CadQuery and can
  reason about them, and a corner-style filter would also drop the vertices
  where a fillet joins the solid. The artifact to exclude is narrower: the seam
  of a periodic surface. OCCT stores a cylinder's seam as one edge with one
  adjacent face. A vertex on that edge whose other incident edges all lie on the
  same face is a pure seam endpoint: it exists only because the parameterization
  closes, so it is never a target, a reference, or part of a narrowing count. A
  vertex where the seam meets an edge outside that face is a genuine junction
  and stays a candidate; a hole boundary tangent to a rim is the worked case.
  The same rule applies to an edge target. `03b` derives the seam from the
  graph's `has_edge` and `has_vertex` relations, so the graph keeps every B-rep
  entity and only the candidate set filters. `04` states the seam rule in the
  conventions block before the program, and `05` refuses an edge or vertex
  release whose prompt omits it from that block (`prompt-content.md` §1.2). A
  degenerate or "bogus" face is not covered by this resolution: no face-quality
  rule exists, and the extractor rejects an invalid solid state rather than a
  single face.

- **Q10.** *May a task narrow a set that is not the target?* *Resolved
  2026-12-01: named reference sets, P1.* A task may bind one or more named
  reference sets in addition to its one target. A set is declared with a label
  (`R1`, `R2`, ...), a category over the bound state, and one defining
  condition, narrowed by its own set clues, and read by later target clues; the
  set never becomes the target and the task never asks for it, while a member of
  the set may be the target. The declaration is not
  a task clue but its condition is one reference condition step; a set clue is
  one task clue step, so a set with `c` conditions contributes `c` steps. The
  task's step count is its set clues plus its target clues plus its reference
  condition steps plus the answer step. A later clue names the set as `face R1`,
  citing the last
  set clue that narrowed it when the version matters. The set is read, not
  traversed: a set-derived provenance such as "the operation that created face
  R1" is not a reference form (Q7). This extends Q3: an ordinary bound reference
  stays read-only, and only a declared named set is narrowable. The sets are
  independent: a set clue does not read another named set, and relaxing that is
  a separate contract. A set clue is necessary only when removing it changes the
  final answer, and the `m - 1` distinct-answer bound counts target clues only,
  which is how a multi-step reference exceeds the one-hop and distinct-answer
  ceilings. Priority is P1; the constructor is `P1-W7`.

- **Q9.** *Does a 0-clue task have to name its target by a condition in the
  question?* *Resolved 2026-12-01: no; the question identifies the target and
  names its scope.* A condition that selects one entity is a hidden task clue:
  it narrows the candidate set without a numbered list item and without a task
  reasoning step, so it either breaks the step count or is only an
  identification. The constructor already refuses a 0-clue task whose category
  has more than one candidate (`03b` `searchCover`), so uniqueness is a
  construction invariant, not something the question must re-establish. The
  missing information was the state scope: the prompt did not say which solid
  state a face, edge, or vertex belongs to, and a solid-state question said
  `the target solid state` while the program had several states. The prompt's
  fixed frame convention now names the task's state scope; in P0 that is the
  final solid state, and a solid-state target is `the final solid state`.
  `UF-1` is withdrawn; `UF-2` is implemented.
  A 0-clue CAD feature-added region target is rejected as a construction-only
  shortcut; a CAD feature-removed region is not rejected by the condition rule,
  but it still must not be a literal-answer shortcut, and the 0-clue
  removed-material volume record was rejected for that reason.
