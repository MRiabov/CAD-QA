# Residual sample tool

**Status:** `available`, contract written 2026-11-28. The tool draws the dataset
release geometry residual-defect sample and writes the dataset release geometry
residual ledger. It closes the operational half of `MC-91`; the ledger schema
and the sampling policy are owned by
[`release-dataset-contract.md`](../../requirements/release-dataset-contract.md#dataset-release-geometry-residual-ledger).

## 1. What the tool proves

The task review ledger is stratified by what the team already knows to look for.
The absence ledger is exhaustive over what is known to be missing. Neither can
find a geometry defect class nobody named. The residual sample draws programs
uniformly from the pinned dataset release program pool and compares the
persisted CAD graph with a plain CadQuery/OCP recomputation. A clean sample
bounds the share of the pool with a defect the differential can detect; it does
not claim the differential sees every defect.

The tool is a manual-verification tool, not a pipeline stage. It is not imported
by the generator, and its output is an internal control document, not a consumer
release artifact.

## 2. Invocation

```bash
uv run python tools/manual-verification/residual_sample.py \
  --run-dir runs/run0001 \
  --output runs/manual_verification/residual-sample \
  [--sample-size 300] \
  [--sample-seed cadqa-residual-v1] \
  [--sample-kind sample|census] \
  [--differential-cache runs/cache/residual-differential]
```

`--run-dir` is required. The tool reads the run's manifest, `01c` pool, graph
parts, and release table from it. `--output` defaults to
`runs/manual_verification/residual-sample/<run_id>/`; the ledger is written
there and copied by `05` into the release as `residual-ledger.parquet`.

`--sample-size` defaults to `min(pool_size, ceil(3 / bound_p))`, which is 300 at
`bound_p = 0.01`. A smaller value is allowed for a dry run but the ledger
records `sample_size`, and `05` blocks a release whose sample is below the
policy size. `--sample-kind census` draws every pool program and is preferred
when the differential is affordable.

`--sample-seed` is recorded in the ledger. The default is the canonical string
`cadqa-residual-v1`; the seed is a tool input, not a hidden constant, so a
reviewer can reproduce the draw. A different seed is a different draw and a
different ledger, not an edit.

`--differential-cache` caches per-program differential reports by
`(program_sha256, graph_artifact_sha256, differential_version,
tolerance_policy_sha256)`. The graph artifact hash is in the key because a graph
rebuilt from the same program can carry different measurements; keying by the
program alone would replay the old graph's report after a graph-rule change. A
cache hit is a row of the ledger, not a skipped program.

The tool prints the run directory, the pool hash, the draw seed and hash, the
sample size, and the output path before it exits. It exits 0 when it writes a
clean ledger and 1 when a comparison is a mismatch or an input is malformed; the
ledger is written in both cases so the mismatch is inspectable.

## 3. Inputs

The tool reads exactly these inputs:

- `<run_dir>/run.json` for `run_id`, `implementation_scope`,
  `tolerance_policy_sha256`, and the component versions;
- the pinned `01c` pool parts, `<run_dir>/01c-fetch-program-pool/parts/`, for
  the program set and each program's normalized text;
- the `01d` normalized program row, for `program_sha256`;
- the `02c` graph parts, `<run_dir>/02c-build-cad-graph/parts/*/`, for the
  persisted nodes, relations, and measurements;
- the `02b` runtime parts, for the state and entity tables the graph was built
  from, when the differential needs the state identity;
- the release table `<run_dir>/release/current/release.parquet`, only when it
  exists, for the release program pool filter. `05` writes the table under
  `release/<release_id>/` and points `release/current` at it; the `05` pipeline
  stage directory holds no release table. The tool does not require a release to
  run: a pre-release run draws from the pinned `01c` pool and records
  `release_id` as the computed id for the release the run would produce.

The **pinned dataset release program pool** is the selected program set the
release would draw tasks from: the `01c` pool rows whose `program_id` appears in
the release table when a release exists, otherwise the programs with an accepted
`02c` graph. The tool records which of the two it used in `draw.json`.

A pre-release run has no release table, and the full `01c` pool includes
programs that were rejected before a graph existed; those have nothing to
compare. The accepted-graph set is the conservative choice: it is a superset of
any release's program set, so a clean census bounds the release pool too, and a
rejection is accounted for by the dataset release absence ledger rather than by
this ledger.

## 4. Draw

The draw is uniform without replacement and is exactly the rule in the release
contract:

```text
sample_seed   = the recorded seed
sample_size   = min(pool_size, ceil(3 / bound_p))
order         = sort pool by sha256(utf8(sample_seed) || utf8(program_id)) ascending
draw          = first sample_size programs in order
```

`||` is concatenation with no separator. `pool_sha256` is the SHA-256 over the
canonical JSON of the sorted `[program_id, program_sha256]` pairs. `draw_sha256`
is the SHA-256 over the canonical JSON of the drawn pairs in draw order.
`sample_kind` is `census` when `sample_size == pool_size` and the tool drew
every program, otherwise `sample`.

The draw is reproducible from the three recorded fields `pool_sha256`,
`sample_seed`, and `draw_sha256` alone. `05` does not read the pool; the
reviewer checks the draw against the `01c` artifact with those fields.

## 5. The differential

The **CAD graph kernel-oracle differential** compares the persisted graph with a
plain CadQuery/OCP recomputation of the final solid state for one program. It is
one function, versioned as a unit, not a collection of ad hoc checks:

| Version | Compared set |
|---|---|
| `cadqa-graph-differential-v2` | Final solid state entity counts by entity kind; face/edge/vertex incidence; the P0 per-entity measurements in the measurement catalog: state volume, bounding box, centroid and counts; face area and centroid; edge length and centroid; vertex centroid. Only the solid state has a bounding box (`DS-ADR-24`). |

The differential deliberately does **not** compare AST provenance, effect
deltas, CadQuery workplanes, CadQuery selectors, pair relations, pair
`distance`, regions, or CadQuery profile areas. The completeness report owns
their presence, the extraction-graph oracle set calibrates their rule table, and
a per-cell verified set is `P2-W4`. A change to the compared set is a new
`differential_version`; the tool refuses to write a ledger whose
`differential_version` differs from the implementation's declared one.

The recomputation executes the normalized program with plain CadQuery in one
process per program, isolated by a fresh namespace, and captures the same state
the graph names. It uses the run's `TolerancePolicy` and records
`tolerance_policy_sha256`. A comparison outside tolerance, a missing graph row,
or an orphan graph row is a mismatch; the row carries the compared row kinds
that disagreed. Validity is not a compared field: `02c` rejects an invalid final
state before the accepted-graph pool exists, so pool membership carries the
validity rule
([`validation.md#invalid-final-state`](../pipeline/extraction/validation.md#invalid-final-state)).

The tool writes one report per program under
`<output>/differential/<program_sha256>.json` and names it in the ledger's
`evidence` column. The report lists the compared rows, the expected and actual
values, and the tolerance used. It is a diagnosis, not a second ledger.

## 6. Release identity

The ledger requires `release_id`, and the sampler may run before `05` writes the
release. The tool and `05` therefore share one helper:

```text
release_id(run_manifest) = "cadqarel:" + sha256(canonical_json(release_inputs))
```

`release_inputs` is exactly the input list in
[`release-dataset-contract.md` §7.1](../../requirements/release-dataset-contract.md#71-release-identity):
`generator_version`, `implementation_scope`,
`external_dataset_manifest_sha256`, `balance_policy_sha256`,
`prompt_template_version`, `prompts_yaml_sha256`, and `release_seed`. The Go
helper lives beside the release code; the Python tool mirrors it, because the
generator is not imported by a devtool. The two cannot drift silently: one
fixture is pinned as a constant in `release_id_fixture_test.go` (the `05`
package) and in the Python test, so a change to either formula fails a test. The
tool reads the external dataset manifest hash and the policy file hashes the
same way `05` does; a missing input is an error, not a null `release_id`.

Because the release identity is a function of declared inputs, a pre-release run
can compute the id the release will have. `05` recomputes it at export and
blocks if the ledger's `release_id` differs.

## 7. Output

The tool writes:

```text
<output>/
  residual-ledger.parquet
  differential/<program_sha256>.json
  draw.json
```

`residual-ledger.parquet` has exactly the columns of the release contract's
[geometry residual ledger](../../requirements/release-dataset-contract.md#dataset-release-geometry-residual-ledger),
one row per drawn program in draw order. Every row carries the same `run_id`,
`release_id`, `sample_seed`, `pool_sha256`, `pool_size`, `sample_size`,
`sample_kind`, `bound_p`, `draw_sha256`, `differential_version`, and
`tolerance_policy_sha256`; those are sample-level values repeated on each row so
a row is self-contained.

`draw.json` is a small control document naming the inputs, the pool filter, the
seed, and the output path. It is not part of the ledger and not copied into the
release. The tool writes the ledger atomically: a temporary file followed by a
rename.

A mismatch is never dispositioned in the ledger. The review gate blocks every
mismatch, so a legitimate mismatch is fixed in the differential contract or the
generator, not waived.

## 8. Test contract

The tool's tests live in `tests/manual_verification/` because the tool is a
Python devtool. They cover:

- `test_residual_sample_draw_is_uniform_without_replacement` — a synthetic pool
  of 1,000 programs draws 300 distinct programs in the recorded order, and the
  draw recomputed from `sample_seed`, `pool_sha256`, and `draw_sha256` is the
  same.
- `test_residual_sample_census_is_exact` — a pool of 12 with `sample_kind:
  census` draws all 12, sets `sample_size = pool_size`, and the ledger has one
  row per program.
- `test_residual_sample_seed_cycle` — two seeds produce different draws on the
  same pool; the same seed reproduces the same draw.
- `test_residual_sample_differential_version` — a changed compared set is a
  different `differential_version`, and the tool refuses an implementation whose
  declared version disagrees with the ledger.
- `test_residual_sample_release_id_agrees_with_export` — the tool's pre-release
  `release_id` equals the `05` helper's id for the same manifest, and a changed
  release input changes both. The parity is pinned by one fixture and one
  constant in `release_id_fixture_test.go` (the `05` package) and the Python
  fixture test, so neither implementation can drift alone.
- `test_residual_sample_mismatch_names_kinds` — a graph with a missing face
  centroid and an extra edge writes a `mismatch` row whose `mismatch_kinds`
  names both, and the ledger has `status: mismatch`, not a disposition.

The tests do not run the real kernel for the draw, seed, or identity cases. The
differential case uses one small committed program and a synthetic graph because
it needs CadQuery; the test owns the assertion, not the tool.

## 9. What this does not prove

- That the graph is correct outside the compared set. The completeness report
  and the extraction-graph oracle set own that.
- That the sample is representative beyond the pinned pool and the recorded
  seed.
- That a clean sample finds a defect class the differential cannot see.
- That a program the pool rejected is defect-free. `02c` rejects an invalid
  final state as `invalid_final_state` (`corpus_defect`) and a degenerate one as
  `degenerate_final_state` (`corpus_defect`), so the accepted-graph pool the
  sample draws from carries only valid, non-degenerate final states and the
  differential does not compare `is_valid`; validity and degeneracy are
  pool-membership rules. A rejected program is accounted for by the dataset
  release absence ledger, not by this ledger
  ([`validation.md`](../pipeline/extraction/validation.md#invalid-final-state)).
- That the release can export. `05` owns the release gate and the arithmetic
  check.
