<!-- dont-say: allow-file -->

# Operation-depth evidence, 2026-12-02

**Status:** evidence for
[`operation-depth-balancing.md`](operation-depth-balancing.md), 2026-12-02.
This file owns the `run0005` measurements, the plan-arithmetic defects, the
missing-cell inventory, and the supply profile. It keeps the plan's section
numbers so the plan's references stay stable.

## 3. What `run0005` measured

`run0005` is the `--no-cache` cold control of the 2026-12-02 P1 dev pass:
`dev_sample`, P1, 500-task target, oversampling 1, 100-program slice. It
released 423 tasks over 88 programs and 86 families, with 234 distinct answers.

### 3.1 Release shape

| Dimension | Value | Count | Share |
|---|---|---:|---:|
| Split | train | 293 | 69.3 % |
| | validation | 66 | 15.6 % |
| | test | 64 | 15.1 % |
| Step | 1 | 15 | 3.5 % |
| | 2 | 49 | 11.6 % |
| | 3 | 134 | 31.7 % |
| | 4 | 115 | 27.2 % |
| | 5 | 72 | 17.0 % |
| | 6 | 21 | 5.0 % |
| | 7 | 14 | 3.3 % |
| | 8 | 2 | 0.5 % |
| | 9 | 1 | 0.2 % |
| Target category | face | 120 | 28.4 % |
| | edge | 117 | 27.7 % |
| | region | 117 | 27.7 % |
| | vertex | 50 | 11.8 % |
| | cadquery_profile | 13 | 3.1 % |
| | solid_state | 6 | 1.4 % |
| Answer meaning | area | 100 | 23.6 % |
| | identity | 92 | 21.7 % |
| | position | 90 | 21.3 % |
| | volume | 73 | 17.3 % |
| | length | 64 | 15.1 % |
| | count | 4 | 0.9 % |
| Answer format | number | 237 | 56.0 % |
| | multiple_choice | 92 | 21.7 % |
| | coordinate | 90 | 21.3 % |
| | integer | 4 | 0.9 % |

There are 891 clue occurrences: property 524 (58.8 %), comparison 287 (32.2 %),
relation 75 (8.4 %), provenance 5 (0.6 %).

### 3.2 The task label hides the operation mix

The first cut classified each task by one dominant predicate form. That is
misleading: each task is a **set** of predicates, and the classifier keeps only
one label. At step 3, the `single_property` row is zero because most step-3
tasks have two or more clues; a task with a property clue and a comparison clue
is labelled `comparison`, and its property predicates disappear from the row.
The 524 property occurrences are still there, and most of them are centroid
coordinates.

The real unit is the **geometric operation** each predicate applies, not the
clue-type label. A clue can carry more than one operation: a comparison clue
has the compared measurement plus the reference predicate that defines the
comparison set. Counting clues therefore undercounts the reasoning.

The 423 released tasks contain **1,157 operation occurrences**, not 891 clue
occurrences:

| Operation | Occurrences | Share |
|---|---:|---:|
| centroid | 745 | 64.4 % |
| area | 178 | 15.4 % |
| length | 89 | 7.7 % |
| volume | 55 | 4.8 % |
| angle | 47 | 4.1 % |
| has_edge | 17 | 1.5 % |
| adjacent_to | 17 | 1.5 % |
| provenance | 5 | 0.4 % |
| categorical | 4 | 0.3 % |
| **total** | **1,157** | **100 %** |

The full matrix, the per-step ratios, and the uniform target are in
[`operation-matrix-template.md`](operation-matrix-template.md). It is the
worked example for this plan.

This table is the **base operation** projection. It does not show the operator
axis: property, relation, comparison, aggregation, provenance. Aggregation and
ranking are operators over these operations, not base rows. `run0005` has
neither because aggregation is P1 and the support table has no aggregation row
yet, and `Rank` is a P1 answer meaning that is absent too. They are coverage
gaps, not missing classifications. When they land, the predicate is
`aggregation:max:area` or `aggregation:rank:2:area`, and the base operation is
still `area`; the read is `rank:area`.

This is the balancing signal the current policy does not see. The clue-type
marginal says property is 58.8 %, and comparison 32.2 %, but the `centroid`
operation is 745 of 1,157 occurrences (64.4 %). Within the property form it is
378 of 524 (72 %); within the comparison form it is 204 of 287 (71 %). A cap on
"property" or "comparison" cannot move that mix.

The `centroid` operation has two parameters that are reports, not balance rows:

- **Axis.** x is 245, y is 246, z is 254 operations. The axes are nearly equal,
  so the axis is not the skew.
