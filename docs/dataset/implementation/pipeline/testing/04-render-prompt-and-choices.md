# 04 render prompt and choices — adversarial integration test (TDD)

**Parent:** [`00-testing-strategy.md`](00-testing-strategy.md).

**Contract under test:**
[`../04-render-prompt-and-choices.md`](../04-render-prompt-and-choices.md), with
the column mapping in
[`../../../requirements/release-dataset-contract.md`](../../../requirements/release-dataset-contract.md)
section 4 and the template schema in
[`../../prompt-templates.md`](../../prompt-templates.md).

## Happy-path integration test (test-first, adversarial)

`test_04_render_happy_path_adversarial` — renders the golden definition over the
golden program with the fixture `prompts.yaml`, and asserts the release row read
back through the reader `05` validate and export release uses.

**Given** the golden record's definition, its normalized program, and a
`RenderConfig` with a fixed release seed and a template set whose variants,
labels, and placeholders are all declared.

**When** `04` renders.

**Then** assert the release row:

- `prompt` starts with the frame convention line, which names the direction
  frame and the task's state scope (P0: the final solid state), then the program
  text verbatim inside a fenced block, then the question, then the two clues in
  canonical order and numbered; a solid-state question says `the final solid
  state`;
- `12.57`, the gold answer, does not appear anywhere in `prompt`;
- `prompt_sha256` equals the SHA-256 the test recomputes over the `prompt` UTF-8
  bytes, with no trailing newline added;
- `choices` is empty, because the answer format is a number;
- `clue_types` is the clue type sequence of `clue_reduction_form_profile`, so
  the two columns cannot disagree;
- `clue_operations` has the same length and order as `clue_types`, and every
  entry is a member of the closed clue-operation vocabulary;
- `gold_answer`, `answer_evidence`, and `answer_sha256` equal the definition's
  typed values byte for byte after canonical encoding. The fixture's exact gold
  number has a form a serializer would change, so a re-serialization fails here;
- `answer_schema_version` is copied unchanged;
- every column the release contract marks required is present, and no column is
  invented.

`test_04_renders_only_selected_tasks` — a candidate pool of two definitions with
a `ReleaseSelection` that names one writes one release row; the unselected
candidate produces no row and no failure, because selection, not rendering,
decides the release sample.

`test_04_multiple_choice_pool` — a five-entry pool renders five choice lines in
the pool's recorded order with its labels `A` to `E`, the `choices` column holds
one `{label, candidate}` per entry in the same order, and `gold_answer.label` is
the correct label. Exactly one choice line is prefixed with the gold label, and
nothing marks it as correct. A pool that is reordered, relabelled, or trimmed
fails. An identity pool's candidate in `choices` is the description rendered for
that option, not the entity ID (`DS-REQ-44`). An identity option line is the
candidate's centroid at the stated coordinate precision; a repeated centroid is
a duplicate description and stops the render.

`test_04_choice_fact_rendering` — each non-identity `ChoiceFact` selects its
`dataset.choice.fact.<shape>` template (the check shape, not only the union
group), the rendered descriptions are distinct,
and no description states the answer value. A provenance fact renders the
operation or CadQuery profile label from the same template a provenance clue
uses. A fact with no template stops the render before a row is written; `04`
does not fall back to an identifier. An identity entry with no
`description_point` stops the render.

`test_04_reference_article` — a filtered reference that selects several members
takes `an` before a vowel sound (`an edge`) and `a` before a consonant sound
(`a face`), while a one-member set stays definite (`the edge`). No rendered clue
text matches `a [aeiou]`; the regression is the article, not the set size. The
clue-render tests pin the closed connector vocabulary of `DS-ADR-26`: a change
to `facing`, the touching form, `whose`, or the earlier-clue plural is a
renderer change and shows up there, not in a `prompts.yaml` template.

