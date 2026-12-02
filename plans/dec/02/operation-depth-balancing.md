<!-- dont-say: allow-file -->

# Operation-depth balancing: proposal, 2026-12-02

**Status:** proposal for owner review, 2026-12-02. This file owns no contract.
It records the balancing objective, the `run0005` evidence, and a proposed
target model. A decision here is written into its owning contract before it is
implemented:
[`task-structure.md`](../../../docs/dataset/requirements/task-structure.md)
section 6,
[`03a/b-balance.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/b-balance.md),
[`release-checks.md`](../../../docs/dataset/implementation/pipeline/05-validate-and-export-release/release-checks.md),
and `generator/config/p1/balance.yaml`.

The joint-demand plan is implemented and merged: squash commit `71b1950`, items
`BJ1`–`BJ7` and `BJ9` (`BJ8` stays gated), and the evidence run is the
post-joint-demand P1 dev pass. Supply identity, target-and-answer support and
pool census, the step quota in fill, the derived answer format, the one
implemented vocabulary, and the measured-max stop reason are the baseline.

## Summary

- The practical balancing target is **the geometric operation mix scaled by
  depth**: the multiset of measurements and relations the predicates apply at
  each task reasoning step count. The clue type is only the predicate form; the
  operation is the content. A task is a **multiset** of predicates, not one
  label and not an ordered sequence. The order is a construction detail.
- Aggregation and ranking are **operators over an operation**
  (`aggregation:max:area`, `rank:2:area`), not base operations. `run0005` has
  neither because they are P1 and not implemented; they are coverage gaps, not
  missing rows in the operation matrix.
- The current five-dimension policy balances proxies and hides the real skew.
  `run0005` is 58.8 % property by clue occurrence, but the `centroid` operation
  (all three axes together) is 745 of 1,157 operation occurrences (64.4 %): 378
  of 524 property clues (72 %) and 204 of 287 comparison clues (71 %). The
  clue-type cap cannot see this because every centroid is "property" or
  "comparison". `centroid_x`, `centroid_y`, and `centroid_z` are parameters of
  one operation, not three operations.
- The answer meaning is the **final read** of the chain, not an independent
  capability. It has to exist in the task definition, but it should be a
  coverage and report dimension, not a 1–10 % equal-share range. The target
  category is the domain of the chain, not a fifth independent mix.
- The balance target should be a matrix: operation × task reasoning step count,
  counted by predicate occurrence, with task incidence as a dominance guard.
  Each cell's target share is its normalized importance weight
  (`w_i / sum(w)`), default `1/n`; the owner weights are centroid 3x,
  area/length/angle 1x, volume 0.5x, and the rest 0.3x. The observed count may
  be within `0.5t..2t`, preferably `0.8t..1.25t`. Target and answer coverage are
  a second matrix; the final read and answer format are reports. A task-level
  archetype is a readability projection, not the target.
- The risk is steering cost. The constructor cannot steer clues:
  `preferredClueTypes` is computed by the fill scheduler and carried on the
  request, but `searchChainWithHarvest` never reads it. The 2026-12-02 pilot
  added an operation order and measured it: the mix moved and the search got
  cheaper, but the target was not reached. The result is in
  [`operation-depth-evidence.md`](operation-depth-evidence.md#4-the-operation-preference-pilot-2026-12-02).
- The plan arithmetic is independently broken: rows keep targets above their
  own maximum, per-step targets exceed the step quota, and zero-target rows
  are dropped from the ledger. Those are fixes, not policy decisions.

## 1. The objective

`docs/paper/CAD-QA_report.docx` states the primary research question: how to
improve an LLM's raw capability to comprehend the geometry resulting from CAD
code. The dataset is about **how geometry is composed by CAD operations**, and
about answering **question over question over question** on that composed
shape, with a minimum sufficient chain. Single-entity lookup is the easy case;
generic mesh or scene reasoning is a different domain.

The report also says: "The dataset is balanced across: cues," and then stops.
That unfinished sentence is the missing balancing PRD. The plan proposes that
the sentence ends:

> ... across the operation mix at each task reasoning step count, with
> coverage of every supported target and answer cell, and a relative tolerance
> around the declared target distribution.

Balancing has one objective and two constraints:

1. **Reasoning emphasis (objective).** The operation mix at each depth follows
   the curriculum: simpler operation mixes early, mixed comparison/relation
   chains later. The mix is the target, not an accident of the search.
2. **Coverage (constraint).** Every supported target-and-answer combination
   exists at least once, so a balanced predicate mix cannot leave a whole
   target or answer unbuilt.
3. **Instantiation breadth (guard).** The predicate mix is spread across
   target-and-answer combinations: a comparison chain is not only ever a
   face-area task and a relation chain is not only ever an edge-length task.
   This is a guard on the objective, not a second balance target.

Volume, program diversity, answer diversity, and shape dependence stay as
guards and floors; they are not the primary balancing axis.

## 2. The ontology, and what it buys

A task is one chain:

```text
domain (target category)
  -> narrowing predicate 1 (clue)
  -> narrowing predicate 2 (clue)
  -> ...
  -> final read (answer meaning)
```

- The **target category** is the initial type constraint: "the answer is a
  face." It defines the candidate universe.
- A **clue** is a predicate over that universe: a property, relation,
  comparison, aggregation, or provenance condition. It narrows the candidates.
- The **answer meaning** is the final read: "its area", "which one", "is it
  inside". It produces the answer.
- The **answer format** is the output encoding, derived from the read.
- The **task reasoning step count** is the chain length: clue steps, reference
  condition steps, and the answer step when the answer is a value.

The clue and the answer can draw from the same measurement vocabulary. A
comparison clue about length and a length answer both exercise length, but in
different roles: one evaluates a predicate, the other computes a value. The
current policy counts the first under `clue_type` and the second under
`answer_meaning`, so it never sees the shared capability. That is a balancing
defect, not only a reporting one: the policy can equalize the answer meanings
while the operation mix stays skewed, or the reverse.

The full task shape is:

```text
task_shape = (
  domain: target_category,
  predicate_multiset: {
    (operator, operation, reduction_form, parameters): count,
    ...
  },
  read: (answer_meaning, operation, parameters),
  step_count
)
```

A predicate is a tuple, not one value:

- **operator** — property, relation, comparison, aggregation, provenance.
  Aggregation carries its own operator: max, min, or rank.
- **operation** — the measurement or relation the predicate applies:
  centroid, area, length, volume, angle, `has_edge`, a provenance method, and
  so on.
- **reduction_form** — how a reference is reduced: `filtered` (a
  condition-defined set), `selected_in_earlier_clue` (a set an earlier clue
  left), `aggregated` (a max/min/rank over a set), `named_reference_set` (a
  declared and narrowed set, P1), or `cross_state` (P2). No reference form
  means a constant threshold or a direct target property.
- **parameters** — for example the centroid axis and item, the angle pair kind,
  the comparator and threshold, or the rank position.

The balance unit is the **multiset**, not the sequence. The target is a
distribution over counts such as

```text
{centroid: 20, area: 10, length: 10, has_edge: 10, adjacent_to: 10, volume: 10}
```

not a distribution over ordered chains `[centroid, area, length, ...]`. The
clues may appear in any order; two tasks with the same multiset are the same
balance row. The construction still records the ordered sequence for validity
and for `selected_in_earlier_clue`, but the sequence is not part of the balance
target.

Aggregation and ranking are **operators over an operation**, not base
operations. `aggregation:max:area` is "the largest face by area";
`rank:2:area` is "the second largest face by area." The `Rank` answer meaning is
a read of the target's position in an ordered set; its operation is the
ordering measurement, not a separate `rank` measurement.

Plain filtering is not a separate operator. "The centroid of an edge is smaller
than X = 123" is `operator=property`, `operation=centroid`,
`parameters={axis: x, item: edge, comparator: lt, threshold: 123}`, and no
reference form: the predicate compares to a constant. If it compares to another
edge's centroid, `operator=comparison`, the operation is still `centroid`, and
the reference form says how that other edge or set was found.

References are a parameter of the predicate, not a balance axis. They are one
way to add a reference condition step: an inline reference states one condition
and contributes one step; a named set's declaration plus its set clues add
steps; a later clue reading an earlier set adds none, because the earlier clue
counted it. They are useful for depth only when they are necessary; the task
structure rejects a set that shrinks without changing the answer. The plan
reports the reference-form mix, but does not give it an equal-share target. The
depth target drives how many references are needed; the reference form is the
mechanism.

The existing **target-and-answer combination** is the projection of the shape
onto `(split, step, target category, answer meaning)`. It is the coverage and
feasibility unit; it is not the balance row.

**What the shape view buys.** It shows that the property marginal (the
one-dimensional total across all target-and-answer combinations) is not the
reasoning mix, that the answer meaning is a read, and that target/answer
balance is instantiation rather than a fifth independent mix. The balancing
target becomes the operation mix per depth.

**What it does not buy yet.** The constructor's only cheap lever is the
predicate preference in the chain search. The chain search still has to choose
an order to build a valid chain, but the balance target is the multiset, so the
order is a construction detail, not a balance unit. The plan targets `operation
mix x depth`, and the escalation is a better multiset request, not an ordered
target.

## 3. What `run0005` measured

`run0005` is the `--no-cache` cold control of the 2026-12-02 P1 dev pass:
`dev_sample`, 500-task target, 423 released tasks over 88 programs and 86
families, with 234 distinct answers. The detailed measurement is in
[`operation-depth-evidence.md`](operation-depth-evidence.md).

The headline numbers:

- 1,157 operation occurrences across 423 tasks, not 891 clues; the extra 266
  are reference predicates.
- `centroid` is 745 of 1,157 operations (64.4 %), and it appears in 82.7 % of
  tasks.
- The plan arithmetic is independently broken: targets above their own maximum,
  per-step targets above the step quota, and zero-target rows dropped from the
  ledger.
- 16 of 73 supported target-and-answer combinations are missing: 6 with no
  pool census and 10 demanded but not built.
- `searchChainWithHarvest` does not read `preferredClueTypes`; the only steering
  channel is dead.
- The supply is budget-limited as much as existence-limited: 117 `measured`,
  99 `search_budget`, 107 `attempt_gate`, 27 `rejected`, and 63 `no_cover`.

## 4. The balance target

### 4.1 The primary matrix

Rows are predicate pairs `(operator, operation)`: the operator is the predicate
form (property, relation, comparison, aggregation, provenance) and the
operation is the measurement or relation it applies (`centroid`, `area`,
`length`, `volume`, `angle`, `has_edge`, a provenance method). Columns are task
reasoning step counts. Each cell carries two counts:

- **occurrences** — how many predicates apply the pair;
- **task incidence** — how many tasks contain at least one such predicate.

The occurrence count is the reasoning volume and the target. Incidence is not a
second equal-share target: it is a coverage floor (at least one task per
supported cell) and a dominance cap (an operation may not exceed `2x` its
target incidence share). That keeps one target vector and still stops a task
with three centroid clues from looking like three independent uses.

The matrix has two readable projections:

- **operation × step** — the base capability mix;
- **operator × step** — the form mix.

The exact target is a distribution over predicate **multisets**. The
`(operator, operation)` and `operator` tables are its marginal projections. A
multiset row is `{centroid: 2, area: 1}`, not `[centroid, centroid, area]`.
The target distribution is set at three levels:

```text
P(step)                                       # the curriculum
P(target category, answer meaning | step)     # the target-and-answer combination
P(predicate multiset | step, combination)     # the operation mix within the combination
```

The operation is **not** a fifth dimension of the target-and-answer
combination. That combination remains `(step, target category, answer
meaning)`; the operation mix is a marginal of the tasks that fill it, not a
conditioner of it. Conditioning the combination on the operation would
recreate the five-way cross-product that
[`c-quota-allocation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md)
forbids, and the arithmetic would become infeasible again.

