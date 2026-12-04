# 04 render prompt and choices — answer-free release rows

> Authoritative: `../04-render-prompt-and-choices.md`
> Templates: `../../prompt-templates.md`
> Prompt content: `../../../requirements/prompt-content.md`

READ:

- `TaskDefinition` from `03b`, filtered to the `task_id` values the
  `ReleaseSelection` from `03d` names; an unselected candidate is not
  rendered
- `NormalizedProgram` selected by the definition's `program_sha256`; do not
  re-normalize or reformat
- `RenderConfig` → validated `PromptTemplateSet` (template version, file hash)
  and release `RenderSeed`

## 1 — Validate the template set

TRANSFORM:

- validate `prompts.yaml` per the template sub-document: exactly the known
  top-level, namespace, and template keys; exactly the `dataset` namespace, so
  the evaluation harness's own prompts stay outside this file (`DS-REQ-24`);
  a template ID starts with its namespace; no duplicate ID; at least one
  non-empty string variant; every placeholder used, declared, and typed; every
  `label.<table>` table present; every required P0 dataset ID present
- the first line of `dataset.prompt_shell` is the conventions block from the
  prompt-content sub-document; its fixed sentences state the direction frame and
  the task's state scope from `TaskDefinition.state_scope` (P0: final,
  `DS-REQ-08`). A `CadQuery workplane state` answer appends the conditional
  workplane sentence before the program text. A face–face or face–axis angle
  clue or answer appends the conditional face-angle sentence there. A `Volume`
  answer over added or removed material appends the conditional material-volume
  sign sentence there.
- the file is answer-free and contains no gold answer, hidden identifier,
  variable name, or step count
- a missing template ID or an invalid placeholder stops the render before any
  row is written; it is a release defect, not a task rejection
- never fall back to a hardcoded string

WRITE:

- (none)

## 2 — Render

TRANSFORM:

- `task_render_seed = derive(release_seed, task_id)`; deterministic and part of
  the `04` version
- `variant_index = hash(template_id, task_render_seed) mod len(variants)`
- select templates by part and definition field:
  - prompt layout: `dataset.prompt_shell`
  - multi-body convention: `dataset.prompt_shell.multi_body_convention` when
    the definition's `target_state_multi_body` is true; fill `convention_note`
    with a leading line break, or empty otherwise
  - material-word convention: `dataset.prompt_shell.region_material_convention`
    when the target category is `region` or a clue reference carries a region
    sign; fill `convention_note` with a leading line break, or empty otherwise
  - CadQuery workplane convention: `dataset.prompt_shell.workplane_convention`
    when `answer_meaning=cadquery_workplane_state`; append it after the
    material-word paragraph on its own line, or empty for every other answer
  - face-angle convention: `dataset.prompt_shell.face_angle_convention` when
    the task has a face–face or face–axis angle clue or answer; append it after
    the CadQuery workplane sentence on its own line, or empty otherwise
  - seam convention: `dataset.prompt_shell.seam_convention` when the target
    category is `edge` or `vertex`; fill `article` (`an` for an edge, `a` for a
    vertex) and `category_label` from the target category's
    `label.target_category` row and append the sentence to the same
    block on its own line, or empty for every other target
  - answer-equivalent target convention:
    `dataset.prompt_shell.answer_equivalent_convention` when the definition's
    `AnswerEvidence.AnswerEquivalentSet` holds more than one entry; append the
    sentence to the same block on its own line, or empty otherwise
  - material-volume sign: `dataset.prompt_shell.material_volume_sign` when
    `answer_meaning=volume` and the target is a feature or region with a
    material sign; fill `material_sign_note` with a leading line break, or empty
    otherwise
  - question: `dataset.question.<answer_meaning>`
  - property clue: `dataset.clue.property.threshold` when the check has
    `threshold`, `dataset.clue.property.range` when it has `range`
  - relation clue: `dataset.clue.relation`; comparison clue:
    `dataset.clue.comparison`
  - provenance clue: `dataset.clue.provenance.operation | profile` by the check
    field
  - choice description: `dataset.choice.description`, once per choice
  - choice fact phrase: `dataset.choice.fact.<shape>` by the fact's check
    shape, such as `categorical.position` or `provenance.profile` (the
    CadQuery profile expression)
- fill a question's placeholders from typed definition fields, never from the
  answer text:
  - `target_phrase` for a non-identity question, `target_label` for an identity
    question and a choice description; the phrase is `the final solid state` for
    a solid-state target, and a region target uses the `region_sign` on the
    target binding to select `region_added` or `region_removed`, so the prompt
    says "added material" or "removed material" and never "region";
  - `parameter_label` from `answer_parameter.point_kind` through
    `label.position_parameter`;
  - `point` from `answer_parameter.point` as `(x, y, z)`, using each
    coordinate's recorded decimal text;
  - `counted_label` from `label.counted_entity`, keyed by the count's evidence
    rule without its `_count` suffix;
  - `change_label` from `label.metric`, keyed by the material change's evidence
    rule without its `_change` suffix;
  - `category_label_plural` from `label.counted_entity`, keyed by the topology
    change's `answer_parameter.category`.
- fill a reference placeholder from the check's `BindingRef` and clue reduction
  form; the set size is the number of entity references the clue result
  carries, so a one-member set is definite and a larger set takes the
  indefinite article (`a` or `an`, by the first sound of the phrase); a set
  bound by an earlier clue is plural; the determiner and connector vocabulary is
  the renderer's (`DS-ADR-26`)
