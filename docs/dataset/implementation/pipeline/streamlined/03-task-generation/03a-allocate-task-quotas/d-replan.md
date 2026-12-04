# 03a/d replan — residual allocation after a deficit

> Authoritative:
> `../../../03-task-generation/03a-allocate-task-quotas/d-replan.md` Models:
> `../../models/03-task-generation.md`

## Replan — residual allocation

READ:

- the current `TaskQuotaPlan` → absolute targets, `family_assignment`,
  `clue_occurrences`
- the current `TargetLedger` → accepted counts per quota target and task
  reasoning step count
- the measured capability profile table → the per-program accepted counts
- `ProgramReassignmentRequest` from `03c`

TRANSFORM:

- on `ProgramReassignmentRequest`, compute the remaining amounts:
  - `remaining_quota_target_count = max(0, new_quota_target_count - accepted_quota_target_count)`
  - `remaining_task_reasoning_step_quota = max(0, new_task_reasoning_step_quota - accepted_task_reasoning_step_count)`
  - `remaining_quota_target_minimum = max(0, minimum - accepted_quota_target_count)`
  - `remaining_clue_occurrence_count = max(0, planned_clue_occurrences - accepted_clue_occurrence_count)`
- allocate the remaining amounts with the same equations, using
  `remaining_quota_target_minimum` and `remaining_clue_occurrence_count`; do not
  allocate the absolute targets again
- a clue type with accepted clue occurrences has a remaining minimum of zero
- do not move an accepted task to another family or split; a family with
  accepted tasks keeps its split
- a resumed pass reads the committed plan for that split; when the plan is gone,
  the family's accepted definitions pin it, so a larger program pool cannot move
  the family into a second split
- apply only `add_family_capacity` (add an unassigned family or program to the
  split) and `relax_target` (stay within the plan bounds); a
  `raise_request_attempts` change is a hint for `03b` and leaves the plan's
  targets unchanged (`TG-23`, `TG-24`); a `no_change` request keeps the current
  plan
- a hint-only change still writes a new plan version, because the controller
  re-enters `03b` through the plan revision; accepted definitions stay immutable
- accepted definitions are immutable while the program, CAD graph, and
  definition-rule versions are unchanged; when any of them changes, do not reuse
  them and start a new plan
- a plan revision is a work-list input to `03b`, not part of an accepted
  definition's identity; `03b` skips accepted `task_id`s and appends a revision
  part (`DS-ADR-07`,
  `../../../../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list`)
- reject the request and keep the current plan version when a new absolute
  target is below its accepted count, a bound is exceeded, the task reasoning
  step quotas do not sum to the task count, or a family with accepted tasks
  would change split
- increment `plan_version`, set `parent_plan_version`; the previous plan and
  accepted definitions stay immutable
- do not fetch, normalize, or execute
- per-request attempt and search budgets belong to `03b`'s fill scheduler; a
  `raise_request_attempts` hint is read there, not stored as a family quota
- record the allocation detail from the pass; `03c` maps it to a `DeficitClass`

WRITE:

- `TaskQuotaPlan` `(plan_version, seed, balance_policy_version)` →
  `seed, parent_plan_version, balance_policy_sha256, release_step_quotas,
  candidate_step_quotas, quota_targets, clue_quotas, clue_occurrences,
  program_census, family_profiles, family_assignment, expansion_tier,
  expansion_rounds, expansion_growth_share_per_round`
- the target ledger's allocation detail (`coverage_infeasible`,
  `answer_meaning_infeasible`, `clue_coverage_infeasible`,
  `identity_quota_infeasible`, `cap_conflict`, `split_capacity_short`,
  `program_floor_short`, `quota_target_unassigned`, `attempt_gate`,
  `search_budget`, `answer_candidates_exhausted`, `no_cover`)

## Top-up

`--add-tasks N` asks for a new plan with
`release_task_count = previous release target + N`; in a dev sample the accepted
count equals the release target, so this is `accepted + N`. The controller
passes the target and the plan records it with `parent_plan_version`. Recompute
the split and step quotas from the new release target, set
`candidate_task_target = new release task target * candidate_oversampling`, and
rank the remaining candidate targets. Accepted definitions are reused; `01`/`02`
are not re-run.
