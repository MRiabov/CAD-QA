"""The task-list filter set the dataset browser reads and applies.

One ``TaskFilter`` carries every review dimension as a typed value list. The
HTTP handler parses the query string into it, and ``TaskIndex`` applies it, so a
new filter dimension has one definition instead of a parameter on each method.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

from enum import StrEnum

from pydantic import BaseModel, ConfigDict, Field, model_validator
from task_release import RowReviewState


class BadRequest(ValueError):
    """A request parameter is outside its allowed form."""


class ClueMatch(StrEnum):
    """How a selection of clue types narrows the task list."""

    ANY = "any"
    ALL = "all"
    EXACT = "exact"


class TaskFilter(BaseModel):
    """The task-list filters, one value list per review dimension.

    Values inside one list are ORed and the lists are ANDed, so selecting two
    target categories widens the list while adding a step count narrows it. The
    clue-type list can instead require every selected clue type with
    ``clue_match=all`` or exactly the selected set with ``clue_match=exact``;
    the ``none`` value selects the rows with no clue. ``clue_kinds`` selects the
    exact clue-type–operation pairs a row carries. A
    numeric bound of zero means no bound. ``eval_traces`` is a presence switch over
    the configured evaluation runs: ``True`` selects the tasks one of them has
    an attempt for, ``runs`` keeps the rows one named run ran, and
    ``harnesses`` keeps the rows a run of one named mode ran.
    """

    model_config = ConfigDict(extra="forbid")

    search: str = Field(default="", max_length=500)
    splits: list[str] = Field(default_factory=list)
    subsets: list[str] = Field(default_factory=list)
    target_categories: list[str] = Field(default_factory=list)
    answer_meanings: list[str] = Field(default_factory=list)
    answer_formats: list[str] = Field(default_factory=list)
    clue_types: list[str] = Field(default_factory=list)
    clue_operations: list[str] = Field(default_factory=list)
    clue_kinds: list[str] = Field(default_factory=list)
    clue_predicates: list[str] = Field(default_factory=list)
    clue_match: ClueMatch = Field(default=ClueMatch.ANY)
    clue_count_min: int = Field(default=0, ge=0)
    clue_count_max: int = Field(default=0, ge=0)
    steps: list[int] = Field(default_factory=list)
    review_states: list[RowReviewState] = Field(default_factory=list)
    program_families: list[str] = Field(default_factory=list)
    geometry_required: bool | None = Field(default=None)
    eval_traces: bool | None = Field(default=None)
    runs: list[str] = Field(default_factory=list)
    harnesses: list[str] = Field(default_factory=list)
    possible_answer_min: int = Field(default=0, ge=0)
    possible_answer_max: int = Field(default=0, ge=0)
    state_scopes: list[str] = Field(default_factory=list)

    @model_validator(mode="after")
    def _bounds_are_ordered(self) -> TaskFilter:
        if (
            self.clue_count_min
            and self.clue_count_max
            and self.clue_count_min > self.clue_count_max
        ):
            raise ValueError("clue_count_min must not exceed clue_count_max")
        if (
            self.possible_answer_min
            and self.possible_answer_max
            and self.possible_answer_min > self.possible_answer_max
        ):
            raise ValueError("possible_answer_min must not exceed possible_answer_max")
        return self


def int_param(query: dict[str, list[str]], name: str, default: int) -> int:
    raw = query.get(name, [""])[0] or str(default)
    try:
        return int(raw)
    except ValueError as error:
        raise BadRequest(f"{name} must be an integer") from error


def int_list_param(query: dict[str, list[str]], name: str) -> list[int]:
    values: list[int] = []
    for raw in query.get(name, []):
        if not raw:
            continue
        try:
            values.append(int(raw))
        except ValueError as error:
            raise BadRequest(f"{name} must be an integer") from error
    return list(dict.fromkeys(values))


def str_param(query: dict[str, list[str]], name: str, default: str = "") -> str:
    return query.get(name, [default])[0] or default


def str_list_param(query: dict[str, list[str]], name: str) -> list[str]:
    return list(dict.fromkeys(value for value in query.get(name, []) if value))


def bool_param(query: dict[str, list[str]], name: str) -> bool | None:
    raw = str_param(query, name)
    match raw.lower():
        case "":
            return None
        case "true" | "yes" | "1":
            return True
        case "false" | "no" | "0":
            return False
    raise BadRequest(f"{name} must be true or false")


def filters_from_query(query: dict[str, list[str]]) -> TaskFilter:
    """Read one task-list filter set from an HTTP query string."""

    return TaskFilter(
        search=str_param(query, "search"),
        splits=str_list_param(query, "split"),
        subsets=str_list_param(query, "subset"),
        target_categories=str_list_param(query, "target_category"),
        answer_meanings=str_list_param(query, "answer_meaning"),
        answer_formats=str_list_param(query, "answer_format"),
        clue_types=str_list_param(query, "clue_type"),
        clue_operations=str_list_param(query, "clue_operation"),
        clue_kinds=str_list_param(query, "clue_kind"),
        clue_predicates=str_list_param(query, "clue_predicate"),
        clue_match=str_param(query, "clue_match", "any"),
        clue_count_min=int_param(query, "clue_count_min", 0),
        clue_count_max=int_param(query, "clue_count_max", 0),
        steps=int_list_param(query, "step"),
        review_states=str_list_param(query, "review_state"),
        program_families=str_list_param(query, "program_family"),
        geometry_required=bool_param(query, "geometry_required"),
        eval_traces=bool_param(query, "eval_traces"),
        runs=str_list_param(query, "run"),
        harnesses=str_list_param(query, "harness"),
        possible_answer_min=int_param(query, "possible_answer_min", 0),
        possible_answer_max=int_param(query, "possible_answer_max", 0),
        state_scopes=str_list_param(query, "state_scope"),
    )
