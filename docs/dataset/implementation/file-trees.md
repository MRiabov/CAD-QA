# Implementation file trees

**Status:** draft, 2026-11-23. Reconciled with the 2026-11-21 run contract, the
2026-11-21 architecture audit, and the dataset browser and review-ledger plan.
This document owns
where the replacement dataset generator's code, tests, fixtures, and
owner-facing tools live. Pipeline stage docs own what the code does;
[`python-and-golang.md`](python-and-golang.md) owns the language boundary;
[`../requirements/terminology.md`](../requirements/terminology.md) owns the
terms every code name spells out.

## Scope

This document covers the dataset generator, the evaluation material and grader
it ships, and the tools a person runs against its output. It does not cover the
external model-invocation harness, the training stack
([`../../train-and-eval/`](../../train-and-eval/)), or repository CI tools
([`../../general-architecture/ci-cd.md`](../../general-architecture/ci-cd.md)).
The evaluation contract is [`evaluation.md`](evaluation.md); the harness is
external by `DS-ADR-20`.

## Rules

1. **A folder exists only when the language needs one.** A Go package needs a
   folder; a Python module does not. A Python pipeline stage is one module until
   it needs a second file, then it becomes a folder with the same name.
2. **One folder per Go package, named after its pipeline stage doc stem.** A
   pipeline stage package sits under `internal/stages/`. A pipeline stage with
   several Go sub-steps gets a group folder named after its pipeline stage doc
   stem; the group keeps `internal/stages/` within the fanout limit.
3. **A shared package is a folder only when two pipeline stages import it.** It
   spells the whole glossary term: `deficit-fill`, not `fill`.
4. **A Python module for a pipeline stage keeps its pipeline stage number with
   an `s` prefix**, because a Python module name must be an identifier:
   `s01d_normalize_programs`.
