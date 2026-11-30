# Extraction rerun cost — optimization plan, 2026-11-28
<!-- dont-say: allow-file: dated plan; findings are quoted and not rewritten -->

**Status:** working plan, 2026-11-28. It records what an extraction revision
costs on the `P0-W3b` full active pool, measured on branch
`p0-w3b-full-pool` at `722d7c3`, and schedules the changes that make the next
revision cheaper. It owns order, pass conditions, and the measurements. Each
behavioural change is written into the owner document named in its row before
the change is implemented; this plan does not restate those contracts.

**Why now.** `P0-W3a` spent roughly six extraction revisions on the
100-program slice. Each was minutes. The same revisions at pool scale are a
full pass each, and `P0-W3b` has already paid for several. The plan exists
because the cost is not "a 30-minute run that happens three times"; it is one
full pass per capture revision, and a revision count that is currently
unbounded.

**Working terms.** This plan uses *extraction revision* for a change to the
capture contract or its code, *iteration pass* for the 100-program slice pass,
*certification pass* for a full-pool pass, *capture plan* for the part of the
identity the runtime capture consumes, and *rerun ledger* for the record of
what a selective rerun reused and recomputed. They are working labels in this
plan; if a label enters a contract, it needs a glossary entry and the owner's
approval first.

**Implementation state, 2026-11-30** (branches `p0-rerun-optimization`,
`p0-rerun-o4-o8`, `o3b-runtime-unit-identity`, and `o7d-graph-artifact-hash`):
`O1`, `O2`, `O3a`, `O3b`, `O7a`–`O7d`, `O8`, `O9`, and `O10` are implemented;
`O5`, `O5a`, `O6`, and `O11` are open;
`O4` is a measured no-go
([`DS-ADR-25`](../../../docs/dataset/implementation/decisions.md#ds-adr-25--a-persisted-shape-does-not-re-project-the-runtime-capture)).
`O5a` was filed by the `P0-W3c` pool run: that run selected a cold cache
while the W3b run's 1,628-entry cache sat under its own runs root, so it
re-executed 1,304 byte-identical `02b` units and 38 of them timed out. On the
full pool, at the mechanics commit, `02c` fell from
1,052,885 ms to 286,993 ms for the same 1,311 graphs, and all 64 part files
were byte-identical to the serial implementation. `O3a` then moves
`graph_builder` 4 → 5, a declared graph revision, because the stored
`graph_identity_sha256` changes.

`O9` (2026-11-29, branch `w5-plan-cost`) is the reading side of the same
diagnosis `O7c` fixed in `02c`: the `03a` census decoded each `02c` table as one
slice of the whole part, kept every row it would never read, and sorted entity
keys through `uuid.String()`. It now decodes in bounded chunks, keeps only the
relation types and measurement types a census answer reads, and compares keys by
bytes. That is pipeline stage mechanics around the graph, not the graph
representation `DS-ADR-15` excludes; the rows are byte-identical. Measured on
the 1,273-graph pool: the census is 34 s and 7.1 GiB allocated at `--jobs 1`
(55 s and 45 GiB before), and one 94-program part peaks at 246 MiB instead of
1.2 GiB, so the `--jobs` memory bound stopped admitting one part at a time.

`O10` (2026-11-30) fixes the run0007 loss: `02a` and `02c` now write
`failures.parquet` inside the shard part, so the directory cache carries the
rejections. A part without the file is not complete, and a cache entry without
it is removed and rebuilt; the legacy `<stage>/failures/` files are removed by
the next pass. The change adds a file to every `02a`/`02c` part, so a pre-fix
run resumes by recomputing those stages from a corrected cache rather than by
`--force`, whose byte-identity check would reject the new layout as a changed
part.

`O8` narrows the `01a`–`02a` identities to the inputs their rows read: a release
seed, a plan seed, the implementation scope, the external-dataset URI, and an
unrelated component version no longer re-run them. The `01d` and `02a`
identities keep `journal_shard_count` because their shard cache key is the
identity plus the shard index; without it, two shard counts would collide on
`shard-00` until a shard is keyed by its sorted unit identities. The 2.5-minute
release-seed term should disappear on the next seed; that pass is not measured
yet.

`O7d` (2026-11-30) replaces the whole-graph canonical JSON hash with the typed
stream of
[`graph-persistence.md#graph-artifact-hash`](../../../docs/dataset/implementation/pipeline/extraction/graph-persistence.md#graph-artifact-hash)
and records the scheme in `graph_artifact_hash_scheme`
([`DS-ADR-27`](../../../docs/dataset/implementation/decisions.md#ds-adr-27--the-graph-artifact-hash-is-a-versioned-typed-stream-not-canonical-json)).
Measured on the 1,311 stored pool graphs (16 parts, 16,621,279 rows), the
canonical JSON hash takes 371.6 s serial and the typed stream 18.0 s, so a pool
pass loses about 354 s of serial work. The 96-graph slice was re-hashed through
the writer and read back: 96 of 96 stored values reproduced. A full-pool `02c`
pass since the change has not run, so the wall-time change is `[unverified —
needs a pool pass]`; the serial term is measured.

`O4` is a no-go. On the full `P0-W3a` slice, 99 programs passed the AST
extractor and 95 executed and re-projected; 85 of the 95 produced at least one
different shape-derived table, and only 10 matched the executed capture.
`runtime_pair_distances` differed in 72 programs, `runtime_states` in 52,
`runtime_effects` in 45, `runtime_regions` in 39, `runtime_point_probes` in 22,
and `runtime_entities` and `runtime_topology` in 18 each. One further program
failed re-projection outright: its region boolean difference produced no solid
from the read-back shapes. The read-back changes `Volume()` and `Center()` at
the 1e-9 rounding quantum, and a seeded point-probe draw can land on a different
face because the read-back reorders them. The cost measurements in §8 stand;
they are not a determinism result. The decision is
[`DS-ADR-25`](../../../docs/dataset/implementation/decisions.md#ds-adr-25--a-persisted-shape-does-not-re-project-the-runtime-capture),
and the reproduction is
[`devtools/brep-projection.md`](../../../docs/dataset/implementation/devtools/brep-projection.md).

Measured after the revision, on the same 1,500-program pool:

| Pass | Result |
|---|---|
| New run directory, cache warm | 85 s total; `02b` 17.0 s with 1,472 reused and 0 recomputed, `02c` 24.4 s with 1,312 reused and 0 recomputed |
| New release seed, same caches | `02b` 13.8 s and `02c` 19.0 s, both fully reused; `01a`–`02a` re-ran for about 2.5 minutes because every pipeline stage identity names the release seed |
| Cold `02c` at the new revision | 272.6 s for 1,312 graphs, down from 1,052.9 s |
| `02b` before the tombstone cache fix | 438.7 s, because 157 rejections re-executed; 17.0 s on the next warm pass |

The `02b` restore is 17 s, not the plan's 10 s target. The remaining cost is
`ValidatePart` reading the Parquet footer of all 13 files in each cache entry,
not the hardlink; `Q6` owns the decision on that check. A release seed still
pays about 2.5 minutes in `01a`–`02a` because the run-level seed is in every
pipeline stage identity; `O8` narrows those identities.

## 1. What a pass costs today

The pass is four terms, not one:

```text
pass = setup + Σ(recomputed units × execution) + cache I/O + 02c close-out
```

| Term | Measured | Evidence |
|---|---|---:|
| Pool | 1,500 selected, 1,472 with an accepted AST | `01b` `stage.json` `row_count`; `02a` parts |
| `02b` restore of the pool | 419,470 ms for 1,472 units (about 7.0 min) on a new run directory | `run.log` 14:29:33 → 14:36:33 |
| `02b` cache store/restore | 510 MB, 13 Parquet files per unit; both directions copy each file with `fsync`, 19,136 files at 22 ms per file | [`run-contract.md#8-cache`](../../../docs/dataset/implementation/run-contract.md#8-cache); [`cache_index.go`](../../../generator/internal/shared/cache_index.go) `::StoreDirectory` and `::RestoreDirectory` |
| `02c` cache store/restore | 7.8 GB: 3.5 GB of shard entries (16, mean 221 MB, max 282 MB) and 4.3 GB of per-program entries (1,311); the same directory copy path applies | `du` on `runs/manual_verification/p0-w3b-full-pool/runs/cache/02c-build-cad-graph`; [`pipeline_stage_wiring.go::pipelineStage02c`](../../../generator/internal/run/pipeline_stage_wiring.go) `::StoreDirectory` |
| `02c` pipeline stage | 1,052,885 ms for 1,311 rows (17.5 min) at about one core; 16 shards, 3.5 GiB on disk | `02c-build-cad-graph/parts`; `run.log` 14:36:35 → 14:54:08 |
| `02c` canonical JSON hash | 312 s serial over the pool (30% of the `02c` pipeline stage), 10.4 GB of JSON, 30 ms per MB; 957 s of summed hash CPU at eight workers | measured 2026-11-28 on the 1,311 per-program cache entries; replaced by `O7d` on 2026-11-30 |
| Host | 8 cores, 14 GB RAM, about 8 GB available; the `02b` admission rule admits 3–4 children | `nproc`; `free -g`; [`run-contract.md#45-concurrency`](../../../docs/dataset/implementation/run-contract.md#45-concurrency) |
| Slice | 100 programs, about 4 min per iteration pass, `02c` included | `runs/manual_verification/p0-w3a-slice/` |

### The dev-cache pass, 2026-11-29

The first pass with the `02b` dev cache enabled and the W5 cache migrated:
`run0002` of `runs/manual_verification/w5-plan-full-pool/`,
`--to 04-render-prompt-and-choices`, `--jobs 4`, shared cache `runs/cache`.
1,500 programs were selected, 1,475 accepted, and 829 of the 1,475 `02b` units
were reused from the previous run's cache, so only 646 executed. Each figure is
the finish line's `duration_ms`; `03c` is the controller between `03b` and `04`
and has no finish line of its own.

| Pipeline stage | Wall | Rows | Reused | Recomputed |
|---|---:|---:|---:|---:|
| `01a` read CADEvolve metadata | 15.7 s | 1,998,810 | — | — |
| `01b` select program pool | 14.5 s | 1,500 | — | — |
| `01c` fetch program pool | 16.9 s | 1,950 | — | — |
| `01d` normalize programs | 0.8 s | 1,500 | — | — |
| `01e` write external dataset manifest | 11.4 s | 1,500 | — | — |
| `02a` extract CadQuery AST | 1.6 s | 1,475 | — | — |
| `02b` execute CadQuery | 905.6 s | 1,290 | 829 | 646 |
| `02c` build CAD graph | 227.2 s | 1,214 | 0 | 1,214 |
| `03a` allocate task quotas | 60.2 s | 10,000 | — | — |
| `03b` construct task definitions | 384.8 s | 8,250 | — | — |
| `03c` resolve deficits (controller) | 420.1 s | 1,492 deficits, 0 rounds | — | — |
| `04` render prompt and choices | 7.4 s to abort | 8,225 partial | — | — |

About 36 minutes from `01a` start to the `04` abort. What this pass says about
the terms above:

- **`02b` is now the remainder, not the pool.** 646 executions cost 905.6 s,
  1.40 s per executed unit at four workers. At that rate the 829 reuses removed
  about 19 minutes of execution from the pass; a per-unit dev key is what turns
  a cold pass into this one, which is why `DR1`–`DR2b` exist
  ([`dev-reuse-and-declared-invalidation.md`](../29/dev-reuse-and-declared-invalidation.md)).
- **`02c` scaled.** 227.2 s for 1,214 graphs is 5.3 graphs/s at `--jobs 4`,
  against the 1,052.9 s one-core figure above, so `O7a` is in place and the
  shard pass is no longer serial. Its cache is still 9.3 GB over 101 entries —
  250 MB shards beside 1–15 MB per-program entries — so the per-program cache
  term this plan calls out is still on disk.
- **`03b` is the second-largest stage and has no term in this plan.** 384.8 s
  built 8,250 of 10,000 quota rows and left 1,492 deficits.
- **`03c`'s block is a second `03b` pass.** 420.1 s, `expansion_round 0`, and
  the deficit count unchanged: seven minutes that produced nothing, larger than
  the `03b` pass that created the deficits. The log has no line for it because
  the controller re-enters `03b` through `runControllerStage`, which bypasses
  the stage start/finish lines; the 14:50:54 finish is followed by a second
  `03b left quota targets underfilled` at 14:57:52, a 418.4 s gap. The pass is
  a full `03b`, not a partial one: it decodes every graph part because the dev
  key names the graph identity that lives in the decoded graph. `TG-18` makes
  the controller record a retry only for the applied entry, measure progress,
  and skip a raise whose candidate set is exhausted; `O11` makes the re-entry
  itself incremental. This measurement predates the `03b` dev key
  (2026-11-29 18:46), so its 418 s is a cold recompute, not the cost of a
  dev-hit re-entry. The next full-pool run is the measurement: each re-entry
  now logs `pipeline stage re-entry finish` with `duration_ms`, `units_reused`,
  and `units_recomputed`, and that pass also satisfies the pending `DR3b`
  measurement of `03b` dev reuse. Record the measured duration in §6 before
  deciding whether `O11` is worth building.
- **Setup is cheap.** `01a`–`02a` together are 61 s and every one of them is
  under 30 s, so none qualifies for its own dev namespace under the `DR3`
  threshold.
- **`04` failed, not slow.** It aborted 7.4 s in on
  `prompts.yaml has no cadquery_profile_kind label for "other"` after writing
  8,225 of 8,250 rows. The 7.4 s is a defect, not a pipeline stage cost.

The `02c` artifact is far larger than the earlier estimate of 163 KB per
program: 3.5 GiB for 1,311 accepted graphs, about 2.9 MiB per program, dominated
by `measurements.parquet` (about 102 MB per shard). Its cache is 7.8 GB — 3.5 GB
of shard entries and 4.3 GB of per-program entries — and each is stored and
restored through the same directory copy path as a `02b` unit. The `02c`
pipeline stage is
**17.5 minutes on the first pass after a graph-identity change**, against the
`DS-ADR-15` estimate of about a minute. A genuinely warm pass restores the shard
entries in seconds: a 282 MB shard copies in 0.26 s. So the 24.5-minute figure
in the earlier draft was a `02b` restore plus a cold `02c` build, not a warm
pass; a warm pass was about 7.1 minutes before `O1` and is tens of seconds after
it.

The canonical JSON hash was 312 s serial, 30% of the `02c` pipeline stage, over
10.4 GB of generated JSON at 30 ms per MB. At eight concurrent workers the same
work took 957 s of summed hash CPU, so the `02c` pipeline stage is allocation-
and memory-bound; more workers do not scale linearly. That is why the hash was
worth its own change, and why the concurrency fix is not expected to give a
clean 4x. `O7d` replaced it on 2026-11-30.

The time is not a Go-versus-Python cost; `02c` is Go-only. It is
pipeline stage mechanics, and it contradicts the step's own Memory section and
the run contract:

- `pipelineStage02c` loops over shards and programs on one goroutine. It never
  calls `RunOptions::PipelineStageConcurrency`, although `ShardedStages`
  marks `02c` as sharded and
  [`run-contract.md#45-concurrency`](../../../docs/dataset/implementation/run-contract.md#45-concurrency)
  says it runs up to `min(--jobs, journal_shard_count)` passes. `--jobs 4`
  does not reach it. `01d` and `02a` have the same serial loop.
- `assemble.go::builder.finalize` hashes the whole graph with
  `shared.SHA256Canonical`, which marshals to JSON, decodes into `any`,
  re-encodes, and hashes. That is 4.3–123 MiB of canonical JSON per program,
  10.4 GB over the pool, from tables of 0.6–15 MiB. (Replaced 2026-11-30 by the
  typed stream of
  [`graph-persistence.md#graph-artifact-hash`](../../../docs/dataset/implementation/pipeline/extraction/graph-persistence.md#graph-artifact-hash),
  `O7d`.)
- each program is written as a scratch part, copied to the cache with `fsync`,
  read back with `build_cad_graph.ReadTables`, appended to the shard, then
  written again as part of the shard; the shard is copied to the cache after
  that. The per-program part is a cache entry, not a release artifact. The
  trade is poor: it buys at most one shard rebuild (about 92 programs, under a
  minute at the measured rate) and costs a write, a cache copy, and a read on
  every one of the 1,472 programs in a full pass.
- the only asynchronous writer is one goroutine. `shared.NewPartWriter` starts
  one `run` loop; its second argument is queue depth, not worker count. The
  per-program writes are direct blocking calls, so the build waits for the
  scratch write, the cache copy, and the read-back before it starts the next
  program.
- the cache copy fsyncs every file (`copyFile` calls `tmp.Sync`), although the
  cache is disposable and a cache write failure is a warning in
  [`run-contract.md#8-cache`](../../../docs/dataset/implementation/run-contract.md#8-cache).
  That is durability the cache does not need; the run part is the one that
  must be durable.
- `shard.go::sortShard` compares strings through
  `bytes.Compare([]byte(...))`, which allocates on every comparison, over
  472k measurements in a shard.

The graph representation itself is not this plan's subject, but the time its
pipeline stage takes is.

## 2. Why one fix costs the whole pool

The `02b` unit identity currently names the whole scope-constants file, the
global implementation scope, one `runtime_extractor` version, one
`runtime_schema` version, and the AST extractor and schema. A change to any of
them changes every unit key. So:

- a construction constant or `max_state_entities` bump, which cannot change a
  CadQuery capture, still recomputes every program;
- a P0 → P1 scope change recomputes every program, even where no state becomes
  newly bindable;
- any runtime extractor or schema revision recomputes every program.

The 1,500-program pool is the right size for the `P0-W3b` certification. It is
the wrong size for the iteration loop that produces the revision being
certified.

## 3. Measured selectivity, so the plan does not overclaim

Per-family versioning was the first idea. It is weaker than it looks. On the
1,472 accepted ASTs:

| AST-declared construct | Programs | Share |
|---|---:|---:|
| solid state producing operation | 1,472 | 100% |
| CadQuery workplane | 1,472 | 100% |
| CadQuery profile | 1,302 | 88.5% |
| cut / hole | 1,067 | 72.5% |
| CadQuery selector | 868 | 59.0% |

Almost every program exercises almost every runtime family. A family vector
removes unrelated invalidations and gives the rerun ledger a truthful record,
but it cannot turn a geometry fix into a small rerun. The shape projection in
`O4` was the execution term and is a no-go; `O7` owns the `02c` term, which is
now the larger one.

## 4. Work items

| Item | Change | Owner document | Pass condition | Depends |
|---|---|---|---|---|
| `O1` | Hardlink the cache directory store and restore on the same filesystem; keep copy as the cross-filesystem fallback; do not fsync a cache copy. Add `units_reused` and `units_recomputed` to a pipeline stage finish log line. | [`run-contract.md#8-cache`](../../../docs/dataset/implementation/run-contract.md#8-cache) already mandates a hardlink for a cache write and allows one on a hit; this change adds the no-`fsync` rule and the finish-line counters | Restoring the 1,472-unit `02b` run and the 16 `02c` shards materializes in under 10 s; a test asserts `os.SameFile` after restore; the cross-filesystem fallback still copies; the finish line reports the unit split | — |
| `O2` | Make the `P0-W3a` 100-program slice the standing extraction iteration pass, and make a full-pool pass a certification pass recorded once per extraction revision. Iteration runs `--to 02c` on the slice; the pool runs only at certification. A pool-only defect reruns the failing program plus its feature class, not the pool. | [`dataset-implementation-plan.md`](../21/dataset-implementation-plan.md) `P0-W3b` pass condition and a new iteration/certification paragraph; [`manual-verification-protocol.md`](../21/manual-verification-protocol.md) Pass 3 | The plan names the slice as the iteration pass and the pool as the certification pass; a second full-pool pass in one work item requires a recorded pool-only defect or an owner waiver; the `P0-W3b` condition counts a captured unit at the pinned revision as done | — |
| `O3a` | Make the `02c` cache key the program's graph identity, not the run-level identity: the program, AST and runtime result hashes, graph schema and rule-set versions, tolerance policy hash, the scope-constants digest `02c` reads, and `implementation_scope`. A shard's key is the hash of its sorted unit identities. | [`run-contract.md#6-pipeline-stage-identity`](../../../docs/dataset/implementation/run-contract.md#6-pipeline-stage-identity); [`02c-build-cad-graph.md#input--output`](../../../docs/dataset/implementation/pipeline/02c-build-cad-graph.md#input--output) | A changed `release_seed`, `plan_seed`, external-dataset revision, or unrelated component version reuses every graph; a changed tolerance, scope constant, AST result, or runtime result invalidates exactly the affected programs; a test pins the shard key to its sorted unit identities | — |
| `O3b` | **Implemented 2026-11-29.** Replace the whole-file scope-constants hash and the global implementation scope in the `02b` unit identity with a digest of the five constants `02b` reads and a capture-plan digest. Keep the AST extractor and schema global. The `P0-W4b` construction-limit bump is the first observed instance: `scope-constants` moved 4 → 5, and all 1,472 `02b` units re-executed although `02b` reads none of the four construction limits. | [`02b-execute-cadquery.md#caching`](../../../docs/dataset/implementation/pipeline/02b-execute-cadquery.md#caching); [`run-contract.md#6-pipeline-stage-identity`](../../../docs/dataset/implementation/run-contract.md#6-pipeline-stage-identity); [`scope-constants.md`](../../../docs/dataset/implementation/scope-constants.md) for the runtime/construction split | A `max_state_entities` bump and a construction-constant bump leave every `02b` unit identity unchanged; a test pins the runtime digest to the five constants; a P1 capture-plan change invalidates only the programs whose plan changed. The identity shape changes, so existing entries are re-keyed from the run manifest that produced them rather than paid for with a cold pass (§10) | — |
| `O4` | **Spike completed 2026-11-28 — no-go.** Spike a shape projection: persist each state's BREP, compressed, in the shared cache under an execution key that excludes the extractor version; re-derive the shape-derived runtime tables from it without running the program. Adopt only after a determinism and cost check. | A new decision in [`decisions.md`](../../../docs/dataset/implementation/decisions.md) before adoption; then [`02b-execute-cadquery.md#caching`](../../../docs/dataset/implementation/pipeline/02b-execute-cadquery.md#caching) | Re-projecting the 100-slice from BREP produces byte-identical capture tables; BREP write and read stay inside the measured range; compressed storage for the pool is recorded; the decision records go or no-go. Measured: 85 of 95 programs differ and one re-projection failed, so the decision is no-go and `02b` stays execution-bound. | `O1` |
| `O5` | Add a selective rerun path and a rerun ledger: the affected units come from the recorded capture plan and the failing feature class, not a hand-written list; the ledger records the changed input, old and new digest, units reused, and units recomputed. Share one cache directory across the manual-verification runs. | [`run-contract.md#9-command-line-interface`](../../../docs/dataset/implementation/run-contract.md#9-command-line-interface); [`artifacts.md`](../../../docs/dataset/implementation/artifacts.md) for the ledger as a run artifact | A CadQuery selector-only revision recomputes only the programs whose capture plan includes CadQuery selectors; the ledger reconciles reused plus recomputed to the pool; `P0-W3a` and `P0-W3b` share captures through the existing `--cache-dir` | `O3b` |
| `O5a` | **TODO (filed 2026-11-28 by `P0-W3c`).** Record the effective `--cache-dir` in the run manifest. When a unit misses in that cache but another run under the same runs root has it, name the warm path and stop instead of silently re-executing; manual-verification runs default to one shared cache. | [`run-contract.md#9-command-line-interface`](../../../docs/dataset/implementation/run-contract.md#9-command-line-interface), [`run-contract.md#8-cache`](../../../docs/dataset/implementation/run-contract.md#8-cache) | A run either reuses the warm unit or fails with the path to the cache that has it; a test starts a run against a cold cache beside a warm one and asserts that it does not re-execute | `O1` |
| `O6` | Split `runtime_extractor` and `runtime_schema` into a capture-family version vector, conditional on `O4` being a no-go. | [`02b-execute-cadquery.md#caching`](../../../docs/dataset/implementation/pipeline/02b-execute-cadquery.md#caching); a decision in [`decisions.md`](../../../docs/dataset/implementation/decisions.md) | A CadQuery selector-only bump recomputes at most 60% of the pool; no unrelated family invalidates a capture; a test proves the AST predicate over-approximates the recorded vector | `O3b`, `O4` no-go |
| `O7a` | Run `02c` shards up to `min(--jobs, journal_shard_count)` passes, one pass per shard, per the contract. | [`02c-build-cad-graph.md#language-and-parallelism`](../../../docs/dataset/implementation/pipeline/02c-build-cad-graph.md#language-and-parallelism); [`run-contract.md#45-concurrency`](../../../docs/dataset/implementation/run-contract.md#45-concurrency) | The `02c` pass uses the contract concurrency; the graph rows and the graph artifact hash are byte-identical; a test covers the concurrency and the shard ownership | — |
| `O7b` | Assemble each program in memory and write its shard once: no per-program scratch write, cache copy, read-back, or mid-shard partial part. The per-program cache entry is dropped; a resume recomputes at most the in-flight shard. | [`02c-build-cad-graph.md#language-and-parallelism`](../../../docs/dataset/implementation/pipeline/02c-build-cad-graph.md#language-and-parallelism); [`run-contract.md#8-cache`](../../../docs/dataset/implementation/run-contract.md#8-cache) | The pass has no per-program part on its path; the shard part is written once, complete; rows are byte-identical; the cache is only the complete shard entry | `O7a` |
| `O7c` | Replace the allocating string comparators in `sortShard` and the graph finalizer with non-allocating ones. | [`02c-build-cad-graph.md`](../../../docs/dataset/implementation/pipeline/02c-build-cad-graph.md) | Row order and all rows are byte-identical; the sort allocates no `[]byte` per comparison | `O7b` |
| `O7d` | **Implemented 2026-11-30.** Replace the whole-graph canonical JSON hash with a streaming typed hash. The value was 312 s serial over the pool (30% of the `02c` pipeline stage) and materialized 4.3–123 MiB of text per program. The typed stream is named by `GraphArtifactHashScheme`, recorded in `graph_artifact_hash_scheme`, and the `02c` shard key covers it; the graph identity does not. | [`02c-build-cad-graph.md#memory`](../../../docs/dataset/implementation/pipeline/02c-build-cad-graph.md#memory); [`graph-persistence.md#graph-artifact-hash`](../../../docs/dataset/implementation/pipeline/extraction/graph-persistence.md#graph-artifact-hash); [`DS-ADR-27`](../../../docs/dataset/implementation/decisions.md#ds-adr-27--the-graph-artifact-hash-is-a-versioned-typed-stream-not-canonical-json) | The decision records the scheme and its versioning; re-hashing the 100-slice reproduces the stored value under the new scheme; the plan's measurement is the baseline. Measured on the 1,311 stored pool graphs: 371.6 s serial canonical JSON, 18.0 s typed stream; the 96-graph slice reproduced 96 of 96 stored values. | `O7b` |
| `O8` | **Implemented 2026-11-28.** Narrow the identity of each `01a`–`02a` pipeline stage to the inputs that pipeline stage reads, as `run-contract.md#6` already does for policy files: a release seed, a plan seed, or an unrelated component version must not re-run a pipeline stage whose rows cannot change. | [`run-contract.md#6-pipeline-stage-identity`](../../../docs/dataset/implementation/run-contract.md#6-pipeline-stage-identity); the `01a`–`02a` step docs for the input each pipeline stage reads | A changed `release_seed` reuses every `01a`–`02a` part; a changed `plan_seed` still invalidates the selection it names; a changed component version invalidates only those pipeline stages that read it; a test pins each pipeline stage's input set. The test and the identity change land; the next release-seed pass measures the reuse. | `O3a` |
| `O9` | **Implemented 2026-11-29.** Read the `03a` census tables in bounded chunks through one reused row buffer, keep only the relation types and measurement types a census answer reads, and compare entity keys by bytes instead of `uuid.String()`. | [`a-support-derivation.md#decode-cost`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#decode-cost); [`run-contract.md#45-concurrency`](../../../docs/dataset/implementation/run-contract.md#45-concurrency) for the resident bound | The plan and its support table are byte-identical; one 94-program part peaks at 246 MiB (1.2 GiB before); the full-pool census is 34 s and 7.1 GiB allocated at `--jobs 1` (55 s and 45 GiB before); `census_part_resident_bytes` carries the measured bound | `O7c` |
| `O11` | Make a controller re-entry incremental. Persist `graph_identity_sha256` in the `02c` completeness report so a `03b` dev hit needs no graph decode; run `03b` over only the programs whose dev key moved; replace their rows in the affected journal shard parts and keep the rest. | [`03b-construct-task-definitions.md#input--output`](../../../docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/README.md#input--output); [`03c-resolve-deficits.md#retry-accounting`](../../../docs/dataset/implementation/pipeline/03-task-generation/03c-resolve-deficits.md#retry-accounting); [`02c-build-cad-graph.md#memory`](../../../docs/dataset/implementation/pipeline/02c-build-cad-graph.md#memory) for the added completeness column | A controller re-entry after one family's reassignment decodes only the parts that hold that family and writes only the shards whose rows changed; the affected definitions are byte-identical to the whole-stage pass; an unaffected program's rows and deficits are untouched; the stage marker covers every shard part | `O7b`, `TG-18` |

`O7a` and `O7b` own the largest measured `02c` term, so they are fixed first.
The hash (`O7d`) was measured and deferred until it had its own scheme-version
decision; it is implemented now, and the measurement above is the baseline it
moved.

The plan keeps the pool out of the iteration loop (`O2`), not `02c` out of the
slice: the slice runs through the graph so a graph-side defect is caught before
certification. `O7a`–`O7c` align the pool stage with its doc. If time remains
after the concurrency and materialization fixes, the remainder is a defect
against the `DS-ADR-15` estimate; the graph contract does not change to absorb
it.

## 5. Order and dependencies

1. **`O1` and `O7a`–`O7c`** first, in parallel. `O1` is a small code change and
   it removes the 7-minute `02b` restore and the cache-store `fsync`.
   `O7a`–`O7c` fix the `02c` pipeline stage mechanics: concurrency, the
   per-program write/cache/read-back, the mid-shard partial part, and the
   allocating comparators. `O7a` and `O7b` are the largest measured win. `O7d`
   (the hash) followed on its own decision and branch, because it changes every
   recorded artifact hash and must not ride an identity fix.
2. **`O2`** next. It is documentation only, and it changes which pass the next
   fix is tested against.
3. **`O3a`** before the next graph revision: it is the release-seed trigger, and
   it removes a 17.5-minute rebuild on every new release seed. **`O3b`** is
   implemented 2026-11-29. Its identity shape changes, so existing captures are
   re-keyed from the manifest that produced them (§10) instead of waiting for an
   unrelated capture revision to absorb the cold pass.
4. **`O8`** after `O3a`. Implemented 2026-11-28. It is the release-loop lever: a
   seed change re-ran `01a`–`02a` for about 2.5 minutes even though no row
   changed; the next seed measures the reuse.
5. **`O4`** spike ran 2026-11-28: no-go. The cost was affordable, but the
   BREP round-trip is not byte-identical, so a shape-derived revision stays a
   full execution pass. `O6` becomes the fallback; do not add a shape cache.
6. **`O5`** after `O3b`. It is the operational path for a pool-only defect.
7. **`O6`** only if `O4` is a no-go. The measured selectivity does not justify
   it otherwise.

## 6. Expected effect

Rows marked *measured* ran on the `P0-W3b` pool; the rest are targets.

| Pass | Before | After | Status |
|---|---:|---:|---|
| Iteration on the 100-slice, `--to 02c` | about 4 min | 2–4 min | target |
| New run directory, both caches warm | 7.1 min | 85 s (02b 17 s, 02c 24 s, 01a–02a 50 s) | measured |
| One `03c` no-op re-entry after a construction reassignment | 418.4 s cold, before the `03b` dev key | measure `pipeline stage re-entry finish` `duration_ms`; `O11` if it stays a material share | target |
| New run directory, `02b` warm and `02c` cold (graph revision) | 17.5 min | 4.5 min | measured |
| New release seed at the same revision | 17.5 min graph rebuild | 02b 13.8 s + 02c 19.0 s reused; about 2.5 min with `01a`–`02a` | measured |
| Cold capture pass (`02b` + `02c`) | about 54 min | about 40 min | target |
| Full-pool re-projection after a geometry fix | about 40 min | no-go: unchanged | withdrawn, `O4` ([`DS-ADR-25`](../../../docs/dataset/implementation/decisions.md#ds-adr-25--a-persisted-shape-does-not-re-project-the-runtime-capture)) |
| Full-pool passes across P0 and P1 | 20–30 at pool scale | 3–5 | target |
| Extra cache storage for shapes | none | 6.18 MB compressed for 1,306 states on the 100-slice, about 98 MB scaled to 1,500 programs | withdrawn, `O4` no-go; the graph is 3.5 GiB |

The 7.1-minute "before" is the `02b` restore (7.0 min) plus a `02c` build; the
`02c` restore was never paid in that pass. The 36-minute cold `02b` figure is
measured from the cache write span (13:47:47 → 14:23); the cold pass adds the
17.5-minute `02c` build, so it is about 54 minutes `[unverified — needs a timed
cold pass with the fix]`. The 3–5 count is one `P0-W3b` initial pass, zero to
two pool-only defect passes, one pre-release certification, and one P1 scope
pass. Pool growth from `03c` requests is a delta and is not a full pass.

A new release seed reuses every graph but still re-runs `01a`–`02a`, because
their pipeline stage identities name the seed and every component version. That
is about 2.5 minutes of setup, and it is the next lever if the release loop
needs to be faster.

## 7. What is not the lever

- **A smaller `P0-W3b` sample.** The full pool is what `P0-W3b` certifies.
  The cost is the number of certification passes, not the size of one.
- **`--jobs`.** The host admits 3–4 `02b` children under the memory rule (a 2
  GiB per-child limit against ~0.55 GB measured peak RSS) on 8 cores. The cold
  `02b` pass held a flat 30–50 completions per minute for 35 minutes, with one
  completion in the final 10%; it was bound by the admitted child count, not by
  a tail. So `memory_limit_bytes` is the lever, but changing it is a new
  execution environment and a full `02b` pass (`DS-ADR-15`), not a free win. The
  `02c` term was ~1.0 core and is now concurrency-bound; `O7a` owns it.
- **The canonical hash on its own.** It was 30% of the serial `02c` pipeline
  stage and altered every recorded `graph_artifact_sha256`, so `O7d` kept it a
  separate, versioned change instead of riding the `02c` fix. It is now
  `DS-ADR-27`.
- **A hand-written rerun list.** It duplicates the recorded vector and rots on
  the next `01b` delta. The list is derived; the ledger is the record.
- **STEP instead of BREP.** STEP is 3–5 times larger for no benefit here.
- **Graph representation, ID width, or a compact in-process graph.** `DS-ADR-15`
  excludes them as run-wall-time levers. `O7` fixes
  pipeline stage mechanics around the graph; it does not reopen the graph
  design.
- **Changing the release artifact set.** The shape cache and the rerun ledger
  are caches and run artifacts, not consumer release files.

## 8. Measured shape facts

One-off measurement on 2026-11-28, on four programs at the pool's p50, p90,
p99, and maximum topology. The method exported the final shape with
`Shape.exportBrep` and read it back with `BRepTools.Read_s`; it is not yet a
committed measurement, so the rows are `exists`, not `verified`.

| Topology (face + edge + vertex) | BREP raw | BREP zstd-19 | STEP raw | BREP write | BREP read |
|---|---:|---:|---:|---:|---:|
| 146 | 29 KB | 3.8 KB | 101 KB | 21 ms | 1.2 ms |
| 532 | 103 KB | 11.6 KB | 343 KB | 5 ms | 2.4 ms |
| 1,788 | 209 KB | 24.8 KB | 1.1 MB | 12 ms | 7.4 ms |
| 2,995 | 577 KB | 51.8 KB | 2.0 MB | 29 ms | 13 ms |

A full pool of 1,500 programs at two to four states each is roughly 30–200 MB
compressed, against 510 MB for the `02b` cache, 7.8 GB for the `02c` cache
(3.5 GB shard entries and 4.3 GB per-program entries), and 3.5 GiB for the
graph. The full-slice determinism run measured 1,306 state BREPs at 30.3 MB raw
and 6.18 MB at zstd-19. A clean 5-program run measured 69 state BREPs at 1.56 MB
raw and 0.30 MB compressed, with 75 ms of write and 38 ms of read; the
full-slice timing totals are an upper bound because another extraction ran
concurrently. The storage objection is not the blocker; the `fsync` copy was,
and the round-trip determinism is the blocker.

The projection covers what is a function of the shape: fingerprints,
topology, entities, regions, effects, point probes, pair distances, and state
binding. It does not cover CadQuery selectors, workplanes, or profile areas,
which depend on the fluent chain and the sketch. Those stay execution-bound.

## 9. Non-goals

- Do not change the `P0-W3b` pool size or its reconciliation rule.
- Do not change the runtime schema or the graph schema as part of this plan.
- Do not add a shape cache: the determinism check failed, and
  [`DS-ADR-25`](../../../docs/dataset/implementation/decisions.md#ds-adr-25--a-persisted-shape-does-not-re-project-the-runtime-capture)
  rejects the projection.
- A later shape cache needs a canonical shape normalization and a tolerance
  rule, each a determinism-contract change, recorded as a new decision before
  any implementation.
- Do not add a second progress index. Resume still reads its own Parquet
  parts (`DS-ADR-06`); a shape cache, if one is ever decided, would be a cache
  entry, not a resume index.

## 10. Risks

- **BREP round-trip determinism.** Realized 2026-11-28: OCP changes the shape on
  read, so the re-projected tables are not byte-identical and the approach stops
  ([`DS-ADR-25`](../../../docs/dataset/implementation/decisions.md#ds-adr-25--a-persisted-shape-does-not-re-project-the-runtime-capture)).
- **OCP version.** A BREP is kernel-version-bound. The execution key must
  include the OCP version, and a kernel bump is a full execution pass anyway.
- **Hardlink and cache immutability.** The parts are immutable and written
  through `.tmp-` and rename, so two names for one inode are safe. A cache
  prune must remove the name, not the inode; a run part keeps the data.
- **Mixed-vintage parts.** A shape revision (new table or column) is a full
  pass. A rule revision (a value or derivation in an existing column) is the
  scoped case. The release gate requires every part at the pinned schema.
- **The certification pass is skipped under pressure.** The `P0-W3b` condition
  must say "at the pinned revision", and the work-item note must record the
  pass. A second pool pass without a pool-only defect is the signal that the
  certification pass was bypassed.
- **`O3b` re-keys the existing cache.** No cold pass is paid. The identity
  document changes shape, so no old key equals a new one even where the captured
  rows are bit-identical. The cache entry stores only the 13 runtime tables and
  not its identity inputs, but the run manifest is the record: the manifest of
  the run that produced the entry names the whole-file `scope_constants` hash,
  the implementation scope, the versions, the timeout, the memory limit, and
  the execution
  environment that produced the entry. A re-key computes the old key from that
  manifest, the new key from the same manifest with the five-constant digest and
  the capture plan, and renames the entry; an entry whose manifest does not
  match the current run is refused. The position that the migration should not
  be done because the inputs are not recorded is rejected: the manifest records
  them,
  the iteration loop runs on one host, and a full cold `02b` pass costs more
  developer time than the migration. A cold pass is the fallback only when no
  recorded manifest holds the entry.

## 11. Open questions

- **Q1.** Is the 100-program `P0-W3a` slice representative enough for
  extraction iteration, or does the iteration pass need a 30-program
  stratification over the hard-geometry classes?
- **Q2.** Resolved by the `O4` no-go: there is no shape cache, so the question
  of which states to persist does not arise.
- **Q3.** Does the rerun ledger belong in the run directory as Parquet (it is
  bulk state, not a control document) or in the run manifest as a small
  control record? This plan assumes Parquet in the run directory, not the
  release.
- **Q4.** Does `O4` need a decision record before the spike, or only before
  adoption? This plan assumes the spike is a dev-mode measurement and the
  decision comes before any pipeline change.
- **Q5.** Is the 3.5 GiB graph and the multi-minute `02c` close-out a defect
  against the `DS-ADR-15` estimate, and does it belong in a separate plan? The
  reading side is answered by `O9`: the graph's size is a file-size fact, not a
  reader resident cost, once the read is bounded. The close-out is answered by
  `O7d`: the artifact hash no longer materializes the graph as canonical JSON
  (`DS-ADR-27`); the remaining close-out is assembly and shard write, measured
  in `02c`'s finish line.
- **Q6.** The `02b` restore is 17 s because `ValidatePart` reads the Parquet
  footer of every file in each cache entry. Is one validated file per entry
  enough, given the reader catches a corrupt data file later, or does the
  cache need a validation marker? The contract's corrupt-entry rule decides
  the answer, and it changes with the choice.

## 12. Verification

Each item's pass condition has a command. The exact run command is the
`generator run` invocation recorded in the `P0-W3b` run directory, with the
`--to` and `--cache-dir` flags set by the item.

```bash
# O1: cache and run-state tests
(cd generator && go test -count=1 ./internal/shared/ ./internal/run/)

# O2: the plan and protocol edits are prose; the doc checks are
uv run rumdl check plans/nov/28 plans/nov/21
tools/ci_cd/dont-say --ratchet tools/ci_cd/dont_say_baseline.txt \
  --names-ratchet tools/ci_cd/dont_say_names_baseline.txt

# O3a and O5: unit identity, stale-part, and resume tests
(cd generator && go test -count=1 ./internal/run/ ./internal/stages/02-execute-cadquery-and-build-graph/...)

# O4: the projection check is the devtool; it measures the slice and reports
# the first differing table and field. A no-go is recorded in DS-ADR-25.
uv run python tools/manual-verification/brep_projection.py \
  --run-dir runs/manual_verification/p0-w3a-slice/runs/run0004
uv run pytest -q tests/manual_verification/test_brep_projection.py

# O7a-O7c: the stage timing is the run.log finish line, which records
# duration_ms, row_count, flush_count, units_reused, and units_recomputed.
# A graph-rule bump on the same cache shows the 02c units reused and the
# 02c units recomputed separately.

# O9: the pool census benchmark reports the decode cost and its allocations;
# CADQA_GRAPH_POOL_DIR is a run's 02c-build-cad-graph/parts directory.
(cd generator && CADQA_GRAPH_POOL_DIR=<parts> go test -count=1 -run '^$' \
  -bench BenchmarkPoolCensus -benchmem \
  ./internal/stages/03-task-generation/03a-allocate-task-quotas/)

# O7d: the artifact hash is pinned, covers every row field, and round-trips a
# part; the pool check re-hashes a 02c parts directory and compares the stored
# value and scheme for every program.
(cd generator && go test -count=1 -run '^TestArtifactSHA256' \
  ./internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph/)
(cd generator && CADQA_GRAPH_POOL_DIR=<parts> go test -count=1 \
  -run '^TestArtifactSHA256ReproducesPersistedParts$' \
  ./internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph/)
```

## 13. Contract edits this plan schedules

| Item | Owner document | Edit |
|---|---|---|
| `O1` | `docs/dataset/implementation/run-contract.md` | Section 8 cache: hardlink on a hit, no `fsync` on a cache copy; section 9.6 finish-line counters |
| `O2` | `plans/nov/21/dataset-implementation-plan.md` | `P0-W3b` pass condition; an iteration/certification paragraph |
| `O2` | `plans/nov/21/manual-verification-protocol.md` | Pass 3 resolution and the pool-only defect path |
| `O3a` | `docs/dataset/implementation/run-contract.md` | Section 6 identity rule and the cache-key paragraph; section 8 shard key |
| `O3a` | `docs/dataset/implementation/pipeline/02c-build-cad-graph.md` | Input/output identity tuple; the `02c` pipeline stage's cache key |
| `O3b` | `docs/dataset/implementation/pipeline/02b-execute-cadquery.md` | The cache key names the runtime digest and the capture plan |
| `O3b` | `docs/dataset/implementation/run-contract.md` | Section 6 `02b` identity row |
| `O3b` | `docs/dataset/implementation/scope-constants.md` | Runtime and construction constants have separate readers and identities |
| `O3a` | `docs/dataset/implementation/decisions.md` | `DS-ADR-15` measured update: `02c` concurrency is conformance |
| `O7a`-`O7c` | `docs/dataset/implementation/pipeline/02c-build-cad-graph.md` | Language and parallelism: pass bound, one program in memory, shard written once |
| `O8` | `docs/dataset/implementation/run-contract.md` | Section 6: a pipeline stage's identity names only the inputs its rows depend on (implemented 2026-11-28); the `journal_shard_count` cache-key caveat is recorded |
| `O8` | `docs/dataset/implementation/pipeline/01a`–`02a` step docs | The input set each pipeline stage's identity names; no edit was needed, their `Input / output` and `Identity and resume` sections already name it |
| `O10` | `docs/dataset/implementation/run-contract.md`, `failure-record.md`, `artifacts.md` | A sharded stage whose part directory is its cache entry writes `failures.parquet` inside that part; the failure partition reads it |
| `O10` | `docs/dataset/implementation/pipeline/02a-extract-cadquery-ast.md`, `02c-build-cad-graph.md` | The persisted part carries the shard's rejection rows |
| `O4` | `docs/dataset/implementation/decisions.md` | `DS-ADR-25`: the shape projection is a no-go |
| `O4` | `docs/dataset/implementation/devtools/brep-projection.md` | The determinism and cost tool |
| `O4` | `docs/dataset/implementation/pipeline/02b-execute-cadquery.md` | No edit: not adopted |
| `O5` | `docs/dataset/implementation/run-contract.md` | Selective rerun flag and rerun ledger |
| `O5` | `docs/dataset/implementation/artifacts.md` | Rerun ledger as a run artifact |
| `O6` | `docs/dataset/implementation/decisions.md` | Capture-family vector decision if adopted |
| `O7d` | `docs/dataset/implementation/decisions.md` | `DS-ADR-27`: the typed stream, its scheme, and its shard-key rule |
| `O7d` | `docs/dataset/implementation/pipeline/extraction/graph-persistence.md` | `#graph-artifact-hash`: the byte stream and the hash order |
| `O7d` | `docs/dataset/implementation/pipeline/extraction/graph-completeness.md` | §8 report: `graph_artifact_hash_scheme` |
| `O7d` | `docs/dataset/implementation/pipeline/02c-build-cad-graph.md` | The shard key and the memory measurement |
| `O7d` | `docs/dataset/implementation/artifacts.md` | The report's hash and scheme fields |

## 11. The rerun budget

A fix-and-rerun round is the unit of work, not a full pass. Debugging the w5
release on 2026-11-29 spent a 15-minute pass on each of six consecutive fixes,
and the owner's expectation is explicit and recorded here so it stops being
renegotiated per fix:

- **A fix-and-rerun round must cost under 2 minutes**, end to end, on a warm
  cache. Fifteen minutes is a defect in the tooling, not the price of the work.
- **Expect 10 to 30 rounds in one debugging session.** That is the optimistic
  count, so the budget is 20 to 60 minutes of recompute for a whole session, not
  one pass per round.
- The lever is always the same: a change must recompute the units whose rows can
  change and reuse every other unit. `02b` does it through the dev key,
  `02c` through graph identity, and `03b` through the unit cache merged
  2026-11-29; `02a` still re-runs a whole shard set when a single program's
  extraction changes.
- A round that has to change *produced rows* pays one cold pass for the changed
  stage and then returns to the budget. A round that only adds failure records
  must not pay it at all: see `O10`.

Measured on `run0007` (pool of 1,500 programs, `--jobs 3`, warm cache): `01a`
12.6 s, `02a` 0.26 s, `02b` 16.7 s (1,475 units reused), `02c` 29 s,
`03a` 62 s, `03b` 354 s, `03c` ~330 s, `04` 7.0 s. The 354 s and 330 s are the
two items that break the budget; `02a` at 0.26 s shows what a correct unit cache
looks like.

**Measured round, 2026-11-29 19:00.** Forcing `02a` and `02c` with `--no-cache`
on `run0007` closed `05` reconciliation and exported the release: `02a` 7.9 s
with 1,475 rows and **25 failure records**, `02c` 232.3 s with 1,214 rows and
**76 failure records**, then `05` 1.8 s. The whole round was **256 s**, and
`03b`/`04` did not run at all because their inputs' `parts_sha256` had not
moved. That is the budget working: the failure records had always been correct,
only the cached copy lost them.

| Item | Change | Owner document | Pass condition | Depends |
|---|---|---|---|---|
| `O10` | **Implemented 2026-11-30.** A pipeline stage's cache entry must carry its failure records. `02a` wrote them to `<stage>/failures/` outside the per-shard part directory, and the directory cache stores and restores only the part, so a cache hit returned the shard's rows with no failure records: `run0007` finished `02a` in 0.26 s with 25 rejection rows in `ast_program.parquet` and `failure_count: 0`, and `05` then read 1,500 entered, 1,475 left, 0 recorded. `02c` was short 76 programs with no failure record for the same class of reason. `02a` and `02c` now write `failures.parquet` inside the shard part; a part or cache entry without it is incomplete and is rebuilt; legacy standalone failure files are removed by the next pass. | [`02a-extract-cadquery-ast.md`](../../../docs/dataset/implementation/pipeline/02a-extract-cadquery-ast.md); [`02c-build-cad-graph.md`](../../../docs/dataset/implementation/pipeline/02c-build-cad-graph.md); [`artifacts.md`](../../../docs/dataset/implementation/artifacts.md) for the part layout | A stage part directory holds every table its shard produced, failure records included; `ScanPipelineStageParts` finds the in-part failure table; a cache-hit rerun of `02a` and `02c` reproduces `failure_count` exactly; a pre-fix part or cache entry is rebuilt rather than reused | `O8` |
