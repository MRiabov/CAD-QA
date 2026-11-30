# Dev sample

**Purpose:** run the production scheduler, target ledger, constructor, and
selection on a small, readable sample without pretending the output is a
release.

## Mode

`generator run --dev-sample` runs the same code path as a release with smaller
numbers:

```text
dev_sample_task_target      = 500
dev_sample_program_count    = 100
dev_candidate_oversampling  = 1
```

The program slice is the first 100 programs of the stable hash order, or the
whole pool when it is smaller; fewer than 50 is a dev input error. The mode
sets `release.tasks_min = 500`, `release.programs_min = 50`,
`active_count = 100`, and `usable_floor = 50` for the run. It does not promote
reserve programs and does not build the full graph pool.

## Custom policy

The dev run supplies a `BalancePolicy` YAML file with the same schema and loader
as `balance.yaml`. An unknown key is an error. The run names the file; there is
no separate CLI target-override language. The manifest records the policy
version and hash.

A custom dev policy may deliberately violate release coverage and balance. That
is allowed in dev. It changes demand, not validity: the task-definition rules
still apply, and an invalid definition is still a failure row.

The policy example uses a P0 value, for example
`target_category=region`, `answer_meaning=volume`,
`task_reasoning_step_count=5`, and `clue_reduction_form=filtered`. A P1 preview
may use a higher step count, for example step 10 with
`selected_in_earlier_clue`, but the run must declare the preview.

## Dev `05`

A 500-task sample fails the release `release_task_count` and `programs_min`
rows by construction. The dev run supplies a dev `--checks` file (default
`generator/config/release-checks-dev.yaml`) with the same schema as
`release-checks.yaml`; it reads `release.tasks_min = 500`,
`release.programs_min = 50`, and the dev `active_count` and `usable_floor`, and
marks the release-only rows `not_applicable` with a reason. `05` runs its normal
path, so there is no dev-only validation code. The output is marked `dev_sample`
in the manifest and is never exported as a release.

## Top-up

`--add-tasks N` raises the release target by `N` in the same run and a new plan
revision. In a dev sample the accepted count equals the release target and
`candidate_oversampling` is 1, so this is the `accepted + N` case. The scheduler
ranks the remaining candidate targets. Accepted definitions are reused by
`task_id` and `definition_sha256`; new definitions append to a new part
sequence. The top-up is idempotent when repeated.

This is the loop for testing one rare item: accept 500, ask for 1,000 more, keep
the same target, and never recompute the first 500. A policy, seed, or target
change that invalidates an accepted definition follows the normal invalidation
rules.

## Not a release

The dev sample is a review aid. Its manifest mode is `dev_sample`, its checks
are the dev variant, and it is never passed to export as a release. The release
path is the full run with the release policy and the full candidate pool.
