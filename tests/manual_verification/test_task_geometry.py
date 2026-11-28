"""Tests that the browser entity fingerprints match the 02b canonicalization."""

from __future__ import annotations

import sys
from pathlib import Path
from typing import Any, NamedTuple

import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from task_geometry import edge_fingerprint, face_fingerprint

from cadqa_dataset_generator.canonicalization import fingerprint_sha256
from cadqa_dataset_generator.s02b_execute_cadquery import (
    _edge_fingerprint_fields,
    _face_fingerprint_fields,
)


class Vector(NamedTuple):
    x: float
    y: float
    z: float


class FakeEdge:
    """One straight edge with the three accessors the hash reads."""

    def __init__(self, start: Vector, end: Vector) -> None:
        self.start = start
        self.end = end

    def startPoint(self) -> Vector:
        return self.start

    def endPoint(self) -> Vector:
        return self.end

    def Length(self) -> float:
        return 10.0

    def Center(self) -> Vector:
        return Vector(
            (self.start.x + self.end.x) / 2.0,
            (self.start.y + self.end.y) / 2.0,
            (self.start.z + self.end.z) / 2.0,
        )


def test_a_browser_face_fingerprint_matches_02b() -> None:
    pytest.importorskip("cadquery")
    import cadquery as cq

    shape: Any = cq.Workplane("XY").box(10, 20, 30).val()
    for face in shape.Faces():
        assert face_fingerprint(face) == fingerprint_sha256(
            "face", _face_fingerprint_fields(face)
        )


def test_a_browser_edge_fingerprint_matches_02b() -> None:
    pytest.importorskip("cadquery")
    import cadquery as cq

    shape: Any = cq.Workplane("XY").box(10, 20, 30).val()
    for edge in shape.Edges():
        assert edge_fingerprint(edge) == fingerprint_sha256(
            "edge", _edge_fingerprint_fields(edge)
        )


def test_an_edge_fingerprint_does_not_depend_on_direction() -> None:
    start = Vector(0.0, 0.0, 0.0)
    end = Vector(10.0, 0.0, 0.0)
    forward = FakeEdge(start, end)
    reverse = FakeEdge(end, start)

    assert edge_fingerprint(forward) == edge_fingerprint(reverse)
    assert edge_fingerprint(forward) == fingerprint_sha256(
        "edge", _edge_fingerprint_fields(forward)
    )
