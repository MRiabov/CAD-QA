"""Tests for the gold-record scene highlights."""

from __future__ import annotations

import sys
from pathlib import Path

import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from task_geometry import (
    face_center,
    face_fingerprint,
    seam_entity_fingerprints,
    vertex_is_real_corner,
)
from task_oracle_highlights import (
    PROBE_COLOR,
    SolidIndex,
    _faces_axis,
    _resolve,
    oracle_highlights,
)
from task_oracle_runner import load_oracles
from task_oracle_schema import TargetCategory, TaskOracle
from task_release import execute_program
from task_scene import (
    CLUE_COLORS,
    TARGET_COLOR,
    Highlight,
    LabelGroup,
    merge_highlight,
)

ORACLES = (
    Path(__file__).resolve().parents[2]
    / "docs"
    / "dataset"
    / "implementation"
    / "pipeline"
    / "testing"
    / "oracles"
    / "task-construction"
)


@pytest.fixture(scope="module")
def oracles() -> dict[str, TaskOracle]:
    pytest.importorskip("cadquery")
    return {oracle.slug: oracle for _, oracle in load_oracles(ORACLES, recursive=True)}


def highlights(
    oracles: dict[str, TaskOracle], slug: str
) -> dict[tuple[str, str], Highlight]:
    oracle = oracles[slug]
    shape = execute_program(oracle.program.text)
    return oracle_highlights(oracle, shape)


def _labelled(
    scene: dict[tuple[str, str], Highlight], label: str
) -> dict[tuple[str, str], Highlight]:
    return {key: value for key, value in scene.items() if value.label == label}


def _roles(highlight: Highlight) -> list[str]:
    """The role tokens a label carries, without a named set's item numbers."""

    if highlight.groups is not None:
        return [group.role for group in highlight.groups]
    return highlight.label.split(",")


def _token(
    scene: dict[tuple[str, str], Highlight], token: str
) -> dict[tuple[str, str], Highlight]:
    """The entities whose merged label carries one role token."""

    return {key: value for key, value in scene.items() if token in _roles(value)}


def _set_members(
    scene: dict[tuple[str, str], Highlight], label: str
) -> dict[tuple[str, str], Highlight]:
    """The entities carrying one member label of a named reference set."""

    return {key: value for key, value in scene.items() if label in _roles(value)}


def test_target_face_is_orange_and_unique(oracles: dict[str, TaskOracle]) -> None:
    scene = highlights(oracles, "box-with-hole-top-face-area")

    targets = _token(scene, "T")
    assert len(targets) == 1
    assert next(iter(targets))[0] == "face"
    assert next(iter(targets.values())).color == TARGET_COLOR


def test_other_answer_equivalent_entities_are_possible_targets(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "box-with-hole-edge-length-earlier-clue")

    targets = _token(scene, "T")
    possible = _token(scene, "T?")
    assert len(targets) == 1
    assert len(possible) == 3
    assert {key[0] for key in targets | possible} == {"edge"}
    assert {value.color for value in (targets | possible).values()} == {TARGET_COLOR}


def test_pair_answer_colours_the_target_and_the_question_reference(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "box-top-bottom-distance")

    assert len(_labelled(scene, "T")) == 1
    # The question's reference end is also clue 1's reference.
    assert len(_labelled(scene, "Q-ref,1-ref")) == 1


def test_earlier_clue_reference_and_relation_set_are_both_drawn(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "box-with-hole-face-area-earlier-clue")

    # Clue 1 is a property, so its four survivors are reconstructed. Clue 2
    # reads that set as its reference, so the reference is labelled 2-ref on
    # all four. The relation itself is face adjacency, which the final solid
    # can evaluate: only the cylinder and the hole floor share an edge, so the
    # relation set is labelled 2 on those two. Clue 3 then keeps the cylinder.
    assert len(_token(scene, "1")) == 4
    assert len(_token(scene, "2-ref")) == 4
    assert len(_token(scene, "2")) == 2
    assert len(_token(scene, "3")) == 1
    target = _labelled(scene, "T,1,2,3,2-ref")
    assert len(target) == 1
    assert next(iter(target))[0] == "face"
    assert next(iter(target.values())).color == TARGET_COLOR
    # The two side faces survive clue 1 and are references, but neither is in
    # the adjacency set; the floor carries both the relation set and reference.
    assert len(_labelled(scene, "1,2-ref")) == 2
    assert len(_labelled(scene, "1,2,2-ref")) == 1


def test_aggregated_reference_selects_only_the_extreme_member(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "face-adjacent-to-largest")
    oracle = oracles["face-adjacent-to-largest"]
    shape = execute_program(oracle.program.text)
    areas = {face_fingerprint(face): face.Area() for face in shape.Faces()}

    # Clue 1 leaves six faces. Clue 2's reference is the largest of them, the
    # 98 face, not the whole set.
    assert len(_token(scene, "1")) == 6
    references = _token(scene, "2-ref")
    assert len(references) == 1
    assert round(areas[next(iter(references))[1]], 4) == 98.0

    # Face adjacency then leaves the three faces touching that anchor, and
    # clue 3 keeps the target. Each step narrows.
    assert sorted(round(areas[key[1]], 3) for key in _token(scene, "2")) == [
        27.577,
        30.0,
        49.5,
    ]
    assert len(_token(scene, "3")) == 1
    assert len(_labelled(scene, "T,1,2,3")) == 1


