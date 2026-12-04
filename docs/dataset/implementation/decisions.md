# Dataset implementation decisions

**Status:** active, 2026-11-21.

Implementation decisions that span pipeline stages of the dataset generator, in
ADR format ([`../../docs-conventions.md`](../../docs-conventions.md)). A
decision here shapes more than one pipeline stage: the implementation language,
artifact storage, the run model, unit identity, sharding, concurrency, and
process lifetime. Requirements-level decisions are in
[`../requirements/decisions.md`](../requirements/decisions.md); decisions scoped
to one pipeline stage or module are in that step doc's `## Local decisions` or
module `decisions.md`. The decision prefix is `DS-ADR-`.

The entries are grouped: project scope, language and storage, and the run model.
The grouping is editorial; the numbers are the citation keys and never change
meaning.

---

## DS-ADR-01 — P0/P1/P2 are implementation order, not task labels

- **Status:** accepted (2026-10-21); corrected (2026-10-21).
- **Context:** Priorities on requirements and generation inputs were being
  converted into a task priority. That made the release table carry a label with
  no product meaning and made the same task change priority depending on which
  inputs happened to be used.
- **Decision:** P0/P1/P2 describe the order in which requirements and generation
  inputs are implemented. A task is never labelled P0, P1, or P2. A release is
  defined by the generator scope that produced it; later releases add tasks from
  later scopes. Coverage and balance are checked against the values implemented
  by that release. A value deferred to a later scope is not a gap in the current
  release. No release column records implementation priority.
- **Consequences:** The release table has no `task_priority` column. Six or more
  task reasoning steps and P2 inputs belong to later implementation scope, not
  to a task label. The first benchmark release implements the P0 scope; later
  releases add P1 and P2 values.

## DS-ADR-02 — Go is the default implementation language

- **Status:** accepted (2026-10-21).
- **Context:** The dataset generator is mostly file, graph, coverage, and export
  work. Python is required only where CadQuery/OCP or Python semantics are
  involved. Mixing languages without a boundary would duplicate models and make
  the generator harder to operate.
- **Decision:** Go is the default for all dataset implementation work. Python is
  allowed only for work that requires the Python runtime or a Python-only
  library: CadQuery/OCP execution, Python AST or tokenizer work, and canonical
  Python program normalization. The CLI, orchestration, manifests, graph
  assembly, task enumeration, prompt and choice rendering, task quota planning,
  validation, and export are Go. The boundary is defined in
  `implementation/python-and-golang.md`; the declared libraries and toolchains
  are in `implementation/stacks.md`.
- **Consequences:** The Go entry point invokes Python workers through typed,
  versioned artifacts. Go code does not import CadQuery or OCP. Python code does
  not own release state. New Python code outside the allowed list needs a
  decision.

## DS-ADR-03 — Bulk artifacts are columnar

- **Status:** accepted (2026-10-21).
- **Context:** Per-row JSON parsing and serialization dominated CPU time, and
  row-oriented JSON artifacts add IO. Most dataset artifacts have many rows with
  a stable schema.
- **Decision:** Parquet is the default for artifacts with many rows. Use typed
  nested structs and lists for schemas that are known. Do not store bulk
  artifacts as JSONL or as one JSON string per row. JSON is limited to small
  control documents and opaque versioned payloads that cannot be typed. JSONL is
  an optional inspection export, never part of a pipeline stage or release
  contract. Rejections use `failures.parquet`; the release table remains
  `release.parquet`.
- **Consequences:** Pipeline stages exchange columnar tables, not JSON rows.
  Large tables are partitioned by program family or release where useful. The
  release artifacts are `release.parquet`, `failures.parquet`, `manifest.json`,
  `dataset-card.md`, and the review ledgers. Schema versions are recorded in
  Parquet metadata and the manifest.

## DS-ADR-04 — The CAD graph is an immutable Parquet artifact, not a relational table

- **Status:** accepted (2026-11-20).
- **Context:** `DS-ADR-03` makes Parquet the default for many-row artifacts, and
  `implementation/pipeline/extraction/graph-persistence.md` defines the graph as
  three Parquet tables. The open question is whether the graph should instead
  live in a relational database, where foreign keys and joins are native. The
  access pattern answers it. The graph is written once per program and never
  mutated, it is read one program at a time, and the interesting queries are
  traversals over one program's edges rather than joins across programs. A
  relational store would therefore add a server, a DDL copy of the schema, and a
  second writer without removing the cost that dominates a read: hydrating rows
  into program objects. Measured on
  `runs/current_cadevolve1000_10k_regen_20260613`, 1,000 programs produce
  677,937 nodes, 20,135,608 relations, and 10,205,884 measurements. The Parquet
  holding them is 163 MB; the same graph as JSON text is 6.7 GB, a 41× ratio
  driven by repeated relation keys. Reading the heaviest 100-program shard
  through the current JSON-in-Parquet path takes 21.0 s wall and 5.8 GB peak
  RSS, almost all of it in `json.loads`; the same rows as three typed tables
  scan in 0.37 s at 562 MB, a 57× difference. `tools/bench_graph_columnar.py`
  reproduces both numbers. **Stale (2026-11-25):** these figures predate the
  UUID endpoint columns of `DS-ADR-05`. Twenty million relation rows carry 48
  bytes of UUID each, so the declared schema cannot produce 163 MB of tables;
  the measurement was taken on a layout with compact integer node ids. The
  figures are not a size budget for the current artifact, and are re-measured
  before they are quoted.
- **Decision:** The CAD graph is stored only as the Parquet tables in
  `graph-persistence.md`. No relational database is the graph store, and
  Postgres is rejected for it. Referential integrity stays a builder invariant
  and a validation gate, not a database constraint. If a relational database is
  added, it owns control-plane state only: the run registry, manifests,
  tolerance policy, target ledger, failures, and job queue. This decision does
  not choose an analytics store. DuckDB over the Parquet files is the default
  for ad-hoc SQL because it adds no service. ClickHouse is not adopted, and
  would need its own decision backed by a measured scan workload.
- **Consequences:** `03` reads one program's graph by `program_id`, and the
  physical partition layout stays an artifact concern in `artifacts.md`. The
  graph artifact remains the single source of truth, so no schema is duplicated
  as DDL and the artifact has exactly one writer. A relational store cannot be
  introduced on the graph path without superseding this decision. The ClickHouse
  column type mapping in `graph-persistence.md` is a compatibility note for a
  hypothetical loader, not a deployment commitment.

## DS-ADR-05 — UUID columns are written by Go and never rewritten by Polars

- **Status:** accepted (2026-11-20), corrected (2026-11-20).
- **Context:** The graph artifact stores graph-local IDs as the native UUID
  logical type, and Python also reads these tables. The two Python readers
  behave differently. Polars has no UUID data type at all: `pola-rs/polars#7175`
  has been open since February 2023 and is labelled `needs decision` as of
  August 2026, and Polars 2.1.0 has no UUID type. Verified on Polars 1.41.0: a
  UUID column reads as `Binary`, and writing it back produces `optional binary`
  in the Parquet schema, so the write drops both the `FIXED_LEN_BYTE_ARRAY(16)`
  physical column type and the UUID logical type, with no error and no change to
  the values. PyArrow does not have this problem. `pq.read_table` returns
  `extension<arrow.uuid>` from a `parquet-go` file that carries no
  `ARROW:schema` metadata, so the Parquet logical type is sufficient.
  `pq.read_schema` dropped extension types on PyArrow 24.0.0 and earlier
  (`apache/arrow#48254`), which the project no longer runs: `pyproject.toml`
  requires `pyarrow>=25.0`, the release that fixed it.
