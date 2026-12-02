# P1 design gold tasks

**Parent:** [`../README.md`](../README.md) §11.

These are the hand-authored P1 gold tasks. The owner reviewed the set: each
record's `verification` block is its current verdict, and the gold queries pass.
Ten records under `p1/` are verified, and `stacked-vertex-position-step-8` in
the parent directory is the eleventh verified P1 record. They are design
evidence, not constructor
oracles yet; the P1 constructor is `P1-W6` (vocabulary) and `P1-W7` (multi-step
reference), and a record moves to the parent directory when its vocabulary
lands.

A rejected record is not deleted. When the task content changes, the corrected
task gets a new slug and the rejected record stays as review history; the
rejection and the replacement's notes name each other.
`cadquery-workplane-state` was rejected and is superseded by
`cadquery-workplane-frame`; the replacement was itself rejected on 2026-12-02 as
a construction-only shortcut. The accepted form is a face-derived workplane,
whose frame is measured from the built face; the cell is a gap until a
face-derived gold record lands. The three
operation-effect feature records — `feature-largest-removed-volume`,
`feature-cutblind-provenance`, and
`feature-circular-cadquery-profile-provenance` — were rejected on 2026-12-02
and superseded by `feature-clipped-largest-removed-volume`,
`feature-clipped-cutblind-provenance`, and
`feature-clipped-circle-cadquery-profile-provenance`. The replacements answer
with the volume of the feature's removed region and use a clipped or overlapping
cut, so the answer is not a literal product. The policy is in the
[parent README](../README.md#31-verification).

R-5 shortcut resistance is a P1 gate, so a current record must pass it
([`shortcut-resistance.md`](../../../../../../requirements/shortcut-resistance.md)).
Each record states its answer dependency verdict under `shortcut_resistance`:
the operation count, the topology flag, the verdict, and the reason. A
shape-required record is valid only with a `pass` verdict, and test
`test_every_current_p1_record_passes_the_shortcut_floor` enforces the arithmetic
of the floor. `intermediate-state-volume` was rejected on 2026-12-02 as a
shortcut — one box operation, no topology change — and is superseded by
`intermediate-state-volume-after-cut`, which measures the state a clipped cut
produces. `cadquery-selector-result-count` is stale for the same reason. Its
0-clue replacement, `cadquery-selector-result-count-pocketed-box`, was rejected
on 2026-12-02 as unrealistic: `selected = result.faces()` feeds nothing, so a
realistic program prunes the CadQuery selector. The 0-clue CadQuery selector
count cell is a gap. The rejection is the
[target-eligibility rule](../../../../../../requirements/task-structure.md#a-target-survives-program-normalization):
the unused CadQuery selector does not survive program normalization. Its
accepted replacement is
`cadquery-selector-result-chained-count`, whose chained CadQuery selector feeds
the chamfer that builds the final shape; the CadQuery selector is on the
program's dataflow, so the answer depends on the built shape.
`path-segment-length` was rejected because the question did not identify the
path: the program builds a line sweep path and a circular profile, and "the
target path segment" named neither. A CadQuery profile is not a path, even when
CadQuery represents both as a wire (`graph-content.md` §2). It is also a
construction-only shortcut; a path segment is program construction, so its
length is readable from the program text (`DS-REQ-49`). It has no replacement:
the path, path point, and path segment categories are withdrawn
(`DS-REQ-50`).
`cadquery-workplane-frame` was rejected on 2026-12-02 as a construction-only
shortcut: the program states the frame, so origin, x direction, and normal are
read from the program text with zero clues (`DS-REQ-49`). The accepted form is a
face-derived CadQuery workplane: the frame is measured from the built face, and
the face clues identify the face. The matrix records the CadQuery workplane row
as a gap until a face-derived gold record lands. That record still has to pass
R-5: the CadQuery workplane's dependency chain is the chain of the face it is
derived from, so a single-primitive face is still a one-operation task.

The 2026-12-02 audit re-derived every current record against the construction
rules and the built geometry. It found three defects:

- `face-named-set-nearest-step-6` had a redundant reader. With the target range
  above 100 and below 180 the reader's candidate set and the two target clues
  both ended at 162, so removing the adjacency clue did not change the answer,
  and the set clue was necessary only because removing it emptied the chain.
  The record is re-derived: R1 is declared above 90 and narrowed below 181, the
  reader leaves five faces, and the target clues are above 35 and below 95. The
  answer is now 49.5, and removing any clue leaves two or more answers, so no
  clue is redundant or necessary only by emptying the chain.
- `face-named-set-nearest-step-7` stays rejected as review history. The flat
  reference presentation that caused the rejection is fixed by the grouped
  presentation in `prompt-content.md` §4.3 and the viewer. The record has no
  replacement because the named-set form is covered at step 6, and a second
  necessary set clue on this shape would need a reader the shape cannot carry;
  the step-7 tier is covered by `stacked-vertex-position-step-7` instead.
- `stacked-vertex-position-step-9` stays rejected. Its fifth clue, `Y < 0`, was
  implied by the later `Y < CoM Y` comparison, so the chain had eight necessary
  steps. The reviewer's seam report was a scene defect, not a record defect: the
  gold scene now filters seam edges and seam endpoints from the candidate set
  like `03b` does, and `test_vertex_target_and_filtered_face_references` pins
  it. `stacked-vertex-position-step-7` is a new seven-step task with four
  necessary clues and two removed-material references; a nine-step chain is
  still a gap.

The checklist is the
[P1 task vocabulary matrix](../../../../../../requirements/views/p1-task-vocabulary.md).

Review them in the dataset browser. Build the app once, then start the API;
the API serves the built app at its own origin. `--oracles-recursive` loads the
P1 set together with the accepted P0 batch in one review queue:

```bash
(cd tools/manual-verification/dataset-browser && pnpm install && pnpm build)
uv run python tools/manual-verification/dataset_browser.py \
  --oracles docs/dataset/implementation/pipeline/testing/oracles/task-construction \
  --oracles-recursive
```

Without the flag the API reads only the parent directory, so pass the `p1`
directory directly to review the P1 set alone.

Check the gold queries with the gold-query verifier:

```bash
uv run python tools/manual-verification/verify_task_oracles.py \
  --directory docs/dataset/implementation/pipeline/testing/oracles/task-construction/p1
```
