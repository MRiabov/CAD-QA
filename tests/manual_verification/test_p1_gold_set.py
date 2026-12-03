"""Tests for the P1 design gold set.

The P1 records live under ``task-construction/p1/`` because the P1 constructor
is unbuilt. These tests pin the review artifact: every record validates, every
gold query is recorded as passed, and the P1-only record shapes the matrix
relies on are present.
"""

from __future__ import annotations

import importlib.util
import sys
from pathlib import Path

import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from task_oracle_runner import load_oracles, run_gold_queries
from task_oracle_schema import (
    AnswerFormat,
    AnswerMeaning,
    ClueReductionForm,
    GoldQueryStatus,
    NamedRelationCheck,
    RankParameter,
    ShortcutVerdict,
    VerificationStatus,
)
from task_oracles import load_oracle_rows

P1 = (
    Path(__file__).resolve().parents[2]
    / "docs"
    / "dataset"
    / "implementation"
    / "pipeline"
    / "testing"
    / "oracles"
    / "task-construction"
    / "p1"
)

EXPECTED_SLUGS = {
    "feature-largest-removed-volume",
    "feature-cutblind-provenance",
    "feature-circular-cadquery-profile-provenance",
    "feature-clipped-largest-removed-volume",
    "feature-clipped-cutblind-provenance",
    "feature-clipped-circle-cadquery-profile-provenance",
    "face-second-largest-area",
    "face-rank-by-area",
    "face-rank-by-area-two-clue",
    "face-adjacent-to-largest",
    "face-named-set-nearest-step-6",
    "face-named-set-nearest-step-7",
    "stacked-vertex-position-step-7",
    "cadquery-workplane-state",
    "cadquery-workplane-frame",
    "intermediate-state-volume",
    "cadquery-selector-result-count",
    "cadquery-selector-result-chained-count",
    "cadquery-selector-result-count-pocketed-box",
    "intermediate-state-volume-after-cut",
    "path-segment-length",
    "stacked-vertex-position-step-9",
}


def _records():
    return {oracle.slug: oracle for _, oracle in load_oracles(P1)}


def test_recursive_loader_adds_the_p1_set_to_the_parent() -> None:
    parent = P1.parent
    default_slugs = {oracle.slug for _, oracle in load_oracles(parent)}
    combined_slugs = {oracle.slug for _, oracle in load_oracles(parent, recursive=True)}

    assert EXPECTED_SLUGS.isdisjoint(default_slugs)
    assert EXPECTED_SLUGS <= combined_slugs


def test_every_p1_record_is_present_and_reviewable() -> None:
    records = _records()

    assert set(records) == EXPECTED_SLUGS
    for slug, oracle in records.items():
        # The owner review changes the status and may record a rejection; the
        # test pins the artifact, not the verdict.
        assert oracle.verification.status in {
            VerificationStatus.PROPOSED,
            VerificationStatus.VERIFIED,
            VerificationStatus.STALE,
        }, slug
        assert oracle.verification.gold_query.status == GoldQueryStatus.PASSED, slug


def test_every_current_p1_record_passes_the_shortcut_floor() -> None:
    """R-5 is a P1 gate, so a current P1 gold cannot be a shortcut.

    A current record states its answer dependency verdict. A shape-required
    record must pass the floor: the dependency chain holds at least three
    operations or a topology dependency. A non-shape record is not applicable.
    Rejected and stale records keep their verdict as review history.
    """

    for slug, oracle in _records().items():
        if (
            oracle.verification.rejection is not None
            or oracle.verification.status == VerificationStatus.STALE
        ):
            continue
        verdict = oracle.shortcut_resistance
        assert verdict is not None, slug
        if oracle.task.geometry_required:
            assert verdict.verdict == ShortcutVerdict.PASS, slug
            assert (
                verdict.dependency_operation_count >= 3 or verdict.topology_dependency
            ), slug
        else:
            assert verdict.verdict == ShortcutVerdict.NOT_APPLICABLE, slug


def test_stale_selector_record_names_its_replacements() -> None:
    oracle = _records()["cadquery-selector-result-count"]

    assert oracle.verification.status == VerificationStatus.STALE
    assert oracle.shortcut_resistance is not None
    assert oracle.shortcut_resistance.verdict == ShortcutVerdict.FAIL
    notes = " ".join(oracle.notes)
    assert "cadquery-selector-result-count-pocketed-box" in notes
    assert "cadquery-selector-result-chained-count" in notes


def test_rejected_feature_records_name_their_replacements() -> None:
    records = _records()
    replacements = {
        "feature-largest-removed-volume": "feature-clipped-largest-removed-volume",
        "feature-cutblind-provenance": "feature-clipped-cutblind-provenance",
        "feature-circular-cadquery-profile-provenance": (
            "feature-clipped-circle-cadquery-profile-provenance"
        ),
    }

    for slug, replacement in replacements.items():
        oracle = records[slug]
        assert oracle.verification.rejection is not None, slug
        assert replacement in " ".join(oracle.notes), slug
        assert records[replacement].verification.rejection is None, replacement


