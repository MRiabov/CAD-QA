"""Tests for the review coverage and queue over predicates and answer types."""

from __future__ import annotations

import sys
from pathlib import Path

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import (
    QUEUE_TASKS,
    build_queue,
    get_json,
    serve,
    write_definitions,
    write_release,
)
from dataset_browser import TaskIndex
from task_bindings import load_task_definitions
from task_filters import TaskFilter
from task_release import (
    ReviewStore,
    ReviewVerdict,
    TaskRow,
    load_definition_hashes,
    load_release_rows,
)
from task_review_queue import ReviewQueue


def predicate_release(
    tmp_path: Path,
) -> tuple[ReviewQueue, ReviewStore, list[TaskRow]]:
    """A five-task release with distinct predicates and answer values."""

    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=QUEUE_TASKS,
        clue_types=[
            ["property"],
            ["property", "comparison"],
            ["relation"],
            [],
            ["property"],
        ],
        clue_operations=[
            ["centroid"],
            ["centroid", "length"],
            ["has_edge"],
            [],
            ["area"],
        ],
        clue_reduction_form_profile=[
            [{"clue_type": "property", "clue_reduction_form": "filtered"}],
            [
                {"clue_type": "property", "clue_reduction_form": "filtered"},
                {
                    "clue_type": "comparison",
                    "clue_reduction_form": "named_reference_set",
                },
            ],
            [{"clue_type": "relation", "clue_reduction_form": "filtered"}],
            [],
            [{"clue_type": "property", "clue_reduction_form": None}],
        ],
        steps=[1, 1, 2, 7, 7],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions, tasks=QUEUE_TASKS)
    rows = load_release_rows(table)
    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    return ReviewQueue(rows, store, "seed"), store, rows


def test_coverage_aggregates_predicates_and_answer_types(tmp_path: Path) -> None:
    queue, store, rows = predicate_release(tmp_path)
    by_id = {row.task_id: row for row in rows}

    coverage = queue.coverage()

    assert coverage.predicate_total == 5
    assert coverage.predicate_covered == 0
    assert coverage.answer_meaning_total == 2
    assert coverage.answer_meaning_covered == 0
    assert coverage.answer_format_total == 1
    assert coverage.answer_format_covered == 0
    assert coverage.blocked is True
    assert {
        (
            item.predicate.clue_type,
            item.predicate.clue_operation,
            item.predicate.clue_reduction_form,
        )
        for item in coverage.predicates
    } == {
        ("property", "centroid", "filtered"),
        ("comparison", "length", "named_reference_set"),
        ("relation", "has_edge", "filtered"),
        ("none", "none", None),
        ("property", "area", None),
    }

    store.append(by_id["cadqatask:a"], ReviewVerdict.PASS, None, "a" * 64, 1)
    coverage = queue.coverage()
    assert coverage.predicate_covered == 1
    assert coverage.answer_meaning_covered == 1
    assert coverage.answer_format_covered == 1
    assert coverage.predicates[0].covered is False
    assert coverage.blocked is True

    store.append(
        by_id["cadqatask:b"],
        ReviewVerdict.DEFECT,
        "the comparison reference is wrong",
        "b" * 64,
        1,
    )
    coverage = queue.coverage()
    comparison = next(
        item
        for item in coverage.predicates
        if item.predicate.clue_operation == "length"
    )
    assert comparison.defect_count == 1
    assert comparison.covered is False
    assert coverage.defects[0].task.task_id == "cadqatask:b"
    assert [predicate.clue_type for predicate in coverage.defects[0].predicates] == [
        "property",
        "comparison",
    ]

    for task_id in ("cadqatask:b", "cadqatask:c", "cadqatask:d", "cadqatask:e"):
        store.append(by_id[task_id], ReviewVerdict.PASS, None, "c" * 64, 1)
    coverage = queue.coverage()
    # The pass on b supersedes the defect, and the four remaining tasks cover
    # every predicate and answer value.
    assert coverage.predicate_covered == coverage.predicate_total
    assert coverage.answer_meaning_covered == coverage.answer_meaning_total
    assert coverage.answer_format_covered == coverage.answer_format_total
    assert coverage.blocked is False


def test_coverage_does_not_count_per_step(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=QUEUE_TASKS[:2],
        clue_types=[["property"], ["property"]],
        clue_operations=[["area"], ["area"]],
        clue_reduction_form_profile=[
            [{"clue_type": "property", "clue_reduction_form": None}],
            [{"clue_type": "property", "clue_reduction_form": None}],
        ],
        steps=[5, 7],
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions, tasks=QUEUE_TASKS[:2])
    rows = load_release_rows(table)
    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    queue = ReviewQueue(rows, store, "seed")

    store.append(rows[0], ReviewVerdict.PASS, None, "a" * 64, 1)
    coverage = queue.coverage()
    # One pass covers the single predicate and both answer values; no step tier
    # remains below a target.
    assert coverage.predicate_covered == 1
    assert coverage.answer_meaning_covered == 1
    assert coverage.answer_format_covered == 1
    assert coverage.blocked is False


def test_coverage_falls_back_to_the_release_clue_types(tmp_path: Path) -> None:
    queue, _store, _rows = build_queue(tmp_path)

    coverage = queue.coverage()

    assert {
        (item.predicate.clue_type, item.predicate.clue_operation)
        for item in coverage.predicates
    } == {("property", "unknown"), ("relation", "unknown")}
    assert coverage.predicate_total == 2
    assert coverage.predicate_covered == 0


def test_filters_match_a_review_predicate(tmp_path: Path) -> None:
    _queue, _store, _rows = predicate_release(tmp_path)
    table = tmp_path / "release.parquet"
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")

    def ids(filters: TaskFilter) -> set[str]:
        return {row.task_id for row in index.filtered(filters)}

    assert ids(TaskFilter(clue_predicates=["property:centroid:filtered"])) == {
        "cadqatask:a",
        "cadqatask:b",
    }
    assert ids(TaskFilter(clue_predicates=["property:area:"])) == {"cadqatask:e"}
    assert ids(TaskFilter(clue_predicates=["none:none:"])) == {"cadqatask:d"}
    assert ids(TaskFilter(clue_predicates=["property:area:filtered"])) == set()


def test_coverage_api_serves_predicates_and_answers_without_a_support_table(
    tmp_path: Path,
) -> None:
    queue, store, rows = predicate_release(tmp_path)
    index = TaskIndex(
        rows,
        tmp_path / "cache",
        "release",
        review_store=store,
        definitions=load_task_definitions(tmp_path / "definitions.parquet"),
        review_queue=queue,
    )
    with serve(index, review_store=store) as origin:
        coverage = get_json(f"{origin}/api/review-coverage")
        assert coverage["available"] is True
        assert coverage["predicate_total"] == 5
        assert coverage["answer_meaning_total"] == 2
        assert coverage["blocked"] is True

        page = get_json(
            f"{origin}/api/review-queue?limit=50&clue_predicate=relation:has_edge:filtered"
        )
        assert {item["task"]["task_id"] for item in page["entries"]} == {"cadqatask:c"}
