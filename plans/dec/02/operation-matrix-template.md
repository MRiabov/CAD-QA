<!-- dont-say: allow-file -->

# Operation matrix template, 2026-12-02

**Status:** proposal for owner review, 2026-12-02. This file owns no contract.
It defines the matrix shape and fills one run so the construction can be
sanity-checked before any code changes. The contract homes are
[`task-structure.md`](../../../docs/dataset/requirements/task-structure.md)
section 6,
[`03a/b-balance.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md),
[`release-checks.md`](../../../docs/dataset/implementation/pipeline/05-validate-and-export-release/release-checks.md),
and `generator/config/p1/balance.yaml`.

This file is the worked example the owner asked for: the matrix is filled with
`run0005` values and a declared default target, so the gap between the target
and what the constructor produced is visible without writing the allocator
first.

## 1. What the matrix counts

A task is a **multiset of predicates**, not one label and not an ordered
sequence. A predicate is

```text
(operator, operation, reduction_form, parameters)
```

The matrix row is the **operation**: the measurement or relation the predicate
applies. The column is the task reasoning step count. Each cell carries:

- **occurrences** — how many predicates apply the operation;
- **task incidence** — how many tasks contain at least one such predicate.

The occurrence count is the target. The incidence count is the guard that stops
one task with three centroid clues from looking like three independent uses.

## 2. The operation is not the clue

A clue can carry more than one operation. For example:

> the area of the target is greater than the area of a region whose
> centroid_y is less than 29.62

is one `comparison` clue with two operations: `area` (the compared measurement)
and `centroid` (the reference predicate that defines the comparison set). The
reference predicate is a narrowing predicate, not a parameter, so it counts.

That changes the `run0005` totals. The 423 released tasks contain **891 clue
occurrences** but **1,157 operation occurrences**. The extra 266 are reference
predicates:

| Operation | Clue count | Operation count | Extra |
|---|---:|---:|---:|
| centroid | 582 | 745 | +163 |
| area | 120 | 178 | +58 |
| length | 65 | 89 | +24 |
| volume | 34 | 55 | +21 |
| angle | 41 + 6 | 47 | 0 |
| has_edge | 17 | 17 | 0 |
| adjacent_to | 17 | 17 | 0 |
| provenance | 5 | 5 | 0 |
| categorical | 3 + 1 | 4 | 0 |
| **total** | **891** | **1,157** | **+266** |

The operation count is the one that tracks the step count. At step 3 the run
has 2.1 operations per task, at step 4 it has 3.0, at step 5 it has 3.7, and at
step 6 it has 4.6: approximately `step - 1`. The clue count does not track it,
because it omits the reference condition that the step count already includes.
A balance unit that counts clues is therefore measuring a different quantity
from the curriculum.

## 3. The vocabulary

The operation vocabulary is closed:

| Operation | Parameters (reports) |
|---|---|
| `centroid` | axis (x/y/z), item (target category) |
| `area` | feature kind |
| `length` | — |
| `volume` | — |
| `angle` | pair kind |
| `has_edge` | — |
| `adjacent_to` | — |
| `provenance` | method (union, cutThruAll, box, ...) |
| `categorical` | feature (face_surface_kind, position, ...) |

Normalization rules:

- `centroid_x`, `centroid_y`, and `centroid_z` are one `centroid` operation;
  the axis is a parameter.
- `angle_relation` and a property `angle` are one `angle` operation.
- `categorical` is one operation; the feature is a parameter.
- `provenance` is one operation; the method is a parameter.
- `aggregation` is an **operator over an operation**, not a base operation.
  `aggregation:max:area` has operation `area`; `rank:2:area` is a read whose
  operation is `area`.

The extraction rules are in
[`operation-depth-evidence.md`](operation-depth-evidence.md) section 3.2.
The important one is recursive: `comparison.reference.predicate`,
`relation.object.predicate`, `angle_relation.object.predicate`, and
`subject.predicate` are operations too.

## 4. The target rule

For each step `s`, let `S_s` be the operations the constructor can build at
that step. The target occurrence share is

```text
t(o | s) = w_o / sum_{o' in S_s} w_o'
```

The structural default is `w_o = 1` for every supported operation, so the
target is `1 / |S_s|`. The owner's declared weights for the 2026-12-02 P1 pass
are:

| Operation | Weight |
|---|---:|
| centroid | 3 |
| area, length, angle | 1 |
| volume | 0.5 |
| has_edge, adjacent_to, provenance, categorical | 0.3 |

The weights do not need to sum to 1; the policy normalizes them per step. A
weight of 0 is a deliberate omission with a recorded reason.

This is the whole definition of the matrix. The exact object remains the
predicate **multiset**; the matrix is its operation marginal (a one-dimensional
total across all tasks), and the multiset is recorded for validity. The
target-and-answer combination stays `(step, target category, answer meaning)`;
the operation matrix is a projection of the tasks that fill it, not a fifth
dimension. There is no second "operations per task" knob: the number of
operations a task carries is an outcome of its chain, and the step target
already controls the number of tasks. The matrix is a **conditional share**, not
an absolute count. An absolute count is a report computed from the share and the
step's observed volume.

The tolerance is relative to the target:

| Band | Range |
|---|---|
| Preferred | `0.8t .. 1.25t` |
| Acceptable | `0.5t .. 2t` |
| Coverage | at least one task when `t > 0` |

A supported operation with no occurrence is a miss, not a zero target. A
deliberate omission is `w_o = 0` with a recorded reason.

## 5. Support is a witness, not the achieved mix

The target set `S_s` cannot be the set of operations the run happened to
produce, or the target would be circular: the observed mix would always define
its own target. Support must come from a construction witness that is
independent of the achieved mix.

The target-and-answer support table already has one row per
`(step, target_category, answer_meaning)` with a `witness_program_sha256`,
`witness_clue_types`, and `witness_reduction_forms`. It does not carry the
operations the witness chain uses. The contract change is one field:

```text
witness_operations: list[str]
```

An operation is supported at step `s` when at least one supported witness row
at `s` lists it. An operation with no witness gets `w_o = 0` and a
`coverage_gap` row; it is visible, not silently dropped.

Until that field lands, this template uses the **observed operations** as a
provisional lower bound. Every unobserved operation in the vocabulary is marked
`unproven`, not unsupported. The per-step target in section 6 therefore applies
the owner weights over the operations this run proved buildable at that step,
which is the conservative reading.

## 6. The filled matrix

`run0005` is the `--no-cache` cold control of the 2026-12-02 P1 dev pass:
`dev_sample`, 500-task target, 423 released tasks, steps 15 / 49 / 134 / 115 /
72 / 21 / 14 / 2 / 1.

### 6.1 Global totals

The global target is the task-weighted average of the per-step weighted targets,
not a flat `1/9`, because the provisional support set varies by step.

| Operation | Weight | Occurrences | Occurrence share | Task-weighted target | Ratio | Tasks with it | Incidence share |
|---|---:|---:|---:|---:|---:|---:|---:|
| centroid | 3x | 745 | 64.4 % | 44.5 % | 1.45x | 350 | 82.7 % |
| area | 1x | 178 | 15.4 % | 14.8 % | 1.04x | 148 | 35.0 % |
| length | 1x | 89 | 7.7 % | 14.0 % | 0.55x | 77 | 18.2 % |
| volume | 0.5x | 55 | 4.8 % | 6.7 % | 0.71x | 48 | 11.3 % |
| angle | 1x | 47 | 4.1 % | 11.9 % | 0.34x | 38 | 9.0 % |
| has_edge | 0.3x | 17 | 1.5 % | 3.6 % | 0.41x | 16 | 3.8 % |
| adjacent_to | 0.3x | 17 | 1.5 % | 2.0 % | 0.72x | 16 | 3.8 % |
| provenance | 0.3x | 5 | 0.4 % | 0.8 % | 0.52x | 5 | 1.2 % |
| categorical | 0.3x | 4 | 0.3 % | 1.6 % | 0.22x | 4 | 0.9 % |

Incidence shares do not sum to 1: a task carries several operations. The
centroid operation appears in 82.7 % of all tasks, and at step 4 it appears in
96.5 % of tasks; that is the task-level dominance the occurrence count alone
would hide.

### 6.2 Operation by step

Each cell is `occurrences (observed / target)`. A dash means the operation is
not in the provisional support set at that step, so it has no target there. The
target is the owner weights normalized over the operations listed in that
column.

| Operation | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| centroid | 1 (0.17x) | 32 (0.98x) | 182 (1.53x) | 239 (1.64x) | 169 (1.49x) | 59 (1.38x) | 50 (1.49x) | 10 (1.28x) | 3 (0.72x) |
| area | 3 (1.53x) | 17 (1.57x) | 51 (1.28x) | 41 (0.85x) | 43 (1.13x) | 11 (0.77x) | 9 (0.80x) | 1 (0.38x) | 2 (1.43x) |
| length | — | 9 (0.83x) | 24 (0.60x) | 22 (0.45x) | 17 (0.45x) | 11 (0.77x) | 4 (0.36x) | 2 (0.77x) | — |
| volume | — | 3 (0.55x) | 13 (0.65x) | 19 (0.78x) | 15 (0.79x) | 5 (0.70x) | — | — | — |
| angle | — | — | 9 (0.23x) | 12 (0.25x) | 11 (0.29x) | 8 (0.56x) | 7 (0.62x) | — | — |
| has_edge | — | — | 1 (0.08x) | 3 (0.21x) | 9 (0.79x) | 3 (0.70x) | 1 (0.30x) | — | — |
| adjacent_to | — | — | — | 8 (0.55x) | 5 (0.44x) | — | 3 (0.89x) | — | 1 (2.39x) |
| provenance | 3 (5.11x) | 2 (0.61x) | — | — | — | — | — | — | — |
| categorical | 2 (3.41x) | — | 2 (0.17x) | — | — | — | — | — | — |

The per-step support sets are:

| Step | Tasks | Operations | Weight sum | Supported set |
|---:|---:|---:|---:|---|
| 1 | 15 | 9 | 4.6 | centroid, area, provenance, categorical |
| 2 | 49 | 63 | 5.8 | centroid, area, length, volume, provenance |
| 3 | 134 | 282 | 7.1 | centroid, area, length, volume, angle, has_edge, categorical |
| 4 | 115 | 344 | 7.1 | centroid, area, length, volume, angle, has_edge, adjacent_to |
| 5 | 72 | 269 | 7.1 | centroid, area, length, volume, angle, has_edge, adjacent_to |
| 6 | 21 | 97 | 6.8 | centroid, area, length, volume, angle, has_edge |
| 7 | 14 | 74 | 6.6 | centroid, area, length, angle, has_edge, adjacent_to |
| 8 | 2 | 13 | 5 | centroid, area, length |
| 9 | 1 | 6 | 4.3 | centroid, area, adjacent_to |

At step 1, 6 of the 15 tasks are zero-clue warmups. The operation target at
step 1 applies to the 9 tasks that carry a predicate; the zero-clue tasks are a
separate warmup category and should be reported, not forced to carry an
operation.

## 7. What the matrix says

- The centroid operation is 64.4 % of all operations and 1.45x its
  task-weighted target. At steps 3 and 4 it is 1.53x and 1.64x, and at step 4
  it is in 96.5 % of tasks. The 3x weight absorbs most of the raw skew; the
  remaining over-target is modest and inside the acceptable band, though still
  above the preferred band.
- `area` is near its target: 1.04x globally, 1.28-1.57x at steps 2-3, and 0.85x
  at step 4. It is not the problem.
- The gap is now on the under-target side. `length` is 0.45-0.83x at steps 2-7;
  `angle` is 0.23-0.62x at steps 3-7; `has_edge` is 0.08-0.79x at steps 3-6;
  `volume` is 0.55-0.79x at steps 2-6. These are the cells the constructor has
  to build more of.
- Step 1 and step 9 ratios are not evidence: step 1 has 9 operations across 9
  clue-bearing tasks (6 of 15 are zero-clue warmups), and step 9 has one task.
  The `provenance` and `categorical` ratios at step 1, and `adjacent_to` at
  step 9, are small-sample noise.
- The operation count per task is approximately `step - 1`; the clue count is
  not. Counting clues understates the reasoning at every step above 2.
- The support set itself grows with depth: `angle` and `has_edge` first appear
  at step 3, `adjacent_to` at step 4. A target that demands them at step 2 is
  asking for a cell no witness has built.

## 8. What the template settles

- The unit is the geometric operation, not the clue label.
- A clue can contribute more than one operation; counting clues is wrong.
- `centroid` is one operation; axes and item are parameters.
- `angle_relation` and `angle` are one operation; `categorical` features are one
  operation.
- The structural default is uniform over the supported operations at each step;
  the owner weights for this pass are centroid 3x, area/length/angle 1x,
  volume 0.5x, and the rest 0.3x.
- The target is a conditional share; the absolute count is a report.
- The weighted gap is specific: centroid is 1.5x, and length, angle, and
  has_edge are the under-target cells, not a vague "property is too high".

## 9. What the template does not settle

- **Support.** The observed set is a provisional lower bound. The witness set
  needs `witness_operations` in the target-and-answer support table. Until then,
  an operation that never occurs is `unproven`, and the target does not demand
  it.
- **Feasibility.** The weighted target asks `has_edge` to go from 1 occurrence
  at step 3 to about 12, and `angle` from 9 to about 40, while centroid falls
  from 182 to about 119. The pilot measures whether the constructor can close
  those gaps. If it cannot, the miss is recorded and the target becomes
  supply-driven for that cell; the matrix does not pretend a quota creates the
  operation.
- **Per-release override.** The weights are settled for this pass. A later
  release may change them, and the change is a version bump, not a silent edit.
- **Incidence target.** The occurrence share is the target; incidence is a
  coverage floor plus a dominance guard, not a second equal-share target. The
  guard's exact multiplier is still open; `2x` is the working assumption.

## 10. Work items

| Item | What it does | Pass condition | State |
|---|---|---|---|
| `OM1` operation on the fact | Compute the operation from the check when the fact is built; expose it on `factSpec` | Every candidate fact names one operation; a reference predicate names its own operation | implemented in the pilot |
| `OM2` witness operations | Add `witness_operations` to the target-and-answer support row and populate it from the witness chain | Every supported row names its operations; an unproven operation is visible | implemented 2026-12-02; the derivation records the witness's operation set |
| `OM3` matrix report | Add the operation x step occurrence and incidence matrix to `05`, with the relative range | The report reproduces the section 6 table from the release and plan | deferred 2026-12-02; the pilot and final run print the matrix offline |
| `OM4` weights | Read the declared `w_o` from `balance.yaml`, default 1 when absent, normalize per step | The declared weights are loaded; a missing weight is uniform; a zero weight is a recorded omission | implemented as policy shares (`0.39/0.13/0.065/0.039`), normalized per step |
| `OM5` preference pilot | Carry the underfilled operations on the request and read them in `searchChainWithHarvest` | The mix moves toward the target at an accepted cost; an impossible preference falls back | executed 2026-12-02; direction met, target not reached |

The pilot implements `OM1` and the lever half of `OM5`. It deliberately skips
`OM2`-`OM4`, so its preference is a fixed order from
`fill.operation_preference`, not a live deficit. The fidelity gap is recorded in
[`operation-balance-a-vs-b.md`](operation-balance-a-vs-b.md#62-poisoning-against-a-and-b).

## 11. Decisions for the owner

1. **Vocabulary.** Confirm the nine operations and the parameter sets in
   section 3. Recommendation: yes; `centroid` is one row, `angle` is one row,
   `categorical` is one row.
2. **Recursive count.** Confirm that a reference predicate is a second
   operation, so the total is 1,157, not 891. Recommendation: yes; it is the
   count that tracks the step count.
3. **Weights.** The owner weights are settled: centroid 3x, area/length/angle
   1x, volume 0.5x, and has_edge/adjacent_to/provenance/categorical 0.3x.
   Confirm that the structural default remains `1 / |S_s|` when a weight is
   absent. Recommendation: yes; the declared weights are the override, not a
   new default.
4. **Support.** Confirm that support is the witness set, not the observed set,
   and add `witness_operations`. Recommendation: yes; otherwise the target is
   circular.
5. **Incidence.** Confirm occurrence share as the target and incidence as a
   coverage floor plus a dominance guard. Recommendation: yes; `2x` is the
   starting guard.

## 12. Evidence

- Release:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/release/current/release.parquet`.
- Definitions:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/03b-construct-task-definitions/parts/`.
- Joint support:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/03a-allocate-task-quotas/support/joint-support.parquet`.
- The matrix CSV used for the table:
  `/tmp/opencode/operation_matrix.csv` (a transient working file, not an
  artifact of record).
