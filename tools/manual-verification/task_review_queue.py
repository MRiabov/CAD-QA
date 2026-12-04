"""The review queue over a release table or the checked-in gold records.

A release has one review gate: every distinct review predicate, every distinct
answer meaning, and every distinct answer format needs a current ``pass``. A
review predicate is a clue's clue type, clue operation, and clue reduction form;
a task with no clue contributes the one ``none`` predicate. The review gate is
not a cross product and has no task reasoning step dimension.

Gold records have no release coverage matrix, so their queue orders by verdict:
a record with no verdict first, then a rejected record that needs rework, then a
stale record that needs a re-check, then a verified record. The browser only
orders the rows the rule selects.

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


class ReviewPredicate(BaseModel):
    """One clue's review identity: clue type, operation, and reduction form."""

    model_config = ConfigDict(extra="forbid", frozen=True)

    clue_type: str = Field(min_length=1)
    clue_operation: str = Field(min_length=1)
    clue_reduction_form: str | None = Field(default=None)

    def key(self) -> tuple[str, str, str | None]:
        return (self.clue_type, self.clue_operation, self.clue_reduction_form)


def predicates_of_row(row: TaskRow) -> list[ReviewPredicate]:
    """The distinct review predicates one task carries.

    The release row carries the three clue sequences in the same order. A legacy
    row without ``clue_operations`` falls back to the clue kinds the definitions
    supplied, with no reduction form; a row with no clue carries the one
    ``none`` predicate.
    """

    if not row.clue_types:
        return [ReviewPredicate(clue_type=NO_CLUE, clue_operation=NO_CLUE)]
    if row.clue_operations:
        predicates: list[ReviewPredicate] = []
        for index, clue_type in enumerate(row.clue_types):
            operation = (
                row.clue_operations[index]
                if index < len(row.clue_operations)
                else UNKNOWN_CLUE_OPERATION
            )
            reduction_form = None
            if index < len(row.clue_reduction_form_profile):
                reduction_form = row.clue_reduction_form_profile[
                    index
                ].clue_reduction_form
            predicates.append(
                ReviewPredicate(
                    clue_type=clue_type,
                    clue_operation=operation,
                    clue_reduction_form=reduction_form,
                )
            )
        return list(dict.fromkeys(predicates))
    return [
        ReviewPredicate(
            clue_type=clue_kind.clue_type,
            clue_operation=clue_kind.clue_operation,
        )
        for clue_kind in clue_kinds_of_row(row)
    ]


class AnswerDimension(StrEnum):
    """Which answer dimension a gap belongs to."""

    MEANING = "answer_meaning"
    FORMAT = "answer_format"


class ReviewAnswerGap(BaseModel):
    """One answer value with no current pass."""

    model_config = ConfigDict(extra="forbid", frozen=True)

    dimension: AnswerDimension
    value: str = Field(min_length=1)


class ReviewQueueReason(StrEnum):
    """Why a task sits where it does in the queue."""

    PREDICATE_GAP = "predicate_gap"
    ANSWER_GAP = "answer_gap"
    STABLE_ORDER = "stable_order"
    UNREVIEWED = "unreviewed"
    REJECTED = "rejected"
    STALE = "stale"
    VERIFIED = "verified"


class ReviewQueueEntry(BaseModel):
    """One queued task, its primary gap, and its current verdict."""

    model_config = ConfigDict(extra="forbid")

    task: TaskSummary
    predicate: ReviewPredicate | None = Field(default=None)
    answer_gaps: list[ReviewAnswerGap] = Field(default_factory=list)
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


class ReviewPredicateProgress(BaseModel):
    """One review predicate and the verdicts of the tasks that carry it."""

    model_config = ConfigDict(extra="forbid")

    predicate: ReviewPredicate
    task_count: int = Field(ge=0)
    pass_count: int = Field(ge=0)
    pending_count: int = Field(ge=0)
    defect_count: int = Field(ge=0)
    covered: bool


class ReviewValueProgress(BaseModel):
    """One answer meaning or answer format and its task verdicts."""

    model_config = ConfigDict(extra="forbid")

    value: str = Field(min_length=1)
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


class ReviewDefect(BaseModel):
    """One task whose current key carries a defect, and its predicates."""

    model_config = ConfigDict(extra="forbid")

    task: TaskSummary
    predicates: list[ReviewPredicate] = Field(default_factory=list)
    note: str | None = Field(default=None)
    reviewer: str = Field(min_length=1)
    reviewed_at: str = Field(min_length=1)


