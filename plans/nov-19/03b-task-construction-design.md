# 03b task construction — working design

**Status:** plan, 2026-11-19; revised 2026-11-27. Working design for `03b`; not
a specification. It records the construction picture and the clue reduction form
proposal from the 2026-11-19 discussion that the construction grammar was
written from. The 2026-11-27 revision follows the term rename and the module doc
split, and marks which proposals have landed.

**Canonical home:** `docs/dataset/implementation/pipeline/03-task-generation/`.
This plan is the working record; the module contract and its decisions are the
authority.

**Companion docs:** `plans/nov-19/dataset-kernel-known-issues.md` (KI-DS-REQ-01,
KI-DS-REQ-02, KI-DS-REQ-03),
`docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/README.md`
and its sub-documents, and `docs/dataset/requirements/task-structure.md`.

## Purpose

The canonical `03b` contract defines `TaskDefinition` fields, the clue predicate
schema, validity predicates, step accounting, canonical identity, attempt
budgets, and the construction algorithm. This plan records the working picture
and the milestone order that led there; it is not a second contract. The picture
is:

- a task is a path through a possible-answer set, not a filled template;
- the clue chain is the primary object, and the target and answer are the leaf;
- a clue is one narrowing statement, described by its clue type and by its
  clue reduction form;
- task construction is a local search, while quota filling is a global
  scheduler.

## The working picture: a decision tree over possible answers

For one CadQuery program and one state scope, a target category defines a
finite **possible-answer set**:

```text
possible_answers = all possible answers for target_category in state_scope
```

A clue is a typed predicate: for each possible answer it returns true, false,
or unknown. Applying a clue keeps only the answers for which it returns true:

```text
narrowed = {answer in possible_answers | clue(answer) is true}
```

A task is a sequence of clues followed by an answer step:

```text
possible_answers
  --clue_1--> narrowed_1
  --clue_2--> narrowed_2
  ...
  --clue_last--> final_set
  --task_answer_step--> answer
```

The constraints are:

- every clue strictly shrinks the set:
  `len(narrowed_after) < len(narrowed_before)`;
- the final set is answer-unique: every remaining possible answer produces the
  same answer at the stated precision;
- the answer step produces exactly one answer;
- the step count is the number of clues plus one when an answer step is
  needed.

This makes four properties fall out of one structure:

| Property | How it falls out |
|---|---|
| Task reasoning step count | The path length. |
| Clue order | The path order, constrained to broad-to-narrow and to dependency order. |
| Uniqueness | The final set has one answer value. |
| Multiple-choice choices | The set before the last clue, for an identity answer. |

The useful consequence: the engine does not need to enumerate tasks. It needs
to search for a path that ends in one answer.

## Pipeline shape

There are two different kinds of work:

```text
per program, parallel                         per dataset release, serial
──────────────────────                        ───────────────────────────
02c CadGraph
   │
   ▼
GraphIndex
   │
   ▼
TaskSynthesizer ──► valid TaskDefinition ──► QuotaScheduler ──► DeficitLedger
   │                     candidates              │
   │                                             ├── accept into plan
   ▼                                             └── record rejection
PossibleAnswerSet
ClueGenerator
ChainSearch
AnswerResolver
Validator
```

- The **TaskSynthesizer** is local. Given one graph and one quota target, it
  searches for valid tasks. It is pure, deterministic, and parallel per
  program.
- The **QuotaScheduler** is global. It decides which quota targets to fill,
  accepts or rejects task definitions, and updates the ledger. It is serial
  because it owns the release-level counts.

