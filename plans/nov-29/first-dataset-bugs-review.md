<!-- dont-say: allow-file -->

# First dataset release — bug review, 2026-11-29

**Status:** review record, 2026-11-29. It logs what a review of the
`w5-plan-full-pool` `run0007` release found, the evidence for each finding,
and the code or document that owns it. It owns order and state; it owns no
contract. A behaviour change named here is written into its owner document
before it is implemented, and this record does not restate that contract.

**Release reviewed:**
`cadqarel:5834c9a4a71b2d2d512e4cef0435f31f0d30336ca48c6b6917faecc951f234a0`,
exported 2026-11-29 19:02 from
`runs/manual_verification/w5-plan-full-pool/runs/run0007/release/current`. 8,132
tasks over 1,214 programs, `skeleton` validation mode.

**Scope.** The owner asked for a review of a subset before the manual pass. The
review read a 100-row stratified sample across all sixteen populated (target
category, answer meaning) cells, then checked the whole release where a check
was cheap, and re-executed the sampled programs in CadQuery to recompute the
answers independently of the pipeline.

**Artifacts.** These live under the run's `runs/` tree, which is not committed;
they are readable while the run directory exists.

- Sample: `runs/manual_verification/w5-plan-full-pool/review/sample-100.txt`,
  drawn by `…/review/sample.py`
- Flagged examples with task IDs: `…/review/shortlist.md`
- Independent answer check: `…/review/verify_answers.py`
- Browser:
  `uv run python tools/manual-verification/dataset_browser.py --release runs/manual_verification/w5-plan-full-pool/runs/run0007/release/current --graph runs/manual_verification/w5-plan-full-pool/runs/run0007/02c-build-cad-graph/parts`

## 1. Verdict

The task *semantics* are sound: every sampled answer a task asks for
reproduces in CadQuery at the stated precision (67 of 67 checkable rows), the
clue chains read correctly, and every definition carries 14 passing validity
checks. The defects are in presentation, grading tolerance, and acceptance of
degenerate geometry, and one of them (B1) makes every multiple-choice row
unusable for training.

| ID | Finding | Scope | Class | Blocks the release |
|---|---|---|---|---|
| B1 | A choice option is a conjunction of every distinguishing fact | 962 | design defect | yes |
| B2 | The correct choice is the last option 48% of the time | 962 | code defect | yes |
| B3 | Grading tolerance is up to 50% of the answer | 640 | code defect | yes |
| B4 | Scientific notation in prompt prose and `number_text` | 1,388 | code defect | no, but shipped |
| B5 | `a edge` instead of `an edge` | 1,708 | code + doc gap | no |
| B6 | Degenerate geometry accepted as a task target | 4 | missing gate | yes |
| B7 | Region centroid is the origin in all but three rows | 19 | open question | unknown |
| B8 | P1 provenance vocabulary in a P0 release | 155 | scope leak | yes |
| B9 | `facing ±x` is decided by a `1 - 1e-9` dot product | 1,496 clues | open question | unknown |
| B10 | Prompt copy is hardcoded in Go | all | contract breach | no |
| B11 | The answer-equivalent set reaches 184 entities | 78 | by design, revisit | no |
| B12 | The release mix misses the balance policy | all | expected in skeleton | no |

B1–B3 and B6 are the ones I would fix before the owner's manual pass, because
the manual pass cannot judge a row whose options are 6 kB of run-on text, whose
grading tolerance accepts half an answer, or whose gold answer is zero because
the program built nothing.

## 2. Findings

### B1 — a choice option is a conjunction of every distinguishing fact

**Observed.** A multiple-choice option is not an identifier. It is every fact
that is true of the option's entity and false of at least one other pool
entry, rendered as one repeated noun phrase per fact:

```text
A. the edge whose centroid Y coordinate is greater than -15.5 and the edge whose
   centroid Y coordinate is less than -4 and the edge whose centroid Y
   coordinate is less than -1 and the edge that is an edge of a face whose
   centroid Z coordinate is greater than -3.319 and ... (up to 150,033 chars)
```