class ReviewCoverage(BaseModel):
    """The whole-release review aggregation the coverage view reads."""

    model_config = ConfigDict(extra="forbid")

    available: bool = True
    reason: str | None = None
    predicate_total: int = Field(ge=0)
    predicate_covered: int = Field(ge=0)
    predicates: list[ReviewPredicateProgress] = Field(default_factory=list)
    answer_meaning_total: int = Field(ge=0)
    answer_meaning_covered: int = Field(ge=0)
    answer_meanings: list[ReviewValueProgress] = Field(default_factory=list)
    answer_format_total: int = Field(ge=0)
    answer_format_covered: int = Field(ge=0)
    answer_formats: list[ReviewValueProgress] = Field(default_factory=list)
    defects: list[ReviewDefect] = Field(default_factory=list)
    clue_combination_total: int = Field(ge=0)
    clue_combination_covered: int = Field(ge=0)
    clue_combinations: list[ClueCombinationProgress] = Field(default_factory=list)
    blocked: bool = False


class _CoverageState(BaseModel):
    """One pass over the release's predicates, answer values, and verdicts."""

    model_config = ConfigDict(extra="forbid")

    predicates_by_task: dict[str, list[ReviewPredicate]]
    predicate_tasks: dict[tuple[str, str, str | None], set[str]]
    covered_predicates: set[tuple[str, str, str | None]]
    meaning_tasks: dict[str, set[str]]
    covered_meanings: set[str]
    format_tasks: dict[str, set[str]]
    covered_formats: set[str]
    clue_combination_tasks: dict[tuple[str, ...], set[str]]
    reviews: dict[str, TaskReview | None]


