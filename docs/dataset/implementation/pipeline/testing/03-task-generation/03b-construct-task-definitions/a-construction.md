# 03b/a construction — test contract

**Parent:** [`README.md`](README.md).

**Contract under test:**
[`../../../03-task-generation/03b-construct-task-definitions/a-construction.md`](../../../03-task-generation/03b-construct-task-definitions/a-construction.md).

## Happy-path integration test (test-first, adversarial)

`test_03b_golden_record` — constructs a definition from
[`../../golden/box-with-hole.json`](../../golden/box-with-hole.json) with its
pinned construction input, and compares it per
[`../../golden/README.md`](../../golden/README.md).

**Given** the box-with-hole graph and the pinned `constructor_version`,
`construction_seed`, and schema versions from the record. The test builds the
graph from the record's `program.text` through the committed `02a`/`02b`/`02c`
stages, so the graph under test is 02c's graph and not a checked-in copy.

**When** `03b` constructs the two-step length task.

**Then** compare:

- the task description fields: target category, state scope,
  `possible_answer_count`, task reasoning step count, answer meaning, native
  answer format, answer format, and `geometry_required`;
- every clue's order, clue type, reduction form, subject, check, and narrowing
  counts;
- the answer fields, including `choices`, `gold_answer`, `scoring_rule`, and
  `answer_evidence`;
- each entity reference by resolving it against the graph and comparing the
  resolved entity, never an entity identifier.

