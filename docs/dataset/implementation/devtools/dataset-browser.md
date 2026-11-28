# Dataset browser

**Status:** available, 2026-11-23; broadened from a task-list viewer into the one
human review frontend on 2026-11-27. Browsing a release table or the checked-in
gold task oracles, the dataset release task review ledger write, the
coverage-gap review queue, the clue-coloured scene with clue labels, the
`pending` verdict, and the read-only absence and geometry residual ledger views
are `available`. Gold mode stays read-only.

`tools/manual-verification/dataset_browser.py` serves a local JSON API over one
release `release.parquet`, one directory of
[task-construction oracles](../pipeline/testing/oracles/task-construction/README.md),
or one release run's review inputs. `tools/manual-verification/dataset-browser/`
is a Vite+ app that lists, filters, and opens tasks; the 3D view is three.js.

It is the one human frontend for dataset review. A sample is a view over the
release, not a second tool: the browser selects and orders the tasks and records
the verdicts, and `05` reads the same ledger. There is no separate batch
renderer and no static image export: the browser draws the final solid state as
a live three.js scene.

## Views

The primary view is **Tasks**. A top-level **Other** menu opens the review
documents that are not task rows:

| View | Input | What a person does |
|---|---|---|
| Tasks | release table, gold oracles, or constructed definitions | Opens one task: prompt (when there is one), gold answer, and the final solid state with the target and clue-bound entities in distinct colours. |
| Review queue | release table and the run's task reasoning step support table | Works the sample in coverage-gap order. It is a sort over the Tasks view, not a second list. |
| Dataset release absence ledger | `absence-ledger.parquet` | Reads why each absent program, capability, or capacity was dropped. Read-only. |
| Dataset release geometry residual ledger | `residual-ledger.parquet` | Reads the CAD graph kernel-oracle differential result per drawn program. Read-only. |

The absence and residual ledgers have no human verdict. Their rows are derived
from upstream artifacts, so the browser shows them and never asks for a `pass`
or a `defect`. A person who needs to question one of those rows does it outside
this contract, against the evidence the row cites. The task review ledger is the
only ledger the browser writes.

## Invocation

Development uses two terminals, so the frontend hot-reloads while the API keeps
the task rows and the scene cache in memory:

```bash
uv run python tools/manual-verification/dataset_browser.py \
  --release runs/run0001/05-validate-and-export-release/current

cd tools/manual-verification/dataset-browser
pnpm install
pnpm dev
```

`--release`, `--oracles`, and `--definitions-only` are mutually exclusive, and
one is required. `--oracles` takes the directory of gold records, so the gold set
is reviewable before any release exists:

```bash
uv run python tools/manual-verification/dataset_browser.py \
  --oracles docs/dataset/implementation/pipeline/testing/oracles/task-construction
```

`--definitions-only` takes the `03b` parts directory and renders constructed
definitions before `04` exists, so the `P0-W4a` owner review has a frontend:

```bash
uv run python tools/manual-verification/dataset_browser.py \
  --definitions-only runs/run0001/03b-construct-task-definitions/parts \
  --review-ledger runs/run0001/03b-construct-task-definitions/definition-review-ledger.parquet \
  --graph runs/run0001/02c-build-cad-graph/parts
```

The definitions-only view shows the task description, the canonical clue
sequence, the answer, and the final-state scene; it has no prompt, because at
`P0-W4a` no prompt is rendered. The browser writes a `review_kind=definition`
row to the ledger with `prompt_sha256` null. A release review never writes that
review kind.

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
`--definitions` supplies the `TaskDefinition` set the ledger keys on when the
input is a release; `--definitions-only` is the standalone input mode above and
implies the same set. When the release sits inside a run, the API reads
`<run_dir>/03b-construct-task-definitions/parts` and the default ledger path;
otherwise pass both flags. `--support-table` supplies the task reasoning step
support table the review queue reads, and defaults to
`<run_dir>/03a-allocate-task-quotas/support/support.parquet` when the release
sits inside a run. `--graph` supplies the CAD graph whose entities carry the
fingerprint of each clue-bound entity; without it the scene is one neutral
colour and the clue labels are absent. The graph flag accepts one `02c` part
directory or a parts directory containing `*/nodes.parquet` files.
`--absence-ledger` and `--residual-ledger` override the two read-only ledger
paths.

