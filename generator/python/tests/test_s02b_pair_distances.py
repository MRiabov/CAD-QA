"""02b dense pair-distance emission tests.

The kernel distance itself is exercised by the end-to-end graph test. These
tests pin the emission rule: the reference classes, the endpoint set, the
bound, the self-pair drop, and the unordered-pair dedupe.
"""

from __future__ import annotations

from typing import Any

from cadqa_dataset_generator import s02b_pair_distances as pairs

STATE_BBOX = {
    "min": {"x": 0.0, "y": 0.0, "z": 0.0},
    "max": {"x": 10.0, "y": 20.0, "z": 5.0},
}


def face(
    entity_key: str,
    *,
    face_surface_kind: str = "plane",
    minimum: tuple[float, float, float] = (0.0, 0.0, 5.0),
    maximum: tuple[float, float, float] = (10.0, 20.0, 5.0),
) -> dict[str, Any]:
    return {
        "entity_id": entity_key,
        "entity_category": "face",
        "face_surface_kind": face_surface_kind,
        "fingerprint": {
            "bbox": {
                "min": dict(zip(("x", "y", "z"), minimum)),
                "max": dict(zip(("x", "y", "z"), maximum)),
            }
        },
    }


def edge(entity_key: str) -> dict[str, Any]:
    return {
        "entity_id": entity_key,
        "entity_category": "edge",
        "face_surface_kind": None,
        "fingerprint": {},
    }


def constant_distance(
    value: float = 1.0,
) -> tuple[Any, list[tuple[str, str, str, str]]]:
    calls: list[tuple[str, str, str, str]] = []

    def distance(
        first: Any, second: Any, first_category: str, second_category: str
    ) -> tuple[float, str]:
        calls.append((first, second, first_category, second_category))
        return value, "FakeExtrema"

    return distance, calls


def test_face_plane_position_requires_zero_extent() -> None:
    top = face("face:top")
    side = face(
        "face:side",
        minimum=(0.0, 0.0, 0.0),
        maximum=(0.0, 20.0, 5.0),
    )

    assert pairs.face_plane_positions(top["fingerprint"]["bbox"], STATE_BBOX) == [
        "max_z"
    ]
    assert pairs.face_plane_positions(side["fingerprint"]["bbox"], STATE_BBOX) == [
        "min_x"
    ]


def test_reference_classes_group_by_face_surface_kind_and_plane() -> None:
    entities = [
        face("face:top-a", minimum=(0.0, 0.0, 5.0), maximum=(5.0, 20.0, 5.0)),
        face("face:top-b", minimum=(5.0, 0.0, 5.0), maximum=(10.0, 20.0, 5.0)),
        face(
            "face:hole",
            face_surface_kind="cylinder",
            minimum=(4.0, 9.0, 0.0),
            maximum=(6.0, 11.0, 5.0),
        ),
        edge("edge:one"),
    ]

    classes = pairs.reference_classes(entities, STATE_BBOX)
    members = {frozenset(group) for group in classes}

    assert frozenset({"face:top-a", "face:top-b"}) in members
    assert frozenset({"face:hole"}) in members
    assert all("edge:one" not in group for group in members)


def test_pair_emission_drops_self_pairs_and_dedupes_classes() -> None:
    entities = [
        face("face:a"),
        face("face:b"),
        edge("edge:c"),
    ]
    lookup = {"by_entity_id": {"face:a": "A", "face:b": "B", "edge:c": "C"}}
    distance, calls = constant_distance(2.5)

    rows = pairs.capture_pair_distances(
        program_id="prog",
        program_sha256="sha",
        state_id="state:1",
        state_bbox=STATE_BBOX,
        entities=entities,
        lookup=lookup,
        max_anchor_class_size=8,
        distance=distance,
    )

    emitted = {(row["subject_entity_id"], row["object_entity_id"]) for row in rows}
    # Both faces are class members of face surface kind plane and position:max_z, so the
    # same pair is drawn twice and emitted once.
    assert emitted == {("edge:c", "face:a"), ("edge:c", "face:b"), ("face:a", "face:b")}
    assert len(calls) == 3
    assert all(row["distance"] == 2.5 for row in rows)
    assert [row["pair_id"] for row in rows] == sorted(row["pair_id"] for row in rows)


def test_over_bound_class_emits_nothing() -> None:
    entities = [
        face("face:a", minimum=(0.0, 0.0, 5.0), maximum=(1.0, 20.0, 5.0)),
        face("face:b", minimum=(1.0, 0.0, 5.0), maximum=(2.0, 20.0, 5.0)),
        face("face:c", minimum=(2.0, 0.0, 5.0), maximum=(3.0, 20.0, 5.0)),
    ]
    lookup = {"by_entity_id": {"face:a": "A", "face:b": "B", "face:c": "C"}}
    distance, _calls = constant_distance()

    rows = pairs.capture_pair_distances(
        program_id="prog",
        program_sha256="sha",
        state_id="state:1",
        state_bbox=STATE_BBOX,
        entities=entities,
        lookup=lookup,
        max_anchor_class_size=2,
        distance=distance,
    )

    assert rows == []


def test_smaller_class_survives_a_wider_one() -> None:
    entities = [
        face("face:a", minimum=(0.0, 0.0, 5.0), maximum=(1.0, 20.0, 5.0)),
        face("face:b", minimum=(1.0, 0.0, 5.0), maximum=(2.0, 20.0, 5.0)),
        face("face:c", minimum=(2.0, 0.0, 5.0), maximum=(3.0, 20.0, 5.0)),
        face(
            "face:cylinder",
            face_surface_kind="cylinder",
            minimum=(4.0, 9.0, 0.0),
            maximum=(6.0, 11.0, 5.0),
        ),
    ]
    lookup = {
        "by_entity_id": {
            "face:a": "A",
            "face:b": "B",
            "face:c": "C",
            "face:cylinder": "D",
        }
    }
    distance, _calls = constant_distance()

    rows = pairs.capture_pair_distances(
        program_id="prog",
        program_sha256="sha",
        state_id="state:1",
        state_bbox=STATE_BBOX,
        entities=entities,
        lookup=lookup,
        max_anchor_class_size=2,
        distance=distance,
    )

    # The three-plane class and the plane surface class are over the bound and
    # emit nothing; the one-member cylinder class still emits its pairs.
    anchors = {
        (
            row["subject_entity_id"]
            if row["subject_entity_id"] == "face:cylinder"
            else row["object_entity_id"]
        )
        for row in rows
    }
    assert rows
    assert anchors == {"face:cylinder"}
