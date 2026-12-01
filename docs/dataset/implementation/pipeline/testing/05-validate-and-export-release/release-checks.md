# 05/release checks — test contract

**Parent:** [`README.md`](../05-validate-and-export-release.md).

**Contract under test:**
[`../../05-validate-and-export-release/release-checks.md`](../../05-validate-and-export-release/release-checks.md),
with the policy in `generator/config/release-checks.yaml` and
`generator/config/<scope>/balance.yaml`.

## Tests

`test_05_check_outcomes` — the three fixture checks produce `pass`, `miss` with
disposition `reported`, and `not_applicable`, and the export proceeds. An
enforced miss blocks it, and the manifest is not written. The test reads the
outcome and disposition from the manifest, not from a log.

`test_05_extraction_capability_coverage` — a declared capability cell with
`actual_count == 0` in every accepted `GraphCompletenessReport` is an enforced
miss that blocks the export and names the cell. The same release with a report
that realizes the cell passes. A realized P1 cell is not an `unexpected` value,
because both sides of the set comparison come from
[`extraction/validation.md`](../../extraction/validation.md#the-must-extract-capability-set).
A declared derived-predicate cell is covered only by a
`DerivedPredicateCompleteness` row with `present = true` and
`disposition = complete`; a row with a missing primitive is `extractor_gap` and
does not cover, and a rule that cannot name its primitives is `contract_gap` and
does not cover. The test asserts the evaluator's declared set is the typed
`MustExtractCapability` slice, not a parse of the doc, and that a removed cell
is a contract change rather than a silent pass.

`test_05_known_miss` — an enforced miss listed in the `--known-misses`
document proceeds, and the manifest carries the accepted reason and the report's
measured counts and bounds. The same release without the entry blocks and names
the check. An entry that matches no enforced miss, or matches a
`reported`/`deferred` row, stops the export, because an acceptance that names
nothing is a stale decision; an entry without a reason or owner is a usage
error.

`test_05_per_split_scope` — `scope: per_split` emits one row per requested
split with scope `split_<name>`. Per-split coverage unions the step counts in
the split, so a split that omits a value blocks. A per-split `share_target` on
`task_reasoning_step_count` blocks a split that omits a step count. A per-split
`count_floor` counts distinct values in the split. `splits` narrows the rows,
and `split` or `extraction_capability` under `per_split` fails policy
validation.

`test_05_unknown_check_field` — an unknown field, an unknown `arithmetic`, an
unknown `validation_mode`, an unknown `review_gate`, a duplicate `id`, or a
bound reference that does not resolve in `balance.yaml` stops the export before
any check runs, and no check report row is written. A `skeleton` policy with no
checks loads; a `full` policy with no checks does not.

`test_05_bound_conversion` — each arithmetic converts its bound to an integer
count with the documented rounding: `share_range` rounds the lower bound up and
the upper bound down, `relative_range` uses
`max(1, ceil(below * reference_share * denominator))`, and `share_target` uses
the target plus or minus the tolerance. The test recomputes the counts itself.

`test_05_check_selector` — a `share_range` check with `value: true` measures the
share of the true value, and one with `minimum_value: 3` measures the cumulative
share at or above 3; neither emits one row per value. A check that sets both, or
sets either on another arithmetic, fails policy validation.

`test_05_coverage_rows` — a coverage row carries supported, observed, missing,
and unexpected values, and there is no whole-release coverage row for a
dimension.

`test_05_report_is_sorted` — the report rows are sorted by check name, scope,
and value, and the supported, observed, missing, and unexpected lists inside a
row are sorted too, so two runs with different parallel schedules produce
identical manifest bytes and the report does not depend on map iteration order.

`test_05_no_share_of_its_own` — changing a share in `balance.yaml` changes the
check outcome and the manifest policy hash; `05` has no hardcoded share.

**TDD pin:** pins the check-outcome vocabulary, known misses, policy validation,
bound conversion, and report ordering before `05` exists.

## What this does not prove

- That the release table is well formed. That is
  [`README.md`](../05-validate-and-export-release.md).
- That the plan is feasible. That is
  [`../03-task-generation/03a-allocate-task-quotas/README.md`](../03-task-generation/03a-allocate-task-quotas/README.md).
