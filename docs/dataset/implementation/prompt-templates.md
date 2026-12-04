# Prompt templates

**Status:** draft, 2026-11-20. This document defines
`generator/config/prompts.yaml` artifact and the schema that `04` render prompt
and choices validates. It is the contract for prompt authors and `04`. The
evaluation harness owns its own prompts and does not read this file.

## 1. What the file is

`prompts.yaml` is the place for dataset prompt copy. It holds the prompt shell,
question templates, clue sentence templates, choice descriptions, and label
tables. Go and Python code select a template ID and fill typed placeholders.
Two phrases are composed rather than templated: the reference phrase
(section 4), because its shape is chosen by the typed binding and the bound set
size, and the target phrase, because its shape is chosen by the typed target
(`task-structure.md` §2.1). `04` builds both phrases in Go from the label tables
and a closed connector vocabulary; every other question, clue, or choice string
is a template.

The file has one namespace, `dataset`: read by `04` render prompt and choices
when it renders a `TaskDefinition` into a release row. `03b` construct task
definitions does not read it: the definition carries typed facts, not sentences.

The system prompt, the answer instruction, and the submission format are harness
policy and are not dataset content (`DS-REQ-24`). The evaluation harness owns
its own prompts and submit-tool schema.

The file is answer-free. It contains no gold answer, answer value, hidden
identifier, variable name, or task reasoning step count. `05` validate and
export release checks the rendered prompt against the same rule.

The file is data, not code. A wording change to a template edits this file and
bumps its `version`; it does not edit Go or Python. The reference phrase and the
target phrase are the exceptions: their determiners and connectors are listed in
section 4 and pinned by the `04` render test, so a change to either phrase edits
`04` and its test, not this file (`DS-ADR-26`).

The relevant decisions are `DS-REQ-05` (no variable names), `TG-7` (canonical
clue order and presentation order), and `DS-REQ-24` (the prompt is the user
message), in [`../requirements/decisions.md`](../requirements/decisions.md) and
[`pipeline/03-task-generation/decisions.md`](pipeline/03-task-generation/decisions.md).

The legacy root `prompt-templates.yaml` belonged to the pre-rebuild pipeline and
was deleted on 2026-11-24. It was not an alias for this file and is not part of
this contract.

## 2. File shape

A minimal file looks like this:

```yaml
schema_version: 14
version: cadqa_prompt_v38

namespaces:
  dataset:
    labels:
      target_category:
        face: "face"
    templates:
      dataset.question.volume:
        variants:
          - "What is the volume of {{target_phrase}}?"
        placeholders:
          target_phrase: text
```

The top-level mapping has exactly three keys:

| Key | Value | Rule |
|---|---|---|
| `schema_version` | integer | Bumped when the file's structure or placeholder forms change. |
| `version` | string | The prompt template version. Bumped when rendered copy changes. |
| `namespaces` | mapping | Exactly `dataset`. The evaluation harness owns its own prompts outside this file. |

Each namespace has exactly two keys:

| Key | Value | Rule |
|---|---|---|
| `labels` | mapping of label table name to a mapping of key to label | Display copy for `label.<table>` placeholders. `{}` when the namespace uses no labels. |
| `templates` | mapping of template ID to template | The templates for that namespace. |

Each template has exactly two keys:

| Key | Value | Rule |
|---|---|---|
| `variants` | non-empty list of strings | Wording variants. Every variant must use the same declared placeholders. |
| `placeholders` | mapping of placeholder name to placeholder form | `{}` when the template has no placeholders. Every placeholder is declared and typed. |

Unknown keys are rejected at every level. A misspelled `placeholder` or
`variant` key is a validation error, not a silently ignored field.

The file is UTF-8 YAML. Comments are allowed and are part of the file bytes, so
they change the file hash. Comments do not change the template version.

The in-memory `PromptTemplateSet` mirrors this shape: one entry per namespace,
label table, template, variant, and placeholder form. It is the `04` input model
named in [`pipeline/io-contracts.md`](pipeline/io-contracts.md).

## 3. Template IDs

A template ID is the key under `templates`. It has three parts:

```text
<namespace>.<group>.<name>
```

- `<namespace>` is `dataset`.
- `<group>` is the dataset prompt part: `prompt_shell`, `question`, `clue`, or
  `choice`.
- `<name>` is a stable lower-case name, with dots for a sub-case.

The ID must start with the namespace that contains it. For example,
`dataset.question.volume` is valid under `namespaces.dataset.templates`.
`evaluation.*` is not valid: evaluation prompts live outside this file.

The ID is stable. A rename is a new template ID and bumps `version`. The ID is
recorded in the release provenance; a variant is recorded as `id` when the
template has one variant and `id.variant_<n>` when a later variant is selected.
The variant index starts at 0.

The required P0 IDs are the selection table in section 6 and the P0 question IDs
below it. A missing required ID is a validation error, so a partial file cannot
ship.

