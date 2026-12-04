# 03a/a support derivation — test contract

**Parent:** [`README.md`](README.md).

**Contract under test:**
[`../../../03-task-generation/03a-allocate-task-quotas/a-support-derivation.md`](../../../03-task-generation/03a-allocate-task-quotas/a-support-derivation.md),
with the census in
[`../../../03-task-generation/algorithm/program-capability-census.md`](../../../03-task-generation/algorithm/program-capability-census.md).

## Tests

`test_03a_census_is_not_re_derived_on_a_fast_replan` — the test mutates the
graphs after the first plan, then replans in the fast loop. `family_profiles`
and `program_census` keep their first values, because the graph batch did not
change. A slow round that adds one program to one new family adds only that
family's capability profile and leaves the others byte-identical.

`test_03a_census_entry_is_keyed_by_graph_hash` — a program whose
`graph_identity_sha256` changes gets a new census entry; a program whose hash is
unchanged keeps its entry. `03b` reads the entry instead of deriving the census
again, and a stale entry is not used.

`test_03a_census_reads_each_shard_part_once` — a fixture writes two programs
with different capabilities into one `02c` shard part. Both programs get their
own census entry and their own step bounds from that one part, and a plan built
with `--jobs 1` is byte-identical to one built with `--jobs 8` over several
parts. The benchmark `BenchmarkShardCensus` (skipped unless
`CADQA_GRAPH_SHARD_DIR` names a `02c` part) reports the decode cost of the part
so a per-program re-decode regression is visible.

`test_03a_census_drops_rows_no_answer_reads` — the same program is written
twice, once with the relation and measurement rows a census answer reads and
once with an added `endpoint_of` relation and an added `distance` measurement,
neither of which any census answer reads. The two censuses are equal, and the
second graph retains neither the unread relation nor the unread measurement
while keeping the `has_edge` relation and the `area` measurement. The census
therefore sees the closed read set
(`03a`/`a-support-derivation.md#decode-cost`) and nothing else. `StreamParquet`
in `generator/internal/shared` is tested for row order, chunking, and error
propagation (`TestStreamParquet*`).

`test_03a_support_values_come_from_the_derivation` — the plan uses the
`supported_values` the support-table derivation returns, not a scope file or a
second grammar typed model. A value the constructor does not implement has no
row; a value it implements has a row whatever `implementation_scope` label it
carries (`TG-33`).

`test_03a_support_derivation_is_independent_of_jobs` — two fixtures derived with
`--jobs 1` and with `--jobs` above the fixture count write the same marginal and
joint rows, including the witness hashes, so the fixture order of the merge is
the only order that decides a row. A changed `--jobs` is not a support-cache
miss, because concurrency is a scheduling input the derivation key does not
name. Each unit streams its part for its own rows, so a fixture derived in
parallel performs the same construction work as one derived alone, and a part
that also holds a sibling program's rows yields a view with only the fixture's
rows (`TestLoadGraphReadsOneProgramFromAPart`).

`test_03a_support_uses_the_run_scope_gates` — the derivation runs the
constructor with the table's `implementation_scope`, so a cell is supported only
by a witness the run's own validity gates accept. A fixture whose only
shape-required witness fails the P1 `shortcut_resistance` validity gate supports
the cell in a P0 table and is unsupported in the P1 table; the P1 table never
marks a cell supported by a witness `03b` would reject.

`test_03a_support_unknown_is_not_absent` — a derivation whose search cap admits
no definition records `unknown_budget`, not `no_valid_construction`; a cell
whose candidates are all resolved and prove none keeps `no_valid_construction`.
A larger cap that produces the definition turns the row supported with a
witness.

`test_03a_support_table_identity` — `03a` writes the support table before the
quota plan part, the plan records its SHA-256, and a plan or table whose hash
differs from the other is rejected. A fixture program with no accepted graph
fails `03a` and names the fixture rather than marking its cells unsupported.

`test_03a_support_table_restores_from_the_cache` — a second run whose balance
changes only the task count restores the cached support pair, proven by a
sentinel witness in the cached marginal table reaching the run. A changed
construction limit, graph identity, step set, seed, scope, fixture set, or
constructor/derivation/vocabulary version is a miss, so a table that can differ
is never served. The key covers the derivation's whole input closure; a target,
split, or release-seed edit is not a miss because the derivation does not read
it.

`test_03a_support_outlives_the_corpus` — an implemented value whose capability
no accepted graph realizes keeps its supported marginal row. The census and
`family_profiles` record the capability as absent, and the missing cell is the
`05` `extraction_capability_coverage` miss, not a `03a` decision. The test pins
that `03a` does not narrow the implemented vocabulary to what the run's graphs
happen to offer.

`test_03a_joint_support_and_pool_census` — a category and a meaning that are
each supported at step 3 but never by one witness produce no joint row; two
marginal rows do not add up to a cell. A joint row whose witness uses a clue
type the constructor does not implement is unsupported. A supported joint cell
with no program in the split at that step is recorded as a plan-time
`capability_deficit` with `remaining = 0` and is not written as a `03b` request.
A P1-clue witness marks the same joint table, not a separate P0 table.

`test_03a_joint_support_adds_no_decode` — the joint derivation runs against the
census the plan already carries: a plan with and without the joint row decodes
the same `02c` parts and performs no CadQuery execution, and the joint work does
not grow with the dimension product.

`test_03a_joint_witness_operations` — a supported joint row names the ordered,
deduplicated clue operations its witness applied, including a comparison’s
reference predicate; a categorical reference filter adds no operation. An
operation that appears in no supported row at a step has no operation target at
that step and is reported as unproven, not demanded.

`test_03a_operation_quota_targets` — the operation volume is
`release_tasks × (step - 1)`, the owner weights normalize over the admitted
witness operations at the step, and the row carries the coverage floor. An
operation that only an unadmitted cell carries gets no target.

`test_03a_support_p1_expected_table` — the P1 expected table is derived at P1
scope over the expanded coverage fixture set and compared by the opt-in
`TestSupportTableOverCoverageFixturesP1` tier. The table covers all marginal
cells observed in current P1 rollouts, including `edge/length` at steps 8–9
through `chamfered-box`; a P0-only witness such as `polyline-bracket` does not
support a P1 cell.

`test_03a_p1_step_rows` — a policy whose step set reaches 10 writes rows
through step 10; a 1–5 policy table has no row above step 5. A plan that
declares 7–9 needs a policy whose step set includes them and plans those
quotas; a declared step with no supported row in the implemented table is an
input error. The step set is policy, not a scope constant
([`DS-ADR-28`](../../../../decisions.md#ds-adr-28--task-reasoning-step-counts-are-policy-values-not-scope-constants)).

**Blocked by [`03a Q1`](../../../../open-questions.md#p1):** on current `main`
at the previous 64-fact trim the six fixtures supported steps 1–8 and no cell at
9 or 10; at 1,024 facts they support 12 marginal rows at both 9 and 10
([`a-support-derivation.md`](../../../03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#q1--the-upper-end-of-the-p1-tail-is-still-undecided)).
The test's declared-step rows are provable at 1,024 and not at 64; the tier
stays open until the owner adopts the fact cap.

**TDD pin:** pins census reuse, the graph-hash key, and the single support
derivation before `03a` exists.

## What this does not prove

- That the support table is correct. That is
  [`../../00-support-tables.md`](../../00-support-tables.md).
