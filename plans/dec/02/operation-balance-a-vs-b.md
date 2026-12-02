<!-- dont-say: allow-file -->

# Operation balance: A vs B, 2026-12-02

**Status:** proposal for owner review, 2026-12-02. This file owns no contract.
It separates the two implementations of the operation balance row:

- **A** — the operation row as a second clue-type row: a steered occurrence
  projection with a report and a soft selection row.
- **B** — the operation row as the task demand: a rewrite of the allocator that
  reserves operation counts, not only task counts.

The owner decision is to **pilot A first** and keep B as the rewrite if A is
not enough. B is described as a replacement, not an addendum, because that is
what it is.

The current plan,
[`operation-depth-balancing.md`](operation-depth-balancing.md), conflated the
two: before this correction, §5.1 described B's demand row while §4.3 and §5.2
described A's soft projection. This file is the correction. The evidence is in
[`operation-depth-evidence.md`](operation-depth-evidence.md); the filled matrix
is in [`operation-matrix-template.md`](operation-matrix-template.md).

**What went wrong.** The earlier plan described A's mechanism — a soft
preference, an occurrence projection, a report — while claiming B's guarantee:
that the operation multiset is the demand row. That is the half-execution the
owner caught. B was the owner's architecture, a rewrite, not an addendum to
the task-demand allocator. This file records the split so a reader does not
have to reconstruct which sentence belonged to which program.

## 1. The decision in one table

| | A — steered occurrence row | B — operation demand row |
|---|---|---|
| Demand unit | task cell `(split, step, category, meaning)` | operation count vector per step |
| Operation target | a share over the planned occurrence volume | a reserved count vector the scheduler decrements |
| Construction | `preferredOperations` orders the chain search | the request carries an operation deficit; the scheduler reserves the candidate's vector |
| Selection | `03d` soft row, pool-bounded | `03d` hard/primary row, pool-bounded |
| Guarantee | steering + selection; miss recorded | reservation + selection; supply-bounded miss |
| Code | one occurrence row, one preference, one soft row, one `05` denominator | new ledger unit, vector reservation, rank, allocation, selection, checks |
| Risk | the mix may not move enough | a rewrite, and slop if layered |
| Status | **pilot** | **deferred, trigger on A's pilot** |

## 2. Common ground

Both paths share, and neither changes:

- the closed operation vocabulary and the recursive `operationOf(check)`
  extraction;
- the target-and-answer combination as the coverage and feasibility unit;
- the support/witness gate: an operation with no witness is a recorded gap;
- the weighted target, the relative band, and the coverage floor;
- the claim that the target is a share, not a raw count;
- `03d` selection from the candidate pool;
- the supply bound: neither path can create an operation the constructor
  cannot build.

The difference is only the **demand unit** and **what the scheduler reserves**.

## 3. A — operation as a second clue-type row

### 3.1 Mechanism

The clue-type pattern already exists in the code:

1. `03a` plans an occurrence volume from the step quota. The current code uses
   `answerClues := step / 2` and `releaseBaseline := releaseTotal *
   answerClues`; A adds an operation volume from the same condition count.
2. `03b` turns an accepted definition into ledger refs. `refsForDefinition`
   adds one `DimensionClueType` row per clue; A adds one `DimensionOperation`
   row per operation, with its count.
3. `preferredClueTypes` reads the step's remaining clue counts and puts them on
   the request. A adds `preferredOperations` in the same place.
4. `searchChainWithHarvest` orders facts by the preferred operation first, then
   clue type, then extension width, then stable hash.
5. `05` computes the share against `denominatorOperationOccurrences` and
   reports the matrix.

The task demand remains the task cell. The operation row does not reserve a
task; it steers the search and is checked after construction. `03d` adds a
**soft** operation row, exactly as it already treats clue type and clue
reduction form.

### 3.2 Code touchpoints

| Area | Change |
|---|---|
| `iocontracts` | add `DimensionOperation`; add an `Operation` value or string; the quota ref and ledger row already carry a dimension and value |
| `03a` | allocate an operation count over the planned occurrence volume, using the existing `shareTargets`/`coverageCounts` machinery |
| `03b` | expose `operation` on `factSpec`; add `operationOf(check)`; add one `DimensionOperation` ref per operation in `refsForDefinition`; add `preferredOperations`; read it in the chain search |
| `03d` | add an operation ref per definition; mark `DimensionOperation` as `rowSoft` in `planRow`; the selection pass already handles soft rows |
| `05` | add `denominatorOperationOccurrences`; add the operation matrix; report the share |
| `balance.yaml` | add the operation weights; the existing `dimensions.<dimension>` machinery carries `target`/`min`/`max` |

