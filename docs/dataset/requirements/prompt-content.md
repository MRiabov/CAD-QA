# Prompt content

**Status:** draft, 2026-10-21. This document defines what the LLM model sees in
a CAD-QA prompt. It does not define how the prompt is rendered.

This document owns the prompt surface. The task dimensions it renders are
defined in [`task-structure.md`](task-structure.md); the graph values it words
are defined in [`graph-content.md`](graph-content.md). It links to both and does
not repeat their closed value sets.

## 1. Prompt parts

The prompt is delivered as the user message. It has one conventions block and up
to five parts, in this order:

1. **Conventions block**: the fixed frame and state sentences, plus
   every conditional convention sentence the task needs (section 1.1). It
   precedes the program text and is the only place the prompt states a
   convention.
2. **Program text**: the complete CadQuery program, unchanged except for
   normalization.
3. **Question**: the interrogative sentence that asks what to answer.
4. **Reference-set preamble**: one sentence naming the task's named reference
   sets, only when the task binds one. It follows the question in the same
   paragraph and says the task needs them to find the target (section 4.3).
5. **Task clues**: the conditions the answer must satisfy, in reasoning order.
   A task with no named reference set presents them as one numbered list. A task
   with named sets presents one clue chain per subject: one chain per set in
   declaration order, then one chain for the target, with numbering continuous
   across the chains (section 4.3).
6. **Choices**: a short list of multiple-choice options, only when the answer
   format is multiple choice.

No convention sentence appears after the program text. The seam
rule (section 1.2) and the CadQuery workplane definition used to be appended to
the question; they are convention sentences, so they belong to the block in item
1 like every other convention. A prompt that states a convention after the
program is a render defect, and `05` refuses a release that carries one.

The question is only the interrogative sentence; the task that contains it is
defined in [`task-structure.md`](task-structure.md).

The prompt does not contain the answer or any hidden identifier.

The prompt contains only what the task needs. The system prompt, the answer
instruction, and the submission format are harness policy: a harness adds them
from the answer metadata (`answer_format` and `answer_meaning`), and they are
not part of the dataset prompt (`DS-REQ-24`). The dataset card carries the
answer conventions a consumer needs.

### 1.1 Conventions block

**Rule.** Every prompt has exactly one conventions block, and it sits directly
before the program text. It always opens with the fixed direction and state
sentences below, then appends each conditional convention sentence in this table
only when the task needs it. A convention sentence is never placed after the
program text, after the question, in the clue list, or in a choice; a prompt
that repeats a convention or states it anywhere else is a render defect.

| Conditional sentence | Rendered only when |
|---|---|
| multi-body state | the bound solid state is a compound of more than one body |
| added and removed material words | the target category is region, or a clue reference, comparison reference, or binding carries a region sign |
| CadQuery workplane local x direction | the answer meaning is `CadQuery workplane state` |
| face-angle convention | the task has a face–face or face–axis angle clue or answer |
| material-volume sign | the answer meaning is `Volume` and the target is a feature or a region with a material sign |
| seam rule | the target category is edge or vertex (section 1.2) |
| answer-equivalent target | the answer-equivalent set holds more than one candidate |

A sentence whose condition does not hold is absent, not shortened, and no
conditional sentence ever restates the fixed frame or the question. The
sentences are joined in the table's order, one per line, directly after the
fixed line, so the whole block reads as one paragraph of conventions before the
program.

Every prompt states the direction and state conventions once, before the
program text:

> Directions use the program frame: +x is right, +y is back, +z is up. Faces,
> edges, and vertices are those of the final solid state.

The fixed sentence is part of the conventions block, not a per-task variant. It
is what makes a directional word in a task clue unambiguous: "top" is the face
at the maximum z, "front" is the face at the minimum y, and so on. The words
name the extremes of the axis-aligned bounding box of the solid state, never a
part name and never a sorted-by-area rank.

The state sentence names the scope the candidate set uses (`DS-REQ-08`). It is
rendered from `TaskDefinition.state_scope`: P0 binds the final state, so the
sentence says `the final solid state`. A later scope fills its own state phrase
and changes the definition, not the prompt layout. The question then does not
have to restate the scope.