**Evidence.** 961 of the 962 multiple-choice rows carry at least three
repeated `the <category>` phrases in one option. Distinguishing facts per
option: median 42, 90th percentile 117, maximum 1,463. Median rendered option
6,352 chars, maximum 150,033. Median prompt for an identity row 36,686 chars
against 1,414 for every other answer format; 41 prompts exceed 100,000 chars
and the largest is 893,177. The release table is 106 MB, of which 55 MB is
prompt text and most of that is choice copy.

Reproduce with task
`cadqatask:62c252521c02ad6b35a65d18e85c4302c1b01495c7b149f32c68d543ef640c34`
(2 clues, 7 options of 2.7–4.8 kB) or
`cadqatask:e11c68ecfe4c6d9c45acbc1cdcc4767f1b33b06688bb43611f31305bd07678bd`
(893,177-char prompt).

**Where.** `03b-construct-task-definitions` builds the fact universe, and `04`
renders all of it:

- `generator/internal/stages/03-task-generation/03b-construct-task-definitions/facts.go::factSpecs`
  and `::thresholdSpecsFromValues` emit a predicate for every adjacent pair of
  distinct values of every accepted measurement, plus a `between` predicate per
  interior value.
- `…/facts.go::comparisonSpecs` emits a predicate for every measurement × every
  object set × two comparators, and `graph.objectSets()` enumerates every
  surface kind, bounding-box position, axis, and measured cut of every entity
  category.
- `…/facts.go::evaluatedFactSet` keeps every predicate that is neither empty nor
  the whole candidate set. There is no usefulness or size filter.
- `…/choices.go::choiceFacts` then keeps every fact true of the option and false
  of at least one other entry. With 30–40 distinct candidates in a pool, that
  filter removes almost nothing.
- `04-render-prompt-and-choices/render_choice.go` renders each kept fact through
  `dataset.choice.fact.*`, whose variants all begin `the {{target_label}} …`,
  joins them with ` and `, and wraps the result in `dataset.choice.description`.

**Why it matters.** `DS-REQ-44` wants the option text to identify the entity;
`a-construction.md` describes the field as "distinguishing facts". Neither
document states a minimality rule, and the implementation reads "distinguishing"
as "any fact that separates it from at least one other entry". The result is not
an identifier at all: it is a conjunction of clauses that are individually
irrelevant and collectively contradictory (`X greater than 33.9` and
`X less than -33.9` appear in the same option). A model trained on this learns
to ignore the option text.

**What to do.** This needs a rule before it needs a fix. Proposed, for the owner
to accept or reject: an option's description is the *one* fact whose extension
is the smallest set that contains the option and excludes every other pool
entry; a tie is broken by the fact's stable hash. That is the
one-reference-depth identifier the vocabulary assumes, it keeps an option under
about 200 characters, and it makes `choice_pool_valid` checkable — two options
whose fact sets are equal are the same option. Supporting changes:
`b-answer-semantics.md` gains the minimality rule and
`04-render-prompt-and-choices.md` loses the "joined with ` and `" sentence;
`factSpecs` can keep its universe because the *choice* only consumes one
predicate per entry.

**Resolution (2026-11-29).** The owner chose a simpler P0 rule: an identity
option is described by the candidate entity's centroid at the stated coordinate
precision, and a pool whose entries share a centroid is rejected. `DS-REQ-46`
records the decision. This rejects 22 concentric-edge pools and one
CadQuery-profile pool on this release, 2.4% of identity rows. The regenerated
support table loses the `clue_type=relation` cell at one reasoning step because
its only fixture is an identity task whose pool now has a centroid collision;
the other cells keep their witness. Non-identity multiple choice keeps its typed
fact description. P1 expansion from the centroid is `b-answer-semantics.md` Q1.

### B2 — the correct choice is the last option 48% of the time

