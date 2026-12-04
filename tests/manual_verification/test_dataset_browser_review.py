"""Tests for the review queue, clue colours, and read-only ledger views."""

from __future__ import annotations

import json
import sys
from pathlib import Path
from uuid import uuid4

import pyarrow as pa
import pyarrow.parquet as pq
import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import (
    PROGRAM,
    TASKS,
    build_queue,
    cad_graph_key,
    get_json,
    post_json,
    serve,
    write_absence_ledger,
    write_cad_graph_entities,
    write_cad_graph_measurements,
    write_definitions,
    write_release,
    write_residual_ledger,
)
from dataset_browser import LedgerStore, TaskIndex
from task_bindings import GraphIndex, graph_entity_paths, load_task_definitions
from task_geometry import edge_center, edge_fingerprint, face_center, face_fingerprint
from task_ledgers import (
    absence_page,
    load_absence_ledger,
    load_release_selection,
    load_residual_ledger,
    load_target_ledger,
    release_selection_page,
    residual_page,
    target_ledger_page,
)
from task_release import (
    ReviewStore,
    ReviewVerdict,
    execute_program,
    load_definition_hashes,
    load_release_rows,
)
from task_review_queue import (
    ReviewQueue,
    ReviewQueueEntry,
    ReviewQueuePage,
    ReviewQueueReason,
)
from task_scene import CLUE_COLORS, TARGET_COLOR, scene_digest


def entry(page: ReviewQueuePage, task_id: str) -> ReviewQueueEntry:
    matches = [entry for entry in page.entries if entry.task.task_id == task_id]
    assert matches, f"{task_id} is not in the queue"
    return matches[0]


def test_queue_contains_every_release_row(tmp_path: Path) -> None:
    queue, _, rows = build_queue(tmp_path)
    page = queue.page(rows, offset=0, limit=50)
    assert page.total == 5
    assert {item.task.task_id for item in page.entries} == {
        "cadqatask:a",
        "cadqatask:b",
        "cadqatask:c",
        "cadqatask:d",
        "cadqatask:e",
    }
    primary = entry(page, "cadqatask:a").predicate
    assert primary is not None
    assert primary.clue_type == "property"
    assert primary.clue_operation == "unknown"
    assert entry(page, "cadqatask:a").coverage_gap is True
    assert entry(page, "cadqatask:a").verdict is ReviewVerdict.PENDING


def test_no_clue_task_uses_the_none_predicate(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions)
    rows = load_release_rows(table)
    queue = ReviewQueue(
        rows,
        ReviewStore(
            tmp_path / "review-ledger.parquet",
            load_definition_hashes(definitions),
            "reviewer",
        ),
        "seed",
    )
    page = queue.page(rows, offset=0, limit=50)
    assert page.total == 3
    predicates = [item.predicate for item in page.entries]
    assert all(predicate is not None for predicate in predicates)
    assert {predicate.clue_type for predicate in predicates if predicate} == {"none"}


def test_queue_orders_by_predicate_then_answer_gap(tmp_path: Path) -> None:
    queue, store, rows = build_queue(tmp_path)
    by_id = {row.task_id: row for row in rows}

    store.append(by_id["cadqatask:a"], ReviewVerdict.PASS, None, "a" * 64, 1)
    page = queue.page(rows, offset=0, limit=50)
    assert entry(page, "cadqatask:a").coverage_gap is False
    assert entry(page, "cadqatask:a").verdict is ReviewVerdict.PASS
    assert entry(page, "cadqatask:a").task.review_verdict is ReviewVerdict.PASS
    # The relation predicate has no pass, so cadqatask:c leads the queue.
    assert page.entries[0].task.task_id == "cadqatask:c"
    assert entry(page, "cadqatask:c").reason is ReviewQueueReason.PREDICATE_GAP

    store.append(by_id["cadqatask:c"], ReviewVerdict.PASS, None, "b" * 64, 1)
    page = queue.page(rows, offset=0, limit=50)
    # Every predicate and answer value now has a pass, so the queue falls back
    # to the stable order; there is no tier target.
    assert entry(page, "cadqatask:c").coverage_gap is False
    assert entry(page, "cadqatask:b").reason is ReviewQueueReason.STABLE_ORDER
    assert {item.reason for item in page.entries} == {ReviewQueueReason.STABLE_ORDER}


