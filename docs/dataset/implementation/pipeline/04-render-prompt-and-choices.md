# Pipeline stage 04 — Render prompt and choices

**Purpose:** turn a task definition into the exact model-facing prompt
and, for multiple choice, the rendered choice set.

**Input/output contract:** [`io-contracts.md`](io-contracts.md).

## Scope

- Render the prompt from program text, question, reference sets, task clues,
  choices, and answer instruction.
- Prefix the prompt with the conventions block from `prompt-content.md` section
  1.1. Its fixed sentences are not a per-task variant. It names the direction
  frame and the task's state scope from `TaskDefinition.state_scope`; a
  final-scope task names the final solid state, and an intermediate-scope task
  names the state its `state_operation` produced (`DS-REQ-08`). A prompt that
  names a region target or a region reference appends the conditional
  material-word paragraph to the same block, so `the target added material` is
  defined before the question (`DS-REQ-47`). A `CadQuery workplane state` answer
  appends the conditional workplane sentence after it, so the local x direction
  is defined before the question. A prompt whose answer-equivalent set holds
  more than one candidate appends the answer-equivalent target sentence, so the
  definite target phrase names one representative and the answer is not a total
  over every matching candidate (`DS-REQ-15`). A prompt with none of these
  conditions keeps the fixed block unchanged.
- Keep the prompt answer-free.
- Render task clues in the definition's canonical order in P0. A seeded
  permutation that respects reference dependencies is P1; it is derived from the
  task render seed, and clue wording uses presentation positions.
- For multiple choice, render the definition's labeled choice pool in its
  recorded order. Do not reorder, relabel, re-bind, or recompute (`TG-8`).
- For P2 multiple choice, render the validated near-miss choice pool produced by
  `03`.
- Emit dataset release rows with the prompt and answer columns.

## Release projection

`04` owns the `TaskDefinition` to release-table projection. It renders only
the definitions the `03d` `ReleaseSelection` names; an unselected candidate
stays in the candidate pool and is neither rendered nor exported. The column
mapping is in the
[release contract](../../requirements/release-dataset-contract.md), one row per
column, so it is written once.

- Copy the definition fields unchanged, including `clue_reduction_form_profile`,
  which `05` validate and export release reads for clue reduction form coverage.
- Derive `clue_operations` from `task_clues[].check` in the same order, so the
  release carries the clue operation sequence the review gate and the evaluation
  report read. A clue with no operation is a projection defect, not an empty
  entry.
- Copy `definition_sha256` unchanged. `05` joins the task review ledger on it,
  so the review gate can tell that the definition the reviewer saw is the one
  the release row projects (`MC-115`).
- Render an identity choice description from the entry's `description_point`,
  the category's `centroid_point` measure, and
  `dataset.choice.fact.centroid`, then wrap it by
  `dataset.choice.description`. Render a non-identity multiple-choice
  description from the entry's typed `ChoiceFact` list, one
  `dataset.choice.fact.<kind>` phrase per fact, joined in the entry's recorded
  fact order, then wrapped by `dataset.choice.description`. A provenance fact's
  label uses the same operation or CadQuery profile label template as a
  provenance clue. A missing point or a fact with no template stops the render;
  `04` does not fall back to an identifier.
- Copy the label and the rendered description of every choice-pool entry into
  the `choices` column. For an identity choice that description is the option
  text `04` writes into the prompt, never the entity ID. The typed
  distinguishing facts stay in the definition, because the release does not
  carry them.
- Render a provenance clue's operation or CadQuery profile label from the typed
  expression with `dataset.provenance.operation_label` or `.profile_label`.
  `03b` stores no prose and no operation or profile graph ID.
- Copy the typed answer value and answer evidence. `03b` construct task
  definitions already produced them, and `04` never re-serializes or recomputes
  the gold answer value. A numeric choice candidate is exact in the definition;
  `04` renders it at the release precision for the option text.
- Compute `prompt_sha256` over the `prompt` UTF-8 bytes after rendering.
- Derive `clue_types` from `clue_reduction_form_profile`, so the two columns
  cannot disagree. Check that `task_clues` and the clue reduction form profile
  have the same length and clue type order before writing either sequence.
- Copy `answer_sha256`. Do not recompute it: it covers a fixed set of answer
  fields in a canonical form, and a second implementation would make a mismatch
  ambiguous between a changed answer column and two serializers that drifted.

The identity choice description renderer is `exists`: `04` renders the option
description from the entry's typed facts and copies that text into
`choices[].candidate`, so an identity pool carries no entity ID
([`b-answer-semantics.md`](03-task-generation/03b-construct-task-definitions/b-answer-semantics.md),
`DS-REQ-44`).

Rendering may not invent a value. A projection that needs a field the definition
does not carry is a `03b` construct task definitions defect, not a rendering
decision.

