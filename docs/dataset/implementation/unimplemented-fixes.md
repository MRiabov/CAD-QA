# Unimplemented fixes

**Status:** ephemeral ledger, 2026-11-30. A fix listed here is already written
into the docs — a contract was patched or a decision was recorded — but the code
does not implement it. The entry is smaller than a plan work item and is not a
contract, an open question, or a missing contract. The owning document is
authoritative; if its contract changes, the entry changes or is deleted.

## What belongs here

- a doc sentence that states a behaviour the code contradicts;
- a decided wording, guard, or field the code does not produce;
- a doc-only fix that needs no new milestone, dataset revision, or decision.

## What does not

- an absent or contradictory contract:
  [`missing-contracts.md`](missing-contracts.md);
- a decision the owner has not made: [`open-questions.md`](open-questions.md);
- work that needs a milestone, a schema change, or a new pipeline stage: the
  implementation plan.

## Lifecycle

One entry per gap, numbered `UF-N`. An entry names the owning doc, the doc
sentence, the code location, the observed behaviour, the verification that
would close it, and its status. Statuses:

- `open` — the doc is decided and the code is missing;
- `blocked` — an open question or missing contract decides whether the doc
  stands;
- `withdrawn` — the doc changed instead of the code.

Delete an entry when the verification passes; do not keep closed entries as
history. A fix that needs a milestone belongs in the plan, with at most a
one-line pointer here.

## Open

### UF-6 — the release gates treat the P0/P1 split as a release boundary

**Owner docs:**
[release checks](pipeline/05-validate-and-export-release/release-checks.md),
[`03d-select-release-tasks.md`](pipeline/03-task-generation/03d-select-release-tasks.md),
and [`scope-constants.md`](scope-constants.md). **Status:** open; the P1 values
themselves land with `P1-W6`.

The plan records that P0 is the safety-net release and P1 is the primary
submission path. The code still treats the boundary as a release boundary:

- `step_count_range_p0` is an enforced `set_equal` over `{1..5}`, while
  `step_count_range_p1` is only `reported`. A release that carries steps 1–7
  fails the P0 row on 6 and 7.
- `03d` `releaseScopeValues` hardcodes `ScopeP0`, so a release selection drops
  a P1 value whatever scope the run requested.
- `SupportVocabulary` returns the same P0 vocabulary for `p0`, `p1`, and `p2`,
  so a P1 run cannot derive the P1 values even when the policy and plan carry
  them.

The split is not meaningful as a release gate: P0 is the fallback release, P1
is the primary path, and a release that carries the highest supported tier is
the normal outcome. These filters should disappear or become reporting labels.

**Why not a plan item.** Each filter is local and needs a test; the P1 values
land through `P1-W6`.

**Verification.** A P1 plan with steps 1–7 and P1 values selects at the
requested scope, passes `05` without the P0-only scope filter, and
`step_count_range_p0` does not reject the P1 rows. A P0-only plan still
produces the safety-net release.