Also assert the counts against the graph: `possible_answer_count` is the number
of target-category entities in the final state, and each clue's `before` and
`after` are the graph counts. A seam edge and a pure seam endpoint are never in
`possible_answer_count` or a reference set, while the graph still contains them
([`a-construction.md#target-binding`](../../../03-task-generation/03b-construct-task-definitions/a-construction.md#target-binding)).

`test_03b_multi_body` — a synthetic face graph with one connected `adjacent_to`
component records `target_state_multi_body=false`, and a graph with two
components records `true`; a one-face state records `false`. The derivation is
the face-graph components, not a body entity. The `04` render test pins the
sentence for a definition whose field is true.

`test_03b_closed_edge_position` — an edge whose graph `is_closed` attribute is
true is not in a Position projection, while the same edge stays in a Length,
Identity, and Rank projection; an open edge at the same state stays a Position
candidate. The reported 2026-12-04 program (two stacked cylinders) has four
closed circle edges and no open non-seam edge, so its edge Position projection
is `errNoAnswerableCandidate` while its edge Length projection keeps all four.
The filter is on the Position answer candidate set, so an aggregation over a
centroid coordinate cannot select a closed edge (`DS-REQ-56`).

`test_03b_validity_record_is_complete` — for every accepted definition over the
coverage fixtures in [`../../fixtures/`](../../fixtures/),
`validity_record.checks` carries every named rule except
`geometry_required_recorded`, each with outcome `pass`, and an independent
evaluation of every rule the definition decides agrees with the record. In a P1
run the set also includes `shortcut_resistance`; a P0 run has no such entry.

`test_03b_property_over_constructed_definitions` — over every definition the
search accepts in the M2 shapes, assert the three construction properties: the
answer is unique under `same_answer`, every clue narrows (`after` is smaller
than `before`), and every clue is true of every member of the final
answer-equivalent set. This is the property test; the golden record pins one
chain, and this test checks the search's accepted output.

Two failures are distinguished. A constructor that skips `clue_narrows` fails
the first assertion. A constructor that records a pass for a clue whose `after`
count equals its `before` count fails the second.

`test_03b_predicate_margin` — every accepted definition's `predicate_margin`
detail names the predicate, its operand, the two margins, and the side it was
decided on. The test feeds the check constructed relation and measurement rows
instead of a program, because the margin is a predicate rule: a value inside
`tolerance` of zero is decided true, a value at `tolerance` is decided true, a
value between `tolerance` and the kernel margin is undecided and produces a
`predicate_margin` failure with disposition `by_design`, and a value at the
margin and beyond is decided false. A threshold clue whose threshold is inside
the margin of a candidate value fails the same check, and a membership answer
reads the margin the probe recorded rather than recomputing it.

The threshold margin is 1% relative (`DS-REQ-53`), not the kernel margin, so
the test also pins the cut itself: `cutThreshold(1874.5883, 1911.3450)` emits no
cut, because the canonical midpoint `1893` sits `0.97%` from the lower value,
while two values three percent apart still cut at their midpoint. A regression
to the `1e-3` printing floor re-admits the first pair and fails here.

The test does not require a degenerate program. A tangent cut is not a witness:
its pairs are exactly decided, so the check has nothing to reject (see
[`../../fixtures/README.md`](../../fixtures/README.md#the-margin-is-not-a-program-fixture)).

`test_03b_geometry_required` — `geometry_required` is recomputed from the
solution sequence and the stored value equals the recomputed value. The
0-clue 1-step volume and membership records
([`box-volume.json`](../../oracles/task-construction/box-volume.json),
[`box-membership-inside.json`](../../oracles/task-construction/box-membership-inside.json))
are true; a task whose only clues are provenance and whose answer is an identity
is false. A stored value that disagrees fails `geometry_required_recorded`.

`test_03b_shortcut_resistance` — P1 only. The constructor calls the standalone
`evaluateShortcutResistance` and records one validity check:

- a one-operation box volume fails `shortcut_resistance` and writes a failure
  row; the definition is not persisted;
- a three-operation chain passes, and its detail carries the operation count and
  the topology flag;
- a face count after a cut passes through the topology dependency;
- a task with `geometry_required = false` records `not_applicable`;
- a subject whose graph provenance cannot resolve records `unknown`, and the
  definition is rejected.

The test recomputes the dependency count from the fixture graph and asserts the
validity detail. It also asserts that no dependency chain or operation-id list
is stored. A P0 run records no `shortcut_resistance` entry.

`test_03b_operation_measurement_facts` — an operation cell with six candidates
and three volume-change readings still emits volume-change facts; the other
three candidates are not selected by the threshold and do not remove the
measurement.

`test_03b_redundant_clue_rejected` — two assertions. A chain that adds a clue
leaving the set exactly where it already was fails `clue_narrows`; the failure
names that check, not a generic rejection. A length request whose clue-step
target needs two target clues over the box with a hole yields no accepted
definition, one `no_cover` failure row, and a deficit for the unfilled target:
the one relation clue already leaves the two equal-length circular edges, so the
second clue cannot narrow, and the search does not add a clue to reach the
count. The three-step form of the same answer is the one-clue chain with one
reference condition, which is accepted.

`test_03b_first_cover_harvest` — a target request whose clue-step count needs a
third clue, and whose DFS branch first covers the answer group after two clues,
emits a three-step task when the three-step row has remaining demand, and leaves
the target as a deficit. Extending that branch to the target's third clue would
fail `clue_necessary`, so the search must prune it. With the three-step row
full, the same branch emits nothing and does not run the shorter chain's
validity checks. The capacity is
the smallest remaining count on the category, answer meaning, and answer format
rows, capped by the program's remaining task capacity.

`test_03b_harvest_not_target_substitution` — accepting a harvested shorter task
leaves the target row's remaining count unchanged. The harvest fills only the
row at its own step count.

**TDD pin:** pins the golden record, the validity record's closed set, the
redundant-clue rejection, the demand-gated first-cover harvest, and the
no-cover deficit before `03b` exists.

`test_03b_clue_capability` — one parametric test over the clue kinds. For every
set-narrowing kind, a witness graph where the clue leaves at least two
candidates. A computed selection (rank, extreme) is aggregation, which is P1 and
not a fact in the closed vocabulary, so the `P0-W4a` test asserts that the
aggregation check is not evaluated and the fact vocabulary emits none; its
two-candidate witness lands with the P1 aggregation work. A global identity name
has no witness and is rejected. The witness fixtures are a work item; the test
names the capability each one must provide.

`test_03b_answer_group` — the box face-area program has two 100 mm² faces. A
clue chain that leaves both produces one accepted definition whose
`answer_equivalent_set` holds both faces with distinct subjects, and whose
`target_binding` is one face. The other witness with the same canonical clue
sequence is a `prompt_unique` duplicate and is not accepted; it writes no
failure row. A witness with a different clue sequence is a separate definition.

`test_03b_prompt_ambiguous` — a region target's sign is part of the prompt
identity, because it selects added material or removed material (`DS-REQ-47`).
Two definitions with the same prompt identity but different gold answers are
rejected as `prompt_ambiguous`, write no accepted row, and leave the target as a
deficit.

`test_03b_necessary_clue_bound` — a candidate set with `m` distinct answers
accepts at most `m - 1` clue steps. A quota target that asks for `m` clue steps
produces no accepted definition, and the rejection is `no_cover` or a census
exclusion, never a redundant clue.

`test_03b_answer_projection_once` — a counting graph reader asserts that one
pass reads each candidate's answer once per answer meaning, not once per witness
or comparison. The count is at most candidates times meanings, independent of
the number of witnesses.

`test_03b_decodes_one_shard_part_per_pass` — a decoded part holding two
programs partitions into two independent views, each with its own graph identity
and final state, and the pass groups its input by part directory while keeping
each program's input index. `TestPipelineEndToEnd` compares the release bytes at
`--jobs 2` with the serial run, which pins the schedule-independent merge. The
benchmark `BenchmarkShardGraphViews` (skipped unless `CADQA_GRAPH_SHARD_DIR`
names a `02c` part) reports the part's decode cost and allocation, so a
per-program re-decode regression is visible.

`test_03b_task_construction_oracles` — every checked-in record in
[`oracles/task-construction/`](../../oracles/task-construction/README.md) is
constructed from its program and typed task description through the record's
pinned clue chain, and the definition matches the record's clues, answer,
parameter, and evidence. Over the constructed set the test asserts the
properties that make the record evidence: every accepted task is answer-unique
under `same_answer`, every clue narrows its candidate set, and every clue is
true of all final answer-equivalent candidates. A mismatch is a constructor,
graph, or contract defect; the record is not edited to match the constructor.

`test_03b_named_reference_set_reader` — a named set declares its one condition,
its set clues shrink it, and one target clue reads it. The read contributes the
set's `c` conditions and no extra reference step, the set clues are numbered
before the reader, and the declaration count is the set's size before the first
set clue. `TestNamedReferenceSetConstructsDefinition` pins the definition;
`TestNamedReferenceSetIsOneImplementedVocabulary` pins that the form is in the
implemented fact set for every release label; and
`TestNamedReferenceSetSupportAtStepSeven` pins the P1 derivation row on
`gusseted-lattice`, a fixture whose witness passes the P1 shortcut-resistance
gate.

`test_03b_named_set_aggregated_reader` — a named set reduced by an extreme or
rank is a fact. The reference carries `clue_reduction_form=aggregated`, the
reader resolves to the one reduced member rather than the whole set, and a read
of a set with `c` conditions contributes `c + 1` reference steps.
`TestNamedSetAggregatedReaderConstructsDefinition` pins the fact, the member,
and the step count. A vertex set has no aggregated read, because it has no size
scalar; the reduction orders a face set by area and an edge set by length
(`task-structure.md` §2.2 Q12).

`test_03b_seam_artifact_excluded` — over the box with a through-hole program,
whose final solid carries 15 B-rep edges and 10 vertices, the edge candidate
set holds the 14 non-seam edges and the vertex candidate set holds the 8
non-seam vertices. The graph still holds the seam edge and its two endpoints,
so the filter is a candidate rule, not an extraction rule
([`graph-content.md`](../../../../../requirements/graph-content.md#23-seam-artifacts)).
The case's hole does not touch the box walls, so both seam endpoints are pure.
A seam endpoint is pure only when every other incident edge lies on the seam
edge's single face, so a fillet-join vertex and a seam endpoint where the hole
boundary meets a rim stay candidates. The junction case is
`TestSeamVertexAtGenuineJunctionStaysCandidate`, and
`TestSeamVertexAtGenuineJunctionBreaksRankTie` pins the consequence: keeping
both symmetric tangencies leaves the fifth-largest-Y rank tied, so the clue is
rejected rather than using the seam side as a tie-break.

`test_03b_region_candidate_scope` — a region whose operation's after state is
the final state or an ancestor of it is a target and reference candidate; a tool
body that no final state contains is not. A region target carries its sign in
`TargetBinding.region_sign`, a region reference carries its sign in
`BindingRef.region_sign` and resolves only the eligible regions of that sign,
and a region target or reference with no sign is rejected as a construction
defect rather than rendered as "region" (`DS-REQ-47`). A `removed` reference
does not fall back to an added region even when its measurement condition
matches only the added one.

## Failure-mode tests

- `test_03b_probe_deficit` — a state with no surviving point probe yields a
  `probe_deficit` and no membership task, and writes no failure row, because no
  definition was attempted.
- `test_03b_target_ambiguity` — a target that resolves to two entities is
  rejected as `target_binding_unambiguous`.
- `test_03b_zero_clue_profile_target` — a 0-clue CadQuery profile area task is
  rejected as `no_cover`, names the CadQuery profile and the missing clue in the
  detail, and writes no definition. A clue-bearing CadQuery profile task is also
  ineligible under `DS-REQ-49`; the 0-clue test is the current pin, and the
  clue-bearing rejection is `UF-8`.
- `test_03b_zero_clue_region_target` — a 0-clue CAD feature-added region task is
  rejected as `no_cover`, names the region target and the missing clue in the
  detail, and writes no definition; a CAD feature-removed region may bind
  directly, but a clue-bearing region task is not automatically shape-derived,
  and the literal-volume review is still manual (`shortcut-resistance.md`).
- `test_03b_search_budget_stop` — a search that hits `max_cover_expansions`
  records `search_budget`, writes no failure row, and does not retry inside the
  same request.

## Implementation map

The names above are the contract names. The table records where each one is
implemented, covered by another test, or still missing. A `missing` row is
`P0-W4a` implementation work; it is not a silently skipped rule. A covered row
names the test that carries the assertion, so the contract and the suite agree.

| Contract test | Implementation |
|---|---|
| `test_03b_golden_record` | `Test03bGoldenRecordContract`, green once `02b` CadQuery selector capture landed (`P0-W3a`). |
| `test_03b_validity_record_is_complete` | `Test03bValidityRecordIsComplete`. |
| `test_03b_property_over_constructed_definitions` | `Test03bPropertyOverConstructedDefinitions`. |
| `test_03b_predicate_margin` | `Test03bPredicateMarginConstructedRows` covers the constructed predicate ranges and the membership margin; `TestMeasurementFactsUseMarginSafeMidpoints` covers the fact thresholds. |
| `test_03b_geometry_required` | `Test03bGeometryRequired`. |
| `test_03b_shortcut_resistance` | `Test03bShortcutResistanceVerdicts`, `Test03bShortcutResistanceSubjectStates`, and `Test03bShortcutResistanceRejectsAtConstruction`. |
| `test_03b_redundant_clue_rejected` | `TestNonNarrowingClueIsRejected` and `TestCoverSearchRefusesToPad`. |
| `test_03b_operation_measurement_facts` | `TestOperationMeasurementFactsSurviveMissingCandidates` covers the subset fact and the threshold extension. |
| `test_03b_first_cover_harvest` | `TestCoverSearchHarvestsFirstCoverWhenWanted` covers the search-level harvest and the no-demand case; `TestHarvestStepsUseTheExactRows` covers the row and program-capacity gate; `Test03bHarvestAtPassLevel` covers the pass-level definition emission. |
| `test_03b_harvest_not_target_substitution` | `Test03bHarvestAtPassLevel` leaves the four-step row's accepted count at zero while the harvested rows fill. |
| `test_03b_clue_capability` | `Test03bClueCapability`. |
| `test_03b_answer_group` | `TestCoverSearchKeepsAnswerEquivalentCandidates`. |
| `test_03b_prompt_ambiguous` | `TestPromptIdentityGroupsEqualAnswerWitnesses` covers the equal-answer group; `Test03bPromptAmbiguousDisagreeingAnswers` covers the disagreeing-answer group. |
| `test_03b_necessary_clue_bound` | `Test03bNecessaryClueBound` covers the `m`-distinct-answer bound; `TestCoverSearchRefusesToPad` covers the no-pad rule. |
| `test_03b_answer_projection_once` | `Test03bAnswerProjectionOnce`. |
| `test_03b_decodes_one_shard_part_per_pass` | `TestPartitionGraphRowsGroupsOneShardByProgram`, `TestGroupProgramsByShardKeepsInputIndexes`, and `BenchmarkShardGraphViews`. |
| `test_03b_probe_deficit` | `Test03bProbeDeficit`. |
| `test_03b_target_ambiguity` | `Test03bTargetAmbiguity`. |
| `test_03b_zero_clue_profile_target` | `Test03bZeroClueProfileTargetIsRejected`. |
| `test_03b_zero_clue_region_target` | `Test03bZeroClueRegionTargetIsRejected`. |
| `test_03b_search_budget_stop` | `TestCoverSearchReportsBudgetExhaustion`. |
| `test_03b_task_construction_oracles` | `Test03bTaskConstructionOracleRecords`: every checked-in gold task is constructed from its program and typed task description, the definition matches the record, and `assertOracleProperties` checks `same_answer`, narrowing, and clue truth over the final answer-equivalent set. |
| `test_03b_named_reference_set_reader` | `TestNamedReferenceSetConstructsDefinition` pins the definition; `TestNamedReferenceSetIsOneImplementedVocabulary` pins the vocabulary; `TestNamedReferenceSetSupportAtStepSeven` pins the support row. |
| `test_03b_named_set_aggregated_reader` | `TestNamedSetAggregatedReaderConstructsDefinition` pins the aggregated fact, the reduced member, and the reference step count. |
| `test_03b_region_candidate_scope` | `Test03bRegionCandidateScope`, `Test03bRegionTargetCarriesSign`, `Test03bRegionReferenceCarriesSign`, `Test03bRegionReferenceRequiresSign`, and `Test03bRemovedRegionComparisonExcludesAddedMaterial`. |
| `test_03b_seam_artifact_excluded` | `TestSeamArtifactsAreNotCandidates`. |

`P0-W4b` adds the oracle-record row; the vocabulary half is the twenty
records in
[`oracles/task-construction/`](../../oracles/task-construction/README.md), and
the property half is `assertOracleProperties`. `P0-W4a` closes only when every
`missing` row in this table has a passing test or a recorded contract rename.
The table has no remaining `missing` row: `test_03b_shortcut_resistance` was the
last, a P1 rule outside the `P0-W4a` milestone, and it is now implemented. The
five tests the milestone closed — validity record completeness, geometry
requirement, clue capability, answer projection once, and probe deficit — are
the rows that were `missing` for `P0-W4a`; the constructed-row margin,
disagreeing-answer prompt, and `m`-distinct-answer bound rows are no longer
partial.

`TestUnlabeledKindsNeverNameAFact` — a `face_surface_kind` of `other` and a
`profile_kind` of `other` never reach a clue, a filtered reference set, or a
choice fact, while a labelled kind still does. The rule is the render-time
task defect in
[`prompt-templates.md`](../../../../prompt-templates.md#5-label-tables) §5, so
the guard is asserted once for each fact path rather than at the renderer.

## What this does not prove

- That the answer value is right. That is
  [`b-answer-semantics.md`](b-answer-semantics.md).
- That the definition is unique. That is
  [`c-definition-identity.md`](c-definition-identity.md).
