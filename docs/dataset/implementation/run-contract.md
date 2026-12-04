# Run contract

**Status:** draft, 2026-11-21. This document owns the run-level execution
contract: the run manifest, the run directory, incremental Parquet persistence,
completion markers, cache lookup, resume, the command-line interface, and exit
codes.

**Parent:** [`artifacts.md`](artifacts.md) owns artifact ownership, identity,
and format. [`pipeline/io-contracts.md`](pipeline/io-contracts.md) owns typed
pipeline stage I/O. This document owns how a run executes those artifacts.

**Related:**
[`pipeline/extraction/graph-persistence.md`](pipeline/extraction/graph-persistence.md)
owns the `TolerancePolicy` shape; this document stores it in the run manifest.
[`failure-record.md`](failure-record.md) owns the failure row; this document
owns how the failure partition is written and resumed.

## 1. Principle: a run is incremental

A **run** is one durable execution of the dataset generator for one input
identity. A run directory is not a scratch directory that is deleted at the end;
it is the resumable state of the run (`DS-ADR-06`).

- A **unit** is the smallest deterministic piece of work a pipeline stage
  produces. The unit is a CadQuery program for most pipeline stages and a task
  for `03b` construct task definitions and `04` render prompt and choices. Each
  pipeline stage doc names its unit.
- A **pass** is the scheduling group the orchestrator runs together. For a
  sharded pipeline stage (`01d`, `02a`–`02c`, `03b`, `04`) the pass is one
  shard. For the non-sharded stages the pass is a pipeline stage's natural
  batch: one metadata read for `01a`, one selection call for `01b`, one fetch
  batch for `01c`, one manifest for `01e`, one plan revision for `03a`, one
  control decision for `03c`, and one release for `05`. A pass processes its
  units one at a time in stable unit-key order; the unit stays the resume
  granularity.
- A **shard** is the deterministic set of units that share one Parquet part. A
  unit belongs to `sha256(pass_key) mod journal_shard_count`, so shard
  membership depends on the key and the run-level shard count, never on
  wall-clock time or on which units happen to finish together. The pass key is
  `raw_program_sha256` for `01d` and `program_sha256` for every other stage, so
  all tasks of one program land in one shard. The default `journal_shard_count`
  is 16, and a shard with no units is not written.
- A completed unit is not recomputed unless it is forced. A partially completed
  pipeline stage resumes from the units already committed.
- The durable state of a unit is its row in a **Parquet part**: the shard's
  rows, written to an immutable file. The part is the completion marker for the
  units whose rows it holds. There is no per-unit JSON checkpoint.
- A pipeline stage whose unit is as long as the flush interval uses one unit per
  part. `02b` execute CadQuery is that pipeline stage: a unit is 60 seconds and
  the default flush interval is 30 seconds.
- Unit independence: one unit's failure never fails its shard or the other units
  in it. The writer commits the units that succeeded and the failure partition
  records the rest.
- Bulk state is Parquet. JSON is limited to the run manifest, pipeline stage
  completion markers, the target ledger, and other small or rare control
  documents. `DS-ADR-04` measured the CAD graph as 163 MB in Parquet and 6.7 GB
  as JSON text, a 41x size ratio, and a 57x read-time difference on a
  100-program shard. That measurement is why per-unit state is Parquet and why
  JSON is not used for progress.
- A run is deterministic: the same inputs, versions, and `journal_shard_count`
  produce byte-identical parts and the same `run_id`. A flush may write an
  incomplete shard; the complete shard replaces it, so the final part set is
  deterministic. The complete part is written in a pipeline stage's stable sort
  order (§4.1); an intermediate flush may be in completion order. A forced
  recompute that produces different bytes is a defect, not a new result.

The reason is cost. With 1,500 active programs, 60 seconds per execution, and
about 20,000 relations per program, an interrupted run without a resume rule
recomputes hours of work. Pipeline stage docs already promise retries and
cache hits; this document is the contract that makes those promises true.

## 2. Run identity and the run manifest

`run.json` is the run manifest. The orchestrator writes it once, before the
first pipeline stage, and never edits it. A changed declared input, component
version, or policy hash is a new run directory, not an edit.

`run_id` is `cadqarun:<sha256>` over the canonical JSON of the declared
identity fields: everything in the table except `run_id`, `run_number`, and
`execution_environment`. Canonical JSON is the serialization in `03b`
construct task definitions: sorted keys, no spaces, UTF-8, SHA-256 lowercase
hexadecimal. The execution environment is recorded for audit and enters the
`02b` unit identity, not `run_id`; a resume on a different machine reuses the
run directory and recomputes only the `02b` units whose environment changed.

| Field | Format | Meaning |
|---|---|---|
| `run_id` | string `cadqarun:<sha256>` | Identity of the run. |
| `run_number` | integer | Local sequence number from the directory name. Not part of `run_id`. |
| `schema_version` | integer | Run manifest schema. |
| `generator_version` | string | Declared generator version. Not derived from git. |
| `implementation_scope` | enum `p0`, `p1`, `p2` | Dataset implementation scope. |
| `run_mode` | enum `release`, `dev_sample` | The run mode. A dev sample carries its own thresholds and is never exported as a release. |
| `dev_sample` | struct, nullable | `task_target` (500), `program_count` (100, or the whole pool below 100; at least 50), `candidate_oversampling` (1), and `cad_model_max_share` (0.05). Null for a release. |
| `max_task_reasoning_step_count` | integer | The highest task reasoning step count in the plan's positive share set (the `task_reasoning_step_share` keys at or below the policy's `max_task_reasoning_step_count`). It follows the policy, not a scope constant; `03b` uses it as the upper bound beside the program census. |
| `external_dataset` | struct | `uri`, `revision`, `schema_version` of the CADEvolve Parquet cache. |
| `selection` | struct | `SelectionPolicy` values, including `seed`, and `policy_sha256`. |
| `plan_seed` | integer | Deterministic seed for `03a` allocate task quotas. |
| `release_seed` | integer | `RenderConfig.release_seed` for `04` render prompt and choices. |
| `journal_shard_count` | integer | Number of journal shards. A unit belongs to `sha256(pass_key) mod journal_shard_count`. Part of `run_id`; changing it is a new run. |
| `external_benchmark` | struct, nullable | `uri`, `id`, `revision`, `split`, and `program_set_sha256`. P1 only: required when `--scope p1` and `05` validate and export release runs the transfer overlap check. Null at P0. `program_set_sha256` is the SHA-256 of the file bytes. The artifact contract is in `05` validate and export release. |
| `support_fixtures` | struct | `fixture_set_sha256` over the sorted `program_sha256` values of the coverage fixture set, `pipeline/testing/fixtures/coverage-fixtures.json`, and `count`. The task reasoning step support table is a function of this set, so the set enters `run_id`. The end-to-end fixture pool and the rejection set are not fixtures of the support table and do not enter it. |
| `component_versions` | struct | `metadata_reader`, `selection`, `fetcher`, `normalization`, `external_dataset_manifest_schema`, `external_benchmark_program_set_schema`, `ast_extractor`, `runtime_extractor`, `canonicalization`, `graph_builder`, `planner`, `constructor`, `support_derivation`, `deficit_controller`, `renderer`, `exporter`, `graph_schema`, `task_definition_schema`, `release_schema`, `cadquery`, `ocp`, `python`, and `go`. |
| `execution_environment` | struct | The `02b` execute CadQuery environment record: `os_arch` (for example `linux/amd64`), `timeout_seconds`, `memory_limit_bytes`, `worker_preload` (boolean), and `worker_request_limit`. It never contains a hostname, PID, container ID, kernel version, CPU model, or timestamp. Recorded for audit; enters the `02b` unit identity, not `run_id`. |
| `tolerance_policy` | `TolerancePolicy` | The six entries defined in `graph-persistence.md`. |
| `tolerance_policy_version` | integer | Policy version. |
| `tolerance_policy_sha256` | string | Hash of the canonical `TolerancePolicy` object. |
| `policy_files` | struct | `balance`, `checks`, `scope_constants`, and `prompts`, each `{version, sha256}`, and `tolerance`, `{sha256}`. The hash is the file hash; the version is the file's declared version. The tolerance policy version is the top-level `tolerance_policy_version`. |

