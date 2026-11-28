"""02b point probes for a bindable solid state.

The sampler is fixed by
``docs/dataset/implementation/pipeline/extraction/cadquery/algorithm/runtime.md#point-probes``.
The grid, offset, and attempt limit are stated scope constants, not derived from
the shape, because the point a prompt renders is the point the kernel classified.
A state whose draws exhaust the attempts has no second probe; that is a probe
deficit rather than a failure row.
"""

from __future__ import annotations

import hashlib
import math
import random
from typing import Any

from cadqa_dataset_generator.canonicalization import point, round_double

GEOMETRIC_TOLERANCE = 1e-6
CLEAR_CASE_MULTIPLIER = 100


def _probe_grid(value: float, grid_mm: float) -> float:
    """Round one coordinate onto the probe grid, in millimetres."""

    return round_double(round(value / grid_mm) * grid_mm)


def _probe_point_from_coordinates(
    x: float, y: float, z: float, grid_mm: float
) -> dict[str, float]:
    return point(
        _probe_grid(x, grid_mm), _probe_grid(y, grid_mm), _probe_grid(z, grid_mm)
    )


def _probe_point(vector: Any, grid_mm: float) -> dict[str, float]:
    return _probe_point_from_coordinates(vector.x, vector.y, vector.z, grid_mm)


def bounding_box_diagonal(bbox: dict[str, dict[str, float]]) -> float:
    squared = 0.0
    for axis in ("x", "y", "z"):
        delta = bbox["max"][axis] - bbox["min"][axis]
        squared += delta * delta
    return math.sqrt(squared)


def classify_probe(
    shape: Any, coordinates: tuple[float, float, float], diagonal: float
) -> tuple[bool, float]:
    """Return the inside label and the distance to the nearest face surface.

    The classifier tolerance is scaled by the state, because a point has no size
    of its own; the margin is `100 x geometric_tolerance x d`
    (`extraction/cadquery/algorithm/runtime.md#point-probes`).
    """

    import cadquery as cq

    inside = bool(shape.isInside(coordinates, GEOMETRIC_TOLERANCE * diagonal))
    vertex = cq.Vertex.makeVertex(*coordinates)
    nearest = min(face.distance(vertex) for face in shape.Faces())
    return inside, round_double(nearest)


def _probe_seed(
    program_sha256: str, state_id: str, probe_index: int, attempt: int
) -> int:
    """Return the draw seed for one probe attempt.

    The seed is `blake2b` over the NUL-joined fields, so the same program, state,
    probe index, and attempt produce the same point on every run.
    """

    material = "\0".join(
        [program_sha256, state_id, str(probe_index), str(attempt)]
    ).encode("utf-8")
    return int.from_bytes(hashlib.blake2b(material, digest_size=32).digest(), "big")


def _draw_near_surface(
    shape: Any,
    rng: random.Random,
    sampling_tolerance_mm: float,
    offset_limit_mm: float,
) -> tuple[float, float, float] | None:
    """Draw one point from the tessellated surface plus a bounded offset."""

    vertices, triangles = shape.tessellate(sampling_tolerance_mm)
    if not triangles:
        return None
    corners = [
        [vertices[index].toTuple() for index in triangle] for triangle in triangles
    ]
    areas = []
    for first, second, third in corners:
        edge_one = [second[axis] - first[axis] for axis in range(3)]
        edge_two = [third[axis] - first[axis] for axis in range(3)]
        cross = (
            edge_one[1] * edge_two[2] - edge_one[2] * edge_two[1],
            edge_one[2] * edge_two[0] - edge_one[0] * edge_two[2],
            edge_one[0] * edge_two[1] - edge_one[1] * edge_two[0],
        )
        areas.append(0.5 * math.sqrt(sum(component * component for component in cross)))
    pick = rng.random() * sum(areas)
    chosen = len(areas) - 1
    for index, area in enumerate(areas):
        pick -= area
        if pick <= 0:
            chosen = index
            break
    first, second, third = corners[chosen]
    left = rng.random()
    right = rng.random()
    if left + right > 1:
        left, right = 1 - left, 1 - right
    triangle_point = tuple(
        first[axis]
        + left * (second[axis] - first[axis])
        + right * (third[axis] - first[axis])
        for axis in range(3)
    )
    offset = tuple(rng.uniform(-offset_limit_mm, offset_limit_mm) for _ in range(3))
    return tuple(triangle_point[axis] + offset[axis] for axis in range(3))