- **Decision:** UUID columns are written by Go and read by Go. A Python stage
  reads them with PyArrow and gets `pa.uuid()`, from the schema or the table. No
  Python stage rewrites a graph table, and no Polars job is on the graph path.
- **Consequences:** `02b` may emit UUID columns from PyArrow and `02c` reads
  them unchanged. A Polars round-trip of a graph table is a defect even when the
  values are correct, because both the physical type and the logical type are
  lost. A test that compares values will not catch it; the check must compare
  the Parquet schema. The Polars limitation is upstream and tracked, not
  something the graph contract works around.

## DS-ADR-06 — A run is incremental and resumable per unit

- **Status:** accepted (2026-11-21).
- **Context:** `05` validate and export release said atomic directory
  replacement was the run-level execution contract, but no such document
  existed. `graph-persistence.md` required the tolerance policy to live in the
  run manifest, and `failure-record.md` said the run manifest records versions,
  but `artifacts.md` had no run-manifest row. `02b` execute CadQuery defined a
  cache key without a cache location, a lookup rule, or a resume rule. The cost
  is not theoretical: with 1,500 active programs, 30 seconds per execution, and
  about 20,000 relations per program, an interrupted run without resume
  recomputes hours of work. The alternative was a per-unit JSON checkpoint, but
  `DS-ADR-04` measured JSON text at 41x the Parquet size and 57x the read time
  for the CAD graph. A JSON progress file per unit would repeat that mistake at
  a smaller scale.
- **Decision:** A run is one durable directory with a `run.json` manifest that
  records `run_id`, generator and component versions, policy file hashes, and
  the run-level `TolerancePolicy`. New runs are allocated as
  `<runs_root>/run<NNNN>`, zero-padded to four digits; the number is local and
  excluded from `run_id`. A rerun with the same `run_id` reuses the lowest
  matching directory unless `--new-run` is given. Each pipeline stage commits
  immutable Parquet parts as units complete; the part is the unit's completion
  marker, and resume reads the committed parts and skips completed units. A unit
  is flushed when it completes, or at most every 30 seconds, asynchronously
  through one writer per pipeline stage; a sharded stage flushes its shard at
  the interval or `--flush-rows`, not per unit (`DS-ADR-10`). A completed unit
  is not recomputed unless it is forced. A forced recompute must be
  byte-identical; a difference is a defect. Bulk state is Parquet; JSON is
  limited to the run manifest, pipeline stage completion markers, the deficit
  ledger, and other small or rare control documents. The contract also owns the
  shared cache, the run lock, the command-line interface, the exit codes, and
  partial-run cleanup.
- **Consequences:** A partial run is readable and resumable; a crash loses only
  the units still in the writer queue. A changed input, component version, or
  policy is a new run directory, not an edit. A corrupt part is an integrity
  error with an explicit `--force` recovery, not a silent recompute. Downstream
  identity includes the upstream part hashes, so a changed program invalidates
  only that program's downstream units. The run manifest and pipeline stage
  completion markers are artifacts in `artifacts.md`; the full contract is
  `implementation/run-contract.md`.

## DS-ADR-07 — Unit identity is content; the plan is a work list

- **Status:** accepted (2026-11-21).
- **Context:** `run-contract.md` put the `03a` plan part hash in every `03b`
  unit identity and the `03b` part hash in every `04` unit identity. A plan
  revision therefore changed every identity, while `03a`/`03b` promised that
  accepted definitions survive a replan and `03b` skipped their `task_id`s. The
  two rules contradicted each other: one rebuilt all 10,000 definitions and
  prompts on every fast-loop replan, the other appended rows under a stale
  identity. The same mistake appeared at smaller scale in `01c`/`01d`, where a
  batch part hash named a per-program identity, and in one-row Parquet parts for
  cheap per-program units.
- **Decision:** A unit identity covers the inputs that determine its rows.
  Scheduling inputs — plan targets, plan version, target ledger, family
  assignment — are not identity. For `03b` and `04` the unit is a task and
  identity is row-level; a later revision appends a shard part with a sequence
  suffix (`shard-<nn>-<sequence>-<sha256>.parquet`) and resume deduplicates by
  `task_id` with a matching content hash. `01d` is keyed by
  `raw_program_sha256`, `02a` by `program_sha256`, and neither by a batch part
  hash. `01d` and `02a` batch many programs per part because a unit is
  milliseconds; `02b` writes one part per program because a unit is an
  execution, and `02c` shards its graph tables (`DS-ADR-08`).
- **Consequences:** A replan changes the work list and nothing else, so the fast
  loop is actually cheap. An appended row never rewrites an accepted one. A
  changed graph invalidates that program's downstream units, not every unit of
  `03b`. A batched part can lose at most a batch of cheap work on a crash. The
  cost is a sequence suffix in the part name and a row-level dedupe step on
  resume.

## DS-ADR-08 — The run journal is fixed shards, not one file per unit or per stage

- **Status:** accepted (2026-11-21).
- **Context:** The run contract wrote one Parquet part per unit. For 1,500
  programs that is 1,500 files per program stage and 4,500 files for the
  three-table graph, about 9,000 files per run, each with footer and page
  overhead. The graph is 163 KB per program, so a per-program part is mostly
  metadata. One file per stage is not an option either: Parquet is immutable, a
  run is 12.5 hours of execution, and rewriting a 245 MB graph file on every
  flush is O(n²). Batching by flush time is also wrong: the part boundaries
  would depend on machine speed, which contradicts the byte-identical rerun
  rule.
- **Decision:** A part is a fixed shard: a unit belongs to
  `sha256(pass_key) mod journal_shard_count` (default 16), so membership is a
  function of the key and the run-level count. A shard is written as an
  incomplete part at the flush interval and replaced by the complete shard.
  `02b` keeps one unit per part because a unit is 30 seconds. `01d`, `02a`,
  `02c`, `03b`, and `04` shard. A shard's rows carry the unit key and content
  identity, and downstream identity uses the unit identity, never the shard
  hash.
- **Consequences:** A 1,500-program run writes about 16 parts per stage instead
  of 1,500, and the graph writes 16 directories instead of 4,500 files. A crash
  loses at most the unflushed rows of a shard; `02b` still loses at most one
  execution. A shard rewrite on recompute is 16 MB for the graph, not 245 MB.
  The shard count is part of `run_id`, so a different layout is a new run.

## DS-ADR-09 — A unit failure never fails its shard

- **Status:** accepted (2026-11-21).
- **Context:** Sharding introduced a container that holds many units. If the
  writer treated the shard as a transaction, one rejected program or task would
  discard the successful units in the shard, and a single bad program could
  block a hundred others. The failure record already makes a rejection data, but
  the persistence rule did not say what happens to the siblings.
- **Decision:** A shard is a container, not a transaction. A rejected unit
  writes a failure row and no success row; the writer continues and commits the
  shard. A unit that crashes a worker becomes a failure tombstone; the worker is
  replaced. A shard with no successful rows is not written, and its failure rows
  are the completion marker. Resume reads success and failure parts together, so
  a failed unit is not retried and a successful sibling is not recomputed. A
  corrupt shard is the only failure that spans units, and its blast radius is
  that shard.
