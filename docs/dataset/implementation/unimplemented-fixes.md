# Unimplemented fixes

**Status:** ephemeral ledger, 2026-11-30. A fix listed here is already written
into the docs — a contract was patched or a decision was recorded — but the code
does not implement it. The entry is smaller than a plan work item and is not a
contract, an open question, or a missing contract. The owning document is
authoritative; if its contract changes, the entry changes or is deleted.

## What belongs here

- a doc sentence that states a behaviour the code contradicts;
- a decided wording, guard, or field the code does not produce;
- a doc-only fix that needs no new milestone, dataset revision, or decision.

## What does not

- an absent or contradictory contract:
  [`missing-contracts.md`](missing-contracts.md);
- a decision the owner has not made: [`open-questions.md`](open-questions.md);
- work that needs a milestone, a schema change, or a new pipeline stage: the
  implementation plan.

## Lifecycle

One entry per gap, numbered `UF-N`. An entry names the owning doc, the doc
sentence, the code location, the observed behaviour, the verification that
would close it, and its status. Statuses:

- `open` — the doc is decided and the code is missing;
- `blocked` — an open question or missing contract decides whether the doc
  stands;
- `withdrawn` — the doc changed instead of the code.

Delete an entry when the verification passes; do not keep closed entries as
history. A fix that needs a milestone belongs in the plan, with at most a
one-line pointer here.

## Open

### UF-19 — The request carries the static operation order, not the row-ranked one

