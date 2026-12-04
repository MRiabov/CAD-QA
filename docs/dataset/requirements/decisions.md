# Dataset requirements decisions

**Status:** active, 2026-11-21.

Requirements-level decisions for the CAD-QA dataset, in ADR format
([`../../docs-conventions.md`](../../docs-conventions.md)). A decision here
states a property of the dataset or of the task unit, without reference to which
pipeline stage computes it. Implementation decisions that span pipeline stages
are in [`../implementation/decisions.md`](../implementation/decisions.md);
decisions scoped to one pipeline stage or module are in that step doc's
`## Local decisions` or module `decisions.md`. The decision prefix is `DS-REQ-`.

The entries are grouped: the charter, the task unit, the answer, coverage and
balance, the release, and the specification. The grouping is editorial; the
numbers are the citation keys and never change meaning.

---

## DS-REQ-01 — Rebuild the dataset from first principles

- **Status:** accepted (2026-10-21).
- **Context:** The previous generator and documentation mixed good ideas,
  inherited names, and implementation-first choices. The result was hard to
  explain to a user and hard to check against its own claims.
- **Decision:** Start from the user outcome and a product PRD, then define the
  vocabulary, then write the technical specification. Archive the old
  documentation at `docs/_archive/dataset-pre-rebuild-2026-10-21/`; mark the old
  generator superseded; freeze the old release; keep no compatibility layer.
- **Consequences:** The replacement dataset may use a new task-file and
  answer layout. The old release may support a first training cycle, but it
  is not extended or repaired.

## DS-REQ-02 — A task and a question are different

- **Status:** accepted (2026-10-21).
- **Context:** Earlier documentation used "question" both for the whole dataset
  instance and for the interrogative sentence inside the prompt.
- **Decision:** A **task** is one dataset instance: a CadQuery program, a task
  target, a set of task clues, and one answer. A **question** is only the
  interrogative sentence in the prompt. The prompt also contains the program
  text, the task clues, and optional choices; the answer instruction is harness
  policy and is not dataset content.
- **Consequences:** Dataset code and documentation use "task" for the instance.
  Prompt documentation uses "question" only for the sentence.

## DS-REQ-03 — Compose tasks; do not enumerate task families, task types, or task patterns

- **Status:** accepted (2026-10-21).
- **Context:** A flat list of task labels mixed the target, the task reasoning
  step count, the answer format, and the measurement. Enumerating every
  combination would be limiting and would force an engineer to write logic for
  each combination.
- **Decision:** A task is composed from separate dimensions: the task target,
  the ordered task clues, the task answer step, the answer format, and the
  answer meaning. The generator composes these dimensions from the CAD graph.
  There are no task families, task types, or task patterns.
- **Consequences:** Coverage and balance are reported by the dimensions, not by
  a flat label list. A new combination of dimensions does not require a new code
  path.

## DS-REQ-04 — A clue is one narrowing statement, described by clue type and clue reduction form

- **Status:** accepted (2026-11-20); renamed 2026-11-24.
- **Context:** An earlier draft described each clue by a derivation-depth ladder
  (`S0`–`S5`) and each answer by a four-level ladder (`A0`–`A3`). Both were
  invented partitions with no precedent in the prior-art survey. The ladder also
  implied that one clue could contain several task reasoning steps, which
  contradicts the rule that a clue is one narrowing statement. The word
  "stratum" was read as a frequency target, which is a different axis.
- **Decision:** A clue is one narrowing statement and one task clue step. It is
  described by its clue type — property, relation, comparison, aggregation, or
  provenance — and, when it has a reference, by the clue reduction form of that
  reference: `filtered`, `selected_in_earlier_clue`, `aggregated`, or
  `cross_state`. A clue with no reference has no clue reduction form. The
  2026-11-24 revision is `DS-REQ-29`: the term is `clue reduction form`, the
  values are `filtered`, `selected_in_earlier_clue`, `aggregated`, and
  `cross_state`, and a reference is a set. The answer step is described by
  `answer_meaning` and has no separate ladder. Task reasoning step count is the
  number of clue steps plus the reference condition steps plus the answer step.
  A clue's own condition is one clue step; a condition its reference states is
  one reference condition step (`DS-REQ-16`).
- **Consequences:** `clue_reduction_form` belongs to the clue's reference
  binding, not to the clue, so the property clue type carries none. Coverage is
  checked per clue reduction form for clues that carry a reference; the clue
  type stays in the per-task profile, so a pair breakdown is derivable. The
  support table is `clue-reduction-form-by-step`. "Stratified sampling" stays
  reserved for dataset-level composition; the frequency target for a clue type
  is a clue quota or clue share.

## DS-REQ-05 — Task text does not use variable names

- **Status:** accepted (2026-10-21).
- **Context:** Variable names are code-level identifiers. A BrowseComp-style
  task states the domain problem, not the implementation's internal names.
- **Decision:** Questions, task clues, multiple-choice descriptions, and answer
  instructions do not name variables. They describe an entity by its geometry or
  its role in the construction. The program text is the only place variable
  names appear. The answer format "variable name" is removed; identity answers
  use multiple choice.
- **Consequences:** Multiple-choice descriptions are geometric or construction
  descriptions. An LLM model cannot answer by matching a variable name; it must
  identify the entity from the construction. Internal graph identities may still
  use variable names.

---

## DS-REQ-06 — Question names the category; task clues are numbered

- **Status:** accepted (2026-10-21); revised 2026-12-01.
- **Context:** Prompt-content Q1 and Q2 were open. The question and the clue
  list need a fixed shape before prompt rendering can be specified. The
  2026-11-29 target-condition rule required a 0-clue question to state a
  condition; that rule was withdrawn on 2026-12-01 (`task-structure.md` Q9)
  because a condition that selects one entity is a hidden clue, not
  identification.
- **Decision:** The question always names the task target category and the
  answer meaning. It identifies the target and names its state scope; a
  solid-state target is `the final solid state`. The question does not state a
  narrowing condition. Task clues are a numbered list in reasoning order. The
  number is presentation, not a task reasoning step count.
- **Consequences:** The prompt renderer has one layout. A condition that removes
  candidates is always a numbered task clue and counts as one task clue step; a
  clue's reference conditions are counted separately (`DS-REQ-16`), so the
  clue-to-step mapping is one way and not one-to-one. A 0-clue task is valid
  only when its category has one candidate in the bound state scope, which `03b`
  construction enforces.

---

## DS-REQ-07 — A comparison clue names a filtered reference