- **Consequences:** One program cannot fail its shard, its batch, or the run.
  The failure partition is the only per-unit negative state, and it is already
  the R-19 record. A corrupt shard is an integrity error with `--force`
  recovery, not a data condition.

## DS-ADR-10 — Concurrency is a bound per pipeline stage, not one global worker count

- **Status:** accepted (2026-11-21).
- **Context:** Concurrency rules were spread across `python-and-golang.md`,
  `run-contract.md#43-async-writer`, and `EX-22`/`DS-ADR-08`/`DS-ADR-09`.
  `--jobs` defaulted to `02b`'s memory formula and applied it to every pipeline
  stage, so a memory-limited host throttled cheap CPU pipeline stages to the
  number of CadQuery children it could hold. `run-contract.md#43-async-writer`
  also said the writer flushes on the unit boundary, while
  `run-contract.md#42-flush-rule` and `DS-ADR-08` flush a sharded part at the
  interval; per-unit flushes would rewrite a 16 MB shard for every program and
  reintroduce the cost `DS-ADR-08` removed. The pass was a program, but the
  shard is the persistence container, and the two were not tied together.
- **Decision:** A pass is the scheduling group; for a sharded pipeline stage
  (`01d`, `02a`–`02c`, `03b`, `04`) it is one shard. The orchestrator runs at
  most `--jobs` logic passes, `--jobs` defaults to the host's logical CPU count,
  a sharded pipeline stage is also capped by `journal_shard_count`, and `02b`
  adds the memory cap and its own child bound, `--cadquery-jobs` (default
  `--jobs`). The writer commits at a pipeline stage's flush trigger:
  a one-unit-per-part pipeline stage (`02b`) at the unit boundary, a sharded
  pipeline stage at `--flush-interval` or `--flush-rows`, never per unit. A
  complete part is written in a pipeline stage's stable sort order; an
  intermediate flush may be in completion order. Cache writes are hardlinks
  when possible, otherwise copies off the writer's critical path. `SIGINT`
  waits for in-flight units up to their timeout (`DS-ADR-12`).
- **Consequences:** Cheap pipeline stages no longer inherit `02b`'s memory cap.
  The shard count is both a persistence and a concurrency knob; raising it for
  more concurrency changes `run_id`. One pass owner per shard removes
  cross-worker write coordination. A CadQuery child saturates a core, so the
  separate `--cadquery-jobs` bound lets the cheap Go stages use more workers
  without multiplying OCP processes. The per-unit flush is limited to `02b`, so
  a sharded pipeline stage does not reintroduce the O(n²) shard rewrite. The
  complete-shard sort keeps byte-identical final parts; an intermediate part
  may differ, which the contract already allows because the complete part
  replaces it.

## DS-ADR-11 — Pipeline stage 02 fuses 02a, 02b, and 02c per program within a shard

- **Status:** accepted (2026-11-21).
- **Context:** `pipeline/02-execute-cadquery-and-build-graph.md` said "each
  program runs `02a → 02b → 02c` in order; different programs run in parallel",
  while `run-contract.md` gave each sub-step its own directory, `stage.json`,
  and CLI stem, which reads as three global barriers. The reader could not tell
  whether pipeline stage 02 was one fused pipeline or three sequential
  pipeline stages, and the concurrency answer differs.
- **Decision:** Pipeline stage 02 is one fused pipeline. A shard pass processes
  its programs one at a time in stable `program_sha256` order; each program
  runs `02a`, then `02b`, then `02c`, before the next program starts. The
  per-sub-step directories, parts, and `stage.json` markers remain for resume:
  a sub-step marker is written when every shard has finished that sub-step, and
  a default resume skips `02a` for a program whose `02a` is complete. `02b`
  forks one child at a time per active shard.
- **Consequences:** A program's text, AST, and runtime result stay hot across
  the three sub-steps. The number of concurrent `02b` children is the number
  of active shards, not the number of programs. The tail is the slowest shard,
  not the slowest program; with many programs per shard the difference is
  small. A shard's sub-step outputs have one producer, so the writer needs no
  cross-worker merge for the shard.

## DS-ADR-12 — SIGINT drains in-flight units before exit

- **Status:** accepted (2026-11-21).
- **Context:** `run-contract.md#43-async-writer` said "stops scheduling new
  units, drains the queue", but a producer could push after the drain, and the
  text did not say whether an in-flight child or worker was waited for or
  killed. That is a lost-work or hung-process ambiguity.
- **Decision:** On `SIGINT`, the orchestrator stops scheduling new passes, lets
  each in-flight unit finish up to the flush interval (30 seconds), or the
  unit's execution timeout for `02b`, then kills any remaining child or worker.
  It closes the queue, drains it, commits the last parts, writes that pipeline
  stage's completion marker only when every unit is done, releases the run lock,
  and exits 130. A second `SIGINT` cancels the wait and exits 130 after
  committing what is already queued.
- **Consequences:** Ctrl-C can take up to 30 seconds but loses no completed
  work. A second Ctrl-C is immediate. A crash still loses only the units in the
  queue or in flight; the committed parts are valid.

## DS-ADR-13 — The worker protocol is a checked-in JSON Schema with generated Go structs

- **Status:** accepted (2026-11-21).
- **Context:** The Go orchestrator and the Python worker exchange small JSON
  control documents over standard input and standard output. Before this
  decision, each side hand-wrote the envelope, and the per-pipeline-stage
  payloads were free-form dicts; nothing checked that the two definitions
  agreed. The boundary is not HTTP, so an OpenAPI document would describe a
  transport the worker does not use.
- **Decision:** The JSON Schema files under `contracts/worker/v1/` are the
  language-neutral contract for the worker protocol. Pydantic classes in
  `generator/python/cadqa_dataset_generator/contracts.py` are the executable
  authoring form, and `tools/contracts/export_worker_schemas.py` exports the
  schemas deterministically. Go structs are generated from the schema by
  `go-jsonschema`, pinned in `generator/internal/shared/generate.go`, and
  checked in. The envelope stays hand-written on both sides; the
  per-pipeline-stage payloads are generated. `WORKER_PROTOCOL_VERSION` in Python
  and `WorkerProtocolVersion` in Go are checked on the ready document, every
  response, and `--list-stages`. `tools/ci_cd/check-worker-contracts` runs in
  pre-commit when the contract files change; it exports with `--check`,
  regenerates the Go structs, and fails on a diff. A breaking wire change is a
  new `contracts/worker/v2/` directory and a protocol version bump; additive
  fields stay in `v1`.
- **Consequences:** One definition per document, so a change that is not
  exported or regenerated fails a check instead of drifting silently. Go structs
  are generated, not hand-maintained, while Python keeps Pydantic validation.
  The contract is JSON, not Parquet; bulk data remains Parquet (`DS-ADR-03`). No
  OpenAPI or HTTP dependency is added. A new pipeline stage contract is a schema
  file, an exporter entry, a Go generation line, and a fixture; models are still
  derived one pipeline stage at a time.

## DS-ADR-14 — A pipeline stage holds one program by column and by handle

