<!-- dont-say: allow-file -->

# Condition-count task reasoning steps, 2026-12-01

**Status:** draft, 2026-12-01. Re-baselines the task reasoning step count from
clue statements to conditions. The current docs still use the clue-count
measure; this plan supersedes it when executed. It is separate from the
multi-step-reference contract in the same branch: the set definition, labels,
independence, and no-traversal rule stand.

**Decision.** A task reasoning step is one condition the solver must establish,
not one clue statement. A target clue contributes one target clue step plus the
steps of every reference it names. A reference contributes one step per
condition: an inline reference one, and a named reference set `c`, because its
declaration condition and each set clue are conditions.

| Shape | Steps |
|---|---|
| 0-clue task with an answer step | 1 |
| one target clue, no reference, plus answer | 2 |
| one target clue with an inline reference, plus answer | 3 |
| target clue reading a two-condition named set, plus answer | 4 |

**What changes.** `task-structure.md` §2.2, §2.5, and §4; `DS-REQ-04`,
`DS-REQ-06`, `DS-REQ-16`, and `DS-REQ-34`; PRD §6 and R-4;
`prompt-content.md` §4.1 and §9; `release-dataset-contract.md`;
`task-step-support.md`; `terminology.md`; `glossary.md`.

**What does not change.** Clue types, reduction forms, answer meanings,
uniqueness, and the multi-step-reference set rules stand. Only the step
accounting changes.

**Implementation.** `03a`'s support derivation and `03b`'s search count
reference steps; `05` reads the same field. The 2026-12-01 support table and dev
step mix are measured under the old measure and do not carry over; re-derive
both. Re-measure the 8–10 tail before deciding whether `P1-W7` is still needed.

**Acceptance.** A test pins each row of the table above, and the re-derived
support table records the step count under the new measure.

## Measurement, 2026-12-02

The table's four rows are pinned by the oracle records and by the
step-accounting test in `03b`: a 0-clue answer-step task is 1 (`box-volume`),
one property clue is 2 (`box-with-hole-top-face-area`), one relation clue with
a filtered reference is 3 (`box-top-bottom-distance`), and the three-clue
predecessor record `box-with-hole-face-area-earlier-clue` is 4 because its
earlier-clue reference adds no condition step. A record with a two-condition
named set is P1 and waits on `P1-W7`.

**Support table.** The coverage fixture set was re-derived under the new
measure. The P0 table (steps 1–5) now supports 21 / 19 / 21 / 16 / 16 cells;
`comparison` is no longer supported at step 1 and `relation` is no longer
supported at step 2, because each such clue now carries a reference condition
step. The expected table at
[`pipeline/testing/support-table.json`](../../../docs/dataset/implementation/pipeline/testing/support-table.json)
was regenerated in the same change.

**8–10 tail.** The same fixture set measured over steps 1–10 supports 21 / 19 /
21 / 16 / 16 / 15 / 11 / 10 / 8 / 0 cells. Steps 8 and 9 are supported by the
existing vocabulary: edge and face targets with area and position meanings,
number and coordinate formats, comparison/property/relation clues, and the
filtered form. Step 10 is entirely `unknown_budget` at the 20,000-expansion
cap. `P1-W7` is therefore no longer the route to 8 and 9; step 10 still waits
on a cap increase or that vocabulary. The detail and the open question are in
[`a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#q1--the-upper-end-of-the-p1-tail-is-still-undecided).

**8–10 tail re-derived, 2026-12-03.** That measurement is the 2026-12-01
six-fixture set. After the fourteen-fixture P1 set and the support-probe scope
fix, the checked-in
[`support-table-p1.json`](../../../docs/dataset/implementation/pipeline/testing/support-table-p1.json)
supports 24 / 23 / 26 / 22 / 23 / 23 / 23 / 21 / 21 / 19 marginal rows at
steps 1–10, so step 10 is no longer `unknown_budget`-only; the rows it leaves
unsupported are search-budget work at the 20,000-expansion cap. The per-step
counts and the current open question are in
[`a-support-derivation.md`](../../../docs/dataset/implementation/pipeline/03-task-generation/03a-allocate-task-quotas/a-support-derivation.md#q1--the-upper-end-of-the-p1-tail-is-still-undecided).

**Dev step mix.** A 500-task dev sample over 100 active C programs (plan
revision 9, three expansion rounds, 130 programs) constructed 362 definitions
and exported 352 release rows in `run0003` (release
`cadqarel:e5d4345f…`). The export step mix is 11 / 31 / 96 / 138 / 76 at steps
1–5 (3.1% / 8.8% / 27.3% / 39.2% / 21.6%); 60.8% of rows sit at steps 4 and 5.
The sample underfilled its 500-task target by 148 rows: `03b` left 146 quota
targets underfilled and `03d` reported 227 outcomes with no repair swaps. `05`
passed and wrote `release.parquet`, so split isolation holds under the new
measure.

An earlier measurement reused `run0002`, which still held `03b` definition parts
from an earlier plan assignment. Selection mixed those stale definitions with
the current ones, put three families in two splits, and `05` blocked the export.
That block was run-directory state, not a step-accounting effect. The numbers
above come from a clean `--new-run --no-cache` run and supersede it.

**P1 mixed dev mix (2026-12-03).** The first P1 dev sample under the
condition-count measure with the fourteen-fixture table
(`runs/manual_verification/p1-mixed-main-2026-12-03/runs/run0001`) used the
tail-mix plan — steps 5–9 at 10% each, steps 1–4 at 5 / 10 / 20 / 15% — with the
control fill budgets. It constructed 286 definitions and exported 283 release
rows. The export step mix is 15 / 37 / 65 / 53 / 32 / 31 / 25 / 16 / 9 at steps
1–9 (5.3% / 13.1% / 23.0% / 18.7% / 11.3% / 11.0% / 8.8% / 5.7% / 3.2%). The
sample underfilled its 500-task target by 217 rows: the plan's 379 decisions are
233 `no_request` and 146 `accepted_miss` (`no_spare_capacity`), and `03d`
selected 283 of 286 definitions with no repair swaps. `05` exported under the
dev check policy with its one enforced check passing.
