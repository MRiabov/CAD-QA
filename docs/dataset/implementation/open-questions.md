# Open questions

**Status:** ephemeral centralized inventory, 2026-10-22; expanded 2026-11-29;
task-structure Q6 closed 2026-11-30; Q9 opened 2026-11-30; three
submission-scope questions and the ordered-chain contract question opened
2026-12-01.
The owning document is authoritative; this file mirrors every unresolved
question so the whole set can be reviewed in one place. Each entry carries
enough context to answer the question without opening every other doc: what is
already settled around it, why it is still open, what each reading would cost,
what a resolution must settle, and what is blocked until it is answered. The
owning doc keeps the full contract and the resolution; if this file and the
owning doc disagree, the owning doc wins. When a question is resolved, record
the resolution in the owning doc and remove the entry here. Absent contracts
are tracked separately in [`missing-contracts.md`](missing-contracts.md).

On 2026-11-29 the three `task-structure.md` bullets were labelled Q6–Q8 in that
doc, so this inventory can cite stable labels. The scalar-target row was
removed: `task-structure.md` Q2 resolved it on 2026-11-25 — a P0 value answer
records the entity, and a scalar target is P1 (`DS-REQ-42`).

## Index

| Owner | ID | Priority | Blocks | Open question |
|---|---|---|---|---|
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q9 | P0 | `04` target wording and the naming validity of 1,052 0-clue rows | Must a 0-clue task name its target by a condition in the question? |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q7 | P1 | The P1 provenance clue copy and feature-identity tasks | May a provenance clue point at a second set, or is it always one operation or CadQuery profile? |
| [`03b/b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#open-questions) | Q1 | P1 | A P1 change to identity option descriptions | Should an identity option's description expand from its centroid when the centroid is ambiguous? |
| [`02a`](pipeline/02a-extract-cadquery-ast.md#open-questions) | — | P2 | `P2-W2` and every P-tier expansion | Should P2 support arbitrary Python control flow in P-tier programs, or keep the canonical-flat restriction and reject non-flat programs? |
| [`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions) | Q6 | P2 | `P2-W1` only | How are plausible, deterministic near-miss choices generated and validated? |
| [`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions) | Q7 | P2 | The dev-run cost of a fully reused `03b` pass | Does a fully reused `03b` part still pay the `02c` part decode, and should the pass probe its dev entries before decoding? |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q8 | P2 | `P2-W6`, cross-kernel vertex stability, and the meaning of a vertex task's candidate counts | Is a target vertex a geometric corner or any B-rep vertex, and how should the prompt define it? |
| [`dataset-implementation-plan.md`](../../../plans/nov/21/dataset-implementation-plan.md#p1-work-list) | — | P1 | Nothing scheduled; decides whether R-16 stays a P1 requirement | Is `P1-W2` withdrawn or moved to `P2` now that no transfer evaluation is run? |
| [`PRD.md`](../requirements/PRD.md#priorities) | — | P1 | The PRD's P0 rationale and the development plan's goal sentence | Does the PRD keep the training claim as the P0 rationale now that no LLM model is trained? |
| [`release-checks.md`](pipeline/05-validate-and-export-release/release-checks.md) | — | P1 | The 2026-12-04 export gate | Are the P1 balance bounds `enforced` or `reported` for the submission? |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q3 | P1 | `P1-W7` and the 7–10 tiers | What is the contract for an ordered chain that narrows a set which is not the target? |

## P0

### task-structure Q9 — Target condition in a 0-clue question

**Owner:**
[`task-structure.md` §8](../requirements/task-structure.md#8-open-questions) ·
**Priority:** P0 · **Blocks:** `04` target wording, the naming validity of
1,052 0-clue rows in `run0002`, and `unimplemented-fixes.md` UF-1 and UF-2.

**Question.** Must a 0-clue task name its target by a condition in the
question, or is the target shell enough when the category resolves to one
entity?

**What is settled.**

- The 2026-11-29 target-condition rule says a target carries a condition, a
  category with one member is not a reference, and a 0-clue task carries the
  condition in the question (`task-structure.md` §2.1).
- `reference-forms.md` projects it: `the circular CadQuery profile`, not
  `the target CadQuery profile`.
- `prompt-content.md` §3 and `DS-REQ-06` still say the question does not
  contain a condition and does not narrow. The two statements contradict.
- The code follows the older statement: `04` renders `the target <category>`
  for every 0-clue task. `run0002` has 1,052 0-clue rows that are not CadQuery
  profile tasks: 1,028 solid-state count, 22 region position, one face area,
  and one edge position
  (`docs/experiments/2026-11-30-zero-clue-task-audit.md`).
- The 0-clue CadQuery profile area task was rejected on 2026-11-30 for a
  different reason: its construction-only answer is a shortcut.

**Why it is still open.** The owner deferred the decision on 2026-11-30. Two
readings:

- **Keep the condition rule.** Implement it in `04` and the templates, reject a
  0-clue task whose category has several candidates and no condition, and
  settle the `the final solid state` wording (UF-1, UF-2). Cost: a renderer and
  prompt-version change, and a rejection path for the 1,028 count rows until
  the wording lands.
- **Withdraw it.** Record the shell `the target <category>` as the contract and
  rely on the candidate set and the state scope to make the target unique.
  Cost: 1,052 prompts continue to say "target" without a condition; the
  singleton face and edge rows read as unique by elimination, and the 1,028
  solid-state rows do not say which of 2–76 states is meant.

**What a resolution must settle.**

- whether the question states a condition at all;
- if yes, which categories have a condition phrase and which keep the shell;
- how a 0-clue task whose category has several candidates is handled;
- whether `the final solid state` replaces `the target solid state`;
- which of `prompt-content.md` §3 or `task-structure.md` §2.1 is authoritative.

**To close it.** Decide in `task-structure.md` §2.1, align `prompt-content.md`
§3 and `DS-REQ-06`, implement or withdraw UF-1 and UF-2, regenerate the
release, then delete this entry.

## P1

### task-structure Q7 — Provenance reference

**Owner:**
[`task-structure.md` §8](../requirements/task-structure.md#8-open-questions) ·
**Priority:** P1 · **Blocks:** the P1 provenance clue copy and feature-identity
tasks.

**Question.** May a provenance clue point at a second set, or is it always one
operation or CadQuery profile?

**What is settled.**

- Provenance is a P1 clue type (`DS-REQ-43`): "The target was created by the
  `<operation>`" or "The target uses the `<CadQuery profile>`".
- The graph relations are `creates` Operation → Feature and `uses` Feature →
  CadQuery profile; there is no creating operation on a face, edge, or vertex
  (`graph-content.md` §3.1, `DS-REQ-43`).
- Feature is a P1 target category.
- A clue that names a reference also binds it: the bound set may be read by a
  pair answer, never becomes a target, and is never narrowed by a later clue
  (`task-structure.md` Q3, resolved 2026-11-27).
- The current clue strings name one operation or one CadQuery profile, not a
  set, and provenance has no reduction form.

**Why it is still open.** The two readings differ in what they require, not
just in wording.

- **Always one operation or CadQuery profile.** Provenance narrows feature
  targets by a categorical fact, has no reduction form and no bound set, and
  needs no graph change. Its weakness is that the creating operation is read
  from the program, not the shape, so the clue is close to reading
  comprehension; `DS-REQ-43` keeps it P1 and pairs it with a geometric clue.
- **May name a second set**, such as "the operation that created the faces from
  clue 2". This needs a reference set, a reduction form for provenance, a
  phrase for the set, and a creating-operation relation on the entities of
  that set. Today `creates` reaches features and solid states, not faces,
  edges, or vertices, so the relation has to be added by extraction or
  derived. Q3 does not forbid this reading: Q3 forbids narrowing a second set,
  and a read-only named set is not a target.

**What a resolution must settle.** Whether provenance has a set reference at
all; if it does, which categories a set may hold, its phrase, its reduction
form, and whether the existing existential reading covers a set with several
creating operations; if it does not, that provenance stays single-valued with
no reduction form and no bound set.

**To close it.** Decide in `task-structure.md` §2.2. If a set is allowed,
extend `graph-content.md` §3.1 and the extraction contract with the creating
operation on that category, add the phrase to `views/clue-list.md` and
`views/reference-forms.md`, and record the decision beside `DS-REQ-43`. If not,
record that provenance is single-valued and close Q7 with that answer. Then
delete this entry.

### 03b/b-answer-semantics Q1 — Identity description expansion

**Owner:**
[`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#open-questions)
· **Priority:** P1 · **Blocks:** any P1 change to identity option descriptions.

**Question.** Should an identity option's description expand from its centroid
when the centroid is ambiguous?

**What is settled.**

- P0 describes an identity option by the candidate entity's `centroid` at the
  stated coordinate precision; a pool whose entries share a centroid is rejected
  (`choice_pool_valid`).
- The 2026-11-29 review measured 22 concentric-edge pools and one CadQuery
  profile without a centroid, 2.4% of identity rows, and the owner accepted the
  rejection at P0.
- A single centroid is the strongest single identifier available: a 3D point at
  four significant figures, measured for every P0 identity category except the
  CadQuery profile.

**Why it is still open.** A repeated centroid could be disambiguated by one
extra property, for example the radius or length of a concentric circular edge,
but that reintroduces a property selector for a small share of rows. The owner
leans to keeping the centroid-only identifier; whether P1 should ever add the
extra property is not decided.

**What a resolution must settle.** Whether P1 keeps the centroid-only
identifier; if not, which single extra property is admissible, whether it
replaces the centroid or is a conjunction, and how the pool check treats a
missing extra property.

**To close it.** Decide in `b-answer-semantics.md` §Multiple-choice choices,
then update the `04` step doc, `prompt-templates.md`, and the test contract, and
delete this entry.

### P1-W2 disposition after the dataset-only scope change

**Owner:**
[`dataset-implementation-plan.md`](../../../plans/nov/21/dataset-implementation-plan.md#p1-work-list)
· **Priority:** P1 · **Blocks:** nothing scheduled; decides whether R-16 stays a
P1 requirement.

**Question.** Is `P1-W2` withdrawn, or moved to `P2`, now that the project runs
no transfer evaluation?

**What is settled.**

- `P1-W2` builds the external benchmark program set and the transfer overlap
  audit (`MC-49`, `DS-ADR-19`); R-16 exists to keep a transfer evaluation
  uncontaminated.
- On 2026-12-01 the owner recorded that no LLM model is trained and no transfer
  evaluation is run, so the check has no consumer and R-16 protects nothing.
- The item keeps its code in the plan; the 2026-11-27 `DS-ADR-19` already moved
  the check out of P0, so nothing shipped depends on it.

**What a resolution must settle.** Whether R-16 is withdrawn as a requirement
or stays as a P1 requirement for a future transfer study; if it stays, whether
its artifact (`ExternalBenchmarkProgramSet`) is still priced or left unbuilt.

**To close it.** Record the answer beside R-16 in
[`PRD.md` §7.3](../requirements/PRD.md#73-splits-and-reuse) and in the
plan's P1 work list, then delete this entry. Moving the item to `P2` is the
reading that keeps the code reachable.

### PRD rationale after the dataset-only scope change

**Owner:**
[`PRD.md`](../requirements/PRD.md#priorities) · **Priority:** P1 · **Blocks:**
the PRD's P0 rationale and the development plan's goal sentence.

**Question.** Does the PRD keep "without it, the dataset cannot support the
primary no-kernel training and evaluation claim" as the P0 rationale now that
no LLM model is trained?

**What is settled.**

- The PRD priority table gives P0 that rationale, and
  [`development-plan.md`](../../development-plan.md#goal) still states the
  training and transfer goals.
- The owner recorded on 2026-12-01 that the deliverable is the dataset
  submission and that no training or transfer evaluation happens
  ([`development-plan.md` §Current scope](../../development-plan.md#current-scope-2026-12-01)).
- The release requirements themselves (task correctness, coverage, review,
  reproduction) do not depend on the training claim; only the rationale and the
  thesis framing change.

**What a resolution must settle.** Whether P0's rationale becomes "required for
the benchmark release" with the training claim retained as future work, or
whether the research goal is removed from the PRD and development plan
entirely. The first keeps the documents honest about the plan; the second
deletes the programme, which the owner has not decided.

**To close it.** Edit the priority table and the goal sentence, then delete this
entry.

### P1 balance bounds: enforced or reported

**Owner:**
[`release-checks.md`](pipeline/05-validate-and-export-release/release-checks.md)
· **Priority:** P1 · **Blocks:** the 2026-12-04 export gate.

**Question.** For the submission, do the P1 balance bounds block the export, or
are they reported?

**What is settled.**

- `P1-W3` adds the P1 bounds: no CAD model above 1%, no clue type above 25%,
  answer-meaning shares, at least 1,000 distinct answers (`PRD` §10, R-11,
  R-12).
- `05` gives every check a disposition: `enforced` blocks until the owner
  accepts the miss into `known_misses`, `reported` records a non-blocking miss,
  and `deferred` reports no outcome.
- A `reported` miss is not a known miss, because there is nothing to accept.

**What a resolution must settle.** One disposition per bound. `enforced` makes
the submission wait for a clean balance or a written acceptance; `reported`
publishes the imbalance in the card and lets the export proceed. The submission
date makes this the difference between a blocked export and a release with a
recorded limitation.

**To close it.** Set the disposition in `release-checks.md` and
`generator/config/release-checks.yaml`, then delete this entry.

### task-structure Q3 — Ordered chain contract

**Owner:**
[`task-structure.md` §9](../requirements/task-structure.md#8-open-questions) ·
**Priority:** P1 · **Blocks:** `P1-W7` and the 7–10 tiers.

**Question.** What is the contract for an ordered chain: which phrase names a
set that is not the target, what binds it, and how does a later clue refer to
the set the earlier clue left?

**What is settled.**

- Q3 resolved P0 to one target and one bound reference: a clue's reference set
  is bound by that clue, no later clue narrows it, and it never becomes a
  target (`task-structure.md` §9).
- The two-set join stays P1 or P2: it needs a step that narrows a set which is
  not the target, and that step is still undecided.
- `task-structure.md` §2.2 already names the shape: a chain is an ordered
  sequence of relation task clues, each one clue and one step, not a clue type.
- The 2026-12-01 P1 dev run planned and built steps 1–6 only and produced no
  7-step definition at any search budget, because a relation chain stops after
  one hop and same-axis positional facts subsume each other.

**What a resolution must settle.** The phrase for the intermediate set, whether
it is bound by clue id, whether a later clue or an answer may read it, and how
narrowing and necessity (`DS-REQ-34`) are checked across the chain. It must also
say whether the intermediate set is a second target or a bound reference
extended to be narrowable; that answer decides whether a chain is one task or a
new task shape.

**To close it.** Write the contract in `task-structure.md` §2.2 and §9, add the
phrase and binding to `prompt-content.md`, construct one 7-step task on the dev
sample, record it in the support table, then delete this entry. `P1-W7` is the
work item.

## P2

### 02a — Arbitrary control flow in P-tier programs

**Owner:** [`02a`](pipeline/02a-extract-cadquery-ast.md#open-questions) ·
**Priority:** P2 · **Blocks:** `P2-W2` and every P-tier expansion.

**Question.** Should P2 support arbitrary Python control flow in P-tier
programs, or keep the canonical-flat restriction and reject non-flat programs?

**What is settled.**

- P0/P1 accept only the flat CADEvolve-C subset (`EX-3`): one
  `import cadquery as cq`, module-level assignments, one CadQuery call per
  top-level assignment, no chained calls, no functions, classes,
  comprehensions, loops, conditionals, `try`, or `with`.
- A program outside the subset is rejected whole and writes a failure row; a
  valid construct excluded by scope has reason `by_design`
  (`pipeline/extraction/validation.md#p0p1-exclusions`).
- `02a` parses without executing. An operation is identified by its position
  in the CadQuery program and its assignment order, not by an execution
  instance.
- The P tier carries arbitrary code style and the C tier carries upstream
  canonicalization; the release pool is CADEvolve-C
  (`pipeline/01-external-dataset-etl.md#why-normalization-is-a-step`).
- `EX-15` says a P2 feature needs its own decisions and algorithms; the P0/P1
  contract does not reserve partial P2 fields and does not accept P2 programs
  as best effort.

**Why it is still open.** The two readings are not symmetric in cost.

- **Support.** The AST document needs statement nodes and an operation identity
  that survives repeated execution: a call inside a loop runs several times,
  and each instance needs a stable key. The canonical hash must cover the
  control structure, `02b` must join each executed call to its AST node and
  execution instance, and `02c`/`03b` must handle one operation that creates
  several features. Because `02a` never executes, a loop bound is not known at
  extraction time unless loops are restricted to literal bounds and unrolled
  syntactically; a computed bound would force execution into extraction or a
  new bounded-unroll contract.
- **Reject.** P-tier programs that normalize to the flat subset still pass; the
  rest are rejected `by_design`. The AST, runtime join, and graph invariants
  stay unchanged, and most P-tier programs stay unused for generation.

Chained calls are grouped with control flow in `EX-15` but are a separate
question: admitting control flow does not by itself admit chained calls. The
answer must say which of the two it admits.

**What a resolution must settle.** Whether control flow is supported at all;
if it is, which statements, how a call instance is identified, how much of the
AST is hashed, what the runtime join stores, and whether loop bounds must be
literal; if it is not, that the P tier is accepted only when flat, with the
rejection reason.

**To close it.** Record the decision in
`pipeline/extraction/decisions.md` beside `EX-15` (or as a new `EX` decision),
update `02a`'s accepted subset and AST schema, and delete this entry. If the
answer is "keep flat", the entry closes as a decision, not as a feature.

### 03b Q6 — Near-miss choices

**Owner:**
[`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions)
· **Priority:** P2 · **Blocks:** `P2-W1` only.

**Question.** How are plausible, deterministic near-miss choices generated and
validated?

**What is settled.**

- P0/P1 multiple choice: at least five real options, seven as the goal, labels
  A–G, the gold option present, every option unique in the same answer space,
  no leakage, deterministic order (`prompt-content.md` §5).
- The pool is the penultimate answer candidate set: identity options are the
  entities the last clue discriminated between, numeric options are their
  distinct answers (`TG-8`).
- An entry is typed: label, candidate (an entity answer for identity), subject
  entity, the identity `description_point` (the candidate's centroid) or the
  non-identity typed `distinguishing_facts`, and `error_mode`, which is null in
  P0/P1.
- P2 (`DS-REQ-25`): every distractor is a plausible near miss, fails at least
  one clue or the answer step, and records why. `a-construction.md` already
  names the `near_miss_valid` check; the mechanism behind it is what Q6 asks.
- P0/P1 reject a task with fewer than five real options; they never pad the
  pool.

**Why it is still open.**

- **Generation.** A near miss can be produced from the correct solution by one
  controlled error: an adjacent entity, the wrong solid state, the wrong
  operation, a swapped comparison, a different measurement, or an off-by-one
  count. The `03b` recommendation names these, but the docs do not fix the
  error-mode catalog, the order in which errors are tried, or the derivation
  that makes the result deterministic.
- **Validation.** `near_miss_valid` must be checked against the graph, not
  asserted by the generator: the near miss must fail at least one clue or the
  answer step, be a valid answer in the same answer space, and stay unique and
  non-leaking.
- **Pool membership.** `TG-8` draws the pool from the penultimate set, whose
  members fail the last clue by construction. A P2 near miss that fails an
  earlier clue is not in that set, so P2 must decide whether to extend the
  penultimate set with validated near misses. The "real candidate, not
  padding" rule also bites numeric pools: a perturbed number that is no
  subject's real answer would be padding under the current rule.
- **Multi-step.** A near miss should satisfy most clues and fail at least one,
  which is a different test from "fails the last clue".

**What a resolution must settle.** The error-mode enum; the generation rule and
its deterministic derivation; the validation rule per error mode; how a near
miss enters the pool (extend the penultimate set, or draw the pool elsewhere);
and the numeric-pool rule that keeps a perturbed value a real candidate.

**Recommendation.** The one already recorded in `03b`: start from the correct
solution, apply one controlled error, validate against the graph, add each near
miss to the pool before ordering, require a multi-step near miss to satisfy
most clues and fail at least one, and record its `error_mode`. P0 and P1 do not
run the audit.

**To close it.** Write the enum, the generation rule, and the validation rows
into `b-answer-semantics.md`, tighten `near_miss_valid` in `a-construction.md`,
add a P2 golden record or oracle, move Q6 to `03b`'s resolved questions, and
delete this entry.

### 03b Q7 — Dev reuse and the `02c` part decode

**Owner:**
[`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions)
· **Priority:** P2 · **Blocks:** the dev-run cost of a fully reused `03b` pass;
no release gate.

**Question.** Does a fully reused `03b` part still pay the `02c` part decode,
and should the pass probe its dev entries before decoding?

**What is settled.**

- The dev key names the program, graph identity, split, family, the request
  cells with quotas, the attempt budget and subset per task reasoning step
  count, the definition and answer schema versions, and
  `ConstructorVocabularyVersion`; it excludes `ConstructorVersion`, so a
  code-only change reuses every unit
  ([`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#declared-invalidation)).
- The graph identity in that key is read from the decoded `02c` part, so a part
  whose units are all reused decodes its rows without constructing anything.
- The plan's `program_census` lists the same program identities.

**Why it is still open.** A probe of the dev entries by the plan census would
answer a whole part before the decode, but it is unmeasured, and it trusts a
plan entry that the decode would otherwise re-check.

**What a resolution must settle.** Whether the decode is the dominant remaining
term in a fully reused pass, and, if it is, the reconciliation rule that keeps a
plan-census probe from trusting a stale census.

**Recommendation.** Measure a fully reused pass first; add the probe only if the
decode is the dominant remaining term, and re-check the plan entry against the
decoded identity whenever the part is decoded anyway.

**To close it.** Measure, then either record the decode as accepted dev-run cost
and delete this entry, or write the probe and its reconciliation rule into the
`03b` step doc.

### task-structure Q8 — Vertex target and face count

**Owner:**
[`task-structure.md` §8](../requirements/task-structure.md#8-open-questions) ·
**Priority:** P2 · **Blocks:** `P2-W6`, cross-kernel vertex stability, and the
meaning of a vertex task's candidate counts.

**Question.** Is a target vertex a geometric corner or any B-rep vertex, and
how should the prompt define it?

**What is settled.**

- Vertex is a P0 target category, "a vertex of a solid state"
  (`task-structure.md` §2.1). The P0 vocabulary matrix carries vertex targets
  through `box-vertex-position` and `stacked-vertex-position-step-5`; the
  covered evidence is at step count 4, and the step-5 record is constructed by
  the oracle test with removed-material clues and is proposed pending owner
  verification (`DS-REQ-47`).
- The graph has `Vertex`, `has_vertex` Edge → Vertex, and `endpoint_of` Edge
  endpoint → Edge (P1); it has no `vertex_kind` or `is_corner` field.
- OCCT B-reps carry seam vertices (the ends of a periodic surface's seam),
  split vertices from Boolean splits, and smooth tangency vertices. Their
  presence depends on the kernel and its tolerances. The plan records a `1e-4`
  hole-radius change that flips a shape from 33 edges and 24 vertices, with
  three one-face edges, to 27 edges and 18 vertices at the same volume.
- A face's `vertex_count` reads the same topology: a plain cylindrical face
  reports two vertices, the seam edge's endpoints, and each Boolean split or
  chamfer intersection adds boundary endpoints. The count is therefore a
  topological count, not the geometric corners a reader sees. `DS-REQ-45`
  keeps counts out of P0 clues, so no prompt reads it while this question is
  open; the corner definition decides both a vertex target and a face count.
- The stacked oracle already shows the split: its final solid has 22 vertices,
  16 real corners and six seam endpoints. Its clue chain narrows
  22 → 10 → 4 → 2 → 1, while replaying over the 16 real corners gives
  16 → 8 → 4 → 2 → 1 and the same answer. `possible_answer_count` and the
  narrowing counts therefore record OCCT topology, not the task.

**Why it is still open.** Three decisions are tangled:

- which vertices are candidates: all B-rep vertices, or only geometric corners;
- whether the filter applies to the candidate set and narrowing counts or only
  to targets and references; the current oracle filters nothing, so seam
  endpoints survive clue 1 and fall out on a threshold;
- how the prompt defines a vertex. "Geometric corner" is checkable from the
  shape; "topological vertex" is not visible to the LLM model and is
  kernel-specific.

**What each reading costs.**

- **Filter to corners.** Add `vertex_kind` or `is_corner` from `02b`, filter
  `03b` candidates, references, and counts, state "geometric corner" in the
  prompt, and add a `05` release gate. The answer and its metadata become
  kernel-independent, and the prompt is true.
- **Keep all B-rep vertices.** The prompt must say "topological vertex", the
  LLM model cannot check it, and a task's answer and counts can change with
  the kernel or a tolerance.
- **Filter targets only.** The record stays internally inconsistent, because
  the candidate count the prompt is built from includes vertices the prompt's
  definition excludes.

`P2-W6` follows the first reading and ships the filter and the prompt sentence
together: filtering silently leaves the LLM model guessing, and stating the
definition without the filter makes the prompt false.

**To close it.** Decide the vertex definition in `task-structure.md` §2.1 and
its effect on reference sets in §2.2; add the field to `graph-content.md` and
`02b`; filter `03b`; add the prompt sentence to the P2 templates; add the
release gate to `05`; update the vertex oracle's expected counts; then move Q8
to §9 and delete this entry.
