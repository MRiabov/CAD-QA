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

### UF-1 — a 0-clue question does not name the target by a condition

**Owner docs:**
[`task-structure.md`](../requirements/task-structure.md#21-task-target) §2.1 and
[`reference-forms.md`](../requirements/views/reference-forms.md#the-task-target)
§The task target.
**Status:** blocked by `task-structure.md` Q9.

The doc says a target carries a condition; a category with one member is not a
reference, and a task with no clue carries the condition in the question. The
reference-forms example is `the circular CadQuery profile`, not `the target
CadQuery profile`.

The code does not implement it. `04` fills the `target_label` placeholder from
`target_category` in `render_question.go::questionValues`, and every question
template in `generator/config/prompts.yaml` renders the shell
`the target {{target_label}}`. There is no 0-clue condition path.

The 2026-11-30 release (`run0002`) has 1,052 0-clue rows that are not CadQuery
profile tasks, and every one uses the shell:

| Target | Answer | Rows | Rendered phrase |
|---|---|---:|---|
| Solid state | Count | 1,028 | `the target solid state` |
| Region | Position | 22 | `the target region` |
| Face | Area | 1 | `the target face` |
| Edge | Position | 1 | `the target edge` |

The 140 0-clue CadQuery profile/area rows in the same release are removed by
the 2026-11-30 rejection on the next run.

The 22 region rows say `the target region` because `run0002` predates
`DS-REQ-47`. That decision fixes the wording to `the target added material`, so
the surviving gap for them is this entry's missing condition; their
construction-only answer is the P1 floor
([`docs/experiments/2026-11-30-zero-clue-task-audit.md`](../../experiments/2026-11-30-zero-clue-task-audit.md)).

**Why not a plan item.** A renderer and template change; no new stage, schema,
or dataset revision.

**Verification.** A rendered 0-clue task whose category has one candidate names
that candidate's condition (for example `the torus face`), and a rendered
0-clue task whose category has several candidates is rejected or names a
condition that selects one.

**Blocked by.** Q9 asks whether the condition rule stays. If it is withdrawn,
withdraw this entry and record the shell as the contract.

### UF-2 — the final solid state is named "the target solid state"

**Owner doc:**
[`task-structure.md`](../requirements/task-structure.md#21-task-target) §2.1.
**Status:** blocked by `task-structure.md` Q9.

The doc says the question says `the final solid state`, and the
`the target solid state` shell is allowed only for that state. The code renders
`the target solid state` for all 1,028 0-clue count rows in `run0002`. Each of
those programs has 2–76 solid-state nodes, so `target` does not tell the reader
which state the count is on.

**Why not a plan item.** A template variant or a special case in `04`.

**Verification.** A 0-clue solid-state count task renders `the final solid
state`.

**Blocked by.** Q9 decides whether any qualification stays. The final-state
wording can ship independently if Q9 keeps it.

### UF-3 — the target-category cap is applied per step row

**Owner docs:**
[coverage bounds and plan caps](pipeline/03-task-generation/03a-allocate-task-quotas/c-quota-allocation.md#coverage-bounds-and-plan-caps);
requirement `R-12`. **Status:** open.

The doc says each release bound is per split and the global bound is the sum
over splits. `dimensionBounds` receives the split task target for
`target_category` but is called once per `(split, step)` row, so each of the six
step rows gets the full 25% cap and the split can reach 150% of it.
`clampToBounds` then clamps each row alone, so no row looks in conflict. The
2026-12-02 dev sample planned edge at 144 of 502 (28.8%) and face at 125
(25.0%), and the release delivered 109 of 337 (32.3%) edge and 107 (31.8%)
face against a 25% cap.

**Why not a plan item.** A bounds call site and its test; the policy number
stays in `balance.yaml`.

**Verification.** A planner test that the sum over the step rows of one split
stays inside `floor(dimensions.target_category.max * split target)`.

### UF-4 — the R-12 release balance rows are deferred for P1

**Owner docs:**
[release checks](pipeline/05-validate-and-export-release/release-checks.md);
requirement `R-12`. **Status:** blocked by UF-3.

`target_category_share_cap`, `clue_type_share_cap`, and
`answer_meaning_share_range` are `deferred` in
`generator/config/release-checks.yaml`, so `05` emits no row for them. `R-12` is
P1 and requires no target category above 25% of the release, no clue type above
25%, and every answer meaning inside 1–10%. The 2026-12-01 dev release was 53%
edge, 50% comparison, and 31% identity; the 2026-12-02 sample is 32.3% edge,
31.8% face, and 33.8% position. Both would pass without a row saying so.

Enforcing the rows now would fail every P1 release: the category row is
arithmetic over six step rows, and the 5–6 rows no longer force edge alone, but
the per-row cap still lets one split reach six times its bound. The 2026-12-02
dev release is 32.3% edge, 31.8% face, and 33.8% position, so all three rows
would fail today if they were enforced. It cannot be judged until UF-3 closes.

**Verification.** The three rows are `enforced` and a P1 release either passes
them or blocks.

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

### UF-7 — the dataset browser reads a release, but the review gate runs first

**Owner docs:**
[dataset browser inputs](devtools/dataset-browser.md#inputs) and the
[review gate](pipeline/05-validate-and-export-release.md#review-gate), with
`dev-sample` Q1 in [`open-questions.md`](open-questions.md). **Status:** open.

The browser was specified on 2026-11-27 as a view over the release: a sample is
"a view over the release, not a second tool", and `--release` resolves a release
directory, the `current` symlink, or `release.parquet`. On 2026-11-30 `05`
began gating the full export on the review ledger. The two decisions invert the
order: `evaluateFullReviewGate` runs before `05` writes `release.parquet`, so a
fresh full-mode run has no table to review and no ledger for the review gate.

The evidence is in the 2026-12-02 dev sample: `05` stops at "read task review
ledger ... no such file or directory", and
`task-balancing-dev/run0001` shows the same outcome (its `05` directory holds
only `absence-ledger.parquet` and no `stage.json`). The ledger carry step
bridges runs that already have verdicts; the first full-mode release of a
lineage has nothing to carry. `05` already works around the inversion for the
absence ledger, which it writes before the review gate "so a blocked export
still leaves it for the dataset browser"; the task review ledger cannot be
handled
that way because it is human verdicts, not a derivation.

**Fix.** The browser accepts a run directory and reads the rendered table from
`04-render-prompt-and-choices` parts — the same rows `05` reads through
`ReleaseTableParts` — while still accepting an exported release for post-hoc
sampling. Writing a draft `release.parquet` before the review gate is the
alternative, and it is rejected: it conflicts with the atomic release write and
would leave a shippable-looking file behind a failed review.

**Verification.** A fresh `--dev-sample` run reaches `05` and exports with
review coverage from a ledger the browser wrote against the run's candidate
table, with no prior release in the run's lineage.
