# Task reasoning step support table tests

**Parent:** [`00-testing-strategy.md`](00-testing-strategy.md).

**Contract under test:**
[`../../task-step-support.md`](../../task-step-support.md).

This is the one cross-cutting test in the directory. The support table is an
observation over the fixture set, derived inside the run by `03a`, not the
output of `03b`. It is a run artifact read by `05`; it is not copied into the
release.

## What is proven

The support table is an observation: it records what the constructor produced
over the coverage fixture set. Two tiers keep it honest at different costs.

| Tier | Proves | Needs CadQuery | Runs |
|---|---|---|---|
| Structural | the table is complete and well-formed | no | every commit |
| Witness | the table is what the constructor actually produces | yes | the generation job |

The structural tier cannot prove that a value is impossible. Under the observed
definition nothing forbids a cell, and a reason code explains an absence rather
than establishing one. The witness tier establishes the table; the structural
tier makes a witness failure readable, because a missing row is a table defect
while a present cell no fixture produces is a missing capability.

## Fixtures

A fixture is a **program**, not a graph:

- committed under [`fixtures/`](fixtures/) as program text plus its
  `program_sha256`; the hash is checked, so an edited fixture fails;
- chosen from the pinned pool for a capability it exercises: several solid
  states, a pair relation, a CadQuery profile, a CadQuery workplane, and a
  feature-added region. One program may cover several capabilities;
- representative, not degenerate. A solid built only to make one cell true is
  not a fixture.

The graph is derived, never committed: `02a` extract CadQuery AST, `02b` execute
CadQuery, `02c` build CAD graph, written to a temporary directory. No Parquet
enters the repository. The [fixture cache](00-testing-strategy.md#fixture-cache)
restores a graph or a derivation whose inputs are byte-identical to an earlier
run; the entry key names every input, so an input change is a rebuild rather
than a hit.

Because a fixture is a pool program, the run's `02c` output already contains its
graph. A fixture without an accepted graph fails `03a` and names the fixture; it
is not a missing capability.

## Expected table and produced table

The checked-in expected tables are `pipeline/testing/support-table.json` for P0
and `pipeline/testing/support-table-p1.json` for P1. Each has one row per
dimension value and task reasoning step count, with `supported` and
`reason_code`, over the implemented vocabulary with `implementation_scope` per
row. **Status:** `exists` — the P0 table carries steps 1–5, and the P1 table
carries steps 1–10 under the P1 scope-only validity gates. A P2 table is added
with its requirement marks.

The witness tiers are `TestSupportTableOverCoverageFixtures` and
`TestSupportTableOverCoverageFixturesP1`. They build each committed fixture's
graph at the tier's scope and compare the derivation with the table. The tier
still derives and compares on every run; it restores the derivation from the
fixture cache only when the derivation key is unchanged, and
`CADQA_TEST_CACHE=off` forces the cold derivation the CI control job runs. The
P1 tier is opt-in because deriving ten steps over the P1 fixture set is slower
than the default Go test timeout: set `CADQA_P1_SUPPORT_TIER=1` to run it.
Regenerate the P1 table with `CADQA_SUPPORT_TABLE_P1_OUT`.

The P1 fixture set includes witnesses for the cells current P1 rollouts actually
produce, not only the five extraction-capability fixtures. It covers
`edge/length` at steps 8–9 through `chamfered-box`, whose chamfer passes R-5,
and the other P1 cells observed on the release pool.

It is reviewed like code. A diff claims that a value became supported or
unsupported, and the reviewer asks which fixture changed.

The produced table is one Parquet file at
`<run>/03a-allocate-task-quotas/support/support.parquet`, written by `03a`,
over the one implemented vocabulary and the policy's declared step set. It
carries the same row schema as the expected table. The same pass writes the
split-independent joint table at
`<run>/03a-allocate-task-quotas/support/joint-support.parquet`. `05` reads the
marginal table and records its schema version and hash; the release directory
does not contain a copy.

## Tier 1 — structural

No fixtures, no geometry. For every row of the produced table:

- every implemented value at every step in the policy's declared step set has a
  row, and no row is above the constructor's vocabulary or outside the step
  set; `implementation_scope` is metadata, not the admission test (`TG-33`);
- an unsupported cell carries a reason code from the closed set in
  `task-step-support.md`, a supported cell carries a witness fixture hash, and
  `reason_code` is null exactly when `supported` is true;
- when several fixtures produce a cell, the witness is the smallest fixture
  `program_sha256`; when several reasons apply, the row carries the first in the
  contract's precedence order;
- `implementation_scope` matches the requirement priority mark that landed the
  quota value, and no row is filtered by it;
- the joint table has one row per `(step, category, meaning)` at or below the
  step set, a supported row's witness uses an implemented clue type and
  reduction form, and the joint set is a subset of the marginal supported cells;
- the table has one schema version and one row shape, and its metadata names the
  constructor version, the fixture set hash, and the scope; the plan records
  the balance policy whose step set produced the rows.

For the run:

- `03a` writes the table before the quota plan part, and the plan records
  `support_schema_version` and `support_table_sha256`;
- `05` rejects a table whose hash or schema version differs from the plan's;
- the release directory has no `support/`;
- a coverage or balance row for a support cell carries `supported_cell` and
  `reason_code`;
- a rerun over the same fixtures and constructor version writes byte-identical
  rows.

A missing row, a reason code on a supported row, or an absent cell with no
reason fails. A present cell is not checked here, because only a fixture can
establish one.

## Tier 2 — witness

1. Build the graph for each fixture program. A build is a `02a`/`02b` worker
   pair plus the in-process `02c` pass; the tier builds up to four fixtures at
   once and memoizes each graph per program, scope, and input version for the
   life of the test binary, so a program is built once no matter how many tests
   name it. The derivation then runs one unit per fixture, up to the CPU count,
   so the witness tier uses the same concurrent derivation as a run
   ([`a-support-derivation.md#derivation-concurrency`](../03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#derivation-concurrency)).
2. Fail if a fixture program has no accepted graph, naming the fixture.
3. Run the constructor over each graph for the cells its census claims.
4. Record every cell that produced at least one valid task.
5. Assert that the union of observed cells over the fixture set equals the set
   of expected-present cells at the run scope.

A cell expected present but not observed names the missing capability and the
fixtures that were tried. A cell expected absent but observed means the table is
stale: the constructor produced that cell, so the expected table is regenerated
and reviewed.

## Fixture growth

When a value is added to the vocabulary, the expected table gains rows. If no
fixture can produce them, the tier 2 failure names the missing capability, and
the fixture set grows by one program. That is the cost of the approach: the
fixture set follows the vocabulary, not the cell count.

## What this does not prove

- That the pool has enough instances. That is a coverage question in `05`
  validate and export release.
- That a value appears in a particular release. That is the coverage check.
- That the release is balanced. That is the conditional share over the supported
  set, checked in `05`; this table only supplies the denominator.
- That an in-scope capability is realized by at least one accepted graph. That
  is `extraction_capability_coverage`: this table records what the fixture set
  can construct, and a fixture graph that lost a capability reads as unsupported
  here.
- That every
  [P0 task vocabulary matrix](../../../requirements/views/p0-task-vocabulary.md)
  row has P0 task vocabulary evidence. That is the `P0-W4b` pass condition
  (`DS-REQ-42`); this table can only mark a cell unsupported.
- That a task is natural or well worded. That is the review gate.
