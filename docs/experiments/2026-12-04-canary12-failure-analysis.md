# Canary12 failure analysis: seven tasks with no correct trial

Date: 2026-12-04 · Status: completed, read-only analysis. This record does not
change the dataset, the release, or the canary run.

## Purpose

The 2026-12-04 P1 canary (`canary12`) contains 88 tasks and runs three trials
per task in `no_tools` mode. Seven tasks were reported at `0/3`:

| Task | Step | Answer meaning | Target | Format |
|---|---:|---|---|---|
| `10cfc1ee…` | 2 | area | face | number |
| `4d1bfce0…` | 5 | area | face | number |
| `d2ef6858…` | 2 | area | face | number |
| `67565877…` | 9 | angle | face | number |
| `e63f7d34…` | 9 | position | region | coordinate |
| `edf6ccf9…` | 7 | position | region | coordinate |
| `1f59dd97…` | 1 | extent | solid_state | bounding_box |

This note asks a narrower question than "why did the LLM model fail?" It asks
whether each failure is a **prompt ambiguity** (the rendered question does not
determine the gold answer), an **exact CadQuery semantics error** (the executed
program is the gold, and the LLM model's mental execution diverges from it), or
a **reasoning error** in target selection. The program is the spec: the
executed CadQuery result is the gold. The distinction matters because a prompt
ambiguity is a prompt fix, while a semantics error is evidence about LLM model
capability.

The starting observation was `10cfc1ee`: the LLM model answers `20,106.19`,
while the gold answer is `14,674.38`. The gold is the result of the executed
program; the LLM model's reading of `union(wp12, wp18)` is not what CadQuery
2.8 executes.

## Hypothesis

Some of the seven `0/3` tasks are prompt ambiguities rather than executed-
geometry errors. Where the LLM model's answer diverges from the executed
program, the gold stands; the question is whether the prompt made the target or
the measurement ambiguous. The hypothesis is tested per task in
[Results](#results), not statistically.

## Method

- The canary table is
  `runs/manual_verification/canary-eval-2026-12-04/canary12/sample.parquet`.
  Its prompt-only view is `prompt-only.parquet`; the selection rule, split, and
  run plan are in `README.md` and `selection.json` in the same directory.
- The recorded submissions and transcripts are under
  `runs/manual_verification/canary-eval-2026-12-04/canary12/runs/no_tools/`.
  Each task has three `attempts.jsonl` rows and three transcript directories.
- The task definitions, clue checks, target bindings, and
  `answer_equivalent_set` values are in the `03b` parts of the input release:
  `runs/manual_verification/p1-mixed-main-2026-12-04-v20/runs/run0001/03b-construct-task-definitions/parts/`.
- The CAD graph entity kinds, measurements, and adjacency used below are from
  the matching `02c` parts:
  `runs/manual_verification/p1-mixed-main-2026-12-04-v20/runs/run0001/02c-build-cad-graph/parts/`.
- Each program was executed with the repository's CadQuery 2.8.0 in the same
  Python environment the generator uses. The executed geometry agrees with the
  graph and with the gold answer in every case.
- The LLM model is `deepseek-ai/DeepSeek-V4.1-Flash-1017`, reasoning effort
  `low`, `no_tools`, temperature `1.0`, seed `7`, three trials
  (`canary12/canary.toml`). The canary is a screen, not the final study setting.

This is a diagnosis of the recorded submissions, not a rerun of the evaluation.
The `0/3` column is the canary report; the submitted answers below are the
recorded responses.

## Run configuration

- Canary: 88 tasks, 12 per answer meaning where supply allows, all rows
  relabelled `test`; the selection rule is in `canary12/README.md`.
- LLM model: `deepseek-ai/DeepSeek-V4.1-Flash-1017` on DeepInfra, reasoning
  effort `low`, service tier `flex`, temperature `1.0`, seed `7`, three trials,
  `no_tools` mode.
- Runner concurrency: default (100 in-flight attempts). The canary is a screen,
  not the final study setting.
- Commands:

```bash
(cd generator && go build -o /tmp/opencode/cadqa-generator .)
runs/manual_verification/canary-eval-2026-12-04/canary12/run.sh
runs/manual_verification/canary-eval-2026-12-04/canary12/command.sh
```

- Hardware: the LLM model is API-hosted, so no local GPU was used. The program
  execution and geometry checks in this analysis ran locally on CPU with
  CadQuery 2.8.0.

## Results

| Task | Submitted | Gold | Primary cause | Class |
|---|---|---|---|---|
| `10cfc1ee` | `20106.19` (three trials) | `14674.379284918` | The LLM model reads `union(wp12, wp18)` as a three-way union; CadQuery 2.8 binds `wp18` to `clean`, so the executed program drops ring 3 | LLM model reasoning (CadQuery API) |
| `4d1bfce0` | `47877.87` (three trials) | `58251.410982862` | Same program; LLM model uses r=60, the executed inner cylinder is r=73 | LLM model reasoning (CadQuery API) |
| `d2ef6858` | `2103.55` (three trials) | `1051.773086954` | Two identical conical faces; LLM model sums both. Prompt fix: the answer-equivalent target convention | Prompt ambiguity |
| `67565877` | `90`, `90`, one no-submission | `0` | LLM model chooses a cylindrical fillet; question omits `outward normal` | Prompt gap + reasoning |
| `e63f7d34` | `(-72.75, 0, 0)`; `(0, 0, 0)` twice | `(0, 98.01742532, 0)` | The conventions block defines one operation's removed material; LLM model picks the `-x` cut or the box centre | LLM model reasoning (reference) |
| `edf6ccf9` | `(0, 73.5556, -94)` (two trials) | `(0, 15.666666667, -94)` | Local y sign on the CadQuery workplane for `<Z` is wrong; LLM model also selects the rear tab | LLM model reasoning (geometry) |
| `1f59dd97` | bbox `z max 142.809`, `y min -73.616` | bbox `z max 84.672`, `y min -44.547` | LLM model stops before the final `cutThruAll` and `fillet` | LLM model reasoning (geometry) |

## Failure classes

### 1. The program is the spec: a CadQuery API trap

Affected: `10cfc1ee`, `4d1bfce0`. The same program also produces `1c4bb69d` in
the canary. The gold is correct: the executed program is the task.

The program builds three coaxial annular rings:

- ring 1: radius 87–100
- ring 2: radius 73–87
- ring 3: radius 60–73

The last line is:

```python
wp19 = wp6.union(wp12, wp18)
```

In CadQuery 2.8 the signature is:

```python
Workplane.union(toUnion=None, clean=True, glue=False, tol=None)
```

There is no second solid parameter. `wp18` is bound to `clean`, so ring 3 is
silently discarded. The executed final solid is the annulus 73–100, not 60–100.

The arithmetic is exact:

- `10cfc1ee`: the LLM model answers `20,106.19 = π(100² − 60²)`, the intended
  top annulus. The gold is `14,674.379 = π(100² − 73²)`. The difference is
  exactly the top face of the dropped ring, `π(73² − 60²)`.
- `4d1bfce0`: the LLM model answers `47,877.87 = 2π·60·127`, the intended inner
  cylinder. The gold is `58,251.411 = 2π·73·127`, the actual inner cylinder.

The LLM model's transcripts reason carefully about whether a union merges the
rings; they never question that the second positional argument might be
`clean`. The code says "union these two solids"; CadQuery 2.8 says "union only
the first and use the second as a flag". The LLM model's answer is the geometry
a three-way union would build, not the geometry this program executes.

This is the clearest example of the program-as-spec rule. A no-tools solver has
to know the exact CadQuery 2.8 API; a `cadquery` tool arm would execute the same
program as the gold and reach the same solid. No program change is implied.

### 2. A target set with one answer is phrased as one target

Affected: `d2ef6858`.

The final solid has exactly two conical faces, one from each `cskHole`
operation. Both have area `1051.773086954`. The task definition records
`answer_equivalent_size: 2` and two subjects in `answer_equivalent_set`, both
with the same answer.

The prompt says "The target face has a conical surface", and the question says
"What surface area does the target face have?" The LLM model returned
`2 × 1051.773086954 = 2103.55`, i.e. it treated the target as the set of
conical faces and summed them.

The scalar-target rule allows a non-unique subject when the answers are equal
([`task-structure.md` §2.2](../dataset/requirements/task-structure.md#22-task-clue)).
The wording does not tell the reader whether "the target face" means one
representative face or the whole matching set. A single-face answer and a
set-sum are both defensible readings; only one is graded correct. The fix is
the answer-equivalent target convention in the dataset prompt's conventions
block. It renders when the answer-equivalent set holds more than one entry and
says the target is one of the matching candidates and the answer is not a total
over all of them
([`prompt-content.md` §1.1](../dataset/requirements/prompt-content.md#11-conventions-block)).
The eval harness sends the release prompt unchanged, so it receives the same
sentence; the dataset browser's gold-record view carries the same copy.

### 3. The angle question omits the normal

Affected: `67565877`.

The gold target `f6b3b796` is a small planar face:

- outward normal `+z`
- area `26`
- centroid `(87, 0, -11.5)`

The gold answer is `0`: the angle between the outward normal and `+z`. The
rendered question is:

> What is the angle between the target face and the +z axis?

The measurement is the face-axis angle defined as the angle between the
**outward normal** and the axis. The question template omits `outward normal`.
For the gold horizontal face, the literal angle between the plane and the
`+z` axis is `90`; the normal-axis angle is `0`. The LLM model answered `90`.

The LLM model also chose a cylindrical fillet face and treated its point normal
as the face normal. That candidate is invalid under the dataset's rule because a
cylindrical face has no single outward normal, but the prompt never states that
face angles are defined on planar faces. The LLM model's own transcript debates
the plane-versus-normal reading and settles on `90` after choosing the fillet.

So this task combines a reasoning error (wrong target) with a prompt gap (the
question does not state the measurement it uses, and the target set does not
state that the angle requires a planar face).

### 4. Reference resolution: one operation's removed material

Affected: `e63f7d34`.

The program has four removed regions:

| Operation | Centroid | Volume |
|---|---|---:|
| `+x` cut | `(72.75, 0, 0)` | 54,285 |
| `-x` cut | `(-72.75, 0, 0)` | 54,285 |
| `+y` cut | `(0, 98.017, 0)` | 57,997.5 |
| `-y` cut | `(0, -98.017, 0)` | 57,997.5 |

The gold target is the `+y` cut. The prompt says:

> The center of mass Y coordinate of the target removed material is greater
> than the center of mass Y coordinate of **the material a CadQuery operation
> removes**.

and:

> The volume of the target removed material is less than the volume of **the
> material a CadQuery operation removes** whose center of mass Y coordinate is
> less than 49.01.

The conventions block defines added material as "the material a CadQuery
operation's result contains that the state before it did not", and removed
material as the material the earlier state contained that the result does not.
So "the material a CadQuery operation removes" names **one operation's removed
material**, not the union of all four. The clue chain then has to select which
operation the target is.

The LLM model's transcript treats the question as ambiguous and considers which
operation is meant. One trial answers the `-x` cut, two answer the box centre.
That is a failure to resolve the reference chain, not a prompt ambiguity. An
optional readability change would be "some material a CadQuery operation
removes", but the current phrase is already defined by the conventions block.

### 5. Reasoning errors that are not prompt ambiguities

Affected: `edf6ccf9`, `1f59dd97`.

`edf6ccf9` is a CadQuery workplane-orientation error. The gold target is the
bottom triangular tab:

- centroid `(0, 15.666666667, -94)`
- volume `21,120`

The LLM model selected the rear rectangular tab and computed
`(0, 73.5556, -94)`. The true rear tab is `(0, -41.556, -94)`. The LLM model
assumed local `+y` on the CadQuery workplane for `<Z` maps to global `+y`; it
maps to global `-y`. Its `73.5556` is `16 + 57.5556`; the true value is
`16 − 57.5556`. The same sign error made the rear tab appear to satisfy clue 1,
so the LLM model picked the wrong target as well.

This is a CadQuery-semantics error. The prompt's frame sentence does not define
the local axes of a CadQuery workplane on a face, but deriving them from the
program is part of the task. A compute tool would catch it.

`1f59dd97` is a premature-stop error. The submitted bounding box matches the
state after the four unions exactly:

- `z max = 142.809282246`
- `y min = -73.615786741`

The final operations are:

```python
wp27 = wp26.faces(">Z")
wp28 = wp27.workplane()
wp29 = wp28.pushPoints([[-34, -33], [-34, 33], [34, -33], [34, 33]])
wp30 = wp29.circle(15)
wp31 = wp30.cutThruAll()
wp32 = wp31.edges("|Z")
wp33 = wp32.fillet(1)
```

The selected `>Z` face is on a long tab, so `cutThruAll` removes the tab ends
and the final bbox becomes:

- `z max = 84.671514831`
- `y min = -44.546903033`

The LLM model considered whether the holes could change the extents and
dismissed the possibility ("holes likely not at max extents"). That is a
reasoning error; the program is explicit that the final `result` includes these
operations.

## Interpretation

Seven tasks are too few to estimate a population failure rate, and this canary
is a low-effort screen. The useful result is the composition:

- **Two failures are one exact CadQuery API semantics error.** `10cfc1ee` and
  `4d1bfce0` share a program where the LLM model reads a two-argument `union`
  as a three-way union. The gold is the executed geometry; the LLM model's
  answers are the geometry a different API reading would build.
- **One failure is reference-chain resolution.** `e63f7d34` defines one
  operation's removed material, and the LLM model picks the wrong operation or
  the box centre.
- **Two failures are prompt ambiguity, with a reasoning error layered on one.**
  `d2ef6858` asks for "the target face" when two faces have the same answer;
  `67565877` asks for a face-axis angle without naming the normal and allows a
  non-planar target to look viable.
- **Two failures are geometry reasoning errors.** `edf6ccf9` gets the CadQuery
  workplane local-y sign wrong and selects the rear tab. `1f59dd97` stops before
  the final cut and fillet.

The `10cfc1ee` case is the most important because it shows the program-as-spec
rule sharply: the gold is the executed result, and the LLM model's answer is
the result of a different reading of the CadQuery API. That is a valid test of
exact API semantics, not a dataset correction.

## Recommendations

1. **Keep the program as the spec; do not normalize the multi-argument union.**
   The executed program is correct, and rewriting `union(a, b)` as sequential
   unions would change the gold. If the goal is geometry reasoning rather than
   CadQuery API knowledge, add a convention note or use a tool arm; that is a
   task-design choice, not a program correction.
2. **Render the angle measurement it uses.** Change the face-axis question to
   "the angle between the outward normal of the target face and the +z axis",
   and add a target-planarity condition or a convention that face-axis angles
   require a planar face.
3. **Make multi-candidate targets explicit.** When several faces share an
   answer, say that the target is one face and that every face satisfying the
   clues has the same area. The answer-equivalent target convention does this
   for every target category in the dataset prompt, and the eval harness sends
   that prompt unchanged.
4. **Treat region references as one operation's material.** The conventions
   block already defines the phrase that way. If readability is the only goal,
   "some material a CadQuery operation removes" is an optional clarification,
   not a correctness fix.
5. **Add a CadQuery workplane-orientation convention or a compute arm.** The
   `edf6ccf9` and `1f59dd97` failures are exactly the errors a `cadquery` tool
   arm would expose. If the no-tools arm remains the primary setting, add a
   worked example for CadQuery workplanes on faces and for final boolean
   operations.
6. **Keep a small regression set.** One task per class is enough: a
   multi-argument union API-semantics task, a two-cone target, a face-axis angle
   with a non-planar distractor, a reference to one operation's removed
   material, a CadQuery workplane orientation for `<Z`, and a bbox task whose
   last operation changes the extents.

## Limitations

- Three trials per task, one LLM model, low reasoning effort, temperature 1.0.
  The canary README calls this a lower bound and a screen, not the final study.
- `no_tools` mode forces mental simulation. The union, CadQuery workplane, and
  final-cut failures may not reproduce in a `cadquery` arm; the prompt ambiguity
  in `d2ef6858` and `67565877` would remain.
- The analysis covers the seven reported `0/3` tasks, not the full 88-task
  canary. It is not a failure-rate estimate.
- The `union(wp12, wp18)` program is one of 55 distinct programs in the canary.
  This API-semantics case is specific, not evidence that every program has the
  same problem.
- The recorded run directory contains submissions and transcripts but no
  populated `grades/` directory. The `0/3` result is the reported canary table;
  the submitted answers come from the recorded `attempts.jsonl` rows.

## Artifacts

- Canary table:
  `runs/manual_verification/canary-eval-2026-12-04/canary12/sample.parquet`
- Prompt-only view:
  `runs/manual_verification/canary-eval-2026-12-04/canary12/prompt-only.parquet`
- Selection and run plan:
  `runs/manual_verification/canary-eval-2026-12-04/canary12/README.md`,
  `selection.json`, `canary.toml`
- Recorded submissions:
  `runs/manual_verification/canary-eval-2026-12-04/canary12/runs/no_tools/attempts.jsonl`
- Transcripts:
  `runs/manual_verification/canary-eval-2026-12-04/canary12/runs/no_tools/transcripts/`
- Task-definition artifacts:
  `runs/manual_verification/p1-mixed-main-2026-12-04-v20/runs/run0001/03b-construct-task-definitions/parts/`
- CAD graph artifacts:
  `runs/manual_verification/p1-mixed-main-2026-12-04-v20/runs/run0001/02c-build-cad-graph/parts/`
