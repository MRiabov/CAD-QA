# CadQuery shape and profile derivation

**Parent:** [`extraction/README.md`](../../README.md).

This document fixes the derived fields for CadQuery profile records. The
accepted call forms and argument names are in
[`method-signatures.md`](method-signatures.md).

## Point models

`Point2D` has `x` and `y` doubles.

`Point3D` has `x`, `y`, and `z` doubles.

`Vector3D` has `x`, `y`, and `z` doubles.

## Literal point extraction

A point expression is accepted as fixed only when it is:

- a two- or three-element list or tuple of numeric literals;
- a `cq.Vector` call whose arguments are numeric literals;
- a name that resolves to a literal point binding.

If a point contains a non-literal expression, `points` and the CadQuery profile
point fields are omitted; the expression remains in the operation arguments. Do
not evaluate it during AST extraction.

## CadQuery profile derivation

`dimensions` uses the CadQuery argument name as the map key. Positional and
keyword forms bind to the same name.

| Method | `profile_kind` | `dimensions` keys | `points` | Closed |
|---|---|---|---|---|
| `circle` | `circle` | `radius` | none | yes |
| `rect` | `rectangle` | `xLen`, `yLen` | none | yes |
| `ellipse` | `ellipse` | `x_radius`, `y_radius`, `rotation_angle` | none | yes |
| `polygon` | `polygon` | `nSides`, `diameter` | none | yes |
| `slot2D` | `slot` | `length`, `diameter`, `angle` | none | yes |
| `offset2D` | `other` | `d`, `kind` | none | yes |
| `pushPoints` | `other` | none | `pntList` when literal | no |

`dimensions` contains every supplied argument after binding, including optional
arguments that are present. Omitted optional arguments are absent, not null.

`is_closed` is true for the closed profile methods. `pushPoints` is an open
point set.

A sketch call with `forConstruction=True` is not a CadQuery profile: it records
no `AstProfile` member, because CadQuery excludes the construction wire from the
pending wire set and the graph contract makes a construction CadQuery profile
neither a `cadquery_profile` entity nor an area row. The operation is still
recorded. A non-literal `forConstruction` argument is not decidable at
extraction time and stays a CadQuery profile; `02b` then rejects it as a closed
CadQuery profile that drew no pending wire.

The CadQuery workplane reference is the receiver binding's current
`workplane_id`. `profile_id` is `<operation_id>:<ordinal>`; the ordinal is
program order within the operation.

## Rejection

Reject when:

- a required argument is missing;
- an optional argument name is not in the method signature;
- a sketch method receives a receiver that is not a CadQuery workplane;
- a literal point has the wrong arity or a non-finite number.
