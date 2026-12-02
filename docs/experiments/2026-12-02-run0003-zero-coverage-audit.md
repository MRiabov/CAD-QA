# Run0003 zero-coverage audit

**Status:** experiment record, 2026-12-02. A read-only pass over the
`dev-condition-count` run0003; no pipeline stage was run. It records every value
the release exports zero of, names the owning entry for each, and does not
change the release.

## Setup

- Release:
  `runs/dev-condition-count/run0003/release/cadqarel:e5d4345fd2f2b8f59f71659a6381bbb89fbd5b0c9694362fc1c71413b41473cc/release.parquet`
  (352 rows: 341 main, 11 warmup).
- Manifest and checks: `manifest.json` in the same release directory.
- Program capability profiles:
  `runs/dev-condition-count/run0003/03b-construct-task-definitions/program-capability-profiles.parquet`.
- Deficit ledger and plan:
  `runs/dev-condition-count/run0003/03a-allocate-task-quotas/target-ledger.json`
  and `parts/task-quota-plan-9.parquet`.
- Selection:
  `runs/dev-condition-count/run0003/03d-select-release-tasks/release-selection.json`.
- Support table:
  `docs/dataset/implementation/pipeline/testing/support-table.json`.

A value is a **zero** when the support table supports it at some P0 step and the
release has no row for it. “Supported” below is the support-table row, not the
requirement mark.

This is a **P0 dev sample**. P1 is now active, and its vocabulary has five clue
types and more answer meanings. The fix is not a second P1 support table:
`TG-33` makes `implementation_scope` metadata over one implemented vocabulary,
and `03d` no longer filters by scope. The constructor implements provenance but
not aggregation yet, so aggregation has no support row until it is built.

The P0 support table is also scope-leaky. It marks `operation` at steps 1–3, but
operation at step ≥ 2 has no P0 clue; the witness must use provenance, which is
P1. `supportRows` drops the out-of-scope clue row and keeps the operation target
row, so a P1-clue definition witnesses a P0 cell. That is why the P0 table’s
operation rows cannot be read as a P0 constructibility claim.

The six provenance-clue definitions that `03d` dropped are a P0 scope-filter
result; a run that keeps every implemented value should keep them. The operation
value-answer census gap in `UF-7` and `MC-116` remains separate.

## Zeros