The multi-body sentence is rendered when the bound state is a compound of more
than one body:

> The solid state is a compound of several disjoint bodies; its faces, edges,
> vertices, and measurements are those of the whole compound.

`03b` derives the condition from the graph: two faces belong to the same body
when a chain of `adjacent_to` relations connects them, because a solid's face
adjacency graph is connected and a compound's is not. The definition records
the result as `target_state_multi_body`, and `04` renders the sentence only
when it is true. The sentence tells the reader that the state is not one
connected body, so a measurement of the state covers every body in the
compound; it is a convention, not a task clue, and adds no reasoning step.

A CadQuery workplane-state task adds one sentence to the same conventions block,
after the state sentence:

> A CadQuery workplane's x direction is its local +x axis; its origin, x
> direction, and normal are in the program frame.

The sentence is rendered only when the task target is a CadQuery workplane (or
the answer meaning is `CadQuery workplane state`), so every other prompt keeps
the block above unchanged. It defines the local x direction; the program
frame's `+x` is not assumed. The question then names the three components
without restating the definition. The sentence is retained for the face-derived
workplane form; the program-stated form is rejected (`DS-REQ-49`).

A face-angle task adds one sentence to the same conventions block, after the
CadQuery workplane sentence and before the seam rule:

> An angle between two planar faces is the angle between their outward normals;
> an angle between a planar face and a directed program axis is the angle
> between the face's outward normal and that axis. Only a planar face has a
> single outward normal, so a curved face is not part of an angle between faces
> or between a face and an axis.

The sentence is rendered when the task has a face–face or face–axis angle clue
or answer. It defines what the angle reads, so a reader does not measure the
angle between a face plane and an axis or use a normal at a point on a curved
face. A curved face has no single outward normal (`graph-content.md` §2.1), and
the graph does not use a cylindrical face's axis as an angle operand. The
sentence is a convention, not a task clue, and adds no reasoning step. It is
scoped to face angles: an edge–edge angle uses the acute angle between the lines
and leaves the block unchanged.

**No program-line citations.** A prompt never cites a program line. A provenance
clue names an operation by its method or a CadQuery profile by its CadQuery
profile kind, and an intermediate state is named by the operation that produced
it, not by a line number. The program text is present only as the executable
program; the reader is not asked to count blank lines or resolve a multi-line
statement. A provenance label therefore reads like "the `cutBlind` operation" or
"a circular CadQuery profile", never "on program line 29".

**Material words.** A prompt that names a region target or a region reference
adds the material-words paragraph to the same conventions block:

> Added material is the material a CadQuery operation's result contains that the
> state before it did not; removed material is the material the state before it
> contained that the result does not. Example: from a state holding a 2 mm cube
> to a later state holding a 5 mm cube that contains it, the operation between
> them added 125 - 8 = 117 cubic millimetres of material.

The paragraph defines the two material words once, as a set difference, so `the
target added material` and `a CadQuery operation's removed material` read as
the geometry one operation adds or removes against the state before it, not as
the whole program or the final solid. The definition names the before and after
states instead of repeating the verb it defines, because "the material a
CadQuery operation adds" was circular. The reference's indefinite determiner is
on the operation, so a condition on the material's center of mass or volume is
read per operation, not over the union of every operation's material. The
example fixes the two states and shows the subtraction, so a reader sees that
added material is not the volume of the new body. It is rendered when the target
category is region or any clue reference carries a region sign; no other prompt
gains it. The target's sign selects the phrase, not the paragraph
(`DS-REQ-47`).

**Material-volume sign.** A `Volume` answer over added or removed material adds
one sentence to the same conventions block:

> The volume of added or removed material is a positive magnitude. Only a
> material change is signed: added material is positive and removed material is
> negative.

The sentence is rendered only when the answer meaning is `Volume` and the target
is a feature or a region with a material sign. It resolves the one ambiguous
sign case: a feature that removes material answers with a positive volume, while
the operation's `Material change` is negative (`DS-REQ-48`). Every other answer
meaning has no such ambiguity; a `Material change` or `Topology change` question
already says `signed change`.

