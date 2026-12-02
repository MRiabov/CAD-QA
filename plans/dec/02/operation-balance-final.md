<!-- dont-say: allow-file -->

# Operation balance: final implementation, 2026-12-02

**Status:** implementation plan for the release path, 2026-12-02. Steps 1–4
(operation target rows, occurrence-counted ledger, row-ranked preference, soft
selection row) are implemented. Step 5 (release report and range check) is
**deferred** by the owner decision of 2026-12-02: the fill and selection steer
the mix, the release check is not part of this generator cut, and B remains
deferred. The decision is “keep it here”, not “rework the allocator”. This is
**A** from [`operation-balance-a-vs-b.md`](operation-balance-a-vs-b.md),
completed as a first-class balance dimension. The pilot is evidence, not a
prototype to keep: the fixed order in `fill.operation_preference` becomes the
initial tie-break, and the live target takes over from the first accepted batch.

The operation is the geometric operation a clue predicate applies
([`glossary.md`](../../../docs/glossary.md#clue-operation)). The balance row is
the operation occurrence, per task reasoning step count. It is not a clue-type
row and not a target-and-answer row: a task is a multiset of operations, and
every occurrence counts, including a reference binding's measured predicate.

**No pilot switch.** The release uses the operation target. There is no
"operation balance off" release mode, and no second implementation to fall back
to. B (the operation vector as the task demand) stays deferred and is not part
of this plan.

## 1. Invariants

1. The target is a **share**: `t(op | step) = w_op / sum(w)` over the
   operations the step supports. The count is
   `target_count = t * planned_operation_volume` and is a ledger realization.
2. The support set is the **witness set**: the union of `witness_operations`
   over the admitted joint rows at that step for that split. An operation with
   no witness has no target and is reported unproven, not demanded.
3. The ledger counts **occurrences**, not tasks and not incidence. A task with
   three centroid predicates contributes three to the centroid row.
4. The task demand is unchanged. The scheduler still reserves task cells; the
   operation row steers construction through the request and is checked in
   selection and release. No task is reserved by an operation.
5. A miss is a recorded outcome. The operation row cannot create a witness the
   constructor cannot build.

## 2. Step 1 — the operation dimension and its targets

### 2.1 Contract

- Add `iocontracts.DimensionOperation = "operation"`.
- `03a` plans one target row per `(split, step, operation)` for every supported
  operation at that step. The row carries the same `QuotaTarget` fields as the
  clue-type row.
- The planned operation volume is `step - 1` operations per task
  (`release_ops = release_total * (step - 1)`), from the `run0005` evidence that
  the operation count tracks the step count and not the clue count. Step 1 has
  no operation target; its zero-clue warmups are reported, not forced.
- Shares come from `balance.yaml`:
  `dimensions.operation.values.<op>.target`. The values are weights; the
  allocator normalizes them over the supported set. An operation without a
  weight takes the structural default `1`.
- Bounds are the clue-type bounds: coverage floor 1, no absolute cap. The
  relative range is a release check (step 5), not a plan cap.

### 2.2 Code

- `iocontracts`: `DimensionOperation`, plus the support row's
  `WitnessOperations` (already landed in `OM2`).
- `03a/support_table.go`: `planSupport` gains `operationsByStep` and
  `operationsByCell`; `planSupportFromRows` reads `WitnessOperations`.
- `03a/quota_allocation.go`: after the meaning allocation, compute the admitted
  operation union for the split and step from the admitted joint cells, then
  call `shareTargets` with `DimensionOperation`, the operation volume, and `nil`
  split budgets (no cap dimension).
- `03a/quotas.go::dimensionBounds`: `DimensionOperation` uses the clue-type
  arm (occurrence denominator).
- `balance.yaml`: add `dimensions.operation.values` with the owner weights:
  `centroid 3`, `area/length/angle 1`, `volume 0.5`,
  `has_edge/adjacent_to/provenance/categorical 0.3`.

### 2.3 Tests

- A step with three supported operations and a 100-operation volume splits the
  counts by the normalized weights; a zero-weight operation gets no target.
- An operation absent from every admitted witness at the step gets no row.
- The per-step target sum does not exceed the step's operation volume; the
  coverage floor is clamped and reported when infeasible.

## 3. Step 2 — occurrence-counted ledger contributions

The current `refsForDefinition` returns a deduplicated `[]QuotaTargetRef`, so a
task with two property clues increments the clue-type row once. That is
incidence, which is correct for the clue-type report and wrong for operations.

- Replace it with `contributionsForDefinition(definition) []quotaContribution`,
  where `quotaContribution{ref, count}`.
- Every non-operation dimension contributes `count = 1`; the operation
  dimension contributes one entry per occurrence, with `count = n`.
- `applyAcceptedDefinitions` and `reconcileLedgerAccepted` add `count` to
  `AcceptedCount` and subtract it from `RemainingCount`.
- The existing clue-type behavior is unchanged: its contributions still
  deduplicate to `count = 1` per definition.

Tests: a definition with two centroid clues and one area clue adds 2 to the
centroid row and 1 to area; a resume replays the same counts; the clue-type row
still adds 1.

## 4. Step 3 — the row-ranked preference

- `fillScheduler.preferredOperations(key)` reads the step's operation rows and
  ranks them by `remaining / max(1, target)` descending. This is the normalized
  deficit, not the raw remaining count: a large target must not win merely by
  being large.
- Ties keep the declared `fill.operation_preference` order; an operation not in
  that list follows in vocabulary order. The declared order is the initial
  tie-break only; after the first accepted batch the rows decide.
- The request carries the ranked list; `searchChainWithHarvest` keeps the
  existing operation-first order. No new channel.
- Remove the pilot's fixed-order behavior from the docs: the list is a
  tie-break, not the steering source.

Tests: a filled operation falls below an unfilled one; a large target with a
proportionally large remaining count does not outrank a small target that is
further behind; an empty ledger keeps the declared order.

## 5. Step 4 — selection

- `03d` adds one `DimensionOperation` ref per operation occurrence in a
  definition, and treats the row as **soft**, exactly like clue type. Selection
  can prefer a candidate that carries an under-target operation; it cannot
  create one the candidate pool lacks.
- The soft weight is the row's normalized deficit, so selection does not
  override a hard target-and-answer row.

Tests: two candidates that tie on the hard rows prefer the one carrying the
under-target operation; a candidate pool with no such operation leaves the hard
choice unchanged.

## 6. Step 5 — the release report and check

- `ReleaseRow` gains `operations []ClueOperation`, populated by `03b` or `04`
  from the definition's clue checks (the same extractor).
- `05` adds `DimensionOperation` with the operation-occurrence denominator and
  one check row per `(split, step, operation)`: the observed share against the
  target share, with the `0.5t..2t` acceptable range and `0.8t..1.25t` preferred
  band. A miss outside the acceptable range is a check row with the same
  disposition as the other balance checks; it is not silently dropped.
- The `05` report also prints the operation × step occurrence and incidence
  matrix, which is `OM3`.

Tests: a release row carries its operations; the check reproduces the matrix
from a fixture release; a missing operation is a recorded miss, not a crash.

## 7. Removals and non-goals

Removed from the demand path:

- the 25 % clue-type cap and the 1–10 % answer-meaning range as primary rules
  (already retired by `TG-35`; keep the rows as reports);
- the fixed order as the steering source (it becomes the tie-break);
- `preferredClueTypes` as a steering channel (it stays a recorded output).

Not in this plan:

- B's operation-vector reservation, operation-deficit rank, and `03a` vector
  allocation;
- an operation `min`/`max` policy knob (the relative range is the check);
- a target-and-answer row change: that row stays the coverage and feasibility
  unit.

## 8. Acceptance

1. The Go suite passes with `CADQA_PYTHON` set to the CadQuery interpreter.
2. A dev run with the final policy:
   - every supported operation at a step has a target row;
   - the ledger counts occurrences;
   - the preference moves from the declared order to the remaining-count order
     after the first batch;
   - the release reports the operation matrix and the range check;
   - `centroid` is inside the acceptable range at steps 3–7, or the exact
     over-range rows are recorded with a reason.
3. The run is reproducible from the same inputs and seeds: byte-identical
   parts, the same `run_id`.

Step 5's acceptance (the release prints the operation matrix and the range
check) is deferred with step 5. Until it lands, the release share is measured
offline from the definitions, not by `05`.

## 9. Order

`2.2` → `2.3` → `3` → `4` → `5` → `6`, each with its tests and a local commit.
`2` and `3` are the behavior; `4`–`6` make it observable and keep the release
honest.
