# Balance policy

**Parent:** [`README.md`](README.md).

## Balance policy

Every tunable quota and balance number is data in
`generator/config/<scope>/balance.yaml` (P0 at
`generator/config/p0/balance.yaml`, P1 at `generator/config/p1/balance.yaml`).
`03a` reads that file; `03b` reads the fill budgets; `03d` reads the release
selection bounds and `release.repair_swaps`; `05` validate and export release
reads the same file when checking the release. None of them holds balance
numbers of its own.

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
| `task_reasoning_step_share` | The task reasoning step mix. The positive keys at or below `max_task_reasoning_step_count` are the plan's step set; adding a key is the tier edit. |
| `max_task_reasoning_step_count` | The highest planned step. Zero takes the largest positive share key; a positive value caps the set. |
| `fill.max_rounds`, `fill.batch_size` | The fill scheduler's round and batch counts. |
| `fill.max_total_attempts`, `fill.max_total_expansions` | The run-level construction and cover-search totals. |
| `fill.attempt_budget`, `fill.search_budget`, `fill.exploration_budget` | The per-request defaults. |
| `fill.cell_attempt_share` | The per-program cell ceiling as a share of `fill.program_attempt_ceiling`; default 0.5. |
| `fill.exploration_budget` | The probe steps a program may add above its measured maximum. A release that targets a step range above a program's measured maximum sets it at least to the gap the program must close. |
| `fill.program_attempt_ceiling` | The per-program witness ceiling for one plan revision. Zero is unlimited. |
| `expansion.rounds`, `expansion.growth_share_per_round` | The `03c` resolve deficits stop rule. |
| `dimensions.<dimension>.min`, `.max` | The release-level plan minimum and maximum for one value. |
| `dimensions.<dimension>.values.<value>` | A per-value override of `min`, `max`, or `target`. |
| `dimensions.<dimension>.target` | A global share; `equal` is an equal share among the supported values. |
| `dimensions.operation.values.<value>.target` | The operation weight, normalized over the operations supported at each step; a missing weight is 1. The row counts clue-operation occurrences, not tasks, and has no absolute cap. |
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
  thesis release and sums to 1 within `1e-9`. The plan's declared step set
  filters it before allocation; a 1–5 plan uses the declared 1–5 weights,
  normalized to 100%, and a plan that carries the 6–10 tail normalizes the
  full mapping. There is no second mapping (`TG-20`).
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

## Open questions

### Q1 — Should the balance policy carry a clue-measurement dimension?

**Question.** The policy caps target category, answer meaning, answer format,
clue type, and clue reduction form. It has no dimension over the measurement a
clue states, so `centroid X`, `centroid Y`, and `centroid Z` are one clue type
(`comparison` or `property`) and their joint share is invisible. In the
2026-12-01 P1 dev release, 149 of 189 tasks (79%) carry a centroid-coordinate
clue, 315 of 518 clue lines (60.8%) state one, while every policy row holds or
is deferred.

**Measured 2026-12-03 (step-9 tier).** The step-9-only run at 1,024 facts holds
492 clues over 83 tasks: property 317, relation 152, comparison 20, and
aggregation 3, with 148 `filtered` and 48 `named_reference_set` reductions.
Measurement mentions are `angle` 282, the three centroid axes 168, `area` 87,
and `length` 1; `adjacent_to` is the only relation type. The tail adds named-set
reductions but not new measurement axes, so the skew is the same one this
question names. Target-category concentration (`face` at 9 and 10) is a coverage
fact, not a balance target; the clue mix is the balance question.

**What is settled.**

- `R-12` caps clue type at 25% and answer meaning at 1–10% over the release.
- The same-axis supersession in
  [`a-support-derivation.md`](a-support-derivation.md#open-questions) makes
  positional facts the cheapest clue, so a coordinate-heavy mix is the natural
  outcome of the current fact vocabulary.

**Why it is open.** A measurement dimension would make the skew visible and
cappable, but a cap alone cannot create the missing independent axes: the
constructor would either drop tasks or state the same axis twice, and the second
clue would fail necessity. The vocabulary fix is the deferred multi-step
reference work (`D1` in
[`task-balancing-work-list.md`](../../../../../../plans/nov/30/task-balancing-work-list.md)),
not a balance row. Whether P1 ships the skew as an accepted shortfall, caps it
anyway, or waits for `D1` is the owner's call.

**What a resolution must settle.** Whether `balance.yaml` gains a `measurement`
dimension and a matching `05` row, what its bound is, and whether the P1 dev
release records the centroid share as an accepted shortfall until `D1` lands.

**To close it.** Decide in this doc and the release-check table, add the row and
its test, then delete this entry.

### Q2 — Is the answer-meaning cap feasible with the P1 vocabulary?

**Question.** `dimensions.answer_meaning.max` is 0.10 of the split task
target. At steps 2–9 the support table admits eight meanings, and those steps
carry 95% of the split. Eight meanings at 10% can carry at most 80% of it, so
the plan cannot both fill every step and keep every meaning under the cap; the
joint allocation records `cap_conflict` on the meanings that cross it
(`TG-40`). A full P1 release also fails `answer_meaning_share_range`.

**What is settled.** The cap is a split-wide bound
([`c-quota-allocation.md`](c-quota-allocation.md#coverage-bounds-and-plan-caps)),
and the plan keeps the step total. The pre-joint allocation hid the conflict by
dumping the residue onto `extent` and `membership`, which is the defect `TG-40`
removes.

**Why it is open.** The cap value, the step mix, and the supported meaning set
are policy. A 0.125 cap would cover eight equal meanings; narrowing steps 2–9
to fewer meanings would do the same; accepting the conflict as a shortfall is
the third option. The owner decides.

**What a resolution must settle.** Whether `answer_meaning.max` rises (and to
what), whether the step/meaning support is narrowed, or whether the P1 release
records the conflict as an accepted shortfall, and what `05`'s
`answer_meaning_share_range` disposition is for that choice.

**To close it.** Change `balance.yaml` and the release-check disposition, add
the test, then delete this entry.
