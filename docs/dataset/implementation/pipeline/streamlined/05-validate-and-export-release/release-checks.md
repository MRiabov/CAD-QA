# 05/release checks — coverage and balance arithmetic

> Authoritative: `../../05-validate-and-export-release/release-checks.md`
> Models: `../models/05-validate-and-export-release.md`

## 1 — Share references and check selection

READ:

- `release-checks.yaml` → `validation_mode`, `review_gate`, the ordered check
  list, each check's `id`, `arithmetic`, `scope`, `dimension`, `value`,
  `minimum_value`, bounds, disposition, and `known_misses`
- `balance.yaml` → `dimensions`, `release.splits`, `release.share_tolerance`
- the support-table derivation → `supported_values`
- `ReleaseTable` → observed counts

TRANSFORM:

- validate `release-checks.yaml` before any check runs: known fields, known
  `arithmetic`, known `validation_mode` and `review_gate`, unique `id`, and
  every bound reference resolves in `balance.yaml`; a `target` or `values` entry
  naming an unsupported cell is an error
- the support table is the in-scope derived table from `03a`; its hash and
  schema version must equal the plan's
- `reference_share(scope, dimension, value) = policy_share(value) / sum(policy_share(x) for x in supported_values(scope, dimension))`;
  scope is a task reasoning step count or `release`
- `05` holds no share of its own
- run exactly the checks in the file; a check not in the file is not run, and a
  report row whose check is not in the file is a defect
- coverage rows carry supported, observed, missing, and unexpected values; there
  is no whole-release coverage row for a dimension
- `scope: per_split` emits one row per split with scope `split_<name>`;
  `splits` narrows the set. Per-split coverage unions the step counts in that
  split, and a per-split `share_target` on `task_reasoning_step_count` checks
  the split's step mix; `split` and `extraction_capability` are not per-split
  dimensions
- a row that names one `(dimension, value, scope)` cell, including every balance
  row, carries `supported_cell` and `reason_code` from the support table
- `extraction_capability_coverage` is the exception to "observed comes from the
  release table": its observed side is the declared capability cells with
  `actual_count > 0` in at least one `GraphCompletenessReport`, and both sides
  are drawn from the declared set so `unexpected` is empty
- outcome is `pass | miss | infeasible | not_applicable | deferred`; disposition
  is `enforced | reported | deferred`
- an `enforced` miss blocks the export until the owner accepts it and it is
  recorded in `known_misses`; a `reported` miss never blocks; a `deferred` row
  measures nothing
- an `infeasible` row is recorded and does not block; it is not a known miss
- emit at least one row per listed check; a report that omits a check is a
  rejection
- sort every report row by check name, scope, and value before writing the
  manifest, so the hash does not depend on the parallel schedule

WRITE:

- (none)

## 2 — Bound conversion

TRANSFORM:

- `coverage`: the observed value set equals the supported value set
- `count_floor`: the observed count is at least the bound
- `share_range`: `minimum_count = ceil(minimum_share * denominator)`,
  `maximum_count = floor(maximum_share * denominator)`
- `share_range` selects the measured value: `value` selects one value,
  `minimum_value` selects that value and every larger value, neither emits one
  row per value; at most one is set
- `relative_range`:
  `minimum_count = max(1, ceil(below * reference_share * denominator))`,
  `maximum_count = floor(above * reference_share * denominator)`
- `share_target`: `minimum_count = ceil((target - tolerance) * denominator)`,
  `maximum_count = floor((target + tolerance) * denominator)`
- `set_equal`: the observed value set equals the declared set
- the denominator is the task count, or the clue occurrence count for a
  clue-scoped check
- a lower bound rounds up and an upper bound rounds down, so an accepted count
  is inside the range in shares too

WRITE:

- (none)

## 3 — Report

TRANSFORM:

- one report row per check and scope value:
  `check_id, arithmetic, scope, dimension, value, supported_cell, reason_code,
  supported, observed, missing, unexpected, count, denominator,
  minimum_count, maximum_count, outcome, disposition, detail`; the four value
  lists are sorted and empty when the row is a balance row, and `count` and
  `denominator` are null when the row is a set row
- `known_misses` names the accepted enforced misses, with their reason and the
  counts the report measured; an entry that matches no enforced miss is an
  input error, because an acceptance that names nothing hides a stale decision
- a report that disagrees with `release.parquet` is a defect, not a second
  opinion

WRITE:

- (none)
