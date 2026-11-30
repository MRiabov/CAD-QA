# Check release findings

**Status:** available, 2026-11-29. It recomputes the numbers in a review record
from one release table, so a finding can be checked without trusting the
reviewer's arithmetic.

`tools/manual-verification/check_release_findings.py` reads one
`release.parquet` and, for the findings whose claim is about geometry,
re-executes one CadQuery program from that row's prompt. It is read-only and
writes nothing. It is a manual-verification devtool; the generator never
imports it.

It is not the review frontend. The [dataset browser](dataset-browser.md) is how
a person reads a row and records a verdict; this tool is how a person checks a
*census claim* about the release, such as "640 rows grade with a tolerance above
1% of the answer".

## Invocation

```bash
# the table-level findings, one block per finding
uv run python tools/manual-verification/check_release_findings.py census \
  --release runs/manual_verification/w5-plan-full-pool/runs/run0007/release/current

# the region measurement behind one task
uv run python tools/manual-verification/check_release_findings.py region \
  --release <dir> --task <task_id> --graph <run>/02c-build-cad-graph/parts

# the direction predicate's margin for one task
uv run python tools/manual-verification/check_release_findings.py facing \
  --release <dir> --task <task_id> --axis=-y

# what one program actually builds
uv run python tools/manual-verification/check_release_findings.py program \
  --release <dir> --task <task_id>
```

`--release` takes a release directory or the `release.parquet` path. `--graph`
takes one `02c` part directory or a parts directory containing
`*/nodes.parquet`. `--axis` must be written `--axis=-y`, because a bare `-y` is
read as an option.

## What each subcommand answers

| Subcommand | Question | Reads |
|---|---|---|
| `census` | Do the release-wide claims hold on this table? | release table |
| `region` | Is a region answer the body the operation creates, the material a cut removes, or neither? | release table and the graph |
| `facing` | How far is each face's outward normal from the named axis, and how many pass the exact test and a 1° margin? | release table |
| `program` | What volume, centroid, bounding box, and entity counts does the program build? | release table |

`census` reports `open` or `clear` per finding and prints up to two task IDs
that show it. It covers the table-level findings of
[`plans/nov/29/first-dataset-bugs-review.md`](../../../../plans/nov/29/first-dataset-bugs-review.md):
option length and repeated noun phrases, the correct-choice position
distribution, grading tolerance against the stated precision, scientific
notation in prose, the indefinite article, zero and zero-extent answers,
provenance clues, answer-equivalent set size, the release mix, and count clues
(`B13`).

A `clear` on `census` is not a review verdict. It says the number a finding
named has changed; whether the underlying behaviour is fixed is a question for
the code and for the row-level review.

## What it does not prove

`census` checks the columns the release carries. It cannot check a target
binding, a clue predicate, or whether an option distinguishes its entity: those
need the definitions and the graph, and the browser is where a person reads
them. The three geometry subcommands answer one question about one task; they
do not sweep the release.

The tool's own arithmetic is pinned by
[`tests/manual_verification/test_check_release_findings.py`](../../../../tests/manual_verification/test_check_release_findings.py)
for the tolerance rule, the notation rule, the label distribution, the repeat
rule, and the count-clue rule.