**Answer-equivalent target.** A prompt whose answer-equivalent set holds more
than one candidate adds one sentence to the same conventions block:

> More than one candidate can satisfy the clues, and every one that does has the
> same answer. The target is one of them; give the answer for one target, not a
> total over all of them.

The sentence is rendered when `AnswerEvidence.AnswerEquivalentSet` holds more
than one entry, which construction permits only when every entry produces the
same answer (`DS-REQ-15`). It resolves the reading that the definite target
phrase names the whole matching set: the question asks for one target's
measurement, and a sum over every matching candidate is not that answer. The
target phrase stays definite and singular; the sentence says it binds one
representative. Two conical countersink faces with the same area are the case
that prompted the rule. The sentence is a convention, not a task clue, and
adds no reasoning step. `05` refuses a release row whose answer-equivalent count
exceeds one and whose conventions block omits it.

| Frame name | Word |
|---|---|
| `max_x` | right |
| `min_x` | left |
| `max_y` | back |
| `min_y` | front |
| `max_z` | top |
| `min_z` | bottom |

The graph stores the frame name; the prompt renders the word from this table.

### 1.2 Seam convention

The seam rule is one of the conditional convention sentences in the block of
section 1.1. It defines the task target category when the category word alone is
ambiguous. An edge and a vertex target need it: OCCT stores the seam of a
periodic surface as one edge with one adjacent face, and its pure endpoints,
and the LLM model cannot see which of the B-rep edges and vertices those are.
The rule the candidate set uses is:

> Assume a seam that a curved surface uses to close on itself is not an edge of
> the solid. For this CadQuery solid, a seam marks where the curved surface's
> parameterization closes: it is a representation artifact of the kernel that
> built the solid, never a candidate, a reference, or part of an answer.

The first sentence opens with "Assume" because it states a reading convention,
not a discovered fact about the solid: the B-rep has a seam edge, and the task's
candidate set treats it as representation rather than geometry. The second
sentence scopes the rule to this CadQuery solid and says what the seam is: the
kernel represents a closed periodic surface with a parameterization that closes,
so the seam is a representation artifact of that kernel, and another kernel may
represent the same curved surface differently. For this solid the seam is never
a candidate, a reference, or part of an answer. Without that consequence the
first sentence reads as a bare exclusion and leaves the reader to infer why the
entity is absent from every part of the task. The vertex
form says "vertex" in place of "edge", and a task picks the form by its target
category. The sentence is prompt copy in `prompts.yaml`, parameterized by the
target category label and its indefinite article. It is rendered in the
conventions block after the fixed frame and state sentences, never after the
question.

The seam rule is a convention, not a task clue: it does not narrow the candidate
set in the task reasoning sequence and does not add a task reasoning step. The
candidate set the graph exposes already excludes the seam edge and its pure
endpoints; a vertex where the seam meets an edge outside the seam's face is a
genuine junction and stays a candidate. The sentence tells the LLM model how to
read the same set. `05` refuses an edge or vertex release whose prompt omits it
from the conventions block.

## 2. Program text

The program text is shown as normal CadQuery code. It is not shortened,
rewritten, or explained by the prompt. The LLM model reads the program to
understand the construction.

The programs come from the CADEvolve dataset. The program text is the CADEvolve
code after normalization, exactly as supplied in the CADEvolve record. It is not
reformatted into the example style below.

The program text must be the same program that produced the answer. It must
not be replaced by a simplified description.

## 3. Question

The question is the interrogative sentence in the prompt. It always names the
task target category and asks what to answer. It identifies the target; it does
not state a narrowing condition and adds no task clue step (`DS-REQ-06`). A
shape entity is an entity of the task's state scope because the frame
convention names it (section 1.1); in P0 that scope is the final solid state,
and a solid-state target is named `the final solid state`.
A 0-clue task is valid only when its category has one candidate in the scope; a
category with several candidates needs a task clue.

Examples of a question:

- "What is the volume of the final solid state?"
- "What is the signed change in volume caused by the target operation?"
- "What volume of material did the target feature remove?"
- "What are the origin, x direction, and normal of the target CadQuery
  workplane?"
- "What is the axis-aligned bounding box of the final solid state?"
- "What is the shortest distance between the task target and the face touching
  the bottom of the axis-aligned bounding box?"

An extent question names the axis-aligned bounding box explicitly. It may ask
for the box itself or for its minimum and maximum corners, but it never says
just "bounding box" and never leaves "minimum and maximum corners" without
naming the axis-aligned box those corners belong to. The answer is measured in
the program frame, so a box in a rotated frame is a different object; the
qualifier is what fixes the reading.

A rank answer names the ranked set and the declared order in the question:
"Of the faces that remain before the last clue, what is the rank of the target
face when they are ordered by area from largest to smallest?" The set is the
penultimate answer candidate set, the set the last target-identifying clue
found; the ordering measurement and the direction are stated, and the ordinal
is the answer (`task-structure.md` section 2.2). A rank answer never orders the
whole final state; the question names the remaining set instead.

A `CadQuery workplane state` question names all three frame components: origin,
local x direction, and normal. The conventions block defines what the x
direction is; the question does not repeat the definition. The question is used
for a face-derived CadQuery workplane: a `workplane()` call on a face, whose
frame is measured from the built face. The frame is a face proxy — the measured
CadQuery workplane origin, the measured local x axis, and the face normal. The
face is identified by the usual face clues, so the CadQuery workplane target
inherits the face candidate set and step machinery. The program-stated frame
form — a named CadQuery workplane such as `XY` or `YZ`, or an explicit
`cq.Plane` with `xDir` and `normal` — was rejected on 2026-12-02 as a
construction-only shortcut, because its origin, x direction, and normal are read
from the program text with zero geometry (`DS-REQ-49`,
`shortcut-resistance.md`). The answer fields `origin`, `x_direction`, and
`normal` are dataset field names; they are not CadQuery API attributes.

A region target is asked as "the target added material" or "the target removed
material", chosen from the region's sign. The prompt never uses the graph noun
"region" (`DS-REQ-47`).

A feature target is asked as "the target feature". Its volume answer says
"added" or "removed" material, because the feature's answer is the volume of
the region it adds or removes; the prompt never uses the graph noun "region"
(`DS-REQ-47`, `DS-REQ-48`).

The question is not a task clue. It tells the LLM model what task target
category the answer is about and what to answer.

A pair answer reads the reference a task clue binds. The question names that
reference. It may cite the clue by category — "an edge from clue 1" — only when
the clue names exactly one set of that category; the category then identifies
the reference. A clue that narrows one category and binds the same category
names two sets of it, so a category citation cannot say which set it means; the
question names the reference phrase instead, such as "the face touching the
bottom of the axis-aligned bounding box". A named reference set is named by its
label: `face R1`, or `the face R1 from clue 2`. The question does not restate
the clue's condition. "Shortest" or "nearest" makes the reading unambiguous when
the bound reference set holds several members. A pair answer with no bound
reference is not rendered.

## 4. Task clues

A task clue is one condition the answer must satisfy. Every task clue
corresponds to one task clue step. A reference a task clue names states further
conditions, and each is a reference condition step (`task-structure.md` §2.5).
Task clues are numbered list items, not prose paragraphs. When a task binds
named reference sets, the numbered items form one clue chain per subject. A
chain defines its subject before it narrows it: a named set's chain starts with
its declaration condition, while the target is already defined by the question.

### 4.1 Task clue rules

1. One task clue states one condition. If a list item contains two conditions,
   split it into two task clues. A condition the clue's reference states is a
   reference condition step; it is not restated as a second task clue.
2. Task clues are ordered from broad to narrow. The order is the intended
   reasoning order. They are presented as numbered items (`DS-REQ-06`), in one
   list when the task binds no named set and in the subject chains of section
   4.3 when it does; the number is presentation, not a task reasoning step
   count. Every clue must also be necessary, so a later clue may not make an
   earlier one redundant (`task-structure.md` §2.2). A set clue appears before
   any clue that reads its set.