### 3.3 Guarantee and failure

A moves the mix if the chain search reads the preference and the preferred
operations are constructible at an acceptable cost. It does not guarantee the
target: a candidate may add an over-target operation as a side effect, and the
constructor may have no candidate that fills the preferred operation without
breaking a hard row.

The failure mode is a **recorded miss**: the release reports the achieved
operation mix, the target, and the witness set that bounds it. A miss is not a
pass.

### 3.4 Removal list

A removes nothing from the allocator. It adds one occurrence row. The old
25 % clue cap and 1–10 % meaning range stay retired as primary rules; the
clue-type row stays because it is still a useful form row.

## 4. B — operation as the task demand row

### 4.1 Mechanism

B makes the operation count vector the **demand** the scheduler reserves
against. The task cell is still a hard coverage constraint, but it is no longer
the only demand row.

The plan becomes:

```text
for each step:
  operation_target[op] = weighted share * planned occurrence volume
  joint_cell_floor[cell] = at least one task
  while operation deficit remains and the step quota remains:
    request = the operation vector with the largest normalized deficit
    candidate = construct a task that fills it
    reserve candidate.operation_counts from operation_target
    reserve one task from the step quota and one task from the cell floor
```

The task's operation contribution is a **vector**, not a scalar. A comparison
clue contributes its measurement and its reference predicate. The reservation
is therefore a vector subtraction, and the candidate is accepted only when
every component fits the remaining vector and no cell floor is violated.

### 4.2 The vector reservation

This is the part that makes B a rewrite.

- The ledger row `(split, step, dimension, value) -> remaining count` is a
  scalar. B needs `(split, step, operation) -> remaining count` plus a vector
  reservation per request.
- A candidate task contributes `{operation: count}`. The scheduler cannot
  decrement a single `RemainingCount`; it decrements the candidate's whole
  vector.
- The rank key becomes `max_op remaining[op] / max(1, supply[op])`, not the
  task-cell deficit.
- The overfill check is a vector inequality: `accepted[op] + candidate[op] <=
  max[op]` for every operation.
- The step quota and the cell floor are separate hard constraints. A candidate
  must satisfy both, so the request is a small multi-dimensional knapsack, not
  a scalar fill.

### 4.3 Code touchpoints

| Area | Change |
|---|---|
| `iocontracts` | add `DimensionOperation`; add an operation count vector to the target ledger row and the request |
| `03a` | replace the independent clue/meaning demand with the operation vector allocation; keep the joint cell as a hard coverage row; add the co-occurrence floor |
| `03b` | `operationOf`; `factSpec.operation`; `refsForDefinition` counts; vector reservation; rank by operation deficit; the request carries the operation deficit, not a hint |
| `03c` | the deficit is the operation vector; the expansion request names the operation deficit |
| `03d` | the operation row becomes hard/primary; selection chooses the subset whose operation vector is closest to the target, subject to the cell floor |
| `05` | `denominatorOperationOccurrences`; the operation matrix; the old clue-type and meaning rows become reports |
| `balance.yaml` | the operation weights and the operation `max`; the old caps become reports |

### 4.4 Removal list

B must **replace**, not layer. The following are removed from the demand path:

- the independent allocation of clue type and answer meaning as demand;
- the clue-volume derivation in `allocateMeaningTargets` as the primary volume;
- `shareTargets`/`coverageCounts` for the old marginals as demand (they stay
  only as projections or reports);
- `dimensionBounds` and `splitShareBudget` keyed by the old marginal rows;
- `preferredClueTypes` as the steering channel (it becomes a derived report, or
  is replaced by the operation deficit);
- `03d`'s soft operation row (it becomes hard or primary);
- `05`'s clue-type and meaning caps as primary rules.

If B keeps the old demand path and adds an operation path beside it, it is
slop. The plan should not be approved in that form.

### 4.5 Guarantee and failure

B's guarantee is stronger than A's at construction: the scheduler spends the
task quota toward the operation vector, so an under-target operation is a
demand deficit, not a byproduct. It is still bounded by supply: a task that
cannot be built cannot be reserved, and the miss is recorded with the witness
set.

The new failure mode is **infeasible demand**: the operation vector may be
inconsistent with the cell floor or the co-occurrence of operations. The
co-occurrence floor and the joint support check must reject that plan before
construction, not discover it after.

