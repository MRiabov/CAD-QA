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
`measured_max_task_reasoning_step_count`, `attempt_count`, `accepted_count`,
`probe_success_rate`, and `expected_attempts`. Do not duplicate the census
fields in the capability profile.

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
- The table is filtered to the run's `implementation_scope`; no row above the
  scope is written.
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
| Everything else | `no_valid_construction` |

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

That loss is not this derivation's to catch. `implementation_scope` comes from
the requirement marks, not from the graphs, so a value inside the scope stays in
the derivation even when the corpus never produces it. The release gate is
`extraction_capability_coverage`
([`release-checks.md`](../../05-validate-and-export-release/release-checks.md#extraction-capability-coverage)),
which compares the contract's declared capability cells with the cells the
accepted graphs realize. `no_valid_construction` does not distinguish a grammar
limit from a graph capability no fixture carries; that distinction belongs to
the capability set, not to a support-table reason code.
