"""02b execute CadQuery unit tests.

The process model and the CadQuery capture are exercised by the end-to-end
test, which needs the kernel. These tests pin the parts that are
pure functions over the runtime rows.
"""

from __future__ import annotations

import hashlib
import random
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq
import pytest

from cadqa_dataset_generator import s02b_execute_cadquery as stage
from cadqa_dataset_generator import s02b_point_probes as probes
from cadqa_dataset_generator.contracts import (
    S02aExtractCadqueryAstRequest,
    S02bExecuteCadqueryRequest,
)
from cadqa_dataset_generator.s02a_extract_cadquery_ast import run as run_02a
from cadqa_dataset_generator.schemas import NORMALIZED_PROGRAM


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
    center: FakePoint | None = None

    def startPoint(self) -> FakePoint:
        return self.start

    def endPoint(self) -> FakePoint:
        return self.end

    def Length(self) -> float:
        return self.length

    def Center(self) -> FakePoint:
        if self.center is not None:
            return self.center
        return FakePoint(
            (self.start.x + self.end.x) / 2,
            (self.start.y + self.end.y) / 2,
            (self.start.z + self.end.z) / 2,
        )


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
    assert forward["centroid"] == {"x": 0.0, "y": 0.0, "z": 0.0}
    assert stage.fingerprint_sha256("edge", forward) == stage.fingerprint_sha256(
        "edge", reverse
    )


def test_edge_fingerprint_separates_two_arcs_on_one_chord() -> None:
    start = FakePoint(-100.0, 12.0, -6.0)
    end = FakePoint(-90.0, 12.0, -6.0)
    upper = FakeEdge(start, end, 15.707963, FakePoint(-95.0, 12.0, -2.817))
    lower = FakeEdge(start, end, 15.707963, FakePoint(-95.0, 12.0, -9.183))

    assert stage._edge_fingerprint_fields(upper) != stage._edge_fingerprint_fields(
        lower
    )
    assert stage.fingerprint_sha256(
        "edge", stage._edge_fingerprint_fields(upper)
    ) != stage.fingerprint_sha256("edge", stage._edge_fingerprint_fields(lower))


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


PROBE_CONSTANTS = {
    "grid_mm": 0.1,
    "sampling_tolerance_mm": 0.1,
    "offset_limit_mm": 1.0,
    "attempt_limit": 32,
}


def draw_fixed(
    shape: object,
    rng: random.Random,
    sampling_tolerance_mm: float,
    offset_limit_mm: float,
) -> tuple[float, float, float]:
    return (1.0, 2.0, 3.0)


def draw_random(
    shape: object,
    rng: random.Random,
    sampling_tolerance_mm: float,
    offset_limit_mm: float,
) -> tuple[float, float, float]:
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
        **PROBE_CONSTANTS,
        classify=classify,
        draw=draw,
    )


def test_inside_probe_is_drawn_next_to_a_face() -> None:
    probes = capture(
        classify=classify_script([(True, BOX_MARGIN * 10), (False, BOX_MARGIN * 10)]),
        draw=draw_random,
    )

    assert [probe["probe_index"] for probe in probes] == [0, 1]
    assert probes[0]["is_inside"] is True
    assert probes[1]["is_inside"] is False
    assert probes[0]["point"] != probes[1]["point"]


def test_probe_skips_a_draw_with_the_wrong_label() -> None:
    # Probe 0's first draw is outside, so it is redrawn; probe 1's first draw is
    # outside and survives.
    probes = capture(
        classify=classify_script(
            [
                (False, BOX_MARGIN * 10),
                (True, BOX_MARGIN * 10),
                (False, BOX_MARGIN * 10),
            ]
        ),
        draw=draw_random,
    )

    assert [probe["probe_index"] for probe in probes] == [0, 1]
    assert probes[0]["is_inside"] is True
    assert probes[1]["is_inside"] is False


def test_probe_margin_keeps_a_probe_at_the_boundary() -> None:
    # Both probes survive when each is exactly at the margin, because the margin
    # is a strict lower bound.
    probes = capture(
        classify=classify_script([(True, BOX_MARGIN), (False, BOX_MARGIN)]),
        draw=draw_fixed,
    )

    assert [probe["probe_index"] for probe in probes] == [0, 1]
    assert probes[0]["distance_to_face_surface"] == BOX_MARGIN
    assert probes[1]["distance_to_face_surface"] == BOX_MARGIN
    assert probes[0]["margin"] == BOX_MARGIN


