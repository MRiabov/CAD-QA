# Support and capability derivations

**Parent:** [`README.md`](README.md).

## Program capability census

`03a` derives the
[program capability census](../algorithm/program-capability-census.md) from the
graphs it already reads. The census is not an input and not an artifact: it is
one function, called here and in `03b` construct task definitions.

For each active program the census answers which target categories, clue
constructors, clue reduction forms, measurements, answer meanings, and point
probes the graph has. A `02c` part is a shard that holds many programs, so
`03a` decodes each shard part once and derives the census of every program it
holds; a program never re-decodes its siblings' rows. Shard parts decode
concurrently up to `min(--jobs, part count)`, and the per-program entries merge
in `program_sha256` order. `03a` stores the per-program census in
`program_census` and the union per family in `family_profiles`. It uses the
projection for split capacity and target feasibility, not for a per-family
quota: the scheduler selects programs against the split's target ledger
(`TG-20`, `TG-22`). `03b` reads the program's entry rather than deriving the
census again.

The census is an upper-bound filter: a capability present in the graph is not a
task the constructor will produce. The measured capability profile is the
lower-bound and yield record. `03b` writes it per program, keyed by program
hash, graph identity, constructor version, and the cell's measurement inputs;
policy, seed, target, split, and family are scheduling inputs and are not part
of its identity (`DS-ADR-07`). The capability profile stores
`measured_max_task_reasoning_step_count`, `probe_status`, `attempt_count`,
`accepted_count`, `probe_success_rate`, and `expected_attempts`. Do not
duplicate the census fields in the capability profile.

A fast-loop replan does not derive the census again: the graph batch has not
changed and both `program_census` and `family_profiles` are already in the plan.
A slow-loop round derives it only for the programs the round adds. `03c` resolve
deficits reads the family roll-up for a first capability check and the measured
per-program capability profile for the program-level answer.

### Decode cost