def test_pending_and_defect_do_not_cover_a_predicate(tmp_path: Path) -> None:
    queue, store, rows = build_queue(tmp_path)
    by_id = {row.task_id: row for row in rows}

    store.append(by_id["cadqatask:a"], ReviewVerdict.PENDING, None, "a" * 64, 1)
    page = queue.page(rows, offset=0, limit=50)
    assert entry(page, "cadqatask:a").coverage_gap is True

    store.append(
        by_id["cadqatask:a"], ReviewVerdict.DEFECT, "clearer wording", "b" * 64, 1
    )
    page = queue.page(rows, offset=0, limit=50)
    assert entry(page, "cadqatask:a").coverage_gap is True
    assert entry(page, "cadqatask:a").verdict is ReviewVerdict.DEFECT


def test_a_pass_on_an_old_prompt_key_does_not_cover(tmp_path: Path) -> None:
    queue, store, rows = build_queue(tmp_path)
    by_id = {row.task_id: row for row in rows}
    old = by_id["cadqatask:a"].model_copy(update={"prompt_sha256": "f" * 64})
    store.append(old, ReviewVerdict.PASS, None, "a" * 64, 1)

    page = queue.page(rows, offset=0, limit=50)
    assert entry(page, "cadqatask:a").coverage_gap is True
    assert entry(page, "cadqatask:a").verdict is ReviewVerdict.PENDING


def test_scene_colours_the_target_and_clue_entities(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=(TASKS[0],),
        clue_types=[["property", "property"]],
        steps=[2],
    )
    shape = execute_program(PROGRAM)
    faces = list(shape.Faces())
    top = max(faces, key=lambda face: face.Center().z)
    bottom = min(faces, key=lambda face: face.Center().z)
    left = min(faces, key=lambda face: face.Center().x)
    top_hash = face_fingerprint(top)
    bottom_hash = face_fingerprint(bottom)
    left_hash = face_fingerprint(left)

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[
            ("face", top_hash),
            ("face", bottom_hash),
            ("face", left_hash),
        ],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(TASKS[0],),
        bindings={
            TASKS[0][0]: (
                cad_graph_key("cadqaprog:shared", "face", top_hash),
                [
                    (
                        1,
                        "property",
                        [
                            cad_graph_key("cadqaprog:shared", "face", bottom_hash),
                            cad_graph_key("cadqaprog:shared", "face", left_hash),
                        ],
                    ),
                    (
                        2,
                        "property",
                        [cad_graph_key("cadqaprog:shared", "face", top_hash)],
                    ),
                ],
            )
        },
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(TASKS[0][0])
    assert {item.key for item in scene.legend} == {"body", "edge", "target", "clue-1"}
    assert {label.text for label in scene.labels} == {"T,2", "1"}
    assert {part.color for part in scene.parts} >= {TARGET_COLOR, CLUE_COLORS[0]}
    assert {part.key for part in scene.parts} == {None, "target", "clue-1"}
    assert scene_digest(scene) == scene_digest(scene)
    cached = list((tmp_path / "cache").glob("*.json"))
    assert len(cached) == 1
    assert "gold" not in cached[0].name


