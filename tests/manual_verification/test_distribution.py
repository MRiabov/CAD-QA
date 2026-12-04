"""Tests for the whole-input task distribution over the browser's rows."""

from __future__ import annotations

import sys
from pathlib import Path

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import get_json, serve, write_release, write_support_table
from dataset_browser import TaskIndex
from task_balance_policy import BalancePolicy
from task_distribution import (
    DistributionDimension,
    DistributionFlag,
    DistributionSection,
    TaskDistribution,
    build_distribution,
)
from task_release import TaskRow, load_release_rows
from task_support import load_support_table

TASKS = (
    ("cadqatask:a", "train", "edge", "length", "q1", "1"),
    ("cadqatask:b", "train", "face", "area", "q2", "2"),
    ("cadqatask:c", "test", "face", "area", "q3", "3"),
    ("cadqatask:d", "test", "vertex", "count", "q4", "4"),
    ("cadqatask:e", "train", "edge", "length", "q5", "5"),
)
CLUES = [
    ["property"],
    ["property", "comparison"],
    ["relation"],
    [],
    ["property"],
]
STEPS = [1, 1, 2, 7, 7]
FAMILIES = ["f1", "f1", "f2", "f2", "f2"]
GEOMETRY = [True, True, False, True, False]


def rows_for(tmp_path: Path) -> list[TaskRow]:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS,
        clue_types=CLUES,
        steps=STEPS,
        families=FAMILIES,
        geometry_required=GEOMETRY,
    )
    return load_release_rows(table)


def values_of(section: DistributionSection) -> list[tuple[str, int]]:
    return [(value.value, value.count) for value in section.values]


def sections_by_dimension(
    distribution: TaskDistribution,
) -> dict[DistributionDimension, DistributionSection]:
    return {section.dimension: section for section in distribution.sections}


def test_distribution_counts_every_dimension_once_per_task(tmp_path: Path) -> None:
    distribution = build_distribution(rows_for(tmp_path))

    assert distribution.total == 5
    assert distribution.distinct_programs == 1
    sections = sections_by_dimension(distribution)
    # Clue operations come from the 03b definitions, which this input has none
    # of, so that section is absent rather than empty.
    assert list(sections) == [
        DistributionDimension.SPLIT,
        DistributionDimension.STEP,
        DistributionDimension.CLUE_TYPE,
        DistributionDimension.ANSWER_MEANING,
        DistributionDimension.ANSWER_FORMAT,
        DistributionDimension.TARGET_CATEGORY,
        DistributionDimension.PROGRAM_FAMILY,
        DistributionDimension.GEOMETRY_REQUIRED,
    ]
    assert values_of(sections[DistributionDimension.SPLIT]) == [
        ("train", 3),
        ("test", 2),
    ]
    assert values_of(sections[DistributionDimension.STEP]) == [
        ("1", 2),
        ("2", 1),
        ("7", 2),
    ]
    assert values_of(sections[DistributionDimension.TARGET_CATEGORY]) == [
        ("edge", 2),
        ("face", 2),
        ("vertex", 1),
    ]
    assert values_of(sections[DistributionDimension.ANSWER_MEANING]) == [
        ("area", 2),
        ("length", 2),
        ("count", 1),
    ]
    assert values_of(sections[DistributionDimension.PROGRAM_FAMILY]) == [
        ("f2", 3),
        ("f1", 2),
    ]
    assert values_of(sections[DistributionDimension.GEOMETRY_REQUIRED]) == [
        ("yes", 3),
        ("no", 2),
    ]
    # Every single-valued section sums to the task count.
    assert (
        sum(value.count for value in sections[DistributionDimension.SPLIT].values) == 5
    )
    assert sections[DistributionDimension.ANSWER_MEANING].multi_valued is False


def test_distribution_counts_a_multi_clue_task_in_each_clue_type(
    tmp_path: Path,
) -> None:
    distribution = build_distribution(rows_for(tmp_path))
    sections = sections_by_dimension(distribution)
    clue_types = sections[DistributionDimension.CLUE_TYPE]

    assert clue_types.multi_valued is True
    # Task b carries both property and comparison, and task d carries no clue.
    assert values_of(clue_types) == [
        ("property", 3),
        ("comparison", 1),
        ("none", 1),
        ("relation", 1),
    ]
    assert sum(value.count for value in clue_types.values) == 6