## Rendering the reference-set preamble and clue chains

When `reference_sets` is non-empty, `04` renders a preamble sentence after the
question, in the same paragraph, and presents the clue list as one clue chain
per subject:

```text
What is the area of the target face? Face R1 is a reference face, and you need it to find the target:

Face R1:
1. Face R1 is a face whose area is greater than 30.
2. Face R1 has an area less than 150.
3. Face R1 has an area greater than 60.

Target face:
4. The target face is adjacent to face R1 from clue 3.
5. The area of the target face is greater than 100.
6. The area of the target face is less than 180.
```

The preamble selects `dataset.reference_set.preamble.one` for one set and
`.many` for several. The declaration item selects
`dataset.reference_set.declaration`; its reference phrase takes its determiner
from the set's `declared_count`, because `04` has no graph to count the members.
The set list is each set's capitalized category and label, joined with a comma
and a space; the predicate noun is the first set's
`label.target_category` row, or its `label.category_plural` row when there are
several sets. The clue list is one clue chain per subject. A chain starts with
`dataset.clue.group`: the set's reference phrase or the target phrase without
its determiner, capitalized, then a colon. The chain's items are the conditions
that define and narrow its subject, in reasoning order. A named set is undefined
until its declaration condition runs, so that condition opens the set's chain;
each set clue follows in canonical order. The target is already defined by the
question and the conventions block, so its chain begins with its first target
clue; a target chain with no target clue is omitted. Chains follow set
declaration order, then the target. Numbering is continuous across the chains,
and a `from clue N` citation uses the presented number, not the canonical clue
order. The label, category, and declaration condition come from the typed
binding. The declaration is a reference condition, not a task clue; as the set's
defining condition it opens the set's chain. A named set is never a task target,
so no question asks for it. The preamble and the chains are absent when the task
binds no named set; the clue list is then one flat numbered list.

## Rendering the clue list and the choice block

- The clue list is one clue chain per subject. A task with named sets presents
  each set's chain (its defining condition, then its set clues) and then the
  target's chain; the numbering is continuous across the chains. The template is
  selected by the clue's typed check shape (the selection table in
  [`../prompt-templates.md`](../prompt-templates.md) section 6), and every
  placeholder is filled from typed definition fields.
- A clue subject is the task target, rendered as `the target <category>`. A
  set clue's subject is its named reference set, rendered as `face R1`; it is
  not `the target <category>`. A set-subject measurement sentence selects
  `dataset.clue.property.threshold.set` or `.range.set` and reads
  `Face R1 has an area less than 150.`; the target keeps
  `The area of the target face is less than 180.` A region target is the
  exception: its
  `TargetBinding.region_sign` selects **the target added material** or **the
  target removed material**, and the prompt never says "region" (`DS-REQ-47`).
  A region target with no sign stops the render; it is a `03b` defect.
