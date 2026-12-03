<!-- dont-say: allow-file -->

# HD2 dead-state memo — measurement, 2026-12-03

**Status:** measured, not adopted, 2026-12-03. This document records the
measurement behind the HD2 decision. It owns no contract. The implementation was
not merged; the work list in
[`high-step-depth.md`](high-step-depth.md) carries the decision.

## What the original 28× measurement was

The scratch experiment is in the OpenCode session
`ses_dc77263c3ffeHQvDIxUrH1HLJS` (2026-12-02, temporary
`zzz_probe_experiment_test.go`, reverted). It added a `dead map[string]struct{}`
to `cover.go::chainSearch.descend` and used a `defer` to mark **every** explored
state dead:

```text
key = (depth, references spent, surviving mask)
if key seen: return false
defer: if not exhausted { dead[key] = {} }
```

The cell was `cylinder-loft-counterbore`, step 9, P0 (`max_construction_facts =
64`), attempt budget 16. The scratch run reported 61,148 expansions without the
memo and 2,197 with it.

## Reproduction on current code

Reconstructed on current `main` with the same fixture, cells, seed 7, step 9,
attempt budget 16, and a 20,000-expansion cap. `definitions` is the number of
accepted definitions; `scratch-full` is the original memo that marks every
explored state dead.

| facts | variant | definitions | expansions | memo hits |
|---:|---|---:|---:|---:|
| 64 | baseline (no memo) | 1 | 58,482 | 0 |
| 64 | conservative | 1 | 58,410 | 154 |
| 64 | aggressive early-cover | 1 | 58,252 | 3,680 |
| 64 | **scratch-full** | **0** | **4,670** | 4,254 |
| 64 | set-keyed (same chosen set) | 1 | 56,163 | 5,233 |
| 1,024 | baseline (no memo) | 1 | 3,482 | 0 |
| 1,024 | conservative | 1 | 3,358 | 88 |
| 1,024 | aggressive early-cover | 1 | 3,358 | 216 |
| 1,024 | scratch-full | 1 | 3,337 | 3,136 |
| 1,024 | set-keyed | 1 | 3,329 | 424 |

Two findings:

1. **The 28× is not a sound win.** At 64 facts the scratch-full memo drops a
   valid definition (1 → 0). It prunes terminal `clue_necessary` failures across
   different prefixes, and the same surviving mask can pass necessity for a
   different chosen set.
2. **The fact-cap change made the original cell cheap.** At 1,024 facts the same
   cell costs 3,482 expansions before the memo; the sound variants save 88–153
   expansions (about 3–4%), not 58,000. The original premise is stale after the
   P1 facts change.

## Step 10 at the current 1,024-fact cap

Same cylinder fixture, 10 attempts, 20,000-expansion cap:

| variant | definitions | expansions | memo hits |
|---|---:|---:|---:|
| baseline | 0 | 106,436 | 0 |
| conservative | 0 | 105,298 | 5,037 |
| aggressive early-cover | 0 | 104,568 | 15,424 |
| scratch-full | 0 | 12,405 | 11,760 |
| set-keyed | 0 | 102,029 | 11,181 |

The sound variants save 1–4%; scratch-full saves 8.6× but still has the same
unsound terminal-state pruning, and this cell has no definition to lose.

## Population measurement: six coverage fixtures, P1 steps 9 and 10

`DeriveSupportTable`-shaped requests, 1,024 facts, 20,000-expansion cap, seed 7.
Expansions are summed over every attempt; definitions are the accepted count.

| step | baseline expansions | conservative expansions | expansion ratio | memo hits |
|---:|---:|---:|---:|---:|
| 9 | 14,564,889 | 14,564,171 | 1.00× | 843,657 |
| 10 | 14,990,658 | 14,913,315 | 1.01× | 960,424 |

Wall time over the derivation was effectively equal (25.07 s vs 23.91 s in one
run; 24.68 s vs 24.35 s with early-cover pruning). The ~1.8M hits are real, but
they prune states that contribute almost no expansions: the work is dominated by
unique states in searches that hit the 20,000 cap.

## Recorded high-step cells

The two expensive step-10 cells in the 2026-12-03 high-step sample:

| cell | witnesses | baseline | conservative | result |
|---|---:|---:|---:|---|
| `0f59…` face/area step 10 | 5 | 94,459 | 94,460 | both cap on 4 witnesses; 1 finds at 14,441 in both |
| `441e…` face/position step 10 | 21 | 160,072 (first 8) | 160,072 | both cap on every witness |

Completed step-9 cells from the 1,024-fact run (`3f7a…`, `64071…`, `330a…`,
`d1ff…`) reproduce the production expansions exactly. The successful witnesses
have zero or near-zero memo hits; the failed witnesses hit the cap in both
modes. The memo does not unlock any of them.

A synthetic duplicate-order fixture (the committed
`TestCoverSearchDeadStateMemoPrunesEquivalentStates`) goes from 48 to 37
expansions (1.3×). That is the shape the memo needs, and it is not the shape of
the measured real cells.

## Conclusion

At the current 1,024-fact P1 cap, the sound HD2 memo saves 0–4% of expansions on
the cells that can use it, saves ~0–1% over the real population, and adds a key
construction, a map entry per explored dead state, and a constructor-version
bump. The 28× figure came from an unsound memo at 64 facts that loses a
definition on the very cell that produced the number. HD2 as specified is not a
worthwhile trade on the current workload; the tail problem needs shape-directed
search (`HD3`) or a budget change, not this memo.
