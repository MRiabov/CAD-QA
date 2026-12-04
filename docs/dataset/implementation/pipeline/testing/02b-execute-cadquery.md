# 02b execute CadQuery — adversarial integration test (TDD)

**Parent:** [`00-testing-strategy.md`](00-testing-strategy.md).

**Contract under test:**
[`../02b-execute-cadquery.md`](../02b-execute-cadquery.md).

## Happy-path integration test (test-first, adversarial)

`test_02b_execution_happy_path_adversarial` — runs the box-with-hole fixture
program in a real child process and asserts the runtime result read back through
the reader `02c` build CAD graph uses.

**Given** the normalized box-with-hole program and its
`CadQueryAstExtractionResult`.

**When** `02b` runs it with the pinned CadQuery and OCP versions.

**Then** assert the persisted `CadQueryRuntimeExtractionResult`:

- one `shape_snapshots` row per solid-producing assignment, each with `volume`,
  `bbox_min`, `bbox_max`, `centroid`, and the face, edge, and vertex counts. The
  final state has 15 edges, not 14: the cylindrical face carries a periodic seam
  edge, and the seam is a real edge, not a duplicate of a circular edge.
- `entity_table_ref` resolves to one row per face, edge, and vertex, each with a
  stable `entity_id` that is a hash of `state_id`, entity category, and the
  canonical geometric fingerprint.
- `selector_results` has one row per evaluated selector, and its
  `selected_entity_ids` and `count` agree with the entity table.
- `effect_deltas` has one row per operation, with the before and after state ids
  and the measured volume, bounding-box, and topology deltas.
- `regions` has one row per non-zero measured material change, with a positive
  volume, a surface area, a bounding box, and a centroid measured from the
  region solid; the box adds one and the cut removes one. A fillet or chamfer
  that removes material has a `removed` row even though its AST feature kind is
  `modify`, a concave fillet that adds material has an `added` row, and a
  transform or `clean` that changes no material has no row.
  `profile_areas` has one row per closed CadQuery profile, and its area equals
  the kernel area of the face built from the sketch's whole pending wire set.
- `final_state_id` names the last solid-producing state.

`test_02b_modify_region_signs` — a box chamfered on a convex edge emits a
`removed` region whose volume is the measured change, a fillet on a concave
edge emits an `added` region, a volume-preserving rotate emits no region, and a
zero-change operation emits no row. The sign is the measured change's sign; the
AST feature kind is `modify` in the first three cases.

`test_02b_point_probes_are_reproducible` — for every `point_probes` row,
recompute `is_inside(state, point)` and compare the classification, and
recompute `distance_to_face_surface` within kernel noise. Both probes of each
bindable state are next to the tessellated surface, at most `sqrt(3) × 1` mm
plus one grid step from the nearest face, and may lie outside the bounding box.
Probe 0 is `inside` and probe 1 is `outside`; when only one survives it keeps
its own label. The state centroid is not a probe, so the test does not compare
probe 0 with it. Running the same program twice produces the same two points,
because
the draw is seeded from `program_sha256`, `state_id`, and `probe_index`. A state
outside the implementation scope carries no probe row even though it has a Shape
snapshot (`EX-26`).

A probe within the clear-case margin is absent. The test feeds the probe filter
constructed rows below, at, and above `100 × 1e-6 × d`, `d` the bounding-box
diagonal, and asserts only the rows above survive. It does not need a degenerate
program: a well-formed solid keeps its probes next to a face, so no realistic
program reaches zero probes.

`test_02b_failure_tombstones` — a program that raises, one that exceeds the 60
second wall clock, and one that exceeds 2 GiB each produce a failure tombstone
naming the failure, with no partial success result. A re-run produces the same
tombstone.

`test_02b_timing_table` — the run writes one row per program in
`timings.parquet`, sorted by `program_sha256`, with `execution_wall_ms` separate
from `worker_ready_ms` and `import_ms`, CPU and peak RSS present when the
platform reports them, a cache hit with null timings, and a failure with the
time it took to fail. The table is not part of the runtime result hash: changing
a timing byte does not change `runtime_extraction_result_sha256` or the unit
identity.

`test_02b_pair_distances` — on the box-with-hole fixture, the `pair_distances`
set equals the emission rule for the measured residue recomputed from the entity
table: a pair with a face or a curved edge, so a vertex or straight-edge pair is
not expected. The classes are the face surface kind and bounding-box extreme
plane classes, every face and edge as candidates, no class over
`max_anchor_class_size`, no self-pair, and each unordered pair once even when
two classes draw it. Every value equals a kernel distance oracle within kernel
noise, and a pair that shares an edge has `distance = 0.0`, not an absent row. A
class rendered wider than `max_anchor_class_size` contributes no row and does
not fail the program. A state outside the implementation scope carries no pair
rows even though it has faces and edges, and a run with a different scope is a
cache miss only for a program whose capture plan changed: P0 probes the final
state only, so a single-state program reuses its capture across P0 and P1, while
a multi-state program re-executes.

`TestRuntimeUnitIdentityNamesOnlyTheRuntimeInputs`,
`TestRuntimeScopeDigestNamesOnlyTheFiveConstants`, and
`TestCapturePlanChangesOnlyWhereTheScopedStatesChange` — a whole-file
`scope_constants` change, a `max_state_entities` bump, a construction-constant
bump, or a P0 → P1 change that leaves the capture plan unchanged leaves the 02b
unit identity unchanged; a change to `max_anchor_class_size`, any of the four
probe constants, or the capture plan changes it. The runtime digest names
exactly those five constants, and the capture plan's probed-state count moves
only where the scope makes another state bindable.

