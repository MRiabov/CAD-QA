# Test fixtures

Programs the tests run over. There are three sets, kept apart: a pipeline
fixture pool, coverage fixtures, and rejection fixtures.

## Pipeline fixture pool

**Status:** `exists` — `pipeline-pool.json`, read by
`generator/internal/run/end_to_end_test.go`.

The end-to-end and stage tests read a committed copy of a few CADEvolve rows,
not the downloaded cache. `pipeline-pool.json` carries, per row, the `01a`
metadata fields, the program text `01c` would fetch, and the typed packet that
replaces the fetch. The test writes a three-row `cadevolve_sources.parquet` from
the file into a temporary directory and passes it as `--external-dataset`, so
the production Parquet reader is real and the 507 MB cache is not required.

The rows are copied from the pinned cache once, not invented: `source_id`,
`source_collection`, `path_family`, `source_feature_tags`, `generator_id`, and
`normalized_source_code_hash` keep the cache's values, and the program text is
the cache's normalized code. The file names the rows, so the pool is
deterministic. The fixture records the small-run `SelectionPolicy`
(`active_count`, `collection_minimum`, `usable_floor`) because the release
defaults cannot select three programs.

The fixture carries its own `cache_revision` and `cache_schema_version`, and the
test's manifest declares them, so `01a`'s revision check is exercised against a
real file rather than bypassed.

The pool is input for the end-to-end and stage seams. It is not a golden record
and not the coverage fixture set below. It does not enter `run_id`.