`test_04_reference_set_chains` — a definition with one named reference set
renders the preamble after the question in the same paragraph, then one clue
chain per subject. The set header is `Face R1:`; its chain opens with the
declaration condition, the set clues follow in canonical order, and the target
chain follows. Every item carries one continuous number across the chains, and a
versioned set reference cites the presented number, not the canonical clue
order. A definition with two sets renders the plural preamble and one chain per
set in declaration order. A definition with no named set renders no preamble and
no header. The declaration item renders `dataset.reference_set.declaration` and
takes its determiner from `declared_count`; a count below two stops the render,
because a declaration narrows a category and the constructor keeps at least two
members. A set-subject measurement clue
renders `Face R1 has an area less than 181.` through
`dataset.clue.property.threshold.set` or `.range.set`, while the target keeps
`The area of the target face is ...`. A clue whose set label is not declared
stops the render instead of dropping the clue. A member-level named-set read
renders the plural `category_plural` row (`the faces in R1`), while a direct
read stays singular (`face R1`), and a member-level binding routed through the
singular builder stops the render. The Go tests are
`TestProjectRendersTheNamedReferencePreambleAndChains`,
`TestProjectRendersSeveralNamedSets`,
`TestPresentedClueNumbersCountsTheDeclaration`,
`TestRenderClueBlockRejectsAClueOutsideEveryChain`, and
`TestMemberLevelNamedSetReadSelectsThePluralNoun`.

`test_04_plain_decimal_text` — a threshold of `1e-09` renders `0.000000001` and
a threshold of `22384` renders `22380`, both outside the program fence; a
coordinate rendered from a tiny value has no exponent in any component; and a
numeric choice candidate is plain decimal text. The test scans the rendered
prompt and every `choices[].candidate` for an exponent form and fails on a
single hit.

`test_04_provenance_label` — a provenance clue's typed operation or a CadQuery
profile expression renders `dataset.provenance.operation_label` or
`.profile_label` with the method or CadQuery profile kind, never a program
line. The operation label is definite only when the program holds one operation
with the method and indefinite otherwise; the CadQuery profile label is always
indefinite. A check that carries an operation or a CadQuery profile graph ID or
a program line is a schema error, not a rendered phrase.
`TestClueRendersAProvenanceOperation`,
`TestClueRendersAnIndefiniteProvenanceOperation`, and
`TestClueRendersAProvenanceCadQueryProfile` implement the check.

`test_04_position_parameter` — a Position question renders the
`label.position_parameter` entry for the `point_kind`, never the coordinates, so
the answer value does not appear in the question.

`test_04_region_material_phrase` — a region target renders "the target added
material" or "the target removed material" from `TargetBinding.region_sign`, and
a region reference renders "a CadQuery operation's added/removed material" from
`BindingRef.region_sign`. The rendered prompt contains no "region", the region
reference keeps that phrase for a one-member and a several-member set, its
condition follows as "whose ...", and a region target or reference with no sign
stops the render as a `03b` defect. A test pins that the phrase is not the
definite "the material a CadQuery operation adds/removes", whose condition a
reader can take as the union of every operation's material.

`test_04_multi_body_convention` — a definition with
`target_state_multi_body=true` renders "The solid state is a compound of several
disjoint bodies; its faces, edges, vertices, and measurements are those of the
whole compound." as the first line of the conventions block, before the program
fence; a definition with the field false renders no such sentence. The sentence
is a convention, so it never appears after the program text or inside the clue
block.

`test_04_region_material_convention` — a region target, and a face target whose
clue reference carries a region sign, each render the material-words paragraph
("Added material is the material a CadQuery operation's result contains ...")
as the second line of the conventions block. A target with no region
target or reference renders no material sentence, and a CadQuery workplane-state
answer renders both conditional sentences on their own lines in the order
material words, then CadQuery workplane frame.

`test_04_material_volume_sign_convention` — a feature volume and a region
volume with a material sign each render "The volume of added or removed material
is a positive magnitude. Only a material change is signed: added material is
positive and removed material is negative." as the last sentence of the
conventions block, before the program fence. A solid-state volume and a feature
area render no such sentence. The rendered prompt never states the sentence
after the program text, after the question, or inside the clue block; `05`
refuses the same shape at release time
(`test_05_material_volume_sign_convention`).

`test_04_face_angle_convention` — a face target with a face–face or face–axis
angle clue or answer renders "An angle between two planar faces is the angle
between their outward normals; an angle between a planar face and a directed
program axis is the angle between the face's outward normal and that axis. Only
a planar face has a single outward normal, so a curved face is not part of an
angle between faces or between a face and an axis." in the conventions block
before the program fence. A face target with no angle clue or answer, and an
edge–edge angle target, render no such sentence. The rendered prompt never
states the sentence after the program text, after the question, or inside the
clue block; `05` refuses the same shape at release time
(`test_05_face_angle_convention`).

