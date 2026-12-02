# 03d — Select release tasks

**Parent:** [`03-task-generation.md`](../03-task-generation.md).

**Purpose:** fill the release target ledger from the accepted candidate
definitions. The release is a subset of an oversampled candidate pool, chosen
against the release demand rather than sampled by hash.

`03d` is the final `03` sub-step, before `04` render prompt and choices
(`TG-21`). It is not part of the fill scheduler.

## Input / output

- Input: the accepted `TaskDefinition` candidate rows, the `TaskQuotaPlan`
  target rows (minimum, release target count, release maximum), the
  `TargetLedger` accepted counts, the release implementation scope, the balance
  and release-check policy (including `release.repair_swaps`), and the release
  seed.
- Output: a `ReleaseSelection` control record naming the selected `task_id`s,
  the unselected candidates, the repair swap count, and the per-target
  selection outcome. Each outcome carries the target, its release target count
  and release maximum, the selected count, and a disposition (`met`,
  `underfilled`, `infeasible`, or `known_miss`) with a detail.

The selected definitions are what `04` renders and `05` validates. The
unselected candidates stay in the candidate pool; they are not failures and are
not released.

## Candidate and release levels

The candidate pool is built by `03b` at
`candidate_task_target = release.tasks_min * candidate_oversampling`. The
selection chooses `release.tasks_min` tasks from it.

`candidate_maximum` is the fill cap the scheduler uses while building the
candidate pool. `release_maximum` is the PRD cap the selection enforces. The
candidate pool may exceed a release cap; selection must bring the named rows
inside it, and a clue-row overage is repaired or recorded as an outcome. One
maximum cannot serve both levels.

## Selection order

Selection uses the shared deficit-fill rank (`TG-26`,
[`algorithm/deficit-fill.md`](algorithm/deficit-fill.md)) over the release
target rows. The tier is the row's `priority`; the score is
`normalized_deficit / (1 + share_penalty) - soft_penalty`. `remaining` is
`release_target_count - selected` for the balance and volume passes and
`minimum - selected` for the coverage pass. `share_penalty` uses the selected
count per program, so a program that already contributes many release tasks
ranks below one that contributes few. `soft_penalty` is the clue-row overfill
penalty. The stable hash of the release seed and `task_id` is the final
tie-break.

The selection runs three passes and one repair:

1. **Coverage floors.** Every supported value that the release requires must
   appear at least its `minimum`. A supported value is never dropped to make a
   share fit. The pass ranks candidates by the coverage deficit with
   `minimum` as the target and no soft penalty, and takes the best candidate
   that fills a below-minimum row, stopping when a split reaches its release
   task target. A thin minimum row is therefore covered before a surplus easy
   cell, even when the surplus would improve the balance.
2. **Balance.** The pass ranks by the balance score with
   `release_target_count` as the target. A candidate whose action would push a
   split, step, target category, answer meaning, or answer format row above
   its `release_maximum` is skipped: those are hard rows. Clue type, clue
   reduction form, and operation are soft rows; they add `soft_penalty` but
   never skip the candidate. The operation row counts clue-operation
   occurrences, so a candidate that carries an under-target operation ranks
   above one that does not. The pass takes the best candidate while the score
   is positive, until the release task target or the split task target is
   reached.
3. **Volume.** The pass takes the best candidate with no hard-row violation,
   even when the balance score is zero or negative, until the release task
   target or the split task target is reached. The soft penalty still orders
   the candidates, so a candidate that worsens an overfilled clue row ranks
   below one that does not.
4. **Repair.** After the passes, the selected set has the release task target
   (or the passes recorded an underfill). The repair swaps one selected
   definition for one unselected definition in the same split. A swap is
   accepted only when it does not make any row fall below its minimum, keeps
   every hard-row maximum, and keeps the split task count, and lowers the soft
   violation
   `sum over clue rows [max(0, count - release_maximum) + max(0, minimum -
   count)]`. The repair takes the largest improvement, tie-broken by the stable
   hash, until no improving swap exists or `release.repair_swaps` swaps have
   run. `repair_swaps` records the count. A residual soft violation is a
   selection outcome, not a silent drop.

