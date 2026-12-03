"""Tests for the dataset browser API and scene cache."""

from __future__ import annotations

import json
import shutil
import sys
import threading
import urllib.error
import urllib.request
from collections.abc import Iterator
from http.server import ThreadingHTTPServer
from pathlib import Path
from typing import Any

import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import (
    TASKS,
    post_json,
    prompt,
    write_definitions,
    write_release,
)
from dataset_browser import ClueMatch, TaskFilter, TaskIndex, build_handler
from task_bindings import load_task_definitions
from task_oracles import GoldStore, GoldVerdict, GoldVerdictRequest, load_oracle_rows
from task_release import (
    RENDERED_PARTS_DIR,
    ReviewStore,
    ReviewVerdict,
    load_definition_hashes,
    load_release_rows,
    load_run_rows,
    prompt_preview,
    selected_task_ids,
)
from task_review_queue import GoldReviewQueue
from task_scene import SCENE_VERSION, TARGET_COLOR, PrimitiveKind, scene_digest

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


@pytest.fixture()
def index(tmp_path: Path) -> TaskIndex:
    table = tmp_path / "release.parquet"
    write_release(table)
    return TaskIndex(load_release_rows(table), tmp_path / "cache", "release")


@pytest.fixture()
def origin(tmp_path: Path, index: TaskIndex) -> Iterator[str]:
    dist = tmp_path / "dist"
    server = ThreadingHTTPServer(("127.0.0.1", 0), build_handler(index, dist))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}"
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def gold_index_over(directory: Path, cache: Path) -> TaskIndex:
    """Build the gold index over one directory of oracle records."""

    rows = load_oracle_rows(directory)
    return TaskIndex(
        rows,
        cache,
        "gold",
        gold_store=GoldStore(directory, "tester"),
        review_queue=GoldReviewQueue(rows),
    )


def clear_verdict(directory: Path, task_id: str) -> None:
    """Reset one record's verdict so the queue has a record to review."""

    path = directory / f"{task_id}.json"
    document = json.loads(path.read_text(encoding="utf-8"))
    verification = document["verification"]
    verification["status"] = "proposed"
    verification["rejection"] = None
    verification["verified_at"] = None
    verification["verified_by"] = None
    path.write_text(json.dumps(document, indent=2) + "\n", encoding="utf-8")


@pytest.fixture()
def gold_index(tmp_path: Path) -> TaskIndex:
    directory = tmp_path / "oracles"
    shutil.copytree(ORACLES, directory)
    return gold_index_over(directory, tmp_path / "cache")


@pytest.fixture()
def unreviewed_gold_index(tmp_path: Path) -> TaskIndex:
    """A gold index whose record set still holds one unreviewed record.

    Every checked-in record carries a verdict once the owner has reviewed the
    set, so the unreviewed queue state is built here instead of read from the
    repository: the ordering and the verdict transition are the contract, not
    the review state of the current record set.
    """

    directory = tmp_path / "oracles"
    shutil.copytree(ORACLES, directory)
    clear_verdict(directory, "box-volume")
    return gold_index_over(directory, tmp_path / "cache")


@pytest.fixture()
def gold_origin(tmp_path: Path, gold_index: TaskIndex) -> Iterator[str]:
    dist = tmp_path / "dist"
    server = ThreadingHTTPServer(("127.0.0.1", 0), build_handler(gold_index, dist))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}"
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def get_json(url: str) -> dict[str, Any]:
    with urllib.request.urlopen(url, timeout=10) as response:
        return json.loads(response.read())


def get_text(url: str) -> str:
    with urllib.request.urlopen(url, timeout=10) as response:
        return response.read().decode("utf-8")


def test_prompt_preview_strips_the_program_fence() -> None:
    preview = prompt_preview(prompt("How long is the target edge?"))
    assert preview == "How long is the target edge?"
    assert "Directions" not in preview
    assert "import cadquery" not in preview


