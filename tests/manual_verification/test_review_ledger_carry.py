"""Tests for carrying task review ledger rows into a new run."""

from __future__ import annotations

import sys
from pathlib import Path

import pyarrow as pa
import pyarrow.parquet as pq
import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import write_definitions, write_release
from carry_review_ledger import carry, main, merge_rows
from task_release import (
    REVIEW_LEDGER_SCHEMA,
    ReviewVerdict,
    TaskReview,
    load_definition_hashes,
    load_release_rows,
)


def review(
    task_id: str,
    verdict: ReviewVerdict,
    reviewed_at: str,
    *,
    definition: str = "a" * 64,
    prompt: str = "a" * 64,
    note: str | None = None,
) -> TaskReview:
    return TaskReview(
        task_id=task_id,
        definition_sha256=definition,
        prompt_sha256=prompt,
        verdict=verdict,
        reviewer="owner",
        reviewed_at=reviewed_at,
        defect_note=note,
        scene_sha256="c" * 64,
        scene_version=1,
    )


def write_ledger(path: Path, rows: list[TaskReview]) -> None:
    pq.write_table(
        pa.Table.from_pylist(
            [row.model_dump(mode="json") for row in rows],
            schema=REVIEW_LEDGER_SCHEMA,
        ),
        path,
    )


def test_merge_keeps_the_later_row_and_the_target_on_a_tie() -> None:
    earlier = [
        review("cadqatask:a", ReviewVerdict.PASS, "2026-11-30T10:00:00Z"),
        review("cadqatask:b", ReviewVerdict.PASS, "2026-11-30T10:00:00Z"),
        review("cadqatask:c", ReviewVerdict.PASS, "2026-11-30T10:00:00Z"),
    ]
    target = [
        review(
            "cadqatask:a",
            ReviewVerdict.DEFECT,
            "2026-11-30T11:00:00Z",
            note="newer verdict",
        ),
        review("cadqatask:c", ReviewVerdict.PENDING, "2026-11-30T10:00:00Z"),
    ]

    merged = merge_rows(earlier, target)

    assert [(row.task_id, row.verdict) for row in merged] == [
        ("cadqatask:b", ReviewVerdict.PASS),
        ("cadqatask:c", ReviewVerdict.PENDING),
        ("cadqatask:a", ReviewVerdict.DEFECT),
    ]


def test_carry_reports_matching_inert_and_defect_rows(tmp_path: Path) -> None:
    earlier_ledger = tmp_path / "old-ledger.parquet"
    target_path = tmp_path / "review-ledger.parquet"
    write_ledger(
        earlier_ledger,
        [
            review("cadqatask:a", ReviewVerdict.PASS, "2026-11-30T10:00:00Z"),
            review(
                "cadqatask:a",
                ReviewVerdict.DEFECT,
                "2026-11-30T11:00:00Z",
                note="the clue names two faces",
            ),
            review(
                "cadqatask:b",
                ReviewVerdict.PASS,
                "2026-11-30T10:00:00Z",
                definition="b" * 64,
                prompt="b" * 64,
            ),
        ],
    )
    keys: set[tuple[str, str, str]] = {("cadqatask:a", "a" * 64, "a" * 64)}

    report = carry(earlier_ledger, target_path, keys=keys, dry_run=False)

    assert report.earlier_rows == 3
    assert report.target_rows_before == 0
    assert report.rows_written == 2
    assert report.collapsed_rows == 1
    assert report.matched_rows == 1
    assert report.inert_rows == 1
    assert report.defect_rows == 1

    first = target_path.read_bytes()
    assert pq.read_table(target_path).num_rows == 2

    again = carry(earlier_ledger, target_path, keys=keys, dry_run=False)
    assert again.rows_written == 2
    assert again.collapsed_rows == 3
    assert target_path.read_bytes() == first


def test_carry_does_not_write_in_a_dry_run(tmp_path: Path) -> None:
    earlier_ledger = tmp_path / "old-ledger.parquet"
    target_path = tmp_path / "review-ledger.parquet"
    write_ledger(
        earlier_ledger,
        [review("cadqatask:a", ReviewVerdict.PASS, "2026-11-30T10:00:00Z")],
    )

    report = carry(earlier_ledger, target_path, keys=None, dry_run=True)

    assert report.rows_written == 1
    assert report.matched_rows is None
    assert not target_path.exists()


def test_cli_writes_the_run_ledger_and_prints_the_report(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    earlier_ledger = tmp_path / "old-ledger.parquet"
    release_path = tmp_path / "release.parquet"
    definitions = tmp_path / "definitions.parquet"
    run_dir = tmp_path / "run0001"
    write_release(release_path)
    write_definitions(definitions)
    first = load_release_rows(release_path)[0]
    assert first.prompt_sha256 is not None
    hashes = load_definition_hashes(definitions)
    write_ledger(
        earlier_ledger,
        [
            review(
                first.task_id,
                ReviewVerdict.PASS,
                "2026-11-30T10:00:00Z",
                definition=hashes[first.task_id],
                prompt=first.prompt_sha256,
            )
        ],
    )

    code = main(
        [
            "--from",
            str(earlier_ledger),
            "--run-dir",
            str(run_dir),
            "--release",
            str(release_path),
            "--definitions",
            str(definitions),
        ]
    )

    assert code == 0
    target = run_dir / "05-validate-and-export-release" / "review-ledger.parquet"
    assert pq.read_table(target).num_rows == 1
    output = capsys.readouterr().out
    assert "1 rows match a release key" in output
    assert "Defects among matching rows: 0" in output