def test_named_set_relation_reconstructs_later_target_sets(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "face-named-set-nearest-step-6")
    oracle = oracles["face-named-set-nearest-step-6"]
    shape = execute_program(oracle.program.text)
    areas = {face_fingerprint(face): face.Area() for face in shape.Faces()}

    # R1 is a set, not a unique entity. Its members show the set and the
    # presented items that narrowed it: the declaration and the set clue.
    members = _set_members(scene, "R1")
    assert sorted(round(areas[key[1]], 4) for key in members) == [98.0, 162.0]
    assert {value.label for value in members.values()} == {"R1,1,2"}

    # The adjacency clue is evaluated, so the later property clues are drawn:
    # five faces touch R1, three survive the >35 step, and one survives <95.
    # The scene cites the presented prompt items, so the target chain is 3..5
    # even though the record's clue orders are 2..4.
    assert len(_token(scene, "3")) == 5
    assert sorted(round(areas[key[1]], 3) for key in _token(scene, "4")) == [
        49.5,
        200.0,
    ]
    assert len(_token(scene, "5")) == 1
    assert len(_labelled(scene, "T,3,4,5")) == 1


def test_membership_probe_is_a_point_marker(oracles: dict[str, TaskOracle]) -> None:
    oracle = oracles["box-membership-inside"]
    scene = highlights(oracles, "box-membership-inside")

    assert oracle.answer.point_probe is not None
    point = oracle.answer.point_probe.point
    expected = (float(point.x), float(point.y), float(point.z))
    probe = next(value for key, value in scene.items() if key[0] == "point")
    assert probe.center == expected
    assert probe.color == PROBE_COLOR
    assert not _labelled(scene, "T")


def test_non_geometric_target_has_no_highlight(oracles: dict[str, TaskOracle]) -> None:
    for slug in (
        "box-volume",
        "box-with-hole-region-volume",
    ):
        assert highlights(oracles, slug) == {}


def test_vertex_target_and_filtered_face_references(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "stacked-vertex-position-step-8")

    targets = _token(scene, "T")
    assert [key[0] for key in targets] == ["vertex"]
    # Clue 1 compares the vertex X with a +X face, and clue 2 is a property, so
    # both sets are reconstructed. Clues 3 and 4 reference regions, which the
    # final solid does not carry, so those steps stay uncoloured.
    assert len(_token(scene, "1")) == 8
    assert len(_token(scene, "2")) == 4
    assert _token(scene, "3") == {}
    assert _token(scene, "4") == {}
    references = _labelled(scene, "1-ref")
    assert {key[0] for key in references} == {"face"}

    # A seam endpoint is a representation artifact, not a candidate, so the
    # scene must not label one (task-structure.md section 2.1).
    shape = execute_program(oracles["stacked-vertex-position-step-8"].program.text)
    _, seam_vertices = seam_entity_fingerprints(shape)
    labelled = {key[1] for key in _token(scene, "1")} | {
        key[1] for key in _token(scene, "2")
    }
    assert not labelled & seam_vertices


def test_every_plus_x_reference_face_carries_the_label(
    oracles: dict[str, TaskOracle],
) -> None:
    oracle = oracles["stacked-vertex-position-step-8"]
    shape = execute_program(oracle.program.text)
    plus_x = [face for face in shape.Faces() if _faces_axis(face, "+x")]

    # The outer right face and the rectangular pocket's far wall both satisfy
    # clue 1's existential +x reference, so both are clue-bound entities.
    assert sorted(face_center(face)[0] for face in plus_x) == [6.0, 15.0]
    references = _labelled(oracle_highlights(oracle, shape), "1-ref")
    assert len(references) == len(plus_x)
    assert {key[0] for key in references} == {"face"}


def test_vertex_targets_are_real_corners(oracles: dict[str, TaskOracle]) -> None:
    checked = 0
    for slug, oracle in oracles.items():
        if oracle.task.target_category != TargetCategory.VERTEX:
            continue
        shape = execute_program(oracle.program.text)
        descriptor = oracle.answer.evidence_refs[0].subject
        assert descriptor is not None
        _, vertices = _resolve(SolidIndex.of(shape), descriptor, {})
        assert vertices, slug
        for vertex in vertices:
            assert vertex_is_real_corner(shape, vertex), slug
        checked += 1
    assert checked >= 2


