# Implementation-scope constants and measurement reports

**Status:** draft, 2026-11-28. This document owns the `ImplementationScope`
record, the per-program execution timing table, and the construction yield
report. It closes the P0 technical contract gap that had the limits, probe
constants, import cost, timings, and yield named in several docs with no
artifact that carried them (`MC-84`, `MC-100`).

**Related:** [`run-contract.md`](run-contract.md) stores the record in the run
manifest and owns the run directory.
[`graph-content.md`](../requirements/graph-content.md#41-emission-rules)
requires the graph limits.
[`a-construction.md`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#cost-budget)
requires the construction limits. The decision is
[`DS-ADR-23`](decisions.md#ds-adr-23--implementation-scope-constants-are-one-versioned-policy-file).

## 1. What this record is

An implementation scope is a set of deliberate limits: how large a state may be,
how wide a reference class may be, how a point probe is drawn, how much search a
construction attempt may spend, and how expensive the CadQuery import is. The
limits change what the release can contain, so they are not per-run tuning and
not constants scattered through the code.

Each implementation scope has one versioned policy file. P0's record is
`generator/config/scope-constants.yaml`; P1's is
`generator/config/p1/scope-constants.yaml`, carrying the P0 limits forward
until a P1 measurement replaces one. The file is read by path, recorded by
version and file hash in the run manifest, and part of `run_id`. The file's
`implementation_scope` must equal the manifest's `implementation_scope`; a
mismatch is an input error, not a new scope.

The rule is one home for each number and one reader per number:

| Constant | Read by |
|---|---|
| `max_state_entities` | `02c` graph construction, `03a` planning capacity, `05` reporting |
| `max_anchor_class_size` | `02b` pair capture, `02c` pair emission and reference-class rejection, `03b` clue rejection |
| `probe_grid_mm`, `probe_sampling_tolerance_mm`, `probe_offset_limit_mm`, `probe_attempt_limit` | `02b` point probes |
| `max_construction_candidates`, `max_construction_facts`, `max_cover_expansions`, `max_validity_rechecks` | `03b` construction |
| `import_measurement` (`import_seconds`, `preloaded_rss_bytes`) | `02b` worker startup and the W3a report; `preloaded_rss_bytes` is reported, not the address-space limit |

A reader takes the number from the record. It does not recompute the number, and
it does not carry a second default in code. A rerun reads the same file and
produces the same decisions.

A pipeline stage's unit identity names a
**digest of the constants that pipeline stage reads**, not the file hash. `02b`
reads `max_anchor_class_size` and the four probe constants; `02c` reads
`max_state_entities` and `max_anchor_class_size`; `03b` reads the construction
limits. A change to a constant that a pipeline stage's identity does not name is
not an invalidation of that pipeline stage's units. The file hash stays in the
run manifest and in `run_id`, so a changed file is still a new run; the digest
only decides cache reuse. The `02b` digest names `max_anchor_class_size` and the
four probe constants; the `02c` digest is named by its graph identity.

## 2. File shape

The file is UTF-8 YAML. Unknown keys are rejected at every level. Numbers that
are compared or hashed are stored as canonical decimal text, the same rule as
`03b` canonical JSON; integers are YAML integers. A distribution value uses the
same text form.

```yaml
schema_version: 1
version: 1
implementation_scope: p0

measured_from:
  program_pool_sha256: null   # set when the limits are measured
  program_count: 0
  measured_at: null

constants:
  max_state_entities:
    value: 500
    source: contract_default
    distribution: null
  max_anchor_class_size:
    value: 8
    source: contract_default
    distribution: null
  probe_grid_mm:
    value: "0.1"
    source: contract_default
    distribution: null
  probe_sampling_tolerance_mm:
    value: "0.1"
    source: contract_default
    distribution: null
  probe_offset_limit_mm:
    value: "1"
    source: contract_default
    distribution: null
  probe_attempt_limit:
    value: 32
    source: contract_default
    distribution: null
  max_construction_candidates:
    value: 200
    source: contract_default
    distribution: null
  max_construction_facts:
    value: 64
    source: contract_default
    distribution: null
  max_cover_expansions:
    value: 20000
    source: contract_default
    distribution: null
  max_validity_rechecks:
    value: 64
    source: contract_default
    distribution: null

import_measurement:
  import_seconds: null
  preloaded_rss_bytes: null
  measured_at: null
  host_class: null
  distribution: null
```

The top-level mapping has exactly six keys: `schema_version`, `version`,
`implementation_scope`, `measured_from`, `constants`, and `import_measurement`.

### 2.1 `constants` entry

Each entry has exactly three keys:

| Key | Field type | Meaning |
|---|---|---|
| `value` | integer or decimal text | The number the generator reads. It is a positive number for every current constant. |
| `source` | enum `measured`, `contract_default` | Where the number came from. |
| `distribution` | object or null | The distribution that produced a measured value; null for a contract default. |

`source: measured` requires a non-null distribution and a non-empty
`measured_from`. `source: contract_default` requires a null distribution: a
default is not a measurement, and presenting one as a measurement is a defect.
A constant moves from `contract_default` to `measured` in one policy revision,
with the distribution and the `measured_from` block updated together.

### 2.2 Distribution

A distribution describes the observed values that produced one limit. It is not
the raw sample; the raw sample is an artifact of the measurement pass.

| Key | Field type | Meaning |
|---|---|---|
| `statistic` | enum `max`, `p99`, `p95`, `p90`, `p50` | The observed statistic the limit was chosen from. |
| `sample_size` | integer | Observed values in the distribution. |
| `minimum` | decimal text | Smallest observed value. |
| `p50`, `p90`, `p99` | decimal text | Observed quantiles. `p99` is required for a `p99` statistic; a distribution may omit a quantile it did not compute. |
| `maximum` | decimal text | Largest observed value. |
| `sha256` | string | SHA-256 over the canonical JSON of the sorted observed values. |

The chosen `value` must be at least the named statistic's observed value after
rounding. For a bound that rejects a program, the limit is the smallest round
number at or above the statistic; for a bound that emits a sample, the limit is
at or below it. The rounding rule is part of the policy revision, not hidden in
a reader.

### 2.3 `measured_from`

| Key | Field type | Meaning |
|---|---|---|
| `program_pool_sha256` | string or null | SHA-256 over the canonical JSON of the sorted `[program_id, program_sha256]` pairs of the selected pool. |
| `program_count` | integer | Programs in that pool. |
| `measured_at` | string or null | UTC date of the measurement, `YYYY-MM-DD`. It is provenance, not an input to any hash. |

The pool is the `01b` selection result at the run's `selection.policy_sha256`,
not an ad hoc sample. A measurement over a different pool is a different record.

### 2.4 `import_measurement`

The preload measurement is one record per scope, not one per run.

| Key | Field type | Meaning |
|---|---|---|
| `import_seconds` | decimal text or null | Median time from worker start to the ready signal with CadQuery and OCP imported. |
| `preloaded_rss_bytes` | integer or null | Median resident set of a preloaded worker after the ready signal. |
| `measured_at` | string or null | UTC date, `YYYY-MM-DD`. |
| `host_class` | string or null | The `ExecutionEnvironment.os_arch` value, for example `linux/amd64`. |
| `distribution` | object or null | The observed import and resident-set values; the same distribution shape as section 2.2, with `statistic: p50`. |

The 02b memory limit is the preloaded worker's measured address space plus the
declared 2 GiB execution budget. `preloaded_rss_bytes` is the resident set the
W3a pass reports; it is not the address-space figure used for the limit. When
the measurement is null, `02b`'s memory requirement is
`[unverified — needs a measured run]` and the W3a pass condition is not met.

## 3. The run manifest entry

The run manifest adds `policy_files.scope_constants`, a `{version, sha256}` pair
in the same form as `balance` and `checks`. The file hash is the hash of the
file bytes; the version is the file's declared `version`.

The manifest does not copy the constants. It already has
`implementation_scope`, and the file's copy must agree with it. A change to any
constant is a new file hash and therefore a new `run_id`; a run directory is not
edited in place. The `scope_constants` entry is part of `RunIdentity`.

`03a` records the file's SHA-256 in `TaskQuotaPlan.scope_constants_sha256` so a
plan names the record it was computed under. `05` records the version and hash
in the release manifest as validation provenance, excluded from `release_id` in
the same way as the review-ledger hashes: the record is a declared run input, so
it already changes `run_id`, and it changes no release row by itself.

## 4. Per-program execution timing table

`02b` writes one timing table per run:

```text
<run_dir>/02b-execute-cadquery/timings.parquet
```

The table is a measurement report, not pipeline state. It is not part of
`runtime_extraction_result_sha256`, not part of the 02b unit identity, and not
hashed into a graph or a definition. It records real elapsed time, so it cannot
be part of the byte-identical rerun guarantee of
[`run-contract.md` §1](run-contract.md#1-principle-a-run-is-incremental). The
orchestrator writes it atomically after the pass, one row per program, sorted by
`program_sha256`; a later pass replaces a row for the same program. It is a
small run-level report, so Parquet is used for the row set and the file itself
is not a release artifact.

| Column | Parquet value category | Null | Meaning |
|---|---|---|---|
| `timing_schema_version` | `STRING` | not null | `cadqa-02b-timing-v1`. |
| `program_id` | `STRING` | not null | The program. |
| `program_sha256` | `STRING` | not null | The normalized program hash. |
| `status` | `STRING` enum `success`, `failure` | not null | Runtime result. |
| `cache_status` | `STRING` enum `executed`, `cache_hit` | not null | Whether a child ran for this row. |
| `worker_ready_ms` | `INT64` | null | Child start to ready signal. Null on a cache hit. |
| `import_ms` | `INT64` | null | The worker's measured CadQuery/OCP import, copied from the worker ready record. Null on a cache hit. |
| `execution_wall_ms` | `INT64` | null | Ready signal to child exit, excluding import and worker startup. Null on a cache hit. |
| `cpu_ms` | `INT64` | null | User plus system CPU of the child, from the parent's wait accounting. Null on a cache hit or when the platform does not report it. |
| `peak_rss_bytes` | `INT64` | null | Peak resident set of the child. Null on a cache hit or when the platform does not report it. |
| `timeout_seconds` | `INT64` | not null | The child wall-clock limit in force. |
| `memory_limit_bytes` | `INT64` | not null | The declared per-child execution budget that the address-space limit adds to the child's inherited preload address space (`02b`). |
| `environment_id` | `STRING` | not null | The canonical `ExecutionEnvironment` identity. |

`execution_wall_ms` is the number compared with the `DS-ADR-15` budget. Import
time is separate: `import_ms` and `worker_ready_ms` are startup, and they are
not charged to a program. A cache hit is a real row with
`cache_status: cache_hit` and null timings; it is not a missing row. A failure
row carries the time it took to fail, because the wall-clock and memory bounds
are part of the execution contract.

The W3a report reads this table and the `import_measurement` record. It reports,
for the sampled programs, the wall-clock, CPU, and peak-RSS distributions and
the share above the `DS-ADR-15` budget, with the import time named separately.

## 5. Construction yield report

The yield report answers one question: how many accepted task definitions does
one construction pass over one real program produce? It is a measurement pass
for `P0-W4b`, not a release gate and not a pipeline stage.

A **yield sample** is 50–100 accepted graphs from the run's accepted graph set,
chosen by the deterministic draw
`sha256(utf8(sample_seed) || utf8(program_sha256))` ascending. It is not drawn
from the selected pool, because a program without an accepted graph cannot
produce a definition. The sample is recorded with its pool hash and sample size,
where the pool is the accepted graph set.

The report artifact is:

```text
runs/manual_verification/yield-report/report.json
```

It is a small control document, not Parquet, because it is a single aggregate
with a short per-group list and no bulk rows. The tool is
[`yield_report.py`](devtools/yield-report.md). Its schema:

| Field | Meaning |
|---|---|
| `schema_version` | `cadqa-yield-report-v1`. |
| `run_id` | The run the definitions and graphs belong to. |
| `plan_version` | The plan version the pass ran under. |
| `constructor_version` | The constructor version the pass used. |
| `scope_constants_sha256` | The record the construction limits came from. |
| `sample_seed` | The seed that ordered the draw. |
| `pool_sha256`, `pool_size`, `sample_size`, `sample_kind` | The accepted graph set, its size, the draw size, and `sample` or `census`. |
| `program_yield` | One row per sampled program: `program_id`, `program_sha256`, `accepted_definitions`, `attempt_count`, `budget_exhausted` boolean, `rejection_counts` by reason. |
| `group_yield` | One row per `(cadevolve_program_family_id, task_reasoning_step_count)`: `accepted_definitions`, `programs_attempted`, `attempt_count`. |
| `totals` | `accepted_definitions`, `programs_attempted`, `attempt_count`, `yield_per_program`, `attempts_per_accepted_task`. |

The definitions are:

```text
yield_per_program              = accepted_definitions / programs_attempted
attempts_per_accepted_task     = attempt_count / accepted_definitions
group_yield                    = accepted_definitions / programs_attempted
                                 for one family and step count
```

`accepted_definitions` counts distinct accepted `task_id` values in the
committed `03b` parts that the sample produced, after the plan's overfill rule.
It is per program pass, not per quota target and not per task cell: one accepted
definition may fill several targets. `attempt_count` is the construction attempt
count the target ledger records for the same programs and plan version. A
program whose pass exhausted a cost constant is `budget_exhausted: true` and its
accepted count is a lower bound.

The report does not decide a scope change. It makes the number visible: if
`yield_per_program` cannot reach the release task count under the 20% / three
round expansion rule, the owner decides whether to expand the pool, raise a
budget in a new policy revision, or cut vocabulary. The report names the
observed number; it does not choose.

### 5.1 Construction cost sample

`03b` writes one construction cost sample per pass:

```text
<run_dir>/03b-construct-task-definitions/costs.json
```

It is the raw sample behind a measured construction limit
([`a-construction.md`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#cost-budget)).
It is a run measurement, not a release file, and `05` does not read it. The
document keeps one entry per plan revision, so a re-entry does not erase the
samples a reused program produced.

| Field | Meaning |
|---|---|
| `plans` | One entry per plan revision, ordered by `plan_version`. |
| `plans[].plan_version`, `plans[].constructor_version` | The pass that produced the entry's sample. |
| `plans[].samples` | One entry per construction attempt. |
| `plans[].samples[].program_sha256` | The program the attempt ran on. |
| `plans[].samples[].target_category`, `plans[].samples[].answer_meaning` | The cell the attempt constructed. |
| `plans[].samples[].task_reasoning_step_count` | The steps the attempt asked for. |
| `plans[].samples[].candidates` | Candidate witnesses in the attempt's projection. |
| `plans[].samples[].facts` | Facts true of the witness and considered by the search. |
| `plans[].samples[].expansions` | Set intersections the cover search evaluated. |
| `plans[].samples[].rechecks` | Clue-removal validity rechecks for the accepted chain. |

A re-entry into the same plan merges by
`(program_sha256, target_category, answer_meaning, task_reasoning_step_count)`:
a recomputed cell replaces its row, and a reused cell keeps the earlier row. A
new plan version appends a new entry. A legacy top-level
`plan_version`/`constructor_version`/`samples` document is migrated on read.

The measurement pass records the sample from a real run, computes the
`max`/`p50`/`p90`/`p99` distribution of each column, and updates the four
construction entries in the scope's `scope-constants.yaml` in one policy
revision. A sample with fewer than 50 programs is a dry run and does not move a
constant.

## 6. What this does not prove

- That a measured limit is the right policy. The distribution makes the choice
  auditable; the owner still accepts it.
- That the timing table is complete for programs that never reached `02b`.
- That a yield sample is representative beyond the recorded pool and seed.
- That a construction limit is safe for a larger graph. A new pool is a new
  measurement and a new policy revision.