Carrying the combination is not the same as balancing it. Every task still has
one target category and one answer meaning; the switch changed the balance axis
to the predicate multiset, not the task's fields. The combination is the
coverage, instantiation, and feasibility unit: the constructor resolves it and
the support table witnesses it. The operation mix is the balance row. Drop the
combination and the operation mix can be perfect while whole target/answer
pairs are missing; drop the operation mix and the combinations can be covered
while every task is a centroid filter.

The combined target is the product. The owner sets the step mix and the
predicate mix through the normalized weights in 4.3; the instantiation defaults
to uniform over the supported cells and can be weighted for emphasis. The matrix
is a flattened view of those conditionals.

`aggregation` carries a sub-operator: `max`, `min`, or `rank`. The base
operation under an aggregation is the measurement being ordered — `area`,
`volume`, `length`, and so on. `rank` as an answer meaning is a read, not an
operation; its operation is the ordering measurement.

The operation vocabulary is the measurement/relation vocabulary of
`graph-content.md`: `centroid`, `area`, `length`, `volume`, `angle`, relation
types such as `has_edge` and `adjacent_to`, provenance operations, categorical
features, and the final-read operation. An operation may carry parameters:
`centroid` has an **axis** (x/y/z) and an **item** (the target category it is
taken of); `area` may have a feature kind; `angle` has a pair kind. The balance
row is the operation; the parameters are reports. The owner may choose an
`operation x parameter` row for emphasis, for example `centroid x item`, but
never `centroid_x`, `centroid_y`, or `centroid_z` as separate operations.

