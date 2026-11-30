<!-- dont-say: allow-file -->

# First dataset release — bug review, 2026-11-29

**Status:** review record, 2026-11-29, updated 2026-11-30 after `B13` landed.
It logs what a review of the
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

| ID | Finding | Scope | Class | Blocks the release | State |
|---|---|---|---|---|---|
| B1 | A choice option is a conjunction of every distinguishing fact | 962 | design defect | yes | fixed, `ed821e5` |
| B2 | The correct choice is the last option 48% of the time | 962 | code defect | yes | fixed, `ef16d47` |
| B3 | Grading tolerance is up to 50% of the answer | 640 | code defect | yes | fixed, `dba14be` |
| B4 | Scientific notation in prompt prose and `number_text` | 1,388 | code defect | no, but shipped | fixed, `bb900d2` |
| B5 | `a edge` instead of `an edge` | 1,708 | code + doc gap | no | fixed, `1cd8a07` |
| B6 | Degenerate geometry accepted as a task target | 4 | missing gate | yes | fixed, `ed34d2d` |
| B7 | Region centroid is the origin in all but three rows | 19 | task-selection defect | no | open: 18 trivial, 1 degenerate, 1 tool body |
| B8 | P1 provenance vocabulary in a P0 release | 155 | scope leak | yes | open |
| B9 | `facing ±x` is decided by a `1 - 1e-9` dot product | 1,496 clues | open question | unknown | open |
| B10 | Prompt copy is hardcoded in Go | all | contract breach | no | open |
| B11 | The answer-equivalent set reaches 184 entities | 78 | by design, revisit | no | open |
| B12 | The release mix misses the balance policy | all | expected in skeleton | no | open |
| B13 | Counts are stated as clues after `DS-REQ-45` removed them | 1,583 | stale vocabulary | yes | fixed, `6ea9cbe` |

B1–B3, B6, and B13 are the ones I would fix before the owner's manual pass,
because the manual pass cannot judge a row whose options are 6 kB of run-on
text, whose grading tolerance accepts half an answer, whose gold answer is zero
because the program built nothing, or whose clue asks about a kernel-topology
count that is both fractional and invisible.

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

**Evidence.** 904 of the 962 multiple-choice rows repeat the target noun
phrase more than twice inside one option. Distinguishing facts per option:
median 42, 90th percentile 117, maximum 1,463. Rendered option: median 3,782
characters, mean 6,352, maximum 150,033, and 6,307 options exceed 500
characters. Median prompt for an identity row 36,686 chars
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

**Fixed 2026-11-29 in `ef16d47`.** The final pool now sorts by a
domain-separated label hash, `sha256(task_id, "choice-label", candidate)`,
while selection keeps its original hash, so the kept set is unchanged and the
gold position is uniform. `Test03bGoldLabelDoesNotTrackSelection` pins it. The
check is re-run with the `census` subcommand in section 5, which reports the
position distribution per pool size; the row is `clear` when no position holds
more than a quarter of its pool size.

The original recommendation, kept for the record: assign labels after the pool
is final, from a hash that is independent of selection: for example sort the
kept entries by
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

**Fixed 2026-11-29 in `dba14be`.** The place is now read from the value
rounded to four significant figures, so `2` states `0.0005` and `1e4` states
`5`, and a point or bounding box takes the coarsest component. `DS-REQ-14` now
says the last stated place is a property of the stated precision, not of the
printed text. The `census` subcommand recomputes the rule and reports how many
rows still disagree with it; it reads `clear` when that count and the share
above 1% are both zero.

The original recommendation, kept for the record: derive the tolerance from the
significant-figure count, not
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

**Fixed 2026-11-30 in `bb900d2`.** `shared.CanonicalDecimalText` formats at four
significant figures and rewrites an exponent form in fixed notation, so `1e-09`
is `0.000000001` and `2.238e+04` is `22380`; `03a`, `03b`, `04`, and `05` use
it, and the Python oracle prelude and the release reader match. `05` now blocks
an exponent in the prompt prose, a choice candidate, `number_text`, the
tolerance, or the probe text, so the gate is a release rule rather than a
census. The answer text is hash input, so an affected definition gets a new
`definition_sha256` and `answer_sha256`; the support table is regenerated. The
census's `notation` finding now counts `number_text` and choice candidates too,
so a re-export should read `clear`; run0007 predates the fix and still reads
open there.

