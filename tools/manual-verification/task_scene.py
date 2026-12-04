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
import re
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

#: Bump when the tessellation, payload shape, or highlight rules change, so a
#: stale cache is not reused.
SCENE_VERSION = 17
#: The label of a pair answer's reference end: the entity the question names,
#: which the answer is measured against.
QUESTION_REF = "Q-ref"
#: The label of an entity that is not the target but satisfies every clue, so it
#: could also be the target. It shares the target colour and stays distinct from
#: the one target the answer was read from.
POSSIBLE_TARGET = "T?"
#: The label suffix that marks a clue reference, so it never reads as the set
#: the clue leaves (which the release scene labels with the bare order).
REF_SUFFIX = "-ref"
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
    #: A marker locates an entity that has no geometry of its own (a vertex
    #: cross or a membership probe), so the viewer can hide the answer cue
    #: without hiding the solid.
    marker: bool = False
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

    text: str = Field(min_length=1, max_length=32)
    detail: str = Field(default="", max_length=120)
    position: Point
    color: Color


class SceneChoice(BaseModel):
    """One multiple-choice option, at the entity the option names.

    The letter is drawn as its own badge rather than merged into the clue
    label: an option is task content, while the clue and target labels are the
    solution overlay. A reviewer can then read which entity each option names
    without the option letter hiding a clue role.
    """

    model_config = ConfigDict(extra="forbid")

    label: str = Field(min_length=1, max_length=2)
    detail: str = Field(default="", max_length=120)
    position: Point


class ScenePayload(BaseModel):
    """Everything the frontend needs to draw one final solid state."""

    model_config = ConfigDict(extra="forbid")

    scene_version: int = Field(default=SCENE_VERSION, ge=1)
    parts: list[MeshPart] = Field(default_factory=list)
    legend: list[LegendEntry] = Field(default_factory=list)
    labels: list[SceneLabel] = Field(default_factory=list)
    choices: list[SceneChoice] = Field(default_factory=list)
    bounds_min: Point = (0.0, 0.0, 0.0)
    bounds_max: Point = (0.0, 0.0, 0.0)
    triangle_count: int = Field(default=0, ge=0)
    segment_count: int = Field(default=0, ge=0)


@dataclass(frozen=True)
class LabelGroup:
    """One role in a scene label, keeping its numbers together.

    ``role`` is the role token (``T``, ``R1``, ``3``, ``3-ref``) and ``orders``
    are the presented clue items a named set was narrowed through. A plain role
    carries no orders; a set role renders as ``R1,1,2`` so the viewer never
    mistakes its items for another role's.
    """

    role: str
    orders: tuple[int, ...] = ()

    def text(self) -> str:
        """The comma-separated text this group contributes to a label."""

        if not self.orders:
            return self.role
        return ",".join((self.role, *(str(order) for order in self.orders)))


@dataclass(frozen=True)
class Highlight:
    """One target or clue-bound entity colour and label."""

    key: str
    label: str
    detail: str
    color: Color
    rank: int
    #: Set for a probe point, which the shape has no entity for.
    center: Point | None = None
    #: The label's roles. A named set keeps its clue items in one group, so a
    #: merge cannot interleave them with another set's or a clue's numbers. When
    #: omitted, the comma-separated label is read as one group per token.
    groups: tuple[LabelGroup, ...] | None = None


@dataclass(frozen=True)
class ChoiceLabel:
    """One multiple-choice option bound to a final-solid entity."""

    label: str
    detail: str


REFERENCE_SET_TOKEN = re.compile(r"^R([1-9][0-9]*)(?:-([1-9][0-9]*))?$")


def _is_reference_set(token: str) -> bool:
    """Whether a label token names a reference set or one of its members."""

    return REFERENCE_SET_TOKEN.fullmatch(token) is not None


def _reference_set_order(token: str) -> tuple[int, int]:
    """The set and member numbers a reference-set token carries."""

    match = REFERENCE_SET_TOKEN.fullmatch(token)
    if match is None:
        return (0, 0)
    return (int(match.group(1)), int(match.group(2) or 0))


def _label_order(token: str) -> tuple[int, int]:
    """Sort the target, then a possible target, then the question reference."""

    if token == "T":
        return (0, 0)
    if token == POSSIBLE_TARGET:
        return (0, 1)
    if token == QUESTION_REF:
        return (1, 0)
    if _is_reference_set(token):
        set_number, member_number = _reference_set_order(token)
        return (1, 1 + set_number * 1000 + member_number)
    if token.endswith(REF_SUFFIX):
        return (3, int(token.removesuffix(REF_SUFFIX)))
    return (2, int(token))


def _clue_text(singular: str, plural: str, orders: list[str]) -> str:
    """Name one clue or a list of clues under one role."""

    if len(orders) == 1:
        return f"{singular} clue {orders[0]}"
    return f"{plural} clues {', '.join(orders)}"


