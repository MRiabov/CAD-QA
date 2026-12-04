# 02c build CAD graph — adversarial integration test (TDD)

**Parent:** [`00-testing-strategy.md`](00-testing-strategy.md).

**Contract under test:**
[`../02c-build-cad-graph.md`](../02c-build-cad-graph.md), with the emission
rules in
[`../../../requirements/graph-content.md`](../../../requirements/graph-content.md)
and the derivation in
[`../extraction/graph-construction.md`](../extraction/graph-construction.md).

## Happy-path integration test (test-first, adversarial)

`test_02c_graph_happy_path_adversarial` — builds the box-with-hole graph from
the real `02b` result and asserts the persisted tables read back through the
reader `03b` construct task definitions uses.

**Given** the box-with-hole runtime result.

**When** `02c` builds the graph.

**Then** assert the persisted graph:

- one entity row per face, edge, and vertex, with the category and the
  attributes and measurements `graph-content.md` sections 2 and 4 declare;
- every face carries its `face_surface_kind`, its `position` set (every
  bounding-box extreme plane of the **solid state** it lies in), and its
  `outward_normal`, which is null exactly when the face is not planar. The top
  face carries `max_z` and not `min_z`; the bottom face carries `min_z` and not
  `max_z`; a side face that reaches the top but spans z carries neither;
- `has_face`, `has_edge`, and `has_vertex` derived from the topology records,
  and `adjacent_to` derived from shared topology;
- per-entity measurements total over their scope: every face has an area, every
  edge a length, every vertex a centroid (a vertex
  has no bounding box), every closed CadQuery profile an area, every region a
  volume,
  an area, a bounding box, and a centroid, and every solid state a volume and a
  bounding box;
- the final state's 15 edges are all present, including the seam edge;
- every relation and measurement row carries CAD graph evidence: `derived` with
  its rule and references, or `measured` with the kernel call.

`test_02c_pair_emission_completeness` — for every stored pair measurement
(`distance`) and every P1 pair relation in the state, recompute the expected
pair set from the entity tables:

1. derive the reference classes of the state — face surface kind, position, and
   provenance — and the candidate endpoints of the declared endpoint entity
   category;
2. for a sparse kind, take every true pair; for a dense kind, take the cross
   product of each class within `max_anchor_class_size` and the candidates;
3. drop a pair whose two endpoints are the same entity, and reduce to unordered
   pairs;
4. compare with the emitted rows as a set, with the endpoints in canonical id
   order.

A missing pair fails. So does an extra pair: it is a predicate the graph does
not support, and a clue built from it would be a fact about nothing.

`TestFeatureUsesOnlyItsOwnSketch` — a feature has a `uses` relation only to the
CadQuery profile its operation consumes. A CadQuery profile drawn before the
nearest solid state producing operation on the receiver chain was consumed by
that operation, so a second-level cut relates to its own sketch only, a `hole`
on a face relates to no CadQuery profile, and the feature still relates to the
nearest CadQuery workplane, including one below the consuming operation.
`TestChainStopsAtTheConsumingOperation` pins the same derivation the builder and
the completeness report share, so their counts cannot drift apart.

Three edge cases are asserted separately. A class with no member emits no pair.
A class with several members within the bound emits its whole cross product:
that is the case the single-endpoint rule used to drop, and it is why the bound
exists. A class over the bound emits no pair row for a dense kind and does not
reject the program; the test reads the recorded constant, asserts the absence,
and asserts that the clue which needs the class fails at `03b` with the bound as
its reason.

`test_02c_derived_predicate_completeness` — for each derived-predicate cell, the
report carries a `DerivedPredicateCompleteness` row with the rule version and
the primitive references; every primitive exists; the angle or distance
recomputed from the primitives equals the constructor's angle or distance under
the form's convention. A missing normal, a missing vertex centroid, or a
straight edge without exactly two vertices is `extractor_gap`. A curved edge is
not a P0 `angle` or derived `distance` endpoint (`DS-REQ-39`, `DS-REQ-41`).

`TestRegionInFinalChain` — the final state's effect chain is followed from each
effect's before state; a construction region on that chain carries
`in_final_chain = true`, a tool body that no final state contains carries false,
and a repeated state in the chain rejects the graph (`DS-REQ-47`).

`TestModifyOperationRegions` — a chamfered box's chamfer is a `removed` region
even though its AST feature kind is `modify`; the region's volume is the
measured material difference; a volume-preserving rotate has no region; and the
chamfer feature carries a `removes_material` relation, not `adds_material`.

`TestMaterialRegionCompleteness` — every solid state producing operation with a
non-zero measured volume change has exactly one region row and one
material-change relation, a zero-change operation has neither, a non-zero change
with no runtime region row rejects the graph, and a zero change with a row
rejects it.

