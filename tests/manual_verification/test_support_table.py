"""Tests for the support-table projection the dataset browser serves."""

from __future__ import annotations

import sys
from pathlib import Path

import pyarrow as pa
import pyarrow.parquet as pq

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import get_json, serve, write_release, write_support_table
from dataset_browser import TaskIndex
from task_release import load_release_rows
from task_support import (
    SupportGapKind,
    SupportRow,
    SupportTable,
    build_support_view,
    gap_kind,
    load_support_table,
)


def test_load_support_table_keeps_unsupported_rows(tmp_path: Path) -> None:
    path = tmp_path / "support.parquet"
    write_support_table(
        path,
        [
            ("clue_type", "property", 1, True),
            ("clue_type", "comparison", 1, False),
        ],
    )

    table = load_support_table(path)

    assert table.supports("clue_type", "property", 1) is True
    assert table.supports("clue_type", "comparison", 1) is False
    assert table.rows[1].reason_code == "no_valid_construction"
    assert table.rows[1].implementation_scope == "P0"


def test_support_view_counts_cells_and_reasons(tmp_path: Path) -> None:
    path = tmp_path / "support.parquet"
    write_support_table(
        path,
        [
            ("clue_type", "property", 1, True),
            ("clue_type", "property", 2, True),
            ("clue_type", "comparison", 1, False),
            ("clue_type", "comparison", 2, False),
        ],
    )

    view = build_support_view(load_support_table(path))

    assert view.available is True
    assert view.steps == [1, 2]
    assert view.supported_count == 2
    assert view.unsupported_count == 2
    assert view.open_count == 2
    assert view.structural_count == 0
    assert [dimension.dimension for dimension in view.dimensions] == ["clue_type"]
    assert [value.value for value in view.dimensions[0].values] == [
        "comparison",
        "property",
    ]
    assert [cell.supported for cell in view.dimensions[0].values[1].cells] == [
        True,
        True,
    ]
    assert view.reasons[0].reason_code == "no_valid_construction"
    assert view.reasons[0].count == 2


def test_support_view_fills_a_missing_step_as_not_listed() -> None:
    table = SupportTable(
        supported={("answer_meaning", "area", 1), ("answer_meaning", "area", 2)},
        rows=[
            SupportRow(
                dimension="answer_meaning",
                value="area",
                step=1,
                supported=True,
                implementation_scope="P0",
            ),
            SupportRow(
                dimension="answer_meaning",
                value="area",
                step=2,
                supported=True,
                implementation_scope="P0",
            ),
            SupportRow(
                dimension="answer_meaning",
                value="length",
                step=2,
                supported=True,
                implementation_scope="P0",
            ),
        ],
        path="support.parquet",
    )

    view = build_support_view(table)
    length = next(
        value for value in view.dimensions[0].values if value.value == "length"
    )

    assert view.steps == [1, 2]
    assert length.cells[0].listed is False
    assert length.cells[0].supported is False
    assert length.cells[1].listed is True
    assert view.open_count == 1
    assert view.reasons[0].reason_code is None


def test_structural_reasons_are_not_open_gaps() -> None:
    assert gap_kind("target_not_identifiable") is SupportGapKind.STRUCTURAL
    assert gap_kind("task_reasoning_step_count_too_low") is SupportGapKind.STRUCTURAL
    assert gap_kind("task_reasoning_step_count_too_high") is SupportGapKind.STRUCTURAL
    assert gap_kind("no_valid_construction") is SupportGapKind.OPEN
    assert gap_kind("unknown_budget") is SupportGapKind.OPEN
    assert gap_kind(None) is SupportGapKind.OPEN


def test_unavailable_support_view_names_the_reason() -> None:
    view = build_support_view(None, "gold records have no support table")

    assert view.available is False
    assert view.reason == "gold records have no support table"
    assert view.supported_count == 0
    assert view.unsupported_count == 0


def test_api_serves_the_support_table(tmp_path: Path) -> None:
    release = tmp_path / "release.parquet"
    write_release(release)
    support_path = tmp_path / "support.parquet"
    write_support_table(
        support_path,
        [
            ("clue_type", "property", 1, True),
            ("clue_type", "property", 2, False),
        ],
    )
    index = TaskIndex(
        load_release_rows(release),
        tmp_path / "cache",
        "release",
        support=load_support_table(support_path),
    )

    with serve(index) as origin:
        view = get_json(f"{origin}/api/support-table")

    assert view["available"] is True
    assert view["supported_count"] == 1
    assert view["unsupported_count"] == 1


def test_api_serves_an_unavailable_support_table(tmp_path: Path) -> None:
    release = tmp_path / "release.parquet"
    write_release(release)
    index = TaskIndex(
        load_release_rows(release),
        tmp_path / "cache",
        "release",
        support_reason="the input is not inside a run; pass --support-table",
    )

    with serve(index) as origin:
        view = get_json(f"{origin}/api/support-table")

    assert view["available"] is False
    assert "pass --support-table" in view["reason"]


def test_a_minimal_support_table_still_loads(tmp_path: Path) -> None:
    path = tmp_path / "support.parquet"
    pq.write_table(
        pa.table(
            {
                "dimension": ["clue_type"],
                "dimension_value": ["property"],
                "task_reasoning_step_count": pa.array([1], type=pa.int16()),
                "supported": [True],
            }
        ),
        path,
    )

    table = load_support_table(path)

    assert table.supports("clue_type", "property", 1) is True
    assert table.rows[0].implementation_scope == "unknown"
    assert table.rows[0].reason_code is None
