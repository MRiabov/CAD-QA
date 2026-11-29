"""02b CadQuery profile-area capture for one sketch run.

A CadQuery profile is the pending wire set a sketch draws, measured at the
sketch's last call that adds a wire, before the solid-producing operation
consumes it (``docs/dataset/implementation/pipeline/02b-execute-cadquery.md``,
``EX-33``).

The area is the region the whole wire set encloses: the kernel builds the faces
from all wires and the faces are fused, so an overlapping wire counts once and a
contained wire is a hole. Summing the faces instead would double-count an
overlap, and the consuming solid cannot supply it because ``extrude`` of the two
overlapping rectangles adds 46 while ``cutBlind`` removes 50.

`02c` is Go and cannot import CadQuery, so it cannot measure this; it copies the
rows. A closed CadQuery profile whose pending wires do not form a face is a
``geometry_capture`` failure: the AST recorded the run, so the kernel must have
produced the wires it promised. An open run has no row.
"""

from __future__ import annotations

from typing import Any

from cadqa_dataset_generator.canonicalization import round_double

# Kernel operation that produces the number: the area of each fused face is read
# through this OCP call.
KERNEL_CALL = "BRepGProp.SurfaceProperties"


def capture_profile_area(
    *,
    program_id: str,
    program_sha256: str,
    cadquery_profile: dict[str, Any],
    value: Any,
) -> dict[str, Any] | None:
    """Return one CadQuery profile area row, or None for an open run."""

    if not cadquery_profile["is_closed"]:
        return None
    import cadquery as cq

    wires = list(value.ctx.pendingWires)
    if not wires:
        raise ValueError(
            f"closed CadQuery profile {cadquery_profile['profile_id']} drew no pending wire"
        )
    faces = cq.Face.makeFromWires(wires[0], wires[1:]).Faces()
    if not faces:
        raise ValueError(
            f"closed CadQuery profile {cadquery_profile['profile_id']} encloses no face"
        )
    fused = faces[0]
    for face in faces[1:]:
        fused = fused.fuse(face)
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "profile_id": cadquery_profile["profile_id"],
        "operation_id": cadquery_profile["operation_id"],
        "area": round_double(fused.Area()),
        "kernel_call": KERNEL_CALL,
    }
