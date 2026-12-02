<!-- dont-say: allow-file -->

# Balance is not a scheduler problem alone — joint demand, stale rulings, 2026-12-02

**Status:** working plan, 2026-12-02; the owner accepted the design, and the
contracts carry it as `TG-31`–`TG-37`. This file owns the diagnosis for why the
implemented demand-led fill still produces a skewed release. `BJ1`–`BJ7` and
`BJ9` are implemented; the P1 dev E2E ran 2026-12-02 and passes, and `BJ8` stays
gated on a later P1 runtime surprise. The earlier
design is in
[`task-balancing-redesign.md`](../../nov/30/task-balancing-redesign.md), the
earlier defect analysis in
[`task-balancing-diagnosis.md`](../../nov/30/task-balancing-diagnosis.md), and
the order/state in
[`task-balancing-work-list.md`](../../nov/30/task-balancing-work-list.md).

## Summary

The run has demand-first planning and an adaptive fill loop. For this P0 run,
three different things fail at once; the first two are scope-independent, and
the third is the vocabulary/release-boundary fact that `TG-33` fixed.

1. **The demand is not jointly feasible.** `03a` plans each quota dimension
   independently. A task needs one value from every dimension at the same time,
   so a set of rows that each pass can still be jointly short. In `run0003` the
   step-1 train rows ask for 21 tasks while their per-row minima sum to 32
   answer-meaning tasks and 108 answer-format tasks. Answer format is not even
   independent: every answer meaning has one native format, so the format
   targets are a projection of the meaning targets, not a second degree of
   freedom.
2. **The adaptive loop stops using the supply it adds.** `03a` promotes reserve
   programs as the expansion rounds fire. The plan's census grows from 82 to
   130 programs, but only the original 82 ever appear in a `03b` definition or
   capability profile. The 48 promoted programs are invisible because the target
   ledger's earlier `no_request` rulings are still treated as settled. The fill
   loop therefore finds zero requests, sets `fill_complete = true`, and `03c`
   skips the ledger because it has no pending request.
3. **The P0 check set is infeasible because the scope filters are still live.**
   The support vocabulary has three clue types against a 25 % per-type cap
   (3 × 25 % < 100 %), and this P0 release has only six non-zero answer meanings
   against a 1–10 % range (six meanings cannot sum to 100 % at 10 % each). `05`
   correctly marks those rows `infeasible`. The fix is not a second,
   scope-specific support vocabulary: `TG-33` made the P0/P1 boundary a
   reporting label and the filters are gone. The one implemented vocabulary now
   carries provenance; aggregation is not implemented by the constructor, so it
   has no row until it is built.

In this P0 run the system is not failing to decide what to build. It is building
the easy part of an unsatisfiable demand set, then stopping before it uses the
extra programs it asked for.

## Review status and scope

The owner accepted the design on 2026-12-02 and the contracts are updated. The
decisions are recorded in
[`TG-31`–`TG-37`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md).
No code, schema, or migration has been implemented yet.

| Item | Decision | Implementation |
|---|---|---|
| D1 supply identity and ruling invalidation | `TG-31` | implemented |
| D2 joint support + pool census | `TG-32` | implemented |
| D3 step quota in fill | `TG-34` | implemented |
| D4 cell-level capability | `TG-37`; fallback only, gated on a P1 runtime surprise | not implemented |
| D5 measured-max stop reason | `TG-36`; construction retry, not capability | implemented |
| D6 derive format, observe clue type | `TG-35` | implemented |
| D7 one implemented vocabulary (UF-6) | `TG-33` | implemented |

`run0003` is a P0 dev sample: `run_mode: dev_sample` and
`implementation_scope: p0`. The three-clue-type and six-meaning release is a P0
fact. The scope-independent defects are the 48 unused promoted programs, the
stale `no_request` rulings, the marginal support table that cannot speak about a
joint cell, the per-step minima and derived format projection, and the missing
step target in fill.

The plan does **not** propose making `SupportVocabulary` scope-specific. `TG-33`
records that the P0/P1 split is not a release boundary: the filters are gone and
the rows are reporting labels. A second vocabulary would codify the split and
duplicate every value. The support table is one implemented vocabulary plus a
joint cell row; `implementation_scope` stays as metadata for the batch that
landed a value.

