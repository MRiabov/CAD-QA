# CI/CD contract

**Status:** active — initial version, 2026-11-21; cache pins corrected and the
workflow verified 2026-11-27. The first two pushes to `main` (2026-11-21 and
2026-11-25) failed before any job started because `astral-sh/setup-uv@v10`
does not resolve. With the pin at `v10.4.0`, run `46027279335` passed all three
jobs: `quality-and-plan` 35 s, `python` 35 s, `go` 1m 0s.

## Purpose

This is the contract for what continuous integration runs, when it runs, and
what it deliberately does not run. The aim is fast, incremental feedback: one
cheap job always runs and decides which test suites the change can reach. CI
never runs a suite the diff cannot reach; the full suite is a local command, run
when the owner needs it.

CAD-QA has no deployable service. "CD" here means the checks that keep a change
safe to keep; there is no deployment step. LLM training and GPU evaluation are
experiments, not CI jobs.

## Triggers

| Event | What runs |
|---|---|
| Pull request | The quality job, then the suites the plan selects. |
| Push to `main` | The same, for the merge diff. |

There is no scheduled or manual full run. The full suite is the local command
in "Local parity"; CI stays incremental.

A push to a feature branch does not trigger CI. Open a pull request.

The concurrency group is keyed on the pull request number or the ref, with
`cancel-in-progress: true`, so a newer push supersedes an older run.

## The quality-and-plan job

`quality-and-plan` always runs. It owns the checks that read the tree rather
than the changed lines, and it computes the plan.

1. **Markdown.** `rumdl check docs plans` against `.rumdl.toml`.
2. **Don't-say terms.** Two ratchets, prose and declared names, over
   `docs`, `plans`, `contracts`, `generator`, `tests`, and `tools`. The check
   runs `tools/dont-say-go` through the Go toolchain, so the job installs Go
   before it runs.
3. **Don't-say Go extractor.** `go vet ./...` and `go test -count=1 ./...` in
   `tools/dont-say-go`, so the syntax helper the checker shells out to is itself
   tested.
4. **Don't-say checker tests.** `tests/ci_cd/test_check_dont_say.py` through
   `pytest`, so the policy and the ratchet behaviour are tested.
5. **Doc mirror.** `tools/ci_cd/check_doc_mirror.py` requires the same relative
   path under `streamlined/` and `testing/` for every pipeline stage and
   sub-step contract doc.
