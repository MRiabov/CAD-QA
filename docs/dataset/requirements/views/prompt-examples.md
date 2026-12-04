# Prompt examples

**Status:** derived view, 2026-11-30. Nine prompts, as `04` renders them from
`generator/config/prompts.yaml`, each with the program it builds on and the
answer it asks for. The rules are [`prompt-content.md`](../prompt-content.md)
and [`task-structure.md`](../task-structure.md); the copy is `prompts.yaml`.
This document owns no rule.

A prompt example is not a gold record. A
[gold record](../../implementation/pipeline/testing/oracles/task-construction/README.md)
carries the clue chain, narrowing counts, answer-equivalent set, and a gold
query. A prompt example exists to make the dataset prompt inspectable end to
end: the shell, the program, the question, and the numbered clues, with real
numbers. The harness adds its own answer instruction and submission format.

Each block below is the prompt exactly as it renders, so it can be pasted as it
stands without editing. The outer fence is `text` only so the reader sees the
prompt as text; the inner `python` fence is part of the prompt.

**Rendering conventions.** Every block uses variant 0 of its template. Articles
follow the renderer rule: `the` when the description selects one element of its
category in the program, `a` when it selects several, plural for a set bound by
an earlier clue. An identity choice's option line is the candidate's area
centroid, length centroid, position, or center of mass at the stated coordinate
precision, never a bare "centroid"; the choice block adds no clue. A
non-multiple-choice answer has no choice block, and a task with no clue has an
empty clue list; both leave a blank line at the end of the prompt.

Every clue is necessary (`task-structure.md` §2.2): each **Counts** line records
what dropping the clue leaves, so the chain can be checked without rebuilding
it.