`test_04_seam_convention` — an edge target renders "Assume a seam that a curved
surface uses to close on itself is not an edge of the solid. For this CadQuery
solid, a seam marks where the curved surface's parameterization closes: it is a
representation artifact of the kernel that built the solid, never a candidate, a
reference, or part of an answer." in the conventions block before
the program fence, and a vertex target renders the same sentence with "vertex".
The sentence is absent for every other target category. The rendered prompt
never states the seam rule after the program text, after the question, or inside
the clue block; a prompt that carried it there fails the test. `05` refuses the
same shape at release time (`test_05_seam_definition`).

`test_04_answer_equivalent_convention` — a definition whose answer-equivalent
set holds two entries renders "More than one candidate can satisfy the clues,
and every one that does has the same answer. The target is one of them; give the
answer for one target, not a total over all of them." as the last sentence of
the conventions block before the program fence, after the seam sentence when the
target is an edge. A definition whose set holds one entry renders no such
sentence and leaves the block byte-identical. The rendered prompt never states
the sentence after the program text, after the question, or inside the clue
block; `05` refuses the same shape at release time
(`test_05_answer_equivalent_convention`).

`test_04_centroid_measure_label` — a `centroid_x`, `centroid_y`, or `centroid_z`
reading renders the `label.metric` row keyed `centroid_<axis>_<category>`: "area
centroid" for a face, "length centroid" for an edge, the vertex's own
coordinate, and "center of mass" for added or removed material or a solid state.
An identity choice description renders the category's `label.centroid_point`
row, so its option line says "area centroid", "length centroid", "position", or
"center of mass", never a bare "centroid".
`TestChoiceDescriptionNamesTheCentroidMeasure` implements the identity-choice
half; a category with no centroid point stops the choice render.
A comparison whose subject and reference are different categories uses each
category's label, so the clue never says bare "centroid X coordinate".

`test_04_seed_selects_a_variant` — a template with two variants renders the same
variant for the same release seed and `task_id`, and a changed release seed
selects a different variant for at least one of twenty tasks. The test asserts
the selected text, not an internal index.

`test_04_parallel_merge` — rendering the same definitions in parallel produces a
table byte-identical to the sequential render, merged by `task_id`.

`test_04_row_resume_appends_a_revision` — with a committed part, an unchanged
render writes no part and leaves the committed part byte-identical; a changed
answer keeps the `task_id` and appends a superseding row in the next revision
part. The part's `cadqa.artifact_identity_sha256` is the hash of its sorted
`(task_id, row content identity)` pairs.

`test_04_newline_collapse` — a rendered part containing three newlines collapses
to two, and the prompt ends with one newline after its last part whether or not
the choice list is empty.

**TDD pin:** pins the prompt layout order, the answer-free prompt, the
`prompt_sha256` bytes, the copied answer text, the choice block, the
seed-selected variant, and the newline rule before `04` exists.

## Failure-mode tests

- `test_04_missing_template` — a template set without `dataset.question.length`
  stops the render before any row is written and names the template ID.
- `test_04_placeholder_declaration` — a placeholder used but not declared, one
  declared but not used, and one declared with no form each stop the render and
  name the file, the template, and the placeholder.
- `test_04_definition_field_missing` — a definition missing a field the template
  needs stops the render and reports a `03b` defect. It does not drop the task,
  because rendering must not reject a definition.
- `test_04_namespace_isolation` — the file's only namespace is `dataset`; an
  `evaluation` namespace is a validation error, because the evaluation harness
  owns its own prompts (`DS-REQ-24`).
- `test_04_no_partial_release` — a failure on the last of ten tasks leaves no
  release table at all, not nine rows.

## What this does not prove

- That the definition is valid. That is
  [`03b-construct-task-definitions.md`](03-task-generation/03b-construct-task-definitions/README.md).
- That the selection is balanced. That is
  [`03d-select-release-tasks.md`](03-task-generation/03d-select-release-tasks.md).
- That the release passes its checks. That is
  `05-validate-and-export-release.md`.
- That the wording is good. That is the review gate.
