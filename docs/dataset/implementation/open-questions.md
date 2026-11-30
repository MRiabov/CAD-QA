# Open questions

**Status:** ephemeral centralized inventory, 2026-10-22; expanded 2026-11-29.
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
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q6 | P1 | The P1 rank clue copy and every P1 task that uses a rank | Which direction words may a rank clue use, and does a set need a stated order before it can be ranked? |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q7 | P1 | The P1 provenance clue copy and feature-identity tasks | May a provenance clue point at a second set, or is it always one operation or CadQuery profile? |
| [`03b/b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#open-questions) | Q1 | P1 | A P1 change to identity option descriptions | Should an identity option's description expand from its centroid when the centroid is ambiguous? |
| [`02a`](pipeline/02a-extract-cadquery-ast.md#open-questions) | — | P2 | `P2-W2` and every P-tier expansion | Should P2 support arbitrary Python control flow in P-tier programs, or keep the canonical-flat restriction and reject non-flat programs? |
| [`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions) | Q6 | P2 | `P2-W1` only | How are plausible, deterministic near-miss choices generated and validated? |
| [`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions) | Q7 | P2 | The dev-run cost of a fully reused `03b` pass | Does a fully reused `03b` part still pay the `02c` part decode, and should the pass probe its dev entries before decoding? |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q8 | P2 | `P2-W6`, cross-kernel vertex stability, and the meaning of a vertex task's candidate counts | Is a target vertex a geometric corner or any B-rep vertex, and how should the prompt define it? |

## P1

### task-structure Q6 — Rank direction words

**Owner:**
[`task-structure.md` §8](../requirements/task-structure.md#8-open-questions) ·
**Priority:** P1 · **Blocks:** the P1 rank clue copy and every P1 task that uses
a rank.

**Question.** Which direction words may a rank clue use, and does a set need a
stated order before it can be ranked?

**What is settled.**

- Aggregation is a P1 clue type: "the task target is the extreme or the rank of
  a set" (`task-structure.md` §2.2).
- Its reduction form `aggregated` is a P1 reduction: a set reduced to one
  entity by an extreme or rank (§2.2).
- Rank is a P1 answer meaning — "a position in an ordered set" — and it is
  derived by the task, not stored as a measurement in the graph (§2.4).
- §2.4.1 already makes the ordering measurement and the direction a declared
  answer parameter, so the question must state the order. What remains open is
  which values that parameter may take.
- No rank clue or reference string exists: `views/clue-list.md` gives none,
  `views/reference-forms.md` gives no phrase for a rank reference, and
  `views/prompt-examples.md` lists rank as not shown for this reason.

**Why it is still open.**

- **Direction lexicon.** The docs name extremes ("largest", "smallest") but not
  the rank direction words. Does the clue say "the second-largest face", "the
  face ranking second by area in ascending order", or both? The wording decides
  whether the clue states the target's ordinal or the set's order.
- **Set order.** §2.4.1 orders the set by "one measurement and direction",
  which is a computed order. The question also asks whether a set needs a
  stated order of its own (program order, path order). If it does, a rank can
  be an ordinal in an existing sequence and needs no measurement parameter; if
  it does not, every rank needs one.
- **Ties.** Two members that share the ordering measurement have no stable rank
  without a rule. The answer must stay unique under `same_answer` (`DS-REQ-15`),
  so a tie either needs a tie-break or makes the task invalid.

**What a resolution must settle.**

1. The closed set of ordering measurements. The property-clue measurements are
   the natural candidates; a count is not a property-clue measurement
   (`DS-REQ-45`), so whether it can order a rank is itself part of the decision.
2. The direction-word lexicon and its `glossary.md` entries; prompt copy is
   gated by the glossary and the Don't-say rules.
3. The tie rule: a stable tie-break, or rejection of a tie-degenerate task.
4. Whether rank is an ordinal in a measurement-sorted set or in a set with its
   own stated order.
5. The clue string and the `aggregated` reference phrase for rank, then their
   prompt templates in `generator/config/prompts.yaml`.

**To close it.** Decide items 1–4 in `task-structure.md` §2.2 and §2.4.1, add
the terms to `glossary.md`, add the clue and reference strings to
`views/clue-list.md`, `views/reference-forms.md`, and the P1 templates in
`prompts.yaml`, then move Q6 to §9 with the date and delete this entry.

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
  through `box-vertex-position` and the rejected
  `stacked-vertex-position-step-5`; the covered evidence is at step count 4,
  and the step-5 record is rejected for its region clues (`MC-113`), not for
  its vertex.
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
