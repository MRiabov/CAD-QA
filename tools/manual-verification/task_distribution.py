"""The whole-input task distribution the dataset browser's Distribution view reads.

The view counts task rows along the dataset composition dimensions, so a
reviewer can read what the input contains without asking an agent or paging the
list. It is a marginal, not a coverage aggregate: it counts every row, ignores
the task-list filters and the review gate. Clue type and clue operation are
multi-valued, so one task contributes once to each value it carries and that
section can count more entries than there are tasks.

A whole-input section can also carry a value the input lacks. The run's support
table names the clue types, answer meanings, answer formats, and target
categories it can construct at the steps the input carries; the balance policy
names the targeted clue operations and the release splits, and sets the floors
and targets a share can miss. A value that is expected but absent, or present
below its floor or target, is kept with count zero or with a flag so a reviewer
can act on the gap. Per-step groups are counts only; they have no expected set.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

from collections import Counter
from collections.abc import Callable, Iterable
from enum import StrEnum
from typing import NamedTuple

from pydantic import BaseModel, ConfigDict, Field
from task_balance_policy import BalancePolicy
from task_release import TaskRow
from task_review_queue import NO_CLUE
from task_support import SupportTable


class DistributionDimension(StrEnum):
    """One task dimension the distribution counts."""

    SPLIT = "split"
    STEP = "step"
    CLUE_TYPE = "clue_type"
    CLUE_OPERATION = "clue_operation"
    ANSWER_MEANING = "answer_meaning"
    ANSWER_FORMAT = "answer_format"
    TARGET_CATEGORY = "target_category"
    PROGRAM_FAMILY = "program_family"
    GEOMETRY_REQUIRED = "geometry_required"
    STATE_SCOPE = "state_scope"
    POSSIBLE_ANSWER_COUNT = "possible_answer_count"


class DistributionFlag(StrEnum):
    """Why a whole-input value is marked instead of read as an ordinary count."""

    MISSING = "missing"
    BELOW_MINIMUM = "below_minimum"
    BELOW_TARGET = "below_target"


class DistributionValue(BaseModel):
    """One dimension value, its count, and its expected or policy state."""

    model_config = ConfigDict(extra="forbid")

    value: str = Field(min_length=1)
    count: int = Field(ge=0)
    expected: bool = False
    flag: DistributionFlag | None = Field(default=None)
    bound: float | None = Field(default=None, ge=0.0, le=1.0)
    target: float | None = Field(default=None, ge=0.0, le=1.0)


class DistributionSection(BaseModel):
    """The counts of one dimension over a row set and their share total."""

    model_config = ConfigDict(extra="forbid")

    dimension: DistributionDimension
    label: str = Field(min_length=1)
    multi_valued: bool
    values: list[DistributionValue] = Field(default_factory=list)
    flagged_count: int = Field(default=0, ge=0)
    share_total: int = Field(default=0, ge=0)


class DistributionStep(BaseModel):
    """One task reasoning step count and the dimensions counted at that step."""

    model_config = ConfigDict(extra="forbid")

    step: int = Field(ge=0)
    task_count: int = Field(ge=1)
    sections: list[DistributionSection] = Field(default_factory=list)


class TaskDistribution(BaseModel):
    """The whole-input counts the Distribution view renders."""

    model_config = ConfigDict(extra="forbid")

    total: int = Field(ge=0)
    distinct_programs: int = Field(ge=0)
    sections: list[DistributionSection] = Field(default_factory=list)
    steps: list[DistributionStep] = Field(default_factory=list)
    flagged_count: int = Field(default=0, ge=0)
    expected_basis: str | None = Field(default=None)
    policy_path: str | None = Field(default=None)


def _distinct(values: Iterable[str]) -> list[str]:
    return list(dict.fromkeys(values))


def _split(row: TaskRow) -> list[str]:
    return [row.split]


def _step(row: TaskRow) -> list[str]:
    return [str(row.task_reasoning_step_count)]


def _clue_types(row: TaskRow) -> list[str]:
    return _distinct(row.clue_types) or [NO_CLUE]


def _clue_operations(row: TaskRow) -> list[str]:
    return _distinct(row.clue_operations)


def _answer_meaning(row: TaskRow) -> list[str]:
    return [row.answer_meaning]


def _answer_format(row: TaskRow) -> list[str]:
    return [row.answer_format]


def _target_category(row: TaskRow) -> list[str]:
    return [row.target_category]


def _optional(value: str | None) -> list[str]:
    return [value] if value else []


def _program_family(row: TaskRow) -> list[str]:
    return _optional(row.program_family)


def _state_scope(row: TaskRow) -> list[str]:
    return _optional(row.state_scope)


def _geometry_required(row: TaskRow) -> list[str]:
    if row.geometry_required is None:
        return []
    return ["yes" if row.geometry_required else "no"]


def _possible_answer_count(row: TaskRow) -> list[str]:
    if row.possible_answer_count is None:
        return []
    return [str(row.possible_answer_count)]


class _Dimension(NamedTuple):
    dimension: DistributionDimension
    label: str
    multi_valued: bool
    values: Callable[[TaskRow], list[str]]


# Declared order is the order the view renders. A section is dropped when no
# row carries a value for its dimension and no expected set names one.
_DIMENSIONS: tuple[_Dimension, ...] = (
    _Dimension(DistributionDimension.SPLIT, "Split", False, _split),
    _Dimension(
        DistributionDimension.STEP,
        "Task reasoning steps",
        False,
        _step,
    ),
    _Dimension(DistributionDimension.CLUE_TYPE, "Clue types", True, _clue_types),
    _Dimension(
        DistributionDimension.CLUE_OPERATION,
        "Clue operations",
        True,
        _clue_operations,
    ),
    _Dimension(
        DistributionDimension.ANSWER_MEANING,
        "Answer meaning",
        False,
        _answer_meaning,
    ),
    _Dimension(
        DistributionDimension.ANSWER_FORMAT,
        "Answer format",
        False,
        _answer_format,
    ),
    _Dimension(
        DistributionDimension.TARGET_CATEGORY,
        "Target category",
        False,
        _target_category,
    ),
    _Dimension(
        DistributionDimension.PROGRAM_FAMILY,
        "Program family",
        False,
        _program_family,
    ),
    _Dimension(
        DistributionDimension.GEOMETRY_REQUIRED,
        "Geometry required",
        False,
        _geometry_required,
    ),
    _Dimension(
        DistributionDimension.STATE_SCOPE,
        "State scope",
        False,
        _state_scope,
    ),
    _Dimension(
        DistributionDimension.POSSIBLE_ANSWER_COUNT,
        "Possible answers",
        False,
        _possible_answer_count,
    ),
)
_BY_DIMENSION = {item.dimension: item for item in _DIMENSIONS}
_NUMERIC = {
    DistributionDimension.STEP,
    DistributionDimension.POSSIBLE_ANSWER_COUNT,
}
_STEP_PROFILE = (
    DistributionDimension.CLUE_TYPE,
    DistributionDimension.CLUE_OPERATION,
    DistributionDimension.ANSWER_MEANING,
    DistributionDimension.ANSWER_FORMAT,
    DistributionDimension.TARGET_CATEGORY,
)
# The operation balance plan's acceptable range is 0.5t..2t, with 0.8t..1.25t
# preferred. The release check is deferred, so the view uses the acceptable
# lower bound as its red threshold and leaves the preferred range to the policy.
_OPERATION_ACCEPTABLE_FLOOR = 0.5


def _share(count: int, denominator: int) -> float:
    if denominator <= 0:
        return 0.0
    return count / denominator


def _expected_values(
    dimension: DistributionDimension,
    support: SupportTable | None,
    balance: BalancePolicy | None,
    steps: set[int],
    run_mode: str,
) -> set[str]:
    """The values a whole-input section expects at the steps the input carries."""

    match dimension:
        case (
            DistributionDimension.CLUE_TYPE
            | DistributionDimension.ANSWER_MEANING
            | DistributionDimension.ANSWER_FORMAT
            | DistributionDimension.TARGET_CATEGORY
        ):
            if support is None:
                return set()
            return {
                row.value
                for row in support.rows
                if row.supported
                and row.dimension == dimension.value
                and row.step in steps
            }
        case DistributionDimension.CLUE_OPERATION:
            return set(balance.operation_targets()) if balance is not None else set()
        case DistributionDimension.SPLIT:
            # A Split task target is a release composition check; a dev sample
            # reports it, so it is not an expected set there.
            if balance is None or run_mode != "release":
                return set()
            return set(balance.release.splits)
        case _:
            return set()


def _flag(
    dimension: DistributionDimension,
    value: str,
    count: int,
    expected: set[str],
    balance: BalancePolicy | None,
    denominator: int,
    occurrence_total: int,
    run_mode: str,
) -> tuple[DistributionFlag | None, float | None]:
    """Mark a value that is missing or under its balance floor or Split task target."""

    if value in expected and count == 0:
        return DistributionFlag.MISSING, None
    if balance is None:
        return None, None
    match dimension:
        case DistributionDimension.ANSWER_FORMAT | DistributionDimension.ANSWER_MEANING:
            minimum = balance.dimensions.get(dimension.value)
            if minimum is not None:
                floor = minimum.minimum_of(value)
                if floor is not None and _share(count, denominator) < floor:
                    return DistributionFlag.BELOW_MINIMUM, floor
        case DistributionDimension.GEOMETRY_REQUIRED:
            floor = balance.release.built_shape_min_share
            if value == "yes" and floor > 0.0 and _share(count, denominator) < floor:
                return DistributionFlag.BELOW_MINIMUM, floor
        case DistributionDimension.CLUE_OPERATION:
            target = balance.operation_targets().get(value)
            if target is not None and occurrence_total > 0:
                floor = _OPERATION_ACCEPTABLE_FLOOR * target
                if count / occurrence_total < floor:
                    return DistributionFlag.BELOW_TARGET, floor
        case DistributionDimension.SPLIT:
            if run_mode != "release":
                return None, None
            target = balance.release.splits.get(value)
            if target is not None:
                floor = max(0.0, target - balance.release.share_tolerance)
                if _share(count, denominator) < floor:
                    return DistributionFlag.BELOW_TARGET, target
        case _:
            pass
    return None, None


def _order_values(
    dimension: DistributionDimension, values: list[DistributionValue]
) -> list[DistributionValue]:
    """Order a section: flagged first, then count, then value; numeric by number."""

    if dimension in _NUMERIC:
        return sorted(values, key=lambda item: int(item.value))
    return sorted(
        values,
        key=lambda item: (item.flag is None, -item.count, item.value),
    )


def _section(
    rows: list[TaskRow],
    dimension: DistributionDimension,
    *,
    support: SupportTable | None = None,
    balance: BalancePolicy | None = None,
    expected_steps: set[int] | None = None,
    run_mode: str = "release",
) -> DistributionSection | None:
    """Count one dimension, including an expected value no row carries."""

    spec = _BY_DIMENSION[dimension]
    counts: Counter[str] = Counter()
    for row in rows:
        for value in spec.values(row):
            counts[value] += 1
    expected = _expected_values(
        dimension,
        support,
        balance,
        expected_steps or set(),
        run_mode,
    )
    if not counts and not expected:
        return None
    occurrence_total = sum(counts.values())
    values: list[DistributionValue] = []
    for value in set(counts) | expected:
        count = counts.get(value, 0)
        flag, bound = _flag(
            dimension,
            value,
            count,
            expected,
            balance,
            len(rows),
            occurrence_total,
            run_mode,
        )
        target = None
        if balance is not None:
            if dimension is DistributionDimension.CLUE_OPERATION:
                target = balance.operation_targets().get(value)
            elif dimension is DistributionDimension.SPLIT:
                target = balance.release.splits.get(value)
        values.append(
            DistributionValue(
                value=value,
                count=count,
                expected=value in expected,
                flag=flag,
                bound=bound,
                target=target,
            )
        )
    return DistributionSection(
        dimension=spec.dimension,
        label=spec.label,
        multi_valued=spec.multi_valued,
        values=_order_values(dimension, values),
        flagged_count=sum(1 for item in values if item.flag is not None),
        # The balance policy counts clue operations per occurrence, so the
        # operation section's shares use that denominator; every other section
        # divides by the task count.
        share_total=(
            occurrence_total
            if dimension is DistributionDimension.CLUE_OPERATION
            else len(rows)
        ),
    )


def _sections(
    rows: list[TaskRow],
    dimensions: Iterable[DistributionDimension],
    *,
    support: SupportTable | None = None,
    balance: BalancePolicy | None = None,
    expected_steps: set[int] | None = None,
    run_mode: str = "release",
) -> list[DistributionSection]:
    sections = (
        _section(
            rows,
            dimension,
            support=support,
            balance=balance,
            expected_steps=expected_steps,
            run_mode=run_mode,
        )
        for dimension in dimensions
    )
    return [section for section in sections if section is not None]


def _step_groups(rows: list[TaskRow]) -> list[DistributionStep]:
    """Group the rows by task reasoning step count, ascending by step."""

    by_step: dict[int, list[TaskRow]] = {}
    for row in rows:
        by_step.setdefault(row.task_reasoning_step_count, []).append(row)
    return [
        DistributionStep(
            step=step,
            task_count=len(by_step[step]),
            sections=_sections(by_step[step], _STEP_PROFILE),
        )
        for step in sorted(by_step)
    ]


def _expected_basis(
    support: SupportTable | None, balance: BalancePolicy | None
) -> str | None:
    if support is not None and balance is not None:
        return "support table and balance policy"
    if support is not None:
        return "support table"
    if balance is not None:
        return "balance policy"
    return None


def build_distribution(
    rows: Iterable[TaskRow],
    support: SupportTable | None = None,
    balance: BalancePolicy | None = None,
    policy_path: str | None = None,
    run_mode: str = "release",
) -> TaskDistribution:
    """Count one input's whole task-row set and mark its whole-input gaps."""

    row_list = list(rows)
    steps = {row.task_reasoning_step_count for row in row_list}
    sections = _sections(
        row_list,
        _BY_DIMENSION,
        support=support,
        balance=balance,
        expected_steps=steps,
        run_mode=run_mode,
    )
    return TaskDistribution(
        total=len(row_list),
        distinct_programs=len({row.program_id for row in row_list}),
        sections=sections,
        steps=_step_groups(row_list),
        flagged_count=sum(section.flagged_count for section in sections),
        expected_basis=_expected_basis(support, balance),
        policy_path=policy_path,
    )