A candidate left out of all passes and the repair is an unselected candidate,
not a failure.

The selection enforces the release check set, not only the global caps:

- per-step answer-format mix;
- per-split coverage and step mix;
- the clue-type and clue-reduction-form shares;
- the 80% three-or-more-step floor;
- the plan's declared step set, including its highest step;
- the 10,000 task floor;
- the 1,000-program floor (`distinct_cad_model_count`);
- one definition per prompt identity.

The selection keeps every value the one implemented vocabulary supports; it does
not filter by `implementation_scope` (`TG-33`). `implementation_scope` is
metadata for the batch that landed a value, not a predicate over the release.
The former P0-only filter is gone. A P0 safety-net release, if the owner keeps
one, is a smaller task floor over the same vocabulary, not a filtered
vocabulary. The dev output is marked `dev_sample` and is never exported as a
release.

## Bounds, infeasible, and known misses

`03d` enforces the release bounds through the same evaluator, outcome set, and
`infeasible` rule that `03a` and `05` use (`TG-19`). It does not reimplement the
bound arithmetic.

- A bound that the coverage floor makes impossible is `infeasible`: recorded,
  non-blocking, and not a `known_miss`, because there is nothing to accept.
- A satisfiable bound the candidate pool could not fill is a miss. The fill loop
  may re-enter with a bounded top-up, or the owner accepts it as a `known_miss`.
- Only the evaluator emits `infeasible`; the row's `detail` names the missing
  cells and the residual soft violation.
- Selection never drops a supported value or a task to make a bound hold, and
  the repair never trades a coverage minimum for a clue share.
- Selection proposes a `known_miss` but never accepts one. Acceptance is the
  owner's.

A strict "never exceed a release cap" rule is rejected: coverage is already an
enforced check, and the cap must not add a second, unactionable blocker for the
same defect (`TG-19`).

## Why selection is before `04`

The selected set is what `04` renders. Selection before `04` avoids rendering
the unselected candidates. There is no backfill path to build: `04` does not
reject a task definition, and a missing template or invalid placeholder is a
`prompts.yaml` contract defect that stops the run
(`04-render-prompt-and-choices.md` §"No rejection"). `03b` builds only facts
with a template, so its vocabulary is renderable by construction. If a render
defect appears, fix the cause and rerun `04`; rerunning is cheap and the
unselected candidates are not needed.

## Determinism and re-selection

Selection is deterministic for a fixed candidate pool, release seed, policy, and
implementation scope. The rank fixes the order; the hash is only the final
tie-break. Selection is cheap, so a top-up or a changed candidate pool may
re-run it over the combined pool. Re-selection may move an old task between the
release and the unselected candidates; it does not recompute the definition.

The selection inputs that are known before the run belong in the run manifest:
release seed, policy version and hash, implementation scope, and candidate
oversampling. The target-ledger hash is a run-level result, not a run input:
`run.json` is written before `03a` creates the ledger, so the selection records
it as `target_ledger_sha256`
([`run-contract.md#912-scheduler-inputs`]
(../../run-contract.md#912-scheduler-inputs)).
They are not all definition identity: the definition is content, the selection
is a work list (`DS-ADR-07`).

## Open questions

### Q1 — Does P0 remain a safety-net release?

**Owner:** dataset owner · **Priority:** P1 · **Blocks:** the P0 release gate
and `release-checks.yaml`'s step rows.

`TG-33` removes the scope filter: the selection keeps every implemented value.
The owner still decides whether a P0 safety-net release remains. If it remains,
it is a smaller task floor over the same implemented vocabulary, and
`step_count_range_p0` becomes a reporting label rather than an enforced
`set_equal`. If it is retired, the P0 release rows disappear and the P1 release
is the only release gate. The question does not change the selection contract;
it changes which release rows exist.

## Not here

Task construction, quota allocation, the fill scheduler, prompt rendering, and
release validation/export. The shared rank and driver are in
[`algorithm/deficit-fill.md`](algorithm/deficit-fill.md).