`execution_environment` names an environment *class*, not a machine. Two hosts
with the same `os_arch`, Python, CadQuery, and OCP versions, limits, and preload
setting produce the same record, so a resume on another host reuses every `02b`
unit. A host-specific value in the record would invalidate all executions on a
move; it is a contract violation, not a tuning choice.

`policy_files.scope_constants` names the
[`scope-constants.yaml`](scope-constants.md) record. The file's
`implementation_scope` must equal the manifest's, and every reader takes its
limit from that file rather than a code default. The record's version and hash
are part of `run_id`; a changed limit is a new run directory.

`02b-execute-cadquery/timings.parquet` is the per-program execution timing
report. It is a measurement report, not a unit result: it is excluded from the
runtime extraction hash, the `02b` unit identity, and the byte-identical rerun
rule, and it is rewritten atomically per pass. Its schema is
[`scope-constants.md` §4](scope-constants.md#4-per-program-execution-timing-table).

`run.json` is the only JSON document the orchestrator writes before the first
pipeline stage. It is small and rare, which is the exception that keeps JSON
here. The external dataset manifest, the release `manifest.json`, the deficit
ledger, and pipeline stage completion markers are separate small control
documents; the release manifest is owned by `05` validate and export release and
the [release contract](../requirements/release-dataset-contract.md), and it is
not the run manifest.

On resume, the orchestrator recomputes `run_id` from the declared inputs and
compares it with the stored value. A mismatch exits 1 and names the first field
that differs. The orchestrator does not repair a manifest in place.

## 3. Run directory

New runs live under the runs root, `--runs-root` (default `runs/`), as
`<runs_root>/run<NNNN>/`, zero-padded to four digits: `run0001`, `run0002`, and
so on. The number is the run order, not the identity. `run.json` records it as
`run_number`; `run_id` does not depend on it.

Allocation scans the runs root for `run[0-9]{4}` directories, takes the highest
number, and creates the next with an exclusive `mkdir`; a race retries the next
number. A matching-name directory without `run.json` is occupied and reported
as invalid; it is never reused. A run past `run9999` exits 1 and names the runs
root.

Allocation is serialized by `<runs_root>/.allocation.lock`, held only for the
match scan, the `mkdir`, and the `run.json` write. A stale lock from a dead PID
is removed; a live lock exits 1 and the caller retries. The per-run `lock` in
section 10 is separate.

`generator run` without `--run-dir` computes `run_id` from the declared inputs
and reuses the lowest `run_number` with the same `run_id`; it allocates a new
directory only when no match exists. `--new-run` skips the match and allocates
a new directory. `--run-dir` resumes an existing directory; its basename must
match `run[0-9]{4}` and its `run.json` must match the current `run_id`.

A pre-existing `run25` must be renamed to `run0025` before the first run; the
CLI does not recognize the two-digit name.

`<run_dir>` below is `<runs_root>/run<NNNN>/`; `<runs_root>/cache/` sits beside
the run directories.

```text
<run_dir>/
  run.json
  lock
  01a-read-cadevolve-metadata/
    parts/program-metadata.parquet
    stage.json
  01b-select-program-pool/
    parts/program-selection-<delta_id>.parquet
    stage.json
  01c-fetch-program-pool/
    parts/part-<sequence>-<sha256>.parquet
    stage.json
  01d-normalize-programs/
    parts/shard-<nn>-<sha256>.parquet
    stage.json
  01e-write-external-dataset-manifest/
    external-dataset-manifest.json
    stage.json
  02a-extract-cadquery-ast/
    parts/shard-<nn>-<sha256>/
      ast_program.parquet
      failures.parquet
    stage.json
  02b-execute-cadquery/
    parts/<program_sha256>/
      runtime_*.parquet
    failures/<program_sha256>.parquet
    timings.parquet
    stage.json
  02c-build-cad-graph/
    parts/shard-<nn>-<sha256>/
      nodes.parquet
      relations.parquet
      measurements.parquet
      completeness.parquet
      failures.parquet
    stage.json
  03a-allocate-task-quotas/
    parts/task-quota-plan-<plan_version>.parquet
    support/support.parquet
    stage.json
  03b-construct-task-definitions/
    parts/shard-<nn>-<sequence>-<sha256>.parquet
    failures/shard-<nn>-<sequence>-<sha256>.parquet
    deficit-ledger.json
    stage.json
  04-render-prompt-and-choices/
    parts/shard-<nn>-<sequence>-<sha256>.parquet
    stage.json
  05-validate-and-export-release/
    absence-ledger.parquet
    failures/part-<sequence>-<sha256>.parquet
    release/<release_id>/
      release.parquet
      failures.parquet
      manifest.json
      dataset-card.md
    current -> release/<release_id>
    stage.json
```

Each directory is named after its pipeline stage doc stem. `parts/` holds the
durable Parquet parts; `failures/` holds the Parquet failure parts of a
rejecting pipeline stage. A sharded stage whose cache entry is the shard part
directory (`02a`, `02c`) writes its failure rows as `failures.parquet` inside
that part, so a cache hit or a forced replay carries the rejections with the
success rows. A part file name is for humans; the Parquet metadata is
authoritative.

`03c` resolve deficits is a controller, not a data writer. It has no directory
and no data artifact; it appends its decisions to `03b`'s target ledger. It
re-enters `01b`, `01c`, `01d`, `02a`, `02b`, `02c`, `03a`, or `03b` under the
same resume rules. A supplemental selection, a fetch delta, or a new plan
revision is a new part with its own identity; the previous parts remain valid
for the units they cover.

## 4. Incremental Parquet persistence

A pipeline stage writes its output as a sequence of immutable Parquet parts.
A part is a complete table fragment with that pipeline stage schema and the
rows of one or more units. A pipeline stage's logical table is the union of
its parts; readers apply that pipeline stage's stable sort order after reading
the union.

The external dataset manifest, the task reasoning step support table, and the
release directory are control and release artifacts rather than Parquet parts.
They follow the same temp-then-rename rule, and the completion marker names them
in `outputs`.

### 4.1 Write rule

A part is written to `<target>.tmp-<uuid>` in the target directory, fsynced,
renamed to `<target>`, and the parent directory is fsynced. A visible part is
complete. A `.tmp-` file is never read; startup removes it. For a multi-file
part, such as the three CAD graph tables or the release directory, write the
files under `<target>.tmp-<uuid>/` and rename the directory.

A part's Parquet key-value metadata carries:

| Key | Meaning |
|---|---|
| `cadqa.pipeline_stage` | Pipeline stage doc stem. |
| `cadqa.shard` | Shard number and count, for example `07-of-16`; absent for a one-unit part. |
| `cadqa.unit_key` | Unit key when the part holds one unit (`02b`); absent for a sharded part. |
| `cadqa.artifact_identity_sha256` | The part's identity. A one-unit part (`02b`) records the unit identity; a rewritten shard records the writing pipeline stage's identity; an append-only `03b` or `04` part records the hash of the sorted `(unit_key, content identity)` pairs it holds. |
| `cadqa.schema_version` | Schema version of the part. |
| `cadqa.generator_version` | Declared generator version. |
| `cadqa.complete` | `true` when the part holds every row it was written for; `false` for an intermediate flush. For a rewritten shard that means every unit of the shard; for an append-only `03b` or `04` part it means every row of that revision segment. |

A shard is a container, not a transaction (`DS-ADR-09`). Its rows carry the unit
key (`program_sha256` or `task_id`) and the unit's content identity, so a reader
recovers units without a side index. A rewritten shard is replaced on recompute:
write the new part, commit it, then remove the superseded part after the
completion marker names the new part set. A crash between the new part and the
removal leaves a stale part that the next run ignores by identity and removes.

A sequenced part name ends in the writing revision's stage identity, so a part
from an earlier revision is identifiable from its name; the metadata hash
identifies its rows.

A shard may be flushed before every unit in it is done. The rows present are
committed and complete for their units; `cadqa.complete` is `false` until the
last row the part was written for is present. A later revision of `03b` or `04`
appends a new part with a sequence suffix instead of rewriting an earlier part,
because accepted rows are immutable and a replan must not rewrite them
([`DS-ADR-07`](decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list)).
Resume unions the parts and deduplicates by unit key. The highest revision
sequence wins: when the same unit key appears with a different content identity,
the later revision supersedes the earlier row for every reader. Two different
content identities for one unit key in the same revision are a defect. A shard
is complete when every unit of it is present in the union of its parts, not in
any single part.

The complete part is written in a pipeline stage's stable sort order. An
intermediate flush may be in completion order, because the complete part
replaces it. For an append-only `03b` or `04` part, the sort order applies
within the revision segment; a reader sorts the union of the segments.

### 4.2 Flush rule

A pipeline stage flushes after each unit only when the unit is as long as the
flush interval and the unit is its own part; `02b` execute CadQuery is that
pipeline stage. Every other pipeline stage flushes at most every
`--flush-interval` or every `--flush-rows` rows, whichever comes first. A
sharded pipeline stage rewrites its shard part at that cadence; it never
rewrites a shard per unit. The default `--flush-interval` is 30 seconds and the
default `--flush-rows` is 10,000. A pipeline stage that holds rows for minutes
is a contract violation, not a performance tuning choice.

| Pipeline stage | Unit | Durable part | Flush trigger | Resume key |
|---|---|---|---|---|
| `01a` read CADEvolve metadata | cache read | `parts/program-metadata.parquet` | single write | Pipeline stage completion marker |
| `01b` select program pool | selection call | `parts/program-selection-<delta_id>.parquet`, where the initial selection that carries no supplemental delta uses `initial` | single write per selection call | `delta_id` |
| `01c` fetch program pool | fetch batch | `parts/part-<sequence>-<sha256>.parquet` | per batch, at most 30 seconds | `program_id` rows |
| `01d` normalize programs | program | `parts/shard-<nn>-<sha256>.parquet`, many programs per file with a `raw_program_sha256` column | per shard, at most 30 seconds | `raw_program_sha256` rows |
| `01e` write external dataset manifest | manifest | `external-dataset-manifest.json` | single write | Pipeline stage completion marker |
| `02a` extract CadQuery AST | program | `parts/shard-<nn>-<sha256>/`, the AST table and the shard's `failures.parquet` | per shard, at most 30 seconds | `program_sha256` rows |
| `02b` execute CadQuery | program | `parts/<program_sha256>/`, the runtime tables | per program | `program_sha256` |
| `02c` build CAD graph | program | `parts/shard-<nn>-<sha256>/`, the graph tables and the shard's `failures.parquet` | per shard, at most 30 seconds | `program_id` rows |
| `03a` allocate task quotas | plan revision | `parts/task-quota-plan-<plan_version>.parquet` | single write per revision | `plan_version` |
| `03b` construct task definitions | program pass | `parts/shard-<nn>-<sequence>-<sha256>.parquet` and `failures/shard-<nn>-<sequence>-<sha256>.parquet`, many task rows per file | per shard, at most 30 seconds | `task_id` rows |
| `03c` resolve deficits | control decision | no data artifact; `03b`'s target ledger | per decision | Plan version and accepted counts |
| `03d` select release tasks | release selection | `release-selection.json` | single write per selection | Selection hash |
| `04` render prompt and choices | task | `parts/shard-<nn>-<sequence>-<sha256>.parquet`, many task rows per file | per shard, at most 30 seconds | `task_id` rows |
| `05` validate and export release | release | `release/<release_id>/` | single writer, staged directory | `release_id` |

`03a` initializes `03b-construct-task-definitions/target-ledger.json`; `03b`
updates its counts and stop details, and `03c` rewrites its decisions. It is the
one live count document, keyed by `(split, task reasoning step count, quota
dimension, value)`, and a deficit is `target - accepted`.

`03b` also writes `capability-profiles.parquet` beside its parts: one row per
program and cell, merged by `(program_sha256, graph_identity_sha256,
constructor_version, target_category, answer_meaning)`. A reused program keeps
its earlier row; a recomputed program replaces only the cells it measured. It is
a measurement table, not a definition part: the fill scheduler reads it, and
`03d` reads the resulting target ledger.

`01d`, `02a`, `02c`, `03b`, and `04` write shard parts (`DS-ADR-08`). `01d`,
`02a`, and `02c` rewrite the shard; `03b` and `04` append a part per revision
([`DS-ADR-07`](decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list)).
`02b` writes one part per program because one execution is as long as the flush
interval; a shard would lose a whole execution on a crash. A crash in a sharded
stage loses at most the rows not yet flushed, which the flush interval already
bounds. `01c` and `05` keep their batch and release layouts.

A rejecting pipeline stage writes its failure rows with the same flush rule. A
sharded pipeline stage writes them as `failures.parquet` inside the shard part
directory when that directory is also its cache entry (`02a`, `02c`); every
other rejecting pipeline stage writes them to `failures/`. A failure row is a
completed unit: resume does not retry it. The failure partition is owned by
[`failure-record.md`](failure-record.md).

### 4.3 Async writer

Each pipeline stage has one writer for its output directory. Compute workers put
completed units on a bounded queue; the writer owns the temp file, the fsync,
the rename, and the directory fsync. The queue is bounded at twice the pass
count. A producer waits only when the queue is full; that is the backpressure
rule, and it is the only place persistence blocks computation. Because a shard
has one pass owner (§4.5), the writer does not coordinate two producers for one
shard.

The writer commits at a pipeline stage's flush trigger (§4.2), not on every
unit. A one-unit-per-part pipeline stage (`02b`) commits at the unit boundary
because the unit is the part. It does not hold a transaction across units. On
`SIGINT`, the orchestrator stops scheduling new passes, lets each in-flight unit
finish up to the flush interval (30 seconds), or the unit's execution timeout
for `02b`, then kills any remaining child or worker (`DS-ADR-12`). It closes the
queue, drains it, commits the last parts, writes the completion marker of a
pipeline stage only when every unit is done, releases the run lock, and exits
130. A second `SIGINT` cancels the wait and exits 130 after committing what is
already queued. A crash loses only the units still in the queue or in flight;
the committed parts are valid.

The Go writer is a goroutine in `internal/shared/parquet_writer.go`. The Python
writer is a thread in
`generator/python/cadqa_dataset_generator/parquet_writer.py`. Both use the same
rule; the language boundary does not change it.

### 4.4 Unit independence

A shard is a container, not a transaction. One unit's failure never fails its
shard or the other units in it.

- A rejected unit writes a failure row and no success row. The writer continues
  with the remaining units and commits the shard.
- A unit that raises an exception or panics is recovered at the unit boundary
  and recorded as an `internal` failure. It does not unwind the shard.
- A unit that crashes a worker becomes a failure tombstone for that unit; the
  worker is replaced and the shard continues.
- A shard with no successful rows is not written. Its failure rows are the
  completion marker for its units.
- Resume reads success and failure parts together, so a failed unit is not
  retried and a successful unit is not recomputed because a sibling failed.
- A process-level failure, such as an OOM kill or `SIGKILL`, loses only the
  unflushed rows of the in-flight shards. Committed parts are valid and resume
  continues; it is not a unit failure and it does not fail the run.
- A corrupt shard is the only failure that spans units. It is an integrity error
  with a `--force` recovery, and its blast radius is that shard.

Unit independence is about a unit's data and execution. A defect in a
pipeline stage — an invalid template, a missing component, a writer that cannot
commit — is not a unit failure and stops that pipeline stage, because continuing
would write an incomplete artifact under a valid identity.

### 4.5 Concurrency

The orchestrator runs at most `--jobs` logic passes at a time. `--jobs` defaults
to the host's logical CPU count. A sharded pipeline stage is also capped by
`journal_shard_count`, because one pass owns one shard. The bound is per
pipeline stage, not one global worker count (`DS-ADR-10`). `02b` execute
CadQuery has its own child bound, `--cadquery-jobs`, which defaults to `--jobs`
when omitted: one CadQuery child already saturates a core with OCP work, so
raising the logic bound must not multiply execution children. `02b` also adds a
memory cap: the number of active children is at most
`floor(available_memory / (memory_limit_bytes + worker_resident_bytes))`, where
`worker_resident_bytes` is measured once at startup by loading one preloaded
worker. That value is a scheduling input; it never enters
`execution_environment` or a unit identity. The orchestrator returns the
previous pipeline stage's reserved heap before it reads `available_memory`, so
the bound reflects the host rather than the previous pipeline stage's footprint.
Run wall time is bounded by CadQuery execution in `02b`, not by graph work
(`DS-ADR-15`).

| Pipeline stage | Pass | Concurrency |
|---|---|---|
| `01a` read CADEvolve metadata | metadata read | one pass; row-group reads inside the pass use up to `--jobs` workers |
| `01b` select program pool | selection call | one pass (global reduction) |
| `01c` fetch program pool | fetch batch | up to `--jobs` in-flight fetches |
| `01d` normalize programs | shard | up to `min(--jobs, journal_shard_count)` passes |
| `01e` write external dataset manifest | manifest | one pass (single writer) |
| `02a`–`02c` execute CadQuery and build graph | shard | up to `min(--jobs, journal_shard_count)` passes; `02b` runs at most `min(--cadquery-jobs, journal_shard_count, memory bound)` children |
| `03a` allocate task quotas | plan revision | one pass (global allocation); census shard decodes and the support derivation use up to `--jobs` and the memory bound; family profiles may run per family |
| `03b` construct task definitions | shard | each `02c` part decodes once; decoded parts stay live within a memory budget, `--jobs` programs in total |
| `03c` resolve deficits | control decision | one pass (serial controller) |
| `03d` select release tasks | release selection | one pass (deterministic reduction) |
| `04` render prompt and choices | shard | up to `min(--jobs, journal_shard_count)` passes |
| `05` validate and export release | release | validation checks use up to `--jobs`; the release write is one pass |

A pass processes its units one at a time in stable unit-key order. A sharded
pass processes the units of its shard and does not move to another shard. The
intra-pass parallel axis named in the table (`01a` row groups, `01c` range
reads, `03a` census shard decodes and family profiles, `05` validation checks)
shares the same `--jobs` bound; it does not multiply it. A `02c` part holds many
programs in one file, so a reader that needs one program decodes its shard part
once and selects the rows of every program it needs, rather than decoding the
part once per program.

The `03a` census adds a memory bound to its shard decodes: at most
`floor(available_memory / census_part_resident_bytes)` parts decode at once,
where `census_part_resident_bytes` is 256 MiB, measured from one decoded
94-program part at 246 MiB peak resident
([`a-support-derivation.md`](pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#decode-cost)).
That footprint is a fixed scheduling input, not part of an execution environment
or a unit identity.

For `01d` through `02c`, a pass processes one program at a time. Pipeline stage
`02` runs `02a`, then `02b`, then `02c` for that program before it starts the
next program in the shard (`DS-ADR-11`). `03b` decodes each part once and keeps
decoded parts live within a memory budget, with `--jobs` programs constructing
in total across them (`TG-38`); it emits each program's task rows. `04`
processes one program at a time and emits the task rows of that program.

The `03b` live-part budget is memory-bounded: half of available memory, or
4 GiB when available memory cannot be read. One live part is charged at eight
times its Parquet bytes, with a 64 MiB floor; the factor is the measured
decode-and-view inflation of one 226 MB part (`TG-16`). The charge is a
scheduling input, not part of an execution environment or a unit identity.

A shard has one pass owner at a time. The owner produces the shard's rows, and
the writer is the only committer. `02b` has one child in flight per active
shard; the memory cap is per active pass, so the number of concurrent children
is the number of active shards.

## 5. Pipeline stage completion marker

`stage.json` is one small JSON document per pipeline stage that writes an
artifact. It is written after the writer drains and every unit is committed as a
success part or a failure part. It is never edited; a recompute writes a new
marker atomically. `03c` resolve deficits is a controller and has no marker; its
decisions are in the target ledger.

| Field | Format | Meaning |
|---|---|---|
| `pipeline_stage` | string | Pipeline stage doc stem. |
| `stage_identity_sha256` | string | Hash of its identity inputs. |
| `parts_sha256` | string | Hash of the sorted `(part_name, part_sha256)` pairs. `part_sha256` is the file hash, or the hash of the sorted `(file_name, file_sha256)` pairs for a multi-file part. |
| `part_count` | integer | Number of committed success parts. |
| `row_count` | integer | Total rows across the success parts. |
| `failure_parts_sha256` | string, nullable | Hash of the sorted failure part pairs; null when it rejects nothing. |
| `failure_count` | integer | Total failure rows. |
| `outputs` | struct | Pipeline stage-specific outputs, such as `release_id` or `external_dataset_manifest_sha256`. |
| `complete` | boolean | Always `true`. A marker is only written when that pipeline stage is complete. |

A pipeline stage is complete when its marker exists, its
`stage_identity_sha256` matches the current identity, and the recomputed
`parts_sha256` matches the directory. Otherwise that pipeline stage is partial
and resume reads its parts.

The marker is JSON because it is one file per pipeline stage that writes an
artifact. It is not per-unit state; a per-unit JSON checkpoint would repeat the
mistake that `DS-ADR-04` measured.

## 6. Pipeline stage identity

`stage_identity_sha256` is SHA-256 over the canonical JSON of
`{pipeline_stage, schema_version, input_hashes, component_versions,
policy_hashes}`. `policy_hashes` holds only the policy files named for that
pipeline stage in the table below; a pipeline stage that does not read a policy
is not invalidated by a change to it.

The unit identity, `artifact_identity_sha256`, is the same composition with the
unit key and the upstream part hashes for that unit. The `02b` execute CadQuery
cache key is its unit identity; its composition is in
[`pipeline/extraction/cadquery/algorithm/runtime.md`](pipeline/extraction/cadquery/algorithm/runtime.md#cadquery-program-runtime-extraction-result-identity)
and is not repeated here.

The **cache key is the unit identity**, never the identity of a pipeline stage.
That identity is the completion marker and the run-level invalidation input; a
run-level input that cannot change a unit's rows does not discard that unit's
cached part. A sharded pipeline stage keys each part by its sorted shard
identity — the hash of the shard's sorted unit identities, plus a declared
scheme value whose output the part stores (`02c`'s graph artifact hash scheme,
`DS-ADR-27`) — not by the identity of its pipeline stage.

### Content identity and assignment

This section states
[`DS-ADR-07`](decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list).
A unit identity covers the inputs that determine the rows the unit produces. It
does not cover the scheduling inputs that decide *which* units a revision works
on. The plan's targets, the plan version, the target ledger, and the family
assignment decide the work list; they are not content. Hashing them into a unit
identity makes a replan invalidate every accepted row, which is the cost `03c`
exists to avoid.

For `03b` and `04`, identity is row-level, one task per row:

- `03b`: `(program_sha256, graph_identity_sha256, task_definition_schema,
  constructor, construction_seed)`. The request set decides which work the pass
  attempts; it is a dev work-list input, not content identity. The same task
  reached through another request is the same row and is deduplicated by
  `task_id`.
- `04`: `(definition_sha256, prompt template version, prompts.yaml hash,
  release_seed, release_schema, renderer)`. The `03d` selection is a
  pipeline-stage input (`release_selection_task_set_sha256`, the sorted selected
  task ids), not a row identity: a plan revision that selects the same tasks
  re-renders nothing, and a changed selection re-renders the release table.

The `03a` plan part hash is not an input to either. A replan changes the work
list and leaves every accepted row valid. An upstream content change is not a
replan: the same `task_id` then appears with a different `definition_sha256`,
and the later revision supersedes the earlier row for every reader; `05`
deduplicates the union it exports. A corrupt part is the integrity error, not a
stale row. Shard membership is not an identity input (`DS-ADR-08`): a shard's
hash changes when a sibling unit changes, so downstream identity uses the unit's
content identity, never the shard file hash.

| Pipeline stage | Identity inputs |
|---|---|
| `01a` | External dataset revision, cache schema version, `metadata_reader` version. |
| `01b` | `01a` part hash, canonical `SelectionPolicy` hash (including `seed`), `selection` version. |
| `01c` | `01b` selection part hash, external dataset revision, `fetcher` version. |
| `01d` | `raw_program_sha256` of the fetched text, `normalization` version. |
| `01e` | `01a` part hash, `01c` pool part hash, `01d` shard hashes, `external_dataset_manifest_schema` version. |
| `02a` | `program_sha256`, `ast_extractor` version, `ast_schema` version, `canonicalization` version. |
| `02b` | The cache key in `runtime.md`: program hash, AST extraction result hash, extractor, `ast_schema` and `runtime_schema` versions, `canonicalization` version, Python, CadQuery, and OCP versions, timeout, memory limit, execution environment identifier, the runtime constants digest (the five scope constants `02b` reads), and the capture-plan digest. A construction or state-size constant `02b` does not read is not part of the unit identity. |
| `02c` | The program's unit identity: program, `ast_extraction_result_sha256`, `runtime_extraction_result_sha256`, `graph_schema` version, `graph_rule_set` version, `graph_builder` version, tolerance policy hash, the scope-constants digest `02c` reads, and `implementation_scope`. The tuple is stored as the program's `graph_identity_sha256` and is the program's cache key; a sharded part's cache key is its sorted shard identity and the graph artifact hash scheme. A `02c` pipeline stage identity names the graph rule-set version too, so a rule-table change removes the completed pipeline stage's stale shard parts and recomputes `02c`. |
| `03a` | `02c` pipeline stage parts hash, `01a` metadata part hash, `01b` selection part hash, constructor version, support derivation version, fixture set hash, balance policy hash, `scope_constants` hash, parent plan hash, `plan_seed`, `planner` version. The support table hash is an output recorded in the plan, not an identity input; the live target ledger is a scheduling input, not identity. |
| `03b` | `program_sha256`, `graph_identity_sha256`, `task_definition_schema` version, `constructor` version, `construction_seed`. The `03a` plan part hash and the request set are work-list inputs, not identity. |
| `03d` | `03b` parts hash, target ledger hash, balance policy hash, `release_seed`, `implementation_scope`, and the selection schema version. |
| `04` | `definition_sha256`, prompt template version, `prompts.yaml` hash, `release_seed`, `release_schema` version, `renderer` version, and `release_selection_task_set_sha256`. The selection task set is a pipeline-stage input, not a row identity. |
| `05` | `04` pipeline stage parts hash, `01d`, `02a`, `02b`, `02c`, and `03b` failure parts hashes, `01e` external dataset manifest hash, support table hash (full validation mode), prompt template version, `prompts.yaml` hash, balance policy hash, checks policy hash, `scope_constants` hash, external benchmark hash (P1), `release_schema` version, `exporter` version. |

A changed input for one program invalidates that program's downstream
per-program units, not every unit of a per-program pipeline stage. A global
pipeline stage such as `05` validate and export release is recomputed as a
whole. A changed policy or component version invalidates every unit that names
it. A changed run-level input changes `run_id` and requires a new run directory.

`01d` and `02a` still name `journal_shard_count` in their identity because
their shard cache key is the identity plus the shard index; without the count,
`shard-00` under two counts would collide. The count is a cache-key component,
not a row input, and it leaves the identity when a shard is keyed by its sorted
unit identities ([`DS-ADR-08`](decisions.md)).

## 7. Resume

The resume rule is:

1. Acquire the run lock.
2. Remove `*.tmp-*` files and `.tmp-*` directories under the run directory.
3. Read `run.json`; recompute `run_id`; exit 1 on a mismatch.
4. For each selected pipeline stage in dependency order:
   1. Compute `stage_identity_sha256`.
   2. If `stage.json` exists, matches the identity, and the recomputed
      `parts_sha256` matches, skip that pipeline stage unless it is forced.
   3. Otherwise read every committed part through the reader the next pipeline
      stage uses, and collect the completed unit keys from the success parts and
      the failure parts. A sharded part contributes one key per row of its unit
      key column; a one-unit part contributes its unit key. A part is complete
      when `cadqa.complete` is true; a partial part is read and completed.
   4. For each unit in its work list, skip it when its key is present and its
      content identity agrees: the unit's `artifact_identity_sha256` for a
      one-unit part, or the row's content identity for a sharded part. Otherwise
      compute it and enqueue its rows for the writer.
   5. Drain the writer and write `stage.json`.
5. Release the lock and print the summary.

A unit whose identity does not match the current identity is stale and is
recomputed. A rewritten shard is replaced when any of its units is recomputed.
For a row-level unit (`03b`, `04`), staleness is per row as
[`DS-ADR-07`](decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list)
requires: a `task_id` whose stored content hash disagrees with the current
computation is superseded, so the new row is appended in the next revision part
and every reader resolves the union to the latest sequence. An accepted part is
never rewritten. A part that fails to
parse, or whose metadata is missing, is an integrity error:
the run exits 1, names the file, and leaves the recovery to
`--force <pipeline stage>`. A corrupt part is replaced; a valid part is compared
byte for byte.

Each pipeline stage doc defines its work list; the table in section 4.2 names
the unit and the resume key.

Resume reads its own committed Parquet parts. It does not read
a side index, a JSON progress file, or an in-memory checkpoint.

## 8. Cache

The run directory is the primary cache: a rerun in the same directory resumes.
A shared cache is optional and is enabled by default at `<runs_root>/cache`;
`--no-cache` disables it.

- A cache entry is a directory
  `<cache_dir>/<pipeline_stage>/<artifact_identity_sha256>/` holding the same
  part files as the run. The directory name is the index; the Parquet metadata
  inside each file is the identity check. There is no JSON index; a
  `provenance.json` beside a dev entry is a per-entry control document, not an
  index.
- `03b` keeps a question-keyed search memo at
  `<cache_dir>/03b-construct-task-definitions/memo/question-memo.parquet`. It is
  not a part entry: it holds answered constructor questions, it is safe to
  delete, and a lost entry is a re-search, not a failure. A config switch that
  allocates a new run directory reuses it through the shared cache.
- `01a` caches its single metadata part under its unit identity. The identity
  names only the external dataset revision, the cache schema version, and the
  `metadata_reader` version, so a run that allocates a new run directory for a
  changed balance, seeds, or selection restores the part instead of reading
  every external dataset row again. A hit is an exact reuse: the part is
  immutable and byte-identical to a fresh read.
- `03a` caches the support-table pair (`support/support.parquet` and
  `support/joint-support.parquet`) under the derivation key: the fixture-set
  hash, each fixture's `02c` graph identity, `implementation_scope`, the step
  list, the plan seed and version, the construction limits, and the constructor,
  derivation, vocabulary, and table schema versions. A balance edit that changes
  only targets restores the pair; a graph identity or derivation-input change is
  a miss. The marginal table records the key under
  `cadqa.support.cache_key_sha256`, and a restored entry with a different key is
  removed and recomputed.
- `generator run` defaults to a dev cache. A dev entry is a directory
  `<cache_dir>/<pipeline_stage>/dev/<dev_key>/entry/` with a `provenance.json`
  beside it. Each pipeline stage composes its own dev key, and the key omits the
  atoms a declared invalidation rule can narrow. For `02b` it names the program,
  its AST result, the structural schema versions, and the canonicalization
  version; a dev miss tries the exact key and a bounded legacy exact key and
  promotes a hit into the dev namespace. For `03b` it names the graph identity,
  the plan inputs that decide the program's task count, and the constructor
  vocabulary version; the pass reads the entry instead of linking it, because it
  merges a unit's definitions into its shard parts. An exact run (`--exact`)
  never reads a dev entry. A pipeline stage opts in only when its measured cold
  pass exceeds 30 seconds: `02b` (about 36 minutes) and `03b` (384.8 s) are in,
  and a pipeline stage below the threshold keeps no dev namespace.
  [`02b`](pipeline/02b-execute-cadquery.md#dev-cache) and
  [`03b`](pipeline/03-task-generation/03b-construct-task-definitions/README.md#dev-cache)
  own their dev keys.
- `--dry-run` writes `<run_dir>/02b-execute-cadquery/dev-reuse-plan.json` and
  stops after `02b`. It starts no worker and writes no part, no cache entry, and
  no `02b` pipeline stage marker, so the plan costs no execution time and the
  planned `02b` still runs afterwards. The document is JSON because it is a
  per-run control report, not bulk state.
- Lookup order is the run part, then the cache. A cache hit hardlinks the files
  into the run directory when the cache and the run directory are on the same
  filesystem, and copies them otherwise; a hit is logged. Part files are
  immutable and written through a temporary name and a rename, so a hardlinked
  cache entry and its run part share bytes without either being rewritten in
  place. An exact hit must be byte-identical to a fresh computation; the test
  asserts it. A dev hit is a declared reuse under the dev key, not that
  guarantee.
- A part is written to the cache after its run part is committed. A cache write
  is a hardlink when the cache and run directory are on the same filesystem;
  otherwise it is a copy performed off the writer's critical path. A copy into
  the cache does not fsync: the cache is disposable and a cache write failure is
  a warning, so the run part is the only copy that must be durable.
- A cache entry is immutable. A corrupt entry is removed and recomputed; the
  warning names the entry.
- The cache is not part of `run_id` or `release_id`. It is an optimization, and
  a cache miss is not a failure.
- A sharded stage caches at shard granularity. The key is the part's
  `artifact_identity_sha256`: the unit identity for a one-unit part, the sorted
  shard identity for a sharded part. The sorted shard identity is the hash of
  the shard's sorted unit identities, plus a declared scheme value whose output
  the part stores (`02c`'s graph artifact hash scheme, `DS-ADR-27`); it names no
  run-level input that cannot change the shard's rows. A hit requires the same
  complete shard composition; a partial shard is not cached until it is
  complete.

`02b` execute CadQuery caches a failure tombstone like a success result; a
tombstone is a result for the same cache key.

## 9. Command-line interface

There is one binary, `generator`, built from `generator/main.go`. It calls the
`internal/run` package. The pre-rebuild `cadqa` console script was deleted with
the old generator.

```text
generator run [--run-dir <runs_root>/run<NNNN>] [flags]
generator status --run-dir <runs_root>/run<NNNN>
generator list [--runs-root <path>]
generator eval prompt-only --release <release.parquet> --out <prompt-only.parquet>
generator eval grade --release <release.parquet> --responses <responses.jsonl> --out <grades.parquet>
```

### 9.1 `run`

| Flag | Required | Default | Meaning |
|---|---|---|---|
| `--runs-root` | no | `runs/` | Root for new runs and for `list`. |
| `--run-dir` | no | — | Resume an existing run. Basename `run<NNNN>`; omit to reuse or allocate. |
| `--new-run` | no | false | Allocate a new run directory even when a `run_id` match exists. Incompatible with `--run-dir`. |
| `--external-dataset` | yes | — | CADEvolve Parquet cache path or URI. |
| `--external-dataset-revision` | yes | — | Expected upstream revision. |
| `--selection-policy` | yes | — | Selection policy file, including the seed. |
| `--plan-seed` | yes | — | Deterministic task quota plan seed. |
| `--release-seed` | yes | — | `RenderConfig.release_seed`. |
| `--scope` | no | `p1` | `p0`, `p1`, or `p2`. |
| `--balance` | no | `generator/config/<scope>/balance.yaml` | Balance policy file. The scope default is `p1`; `p0` reads `generator/config/p0/balance.yaml`. |
| `--checks` | no | `generator/config/release-checks.yaml`; `generator/config/release-checks-dev.yaml` with `--dev-sample` | Check policy file. |
| `--scope-constants` | no | `generator/config/p1/scope-constants.yaml`; `generator/config/scope-constants.yaml` for `p0` | Implementation-scope constants record. The file's `implementation_scope` must match the run's, so a P0 run passes the root record. |
| `--coverage-fixtures` | no | `docs/dataset/implementation/pipeline/testing/fixtures/coverage-fixtures.json` | Committed coverage fixture set. `01b` pins its `source_id` values into the active pool and `03a` derives the support table over its graphs. |
| `--prompts` | no | `generator/config/prompts.yaml` | Prompt template file. |
| `--tolerance-policy` | no | `generator/config/tolerance.yaml` | Tolerance policy file. |
| `--external-benchmark` | no | — | Pinned external benchmark program set, recorded as release provenance when supplied. P1 only; `05` reads no check from it at P1. |
| `--external-benchmark-id` | no | — | Benchmark name. Passed with `--external-benchmark`. |
| `--external-benchmark-revision` | no | — | Benchmark revision. Passed with `--external-benchmark`. |
| `--external-benchmark-split` | no | — | Declared benchmark split. Passed with `--external-benchmark`. |
| `--review-ledger` | no | `<run_dir>/05-validate-and-export-release/review-ledger.parquet` | Dataset release task review ledger read by `05` under the `full` validation mode. |
| `--residual-ledger` | no | `<run_dir>/05-validate-and-export-release/residual-ledger.parquet` | Dataset release geometry residual ledger read by `05` under the `full` validation mode. |
| `--known-misses` | no | none | JSON document of the enforced release-check misses the owner accepts, with the reason and owner of each. `05` copies the measured counts from the report row; an entry that matches no enforced miss is an input error. |
| `--accepted-absences` | no | none | JSON document of the `extractor_gap` absence rows the owner accepts, with the reason and owner of each. `05` copies it into the release and records its hash and count; an entry that matches no row, or a capability, duplicate-program, or missing-identity row, is an input error. |
| `--dev-sample` | no | false | Run the dev sample mode: a 500-task target from the first 100 programs of the stable slice (the pool below 100, at least 50), no candidate oversampling. The output is a dev sample, never a release. |
| `--add-tasks` | no | 0 | Add `N` tasks to the release target in the same run and a new plan revision; the candidate target scales by `candidate_oversampling`. |
| `--from` | no | first incomplete | First pipeline stage doc stem. |
| `--to` | no | last | Last pipeline stage doc stem. |
| `--force` | no | none | Comma-separated pipeline stage stems or `all`. |
| `--jobs` | no | `NumCPU` | Maximum concurrent logic passes: shard passes for `01d`–`04`, `03a` census shard decodes, the `03a` support derivation's fixture units, and `03b` programs. A sharded stage is also capped by `journal_shard_count`. `03a` census shard decodes add the cap `floor(available_memory / census_part_resident_bytes)`, with `census_part_resident_bytes` = 256 MiB measured from one decoded part; the support derivation charges each fixture unit 256 MiB against half of available memory (the measured streamed-part peak). It does not bound `02b` children; `--cadquery-jobs` does. |
| `--cadquery-jobs` | no | `--jobs` | Maximum concurrent `02b` execute CadQuery child workers. Omitted follows `--jobs`. Also capped by `journal_shard_count` and the memory cap `floor(available_memory / (memory_limit_bytes + worker_resident_bytes))`; `worker_resident_bytes` is measured once at startup by loading one preloaded worker and is a scheduling input, never enters `execution_environment` or a unit identity. |
| `--flush-interval` | no | `30s` | Maximum interval between Parquet commits. |
| `--flush-rows` | no | `10000` | Maximum rows between Parquet commits. |
| `--shard-count` | no | `16` | Journal shards. A unit belongs to `sha256(pass_key) mod shard_count`. A sharded stage runs at most one pass per shard, so this is also its concurrency ceiling. Recorded in `run.json` as `journal_shard_count`; part of `run_id`. |
| `--cache-dir` | no | `<runs_root>/cache` | Shared cache directory. |
| `--exact` | no | false | Use the exact unit identity; a dev entry is never read. The default is a dev run. |
| `--invalidations` | no | `generator/config/invalidations` | Declared dev cache invalidation rules directory. |
| `--dry-run` | no | false | Write the `02b` dev reuse plan and stop after `02b`, without executing a unit, writing a part, or writing a pipeline stage marker. |
| `--no-cache` | no | false | Disable the shared cache. |
| `--log-level` | no | `info` | `debug`, `info`, `warn`, or `error`. |

With no `--run-dir`, `run` computes `run_id` and reuses the lowest matching
`run<NNNN>`; if none exists, it allocates the next number. `--new-run` skips
the reuse. `--run-dir` requires an existing directory whose basename matches
`run[0-9]{4}` and whose `run.json` matches the current `run_id`. A missing
directory, a basename outside the pattern, a `run_id` mismatch, and a
`run_number` mismatch all exit 1; the message names the first declared field
that differs. `--new-run` with `--run-dir` also exits 1. A new run is never
created at an arbitrary path.

Pipeline stage selection is a contiguous range of the linear pass. A pipeline
stage before `--from` must already be complete; otherwise the command exits 1
and names the missing prerequisite. `--force` is the only way to recompute a
complete pipeline stage. A forced unit that produces different bytes aborts the
force with exit 1 and leaves the committed part in place.

`03c` resolve deficits is a controller inside `03`; it is not selected by
`--from` or `--to`. The orchestrator runs it after `03b` and re-enters the
stages it names under the same resume rules. `--force 03c` runs the controller
once after `03b` even when `03b` was skipped, which is how a forced `03b` gets
its ledger decisions rewritten; the controller still has no marker and no
directory.

`--selection-policy` is a YAML or JSON file that deserializes to
`SelectionPolicy` as defined in
[`01b` select program pool](pipeline/01b-select-program-pool.md#selection-policy);
an unknown field is a usage error. The manifest records the effective values
and the canonical hash.

`--external-benchmark` names a Parquet program set, not a config file. It is a
P1 input; a P0 run does not pass it, and a P1 run that reaches `05` does not
require it. When supplied, the orchestrator hashes its bytes at run start and
records `external_benchmark` with the URI, name, revision, split, and hash in
`run.json`. `05` re-reads that path and rejects a file whose hash
differs, so a resume cannot silently check against a different set.

`--review-ledger` and `--residual-ledger` name the two human and sampled control
inputs `05` reads under the `full` validation mode. They are review provenance,
not run identity: a changed ledger changes whether the export passes, not
`run_id`, and the release manifest records their hashes outside `release_id`.
The absence ledger is derived by `05` and has no input flag.

`--accepted-absences` names the owner's accepted `extractor_gap` absence rows.
It is review provenance like the three ledgers: it changes no release row,
enters no `run_id`, and the release manifest records its hash and the accepted
count outside `release_id`. An entry that matches no derived absence row, or a
capability, duplicate-program, or missing-identity row, is an input error.

`--known-misses` names the owner's accepted enforced misses. It is release
validation provenance, not a run input: it changes no release row and is not
part of `run_id`. `05` refuses an entry that names no enforced miss, so a stale
acceptance cannot survive a fix.

### 9.1.1 Dev sample mode and top-up

`--dev-sample` runs the same scheduler, target ledger, constructor, and
selection as a release, with smaller numbers. The dev policy is a
`BalancePolicy` YAML file with the same schema and loader as `balance.yaml`;
there is no separate CLI target-override language. The mode sets:

```text
dev_sample_task_target      = 500
dev_sample_program_count    = 100
dev_candidate_oversampling  = 1
dev_cad_model_max_share     = 0.05
```

The program slice is the first 100 programs of the stable hash order, or the
whole pool when it is smaller; fewer than 50 is a dev input error. The run
manifest records the mode, target, program count, oversampling, and per-program
share, and marks the output `dev_sample`. A dev sample is never exported as a
release.

The mode sets `release.tasks_min = 500`, `release.programs_min = 50`,
`release.cad_model_max_share = 0.05`, `active_count = 100`, and
`usable_floor = 50` for the run and records them in the manifest and the plan.
The 5% share is the dev analogue of the release's 1% guard: 25 tasks per
program instead of 5, so the sample can show a program's range. `05` runs its
normal path with the `--checks` file; in this mode `--checks` defaults to
`generator/config/release-checks-dev.yaml`.
The dev checks file uses the same schema as `release-checks.yaml`, reads those
dev thresholds through the usual paths, and marks the release-only rows
`not_applicable` with a reason. It declares `review_gate: skipped`, so the check
rows run and the absence ledger is still derived, but the task review and
geometry residual gate does not block a fresh sample that has neither ledger.
There is no dev-only `05` code path:
[`release-checks.md`](pipeline/05-validate-and-export-release/release-checks.md#the-check-policy-file)
owns the field. `generator/config/release-checks-dev-skeleton.yaml` is the
committed walking-skeleton dev policy for a row set that needs no support table
or check rows. A browsable sample writes the normal `05` release path,
`release/current`, and is reviewed through the browser's `--run` input against
the run's `04` rendered parts
([`dataset-browser.md`](devtools/dataset-browser.md#inputs)).

### 9.1.2 Scheduler inputs

The scheduler inputs that are known before the first pipeline stage are run
inputs and enter `run_id`: `plan_seed`, `release_seed`,
`max_task_reasoning_step_count`, `policy_files.balance` (which carries
`candidate_oversampling` and the fill budgets), `policy_files.scope_constants`,
and `component_versions.constructor`.

The live target ledger hash is not a run input: `run.json` is written before
`03a` creates the ledger. It is recorded in the `03d` `ReleaseSelection` as
`target_ledger_sha256`, and the `03d` pipeline stage identity names it. A
planner reads the effective `candidate_oversampling` from the plan's
`candidate_oversampling` field and the target ledger hash from the selection, so
the scheduler inputs are auditable without editing `run.json`.

`--add-tasks N` raises the release target by `N` in the same run and a new plan
revision: `new_release = previous release target + N`, and
`new_candidate = new_release * candidate_oversampling`. The scheduler ranks the
remaining candidate targets; accepted definitions are reused by `task_id` and
`definition_sha256`, and new definitions append to a new part sequence. In a dev
sample `candidate_oversampling` is 1 and the accepted count equals the release
target, so this is the `accepted + N` case. The top-up is idempotent when
repeated. It is a new plan revision, not a new constructor; a policy, seed, or
target change that invalidates an accepted definition follows the normal
invalidation rules. The top-up is recorded in the new plan revision's
`release_task_count`, not as a field added to `run.json`: the run manifest is
immutable for the run. The controller computes the new release target, passes it
to `03a`, and the plan records it with `parent_plan_version`. `01` and `02` are
not re-run; after the plan the run continues through `03b`, `03d`, `04`, and
`05`. Repeating the same `--add-tasks N` is a no-op when the plan already
carries that release target.

The run-identity model is unchanged: a dev top-up stays in the same run. The
broader question of what a `run_id` means when parts are separate is a known
structural issue, not redesigned here (Q11).

### 9.2 `status`

`status` reads the run directory and prints the `run_id`, each pipeline stage's
complete or partial state, the unit counts from the part key columns, the
failure counts, and the current `release_id`. It takes no lock and is safe while
a run is active.

### 9.3 `list`

`list` scans the runs root for `run<NNNN>/run.json`, sorts by `run_number`, and
prints one line per run: run number, `run_id`, scope, external dataset revision,
status (`partial`, `complete`, or `invalid`), and release id. A matching-name
directory without `run.json` is printed as `invalid` and makes the command
exit 1. A `run_number` that disagrees with the directory name is also
`invalid`. A directory that does not match the name is ignored. `list` takes no
lock.

### 9.4 `eval`

`eval prompt-only` and `eval grade` read an exported `release.parquet` and take
no run lock; they are evaluation tools, not pipeline stages. The prompt-only
view, the responses file, the grade columns, and the scoring rules are owned by
[`evaluation.md`](evaluation.md). Both commands exit 0 when they produce their
artifact, even when a graded answer is incorrect; a malformed invocation or a
release-definition defect exits 1.

### 9.5 Exit codes

| Code | Meaning |
|---|---|
| 0 | Every selected pipeline stage is complete. Rejections are data and do not change the exit code. |
| 1 | Any failure: a malformed invocation (unknown command, flag, or pipeline stage; missing required input; `--from` after `--to`; a missing prerequisite; a `--run-dir` path that is missing or names another run; `--new-run` with `--run-dir`) or a blocked run (manifest mismatch, `run_number` mismatch, missing or corrupt part, lock held, integrity error, forced recompute differs, or a blocking release check). A usage error writes a `usage:` prefix to stderr. |
| 130 | Interrupted by `SIGINT`. Partial state is resumable. |

### 9.6 Logging

The binary logs with `log/slog` as JSON to standard error. It emits one line per
pipeline stage start, skip, and finish; per unit start, skip, finish, and
rejection; per flush; per cache hit and miss; and a final summary. Fields are
`run_id`, `pipeline_stage`, `shard`, `unit_key`, `event`, `duration_ms`,
`row_count`, `flush_count`, `units_reused`, and `units_recomputed`. The last two
are set on a pipeline stage finish: a reused unit is a cache hit, and a
recomputed unit was built in this pass.
There is no per-row log. The log is not an artifact.

## 10. Run lock and partial-run cleanup

Allocation treats any `run<NNNN>` directory as occupied, including one without
`run.json`; it never reuses a number. `run_number` must equal the number in the
directory name; a mismatch is an integrity error.

`lock` is a small JSON document with `run_id`, `pid`, `host`, and `started_at`.
It is created with an exclusive create. On startup:

- same host and the PID is alive: exit 1, the run is active;
- same host and the PID is dead: remove the stale lock and take it;
- different host: exit 1 and name the host. A lock from another host is removed
  only by the operator.

The lock is removed on a clean exit, on `SIGINT`, and on a blocked run. A crash
leaves a stale lock that the same host detects.

Startup removes `*.tmp-*` files and `.tmp-*` directories under the run
directory. It never removes a committed part, a failure part, or a pipeline
stage marker. A committed part without a marker is valid partial progress; a
marker without its parts is an integrity error.

`--force <pipeline stage>` recomputes every unit of that pipeline stage. It
writes the replacement parts to temp paths and compares each with the committed
part: an identical part is kept, a different part aborts the force with exit 1
and leaves the committed part in place, and a corrupt part is replaced. A
row-level stage compares its rows by `task_id` and content hash. That
pipeline stage's marker is rewritten after the force. A forced pipeline stage's
failure partition is replaced, because the previous attempt's rejections no
longer describe the current output. Force is a repair and determinism check, not
a way to pick up a changed input, component version, or policy; those change
`run_id` and require a new run directory.

`05` validate and export release writes into `release/.tmp-<release_id>/` and
renames the directory to `release/<release_id>/`. `release/current` is replaced
by an atomic symlink rename. A failed `05` leaves the previous `current` and no
visible `release.parquet` in a new release directory.

## 11. Tolerance policy

The run manifest carries the `TolerancePolicy` defined in
[`pipeline/extraction/graph-persistence.md`](pipeline/extraction/graph-persistence.md#tolerance):
`millimetre`, `square_millimetre`, `cubic_millimetre`, `degree`, `radian`, and
`unitless`. The policy is read from `generator/config/tolerance.yaml`,
validated, and copied into the manifest with `tolerance_policy_version` and
`tolerance_policy_sha256`.

`tolerance_policy_sha256` is over the canonical policy object, not the file
bytes. `policy_files.tolerance.sha256` is the file hash. A change to any entry
is a new policy version, a new `tolerance_policy_sha256`, and a new graph
artifact identity. A measurement `tolerance` of null inherits the policy entry
for its unit; a non-null value overrides it. Answer scoring is separate: the
release states one numeric precision, the gold answer is stored exactly, and the
grader derives the tolerance from the exact value and that precision. There is
no answer tolerance field.

The file has this shape:

```yaml
version: 1
policy:
  millimetre: {kind: relative, value: 1.0e-6}
  square_millimetre: {kind: relative, value: 1.0e-6}
  cubic_millimetre: {kind: relative, value: 1.0e-6}
  degree: {kind: absolute, value: 1.0e-4}
  radian: {kind: absolute, value: 1.0e-6}
  unitless: {kind: exact}
```

Validation rules:

- exactly the six units, no unknown unit and no missing unit;
- `Tolerance.kind` is `exact`, `absolute`, or `relative`;
- `exact` has null `value` and null `unit`;
- `absolute` has a non-negative `value` and the entry's unit, which is never
  `unitless`;
- `relative` has a non-negative fraction and null `unit`;
- the `unitless` entry is `exact` by default; a non-exact `unitless` entry is
  valid but is recorded in the manifest.

## 12. What is not here

- Artifact ownership, identity summary, and format:
  [`artifacts.md`](artifacts.md).
- Typed pipeline stage I/O:
  [`pipeline/io-contracts.md`](pipeline/io-contracts.md).
- Release columns and the release manifest:
  [`../requirements/release-dataset-contract.md`](../requirements/release-dataset-contract.md).
- The `TolerancePolicy` shape:
  [`pipeline/extraction/graph-persistence.md`](pipeline/extraction/graph-persistence.md#tolerance).
- The failure row and its merge:
  [`failure-record.md`](failure-record.md).
- Pipeline stage algorithms: pipeline stage docs.
