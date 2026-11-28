"""02b region capture for one solid state producing operation.

A region is the material one operation changes. The solid is the after state for
a construction or a first state, ``after - before`` for added material, and
``before - after`` for removed material
(``docs/dataset/implementation/pipeline/02b-execute-cadquery.md``).

`02c` is Go and cannot import CadQuery, so it copies these rows instead of
deriving them from consecutive states. A boolean difference that does not
complete, or that produces no solid while the two states differ in volume, is a
`geometry_capture` failure. A difference that produces no solid because the
operation changed no material is a volume-neutral operation: it has no region
row, and its effect records a zero volume change.
"""

from __future__ import annotations

from typing import Any

from cadqa_dataset_generator.canonicalization import point, round_double

REGION_SIGN_BY_FEATURE_KIND = {
    "add_material": "added",
    "construction": "added",
    "remove_material": "removed",
}


def region_sign(feature_kind: str) -> str | None:
    """Return the region sign of one feature kind, or None when it has no region."""

    return REGION_SIGN_BY_FEATURE_KIND.get(feature_kind)


def _bbox(shape: Any) -> tuple[dict[str, float], dict[str, float]]:
    box = shape.BoundingBox()
    return (
        point(box.xmin, box.ymin, box.zmin),
        point(box.xmax, box.ymax, box.zmax),
    )


def _difference(after: Any, before: Any) -> Any:
    """Return the kernel boolean difference without swallowing a kernel failure."""

    return after.cut(before)


def _same_material(before: Any, after: Any) -> bool:
    """Report whether two consecutive states hold the same amount of material."""

    return round_double(before.Volume()) == round_double(after.Volume())


def capture_region(
    *,
    program_id: str,
    program_sha256: str,
    operation_id: str,
    feature_kind: str,
    before_state_id: str | None,
    before_shape: Any | None,
    after_state_id: str,
    after_shape: Any,
) -> dict[str, Any] | None:
    """Return the region row of one operation, or None for a `modify` feature."""

    sign = region_sign(feature_kind)
    if sign is None:
        return None
    if sign == "added":
        solid = (
            after_shape
            if before_shape is None
            else _difference(after_shape, before_shape)
        )
    else:
        if before_shape is None:
            raise ValueError("a remove_material operation has no before state")
        solid = _difference(before_shape, after_shape)
    if len(solid.Solids()) == 0:
        if before_shape is not None and _same_material(before_shape, after_shape):
            # The operation is volume-neutral: no material changed, so there is
            # no region to describe. Its effect row records a zero change.
            return None
        raise ValueError("the region boolean difference produced no solid")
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
