# 03d select release tasks — candidate to release

> Authoritative: `../../03-task-generation/03d-select-release-tasks.md`
> Models: `../models/03-task-generation.md`

## Selection

READ:

- candidate `TaskDefinition` rows from `03b`
- `TaskQuotaPlan` → the target rows' `minimum`, `release_target_count`,
  `release_maximum`, and `candidate_oversampling`
- `TargetLedger` → accepted counts per target
- release policy → `release.tasks_min`, `release.splits`,
  `release.repair_swaps`, `release-checks.yaml`
- release seed and the support-table hash; `implementation_scope` is recorded
  metadata, not a filter

TRANSFORM:

- fill the release target ledger from the candidate pool; the release is a
  subset chosen against the release demand, not a hash sample
- rank with the shared deficit-fill core
  (`../../../03-task-generation/algorithm/deficit-fill.md`): tier, then
  `normalized_deficit / (1 + share_penalty) - soft_penalty`, then the stable
  hash of release seed and `task_id`; `share_penalty` uses the selected count
  per program
- coverage pass: rank by the coverage deficit with `minimum` as the target and
  no soft penalty; take the best candidate below a minimum, stopping at its
  Split task target
- balance pass: rank by the balance score with `release_target_count` as the
  target; split, step, target category, answer meaning, and answer format are
  hard rows at `release_maximum`; clue type and clue reduction form are soft
  rows that add `soft_penalty` and never skip a candidate; take while the score
  is positive, stopping at the release task target or the Split task target
- volume pass: take the best candidate with no hard-row violation, even when
  the score is zero or negative, until the release task target or the Split
  task target is reached
- repair: swap one selected definition for one unselected definition in the
  same split; accept only when the swap does not make any row fall below its
  minimum, keeps every hard-row maximum, and keeps the split task count, and
  lowers the clue-row soft violation; take the largest improvement, tie-break
  by hash, until no improving swap or `release.repair_swaps`; record the count
- never drop a supported value or a task to make a bound hold; the repair never
  trades a coverage minimum for a clue share
- enforce the release check set: per-step answer-format mix, per-split coverage
  and step mix, the 80% three-or-more-step floor, the plan's declared step set,
  the 10,000 task floor, the 1,000-program floor, and one definition per prompt
  identity
- use the shared release-check evaluator (`TG-19`), including its `infeasible`
  rule; a satisfiable shortfall is a miss the owner may accept as a
  `known_miss`
- selection proposes a `known_miss` but never accepts one
- record every candidate left out as an unselected candidate, not a failure
- keep every value the one implemented vocabulary supports; do not filter by
  `implementation_scope` (`TG-33`). A P0 safety-net release is a smaller task
  floor over the same vocabulary, not a filtered vocabulary

WRITE:

- `ReleaseSelection` → selected `task_id`s, unselected candidates,
  `repair_swaps`, and one outcome per target: target, release target count,
  release maximum, selected count, and a `SelectionDisposition` (`met`,
  `underfilled`, `infeasible`, `known_miss`) with a detail
- the selection manifest inputs (release seed, policy hash, candidate
  oversampling, target-ledger hash, support-table hash)

## Rules

- Selection runs before `04`. `04` does not reject a task definition; a missing
  template is a `prompts.yaml` contract defect that stops the run. There is no
  backfill path; rerun `04` after a fix.
- Selection is deterministic and cheap; a top-up may re-run it over the combined
  candidate pool.
- Candidate definitions are not release rows until selected.