5. The pre-rebuild generator and harness were removed from the working tree; see
   [Pre-rebuild trees removed from the working tree](#pre-rebuild-trees-removed-from-the-working-tree).
   New dataset-generator code does not resurrect their modules. That removal is
   not a decision to scrap the training and evaluation stack.
6. Artifacts are written under a run directory given on the command line.
   `data/` and `runs/` are gitignored; no artifact is committed.
7. **Cross-pipeline-stage typed models live in `internal/iocontracts/`**, a
   sibling of `internal/shared/`, not a subpackage of it. A pipeline stage
   package may import `iocontracts` and `shared`; it never imports another
   pipeline stage package to obtain a typed model. Control records that flow
   backwards (`ProgramReassignmentRequest`, `ProgramRequest`, `AcceptedMiss`)
   live there too. One exception is declared, and it is the only one: `03a`
   imports `03b` to call `DeriveSupportTable` and to name its `SupportFixture`
   (`03a/support_table.go`). The import obtains a function, not a typed model:
   the support-table derivation is one implementation whose rules live with the
   constructor that owns the search (`TG-4`), and `03a` writes the output of
   that same derivation. The dependency is one way, `03a`→`03b`. It is a rare
   exception, not a pattern: a further cross-pipeline-stage import needs its own
   recorded exception or an extracted shared package.
8. **A pipeline stage with sub-documents gets at least one Go file per
   sub-document**, named after the sub-document stem. A file that reaches the
   800-line warning splits by responsibility; the split files keep the
   sub-document prefix or a responsibility name. The doc-to-file map is a
   minimum, not a ceiling.
9. **A tracked directory has at most 10 immediate subdirectories.** The
   repository root has at most 15. An explicit exception names a path, a limit
   above 10 and at most 15, and a reason. Only subdirectories that contain a
   tracked file count; files do not. The check is
   `tools/ci_cd/check_fanout.py`.

There is no code `pipeline/` folder. `docs/dataset/implementation/pipeline/` is
the contract tree; Go pipeline stage packages sit under
`generator/internal/stages/`. A pipeline stage with several Go sub-steps gets a
group folder named after its pipeline stage doc stem
(`01-external-dataset-etl/`, `03-task-generation/`); a pipeline stage with one
Go sub-step is the package itself (`02c-build-cad-graph/`,
`04-render-prompt-and-choices/`, `05-validate-and-export-release/`). A
`generator/internal/pipeline/` folder is not part of this layout.

## File length

A file stays under 800 lines. A file over 800 lines is a warning: split it by
responsibility. A file over 1,200 lines fails the `file-length` pre-commit hook.
The hook scans `.go`, `.md`, `.py`, `.yaml`, and `.yml` files across the
repository and counts physical lines; caches, `data/`, `runs/`, `dist/`,
`_archive/`, `.agents/`, worktrees, and the gitignored local artifact
directories `research_notes/` and `reports/` are skipped. Run it directly with
`tools/ci_cd/file-length`.

`tools/ci_cd/check_file_length.py` holds the exemption list. An entry names a
path or glob and a written reason. An entry is for generated code, or for one
record document the owner confirmed individually because it cannot be split by
responsibility: an ordered plan, an ADR `decisions.md` log whose entry numbers
are citation keys, or the `glossary.md` term lookup. Each confirmed entry names
one file; there is no `plans/**` or `**/decisions.md` class rule. A narrative
document or a code module that grows past the ceiling is split, not exempted.

`internal/run/` is the orchestrator, not a pipeline stage package. It owns the
run lock, pipeline stage selection, the command-line interface, and the exit
codes, and it calls the shared cache, manifest, and writer. A pipeline stage
package never imports it. The orchestrator is already several concerns in one
command, so the package starts with the files below rather than one growing
`run.go`.

`internal/fixturecache/` serves tests, not a pipeline stage: only `_test.go`
files import it. It owns the entry layout, the content hash, the link-or-copy
restore, and the retention pass, and it imports `shared` for the link-or-copy
primitive. A pipeline stage does not import it.

## Directory fanout

A tracked directory has at most 10 immediate subdirectories. The repository
root has at most 15. An explicit exception names a path, a limit above 10 and
at most 15, and a reason; the exception list is in
`tools/ci_cd/check_fanout.py`. Files do not count: the fanout is the number of
immediate subdirectories that contain at least one tracked file.

The check is `tools/ci_cd/check_fanout.py`, wired into the `fanout`
pre-commit hook and the `quality-and-plan` CI job. The planned tree below
fits: `internal/` has five children, `internal/stages/` has five, and
`internal/stages/03-task-generation/` has six. The repository root currently
has 11 tracked children, within its 15 limit.

## Go module

Module path `github.com/MRiabov/CAD-QA/generator`. The module root is
`generator/`; the repository root is not a Go module. There is one binary, so
`main.go` sits at the module root rather than under `cmd/`. The Python worker
lives under `generator/python/`; `go test ./...` ignores it because it contains
no Go packages.

```text
generator/
  go.mod
  go.sum
  main.go                                  package main
  config/                                  generator inputs, read by path
    balance.yaml                           P0 policy, also the generic test default
    p0/balance.yaml                        P0 scope balance policy
    p1/balance.yaml                        P1 scope balance policy
    p1/scope-constants.yaml                P1 scope-constants record
    release-checks.yaml
    release-checks-dev.yaml
    release-checks-dev-skeleton.yaml
    scope-constants.yaml                   P0 scope-constants record
    tolerance.yaml
    prompts.yaml
  internal/
    iocontracts/                           package iocontracts
      program.go                           ProgramMetadata, SelectionPolicy, ProgramSelection, ProgramPool, NormalizedProgram, ExternalDatasetManifest
      extraction.go                        CadQuery AST and runtime result models, FailureTombstone
      graph.go                             CadGraph, GraphCompletenessReport, graph entity, relation, and measurement models
      task.go                              TaskQuotaPlan, QuotaTarget, ProgramCapabilityCensus, TaskDefinition, TargetLedger, control records
      release.go                           RenderConfig, PromptTemplateSet, ReleaseTable, ReleaseRow, ReleaseArtifacts, ReleaseManifest, CheckReport, FamilySplitRegistryRow
      support.go                           TaskReasoningStepSupportRow, SupportDimension, SupportReason, the in-scope vocabulary
      cross_cutting.go                     FailureRecord, RunManifest, StageCompletionMarker, TolerancePolicy, shared enums
      iocontracts_test.go
    evaluation/                            package evaluation
      models.go                            prompt-only, response, grade, and summary models
      prompt_only.go                       answer-free release projection and writer
      answer.go                            submission envelope and per-format parsing
      grade.go                             same_answer comparison, response reading, grade writer
      grade_test.go
      answer_test.go
      prompt_only_test.go
    fixturecache/                          package fixturecache
      cache.go                             content-addressed geometry-test cache
      prune.go                             age and size retention, last-use tracking
      lock_unix.go                         cross-process prune lock
      lock_other.go                        non-unix prune fallback
      cache_test.go
      prune_test.go
    run/                                   package run
      run.go                               orchestrator entry, pipeline stage selection, exit codes
      cli.go                               `run`, `status`, `list`, and `eval` flag parsing
      evaluation.go                        `eval prompt-only` and `eval grade` commands
      resume.go                            resume, force, part scan, stale-part removal
      controller.go                        03c loop and the fast and slow re-entry
      selection.go                         merged selection and latest plan readers
      status.go                            `status` command
      list.go                              `list` command
      lock.go                              run lock and allocation lock
      cache.go                             shared cache lookup and write
      run_test.go
      resume_test.go
      status_test.go
      list_test.go
      lock_test.go
      cache_test.go
    shared/                                package shared
      dataset_artifact.go                  typed Parquet tables and identity
      parquet_writer.go                    async immutable Parquet part writer
      run_manifest.go                      RunRequest, RunManifest, run_id
      run_state.go                         run lock, pipeline stage marker, part scan
      cache_index.go                       content-addressed shared cache
      failure_record.go                    failure record row and partition merge
      angle.go                             exact derived-angle rule shared by 02c, 03b, and 05
      distance.go                          exact derived-distance rule shared by 02c, 03b, and 05
      balance_policy.go                    balance.yaml loader
      check_policy.go                      release-checks.yaml loader
      tolerance_policy.go                  tolerance.yaml loader and validation
      prompt_templates.go                  prompts.yaml loader and validation for 04
      selection_policy.go                  selection policy file loader
      python_worker.go                     Python worker process bridge
      generate.go                          go:generate for the worker contract structs
      s01d_normalize_programs_contract.go  generated 01d request and result structs
      releasecheck/                      package releasecheck
        releasecheck.go                   bound conversion and the three infeasible
                                          tests 03a, 03d, and 05 share (TG-19)
        releasecheck_test.go
    stages/                                Go pipeline stage packages
      01-external-dataset-etl/
        01a-read-cadevolve-metadata/       package read_cadevolve_metadata
          read_cadevolve_metadata.go
          read_cadevolve_metadata_test.go
        01b-select-program-pool/           package select_program_pool
          select_program_pool.go
          select_program_pool_test.go
        01c-fetch-program-pool/            package fetch_program_pool
          fetch_program_pool.go
          fetch_program_pool_test.go
        01e-write-external-dataset-manifest/  package write_external_dataset_manifest
          write_external_dataset_manifest.go
          write_external_dataset_manifest_test.go
      02c-build-cad-graph/                 package build_cad_graph
        build_cad_graph.go                 entry point
        graph_construction.go              a-construction.md
        graph_persistence.go               graph-persistence.md
        graph_completeness.go              graph-completeness.md
        build_cad_graph_test.go
      03-task-generation/
        deficit-fill/                      package deficitfill
          deficit_fill.go                  shared rank and driver for 03b and 03d
          deficit_fill_test.go
        03a-allocate-task-quotas/          package allocate_task_quotas
          allocate_task_quotas.go          entry point, plan assembly, split assignment
          census.go                        program capability census
          shard_census.go                  one-part census decode
          support_table.go                 a-support-derivation.md
          quota_allocation.go              c-quota-allocation.md
          quotas.go                        largest-remainder quotas and bound arithmetic
          supply_check.go                  c-quota-allocation.md supply check
          residual.go                      d-replan.md residual plan
          target_ledger.go                 target-ledger read and update
          allocate_task_quotas_test.go
          high_step_test.go
          meaning_quota_test.go
          residual_test.go
          revision_test.go
          shard_census_test.go
          supply_check_test.go
          support_table_test.go
        03b-construct-task-definitions/    package construct_task_definitions
          construct_task_definitions.go    entry point
          construction.go                  a-construction.md target binding and search
          clues.go                         a-construction.md clue construction
          facts.go                         a-construction.md fact emission
          cover.go                         a-construction.md the depth-first cover
          validity.go                      a-construction.md validity gates
          geometry_requirement.go          a-construction.md the geometry_required flag
          shortcut_resistance.go           shortcut-resistance.md the P1 answer dependency chain
          answers.go                       b-answer-semantics.md answer step and format
          choices.go                       b-answer-semantics.md the choice pool
          meaning_allocation.go            b-answer-semantics.md spread over supported meanings
          identity.go                      c-definition-identity.md canonical order and hashes
          fill_scheduler.go                d-fill-scheduler.md selection and reservation
          effort_scheduler.go              d-fill-scheduler.md per-program effort water-fill
          probe_scheduler.go               d-fill-scheduler.md bounded maximum-step probe
          run_fill.go                      d-fill-scheduler.md round loop and plan-content idempotence
          requests.go                      d-fill-scheduler.md request and capability-cell records
          pass.go                          d-fill-scheduler.md one program's construction pass
          question_memo.go                 d-fill-scheduler.md question-keyed search memo
          target_ledger.go                 target-ledger read and update
          capability_profile.go            measured per-program profile table
          construction_costs.go            costs.json per-plan sample
          support.go                       the task reasoning step support-table derivation
          graph.go                         graph loading for construction
          shard_graph.go                   shard grouping
          census.go                        the per-program capability census
          dev_cache.go                     per-program dev cache entry
          construct_task_definitions_test.go
          fill_scheduler_test.go
          question_memo_test.go
          support_test.go
          support_witness_test.go
          target_ledger_test.go
          high_step_test.go
        03c-resolve-deficits/              package resolve_deficits
          resolve_deficits.go              controller entry and decisions
          classify.go                      allocation detail to deficit class
          resolve_deficits_test.go
        03d-select-release-tasks/          package select_release_tasks
          select_release_tasks.go          entry point, Input/Output, Select and Run
          selection.go                     candidate credit, the rank, the three passes
          targets.go                       plan rows, split and step limits
          repair.go                        the bounded one-for-one clue-row repair
          outcomes.go                      the 05 evaluator call and per-target outcomes
          identity.go                      one definition per prompt identity
          select_release_tasks_test.go
          release_check_parity_test.go     RB12 parity and its negative controls
      04-render-prompt-and-choices/        package render_prompt_and_choices
        render_prompt_and_choices.go       entry point, parts, release row
        render_template.go                 typed placeholder values and filling
        render_question.go                 question templates and values
        render_clue.go                     clue templates and values
        render_reference.go                reference noun phrases and determiners
        render_choice.go                   choice facts, descriptions, candidates
        selection.go                       renders only the 03d selected tasks
      05-validate-and-export-release/      package validate_and_export_release
        validate_and_export_release.go     entry point, staged release directory and `current`
        validate.go                        release table validation
        checks.go                          the release-check evaluator
        checks_balance.go                  share and balance rows
        checks_counts.go                   count floors and program counts
        bounds.go                          bound paths into balance.yaml
        capabilities.go                    the must-extract capability set
        support_table.go                   support-table read and verification
        absence.go                         absence ledger
        known_misses.go                    the owner's accepted misses
        registry.go                        family-to-split registry
        failures.go                        failure partition merge and reconciliation
        review_gate.go                     dataset release task review and geometry residual ledgers
        manifest.go                        release manifest and `release_id`
        validate_and_export_release_test.go
    end-to-end/                            package end_to_end
      end_to_end_test.go
  python/                                  Python worker package
    cadqa_dataset_generator/
      __init__.py
      contracts.py                         JSON worker protocol contracts
      schemas.py                           explicit Parquet schemas
      canonicalization.py                  numbers, JSON, hashes, and ordering
      worker.py                            worker entry point, one pipeline stage per process
      parquet_writer.py                    async immutable Parquet part writer
      s01d_normalize_programs.py           01d normalize programs
      s02a_extract_cadquery_ast/           02a extract CadQuery AST
        __init__.py                        entry point re-export
        extract.py                         parser, classifier, and AST derivation
        signatures.py                      closed allowlist and call signatures
        shard.py                           shard reader, part writer, failure part
      s02b_execute_cadquery.py             02b execute CadQuery
```

A pipeline stage package starts as one file inside its group under
`internal/stages/` and grows files in the same folder; a new folder means a new
package, not a new file. `shared/` is one package with one file per concern, not
one package per file. `iocontracts/` is one package because every pipeline stage
imports it; it is a sibling of `shared/` because a subpackage would make
`shared/` a group folder.

`deficit-fill/` is a separate package under
`internal/stages/03-task-generation/` because two pipeline stages import it:
`03b` and `03d` share the deficit-fill rank. The capability census and the
support-table derivation do not get a shared package. `03a` derives the census
it reads from `02c` shards (`census.go`, `shard_census.go`) and `03b` derives
the constructor's copy (`census.go`); the two stay local to their own pipeline
stage packages, pinned to the same projection by the support-table test
contract
([`pipeline/testing/00-support-tables.md`](pipeline/testing/00-support-tables.md)).
The support-table derivation lives in `03b` (`support.go`), and `03a` writes its
output (`support_table.go`) through the one declared cross-pipeline-stage import
in rule 7.

`releasecheck/` is a subpackage of `shared/` rather than a file in the `shared`
package, because `03d` and `05` both import it and `05` owns the outcome set it
feeds (TG-19). It is the one declared exception to the one-package rule above:
the alternative was a second arithmetic in `03d`.

The `03a`, `03b`, `02c`, and `05` doc folders mirror the Go package folders
under `internal/stages/`.
Each doc sub-document maps to at least one Go file, not necessarily a
same-named one: `a-support-derivation.md` is `support_table.go` in `03a` and
`support.go` in `03b`, `b-balance.md` is the shared `balance_policy.go` loader,
`c-quota-allocation.md` is `quota_allocation.go`, `d-replan.md` is
`residual.go`, `d-fill-scheduler.md` is `fill_scheduler.go` with
`effort_scheduler.go`, `probe_scheduler.go`, `run_fill.go`, and
`question_memo.go`, `graph-completeness.md` is `graph_completeness.go`, and
`release-checks.md` is `checks.go` with `checks_balance.go` and
`checks_counts.go`. The folder `README.md` is that pipeline stage's contract;
the package entry file (`allocate_task_quotas.go`,
`construct_task_definitions.go`, `build_cad_graph.go`,
`validate_and_export_release.go`) is the code entry point. `03` is Go-only, so
these folders have no Python counterpart.

`internal/run/` is the only orchestrator. A pipeline stage package does not own
the run lock, pipeline stage completion markers, or the shared cache. The run
directory layout and the part, flush, and resume rules are in
[`run-contract.md`](run-contract.md).

## Python worker

Package `generator/python/cadqa_dataset_generator/` under the Go module root,
imported with `pythonpath = ["generator/python"]` and listed in
`[tool.hatch.build.targets.wheel] packages`. It is a worker, not an
orchestrator: the Go entry point starts it as a child process and passes typed
Parquet paths and a small JSON request. Python owns `01d`, `02a`, and `02b`
only; it does not write a release artifact or load `prompts.yaml`.

```text
generator/python/cadqa_dataset_generator/
  __init__.py
  contracts.py                             JSON worker protocol contracts
  schemas.py                               explicit Parquet schemas shared by the worker stages
  canonicalization.py                      numbers, JSON, hashes, and ordering shared by the worker stages
  worker.py                                worker entry point, one pipeline stage per process
  parquet_writer.py                        async immutable Parquet part writer
  s01d_normalize_programs.py               01d normalize programs
  s02a_extract_cadquery_ast/               02a extract CadQuery AST
    __init__.py                            entry point re-export
    extract.py                             parser, classifier, and AST derivation
    signatures.py                          closed allowlist and call signatures
    shard.py                               shard reader, part writer, failure part
  s02b_execute_cadquery.py                 02b execute CadQuery
```

`contracts.py` holds only the JSON request and result documents from
[`python-and-golang.md`](python-and-golang.md#worker-contract-schema).
`schemas.py` holds the explicit Parquet schemas; `canonicalization.py` holds the
rules in
[`pipeline/extraction/canonicalization.md`](pipeline/extraction/canonicalization.md).
Both are shared modules, not pipeline stages, so they are not named `sNNx`.

Each pipeline stage is one module. When one needs a second file, it becomes a
folder with the same name and an `__init__.py` that re-exports its entry point:

```text
  s02a_extract_cadquery_ast/
    __init__.py
    extract.py
    signatures.py
    shard.py
```

The split above is illustrative, not required. The rule is the trigger, not the
file names.

## Tests

Go tests sit in their package folder, because Go requires it. Python tests sit
in the suite that owns them: the worker beside its package, the repo tooling
under root `tests/`:

```text
generator/python/tests/
  test_worker.py
  test_worker_contracts.py
  test_s01d_normalize_programs.py
  test_s02a_extract_cadquery_ast.py
  test_s02b_execute_cadquery.py
```

```text
tests/                    repo tooling only; no files directly here
  ci_cd/
    test_check_doc_mirror.py
    test_check_dont_say.py
    test_check_file_length.py
    test_check_fanout.py
    test_check_test_ownership.py
    test_ci_plan.py
  manual_verification/
    test_dataset_browser.py
```

Root `tests/` mirrors the tooling under `tools/`: one subdirectory per tooling
family, and no file directly in `tests/`. A test for a Go pipeline stage, a
Parquet table, an oracle, a golden record, a release artifact, or the
prompt-template contract is a Go test in the owning package. When the check
needs CadQuery or OCP, the Go test starts the Python worker or tool and asserts
on its output.

`tools/ci_cd/check-test-ownership` enforces the layout: a Python test outside
these roots, any file directly in `tests/`, or a Go test with no non-test `.go`
sibling fails the check.

`prompts.yaml` has one loader, the Go `04` loader; its test is
`generator/internal/shared/prompt_templates_test.go` (`missing` until `04`
lands). There is no Python prompt validator.
`test_models_declaration.py` implements
[`pipeline/testing/00-declaration-audit.md`](pipeline/testing/00-declaration-audit.md)
and is a docs quality gate, not a pipeline test.

The cross-cutting test contracts have one home each:

| Test contract | Test home |
|---|---|
| [`00-run-contract.md`](pipeline/testing/00-run-contract.md) | `generator/internal/run/*_test.go` |
| [`00-support-tables.md`](pipeline/testing/00-support-tables.md) | `generator/internal/stages/03-task-generation/03b-construct-task-definitions/support_witness_test.go` |
| [`00-declaration-audit.md`](pipeline/testing/00-declaration-audit.md) | `tests/test_models_declaration.py` |
| [`00-end-to-end.md`](pipeline/testing/00-end-to-end.md) | `generator/internal/end-to-end/end_to_end_test.go` |

A Go test function is the contract name in CamelCase:
`test_01a_metadata_happy_path_adversarial` becomes
`Test01aMetadataHappyPathAdversarial`.

## Contracts

The worker protocol contract is checked in as JSON Schema; the Go structs are
generated from it. Pipeline stage docs own the field meaning (`DS-ADR-13`).

```text
contracts/worker/v1/
  envelope.schema.json                 worker response envelope
  s01d_normalize_programs.schema.json  01d request and result
```

One schema file per typed pipeline stage. `02a` and `02b` add
`s02a_extract_cadquery_ast.schema.json` and
`s02b_execute_cadquery.schema.json` when their contracts land; a breaking wire
change creates `contracts/worker/v2/`. The generated Go structs stay in
`generator/internal/shared/` because they are JSON control documents, not
Parquet artifact models; `iocontracts/` holds the Parquet and in-memory models.

## Fixtures and config

| Path | Holds | Owner |
|---|---|---|
| `docs/dataset/implementation/pipeline/testing/fixtures/` | Coverage and rejection programs with `program_sha256`. | The test contract. |
| `docs/dataset/implementation/pipeline/testing/golden/` | Golden records. | The record format. |
| `docs/dataset/implementation/pipeline/testing/oracles/` | Oracles: pinned stage outputs, one directory per oracle kind. | The oracle format. |
| `docs/dataset/implementation/pipeline/testing/support-table.json` | Checked-in expected P0 support table, one row per dimension value and task reasoning step count. | [`task-step-support.md`](task-step-support.md) and [`testing/00-support-tables.md`](pipeline/testing/00-support-tables.md). |
| `docs/dataset/implementation/pipeline/testing/support-table-p1.json` | Checked-in expected P1 support table, derived under the P1 scope-only validity gates. | [`task-step-support.md`](task-step-support.md) and [`testing/00-support-tables.md`](pipeline/testing/00-support-tables.md). |
| `data/`, `runs/` | Run output: `runs/run<NNNN>/`, `runs/cache/`, and `runs/manual_verification/<tool>/`. Gitignored. | The run. |

Generator inputs (`balance.yaml`, `release-checks.yaml`,
`release-checks-dev.yaml`, `release-checks-dev-skeleton.yaml`,
`scope-constants.yaml`, `tolerance.yaml`, and `prompts.yaml`) live in
`generator/config/`; see the Go
module tree above. They are read by path and recorded by hash, not embedded in
the binary. The balance policy and the scope-constants record are per scope:
P0's files are the root `balance.yaml` and `scope-constants.yaml`, and P1's are
`p1/balance.yaml` and `p1/scope-constants.yaml`. Each is a per-scope
[`ImplementationScope`](scope-constants.md) record whose version and hash enter
`run_id`.

Fixtures stay in the docs tree because they are reviewed like code and the test
contract owns their path. A test reads them by path; it does not copy them.

The support table is a fixture and a run artifact, not a release artifact. The
checked-in expected table is reviewed; `03a` produces the scope-filtered table
from the constructor over the coverage fixture set, and `05` reads it and
records its schema version and hash in `manifest.json` without copying it into
the release.

## Tools and manual verification

Tools that are not pipeline stages are documented in
[`devtools/`](devtools/README.md). Their code is not part of the generator and
is not imported by it.

```text
tools/manual-verification/
  dataset_browser.py                       exists; local JSON API over one release table, one gold-oracle directory, or one review run
  task_release.py                          exists; release rows, the shared row type, and program execution
  task_oracles.py                          exists; loads gold records as browser rows
  task_scene.py                            exists; typed scene payload, clue colours, labels, and CadQuery tessellation
  task_geometry.py                         exists; entity fingerprints, centres, and the real-corner predicate
  task_bindings.py                         exists; task definitions, CAD graph entities, and clue-bound entity bindings
  task_review_queue.py                     exists; predicate and answer-type coverage and the review queue
  task_ledgers.py                          exists; typed read-only absence and geometry residual ledger views
  dataset-browser/                         exists; Vite+ frontend: task list, review queue, Other views, 3D stage, detail panel
  reproduce.py                             exists; the defaulted quickstart, dev-sample, eval, review, verify, and prepare-pool commands
  reproduce_pool.py                        exists; the pinned fixture and dev-sample pools and their HTTP range reader
  reproduce_review.py                      exists; the dataset browser launcher behind the review command
  configuration-manual.md                  exists; the human walkthrough of the reproduction CLI
  build_extraction_oracle.py               exists; derives a proposed extraction-graph oracle from a program
  cadquery_method_specs.py                 exists; the method table the oracle builder diffs against the allowlist
  extraction_oracle_schema.py              exists; the Pydantic schema for an oracle record
  task_oracle_schema.py                    exists; the task-construction oracle schema
  task_oracle_runner.py                    exists; runs a batch of gold queries in one process
  verify_task_oracles.py                   exists; checks, records, and accepts task-construction oracles
  run_report.py                            removed; the timing table moved to 02b and the yield report is yield_report.py
  residual_sample.py                       planned; draws the min(pool_size, 300) pool sample at bound_p = 0.01 and writes the dataset release geometry residual ledger
  yield_report.py                          planned; measures accepted definitions per program, per family, and per step on a 50-100-program draw
tools/contracts/
  export_worker_schemas.py                 exists; exports the worker JSON Schema from Pydantic
```

`dataset_browser.py`, `task_release.py`, `task_oracles.py`, `task_scene.py`, and
`dataset-browser/` exist; `build_extraction_oracle.py` exists and writes a
`proposed` oracle for a human to verify. `verify_task_oracles.py` checks every
task-construction oracle's gold query in one batch, records the environment and
the observed output, and records a human acceptance; the records are in
[`pipeline/testing/oracles/task-construction/`](pipeline/testing/oracles/task-construction/README.md).
`dataset_browser.py` is the one human review frontend: it orders the task review
queue by coverage gap, records the task review ledger, and shows the derived
absence and residual ledgers read-only. The per-program timing report is now a
`02b` run artifact, not a devtool (`scope-constants.md` §4). `yield_report.py`
is the construction yield report the
[manual-verification protocol](../../../plans/nov/21/manual-verification-protocol.md)
requires for the batch passes. `residual_sample.py` writes the dataset release
geometry residual ledger that `05` gates on; `05` derives the absence ledger
from its own inputs.

A tool that becomes load-bearing moves into the package and gets a test
contract. The dataset browser is the only human review tool; see
[`devtools/dataset-browser.md`](devtools/dataset-browser.md). The review ledgers
are dataset artifacts, defined in
[`requirements/release-dataset-contract.md`](../requirements/release-dataset-contract.md#dataset-release-review-ledgers).

## Artifacts awaiting an owner

These are named in the plan or a pipeline stage doc but have no artifact row or
code home yet. A file path is not assigned until the owner document decides the
artifact.

None. `family_split_registry` was the last entry; `DA-8` assigns it to `05` as
`family-split-registry.parquet` in the release directory
([`artifacts.md`](artifacts.md)).

`family_split_registry` is the durable
`cadevolve_program_family_id -> split` record. `03a` assigns splits by
deterministic greedy balancing over the current family set. A later cumulative
release adds families, and the same greedy pass can move an already released
family from `train` to `test`. The registry lets `03a` honour existing
assignments and assign only new families. It must exist before the first
release, or the first release becomes the migration.

## Naming map

| Pipeline stage doc | Go folder and package | Python module | Test |
|---|---|---|---|
| `01a-read-cadevolve-metadata` | `stages/01-external-dataset-etl/01a-read-cadevolve-metadata`, `read_cadevolve_metadata` | — | `01a_read_cadevolve_metadata_test.go` |
| `01b-select-program-pool` | `stages/01-external-dataset-etl/01b-select-program-pool`, `select_program_pool` | — | `01b_select_program_pool_test.go` |
| `01c-fetch-program-pool` | `stages/01-external-dataset-etl/01c-fetch-program-pool`, `fetch_program_pool` | — | `01c_fetch_program_pool_test.go` |
| `01d-normalize-programs` | — | `s01d_normalize_programs.py` | `test_s01d_normalize_programs.py` |
| `01e-write-external-dataset-manifest` | `stages/01-external-dataset-etl/01e-write-external-dataset-manifest`, `write_external_dataset_manifest` | — | `01e_write_external_dataset_manifest_test.go` |
| `02a-extract-cadquery-ast` | — | `s02a_extract_cadquery_ast.py` | `test_s02a_extract_cadquery_ast.py` |
| `02b-execute-cadquery` | — | `s02b_execute_cadquery.py` | `test_s02b_execute_cadquery.py` |
| `02c-build-cad-graph` | `stages/02c-build-cad-graph`, `build_cad_graph` | — | `02c_build_cad_graph_test.go` |
| `03a-allocate-task-quotas` | `stages/03-task-generation/03a-allocate-task-quotas`, `allocate_task_quotas` | — | `03a_allocate_task_quotas_test.go` |
| `03b-construct-task-definitions` | `stages/03-task-generation/03b-construct-task-definitions`, `construct_task_definitions` | — | `03b_construct_task_definitions_test.go` |
| `03c-resolve-deficits` | `stages/03-task-generation/03c-resolve-deficits`, `resolve_deficits` | — | `03c_resolve_deficits_test.go` |
| `03d-select-release-tasks` | `stages/03-task-generation/03d-select-release-tasks`, `select_release_tasks` | — | `03d_select_release_tasks_test.go` |
| `04-render-prompt-and-choices` | `stages/04-render-prompt-and-choices`, `render_prompt_and_choices` | — | `04_render_prompt_and_choices_test.go` |
| `05-validate-and-export-release` | `stages/05-validate-and-export-release`, `validate_and_export_release` | — | `05_validate_and_export_release_test.go` |

The run contract is cross-cutting; its Go package is `internal/run`, and its
test contract is
[`pipeline/testing/00-run-contract.md`](pipeline/testing/00-run-contract.md).
`internal/iocontracts/` and `internal/shared/` are not pipeline stages, so they
have no row in this table.

## Bootstrap order

The work-item order is owned by
[`plans/nov/21/dataset-implementation-plan.md`](../../../plans/nov/21/dataset-implementation-plan.md).
This section is the file and package bootstrap order within those work items.

1. `go.mod`, `main.go`, `internal/run/`, `internal/shared/`, and
   `internal/iocontracts/`, including `run_manifest.go`, `run_state.go`,
   `cache_index.go`, `parquet_writer.go`, `tolerance_policy.go`,
   `prompt_templates.go`, and `selection_policy.go`.
2. `stages/01-external-dataset-etl/` with `01a`, `01b`, `01c`, `01e`;
   `s01d_normalize_programs.py` is the Python sub-step.
3. `s02a_extract_cadquery_ast.py`, `s02b_execute_cadquery.py`,
   `stages/02c-build-cad-graph/` with `graph_construction.go`,
   `graph_persistence.go`, and `graph_completeness.go`.
4. `03b` with `support.go` (the support-table derivation) and `03a` with
   `support_table.go`, because `03a` derives and writes the support table and
   `05` reads it.
5. `03a`, `03c`, `03d`, `04`, `05`, `end-to-end`, all under `internal/stages/`
   except `end-to-end`.
6. `dataset_browser.py`, `yield_report.py`, `residual_sample.py`, and the
   geometry residual ledger it writes, as the owner verification points need
   them. `05` writes the derived absence ledger.
7. `internal/evaluation/` and the `generator eval` commands, because the
   prompt-only view and grader are the P0 evaluation deliverable and read only
   the exported release table.

## Pre-rebuild trees removed from the working tree

`dataset/` was the pre-rebuild generator, and `train_and_eval/` was its training
and evaluation stack. Both were removed from the working tree on 2026-11-21. The
tag `before-deleting-the-old-generator-and-harness` preserves them in history.

They were removed rather than migrated at that time for two reasons:

- their release validator rejected rows their own materializer produced, so the
  tests encoded a contract that no longer held;
- the release contract in
  [`../requirements/release-dataset-contract.md`](../requirements/release-dataset-contract.md)
  removed the two-file row views that the evaluation stack was built on, and the
  prompt no longer has a tool-call round trip.

The removal is not a decision to scrap the training and evaluation stack. It
records the working state on that date; whether the stack is rewritten,
replaced, or retired, and when, is the owner's later decision as a developer.
The evaluation contract stays with
[`../../train-and-eval/evaluation/`](../../train-and-eval/evaluation/README.md),
not with this tree.

The tests and tools that only served them were deleted with them:
`tests/test_graph_first_pipeline.py`, `tests/test_operation_extraction.py`,
`tests/test_void_region_policy.py`,
`tools/analyze_release_gate_feasibility.py`,
`tools/verify_cadevolve_parquet_parity.py`, `tools/dataset_explorer.py`, and
`tools/bench_graph_columnar.py`.

`docs/train-and-eval/` is kept as design input for the owner's later rewrite or
replacement of the training and evaluation stack. It describes the stack as it
was before the removal and does not describe code that exists; it is not a
record of a scrapped design.

New generator code never imports the deleted modules, because they no longer
exist; a change that needs a helper from them reimplements it against the
current contract instead.

## Not here

- External model-invocation harness and evaluation prompts: `DS-ADR-20` leaves
  them outside the repository. The shipped prompt-only view and grader are
  [`evaluation.md`](evaluation.md).
- Training code: [`../../train-and-eval/`](../../train-and-eval/).
- Repository CI and pre-commit tools:
  [`../../general-architecture/ci-cd.md`](../../general-architecture/ci-cd.md).
- Pipeline stage behaviour: [`pipeline/`](pipeline/00-end-to-end.md).
- Release columns and consumer rules:
  [`../requirements/release-dataset-contract.md`](../requirements/release-dataset-contract.md).
