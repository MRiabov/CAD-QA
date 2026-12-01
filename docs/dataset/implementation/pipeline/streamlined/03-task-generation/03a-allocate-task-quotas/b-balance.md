# 03a/b balance — policy load and conditional share

> Authoritative:
> `../../../03-task-generation/03a-allocate-task-quotas/b-balance.md` Models:
> `../../models/03-task-generation.md`

## Load — balance policy

READ:

- `generator/config/<scope>/balance.yaml` → `release`,
  `candidate_oversampling`, `task_reasoning_step_share`,
  `max_task_reasoning_step_count`, `fill`, `expansion`, `dimensions`, `version`
- the support-table derivation → `supported_values`

TRANSFORM:

- read every required key at every level; an unknown key is an error, not a
  default
- `task_reasoning_step_share` and `release.splits` each sum to 1 within `1e-9`
- every share is in `(0, 1]`; `min <= max` when both are present; `version` is a
  positive integer
- a missing `min` means no minimum; a missing `max` means no cap; a missing
  `target` means an equal share among supported values
- a `target` or `values` entry naming a value unsupported at the scoped task
  reasoning step count is an error, not a zero
- the plan step set is every positive `task_reasoning_step_share` key at or
  below `max_task_reasoning_step_count` (zero takes the largest key); the
  shares are normalized over that set before allocation; adding 15 or 20 is a
  YAML edit, not a code branch; there is no second mapping
- `candidate_oversampling` is at least 1; `fill` carries the round, batch, and
  per-request budget counts
- `03a` holds no balance number of its own
- `conditional_share(s, d, v) = global_share(v) / sum(global_share(x) for x in supported_values(s, d))`
- the supported set is the in-scope rows of the task reasoning step support
  table; `03a` and `05` use the same table
- when a target does not name a share, use an equal share among the implemented
  values in that quota dimension

WRITE:

- (none)