`TestRuntimeDevKeyNamesOnlyTheStructuralInputs`,
`TestDevCacheBootstrapPromotesExactAndLegacy`, and
`TestDevCacheReplaceSupersedesAnOlderResult` — the dev key is unchanged by an
extractor version, a scope-constants value, an execution limit, the execution
environment, or the implementation scope, and changes with the program, the AST
result, the runtime schema, or canonicalization. A dev miss promotes an existing
exact entry and a legacy `O3b` entry into the dev namespace without
recomputation; a missing legacy entry is a miss, not an error. A selected
recompute replaces the old dev entry. `--exact` never reads a dev entry.

`TestLoadInvalidationsReadsAKnownRule`,
`TestLoadInvalidationsRejectsMalformedRules`,
`TestInvalidationRuleMatchesAtomAndCriteria`,
`TestDevRecomputeDecisionReadsTheProvenanceAndStates`, and
`TestDevRecomputeDecisionReportsUndeclaredChange` — a rule loads and validates,
a malformed rule is an input error, the atom's old and new values must match,
and the AST, capture-family, state-count, status, and any-state criteria select
the unit. A matching rule demands a recompute; no match reuses, and an atom
transition no rule names is reported as undeclared.

`TestDevReusePlanSelectsTheDeclaredTwoHundredOfAThousand`,
`TestDevReusePlanWritesTheReportAndCountsAMiss`,
`TestDevReusePlanReusesACommittedRunPart`,
`TestRuntimeDevProvenanceRecordsTheSelection`, and
`TestDryRunStagesEndAtThePlanStage` — a rule that affects 200 of 1,000 entries
plans 200 recomputes and 800 reuses, and reports all 1,000 as undeclared when
no rule and no rule transition names the change; a rule with an inert `from`
declares nothing and selects nothing; a committed run part is a reuse; the
provenance records the selection a later rule reads; and a dry run ends at
`02b` whatever `--to` asks for.

`test_02b_cadquery_profile_area_is_the_enclosed_area` — four programs draw the
same sketch in different ways and each yields one `profile_areas` row at the
closing call: `circle(2)` then `circle(1)` on one CadQuery workplane is a ring
of `9.42`; `rect(5,5)` then a disjoint `circle(1)` is `28.14`; two overlapping
`rect` calls are `46`; and a single `circle(2)` is `12.57`. The area is the face
built from the whole pending wire set, not the sum of the calls' faces and not
the volume the consumer adds or removes: the overlapping rectangles extrude
`46`, while a `cutBlind` removes `50`. A sketch no operation consumes still has
one CadQuery profile and its area row. The two-call program through `_execute`
writes one row (`test_profile_area_has_one_row_per_sketch_run`). A CadQuery
workplane call with `offset=` between two sections keeps both wires in one
CadQuery context; the area is the wire set on the closing call's plane, so the
closing section measures `3421.19` and the non-planar set is not measured
(`test_offset_workplane_ignores_the_receiver_pending_wire`).

**TDD pin:** pins the emitted pair set, the class composition, the dedupe across
classes, and the zero-on-touch rule before `02b` emits the table.

**TDD pin:** pins the seam edge, the probe count and label rule, the margin
filter, and the three failure tombstones before `02b` exists.

## Failure-mode tests

- `test_02b_rejects_unaccepted_ast` — a statement outside the accepted `02a`
  subset is not executed, and the failure names the statement.
- `test_02b_entity_id_collision` — two entities in one state with the same
  fingerprint reject the program as ambiguous topology with disposition
  `extractor_gap`, and no result is written.
- `test_02b_no_partial_state` — a crash in the middle of the program leaves no
  `shape_snapshots` row for the incomplete state.
- `test_02b_degenerate_profile_is_geometry_capture` — a closed self-touching
  profile, `polyline([[-2,0],[-1,1],[0,0],[1,-1],[2,0]]).close()`, has two lobes
  with opposite winding and net area `0`; `Face.makeFromWires` reports
  `isValid() == False`. The program is rejected with `geometry_capture` and no
  `profile_areas` row is written. A closed profile whose face is valid but whose
  area rounds to a non-positive value is rejected the same way. The release
  case `cadqaprog:25e24caf…` is this defect at 65 edges.
- `test_02b_version_pin` — a changed CadQuery or OCP version changes the
  environment record and therefore the result hash; a cached result is not
  reused across versions.
- `TestCadQueryConcurrencyIsSeparateFromLogicJobs` — `--jobs` bounds the logic
  passes and `--cadquery-jobs` bounds the `02b` child workers. A run with
  `--jobs 8 --cadquery-jobs 4` starts at most four children; an omitted
  `--cadquery-jobs` follows `--jobs`; the child bound is still capped by
  `journal_shard_count` and by the memory bound
  `floor(available_memory / (memory_limit_bytes + worker_resident_bytes))`. A
  negative `--cadquery-jobs` is a usage error.

## What this does not prove

- That the graph is correct. That is
  [`02c-build-cad-graph.md`](02c-build-cad-graph.md).
- That a membership answer is valid. That is
  [`03b-construct-task-definitions.md`](03-task-generation/03b-construct-task-definitions/README.md).
