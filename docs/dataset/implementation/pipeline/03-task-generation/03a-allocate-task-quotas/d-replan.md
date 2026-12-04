# Replanning and deficits

**Parent:** [`README.md`](README.md).

## Replanning after a deficit

`03a` is re-entered with the current `TaskQuotaPlan`, the current
`TargetLedger`, and a `ProgramReassignmentRequest`. It emits a new plan version
and a new ledger revision; it does not construct or validate task definitions.

Accepted definitions are immutable while the program, CAD graph, and
task-definition rule versions are unchanged. If any of those inputs changes,
accepted definitions from the old inputs are not reused; `03a` starts a new plan
instead.

A plan revision is a work-list input to `03b`, not part of an accepted
definition's identity. A new plan version does not invalidate accepted
definitions: `03b` skips their `task_id`s and constructs only the remaining
work. The identity rule is in
[`../../../run-contract.md`](../../../run-contract.md#6-pipeline-stage-identity),
decided by
[`DS-ADR-07`](../../../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list).

The ledger carries accepted and rejected counts by quota target and task
reasoning step count. The measured capability profile table carries the
per-program counts; the ledger does not repeat them. A task can contribute to
several quota targets, so accepted quota-target counts are independent and must
not be added together. There are no family quotas to reconcile.

For each new absolute target, compute the remaining amount:

`remaining_quota_target_count = max(0, new_quota_target_count - accepted_quota_target_count)`

`remaining_task_reasoning_step_quota = max(0, new_task_reasoning_step_quota - accepted_task_reasoning_step_count)`

`remaining_quota_target_minimum = max(0, minimum - accepted_quota_target_count)`

`remaining_clue_occurrence_count = max(0, planned_clue_occurrences - accepted_clue_occurrence_count)`

The ledger's `remaining` is the authoritative count; the equations above are
the consistency check.

Allocate the remaining amounts with the same equations used for the first plan,
but use `remaining_quota_target_minimum` instead of the original coverage
minimum. For clue type, use `remaining_clue_occurrence_count` instead of
`planned_clue_occurrences`. A clue type with accepted clue occurrences has a
remaining minimum of zero. Do not allocate the new absolute targets again:
accepted definitions already consume part of every applicable target and
satisfy coverage.

The new absolute plan must satisfy all of these, or `03a` rejects the request
and keeps the current plan version:

- each split's `new_step_quota` sums to its split task target;
- the split task targets sum to the level's task target;
- every `new_quota_target_count` is at least its
  `accepted_quota_target_count`;
- every target stays within its `minimum` and `maximum`;
- a family with accepted tasks keeps its split;
- every split's capacity reaches its target, or `split_capacity_short` is
  recorded;
- every task-count target's new demand is within its cell supply, or
  `quota_target_infeasible` is recorded with `remaining = supply` and the
  accepted tasks already in the cell lower the new demand
  ([`c-quota-allocation.md#supply-check`](c-quota-allocation.md#supply-check)).

`03a` may apply the request to unused capacity only:

- add a new active family or program to a split, with its capacity
  (`add_family_capacity`); a reserve family is promoted through `01b`/`01c`,
  not here;
- relax a quota target within its plan bounds (`relax_target`);
- move unused candidate-level capacity to a value with slack;
- record that the request cannot be applied (`no_change`).

It does not move an accepted task to another family or split. It does not fetch,
normalize, or execute. Per-request attempt and search budgets belong to `03b`'s
fill scheduler; a `raise_request_attempts` change is a hint read there, not
stored as a family budget in the plan (`TG-23`, `TG-24`). A hint-only change
still writes a plan revision so the controller re-enters `03b`; the targets are
unchanged and accepted definitions stay immutable.

The fast loop keeps the current graphs and recomputes only the residual plan.
The slow loop adds the new families or programs from `01b`/`01c`/`01d`/`02`,
adds their capacity, assigns a split to each new family, and then recomputes the
residual plan. In both loops, `03b` resumes with the new plan version and the
same target ledger; accepted definitions are not regenerated.

The plan version increments and `parent_plan_version` names the previous
version. The previous plan and the accepted definitions remain immutable.

## Resume

A resumed run re-enters `03a` when its inputs changed. The pass reads the
committed plan it replaces and pins every family that already has accepted tasks
to the split that plan gave it. A stale plan revision is removed before the
pass runs, so the plan is not always readable; the committed `03b` definitions
then supply the same pin, because each definition carries the split it was
stamped with. A family therefore never enters the greedy ordering while it has
accepted tasks, whatever the size of the current program pool. The pass writes
the revision it was asked for; the initial revision is rewritten only after its
stale part was removed, and a controller revision keeps its own version.

## Top-up

`--add-tasks N` asks for a new plan whose `release_task_count` is the previous
release target plus `N`. In a dev sample the accepted count equals the release
target, so this is the `accepted + N` case. The controller computes the target
and passes it to `03a`; the plan records it with `parent_plan_version`. A top-up
is not a `ProgramReassignmentRequest`.

The split task targets and step quotas are recomputed from the new release
target, and the candidate target is the new release target times
`candidate_oversampling`. The scheduler ranks the remaining candidate targets;
accepted definitions are reused by `task_id` and `definition_sha256`. `01` and
`02` are not re-run. Repeating the same top-up is a no-op when the current plan
already carries the target.

## Deficits

A quota target enters the target ledger as a deficit when:

- its minimum or target count is not met after the fill rounds;
- no program in the split has the required capability;
- split capacity or a plan cap blocks it;
- the requested value is structurally infeasible.

Record the allocation detail from the pass: `coverage_infeasible`,
`answer_meaning_infeasible`, `clue_coverage_infeasible`,
`identity_quota_infeasible`, `cap_conflict`, `split_capacity_short`,
`program_floor_short`, `quota_target_unassigned`, `quota_target_infeasible`,
`attempt_gate`, `search_budget`, `answer_candidates_exhausted`, or `no_cover`.

The detail says what the allocator or constructor hit, not what to do about it.
`03c` resolve deficits maps it to a `DeficitClass`. `03c` decides whether to
sample more from existing graphs, add capacity or reserve programs, request a
supplemental `01b` selection, or accept the miss.
