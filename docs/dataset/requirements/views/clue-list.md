# Clue list

**Status:** derived view, 2026-11-25. A list of clues and the string each one
renders to. Every rule here comes from
[`task-structure.md`](../task-structure.md) section 2.2 and
[`prompt-content.md`](../prompt-content.md) section 4. The implementation
contract is
[`prompt-templates.md`](../../implementation/prompt-templates.md)
and the data is `generator/config/prompts.yaml`; both follow the requirements.

This list and the implementation artifacts are derived. If this list disagrees
with a requirement, the requirement is right. If `prompt-templates.md` or
`prompts.yaml` disagrees with a requirement, the implementation is the defect.
The full precedence rule is in [`README.md`](../README.md#precedence).

This list owns no rule and no open question. A missing row is a question for
`task-structure.md` or `prompt-content.md`, not a rule to add here.

Count has no row by design: a count is an answer meaning, not a task clue
(`DS-REQ-45`).

A clue string appears under the release scope that defines it. P0 is the first
release; P1 and P2 are defined but have not shipped.

## P0

### Clue strings

| Clue type | Clue | String | Example |
|---|---|---|---|
| Property | Measurement, threshold | `The <target> has a <metric> <comparator> <value>.` | The target face has an area greater than 10. |
| Property | Measurement, range | `The <target> has a <metric> between <min> and <max>.` | The target face has an area between 150 and 190. |
| Property | Face surface kind | `The <target> is <face surface kind>.` | The target face is cylindrical. |
| Property | Angle to an axis | `The angle between the outward normal of the <target> and <axis> is <comparator> <value> degrees.` | The angle between the outward normal of the target face and +z is less than 1 degree. |
| Property | Position | `The <target> touches the <position> of the axis-aligned bounding box.` | The target face touches the top of the axis-aligned bounding box. |
| Relation | Relation, named | `The <target> is <relation> <reference>.` | The target face is adjacent to a face facing +z. |
| Relation | Angle | `The angle between the <target> and <reference> is <comparator> <value> degrees.` | The angle between the target face and the face touching the top of the axis-aligned bounding box is 180 degrees. |
| Comparison | Comparison | `The <metric> of the <target> is <comparator> the <metric> of <reference>.` | The area of the target face is greater than the area of a face touching the bottom of the axis-aligned bounding box. |

### Containment

A containment clue reads with the target on the contained side: `The target edge
is an edge of a cylindrical face`, or `The target vertex is an endpoint of an
edge whose length is greater than 10`.

### Phrases for a second entity

| Form | Phrase | Example |
|---|---|---|
| `filtered` | a condition over the category | a face facing +z, a cylindrical face, a face touching the top of the axis-aligned bounding box |
| `selected_in_earlier_clue` | the set an earlier clue left | the faces from clue 1 |

## P1

### Clue strings

| Clue type | Clue | String | Example |
|---|---|---|---|
| Aggregation | Extreme | `Among the remaining <categories>, choose the one with the <extreme> <metric>.` | Among the remaining faces, choose the one with the largest area. |
| Aggregation | Rank | `Among the remaining <categories>, choose the one with the <ordinal> <direction> <metric>.` | Among the remaining faces, choose the one with the second largest area. |
| Provenance | Operation | `The <target> was created by the <operation>.` | The target feature was created by a cutBlind operation. |
| Provenance | CadQuery profile | `The <target> uses the <CadQuery profile>.` | The target feature uses a circular CadQuery profile. |

Aggregation is P1, so no aggregation template ships in the first release. The
rank string names its ordering measurement and direction; the ordinal is
`second`–`fifth`, the direction is `largest` or `smallest`, and the ordinal is
1-based (`task-structure.md` section 2.2). The first ordinal is the extreme
string. A rank clue selects one entity; a set-to-set rank filter such as "keep
the top 50% by area" is not a clue and is deliberately not supported.

Provenance is P1 by
[`DS-REQ-43`](../decisions.md#ds-req-43--feature-identity-and-the-provenance-clue-are-p1):
the graph carries a creating operation on a feature, not on a face, edge, or
vertex, and a fair feature identity answer needs a feature measurement and an
aggregation, which is P1.

### Reference sets

A multi-step reference declares its named reference sets in a preamble sentence
and presents one clue chain per subject (`task-structure.md` §2.2,
`prompt-content.md` §4.3). The preamble follows the question and names the sets;
one chain per set follows in declaration order, then the target chain. A
declaration names a label and a category; a set clue is the target clue string
with the set in place of the target:

| Line | String | Example |
|---|---|---|
| Preamble | `<set list> is/are not the target <category> but you need it/them to solve the task:` | What is the area of the target face? Face R1 is not the target face, but you need it to solve the task: |
| Group header | `<Category> <label>:` | Face R1: |
| Declaration item | `<Category> <label> is a <category> whose <condition>.` | 1. Face R1 is a face whose area centroid Y coordinate is greater than 49.14. |
| Set clue | the target clue string with the label in place of `<target>` | 2. Face R1 has an area greater than 10. |
| Direct reference | `<category> <label>` | face R1 |
| Versioned reference | the `<category> <label>` from clue `<n>` | the face R1 from clue `<n>` |

Each subject is one clue chain: the chain header names the set and its numbered
items define and narrow it. The declaration is not a clue; its condition defines
the set and opens the chain, and it is one reference condition step. Each set
clue is one task clue step, so a set with `c` conditions contributes `c` steps.
Numbering is continuous across the chains, and a versioned reference cites the
presented item number.

### Phrases for a second entity

| Form | Phrase | Example |
|---|---|---|
| `aggregated` | an extreme or rank of that set | the largest of the faces from clue 1; the second largest of the faces from clue 1 |
| `named_reference_set` | the declared set, by label | face R1; the face R1 from clue 2 |

## P2

### Phrases for a second entity

| Form | Phrase | Example |
|---|---|---|
| `cross_state` | a before/after pair | the solid state before the cutBlind operation and the solid state after it |