**Owner docs:**
[`d-fill-scheduler.md#request-shape`](pipeline/03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md#request-shape),
which defines `preferred_operations` as the operation hint ranked by the
operation rows, and
[`operation-balance-final.md` §4](../../../plans/dec/02/operation-balance-final.md#4-step-3--the-row-ranked-preference),
which says "The request carries the ranked list".
**Status:** open.

`fillScheduler.buildDeficits` computes
`s.preferredOps[key] = s.preferredOperations(key)`, the normalized-deficit
ranking, but `fillScheduler.batch` builds the request with
`preferredOperations: s.fill.OperationPreference`, the static pilot order
(`generator/internal/stages/03-task-generation/03b-construct-task-definitions/fill_scheduler.go`).
`s.preferredOps` is never read, so the cover search runs with the declared
tie-break list instead of the live ledger order the contract describes.

**Observed (2026-12-03, 56-task step-9 release).** The release carries 333 clue
occurrences: angle 55.6%, centroid 18.6%, area 10.2%, adjacent_to 9.9%,
categorical 5.7%. The plan's step-9 occurrence targets are centroid 56.6%,
angle 18.9%, area 18.9%, adjacent_to 5.7%. The kept fact pool is
centroid-heavy (66.3% centroid, 18.0% angle), and the static order puts angle
second and centroid last, so the first cover is 60.9% angle. Under the final
deficit order (centroid first) the first cover is 74.3% centroid and 5.0%
angle. The measurement is the gitignored artifact
`runs/manual_verification/step9-operation-mix-2026-12-03/`.

**Not a one-line fix.** Centroid-first loses a cover for 71 of 146 witnesses
inside the 20,000-expansion cap, because the centroid subtree consumes the
shared budget before the angle branch. The wiring needs a per-operation
expansion share or a pruning change; the same starvation is `HD3`'s remaining
justification in
[`high-step-depth.md` §3.6](../../../plans/dec/02/high-step-depth.md#36-the-operation-order-and-the-shared-budget).

**Verification.** A request for a step whose ledger underfills centroid carries
centroid first, and a fill run moves the operation-occurrence mix toward the
plan targets without reducing the accepted task count.

### UF-20 — A member-level named-set read has no plural phrase builder

**Owner docs:**
[`prompt-content.md` §4.3](../requirements/prompt-content.md#43-reference-sets-p1)
and the
[reference-forms view](../requirements/views/reference-forms.md#a-named-reference-set).
**Status:** open.

The contract says a named set's direct and versioned phrases stay singular
(`face R1`), but a later clue that reads the set's members names them in the
plural (`the second largest of the faces in R1`). The default
`render_reference.go::namedReferencePhrase` returns only the singular label
phrase, and the only member-level form today is the aggregated named-set
template, which selects `category_label_plural` in `prompts.yaml`. A new
member-level form — a count, a membership read, or an "each face in R1" reader —
would use the singular phrase unless it selects the plural label explicitly, so
the contract's plural rule is not enforced by the shared phrase builder.

**Verification.** A render test pins a member-level named-set reference to the
plural category noun (`the faces in R1`), and a render guard rejects a
member-level read that carries the singular `face R1` phrase.

### UF-7 — Operation value answers are never supported

**Owner docs:**
[capability coverage](../requirements/views/capability-coverage.md#p0-answer-meanings),
[support derivation](pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md),
and [`task-structure.md`](../requirements/task-structure.md) §§2.1 and 2.4.
**Status:** withdrawn (2026-12-04). `DS-REQ-54` defers the operation target and
its signed effect answers to P2; `P2-W7` carries the work, and this entry stays
as the P2 defect record.

`capability-coverage.md` gives `operation` the `material_change` and
`topology_change` answer meanings, read from `volume_change` and
`topology_change`; `support-table.json` supports both at steps 1–3; and
`task-structure.md` makes Operation a P0 target and both meanings P0. The code
never offers the cell:

- `censusGraph.candidates` in the `03a` census
  (`generator/internal/stages/03-task-generation/03a-allocate-task-quotas/`)
  returns every operation entity. Operation entities carry no `state_id`, so
  the final-state filter removes none of the CadQuery workplane, CadQuery
  selector, sketch, or path operations.
- `stepBoundFor` then calls `measurementAnswerText` for every candidate.
  `volume_change` and `topology_change` are written only on the operations that
  produce a solid state. One unmeasured operation then rejects the cell for the
  whole program.
- `answerMeaningsForCategory` does list `operation` with the two meanings,
  but the census never emits them; `03b`’s capability profiles carry
  `operation` only with `identity`.

**Observed (run0003).** The release exports 0 operation targets, 0
`material_change`, and 0 `topology_change`. The target ledger has 49 unfilled
`operation` target slots and `capability_deficit` decisions for both meanings.
No program of the 130 in the run has every operation measured, so no program can
offer either cell. The `operation + identity` cell is also unaccepted (27
profiles, 0 accepted attempts); the missing prompt-safe operation description is
tracked by `KI-DS-REQ-21` in
[`dataset-kernel-known-issues.md`](../../../plans/nov/19/dataset-kernel-known-issues.md#ki-ds-req-21--taskdefinition-has-no-prompt-safe-entity-description),
and that is a second blocker, not the cause of the zero for those two answer
meanings.

**Verification.** `MC-116` fixes the operation target phrase and candidate set.
A program whose operation set mixes CadQuery workplane, CadQuery selector, and
solid-producing operations then reports `operation + material_change` and
`operation + topology_change` in its census; `03b` constructs at least one task
for each; the target ledger’s `capability_deficit` rows for the two meanings
disappear.

### UF-8 — A clue-bearing CadQuery profile task is still constructible

**Owner docs:**
[`task-structure.md` §2.4.1](../requirements/task-structure.md#241-answer-meaning-and-the-graph),
[`shortcut-resistance.md`](../requirements/shortcut-resistance.md#gold-task-review),
and
[`DS-REQ-49`](../requirements/decisions.md#ds-req-49--a-construction-only-subject-is-not-a-task-target).
**Status:** open.

`DS-REQ-49` makes a CadQuery profile target ineligible: its only answer meanings
are area or perimeter, read from the sketch, so a clue does not rescue it. `03b`
rejects only a 0-clue profile task
(`Test03bZeroClueProfileTargetIsRejected`); a clue-bearing profile target still
reaches construction and can write a `TargetCadQueryProfile` definition.

**Observed.** The 0-clue test passes, but the projection and construction path
do not reject `TargetCadQueryProfile` when the definition carries a clue. The P0
gold record is rejected, yet the constructor would accept the same cell with a
clue.

**Verification.** A construction attempt for `TargetCadQueryProfile` +
`AnswerArea` with at least one clue is rejected as `no_cover` (or the cell is
not requested), a new test pins it, and the CadQuery profile cell stays a P0
gap until a shape-derived reading lands.

### UF-13 — A CadQuery selector result has no reference phrase

**Owner docs:**
[`reference-forms.md` §P1](../requirements/views/reference-forms.md#p1) and
[`03b` construction](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md).
**Status:** open.

The P1 matrix marks the CadQuery selector result reference phrase missing, and
`04` has no phrase for it. The verified record reads the CadQuery selector
result only as the task target, so its clue refers to the selected edge, not to
a CadQuery selector result. A task that reads one CadQuery selector result from
an earlier clue has no prompt form.

**Observed.** A relation or comparison reference whose category is
`cadquery_selector_result` renders no phrase.

**Verification.** `reference-forms.md` defines the phrase, `prompts.yaml` and
`04` implement it, and a record whose clue reads a CadQuery selector result set
renders.

### UF-12 — The production search never binds an intermediate state

**Owner docs:**
[`DS-REQ-08`](../requirements/decisions.md#ds-req-08--tasks-refer-to-the-final-solid-state-in-p0)
and
[`03b` construction](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md).
**Status:** open.

`TaskDefinition.state_scope` and `state_operation` now carry an intermediate
state, `graphView.withState` binds it, and the verified
`intermediate-state-volume-after-cut` oracle constructs through
`constructGiven`. No construction request names a state operation: the fill
scheduler and support table have no state-scope dimension, so the production
search still projects only the final state.

**Observed.** A release built by the scheduler has no intermediate-state task;
the cell is constructor evidence only.

**Verification.** A construction request that carries a state operation produces
an intermediate-state definition through the search path, and the release
contains one.

### UF-14 — The clue search does not enumerate aggregated references

**Owner docs:**
[`03b` construction](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md)
and [`task-structure.md` §2.2](../requirements/task-structure.md#22-task-clue).
**Status:** open.

`task-structure.md` makes `aggregated` a clue reduction form, and
`prompt-content.md` §4.2 gives the phrase “the largest of the faces from clue
1”. `03b` evaluates an aggregated reference a pinned chain names, and the P1
`face-adjacent-to-largest` oracle constructs through `constructGiven`. The
production search does not enumerate one: `relationSpecs` and `objectSets` build
only filtered references, so a `constructWitness` search cannot discover a chain
that reads an aggregated set.

**Observed.** `evaluateCheckFor`/`referenceSetFor` support `Aggregation`, and
`Test03bP1TaskConstructionOracleRecords` constructs the record, but no
`evaluatedClue` carries a fact whose reference is an earlier clue's aggregated
set.

**Verification.** A fixture whose target is identified only by an aggregated
reference gets a definition from the search path, and the support table records
`aggregated` as supported.

### UF-17 — The clue search never binds an earlier clue's set

**Owner docs:**
[`03b` construction](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md)
and [`task-structure.md` §2.2](../requirements/task-structure.md#22-task-clue).
**Status:** open.

`task-structure.md` lists `selected_in_earlier_clue` as a P0 clue reduction
form, and `references.go::referenceSetFor` resolves it when a typed chain names
it. The search does not propose one: `facts.go::relationSpecs` and
`facts.go::comparisonSpecs` build every reference from `graph.objectSets()`,
which is a graph-static filtered set, so no `evaluatedClue` carries a
`selected_in_earlier_clue` reference. The support table records the form as
unsupported at every step. `constructGiven` and the pinned oracle chains reach
it because they receive the typed chain, so the form has evaluator coverage but
no search coverage.

**Observed.** A release built by the search contains no
`selected_in_earlier_clue` clue at any step; a multi-clue task restates each
condition as a filtered reference. That is equivalent while the earlier set is
one filtered condition, and not equivalent once it is the intersection of
several clues.

**Verification.** A fixture whose target is identified only by a relation to
the set an earlier chain left gets a definition from the search path, and the
support table records `selected_in_earlier_clue` as supported.

### UF-18 — The shortcut-resistance failure row omits the verdict detail

**Owner docs:**
[`shortcut-resistance.md` §Rejection](../requirements/shortcut-resistance.md#rejection)
and
[`03b` construction](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#shortcut-resistance).
**Status:** open.

`shortcut-resistance.md` says a rejected definition's failure row records the
dependency operation count, the topology flag, and the reason. The failure
record's dedupe key is `(pipeline_stage, program_id, task_id, input_sha256,
reason_code)`, and every shortcut-resistance rejection of one program shares
that key while its count and reason differ, so `detail` cannot vary without
breaking the merge (`failure-record.md#dedupe-key`). `03b` therefore writes the
canonical detail `the definition failed shortcut_resistance`; the count,
topology flag, and reason are not persisted for a rejected definition.

**Observed.** Two plan revisions wrote `verdict=unknown count=0
topology=false reason=state_unresolved` and `verdict=fail count=2
topology=false reason=below_min_without_topology` under one failure id, and
`05` blocked the 2026-12-03 tail-mix dev run with `columns disagree`. The
canonical detail makes the merge well-defined; the row still omits the three
fields the requirement asks for.

**Verification.** A rejected definition's failure row carries the dependency
count, the topology flag, and the reason while repeated rejections still merge
into one row; or the requirement moves those fields to the ledger stop detail
and the validity record and drops them from the failure row.

### UF-16 — The step-capacity bound does not count an aggregated named-set read

**Owner docs:**
[`03b` construction](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md)
and [`task-structure.md` §2.2](../requirements/task-structure.md#22-task-clue).
**Status:** open.

An aggregated read of a named reference set contributes the reduction as one
more reference condition step than a direct read
(`factSpec.clueReferenceSteps`), and `03b` now emits it. The search's capacity
estimate, `steps.go::maxClueStepCapacity`, still counts only
`maxNamedSetClues` steps per reader, so `maximumTaskSteps` and
`minimumCluesForSteps` ignore the reduction.

**Observed.** The census's maximum step count is low by up to
`maxNamedSetDeclarations`, and a step count that two aggregated readers could
reach may be searched with a higher clue minimum.

**Verification.** The capacity counts the reduction for the set categories a
graph can supply, or the bound is documented as a deliberate under-estimate for
the tier it serves.

### UF-11 — A feature added-material volume answer is not resolvable

**Owner docs:**
[`DS-REQ-48`](../requirements/decisions.md#ds-req-48--a-feature-targets-volume-is-its-material-change-region)
and
[`task-structure.md` §2.1](../requirements/task-structure.md#21-task-target).
**Status:** open.

`DS-REQ-48` makes a feature's volume the volume of the region it adds or
removes. `03b` resolves only `removes_material`: `featureRegionVolume`,
`answerCandidates`, and the rank and aggregation orderings read the removed
region, so a feature that only adds material is not an answer candidate. The
verified P1 records are all removed-material tasks, and the question form
`dataset.question.feature_volume` says “remove”.

**Observed.** An added-material feature target plus `AnswerVolume` has no
projection and no prompt question.

**Verification.** A feature added-material volume record constructs, and the
question selects the added-material wording from the target's region sign.

### UF-9 — The material-volume sign sentence is not rendered or validated

**Owner docs:**
[`prompt-content.md` §1.1 and §6](../requirements/prompt-content.md#11-conventions-block),
[`prompt-templates.md`](prompt-templates.md#6-templates-and-selection),
the `04` step doc, and the `05` step doc.
**Status:** open.

`prompt-content.md` now requires a conventions-block sentence when the answer is
`Volume` over added or removed material: the volume is a positive magnitude, and
only a material change is signed. `prompts.yaml` has no `material_volume_sign`
template or `material_sign_note` placeholder, `04` never fills it, and `05`
never refuses a feature or region volume prompt that omits it. An LLM model can
therefore answer a removed-material volume with the operation's negative
material change.

**Observed.** The prompt example and dataset card state the convention, but the
rendered prompt and the release validator do not.

**Verification.** `prompts.yaml` gains the template and placeholder under a
schema-version bump; `04` fills `material_sign_note` for a `Volume` answer over
added or removed material and leaves it empty otherwise; `05` refuses a row that
omits the fixed sentence; a render test pins both the sentence and its absence
for a solid-state volume.

### UF-10 — A resumed run can keep a family in two splits

**Owning doc:** [`03a` allocation]
(pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md)
and [`05` validation](pipeline/05-validate-and-export-release.md); the rule is
`05`'s split isolation check in
`generator/internal/stages/05-validate-and-export-release/validate.go`
(`validateTable`).

**Doc sentence.** A family has exactly one split
([`05`](pipeline/05-validate-and-export-release.md)), and a plan revision keeps
a family that already has accepted tasks in its split
(`a-support-derivation.md#replanning-after-a-deficit`).

**Code.** `runAllocation` supplies `PreviousFamilyAssignment` only when
`override != nil && override.ParentPlanVersion > 0`
(`generator/internal/run/pipeline_stage_03a.go`). A resumed run that re-derives
the initial plan calls `allocationVersion()` with no override, so it writes
`allocate_task_quotas.PlanVersion` again with no pin; the larger program pool
can change an existing family's assignment, and `03b`'s committed definitions
keep the old split because the `03b` resume reads them as accepted.

**Observed (2026-12-02, a dev sample at steps 5–10).** After the pool grew from
100 to 111 programs and the run was resumed, `03b` held 245 definitions with 8
families in two splits; for example
`abc:00554275_58ada7d4df48ba0f834c7b41` had `split=train` definitions at steps
5–7 and `split=validation` definitions at steps 6–7, while every checked-in
`task-quota-plan-3..9.parquet` assigns that family `train`. `05` refused the
release with `split isolation: family ... is in both train and validation`. A
fresh run over the final 111-program pool passed `05` with 68 families and no
multi-split family, so the defect is in the resume path, not the assignment
rule.

**Verification.** Resume a run whose program pool grows between passes, finish
`05`, and confirm no family has two splits in the release and in
`family-split-registry.parquet`. The fix either pins the previous assignment on
any re-derivation that finds an existing plan or advances the plan version
instead of rewriting one.

### UF-21 — A feature's `uses` profiles include every ancestor's profile

**Owner docs:**
[`graph-completeness.md`](pipeline/extraction/graph-completeness.md) (`uses` is
one per profile the operation reads) and
[`graph-construction.md`](pipeline/extraction/graph-construction.md#program-and-provenance).
**Status:** open.

`02c`'s `operationChain` walks the receiver variable chain to the first
`Workplane` and records every CadQuery profile on the chain as a feature `uses`
CadQuery profile. The contract is the CadQuery profile the operation consumes:
the pending sketch that ends when the solid-producing operation consumes it. A
`cutThruAll` on a face of a block therefore uses both its own `rect(32, 6)` and
the block's `rect(87, 35)`, and a `hole` on that face uses the block's CadQuery
profile although it consumes only a point set. A provenance clue that names a
CadQuery profile kind then matches a feature that did not use a CadQuery profile
of its own.

**Observed.** In the 2026-12-04 P1 mixed run, the feature task on
`cadqaprog:2159330876400ef1173ca19b1bfcc7791b0f0a2e4c6cb31cb21a7001694b558e`
cited the rectangular CadQuery profile of the added block for a slot cut from
its own rectangle, and both remaining features matched that CadQuery profile.
The release label also cited a program line; that label is removed, but the
relation is still over-broad.

**Verification.** A feature has a `uses` relation only to the CadQuery
profile(s) its operation consumes; a second-level feature has no `uses` relation
to a first-level profile; and `feature-clipped-cutblind-provenance` and
`feature-clipped-circle-cadquery-profile-provenance` still construct.

### UF-22 — A solid-state target is marked at a point, not drawn as the solid

**Owner docs:**
[`dataset-browser.md#frontend`](devtools/dataset-browser.md#frontend), which
says a task opens "the final solid state with the target and clue-bound
entities in
distinct colours", and says only a target with no face, edge, or vertex geometry
on the final solid, such as a region target, is marked at its graph centroid.
**Status:** open; the owner deferred the patch on 2026-12-04.

`tools/manual-verification/task_bindings.py::build_highlights` calls
`bind_or_point(target_key, target_highlight)` for every target. A solid-state
target has a graph centroid but is not a face, edge, or vertex, so it takes the
point fallback and the whole solid stays neutral. On a multi-body compound the
`T` point sits in empty space between the bodies, and the scene does not show
which geometry the answer is read from. The screenshot in the 2026-12-04 review
of `cadqatask:1f59dd9777d104e6eb016bc769a0e8006ed6c13451347cf56baa3368a9dfd0d3`
shows the seven bodies neutral with the `T` marker between them.

**Verification.** A release task whose target category is `solid_state` draws
the whole final solid in `TARGET_COLOR`, including every body of a compound, and
keeps the `T` point marker only for a target with no solid geometry, such as a
region.
