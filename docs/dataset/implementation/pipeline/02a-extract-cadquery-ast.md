# 02a — Extract CadQuery AST

**Parent:** [`02-execute-cadquery-and-build-graph.md`](02-execute-cadquery-and-build-graph.md).

**Purpose:** extract the AST structure of a CadQuery program without running
it.

## Input / output

- Input: normalized program text.
- Output: `CadQueryAstExtractionResult`.

## Identity and resume

The `02a` unit identity is `(program_sha256, ast_extractor version,
canonicalization version)`. The `01d` shard part hash is not an input. `02a`
batches many programs per shard part, and resume is keyed by `program_sha256`
rows. The decision is
[`DS-ADR-07`](../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list);
the part and resume rules are in
[`run-contract.md` §4](../run-contract.md#4-incremental-parquet-persistence).

## AST extraction result

`CadQueryAstExtractionResult` contains:

- `program_id`, `program_sha256`, and `normalization_version`;
- `import_alias`: the alias of the required `import cadquery as cq`, always `cq`
  on success;
- `operations`: ordered `AstOperation` records;
- `workplanes`: `AstWorkplane` records;
- `profiles`: `AstProfile` records;
- `paths`: `AstPath` records;
- `selectors`: `AstSelector` records.

`AstOperation` contains:

- `operation_id`, stable within the program;
- `order`, `source_line`, and `result_var`;
- `receiver`, the variable or expression the call is made on;
- `method`, the CadQuery method name;
- `args` and `kwargs`, as `AstExpression` trees;
- `operation_kind`: CadQuery workplane, sketch, path, solid, CadQuery selector,
  boolean, assembly, modifier, transform, or accessor.

`AstExpression` is a typed expression tree, not a literal value. The
expression tree contains literal, name, attribute, subscript, call, list, tuple,
dict, and the narrow `filter` lambda. A call records the callee and its argument and keyword
expression trees. This represents nested constructors such as
`cq.Plane(origin=cq.Vector(28, 85, -71), normal=cq.Vector(1, 3, 0))` without
evaluating them.

`AstWorkplane` records its origin, x direction, and normal.
`AstProfile` records its CadQuery profile kind and dimensions or points.
`AstPath` records its CadQuery path kind, points, or curve expression.
`AstSelector` records the CadQuery selector expression and the variable it
selects from.

## Field contracts

The complete field sets, expression typing, instrumentation rewrite, and runtime
join keys are in [`extraction/README.md`](extraction/README.md). Exact AST extraction
columns are in [`extraction/ast-schema.md`](extraction/ast-schema.md). In particular:

- [`extraction/ast/algorithm/pipeline.md`](extraction/ast/algorithm/pipeline.md);
- [`extraction/ast/algorithm/method-signatures.md`](extraction/ast/algorithm/method-signatures.md);
- [`extraction/ast/features/operations.md`](extraction/ast/features/operations.md);
- [`extraction/ast/features/expressions.md`](extraction/ast/features/expressions.md);
- [`extraction/ast/features/workplanes.md`](extraction/ast/features/workplanes.md);
- [`extraction/ast/features/profiles-paths.md`](extraction/ast/features/profiles-paths.md);
- [`extraction/ast/algorithm/shape-derivation.md`](extraction/ast/algorithm/shape-derivation.md);
- [`extraction/ast/features/selectors.md`](extraction/ast/features/selectors.md);
- [`extraction/ast/features/instrumentation.md`](extraction/ast/features/instrumentation.md).

## Accepted subset

The P0/P1 input is the CADEvolve-C programs, so the accepted subset is deliberately
narrow:

- module-level `import cadquery as cq`;
- module-level assignments;
- literals, names, attributes, subscripts, and calls;
- one CadQuery call per top-level assignment; no chained calls in P0/P1;
- CadQuery selectors over faces, edges, or vertices only;
- CadQuery selectors written as strings, implicit no-argument calls, or `cq.NearestToPointSelector` calls;
- no function or class definitions;
- no loops, conditionals, comprehensions, `try`, or `with`;
- no lambdas except the narrow `filter` predicate;
- no `eval`, `exec`, dynamic imports, file access, or network access;
- no CadQuery method or constructor outside the allowlist;
- no wire or solid CadQuery selector; shape accessors `Edges` and `Solids` are allowed only on shape bindings.

A program outside this subset is rejected as a whole. The CadQuery program AST extraction result is never
partial: a rejected program records the reason and produces no operations.

The closed method allowlist and its AST mapping are in
[`extraction/ast/algorithm/allowlist.md`](extraction/ast/algorithm/allowlist.md).

## Behavior

- Parse the normalized program with the Python AST.
- Run the passes in [`extraction/ast/algorithm/pipeline.md`](extraction/ast/algorithm/pipeline.md)
  in order.
- Resolve names to earlier assignments in program order.
- Preserve assignment order and program line numbers.
- Record CadQuery workplanes, profiles, paths, and selectors with canonical IDs.
- Reject the program on the first failed validation.
- Do not execute CadQuery and do not produce geometry measurements.

## Open questions

- Should P2 support arbitrary Python control flow in P-tier programs, or keep
  the canonical-flat restriction and reject non-flat programs?

## Resolved questions

- **Method allowlist.** *Resolved 2026-10-21.* The closed CADEvolve-C allowlist is
  in [`extraction/ast/algorithm/allowlist.md`](extraction/ast/algorithm/allowlist.md). Unknown methods and
  call forms reject the whole program.
- **CadQuery selector timing.** *Resolved 2026-10-21.* AST extraction records
  the CadQuery selector expression and receiver. Evaluation happens in `02b` at
  the call point. AST extraction does not resolve selector strings.
- **P0/P1 selector scope.** *Resolved 2026-10-22.* Only face, edge, and vertex
  CadQuery selectors are graph-addressable. `wires` and `solids` CadQuery
  selectors reject the program until `02c` models those entities. `wire`, `Edges`,
  and `Solids` are allowed only in the shape-accessor/path forms in the method
  signatures.
- **Algorithm completeness.** *Resolved 2026-10-22.* The deterministic pass
  order, assignment rules, expression subset, binding classification, and method
  classification are in [`extraction/ast/algorithm/pipeline.md`](extraction/ast/algorithm/pipeline.md).