## Inputs

One of:

- the release `release.parquet` row set, with the Python fence in each row's
  prompt as the program the reviewer reads;
- the gold-oracle directory, one `<slug>.json` per record; the record's
  `program.text` is the program and its answer, clues, gold query, coverage,
  and exclusions are the review material;
- the `--definitions-only` parts directory, one `TaskDefinition` row per task
  plus the CAD graph for the scene. This mode exists for the `P0-W4a` owner gate
  before `04` renders a prompt.

The release table carries no separate program column, and the prompt is the
reviewer's own view of the program, so the fence is the right input. The API
executes the program: run it only on a release you generated, or on the
checked-in gold records. Gold rows take their split and subset from the input
(`gold`/`oracle`), not from a release column; a definitions-only row takes them
from the definition's assignment fields.

The review queue also reads the task reasoning step support table from the run
(`03a-allocate-task-quotas/support/support.parquet`); it is not copied into the
release. The clue-coloured scene additionally reads the `TaskDefinition`
set and the CAD graph: the release row does not carry the clue-to-entity binding.
The browser matches a graph entity to the shape by the geometric fingerprint —
face centroid, area, normal, and bounding box; edge endpoints and length; vertex
point — and two entities in one state and category with the same fingerprint are
rejected at graph build, so the match is unique.

When a release has already exported, `release.parquet` and the three ledgers sit
in the release directory. The browser reads them from there; `--absence-ledger`
and `--residual-ledger` override the paths while the release is still being
reviewed, and `--support-table` points at the run's support table when the run
directory has moved. Without an override the absence and residual ledgers are
looked for in the release directory first and then in
`<run_dir>/05-validate-and-export-release/`. A missing ledger leaves its view
empty and names the path it looked for; it is not an error. The task review
ledger is written to the run, not into the release: its default path is
`<run_dir>/05-validate-and-export-release/review-ledger.parquet`, which is the
default `05` reads. A release directory already exported keeps the ledger copy
`05` made, so re-reviewing a copied ledger never edits the release.

## Review queue