def _groups(highlight: Highlight) -> tuple[LabelGroup, ...]:
    """The label groups a highlight carries.

    A plain label is one group per comma-separated token, which keeps every
    existing label unchanged. A named set is constructed with one explicit group
    so its item numbers stay attached to its own role during a merge.
    """

    if highlight.groups is not None:
        return highlight.groups
    return tuple(LabelGroup(role=token) for token in highlight.label.split(","))


def _group_detail(group: LabelGroup) -> str:
    """Name one named-set group and the items that narrowed it."""

    if not group.orders:
        return group.role
    return f"{group.role} after items {', '.join(str(order) for order in group.orders)}"


def _binding_detail(groups: tuple[LabelGroup, ...]) -> str:
    """Name the bindings a shared entity carries."""

    roles = [group.role for group in groups]
    parts: list[str] = []
    if "T" in roles:
        parts.append("the answer entity")
    if POSSIBLE_TARGET in roles:
        parts.append("a possible target")
    if QUESTION_REF in roles:
        parts.append("the reference the question names")
    named_sets = [
        _group_detail(group) for group in groups if _is_reference_set(group.role)
    ]
    sets = [
        role
        for role in roles
        if role not in {"T", POSSIBLE_TARGET, QUESTION_REF}
        and not role.endswith(REF_SUFFIX)
        and not _is_reference_set(role)
    ]
    references = [
        role.removesuffix(REF_SUFFIX)
        for role in roles
        if role.endswith(REF_SUFFIX) and role != QUESTION_REF
    ]
    if named_sets:
        parts.append(
            f"reference set {named_sets[0]}"
            if len(named_sets) == 1
            else f"reference sets {', '.join(named_sets)}"
        )
    if sets:
        parts.append(_clue_text("the set after", "the sets after", sets))
    if references:
        parts.append(_clue_text("the reference of", "the references of", references))
    return " and ".join(parts)


def _token_colour_priority(token: str) -> tuple[int, int]:
    """The role that sets a shared entity's fill.

    The answer roles beat every clue role; among clue roles the later step
    wins, so an entity that survives step 2 does not stay in step 1's colour.
    """

    if token == "T":
        return (0, 0)
    if token == POSSIBLE_TARGET:
        return (0, 1)
    if token == QUESTION_REF:
        return (1, 0)
    if _is_reference_set(token):
        # A named set is not a clue step, so any clue role it shares an entity
        # with keeps its own colour.
        return (3, 0)
    order = int(token.removesuffix(REF_SUFFIX))
    return (2, -order)


def _colour_priority(groups: tuple[LabelGroup, ...]) -> tuple[int, int]:
    """The best colour role a merged label carries."""

    return min(_token_colour_priority(group.role) for group in groups)


def merge_highlight(existing: Highlight, incoming: Highlight) -> Highlight:
    """Combine two bindings of one entity into one colour and one label.

    A face can be the target and a clue reference, or the reference of two
    clues. It is still one face, so it keeps one fill and one label: the answer
    roles beat the clue roles and the latest clue step sets the clue colour,
    while the label names every binding, such as ``1-ref,2-ref``, ``T?,1``, or
    ``T,1``.

    A named reference set keeps its presented items in one group, such as
    ``R1,1,2``. An entity that carries the set alone shows those items; an
    entity that also carries an answer role shows the bare set label
    (``T,R1``), because the set label already implies its own chain.
    """

    existing_groups = _groups(existing)
    incoming_groups = _groups(incoming)
    key_binding = existing if existing.rank <= incoming.rank else incoming
    colour_binding = min(
        (existing, incoming),
        key=lambda item: _colour_priority(_groups(item)),
    )
    merged: dict[str, LabelGroup] = {}
    for group in (*existing_groups, *incoming_groups):
        current = merged.get(group.role)
        if current is None:
            merged[group.role] = group
        elif _is_reference_set(group.role):
            merged[group.role] = LabelGroup(
                role=group.role,
                orders=tuple(sorted(set(current.orders) | set(group.orders))),
            )
    has_answer = any(
        group.role in {"T", POSSIBLE_TARGET, QUESTION_REF} for group in merged.values()
    )
    groups = [
        LabelGroup(role=group.role)
        if has_answer and _is_reference_set(group.role)
        else group
        for group in merged.values()
    ]
    groups.sort(key=lambda group: _label_order(group.role))
    return Highlight(
        key=key_binding.key,
        label=",".join(group.text() for group in groups),
        detail=_binding_detail(tuple(groups)),
        color=colour_binding.color,
        rank=key_binding.rank,
        center=(
            key_binding.center
            if key_binding.center is not None
            else colour_binding.center
        ),
        groups=tuple(groups),
    )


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