**Observed.** `gold_answer.label` is `G` in 463 of 962 rows. For a 7-option
pool, the correct index is 6 in 463 of 814 pools (56.9%); 5- and 6-option pools
are close to uniform.

**Evidence.**

| Pool size | Correct index → count |
|---|---|
| 5 | 18, 18, 12, 22, 16 |
| 6 | 11, 14, 6, 6, 9, 16 |
| 7 | 71, 63, 67, 63, 41, 46, **463** |

**Where.** `03b-construct-task-definitions/choices.go::selectChoiceGroups`.
When a candidate set has more than `choiceMaximum` groups, it sorts by
`sha256(task_id || "\x00" || answer_text)`, keeps the seven smallest, and
replaces the *largest kept* hash with the gold group when the gold group fell
outside the kept set. The final sort then uses the same hash, and the gold
group's hash is by construction larger than every kept hash, so the gold entry
always sorts last and takes label `G`.

**Why it matters.** `b-answer-semantics.md` says the pool is ordered by a stable
hash "so the correct answer is not always in the same position". It is in the
same position for the majority of identity rows, and a model can learn that
prior. This is a leak of the answer into the answer space, not a cosmetic
ordering issue.

**What to do.** Assign labels after the pool is final, from a hash that is
independent of selection: for example sort the kept entries by
`sha256(task_id || "\x00" || label_salt || "\x00" || answer_text)` with a salt
fixed per task, or insert the gold entry and re-derive its position from the
task's construction seed. Add a release check on the label distribution: no
label above 25% of multiple-choice rows, and a chi-square-style band per pool
size, so this cannot regress silently.

### B3 — grading tolerance is up to 50% of the answer

**Observed.** 640 rows have an absolute tolerance above 1% of the answer, and 27
rows have a tolerance of 50%. Examples: "How long is the target edge?" answering
`1` with tolerance `0.5`; a face area of `1e+04` with tolerance `5000`.

**Where.** `03b-construct-task-definitions/answers.go::canonicalAnswerText`
formats with `strconv.FormatFloat(value, 'g', 4, 64)`, which drops trailing
zeros, and `::halfUnitText` derives "half a unit in its last stated place" from
that printed text. `2` prints as `2`, so its last stated place is the units
digit and the tolerance becomes `0.5`; `5.236` prints with three decimals and
gets `0.0005`.

**Why it matters.** `DS-REQ-14` states four significant figures as the default
precision, and the dataset card says the stated precision is what a scorer
compares at. A value of `2` at four significant figures is `2.000`, so the
tolerance is `0.0005`, a thousand times tighter than what ships. A scorer that
accepts 0.5 on a length of 1 accepts "0.5 to 1.5" as correct, and a
one-clue warmup row with that tolerance is answerable by guessing.

**What to do.** Derive the tolerance from the significant-figure count, not
from the printed digits: `0.5 × 10^(floor(log10(|value|)) - 3)` for four
significant figures, with the same rule `halfUnitText` already implements,
applied to the *stated precision* rather than the *printed text*. Keep
`number_text` free of trailing zeros if that is wanted, but stop letting the
formatting choice decide the tolerance. Recheck the answer-equivalent sets
afterwards (B11): 5.0 and 5.000766 are one answer at tolerance 0.5 and two at
tolerance 0.0005, so the sets shrink.

### B4 — scientific notation in prompt prose and `number_text`

**Observed.** 1,388 prompts carry a number in exponent form outside the code
fence: `lies between -1 and 1e-09`, `whose area is greater than 2.238e+04`,
`lies between -2.959e-05 and 0.02098`. The same form appears in the
`gold_answer.number_text` column.

**Where.** The number formatting path in `04` for the `number` placeholder, and
`answers.go::canonicalAnswerText`, which share the `'g'` format.

**Why it matters.** The release contract calls `number_text` "canonical decimal
text". `1e-09` is a legitimate threshold (it is the midpoint of two values that
are far from the boundary), but it reads as numerical dust to a reader and to a
model, and `-2.959e-05` cannot be distinguished from zero at the stated
precision. It is also inconsistent: other rows state the same quantity in plain
decimal.