def test_point_and_box_answers_read_the_release_numbers(tmp_path: Path) -> None:
    """A coordinate and a bounding box are numbers in the release, not text.

    The release stores `Point3D` the way the CAD graph does, so the browser has
    to read floats and print them at the answer precision (`DS-REQ-14`); a
    reader that expects text rejects every coordinate row.
    """

    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS[:2],
        answer_formats=["coordinate", "bounding_box"],
        answers=[
            {"kind": "point", "point": {"x": -100.0, "y": 0.0, "z": 90120.0}},
            {
                "kind": "bounding_box",
                "bounding_box": {
                    "min": {"x": 0.0, "y": -0.0, "z": 1e-12},
                    "max": {"x": 1.0, "y": 2.0, "z": 3.0},
                },
            },
        ],
    )
    rows = load_release_rows(table)
    assert [row.answer for row in rows] == [
        "(-100, 0, 90120)",
        "min (0, 0, 0) max (1, 2, 3)",
    ]
    index = TaskIndex(rows, tmp_path / "cache", "release")
    assert index.detail(TASKS[0][0]).answer == "(-100, 0, 90120)"


def test_page_filters_and_paginates(index: TaskIndex) -> None:
    page = index.page(
        offset=0,
        limit=2,
        order="file",
        seed="0",
    )
    assert page.total == 3
    assert [task.task_id for task in page.tasks] == ["cadqatask:aaa", "cadqatask:bbb"]

    train = index.page(
        offset=0,
        limit=50,
        order="file",
        seed="0",
        filters=TaskFilter(splits=["train"]),
    )
    assert train.total == 2

    area = index.page(
        offset=0,
        limit=50,
        order="file",
        seed="0",
        filters=TaskFilter(search="area"),
    )
    assert [task.task_id for task in area.tasks] == ["cadqatask:bbb"]

    random_page = index.page(
        offset=0,
        limit=50,
        order="random",
        seed="seed",
    )
    assert {task.task_id for task in random_page.tasks} == {
        "cadqatask:aaa",
        "cadqatask:bbb",
        "cadqatask:ccc",
    }


def test_page_filters_every_review_dimension(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        clue_types=[["property", "comparison"], ["property"], []],
        steps=[6, 7, 6],
        geometry_required=[True, False, True],
        families=["family-one", "family-two", "family-one"],
    )
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")

    assert index.facets.clue_types == ["comparison", "none", "property"]
    assert index.facets.steps == [6, 7]
    assert index.facets.program_families == ["family-one", "family-two"]
    assert index.facets.review_states == [
        "unreviewed",
        "pending",
        "pass",
        "defect",
    ]

    def ids(filters: TaskFilter) -> list[str]:
        page = index.page(offset=0, limit=50, order="file", seed="0", filters=filters)
        return [task.task_id for task in page.tasks]

    assert ids(TaskFilter(clue_types=["property"])) == [
        "cadqatask:aaa",
        "cadqatask:bbb",
    ]
    assert ids(
        TaskFilter(clue_types=["property", "comparison"], clue_match=ClueMatch.ALL)
    ) == ["cadqatask:aaa"]
    assert ids(TaskFilter(clue_types=["none"])) == ["cadqatask:ccc"]
    assert ids(TaskFilter(clue_count_min=2)) == ["cadqatask:aaa"]
    assert ids(TaskFilter(clue_count_max=1)) == [
        "cadqatask:bbb",
        "cadqatask:ccc",
    ]
    assert ids(TaskFilter(steps=[7])) == ["cadqatask:bbb"]
    assert ids(TaskFilter(program_families=["family-one"])) == [
        "cadqatask:aaa",
        "cadqatask:ccc",
    ]
    assert ids(TaskFilter(geometry_required=False)) == ["cadqatask:bbb"]
    assert ids(TaskFilter(answer_formats=["number"], target_categories=["face"])) == [
        "cadqatask:bbb"
    ]


def test_page_filters_by_clue_operation(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        clue_types=[["property"], ["property"], ["relation"]],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        bindings={
            "cadqatask:aaa": (None, [(1, "property", [])]),
            "cadqatask:bbb": (None, [(1, "property", [])]),
            "cadqatask:ccc": (None, [(1, "relation", [])]),
        },
        checks={
            "cadqatask:aaa": {
                1: {"property": {"measurement": "area", "comparator": "gt"}}
            },
            "cadqatask:bbb": {
                1: {"property": {"measurement": "centroid_x", "comparator": "gt"}}
            },
            "cadqatask:ccc": {1: {"relation": {"relation_type": "adjacent_to"}}},
        },
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
    )

    assert index.facets.clue_operations == ["adjacent_to", "area", "centroid"]

    def ids(filters: TaskFilter) -> list[str]:
        page = index.page(offset=0, limit=50, order="file", seed="0", filters=filters)
        return [task.task_id for task in page.tasks]

    assert ids(TaskFilter(clue_operations=["area"])) == ["cadqatask:aaa"]
    assert ids(TaskFilter(clue_operations=["centroid"])) == ["cadqatask:bbb"]
    assert ids(TaskFilter(clue_operations=["area", "adjacent_to"])) == [
        "cadqatask:aaa",
        "cadqatask:ccc",
    ]
    assert ids(TaskFilter(clue_operations=["length"])) == []


