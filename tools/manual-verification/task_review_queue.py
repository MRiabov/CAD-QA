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

from pydantic import BaseModel, ConfigDict, Field
from task_oracle_schema import TaskOracle, VerificationStatus
from task_release import (
    UNKNOWN_CLUE_OPERATION,
    ClueKind,
    ReviewStore,
    ReviewVerdict,
    TaskReview,
    TaskRow,
    TaskSummary,
    summary,
)
from task_support import SupportTable

TIER_TARGET = 30
NO_CLUE = "none"


def _verdict_counts(
    reviews: dict[str, TaskReview | None], task_ids: Iterable[str]
) -> tuple[int, int, int, int]:
    """The task, pass, pending, and defect counts of one task set."""

    review_list = [reviews.get(task_id) for task_id in task_ids]
    return (
        len(review_list),
        sum(
            1
            for review in review_list
            if review is not None and review.verdict is ReviewVerdict.PASS
        ),
        sum(
            1
            for review in review_list
            if review is not None and review.verdict is ReviewVerdict.PENDING
        ),
        sum(
            1
            for review in review_list
            if review is not None and review.verdict is ReviewVerdict.DEFECT
        ),
    )


def clue_kinds_of_row(row: TaskRow) -> list[ClueKind]:
    """The clue kinds a row carries, or its release columns when no definitions.

    A definition names each clue's operation, which the release row does not
    carry. Without definitions the row still has its clue types, so a clue kind
    keeps its clue type and records the operation as ``unknown``; a row with no
    clue carries the one ``none`` clue kind.
    """

    if row.clue_kinds:
        return list(dict.fromkeys(row.clue_kinds))
    if row.clue_types:
        return [
            ClueKind(
                clue_type=clue_type,
                clue_operation=UNKNOWN_CLUE_OPERATION,
            )
            for clue_type in dict.fromkeys(row.clue_types)
        ]
    return [ClueKind(clue_type=NO_CLUE, clue_operation=NO_CLUE)]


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


class ReviewCellProgress(BaseModel):
    """One required cell and its current verdicts."""

    model_config = ConfigDict(extra="forbid")

    cell: ReviewCell
    task_count: int = Field(ge=0)
    pass_count: int = Field(ge=0)
    pending_count: int = Field(ge=0)
    defect_count: int = Field(ge=0)
    covered: bool


class ClueKindProgress(BaseModel):
    """One clue kind and the verdicts of the tasks that carry it."""

    model_config = ConfigDict(extra="forbid")

    clue_kind: ClueKind
    task_count: int = Field(ge=0)
    pass_count: int = Field(ge=0)
    pending_count: int = Field(ge=0)
    defect_count: int = Field(ge=0)
    covered: bool


class ClueCombinationProgress(BaseModel):
    """One exact set of clue types and the verdicts of the tasks in it."""

    model_config = ConfigDict(extra="forbid")

    clue_types: list[str] = Field(min_length=1)
    task_count: int = Field(ge=0)
    pass_count: int = Field(ge=0)
    pending_count: int = Field(ge=0)
    defect_count: int = Field(ge=0)
    covered: bool


class ReviewTierProgress(BaseModel):
    """One 6-10 tier's task target and current pass count."""

    model_config = ConfigDict(extra="forbid")

    step: int = Field(ge=1, le=10)
    task_count: int = Field(ge=0)
    pass_count: int = Field(ge=0)
    target: int = Field(ge=0)


class ReviewDefect(BaseModel):
    """One task whose current key carries a defect, and the cells it blocks."""

    model_config = ConfigDict(extra="forbid")

    task: TaskSummary
    cells: list[ReviewCell] = Field(default_factory=list)
    note: str | None = Field(default=None)
    reviewer: str = Field(min_length=1)
    reviewed_at: str = Field(min_length=1)


class ReviewCoverage(BaseModel):
    """The whole-release review aggregation the coverage view reads."""

    model_config = ConfigDict(extra="forbid")

    available: bool = True
    reason: str | None = None
    cell_total: int = Field(ge=0)
    cell_covered: int = Field(ge=0)
    cells: list[ReviewCellProgress] = Field(default_factory=list)
    tiers: list[ReviewTierProgress] = Field(default_factory=list)
    defects: list[ReviewDefect] = Field(default_factory=list)
    clue_kind_total: int = Field(ge=0)
    clue_kind_covered: int = Field(ge=0)
    clue_kinds: list[ClueKindProgress] = Field(default_factory=list)
    clue_combination_total: int = Field(ge=0)
    clue_combination_covered: int = Field(ge=0)
    clue_combinations: list[ClueCombinationProgress] = Field(default_factory=list)
    blocked: bool = False