A task-level archetype matrix remains a readability projection. It is not the
target and should not be used to set one.

### 4.2 The coverage matrix

The second matrix is the target category x answer meaning cell, per depth or
aggregated. It is a coverage and instantiation constraint, not an equal-share
target. It is built from the target-and-answer support table intersected with
the pool census; a supported cell with no program is a plan-time capability
miss, and a cell with target 0 is a deliberate omission with a recorded reason.

The target category and the answer meaning are projections of the task-shape
plan. The answer format is derived from the meaning and is a report. The final
read distribution is a report on the instantiation matrix.

### 4.3 Weighted target and tolerance

The target is not a fixed percentage and not an absolute cap. Each level
carries a weight `w_i` for every supported value or cell. The target share is

```text
t_i = w_i / sum(w_j)
```

The structural default is `w_i = 1` for every supported value, which gives
`1/n`. The owner sets a weight above 1 for what matters more and a weight below
1 for what matters less. A weight of 0 means the value is deliberately omitted.
The weights do not need to sum to 1; the policy normalizes them.

The owner's declared operation weights for the 2026-12-02 P1 pass are
`centroid` 3, `area`/`length`/`angle` 1, `volume` 0.5, and
`has_edge`/`adjacent_to`/`provenance`/`categorical` 0.3. The filled matrix in
[`operation-matrix-template.md`](operation-matrix-template.md) uses them.

