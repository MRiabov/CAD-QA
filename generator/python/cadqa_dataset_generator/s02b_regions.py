"""02b region capture for one solid state producing operation.

A region is the material one operation changes. The sign is the sign of the
material difference, not the AST feature kind. The preferred direction is the
sign of the operation's measured volume change: ``after - before`` for a
positive change and ``before - after`` for a negative change. When that
direction has no solid but the opposite direction does, the opposite is the
material the operation changed; a compound receiver can be invalid, so its
volume change is not a reliable direction. A first state is the after state and
is added. A zero change has no region
(``docs/dataset/implementation/pipeline/02b-execute-cadquery.md``).

`02c` is Go and cannot import CadQuery, so it copies these rows instead of
deriving them from consecutive states. A boolean difference that fails, or that
produces no solid in either direction while the volume change is non-zero, is a
`geometry_capture` failure. A zero change has no region row, and its effect
records a zero volume change.
"""

from __future__ import annotations

from typing import Any

from cadqa_dataset_generator.canonicalization import point, round_double

# A change below this magnitude is kernel noise, not material. The same
# threshold is `volumeTolerance` in `02c`'s material_change.go.
VOLUME_TOLERANCE = 1e-9


def _bbox(shape: Any) -> tuple[dict[str, float], dict[str, float]]:
    box = shape.BoundingBox()
    return (
        point(box.xmin, box.ymin, box.zmin),
        point(box.xmax, box.ymax, box.zmax),
    )


def _difference(after: Any, before: Any) -> Any:
    """Return the kernel boolean difference without swallowing a kernel failure."""

    return after.cut(before)


def capture_region(
    *,
    program_id: str,
    program_sha256: str,
    operation_id: str,
    before_state_id: str | None,
    before_shape: Any | None,
    after_state_id: str,
    after_shape: Any,
    volume_change: float | None,
) -> dict[str, Any] | None:
    """Return the region row of one operation, or None for a zero change.

    The sign comes from the material difference, not from the AST feature kind,
    so a material-changing `modify` such as a fillet or chamfer is a region like
    any other operation. The measured change chooses the preferred difference
    direction; if that direction is empty and the opposite is not, the opposite
    is the material the operation changed.
    """

    if before_shape is None:
        if volume_change is not None:
            raise ValueError("a first state has no volume change")
        sign = "added"
        solid = after_shape
    else:
        if volume_change is None:
            raise ValueError("an operation with a before state has no volume change")
        if abs(volume_change) < VOLUME_TOLERANCE:
            return None
        sign = "added" if volume_change > 0 else "removed"
        solid = _region_difference(sign, before_shape, after_shape)
        if len(solid.Solids()) == 0:
            alternate = "removed" if sign == "added" else "added"
            alternate_solid = _region_difference(alternate, before_shape, after_shape)
            if len(alternate_solid.Solids()) == 0:
                raise ValueError(
                    f"the region boolean difference produced no solid for "
                    f"operation {operation_id} at volume change {volume_change}"
                )
            sign = alternate
            solid = alternate_solid
    bbox_min, bbox_max = _bbox(solid)
    center = solid.Center()
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "region_id": f"region:{operation_id}:{sign}",
        "operation_id": operation_id,
        "region_sign": sign,
        "before_state_id": before_state_id,
        "after_state_id": after_state_id,
        "volume": round_double(solid.Volume()),
        "area": round_double(solid.Area()),
        "bbox_min": bbox_min,
        "bbox_max": bbox_max,
        "centroid": point(center.x, center.y, center.z),
    }


def _region_difference(sign: str, before_shape: Any, after_shape: Any) -> Any:
    if sign == "added":
        return _difference(after_shape, before_shape)
    return _difference(before_shape, after_shape)
