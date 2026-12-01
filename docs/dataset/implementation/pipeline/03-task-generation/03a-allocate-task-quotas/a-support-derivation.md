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
  The derivation takes `implementation_scope` from the requirement marks, so a
  value above the release scope has no row.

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
  The dimension values are filtered to the run's `implementation_scope`; a
  value above the scope has no row. A declared step with no supported row in
  the scoped table is an input error, not a silent shortfall.
- `03a` writes the table and records `support_schema_version` and
  `support_table_sha256` in `TaskQuotaPlan`.
- The table is not copied into the release. It is a run input to the coverage
  and balance checks, and their rows carry `supported_cell` and `reason_code`.

## Reason assignment

The probe decides support; a reason only explains a cell the constructor did not
produce. `03a` assigns the first applicable code in the closed precedence order
from
[`task-step-support.md`](../../../task-step-support.md#the-produced-table):

| Row | Code |
|---|---|
| A target category no fixture census contains | `target_not_identifiable` |
| A step-1 target category with more than one candidate in every fixture | `task_reasoning_step_count_too_low` |
| `comparison` below step 2 | `prior_candidates_required` |
| `selected_in_earlier_clue` below step 2 | `prior_candidates_required` |
| An answer format no in-scope answer meaning uses | `answer_format_incompatible` |
| A cell that produced no definition with at least one candidate unresolved | `unknown_budget` |
| Everything else | `no_valid_construction` |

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

That loss is not this derivation's to catch. `implementation_scope` comes from
the requirement marks, not from the graphs, so a value inside the scope stays in
the derivation even when the corpus never produces it. The release gate is
`extraction_capability_coverage`
([`release-checks.md`](../../05-validate-and-export-release/release-checks.md#extraction-capability-coverage)),
which compares the contract's declared capability cells with the cells the
accepted graphs realize. `no_valid_construction` does not distinguish a grammar
limit from a graph capability no fixture carries; that distinction belongs to
the capability set, not to a support-table reason code.

## Open questions

### Q1 — The P1 8–10 tail has no supported row

**Question.** The coverage fixtures produce no 8-step task in any cell. Steps
1–7 are supported (22 / 21 / 20 / 15 / 12 / 8 / 6 rows at steps 1–7), and every
step-8 to step-10 row is `unknown_budget`: the search reached no decision there
either way. The owner reports that 10-step tasks are readily findable. Is the
six-fixture set the P1 support baseline, or should the derivation observe a
broader set or a P1 clue vocabulary?

**What is settled.**

- Support is an observation over the fixture set, not a grammar promise
  ([`task-step-support.md`](../../../task-step-support.md)).
- The planned step set is policy, and a declared step must have a supported row
  ([`DS-ADR-28`](../../../decisions.md#ds-adr-28--task-reasoning-step-counts-are-policy-values-not-scope-constants)).
- A cell the search could not decide is `unknown_budget`, never
  `no_valid_construction`
  ([`task-step-support.md`](../../../task-step-support.md#the-produced-table)).
- The 6–10 release gate is separate and unchanged.

**Why it is open.** Steps 8–10 are undecided, not absent: at the shipped
20,000-expansion cap every row at those steps stopped on the cap. Two things
decide them, and both are owner calls. Raising `max_cover_expansions` is a
`scope-constants` and `constructor_version` change that invalidates
definitions. The multi-step-reference contract is the other route, and it is
`P1-W7` in the
[implementation plan](../../../../../../plans/nov/21/dataset-implementation-plan.md#p1-work-list).

The 2026-12-01 probes below ruled out the fixture set and a first, order-bound
reading of the budget. They did not rule out the vocabulary at 8–10, and the
step-7 row they read as absent turned out to be a search defect: the request
ended at the first candidate whose search reached the cap, and the candidates
were tried in row order rather than cheapest first. With both fixed, step 7 is
supported by `edge/position` at the shipped cap.

A 2026-12-01 diagnostic raised the search budget on the richest fixture
(`gusseted-lattice`) and its edge/position cell to 20k, 50k, 100k, 200k, 500k,
1M, and 2M expansions, in row order from the first candidate. Steps 7–10
produced no definition and every run consumed its whole budget. Read as a
statement about that cell in that order, it says the first candidates are
expensive; it does not say no chain exists, and the cheapest-first order does
produce a 6-clue chain at the default cap.

A second probe ran three cells on the dev sample's largest graph (`ce4c2291…`,
1,665 edges and 698 faces) at steps 5–7 with 20k and 200k expansions, in row
order. No step-6 or step-7 cell produced a definition; the only success was the
edge-length target at step 5, from 4,008 expansions. A graph more than four
times the size of the gusseted lattice therefore does not make the chain appear
in row order, which is what the order fix addresses.

**The cause, for 8 and above.** A clue must be necessary
([`DS-REQ-34`](../../../../requirements/decisions.md#ds-req-34--every-task-clue-must-be-necessary)),
and same-axis facts are nested: `centroid X > 5` followed by `centroid X > 10`
leaves the second clue doing all the work, so the first is unnecessary and the
task drops it. Most of the vocabulary is positional, so X, Y, and Z each
support roughly one necessary clue, and a second clue on the same axis is
either subsumed or turns the pair into a range. A chain grows by adding an
independent axis — category, measurement, position, direction, relation,
provenance. The relation axis cannot repeat either, because a clue may read the
set an earlier clue left but not the set the clue matched: the binding never
becomes a target
([`task-structure.md`](../../../../requirements/task-structure.md#22-task-clue)
section 2.2), so a relation chain stops after one hop. That bounds the axes
somewhere near seven, which is where the table now stops; it is a hypothesis
for 8–10, not a measurement.

**Likely resolution.** The vocabulary grows through **multi-step references**:
a clue may narrow a set that is not the target, and a later clue may refer to
the set it left, chaining reference lookups. `task-structure.md` section 2.2
already describes that scope as adding "a binding rather than a new clue
contract", and the ordered chain of relation clues is the same mechanism. It is
`P1-W7`, the last item in P1 order, and it is where the 8–10 tiers come from
unless an owner-approved cap increase decides them first.

**What a resolution must settle.** The shape of the multi-step-reference
contract: which set a clue may bind, how the prompt names it, and how the
ordered chain interacts with necessity. It must also say whether a declared
step with no supported row is an `03a` input error, and whether the current
narrowing is accepted for a dev sample.

**To close it.** Either a step-8 task is reproduced and recorded, or the owner
records that 8–10 stay `unknown_budget` and the release claims steps 1–7.

### Q2 — Is the 03a→03b support-derivation import an accepted exception?

**Question.** `03a` imports `03b` to call `DeriveSupportTable` and to name
its `SupportFixture` (`support_table.go`).
[`file-trees.md`](../../../file-trees.md#rules) rule 7 says a pipeline stage
package imports `iocontracts` and `shared` and never another pipeline stage
package to obtain a typed model, and rule 3 says a shared derivation is a
package when two stages import it. The planned
`task-reasoning-step-support-table` package was never extracted, and the census
is now two copies (`03a/census.go` and `03b/census.go`). Is the one-way
`03a`→`03b` import the declared exception, or does the derivation, with the
census, move to a shared package?

**What is settled.** The derivation is one implementation, not a grammar model
(`TG-4`); `03a` writes the table and `03b` consumes the same derivation, so the
plan and the table cannot disagree. The constructor owns the search, so the
derivation's rules live with `03b`.

**Why it is open.** The import obtains a function, not a typed model, so the
rule's purpose wording may not cover it; but `03a` now depends on `03b`'s
package, and the census has two copies. Extracting a shared package is a
refactor that touches both stages and the test-ownership table; leaving it is a
rule exception that `file-trees.md` does not name.

**What a resolution must settle.** Whether the shared package is
`task-reasoning-step-support-table` (with the census), or the import is recorded
as the one exception; and whether the two census copies converge or stay
stage-local.

**To close it.** Record the exception in `file-trees.md` rule 7, or extract the
package and update the file tree and test homes. Then delete this entry.