**What to do.** Emit plain decimal text at the stated precision for both the
prompt and `number_text` (fixed notation, or scientific only above a stated
magnitude bound), and add a render check that the prompt's rendered number
round-trips to the stored threshold.

### B5 — `a edge` instead of `an edge`

**Observed.** 1,708 rows, 70,774 occurrences: `… the centroid Z coordinate of a
edge whose centroid Z coordinate is less than -2.505`.

**Where.** `04-render-prompt-and-choices/render_reference.go:66` chooses `"a"`
or `"the"` and never `"an"`;
[`prompt-templates.md`](../../docs/dataset/implementation/prompt-templates.md)
section 4 documents the same two forms. `edge` is the only vowel-initial noun in
the reference vocabulary, so the defect is bounded but visible in a fifth of the
release.

**Why it matters.** Wording quality in training data; nothing depends on it.

**What to do.** The renderer picks the article form from the rendered noun's
first sound, and the doc states the three forms. A render-time check on
`a [aeiou]` in clue text makes it a regression test.

### B6 — degenerate geometry accepted as a task target

**Observed.** Four rows answer zero or a zero-extent box:

| Row | Answer | Program |
|---|---|---|
| `096128f7…` profile area | `0` | `cadqaprog:25e24caf…` |
| `5c5656d9…` bounding box | `y ∈ [0, 0]` | `cadqaprog:b1fe9cc7…` |
| `89253be4…` region volume | `0` | `cadqaprog:b1fe9cc7…` |
| `ccb5fef1…` solid state volume | `0` | `cadqaprog:b1fe9cc7…` |

The same pair of programs also produces the only membership row, which asks
whether `(32.4, 0.1, 26.5)` lies inside that solid and answers `true`: the point
is 0.1 mm off a zero-thickness surface, and the recorded probe margin is 0.028.

**Evidence.** Both programs reproduce in CadQuery. `b1fe9cc7…` revolves an
`XZ` polyline about `[0,0,0]–[0,0,2]` and yields a valid solid of volume `0.0`
with bounding box `y ∈ [-1e-7, 1e-7]`. The `25e24caf…` profile is a closed
65-edge wire that does not bound a face: `Face.makeFromWires` returns area
`-4.5e-13` with `isValid() == False`. A census over the graph finds exactly
these two programs (`02c` `solid_state.is_solid` is `true` for both) and four
entities with zero area; no other final state has zero volume or a zero-extent
box.

**Why it matters.** A zero answer is not a measurement a dataset should ask
for, and the membership row is wrong in substance: the classifier applied its
margin to a degenerate body. The kernel-oracle differential that exists to find
this class was not run, because the release is `skeleton`.

**What to do.** Add an acceptance gate where the shape is known: `02b` rejects a
final state whose volume is below the tolerance band, and `02c` records
`is_solid: false` for a zero-volume body; `03b` then cannot bind it. Separately,
a profile whose wire does not bound a valid face is not a target. This is a new
gate, so it lands in `02b-execute-cadquery.md` and `02c-build-cad-graph.md`
before the code.

### B7 — region centroid is the origin

**Observed.** 19 of the 22 region-position tasks answer exactly `(0, 0, 0)`,
all of them `warmup` with one reasoning step; the other three answer
`(0, 34.126, 0)`, `(-10, 89, -14)`, and `(0, 0, -1)`.

**Where.** The region node carries a sign in the graph
(`attributes.region.region_sign`) but no shape; the centroid comes from the
measurement on the region. If the region is the material a feature removes from
a body centred on the origin, `(0,0,0)` is the correct centre of mass and the
cell is merely low-diversity. If the region is the tool body, the answer is
wrong.

**Why it matters.** A cell whose answer is the origin in 86% of its rows is
guessable, and a reviewer cannot tell a correct answer from an unimplemented
one.

