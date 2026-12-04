# Task construction

**Parent:** [`README.md`](README.md).

**Status:** draft, 2026-11-20. This document defines the construction contract
and the search that satisfies it.

## Graph input boundary

`03b` reads the CAD graph and the `TaskQuotaPlan`. A `02c` part holds many
programs, so a pass decodes the part once, partitions its rows by
`program_id`, and builds every program's view from that decode (`TG-16`); a
program never re-reads its siblings' rows. One part decodes while the previous
part's programs construct, so a decode overlaps the construction it feeds; at
most two parts are resident, because a part's rows stay live until its programs
finish. The overlap changes no row: the merge sorts by `task_id`, and
`TestPipelineEndToEnd` compares the release bytes at `--jobs 2` with a serial
run. Every task target, clue reference,
answer value, and piece of answer evidence must resolve to a graph entity, a
graph relation, or a measurement. A task definition that needs a
missing graph element is rejected; it is not softened or filled with
program-text heuristics.

The graph observation that starts a chain is input. It is not a task reasoning
step. If a task clue states the observation, that clue is a step.

## Target binding

The task target is bound in one of two ways:

- directly, when the question names a task target category with exactly one
  instance in the program, such as the final solid state;
- by the ordered task clues, when the first clues narrow the possible answers to
  one target.

The binding must resolve to exactly one entity. A value answer binds the entity
the clue chain ends on; the answer-equivalent set may hold several entities that
share that answer value (`DS-REQ-15`), and the kept definition binds the first
witness in stable candidate order (`DS-REQ-35`). A scalar target is a
measurement instance, but no P0 task uses one. A task target and an answer
measurement are different: the target is the entity the task asks about; the
answer meaning says what is reported about it.

The candidate set is the entities of the target category in the bound state
scope. An edge or vertex candidate is never a pure seam artifact: `03b` derives
the seam from the graph's `has_edge` sources and `has_vertex` sources
(`graph-content.md` section 2.3), and a seam edge or a pure seam endpoint is not
a candidate, a reference member, or part of a narrowing count
([`task-structure.md` section 2.1](../../../../requirements/task-structure.md)).
A seam endpoint whose other incident edges leave the seam's face is a genuine
junction and stays a candidate. The filter is applied once, where the candidate
set is built, so a clue and an answer read the same set.

A closed edge is not a Position candidate. Its start and end are the same
parameterization point, so the kernel can place the closure anywhere or split
the closed curve into arcs there; a Position answer reads one edge's length
centroid, which then moves with the split (`DS-REQ-56`). `03b` filters an edge
whose graph `is_closed` attribute is true out of the Position answer candidate
set, so an aggregation over a centroid coordinate cannot select one. The filter
is on the Position cell only: a closed edge stays a Length, Identity, Rank, and
reference candidate, and the graph keeps it.

A CadQuery profile target is not constructed in P0 or P1 until a shape-derived
reading lands (`DS-REQ-49`). Its only answer meaning is its area: a 2D sketch
property read from the program text, so the task is a program-construction
shortcut and a clue does not rescue it. The rejection reason is `no_cover`, and
its detail says the CadQuery profile target needs a shape-derived reading.