### B5 — `a edge` instead of `an edge`

**Observed.** 1,708 rows, 70,774 occurrences: `… the centroid Z coordinate of a
edge whose centroid Z coordinate is less than -2.505`.

**Where.** `04-render-prompt-and-choices/render_reference.go:66` chooses `"a"`
or `"the"` and never `"an"`;
[`prompt-templates.md`](../../../docs/dataset/implementation/prompt-templates.md)
section 4 documents the same two forms. `edge` is the only vowel-initial noun in
the reference vocabulary, so the defect is bounded but visible in a fifth of the
release.

**Why it matters.** Wording quality in training data; nothing depends on it.

**Fixed 2026-11-29 in `1cd8a07`.** The renderer picks the indefinite article
from the reference phrase's first sound, `prompt-templates.md` states the three
forms, and `render_reference_test.go` pins the choice. `census` counts
`a edge` again on a re-export; run0007 predates the fix, so it still reads
open there.

### B6 — degenerate geometry accepted as a task target

**Observed.** Four rows answer zero or a zero-thickness extent:

| Row | Answer | Entity the answer measures | Program |
|---|---|---|---|
| `096128f7…` profile area | `0` | the CadQuery profile (`op:000005`) | `cadqaprog:25e24caf…` |
| `5c5656d9…` bounding box | `x ∈ [-100, 100], y ∈ [0, 0], z ∈ [-100, 100]` | the final solid state (`op:000003`) | `cadqaprog:b1fe9cc7…` |
| `89253be4…` region volume | `0` | the `added` region of the revolve | `cadqaprog:b1fe9cc7…` |
| `ccb5fef1…` solid state volume | `0` | the final solid state (`op:000003`) | `cadqaprog:b1fe9cc7…` |

The bounding-box row is not a zero-extent box: only `y` has zero extent, while
`x` and `z` each span 200 mm. The body is a flat disc of radius 100, not a
three-dimensional solid.

The same pair of programs also produces the only membership row, which asks
whether `(32.4, 0.1, 26.5)` lies inside that solid and answers `true`: the point
is 0.1 mm off that zero-thickness plane, and the recorded probe margin is 0.028.

**Evidence.** Both programs reproduce in CadQuery:

- `25e24caf…` measures `wp5.close()`, a closed 65-point polyline. The lower lobe
  is the point-mirror of the upper lobe with the opposite winding; their signed
  areas are `-664` and `+664`, so the closed wire's net area is exactly `0`.
  `Face.makeFromWires` returns area `-4.5e-13` with `isValid() == False`, and
  `extrude(71)` is also invalid with volume `-1.8e-12`. The final union
  `result` is valid at volume `901,975.5`, which is what a viewer shows: the
  degenerate entity is the intermediate profile, not the finished part.
- `b1fe9cc7…` calls `Workplane("XZ").revolve(360, [0,0,0], [0,0,2])`. CadQuery
  resolves the axis in workplane-local coordinates; on `"XZ"`, local `+z` is
  the plane normal `(0,-1,0)`, so the profile is spun in its own plane and
  `clean()` reduces it to two coincident faces of area `31,415.93` and one
  circular edge. The stored state is `is_valid = true`, `is_solid = true`,
  volume `0.0`, with that flat-disc box. Revolved about the intended global
  `Z`, the same profile gives a real solid: volume `2,521,547`, `z ∈ [0, 256]`.
- The `b1fe9cc7…` profile itself is healthy: `op:000002` area is `12,410.0`.
  Its degeneracy appears only after the revolve.

A census over the graph finds exactly these two programs (`02c`
`solid_state.is_solid` is `true` for both) and four entities with zero area; no
other final state has zero volume or a zero-extent box.

**Why it matters.** A zero answer is not a measurement a dataset should ask
for, and the membership row is wrong in substance: the classifier applied its
margin to a degenerate body. The kernel-oracle differential that exists to find
this class was not run, because the release is `skeleton`.

**What to do.** Two gates, one for each defect:

- `02b` rejects a closed CadQuery profile whose wire set does not bound a
  valid positive-area face, as `geometry_capture` (`corpus_defect`). This
  removes `25e24caf…`; a closure the kernel cannot measure is not given an area
  of zero.
