"""Tests for the balance-policy subset the Distribution view reads."""

from __future__ import annotations

import sys
from pathlib import Path

import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from task_balance_policy import load_balance_policy

P1_POLICY = (
    Path(__file__).resolve().parents[2] / "generator" / "config" / "p1" / "balance.yaml"
)


def test_loads_the_release_bounds_and_operation_targets(tmp_path: Path) -> None:
    path = tmp_path / "balance.yaml"
    path.write_text(
        """\
version: 1
release:
  splits: {train: 0.7, validation: 0.15, test: 0.15}
  share_tolerance: 0.01
  built_shape_min_share: 0.95
dimensions:
  answer_format:
    min: 0.05
    max: 0.25
  operation:
    values:
      area: {target: 0.6}
      length: {target: 0.3}
  clue_reduction_form:
    target: equal
unmodelled: 7
""",
        encoding="utf-8",
    )

    policy = load_balance_policy(path)

    assert policy.release.splits["train"] == pytest.approx(0.7)
    assert policy.release.share_tolerance == pytest.approx(0.01)
    assert policy.release.built_shape_min_share == pytest.approx(0.95)
    assert policy.dimensions["answer_format"].minimum_of("number") == pytest.approx(
        0.05
    )
    assert policy.dimensions["answer_format"].maximum == pytest.approx(0.25)
    assert policy.operation_targets() == {"area": 0.6, "length": 0.3}
    # `equal` is not a numeric target, so it never becomes a floor.
    assert policy.dimensions["clue_reduction_form"].target_of("anything") is None


def test_a_value_override_wins_over_the_dimension_bound(tmp_path: Path) -> None:
    path = tmp_path / "balance.yaml"
    path.write_text(
        """\
version: 1
dimensions:
  answer_format:
    min: 0.05
    values:
      bounding_box: {min: 0.10, target: 0.20}
""",
        encoding="utf-8",
    )

    policy = load_balance_policy(path)
    answer_format = policy.dimensions["answer_format"]

    assert answer_format.minimum_of("bounding_box") == pytest.approx(0.10)
    assert answer_format.target_of("bounding_box") == pytest.approx(0.20)
    assert answer_format.minimum_of("number") == pytest.approx(0.05)


def test_reads_the_committed_p1_policy() -> None:
    policy = load_balance_policy(P1_POLICY)

    assert set(policy.release.splits) == {"train", "validation", "test"}
    assert policy.release.built_shape_min_share > 0.0
    assert len(policy.operation_targets()) >= 9
    assert policy.dimensions["answer_format"].minimum_of("number") == pytest.approx(
        0.05
    )
