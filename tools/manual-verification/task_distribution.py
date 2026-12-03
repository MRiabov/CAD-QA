"""The whole-input task distribution the dataset browser's Distribution view reads.

The view counts task rows along the dataset composition dimensions, so a
reviewer can read what the input contains without asking an agent or paging the
list. It is a marginal, not a coverage aggregate: it counts every row, ignores
the task-list filters and the review gate, and never compares a count with a
quota target. Clue type and clue operation are multi-valued, so one task
contributes once to each value it carries and that section can count more
entries than there are tasks.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

from collections import Counter
from collections.abc import Callable, Iterable
from enum import StrEnum
from typing import NamedTuple

from pydantic import BaseModel, ConfigDict, Field
from task_release import TaskRow
from task_review_queue import NO_CLUE


class DistributionDimension(StrEnum):
    """One task dimension the distribution counts."""

    SPLIT = "split"
    SUBSET = "subset"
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


class DistributionValue(BaseModel):
    """One dimension value and the number of tasks that carry it."""

    model_config = ConfigDict(extra="forbid")

    value: str = Field(min_length=1)
    count: int = Field(ge=1)


class DistributionSection(BaseModel):
    """The counts of one dimension over a row set."""

    model_config = ConfigDict(extra="forbid")

    dimension: DistributionDimension
    label: str = Field(min_length=1)
    multi_valued: bool
    values: list[DistributionValue] = Field(default_factory=list)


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


def _distinct(values: Iterable[str]) -> list[str]:
    return list(dict.fromkeys(values))


def _split(row: TaskRow) -> list[str]:
    return [row.split]


def _subset(row: TaskRow) -> list[str]:
    return [row.subset]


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
# row carries a value for its dimension.
_DIMENSIONS: tuple[_Dimension, ...] = (
    _Dimension(DistributionDimension.SPLIT, "Split", False, _split),
    _Dimension(DistributionDimension.SUBSET, "Subset", False, _subset),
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


def _ordered_values(
    dimension: DistributionDimension, counts: Counter[str]
) -> list[DistributionValue]:
    """Order a section's values: numeric dimensions ascending, the rest by count."""

    if dimension in _NUMERIC:
        ordered = sorted(counts, key=int)
    else:
        ordered = sorted(counts, key=lambda value: (-counts[value], value))
    return [DistributionValue(value=value, count=counts[value]) for value in ordered]


def _section(
    rows: list[TaskRow], dimension: DistributionDimension
) -> DistributionSection | None:
    """Count one dimension, or return none when no row carries a value for it."""

    spec = _BY_DIMENSION[dimension]
    counts: Counter[str] = Counter()
    for row in rows:
        for value in spec.values(row):
            counts[value] += 1
    if not counts:
        return None
    return DistributionSection(
        dimension=spec.dimension,
        label=spec.label,
        multi_valued=spec.multi_valued,
        values=_ordered_values(dimension, counts),
    )


def _sections(
    rows: list[TaskRow], dimensions: Iterable[DistributionDimension]
) -> list[DistributionSection]:
    sections = (_section(rows, dimension) for dimension in dimensions)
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


def build_distribution(rows: Iterable[TaskRow]) -> TaskDistribution:
    """Count one input's whole task-row set along every dimension."""

    row_list = list(rows)
    return TaskDistribution(
        total=len(row_list),
        distinct_programs=len({row.program_id for row in row_list}),
        sections=_sections(row_list, _BY_DIMENSION),
        steps=_step_groups(row_list),
    )
