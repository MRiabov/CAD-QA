# Dataset browser

**Status:** available, 2026-11-23; broadened from a task-list viewer into the
one human review frontend on 2026-11-27; a release clue reference marks its
closest compared member and falls back to a graph-centroid point when it is not
on the final solid, and the answer-equivalent set is drawn in the target colour
with `T` on the unique target and `T?` on the other possible targets,
2026-11-30; the task list's filters are one dropdown over the review dimensions
(clue type with an any/all switch, reasoning step, review state, and the rest),
2026-12-03; the eval trace pane reads a configured evaluation run's transcripts
and grades beside the selected task, with a pass/fail attempt switcher,
2026-12-03; the task list filters on whether the configured runs carry an
eval trace for the task and labels the card with its trial count, and the
attempt switcher filters by run and harness mode, 2026-12-03; the Distribution
view counts the whole input's task composition along every filter dimension
and per reasoning step count, and copies those counts as one paste-ready
Markdown message for an agent, 2026-12-03; the Support table view reads the
produced support matrix, splits its unsupported cells into open gaps and cells
that cannot be supported by definition, and the Distribution and Review
coverage views link to it, 2026-12-03; the prompt mirror defines added and
removed material, and the solution overlay marks a target with no face, edge, or
vertex geometry at its graph centroid, 2026-12-03; a multiple-choice row shows
its labeled choices in the `Solution` pane with the gold option marked, and a
gold record's prompt mirror carries the seam convention for an edge or vertex
target, 2026-12-03; the release scene badges each multiple-choice option with
its letter at the entity the option names, 2026-12-03; the Review coverage view
also aggregates clue coverage by exact clue-type combination, with click-through
to the matching tasks, 2026-12-04; the review gate and the browser's Review
coverage and queue move from per-step answer cells and tier targets to review
predicates, answer meanings, and answer formats, 2026-12-04; the Distribution
view flags a whole-input value the support table or balance policy expects but
the input lacks, and a value under a policy floor, the planned operation range,
or a Split task target on a release input, 2026-12-04; the reviewer frontend
follows the OS light/dark preference across the DOM, the code panels, and the
3D scene, 2026-12-04.
Browsing a run's
rendered
table, an exported release table, or the
checked-in gold task oracles, the dataset release task review ledger write, the
gold-record accept and reject write, the predicate-gap review queue, the
review-coverage predicate, answer-meaning, and answer-format view, the
clue-coloured scene with
clue labels and option badges, the
`pending` verdict, the per-card
verdict badge for both inputs, the floor axes grid, the eval trace pane, and the
read-only absence and geometry residual ledger views are `available`, as is the
clipboard diagnostics hand-off.

`tools/manual-verification/dataset_browser.py` serves a local JSON API over a
release run's `04` rendered parts, an exported release `release.parquet`, or one
directory of
[task-construction oracles](../pipeline/testing/oracles/task-construction/README.md).
`tools/manual-verification/dataset-browser/` is a Vite+ app that lists, filters,
and opens tasks; the 3D view is three.js.

It is the one human frontend for dataset review. A sample is a view over the
release, not a second tool: the browser selects and orders the tasks and records
the verdicts, and `05` reads the same ledger. There is no separate batch
renderer and no static image export: the browser draws the final solid state as
a live three.js scene.

## Views

The primary view is **Tasks**. The top bar opens **Distribution**,
**Review coverage**, and **Support table** beside it, and a top-level **Other**
menu opens the review documents that are not task rows:

| View | Input | What a person does |
|---|---|---|
| Tasks | release table or gold oracles | Opens one task: prompt (when there is one), gold answer, and the final solid state with the target and clue-bound entities in distinct colours. |
| Review queue | release table, or gold oracles | Works the sample in priority order: predicate gap, then answer meaning and format gap, for a release; verdict state for gold. It is a sort over the Tasks view, not a second list. |
| Review coverage | release table | Reads how much review work is left: one row per review predicate, answer meaning, and answer format, its coverage, the current defect tasks, and the release's advisory clue type combinations with their task verdicts. |
| Distribution | the current input's task rows | Reads what the input contains: one count per dimension value, plus the same counts at every task reasoning step count. Clicking a value opens the matching tasks. |
| Support table | the run's task reasoning step support table | Reads what the generator can construct at every dimension value and step count, including the cells it does not support and why. |
| Dataset release absence ledger | `absence-ledger.parquet` | Reads why each absent program, capability, or capacity was dropped. Read-only. |
| Dataset release geometry residual ledger | `residual-ledger.parquet` | Reads the CAD graph kernel-oracle differential result per drawn program. Read-only. |
| Live target ledger | `03a-allocate-task-quotas/target-ledger.json` | Reads the accepted, rejected, and remaining count of every quota target, with the controller's deficit class and allocation detail. Read-only. |
| Release selection | `03d-select-release-tasks/release-selection.json` | Reads how each release target was filled from the accepted candidate pool, with its disposition, bound, and reported detail. Read-only. |
| Eval traces | a configured evaluation run's `transcripts/`, `attempts.jsonl`, and `grades/` | Switches between the task's trial transcripts and reads the LLM model's reasoning, tool calls, and command output beside the task. Read-only. |

Constructed definitions are not a separate input. The `P0-W4a` sample is
rendered by `04`, exported by `05` in `skeleton` mode, and reviewed as ordinary
task rows in the Tasks view. A `TaskDefinition` is the input to a task, not a
second kind of task to review.

The absence and residual ledgers have no human verdict. Their rows are derived
from upstream artifacts, so the browser shows them and never asks for a `pass`
or a `defect`. A person who needs to question one of those rows does it outside
this contract, against the evidence the row cites. The task review ledger is the
only ledger the browser appends to; a gold verdict is written back into the
record's own JSON, not into a ledger.

## Invocation

Development uses two terminals, so the frontend hot-reloads while the API keeps
the task rows and the scene cache in memory:

```bash
uv run python tools/manual-verification/dataset_browser.py \
  --run runs/run0001

cd tools/manual-verification/dataset-browser
pnpm install
pnpm dev
```

`--run`, `--release`, and `--oracles` are mutually exclusive, and one is
required. `--run` names a run directory and reads its
`04-render-prompt-and-choices/parts` table, so a fresh run is reviewable before
`05` writes `release.parquet`. It applies the run's `03d` selection when one
exists, which is the same filter `05` applies, so the review covers exactly the
rows the export will carry. Without a selection it reads every rendered row.
`--release` reads an exported release for post-hoc sampling:

```bash
uv run python tools/manual-verification/dataset_browser.py \
  --release runs/run0001/05-validate-and-export-release/current
```

`--oracles` takes the directory of gold records, so the gold set is reviewable
before any release exists:

```bash
uv run python tools/manual-verification/dataset_browser.py \
  --oracles docs/dataset/implementation/pipeline/testing/oracles/task-construction
```

The P1 design set is a subdirectory of that directory. Add
`--oracles-recursive` to review the accepted P0 batch and the P1 design records
in one queue; point `--oracles` at `.../task-construction/p1` to review the P1
set alone. The default stays non-recursive so the `03b` constructor gate reads
only the parent directory.

