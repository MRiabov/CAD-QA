# 02a extract CadQuery AST — adversarial integration test (TDD)

**Parent:** [`00-testing-strategy.md`](00-testing-strategy.md).

**Status:** storage, expression projection, and the `filter`/`transformed`
acceptance implemented, 2026-11-28. The AST document contract (`EX-27`) replaces
the eight-table layout, and the happy path, CadQuery selector forms, filter
predicate, transformed workplane, expression projection, alias, signature
conformance, and the failure-mode cases run in
`generator/python/tests/test_s02a_extract_cadquery_ast.py` against the one
`ast_program` row and its `ast_json` document. `import_alias` is the only import
field (`MC-78` closed).

**Contract under test:**
[`../02a-extract-cadquery-ast.md`](../02a-extract-cadquery-ast.md), with the
accept and reject boundary in
[`../extraction/validation.md`](../extraction/validation.md) and the
classification in
[`../extraction/ast/algorithm/pipeline.md`](../extraction/ast/algorithm/pipeline.md).

## Happy-path integration test (test-first, adversarial)

`test_02a_extract_happy_path_adversarial` — extracts the golden program in
[`golden/box-with-hole.json`](golden/box-with-hole.json), reads the one
`ast_program` row, decodes `ast_json` into its five document members, and
asserts the result that the `02c` build CAD graph reader uses.

**Given** the golden program's normalized text, which is one CadQuery call per
assignment.

**When** `02a` extracts it.

**Then** assert the persisted result:

- `program_id`, `program_sha256`, and `normalization_version` equal the
  normalized program row;
- `import_alias` is `cq`, the alias of the required `import cadquery as cq`;
- `ast_json` is the Parquet JSON logical type, its bytes are canonical, and the
  row carries the document hash, not a hash of a table set;
- six operations in the document, with `order` 0 to 5, `operation_id`
  `op:000000` to `op:000005`, `source_line` 3 to 8, and `result_var` `wp`,
  `box`, `top`, `plane`, `hole`, `result`;
- `receiver_var` is null for the `cq.Workplane` constructor and names the
  earlier variable for the other five;
- the classification is `workplane`, `solid`, `cadquery_selector`, `workplane`,
  `sketch`, `modifier`;
- `is_state_producing` is true only for `box` and `cutBlind`, and each of them
  carries `feature_kind` and `solid_kind`: `add_material` and `primitive`, then
  `remove_material` and `modifier`; every other operation carries neither field,
  including `transformed`, `newObject`, `add`, `tag`, and `toPending`;
- `input_vars` is in first-use order, so `box` reads `wp`, and `cutBlind` reads
  `hole`;
- the CadQuery selector record has category `face`, expression `>Z`, and
  receiver `box`;
- the CadQuery workplane record for `cq.Workplane("XY")` names the `XY` plane
  and records an explicit frame status;
- no AST field carries a volume, area, length, state ID, or entity ID:
  extraction states what the program says, not what the kernel returns.

`test_02a_ast_document` — a shard part contains one `ast_program.parquet` and no
AST child table. A success row has one canonical `ast_json` document, the
`cadqa-ast-v2` version, and a hash that covers the envelope and the document. A
rejection row has `ast_status = failure`, no `ast_json`, and the failure
columns. The test writes and reads the JSON logical type through the Python
schema, and a rerun produces byte-identical document bytes.

`test_02a_expression_tree_is_not_evaluated` — a program whose workplane is built
from a plane and two vectors yields one operation. Its first argument in
`ast_json` is a call expression, the plane call has `origin` and `normal`
keyword expressions, and each of those is a vector call carrying three literals.
The operation count stays one: nested constructors are expressions, not
operations. The test asserts the tree shape, never a resolved coordinate.

`test_02a_expression_projection`,
`test_02a_cadquery_profile_dimensions_and_points`, and
`test_02a_alias_target_expression` assert the projected receiver, argument,
keyword, dimension, point, and alias-subscript trees. A nested call outside the
closed nested-call set rejects as `unsupported_expression`; it is never
evaluated.

`test_02a_filter_predicate` accepts `edges.filter(lambda e: e.Length() <= 12.5)`
and asserts `selector_kind = filter` with the `Length`/`le`/`12.5` predicate. A
filter without a prior face, edge, or vertex selection, a different parameter,
a different comparator, or a non-literal threshold rejects. The operation's
`args` is empty because the expression tree has no comparison node (`MC-111`).