Two programs appear, each inside the prompt's own `python` fence: a 10 by 20 by
5 box, and the same box with a blind hole of radius 2 and depth 2 cut into its
top face. Both are the program text the
[gold records](../../implementation/pipeline/testing/oracles/task-construction/README.md)
carry, so an example and the record for the same shape cannot drift apart.
Numbers are the graph values, computed with CadQuery 2.8.0; the script in
[Checking the numbers](#checking-the-numbers) prints them.

## P0

All nine examples are P0. The P1 section lists the forms that are defined
but not shown.

### 1. Volume of the final solid state

The one-step shape: the question names the only candidate, so there is no clue.

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.

```python
import cadquery as cq

result = cq.Workplane("XY").box(10, 20, 5)
```

What is the volume of the final solid state?

````

**Answer:** `1000` mm^3. **Counts:** 1 possible answer, no clues.

### 2. Membership of a point

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.

```python
import cadquery as cq

result = cq.Workplane("XY").box(10, 20, 5)
```

Is the point (0, 0, 0) inside the final solid state?

````

**Answer:** `true`. **Counts:** 1 possible answer, no clues. The point is a
probe the graph classifies, not a reference.

### 3. Area of a face, one measurement range

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.

```python
import cadquery as cq

wp = cq.Workplane("XY")
box = wp.box(10, 20, 5)
top = box.faces(">Z")
plane = top.workplane()
hole = plane.circle(2)
result = hole.cutBlind(-2)
```

What is the area of the target face?

1. The target face has an area between 150 and 190.

````

**Answer:** `187.4` mm^2, the top annular face. **Counts:** 8 possible answers
(the faces of the final state), 1 clue: 8 → 1. Each bound sits between two
adjacent candidate areas: 150 between 100 and 187.43, 190 between 187.43 and
200. Dropping the clue leaves all 8 faces, so it is necessary.

### 4. Length of an edge, one containment clue

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.
Assume a seam that a curved surface uses to close on itself is not an edge of the solid. For this CadQuery solid, a seam marks where the curved surface's parameterization closes: it is a representation artifact of the kernel that built the solid, never a candidate, a reference, or part of an answer.
More than one candidate can satisfy the clues, and every one that does has the same answer. The target is one of them; give the answer for one target, not a total over all of them.

```python
import cadquery as cq

wp = cq.Workplane("XY")
box = wp.box(10, 20, 5)
top = box.faces(">Z")
plane = top.workplane()
hole = plane.circle(2)
result = hole.cutBlind(-2)
```

What is the length of the target edge?

1. The target edge is an edge of the cylindrical face.

````

**Answer:** `12.57` mm, either circle of the hole. **Counts:** 14 possible
answers (the edges of the final state, excluding the cylindrical face's seam
edge), 1 clue: 14 → 2. The two circular edges are the answer-equivalent set:
both are `2π·2 = 12.57` mm, so the clue keeps both and the answer is unique.
The conventions block says the target is one of them, so the answer is one
edge's length, not the two lengths added.

The clue is necessary: dropping it leaves all 14 edge candidates. A second clue
comparing the two circular edges would not narrow, because the answer group
already holds both, so the longest task this target supports is one clue. The
task counts three steps: the clue's own step, one reference condition step for
the cylindrical face the clue names, and the length answer step.

### 5. Centroid of a face, a position clue

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.

```python
import cadquery as cq

wp = cq.Workplane("XY")
box = wp.box(10, 20, 5)
top = box.faces(">Z")
plane = top.workplane()
hole = plane.circle(2)
result = hole.cutBlind(-2)
```

What is the area centroid of the target face?

1. The target face touches the front of the axis-aligned bounding box.

````

**Answer:** `(0, -10, 0)`, the front face. **Counts:** 8 possible answers, 1
clue: 8 → 1. Dropping the clue leaves all 8 faces, so it is necessary.

The position clue says "front", from the frame table: `min_y` is front. The
graph stores `min_y`, and `04` renders the word. On both example programs every
bounding-box extreme plane holds one face, so a position clue leaves one answer
on its own; a second clue would make it redundant, so it stands alone here (the
P0 gaps table).

### 6. Angle between two faces, a direction clue

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.
An angle between two planar faces is the angle between their outward normals; an angle between a planar face and a directed program axis is the angle between the face's outward normal and that axis. Only a planar face has a single outward normal, so a curved face is not part of an angle between faces or between a face and an axis.

```python
import cadquery as cq

result = cq.Workplane("XY").box(10, 20, 5)
```

What is the angle between the target face and the face touching the front of the axis-aligned bounding box?

1. The angle between the outward normal of the target face and +z is less than 1 degree.

````

**Answer:** `90` degrees, between the top face and the front face.
**Counts:** 6 possible answers, 1 clue: 6 → 1. Dropping the clue leaves all 6
faces, so it is necessary.

The clue is a measured direction, not a categorical value. One degree selects
the face whose outward normal is along +z; a side face is 90 degrees away and
the bottom face is 180 degrees away, because the angle is measured to the
directed axis. The conventions block states the face-angle rule, so "angle"
reads as the outward-normal angle and a curved face would not be part of the
comparison.

### 7. Area of a face, a comparison clue

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.
More than one candidate can satisfy the clues, and every one that does has the same answer. The target is one of them; give the answer for one target, not a total over all of them.

```python
import cadquery as cq

result = cq.Workplane("XY").box(10, 20, 5)
```

What is the area of the target face?

1. The area of the target face is less than the area of the face touching the bottom of the axis-aligned bounding box.
2. The target face has an area greater than 50.

````

**Answer:** `100` mm^2, the left and right faces. **Counts:** 6 possible
answers, clue 1: 6 → 4 (both 100 mm^2 sides and both 50 mm^2 sides are smaller
than the 200 mm^2 bottom), clue 2: 4 → 2 (the two 100 mm^2 sides, which share
one answer). Necessity: dropping clue 1 leaves 4 faces with 100 and 200 mm^2;
dropping clue 2 leaves 4 with 100 and 50 mm^2.

The comparison clue names its reference by a condition, not by a part name. "The
bottom face" is not available; "the face touching the bottom of the
axis-aligned bounding box" is. A position clue would select one face on its own,
so it could not follow the comparison: dropping the comparison would leave the
same answer. The chain ends on the two faces with the same area, which is one
answer (`DS-REQ-15`). The target is one face; the answer-equivalent set holds
both 100 mm² faces. The conventions block says the target is one of them, so the
answer is one face's area, not the two areas added. The other witness renders
the same question and clue sequence, so construction keeps one (`DS-REQ-35`).

### 8. Area of a face, provenance and surface kind

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.

```python
import cadquery as cq

wp = cq.Workplane("XY")
box = wp.box(10, 20, 5)
top = box.faces(">Z")
plane = top.workplane()
hole = plane.circle(2)
result = hole.cutBlind(-2)
```

What is the area of the target face?

1. The target face was created by the cutBlind operation.
2. The target face is planar.

````

**Answer:** `12.57` mm^2, the hole floor. **Counts:** 8 possible answers, clue
1: 8 → 2 (the hole wall and the hole floor are the faces the cut created), clue
2: 2 → 1. Necessity: dropping clue 1 leaves 7 planar faces with 200, 187.4, 100,
100, 50, 50, and 12.57 mm^2; dropping clue 2 leaves the two cut faces with 25.13
and 12.57 mm^2.

The provenance clue names an operation by its method: the program calls
`cutBlind` once, so `the cutBlind operation` selects it. The second clue then
separates the two faces the cut created: the wall is cylindrical and the floor
is planar.

### 9. Volume of the target removed material

````text
Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state. Added material is the material a CadQuery operation's result contains that the state before it did not; removed material is the material the state before it contained that the result does not. Example: from a state holding a 2 mm cube to a later state holding a 5 mm cube that contains it, the operation between them added 125 - 8 = 117 cubic millimetres of material. The volume of added or removed material is a positive magnitude. Only a material change is signed: added material is positive and removed material is negative.

```python
import cadquery as cq

wp = cq.Workplane("XY")
box = wp.box(10, 20, 5)
top = box.faces(">Z")
plane = top.workplane()
hole = plane.circle(2)
result = hole.cutBlind(-2)
```

What is the volume of the target removed material?

````

**Answer:** `25.13` mm^3, the cylinder the cut removes. **Counts:** 1 possible
answer, no clues. The graph has one eligible removed region; the prompt names it
by its material, not by the graph noun "region". The preamble states the volume
is positive while the operation's material change is negative (`DS-REQ-47`,
`DS-REQ-48`).