def test_every_p1_gold_query_matches_its_recorded_stdout() -> None:
    if importlib.util.find_spec("cadquery") is None:
        pytest.skip("CadQuery is not installed")

    records = [oracle for _, oracle in load_oracles(P1)]
    runs = run_gold_queries(records)
    assert len(runs) == len(records)
    for oracle, run in zip(records, runs, strict=True):
        assert run.error is None, f"{oracle.slug}: {run.error}"
        assert run.stdout == oracle.gold_query.expected_stdout, oracle.slug


def test_named_set_records_carry_a_declared_set_and_a_reader() -> None:
    records = _records()

    for slug, expected_steps in (("face-named-set-nearest-step-6", 6),):
        oracle = records[slug]
        assert oracle.task.task_reasoning_step_count == expected_steps
        assert len(oracle.reference_sets) == 1
        reference_set = oracle.reference_sets[0]
        assert reference_set.label == "R1"
        assert reference_set.category.value == "face"
        assert reference_set.clue_orders == sorted(reference_set.clue_orders)
        readers = [
            clue
            for clue in oracle.clues
            if clue.clue_reduction_form == ClueReductionForm.NAMED_REFERENCE_SET
        ]
        assert len(readers) == 1
        assert readers[0].subject.subject_kind == "target"
        set_clues = [
            clue
            for clue in oracle.clues
            if clue.subject.subject_kind == "reference_set"
        ]
        assert len(set_clues) == len(reference_set.clue_orders)


def test_aggregated_reference_is_a_relation_clue() -> None:
    oracle = _records()["face-adjacent-to-largest"]

    assert oracle.task.task_reasoning_step_count == 5
    assert oracle.covers.clue_reduction_forms == [ClueReductionForm.AGGREGATED]
    (aggregated,) = [
        clue
        for clue in oracle.clues
        if clue.clue_reduction_form == ClueReductionForm.AGGREGATED
    ]
    assert aggregated.check.predicate_kind == "relation"
    assert aggregated.check.object.filters["aggregation"] == "max"


def test_rank_answer_carries_the_declared_order() -> None:
    oracle = _records()["face-rank-by-area"]

    assert oracle.task.answer_meaning == AnswerMeaning.RANK
    assert oracle.task.answer_format == AnswerFormat.INTEGER
    assert isinstance(oracle.answer.parameter, RankParameter)
    assert oracle.answer.parameter.measurement == "area"
    assert oracle.answer.parameter.direction == "largest"


def test_workplane_state_is_a_structured_answer() -> None:
    oracle = _records()["cadquery-workplane-frame"]

    assert oracle.task.target_category.value == "cadquery_workplane"
    assert oracle.task.answer_meaning == AnswerMeaning.CADQUERY_WORKPLANE_STATE
    assert oracle.task.answer_format == AnswerFormat.STRUCTURED
    assert oracle.task.geometry_required is False
    assert isinstance(oracle.answer.value, dict)
    assert set(oracle.answer.value) == {"origin", "x_direction", "normal"}
    for component in ("origin", "x direction", "normal"):
        assert component in oracle.task.question
    assert oracle.task.convention_note is not None
    assert "local +x axis" in oracle.task.convention_note


def test_vertex_record_carries_the_seam_convention_note() -> None:
    oracle = _records()["stacked-vertex-position-step-7"]

    assert oracle.task.target_category.value == "vertex"
    assert oracle.task.convention_note is not None
    assert oracle.task.convention_note.startswith(
        "Assume a seam that a curved surface uses to close on itself is not a vertex"
    )


def test_chained_cadquery_selector_result_uses_a_selected_by_clue() -> None:
    oracle = _records()["cadquery-selector-result-chained-count"]

    assert oracle.task.target_category.value == "cadquery_selector_result"
    assert oracle.task.possible_answer_count == 2
    assert oracle.task.task_reasoning_step_count == 3
    (clue,) = oracle.clues
    assert isinstance(clue.check, NamedRelationCheck)
    assert clue.check.relation_type.value == "selected_by"
    assert clue.check.direction.value == "object_to_subject"
    assert clue.check.object.category.value == "edge"
    assert clue.narrows.before == 2
    assert clue.narrows.after == 1
    assert oracle.answer.value == 2


def test_intermediate_state_names_its_operation() -> None:
    oracle = _records()["intermediate-state-volume-after-cut"]

    assert oracle.verification.rejection is None
    assert oracle.task.target_category.value == "solid_state"
    assert oracle.task.state_scope == "intermediate"
    assert oracle.task.state_operation is not None
    assert oracle.task.state_operation.category.value == "operation"
    assert oracle.task.state_operation.filters["method"] == "cutBlind"


def test_p1_records_map_to_browser_rows() -> None:
    rows = {row.task_id: row for row in load_oracle_rows(P1)}

    assert set(rows) == EXPECTED_SLUGS
    named = rows["face-named-set-nearest-step-7"]
    assert named.oracle is not None
    assert named.oracle.reference_sets[0].label == "R1"
    assert named.oracle.reference_sets[0].clue_orders == [1, 2]
    cadquery_workplane_row = rows["cadquery-workplane-frame"]
    assert cadquery_workplane_row.answer_format == "structured"