GroupKey: TypeAlias = tuple[PrimitiveKind, Color, str | None, bool]


def _merge(
    groups: dict[GroupKey, list[float]],
    key: GroupKey,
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
    choices: dict[tuple[str, str], ChoiceLabel] | None = None,
) -> ScenePayload:
    """Tessellate one shape and assemble the scene payload.

    ``highlights`` maps ``(entity_category, fingerprint_sha256)`` to the colour
    and label the browser draws. ``choices`` maps the same entity key to the
    multiple-choice option the entity names, so the scene can badge each option
    where it sits. A missing or empty map gives the neutral scene.
    """

    highlights = highlights or {}
    choices = choices or {}
    groups: dict[GroupKey, list[float]] = {}
    labels: list[SceneLabel] = []
    option_labels: list[SceneChoice] = []

    def add_choice(category: str, fingerprint: str, center: Point) -> None:
        choice = choices.get((category, fingerprint))
        if choice is not None:
            option_labels.append(
                SceneChoice(
                    label=choice.label,
                    detail=choice.detail,
                    position=center,
                )
            )

    # Every highlighted entity gets its own sprite. A label can still be shared
    # by several entities, so ``used`` keeps one legend row per distinct label
    # rather than one row per entity.
    used: dict[str, Highlight] = {}
    box = shape.BoundingBox()
    extent = max(box.xmax - box.xmin, box.ymax - box.ymin, box.zmax - box.zmin, 0.5)
    marker_size = extent * 0.02

    for face in shape.Faces():
        fingerprint = face_fingerprint(face)
        highlight = highlights.get(("face", fingerprint))
        color = highlight.color if highlight is not None else FACE_COLOR
        key = highlight.key if highlight is not None else None
        _merge(
            groups,
            (PrimitiveKind.TRIANGLES, color, key, False),
            _face_triangles(face),
        )
        center = face_center(face)
        if highlight is not None:
            labels.append(
                SceneLabel(
                    text=highlight.label,
                    detail=highlight.detail,
                    position=center,
                    color=highlight.color,
                )
            )
            used[highlight.label] = highlight
        add_choice("face", fingerprint, center)

    for edge in shape.Edges():
        fingerprint = edge_fingerprint(edge)
        highlight = highlights.get(("edge", fingerprint))
        color = highlight.color if highlight is not None else EDGE_COLOR
        key = highlight.key if highlight is not None else None
        _merge(groups, (PrimitiveKind.LINES, color, key, False), _edge_segments(edge))
        center = edge_center(edge)
        if highlight is not None:
            labels.append(
                SceneLabel(
                    text=highlight.label,
                    detail=highlight.detail,
                    position=center,
                    color=highlight.color,
                )
            )
            used[highlight.label] = highlight
        add_choice("edge", fingerprint, center)

    for vertex in shape.Vertices():
        fingerprint = vertex_fingerprint(vertex)
        highlight = highlights.get(("vertex", fingerprint))
        choice = choices.get(("vertex", fingerprint))
        if highlight is None and choice is None:
            continue
        center = vertex_center(vertex)
        if highlight is not None:
            _merge(
                groups,
                (PrimitiveKind.LINES, highlight.color, highlight.key, True),
                _marker(center, marker_size),
            )
            used[highlight.label] = highlight
            labels.append(
                SceneLabel(
                    text=highlight.label,
                    detail=highlight.detail,
                    position=center,
                    color=highlight.color,
                )
            )
        add_choice("vertex", fingerprint, center)

    for (category, _), highlight in highlights.items():
        if category != "point" or highlight.center is None:
            continue
        _merge(
            groups,
            (PrimitiveKind.LINES, highlight.color, highlight.key, True),
            _marker(highlight.center, marker_size * 2.0),
        )
        used[highlight.label] = highlight
        x, y, z = highlight.center
        label_position = (x, y, z + marker_size * 8.0)
        # A leader line keeps the label clear of the solid while still naming
        # the point it belongs to.
        _merge(
            groups,
            (PrimitiveKind.LINES, highlight.color, highlight.key, True),
            [
                _round(x),
                _round(y),
                _round(z),
                _round(label_position[0]),
                _round(label_position[1]),
                _round(label_position[2]),
            ],
        )
        labels.append(
            SceneLabel(
                text=highlight.label,
                detail=highlight.detail,
                position=label_position,
                color=highlight.color,
            )
        )

    parts: list[MeshPart] = []
    triangle_count = 0
    segment_count = 0
    for (primitive_kind, color, key, marker), positions in groups.items():
        if not positions:
            continue
        parts.append(
            MeshPart(
                primitive_kind=primitive_kind,
                color=color,
                key=key,
                marker=marker,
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
        choices=sorted(option_labels, key=lambda item: item.label),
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
