# Task-construction oracles

**Parent:** [`../README.md`](../README.md).

**Status:** draft, 2026-11-22; rebuilt 2026-11-25, 2026-11-27, 2026-11-28,
2026-11-29, and 2026-11-30. Defines the hand-authored gold task format, the
gold records that
carry the P0 task vocabulary matrix, and the coverage table. The P1 design gold
set is under [`p1/`](p1/) and carries the
[P1 task vocabulary matrix](../../../../../requirements/views/p1-task-vocabulary.md);
the owner reviewed it through 2026-12-02, eleven records are verified, ten are
rejected, and one is stale, and each record's `verification` block is its
current verdict. The
P1 constructor is unbuilt (`P1-W6` and `P1-W7`), so a verified P1 record is
design evidence until construction reproduces it. The gold queries pass. Every
record validates against `schema_version` 3. The owner reviewed and
accepted the first thirteen records on 2026-11-25 and 2026-11-27; the
2026-11-28 `P0-W4b` revision added nine records (two identity records, a
provenance record, vertex position at step counts 4 and 5, region volume,
CadQuery profile area, hole-floor area, and the `selected_in_earlier_clue`
chain), replaced `box-top-front-angle` with `box-chamfer-slant-angle`, and
rewrote seven programs from a chained CadQuery call into the two top-level
assignments `02a` accepts. The owner checked the six program rewrites and
accepted them. The owner rejected `box-six-features-identity` on 2026-11-29: it
answered a question about a program line, had no shape-dependent step, and a
fair feature question needs a feature measurement and an aggregation. `Feature`
and `Provenance` moved to P1
([`DS-REQ-43`](../../../../../requirements/decisions.md#ds-req-43--feature-identity-and-the-provenance-clue-are-p1)),
and the record was removed. The records whose task content was new or changed
went to owner review; each record's `verification` block is the current
verdict, and the owner accepted `box-chamfer-slant-angle`,
`box-membership-outside`, and `box-vertex-position` on 2026-11-29 while
reviewing the browser. The owner rejected `box-identity-top-face` on 2026-11-29
because its answer value is the graph value `max_z`, which is not a
reader-facing option. It is not P0 task vocabulary evidence: `Identity` and
`Multiple choice` are carried by the constructed golden record at `P0-W6a`
(`DS-REQ-42`), and the
rejected record stays checked in as review history. The owner also rejected the
third clue of `box-with-hole-edge-length-earlier-clue` on 2026-11-29: a
comparison against the set clue 2 left is the ordering predicate "not the
maximum", which is P1 aggregation. Its `selected_in_earlier_clue` cell moves to
`box-with-hole-face-area-earlier-clue`, a face-area task whose relation clue
reads the set the first clue left; the rejected record stays checked in as
review history. The owner rejected `box-with-hole-profile-area` on 2026-11-30:
its answer is `12.57 = pi * 2^2` from `plane.circle(2)`, computable from the
program text without the built shape, so the task fails shortcut resistance.
The 2026-11-29 wording fix makes the target explicit but does not make the task
valid; the rejected record stays checked in as review history. On 2026-12-02 the
owner accepted `stacked-vertex-position-step-8` and rejected
`box-with-hole-region-volume`: its removed volume, `25.13 = pi * 2^2 * 2` from
`plane.circle(2)` and the `cutBlind` depth, is computable from the program text
without the built shape, so it is a classic shortcut under the
[gold-task review](../../../../../requirements/shortcut-resistance.md#gold-task-review).
The region cell is a gap until a shape-derived region task exists, and a clue
alone does not rescue a literal volume
([gold-task review](../../../../../requirements/shortcut-resistance.md#gold-task-review));
the rejected record stays checked in as review history.

The identity record is not reviewable as multiple choice in gold mode. The
task-construction oracle is pre-construction and carries no choice pool: the
pool is a `03b` construction output
([`b-answer-semantics.md`](../../../03-task-generation/03b-construct-task-definitions/b-answer-semantics.md)),
stored on the golden record after construction
([`golden/README.md`](../../golden/README.md#35-answer)) and rendered by `04`.
The reviewer can check the target entity and the clue chain, but not the
lettered options, so the constructed golden record is the P0 task vocabulary
evidence and the oracle is not.

## 1. What a task-construction oracle is

A task-construction oracle is a checked-in, hand-authored **gold task**: one
program, one task description, one answer, and one **gold query** that
reproduces the answer with plain CadQuery. It is the independent expectation for
`03b` construct task definitions.

It is not a pipeline artifact. The generator never reads it, and the release
never contains it. It is test data with a reviewed diff.

It is not a golden record. A [golden record](../../golden/README.md) pins what
the constructor *did* produce, so a change is visible. An oracle pins what the
constructor *should* produce, written from the program and the task contract,
with a second code path that proves the answer. A golden record catches
regression; an oracle catches a shared mistake between the graph and the
constructor.

## 2. What the set is for

The set answers two questions:

1. **What cases do we intend to support?** The [P0 task vocabulary
   matrix](../../../../../requirements/views/p0-task-vocabulary.md) is the P0
   vocabulary; the coverage table in section 9 is its record set. A cell with no
   record is a work item, not a silent absence.
2. **Are those cases supported independently?** When `03b` lands, it constructs
   each oracle's task from the program and the task description. The answer, the
   clue chain, and the evidence must match. A mismatch is a defect in the graph,
   the constructor, or the contract. It is never a reason to edit the oracle to
   match the constructor.

The gold query is the independent half. It executes the program with plain
CadQuery and OCP, using no CAD graph and no constructor code. If the constructor
and the query disagree, one of them is wrong, and the disagreement is the
signal.

## 3. File shape

One file per gold task:

```text
pipeline/testing/oracles/task-construction/<slug>.json
```

`<slug>` is a lower-case slug and matches the file stem. The file is UTF-8 JSON
with a trailing newline. The executable form of this section is
`tools/manual-verification/task_oracle_schema.py`; the test parses every record
with it, so a field this document omits or renames fails the test.

The top-level mapping has twelve keys:

| Key | Meaning |
|---|---|
| `schema_version` | Record format version. |
| `oracle_kind` | `task-construction`. |
| `slug` | Stable slug; matches the file stem. |
| `verification` | Who approved it, why, and the gold-query check. |
| `environment` | The versions that produced the record. |
| `program` | The normalized program and its identity. |
| `task` | The task description given to the constructor. |
| `clues` | The expected canonical clue chain, with narrowing counts. |
| `answer` | The expected answer, parameter, evidence, and equivalent set. |
| `gold_query` | The independent query that reproduces the answer. |
| `covers` | The vocabulary cell this record pins. |
| `excluded` | Expected absences, each with a reason. |

`notes` is optional and carries free-text rationale. It is not identity-bearing.

### 3.1 `verification`

| Key | Meaning |
|---|---|
| `status` | `proposed`, `verified`, or `stale`. |
| `verified_by`, `verified_at` | The human who approved a `verified` record, and when. |
| `rationale` | Why the record is trustworthy, or what is still unchecked. |
| `gold_query` | `status` (`passed`, `failed`, `not_run`), the observed `stdout`, and `checked_at`. |
| `rejection` | `null`, or the rejection: `reason`, `rejected_by`, and `rejected_at`. |

`proposed` means the record is machine-checked but a human has not read it. A
`proposed` oracle cannot gate a release. `verified` requires a named human.
`stale` means the environment or the contract moved; the record is re-derived
and re-verified, not reused.

`rejection` is not a fourth status. A rejected record stays `proposed`, so it
still cannot gate a release, and the rejection names the work that must happen
before it can be accepted; only an `accept` clears it. The browser's `accept`
and `reject` controls and the `--accept`/`--reject` verbs write the same block.
A `verified` record has no rejection.

A rejection is resolved in one of two ways:

- **Correct in place** when the defect is copy, a note, a rationale, or a
  clarification and the program, target, clue chain, and answer do not change.
  Edit the record, re-run the gold query if geometry changed, and ask the owner
  to re-review; the owner's accept clears the rejection.
- **Supersede** when the owner declines the record or the task content changes —
  the program, target, clue chain, answer, or a shape the record cannot carry.
  Keep the rejected record as review history, add a new record with a new slug
  for the corrected task, and name the replacement in the rejected record's
  notes and in the coverage matrix.

Never delete a rejected record, never reuse its slug for a different task, and
never clear a rejection except through the owner's accept. The rejected
`cadquery-workplane-state` and its replacement `cadquery-workplane-frame`, also
rejected, are the worked example in the P1 set.

The `gold_query` block is the machine check. The test re-runs the query and
compares its output with `expected_stdout`; a passing block with a different
recorded stdout is a defect.

### 3.2 `environment`

| Key | Meaning |
|---|---|
| `cadquery_version`, `ocp_version`, `python_version` | The versions that produced the record. |
| `oracle_tool_version` | The prelude and gold-query check version. Bumped when the prelude, or the rule that turns a run into a recorded result, changes. |

A CadQuery, OCP, or tool-version change invalidates the recorded check. Re-run
the gold-query verifier; `--write` stamps the new environment and reopens a
`verified` record as `proposed`, so review the diff and accept it again. A
record whose contract moved, rather than only its environment, is marked
`stale` before re-derivation. How the gold-query verifier schedules records is
not part of this version: it runs the same per-record script, so batching those
scripts into one process does not bump `oracle_tool_version`.

### 3.3 `program`

| Key | Meaning |
|---|---|
| `program_id` | `cadqaprog:<program_sha256>`. |
| `program_sha256` | SHA-256 over the canonical text bytes. |
| `text` | The normalized program, exactly one trailing newline. |

The test recomputes the hash from `text`. The gold query runs after this text in
the same namespace and uses the final solid bound to `result`.

### 3.4 `task`

| Key | Meaning |
|---|---|
| `target_category` | The task target category. |
| `question` | The hand-authored question the reviewer answers. Not the rendered prompt; `04` owns the prompt wording. |
| `state_scope` | `final` in P0. |
| `convention_note` | The conditional convention sentence a prompt appends to the conventions block. It is the CadQuery workplane local +x definition for a `CadQuery workplane state` answer and the seam rule for an `edge` or `vertex` target, and null for every other answer. The review pane renders it after the fixed frame line, so a gold record carries the conditional block sentence rather than the frontend inventing it. The pane also adds the answer-equivalent target sentence when `answer.answer_equivalent_set` holds more than one entry; that sentence is derived from the set, not stored in this field (`prompt-content.md` §1.1). |
| `possible_answer_count` | The size of the initial possible-answer set. |
| `task_reasoning_step_count` | Clue steps, reference condition steps, and the answer step, if any. |
| `answer_meaning` | What the answer is about. |
| `native_answer_format` | The meaning's native format. |
| `answer_format` | The format the prompt requests. |
| `geometry_required` | Whether at least one task reasoning step (a clue step, a reference condition step, or the answer step) depends on the built shape. |
| `uniqueness` | The rule that makes the target and the answer unique. |

`possible_answer_count` is the possible-answer set: the entities of the target
category in the state scope that can carry the answer meaning, when a clue
narrows the target. An entity with no value for the meaning's measurement is not
a possible answer. A task whose question identifies the target directly has no
clue, and its `possible_answer_count` is 1: the question already names the one
candidate. This is the rule the rebuilt records use, and `03b`'s
`answerCandidates` applies the same rule, so the first clue's `before` count is
the same.

### 3.5 `clues`

One entry per clue, in canonical order. The record does not carry a separate
clue reduction form profile field: the ordered form values define it.

| Key | Meaning |
|---|---|
| `order` | 1-based canonical position. |
| `clue_type` | `property`, `relation`, `comparison`, `aggregation`, or `provenance`. |
| `clue_reduction_form` | The reference's reduction form: `filtered`, `selected_in_earlier_clue`, `aggregated`, or `cross_state`; null for a property clue. |
| `statement` | The clue in words, for review. Not compared. |
| `check` | The typed check. Its `predicate_kind` equals `clue_type`. |
| `narrows` | `before` and `after` possible-answer counts. |

A property check is one of two shapes, discriminated by `property_shape`:

| `property_shape` | Keys | Meaning |
|---|---|---|
| `measurement` | `measurement`, `comparator`, and `threshold` or `range_min`/`range_max`; `axis` when the measurement is `angle` | A measured value. The comparator is a `label.comparator` key (`eq`, `gt`, `ge`, `lt`, `le`); `between` marks a range. A direction is the derived `angle` predicate against the named program axis. |
| `categorical_feature` | `feature`, `value` | Equality on a face's categorical feature: `face_surface_kind` or `position`. |

A relation check is one of two shapes, discriminated by `relation_shape`:

| `relation_shape` | Keys | Meaning |
|---|---|---|
| `named` | `relation_type`, `direction`, `object` | A named relation from `graph-content.md` §3. |
| `angle` | `measurement` (`angle`), `comparator`, `threshold`, `object` | The derived `Angle` predicate between the target and the reference. |

A comparison check carries `measurement`, `comparator`, and `reference`; a
provenance check carries exactly one of `operation` or `cadquery_profile`. A
comparison reference is a filtered set: a `clue_id` reference on a comparison is
an ordering clue, and `03b` rejects it as `unsupported_clue_combination`
(`DS-REQ-07`, `task-structure.md` section 2.2).

The first clue starts at `possible_answer_count`; each clue ends where the next
one starts; every clue strictly narrows and is necessary, so dropping it from
the chain leaves at least two distinct answers or changes the answer
(`DS-REQ-34`); the last `after` count equals the size of the answer-equivalent
set.

### 3.6 `answer`

| Key | Meaning |
|---|---|
| `value_kind` | `number`, `integer`, `boolean`, `point`, `bounding_box`, `label`, or `structured`. |
| `value` | The answer value, in the shape its value kind declares. A numeric value is the release-precision projection the oracle's gold query prints; the definition stores the exact value, and the test checks the projection. |
| `unit` | The graph measurement unit of the expected answer: `millimetre`, `square_millimetre`, `cubic_millimetre`, `degree`, or `unitless`. It is test data; it is not a release column. |
| `tolerance` | `{tolerance_kind, value_text}` for a numeric answer; null for an exact answer. It is the derived grading tolerance, kept as test data; the definition does not store it. |
| `scoring_rule` | `exact`, `numeric_tolerance`, or `structured_exact`. |
| `parameter` | The meaning's declared parameter, or null. See section 4. |
| `point_probe` | The probe for a membership answer; null otherwise. |
| `evidence_kind` | `measured` or `derived`. |
| `evidence_rule` | The resolver rule that produced the answer. |
| `evidence_refs` | The graph references the rule uses. |
| `answer_equivalent_set` | One entry per remaining candidate, with its subject and value. |

A numeric oracle answer is canonical decimal text at 4 significant figures, the
projection the gold query prints. The definition stores the exact value, and the
test checks that the exact value projects to the recorded answer. The recorded
tolerance is the derived grading tolerance; the definition does not store it. An
integer or boolean answer is exact. An identity answer
is a multiple-choice label, and the label is a construction output: a
pre-construction oracle has no choice pool, so it cannot carry an identity
answer, and its `label` value kind holds no identity text. The record that
answered with a graph value (`box-identity-top-face`) is review history, not P0
task vocabulary evidence. The pool cell is carried by the constructed golden
record (`DS-REQ-42`). The answer-equivalent set is non-empty, and every entry
gives the answer value under `same_answer`.

### 3.7 `gold_query`

| Key | Meaning |
|---|---|
| `language` | `python`. |
| `code` | The query fragment. |
| `expected_stdout` | The one line the query prints. |
| `sha256` | SHA-256 over the UTF-8 bytes of `code`. |

The gold-query verifier builds one script: the prelude, the program text, then
the query fragment. The prelude imports `json`, `math`, and `cadquery as cq`,
and defines:

```python
def canon(value: float) -> str:
    """Canonical decimal text: 4 significant figures, near-zero is 0, no exponent."""
    if abs(value) < 1e-9:
        return "0"
    text = format(value, ".4g")
    if "e" not in text:
        return text
    mantissa, exponent = text.split("e")
    sign = "-" if mantissa.startswith("-") else ""
    digits = mantissa.lstrip("-").replace(".", "")
    point = 1 + int(exponent)
    if point <= 0:
        return sign + "0." + "0" * -point + digits
    if point >= len(digits):
        return sign + digits + "0" * (point - len(digits))
    return sign + digits[:point] + "." + digits[point:]
```

The query prints exactly one non-empty line. A scalar prints its canonical text;
a point prints `{"x": "...", "y": "...", "z": "..."}`; a bounding box prints
`{"min": {...}, "max": {...}}`; both use compact JSON with sorted keys. The
record's `expected_stdout` is derived from `answer.value` and must equal the
query's output.

`canon` formats at `.4g`, then rewrites an exponent form in fixed notation, so
every answer is plain decimal text with no exponent (`DS-REQ-14`). The
constructor must produce the same canonical text. If the two languages disagree
about a rounding tie, that is a contract defect, not a reason to loosen the
oracle.

### 3.8 Entity references

A `subject`, `object`, `reference`, or `parameter.subject` is an entity
reference with the shape and resolution rule in
[`golden/README.md` §4](../../golden/README.md#4-entity-references). The oracle
records use these filters:

| Filter | Graph field |
|---|---|
| `surface_kind` | `face_surface_kind` |
| `position` | The face's `position` set contains the named extreme. |
| `curve_kind` | `edge_curve_kind` |
| `centroid_x`, `centroid_y`, `centroid_z` | Components of the `centroid` measurement. |
| `length`, `area`, `volume` | The `length`, `area`, and `volume` measurements. |
| `method` | The operation's method. |
| `is_final` | Whether the solid state is the final state. |

A reference resolves to exactly one entity in the state scope. A clue reference
states one condition (`prompt-content.md` §4.2), so a clue's reference uses one
filter; an evidence reference may need more than one to name the answer entity.

## 4. Answer parameters

The oracle schema's `answer_parameter` has three variants. They are the record's
answer to a gap in
[`03b/b-answer-semantics.md`](../../../03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-resolver):
`answer_parameter` carries "the point for a position or a membership, and the
category for a topology change", and is null otherwise.

| Parameter kind | Carries | Why |
|---|---|---|
| `membership_point` | The point the probe classifies. | The point is the question parameter and the probe input, bound once. |
| `position_point` | The point kind (`face_centroid`, `edge_centroid`, `vertex_point`, `region_centroid`, `solid_state_centroid`). | The coordinates are the answer. Storing them in the parameter would render the answer into the prompt. |
| `topology_category` | `face`, `edge`, or `vertex`. | The question declares which count changes. |
| `angle_axis` | The directed program axis (`+x`, `-x`, `+y`, `-y`, `+z`, `-z`). | The axis is the question parameter for a face–axis angle and is not the answer. |

The membership and topology-category rows are already in `03b`. The position row
is now a typed model variant too: `AnswerParameter.kind = position_point` with a
`point_kind`, not coordinates, and it is part of `definition_sha256` (`MC-104`).

A `Distance` or pair `Angle` answer has no parameter and no row in the table. A
face–axis `Angle` answer carries the directed axis in `angle_axis`
(`DS-REQ-39`). A pair answer names the clue it reads in
`TaskDefinition.reference_clue_id`, and that clue's bound set is the reference
set
([`task-structure.md` §2.2](../../../../../requirements/task-structure.md#22-task-clue),
[`b-answer-semantics.md`](../../../03-task-generation/03b-construct-task-definitions/b-answer-semantics.md#answer-resolver)).
The question names the reference
([`prompt-content.md` §3](../../../../../requirements/prompt-content.md#3-question)):
it cites the clue by category only when the clue names one set of that category,
and otherwise names the reference phrase. The answer takes the nearest member,
so a multi-member set still yields one value. The earlier `distance_reference`
and `angle_reference` variants were removed on 2026-11-27 when `MC-67` resolved
the pair endpoint this way. A record that stores the second entity in
`answer_parameter` is now invalid, and a pair answer without a
`reference_clue_id` is rejected with `answer_reference_missing` (`MC-98`).

## 5. Units and canonical text

A record's `answer.unit` is the graph measurement unit of the expected answer:
`millimetre`, `square_millimetre`, `cubic_millimetre`, `degree`, or `unitless`.
It is test data used to derive the answer's grading tolerance. It is not a
release column.

CadQuery is unitless, so the release has no per-row answer unit and no prompt
renders one. The dataset card states the one convention a consumer needs: 1 CAD
unit = 1 mm, areas mm², volumes mm³, angles degrees. Display spellings such as
`mm`, `mm^2`, `mm^3`, and `deg` are not record keys.

## 6. How to add a record

1. Choose a program and a task description that fills a coverage cell.
2. Write the answer and the clue chain by hand, from the program and the graph
   contract. Do not derive them from the constructor.
3. Write the gold query. It must use plain CadQuery and OCP, not the graph and
   not constructor code.
4. Check the gold query:

   ```bash
   uv run python tools/manual-verification/verify_task_oracles.py --record <slug>
   ```

   The check runs every selected record in one Python process, so CadQuery is
   imported once for the batch instead of once per record
   ([devtools conventions](../../../../devtools/README.md#conventions)). A query
   that exits non-zero, prints more or fewer than one non-empty line, or prints
   anything other than `expected_stdout` fails, and a failing check writes
   nothing.
5. Record the check:

   ```bash
   uv run python tools/manual-verification/verify_task_oracles.py --record <slug> --write
   ```

   `--write` records the environment, the observed stdout, and the date on the
   records that pass, and rewrites only the files whose bytes change. It never
   changes the answer; a query that prints something else is a failure.
6. Read the record as a reviewer: is the task unambiguous, is the clue chain
   true, is the answer the one a careful human would give? Apply the
   [gold review][review] to the record: a literal-answer or program-construction
   shortcut is rejected even when the P1 structural floor passes. A target
   CADEvolve would prune is rejected by the
   [target rule](../../../../../requirements/task-structure.md#21-task-target)
   in `task-structure.md` §2.1. For a vertex target, the answer must be a real
   three-edge corner of the solid, not a seam or split endpoint that exists only
   in the B-rep topology. The
   [dataset browser](../../../../devtools/dataset-browser.md#gold-oracles) opens
   every record with its program render, answer, clue chain, gold query,
   coverage, and exclusions. The render colours the target and each clue
   reference that names a face, edge, or vertex on the final solid, and leaves a
   region, feature, CadQuery-profile, or operation reference to the clue text
   ([`dataset browser`](../../../../devtools/dataset-browser.md#gold-oracles)).
   The browser's review queue puts a record with no verdict first, then a
   rejected record, then a stale one, then a verified one, so the next record to
   read is at the top. Record the verdict in the detail panel, or with the CLI:

   ```bash
   uv run python tools/manual-verification/verify_task_oracles.py --record <slug> \
     --accept --by <your name>
   uv run python tools/manual-verification/verify_task_oracles.py --record <slug> \
     --reject --by <your name> --note "the question restates the clue"
   ```

   `--accept` writes `verified`, `verified_by`, and `verified_at`, clears any
   rejection, and runs no gold query, so acceptance costs one kernel import for
   the version stamp rather than one per record. It refuses a record whose
   gold-query check is not `passed`, whose recorded stdout differs from
   `expected_stdout`, or whose recorded environment differs from the current
   one; those need a `--write` first. It does not rewrite `rationale`: that
   sentence is the reviewer's argument for the record, not a restatement of the
   audit fields. Edit it in the same commit when it still says the review is
   pending.

   `--reject` writes `verification.rejection` (`reason`, `rejected_by`,
   `rejected_at`) and leaves the record `proposed`, so a rejected record still
   cannot gate a release. The reason is the work item that must be done before
   the record can be accepted. Both verbs write the record atomically and are
   the same code path the browser's `accept` and `reject` controls call.

## 7. What the test proves

**Status:** `exists` (`Test03bTaskConstructionOracleRecords` in
`generator/internal/stages/03-task-generation/03b-construct-task-definitions/oracle_test.go`).
The test proves:

- every record is discoverable and its slug matches the file stem;
- the record has exactly the documented shape; a misspelled or extra field
  fails;
- `program_sha256` and `program_id` match the program text;
- the gold-query hash matches the code, `expected_stdout` matches the answer
  value, and the recorded check passed;
- the clue orders, narrowing counts, step count, and coverage cell are
  internally consistent;
- the answer value, derived tolerance, scoring rule, parameter, and equivalent
  set are consistent with the answer meaning and format;
- when CadQuery is installed, every gold query prints its `expected_stdout`;
- an accepted record is constructed by `03b` and its answer and clue chain
  match; a rejected record is schema-checked but not constructed, because it is
  review history and the rejection names the work item that must land first.

The gold-query check needs CadQuery and OCP; it is skipped when the Python
interpreter or CadQuery is absent. Run `verify_task_oracles.py` by hand before a
release.

It does not prove that the record is the only valid reading of the task; that is
the owner review. The construction half deliberately skips a rejected record: a
rejection is not a task shape to pin, and the record stays checked in only as
review history.

## 8. Records

| Slug | Task | Answer |
|---|---|---|
| [`box-volume`](box-volume.json) | What is the volume of the target solid state? | `1000` |
| [`box-face-count`](box-face-count.json) | How many faces does the target solid state have? | `6` |
| [`box-membership-inside`](box-membership-inside.json) | Is the point `(0, 0, 0)` inside the target solid state? | `true` |
| [`box-membership-outside`](box-membership-outside.json) | Is the point `(1.2, -5.5, 3.1)` inside the target solid state? | `false` |
| [`box-extent`](box-extent.json) | What is the axis-aligned bounding box of the target solid state? | `(-5, -10, -2.5)`–`(5, 10, 2.5)` |
| [`box-identity-top-face`](box-identity-top-face.json) | Which face satisfies the condition below? | `max_z` (rejected) |
| [`box-with-hole-top-face-area`](box-with-hole-top-face-area.json) | What is the area of the target face? | `187.4` |
| [`box-with-hole-top-face-centroid`](box-with-hole-top-face-centroid.json) | What is the area centroid of the target face? | `(0, 0, 2.5)` |
| [`box-with-hole-hole-floor-area`](box-with-hole-hole-floor-area.json) | What is the area of the target face? | `12.57` |
| [`box-with-hole-profile-area`](box-with-hole-profile-area.json) | What is the area of the circular CadQuery profile? | `12.57` (rejected) <!-- dont-say: allow --> |
| [`box-with-hole-region-volume`](box-with-hole-region-volume.json) | What is the volume of the target removed material? | `25.13` (rejected) |
| [`box-top-bottom-distance`](box-top-bottom-distance.json) | What is the shortest distance between the target face and the face touching the bottom of the axis-aligned bounding box? | `5` |
| [`box-chamfer-slant-angle`](box-chamfer-slant-angle.json) | What is the angle between the target face and the face touching the back of the axis-aligned bounding box? | `45` |
| [`box-bottom-face-area-by-angle`](box-bottom-face-area-by-angle.json) | What is the area of the target face? | `200` |
| [`box-vertex-position`](box-vertex-position.json) | What is the position of the target vertex? | `(-5, -10, -2.5)` |
| [`box-with-hole-edge-length`](box-with-hole-edge-length.json) | What is the length of the target edge? | `12.57` |
| [`box-with-hole-edge-length-earlier-clue`](box-with-hole-edge-length-earlier-clue.json) | What is the length of the target edge? | `10` (rejected) |
| [`box-with-hole-face-area-earlier-clue`](box-with-hole-face-area-earlier-clue.json) | What is the area of the target face? | `25.13` |
| [`stacked-vertex-position-step-8`](stacked-vertex-position-step-8.json) | What is the position of the target vertex? | `(10, -9, 5)` |
| [`box-with-hole-material-change`](box-with-hole-material-change.json) | What volume does the `cutBlind` operation remove? | `-25.13` |
| [`box-with-hole-topology-change`](box-with-hole-topology-change.json) | How many faces does the `cutBlind` operation add? | `2` |

## 9. Coverage

The P0 answer meanings and formats. A cell with a record is pinned; a gap is a
work item before the release claims that cell. This section records what the
record set covers. The vocabulary and each value's P0 task vocabulary evidence
are owned by the
[P0 task vocabulary matrix](../../../../../requirements/views/p0-task-vocabulary.md),
and a matrix row without a record is a `P0-W4b` work item (`DS-REQ-42`).

| Answer meaning | Native format | Record | Status |
|---|---|---|---|
| Identity | Multiple choice | — | Carried by the constructed golden record at `P0-W6a`; the `box-identity-top-face` oracle is rejected (`DS-REQ-42`) |
| Volume | Number | `box-volume` | Covered by the verified `box-volume` record; the `box-with-hole-region-volume` record is rejected because its removed volume is computable from the program text (shortcut resistance), so the region cell is a gap |
| Area | Number | `box-with-hole-top-face-area`, `box-with-hole-hole-floor-area`, `box-with-hole-face-area-earlier-clue` | Covered by the three face-area records; the `box-with-hole-profile-area` record is rejected because its answer is a 2D sketch area computable from the program text (shortcut resistance) |
| Length | Number | `box-with-hole-edge-length` | Covered |
| Distance | Number | `box-top-bottom-distance` | Covered |
| Angle | Number | `box-chamfer-slant-angle` | Covered |
| Count | Integer | `box-face-count` | Covered |
| Membership | Yes or no | `box-membership-inside`, `box-membership-outside` | Covered, both labels |
| Position | 3D coordinate | `box-with-hole-top-face-centroid`, `box-vertex-position`, `stacked-vertex-position-step-8` | Covered; the stacked record measures eight reasoning steps and is P1 tail evidence |
| Extent | Bounding box | `box-extent` | Covered |
| Material change | Number | `box-with-hole-material-change` | P2 (`DS-REQ-54`); the verified record stays review history |
| Topology change | Integer | `box-with-hole-topology-change` | P2 (`DS-REQ-54`); the verified record stays review history |
| Rank | Integer | — | P1 |
| CadQuery workplane state | Structured object | — | P1 |
| Validity | Yes or no | — | P2 |

Target categories:

| Category | Records | Status |
|---|---|---|
| Solid state | volume, face count, membership (both labels), extent | Covered |
| Face | area (measured value, range, and categorical feature), position, distance, angle, earlier-clue adjacency | Covered |
| Edge | length | Covered |
| Vertex | position at step count 4 | Covered by the verified `box-vertex-position` record; `stacked-vertex-position-step-8` is P1 tail evidence and is also verified |
| Operation | material change, topology change | Covered |
| Feature | — | P1 (`DS-REQ-43`) |
| CadQuery profile | area | Uncovered: `box-with-hole-profile-area` is rejected because its answer is a 2D sketch area computable from the program text (shortcut resistance); the CadQuery profile has no other accepted reading (`DS-REQ-49`) |
| Region | volume | Uncovered: `box-with-hole-region-volume` is rejected because its removed volume is computable from the program text (shortcut resistance); a clue alone does not rescue it (`DS-REQ-49`) |
| CadQuery program, edge endpoint, CadQuery selector result, CadQuery workplane, scalar value | — | P1 |

Clue types:

| Clue type | Records | Status |
|---|---|---|
| Property | area, centroid, centroid threshold, angle (measured direction), categorical `position` | Covered |
| Relation | edge length (named `has_edge`), bottom-face area (pair angle), top-bottom distance (pair angle), chamfer slant (pair angle) | Covered |
| Comparison | hole floor (area below a filtered face), stacked vertex position | Covered |
| Provenance | — | P1 (`DS-REQ-43`) |
| Aggregation | — | P1 |

Clue reduction forms:

| Form | Records | Status |
|---|---|---|
| `filtered` | edge length, bottom-face area, top-bottom distance, chamfer angle, hole floor, stacked vertex position | Covered |
| `selected_in_earlier_clue` | earlier-clue face adjacency | Covered |
| `aggregated` | — | P1 |
| `cross_state` | — | P2 |

Answer formats:

| Format | Records | Status |
|---|---|---|
| Number | volume, area, length, distance, angle, material change | Covered |
| Integer | count, topology change | Covered |
| Yes or no | membership (both labels) | Covered |
| 3D coordinate | face centroid, vertex position at step count 4 | Covered |
| Bounding box | extent | Covered |
| Multiple choice | — | Carried by the constructed golden record at `P0-W6a`; the `box-identity-top-face` oracle is rejected (`DS-REQ-42`) |
| Structured object | — | P1 |

Task reasoning step count:

| Steps | Records | Status |
|---|---|---|
| 1 | volume, count, membership (both labels), extent, material change, topology change | Covered |
| 2 | top-face area, top-face centroid, distance, bottom-face area | Covered |
| 3 | edge length, chamfer angle, hole-floor area | Covered |
| 4 | vertex position, earlier-clue face area | Covered |
| 5 | chamfer slant angle | Covered by the verified `box-chamfer-slant-angle` record |
| 6–10 | — | P1, gated by the dataset PRD section 6.1 |

## 10. What this set does not do

- It does not verify every release row. It pins the supported vocabulary; the
  release still needs the review gate and, if the owner accepts it, a
  release-wide re-derivation.
- It does not prove the prompt renders. That is `04`.
- It does not prove the constructor's clue search is complete. It proves the
  constructor can reproduce the cases a human wrote down.
- It does not replace the extraction-graph oracles. Those calibrate the graph;
  these calibrate the task and the answer.

## 11. The P1 gold set

The P1 design gold tasks are under [`p1/`](p1/). They carry the
[P1 task vocabulary matrix](../../../../../requirements/views/p1-task-vocabulary.md)
and are the review artifact for the P1 vocabulary before `P1-W6` and `P1-W7`
implement it. They are not constructor oracles yet: the P1 constructor is
unbuilt, so the parent-directory set and its `03b` construction check stay P0.
When a P1 record's vocabulary lands, it moves to the parent directory and the
constructor must reproduce it.

The records use `schema_version` 3 with these P1 extensions, all optional so a
P0 record is unchanged:

| Field | Meaning |
|---|---|
| `reference_sets` | One entry per declared named reference set: `label`, `category`, `state_scope`, `statement`, `declaration`, `declared_count`, and `clue_orders`. |
| `clues[].subject` | `{"subject_kind": "target"}` (the default) or `{"subject_kind": "reference_set", "label": "R1"}`. A set clue's `narrows` counts the set's members, not the target candidates. |
| `task.state_scope` | `final` (the default) or `intermediate`; an intermediate task also carries `task.state_operation`. |
| `task.convention_note` | The conditional convention sentence the prompt appends to the conventions block: the CadQuery workplane local +x definition when `answer_meaning` is `CadQuery workplane state`, the seam rule when `target_category` is `edge` or `vertex`, and absent otherwise. The review pane separately adds the answer-equivalent target sentence when `answer.answer_equivalent_set` holds more than one entry. |
| `answer.parameter.parameter_kind` | Adds `rank`, carrying the ordering `measurement` and `direction`. |
| Aggregation check | `scope` is `remaining` for the target's remaining set; `aggregation_kind` is `extreme` or `rank`; a rank clue uses an ordinal of at least 2. |
| Provenance check | Exactly one of `operation` or `cadquery_profile`; the clue has no reduction form and binds no reference set. |
| `shortcut_resistance` | The hand-authored R-5 verdict: `dependency_operation_count`, `topology_dependency`, `verdict` (`pass`, `fail`, `not_applicable`, or `unknown`), and `reason`. A shape-required current record must be `pass`; a non-shape record is `not_applicable`. |

A record's `narrows` chain is split: target-subject clues form the
`possible_answer_count` chain, and each reference set's `clue_orders` form its
own chain from `declared_count`. The step count adds one reference condition
step per declaration and one per inline reference; a named set read adds none
beyond the set's conditions.

A current P1 record must pass the R-5 floor
([`shortcut-resistance.md`](../../../../../requirements/shortcut-resistance.md)):
a shape-required task's answer dependency chain holds at least
`dependency_operation_min` operations or a topology dependency. Each record
carries the verdict under `shortcut_resistance`, and the test enforces the floor
arithmetic. A shortcut record is rejected, not accepted with a note: an answer
read from the program text is not P1 vocabulary evidence.

The set:

| Slug | Task | Answer |
|---|---|---|
| [`feature-largest-removed-volume`](p1/feature-largest-removed-volume.json) | What volume did the feature that removed the most material remove? | `-192` (rejected) |
| [`feature-cutblind-provenance`](p1/feature-cutblind-provenance.json) | What volume did the feature created by the `cutBlind` operation remove? | `-25.13` (rejected) |
| [`feature-circular-cadquery-profile-provenance`](p1/feature-circular-cadquery-profile-provenance.json) | What volume did the feature that uses a circular CadQuery profile remove? | `-25.13` (rejected) |
| [`feature-clipped-largest-removed-volume`](p1/feature-clipped-largest-removed-volume.json) | What volume did the feature that removed the most material remove? | `242.7` |
| [`feature-clipped-cutblind-provenance`](p1/feature-clipped-cutblind-provenance.json) | What volume did the feature created by the `cutBlind` operation remove? | `60` |
| [`feature-clipped-circle-cadquery-profile-provenance`](p1/feature-clipped-circle-cadquery-profile-provenance.json) | What volume did the feature that uses a circular CadQuery profile remove? | `242.7` |
| [`face-second-largest-area`](p1/face-second-largest-area.json) | What is the area of the target face? | `79.5` |
| [`face-rank-by-area`](p1/face-rank-by-area.json) | What is the rank of the target face ordered by area from largest to smallest? | `3` |
| [`face-rank-by-area-two-clue`](p1/face-rank-by-area-two-clue.json) | Of the faces that remain before the last clue, what is the rank of the target face ordered by area from largest to smallest? | `3` |
| [`face-adjacent-to-largest`](p1/face-adjacent-to-largest.json) | What is the area of the target face? | `49.5` |
| [`face-named-set-nearest-step-6`](p1/face-named-set-nearest-step-6.json) | What is the area of the target face? | `49.5` |
| [`face-named-set-nearest-step-7`](p1/face-named-set-nearest-step-7.json) | What is the area of the target face? | `162` (rejected) |
| [`stacked-vertex-position-step-7`](p1/stacked-vertex-position-step-7.json) | What is the position of the target vertex? | `(10, -9, 5)` |
| [`stacked-vertex-position-step-9`](p1/stacked-vertex-position-step-9.json) | What is the position of the target vertex? | `(10, -9, 5)` (rejected) |
| [`cadquery-workplane-frame`](p1/cadquery-workplane-frame.json) | What are the origin, x direction, and normal of the target CadQuery workplane? | origin `(1, 2, 3)`, x `+x`, normal `+z` (rejected) |
| [`intermediate-state-volume`](p1/intermediate-state-volume.json) | What is the volume of the solid state after the box operation? | `1000` (rejected) |
| [`intermediate-state-volume-after-cut`](p1/intermediate-state-volume-after-cut.json) | What is the volume of the solid state after the cutBlind operation? | `3940` |
| [`cadquery-selector-result-count`](p1/cadquery-selector-result-count.json) | How many entities did the target CadQuery selector select? | `1` (stale) |
| [`cadquery-selector-result-count-pocketed-box`](p1/cadquery-selector-result-count-pocketed-box.json) | How many selected entities are in the target CadQuery selector result? | `11` (rejected) |
| [`cadquery-selector-result-chained-count`](p1/cadquery-selector-result-chained-count.json) | How many entities did the target CadQuery selector select? | `2` |
| [`path-segment-length`](p1/path-segment-length.json) | What is the length of the target path segment? | `10` (rejected) |

`cadquery-workplane-state` and its replacement `cadquery-workplane-frame` are
rejected as program-stated forms, so the CadQuery workplane cell is a gap until
a face-derived gold record lands. `cadquery-workplane-frame` was rejected on
2026-12-02 as a construction-only shortcut: the program states the frame, so the
answer is read from the program text with zero clues (`DS-REQ-49`). The accepted
form is a face-derived workplane, whose frame is measured from the built face;
it still has to pass R-5 on the chain of the face it is derived from, so a
single-primitive face is a one-operation task. The three operation-effect
feature records are superseded by the three `feature-clipped-*` records.
`intermediate-state-volume` is superseded by
`intermediate-state-volume-after-cut`.
`cadquery-selector-result-count-pocketed-box` is rejected as unrealistic: its
`faces()` CadQuery selector feeds nothing, so a realistic program prunes it, and
the 0-clue CadQuery selector count cell is a gap. The stale
`cadquery-selector-result-count` is therefore superseded by
`cadquery-selector-result-chained-count`, which keeps the CadQuery selector
result target and the selected-count graph input.
`face-named-set-nearest-step-7` has no replacement; the named-set form is
covered at step 6. `stacked-vertex-position-step-9` has no nine-step
replacement, and `stacked-vertex-position-step-7` is a new seven-step task.
Rejected and stale records stay as review history.

Each record's `verification` block is its current verdict: ten records under
`p1/` are verified, ten are rejected, and one is stale, and
`stacked-vertex-position-step-8` in the parent directory is the eleventh
verified P1 record. The gold queries pass:

```bash
(cd tools/manual-verification/dataset-browser && pnpm install && pnpm build)
uv run python tools/manual-verification/dataset_browser.py \
  --oracles docs/dataset/implementation/pipeline/testing/oracles/task-construction \
  --oracles-recursive
```

The gold-query verifier and the browser's accept and reject verbs take
`--directory` and `--oracles` respectively, so the P1 set is checked and
reviewed without moving the P0 records. A verified record the constructor cannot
yet produce is design evidence, not release evidence, and does not block a
release; the P1 constructor is `P1-W6` (vocabulary) and `P1-W7` (multi-step
reference).

[review]: ../../../../../requirements/shortcut-resistance.md#gold-task-review