def test_probe_below_the_margin_is_redrawn() -> None:
    probes = capture(
        classify=classify_script(
            [
                (True, BOX_MARGIN * 0.5),
                (True, BOX_MARGIN * 10),
                (False, BOX_MARGIN * 10),
            ]
        ),
        draw=draw_random,
    )

    assert [probe["probe_index"] for probe in probes] == [0, 1]
    assert probes[0]["distance_to_face_surface"] == BOX_MARGIN * 10


def test_probe_without_a_surviving_draw_emits_no_row() -> None:
    probes = capture(
        classify=classify_script([(True, BOX_MARGIN * 0.1)]),
        draw=draw_fixed,
    )

    assert probes == []


def test_attempt_limit_leaves_only_the_outside_probe() -> None:
    probes = capture(
        classify=classify_script([(False, BOX_MARGIN * 10)]),
        draw=draw_random,
    )

    assert [probe["probe_index"] for probe in probes] == [1]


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

    assert first[0]["point"] == second[0]["point"]
    assert first[0]["point"] != other[0]["point"]
    assert first[0]["point"] != first[1]["point"]


def test_probe_points_sit_on_the_grid() -> None:
    probes = capture(
        classify=classify_script([(True, BOX_MARGIN * 10), (False, BOX_MARGIN * 10)]),
        draw=draw_fixed,
    )

    for probe in probes:
        for axis in ("x", "y", "z"):
            assert probe["point"][axis] * 10 == int(probe["point"][axis] * 10)


@dataclass
class FakeFace:
    x: float
    area: float

    def geomType(self) -> str:
        return "PLANE"

    def Center(self) -> FakeVector:
        return FakeVector(self.x, 0.0, 0.0)

    def Area(self) -> float:
        return self.area

    def normalAt(self) -> FakeVector:
        return FakeVector(0.0, 0.0, 1.0)

    def BoundingBox(self) -> object:
        return type(
            "FaceBox",
            (),
            {
                "xmin": self.x,
                "xmax": self.x,
                "ymin": 0.0,
                "ymax": 0.0,
                "zmin": 0.0,
                "zmax": 0.0,
            },
        )()


class FakeSolid:
    def __init__(self, faces: list[FakeFace]) -> None:
        self._faces = faces

    def Faces(self) -> list[FakeFace]:
        return self._faces

    def Edges(self) -> list[object]:
        return []

    def Vertices(self) -> list[object]:
        return []


def _cadquery_selector_row(category: str = "face") -> dict[str, Any]:
    return {
        "operation_id": "op:000002",
        "selector_id": "sel:op:000002:0",
        "selected_entity_category": category,
        "source_span": {
            "start_line": 5,
            "start_column": 6,
            "end_line": 5,
            "end_column": 21,
        },
    }


def test_selector_result_maps_values_to_sorted_entity_ids() -> None:
    first = FakeFace(1.0, 2.0)
    second = FakeFace(3.0, 4.0)
    shape = FakeSolid([first, second])
    _, lookup = stage.capture_entities("state:op:000001", shape)

    row = stage.capture_selector_result(
        "prog",
        "sha",
        _cadquery_selector_row(),
        "state:op:000001",
        [second, first, second],
        lookup,
    )

    expected = sorted(
        [
            stage.entity_key(
                "state:op:000001",
                "face",
                stage.fingerprint_sha256("face", stage._face_fingerprint_fields(first)),
            ),
            stage.entity_key(
                "state:op:000001",
                "face",
                stage.fingerprint_sha256(
                    "face", stage._face_fingerprint_fields(second)
                ),
            ),
        ]
    )
    assert row["selected_entity_ids"] == expected
    assert row["count"] == 2
    assert row["selector_result_id"] == "sres:op:000002:0"
    assert row["state_id"] == "state:op:000001"


def test_selector_result_rejects_an_unmapped_value() -> None:
    shape = FakeSolid([FakeFace(1.0, 2.0)])
    _, lookup = stage.capture_entities("state:op:000001", shape)

    try:
        stage.capture_selector_result(
            "prog",
            "sha",
            _cadquery_selector_row(),
            "state:op:000001",
            [FakeFace(9.0, 2.0)],
            lookup,
        )
    except stage.RuntimeFailure as exc:
        assert exc.error_kind == "unmapped_entity"
    else:
        raise AssertionError("an unmapped selected value must reject the program")


class _CadQueryWorkplane:
    """A CadQuery workplane whose `val()` the classifier must never read."""

    objects: tuple[object, ...] = ()

    def val(self) -> object:
        raise AssertionError("classification must not read val() of a workplane")


def test_cadquery_workplane_is_classified_from_its_runtime_value() -> None:
    assert stage._classify(_CadQueryWorkplane()) == "workplane"


