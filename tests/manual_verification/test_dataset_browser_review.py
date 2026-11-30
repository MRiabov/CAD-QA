"""Tests for the review queue, clue colours, and read-only ledger views."""

from __future__ import annotations

import sys
import threading
import urllib.error
from collections.abc import Generator
from contextlib import contextmanager
from http.server import ThreadingHTTPServer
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
    cad_graph_key,
    get_json,
    post_json,
    write_absence_ledger,
    write_cad_graph_entities,
    write_cad_graph_measurements,
    write_definitions,
    write_release,
    write_residual_ledger,
    write_support_table,
)
from dataset_browser import LedgerStore, TaskIndex, build_handler
from task_bindings import GraphIndex, graph_entity_paths, load_task_definitions
from task_geometry import edge_center, edge_fingerprint, face_center, face_fingerprint
from task_ledgers import (
    absence_page,
    load_absence_ledger,
    load_residual_ledger,
    residual_page,
)
from task_release import (
    ReviewStore,
    ReviewVerdict,
    TaskRow,
    execute_program,
    load_definition_hashes,
    load_release_rows,
)
from task_review_queue import (
    ReviewQueue,
    ReviewQueueEntry,
    ReviewQueuePage,
    ReviewQueueReason,
    load_support_table,
)
from task_scene import CLUE_COLORS, TARGET_COLOR, scene_digest

QUEUE_TASKS = (
    ("cadqatask:a", "train", "main", "edge", "length", "q1", "1"),
    ("cadqatask:b", "train", "main", "edge", "length", "q2", "2"),
    ("cadqatask:c", "train", "main", "face", "area", "q3", "3"),
    ("cadqatask:d", "test", "main", "edge", "length", "q4", "4"),
    ("cadqatask:e", "test", "main", "edge", "length", "q5", "5"),
)
QUEUE_CLUES = [
    ["property"],
    ["property"],
    ["relation"],
    ["property"],
    ["property"],
]
QUEUE_STEPS = [1, 1, 2, 7, 7]
SUPPORT_ROWS = [
    ("clue_type", "property", 1, True),
    ("clue_type", "property", 7, True),
    ("clue_type", "relation", 2, False),
    ("answer_meaning", "length", 1, True),
    ("answer_meaning", "length", 7, True),
    ("answer_meaning", "area", 2, True),
    ("answer_format", "number", 1, True),
    ("answer_format", "number", 2, True),
    ("answer_format", "number", 7, True),
]


def build_queue(
    tmp_path: Path,
) -> tuple[ReviewQueue, ReviewStore, list[TaskRow]]:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=QUEUE_TASKS,
        clue_types=QUEUE_CLUES,
        steps=QUEUE_STEPS,
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions, tasks=QUEUE_TASKS)
    support_path = tmp_path / "support.parquet"
    write_support_table(support_path, SUPPORT_ROWS)
    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    queue = ReviewQueue(
        load_release_rows(table),
        store,
        load_support_table(support_path),
        "seed",
    )
    return queue, store, load_release_rows(table)


def entry(page: ReviewQueuePage, task_id: str) -> ReviewQueueEntry:
    matches = [entry for entry in page.entries if entry.task.task_id == task_id]
    assert matches, f"{task_id} is not in the queue"
    return matches[0]


def test_queue_restricts_to_supported_cells(tmp_path: Path) -> None:
    queue, _, rows = build_queue(tmp_path)
    page = queue.page(rows, offset=0, limit=50)
    assert page.total == 4
    assert {item.task.task_id for item in page.entries} == {
        "cadqatask:a",
        "cadqatask:b",
        "cadqatask:d",
        "cadqatask:e",
    }
    assert entry(page, "cadqatask:a").cell.clue_type == "property"
    assert entry(page, "cadqatask:a").coverage_gap is True
    assert entry(page, "cadqatask:a").verdict is ReviewVerdict.PENDING


def test_no_clue_task_is_a_required_cell(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions)
    support_path = tmp_path / "support.parquet"
    write_support_table(
        support_path,
        [
            ("answer_meaning", "length", 1, True),
            ("answer_meaning", "area", 2, True),
            ("answer_meaning", "length", 3, True),
            ("answer_format", "number", 1, True),
            ("answer_format", "number", 2, True),
            ("answer_format", "number", 3, True),
        ],
    )
    rows = load_release_rows(table)
    queue = ReviewQueue(
        rows,
        ReviewStore(
            tmp_path / "review-ledger.parquet",
            load_definition_hashes(definitions),
            "reviewer",
        ),
        load_support_table(support_path),
        "seed",
    )
    page = queue.page(rows, offset=0, limit=50)
    assert page.total == 3
    assert {item.cell.clue_type for item in page.entries} == {"none"}


def test_queue_orders_by_gap_then_tier_target(tmp_path: Path) -> None:
    queue, store, rows = build_queue(tmp_path)
    by_id = {row.task_id: row for row in rows}

    store.append(by_id["cadqatask:a"], ReviewVerdict.PASS, None, "a" * 64, 1)
    page = queue.page(rows, offset=0, limit=50)
    assert entry(page, "cadqatask:a").coverage_gap is False
    assert entry(page, "cadqatask:a").verdict is ReviewVerdict.PASS
    assert entry(page, "cadqatask:a").task.review_verdict is ReviewVerdict.PASS
    # The 7-step cell is still uncovered, so those tasks lead the queue.
    assert {item.task.task_id for item in page.entries[:2]} == {
        "cadqatask:d",
        "cadqatask:e",
    }
    assert entry(page, "cadqatask:b").reason is ReviewQueueReason.STABLE_ORDER

    store.append(by_id["cadqatask:d"], ReviewVerdict.PASS, None, "b" * 64, 1)
    page = queue.page(rows, offset=0, limit=50)
    # One of the two 7-step tasks is still below the tier target, so it comes
    # before the step-1 task whose cell is covered.
    order = [item.task.task_id for item in page.entries]
    assert order.index("cadqatask:e") < order.index("cadqatask:b")
    assert entry(page, "cadqatask:e").reason is ReviewQueueReason.TIER_TARGET
    assert entry(page, "cadqatask:e").coverage_gap is False


def test_pending_and_defect_do_not_cover_a_cell(tmp_path: Path) -> None:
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
            task[0]: {1: {"comparison": {"measurement": "length", "comparator": "gt"}}}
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
        checks={task[0]: {1: {"relation": {"relation_type": "has_edge"}}}},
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


@contextmanager
def serve(
    index: TaskIndex,
    *,
    review_store: ReviewStore | None = None,
    ledger_store: LedgerStore | None = None,
) -> Generator[str]:
    dist = Path(index.cache_dir).parent / "dist"
    server = ThreadingHTTPServer(
        ("127.0.0.1", 0),
        build_handler(index, dist, review_store, ledger_store),
    )
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}"
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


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
    ledger_store = LedgerStore(absence, residual)
    with serve(index, review_store=store, ledger_store=ledger_store) as origin:
        facets = get_json(f"{origin}/api/facets")
        assert facets["review_queue_enabled"] is True

        page = get_json(f"{origin}/api/review-queue?limit=50")
        assert page["total"] == 4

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


def test_api_rejects_the_queue_when_no_support_table_is_configured(
    tmp_path: Path,
) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")
    with serve(index) as origin:
        facets = get_json(f"{origin}/api/facets")
        assert facets["review_queue_enabled"] is False
        with pytest.raises(urllib.error.HTTPError) as error:
            get_json(f"{origin}/api/review-queue")
        assert error.value.code == 400
