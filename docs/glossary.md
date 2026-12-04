# Glossary

The **ubiquitous language** of CAD-QA. Read this before naming anything new.

> "By using the model-based language pervasively and not being satisfied until
> it flows, we approach a model that is complete and comprehensible, made up of
> simple elements that combine to express complex ideas." — Eric Evans,
> *Domain-Driven Design*

## Why

Bad names in a spec become table, field, route, and code names, and are hard to
fix once shipped. We name each concept once, here, and reuse the same word
everywhere. If a doc invents a new word, it is wrong — the word should already
be here, or be added here first.

## The rule

- **Domain** terms are the project's own words for its concepts. Use them in
  docs, code, and conversation.
- **Enums** are closed sets of labels. They live together under Enums, not as
  their own terms.
- **Internal** terms are technical names for something that is not a Domain
  concept. Use them in technical docs and code only.
- **Qualify every Domain term** with its domain (`CAD-QA`, `CAD`, `CadQuery`, or
  the owning concept). A bare common English noun (`source`, `snapshot`,
  `selector`) is opaque.
- **Keep qualifiers when composing.** A term built on a qualified term keeps its
  qualifier: a Measurement over a Shape snapshot is a
  **Shape snapshot measurement**, never a "Snapshot measurement" or "snapshot
  measurement".
- **Qualify everywhere.** Use the qualified term in docs; there are no
  short-form aliases. Code keeps the documented `In code:` identifiers.
- **Case.** A term is capitalized only in its glossary heading; in prose and
  definitions it is lowercase, like placis's "a website term includes
  **website**". Proper nouns and acronyms (CadQuery, CAD) keep their case.
- **No bare single-letter symbol.** A quantity or an index of our own is never
  written as a bare letter — `k`, `T`, `r`, `N`, or similar. Name the quantity
  (`rollout count`, `rollout temperature`, `pass rate`, `sample size`); an
  `In code:` identifier keeps its documented name. Established external notation
  (`pass@k`, a LoRA rank) keeps its standard symbol.
- **Meaning, not implementation.** An entry says what the term means, and
  optionally why that word is used (`Distinct from:`, never-say). It never says
  how something works — that belongs in the specs. Names of types, tables,
  routes, or `In code:` identifiers may appear so code can match the term.
- **One concept, one word.** A term names one thing; a thing has one term.
- **Approval.** A definition is a proposal until the owner approves it.
  Definitions are added or changed with the owner's agreement, never
  autonomously.
- Don't-say words appear only in the *Don't say* table and in never-say
  listings. A docs sweep replaces don't-say usage with the Say term until the
  checkers are green.
- **Separate 3D model terms from software terms.** A 3D model term and a
  software or code term are different terms even when they share a word. Qualify
  the term with its domain, and do not use a 3D word as a metaphor for a
  software concept. For example, **depth** is a CAD measurement (`cut depth`,
  `hole depth`); the reasoning measure is **task reasoning step count**, never
  "reasoning depth."
- **Do not use permission words for dataset parts.** `public` and `private` are
  access scopes. For dataset content, say **prompt** or **task file** for what
  the LLM model sees, and **answer** or **answer data** for the gold answer and
  scoring material.
- **Task text stays domain-level.** Do not use variable names, internal IDs, or
  generator terms in dataset questions, clues, or choices, or in harness answer
  instructions. Describe an entity by its geometry or its role in the
  construction. Code belongs in the program text.

| Shared word | 3D model term | Software, code, or reasoning term |
|---|---|---|
| depth | cut depth, hole depth | task reasoning step count |
| edge | CAD edge | CAD graph relation |
| feature | CAD feature | software feature |
| path | CadQuery path | file path |
| profile | CadQuery profile | performance profile |
| vertex | CAD vertex | graph vertex |

---

## Domain

### CAD-QA

The benchmark for reasoning over procedural CAD programs (CadQuery), and the
fine-tuning effort that uses it.

---

### CADEditQA

A possible extension of CAD-QA: predicting a constrained edit to a CAD program.
Not active; priority P2.

---

### CadQuery program

One CadQuery program the benchmark draws from. `In code:` `SourceRecord`.

---

### Program line

A one-based physical line of the normalized CadQuery program, counted from the
first line and including blank lines. It is extraction evidence, not a prompt
reference: no task clue, question, or choice cites a program line, and a
provenance clue names an operation by its method or a CadQuery profile by its
kind (`task-structure.md` §2.2). `In code:` `source_line` on an operation or a
CadQuery profile.

---

### Shape snapshot

The shape a CadQuery program has built after one assignment statement, captured
during runtime extraction. `In code:` a runtime extraction result's `snapshots`
entry. `Distinct from:` **solid state**, the CAD graph entity that represents
the same shape.

### Shape snapshot measurement

A Measurement taken over a Shape snapshot: its volume, bounding box, centroid,
or topology counts. `Distinct from:` the Shape snapshot itself, which is the
shape these measurements describe. Measurement scope `snapshot_state`.

---

### CAD graph

The typed graph of CAD graph entities, CAD graph relations, and CAD graph
measurements for one CadQuery program.

---

### CAD graph entity

A typed entity in a CAD graph (for example feature, workplane, profile, face,
edge, vertex, path, selector). `Distinct from:` code node. `node_id` and
`nodes.parquet` are code and schema names.

---

### CAD graph relation

A typed link between two CAD graph entities.

---

### CAD graph relation family

A group of CAD graph relation types, used to categorize a CAD-QA dataset row.

---

### CAD graph measurement

A typed numeric or geometric fact about a CAD graph entity or a pair of CAD
graph entities.

---

### Derived predicate

A graph predicate evaluated from stored primitives at read time by an exact,
versioned rule, instead of being persisted as a measurement row. The graph
stores the primitives; the rule and its primitive references are the evidence.
The P0 angle forms are derived predicates (`DS-REQ-39`). `Distinct from:` a
derived measurement, which is computed once at graph build time and stored as a
row.

---

### Must-extract capability cell

One P0 row the extraction contract requires some accepted CAD graph to carry: an
entity kind, a relation with its two endpoint kinds, or a measurement with its
subject. The set is declared from the contract, not observed from a corpus, so a
capability no accepted graph realizes is a miss rather than a scope decision.
`In code:` `MustExtractCapability`. `Distinct from:` the program capability
census, which records what one graph offers.

---

### CadQuery selector

A CadQuery expression that picks topology entities (for example `.faces(">Z")`).

---

### CadQuery selector result

The CAD topology entities selected by one CadQuery selector, with the selector
and the solid state it ran on. `In code:` `CadQuerySelectorResult`.
`Distinct from:` the CadQuery selector itself.

---

