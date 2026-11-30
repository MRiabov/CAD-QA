# Balance policy

**Parent:** [`README.md`](README.md).

## Balance policy

Every tunable quota and balance number is data in
`generator/config/balance.yaml`. `03a` reads that file; `03b` reads the fill
budgets; `03d` reads the release selection bounds and `release.repair_swaps`;
`05` validate and export release reads the same file when checking the release.
None of them holds balance numbers of its own.

| Key | Sets |
|---|---|
| `release.tasks_min`, `release.programs_min` | The release size floors. |
| `release.distinct_answer_min` | The distinct-correct-answer floor; read by `05` in P1. |
| `release.splits` | The split shares. |
| `release.share_tolerance` | The absolute share a release may drift from `release.splits` and `task_reasoning_step_share`; read by `05`. |
| `release.built_shape_min_share` | The minimum share of tasks with a built shape. |
| `release.three_or_more_step_min_share` | The floor on the share of tasks that need three or more task reasoning steps; read by `05`. |
| `release.cad_model_max_share` | The per-CAD-model task cap. |
| `release.correct_answer_max_share` | The per-answer task cap; read by `05` in P1. |
| `candidate_oversampling` | The candidate pool factor over `release.tasks_min`. |
| `release.repair_swaps` | The `03d` selection's maximum one-for-one repair swaps. |
| `task_reasoning_step_share` | The task reasoning step mix. It covers the thesis steps and is filtered to the release scope before allocation. |
| `fill.max_rounds`, `fill.batch_size` | The fill scheduler's round and batch counts. |
| `fill.max_total_attempts`, `fill.max_total_expansions` | The run-level construction and cover-search totals. |
| `fill.attempt_budget`, `fill.search_budget`, `fill.exploration_budget` | The per-request defaults. |
| `expansion.rounds`, `expansion.growth_share_per_round` | The `03c` resolve deficits stop rule. |
| `dimensions.<dimension>.min`, `.max` | The release-level plan minimum and maximum for one value. |
| `dimensions.<dimension>.values.<value>` | A per-value override of `min`, `max`, or `target`. |
| `dimensions.<dimension>.target` | A global share; `equal` is an equal share among the supported values. |
| `dimensions.clue_reduction_form.severe` | The P0 severe-imbalance multiples. |

Load rules:

- Every key is required except `min`, `max`, `target`, and `values`. A missing
  `min` means no plan minimum, a missing `max` means no cap, and a missing
  `target` means an equal share among the supported values.
- A `target` or `values` entry that names a value the support table marks
  unsupported at the scoped task reasoning step count is an error, like an
  unknown key. An unsupported value has no quota target and no share.
- An unknown key is an error at every level. A typo must not fall back to a
  default.
- `task_reasoning_step_share` covers every task reasoning step count in the
  thesis release and sums to 1 within `1e-9`. The release scope filters it
  before allocation; a P0 release uses the in-scope 1–5 weights, normalized to
  100%. There is no second P0 mapping (`TG-20`).
- `candidate_oversampling` is at least 1. `release.repair_swaps`,
  `fill.max_rounds`, `fill.batch_size`, `fill.max_total_attempts`, and
  `fill.max_total_expansions` are positive integers. `fill.attempt_budget`,
  `fill.search_budget`, and `fill.exploration_budget` are non-negative integers.
- `release.splits` sums to 1.
- Every share is in `(0, 1]`, and `min <= max` when both are present.
- `version` is a positive integer, bumped when any number changes.

The file carries no priority field. The `# p0` and `# p1` comments are for the
owner and are not data. Coverage and scope come from the support-table
derivation, which takes the requirement marks as input; this file only says how
much of a supported value to plan.

No test compares the file to the requirement defaults. A release may depart from
them deliberately, and the departure is visible in the version and hash that the
manifest records. The defaults are the starting point, not a second copy.

## Conditional share

`conditional_share(task_reasoning_step_count, quota_dimension, dimension_value)`
is the dimension value's global share divided by the sum of the global shares of
values supported at that task reasoning step count. The global quota share is
the quota share target for that dimension value. When the target does not name a
share, use an equal share among implemented values in that quota dimension.

The supported set is the task reasoning step support table's in-scope rows.
`03a` plans only into supported cells, and `05` computes the same denominator
from the same table; neither holds a second feasible set.
