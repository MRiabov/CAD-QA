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
