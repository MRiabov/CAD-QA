"""02b region capture tests.

The region solid is a kernel boolean difference, so these tests pin the choice of
difference and the row fields over a spy shape; the real kernel path is exercised
by `TestPipelineEndToEnd`.
"""

from __future__ import annotations

from dataclasses import dataclass, field

import pytest

from cadqa_dataset_generator import s02b_regions as regions


@dataclass
class FakeBox:
    xmin: float = 0.0
    ymin: float = 0.0
    zmin: float = 0.0
    xmax: float = 1.0
    ymax: float = 1.0
    zmax: float = 1.0


@dataclass
class FakePoint:
    x: float = 0.5
    y: float = 0.5
    z: float = 0.5


@dataclass
class FakeShape:
    name: str
    volume: float = 1.0
    area: float = 2.0
    solids: int = 1
    difference: FakeShape | None = None
    cuts: list[str] = field(default_factory=list)

    def cut(self, other: FakeShape) -> FakeShape:
        self.cuts.append(other.name)
        assert self.difference is not None, f"{self.name} has no difference result"
        return self.difference

    def Solids(self) -> list[object]:
        return [object() for _ in range(self.solids)]

    def Volume(self) -> float:
        return self.volume

    def Area(self) -> float:
        return self.area

    def BoundingBox(self) -> FakeBox:
        return FakeBox()

    def Center(self) -> FakePoint:
        return FakePoint()


def capture(
    *,
    before_state_id: str | None = "state:op:000001",
    before_shape: FakeShape | None,
    after_shape: FakeShape,
    volume_change: float | None,
) -> dict[str, object] | None:
    return regions.capture_region(
        program_id="cadqaprog:test",
        program_sha256="0" * 64,
        operation_id="op:000002",
        before_state_id=before_state_id,
        before_shape=before_shape,
        after_state_id="state:op:000002",
        after_shape=after_shape,
        volume_change=volume_change,
    )


def test_added_region_is_after_minus_before() -> None:
    difference = FakeShape("added", volume=2.5, area=7.5)
    after = FakeShape("after", difference=difference)

    row = capture(
        before_shape=FakeShape("before"),
        after_shape=after,
        volume_change=2.0,
    )

    assert after.cuts == ["before"]
    assert row is not None
    assert row["region_id"] == "region:op:000002:added"
    assert row["region_sign"] == "added"
    assert row["before_state_id"] == "state:op:000001"
    assert row["volume"] == 2.5
    assert row["area"] == 7.5
    assert row["bbox_min"] == {"x": 0.0, "y": 0.0, "z": 0.0}
    assert row["centroid"] == {"x": 0.5, "y": 0.5, "z": 0.5}


def test_first_state_region_is_the_after_state() -> None:
    after = FakeShape("after", volume=4.0, area=9.0)

    row = capture(
        before_state_id=None,
        before_shape=None,
        after_shape=after,
        volume_change=None,
    )

    assert after.cuts == []
    assert row is not None
    assert row["volume"] == 4.0
    assert row["before_state_id"] is None
    assert row["region_sign"] == "added"


def test_removed_region_is_before_minus_after() -> None:
    difference = FakeShape("removed", volume=1.5, area=3.0)
    before = FakeShape("before", difference=difference)

    row = capture(
        before_shape=before,
        after_shape=FakeShape("after"),
        volume_change=-1.5,
    )

    assert before.cuts == ["after"]
    assert row is not None
    assert row["region_sign"] == "removed"
    assert row["volume"] == 1.5


def test_material_changing_modify_is_a_region() -> None:
    difference = FakeShape("removed", volume=127.948, area=3.0)
    before = FakeShape("before", difference=difference)

    row = capture(
        before_shape=before,
        after_shape=FakeShape("after"),
        volume_change=-127.948,
    )

    assert before.cuts == ["after"]
    assert row is not None
    assert row["region_sign"] == "removed"
    assert row["volume"] == 127.948


def test_zero_change_has_no_region() -> None:
    before = FakeShape("before")
    after = FakeShape("after")

    assert capture(before_shape=before, after_shape=after, volume_change=0) is None
    assert before.cuts == []


def test_kernel_noise_has_no_region() -> None:
    before = FakeShape("before")
    after = FakeShape("after")

    assert (
        capture(before_shape=before, after_shape=after, volume_change=5.8e-11) is None
    )
    assert before.cuts == []


def test_opposite_difference_is_the_region_when_the_preferred_is_empty() -> None:
    before = FakeShape("before", difference=FakeShape("empty", solids=0))
    after = FakeShape("after", difference=FakeShape("added", volume=2.5))

    row = capture(before_shape=before, after_shape=after, volume_change=-1.0)

    assert before.cuts == ["after"]
    assert after.cuts == ["before"]
    assert row is not None
    assert row["region_sign"] == "added"
    assert row["volume"] == 2.5


def test_nonzero_change_with_empty_differences_is_a_failure() -> None:
    before = FakeShape("before", difference=FakeShape("empty", solids=0))
    after = FakeShape("after", difference=FakeShape("empty", solids=0))

    with pytest.raises(ValueError, match="no solid"):
        capture(
            before_shape=before,
            after_shape=after,
            volume_change=-1.0,
        )


def test_first_state_with_volume_change_is_a_failure() -> None:
    with pytest.raises(ValueError, match="first state"):
        capture(
            before_state_id=None,
            before_shape=None,
            after_shape=FakeShape("after"),
            volume_change=1.0,
        )


def test_operation_with_before_state_but_no_volume_change_is_a_failure() -> None:
    with pytest.raises(ValueError, match="no volume change"):
        capture(
            before_shape=FakeShape("before"),
            after_shape=FakeShape("after"),
            volume_change=None,
        )
