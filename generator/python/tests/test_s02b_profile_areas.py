"""02b CadQuery profile-area tests.

A CadQuery profile area is a kernel measurement of the wire the sketch drew, so
the closed path runs the real kernel; the open and construction decisions are
pure and are pinned without one.
"""

from __future__ import annotations

import pytest

from cadqa_dataset_generator import s02b_profile_areas as profiles

CADQUERY_PROFILE: dict[str, object] = {
    "profile_id": "op:000001:0",
    "operation_id": "op:000001",
    "is_closed": True,
}


def capture(
    cadquery_profile: dict[str, object], value: object
) -> dict[str, object] | None:
    return profiles.capture_profile_area(
        program_id="cadqaprog:test",
        program_sha256="0" * 64,
        cadquery_profile=cadquery_profile,
        value=value,
    )


def test_closed_cadquery_profile_area_is_the_drawn_face() -> None:
    import cadquery as cq

    value = cq.Workplane("XY").circle(2)

    row = capture(CADQUERY_PROFILE, value)

    assert row is not None
    assert row["profile_id"] == "op:000001:0"
    assert row["area"] == pytest.approx(12.566370614)
    assert row["kernel_call"] == "BRepGProp.SurfaceProperties"


def test_open_point_set_has_no_area() -> None:
    open_point_set = {**CADQUERY_PROFILE, "is_closed": False}

    assert capture(open_point_set, object()) is None


def test_construction_sketch_draws_no_pending_wire() -> None:
    import cadquery as cq

    value = cq.Workplane("XY").circle(2, forConstruction=True)

    with pytest.raises(ValueError, match="drew no pending wire"):
        capture(CADQUERY_PROFILE, value)