def test_detail_names_each_clues_narrowing(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(
        definitions,
        bindings={
            "cadqatask:aaa": (None, [(1, "provenance", []), (2, "aggregation", [])]),
        },
        checks={
            "cadqatask:aaa": {
                1: {"provenance": {"source_line": 29}},
            },
        },
        narrows={"cadqatask:aaa": {1: (4, 2), 2: (2, 1)}},
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        definitions=load_task_definitions(definitions),
    )

    clues = index.detail("cadqatask:aaa").clues
    assert [(clue.order, clue.clue_type, clue.before, clue.after) for clue in clues] == [
        (1, "provenance", 4, 2),
        (2, "aggregation", 2, 1),
    ]
    assert [clue.program_line for clue in clues] == [29, None]


def test_page_filters_by_review_state(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions)
    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    index = TaskIndex(
        load_release_rows(table), tmp_path / "cache", "release", review_store=store
    )

    def ids(states: list[str]) -> list[str]:
        page = index.page(
            offset=0,
            limit=50,
            order="file",
            seed="0",
            filters=TaskFilter(review_states=states),
        )
        return [task.task_id for task in page.tasks]

    assert ids(["unreviewed"]) == ["cadqatask:aaa", "cadqatask:bbb", "cadqatask:ccc"]
    store.append(
        index.by_id["cadqatask:aaa"],
        ReviewVerdict.DEFECT,
        "the target edge is the wrong one",
        "d" * 64,
        1,
    )
    assert ids(["defect"]) == ["cadqatask:aaa"]
    assert ids(["unreviewed"]) == ["cadqatask:bbb", "cadqatask:ccc"]


def test_gold_page_filters_by_possible_answers_and_state_scope(
    tmp_path: Path,
) -> None:
    index = TaskIndex(
        load_oracle_rows(ORACLES, recursive=True), tmp_path / "cache", "gold"
    )

    by_answer_count = index.filtered(TaskFilter(possible_answer_min=6))
    assert by_answer_count
    assert all(
        row.possible_answer_count is not None and row.possible_answer_count >= 6
        for row in by_answer_count
    )

    intermediate = index.filtered(TaskFilter(state_scopes=["intermediate"]))
    assert intermediate
    assert all(row.state_scope == "intermediate" for row in intermediate)

    assert "area" in index.facets.clue_operations
    area_tasks = index.filtered(TaskFilter(clue_operations=["area"]))
    assert area_tasks
    assert all("area" in row.clue_operations for row in area_tasks)


def test_detail_has_program_and_diagnostics(index: TaskIndex) -> None:
    task = index.detail("cadqatask:aaa")
    assert task.answer == "1000"
    assert task.program_id == "cadqaprog:shared"
    assert task.program_sha256 == "b" * 64
    assert task.prompt_sha256 == f"{1:064x}"
    assert "result = cq.Workplane" in task.program
    assert {entry.label for entry in task.diagnostics} >= {"task_id", "tolerance"}


def test_facets_carry_the_input_path(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        input_path=str(table),
    )
    assert index.facets.input_path == str(table)
    assert index.facets.input_kind == "release"


def rendered_run(tmp_path: Path) -> tuple[Path, Path]:
    """Build a run directory with two rendered revisions of the fixture rows."""

    run = tmp_path / "run0001"
    parts = run / RENDERED_PARTS_DIR
    parts.mkdir(parents=True)
    write_release(parts / f"shard-00-00-{'a' * 64}.parquet")
    newer = (
        "cadqatask:aaa",
        "train",
        "main",
        "edge",
        "length",
        "A newer question?",
        "1000",
    )
    write_release(parts / f"shard-00-01-{'b' * 64}.parquet", tasks=(newer,))
    return run, parts


def test_run_rows_use_the_latest_rendered_revision(tmp_path: Path) -> None:
    run, parts = rendered_run(tmp_path)

    rows, table_path = load_run_rows(run)

    assert table_path == parts
    assert [row.task_id for row in rows] == [task[0] for task in TASKS]
    assert rows[0].prompt is not None
    assert "A newer question?" in rows[0].prompt
    assert "How long is the target edge?" not in rows[0].prompt


def test_run_rows_apply_the_03d_selection(tmp_path: Path) -> None:
    run, _ = rendered_run(tmp_path)
    selection = run / "03d-select-release-tasks" / "release-selection.json"
    selection.parent.mkdir(parents=True)
    selection.write_text(
        json.dumps({"selected_task_ids": ["cadqatask:aaa", "cadqatask:ccc"]}),
        encoding="utf-8",
    )

    rows, _ = load_run_rows(run)

    assert [row.task_id for row in rows] == ["cadqatask:aaa", "cadqatask:ccc"]
    assert selected_task_ids(run) == {"cadqatask:aaa", "cadqatask:ccc"}


def test_run_rows_name_a_selected_task_the_parts_lack(tmp_path: Path) -> None:
    run, _ = rendered_run(tmp_path)
    selection = run / "03d-select-release-tasks" / "release-selection.json"
    selection.parent.mkdir(parents=True)
    selection.write_text(
        json.dumps({"selected_task_ids": ["cadqatask:missing"]}),
        encoding="utf-8",
    )

    with pytest.raises(SystemExit, match="missing 1 selected task"):
        load_run_rows(run)


def test_run_rows_reject_a_repeated_task_in_one_revision(tmp_path: Path) -> None:
    run = tmp_path / "run0001"
    parts = run / RENDERED_PARTS_DIR
    parts.mkdir(parents=True)
    write_release(parts / f"shard-00-00-{'a' * 64}.parquet", tasks=(TASKS[0],))
    write_release(parts / f"shard-01-00-{'a' * 64}.parquet", tasks=(TASKS[0],))

    with pytest.raises(SystemExit, match="repeat task_id"):
        load_run_rows(run)


def test_scene_is_cached_by_program(index: TaskIndex, tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    first = index.scene("cadqatask:aaa")
    second = index.scene("cadqatask:bbb")
    primitive_kinds = {part.primitive_kind for part in first.parts}
    assert primitive_kinds == {PrimitiveKind.TRIANGLES, PrimitiveKind.LINES}
    assert first.triangle_count > 0
    assert first.parts[0].positions == second.parts[0].positions
    assert len(list((tmp_path / "cache").glob("*.json"))) == 1


def test_api_serves_tasks_and_detail(origin: str) -> None:
    facets = get_json(f"{origin}/api/facets")
    assert facets["task_count"] == 3
    assert facets["input_path"] == ""

    page = get_json(f"{origin}/api/tasks?limit=2")
    assert page["total"] == 3
    assert len(page["tasks"]) == 2

    task = get_json(f"{origin}/api/tasks/cadqatask%3Aaaa")
    assert task["answer"] == "1000"
    assert task["program_id"] == "cadqaprog:shared"
    assert "How long is the target edge?" in task["prompt"]


def test_api_reads_repeated_filters_and_rejects_inverted_bounds(
    tmp_path: Path,
) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        clue_types=[["property", "comparison"], ["property"], []],
        steps=[6, 7, 6],
    )
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")
    server = ThreadingHTTPServer(
        ("127.0.0.1", 0), build_handler(index, tmp_path / "dist")
    )
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        base = f"http://127.0.0.1:{server.server_port}"
        page = get_json(
            f"{base}/api/tasks?clue_type=property&clue_type=comparison&clue_match=all"
        )
        assert page["total"] == 1
        assert page["tasks"][0]["task_id"] == "cadqatask:aaa"
        assert page["tasks"][0]["clue_types"] == ["property", "comparison"]

        with pytest.raises(urllib.error.HTTPError) as error:
            get_json(f"{base}/api/tasks?clue_count_min=3&clue_count_max=1")
        assert error.value.code == 400
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def test_api_serves_the_scene(origin: str) -> None:
    pytest.importorskip("cadquery")
    scene = get_json(f"{origin}/api/tasks/cadqatask%3Aaaa/scene")
    assert scene["triangle_count"] > 0
    assert {part["primitive_kind"] for part in scene["parts"]} == {
        "triangles",
        "lines",
    }


def test_api_rejects_an_unknown_task(origin: str) -> None:
    with pytest.raises(urllib.error.HTTPError) as error:
        get_json(f"{origin}/api/tasks/cadqatask%3Amissing")
    assert error.value.code == 404


def test_static_fallback_names_the_build_step(origin: str) -> None:
    page = get_text(f"{origin}/")
    assert "Dataset browser is not built" in page
    assert "pnpm build" in page


def test_static_serves_the_built_index(tmp_path: Path, index: TaskIndex) -> None:
    dist = tmp_path / "dist"
    dist.mkdir()
    (dist / "index.html").write_text(
        "<html>dataset browser shell</html>", encoding="utf-8"
    )
    server = ThreadingHTTPServer(("127.0.0.1", 0), build_handler(index, dist))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        origin = f"http://127.0.0.1:{server.server_port}"
        assert "dataset browser shell" in get_text(f"{origin}/")
        assert "dataset browser shell" in get_text(f"{origin}/tasks/anything")
        with pytest.raises(urllib.error.HTTPError) as error:
            get_text(f"{origin}/favicon.ico")
        assert error.value.code == 404
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def test_gold_index_serves_the_checked_in_records(tmp_path: Path) -> None:
    index = TaskIndex(load_oracle_rows(ORACLES), tmp_path / "cache", "gold")

    assert index.facets.input_kind == "gold"
    assert index.facets.task_count == 21
    assert index.facets.splits == ["gold"]
    assert index.facets.subsets == ["oracle"]

    detail = index.detail("box-with-hole-topology-change")
    assert detail.prompt is None
    assert detail.answer == "2"
    assert detail.oracle is not None
    assert detail.oracle.verification.status.value == "verified"
    assert detail.oracle.gold_query.expected_stdout == "2"
    assert detail.oracle.task.target_category.value == "operation"
    assert (
        detail.oracle.task.question == "How many faces does the cutBlind operation add?"
    )

    page = index.page(
        offset=0,
        limit=50,
        order="file",
        seed="0",
        filters=TaskFilter(search="topology"),
    )
    assert [task.task_id for task in page.tasks] == ["box-with-hole-topology-change"]
    assert page.tasks[0].preview == "How many faces does the cutBlind operation add?"


def test_gold_scene_renders_the_program(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    index = TaskIndex(load_oracle_rows(ORACLES), tmp_path / "cache", "gold")

    first = index.scene("box-volume")
    second = index.scene("box-face-count")

    assert first.triangle_count > 0
    assert first.parts[0].positions == second.parts[0].positions
    # A gold scene is cached per record, because each record colours its own
    # entities even when two records share one program.
    assert len(list((tmp_path / "cache").glob("*.json"))) == 2


def test_gold_scene_colours_the_record_target(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    index = TaskIndex(load_oracle_rows(ORACLES), tmp_path / "cache", "gold")

    scene = index.scene("box-with-hole-top-face-area")

    assert scene.scene_version == SCENE_VERSION
    assert any(part.color == TARGET_COLOR for part in scene.parts)
    # The target face is also a member of the set clue 1 leaves.
    assert "T,1" in {label.text for label in scene.labels}


def test_gold_scene_cache_follows_a_record_edit(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    directory = tmp_path / "oracles"
    shutil.copytree(ORACLES, directory)
    rows = load_oracle_rows(directory, recursive=True)
    index = TaskIndex(rows, tmp_path / "cache", "gold")
    task_id = "face-named-set-nearest-step-6"

    first = index.scene(task_id)
    first_target = next(
        label.position for label in first.labels if "T" in label.text.split(",")
    )
    assert first_target[0] == pytest.approx(-10.0)

    row = index.by_id[task_id]
    assert row.oracle is not None
    descriptor = row.oracle.answer.evidence_refs[0].subject
    assert descriptor is not None
    descriptor.filters["area"] = "162"

    second = index.scene(task_id)
    second_target = next(
        label.position for label in second.labels if "T" in label.text.split(",")
    )
    assert second_target[2] == pytest.approx(2.5)
    assert len(list((tmp_path / "cache").glob("*.json"))) == 2


def test_gold_scene_labels_every_member_of_a_reference_set(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    index = TaskIndex(load_oracle_rows(ORACLES), tmp_path / "cache", "gold")

    scene = index.scene("stacked-vertex-position-step-8")

    # Clue 1's +x reference matches the outer right face (x=15) and the
    # rectangular pocket's far wall (x=6). Both are highlighted, so both carry
    # a sprite; the label is not collapsed onto one member of the set.
    reference_x = sorted(
        label.position[0] for label in scene.labels if label.text == "1-ref"
    )
    assert reference_x == [6.0, 15.0]


def test_gold_scene_marks_entities_that_have_no_geometry(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    index = TaskIndex(load_oracle_rows(ORACLES), tmp_path / "cache", "gold")

    vertex = index.scene("stacked-vertex-position-step-8")
    probe = index.scene("box-membership-inside")

    assert any(part.marker for part in vertex.parts)
    assert any(part.marker for part in probe.parts)
    # A face and an edge carry their own geometry, so their parts stay drawn
    # when the solution highlight is off.
    assert all(
        not part.marker
        for part in vertex.parts
        if part.primitive_kind is PrimitiveKind.TRIANGLES
    )


def test_gold_scene_labels_a_shared_reference_with_every_clue(
    tmp_path: Path,
) -> None:
    pytest.importorskip("cadquery")
    index = TaskIndex(load_oracle_rows(ORACLES), tmp_path / "cache", "gold")

    scene = index.scene("box-chamfer-slant-angle")

    shared = next(entry for entry in scene.legend if entry.label == "Q-ref,1-ref,2-ref")
    assert shared.key == "question-ref"
    assert shared.detail == (
        "the reference the question names and the references of clues 1, 2"
    )
    assert "Q-ref,1-ref,2-ref" in {label.text for label in scene.labels}
    assert "T" in {label.text for label in scene.labels}


def test_gold_queue_puts_unreviewed_records_first(
    unreviewed_gold_index: TaskIndex,
) -> None:
    gold_index = unreviewed_gold_index

    def load():
        return gold_index.queue(
            offset=0,
            limit=50,
        )

    page = load()
    order = {"unreviewed": 0, "rejected": 1, "stale": 2, "verified": 3}
    ranks = [order[entry.reason.value] for entry in page.entries]
    assert ranks == sorted(ranks)
    assert page.total == 21

    unreviewed = [entry for entry in page.entries if entry.reason.value == "unreviewed"]
    assert unreviewed
    assert page.entries[0].reason.value == "unreviewed"

    rejected = len(
        [entry for entry in page.entries if entry.reason.value == "rejected"]
    )
    target = unreviewed[0]
    assert (
        gold_index.gold_verdict(
            GoldVerdictRequest(
                task_id=target.task.task_id,
                verdict=GoldVerdict.REJECT,
                note="the wording is ambiguous",
            )
        ).task_id
        == target.task.task_id
    )

    page = load()
    reasons = [entry.reason.value for entry in page.entries]
    assert reasons.count("unreviewed") == len(unreviewed) - 1
    assert reasons.count("rejected") == rejected + 1
    assert reasons.index("rejected") == len(unreviewed) - 1


def test_gold_verdict_accepts_rejects_and_clears_rejection(
    gold_origin: str, gold_index: TaskIndex
) -> None:
    task_id = "box-vertex-position"

    status, detail = post_json(
        f"{gold_origin}/api/gold-verdict",
        {"task_id": task_id, "verdict": "accept", "note": None},
    )
    assert status == 201
    verification = detail["oracle"]["verification"]
    assert verification["status"] == "verified"
    assert verification["verified_by"] == "tester"
    assert verification["rejection"] is None
    row = gold_index.by_id[task_id]
    assert row.oracle is not None
    assert row.oracle.verification.status.value == "verified"
    assert gold_index.facets.review_enabled is True
    assert gold_index.facets.gold_progress is not None
    assert gold_index.facets.gold_progress.verified >= 12
    page = gold_index.page(
        offset=0,
        limit=50,
        order="file",
        seed="0",
        filters=TaskFilter(search=task_id),
    )
    assert page.tasks[0].verification_status == "verified"

    status, detail = post_json(
        f"{gold_origin}/api/gold-verdict",
        {
            "task_id": task_id,
            "verdict": "reject",
            "note": "the question restates the clue",
        },
    )
    assert status == 201
    verification = detail["oracle"]["verification"]
    assert verification["status"] == "proposed"
    assert verification["verified_by"] is None
    assert verification["rejection"]["reason"] == "the question restates the clue"
    assert verification["rejection"]["rejected_by"] == "tester"
    assert gold_index.facets.gold_progress is not None
    assert gold_index.facets.gold_progress.rejected >= 1

    status, _ = post_json(
        f"{gold_origin}/api/gold-verdict",
        {"task_id": task_id, "verdict": "reject", "note": None},
    )
    assert status == 400

    status, detail = post_json(
        f"{gold_origin}/api/gold-verdict",
        {"task_id": task_id, "verdict": "accept", "note": None},
    )
    assert status == 201
    assert detail["oracle"]["verification"]["rejection"] is None

    status, _ = post_json(
        f"{gold_origin}/api/gold-verdict",
        {"task_id": "missing-record", "verdict": "accept", "note": None},
    )
    assert status == 404


def test_review_store_supersedes_and_requires_a_defect_note(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions)

    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    row = load_release_rows(table)[0]
    first = store.append(row, ReviewVerdict.PASS, None, "d" * 64, 1)
    second = store.append(row, ReviewVerdict.PASS, None, "e" * 64, 1)
    assert first.reviewed_at
    assert store.latest(row.task_id) == second
    assert len(store.reviews()) == 2
    with pytest.raises(ValueError, match="defect needs a note"):
        store.append(row, ReviewVerdict.DEFECT, "  ", "f" * 64, 1)


def test_page_summary_carries_the_latest_release_verdict(tmp_path: Path) -> None:
    """A release card reads its verdict from the ledger, as a gold card reads its state."""

    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions)
    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    index = TaskIndex(
        load_release_rows(table), tmp_path / "cache", "release", review_store=store
    )

    def verdicts() -> dict[str, ReviewVerdict | None]:
        page = index.page(
            offset=0,
            limit=50,
            order="file",
            seed="0",
        )
        return {task.task_id: task.review_verdict for task in page.tasks}

    assert set(verdicts().values()) == {None}

    row = index.by_id["cadqatask:aaa"]
    store.append(
        row, ReviewVerdict.DEFECT, "the target edge is the wrong one", "d" * 64, 1
    )
    assert verdicts()["cadqatask:aaa"] is ReviewVerdict.DEFECT

    store.append(row, ReviewVerdict.PASS, None, "e" * 64, 1)
    assert verdicts()["cadqatask:aaa"] is ReviewVerdict.PASS
    assert verdicts()["cadqatask:bbb"] is None

    # A verdict against an older prompt key does not label the current card.
    store.append(
        row.model_copy(update={"prompt_sha256": "f" * 64}),
        ReviewVerdict.DEFECT,
        "the older prompt was wrong",
        "f" * 64,
        1,
    )
    assert verdicts()["cadqatask:aaa"] is ReviewVerdict.PASS


def test_api_records_a_review_and_reads_it_back(tmp_path: Path) -> None:
    pytest.importorskip("cadquery")
    table = tmp_path / "release.parquet"
    write_release(table)
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions)

    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    index = TaskIndex(
        load_release_rows(table), tmp_path / "cache", "release", review_store=store
    )
    dist = tmp_path / "dist"
    server = ThreadingHTTPServer(("127.0.0.1", 0), build_handler(index, dist, store))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        origin = f"http://127.0.0.1:{server.server_port}"
        facets = get_json(f"{origin}/api/facets")
        assert facets["review_enabled"] is True
        assert facets["review_reason"] is None

        status, review = post_json(
            f"{origin}/api/reviews",
            {"task_id": "cadqatask:aaa", "verdict": "pass"},
        )
        assert status == 201
        assert review["verdict"] == "pass"
        assert review["definition_sha256"] == f"{4:064x}"
        assert len(review["scene_sha256"]) == 64

        status, response = post_json(
            f"{origin}/api/reviews",
            {"task_id": "cadqatask:bbb", "verdict": "defect", "defect_note": " "},
        )
        assert status == 400
        assert "defect needs a note" in response["error"]

        latest = get_json(f"{origin}/api/reviews?task_id=cadqatask:aaa")
        assert latest["review"]["verdict"] == "pass"
        assert latest["review"]["scene_version"] == SCENE_VERSION

        page = get_json(f"{origin}/api/tasks?limit=50")
        verdicts = {task["task_id"]: task["review_verdict"] for task in page["tasks"]}
        assert verdicts["cadqatask:aaa"] == "pass"
        assert verdicts["cadqatask:bbb"] is None
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def test_scene_digest_is_canonical(index: TaskIndex) -> None:
    pytest.importorskip("cadquery")
    scene = index.scene("cadqatask:aaa")
    assert scene_digest(scene) == scene_digest(scene)
    assert len(scene_digest(scene)) == 64