def test_distribution_repeats_the_review_dimensions_at_each_step(
    tmp_path: Path,
) -> None:
    distribution = build_distribution(rows_for(tmp_path))

    assert [(group.step, group.task_count) for group in distribution.steps] == [
        (1, 2),
        (2, 1),
        (7, 2),
    ]
    step_one = distribution.steps[0]
    assert [item.dimension for item in step_one.sections] == [
        DistributionDimension.CLUE_TYPE,
        DistributionDimension.ANSWER_MEANING,
        DistributionDimension.ANSWER_FORMAT,
        DistributionDimension.TARGET_CATEGORY,
    ]
    assert values_of(step_one.sections[0]) == [("property", 2), ("comparison", 1)]
    assert values_of(step_one.sections[3]) == [("edge", 1), ("face", 1)]
    step_seven = distribution.steps[2]
    assert values_of(step_seven.sections[0]) == [("none", 1), ("property", 1)]


def test_distribution_drops_an_optional_dimension_no_row_carries(
    tmp_path: Path,
) -> None:
    rows = rows_for(tmp_path)
    for row in rows:
        row.program_family = None
        row.geometry_required = None
        row.state_scope = None
        row.possible_answer_count = None

    distribution = build_distribution(rows)
    dimensions = {section.dimension for section in distribution.sections}

    assert DistributionDimension.PROGRAM_FAMILY not in dimensions
    assert DistributionDimension.GEOMETRY_REQUIRED not in dimensions
    assert DistributionDimension.STATE_SCOPE not in dimensions
    assert DistributionDimension.POSSIBLE_ANSWER_COUNT not in dimensions


def test_distribution_counts_optional_gold_dimensions(tmp_path: Path) -> None:
    rows = rows_for(tmp_path)
    possible_answers = [1, 2, 2, 10, 10]
    for index, row in enumerate(rows):
        row.program_family = None
        row.state_scope = "final_solid" if index % 2 == 0 else "intermediate"
        row.possible_answer_count = possible_answers[index]
        row.clue_operations = ["area", "length"][: index % 3]

    distribution = build_distribution(rows)
    sections = sections_by_dimension(distribution)

    assert DistributionDimension.PROGRAM_FAMILY not in sections
    assert values_of(sections[DistributionDimension.STATE_SCOPE]) == [
        ("final_solid", 3),
        ("intermediate", 2),
    ]
    # Numeric dimensions order by number, so ten follows two.
    assert values_of(sections[DistributionDimension.POSSIBLE_ANSWER_COUNT]) == [
        ("1", 1),
        ("2", 2),
        ("10", 2),
    ]
    assert values_of(sections[DistributionDimension.CLUE_OPERATION]) == [
        ("area", 3),
        ("length", 1),
    ]


def test_api_serves_the_whole_input_distribution(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS,
        clue_types=CLUES,
        steps=STEPS,
        families=FAMILIES,
        geometry_required=GEOMETRY,
    )
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")

    with serve(index) as origin:
        payload = get_json(f"{origin}/api/distribution")

    assert payload["total"] == 5
    assert payload["distinct_programs"] == 1
    dimensions = [section["dimension"] for section in payload["sections"]]
    assert dimensions[2] == "clue_type"
    assert payload["steps"][0]["step"] == 1
    assert payload["steps"][0]["task_count"] == 2
    assert payload["steps"][0]["sections"][0]["values"][0] == {
        "value": "property",
        "count": 2,
        "expected": False,
        "flag": None,
        "bound": None,
        "target": None,
    }


def test_distribution_is_always_available_without_a_support_table(
    tmp_path: Path,
) -> None:
    table = tmp_path / "release.parquet"
    write_release(table, tasks=TASKS, clue_types=CLUES, steps=STEPS)
    index = TaskIndex(load_release_rows(table), tmp_path / "cache", "release")

    # The review coverage matrix needs the support table; the distribution
    # reads only the task rows and stays available.
    assert index.coverage().available is False
    assert index.distribution().total == 5


