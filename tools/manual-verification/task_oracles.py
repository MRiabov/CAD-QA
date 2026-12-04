"""Load checked-in gold task oracles as dataset-browser rows.

A gold record has no rendered prompt and no split, so the row records its input
as ``gold``/``oracle`` and keeps the record itself for the detail panel. Gold
mode writes one thing: the reviewer's verdict. Accept and reject update the
record's verification block through the same helpers the CLI uses, and
``write_record`` replaces the JSON atomically.
"""

from __future__ import annotations

import datetime as dt
import hashlib
import json
import threading
from enum import StrEnum
from pathlib import Path

from pydantic import BaseModel, ConfigDict, Field
from task_operations import clue_kinds_of_oracle, operations_of_oracle
from task_oracle_runner import (
    accept_oracle,
    current_environment,
    load_oracles,
    reject_oracle,
    write_record,
)
from task_oracle_schema import (
    Answer,
    BoundingBox,
    Environment,
    Point3D,
    TaskOracle,
    ValueKind,
    render_answer_value,
)
from task_release import ClueReductionForm, DiagnosticEntry, TaskRow

GOLD_SPLIT = "gold"
GOLD_SUBSET = "oracle"

#: The record fields the dataset browser draws a gold scene from. A verdict
#: changes `verification`, which is not here, so accepting a record does not
#: invalidate the scene the reviewer just approved.
GOLD_SCENE_FIELDS = frozenset({"program", "task", "reference_sets", "clues", "answer"})