- **Status:** accepted (2026-11-25).
- **Context:** `02c` assembles one program's graph in parallel with the other
  programs, and `03b` reads one program's rows to evaluate clues. Both
  materialize the same three tables. A hydrated row object holds two or three
  `uuid.UUID` endpoints at 16 bytes each, repeated once per reference, plus a
  string header and a slice header for each evidence field. The distinct
  identity set of one program is a few hundred values, so most of those bytes
  are repeated identity and per-row headers rather than information. None of it
  is visible outside the process.
- **Decision:** A pipeline stage that assembles or traverses one program's graph
  works on columns, not on a slice of row objects. It keeps one handle table per
  program (`node_id` to a dense index), stores adjacency as CSR (`offsets` plus
  `neighbours`), and produces `uuid.UUID` only when writing Parquet or when a
  boundary type requires an id. The representation is internal: it changes no
  artifact, no schema, and no `graph_schema_version`. `uuid.UUID` remains the
  persisted identity (`DS-ADR-05`).
- **Consequences:** The per-program working set is a few dense arrays instead of
  tens of thousands of row objects, and a traversal is an offset lookup instead
  of a map hash over 16 bytes. No compact integer identity enters the artifact:
  a per-state integer key would need a deterministic assignment, a lookup table
  in every reader, and would compete with the identity `DS-ADR-05` defines, in
  exchange for about one byte per row over Parquet's native dictionary encoding.

## DS-ADR-15 — Run wall time is CadQuery execution, not graph work