def test_distribution_marks_a_supported_answer_format_the_input_lacks(
    tmp_path: Path,
) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS,
        clue_types=CLUES,
        steps=STEPS,
        families=FAMILIES,
        geometry_required=GEOMETRY,
        answer_formats=["number"] * len(TASKS),
    )
    support_path = tmp_path / "support.parquet"
    write_support_table(
        support_path,
        [
            ("answer_format", "number", 1, True),
            ("answer_format", "bounding_box", 1, True),
            ("answer_format", "bounding_box", 2, True),
        ],
    )

    distribution = build_distribution(
        load_release_rows(table),
        support=load_support_table(support_path),
    )
    section = sections_by_dimension(distribution)[DistributionDimension.ANSWER_FORMAT]
    values = {value.value: value for value in section.values}

    assert values["bounding_box"].count == 0
    assert values["bounding_box"].expected is True
    assert values["bounding_box"].flag is DistributionFlag.MISSING
    assert values["number"].count == 5
    assert values["number"].flag is None
    # A flagged value leads the section, so a gap is not buried at the bottom.
    assert section.values[0].value == "bounding_box"
    assert section.flagged_count == 1
    assert distribution.flagged_count == 1
    assert distribution.expected_basis == "support table"


def test_distribution_flags_an_answer_format_below_the_policy_floor(
    tmp_path: Path,
) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS,
        clue_types=CLUES,
        steps=STEPS,
        families=FAMILIES,
        geometry_required=GEOMETRY,
        answer_formats=["number", "number", "number", "number", "bounding_box"],
    )
    support_path = tmp_path / "support.parquet"
    write_support_table(
        support_path,
        [
            ("answer_format", "number", 1, True),
            ("answer_format", "bounding_box", 1, True),
        ],
    )
    balance = BalancePolicy.model_validate(
        {"version": 1, "dimensions": {"answer_format": {"min": 0.25}}}
    )

    distribution = build_distribution(
        load_release_rows(table),
        support=load_support_table(support_path),
        balance=balance,
    )
    section = sections_by_dimension(distribution)[DistributionDimension.ANSWER_FORMAT]
    values = {value.value: value for value in section.values}

    assert values["bounding_box"].count == 1
    assert values["bounding_box"].flag is DistributionFlag.BELOW_MINIMUM
    assert values["bounding_box"].bound == 0.25
    assert values["number"].flag is None
    assert distribution.expected_basis == "support table and balance policy"


def test_distribution_marks_a_targeted_clue_operation_the_input_lacks(
    tmp_path: Path,
) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS,
        clue_types=CLUES,
        clue_operations=[["area"], ["area"], ["length"], [], []],
        steps=STEPS,
    )
    balance = BalancePolicy.model_validate(
        {
            "version": 1,
            "dimensions": {
                "operation": {
                    "values": {
                        "area": {"target": 0.5},
                        "length": {"target": 0.5},
                        "centroid": {"target": 0.1},
                    }
                }
            },
        }
    )

    distribution = build_distribution(load_release_rows(table), balance=balance)
    section = sections_by_dimension(distribution)[DistributionDimension.CLUE_OPERATION]
    values = {value.value: value for value in section.values}

    assert values["centroid"].count == 0
    assert values["centroid"].expected is True
    assert values["centroid"].flag is DistributionFlag.MISSING
    assert values["area"].count == 2
    # The operation share total is the section's occurrences, not the task count.
    assert section.share_total == 3
    assert distribution.expected_basis == "balance policy"


def operation_rows(tmp_path: Path, clue_operations: list[list[str]]) -> list[TaskRow]:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS,
        clue_types=CLUES,
        clue_operations=clue_operations,
        steps=STEPS,
    )
    return load_release_rows(table)


def operation_balance() -> BalancePolicy:
    return BalancePolicy.model_validate(
        {
            "version": 1,
            "dimensions": {
                "operation": {
                    "values": {
                        "area": {"target": 0.8},
                        "length": {"target": 0.2},
                    }
                }
            },
        }
    )


def test_distribution_accepts_a_clue_operation_inside_the_acceptable_range(
    tmp_path: Path,
) -> None:
    # area is 3/5 = 60% = 0.75t, inside 0.5t..2t; length is 2/5 = 40% = 2t.
    rows = operation_rows(
        tmp_path,
        [["area"], ["area"], ["area"], ["length"], ["length"]],
    )

    distribution = build_distribution(rows, balance=operation_balance())
    section = sections_by_dimension(distribution)[DistributionDimension.CLUE_OPERATION]
    values = {value.value: value for value in section.values}

    assert values["area"].count == 3
    assert values["area"].flag is None
    assert values["length"].count == 2
    assert values["length"].flag is None