Two records share this evidence. The
[`run0003 zero-coverage audit`](../../../docs/experiments/2026-12-02-run0003-zero-coverage-audit.md)
owns the per-value zero inventory, the operation contract gap (`UF-7`,
`MC-116`), and the by-design zeros. This plan owns the plan-model and fill-loop
causes of the non-zero skew. The audit's step-1 zero and this plan's
joint-demand defect are the same fact from two sides: the audit names the
values that are missing, and this plan names why the plan demanded them jointly
and why the loop stopped before filling them.

## What the run shows

Artifact: `runs/dev-condition-count/run0003`, release
`cadqarel:e5d4345fd2f2b8f59f71659a6381bbb89fbd5b0c9694362fc1c71413b41473cc`
(352 rows: 341 main, 11 warmup).

### The promoted programs are unused

`03a` writes plan revisions 3–9. Revisions 6, 8, and 9 add 12, 16, and 20
programs to the census, for 48 promoted programs in total. The `03b` definition
parts contain 362 definitions over 82 distinct programs; the capability profile
table contains 313 rows over the same 82 programs. None of the 48 promoted
programs has a definition or a profile row.

| Plan revision | Census programs | Added this revision | In any `03b` definition |
|---:|---:|---:|---:|
| 3–5 | 82 | 0 | 82 |
| 6 | 94 | 12 | 0 |
| 8 | 110 | 16 | 0 |
| 9 | 130 | 20 | 0 |

The 48 programs have graphs: `03a` reads their census, and `02c` built them.
They were never attempted. The final `03b` stage reports `fill_rounds = 1`; the
ledger it leaves reports `attempts_spent = 0` and 146 remaining rows. Every
remaining target-category row that our eligibility check can see has eligible
programs; for example, train step-1 `face` has 4 remaining and 35 eligible
programs, train step-3 `vertex` has 12 remaining and 32 eligible programs, and
train step-3 `cadquery_profile` has 19 remaining and 26 eligible programs. The
stop is not supply.

It is also not a budget stop. The `03b` stage records `budget_spent = false`,
and the ledger records `attempts_spent = 0` and `expansions_spent = 0`. The
final pass returns before `admit` or `trimAttemptsToRunTotal` can matter: the
candidate list is empty. A capability profile is written for every program the
pass attempts, even when every attempt fails, so the absence of profile rows for
the 48 programs proves they were never attempted, not attempted and cut off.
The only exhausted budget is the expansion-round count (round 3 of 3), which
stops adding programs; it does not explain the 27 construction rows that were
already skipped.

`03b` skips a row when the ledger already carries a settled decision for it:
`fill_scheduler.go::buildDeficits` treats both `accepted_miss` and `no_request`
as settled through `target_ledger.go::decisionSettles`. The ledger has 58
`no_request` construction-deficit rows and 35 `plan_conflict` rows. Most of the
58 say "the request was underfilled without a retryable stop detail" — but a
`no_request` is not a proof that the cell is unconstructible. It is the absence
of a retryable detail, and it is treated as terminal.

The sequence is:

1. An early revision leaves a row underfilled or unrequested.
2. `03c` records `no_request` because the row has no retryable stop detail.
3. `03a` promotes programs and writes a new plan revision.
4. `03b` re-enters, reads the old `no_request`, skips the row, and finds zero
   requests.
5. `03c` sees no pending request and returns without resolving the new state.

That is why the run is adaptive on paper but not in effect: the supply changes,
the demand does not, and the stale ruling prevents the two from meeting.

### The plan is not jointly feasible

The plan is a set of independent marginals:

- step 1 train: 21 tasks;
- target category: edge 4, face 4, operation 5, region 4, solid_state 4;
- answer meaning: count 6, extent 6, identity 1, material_change 1, membership
  4, position 1, topology_change 1, volume 1;
- answer format: boolean 6, bounding_box 7, coordinate 1, integer 5,
  multiple_choice 1, number 1.

The rows each look reasonable. A task cannot take one of each independently:

- `answer_meaning` minimums sum to 32 at step 1, above the 21-task step quota.
  `answer_format` minimums sum to 108, above the same 21. These minima come from
  `quotas.go::dimensionBounds`, which uses the split release target as the
  denominator on every per-step row, while the release check measures each
  per-step row against that step's own task count.
- The answer format is a function of the answer meaning
  (`03b/answers.go::nativeAnswerFormat`). At train step 3 the plan asks for 30
  `coordinate`, 30 `multiple_choice`, 30 `number`, and 33 `integer` tasks, but
  its own meaning targets can only produce 11 `position` (coordinate), 12
  `identity` (multiple choice), 67 number-bearing meanings, and 33
  `topology_change` (integer). The coordinate and multiple-choice targets cannot
  be met by any task set that also meets the meaning targets.
