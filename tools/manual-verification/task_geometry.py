"""Canonical entity fingerprints for the dataset browser scene.

The browser matches a drawn face, edge, or vertex to a CAD graph entity by the
same geometric fingerprint the graph builder uses. The canonicalization rules
live in ``cadqa_dataset_generator.canonicalization``; the browser reuses them
instead of restating the hash, so a scene cannot disagree with the graph about
which entity it coloured.

This module imports no CAD kernel at module import time. It is a
manual-verification devtool; the generator never imports it.
"""

from __future__ import annotations

import sys
from pathlib import Path
from typing import Any

_GENERATOR_PYTHON = Path(__file__).resolve().parents[2] / "generator" / "python"
if _GENERATOR_PYTHON.is_dir() and str(_GENERATOR_PYTHON) not in sys.path:
    sys.path.insert(0, str(_GENERATOR_PYTHON))

from cadqa_dataset_generator.canonicalization import (
    fingerprint_sha256,
    point,
    round_double,
)

Point = tuple[float, float, float]


def _vector(value: Any) -> dict[str, float]:
    """A CadQuery or OCP vector as a canonical point object."""

    return point(value.x, value.y, value.z)


def _bbox(shape: Any) -> dict[str, Any]:
    """A bounding box as the canonical nested point object."""

    box = shape.BoundingBox()
    return {
        "min": point(box.xmin, box.ymin, box.zmin),
        "max": point(box.xmax, box.ymax, box.zmax),
    }


def face_fingerprint(face: Any) -> str:
    """The fingerprint hash of one face, exactly as ``02b`` computes it."""

    fields: dict[str, Any] = {
        "centroid": _vector(face.Center()),
        "area": round_double(face.Area()),
        "normal": _vector(face.normalAt()) if face.geomType() == "PLANE" else None,
        "bbox": _bbox(face),
    }
    return fingerprint_sha256("face", fields)


def edge_fingerprint(edge: Any) -> str:
    """The fingerprint hash of one edge, exactly as ``02b`` computes it.

    The endpoints are an unordered pair, as in ``02b``: a face traverses an
    edge in the opposite direction from the shape, so hashing them in call
    order would give one topological edge two IDs and no scene colour.
    """

    endpoints = sorted(
        (_vector(edge.startPoint()), _vector(edge.endPoint())),
        key=lambda endpoint: (endpoint["x"], endpoint["y"], endpoint["z"]),
    )
    fields: dict[str, Any] = {
        "start": endpoints[0],
        "end": endpoints[1],
        "length": round_double(edge.Length()),
        "centroid": _vector(edge.Center()),
    }
    return fingerprint_sha256("edge", fields)


def vertex_fingerprint(vertex: Any) -> str:
    """The fingerprint hash of one vertex, exactly as ``02b`` computes it."""

    return fingerprint_sha256("vertex", {"point": _vector(vertex.Center())})


def face_center(face: Any) -> Point:
    """The face centroid, used to place a clue label."""

    center = face.Center()
    return (round_double(center.x), round_double(center.y), round_double(center.z))


def edge_center(edge: Any) -> Point:
    """The edge midpoint, used to place a clue label."""

    start = edge.startPoint()
    end = edge.endPoint()
    return (
        round_double((start.x + end.x) / 2.0),
        round_double((start.y + end.y) / 2.0),
        round_double((start.z + end.z) / 2.0),
    )


def vertex_center(vertex: Any) -> Point:
    """The vertex point, used to place a clue label."""

    center = vertex.Center()
    return (round_double(center.x), round_double(center.y), round_double(center.z))
