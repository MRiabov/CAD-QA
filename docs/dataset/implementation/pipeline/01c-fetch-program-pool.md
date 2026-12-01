# 01c — Fetch program pool

**Parent:** [`01-external-dataset-etl.md`](01-external-dataset-etl.md).

**Purpose:** fetch the safety pool from the external dataset cache.

## Input / output

- Input: the selection artifact from `01b`, including supplemental selection
  deltas, plus the pinned cache revision.
- Output: a Parquet program pool with fetched rows marked active or reserve, and
  with `delta_id` set to the request ID when a row comes from a supplemental
  delta, null otherwise.

## Behavior

- Fetch the active and reserve rows. A supplemental delta is fetched as a delta;
  do not refetch the original pool. A larger C shortlist, or the full C tier, is
  allowed when review needs it.
- Use Parquet column projection and HF range reads. Fetching is cheap relative
  to normalization and execution.
- Do not normalize unselected rows.
- Preserve the metadata columns selected by `01a`, including the tier,
  collection, and `cadevolve_program_family_id`.
- Record selected IDs that are missing from the cache.
- Do not normalize or execute CadQuery.

## Reserve

Reserve rows are fetched but not normalized and not graphed. A reserve program
is used only when `03c` resolve deficits records a capacity deficit for a
specific independent quota target or the usable-floor deficit, and emits a
`ProgramRequest` through the slow loop. A target request names its
metadata-visible family, collection, or feature tag; `01b` promotes a reserve
row that matches before it extends the selection. A graph capability that
metadata cannot see selects a new program instead. `03a` then adds the new
program's capacity to the residual plan and assigns its split. Promotion is
recorded in the plan and the target ledger.

## Sizing and lazy graph build

The fetch size is the policy's active and reserve sets, not a task-yield
estimate. Reserve rows are fetched because the slow loop may need them; they are
not normalized or graphed until promoted.

- The initial active set is normalized and graphed for the first plan.
- A promoted reserve row enters at `01b` as a delta row marked active; `01c`
  moves it into the pool without selecting a new program, then `01d` normalizes
  it and `02a`/`02b`/`02c` graph it. An unpromoted reserve row has no graph.
- A supplemental delta fetches only IDs not already in the pool, then normalizes
  and graphs those programs. A delta row that is already a reserve program is
  promoted in place, not fetched again. The original active set is not
  re-fetched, re-normalized, or re-graphed.
- A delta that adds no program leaves the pool, the completion marker, and the
  graph parts unchanged. The controller records the accepted miss.

## Missing IDs

A selected ID that is missing from the pinned cache is a cache revision or
integrity error, not a normal rejection.

- Record the missing ID with the pinned cache revision. It gets no absence
  ledger row: it is an integrity error, not a rejection
  ([`failure-record.md`](../failure-record.md#what-is-a-rejection)).
- Backfill the active slot from the reserve list in deterministic order.
- If fewer than 1,000 active programs remain usable, fail the run. A run that
  drops below the floor later, after execution failures, is the target ledger's
  `program_floor_short` deficit, not a fetch failure.
- Do not silently drop the ID or fetch from an unpinned revision.
