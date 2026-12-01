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
dev_cad_model_max_share     = 0.05
```

The program slice is the first 100 programs of the stable hash order, or the
whole pool when it is smaller; fewer than 50 is a dev input error. The mode
sets `release.tasks_min = 500`, `release.programs_min = 50`,
`release.cad_model_max_share = 0.05`, `active_count = 100`, and
`usable_floor = 50` for the run. It does not promote reserve programs and does
not build the full graph pool.

The per-program cap exists to stop one CAD model dominating a release. In a
release it is 1% of the target; in a 500-task dev sample that would be 5, which
is too shallow to show a program's range. Dev therefore uses 5% of its target,
or 25 tasks, and records the share in the manifest.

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
`task_reasoning_step_count=5`, and `clue_reduction_form=filtered`. A plan that
declares the 6–10 tail may use a higher step count, for example step 10 with
`selected_in_earlier_clue`, but the balance policy must include that step in its
declared step set.

## Dev `05`

A 500-task sample fails the release `release_task_count` and `programs_min`
rows by construction. The dev run supplies a dev `--checks` file (default
`generator/config/release-checks-dev.yaml`) with the same schema as
`release-checks.yaml`; it reads `release.tasks_min = 500`,
`release.programs_min = 50`, and the dev `active_count` and `usable_floor`, and
marks the release-only rows `not_applicable` with a reason. `05` runs its normal
path, so there is no dev-only validation code. The output is marked `dev_sample`
in the manifest and is never exported as a release.

The dev policy declares `review_gate: skipped`. The check rows still run, the
support table is still verified, and `05` still derives and writes the absence
ledger the browser reads; only the review gate that needs the task review and
geometry residual ledgers is skipped. Those ledgers are full-mode inputs a fresh
sample does not have, and a release policy leaves the review gate `required`
([`release-checks.md`](../pipeline/05-validate-and-export-release/release-checks.md#the-check-policy-file)).

`generator/config/release-checks-dev-skeleton.yaml` is the committed
walking-skeleton variant: `validation_mode: skeleton` with no check rows, for a
browsable row set that does not need a support table. Pass it explicitly when a
skeleton export is the point; the default dev policy is the one that runs the
check rows.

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

## Resolved questions

### Q1 — Which `05` checks file completes a fresh dev sample?

*Resolved 2026-12-01: the checks file declares its review-gate policy.* A fresh
`--dev-sample` keeps `generator/config/release-checks-dev.yaml` as its default
and runs every check row it lists. The file declares `review_gate: skipped`, so
`05` still derives and writes the absence ledger but does not hold the task
review or geometry residual gate; those two ledgers are full-mode inputs a
fresh sample does not have. This is a policy statement, not a dev-mode branch in
`05`, so a release policy that omits `review_gate` keeps the review gate
`required` and the export blocked until the ledgers pass.

The browser side of the bootstrap is the run input: a reviewer opens
`--run <run_dir>` against the `04` rendered parts, records the verdicts in the
run's task review ledger, and `05` then exports with review coverage from that
ledger and no prior release in the lineage
([`dataset-browser.md`](dataset-browser.md#inputs)). The earlier dev passes
passed a skeleton policy explicitly; that policy is now committed as
`generator/config/release-checks-dev-skeleton.yaml`, so a skeleton export no
longer depends on a test fixture and is still available when the support table
is the input being skipped.

**What the resolution settled.**

- A dev sample is a review aid and is never exported as a release.
- `05` runs its normal path; the dev checks file marks release-only rows
  `not_applicable` and the remaining rows `reported`.
- The task review and geometry residual ledgers are full-mode inputs; the dev
  policy declares that the review gate does not hold without them.
- A browsable dev sample writes the normal `05` release path, `release/current`
  in the run's release root. A skeleton dev policy writes the same path with
  null support-table and ledger hashes.

### Q2 — Does the per-program task cap scale with the dev target?

*Resolved 2026-12-01: dev uses 5%.* The 2026-12-01 release was built with the
release 1% guard left in place, so 500 × 1% capped a program at 5 tasks; the
sample carried at most 5 tasks per program over 77 programs, which is too
shallow to show a program's range. Dev mode now sets
`release.cad_model_max_share = 0.05`, or 25 tasks at the 500-task target, and
records the share in the `dev_sample` manifest record. A release keeps 1% of
its target (100 tasks at 10,000). The fill scheduler's equal-spread rule is
unchanged: a cell's demand is still divided across its eligible programs, so
the cap is a ceiling, not a sampling target.
