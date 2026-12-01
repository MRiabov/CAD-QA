# 03a/a support derivation — census, capability profiles, supported values

> Authoritative:
> `../../../03-task-generation/03a-allocate-task-quotas/a-support-derivation.md`
> Census: `../../../03-task-generation/algorithm/program-capability-census.md`
> Support tables: `../../../../task-step-support.md` Models:
> `../../models/03-task-generation.md`

## Derive — census and supported values

READ:

- `CadGraph` per active program from `02c` → `cadquery_program` attributes
  `program_sha256`, `graph_identity_sha256`, plus nodes, relations,
  measurements, point probes
- `ProgramMetadata` from `01a` → `source_id`, `source_collection`,
  `path_family`, `source_feature_tags`
- `ProgramSelection` from `01b` → `rows[].tier`,
  `rows[].cadevolve_program_family_id`, `SelectionPolicy`
- `implementation_scope` → the release scope the support derivation filters by
- the fixture program list from
  [`pipeline/testing/fixtures/`](../../../testing/fixtures/) → the
  `program_sha256` values that define "supported"; `01b` pins their `source_id`
  values into the active pool, so their graphs are in the run's `02c` output

TRANSFORM:

- decode each `02c` shard part once for every program it holds, in bounded
  chunks, keeping only the relation types and measurement types a census answer
  reads (the closed sets are in the authoritative doc's decode-cost section);
  parts decode concurrently up to `min(--jobs, part count)`
- derive the program capability census from each active graph: available target
  categories, clue constructors, clue reduction forms, measurements, answer
  meanings, point probes, `max_task_reasoning_step_count`, and `entity_counts`
- store the per-program census in `TaskQuotaPlan.program_census`, keyed by
  `program_sha256` and `graph_identity_sha256`
- store per family the union of member capabilities, summed entity counts,
  `states_with_point_probe`, census `max_task_reasoning_step_count`, split
  status, program count, and `family_capacity`; the family is a roll-up, not a
  quota
- a fast-loop replan reuses `family_profiles` and `program_census`; a slow-loop
  round derives the census only for the added programs
- `03b` reads the program's `program_census` entry; it re-derives only when the
  entry is absent or its `graph_identity_sha256` differs. It writes the measured
  per-program capability profile, keyed by program hash, graph identity,
  constructor version, and the cell's measurement inputs.
- `03c` reads the family roll-up for a first capability check and the measured
  capability profile for the program-level answer
- `supported_values(s, d)` is the support-table derivation's output, filtered by
  `implementation_scope`; `03a` derives it in-process and writes the table, and
  does not read the table as a planning input
- a value above the release scope has no supported row; the step rows are the
  policy's declared step set, so a 1–5 policy table stops at 5 and a policy
  that enables 6–10 carries those step rows
- a plan that declares 7–9 needs a policy whose step set includes them; a
  declared step with no supported row in the scoped table is an input error
- a cell that produced no definition with at least one candidate unresolved on
  the cover-search cap is `unknown_budget`; `no_valid_construction` requires
  every attempted candidate to be resolved
- a fixture program with no accepted graph fails `03a` and names the fixture
- the plan records `support_schema_version` and `support_table_sha256`, and `05`
  must read the same pair
- an in-scope value keeps its row even when no accepted graph realizes its
  capability; the census and `family_profiles` record what the graphs offer and
  are not the release gate for the missing capability
- a capability is present only when the graph asserts the relation or
  measurement and its evidence is present
- the census is a necessary bound, not an existence proof; the plan's supply
  check (`c-quota-allocation.md#plan-acceptance`) sums it over eligible
  programs, and a target above that sum is a declared miss, not a deficit
- pair elements exist only for the pairs the pair emission rule allows

WRITE:

- `support/support.parquet` — one row per in-scope dimension value and each
  step in the policy's declared step set
- the census and capability profiles are fields of `TaskQuotaPlan`