### CadQuery workplane

The coordinate frame a CadQuery sketch or feature is built in.

---

### CadQuery profile

The 2D shape a sketch's pending wires enclose: a circle, a rectangle, a closed
polyline, or the union of several wires with the contained ones as holes. A
sketch is the run of calls that add wires to one CadQuery workplane context; it
ends when a solid operation consumes the wires or when the program ends. A
construction sketch and a point set are not CadQuery profiles.

---

### CAD feature

A modeling feature of a CadQuery program — an extrude, a cut, a fillet, and so
on. A CAD graph entity type.

---

### CAD feature-added region

The geometry a CAD feature adds. `In code:` `material_region`.

---

### CAD feature-removed region

The geometry a CAD feature removes. `In code:` `void_region`.

---

### Added material / removed material

The prompt-facing name for a CAD feature-added or feature-removed region
(`DS-REQ-47`). A region target is **the target added material** or **the target
removed material**; a region reference is **a CadQuery operation's added
material** or **a CadQuery operation's removed material**. The prompt never
uses the graph noun "region".

---

### CAD feature solid state effect delta

The measured before/after volume, bounding box, and topology change caused by a
CAD feature. `In code:` `CadFeatureSolidStateEffectDelta`. `Distinct from:` the
Measurement scope `feature_application_effect`, which names where a Measurement
belongs rather than the delta record.

---

### CAD topology entity

A face, edge, or vertex of a solid state.

---

### CAD closed edge

A B-rep edge whose start and end are the same point, so its curve closes on
itself; OCCT stores a full circle as one such edge. The closure point is a
parameterization seam that the kernel may place anywhere, and another kernel may
split the same curve into arcs there. It is not a **CAD seam artifact**: a
closed edge bounds two faces, while a seam edge has one. A closed edge is a task
candidate for Length, Identity, Rank, and references, but never for Position,
because a Position answer reads one B-rep edge's length centroid and the
selected edge moves with the split (`DS-REQ-56`). `In code:` the `is_closed`
graph attribute and the `03b` Position candidate filter.

---

### CAD seam artifact

The representation of a periodic surface's closure: a **CAD seam edge** is an
edge with one adjacent face, and a **CAD seam endpoint** is a vertex on such an
edge. A seam endpoint is **pure** when every other edge incident to the vertex
lies on the seam edge's single face; it then exists only because the
parameterization closes. OCCT stores a cylinder's, cone's, sphere's, or torus's
seam this way. The representation is kernel-specific: another kernel may split
the same periodic surface differently, so a pure CAD seam artifact is a
representation detail of the kernel that built the solid, not a geometric edge
or vertex of the solid. A CAD seam edge or pure seam endpoint is never a task
target, a reference member, part of a narrowing count, or part of an answer,
although the graph keeps every seam entity. A seam endpoint that meets an edge
outside the seam's face is a genuine junction and stays a candidate. `In code:`
the `03b` seam predicate derived from `has_edge` and `has_vertex`.

---

### Conventions block

The one block at the top of a prompt, before the program text, that states every
reading convention the task needs: the fixed direction and state sentences and
the conditional sentences for the CadQuery workplane frame, added and removed
material, the material-volume sign, the face-angle rule, the CAD seam rule, and
the answer-equivalent target.
A conditional sentence is present only when its condition holds, and no
convention sentence appears after the program text. `Distinct from:` the
**reference-set preamble**, which names a task's named reference sets after the
question.
`Superseded names:` frame block, frame convention, prompt preamble; the word
"preamble" alone means the reference-set preamble.

---

### CAD graph categorical feature

A closed value on a CAD graph entity that a task clue compares for equality,
rather than a number compared with a comparator. The P0 categorical features are
face surface kind (`plane`, `cylinder`, …) and position (the axis-aligned
bounding-box extremes a face touches). A direction is not a categorical feature:
the outward normal is continuous, and a clue about it is a measurement. Position
is set-valued, because several coplanar faces may touch one extreme. `In code:`
the property clue's categorical check.

---

### CAD-QA dataset row

One task instance — a single record in the dataset file holding every field: the
prompt plus the answer data (gold answer, Gold query program, candidate-set
trace, clue map).

#### CAD-QA dataset row prompt column set

The columns the LLM model sees: the prompt and metadata, with the gold answer,
Gold query program, candidate-set trace, and clue map withheld.

#### CAD-QA dataset row answer column set

The columns used for scoring: gold answer, Gold query program, candidate-set
trace, and clue map.

The two column sets are written as separate release artifacts so the answer
never travels with the prompt.

---

### Gold query program

The hidden, deterministic program a CAD-QA dataset row is generated from, whose
result is the gold answer.

---

### Gold query predicate

One predicate of a Gold query program, mapped to exactly one task clue.
`In code:` `Clause`.

**Why "predicate".** A predicate is the part of a statement that says something
about its subject — describing a state or condition, and so being true or false
of that subject (grammar and logic agree here). For the clue
*"the target face is adjacent to another face"*, the subject is
*the target face* and the predicate is *"is adjacent to another face"*. A Gold
query predicate is that part alone — the condition with the subject left open —
stored once and tested against every candidate: *"is adjacent to another face"*,
*"is made by an extrude operation"*, *"has more than three entities"*,
*"has a surface area of 12.5"*. The program is a short ordered list of these,
and the prompt states each as one clue. `Distinct from:` the aggregation and
tie-break steps, which rank the survivors rather than test them.

---

### Answer candidate set

The set of CAD graph entities still possible as the gold answer as a Gold query
program resolves; each Gold query predicate narrows it, and it should end at one
node.

### Penultimate answer candidate set

The answer candidate set after all but the last task clue. A rank answer reads
this set: the last clue identifies the target, and the answer is the target's
1-based position in the set before it. A rank clue narrows its remaining set to
one entity instead; a set-to-set rank filter is not supported.

### Answer candidate set trace

The record of how the answer candidate set narrows to the gold answer.
`In code:` `CandidateSetTrace`. `Distinct from:`
**CadQuery program runtime extraction result**, **agent training trace**.

---

### Gold answer

The correct answer for a CAD-QA dataset row, produced by CadQuery or an exact
rule and recorded with answer evidence (`DS-REQ-13`).

---

### Reasoning hop count

The number of reasoning steps a CAD-QA dataset row requires. `In code:`
`logical_hop_count` on the row, `hop_count` on the Gold query program — one
concept under two names, a divergence to unify. `Distinct from:`
**task reasoning step count**, the dataset terminology's clearer name; the
glossary will adopt it when that terminology is merged. **depth** is a CAD
measurement and is not used for this count.

#### Syntactic reasoning hop count