## 5. Why B is a rewrite

A changes one projection row. B changes the **unit of demand**:

- the ledger row changes from a scalar task count to an operation vector;
- the scheduler reservation changes from a task to a task plus a vector;
- the rank key changes from the cell deficit to the operation deficit;
- `03a` allocates a vector, not independent marginals;
- `03d` selects a subset against the operation vector, not only soft rows;
- `05` checks the operation denominator, and the old caps become reports.

That is not a few hundred lines of addendum. It is a replacement of the
allocation core. The honest estimate is a rewrite with a removal list, not
"80 % survives."

## 6. Pilot A

A's pilot is deliberately small:

1. expose `operation` on `factSpec`;
2. add `preferredOperations` to the request;
3. read it in `searchChainWithHarvest` (the current `preferredClueTypes` is
   computed but never read);
4. measure the operation mix, incidence, attempts, expansions, and accepted
   definitions, per step and per cell.

Pass condition: the operation mix and incidence move toward the request at a
cost the owner accepts, and an impossible preference still produces a valid
chain. A miss is a recorded outcome, not a failed run.

Trigger for B: the pilot shows no meaningful movement, or the movement is
confined to the shallow steps and cannot reach the mid-depth target. A partial
move that lands in the acceptable band is a reason to keep A, not to rewrite.

### 6.1 What the pilot actually implements, and what it does not

The pilot has no operation ledger row, because the target-and-answer support
table does not yet carry `witness_operations` (`OM2`). The target share would
therefore be an observed-support lower bound, which is the circularity the
matrix template already records. The pilot instead takes a **declared order**
from `fill.operation_preference` in `balance.yaml`: the operations the matrix
shows under target come first, and `centroid` comes last. That order is fixed
for the run; it is not recomputed from the live counts.

The pilot does implement the uncertain part: the constructor's fact order now
reads a preference, so the run answers "does reordering the cover search move
the operation mix at a cost the budgets accept?" It does not answer "does the
ledger steer toward a target," because nothing is measured against a target.

### 6.2 Poisoning against A and B

| Piece of the full design | Pilot | Poisoning |
|---|---|---|
| `DimensionOperation` target row | absent | The pilot cannot report a deficit or a miss against a target. It reports the observed mix only. |
| Planned occurrence volume in `03a` | absent | No `releaseOps` denominator, so the mix cannot be normalized the way A intends. |
| Live operation counts in the ledger | absent | The preference cannot fall as an operation fills. A static order can overshoot the operations it promotes. |
| Soft `03d` operation row | absent | Selection cannot prefer a candidate that carries an under-target operation. The pilot measures construction only. |
| `05` operation matrix and band | absent | No release check and no share denominator; the comparison is an offline report on two runs. |
| Fact ordering in the chain search | **present** | This is the pilot's subject; it is the same lever A and B both use. |
| Fallback on an impossible preference | **present** | The search still tries every fact; a preference with no matching fact is a no-op. |
| Supply bound | **present** | A preferred operation the constructor cannot build stays unbuilt; the pilot records that as a mix miss. |

Against A, the pilot is poisoned in the feedback loop: A ranks by the live
remaining count, the pilot by a fixed order chosen from one prior run. Against
B, it is poisoned twice: no vector reservation and no operation demand, so the
task cell still decides what gets constructed and the operation order only
changes which chain inside that cell is kept.

The direction of the bias is also known. A fixed order keeps promoting the
same operations after they reach their target, so the pilot's measured move is
an **upper bound on the steering effect for the promoted operations** if the
order is kept for a whole run. It is not an upper bound on A's achievable
balance, because A stops promoting an operation once its row is filled.

### 6.3 What the pilot cannot settle

- It cannot show that a target share is reachable; it can only show that the
  order moves the mix and what the move costs.
- It cannot show that `03d` selection recovers an operation the pool contains
  but construction did not choose; the pilot does not add the selection row.
- It cannot separate "the operation is not constructible" from "the operation
  is constructible but the budget could not reach it"; the cost counters are
  reported per step and cell so the reader can see which happened.

### 6.4 Result, 2026-12-02