- a named reference set's direct and versioned read stays singular (`face R1`);
  a member-level read selects the plural `label.category_plural` row
  (`the faces in R1`), and a member-level binding routed through the singular
  builder stops the render (`prompt-content.md` §4.3)
- a region reference is "a CadQuery operation's added material" or "a CadQuery
  operation's removed material", selected by `BindingRef.region_sign`; the
  determiner binds the operation, so the phrase does not follow the bound-set
  size, the condition is per operation and never over the union of every
  operation's material, and the render never says "region"
- a centroid reading names its measure through the `label.metric` row keyed
  `centroid_<axis>_<category>`: area centroid for a face, length centroid for an
  edge, the vertex's own coordinate, center of mass for added or removed
  material or a solid state
  (`DS-REQ-47`)
- a pair answer's `reference` names the set its `reference_clue_id` clue bound,
  or the directed axis of a face-axis angle
- a missing label table or key is a task defect that names what is missing;
  never fall back to an identifier
- every number outside the program fence is plain decimal text with no
  exponent (`DS-REQ-14`); a threshold, bound, coordinate, and choice candidate
  keep the recorded canonical text, and a probe point keeps its recorded digits
  without re-rounding
- the conventions block's conditional sentences are joined with a line break:
  the material-word paragraph first, then the CadQuery workplane sentence, then
  the face-angle sentence, then the seam sentence
- render the question, the reference-set preamble, the clue block, and the
  choice list first; fill `dataset.prompt_shell` in this order: convention
  block, program text, question and preamble, clue block, choice list
- render clues in canonical order in P0; P1 applies a seeded permutation that
  respects reference dependencies, and clue wording uses presentation positions
- when the task binds named reference sets, render the preamble with
  `dataset.reference_set.preamble.one` or `.many`, then present one clue chain
  per subject: open each set's chain with its defining condition and then its
  set clues in canonical order, then the target's chain; prefix each chain with
  `dataset.clue.group`; render the declaration condition with
  `dataset.reference_set.declaration`, taking its determiner from the set's
  `declared_count`; read a set-subject measurement sentence as
  `Face R1 has an area ...` with `dataset.clue.property.threshold.set` or
  `.range.set`; omit an empty target chain; number continuously across the
  chains, and cite a versioned set by the presented item number; a clue whose
  set is not declared stops the render
- a task with no named reference set keeps one flat numbered clue list with no
  chain header
- the conventions block is the fixed first block of `dataset.prompt_shell`; it
  is not a per-task variant
- multiple choice: render `choice_pool` in its recorded order with its recorded
  labels (`TG-8`); never reorder, relabel, re-bind an entity, or recompute an
  answer
- an identity choice description is `dataset.choice.fact.centroid` filled from
  the entry's `description_point`, the category's `centroid_point` measure, and
  the three coordinates, then wrapped by `dataset.choice.description`;
  a non-identity multiple-choice description is one fact phrase per typed fact,
  joined with ` and ` in the entry's recorded order, then wrapped by
  `dataset.choice.description`; a fact phrase's reference is indefinite because
  the fact is existential
- the rendered choice block has one line per pool entry, in pool order, with
  pool labels; a mismatch stops the render before any row is written; never
  reorder, relabel, or drop an entry to make it fit
- collapse a run of three or more newlines to two, so an empty choice list
  leaves one blank line at the end of the prompt
- the prompt is answer-free and uses no variable name; a multiple-choice label
  is not answer data, because every label appears in the list

WRITE:

- (none)

## 3 — Project the release row

TRANSFORM:

- copy definition fields unchanged, including `clue_reduction_form_profile` and
  `answer_schema_version`
- derive `clue_operations` from `task_clues[].check` in the same order as
  `clue_types`; a clue with no operation is a projection defect
- copy `gold_answer` and `answer_evidence` as typed values; never re-serialize
  or recompute the gold answer value; a numeric choice candidate is exact in the
  definition, and `04` renders it at the release precision for the option text
- copy `answer_sha256`; never recompute it
- copy the label and the rendered description of every choice-pool entry into
  `choices`; an identity choice's candidate is the option description `04`
  writes into the prompt, and `description_point` stays in the definition
  (`DS-REQ-44`)
- `choices` is empty for every answer format other than multiple choice
- derive `clue_types` from `clue_reduction_form_profile`, in the same order, and
  check that `task_clues` has the same length and clue type order
- `prompt_sha256 = SHA-256(prompt UTF-8 bytes)` after rendering
- one row per selected `task_id`; rendering does not reject a definition, and
  an unselected candidate produces no row
- a `04` unit is one task; row identity is the definition content and render
  inputs, not the `03b` part hash; resume skips a `task_id` with the same
  content hash and a later revision appends a part; a changed content hash is
  superseded by the later revision (`DS-ADR-07`,
  `../../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list`)
- a projection that needs a field the definition lacks is a `03b` defect

WRITE:

- `ReleaseTable` → one row per task, in the release contract column order:
  `task_id, split, prompt, prompt_sha256, program_id, program_sha256, cadevolve_program_family_id, task_reasoning_step_count, target_category, clue_types, clue_reduction_form_profile, clue_operations, answer_format, choices (label, candidate), answer_meaning, geometry_required, gold_answer, scoring_rule, answer_schema_version, answer_sha256, answer_evidence`