Reasoning hops resolvable from the CadQuery program's structure alone, without
geometry.

#### Geometry reasoning hop count

Reasoning hops that require geometry evidence. Syntactic + geometry = Reasoning
hop count.

---

### Difficulty tier

A coarse difficulty label for an older CAD-QA dataset row. `Distinct from:`
**task reasoning step count**, the measure the replacement dataset uses; the
replacement does not use a difficulty label or score.

---

### Reference condition step

One condition a task clue's reference states, established before the clue is
applied. An inline reference states one condition and contributes one step to
the clue that names it; a named reference set's declaration condition is one
step and each set clue is one, so a set with `c` conditions contributes `c`
steps and a read of it contributes none; a reference to an earlier clue's set
contributes none, because that clue counted the condition. `Distinct from:` the
**task clue step**, which applies the clue's own condition. `In code:`
`task_clue_step_count` counts both clue steps and reference condition steps.

---

### Task reasoning step count

The number of task reasoning steps a task requires: its task clue steps, its
reference condition steps, and its task answer step when one is present.
`Distinct from:` **Reasoning hop count**, the older row-level measure.

---

### Task target category

The category of the task target, such as feature, face, edge, or CadQuery
workplane. It is a coverage dimension, not a balance dimension. `In code:`
`target_category`.

---

### Task target-and-answer combination

The combination of a task target category and an answer meaning at one task
reasoning step count. It is the coverage and feasibility unit: the constructor
resolves it, and the support table witnesses it. It is not a balance row; the
balance row is the predicate multiset. `Distinct from:` a **Quota target**,
which is a count. Never say "joint cell": the word does not name the target or
the answer.

---

### Rank ordering

The declared order a **rank** reads: one **ordering measurement** and one
**rank direction**, both stated in the clue or the question, plus the 1-based
ordinal the task selects or reports. A set has no order of its own, so program
order, creation order, and path order are never a rank order. Construction
admits a rank only when the ordinal selects one entity and the adjacent values
clear the clear-case margin; a tie-degenerate set gets no secondary order. A
rank clue uses the ordinals second through fifth from the declared direction,
and a rank answer reports the target's 1-based position in the **penultimate
answer candidate set**, an ordinal from 1 to that set's size.

---

### Ordering measurement

The single per-entity scalar a **rank** orders by: `area` on a face, `length` on
an edge, or a `centroid` X, Y, or Z coordinate on a face, edge, or vertex. A
count, a pair measurement, a tuple, a volume change, and orientation are not
ordering measurements.

---

### Rank direction

The end of a **rank** order: `largest` or `smallest`. It is declared together
with the **ordering measurement**; the ordinal is the position the task selects
or reports.

---

### Task vocabulary

The closed value sets of the five dimensions that describe a task: task target
category, task clue, answer format, answer meaning, and task reasoning step
count (`task-structure.md` section 2). `Distinct from:` the CAD graph
vocabulary, which is the CAD graph entity, relation, and measurement kinds, and
from the clue vocabulary, which is one of the five dimensions.

---

### P0 task vocabulary

The P0-marked values of the task vocabulary, at task reasoning step counts 1–5.
`Distinct from:` the P1 task vocabulary, which later releases add, and the P0
CAD graph inputs, which are the graph kinds the first release extracts.

---

### P0 task vocabulary evidence

The artifact showing that one P0 task vocabulary value can be built: a verified
task-construction oracle, the constructed golden record for the one cell whose
expected artifact exists only after construction, or a recorded deferral naming
the release that adds the value. `Distinct from:` answer evidence, which
supports an answer value, and the task reasoning step support table, which
records what the constructor produced.

---

### P0 task vocabulary matrix

The enumeration of the P0 task vocabulary and the P0 task vocabulary evidence
for each value: the owner-reviewed view in
`requirements/views/p0-task-vocabulary.md` (`DS-REQ-42`).

---

### Rejection sampling

Keeping only the sampled completions the Query verifier accepts. One technique,
two sources: **teacher rejection sampling** keeps the **teacher's** accepted
traces (distillation; pipeline step 02); **RFT** keeps the **policy's** accepted
traces (self-distillation). Name the source when ambiguous.

---

### RFT (rejection-sampling fine-tuning)

SFT on the **tuned policy's own** Query-verifier-correct completions —
self-distillation (STaR-style). Distinct from teacher distillation:
`02-teacher-sampling` keeps the teacher's accepted traces. It requires the
policy to already produce accepted completions (`pass > 0`).

---

### RL-readiness gate

The post-SFT check that samples rollouts from the tuned policy and measures the
per-prompt pass rate to classify Reasoning-hop tiers (`mastered` / `learnable` /
`unreachable`) and decide whether RL is indicated. `In code:` to build;
`train-and-eval/fine-tuning/pipeline/05-rl-readiness-gate.md`. `Distinct from:`
the Dataset release gate and the phase gates.

---

### Query verifier

The deterministic authority for whether a query resolves uniquely, and what its
gold answer is.

---

### Non-release-ready CAD-QA dataset row

A CAD-QA dataset row that resolves but cannot be released.

---

### Agent training trace

A record of reasoning followed by a tool call, produced to train an agent and
used as supervision. `Distinct from:`
**CadQuery program runtime extraction result**, **answer candidate set trace**.

---

### Submit tool

The single tool an LLM model calls to answer; its argument is the answer as
text, which the grader parses under the row's answer format. `Distinct from:`
the **shell** tool. `In code:` tool name `submit`.

---

### shell

The sandboxed command tool available to an LLM model in the `numpy` and
`cadquery` LLM harness modes. It runs one command in the mode environment and
returns exit code, standard output, and standard error. `Distinct from:` the
**Submit tool**. `In code:` tool name `shell`.

---

### compact_trace

A tool that shortens reasoning while an agent training trace is produced.

---

### External dataset

A dataset published outside CAD-QA and used as support data (tool format,
reasoning style, anti-forgetting replay, domain priming), never as the CAD-QA
task itself. Registered with its license and a pinned revision. `Distinct from:`
**Mixed training dataset** (built from these) and **Training stage** (a run that
consumes the blend).

---

### External benchmark program set

The pinned corpus of one external transfer benchmark split, one row per
benchmark program, carrying canonical program text from the `01d` normalization,
`program_sha256`, and the P1 same-CAD-model hashes. The release author supplies
it; it is an external input, not a pipeline stage output. `Distinct from:`
**External dataset** (support data for training, never an evaluation target).

---

### Mixed training dataset

The materialized set of training rows for one run: **External dataset** sources
blended at fixed weights, defined as dataset role → weight. `Distinct from:`
**External dataset** (a source, not a blend) and **Training stage** (a run, not
a dataset). `In code:` `mixed_dataset_<composition>`.