class ReviewQueue:
    """The ordered sample over one release table."""

    def __init__(
        self,
        rows: Iterable[TaskRow],
        review_store: ReviewStore,
        seed: str,
    ) -> None:
        self.rows = list(rows)
        self.review_store = review_store
        self.seed = seed

    def _stable_hash(self, task_id: str) -> str:
        material = f"{self.seed}\0{task_id}".encode()
        return hashlib.sha256(material).hexdigest()

    def page(
        self, rows: Iterable[TaskRow], *, offset: int, limit: int
    ) -> ReviewQueuePage:
        """Order the filtered rows by predicate and answer-value gap."""

        state = self._coverage_state()
        ordered: list[tuple[tuple[int, str], ReviewQueueEntry]] = []
        for row in rows:
            predicates = state.predicates_by_task.get(row.task_id)
            if predicates is None:
                continue
            uncovered = [
                predicate
                for predicate in predicates
                if predicate.key() not in state.covered_predicates
            ]
            answer_gaps: list[ReviewAnswerGap] = []
            if row.answer_meaning not in state.covered_meanings:
                answer_gaps.append(
                    ReviewAnswerGap(
                        dimension=AnswerDimension.MEANING,
                        value=row.answer_meaning,
                    )
                )
            if row.answer_format not in state.covered_formats:
                answer_gaps.append(
                    ReviewAnswerGap(
                        dimension=AnswerDimension.FORMAT,
                        value=row.answer_format,
                    )
                )
            if uncovered:
                reason = ReviewQueueReason.PREDICATE_GAP
            elif answer_gaps:
                reason = ReviewQueueReason.ANSWER_GAP
            else:
                reason = ReviewQueueReason.STABLE_ORDER
            review = state.reviews.get(row.task_id)
            entry = ReviewQueueEntry(
                task=summary(row, review),
                predicate=(uncovered[0] if uncovered else None),
                answer_gaps=answer_gaps,
                verdict=(
                    review.verdict if review is not None else ReviewVerdict.PENDING
                ),
                reviewed_at=review.reviewed_at if review is not None else None,
                coverage_gap=bool(uncovered) or bool(answer_gaps),
                reason=reason,
            )
            rank = 0 if uncovered else (1 if answer_gaps else 2)
            ordered.append(((rank, self._stable_hash(row.task_id)), entry))

        ordered.sort(key=lambda item: item[0])
        window = ordered[offset : offset + limit]
        return ReviewQueuePage(
            total=len(ordered),
            offset=offset,
            limit=limit,
            entries=[entry for _, entry in window],
        )

    def coverage(self) -> ReviewCoverage:
        """Aggregate every predicate and answer value over the whole release.

        The whole release is the denominator, not the task-list filters: the
        review gate is computed over the release, so a filtered view would stop
        matching what blocks the export.
        """

        state = self._coverage_state()
        predicates: list[ReviewPredicateProgress] = []
        for key, task_ids in state.predicate_tasks.items():
            task_count, pass_count, pending_count, defect_count = _verdict_counts(
                state.reviews, task_ids
            )
            predicates.append(
                ReviewPredicateProgress(
                    predicate=ReviewPredicate(
                        clue_type=key[0],
                        clue_operation=key[1],
                        clue_reduction_form=key[2],
                    ),
                    task_count=task_count,
                    pass_count=pass_count,
                    pending_count=pending_count,
                    defect_count=defect_count,
                    covered=key in state.covered_predicates,
                )
            )
        predicates.sort(
            key=lambda item: (
                item.covered,
                item.predicate.clue_type,
                item.predicate.clue_operation,
                item.predicate.clue_reduction_form or "",
                -item.task_count,
            )
        )

        answer_meanings = self._value_progress(
            state.meaning_tasks, state.covered_meanings, state.reviews
        )
        answer_formats = self._value_progress(
            state.format_tasks, state.covered_formats, state.reviews
        )

        defects: list[ReviewDefect] = []
        for row in self.rows:
            review = state.reviews.get(row.task_id)
            if review is None or review.verdict is not ReviewVerdict.DEFECT:
                continue
            defects.append(
                ReviewDefect(
                    task=summary(row, review),
                    predicates=state.predicates_by_task.get(row.task_id, []),
                    note=review.defect_note,
                    reviewer=review.reviewer,
                    reviewed_at=review.reviewed_at,
                )
            )
        defects.sort(key=lambda item: item.task.task_id)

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
            predicate_total=len(predicates),
            predicate_covered=sum(1 for item in predicates if item.covered),
            predicates=predicates,
            answer_meaning_total=len(answer_meanings),
            answer_meaning_covered=sum(1 for item in answer_meanings if item.covered),
            answer_meanings=answer_meanings,
            answer_format_total=len(answer_formats),
            answer_format_covered=sum(1 for item in answer_formats if item.covered),
            answer_formats=answer_formats,
            defects=defects,
            clue_combination_total=len(clue_combinations),
            clue_combination_covered=sum(
                1 for item in clue_combinations if item.covered
            ),
            clue_combinations=clue_combinations,
            blocked=(
                any(not item.covered for item in predicates)
                or any(not item.covered for item in answer_meanings)
                or any(not item.covered for item in answer_formats)
                or bool(defects)
            ),
        )

    @staticmethod
    def _value_progress(
        tasks: dict[str, set[str]],
        covered: set[str],
        reviews: dict[str, TaskReview | None],
    ) -> list[ReviewValueProgress]:
        progress: list[ReviewValueProgress] = []
        for value, task_ids in tasks.items():
            task_count, pass_count, pending_count, defect_count = _verdict_counts(
                reviews, task_ids
            )
            progress.append(
                ReviewValueProgress(
                    value=value,
                    task_count=task_count,
                    pass_count=pass_count,
                    pending_count=pending_count,
                    defect_count=defect_count,
                    covered=value in covered,
                )
            )
        progress.sort(key=lambda item: (item.covered, item.value))
        return progress

    def _coverage_state(self) -> _CoverageState:
        """One pass over the whole release; the queue and the view share it."""

        predicates_by_task: dict[str, list[ReviewPredicate]] = {}
        predicate_tasks: dict[tuple[str, str, str | None], set[str]] = {}
        covered_predicates: set[tuple[str, str, str | None]] = set()
        meaning_tasks: dict[str, set[str]] = {}
        covered_meanings: set[str] = set()
        format_tasks: dict[str, set[str]] = {}
        covered_formats: set[str] = set()
        clue_combination_tasks: dict[tuple[str, ...], set[str]] = {}
        reviews: dict[str, TaskReview | None] = {}
        for row in self.rows:
            review = self.review_store.latest_for_row(row)
            reviews[row.task_id] = review
            passed = review is not None and review.verdict is ReviewVerdict.PASS
            predicates = predicates_of_row(row)
            predicates_by_task[row.task_id] = predicates
            for predicate in predicates:
                key = predicate.key()
                predicate_tasks.setdefault(key, set()).add(row.task_id)
                if passed:
                    covered_predicates.add(key)
            meaning_tasks.setdefault(row.answer_meaning, set()).add(row.task_id)
            if passed:
                covered_meanings.add(row.answer_meaning)
            format_tasks.setdefault(row.answer_format, set()).add(row.task_id)
            if passed:
                covered_formats.add(row.answer_format)
            clue_combination_tasks.setdefault(
                tuple(sorted({predicate.clue_type for predicate in predicates})), set()
            ).add(row.task_id)
        return _CoverageState(
            predicates_by_task=predicates_by_task,
            predicate_tasks=predicate_tasks,
            covered_predicates=covered_predicates,
            meaning_tasks=meaning_tasks,
            covered_meanings=covered_meanings,
            format_tasks=format_tasks,
            covered_formats=covered_formats,
            clue_combination_tasks=clue_combination_tasks,
            reviews=reviews,
        )


class GoldReviewQueue:
    """The review queue over the checked-in gold records.

    A gold record has no release coverage matrix, so the queue has no predicate
    or answer-value gap to order by. It orders by verdict instead: a record with
    no verdict first, then a rejected record that needs rework, then a stale
    record that needs a re-check, then a verified record. Within one state the
    higher task reasoning step count comes first and the slug breaks the tie, so
    the order is stable.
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
            entry = ReviewQueueEntry(
                task=summary(row),
                predicate=None,
                answer_gaps=[],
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
