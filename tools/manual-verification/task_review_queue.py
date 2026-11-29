"""The review queue over a release table or the checked-in gold records.

A release table has the sampling matrix owned by the ``05`` review gate: the
cross product of clue type, answer meaning, answer format, and task reasoning
step count, restricted to the cells the support table supports and the release
contains. Gold records have no support table and no coverage matrix, so their
queue orders by verdict: a record with no verdict first, then a rejected record
that needs rework, then a stale record that needs a re-check, then a verified
record. The browser only orders the rows the rule selects.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import hashlib
from collections.abc import Iterable
from enum import StrEnum
from pathlib import Path

import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field
from task_oracle_schema import TaskOracle, VerificationStatus
from task_release import ReviewStore, ReviewVerdict, TaskRow, TaskSummary, summary

SUPPORT_COLUMNS = {
    "dimension",
    "dimension_value",
    "task_reasoning_step_count",
    "supported",
}
SUPPORT_DIMENSIONS = {"clue_type", "answer_meaning", "answer_format"}
TIER_TARGET = 30
NO_CLUE = "none"


class SupportTable(BaseModel):
    """The supported values of the dimensions the review matrix reads."""

    model_config = ConfigDict(extra="forbid")

    supported: set[tuple[str, str, int]] = Field(default_factory=set)
    path: str = Field(min_length=1)

    def supports(self, dimension: str, value: str, step_count: int) -> bool:
        """Whether the table marks one dimension value supported at a step count."""

        return (dimension, value, step_count) in self.supported


def load_support_table(path: Path) -> SupportTable:
    """Read the produced support table, or fail with the missing columns named."""

    if not path.is_file():
        raise SystemExit(f"support table does not exist: {path}")
    table = pq.read_table(path)
    missing = SUPPORT_COLUMNS - set(table.schema.names)
    if missing:
        raise SystemExit(
            f"{path} is not a task reasoning step support table; missing "
            + ", ".join(sorted(missing))
        )
    supported: set[tuple[str, str, int]] = set()
    for record in table.to_pylist():
        if not record["supported"]:
            continue
        dimension = record["dimension"]
        if dimension not in SUPPORT_DIMENSIONS:
            continue
        supported.add(
            (
                str(dimension),
                str(record["dimension_value"]),
                int(record["task_reasoning_step_count"]),
            )
        )
    return SupportTable(supported=supported, path=str(path))


class ReviewCell(BaseModel):
    """One sampling cell: clue type, answer meaning, answer format, and step."""

    model_config = ConfigDict(extra="forbid", frozen=True)

    clue_type: str = Field(min_length=1)
    answer_meaning: str = Field(min_length=1)
    answer_format: str = Field(min_length=1)
    task_reasoning_step_count: int = Field(ge=1, le=10)

    def key(self) -> tuple[str, str, str, int]:
        return (
            self.clue_type,
            self.answer_meaning,
            self.answer_format,
            self.task_reasoning_step_count,
        )


class ReviewQueueReason(StrEnum):
    """Why a task sits where it does in the queue."""

    COVERAGE_GAP = "coverage_gap"
    TIER_TARGET = "tier_target"
    STEP_ORDER = "step_order"
    STABLE_ORDER = "stable_order"
    UNREVIEWED = "unreviewed"
    REJECTED = "rejected"
    STALE = "stale"
    VERIFIED = "verified"


class ReviewQueueEntry(BaseModel):
    """One queued task, its primary cell, and its current verdict."""

    model_config = ConfigDict(extra="forbid")

    task: TaskSummary
    cell: ReviewCell
    tier: int = Field(ge=1, le=10)
    verdict: ReviewVerdict
    reviewed_at: str | None = Field(default=None)
    coverage_gap: bool
    reason: ReviewQueueReason


class ReviewQueuePage(BaseModel):
    """One page of the review queue."""

    model_config = ConfigDict(extra="forbid")

    total: int = Field(ge=0)
    offset: int = Field(ge=0)
    limit: int = Field(ge=1)
    entries: list[ReviewQueueEntry] = Field(default_factory=list)


class ReviewQueue:
    """The ordered sample over one release table."""

    def __init__(
        self,
        rows: Iterable[TaskRow],
        review_store: ReviewStore,
        support: SupportTable,
        seed: str,
    ) -> None:
        self.rows = list(rows)
        self.review_store = review_store
        self.support = support
        self.seed = seed

    def _required_cells(self, row: TaskRow) -> list[ReviewCell]:
        if not self.support.supports(
            "answer_meaning", row.answer_meaning, row.task_reasoning_step_count
        ):
            return []
        if not self.support.supports(
            "answer_format", row.answer_format, row.task_reasoning_step_count
        ):
            return []
        clue_types = sorted(set(row.clue_types)) or [NO_CLUE]
        cells: list[ReviewCell] = []
        for clue_type in clue_types:
            if clue_type != NO_CLUE and not self.support.supports(
                "clue_type", clue_type, row.task_reasoning_step_count
            ):
                continue
            cells.append(
                ReviewCell(
                    clue_type=clue_type,
                    answer_meaning=row.answer_meaning,
                    answer_format=row.answer_format,
                    task_reasoning_step_count=row.task_reasoning_step_count,
                )
            )
        return cells

    def _stable_hash(self, task_id: str) -> str:
        material = f"{self.seed}\0{task_id}".encode()
        return hashlib.sha256(material).hexdigest()

    def page(
        self, rows: Iterable[TaskRow], *, offset: int, limit: int
    ) -> ReviewQueuePage:
        """Order the filtered rows by coverage gap and slice one page."""

        latest: dict[tuple[str, str, str], tuple[ReviewVerdict, str]] = {}
        for review in self.review_store.reviews():
            latest[(review.task_id, review.definition_sha256, review.prompt_sha256)] = (
                review.verdict,
                review.reviewed_at,
            )

        def current(row: TaskRow) -> tuple[ReviewVerdict, str] | None:
            definition_sha256 = (
                row.definition_sha256
                or self.review_store.definition_hashes.get(row.task_id)
            )
            if definition_sha256 is None or row.prompt_sha256 is None:
                return None
            return latest.get((row.task_id, definition_sha256, row.prompt_sha256))

        cells_by_task: dict[str, list[ReviewCell]] = {}
        cell_passes: dict[tuple[str, str, str, int], set[str]] = {}
        tier_tasks: dict[int, set[str]] = {}
        tier_passes: dict[int, set[str]] = {}
        for row in self.rows:
            verdict = current(row)
            passed = verdict is not None and verdict[0] is ReviewVerdict.PASS
            if passed:
                tier_passes.setdefault(row.task_reasoning_step_count, set()).add(
                    row.task_id
                )
            tier_tasks.setdefault(row.task_reasoning_step_count, set()).add(row.task_id)
            cells = self._required_cells(row)
            if not cells:
                continue
            cells_by_task[row.task_id] = cells
            for cell in cells:
                key = cell.key()
                if passed:
                    cell_passes.setdefault(key, set()).add(row.task_id)

        covered = {key for key, passed in cell_passes.items() if passed}
        tier_target = {
            tier: min(TIER_TARGET, len(tasks)) for tier, tasks in tier_tasks.items()
        }

        ordered: list[tuple[tuple[int, int, int, int, str], ReviewQueueEntry]] = []
        for row in rows:
            cells = cells_by_task.get(row.task_id)
            if not cells:
                continue
            uncovered = [cell for cell in cells if cell.key() not in covered]
            has_gap = bool(uncovered)
            step = row.task_reasoning_step_count
            target = tier_target.get(step, 0)
            tier_pass_count = len(tier_passes.get(step, set()))
            under_target = 6 <= step <= 10 and tier_pass_count < target
            remaining = max(0, target - tier_pass_count)
            if has_gap:
                reason = ReviewQueueReason.COVERAGE_GAP
            elif under_target:
                reason = ReviewQueueReason.TIER_TARGET
            elif step > 1:
                reason = ReviewQueueReason.STEP_ORDER
            else:
                reason = ReviewQueueReason.STABLE_ORDER
            verdict, reviewed_at = current(row) or (ReviewVerdict.PENDING, None)
            entry = ReviewQueueEntry(
                task=summary(row),
                cell=(uncovered[0] if uncovered else cells[0]),
                tier=step,
                verdict=verdict,
                reviewed_at=reviewed_at,
                coverage_gap=has_gap,
                reason=reason,
            )
            ordered.append(
                (
                    (
                        0 if has_gap else 1,
                        0 if under_target else 1,
                        -remaining,
                        -step,
                        self._stable_hash(row.task_id),
                    ),
                    entry,
                )
            )

        ordered.sort(key=lambda item: item[0])
        window = ordered[offset : offset + limit]
        return ReviewQueuePage(
            total=len(ordered),
            offset=offset,
            limit=limit,
            entries=[entry for _, entry in window],
        )

class GoldReviewQueue:
    """The review queue over the checked-in gold records.

    A gold record has no support table, so the queue has no coverage matrix to
    order by. It orders by verdict instead: a record with no verdict first,
    then a rejected record that needs rework, then a stale record that needs a
    re-check, then a verified record. Within one state the higher task reasoning
    step count comes first and the slug breaks the tie, so the order is stable.
    """

    def __init__(self, rows: Iterable[TaskRow]) -> None:
        self.rows = list(rows)

    def page(
        self, rows: Iterable[TaskRow], *, offset: int, limit: int
    ) -> ReviewQueuePage:
        """Order the filtered gold rows by verdict state and slice one page."""

        ordered: list[tuple[tuple[int, int, str], ReviewQueueEntry]] = []
        for row in rows:
            oracle = row.oracle
            if oracle is None:
                continue
            rank, reason, verdict, reviewed_at = gold_queue_state(oracle)
            coverage = oracle.covers
            clue_type = (
                coverage.clue_types[0].value if coverage.clue_types else NO_CLUE
            )
            entry = ReviewQueueEntry(
                task=summary(row),
                cell=ReviewCell(
                    clue_type=clue_type,
                    answer_meaning=row.answer_meaning,
                    answer_format=row.answer_format,
                    task_reasoning_step_count=row.task_reasoning_step_count,
                ),
                tier=row.task_reasoning_step_count,
                verdict=verdict,
                reviewed_at=reviewed_at,
                coverage_gap=False,
                reason=reason,
            )
            ordered.append(
                ((rank, -row.task_reasoning_step_count, row.task_id), entry)
            )
        ordered.sort(key=lambda item: item[0])
        window = ordered[offset : offset + limit]
        return ReviewQueuePage(
            total=len(ordered),
            offset=offset,
            limit=limit,
            entries=[entry for _, entry in window],
        )


def gold_queue_state(
    oracle: TaskOracle,
) -> tuple[int, ReviewQueueReason, ReviewVerdict, str | None]:
    """Rank one gold record for the queue and name its verdict state.

    The rank is the queue priority: 0 unreviewed, 1 rejected, 2 stale, 3
    verified. A rejection outranks a stale record because it is a correction
    the reviewer already asked for; a verified record sorts last because it is
    done.
    """

    verification = oracle.verification
    if verification.rejection is not None:
        return (
            1,
            ReviewQueueReason.REJECTED,
            ReviewVerdict.DEFECT,
            verification.rejection.rejected_at,
        )
    match verification.status:
        case VerificationStatus.PROPOSED:
            return (
                0,
                ReviewQueueReason.UNREVIEWED,
                ReviewVerdict.PENDING,
                None,
            )
        case VerificationStatus.STALE:
            return (
                2,
                ReviewQueueReason.STALE,
                ReviewVerdict.PENDING,
                verification.verified_at,
            )
        case VerificationStatus.VERIFIED:
            return (
                3,
                ReviewQueueReason.VERIFIED,
                ReviewVerdict.PASS,
                verification.verified_at,
            )