`test_02a_transformed_workplane` accepts `transformed(rotate=(0, 0, 45))` and
asserts an `AstWorkplane` with `workplane_kind = custom`,
`frame_status = unknown`, the receiver as `derived_from_workplane_id`, and the
argument expression.

`test_02a_selector_forms` — three programs write the same CadQuery selector as a
string, as an implicit no-argument call, and as a `cq.NearestToPointSelector`
call. Each produces one CadQuery selector record with the face category, and
none resolves the CadQuery selector to an entity, because evaluation belongs to
`02b`.

`test_02a_alias_is_not_an_operation` — `alias = box` produces an alias with an
`alias_id`, no operation ID, and it consumes an assignment index, so the next
operation is `op:000002`. `result = alias` satisfies the final-`result` rule and
carries the copied category and frame status.

`test_02a_cadquery_profile_is_one_sketch_run` — the two-call program
`a = wp.circle(2); b = a.circle(1)` yields one `AstProfile` keyed by `b`'s
operation, CadQuery profile kind `circle`; `rect` then `circle` in one run
yields CadQuery profile kind `other`; a run no solid operation consumes still
yields a CadQuery profile; `pushPoints` yields none; and a
`forConstruction=True` call yields none (`EX-28`). `profile_id`'s ordinal is
`0`.

**TDD pin:** pins the six-operation golden extraction, the state-producing pair,
the CadQuery selector and workplane records, the expression tree, and the alias
rule before the 02a depth pass.

## Failure-mode tests

- `test_02a_chained_call` — the same box with a hole written as one chained call
  is rejected as `chained_call`. This is the regression guard for the fixture:
  the golden program is flat because the accepted subset is flat.
- `test_02a_rejection_is_whole_program` — a program with a loop is rejected as
  `module_shape` and writes one `ast_program` row with `ast_status = failure`
  and no `ast_json`; the shared failure partition carries one row.
- `test_02a_no_execution` — a program that calls `open` is rejected as
  `unsupported_call` and the test's canary file is untouched; a program whose
  body would raise at run time still extracts, because nothing is imported or
  called.
- `test_02a_failure_precedence` — the first failing check in the
  [failure order](../extraction/ast/algorithm/pipeline.md#failure-order)
  decides. A syntax error with an unknown method reports `syntax`; an unknown
  method with a missing final `result` reports `missing_result`, because the
  whole-module checks run first. After that, a statement's position decides: an
  unknown method on an earlier line and a duplicate target on a later line
  report `unknown_method`, while a duplicate target on an earlier line and an
  unknown method on a later line report `duplicate_target`. When one statement
  both rebinds a target and calls an unknown method, `duplicate_target` wins
  because the statement checks run `duplicate_target` before `unknown_method`.
- `test_02a_failure_record` — the rejection carries `pipeline_stage`
  `02a_extract_cadquery_ast`, the reason code from the closed set, the reason's
  `disposition`, `program_line` and `program_span` in the shared failure record,
  the failure columns on the AST row, and the same `failure_id` on a re-run.
- `test_02a_failure_part_lives_in_the_shard_part` — the failure record is
  `failures.parquet` inside the shard part directory, next to
  `ast_program.parquet`, and not a sibling `failures/` part.
  `TestScanPipelineStagePartsFindsInPartFailures` and the end-to-end
  cached-rejection subtests cover restoring that file with the part.
- `test_02a_unknown_method_is_not_a_partial_extraction` — one allowlisted call
  before one unknown call yields no document, not a document with the first
  operation.
- `test_02a_signature_conformance` — the closed
  [method-signature table](../extraction/ast/algorithm/method-signatures.md)
  rejects a missing required argument, an unknown keyword argument, and a
  positional count outside the table as `assignment_shape`; a method outside the
  allowlist is `unknown_method`; a CadQuery selector method excluded by scope
  (`wires`) is `unsupported_call`; and a method called on the wrong binding kind
  is `unsupported_call`. Argument values are not evaluated here: an in-table
  positional argument whose value has the wrong category still extracts, and the
  category mismatch is a `02b` runtime failure.

## What this does not prove

- That the program runs. That is
  [`02b-execute-cadquery.md`](02b-execute-cadquery.md).
- That the extracted entities form a graph. That is
  [`02c-build-cad-graph.md`](02c-build-cad-graph.md).
- That the text is canonical. That is
  [`01d-normalize-programs.md`](01d-normalize-programs.md).
