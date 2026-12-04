# Open questions

**Status:** ephemeral centralized inventory, 2026-10-22; expanded 2026-11-29;
task-structure Q6 closed 2026-11-30; three submission-scope questions and the
03a package-boundary questions opened 2026-12-01; task-structure Q7, Q8, and Q9,
03b Q1, 03a Q2, and 03c Q1 closed 2026-12-01; the PRD rationale question closed
2026-12-01; the multi-step-reference contract resolved 2026-12-01; 03d Q1 and
the construction-only target-cell and gold-review enforcement questions opened
2026-12-02; the multi-step-reference dev-sample cross-check closed 2026-12-03;
the cylindrical-face axis angle question opened 2026-12-04.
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
| [`03a/a-support-derivation.md`](pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#open-questions) | Q1 | P1 | The step-10 tier and any release that claims it | The 1,024-fact cap is adopted; does a cold run record 9 and 10, and does the search budget close the remaining `unknown_budget` rows? |
| [`03a/b-balance.md`](pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md#open-questions) | Q1 | P1 | Any P1 release that claims balanced clue content | Should the balance policy carry a clue-measurement dimension? |
| [`03a/b-balance.md`](pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md#open-questions) | Q2 | P1 | A clean `answer_meaning_share_range` on a full P1 release | Is the 10% answer-meaning cap feasible with the eight meanings steps 2–9 admit? |
| [`02a`](pipeline/02a-extract-cadquery-ast.md#open-questions) | — | P2 | `P2-W2` and every P-tier expansion | Should P2 support arbitrary Python control flow in P-tier programs, or keep the canonical-flat restriction and reject non-flat programs? |
| [`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions) | Q6 | P2 | `P2-W1` only | How are plausible, deterministic near-miss choices generated and validated? |
| [`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#open-questions) | Q7 | P2 | The dev-run cost of a fully reused `03b` pass | Does a fully reused `03b` part still pay the `02c` part decode, and should the pass probe its dev entries before decoding? |
| [`dataset-implementation-plan.md`](../../../plans/nov/21/dataset-implementation-plan.md#p1-work-list) | — | P1 | Nothing scheduled; decides whether R-16 stays a P1 requirement | Is `P1-W2` withdrawn or moved to `P2` now that no transfer evaluation is run? |
| [`release-checks.md`](pipeline/05-validate-and-export-release/release-checks.md) | — | P1 | The 2026-12-04 export gate | Are the P1 balance bounds `enforced` or `reported` for the submission? |
| [`03d-select-release-tasks.md`](pipeline/03-task-generation/03d-select-release-tasks.md#open-questions) | Q1 | P1 | The P0 release gate and `release-checks.yaml` step rows | Does P0 remain a safety-net release now that the selection keeps every implemented value? |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q11 | P1 | `P1-W6`, and the P0 CadQuery profile row | Which shape-derived reading, if any, closes the CadQuery profile cell now that its construction-only form is rejected? The path categories are withdrawn (`DS-REQ-50`). |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q12 | P1 | The aggregated vertex named-set read and the `reference-forms.md` vertex row | Which scalar orders an aggregated reference over a vertex set, given that a vertex has no size scalar? |
| [`task-structure.md`](../requirements/task-structure.md#8-open-questions) | Q13 | P2 | Nothing scheduled; decides whether a cylindrical-face axis angle becomes a new P2 form | Should a cylindrical face's axis be an angle operand? |
| [`shortcut-resistance.md`](../requirements/shortcut-resistance.md#open-questions) | Q5 | P1 | `P1-W6` failure semantics and the release shortcut guarantee | Does the gold-task review become a `03b` eligibility rule, or stay a manual test-data criterion? |
| [`dataset-implementation-plan.md`](../../../plans/nov/21/dataset-implementation-plan.md#p0-work-list) | — | P0 | The `P0-W4b` closure claim and `P0-W7` sign-off | Does `P0-W4b` reopen while the CadQuery profile and region rows are uncovered, or does the owner accept them as gaps? |

## P1

### 03a Q1 — the upper end of the P1 tail

**Owner:** [`03a`][03a-support] · **Priority:** P1 · **Blocks:** the step-10
tier and any release that claims it.

**Question.** Under the 2026-12-03 condition-count measure on current `main`
(`P1-W6`, constructor `03b-m3-v12`, graph builder 8), the six coverage fixtures
supported steps 1–8 and no cell at 9 or 10 at the 64-fact trim. At
`max_construction_facts: 1024`, adopted on 2026-12-03 (P1 scope constants
version 6), 12 marginal rows are supported at both 9 and 10 at the same
20,000-expansion cap. Does a cold run record those tiers, and does the
search-budget work close the remaining `unknown_budget` rows?

**What is settled.** Support is an observation, not a grammar promise; the
planned step set is policy and a declared step needs a supported row
([`DS-ADR-28`](decisions.md#ds-adr-28--task-reasoning-step-counts-are-policy-values-not-scope-constants));
an undecided cell is `unknown_budget`, never `no_valid_construction`
([`task-step-support.md`](task-step-support.md#the-produced-table)). The
vocabulary can reach 9 and 10; the shipped fact trim is what hides it.

**Why it is open.** The fact cap is settled: 1,024 is adopted, so the vocabulary
half is answered. Twenty marginal rows across steps 9 and 10 still stop on the
20,000-expansion cap, so the search budget is the second lever (`HD3`; the
`HD2` memo was measured and not adopted).
`P1-W7` (multi-step references) remains the route past the target's
distinct-answer bound. What is missing is the cold run at the adopted cap.

**To close it.** A cold run at 1,024 records 9 and 10, and the remaining
`unknown_budget` rows are carried by `HD3`. The canonical
argument is in
[`a-support-derivation.md`](pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#q1--the-upper-end-of-the-p1-tail-is-still-undecided);
the verification point is `test_03a_p1_step_rows`. Then delete this entry.

[03a-support]: pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#open-questions
[03a-balance]: pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md#open-questions

### 03a/b-balance Q1 — Clue-measurement balance dimension

**Owner:** [`b-balance.md`][03a-balance] ·
**Priority:** P1 · **Blocks:** any P1 release that claims balanced clue
content.

**Question.** The policy caps target category, answer meaning, answer format,
clue type, and clue reduction form, but has no dimension over the clue's
measurement. `centroid X`, `centroid Y`, and `centroid Z` are one clue type, so
their joint share is invisible. In the 2026-12-01 P1 dev release, 149 of 189
tasks (79%) carry a centroid-coordinate clue, and 315 of 518 clue lines
(60.8%) state one.

**What is settled.**

- `R-12` caps clue type at 25% and answer meaning at 1–10% over the release.
- Positional facts are the cheapest clue under the same-axis supersession
  (`03a Q1`), so a coordinate-heavy mix is the natural outcome of the current
  fact vocabulary.

**Why it is open.** A measurement dimension makes the skew visible and
cappable, but a cap alone cannot create the independent axes the constructor
lacks: it would either drop tasks or state the same axis twice, and the second
clue would fail necessity. The vocabulary fix is the deferred multi-step
reference work (`D1` in the task-balancing work list), not a balance row.
Whether P1 ships the skew as an accepted shortfall, caps it anyway, or waits for
`D1` is the owner's call.

**What a resolution must settle.** Whether `balance.yaml` gains a `measurement`
dimension and a matching `05` row, what its bound is, and whether the P1 dev
release records the centroid share as an accepted shortfall until `D1` lands.

**To close it.** Decide in `b-balance.md` and the release-check table, add the
row and its test, then delete this entry.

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
- The release gate had a consumer, though not an evaluation one:
  `DS-ADR-19` made the
  four `--external-benchmark*` flags required when a P1 run's range included
  `05`, and no `ExternalBenchmarkProgramSet` exists in the repository, so no P1
  run reached `05`. That requirement was removed on 2026-12-01 (`DS-ADR-19`
  amended): a P1 run needs no benchmark set, and `05` runs no check that would
  read one. `P1-W2` has no consumer again, so only its disposition remains.

**What a resolution must settle.** Whether R-16 is withdrawn as a requirement
or stays as a P1 requirement for a future transfer study; if it stays, whether
its artifact (`ExternalBenchmarkProgramSet`) is still priced or left unbuilt.

**To close it.** Record the answer beside R-16 in
[`PRD.md` §7.3](../requirements/PRD.md#73-splits-and-reuse) and in the
plan's P1 work list, then delete this entry. Moving the item to `P2` is the
reading that keeps the code reachable.

### 03a/b-balance Q2 — The answer-meaning cap cannot be met by the P1 step mix

**Owner:**
[`03a/b-balance.md`](pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md#open-questions)
· **Priority:** P1 · **Blocks:** a clean `answer_meaning_share_range` on any
full P1 release.

**Question.** `dimensions.answer_meaning.max` is 0.10 of the split task
target. Steps 2–9 admit eight meanings and carry 95% of the split, so eight
meanings at 10% can carry at most 80% of it. The joint allocation (`TG-40`)
records `cap_conflict` for the meanings that cross the cap; a full release
fails `answer_meaning_share_range`.

**What is settled.** The cap is a split-wide bound; the plan keeps the step
total. The pre-joint allocator hid the conflict by dumping the residue onto
`extent` and `membership`, which `TG-40` removes.

**Why it is open.** The cap value, the step mix, and the supported meaning set
are policy. Raising the cap to 0.125, narrowing steps 2–9, and accepting the
conflict as a shortfall are all owner choices.

**What a resolution must settle.** The new cap or narrowed support, or the
accepted-shortfall record, and the `answer_meaning_share_range` disposition.

**To close it.** Change `balance.yaml` and the release-check disposition, add
the test, then delete this entry and the canonical one.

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

### 03d Q1 — P0 safety-net release after the vocabulary change

**Owner:**
[`03d-select-release-tasks.md`](pipeline/03-task-generation/03d-select-release-tasks.md#open-questions)
· **Priority:** P1 · **Blocks:** the P0 release gate and `release-checks.yaml`'s
step rows.

**Question.** Does P0 remain a safety-net release now that P1 is active and the
selection keeps every implemented value?

**What is settled.**

- `TG-33` removes the scope filter; `implementation_scope` is metadata for the
  batch that landed a value, not a selection predicate.
- If P0 remains, it is a smaller task floor over the same implemented
  vocabulary, and `step_count_range_p0` becomes a reporting label instead of an
  enforced `set_equal` over `{1..5}`.
- If P0 is retired, the P0 release rows disappear and the P1 release is the only
  release gate.

**What a resolution must settle.** Whether a P0 release row set exists at all,
and whether a P0 run is still balance evidence. The selection contract is the
same either way.

**To close it.** Record the owner's decision in
[`03d`](pipeline/03-task-generation/03d-select-release-tasks.md) and update
`release-checks.yaml`, then delete this entry.

### task-structure Q11 — The construction-only CadQuery profile cell

**Owner:**
[`task-structure.md` §8](../requirements/task-structure.md#8-open-questions) ·
**Priority:** P1 · **Blocks:** `P1-W6`, and the P0 CadQuery profile row.

**Question.** The 2026-12-02 review rejected the CadQuery profile area as a
program-construction shortcut (`DS-REQ-49`). The CadQuery workplane category
keeps an accepted face-derived form; the CadQuery profile category does not have
an accepted reading yet. Which shape-derived reading, if any, closes the
CadQuery profile cell, and does the category stay in P0/P1 as a gap or leave the
release?

**What is settled.**

- `DS-REQ-49` makes a target whose only answer reading is program construction
  ineligible. A clue does not rescue it; a shape-derived reading is a new
  capability.
- `DS-REQ-50` withdraws the path, path point, and path segment categories. A
  path is the program argument an operation consumes, and nothing in the built
  shape proxies it.
- The [P1 matrix](../requirements/views/p1-task-vocabulary.md) records the
  CadQuery workplane cell as a gap, but its accepted face-derived form is
  defined; only its gold record is missing.
- The [P0 matrix](../requirements/views/p0-task-vocabulary.md) records the
  CadQuery profile row as uncovered.

**Why it is open.** The owner rejected the form, not the category. A CadQuery
profile's only answer meaning is its area or perimeter, so a replacement must
read the built shape, which is a capability decision, not a rename. A sketch
becomes a face in the built shape, so a face-proxy reading is plausible; whether
it is enough is the decision.

**What a resolution must settle.** Whether the CadQuery profile category is
withdrawn from the release or kept as a gap; if kept, the shape-derived
measurement, its answer meaning, and the graph input it reads.

**To close it.** Record the disposition in `task-structure.md` and the P0 and P1
matrices, add the missing capability if the answer is to keep the cell, update
`P1-W6`, and delete this entry.

### task-structure Q12 — The ordering scalar of a vertex aggregated reference

**Owner:**
[`task-structure.md` §8](../requirements/task-structure.md#8-open-questions) ·
**Priority:** P1 · **Blocks:** the aggregated read of a vertex named set and
the vertex row in
[`reference-forms.md`](../requirements/views/reference-forms.md#an-edge-and-a-vertex).

**Question.** An aggregated reference states the direction and ordinal but not
the ordering measurement. A face set is ordered by area and an edge set by
length; a vertex has no size scalar, and its centroid X, Y, and Z coordinates
are not interchangeable. Which scalar orders "the second largest of the vertices
in R1", if the form exists at all?

**What is settled.** An aggregated read of a face set or an edge set is
implemented: the reduction orders the set by the category's size scalar and adds
one reference condition step. A vertex named set keeps its comparison reader.

**Why it is open.** The view's edge-and-vertex table projects an aggregated
reference over "the edges or vertices", but no requirement names a vertex
measurement for it. Choosing one in code would be a new measurement decision,
which is the owner's.

**What a resolution must settle.** Whether the aggregated vertex read exists
and, if it does, which scalar the phrase names and how the prompt states it.

**To close it.** Record the decision in `task-structure.md` and the view, add
the measurement or withdraw the row, and delete this entry.

### shortcut-resistance Q5 — Gold-task review enforcement

**Owner:**
[`shortcut-resistance.md` §Open questions](../requirements/shortcut-resistance.md#open-questions)
· **Priority:** P1 · **Blocks:** `P1-W6` failure semantics and the release
shortcut guarantee.

**Question.** Does the gold-task review's literal-answer and
program-construction prohibition become a `03b` eligibility rule, or stay a
manual test-data criterion?

**What is settled.**

- The structural R-5 floor passes known false positives: a single blind cut's
  literal volume, a hole's circular edge length, and a multi-operation closed
  form all pass while still being text-readable.
- The gold-task review rejects those by hand; `03b` sees only dependency depth
  and topology (`shortcut-resistance.md#what-is-not-checked`).
- `DS-REQ-49` makes a construction-only target category a gap, and that part is
  a closed list rather than a symbolic-geometry problem.
- Every accepted P1 gold record passes the structural floor.

**Why it is open.** A static literal-answer detector needs symbolic geometry,
but the construction-only list does not: a target/answer pair can be declared
ineligible without one. If `03b` does not enforce the list, a P1 release can
contain a task the owner would reject as a gold record. If it does, an attempt
on a gap cell becomes a failure row rather than a request, which changes the
deficit ledger and the `P1-W6` work.

**What a resolution must settle.** Whether `03b`/`P1-W6` reject the
construction-only list as `no_cover` or `shortcut_resistance`; whether the
literal-answer cases stay manual; how the rejection is recorded in the ledger
and the P1 report.

**To close it.** Record the rule in `shortcut-resistance.md` and the `03b`
construction doc, add the matching row or test, and delete this entry.

### P0-W4b closure with uncovered rows

**Owner:**
[`dataset-implementation-plan.md`](../../../plans/nov/21/dataset-implementation-plan.md#p0-work-list)
· **Priority:** P0 · **Blocks:** the `P0-W4b` closure claim and `P0-W7`
sign-off.

**Question.** The plan marks `P0-W4b` Closed 2026-12-01, but the P0 matrix now
has uncovered CadQuery profile and region rows after the 2026-12-02 rejections,
and the pass condition fails on an uncovered row. Does `P0-W4b` reopen, or
does the owner accept the two rows as recorded gaps or deferrals?

**What is settled.**

- The P0 matrix requires every row to carry a verified oracle, the constructed
  golden record, or a recorded deferral; an uncovered row is a missing P0
  capability, not a release `known_miss`.
- `box-with-hole-profile-area` was rejected on 2026-11-30 and
  `box-with-hole-region-volume` on 2026-12-02. Identity and edge length have a
  constructed record and a replacement; CadQuery profile and region do not.
- `DS-REQ-49` leaves the CadQuery profile without an accepted reading until a
  shape-derived one lands.

**Why it is open.** The closure date predates the region rejection, and the
CadQuery profile row was already uncovered. The owner may accept the two rows as
gaps for the safety-net release or require replacements. Reopening changes the
plan state and `P0-W7`; accepting them changes a gap into a deferral, which
needs a named release.

**What a resolution must settle.** Whether the two rows are work items or
deferrals, whether `P0-W4b` is open, and whether `P0-W7` can sign off without
them.

**To close it.** Update the plan state and the P0 matrix rows, then delete this
entry.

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
  cells with quotas, the attempt budget per task reasoning step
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

### task-structure Q13 — A cylindrical face's axis is not an angle operand

**Owner:**
[`task-structure.md` §8](../requirements/task-structure.md#8-open-questions)
· **Priority:** P2 · **Blocks:** nothing scheduled; decides whether a
cylindrical-face axis angle becomes a new P2 form.

**Question.** Should an angle compare a cylindrical face's axis to another face
or to a directed program axis? The current `Angle` forms read two planar face
outward normals, two straight edges, or a planar face normal and a program
axis. A cylindrical face has no single outward normal, and its axis is not a
graph entity or measurement, so no task compares a hole's axis to a face or to
`+z`.

**What is settled.** `graph-content.md` §2.1 stores no normal for a curved face;
`DS-REQ-30` and `DS-REQ-39` keep the P0 forms planar; the face-angle convention
states the reading in the prompt. A cylinder-axis angle would be a new form, not
a wording change.

**Why it is open.** A cylinder axis is real geometry, but the graph does not
store it, no answer meaning reads it, and no prompt phrase names it. Adding it
needs a stored axis or direction primitive, a new angle form, an answer
parameter or clue shape, and a phrase; whether that is worth a P2 form is the
owner's call. Until then, the omission is a known limitation, not a hidden
rule.

**What a resolution must settle.** Whether the form exists, its priority, the
axis primitive and its emission rule, the answer or clue parameter, and the
prompt phrase.

**Recommendation.** Keep it out of P0/P1. If it ships, add it as an explicit P2
angle form with a stored axis direction and a phrase such as "the axis of the
cylindrical face", not as an inference from a curved face's local normal.

**To close it.** Record the decision in `task-structure.md` and
`graph-content.md`, add the primitive and form if accepted, and delete this
entry.