def capture_point_probes(
    *,
    program_id: str,
    program_sha256: str,
    state_id: str,
    shape: Any,
    bbox: dict[str, dict[str, float]],
    span: dict[str, int] | None,
    grid_mm: float,
    sampling_tolerance_mm: float,
    offset_limit_mm: float,
    attempt_limit: int,
    classify: Any = classify_probe,
    draw: Any = _draw_near_surface,
) -> list[dict[str, Any]]:
    """Return the surviving probes of one bindable solid state.

    Probe 0 is the state centroid on the probe grid. Probe 1 is drawn from the
    tessellated face surfaces, redrawn up to `attempt_limit` times until it
    clears the margin
    and — when probe 0 survived — carries the opposite label. A state whose draws
    exhaust the attempts has no probe 1, and that is a probe deficit rather than
    a failure row.
    """

    diagonal = bounding_box_diagonal(bbox)
    margin = round_double(CLEAR_CASE_MULTIPLIER * GEOMETRIC_TOLERANCE * diagonal)

    rows: list[dict[str, Any]] = []
    centroid = _probe_point(shape.Center(), grid_mm)
    first = classify(shape, (centroid["x"], centroid["y"], centroid["z"]), diagonal)
    surviving_labels: set[bool] = set()
    if first[1] >= margin:
        surviving_labels.add(first[0])
        rows.append(
            _point_probe_row(
                program_id=program_id,
                program_sha256=program_sha256,
                state_id=state_id,
                probe_index=0,
                coordinates=centroid,
                classification=first,
                margin=margin,
                span=span,
            )
        )

    for attempt in range(attempt_limit):
        rng = random.Random(_probe_seed(program_sha256, state_id, 1, attempt))
        drawn = draw(shape, rng, sampling_tolerance_mm, offset_limit_mm)
        if drawn is None:
            break
        coordinates = _probe_point_from_coordinates(*drawn, grid_mm=grid_mm)
        classification = classify(
            shape, (coordinates["x"], coordinates["y"], coordinates["z"]), diagonal
        )
        if classification[1] < margin:
            continue
        if surviving_labels and classification[0] in surviving_labels:
            continue
        rows.append(
            _point_probe_row(
                program_id=program_id,
                program_sha256=program_sha256,
                state_id=state_id,
                probe_index=1,
                coordinates=coordinates,
                classification=classification,
                margin=margin,
                span=span,
            )
        )
        break
    return rows


def _point_probe_row(
    *,
    program_id: str,
    program_sha256: str,
    state_id: str,
    probe_index: int,
    coordinates: dict[str, float],
    classification: tuple[bool, float],
    margin: float,
    span: dict[str, int] | None,
) -> dict[str, Any]:
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "probe_id": f"probe:{state_id}:{probe_index}",
        "state_id": state_id,
        "probe_index": probe_index,
        "point": coordinates,
        "is_inside": classification[0],
        "distance_to_face_surface": classification[1],
        "classifier": "is_inside",
        "margin": margin,
        "source_span": span,
    }


def bindable_state_ids(scope: str, states: list[dict[str, Any]]) -> set[str]:
    """Return the solid states a task at this scope can bind.

    A P0 task binds the final state only. A P1 task binds the final state and one
    named intermediate state, and the task chooses which, so a P1 scope probes
    every state; P2 binds both states of a declared pair, so it does the same
    (`DS-REQ-10`).
    """

    if not states:
        return set()
    if scope == "p0":
        return {states[-1]["state_id"]}
    return {row["state_id"] for row in states}