The same rule applies to depth, operation, and operator. The instantiation
layer may carry weights too, but it defaults to uniform over the supported
cells and is reported, not equalized. The combined target is the product of the
normalized weights. This is what replaces the 25 % clue cap and the 1–10 %
meaning range.

Every cell with a positive target `t` gets a relative band:

| Band | Range | Meaning |
|---|---|---|
| Preferred | `0.8t .. 1.25t` | The target is met in practice |
| Acceptable | `0.5t .. 2t` | The owner accepts the miss |
| Coverage | at least 1 when `t > 0` | The cell is present at all |

A cell with `t = 0` has no demand. A supported cell with `t = 0` is a
deliberate omission and must say why. If `t < 1`, the coverage floor of 1
replaces the relative band, because `2t` would otherwise be below the one task
the cell needs to exist at all.

This is the "expected coverage plus or minus" rule: every supported cell with a
positive weight gets a target, and the observed count must sit in the band, or
the miss is recorded. The 25 % and 1–10 % caps are dropped. The 5–25 % format
range is a report, because the format is derived from the meaning. A dominance
guard can remain where the owner wants one; it is not the balance model.

#### What stops a value from being too frequent

Three mechanisms, in order:

1. **The target share itself.** The owner weight sets the desired frequency.
   The 3x centroid weight makes 44.5 % the target; 64.4 % is a 1.45x miss, not
   a pass.
2. **The relative upper band.** A count above `2t` is outside the acceptable
   band and is recorded as a miss; above `1.25t` is outside the preferred band.
3. **The incidence cap.** An operation may not appear in more than `2x` its
   target incidence share, so a value cannot meet its occurrence target by
   repeating inside a few tasks.

The absolute 25 % cap is gone. If the owner wants a hard fill stop, the
operation row needs a `maximum` (the
`dimensions.<dimension>.values.<value>.max` machinery already exists) or the
`2t` band must be promoted from a check to a hard row. The default keeps the
band as a check and records the miss; it does not silently accept an unbounded
value.

### 4.4 The step mix is a target, not a quota

`run0005` planned 26 / 51 / 152 / 126 / 75 / 35 / 20 / 9 / 6 and released 15 /
49 / 134 / 115 / 72 / 21 / 14 / 2 / 1. Step 1 is 1.7 points low, step 6 is 2.0
points low, and step 8 is 1.3 points low; steps 4 and 5 are 2.0 points high.
`PRD.md` section 8 calls the step mix a target and says a miss is documented and
accepted, but `release-checks.yaml` makes `step_share` enforced. That
disposition is a decision, not a derived rule.

The "steps 3 and 4 carry most benchmark tasks" claim comes from PRD R-9 and
section 8, not from a measured model result. It is consistent with the report's
"curriculum learning, starting from simpler to more complex", but it is an
assumption. The plan treats the depth distribution as a knob the owner sets.

### 4.5 The multiset is a vector of scalar targets

The allocator never enumerates multisets or solves a joint distribution. It
keeps one scalar per `(step, operation)`:

```text
target[step][op]      expected occurrences
accepted[step][op]    accepted occurrences
supply[step][op]      admissible candidates or witness programs
deficit = max(0, target - accepted)
```

**Share or count?** The target is the share `t(op | step)` from 4.3. The ledger
converts it to a count for acceptance, because a task is discrete and the
coverage floor is one task:

```text
target_count[step][op] = t(op | step) * occurrences_at_step
                       = t(op | step) * step_tasks * observed_density
deficit = max(0, target_count - accepted)
```

The count is the local realization; the share is the invariant. A larger
release or a different step mix changes the count, not the share. The score is
a normalized count, but it ranks candidates against the share target. The
tolerance band is also relative to the share (`0.8t..1.25t`), so the acceptance
test is a percentage test.

A candidate contributes a **vector**, not a scalar: a comparison clue
contributes its measurement and its reference predicate. The scheduler scores
the candidate by its worst normalized deficit:

