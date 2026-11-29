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
rows. A closed CadQuery profile whose pending wires do not form a valid
positive-area face is a ``geometry_capture`` failure: the AST recorded the run,
so the kernel must have produced the wires it promised. An open run has no row.
"""

from __future__ import annotations

import math
from typing import Any

from cadqa_dataset_generator.canonicalization import round_double

# Kernel operation that produces the number: the area of each fused face is read
# through this OCP call.
KERNEL_CALL = "BRepGProp.SurfaceProperties"

# A wire counts as lying on the current CadQuery workplane when its center is
# this close to that plane. The tolerance is a kernel-space distance in
# millimetres; the programs place planes on exact multiples, so the bound only
# absorbs float noise.
PLANE_TOLERANCE = 1e-6


def _pending_wires_on_current_plane(value: Any) -> list[Any]:
    """Return the pending wires that lie on the current workplane.

    An offset CadQuery workplane keeps the receiver's pending wires in the same
    CadQuery context. A later CadQuery profile call on the offset plane
    would otherwise hand the kernel a set that spans two parallel planes, and the
    kernel rejects the non-planar set. A CadQuery profile run is on one plane, so
    the wires measured for it are the pending wires that lie on that plane.
    """

    plane = value.plane
    wires: list[Any] = []
    for wire in value.ctx.pendingWires:
        offset = plane.zDir.dot(wire.Center()) - plane.zDir.dot(plane.origin)
        if abs(offset) <= PLANE_TOLERANCE:
            wires.append(wire)
    return wires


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

    wires = _pending_wires_on_current_plane(value)
    if not wires:
        raise ValueError(
            f"closed CadQuery profile {cadquery_profile['profile_id']} drew no pending wire"
        )
    face = cq.Face.makeFromWires(wires[0], wires[1:])
    if not face.isValid():
        raise ValueError(
            f"closed CadQuery profile {cadquery_profile['profile_id']} "
            "does not bound a valid face"
        )
    faces = face.Faces()
    if not faces:
        raise ValueError(
            f"closed CadQuery profile {cadquery_profile['profile_id']} encloses no face"
        )
    fused = faces[0]
    for part in faces[1:]:
        fused = fused.fuse(part)
    area = round_double(fused.Area())
    if not math.isfinite(area) or area <= 0:
        raise ValueError(
            f"closed CadQuery profile {cadquery_profile['profile_id']} "
            f"encloses no positive area (measured {area})"
        )
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "profile_id": cadquery_profile["profile_id"],
        "operation_id": cadquery_profile["operation_id"],
        "area": area,
        "kernel_call": KERNEL_CALL,
    }
