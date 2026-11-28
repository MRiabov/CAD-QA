# Missing contracts

**Status:** ephemeral audit backlog, 2026-11-20; reopened 2026-11-25 and
2026-11-27 for the P0-W2 audit, and reopened 2026-11-27 for the P0-W3 audit.
This is not a source of truth. Each entry names an absent or contradictory
contract. When the contract is written into its owner doc, delete the entry.
Open questions remain in [`open-questions.md`](open-questions.md).

The **Product** sections are the decisions only the owner can make; they are
collected as questions at the top. The **Technical** sections are contracts a
coding agent can close from the decisions already recorded.

Each technical section opens with a work order, most unblocking first. The order
is dependency order, not importance: an entry can start once its prerequisite
lands, and the tests run alongside the milestone they cover.

Every open entry ends with one `**Recommendation:**` paragraph naming the
contract change and the work item or owner action that carries it. That is the
default style for every entry; a closed entry records what was done instead.

Twenty-one entries are open: eleven (`MC-84`–`MC-94`) from the 2026-11-27 P0-W3
documentation audit and ten more (`MC-95`–`MC-104`) from the 2026-11-28 P0-W4
audit; `MC-105`–`MC-110` are its directly resolved minor items. `MC-82` (the
clear-case margin's owning stage) closed in the 2026-11-27 clear-case-margin
pass and `MC-83` (what the answer-freedom check covers) closed
in the 2026-11-27 answer-freedom pass, both filed by the `P0-W3a` fixture pass.
`MC-77`, `MC-78`, and `MC-79` closed in the 2026-11-27 AST-document pass,
`MC-80` closed in the 2026-11-27 failure-order pass, and `MC-81` closed in the
2026-11-27 `02a`-conformance pass. `MC-75` closed in the 2026-11-27 row-identity pass, the
first `P0-W3` implementation pass. `MC-76` closed in the 2026-11-27 exit-code
pass. The 2026-11-27 P0-W2 audit entries closed in the 2026-11-27 W2-scope pass.
`MC-68`, `MC-69`, and `MC-72` closed on 2026-11-27 in the P0-W2 test-contract
pass. `MC-70` closed on 2026-11-27 with `DS-ADR-18`, and `MC-73` closed in the
pair-answer oracle pass.
P1 and P2 are empty. `MC-22`, `MC-49`, `MC-50`, `MC-63`, `MC-65`, and `MC-66`
closed on 2026-11-25, and `MC-64` and `MC-67` closed on 2026-11-27. The
previously closed entries below are unchanged.

## Decisions needed from the owner

- `MC-87` — how a face–axis angle and an edge–edge angle are represented. The
  graph cannot store either as its catalog is written.
- `MC-88` — whether the CadQuery selector result and its count are P0 or P1, and
  how an implicit selector stores its expression.
- `MC-90` — whether a program missing from the pinned cache is an absence-ledger
  row or an integrity error, and how a completeness-derived absence carries a
  disposition.
- `MC-92` — the release gate that proves every must-extract cell has a verified
  extraction-graph oracle.
- `MC-94` — whether the rejection contact sheet is a generated artifact or the
  dataset browser's rendered task view.
- `MC-95` — which P0 vocabulary values the first release ships. The plan calls
  `P0-W4b` the full P0 vocabulary, but the list and the gold matrix omit P0
  values; the support table records an omitted value as `no_valid_construction`
  and the release does not block on it. The owner must either approve the full
  matrix or record the shrink as a scope decision or `known_miss`.

`MC-84`, `MC-85`, `MC-86`, `MC-89`, `MC-91`, and `MC-93` are technical
contracts a coding agent can close from the decisions already recorded.
The P0-W4 audit's technical entries are `MC-96`–`MC-104`.

## P0

### Product (P0)

#### MC-95 — P0-W4b does not enumerate the P0 vocabulary, and a missing value is not a release miss

[`P0-W4b`](../../../plans/nov-21/dataset-implementation-plan.md#p0-w4b--full-p0-vocabulary-and-yield-03b-m3)
calls itself “the full P0 vocabulary” and lists comparison, provenance, multiple
target categories, distance, angle, and region. That list is not the P0
vocabulary in
[`task-structure.md`](../requirements/task-structure.md#24-answer-meaning):

- P0 answer meanings also include `Identity`, `Count`, `Membership`, `Position`,
  `Extent`, `Material change`, and `Topology change`.
- P0 target categories also include `Feature`, `Vertex`, `CadQuery profile`, and
  `CadQuery workplane`; only `Region` is named in the plan.
- `selected_in_earlier_clue` is a P0 clue reduction form and is not named.
- Steps 4–5 have no hand-authored task, and multiple choice has no record.

The oracle README already records these gaps in
[`§9`](pipeline/testing/oracles/task-construction/README.md#9-coverage):
`Identity`, `Provenance`, `selected_in_earlier_clue`, `Feature`, `Vertex`,
`CadQuery profile`, `CadQuery workplane`, `Region`, steps 4–5, and multiple
choice. `capability-coverage.md` records the target-category gaps separately
([`#gaps-recorded-here`](../requirements/views/capability-coverage.md#gaps-recorded-here)).
The plan says the gold matrix is complete and that `§9` “is reworded when `03b`
lands so a missing record does not read as a missing vocabulary cell.” Rewording
does not make the cell constructible.

The release checks cannot recover the loss. The task reasoning step support table
is observational: a P0 value the constructor never produces becomes an
unsupported row with `no_valid_construction`
([`task-step-support.md`](task-step-support.md#the-produced-table)), and the
`coverage` check only requires supported values. An incomplete `P0-W4b` can
therefore pass every check while shipping less than the P0 vocabulary.

**Recommendation:** Add a P0 vocabulary matrix — every P0 target category ×
answer meaning × clue type × clue reduction form × answer format — and require
each row to have either a hand-authored gold record (an oracle or a golden
record) or a recorded owner scope decision/`known_miss`. Make the `P0-W4b` pass
condition name the matrix. An in-scope P0 value that the constructor does not
produce must not be classified as `no_valid_construction` without an owner
decision; the support table needs a distinction between “not implemented” and
“grammar forbids it,” or the matrix review gate is what carries it.

### Technical (P0)

Work order:

1. `MC-84` — the implementation-scope constants and W3a measurements have no
   recorded artifact; the `02b`/`02c` tests cannot read them.
2. `MC-85` — region measurements and CadQuery profile area are required and
   enforced but have no producer.
3. `MC-86` — `02c` has no closed failure reason set, so it cannot write a valid
   failure row.
4. `MC-87` — P0 `angle` has no representation for a face–axis angle and no
   emitter for an edge–edge pair.
5. `MC-88` — the CadQuery selector result is P0 and P1 at once, and an implicit
   CadQuery selector has no storable expression.
6. `MC-89` — `feature_kind` and `solid_kind` presence on an operation that
   produces no solid state is contradictory.
7. `MC-93` — `Outward normal` and `Centroid coordinate` are listed as
   measurements but stored as an attribute and a derivation.
8. `MC-92` — the verified extraction-graph oracle set cannot prove a
   must-extract cell and no release gate reads it.
9. `MC-90` — the absence ledger cannot account for unfetchable programs or
   completeness-derived capability rows.
10. `MC-94` — the rejection contact sheet and per-program oracle render have no
    artifact or tool.
11. `MC-91` — the residual sample tool and ledger have no operational contract.
12. `MC-96` — the P0-W4b fact vocabulary: the predicates, thresholds, reference
    conditions, and renderability rules that `TG-13` names but does not write.
13. `MC-97` — the multiple-choice pool: identity representation, the >7
    selection, typed distinguishing facts, and the `04` description rule.
14. `MC-98` — the pair-answer reference clue: which clue's set a `Distance` or
    `Angle` answer reads, and the failure reason when there is none.
15. `MC-99` — the provenance clue's operation or CadQuery profile expression, not
    a graph entity ID that `04` cannot render.
16. `MC-100` — the construction scope constants and the yield metric: where the
    measured values live and what the yield report measures.
17. `MC-101` — the `P0-W4a` owner-review artifact: the browser has no
    definitions-only input and `03a` is a one-cell plan until `P0-W5`.
18. `MC-102` — the M2 golden-record set: which records the milestone requires
    and which exist.
19. `MC-103` — the `P0-W4a` test inventory: the named failure-mode, capability,
    and projection tests are not implemented.
20. `MC-104` — the Position answer parameter: `position_point` is in the oracle
    schema but not in `AnswerParameter`.

#### MC-84 — the implementation-scope constants and the W3a measurements have no recorded home

[`graph-content.md`](../requirements/graph-content.md#41-emission-rules) says
`max_state_entities` (provisional 500) and `max_anchor_class_size` (provisional
8) "are measured once, offline, from the selected program pool when an
implementation scope starts, and recorded with the distribution that produced
it"; graph construction and planning "read the recorded numbers and never
recompute them." The run manifest has `implementation_scope` (`p0`/`p1`/`p2`)
but no field for either constant or its distribution
([`run-contract.md` §2](run-contract.md#2-run-identity-and-the-run-manifest)).
The probe constants are in the same position: the `0.1` mm grid, the
`U(-1, 1)` offset, and the 32-attempt limit are called scope constants in
[`runtime.md`](pipeline/extraction/cadquery/algorithm/runtime.md#point-probes)
with no artifact that records them. `EX-22` says the import cost and preloaded
resident set are "measured once per implementation scope and recorded with the
run"; no run field or artifact carries them either.

The plan's `P0-W3a` pass condition also requires per-program CadQuery wall clock,
CPU, and peak memory, with import time separate. No artifact or report schema
carries a per-program timing row; `run_report.py` is a `planned` devtool with no
input, output, or row contract ([`devtools/README.md`](devtools/README.md#tools)).

Consequence: `test_02c_state_size_rejection` cannot "read the recorded scope
constant, not recompute it" as its contract says, the `02b` probe test fixes
constants the contract never records, and W3a's measurement pass has nothing to
inspect.

The contract needs one typed `ImplementationScope` record (or run-manifest
struct) with the two limits, the probe constants, the import/preload
measurement, and the distribution that produced each number, plus a per-program
timing table or report artifact with a stable schema. The same number must be
read by graph construction, pair capture, probes, and planning.

**Recommendation:** Add one typed `ImplementationScope` record — the run
manifest struct, or a `scope-constants.yaml` the manifest points at — carrying
`max_state_entities`, `max_anchor_class_size`, the probe grid, offset, and
attempt constants, and the import-time and preloaded-RSS measurements with the
distribution that produced each number; graph construction, pair capture, probe
sampling, and planning read that record and never recompute. Add the per-program
timing table `02b` writes (wall clock, CPU, peak RSS, import time separate) and
its row schema to the run contract, replacing `run_report.py`'s planned stub.
`P0-W3a` carries it, and `test_02c_state_size_rejection` then reads the recorded
limit as its contract already says. The `P0-W4b` construction constants join the
same record (`MC-100`).

#### MC-85 — P0 measurements have no producer: region geometry and CadQuery profile area

[`graph-content.md` §4](../requirements/graph-content.md#4-measurements) makes
`volume`, `area`, `bounding_box`, and `centroid` on a `region`, and `area` on a
`cadquery_profile`, P0 measurements.
[`graph-completeness.md` §5](pipeline/extraction/graph-completeness.md#5-measurement-completeness)
enforces them, and [`validation.md`](pipeline/extraction/validation.md#the-must-extract-capability-set)
lists them as must-extract cells (`measurement:volume@region`,
`measurement:area@region`, `measurement:bounding_box@region`,
`measurement:centroid@region`, and `measurement:area@cadquery_profile`).

[`graph-construction.md`](pipeline/extraction/graph-construction.md#measurement-construction)
creates `region` entities but gives no rule for their geometry. Its measurement
construction copies state, face, edge, vertex, CadQuery selector, point probe,
CadQuery workplane, and effect values; it never names a region value. `02c` is
Go and cannot import
CadQuery, so it cannot measure the added or removed shape. `02b` captures no
region value either ([`02b-execute-cadquery.md`](pipeline/02b-execute-cadquery.md#success-result)).

CadQuery profile area is in the same position.
[`graph-completeness.md` §5](pipeline/extraction/graph-completeness.md#5-measurement-completeness)
says it is "derived from the CadQuery profile's sketch arguments by an exact
rule," but no exact rule exists: [`shape-derivation.md`](pipeline/extraction/ast/algorithm/shape-derivation.md#cadquery-profile-derivation)
defines the dimension names only, and
[`graph-construction.md`](pipeline/extraction/graph-construction.md#measurement-construction)
says only "operation counts or literal facts that the catalog allows." An
`offset2D` CadQuery profile has no exact area from the recorded arguments at all.

Consequence: an accepted graph cannot satisfy the completeness report or
`extraction_capability_coverage` for these cells, so `P0-W3b` cannot pass.

Either `02b` captures the region geometry (the added or removed material, and
the CadQuery profile area from CadQuery) and `02c` copies it, or the contract
defines an exact AST formula per CadQuery profile kind and a region derivation
from the consecutive states. A CadQuery profile kind whose area cannot be
derived exactly needs an explicit `by_design` rejection or a P1 mark; silence is
not either.

**Recommendation:** Have `02b` capture region geometry — the added or removed
material's `volume`, `area`, `bounding_box`, and `centroid` — and have `02c`
copy those values into the `region` measurements rather than deriving them in
Go. For a CadQuery profile, `02b` captures its area and `02c` copies it into the
`cadquery_profile` measurement. Write the exact AST formula for each CadQuery profile
form whose area is a function of the recorded arguments; for a CadQuery profile
with no exact formula — `offset2D` today — add a `by_design` rejection reason
that names it. `P0-W3a` carries it and `P0-W3b` verifies the cells through the
completeness report.

#### MC-86 — `02c` has no closed failure reason set

[`failure-record.md`](failure-record.md#writers) makes every rejecting
pipeline stage the owner of a closed reason set and names
[`pipeline/extraction/validation.md`](pipeline/extraction/validation.md) as the
`02c` reason-set owner. That document lists cross-check conditions ("an AST
operation has no recording", "a selected entity ID does not exist", "a CAD
topology entity ID hash does not match") and says every one is `extractor_gap`,
but it never assigns a `reason_code`. The `02c` step doc says a rejection
"writes a failure row with the reason and its disposition" without naming one
([`02c-build-cad-graph.md`](pipeline/02c-build-cad-graph.md#failure-boundary)).
The `max_state_entities` rejection is `by_design` but also has no name.

Consequence: `02c` cannot write a `FailureRecord` at all, because
`reason_code` is required and the disposition is a function of
`(pipeline_stage, reason_code)` ([`failure-record.md`](failure-record.md#failure-disposition)).
The W3 tests cannot assert the failure rows.

The contract needs a closed table in `validation.md` with one reason per
rejection condition and the disposition each carries, including the state-size
limit as `by_design`, hash/schema/reference/determinism/duplicate failures as
`extractor_gap`, and `internal`. The names are then fixed for the Go
implementation and every test. This is a technical contract; no product choice
is needed beyond confirming that the state-size bound stays `by_design`.

**Recommendation:** Add the closed reason table to
[`validation.md`](pipeline/extraction/validation.md): one `reason_code` per
rejection condition, each with its disposition, `max_state_entities` as
`by_design`, the hash, schema, reference, determinism, and duplicate failures as
`extractor_gap`, and `internal` for a panic. `02c` then writes `FailureRecord`
rows and the W3 tests assert the codes and dispositions. The contract is
technical; the one owner confirmation is that the state-size bound stays
`by_design`. `P0-W3a` carries it.

#### MC-87 — P0 `angle` cannot represent a face–axis angle and cannot emit an edge–edge pair

[`graph-content.md` §4](../requirements/graph-content.md#4-measurements)
declares `Angle` P0 for "two planar faces, two edges, a path tangent, or a
planar face and a program axis." [`task-structure.md`](../requirements/task-structure.md#24-answer-meaning)
repeats the face–axis case as a P0 answer meaning, and
[`clue-list.md`](../requirements/views/clue-list.md#p0) carries "angle between
the outward normal of the target and `<axis>`" as a P0 clue.

The storage catalog cannot carry the face–axis form:
[`graph-persistence.md`](pipeline/extraction/graph-persistence.md) declares
`angle` subject `face`, `edge`, or `cadquery_path_segment`, object
"same category, or null for a path tangent." A program axis is not a graph
entity, so there is no object. A null object is already reserved for the path
tangent, and
[`measurement_id`](pipeline/extraction/graph-persistence.md#graph-id-derivation)
includes only `(program, subject, object or "", measurement_type)`, so every
face–axis angle
for one face would collide on one id. The answer resolver says "the graph angle
for the pair" ([`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-resolver)),
and `Angle` declares no answer parameter, so the axis has no place in the
definition either.

The edge–edge form is the reverse problem: `02c` Q1 records that the reference
classes are face classes, so a dense `angle` pair is emitted only from a face
class and no edge–edge row is produced
([`02c-build-cad-graph.md`](pipeline/02c-build-cad-graph.md#open-questions)).
An edge also stores no direction, only its curve kind and closed flag
([`graph-persistence.md`](pipeline/extraction/graph-persistence.md#cad-graph-entity-attributes)).

The contract needs one of two shapes. Either a face–axis angle (and a two-edge
angle) is a clue-time predicate derived from the face normal or edge geometry,
in which case it is not a stored `Angle` measurement and the answer meaning and
parameter must say so; or it is a stored measurement, with an endpoint kind for
the axis, an edge reference class, and an edge direction, and the measurement
identity must distinguish the axis. `P0-W3b` cannot claim the P0 `angle`
capability until this is settled.

**Recommendation:** Keep a stored `angle` measurement only for the forms the
catalog can carry — face–face, and edge–edge once an edge stores a direction and
the reference class includes an edge — and make the face–axis angle a clue-time
derivation from `FaceAttributes.outward_normal` and the program axis, declared
as such in
[`task-structure.md`](../requirements/task-structure.md#24-answer-meaning) and
in the answer resolver's parameter. The path tangent stays the null-object
case.
This avoids inventing an axis endpoint kind and an identity suffix, and lets
`P0-W3b` claim the angle capability for the forms the graph carries while the
face–axis form is recorded as a derivation. Owner decision; the doc change lands
with `P0-W3b`.

#### MC-88 — the CadQuery selector result is P0 and P1 at once, and an implicit selector has no storable expression

[`graph-content.md` §2](../requirements/graph-content.md#2-graph-entities)
marks the CadQuery selector result P1, and
[`capability-coverage.md`](../requirements/views/capability-coverage.md#p0-measurements-by-subject)
lists `selected_count` under "P1 rows are not listed." But the measurement table
in [`graph-content.md` §4](../requirements/graph-content.md#4-measurements)
gives `Count` over "Solid state, face, CadQuery selector result" priority P0.
[`graph-completeness.md` §5](pipeline/extraction/graph-completeness.md#5-measurement-completeness)
does not mark `selected_count` P1 either, so a P0 report would enforce it, while
`MustExtractCapability` omits it
([`validation.md`](pipeline/extraction/validation.md#the-must-extract-capability-set)).
The P0/P1 boundary of a CadQuery selector result is therefore three different
answers in three docs.

The attribute schema has a separate hole.
[`selectors.md`](pipeline/extraction/ast/features/selectors.md#ast-cadquery-selectors)
says `selector_expression` is string or null; an implicit `faces()` call has no
expression. [`graph-persistence.md`](pipeline/extraction/graph-persistence.md#cad-graph-entity-attributes)
declares `CadQuerySelectorResultAttributes.selector_expression` as `str`, and
the attribute rules forbid empty strings and sentinels
([§Attribute rules](pipeline/extraction/graph-persistence.md#attribute-rules)).
A P0 program using `faces()` without an argument therefore has no legal stored
value for the attribute.

The owner has to choose the priority of the CadQuery selector result and its
count, and the schema needs a null expression or a canonical non-empty text for
the implicit and `NearestToPointSelector` forms. If that result is P1, the
P0 `Count` row must name only the P0 subjects. The `02c` completeness row and
the must-extract set then agree.

**Recommendation:** Make the CadQuery selector result P1 for the first release:
keep `graph-content.md` §2 and `capability-coverage.md` as they are, drop the
CadQuery selector result from the P0 `Count` row, and leave `selected_count` out
of the P0 completeness and must-extract tables, so the three docs agree. In the
same schema revision make
`CadQuerySelectorResultAttributes.selector_expression` nullable, so an implicit
`faces()` or a `NearestToPointSelector` stores null instead of a sentinel the
attribute rules forbid. Owner decision; the schema change lands with the next
`02b`/`02c` revision in `P0-W3a`.

#### MC-89 — `feature_kind` and `solid_kind` presence on non-state-producing operations is contradictory

[`operations.md`](pipeline/extraction/ast/features/operations.md#ast-operations)
requires `feature_kind` and `solid_kind` when `is_state_producing` is true.
`MC-81` established the converse for `transformed`: because it produces no
solid state it carries neither field
([`solids.md`](pipeline/extraction/ast/features/solids.md#mapping)). But the
operation classification table gives `feature_kind` and `solid_kind` to
`newObject`, `add`, `tag`, and `toPending`
([`pipeline.md`](pipeline/extraction/ast/algorithm/pipeline.md#boolean-assembly-modifiers-transforms)),
all of which are `is_state_producing = no`; `solids.md` also lists `newObject`
and `add` in its solid mapping. No consumer reads those values: graph
construction creates a feature only for an operation that produces a solid
state
([`graph-construction.md`](pipeline/extraction/graph-construction.md#cad-graph-entity-construction)).
`tag` and `toPending` are modifiers that change no geometry.

Consequence: the AST document can carry an unvalidated field with no consumer,
and `transformed` is the only non-producing method with an explicit rule. Either
every operation that produces no solid state carries neither field, or the
fields are meaningful for some of them and their consumer and validation need
naming. This is technical, but it changes the `02a` document and the
conformance test, so it should be settled before the expression projection
lands.

**Recommendation:** Generalize the `transformed` rule: every operation with
`is_state_producing = no` carries neither `feature_kind` nor `solid_kind`, so
[`solids.md`](pipeline/extraction/ast/features/solids.md#mapping) drops
`newObject` and `add` from its solid mapping, and the operation table and the
`02a` conformance test assert the absence. `P0-W3a` carries it, before the
expression projection makes the fields load-bearing.

#### MC-93 — `Outward normal` and `Centroid coordinate` are listed as measurements but stored as an attribute and a derivation

[`graph-content.md` §4](../requirements/graph-content.md#4-measurements) lists
`Outward normal` (planar face) and `Centroid coordinate` (solid state, entity,
region) as P0 measurements. The storage catalog has no `outward_normal` or
`centroid_x` measurement type: the outward normal is
`FaceAttributes.outward_normal`, and the centroid coordinate is a component of
the stored `centroid` point
([`graph-persistence.md`](pipeline/extraction/graph-persistence.md#cad-graph-entity-attributes)
and its measurement catalog). Neither appears in the completeness measurement
table or the must-extract set
([`graph-completeness.md` §5](pipeline/extraction/graph-completeness.md#5-measurement-completeness),
[`validation.md`](pipeline/extraction/validation.md#the-must-extract-capability-set)).

Consequence: the requirement's measurement table has two rows with no
measurement identity, no completeness row, and no coverage cell. A clue that
reads the outward normal reads an attribute; a comparison of a centroid
coordinate reads a component, which is the same treatment the requirement
already gives the bounding-box center. The table should mark these as derived or
attribute reads, not stored measurements, so `03b` and `05` read one vocabulary.

**Recommendation:** Mark `Outward normal` and `Centroid coordinate` in
[`graph-content.md` §4](../requirements/graph-content.md#4-measurements) as an
attribute read and a derivation rather than stored measurements —
`FaceAttributes.outward_normal` and a component of the stored `centroid` point —
the way the bounding-box center is already treated, and keep them out of the
measurement coverage expectations. `03b` and `05` then read one vocabulary.
Technical; the doc change lands before `P0-W3b` claims the cells.

#### MC-92 — the verified extraction-graph oracle set cannot prove a must-extract cell and no release gate reads it

The `P0-W3b` pass condition is "every must-extract capability has a verified
oracle," and the plan says the set is "one program per must-extract capability
cell"
([`dataset-implementation-plan.md`](../../../plans/nov-21/dataset-implementation-plan.md#p0-w3b--completeness-and-oracle-calibration)).
The oracle contract has no cell unit: `expected` carries entities, relations,
measurements, and task-shape `capabilities`; `covers` names CAD graph entities,
relations, and measurements, not the
`relation:<kind>@<subject>-><object>` / `measurement:<kind>@<subject>` cell
identity ([`oracles/extraction-graph/README.md`](pipeline/testing/oracles/extraction-graph/README.md#45-covers)).
Schema version 1 also declares that it pins no provenance, pair rows, effects,
selectors, or point probes ([§10](pipeline/testing/oracles/extraction-graph/README.md#10-calibration-coverage)),
which include P0 must-extract cells (`measurement:distance@pair`,
`measurement:angle@pair`, `entity:point_probe`,
`measurement:probe_point@point_probe`).

The oracle is explicitly not a pipeline artifact, the generator never reads it,
and `05` has no oracle check
([`oracles/README.md`](pipeline/testing/oracles/README.md#what-an-oracle-is),
[`05-validate-and-export-release.md`](pipeline/05-validate-and-export-release.md)).
Consequence: a verified record can leave a P0 cell uncovered, and no check or
named review step fails the release.

The contract needs a coverage unit equal to the must-extract cell (a `cells`
list or a `covers` shape that includes subject and object), a schema extension
for pair, probe, effect, and selector records, and a named gate that proves
every cell has a `verified` record — either a committed oracle index read by
`05`, or a manual review step recorded in the manifest or review ledger. This is
the owner's release-gate decision.

**Recommendation:** Make the must-extract cell the coverage unit — a `cells` list
on the oracle, using `relation:<kind>@<subject>-><object>` and
`measurement:<kind>@<subject>` — extend the schema to pair, probe, effect, and
CadQuery selector records, and gate the release on a committed oracle index
(cell → oracle id → verification state) that `05` reads and fails on, rather
than a manual review step: an index is checkable and a review ledger is not.
Owner decision; `P0-W3b` carries it.

#### MC-90 — the absence ledger cannot account for unfetchable programs or completeness-derived capability rows

[`release-dataset-contract.md`](../requirements/release-dataset-contract.md#dataset-release-absence-ledger)
says the ledger covers "a rejected or unfetchable program," keys a program row
`program:<program_id>@<program_sha256>` with `program_sha256` "the failure
row's `input_sha256`," and copies `disposition` from the upstream failure row.
But [`failure-record.md`](failure-record.md#writers) lists no `01c` writer, and
[`01c`](pipeline/01c-fetch-program-pool.md#missing-ids) says a selected ID
missing from the pinned cache is a cache revision or integrity error, backfilled
from reserve, not a rejection. Such a program has no failure row, no
`program_sha256`, and no `input_sha256` to key on; `01c` records the missing ID
and the cache revision instead. A `01d` rejection's `input_sha256` is the
`raw_program_sha256`, not the normalized `program_sha256`, and it has no
`program_id` at all because `program_id` is `cadqaprog:<program_sha256>` and
normalization failed ([`01d-normalize-programs.md`](pipeline/01d-normalize-programs.md#identity-and-resume)),
so the identity is not uniform across stages either.

The completeness-derived row has a second gap. The ledger's `reason_code` and
`disposition` are null "when the absence comes from the completeness report,"
but the review gate blocks "a row whose upstream `disposition` is
`extractor_gap`"
([`05-validate-and-export-release.md`](pipeline/05-validate-and-export-release.md#review-gate)).
A completeness-derived row therefore has no disposition for that block to read,
and no rule maps `extraction:<cell>` to a `pipeline_stage` value.

Consequence: `05` cannot derive the expected key set or the blocking row for an
unfetchable program or a completeness-derived capability, so `P0-W3c`'s "every
absent subject has a row and a disposition" is not implementable.

The owner needs to decide whether `01c`'s missing IDs are absence rows or
integrity errors outside the ledger. For the rows that remain, the contract
needs the identity for a program without a normalized hash and an explicit
mapping from a `GraphCompletenessReport` disposition and cell to the ledger's
`pipeline_stage`, `reason_code`, and `disposition`.

**Recommendation:** Rule that `01c`'s missing IDs are integrity errors outside
the ledger — a backfill from reserve is not a rejection — so every program row
comes from a pipeline stage that rejected a program, keyed by the hash that
pipeline stage records (`raw_program_sha256` for `01d`, with `program_id` null).
For
completeness-derived rows, add the explicit mapping from
`(GraphCompletenessReport disposition, cell)` to the ledger's `pipeline_stage`,
`reason_code`, and `disposition`, with a non-null disposition so the review gate
can read it. Owner decision; `P0-W3c` carries it.

#### MC-94 — the rejection contact sheet and per-program oracle render have no artifact or tool

`P0-W3c` requires "the rejection contact sheet and the absence review"; every
absent program row "also gets an oracle render, its failure reason, and a
disposition"
([`dataset-implementation-plan.md`](../../../plans/nov-21/dataset-implementation-plan.md#p0-w3c--absence-rejection-and-residual-accounting)),
and the manual-verification protocol schedules "Pass 3 on the absence ledger,
rejection contact sheet, and residual sample"
([`manual-verification-protocol.md`](../../../plans/nov-21/manual-verification-protocol.md#additions-to-the-owner-verification-table)).

No such artifact or tool is contracted. The absence ledger has no render column
([`release-dataset-contract.md`](../requirements/release-dataset-contract.md#dataset-release-absence-ledger)),
the dataset browser's ledger views are read-only text, and the browser doc says
"There is no separate batch renderer, contact sheet, or per-task PNG"
([`dataset-browser.md`](devtools/dataset-browser.md)). The devtools README has
no contact-sheet or rejection-render tool ([`devtools/README.md`](devtools/README.md#tools)).
A program that was never fetched has no state to render, and `01c` records only
the missing ID and the cache revision
([`01c`](pipeline/01c-fetch-program-pool.md#missing-ids)).

The owner has to decide whether the contact sheet is a generated devtool
artifact (with a format, inputs, output path, and test contract) or whether the
browser's rendered task view is the oracle render (in which case the plan and
protocol drop the contact-sheet wording and the absence ledger states how a
program row is opened). As written, `P0-W3c` cannot be reviewed.

**Recommendation:** Make the contact sheet a generated devtool artifact:
`rejection_sheet.py` writes one page per absent program — its oracle render when
the program was fetched, its missing-ID and cache-revision record when it was not
— plus the failure reason and disposition, under
`runs/manual_verification/rejection-sheet/`, with a stated input set and a test
that every ledger row appears once. The browser keeps the read-only view. Owner
decision; `P0-W3c` carries it.

#### MC-91 — the residual sample tool and ledger have no operational contract

[`release-dataset-contract.md`](../requirements/release-dataset-contract.md#dataset-release-geometry-residual-ledger)
defines the ledger schema and the draw arithmetic, and
[`05`](pipeline/05-validate-and-export-release.md#review-gate) checks the ledger.
But `residual_sample.py` is only a `planned` tool in
[`devtools/README.md`](devtools/README.md#tools) and
[`file-trees.md`](file-trees.md); no document gives its command line, its
inputs (run directory, `01c` pool, graph parts, release table), how
`sample_seed` is chosen and recorded, where the ledger is written, or how the
CAD graph kernel-oracle differential is implemented and versioned. The
[differential's compared set](../requirements/release-dataset-contract.md#dataset-release-geometry-residual-ledger)
is named, but there is no implementation contract, no rule for what
`differential_version` names, and no test that a change to the compared set
changes it.

The ledger also requires `release_id`, and `release_id` is defined only in the
`05`/release contract. The sampler has no documented way to compute it before
`05` writes the release, so the tool cannot fill the column from a release that
does not exist yet.

No test contract covers the draw, the cycle of the seed, the differential, or
the `release_id` agreement. `P0-W3c` depends on the tool, so the tool cannot be
implemented or tested from the docs.

The contract needs a `devtools/residual-sample.md` (or a step doc) with the CLI,
inputs, seed derivation, output path, differential definition and version, and
the release-identity helper it shares with `05`, plus a test doc for the
sampling and differential. The seed and the release-id derivation are the
owner's decision; the rest is technical.

**Recommendation:** Write `devtools/residual-sample.md` with the CLI, the inputs
(run directory, `01c` pool, graph parts, release table), the deterministic
`sample_seed` derivation recorded in the ledger, the output path, the
differential definition and the rule that names `differential_version`, and the
`release_id` helper it shares with `05`; add its test doc for the draw, the seed
cycle, the differential, and the id agreement. The seed derivation and the
helper's placement are the owner's decision; the rest is technical. `P0-W3c`
carries it.

#### MC-96 — The P0-W4b fact vocabulary is named but not written

[`TG-13`](pipeline/03-task-generation/decisions.md#tg-13--the-m2-fact-vocabulary-is-closed-and-its-thresholds-are-midpoints)
closes the `P0-W4a` fact vocabulary and says `P0-W4b` extends it with comparison,
measured-angle relation, provenance, and the direction, measured-value, and
earlier-clue reference conditions. The extension has no contract:
[`a-construction.md#fact-vocabulary`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#fact-vocabulary)
lists only the four `P0-W4a` fact kinds and says a later extension is a new
`constructor_version` and a new decision.

`P0-W4b` therefore has no table for:

- the comparison fact and its reference condition;
- the measured-angle relation fact;
- the provenance fact and its expression (also `MC-99`);
- the direction, measured-value, and earlier-clue reference conditions that
  `DS-REQ-31` makes P0
  ([`DS-REQ-31`](../requirements/decisions.md#ds-req-31--a-clue-reference-states-one-condition));
- the threshold rule for a measured reference and for an angle;
- the prompt label or template that makes each new fact renderable.

**Recommendation:** Add a `TG-14` decision and a `P0-W4b` fact-vocabulary table
with one row per fact kind: clue type, predicate, reference condition, threshold
rule, and the `prompts.yaml` label/template that renders it. The table must cover
the `DS-REQ-31` reference conditions; aggregation stays P1.

#### MC-97 — Multiple choice has no identity representation, no >7 selection rule, and no typed facts

The pool entry is `Candidate AnswerValue`, and `AnswerValue` has only
`label | number | integer | boolean | point | bounding_box | structured`
([`03-task-generation.md`](pipeline/streamlined/models/03-task-generation.md)).
There is no entity or entity-descriptor answer variant. An `Identity` answer is an entity, so an
identity option cannot be represented in the pool. The `03b` definition record also stores
`DistinguishingFacts []string`, while
[`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#multiple-choice-choices)
says the facts are graph facts, not free text.

The pool checks say five to seven entries, “seven is the goal,” and the pool is
ordered by a stable hash of `(task_id, candidate)`. There is no rule for which
seven distinct candidates are kept when the penultimate set has more than seven.
`04` renders `dataset.choice.description` from a `description: text` placeholder,
but no contract maps a typed fact to that text
([`prompt-templates.md`](prompt-templates.md#6-templates-and-selection)).

**Recommendation:** Add a typed choice-candidate union or an entity or entity-descriptor
`AnswerValue` variant; make `distinguishing_facts` a typed fact union; define the
selection rule for more than seven real options; and define the `04` mapping
from a fact to the choice description. The `candidate`/`gold_answer` sentence is
corrected in `MC-108`; the identity type remains the blocker.

#### MC-98 — A pair answer does not record which clue's reference set it reads

[`b-answer-semantics.md#answer-resolver`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-resolver)
says `reference_set` is “the bound reference of the task’s clue.” A task can have
several clues, each with its own reference set. `TaskDefinition` has no
`reference_clue_id`, no `answer_reference`, and no other field that names the
clue the answer read. `answer_parameter` is null for a pair answer, and
`answer_evidence.evidence_refs` names graph references, not the clue identity.

The test contract already assumes the field:
[`test_03b_distance_reads_the_clue_reference`](pipeline/testing/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md)
names a three-face set and the nearest member, but the definition cannot say
which clue bound that set. The edge–edge pair limitation is separate and remains
`02c` Q1.

**Recommendation:** Add a typed `reference_clue_id` (or `answer_reference`) to
`TaskDefinition`, include it in `definition_sha256`, and define a `03b` failure
reason for a pair answer whose definition has no bound reference. The resolver
reads that clue's bound set; the release does not need the full set.

#### MC-99 — A provenance clue carries a graph entity ID that `04` cannot render

`ProvenanceCheck` is `OperationID *string` or `ProfileID *string`
([`03-task-generation.md`](pipeline/streamlined/models/03-task-generation.md)).
`04` renders the prompt from the `TaskDefinition` and does not carry the graph,
but the provenance templates need an `operation_label` or `profile_label`
([`prompts.yaml`](../../../generator/config/prompts.yaml), `dataset.clue.provenance.*`).
Nothing maps an ID to a label.

The same field makes the definition depend on a graph entity ID. A clue binding
records its expression, not its members, so a definition’s identity does not
depend on which entity IDs a graph happened to contain. `BindingRef.Provenance`
has the same problem if a filtered reference ever names an operation.

**Recommendation:** Store a typed operation or CadQuery profile expression — method,
argument, program position, or CadQuery profile kind — and render from that. No
provenance clue should store an operation or profile graph ID.

#### MC-100 — The construction scope constants and the yield metric have no home

[`a-construction.md#cost-budget`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#cost-budget)
says the four construction constants are measured once, recorded with the
distribution that produced them, and read by construction rather than recomputed
per run. No config file, manifest field, or policy document holds them;
`generator/config/` has only `balance.yaml`, `release-checks.yaml`,
`tolerance.yaml`, and `prompts.yaml`. The graph and probe constants share the
`ImplementationScope` record proposed in `MC-84`; this entry adds the four
construction constants and the yield metric to the same record.

`P0-W4b` says the limits are “measured and either confirmed or replaced,” and
that “yield per program” is measured on 50–100 real graphs. No document defines
the yield numerator/denominator (accepted definitions per program, per step, or
per attempt) or the report artifact; the plan names a “yield report” and
[`manual-verification-protocol.md`](../../../plans/nov-21/manual-verification-protocol.md#pass-3--batch-tour)
names a batch field, but neither is a contract.

**Recommendation:** Add one scope-constants input (a `scope-constants.yaml` or
run-manifest fields) carrying `implementation_scope`, the measured constants, the
distribution/hash that produced them, and the reader. Define yield as accepted
definitions per program (and per family and step count) over the stated sample,
plus attempts per accepted task, and name the report location.

#### MC-101 — The P0-W4a owner-review artifact does not exist

The plan says the owner reviews “a dataset browser sample” at `P0-W4a`
([`dataset-implementation-plan.md`](../../../plans/nov-21/dataset-implementation-plan.md#owner-verification-points)).
The browser requires `--release` or `--oracles`; `--definitions` only supplies
the ledger key
([`dataset-browser.md`](devtools/dataset-browser.md#invocation)). At `P0-W4a`
there is no release, and the plan’s P0-W2 scope table says `03a` emits a
one-cell plan until `P0-W5`, so the dataset generator cannot produce a multi-cell sample.

**Recommendation:** Add a definitions-only browser input (the `03b` parts plus
the task review ledger) or define a `P0-W4a` proto-release built from a committed
test plan. Specify the 15–30 selection — which real graphs, which clue types and
answer meanings — and record the verdict in the task review ledger.

#### MC-102 — The M2 golden-record set is not enumerated and only one record exists

`P0-W4a` requires “Golden records per M2 task shape.” The only record is
[`box-with-hole`](pipeline/testing/golden/README.md#7-the-first-record-box-with-hole),
an edge/length task. The milestone now covers `solid_state`, `face`, and `edge`
targets with `volume`, `area`, and `length` answers, so the face/area and
solid-state/volume records are missing. The task-construction oracles are a
different format and do not substitute for the golden record that pins the
constructor output.

**Recommendation:** Enumerate the M2 golden-record set (one per target/answer
pair or per fact kind, as the contract chooses) and commit the records, or record
a scope cut. Update the golden-record test to discover and compare every record,
not only `box-with-hole`.

#### MC-103 — The P0-W4a test inventory is not implemented

The canonical test contract names tests that the branch does not implement:
`test_03b_probe_deficit`, `test_03b_answer_projection_once`,
`test_03b_clue_capability`, and `test_03b_construction_budget_exhausted`
([`testing/03b/a-construction.md`](pipeline/testing/03-task-generation/03b-construct-task-definitions/a-construction.md)).
`test_03b_target_ambiguity` is now implemented and the property test is in the
contract (`MC-109`/`MC-110`), but the rest remain a gap. The known red
`Test03bGoldenRecordContract` is different: it waits on the `02b` CadQuery selector
capture in `P0-W3a`, as the plan records.

**Recommendation:** Implement the named tests or record why a test is covered by
another one and rename it in the contract. Keep the contract’s test names stable
so a skipped rule is visible.

#### MC-104 — The Position answer parameter has no `position_point` variant

`AnswerParameter` carries `point` or `category`
([`03-task-generation.md`](pipeline/streamlined/models/03-task-generation.md)).
The oracle schema already uses `parameter_kind: position_point` with
`point_kind: face_centroid`
([`box-with-hole-top-face-centroid.json`](pipeline/testing/oracles/task-construction/box-with-hole-top-face-centroid.json)),
and the oracle README explains why the coordinates cannot be the parameter
([`#4-answer-parameters`](pipeline/testing/oracles/task-construction/README.md#4-answer-parameters)).
The `03b` field table says “the point for a position,” which reads as the
coordinates and would render the answer into the prompt.

**Recommendation:** Add a `position_point` variant (or a declared-point variant:
face centroid, edge midpoint, vertex point, region centroid, solid-state
centroid) to `AnswerParameter`, include it in `definition_sha256`, and render
the question from it. This is required for the P0 `Position` meaning.

## P1

### Product (P1)

None.

### Technical (P1)

None. `MC-22` closed in the 2026-11-25 geometry-required pass and `MC-49`
closed in the 2026-11-25 benchmark-program-set pass.

## Closed in the 2026-11-28 P0-W4 audit

- `MC-105` — `TG-9` and `TG-10` now agree on the census. `03a` stores the
  per-program census in `TaskQuotaPlan.program_census`; `03b` reads its program's
  entry instead of deriving it again. The decision is
  [`TG-9`](pipeline/03-task-generation/decisions.md#tg-9--the-capability-census-is-derived-not-emitted)
  and the reader table in
  [`program-capability-census.md`](pipeline/03-task-generation/algorithm/program-capability-census.md).
- `MC-106` — the `P0-W4a` fact vocabulary is back inside the requirements. `TG-13`
  no longer puts aggregation in `P0-W4b`; aggregation is P1. The vocabulary no
  longer lists `edge_curve_kind` (a face-only categorical feature is P0), and it
  emits a categorical value only when `prompts.yaml` has a label, so `other` is
  not a fact. Relation facts are limited to `adjacent_to` between faces and
  `has_edge` with the target edge on the contained side; `has_face` and
  `has_vertex` have no P0 prompt phrase and are not in the vocabulary.
  `graph.go` and `facts.go` carry the same restriction.
- `MC-107` — the `03b-M2`/`03b-M3` milestone text in
  [`03b-task-construction-design.md`](../../../plans/nov-19/03b-task-construction-design.md#milestones)
  now matches the plan: M2 is `solid_state`/`face`/`edge` × `volume`/`area`/`length`,
  and M3 is the remaining P0 vocabulary with aggregation at P1. The remaining M2
  record set is `MC-102`.
- `MC-108` — two answer-identity sentences are corrected.
  [`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#multiple-choice-choices)
  now says `candidate` is the answer value in its native representation and
  `gold_answer` is the label; it no longer says the candidate is in the same
  representation as `gold_answer`. [`c-definition-identity.md`](pipeline/03-task-generation/03b-construct-task-definitions/c-definition-identity.md#three-hashes)
  now says `task_id` clears the clue result and `definition_sha256` covers it, so
  a graph rebuild keeps the `task_id` and appends a superseding definition
  revision.
- `MC-109` — a direct binding that resolves to more than one entity is rejected as
  `target_binding_unambiguous`, not `no_cover`. The rule is in
  `construction.go::constructWitness` and `Test03bTargetAmbiguity` pins it.
- `MC-110` — the property test is in the canonical test contract:
  [`test_03b_property_over_constructed_definitions`](pipeline/testing/03-task-generation/03b-construct-task-definitions/a-construction.md)
  asserts answer uniqueness, strict narrowing, and clue truth over the final
  answer-equivalent set. `Test03bPropertyOverConstructedDefinitions` implements
  it.

## Closed in the 2026-11-27 failure-order pass

- `MC-80` — one program produces one failure, and the reported reason is the
  first check that fires. `02a` runs the whole-module checks (`syntax`, `import`,
  `missing_result`) before the statement walk, stops at the first failing
  statement, and runs AST ID and reference validation last; a statement's
  position decides between statements. The rule is
  [`pipeline.md#failure-order`](pipeline/extraction/ast/algorithm/pipeline.md#failure-order),
  [`validation.md`](pipeline/extraction/validation.md#failure-precedence) no
  longer ranks reasons across statements, and `test_02a_failure_precedence` is
  implemented.

## Closed in the 2026-11-27 `02a`-conformance pass

- `MC-81` — `transformed` is operation kind `workplane`, not `transform`. The
  allowlist row now matches
  [`pipeline.md`](pipeline/extraction/ast/algorithm/pipeline.md#constructors-and-workplanes),
  [`method-signatures.md`](pipeline/extraction/ast/algorithm/method-signatures.md),
  and the runtime workplane rule; `transformed` leaves the `SolidKind` transform
  mapping in
  [`solids.md`](pipeline/extraction/ast/features/solids.md#mapping) because it
  produces no solid state, so it carries neither `feature_kind` nor `solid_kind`.
  The method stays deferred in `02a` until its argument expressions are
  projected.

## Closed in the 2026-11-27 AST-document pass

- `MC-77` — the AST extraction result is one `ast_program` row with a canonical
  `ast_json` document (`EX-27`). The document carries operations, aliases,
  workplanes, profiles, paths, selectors, and inline expression trees; the
  recursive `AstExpression` is a JSON member, not a Parquet struct. The child
  tables and `ast_failures` are gone; a rejection is a row with
  `ast_status = failure` and no document. The contract is
  [`ast-schema.md`](pipeline/extraction/ast-schema.md) and
  [`artifacts.md`](pipeline/extraction/artifacts.md#02a-ast-extraction-table);
  `ast_schema_version` is `cadqa-ast-v2`.
- `MC-78` — the AST result carries `import_alias`, not an `imports` list. The
  step doc, the typed model, and the test contract agree, and `CadQueryImport`
  is removed.
- `MC-79` — with no AST child tables, the program columns live once on
  `ast_program`; the common-column claim has no child-table subject.

## Closed in the 2026-11-27 answer-freedom pass

- `MC-83` — the answer-freedom check had no boundary around the program text.
  [`prompt-content.md`](../requirements/prompt-content.md#1-prompt-parts) says
  "the prompt does not contain the answer", and the prompt is defined as the
  frame line, the program text, the question, the clues, and the choices, so a
  literal reading made the program text part of the checked region. `05` searched
  the whole prompt, and a volume task with answer `0` was blocked because the
  program contains `moveTo(0, 0)`.
  **Decision: the checked region is the authored prose.** The program text is
  input the LLM model must reason about, and an answer value that is one of its
  literals is not a leak; the choice list is answer data, and listing the gold
  answer among the choices is the task, with `choice_pool_valid` as its own
  check. The rule is in
  [`05` validate and export release §Scope](pipeline/05-validate-and-export-release.md#scope):
  the prompt minus the fenced program block and minus the lines the choice list
  contributes, which leaves the frame line, the question, and the clues. A label
  answer is compared by the answer value behind the label, because a label is an
  index into the choice list and can never be unique in the text.
  `test_05_answer_freedom` pins the boundary: a literal in the program passes,
  the same value in the question or a clue blocks, an answer of `12` does not
  match a `120`, and a prompt with no fence is checked whole.

## Closed in the 2026-11-27 clear-case-margin pass

- `MC-82` — the clear-case margin had no owning stage. `graph-content.md` §4.2
  says a task built on a below-margin predicate is rejected and names a cut
  tangent to a face as the case it catches; the fixtures README placed that
  program in the rejection set with the assertion in `02c`; `02c` has no margin
  rule, and `03b`'s validity table already carried `predicate_margin`.
  **Decision: the margin is a construction rule, owned by `03b`.** The rule is
  now written out at
  [`03b`/`a-construction.md` §Clear-case margin](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#clear-case-margin):
  the two bands, the entity size `d` each predicate uses, the zero-tolerance and
  threshold cases, and that an undecided predicate fails `predicate_margin` with
  `by_design` rather than rejecting the program. `02c` keeps emitting the pair
  with its tolerance, so the graph does not hide the fact.
  The tangent-cut rejection fixture is **withdrawn**, not moved: four tangent-cut
  programs pass `01d` to `05` unchanged, and the tangent bore's pairs are exactly
  decided while its geometry is wrong (half the cylinder is cut and a spurious
  mid-plane face appears). The margin has nothing to reject in that program, so a
  fixture asserting `predicate_margin` on it would be a promise the constructor
  cannot keep. The check is tested with constructed relation rows instead, as
  [`test_03b_predicate_margin`](pipeline/testing/03-task-generation/03b-construct-task-definitions/a-construction.md)
  names, and the fixtures README records why the program is not there.

## Closed in the 2026-11-27 row-identity pass

- `MC-75` — `03b` and `04` did not implement `DS-ADR-07`. The run contract now
  states the supersede rule, and `03b`/`04` resume per `task_id`: an accepted
  `definition_sha256` (or `04` row content hash) is skipped, a changed one is
  appended as a new revision part, and the parts are never rewritten. A part's
  `cadqa.artifact_identity_sha256` is the hash of its sorted `(unit_key, content
  identity)` pairs, and `05` deduplicates the union by `task_id` with the latest
  sequence winning. The contract is
  [`run-contract.md` §6](run-contract.md#content-identity-and-assignment) and
  [§7](run-contract.md#7-resume); the decision is `DS-ADR-07`.

## Closed in the 2026-11-27 exit-code pass

- `MC-76` — a `run_id` mismatch had exit 1 in §2, §7 step 3, and the code-1 row
  of §9.4, exit 2 in the CLI section and the code-2 row, and the promised
  field-level diagnostic did not exist. The contract now has one failure code:
  a malformed invocation and a blocked run both exit **1**, an interrupt exits
  130, and a usage error writes a `usage:` prefix to stderr. The same rule
  governs a `--run-dir` naming another run, so §2, §7 step 3, §9.1, §9.4, and
  `test_run_contract_run_directory_allocation` agree. The
  mismatch message now comes from `shared.RunIdentityDifference`, which compares
  the requested and stored identities field by field and names the first
  difference as a dotted path, so `test_run_contract_manifest_mismatch` is
  implementable and implemented.

## Closed in the 2026-11-27 W2-scope pass

- `MC-71` — the P0-W2 `05` check set is written as the `skeleton` validation
  mode in `05`: table validation, failure reconciliation, and
  `graph_completeness` are enforced; the check file may list no checks; the
  support table and the three review ledgers are not read and their manifest
  hashes are null. The `full` validation mode adds the check suite, support table, and
  review gate. The transfer overlap and the benchmark set move to P1
  (`DS-ADR-19`), so no P0 run needs `--external-benchmark`. The W2 end-to-end
  test names the skeleton check set. The dataset browser and `05` share the task
  review ledger path `<run_dir>/05-validate-and-export-release/review-ledger.parquet`,
  exposed as `--review-ledger`; `--residual-ledger` is the matching residual
  path.
- `MC-74` — `ReleaseTable` is `[]ReleaseRow` with no `release_id` column;
  `PolicyFiles.Tolerance` is a hash-only `TolerancePolicyFileRef`;
  `ExecutionEnvironment` no longer carries `environment_id`, which the runtime
  schema derives from the environment class; and `TaskReviewLedgerRow`,
  `AbsenceLedgerRow`, and `ResidualLedgerRow` are declared in the `05` models.
  `DS-ADR-16`'s P0 check is superseded by `DS-ADR-19`.

## Closed in the 2026-11-27 P0-W2 test-contract pass

- `MC-68` — the W2 end-to-end test asserts the one-step volume row against the
  graph measurement and does not compare a golden record; golden records start at
  `03b-M2`. The stale `answer.tolerance` sentence was corrected, and the record's
  `answer_unit` was removed with the unit column.
- `MC-69` — the W2 chain runs on the committed three-row pipeline fixture pool
  from `testing/fixtures/pipeline-pool.json`, with the small-run
  `SelectionPolicy` named in the test doc. Box-with-hole is a direct
  `02c`/oracle test program, not a chain input.
- `MC-72` — the release has no `answer_unit` column; the answer identity is
  `(answer_format, answer_meaning, gold_answer)`, and no prompt renders a unit.
  The dead `label.unit` table was removed.

## Closed in the 2026-11-27 pair-answer oracle pass

- `MC-73` — pair answers have one shape. The oracles README now names the clue's
  bound reference set as the pair endpoint and lists three answer-parameter
  variants: membership point, position point, and topology category. The oracle
  schema rejects `distance_reference` and `angle_reference` and requires a
  reference-binding clue for a `Distance` or `Angle` answer.
  `box-top-bottom-distance` and `box-top-front-angle` were rebuilt with a null
  answer parameter and a clue-bound reference; the angle record also satisfies
  `DS-REQ-34` on the box-with-hole program. The contract is
  [`task-structure.md`](../requirements/task-structure.md#9-resolved-questions)
  §9 Q3 and the [`b-answer-semantics.md`](pipeline/03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-resolver)
  answer resolver.

## Closed in the 2026-11-27 pair-distance pass

- `MC-67` — `distance` declares its endpoint entity kinds and has a producer.
  [`graph-content.md`](../requirements/graph-content.md) §4.1 declares a face and
  an edge, and because a reference class is always a face class the emitted rows
  are face–face and face–edge; an edge–edge pair needs an edge reference class,
  which P0 does not have (`02c` Q1). `02b` captures the dense set while the state
  and CadQuery are in hand, written as `runtime_pair_distances`
  ([`02b-execute-cadquery.md`](pipeline/02b-execute-cadquery.md#pair-distances),
  [`runtime-schema.md`](pipeline/extraction/runtime-schema.md#runtime_pair_distances),
  `runtime_schema_version` v2), and `02c` copies each row as a measured `distance`
  measurement with the kernel name as its evidence rule. The cost is measured
  rather than argued: the full emitted set is 38.5 ms at the median, 185 ms at
  p90, and 811 ms at the worst of 40 sampled programs, against the 30-second
  child limit, and the specialized extrema classes are 20–3,000 times faster per
  pair than the generic dispatcher (`EX-25`). The consumer the entry did not name
  was also missing: no P0 binding joined the target to a second entity.
  `task-structure.md` §9 Q3 resolves it — a clue binds its reference set, a pair
  answer reads the nearest member, and no task narrows a second set.

## Closed in the 2026-11-27 review-ledger pass

- `MC-64` — the review gate has three ledgers. The dataset release task review
  ledger is the sampled matrix in the
  [`05` review gate](pipeline/05-validate-and-export-release.md#review-gate),
  recorded through the one human review frontend, the
  [dataset browser](devtools/dataset-browser.md). The dataset release absence
  ledger is exhaustive over every upstream absence: one derived row per absent
  program, capability, or capacity, keyed
  `(pipeline_stage, subject_kind, subject_identity)`, with the upstream
  `FailureDisposition` and its evidence; it carries no human verdict. The
  dataset release geometry residual ledger is a uniform draw from the pinned
  dataset release program pool,
  `min(pool_size, 300)` programs at `bound_p = 0.01` and 95% confidence, each run
  through the CAD graph kernel-oracle differential; any mismatch blocks. `05`
  derives the expected absence key set from the failure partitions, the
  `GraphCompletenessReport` set, and the deficit ledger, and blocks on a missing
  row or an `extractor_gap`; it blocks a short geometry residual-defect sample or
  any mismatch. The manifest records `review_ledger_sha256`,
  `absence_ledger_sha256`, and `residual_ledger_sha256`, and the three ledgers
  are internal control documents. `residual_sample.py` writes the residual
  ledger and `05` writes the absence ledger.

## Closed in the 2026-11-25 failure-disposition pass

- `MC-65` — a rejection carries a typed `FailureDisposition` in
  [`failure-record.md`](failure-record.md#failure-disposition): `by_design` is a
  rejection the contract intends at the declared scope, `corpus_defect` is
  invalid CadQuery program or a runtime result the contract excludes, and
  `extractor_gap` is a supported construct a pipeline stage failed to capture.
  Every rejecting pipeline stage's closed reason set names the disposition its
  reasons carry:
  `01d` in [`01d-normalize-programs.md`](pipeline/01d-normalize-programs.md#failures),
  `02a`/`02b`/`02c` in
  [`extraction/validation.md`](pipeline/extraction/validation.md#ast-validation)
  and [`02c-build-cad-graph.md`](pipeline/02c-build-cad-graph.md#failure-boundary),
  `03b` in
  [`a-construction.md`](pipeline/03-task-generation/03b-construct-task-definitions/a-construction.md#failure-reasons),
  and `05` in
  [`05-validate-and-export-release.md`](pipeline/05-validate-and-export-release.md#failure-record).
  The disposition is a function of `(pipeline_stage, reason_code)`, so it stays
  out of the dedupe key and the merge requires it to agree. `05` counts by
  disposition during reconciliation and aggregation, and the Go `FailureRecord`
  struct, validation, merge comparison, and Parquet round trip carry the column.
  The decision is `DS-ADR-17`.

## Closed in the 2026-11-25 extraction-capability-coverage pass

- `MC-66` — the must-extract capability set is `MustExtractCapability` in
  [`extraction/validation.md`](pipeline/extraction/validation.md#the-must-extract-capability-set):
  the closed P0 set of entity, relation, and measurement cells, taken from the P0
  marks of the completeness tables and never from the census. A cell is covered
  when at least one accepted program's `GraphCompletenessReport` carries it with
  `actual_count > 0`, and the report row identity is the cell identity.
  `extraction_capability_coverage` is an enforced release-scope `set_equal` check
  in [`release-checks.yaml`](../../../generator/config/release-checks.yaml) over the declared set
  and the realized declared cells; a miss blocks the export
  ([`release-checks.md`](pipeline/05-validate-and-export-release/release-checks.md#extraction-capability-coverage)).
  The census and `capability_deficit` stay a quota-planning tool. The decision is
  `EX-24`, and the support-table derivation now says that
  `no_valid_construction` does not distinguish a grammar limit from a capability
  no fixture graph carries.

## Closed in the 2026-11-25 benchmark-program-set pass

- `MC-49` — the external benchmark program set is an artifact in
  [`artifacts.md`](artifacts.md), written by the release author and identified by
  benchmark name, revision, split, normalization version, and file hash. Its
  typed declaration is `ExternalBenchmarkProgramSet` in
  [`05` validate and export release](pipeline/streamlined/models/05-validate-and-export-release.md#externalbenchmarkprogramset-parquet).
  `05` validates it against the run manifest's `external_benchmark` and blocks
  the P1 exact-text overlap; the P0 part of this rule is superseded by
  `DS-ADR-19`. The P1 same-CAD-model comparison is a graph-reading
  audit over the same set. The release manifest records the identity, revision,
  split, and hash as validation provenance excluded from `release_id`. The
  decision is `DS-ADR-16`.

## Closed in the 2026-11-25 shortcut-resistance pass

- `MC-63` — R-5 is re-scoped to P1 and measured by a `03b` quality gate, not a
  release check. `shortcut_resistance` resolves the answer dependency chain from
  the CAD graph, records the operation count and topology flag, and rejects a
  shape-required definition whose chain is below `dependency_operation_min` with
  no topology dependency. An unresolved chain is `unknown` and also rejects. The
  quality gate stores no chain, adds no `TaskDefinition` or release column, and does not
  build a symbolic CAD engine. The P0 release makes no R-5 claim; the Phase 2
  baseline measures the LLM-model consequence. `P1-W5` owns the implementation; the
  requirement is [`requirements/shortcut-resistance.md`](../requirements/shortcut-resistance.md)
  and the worked examples are
  [`requirements/views/shortcut-resistance.md`](../requirements/views/shortcut-resistance.md).

## Closed in the 2026-11-25 geometry-required pass

- `MC-22` — `geometry_required` is "at least one task reasoning step (a task
  clue step or the task answer step) depends on the built shape". The clue-only
  definition was false for a 0-clue 1-step task, contradicting the accepted
  `box-volume` and `box-membership-inside` records. `R-4` is restated the same
  way. `03b` derives the flag from `answer_meaning` and `clue_type`: an answer
  step reads the built shape for every meaning except `Identity` and
  `CadQuery workplane state`, and a clue step reads it for every clue type
  except `provenance`.
  `geometry_required_recorded` checks the stored flag against that derivation.
  The 95% floor is executable: `built_shape_share_floor` selects `value: true`,
  and the policy schema now defines `value` and `minimum_value`; the sibling
  `steps_three_or_more_share` selects `minimum_value: 3`. `box-volume` stays true
  under this dependency rule; shortcut resistance is R-5 and is measured by the
  baseline report, not by this field.

## Closed in the 2026-11-25 pair-emission pass

- `MC-50` — a reference is a set, and pair emission emits every member of a
  reference class up to one bound. `DS-REQ-37` states the rule:
  `graph-content.md` §4.1 splits pair kinds into sparse (every true pair, no
  reference restriction) and dense (each reference class within
  `max_anchor_class_size`), emits a class whole or not at all, and records the
  constant as a reference-vocabulary bound measured from the pool, provisionally
  8. `named entity` is retired in favour of **reference class**. `BindingRef`
  carries the set expression — category, the one condition the phrase names, the
  reduction form, the aggregation, and the state scope — and not a resolved
  entity, so a definition's identity does not depend on the graph's entities. The
  same pass marks `DS-ADR-04`'s graph size figures stale, requires dictionary
  encoding on the endpoint columns, fixes the pair-row sort order, and records
  the per-program assembly representation as `DS-ADR-14`.

## Closed in the 2026-11-21 run-contract pass

- `MC-29` — the run-level execution contract is
  [`run-contract.md`](run-contract.md). A run is one durable directory with a
  `run.json` manifest: `run_id`, generator and component versions, policy file
  hashes, and the run-level `TolerancePolicy`. New runs are allocated as
  `<runs_root>/run<NNNN>`; the number is local and excluded from `run_id`, and
  `generator list` reads the manifests in order. Each pipeline stage commits
  immutable Parquet parts as units complete; the part is the unit's completion
  marker, and resume reads the committed parts and skips completed units. Bulk
  state is Parquet; JSON is limited to the run manifest, pipeline stage
  completion markers, the deficit ledger, and other small or rare control
  documents. A unit is flushed when it completes, or at most every 30 seconds,
  asynchronously through one writer per pipeline stage. The contract also defines
  the shared cache, the run lock, the command-line interface, the exit codes, and
  partial-run cleanup. The run manifest and pipeline stage completion markers
  are rows in [`artifacts.md`](artifacts.md); the contract is its own document
  because it is larger than the artifact table, and `artifacts.md` keeps the
  ownership and format rows.

## Closed in the 2026-11-20 streamlined pass

- `MC-20` — `03a` allocate task quotas counts one program per `program_id`. When
  two selection rows share a `program_id`, the row with the lexicographically
  smallest `source_id` is used and its family is the program's family; the other
  row is excluded from the plan and the conflict is recorded. `01b` still keeps
  both rows for collection accounting, and one `program_id` now produces one
  family and one set of `task_id` values.
- `MC-18` — the post-execution program floor is data. `03a` records a
  `capacity_deficit` with detail `program_floor_short` when
  `usable_program_count` is below `policy.usable_floor`; `03c` promotes reserve
  programs through the slow loop, and an exhausted reserve records an
  `AcceptedMiss` that the `programs_min` check turns into a blocked export.

## Closed or merged in the 2026-11-20 pass

- `MC-41` — the construction test contract is
  `pipeline/testing/03-task-generation/03b-construct-task-definitions/README.md`: a definition tier that re-evaluates
  every validity rule the definition decides, a graph tier for pair emission,
  point probes, and the clear-case margin, and an end-to-end tier that constructs
  the golden record and compares its counts against the graph. `03b` now names
  every validity rule and owns its failure reason set, so a skipped rule is a
  visible defect rather than an absent check. Rejection fixtures are kept apart
  from coverage fixtures, so a degenerate program cannot make a support-table
  cell look supported.
- `MC-15` — multiple choice is checked against a named list of nine P0 rules and
  one P2 rule. `choice_pool` is typed and labeled at construction, so a label is
  a position and `gold_answer` is a label before the definition is hashed. The
  release table carries a `choices` column of label and answer value, so `05`
  rechecks the pool without parsing the prompt, and a label counts by the answer
  value it denotes. It absorbs `MC-24`.
- `MC-42` — the golden record is a versioned JSON file per task, defined in
  `pipeline/testing/golden/README.md` with the program, construction input,
  task description, canonical clue sequence, answer, and evidence. The first
  record is `pipeline/testing/golden/box-with-hole.json`; the `03b` Go test
  validates the format (`missing` until the constructor lands). The box-with-hole
  chain is three steps, not the plan's four: the BRep seam edge changes the
  counts, and the plan's comparison is redundant.
- `MC-11` — `04` takes `NormalizedProgram` and `RenderConfig` (the validated
  `PromptTemplateSet` plus the release `RenderSeed`). The task render seed is
  derived from the release seed and `task_id`, and the manifest records the
  release seed with the template version and file hash.
- `MC-26` — release contract section 7 is a field table with `release_id`,
  `generator_version`, `upstream_dataset_version`, the external-manifest hash,
  and the benchmark identity fields; `release_id` is `cadqarel:<sha256>` over the
  release inputs, with `release_table_sha256` kept separately for byte integrity.
  Section 8 is the dataset card
  outline, including the answer conventions. `05` owns both and writes the card
  from the manifest. The benchmark program set the fields name is `MC-49`.
- `MC-12` — `04` render prompt and choices owns the projection, and the release
  contract carries one `Carries` row per column. Answer text is copied, never
  re-serialized; `clue_types` comes from `clue_reduction_form_profile`;
  `prompt_sha256` is over the `prompt` UTF-8 bytes; `answer_sha256` is copied and
  not recomputed. `answer_schema_version` is now a `TaskDefinition` field, which
  `answer_sha256` already hashed.
- `MC-25` — `prompts.yaml` and its schema are written in `prompt-templates.md`;
  the Go `04` loader test validates the file (`missing` until `04` lands, and
  there is no Python prompt-template contract). The file carries template
  IDs, typed placeholders, and label tables in one `dataset` namespace; evaluation
  prompts are harness-owned and outside this file. `04` rejects a missing, extra,
  or untyped placeholder.
- `MC-13` — `05-validate-and-export-release/release-checks.md` lists one check
  per requirement statement, with its scope, bound, and first-release
  disposition.
  A miss blocks export until the owner accepts it into `known_misses`; a bound
  that coverage makes impossible is `superseded` rather than a miss. The
  conditional release share is one implementation, called by `03a` and `05`.
- `MC-38` — the release table carries `clue_reduction_form_profile`, and
  `support/` carries five tables including `clue-reduction-form-by-step.json`.
  `04` copies it from the definition, and `05` reads it for clue reduction form
  coverage.
- `MC-46` — dissolved. The census is a typed function of the graph, not an
  artifact: `03a` derives it and stores the union per family in
  `family_profiles`, `03b` derives it per program, and `03c` reads the plan.
  `TG-9` supersedes the sentence in `TG-6` that says `02c` emits the census.
- `MC-44` — feasibility is the constructor's output over a committed coverage
  fixture set, not an abstraction of the grammar. The contract is written in
  `task-step-support.md`, and the structural and witness tiers are in
  `pipeline/testing/00-support-tables.md`. Fixtures are programs, so no Parquet
  enters the repository. The fixture programs and `support-table.json` are
  implementation artifacts and do not exist yet.
- `MC-14` — `failure-record.md` owns the row schema, the dedupe key, the merge,
  the order, the reconciliation rule, and the aggregation. The record is one
  partition per rejecting pipeline stage, merged by `05`.
- `MC-40` — `DeficitClass` is a closed set of seven classes in `03c` resolve
  deficits, `03a` records the allocation detail instead of a class, and the
  census decides between a capability and a capacity deficit. A probe deficit
  stays local to its state; a pair that is not emitted is not a class.
- `MC-37` — the definition fields are written: `state_scope`,
  `clue_reduction_form_profile`, `answer_parameter`, and `geometry_required` are
  fields; `answer_evidence` carries `answer_equivalent_set` and `point_probe`;
  `validity_record` is typed.
- `MC-09` — canonical JSON, three hash inputs, and the provenance block are
  written in `03b`, with `TG-3` recording why assignment is excluded from
  `definition_sha256`.
- `MC-16` — dissolved. The implementation-scope filter is the support-table
  derivation: it takes `implementation_scope` from the requirement marks, so a
  value above the release scope has no row and is neither planned nor accepted.
  `03a` calls the same derivation, and `05` reads the persisted tables. No
  separate scope file or filter exists.
- `MC-48` — resolved in favour of the derivation. `03a` does not read the
  tables as data; it calls the derivation that writes them, and `TG-4` now says
  so. The plan and the QA projection cannot disagree.
- `MC-31` — the slow loop in `03c` resolve deficits includes `01d` normalize
  programs; the flow line in `00` end to end was the defect and is fixed.
- `MC-17` — reserve rows are fetched but not normalized or graphed; promotion is
  the slow loop, in `01c`, `01d`, and `03c`.
- `MC-23` — the stop rule is three rounds with a 20% growth cap and an
  `AcceptedMiss`, in `03c`.
- `MC-45` — the P1 balance row is an equal share among supported forms, in
  `task-structure.md`.
- `MC-27` — the benchmark is pinned in the manifest, in `05`, and the transfer
  comparison is PRD Q7. The entry's Q1 reference was a misnumbering; no Q1 was
  retired.
- `MC-28` — the owner reviews a P0 sample behind a blocking gate, in `05`.
- `MC-47` — a scalar target is defined as a measurement instance but is deferred;
  a measurement of an entity records the entity as the target, in
  `task-structure.md` and `03b`.
- `MC-35` — the relation row now carries `tolerance` and CAD graph evidence,
  both excluded from `relation_id`, in `graph-persistence.md`.
- `MC-43` — the named-endpoint derivation, the pair rows, and the state-size
  rejection are written in `graph-construction.md`.
- `MC-08` — the resolver table is written in `03b` construct task definitions,
  with the angle, position, material-change, and topology-change conventions.
  The dataset card now has to state them for consumers.
- `MC-39` — clue reduction form is coverage-only in P0, with one clue occurrence
  per supported form per step count and no share; `03a` allocate task quotas now
  says so.
- `MC-36` — the state entity limit is a scope constant measured once per
  implementation scope, and the rule is written in `graph-content.md` section
  4.1. The first number is produced when the P0 pool is selected, which is plan
  work rather than a missing contract.
- `MC-32` — the external manifest has no link field; the repo-wide link check
  passes.
- `MC-34` — the implementation README now lists the test contract folder and the
  streamlined folder.
- `MC-19` — merged into `MC-18`; both named the same backfill path.
- `MC-24` — merged into `MC-15`; both named multiple-choice fairness.
- `MC-10` — merged into `MC-09`; identity and provenance are one reproducibility
  contract.