| Dimension | Value | Support table | Release | Owner |
|---|---|---|---:|---|
| Target category | `operation` | steps 1–3 | 0 | [`UF-7`](../dataset/implementation/unimplemented-fixes.md#uf-7--operation-value-answers-are-never-supported), [`MC-116`](../dataset/implementation/missing-contracts.md#mc-116--the-operation-target-phrase-and-candidate-set-are-undefined) |
| Target category | `solid_state` (main) | step 1 | 0 main; 6 warmup | `KI-DS-REQ-13` |
| Answer meaning | `material_change` | steps 1–3 | 0 | `UF-7`, `MC-116` |
| Answer meaning | `topology_change` | steps 1–3 | 0 | `UF-7`, `MC-116` |
| Answer meaning | `distance` | none (`no_valid_construction`) | 0 | `KI-DS-REQ-02` |
| Answer meaning | `angle` | none (`no_valid_construction`) | 0 | `KI-DS-REQ-02` |
| Answer meaning | `membership` | step 1 | 0 | `KI-DS-REQ-13` |
| Answer meaning | `extent` | step 1 | 0 | `KI-DS-REQ-13` |
| Answer format | `boolean` | step 1 | 0 | `KI-DS-REQ-13` |
| Answer format | `bounding_box` | step 1 | 0 | `KI-DS-REQ-13` |
| Clue reduction form | `selected_in_earlier_clue` | none at P0 (`no_valid_construction`, `unknown_budget`) | 0 | expected; see the support table |
| Clue type | `provenance` (P1) | P1 | 0 | expected; `03d` filters P1 from a P0 release |

`KI-DS-REQ-02` and `KI-DS-REQ-13` are in
[`dataset-kernel-known-issues.md`](../../plans/nov/19/dataset-kernel-known-issues.md).

## The operation zeros are one code defect

`capability-coverage.md` gives `operation` the `material_change` and
`topology_change` meanings, the support table supports both at steps 1–3, and
the `box-with-hole-material-change` and `box-with-hole-topology-change` records
are verified P0 vocabulary. The release has none of the three.

The cause is in the census, not the graph. `02c` writes `volume_change` and
`topology_change` on operations; the run’s graph parts carry both.
`censusGraph.candidates` in the `03a` census returns every operation entity,
because operation entities have no `state_id` and the final-state filter does
not remove them. `stepBoundFor` then requires every candidate to carry the
measurement. A CadQuery workplane, CadQuery selector, sketch, or path operation
carries neither, so one such entity rejects the whole program’s cell.

The measurements are on the run’s 130 graph programs, but **0 of 130** have
every operation measured. `03b`’s capability profiles therefore carry
`operation` only with `identity`; the release exports 0 operation targets, 0
`material_change`, and 0 `topology_change`; the target ledger records 49
unfilled `operation` target slots and `capability_deficit` for both meanings.

`operation + identity` is also unaccepted (27 profiles, 0 accepted attempts).
That is a second blocker: the prompt-safe operation description is tracked by
`KI-DS-REQ-21`.

The concrete fix is [`UF-7`](../dataset/implementation/unimplemented-fixes.md);
the contract it needs is
[`MC-116`](../dataset/implementation/missing-contracts.md).

## The step-1 zeros are the joint-shortness limitation

`membership`, `extent`, `boolean`, `bounding_box`, and the main-subset
`solid_state` target are one cell: the support table supports them only at step
1 on a solid state. The plan does allocate them at step 1 (for example, train
`extent` 6 and `membership` 5), but step 1 is the warmup subset, and the built
warmups carry solid-state count and volume, region position and identity, and
edge and face identity.

The plan’s quota targets are per dimension and necessary, not jointly
sufficient; `c-quota-allocation.md` states that a set of rows that pass
individually can still be jointly short. The target ledger records the result as
capacity and construction deficits. This is the limitation `KI-DS-REQ-13`
names, not a new contract gap. The plan-side response to that limitation is
[`balance-joint-demand.md`](../../plans/dec/02/balance-joint-demand.md#d2--keep-hard-cell-first-add-a-joint-feasibility-check),
which adds a plan-time feasibility check while keeping the hard-cell-first
ranking.

## distance and angle are declared but unsupported

The P0 vocabulary view cites a verified oracle for Distance and Angle, but the
support table marks every step `no_valid_construction`, and the planner
allocates no quota. The manifest’s `extraction_capability_coverage` miss names
the six derived cells (`angle` on edge–edge, face–axis, and face–face;
`distance` on edge–edge, vertex–edge, and vertex–vertex). `KI-DS-REQ-02` names
the missing `distance` and `angle` primitives; the run realizes `distance@pair`
but none of the six derived cells. Until those cells are realized, a release
cannot carry either meaning regardless of the vocabulary view.

## Not defects

- **`step 1` in main** and **`0` clues in main** are by design: `R-15` labels
  the lowest-step tasks as the warmup subset, and the release has 11 step-1
  warmups.
- **`provenance`** is P1 (`DS-REQ-43`). `03b` constructed six provenance-clue
  definitions and all six passed validity; `03d` dropped them under the P0 scope
  filter. For this P0 run the zero is the scope decision, not a construction
  failure. A P1 run must keep them, and `03d::releaseScopeValues` must stop
  hardcoding P0.
- **`selected_in_earlier_clue`** is unsupported at every P0 step in the current
  support table, so its zero is an input state, not a release miss.

## Non-zero balance

The zeros are not the whole balance story. The release-level rows also miss:
step shares at all five steps (the mix is 11 / 31 / 96 / 138 / 76 against a
normalized 5.9 / 11.8 / 35.3 / 29.4 / 17.6%), face and edge above the 25% target
cap, `number` above and `integer` below the answer-format range, and five of the
six shipped answer meanings above 10%. The exact rows are in `manifest.json`
under `checks`. The clue-type 25% cap is `infeasible` at P0 because three clue
types cannot sum above 75%; that arithmetic is recorded in
[`task-balancing-work-list.md`](../../plans/nov/30/task-balancing-work-list.md),
not here.

This audit records the values and the release-level misses; it does not explain
the non-zero skew. Three plan-design and fill-loop causes are separate: the plan
leaves 58 construction rows with a terminal `no_request`, the 48 programs added
by expansion rounds 6, 8, and 9 never produce a definition or a capability
profile, and the fill has no per-step target. They are diagnosed in
[`balance-joint-demand.md`](../../plans/dec/02/balance-joint-demand.md).

## Evidence

- Release:
  `runs/dev-condition-count/run0003/release/cadqarel:e5d4345fd2f2b8f59f71659a6381bbb89fbd5b0c9694362fc1c71413b41473cc/release.parquet`
- Capability profiles:
  `runs/dev-condition-count/run0003/03b-construct-task-definitions/program-capability-profiles.parquet`
- Deficit ledger:
  `runs/dev-condition-count/run0003/03a-allocate-task-quotas/target-ledger.json`
- Graph measurements:
  `runs/dev-condition-count/run0003/02c-build-cad-graph/parts/*/measurements.parquet`
- Related contracts: `task-structure.md` §2.1 and §2.4,
  `views/capability-coverage.md`, `views/reference-forms.md`,
  `pipeline/testing/support-table.json`, `c-quota-allocation.md`, and
  `plans/nov/19/dataset-kernel-known-issues.md`.
