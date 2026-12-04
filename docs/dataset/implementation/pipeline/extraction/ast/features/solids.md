# AST solids

**Parent:** [`../algorithm/pipeline.md`](../algorithm/pipeline.md).

These fields specialize a `AstOperation` for solid-producing calls.

| Field | Field type | Origin | Required | Meaning | Consumer |
|---|---|---|---|---|---|
| `operation_id` | string | AST | yes | Operation identity. | 02b, 02c |
| `feature_kind` | FeatureKind | AST | yes | Add material, remove material, modify, or construction. | 02c |
| `solid_kind` | SolidKind | AST | yes | Primitive, extrude, loft, sweep, revolve, twist, text, boolean, assembly, modifier, or transform. | 02c |
| `receiver_var` | string or null | AST | no | Input solid variable. | 02b |
| `operand_vars` | list of string | AST | yes | Other solid variables read by the call. | 02b |
| `parameters` | map of string to AstExpression | AST | yes | Unevaluated feature parameters. | 02c |
| `result_var` | string or null | AST | no | Output variable. | 02b, 02c |
| `source_span` | SourceSpan | AST | yes | Span of the call. | review |

## Mapping

- Primitives: `box`, `cylinder`, `sphere`, `cq.Solid.makeSphere`.
- Swept solids: `extrude`, `loft`, `sweep`, `revolve`, `twistExtrude`.
- Text: `text`.
- Booleans: `union`, `cut`, `intersect`.
- Assembly: `combine`, `cq.Solid.fuse`, `cq.Compound.fuse`.
- Modifiers: `cutBlind`, `cutThruAll`, `hole`, `cskHole`, `cboreHole`, `fillet`,
  `chamfer`, `shell`, `split`, `clean`, `rarray`.
- Transforms: `translate`, `rotate`, `mirror`.

`feature_kind` and `solid_kind` are AST classifications. The complete method
table is in [`pipeline.md`](../algorithm/pipeline.md). Runtime material change
and topology change are measured in
[`cadquery/features/effects.md`](../../cadquery/features/effects.md).

`feature_kind` does not determine the region sign. `02b` derives the sign from
the measured volume change and writes a region for every non-zero change,
including a `modify` such as `fillet`, `chamfer`, `shell`, `split`, or
`intersect`; a zero change has no region (`EX-36`).

`feature_kind` and `solid_kind` are present exactly when
`is_state_producing` is true. Every operation that produces no solid state
carries neither field: `transformed`, `newObject`, `add`, `tag`, and `toPending`
are the non-producing methods, and `newObject` and `add` therefore have no solid
mapping. `newObject` and `add` may produce an empty workplane, so they have no
feature to classify; `tag` and `toPending` change no geometry. A field on a
non-producing operation has no consumer, and the `02a` conformance test asserts
its absence.