- **Item.** In the clue-level count, the target category the centroid is taken
  of is edge 197, vertex 136, face 137, region 112. The item is the meaningful
  parameter; a finer target is `centroid x item`, never `centroid_x`,
  `centroid_y`, or `centroid_z`. The operation-level item needs the reference
  context, because a reference predicate may take the centroid of a filtered
  region rather than the target category.

The answer read is more balanced: area 100, identity 92, position 90, volume
73, length 64, count 4. The predicate side is the skewed side, and the
predicate side is where the reasoning happens.

A task-level archetype label is still useful as a readability projection, but
it is not the balance row. A task is a multiset; the matrix counts the
multiset. The five most common multisets are `{centroid: 2}` 47,
`{centroid: 3}` 43, `{area: 1, centroid: 1}` 32, `{area: 1}` 23, and
`{centroid: 2, length: 1}` 20. The most common task is two centroid
operations, not one centroid coordinate; a target that counts occurrences but
not task incidence would still allow every task to be a centroid task.

### 3.3 Where the plan is already inconsistent

The plan writes independent marginal targets. The sum of those targets is not
the step quota, and a target can exceed its own maximum:

- At test and validation step 1, answer-meaning and answer-format targets sum
  to 7 in a 4-task step. At test and validation steps 7–9, several dimensions
  ask for 4 in a 3-task step or 2 in a 1-task step. `coverageCounts` gives one
  task to every supported value when the total is below the value count, and
  `clampMinimums` zeroes the minimums when they do not fit but leaves the
  targets alone.
- The 62 `cap_conflict` clue-type rows keep `release_target_count` above
  `release_maximum`. Train step 3 asks for 43 comparison clues against a
  maximum of 31. The plan's clue targets sum to 926, the planned clue
  occurrences are 891, and the clue maxima sum to 658.
- Answer-meaning targets sum to 510 and answer-format targets to 510 against a
  500-task plan; target-category targets sum to 504.

This is not a share-bound problem alone. The plan is not a feasible allocation:
it is a list of per-row wishes, and the fill scheduler and `05` discover the
conflicts later.

### 3.4 The zero-target rows are dropped

`targetRows` skips a row whose `CandidateTargetCount <= 0`. The six unsupported
`operation` target-and-answer combinations and other unassigned values therefore
have no ledger row and no reason. `05` reports the coverage gap; `03c` cannot
act on it. The plan knows the row is a plan-time capability miss, but the ledger
forgets it.

### 3.5 The missing cells are mostly supply and fill

The support table has 73 supported `(step, target category, answer meaning)`
cells over steps 1–9; step 10 is unsupported. The release covers 57. Sixteen
are missing:

- **No pool census (6).** `operation` x `material_change` and `operation` x
  `topology_change` at steps 1–3 are supported by the fixture table but no
  program in the plan census has the cell. This is the `UF-7`/`MC-116`
  operation contract gap.
- **Demanded but not built (10).** `face` x `position` at steps 2, 5, 6, 7, and
  9; `edge` x `identity` at step 6; `face` x `area` at step 8; and
  `solid_state` x `extent`, `membership`, and `position` at step 1. The plan
  has positive category and meaning targets for each, and the constructor built
  none.

The marginal coverage checks pass at those steps because the category and the
meaning each appear. Only a target-and-answer coverage row sees the missing
pair.

### 3.6 The constructor cannot steer clues

`fill_scheduler.go::preferredClueTypes` computes the step's most underfilled
clue types and puts them on the request. `requests.go` documents them as a soft
hint. `dev_cache.go` includes them in the unit key.
`cover.go::searchChainWithHarvest` orders facts by extension width and stable
hash only. Nothing reads the preference. The clue mix is a byproduct of the
broad-to-narrow first-cover search.

That is the practical reason the current policy is not a balance policy: the
only channel that could steer the operation mix is dead. The plan's first
experiment is to make it real, not to build a larger allocation model on top of
it.

**Status 2026-12-02.** The pilot in section 4 makes the channel real for
operations: `searchChainWithHarvest` now orders by the policy's
`fill.operation_preference` before extension width. `preferredClueTypes` is
still unread.

### 3.7 The supply that makes some cells expensive

The capability profiles record 7,944 attempts and 316 accepted cell counts
across 413 program-cell rows; the `03b` parts hold 439 definitions. The measured
cell ratio is face 3.1 %, edge 3.4 %, region 5.5 %, vertex 3.5 %,
cadquery_profile 10.3 %, and solid_state 100 %; by meaning it is identity 3.0 %,
position 2.1 %, area 3.7 %, length 5.6 %, volume 11.9 %, and count 100 %. The
completion statuses are 117 `measured`, 99 `search_budget`, 107
`attempt_gate`, 27 `rejected`, and 63 `no_cover`. The run is limited by attempt
and search budgets at least as much as by existence. An operation target that
raises an expensive cell without raising its search budget moves the miss, not
the mix.