- `02c` rejects a program whose final state is degenerate, as
  `degenerate_final_state` (`corpus_defect`) next to `invalid_final_state`.
  Degenerate means volume at or below the absolute volume tolerance, or a
  bounding-box extent at or below the same tolerance. This removes `b1fe9cc7…`
  before graph assembly, so the zero-volume solid and region targets never bind.

The state gate belongs at `02c`'s accepted-graph boundary rather than `02b`'s
capture, for the reason `EX-32` gives for `invalid_final_state`: `02b` records
what the kernel returned, and the accepted-graph boundary owns the "cannot
support a task" rule. `is_solid` keeps its capture meaning ("contains at least
one solid") and is not redefined. The gates land in
`02b-execute-cadquery.md`, `02c-build-cad-graph.md`, and
`extraction/validation.md` before the code.

**Fixed 2026-11-29 in `ed34d2d`.** `02b` rejects a profile whose wire set does
not bound a valid positive-area face (`geometry_capture`, `corpus_defect`), and
`02c` rejects a degenerate final state (`degenerate_final_state`,
`corpus_defect`) after `invalid_final_state`. The rule owners are
`02b-execute-cadquery.md`, `02c-build-cad-graph.md`, `extraction/validation.md`,
and `EX-34`; the runtime extractor moved to `7`, the graph rule set to
`cadqa-graph-rules-w10`, and `graph_builder` to `7`, and a checked-in
invalidation rule recomputes existing `02b` units.

### B7 — region centroid is the origin: reproduced, one row is a tool body

**Question.** 19 of the 22 region-position tasks answer exactly `(0, 0, 0)`,
all of them `warmup` with one reasoning step; the other three answer
`(0, 34.126, 0)`, `(-10, 89, -14)`, and `(0, 0, -1)`. Is that the correct
centre of mass of the material the feature adds or removes, or is it an
unimplemented centroid that falls back to the origin?

**Where the region comes from.** `runtime.md` and `s02b_regions.py` define a
region as the material one operation changes: the whole after state for a
construction, `after - before` for added material, `before - after` for removed
material, and nothing for `modify`. The region node carries only the sign; the
centroid is the region row's `centroid` column in `02b`.

**Reproduced.** `check_release_findings.py region` resolves the target region's
operation from the graph, re-executes the program, and compares the gold with
the body the operation creates and with the material delta. The 22 rows fall
into four groups:

| Group | Rows | Target region | Gold vs recomputed | Verdict |
|---|---|---|---|---|
| Warmup, origin primitive | 18 | the construction body (`box`/`cylinder`), centred on the origin | exact | correct, trivial |
| Warmup, zero-volume revolve | 1 (`37ee2ccf…`) | the construction body of `b1fe9cc7…`, volume `0` | exact but meaningless | B6 defect |
| Main, removed material | 1 (`5233e2c1…`) | `wp29.cut(...)`, `899.95` at `(0,34.126,0)` | exact | correct |
| Main, tool body | 1 (`57a83abd…`) | `wp31.extrude(-4)`, the cylindrical cutter at `(-10,89,-14)` | exact | wrong premise |

Representative recomputations:

| Task | Region sign | Operation | Gold | Creates | Delta |
|---|---|---|---|---|---|
| `0274c3f5…` | added | `wp1.cylinder(...)` | `(0,0,0)` | `4.96e6` at `(0,0,0)` | previous state is not a body |
| `57a83abd…` | added | `wp31.extrude(-4)` | `(-10,89,-14)` | `2123.72` at `(-10,89,-14)` | previous state is not a body |
| `5233e2c1…` | removed | `wp29.cut(...)` | `(0,34.126,0)` | `6.05e5` at `(-0.043,0.043,0)` | `899.95` at `(0,34.126,0)` |

So the measurement is not a fallback. For an added region the answer is the
centre of mass of the body the operation creates; for a removed region it is
the material delta. Eighteen zero rows are `box`/`cylinder` primitives whose
construction region is the whole body, centred on the origin; `(0,0,-1)` is a
box with asymmetric z extents `[-4,2]`, also correct.