A 0-clue CAD feature-added region target is not constructed: the direct binding
selects the first primitive's added material, and its center of mass or volume
is readable from the program text, so the task is a construction-only shortcut.
The rejection reason is `no_cover`, and its detail says the region target needs
a clue. A CAD feature-removed region is not rejected by the 0-clue rule: it is
the material an operation removes, not the first primitive. It still has to pass
shortcut resistance; the 0-clue removed-material volume oracle
(`box-with-hole-region-volume`) was rejected on 2026-12-02 because its volume is
computable from the program text, so a shape-derived removed-material region
task is still a P0 gap. A clue-bearing region task is not affected by the 0-clue
rule, but a clue alone does not make a literal volume shape-derived; the
gold-task review rejects it if the answer is still a closed form of the program
arguments
([`shortcut-resistance.md`](../../../../requirements/shortcut-resistance.md#gold-task-review)).

A CadQuery workplane target is a face-derived CadQuery workplane. The candidate
set is the face-derived CadQuery workplanes in the state scope, one per
candidate face; the usual face clues identify the face it is derived from, and
the CadQuery workplane frame is measured from the built face
(`workplane_kind = face`). The frame is a face proxy, with the measured CadQuery
workplane origin, the measured local x axis, and the face normal. A named or
custom CadQuery workplane whose frame the program states is not a candidate, and
neither is a face-derived CadQuery workplane whose `origin` or `offset` argument
moves the frame (`DS-REQ-49`).

## Task clue predicate schema

A task clue is one typed predicate. It is not a sentence template.

Every `TaskClue` has:

| Field | Meaning |
|---|---|
| `clue_id` | Stable within the task definition. |
| `order` | Position in the task solution sequence. |
| `clue_type` | Property, relation, comparison, aggregation, or provenance. |
| `subject` | Binding reference the clue constrains. |
| `check` | One typed check variant. |
| `result` | Before/after possible-answer counts, bound entities, and answer evidence. |

A `BindingRef` is one of:

- the task target;
- a result of an earlier task clue;
- a filtered set of graph entities;
- a declared named reference set, by label;
- a literal value.

When a clue has a reference binding other than the task target, the binding
carries `clue_reduction_form` (`DS-REQ-04`):

| Clue reduction form | Reference | Example |
|---|---|---|
| `filtered` | the entities of a category that satisfy conditions | "adjacent to a cylindrical face" |
| `selected_in_earlier_clue` | the set an earlier task clue left | "adjacent to the faces from clue 1" |
| `named_reference_set` | the set a declared named reference set holds after its clues | "adjacent to face R1" |
| `aggregated` | a set reduced to one entity by an extreme or rank | "adjacent to the largest of the faces from clue 1" |
| `cross_state` | the before/after solid state pair | P2 only |

A reference is a set, read existentially (`DS-REQ-29`).

### Named reference sets (P1)

A multi-step reference task declares one or more named reference sets on
`TaskDefinition.ReferenceSets`, before the clue sequence:

| Field | Meaning |
|---|---|
| `label` | `R1`, `R2`, ... in declaration order. |
| `category` | The target category the set holds: face, edge, vertex, and so on. |
| `state_scope` | The bound solid state. |
| `declaration` | The one defining condition, a `BindingRef` with `value_kind = "filtered"` and exactly one predicate. |
| `declared_count` | The set's member count after the declaration condition and before any set clue; `04` takes the declaration's determiner from it, because it has no graph. |
| `clue_ids` | The set clues in order, derived from `task_clues` where the subject is `reference_set` for this label. |

A set clue is a `TaskClue` whose `subject` is a `BindingRef` with
`value_kind = "reference_set"`, `reference_set_label = <label>`, and
`clue_reduction_form = "named_reference_set"`. Its `check` is one condition. Its
`result.before_count` and `result.after_count` count the set members, and
`result.bound_entities` is the set after the clue. A set clue does not narrow
the target candidate set.

A target clue that reads a named set carries a `BindingRef` with
`value_kind = "reference_set"` and `reference_set_label = <label>` in its
`check.reference`; its reduction form is `named_reference_set`. The set is read
existentially, like any reference.

A pair answer that reads a named set records `reference_set_label` rather than
`reference_clue_id`, because the set is not one clue's result.
`reference_clue_id` stays the field for a clue-bound set
(`selected_in_earlier_clue`).

The declaration condition and each set clue are the set's conditions. The
step-count function counts them under
[`condition-count-step-measure.md`](../../../../../../plans/dec/01/condition-count-step-measure.md):
a set with `c` conditions contributes `c` reference steps. An aggregated read
adds the reduction as one more reference condition step, because the phrase
states a condition the set's own clues did not. The set is read, not traversed:
no field derives a second set from it.

The pass enumerates at most two declarations (`R1`, `R2`) from the graph's
filtered sets, each narrowed by one or two set clues. A declaration set must
leave at least two members and must not name every candidate of its category,
and a set clue must strictly shrink the set. The implemented readers are a face
`adjacent_to` relation, an edge `has_edge` relation, a comparison against a
measurement every set member carries, and a face measured angle; a set clue is
emitted only when removing it changes the reader's extension, so a shrink that
does not change what the task reads is not a set clue. One target clue reads a
set; the constructor does not bind two readers to the same label.

A reader may reduce the set before reading it, so the clue's reference is
`aggregated`: "the target face is adjacent to the second largest of the faces
in R1". The reduction orders the set by its category's size scalar — a face set
by area, an edge set by length — because the reference phrase states the
direction and the ordinal but not the measurement
([`task-structure.md`](../../../../requirements/task-structure.md) §2.2). The
constructor emits the aggregated relation and, when the target and set
categories match, the aggregated comparison of that size scalar; a vertex set
has no size scalar and gets no aggregated read (Q12 in the same section). The
reduced member is not the whole set, so a comparison against it is not the
existential comparison the direct reader states.

The declaration count, the set-clue cap, and the reader vocabulary are part of
`constructor_version`. A set declaration and its set clues are not filtered
against the answer value
([`DS-ADR-29`](../../../decisions.md#ds-adr-29--answer-freedom-is-advisory-and-the-constructor-owns-derivable-leaks)):
a set condition constrains the set's members, not the target, so it cannot
derive the answer, and the release answer scan is advisory. The target-clue
filter and the pair-chain check remain, because those are the clues that can
state the answer. A pair answer that reads a named set records
`reference_set_label`; the constructor currently produces the clue read, not
that answer form.

The binding records the expression, not its members: the entity category, the
one condition the reference phrase names, the reduction form, and the
aggregation or state scope that form needs. The resolved set is evaluation
state, carried in the clue result as evidence, so a definition's identity does
not depend on which entities a graph happened to contain.

A **pair answer** (`Distance`, or an `Angle` between two entities) is
constructed by the search, not only by a pinned oracle chain. The search first
finds a chain over the target's non-pair projection; each clue that binds a
reference is a candidate answer reference. The chain is then re-projected
against that set, and the pair projection decides cover and necessity. A chain
whose pair answers do not cover the witness, whose clues are not necessary under
the pair answers, or whose clue text states the pair value is rejected. The
accepted definition records the reference clue in `reference_clue_id`, and its
answer evidence names the target, the nearest member, and the measurement row
or derived rule (`b-answer-semantics.md`). A face–axis `Angle` is not a pair:
the question names the axis, and the ordinary search projection resolves it.

`Count` reads the entity count the target carries: `face_count` on a solid
state, `edge_count` on a face, and `selected_count` on a CadQuery selector
result. The question renders the counted entity from the evidence rule, so a
face count asks for its edges rather than its faces.

A clue with no reference has no clue reduction form. A property clue that refers
to another entity is two clues and is split into two list items.

Which clue type and reduction form combinations can exist is
[`task-structure.md` section 2.2](../../../../requirements/task-structure.md);
the constructor never emits one of them. The support table observes which forms
it did produce, so a combination that cannot exist simply has no supported
value.

The typed check variants are:

| Clue type | Check fields |
|---|---|
| Property | `measurement`, `comparator`, `threshold` or `range`; or `feature`, `value` for a categorical feature (face surface kind, position). A direction is the derived `angle` predicate against a program axis. |
| Relation | `relation_type`, `direction` (`object_to_subject` or `subject_to_object`), `object`; or the derived `angle` predicate, `comparator`, `threshold`, `object`. |
| Comparison | `measurement`, `comparator`, `reference`. |
| Aggregation | `scope`, `aggregation_kind`, `measurement`, `rank` or extreme. |
| Provenance | a typed operation expression (`method`) or CadQuery profile expression (`profile_kind`). It never stores an operation or CadQuery profile graph ID, an operation order, or a program line. |

Every task clue records `before_count` and `after_count`, and the definition is
rejected when `after` is not smaller than `before` (`clue_narrows`).
[`task-structure.md` section 2.2](../../../../requirements/task-structure.md)
defines when a condition is a clue at all.

The definition also records `clue_reduction_form_profile`, the ordered
`(clue_type, clue_reduction_form)` pair for every clue. It is derived from
`task_clues` at construction and never authored separately. `05` validate and
export release checks that its clue types match `clue_types` and uses the forms
for clue reduction form coverage.

A comparison compares the target with a **filtered** reference set or a
**named reference set**. It does not compare with the set an earlier clue left:
that set is the target's own surviving candidate set, so the existential
reading says only that the target is not the maximum (or, for `gt`, not the
minimum), which is the P1 aggregation predicate. `selected_in_earlier_clue` is
read by a relation, and `adjacent_to` is the P0 case. The comparison is read
existentially unless it says "every remaining entity".

## Clue capability

A clue kind is admissible only when one graph case proves it can narrow a set:

| Case | Witness the test must find |
|---|---|
| Set-narrowing: property measurement, property categorical feature, relation, comparison, provenance | a graph where the clue leaves at least two candidates; in a task it may leave two or more when non-final, or one when final |
| Computed selection: rank, extreme | a graph where the input set has at least two candidates and the selection leaves one |
| Global identity name | no witness: the result does not depend on the candidate set, so the clue is inadmissible |

A pre-registered unique name is not a clue. Direct target binding by a category
with one instance (the final solid state, a lone operation) is allowed, but it
is sparse and it is not a clue.

Position is set-valued: a face records every bounding-box extreme plane it lies
in, and several faces may lie in the same extreme plane. A position clue
therefore leaves the faces that lie in that extreme plane, however many there
are.

`test_03b_clue_capability` is the parametric test; it lands with the
constructor.

## Validity

A task definition is valid only when every rule in this table holds. The check
name is stable: it is the name the validity record carries. A rule marked P1 is
evaluated only in a P1 run; a P0 run records no entry for it.

| Check | Rule |
|---|---|
| `clue_satisfied` | Every task clue is satisfied by the bound entities; a set clue is satisfied by its named set. |
| `clue_narrows` | Every target clue narrows the possible answers; every set clue strictly shrinks its set. |
| `clue_necessary` | Removing any task clue leaves at least two distinct answers, or changes the answer (`DS-REQ-34`, `TG-1`); a set clue is necessary only when the answer changes. |
| `predicate_margin` | Every predicate a task uses is decided by at least the clear-case margin ([Clear-case margin](#clear-case-margin)). |
| `answer_equivalence` | Every candidate in the answer-equivalent set produces the same answer under `same_answer`; an identity answer requires a singleton set (`DS-REQ-15`). |
| `scalar_target_agrees` | For a scalar target, every remaining instance has the same value. |
| `single_gold_answer` | The answer step produces exactly one gold answer. |
| `target_binding_unambiguous` | The target binding resolves to exactly one entity or measurement instance. |
| `family_and_split_present` | The program family and split are present. |
| `split_matches_assignment` | The split matches the family assignment from `03a`. |
| `answer_evidence_present` | The answer has answer evidence. |
| `choice_pool_valid` | For multiple choice, the choice pool passes every P0 row of the [multiple-choice check list](b-answer-semantics.md#multiple-choice-choices). |
| `near_miss_valid` | For P2 multiple choice, every near-miss fails a task clue or the answer step, and its `error_mode` is recorded. |
| `definition_unique` | The task definition is unique under canonical identity. |
| `geometry_required_recorded` | `geometry_required` is computed as [Geometry requirement](#geometry-requirement) defines, and the stored value equals the computed value. |
| `shortcut_resistance` | P1: the answer dependency chain is evaluated as [Shortcut resistance](#shortcut-resistance) defines; a shape-required definition with `fail` or `unknown` is invalid. |

The capability table above is a vocabulary-level test, not a per-definition
validity check; the per-definition rule remains `clue_narrows`.

An invalid definition is recorded as a failure naming the failed check and is
not passed to `04`. A task with an ambiguous target, an answer-equivalent set
that disagrees under `same_answer`, or an unverifiable answer is invalid.

### Validity record

`validity_record` is typed, not prose:

| Field | Meaning |
|---|---|
| `checks` | One entry per validity rule in the table above: the check name, the outcome, and a detail string. |
| `answer_equivalent_size` | The number of entries in `answer_equivalent_set`. |
| `same_answer_holds` | Whether every entry's answer equals the answer value. |

An accepted definition carries every check name except
`geometry_required_recorded`, each with outcome `pass`. A missing check is a
defect: it means the constructor did not run the rule.
`geometry_required_recorded` is a rule but not a `checks` entry, because
`geometry_required` is its own field and `04` copies it to the release row.
A P0 run also omits the P1 `shortcut_resistance` check; a P1 run carries it as a
normal check, with the dependency operation count, the topology flag, and the
reason in its detail.

### Clear-case margin

`predicate_margin` is decided per predicate, not per program. A zero-tolerance
predicate has two margins from the tolerance, and a value between them is
undecided. A threshold that selects among candidate values uses the
significance margin instead, because it separates measured values rather than
testing one against zero:

```text
tolerance         = geometric_tolerance × d
kernel margin     = 100 × geometric_tolerance × d
threshold margin  = 1e-2 relative
```

`geometric_tolerance` is the policy entry for the operand's unit
([`graph-persistence.md`](../../extraction/graph-persistence.md)), so an
override recorded on the relation or measurement moves both kernel margins. `d`
is the size of the entity the predicate is about, read from the graph, not from
a kernel call: the solid state's diagonal for every predicate it scales; the
smaller endpoint's solid state diagonal for a pair. A face, edge, region, or
vertex has no box of its own (`DS-ADR-24`). A point has no size of its own,
which is why the state supplies the scale.

- **Zero-tolerance predicate.** `coplanar_with`, `coaxial_with`, a parallel or
  perpendicular relation, and a `distance` compared with zero are true when the
  operand is within `tolerance` of zero and false when it is at least the kernel
  margin from zero. Kernel noise on an exactly degenerate pair stays inside
  `tolerance`, so an exactly parallel pair and an exact contact remain usable.
- **Threshold predicate.** A comparison against a stated value is decided when
  the threshold is at least `1e-2` relative (1%) from every candidate value it
  separates, as the threshold rule in
  [`prompt-content.md`](../../../../requirements/prompt-content.md) requires.
  The significance margin replaces the kernel margin here, because a stated
  value separates two measured values rather than a measurement from zero
  (`DS-REQ-53`). The margin costs supply - `1e-2` measured 1,135 fewer tasks
  than `1e-3` on run0006 (`2026-11-29`) - and the owner accepted that cost as
  the price of a difference a reader can see.
- **Membership.** The probe carries the margin it was tested against, and a
  probe that would have been undecided was dropped at `02b`; the constructor
  reads the recorded margin and does not re-derive it. A probe keeps the kernel
  margin, because it is decided by the distance between the point and the shape,
  not by a stated value.

An undecided predicate fails `predicate_margin`, and the definition goes to the
failure record with that reason and disposition `by_design`. The constructor
does not widen the tolerance to keep the task.

The margin is a definition rule, so the graph keeps the relation or measurement
it was read from with its tolerance on the row; `02c` does not filter by it. An
absence caused by the pair-emission bound is a different fact and is not
reported as `predicate_margin`.

### Failure reasons

`03b` owns the closed reason set the failure record uses. Each reason names the
`FailureDisposition` it carries:

| Reason | Disposition | Meaning |
|---|---|---|
| A check name from the table above. | `by_design` | The definition failed that rule. A duplicate is `definition_unique`. |
| `no_cover` | `by_design` | The cover search found no chain at the target task reasoning step count. |
| `answer_reference_missing` | `by_design` | A pair answer has no `reference_clue_id`, or the named clue bound no reference set. |
| `provenance_expression_missing` | `by_design` | A provenance clue names no typed operation or CadQuery profile expression, or the expression matches no program element. |
| `unsupported_clue_combination` | `by_design` | A pinned clue chain uses a combination the census does not support, such as a comparison against the set an earlier clue left. |
| `choice_set_shortcut` | `by_design` | A multiple-choice task's option text answers its last (discriminating) clue by itself, so the task is a [choice-set shortcut](b-answer-semantics.md#choice-set-shortcut). |
| `prompt_ambiguous` | `by_design` | Two definitions share a prompt identity but disagree on the gold answer. |
| `internal` | `extractor_gap` | The constructor raised an unexpected exception or panic. |

A definition that fails a declared validity rule is a legitimate rejection: the
contract intends it. An `internal` failure is a constructor defect, not a
property of the program or the definition.

A state without a surviving probe is not a failure row. No definition was
attempted, so the state is a `probe_deficit` in the target ledger instead.

## Task reasoning step accounting

`task_reasoning_step_count` is:

```text
task_clue_step_count + answerStepCount
```

where `task_clue_step_count` is the number of task clue steps plus the number of
reference condition steps, and `answerStepCount` is 1 unless the answer meaning
is `identity`. A clue's own condition is one clue step. An inline reference
states one condition and adds one reference condition step to the clue that
names it. A reference to an earlier clue's set adds none, because that clue
counted the condition. A named reference set adds one step for its declaration
condition and one for each set clue; its read adds none. In the P0 vocabulary
every reference is inline, so each clue with a reference contributes two steps
and each clue without one contributes one.

The lowest step count is 1. There are no 0-step tasks. The graph observation is
not counted; the number of prompt sentences is not counted.

Example:

```text
observation -> clue A -> clue B -> clue C
```

- If `C` is the target identity and no clue names a reference: 3 steps.
- If the task asks for a measurement of `C`: 4 steps.
- If `B` and `C` each name a filtered reference: 5 steps for the identity
  answer and 6 for the measurement.

A clue that can be removed without losing answer uniqueness is redundant, so the
achievable step count is the number of necessary clues plus their reference
condition steps plus the answer step. A quota target above that count is a
deficit, not a reason to keep a redundant clue.

The search enforces the distinct-answer bound of
[`task-structure.md` section 2.2](../../../../requirements/task-structure.md#22-task-clue)
before it runs: a chain longer than `m - 1` clues over `m` distinct answers is
`no_cover`, and the census never assigns such a step count to the program in the
first place. A reference condition does not consume a wrong answer, so it adds a
step without raising the clue bound; over `m` distinct answers the longest chain
is `m - 1` clues, and in P0 at most `2(m - 1)` clue and reference condition
steps. `task_reasoning_step_count` is at most 10; a value answer has at most 9
non-answer steps, an identity answer at most 10.

## Geometry requirement

`geometry_required` is true when at least one task reasoning step depends on the
built shape: a task clue step or the task answer step reads a property of the
built shape rather than a value the program states. The constructor computes it
from the solution sequence; it is not authored.

- An answer step depends on the built shape for every answer meaning except
  `Identity`. An identity answer is the entity the answer-equivalent set shares,
  so it reads no built shape of its own.
- A `CadQuery workplane state` answer reads the built shape when the CadQuery
  workplane is derived from a face: the frame is measured from the built face,
  and the face clues identify the face. The program-stated frame form does not
  read the built shape and is rejected as a construction-only shortcut
  (`DS-REQ-49`), so the constructor uses the face-derived form only. A
  face-derived CadQuery workplane still carries the dependency chain of the face
  it is derived from in `shortcut_resistance`; a single-primitive face is a
  one-operation task and fails the P1 floor.
- A clue step depends on the built shape for every clue type except
  `provenance`. A provenance clue names an operation or CadQuery profile in
  the program.

A 1-step task with no task clue has only its answer step, so it is true when
that step reads the built shape. The box-volume and box-membership records are
the examples: the volume and the point probe are properties of the built solid.
A task whose only clues are provenance and whose answer is an identity is false,
and counts against R-4.

`geometry_required_recorded` passes when the stored flag equals the computed
flag. Because it is derived from `task_clues`, `answer_meaning`, and
`answer_evidence`, `geometry_required` is not a separate input to
`definition_sha256`.

## Shortcut resistance

R-5 is P1 (`TG-12`). The `shortcut_resistance` validity rule calls the
standalone `evaluateShortcutResistance` function over the definition's answer
evidence and the `CadGraph`. The requirement, the answer dependency chain, the
topology class, the verdicts, and the policy are in
[`shortcut-resistance.md`](../../../../requirements/shortcut-resistance.md).

The function returns the dependency operation count, the topology flag, the
verdict, and a short reason. It does not execute CadQuery, does not interpret
the program AST, and does not store the chain. It lives in the `03b` package as
`shortcut_resistance.go`; it moves to a shared package only when a second
consumer appears.

The chain is the state chain of the subject's containing solid state: the
operation that produced it and every earlier solid state producing operation
in the state sequence. A face, edge, vertex, region, feature, operation, or
CadQuery selector result resolves to its recorded `StateID` or to the state its
producing operation created. P0 and P1 use independent topology per solid state
and no cross-state identity, so the state-sequence prefix is the conservative
floor; an entity in an earlier state is a different entity, not a fingerprint
change to link. The subject's containing state is not necessarily the final
state: an intermediate solid-state subject stops the chain at its own state.

The validity detail is the stable string
`verdict=<verdict> count=<n> topology=<true|false> reason=<code>`. The reason is
a short code (`operation_floor`, `topology_dependency`,
`below_min_without_topology`, `geometry_not_required`, `subject_unresolved`,
`state_unresolved`, `operation_unresolved`, or `closure_cap`), never a sentence
or a source variable.

The pass carries the run's `implementation_scope` as `Input.ImplementationScope`
and `constructionPass.scope`. A P0 run does not evaluate the rule and records no
entry; an empty scope is a P0 caller. A P1 or P2 run evaluates it:

- `not_applicable` when `geometry_required` is false;
- `pass` when the chain has at least `dependency_operation_min` operations or a
  topology dependency;
- `fail` when the chain is below `dependency_operation_min` and has no topology
  dependency;
- `unknown` when the subject or chain cannot be resolved, or the chain exceeds
  `max_dependency_operations`.

`fail` and `unknown` reject the definition. The failure row names
`shortcut_resistance` and carries the count, the topology flag, and the reason.
The definition is not passed to `04`. The P1 release report counts the
rejections; the accepted set is all-pass by construction.

## Per-request construction budget

The fill scheduler owns the effort ceiling (`TG-20`). The pass owns a
per-program ceiling per plan revision and allocates it across the program's
requests by rank; each request carries `attempt_budget` and `search_budget` as
its floor and expansion cap. The run carries `fill.max_total_attempts` and
`fill.max_total_expansions` and persists the spend across re-entries. The plan
carries no family-and-step budget.
Within a program, the cell's count is spread over the meanings the program can
construct: every supported meaning gets one unit first, and the remainder
follows the unreserved meaning deficit
([`d-fill-scheduler.md#meaning-allocation`](d-fill-scheduler.md#meaning-allocation)).

On resume, reconcile the target ledger's accepted counts from the committed
`TaskDefinition` parts, then construct only the remaining target count. A
`task_id` already present in the parts or the failure partition is skipped when
its `definition_sha256` agrees; a changed hash means an upstream content input
moved, and the later revision supersedes the row. A later revision appends a new
shard part instead of rewriting an accepted one, and the plan version is not
part of the row identity
([`DS-ADR-07`](../../../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list)).
Accepted definitions are not regenerated or revalidated while the input versions
are unchanged.

A program pass runs every construction request assigned to that program under
the program ceiling, not one independent request budget per request. Passes are
parallel across programs; decoded `02c` parts stay live within a memory budget
and construct concurrently, and the `--jobs` permits are global across them
(`TG-16`, `TG-38`). Extra accepted
definitions are candidate-pool rows; `03d` selects the release, so they are not
release rows yet. Track accepted and rejected counts per quota target and step
count, and record the per-program accepted count in the capability profile
table; the target ledger does not repeat the per-program counts. A high
rejection rate is a constructor or validity signal;
it is not automatically a reason to expand the program pool.

An underfilled quota target is a deficit for `03c` after the fill rounds, not a
reason to loop inside a single request. The stop detail names the reason
(`d-fill-scheduler.md#budgets-and-stop-details`).

## Relationship to task reasoning step support

The **task reasoning step support table** is a separate derived QA baseline.
It is computed from the rules in this document and is not an input to `03b`.
It is used to check release coverage and to define the balance denominator in
[`../../../task-step-support.md`](../../../task-step-support.md).

## Deficits

A quota target that cannot be filled is recorded in the target ledger. `03c`
decides whether to sample more from existing graphs, use unused or reserve
programs, request supplemental `01b` selection, or accept the miss.

`03b` records the class when it knows it: `probe_deficit` when the bound state
has no surviving point probe, and `construction_deficit` when the request is
underfilled with a stop detail (`attempt_gate`, `search_budget`,
`answer_candidates_exhausted`, `no_cover`, or `rejected_<check>`). Deficits that
`03a` reports carry an allocation detail instead, and `03c` classifies them.

## Construction algorithm

The search below finds a definition that satisfies the contract above.

### Purpose

Given one CAD graph and one quota target, find task definitions that satisfy the
validity contract in
[`README.md`](README.md).
Construction is a local search over one graph. It never enumerates the task
space.

### Input

- one `CadGraph` from `02c`;
- one quota target from the `TaskQuotaPlan`, with its task reasoning step count,
  target category, clue type, clue reduction form, answer meaning, and answer
  format;
- the program capability census from
  [`program-capability-census.md`](../algorithm/program-capability-census.md).

### Pass structure

One pass projects the candidate rows once (`TG-11`): a stable row order, the
candidate's canonical answer text, the fact bitsets, and, for each answer
meaning in the plan, the canonical answer and its `same_answer` group. The
witness loop and the cover search read masks over the same rows: a fact applies
as an intersection, the wrong-answer set is the rows outside the witness's
answer group, `clue_narrows` is a count comparison, and answer uniqueness and
necessity are group counts over the surviving mask. `answer(candidate)` is
projected once per pass; it is never recomputed inside the witness or cover
loop, except for a rank answer. A rank is the target's position in the
penultimate answer candidate set, so the answer step resolves the rank and its
evidence from the chain's penultimate mask after the chain is chosen. The
projection still supplies the candidate rows and the search's answer groups;
only the rank value and its evidence are chain-dependent. The cover search's
`clue_necessary` rule follows the same distinction: on a P1 or P2 run it
evaluates a rank answer on the reduced chain's penultimate set, so a clue that
defines the ranked set is necessary even when the last clue alone still
identifies the target. A P0 support derivation keeps the per-entity answer text,
so its support table does not move with the P1 rank vocabulary. The cost is
linear in candidates per answer meaning, and the [Cost budget](#cost-budget) is
unchanged.

### Step 1 — possible-answer set

```text
possible_answers = all entities of the target category in the state scope
```

The state scope is `final` in P0 (`DS-REQ-08`). The set is not curated: it is
whatever the graph holds for that category and state. Breadth is a property of
the graph, not a construction choice.

The graph does not store a body entity. `03b` derives whether the bound state is
a multi-body compound from the face `adjacent_to` graph: a solid's face
adjacency graph is connected, so a state whose faces split into more than one
connected component holds more than one body. The definition records the result
as `target_state_multi_body`; the derivation adds no task clue step and changes
no candidate set. `04` renders the multi-body convention from that field
(`prompt-content.md` section 1.1).

A scalar target is deferred; no P0 task uses one. The rest of the search is
unchanged: facts constrain the candidate entity, and `same_answer` compares
answers.

### Step 2 — facts and extensions

For one candidate, ask the graph what is true of it:

```text
facts = true_facts(graph, candidate)
```

Each fact carries the set of candidates it selects, its **extension**. A fact
exists only when the graph asserts it and its measurement is present for the
candidates it selects, so an unsupported predicate is never attempted. A
candidate without the measurement is simply not selected by a fact on it; one
absent reading does not remove the measurement from the cell.

```text
fact: "adjacent to the cylindrical face"
extension: {top circular edge, bottom circular edge}
```

Facts are the only origin of clues. A clue sentence is rendered from a fact; it
is never generated first and checked afterwards.

#### Fact vocabulary

The vocabulary is closed per `constructor_version`, so a construction request
has one closed set of facts to draw from. It is enumerated from the graph, not
from a task: a fact exists only when the graph asserts it and its measurement is
present. `P0-W4a` implements
the four base kinds; `P0-W4b` adds comparison, measured-angle relation,
provenance, direction property, face-direction reference, measured-value
reference, and earlier-clue reference. The extended vocabulary is
[`TG-14`](../decisions.md#tg-14--the-p0-w4b-fact-vocabulary-is-the-closed-base-plus-seven-additions).
Aggregation stays P1 and is not a fact kind.

| Fact kind | Clue type | Predicate | Reference condition | Threshold rule | Template |
|---|---|---|---|---|---|
| Categorical feature | property | `face_surface_kind == value` or `position ∋ extreme`; only a value with a `prompts.yaml` label is a fact | none | exact label equality | `dataset.clue.property.face_surface_kind`, `dataset.clue.property.position` |
| Measurement threshold | property | `measurement < t` or `measurement > t` | none | midpoint of two adjacent distinct values, at least the clear-case margin from each | `dataset.clue.property.threshold` |
| Measurement range | property | `a <= measurement <= b` | none | the witness's two neighbours; every edge at least the clear-case margin | `dataset.clue.property.range` |
| Direction | property | `angle(outward_normal, axis) < t` or `> t` | none | midpoint of adjacent distinct angles, at least the clear-case margin from each | `dataset.clue.property.direction` |
| Named relation | relation | `relation_type` from the candidate to a filtered reference set, or from it to the candidate, in a direction the P0 clue phrase reads | one filtered-reference condition; P0 uses face surface kind and face position, `P0-W4b` adds direction, measured value, and earlier clue | exact relation truth | `dataset.clue.relation` |
| Measured-angle relation | relation | `angle(candidate, reference_member) < t` or `> t` | a reference set from a filtered, earlier-clue, or aggregated reference | midpoint of adjacent distinct angles, at least the clear-case margin from each | `dataset.clue.relation.angle` |
| Comparison | comparison | `measurement(candidate) comparator measurement(reference_member)` | a reference set from a filtered, earlier-clue, or aggregated reference, including the material a CadQuery operation adds or removes (`DS-REQ-47`) | the two measured values must differ by at least the clear-case margin; the reference value is not a cut | `dataset.clue.comparison` |
| Provenance | provenance | the candidate was created by the typed operation or CadQuery profile expression | none | exact expression equality | `dataset.clue.provenance.operation`, `dataset.clue.provenance.profile` |

**A fact names only a labelled value.** A categorical feature, a filtered
reference set, and a provenance expression name only a value that has a label
in `prompts.yaml`. The graph's catch-all members (`face_surface_kind = other`,
`profile_kind = other`) have no adjective, so `03b` builds no clue and no
reference set for them: `04` would reject the row at render time
([`prompt-templates.md`](../../../prompt-templates.md#5-label-tables) §5).
The rule is one predicate per catch-all in the graph contracts,
`iocontracts::LabeledFaceSurfaceKind` and
`iocontracts::LabeledCadQueryProfileKind`, and both fact paths consult it, so a
clue and a choice cannot disagree about which kinds are nameable.

A **reference set** is one entity category plus at most one condition
(`DS-REQ-31`). A named reference set is the multi-condition form: its
declaration states the first condition and each set clue states another. The
condition mechanisms are:

| Condition | Reference phrase | P0 |
|---|---|---|
| Face surface kind | a face of one face surface kind | `P0-W4a` |
| Face position | a face touching one bounding-box extreme | `P0-W4a` |
| Face direction | a face facing an axis, or whose outward normal is a stated angle from it | `P0-W4b` |
| Measured value | a face, edge, or region whose stated measurement compares to a stated value or range | `P0-W4b` |
| Region sign | the material a CadQuery operation adds, or the material it removes (`DS-REQ-47`) | `P0-W4b` |
| Earlier clue | the set an earlier clue left (`selected_in_earlier_clue`) | `P0-W4b` |
| Named reference set | the declared set by label (`named_reference_set`) | `P1-W7` |

A region reference is a set of eligible regions of one sign. A region is
eligible only when its operation's after state is the final solid state or an
ancestor of it; a tool body that no final state contains is not a candidate. The
graph records the eligibility as the region attribute `in_final_chain`
(`graph-persistence.md`), and `03b` filters the region candidates by it. A
region target is an eligible region; its target binding records the region sign,
so `04` can render **the target added material** or
**the target removed material** without the graph noun. A region target with no
sign is a construction defect, not a prompt that falls back to "region".

A relation fact is emitted only for a relation whose phrase is in `prompts.yaml`
and only in the direction that phrase reads: `adjacent_to` between faces, and
`has_edge` with the target edge on the contained side. `adjacent_to` is
symmetric: the stored row's orientation is an artifact of the topology emission,
so one direction is emitted and evaluation reads both the forward and reverse
indexes. A provenance fact names an operation or CadQuery capability profile by
its typed expression, never by a graph entity ID (`MC-99`); a later reference
form that names an operation carries the same expression, not an ID.

A **threshold** sits between two adjacent distinct candidate values of the
measurement (`DS-REQ-31`), at their canonical midpoint. Each of the `n - 1` cuts
between `n` distinct values supplies an `lt` and a `gt` predicate; for one
witness exactly one side of each cut is true of it, so a measurement supplies at
most `n - 1` one-sided facts. A threshold closer than the clear-case margin to
either adjacent value is not a fact: the predicate would be undecided
(`predicate_margin`), so the constructor never emits it. The two-sided range
between the candidate's two neighbours is a fact when both neighbours exist.

The **measured-reference** condition applies the same cut rule to the reference
pool: the cuts are the canonical midpoints between adjacent distinct values of
the candidate measurement plus the reference pool, and a cut closer than the
clear-case margin to any value is not emitted. A comparison fact has no cut of
its own: the two measured values must differ by at least the clear-case margin,
or the predicate is undecided. An **angle** fact uses the same midpoint rule
over the distinct angles the candidates make with the reference or the axis; an
angle closer than the clear-case margin to the threshold is not emitted.

A fact is kept only when it is true of the witness, its extension contains the
candidate, and its extension is a proper, non-empty subset of the
possible-answer set. A fact that selects every candidate narrows nothing and is
not a fact. A fact whose template ID is not in `prompts.yaml` is not a fact: the
vocabulary is renderable by construction, and a missing template is a
render-time contract defect rather than a clue with no wording.

Facts are ordered by extension size ascending, then by the stable hash of the
typed check, so `max_construction_facts` drops the least discriminating facts
first and the truncation is deterministic. The vocabulary, the condition
mechanisms, the threshold rules, and the order are part of
`constructor_version`.

The `P0-W4a` vocabulary is the first four kinds for the target categories
`solid_state`, `face`, and `edge` and the answer meanings `volume`, `area`, and
`length`. The `P0-W4b` extension keeps those categories and meanings and adds
the remaining P0 target categories, answer meanings, clue types, and reference
conditions from the
[P0 task vocabulary matrix](../../../../requirements/views/p0-task-vocabulary.md).
A later extension is a new `constructor_version` and a new decision.

### Step 3 — cover search

For each candidate as the witness answer:

```text
wrong = {
    other in possible_answers
    if not same_answer(answer(other), answer(witness))
}
chain = cover(wrong, facts(witness), target_clue_steps = task_reasoning_step_count - task_answer_step_count)
```

- The cover target is the **wrong-answer candidates**, not every other
  candidate. Candidates that remain and give the same answer are the
  answer-equivalent set (`DS-REQ-15`).
- `cover` is a bounded depth-first set-cover search. It starts from
  `possible_answers` and the witness's answer group, and applies the facts true
  of the witness. It is not a search backward from the answer, and it is not a
  path search: the witness is fixed and the chain explains why it is unique.
- Applying a fact is a set intersection, so a greedy cover gives the shortest
  chain and a less greedy cover gives a longer one. Facts are ordered
  broad-to-narrow so the target-length branches stay available.
- The target is a number of **clue and reference condition steps**, not a clue
  count. The search tries clue counts from `min(target, m - 1)` down to the
  fewest clues whose capacity can state the target: two steps per clue, plus
  the named-set allowance for the at most two clues that read a declared set.
  For a clue count `k` it requires exactly `target - k`
  reference steps, because a clue with an inline reference contributes two
  steps and a clue without one contributes one; a named set read contributes
  its declaration and set clues, and its target clue one. If the plan asks for
  four steps and a value answer, the target is three clue steps: a three-clue
  cover, or a two-clue cover with one inline reference.
- The search checks coverage at every depth, not only at the target. A branch
  that first covers before the target is a dead end for the target: extending
  it would add redundant clues and fail `clue_necessary`. The search may emit
  that chain as a task at its own step count **only when the target ledger
  still has remaining demand at that step**; otherwise it backtracks without
  validating the shorter chain. A harvested chain's step count is its depth
  plus its reference conditions plus the answer step.
- A harvested shorter task is a separate row. It never reduces the target
  row's remaining count and never substitutes for the target. The target
  request keeps its reserved budget; the harvest spends only work the target
  branch already did before it became a dead end.
- The harvest is accepted only up to the smallest remaining count on the
  category, answer meaning, and answer format rows at that step, capped by the
  program's remaining task capacity. The pass decrements that count as it
  accepts, so a full sub-slice stops the harvest without a second search.
- No chain at the target step count is a deficit for `03a`/`03c`. Do not accept
  a longer task, and do not treat a harvested shorter task as filling the
  target.
- The search completes a chain only when every chosen clue passes
  `clue_necessary`, so a padded chain is never returned; the validity gate
  rechecks the rule independently.
- The search runs under the [cost budget](#cost-budget); exhausting it is a
  deficit recorded as `unknown(budget)`, not a reason to search longer or to
  harvest a shorter task.

### Step 4 — chain order

Order the chosen clues by dependency first, then broad-to-narrow: the size of
the narrowed set, descending, with a stable hash as the tie-break (`TG-7`). This
is the canonical order. It is identity-bearing, and validity is checked against
it. A presentation permutation is a later rendering step.

### Step 5 — validity gates

A chain that covers the wrong-answer candidates is still rejected unless it
passes the validity contract above. A chain that fails a check is recorded with
its reason. It is not repaired by adding or dropping clues silently: a shorter
valid task is a different task.

### Step 6 — acceptance

Construction proposes; the scheduler disposes. The quota scheduler accepts a
definition only when it fills an unfilled target and does not push any cell past
its maximum (`TG-2`). Overfill is rejected and recorded.

Before acceptance, `03b` groups definitions by prompt identity (`DS-REQ-35` in
[`requirements/decisions.md`](../../../../requirements/decisions.md)): program,
target category, a region target's sign, canonical clue sequence, answer
meaning, answer format, and choice pool. A group whose definitions agree on the
gold answer keeps one, chosen by stable candidate order; the others are
`prompt_unique` duplicates and are not accepted. A group whose gold answers
disagree is `prompt_ambiguous`, and the pass accepts none of them.

### Cost budget

The search is bounded by counts, not by `max_state_entities` alone. The
constants are implementation-scope constants like `max_state_entities`: they
live in the [`scope-constants`](../../../scope-constants.md) record, are
measured once from the selected pool, recorded with the distribution that
produced them (the raw sample is the run's
[`costs.json`](../../../scope-constants.md#51-construction-cost-sample)), and
read by construction rather than recomputed per run. `03b` reads the four
construction entries from that record; it does not carry a second set of
defaults.

| Constant | Meaning | Measured value |
|---|---|---|
| `max_construction_candidates` | Candidate witnesses examined per attempt. | 200 |
| `max_construction_facts` | Facts considered per candidate. | 1,024 |
| `max_cover_expansions` | Set intersections the cover search may evaluate per attempt. | 20,000 |
| `max_validity_rechecks` | Clue-removal rechecks the validity gates may run per chain. | 64 |

The 20,000 `max_cover_expansions` value is measured on steps 1–5. The 7–9 value
is `[unverified — needs 7-9 run]`: the evaluation needs chains at 7–9, while
proving that no chain exists is a separate budget. A failed 7–9 question records
`unknown(budget)`, not a ladder of extra searches.

P1 adopted `max_construction_facts: 1024` on 2026-12-03 (scope constants
version 6). The previous 64 capped out at its own cap (`p50 = p90 = p99 = max
= 64` over 40,041 attempts), so it was not a measured tail value. Capped out
means the sample records the trimmed count, so a value at the cap is a lower
bound on the work it would have needed. At the
1,024-fact limit the P1 support derivation decides steps 9 and 10 (12 marginal
rows at each) at the shipped 20,000-expansion budget. The fact-count values
still cap out at 1,024: the 2026-12-03 step-9 run's 383 cost
samples have p50 786 and p90 1,024, with 104 at the cap. `HD1`'s fact staircase
replaces this policy value with a measured one.

### Bounded maximum-step probe

A failed target request records its stop and does not ladder. The only extra
search is a **probe**: one bounded step-targeted cover search at `probe_step`,
used to measure whether a program can construct above its measured maximum. The
scheduler may ask for at most `fill.exploration_budget` probes per program per
plan revision; a `measured` probe advances the measured maximum by one, so a
later probe tests the next step.

The scheduler asks for a probe when all hold:

- the cell (program, target category, answer meaning) has demand at a step
  above `measured_max_task_reasoning_step_count`;
- `probe_step = measured_max + 1` is at or below the program's census bound and
  the plan's `max_task_reasoning_step_count`;
- `fill.exploration_budget >= 1` and the program has remaining effort.

The probe uses the cell's stable first witness and the request's
`search_budget`. It runs the cover search at `probe_step`; it does not run the
validity gates and writes no definition. The probe request carries
`desired_count = 0` and `attempt_budget = 1`; it is ordered by the rank with the
other requests, and its one attempt is charged to the program ceiling. Its
expansions count against the run total. The ledger's `program_probes` counts the
probe steps that advanced the measured maximum in the plan revision; `03a`
resets it with `program_attempts`. The scheduler asks for a probe only while the
count is below `fill.exploration_budget`.

The result:

- a first cover exists: `measured_max_task_reasoning_step_count = probe_step`
  and `probe_status = measured`;
- the search exhausts the candidate space without a cover: `probe_status =
  none`; the measured maximum stays the prior value and the scheduler does not
  ask the program for that step again in the plan revision;
- the expansion cap stops the search: `probe_status = unknown_budget`; the
  measured maximum stays the prior value and a later larger cap may retry.

The capability profile carries `probe_status` beside
`measured_max_task_reasoning_step_count`. The scheduler reads the status: a
`measured` step is routable, `none` is not, and `unknown_budget` is not a
measured maximum. The probe is not the old ladder: it never tries every shorter
length and never accepts a task; it is one search at one step above the
measured maximum, bounded by `fill.exploration_budget`.

When a budget is exhausted the attempt stops and the target ledger records the
matching stop detail for the targets it could not fill. It is not a failure row,
and it is not retried inside the same request; `03c` may move the target to a
program with a smaller candidate set, raise the attempt budget in a new
revision, or accept the miss. Raising `max_cover_expansions` is a
`scope-constants` change and a `constructor_version` change, not an in-pass
retry.

Every limit is a count, so the search stays deterministic. A wall-clock deadline
would make the accepted task set depend on machine load, which contradicts the
byte-identical rerun rule in `run-contract.md`. The constants are part of
`constructor_version`: changing one changes the definitions it can produce and
invalidates them.

The target ledger records attempt counts, not wall-clock milliseconds, for the
same reason: the ledger is an input to the plan identity, and timing would make
a rerun non-deterministic. The cost constants are measured offline, once per
implementation scope.

### Determinism

Construction is deterministic for a given graph, plan version, definition schema
version, and seed. Candidate order, fact order, tie-breaks, and the cover search
use stable hashes. The same inputs produce the same definitions, so `task_id`
and the release are reproducible.

### Worked example

The box-with-hole program in
[`golden/box-with-hole.json`](../../testing/golden/box-with-hole.json) is the
first golden record. The final solid carries 15 B-rep edges, one of them the
cylindrical face's periodic seam edge. The task layer excludes that edge, so
14 edges are candidates
([`graph-content.md` §2.3](../../../../requirements/graph-content.md#23-seam-artifacts)).
One clue keeps the cylindrical face's two circular edges, and both share the
length 12.57, so the answer is unique and the answer-equivalent set holds both.
The chain is one relation clue plus the length answer. The clue reduction form
capability profile is `[(relation, filtered)]`. The record format and comparison
rules are in
[`golden/README.md`](../../testing/golden/README.md).
