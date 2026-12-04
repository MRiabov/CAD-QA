# Reference forms

**Status:** derived view, 2026-11-25. Every thing a prompt can mention, and the
phrases that name it. The rules are [`prompt-content.md`](../prompt-content.md)
sections 3 and 4 and [`task-structure.md`](../task-structure.md) sections 2.1
and 2.2; the copy is `generator/config/prompts.yaml`. This document owns no
rule.

Every placeholder that names a thing — `<target>`, `<category>`, `<operation>`,
`<CadQuery profile>`, `<reference>` — is filled from these tables.

A CadQuery workplane is the exception, and
[A CadQuery workplane](#a-cadquery-workplane) says why.

None of them is a bare name: each is a set reduced by the condition the phrase
states (`DS-REQ-29`), so "the cutBlind operation with depth 3" and "a face whose
area is greater than 10" are the same sort of expression.

A form appears under the release scope that defines it. P0 is the first release;
P1 and P2 are defined but have not shipped. `missing: …` means no phrase exists
at that scope, and the entry names what is absent.

**Reading the phrase column.** The determiner belongs to the quantified noun,
and it is chosen at render time from what that noun's description selects in the
program: `the` for exactly one element, the indefinite article (`a` or `an`, by
the first sound of the phrase) for a condition that selects several. The
examples use `a` because they are forms, not program text. A set bound by an
earlier clue is plural. A region reference is the exception: its determiner is
on the operation (`a CadQuery operation's ...`), so it states an existential
condition over operations and does not change with the region set's size
(`DS-REQ-47`). The target table is the question shell: it identifies the
category and the state scope, not a condition (see
[The task target](#the-task-target)).

## P0

### The task target

The question names the category and the answer meaning. It identifies the
target; it does not state a narrowing condition. A P0 shape entity is an entity
of the final solid state because the prompt's frame convention says so, and a
solid-state target is `the final solid state` (`task-structure.md` section 2.1,
`prompt-content.md` section 1.1).

| Category | Phrase | Example |
|---|---|---|
| Face | the target face | What is the area of the target face? |
| Edge | the target edge | What is the length of the target edge? |
| Vertex | the target vertex | What is the position of the target vertex? |
| Solid state | the final solid state | What is the volume of the final solid state? |
| Operation | the target operation | Which operation satisfies these conditions? |
| CadQuery profile | the target CadQuery profile | Which CadQuery profile satisfies these conditions? |
| CadQuery workplane | the target CadQuery workplane | What are the origin, x direction, and normal of the target CadQuery workplane? |
| Region | the target added material / the target removed material | What is the volume of the target removed material? |
| Feature | the target feature | What volume of material did the target feature remove? |

The `Operation` target phrase is P2 (`DS-REQ-54`); P1 expresses an operation's
material effect as a feature or region volume. The signed volume, topology, and
area deltas use this phrase when the operation target returns.

A seam edge, and a pure seam endpoint on one, is a kernel representation
artifact of a periodic surface and is not a task edge or vertex. A seam endpoint
that meets an edge outside the seam's face is a genuine junction and stays a
candidate. The edge and vertex prompts state the rule (`prompt-content.md`
§1.1), so the category phrase names the candidate set.

A target is identified by its category and scope, not by a condition. A task
with no clue keeps the shell; the prompt's frame convention fixes the state
scope, and `03b` construction emits a 0-clue task only when that scope holds one
candidate. A category with several candidates needs a task clue. A feature
target's volume answer is the volume of the region it adds or removes
(`DS-REQ-48`); the question says added or removed material. The final solid
state is the one target phrase that names its scope itself: `the final solid
state`.

Vertex, CadQuery profile, and Region are P0; the vertex record is verified, and
the CadQuery profile and region records are rejected because their answers are
computable from the program text, so both are gaps. A CadQuery profile's only P0
answer meaning is its area, a program-construction shortcut, so no CadQuery
profile task is constructible until a shape-derived reading exists
(`DS-REQ-49`). [`capability-coverage.md`](capability-coverage.md) records those
gaps. A Feature target is P1
([`DS-REQ-43`](../decisions.md#ds-req-43--feature-identity-and-the-provenance-clue-are-p1)).
A CadQuery workplane is a P1 target (`DS-REQ-42`). The accepted form is a
face-derived workplane: the frame is measured from the built face, and the usual
face clues identify the face. The program-stated frame is a construction-only
shortcut (`DS-REQ-49`). A gold record for the face-derived form is missing.

An identity answer is a multiple-choice label, so an operation target is
answered by choosing a label; a CadQuery workplane target would be too if a
fair geometric clue existed, but none does. The LLM model never writes a
variable name.

A scalar target is a measurement instance, not a phrase. The question still
names the subject's category ("What is the area of the target face?"), never
"the target measured value". In P0 a measurement of an entity records the entity
as the target, and no P0 task uses a scalar target (`task-structure.md` section
2.1).

A CadQuery workplane target is fair as a face-derived CadQuery workplane. Its
identity answer is not: a CadQuery workplane has no centroid description, so the
choice pool rejects it. The accepted answer is `CadQuery workplane state` on a
face-derived CadQuery workplane: the frame is measured from the built face, the
face is identified by the usual face clues, and the CadQuery workplane is a face
proxy.
The target phrase and the answer meaning apply to this form. The program-stated
frame is rejected (`DS-REQ-49`). The local x direction fixes the rotation about
the normal; it is not the program frame's `+x` by default.

### A face

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Face surface kind | a `<face surface kind>` face | a cylindrical face | the face surface kind has an adjective; `other` has none |
| Position | a face touching the `<position>` of the axis-aligned bounding box | a face touching the top of the axis-aligned bounding box | the face lies in that extreme plane |
| Direction, shorthand | a face facing `<axis>` | a face facing +z | the outward normal is along that axis |
| Direction, measured | a `<category>` whose outward normal is `<comparator>` `<value>` degrees of `<axis>` | a face whose outward normal is within 45 degrees of +z | the face is planar; the threshold sits between two candidate angles |
| Measurement | a `<category>` whose `<metric>` is `<comparator>` `<value>` | a face whose area is greater than 10 | one condition; the threshold sits between two candidate values |
| Centroid coordinate | a `<category>` whose `<metric>` is `<comparator>` `<value>` | a face whose area centroid X coordinate is less than 0 | one condition; the metric names the axis |
| Earlier clue | the faces from clue `<n>` | the faces from clue 1 | the clue is not the first |
| Operation that created it | — | — | `missing`: no reference phrase; only the provenance clue says "created by" |

### An edge and a vertex

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Measurement | an `<category>` whose `<metric>` is `<comparator>` `<value>` | an edge whose length is greater than 10 | one condition; the threshold sits between two candidate values |
| Earlier clue | the edges from clue `<n>` | the edges from clue 1 | the clue is not the first |
| Operation that created it | — | — | `missing`: no reference phrase; attribution is also documented for faces only |

A vertex target is reached by containment in P0 ("an endpoint of an edge whose
length is greater than 10") and by a measurement clue on its own centroid in P0;
no phrase names a vertex as a reference. A literal coordinate would be a lookup
rather than a condition, and the graph need not carry a vertex at exactly that
point.

### A solid state

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Final state | the final solid state | the final solid state | the final state only |

In P0 the final solid state is the only one, so a solid state target carries no
clue: the task is one answer step and the question asks for a measurement of the
final state. A measurement threshold cannot narrow it, because there is nothing
else to narrow it to.

### An operation

**Status:** P2 (`DS-REQ-54`). The forms below define the P2 operation target;
P1 reads the material magnitude through a feature or region volume.

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Method, indefinite | a `<method>` operation | a cutBlind operation | always |
| Method, definite | the `<method>` operation | the cutBlind operation | the program calls that method once |
| Method and argument | the `<method>` operation with `<argument>` | the cutBlind operation with depth 3 | the argument selects one |
| Place in the program | the `<method>` operation that appears last in the program | the box operation that appears last in the program | the program has a clear order |
| Feature it creates | — | — | `missing`: no reference phrase names a CAD feature |

The CadQuery workplane an operation runs on is not a discriminator. A program
has one named CadQuery workplane in almost every case, so the phrase would
describe the whole program rather than select an operation.

A phrase in this table refers to an operation; it does not assert one. No
predicate states the method, so a clue narrows an operation target by its
effects only: `volume change` and `topology change`. A signed operation
`area change` is a P2 candidate (`DS-REQ-51`).

### A CadQuery workplane

No reference form names a CadQuery workplane (`DS-REQ-32`). A program builds on
one named CadQuery workplane in almost every case, so "the XY CadQuery
workplane" selects the whole program rather than a set of candidates; a
face-derived or custom frame has no phrase at all. A CadQuery workplane is still
a graph entity and is named by the `uses` and `derived_from` relations.

A CadQuery workplane is a P1 target category (`DS-REQ-42`). The accepted form is
a face-derived CadQuery workplane: the target phrase
`the target CadQuery workplane` names the CadQuery workplane, and the usual face
clues identify the face it is derived from. The CadQuery workplane is a face
proxy, and its frame is measured from the built face. It is created directly on
the face; an explicit `origin` or `offset` argument is program construction, not
this form. No separate workplane reference phrase is needed. The program-stated
frame is rejected (`DS-REQ-49`).

### A CadQuery profile

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| CadQuery profile kind | a `<CadQuery profile kind>` CadQuery profile | a circular CadQuery profile | the CadQuery profile kind is one of the five with a noun |
| Measurement | a `<category>` whose `<metric>` is `<comparator>` `<value>` | a CadQuery profile whose area is greater than 10 | one condition |
| Unknown outline | — | — | `missing`: `other` has no noun, so a provenance clue cannot name that CadQuery profile |

### A region

The graph noun "region" is never rendered (`DS-REQ-47`). A region is named by
the material it is: **added material** for a positive material change,
**removed material** for a negative change. The AST feature kind is not the
sign; a `modify` such as a `fillet`, `chamfer`, `shell`, `split`, or
`intersect` that changes material is a region like any other operation
(`EX-36`).

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Target | the target added material / the target removed material | What is the volume of the target removed material? | the target's material sign is known |
| Reference, added | a CadQuery operation's added material | a CadQuery operation's added material whose center of mass Z coordinate is greater than 2 | one condition at most |
| Reference, removed | a CadQuery operation's removed material | a CadQuery operation's removed material whose center of mass Y coordinate is less than 52.5 | one condition at most |

The prompt's frame convention defines the two material words once: added
material is the material a CadQuery operation's result contains that the state
before it did not, and removed material is the material the state before it
contained that the result does not (`prompt-content.md` §1.1, `DS-REQ-47`).
A region is a candidate only when its operation's after state is the final
solid state or an ancestor of it. A tool body that no final state contains is
not a region candidate. The candidate set is every eligible region of the
requested sign; a reference states at most one condition over it, and the
condition is read existentially when the set has several members. A CadQuery
operation's removed material names one operation's material change, so the
condition is read per operation; it is not the union of every operation's
material, whose center of mass and volume are different quantities. A region
target asks for its volume or center of mass, and carries the narrowing
condition when no clue does (`task-structure.md` section 2.1).

A centroid of added or removed material is the **center of mass**, never a bare
"centroid"; a face uses **area centroid**, an edge **length centroid**, and a
vertex its own **X/Y/Z coordinate**. The qualification is part of the clue
sentence and the identity-choice option line, not only this table.

### A point

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Coordinate literal | `(x, y, z)` | Is the point (0, 0, 0) inside the final solid state? | a membership question; the point is the question parameter, and membership is point-in-solid-state only |
| Point as a distance endpoint | — | — | `missing`: a point literal is not a graph entity, so no stored pair row carries one. The derived distance predicate can read a point literal as a task parameter, but the reference form that names it is missing. The stored distances are between faces and edges only (`graph-content.md` section 4.1) |

### The reference side of a pair answer

A `Distance` or `Angle` answer needs no new reference form. It reads the
reference set of a task clue, which is one of the forms above. The question
names that reference. It may cite the clue by category ("an edge from clue 1")
only when the clue names one set of that category; when the target and the
reference share a category, it names the reference phrase instead. A named
reference set is named by its label (`face R1`), not by a category citation. The
pair's second side is the clue's reference, not a second condition.

### Not a form

A variable name, a graph identifier, "the top face", "the annular face". None of
these is a condition, so none narrows the candidates.

### Relations are not reference forms

A relation is asserted of the target, not used to name an entity: "The target
face is adjacent to a face facing +z". The other side of the relation is a
reference and is built from the tables above. A measured-angle relation is the
same: the target and the reference are the two endpoints of the derived `Angle`
predicate, and "parallel" and "perpendicular" are renderings of 0 or 180 and 90
degrees, not relation values.

`parallel_to` and `perpendicular_to` are not relations (`DS-REQ-36`). Three
facts about the relation table in [`graph-content.md`](../graph-content.md)
section 3.2 follow:

- `adjacent_to` connects a face to a face only. A face and an edge are never
  adjacent in the graph, so "a face adjacent to an edge" does not exist.
- Containment is a clue, not a reference: "The target edge is an edge of a
  cylindrical face." It reads with the target on the contained side, because the
  phrase is prepositional (`an edge of`, `an endpoint of`).
- `has_face` has no phrase. It would be true of every face in the bound solid
  state and would narrow nothing.

## P1

### An aggregated reference

An aggregated reference reduces an earlier clue's set to one entity. The form is
the same for a face, an edge, and a vertex; the noun is the set's category.

| Thing | Phrase | Example | Usable when |
|---|---|---|---|
| Extreme | the `<extreme>` of the `<categories>` from clue `<n>` | the largest of the faces from clue 1 | `clue_reduction_form=aggregated` with `aggregation_kind=extreme` |
| Rank | the `<ordinal> <direction>` of the `<categories>` from clue `<n>` | the second largest of the edges from clue 1 | `clue_reduction_form=aggregated` with `aggregation_kind=rank` |

The aggregated form is one reference, not a second condition: the base set is
the set an earlier clue bound, and the reduction names its measurement and
direction. The base clue's condition is counted there; the reduction adds one
reference condition step.

### A named reference set

A multi-step reference declares one or more named reference sets in a preamble
sentence and presents one clue chain per subject (`task-structure.md` §2.2,
`prompt-content.md` §4.3). A named set is narrowed by its own clues and read by
later ones; the task never asks for the set itself, and a set's members may
include the target.

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Preamble | `<set list> is/are a reference <category> and you need it/them to find the target:` | Face R1 is a reference face, and you need it to find the target: | the task binds the sets |
| Declaration | `<Category> <label> is a <category> whose <condition>` | Face R1 is a face whose area centroid Y coordinate is greater than 49.14 | the task binds the set; it opens the set's chain |
| Direct reference | `<category> <label>` | face R1 | a clue or the answer reads the set |
| Versioned reference | the `<category> <label>` from clue `<n>` | the face R1 from clue 3 | the set was narrowed by at least one clue |
| Aggregated reference | the `<extreme or rank>` of the `<categories>` in `<label>` | the second largest of the faces in R1 | a later clue reduces the set by an extreme or rank (`aggregated`); the reduction adds one reference condition step |

Each named set is one clue chain: the declaration defines it and opens the
chain, and each set clue narrows it. The label is `R1`, `R2`, ... in declaration
order. The declaration states the reference's one defining condition and one
reference condition step; each set clue adds another condition and one task
clue step. Numbering is continuous across the set and target chains, so a
versioned reference cites the presented item number. A named set is read, not
traversed: no phrase derives another set from it. A later clue may read the set
directly or reduce it by an extreme or rank; the reduction is the `aggregated`
reference form with the named set as its base.

A named set's direct and versioned phrases stay singular (`face R1`), because
the set is one named object even when it holds several members. The aggregated
phrase names the members, so it is plural: `the second largest of the faces in
R1`. The plural is not automatic; a member-level form must select the plural
category label, and the aggregated named-set reference is the only one today.

### The task target

The P1 target categories have a question phrase but no task yet.

| Category | Phrase | Example |
|---|---|---|
| CadQuery program | the target CadQuery program | Which CadQuery program satisfies these conditions? |
| Edge endpoint | the target edge endpoint | Which edge endpoint satisfies these conditions? |
| CadQuery selector result | the target CadQuery selector result | Which CadQuery selector result satisfies these conditions? |

The Path, Path point, and Path segment categories are withdrawn; their phrases
are not part of the release (`DS-REQ-50`). A CadQuery selector result phrase is
still a P1 gap.

### A face

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Extreme or rank | the `<extreme or rank>` of the faces from clue `<n>` | the largest of the faces from clue 1; the second largest of the faces from clue 1 | an `aggregated` reference; a rank names its ordering measurement and direction |

### An edge and a vertex

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Extreme or rank | the `<extreme or rank>` of the edges or vertices from clue `<n>` | the largest of the edges from clue 1 | the aggregated reference form above; the noun is the set's category |

### A solid state

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| After an operation | the solid state after `<operation>` | the solid state after the cutBlind operation that appears last in the program | one intermediate state, and the operation description follows the determiner rule |

A solid state is identified by the operation that produced it, so a second state
is nameable only when that operation is. Two `cutBlind` calls make "the solid
state after the cutBlind operation" ambiguous; the description needs an argument
("with depth 3") or the place in the program.

### A CadQuery selector result

| Thing | Phrase | Example | Usable when |
|---|---|---|---|
| CadQuery selector result | — | — | `missing`: P1 scope, no reference phrase |

## P2

### A solid state

| Form | Phrase | Example | Usable when |
|---|---|---|---|
| Before an operation | the solid state before `<operation>` | the solid state before the cutBlind operation that appears last in the program | the before side of a declared pair, and the operation description follows the determiner rule |

The before state is named by the operation it precedes, so the same determiner
rule applies.