`--eval-run` adds the eval trace pane and may be repeated, so one browser reads
several runs and the switcher compares them. It names the directory
`python -m eval run --out` wrote, with its manifest, attempts ledger,
transcripts, and grades:

```bash
uv run python tools/manual-verification/dataset_browser.py \
  --release runs/run0001/05-validate-and-export-release/current \
  --eval-run eval/runs/<run_id> \
  --eval-run eval/runs/<another_run_id>
```

Open the Vite URL (default `http://localhost:5173`). Vite proxies `/api` to
`http://127.0.0.1:8765`.

For one command, build the app once and serve the build from the API origin:

```bash
cd tools/manual-verification/dataset-browser && pnpm build
uv run python tools/manual-verification/dataset_browser.py \
  --release runs/run0001/05-validate-and-export-release/current
```

Open `http://127.0.0.1:8765`. `--host`, `--port`, `--cache-dir`, and
`--web-dist` override the defaults. `--review-ledger` moves the ledger path
(default `<run_dir>/05-validate-and-export-release/review-ledger.parquet`),
`--reviewer` names the reviewer and defaults to the local user, and
`--definitions` supplies the `TaskDefinition` set the ledger keys on. For
`--run`, or a release inside a run, the API reads
`<run_dir>/03b-construct-task-definitions/parts` and the default ledger path; a
copied release outside a run needs both flags. `--support-table` supplies the
task reasoning step support table the Support table view reads, and defaults to
`<run_dir>/03a-allocate-task-quotas/support/support.parquet` for `--run` or a
release inside a run; the review queue and the review gate no longer read it.
`--graph` supplies the CAD graph whose entities carry the
fingerprint of each clue-bound entity; without it the scene is one neutral
colour and the clue labels are absent. The graph flag accepts one `02c` part
directory or a parts directory containing `*/nodes.parquet` files.
`--absence-ledger` and `--residual-ledger` override the two derived ledger
paths. `--target-ledger` and `--release-selection` override the two run-level
control records and default to the run's `03a` and `03d` directories.
`--balance` supplies the balance policy the Distribution view compares against,
and defaults to `generator/config/<implementation_scope>/balance.yaml`, or
`p1` when the input has no run manifest.