3. Each task clue must be checkable against the program and the shape it
   builds.
4. Each task clue must be understandable without internal terms.
5. A task clue must not name the answer.
6. A task clue must not say how many steps the task has.
7. A task clue must not use words such as `candidate`, `graph`, `node`,
   `relation`, `measurement scope`, or `selector result`. Say the thing in plain
   language.
8. A task clue must not say "first" or "last" unless the program has a clear
   order and the phrase is defined. Prefer "the operation that appears last in
   the program" or describe the operation by what it does.
9. A task clue must not repeat the program text. Refer to the entity the program
   builds, not to its variable name.
10. If the answer is a measurement of the task target, do not write that
    measurement as a task clue. It is the answer; the answer conventions state
    it.
11. A clue states a number without a unit when the answer conventions supply
    one; an angle clue says degrees.

### 4.2 Task clue types

The clue types and their meanings are defined in
[`task-structure.md`](task-structure.md) section 2.2. This table gives the
wording for each clue type; it does not redefine them.

| Clue type | Wording pattern |
|---|---|
| Property, measurement | "The task target has a <measurement> <comparison> <value>." |
| Property, measurement range | "The task target has a <measurement> between <min> and <max>." |
| Property, direction | "The angle between the outward normal of the task target and <axis> is <comparison> <value> degrees." |
| Property, categorical feature | "The task target is <face surface kind>." / "The task target touches the <position> of the axis-aligned bounding box." |
| Relation, named | "The task target is <relation> <other entity>." |
| Relation, angle | "The angle between the task target and <reference> is <comparison> <value> degrees." |
| Comparison | "The <measurement> of the task target is <comparison> the <measurement> of <reference>." A centroid names its measure: "area centroid", "length centroid", "position", or "center of mass". |
| Aggregation, extreme | "Among the remaining <categories>, choose the one with the <extreme> <measurement>." |
| Aggregation, rank | "Among the remaining <categories>, choose the one with the <ordinal> <direction> <measurement>." |
| Provenance | "The task target was created by <operation>." or "The task target uses <CadQuery profile>." |

A relation clue is a named relation or a measured angle. The measured-angle form
states the number; "parallel" and "perpendicular" are renderings of 0 or 180 and
90 degrees and are not separate relations.

A containment clue reads with the task target on the contained side: "The target
edge is an edge of a cylindrical face", or "The target vertex is an endpoint of
an edge whose length is greater than 10". The opposite direction, with the
container as the target, carries the same information and is a wording gap, not
a different clue: the relation is written "The task target is <relation> the
<other entity>", so its relation phrase is adjectival or prepositional
("adjacent to", "an edge of"). From the container side containment is a verb
("contains"), and that sentence has no frame yet.

A multi-step reference is a P1 task with one target and one or more named
reference sets: each set clue and each target clue is its own numbered list item
and one task clue step, and each named set's declaration condition is one
reference condition step. The sequence rule and the set declaration are in
`task-structure.md` section 2.2.

The placeholders are filled with real entities and measurements when a task is
built. A task clue is never a template with placeholder text left in it.

A categorical feature clue states equality, not a comparison. Position is
set-valued: "touches the top of the axis-aligned bounding box" is true of every
face that lies in that extreme plane, however many there are. The phrase names
the bounding box every time; "the top" alone reads as a part name. A direction
is not a categorical feature: the outward normal is continuous, so the clue
measures the angle to the axis it names and states the number.

A clue does not name a specific entity as "the top face"; a reference names a
set by a condition ("a face facing +z", "a cylindrical face") or by an earlier
clue ("the faces from clue 1"). A direction condition reads "facing <axis>" when
the angle is zero, and names the angle when it is not. A pair-angle relation
names the angle too; the renderer may use "parallel" or "perpendicular" when the
angle is 0, 180, or 90 degrees.