- A reference clue's `reference` is a noun phrase built from its `BindingRef`
  and clue reduction form. A `named_reference_set` reference renders as
  `face R1`, or `the face R1 from clue <n>` when the definition names the
  version, where `n` is the presented item number; it is not a filtered noun
  phrase. `04` has no graph: the reference
  set's size is the number of entity references the clue result carries, one
  per bound member, and the determiner follows it: `the` for one member, the
  indefinite article (`a` or `an`, by the first sound of the phrase) for
  several. A set bound by an earlier clue is plural. A member-level named-set
  read selects the plural `label.category_plural` row, so the phrase is
  `the faces in R1`; the shared phrase builder rejects a member-level binding
  that would render the singular object phrase. An `aggregated` reference
  is one entity: `the largest of the faces from clue <n>` or `the second
  largest of the faces from clue <n>` over an earlier clue's set, and `the
  largest of the faces in R1` or `the second largest of the faces in R1` over a
  named reference set. A `cross_state` reference is not a P0 or P1 render and
  stops the render.
- A region reference is **a CadQuery operation's added material** or
  **a CadQuery operation's removed material**, selected by
  `BindingRef.region_sign`; the indefinite determiner binds the operation, so
  the phrase is the same whatever the bound-set size, its one condition follows
  as `whose ...`, and the condition is read per operation, never over the union
  of every operation's material. It never renders "region".
- A centroid reading names its measure through the `label.metric` row keyed
  `centroid_<axis>_<category>`: **area centroid** for a face,
  **length centroid** for an edge, the vertex's own **X/Y/Z coordinate**, and
  **center of mass** for added or removed material or a solid state. A generic
  `centroid X coordinate` is not rendered when the category is known.
- A provenance clue's operation or CadQuery profile label is rendered from the
  typed expression by `dataset.provenance.operation_label` or `.profile_label`.
  The label names the method or the CadQuery profile kind; it never cites a
  program line. The operation label is definite only when the program holds one
  operation with that method, and indefinite otherwise; the CadQuery profile
  label is always indefinite.
- An identity choice description is `dataset.choice.fact.centroid` filled from
  the entry's `description_point`: the target category label, the category's
  `centroid_point` measure, and the three coordinates at the stated coordinate
  precision, then wrapped by `dataset.choice.description` with the entry's
  label.
- A non-identity choice description is the entry's typed `ChoiceFact` list: one
  `dataset.choice.fact.<shape>` phrase per fact, selected by the fact's check
  shape, joined with ` and ` in the entry's recorded fact order, then wrapped by
  `dataset.choice.description` with the entry's label. A fact phrase's reference
  is indefinite: the fact states an existential condition over its set.
- The choice block is one line per pool entry, in the recorded order, with the
  recorded label. The render stops if two entries render the same description,
  if a line carries a newline, or if a line does not start with its label.
  A description that needs a fact template the file does not carry stops the
  render; `04` does not fall back to an identifier.
- For an identity pool, the rendered centroid description is also the release
  `choices[].candidate`. For every other format the candidate is the answer
  value's canonical text.
- Every number the prompt writes outside the program fence is plain decimal
  text with no exponent (`DS-REQ-14`): a threshold, a range bound, a coordinate,
  and a choice candidate keep the canonical text their definition recorded, and
  `04` never renders a small or large magnitude as `1e-09` or `2.238e+04`. A
  probe point keeps its recorded digits and is not re-rounded, but it is still
  written in full.
- The prompt shell is filled last, in the order conventions block, program text,
  question and reference-set preamble, clue block, choice list.
  The program text's single trailing newline is removed so the closing fence
  follows it; everything else is inserted unchanged.

## Rendering inputs

`04` renders one task from three inputs. It runs one pass per program: it loads
the program text and its definitions once, renders every task, and flushes.

| Input | Role |
|---|---|
| `TaskDefinition` | The target, canonical clue sequence, answer, answer format, and labeled choice pool. It carries `program_id` and `program_sha256`, not the program text. |
| `NormalizedProgram` | The canonical program text selected by the definition's `program_sha256`. `04` does not re-normalize or reformat it. |
| `RenderConfig` | The validated `PromptTemplateSet` (template version and file hash) and the release `RenderSeed` (a stable integer). |

`04` derives the task render seed from `RenderConfig.release_seed` and
`TaskDefinition.task_id`. The same seed selects the wording variant and, in P1,
the clue permutation. The derivation is deterministic and part of the `04`
version; the manifest's `generator_version` identifies it.

`05` validate and export release records the release seed, the template version,
and the `prompts.yaml` hash in the manifest. The task definition does not carry
rendering provenance (`TG-7`). The release row carries the rendered `prompt` and
`prompt_sha256`; it does not carry a separate seed column because the release
seed plus `task_id` reproduces the task seed.

## Prompt copy comes from YAML, the reference phrase from the renderer

LLM-facing sentence and label copy is data, not Go code. Pipeline stage `04`
renders from the `generator/config/prompts.yaml`; it does not contain hardcoded
question, clue, or choice sentences. The file's schema, template IDs,
placeholder forms, label tables, and validation rules are in
[`../prompt-templates.md`](../prompt-templates.md).

- `04` reads the `dataset` namespace. The evaluation harness owns its own
  prompts and does not read this file.
- Templates cover the question, each clue sentence, choice descriptions and
  their typed fact phrases, and the operation and CadQuery profile provenance
  labels.
- `04` composes two phrases in Go. The **reference phrase** is the determiner,
  the condition connector, and the `from clue N` form, a closed vocabulary
  selected by the typed `BindingRef` and the bound set size. The **target
  phrase** is `the final solid state` for a solid-state target, the target
  material phrase for a region, and `the target <category>` otherwise
  (`prompt-templates.md` section 4, `task-structure.md` §2.1, `DS-ADR-26`). The
  label tables still supply the noun and every axis, position, metric,
  comparator, and threshold word either phrase fills. The render test pins the
  forms, so a wording change to either phrase edits `04` rather than
  `prompts.yaml`.
- A non-identity question fills `target_phrase`; an identity question and a
  choice description fill `target_label`, because a choice describes a candidate
  rather than the task target.
- The prompt shell's `state_scope` is filled from `TaskDefinition.state_scope`
  and `state_operation`. `final` is `the final solid state`; `intermediate` is
  `the solid state after <operation>`, rendered from the typed operation
  reference. A scope with no phrase stops the render. `convention_note` is
  filled from `dataset.prompt_shell.multi_body_convention` when the definition's
  `target_state_multi_body` is true, then from
  `dataset.prompt_shell.region_material_convention` when the prompt names added
  or removed material, then from
  `dataset.prompt_shell.workplane_convention` for a `CadQuery workplane state`
  answer, then from `dataset.prompt_shell.face_angle_convention` for a face–face
  or face–axis angle clue or answer, then from
  `dataset.prompt_shell.seam_convention` for an edge or vertex target, then from
  `dataset.prompt_shell.answer_equivalent_convention` when the definition's
  `AnswerEvidence.AnswerEquivalentSet` holds more than one entry, each on its
  own line; it is empty otherwise, and the empty value leaves the conventions
  block byte-identical.
- Each template has a stable ID and typed placeholders. `04` validates the file
  before rendering. A missing, extra, or untyped placeholder is a release
  defect, not a task rejection.
- Template variants are selected deterministically from the template ID and the
  task render seed, not by an LLM.
- The template version, `prompts.yaml` hash, and release seed are recorded with
  the release so the rendered prompt is reproducible.
- The YAML is answer-free. It must not contain gold answers, hidden identifiers,
  or generated answer data.
- P2 near-miss choice copy uses the same template mechanism.
- The conventions block is the first block of `dataset.prompt_shell` and matches
  `prompt-content.md` section 1.1. It is fixed, not a per-task variant. The
  multi-body sentence is the first conditional part, selected when the bound
  state is a compound of more than one body; it fills `convention_note` with a
  leading line break. The material-word paragraph is another, selected when the
  target is a region or a clue reference carries a region sign; it fills
  `convention_note` with a leading line break. The CadQuery workplane sentence
  is another, selected by answer meaning, and follows the material words in
  `convention_note`. The face-angle sentence is another, selected when the task
  has a face–face or face–axis angle clue or answer; it fills `convention_note`
  and says that a face angle uses outward normals and a curved face is not part
  of it. The seam sentence follows it, selected when the target category is edge
  or vertex; it fills `convention_note` and says "not an edge" or "not a vertex"
  from `label.target_category` and its article. The answer-equivalent target
  sentence follows the seam sentence when the definition's answer-equivalent
  set holds more than one entry; it fills `convention_note` and says the target
  is one representative and the answer is not a total over every matching
  candidate (`DS-REQ-15`). The material-volume sign
  sentence is selected when the answer is `Volume` over added or removed
  material; it fills `material_sign_note` and is empty otherwise. None of them
  restates a question
  or adds a task clue, and none appears after the program text.
- The renderer collapses a run of three or more newlines to two, so an empty
  `choices` list leaves one blank line at the end of the prompt.

The prompt template set is part of `RenderConfig`; `io-contracts.md` names the
input `RenderConfig`. A missing template ID or an invalid placeholder stops the
render before any release row is written. `04` renders the question, clues, and
choices first, then fills `dataset.prompt_shell` with those rendered parts. The
harness adds its own system prompt, answer instruction, and submission format;
`04` never renders them.

## Language and parallelism

- **Go:** prompt and choice rendering.
- Rendering is parallel per shard. A pass processes the programs of its shard
  one at a time in stable `program_sha256` order; a task definition is immutable
  and rendering has no shared mutable state.
- The release table has one deterministic writer. The writer merges rows by
  `task_id`.
- `04` renders the task set `03d` selected, not the whole candidate pool. Its
  pipeline stage identity names that set (`release_selection_task_set_sha256`,
  the sorted selected task ids) so a plan revision that selects the same tasks
  does not re-render them; a changed selection re-renders the release table.
- The release table is committed as deterministic shard parts. A `04` unit is
  one task; its identity is the definition content and render inputs, not the
  `03b` part hash
  ([`DS-ADR-07`](../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list)).
  A shard is flushed at most every 30 seconds or every `--flush-rows` rows,
  whichever comes first. Resume reads the committed parts and skips a `task_id`
  that is already present with the same content hash. A `task_id` whose content
  hash changed is superseded by the later render revision. A later render
  revision appends a part instead of rewriting an accepted one. The flush,
  persistence, and resume rules are in
  [`../run-contract.md`](../run-contract.md#4-incremental-parquet-persistence).

## No rejection

Rendering must not reject a task definition. Choice availability, choice
validity, target ambiguity, answer evidence, and uniqueness are decided in `03`.
Task quota planning is decided in `03a`. A rejection here is a defect in an
earlier pipeline stage. A missing template ID or an invalid placeholder is a
defect in `prompts.yaml`, not a reason to reject a task; `04` stops before
writing the release.

A panic or an unreadable template is a defect in this pipeline stage, not a task
rejection: `04` stops before writing the release, because continuing would write
a partial release under a valid identity.

A rendered choice block must have one line per pool entry, in the pool's order,
with the pool's labels. A block that does not is a defect in the template or the
renderer, and `04` stops before writing the release. It does not reorder,
relabel, or drop an entry to make the block fit.

## Not here

Gold-answer correctness and task validity (`03b`), task quota planning (`03a`),
and release export (`05`).