```text
score(candidate) =
    max_op deficit[op] / max(1, supply[op]) / (1 + share_penalty)
tie-break: probe success rate desc, expected attempts asc, stable hash
```

It accepts the candidate only when it fills an underfilled row and does not
overfill any hard row. The candidate pool is bounded per request; the request
is only for an underfilled, witnessed combination; the round is bounded. The
support table is sparse, so the candidate space is not the dimension product.

**Under A, this vector steers; it does not reserve.** The fill loop accepts the
task-cell deficit; the operation deficit orders the chain search and the `03d`
soft row. The vector reservation is B, and it is described in
[`operation-balance-a-vs-b.md`](operation-balance-a-vs-b.md).

The **in-the-loop** over-frequency guard is the row `maximum`, not the band.
Without an operation `maximum`, the deficit score can still select a candidate
that adds an over-target operation as a side effect, and the band records it
after the fact. Set `max(op | step) = ceil(2 * t(op | step))` (the acceptable
upper band) as a hard row and reject a candidate that would exceed it. The
`share_penalty` in the score is per program, not per operation, so it does not
do this job. A soft `1.25t` penalty can be added if the owner wants the loop to
prefer the preferred band before it hits the hard cap.

**When the side effect is structural.** Operations are correlated: a comparison
clue contributes its measurement and a reference predicate, and some witnesses
always carry both. If every candidate that fills `angle` also adds `centroid`,
a hard `centroid` maximum either blocks the only candidates or forces the loop
to stop with the `angle` deficit open. The hard cap alone is not enough.

The support table's witness multisets are the feasible operation combinations.
The target must be a **feasible marginal**, not an independent wish:

1. Add an `over_target_penalty(c)` to the score, so the loop prefers a
   candidate with fewer over-target side effects before it hits the cap.
2. If every candidate for a deficit carries the side effect, record a
   **co-occurrence miss**, not a generic supply miss.
3. Re-project the target with a one-pass co-occurrence floor: for each
   operation `o`, the minimum count of `p` implied by the witnesses containing
   `o` is `target[o] * min_w(c_p / c_o)`. Raise `target[p]` to that floor and
   re-normalize. An exact projection is a small linear program over the witness
   multisets, not over all tasks.
4. If the re-projected target is still unreachable, accept the miss and record
   the witness set that proves it.

The plan reports the **co-occurrence matrix** — which operations appear
together — so the owner can see whether the coupling is a vocabulary choice or
a target choice.

This is a greedy multi-target cover, not an integer program. It is `O(k)` per
candidate for `k` operations and `O(batch × k)` per round, not `O(all
multisets)`. Each task records its own predicate multiset; the target is the
marginal vector. The allocator never enumerates the multiset distribution.

**Why not one scalar?** A single balance score hides which operation is
missing and lets one operation absorb the budget. The vector keeps the deficits
separate; the `max` picks the worst one, which is the same greedy rule as a
scalar per operation. The vector is also what makes the coverage floor and the
overfill check visible.

**Graph and task selection.** The plan does not scan all graphs for a global
assignment. `03a` intersects the target-and-answer support with the pool census;
a combination with no witness or no eligible program is a plan-time gap, not a
request. `03b` asks only for underfilled, witnessed combinations, builds a
bounded candidate batch, and returns each candidate with its contribution
vector. `03d` selects the release from the candidate pool with the same
deficit-fill core. The graph is analyzed once per program per revision
(`TG-10`, `TG-11`); it is not re-read per task.

**Across steps.** The step mix is a separate scalar target per step. The
allocator fills the step with the largest step deficit first, then balances the
operations inside that step. The operation target is conditional on the step,
so there is no cross-step operation tradeoff: an underfilled step is a step
deficit, and a filled step is balanced within itself. The step quota is a hard
dimension (`TG-34`); the operation target is a soft balance within it. The
operation weights are global, but the per-step shares are renormalized over the
operations supported at that step.

The limit is honest: the loop reaches a local optimum, not a global one. It can
stop with a deficit no remaining candidate can fill without overfilling a hard
row. That is recorded, not hidden. The support gate, the coverage floor, and the
bounded batch are what keep the search from becoming a combinatorial solver.

## 5. The steering pilot

The balancing target is only real if the constructor can move the operation mix
at acceptable cost. The pilot is deliberately small.

1. Expose the **operation** on each candidate fact. `factSpec` already carries
   `clueType` and `check`; the measurement or relation is inside the check. Add
   a normalized `operation` field — `centroid` (with axis and item parameters),
   `area`, `length`, `has_edge`, a provenance method, and so on — so the request
   and the search can name it.
2. Extend the request with `preferredOperations` for the cell. In the full
   design the fill scheduler computes the underfilled operations per step from
   the operation target; the 2026-12-02 pilot used a declared policy order
   instead, because the operation support table does not exist yet.
   `preferredClueTypes` remains a recorded output and is not read.