`GraphIndex` is the loaded `02c` graph; the other names are components inside
the single `03b` Go package, not separate packages. [Milestones](#milestones)
gives the package path and the milestone state.

The task quota plan is a shopping list: "I need 40 four-step face-area tasks,
at each step count a mix of clue reduction forms, and at least one `comparison`
clue with a `selected_in_earlier_clue` reference in the four-step bucket." The
synthesizer is a personal shopper per program. It does not enumerate the whole
task space.

This also explains why enumerate-and-cut is wrong: the plan is the constraint,
and the search is local.

## The core loop

For one quota target:

```text
possible_answers = possible_answers(graph, target_category, state_scope)

for each answer_entity in stable_order(possible_answers):
    wrong_answer_candidates = {
        candidate in possible_answers
        if not same_answer(answer(candidate), answer(answer_entity))
    }
    facts = true_facts(graph, answer_entity)   # predicates true of answer_entity
    chain = cover(wrong_answer_candidates, facts, target_step_count = task_reasoning_step_count - task_answer_step_count)
    if chain is empty: continue

    narrowed = apply(chain, possible_answers)
    if not answer_unique(narrowed): continue

    answer = resolve(narrowed, answer_meaning)
    definition = build(answer_entity, chain, answer, narrowed)
    if valid(definition): yield definition
```

Two details matter.

**`cover(wrong_answer_candidates, facts, target_step_count)` is a bounded
set-cover search.** Each fact has a precomputed set of possible answers it
selects, so applying a clue is a set intersection. A greedy cover gives the
shortest chain; a less greedy cover gives a longer chain. The target step count
is therefore a search parameter, not an outcome. If the plan asks for a
four-step task, the search looks for a three-clue cover plus the answer step. If
no such cover exists, the quota target is a deficit.

The cover target is the set of candidates whose answer differs from the witness
answer, not every other candidate. Candidates that remain and give the same
answer are the answer-equivalent set (`DS-REQ-15`); they are not wrong-answer
candidates. The through-hole example depends on this: two circular edges of
equal length are a valid final set.

One pass projects candidate answers once (`TG-11`): the canonical answer and its
`same_answer` group are computed per candidate row, so the witness loop and the
cover search read masks. Before a definition is accepted, definitions that share
a prompt identity are grouped; the group keeps one definition when the gold
answers agree and accepts none when they disagree (`DS-REQ-35`).

## Uniqueness

**`answer_unique(narrowed)` is not necessarily "one entity."** For a
measurement answer, two symmetric faces can both produce the same area; the
task is still answerable. The final set is then the
**`answer_equivalent_set`**: the entities still possible after the last clue,
which all produce the same answer at the stated precision. The answer evidence
records the whole set, because a record that named one entity would claim the
prompt had identified it uniquely. An identity answer is the special case
where the set holds exactly one entity.

### Where uniqueness is checked

Uniqueness is one predicate. The chain search uses it to decide when to stop;
validity uses it to accept or reject the task.

```text
answer_unique(narrowed) =
    every pair (a, b) in answer_equivalent_set satisfies same_answer(a, b)
```

`same_answer` is supplied by the answer meaning, so there is no second code path
and no mode flag. The consequences are placed where they belong:

| Place | What it decides | Keyed on |
|---|---|---|
| Chain search | when to stop adding clues | the uniqueness predicate |
| Validity | accept or reject the task | the equality relation |
| Answer evidence | what to record | the whole `answer_equivalent_set` |
| Multiple-choice pool | how choices are built | the answer format |
| Comparison clues | whether a measured difference is real | the stated precision |
| Release reporting | how much symmetry the corpus holds | the answer meaning |

Two consequences are easy to get wrong:

- **The search stops on `answer_unique`, never on `len(narrowed) == 1`.**
  Stopping at a singleton makes every task entity-unique by construction and
  silently removes the symmetric measurement tasks that the rule exists to keep.
- **The choice pool is keyed on the answer format, not on uniqueness.** An
  identity answer in multiple-choice format needs a singleton set, because a set
  of two cannot be expressed as one correct label. A numeric answer in
  multiple-choice format may keep a larger set.

### The equality relation

| Answer meaning | `same_answer(a, b)` | Priority |
|---|---|---|
| identity | `a` is `b` | P0 |
| volume, area, length, distance, angle | same canonical string at the stated precision | P0 |
| count | same integer | P0 |
| rank | same integer | P1 |
| membership | same label: inside, outside, or on the boundary | P0 |
| validity | same boolean | P2 |
| position | same point at the stated precision, component by component | P0 |
| extent | same minimum and maximum corner at the stated precision | P0 |
| CadQuery workplane state | same origin and frame at the stated precision | P1 |
| material change | same added and removed volume at the stated precision | P0 |
| topology change | same face, edge, and vertex counts, and the same changed set | P0 |

`same_answer` is the only comparison the build and the grader share. The
precision comes from the release scoring rule, not from a constant in the task
generator, so a task cannot be answer-unique at build time and ambiguous at
scoring time.

| Answer format | Precision used by `same_answer` |
|---|---|
| integer, count, rank | exact integer equality |
| number, coordinate, bounding box | canonical rounding at the stated precision, 4 significant figures by default |
| yes or no, membership, validity | label equality |
| structured object | componentwise under the same rules |

`Count` is P0; `Rank` and `CadQuery workplane state` are P1; `Validity` is P2.
The equality rules are the ones in
[`b-answer-semantics.md`](../../docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-equality);
the `DS-REQ-15` requirement that each meaning has one is satisfied there.

## Describing a clue

A clue is **one narrowing statement** and **one task clue step**. A task is a
chain of clues. The answer step is separate: it produces the answer, it does not
narrow.

"Stratified sampling" is reserved for dataset-level composition: splitting the
released tasks into subgroups and drawing from each in proportion to the target
population. It is not a property of one clue. The frequency target for a given
clue type is a **clue quota** or **clue share**, and it lives in `03a`.

### Two axes, one grammar

A clue has a subject, an optional reference, and a predicate:

```text
TaskClue = (clue_type, subject_binding, reference_binding | none, predicate)
```

- **`clue_type`** is what the clue asserts: property, relation, comparison,
  aggregation, or provenance. The five clue types are already defined in
  `requirements/task-structure.md`; this design does not add a sixth.
- **`clue_reduction_form`** is how the clue's reference set is reduced from the
  graph. It is a property of `reference_binding`, and it is absent when the clue
  has no reference. `DS-REQ-04` and `DS-REQ-29` own the term and the values;
  "clue operand form" is retired.

| Clue reduction form | The reference set is reduced by | Example |
|---|---|---|
| `filtered` | the entities of a category that satisfy one condition | "adjacent to a cylindrical face" |
| `selected_in_earlier_clue` | the set an earlier clue bound | "adjacent to the faces from clue 1" |
| `aggregated` | an extreme or rank over a set | "adjacent to the largest of the faces from clue 1" |
| `cross_state` | a before/after solid state pair | P2 only |

The two axes answer different questions — what is asserted, and what it is
asserted about — so they are orthogonal wherever a reference exists. They are
not freely combinable. `task-structure.md` §2.2 owns the grid and states the
combinations that cannot exist:

| Combination | Why it cannot exist |
|---|---|
| Property with any form | A property clue is about the target alone and has no reference. |
| Aggregation with `aggregated` | That is aggregation over an aggregate, and it is written as two clues. |
| `selected_in_earlier_clue` at step count 1 | It needs an earlier clue. |
| `cross_state` in P0 and P1 | P0 and P1 use the final state only (`DS-REQ-08`). |

The reference is a set, read existentially (`DS-REQ-29`); only the task target
binding resolves to exactly one entity. The support table observes which forms
the constructor produced, so a combination that cannot exist simply has no
supported value.

This also keeps the step count honest: one clue is one step regardless of how
many graph elements its evaluation reads. Resolving a reference, reading two
measurements, and comparing them is implementation cost inside one step, not
extra task reasoning steps.

### The generation lever

Clue reduction form is not only a classification. It is how the generator
populates the grid from the same graph facts, by changing how the reference set
is reduced:

- `relation` with a `filtered` reference: "the face is adjacent to a
  cylindrical face."
- `relation` with a `selected_in_earlier_clue` reference: "the face is adjacent
  to the faces from clue 1."
- `relation` with an `aggregated` reference: "the face is adjacent to the
  largest of the faces from clue 1."
- `comparison` with an `aggregated` reference: "the face has a larger area than
  every other face from clue 1."

The clue schema's `BindingRef` now carries `clue_reduction_form` and records the
set expression rather than a resolved entity (`DS-REQ-29`). The remaining
generation work is the aggregation and derived-measurement support that the
`aggregated` form needs, which is P1.

### The answer is not a separate ladder

The answer step has its own complexity, but it is already modelled by
`answer_meaning` in `requirements/task-structure.md`: identity, volume, area,
length, distance, angle, count, rank, membership, position, extent,
CadQuery workplane state, material change, topology change, and validity.

An earlier draft added a four-level `A0`–`A3` answer ladder on top of that. It
duplicated `answer_meaning` and had no precedent in the prior-art survey, so it
is dropped. The task description records `answer_meaning` directly.

### Task description

A task is described by:

```text
task_reasoning_step_count = number of task clue steps + (task answer step ? 1 : 0)
clue_reduction_form_profile = [(clue type, clue reduction form), ...]   # one per clue
answer_meaning = one of the answer meanings
```

The step count remains the chain length. The clue reduction form profile
describes each clue, and the form is absent for a clue with no reference. A
four-step task of four `property` clues is not the same benchmark item as a
two-step task of two `comparison` clues with `selected_in_earlier_clue`
references, even though neither number is a difficulty label.

`DS-REQ-19` settles the `DS-REQ-16` tension: step count is the length measure,
and clue reduction form is a descriptive per-clue breakdown, not a task label.
`DS-REQ-16` is unchanged. See `D10`.

## Worked example

Program:

```python
result = (
    cq.Workplane("XY").box(10, 20, 5).faces(">Z").workplane().circle(2).cutBlind(-2)
)
```

Task description: the original sketch was a four-step chain on the final solid,
with clue reduction form profile
`[(relation, filtered), (relation, filtered), (comparison, selected_in_earlier_clue)]`
and answer meaning length. The chain resolves to an edge; the answer is its
length, as a number. The sketch's counts are corrected below.

Initial possible-answer set: all edges of the final solid — the box edges plus
the two circular edges of the hole.

Bound answer entity: the top circular edge of the hole.

| Step | Clue | Set after | Clue type | Clue reduction form |
|---|---|---|---|---|
| 1 | The edge is adjacent to the top face of the box. | 5 edges | Relation | `filtered` |
| 2 | The edge is adjacent to the cylindrical face. | 2 circular edges | Relation | `filtered` |
| 3 | The edge has a larger z-coordinate than the other edge adjacent to the cylindrical face. | 1 edge | Comparison | `selected_in_earlier_clue` |
| Answer | Return the length. | `12.57` | none | answer meaning: length |

Each clue narrows. Clue 3 is a comparison whose reference is the other circular
edge left by clue 2, so its clue reduction form is
`selected_in_earlier_clue`, not `filtered`. The chain is broad-to-narrow. The
answer is `2πr` rounded to 4 significant figures. The answer evidence points to
the edge, the measurement, and the rule.

If the hole were a through-hole, both circular edges would have the same
length. Then:

- **entity-unique** would require clue 3, making a four-step task;
- **answer-unique** would stop after clue 2, because both remaining edges give
  `12.57`, so the `answer_equivalent_set` holds both of them and the task has
  three steps.

That is the first schema decision (`D1` below).

### Correction (2026-11-20)

The counts in the table above are not the BRep counts. The final solid has 15
edges, not 14: the cylindrical face carries a periodic seam edge in addition to
the two circular edges. The face touching the top of the axis-aligned bounding
box leaves five edges, and the cylindrical face leaves the one edge shared with
that face. Clue 3 is redundant: after clue 2 the answer is already unique, and
selecting the top of two equal-length circles would not change a length answer.
The valid P0 length task is two relation clues plus the length answer, so three
steps, with `clue_reduction_form_profile`
`[(relation, filtered), (relation, filtered)]`.

The fixed record is
`docs/dataset/implementation/pipeline/testing/golden/box-with-hole.json`. Its
format, counts, and comparison rules are in
`docs/dataset/implementation/pipeline/testing/golden/README.md`. The checked-in
record still spells the field `clue_operand_form` and the form `named` until
`03b` rebuilds it.

## Three uses of the clue reduction form profile

### 1. Generation and quotas

`clue_reduction_form` is a quota dimension (`DS-REQ-18`). In P0 it is
coverage-only: every form the support table marks supported at a step count must
appear there. P1 adds the balance range against the conditional release share.
The plan becomes "40 four-step tasks, at least one with a `comparison` clue
whose reference is `selected_in_earlier_clue`," not just "40 four-step tasks."
This prevents the generator from hitting the step-count mix with four `property`
clues.

### 2. Coverage and balance

Check coverage per clue reduction form for clues that carry a reference, not per
clue type alone. Otherwise a dataset can cover every clue type at `filtered`
references and claim coverage. The single task reasoning step support table is a
run artifact at `<run>/03a-allocate-task-quotas/support/support.parquet`, not a
release file (`TG-4`); it records which forms the constructor supported at each
step count and why not, including the combinations `task-structure.md` §2.2
rules out. The per-task profile keeps the clue type, so a
`(clue_type, clue_reduction_form)` breakdown stays derivable (`DS-REQ-19`).

### 3. Evaluation and splits

Report accuracy by `(task_reasoning_step_count, clue_reduction_form)` and by
`(task_reasoning_step_count, clue_type)`, not just by task reasoning step count.
An LLM model that fails `selected_in_earlier_clue` references is different from
one that fails long chains of `filtered` relations. Stratify the test split so
each reported cell has enough tasks to measure; otherwise the per-cell number is
noise.

The warmup subset should be one step with only `filtered` references, not just
one step. A one-step `aggregated` clue is not warmup.

## Construction strategy: supply-driven, capability-aware deficits

The default construction strategy is **supply-driven**. `03b` iterates
programs and builds natural clue chains from what each graph actually has. The
clue chain is still the primary object and the target and answer are the leaf,
but the selection is local: the program supplies the facts, and the chain grows
from them.

A full demand-driven planner was considered and rejected. It would have
specified a task cell up front, queried a capability index for programs that
can support it, and synthesized into the cell. The reasons to reject it:

- the program capability census needs the graph, but `01b` selects the pool
  before `02` builds graphs; a pre-selection census reverses pipeline stage
  order or forces a larger execution pass;
- a capability in the pool is not a constructed task, so the guarantee is
  necessary but not sufficient;
- a pool-level guarantee crowds the 1,500-program budget with tag reservations
  and can conflict with the two-programs-per-family cap;
- the fallback concentrates forced, unnatural tasks in the rarest cells,
  exactly where review is hardest.

What remains is a **capability-aware deficit loop**:

1. `01b` stays metadata-based.
2. `03a` derives a `ProgramCapabilityCensus` from the graph and stores the
   per-program entry in `program_census` and the union per family in
   `family_profiles`: available target categories, clue constructors, supported
   clue reduction forms per clue type, measurement kinds, relation kinds, answer
   meanings, maximum task reasoning step count, and entity counts. The census is
   a function, not an artifact, and `02c` does not emit it (`TG-9`).
3. `03b` is supply-driven by default.
4. `03a` and `03c` use the census for deficits. When a quota target is
   underfilled, query the census for capable programs and request supplemental
   programs through the existing slow loop.
5. A cell-level demand query is a last resort. It carries a `forced` flag and
   a naturalness check, and a miss is recorded rather than forced.

This preserves pipeline stage order, keeps task construction natural, and
confines the demand logic to the deficit path where it belongs. Construction
itself is one pass per program and plan revision, budgeted per `(family, task
reasoning step count)` (`TG-10`).

## Open decisions

Each decision is written so it can be answered on its own. The recommendation is
a default, not a ruling, and the ID is stable so other documents can refer to
it.

Accepted decisions move to the document that owns their scope and are marked
here with their record ID: requirements decisions to
`docs/dataset/requirements/decisions.md` (`DS-REQ-*`), implementation decisions
that span more than one pipeline stage to
`docs/dataset/implementation/decisions.md` (`DS-ADR-*`), and module decisions to
`docs/dataset/implementation/pipeline/03-task-generation/decisions.md` (`TG-*`).
The clue reduction form model is `DS-REQ-04` and `DS-REQ-29`, answer uniqueness
is `DS-REQ-15`, the construction strategy is `TG-6` revised by `TG-9`, and state
scope is `DS-REQ-08`.

### 1. `D1` — What is the equality relation for answer uniqueness?

Accepted as `DS-REQ-15`.

Options: entity identity for every answer meaning, or an equality relation
chosen per answer meaning. Recommendation: per answer meaning, as the table in
"The equality relation" above defines. Identity answers use entity identity, so
a singleton falls out of the general rule rather than being a separate mode.
Numeric answers compare canonical strings at the stated precision; label
answers compare labels.

Blocks: `TaskDefinition.answer_evidence`, the `answer_equivalent_set` field,
and the validity predicate in `03b`.

### 2. `D2` — Which solid states can a task refer to?

Accepted as `DS-REQ-08`.

Options: the final state only, the final state plus one named intermediate
state, or a before/after pair. Recommendation: the final state only in P0. A
named intermediate state arrives in P1, and before/after pairs arrive in P2. The
change answer meanings are P0: they read the bound operation's recorded delta
and need no second state; only an answer that compares two states waits for P2.

The state is bound before the clue chain starts and is named in the user prompt.
A clue cannot introduce it: the possible-answer set must exist before
the first clue is applied, and a scoping clue would spend a task reasoning step
on something that does not narrow.

Blocks: `TaskDefinition.state_scope`, question templates, and the
possible-answer set.

### 3. `D3` — How is a clue evaluated when a measurement is missing?

Withdrawn 2026-11-20.

The question assumed a template-driven search, where a clue sentence is
generated first and evaluated afterwards. The construction design enumerates
facts from the graph, and each fact carries the extension it selects, so an
unsupported predicate is never attempted and there is no inapplicable clue to
evaluate. What remains is graph completeness, which is a graph-contract rule
rather than a clue-evaluation rule, and it is in
`requirements/graph-content.md` section 4.1: a per-entity measurement is total
over its scope, and a pair row exists only inside the pair emission rule.
`MC-36` is closed by that section.

### 4. `D4` — When do two candidate answers count as different?

Folded into `DS-REQ-15` on 2026-11-20.

The question assumed a margin: a distance between two values that the task
generator chooses. There is no margin. `same_answer` is canonical equality at
the answer's stated precision, and a different answer is its negation. Answer
uniqueness is the absence of a different answer among the remaining candidates.

The precision is the release scoring rule, so build-time uniqueness and
grader-time acceptance cannot disagree. A comparison clue uses the same
precision to decide whether a measured difference is real rather than float
noise.

### 5. `D5` — How are clues ordered?

Accepted as `TG-7`.

Canonical order. Dependency order first, then broad-to-narrow: the size of the
narrowed set, descending, with a stable hash as the tie-break. This order is
identity-bearing and is the one validity checks.

Presentation order. The prompt may reorder clues within the dependency
constraints. P0 renders the canonical order; P1 may render a seeded permutation
recorded as the render seed, with clue wording that uses presentation positions.
The multiple-choice pool stays the canonical penultimate set.

The split matters because strict narrowing is order-dependent: a clue that
narrows in canonical order may not narrow at its presentation position. Validity
is therefore checked in canonical order only.

### 6. `D6` — Must every clue be necessary?

Accepted as `TG-1`; the requirement is `DS-REQ-34`.

Options: each clue may leave one answer; every clue must be necessary; every
non-final clue must leave at least `k` answers.

Recommendation: every clue must be necessary. Removing it must leave at least
two distinct answers, or change the answer. A clue that can be removed without
losing answer uniqueness is decoration, even if the chain still narrows at every
step.

Why the weaker rules fail: "at least two distinct answers remain after every
non-final clue" constrains only where the chain ends. A middle clue can be
redundant while every non-final step still leaves two answers. The necessity
test catches that.

Continuous answers: distinct answers are compared with `same_answer` at the
stated precision, so continuous values are handled canonically. In practice each
clue must remove at least one candidate that no other clue removes, so long
chains over continuous answers need an answer candidate set that shrinks
gradually.
Continuous-answer tasks are therefore shorter on average than identity tasks,
and the step-count quota is an upper bound.

Blocks: task quality, step count, and the choice pool.

### 7. `D7` — Where do the choices come from, and what happens below the floor?

Accepted as `TG-8`.

Count, labels, uniqueness, leakage, and ordering are already fixed by
`prompt-content.md` section 5 and PRD Q2: at least five choices, with seven as
the goal.

Recommendation: identity answers draw options from the penultimate answer
candidate set — the entities the last clue discriminated between. Numeric
answers draw options from the distinct answers of that set, so the options are
comparable numbers. Below five real options, the task is rejected; options are
never padded.

Blocks: the `03b` choice pool and `04` rendering.

### 8. `D8` — In what order are quota targets filled, and when is a task accepted?

Accepted as `TG-2`.

Options: per-target greedy in plan order; priority order with the scarcest
target first; global selection over the whole plan.

Recommendation: fill targets in the `03a` priority order — coverage, then
balance, then volume — and within a tier process the scarcest targets first,
where scarcity is the number of active programs whose graph can support the
target. A task is accepted when it fills an unfilled target and does not push
any cell past its maximum. An acceptance that would overfill is rejected and
recorded.

`03a` defines the priority tiers — coverage, then balance, then volume — and the
minimum, target count, and maximum for each target, but not the fill order or
the acceptance rule for one task that affects several targets.

Blocks: quota filling, overfill handling, and deficits.

### 9. `D9` — Is clue reduction form a coverage dimension, a balance dimension, or both?

Accepted as `DS-REQ-18`.

Options: coverage only; coverage and balance; neither.

Coverage requires a supported value to appear at all. Balance requires its share
at a task reasoning step count to stay within half to twice the conditional
release share. Clue reduction forms are unevenly available:
`selected_in_earlier_clue` needs an earlier clue, `cross_state` waits for P2, a
property clue has no form, and `aggregation` with `aggregated` is two clues
(`task-structure.md` §2.2).

Recommendation: coverage only in P0, balance in P1 (`DS-REQ-18`). A balance
range at a step count where a form cannot exist would either be vacuous or force
invalid tasks, and a P0 release could concentrate one form; P1 balance is the
correction.

Blocks: coverage, balance, and the support table.

### 10. `D10` — What role does clue reduction form play in reporting?

Accepted as `DS-REQ-19`.

Options: none, step count only; a coverage dimension; a difficulty axis.

Recommendation: a coverage dimension and a per-task descriptive breakdown, not a
difficulty axis. `DS-REQ-16` stays intact: task reasoning step count remains the
length measure, and clue reduction form is descriptive.

The release reports aggregate coverage per step count, and the per-task
`clue_reduction_form_profile` stays in the definition. Benchmark results may
name the step counts and clue reduction forms they cover, without ranking tasks
by clue reduction form.

Blocks: PRD section 6, R-8, R-9, and benchmark reporting.

### 11. `D11` — What is the construction strategy?

Accepted as `TG-6`; revised by `TG-9` (the census is derived, not emitted) and
`TG-10` (one pass per program, budgeted per family and task reasoning step
count).

Options: supply-driven, full demand-driven, or supply-driven with
capability-aware deficits. Recommendation: supply-driven with capability-aware
deficits. The reasons are recorded in the construction strategy section above.

Blocks: `01b`, `03a`, `03b`, and `03c`.

## Applied changes and current owners

The table records what this plan proposed and where each item now lives. A row
marked Done is settled in the named document; that document, not this plan, is
the authority. A row marked Outstanding is still implementation or doc work.

| Change | Owner | Status |
|---|---|---|
| Clue grammar, the clue type × clue reduction form grid, and the combinations that cannot exist | `requirements/task-structure.md` §2.2, `requirements/terminology.md` | Done |
| `clue_reduction_form` on `TaskClue`; `clue_reduction_form_profile` and `state_scope` on `TaskDefinition`; `answer_equivalent_set` in answer evidence; `answer_unique` over that set; `answer_meaning` instead of an answer ladder | `03b` | Done |
| A singleton `answer_equivalent_set` for an identity answer in multiple-choice format | `04`, `DS-REQ-15` | Done |
| Clue reduction form as a P0 coverage dimension at each step count; balance in P1 | `03a`, `DS-REQ-18` | Done |
| One task reasoning step support table as a run artifact (`support/support.parquet`), not a release file | `03a`, `TG-4` | Done |
| `clue_reduction_form_profile` on the release table | release contract, `04` | Done |
| Per-clue reduction form coverage; the per-task profile keeps the clue type, so the pair breakdown is derivable | `05`, `DS-REQ-19` | Done |
| The capability census is derived from the graph, not emitted by `02c`, and stored in `TaskQuotaPlan` | `03a`, `TG-9` | Done |
| Census used to allocate quota targets and resolve deficits, not to pre-select the pool | `03a`, `03c` | Done |
| A `capability_deficit` reason and a supplemental-program request path | `03c`, `TG-6` | Done |
| Supply-driven construction as the default; a cell-level demand query only as a forced fallback | `03b` | Done |
| `DS-REQ-04` and `DS-REQ-29`: one clue is one narrowing statement, described by clue type and clue reduction form; the reference is a set; neither is a task label | `requirements/decisions.md` | Done |
| State that every benchmark result names the step counts and clue reduction forms it covers | PRD R-15, `DS-REQ-19` | Outstanding: step counts are required; naming clue reduction forms is permitted, not required |

## Milestones

These are `03b-M1`–`03b-M5`: milestones local to `03b`. They are not project
phases and not `P0` work items. The build order, and where each of these lands,
is
[`plans/nov-21/dataset-implementation-plan.md`](../../plans/nov-21/dataset-implementation-plan.md#p0-work-list).

| Milestone | State | Lands in |
|---|---|---|
| `03b-M1` plumbing | landed 2026-11-27 | `P0-W2` |
| `03b-M2` clue search | next | `P0-W4a` |
| `03b-M3` full vocabulary | planned | `P0-W4b` |
| `03b-M4` scheduler | planned | `P0-W4b` → `P0-W5` |
| `03b-M5` first release | planned | `P0-W6b`/`P0-W6c` → `P0-W7` |

All five land in one Go package,
`generator/internal/stages/03-task-generation/03b-construct-task-definitions/`
(package `construct_task_definitions`). `TaskSynthesizer`, `PossibleAnswerSet`,
`ClueGenerator`, `ChainSearch`, `AnswerResolver`, and `Validator` in the diagram
above are components of that package, not separate packages. Read the canonical
contract in
[`03b-construct-task-definitions/README.md`](../../docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/README.md)
and its sub-documents before changing the package; this plan supplies the
milestone order, not a second contract.

**`03b-M1` — plumbing (landed 2026-11-27).** One program, final solid state,
target = solid state, answer = volume, format = number, one step. This proves
graph → possible answers → answer resolver → `TaskDefinition` → render → release
row. No clue search yet. The constructor version is `03b-m1-v1`; the proof is
`generator/internal/run/end_to_end_test.go`, and there is no golden record at
this milestone.

**`03b-M2` — clue search.** Target = solid state, face, or edge; answer =
volume, area, or length; two to three steps. Property and relation clues only.
Build the narrowing record, the uniqueness check, and the multiple-choice pool
from the penultimate set. The committed record is
[`testing/golden/box-with-hole.json`](../../docs/dataset/implementation/pipeline/testing/golden/box-with-hole.json),
an edge/length task rebuilt under the current field names. The remaining M2
records are a `P0-W4a` work item.

**`03b-M3` — full vocabulary.** The remaining P0 vocabulary from the
[P0 vocabulary matrix](../../docs/dataset/requirements/views/p0-task-vocabulary.md):
comparison, provenance, distance, angle, region, identity with a multiple-choice
answer, `selected_in_earlier_clue`, the feature, vertex, CadQuery profile, and
region targets, and task reasoning step counts 4 and 5. Aggregation is P1, as
are CadQuery workplane and scalar value targets (`DS-REQ-42`). This is where the
graph must supply the primitives.

**`03b-M4` — scheduler.** Quota-aware construction, coverage and balance,
multiple-choice availability, deficits. This is where `03b` meets `03a` and
`03c`.

**`03b-M5` — first release.** Every P0 row in `graph-content.md` and
`task-structure.md` is constructed, validated, and exported, and coverage and
balance pass for the implemented scope. This is the release the thesis claim
rests on.

**P1 work.** Steps six through ten ship behind the 6–10 release gate
(`DS-REQ-16`, `DS-REQ-26`); clue reduction form gains its balance range
(`DS-REQ-18`), and the `shortcut_resistance` quality gate runs (`TG-12`).
**P2 work.** Near-miss choices (`DS-REQ-25`) and arbitrary control flow. Neither
is a `03b` milestone, and neither may delay the first release.

Each milestone from `03b-M2` gets a golden narrowing record, a property test
(every accepted task is answer-unique, every clue narrows, every clue is true of
all final possible answers), a replay test, and one end-to-end test. They are Go
tests beside the package; the end-to-end test runs in `generator/internal/run/`.
`03b-M1` has no clue to narrow; its proof is the end-to-end row and the
canonical-answer unit test beside the package.

## Deferred

**Noise (breadth without a decision).** Deferred to P2. The idea is a distractor
that adds search space without adding a task reasoning step, but it has no
operational definition yet. The two observable pieces are already governed:
redundant clues by `TG-1`, wrong choices by `DS-REQ-25`. A future proxy is the
initial answer candidate count, recorded descriptively rather than used as a
label.

Reopen when review finds tasks that are hard for reasons the step count does not
explain, or when two tasks with the same step count have very different solve
rates.

## Next

All construction decisions are settled. `D1`, `D2`, `D5`, `D6`, `D7`, `D8`,
`D9`, `D10`, and `D11` are recorded as decisions, `D3` was withdrawn into graph
completeness, and `D4` was folded into `DS-REQ-15`. The algorithm is written in
`03-task-generation/03b-construct-task-definitions/a-construction.md`, the clue
contract is in the `03b` README and `a-construction.md`, and the program
capability census is in
`03-task-generation/algorithm/program-capability-census.md`. The box-and-hole
example is the first golden record; its fixed form and corrected counts are in
`docs/dataset/implementation/pipeline/testing/golden/box-with-hole.json`, and
the record format is in
`docs/dataset/implementation/pipeline/testing/golden/README.md`.

`03b-M1` has landed; `03b-M2` is the next construction work. The concern that
the vocabulary may be growing without a stopping rule is recorded in
`plans/nov-20/vocabulary-scope-risk.md`. Its mitigation is to build the plumbing
milestone first and keep the release scope at P0, as the PRD defines it.

## References

- `docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/README.md`
- `docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md`
- `docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md`
- `docs/dataset/implementation/pipeline/03-task-generation/decisions.md`
- `docs/dataset/implementation/pipeline/03-task-generation/algorithm/program-capability-census.md`
- `docs/dataset/implementation/pipeline/testing/golden/README.md`
- `docs/dataset/requirements/task-structure.md`
- `docs/dataset/requirements/graph-content.md`
- `docs/dataset/implementation/task-step-support.md`
- `plans/nov-19/dataset-kernel-known-issues.md`