A reference may also state one measurement condition: "a face whose area is
greater than 10", or an angle: "a face whose outward normal is within 45 degrees
of +z". Exactly one condition is allowed, because a reference is one statement
and must be unambiguous on its own. A referenced entity that needs two
conditions, and so two steps of its own, is out of P0 scope. P1 handles it as a
named reference set, declared and narrowed by its own set clues
(`task-structure.md` §2.2 and Q10); it is not a second condition in one
reference.

A region reference is named by the material it is: "a CadQuery operation's added
material" or "a CadQuery operation's removed material", never "a region". It
accepts one condition, such as "whose center of mass Y coordinate is less than
52.5". The indefinite determiner binds the operation, so the condition is read
existentially over operations and per operation; "the material a CadQuery
operation removes" would front a definite mass noun that a reader can take as
the union of every operation's material.

A centroid is named by the measure it is: "area centroid" for a face, "length
centroid" for an edge, the vertex's own "X/Y/Z coordinate", and "center of
mass" for added or removed material or a solid state. A clue about added or
removed material never says bare "centroid": the sentence says "center of mass
X coordinate", so the reader does not have to guess whether the centroid is a
volume, area, or surface centroid (`DS-REQ-47`).

A reference may also be an `aggregated` reduction of an earlier set of faces:
"the largest of the faces from clue 1" or "the second largest of the faces from
clue 1" (P1). It is one reference, not a second condition. A rank reference
names its ordering measurement and direction, 1-based (`task-structure.md`
section 2.2).

A threshold is the narrowing strength, not a tolerance around an exact match.
For the angle, one degree selects the faces that really face that axis, 45
degrees selects a cone of them, and 90 degrees selects every planar face and is
therefore not a clue. A threshold sits between two candidate values, at least
the clear-case margin from each (`graph-content.md` section 4.2).

Every rendered noun phrase takes its determiner from the noun it quantifies:
`the` for exactly one element, the indefinite article (`a` or `an`, by the first
sound of the phrase) for a condition that selects several, and the plural for a
set bound by an earlier clue. No template supplies an article. A region
reference is the exception because its determiner is on the operation: "a
CadQuery operation's added/removed material" states an existential condition
over operations whatever the region set's size, and its condition follows as
"whose ...". "The material a CadQuery operation removes" would front a definite
mass noun, which a reader can take as the union of every operation's material,
so the condition would land on the union instead of one operation.

An operation, CadQuery profile, or CadQuery workplane description takes `the`
only when it selects exactly one element of its category in the program. Two
`cutBlind` calls make `a cutBlind operation` correct and
`the cutBlind operation` ambiguous; two circles do the same to
`the circular CadQuery profile`. Repeats are common: several boxes, several
holes, several cuts, several CadQuery profiles.