**The one real defect.** `57a83abd…` targets the *tool body* of a cutter.
`wp32 = wp31.extrude(-4)` builds a cylinder that `wp35 = wp29.cut(wp34)` is
meant to subtract from a 1 mm tube. All twelve cutter bodies have a
zero-volume intersection with the tube (`intersect` is `0` for `wp10`, …,
`wp76`), so every cut is a no-op: the state after each cut and the final
`wp77` all measure `34730.306785 mm³`, exactly the tube volume, and the states
agree to twelve digits. The graph therefore has 13 `added` regions and no
`removed` one, and the target is a floating cylinder that is never material of
the part. This is exactly the case B7 asked about ("if the region is the tool
body, the answer is wrong"), and it is not a measurement bug: the binding
accepts a construction region that no final state contains.

**Why it still matters.** A cell whose answer is the origin in 86% of its rows
is guessable, and nothing in the release marks it as a warmup. The
`57a83abd…` row is worse than low diversity: its premise is wrong, and the
region candidate set is `MC-113`, which is still open.

**What to do.** No measurement change.

- Cap the warmup cell so the subset does not spend 19 rows on one constant
  answer.
- Remove the degenerate `37ee2ccf…` row with B6's gate.
- Settle `MC-113`: a region candidate must be a region of the final state, or a
  clue must name the operation, and a construction region of a tool body that
  no later operation uses is not a target. `57a83abd…` is the concrete
  counterexample that keeps this open.
- The no-op cuts in `57a83abd…` are a program question, not a region question:
  the cutter and the tube do not intersect. Decide whether such an operation is
  a failure record or a legitimate zero-change operation before treating the
  empty removed-region set as correct.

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
`dot(normal, axis) > 1 - 1e-9`, so a normal off the axis by about `4.5e-5`
radians is already not facing that axis.

**Reproduced.** `check_release_findings.py facing` on
`cadqatask:06f8bbe4…`, the task whose target is an edge of a `-y` face: the
program has 90 faces. Twelve pass the exact test at `0.000000°`; the next two
(areas 3,237 and 1,800, the x=100 walls) sit at **`1.002574°`**. Nothing lies
between. So the reference set is 12 faces and would be 14 under any rule with a
margin of about `1.003°`, and no threshold between `0` and `1.003°` changes
the answer. The task is correct under the implementation; a reader cannot tell
whether "facing `-y`" includes a wall tilted by one degree, and the pipeline
decides it with a `1e-9` cliff.

**Why it matters.** `predicate_margin` covers measurement predicates, not
categorical direction. A boolean operation that leaves a normal with a `1e-8`
error moves a face across the cliff with no margin, so the same program can
produce a different task across kernel builds. That is also a rerun-determinism
risk, though not one I observed in this release.

**What to do.** Give the direction predicate a stated margin (for example a
1° margin, or the same clear-case margin scaled by the solid diagonal), and say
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
([`DS-ADR-26`](../../../docs/dataset/implementation/decisions.md#ds-adr-26--04-composes-the-reference-phrase-it-does-not-template-it)).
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

### B13 — counts are still stated as clues, and a face's vertex count is topological

**Observed.** The owner rejected
`cadqatask:001234c674f30466bf29d1103add22c970cfec25053e66b9bd4bf6bc8af71157`
because its first clue reads:

```text
1. The target edge is an edge of a face whose vertex count is greater than 4.5.
```

Two things are wrong with the sentence: a vertex count is an integer, so a
fractional threshold is not the quantity the noun names; and a face's vertex
count is a B-rep topological count, not the corners a reader sees.

**Evidence.** 1,583 of 8,132 prompts state a face, edge, or vertex count as a
condition (`census` B13). 1,317 of those state a fractional threshold such as
`greater than 4.5`, `less than 1.5`, or `greater than 10.5`; 1,028 are the
vertex-count form. The observed task's final state has 51 faces: the cylinders
report 2 or 4 vertices and the large conical face reports 32. Those numbers are
not a bug in the graph's count. A plain OCCT cylinder face has two vertices, the
seam edge's endpoints at the top and bottom; each boolean split or chamfer
intersection adds boundary edges and their endpoints, and the 32-vertex cone is
the outer revolved face pierced by sixteen holes. The graph definition is
"distinct vertices reached by the face's edges", which is exactly that
topological count.

**Where.** `DS-REQ-45` (accepted 2026-11-29, `a6ec510`) removed counts from the
task-clue measurement list: "Count is an answer meaning, not a task clue ... no
P0 or P1 task states a count as a condition on the target." The constructor was
not changed with it.
`03b`'s `graph.go::acceptedMeasurementNames`
still returned `face_count`, `edge_count`, and `vertex_count` for
`solid_state` and `face`. `facts.go::measurementSpecs` then emitted a property
threshold for each adjacent pair, and `graph.go::measuredObjectSets` emitted the
same cut as a reference condition. Thresholds come from
`facts.go::cutThreshold`, the canonical midpoint of two adjacent readings, so
the adjacent counts 4 and 5 become `4.5` rather than a boundary a count could
have.

**Why it matters.** This is a contract breach, not a formatting preference. It
also produces the worst kind of clue: the model is asked to count B-rep vertices
it cannot see, including seam and split vertices, and the prompt states a
fraction the quantity cannot take. `DS-REQ-45` rejected count clues for the
yield reason too: on the prismatic pool a count is usually constant or already
selected by surface kind, position, area, or `adjacent_to`.

**Fixed 2026-11-30 in `6ea9cbe`.** The three counts leave
`acceptedMeasurementNames`; they stay stored graph measurements and the
solid-state Count answer still reads `face_count`, so the answer path is
untouched.
`TestCountsAreNotTaskClues` pins the list and checks that a synthetic graph with
count readings emits no count property, relation reference, or measured
reference set. The regenerated support table shifts its witness for several
cells and turns the step-5 cells supported, because the stale count facts were
rejecting constructions the remaining vocabulary covers.

The corner question is separate and stays open: should a face's `vertex_count`
mean geometric corners rather than every B-rep vertex? That is the face-side of
`task-structure` Q8 / `P2-W6`, now recorded there. No P0 prompt reads the
measurement meanwhile.

**Reproduce.**

```bash
uv run python tools/manual-verification/check_release_findings.py census \
  --release runs/manual_verification/w5-plan-full-pool/runs/run0007/release/current
```

The census reports `B13 [open]` on run0007, where it finds the 1,583 prompts
and names
`cadqatask:001234c674f30466bf29d1103add22c970cfec25053e66b9bd4bf6bc8af71157`.
Run0007 predates `6ea9cbe`, so the census on a re-export should read `clear`.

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

1. **B6**: a gate, so it is a document change first, then `02b`/`02c`. Done in
   `ed34d2d`.
2. **B1** needs the owner's rule before code; it is the largest change and the
   only one that rewrites a contract sentence. Done in `ed821e5`.
3. **B4** and **B10** together: one renderer pass over number text and
   reference phrases, with the template group move in the same change.
4. **B8** is a scope decision: drop provenance from a P0 construction, or say
   the release is not P0.
5. **B9** is an owner question, not a work item.

## 5. Reproduction

The release-wide numbers are recomputed by
`tools/manual-verification/check_release_findings.py`; the contract is
[`check-release-findings.md`](../../../docs/dataset/implementation/devtools/check-release-findings.md).

```bash
RELEASE=runs/manual_verification/w5-plan-full-pool/runs/run0007/release/current
GRAPH=runs/manual_verification/w5-plan-full-pool/runs/run0007/02c-build-cad-graph/parts
CHECK="uv run python tools/manual-verification/check_release_findings.py"

# B1, B2, B3, B4, B5, B6, B8, B11, B12, B13 in one pass, with task IDs
$CHECK census --release $RELEASE

# B7: the region answer against the created body and the material delta
$CHECK region --release $RELEASE --graph $GRAPH --task cadqatask:0274c3f5...

# B9: the facing predicate's margin, face by face
$CHECK facing --release $RELEASE --task cadqatask:06f8bbe4... --axis=-y

# B6: what the program that shipped a zero answer actually builds
$CHECK program --release $RELEASE --task cadqatask:89253be4...
```

`run0007` was exported before `ed821e5`, `ef16d47`, `dba14be`, `ed34d2d`,
`6ea9cbe`, and `1cd8a07` landed, so `census` on it still reports `B1`, `B2`,
`B3`, `B5`, `B6`, and `B13` open: the table predates the fixes. Re-export a run
at the current generator and the same command should report all six `clear`.
A `clear` means the number changed, not that the row-level review passed. The
100-row sample and the independent answer check are written for this run under
`runs/manual_verification/w5-plan-full-pool/review/`, which is not committed:
`sample.py` writes `sample-100.txt`, and `verify_answers.py` re-executes each
sampled program and recomputes the answer with CadQuery/OCP.

Task IDs open in the dataset browser by pasting them into the search box;
`search` matches `task_id`, `program_id`, and prompt text.