6. **Directory fanout.** `tools/ci_cd/check_fanout.py` requires every tracked
   directory to have at most 10 immediate subdirectories; the repository root
   has 15. The rule and its exception list are in
   [`file-trees.md`](../dataset/implementation/file-trees.md#directory-fanout).
7. **Test ownership.** `tools/ci_cd/check_test_ownership.py` admits a Python
   test only under `generator/python/tests/`, `tests/ci_cd/`, or
   `tests/manual_verification/`, and a Go test only beside a non-test `.go`
   file. The rule is in
   [`python-and-golang.md#tests`](../dataset/implementation/python-and-golang.md#tests).
8. **Plan.** `tools/ci_cd/ci_plan.py` reads the diff and writes the `go` and
   `python` outputs.

The job does not install the project environment. `rumdl` runs through `uvx`,
the Don't-say check runs through the Go toolchain, and the remaining Python
checks run through `uv run --isolated --no-project --with 'pydantic>=2.14'`
(plus `--with pytest` for the checker tests), so the job installs a few
megabytes of tools instead of the project environment.

The job is a dependency of both suites. A red Markdown, Don't-say, doc-mirror,
or test-ownership check stops the suites before they spend runner minutes; that
is deliberate.

## The plan

`tools/ci_cd/ci_plan.py` classifies the changed paths into the test suites they
can reach. The script is the executable plan; the table explains the intent.

| Changed path | Go | Python | Why |
|---|---|---|---|
| `generator/python/**` | yes | yes | Python worker; the Go bridge test starts it, and `generator/python/tests/` covers the worker. |
| `generator/**` | yes | no | Go module. |
| `contracts/**` | yes | yes | Worker contract documents; the Python validator and the generated Go types both read them. |
| `tests/**` | no | yes | Root tests: the CI/CD gates. |
| `tools/**` | no | yes | Python CI gates and devtools, and their tests. |
| `docs/dataset/implementation/pipeline/testing/**` | yes | no | Oracle and golden records are read by Go stage tests. |
| `docs/**`, `plans/**`, `specs/**`, `experiments/**`, `.agents/**` | no | no | The quality job still runs the docs checks. |
| Root Markdown files, `.gitignore`, `.rumdl.toml`, `.pre-commit-config.yaml` | no | no | The quality job still runs. |
| `generator/config/**` | yes | no | Generator policy and prompt inputs; the Go loaders and their tests read them. |
| `pyproject.toml`, `uv.lock`, `.python-version` | yes | yes | Both environments. |
| `.github/workflows/**` | yes | yes | The CI definition. |
| Unknown, empty, or unreadable diff | yes | yes | Fail open. |

Every row also runs the quality job; the two columns are the test suites only.

The classification fails open. A path no rule claims, an empty diff, or a diff
that cannot be read wakes every suite. Skipping a suite that should have run is
the expensive mistake; running one that need not have is the cheap one. A new
top-level path therefore costs a full run until the table learns about it.

The classifier is tested in `tests/ci_cd/test_ci_plan.py`, including the
unknown-path and empty-diff cases. That is the part a glob filter cannot
express: an unmatched path would silently skip every suite.

## Test suites

Path scoping lives in job-level `if:` conditions, never in workflow-level
`paths:`. A job skipped by a job-level `if:` reports `skipped`, which GitHub
counts as successful for required checks. A workflow that never starts leaves
its checks pending, which would block a pull request that legitimately does not
need that suite.

### Go

```bash
cd generator
test -z "$(gofmt -l .)"
go vet ./...
go test -count=1 ./...
```

`-count=1` is deliberate. Go's test cache hashes a file only when the test
binary opens it under the module root, and it cannot see a read performed by a
child process. The module root is `generator/`, while the tests read the
coverage fixtures, golden records, oracle records, and expected support tables
under `docs/`, the external dataset fixtures under `data/`, and the Python
worker code that `02a`/`02b` run as a subprocess. A cached pass after one of
those changed is a false green, so the test gate re-executes. The build cache
still works, and the geometry a re-execution would repeat is restored from the
[fixture cache](../dataset/implementation/pipeline/testing/00-testing-strategy.md#fixture-cache);
a push to `main` also runs the witness tier with `CADQA_TEST_CACHE=off` as the
cold control.

The Go job installs the `worker-bridge` dependency group, not the full
environment. `generator/internal/shared/python_worker_test.go` starts
`cadqa_dataset_generator.worker` as a child process, and that worker imports
only `orjson` and `pydantic`. The group is 8 MB; the full environment is 2.3 GB.

### Python

```bash
uv sync --frozen --no-default-groups --group test
uv run --frozen --with 'pyrefly==1.5.0' pyrefly check
uv run --frozen --no-sync pytest -q
```

`--frozen` makes the lockfile authoritative; CI never re-resolves. The explicit
sync followed by `--no-sync` separates the install from the test, so a slow run
is attributable.

The static check runs in this job, not in `quality-and-plan`, because Pyrefly
resolves imports through the project environment: without the base
dependencies it would report every `pydantic` and `pyarrow` import as missing.
`uv run --with` layers the checker onto the synced environment, so the job still
does not install the `dev` group. The `pyrefly==1.5.0` pin is the version
`uv.lock` resolves; a checker bump is a visible change in both places, like the
`rumdl` pin.

CI installs the base dependencies and the `test` group, not the local `dev`
group. The `dev` group carries pyrefly, ruff, pre-commit, and the experiment
drivers (`hf`, `vastai`, `kaggle`); the suite needs pytest and the worker's
runtime, nothing else. The result is about 359 MB; the full `dev` environment is
about 644 MB, and the kernel extra takes it to about 2.3 GB.

The CAD kernel is the `cadquery` extra, not a base dependency. The current tests
do not import it, and CI does not install it. Only pipeline stage `02b` imports
it. When the `02b` integration test lands, the `pipeline` suite installs
`--extra cadquery`; the current suite stays the lean `contract` suite. The
`pipeline` suite runs the committed pipeline fixture pool and the hand-authored
golden and oracle programs. It fails rather than skips when the kernel is
absent, and it fails when it collects zero kernel tests; a marked-skip kernel
job that passes is the failure mode this rule prevents.

The base dependencies still include pyarrow and polars (about 335 MB of the
359 MB) because the Python worker's pipeline stages read and write Parquet. That
is the worker's runtime, not a test-only convenience.

The uv cache makes the install about 1 s warm; only a lockfile change pays the
cold download.

### One suite per language

Do not split unit and integration tests yet. The suites take 1-2 s; a split
would add a second checkout, toolchain setup, and cache restore to save at most
a second of test time.

Split a suite when one of these is true:

- its warm wall clock exceeds about 2 minutes;
- part of it needs a resource the rest does not (CadQuery or OCP, network, a
  large fixture, a service, a GPU);
- part of it is flaky and would block the fast feedback loop;
- the split lets the fast part install a materially smaller environment.

Then split by requirement, not by the word "unit": a `contract` suite with no
CadQuery and no fixtures, and a `pipeline` suite with the real kernel, Parquet,
and the end-to-end test. The `pipeline` suite adds `--extra cadquery`; the
`contract` suite stays on the base environment. The testing strategy already
makes the `pipeline` suite the real one. The split will be forced by
pipeline stage `02b`, not chosen for symmetry.

Mechanisms when the split lands: Go build tags on integration test files
(`//go:build integration`) or `testing.Short()`; pytest markers with
`--strict-markers` and `-m "not pipeline"`. Do not move files into new
directories just to name the split.

## Caching

`astral-sh/setup-uv` caches the uv cache directory. The key hashes the files
matched by `cache-dependency-glob`; a changed lockfile or Python version
produces a new key.

| Job | `cache-dependency-glob` | `cache-suffix` |
|---|---|---|
| `quality-and-plan` | `pyproject.toml`, `uv.lock`, `.python-version`, `.pre-commit-config.yaml`, `.rumdl.toml`, `.github/workflows/ci.yml` | `quality` |
| `go` | `uv.lock`, `.python-version` | `worker-bridge` |
| `python` | `uv.lock`, `.python-version` | `tests` |

The suffix is the per-job cache prefix. Two jobs that install different
dependency sets from the same lockfile must not share a key: the GitHub cache is
immutable, and the second save of an existing key fails with HTTP 409. The
suffix prevents that race.

`cache-python: true` caches a managed Python installation when uv installs
one. On the pinned `ubuntu-24.04` image the system Python 3.12 satisfies
`.python-version`, so uv uses `/usr/bin/python3.12` and the action skips that
cache with a "no managed Python installation" annotation; the uv cache itself
is still saved. `.python-version` remains the one home for the version.

The cache is branch-scoped: a pull request restores from the base branch but
writes its own entry. GitHub's default cache limit is 10 GB per repository,
and an entry not accessed for 7 days is evicted; both can be raised, and
storage above the default is billed. The uv and Go caches here are far below
that, so no pruning, cache-warm workflow, or cache-limit check is part of this
contract.

`actions/setup-go` caches the module cache and the build cache. In the `go` job
the key is `generator/go.sum`; a cold build cache compiles the Parquet
dependency tree (about 22 s locally), and a warm one runs the suite in about
1 s. In `quality-and-plan` the key is `tools/dont-say-go/go.mod`, because that
helper is its own module and the repository has no root `go.mod` for the
action's default to find. The helper has no external modules, so its key
changes only with its Go directive.

Not cached: `runs/`, `data/`, other gitignored runtime state, test results, and
the `.venv`. The uv cache is the shared layer.

## Runtime budget

Measured locally on 2026-11-21. The first CI run with empty caches (2026-11-27,
run `46027279335`) took 35 s for `quality-and-plan`, 35 s for `python`, and
1m 0s for `go`. A warm-cache CI rerun is still unmeasured.

| Job | Warm | Cold | Target |
|---|---|---|---|
| `quality-and-plan` | about 2 s of checks | tools only | under 60 s |
| `go` | 1.2 s | 21.7 s (empty build cache) | under 90 s |
| `python` | about 2 s (the Pyrefly pass added 2026-11-27) | install dominates; `[estimated]` 15-45 s | under 90 s |

A job that exceeds its target by 2x is a signal to split it or move the slow
part to a local run. Do not add coverage upload, a version matrix, or a service
container without a decision in this document.

## Required checks

Require `quality-and-plan`, `go`, and `python` in branch protection. A suite
that the plan skips reports `skipped`, which GitHub counts as successful, so a
documentation-only pull request is not blocked by a Go check that did not run.

There is no aggregator job. The three job names are the checks. If only the
quality job is required, a Go or Python failure would not block a merge, so
require all three.

## Local parity

```bash
uv run pytest -q
uv run pyrefly check
cd generator && go test -count=1 ./...
uv run rumdl check docs plans
uv run python -m tools.ci_cd.check_fanout
uv run python -m tools.ci_cd.check_test_ownership
uv run python tools/ci_cd/check_dont_say.py \
  --ratchet tools/ci_cd/dont_say_baseline.txt \
  --names-ratchet tools/ci_cd/dont_say_names_baseline.txt
uv run python -m tools.ci_cd.ci_plan --base origin/main --head HEAD
```

The pre-commit hooks cover the Markdown and Don't-say checks. The last command
shows the plan for a local branch without running the suites. CI is a second
opinion, not the first.

## Placement

This document lives at `docs/general-architecture/ci-cd.md`, matching the other
repositories. CI is cross-cutting: it applies to every feature and owns no
single feature's pipeline stage. The folder is the home for engineering
contracts of that shape; a release process or a local-environment document
would join it rather than sit at the top level.

## Decisions

### CI-D1 — One quality-and-plan job gates conditional suites

**Status:** accepted, 2026-11-21.

**Context.** Three path-filtered workflows would duplicate the path lists and
leave required checks pending when a workflow does not start. The owner's other
repositories use one always-on quality job that also decides what to run.

**Decision.** One `ci.yml`. `quality-and-plan` always runs and owns the fast
checks; `go` and `python` depend on it and use job-level `if:` conditions.

**Consequences.** One place computes the plan, and a red quality check stops the
suites instead of running alongside them. The quality job pays a checkout and a
tool install on every change, including a Go-only change; that is a few seconds
of checks plus setup, and it buys the single status and the plan.

### CI-D2 — The plan is a typed script that fails open

**Status:** accepted, 2026-11-21.

**Context.** `dorny/paths-filter` is declarative, but a path that matches no
filter silently selects no suite. A new top-level directory would then pass CI
without either suite running.

**Decision.** `tools/ci_cd/ci_plan.py` classifies paths with a typed `JobPlan`
and a `match` table. An unknown path, an empty diff, or an unreadable diff
returns the all-true plan.

**Consequences.** The classifier is unit-tested and the fail-open rule is
explicit. A new top-level path costs a full run until the table learns about it.
The mapping is code rather than YAML, so it is reviewed like code.

### CI-D3 — The Go job installs only the worker-bridge group

**Status:** accepted, 2026-11-21.

**Context.** The Go bridge test starts the Python worker. The worker imports
`orjson` and `pydantic`; the kernel extra adds CadQuery, OCP, and vtk (about
1.9 GB, 2.3 GB with the rest of the environment).

**Decision.** `pyproject.toml` declares a `worker-bridge` dependency group with
the worker's import surface. The Go job runs
`uv sync --frozen --only-group worker-bridge`.

**Consequences.** The Go job installs 8 MB instead of 2.3 GB. The group is a
second declaration of two dependencies; if the worker grows an import, the Go
job fails and the group is updated. That failure is the intended signal, not a
surprise.

### CI-D4 — CadQuery is an extra, not a base dependency

**Status:** accepted, 2026-11-21.

**Context.** `cadquery` was listed both in the base dependencies and in the
`cadquery` extra. Its dependency tree (vtk, casadi, OCP, scipy, matplotlib) is
about 1.9 GB, and only pipeline stage `02b` imports it.

**Decision.** Keep the kernel in the `cadquery` extra and remove it from the
base dependencies. The default install is the worker, the CLI, and the tests;
the full generator uses `uv sync --extra cadquery`.

**Consequences.** The CI environment drops from 2.3 GB to about 359 MB; the
default `dev` environment is about 644 MB. A pipeline stage that needs the
kernel must install the extra; pipeline stage `02b` does so in the `pipeline`
suite. The language-boundary doc already scopes the kernel to `02b`, so this
makes the package match the documented boundary.

### CI-D5 — No unit/integration split yet

**Status:** accepted, 2026-11-21.

**Context.** The testing strategy requires integration tests with the real
kernel. The current suites are contract tests and run in seconds.

**Decision.** Keep one suite per language until a split criterion in "One suite
per language" is met.

**Consequences.** The suite names stay simple. The split is a future decision
with explicit triggers, not a guess made now.

### CI-D6 — Pin the runner image

**Status:** accepted, 2026-11-21.

**Context.** `ubuntu-latest` moved between 24.04 and 26.04 during 2026, which
changed the installed toolchains between runs.

**Decision.** All jobs use `ubuntu-24.04`.

**Consequences.** A runner upgrade is a deliberate change with a visible diff.
Revisit when 26.04 is validated.

### CI-D7 — Pin `setup-uv` to an exact tag

**Status:** accepted, 2026-11-27.

**Context.** `astral-sh/setup-uv` publishes a floating major tag for v7 but not
for v10: `refs/tags/v10` does not exist. The first two CI runs failed at
"Set up job" with `Unable to resolve action astral-sh/setup-uv@v10`.

**Decision.** Pin `astral-sh/setup-uv@v10.4.0`, the latest release, in all
three jobs. A version bump is a visible diff, like the runner image.

**Consequences.** The workflow does not follow setup-uv major releases
automatically; each bump is a deliberate change. Action upgrades stay manual
until a dependency-update bot is added.

## Open questions

- **Q2.** Should the Go suite add `-race` now? The run orchestrator will be
  concurrent; the current code is not. (Current: no, add it when `internal/run`
  starts goroutines.)
- **Q4.** Should `README.md` and the other root Markdown files be linted?
  `rumdl`'s include is `docs/` and `plans/` only.
- **Q5.** Workflow lint is not wired.
  `uvx --from actionlint-py actionlint .github/workflows/ci.yml` passes today;
  add it to the quality job when the workflow grows.

## Resolved questions

- **Q1.** Should the scheduled full run be weekly, or is a full run on every
  push to `main` cheap enough? (Current: weekly.)
  **Resolved 2026-11-21:** no scheduled or manual full run. CI runs on pull
  requests and pushes to `main` only, and stays incremental; the owner runs the
  full suite locally when needed.
- **Q3.** Should Python lint be wired? (2026-11-27: yes, and it is.)
  **Resolved 2026-11-27:** the strict `pyrefly` check is a blocking pre-commit
  hook and runs in the `python` CI job, and both the hook and CI report zero
  findings. Mypy was removed in `STK-4`; the reference to it here was stale.
  `ruff check` and `ruff format` are clean inside the hook scope, which excludes
  `experiments/old/`; the findings that remain only appear when either tool is
  run from the repository root over that archive. Pyrefly excludes the same
  archive through `project-excludes`, so the archive is not statically checked
  either. What made the check landing possible:
  `known-first-party` names the worker package (Ruff otherwise infers a
  different root inside `.worktrees/` and rewrites its import block), and
  `search-path` names the script directories whose modules import their
  siblings by bare name.