---

### Training stage

One run in the training schedule; it consumes a **Mixed training dataset** and
has an advancement gate. Qualify it — a bare "stage" means a pipeline stage.
`In code:` `training_stage_<nn>_<purpose>`, never bare `stage_<...>`.

---

### Iteration pass

A run of the 100-program extraction slice used to test one extraction revision
before certification. It is fast by construction and is not evidence that the
pool is complete; a slice pass that misses a pool-only defect does not move the
work item's checkpoint. `Distinct from:` **Certification pass**.

---

### Certification pass

A full active-pool run at the pinned extraction revision, recorded once per
revision in the work item. Its reconciliation, failure histogram, and graph
census are the checkpoint evidence; the pass is the record, not the run itself.
A second certification pass in one work item needs a recorded pool-only defect
or an owner waiver. `Distinct from:` **Iteration pass**.

---

### Capture plan

The part of a program that the `02b` runtime capture consumes: the number of
solid states captured and the capture families the program's AST and scope
select — whether it exercises a CadQuery selector, workplane, or profile. The
capture plan is a digest in the `02b` unit identity, so a scope change
invalidates only the programs whose plan changed. `In code:` `capture_plan`
(proposed).

---

### Dev run

A run that reuses a unit's previous result when no declared invalidation rule
selects that unit, instead of recomputing it. `generator run` is a dev run;
`--exact` selects an exact run. A dev run is fast, not certified: a reused
result keeps the provenance it was produced under. `Distinct from:`
**exact run**.

---

### Dev key

The small content identity a dev run looks up for one unit: the inputs that make
the result structurally current, and none of the atoms a declared invalidation
rule can narrow. A dev key that changes is a unit the run must recompute.
`In code:` `devKey` per pipeline stage.

---

### Dev entry

One unit's cached result under its dev key: the pipeline stage's part files for
that unit, with a `provenance.json` control document beside them that records
the atoms and traits a declared invalidation rule reads.

---

### Declared invalidation

A YAML rule that names a changed atom, its old and new value, and the selection
criteria of the units that atom forces to recompute. A rule is a work list, not
content: it changes which units a run recomputes, never a unit's rows. An atom
transition no rule names is undeclared, and the run reports it.

---

### Selection record

The per-unit facts a declared invalidation rule is evaluated against: for `02b`
the AST vocabulary, the capture plan, and the runtime state summary; for `03b`
the constructible traits of the definitions the unit's dev entry holds. A
criterion a pipeline stage does not record in its selection record cannot be
named in a rule of that pipeline stage.

---

## Enums

### Answer format

The shape of an answer: `candidate_label`, `coordinate`, `text`, `number`,
`integer`, `boolean`, `bbox`, or `json`.

---

### Answer meaning

What an answer is about, independent of how it is returned: identity, volume,
area, length, distance, angle, count, rank, membership, position, extent,
CadQuery workplane state, material change, topology change, or validity.

---

### Clue type

The category of condition a task clue states: property, relation, comparison,
aggregation, or provenance.

---

### Clue operation

The geometric operation a clue predicate applies, independent of the clue type
that states it: `centroid`, `area`, `length`, `volume`, `angle`, `has_edge`,
`adjacent_to`, `provenance`, or `categorical`. The weight, area, and length of
the same face are three clue operations; two centroid thresholds on different
axes are one clue operation with different parameters. The balance plan calls
this the **operation**; the code name qualifies it because a CadQuery operation
is a different thing. `In code:` `ClueOperation`.

---

### Clue predicate

The one condition a task clue states, read against the task target or a
reference set: a measurement with a comparator, a categorical feature with
equality, a relation, a comparison, an aggregation, or a provenance fact. It is
not a name. See
[`dataset/requirements/views/clue-list.md`](dataset/requirements/views/clue-list.md).

---

### Clue kind

