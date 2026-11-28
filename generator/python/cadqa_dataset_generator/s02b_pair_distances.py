"""02b dense pair-distance capture for one bindable solid state.

The emission rule is
``docs/dataset/requirements/graph-content.md`` section 4.1: every face and every
edge is a candidate endpoint, and an anchor is a reference-class face. The
classes of a state are one per face surface kind and one per bounding-box
extreme plane a face lies in. A class wider than ``max_anchor_class_size``
emits nothing, a self-pair is dropped, and an unordered pair is emitted once.

The distance is the exact minimum over the extrema the kernel returns. P0 pairs
are face-face and face-edge, so the specialized ``BRepExtrema_ExtFF`` and
``BRepExtrema_ExtCF`` classes are used; the generic dispatcher is not. A pair
with no extremum touches and is ``0.0``; a kernel call that does not complete
is the caller's ``cadquery_exception`` failure.
"""

from __future__ import annotations

import math
from collections.abc import Callable
from typing import Any

from cadqa_dataset_generator.canonicalization import round_double

# The six bounding-box extreme planes of a solid state, in the graph's
# `position` vocabulary.
AXIS_PLANES = (
    ("x", "min_x", "max_x"),
    ("y", "min_y", "max_y"),
    ("z", "min_z", "max_z"),
)

CANDIDATE_CATEGORIES = frozenset({"face", "edge"})


def _close(left: float, right: float) -> bool:
    """Report whether two coordinates share an extreme plane."""

    return abs(left - right) <= 1e-9


def face_plane_positions(
    face_bbox: dict[str, dict[str, float]],
    state_bbox: dict[str, dict[str, float]],
) -> list[str]:
    """Return the bounding-box extreme planes one face lies in.

    A face lies in a plane only when every one of its points shares that
    coordinate, so its own bounding box must have zero extent on the axis and
    sit on the state's extreme. A side face that merely reaches the top does not
    lie in the top plane.
    """

    positions: list[str] = []
    for axis, minimum_name, maximum_name in AXIS_PLANES:
        face_minimum = face_bbox["min"][axis]
        face_maximum = face_bbox["max"][axis]
        if not _close(face_minimum, face_maximum):
            continue
        if _close(face_minimum, state_bbox["min"][axis]):
            positions.append(minimum_name)
        if _close(face_minimum, state_bbox["max"][axis]):
            positions.append(maximum_name)
    return positions


def reference_classes(
    entities: list[dict[str, Any]], state_bbox: dict[str, dict[str, float]]
) -> list[list[str]]:
    """Return the face reference classes of one state, one class per condition."""

    classes: dict[str, list[str]] = {}
    for entity in entities:
        if entity["entity_category"] != "face":
            continue
        face_surface_kind = entity["face_surface_kind"] or "other"
        classes.setdefault(f"surface:{face_surface_kind}", []).append(
            entity["entity_id"]
        )
        bbox = entity["fingerprint"]["bbox"]
        for position in face_plane_positions(bbox, state_bbox):
            classes.setdefault(f"position:{position}", []).append(entity["entity_id"])
    return list(classes.values())


def _kernel_distance(
    first: Any,
    second: Any,
    first_category: str,
    second_category: str,
) -> tuple[float, str]:
    """Return the minimum distance of one pair and the kernel call that did it."""

    import importlib

    extrema = importlib.import_module("OCP.BRepExtrema")
    ext_ff = extrema.BRepExtrema_ExtFF
    ext_cf = extrema.BRepExtrema_ExtCF

    if first_category == "face" and second_category == "face":
        calculation = ext_ff(first.wrapped, second.wrapped)
        kernel_call = "BRepExtrema_ExtFF"
    elif first_category == "edge" and second_category == "face":
        calculation = ext_cf(first.wrapped, second.wrapped)
        kernel_call = "BRepExtrema_ExtCF"
    elif first_category == "face" and second_category == "edge":
        calculation = ext_cf(second.wrapped, first.wrapped)
        kernel_call = "BRepExtrema_ExtCF"
    else:
        raise ValueError(
            f"no P0 distance pair for {first_category!r} and {second_category!r}"
        )
    if not calculation.IsDone():
        raise ValueError("a pair-extrema calculation did not complete")
    if calculation.NbExt() == 0:
        return 0.0, kernel_call
    squared = min(
        calculation.SquareDistance(index) for index in range(1, calculation.NbExt() + 1)
    )
    return round_double(math.sqrt(max(squared, 0.0))), kernel_call


def capture_pair_distances(
    *,
    program_id: str,
    program_sha256: str,
    state_id: str,
    state_bbox: dict[str, dict[str, float]],
    entities: list[dict[str, Any]],
    lookup: dict[str, Any],
    max_anchor_class_size: int,
    distance: Callable[[Any, Any, str, str], tuple[float, str]] = _kernel_distance,
) -> list[dict[str, Any]]:
    """Return the emitted measured-residue distance rows of one bindable state."""

    categories = {entity["entity_id"]: entity["entity_category"] for entity in entities}
    candidates = [
        entity["entity_id"]
        for entity in entities
        if entity["entity_category"] in CANDIDATE_CATEGORIES
    ]
    objects = lookup["by_entity_id"]
    emitted: set[tuple[str, str]] = set()
    rows: list[dict[str, Any]] = []
    for class_ids in reference_classes(entities, state_bbox):
        if len(class_ids) > max_anchor_class_size:
            continue
        for anchor in class_ids:
            for candidate in candidates:
                if anchor == candidate:
                    continue
                subject, object_id = (
                    (anchor, candidate) if anchor < candidate else (candidate, anchor)
                )
                pair = (subject, object_id)
                if pair in emitted:
                    continue
                emitted.add(pair)
                value, kernel_call = distance(
                    objects[subject],
                    objects[object_id],
                    categories[subject],
                    categories[object_id],
                )
                rows.append(
                    {
                        "program_id": program_id,
                        "program_sha256": program_sha256,
                        "pair_id": f"pair:{state_id}:{subject}:{object_id}",
                        "state_id": state_id,
                        "subject_entity_id": subject,
                        "object_entity_id": object_id,
                        "subject_category": categories[subject],
                        "object_category": categories[object_id],
                        "distance": value,
                        "kernel_call": kernel_call,
                    }
                )
    rows.sort(key=lambda row: row["pair_id"])
    return rows
