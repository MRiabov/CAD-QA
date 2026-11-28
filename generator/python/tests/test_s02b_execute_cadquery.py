"""02b execute CadQuery unit tests.

The process model and the CadQuery capture are exercised by the end-to-end
test, which needs the kernel. These tests pin the parts that are
pure functions over the runtime rows.
"""

from __future__ import annotations

import random
from dataclasses import dataclass
from typing import Any

from cadqa_dataset_generator import s02b_execute_cadquery as stage
from cadqa_dataset_generator import s02b_point_probes as probes


@dataclass
class FakePoint:
    x: float
    y: float
    z: float


@dataclass
class FakeEdge:
    start: FakePoint
    end: FakePoint
    length: float

    def startPoint(self) -> FakePoint:
        return self.start

    def endPoint(self) -> FakePoint:
        return self.end

    def Length(self) -> float:
        return self.length


@dataclass
class FakeShape:
    solids: int
    volume: float = 1.0

    def Solids(self) -> list[object]:
        return [object() for _ in range(self.solids)]

    def Volume(self) -> float:
        return self.volume

    def Faces(self) -> list[object]:
        return []


def test_solid_state_requires_a_solid_not_a_volume() -> None:
    degenerate = FakeShape(solids=1, volume=0.0)
    shell = FakeShape(solids=0, volume=0.0)

    assert stage._is_solid_state(degenerate)
    assert not stage._is_solid_state(shell)
    assert not stage._is_solid_state(42)


def test_edge_fingerprint_is_orientation_independent() -> None:
    start = FakePoint(0.0, 0.0, -2.5)
    end = FakePoint(0.0, 0.0, 2.5)
    forward = stage._edge_fingerprint_fields(FakeEdge(start, end, 5.0))
    reverse = stage._edge_fingerprint_fields(FakeEdge(end, start, 5.0))

    assert forward == reverse
    assert forward["start"] == {"x": 0.0, "y": 0.0, "z": -2.5}
    assert forward["end"] == {"x": 0.0, "y": 0.0, "z": 2.5}
    assert stage.fingerprint_sha256("edge", forward) == stage.fingerprint_sha256(
        "edge", reverse
    )


@dataclass
class FakeVector:
    x: float
    y: float
    z: float

    def toTuple(self) -> tuple[float, float, float]:
        return (self.x, self.y, self.z)


@dataclass
class FakeBox:
    """The three shape calls the probe sampler makes."""

    half: float = 5.0

    def BoundingBox(self) -> object:
        return type(
            "Box",
            (),
            {
                "xmin": -self.half,
                "xmax": self.half,
                "ymin": -self.half,
                "ymax": self.half,
                "zmin": -self.half,
                "zmax": self.half,
            },
        )()

    def Center(self) -> FakeVector:
        return FakeVector(0.0, 0.0, 0.0)

    def tessellate(
        self, tolerance: float
    ) -> tuple[list[FakeVector], list[tuple[int, int, int]]]:
        return (
            [
                FakeVector(-self.half, -self.half, -self.half),
                FakeVector(self.half, -self.half, -self.half),
                FakeVector(self.half, self.half, -self.half),
            ],
            [(0, 1, 2)],
        )


BOX = FakeBox()
BOX_BBOX = stage._bbox(BOX)
# The margin the recorder stores is rounded to nine decimals, so the boundary
# case compares against the same rounded value the code does.
BOX_MARGIN = stage.round_double(
    probes.CLEAR_CASE_MULTIPLIER * probes.GEOMETRIC_TOLERANCE * (300**0.5)
)


def draw_fixed(shape: object, rng: random.Random) -> tuple[float, float, float]:
    return (1.0, 2.0, 3.0)


def draw_random(shape: object, rng: random.Random) -> tuple[float, float, float]:
    return (rng.uniform(0.0, 10.0), rng.uniform(0.0, 10.0), rng.uniform(0.0, 10.0))


def classify_script(labels: list[tuple[bool, float]]) -> Any:
    """Return a classifier that plays one label per call, repeating the last."""

    calls = {"index": 0}

    def classify(
        shape: object, coordinates: object, diagonal: float
    ) -> tuple[bool, float]:
        index = min(calls["index"], len(labels) - 1)
        calls["index"] += 1
        return labels[index]

    return classify


def capture(
    *,
    classify: Any,
    draw: Any,
    program_sha256: str = "0" * 64,
) -> list[dict[str, Any]]:
    return probes.capture_point_probes(
        program_id="cadqaprog:" + "0" * 64,
        program_sha256=program_sha256,
        state_id="state:op:000001",
        shape=BOX,
        bbox=BOX_BBOX,
        span=None,
        classify=classify,
        draw=draw,
    )


def test_probe_margin_keeps_a_probe_at_the_boundary() -> None:
    # Probe 0 is below the margin and is dropped. Probe 1's first draw is above
    # it and survives, because the margin is a strict lower bound.
    probes = capture(
        classify=classify_script(
            [(True, BOX_MARGIN * 0.5), (False, BOX_MARGIN), (False, BOX_MARGIN * 2)]
        ),
        draw=draw_fixed,
    )

    assert [probe["probe_index"] for probe in probes] == [1]
    assert probes[0]["is_inside"] is False
    assert probes[0]["distance_to_face_surface"] == BOX_MARGIN
    assert probes[0]["margin"] == BOX_MARGIN


def test_probe_without_a_surviving_draw_emits_no_row() -> None:
    probes = capture(
        classify=classify_script([(True, BOX_MARGIN * 0.1)]),
        draw=draw_fixed,
    )

    assert probes == []


def test_second_probe_takes_the_opposite_label() -> None:
    probes = capture(
        classify=classify_script(
            [(True, BOX_MARGIN * 10), (True, BOX_MARGIN * 10), (False, BOX_MARGIN * 10)]
        ),
        draw=draw_random,
    )

    assert [probe["probe_index"] for probe in probes] == [0, 1]
    assert probes[0]["is_inside"] is True
    assert probes[1]["is_inside"] is False


def test_attempt_limit_leaves_only_the_centroid_probe() -> None:
    probes = capture(
        classify=classify_script([(True, BOX_MARGIN * 10), (True, BOX_MARGIN * 10)]),
        draw=draw_random,
    )

    assert [probe["probe_index"] for probe in probes] == [0]


def test_probe_draw_is_seeded_by_the_program_and_state() -> None:
    first = capture(
        classify=classify_script([(True, BOX_MARGIN * 10), (False, BOX_MARGIN * 10)]),
        draw=draw_random,
    )
    second = capture(
        classify=classify_script([(True, BOX_MARGIN * 10), (False, BOX_MARGIN * 10)]),
        draw=draw_random,
    )
    other = capture(
        program_sha256="1" * 64,
        classify=classify_script([(True, BOX_MARGIN * 10), (False, BOX_MARGIN * 10)]),
        draw=draw_random,
    )

    assert first[1]["point"] == second[1]["point"]
    assert first[1]["point"] != other[1]["point"]


def test_probe_points_sit_on_the_grid() -> None:
    probes = capture(
        classify=classify_script([(True, BOX_MARGIN * 10), (False, BOX_MARGIN * 10)]),
        draw=draw_fixed,
    )

    for probe in probes:
        for axis in ("x", "y", "z"):
            assert probe["point"][axis] * 10 == int(probe["point"][axis] * 10)
