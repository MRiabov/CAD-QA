# AST profiles

**Parent:** [`../algorithm/pipeline.md`](../algorithm/pipeline.md).

## CadQuery profile

| Field | Field type | Origin | Required | Meaning | Consumer |
|---|---|---|---|---|---|
| `profile_id` | string | AST | yes | `{operation_id}:{ordinal}`; the closing call's ID and `0`. | 02c |
| `operation_id` | string | AST | yes | The sketch's last call that adds a wire. | 02b, 02c |
| `profile_kind` | ProfileKind | AST | yes | The run's one CadQuery profile kind, or `other` when its calls differ. | 02c |
| `dimensions` | map of string to AstExpression | AST | yes | Unevaluated dimensions of the closing call. | 02c |
| `points` | list of Point2D | AST | no | Fixed points of the closing call. | 02c |
| `is_closed` | boolean | AST | yes | Every wire in the run is closed. | 02c |
| `workplane_id` | string or null | AST | no | CadQuery workplane of the closing call. | 02c |
| `source_span` | SourceSpan | AST | yes | Span of the closing call. | review |

A CadQuery profile is one sketch run, not one call. A run is a maximal sequence
of calls that add wires to one CadQuery workplane context; it ends when a
solid-producing operation consumes the pending set, or when the program ends.
Every run is one CadQuery profile, consumed or not.

- A call adds a wire when it is a CadQuery profile method (`circle`, `rect`,
  `ellipse`, `polygon`, `slot2D`, `offset2D`) or a wire-finalizing sketch method
  (`wire`, `close`). The other sketch methods add pending edges; the later
  `wire` or `close` adds the wire.
- `center` and `pushPoints` set reference points only; they add no wire and are
  not a CadQuery profile.
- A `forConstruction=True` call keeps its wire out of the pending set (`EX-28`);
  it is not a CadQuery profile and does not close a run.
- The run's identity is its last call that adds a wire. `profile_kind` is the
  run's one CadQuery profile kind when every wire comes from calls of the same
  CadQuery profile kind, and `other` when the calls differ or a wire-finalizing
  call builds a wire. `dimensions`, `points`, and `source_span` are the closing
  call's; an earlier call keeps its own operation record.
- `is_closed` is true when every wire in the run is closed. A run with an open
  wire has no area row.

## Mapping

- CadQuery profile methods: `circle`, `rect`, `ellipse`, `polygon`, `slot2D`,
  `offset2D`, `pushPoints`.
- Wire-finalizing sketch methods: `wire`, `close`.

The derivation tables, point models, and literal-point rules are in
[`CadQuery shape and profile derivation`](../algorithm/shape-derivation.md).
`profile_id` uses `<operation_id>:<ordinal>`; the ordinal is the program order
within the operation. A sketch run has one CadQuery profile, so its ordinal is
`0`. `workplane_id` is the receiver binding's current CadQuery workplane.