- **Status:** accepted (2026-11-25).
- **Context:** A run computes one CadQuery execution per program in `02b`, under
  a 30-second timeout and one child per active shard
  ([`02b-execute-cadquery.md#execution-boundary`](pipeline/02b-execute-cadquery.md#execution-boundary)).
  Concurrency is the minimum of `--jobs`, `journal_shard_count`, and
  `floor(available_memory / (memory_limit_bytes + worker_resident_bytes))`
  ([`run-contract.md#45-concurrency`](run-contract.md#45-concurrency)). For
  1,000 programs at the 30-second timeout and 16 active children the bound is
  about 31 minutes; 1,500 programs is about 47 minutes; a host that admits 6
  children takes about 83 minutes for 1,000 programs and 2.1 hours for 1,500.
  `02c`, `03a`–`05` are not about a minute. Measured 2026-11-29 on
  `w5-plan-full-pool/run0002` (1,500 selected, `--jobs 4`): `02c` 227.2 s,
  `03a` 60.2 s, `03b` 384.8 s for 8,250 definitions, and the `03c`
  controller re-entry 420.1 s for no new rows. Measured 2026-12-01 on the
  task-balancing measurement run with `02b` warm (1,475 units reused):
  `03a` 58.7 s plus about 65 s for the replan, `03b` four passes
  210.1 + 109.8 + 18.0 + 99.4 s for 107 definitions, and the whole run
  13.5 minutes. The construction search, not graph work, is the second
  wall-time owner. `02b` executes the
  selected CadQuery programs, so no generator change can shorten an execution;
  the only levers are concurrency, the per-child limit, and the cache. The typed
  graph, the UUID logical type, dictionary encoding, and the column handles of
  `DS-ADR-14` serve correctness, determinism, artifact size, and scan cost. They
  do not move run wall time materially.
- **Decision:** Run wall time is bounded by
  `N_programs × (t_02a + t_02b + t_02c) / concurrency` before `02b` is cached,
  and by the construction search after it. `02b` owns the cold execution; `03b`
  owns the replan. A change to `02c`, `03b`, `04`, `05`, the graph schema, an ID
  width, or an in-process graph representation is not justified by `02b`
  execution. Once `02b` is cached, `03a`–`05` are the whole cost of a
  replan, and a change there is justified when it cites a measured
  improvement. The replan budget is under 2 minutes warm; the fill budget is
  about 20–30 minutes of construction CPU for 10,000 tasks plus `02b`. A
  performance proposal names the bound it moves, the unit, and the measured or
  derived number. A proposal that does not is moot: raise it to the owner as a
  question; do not implement it. Optimizing `02b` is scheduling only —
  concurrency, `journal_shard_count`, the per-child limit, and the cache hit
  rate — and a changed per-child limit is a new execution environment and a new
  `02b` cache key.
- **Consequences:** Agents cite this decision and raise a graph-representation
  or ID-width performance concern to the owner instead of implementing it. A
  replan that re-searches the same question or re-censuses the pool is a defect
  against the 2-minute budget; the search memo and the census cache are the
  changes that move it
  ([`03b-construct-task-definitions/d-fill-scheduler.md#search-memo`](pipeline/03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md#search-memo)).
  Capacity planning reads the documented constants; the bound above is
  arithmetic from the timeout and the admission rule, not a benchmark. The
  dataset generator's optimization work is the cache and resume rule
  (`DS-ADR-06`, `DS-ADR-08`), the concurrency bound per pipeline stage
  (`DS-ADR-10`), the fused `02a`–`02c` pass (`DS-ADR-11`), and the replan path.
  The admission rule's `available_memory` input is `[missing]` a definition and
  has no reserve for the orchestrator; that is a scheduling gap, not a reason to
  change the graph.
- **Update 2026-11-28 — the `02c` estimate is measured.** The `P0-W3b` full pool
  measured `02c` at 1,052,885 ms for 1,311 graphs, about 17.5 minutes on one
  goroutine, not "about a minute". The `02c` pipeline stage is ~1.0 core: 312 s
  of that is the whole-graph canonical JSON hash, measured at 30 ms per MB over
  10.4 GB of JSON, and the rest is assembly, shard sort, write, and cache store.
  That pipeline stage also ran below the concurrency its own contract states
  ([`02c-build-cad-graph.md#language-and-parallelism`](pipeline/02c-build-cad-graph.md#language-and-parallelism)
  and [`run-contract.md#45-concurrency`](run-contract.md#45-concurrency), up to
  `min(--jobs, journal_shard_count)` passes). Bringing `02c` to that stated
  concurrency and removing the per-program scratch write, cache copy, and
  read-back is a **conformance fix**, not a performance proposal under this
  decision: it changes no graph row and no graph contract. The graph
  representation, ID width, and schema remain out of scope for run wall time.
  The artifact hash was measured and replaced separately, because replacing it
  alters every recorded `graph_artifact_sha256`
  ([`DS-ADR-27`](#ds-adr-27--the-graph-artifact-hash-is-a-versioned-typed-stream-not-canonical-json),
  2026-11-30).

## DS-ADR-16 — The external benchmark program set is a pinned external input, not a pipeline stage

- **Status:** accepted (2026-11-25); the P0 check and blocking rule are
  superseded by `DS-ADR-19` (2026-11-27), which moves the overlap check to P1.
- **Context:** `05` checks that no transfer-benchmark program appears in
  training or evaluation (R-16) and records the benchmark identity, but no
  artifact or pipeline stage supplied the program set. The set cannot come from
  `01` external dataset ETL: it is an evaluation target, not a training support
  dataset, and its normalization must match the release's `01d` output or the
  exact-text comparison is meaningless. The P1 same-CAD-model check needs AST
  normalization and a CadQuery shape hash, which `05` (Go) cannot compute.
- **Decision:** The external benchmark program set is a Parquet artifact written
  by the release author, one row per program in the declared benchmark split,
  typed as `ExternalBenchmarkProgramSet`. It carries canonical text and
  `program_sha256` from the pinned `01d` normalization and, at P1, the
  AST-normalized hash and final shape hash from the `02a`/`02b` extraction. It
  is not a pipeline stage output and is not committed. The run manifest pins its
  path, name, revision, split, and file hash; the release manifest records the
  identity fields as validation provenance. The P0 overlap check compares
  `program_sha256` and blocks the export. The P1 same-CAD-model comparison (PRD
  Q7 Option B) reads the CAD graph and the runtime extraction, so it is a
  separate P1 audit, not a `05` check; the set carries the reference-side
  `ast_normalized_sha256` and `final_shape_hash` for it. A P0 miss blocks export
  and is never accepted into `known_misses`. The benchmark fields are excluded
  from `release_id` and included in `run_id`.
- **Consequences:** `05` runs no CadQuery and needs no Python worker. The P1
  audit reads the release graph and the set's precomputed reference hashes, so
  it does not re-execute the benchmark. The release author owns split
  completeness and the normalization-version match, which `05` audits by hash
  and version. Re-running a generation with a different benchmark set produces
  the same `release_id` and a different `run_id`, which is the intended split
  between release identity and run identity.

## DS-ADR-17 — A failure record carries a disposition, not only a reason

- **Status:** accepted (2026-11-25).
- **Context:** Every rejection was equally legitimate. The reason code said what
  rule failed, but not whether the contract intended the rejection at the
  declared scope, the program was invalid, or the generator failed on a
  supported construct. `CompletenessDisposition` classifies a missing graph row
  on an accepted graph, not a rejected program, so a scope exclusion and an
  extractor gap were indistinguishable in `failures.parquet` and in the
  reconciliation counts.
- **Decision:** The failure record gains a typed `FailureDisposition` column
  with the closed set `by_design`, `corpus_defect`, and `extractor_gap`. Each
  rejecting pipeline stage's closed reason set names the disposition its
  reasons carry, so the disposition is a function of
  `(pipeline_stage, reason_code)` and is not part of the dedupe key. A merge
  requires the column to agree, like every other non-key column. `05` counts the
  rejections at each reconciliation step by disposition and records the counts
  in the manifest. The decision is recorded in
  [`failure-record.md`](failure-record.md#failure-disposition); the reason
  mappings are in each pipeline stage's owner document, led by
  [`extraction/validation.md`](pipeline/extraction/validation.md#ast-validation).
- **Consequences:** A clean run records no `extractor_gap`; a `by_design`
  rejection is scope attrition and is not a defect. The column adds no artifact
  and no run state: it is one enum in every failure partition and in
  `failures.parquet`, and it is derived from the reason rather than authored.
  A new reason without a disposition is a contract gap, and a reason whose
  disposition changes is a contract change, not a runtime choice. The Go
  `FailureRecord` struct, its validation, its merge comparison, and its Parquet
  round trip carry the column; no second reason list is introduced.

## DS-ADR-18 — The task reasoning step support table is a run artifact, not a release file

- **Status:** accepted (2026-11-27).
- **Context:** `MC-70` found five support files with no producer and two row
  schemas: [`task-step-support.md`](task-step-support.md#the-produced-table)
  carried `supported`, `implementation_scope`, and `reason_code`, while the `05`
  typed model carried only `{Dimension, Value}`. The release contract listed
  `support/` as a required artifact, yet the table is derived over coverage
  fixtures and exists to judge the release, not to be shipped with it. The five
  files encoded the dimension in the filename, which is why they had five
  schemas and five hashes. The release table is one row per task; the support
  table is one row per dimension value and task reasoning step count, so the two
  cannot share a Parquet schema.
- **Decision:** One Parquet table at
  `<run>/03a-allocate-task-quotas/support/support.parquet`, one row per
  `(dimension, dimension_value, task_reasoning_step_count)`, carrying
  `supported`, `implementation_scope`, `reason_code`, and
  `witness_program_sha256`. `03a` writes it and records `support_table_sha256`
  in the plan; `05` reads it, requires the hash and schema version to match the
  plan, and records them in the manifest. It is not copied into the release.
  Every coverage and balance row carries `supported_cell` and `reason_code`, so
  the per-cell result, not the matrix, is what the release publishes. The
  reviewed expected table stays `pipeline/testing/support-table.json`. The table
  carries no target, quota, or task count.
- **Consequences:** `MC-70` is resolved by deleting the five-file release copy,
  not by defining five files. The row schema in `task-step-support.md` is the
  one schema; the `{Dimension, Value}` schema is removed. A changed support
  table changes the plan hash, so a stale plan cannot be checked against a new
  table. A `balance.yaml` target naming an unsupported cell is a policy error. A
  fixture without an accepted graph fails `03a` rather than reading as
  unsupported. The P0-W2 end-to-end support assertion moves to P0-W5, where the
  derivation and fixtures exist.

## DS-ADR-19 — The transfer overlap check is P1, not P0

- **Status:** accepted (2026-11-27); amended 2026-12-01: the
  `--external-benchmark*` flags are optional at every scope. The P1 release
  gate requires no benchmark set, because `05` reads none at P1 and the
  same-CAD-model audit is a separate P1 audit (`DS-ADR-16`). A supplied set is
  still validated, hashed, and recorded as provenance.
- **Context:** PRD R-16 is P1, and the plan defers the
  `ExternalBenchmarkProgramSet` to `P1-W2`, but `DS-ADR-16` made the exact-text
  overlap a blocking P0 check and the run contract required
  `--external-benchmark` whenever `05` ran. Every P0 export therefore needed a
  P1 artifact, and the P0-W2 skeleton could not run `05` at all.
- **Decision:** P0 runs no transfer overlap check and reads no benchmark set.
  The benchmark set, the exact-text overlap, and the same-CAD-model audit are
  one P1 deliverable. `external_benchmark` is nullable in `run.json`, and the
  `--external-benchmark*` flags are optional: a run that supplies them records
  the identity, a run that omits them records null fields, and no run is
  required to supply a set. The release manifest's four benchmark fields are
  null when no set is supplied. `DS-ADR-16`
  still defines the artifact's shape, pinning, and identity, but its P0 check
  and its P0 blocking rule are superseded.
- **Consequences:** No export blocks on a benchmark input, so the P0-W2
  skeleton, the first P0 release, and a P1 run that reaches `05` all run
  without a P1 artifact. The P0
  release makes no R-16 claim; R-16 is measured in the P1 release. The benchmark
  fields remain excluded from `release_id` and included in `run_id` at P1.

## DS-ADR-20 — The repository ships the prompt-only view and the grader, not the LLM model-invocation harness

- **Status:** accepted (2026-11-27).
- **Context:** `DA-2` found the P0 evaluation material, its prompt-only view,
  and the shipped scoring predicate unowned. The release contract says the
  harness passes only `prompt` and the scorer reads the answer columns,
  `DS-REQ-24` says the harness owns the system prompt and answer instruction,
  and the pre-rebuild harness was deleted with `train_and_eval/`. Leaving the
  grader to an external stack makes R-1 and R-2 claims rest on an unspecified
  comparison, while shipping the harness would put LLM model selection and
  compute modes in the dataset tree.
- **Decision:** The repository ships two evaluation artifacts and one interface.
  `generator eval prompt-only` projects the answer-free prompt columns into
  `prompt-only.parquet`. `generator eval grade` parses a harness response file
  and writes `grades.parquet` using `same_answer` as the comparison. The harness
  remains external: it owns LLM model invocation, prompts, submit tools, and the
  responses file in the shape defined by
  [`evaluation.md`](evaluation.md#3-harness-interface). LLM model-invocation
  modes, including the three harness compute modes, stay outside the dataset
  pipeline.
- **Consequences:** R-1 and R-2 get one repository-owned scoring predicate that
  construction and scoring share, and the P0 deliverable has an owner and a
  test. The prompt-only view is a serving artifact, not a release file, and it
  is excluded from `release_id`. A changed answer parse or tolerance rule is a
  grader version change; a changed LLM model loop is not. The PRD's accuracy by
  relation family and measurement scope remains unreported until the release
  carries those dimensions or a derivation exists.

## DS-ADR-21 — The absence ledger's subjects are rejections and zero-count capability cells, and they block by their own rules

- **Status:** accepted (2026-11-28).
- **Context:** `MC-90` found three incompatible statements. The release contract
  covered "a rejected or unfetchable program" and keyed a program row
  `program:<program_id>@<program_sha256>` from the failure row's `input_sha256`,
  while `01c` and [`failure-record.md`](failure-record.md#what-is-a-rejection)
  call a selected ID missing from the pinned cache an integrity error that is
  backfilled, and a `01d` rejection carries no `program_id` because
  normalization failed. The completeness-derived row was worse: the contract
  said its `disposition` is null, but the review gate blocked a row whose
  upstream `disposition` is `extractor_gap`, and no rule mapped an
  `extraction:<cell>` row to a `pipeline_stage`.
- **Decision:** The ledger has two blocking kinds and no third. A program row
  exists only for a rejection, keyed `program:<program_id>@<input_sha256>` by
  the identity and hash the rejecting pipeline stage records; a `01d` rejection,
  which precedes normalization, carries `program_id`
  `cadqaprog:<raw_program_sha256>`. A missing cache row is an integrity error
  recorded in the run manifest with the cache revision, and gets no ledger row.
  A capability row is `extraction:<cell>` with `pipeline_stage`
  `02c_build_cad_graph` and null `deficit_class`, `reason_code`, and
  `disposition`; it blocks by its existence, because it is the ledger's copy of
  the miss that
  [`extraction_capability_coverage`](pipeline/05-validate-and-export-release/release-checks.md#extraction-capability-coverage)
  already reports as `enforced`. A program or capacity row whose upstream
  `disposition` is `extractor_gap` blocks.
- **Consequences:** The ledger stays derived and unjudged: no
  `GraphCompletenessReport` disposition is mapped onto `FailureDisposition`, and
  the two enums (`contract_gap`/`unclassified` have no `FailureDisposition`
  value) never meet. A declared capability that no accepted graph realizes
  blocks at P0 through the coverage check, so it does not wait for the P1
  balance rules; when those land they add the mix constraint, not a second
  absence rule. A `01d` failure row keeps a non-null `program_id`, so the
  failure row's schema does not need a nullable program column.

## DS-ADR-22 — The derivation boundary stops at angle and vertex/straight-edge distance

- **Status:** accepted (2026-11-28).
- **Context:** `DS-REQ-39` and `DS-REQ-41` moved the P0 `angle` forms and the
  vertex/straight-edge `distance` forms from stored rows to read-time derived
  predicates, because each was an exact function of rows already in the
  artifact. The remaining measurement rows were audited against the same test.
  The candidates that are exact functions of stored rows are counts
  (`face_count`, `edge_count`, `vertex_count`, `selected_count`), effect deltas
  (`volume_change`, `topology_change`, `bounding_box_change`), straight-edge
  `length`, face `position`, and the sparse `adjacent_to` and P1
  `coplanar_with`/`coaxial_with` relations. Each is O(entities) or sparse, not
  O(pairs), so the row saving is a few percent of a program's measurements while
  the cost is a new versioned rule, evidence shape, completeness cell, and test.
  The one large remaining family is the `distance` residue over pairs with a
  face. A flat face's outward normal gives its plane, not its bounded region;
  the closest points need the ordered boundary loop and, for non-line boundary
  edges, the curve parameters, neither of which is stored.
- **Decision:** Stop at the current derivation boundary. `angle` and the
  vertex/straight-edge `distance` are derived predicates; the other stored
  measurements and relations stay as they are, including the face-involving
  `distance` residue. Do not add a face boundary-loop primitive, and do not move
  the counts, effect deltas, or other small derivations to read time in this
  scope. Storage is not a current constraint.
- **Revisit:** Only if graph storage becomes genuinely runaway. Treat that as a
  capacity decision, not a per-value purity rule: measure the row family that
  dominates, and choose the cheapest mechanism for that family (columnar
  compression and partitioning, a separate geometry store, or an on-demand
  kernel service) rather than extending the derived-predicate boundary by
  default. The answer may be a different design.
- **Consequences:** The derived-predicate set is `angle` (face-face, face-axis,
  edge-edge) and `distance` (vertex-vertex, vertex-edge, edge-edge). A later
  proposal to derive another stored value reopens this decision only with a
  measured storage trigger. The face-involving `distance` table remains the
  dominant measurement family and is the first thing to measure if the trigger
  is ever met.

## DS-ADR-23 — Implementation-scope constants are one versioned policy file

- **Status:** accepted (2026-11-28).
- **Context:** The graph limits, probe constants, construction-cost limits, and
  import measurement were each described in the contract that used them, but no
  artifact carried them. The run manifest named only `implementation_scope`. A
  reader therefore had no recorded number to read, a test could not assert the
  recorded limit, and a change to a limit was invisible to `run_id`. Copying the
  numbers into the run manifest would duplicate their home; scattering them
  through code defaults would hide a release-affecting policy in code.
- **Decision:** `generator/config/<scope>/scope-constants.yaml` is the versioned
  policy file for that implementation scope. P0's record is
  `generator/config/scope-constants.yaml`; P1's is
  `generator/config/p1/scope-constants.yaml`. It carries the graph limits, the
  probe constants, the four construction-cost limits, the import/preload
  measurement, and the distribution and pool that produced each measured number.
  The run manifest records its version and SHA-256 in
  `policy_files.scope_constants` and includes that entry in `run_id`. The file's
  `implementation_scope` must equal the manifest's. `02c`, `02b`, `03a`, and
  `03b` read the file; none recomputes a value. The per-program execution
  timings are a separate `02b` report that is excluded from the deterministic
  runtime hash, and construction yield is a devtool report on a 50–100-program
  draw. The full contract is [`scope-constants.md`](scope-constants.md).
- **Consequences:** A limit change is a policy revision and a new run, not a
  quiet code change. The distribution makes a measured limit auditable and keeps
  a provisional default visibly provisional. Timing and yield are measurements,
  not pipeline state, so they do not weaken the byte-identical rerun rule. A new
  constant is added to this file and the reader table before a pipeline stage
  reads it; a constant read from a code default is a contract defect.

## DS-ADR-24 — Only the solid state has a bounding box

- **Status:** accepted (owner, 2026-11-28).
- **Context:** The only verified extent task targets a solid state. A face and
  region box has no consumer; the face box in the *fingerprint* stays as
  identity, not as a measurement. `02b` never captured an edge box, so `02c`
  synthesized it from the chord endpoints, which is wrong for an arc and
  degenerate for a closed circular edge. The residual differential reported
  `edge_bounding_box` on every sampled program with an arc.
- **Decision:** `bounding_box` is a solid-state measurement only. Remove the
  face and region measurement rows and the edge row. The cells leave the
  must-extract capability set and the `02c` completeness rule table, the graph
  rule set moves to `cadqa-graph-rules-w8`, and the residual differential moves
  to `cadqa-graph-differential-v2` because its compared set changed. A
  construction predicate about a non-solid entity uses its containing solid
  state's diagonal as the scale.
- **Consequences:** The next `02c` pass rebuilds every graph; `02b` is unchanged
  because the face box is still in its fingerprint and the edge box was never
  captured. The residual sample can meet its bound without inventing a
  curved-edge box. A future extent clue on a non-solid entity would need a new
  decision and a runtime field.

## DS-ADR-25 — A persisted shape does not re-project the runtime capture

- **Status:** accepted (2026-11-28). `O4` of
  [`extraction-rerun-optimization.md`](../../../plans/nov/28/extraction-rerun-optimization.md)
  is a no-go.
- **Context:** `02b` derives a state's rows from the live OCC shape and discards
  the shape when the child exits. The plan proposed persisting each state's
  BREP, compressed, under an execution key that excludes the extractor version,
  and re-deriving the shape-derived tables without executing the program. The
  cost side was measured: a final state is 29-577 KB raw, 3.8-51.8 KB at
  zstd-19, with 5-29 ms write and 1.2-13 ms read. The determinism check was byte
  equality of the shape-derived tables on the `P0-W3a` slice.
- **Decision:** Do not persist a per-state shape as a `02b` capture input and do
  not add a BREP re-projection path. The measured round-trip is not
  byte-identical. On the full 100-program slice, 99 programs passed the AST
  extractor and 95 executed and re-projected; 85 of the 95 produced at least one
  different table, and only 10 matched the executed capture. Per table,
  `runtime_pair_distances` differed in 72 programs, `runtime_states` in 52,
  `runtime_effects` in 45, `runtime_regions` in 39, `runtime_point_probes` in
  22, and `runtime_entities` and `runtime_topology` in 18 each. One further
  program failed re-projection outright: the boolean difference that produces
  its region solid produced no solid from the read-back shapes. The reproduction
  is the devtool in
  [`devtools/brep-projection.md`](devtools/brep-projection.md).
- **Why:** The read-back is not the same shape to the capture. `Volume()` and
  `Center()` drift at the 1e-9 rounding quantum; a point-probe draw can move by
  tens of millimetres because the read-back reorders faces and the seeded draw
  selects a different one; pair distances differ in the last bit (0 against
  4.8e-8). Cost was never the objection: the full slice wrote 1,306 state BREPs,
  30.3 MB raw and 6.18 MB at zstd-19, and a clean 5-program run wrote 69 state
  BREPs (1.56 MB raw, 0.30 MB compressed) in 75 ms of write and 38 ms of read.
  The full-slice timing totals are an upper bound: another extraction ran
  concurrently. The plan pre-committed that a float change on read stops the
  approach, and the determinism contract is byte equality, not tolerance
  equality.
- **Consequences:** An extraction revision that changes a shape-derived table is
  a full execution pass. `O2` bounds it to one certification pass per revision,
  with the 100-program slice as the iteration pass. `O6`, the capture-family
  version vector, is the remaining invalidation lever, and it is weak: CadQuery
  selectors are in 59.0% of programs, profiles 88.5%, and state operations and
  workplanes 100%. A future shape cache would need a canonical shape
  normalization and a tolerance rule, each a determinism-contract change; that
  is a new decision, not a revival of `O4`. The BREP sizes and read/write times
  remain a measured fact in the plan; they are not a cache contract.

## DS-ADR-26 — `04` composes the reference phrase, it does not template it

- **Status:** accepted (2026-11-29). Resolves `B10` of
  [`first-dataset-bugs-review.md`](../../../plans/nov/29/first-dataset-bugs-review.md).
- **Context:** The prompt-copy rule put every LLM-facing string in
  `prompts.yaml`, and a review of run0007 found two escapes: `04` built a
  reference phrase as `determiner + noun + " facing " + axis`, and `03b` had an
  unused second prose builder. A reference is not a sentence; it is a noun
  phrase assembled from a category label, one condition phrase chosen by the
  binding variant, and the determiner chosen by the bound set size. A template
  group would need one ID per condition and set-size pair, or Jinja-style
  conditionals, to express the same grammar. Both are harder to validate than
  the typed switch `04` already runs, and the article rule would still live in
  the composition (the `a edge` defect of `B5`).
- **Decision:** `04` composes the reference phrase in Go. The closed
  vocabulary is the determiner (`the`, `a`, `an`) and the condition connectors
  (`facing`, `touching the … of the axis-aligned bounding box`, `whose`, and the
  earlier-clue plural). `prompt-templates.md` section 4 lists the forms and the
  `04` render test pins them. Every other LLM-facing string remains a
  `prompts.yaml` template, and the label tables still supply the noun, axis,
  position, metric, comparator, and threshold words. A change to a reference
  form edits `04` and its test, not `prompts.yaml`. `03b` stores typed facts
  only and composes no prose.
- **Consequences:** "Prompt copy is data" is scoped to sentence, choice, and
  label copy; the reference grammar is renderer code with a documented form
  list. `B10` is resolved without a `dataset.reference.*` template group. A new
  reference shape needs a code branch, a row in the form list, and a render
  test.

## DS-ADR-27 — The graph artifact hash is a versioned typed stream, not canonical JSON

- **Status:** accepted (2026-11-30). Implements `O7d` of
  [`extraction-rerun-optimization.md`](../../../plans/nov/28/extraction-rerun-optimization.md).
- **Context:** `graph_artifact_sha256` is the content hash of a program's
  persisted graph rows
  ([`graph-completeness.md#8`](pipeline/extraction/graph-completeness.md#8-report)),
  and the residual sample keys its cache by it. It was the SHA-256 of the
  canonical JSON of the three tables, produced by marshalling the rows,
  decoding them into `any`, and re-encoding them. On the `P0-W3b` pool that
  materialized 4.3–123 MiB of text per program, 10.4 GB in total, and the plan
  measured 312 s of serial hash time, 30% of the `02c` pipeline stage before
  `O7a`–`O7c`. The replacement must stay a deterministic content hash of the
  rows: a hash of the Parquet file bytes would depend on the writer and the
  compression settings, and a checksum of a subset would stop being a content
  hash. It changes every recorded `graph_artifact_sha256`, so it needs its own
  scheme and versioning rather than riding a graph-identity change.
- **Decision:** The graph artifact hash is the SHA-256 of the typed byte stream
  in
  [`graph-persistence.md#graph-artifact-hash`](pipeline/extraction/graph-persistence.md#graph-artifact-hash),
  named by `GraphArtifactHashScheme` (`cadqa-graph-artifact-hash-v1`). The
  scheme value is the first item in the digested stream, `02c` feeds SHA-256 as
  it walks the sorted rows, and the completeness report records the scheme in
  `graph_artifact_hash_scheme`. A change to the encoding or to the covered
  fields is a new scheme value: every recorded hash changes and none is
  migrated. The `02c` shard key includes the scheme value, so a warm shard
  cannot serve hashes another scheme produced. The scheme is not part of
  `graph_identity_sha256`, because it changes no row and no unit identity: a
  scheme change recomputes `02c` shards but no `02a`/`02b` unit and no
  downstream identity. It changes no row, no `graph_schema_version`, and no
  graph representation, so the exclusion of those as run-wall-time levers in
  `DS-ADR-15` is untouched.
- **Consequences:** The hash path holds no text copy of the graph; it allocates
  only its scratch buffer. Measured 2026-11-30 on the 1,311 stored graphs of
  the `P0-W3b` pool (16 parts, 16,621,279 rows): the canonical JSON hash takes
  371.6 s serial and the typed stream 18.0 s serial, 20.6 times faster, so the
  change removes about 354 s of serial work from a pool pass. The remaining
  `02c` wall time is assembly and shard write across the concurrent passes,
  which `O7a`–`O7c` already bound. An empty list and an absent list digest the
  same, so the hash is reproducible from a persisted part where a list column
  with no elements reads back as empty. A reader that compares
  `graph_artifact_sha256` values must read `graph_artifact_hash_scheme`: a
  cross-scheme comparison recomputes or is meaningless. A new scheme is a
  declared revision with its own recompute, not a silent edit to the encoder.

## DS-ADR-28 — Task reasoning step counts are policy values, not scope constants

- **Status:** accepted (2026-12-01).
- **Context:** The step count was split between scope and code. A P0 run
  stopped at 5 because `SupportStepCounts` rejected every other scope, the
  census clamped every bound at 10, and the plan clamped its cell projection at
  `p0MaxPlanStep`. `maxTaskReasoningStepCountForScope` returned 5 or 10. The
  balance policy already carried the 1–10 mix, so the numbers were duplicated
  in three places and a new tier needed a code change. That contradicts the
  release rule that a tier is a policy value: the step set is data, and the
  sampler should not know a maximum.
- **Decision:** The planned step set is every positive
  `task_reasoning_step_share` key at or below
  `max_task_reasoning_step_count`; zero takes the largest positive share key.
  The manifest stores the highest planned step. `03a` passes the set to the
  support derivation, writes one row per value and step, and allocates the
  split step quotas from the same set. The census bound is not capped by a
  constant: the graph reports the chain it can carry, and the plan maximum is
  the highest supported planned step. `03b` schedules to that plan maximum.
  Scope selects the vocabulary and the release gate, not the step number.
  Scope-specific policy lives under `generator/config/<scope>/balance.yaml`
  (`p0`, `p1`, then `p2`); `--balance` still overrides it. A step named by a
  share but absent from the scoped support table is an input error, not a
  silent shortfall.
- **Consequences:** Adding step 15 or 20 is a YAML edit: add the share key and
  raise `max_task_reasoning_step_count` (or leave it zero). No Go constant, test
  literal, or support-scope branch changes. The P0 file stays at 5 and the P1
  file enables the tail; the 6–10 release gate is unchanged and still decides
  what a release may claim. Sampling policy is not part of the `02b`/`02c`
  unit identity, so a share or cap change reuses the graphs and does not
  re-execute a CadQuery program. The `03b` question-keyed search memo is the
  reuse path for a changed sample count
  ([`d-fill-scheduler.md#search-memo`](pipeline/03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md#search-memo));
  a changed request set re-scores and re-runs `03b`, but an answered question
  returns from the memo without a second search and the `02b`/`02c` artifacts
  are reused. The memo lives in the shared cache, so a new run directory for the
  same graphs reads it. A memo hit skips the search but not the part decode;
  the decode is one sweep per part and is not the search cost the memo removes
  ([`d-fill-scheduler.md#part-residency`](pipeline/03-task-generation/03b-construct-task-definitions/d-fill-scheduler.md#part-residency)).
  Tests assert the
  relationship (manifest maximum equals the highest planned step, a configured
  20-step policy plans 20), not a literal 5 or 10.

## DS-ADR-29 — Answer freedom is advisory, and the constructor owns derivable leaks

- **Status:** accepted (2026-12-03).
- **Context:** `05` release-table validation refused a 9-step angle task whose
  gold answer was `0` because a named reference set was declared by an axis and
  the declaration rendered as `0 degrees from +x`. The clue is a condition on
  the set's members; the answer is the target face's angle to `+z`. The two
  numbers coincide, but the set condition does not determine the answer. The
  constructor already drops a target clue that prints the answer
  (`witnessFacts`), re-checks a pair chain (`chainStatesNumericAnswer`), and the
  P1 `shortcut_resistance` rule requires a topology dependency chain. A
  named-set declaration is not a target fact. The owner also reviews dataset
  rows by hand. With those preventions in place the blocked row was a
  false positive, and the same collision can recur for any answer value that a
  set condition happens to print.
- **Decision:** The `05` answer-freedom scan is advisory. A row whose authored
  prompt prints the answer value is recorded as a warning with its task id and
  value, and the export continues. The scan stays because it is cheap and points
  a reviewer at the row. The constructor does not need to filter a named-set
  declaration or set clue by the answer value; the target-clue and pair-chain
  filters remain. `03b`'s v17 set filter is removed and the constructor moves to
  `03b-m3-v18`, so a v17 definition recomputes.
- **Consequences:** A release prompt may print a number equal to the answer in
  a condition that cannot derive it. If a later run finds a derivable leak, the
  warning names the row but does not block; the fix belongs in the constructor's
  target-clue filter, not in `05`. The validation-mode table records
  answer-freedom as `reported`, and the testing doc asserts the warning instead
  of a refusal. The supply the v17 filter removed returns. This does not weaken
  the target-clue filter, the pair-chain check, or `shortcut_resistance`; those
  decide whether the answer is derivable, and they remain enforced.

## DS-ADR-30 — The review gate is evaluated from predicates and answer values

- **Status:** accepted (2026-12-04).
- **Context:** `DS-REQ-52` changes the human review unit. `05` previously built
  a cell key from clue type, answer meaning, answer format, and step, restricted
  by the task reasoning step support table, and also required 30 passes per
  6–10 tier. The release table carried clue types and clue reduction forms but
  not clue operations, so the predicate identity had no release column. The
  browser duplicated the cell and tier rule in Python, which must stay in sync
  with `05`.
- **Decision:** `05` reads the release table and the task review ledger only for
  the human review gate. It zips `clue_types`, `clue_operations`, and
  `clue_reduction_form_profile` into review-predicate keys, and counts each
  distinct answer meaning and answer format. The review gate no longer reads
  the support table and has no tier target. The dataset browser evaluates the
  same predicate and answer-value coverage and reports the same `blocked` flag.
  The browser keeps clue-type–operation and clue-combination breakdowns as
  advisory composition views; they are not review-gate units.
- **Consequences:** `04` projects `clue_operations`; `05` validates the
  three clue sequences agree. `evaluateTaskReviewGate` loses its
  support-table parameter. The browser's review queue no longer needs a support
  table to be available. The new `clue_predicate` filter opens exactly the tasks
  carrying a reviewed predicate, and the answer meaning and answer format rows
  reuse the existing `answer_meaning` and
  `answer_format` filters. A legacy release table without
  `clue_operations` still validates as a release artifact of its own version,
  but it cannot feed the predicate gate; the browser shows the operation as
  `unknown` for such an input.