The pilot ran as `p1-op-pilot-2026-12-02/runs/run0001`: 420 released tasks
against the baseline `run0005` at 423, with identical selection and joint
support. The measurements are in
[`operation-depth-evidence.md`](operation-depth-evidence.md#4-the-operation-preference-pilot-2026-12-02).

- The mix moved: centroid 64.4 % → 55.0 % of occurrences; angle +57 %,
  `has_edge` +112 %, volume +125 %, `categorical` +200 %; `area` −8 %;
  `length` flat in the release.
- The search got cheaper: expansions −19 %, attempts −10 %, capped samples
  −18 %.
- The fixed order overshoots: volume is 2.81x its target at step 2, above the
  `2x` acceptable band.
- `length` was the first preference and did not move in the release; the
  candidate pool gained six occurrences and `03d` kept none of them.
- The centroid drop is bought almost one-for-one by extra non-centroid
  occurrences, so 55.0 % is a lower bound for a ledger-ranked A.

Verdict: the lever is real, the target does not follow from it. Complete A
(`OM2`–`OM4`, the ledger-ranked preference, the soft `03d` row) before
considering B. B is not triggered: the movement is mid-depth, not confined to
the shallow steps.

## 7. Decision records

These are plan-level records. If the owner wants one to outlive the plan, it
moves to the owning
[`decisions.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md).

### D-A — Pilot A first

- **Status:** accepted for pilot, 2026-12-02.
- **Context:** the code already has the clue-type occurrence row; the operation
  row can reuse it; the operation mix is otherwise a byproduct of the chain
  search.
- **Decision:** implement the small pilot and measure the steering. Do not
  rewrite the allocator for A.
- **Consequences:** the operation row is a steered projection and a soft `03d`
  row; the guarantee is pool-bounded; a miss is recorded. The task demand
  stays the task cell.
- **Revisit:** if the pilot has no meaningful effect, or the effect is too
  expensive, D-B is triggered.

### D-B — B is a replacement, not an addendum

- **Status:** designed and deferred, 2026-12-02. Execute only if D-A's trigger
  fires and the owner approves.
- **Context:** the owner architected B as a rewrite. The earlier plan silently
  layered A's mechanism onto B's claim, describing a soft preference while
  calling the operation multiset the demand row. This record separates them.
- **Decision:** if A fails, replace the task-demand allocator with the
  operation-vector demand. Delete the old marginal demand path as listed in
  4.4; do not layer the new path beside it.
- **Consequences:** the ledger unit becomes an operation vector; the scheduler
  reserves vectors; the rank key is the operation deficit; `03a`, `03b`,
  `03c`, `03d`, and `05` change; the task cell stays as a hard coverage
  constraint.
- **Approval:** the owner approves the rewrite before any code is removed.
  Without that approval, A remains the implementation.

## 8. B execution outline

If D-B is triggered, the order is:

1. **Contract.** Add `DimensionOperation`, the operation count vector, and the
   ledger row shape. Write the operation extraction and the co-occurrence floor
   into their owning docs before code.
2. **`03a`.** Allocate the step quota to the operation vector; keep the joint
   cell as a hard floor; add the co-occurrence projection. Remove the old
   marginal demand path from this allocator.
3. **`03b`.** Add `operationOf`, `factSpec.operation`, the operation refs, the
   vector reservation, the operation-deficit rank, and the request field.
4. **`03c`.** Make the deficit the operation vector; name it in the expansion
   request.
5. **`03d`.** Make the operation row hard/primary; select the subset against
   the vector; keep the cell floor.
6. **`05`.** Add the operation denominator and matrix; demote the old caps to
   reports.
7. **Tests.** Operation extraction, vector reservation, co-occurrence
   feasibility, selection, `05` matrix, determinism, and the E2E release.

The removal in steps 2, 5, and 6 is part of the work, not a cleanup after it.

## 9. Open questions

- **B reservation shape.** Is the vector reservation per `(step, operation)` or
  per request? Per request is simpler; per step is the target. The ledger
  needs both.
- **B co-occurrence.** The one-pass floor is a lower bound; is it enough, or
  does B need the small linear program over witness multisets?
- **A volume.** Does A use the condition count or the observed operation count
  as the denominator? The condition count is the plan; the observed count is
  the check.
- **A selection weight.** Is the `03d` operation row soft-only, or does it get
  a weight in the soft pass? Soft-only is the smallest change.
- **B removal proof.** Which named functions are deleted, not only bypassed?
  The list in 4.4 is the start; the implementation must keep it current.

## 10. Links

- Plan: [`operation-depth-balancing.md`](operation-depth-balancing.md)
- Evidence: [`operation-depth-evidence.md`](operation-depth-evidence.md)
- Matrix template:
  [`operation-matrix-template.md`](operation-matrix-template.md)
- Joint-demand baseline: [`balance-joint-demand.md`](balance-joint-demand.md)