- The split-wide caps are not enforced across the step rows. Identity is 77 of
  352 (21.9 %) against a 10 % answer-meaning cap, and `number` is 210 of 352
  (59.7 %) against a 25 % answer-format cap. Each step row stays under its own
  `min(2 × target, split cap)` maximum, so the selection accepts the aggregate.
  The release check then measures the aggregate against the split cap and
  misses.

This is not a new observation that the requirements are hard. It is the
documented "necessary, not sufficient" limitation in
[`c-quota-allocation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md#supply-check).
The design did not turn that limitation into a plan-time feasibility check.

### The step mix is not a fill dimension

`03a` writes `release_step_quotas` and `candidate_step_quotas`. `03b` reads
them only as a split total (`fill_scheduler.go::splitTaskTargetMet`). The fill
cell is `(split, step, target_category)` and its desired count comes from the
category row. There is no step row in the target ledger, so the scheduler cannot
see "train step 3 still needs 60 tasks; stop filling step 4". The selection adds
synthetic step rows in `03d/targets.go::buildRows`, but a dev sample has
`candidate_oversampling = 1`, so selection has no surplus to rebalance with; it
selected 352 of 362 candidates.

The result is the observed mix. In the train split:

| Step | Plan | Release |
|---:|---:|---:|
| 1 | 21 | 6 |
| 2 | 41 | 20 |
| 3 | 123 | 63 |
| 4 | 103 | 95 |
| 5 | 62 | 53 |

Step 3 is 60 short; steps 4 and 5 are close to plan. The release looks
high-step-heavy because the low-step cells were the ones left underfilled or
skipped, not because the constructor cannot build them.

### The support table is marginal and scope-leaky

The deeper defect is not in `03c`'s classifier. It is that the support table
cannot answer the question the plan needs: “is the joint cell
`(category, meaning, step)` supported, with an implemented clue type?” It
answers one marginal value at a time.

`03a` derives the table from the coverage fixtures.
`iocontracts/support.go::SupportVocabulary` returns the same value set for P0,
P1, and P2, and it contains only `property`, `relation`, and `comparison`; the
comment calls a scope-specific set a future addition.
`03b/support.go::probeRequests` passes that vocabulary but not the scope to the
constructor, so the constructor can build a definition with a provenance clue.
`supportRows` then writes rows only for the in-scope dimensions, so the
provenance clue is dropped while the `operation` target and `material_change`
meaning rows are kept.

That is how the P0 table says `operation` is supported at steps 2–3 even though
operation at step ≥ 2 has no P0 clue. The witness is a fixture, and the only
operation path at that step is provenance, which is P1. The support table is not
scope-sound.

`03c/classify.go::anyProgramHasCapability` then compounds the problem: it
returns true when any profile row names the category, meaning, or format, even
with 0 accepted. `operation` has 27 profile rows, all `identity`, 1,190
attempts, and 0 accepted; every operation row is classified
`capacity_deficit`, and the controller spends expansion rounds on programs that
cannot help. D4 was proposed to fix that classifier, but it is a patch over the
support-table gap. If the plan never contained an unsupported joint cell,
`03c` would not need to infer capability from profiles.

The `operation` zero is not a permanent P1 conclusion. In this P0 run, `03b`
built six provenance-clue definitions and `03d` dropped them because provenance
is P1; a run that uses one implemented vocabulary should keep them
(`03d::releaseScopeValues` hardcoded P0; `TG-33` fixed it). The remaining
operation value-answer gap is the census/target-phrase contract in `UF-7` and
`MC-116`, not the provenance clue itself.

### A failed attempt is treated as a hard capability ceiling

`capability_profile.go::capabilityProfileUpperBound` caps a cell at
`measured_max_task_reasoning_step_count`. That value is set from the longest
chain the pass accepted (`pass.go`), not from a proof that no longer chain
exists. A request cut by `search_budget` or `attempt_gate` can therefore leave
`measured_max = 0` and remove the cell from later rounds. The bounded probe only
asks one step above the measured maximum and only once per program
(`probe_scheduler.go`), so a cell that failed at step 4 is not retried at step
4. The profile records `probe_status`, but it does not record the reason the
measured maximum is low. "No cover" and "ran out of budget" are not the same
measurement.

### The P0 checks have infeasible rows by construction

- **Clue type.** The shared support vocabulary has `property`, `relation`, and
  `comparison`. Three values cannot each be at or below 25 % of a partition:
  3 × 25 % < 100 %. The row is `infeasible`. Five implemented types would make
  it feasible (5 × 25 % = 125 %), but P1’s two extra types are declared in the
  docs and only provenance is in the constructor today, so the one implemented
  vocabulary has four clue types until aggregation lands.
- **Answer meaning.** This P0 release has six non-zero meanings (`identity`,
  `length`, `volume`, `area`, `position`, `count`). Six meanings at 1–10 %
  cannot sum to 100 %: the maximum total is 60 %. The row is `infeasible` until
  the support vocabulary and constructor implement the wider meaning set.

These are not scheduler misses. They are vocabulary/policy facts, and they
are not a reason to keep running P0 now that P1 is active. The plan still
writes clue-type and answer-meaning targets that the fill cannot meet, and
the ledger counts them as deficits, which obscures the rows that are actually
fixable. `TG-33` removed the P0/P1 release filter; it is not a request to
duplicate the vocabulary per scope.

## Accepted design

The accepted design has two parts: a small correctness fix that makes the
existing loop work as designed, and a plan-model change that makes demand
jointly feasible.

### D1 — Make the fill loop use new supply (correctness first)

This is the smallest change with the largest measured effect. It does not change
the balance model.

- Add a **supply identity** to the target ledger: a hash of the program SHA set,
  the graph identities, the capability-profile hash, the constructor version,
  and the support-table hash. On a plan revision or a `03b` re-entry, if the
  supply identity changed, drop settled `no_request` and `accepted_miss` rulings
  for construction and capacity rows. Keep only rulings whose class is
  demand-side (`plan_conflict`, `structural`) because those cannot be fixed by
  supply.
- Do not let `no_request` settle a construction deficit. `decisionSettles`
  should settle `accepted_miss` and the explicit infeasible/structural rungs,
  not every no-request. A construction row with no retryable detail is
  `unknown`, and the next fill round should ask again.
- Make `03c`'s early return compare the supply identity, not only
  `PlanVersion` and `noPendingRequest`. A new program pool is a new reason to
  resolve.
- Add a regression test with a fake scheduler: a row is underfilled, the pool
  grows, the plan revision is written, and the new program is scheduled. The
  test must fail on the current `run0003` behavior.

### D2 — Keep hard-cell-first, add a joint feasibility check

Hard-cell-first stays. `TG-2`'s coverage tier, `TG-25`'s normalized-deficit
rank, and the selection's scarce-hard-cell pass (RB8,
`TestScarceHardCellIsSelectedBeforeASurplusEasyCell`) are not being replaced.
The run shows why ordering alone is not enough: the operation rows are coverage
tier and are ranked first, but no program can construct them, and the step-1
train rows ask for 21 tasks while their own minima sum to 32 meanings and 108
formats. A rank cannot repair an empty set or an overcommitted step quota.

The missing piece is a plan-time feasibility check over the cell the constructor
can actually build:

```text
cell = (split, task_reasoning_step_count, target_category, answer_meaning)
```

This is not the five-way cross-product that `c-quota-allocation.md` forbids. It
is the two-dimensional cell the constructor resolves (`03b` projects answers per
category and meaning), and it is the cell the capability census already
measures. `answer_format` is derived from the meaning; `clue_type` and
`clue_reduction_form` stay observed outputs.

The planner should:

1. Build the **joint support set** from the constructor and the coverage
   fixtures: one row per `(category, meaning, step)` whose witness uses an
   implemented clue type and reduction form. One implemented vocabulary, not a
   P0 table and a P1 table. A P1-clue witness must not mark a P0 row; it marks
   the row in the same table because the clue type is implemented.
2. Intersect the joint support set with the **pool census**: a cell stays only
   when at least one program in the split has a census bound at that step. If
   the joint set has the cell but the pool has no program for it, record a
   plan-time capability miss with the cell set that proves it. Do not send it to
   `03b` to discover at runtime.
3. Admit only the category and answer-meaning values that appear in a surviving
   cell at that step. A value in no cell gets a zero target with
   `quota_target_unassigned`, so the coverage check names it.
4. Allocate the step quota over the admitted values as the marginal rows do
   today. The admission gate means the allocation cannot demand a pair the
   joint set did not admit; the scheduler then chooses pairs from each
   program's census.
5. Enforce the split-wide caps and floors. When the admitted values cannot meet
   a cap, record an `infeasible` row rather than silently dropping a value.
6. Write the marginal targets and the joint table. The scheduler reads the
   targets; `05` reads the same projections, and the support table records the
   admitted cells.

The plan's `quota_targets` rows remain the reporting projection, but they are no
longer independent demand. A change to the projection must change the cell plan,
not only a marginal row.

The first implementation can keep the `quota_targets` table and add a
`candidate_cells` list to `TaskQuotaPlan` (or a `cell` quota dimension keyed by
`category|meaning`). The ledger and `05` can keep their row keys; the scheduler
reads the cell list. A later cleanup can make the cell the ledger row.

D2 does not decide which cell is selected first. It only decides whether the
plan may ask for a cell at all. A hard cell with a supported program stays in
the plan and stays first in the coverage tier; a hard cell with no supported
program becomes an `infeasible` row with the cell set that proves it, instead
of a target the scheduler spends rounds failing to fill.

The current support table cannot do step 1. It is marginal, fixture-based, and
scope-leaky, and it has no joint row. The fix is to add the joint row and make
the witness use the one implemented vocabulary, not to build a second
scope-specific table. Once D2 exists, D4 has no job at plan time.

### D3 — Make the step quota a fill dimension

Add the per-split step remaining to the scheduler's state. A cell request is
skipped or down-weighted when the split's step target is met, not only when the
split's total task target is met. The selection already has synthetic step rows;
the fill loop should use the same limit so the candidate pool has the right
shape before selection. This is what makes a dev sample with oversampling 1
useful; otherwise the dev release is only the constructor's first choices.

### D4 — Fallback: classify an unexpected runtime failure

**Withdrawn as a primary fix.** D4 was proposed to replace the marginal
`anyProgramHasCapability` check with a cell-level measured-capability check. It
is the wrong layer for the `operation` case: if D2’s joint support and pool
census are correct, an unsupported cell never reaches `03b`, and there is
nothing to classify.

Keep D4 only as a conservative fallback for a cell that passed plan-time support
and census but failed at runtime. There, use three-valued evidence:

- `Positive`: a profile row for the same `(category, meaning, step)` with
  `accepted_count > 0`, or a measured step at or above the requested step.
- `Negative`: every eligible program was attempted at the requested step and
  ended in terminal `no_cover` after all candidates were searched.
- `Unknown`: no attempt, a budget cut, an attempt gate, a validity rejection,
  or a stale profile.

Only `Negative` is `capability_deficit`; `Unknown` stays a construction retry or
probe, never a capability stop. The row’s own `AllocationDetail` remains the
strongest evidence. This fallback is not the mechanism that fixes `operation`,
and it should not be implemented unless a P1 run shows a runtime capability
surprise that plan-time support missed.

### D5 — Separate "no cover" from "budget cut" in the profile

Record the stop reason on the measured cell. Only a `no_cover` result after all
candidates were searched may set a hard measured maximum. A `search_budget` or
`attempt_gate` result sets an `unknown` status and leaves the cell eligible for
a retry with a larger per-request budget. The probe should be able to ask the
demanded step, not only `measured_max + 1`, when the recorded maximum came from
a budget cut rather than a proof.

### D6 — Derive format and observe clue type

**Approved by the owner on 2026-12-02; not implemented.** Remove
`answer_format` as an independent planning dimension. Its target is the
projection of the meaning plan, and its check is a report on that projection.
The same applies to clue type at P0: the plan should not create clue-type quota
rows that the constructor cannot steer. The selection can keep clue rows as soft
scores and the bounded repair; the fill should not treat them as demand.

This also removes the 355 counts of `plan_conflict` in `run0003` that are almost
all clue-type rows hitting the infeasible 25 % cap.

### D7 — Follow TG-33: one implemented vocabulary

The P0/P1 split is not a release boundary. `TG-33` records the decision and the
code now follows it: `step_count_range_p0` is an enforced `set_equal` over
`{1..5}`, `03d::releaseScopeValues` hardcodes P0, and `SupportVocabulary`
returns the same value set for P0, P1, and P2. The fix is not to make
`SupportVocabulary` scope-specific; that would duplicate the vocabulary and
codify the split.

The rule should be:

- one implemented vocabulary, shared by every release;
- `implementation_scope` stays as metadata for the batch that landed a value,
  not as a filter;
- `03d` selects every implemented value, whatever the requested scope;
- the P0/P1 release rows become reporting labels or disappear.

When the P1 constructor lands, the same joint support table gains aggregation,
provenance, and the P1 meanings. There is no second support table to maintain.
The P0 run should be retired as balance evidence; a P1 run reports the real
support state of the one table.

The owner still decides whether P0 remains a safety-net release or is retired
entirely. If it remains, it is a smaller release of the same vocabulary, not a
filtered vocabulary.

## Work list

| Item | Status | Depends on | Pass condition |
|---|---|---|---|
| `BJ1` supply identity and ruling invalidation | done | none | a promoted program is scheduled after the pool grows; a `no_request` construction row is retried |
| `BJ2` joint support + pool census | done | `BJ1` | the support table has a joint `(category, meaning, step)` row with its witness clue types; an unadmitted pair is a plan-time capability miss |
| `BJ3` one implemented vocabulary (TG-33) | done | `BJ2` | `SupportVocabulary` is not duplicated per scope; `03d` selects every implemented value; the P0/P1 rows are reporting labels |
| `BJ4` step quota in the fill scheduler | done | `BJ1` | a step does not exceed its split quota while a lower step is underfilled |
| `BJ5` joint-cell admission and plan margins | done | `BJ2`, `BJ4` | every per-step minimum is ≤ the step quota; an admitted set that cannot meet a split cap is `infeasible`, not a task target |
| `BJ6` derive answer format, observe clue type | done | `BJ5` | no independent format or clue demand; the checks read the derived rows |
| `BJ7` dev sample with oversampling 2 or a sample-only balance label | done | `BJ5` | a dev release is either rebalanced by selection or marked as a sample that cannot satisfy release balance |
| `BJ7` note | — | — | the existing `--dev-sample` mode labels the run `RunModeDevSample`, its check file has no enforced row, and the sample is never exported (`TestDevSampleChecksPolicyLoads`). Oversampling stays 1; the sample is labelled, not rebalanced. |
| `BJ8` fallback runtime capability guard (D4) | gated | `BJ2`, `BJ7` | only after a P1 run shows a runtime surprise; `Negative` requires a complete proof and `Unknown` never stops |
| `BJ9` measured-max stop reason (D5) | done | `BJ1` | a budget-cut cell remains eligible; a `no_cover` cell is capped |

## Verification

- `Test03bPromotedProgramIsScheduled` (new): a settled `no_request` row with an
  unchanged remaining count is scored again after the plan promotes a program.
  `Test03bRunUsesAPromotedProgramAfterSupplyChange` covers the same regression
  through `Run`, including the ledger's identity. This is the `BJ1` regression
  for the 48 unused programs.
- `TestInvalidateSettledRulingsScopesToSupply` (new): a supply change drops a
  settled construction ruling but keeps a demand-side plan conflict.
- `TestJointSupportNeedsOneWitness` (new): two supported marginal rows do not
  add up to a joint cell (`BJ2`).
- `Test03aJointCellAdmitsOnlyConstructiblePairs` and
  `Test03aJointCellNeedsAProgramInTheSplit` (new): an unadmitted value gets a
  zero target with `quota_target_unassigned`; a supported pair with no program
  in the split is a plan-time capability miss.
- `TestObserveDefinitionRejectsAnUnimplementedClue` (new): a witness whose clue
  type is not implemented supports neither the joint nor the marginal row.
- `TestSupportVocabularyIsOneImplementedSet` and
  `TestSelectionKeepsEveryImplementedValue` (new): P0/P1/P2 share one
  vocabulary, and selection keeps every implemented value (`BJ3`).
- `Test03aPlanMarginsFitTheStepQuota` (new): for every split, step, and
  dimension, the sum of row minima is at most the step quota, or the row is
  `infeasible`.
- `Test03aFormatIsDerivedFromMeaning` (new): the format projection equals the
  meaning-derived format counts; no independent format target can disagree.
- `Test03dSelectionRespectsSplitCaps` (new): the selection's aggregate category
  and meaning shares are within the split caps, not only the per-step maxima.
- `TestUpperBoundHonorsCompletionStatus` (new): a complete `no_cover` caps the
  cell, while a search-budget cut, attempt gate, validity rejection, or
  unattempted cell stays eligible at the demanded step (`BJ9`).
- A P1 dev E2E: a 500-task run with a pool expansion promotes programs, uses
  them, and reduces the deficit. The run records the new programs in `03b` parts
  and capability profiles, selects every implemented value, and has one joint
  support table. Verified 2026-12-02; see
  [P1 dev run](#p1-dev-run--2026-12-02).

## P1 dev run — 2026-12-02

The run is
`runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0001`, with its
command in `command.sh` beside the run root. It uses the same external dataset,
seed, selection policy, `shard-count`, and P1 policy files as
`p1-dev-pass-2026-12-01e`, and the shared cache. The first pass took 5m04s
(11:50:24–11:55:28); the resumed `05` took 127 ms.

| Measure | `p1-dev-pass-2026-12-01e` | this run |
|---|---:|---:|
| plan target | 500 | 500 |
| definitions | 339 | 440 |
| selected tasks | 337 | 432 |
| unfilled tasks | 163 | 68 |
| plan revisions | 3–6 | 3–6 |
| census, first → last revision | 91 → 99 | 91 → 99 |
| promoted programs | 8 | 8 |
| promoted programs attempted | 8 | 7 |
| promoted programs with a profile | 8 | 6 |
| promoted programs that built a task | 2 | 1 |
| fill expansion rounds | 2 | 3 |
| attempts / expansions | 1,107 / 1.46M | 2,447 / 34.39M |

The release is 69 / 296 / 67 by split and 14 / 48 / 145 / 123 / 66 / 22 / 13 /
0 / 1 / 0 at steps 1–10. No step exceeds its plan quota. `05` completes: the one
enforced row (`graph_completeness`) passes at 99 of 99, every other row is
`reported` under the dev checks file, and the release table has 432 rows.

What the run verifies, item by item:

- `BJ1`/`TG-31`: the census grows 91 → 99 over three expansion rounds;
  seven of the eight promoted programs are attempted, six appear in the
  capability profiles, and one builds a task at step 6. The promoted programs
  are scheduled, which is the regression `run0003` failed.
- `BJ2`/`TG-32`: the derivation writes
  `support/joint-support.parquet` (840 rows: 10 steps × 7 target categories ×
  12 answer meanings) with the witness program, clue types, and reduction
  forms. Supported joint cells are 10 / 12 / 14 / 11 / 10 / 7 / 5 / 2 / 2 / 0
  at steps 1–10. Steps 8 and 9 are supported, step 10 is not; the plan's
  maximum is 9. Every planned `(target category, answer meaning)` pair is
  admitted through a joint cell. Operation stays at zero because its only
  supported meanings (`material_change`, `topology_change`) have no program
  census bound; that is `UF-7`/`MC-116`, not a joint-admission defect.
- `BJ3`/`TG-33`: the run is `--scope p1`, and selection keeps every implemented
  value that exists in the candidate pool; no value is dropped for carrying a
  P0 label. `operation` and the unbuilt meanings are zero because the pool has
  no candidate, not because selection filtered them.
- `BJ4`/`TG-34`: track the release step counts against the plan step quotas; no
  step exceeds its quota.
- `BJ5`/`TG-32`: eleven plan rows record `coverage_infeasible` (the per-step
  coverage minima that cannot fit the step quota) instead of writing an
  impossible floor. The target-category and answer-meaning minima fit their
  steps; the clue-type rows count clue occurrences, not tasks, so they are not
  summed against the task quota.
- `BJ6`/`TG-35`: the answer-format targets equal the answer-meaning projection
  in every split and step (0 disagreeing groups).
- `BJ7`: the manifest is `run_mode: dev_sample`,
  `dev_sample.candidate_oversampling` is 1, and the dev checks file is the
  default.
- `BJ9`/`TG-36`: every capability profile carries `completion_status` and
  `last_stop`; the run has 120 `measured`, 112 `search_budget`, 87
  `attempt_gate`, 68 `no_cover`, and 19 `rejected` cells. The final 200 deficit
  decisions are 131 `no_request`, 69 `accepted_miss` (65 `no_spare_capacity`,
  4 `no_eligible_program`), and all carry the final supply identity.

The `05` policy rows are measured, not release evidence: the dev checks file
reports them. `answer_meaning_share_range` and `clue_type_share_cap` report
`infeasible` for the known R-12 arithmetic (four implemented clue types against
a 25% cap; six built meanings against the 1–10% range), and
`target_category_share_cap` misses on `face` (125 of 432) and `region` (122 of
432). Those are the existing `P1-W6`/`UF-3` supply gaps, not a regression from
this branch.

**Rerun caveat.** Byte-identical reruns are not reproducible on this host yet,
and the cause is upstream of `03`: `02b` times out a varying set of programs
(`execution exceeded 30 seconds`). The controlled comparison above is valid
because `run0001` reused the same 99 `02b` units as `p1-dev-pass-2026-12-01e`
(11 failures: 5 `geometry_capture`, 4 `non_solid_result`, 1 `missing_state`,
1 `timeout`). Two `--no-cache` controls changed that pool: `run0004` built 101
`02b` units with 11 failures (4 timeouts) and selected 411 tasks; `run0005`
built 96 units with 16 failures (6 timeouts) and selected 423. Shared-cache
reruns also differ (`run0002` 414/405, `run0003` 421/412) because the `02b` dev
entries for the eleven supplemental programs are reused and the plan revisions
diverge. The E2E pass condition (promotion used, deficit reduced) holds in every
run; the exact counts require an idle host or a timeout decision before they can
be claimed as a reproducible rerun.

**Owner decision, 2026-12-02.** The `02b` wall clock is raised from 30 to 60
seconds; the decision is in
`docs/dataset/implementation/pipeline/02b-execute-cadquery.md` under Resolved
questions. The runs above measured the 30-second limit; later runs measure the
60-second one and invalidate the `02b` unit identity. The ready timeout stays
10 seconds.

Two reporting notes: the final `03b` marker reports `fill_rounds = 0`
because its last pass short-circuits; the ledger's `expansion_round` is 3 and
is the run's round count. The first run's 69 controller-written accepted misses
had an empty `miss.supply_identity`; `0c15171` stamps the decision's identity
onto the miss, and the later runs show it non-empty.

## Open questions

- Does the release selection keep the per-step maximum or the split-wide
  aggregate? The check is split-wide; the current selection is per-step. The
  owner must choose one. The working assumption uses the split-wide aggregate
  because it is what `05` measures.
- Does P0 remain as a safety-net release, or is it retired now that P1 is
  active? If it remains, it is a smaller release of the same implemented
  vocabulary, not a filtered vocabulary.
- Is operation at step ≥ 2 a P1 value by default? Its only clue is provenance.
  If P0 remains, does it ship operation as a 0-clue warmup task, or defer the
  category until P1?
- Is a dev sample allowed to fail release balance by construction? The dev doc
  says it is a sample, but the release checks still report misses. The working
  assumption marks the sample as `dev_sample` and does not treat its balance
  rows as release evidence.
- Should `run0003` stay in the balance record? It is a P0 dev sample, so it is
  evidence for the stale-ruling and promoted-program defects only, not for P1
  balance. The owner decides whether to keep it as a P0 regression fixture or
  retire it.

## Evidence

- P1 dev run, 2026-12-02 (shared cache, controlled against
  `p1-dev-pass-2026-12-01e`):
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0001`; command in
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/command.sh`.
- Cold controls for the rerun caveat:
  `runs/manual_verification/p1-dev-pass-bjd-2026-12-02/runs/run0004` and
  `runs/run0005` (`--no-cache`); the shared-cache reruns are `runs/run0002` and
  `runs/run0003`.
- Release:
  `runs/dev-condition-count/run0003/release/current/release.parquet`.
- Plan:
  `runs/dev-condition-count/run0003/03a-allocate-task-quotas/parts/task-quota-plan-9.parquet`.
- Target ledger:
  `runs/dev-condition-count/run0003/03a-allocate-task-quotas/target-ledger.json`.
- Definitions and profiles:
  `runs/dev-condition-count/run0003/03b-construct-task-definitions/parts/` and
  `program-capability-profiles.parquet`.
- Selection:
  `runs/dev-condition-count/run0003/03d-select-release-tasks/release-selection.json`.
- Support table, run copy:
  `runs/dev-condition-count/run0003/03a-allocate-task-quotas/support/support.parquet`;
  checked-in expected table:
  `docs/dataset/implementation/pipeline/testing/support-table.json`.
- The scope-filter and shared-vocabulary decision is
  [`TG-33`](../../../docs/dataset/implementation/pipeline/03-task-generation/decisions.md#tg-33--the-plan-uses-one-implemented-vocabulary-not-a-p0p1-release-boundary).
- The operation zero and its census defect are in
  [`UF-7`](../../../docs/dataset/implementation/unimplemented-fixes.md#uf-7--operation-value-answers-are-never-supported)
  and
  [`MC-116`](../../../docs/dataset/implementation/missing-contracts.md#mc-116--the-operation-target-phrase-and-candidate-set-are-undefined);
  the zero-coverage audit is
  [`2026-12-02-run0003-zero-coverage-audit.md`](../../../docs/experiments/2026-12-02-run0003-zero-coverage-audit.md).