def test_two_clues_naming_one_entity_keep_both_labels(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "box-chamfer-slant-angle")

    shared = _labelled(scene, "Q-ref,1-ref,2-ref")
    assert len(shared) == 1
    key, highlight = next(iter(shared.items()))
    assert key[0] == "face"
    assert highlight.color == TARGET_COLOR
    assert highlight.detail == (
        "the reference the question names and the references of clues 1, 2"
    )
    assert _labelled(scene, "1-ref") == {}
    assert _labelled(scene, "2-ref") == {}
    assert len(_labelled(scene, "T")) == 1


def test_named_reference_set_is_drawn_after_its_set_clues(
    oracles: dict[str, TaskOracle],
) -> None:
    scene = highlights(oracles, "face-named-set-nearest-step-7")
    oracle = oracles["face-named-set-nearest-step-7"]
    shape = execute_program(oracle.program.text)
    areas = {face_fingerprint(face): face.Area() for face in shape.Faces()}

    members = _set_members(scene, "R1")
    assert {key[0] for key in members} == {"face"}
    # The declaration keeps the faces above 30, clue 1 drops the 162 and 49.5
    # faces, and clue 2 drops the 49.5 face, so the set ends at 98 and 79.5.
    assert sorted(round(areas[key[1]], 4) for key in members) == [79.5, 98.0]
    # The declaration and both set clues narrow the set, so its members cite
    # presented items 1, 2, and 3.
    assert {value.label for value in members.values()} == {"R1,1,2,3"}
    assert {value.color for value in members.values()} == {CLUE_COLORS[1]}
    # A set clue narrows only its own set, never the target candidates.
    assert _token(scene, "1") == {}
    assert _token(scene, "2") == {}
    assert _token(scene, "3") == {}
    assert len(_token(scene, "T")) == 1


def test_named_reference_set_that_skips_a_clue_is_not_drawn(
    oracles: dict[str, TaskOracle],
) -> None:
    oracle = oracles["face-named-set-nearest-step-7"]
    # A record whose declared count disagrees with the final solid is not drawn
    # rather than drawn with a different set, so the reviewer sees the defect.
    oracle.reference_sets[0].declared_count = 4
    try:
        scene = highlights(oracles, "face-named-set-nearest-step-7")
    finally:
        oracle.reference_sets[0].declared_count = 5

    assert _set_members(scene, "R1") == {}


def test_a_reference_set_label_merges_with_a_clue_role() -> None:
    set_group = LabelGroup(role="R1", orders=(1, 2))
    merged = merge_highlight(
        Highlight(
            key="set-R1",
            label=set_group.text(),
            detail="reference set R1 after items 1, 2",
            color=CLUE_COLORS[1],
            rank=3,
            groups=(set_group,),
        ),
        Highlight(
            key="clue-3",
            label="3-ref",
            detail="the target face is adjacent to face R1 from clue 2.",
            color=CLUE_COLORS[2],
            rank=4,
        ),
    )

    assert merged.label == "R1,1,2,3-ref"
    assert merged.detail == (
        "reference set R1 after items 1, 2 and the reference of clue 3"
    )
    assert merged.color == CLUE_COLORS[2]


def test_an_answer_role_collapses_the_set_items() -> None:
    set_group = LabelGroup(role="R1", orders=(1, 2))
    merged = merge_highlight(
        Highlight(
            key="set-R1",
            label=set_group.text(),
            detail="reference set R1 after items 1, 2",
            color=CLUE_COLORS[1],
            rank=3,
            groups=(set_group,),
        ),
        Highlight(
            key="target",
            label="T",
            detail="the entity the answer is read from",
            color=TARGET_COLOR,
            rank=0,
        ),
    )

    assert merged.label == "T,R1"
    assert merged.detail == "the answer entity and reference set R1"


def test_two_sets_keep_their_item_numbers_grouped() -> None:
    first = LabelGroup(role="R1", orders=(1, 2))
    second = LabelGroup(role="R2", orders=(3, 4))
    merged = merge_highlight(
        Highlight(
            key="set-R1",
            label=first.text(),
            detail="reference set R1 after items 1, 2",
            color=CLUE_COLORS[1],
            rank=3,
            groups=(first,),
        ),
        Highlight(
            key="set-R2",
            label=second.text(),
            detail="reference set R2 after items 3, 4",
            color=CLUE_COLORS[3],
            rank=5,
            groups=(second,),
        ),
    )

    assert merged.label == "R1,1,2,R2,3,4"


def test_a_target_that_is_also_a_reference_keeps_both_labels() -> None:
    merged = merge_highlight(
        Highlight(
            key="clue-1",
            label="1-ref",
            detail="clue 1: relation",
            color=CLUE_COLORS[0],
            rank=2,
        ),
        Highlight(
            key="target",
            label="T",
            detail="the entity the answer is read from",
            color=TARGET_COLOR,
            rank=0,
        ),
    )

    assert merged.key == "target"
    assert merged.label == "T,1-ref"
    assert merged.color == TARGET_COLOR
    assert merged.detail == "the answer entity and the reference of clue 1"