## 4. The operation-preference pilot, 2026-12-02

The pilot implements `OM1` and the lever half of `OM5`: a fact carries its clue
operation, the request carries the policy's operation order, and the cover
search tries a preferred operation's facts first. It carries no operation
target, no ledger row, and no selection row. The design and its poisoning are
in [`operation-balance-a-vs-b.md`](operation-balance-a-vs-b.md#6-pilot-a).

### 4.1 Setup

- Baseline: `run0005`, the cold control of the 2026-12-02 P1 dev pass: 423
  released tasks, 1,157 operation occurrences.
- Pilot: `p1-op-pilot-2026-12-02/runs/run0001`, the same selection, seeds, and
  external revision, with `fill.operation_preference` set to
  `length, angle, has_edge, volume, adjacent_to, categorical, area, provenance,
  centroid`. 420 released tasks, 1,162 operation occurrences.
- Command: `runs/manual_verification/p1-op-pilot-2026-12-02/command.sh`; the run
  directory is `runs/manual_verification/p1-op-pilot-2026-12-02/runs/run0001`.
- Supply is unchanged: the initial program-selection part and every row of
  `03a` joint support are identical between the runs; only the support file
  bytes differ (row order or metadata).
- Counting rule: an operation occurrence is a clue predicate plus a reference
  binding's measured predicate (`predicate`, `aggregation`, or `provenance`). A
  categorical reference filter (`face_surface_kind`, `position`) is not a
  separate operation. This reproduces the 1,157 baseline total exactly.
- The pilot used the shared cache and the baseline was cold; `02b` logged
  `dev cache reuse with undeclared change` for the timeout and scope atoms. The
  support tables are identical, so the comparison does not read a different
  supply.

### 4.2 Totals

| Operation | Baseline | Pilot | Change | Share base → pilot |
|---|---:|---:|---:|---:|
| centroid | 745 | 639 | −14 % | 64.4 % → 55.0 % |
| area | 178 | 163 | −8 % | 15.4 % → 14.0 % |
| length | 89 | 89 | 0 % | 7.7 % → 7.7 % |
| volume | 55 | 124 | +125 % | 4.8 % → 10.7 % |
| angle | 47 | 74 | +57 % | 4.1 % → 6.4 % |
| has_edge | 17 | 36 | +112 % | 1.5 % → 3.1 % |
| adjacent_to | 17 | 22 | +29 % | 1.5 % → 1.9 % |
| provenance | 5 | 3 | −40 % | 0.4 % → 0.3 % |
| categorical | 4 | 12 | +200 % | 0.3 % → 1.0 % |
| **total** | **1,157** | **1,162** | +0.4 % | |

Absolute deviation from the weighted target over operations fell from 550.4 to
441.4 (−20 %). At the `1.25x` preferred band, operations above the band fell
from 141 to 86; at the `2x` acceptable band, above-band operations rose from 3
to 9.

### 4.3 Per-step ratios

`observed / weighted target`, target shares fixed to the baseline support set
(`t = w_o / sum(w)` at that step).

| Operation | 1 | 2 | 3 | 4 | 5 | 6 | 7 |
|---|---|---|---|---|---|---|---|
| centroid base | 0.17x | 0.98x | 1.53x | 1.64x | 1.49x | 1.38x | 1.49x |
| centroid pilot | 0.57x | 0.74x | 1.38x | 1.42x | 1.28x | 1.22x | 1.31x |
| volume base | — | 0.55x | 0.65x | 0.78x | 0.79x | 0.70x | — |
| volume pilot | — | 2.81x | 1.71x | 1.56x | 1.65x | 0.90x | 0.84x |
| length base | — | 0.83x | 0.60x | 0.45x | 0.45x | 0.77x | 0.36x |
| length pilot | — | 0.94x | 0.56x | 0.56x | 0.62x | 0.52x | 0.21x |
| angle base | — | — | 0.23x | 0.25x | 0.29x | 0.56x | 0.62x |
| angle pilot | — | — | 0.32x | 0.32x | 0.65x | 0.75x | 1.15x |
| has_edge base | — | — | 0.08x | 0.21x | 0.79x | 0.70x | 0.30x |
| has_edge pilot | — | — | 0.62x | 0.93x | 0.79x | 1.49x | 0.35x |

Steps 8 and 9 hold two tasks each in the pilot; their ratios are not evidence.

### 4.4 Cost

| Measure | Baseline | Pilot | Change |
|---|---:|---:|---:|
| cover-search samples | 824 | 631 | −23 % |
| expansions | 5,732,844 | 4,625,328 | −19 % |
| samples at the expansion cap | 223 | 184 | −18 % |
| program attempts | 7,944 | 7,131 | −10 % |
| accepted capability counts | 316 | 320 | +1 % |

The preference made the search cheaper: a preferred operation's fact was found
earlier, and the run capped fewer samples.

### 4.5 What the pilot settles

- **The lever is real and cheap.** Reordering the facts moved the mix at every
  mid-depth step and reduced search cost. The pass condition "moves toward the
  request at an accepted cost, and an impossible preference still produces a
  valid chain" is met; the impossible-preference fallback is unit-tested.
- **The order is not the target.** Volume overshot at step 2 (2.81x, above the
  `2x` acceptable band) and stayed 1.5–1.7x at steps 3–5, because a fixed order
  keeps promoting an operation after it is filled. This is the poisoning the
  design predicted; a ledger-ranked A would stop at the row.
- **A top preference can be supply-bound.** `length` was first in the order and
  did not move in the release (89 → 89), though the candidate pool gained six
  occurrences (89 → 95). `length` facts exist for edge targets and as reference
  predicates; the preference cannot create them for a face or region cell.
- **Selection can undo construction.** The six extra pool `length` occurrences
  did not survive `03d`: the release kept 89. Construction steering alone is
  not a mix guarantee, even when the pool contains the operation.
- **The centroid drop is partly bought by overshoot.** Non-centroid
  occurrences rose by about one for every centroid occurrence lost (−106
  centroid, +111 other). With a target-driven ledger the promoted operations
  would stop earlier and some of that volume would return to centroid. The
  pilot's 55.0 % centroid share is therefore a **lower bound** on what a
  row-following A would achieve, not a forecast.
- **The mid-depth centroid remains above the preferred band.** At steps 3–7
  the pilot is 1.22–1.42x, inside the `2x` acceptable band but above `1.25x`.
  The remaining gap is not closed by ordering alone.

### 4.6 Verdict

The lever works; the target does not follow from the lever. A is worth
completing with its measured parts (`OM2`–`OM4`, the ledger-ranked preference,
and the soft `03d` row) before considering B. The pilot does not trigger B: its
movement is mid-depth, not shallow-only. It does show that the operation target
may be supply-bound at depth, where centroid is the cheap chain and every
promoted operation competes with it.

The open question for A is now sharper: whether a ledger that stops promoting
an operation at its target still reduces centroid, or whether the structural
centroid demand at depth reasserts itself and the target must be declared
supply-driven.

## 5. The final implementation run, 2026-12-02

`p1-op-final-2026-12-02/runs/run0001` is the dev sample on the implemented
operation row: operation target rows, occurrence-counted ledger, row-ranked
preference, and the soft selection row. Same selection, seeds, and shared cache
as the control. The `02b` re-entry reused all 110 units and recomputed none, so
the extraction cost was a cache hit.

The run built 430 definitions and released 419 tasks. The release share against
the empty-preference control:

| Operation | Control % | Final % | Δ pp | Target % |
|---|---:|---:|---:|---:|
| centroid | 64.0 | 55.3 | −8.7 | 39 |
| area | 16.6 | 14.1 | −2.5 | 13 |
| length | 7.0 | 7.7 | +0.7 | 13 |
| volume | 4.3 | 10.2 | +5.9 | 6.5 |
| angle | 4.0 | 6.7 | +2.7 | 13 |
| has_edge | 1.5 | 3.1 | +1.6 | 3.9 |
| adjacent_to | 1.2 | 1.7 | +0.5 | 3.9 |
| categorical | 1.0 | 0.9 | −0.1 | 3.9 |

The mix is the pilot's shape, not the target's. The ledger ranking did move:
achieved fractions were `volume` 96 %, `centroid` 86 %, `area` 65 %, `has_edge`
54 %, `length` 41 %, `angle` 36 %, `adjacent_to` 32 %, `provenance` 0 %. So
`volume` left the preference and the lagging operations stayed at the top; the
shortfall is constructible supply, not a stale order.

The operation volume is the candidate target (about twice the release), so a
dev sample that builds 430 definitions leaves the candidate rows short by
construction. The release share, not the candidate ledger, is the number that
decides whether this is a real miss. The owner decided on 2026-12-02 to keep the
implementation here: the fill and selection steering is in, and the `05` report
and range check are deferred with step 5 of
[`operation-balance-final.md`](operation-balance-final.md).
