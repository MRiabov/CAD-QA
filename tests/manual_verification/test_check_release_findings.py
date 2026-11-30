"""Tests that the release-findings checks compute the numbers they report.

The tool is a manual-verification devtool; these tests pin its arithmetic, so a
finding cannot read `clear` because the check itself broke.
"""

from __future__ import annotations

import sys
from decimal import Decimal
from pathlib import Path
from typing import Any

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from check_release_findings import (
    ReleaseTask,
    Status,
    count_clue_findings,
    expected_tolerance,
    label_findings,
    option_findings,
    scientific_notation,
    tolerance_findings,
)


def make_task(
    *,
    task_id: str = "cadqatask:0",
    answer_format: str = "number",
    number: str | None = "1",
    label: str | None = None,
    tolerance: str | None = "0.0005",
    choices: list[tuple[str, str]] | None = None,
    prompt: str = "```python\nresult = 1\n```\n\nWhat is it?\n",
) -> ReleaseTask:
    gold: dict[str, Any] = {"kind": "number", "number_text": number}
    if label is not None:
        gold = {"kind": "label", "label": label}
    row: dict[str, Any] = {
        "task_id": task_id,
        "split": "train",
        "subset": "main",
        "prompt": prompt,
        "program_id": "cadqaprog:0",
        "task_reasoning_step_count": 2,
        "target_category": "edge",
        "answer_format": answer_format,
        "answer_meaning": "length",
        "clue_types": [],
        "choices": [
            {"label": position, "candidate": text} for position, text in (choices or [])
        ],
        "gold_answer": gold,
        "tolerance": {"value_text": tolerance} if tolerance is not None else None,
        "answer_evidence": {"answer_equivalent_count": 1, "evidence_refs": []},
    }
    return ReleaseTask.from_row(row)


def test_tolerance_is_half_a_unit_at_the_stated_precision() -> None:
    assert expected_tolerance(2.0) == Decimal("0.0005")
    assert expected_tolerance(10.0) == Decimal("0.005")
    assert expected_tolerance(889.3) == Decimal("0.05")
    assert expected_tolerance(1e4) == Decimal(5)
    assert expected_tolerance(0.01234) == Decimal("0.000005")
    assert expected_tolerance(0.0) == Decimal(0)


def test_tolerance_rounds_before_it_reads_the_place() -> None:
    # 9999.9 rounds to four significant figures as 1.000e4, so its last stated
    # place is the tens digit, not the units digit of the stored value.
    assert expected_tolerance(9999.9) == Decimal(5)


def test_scientific_notation_ignores_plain_decimal_text() -> None:
    assert scientific_notation("lies between -1 and 1e-09.")
    assert scientific_notation("greater than 2.238e+04")
    assert not scientific_notation("greater than 22380")
    assert not scientific_notation("centroid X coordinate is 1.5")
    assert not scientific_notation("the edge at 9e4 is not a number form we emit")


def test_tolerance_findings_flag_a_half_unit_answer() -> None:
    loose = make_task(number="1", tolerance="0.5")
    finding = tolerance_findings([loose])
    assert finding.status is Status.OPEN
    assert "50.0%" in finding.detail


def test_tolerance_findings_clear_a_stated_precision_answer() -> None:
    tight = make_task(number="2", tolerance="0.0005")
    finding = tolerance_findings([tight])
    assert finding.status is Status.CLEAR
    assert "0 rows above" in finding.detail


def test_label_findings_flag_a_last_option_bias() -> None:
    choices = [("A", "x"), ("B", "y"), ("C", "z"), ("D", "w"), ("E", "v")]
    biased = [
        make_task(
            task_id=f"cadqatask:{index}",
            answer_format="multiple_choice",
            tolerance=None,
            choices=choices,
            label="E",
        )
        for index in range(40)
    ]
    assert label_findings(biased).status is Status.OPEN


def test_label_findings_clear_a_uniform_distribution() -> None:
    choices = [("A", "x"), ("B", "y"), ("C", "z"), ("D", "w"), ("E", "v")]
    labels = ["A", "B", "C", "D", "E"]
    uniform = [
        make_task(
            task_id=f"cadqatask:{index}",
            answer_format="multiple_choice",
            tolerance=None,
            choices=choices,
            label=labels[index % len(labels)],
        )
        for index in range(40)
    ]
    assert label_findings(uniform).status is Status.CLEAR


def test_option_findings_flag_repeated_target_nouns() -> None:
    text = "the edge whose length is 1 and the edge whose length is 2 and the edge whose length is 3"
    task = make_task(
        answer_format="multiple_choice",
        tolerance=None,
        choices=[("A", text)],
        label="A",
    )
    finding = option_findings([task])
    assert finding.status is Status.OPEN
    assert "1 rows repeat" in finding.detail


def test_option_findings_clear_a_short_option() -> None:
    task = make_task(
        answer_format="multiple_choice",
        tolerance=None,
        choices=[("A", "the planar face")],
        label="A",
    )
    assert option_findings([task]).status is Status.CLEAR


def test_count_clue_findings_flag_a_count_condition() -> None:
    prompt = (
        "```python\nresult = 1\n```\n\n"
        "What is the midpoint of the target edge?\n\n"
        "1. The target edge is an edge of a face whose vertex count is greater than 4.5.\n"
    )
    task = make_task(prompt=prompt)
    finding = count_clue_findings([task])
    assert finding.status is Status.OPEN
    assert "1 prompts" in finding.detail
    assert finding.examples == ["cadqatask:0"]


def test_count_clue_findings_clear_a_count_answer() -> None:
    prompt = (
        "```python\nresult = 1\n```\n\n"
        "What is the number of faces of the target solid state?\n"
    )
    finding = count_clue_findings([make_task(prompt=prompt)])
    assert finding.status is Status.CLEAR
    assert "0 prompts" in finding.detail


def test_a_release_with_no_multiple_choice_is_clear() -> None:
    task = make_task()
    assert option_findings([task]).status is Status.CLEAR
    assert label_findings([task]).status is Status.CLEAR