### What the P0 examples do not show

| Not shown | Why |
|---|---|
| Multiple choice in a full prompt | The option line is the candidate's centroid; the choice block adds no new clue type. The identity case needs five candidates and is the gold-record gap. |
| A count answer | The answer format adds no prompt structure; the meaning is covered by the gold records. |
| A position clue in a chain | On both programs every bounding-box extreme plane holds one face, so a position clue leaves one answer on its own and a second clue would make it redundant; section 5 shows it alone. |
| Distance between two entities | The question template takes a reference and is the same shape as the angle one; the gold records cover it. |

#### Identity choice line

The choice block is a presentation wrapper, not a clue. On the 10 by 20 by 5
box, five edge options render as:

```text
A. the edge whose length centroid is (0, -10, 2.5)
B. the edge whose length centroid is (0, 10, 2.5)
C. the edge whose length centroid is (5, 0, 2.5)
D. the edge whose length centroid is (-5, 0, 2.5)
E. the edge whose length centroid is (0, -10, -2.5)
```

The full prompt is not shown because construction needs a five-candidate
penultimate set; the option line is the part the centroid rule owns. A pool
whose entries share a centroid at the release precision is rejected, not padded.

### Checking the numbers

This script prints every answer value used above. It uses plain CadQuery and no
generator code.

```python
import cadquery as cq
import math


def canon(value: float) -> str:
    if abs(value) < 1e-9:
        return "0"
    text = format(value, ".4g")
    if "e" not in text:
        return text
    mantissa, exponent = text.split("e")
    sign = "-" if mantissa.startswith("-") else ""
    digits = mantissa.lstrip("-").replace(".", "")
    point = 1 + int(exponent)
    if point <= 0:
        return sign + "0." + "0" * -point + digits
    if point >= len(digits):
        return sign + digits + "0" * (point - len(digits))
    return sign + digits[:point] + "." + digits[point:]


box = cq.Workplane("XY").box(10, 20, 5)
print("volume", canon(box.val().Volume()))
print("faces", canon(len(box.faces().vals())))
print("inside", box.val().isInside(cq.Vector(0, 0, 0), 1e-6))

top = box.faces(">Z").val().normalAt()
front = box.faces("<Y").val().normalAt()
print("angle", canon(math.degrees(top.getAngle(front))))

for face in box.val().Faces():
    print(
        "box face",
        face.geomType(),
        canon(face.Area()),
        canon(face.Center().x),
        canon(face.Center().y),
        canon(face.Center().z),
    )

wp = cq.Workplane("XY")
b = wp.box(10, 20, 5)
top = b.faces(">Z")
plane = top.workplane()
hole = plane.circle(2)
solid = hole.cutBlind(-2).val()
print("removed material volume", canon(b.val().Volume() - solid.Volume()))
for face in solid.Faces():
    print(
        "face",
        face.geomType(),
        canon(face.Area()),
        canon(face.Center().x),
        canon(face.Center().y),
        canon(face.Center().z),
    )
for edge in solid.Edges():
    print("edge", edge.geomType(), canon(edge.Length()))
```

## P1

### What the P1 examples do not show

| Not shown | Why |
|---|---|
| Extreme and rank | The clue and question strings are defined in `clue-list.md` and `prompt-content.md`; no aggregation template ships until P1 aggregation is implemented. |
| A solid state after an operation | P1. |
