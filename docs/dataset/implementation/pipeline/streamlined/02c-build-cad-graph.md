# 02c build CAD graph — entities, relations, measurements

> Authoritative: `../02c-build-cad-graph.md`
> Construction: `../extraction/graph-construction.md`
> Persistence: `../extraction/graph-persistence.md`
> Models: `models/02c-build-cad-graph.md`

READ:

- `CadQueryAstExtractionResult` from `02a`
- `CadQueryRuntimeExtractionResult` from `02b`; a `FailureTombstone` never
  enters
- `NormalizedProgram` → `program_id, program_sha256`
- the run-level `TolerancePolicy` `(version, sha256)`, the release
  `implementation_scope`, and the
  [`scope-constants`](../../scope-constants.md) record

TRANSFORM:

- reject the pair when extraction hashes do not match
- map extraction records to graph entities, relations, and measurements per the
  construction sub-document
- copy the `runtime_regions` volume, area, bounding box, and centroid into the
  matching `region` measurements, and the `runtime_profile_areas` area into the
  matching `cadquery_profile` measurement; a runtime region row creates its
  region entity and material-change relation for a non-zero measured change,
  including a material-changing `modify` such as a `fillet` or `chamfer`; a
  zero change has no row and needs none; a closed profile requires its area row,
  or the graph is `missing_required_measurement`
- set the region attribute `in_final_chain` from the runtime effect chain: true
  when the region's after state is the final solid state or an ancestor of it,
  false for a tool body that no final state contains (`DS-REQ-47`)
- attach every point probe to its solid state; a probe with no state is a graph
  defect
- assign graph IDs deterministically from their documented components
- every task-facing target, clue reference, answer value, and answer evidence
  resolves to a graph element or a derived predicate's primitive references; a
  missing element or primitive rejects the pair with `extractor_gap`
- attach CAD graph evidence to every relation and measurement: `measured` with
  the kernel call, or `derived` with the rule and its references; a relation or
  measurement with neither rejects the pair
- carry the tolerance and the reason on a relation whose tolerance is overridden
- use the tables, IDs, attributes, enums, and evidence fields in the persistence
  sub-document
- reject on a missing required reference, an unresolved relation or measurement
  endpoint, an unknown extraction schema version, a non-deterministic graph ID,
  a solid state above `max_state_entities`, or an invalid or degenerate final
  solid state; the state entity bound is `state_size_limit` and `by_design`, an
  invalid final state is `invalid_final_state` and `corpus_defect`, a
  degenerate final state is `degenerate_final_state` and `corpus_defect`, and
  every other such rejection is `extractor_gap`; a reference class above
  `max_anchor_class_size` emits no dense pair rows and does not reject the pair
- emit every true pair for a sparse pair kind, and every member of a reference
  class within the bound for a dense kind, per `DS-REQ-37`; the dense kind is
  the measured residue of `distance` (a pair with a face or a curved edge);
  `angle` and the vertex/straight-edge `distance` are derived predicates that
  emit no row (`DS-REQ-39`, `DS-REQ-41`)
- reject the pair when an AST operation has no recording, a recording has no AST
  operation, a state ID does not match its producing operation, a CadQuery
  selector ID does not match the AST extraction result, a selected entity is
  missing from the state, a solid state producing operation has no effect, the
  final state differs from the last state in operation order, or an entity ID
  hash does not match its fingerprint fields; each has its reason code in
  `../extraction/validation.md#graph-assembly-failure-reasons` and is
  `extractor_gap`
- emit one complete graph per program or reject the pair; never a partial graph
- when `implementation_scope` is P1 or later, emit one
  `cadquery_selector_result` CAD graph entity per evaluated CadQuery selector,
  its `selected_from` state link, one `selected_by` link per selected entity,
  and its `selected_count` measurement; a P0 graph carries none (`DS-REQ-40`)
- do not construct tasks and do not render prompts

WRITE:

- `CadGraph`
  `(program_sha256, graph schema version, runtime_extraction_result_sha256)` →
  nodes, relations, measurements
- one `GraphCompletenessReport` per accepted graph, including its `derived_rows`
- `nodes.parquet`, `relations.parquet`, `measurements.parquet`,
  `completeness.parquet`
- `failures.parquet` inside the shard part: the shard's failure rows, so the
  part directory carries everything its cache entry must restore
- failure partition `02c_build_cad_graph`