When the description alone does not select one, it has two ways out. It stays
indefinite, which narrows to every element that any match produced ("created by
a cutBlind operation", "built from a circular CadQuery profile"). Or it selects
one by a condition the LLM model can read: a stated argument ("the cutBlind
operation with depth 2") or its place in the program ("the cutBlind operation
that appears last in the program"). A description that cannot select one is not
used: the LLM model cannot tell which entity the clue means, so the clue is
unanswerable even though the definition points at one entity.

A description of a CadQuery profile names the CadQuery profile kind: circular,
rectangular, elliptical, polygonal, or slot. Every other 2D boundary has the
CadQuery profile kind `other`, which has no noun, so a clue that would have to
name it is not built; the constructor measures it instead: area in P0, and
perimeter in P1.

A prompt does not describe a CadQuery workplane (`DS-REQ-32`). A program builds
on one named CadQuery workplane in almost every case, so a phrase that names it
selects the whole program and narrows nothing; a face-derived or custom frame
has no phrase at all. A CadQuery workplane stays a graph entity, and the
`CadQuery workplane state` answer is defined for a face-derived workplane task;
the program-stated form is rejected (`DS-REQ-49`), and it is a P1 task target
(`DS-REQ-42`).

### 4.3 Reference sets (P1)

A multi-step reference declares its named reference sets in a preamble sentence
and then presents one clue chain per subject. The preamble follows the question
in the same paragraph. It names each set by its capitalized category and label
and says the task needs them to find the target. One set reads singular; several
read plural:

```text
What is the area of the target face? Face R1 is a reference face, and you need it to find the target:
```

```text
What is the distance between the target face and face R2? Face R1, edge R2 are reference faces, and you need them to find the target:
```

The predicate noun is the category of the first named set, singular for one set
and plural for several, so a face set reads `a reference face` or `reference
faces`. The target is not in the set list: only the named reference sets are
named there.

A named set is a reference, not a claim about which entity is the target: its
members may include the target, and a target clue may read the set the target
belongs to. The preamble therefore states the sets' role and makes no claim
about identity, so it stays true whether or not the target is a member.

The clue list is one clue chain per subject. A task with named sets has one
chain per set in declaration order, then one chain for the target. A chain
starts with a header naming its subject: the set's reference phrase without its
determiner, capitalized, followed by a colon (`Face R1:`); the target chain uses
the target phrase without its determiner (`Target face:`, `Final solid state:`).
The chain's numbered items are the conditions that define and narrow that
subject, in reasoning order. A named set is not defined until its declaration
condition runs, so that condition is the chain's first item; each set clue
follows it in canonical order. The target is already defined by the question and
the conventions block, so its chain begins with its first target clue. A target
chain with no target clue is omitted.

Numbering is continuous across the chains, in presentation order. A clue that
cites an earlier condition uses the presented number: in the example below the
second set clue is item 3, so a reader says `the face R1 from clue 3`, not
`from clue 2`. When the task binds no named set, the prompt keeps one flat
numbered list with no headers.

```text
Face R1:
1. Face R1 is a face whose area is greater than 30.
2. Face R1 has an area less than 150.
3. Face R1 has an area greater than 60.

Target face:
4. The target face is adjacent to face R1 from clue 3.
5. The area of the target face is greater than 100.
6. The area of the target face is less than 180.
```

The declaration is not a task clue, but it defines the set and is one reference
condition step. It states the reference's one defining condition, exactly like a
filtered reference; each set clue is one task clue step and narrows the set
further. A set with no set clues is a filtered reference under a label; its
chain holds only the defining condition. A set with `c` conditions therefore
contributes `c` task reasoning steps. Labels are `R1`, `R2`, and so on, in
declaration order. The sets are independent: a set clue does not read another
named set.

A set clue is worded like a target clue, with the label in place of "the task
target":

- "Face R1 has an area greater than 10."
- "Face R1 is adjacent to a face facing +z."
- "The area centroid Y coordinate of face R2 is greater than 49.14."

A later clue or the answer step names the set by its label: `face R1`. When it
must name a version, it cites the last set clue that narrowed it: `the face R1
from clue <n>`, where the number is the presented item number. The label takes
no article; the sentence supplies `the` when it cites the set. A named set is
never the target, so the question still names the target category.

A named set is one named object, so its direct and versioned phrases are
singular (`face R1`, `the face R1 from clue 3`) even when it holds several
members. When a later clue reads the set as a set of entities rather than as one
named object, the sentence names the members in the plural with `in <label>`:
`the second largest of the faces in R1`, `the largest of the edges in R2`. The
plural is a property of that member-level reading, not of the set label: the
default named-reference phrase stays singular and does not become plural
automatically, so a new member-level reference form must select the plural
category label explicitly. The aggregated named-set references are the only
such form today; a direct read keeps `face R1`.

## 5. Multiple-choice choices

When the answer format is multiple choice, P0 and P1 require:

- at least five choices, with seven as the goal;
- labels `A`, `B`, `C`, and so on;
- the correct choice present;
- every choice a valid answer in the same answer space: same task target
  category for identity, same unit and precision for numbers, same frame for
  coordinates, and the documented fields for structured answers;
- for identity choices, describe each by its centroid at the stated coordinate
  precision (the area centroid of a face, the length centroid of an edge, the
  position of a vertex, the center of mass of added or removed material or a
  solid state), never by a variable name or an internal identifier; reject the
  task when two choices share a centroid at that precision;
- every choice unique;
- no choice description saying that it is correct or explaining how to select
  it;
- every choice a real candidate from the construction, not padding;
- a deterministic order.

P2 adds examiner-style distractor quality (`DS-REQ-25`):

- every distractor is a plausible near miss, not random padding;
- every distractor fails at least one task clue or the answer step;
- the generator records why each distractor is wrong.

A choice is not padding. For P0 and P1, if there are not enough real candidates
to fill the minimum, the task is not generated. For P2, if there are not enough
plausible distractors, the task is not generated.

## 6. Answer conventions are not prompt content

The dataset prompt does not state the answer format, an example of its syntax,
or how to submit an answer. Those are harness policy (`DS-REQ-24`): a harness
builds its answer instruction and submit tool from the row's `answer_format` and
`answer_meaning`. The prompt does state the content conventions a solver needs
to read the task unambiguously: the frame and state convention, the CadQuery
workplane x direction, the face-angle rule, the seam rule for an edge or vertex
target, the material words, and the material-volume sign. Every one of those is
a sentence of the single conventions block of section 1.1, present only when its
condition holds.
The release dataset card repeats those conventions for a
consumer and adds units, precision, and the scoring rule
([`release-dataset-contract.md`](release-dataset-contract.md#8-dataset-card)).
The `answer_format` and `answer_meaning` columns are the machine-readable form;
CadQuery is unitless, so there is no per-row unit column.

## 7. What the prompt must not contain

- The correct answer, meaning the answer value. A multiple-choice label is not
  answer data: every label appears in the list.
- Any answer data or hidden field.
- Internal identifiers.
- The number of task reasoning steps.
- A hidden task clue that is not in the task clue list.
- A task clue that is not in the hidden task solution sequence.
- A description of the graph or the generator.
- A hint that identifies the correct multiple-choice choice.
- An entity reference that does not appear in the program or cannot be
  identified from it.

## 8. Worked example

This example uses a short CadQuery program and a realistic task shape. It is
illustrative; real program text comes from the CADEvolve dataset.

Program:

```python
import cadquery as cq

result = cq.Workplane("XY").cylinder(2, 2)
```

Prompt:

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.

    import cadquery as cq

    result = cq.Workplane("XY").cylinder(2, 2)

What is the volume of the final solid state?
````

Answer: `25.13` (a cylinder of radius 2 and height 2 has volume 8π, rounded to 4
significant figures).

The question names the task target category and asks for the measurement. The
program has one solid state producing operation, so the question identifies the
final solid state directly and the task has no task clue. The harness adds the
answer instruction and submission format; the prompt does not say "the answer is
8 pi".

## 9. Review checklist

Before a prompt is accepted:

- every convention sentence the task needs is in the conventions block before
  the program, and no convention sentence appears after the program (section
  1.1);
- a convention sentence is present only when its condition holds;
- a face–face or face–axis angle prompt states the face-angle convention in the
  block, and an edge–edge angle prompt does not carry the face-angle sentence;
- the question is the interrogative sentence, not the whole task;
- every task clue is one condition;
- every task clue has a matching task clue step, and every reference condition
  has a matching reference condition step;
- a task with named reference sets presents one clue chain per subject, numbers
  the chains continuously, and opens each set's chain with its defining
  condition;
- the task clue order is the intended reasoning order;
- the prompt contains no answer instruction or submission syntax;
- the prompt does not leak the answer;
- the prompt does not use internal terms;
- the prompt is readable by a careful human without the answers;
- a task drawn from the dataset release, not the illustrative example above, is
  used for the review sample.

## 10. P2 near-miss implementation

The requirement for P2 near-miss choices is section 5. The generation and
validation mechanism is an implementation question in pipeline stage `03`,
tracked as Q6 in
[`../implementation/pipeline/03-task-generation/03b-construct-task-definitions/README.md`](../implementation/pipeline/03-task-generation.md).
A mechanism that cannot meet section 5 is an implementation defect; it does not
relax the requirement. P0 and P1 require real, unique, non-leaking choices.
