# AGENTS.md

**Status:** active, 2026-12-03. Entry point for agents working in this
repository. It records only what an agent needs to start and to avoid breaking
the repository's contracts; every fact it names has its home in `docs/`.

## Read first

| Need | Document |
|---|---|
| How docs are written | [`docs/docs-conventions.md`](docs/docs-conventions.md) |
| Canonical reading order | [`docs/README.md`](docs/README.md) |
| Terms, and the Don't-say table | [`docs/glossary.md`](docs/glossary.md) |
| What the dataset must satisfy | [`docs/dataset/requirements/PRD.md`](docs/dataset/requirements/PRD.md) |
| What a P0 task may ask | [`docs/dataset/requirements/views/p0-task-vocabulary.md`](docs/dataset/requirements/views/p0-task-vocabulary.md) |
| What a P1 task may ask | [`docs/dataset/requirements/views/p1-task-vocabulary.md`](docs/dataset/requirements/views/p1-task-vocabulary.md) |
| Toolchains and libraries | [`docs/dataset/implementation/stacks.md`](docs/dataset/implementation/stacks.md) |
| Which language owns which work | [`docs/dataset/implementation/python-and-golang.md`](docs/dataset/implementation/python-and-golang.md) |
| Run, CLI, and exit codes | [`docs/dataset/implementation/run-contract.md`](docs/dataset/implementation/run-contract.md) |
| Code layout | [`docs/dataset/implementation/file-trees.md`](docs/dataset/implementation/file-trees.md) |
| Developer tools | [`docs/dataset/implementation/devtools/README.md`](docs/dataset/implementation/devtools/README.md) |
| How an LLM model is evaluated | [`docs/eval/implementation/runner.md`](docs/eval/implementation/runner.md) |
| Whether a performance change is in scope | [`DS-ADR-15`](docs/dataset/implementation/decisions.md#ds-adr-15--run-wall-time-is-cadquery-execution-not-graph-work) |
| What is open, and who decides it | [`open-questions.md`](docs/dataset/implementation/open-questions.md), [`missing-contracts.md`](docs/dataset/implementation/missing-contracts.md), and [`unimplemented-fixes.md`](docs/dataset/implementation/unimplemented-fixes.md) |
| What to build next, and where it stands | [`plans/nov/21/dataset-implementation-plan.md`](plans/nov/21/dataset-implementation-plan.md) |
| Why the next extraction pass costs what it does | [`plans/nov/28/extraction-rerun-optimization.md`](plans/nov/28/extraction-rerun-optimization.md) |

## Docs first (blocks implementation)

This repository is documentation-first: a behaviour is written down before it
is implemented, and missing or ill-defined docs block the implementation rather
than being written up afterwards. The docs take precedence over the code: they
record what should exist, not what happens to be there
([`docs/docs-conventions.md`](docs/docs-conventions.md#writing-method)).

Every changeset starts in canonical `docs/`, not only in `plans/`:

- A new or changed pipeline stage or sub-step starts as its step doc, with its
  input and output in `pipeline/io-contracts.md` and a `Verification` command
  that would make it `verified`.
- The doc mirror exists before the code: the same relative path under
  `pipeline/streamlined/` and `pipeline/testing/`, the test doc naming what must
  be verified.
- The decision the change rests on is recorded at its narrowest scope, and every
  new term is in `glossary.md`.

Implement only what those docs name. Do not invent a field, a pipeline stage, or
a test that no doc describes. If the doc is silent, raise the question with the
owner and settle it in the doc before writing code; silence is not a licence to
decide in code.

An unresolved question is recorded at its narrowest scope and mirrored in
[`open-questions.md`](docs/dataset/implementation/open-questions.md), naming the
owning doc and what it blocks. An absent contract goes in
[`missing-contracts.md`](docs/dataset/implementation/missing-contracts.md) with a
recommendation and a work item or owner action. A behaviour the docs already
decide but the code does not implement goes in
[`unimplemented-fixes.md`](docs/dataset/implementation/unimplemented-fixes.md)
when it is smaller than a plan work item. These files are ephemeral inventories:
the owning doc is authoritative and holds the resolution, and the mirror entry
is deleted when the item closes.

A plan owns order and state; a doc owns a contract. Do not restate a plan's
state in this file or in a contract doc — read the plan's work list.

Then the worked examples, then the generator. With the docs settled, design the
gold task matrix by hand before implementing the pipeline stage that must
produce it: tasks covering every clue type and answer meaning the release ships,
at a few reasoning-step counts, each with its answer and a plain-CadQuery query
that reproduces that answer. A missing combination is a work item, not a silent
absence; a contract that cannot yield an adequate hand-built task is the defect,
and the disagreement is cheaper to find there than in a finished run
([`testing/oracles/README.md`](docs/dataset/implementation/pipeline/testing/oracles/README.md#what-an-oracle-is)).

Because that contract is generally followed, the docs carry the answers and the
expected contract. Read the relevant docs before the code: the step doc, its
module `decisions.md`, the IO contract in `pipeline/io-contracts.md`, and
`glossary.md` for the terms. Read code afterwards, to see where and how the doc
is implemented. Code that contradicts its doc is a defect to record, not newer
truth to imitate.

## Current state

On 2026-11-21 the pre-rebuild generator (`dataset/`) and its training and
evaluation stack (`train_and_eval/`) were deleted from git. The tag
`before-deleting-the-old-generator-and-harness` preserves them in history. A
checkout that predates the deletion keeps only ignored `__pycache__` directories
on disk. Do not edit, import, or recreate those trees.

The deletion is a working state, not a decision to scrap the training and
evaluation stack. That stack remains part of the project: whether it is
rewritten, replaced, or retired, and when, is the owner's decision as a
developer, made later. Agents do not decide it. Do not record the deletion as a
scope decision, and do not move evaluation ownership into the dataset tree.
`docs/train-and-eval/` describes the stack the deletion removed: treat it as
design input for that later rewrite, not as documentation of existing code.
The `.agents/skills/run-experiments` skill predates the rebuild and names
`scripts/` and `configs/` that do not exist; do not treat its paths as current.

The replacement:

- `generator/` — Go module `github.com/MRiabov/CAD-QA/generator`: the CLI and
  orchestrator (`internal/run`), shared tables, writer, and cache
  (`internal/shared`), typed pipeline stage I/O (`internal/iocontracts`), the
  prompt-only evaluation view and grader (`internal/evaluation`), and one
  package per Go pipeline stage under `internal/stages/`.
- `generator/python/cadqa_dataset_generator/` — the Python worker and its
  protocol, plus the three Python pipeline stages `01d`, `02a`, and `02b`.
- `contracts/worker/v1/` — the checked-in JSON Schema for the worker documents
  (`DS-ADR-13`). The Pydantic authoring classes in `contracts.py` export it;
  the `01d` Go struct is generated from it, while the `02a` and `02b` Go
  structs are hand-written against their schemas. Do not hand-edit the
  generated half.
- `generator/config/` — the policy files, read by path and recorded by hash:
  `balance.yaml` and `scope-constants.yaml` are the P0 policy records; `p0/` and
  `p1/` add per-scope balance records and `p1/scope-constants.yaml` adds the
  P1 constants; `prompts.yaml`, `release-checks*.yaml`, `tolerance.yaml`, and
  the `invalidations/` declared dev-cache rules are shared.
- `docs/dataset/implementation/` — the canonical implementation docs: pipeline
  stage docs, their `streamlined/` and `testing/` mirrors, test data, and
  devtools.
- `eval/` — the Python evaluation runner that invokes an LLM model on the
  prompt-only view and writes the responses the grader consumes. It is a
  consumer tool: it never imports `generator` code and never owns release
  state (`EV-01`). Its requirements, contracts, and decisions are in
  `docs/eval/`.
- `tools/ci_cd/` — the repository gates; `tools/manual-verification/` — the
  dataset browser, oracle runners, residual sample, and yield report;
  `tools/contracts/` — the worker-schema exporter; `tools/dont-say-go/` — the
  Go declared-name extractor, its own module.

State and order are in the implementation plan's work list; extraction revision
cost and the rerun optimizations are in the extraction rerun plan. Read those
rather than inferring progress from the tree.

## Build and check

Run from the repository root unless stated:

```bash
(cd generator && test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./...)
(cd tools/dont-say-go && go test -count=1 ./...)
uv run pytest -q
uv run pyrefly check
uv run rumdl check docs plans
tools/ci_cd/file-length
tools/ci_cd/fanout
tools/ci_cd/check-test-ownership
tools/ci_cd/check-doc-mirror
tools/ci_cd/check-worker-contracts
tools/ci_cd/dont-say --ratchet tools/ci_cd/dont_say_baseline.txt \
  --names-ratchet tools/ci_cd/dont_say_names_baseline.txt
uv run pre-commit run --all-files   # after `uv run pre-commit install`
```

`go test -count=1` disables the test cache because the tests read fixtures under
`docs/` and `data/` outside the Go module root, and because the Python worker
reads its input in a child process the test cache cannot see. The heavy geometry
is restored from the fixture cache instead
([`00-testing-strategy.md#fixture-cache`](docs/dataset/implementation/pipeline/testing/00-testing-strategy.md#fixture-cache)).
The Go formatting and vet gate is `gofmt -l` plus `go vet`; the Go linters
(`gofumpt`, `goimports`, `golangci-lint`) are still TODOs in
[`stacks.md`](docs/dataset/implementation/stacks.md#pre-commit). Root `tests/`
holds only the CI/CD gate tests; the Python worker, evaluation, and devtool
tests sit beside their Python code (see [Tests](#tests)).

The file-length gate warns above 800 lines and exits non-zero above 1,200; its
policy is in
[`docs/dataset/implementation/file-trees.md`](docs/dataset/implementation/file-trees.md#file-length).
The only exemptions are generated code and one record document the owner
confirmed individually (a plan, a `decisions.md` log, or `glossary.md`); there
is no class rule, and a module that grows past the ceiling is split.

The doc-mirror gate requires every pipeline stage/sub-step contract doc to have
the same relative path under `docs/dataset/implementation/pipeline/streamlined/`
and `docs/dataset/implementation/pipeline/testing/`.

The worker-contract gate regenerates the checked-in JSON Schema from
`generator/python/cadqa_dataset_generator/contracts.py`, regenerates the `01d`
Go struct, and fails when either output differs.

The Don't-say ratchet only improves, and it has two counts: prose and declared
names. A change that lowers a hit count must lower the matching baseline file in
the same commit; never raise a baseline to make a check pass. Dated plans carry
`dont-say: allow-file` as historical records.

## Language boundary

Go is the default. Go owns `01a`–`01c`, `01e`, `02c`, `03a`–`03d`, `04`, and
`05`. Python is allowed only for work that needs Python execution semantics or a
Python-only CAD library: `01d` normalize programs, `02a` extract CadQuery AST,
and `02b` execute CadQuery. Convenience is not a reason to choose Python. New
pipeline-stage Python code needs a decision in
`docs/dataset/implementation/decisions.md`; the `eval/` runner and the devtools
are consumer code, not pipeline stages.

Go and Python share no process memory. Bulk data crosses the boundary as typed
Parquet tables; small control documents may be JSON. Go code does not import
CadQuery or OCP. Python code does not own release state. The worker's JSON
documents are defined once in `contracts/worker/v1/`; the wire name is the
snake-case pipeline stage name.

## Tests

Go is the default test language, and a Go test sits beside its package
(`generator/**/x_test.go`). It owns every Go pipeline stage, Parquet table,
oracle, golden record, and release artifact contract.

Python tests cover Python code only, in the suite that owns it:

- `generator/python/tests/` — the worker protocol and the `01d`/`02a`/`02b`
  modules under `generator/python/cadqa_dataset_generator/`. No other pipeline
  stage is tested in Python.
- `tests/ci_cd/` — the `tools/ci_cd/` gates.
- `tests/manual_verification/` — the Python devtools in
  `tools/manual-verification/`; the dataset browser's frontend behaviour belongs
  to the browser's own toolchain.
- `eval/tests/` — the evaluation runner and report under `eval/`.

Root `tests/` holds no files directly: one subdirectory per repo tooling family.
No pipeline-stage, artifact-contract, oracle, golden-record, release, or
prompt-template test is Python; `prompts.yaml` is validated by the Go `04`
loader test. A test for a Go-owned contract is a Go test in its package. When it
needs CadQuery, OCP, or PyArrow, it starts the Python worker or tool and owns the
assertion. "It needs CadQuery" does not make a pytest file. The full rule is in
[`docs/dataset/implementation/python-and-golang.md#tests`](docs/dataset/implementation/python-and-golang.md#tests).

## Contracts that are easy to break

- **Parquet is typed.** A struct, list, or tagged union is a Parquet struct,
  list, or nullable group, never a JSON string (`DS-ADR-03`). A new JSON column
  needs a stated reason.
- **UUIDs use the Parquet UUID logical type.** Go writes `uuid.UUID` with
  `parquet-go`; PyArrow reads it as `pa.uuid()`. Polars never rewrites a graph
  table because it drops the logical type (`DS-ADR-05`).
- **Bulk state is Parquet; JSON is control only.** The run manifest, pipeline stage
  completion markers, and the deficit ledger are the JSON exceptions.
- **A unit identity covers only the inputs that determine its rows**
  (`DS-ADR-07`). Scheduling inputs — plan targets, plan version, the deficit
  ledger, family assignment — are not identity. Keying a unit by a file it never
  reads re-executes it for free and invalidates a warm cache.
- **A rerun is deterministic.** The same inputs, declared versions, and
  `journal_shard_count` produce byte-identical parts and the same `run_id`. A
  forced recompute that produces different bytes is a defect.
- **The worker protocol is a checked-in schema** (`DS-ADR-13`).
  `generator/python/cadqa_dataset_generator/contracts.py` is the authoring form
  for `contracts/worker/v1/`; the `01d` Go struct is generated from it and the
  `02a`/`02b` structs are hand-written against their schemas. Change the Python
  class, then regenerate the `01d` half; `check-worker-contracts` fails
  otherwise.
- **Prompt text is data, except the reference and target phrases.** Question,
  clue sentence, choice, and label copy lives in `generator/config/prompts.yaml`;
  code selects a template ID and fills typed placeholders. The reference phrase
  is composed by `04` from label-table words and a closed connector vocabulary,
  because its shape is chosen by typed binding data (`DS-ADR-26`), so a change
  to that phrase edits `04` and its test. The target phrase is composed for the
  same reason: its shape is chosen by the typed target, and a solid-state target
  is `the final solid state` (`task-structure.md` Q9). A template change bumps
  the prompt version and hash.
- **Every convention lives in the conventions block.** The frame and state
  sentences, the CadQuery workplane x direction, the added and removed material
  words, the material-volume sign, and the seam rule are one block before the
  program text, each present only when its condition holds. No convention is
  rendered after the question or the program; `05` refuses a row whose
  convention phrase is not in the pre-program block
  ([`prompt-content.md` §1.1](docs/dataset/requirements/prompt-content.md#11-conventions-block)).
- **Failures are rows.** A rejected program or task becomes a failure record,
  not a log line and not an exception that aborts the run.

## Documentation rules

- Read `docs/docs-conventions.md` before adding or editing a doc.
- The owner reviews `docs/dataset/requirements/views/`, not the requirement
  tables. A change the owner must approve — a new capability, measurement,
  clue string, or reference form — lands in a view in the same change; a rule
  the views do not project is unreviewed.
- One fact has one home. Link the decision; do not copy the rationale. Plan
  state belongs in the plan, not in this file or a contract doc.
- Decisions live at the narrowest scope: step doc, then module
  `decisions.md`, then the feature layer (`dataset/requirements/decisions.md`
  for `DS-REQ-*`, `dataset/implementation/decisions.md` for `DS-ADR-*`, and
  `eval/implementation/decisions.md` for `EV-*`), then
  `docs/development-plan.md`. There is no central `docs/adr/`.
- Cite by anchor or `path::symbol`, never by line number.
- Mark unverified claims with a status tag (`exists`, `missing`, `stale`,
  `[unverified — needs <env>]`, `[unknown]`). A status moves up only when a
  check passes.
- `P0`, `P1`, and `P2` are implementation order, not task labels (`DS-ADR-01`). A
  task is never labelled with a priority, and no release column records one.

## Repository workflow

- Do repository work in a worktree under `.worktrees/<slug>`, never in the
  primary checkout. Branch from the local integration branch (`main`) while it
  is ahead of `origin/main`; otherwise from `origin/main`.
- Other agents may have work in flight under `.worktrees/*`. Leave a branch,
  worktree, cache, or run directory you did not create alone;
  `git worktree list` shows them.
- **Reruns are P1.** `--scope` defaults to `p1`; do not start a `p0` run
  unless the owner asks for one in that conversation
  ([`run-contract.md#9-command-line-interface`](docs/dataset/implementation/run-contract.md#9-command-line-interface)).
- **No run without permission.** Do not start a dev run or a release run on your
  own initiative; ask in that conversation and wait for the owner's yes. The
  rule is sharpest for a cold run, which executes `02b` over the whole slice and
  pins every core and most of memory for 7–15 minutes: a rerun meant to resume
  from `runs/cache` is the normal case, and noticing that the work is not
  actually warm is a reason to stop and ask rather than to wait it out. Fixes
  are rerun as a batch too: collect the fix set and ask for one run over it,
  instead of proposing a run after each individual change.
- Reuse one cache. Point every run at the shared `runs/cache` with
  `--cache-dir runs/cache` instead of giving a run a cache of its own: entries
  are keyed by unit identity, so a second cache duplicates the same parts and
  costs disk without buying a hit. A run that must be cold on purpose, such as a
  cache-effect control, keeps its own cache directory and records why in its
  `command.sh`
  ([`run-contract.md#8-cache`](docs/dataset/implementation/run-contract.md#8-cache)).
- **The fixture cache is shared too.** Geometry tests restore their `02c`
  graphs and the support derivation from the primary checkout's
  `runs/test-cache`; every worktree resolves that directory through its `.git`
  file, so concurrent agents reuse identical inputs and stay disjoint on
  different ones. `CADQA_TEST_CACHE=off` forces a cold run, and a path
  overrides the root. Entries are read-only and self-prune once an hour to
  `CADQA_TEST_CACHE_MAX_AGE_DAYS` (14) and `CADQA_TEST_CACHE_MAX_BYTES`
  (4 GiB). `rm -rf` is safe but cold for every checkout.
- Commit after each completed, self-contained step. Commit locally; do not push,
  open a pull request, or run CI unless the owner asks in that conversation.
- Do not rebase. Sync by merging `origin/main` into the branch and keep the
  merge commit.
- Work lands by squash-merge into local `main`; the owner decides when. The
  durable description goes in the squash-merge commit message, because branch
  commits are discarded.
- No artifact is committed. `data/`, `runs/`, `.worktrees/`, caches, and build
  output are gitignored; manual-verification tools write under
  `runs/manual_verification/<tool>/`.
- A pipeline-stage reason that rejects more than 5% of the stage's input is a
  defect to patch before the checkpoint, not a miss to report; only the owner
  can waive it, and the waiver is recorded with the verdict. The rule and its
  worked examples are in
  [`manual-verification-protocol.md`](plans/nov/21/manual-verification-protocol.md#failure-budget).
- Report every non-text artifact (screenshot, render, PDF, log, archive) with
  its full absolute path.