3. In `searchChainWithHarvest`, order facts by preferred operation first, then
   extension width, then stable hash. This is a soft order, not a hard filter:
   an unavailable operation falls back to the other facts.
4. Run the same cells with the default order and with the preferred order.
   Measure accepted definitions, attempts, cover-search expansions, operation
   occurrences, and task incidence, per cell.
5. Pass condition: the achieved operation mix and incidence move toward the
   request at a cost the owner accepts, and an impossible preference still
   produces a valid chain.
6. If the pass condition fails, the operation target is supply-driven. The
   policy then reports the achieved mix and accepts the miss; it does not
   pretend a quota can create an operation the search cannot build.

The pilot does not implement a sequence target. If the multiset preference is
enough to move the mix, the target stays `operation mix x depth`. If it is not,
the escalation is a finer multiset request, not an ordered balance target.

**Status 2026-12-02.** Items 1–5 are executed as the declared-order pilot. The
pass condition is met directionally: centroid fell from 64.4 % to 55.0 % of
operations, the under-target operations except `length` rose, and expansions
fell 19 %. It is not met on the target: volume overshot at step 2, `length` did
not move in the release, and `03d` dropped the extra pool `length` tasks. The
numbers are in section 4 of the evidence. The next work is the measured A:
`OM2`–`OM4`, the ledger-ranked preference, and the soft `03d` row.

### 5.1 What stays, what changes

This plan implements **A** from
[`operation-balance-a-vs-b.md`](operation-balance-a-vs-b.md): the operation row
is a second clue-type row, not the task demand. B is the deferred rewrite and
is executed only if A's pilot fails.

**Stays:**

- demand-first planning over the task cell
  `(split, step, target category, answer meaning)`: the ledger is the demand,
  each fill round ranks the remaining deficits, takes a bounded batch,
  constructs, updates the ledger, and re-ranks;
- the request still carries a soft preference, and the constructor still
  reorders facts and recomputes when the request changes;
- the per-program unit key still covers the request, so a changed operation
  preference re-runs the affected units in the same way a changed clue
  preference did;
- coverage-first ranking, the step quota, the bounded batch, the candidate
  pool, and `03d` selection. Within the coverage tier the rank is the
  normalized deficit (`TG-25`), not raw scarcity. A task combination with no
  witness becomes a plan-time `capability_deficit` (`TG-32`), so the fill loop
  does not spend its budget on a cell no program can build.

**Changes:**

- add an operation occurrence projection over the planned volume, the same
  shape as `DimensionClueType`;
- add `preferredOperations` to the request and read it in the chain search;
- add a soft `DimensionOperation` row to `03d`;
- add an operation denominator and matrix to `05`;
- the ledger records the observed operation counts; the old marginal caps
  become reports.

The task demand is unchanged. The operation row steers construction and is
selected within the pool; it does not reserve a task. The guarantee is
pool-bounded, and a miss is recorded.

### 5.2 Inheritance audit

The last three redesigns produced durable mechanisms and failed choices. The
rule is: inherit the mechanisms and invariants, not the numbers or labels that
were tied to the old mix. A choice not in the inherit table is not silently
kept; it needs a reason.

**Inherit.**