One task clue's [clue type](#clue-type) together with its
[clue operation](#clue-operation), such as `property · centroid`. It is the
review-coverage grouping of the clue rather than of its answer; a task with two
clues of the same kind counts once for that kind. `In code:` `ClueKind`.

---

### Clue combination

The exact set of [clue types](#clue-type) one task carries, such as
`property + relation` or `none`. A task belongs to one combination, so a
combination's task counts sum to the task count. It is a review-coverage
grouping, not a domain object: the combination with no clue is `none`.
`In code:` `ClueCombinationProgress`.

---

### Review predicate

The triple of one clue's [clue type](#clue-type),
[clue operation](#clue-operation), and
[clue reduction form](#clue-reduction-form) that the release review gate
covers. A task with no clue contributes the one `none` predicate. It is the
review unit, not a new domain object; the task's clue is the domain object.
`Distinct from:` **clue kind**, which omits the clue reduction form.
`In code:` `ReviewPredicate`.

---

### Reference class

The set of graph entities one clue reference names directly: all faces of one
surface kind, all faces lying in one bounding-box extreme plane, or all faces
one operation created. A reference phrase names one condition, so a class is
drawn by one attribute and derived from the graph, not chosen. A class may hold
no entity, one, or several, and a task clue reads it existentially: the clue
holds when at least one member satisfies it. Pair emission emits every member of
a class up to `max_anchor_class_size`. `In code:` `reference_class`.

---

### Clue reduction form

How a task clue's reference set is reduced from the entities of the graph:

- `filtered` — the entities of a category that satisfy conditions, such as "a
  cylindrical face";
- `selected_in_earlier_clue` — the set an earlier task clue left, such as "the
  faces from clue 1"; in P0 that is the surviving possible-answer set;
- `named_reference_set` — the set a declared named reference set holds after its
  clues, such as "face R1";
- `aggregated` — a set reduced to one entity by an extreme or rank;
- `cross_state` — the before/after solid state pair.

A task clue with no reference has no clue reduction form. `In code:`
`clue_reduction_form`.

---

### Bound reference

The reference set a task clue names, kept with that clue so the answer step can
read it. A bound reference is not a second task target: no later clue narrows it
and it never becomes a target. A pair answer reads it existentially, taking the
nearest member, so a set with several members still yields one number. A named
reference set is the declared exception: it is narrowed by its own set clues and
read by later target clues, and it still never becomes a target.
`In code:` `reference_set`.

---

### Named reference set

A set a multi-step reference declares in addition to the task target: a label
(`R1`, `R2`, ...), a category over the bound state, and one defining condition,
narrowed by its own set clues, and read by later task clues or the answer step.
It is never the task target and the task never asks for it. A named reference
set is read, not traversed: a set-derived provenance such as "the operation that
created face R1" is not a reference.

---

### Set clue

A task clue whose subject is a named reference set rather than the task target.
It is one task clue and one task clue step, and it must strictly shrink its set.
A set with `c` conditions contributes `c` steps: the declaration's defining
condition is one reference condition step, and each set clue is one task clue
step. A provenance
clue is single-valued and never narrows a set.

---

### Multi-step reference

A P1 task with one target and one or more named reference sets: the set clues
narrow their sets, then the target clues narrow the target and may read a set.
It is not a task clue type, and it does not add a second target or a second
answer.

---

### Measurement scope

The provenance category of a Measurement — the aspect of the CAD program the
fact describes. Each Measurement has exactly one:

- `profile_intrinsic` — a property of the profile itself: area, perimeter, local
  bbox, counts.
- `feature_application_effect` — the delta a CAD feature causes: volume, bbox,
  topology.
- `entity_geometry` — a node's coordinates, normals, axes, bbox.
- `snapshot_state` — a Shape snapshot's volume, bbox, topology, validity.
- `relation_metric` — a Relation's distance, angle, containment, intersection.

`Distinct from:` the Measurement itself — this names the category, not the
value. It keeps categories from being conflated (an effect delta is
`feature_application_effect`, never `profile_intrinsic`), so attach an effect
Measurement to the feature that caused it, not to the profile it used. A CAD-QA
dataset row carries the **set** of scopes its Measurements use. `In code:`
`measurement_scopes` (the per-row set; one Measurement's `scope`).

---

### Dataset release tier

The readiness bar a dataset is validated against: `smoke`, `release-candidate`,
or `benchmark-release`.

---

### LLM harness mode

Which compute tools an LLM model gets during evaluation.

#### numpy LLM harness

The primary harness: a Python shell with NumPy.

#### no_tools LLM harness

Reasoning only; no compute.

#### cadquery LLM harness

Full CadQuery kernel access; one correct call suffices.

---

### Dataset role

The purpose a dataset serves: what a training dataset teaches, or how an
evaluation dataset's score is read. `In code:` `DatasetRole`. Training dataset
roles: `emit_our_tool_call_format`, `run_the_tool_call_loop`,
`preserve_general_math_and_code_reasoning`, `expose_general_python_code`,
`expose_cadquery_programs`, `learn_the_cadqa_task`. Evaluation dataset roles are
not yet named.

---

### Data pool

The three-way split of eligible CAD-QA rows: `sft_train` (the only rows that
enter an SFT mix), `rl_train` (the RL-readiness gate and RL/RFT pool, held out
from SFT), and `eval` (validation+test; never trained on). `In code:`
`DataPool`. The assignment is owned by `train-and-eval/fine-tuning/data.md` §5
and recorded in `split_manifest.json`.

---

## Internal

### CadQuery program AST extraction result

The result of extracting a CadQuery program without running it: its operations,
CadQuery workplanes, CadQuery profiles, CadQuery paths, CadQuery selectors, and
their relationships in the CadQuery program. `In code:`
`CadQueryAstExtractionResult`. `Distinct from:`
**CadQuery program runtime extraction result**.

---

### CadQuery program runtime extraction result

The result of executing a CadQuery program and extracting each operation's Shape
snapshots, CAD feature solid state effect deltas, CadQuery selector results, and
evidence. `In code:` `CadQueryRuntimeExtractionResult`. `Distinct from:`
**CadQuery program AST extraction result**, **agent training trace**,
**answer candidate set trace**.

---

### CadQuery program AST extraction

The extraction of a CadQuery program without running it. Its output is a
**CadQuery program AST extraction result**.

---

### CadQuery program runtime extraction

The extraction of a CadQuery program by running it. Its output is a
**CadQuery program runtime extraction result** or a **failure tombstone**.

---

### solid state producing operation

A CadQuery program operation that can produce a **solid state**.

---

### CadQuery accessor

A CadQuery call that reads or converts existing values without creating
geometry.

---

### AST rejection

A rejected `02a` CadQuery program: program identity, reason, location, and cache
key, with no CadQuery program AST extraction result. `Distinct from:`
**failure tombstone**.

---

### CAD topology entity ID

The stable identity of a CAD topology entity within one solid state. `In code:`
`entity_id`.

---

### CAD graph element

A CAD graph entity, CAD graph relation, or CAD graph measurement.

---

### failure tombstone

The failed `02b` result: program identity, terminal operation, error category,
environment, and cache key. `In code:` `FailureTombstone`. It is not a CAD graph
entity and supports no answer. `Distinct from:`
**CadQuery program runtime extraction result**.

---

### Quota

An allowed or required count at a stated scope, such as tasks at a task
reasoning step count or task clue occurrences for a clue type.

---

### Task quota

A quota counted in tasks.

---

### Task reasoning step quota

The task quota for one task reasoning step count. `In code:`
`task_reasoning_step_quota`. `Distinct from:` **Task quota**, which is not tied
to a step count.

---

### Clue quota

A quota counted in task clue occurrences.

---

### Marginal

The one-dimensional total of a joint distribution after summing over the other
dimensions. The operation matrix is a marginal: it counts every operation
across all tasks, ignoring the target category, the answer meaning, and the
other operations the task carries. `Distinct from:` a **target-and-answer
combination**, which is the combination before the sum. A marginal row can pass
while the combination has no witness.

---

### Quota dimension

One independent way tasks are counted for coverage and balance: task target
category, clue type, answer meaning, or answer format. `In code:`
`quota_dimension`.

---

### Quota target

A count target for one quota dimension value at one task reasoning step count:
minimum, release target count, release maximum, candidate target count, and
candidate maximum. It is not a task. `In code:` `QuotaTarget`; the plan field is
`quota_targets`. `Distinct from:` a **Task quota**, which counts tasks rather
than one independent dimension value.

---

### Task quota plan

The immutable target plan for one plan version: the release and candidate task
targets, the quota target rows, the program census, the family roll-up, and the
family split assignment. It carries no construction attempt budget and no live
accepted count. `In code:` `TaskQuotaPlan`. `Distinct from:` the **Target
ledger**, which carries the live counts and decisions, and the **Dataset
release**, which is the validated output.

---

### Deficit ledger

Retired 2026-11-30. The **Target ledger** replaces it; a deficit is
`target - accepted`, so a second count document would duplicate the target
(`TG-22`). The old term names the former `DeficitLedger`; new contracts do not
use it.

---

### Target ledger

The live JSON control document keyed by `(split, task reasoning step count,
quota dimension, value)`. It carries the target row's accepted and remaining
counts, the deficit class and allocation detail, the attempt and rejection
counts, and the controller decision. `In code:` `TargetLedger`. `Distinct
from:` the **Task quota plan**, which holds the immutable target fields, and
the **Program capability profile**, which is a separate Parquet table.

---

### Candidate target

The count of tasks the fill scheduler tries to construct before selection:
`release task count * candidate oversampling`. A candidate target is not a
release target; the release is a sample of the candidate pool.

---

### Release target

The count of tasks the PRD release requires. The release target is what `03d`
select enforces after it selects from the candidate pool.

---

### Program capability profile

The per-program, per-cell record of what construction actually produced: the
measured maximum task reasoning step count, attempt and accepted counts, the
smoothed probe success rate, and expected attempts. `In code:`
`ProgramCapabilityProfile`. `Distinct from:` the **Program capability census**,
which is the graph-derived upper bound.

---

### Fill round

One iteration of the fill scheduler: score the target ledger against the
profiles, take a bounded batch, construct it, and update the ledger and
profiles. A fill round is not a pipeline stage re-entry.

---

### Fill scheduler

The deterministic, count-budgeted loop inside `03b` that chooses the next
construction work from the target ledger. `In code:` the fill-scheduler package
that `03b` calls. `Distinct from:` the **`03c` controller**, which handles a
true capability or capacity miss.

---

### Unselected candidate

A candidate task definition that `03d` did not select for the release. It is not
a failure and is not a release row. `Distinct from:` the **Program reserve**,
which is a fetched-but-unpromoted program, and a **Rejected definition**, which
failed a validity rule.

---

### Release selection

The `03d` control record that names the selected `task_id`s, the unselected
candidates, and the per-target selection outcome. `In code:`
`ReleaseSelection`. `Distinct from:` the **Dataset release**, which `05`
validates and exports.

---

### Dataset browser

The one human frontend for dataset review: a task list, a coverage-gap-ordered
review queue, a review-coverage view over the queue's cells, an interactive 3D
view, and read-only views of the derived review ledgers. It records the
**Dataset release task review ledger** and writes no static render. `In code:`
`tools/manual-verification/dataset_browser.py` and
`tools/manual-verification/dataset-browser/`. `Distinct from:` the **Dataset
release absence ledger** and **Dataset release geometry residual ledger**, which
are derived and machine-checked, and from a pipeline stage, which it is not.

---

### Review coverage

The **Dataset browser** aggregation of the review gate: one row per **review
predicate**, one per answer meaning, and one per answer format, with each row's
tasks and current verdicts, plus the tasks whose current key carries a `defect`.
It reports how much review work is left; the **Review queue** never hides
reviewed work, so its length is not the remaining work.

---

### Dataset release task review ledger

The append-only record of one human verdict per task in a dataset release, keyed
`(task_id, definition_sha256, prompt_sha256)` and recorded through the
**Dataset browser**. `In code:` `review-ledger.parquet`. `Distinct from:` the
**Dataset release absence ledger**, which covers subjects that never became
release rows, and the **Dataset release geometry residual ledger**, which
records the CAD graph kernel-oracle differential.

---

### Carried review row

A **Dataset release task review ledger** row copied from an earlier run into the
current run's ledger before its review gate runs. It keeps its original
`reviewer` and `reviewed_at`, and it is evidence exactly when its
`(task_id, definition_sha256, prompt_sha256)` key matches a current release row.
`In code:` `carry_review_ledger.py`. `Distinct from:` a row the current run
reviewed, which always matches its key by construction.

---

### Dataset release absence ledger

The exhaustive record of one derived row per subject absent from a dataset
release — a program, capability, or capacity — keyed
`(pipeline_stage, subject_kind, subject_identity)`, carrying the upstream
evidence and, when a failure row defines one, its `FailureDisposition`. It has
no human verdict; a capability row blocks the export by its existence. `In
code:`
`absence-ledger.parquet`. `Distinct from:` the **Dataset release task review
ledger**, which is sampled from release rows and human-judged.

---

### Dataset release geometry residual ledger

The record of one **CAD graph kernel-oracle differential** result per program
drawn uniformly from the **Dataset release program pool**. Any mismatch blocks
the export; there is no disposition that waives one. `In code:`
`residual-ledger.parquet`. `Distinct from:` the
**Dataset release absence ledger**, which is exhaustive over known absences, and
the **Dataset release task review ledger**, which is a human judgement.

---

### Dataset release geometry residual-defect sample

The uniform draw of `min(pool_size, 300)` programs from the **Dataset release
program pool** at `bound_p = 0.01`, used by the **Dataset release geometry
residual ledger** to bound the dataset release geometry residual-defect rate:
the share of the pool with a detectable **CAD graph kernel-oracle differential**
mismatch. `Distinct from:` the **Sampling matrix**, which is a stratified sample
of release tasks.

---

### Dataset release program pool

The `01c` program pool artifact for one dataset release run, pinned by the
selection identity and cache revision and normalized by `01d`, from which the
**Dataset release geometry residual-defect sample** is drawn. It is not the pool
of test fixtures.

---

### Family-to-split registry

The durable `cadevolve_program_family_id -> split` record a dataset release
writes as `family-split-registry.parquet`. A later cumulative release honours
the recorded assignment instead of re-running the greedy split balance over
every family, so a released family never moves from `train` to `test`. `In
code:` `FamilySplitRegistryRow`. `Distinct from:` the **Task quota plan**, which
assigns splits for one release.

---

### Release check outcome

The result a release check reports for one cell: `pass`, `miss`, `infeasible`,
`not_applicable`, or `deferred`. `infeasible` means the coverage floor makes the
bound mathematically impossible, so the bound does not apply and the row is
recorded rather than failed. `In code:` `CheckOutcome` (`outcome` in
`manifest.json`). `Distinct from:` a **Known miss**, which is an enforced `miss`
the owner accepts; and from a superseded decision or document, which names a
newer replacement. An `infeasible` row has nothing to accept.

---

### Known miss

An enforced release-check miss the owner accepts, with a reason and an owner.
`05` copies the measured count and bounds from the report row the owner
accepted; an accepted miss that names no enforced miss is an input error. `In
code:` `known_misses` in `manifest.json`, supplied by `--known-misses`.
`Distinct from:` a `reported` check, which never blocks and has nothing to
accept, and from an **infeasible** row, which is not a miss at all.

---

### Accepted absence

An `extractor_gap` row of the **Dataset release absence ledger** the owner
accepts, with a reason and an owner, keyed by the ledger identity
`(pipeline_stage, subject_kind, subject_identity)`. The row stays in the ledger;
the acceptance removes its blocker only. An entry that matches no row, or a
capability, duplicate-program, or missing-identity row, is an input error, so
the document can never waive a capability gap or an ambiguous rejection.
`In code:` `accepted-absences.json`, supplied by `--accepted-absences`.
`Distinct from:` a
**Known miss**, which accepts a release-check report row rather than an absence
ledger row.

---

### Per-split check

A release check with `scope: per_split` that measures one release split as its
own population, with report scope `split_<name>`. Per-split coverage unions the
task reasoning step counts in that split; a per-split step-mix check is what
requires the split to carry each step count.

---

### CAD graph kernel-oracle differential

The comparison of the persisted CAD graph with a plain CadQuery and OCP
recomputation of the same program's final solid state, under the run tolerance
policy. It covers final-state topology, incidence, and the declared P0
measurements; it does not cover AST provenance, feature effects, selectors, or
pair relations. `In code:` `residual_sample.py`.

---

### Family task capacity

The estimated maximum number of tasks a CADEvolve program family can supply.
`In code:` `family_task_capacity`.

---

### Attempt budget

The number of task-definition construction attempts one fill request may spend
before accepted tasks are counted. The request's attempt budget is separate
from the run total `fill.max_total_attempts`. `In code:` `attempt_budget`.
`Distinct from:` the **Search budget**, which bounds cover expansion.

---

### Search budget

The maximum cover-search expansion a fill request may spend. A search budget
change is a `scope-constants` and `constructor_version` change, because it can
change an accepted definition. `In code:` `search_budget`.
`Distinct from:` the **Attempt budget**, which counts construction attempts.

---

### Probe success rate

The share of bounded-probe construction attempts that produced accepted task
definitions.

---

### dataset_generation

The code that builds the benchmark. `In code:` `generator/` for the Go pipeline
stages and `generator/python/cadqa_dataset_generator/` for the Python pipeline
stages.

---

### train_and_eval

The training and evaluation stack. The previous package was deleted on
2026-11-21 and is preserved by the tag
`before-deleting-the-old-generator-and-harness`; the stack is being rebuilt.

---

### Dataset file

The file holding the CAD-QA dataset rows (`release.parquet`); the
input/output contract between `dataset_generation` and `train_and_eval`.

---

### Harbor

The environment and runner used to evaluate cost-effective LLM models on the
benchmark.

### Answer-equivalent set

The entities still possible after the last task clue step. For a measurement
answer they must all produce the same answer; for an identity answer the set
holds exactly one entity. `In code:` `answer_equivalent_set`.

---

### Same answer

The comparison used for answer uniqueness: canonical equality at the release
precision (four significant figures), which is the same comparison the release
grader performs on the exact answers' projection. `In code:` `same_answer`.

---

### Evaluation material

The answer-free prompt-only view, the grader, and the submission contract needed
to score an LLM model on a release. The model-invocation runner is the separate
`eval/` tool (`EV-01`), not part of the dataset pipeline. Contract:
[`dataset/implementation/evaluation.md`](dataset/implementation/evaluation.md).

---

### Evaluation runner

The repository tool under `eval/` that runs one CAD-QA task set against an LLM
model in a fixed LLM harness mode, inside a sandbox, and writes the responses
files and the attempts ledger the study reads. `Distinct from:` the **Grader**,
the **LLM harness mode**, and **Harbor**. Contract:
[`eval/implementation/runner.md`](eval/implementation/runner.md).

---

### Evaluation trial

One `(task, LLM harness mode)` execution of the evaluation runner at one trial
index. The failure rule reads ten trials per cell. `In code:` `trial`.

---

### Evaluation cell

The attempts that share one LLM harness mode and one group of tasks on one of
the five task axes, or on one task. The failure rule is applied per cell.
`Distinct from:` a **Quota target**, which counts construction production.

---

### Evaluation attempt

One launch of an evaluation trial. An attempt is retried only on an
infrastructure failure; a model outcome ends it. `In code:` `Attempt`.

---

### Prompt-only view

The typed column projection of `release.parquet` that omits every answer column:
`task_id`, `split`, `prompt`, `prompt_sha256`, `answer_format`,
`answer_meaning`, and `answer_schema_version`. A serving artifact, not a release
file. `In code:` `PromptOnlyRow`.

---

### Grader

The deterministic program that parses a submitted answer under its
`answer_format` and compares it with the gold answer using `same_answer`. It
owns the score; it never calls an LLM model. `In code:` `evaluation.Grade`.

---

### Prompt identity

The fields that decide whether two definitions render one task: the CadQuery
program, target category, canonical task clue sequence, answer meaning, answer
format, and choice pool. Two definitions that agree on all of them keep one; a
group whose gold answers disagree is a `prompt_ambiguous` defect (`DS-REQ-35`).

---

## Don't say

A ratchet: entries are removed only when the term is engineered out of the docs
and code. A docs sweep replaces each don't-say usage with its Say term until the
checkers are green. A `(home)` annotation allows the token under that tree
(`generator/python`, `tools`, …), for identifiers documented as `In code:`; the
checker's `ALLOWLIST` exempts cross-cutting phrases. Enforced by
`tools/ci_cd/check_dont_say.py`.

| Don't say | Say | Why |
|---|---|---|
| source | CadQuery program | bare noun; "source" of what? |
| universe | valid-task set, or the named set | metaphor; name the set instead |
| source corpus | External dataset | unqualified; it is a dataset published outside CAD-QA |
| mix-format | Mixed training dataset | a blend, not a dataset; name it `mixed_dataset_<composition>` |
| mix-full | Mixed training dataset | a blend, not a dataset; name it `mixed_dataset_<composition>` |
| format_tool | emit_our_tool_call_format | old garbled Dataset role name |
| agent_trace | run_the_tool_call_loop | old garbled Dataset role name |
| reasoning_distill | preserve_general_math_and_code_reasoning | old name; it is general, not CAD, reasoning |
| rehearsal | the general tasks | there is no dedicated replay role; the general-task mix anchors prior ability |
| domain_code | expose_general_python_code | "domain" misleads; it is general Python |
| domain_3d | expose_cadquery_programs | "domain"/"prime" jargon |
| cadqa_hop | learn_the_cadqa_task | old garbled Dataset role name |
| eval_canary | evaluation dataset role | old name; evaluation roles are not yet named |
| imitate_general_reasoning_style | preserve_general_math_and_code_reasoning | earlier name; a preservation role, not style imitation |
| release tier (dataset, train_and_eval, tools) | Dataset release tier | garbled; which release? |
| snapshot | Shape snapshot | opaque |
| CAD ontology graph (dataset) | CAD graph | unqualified |
| ontology (bare) | CAD graph | generic/overloaded |
| selector (bare) | CadQuery selector | CadQuery-specific |
| workplane (bare) | CadQuery workplane | CadQuery-specific |
| profile (bare) | CadQuery profile | generic |
| material region (dataset) / void region (dataset) | CAD feature-added region / CAD feature-removed region | unclear |
| dataset row (dataset) | CAD-QA dataset row | which dataset? |
| public row / private row | CAD-QA dataset row prompt column set / CAD-QA dataset row answer column set | permission words; not separate rows |
| query program (dataset, train_and_eval, tools) | Gold query program | conflated with a general query |
| clause | Gold query predicate | wrong; not a logic clause |
| candidate set (dataset, train_and_eval, tools) | answer candidate set | unqualified |
| candidate trace (dataset, train_and_eval, tools) | answer candidate set trace | candidate to what? |
| hop count (dataset, train_and_eval) | Reasoning hop count | unqualified |
| difficulty bucket (dataset, train_and_eval, tools) | Difficulty tier | "bucket" imprecise |
| harness mode (dataset, train_and_eval, tools) | LLM harness mode | unqualified |
| closed-book | no_tools LLM harness / no access to CadQuery | overloaded: "no compute tools" vs "no access to CadQuery" |
| open-book | having access to CadQuery | bare antonym; name the access |
| verifier (bare) | Query verifier | unqualified |
| quarantine | Non-release-ready CAD-QA dataset row | imprecise |
| frozen | immutable | imprecise metaphor; name the state |
| rows artifact | Dataset file | "artifact" is vague; it is the dataset file |
| harness row | CAD-QA dataset row | same record after decoding; not a new concept |
| "intent" (as a doc) | PRD | "intent" is the concept, not the artifact |
| CAD ontology graph | CAD graph | the ontology word is redundant |
| CAD ontology node | CAD graph entity | the ontology word is redundant |
| ontology graph | CAD graph | unqualified |
| ontology node | CAD graph entity | unqualified |
| graph node / graph nodes | CAD graph entity / CAD graph entities | graph relation to CAD graph entity |
| graph edge | CAD graph relation | an edge is a CAD topology entity, not a graph link |
| CadQuery program operation trace | CadQuery program runtime extraction result | old extraction term |
| operation trace | CadQuery program runtime extraction result | old extraction term |
| execution result | CadQuery program runtime extraction result | sounds like one value, not an extraction result |
| static CadQuery model | CadQuery program AST extraction result | static is not the qualifier; AST is |
| static model | CadQuery program AST extraction result | static is not the qualifier; AST is |
| static schema | AST extraction schema | static is not the qualifier; AST is |
| static rejection | AST rejection | static is not the qualifier; AST is |
| static failure | AST rejection | static is not the qualifier; AST is |
| state-producing operation | solid state producing operation | solid state is what is produced |
| operation effect | CAD feature solid state effect delta | qualify the actor and the changed object |
| CAD feature effect delta | CAD feature solid state effect delta | qualify the changed object |
| entity fingerprint | CAD topology entity ID | fingerprint is an implementation detail |
| trace (bare) | CadQuery program runtime extraction result / agent training trace / answer candidate set trace | overloaded across concepts |
| model (bare) | CAD model / LLM model / base LLM model / LLM adapter / merged LLM model / typed model / typed models | geometry vs language model vs weights/adapter/served endpoint |
| node (bare) | CAD graph entity / code node | ambiguous between graph and code |
| stage (bare) | Training stage / pipeline stage | which stage? qualify it |
| surface (bare) | scope / interface | imprecise metaphor; name the scope or interface |
| RL-readiness gate | RL-readiness gate | "sampling of what?" |
| RL-readiness gate | RL-readiness gate | ambiguous |
| gate (bare) | RL-readiness gate / release gate / phase gate / quality gate / review gate / coverage gate / regression gate / stop gate / forgetting gate / format gate / evaluation gate / test gate / advancement gate / blocking gate / freeze gate / smoke gate / trust-audit gate | name which gate |
| review pack | dataset browser / dataset release task review ledger | the browser is the one review frontend; a sample is a view, not a tool |
| task browser | dataset browser | the tool is the dataset browser |
| band | RL-eligible pass rate / range | imprecise; name the RL-eligible pass rate, or the range |
| kind (bare) / kinds (bare) | predicate kind | raw noun; qualify it |
| type (bare) / types (bare) | CAD graph entity type / CAD graph relation type / clue type / answer format / measurement scope / LLM harness mode | raw noun; qualify it |
| entity id (in an answer) (dataset, train_and_eval, tools) | source variable | internal `entity_id` values must not leak into answers |
| "the pipeline" / "the object" / "the value" | name the concept | unspecific placeholder |
| first/last (as family semantics) | the sampled parameter | a rendering choice, not a permanent meaning |
| quota cell | Quota target | a count target, not a container of tasks |
| quota bucket | Quota target | "bucket" implies a container |
| cell target | Quota target count | target of what? |
| marginal quota | independent quota target | name the target, not the mathematical technique |
| release plan | Task quota plan | qualify the plan; the Dataset release is the output |
| sample budget | Construction attempt budget | budget of what? |
| probe yield | Probe success rate | "yield" is a metaphor |
| split target | Split task target | target of what count? |
| family capacity | Family task capacity | capacity for what? |
| step quota | Task reasoning step quota | quota for which step? |
| clue stratum / clue strata | clue reduction form | retired ladder; a clue has one clue type and one clue reduction form |
| clue form | clue reduction form | drops "operand"; a clue has a clue type and a clue reduction form |
| derivation steps | clue reduction form | counted internal work, not task reasoning steps |
| witness set | answer-equivalent set | 'witness' is constraint-solver jargon |
| separation margin | release precision | there is no margin; equality is canonical at the release precision |
| answer separation | answer equality | separation is the negation of the answer equality |
| specimen | prompt example | metaphor; not a CAD-QA term, and a physical test piece in CAD |

---

## Proposed additions

Terms the specs use that still need a definition; each is added only with owner
approval. task family · intended family · answer contract · answer spec ·
sampled parameters · evidence tier · prompt template · clue map · release-ready
· split / split group · geometry-critical · geometry-hop-positive · shortcut
resistance · answer dependency chain · stop gate · candidate label · source
variable · path point / path segment / edge endpoint · tool declaration · native
tool-call format · curriculum · compaction · held-out row · tool-valid ·
baseline · harness (the runner, distinct from **LLM harness mode**) · Harbor
task · slice (rc10 / release10k / clean-100) · tool-assisted upper bound ·
reference form · gold query (the task-construction oracle query, distinct from
**Gold query program**).

---

### Evaluation canary

The first five trials of an evaluation cell, used to decide whether the cell is
escalated to ten trials. `Distinct from:` an **Evaluation trial**, which is one
execution. Rule: [`report.md`](eval/implementation/report.md#21-canary-screen).