def _normalized_row(text: str) -> dict[str, str]:
    canonical = text if text.endswith("\n") else text + "\n"
    digest = hashlib.sha256(canonical.encode()).hexdigest()
    return {
        "program_id": f"cadqaprog:{digest}",
        "program_sha256": digest,
        "raw_program_sha256": digest,
        "normalization_version": "01d-v1",
        "canonical_text": canonical,
        "cadevolve_program_family_id": "family:0",
    }


def _run_02a(tmp_path: Path, text: str) -> tuple[Path, dict[str, Any]]:
    normalized = tmp_path / "normalized.parquet"
    row = _normalized_row(text)
    pq.write_table(
        pa.Table.from_pylist([row], schema=NORMALIZED_PROGRAM),
        normalized,
    )
    result = run_02a(
        S02aExtractCadqueryAstRequest(
            artifact_identity_sha256="a" * 64,
            generator_version="test",
            normalized_part_paths=[str(normalized)],
            output_directory=str(tmp_path / "02a"),
            shard_index=0,
        )
    )
    ast_directory = Path(result.ast_part_directory)
    program_row = pq.read_table(ast_directory / "ast_program.parquet").to_pylist()[0]
    return ast_directory, {**row, "ast_status": program_row["ast_status"]}


def _execute(text: str, tmp_path: Path) -> dict[str, list[dict[str, Any]]]:
    ast_directory, program = _run_02a(tmp_path, text)
    assert program["ast_status"] == "success"
    return stage.execute(
        program,
        ast_directory,
        S02bExecuteCadqueryRequest(
            artifact_identity_sha256="b" * 64,
            generator_version="test",
            normalized_part_path=str(tmp_path / "normalized.parquet"),
            ast_part_directory=str(ast_directory),
            output_directory=str(tmp_path / "02b"),
            max_anchor_class_size=8,
            probe_grid_mm=0.1,
            probe_sampling_tolerance_mm=0.1,
            probe_offset_limit_mm=1.0,
            probe_attempt_limit=32,
        ),
    )


def test_profile_area_has_one_row_per_sketch_run(tmp_path: Path) -> None:
    """A two-call sketch is one CadQuery profile measured as the enclosed area."""

    rows = _execute(
        "import cadquery as cq\n"
        "\n"
        'wp = cq.Workplane("XY")\n'
        "a = wp.circle(2)\n"
        "b = a.circle(1)\n"
        "result = b.extrude(1)\n",
        tmp_path,
    )

    areas = rows["runtime_profile_areas.parquet"]
    assert [row["profile_id"] for row in areas] == ["op:000002:0"]
    assert areas[0]["area"] == pytest.approx(9.4247779608)


def test_self_intersecting_profile_fails_the_program(tmp_path: Path) -> None:
    """A closed wire that does not bound a valid face is not given area zero."""

    with pytest.raises(stage.RuntimeFailure) as caught:
        _execute(
            "import cadquery as cq\n"
            "\n"
            'wp1 = cq.Workplane("XY")\n'
            "wp2 = wp1.polyline([[-2, 0], [-1, 1], [0, 0], [1, -1], [2, 0]])\n"
            "wp3 = wp2.close()\n"
            "result = wp3.extrude(1)\n",
            tmp_path,
        )

    assert caught.value.error_kind == "geometry_capture"
    assert "does not bound a valid face" in caught.value.message


def test_selector_after_a_modifier_binds_to_the_modifier_state(tmp_path: Path) -> None:
    """A later operation must not rebind a state-producing result to its receiver."""

    rows = _execute(
        "import cadquery as cq\n"
        "\n"
        'wp1 = cq.Workplane("XY")\n'
        "wp2 = wp1.box(200, 33, 36)\n"
        'wp3 = wp2.faces(">Y")\n'
        "wp4 = wp3.workplane()\n"
        "wp5 = wp4.rect(194, 30)\n"
        "wp6 = wp5.cutBlind(-30)\n"
        'wp7 = wp6.edges("|Z")\n'
        "wp8 = wp7.fillet(1)\n"
        "result = wp8\n",
        tmp_path,
    )

    selectors = {row["selector_id"]: row for row in rows["runtime_selectors.parquet"]}
    assert selectors["sel:op:000006:0"]["state_id"] == "state:op:000005"
    effects = {row["operation_id"]: row for row in rows["runtime_effects.parquet"]}
    assert effects["op:000007"]["before_state_id"] == "state:op:000005"
    assert effects["op:000007"]["after_state_id"] == "state:op:000007"