**What to do.** Confirm which body the region measurement reads, by taking one
of these rows, drawing both bodies, and comparing. If the answer is correct,
cap the cell: the warmup subset should not spend 19 rows on a constant answer.
This is the one item I would raise to the owner as a question rather than a
defect.

### B8 — P1 provenance vocabulary in a P0 release

**Observed.** 155 rows carry a `provenance` clue, all of them a single-clue
CadQuery profile area task. Each clue names the program line:

```text
What surface area does the target CadQuery profile have?

1. The target CadQuery profile is the result of the close operation on program line 36.
```

**Why it matters.** `DS-REQ-43` moved provenance to P1 on 2026-11-29, and the
release manifest declares `implementation_scope: p0`, so the release contains
vocabulary it says it does not implement. The clue is also the shape
`task-structure.md` section 2.2 rejects: a pre-registered unique name ("the
close operation on program line 36") whose result does not depend on the
candidate set, which is a lookup rather than a reasoning step.

**What to do.** Either the constructor's scope filter drops provenance in a P0
run, or the release manifest is honest about the scope. The second is not free:
the balance policy also has to stop requesting it. The line-number clue should
be removed in either case, because it collapses the task reasoning step count.

### B9 — `facing ±x` is decided by a `1 - 1e-9` dot product

**Observed.** 1,496 clue references are a direction phrase (`a face facing -y`).
`graph.go::facesAxis` accepts a face whose outward normal satisfies
`dot(normal, axis) > 1 - 1e-9`, so a face tilted by about `4.5e-5` radians is
already not facing that axis.

**Evidence.** Task `cadqatask:06f8bbe4…` asks for the length of an edge with
`centroid X > -1.25` that is an edge of a face facing `-y`. My independent
reading of the prompt keeps 56 edges (lengths 5, 5.000766, 16, 24, 200.15,
200.17); the pipeline keeps 19, all length 5, because the x=100 faces carry a
1° tilt and fail the test. The task is correct under the implementation, but a
reader cannot tell a 1° face from a `-y` face.

**Why it matters.** `predicate_margin` covers measurement predicates, not
categorical direction. A boolean operation that leaves a normal with a `1e-8`
error changes the reference set with no margin, so the same program can produce
a different task across kernel builds. That is also a rerun-determinism risk,
though not one I observed in this release.

**What to do.** Give the direction predicate a stated margin (for example a
1° band, or the same clear-case margin scaled by the solid diagonal), and say
in the clue text what "facing" means. This is a contract question for
`task-structure.md` section 2.2 and `graph-content.md`, so it is an open
question for the owner before code.

### B10 — prompt copy is hardcoded in Go

**Observed.** `04-render-prompt-and-choices/render_reference.go:97` composes
`determiner + " " + noun + " facing " + axis`, and
`03b-construct-task-definitions/facts.go:560` composes
`fmt.Sprintf("%s facing %s", noun, set.axis)`. The determiner itself
(`"a"`/`"the"`) is code.

**Why it matters.** `AGENTS.md` and `prompt-templates.md` require every
LLM-facing string to live in `generator/config/prompts.yaml`, so a wording
change is a template change with a version bump. These two strings escape that
rule, and B5 is the proof that the escape costs quality: the article rule is
neither in the data nor checked by the template validator.

**What to do.** Move the reference phrases (`facing`, determiner forms,
"touching the … of the axis-aligned bounding box") into a `dataset.reference.*`
template group and render them from there. That also puts B5's fix under the
version bump.

**Resolution (2026-11-29).** The owner keeps reference-phrase composition in
Go: a template group would need one ID per condition and set-size pair, or
Jinja-style composition, which is harder to write and validate than the typed
switch in `04`. The phrase grammar is now a documented closed vocabulary in
`prompt-templates.md` section 4 and is pinned by the `04` render test
([`DS-ADR-26`](../../docs/dataset/implementation/decisions.md#ds-adr-26--04-composes-the-reference-phrase-it-does-not-template-it)).
The rest of "prompt copy is data" is unchanged. `03b`'s unused prose builder was
removed so it stores typed facts only; it composed no LLM-facing string.

### B11 — the answer-equivalent set reaches 184 entities

**Observed.** 2,386 tasks have an answer-equivalent set larger than one
entity; 78 have at least 20, and the maximum is 184
(`cadqatask:c9544399…`, an edge length of 12). The prompt still says "the target
edge".

**Why it matters.** `DS-REQ-15` allows several entities to share the answer, so
this is not a defect. But it means the clue chain does not identify the entity
the prompt names, and with B3's tolerance the set is computed at a tolerance
that can group distinct values (5.0 and 5.000766 are one answer at 0.5 and two
at 0.0005). A reviewer who checks "is the target unique?" will find that it is
not, in a third of the release.

**What to do.** No change required by this review. Two follow-ups: recompute the
sets after B3 lands, and state an upper bound on the set size in
`b-answer-semantics.md` if a task is meant to be about one entity.

### B12 — the release mix misses the balance policy

**Observed.** Task reasoning step shares 1/2/3/4/5 = 11.4 / 16.0 / 52.3 / 20.3 /
0.0 percent against a policy of 5 / 15 / 40 / 25 / 15; tasks 8,132 against a
minimum of 10,000; warmup 11.4% against 5%; three or more steps 72.6% against a
floor of 80%. Answer meanings present: eight of twelve (`distance`, `angle`,
`material change`, and `topology change` have no row); target categories: six of
seven (`operation` has none). The deficit ledger holds 1,573 entries with 1,868
tasks still owed, and `choice_pool_valid` (1,334) and `no_cover` (2,368) account
for most rejections.

**Why it matters.** This is expected for a `skeleton` export, and the manifest
says so: `checks` holds one row, `graph_completeness`, so no balance or
coverage check ran. It is logged because a reader of the release cannot tell
the mix drift from an accepted state.

**What to do.** Nothing here until the release is exported with the full
validation mode. The four missing answer meanings and the missing target
category are the `P0-W4b` vocabulary gap, not a balance miss, and they are
already tracked by the plan.

## 3. What is good

- **Answers are right.** 67 of 67 sampled rows that can be recomputed from the
  final solid match CadQuery/OCP at the stated precision; two clue chains
  resolved by hand (`cadqatask:7891ebea…` leaves six edges of one length,
  `cadqatask:fda31526…` leaves one edge) agree with the gold answer.
- **Definitions are internally consistent.** Every definition carries 14
  passing validity checks, `answer_sha256` matches between `03b` and `04`,
  `prompt_sha256` reproduces, `clue_types` matches the reduction-form profile,
  and no prompt or task is duplicated.
- **Splits are clean.** No program family spans two splits, no program belongs
  to two families, and the largest program contributes 9 tasks (0.11%).
- **Answer columns are typed correctly.** One non-null answer group per row,
  evidence references present everywhere, and `choices[].candidate` equals the
  option text the prompt shows.

## 4. Proposed order

1. **B2** first: it is a five-line change in one function and it removes an
   answer leak from every identity row.
2. **B3** next: a tolerance change is local and it changes the scores of rows
   that currently pass with half an answer.
3. **B6**: a gate, so it is a document change first, then `02b`/`02c`.
4. **B1** needs the owner's rule before code; it is the largest change and the
   only one that rewrites a contract sentence.
5. **B4**, **B5**, **B10** together: one renderer pass over number text and
   reference phrases, with the template group move in the same change.
6. **B7** and **B9** are owner questions, not work items.

## 5. Reproduction

```bash
# 100-row stratified sample, compact form
uv run python runs/manual_verification/w5-plan-full-pool/review/sample.py

# independent answer check over the sample: re-executes each program and
# recomputes the answer with CadQuery/OCP, then reports mismatches
uv run python runs/manual_verification/w5-plan-full-pool/review/verify_answers.py
```

The flagged task IDs in section 2 open in the dataset browser by pasting them
into the search box; `search` matches `task_id`, `program_id`, and prompt text.
