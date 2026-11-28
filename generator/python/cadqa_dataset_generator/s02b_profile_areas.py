"""02b CadQuery profile-area capture for one sketch operation.

A CadQuery profile area is the area of the planar face or faces the sketch
operation draws on its CadQuery workplane, before the solid-producing operation
consumes it (``docs/dataset/implementation/pipeline/02b-execute-cadquery.md``).

`02c` is Go and cannot import CadQuery, so it cannot measure this; it copies the
rows. A closed CadQuery profile that draws no live pending wire is a `geometry_capture`
failure: the CadQuery profile exists in the AST extraction result, so the kernel must have
produced the wire it promised. An open point set (`pushPoints`) draws no face by
design and has no row.
"""

from __future__ import annotations

from typing import Any

from cadqa_dataset_generator.canonicalization import round_double

# Kernel operation that produces the number: CadQuery builds the face from the
# pending wire, and `Face.Area()` reads it through this OCP call.
KERNEL_CALL = "BRepGProp.SurfaceProperties"


def _live_wire_objects(value: Any) -> list[Any]:
    """Return the wires this sketch call added to its CadQuery workplane's pending set.

    CadQuery marks construction geometry by keeping the drawn wire out of
    `pendingWires`, so membership is the construction test. The CadQuery workplane wraps
    the same kernel wire in a new Python object, so the comparison is `isSame`,
    not `is`.
    """

    import cadquery as cq

    pending = list(value.ctx.pendingWires)
    live: list[Any] = []
    for obj in value.objects:
        if not isinstance(obj, cq.Wire):
            continue
        if any(obj.isSame(wire) for wire in pending):
            live.append(obj)
    return live


def capture_profile_area(
    *,
    program_id: str,
    program_sha256: str,
    cadquery_profile: dict[str, Any],
    value: Any,
) -> dict[str, Any] | None:
    """Return one CadQuery profile area row, or None for an open point set."""

    if not cadquery_profile["is_closed"]:
        return None
    live = _live_wire_objects(value)
    if not live:
        raise ValueError(
            f"closed CadQuery profile {cadquery_profile['profile_id']} drew no pending wire"
        )
    import cadquery as cq

    area = sum(cq.Face.makeFromWires(wire).Area() for wire in live)
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "profile_id": cadquery_profile["profile_id"],
        "operation_id": cadquery_profile["operation_id"],
        "area": round_double(area),
        "kernel_call": KERNEL_CALL,
    }
