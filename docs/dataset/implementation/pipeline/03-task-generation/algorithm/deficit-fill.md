# Deficit fill — shared rank and driver

**Parent:** [`../README.md`](../README.md).

**Purpose:** one ranking and driver for the two consumers that fill a target
ledger: `03b` construct task definitions at the candidate level, and `03d`
select release tasks at the release level. The ledger is the demand; the
consumer supplies the actions and their credit.

The shared core is the answer to "what should we do next?" It does not own
construction, graph decoding, release caps, or prompt identity.

## Ledger and levels

A target row is `(split, task_reasoning_step_count, quota_dimension,
dimension_value)` with `minimum`, `target`, `maximum`, and
`remaining = target - accepted`. The candidate level uses
`candidate_target_count` and `candidate_maximum`; the release level uses
`release_target_count` and `release_maximum` (`TG-22`, `TG-19`).

An **action** is one construction request or one selectable `TaskDefinition`.
Its **credit** is:

- the rows it fills;
- the hard rows it would push above their maximum;
- the soft rows it would push above their maximum.

The consumer supplies the credit because the information differs:

- `03b` knows the named rows (split, task reasoning step count, target
  category, answer meaning, answer format). Clue type and clue reduction form
  are chosen by construction, so they are neither credited nor limited before
  the request; the request carries a `preferred_clue_types` hint.
- `03d` reads an already constructed definition, so every row is exact,
  including clue type and clue reduction form.

A **hard row** is an admission rule: the action is not taken when it would push
that row above its maximum. A **soft row** contributes an overfill penalty and
is repaired after the pass; it never vetoes an action by itself.

## Rank

The rank is lexicographic, not a weighted sum:

1. tier — the lowest-numbered `priority` among the rows the action fills:
   `coverage` 0, `balance` 1, `volume` 2;
2. score, descending;
3. the consumer's tie-breaks;
4. the stable hash, ascending.

For one action and the consumer's target function:

```text
normalized_deficit = remaining / max(1, target)
share_penalty = (credited_from_program + reserved_from_program)
              / max(1, average_credited_per_program)
soft_penalty = sum over soft rows with a maximum the action would overfill
               (count + 1 - maximum) / max(1, maximum)
score = normalized_deficit / (1 + share_penalty) - soft_penalty
```

When an action fills several rows at its tier, `normalized_deficit` is the
largest `remaining / target` among them. `credited_from_program` is the count
the consumer's supply has already accepted or selected for that program;
`reserved_from_program` is the count the current batch has reserved for it.
`average_credited_per_program` is the supply's total credited count divided by
`max(1, programs in the supply)`. The penalty is a score weight, never a cap;
a soft row with no maximum adds nothing.

For `03b` the tie-breaks are `probe_success_rate` descending,
`expected_attempts` ascending, and `sha256(plan_seed || program_sha256 ||
quota_dimension || dimension_value || step)` ascending. `03d` has no probe or
attempt cost; its tie-break is `sha256(release_seed || task_id)` ascending.

## Driver

Each consumer runs the same loop over its action set:

```text
while the pass target is not met and its budget remains:
    actions = consumer.supply(pass, ledger)
    action = best(actions)                 # rank above
    if no action, or the action exceeds a hard row:
        break
    consumer.apply(action)                 # construct+reserve, or select
    update the ledger, the counts, and the program's source count
```

`03b` builds a bounded batch, constructs it grouped by `02c` part, and
re-scores after the batch. `03d` selects a definition one at a time, or a
bounded batch, and re-scores the affected rows. Both keep the batch and the
round count as counts, not wall-clock.

`03d` applies its hard rows in the balance and volume passes. The coverage
pass runs first and never drops a supported value to make a hard row hold
(`TG-19`); a cap that coverage makes impossible is an evaluated outcome.

The loop terminates because each apply reduces at least one remaining count,
increases a selected count, or spends a budget, and the ledger is finite. It
reaches a **local optimum**: no action fills an underfilled row without
exceeding a hard row. A local optimum is not a global feasibility proof; the
consumer records the remaining deficit and its outcome.

`03d` runs one extra local step after its passes: a bounded one-for-one swap of
a selected and an unselected definition, accepted only when it lowers the soft
row violation without making any row fall below its minimum, while preserving
hard rows and split counts. The swap loop also terminates because it accepts
only a strict improvement.

## Consumers

| | `03b` construct task definitions | `03d` select release tasks |
|---|---|---|
| Level | candidate | release |
| Supply | construction requests from the graphs | accepted candidate definitions |
| Credit | named rows; clue rows unknown | every row, exact |
| Hard rows | named rows at `candidate_maximum` | named rows at `release_maximum` in the balance and volume passes |
| Soft rows | none before construction | clue type and clue reduction form |
| Per-program count | accepted plus in-batch reserved | selected |
| Tie-breaks | probe rate, expected attempts, hash | hash |
| Apply | reserve and construct a batch | select a definition |
| Stop | candidate target, run totals, max rounds, no action | release task target, no action |
| Outcome | stop detail and target row | selection outcome |
| Extra step | none | bounded swap repair |

`03b` fills the candidate target at `release target ×
candidate_oversampling`. `03d` fills the release target from the realized
candidate pool. They use the same rank but not the same actions, credit, or
constraints; they do not converge to the same set. The candidate fill decides
what exists; the release selection decides what ships.

## Not here

Construction, graph decoding, attempt and search budgets, program fairness,
meaning allocation, and part residency are `03b`. Release caps, prompt
identity, the release-check evaluator, and the selection outcomes are `03d`.
This document owns only the rank and the driver.