def test_distribution_flags_a_clue_operation_below_the_acceptable_range(
    tmp_path: Path,
) -> None:
    # area is 1/5 = 20% = 0.25t, under the 0.5t floor; length is 4/5 = 2t.
    rows = operation_rows(
        tmp_path,
        [["area"], ["length"], ["length"], ["length"], ["length"]],
    )

    distribution = build_distribution(rows, balance=operation_balance())
    section = sections_by_dimension(distribution)[DistributionDimension.CLUE_OPERATION]
    values = {value.value: value for value in section.values}

    assert values["area"].count == 1
    assert values["area"].flag is DistributionFlag.BELOW_TARGET
    assert values["area"].bound == 0.4
    assert values["area"].target == 0.8
    assert values["length"].flag is None


def test_distribution_marks_a_missing_split_and_a_split_below_target(
    tmp_path: Path,
) -> None:
    balance = BalancePolicy.model_validate(
        {
            "version": 1,
            "release": {
                "splits": {"train": 0.7, "validation": 0.15, "test": 0.15},
                "share_tolerance": 0.01,
            },
        }
    )

    distribution = build_distribution(rows_for(tmp_path), balance=balance)
    section = sections_by_dimension(distribution)[DistributionDimension.SPLIT]
    values = {value.value: value for value in section.values}

    assert values["validation"].count == 0
    assert values["validation"].flag is DistributionFlag.MISSING
    assert values["train"].count == 3
    assert values["train"].flag is DistributionFlag.BELOW_TARGET
    assert values["test"].flag is None


def test_dev_sample_split_is_counts_only(tmp_path: Path) -> None:
    balance = BalancePolicy.model_validate(
        {
            "version": 1,
            "release": {
                "splits": {"train": 0.7, "validation": 0.15, "test": 0.15},
                "share_tolerance": 0.01,
            },
        }
    )

    distribution = build_distribution(
        rows_for(tmp_path), balance=balance, run_mode="dev_sample"
    )
    section = sections_by_dimension(distribution)[DistributionDimension.SPLIT]
    values = {value.value: value for value in section.values}

    # The Split task target is a release composition check; the dev-sample checks
    # policy reports it, so the view does not add a missing or below value.
    assert set(values) == {"train", "test"}
    assert all(value.flag is None for value in values.values())


def test_distribution_does_not_flag_without_expected_basis(
    tmp_path: Path,
) -> None:
    distribution = build_distribution(rows_for(tmp_path))

    assert distribution.flagged_count == 0
    assert distribution.expected_basis is None
    assert all(
        value.flag is None
        for section in distribution.sections
        for value in section.values
    )


def test_api_serves_the_distribution_gaps(tmp_path: Path) -> None:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=TASKS,
        clue_types=CLUES,
        steps=STEPS,
        families=FAMILIES,
        geometry_required=GEOMETRY,
        answer_formats=["number"] * len(TASKS),
    )
    support_path = tmp_path / "support.parquet"
    write_support_table(
        support_path,
        [
            ("answer_format", "number", 1, True),
            ("answer_format", "bounding_box", 1, True),
        ],
    )
    balance = BalancePolicy.model_validate(
        {"version": 1, "dimensions": {"answer_format": {"min": 0.25}}}
    )
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        support=load_support_table(support_path),
        balance=balance,
        balance_path="generator/config/p1/balance.yaml",
    )

    with serve(index) as origin:
        payload = get_json(f"{origin}/api/distribution")

    assert payload["flagged_count"] == 1
    assert payload["expected_basis"] == "support table and balance policy"
    assert payload["policy_path"] == "generator/config/p1/balance.yaml"
    section = next(
        item for item in payload["sections"] if item["dimension"] == "answer_format"
    )
    missing = next(
        item for item in section["values"] if item["value"] == "bounding_box"
    )
    assert missing == {
        "value": "bounding_box",
        "count": 0,
        "expected": True,
        "flag": "missing",
        "bound": None,
        "target": None,
    }