| Choice | Source | Why it survives | What changes here |
|---|---|---|---|
| Separate supply, demand, and allocation; capacity is a ceiling | Nov 30 redesign §1.1; diagnosis | Conflating them made the old caps look feasible and the pool look like the target | The operation target is demand; the witness set is supply; the pool is not divided into quotas |
| Demand-led over measured supply | `TG-20` | Supply-first accepted easy cells and left deep targets as deficits | The demand is the operation mix; the supply is the measured witness |
| Target-and-answer coverage plus pool census (constraint) | `TG-32`; [`c-quota-allocation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md) | It is a feasibility gate, not a balance row: marginal rows can each pass while the target-and-answer combination is impossible | The combination stays `(step, category, meaning)`; the operation is a marginal, not a fifth dimension |
| Hard-cell-first with a feasibility gate | `TG-2`, `TG-25`, `TG-32` | Rare cells starve if easy cells fill first; impossible cells burn budget if not gated | Rank by normalized operation deficit; a cell with no witness is a plan-time gap |
| Normalized deficit, not raw scarcity | `TG-25` | Raw scarcity ignored remaining demand and duplicated eligibility | Apply the same rank to operation rows |
| Coverage, then balance, then volume; reject overfill | `TG-2`, `TG-19` | Coverage floors must not be traded for balance; overfill must be visible | The operation target is the balance tier; the ledger records overfill |
| Step quota is a fill dimension | `TG-34` | A split total can be met while the step shape is wrong | Keep the per-step operation target |
| Measured condition count, not a clue count | Dec 1 condition-count plan | The step count is the curriculum; a clue count undercounts reference conditions | The operation count is recursive; the step count is the condition count |
| Clue type observed; answer format derived | `TG-35` | A quota cannot create a clue type; format is a projection of meaning | The operation is a **soft** request, not a hard allocation target; format stays a report |
| One target ledger, supply identity, one vocabulary | `TG-22`, `TG-31`, `TG-33` | Two ledgers disagree; a promoted program must reopen a settled ruling; scope filters made the plan infeasible | The operation request is part of the unit key; one operation vocabulary |
| Selection shares the check evaluator; coverage before balance before volume | `TG-19`, `TG-21`, `TG-26` | Selection and `05` must agree; scarce cells must not lose to surplus easy cells | Same selection, new balance rows |
| Budget and read discipline | `TG-10`, `TG-11`, `TG-23`, `TG-25`, `TG-29`, `TG-36` | Bounded batches, one graph read, and an honest stop reason are performance and determinism requirements | The target changes the rank, not the budget; a budget cut is not `no_cover` |

**Do not inherit.**

| Choice | Source | Why not |
|---|---|---|
| Independent marginal quotas as demand | Original `03a`; Nov 30 diagnosis | A task needs one value from every dimension; independently passing rows can be jointly infeasible |
| The five-way cross-product, or operation as a fifth dimension of the combination | `c-quota-allocation.md` | It multiplies supply cells; the target-and-answer combination is two-dimensional |
| The 25 % clue cap, the 1–10 % meaning range, and the 5–25 % format range | `R-12`; `balance.yaml` | They are proxies; the format is derived, the meaning is a read, and the clue cap cannot move the operation mix |
| Raw scarcity rank | `TG-2`, superseded by `TG-25` | It ignores how much demand remains and duplicates the eligibility test |
| Pure hard-first or easy-first as the order | Pre-`TG-32` loop; the opposite failure | Pure hard-first burns budget on impossible cells; easy-first starves the rare cells |
| Per-family quotas and per-program average as allocation units | Nov 30 diagnosis | Family quotas broke their own sums; a per-program average is not a ceiling |
| Clue type as a hard request, and lexical first-shape order | `TG-35`; diagnosis | A quota cannot create a clue type; lexical order caused the edge/length/number dominance |
| The old archetype label and the operation splits | [`operation-depth-evidence.md`](operation-depth-evidence.md) §3.2 | The label collapses a multiset to one row; clue count, centroid axes, angle forms, and categorical features are not separate operations |
| "Steps 3–4 carry most tasks" as a measured fact | PRD R-9 and §8 | It is an assumption; the depth mix is a knob the owner sets |
| P0/P1 scope-specific vocabulary | `TG-33` | It duplicates the vocabulary and codifies a split that is only a reporting label |
| A settled `no_request` keyed by remaining count alone | `TG-31` | A promoted program stays invisible and the loop stops early |
| Pool expansion as the first response to a deficit | `TG-20`, `TG-32` | A target-and-answer or operation miss is not automatically a supply miss; record it before expanding |

## 6. Work list

| Item | What it does | Pass condition |
|---|---|---|
| `PD1` plan arithmetic | Clamp `release_target_count` to `release_maximum`; make per-step targets sum to at most the step quota; keep a feasible reason on every conflict row | No row has `target > max`; no per-step task-dimension target sum exceeds the quota; `cap_conflict` rows no longer carry impossible demand |
| `PD2` zero-row ledger | Keep zero-target rows with their allocation reason | The six `operation` cells and every `quota_target_unassigned` row appear in the ledger |
| `PD3` operation preference pilot | Expose the operation on each fact; add `preferredOperations`; read both preferences in `searchChainWithHarvest`; measure the mix, incidence, and cost | The operation mix and incidence move toward the request at an accepted cost; an impossible preference falls back |
| `PD4` operation-depth policy | Replace the five marginal caps with an operation x step target from normalized weights, counted by occurrence, with incidence as a coverage and dominance guard, plus the relative band | The weights normalize; every supported operation with a positive weight has a target; the band is relative |
| `PD5` coverage matrix | Build the target x meaning matrix from target-and-answer support and census; add a target-and-answer coverage row to `05` | A supported cell is either covered or a recorded plan-time miss; the 16 missing cells are visible |
| `PD6` retire the invalid caps | Drop the 25 % clue and category caps and the 1–10 % meaning range; keep the format row as a derived report; keep any optional dominance guard | No infeasible absolute row remains enforced |
| `PD7` selection and fill | Use the operation-depth target; enforce the step quota and any owner-chosen guard in both plan and selection | The release does not drift from the target without a recorded miss |
| `PD8` release-scale measurement | Run the 10,000-task release and compare the operation matrix, coverage matrix, and steering cost | The matrix is met in the preferred or acceptable band, or the misses are accepted |

`PD3` is executed as the 2026-12-02 declared-order pilot; its result is in
[`operation-depth-evidence.md`](operation-depth-evidence.md#4-the-operation-preference-pilot-2026-12-02).
`PD4`–`PD7` remain open, and `OM2`–`OM4` are their prerequisites.

## 7. Decisions for the owner

1. **Operation axis.** Is the primary axis the geometric operation (centroid,
   area, length, volume, angle, has_edge, adjacent_to, provenance, ...) with the
   clue type as a modifier? The operation exposes the shared capability between
   a clue and the final read; the clue type alone cannot. Recommendation:
   operation first, clue type as the form modifier.
2. **Centroid parameters.** Treat `centroid_x`, `centroid_y`, and `centroid_z`
   as parameters of one `centroid` operation, not three operations. The axis
   distribution is nearly equal; the item distribution is edge 197, vertex 136,
   face 137, region 112. Recommendation: one `centroid` balance row; report the
   axis and item; use `centroid x item` only if the owner wants a finer row.
3. **Depth distribution.** Keep the PRD's 3–4 peak, or set a new curriculum?
   Recommendation: treat the PRD mix as the first target and measure it against
   model performance before changing it.
4. **Tolerance.** Confirm preferred `0.8t–1.25t` and acceptable `0.5t–2t`.
5. **Coverage floors.** Is one task per supported target-and-answer combination
   enough at dev, and what count floor does a release need?
6. **Answer meaning.** Coverage floor plus report, or a soft distribution? It
   is the final read, not an independent capability. Recommendation: coverage
   floor plus report; do not equalize it.
7. **Target category.** The 25 % cap is dropped. Is there any dominance guard
   left, or is the category a coverage and instantiation row only?
   Recommendation: coverage only; an optional guard is not the balance model.
8. **Multiset versus sequence.** Confirm that the balance target is the
   predicate multiset and never the ordered sequence. Recommendation: yes. The
   sequence is a construction and validity artifact; the only order-sensitive
   predicate is `selected_in_earlier_clue`, which is recorded in the task, not
   balanced as a sequence.
9. **Occurrence versus incidence.** Should the target count predicate
   occurrences, task incidence, or both? Recommendation: occurrence is the
   target; incidence is a coverage floor plus a `2x` dominance cap. Occurrence
   is the reasoning volume; a second equal-share incidence target would double
   the policy for no extra signal. The cap stops one task contributing three
   centroid clues from looking like three independent uses.
10. **Aggregation and ranking.** Confirm that `aggregation` and `rank` are
    operator values, with the operation being the ordered measurement.
    Recommendation: yes. Add `aggregation:max`, `aggregation:min`,
    `aggregation:rank`, and `read:rank` rows when the P1 vocabulary lands.
11. **Reference form.** Is the reference form a balance row or a report? The
    forms are `filtered`, `selected_in_earlier_clue`, `aggregated`,
    `named_reference_set`, and `cross_state`. Recommendation: report only. The
    depth target drives the number of references; an equal-share reference
    target would reward padding, which the task structure rejects.
12. **Importance weights.** Settled for the 2026-12-02 P1 pass:
    `centroid` 3, `area`/`length`/`angle` 1, `volume` 0.5, and
    `has_edge`/`adjacent_to`/`provenance`/`categorical` 0.3. The structural
    default stays `1/n` when a weight is absent. A later release may change a
    weight; the change is a `balance.yaml` version bump.

## 8. Evidence

- Release:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/release/current/release.parquet`.
- Operation matrix: the `03b` definition parts under
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/03b-construct-task-definitions/parts/`,
  joined to the release task IDs; the operation is read from
  `task_clues[].check` (property/comparison measurement, relation type,
  provenance operation), and `centroid_x/y/z` are normalized to one `centroid`
  operation with axis and item parameters.
- Manifest and check rows:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/release/current/manifest.json`.
- Plan:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/03a-allocate-task-quotas/parts/task-quota-plan-6.parquet`.
- Target ledger:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/03a-allocate-task-quotas/target-ledger.json`.
- Joint support:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/03a-allocate-task-quotas/support/joint-support.parquet`.
- Capability profiles:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0005/03b-construct-task-definitions/program-capability-profiles.parquet`.
- The report: `docs/paper/CAD-QA_report.docx` (a local artifact; the tracked
  Markdown is behind it).
- The 2026-12-02 joint-demand plan:
  [`balance-joint-demand.md`](balance-joint-demand.md).
- The earlier design and diagnosis:
  [`task-balancing-redesign.md`](../../nov/30/task-balancing-redesign.md),
  [`task-balancing-diagnosis.md`](../../nov/30/task-balancing-diagnosis.md).