- **Status:** accepted (2026-10-21); revised 2026-11-24, 2026-11-29.
- **Context:** `requirements/task-structure.md` Q1 asked whether a comparison
  task clue must name both entities. BrowseComp-style composition lets a later
  step use a result from an earlier step, and the dataset needs the same freedom
  without ambiguous references. The 2026-11-29 revision records why the
  earlier-clue half of that freedom is not a comparison in P0: the set an
  earlier clue left is the target's own surviving candidate set, so a comparison
  against it is the ordering predicate "not the maximum" (or "not the
  minimum"), which is P1 aggregation.
- **Decision:** A comparison task clue may name both entities or refer to a
  **filtered** set selected by an earlier task clue. It does not refer to the
  set an earlier clue left. Every reference is either filtered from the graph
  or selected earlier. The rule that a reference must resolve to exactly one
  entity is superseded by `DS-REQ-29` (2026-11-24). The reference does not add a
  task reasoning step.
- **Consequences:** `03a` and `03b` list comparison with `filtered` only; a
  pinned clue chain that compares against `selected_in_earlier_clue` is rejected
  with `unsupported_clue_combination`. A task is evaluated over one CAD graph
  per program. The per-task evaluation carries the current set of possible
  answers and bindings for entities selected by earlier clues. It does not need
  one graph per clue or one graph per solid state; earlier and later solid
  states and their relationships already live in the same graph.

---

## DS-REQ-29 — A clue reference is a set, reduced from the graph

- **Status:** accepted (2026-11-24). Supersedes the uniqueness rule of
  `DS-REQ-07` and the enum labels of `DS-REQ-04`.
- **Context:** A clue reference was a named graph element that had to resolve to
  exactly one entity. That made the vocabulary a list of names ("the cylindrical
  face") and made every condition ambiguous once it held for more than one
  entity: two faces can face +z, and a program can call `cutBlind` twice. The
  word "operand" described a lookup, which a condition is not.
- **Decision:** Every clue reference is a set of graph entities reduced by the
  clue: `filtered` (the entities of a category that satisfy conditions),
  `selected_in_earlier_clue` (the set an earlier clue left), `aggregated` (a set
  reduced to one member by an extreme or rank), or `cross_state` (the
  before/after state pair, P2). All four reduce a set; none creates one. A
  relation or comparison is true when at least one member of the reference set
  satisfies it; "every" is stated and never implied. Only the task target
  binding resolves to exactly one entity. The field is `clue_reduction_form`;
  "clue operand form" is retired.
- **Consequences:** The determiner belongs to the quantified noun. For a
  count-noun category, `a` states an existential condition, `the` plus a plural
  names a set bound by an earlier clue, and `the` names a description only when
  it selects exactly one element of its category in the program. A region
  reference quantifies the operation, not the material: **a CadQuery operation's
  added material** states an existential condition over operations, and the
  material is definite within the operation (`DS-REQ-47`). A region reference
  never varies its determiner with the reference-set size. The phrase quantifies
  the operation, not the number of regions, `a material` is not a grammatical
  indefinite, and a `the`/`a` swap would assert a uniqueness the phrase does not
  have. The typed binding carries the set expression, not a resolved entity
  (`MC-50`). Pair emission
  emits every member of a reference class up to one bound, so a set-valued
  reference reads a pair measurement (`DS-REQ-37`).

## DS-REQ-30 — A face direction is continuous; the graph stores the outward normal

- **Status:** accepted (2026-11-24).
- **Context:** Orientation was a six-value categorical feature. A face normal is
  a direction, so the label needed a tolerance and a rule for a normal that
  follows no axis, and neither was written: a face at 45 degrees had no defined
  value.
- **Decision:** A planar face carries its outward normal as a unit vector in the
  program frame. There is no orientation category and no closed set of axes. A
  clue about direction measures the angle between that vector and the axis it
  names, and states the number; "faces +z" is a rendering of a zero angle. The
  `Angle` measurement applies to a planar face and a directed program axis,
  0–180 degrees: the axis is named +z or -z, so an acute angle to the line would
  make both faces read as zero.
- **Consequences:** `OrientationAxis` is removed from the graph and
  `FaceAttributes` carries `outward_normal`. The categorical features are the
  face surface kind and position only. `dataset.clue.property.orientation` and
  `label.orientation` become `dataset.clue.property.direction` and `label.axis`.

## DS-REQ-31 — A clue reference states one condition

- **Status:** accepted (2026-11-24).
- **Context:** A reference is a set reduced from the graph (`DS-REQ-29`), and
  the prompt has to name that set in one noun phrase. The previous generator
  narrowed a reference through two steps of its own, as in the
  `parameterized_<target>_reference_<kind>_distance` families, which needs a
  second bound set and a wrapper around it.
- **Decision:** A reference phrase states exactly one condition, chosen from the
  following: the face surface kind, the position, a direction, a measured value,
  or an earlier clue. A referenced entity that needs two conditions is out of P0
  scope, and a task that narrows more than one set is deferred.
- **Consequences:** A measured direction ("within 45 degrees of +z") and a
  measured value ("whose area is greater than 10") are reference forms. The
  threshold is the narrowing strength and sits between two candidate values at
  least the clear-case margin from each. A centroid coordinate is a measured
  value with its own metric label (`centroid_x`, `centroid_y`, `centroid_z`), so
  it is a P0 reference form. An extreme or rank is not; it belongs to the P1
  aggregation scope.

## DS-REQ-32 — The provenance clue does not name a CadQuery workplane

- **Status:** accepted (2026-11-24).
- **Context:** The provenance clue could say the task target is built on a named
  CadQuery workplane. A program has one CadQuery workplane in practice, so the
  clue selected the whole body and narrowed nothing. A frame derived from a
  face, which is the common interesting case, has no phrase, and a custom frame
  has none either. The same reasoning applies to a reference and to an operation
  description: "the cutBlind operation on the XY CadQuery workplane" does not
  select an operation when the program has one frame.
- **Decision:** No prompt text names a CadQuery workplane: not a clue, not a
  reference, and not part of an operation description. It stays a graph entity
  and a P1 answer, the `CadQuery workplane state`.
- **Consequences:** `dataset.clue.provenance.workplane` is removed and
  `prompts.yaml` moves to `cadqa_prompt_v4`. `reference-forms.md` section
  [A CadQuery workplane](views/reference-forms.md#a-cadquery-workplane) states
  that no reference form exists, and `prompt-content.md` section 4 no longer
  offers a CadQuery workplane as a way to select an operation. `uses` and
  `derived_from` stay in the graph. A CadQuery workplane is a P1 task target
  (`DS-REQ-42`), so it is not part of the P0 task vocabulary.

## DS-REQ-33 — A probe is a point next to the state, on either side

- **Status:** accepted (2026-11-25); the probe-0 centroid is superseded by
  [`DS-REQ-55`](#ds-req-55--both-membership-probes-sit-next-to-a-face).
- **Context:** The second probe was "a seeded point inside the state bounding
  box" (`graph-content.md` §2.2). That names a region, not a procedure: it does
  not say how the point is drawn, what seed it uses, or what the clear-case
  margin is relative to. It also hides `false` for a convex state, because every
  point in the bounding box is inside or on the face surface. A membership
  answer whose second label cannot occur is not covered.
- **Decision:** A probe is a point next to the solid state's face surface, on
  either side, not a point in its bounding box. Probe 0 is the state centroid;
  probe 1 is drawn from the tessellated surface and offset by up to 1 mm on each
  axis. Both are quantised to a 0.1 mm grid before classification, so the point
  the prompt shows is the point the kernel classified. When probe 0 survives,
  probe 1 is redrawn until its label differs from probe 0's, so a state supplies
  one `inside` and one `outside` probe. The clear-case margin for a probe is
  `100 × geometric_tolerance × d`, `d` the state's bounding-box diagonal,
  because a point has no size of its own. The draw is seeded from
  `program_sha256`, `state_id`, and `probe_index`, so a rerun is byte-identical.
- **Consequences:** A state with positive volume supports both membership
  answers, so the membership cell is reachable on a plain box and no void is
  needed. `runtime_point_probes` carries the margin each probe was tested
  against. The sampler procedure is in
  `extraction/cadquery/algorithm/runtime.md`; `graph-content.md` §2.2 and the
  `02b` contract state the contract, not the draw.

## DS-REQ-34 — Every task clue must be necessary

- **Status:** accepted (2026-11-25).
- **Context:** "A clue narrows" is a local condition: the set after the clue is
  smaller than the set before it. A chain of locally narrowing clues can still
  be longer than the reasoning it encodes, because a later clue can imply an
  earlier one. On a box, "the area of the target face is less than the area of
  the face touching the bottom" (6 → 4) followed by "the target face touches the
  left of the bounding box" (4 → 1) leaves the same answer as the position clue
  alone, so the comparison costs a reasoning step and removes nothing. A rule
  that only constrains the final clue, "every non-final clue leaves at least two
  answers", passes that chain.
- **Decision:** Every task clue must be necessary. Removing it and running the
  remaining clues in order must leave at least two distinct answers, or change
  the answer, compared with `same_answer` at the task's precision (`DS-REQ-15`).
  A clue that passes neither test is redundant: it is dropped and the task
  shortened, or the chain is rejected; it is never kept to reach a task
  reasoning step count. The achievable step count of a chain is its clue steps
  plus its reference condition steps plus the answer step. Each target clue
  consumes one distinct wrong answer, so `m` distinct answers support at most
  `m - 1` target clues. A reference condition adds a step without consuming one.
- **Consequences:** The validity record carries the check as `clue_necessary`
  beside `clue_narrows` (`TG-1`), and a definition that fails either is a
  failure row. A clue chain over a continuous answer needs a candidate set that
  shrinks gradually, so those chains are shorter on average than identity
  chains. A gold record and a prompt example are checked the same way: an
  example whose clue can be dropped is a defect in the example, not a shape of
  task.

## DS-REQ-36 — Parallel and perpendicular are renderings of the angle

- **Status:** accepted (2026-11-25). The `angle` half of the pair emission
  consequence is superseded by `DS-REQ-39`.
- **Context:** `DS-REQ-30` made a face direction continuous: the graph stores an
  outward normal and a direction clue measures the angle to a named axis. Two
  relations survived that sweep, `parallel_to` and `perpendicular_to`, and they
  restate the `Angle` measurement at 0 or 180 degrees and at 90 degrees. They
  also disagree with `graph-content.md` §4.1, whose pair emission rule lists
  `distance`, `angle`, `coplanar_with`, and `coaxial_with` and omits both. A
  discrete relation makes the graph decide "parallel" at build time, with a
  tolerance, when the prompt can state the number instead.
- **Decision:** The graph stores the `Angle` measurement, not a parallel or
  perpendicular relation. Parallel is 0 degrees, or 180 degrees for two faces
  whose outward normals point opposite ways; perpendicular is 90 degrees.
  "Parallel" and "perpendicular" are render-time wording for those values, not
  graph values. A relation clue may state the angle between the task target and
  a reference, with a comparator and a threshold, so entity-to-entity direction
  stays expressible without a discrete relation. The face–face convention stays
  the angle between outward normals, 0–180 degrees.
- **Consequences:** `parallel_to` and `perpendicular_to` leave
  `graph-content.md` §3.3 and the P0 pair kinds; the P0 pair kinds are
  `distance` and `angle`. `coplanar_with` and `coaxial_with` stay P1 relations
  because neither reduces to one angle. `RelationType` loses both values in the
  graph, the prompt label table, and the oracle schemas. The prompt template
  `dataset.clue.relation.angle` renders the pair-angle clue, and `prompts.yaml`
  moves to `cadqa_prompt_v10`. A renderer may still say "parallel" or
  "perpendicular" for 0/180 or 90, but the clue and the answer carry the number.

---

## DS-REQ-37 — A pair is emitted for every member of a reference class, up to one bound

- **Status:** accepted (2026-11-25). Closes `MC-50` and the pair-emission half
  of `DS-REQ-29`. The `angle` half is superseded by `DS-REQ-39`; the `distance`
  half is refined by `DS-REQ-41` for the derived vertex/straight-edge subset.
- **Context:** `DS-REQ-29` makes a clue reference a set read existentially, but
  the pair emission rule still required one endpoint to resolve to exactly one
  entity. A reference set with two members could therefore read no pair
  measurement, which is the case `DS-REQ-04` was revised to allow. Three
  responses were available: emit the product for every member (unbounded),
  refuse a set-valued reference over a pair measurement (narrows the grammar
  `DS-REQ-29` had just widened), or emit it up to a bound.
- **Decision:** Pair kinds split by density. A sparse kind (`adjacent_to`, and
  the P1 `coplanar_with` and `coaxial_with`) holds for some pairs only, so every
  true pair is emitted with no reference restriction. A dense kind (`distance`,
  and `angle` between two planar faces) holds for every pair of its declared
  endpoint kinds, so it is emitted over a **reference class** — the set one clue
  reference names directly — for each class with at most
  `max_anchor_class_size` members. A class is emitted whole or not at all; an
  over-bound class emits no rows and is a graph data condition, not a defect. A
  task clue that needs an over-bound class is rejected with that reason. The
  constant is provisional at 8, and it is an implementation-scope constant
  measured once from the selected pool's reference-class size distribution and
  recorded with it, in the same way as `max_state_entities`. It bounds the
  reference vocabulary, not storage.
- **Consequences:** `graph-content.md` §4.1 states the bound and withdraws the
  claim that emitted pairs are linear in the entity count; `named entity` is
  retired in favour of **reference class**. The count is bounded by the constant
  times the candidate endpoints, not by the entity count alone, so the constant
  is the cost control. Truncating a class is excluded on correctness, not on
  cost: an absent pair row is indistinguishable from a pair that does not hold,
  so a partial class would make a clue's truth depend on which members were
  dropped. A complete program keeps all of its emitted pairs, because the
  entity-count constant still rejects an oversized state at graph construction.

---

## DS-REQ-08 — Tasks refer to the final solid state in P0

- **Status:** accepted (2026-11-20).
- **Context:** A CadQuery program produces a solid state after each solid state
  producing operation, and topology entities belong to one state. The
  same face can exist in several states with different measurements, so a task
  that does not bind a state has no well-defined possible-answer set and its
  answer can differ between snapshots.
- **Decision:** P0 tasks refer to the final solid state only. P1 adds one named
  intermediate state, identified by its producing operation. P2 adds
  before/after pairs for material-change and topology-change answers. The state
  is bound before the clue chain starts and is named in the user prompt; a clue
  never introduces it.
- **Consequences:** `TaskDefinition` carries `state_scope`, which is `final` in
  P0. The possible-answer set is defined per state scope. The prompt's fixed
  frame convention names the task's state scope from
  `TaskDefinition.state_scope` (`prompt-content.md` §1.1); P0 is the final
  solid state, and a solid-state target is named `the final solid state`, so the
  state is in the user prompt. A clue that needs another state is rejected
  rather than resolved by convention. An effect answer that reads the
  bound operation's recorded delta needs no second state, so material-change and
  topology-change answers are P0. Only an answer that compares two states waits
  for P2.

## DS-REQ-09 — Cross-state `same_as` is P2

- **Status:** accepted (2026-10-21).
- **Context:** Cross-state topology identity is ambiguous: kernel IDs change,
  faces can split or merge, and geometric fingerprints can collide. P0 does not
  need persistence to compare before and after states, count topology changes,
  or reason about material change.
- **Decision:** P0 and P1 use independent topology per solid state (Option C).
  `same_as` is P2 only, for explicit persistence tasks. When used, it records
  CAD graph evidence (kernel identity or a geometric fingerprint) and rejects
  ambiguous matches.
- **Consequences:** P0 and P1 implementation refers to an entity in a named
  solid state and does not depend on cross-state identity. P2 persistence work
  may use `same_as`. No second graph is needed; the relation lives in the same
  graph.

---

## DS-REQ-10 — Pair rows are state-scoped

- **Status:** accepted (2026-11-21).
- **Context:** The pair emission rule made pair rows a product of one endpoint
  set and the entity count, but it applied to every solid state. `DS-REQ-08`
  binds a P0 task to the final state and a P1 task to one named intermediate
  state, so pair rows for the other states were written, sorted, hashed, read by
  `03`, and never used. In the measured 1,000-program artifact, 82% of 20.1M
  relations were pairwise comparisons and there were 2,310 solid states, so the
  unused share is large.
- **Decision:** Pair relations and pair measurements are emitted only for the
  solid states the release implementation scope can bind: the final state in P0,
  the final and one named intermediate state in P1, and both states of a
  declared pair in P2. Per-entity measurements, containment relations, and
  effect measurements stay total over every state.
- **Consequences:** The dominant relation mass drops by roughly the number of
  unbindable states per program, and `02c` writes and `03` reads less.
  `implementation_scope` enters the `02c` identity so a cached graph cannot be
  reused across scopes with a different row set. A P1 or P2 release that binds
  more states emits more pair rows; that is a scope change, not a schema change.

## DS-REQ-11 — Drop 0-step tasks

- **Status:** accepted (2026-10-21); the 0-clue 1-step form confirmed by the
  owner 2026-11-25.
- **Context:** The previous docs allowed a task with no task clue step and no
  task answer step, so the lowest step count bucket was ambiguous and could be
  read as "no clue."
- **Decision:** Every task has at least one task reasoning step. The lowest step
  count in the release is 1. There is no 0-step category. The owner accepts a
  task with **no task clue** when its one task reasoning step is the answer step
  and the question identifies the target directly. This 0-clue 1-step form is
  settled and is not reopened.
- **Consequences:** The step-count target mix starts at 1 step (5%). The PRD no
  longer defines or generates 0-step tasks. The 1-step bucket is an ordinary
  part of the release, not a labeled subset (amended 2026-12-04). A 0-clue
  1-step task starts with `possible_answer_count = 1`; it is not evidence that a
  clue is optional when the target category has more than one instance.

---

## DS-REQ-12 — Answer meaning and answer format are separate

- **Status:** accepted (2026-10-21).
- **Context:** "Coordinate" and "bounding box" appeared as both answer meanings
  and answer formats, which blurred what the answer is about and how it is
  returned.
- **Decision:** An **answer meaning** is the semantic content of the answer:
  identity, volume, area, length, distance, angle, count, rank, membership,
  position, extent, CadQuery workplane state, material change, topology change,
  or validity. An **answer format** is the syntax the LLM model returns:
  multiple choice, number, integer, yes or no, 3D coordinate, bounding box, or
  structured object.
- **Consequences:** A position is returned as a 3D coordinate; an extent is
  returned as a bounding box. The technical specification needs a compatibility
  table from answer meaning to valid answer formats.

## DS-REQ-13 — Answers come from CadQuery or an exact rule, never an LLM

- **Status:** accepted (2026-10-21).
- **Context:** The dataset must be objectively checkable, and an LLM in the
  trusted path would make the correct answer unauditable.
- **Decision:** Every answer is produced by running the CadQuery program or by
  an exact derivation from the program and its geometry, and is recorded with
  answer evidence. No LLM writes or judges an answer.
- **Consequences:** A guessed or approximate value is not answer evidence. A
  task whose answer cannot be produced with answer evidence is rejected.

## DS-REQ-14 — The gold answer is exact; the release states one answer precision

- **Status:** accepted (2026-10-21); revised 2026-12-04.
- **Context:** The original rule rounded the stored answer to 4 significant
  figures and derived its tolerance from that text. The gold answer was
  therefore a display projection, not the measured value: a task whose true
  area was `16432.7` stored `16430`, and the exact value was not in the
  release. The rule also made precision and tolerance per-row data even though
  no task ever overrode either.
- **Decision:** The gold answer is the exact value the resolver measured or
  derived, stored without precision rounding. The release states one numeric
  precision for every numeric answer it carries: four significant figures. A
  numeric answer is rendered and scored by projecting the exact value to that
  precision; the projection is canonical decimal text with no exponent. The
  default grading tolerance is half a unit in the last place the projection
  reaches, but it is a derived scoring convention, not an answer column. There
  is no per-task precision or tolerance override.
- **Consequences:** `gold_answer.number_text` is the exact value; the release
  has no `tolerance` column. A consumer that displays the answer projects it at
  the release precision, and a scorer compares the submission's projection with
  the gold's projection, so it accepts exactly the values that render as the
  gold answer. `same_answer` uses the same projection, so answer uniqueness and
  scoring agree. The last stated place belongs to the projected value, not to
  the printed text: `2` at four significant figures is `2.000`, so its tolerance
  is `0.0005` even though canonical text strips the trailing zeros. A coordinate
  or bounding box takes the coarsest of its components' tolerances. Canonical
  decimal text is plain decimal notation: an optional sign, an integer part, an
  optional fraction, and never an exponent. A value is projected at the release
  precision and then written in full even when that is longer, so `1e-09` is
  `0.000000001` and `22384` is `22380`. The prompt prose, choices, and display
  use the same projected form, so a number reads the same wherever a release
  writes it.

---

## DS-REQ-15 — Answer uniqueness compares an answer-equivalent set

- **Status:** accepted (2026-11-20).
- **Context:** Entity uniqueness and answer uniqueness conflict. A measurement
  answer can have several entities that all produce the same number, which is
  answerable; an identity answer cannot, because two entities are two labels.
  Choosing one rule globally either rejects symmetric measurement tasks or
  admits ambiguous identity tasks.
- **Decision:** Answer uniqueness compares every entity in the answer-equivalent
  set using `same_answer`, a relation supplied by the answer meaning and the
  answer format. Identity answers compare entities; numeric answers compare
  canonical strings at the release precision (four significant figures); label
  answers compare labels. The chain search terminates on answer uniqueness,
  never on a set size of one.
- **Consequences:** The answer-equivalent set is recorded in the answer
  evidence. `same_answer` is the comparison the release grader performs, so a
  task cannot pass build-time uniqueness and fail scoring. A comparison clue
  uses the same precision to decide whether a measured difference is real. An
  identity answer in multiple-choice format requires a singleton set.
  `position`, `extent`, and the change answer meanings need their own equality
  rule before they ship.
- **Amended 2026-12-04:** A release prompt whose answer-equivalent set holds
  more than one entry states in the conventions block that the target is one of
  the matching candidates and that the answer is not a total over all of them.
  The definite target phrase then reads as one representative, and the set-sum
  reading is not defensible (`prompt-content.md` §1.1). Construction, the set
  membership, and grading are unchanged.

## DS-REQ-35 — One task per prompt identity

- **Status:** accepted (2026-11-25).
- **Context:** `DS-REQ-15` allows a value answer to leave several entities that
  share the answer. Two such witnesses can satisfy the same canonical clue
  sequence, so they render the same question, clues, and answer, while `task_id`
  differs only by the bound entity. The release would carry two rows for one
  task and repeat the prompt.
- **Decision:** Two definitions share a **prompt identity** when they agree on
  `program_sha256`, target category, a region target's sign, canonical task clue
  sequence, answer meaning, answer format, and choice pool. Construction groups
  definitions by prompt identity before acceptance. A group that agrees on the
  gold answer keeps one definition, chosen by stable candidate order, and
  records the others as `prompt_unique` duplicates; a duplicate is not accepted
  and does not consume quota. A group whose definitions disagree on the gold
  answer is a `prompt_ambiguous` defect, and the pass accepts none of them. The
  kept definition's answer-equivalent set still holds every equal-answer
  candidate.
- **Consequences:** A release row has a distinct prompt identity, so the release
  cannot repeat a prompt. `task_id` stays binding-specific, so resume and the
  definition-integrity rule are unchanged. A duplicate is a construction
  output, not a failure row.

## DS-REQ-16 — Task reasoning step count is the only measure

- **Status:** accepted (2026-10-21); amended 2026-12-01 for multi-step
  references.
- **Context:** The previous step-count targets were mathematically inconsistent,
  and the earlier "difficulty level" label was ambiguous about what is counted.
- **Decision:** A **task reasoning step** is a task clue step, a reference
  condition step, or a task answer step. **Task reasoning step count** is the
  number of task reasoning steps, and it is at most 10. A reference condition
  step is one condition a clue's reference states: an inline reference adds
  one, a reference to an earlier clue's set adds none because that clue counted
  it,
  and a named reference set adds one for its declaration condition and one for
  each set clue, so a set with `c` conditions adds `c` steps. A read of a named
  set adds none. The target mix for steps 1 through 10 is 5%, 10%,
  30%, 25%, 15%, 7%, 4%, 2%, 1%, and 1%. At least 80% of the release needs three
  or more task reasoning steps. A value answer has at most 9 non-answer steps;
  an identity answer has at most 10. A task clue step narrows the answer
  candidates directly or through a named
  reference set the answer depends on. A named set's defining condition is a
  reference condition step; each extra condition is a set clue and a step.
- **Consequences:** A 10,000-task release contains about 500 one-step tasks and
  8,500 tasks at three or more steps. The step mix's meaning changed on
  2026-12-01: a step counts a condition, not a clue statement, so the same task
  statement carries more steps than under the clue-count measure. Steps 6
  through 10 are P1 and ship only
  through the 6–10 release gate (`PRD.md` section 6.1). Product text says "task
  reasoning step count," not "difficulty level" or "reasoning depth."

## DS-REQ-17 — Check coverage and balance at every task reasoning step count

- **Status:** accepted (2026-10-21).
- **Context:** Global balance can hide a value concentrated at one task
  reasoning step count. Absolute percentages for a single step count do not work
  when each step count supports a different set of values.
- **Decision:** Coverage is checked at every task reasoning step count: every
  value supported at that step count must appear. Balance is checked at every
  step count using a **conditional release share**: a supported value's share at
  a task reasoning step count is between half and twice its share among the
  values supported at that step count. A step count with zero or one supported
  value for a dimension is coverage-only.
- **Consequences:** The run derives the task reasoning step support table. The
  technical specification must define how support and the conditional share are
  computed, and must report conflicts instead of dropping coverage. Target
  category stays coverage-only at each task reasoning step count, with a
  release-level cap.

## DS-REQ-18 — Clue reduction form is a coverage dimension in P0

- **Status:** accepted (2026-11-20).
- **Context:** Coverage requires a supported value to appear at all; balance
  requires its share at a task reasoning step count to stay within half to twice
  the conditional release share. Clue reduction forms are unevenly available:
  `selected_in_earlier_clue` needs an earlier clue, `cross_state` waits for P2,
  a property clue has no reduction form, and an aggregation with an `aggregated`
  reference is two clues. A balance range at a step count where a form cannot
  exist would be vacuous or would force invalid tasks.
- **Decision:** In P0, clue reduction form is a coverage dimension: every
  supported form appears at each step count where the support table says it is
  supported. Balance over clue reduction form is P1, once the support grid is
  dense enough for a proportional target.
- **Consequences:** `03a` adds clue reduction form as a coverage dimension with
  a minimum and no balance range in P0. The support table's
  `clue_reduction_form` rows decide which forms are required at each step count.
  A missing form at a step count is a coverage gap, not a balance problem.
  Coverage-only is a concession, not a good property: it guarantees that each
  form appears, not that the forms are usefully mixed, so a P0 release can
  concentrate one clue reduction form. P1 balance is the correction, and until
  it exists the clue reduction form distribution is reported but not enforced.
  Severe imbalance promotes the balance target into P0 for that release: the P1
  balance check is computed and reported without blocking, and a form below a
  quarter or above four times its conditional share is severe. The release is
  then rebalanced or the miss is recorded with its reason. The quarter and
  four-times bounds are provisional.

## DS-REQ-19 — Clue reduction form is reported as a descriptive breakdown, not a difficulty axis

- **Status:** accepted (2026-11-20).
- **Context:** `DS-REQ-16` makes task reasoning step count the only measure of
  task difficulty, and `DS-REQ-18` makes clue reduction form a P0 coverage
  dimension. Coverage alone does not show how the forms combine inside one task,
  and the per-task clue reduction form profile is already part of the
  definition.
- **Decision:** Every task definition records `clue_reduction_form_profile`, the
  ordered clue type and clue reduction form of each clue. The release reports
  aggregate coverage per task reasoning step count, and the per-task clue
  reduction form profile stays available. Clue reduction form is descriptive; it
  is not a difficulty label, and `DS-REQ-16` is unchanged.
- **Consequences:** The release table carries `clue_reduction_form_profile`, and
  `05` checks coverage per clue reduction form. The recorded entry keeps the
  clue type, so a `(clue_type, clue_reduction_form)` breakdown is derivable
  without a second support table. Benchmark results may name the step counts and
  clue reduction forms they cover, without ranking tasks by clue reduction form.

## DS-REQ-20 — A release dataset is one table

- **Status:** accepted (2026-10-21).
- **Context:** Earlier drafts split the task and answer into two tables to keep
  the answer out of the LLM-facing artifact. That conflated the prompt, which
  is what the LLM model sees, with the release artifact. The release must
  contain answers for training and scoring; the evaluator selects columns.
- **Decision:** A release dataset is one `release.parquet` table, one row per
  task, with prompt and answer columns. The prompt column is answer-free. The
  answer columns hold the gold answer, scoring fields, and answer evidence. A
  prompt-only view is derived when a consumer needs one. Parquet is canonical;
  JSONL is an optional export.
- **Consequences:** The minimum artifacts are `release.parquet`,
  `manifest.json`, `dataset-card.md`, and `failures.parquet`. No separate answer
  table, program table, or answer evidence table is needed initially. The
  task reasoning step support table is a run input to the checks and is not a
  release file. The evaluation harness must pass only `prompt` to the LLM model.
  The structure is defined in `requirements/release-dataset-contract.md`.

## DS-REQ-21 — No separate answer-key container

- **Status:** accepted (2026-10-21).
- **Context:** "Answer key" is an assessment-artifact term. It entered the PRD
  as a file-layout concept before the dataset data model existed, which implied
  a separate container that the product does not need. The release still
  contains answers for training and scoring; the prompt does not.
- **Decision:** The release dataset has tasks and their correct answers. The
  prompt contains no answer. There is no separate answer-key object. The
  technical specification chooses how answer columns are represented.
- **Consequences:** Product and terminology text say "correct answer" or "gold
  answer," not "answer key." A human-readable answer listing, if needed, is a
  release artifact chosen by the technical specification, not a dataset concept.

---

## DS-REQ-22 — Do not use public/private for dataset parts

- **Status:** accepted (2026-10-21).
- **Context:** "Public" and "private" are access scopes. Using them for dataset
  columns conflates visibility with permission and makes the data model sound
  like an access-control model.
- **Decision:** Use **prompt** for what the LLM model sees. Use **answer
  columns** or **answer data** for the gold answer and scoring material. Access
  control, if any, is a separate concern.
- **Consequences:** Dataset docs do not use "public" or "private" for dataset
  parts. The glossary marks the old column-set names as legacy.

---

## DS-REQ-23 — Answer columns are typed; the release carries a bounded evidence summary

- **Status:** accepted (2026-11-21); revised 2026-12-04.
- **Context:** The release stored `gold_answer_json`, `tolerance_json`, and
  `answer_evidence_json` as canonical JSON text, and `05` parsed them per row.
  `DS-ADR-03` bans per-row JSON on bulk paths, and `DS-ADR-04` measured JSON
  text at 41x the Parquet size and 57x the read time. `answer_evidence` also
  carried the full answer-equivalent set, which can hold one entry per candidate
  (up to `max_state_entities`), so "small enough to keep with the task" was an
  assumption, not a bound.
- **Decision:** The answer columns are typed Parquet structs: `AnswerValue` (a
  tagged union with exact canonical decimal text for numbers) and
  `AnswerEvidence`. The release carries the answer-equivalent count and the
  shared answer, not the full set; the full set stays in the task definition.
  `structured` is the only JSON text, for the CadQuery workplane-state answer,
  and `answer_schema_version` versions its shape. The per-row `Tolerance` column
  is removed by `DS-REQ-14`: the precision is a release-wide projection, and the
  tolerance is derived from the exact answer.
- **Consequences:** `05` validates typed fields instead of parsing JSON, and a
  release row cannot grow with the candidate count. `04` copies typed values and
  never serializes the gold answer. The exact text for numbers is canonical, so
  Go and Python still agree byte for byte. A consumer that read the old JSON
  columns is unaffected because no release has been published.

## DS-REQ-24 — The dataset prompt is the user message

- **Status:** accepted (2026-11-20).
- **Context:** The prompt could be delivered as a system prompt. Many training
  stacks strip or special-case the system role, and a dataset that ships its
  task as a system prompt trains an LLM model to treat a CAD-QA question as a
  standing instruction rather than a request. The dataset also should not own
  harness policy: retry rules, tool access, answer extraction, and the answer
  instruction and submission format belong to whoever runs the LLM model.
- **Decision:** The release `prompt` column is the user message. The dataset
  supplies no system prompt. A harness may add its own, and the dataset card
  says that the dataset does not.
- **Consequences:** Training blindly on the prompt column uses the normal
  user-turn shape. A harness that adds a system prompt does not change the
  release row, so `prompt_sha256` still identifies the dataset content. The
  frame convention stays inside the user message because it is task context; the
  answer instruction and submission format do not, because a consumer must be
  free to change them without rewriting the dataset prompt.

## DS-REQ-25 — Plausible near-miss distractors are P2

- **Status:** accepted (2026-10-21).
- **Context:** Multiple-choice choices must be real, unique, and non-leaking for
  P0 and P1. Examiner-style plausible near misses improve difficulty and audit,
  but they add an error-mode catalog, validation, and review work that is not
  needed for the thesis.
- **Decision:** P0 and P1 require real candidates. P2 requires every distractor
  to be a plausible near miss that fails at least one task clue or the answer
  step, with a recorded error mode. If enough plausible distractors cannot be
  generated, the task is rejected.
- **Consequences:** P0 and P1 can ship without the near-miss audit. P2 adds the
  error-mode catalog, choice audit, and review. The open question is Q6 in
  `implementation/pipeline/03-task-generation/03b-construct-task-definitions/README.md`
  until P2 is implemented.

## DS-REQ-26 — The thesis release ladder is 1–10; 6–10 is P1 and gated

- **Status:** accepted (2026-11-21).
- **Context:** The pre-rebuild ladder was `{2,3,4,5}` because synthesis floored
  at
  2. The paper promises up to ten hops, and the owner wants the thesis release
  to reach ten. The dataset PRD already includes 1-step tasks and drops
  0-step. A flat P2 for 6–10 would make the paper's 1–10 claim false.
- **Decision:** The thesis release targets task reasoning step counts 1 through
  10. Steps 1–5 are P0. Steps 6–10 are P1, not P2: they are part of the thesis
  release only when a synthesis pilot and a manual review pass the 6–10
  release gate in `requirements/PRD.md` section 6.1. If the release gate
  fails, the release is 1–5 and every result names that range; the paper
  must not claim 1–10. There is no 0-step task.
- **Consequences:** `balance.yaml` carries a 1–10 mix with a 6–10 tail and a
  P0-only fallback mix. The training docs' floor at hop 2 and the `{2,3,4,5}`
  references are superseded. The test split must report per-tier counts at
  6–10. The 6–10 cells are small, so per-tier significance is reported only
  when the cell is large enough; otherwise the paper reports the pooled 6–10
  slice. The general review gate (R-17) covers every tier 1–10; the 6–10
  sample is at least 30 tasks per tier, or every task if fewer.
- **Evaluation consumer (2026-12-01):** the evaluation study
  ([`docs/eval/requirements/prd.md`](../../eval/requirements/prd.md)) samples
  20 tasks per tier at steps 7–9 from the test split and needs the 30-task
  review per tier. Step 10 is optional and is not part of the study. The 6–10
  release gate applies to any tier the study uses. The release mix must carry
  enough tasks at each tier for the test split to hold the study's per-tier
  count; the 03 plan is where that allocation is made.

## DS-REQ-27 — Training, validation, and test splits

- **Status:** accepted (2026-10-21); corrected (2026-10-21); amended
  2026-12-04 to remove the warmup subset.
- **Context:** A small LLM model needs a lower-step entry point, and evaluation
  must not see training programs. The earlier decision labeled the 1-step
  bucket as a warmup subset; that label adds a release column, a manifest count,
  and a release check without changing which tasks are generated, and the
  product does not need a separate subset.
- **Decision:** One-step tasks are ordinary tasks in the release, not a labeled
  subset. Training, validation, and test are split by CADEvolve program family
  at approximately 70/15/15; the same family never appears in more than one
  part.
- **Consequences:** The release has no `subset` column and no warmup count. The
  test part is never trained on, tuned on, or used to choose an LLM model.
  `ETL-3` defines the program-family identity.

## DS-REQ-28 — Task definitions and task quota planning are specified together

- **Status:** accepted (2026-10-21); delivered in `03a`–`03d`, with `03d`
  release selection added by `TG-21` (2026-11-30).
- **Context:** The dimensions and balance rules do not define the set of tasks.
  "Enumerate all tasks" is ambiguous until the task identity, the valid-task
  set, and the task quota plan are defined.
- **Decision:** The task-definition contract defines the task tuple and
  canonical identity, the valid-task set, the validity oracle, exact task
  reasoning step count accounting, the typed clue predicate schema, the answer
  meaning to answer format map, the task quota planning and sampling algorithm,
  deterministic ordering, deduplication, serialization, and split assignment.
- **Consequences:** Implementation starts from the `03` contract.
  `requirements/task-structure.md` and this file define the target; `03a`
  defines planning, `03b` defines construction, and `03d` selects the release
  sample from the constructed candidate pool.

## DS-REQ-38 — R-5 is a P1 quality gate

- **Status:** accepted (2026-11-25).
- **Context:** R-5 was P0 but was phrased as LLM-model behaviour, and neither a
  construction rule nor a release check measured it. A per-task quality gate
  over the text-only derivability of an answer would need closed forms for
  booleans, CadQuery selectors, and topology, which is a symbolic CAD kernel.
  The CAD graph already records the operation that produced each entity and the
  state chain, so the answer's dependency depth is available without a second
  geometry engine.
- **Decision:** R-5 is P1. `03b` runs a `shortcut_resistance` quality gate on a
  shape-required definition. The quality gate resolves the answer dependency
  chain from the graph, records its operation count and topology dependency, and
  rejects a definition whose chain is below `dependency_operation_min` with no
  topology dependency. An unresolved chain is `unknown` and rejects. The check
  is one small validity detail per definition; it does not store the chain. The
  P0 release does not run the quality gate and makes no R-5 claim. The Phase 2
  baseline measures the LLM-model consequence.
- **Consequences:** A task that fails the quality gate is a failure row, not a
  `TaskDefinition`; the constructor does not persist it. The release schema and
  the release-check policy are unchanged. The P1 release report counts the
  rejections and records the threshold and topology list. The quality gate is a
  conservative floor: a multi-operation closed form can pass, which the report
  states rather than hides.

---

## DS-REQ-40 — A CadQuery selector result is P1, and its expression is nullable

- **Status:** accepted (2026-11-28). Closes `MC-88`.
- **Context:** `graph-content.md` §2 and §3.5 and `task-structure.md` §2.2 put
  the CadQuery selector result at P1, but `graph-content.md` §4 gave `Count`
  over "Solid state, face, CadQuery selector result" at P0 and
  `graph-completeness.md` §5 carried `selected_count` without a priority, so a
  P0 completeness report would enforce a measurement the must-extract set
  omitted. The storage catalog also declared `selector_expression` a non-empty
  string while the `02a` CadQuery selector record is null for an implicit
  `faces()` and a `NearestToPointSelector`, so a P0 program using one of those
  forms had no legal stored value.
- **Decision:** The CadQuery selector result and its `selected_count`
  measurement are P1 for the first release. The P0 `Count` row names solid state
  and face only; `selected_by`, `selected_from`, and `selected_count` are
  reported but not enforced in a P0 release and are not must-extract cells.
  `CadQuerySelectorResultAttributes.selector_expression` is nullable: it is the
  CadQuery selector expression, or null for an implicit CadQuery selector or a
  `NearestToPointSelector`, never an empty string and never a sentinel.
- **Consequences:** `02c` emits no CadQuery selector result entity in a P0
  graph, and the completeness report expects zero rather than treating the
  absence as a defect. The P1 entity arrives with an expression representation
  that its CadQuery selector forms already need, so no sentinel is invented.
  Nullable `selector_expression` is a `graph_schema_version` change.

---

## DS-REQ-39 — An angle is derived from stored primitives, not stored as a pair row

- **Status:** accepted (2026-11-28). Closes `MC-87`.
- **Context:** `graph-content.md` §4 declares `Angle` P0 for two planar faces,
  two edges, and a planar face and a program axis. The storage catalog could
  carry none of the face–axis form: a program axis is not a graph entity, a null
  object is reserved for a form with no object endpoint, and `measurement_id`
  is `(program, subject, object or "", measurement_type)`, so every face–axis
  angle for one face collides on one id. The two-edge form had the reverse gap:
  the dense `angle` pair is emitted from a face reference class, so no edge–edge
  row is produced, and an edge stores no direction. The answer semantics also
  said "the graph angle for the pair", which presupposes a row. Storing the pair
  product dominates the measurement rows, and the P0 inputs are already in the
  artifact: a face carries `outward_normal`, and a straight edge's endpoints are
  the vertex `centroid` rows reached through `has_vertex`.
- **Decision:** An `Angle` is a **derived predicate**, not a stored measurement
  row. The graph stores the primitives; an exact, versioned rule evaluates the
  predicate when a task clue or answer reads it. In P0 the rule covers:
  - two planar faces, from the two `outward_normal` attributes, 0–180°; or a
    planar face and a directed program axis, from one `outward_normal` and the
    axis the clue or answer names, 0–180°;
  - two straight edges (curve kind `line`), from the two endpoint vertices'
    `centroid` values reached through `has_vertex`, 0–90°.

  The path-tangent form was withdrawn with the path categories
  (`DS-REQ-50`). "Two edges" in P0 means two straight edges. A curved-edge
  angle is P1; it needs a stored direction primitive, because only the kernel
  computes it exactly. `Angle` leaves the dense pair kinds and
  the stored measurement catalog. The rule version is part of the `03b`
  constructor identity, so a rule change makes a new task, not a
  reinterpretation of an accepted one.
- **Consequences:** `02c` emits no `angle` rows. The must-extract set replaces
  `measurement:angle@pair` with derived-predicate cells; the completeness report
  checks that the primitive rows and the rule are present, not a row count. A
  filtered reference over an angle clue evaluates the rule over the reference
  class and the candidate set instead of reading materialized pairs. The `Angle`
  answer meaning declares the directed axis as its parameter for the face–axis
  form and no parameter for a pair. The sampled OCP calibration compares the
  derived value with the kernel per form; a Go unit test covers the arithmetic.

---

## DS-REQ-41 — A distance is derived for vertex and straight-edge pairs

- **Status:** accepted (2026-11-28).
- **Context:** `graph-content.md` §4 declares `Distance` P0 over the declared
  endpoint kinds, and §4.1 makes `distance` the stored dense pair kind over
  faces and edges. A vertex is not an endpoint kind, so a vertex–vertex distance
  is not a capability at all, and a straight edge–edge distance is not emitted
  because no edge reference class exists. Every input the vertex and
  straight-edge forms need is already in the artifact: a vertex `centroid` is
  the point, a straight edge's endpoints are its two vertex `centroid` rows
  reached through `has_vertex`, and `edge_curve_kind` says whether an edge is a
  line. The face forms are different: the graph stores a face's area, centroid,
  bounding box, and outward normal, not its boundary loop or its curve
  parameters, so the closest points between two faces or a face and an edge are
  not a function of the stored rows.
- **Decision:** A `Distance` is a **derived predicate** when both endpoints are
  a vertex or a straight edge (`edge_curve_kind == line`). The derived forms are
  `vertex-vertex`, `vertex-edge`, and `edge-edge` (two straight edges), and they
  emit no row. A distance with a face endpoint or a curved edge is **measured by
  the kernel** and stored as a `distance` measurement row, as today. `vertex`
  becomes an endpoint kind for the derived predicate, not for the stored
  measurement. The rule version is part of the `03b` constructor identity.
- **Consequences:** `measurement:distance@pair` stays for the measured residue;
  the must-extract set gains `derived:distance@vertex-vertex`,
  `derived:distance@vertex-edge`, and `derived:distance@edge-edge`. `02b` does
  not capture vertex or straight-edge pair distances, and `02c` emits no such
  row; `03b` evaluates them from the primitives. The face–face and face–edge
  rows are unchanged: deriving them would need a stored face boundary loop and
  curve parameters, which the graph does not have, so they remain measured. This
  change adds a derived capability and prevents a vertex/edge pair table; it
  does not shrink today's face table. No further stored value moves to read-time
  derivation in this scope (`DS-ADR-22`).

---

## DS-REQ-42 — Every P0 task vocabulary value has evidence

- **Status:** accepted (2026-11-28; amended 2026-11-29). Closes `MC-95`.
- **Context:** `P0-W4b` calls itself the full P0 task vocabulary, but its list
  named only comparison, provenance, distance, angle, and region, and the
  task-construction gold set named only some of the P0 values. Nothing failed
  when a P0 value had neither: the task reasoning step support table is
  observational, so a value the constructor never produces becomes a
  `no_valid_construction` row, and the `coverage` check requires only supported
  values. An incomplete `P0-W4b` could therefore pass every release check while
  shipping less than the P0 task vocabulary. Two target categories marked P0
  could not produce a P0 task at all. A `CadQuery workplane` question reads the
  frame the program declares rather than the built shape, so it counts against
  the shape-required target `R-4`, and the answer meanings that could read a
  frame are P1 or absent; `task-structure.md` section 8 already carried it as
  an open question and no task used it. `Scalar value` is recorded as defined
  but deferred: P0 records the entity as the target, and a scalar target is a
  second category of task target. The remaining dimensions also had no owned
  enumeration, so a value could leave the release without a record.
- **Decision:** The P0 task vocabulary is the P0-marked values of the five task
  dimensions in `task-structure.md` section 2, at task reasoning step counts
  1–5, with `CadQuery workplane` and `Scalar value` at P1. `Feature` and
  `Provenance` joined them on 2026-11-29 (`DS-REQ-43`). The enumeration and the
  P0 task vocabulary evidence for every value are the
  [P0 task vocabulary matrix](views/p0-task-vocabulary.md), which the owner
  reviews. Each row carries either a verified task-construction oracle, which
  is the expectation the constructor must reproduce, or a recorded deferral
  naming the
  release that adds that vocabulary value. A golden record does not carry a row:
  it pins what the constructor did, so it cannot witness what the vocabulary
  requires. The one exception, added 2026-11-29, is a cell whose expected
  artifact exists only after construction. The multiple-choice pool is a `03b`
  construction output (`b-answer-semantics.md`), so `Identity` and `Multiple
  choice` are carried by the constructed golden record at `P0-W6a`: its
  `choices` and `gold_answer` are compared by the golden-record test, and the
  owner checks the pool against `prompt-content.md` §5. No other row uses the
  exception, because no other answer value is a construction output. The matrix
  is not a Cartesian product, because `DS-REQ-03` rejects
  enumerated combinations as generation paths and `task-structure.md` forbids
  some combinations outright. A record covers one task cell and may carry
  several rows. The `P0-W4b` pass condition names the matrix and fails on an
  uncovered row. An uncovered row is a missing P0 capability, not a
  `known_miss`, and not a reason to shrink the vocabulary.
- **Consequences:** `P0-W4b` gains the uncovered records: identity with a
  multiple-choice answer, `selected_in_earlier_clue`, the vertex, CadQuery
  profile, and region targets, and task reasoning step counts 4 and 5.
  `Identity` and `Multiple choice` are the pool cell: the constructed golden
  record at `P0-W6a` carries them, and the rejected `box-identity-top-face`
  oracle stays as review history rather than P0 task vocabulary evidence.
  `Feature` and `Provenance` leave this list when `DS-REQ-43` moves them to P1.
  The matrix names each one. The support table keeps its observational
  role: `no_valid_construction` still means the coverage fixture set produced no
  definition, and it is not a scope statement, so it cannot close a matrix row.
  `CadQuery workplane` and `Scalar value` leave the P0 implementation scope, so
  the priority-derived scope produces no row for them. A new P0 value, or a
  value whose P0 status changes, adds or changes its matrix row in the same
  change.

---

## DS-REQ-43 — Feature identity and the provenance clue are P1

- **Status:** accepted (2026-11-29).
- **Context:** `P0-W4b` carried the `Feature` target and the `Provenance` clue
  with one record, `box-six-features-identity`, whose question asked which
  feature the `cutBlind` call on program line 21 created. The record had no
  shape-dependent step and a fixed gold query, so it measured reading the
  program, not reading the built shape, and the owner rejected it. A fair
  feature identity answer needs a geometric clue, which means a feature
  measurement and an aggregation over the feature set, and aggregation is P1.
  The graph also carries a creating operation only on a feature, not on a face,
  edge, or vertex, so provenance cannot be moved to another target category
  without changing extraction.
- **Decision:** `Feature` as a task target and `Provenance` as a clue type leave
  the P0 scope and are P1. Their P0 task vocabulary evidence is removed; a
  later release adds them with a feature measurement, for example "which
  feature removed the most volume", over a program whose features differ in
  that measurement. `Identity` and `Multiple choice` stay P0 through the
  constructed golden record at `P0-W6a`, which carries the pool cell
  (`DS-REQ-42`).
- **Consequences:** The
  [P0 task vocabulary matrix](views/p0-task-vocabulary.md) moves both rows to
  the deferral table. `P0-W4b` records one fewer record and can
  close on the remaining review. `DS-REQ-42`'s P1 target list gains `Feature`,
  and the `P0-W4b` consequence list loses feature identity and provenance. The
  graph keeps feature entities and the `creates` relation; only the task
  vocabulary moves, so material-change and topology-change answers are
  unaffected.

---

## DS-REQ-44 — An identity answer is the choice label, and the option text is its rendered description

- **Status:** accepted (2026-11-29).
- **Context:** The release answer value carried an entity group with a third
  part, "the canonical descriptor text", and required it to be the
  consumer-facing value while forbidding the entity ID. Nothing defined that
  text. `03b` filled it from the graph entity's label, which is its opaque
  `ent:<sha256>` key, so the field could only hold the text the same sentence
  forbade. `04` had no projection for an entity value, so every identity option
  became the empty string and `05` rejected the pool as not distinct. The
  question looked like a product decision because it was filed as one, but the
  dataset requirement never asked for a second text: an identity answer is a
  multiple-choice label, and `prompt-content.md` §5 already requires each option
  to be described by a distinguishing geometric or construction property.
- **Decision:** An identity answer is the label the LLM model returns. The
  option text is the choice description the prompt shows for that label,
  rendered by `04` from the entry's `description_point` for an identity answer
  (`DS-REQ-46`) or from the entry's typed `distinguishing_facts` otherwise,
  exactly as a clue statement is rendered from its typed check. The release
  `entity` group is audit identity only: the CAD graph entity ID and its entity
  type, with no text. `choices[].candidate` is the rendered description. No
  document defines, and no pipeline stage produces, a separate canonical
  descriptor text.
- **Consequences:** `b-answer-semantics.md`, the release contract, the `04` step
  doc, and the golden-record README carry the rule. A golden record pins each
  option's label, entity reference, and description basis — the centroid
  `description_point` for an identity option, the typed facts otherwise; the
  description is pinned by the `04` render test, so it is not hashed into
  `definition_sha256` and a template change does not re-construct a definition.
  `05` keeps the pool size, label, distinctness, and gold-label checks, and
  applies the gold-candidate-versus-evidence equality only when the evidence
  answer is text. The `box-identity-top-face` oracle stays review history.
  `MC-114` closes.

---

## DS-REQ-45 — A count is an answer meaning, not a task clue

- **Status:** accepted (2026-11-29).
- **Context:** `task-structure.md` §8 asked whether a count is a clue. A count
  can narrow: the edge count of a face selects the annular top face of a box
  with a through-hole, and the graph already observes a face's edge and vertex
  count (`measurement:edge_count@face`, `measurement:vertex_count@face` in
  `pipeline/extraction/validation.md`), so extraction is not the obstacle. The
  obstacle is yield. A count is constant across the candidate category on the
  pool's prismatic programs, so the condition is usually rejected by
  `clue_narrows` and `clue_necessary`; where it does narrow, the face surface
  kind, position, `adjacent_to`, or area already selects the same set. A clue
  type is also a P0 vocabulary value, and `DS-REQ-42` requires a verified
  golden record, a support-table row, a coverage cell at every task reasoning
  step count, and a balance share for each one.
- **Decision:** Count is an answer meaning, not a task clue. It leaves the
  property-clue measurement list in `task-structure.md` §2.2 and is not the
  metric a comparison or an aggregation clue orders by, so no P0 or P1 task
  states a count as a condition on the target. `Count`, `Topology change`, and
  `Material change` keep reading count measurements as answers.
  `clue-list.md` has no count row by design, and `prompt-templates.md` keeps
  the `counted_entity` label table for the Count answer without gaining a clue
  template.
- **Consequences:** `task-structure.md` §2.2 and §9 `Q5` carry the rule, and the
  open-questions inventory drops the row. A later release that wants a count
  condition reopens this with a pool program where the count narrows a
  multi-entity category and no existing clue selects the same set.

---

## DS-REQ-46 — An identity option is described by its centroid

- **Status:** accepted (2026-11-29).
- **Context:** The first-release review found that every identity option carried
  every fact that separated it from at least one other pool entry, rendered as a
  conjunction. Median options were 6,352 characters and the largest prompt was
  893,177 characters, so the option text stopped identifying the candidate. The
  cause was a contract, not a renderer: `b-answer-semantics.md` defined a fact
  as admissible when it was false of at least one other entry, and `04` joined
  every admitted fact. `prompt-content.md` §5 already asked for **a**
  distinguishing property, so the implementation had widened the requirement.
- **Decision:** An identity option is described by the candidate entity's
  centroid at the stated coordinate precision: the area centroid of a face, the
  length centroid of an edge, the position of a vertex, the center of mass of
  added or removed material or a solid state. The rendered description names
  that measure, never a bare "centroid" (`DS-REQ-47`). The definition stores the
  point; `04` renders it. A pool whose entries share a centroid at that
  precision, or whose subject has no centroid measurement, is rejected as
  `choice_pool_valid`. There is no conjunction and no fact selection at P0.
- **Consequences:** `prompt-content.md` §5, `views/prompt-examples.md`,
  `b-answer-semantics.md`, the `04` step doc and its mirrors, the release
  contract, the typed choice-pool model, `prompts.yaml`, `03b`, and `04` carry
  the rule. On the reviewed release this rejects 22 concentric-edge pools and
  one CadQuery-profile pool that has no centroid, 2.4% of identity rows and
  0.28% of all task rows, inside the 5% failure budget. Non-identity multiple
  choice keeps its typed fact description. P1 keeps the centroid-only
  identifier, resolved 2026-12-01 in `b-answer-semantics.md` Q1: a repeated
  centroid stays a rejection, and the construction route for those rows, if one
  is ever needed, is the multi-step reference (`P1-W7`), not an expanded
  description.

---

## DS-REQ-47 — A region is named by its material, never by the graph noun

- **Status:** accepted (2026-11-30).
- **Context:** The 2026-11-30 review rejected a comparison clue that said
  "a region whose centroid Y coordinate is less than 52.5". The graph term
  "region" is a region of material one operation changes
  (`graph-content.md` §2), but a reader of the prompt has no way to know that,
  and the phrase did not say whether the centroid was a volume, area, or surface
  centroid. `MC-113` recorded the same gap for the region target. The owner
  decided that the prompt must never use the graph noun, that a region is named
  by the material it is, and that a centroid is qualified by the measure it
  names.
- **Decision:** The prompt never says "region". A region target is
  **the target added material** or **the target removed material**, chosen from
  the region target's sign. A region reference is
  **a CadQuery operation's added material** or
  **a CadQuery operation's removed material**. The indefinite article binds the
  operation, so the reference is existential over operations and its condition
  is read per operation, never over the union of every operation's material. A
  region reference carries at most one condition, like every other reference. A
  region is eligible only when
  its operation's after state is the final solid state or an ancestor of it; a
  tool body that no final state contains is not a region candidate. Every
  centroid is rendered by its own measure: **area centroid** for a face,
  **length centroid** for an edge, the vertex's own **X/Y/Z coordinate**, and
  **center of mass** for added or removed material or a solid state. The
  qualification is prompt copy, not just a glossary entry: the clue must say
  "center of mass X coordinate", not "centroid X coordinate", when the subject
  or reference is added or removed material. An identity choice description uses
  the same measure, so its option line says "area centroid", "length centroid",
  "position", or "center of mass", never a bare "centroid".
- **Consequences:** `task-structure.md` §2.1, `views/reference-forms.md`,
  `views/capability-coverage.md`, `prompt-content.md` §4, `prompt-templates.md`
  §4–§6, the `03b` construction doc and its mirrors, the `04` doc and its
  mirrors, `prompts.yaml`, `03b`, `04`, the graph region attribute, and the
  region oracles carry the rule. `MC-113` closes. A region target whose sign is
  missing is a construction defect, not a prompt that falls back to "region".
- **Amended 2026-12-03:** the fixed frame convention defines the two material
  words, because the 2026-12-03 review rejected a region task whose prompt said
  "the target added material" without saying what added material is. The
  sentence is **Added material is the material a CadQuery operation adds;
  removed material is the material it removes.** `04` renders it when the target
  is a region or a clue reference carries a region sign, and `05` refuses a
  region-target row that omits it. `prompt-content.md` §1.1 owns the sentence;
  `prompts.yaml` owns its copy.
- **Amended 2026-12-03 (follow-up):** the definition was circular: it defined
  added material with the verb "adds". It also named the operation rather than
  the two states the graph stores, so a solver could not tell which material the
  operation contributes. The paragraph now states the set difference and shows
  it: **Added material is the material a CadQuery operation's result contains
  that the state before it did not; removed material is the material the state
  before it contained that the result does not. Example: from a state holding a
  2 mm cube to a later state holding a 5 mm cube that contains it, the operation
  between them added 125 - 8 = 117 cubic millimetres of material.** The example
  is prompt copy, not task data: it names no variable and cannot be read as the
  program under test. The prompt version was `cadqa_prompt_v36` at acceptance;
  `prompt-content.md` §1.1 owns the paragraph and `prompts.yaml` owns its copy.
- **Amended 2026-12-04:** "a CadQuery operation" includes a `modify` operation
  that changes material. A region's sign is the sign of the operation's measured
  volume change, not its AST feature kind, so a `fillet` or `chamfer` that
  removes material is a removed region and a fillet on a concave edge that adds
  material is an added region. The graph records a region for every non-zero
  material change, and a zero change has none (`EX-36`). The prompt wording does
  not change; the graph now matches what the wording already says.
- **Amended 2026-12-04:** the reference phrase moved from **the material a
  CadQuery operation adds/removes** to **a CadQuery operation's added/removed
  material**. The earlier phrase fronted a definite mass noun, so a reader can
  take it as the union of every operation's material; a condition then lands on
  that union's center of mass or volume instead of one operation's. The
  possessive puts the existential determiner on the operation and keeps the
  condition per operation. The target phrases and the material-words paragraph
  are unchanged. The prompt version becomes `cadqa_prompt_v40`.

---

## DS-REQ-48 — A feature target's volume is its material-change region

- **Status:** accepted (2026-12-02).
- **Context:** The 2026-12-02 P1 review rejected three feature gold tasks:
  `feature-largest-removed-volume`, `feature-cutblind-provenance`, and
  `feature-circular-cadquery-profile-provenance`. Each asked a feature
  question, stated the clue condition in the question, and answered with the
  operation's `volume_change`. `graph-content.md` §4 stores `Volume change` on
  the operation, not the feature, and no feature measurement carried the
  answer, so the records were not constructible from the graph. The questions
  also asked for a positive "volume removed" while the answer was the signed
  operation `Volume change`, and the answers were literal products of the
  program arguments.
- **Decision:** A feature target's `Volume` answer is the volume of the region
  the feature `adds_material` or `removes_material`. The graph stores the
  volume on the region; the answer resolver reads it through the relation.
  The relation is the measured direction, so a feature whose AST kind is
  `modify` can carry `removes_material` or `adds_material` when its measured
  change is non-zero (`EX-36`). The operation's `Volume change` remains the
  operation's `Material change` answer and is not a feature measurement. A
  feature question names `the target feature` and says added or removed
  material; it does not state the clue condition. A feature's possible-answer
  set is the features in the state scope whose material-change region can carry
  the answer. The removed or added
  material volume is a magnitude; the sign belongs only to the operation's
  `Material change`. An aggregation over features orders by that region volume,
  never by the signed `Volume change`.
- **Consequences:** `task-structure.md` §2.1, §2.2, and §2.4.1,
  `graph-content.md` §4, `views/capability-coverage.md`,
  `b-answer-semantics.md`, `prompt-content.md` §3, `views/reference-forms.md`,
  the P1 `03b` resolver, and the P1 gold set carry the rule. The three
  operation-effect feature records are rejected and superseded by clipped or
  overlapping feature records. `DS-REQ-43`'s "feature measurement" is this
  region volume. `prompt-content.md` §1.1 adds the material-volume sign sentence
  to the preamble when the answer is `Volume` over added or removed material;
  the question and clues do not restate it. That sentence is what keeps a
  feature's positive removed volume from being answered as the operation's
  negative material change.

---

## DS-REQ-49 — A construction-only subject is not a task target

- **Status:** accepted (2026-12-02).
- **Context:** The 2026-12-02 P1 review and the earlier P0 reviews rejected a
  **program-stated** CadQuery workplane frame, a path segment length, and a
  CadQuery profile area. Each answer is a value the program states: the
  `cq.Workplane("XY", origin=(1, 2, 3))` frame, the `lineTo` or `circle`
  argument, and the sketch radius. The owner's 2026-12-02 clarification keeps
  the CadQuery workplane category: a CadQuery workplane derived from a face is
  the intended P1 form, a face proxy whose frame is measured from the built
  face. A topology change or a clue-bearing chain does not rescue a
  construction-only subject, so the structural R-5 floor can pass while the task
  is still a text lookup. The review's literal-answer rule is separate: it
  rejects a gold record whose answer is a closed form of the program arguments,
  while the P0 baseline `box-volume` and `box-with-hole-material-change` stay P0
  evidence because P0 makes no R-5 claim.
- **Decision:** A target whose only available answer reading is its own program
  construction is not constructible, even when shape-changing operations
  surround it. A CadQuery profile's `Area` or `Perimeter` and a path segment's
  `Length` are construction-only readings. A **program-stated** CadQuery
  workplane's frame is also construction-only. A **face-derived** CadQuery
  workplane frame is not: it is measured from the built face, with the measured
  CadQuery workplane origin, the measured local x axis, and the face normal. A
  face-derived CadQuery workplane is created directly on a face
  (`faces(...).workplane()`), including a `centerOption` that chooses the face's
  origin; an `origin` or `offset` argument that moves the frame is program
  construction, not this form. The face is identified by the same clues as a
  face target, and the CadQuery workplane is its proxy; this is the accepted P1
  CadQuery workplane form. A target category with no other accepted reading is a
  gap until a shape-derived reading exists; a clue does not rescue it. The
  gold-task review rejects a construction-only record, and the P0 and P1
  matrices record its cell as a gap. A shape-derived reading is a new
  capability: it must read the built shape, not a program literal or a
  program-stated frame.
- **Consequences:** `task-structure.md` §2.4.1, `shortcut-resistance.md`,
  `views/reference-forms.md`, `views/capability-coverage.md`, the P0 and P1
  matrices, and the `03b` construction and answer-semantics docs carry the rule.
  `P1-W6` constructs the face-derived workplane form; the program-stated frame
  stays rejected. A face-derived workplane still passes the structural shortcut
  floor: its answer dependency chain is the chain of the face it is derived
  from, so a single-primitive face is still a one-operation task and fails.
  Face-derived is a shape dependency, not extra depth. The path categories are
  withdrawn (`DS-REQ-50`); the CadQuery profile cell stays a gap until a
  shape-derived reading lands. A future shape-derived reading reopens a gap cell
  rather than reusing the rejected form.

---

## DS-REQ-50 — The path target categories are withdrawn

- **Status:** accepted (2026-12-02).
- **Context:** `DS-REQ-49` established that a subject whose only reading is its
  own program construction is not a task target, and kept the CadQuery profile
  and path cells as gaps pending a shape-derived reading. The path case has no
  such reading. A path is the curve an operation consumes as its path argument;
  `sweep` is its only consumer, so a path exists in the program, not in the
  built shape. A segment's length is the `lineTo`, `threePointArc`, or `spline`
  argument; a clue can identify the path but cannot move the answer into the
  built shape. The only shape-derived analogue is a swept solid's spine or
  centerline, which is not the path entity: it is not unique for a general
  profile, needs the section geometry from the program even for a constant
  circular section, is not exposed by OCP, and degenerates to the existing
  face-distance reading for a straight path. Building it would be a new
  measurement for the rarest operation, and it would still not answer about the
  path.
- **Decision:** The `Path`, `Path point`, and `Path segment` task target
  categories are withdrawn. `02a` emits no path record, and `02c` emits no path,
  path-point, or path-segment entity, relation, or measurement. The path-tangent
  `Angle` form and the path-segment `coaxial_with` endpoint are withdrawn with
  the category. A `sweep` operation remains a program operation and a `sweep`
  program remains in the corpus; its result is a solid state with faces, edges,
  vertices, volume, and material change, which are the task subjects. The
  CadQuery profile category is not withdrawn: a sketch becomes a face in the
  built shape, so a face-proxy reading is plausible and the cell stays a gap
  (`Q11`).
- **Consequences:** `task-structure.md` §2.1, §2.4, §2.4.1, and `Q11`,
  `graph-content.md` §2–§4, `views/reference-forms.md`,
  `views/capability-coverage.md`, the P1 matrix, the `02a`, `02c`, and
  extraction docs, `03b`, the prompt label table, and the plan's `P1-W6` scope
  carry the withdrawal. The `path-segment-length` gold record stays rejected
  review history. No replacement record is owed.

---

## DS-REQ-51 — Region area is withdrawn as a task reading

- **Status:** accepted (2026-12-04).
- **Context:** A region's stored `area` is the **total boundary area of the
  boolean-difference solid** (`02b`), not the area of a face of the final solid
  state. For a removed pocket it includes the virtual opening where the material
  met the original surface; for added material it includes the interface where
  the material met the earlier state. That contradicts the fixed prompt
  convention that faces are those of the final solid state unless the prompt
  adds a separate definition for a quantity that is not an amount of material.
  The quantity is also obscure and, for a simple cut, is a literal-answer
  shortcut: a `10 x 10 x 2` blind pocket has boundary area `100 + 80 + 100 =
  280`, readable from the program text. Region volume and center of mass are
  natural material readings; region surface area is not.
- **Decision:** Region `area` is withdrawn from the task vocabulary. `03b` does
  not accept it as a property clue, a comparison metric, an aggregation
  ordering, or a reference condition on a region. A region target asks for its
  volume or center of mass only. The graph extraction may retain the measured
  region `area` as an internal measurement; no prompt or task reads it. The
  signed operation **area change** (`Area(after) - Area(before)`) remains the
  candidate replacement for a surface-area effect reading, but this decision
  does not add it to the current release.
- **Consequences:** `task-structure.md` §2.4.1, `views/reference-forms.md`,
  `views/capability-coverage.md`, the prompt and answer wording, the `03b`
  accepted-measurement list and its region test, and the dataset card's area
  description carry the withdrawal. A future operation area-change reading needs
  its own decision, graph measurement, and gold record.

## DS-REQ-52 — Human review covers predicates and answer types, not reasoning steps

- **Status:** accepted (2026-12-04).
- **Context:** The release review sample was the cross product of clue type,
  answer meaning, answer format, and task reasoning step count. On a 283-task
  run that produced 114 required cells while the review work was concentrated
  in a handful of clue kinds: comparison, aggregation, and provenance clues
  with no current pass. The generator does not change behaviour at step 5 and
  step 7; only the composition of clues changes, and the clue and predicate
  dimensions already name that composition. A per-tier 30-task target is also
  unstable when the dataset is regenerated several times a day. Evaluation
  failures are named by the clue or predicate the LLM model failed to follow, so
  the
  review unit and the failure unit should be the same.
- **Decision:** A release review requires a current `pass` for every distinct
  **review predicate** — a clue's clue type, clue operation, and clue reduction
  form — and for every distinct answer meaning and answer format the release
  carries. A zero-clue task contributes the one `none` predicate. The sample is
  not a cross product: one pass covers every predicate and answer value the
  task carries. The task reasoning step count is not a review dimension, the
  support table is not a review input, and the 6–10 tier 30-task target is
  removed from the human review gate. A current `defect` still blocks. The
  per-step coverage and balance release checks (R-8, R-7, R-12) are unchanged;
  they are composition checks, not the human review.
- **Consequences:** R-17 and PRD section 6.1 carry the new gate. The release
  table carries `clue_operations`, and `05` and the dataset browser evaluate
  the same predicate, answer meaning, and answer format coverage. The review
  ledger key is
  unchanged, so carried passes still count where the definition and prompt
  survive. The browser's Review coverage view and queue order by predicate and
  answer-value gaps instead of cells and tiers.

---

## DS-REQ-53 — A stated threshold clears one percent

- **Status:** accepted (2026-12-04).
- **Context:** The clear-case margin was one value, `100 × geometric_tolerance`,
  default `1e-4` relative, and it served two purposes at once: absorbing kernel
  noise on a degenerate pair and separating a stated threshold from the values
  it must not select. The second purpose needs a wider margin than the first. At
  `1e-4` a gold `142.2` shipped on run0005 with "greater than 142.2": the
  midpoint sat
  `0.03%` above a survivor, printed as the same four-significant-figure text,
  and was both a giveaway and false for the target. `03b` then moved the margin
  to `1e-3`, which covers the printing quantum but still admits separations a
  reader cannot see: face areas `1874.5883` and `1911.3450` mm² differ by
  `1.96%`, their midpoint `1893` sits `0.97%` from each, and a task can turn on
  that. A difference below one percent is not a stated size; it is arithmetic
  noise of the tessellation that produced the faces.
- **Decision:** A threshold that selects among candidate values is decided only
  when it sits at least `1e-2` relative (1%) from every candidate value it
  separates. A zero-tolerance predicate and a point probe keep the kernel
  margin, `100 × geometric_tolerance`, because they compare one value with zero
  or a point with the shape, not one candidate's size with another's.
- **Consequences:** `03b`'s `predicateMargin` is `1e-2`, and a task whose only
  cut sits inside one percent is rejected with `predicate_margin` and
  disposition `by_design`. The margin costs supply: `1e-2` measured on run0006
  (`2026-11-29`) gives up 1,135 tasks against `1e-3`, and the owner accepted
  that cost as the price of a distinguishable difference. On the committed
  coverage fixtures every supported row keeps its support, while the witness
  moves on one P0 row (the `aggregation` clue type at three task reasoning
  steps) and ten P1 rows; both support tables are regenerated in the same
  change. `graph-content.md`
  §4.2, the `03b` clear-case margin contract, its testing mirror, and the
  `03b` test carry the rule. No view projects the margin, so no view changes.

---

## DS-REQ-54 — The operation target and its effect answers are P2

- **Status:** accepted (2026-12-04).
- **Context:** P1 expresses an operation's material effect as a feature or
  region target. `DS-REQ-48` makes a feature's `Volume` the volume of its
  material-change region, and the verified `feature-clipped-*` records ask for
  the added or removed material volume with a provenance or aggregation clue.
  The operation is named in the clue or the reference; the material is the
  target. The `operation` target's remaining readings are signed effects:
  `volume_change` (`Material change`), `topology_change` (a signed count
  delta), and a future `area_change` (`Area(after) - Area(before)`), which
  `DS-REQ-51` leaves as the candidate replacement for a surface-area effect
  reading. None is built: `UF-7` and `MC-116` block the signed-effect
  answers and the target phrase, and `KI-DS-REQ-21` blocks the identity form.
  The fixture support table still marks `operation` supported at steps 1–3, so
  a release reports it missing even though no program can carry the cell.
- **Decision:** The `Operation` task target category is deferred to P2. The
  `Material change` and `Topology change` answer meanings are deferred with it,
  and a signed operation `Area change` is a P2 candidate, not part of the
  current vocabulary (`DS-REQ-51`). The operation entity, its `volume_change`
  and `topology_change` graph measurements, the `creates` and `uses` relations,
  the provenance clue, and the operation wording in the conventions block stay.
  `02a` and `02c` keep emitting them, and a feature or region target that names
  an operation in a clue is unaffected. The two verified P0 records,
  `box-with-hole-material-change` and `box-with-hole-topology-change`, stay as
  review history, not P1 evidence.
- **Consequences:** `task-structure.md` §2.1, §2.4, and §2.4.1,
  `views/capability-coverage.md`, the P0 and P1 matrices, `PRD.md`, the plan's
  `P0-W7` and new `P2-W7`, and the `UF-7` and `MC-116` statuses carry the
  deferral. The immediate follow-up removes `operation`, `material_change`, and
  `topology_change` from the planning and support vocabulary and regenerates
  both support tables; `P2-W7` restores the capability on a P2 before/after
  scope. Until the removal lands, a release either accepts the operation
  coverage rows as known misses or runs the dev policy that reports them; this
  decision does not make an enforced check pass by itself. A future operation
  target needs its own decision for the target phrase and operation candidates
  (`MC-116`), the prompt-safe operation description (`KI-DS-REQ-21`), and a P2
  before/after scope (`cross_state`).

## DS-REQ-55 — Both membership probes sit next to a face

- **Status:** accepted (2026-12-04).
- **Context:** `DS-REQ-33` made probe 0 the state centroid because the centroid
  was already measured. Membership then read whichever surviving probe the task
  constructor bound first. On a solid whose centroid is inside — a box with a
  pocket, for example — that made half the membership questions ask whether the
  middle of the body is inside, which it is for almost every solid, and the
  rendered point could be more than a centimetre from the nearest face. The
  probe next to a face that tests the boundary already existed as probe 1; the
  centroid probe was the one that did not carry the question's intended work.
- **Decision:** Membership probes are a boundary pair. Probe 0 is drawn next to
  the tessellated faces and kept only when it classifies inside. Probe 1 is
  drawn the same way and kept only when it classifies outside. Each is redrawn
  up to the attempt limit until its label holds and it clears the clear-case
  margin; a probe whose draws exhaust the attempts is absent. The state centroid
  stays a state measurement and is no longer a membership point.
- **Consequences:** Both membership answers test a point next to a face, so
  neither is the trivial "the center of a body is inside it" reading. The draw,
  the seed, the grid, the offset limit, the attempt limit, and the margin
  (`100 × geometric_tolerance × d`) are unchanged; only the target label of each
  probe changes and the centroid draw is removed. A thin state may fail to draw
  an inside probe next to a face within the attempt limit, in which case it
  supports only the outside answer and is a probe deficit for the other, rather
  than falling back to the centroid. `graph-content.md` §2.2,
  `extraction/cadquery/algorithm/runtime.md`, the `02b` step and testing docs,
  and the `runtime_point_probes` schema state the new pair.

---

## DS-REQ-56 — A closed edge is not a Position target

- **Status:** accepted (2026-12-04).
- **Context:** The 2026-12-04 P1 review rejected
  `cadqatask:689d108cabfad7ab5c67fd13f5aefe707b872e91a9d0bda60a89b77336b89e6f`
  as kernel-dependent. Its final solid is two stacked cylinders, and its target
  is the bottom circular edge at z=-31. That edge is a **closed edge**: its
  start and end are the same point, the closure of the circle's
  parameterization, and OCCT places that point on the cylinder seam at
  `(100, 0, -31)`. It bounds two faces, so it is not a periodic surface's seam
  edge and the seam filter of `task-structure.md` §2.1 keeps it. The task's
  aggregation clue then selects it by its length centroid and answers
  `(0, 0, -31)`. Another kernel build may place the closure point elsewhere or
  represent the same circle as two arcs split there; a Position answer reads one
  B-rep edge's centroid, so the selected edge and its centroid move with the
  split. The answer is then a representation artifact of the tokenized B-rep,
  not a geometric invariant of the solid.
- **Decision:** A closed edge is never a Position target. `03b` filters an edge
  whose graph `is_closed` attribute is true out of the Position answer candidate
  set, so it is not a Position target and an aggregation over a centroid
  coordinate cannot select it. The filter is on the Position answer cell only. A
  closed edge stays an edge candidate for Length, Identity, Rank, and every clue
  and reference, because those readings use the full curve or the entity itself:
  the `box-with-hole-edge-length` circular-rim record and the hole-rim identity
  pools are unchanged. The graph keeps every closed edge and its `is_closed`
  attribute; the filter is on task candidates, not on the graph.
- **Consequences:** `task-structure.md` §2.1 and §2.4, `graph-content.md` §2.4,
  `views/capability-coverage.md`, the `03b` construction and answer-semantics
  docs with their streamlined and testing mirrors, and the `03b` regression test
  carry the rule. A program whose only edges are closed and seam edges now has
  no Position edge candidate, so the cell is a capability miss rather than a
  kernel-dependent task. The filter does not change a Length, Identity, Rank, or
  reference candidate count.
