<!-- dont-say: allow-file -->

# High-step depth: proposal, 2026-12-02

**Status:** proposal for owner review, 2026-12-02. This file owns no contract.
It records the measured ceilings on the 6–10 step tail and a proposed depth
model. A decision here is written into its owning contract before it is
implemented:

- [`task-structure.md`](../../../docs/dataset/requirements/task-structure.md)
  §2.2 for the depth decomposition and the clue bound;
- [`03b/a-construction.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md)
  for the search and the named-set depth rule;
- [`03a/a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md)
  for the step-capacity probe;
- [`03a` quota allocation](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md)
  and [`PRD.md` §6.1](../../../docs/dataset/requirements/PRD.md) for the plan
  rule when a declared step has no supported row.

This is the work that closes
[`MC-117`](../../../docs/dataset/implementation/missing-contracts.md#mc-117--the-named-set-depth-and-step-capacity-contract-is-undecided)
and the `P1-W1` tier work. It does not change the release claim by itself: the
6–10 gate in PRD §6.1 still decides which tiers ship.

## Summary

- The requested step count is a **depth budget over conditions**, not a claim
  about the vocabulary. Target clues are bounded by the target's distinct
  answers; reference conditions are not. The reference axis is what scales.
- Step 10 needs **no new vocabulary**. In a scratch run on the committed
  coverage fixtures, after the fact-selection fix below, two fixtures produce
  10-step definitions with five task clues each and inline references only. No
  new clue type, reference form, or answer meaning is needed.
- The 2026-12-03 re-measurement on current `main` (`P1-W6`, constructor
  `03b-m3-v12`, graph builder 8) changes the size of that claim. At the previous
  64-fact trim the fixture support table stopped at **step 8**: 0 supported
  cells at 9 and 0 at 10. `max_construction_facts: 1024`, adopted on 2026-12-03
  (P1 scope constants version 6), restores 12 supported cells at **both 9 and
  10** on the six-fixture set at the same 20,000 expansion budget and the same
  support-derivation wall time. The expanded P1 fixture set later raises those
  counts to 21 and 19; see the correction in §3.1. `P1-W6` did expand the
  vocabulary; the 64-fact trim was hiding it.
- The first blocker was **fact selection**, not capacity:
  `../../../generator/internal/stages/03-task-generation/03b-construct-task-definitions/facts.go::factsTrueOf`
  keeps the N *narrowest* facts per witness (N = 1,024 since P1 scope constants
  version 6), and a deep chain needs a broad-to-narrow staircase, so its first
  clues are exactly the facts that are dropped. The 1,024 distribution still
  caps out (`p50 = 786`, `p90 = 1,024`, 104 of 383 samples at the cap), so the
  adopted value is a support-gate value, not a measured staircase; `HD1`
  replaces it.
- The second blocker is **search cost** on large graphs: the same requests spend
  74M expansions on a 200-face program and never decide. The 2026-12-03
  measurement killed the proposed dead-state memo: the original 28× scratch
  figure was unsound and the cell is cheap at 1,024 facts; sound variants save
  0–4% ([measurement](hd2-dead-state-memo-measurement.md)). Shape-directed
  search is still needed.
- The third blocker was **planning**: `03a` sets the plan's maximum step to the
  highest step the fixture-derived support table supports. At the 64-fact trim
  that stopped at 8, so no step-9 or step-10 request reached the constructor. At
  1,024 the same table supports 9 and 10, so the clamp no longer blocks the
  tail; `HD7` still governs a declared step that has no supported row.
- The fourth is the **named-set axis**, which is the documented way past the
  distinct-answer bound but is capped at two sets of two set clues. It now
  fires (48 set reductions in the 2026-12-03 step-9 run), so the open question
  is set depth, not whether sets are used.
- The fifth is the **operation order**: the request carries the static
  `fill.operation_preference` (angle second, centroid last) instead of the
  row-ranked order the fill contract describes, so first covers are 60.9% angle
  while 66.3% of the kept fact pool is centroid. It is a balance defect, not a
  depth one, and it is recorded as `UF-19`; it also matters to `HD3` because a
  hard reorder loses 71 of 146 witnesses to the shared expansion cap (§3.6).

## 1. The problem

The thesis release targets task reasoning step counts 1–10, with 6–10 as the
P1 tail behind the PRD §6.1 gate (`DS-REQ-26`). The latest P1 runs plan and
construct steps 1–9 and produce no step 10. `MC-117` asks how deep a named
reference set may be, how many sets a task may declare, and how the step
capacity bound counts named-set conditions.

"Arbitrarily high" in this plan means the constructor must have **no fixed
depth ceiling**: a requested depth should be met whenever the geometry can
supply enough necessary conditions. Ten is a policy value for this release, not
a property of the mechanism.

## 2. What the latest runs measured

Two P1 runs are the evidence base, both 2026-12-02:

| Run | Definitions | Steps 1–9 | Step 10 |
|---|---|---|---|
| `p1-op-final-2026-12-02/runs/run0001` | 430 | 16 / 58 / 134 / 119 / 67 / 20 / 11 / 2 / 3 | 0 |
| `p1-dev-pass-bjd-2026-12-02/runs/run0005` | 439 | 19 / 57 / 134 / 118 / 73 / 21 / 14 / 2 / 1 | 0 |

All counts are `exists` (read from the committed parts; no new run was made for
this plan). Both runs predate `P1-W6`: they use constructor `03b-m3-v8` and
graph builder 7, while current `main` is `03b-m3-v12` and builder 8. Section 3.5
re-measures the tail on the current code; the numbers below are the stale
baseline, not the current capability.

- **The plan never asks for step 10.** Plans 3–6 in run0001 all record
  `max_task_reasoning_step_count: 9`; the train step quotas end at 9
  (18 / 35 / 106 / 88 / 53 / 25 / 14 / 7 / 4).
- **The support table has no step-10 row to offer.** Over 31 cells at step 10,
  0 are supported, 16 are `unknown_budget`, and 15 are
  `no_valid_construction`. The vertex, edge, and face cells at step 10 are
  `unknown_budget`, so they are undecided, not proven absent. Steps 8 and 9 have
  10 and 8 supported cells.
- **Steps 8–9 are supply-starved.** The target ledger records 12 and 8
  dimension rows at steps 8 and 9 that end in `no_spare_capacity`.
- **Named sets never fire in the v8 runs.** Both produce 0 definitions whose
  reference form is `named_reference_set`, at any step, even though
  `TestNamedReferenceSetSupportAtStepSeven` passes on `gusseted-lattice` at
  P1 scope; `polyline-bracket` is a P0-only witness and the P1 gate rejects it.
  On current `main` they do fire: the 2026-12-03 step-9 run carries 48
  `named_reference_set` clue reductions across its 83 tasks.

## 3. The four ceilings

### 3.1 Fact selection cuts the staircase

One witness's fact list is trimmed to `max_construction_facts` by
`facts.go::factsTrueOf`, sorted by extension size ascending. The 64 narrowest
facts survive. A deep chain must start broad and end narrow: with only the
narrowest facts, the first clue of the chain is gone. The search then proves
`no_cover` instead of reporting a budget cut, which is the reason the support
table calls those cells absent.

The constant's measured distribution in
[`scope-constants.yaml`](../../../generator/config/scope-constants.yaml)
(`max_construction_facts`) is `min 0, p50 64, p90 64, p99 64, max 64` over
40,041 attempts. It cannot exceed its own cap, so the distribution caps out
at the cap and the value is not a p90.

Measured 2026-12-02 in a scratch copy of the constructor, on the committed
coverage fixtures, at step 10 with a 500,000-expansion cap and 40 attempts per
cell:

| Program | `max_construction_facts = 64` | 128 | 256 | 4096 |
|---|---|---|---|---|
| `polyline-bracket` | 0 definitions, 1,730 expansions, `no_cover` | 0 | 2 definitions, 235,532 expansions | 2 definitions, 222,134 expansions |
| `box-intersect-extruded-circle` | not run | — | — | 2 definitions, 37,111 expansions |

Each step-10 definition has five task clues. Under the step contract
(`task-structure.md` §2.5) the other four steps are four reference conditions
and the answer step. The references are inline; no named set is used.

The same cell at step 9 shows the same shape on
`cylinder-loft-counterbore`: at 64 facts, no witness has a valid chain
(1,730 expansions, proven `no_cover`); at 4,096 facts, a 9-step definition
appears on the first witness in 623 expansions.

The scratch test was reverted; the tree is clean. The measurement is
`exists`, not a committed regression, until `HD5` lands.

That table is the v8 baseline. Re-measured 2026-12-03 on current `main`
(constructor `03b-m3-v12`, graph builder 8, P1 scope) with
`DeriveSupportTable` over the six coverage fixtures at steps 9 and 10, the
shipped 20,000-expansion budget, and only `max_construction_facts` varied:

| `max_construction_facts` | Step 9 supported | Step 10 supported |
|---|---|---|
| 64 (previous) | 0 | 0 |
| 128 | 11 | 8 |
| 256 | 12 | 10 |
| 512 | 12 | 10 |
| 1,024 (adopted) | 12 | 12 |
| 4,096 | 12 | 12 |

Each cell is the count of supported marginal rows out of 37. The step-9 and
step-10 support derivations take about the same wall time at every fact cap
(about 60 seconds for six fixtures and two steps), because the expansion cap
still bounds the search. The 1,024-fact value is the first that supports every
marginal row both derivations can decide at 20,000 expansions; the ten
20 remaining `unknown_budget` rows across steps 9 and 10 at 1,024 are
search-budget-bound, not fact-bound.

**Correction (2026-12-03, expanded P1 fixture set).** The counts above are over
the six extraction-capability fixtures, and those fixtures are not a complete
P1 cell set. The support derivation also ran those fixtures as P0 because it
omitted `implementation_scope`, so `edge/length` at steps 8–9 was credited to a
witness the P1 gate rejects. With the scope passed and the P1 cell witnesses
added, the checked-in P1 expected table supports 21 marginal rows at step 9 and
19 at step 10 out of 37, including `edge/length` at 8–9 through
`chamfered-box`. The table and its per-step counts are in
[`a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#q1--the-upper-end-of-the-p1-tail-is-still-undecided);
the fact-cap staircase in the table above remains a historical sweep.

### 3.2 Search cost on large graphs

On `gusseted-lattice` (200 faces, 392 vertices) the same step-10 requests spend
74M expansions and stop at the attempt gate without a decision, even at 4,096
facts. The cost is not vocabulary: no fact is missing, the search is not
pruning enough.

The 2026-12-02 scratch memo on `(depth, reference steps spent, surviving
candidate mask)` cut one cell from 61,148 to 2,197 expansions at the then
shipped 64-fact cap. The 2026-12-03 reproduction shows that figure is not a
sound win: the scratch memo also pruned terminal `clue_necessary` failures
across different chosen clue sets, and it loses a valid definition (1 → 0) on
the same cell. At the current 1,024-fact P1 cap that cell costs 3,482
expansions, and a sound memo saves 1–4%; over six fixtures at steps 9 and 10 the
expansion ratio is 1.00–1.01×. The memo is therefore not adopted
([measurement](hd2-dead-state-memo-measurement.md)). It is still not sufficient
on its own for the largest graphs; shape-directed search is the lever.

### 3.3 The plan clamps at the highest supported step

`03a` does not invent a step:
`../../../generator/internal/stages/03-task-generation/03a-allocate-task-quotas/allocate_task_quotas.go::Run`
sets the plan maximum to `support.steps[len-1]`, the highest step with any
supported cell. In `run0001` the plan stopped at 9; at the previous 64-fact trim
it stopped at **8**, because the fixture derivation had no supported step-9 or
step-10 cell. No request ever reaches the constructor, so a step-9-only plan
failed at `03a` before construction. This is the correct behaviour under the
current contract (`DS-ADR-28`: a declared step must have a supported row), but
it means a fixture-set observation silently becomes the release ceiling; at the
adopted 1,024 facts the same table supports 9 and 10, so the ceiling was the
policy constant, not the vocabulary.

### 3.4 The named-set depth axis is capped and unused

`named_reference_sets.go` fixes `maxNamedSetClues = 2`,
`maxNamedSetDeclarations = 2`, and one reader per set.
`steps.go::maxClueStepCapacity` adds at most four steps from named sets over the
base two steps per clue. The contract in `task-structure.md` §2.2 already gives
the real bound: a set that holds `s` members after its declaration supports at
most `s - 1` set clues, because each must remove a member. The constant of two
is a cost choice, not a contract bound, and it is the only axis that can lift
depth past the target's distinct answers. The 2026-12-03 step-9 run is the first
evidence that the axis is exercised: 48 of its 492 clues are set reductions, so
the question is now the depth of a set, not whether sets fire.

### 3.5 P1-W6: expanded supply, hidden by the fact cap

`P1-W6` (`15c1af0`, 2026-12-02 20:53) added the aggregation, rank, feature
volume, selector-result, and named-state vocabulary and the graph inputs they
read. Both `run0001` and `run0005` predate it, so their tail numbers are not the
current ceiling.

The 2026-12-03 re-measurement found four things:

1. **At the previous 64-fact trim, the fixture support boundary moves down to
   step 8.** P1 scope, 37 marginal rows, 20,000 expansions: 0 supported at 9
   (22 `unknown_budget`, 14 `no_valid_construction`, 1
   `target_not_identifiable`) and 0 at 10. With `run0001`'s v8 code the same
   derivation supported 8 cells at 9. A step-9-only plan therefore fails at
   `03a` on current `main`, which is what the first attempt at the 2026-12-03
   step-9 run did.
2. **The fact cap, not the vocabulary, is the boundary.** At 1,024 facts the
   fixture derivation supports 12 marginal rows at step 9 and 12 at step 10,
   with the same 20,000-expansion budget and the same wall time (section 3.1).
   The supply `P1-W6` added is real; 64 facts hides it.
3. **A step-9-only dev run at 1,024 facts constructs 83 tasks.** The
   measurement run planned 500 step-9 tasks (train 350 / validation 75 / test
   75) and produced 83, all exactly step 9, from 25 of 90 programs with graphs,
   in about 16 minutes. The cells are `face/area` (34), `face/rank` (27), and
   `face/position` (22); the split is train 53 / validation 18 / test 12. The
   plan asked 75 test tasks and filled 12, so the eval study's 20-test-task
   design is still short at the dev pool's size.
4. **The tail's target coverage is narrow, but the clue mix is the balance
   question.** The 1,024-fact fixture derivation supports only `face` targets at
   steps 9 and 10, with `area`, `position`, and `rank` meanings. That is not a
   balance defect: the 2026-12-02 balance design makes target-and-answer
   coverage a guard and the predicate (clue-operation) mix the objective
   ([`operation-depth-balancing.md`](operation-depth-balancing.md) §1 and
   §4.1). The measured step-9 run holds 492 clues over 83 tasks: property 317,
   relation 152, comparison 20, and aggregation 3, with 148 `filtered` and 48
   `named_reference_set` reductions. The operation mix is what is narrow:
   `angle` accounts for 282 measurement mentions, the three centroid axes for
   168, `area` for 87, and `length` for 1; `adjacent_to` is the only relation
   type. Clue diversity at 9 is the thing to balance, not the face-only target
   set.

The dev pool is 100 programs; the full P1 pool is about 1,000. At the measured
3.3 step-9 tasks per productive program and 25/90 productive rate, a full-pool
run should yield roughly 800 step-9 tasks, comfortably above the 134 tasks a
15% test split needs for the eval study's 20 per tier. That projection is
`[unverified — needs a full-pool run]`; it is the next measurement, not a
result.

The practical consequence for the tail: `max_construction_facts: 1024` is
adopted (P1 scope constants version 6), so the support gate admits 9 and 10. It
is not the end state — the remaining `unknown_budget` rows still need
shape-directed search (`HD3`); the dead-state memo (`HD2`) is measured and not
adopted ([measurement](hd2-dead-state-memo-measurement.md)) — but it is the
change that makes a reliable step-9 measurement possible today.

### 3.6 The operation order and the shared budget

Measured 2026-12-03 over the 24 programs of the released 56-task step-9 cut, at
the adopted 1,024-fact and 20,000-expansion caps, face target, `area` and
`position` meanings, first 8 witnesses
(`runs/manual_verification/step9-operation-mix-2026-12-03/`, a gitignored
artifact with the scratch test and the raw log):

| measurement | centroid | angle | area | adjacent_to | categorical |
|---|---|---|---|---|---|
| kept fact pool (per witness) | 66.3% | 18.0% | 12.2% | 3.3% | 0.1% |
| first cover, static order | 16.7% | 60.9% | 12.0% | 10.4% | 0.0% |
| first cover, centroid-first | 74.3% | 5.0% | 14.4% | 6.0% | 0.3% |
| release, 333 clue occurrences | 18.6% | 55.6% | 10.2% | 9.9% | 5.7% |

The kept fact pool is **centroid-heavy**, so the angle-heavy release is not a
graph or vocabulary skew and not a trim artifact (the pre-trim mix is the same
66–67% centroid). It is the fact order: the request is built with the static
`fill.operation_preference` (`length, angle, has_edge, volume, adjacent_to,
categorical, area, provenance, centroid`), which tries angle second and
centroid last. The row-ranked, live-deficit order is computed into
`s.preferredOps[key]` and never read (`UF-19`). The first cover under that
static order is 60.9% angle, matching the release; under the final deficit order
it is 74.3% centroid and 5.0% angle.

That reorder is not free. Centroid-first loses a cover for **71 of 146**
witnesses inside the same 20,000-expansion cap, because the centroid subtree
consumes the shared budget before the angle branch is tried. The same
starvation mechanism appears one level up in `HD3`: a per-order or
per-decomposition expansion share is what makes a reorder safe. This is the
concrete reason `HD3`'s remaining justification is the leftover
`unknown_budget` rows and the shared-budget starvation, not the support table,
which the 1,024-fact bump already decided.

## 4. The proposed depth model

### 4.1 The decomposition

The step contract already decomposes a task:

```text
step count = answer step
           + target clue steps
           + reference condition steps
```

with these semantic bounds:

- **Target clue steps** are bounded by the target's distinct answer count: a
  necessary target clue consumes one distinct wrong answer, so at most
  `distinct answer count - 1` target clues fit. An identity answer uses the
  candidate count instead (`task-structure.md` §2.2).
- **Reference condition steps** consume no distinct answer. An inline reference
  contributes one. A named reference set contributes its condition count, and
  a set that holds `s` members supports at most `s - 1` set clues.
- **Set clues do not read other sets**; the sets are independent bases (Q10).
- **The answer step** is zero for an identity answer and one otherwise.

Everything else is a cost constant: how many facts are enumerated, how many
set chains are precomputed, and how much search a request may spend. Those may
bound a *run*, but they must not be described as a depth the vocabulary cannot
reach.

### 4.2 Solve for a shape

A requested step count admits many shapes: a number of target clues, a
reference condition count on each, and an answer step. The constructor should
enumerate the feasible shapes and search each one, instead of asking one cover
search to discover a chain of exactly the requested length across every clue
count with a shared budget.

Shape order, first to last:

1. the fewest target clues and the deepest references, because target clues
   consume distinct answers and the penultimate set must still hold five
   distinct answers for the choice pool;
2. inline references before named sets at equal depth, because they are
   cheaper to build;
3. named sets only where the reference count on one clue exceeds one.

Each shape gets its own bounded search and records its own stop reason. A
budget cut then names the shape that failed, not the cell.

### 4.3 Named-set depth is a function of the set and the request

For a request at a given step count, a set may be narrowed by as many
conditions as its members allow (the contract's `s - 1`), up to a measured cost
cap. The number of sets is bounded by the target clues that read them, not by a
fixed constant. The depth formula and the cost cap are part of
`ConstructorVersion`; a change invalidates definitions and needs a cold run.

## 5. Work items

| Item | What it does | Pass condition |
|---|---|---|
| `HD1` fact staircase | Replace narrowest-N trimming in `facts.go::factsTrueOf` with a spread across extension-size buckets (or the Pareto frontier per clue type). The 1,024 policy value is adopted (P1 scope constants version 6); this item replaces it with a measured staircase value and distribution | At the new measured cap the fixture derivation supports 12 marginal rows at both step 9 and step 10 at 20,000 expansions; the constant is measured on a cold run, not capped out; the change is a `ConstructorVersion` bump |
| `HD2` dead-state memo — measured, not adopted | Add the `(depth, reference steps, surviving mask)` memo to `cover.go::chainSearch.descend` | The same cells construct at no more expansions than the current search; a cell with a proven `no_cover` stays proven; a memo-hit counter is recorded. The 2026-12-03 measurement found the original 28× was unsound and the sound variants save 0–4%; see [measurement](hd2-dead-state-memo-measurement.md) |
| `HD3` shape-directed search | Enumerate feasible step decompositions for the requested step count, search each under a share of the request's existing `search_budget`, and record the decomposition in the stop detail. The support-table justification is gone: the 1,024-fact bump decides 12 marginal rows at steps 9 and 10. The remaining justification is the leftover `unknown_budget` rows and the shared-budget starvation in §3.6 | At the same 20,000-expansion cap, every leftover `unknown_budget` cell at steps 9–10 is decided or names the decomposition that exhausted its share; no cell exceeds the request's `search_budget`; a decomposition that is structurally impossible is not retried |
| `HD4` named-set depth | Replace the two fixed caps with a request- and set-size-driven rule and a measured cost cap; keep one reader per set | A three-condition set constructs and counts three steps; a 10-step task on a target with fewer than six distinct answers constructs from a set chain; `MC-117`'s depth questions are answered in `a-construction.md` |
| `HD5` step-10 oracle | Add a verified 10-step record from the current `P1-W6` vocabulary at 1,024 facts, with its gold query. The v8 `polyline-bracket` chain is not a valid witness for current `main` | The record constructs through `03b` on current `main` and its gold query prints the answer; the record is listed in the oracle README |
| `HD6` support probe | Make the support derivation measure the highest reachable step per cell (probe upward) instead of only testing the planned steps, and measure it over the release pool as well as the six fixtures; record `unknown_budget` separately from `no_valid_construction` | Every step-9 and step-10 cell carries a supported row or a proven reason, on the fixtures and on the release pool; the table is regenerated |
| `HD7` plan rule | A declared step with no supported row becomes a recorded `capacity_deficit` and a failed 6–10 gate tier, not a silent lowering of the plan maximum | The plan targets the declared 1–10 mix; a missing tier is visible in the ledger and the release report names the range claimed |
| `HD8` dev measurement | Run the P1 dev pass cold and report supply, expansions, attempts, and the named-set mix per step. The 2026-12-03 step-9-only run (1,024 facts, 500 planned) is the baseline: 83 produced, 25/90 programs productive, 12 test tasks | Steps 1–10 each have at least one task, or the miss is recorded per cell; the operation and answer mixes are unchanged outside the tail |

`HD1` is the next fact-side step: the 1,024 bump already admits 9 and 10 and a
step-9 dev run produces 83 tasks, but the constant still caps out, so `HD1`
replaces it with a measured staircase. `HD3` is the search-cost lever for the
leftover `unknown_budget` rows; `HD2` is measured and not adopted
([measurement](hd2-dead-state-memo-measurement.md)); `HD4` is what makes depth
arbitrary rather than ten; `HD5` and `HD6` are the evidence that the tail is
real and population-wide; `HD7` is the owner-visible plan rule; `HD8` is the
re-measurement. `HD1` and `HD3` touch `ConstructorVersion` and invalidate
accepted definitions, so they land together and are followed by one cold run.

## 6. Regression and evidence

- `HD5`'s 10-step record is the constructor witness for the tail, in the shape
  of `p1/stacked-vertex-position-step-9.json`.
- A Go test pins that the fact staircase keeps a broad fact for a deep request
  and a narrow fact for a short one; a deep request must not be answered from a
  trimmed list that cannot form a chain.
- The 2026-12-03 measurement supersedes the memo test: the scratch memo lost a
  valid definition, and the sound variants save 0–4% on the measured cells
  ([measurement](hd2-dead-state-memo-measurement.md)).
- A Go test pins a three-condition named set and its three counted steps.
- The support-table test over the coverage fixtures is regenerated in the same
  change, as the existing `CADQA_SUPPORT_TABLE_OUT` flow already requires.
- The dev pass is the acceptance: steps 1–10 present, and the 6–10 gate
  measured rather than inferred.

## 7. Decisions for the owner

1. **Declared step with no supported cell.** Record a `capacity_deficit` and
   fail the tier, or keep the current clamp at the highest supported step?
   *Recommendation: record the deficit.* The plan is policy; the support table
   is an observation over six fixtures and must not silently become the release
   ceiling.
2. **Constructor version bump.** The fact-selection change invalidates every
   accepted definition and needs a cold run. Confirm the cost now, or stage it
   behind a flag first? *Recommendation: one bump with `HD1`–`HD3` together,
   then one cold run; a flag would double the code paths and the evidence.*
3. **Named-set depth cap.** Set-size-driven with a measured cost cap, or a fixed
   constant? *Recommendation: set-size-driven with a cost cap of four conditions
   per set to start, raised by measurement.* The contract already permits
   `s - 1`; four is a compute choice, not a vocabulary claim.
4. **Tail claim.** The release already gates 6–10 on PRD §6.1. Confirm that a
   10-step tier ships only with the gate's 30-task manual review and a test
   row, even if the constructor can build more than the planned 1% at step 10.
   *Recommendation: keep the gate unchanged; this plan only makes the tier
   constructible and measurable.*
5. **The fact cap — adopted 2026-12-03.** `max_construction_facts: 1024` is now
   the P1 scope constant (version 6). It is the first value that supports every
   decidable marginal row at steps 9 and 10 at the shipped expansion budget, and
   the support derivation shows no wall-time increase. The previous 64 was a
   capped-out value, not a measurement of the tail. `HD1` still replaces it with
   a measured staircase value and distribution.
6. **The full-pool run.** The dev pool yields 83 step-9 tasks (12 test), short
   of the eval study's 20-test-task design. A full-pool run is projected at
   about 800 step-9 tasks, but that projection is unverified. Run the full pool
   at step 9 before committing to the full release run? *Recommendation: yes.
   It is the measurement that decides whether the eval's 9-step tier is
   supplyable at release scale.*

## 8. Evidence

- Latest P1 run:
  `/home/maksym/Work/proj/Problemologist/CAD-QA/runs/manual_verification/p1-op-final-2026-12-02/runs/run0001`
- Earlier P1 dev run:
  `/home/maksym/Work/proj/Problemologist/CAD-QA/runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005`
- Plan parts (step quotas and maximum):
  `<run>/03a-allocate-task-quotas/parts/`
- Support table (step-10 reasons):
  `<run>/03a-allocate-task-quotas/support/support.parquet`
- Target ledger (steps 8–9 misses):
  `<run>/03a-allocate-task-quotas/target-ledger.json`
- 10-step scratch measurement: a reverted test against the committed coverage
  fixtures
  (`docs/dataset/implementation/pipeline/testing/fixtures/coverage-fixtures.json`),
  recorded in §3.1.
- Current-main fixture support sweep, 2026-12-03: a reverted test using
  `DeriveSupportTable` at P1 over the coverage fixtures, steps 9 and 10, with
  `max_construction_facts` at 64, 128, 256, 512, 1,024, and 4,096 and
  `max_cover_expansions` at 20,000, recorded in §3.1 and §3.5.
- Step-9-only measurement run, 2026-12-03 (1024-fact override):
  `/home/maksym/Work/proj/Problemologist/CAD-QA/runs/manual_verification/p1-step9-supply-2026-12-03/runs-facts1024/run0001`
- Its command, balance, and scope-constants override:
  `/home/maksym/Work/proj/Problemologist/CAD-QA/runs/manual_verification/p1-step9-supply-2026-12-03/`
- Real-program step-9 and step-10 probes, 2026-12-03 (builder-8 graphs, v12
  constructor), 24-program stratified sample:
  `/home/maksym/Work/proj/Problemologist/CAD-QA/runs/manual_verification/high-step-depth-sample-2026-12-03/`
- Existing 9-step oracle:
  [`p1/stacked-vertex-position-step-9.json`](../../../docs/dataset/implementation/pipeline/testing/oracles/task-construction/p1/stacked-vertex-position-step-9.json)
- Existing named-set witness:
  `03b-construct-task-definitions/named_reference_set_test.go::TestNamedReferenceSetSupportAtStepSeven`
- HD2 measurement, 2026-12-03:
  [`hd2-dead-state-memo-measurement.md`](hd2-dead-state-memo-measurement.md).

## 9. Non-goals

- No new clue type, reference form, or answer meaning. The 10-step chain uses
  the existing vocabulary.
- No change to the PRD §6.1 gate, the step mix, or the release claim.
- No change to the operation balance plan
  ([`operation-depth-balancing.md`](operation-depth-balancing.md)); the depth
  work changes which steps are available, not the operation mix model.
- No set-to-set join. A set clue still does not read another named set (Q10).