## 4. Placeholders

A placeholder is written `{{name}}`. A single `{` or `}` is literal text. The
double-brace form keeps JSON examples in templates readable: the rendered prompt
has single braces, and the template does not escape them.

Every placeholder used in a variant must be declared in `placeholders`, and
every declared placeholder must be used in every variant. The validator rejects:

- a placeholder used in a variant but not declared (missing declaration);
- a placeholder declared but not used in a variant (extra declaration);
- a placeholder declared with no form or an unknown form (untyped);
- a placeholder used in one variant but not another (inconsistent variant);
- a malformed `{{` or `}}`.

The placeholder forms are:

| Form | Value the renderer passes | Renderer rule |
|---|---|---|
| `text` | already-rendered text | Inserted as-is. The inserted text is answer-free and uses no variable name. |
| `label.<table>` | a key into the named label table | The renderer looks up the key in that table and inserts the label. A missing key is a task defect. |
| `number` | a finite number | Projected at the release precision (four significant figures) in plain decimal notation, with no exponent (`DS-REQ-14`). |
| `integer` | an integer | Formatted as a decimal integer. |
| `boolean` | a boolean | Rendered as `true` or `false`. |
| `coordinate` | three finite numbers, each with its recorded canonical decimal text | Rendered as `(x, y, z)` in the program frame. A probe point is inserted from its recorded text and is never re-rounded, so the prompt shows the point the kernel classified. Each component is plain decimal text with no exponent (`DS-REQ-14`). |
| `reference` | a binding reference plus its clue reduction form | Rendered as a bare noun phrase such as `target face`, `cylindrical face`, or `faces from clue 2`. |
| `list` | an ordered list of rendered strings | One item per line, with no added marker. |
| `numbered_list` | an ordered list of rendered strings | One item per line, prefixed `1.`, `2.`, and so on. |
| `code` | program text | Inserted verbatim. The template supplies the fenced block and language tag. |

The renderer validates the passed entry against the declared form before it
formats the template. A `number` placeholder cannot receive a string; a
`label.metric` placeholder cannot receive a key from another table. This is what
makes the placeholders typed: the template names the placeholder form, and the
renderer refuses an entry that does not fit.

`text` is for a description or a sentence that another part of `04` has already
rendered. `label.<table>` is for a closed display table. A choice description,
an operation description, and a CadQuery profile description are `text`; a
metric name, a relation name, a comparator, and a target category are
`label.<table>`.

`03b` stores typed values, not prose. `04` renders an operation or CadQuery
CadQuery profile description from the typed provenance expression and the
`dataset.provenance.operation_label` or `.profile_label` template. It renders an
identity choice description from the entry's `description_point`,
`dataset.choice.fact.centroid`, and the category's `label.centroid_point` row,
and a non-identity multiple-choice description
from the entry's typed `ChoiceFact` list and the `dataset.choice.fact.<shape>`
templates. The shape is the fact's check shape, selected exactly as a clue
selects its template: a categorical fact names its feature, a property fact
names its predicate, a relation fact names a named or measured-angle relation,
and a provenance fact names its expression. A missing point or a typed fact with
no template is a render-time task defect; `04` does not fall back to an
identifier.

A `text` placeholder that names an entity is a full noun phrase with its
determiner, for example `the box operation` or `a circular CadQuery profile`.
For a provenance label, `04` renders the noun phrase from the typed expression;
it does not invent one. The operation label's article is the definite `the` when
the program holds one operation with the expression's method and the indefinite
`a` or `an` otherwise; the CadQuery profile label is always indefinite.

The determiner follows what the description selects. It is definite only when
the description selects exactly one element of that category in the program, as
one `box` call makes `the box operation` unique. A description that can select
several is indefinite, as two `cutBlind` calls make `a cutBlind operation`; a
description that selects several and must mean all of them is plural.

A `reference` value is a full noun phrase with the determiner the rule chose, so
a template never adds an article before `{{subject}}` or `{{reference}}`. The
renderer builds it from the `BindingRef` and the clue reduction form
(`filtered`, `selected_in_earlier_clue`, `aggregated`, or `cross_state`). It
chooses `the` when the condition selects exactly one element of the category in
the program, the indefinite article (`a` or `an`) when it selects several, and
`the` plus a plural for a set bound by an earlier clue. The indefinite article
follows the first sound of the rendered phrase, not its first letter: `edge`
takes `an`, and `face` takes `a`. A clue sentence begins with its subject, so
the renderer capitalizes the first character of the rendered sentence.

`04` has no graph, so the set size comes from the definition: `03b` records the
reference set as one entity evidence reference per bound member, and the
renderer counts them. A clue whose reference set carries one member renders
`the`; a larger set renders the indefinite article. A choice description's fact
phrase is the exception: a fact states an existential condition over its
reference set, so the phrase is indefinite whatever the set size, and an
earlier-clue reference stays plural.
The allowed forms are:

