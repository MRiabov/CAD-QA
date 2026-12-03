"""02b CadQuery profile-area tests.

A CadQuery profile area is a kernel measurement of the sketch's whole pending
wire set, so the closed runs execute the real kernel; the open decision is pure
and is pinned without one.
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


def test_02b_cadquery_profile_area_is_the_enclosed_area() -> None:
    import cadquery as cq

    ring = cq.Workplane("XY")
    outer = ring.circle(2)
    inner = outer.circle(1)
    ring_row = capture(CADQUERY_PROFILE, inner)
    assert ring_row is not None
    assert ring_row["area"] == pytest.approx(9.4247779608)

    overlap = cq.Workplane("XY")
    first_rect = overlap.rect(5, 5)
    moved = first_rect.center(3, 3)
    second_rect = moved.rect(5, 5)
    overlap_row = capture(CADQUERY_PROFILE, second_rect)
    assert overlap_row is not None
    assert overlap_row["area"] == pytest.approx(46.0)

    disjoint = cq.Workplane("XY")
    plate = disjoint.rect(5, 5)
    offset = plate.center(5, 0)
    disk = offset.circle(1)
    disjoint_row = capture(CADQUERY_PROFILE, disk)
    assert disjoint_row is not None
    assert disjoint_row["area"] == pytest.approx(28.1415926536)


def test_offset_workplane_ignores_the_receiver_pending_wire() -> None:
    import cadquery as cq

    base = cq.Workplane("YZ").circle(30)
    offset = base.workplane(offset=197)
    cad_query_profile = offset.circle(33)

    row = capture(CADQUERY_PROFILE, cad_query_profile)

    assert row is not None
    assert row["area"] == pytest.approx(3421.194399)


def test_open_point_set_has_no_area() -> None:
    open_point_set = {**CADQUERY_PROFILE, "is_closed": False}

    assert capture(open_point_set, object()) is None


def test_construction_sketch_draws_no_pending_wire() -> None:
    import cadquery as cq

    value = cq.Workplane("XY").circle(2, forConstruction=True)

    with pytest.raises(ValueError, match="drew no pending wire"):
        capture(CADQUERY_PROFILE, value)


def test_self_intersecting_profile_is_not_measured() -> None:
    import cadquery as cq

    value = (
        cq.Workplane("XY")
        .polyline([(-2.0, 0.0), (-1.0, 1.0), (0.0, 0.0), (1.0, -1.0), (2.0, 0.0)])
        .close()
    )

    with pytest.raises(ValueError, match="does not bound a valid face"):
        capture(CADQUERY_PROFILE, value)


def test_profile_area_that_rounds_to_zero_is_not_measured() -> None:
    import cadquery as cq

    value = cq.Workplane("XY").circle(1e-5)

    with pytest.raises(ValueError, match="no positive area"):
        capture(CADQUERY_PROFILE, value)
