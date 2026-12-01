"""Tests for the review-coverage aggregation over the queue's cells."""

from __future__ import annotations

import sys
from pathlib import Path

import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import build_queue, get_json, serve, write_release
from dataset_browser import TaskIndex
from task_bindings import load_task_definitions
from task_release import ReviewVerdict, load_release_rows


def test_coverage_counts_required_cells_and_marks_them_covered(
    tmp_path: Path,
) -> None:
    queue, store, rows = build_queue(tmp_path)
    by_id = {row.task_id: row for row in rows}

    coverage = queue.coverage()
    # The relation clue is unsupported at step 2, so task c contributes no
    # cell; the release requires the step-1 and step-7 property cells.
    assert coverage.cell_total == 2
    assert coverage.cell_covered == 0
    assert coverage.blocked is True
    assert {item.cell.task_reasoning_step_count for item in coverage.cells} == {1, 7}

    step_one = next(
        item for item in coverage.cells if item.cell.task_reasoning_step_count == 1
    )
    assert step_one.task_count == 2
    assert step_one.covered is False

    store.append(by_id["cadqatask:a"], ReviewVerdict.PASS, None, "a" * 64, 1)
    coverage = queue.coverage()
    step_one = next(
        item for item in coverage.cells if item.cell.task_reasoning_step_count == 1
    )
    assert step_one.pass_count == 1
    assert step_one.covered is True
    assert coverage.cell_covered == 1
    assert coverage.blocked is True

    store.append(by_id["cadqatask:d"], ReviewVerdict.PASS, None, "b" * 64, 1)
    coverage = queue.coverage()
    assert coverage.cell_covered == 2
    # Every cell is covered, but the step-7 tier still needs both of its tasks.
    assert coverage.blocked is True

    store.append(by_id["cadqatask:e"], ReviewVerdict.PASS, None, "c" * 64, 1)
    coverage = queue.coverage()
    assert coverage.blocked is False


def test_coverage_lists_a_defect_once_and_keeps_a_covered_cell(
    tmp_path: Path,
) -> None:
    queue, store, rows = build_queue(tmp_path)
    by_id = {row.task_id: row for row in rows}

    store.append(by_id["cadqatask:a"], ReviewVerdict.PASS, None, "a" * 64, 1)
    store.append(
        by_id["cadqatask:b"],
        ReviewVerdict.DEFECT,
        "the edge label names the wrong face",
        "b" * 64,
        1,
    )
    # A defect on a task outside the matrix still blocks the export, because
    # the review gate scans every release row.
    store.append(
        by_id["cadqatask:c"],
        ReviewVerdict.DEFECT,
        "the relation clue is ambiguous",
        "c" * 64,
        1,
    )

    coverage = queue.coverage()
    step_one = next(
        item for item in coverage.cells if item.cell.task_reasoning_step_count == 1
    )
    assert step_one.covered is True
    assert step_one.defect_count == 1
    assert coverage.blocked is True
    assert [item.task.task_id for item in coverage.defects] == [
        "cadqatask:b",
        "cadqatask:c",
    ]
    defect = coverage.defects[0]
    assert defect.note == "the edge label names the wrong face"
    assert [cell.clue_type for cell in defect.cells] == ["property"]
    assert coverage.defects[1].cells == []


def test_coverage_reports_tier_progress_by_task(tmp_path: Path) -> None:
    queue, store, rows = build_queue(tmp_path)
    by_id = {row.task_id: row for row in rows}

    coverage = queue.coverage()
    assert [
        (tier.step, tier.task_count, tier.pass_count, tier.target)
        for tier in coverage.tiers
    ] == [(7, 2, 0, 2)]
    assert coverage.blocked is True

    store.append(by_id["cadqatask:d"], ReviewVerdict.PASS, None, "a" * 64, 1)
    coverage = queue.coverage()
    assert coverage.tiers[0].pass_count == 1
    assert coverage.blocked is True

    store.append(by_id["cadqatask:e"], ReviewVerdict.PASS, None, "b" * 64, 1)
    coverage = queue.coverage()
    assert coverage.tiers[0].pass_count == 2
    assert coverage.blocked is True

    store.append(by_id["cadqatask:a"], ReviewVerdict.PASS, None, "c" * 64, 1)
    coverage = queue.coverage()
    assert coverage.blocked is False


def test_api_serves_the_coverage_and_filters_the_queue_to_a_cell(
    tmp_path: Path,
) -> None:
    pytest.importorskip("cadquery")
    queue, store, _rows = build_queue(tmp_path)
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
    with serve(index, review_store=store) as origin:
        coverage = get_json(f"{origin}/api/review-coverage")
        assert coverage["available"] is True
        assert coverage["cell_total"] == 2
        assert coverage["cell_covered"] == 0
        assert coverage["blocked"] is True

        page = get_json(
            f"{origin}/api/review-queue?limit=50&step=1&clue_type=property"
            "&answer_meaning=length&answer_format=number"
        )
        assert page["total"] == 2
        assert {item["task"]["task_id"] for item in page["entries"]} == {
            "cadqatask:a",
            "cadqatask:b",
        }


def test_coverage_is_unavailable_without_a_support_table(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(table)
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")
    coverage = index.coverage()
    assert coverage.available is False
    assert coverage.reason is not None
    assert coverage.cell_total == 0
