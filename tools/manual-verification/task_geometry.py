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

import math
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


def seam_entity_fingerprints(shape: Any) -> tuple[set[str], set[str]]:
    """The seam-edge and seam-endpoint fingerprints of one shape.

    A seam edge is an edge with one adjacent face: the kernel stores the seam
    of a periodic surface as one edge rather than two. A seam endpoint is a
    vertex on such an edge. ``task-structure.md`` section 2.1 excludes both
    from a candidate set, a reference set, and a narrowing count, so the scene
    must exclude them too; otherwise a reviewer sees a representation artifact
    the task cannot use.
    """

    from OCP.TopAbs import TopAbs_EDGE, TopAbs_FACE  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopExp import TopExp  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopTools import TopTools_IndexedDataMapOfShapeListOfShape  # pyrefly: ignore[missing-module-attribute]

    edge_faces = TopTools_IndexedDataMapOfShapeListOfShape()
    TopExp.MapShapesAndAncestors_s(
        shape.wrapped, TopAbs_EDGE, TopAbs_FACE, edge_faces
    )
    seam_edges: set[str] = set()
    seam_vertices: set[str] = set()
    for edge in shape.Edges():
        faces = list(edge_faces.FindFromIndex(edge_faces.FindIndex(edge.wrapped)))
        if len(faces) == 2 and not faces[0].IsSame(faces[1]):
            continue
        seam_edges.add(edge_fingerprint(edge))
        for endpoint in (edge.startPoint(), edge.endPoint()):
            seam_vertices.add(
                fingerprint_sha256(
                    "vertex", {"point": point(endpoint.x, endpoint.y, endpoint.z)}
                )
            )
    return seam_edges, seam_vertices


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


def vertex_is_real_corner(shape: Any, vertex: Any) -> bool:
    """Whether a vertex is a geometric corner, not a seam or split endpoint.

    A B-rep vertex can sit in the middle of a straight edge, or at the seam of a
    closed edge or periodic face. Such a vertex is a topological artifact: a
    task that asks for its position has no geometric answer a human would give.
    A real corner has at least two incident edges; every incident edge has two
    distinct adjacent faces and is not closed at the vertex; and no two
    incident edges are collinear through the vertex.
    """

    from OCP.BRepAdaptor import BRepAdaptor_Curve  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopAbs import TopAbs_EDGE, TopAbs_FACE  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopExp import TopExp  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopTools import TopTools_IndexedDataMapOfShapeListOfShape  # pyrefly: ignore[missing-module-attribute]

    box = shape.BoundingBox()
    extent = max(
        box.xmax - box.xmin,
        box.ymax - box.ymin,
        box.zmax - box.zmin,
        1.0,
    )
    tolerance = extent * 1e-6
    center = vertex.Center()

    incident: list[Any] = []
    for edge in shape.Edges():
        start = edge.startPoint()
        end = edge.endPoint()
        if (start - center).Length <= tolerance or (end - center).Length <= tolerance:
            incident.append(edge)
    if len(incident) < 2:
        return False

    edge_faces = TopTools_IndexedDataMapOfShapeListOfShape()
    TopExp.MapShapesAndAncestors_s(shape.wrapped, TopAbs_EDGE, TopAbs_FACE, edge_faces)
    tangents: list[tuple[float, float, float]] = []
    for edge in incident:
        start = edge.startPoint()
        end = edge.endPoint()
        if (start - end).Length <= tolerance:
            return False
        faces = list(edge_faces.FindFromIndex(edge_faces.FindIndex(edge.wrapped)))
        if len(faces) != 2 or faces[0].IsSame(faces[1]):
            return False
        adaptor = BRepAdaptor_Curve(edge.wrapped)
        parameter = (
            adaptor.FirstParameter()
            if (start - center).Length <= tolerance
            else adaptor.LastParameter()
        )
        derivative = adaptor.DN(parameter, 1)
        length = math.sqrt(
            derivative.X() ** 2 + derivative.Y() ** 2 + derivative.Z() ** 2
        )
        if length <= tolerance:
            return False
        tangents.append(
            (
                derivative.X() / length,
                derivative.Y() / length,
                derivative.Z() / length,
            )
        )

    for index, first in enumerate(tangents):
        for second in tangents[index + 1 :]:
            dot = sum(left * right for left, right in zip(first, second, strict=True))
            if abs(dot) > 1.0 - 1e-9:
                return False
    return True