A run or release produced by the [reproduction CLI](reproduction.md#review) has
a defaulted launcher: `reproduce.py review` derives the graph, the support
table, the ledgers, and the reproduction's evaluation runs, and builds the app
when the build is missing.

## Inputs

One of:

- a run directory's `04-render-prompt-and-choices/parts` row set, filtered to
  the `03d` selection when one exists; this is the candidate table `05` will
  export;
- the release `release.parquet` row set, with the Python fence in each row's
  prompt as the program the reviewer reads;
- the gold-oracle directory, one `<slug>.json` per record; the record's
  `program.text` is the program and its answer, clues, gold query, coverage,
  and exclusions are the review material.

A run's rendered parts and a release table carry no separate program column,
and the prompt is the reviewer's own view of the program, so the fence is the
right input. The API executes the program: run it only on a run or release you
generated, or on the checked-in gold records. Gold rows take their split from
the input (`gold`), not from a release column.

An evaluation run is an additional read-only input, not a third task input. The
eval trace pane joins it to the task list by `task_id`: the attempts ledger
names the attempts, `transcripts/<task_id>/<trial>.jsonl` holds each attempt's
event stream, and `grades/trial-NNN.parquet` holds the grade the runner wrote.
The browser reads the transcript directly, not the exported `traces/`, because
the transcript is the record and carries the typed tool result and
per-completion usage; the export is derived and may not exist. A run that was
never graded leaves its attempts `ungraded`, and a missing grades directory is
not an error.

The review queue reads only the release row and the task review ledger. The
clue-coloured scene additionally reads the `TaskDefinition` set and the CAD
graph: the release row does not carry the clue-to-entity binding. The
browser matches a graph entity to the shape by the geometric fingerprint — face
centroid, area, normal, and bounding box; unordered edge endpoints, length, and
centroid; vertex point — and two entities in one state and category with the
same fingerprint are rejected at graph build, so the match is unique. A clue
reference comes from the reference rows the definition recorded, and the
comparison that picks its closest member reads the graph's
`measurements.parquet`, which sits beside `nodes.parquet` in each `02c` part.

The Program and Full prompt panels render a line number gutter for the program.
A provenance clue never cites a program line, so the gutter carries no
provenance highlight; it exists only to read the program. A gold record keeps
its own clue chain because the record carries the statements; a release row has
no statement field, so it never invents one.

The scene reads the definition's `choice_pool` too and badges each
multiple-choice option with its letter at the entity the option names. The
letter is a separate round badge, not part of the clue label, so an option never
hides the target or a clue role. A numeric or structured option has no entity on
the final solid and stays in the Choices panel. The badge is task content, so
the **options** toggle controls it independently of the solution overlay.

The scene has five toggles, all on by default. **x-ray** draws the target and
clue-bound entities through the solid, so an occluded target edge or a face
inside a cavity is visible. The visible part stays opaque; only the occluded
part is a translucent ghost, so x-ray never makes the entity itself look
transparent. The ghost is unlit, so it keeps the highlight colour instead of
shading almost black on a face turned away from the light, and it sits just in
front of its own face so it never tints that face. **smooth** shades
tessellated curved faces with a 30-degree crease threshold instead of flat
triangles, so a cylindrical face reads as curved while a sharp edge stays
sharp. **solution** draws the solution colour highlight: with
it off, every entity uses the neutral body and edge colour, the target and clue
labels disappear, and the markers that stand in for a vertex or a membership
probe are hidden, so the scene is the plain final solid state and reveals
nothing about the answer. A target with no face, edge, or vertex geometry on the
final solid, such as a region target, is marked at its graph centroid under the
same `T` label, so the solution overlay names the region the answer is read
from. **options** draws the multiple-choice letter badges at the entities their
options name; with it off, only the task's Choices panel names them. A task
whose options name no final-solid entity, or that has no multiple-choice answer
at all, leaves the toggle disabled, with a tooltip saying why, so an inert
switch is never mistaken for a working one. **axes**
draws a CAD-style modelling grid on the XY
plane under the part: grey grid lines and a frame across the footprint, the X
and Y axes through the origin on that floor, and a blue Z graduation standing on
a frame corner beside the part rather than through it. The grid step is a round
number (1, 2, or 5 times a power of ten) chosen so about ten cells cover the
part, and the coordinates are printed along the frame edges in the axis colours,
including both numbers at the shared corner. The floor and the corner Z axis are
depth-tested, so the solid covers them where it sits in front; the printed
numbers stay visible. The numbers keep one screen size, so when the part is
zoomed out every other one drops to keep them from colliding; all grid lines
stay. Like the other toggles, `axes` is a view switch only: the served scene,
its hash, and the review ledger are unchanged.

A release directory holds `release.parquet` and the three ledgers, and the
browser reads them from there. For `--run`, or while a release is still being
reviewed, the absence and residual ledgers are read from
`<run_dir>/05-validate-and-export-release/`; `--absence-ledger` and
`--residual-ledger` override them, and `--support-table` points at the run's
support table when the run directory has moved. A missing ledger leaves its view
empty and names the path it looked for; it is not an error. The task review
ledger is written to the run, not into the release: its default path is
`<run_dir>/05-validate-and-export-release/review-ledger.parquet`, which is the
default `05` reads. A release directory already exported keeps the ledger copy
`05` made, so re-reviewing a copied ledger never edits the release.

## Review queue

For a release the queue applies the review gate in the
[`05` review gate](../pipeline/05-validate-and-export-release.md#review-gate):
every distinct review predicate, answer meaning, and answer format the release
carries. The review-gate rule has one home in `05`; the browser only orders the
tasks
the rule selects.

A **review predicate** is one clue's clue type, clue operation, and clue
reduction form. A release row contributes one predicate per clue, zipped from
`clue_types`, `clue_operations`, and `clue_reduction_form_profile` in release
row order; a row with no clue contributes the one `none` predicate. A predicate
is **covered** when at least one task carrying it has a current `pass`: the
latest ledger row for the task's current
`(task_id, definition_sha256, prompt_sha256)` key with verdict `pass`. A
`pending` or `defect` row, and a pass recorded against an older key, do not
cover a predicate. Answer meanings and answer formats are separate values, each
covered by one current pass; they are not a cross product.

The order is:

1. a task with at least one uncovered review predicate;
2. then a task that carries an uncovered answer meaning or answer format;
3. then a stable SHA-256 of the release seed and `task_id`, so two runs open the
   same queue.

There is no step tier and no support-table restriction. The API reports each
task's primary predicate: its first uncovered predicate, or none when every
predicate is covered. A task with a current `pass` stays in the list with its
verdict and review date; the queue never hides reviewed work. A `defect` stays
in the gap until the task is re-reviewed. A task that the reviewer recorded
`pending` stays in the gap and is shown as `pending`; the verdict means "looked
at, no decision", and it never covers a predicate.

In gold mode the queue has no release coverage matrix. The order is the verdict
state: a record with no verdict first, then a rejected record whose rejection is
the work item, then a stale record that needs a re-check, then a verified
record. Within one state the higher task reasoning step count comes first and
the slug breaks the tie, so two loads open the same order. The queue never hides
a record; a verified record stays at the end.

## Review coverage

The **Review coverage** view aggregates the queue's coverage instead of listing
tasks. It answers how much review work is left, which the queue cannot: the
queue never hides reviewed work, so its length is not the remaining work.

The view is three sections: **Predicates** and **Answer types**, which carry the
export gate, and **Clue combinations**, which is advisory.

### Predicates

A row is one **review predicate** — clue type, clue operation, and clue
reduction form — with the number of tasks carrying it and its current verdicts.
Coverage is binary and per predicate: one current `pass` on a task carrying it
covers it, so a predicate shared by hundreds of tasks still needs one review.
The task count is shown to choose a task, not as work. A task carrying several
clues contributes to each predicate, so a single review can cover more than one
row. A no-clue task contributes the one `none` predicate.

Uncovered predicates come first, then clue type, operation, and reduction form.
Clicking a row opens the `Tasks` view with exactly that predicate applied as the
`clue_predicate` filter, so every task the row counts stays in view.

### Answer types

**Answer meanings** and **answer formats** are two independent lists. A row is
one distinct meaning or format with the number of tasks carrying it and its
current verdicts, and one current `pass` on any of those tasks covers it. The
two lists are not a cross product and there is no per-step group.

Uncovered values come first, then each name. Clicking a meaning row opens
`Tasks` with the `answer_meaning` filter; clicking a format row opens it with
the `answer_format` filter.

A `defect` is not coverage work. A separate section lists every task whose
current key carries a `defect`, deduplicated by task: one task with several
predicates blocks several rows but is one fix. Each row carries its
`defect_note`, which is the fix instruction, and opens the task, so the detail
panel's `Copy diagnostics` hand-off is one click away. A defect blocks the
export even when another task covers the predicate, so a covered row can still
be blocked.

The view reads the whole release and ignores the task-list filters: the review
gate is computed over the whole release, and a filtered denominator would stop
matching it. The header therefore reports the review gate's own quantities —
uncovered predicates, meanings, formats, and defect tasks — not a filtered
sample.

The header also carries a **Support table** button with the unsupported-cell
count; it opens the Support table view. The button is absent when the input has
no support table. The support table is a composition reference, not a review
gate input.

### Clue combinations

A **clue combination** is the exact set of clue types one task carries
(`glossary.md#clue-combination`). The view shows one row per distinct set in
the release, with `none` for a no-clue task. A task belongs to exactly one
combination row. The row shows the task, pending, and defect counts, so a
combination with a pass and an older defect stays visible.

This aggregation is advisory: it never changes the review gate, which is the
predicate, answer meaning, and answer format coverage plus the defect tasks
from `05`
([`05` review gate](../pipeline/05-validate-and-export-release.md#review-gate)).
It exists to show a clue combination with no pass that the predicate rows cannot
show as a chain.

Uncovered combinations come first, then the combinations with more clue types,
then task count, so a multi-clue chain leads. Clicking a combination row opens
`Tasks` with exactly that set of clue types, not a superset. It is an ordinary
query parameter and does not change the coverage numbers.

## Support table

The **Support table** view shows the produced task reasoning step support table:
one cell per dimension value and step count, marked supported or unsupported
with the reason code the table carries. It answers what the generator can
construct. The review gate no longer reads it: coverage evaluates the release's
predicates and answer values directly, so an unsupported value still appears in
Review coverage when the release carries it. The view is
unavailable for gold records and for a release without a support table, with the
reason.

The header reports the supported and unsupported cell counts, the share
supported, the implementation scope, and the table path. A stacked bar splits
the unsupported cells into **open gaps** and **not expected to support**. An
open gap is a reason the constructor can still close: `no_valid_construction`,
`unknown_budget`, or an unrecognised reason. A structural reason cannot be
supported by definition: `task_reasoning_step_count_too_low`,
`task_reasoning_step_count_too_high`, `prior_candidates_required`,
`reference_entity_required`, `answer_format_incompatible`,
`target_not_identifiable`, or `ambiguous_target`.
The reason-code meanings are in
[`task-step-support.md`](../task-step-support.md#the-produced-table).

Each unsupported section groups its cells by dimension and value and compresses
the step counts into ranges; the dimension with the most unsupported cells and
the rows with the most unsupported steps come first, so the largest gap leads. A
cell the table does not list is `not listed`. The supported section is collapsed
and lists each value's supported step ranges. The view is read-only and does not
filter the task list.

The Distribution view carries a compact **Support coverage** card with the same
aggregate, and the Review coverage header carries the button above; both open
this view.

## Distribution

The **Distribution** view counts the current input's task rows along the
dimensions that describe the dataset: split, task reasoning step count,
clue type, clue operation, answer meaning, answer format, target category,
program family, geometry requirement, and, for gold records, state scope and
possible-answer count. It answers what the input contains, which the task list
does not: the list shows one page, and the review coverage view aggregates the
review gate. The view reads the whole input and ignores the task-list filters,
so its numbers do not change when a filter is set. A click applies a value as a
filter and opens the matching tasks.

A row contributes one count per dimension value it carries. Clue type and clue
operation are multi-valued: a task with two clue types counts once in each clue
type, so a section's counts can exceed the task count and its shares can sum
past 100%. A task with no clue contributes to the `none` clue type. Every other
section counts each task once. A share is the count divided by the section's
share total. The share total is the task count — the whole input, or the step
group's task count — for every section except clue operation, which divides by
its clue-operation occurrences because the balance policy counts occurrences. A
multi-valued section's shares can therefore sum past 100%, while clue-operation
shares sum to 100%.

### Coverage gaps

A whole-input section can hold a value the input does not contain. The view
marks such a value instead of omitting it, so a missing answer format or clue
operation is visible without opening the support table:

- **missing** — the dimension value is expected but no task in the input carries
  it.
- **below** — the dimension value is present, but its share is under a balance
  policy floor, the planned operation range, or, for a release input, a Split
  task target outside its tolerance.

The expected values come from the run's task reasoning step support table for
clue type, answer meaning, answer format, and target category: a value is
expected when the table marks it supported at a step count the input carries.
Clue operation and split values have no support-table row; their expected set is
the balance policy's operation targets and, for a release input, the release
split shares. A dev sample reports the split share in its `05` manifest, so the
view shows the present split counts without a split gap. The balance policy also
supplies the floors: `answer_format.min`, `answer_meaning.min`,
`release.built_shape_min_share` for the `yes` geometry value, and
`release.splits` with `release.share_tolerance` for split values on a release
input. An operation
value is red only when its occurrence share is under `0.5 ×` its target, the
acceptable lower bound in the [operation balance
plan](../../../../plans/dec/02/operation-balance-final.md); the preferred range
is `0.8t..1.25t`, and the release operation check is deferred
(`generator/config/p1/balance.yaml`), so a value inside the acceptable range is
not a gap. The section keeps the occurrence share so the reviewer can compare
it with the target, and the row's tooltip names both the acceptable floor and
the target. A dimension that declares only a maximum is not flagged below;
over-representation is not a coverage gap.

A missing or below value leads its section, then values follow by count. The
row carries the dimension value, its count, its share, and a `missing` or
`below` marker.
The header reports the gap count, and **Copy distribution** writes the same gaps
for an agent. The view does not show a per-step gap: a value supported at two
step counts but present at one is present in the whole-input union, and the
release `*_coverage` checks are the per-step authority
([release checks](../pipeline/05-validate-and-export-release/release-checks.md#coverage)).
For a release or run input the view reads a support table when the input is a
run, a release inside one, or `--support-table` supplies one, and it reads a
balance policy from `--balance` or the scope default. A gold record set has
neither, so it has no missing or below rows. The balance policy path otherwise
follows the run's implementation scope and defaults to
`generator/config/p1/balance.yaml`.

The sections keep the dimension order above. A section is present when a row
carries a value for it or the expected set names a value, so a release with no
clue-operation row still shows the operations the balance policy targets, and a
gold record set has no program-family section. The header carries the task
count, distinct-program count, and gap count.

Values are ordered with a flagged value first, then by count, largest first,
then by value; the numeric dimensions, task reasoning step count and
possible-answer count, are ordered ascending by number instead.

Below the sections the view repeats five dimensions at every reasoning step
count: clue type, clue operation, answer meaning, answer format, and target
category. One group per step count holds its task count and sections, so the
same input can be read at one step count. Clicking a value in a step group
applies both that dimension value and the step count to the task list. A step
group is a count, not a coverage check: it never shows a missing value, because
a step group has no expected set.

The header's **Copy distribution** button copies one Markdown message for an
agent: the input, the counts, the counting rule, every whole-input section with
each value's count and share, the coverage gaps, and every step group. It writes
nothing. Like `Copy diagnostics`, the text is data only — it carries no question
or instruction — so the reviewer writes the ask before pasting. The button
reports `Copied` for two seconds, or `Copy failed` when the clipboard rejects
the write.

The view reads the support table and the balance policy, but it never says
whether a release is adequate: it shows the gaps a reviewer can act on. The live
target ledger and the release selection views report the quota targets and how
each release target was filled, and the release checks are the enforced verdict.

## Eval traces

The eval trace pane is the browser's read of the evaluation runner's own record.
It joins on `task_id` and shows one session per attempt the ledger records; it
does not re-run, re-grade, or parse an answer, and it writes nothing into the
eval run. The runner contract and its session export are in
[`runner.md`](../../../eval/implementation/runner.md).

A retried attempt is its own session: a transcript appends a fresh system
message for each retry, so the pane splits one trial transcript on that boundary
and pairs each chunk with the attempts ledger row at the same retry index. An
attempt that never wrote a transcript (an infrastructure failure before the
first message) still appears, with an empty stream.

The verdict is a projection of the grade, never a second scoring path:

| Grade or ledger state | Verdict |
|---|---|
| `correct` | `pass` |
| `incorrect`, `unparseable`, `missing` | `fail` |
| terminal `infrastructure_failure` | `error` |
| no grade for a completed or `no_submission` attempt | `ungraded` |

The grade joins on `(trial, task_id)`, so it belongs to the trial's terminal
attempt only; an earlier retry in the same trial reads `error`. The switcher
shows the verdict, so a failing attempt is visible before the stream is opened.
The payload also carries the mode, LLM model, attempt status, tool-call count,
duration, prompt and completion tokens, and cost, which is the same identity
the session header carries.

Eval trace presence is a task-list dimension too. The `eval_traces` filter
narrows the list to the tasks a configured run has an attempt for, or to the
tasks it does not, and a card whose task has eval traces carries `N trials run`
beside its verdict badge. A trial is one `(run, trial)` pair, so the same trial
number in two runs counts twice and a retried trial counts once; the card's
tooltip names the attempt count when retries make the two differ. The `run`
filter narrows the list to the tasks one of the named configured runs has an
attempt for, and `harness` does the same for the run's mode, so `cadquery`
selects the tasks a CADQuery run covered and leaves the ones only a `numpy` or
`no_tools` run did. Within one filter the selected values are ORed and the two
filters are ANDed, so selecting `cadquery` and `numpy` with one run keeps the
tasks that run ran with either mode. Both the filters and the label are absent
without `--eval-run`, because only the configured runs can say which tasks were
run.

## Outputs

The tool writes no release file. It writes the
[dataset release task review ledger](../../requirements/release-dataset-contract.md#dataset-release-task-review-ledger)
for a release row the reviewer records a verdict on, at
`<run_dir>/05-validate-and-export-release/review-ledger.parquet`, the default
path `05` reads; `--review-ledger` overrides it and `--reviewer` names the
reviewer. `05` copies the ledger into the release and never renders. The same
write against a `--run` row is how a fresh full-mode run gets its first verdicts
before `05` writes `release.parquet`. A gold verdict rewrites the one record
JSON in place, atomically; the file keeps its trailing newline and every byte is
the same on a rerun with the same verdict.

A run directory starts with an empty ledger. When the previous run's task
content survived into this one, the [ledger carry tool](review-ledger-carry.md)
seeds the run's ledger before the browser opens: it copies the earlier rows and
reports how many match the current release keys. The browser itself never
carries; every row it appends is a verdict on a task it served.

It caches one tessellation per program, `TaskDefinition` or gold record scene
inputs, and CAD graph identity under
`runs/manual_verification/dataset_browser/cache/`, named
`<program_sha256>-<definition_or_record_key>-<graph_key>-v<scene_version>.json`.
`definition_or_record_key` is the task definition hash or the gold record's
scene-input SHA-256, and `graph_key` is the CAD graph identity. Tasks that share
a program and definition share a scene, while two tasks that colour different
entities on the same program do not. A gold record has no `definition_sha256`,
so its key is a SHA-256 over the record fields that determine the scene
(`program`, `task`, `reference_sets`, `clues`, and `answer`); editing a record's
target or clues therefore invalidates its scene. A scene without a graph has no
graph identity, so that part is `neutral`. It writes no PNG and no per-task
card. `node_modules/` and `dist/` are ignored; the frontend code and
`pnpm-lock.yaml` are checked in.

## Dataset release task review ledger

The approval action appends the row the
[release contract](../../requirements/release-dataset-contract.md#dataset-release-task-review-ledger)
defines: `task_id`, `definition_sha256`, `prompt_sha256`, `verdict`, `reviewer`,
`reviewed_at`, `defect_note`, `scene_sha256`, and `scene_version`. The key is
`(task_id, definition_sha256, prompt_sha256)`; a later row with the same key
supersedes an earlier one, and `pending` never satisfies the review gate. The
browser writes release rows only; a gold record's verification stays in its JSON
record.

`scene_sha256` is SHA-256 over the canonical scene payload the browser served,
so the evidence is the scene the reviewer orbed, not a screenshot. The scene is
reproducible from `program_sha256`, the `TaskDefinition`, the CAD graph, and
`scene_version`.

## API

| Route | Returns |
|---|---|
| `GET /api/facets` | Task count, the input (`release` or `gold`) and its path, the values of every filter dimension the data contains (split, target category, answer meaning, answer format, clue type including `none`, step count, program family, review state, and state scope), the configured eval runs that ran the input with their position and mode, whether the approval action is enabled with the reason when it is not, and whether the review queue is enabled with its reason. |
| `GET /api/tasks?offset=&limit=&order=&seed=&<filters>` | One page of task summaries, each with its latest review verdict for a release row or its record state for a gold row, and its eval trace trial and attempt counts from the configured evaluation runs. `order=random` with a `seed` is stable. |
| `GET /api/tasks/<task_id>` | Task identity and hashes, prompt (null for a gold row), program, answer, choices, diagnostics, and the gold record. |
| `GET /api/tasks/<task_id>/scene` | Tessellated triangles and line segments, bounds, legend, clue labels, multiple-choice option badges, and counts. |
| `GET /api/task-traces?task_id=` | One entry per attempt for the task in the configured evaluation runs, with its run, mode, LLM model, trial, retry, attempt status, grade, pass/fail verdict, tokens, cost, and duration. Empty with the reason when no evaluation run is configured. |
| `GET /api/task-trace?task_id=&run_id=&trial=&retry=` | One attempt's projected stream: system and user messages, nudges, assistant text with its reasoning and tool calls, tool results with their exit status, and per-completion tokens and cost. |
| `GET /api/review-queue?offset=&limit=&<filters>` | The review queue in priority order, with each task's primary uncovered predicate, its uncovered answer meanings and formats, latest verdict, gap flag, and order reason. A release orders by predicate gap, then answer meaning or format gap; gold orders by verdict state. The filters keep the list's current filter values; `clue_predicate` narrows it to one predicate. |
| `GET /api/review-coverage` | The whole-release coverage aggregation: every review predicate, answer meaning, and answer format with its task and verdict counts, the covered and total counts, the current defect tasks, every exact clue type combination with the same counts, and whether the review gate would be blocked. Unavailable in gold mode, with the reason. |
| `GET /api/distribution` | The whole input's task counts along its composition dimensions, with the distinct-program count, the gap count, the balance policy path, each section's share total, each whole-input value's expected and flagged state with its bound and target, and one clue, clue-operation, answer-meaning, answer-format, and target-category group per task reasoning step count. Ignores the task-list filters. |
| `GET /api/support-table` | The produced support matrix: every dimension value's supported and unsupported cells at every step count, with reason codes, the supported and unsupported totals, the open and structural splits, the implementation scope, and the path. Unavailable outside a run or in gold mode, with the reason. |
| `GET /api/reviews?task_id=` | The latest verdict for the task's current `(definition_sha256, prompt_sha256)` key, or none. |
| `POST /api/reviews` | Appends one ledger row; the body carries `task_id`, `verdict`, and `defect_note`. `scene_sha256` and `scene_version` are optional and must match the served scene when present. |
| `POST /api/gold-verdict` | Applies an `accept` or `reject` to one gold record; the body carries `task_id`, `verdict`, and the `note` a rejection requires. Returns the updated detail. |
| `GET /api/absence-ledger?offset=&limit=` | Rows from the dataset release absence ledger. Read-only. |
| `GET /api/residual-ledger?offset=&limit=` | Rows from the dataset release geometry residual ledger. Read-only. |

`limit` is capped at 200. The scene is cached by `program_sha256`, the task
`definition_sha256` (or the gold record's scene-input SHA-256), and
`scene_version`, so a change to the tessellation, the clue bindings, or a gold
record's target invalidates it.

### Task filters

`/api/tasks` and `/api/review-queue` share one filter set:

| Parameter | Narrows to |
|---|---|
| `search` | A substring of the task ID, program ID, target category, answer meaning, answer, preview, or prompt. |
| `split`, `target_category`, `answer_meaning`, `answer_format`, `clue_type`, `clue_operation`, `clue_kind`, `clue_predicate`, `step`, `review_state`, `program_family`, `state_scope` | Rows whose value is one of the repeated values. |
| `clue_match` | `any` (the default) requires one selected clue type; `all` requires every selected type; `exact` requires exactly the selected set with no other type. |
| `clue_count_min`, `clue_count_max` | The distinct clue-type count, inclusive. |
| `geometry_required` | `true` or `false`; absent is either. |
| `eval_traces` | `true` selects the tasks a configured evaluation run has an attempt for; `false` selects the rest. Absent is either, and without `--eval-run` no task has one. |
| `run` | Rows with an attempt in one of the named configured runs, by run ID. Absent is any, and without `--eval-run` no row matches. |
| `harness` | Rows with an attempt in a configured run whose mode is one of the repeated values (`no_tools`, `numpy`, `cadquery`). Absent is any, and without `--eval-run` no row matches. |
| `possible_answer_min`, `possible_answer_max` | The gold record's possible-answer count, inclusive. |

A parameter may be repeated and its values are ORed; the dimensions are ANDed.
`clue_type=none` selects a row with no clue. `clue_operation` reads the clue
operation of every clue (`glossary.md#clue-operation`), collapsing the three
centroid axes to `centroid`, so `area` selects a property, comparison, or
aggregation clue that reads an area and a mixed-form task still matches. A
release row needs its `03b` definitions to name an operation, so the facet lists
only the operations the input can carry. `clue_kind` is one
clue-type–operation value, such as `property:centroid`, and selects the tasks
carrying at least one clue of exactly that clue kind; a task carrying that clue
type with another operation does not match, and `clue_kind=none:none` selects a
row with no clue. `clue_predicate` is one review predicate as
`clue_type:clue_operation:clue_reduction_form`, with the form empty when the
clue has none, such as `property:area:`; it selects the tasks carrying at least
one clue with exactly that triple, and `clue_predicate=none:none:` selects a
row with no clue.
`clue_match=exact` compares the set of distinct clue types, so a combination
opens its own tasks rather than every task holding those clue types plus
another.
`review_state` is the latest ledger verdict (`unreviewed`, `pending`, `pass`,
`defect`) for a release row, or the
record state (`proposed`, `verified`, `stale`, `rejected`) for a gold row; the
facets list only the states the input can have. `program_family` is a release
column, and `possible_answer_*` and `state_scope` are gold record fields, so the
facets leave them out when the input does not carry them. A numeric bound of
zero is no bound. An inverted range is a 400.

## Frontend

The app is three columns: the task list with the filter bar, the 3D view, and
the detail panel. The top bar opens `Tasks`, `Distribution`, `Review coverage`,
`Support table`, and, under `Other`, the read-only ledger views; `Tasks` is the
default. `Distribution` replaces the list column with the whole-input section
cards and the per-step groups below them. `Review coverage` replaces the list
column with the predicate, answer meaning, and answer format lists, the
advisory clue-combination list, and the defect rows above them, and the 3D view
and detail panel stay empty until a row is opened. `Support table` replaces the
list column with the aggregate and the grouped unsupported and supported
cells. A predicate, answer value, or clue filter set from the coverage view
appears above the task cards as one removable chip.

Each distribution section is one card with a row per dimension value: the name,
its count, a bar, and its share of the tasks. A multi-valued section says that a
task can carry more than one value. Every dimension value is a button that opens
the `Tasks` view filtered to it; a value inside a step group also selects that
step count.

The filter bar is the search box and a `Filters` button that opens one panel
over the list, so the dimensions do not take a row each. The button carries the
number of selected values, and `Clear all` in the panel clears them. The panel
groups the values by dimension: `Clues` has the clue-type checkboxes, an
`any clue` / `all clues` switch, a clue-count range, and the clue-operation
checkboxes; then the reasoning-step
checkboxes, answer meaning, answer format, target category, and review state;
then split when the input has more than one; then a program-family
select for the release input; then the geometry requirement; then, when
`--eval-run` configures an evaluation run, an `Eval run` group of the runs the
input carries (labelled `run N · mode`), a `Harness` group of their modes, and
an `Eval traces` switch (`any`, `has`, `none`); and, in gold mode, a
possible-answer range and the state scope. Every value list comes from
`/api/facets`, so the panel offers only what the current input contains. Each
card names its answer format, its distinct clue types, and its step count, so a
filtered list can be checked against the card without opening it; a card whose
task has eval traces carries `N trials run` beside its verdict badge.

The right column holds two panes, `Task` and `Traces`. `Traces` is present only
when `--eval-run` configures an evaluation run. Selecting `Traces` widens the
column to the stored eval trace width, 30–50% of the viewport by default, and
the drag handle on its left edge adjusts that width; the task list and the scene
keep their minimum widths. The pane opens on the first failing attempt, or the
first attempt when none failed, and remembers the selected trial when the next
task carries the same one. Each attempt is one switcher button labelled by trial
and retry, and by run when more than one run is configured, with its grade
verdict. The message stream renders the system prompt collapsed, the task
prompt, each assistant completion's reasoning above its visible text, and each
tool call as a terminal block with its command and output. A task with no
attempt in the configured runs shows the empty state. When the task's
attempts span more than one run or harness, `run` and `harness` filters above
the switcher narrow them to one run (`run 1`, `run 2`, …) or one mode
(`no_tools`, `numpy`, `cadquery`); the two are alternatives, and choosing one
clears the other because a configured run has one mode. The filters are a view
over the task's attempts, so they never change the list or the selected task,
and the header's attempt and failure counts follow the shown attempts.

The task list has a `Review queue` toggle that replaces the file order with the
priority order while keeping the same list and filters, so the queue is a sort
over the Tasks view. The priority is the coverage gap for a release and the
verdict state for gold; gold opens in the queue order because its input is the
review set, and the toggle returns it to file order. Every card carries one
verdict badge at the top right, whichever input it came from: a release row's
latest ledger verdict (`pass`, `pending`, `defect`) or a gold record's state
(`proposed`, `verified`, `stale`, `rejected`). A release row with no row for its
current `(definition_sha256, prompt_sha256)` key carries no badge, so a verdict
against an older definition or prompt does not label the task the reviewer would
open now. A queue entry adds its primary predicate or answer gap and its reason
under the card rather than repeating the badge. The detail panel groups its
content into `Task`,
`Solution`, and `Other`, in that order. `Task` holds the `Full prompt`, the
question, the program, and, for a gold record, the clue chain; `Solution` holds
the choices for a multiple-choice row, then the answer, the verification, and
the gold query; `Other` holds the metadata panels behind disclosures. The
choices sit above the answer, so the reviewer reads every labeled option before
the gold one, and the correct option's row is highlighted and marked `correct`;
a non-multiple-choice row has no choices section. The answer sits after the clue
chain, so the reviewer reads what narrows the target before seeing the answer.
Panel open state lives in the detail pane, so a panel the reviewer opened stays
open when they switch tasks. The `Full prompt` panel is the release prompt for a
release row; a gold record has no `04` render, so it assembles the record as one
Markdown block: the conventions block, the program in a Python fence, the
question, and the clue statements. The conventions block is the fixed frame and
state sentences, the added and removed material definition when the record names
material, the CadQuery workplane local-x definition or the seam rule from the
record's `convention_note`, and the answer-equivalent target sentence when the
record's answer-equivalent set holds more than one entry. The note is record
data and the answer-equivalent condition is record data, so the pane never
derives a prompt sentence from the category. The panel shows that
block as monospace text: Markdown markers are coloured, and the program inside
the fence uses the same `python` grammar and theme the `Program` panel uses. It
does not render the Markdown, so the fence and list markers stay visible. A
release row's detail pane carries the approval control: `pass`, `pending`, and
`defect`, a note required on `defect`, and the task's latest verdict. A gold
row's detail pane carries the `Oracle verdict` control instead: `accept` and
`reject`, a note required on `reject`, the current verifier or rejection, and
the same record status. A `Copy diagnostics` button sits at the right of the
`Diagnostics` panel header and is available for every row, including one whose
review is read-only. It copies one Markdown message to the clipboard and writes
nothing: the task identity and hashes, the input path, the `Diagnostics` rows,
the answer, the current verdict or gold-record state, the served scene's
triangle and segment counts or the scene error, and the `Full prompt` block as
monospace text. The reviewer's own note is a separate `## Review` section and a
four-backtick `markdown` fence, after the diagnostics, so a multi-line note or a
fence inside it never reads as another diagnostics row. The message is the
reviewer's hand-off to an agent when a task needs investigation instead of a
`pass`, `pending`, `defect`, `accept`, or `reject`; it names the task and the
release or gold input an agent needs to reproduce the view. The copied text is
data only — it carries no question or instruction — so the reviewer writes the
ask themselves before pasting. The program, the gold query, and the fenced
program inside the `Full prompt` are highlighted as `python` with
`prism-react-renderer` on the VS Code theme that matches the reviewer's OS
preference (`vsLight` or `vsDark`); the prompt's Markdown markers use that theme
extended with the Markdown tokens Prism emits. The app is theme-adaptive: every
colour is a CSS custom property declared in a light `:root` block in
`src/index.css` and redefined by a `prefers-color-scheme: dark` block, so a
light or dark OS draws the same layout with no in-app switch. `color-scheme`
and `accent-color` carry that preference to native controls, scrollbars, and
progress bars. One `useColorScheme` hook feeds the matching Prism theme to the
code panels and re-runs the scene build, and the scene reads the scene custom
properties (`--scene-clear`, `--scene-grid`, `--scene-axis-x`, `--scene-axis-y`,
`--scene-axis-z`, `--scene-halo`) from the stylesheet, so the palette has one
home. The 3D view uses
three.js `OrbitControls` with `Z` up, so the view matches the program frame.
Four fixed directional lights around the part and a hemisphere fill keep every
visible face lit and the shading soft as the reviewer orbits, and a corner
`ViewHelper` shows the axes; the `axes` toggle adds the floor grid with its
graduated edges as described under [Inputs](#inputs). The unique target is drawn
in the target colour and labelled `T`. Every other entity that satisfies every
clue is also a possible target, so it shares the target colour and is labelled
`T?`; the answer-equivalent set can hold more than one entity even though only
one of them is the target the answer is read from. Each clue reference and clue
set is drawn in its clue colour and labelled by a sprite at the entity's centre:
`Q-ref` for the reference a pair answer's question names, the bare presented
item number for the set a clue leaves, and `<order>-ref` for a clue reference.
The presented item number is the number the prompt gives the item: a named set's
declaration opens its chain and counts as an item, so the sprite number matches
the prompt even though the record's `order` omits the declaration. One entity
can carry more than one binding — the chamfer record's two clues name the same
back face — so a shared entity is drawn once in its earliest binding's colour
(the target is earliest) and labelled with every binding it carries, such as
`Q-ref,1-ref,2-ref` or `T?,1,2`. The set a clue leaves, the possible-target set,
and a pair answer's question reference resolve to every member and give each one
its own sprite, so a coloured entity is never left unlabelled. The legend has
one row per distinct label, however many entities carry it. An option badge is
separate from these labels: a multiple-choice definition's `choice_pool` names
the entity each option belongs to, and the scene carries the letter in `choices`
so the reviewer can see where every option sits, independently of the solution
overlay. A task whose definition or graph is unavailable keeps the neutral
single-colour scene.

A release scene draws a declared named reference set the way gold mode draws
it: each member left after the last set clue carries the set label and the
presented items that narrowed it, such as `R1,1,2` (the declaration and the set
clue), so a set clue's members never also appear under its bare item number. A
target clue that reads the set directly names the set and does not add a second
`<order>-ref` binding to the same members. An aggregated read selects one
member, so that member keeps its `<order>-ref` label and the reviewer can see
which member the rank or extreme selects. A set with no set clue, or a set whose
last clue's bound member count disagrees with its recorded `after` count, stays
uncoloured rather than being drawn with the wrong members.

A release scene resolves a clue reference from the reference rows the
`TaskDefinition` records (`result.evidence_refs`), not by re-evaluating the
reference filter, and resolves a named reference set from the last set clue's
`result.bound_entities`; the release definition does not store the declaration's
members. A comparison names a set, and the reviewer needs the member
the comparison actually turns on, so the browser labels only the **closest
member**: the member whose reading of the compared measurement is nearest the
target's while still satisfying the comparator, which is the largest edge
below the target length for `>`, the smallest above it for `<`. A relation or
angle-relation reference has no single compared reading, so every member is
labelled. A reference to a region, feature, or other CAD graph entity that is
not a final-solid face, edge, or vertex is drawn as a point marker at that
CAD graph entity's centroid, under the same `<order>-ref` label and connector
line as a membership probe, so a region reference is findable on the scene
instead of only in the clue text. The marker is an answer cue: the `solution`
toggle hides it with the other highlights. An entity the graph measures no
centroid for is left in the clue text. Gold mode keeps its own descriptor
resolution, described under [Gold oracles](#gold-oracles).

`vp check` formats, lints, and checks the app; `vp build` writes `dist/`. The
workflow is the `vite-plus` skill. `vp test` is available for component tests
when they are added.

## Gold oracles

Gold mode writes one thing: the record's `verification` block. The reviewer
accepts or rejects each record from the detail panel, and the API applies the
same two helpers the CLI uses (`accept_oracle`, `reject_oracle`) and rewrites
the record's JSON atomically. It writes no release file and appends no review
ledger row; the record's own `verification` is the durable verdict, so the CLI
and the browser never disagree about what a record's state is.

An **accept** records `status: verified`, `verified_by` from `--reviewer`, and
`verified_at` (today), and clears any earlier rejection. It first applies the
same blocker the CLI applies: the gold query must be `passed`, its stdout must
equal `expected_stdout`, and the recorded environment must equal the current
one; an accept that would fail a blocker is rejected with a 400 and writes
nothing.

A **reject** records why the record is not acceptable and keeps it `proposed`,
so it still cannot gate a release. `verification.rejection` is
`{reason, rejected_by, rejected_at}`; the record is rejected until an accept
clears it. A rejection needs a reason. The reason is the work item that must be
done before the record can be accepted, so the reviewer names what is wrong
rather than only that it is wrong. Rejecting an already-verified record reopens
it, and the list badge and the header's verified/proposed/rejected counts follow
the record.

The reviewer still runs the machine check from the CLI: the browser never
executes a gold query, because that would turn a review into an expensive
kernel run per click. The `Verification` panel shows the recorded query status
and its date, and the accept blocker refuses a record whose recorded check does
not pass.

The gold set has no rendered prompt. Each record carries a hand-authored
`question`, which is the list preview and the first block of the `Task` group.
The `Full prompt` panel composes the frame line, the program, the question, the
reference-set preamble, and the clue chains the way `04` renders a named-set
task (`prompt-content.md` §4.3), so a reviewer sees the layout the LLM model
would receive.
A multiple-choice record has no choice block in gold mode: the pool is a `03b`
construction output and only a constructed golden record carries it, so the
reviewer checks the target entity and the clue chain but not the lettered
options.
The detail panel then shows these groups when the row is a gold record:

- `Task`: the `Full prompt`, the question, the program, the `Clue chain`,
  each clue's order, clue type, reduction form, statement, and narrowing counts,
  and a `Reference sets` panel when the record declares a named reference set
  (each declaration's label, category, state scope, condition, declared count,
  and set clues);
- `Solution`: the answer, then `Verification` (the record status, who verified
  it and when, the rationale, and the recorded gold-query status, stdout, and
  date), then `Gold query` (the code, its expected stdout, and its hash);
- `Other`: `Task description` (target category, state scope, possible-answer
  count, reasoning steps, answer meaning and format, geometry requirement, and
  the uniqueness rule), `Coverage` (the vocabulary cell the record pins),
  `Excluded` (each expected absence and its reason), `Notes`, and `Environment`.

Every panel is a disclosure. The question starts closed because the selected
task's question is already visible in the task list. `Verification` is the one
panel open on first render; the rest open when the reviewer opens them and stay
that way across task switches.

The 3D view renders the record's program and colours the entities the record
names. A record stores no CAD graph entity ID, so the browser resolves the
record's entity references against the executed final solid with the filters in
[`golden/README.md` §4](../pipeline/testing/golden/README.md#4-entity-references):
`surface_kind`, `curve_kind`, `position`, `centroid_x`, `centroid_y`,
`centroid_z`, `length`, and `area`, plus the record extensions `axis` (the
face's outward normal) and `clue_id` (the set an earlier clue left). The first
evidence reference is orange and labelled `T`. Every other member of the
record's `answer_equivalent_set` also satisfies every clue, so it is drawn in
the same orange and labelled `T?`: it could also be the target, while the first
evidence reference stays the unique target. A pair answer's second evidence
reference is the reference the question names, so it is labelled `Q-ref` and
drawn in the same orange: the reviewer sees both ends of the pair. Each clue
reference takes its clue colour and is labelled `<order>-ref`, so a reference
never reads as the set the clue leaves. A property or comparison clue's narrowed
set takes the same clue colour and the bare order, because the final solid still
carries the reading that narrowed it, so the reviewer sees every reconstructible
step rather than only the last. A comparison step is reconstructed only when its
reference resolves to a face, edge, or vertex on the final solid; a reference to
a region, solid state, feature, CadQuery profile, operation, or an
unreconstructible earlier set leaves that step uncoloured. A face-adjacency
relation is reconstructed when both sides resolve, so its narrowed set also
takes the bare order; any other relation type and every provenance step show
only their reference. A record that declares a named reference set also draws
the set: the browser resolves the declaration condition and then each set clue
against the final solid, and draws every member left after the last set clue in
that clue's colour. Each member is labelled with its set and the presented items
that narrowed it, such as `R1,1,2`: the declaration and its set clues. A member
that also carries an answer role collapses the set to its bare label, such as
`T,R1,3,4,5`, because the set label implies its own chain; a member that carries
only clue roles keeps the items expanded, so the reviewer can see every set step
on the entity. Two sets stay as separate groups, `R1,1,2,R2,3,4`, so a member is
never read as belonging to the wrong set. A later clue that reads the set
(`reference_set_label`) resolves to the same members and names the set by that
label, so the set is drawn once per member rather than again as `<order>-ref`. A
set clue narrows only its own set, never the target candidates. When the
declaration, a set clue, or the resolved member count is not something the final
solid reproduces, the set stays uncoloured rather than being drawn with the
wrong members. An entity that carries several roles is drawn once: an answer
role beats every clue role, the latest clue step sets the clue colour, and the
label names every role it carries, such as `Q-ref,1-ref,2-ref`, `T,R1,3-ref`, or
`R1,1,2,3-ref`; a membership probe point is a magenta cross labelled `P`, with
the label lifted clear of the solid on a leader line so a point inside the shape
stays visible. Labels keep one screen size as the camera zooms, so a label does
not cover the shape the reviewer is looking at, and a long merged label shrinks
to fit its card.

In gold mode only a `face`, `edge`, or `vertex` reference has an entity on the
final solid. A `solid_state`, `region`, `feature`, CadQuery-profile, or
operation reference stays in the clue text and is not coloured: the final solid
does not carry those entities. The release scene instead marks a reference node
that has a graph centroid as a point, as described under
[Frontend](#frontend). A record whose target is one of them keeps the neutral
scene, and the `Target category` row in the `Other` group says why.

## Human step

The reviewer opens the review queue, opens a task, reads the prompt, orbits the
final solid state, and checks that each highlighted entity is the one the clue
names, that the answer matches the geometry, and that the wording is clear. The
verdict is recorded with the approval control, which appends `pass`, `pending`,
or `defect` (with the note) and the scene hash to the dataset release task
review ledger. `pending` records that the task was opened but not decided; it
stays at the front of the queue. The reviewer does not hand-edit the ledger.

In gold mode the reviewer opens each record, orbits the program's final solid
state, and checks that the answer is the one a careful human would give, that
the clue chain is true, narrowing, and necessary, and that the coverage cell is
the one intended. The reviewer then runs the record procedure up to the machine
check in
[`task-construction/README.md`](../pipeline/testing/oracles/task-construction/README.md#6-how-to-add-a-record),
and records `accept` or `reject` in the detail panel. A rejection names the
reason, which is the work item that has to happen before the record can be
accepted; the record stays `proposed`.

## What this does not prove

- that the answer is true; the answer checks are in
  [`../pipeline/03-task-generation/03b-construct-task-definitions/README.md`](../pipeline/03-task-generation/03b-construct-task-definitions/README.md);
- that the prompt is natural or unambiguous;
- that a coloured entity is the one the clue means; the browser resolves the
  record's reference, and the reviewer still checks the statement against the
  shape;
- that the sample is representative beyond the matrix;
- that the input's composition meets a quota target; the Distribution view
  counts what the input holds, and the live target ledger and the release
  selection report the targets;
- that the reviewer looked at the scene `scene_sha256` names; the hash proves
  which scene the browser served, not what the reviewer did with it;
- that a derived absence row is the right absence; the browser shows the row and
  its evidence and cannot re-derive the upstream rejection or completeness
  report;
- that the geometry residual bound covers a defect class the CAD graph
  kernel-oracle differential cannot detect.

In gold mode it also does not prove that the gold query still prints the
recorded stdout: that is the machine check in
[`verify_task_oracles.py`](../../../../tools/manual-verification/verify_task_oracles.py),
and the panel shows the date it was recorded. It does not prove that `03b`
reproduces the record; that test lands with the constructor.

The scene shows clue colours only when `--definitions` and `--graph` name a
`TaskDefinition` set and CAD graph built from the same program; the release
table alone has no clue-to-entity binding.