class _CoverageState(BaseModel):
    """One pass over the release's cells, verdicts, and tiers."""

    model_config = ConfigDict(extra="forbid")

    cells_by_task: dict[str, list[ReviewCell]]
    cell_tasks: dict[tuple[str, str, str, int], set[str]]
    cell_passes: dict[tuple[str, str, str, int], set[str]]
    tier_tasks: dict[int, set[str]]
    tier_passes: dict[int, set[str]]
    clue_kind_tasks: dict[tuple[str, str], set[str]]
    clue_combination_tasks: dict[tuple[str, ...], set[str]]
    reviews: dict[str, TaskReview | None]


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

        state = self._coverage_state()
        covered = {key for key, passed in state.cell_passes.items() if passed}
        tier_target = {
            tier: min(TIER_TARGET, len(tasks))
            for tier, tasks in state.tier_tasks.items()
        }

        ordered: list[tuple[tuple[int, int, int, int, str], ReviewQueueEntry]] = []
        for row in rows:
            cells = state.cells_by_task.get(row.task_id)
            if not cells:
                continue
            uncovered = [cell for cell in cells if cell.key() not in covered]
            has_gap = bool(uncovered)
            step = row.task_reasoning_step_count
            target = tier_target.get(step, 0)
            tier_pass_count = len(state.tier_passes.get(step, set()))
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
            review = state.reviews.get(row.task_id)
            entry = ReviewQueueEntry(
                task=summary(row, review),
                cell=(uncovered[0] if uncovered else cells[0]),
                tier=step,
                verdict=(
                    review.verdict if review is not None else ReviewVerdict.PENDING
                ),
                reviewed_at=review.reviewed_at if review is not None else None,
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

    def coverage(self) -> ReviewCoverage:
        """Aggregate every required cell, the 6-10 tiers, and the defects.

        The whole release is the denominator, not the task-list filters: the
        review gate is computed over the release, so a filtered view would stop
        matching what blocks the export.
        """

        state = self._coverage_state()
        cells: list[ReviewCellProgress] = []
        for key, task_ids in state.cell_tasks.items():
            task_count, pass_count, pending_count, defect_count = _verdict_counts(
                state.reviews, task_ids
            )
            cells.append(
                ReviewCellProgress(
                    cell=ReviewCell(
                        clue_type=key[0],
                        answer_meaning=key[1],
                        answer_format=key[2],
                        task_reasoning_step_count=key[3],
                    ),
                    task_count=task_count,
                    pass_count=pass_count,
                    pending_count=pending_count,
                    defect_count=defect_count,
                    covered=bool(state.cell_passes.get(key)),
                )
            )
        cells.sort(
            key=lambda item: (
                item.cell.task_reasoning_step_count,
                item.covered,
                item.cell.clue_type,
                item.cell.answer_meaning,
                item.cell.answer_format,
            )
        )

        tiers: list[ReviewTierProgress] = []
        for step in sorted(state.tier_tasks):
            if step < 6:
                continue
            tasks = state.tier_tasks[step]
            tiers.append(
                ReviewTierProgress(
                    step=step,
                    task_count=len(tasks),
                    pass_count=len(state.tier_passes.get(step, set())),
                    target=min(TIER_TARGET, len(tasks)),
                )
            )

        defects: list[ReviewDefect] = []
        for row in self.rows:
            review = state.reviews.get(row.task_id)
            if review is None or review.verdict is not ReviewVerdict.DEFECT:
                continue
            defects.append(
                ReviewDefect(
                    task=summary(row, review),
                    cells=state.cells_by_task.get(row.task_id, []),
                    note=review.defect_note,
                    reviewer=review.reviewer,
                    reviewed_at=review.reviewed_at,
                )
            )
        defects.sort(key=lambda item: item.task.task_id)

        clue_kinds: list[ClueKindProgress] = []
        for (clue_type, clue_operation), task_ids in state.clue_kind_tasks.items():
            task_count, pass_count, pending_count, defect_count = _verdict_counts(
                state.reviews, task_ids
            )
            clue_kinds.append(
                ClueKindProgress(
                    clue_kind=ClueKind(
                        clue_type=clue_type,
                        clue_operation=clue_operation,
                    ),
                    task_count=task_count,
                    pass_count=pass_count,
                    pending_count=pending_count,
                    defect_count=defect_count,
                    covered=pass_count > 0,
                )
            )
        clue_kinds.sort(
            key=lambda item: (
                item.covered,
                item.clue_kind.clue_type,
                -item.task_count,
                item.clue_kind.clue_operation,
            )
        )

        clue_combinations: list[ClueCombinationProgress] = []
        for clue_types, task_ids in state.clue_combination_tasks.items():
            task_count, pass_count, pending_count, defect_count = _verdict_counts(
                state.reviews, task_ids
            )
            clue_combinations.append(
                ClueCombinationProgress(
                    clue_types=list(clue_types),
                    task_count=task_count,
                    pass_count=pass_count,
                    pending_count=pending_count,
                    defect_count=defect_count,
                    covered=pass_count > 0,
                )
            )
        clue_combinations.sort(
            key=lambda item: (
                item.covered,
                -len(item.clue_types),
                -item.task_count,
                item.clue_types,
            )
        )

        return ReviewCoverage(
            cell_total=len(cells),
            cell_covered=sum(1 for item in cells if item.covered),
            cells=cells,
            tiers=tiers,
            defects=defects,
            clue_kind_total=len(clue_kinds),
            clue_kind_covered=sum(1 for item in clue_kinds if item.covered),
            clue_kinds=clue_kinds,
            clue_combination_total=len(clue_combinations),
            clue_combination_covered=sum(
                1 for item in clue_combinations if item.covered
            ),
            clue_combinations=clue_combinations,
            blocked=(
                any(not item.covered for item in cells)
                or any(item.pass_count < item.target for item in tiers)
                or bool(defects)
            ),
        )

    def _coverage_state(self) -> _CoverageState:
        """One pass over the whole release; the queue and the view share it."""

        cells_by_task: dict[str, list[ReviewCell]] = {}
        cell_tasks: dict[tuple[str, str, str, int], set[str]] = {}
        cell_passes: dict[tuple[str, str, str, int], set[str]] = {}
        tier_tasks: dict[int, set[str]] = {}
        tier_passes: dict[int, set[str]] = {}
        clue_kind_tasks: dict[tuple[str, str], set[str]] = {}
        clue_combination_tasks: dict[tuple[str, ...], set[str]] = {}
        reviews: dict[str, TaskReview | None] = {}
        for row in self.rows:
            review = self.review_store.latest_for_row(row)
            reviews[row.task_id] = review
            passed = review is not None and review.verdict is ReviewVerdict.PASS
            tier_tasks.setdefault(row.task_reasoning_step_count, set()).add(row.task_id)
            if passed:
                tier_passes.setdefault(row.task_reasoning_step_count, set()).add(
                    row.task_id
                )
            clue_kinds = clue_kinds_of_row(row)
            for clue_kind in clue_kinds:
                clue_kind_tasks.setdefault(clue_kind.key(), set()).add(row.task_id)
            clue_combination_tasks.setdefault(
                tuple(sorted({clue_kind.clue_type for clue_kind in clue_kinds})), set()
            ).add(row.task_id)
            cells = self._required_cells(row)
            if not cells:
                continue
            cells_by_task[row.task_id] = cells
            for cell in cells:
                key = cell.key()
                cell_tasks.setdefault(key, set()).add(row.task_id)
                if passed:
                    cell_passes.setdefault(key, set()).add(row.task_id)
        return _CoverageState(
            cells_by_task=cells_by_task,
            cell_tasks=cell_tasks,
            cell_passes=cell_passes,
            tier_tasks=tier_tasks,
            tier_passes=tier_passes,
            clue_kind_tasks=clue_kind_tasks,
            clue_combination_tasks=clue_combination_tasks,
            reviews=reviews,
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
            clue_type = coverage.clue_types[0].value if coverage.clue_types else NO_CLUE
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
            ordered.append(((rank, -row.task_reasoning_step_count, row.task_id), entry))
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