def oracle_scene_sha256(oracle: TaskOracle) -> str:
    """The cache identity of the record fields that determine its scene."""

    payload = oracle.model_dump(mode="json", include=set(GOLD_SCENE_FIELDS))
    canonical = json.dumps(payload, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


class GoldVerdict(StrEnum):
    """The two verdicts gold mode records on a record."""

    ACCEPT = "accept"
    REJECT = "reject"


class GoldVerdictRequest(BaseModel):
    """One POST /api/gold-verdict body."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1)
    verdict: GoldVerdict
    note: str | None = Field(default=None, max_length=2000)


class GoldStore:
    """Write accept and reject verdicts into the checked-in record JSON."""

    def __init__(
        self, directory: Path, reviewer: str, *, recursive: bool = False
    ) -> None:
        self.directory = directory
        self.reviewer = reviewer
        self._lock = threading.Lock()
        self._paths = {
            oracle.slug: path
            for path, oracle in load_oracles(directory, recursive=recursive)
        }
        self._environment: Environment | None = None

    def verdict(
        self,
        slug: str,
        verdict: GoldVerdict,
        note: str | None,
    ) -> TaskOracle:
        """Apply one verdict and return the record as written."""

        path = self._paths.get(slug)
        if path is None:
            raise KeyError(slug)
        with self._lock:
            # Re-read the file: another writer may have touched it since the
            # browser loaded its rows.
            oracle = TaskOracle.model_validate_json(path.read_text(encoding="utf-8"))
            at = dt.date.today().isoformat()
            match verdict:
                case GoldVerdict.ACCEPT:
                    if self._environment is None:
                        self._environment = current_environment()
                    accept_oracle(
                        oracle,
                        by=self.reviewer,
                        at=at,
                        environment=self._environment,
                    )
                case GoldVerdict.REJECT:
                    reject_oracle(
                        oracle,
                        by=self.reviewer,
                        at=at,
                        reason=note or "",
                    )
            write_record(path, oracle)
            return oracle


def _display_value(answer: Answer) -> str:
    """Render a point or box as coordinates; otherwise use the canonical text."""

    match answer.value_kind:
        case ValueKind.POINT:
            point = Point3D.model_validate(answer.value)
            return f"({point.x}, {point.y}, {point.z})"
        case ValueKind.BOUNDING_BOX:
            box = BoundingBox.model_validate(answer.value)
            return (
                f"({box.min.x}, {box.min.y}, {box.min.z})–"
                f"({box.max.x}, {box.max.y}, {box.max.z})"
            )
        case _:
            return render_answer_value(answer.value_kind, answer.value)


def _answer_text(oracle: TaskOracle) -> str:
    value = _display_value(oracle.answer)
    answer_unit = oracle.answer.unit
    # A structured answer is scored by exact JSON and carries no unit.
    if answer_unit is None:
        return value
    unit_name = answer_unit.value
    unit = "" if unit_name == "unitless" else unit_name.replace("_", " ")
    return f"{value} {unit}".strip()


def _preview(oracle: TaskOracle) -> str:
    return oracle.task.question


def _gold_query_line(oracle: TaskOracle) -> str:
    check = oracle.verification.gold_query
    parts = [check.status.value]
    if check.stdout is not None:
        parts.append(check.stdout)
    if check.checked_at is not None:
        parts.append(f"({check.checked_at})")
    return " ".join(parts)


def oracle_diagnostics(oracle: TaskOracle) -> tuple[DiagnosticEntry, ...]:
    return (
        DiagnosticEntry(label="record", value=oracle.slug),
        DiagnosticEntry(label="verification", value=oracle.verification.status.value),
        DiagnosticEntry(label="gold query", value=_gold_query_line(oracle)),
        DiagnosticEntry(
            label="target category", value=oracle.task.target_category.value
        ),
        DiagnosticEntry(
            label="possible answers", value=str(oracle.task.possible_answer_count)
        ),
        DiagnosticEntry(
            label="task reasoning steps",
            value=str(oracle.task.task_reasoning_step_count),
        ),
        DiagnosticEntry(
            label="answer format",
            value=f"{oracle.task.answer_format.value} ({oracle.task.answer_meaning.value})",
        ),
        DiagnosticEntry(label="scoring rule", value=oracle.answer.scoring_rule.value),
        DiagnosticEntry(
            label="clue types",
            value=", ".join(clue.value for clue in oracle.covers.clue_types) or "none",
        ),
    )


def oracle_row(oracle: TaskOracle) -> TaskRow:
    """One browser row from one gold record."""

    return TaskRow(
        task_id=oracle.slug,
        split=GOLD_SPLIT,
        subset=GOLD_SUBSET,
        target_category=oracle.task.target_category.value,
        answer_format=oracle.task.answer_format.value,
        answer_meaning=oracle.task.answer_meaning.value,
        answer=_answer_text(oracle),
        preview=_preview(oracle),
        task_reasoning_step_count=oracle.task.task_reasoning_step_count,
        program_id=oracle.program.program_id,
        program_sha256=oracle.program.program_sha256,
        program=oracle.program.text,
        prompt=None,
        clue_types=[clue.value for clue in oracle.covers.clue_types],
        clue_operations=operations_of_oracle(oracle),
        clue_reduction_form_profile=[
            ClueReductionForm(
                clue_type=clue.clue_type.value,
                clue_reduction_form=(
                    clue.clue_reduction_form.value
                    if clue.clue_reduction_form is not None
                    else None
                ),
            )
            for clue in oracle.clues
        ],
        clue_kinds=clue_kinds_of_oracle(oracle),
        geometry_required=oracle.task.geometry_required,
        possible_answer_count=oracle.task.possible_answer_count,
        state_scope=oracle.task.state_scope,
        choices=[],
        diagnostics=list(oracle_diagnostics(oracle)),
        oracle=oracle,
    )


def load_oracle_rows(directory: Path, *, recursive: bool = False) -> list[TaskRow]:
    """Read every ``*.json`` record in the gold-oracle directory."""

    if not directory.is_dir():
        raise SystemExit(f"oracle directory does not exist: {directory}")
    rows = [
        oracle_row(oracle) for _, oracle in load_oracles(directory, recursive=recursive)
    ]
    if not rows:
        raise SystemExit(f"{directory} has no oracle records")
    return rows
