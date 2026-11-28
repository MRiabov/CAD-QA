"""Tessellated scene payload for the dataset browser.

The browser asks the backend for one scene per task. This module turns a
CadQuery shape into flat triangle and line-segment positions, splits the
geometry by clue colour, and adds one label per highlighted entity. It imports
no CAD kernel at module import time, so the payload models and the HTTP API load
without CadQuery.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import hashlib
import json
from dataclasses import dataclass
from enum import StrEnum
from itertools import pairwise
from typing import Annotated, Any, TypeAlias

from pydantic import BaseModel, ConfigDict, Field
from task_geometry import (
    edge_center,
    edge_fingerprint,
    face_center,
    face_fingerprint,
    vertex_center,
    vertex_fingerprint,
)

UnitChannel = Annotated[float, Field(ge=0.0, le=1.0)]
Color: TypeAlias = tuple[UnitChannel, UnitChannel, UnitChannel]
Point: TypeAlias = tuple[float, float, float]

FACE_COLOR: Color = (0.68, 0.73, 0.80)
EDGE_COLOR: Color = (0.12, 0.14, 0.18)
TARGET_COLOR: Color = (0.93, 0.52, 0.13)
CLUE_COLORS: tuple[Color, ...] = (
    (0.16, 0.47, 0.86),
    (0.20, 0.63, 0.35),
    (0.64, 0.32, 0.80),
    (0.78, 0.24, 0.38),
    (0.10, 0.62, 0.63),
    (0.55, 0.45, 0.10),
    (0.35, 0.35, 0.72),
    (0.60, 0.40, 0.20),
)

#: Bump when the tessellation or payload shape changes, so a stale cache is not
#: reused.
SCENE_VERSION = 4
#: Chord tolerance, in the program frame's length unit, for face tessellation.
FACE_TOLERANCE = 0.1
#: Samples per edge. A straight edge ignores the extra samples; a curved one
#: needs them.
EDGE_SAMPLES = 32


class PrimitiveKind(StrEnum):
    """How three.js draws one part."""

    TRIANGLES = "triangles"
    LINES = "lines"


class MeshPart(BaseModel):
    """One draw call; ``positions`` is a flat ``x, y, z`` sequence."""

    model_config = ConfigDict(extra="forbid")

    primitive_kind: PrimitiveKind
    color: Color
    key: str | None = Field(default=None, max_length=16)
    positions: list[float] = Field(min_length=0)


class LegendEntry(BaseModel):
    """One colour row of the viewer legend."""

    model_config = ConfigDict(extra="forbid")

    key: str = Field(min_length=1, max_length=16)
    label: str = Field(min_length=1, max_length=120)
    detail: str = Field(default="", max_length=240)
    color: Color


class SceneLabel(BaseModel):
    """One label sprite, at an entity centre."""

    model_config = ConfigDict(extra="forbid")

    text: str = Field(min_length=1, max_length=16)
    detail: str = Field(default="", max_length=120)
    position: Point
    color: Color


class ScenePayload(BaseModel):
    """Everything the frontend needs to draw one final solid state."""

    model_config = ConfigDict(extra="forbid")

    scene_version: int = Field(default=SCENE_VERSION, ge=1)
    parts: list[MeshPart] = Field(default_factory=list)
    legend: list[LegendEntry] = Field(default_factory=list)
    labels: list[SceneLabel] = Field(default_factory=list)
    bounds_min: Point = (0.0, 0.0, 0.0)
    bounds_max: Point = (0.0, 0.0, 0.0)
    triangle_count: int = Field(default=0, ge=0)
    segment_count: int = Field(default=0, ge=0)


@dataclass(frozen=True)
class Highlight:
    """One target or clue-bound entity colour and label."""

    key: str
    label: str
    detail: str
    color: Color
    rank: int


def _round(value: float) -> float:
    """Trim tessellation noise so the payload stays small."""

    return round(float(value), 4)


def _point(vector: Any) -> Point:
    """A CadQuery or OCP point as a plain coordinate triple."""

    return (float(vector.x), float(vector.y), float(vector.z))


def _bounds(positions: list[float]) -> tuple[Point, Point]:
    if not positions:
        return (0.0, 0.0, 0.0), (0.0, 0.0, 0.0)
    xs = positions[0::3]
    ys = positions[1::3]
    zs = positions[2::3]
    return (min(xs), min(ys), min(zs)), (max(xs), max(ys), max(zs))


def _face_triangles(face: Any) -> list[float]:
    """Tessellate one face into flat triangle positions."""

    positions: list[float] = []
    vertices, triangles = face.tessellate(FACE_TOLERANCE)
    points = [_point(vertex) for vertex in vertices]
    for triangle in triangles:
        for index in triangle:
            positions.extend(_round(value) for value in points[int(index)])
    return positions


def _edge_segments(edge: Any) -> list[float]:
    """Discretise one edge into flat line-segment positions."""

    positions: list[float] = []
    points = [
        _point(edge.positionAt(index / EDGE_SAMPLES))
        for index in range(EDGE_SAMPLES + 1)
    ]
    for start, end in pairwise(points):
        positions.extend(_round(value) for value in start)
        positions.extend(_round(value) for value in end)
    return positions


def _marker(center: Point, size: float) -> list[float]:
    """A three-axis cross that makes a highlighted vertex visible."""

    x, y, z = center
    return [
        x - size,
        y,
        z,
        x + size,
        y,
        z,
        x,
        y - size,
        z,
        x,
        y + size,
        z,
        x,
        y,
        z - size,
        x,
        y,
        z + size,
    ]


def _merge(
    groups: dict[tuple[PrimitiveKind, Color, str | None], list[float]],
    key: tuple[PrimitiveKind, Color, str | None],
    positions: list[float],
) -> None:
    if positions:
        groups.setdefault(key, []).extend(positions)


def _legend(
    highlights: list[Highlight],
) -> list[LegendEntry]:
    entries = [
        LegendEntry(
            key="body",
            label="final solid state",
            detail="the shape the program returns",
            color=FACE_COLOR,
        ),
        LegendEntry(
            key="edge",
            label="CAD edge",
            detail="every edge of the final solid state",
            color=EDGE_COLOR,
        ),
    ]
    for highlight in sorted(highlights, key=lambda item: item.rank):
        entries.append(
            LegendEntry(
                key=highlight.key,
                label=highlight.label,
                detail=highlight.detail,
                color=highlight.color,
            )
        )
    return entries


def scene_from_shape(
    shape: Any,
    highlights: dict[tuple[str, str], Highlight] | None = None,
) -> ScenePayload:
    """Tessellate one shape and assemble the scene payload.

    ``highlights`` maps ``(entity_category, fingerprint_sha256)`` to the colour
    and label the browser draws. A missing or empty map gives the neutral scene.
    """

    highlights = highlights or {}
    groups: dict[tuple[PrimitiveKind, Color, str | None], list[float]] = {}
    labels: list[SceneLabel] = []
    used: dict[str, Highlight] = {}
    box = shape.BoundingBox()
    extent = max(box.xmax - box.xmin, box.ymax - box.ymin, box.zmax - box.zmin, 0.5)
    marker_size = extent * 0.02

    for face in shape.Faces():
        highlight = highlights.get(("face", face_fingerprint(face)))
        color = highlight.color if highlight is not None else FACE_COLOR
        key = highlight.key if highlight is not None else None
        _merge(
            groups,
            (PrimitiveKind.TRIANGLES, color, key),
            _face_triangles(face),
        )
        if highlight is not None:
            used[highlight.key] = highlight
            labels.append(
                SceneLabel(
                    text=highlight.label,
                    detail=highlight.detail,
                    position=face_center(face),
                    color=highlight.color,
                )
            )

    for edge in shape.Edges():
        highlight = highlights.get(("edge", edge_fingerprint(edge)))
        color = highlight.color if highlight is not None else EDGE_COLOR
        key = highlight.key if highlight is not None else None
        _merge(groups, (PrimitiveKind.LINES, color, key), _edge_segments(edge))
        if highlight is not None:
            used[highlight.key] = highlight
            labels.append(
                SceneLabel(
                    text=highlight.label,
                    detail=highlight.detail,
                    position=edge_center(edge),
                    color=highlight.color,
                )
            )

    for vertex in shape.Vertices():
        highlight = highlights.get(("vertex", vertex_fingerprint(vertex)))
        if highlight is None:
            continue
        center = vertex_center(vertex)
        _merge(
            groups,
            (PrimitiveKind.LINES, highlight.color, highlight.key),
            _marker(center, marker_size),
        )
        used[highlight.key] = highlight
        labels.append(
            SceneLabel(
                text=highlight.label,
                detail=highlight.detail,
                position=center,
                color=highlight.color,
            )
        )

    parts: list[MeshPart] = []
    triangle_count = 0
    segment_count = 0
    for (primitive_kind, color, key), positions in groups.items():
        if not positions:
            continue
        parts.append(
            MeshPart(
                primitive_kind=primitive_kind,
                color=color,
                key=key,
                positions=[_round(value) for value in positions],
            )
        )
        if primitive_kind is PrimitiveKind.TRIANGLES:
            triangle_count += len(positions) // 9
        else:
            segment_count += len(positions) // 6

    all_positions = [value for positions in groups.values() for value in positions]
    bounds_min, bounds_max = _bounds(all_positions)
    return ScenePayload(
        parts=parts,
        legend=_legend(list(used.values())),
        labels=labels,
        bounds_min=bounds_min,
        bounds_max=bounds_max,
        triangle_count=triangle_count,
        segment_count=segment_count,
    )


def scene_digest(scene: ScenePayload) -> str:
    """SHA-256 over the canonical scene payload the browser served."""

    canonical = json.dumps(
        scene.model_dump(mode="json"),
        sort_keys=True,
        separators=(",", ":"),
        ensure_ascii=False,
    )
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()