`release-checks-skeleton.yaml` is the P0-W2 check policy fixture: `version: 1`,
`validation_mode: skeleton`, and an empty `checks` list. The end-to-end test
passes it as `--checks`. It is not a production policy; it exercises the
skeleton checks in
[`../../05-validate-and-export-release.md`](../../05-validate-and-export-release.md#validation-modes).

## Coverage fixtures

**Status:** `exists` — `coverage-fixtures.json`, fourteen programs.

Programs that define what the support table means by "supported". See
[`../00-support-tables.md`](../00-support-tables.md) for the test contract.

A fixture is one CadQuery program and its `program_sha256`. It is chosen from
the pinned pool for a capability it exercises, and it is representative rather
than degenerate. Its `source_id` is the row that survives the pool's duplicate
rule (`01b` select program pool step 1): `01b` rejects a required ID excluded as
a duplicate, and several corpus rows share one normalized program text. A
fixture whose row loses that rule names another member of the same duplicate
group, whose `01d` output is byte-identical, so the program and its hash do not
change.

Each fixture covers at least one of:

- several solid states, for provenance and effect answers;
- a pair measurement for `distance`, and the derived `angle` and `distance`
  predicates;
- a CadQuery profile;
- a CadQuery workplane;
- a feature-added region.

The graphs are derived by `02a` extract CadQuery AST, `02b` execute CadQuery,
and `02c` build CAD graph, and written to a temporary directory. No Parquet is
committed here, and no cache is involved.

### File format

`coverage-fixtures.json` is one document:

| Field | Meaning |
|---|---|
| `fixture_set_version` | Format version. Bumped when a field changes meaning. |
| `cache_revision` | Label of the pinned pool the rows were copied from. |
| `cache_schema_version` | Pool schema, matching `01a`'s expected value. |
| `pool_row_count` | Row count of the pinned pool, so a replaced pool is visible. |
| `programs` | The fixtures, in no meaningful order. |

Each program carries the `01a` metadata fields unchanged (`source_id`,
`normalized_archive_member_path`, `source_subtree`, `source_collection`,
`path_family`, `source_feature_tags`, `generator_id`,
`normalized_source_code_hash`), so the row can be found in the pinned pool
without a second copy of the cache. It carries five fields of its own:

- `fixture_id` — a stable short name, unique in the file, used by a failure
  message instead of a hash;
- `capabilities` — why the program was chosen, from the closed list above;
- `normalized_code` — the pool text `01c` would fetch;
- `normalized_text` — the `01d` output, which is the program text a consumer
  runs;
- `program_sha256` — SHA-256 over the exact bytes of `normalized_text`.

`program_sha256` is checked, so an edited fixture fails: `01d` defines it as the
hash of the normalized bytes, and the fixture stores those bytes.
`generator/internal/run/fixtures_test.go` recomputes it, requires the file to
end with exactly one newline, and keeps `fixture_id`, `source_id`, and the hash
unique.

The closed capability list is declared on the fixture that exercises it. The
test fails when the list grows and a capability is neither declared nor
recorded.

### Coverage

| Fixture | Solid states | Pair relation | CadQuery profile | CadQuery workplane | Feature-added region |
|---|---|---|---|---|---|
| `circle-loft-bore` | 3 | yes | yes | yes | yes |
| `polyline-bracket` | 2 | yes | no | yes | yes |
| `cylinder-loft-counterbore` | 3 | yes | yes | yes | yes |
| `box-intersect-extruded-circle` | 4 | yes | yes | yes | yes |
| `two-circle-loft` | 2 | yes | yes | yes | yes |
| `gusseted-lattice` | 3 | yes | yes | no | yes |
| `chamfered-box` | 2 | no | no | no | no |
| `triangular-finned-box` | yes | no | no | no | no |
| `filleted-notched-box` | yes | no | no | no | no |
| `shallow-pocket-box` | yes | no | no | no | no |
| `revolved-spool` | yes | no | no | no | no |
| `chamfered-cylinder` | yes | no | no | no | no |
| `perforated-ring` | yes | no | no | no | no |
| `slotted-tube` | yes | no | no | no | no |

`chamfered-box` is the P1-valid edge-length witness. Its chamfer is a
topology-changing operation, so the answer dependency chain passes R-5 and the
fixture supports `edge/length` at steps 8 and 9. `polyline-bracket` is P0-only
for shape-required answers: its two extrudes have no topology change and fail
R-5. The other expanded fixtures are P1 cell witnesses: they cover observed P1
cells the six extraction-capability fixtures did not produce, including region
and vertex answers at steps 4–7, `relation` at step 3, `aggregation` at step 9,
and the remaining edge identity and position cells.

`pair_relation` means the graph carries the face pairs the pair-answer search
reads: the stored `distance` residue and the derived `angle` and `distance`
predicates (`graph-content.md` section 4.1). The constructor re-projects the
chain against the reference set a clue binds, so the capability is the pair
data, not a pinned task.

## Rejection fixtures

**Status:** `exists` — `rejection-fixtures.json`, one program.

A rejection fixture is the opposite of a coverage fixture: a deliberately
degenerate program that must be rejected. The two sets are kept apart, so a
degenerate program cannot make a support-table cell look supported.

Each program records the rejecting pipeline stage and the failure it must
produce:

| Field | Meaning |
|---|---|
| `fixture_id` | Stable short name, unique in the file. |
| `rejects_at` | Pipeline stage stem that must reject the program, or the definition the program supports. |
| `expected_reason_code` | The failure reason that pipeline stage's contract closes. |
| `expected_disposition` | `corpus_defect`, `extractor_gap`, or `by_design`. |
| `program_text` | The program, in `01d` normalized form. |
| `program_sha256` | SHA-256 over `program_text`, as in the coverage set. |

`program_text` is a pool-shaped program rather than a pool row: the rejection
set exists to test the extractor, and a degenerate program is authored for that,
not copied from the pool.

The set starts with one program, `no-solid-state`: a sketch that never becomes a
solid. `02b` must reject it with `no_state` and disposition `corpus_defect`,
because a program with no solid state cannot carry a task
([`../../02b-execute-cadquery.md`](../../02b-execute-cadquery.md#failure-tombstone)).

### The margin is not a program fixture

The clear-case margin is a definition rule — `predicate_margin` in
[`03b`](../../03-task-generation/03b-construct-task-definitions/a-construction.md#clear-case-margin)
— not a pipeline stage that rejects a program. This file used to place a
tangent-cut program here with an assertion in
[`02c`](../02c-build-cad-graph.md). Two facts retire that fixture (`MC-82`):

- **`02c` has no margin filter.** It emits every pair its reference classes
  produce and records the tolerance on the row, so a below-margin pair is a
  relation the constructor must refuse, not a row the graph omits.
- **A tangent cut produces no below-margin predicate.** Four tangent-cut
  programs — a cylinder tangent to a face, a bore whose wall is tangent to a
  face, a sphere tangent to a face, and a cylinder unioned tangent to a face —
  pass `01d` to `05` unchanged. The tangent bore is numerically wrong rather
  than undecided: cutting an `r = 2` bore at `x = 3` from a 10 mm box removes
  half the cylinder's volume and leaves a spurious mid-plane face, while every
  pair in the resulting graph is exactly decided. The margin has nothing to
  reject there, so no pipeline stage can be contracted to reject the program.

The margin is therefore tested at definition level with constructed relation
rows below, at, and above the bands, the way the point-probe filter is tested
with constructed probe rows; `test_03b_predicate_margin` names it. The rejection
set keeps only programs a pipeline stage is contracted to reject, because a
fixture that records a pipeline stage nothing implements is a promise rather
than a test.
