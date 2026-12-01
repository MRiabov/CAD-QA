"""Seed a run's task review ledger with rows carried from an earlier run.

A run directory starts with an empty dataset release task review ledger, so a
new run would discard a verdict whose task content did not change. The ledger's
key is content-addressed, so a earlier row is evidence for exactly the content
it reviewed. This tool copies those rows forward, keeps the later row per key,
and reports how many rows still match the current release.

Run it before opening the dataset browser, or while the browser is closed.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import argparse
import os
from pathlib import Path

import pyarrow as pa
import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field
from task_release import (
    REVIEW_LEDGER_SCHEMA,
    ReviewVerdict,
    TaskReview,
    load_definition_hashes,
    release_table_path,
)

DEFAULT_LEDGER = Path("05-validate-and-export-release") / "review-ledger.parquet"


class CarryReport(BaseModel):
    """What one carry wrote and how much of it is still evidence."""

    model_config = ConfigDict(extra="forbid")

    earlier_rows: int = Field(ge=0)
    target_rows_before: int = Field(ge=0)
    rows_written: int = Field(ge=0)
    collapsed_rows: int = Field(ge=0)
    matched_rows: int | None = Field(default=None, ge=0)
    inert_rows: int | None = Field(default=None, ge=0)
    defect_rows: int = Field(ge=0)


def review_key(review: TaskReview) -> tuple[str, str, str]:
    """The review gate's identity for one row."""

    return (review.task_id, review.definition_sha256, review.prompt_sha256)


def read_ledger(path: Path) -> list[TaskReview]:
    """Read one ledger in append order, or nothing when the file is absent."""

    if not path.exists():
        return []
    table = pq.read_table(path)
    if not table.schema.equals(REVIEW_LEDGER_SCHEMA):
        raise SystemExit(f"{path} does not have the task review ledger schema")
    return [TaskReview.model_validate(record) for record in table.to_pylist()]


def merge_rows(earlier: list[TaskReview], target: list[TaskReview]) -> list[TaskReview]:
    """Keep the later row per key, with the target winning a timestamp tie.

    Rows are then sorted by ``reviewed_at`` and key, so the same inputs write
    the same bytes on a rerun.
    """

    merged: dict[tuple[str, str, str], TaskReview] = {}
    for review in earlier:
        merged[review_key(review)] = review
    for review in target:
        existing = merged.get(review_key(review))
        if existing is None or review.reviewed_at >= existing.reviewed_at:
            merged[review_key(review)] = review
    return sorted(
        merged.values(),
        key=lambda review: (
            review.reviewed_at,
            review.task_id,
            review.definition_sha256,
            review.prompt_sha256,
        ),
    )


def write_ledger(path: Path, rows: list[TaskReview]) -> None:
    """Write one ledger atomically in the checked-in schema."""

    table = pa.Table.from_pylist(
        [review.model_dump(mode="json") for review in rows],
        schema=REVIEW_LEDGER_SCHEMA,
    )
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(path.name + ".tmp")
    pq.write_table(table, temporary)
    os.replace(temporary, path)


def release_path(run_dir: Path | None, explicit: Path | None) -> Path | None:
    """The release table used to count matching keys, when one exists."""

    if explicit is not None:
        return release_table_path(explicit)
    if run_dir is None:
        return None
    release_dir = run_dir / "05-validate-and-export-release"
    current = release_dir / "current" / "release.parquet"
    if current.is_file():
        return current
    candidates = sorted(release_dir.glob("*/release.parquet"))
    return candidates[-1] if candidates else None


def release_keys(release_path: Path, definitions: Path) -> set[tuple[str, str, str]]:
    """The keys a carried row must match to be evidence for this release.

    The release table carries the prompt hash; the definition hash comes from
    the run's ``03b`` definition parts, the same fallback the browser uses.
    """

    hashes = load_definition_hashes(definitions)
    table = pq.read_table(release_path, columns=["task_id", "prompt_sha256"])
    keys: set[tuple[str, str, str]] = set()
    for record in table.to_pylist():
        task_id = str(record["task_id"])
        definition = hashes.get(task_id)
        prompt = record["prompt_sha256"]
        if definition is None or prompt is None:
            continue
        keys.add((task_id, definition, str(prompt)))
    return keys


def carry(
    earlier_path: Path,
    target_path: Path,
    *,
    keys: set[tuple[str, str, str]] | None,
    dry_run: bool,
) -> CarryReport:
    """Merge one earlier ledger into the target ledger and report the result."""

    earlier = read_ledger(earlier_path)
    target_rows = read_ledger(target_path)
    rows = merge_rows(earlier, target_rows)
    matched = (
        sum(1 for review in rows if review_key(review) in keys)
        if keys is not None
        else None
    )
    report = CarryReport(
        earlier_rows=len(earlier),
        target_rows_before=len(target_rows),
        rows_written=len(rows),
        collapsed_rows=len(earlier) + len(target_rows) - len(rows),
        matched_rows=matched,
        inert_rows=None if matched is None else len(rows) - matched,
        defect_rows=sum(
            1
            for review in rows
            if review.verdict is ReviewVerdict.DEFECT
            and (keys is None or review_key(review) in keys)
        ),
    )
    if not dry_run:
        write_ledger(target_path, rows)
    return report


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--from",
        dest="earlier",
        type=Path,
        required=True,
        help="earlier run's task review ledger to copy rows from",
    )
    parser.add_argument(
        "--run-dir",
        type=Path,
        help="target run directory; its ledger is the default output",
    )
    parser.add_argument(
        "--to",
        type=Path,
        help="target ledger path; overrides the --run-dir default",
    )
    parser.add_argument(
        "--release",
        type=Path,
        help="release table used to count matching keys",
    )
    parser.add_argument(
        "--definitions",
        type=Path,
        help="03b task-definition parts; defaults to the run's 03b directory",
    )
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="print the report and write nothing",
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    target = args.to
    if target is None:
        if args.run_dir is None:
            raise SystemExit("pass --run-dir or --to")
        target = args.run_dir / DEFAULT_LEDGER
    if not args.earlier.exists():
        raise SystemExit(f"earlier ledger does not exist: {args.earlier}")
    release = release_path(args.run_dir, args.release)
    definitions = args.definitions
    if definitions is None and args.run_dir is not None:
        candidate = args.run_dir / "03b-construct-task-definitions"
        if candidate.is_dir():
            definitions = candidate
    if release is not None and definitions is None:
        print(
            "Matching: unknown; pass --definitions to count the rows the review gate reads"
        )
        release = None
    keys = release_keys(release, definitions) if release is not None else None

    report = carry(
        args.earlier,
        target,
        keys=keys,
        dry_run=args.dry_run,
    )
    print(f"Earlier ledger: {args.earlier}")
    print(f"Target ledger: {target} ({'dry run' if args.dry_run else 'written'})")
    print(f"Release table: {release if release is not None else 'not found'}")
    print(
        f"Rows: {report.earlier_rows} earlier, {report.target_rows_before} target, "
        f"{report.rows_written} written, {report.collapsed_rows} rows collapsed"
    )
    if report.matched_rows is None:
        print(
            "Matching: unknown; pass --release to count the rows the review gate reads"
        )
    else:
        print(
            f"Matching: {report.matched_rows} rows match a release key, "
            f"{report.inert_rows} are inert"
        )
    print(f"Defects among matching rows: {report.defect_rows}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