A `02c` part holds every program of its shard in three tables, so the census
decodes far more rows than it retains. The replan path is the one place where
pipeline work is a performance concern
([`DS-ADR-15`](../../../decisions.md#ds-adr-15--run-wall-time-is-cadquery-execution-not-graph-work)),
so the scan is bounded by two rules:

- Each table is decoded in bounded chunks through one reusable row buffer
  (`generator/internal/shared::StreamParquet`), not as one slice of the whole
  file. A part's footprint is then the retained census plus one chunk, and the
  chunk is what the `--jobs` memory bound in
  [`run-contract.md`](../../../run-contract.md#45-concurrency) scales.
- The scan keeps only the rows a census answer reads: the `has_edge`,
  `adjacent_to`, and `has_point_probe` relations, and the measurement kinds that
  `censusReadsMeasurement` in `shard_census.go` admits. A row of any other
  relation type or measurement type is decoded and dropped rather than retained,
  because no census answer reads it. A clue that reads a new relation type or
  measurement type adds it to that function; one the function omits is invisible
  to the census, not out of scope.

The measured cost is on the 1,273-graph full pool at `--jobs 1`: the census
takes 34 s and allocates 7.1 GiB, against 55 s and 45 GiB for the whole-file
read. One 94-program part peaks at 246 MiB resident, against 1.2 GiB before, so
the resident bound the run contract schedules against is 256 MiB. At
`--jobs 8` the same census takes 10–14 s on 8 cores with an 8-part footprint.

## Support-table derivation

`03a` derives and writes the single task reasoning step support table; it does
not read the table as a planning input (`TG-4`). The table is a global
feasibility and QA baseline; allocation uses the measured capability profiles
and the target ledger, not the table as a supply promise. The derivation is
defined in [`../../../task-step-support.md`](../../../task-step-support.md).

- `supported_values(task_reasoning_step_count, quota_dimension)` is the
  support-table derivation's output. `03a` derives it in-process before it
  allocates quotas, writes the table, and records its schema version and hash in
  `TaskQuotaPlan`; `05` validate and export release reads the written table and
  verifies both. There is one derivation, not a scope file plus a grammar model.
  The derivation uses the **one implemented vocabulary**; `implementation_scope`
  is metadata for the batch that landed a value, not a filter (`TG-33`). A value
  the constructor implements has a row whatever scope label it carries.

### Derivation concurrency

Each fixture is an independent unit: it streams its `02c` part for the
fixture's own rows and runs its own construction passes, so units share no
mutable state. `03a` runs at most `min(--jobs, fixture count)` units at a time
and merges their observed cells in fixture order, so the witness is still the
smallest `program_sha256` and a rerun with a different `--jobs` writes
byte-identical rows. A unit is charged 256 MiB against a budget of half of
available memory; that charge is the measured streamed-part peak
([decode cost](#decode-cost)), which bounds one program's rows plus the stream
chunk. `--jobs` is a scheduling input, so it is absent from the derivation key
and a concurrency change does not invalidate a warm table.

### Scope gates

The derivation runs the constructor with the table's `implementation_scope`, not
an empty scope. The constructor's validity rules are scope-dependent: a P1 or P2
run evaluates `shortcut_resistance` (R-5), while a P0 run omits it. The witness
must therefore be a definition the run's own scope gate accepts. A fixture whose
only witness fails the scope gate leaves the cell unsupported with
`no_valid_construction`; it does not create a coverage obligation that `03b`
rejects for the same witness. This is what keeps the table an observation of the
constructor the release runs, not of a P0 precursor (`TG-4`).

### Joint support row

The marginal rows answer “is this value constructible somewhere.” They are not
enough to plan a task: a task needs a category and an answer meaning at the same
step. The derivation also writes one **joint support row** per
`(task_reasoning_step_count, target_category, answer_meaning)` to
`support/joint-support.parquet` (schema in
[`task-step-support.md`](../../../task-step-support.md#the-produced-joint-table)),
carrying the witness program and the witness’s clue types, clue reduction forms,
and clue operations. The row is split-independent; the split enters only when
`03a` intersects it with the split's census. A joint row is supported only when
its witness uses an implemented clue type and reduction form (`TG-32`). A
witness with a clue type that is not implemented does not support the row, and
must not be recorded as a marginal witness either.

`03a` then admits a **planned cell** `(split, step, category, meaning)` only
when at least one program in the split has a census bound at that step. A
category or answer meaning that appears in no admitted cell at a step is not a
task target at that step: the plan writes a zero target with
`quota_target_unassigned`, and the coverage check names the missing value. The
marginal allocation then sizes the admitted values; it cannot demand a pair the
joint table did not admit. This is how a P0/P1-clue mismatch or a pool with no
program for the cell becomes an explicit plan-time miss instead of a
construction deficit.

**Cost.** The joint row adds no graph decode and no CadQuery execution. It is
the support table's existing observed definition set re-indexed by
`(step, category, meaning)`; the derivation walks that set once. The census
intersection is a lookup in the `program_census` the plan already carries, not a
re-derivation. Build the split's eligible-cell set by walking the census entries
once and unioning each program's `(category, meaning, step)` bounds, then
intersect that set with the supported cells; the work is proportional to the
census rows, not to `cells × programs`, and it performs no I/O. The
implementation must iterate the supported values per step, never the full
dimension product, or the joint row becomes the cross-product this contract
forbids.

## Producer and artifact

`03a` writes one Parquet table to
`<run>/03a-allocate-task-quotas/support/support.parquet`, one row per dimension
value and task reasoning step count, with the row schema in
[`../../../task-step-support.md`](../../../task-step-support.md#the-produced-table).

- The fixture programs are pool programs, so their graphs are part of the `02c`
  output. A fixture with no accepted graph fails `03a` and names the fixture.
  It is not marked unsupported, because a rejected program must not look like a
  grammar limit.
- The step rows are the plan's declared step set, not a scope constant: every
  positive `task_reasoning_step_share` key at or below
  `max_task_reasoning_step_count`
  ([`DS-ADR-28`](../../../decisions.md#ds-adr-28--task-reasoning-step-counts-are-policy-values-not-scope-constants)).
  The dimension values are the one implemented vocabulary;
  `implementation_scope` records the batch, not the row’s admission (`TG-33`). A
  declared step with no supported row in the implemented table is an input
  error, not a silent shortfall.
- `03a` writes the table and records `support_schema_version` and
  `support_table_sha256` in `TaskQuotaPlan`.
- The table is not copied into the release. It is a run input to the coverage
  and balance checks, and their rows carry `supported_cell` and `reason_code`.

### Cache

The table is a derivation over the fixture graphs, not a planning input, so it
is cached beside the run and restored by its derivation key. The key names every
input the derivation reads: the fixture-set hash, each fixture's `02c` graph
identity, `implementation_scope`, the exact step list, the plan seed, the plan
version, the four construction limits, and the constructor, derivation,
vocabulary, and table schema versions. Release and candidate targets, splits,
and the release seed are absent because the derivation does not read them: a
balance edit that changes only targets restores the table, while a fixture graph
identity, step-count, limit, or constructor-version change is a miss.

The written marginal table records the key under
`cadqa.support.cache_key_sha256`. A restored entry whose key differs is removed
and recomputed, and a restored table is an exact reuse: the plan records the
hash of the restored file, and `05`'s hash check reads that file. The key lives
beside `SupportInput` in `03b`, so a field added to the derivation is visible
where the key is built.

## Reason assignment

The probe decides support; a reason only explains a cell the constructor did not
produce. `03a` assigns the first applicable code in the closed precedence order
from
[`task-step-support.md`](../../../task-step-support.md#the-produced-table):

| Row | Code |
|---|---|
| A target category no fixture census contains | `target_not_identifiable` |
| A step-1 target category with more than one candidate in every fixture | `task_reasoning_step_count_too_low` |
| A step-1 answer meaning no fixture realizes with a single candidate | `task_reasoning_step_count_too_low` |
| A cell above the highest step its fixture census allows | `task_reasoning_step_count_too_high` |
| `comparison` below step 2 | `prior_candidates_required` |
| `selected_in_earlier_clue` or `named_reference_set` below step 3 | `prior_candidates_required` |
| `filtered` below step 2, `relation` below step 2, or `aggregated` below step 4 | `reference_entity_required` |
| A distance answer below step 3 | `reference_entity_required` |
| An answer format no in-scope answer meaning uses | `answer_format_incompatible` |
| A cell that produced no definition with at least one candidate unresolved | `unknown_budget` |
| Everything else | `no_valid_construction` |

The upper bound is the census's own `MaxTaskReasoningStepCount` for the cell,
not a second grammar model. A category, meaning, or format is bounded by the
highest bound that carries it; a clue type or reduction form is bounded by the
highest task any census can construct. A cell above that bound is structural,
so the browser does not report it as an open construction gap.

`unknown_budget` is not `no_valid_construction`. The derivation runs the same
request the fill runs, and a request that stopped on the cover-search cap has
not decided whether the cell is constructible. The row records that, so the
table never reports a budget stop as a grammar limit.

`reference_entity_required` and `ambiguous_target` stay in the closed set
without a P0 cell proving them. The branches are disjoint by dimension, so no
two codes compete on one row; the table's precedence list remains the tie-break
rule.

## What the census cannot see

The census answers what one accepted graph offers. A capability the extraction
contract declares and no accepted graph realizes has no census entry, so it also
has no quota target and no support-table row: the constructor produces no
definition for it, the support table marks that dimension value unsupported with
`no_valid_construction`, and the per-step coverage checks read it as
`not_applicable`. The plan and the release then agree, and both are wrong.

The census is a necessary bound, not an existence proof. The plan's supply check
([`c-quota-allocation.md#plan-acceptance`](c-quota-allocation.md#plan-acceptance))
sums it over eligible programs; a target above that sum is a declared miss, not
a construction deficit.

That loss is not this derivation's to catch. The implemented vocabulary comes
from the requirement marks and the constructor, not from the run’s graphs, so an
implemented value stays in the derivation even when the corpus never produces
it. `implementation_scope` is metadata for the batch that landed the implemented
value. The
release gate is `extraction_capability_coverage`
([`release-checks.md`](../../05-validate-and-export-release/release-checks.md#extraction-capability-coverage)),
which compares the contract's declared capability cells with the cells the
accepted graphs realize. `no_valid_construction` does not distinguish a grammar
limit from a graph capability no fixture carries; that distinction belongs to
the capability set, not to a support-table reason code.

## Open questions

### Q1 — The upper end of the P1 tail is still undecided

**Question.** Under the 2026-12-01 condition-count measure, which step counts
does the coverage fixture set support above step 5, and is the multi-step
reference (`P1-W7`) still the route to the 8–10 tail?

**Measurement (2026-12-01, P0 scope, steps 1–10).** The fixture set supports
21 / 19 / 21 / 16 / 16 / 15 / 11 / 10 / 8 / 0 cells at steps 1–10. Steps 8 and
9 are now supported by the existing vocabulary; step 10 is entirely
`unknown_budget`. This re-measurement replaces the clue-count baseline (22 / 21
/ 20 / 15 / 12 / 8 / 6 rows at steps 1–7, with every row at 8–10 undecided),
which does not carry over.

The step-8 cells are `edge` and `face` targets with `area` and `position`
meanings, the `number` and `coordinate` formats, the `comparison`, `property`,
and `relation` clue types, and the `filtered` form. Step 9 holds the `face`
target with the same meanings and formats and the `comparison` and `relation`
clues. The measurement's step counts are higher for the same clue chains because
a reference condition now costs a step: a chain that measured 7 under the
clue-count measure measures 8 or 9 here.

**Measurement (2026-12-03, current `main`, P1 scope, steps 1–10).** The
constructor is `03b-m3-v12` and the graph builder is 8 (`P1-W6`). At the shipped
previous 64-fact trim the fixture set supported steps 1–8 and **no cell at 9 or
10**: the
step-9 rows are 22 `unknown_budget`, 14 `no_valid_construction`, and 1
`target_not_identifiable`, and step 10 has the same 0 supported with 21
`unknown_budget`. Raising only `max_construction_facts`, with the shipped
20,000-expansion cap, gives:

| `max_construction_facts` | Step 9 supported | Step 10 supported |
|---|---|---|
| 64 (previous) | 0 | 0 |
| 128 | 11 | 8 |
| 256 | 12 | 10 |
| 512 | 12 | 10 |
| 1,024 (adopted) | 12 | 12 |
| 4,096 | 12 | 12 |

Each count is supported marginal rows out of 37. On those six extraction
fixtures the only supported target category at steps 9 and 10 is `face`, with
`area`, `position`, and `rank` as the answer meanings. That is a coverage fact,
not a balance defect: the balance
objective is the clue-operation mix, and target-and-answer coverage is a guard
([`operation-depth-balancing.md`](../../../../../../plans/dec/02/operation-depth-balancing.md)
§1 and §4.1). A step-9-only dev run at 1,024 facts constructed 83 tasks, 12 of
them test, from 25 of 90 programs with graphs. The 2026-12-03 sweep and the run
are recorded in
[`high-step-depth.md`](../../../../../../plans/dec/02/high-step-depth.md)
§3.1 and §3.5.

**Measurement (2026-12-03, expanded P1 fixture set).** The six
extraction-capability fixtures were not a complete P1 cell set: they omitted
`edge/length` at steps 8–9, which current P1 rollouts do produce. The derivation
now runs the P1 scope gates and the fixture set includes the P1 cell witnesses.
The checked-in P1 expected table supports 225 marginal rows over steps 1–10 (24
/ 23 / 26 / 22 / 23 / 23 / 23 / 21 / 21 / 19 per step) and covers every marginal
cell observed in the P1 rollouts that apply the scope gate. `edge/length` at
steps 8 and 9 is supported by `chamfered-box`, whose chamfer passes R-5;
`named_reference_set` at step 7 is supported by `gusseted-lattice`.
`polyline-bracket` remains P0-only for shape-required answers.

**What is settled.**

- Support is an observation over the fixture set, not a grammar promise
  ([`task-step-support.md`](../../../task-step-support.md)).
- The planned step set is policy, and a declared step must have a supported row
  ([`DS-ADR-28`](../../../decisions.md#ds-adr-28--task-reasoning-step-counts-are-policy-values-not-scope-constants)).
- A cell the search could not decide is `unknown_budget`, never
  `no_valid_construction`
  ([`task-step-support.md`](../../../task-step-support.md#the-produced-table)).
- The 6–10 release gate is separate and unchanged.

**Why it is still open.** The 2026-12-03 sweep answers the vocabulary half:
steps 9 and 10 are constructible on the current `P1-W6` vocabulary once
`max_construction_facts` is 1,024. The owner adopted the 1,024-fact cap on
2026-12-03 (P1 scope constants version 6). The remaining 20 `unknown_budget`
rows across steps 9 and 10 at 1,024 stop on the 20,000-expansion cap, so the
search budget is the second lever, not the clue vocabulary, and it is the
`HD3` work; the `HD2` memo was measured and not adopted. The multi-step
reference adds the `named_reference_set`
reduction form on the same fixture set: the checked-in table's steps 1–5 support
it at 3–4, and a P1 derivation at the 7-step tier constructs a witness from
`gusseted-lattice` (`TestNamedReferenceSetSupportAtStepSeven`). It remains the
route past the target's distinct-answer bound, and it is `P1-W7` in the
[implementation plan](../../../../../../plans/nov/21/dataset-implementation-plan.md#p1-work-list).
The support probe over the release pool is `HD6`.

**What a resolution must settle.** Whether a declared step with no supported row
is an `03a` input error, whether the release claims 8–9 now, and whether a cold
run at the adopted cap records 9 and 10.

**To close it.** A cold run at 1,024 records 9 and 10, and the remaining
`unknown_budget` rows are carried by `HD3`. Steps 8 and 9 are supported at
1,024 and recorded, so the former "claims 1–7" fallback no longer applies.

## Resolved questions

### Q2 — Is the 03a→03b support-derivation import an accepted exception?

**Resolved 2026-12-01: yes, as a rare exception.** The one-way `03a`→`03b`
import is declared in [`file-trees.md`](../../../file-trees.md#rules) rule 7. It
obtains a function, not a typed model: the support-table derivation is one
implementation whose rules live with the constructor that owns the search
(`TG-4`), and `03a` writes the output of that same derivation, so the plan and
the table cannot disagree. The `task-reasoning-step-support-table` package is
not extracted. The two census copies stay in their own pipeline stage packages
(`03a/census.go`, `03b/census.go`), pinned to the same projection by the
support-table test contract
([`pipeline/testing/00-support-tables.md`](../../testing/00-support-tables.md)).
The exception is narrow: a further cross-pipeline-stage import needs its own
recorded exception or an extracted shared package.