The queue applies the sampling matrix in the
[`05` review gate](../pipeline/05-validate-and-export-release.md#review-gate):
the cross product of clue type, answer meaning, answer format, and task
reasoning step count, restricted to the cells the support table supports and the
release contains. The matrix rule has one home in `05`; the browser only orders
the tasks the rule selects.

A **review cell** is one such tuple. A release row contributes one cell per
distinct clue type in `clue_types`; a row with no clue contributes one cell with
clue type `none`. A cell is **required** when the support table marks the
`clue_type`, `answer_meaning`, and `answer_format` values supported at that task
reasoning step count and at least one release row is in it. The `none` clue type
needs no support row: a no-clue task is required when its answer meaning and
format are supported. A cell is **covered** when at least one task in it has a
current `pass`: the latest ledger row for the task's current
`(task_id, definition_sha256, prompt_sha256)` key with verdict `pass`. A
`pending` or `defect` row, and a pass recorded against an older key, do not
cover a cell.

The order is the coverage gap, largest first:

1. a task with at least one uncovered required cell;
2. then a task in a reasoning step tier of 6–10 that is below the 30-pass target,
   the tier with the larger remaining count first; the tier target is 30 tasks
   or every task in the tier when it has fewer, and a pass counts once per task;
3. then the higher task reasoning step count;
4. then a stable SHA-256 of the release seed and `task_id`, so two runs open the
   same queue.

The API reports each task's primary cell: its first uncovered required cell in
canonical `(clue type, answer meaning, answer format, step)` order, or its first
required cell when every cell is covered. A task with a current `pass` stays in
the list with its verdict and review date; the queue never hides reviewed work.
A `defect` stays in the cell's gap until the task is re-reviewed. A task that
the reviewer recorded `pending` stays in the gap and is shown as `pending`; the
verdict means "looked at, no decision", and it never covers a cell.

## Definitions-only review

The `P0-W4a` owner gate reviews 15–30 constructed definitions on real graphs
before the full vocabulary and before `04` exists. The definitions-only input
selects that sample deterministically:

1. take the accepted `TaskDefinition` rows at the run's current plan version;
2. group them by `(target_category, answer_meaning)`;
3. order each group by `sha256(plan_seed || task_id)` ascending;
4. take at least one definition from every group, then fill to 30 in the same
   order;
5. if fewer than 15 definitions exist, show all of them and record the shortfall
   in the ledger's review note.

The queue orders the groups by the number of unreviewed definitions, so the owner
sees the thin cells first. The review checks the task description, the canonical
clue chain, the answer, and the scene: does each highlighted entity match the
clue, is the answer right, and is the task well formed. A `pass` or `defect` is
written as a `review_kind=definition` row keyed by `(task_id,
definition_sha256)`; `prompt_sha256` is null. A definition review does not cover
a release cell, and `05` ignores it.

## Outputs

The tool writes no release file. It writes the
[dataset release task review ledger](../../requirements/release-dataset-contract.md#dataset-release-task-review-ledger)
for a release row the reviewer records a verdict on, at
`<run_dir>/05-validate-and-export-release/review-ledger.parquet`, the default
path `05` reads; `--review-ledger` overrides it and `--reviewer` names the
reviewer. `05` copies the ledger into the release and never renders.

It caches one tessellation per program, `TaskDefinition`, and CAD graph identity
under
`runs/manual_verification/dataset_browser/cache/<program_sha256>-<definition_sha256>-<graph_identity_sha256>-v<scene_version>.json`,
so tasks that share a program and definition share a scene while two tasks that
colour different entities on the same program do not. A gold record has no
`definition_sha256`, and a scene without a graph has no graph identity, so those
parts of the name are `gold` and `neutral`.
It writes no PNG and no per-task card. `node_modules/` and `dist/` are ignored;
the frontend code and `pnpm-lock.yaml` are checked in.

## Dataset release task review ledger

The approval action appends the row the
[release contract](../../requirements/release-dataset-contract.md#dataset-release-task-review-ledger)
defines: `task_id`, `definition_sha256`, `prompt_sha256`, `review_kind`,
`verdict`, `reviewer`, `reviewed_at`, `defect_note`, `scene_sha256`, and
`scene_version`. The key is `(task_id, definition_sha256, prompt_sha256,
review_kind)`; a later row with the same key supersedes an earlier one, and
`pending` never satisfies the review gate. A release row has
`review_kind=release_task`; a definitions-only row has `review_kind=definition`
and a null `prompt_sha256`. The browser writes release and definition rows only;
a gold record's verification stays in its JSON record.

`scene_sha256` is SHA-256 over the canonical scene payload the browser served, so
the evidence is the scene the reviewer orbed, not a screenshot. The scene is
reproducible from `program_sha256`, the `TaskDefinition`, the CAD graph, and
`scene_version`.

## API

| Route | Returns |
|---|---|
| `GET /api/facets` | Task count, the input (`release` or `gold`), the filter values the data contains, whether the approval action is enabled with the reason when it is not, and whether the review queue is enabled with its reason. |
| `GET /api/tasks?offset=&limit=&search=&split=&subset=&target_category=&answer_meaning=&order=&seed=` | One page of task summaries. `order=random` with a `seed` is stable. |
| `GET /api/tasks/<task_id>` | Prompt (null for a gold row), program, answer, choices, diagnostics, and the gold record. |
| `GET /api/tasks/<task_id>/scene` | Tessellated triangles and line segments, bounds, legend, labels, and counts. |
| `GET /api/review-queue?offset=&limit=&search=&split=&subset=&target_category=&answer_meaning=` | The review queue in coverage-gap order, with each task's cell, tier, latest verdict, gap flag, and order reason. The filters keep the list's current filter values. |
| `GET /api/reviews?task_id=` | The latest verdict for the task's current `(definition_sha256, prompt_sha256)` key, or none. |
| `POST /api/reviews` | Appends one ledger row; the body carries `task_id`, `verdict`, and `defect_note`. `scene_sha256` and `scene_version` are optional and must match the served scene when present. |
| `GET /api/absence-ledger?offset=&limit=` | Rows from the dataset release absence ledger. Read-only. |
| `GET /api/residual-ledger?offset=&limit=` | Rows from the dataset release geometry residual ledger. Read-only. |

`limit` is capped at 200. The scene is cached by `program_sha256`, the task
`definition_sha256` (or `gold`), and `scene_version`, so a change to the
tessellation or to the clue bindings invalidates it.

## Frontend

The app is three columns: the task list with the filter bar, the 3D view, and the
detail panel. A top-level `Other` menu opens the two read-only ledger views; the
`Tasks` view is the default. The task list has a `Review queue` toggle that
replaces the file order with the coverage-gap order while keeping the same list
and filters, so the queue is a sort over the Tasks view. The detail panel groups
its content into `Task`, `Solution`, and `Other`, in that order. `Task` holds the
`Full prompt`, the question, the program, and, for a gold record, the clue chain;
`Solution` holds the answer, the verification, and the gold query; `Other` holds
the metadata panels behind disclosures. The answer sits after the clue chain, so
the reviewer reads what narrows the target before seeing the answer. Panel open
state lives in the detail pane, so a panel the reviewer opened stays open when
they switch tasks. The `Full prompt` panel is the release prompt for a release
row; a gold record has no `04` render, so it assembles the record as one plain
block: the program in a Python fence, the question, and the clue statements. A
release row's detail pane carries the approval control: `pass`, `pending`, and
`defect`, a note required on `defect`, and the task's latest verdict. The program
and gold query are syntax-highlighted with `prism-react-renderer`. The 3D view
uses three.js `OrbitControls` with `Z` up, so the view matches the program frame,
and a corner `ViewHelper` shows the axes. The target and each clue-bound entity
are drawn in a distinct colour and labelled with the clue number (or `T` for the
target) by a sprite at the entity's centre. A task whose definition or graph is
unavailable keeps the neutral single-colour scene.

`vp check` formats, lints, and checks the app; `vp build` writes `dist/`. The
workflow is the `vite-plus` skill. `vp test` is available for component tests
when they are added.

## Gold oracles

Gold mode is read-only. It writes no record and changes no verification status;
the reviewer edits the JSON through the documented procedure in
[`task-construction/README.md`](../pipeline/testing/oracles/task-construction/README.md).
The approval action above applies to release rows, not to a record's
`verification` block.

The gold set has no rendered prompt. Each record carries a hand-authored
`question`, which is the list preview and the first block of the `Task` group.
The detail panel then shows these groups when the row is a gold record:

- `Task`: the `Full prompt`, the question, the program, and the `Clue chain`,
  each clue's order, clue type, reduction form, statement, and narrowing counts;
- `Solution`: the answer, then `Verification` (the record status, who verified
  it and when, the rationale, and the recorded gold-query status, stdout, and
  date), then `Gold query` (the code, its expected stdout, and its hash);
- `Other`: `Task description` (target category, possible-answer count, reasoning
  steps, answer meaning and format, geometry requirement, and the uniqueness
  rule), `Coverage` (the vocabulary cell the record pins), `Excluded` (each
  expected absence and its reason), `Notes`, and `Environment`.

Every panel is a disclosure. The question starts closed because the selected
task's question is already visible in the task list. `Verification` is the one
panel open on first render; the rest open when the reviewer opens them and stay
that way across task switches. The 3D view renders the record's program the same
way it renders a release program.

## Human step

The reviewer opens the review queue, opens a task, reads the prompt, orbits the
final solid state, and checks that each highlighted entity is the one the clue
names, that the answer matches the geometry, and that the wording is clear. The
verdict is recorded with the approval control, which appends `pass`, `pending`,
or `defect` (with the note) and the scene hash to the dataset release task review
ledger. `pending` records that the task was opened but not decided; it stays at
the front of the queue. The reviewer does not hand-edit the ledger.

In gold mode the reviewer opens each record, orbits the program's final solid
state, and checks that the answer is the one a careful human would give, that
the clue chain is true, narrowing, and necessary, and that the coverage cell is
the one intended. The reviewer then follows the record procedure in
[`task-construction/README.md`](../pipeline/testing/oracles/task-construction/README.md#6-how-to-add-a-record)
to check, record, and accept the record.

## What this does not prove

- that the answer is true; the answer checks are in
  [`../pipeline/03-task-generation/03b-construct-task-definitions/README.md`](../pipeline/03-task-generation/03b-construct-task-definitions/README.md);
- that the prompt is natural or unambiguous;
- that the sample is representative beyond the matrix;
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
`TaskDefinition` set and CAD graph built from the same program; the release table
alone has no clue-to-entity binding.