def test_release_scene_labels_every_possible_target(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    longest = sorted(shape.Edges(), key=lambda edge: edge.Length(), reverse=True)[:2]
    first_hash = edge_fingerprint(longest[0])
    second_hash = edge_fingerprint(longest[1])
    first_key = cad_graph_key("cadqaprog:shared", "edge", first_hash)
    second_key = cad_graph_key("cadqaprog:shared", "edge", second_hash)

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[("edge", first_hash), ("edge", second_hash)],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={
            task[0]: (
                first_key,
                [(1, "property", [first_key, second_key])],
            )
        },
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    # Both edges satisfy the only clue, so both could be the target. Only the
    # bound witness is T; the other is T?.
    assert {label.text for label in scene.labels} == {"T,1", "T?,1"}
    assert {label.color for label in scene.labels} == {TARGET_COLOR}
    possible = next(label for label in scene.labels if label.text == "T?,1")
    assert possible.position == pytest.approx(edge_center(longest[1]))
    assert {entry.key for entry in scene.legend} == {
        "body",
        "edge",
        "target",
        "possible-target",
    }


def test_release_scene_badges_each_option(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    longest = sorted(shape.Edges(), key=lambda edge: edge.Length(), reverse=True)[:2]
    first_hash = edge_fingerprint(longest[0])
    second_hash = edge_fingerprint(longest[1])
    first_key = cad_graph_key("cadqaprog:shared", "edge", first_hash)
    second_key = cad_graph_key("cadqaprog:shared", "edge", second_hash)

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[("edge", first_hash), ("edge", second_hash)],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={task[0]: (first_key, [])},
        choices={task[0]: [("A", first_key), ("B", second_key)]},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    # Each option is badged where its entity sits, separately from the T label.
    assert [(choice.label, choice.position) for choice in scene.choices] == [
        ("A", pytest.approx(edge_center(longest[0]))),
        ("B", pytest.approx(edge_center(longest[1]))),
    ]
    assert [label.text for label in scene.labels] == ["T"]


def test_scene_colours_an_edge_target(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    edge = max(shape.Edges(), key=lambda candidate: candidate.Length())
    edge_hash = edge_fingerprint(edge)

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(graph / "nodes.parquet", entities=[("edge", edge_hash)])
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={task[0]: (cad_graph_key("cadqaprog:shared", "edge", edge_hash), [])},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    assert {item.key for item in scene.legend} == {"body", "edge", "target"}
    assert [label.text for label in scene.labels] == ["T"]
    assert TARGET_COLOR in {part.color for part in scene.parts}
    assert any(part.key == "target" for part in scene.parts)


def test_scene_marks_a_region_target_at_its_centroid(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    top = max(shape.Faces(), key=lambda face: face.Center().z)
    region_key = cad_graph_key("cadqaprog:shared", "region", "target")

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[("face", face_fingerprint(top))],
        regions=[region_key],
    )
    write_cad_graph_measurements(
        graph / "measurements.parquet",
        measurements=[
            (
                region_key,
                "centroid",
                {"kind": "point", "point": {"x": 1.0, "y": 2.0, "z": 3.0}},
            )
        ],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={task[0]: (region_key, [])},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    # A region has no face, edge, or vertex on the final solid, so the solution
    # overlay marks its graph centroid under the target label.
    assert {item.key for item in scene.legend} == {"body", "edge", "target"}
    assert [label.text for label in scene.labels] == ["T"]
    assert scene.labels[0].position[0] == pytest.approx(1.0)
    assert scene.labels[0].position[1] == pytest.approx(2.0)
    assert scene.labels[0].position[2] > 3.0
    assert any(part.key == "target" for part in scene.parts)


def test_scene_is_neutral_without_a_graph(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    table = tmp_path / "release.parquet"
    write_release(table)
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")
    scene = index.scene(TASKS[0][0])
    assert scene.labels == []
    assert {item.key for item in scene.legend} == {"body", "edge"}


def test_release_scene_labels_the_closest_comparison_reference(
    tmp_path: Path,
) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    edges = list(shape.Edges())
    target = max(edges, key=lambda candidate: candidate.Length())
    reference_long = next(
        edge for edge in edges if edge.Length() == pytest.approx(10.0)
    )
    reference_short = next(
        edge for edge in edges if edge.Length() == pytest.approx(5.0)
    )
    target_key = cad_graph_key("cadqaprog:shared", "edge", edge_fingerprint(target))
    long_key = cad_graph_key(
        "cadqaprog:shared", "edge", edge_fingerprint(reference_long)
    )
    short_key = cad_graph_key(
        "cadqaprog:shared", "edge", edge_fingerprint(reference_short)
    )

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[
            ("edge", edge_fingerprint(target)),
            ("edge", edge_fingerprint(reference_long)),
            ("edge", edge_fingerprint(reference_short)),
        ],
    )
    write_cad_graph_measurements(
        graph / "measurements.parquet",
        measurements=[
            (target_key, "length", {"kind": "scalar", "scalar": 20.0}),
            (long_key, "length", {"kind": "scalar", "scalar": 10.0}),
            (short_key, "length", {"kind": "scalar", "scalar": 5.0}),
        ],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={task[0]: (target_key, [(1, "comparison", [target_key])])},
        checks={
            task[0]: {
                1: {
                    "comparison": {
                        "measurement": "length",
                        "comparator": "gt",
                        "reference": {"kind": "filtered"},
                    }
                }
            }
        },
        references={task[0]: {1: [long_key, short_key]}},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    references = [label for label in scene.labels if label.text == "1-ref"]
    assert len(references) == 1
    assert references[0].position == pytest.approx(edge_center(reference_long))
    assert any(part.key == "clue-1-ref" for part in scene.parts)


def test_release_scene_labels_every_relation_reference(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    target = max(shape.Edges(), key=lambda candidate: candidate.Length())
    faces = list(shape.Faces())
    top = max(faces, key=lambda face: face.Center().z)
    bottom = min(faces, key=lambda face: face.Center().z)
    target_key = cad_graph_key("cadqaprog:shared", "edge", edge_fingerprint(target))
    top_key = cad_graph_key("cadqaprog:shared", "face", face_fingerprint(top))
    bottom_key = cad_graph_key("cadqaprog:shared", "face", face_fingerprint(bottom))

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[
            ("edge", edge_fingerprint(target)),
            ("face", face_fingerprint(top)),
            ("face", face_fingerprint(bottom)),
        ],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={task[0]: (target_key, [(1, "relation", [target_key])])},
        checks={
            task[0]: {
                1: {
                    "relation": {
                        "relation_type": "has_edge",
                        "object": {"kind": "filtered"},
                    }
                }
            }
        },
        references={task[0]: {1: [top_key, bottom_key]}},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    positions = {
        tuple(round(value, 4) for value in label.position)
        for label in scene.labels
        if label.text == "1-ref"
    }
    assert positions == {
        tuple(round(value, 4) for value in face_center(top)),
        tuple(round(value, 4) for value in face_center(bottom)),
    }


def test_release_scene_marks_a_region_reference_at_its_centroid(
    tmp_path: Path,
) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    top = max(shape.Faces(), key=lambda face: face.Center().z)
    target_key = cad_graph_key("cadqaprog:shared", "face", face_fingerprint(top))
    region_key = uuid4()

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[("face", face_fingerprint(top))],
        regions=[region_key],
    )
    write_cad_graph_measurements(
        graph / "measurements.parquet",
        measurements=[
            (
                target_key,
                "centroid",
                {"kind": "point", "point": {"x": 0.0, "y": 0.0, "z": 5.0}},
            ),
            (
                region_key,
                "centroid",
                {"kind": "point", "point": {"x": 1.0, "y": 2.0, "z": 2.0}},
            ),
        ],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={task[0]: (target_key, [(1, "comparison", [target_key])])},
        checks={
            task[0]: {
                1: {
                    "comparison": {
                        "measurement": "centroid_z",
                        "comparator": "gt",
                        "reference": {"kind": "filtered"},
                    }
                }
            }
        },
        references={task[0]: {1: [region_key]}},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    reference = next(label for label in scene.labels if label.text == "1-ref")
    # A point label sits above its marker on a leader line.
    assert reference.position[:2] == pytest.approx((1.0, 2.0))
    assert reference.position[2] > 2.0
    assert any(part.key == "clue-1-ref" and part.marker for part in scene.parts)


def test_release_scene_labels_a_pair_answer_question_reference(
    tmp_path: Path,
) -> None:
    pytest.importorskip("cadquery")
    task = TASKS[0]
    table = tmp_path / "release.parquet"
    write_release(table, tasks=(task,), steps=[1])
    shape = execute_program(PROGRAM)
    faces = list(shape.Faces())
    top = max(faces, key=lambda face: face.Center().z)
    bottom = min(faces, key=lambda face: face.Center().z)
    top_key = cad_graph_key("cadqaprog:shared", "face", face_fingerprint(top))
    bottom_key = cad_graph_key("cadqaprog:shared", "face", face_fingerprint(bottom))

    graph = tmp_path / "graph"
    graph.mkdir()
    write_cad_graph_entities(
        graph / "nodes.parquet",
        entities=[
            ("face", face_fingerprint(top)),
            ("face", face_fingerprint(bottom)),
        ],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        tasks=(task,),
        bindings={
            task[0]: (
                top_key,
                [
                    (1, "property", [bottom_key]),
                    (2, "property", [top_key]),
                ],
            )
        },
        reference_clue_ids={task[0]: f"{task[0]}:clue-1"},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
        graph=GraphIndex(graph_entity_paths(graph)),
    )

    scene = index.scene(task[0])
    reference = next(label for label in scene.labels if label.text == "Q-ref,1")
    assert reference.position == pytest.approx(face_center(bottom))
    assert reference.color == TARGET_COLOR


def write_ledgers(tmp_path: Path) -> tuple[Path, Path]:
    absence = tmp_path / "absence-ledger.parquet"
    write_absence_ledger(
        absence,
        [
            {
                "ledger_id": uuid4(),
                "run_id": "run1",
                "release_id": "cadqarel:abc",
                "pipeline_stage": "02b_execute_cadquery",
                "subject_kind": "program",
                "subject_identity": "program:cadqaprog:x@deadbeef",
                "deficit_class": None,
                "reason_code": "cadquery_exception",
                "disposition": "corpus_defect",
                "evidence": "failure:failure-1",
                "evidence_sha256": None,
            }
        ],
    )
    residual = tmp_path / "residual-ledger.parquet"
    write_residual_ledger(
        residual,
        [
            {
                "ledger_id": uuid4(),
                "run_id": "run1",
                "release_id": "cadqarel:abc",
                "draw_index": 0,
                "program_id": "cadqaprog:x",
                "program_sha256": "d" * 64,
                "status": "match",
                "mismatch_count": 0,
                "mismatch_kinds": [],
                "evidence": None,
                "sample_seed": "seed",
                "pool_sha256": "e" * 64,
                "pool_size": 1,
                "sample_size": 1,
                "sample_kind": "census",
                "bound_p": "0.01",
                "draw_sha256": "f" * 64,
                "differential_version": "1",
                "tolerance_policy_sha256": "a" * 64,
            }
        ],
    )
    return absence, residual


def test_ledgers_read_and_page(tmp_path: Path) -> None:
    absence, residual = write_ledgers(tmp_path)
    absence_rows = load_absence_ledger(absence)
    residual_rows = load_residual_ledger(residual)
    assert absence_rows is not None and len(absence_rows) == 1
    assert residual_rows is not None and len(residual_rows) == 1

    page = absence_page(absence, absence_rows, offset=0, limit=50)
    assert page.available is True
    assert page.total == 1
    assert page.rows[0].disposition == "corpus_defect"

    missing = absence_page(tmp_path / "missing.parquet", None, offset=0, limit=50)
    assert missing.available is False
    assert "missing.parquet" in (missing.reason or "")

    residual_page_value = residual_page(residual, residual_rows, offset=0, limit=50)
    assert residual_page_value.available is True
    assert residual_page_value.rows[0].status == "match"


def test_ledger_with_the_wrong_schema_is_rejected(tmp_path: Path) -> None:
    path = tmp_path / "bad.parquet"
    pq.write_table(pa.table({"not_a_ledger": [1]}), path)
    with pytest.raises(ValueError, match="missing"):
        load_absence_ledger(path)


def write_control_records(tmp_path: Path) -> tuple[Path, Path]:
    """Write one live target ledger and one release selection."""

    target = tmp_path / "target-ledger.json"
    target.write_text(
        json.dumps(
            {
                "plan_version": 3,
                "update_sequence": 1,
                "expansion_round": 0,
                "reassignments": {},
                "rows": [
                    {
                        "pipeline_stage": "03b-construct-task-definitions",
                        "quota_target": {
                            "split": "train",
                            "task_reasoning_step_count": 1,
                            "quota_dimension": "target_category",
                            "dimension_value": "volume",
                        },
                        "cadevolve_program_family_id": "family-a",
                        "accepted_count": 2,
                        "rejected_count": 1,
                        "remaining_count": 5,
                        "deficit_class": "construction_deficit",
                        "allocation_detail": "no_cover",
                        "rejection_counts": {"predicate_margin": 1},
                        "attempt_count": 3,
                    }
                ],
                "decisions": [],
            }
        ),
        encoding="utf-8",
    )
    selection = tmp_path / "release-selection.json"
    selection.write_text(
        json.dumps(
            {
                "plan_version": 3,
                "release_seed": 7,
                "policy_sha256": "a" * 64,
                "target_ledger_sha256": "b" * 64,
                "scope": "p0",
                "selected_task_ids": ["task-1"],
                "unselected_task_ids": ["task-2"],
                "repair_swaps": 0,
                "outcomes": [
                    {
                        "quota_target": {
                            "split": "train",
                            "task_reasoning_step_count": 1,
                            "quota_dimension": "target_category",
                            "dimension_value": "volume",
                        },
                        "release_target_count": 3,
                        "release_maximum": 4,
                        "selected_count": 1,
                        "disposition": "underfilled",
                        "detail": "the candidate pool holds one volume task",
                    }
                ],
            }
        ),
        encoding="utf-8",
    )
    return target, selection


def test_control_records_read_and_page(tmp_path: Path) -> None:
    target, selection = write_control_records(tmp_path)

    rows = load_target_ledger(target)
    assert rows is not None and len(rows) == 1
    assert rows[0].dimension_value == "volume"
    assert rows[0].remaining_count == 5
    page = target_ledger_page(target, rows, offset=0, limit=50)
    assert page.available is True
    assert page.rows[0].allocation_detail == "no_cover"
    assert "5 remaining" in (page.summary or "")

    record = load_release_selection(selection)
    assert record is not None
    assert record.selected_count == 1 and record.unselected_count == 1
    selection_page_value = release_selection_page(selection, record, offset=0, limit=50)
    assert selection_page_value.available is True
    assert selection_page_value.rows[0].disposition == "underfilled"
    assert "1 selected" in (selection_page_value.summary or "")


def test_control_record_with_the_wrong_shape_is_rejected(tmp_path: Path) -> None:
    path = tmp_path / "not-a-ledger.json"
    path.write_text(json.dumps({"rows": "nope"}), encoding="utf-8")
    with pytest.raises(ValueError, match="no rows"):
        load_target_ledger(path)
    path.write_text(json.dumps({"outcomes": "nope"}), encoding="utf-8")
    with pytest.raises(ValueError, match="no outcomes"):
        load_release_selection(path)


def test_api_serves_the_queue_and_ledgers(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    queue, store, _rows = build_queue(tmp_path)
    absence, residual = write_ledgers(tmp_path)
    table = tmp_path / "release.parquet"
    definitions = tmp_path / "definitions.parquet"
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        review_store=store,
        definitions=load_task_definitions(definitions),
        review_queue=queue,
    )
    target, selection = write_control_records(tmp_path)
    ledger_store = LedgerStore(absence, residual, target, selection)
    with serve(index, review_store=store, ledger_store=ledger_store) as origin:
        facets = get_json(f"{origin}/api/facets")
        assert facets["review_queue_enabled"] is True

        page = get_json(f"{origin}/api/review-queue?limit=50")
        assert page["total"] == 5

        status, review = post_json(
            f"{origin}/api/reviews",
            {"task_id": "cadqatask:a", "verdict": "pending"},
        )
        assert status == 201
        assert review["verdict"] == "pending"

        latest = get_json(f"{origin}/api/reviews?task_id=cadqatask%3Aa")
        assert latest["review"]["verdict"] == "pending"

        absence_page_value = get_json(f"{origin}/api/absence-ledger?limit=50")
        assert absence_page_value["available"] is True
        assert absence_page_value["total"] == 1

        residual_page_value = get_json(f"{origin}/api/residual-ledger?limit=50")
        assert residual_page_value["available"] is True
        assert residual_page_value["rows"][0]["status"] == "match"

        target_page_value = get_json(f"{origin}/api/target-ledger?limit=50")
        assert target_page_value["available"] is True
        assert target_page_value["rows"][0]["dimension_value"] == "volume"

        selection_page_value = get_json(f"{origin}/api/release-selection?limit=50")
        assert selection_page_value["available"] is True
        assert selection_page_value["rows"][0]["disposition"] == "underfilled"


def test_api_serves_the_queue_without_a_support_table(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions)
    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    rows = load_release_rows(table)
    queue = ReviewQueue(rows, store, "seed")
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        review_store=store,
        definitions=load_task_definitions(definitions),
        review_queue=queue,
    )
    with serve(index, review_store=store) as origin:
        facets = get_json(f"{origin}/api/facets")
        assert facets["review_queue_enabled"] is True
        page = get_json(f"{origin}/api/review-queue?limit=50")
        assert page["total"] == 3


def test_step_scoped_release_outcome_carries_no_split(tmp_path: Path) -> None:
    """A step-scoped target has no split, and reading it must not reject."""

    path = tmp_path / "release-selection.json"
    path.write_text(
        json.dumps(
            {
                "selected_task_ids": [],
                "unselected_task_ids": [],
                "repair_swaps": 0,
                "outcomes": [
                    {
                        "quota_target": {
                            "split": "",
                            "task_reasoning_step_count": 9,
                            "quota_dimension": "clue_type",
                            "dimension_value": "relation",
                        },
                        "release_target_count": 0,
                        "release_maximum": 1,
                        "selected_count": 2,
                        "disposition": "infeasible",
                        "detail": "the coverage floor makes the bound impossible",
                    }
                ],
            }
        ),
        encoding="utf-8",
    )

    record = load_release_selection(path)
    assert record is not None
    assert record.outcomes[0].split == ""
    assert record.outcomes[0].task_reasoning_step_count == 9