- `target <category>` for the task target;
- `<face surface kind> <category>`, such as `cylindrical face`;
- `<category> facing <axis>`, such as `face facing +z`, for a face whose outward
  normal is along that axis;
- `<category> whose outward normal is <comparator> <value> degrees of <axis>`,
  such as `face whose outward normal is within 45 degrees of +z`;
- `<category> whose <metric> is <comparator> <value>`, such as
  `face whose area is greater than 10`;
- `<category> touching the <position> of the axis-aligned bounding box`, such as
  `face touching the top of the axis-aligned bounding box`;
- `a CadQuery operation's added material` or `a CadQuery operation's removed
  material` for a region reference (`DS-REQ-47`);
- `<categories> from clue N` for an earlier clue's result;
- `the <extreme> of the faces from clue N`, such as
  `the largest of the faces from clue 1`, for an `aggregated` face reference
  (P1).

A filtered reference is a set, and its article follows the set size: `the` for
one element ("the cylindrical face" when the program has one), the indefinite
article for several ("a face facing +z" when several do, "an edge whose length
centroid Z coordinate is less than -2.505"), and the plural for an earlier clue
("the faces from clue 1"). The indefinite article is `a` or `an` by the first
sound of the phrase, as `edge` takes `an` and `face` takes `a`. It uses the
presentation position, not the canonical position, for that plural (`TG-7`). A
reference never uses a position as a proper noun ("the top face"); the touching
form above is the condition. The template never builds a reference from a graph
identifier. A region reference is the exception to the set-size article: its
determiner is on the operation, so it is **a CadQuery operation's added/removed
material** whatever the region set size, and its one condition follows as
`whose ...` (`DS-REQ-47`). The indefinite `a` states the existential over
operations, and the condition is per operation, never over the union of every
operation's material. The graph noun "region" is never rendered.

The phrase grammar is renderer code, not a template group (`DS-ADR-26`). The
determiner, the condition connector, and the `from clue N` form are a closed
vocabulary in `04`, because the phrase is assembled from the typed `BindingRef`
and the bound set size; a template group would need one entry per condition and
set-size pair. The forms are listed above and pinned by the `04` render test. A
wording change to one of them edits `04`, not `prompts.yaml`; the label tables
still supply the noun, axis, position, metric, comparator, and threshold words.

A named reference set is named in the reference-set preamble by its capitalized
category and label, such as `Face R1`; several sets are joined with a comma and
a space, and the list's first letter is capitalized once (`Face R1, edge R2`).
The preamble sentence is `dataset.reference_set.preamble.one` or `.many`,
selected by the number of sets, and the clue chain header is
`dataset.clue.group` with the subject phrase as its placeholder. The direct and
versioned phrases keep the singular label (`face R1`); the aggregated named-set
templates take `category_label_plural` because they name the set's members
(`the second largest of the faces in R1`). The wording rule is in
`prompt-content.md` §4.3.

The target phrase is the other composed phrase. It is `the final solid state`
for a solid-state target; a region target is `the target added material` or
`the target removed material` from its sign; every other category is `the target
<category>`. The target phrase is the `target_phrase` placeholder of a
non-identity question and the subject of a clue about the target. An identity
question keeps `target_label` (`Which <category> ...`), and a choice description
uses `target_label` because it describes a candidate, not the target
(`task-structure.md` Q9, `DS-REQ-06`).

A pair-answer question follows the citation rule in
[`prompt-content.md`](../requirements/prompt-content.md#3-question): it may use
`<categories> from clue N` only when the clue names one set of that category.
When the target and the reference share a category, it uses the reference phrase
from the list above. The `from clue N` form stays for a clue whose reference is
an earlier clue's set (`selected_in_earlier_clue`).

## 5. Label tables

A label table is a mapping from a stable key to a non-empty display string. The
key is the graph, task, or display value the renderer uses to choose the label;
the string is the copy the LLM model reads. The table is data in `prompts.yaml`,
not a Go or Python map.

The label tables are:

| Table | Key examples | Used by |
|---|---|---|
| `target_category` | `face`, `edge`, `solid_state`, `operation`, `region_added`, `region_removed` | `label.target_category` |
| `category_plural` | `face`, `edge`, `vertex`, `region_added`, `region_removed` | `label.category_plural` |
| `metric` | `volume`, `face_area`, `distance`, `face_count`, `centroid_x`, `centroid_x_region` | `label.metric` |
| `region_material` | `added`, `removed` | `label.region_material` |
| `centroid_point` | `face`, `edge`, `vertex`, `region`, `solid_state` | `label.centroid_point` |
| `comparator` | `gt`, `ge`, `lt`, `le`, `eq` | `label.comparator` |
| `relation` | `adjacent_to`, `has_edge`, `has_vertex` | `label.relation` |
| `position_parameter` | `face_centroid`, `edge_centroid`, `vertex_point`, `region_centroid`, `solid_state_centroid` | `label.position_parameter` |
| `counted_entity` | `face`, `edge`, `vertex`, `selected_entity` | `label.counted_entity` |
| `frame` | `program_frame` | `label.frame` |
| `face_surface_kind` | `plane`, `cylinder`, `cone` | `label.face_surface_kind` |
| `axis` | `+x`, `-x`, `+y`, `-y`, `+z`, `-z` | `label.axis` |
| `frame_position` | `min_x`…`max_z` | `label.frame_position` |
| `cadquery_profile_kind` | `rectangle`, `circle`, `ellipse`, `polygon`, `slot` | `label.cadquery_profile_kind` |
| `choice_label` | `A`, `B`, `C` | `label.choice_label` |
| `rank_extreme` | `largest`, `smallest` | `label.rank_extreme` |
| `rank_direction` | `largest`, `smallest` | `label.rank_direction` |
| `rank_order` | `largest`, `smallest` | `label.rank_order` |
| `rank_ordinal` | `2`…`5` | `label.rank_ordinal` |

`category_plural` is added with the P1 reference-set preamble; the other tables
are P0. The four rank tables are added with the P1 aggregation vocabulary.
`metric.removed_material_volume` is the feature-volume reading, so a feature
aggregation names the material it removes rather than a bare volume
(`DS-REQ-48`).

The `metric` table carries one centroid row per category and axis, keyed
`centroid_<axis>_<category>`. It is consulted whenever a clue or a choice fact
states `centroid_x`, `centroid_y`, or `centroid_z`: a face reads **area
centroid**, an edge **length centroid**, a vertex its own **X/Y/Z coordinate**,
and the **center of mass** of added or removed material or a solid state. The
generic `centroid_x` row stays as the category-free reading; a category/axis
pair with no row is a render-time defect, not a fallback to
`centroid X coordinate` (`DS-REQ-47`). An identity choice description does not
read the `metric` table; it reads the `centroid_point` table, which carries the
whole-point measure for its category.

A label table is not a vocabulary of allowed graph values. The CAD graph owns
that vocabulary. The table is the display layer: a value with no row is a
validation error at render time, so a new measurement or relation cannot
silently fall back to an underscore-replaced identifier.

The label tables are a closed set. Schema version 2 added `face_surface_kind`,
`axis`, and `frame_position`, and `prompts.yaml` declares them.

Two values have no label on purpose: `face_surface_kind` and
`cadquery_profile_kind` have no `other`, because neither kind has an adjective,
and a task that would name an `other` face or an `other` CadQuery profile is a
render-time task defect. `03b` therefore emits no clue, choice, or reference set
for those values
([`03b.../a-construction.md`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#task-clue-predicate-schema)).

A new table is a schema change: bump `schema_version` and `version`, and add the
renderer support. Schema version 4 removed the `unit` table: CadQuery is
unitless, the release has no unit column, and no template renders a unit. Schema
version 5 added `cadquery_profile_kind`, so a provenance clue can name the
CadQuery profile it reads. Schema version 6 added the `region_material` and
`centroid_point` tables and the category-specific `centroid_<axis>_<category>`
rows, so a region reference names its material and a centroid names its measure
(`DS-REQ-47`). Schema version 7 added the `dataset.target_note.edge` and
`dataset.target_note.vertex` templates and the `target_note` placeholder in
`dataset.prompt_shell`, so an edge or vertex prompt states that a curved
surface's seam is not a target; schema version 13 replaces that after-question
note with a convention sentence (below). Schema version 8 added the
`convention_note` placeholder in `dataset.prompt_shell` and the
`dataset.prompt_shell.workplane_convention` template, so a
`CadQuery workplane state` prompt defines the CadQuery workplane's local x
direction in the conventions block. Schema version 9 added the `category_plural`
table, the `reference_set_preamble` and `clue_block` placeholders in
`dataset.prompt_shell`, and the `dataset.reference_set.preamble.one`,
`dataset.reference_set.preamble.many`, and `dataset.clue.group` templates, so a
multi-step reference presents one clue chain per subject (`prompt-content.md`
§4.3). Schema version 10 added the `dataset.reference_set.declaration` template,
so a named set's defining condition is data like every other clue sentence.
Schema version 11 added `dataset.clue.property.threshold.set` and
`dataset.clue.property.range.set`, the set-subject measurement sentence, so a
set clue reads `Face R1 has an area ...` instead of the possessive target
sentence. The CadQuery workplane-state template is retained for a face-derived
workplane task; the program-stated frame form is rejected as a construction-only
shortcut (`DS-REQ-49`). Schema version 11 also adds
the four rank label tables and the `removed_material_volume` metric row, the
`dataset.clue.aggregation.extreme` and `dataset.clue.aggregation.rank` clue
templates, the `dataset.reference.aggregated.extreme` and
`dataset.reference.aggregated.rank` reference templates, the
`dataset.question.rank` and `dataset.question.feature_volume` questions, and the
`dataset.clue.relation.selected_by` relation template, so the P1 aggregation,
rank, feature-volume, and selector vocabulary can render. The prompt version
became `cadqa_prompt_v32`. The rank question names the penultimate set ("the
<category plural> that remain before the last clue") rather than the whole final
state, because a rank answer orders the penultimate answer candidate set
(`task-structure.md` section 2.2); that is a wording variant, not a schema
change. Version 32 adds the `dataset.reference.aggregated.named_set.extreme` and
`.rank` reference templates, which name a named set's label instead of a clue
number (`reference-forms.md`); that is additive and not a schema change. Schema
version 12 added the `dataset.prompt_shell.region_material_convention` template,
so a prompt that names added or removed material defines both words in the
conventions block (`prompt-content.md` §1.1, `DS-REQ-47`); the prompt version
was `cadqa_prompt_v33`. Schema version 13 removed the `target_note` placeholder
and the `dataset.target_note.edge` and `.vertex` templates, and added the
`dataset.prompt_shell.seam_convention` and
`dataset.prompt_shell.program_line_convention` templates, both rendered into
`convention_note`. The seam rule and the program-line counting rule are
conventions, so they belong to the block before the program, not to a note after
the question (`prompt-content.md` §1.1); the merged prompt version is
`cadqa_prompt_v35`. The material-words convention replaced its circular
definition with the two states it compares and added a numeric example, so the
prompt version became `cadqa_prompt_v36`; the template ID and its placeholders
are unchanged, so this is a wording change, not a schema change
(`prompt-content.md` §1.1, `DS-REQ-47`). The reference-set preamble names the
sets as references the task needs to find the target, so it no longer claims
they are not the target; a set's members may include the target, and the claim
was false whenever one did. That is a wording change, not a schema change
(`prompt-content.md` §4.3). Schema version 14 removes
`dataset.prompt_shell.program_line_convention`, so no prompt cites a program
line. The provenance labels now name an operation by its method or a CadQuery
profile by its CadQuery profile kind: the operation label takes an `article`
placeholder and is definite only when the program holds one operation with that
method, and the CadQuery profile label is indefinite. Both changes ship in
`cadqa_prompt_v37`. The extent question now names the axis-aligned bounding box
explicitly, in both variants, because the answer is measured in the program
frame and an unqualified "bounding box" or "minimum and maximum corners" can be
read as a box in another frame. The same version adds
`dataset.prompt_shell.multi_body_convention`, rendered when the definition's
`target_state_multi_body` is true, so a compound state is described as a
compound in the conventions block (`prompt-content.md` §1.1). Both changes are
wording and template additions, not a schema change, and they ship as
`cadqa_prompt_v38`. The face-angle convention adds
`dataset.prompt_shell.face_angle_convention`, rendered when the task has a
face–face or face–axis angle clue or answer, so a prompt states that a face
angle uses outward normals and a curved face is not part of it. It is a template
addition and wording change, not a schema change, and ships as
`cadqa_prompt_v39`. The region reference phrase moves from `the material a
CadQuery operation adds/removes` to `a CadQuery operation's added/removed
material`, because the definite mass noun can be read as the union of every
operation's material. It is a wording change, not a schema change, and ships as
`cadqa_prompt_v40`. Schema version 15 adds the `material_sign_note` placeholder
and the `dataset.prompt_shell.material_volume_sign` template, rendered when a
`Volume` answer is over added or removed material, so a feature's positive
removed volume is not answered as the operation's negative material change
(`prompt-content.md` §1.1, `DS-REQ-48`). It ships as `cadqa_prompt_v41`. The
answer-equivalent target convention adds
`dataset.prompt_shell.answer_equivalent_convention`, rendered when the
definition's answer-equivalent set holds more than one entry, so the target
phrase names one representative and the answer is not a total over every
matching candidate (`prompt-content.md` §1.1). It is a template addition and
wording change, not a schema change, and ships as `cadqa_prompt_v42`.

## 6. Templates and selection

`04` selects a template by the part it is rendering and by a task-definition
field. The selection is deterministic; it does not use an LLM.

| Rendered part | Template ID | Selection rule |
|---|---|---|
| Prompt layout | `dataset.prompt_shell` | Always. |
| Frame convention note, multi-body state | `dataset.prompt_shell.multi_body_convention` | `target_state_multi_body=true`; the rendered sentence fills `convention_note` with a leading line break, and the placeholder is empty otherwise. |
| Frame convention note, material words | `dataset.prompt_shell.region_material_convention` | The target category is `region` or a clue reference carries a region sign; the rendered sentence fills `convention_note` with a leading line break, and the placeholder is empty otherwise. |
| Frame convention note, CadQuery workplane frame | `dataset.prompt_shell.workplane_convention` | `answer_meaning=cadquery_workplane_state`; the rendered sentence fills `convention_note` with a leading line break, and the placeholder is empty otherwise. |
| Frame convention note, face angle | `dataset.prompt_shell.face_angle_convention` | The target category is `face` and the task has a face–face or face–axis angle clue or answer; the rendered sentence fills `convention_note` with a leading line break, and the placeholder is empty otherwise. An edge–edge angle does not select it. |
| Frame convention note, seam rule | `dataset.prompt_shell.seam_convention` | The target category is `edge` or `vertex`; the rendered sentence fills `convention_note` with a leading line break, and the placeholder is empty otherwise. `article` is `an` for an edge and `a` for a vertex, and `category_label` is the target category's `label.target_category` row, so the sentence says "not an edge" or "not a vertex". |
| Frame convention note, answer-equivalent target | `dataset.prompt_shell.answer_equivalent_convention` | `AnswerEvidence.AnswerEquivalentSet` holds more than one entry; the rendered sentence fills `convention_note` with a leading line break, and the placeholder is empty otherwise. Construction permits several entries only when every entry produces the same answer, so the sentence says the target is one representative and the answer is not a total over all of them (`DS-REQ-15`). |
| Material-volume sign note | `dataset.prompt_shell.material_volume_sign` | `answer_meaning=volume` and the target is a feature or a region with a material sign; the rendered sentence fills `material_sign_note` with a leading line break, and the placeholder is empty otherwise. |
| Reference-set preamble, one set | `dataset.reference_set.preamble.one` | The definition binds exactly one named reference set; `reference_set` is the capitalized set phrase and `category_label` is the set's `label.target_category` row. |
| Reference-set preamble, several sets | `dataset.reference_set.preamble.many` | The definition binds more than one named reference set; `reference_sets` is the joined list and `category_label_plural` is the first set's `label.category_plural` row. |
| Reference-set declaration | `dataset.reference_set.declaration` | A named set's declaration condition, the first item of the set's clue chain; `subject` is the set phrase without its determiner, capitalized, and `reference` is the declaration's rendered reference phrase. |
| Clue chain header | `dataset.clue.group` | A named set's chain or the target's chain; `subject` is the chain's phrase without its determiner, capitalized. |
| Question | `dataset.question.<answer_meaning>` | `answer_meaning` from the definition. |
| Property clue, threshold | `dataset.clue.property.threshold` | `clue_type=property`, check has `threshold`, subject is the target. |
| Property clue, range | `dataset.clue.property.range` | `clue_type=property`, check has `range`, subject is the target. |
| Property clue, threshold, named-set subject | `dataset.clue.property.threshold.set` | `clue_type=property`, check has `threshold`, subject is a named reference set; `article` is the indefinite article for the metric. |
| Property clue, range, named-set subject | `dataset.clue.property.range.set` | `clue_type=property`, check has `range`, subject is a named reference set; `article` is the indefinite article for the metric. |
| Property clue, face surface kind | `dataset.clue.property.face_surface_kind` | `clue_type=property`, check is a categorical feature `face_surface_kind`. |
| Property clue, direction | `dataset.clue.property.direction` | `clue_type=property`, check is the derived `angle` predicate against a program axis. |
| Property clue, position | `dataset.clue.property.position` | `clue_type=property`, check is a categorical feature `position`. |
| Relation clue, angle | `dataset.clue.relation.angle` | `clue_type=relation`, check is the derived `angle` predicate. |
| Relation clue, named | `dataset.clue.relation` | `clue_type=relation`, check is a named relation. |
| Relation clue, selected_by | `dataset.clue.relation.selected_by` | `clue_type=relation` with `selected_by`; the sentence is “the target selected <reference>”. |
| Comparison clue | `dataset.clue.comparison` | `clue_type=comparison`. |
| Aggregation clue, extreme | `dataset.clue.aggregation.extreme` | `clue_type=aggregation` with `aggregation_kind=extreme`; the subject is the remaining set, not the target. |
| Aggregation clue, rank | `dataset.clue.aggregation.rank` | `clue_type=aggregation` with `aggregation_kind=rank`; the ordinal is second through fifth. |
| Aggregated reference, extreme | `dataset.reference.aggregated.extreme` | A reference with `clue_reduction_form=aggregated` and `aggregation_kind=extreme`; the base is an earlier clue's set. |
| Aggregated reference, rank | `dataset.reference.aggregated.rank` | The same with `aggregation_kind=rank`. |
| Aggregated named-set reference, extreme | `dataset.reference.aggregated.named_set.extreme` | A reference with `clue_reduction_form=aggregated`, `aggregation_kind=extreme`, and `reference_set_label`; the base is a named reference set, and `label` is its label (`R1`). |
| Aggregated named-set reference, rank | `dataset.reference.aggregated.named_set.rank` | The same with `aggregation_kind=rank`. |
| Provenance clue, operation | `dataset.clue.provenance.operation` | `clue_type=provenance`, check has the typed `operation` expression. |
| Provenance clue, CadQuery profile | `dataset.clue.provenance.profile` | `clue_type=provenance`, check has the typed `cadquery_profile` expression. |
| Operation label | `dataset.provenance.operation_label` | The provenance clue's `operation` expression; `04` builds the `operation_label` text and chooses the definite or indefinite article from the expression. |
| CadQuery profile label | `dataset.provenance.profile_label` | The provenance clue's `cadquery_profile` expression; `04` builds the `profile_label` text, always indefinite. |
| Choice description | `dataset.choice.description` | `answer_format=multiple_choice`; once per choice, after its description is rendered. |
| Choice description, identity centroid | `dataset.choice.fact.centroid` | `answer_meaning=identity`; the entry's `description_point` at the stated coordinate precision, with the category's `centroid_point` measure. |
| Choice fact, face position | `dataset.choice.fact.categorical.position` | `ChoiceFact.categorical` with feature `position`. |
| Choice fact, face surface kind | `dataset.choice.fact.categorical.face_surface_kind` | `ChoiceFact.categorical` with feature `face_surface_kind`. |
| Choice fact, measurement threshold | `dataset.choice.fact.property.threshold` | `ChoiceFact.measurement` with `threshold`. |
| Choice fact, measurement range | `dataset.choice.fact.property.range` | `ChoiceFact.measurement` with `range`. |
| Choice fact, direction | `dataset.choice.fact.property.direction` | `ChoiceFact.measurement` with the derived `angle` predicate and an `axis`. |
| Choice fact, comparison | `dataset.choice.fact.comparison` | `ChoiceFact.comparison`. |
| Choice fact, named relation | `dataset.choice.fact.relation` | `ChoiceFact.relation` with a named relation. |
| Choice fact, measured-angle relation | `dataset.choice.fact.relation.angle` | `ChoiceFact.angle_relation`. |
| Choice fact, operation provenance | `dataset.choice.fact.provenance.operation` | `ChoiceFact.provenance` with the typed `operation` expression. |
| Choice fact, CadQuery profile provenance | `dataset.choice.fact.provenance.profile` | `ChoiceFact.provenance` with the typed `cadquery_profile` expression. |

A provenance choice fact's `provenance_label` is rendered from
`dataset.provenance.operation_label` or `.profile_label`, the same as a
provenance clue.

The seam sentence is copy, not a clue: it defines the target category and does
not narrow the candidate set. It states that a seam a curved surface uses to
close on itself is not an edge or a vertex, with the word chosen by the target
category. It scopes the definition to this CadQuery solid and adds that the seam
marks where the curved surface's parameterization closes: a representation
artifact of the kernel that built the solid, never a candidate, a reference, or
part of an answer. Like every other convention it is rendered in the conventions
block before the program, and `05` refuses an edge or vertex release whose
prompt omits it from that block (`prompt-content.md` sections 1.1 and 1.2).

The P0 question IDs are `identity`, `volume`, `area`, `length`, `distance`,
`angle`, `count`, `membership`, `position`, `extent`, `material_change`, and
`topology_change`. The P1 rank answer adds `rank`; a feature volume answer
selects `feature_volume` because the question names the removed material rather
than a bare volume (`DS-REQ-48`). A later-priority answer meaning adds its
question ID when its scope ships; it does not reuse another meaning's template.

The three property templates above (face surface kind, direction, position) and
the three label tables they use are schema version 2, and `prompts.yaml` ships
them. The pair-angle relation template `dataset.clue.relation.angle` is added
with `cadqa_prompt_v10`; it uses `label.comparator` and `reference`, so the
schema does not change. The P1 aggregation
clue templates (`dataset.clue.aggregation.extreme` and
`dataset.clue.aggregation.rank`) and the P2 validity question
(`dataset.question.validity`) are added when their scope ships. A count is an
answer meaning, not a clue, while `task-structure.md` section 8 leaves that
question open; it gets a clue template only if the question resolves in its
favour. The schema does not change; only the template set and `version` do.

The prompt shell is the only template that contains `code` and `list`
placeholders for the whole prompt. It places the conventions block, the program
text, the question and reference-set preamble, the clue block, and the choice
list in that order. The conventions block is the first line and matches
`prompt-content.md` section 1.1. Its `state_scope` placeholder is filled from
`TaskDefinition.state_scope`; P0 fills `the final solid state`. Its
`convention_note` placeholder is empty except when the prompt names added or
removed material, where `04` inserts the material-word paragraph on the next
line
of the same block, when the answer is `CadQuery workplane state`, where it
inserts the CadQuery workplane sentence after that, when the task has a
face–face or face–axis angle clue or answer, where it inserts the face-angle
sentence, when the target category is `edge` or `vertex`, where it inserts the
seam sentence, and when the answer-equivalent set holds more than one entry,
where it inserts the answer-equivalent target sentence. Several conditional
sentences are joined with a line break in the order material words, then
CadQuery workplane frame, then face angle, then seam rule, then
answer-equivalent target. Its `material_sign_note` placeholder
is empty except for a `Volume` answer over added or removed material, where `04`
inserts the material-volume sign sentence on the next line of the same block.
Its `reference_set_preamble` placeholder is empty when the task binds no named
set and starts with a space otherwise, so the preamble continues the question's
paragraph. The clue block is a `text` placeholder that `04` composes: one
numbered item per condition when the task binds no named set, and the subject
clue chains of `prompt-content.md` section 4.3 when it does. The shell has one
variant in P0; a layout change is a version change, not a seed-selected wording
variant.

The `target_label` value is the prompt-safe description of the bound subject.
For a scalar target it is the subject's category, not the enum key
`scalar_value`; the release `target_category` remains `scalar_value`. The
`target_phrase` value is the composed target phrase from section 4: it is used
by every non-identity question, and `target_label` is used by an identity
question and a choice description.

## 7. Variants

A template has one or more variants. Variants are alternate wording for the same
template ID and the same placeholders. `04` selects one variant
deterministically from the template ID and the task render seed, for example
`variant_index = hash(template_id, task_render_seed) mod len(variants)`. The
task render seed is derived from the release render seed and `task_id`. The
exact hash belongs to `04`; the contract is that the same task and release seed
always select the same variant.

Every variant must use exactly the declared placeholders. A variant that drops a
placeholder is rejected even if another variant uses it: the release must not
depend on which variant the seed picks.

A template with one variant may still use the list form. The file has one shape
for every template, so a later wording variant is a data addition, not a schema
change.

Variants are answer-free and use no variable name. They do not contain a task
reasoning step count, a hidden identifier, or a hint that identifies a
multiple-choice choice.

## 8. Validation

`04` validates the file before it renders any task. The validation rejects:

- a missing or unknown top-level key, namespace key, or template key;
- a `schema_version` that is not a positive integer;
- an empty `version`;
- a namespace other than `dataset`;
- a template ID that does not start with its namespace;
- a duplicate template ID;
- a template with no variants, or a variant that is empty or not a string;
- a placeholder used in a variant but not declared;
- a placeholder declared but not used in a variant;
- a placeholder with no form, or a form outside the closed set;
- a `label.<table>` form whose table is absent from the namespace;
- a label table with an empty key or an empty label;
- a missing required P0 template ID.

A malformed file is a release defect, not a task defect. `04` stops before it
writes a release row and names the file, the template ID, and the placeholder.
It does not fall back to a hardcoded string.

`05` validate and export release rechecks the rendered prompt: it is
answer-free, it contains no hidden identifier, and the manifest records the
prompt template version and `prompts.yaml` hash. A mismatch blocks the export.

## 9. Versioning and the release

`version` is the prompt template version. Bump it when rendered copy changes: a
variant is added or edited, a label changes, a template is added or removed, or
the selection rule changes which template a task uses. A comment-only edit does
not bump `version`.

`schema_version` is the file structure version. Bump it when a required key, a
placeholder form, a label table, or a namespace rule changes. A schema change
also bumps `version`, because the renderer changes.

The release manifest records `version` and the SHA-256 of the file bytes. The
file hash identifies the exact artifact; the version identifies the copy
semantics. A release row's `prompt_sha256` identifies the rendered prompt. The
three values together make a prompt reproducible.

## 10. Evaluation harness

The evaluation harness owns its system prompt, answer instruction, and
submit-tool schema; they are not in `prompts.yaml` and not in the dataset
release. The harness builds them from a row's `answer_format` and
`answer_meaning`. A change to a harness prompt or tool does not change a dataset
release row: the dataset prompt and `prompt_sha256` stay the same (`DS-REQ-24`).
The dataset supplies no system prompt.

## 11. Adding or changing a template

To add a P0 template:

1. Add the template under the namespace's `templates` mapping. Use the next
   stable ID in the group.
2. Declare every placeholder with a form. Use `label.<table>` for closed display
   copy and `text` for a rendered description.
3. Add a row to the selection table in section 6 if the template covers a new
   task-definition value.
4. Add the required ID to the validator's required list if the template is part
   of the P0 contract.
5. Bump `version`.
6. Run the Go prompt-template loader test and the docs checks. That test is
   `missing` until `04` lands; there is no Python prompt validator.

To change wording, edit an existing variant or add a new one; do not add a new
template ID for the same prompt part. To change the prompt layout, edit
`dataset.prompt_shell`; do not hardcode the change in `04`.

## 12. What is not here

- Task construction and answer resolution: `03b` construct task definitions.
- Release validation and export: `05` validate and export release.
- The release consumer contract: `../requirements/release-dataset-contract.md`.
- The prompt content requirements: `../requirements/prompt-content.md`.
