# Missing contracts

**Status:** ephemeral audit backlog, 2026-11-20; reopened 2026-11-25 and
2026-11-27 for the P0-W2 audit, reopened 2026-11-27 for the P0-W3 audit,
closed 2026-11-28 by the P0-technical-contracts pass, and reopened 2026-11-29
for the CadQuery profile granularity, area, the region target-binding, and the
identity-choice descriptor questions. This is not the contract. Each entry
names an absent or contradictory contract. When the contract is written into
its owner doc, delete the entry. Open questions remain in
[`open-questions.md`](open-questions.md).

The **Product** sections are the decisions only the owner can make: they change
what the release claims or ships, what a task may ask, or what evidence the
owner accepts. They are collected as questions at the top. The **Technical**
sections are contracts a coding agent can close from the decisions already
recorded: when the docs disagree but one resolution is already implied, the
agent takes it, records it at its narrowest scope, and reports it instead of
filing a question.

Each technical section opens with a work order, most unblocking first. The order
is dependency order, not importance: an entry can start once its prerequisite
lands, and the tests run alongside the milestone they cover.

Every open entry ends with one `**Recommendation:**` paragraph naming the
contract change and the work item or owner action that carries it. That is the
default style for every entry; a closed entry records what was done instead.

Three entries are open: `MC-112`, the CadQuery profile granularity and area
question; `MC-113`, the region target binding and candidate set; and `MC-114`,
which the `P0-W6a` render pass opens because an identity choice's `candidate`
has no defined descriptor text, and every producer today writes the entity ID
the release contract forbids. The 2026-11-28 P0-technical-contracts pass closed
the sixteen entries that were open: `MC-84`–`MC-86`, `MC-89`, and
`MC-91`–`MC-93` from the 2026-11-27 P0-W3 documentation audit, and
`MC-96`–`MC-104` from the 2026-11-28 P0-W4 audit. `MC-105`–`MC-110` were their
directly resolved minor items. `MC-94` (the absence review) closed in the
2026-11-28 absence-review pass, and `MC-95` (the P0 task vocabulary enumeration
and the rule that every value has evidence) closed in the 2026-11-28
P0-vocabulary pass. `MC-90` (the absence ledger's subjects and its blocking
rule) closed in the 2026-11-28 absence-ledger pass. `MC-87` (the angle
representation) closed in the 2026-11-28 derived-angle pass. `MC-82` (the
clear-case margin's owning stage) closed in the 2026-11-27 clear-case-margin
pass and `MC-83` (what the answer-freedom check covers) closed in the 2026-11-27
answer-freedom pass, both filed by the `P0-W3a` fixture pass. `MC-88` (the
CadQuery selector result's priority and expression) closed on 2026-11-28 with
`DS-REQ-40`. `MC-77`, `MC-78`, and `MC-79` closed in the 2026-11-27 AST-document
pass, `MC-80` closed in the 2026-11-27 failure-order pass, and `MC-81` closed in
the 2026-11-27 `02a`-conformance pass. `MC-75` closed in the 2026-11-27
row-identity pass, the first `P0-W3` implementation pass. `MC-76` closed in the
2026-11-27 exit-code pass. The 2026-11-27 P0-W2 audit entries closed in the
2026-11-27 W2-scope pass. `MC-68`, `MC-69`, and `MC-72` closed on 2026-11-27 in
the P0-W2 test-contract pass. `MC-70` closed on 2026-11-27 with `DS-ADR-18`, and
`MC-73` closed in the pair-answer oracle pass. P1 and P2 are empty. `MC-22`,
`MC-49`, `MC-50`, `MC-63`, `MC-65`, and `MC-66` closed on 2026-11-25, and
`MC-64` and `MC-67` closed on 2026-11-27. The previously closed entries below
are unchanged.

## Decisions needed from the owner

- `MC-112` — is a CadQuery profile one sketch call or the sketch's pending wire
  set, and is its area the sum of the faces or the area the wires enclose?
- `MC-113` — which regions are candidates for a region target, and what phrase
  or clue binds or references one?
- `MC-114` — what text does an identity choice's `candidate` carry, given that
  the graph entity's label is its opaque `ent:<sha256>` key?

## P0

### Product (P0)

#### MC-112 — a CadQuery profile is per sketch call, but a multi-wire sketch has no area contract

[`graph-content.md`](../requirements/graph-content.md#2-graph-entities)
identifies a CadQuery profile by "the sketch operation that creates it", and
[`profiles-paths.md`](pipeline/extraction/ast/features/profiles-paths.md) gives
`profile_id = {operation_id}:{ordinal}`, one record per sketch call.
[`runtime-schema.md`](pipeline/extraction/runtime-schema.md) defines
`runtime_profile_areas` as one row per CadQuery profile, with `area` = "Sum of
the sketch faces' areas, before the solid operation", and
[`EX-28`](pipeline/extraction/decisions.md#ex-28--construction-sketches-are-operations-not-cadquery-profiles)
says `02b` measures "the returned wire that is still in the pending wire set".
[`s02b_profile_areas.py::capture_profile_area`](../../../generator/python/cadqa_dataset_generator/s02b_profile_areas.py)
implements that: it measures the wires in `value.objects` that are still in the
pending set.

The per-call reading is not the sketch's enclosed area.
`rect(5,5).center(3,3).rect(5,5)` gives two CadQuery profiles of `25` each,
while the wires enclose `46` (`25 + 25 - 4`); `rect(5,5).center(5,0).circle(1)`
measures `3.14`, while the wires enclose `28.14`, because the second call does
not see the first call's wire. A single call that draws several wires
(`pushPoints([...]).circle(1)`) sums the faces, which double-counts an overlap.
The docs never define a sketch-level CadQuery profile or an enclosed-area rule,
so no reading is a defect against the current contract; the contract is absent.

CadQuery does not settle the reading. `extrude` of the two overlapping
rectangles gives `46` and one solid, while `cutBlind` removes `50`, the sum of
the two prisms. A contract that defines the enclosed area must also say which
operation supplies it, or measure the area independently of the solid
operation.

The arbitrary-boundary case is already supported: a closed `polyline` or path
used as a sketch boundary becomes an `AstProfile`, and the kernel area is
measured (`polyline([...]).close()` gives `24.0`). The gap is the multi-wire
sketch, not arbitrary lines.

The contract needs to choose the unit of a CadQuery profile:

- one sketch call, as today, with an explicit exclusion for a sketch whose
  wires come from more than one call;
- or the sketch's pending wire set at the consuming operation, with one
  CadQuery profile per sketch and `area` as the area the wires enclose (union,
  holes subtracted).

The choice fixes `graph-content.md` §2, `profiles-paths.md`,
`runtime-schema.md`, `02b-execute-cadquery.md`, `EX-28`, and `validation.md`,
and adds a test that the two-call overlap yields the chosen area while the
single `circle(2)` still yields `12.57`. It also decides which record can be the
P0 task vocabulary evidence for a CadQuery profile target: the
`box-with-hole-profile-area` record is a single `circle(2)`, so it does not
exercise the gap.

**Recommendation:** Define a CadQuery profile as the sketch's pending wire set
at the consuming operation, and `area` as the area the wires enclose (union,
holes subtracted). Then the two-call overlap is one CadQuery profile of `46`,
the `rect` plus `circle` sketch is `28.14`, and `pushPoints` with disjoint
points is `6.28`. Measure the enclosed area from the wires, not by summing the
faces and not from the solid operation, because `extrude` and `cutBlind`
disagree. If P0 cannot take the sketch-level change, keep the per-call
contract, record the multi-call case as an explicit exclusion in
`validation.md` and the CadQuery profile reference forms, and move the P0
CadQuery profile target's evidence to a complex single-call profile (`polyline`)
rather than the single `circle(2)` record.

#### MC-113 — a region target has no reference form and no candidate-set rule

[`task-structure.md`](../requirements/task-structure.md) defines a region as
"the material a feature adds, or the material it removes", a P0 target only.
[`runtime.md`](pipeline/extraction/cadquery/algorithm/runtime.md#regions-and-cadquery-profile-areas)
says a construction operation's region is its whole after state and a
`remove_material` region is `before - after`. For the
`box-with-hole-region-volume` program, `wp.box(10,20,5)` is a construction
region of `1000` and `cutBlind(-2)` is a removed region of `25.13`.
[`reference-forms.md`](../requirements/views/reference-forms.md#a-region) says
no phrase names a region, and
[`capability-coverage.md`](../requirements/views/capability-coverage.md#p0-categories)
gives a region no reference phrase and no clue.

The `box-with-hole-region-volume` record asks "What is the volume of the target
region?" with no clue and claims one region, the removed material. The program
has at least the construction region and the removed region. The final solid is
a solid state, not a region, but the prompt has no phrase to bind either, so a
reader cannot tell which region "the target region" means. The owner rejected
the record on 2026-11-29.

The same gap appears on the reference side. `stacked-vertex-position-step-5`
clues 3 and 4 compare the target vertex with "a region whose Z centroid is
greater than `2.911`" and "a region whose Y centroid is less than `-4`".
[`reference-forms.md`](../requirements/views/reference-forms.md#a-region) says a
region has no reference phrase, and
[`capability-coverage.md`](../requirements/views/capability-coverage.md#p0-categories)
gives a region no reference phrase and no clue, so those clues violate the
current contract. The prompt also never tells the reader what a region is: the
graph definition is "the material a feature adds, or the material it removes",
and the program has a construction region (the box), four removed regions (the
cuts), and a final solid state. "A region" could mean any of them, and the
filtered phrase in clue 4 leaves at least two of the removed regions.

The contract needs to choose:

- the region candidate set: every construction, add, or remove region in the
  program; only the feature-added and feature-removed regions; or only the
  regions of the final state;
- a region reference form, such as "the removed material" or "the material the
  `<operation>` removes", so a question or clue can name the target;
- or a property-clue binding rule, such as "The target region has a volume below
  `100`", which narrows the construction and removed regions without a
  reference phrase.

**Recommendation:** Add a region reference form keyed by the operation and sign
("the material the `cutBlind` operation removes", or "the removed material")
and define the region candidate set as the feature-added and feature-removed
regions of the program, with the construction region excluded unless the task
names it. Re-ask `box-with-hole-region-volume` as "What is the volume of the
material the `cutBlind` operation removes?" If P0 cannot add the reference
form, use the property clue instead: "The target region has a volume below
`100`", which narrows the `1000` construction region and the `25.13` removed
region to the removed one and makes the record two steps. Until one of these
lands, the region target is uncovered, `box-with-hole-region-volume` is not
P0 task vocabulary evidence, and `stacked-vertex-position-step-5` is not P0
task vocabulary evidence while its region clues are undefined. Update
`reference-forms.md`, `capability-coverage.md`, `task-structure.md`, the region
oracle, and the stacked vertex oracle.

#### MC-114 — an identity choice's candidate has no descriptor text

[`release-dataset-contract.md`](../requirements/release-dataset-contract.md)
§4 says an identity choice's `candidate` is "the entity descriptor text, not the
entity ID", and
[`04-render-prompt-and-choices.md`](pipeline/04-render-prompt-and-choices.md)
repeats it for the release projection. The `entity` group of `AnswerValue` has
three parts: "the CAD graph entity ID, its entity type, and its canonical
descriptor text. The descriptor is the consumer-facing value; the entity ID is
audit data"
([`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md)).
No document defines that descriptor text, and nothing produces one.

`03b` sets it from the graph entity's `Label`
([`answers.go::projectIdentity`](../../../generator/internal/stages/03-task-generation/03b-construct-task-definitions/answers.go)),
and every CAD graph entity's `Label` is its local ID
([`assemble.go::addEntity`](../../../generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph/assemble.go)),
which for a face is `ent:<sha256>`
([`canonicalization.py::entity_key`](../../../generator/python/cadqa_dataset_generator/canonicalization.py)).
So the text the contract calls the descriptor is byte for byte the entity ID
the same sentence forbids. The hand-authored
[`box-identity-top-face`](pipeline/testing/oracles/task-construction/box-identity-top-face.json)
record wrote the descriptor as the `position` value `max_z`; the owner rejected
it on 2026-11-29 because `max_z` is not a reader-facing answer, and the record's
README says the label kind "holds an identity answer's descriptor text, while
the release's `label` is the `A`–`G` choice position"
([`oracles/task-construction/README.md`](pipeline/testing/oracles/task-construction/README.md)
§3.6). So the only P0 task vocabulary evidence for `Identity` and `Multiple
choice` is the constructed golden record at `P0-W6a`, whose `choices` the
golden-record test compares
([`golden/README.md`](pipeline/testing/golden/README.md) §3.5).

Because the descriptor has no contract, `04` cannot project an identity row.
Its choice-candidate text has no `entity` case, so it writes an empty string for
every option; `05` then rejects the row in the second pool entry as
`choice answer values are not distinct`
([`validate.go::validateChoices`](../../../generator/internal/stages/05-validate-and-export-release/validate.go)).
The constructed record would pin `ent:<sha256>` strings if the empty-string
defect were fixed without a decision, and `ent:<sha256>` is not a
consumer-facing value any more than `max_z` is.

The contract needs to choose what `candidate` carries:

- a typed descriptor text built by `03b` from the entity's category and the
  graph attributes the entity carries (face surface kind, position set, curve
  kind, coordinates), stable per entity and unique within its category in a
  state, and never the entity key;
- the rendered choice description `04` writes into the prompt, which is unique
  across the pool and reader-facing, but then the answer value depends on the
  pool and on prompt copy, `03b` has to render prose (against `TG-8`), and
  `05`'s rule that the gold candidate equals the answer-evidence answer value
  has to change;
- the graph entity label, which keeps today's code but states the opposite of
  the release contract.

The choice also fixes `EntityAnswer.Descriptor`'s producer, whether it enters
`answer_sha256` and `definition_sha256` (it does today, as part of
`GoldAnswer` and `answer_equivalent_set`), the `choices` row of the release
contract, the `04` projection, and the `P0-W6a` golden record.

**Recommendation:** Define the descriptor as a typed, task-independent text that
`03b` renders from the entity's category and its graph attributes, with a fixed
grammar and a version, and copy it into `choices[].candidate`; for a face,
`surface_kind` plus the position set, then the other stored attributes that make
it unique in the state. Keep it out of the prompt (the prompt keeps the
fact-rendered description), so the identity option's consumer-facing answer is
the `A`–`G` label and the descriptor only makes the release row recoverable.
Write the definition in `b-answer-semantics.md`, `release-dataset-contract.md`,
`golden/README.md`, and the `03b` README, add the `entity` case to the canonical
answer text `04` and `05` share, and land the constructed `P0-W6a` record with
its `choices` compared. Until this lands, the `Identity` and `Multiple choice`
rows have no P0 task vocabulary evidence.

### Technical (P0)

None. Every P0 technical contract closed in the 2026-11-28
P0-technical-contracts pass.

## P1

### Product (P1)

None.

### Technical (P1)

None. `MC-22` closed in the 2026-11-25 geometry-required pass and `MC-49`
closed in the 2026-11-25 benchmark-program-set pass.

## Closed in the 2026-11-28 P0-technical-contracts pass

- `MC-84` — the implementation-scope constants and the W3a measurements have one
  home. [`scope-constants.md`](scope-constants.md) defines the versioned
  `generator/config/scope-constants.yaml` record (graph limits, probe grid,
  sampling tolerance, offset limit, attempt limit, import/preload measurement),
  its distribution and pool provenance, the run-manifest entry, the reader
  table, and the per-program `02b` timing table. `DS-ADR-23` records the
  decision; `run-contract.md`, `02b`, `02c`, `graph-content.md`, and
  `a-construction.md` read the record. `run_report.py` is removed: its timing
  role is the table and its yield role is `yield-report.md`.
- `MC-85` — region geometry and CadQuery profile area have a producer. `02b`
  measures the added/removed region solid (`volume`, `area`, `bounding_box`,
  `centroid`) and each sketch face's area, writes `runtime_regions` and
  `runtime_profile_areas`, and `02c` copies them. `offset2D` is measured, so no
  CadQuery profile kind needs a `by_design` formula or a P1 mark.
  `graph-construction.md`, `graph-completeness.md`, `runtime-schema.md`, and the
  02b/02c docs carry it.
- `MC-86` — `02c` has a closed failure reason set in
  [`validation.md`](pipeline/extraction/validation.md#graph-assembly-failure-reasons),
  one reason per rejection condition with its disposition, including
  `state_size_limit` as `by_design`. The 02c failure boundary names the table.
- `MC-89` — `feature_kind` and `solid_kind` are present exactly when
  `is_state_producing` is true. `newObject`, `add`, `tag`, and `toPending` carry
  neither, `newObject` and `add` leave the solid mapping, and the operation
  table, field docs, and `02a` conformance assertion agree.
- `MC-93` — `Outward normal` and `Centroid coordinate` are marked in
  [`graph-content.md` §4](../requirements/graph-content.md#4-measurements) as an
  attribute read and a component of the stored `centroid`, not stored
  measurements. They have no completeness row and no coverage cell; the
  capability-coverage view records the same distinction.
- `MC-91` — the residual sample tool has an operational contract in
  [`devtools/residual-sample.md`](devtools/residual-sample.md): CLI, inputs,
  deterministic draw, seed and pool fields, output paths, the
  `cadqa-graph-differential-v1` compared set and its version rule, the shared
  `release_id` helper, and its test contract.
- `MC-96` — the `P0-W4b` fact vocabulary is written. `TG-14` and the extended
  table in `a-construction.md#fact-vocabulary` give every fact kind its
  predicate, reference condition, threshold rule, and template ID, including
  comparison, measured-angle relation, provenance, direction, measured-value,
  and earlier-clue conditions. A fact with no template is not emitted.
- `MC-97` — multiple choice has an entity `AnswerValue` group, a
  `subject_entity_key`, a typed `ChoiceFact` union, the deterministic >7
  selection that keeps the gold candidate, and the `04` mapping from each fact
  group to a `dataset.choice.fact.<kind>` template. The models and
  `b-answer-semantics.md` carry it.
- `MC-98` — `TaskDefinition.reference_clue_id` names the clue whose bound set a
  pair answer reads, is covered by `definition_sha256`, and a missing or empty
  reference is `answer_reference_missing`. The typed-model doc, identity doc,
  resolver, test doc, and oracle README agree.
- `MC-99` — a provenance clue carries a typed operation or CadQuery profile
  expression (method, operation kind, order, program line, or profile kind),
  never a graph entity ID. `04` renders the label from
  `dataset.provenance.operation_label` / `.profile_label`; `prompts.yaml` and
  `prompt-templates.md` declare them. The dead `BindingRef` provenance field is
  removed.
- `MC-100` — the four construction constants join the same scope-constants
  record, and yield is defined in `scope-constants.md` §5: accepted definitions
  per program, per family, and per step count on a 50–100-program draw, with
  attempts per accepted task. The report artifact and tool are
  [`yield-report.md`](devtools/yield-report.md).
- `MC-101` — the `P0-W4a` owner review is a 15–30 definition sample rendered
  through `04` and the `05` `skeleton` export, reviewed as ordinary task rows in
  the dataset browser. There is no separate definitions input and no separate
  review kind; the sample rows are keyed like every release row. The browser,
  ledger, plan, and protocol agree.
- `MC-102` — the M2 golden-record set is enumerated in
  [`golden/README.md`](pipeline/testing/golden/README.md#7-the-m2-record-set)
  and the three records exist: `box-volume`, `box-with-hole-top-face-area`, and
  `box-with-hole`. The set is one record per valid M2 target/answer pair.
- `MC-103` — the `P0-W4a` test inventory has an implementation map in the `03b`
  construction test contract: every named test is marked implemented, covered by
  a named test, or missing for its milestone. The budget test is
  `TestCoverSearchReportsBudgetExhaustion`; validity completeness, geometry
  requirement, clue capability, answer projection once, and probe deficit each
  have a named Go test; the margin, prompt-ambiguity, and necessary-clue-bound
  rows are no longer partial. `test_03b_shortcut_resistance` is the only
  remaining missing row, and it is P1.
- `MC-104` — `AnswerParameter` has a `position_point` group with a `point_kind`
  (face centroid, edge midpoint, vertex point, region centroid, solid-state
  centroid), included in `definition_sha256`. `04` renders the question from the
  declared point kind, not coordinates; the oracle README and model doc agree.
- `MC-92` — `MustExtractCapability` is a typed closed set, and `05` evaluates
  `extraction_capability_coverage` from the accepted report set, writes the
  manifest row, names every missing cell, and blocks. The evaluator, derived-row
  rule, typed model, and `test_05_extraction_capability_coverage` are in
  `release-checks.md`, the models doc, and the test doc.

## Closed in the 2026-11-28 absence-review pass

- `MC-94` — the absence review is the dataset release absence ledger. `P0-W3c`
  now requires one ledger row per absent program, capability, or capacity, with
  its failure reason and disposition on a program row, and the
  manual-verification protocol reviews the absence and residual ledgers. The
  browser draws the final solid state as a live three.js scene, and its ledger
  views stay read-only; no per-program review artifact is added. A program that
  was never fetched has no state to show and gets no absence row, so the absence
  review does not attempt to picture it.

## Closed in the 2026-11-28 P0-vocabulary pass

- `MC-95` — the P0 task vocabulary is enumerated and every value has evidence.
  The [P0 task vocabulary matrix](../requirements/views/p0-task-vocabulary.md)
  lists every P0 value of the five task dimensions and steps 1–5, with each row
  carried by a verified task-construction oracle or a recorded deferral.
  `DS-REQ-42` records the rule that the support table's `no_valid_construction`
  is an observation, not scope, and that a golden record cannot carry a row.
  `CadQuery workplane` and `Scalar value` are P1. The `P0-W4b` pass condition
  now names the matrix, so an uncovered P0 value blocks the milestone instead of
  passing as an unsupported support-table row.

## Closed in the 2026-11-28 P0-W4 audit

- `MC-105` — `TG-9` and `TG-10` now agree on the census. `03a` stores the
  per-program census in `TaskQuotaPlan.program_census`; `03b` reads its
  program's entry instead of deriving it again. The decision is
  [`TG-9`](pipeline/03-task-generation/decisions.md#tg-9--the-capability-census-is-derived-not-emitted)
  and the reader table in
  [`program-capability-census.md`](pipeline/03-task-generation/algorithm/program-capability-census.md).
- `MC-106` — the `P0-W4a` fact vocabulary is back inside the requirements.
  `TG-13` no longer puts aggregation in `P0-W4b`; aggregation is P1. The
  vocabulary no longer lists `edge_curve_kind` (a face-only categorical feature
  is P0), and it emits a categorical value only when `prompts.yaml` has a label,
  so `other` is not a fact. Relation facts are limited to `adjacent_to` between
  faces and `has_edge` with the target edge on the contained side; `has_face`
  and `has_vertex` have no P0 prompt phrase and are not in the vocabulary.
  `graph.go` and `facts.go` carry the same restriction.
- `MC-107` — the `03b-M2`/`03b-M3` milestone text in
  [`03b-task-construction-design.md`](../../../plans/nov-19/03b-task-construction-design.md#milestones)
  now matches the plan: M2 is `solid_state`/`face`/`edge` ×
  `volume`/`area`/`length`, and M3 is the remaining P0 task vocabulary with
  aggregation at P1. The remaining M2 record set is `MC-102`.
- `MC-108` — two answer-identity sentences are corrected.
  [`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#multiple-choice-choices)
  now says `candidate` is the answer value in its native representation and
  `gold_answer` is the label; it no longer says the candidate is in the same
  representation as `gold_answer`.
  [`c-definition-identity.md`](pipeline/03-task-generation/03b-construct-task-definitions/c-definition-identity.md#three-hashes)
  now says `task_id` clears the clue result and `definition_sha256` covers it,
  so a graph rebuild keeps the `task_id` and appends a superseding definition
  revision.
- `MC-109` — a direct binding that resolves to more than one entity is rejected
  as `target_binding_unambiguous`, not `no_cover`. The rule is in
  `construction.go::constructWitness` and `Test03bTargetAmbiguity` pins it.
- `MC-110` — the property test is in the canonical test contract:
  [`test_03b_property_over_constructed_definitions`](pipeline/testing/03-task-generation/03b-construct-task-definitions/a-construction.md)
  asserts answer uniqueness, strict narrowing, and clue truth over the final
  answer-equivalent set. `Test03bPropertyOverConstructedDefinitions` implements
  it.

## Closed in the 2026-11-27 failure-order pass

- `MC-80` — one program produces one failure, and the reported reason is the
  first check that fires. `02a` runs the whole-module checks (`syntax`,
  `import`, `missing_result`) before the statement walk, stops at the first
  failing statement, and runs AST ID and reference validation last; a
  statement's position decides between statements. The rule is
  [`pipeline.md#failure-order`](pipeline/extraction/ast/algorithm/pipeline.md#failure-order),
  [`validation.md`](pipeline/extraction/validation.md#failure-precedence) no
  longer ranks reasons across statements, and `test_02a_failure_precedence` is
  implemented.

## Closed in the 2026-11-27 `02a`-conformance pass

- `MC-81` — `transformed` is operation kind `workplane`, not `transform`. The
  allowlist row now matches
  [`pipeline.md`](pipeline/extraction/ast/algorithm/pipeline.md#constructors-and-workplanes),
  [`method-signatures.md`](pipeline/extraction/ast/algorithm/method-signatures.md),
  and the runtime workplane rule; `transformed` leaves the `SolidKind` transform
  mapping in [`solids.md`](pipeline/extraction/ast/features/solids.md#mapping)
  because it produces no solid state, so it carries neither `feature_kind` nor
  `solid_kind`. The method stays deferred in `02a` until its argument
  expressions are projected.

## Closed in the 2026-11-27 AST-document pass

- `MC-77` — the AST extraction result is one `ast_program` row with a canonical
  `ast_json` document (`EX-27`). The document carries operations, aliases,
  workplanes, profiles, paths, selectors, and inline expression trees; the
  recursive `AstExpression` is a JSON member, not a Parquet struct. The child
  tables and `ast_failures` are gone; a rejection is a row with
  `ast_status = failure` and no document. The contract is
  [`ast-schema.md`](pipeline/extraction/ast-schema.md) and
  [`artifacts.md`](pipeline/extraction/artifacts.md#02a-ast-extraction-table);
  `ast_schema_version` is `cadqa-ast-v2`.
- `MC-78` — the AST result carries `import_alias`, not an `imports` list. The
  step doc, the typed model, and the test contract agree, and `CadQueryImport`
  is removed.
- `MC-79` — with no AST child tables, the program columns live once on
  `ast_program`; the common-column claim has no child-table subject.

## Closed in the 2026-11-27 answer-freedom pass

- `MC-83` — the answer-freedom check had no boundary around the program text.
  [`prompt-content.md`](../requirements/prompt-content.md#1-prompt-parts) says
  "the prompt does not contain the answer", and the prompt is defined as the
  frame line, the program text, the question, the clues, and the choices, so a
  literal reading made the program text part of the checked region. `05`
  searched the whole prompt, and a volume task with answer `0` was blocked
  because the program contains `moveTo(0, 0)`.
  **Decision: the checked region is the authored prose.** The program text is
  input the LLM model must reason about, and an answer value that is one of its
  literals is not a leak; the choice list is answer data, and listing the gold
  answer among the choices is the task, with `choice_pool_valid` as its own
  check. The rule is in
  [`05` validate and export release §Scope](pipeline/05-validate-and-export-release.md#scope):
  the prompt minus the fenced program block and minus the lines the choice list
  contributes, which leaves the frame line, the question, and the clues. A label
  answer is compared by the answer value behind the label, because a label is an
  index into the choice list and can never be unique in the text.
  `test_05_answer_freedom` pins the boundary: a literal in the program passes,
  the same value in the question or a clue blocks, an answer of `12` does not
  match a `120`, and a prompt with no fence is checked whole.

## Closed in the 2026-11-27 clear-case-margin pass

- `MC-82` — the clear-case margin had no owning stage. `graph-content.md` §4.2
  says a task built on a below-margin predicate is rejected and names a cut
  tangent to a face as the case it catches; the fixtures README placed that
  program in the rejection set with the assertion in `02c`; `02c` has no margin
  rule, and `03b`'s validity table already carried `predicate_margin`.
  **Decision: the margin is a construction rule, owned by `03b`.** The rule is
  now written out at
  [`03b`/`a-construction.md` §Clear-case margin](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#clear-case-margin):
  the two bands, the entity size `d` each predicate uses, the zero-tolerance and
  threshold cases, and that an undecided predicate fails `predicate_margin` with
  `by_design` rather than rejecting the program. `02c` keeps emitting the pair
  with its tolerance, so the graph does not hide the fact. The tangent-cut
  rejection fixture is **withdrawn**, not moved: four tangent-cut programs pass
  `01d` to `05` unchanged, and the tangent bore's pairs are exactly decided
  while its geometry is wrong (half the cylinder is cut and a spurious mid-plane
  face appears). The margin has nothing to reject in that program, so a fixture
  asserting `predicate_margin` on it would be a promise the constructor cannot
  keep. The check is tested with constructed relation rows instead, as
  [`test_03b_predicate_margin`](pipeline/testing/03-task-generation/03b-construct-task-definitions/a-construction.md)
  names, and the fixtures README records why the program is not there.

## Closed in the 2026-11-27 row-identity pass

- `MC-75` — `03b` and `04` did not implement `DS-ADR-07`. The run contract now
  states the supersede rule, and `03b`/`04` resume per `task_id`: an accepted
  `definition_sha256` (or `04` row content hash) is skipped, a changed one is
  appended as a new revision part, and the parts are never rewritten. A part's
  `cadqa.artifact_identity_sha256` is the hash of its sorted `(unit_key, content
  identity)` pairs, and `05` deduplicates the union by `task_id` with the latest
  sequence winning. The contract is
  [`run-contract.md` §6](run-contract.md#content-identity-and-assignment) and
  [§7](run-contract.md#7-resume); the decision is `DS-ADR-07`.

## Closed in the 2026-11-27 exit-code pass

- `MC-76` — a `run_id` mismatch had exit 1 in §2, §7 step 3, and the code-1 row
  of §9.4, exit 2 in the CLI section and the code-2 row, and the promised
  field-level diagnostic did not exist. The contract now has one failure code:
  a malformed invocation and a blocked run both exit **1**, an interrupt exits
  130, and a usage error writes a `usage:` prefix to stderr. The same rule
  governs a `--run-dir` naming another run, so §2, §7 step 3, §9.1, §9.4, and
  `test_run_contract_run_directory_allocation` agree. The
  mismatch message now comes from `shared.RunIdentityDifference`, which compares
  the requested and stored identities field by field and names the first
  difference as a dotted path, so `test_run_contract_manifest_mismatch` is
  implementable and implemented.

## Closed in the 2026-11-27 W2-scope pass

- `MC-71` — the P0-W2 `05` check set is written as the `skeleton` validation
  mode in `05`: table validation, failure reconciliation, and
  `graph_completeness` are enforced; the check file may list no checks; the
  support table and the three review ledgers are not read and their manifest
  hashes are null. The `full` validation mode adds the check suite, support
  table, and review gate. The transfer overlap and the benchmark set move to P1
  (`DS-ADR-19`), so no P0 run needs `--external-benchmark`. The W2 end-to-end
  test names the skeleton check set. The dataset browser and `05` share the task
  review ledger path
  `<run_dir>/05-validate-and-export-release/review-ledger.parquet`, exposed as
  `--review-ledger`; `--residual-ledger` is the matching residual path.
- `MC-74` — `ReleaseTable` is `[]ReleaseRow` with no `release_id` column;
  `PolicyFiles.Tolerance` is a hash-only `TolerancePolicyFileRef`;
  `ExecutionEnvironment` no longer carries `environment_id`, which the runtime
  schema derives from the environment class; and `TaskReviewLedgerRow`,
  `AbsenceLedgerRow`, and `ResidualLedgerRow` are declared in the `05` models.
  `DS-ADR-16`'s P0 check is superseded by `DS-ADR-19`.

## Closed in the 2026-11-27 P0-W2 test-contract pass

- `MC-68` — the W2 end-to-end test asserts the one-step volume row against the
  graph measurement and does not compare a golden record; golden records start
  at `03b-M2`. The stale `answer.tolerance` sentence was corrected, and the
  record's `answer_unit` was removed with the unit column.
- `MC-69` — the W2 chain runs on the committed three-row pipeline fixture pool
  from `testing/fixtures/pipeline-pool.json`, with the small-run
  `SelectionPolicy` named in the test doc. Box-with-hole is a direct
  `02c`/oracle test program, not a chain input.
- `MC-72` — the release has no `answer_unit` column; the answer identity is
  `(answer_format, answer_meaning, gold_answer)`, and no prompt renders a unit.
  The dead `label.unit` table was removed.

## Closed in the 2026-11-27 pair-answer oracle pass

- `MC-73` — pair answers have one shape. The oracles README now names the clue's
  bound reference set as the pair endpoint and lists three answer-parameter
  variants: membership point, position point, and topology category. The oracle
  schema rejects `distance_reference` and `angle_reference` and requires a
  reference-binding clue for a `Distance` or `Angle` answer.
  `box-top-bottom-distance` and `box-top-front-angle` were rebuilt with a null
  answer parameter and a clue-bound reference; the angle record also satisfies
  `DS-REQ-34` on the box-with-hole program. The contract is
  [`task-structure.md`](../requirements/task-structure.md#9-resolved-questions)
  §9 Q3 and the
  [`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-resolver)
  answer resolver.

## Closed in the 2026-11-27 pair-distance pass

- `MC-67` — `distance` declares its endpoint entity kinds and has a producer.
  [`graph-content.md`](../requirements/graph-content.md) §4.1 declares a face
  and an edge, and because a reference class is always a face class the emitted
  rows are face–face and face–edge; an edge–edge pair needs an edge reference
  class, which P0 does not have (`02c` Q1). `02b` captures the dense measured
  residue while the state and CadQuery are in hand, written as
  `runtime_pair_distances`
  ([`02b-execute-cadquery.md`](pipeline/02b-execute-cadquery.md#pair-distances),
  [`runtime-schema.md`](pipeline/extraction/runtime-schema.md#runtime_pair_distances),
  `runtime_schema_version` v2), and `02c` copies each row as a measured
  `distance` measurement with the kernel name as its evidence rule. The cost is
  measured rather than argued: the full emitted set is 38.5 ms at the median,
  185 ms at p90, and 811 ms at the worst of 40 sampled programs, against the
  30-second child limit, and the specialized extrema classes are 20–3,000 times
  faster per pair than the generic dispatcher (`EX-25`). The consumer the entry
  did not name was also missing: no P0 binding joined the target to a second
  entity. `task-structure.md` §9 Q3 resolves it — a clue binds its reference
  set, a pair answer reads the nearest member, and no task narrows a second set.
  Since `DS-REQ-41`, the vertex/straight-edge subset is a derived predicate; the
  captured set is the kernel-only residue.

## Closed in the 2026-11-28 02a depth pass

- `MC-111` — the filter lambda's comparison has no expression node. The typed
  expression tree has `lambda` with a body, but no comparison expression kind,
  so the comparator and threshold cannot be represented inside the tree. They
  are carried by `AstSelector.filter_predicate`, and a `filter` operation's
  `args` is empty; the behavior is recorded in
  [`expressions.md`](pipeline/extraction/ast/features/expressions.md), and `02b`
  evaluates the original program text, so no consumer reads the lambda as an
  expression.

## Closed in the 2026-11-27 review-ledger pass

- `MC-64` — the review gate has three ledgers. The dataset release task review
  ledger is the sampled matrix in the
  [`05` review gate](pipeline/05-validate-and-export-release.md#review-gate),
  recorded through the one human review frontend, the
  [dataset browser](devtools/dataset-browser.md). The dataset release absence
  ledger is exhaustive over every upstream absence: one derived row per absent
  program, capability, or capacity, keyed
  `(pipeline_stage, subject_kind, subject_identity)`, with the upstream
  `FailureDisposition` and its evidence; it carries no human verdict. The
  dataset release geometry residual ledger is a uniform draw from the pinned
  dataset release program pool, `min(pool_size, 300)` programs at
  `bound_p = 0.01` and 95% confidence, each run through the CAD graph
  kernel-oracle differential; any mismatch blocks. `05` derives the expected
  absence key set from the failure partitions, the `GraphCompletenessReport`
  set, and the deficit ledger, and blocks on a missing row or an
  `extractor_gap`; it blocks a short geometry residual-defect sample or any
  mismatch. The manifest records `review_ledger_sha256`,
  `absence_ledger_sha256`, and `residual_ledger_sha256`, and the three ledgers
  are internal control documents. `residual_sample.py` writes the residual
  ledger and `05` writes the absence ledger.

## Closed in the 2026-11-25 failure-disposition pass

- `MC-65` — a rejection carries a typed `FailureDisposition` in
  [`failure-record.md`](failure-record.md#failure-disposition): `by_design` is a
  rejection the contract intends at the declared scope, `corpus_defect` is
  invalid CadQuery program or a runtime result the contract excludes, and
  `extractor_gap` is a supported construct a pipeline stage failed to capture.
  Every rejecting pipeline stage's closed reason set names the disposition its
  reasons carry: `01d` in
  [`01d-normalize-programs.md`](pipeline/01d-normalize-programs.md#failures),
  `02a`/`02b`/`02c` in
  [`extraction/validation.md`](pipeline/extraction/validation.md#ast-validation)
  and
  [`02c-build-cad-graph.md`](pipeline/02c-build-cad-graph.md#failure-boundary),
  `03b` in
  [`a-construction.md`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#failure-reasons),
  and `05` in
  [`05-validate-and-export-release.md`](pipeline/05-validate-and-export-release.md#failure-record).
  The disposition is a function of `(pipeline_stage, reason_code)`, so it stays
  out of the dedupe key and the merge requires it to agree. `05` counts by
  disposition during reconciliation and aggregation, and the Go `FailureRecord`
  struct, validation, merge comparison, and Parquet round trip carry the column.
  The decision is `DS-ADR-17`.

## Closed in the 2026-11-25 extraction-capability-coverage pass

- `MC-66` — the must-extract capability set is `MustExtractCapability` in
  [`extraction/validation.md`](pipeline/extraction/validation.md#the-must-extract-capability-set):
  the closed P0 set of entity, relation, and measurement cells, taken from the
  P0 marks of the completeness tables and never from the census. A cell is
  covered when at least one accepted program's `GraphCompletenessReport` carries
  it with `actual_count > 0`, and the report row identity is the cell identity.
  `extraction_capability_coverage` is an enforced release-scope `set_equal`
  check in
  [`release-checks.yaml`](../../../generator/config/release-checks.yaml) over
  the declared set and the realized declared cells; a miss blocks the export
  ([`release-checks.md`](pipeline/05-validate-and-export-release/release-checks.md#extraction-capability-coverage)).
  The census and `capability_deficit` stay a quota-planning tool. The decision
  is `EX-24`, and the support-table derivation now says that
  `no_valid_construction` does not distinguish a grammar limit from a capability
  no fixture graph carries.

## Closed in the 2026-11-25 benchmark-program-set pass

- `MC-49` — the external benchmark program set is an artifact in
  [`artifacts.md`](artifacts.md), written by the release author and identified
  by benchmark name, revision, split, normalization version, and file hash. Its
  typed declaration is `ExternalBenchmarkProgramSet` in
  [`05` validate and export release](pipeline/streamlined/models/05-validate-and-export-release.md#externalbenchmarkprogramset-parquet).
  `05` validates it against the run manifest's `external_benchmark` and blocks
  the P1 exact-text overlap; the P0 part of this rule is superseded by
  `DS-ADR-19`. The P1 same-CAD-model comparison is a graph-reading audit over
  the same set. The release manifest records the identity, revision, split, and
  hash as validation provenance excluded from `release_id`. The decision is
  `DS-ADR-16`.

## Closed in the 2026-11-25 shortcut-resistance pass

- `MC-63` — R-5 is re-scoped to P1 and measured by a `03b` quality gate, not a
  release check. `shortcut_resistance` resolves the answer dependency chain from
  the CAD graph, records the operation count and topology flag, and rejects a
  shape-required definition whose chain is below `dependency_operation_min` with
  no topology dependency. An unresolved chain is `unknown` and also rejects. The
  quality gate stores no chain, adds no `TaskDefinition` or release column, and
  does not build a symbolic CAD engine. The P0 release makes no R-5 claim; the
  Phase 2 baseline measures the LLM-model consequence. `P1-W5` owns the
  implementation; the requirement is
  [`requirements/shortcut-resistance.md`](../requirements/shortcut-resistance.md)
  and the worked examples are
  [`requirements/views/shortcut-resistance.md`](../requirements/views/shortcut-resistance.md).

## Closed in the 2026-11-25 geometry-required pass

- `MC-22` — `geometry_required` is "at least one task reasoning step (a task
  clue step or the task answer step) depends on the built shape". The clue-only
  definition was false for a 0-clue 1-step task, contradicting the accepted
  `box-volume` and `box-membership-inside` records. `R-4` is restated the same
  way. `03b` derives the flag from `answer_meaning` and `clue_type`: an answer
  step reads the built shape for every meaning except `Identity` and
  `CadQuery workplane state`, and a clue step reads it for every clue type
  except `provenance`. `geometry_required_recorded` checks the stored flag
  against that derivation. The 95% floor is executable:
  `built_shape_share_floor` selects `value: true`, and the policy schema now
  defines `value` and `minimum_value`; the sibling `steps_three_or_more_share`
  selects `minimum_value: 3`. `box-volume` stays true under this dependency
  rule; shortcut resistance is R-5 and is measured by the baseline report, not
  by this field.

## Closed in the 2026-11-25 pair-emission pass

- `MC-50` — a reference is a set, and pair emission emits every member of a
  reference class up to one bound. `DS-REQ-37` states the rule:
  `graph-content.md` §4.1 splits pair kinds into sparse (every true pair, no
  reference restriction) and dense (each reference class within
  `max_anchor_class_size`), emits a class whole or not at all, and records the
  constant as a reference-vocabulary bound measured from the pool, provisionally
  8. `named entity` is retired in favour of **reference class**. `BindingRef`
  carries the set expression — category, the one condition the phrase names,
  the reduction form, the aggregation, and the state scope — and not a
  resolved entity, so a definition's identity does not depend on the graph's
  entities. The same pass marks `DS-ADR-04`'s graph size figures stale,
  requires dictionary encoding on the endpoint columns, fixes the pair-row
  sort order, and records the per-program assembly representation as
  `DS-ADR-14`.

## Closed in the 2026-11-21 run-contract pass

- `MC-29` — the run-level execution contract is
  [`run-contract.md`](run-contract.md). A run is one durable directory with a
  `run.json` manifest: `run_id`, generator and component versions, policy file
  hashes, and the run-level `TolerancePolicy`. New runs are allocated as
  `<runs_root>/run<NNNN>`; the number is local and excluded from `run_id`, and
  `generator list` reads the manifests in order. Each pipeline stage commits
  immutable Parquet parts as units complete; the part is the unit's completion
  marker, and resume reads the committed parts and skips completed units. Bulk
  state is Parquet; JSON is limited to the run manifest, pipeline stage
  completion markers, the deficit ledger, and other small or rare control
  documents. A unit is flushed when it completes, or at most every 30 seconds,
  asynchronously through one writer per pipeline stage. The contract also
  defines the shared cache, the run lock, the command-line interface, the exit
  codes, and partial-run cleanup. The run manifest and pipeline stage completion
  markers are rows in [`artifacts.md`](artifacts.md); the contract is its own
  document because it is larger than the artifact table, and `artifacts.md`
  keeps the ownership and format rows.

## Closed in the 2026-11-20 streamlined pass

- `MC-20` — `03a` allocate task quotas counts one program per `program_id`. When
  two selection rows share a `program_id`, the row with the lexicographically
  smallest `source_id` is used and its family is the program's family; the other
  row is excluded from the plan and the conflict is recorded. `01b` still keeps
  both rows for collection accounting, and one `program_id` now produces one
  family and one set of `task_id` values.
- `MC-18` — the post-execution program floor is data. `03a` records a
  `capacity_deficit` with detail `program_floor_short` when
  `usable_program_count` is below `policy.usable_floor`; `03c` promotes reserve
  programs through the slow loop, and an exhausted reserve records an
  `AcceptedMiss` that the `programs_min` check turns into a blocked export.

## Closed or merged in the 2026-11-20 pass

- `MC-41` — the construction test contract is
  `pipeline/testing/03-task-generation/03b-construct-task-definitions/README.md`:
  a definition tier that re-evaluates every validity rule the definition
  decides, a graph tier for pair emission, point probes, and the clear-case
  margin, and an end-to-end tier that constructs the golden record and compares
  its counts against the graph. `03b` now names every validity rule and owns its
  failure reason set, so a skipped rule is a visible defect rather than an
  absent check. Rejection fixtures are kept apart from coverage fixtures, so a
  degenerate program cannot make a support-table cell look supported.
- `MC-15` — multiple choice is checked against a named list of nine P0 rules and
  one P2 rule. `choice_pool` is typed and labeled at construction, so a label is
  a position and `gold_answer` is a label before the definition is hashed. The
  release table carries a `choices` column of label and answer value, so `05`
  rechecks the pool without parsing the prompt, and a label counts by the answer
  value it denotes. It absorbs `MC-24`.
- `MC-42` — the golden record is a versioned JSON file per task, defined in
  `pipeline/testing/golden/README.md` with the program, construction input, task
  description, canonical clue sequence, answer, and evidence. The first record
  is `pipeline/testing/golden/box-with-hole.json`; the `03b` Go test validates
  the format (`missing` until the constructor lands). The box-with-hole chain is
  three steps, not the plan's four: the BRep seam edge changes the counts, and
  the plan's comparison is redundant.
- `MC-11` — `04` takes `NormalizedProgram` and `RenderConfig` (the validated
  `PromptTemplateSet` plus the release `RenderSeed`). The task render seed is
  derived from the release seed and `task_id`, and the manifest records the
  release seed with the template version and file hash.
- `MC-26` — release contract section 7 is a field table with `release_id`,
  `generator_version`, `upstream_dataset_version`, the external-manifest hash,
  and the benchmark identity fields; `release_id` is `cadqarel:<sha256>` over
  the release inputs, with `release_table_sha256` kept separately for byte
  integrity. Section 8 is the dataset card outline, including the answer
  conventions. `05` owns both and writes the card from the manifest. The
  benchmark program set the fields name is `MC-49`.
- `MC-12` — `04` render prompt and choices owns the projection, and the release
  contract carries one `Carries` row per column. Answer text is copied, never
  re-serialized; `clue_types` comes from `clue_reduction_form_profile`;
  `prompt_sha256` is over the `prompt` UTF-8 bytes; `answer_sha256` is copied
  and not recomputed. `answer_schema_version` is now a `TaskDefinition` field,
  which `answer_sha256` already hashed.
- `MC-25` — `prompts.yaml` and its schema are written in `prompt-templates.md`;
  the Go `04` loader test validates the file (`missing` until `04` lands, and
  there is no Python prompt-template contract). The file carries template IDs,
  typed placeholders, and label tables in one `dataset` namespace; evaluation
  prompts are harness-owned and outside this file. `04` rejects a missing,
  extra, or untyped placeholder.
- `MC-13` — `05-validate-and-export-release/release-checks.md` lists one check
  per requirement statement, with its scope, bound, and first-release
  disposition.
  A miss blocks export until the owner accepts it into `known_misses`; a bound
  that coverage makes impossible is `superseded` rather than a miss. The
  conditional release share is one implementation, called by `03a` and `05`.
- `MC-38` — the release table carries `clue_reduction_form_profile`, and
  `support/` carries five tables including `clue-reduction-form-by-step.json`.
  `04` copies it from the definition, and `05` reads it for clue reduction form
  coverage.
- `MC-46` — dissolved. The census is a typed function of the graph, not an
  artifact: `03a` derives it and stores the union per family in
  `family_profiles`, `03b` derives it per program, and `03c` reads the plan.
  `TG-9` supersedes the sentence in `TG-6` that says `02c` emits the census.
- `MC-44` — feasibility is the constructor's output over a committed coverage
  fixture set, not an abstraction of the grammar. The contract is written in
  `task-step-support.md`, and the structural and witness tiers are in
  `pipeline/testing/00-support-tables.md`. Fixtures are programs, so no Parquet
  enters the repository. The fixture programs and `support-table.json` are
  implementation artifacts and do not exist yet.
- `MC-14` — `failure-record.md` owns the row schema, the dedupe key, the merge,
  the order, the reconciliation rule, and the aggregation. The record is one
  partition per rejecting pipeline stage, merged by `05`.
- `MC-40` — `DeficitClass` is a closed set of seven classes in `03c` resolve
  deficits, `03a` records the allocation detail instead of a class, and the
  census decides between a capability and a capacity deficit. A probe deficit
  stays local to its state; a pair that is not emitted is not a class.
- `MC-37` — the definition fields are written: `state_scope`,
  `clue_reduction_form_profile`, `answer_parameter`, and `geometry_required` are
  fields; `answer_evidence` carries `answer_equivalent_set` and `point_probe`;
  `validity_record` is typed.
- `MC-09` — canonical JSON, three hash inputs, and the provenance block are
  written in `03b`, with `TG-3` recording why assignment is excluded from
  `definition_sha256`.
- `MC-16` — dissolved. The implementation-scope filter is the support-table
  derivation: it takes `implementation_scope` from the requirement marks, so a
  value above the release scope has no row and is neither planned nor accepted.
  `03a` calls the same derivation, and `05` reads the persisted tables. No
  separate scope file or filter exists.
- `MC-48` — resolved in favour of the derivation. `03a` does not read the
  tables as data; it calls the derivation that writes them, and `TG-4` now says
  so. The plan and the QA projection cannot disagree.
- `MC-31` — the slow loop in `03c` resolve deficits includes `01d` normalize
  programs; the flow line in `00` end to end was the defect and is fixed.
- `MC-17` — reserve rows are fetched but not normalized or graphed; promotion is
  the slow loop, in `01c`, `01d`, and `03c`.
- `MC-23` — the stop rule is three rounds with a 20% growth cap and an
  `AcceptedMiss`, in `03c`.
- `MC-45` — the P1 balance row is an equal share among supported forms, in
  `task-structure.md`.
- `MC-27` — the benchmark is pinned in the manifest, in `05`, and the transfer
  comparison is PRD Q7. The entry's Q1 reference was a misnumbering; no Q1 was
  retired.
- `MC-28` — the owner reviews a P0 sample behind a blocking gate, in `05`.
- `MC-47` — a scalar target is defined as a measurement instance but is
  deferred; a measurement of an entity records the entity as the target, in
  `task-structure.md` and `03b`.
- `MC-35` — the relation row now carries `tolerance` and CAD graph evidence,
  both excluded from `relation_id`, in `graph-persistence.md`.
- `MC-43` — the named-endpoint derivation, the pair rows, and the state-size
  rejection are written in `graph-construction.md`.
- `MC-08` — the resolver table is written in `03b` construct task definitions,
  with the angle, position, material-change, and topology-change conventions.
  The dataset card now has to state them for consumers.
- `MC-39` — clue reduction form is coverage-only in P0, with one clue occurrence
  per supported form per step count and no share; `03a` allocate task quotas now
  says so.
- `MC-36` — the state entity limit is a scope constant measured once per
  implementation scope, and the rule is written in `graph-content.md` section
  4.1. The first number is produced when the P0 pool is selected, which is plan
  work rather than a missing contract.
- `MC-32` — the external manifest has no link field; the repo-wide link check
  passes.
- `MC-34` — the implementation README now lists the test contract folder and the
  streamlined folder.
- `MC-19` — merged into `MC-18`; both named the same backfill path.
- `MC-24` — merged into `MC-15`; both named multiple-choice fairness.
- `MC-10` — merged into `MC-09`; identity and provenance are one reproducibility
  contract.