`test_02c_state_size_rejection` — a program whose state exceeds
`max_state_entities` is rejected with reason `state_size_limit`, the state, the
count, the limit, and disposition `by_design`; no partial graph is written. The
limit is read from the recorded scope constant, not recomputed.

`TestFinalStateRejectsAnInvalidLastState` — a program whose final solid state
has `is_valid = false` is rejected with reason `invalid_final_state`, the state
and operation, and disposition `corpus_defect` (`EX-32`); no partial graph is
written. A valid final state with an invalid intermediate state is accepted, and
the final state is chosen by operation order, not row order.

`TestFinalStateRejectsADegenerateLastState` — a final state with volume `0` and
a zero bounding-box extent, but `is_valid = true`, is rejected with reason
`degenerate_final_state`, the state named, and disposition `corpus_defect`
(`EX-34`); no partial graph is written. A non-degenerate final state is
accepted, and a valid final state with a degenerate intermediate state is
accepted. A final state that is both invalid and degenerate is
`invalid_final_state`, because that check runs first.

`test_02c_report_rows_are_capability_cells` — every `GraphCompletenessReport`
row carries the identity the
[must-extract capability set](../extraction/validation.md#the-must-extract-capability-set)
uses: `entity:<node_kind>`,
`relation:<relation_kind>@<subject_kind>-><object_kind>`, and
`measurement:<measurement_kind>@<subject_kind>`. A program that realizes a
declared cell reports `actual_count > 0` for it, and a realized cell outside the
declared set is reported with its own identity rather than folded into another
row. A row kind the set cannot name is a contract gap, so the test fails rather
than recording an unclassified row.

**TDD pin:** pins the seam edge as a graph entity, the pair emission rule as a
set equality, and the state-size rejection before `02c` exists.

## Failure-mode tests

- `test_02c_missing_per_entity_measurement` — a missing area or length rejects
  the graph. It is a graph defect, not a data condition.
- `TestEdgeCentroidIsTheRuntimeCurveCentroid` — an arc's centroid measurement is
  the runtime fingerprint centroid, the curve's center of mass, not the midpoint
  of its chord endpoints.
- `test_02c_over_bound_reference_class` — covered by the pair test above, and
  asserted on the row count, not on a warning.
- `test_02c_tolerance_override_recorded` — a relation with an overridden
  tolerance carries the tolerance and the reason on its row.
- `test_02c_unmeasured_predicate` — a relation or measurement with neither a
  rule nor a kernel call is not written; the graph is rejected.

## Persistence test

`TestArtifactSHA256IsPinned` pins the typed stream of
`graph-persistence.md#graph-artifact-hash` for one program. A changed value is
a new `GraphArtifactHashScheme` and a new recorded `graph_artifact_sha256`, not
a refactor.

`TestArtifactSHA256CoversEveryRowField` discovers every exported field of a
CAD graph entity, CAD graph relation, and measurement row and asserts that
setting it changes the hash. A field the encoder skips fails here.

`TestArtifactSHA256RoundTripsThroughParquet` writes a graph whose every optional
group and list is populated, reads the part back through `ReadTables`, and
recomputes the stored hash and the stored scheme. It proves the pair a reader
compares.

`TestArtifactSHA256ReproducesPersistedParts` is the pool check: with
`CADQA_GRAPH_POOL_DIR` naming a `02c` parts directory it groups each part's rows
by program, re-sorts them into the hash order, and asserts every stored
`graph_artifact_sha256` and `graph_artifact_hash_scheme`. It is skipped when the
environment variable is unset.

`TestCadQuerySelectorExpressionRoundTripsAsNull` — a P1 CadQuery selector result
entity with a null `selector_expression` is written to `nodes.parquet` and reads
back as null, not as an empty string. A P0 graph carries no such entity, so this
test writes the row directly instead of going through the builder
(`DS-REQ-40`).

`TestScanPipelineStagePartsFindsInPartFailures` — a shard part carries
`failures.parquet` inside its directory, and `ScanPipelineStageParts` reports
that file as part of the failure partition. The end-to-end cached graph
rejection subtest then deletes the run parts, restores the shard from cache, and
asserts the same failure count and row.

## What this does not prove

- That the box-with-hole report is the chain's report. The box-with-hole graph
  and its `GraphCompletenessReport` are built by this test; the chain's report
  covers a fixture-pool program.
- That a task exists for the graph. That is
  [`03b-construct-task-definitions.md`](03-task-generation/03b-construct-task-definitions/README.md).
- That every declared capability is realized somewhere in the pool. That is
  [`05`'s `extraction_capability_coverage`](../05-validate-and-export-release/release-checks.md#extraction-capability-coverage).
- That the support table is complete. That is
  [`00-support-tables.md`](00-support-tables.md).
