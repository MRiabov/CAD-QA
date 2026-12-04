"""Release-table types and CadQuery execution for the dataset browser.

The browser reads the documented release columns, extracts the program from the
prompt's Python fence, and executes it to tessellate the final solid state. The
row type the browser indexes is shared with the gold-oracle input in
``task_oracles.py``; a gold record has no prompt, so its ``prompt`` is null and
its ``oracle`` is the record. This module imports CadQuery lazily, so the typed
models and the HTTP API load without the CAD kernel.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import json
import os
import re
import threading
import traceback
from datetime import UTC, datetime
from enum import StrEnum
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field
from task_bindings import definition_part_paths
from task_oracle_schema import TaskOracle

PYTHON_FENCE = re.compile(r"```python\n(?P<code>.*?)\n```", re.DOTALL)
FENCE = re.compile(r"```python\n.*?\n```", re.DOTALL)
SHARD_PART = re.compile(
    r"^shard-(?P<shard>[0-9]{2})(?:-(?P<sequence>[0-9]{2}))?"
    r"-(?P<identity>[0-9a-f]{64})\.parquet$"
)
RENDERED_PARTS_DIR = "04-render-prompt-and-choices/parts"
RELEASE_SELECTION = "03d-select-release-tasks/release-selection.json"
UNKNOWN_CLUE_OPERATION = "unknown"


class Split(StrEnum):
    TRAIN = "train"
    VALIDATION = "validation"
    TEST = "test"


class Subset(StrEnum):
    WARMUP = "warmup"
    MAIN = "main"


class AnswerValueKind(StrEnum):
    LABEL = "label"
    NUMBER = "number"
    INTEGER = "integer"
    BOOLEAN = "boolean"
    POINT = "point"
    BOUNDING_BOX = "bounding_box"
    STRUCTURED = "structured"


class Point3D(BaseModel):
    """A point in the program frame, as the release stores it: three numbers."""

    model_config = ConfigDict(extra="ignore")

    x: float
    y: float
    z: float


class BoundingBox(BaseModel):
    """An axis-aligned box in the program frame."""

    model_config = ConfigDict(extra="ignore")

    min: Point3D
    max: Point3D


class AnswerValue(BaseModel):
    """The release answer, a tagged union; exactly one value is set."""

    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    answer_kind: AnswerValueKind = Field(alias="kind")
    label: str | None = None
    number_text: str | None = None
    integer: int | None = None
    boolean: bool | None = None
    point: Point3D | None = None
    bounding_box: BoundingBox | None = None
    structured: str | None = None


class Tolerance(BaseModel):
    """How close an answer must be to the gold answer."""

    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    tolerance_kind: str = Field(alias="kind")
    value_text: str | None = None
    unit: str | None = None


class Choice(BaseModel):
    """One multiple-choice option."""

    model_config = ConfigDict(extra="ignore")

    label: str
    candidate: str


class ClueReductionForm(BaseModel):
    """One clue's clue type and clue reduction form."""

    model_config = ConfigDict(extra="ignore")

    clue_type: str
    clue_reduction_form: str | None = None


class ReleaseRow(BaseModel):
    """The release columns this tool reads."""

    model_config = ConfigDict(extra="ignore")

    task_id: str = Field(min_length=1)
    split: Split
    subset: Subset
    prompt: str = Field(min_length=1)
    prompt_sha256: str = Field(min_length=64, max_length=64)
    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)
    cadevolve_program_family_id: str = Field(min_length=1)
    task_reasoning_step_count: int = Field(ge=0)
    target_category: str = Field(min_length=1)
    clue_types: list[str] = Field(default_factory=list)
    clue_reduction_form_profile: list[ClueReductionForm] = Field(default_factory=list)
    clue_operations: list[str] = Field(default_factory=list)
    answer_format: str = Field(min_length=1)
    answer_meaning: str = Field(min_length=1)
    geometry_required: bool
    gold_answer: AnswerValue
    tolerance: Tolerance | None = None
    scoring_rule: str = Field(min_length=1)
    answer_sha256: str = Field(min_length=64, max_length=64)
    choices: list[Choice] = Field(default_factory=list)


class DiagnosticEntry(BaseModel):
    """One label and value row of the task detail panel."""

    model_config = ConfigDict(extra="forbid")

    label: str = Field(min_length=1, max_length=80)
    value: str = Field(min_length=1, max_length=500)


class ReviewVerdict(StrEnum):
    """The closed verdict set of the task review ledger."""

    PENDING = "pending"
    PASS = "pass"
    DEFECT = "defect"


class RowReviewState(StrEnum):
    """The one verdict state a list row is in, whichever input it came from.

    A release row carries the latest task review ledger verdict for its current
    key, or ``unreviewed`` when it has none. A gold record carries its
    verification status, and a rejection reads as ``rejected`` so the reviewer
    can find the records that already ask for rework.
    """

    UNREVIEWED = "unreviewed"
    PENDING = "pending"
    PASS = "pass"
    DEFECT = "defect"
    PROPOSED = "proposed"
    VERIFIED = "verified"
    STALE = "stale"
    REJECTED = "rejected"


class ClueKind(BaseModel):
    """One clue type together with the clue operation it applies."""

    model_config = ConfigDict(extra="forbid", frozen=True)

    clue_type: str = Field(min_length=1)
    clue_operation: str = Field(min_length=1)

    def key(self) -> tuple[str, str]:
        return (self.clue_type, self.clue_operation)


class TaskRow(BaseModel):
    """One task the browser shows, from a release table or a gold record.

    The program is already extracted, so the index does not care which input a
    row came from. A release row carries the prompt; a gold row carries the
    record and has no prompt.
    """

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1)
    split: str = Field(min_length=1)
    subset: str = Field(min_length=1)
    target_category: str = Field(min_length=1)
    answer_format: str = Field(min_length=1)
    answer_meaning: str = Field(min_length=1)
    answer: str = Field(min_length=1)
    preview: str = Field(min_length=1)
    task_reasoning_step_count: int = Field(ge=0)
    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)
    program: str = Field(min_length=1)
    prompt: str | None = Field(default=None)
    prompt_sha256: str | None = Field(default=None, min_length=64, max_length=64)
    definition_sha256: str | None = Field(default=None, min_length=64, max_length=64)
    clue_types: list[str] = Field(default_factory=list)
    clue_operations: list[str] = Field(default_factory=list)
    clue_reduction_form_profile: list[ClueReductionForm] = Field(default_factory=list)
    clue_kinds: list[ClueKind] = Field(default_factory=list)
    program_family: str | None = Field(default=None, min_length=1)
    geometry_required: bool | None = Field(default=None)
    possible_answer_count: int | None = Field(default=None, ge=1)
    state_scope: str | None = Field(default=None, min_length=1)
    choices: list[Choice] = Field(default_factory=list)
    diagnostics: list[DiagnosticEntry] = Field(default_factory=list)
    program_lines: list[int] = Field(default_factory=list)
    oracle: TaskOracle | None = Field(default=None)


class TaskSummary(BaseModel):
    """One row of the task list."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1)
    split: str = Field(min_length=1)
    subset: str = Field(min_length=1)
    target_category: str = Field(min_length=1)
    answer_format: str = Field(min_length=1)
    answer_meaning: str = Field(min_length=1)
    answer: str = Field(min_length=1)
    task_reasoning_step_count: int = Field(ge=0)
    clue_types: list[str] = Field(default_factory=list)
    clue_operations: list[str] = Field(default_factory=list)
    program_id: str = Field(min_length=1)
    preview: str = Field(min_length=1, max_length=240)
    review_verdict: ReviewVerdict | None = Field(default=None)
    verification_status: str | None = Field(default=None)
    rejection_reason: str | None = Field(default=None)
    eval_trace_trials: int = Field(default=0, ge=0)
    eval_trace_attempts: int = Field(default=0, ge=0)


class TaskDetail(BaseModel):
    """Everything the detail panel shows for one task."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1)
    split: str = Field(min_length=1)
    subset: str = Field(min_length=1)
    target_category: str = Field(min_length=1)
    answer_format: str = Field(min_length=1)
    answer_meaning: str = Field(min_length=1)
    answer: str = Field(min_length=1)
    prompt: str | None = Field(default=None)
    prompt_sha256: str | None = Field(default=None, min_length=64, max_length=64)
    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)
    program: str = Field(min_length=1)
    definition_sha256: str | None = Field(default=None, min_length=64, max_length=64)
    choices: list[Choice] = Field(default_factory=list)
    diagnostics: list[DiagnosticEntry] = Field(default_factory=list)
    program_lines: list[int] = Field(default_factory=list)
    oracle: TaskOracle | None = Field(default=None)


class GoldProgress(BaseModel):
    """How many gold records sit in each verdict state."""

    model_config = ConfigDict(extra="forbid")

    verified: int = Field(ge=0)
    proposed: int = Field(ge=0)
    rejected: int = Field(ge=0)
    stale: int = Field(ge=0)


def gold_progress(rows: list[TaskRow]) -> GoldProgress:
    """Count the gold records in each verdict state for the header."""

    counts = {"verified": 0, "proposed": 0, "rejected": 0, "stale": 0}
    for row in rows:
        oracle = row.oracle
        if oracle is None:
            continue
        verification = oracle.verification
        if verification.rejection is not None:
            counts["rejected"] += 1
        else:
            counts[verification.status.value] += 1
    return GoldProgress(**counts)


class EvalRunFacet(BaseModel):
    """One configured evaluation run the task list can filter on."""

    model_config = ConfigDict(extra="forbid")

    run_id: str = Field(min_length=1)
    mode: str = Field(min_length=1)
    index: int = Field(ge=1)


class Facets(BaseModel):
    """The filter values the browser offers."""

    model_config = ConfigDict(extra="forbid")

    task_count: int = Field(ge=0)
    input_kind: str = Field(default="release", min_length=1)
    input_path: str = Field(default="", max_length=4096)
    splits: list[str] = Field(default_factory=list)
    subsets: list[str] = Field(default_factory=list)
    target_categories: list[str] = Field(default_factory=list)
    answer_meanings: list[str] = Field(default_factory=list)
    answer_formats: list[str] = Field(default_factory=list)
    clue_types: list[str] = Field(default_factory=list)
    clue_operations: list[str] = Field(default_factory=list)
    steps: list[int] = Field(default_factory=list)
    program_families: list[str] = Field(default_factory=list)
    review_states: list[str] = Field(default_factory=list)
    state_scopes: list[str] = Field(default_factory=list)
    review_enabled: bool = Field(default=False)
    review_reason: str | None = Field(default=None)
    review_queue_enabled: bool = Field(default=False)
    review_queue_reason: str | None = Field(default=None)
    eval_traces_enabled: bool = Field(default=False)
    eval_runs: list[EvalRunFacet] = Field(default_factory=list)
    gold_progress: GoldProgress | None = Field(default=None)


class TaskPage(BaseModel):
    """One page of the task list."""

    model_config = ConfigDict(extra="forbid")

    total: int = Field(ge=0)
    offset: int = Field(ge=0)
    limit: int = Field(ge=1)
    tasks: list[TaskSummary] = Field(default_factory=list)


def release_table_path(release: Path) -> Path:
    """Resolve a release directory, ``current`` symlink, or parquet file."""

    if release.is_dir():
        candidate = release / "release.parquet"
        if not candidate.exists():
            raise SystemExit(f"{release} has no release.parquet")
        return candidate
    if release.name == "current":
        return release_table_path(release.resolve())
    if release.exists():
        return release
    raise SystemExit(f"release path does not exist: {release}")


def load_rows(table_path: Path) -> list[ReleaseRow]:
    """Read release rows and validate the columns this tool reads."""

    table = pq.read_table(table_path)
    rows = [ReleaseRow.model_validate(record) for record in table.to_pylist()]
    if not rows:
        raise SystemExit(f"{table_path} has no release rows")
    return rows


def resolve_run_dir(run: Path) -> Path:
    """Resolve a run directory whose ``04`` rendered parts a review starts from."""

    if not run.is_dir():
        raise SystemExit(f"run path does not exist: {run}")
    parts = run / RENDERED_PARTS_DIR
    if not parts.is_dir():
        raise SystemExit(f"{run} has no rendered 04 parts at {parts}")
    return run


def release_part_paths(parts_dir: Path) -> list[Path]:
    """Order the rendered parts the way ``05`` reads them: revision, shard, name."""

    def order(path: Path) -> tuple[int, int, str]:
        match = SHARD_PART.match(path.name)
        assert match is not None
        return (
            int(match.group("sequence") or 0),
            int(match.group("shard")),
            path.name,
        )

    parts = [
        path
        for path in parts_dir.glob("*.parquet")
        if SHARD_PART.match(path.name) is not None
    ]
    if not parts:
        raise SystemExit(f"{parts_dir} has no rendered release parts")
    return sorted(parts, key=order)


def load_release_rows_from_parts(parts_dir: Path) -> list[TaskRow]:
    """Read the ``04`` revision parts, keeping the latest row per task.

    This mirrors ``05`` ``readReleaseTable``: a later revision supersedes an
    earlier row, and a repeated task id inside one revision is a defect.
    """

    by_task: dict[str, ReleaseRow] = {}
    sequence_by_task: dict[str, int] = {}
    for path in release_part_paths(parts_dir):
        match = SHARD_PART.match(path.name)
        assert match is not None
        sequence = int(match.group("sequence") or 0)
        for row in load_rows(path):
            previous = sequence_by_task.get(row.task_id)
            if previous == sequence:
                raise SystemExit(
                    f"rendered parts repeat task_id {row.task_id} "
                    f"in revision {sequence}"
                )
            by_task[row.task_id] = row
            sequence_by_task[row.task_id] = sequence
    return [
        to_task_row(row) for row in sorted(by_task.values(), key=lambda r: r.task_id)
    ]


def selected_task_ids(run: Path) -> set[str] | None:
    """Read the ``03d`` selected set, or none when the run never selected."""

    path = run / RELEASE_SELECTION
    if not path.is_file():
        return None
    try:
        payload = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise SystemExit(f"read the 03d release selection {path}: {error}") from error
    selected = payload.get("selected_task_ids") if isinstance(payload, dict) else None
    if not isinstance(selected, list) or not all(
        isinstance(task_id, str) for task_id in selected
    ):
        raise SystemExit(f"{path} carries no selected_task_ids list")
    return set(selected)


def load_run_rows(run: Path) -> tuple[list[TaskRow], Path]:
    """Read the rows a fresh run will export, before ``05`` writes a table.

    ``05`` filters its ``04`` rows to the ``03d`` selection, so the browser
    applies the same filter; a task the selection drops is not review work.
    """

    run = resolve_run_dir(run)
    parts_dir = run / RENDERED_PARTS_DIR
    rows = load_release_rows_from_parts(parts_dir)
    selected = selected_task_ids(run)
    if selected is not None:
        rows = [row for row in rows if row.task_id in selected]
        present = {row.task_id for row in rows}
        missing = selected - present
        if missing:
            raise SystemExit(
                f"the rendered rows are missing {len(missing)} selected task(s), "
                f"first {min(missing)}"
            )
    if not rows:
        raise SystemExit(f"{run} has no rendered rows to review")
    return rows, parts_dir


def program_text(prompt: str) -> str:
    """Extract the Python fence from the rendered prompt."""

    match = PYTHON_FENCE.search(prompt)
    if match is None:
        raise ValueError("the prompt has no ```python fence to execute")
    return match.group("code").rstrip() + "\n"


def execute_program(text: str) -> Any:
    """Execute a CadQuery program and return its final Workplane or Shape."""

    import cadquery as cq

    namespace: dict[str, Any] = {"__name__": "__dataset_browser__"}
    try:
        exec(compile(text, "<release-program>", "exec"), namespace)  # noqa: S102 - reviewed input
    except Exception as error:
        traceback.print_exc()
        raise RuntimeError(f"program execution failed: {error}") from error

    def first_shape(candidate: Any) -> Any | None:
        if isinstance(candidate, cq.Workplane):
            return candidate.val()
        if isinstance(candidate, cq.Shape):
            return candidate
        return None

    result = first_shape(namespace.get("result"))
    if result is not None:
        return result
    if isinstance(namespace.get("result"), (list, tuple)):
        for item in namespace["result"]:
            shape = first_shape(item)
            if shape is not None:
                return shape
    for value in reversed(list(namespace.values())):
        shape = first_shape(value)
        if shape is not None:
            return shape
    raise RuntimeError("program defined no Workplane or Shape to render")


def canonical_number(value: float) -> str:
    """One number as canonical decimal text (`DS-REQ-14`).

    The answer precision is four significant figures, a value inside the
    clear-case margin of zero prints as `0` rather than as a signed zero, and
    the text is written in full with no exponent.
    """

    if abs(value) < 1e-9:
        return "0"
    return plain_decimal(format(value, ".4g"))


def plain_decimal(text: str) -> str:
    """Rewrite an exponent-form number in fixed notation (`DS-REQ-14`).

    `format(value, ".4g")` switches to `1e-09` outside a magnitude window; the
    release writes `0.000000001` instead. The digits are unchanged, so this is
    a presentation rewrite, not a re-rounding.
    """

    if "e" not in text:
        return text
    mantissa, exponent = text.split("e")
    sign = "-" if mantissa.startswith("-") else ""
    digits = mantissa.lstrip("-").replace(".", "")
    point = 1 + int(exponent)
    if point <= 0:
        return f"{sign}0.{'0' * -point}{digits}"
    if point >= len(digits):
        return f"{sign}{digits}{'0' * (point - len(digits))}"
    return f"{sign}{digits[:point]}.{digits[point:]}"


def point_text(point: Point3D) -> str:
    """A point as `(x, y, z)`."""

    return (
        f"({canonical_number(point.x)}, "
        f"{canonical_number(point.y)}, "
        f"{canonical_number(point.z)})"
    )


def box_text(box: BoundingBox) -> str:
    """A bounding box as `min (x, y, z) max (x, y, z)`."""

    return f"min {point_text(box.min)} max {point_text(box.max)}"


def answer_display(row: ReleaseRow) -> str:
    """Render the gold answer as the reviewer should read it."""

    answer = row.gold_answer
    match answer.answer_kind:
        case AnswerValueKind.NUMBER:
            return str(answer.number_text)
        case AnswerValueKind.LABEL:
            return str(answer.label)
        case AnswerValueKind.INTEGER:
            return str(answer.integer)
        case AnswerValueKind.BOOLEAN:
            return str(answer.boolean)
        case AnswerValueKind.POINT:
            return point_text(answer.point) if answer.point is not None else ""
        case AnswerValueKind.BOUNDING_BOX:
            return (
                box_text(answer.bounding_box) if answer.bounding_box is not None else ""
            )
        case AnswerValueKind.STRUCTURED:
            return str(answer.structured)
    raise ValueError(f"unsupported answer kind: {answer.answer_kind}")


def tolerance_display(row: ReleaseRow) -> str:
    """Render the answer tolerance in one line."""

    tolerance = row.tolerance
    if tolerance is None:
        return "exact"
    unit = tolerance.unit or ""
    return f"{tolerance.tolerance_kind} {tolerance.value_text or ''} {unit}".strip()


def answer_text(row: ReleaseRow) -> str:
    """The gold answer as one line. CadQuery is unitless, so there is no unit."""

    return answer_display(row)


def prompt_preview(prompt: str, limit: int = 180) -> str:
    """The question after the program fence, collapsed to one line."""

    match = FENCE.search(prompt)
    body = prompt[match.end() :] if match is not None else prompt
    paragraphs = [part.strip() for part in body.split("\n\n") if part.strip()]
    text = " ".join(paragraphs[0].split()) if paragraphs else " ".join(prompt.split())
    if not text:
        text = " ".join(prompt.split())
    if len(text) <= limit:
        return text
    return text[: limit - 1].rstrip() + "…"


def diagnostics(row: ReleaseRow) -> tuple[DiagnosticEntry, ...]:
    """The label and value rows the detail panel hides under Diagnostics."""

    return (
        DiagnosticEntry(label="task_id", value=row.task_id),
        DiagnosticEntry(label="target category", value=row.target_category),
        DiagnosticEntry(
            label="task reasoning steps", value=str(row.task_reasoning_step_count)
        ),
        DiagnosticEntry(
            label="answer format", value=f"{row.answer_format} ({row.answer_meaning})"
        ),
        DiagnosticEntry(label="tolerance", value=tolerance_display(row)),
        DiagnosticEntry(label="scoring rule", value=row.scoring_rule),
        DiagnosticEntry(label="clue types", value=", ".join(row.clue_types) or "none"),
    )


def load_release_rows(table_path: Path) -> list[TaskRow]:
    """Read a release table as browser rows."""

    return [to_task_row(row) for row in load_rows(table_path)]


def to_task_row(row: ReleaseRow) -> TaskRow:
    """Extract the program and the detail payload from a release row."""

    return TaskRow(
        task_id=row.task_id,
        split=row.split.value,
        subset=row.subset.value,
        target_category=row.target_category,
        answer_format=row.answer_format,
        answer_meaning=row.answer_meaning,
        answer=answer_text(row),
        preview=prompt_preview(row.prompt),
        task_reasoning_step_count=row.task_reasoning_step_count,
        program_id=row.program_id,
        program_sha256=row.program_sha256,
        program=program_text(row.prompt),
        prompt=row.prompt,
        prompt_sha256=row.prompt_sha256,
        clue_types=list(row.clue_types),
        clue_operations=list(row.clue_operations),
        clue_reduction_form_profile=list(row.clue_reduction_form_profile),
        clue_kinds=[
            ClueKind(clue_type=clue_type, clue_operation=clue_operation)
            for clue_type, clue_operation in zip(
                row.clue_types, row.clue_operations, strict=False
            )
        ],
        program_family=row.cadevolve_program_family_id,
        geometry_required=row.geometry_required,
        choices=row.choices,
        diagnostics=list(diagnostics(row)),
    )


def summary(row: TaskRow, review: TaskReview | None = None) -> TaskSummary:
    """One list row for the browser.

    A release row's verdict comes from the task review ledger and is passed in,
    because the row itself does not carry it; a gold record's state comes from
    the record. Both become the card's verdict badge in the frontend.
    """

    oracle = row.oracle
    return TaskSummary(
        task_id=row.task_id,
        split=row.split,
        subset=row.subset,
        target_category=row.target_category,
        answer_format=row.answer_format,
        answer_meaning=row.answer_meaning,
        answer=row.answer,
        task_reasoning_step_count=row.task_reasoning_step_count,
        clue_types=list(dict.fromkeys(row.clue_types)),
        clue_operations=list(dict.fromkeys(row.clue_operations)),
        program_id=row.program_id,
        preview=row.preview,
        review_verdict=review.verdict if review is not None else None,
        verification_status=(
            oracle.verification.status.value if oracle is not None else None
        ),
        rejection_reason=(
            oracle.verification.rejection.reason
            if oracle is not None and oracle.verification.rejection is not None
            else None
        ),
    )


def detail(row: TaskRow) -> TaskDetail:
    """The detail payload for one task."""

    return TaskDetail(
        task_id=row.task_id,
        split=row.split,
        subset=row.subset,
        target_category=row.target_category,
        answer_format=row.answer_format,
        answer_meaning=row.answer_meaning,
        answer=row.answer,
        prompt=row.prompt,
        prompt_sha256=row.prompt_sha256,
        program_id=row.program_id,
        program_sha256=row.program_sha256,
        program=row.program,
        definition_sha256=row.definition_sha256,
        choices=row.choices,
        diagnostics=row.diagnostics,
        program_lines=row.program_lines,
        oracle=row.oracle,
    )


class TaskReview(BaseModel):
    """One dataset release task review ledger row."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1, max_length=200)
    definition_sha256: str = Field(min_length=64, max_length=64)
    prompt_sha256: str = Field(min_length=64, max_length=64)
    verdict: ReviewVerdict
    reviewer: str = Field(min_length=1, max_length=200)
    reviewed_at: str = Field(min_length=1, max_length=40)
    defect_note: str | None = Field(default=None, max_length=2000)
    scene_sha256: str | None = Field(default=None, min_length=64, max_length=64)
    scene_version: int | None = Field(default=None, ge=1)


REVIEW_LEDGER_SCHEMA = pa.schema(
    [
        pa.field("task_id", pa.string(), nullable=False),
        pa.field("definition_sha256", pa.string(), nullable=False),
        pa.field("prompt_sha256", pa.string(), nullable=False),
        pa.field("verdict", pa.string(), nullable=False),
        pa.field("reviewer", pa.string(), nullable=False),
        pa.field("reviewed_at", pa.string(), nullable=False),
        pa.field("defect_note", pa.string(), nullable=True),
        pa.field("scene_sha256", pa.string(), nullable=True),
        pa.field("scene_version", pa.int64(), nullable=True),
    ]
)


def release_run_dir(release: Path) -> Path | None:
    """Return the run directory a release belongs to, when it is inside one."""

    release_dir = release_table_path(release).parent
    for candidate in (release_dir.parent, release_dir.parent.parent):
        if (candidate / "03b-construct-task-definitions").is_dir():
            return candidate
        if (candidate / "05-validate-and-export-release").is_dir():
            return candidate
    return None


def default_review_ledger_path(release: Path) -> Path | None:
    """Return the run's review ledger path, or None for a copied release."""

    run_dir = release_run_dir(release)
    if run_dir is None:
        return None
    return run_dir / "05-validate-and-export-release" / "review-ledger.parquet"


def load_definition_hashes(definitions: Path) -> dict[str, str]:
    """Read ``task_id`` and ``definition_sha256`` from the definition parts."""

    hashes: dict[str, str] = {}
    for path in definition_part_paths(definitions):
        table = pq.read_table(path, columns=["task_id", "definition_sha256"])
        for record in table.to_pylist():
            task_id = record["task_id"]
            definition_sha256 = record["definition_sha256"]
            if task_id in hashes:
                raise SystemExit(f"task definition {task_id} is in more than one part")
            hashes[task_id] = definition_sha256
    if not hashes:
        raise SystemExit(f"no task definitions under {definitions}")
    return hashes


class ReviewStore:
    """The append-only task review ledger and the definitions it keys on."""

    def __init__(
        self,
        ledger_path: Path | None,
        definition_hashes: dict[str, str],
        reviewer: str,
    ) -> None:
        self.ledger_path = ledger_path
        self.definition_hashes = definition_hashes
        self.reviewer = reviewer
        self._lock = threading.Lock()
        self._latest: dict[tuple[str, str, str], TaskReview] | None = None

    def _latest_by_key(self) -> dict[tuple[str, str, str], TaskReview]:
        """The ledger's last row per review key, read once per ledger state."""

        if self._latest is None:
            latest: dict[tuple[str, str, str], TaskReview] = {}
            for review in self.reviews():
                latest[
                    (review.task_id, review.definition_sha256, review.prompt_sha256)
                ] = review
            self._latest = latest
        return self._latest

    @property
    def enabled(self) -> bool:
        """Whether an approval action can be recorded."""

        return self.reason is None

    @property
    def reason(self) -> str | None:
        """Why the approval action is unavailable, or None when it is."""

        if self.ledger_path is None:
            return "the release is not inside a run; pass --review-ledger"
        if not self.definition_hashes:
            return "the run has no task definitions; pass --definitions"
        if not self.reviewer.strip():
            return "no reviewer name; pass --reviewer"
        return None

    def reviews(self) -> list[TaskReview]:
        """Read the ledger rows in append order."""

        if self.ledger_path is None or not self.ledger_path.exists():
            return []
        table = pq.read_table(self.ledger_path)
        if not table.schema.equals(REVIEW_LEDGER_SCHEMA):
            raise ValueError(
                f"{self.ledger_path} does not have the task review ledger schema"
            )
        return [TaskReview.model_validate(record) for record in table.to_pylist()]

    def latest(self, task_id: str) -> TaskReview | None:
        """The latest row for one task; a later row supersedes an earlier one."""

        matching = [review for review in self.reviews() if review.task_id == task_id]
        return matching[-1] if matching else None

    def latest_for(
        self,
        task_id: str,
        definition_sha256: str | None,
        prompt_sha256: str | None,
    ) -> TaskReview | None:
        """The latest row for the task's current key, or none when it changed.

        A task whose definition or prompt changed has a new key, so an older
        verdict does not speak about the task the reviewer would open now.
        """

        if definition_sha256 is None or prompt_sha256 is None:
            return None
        return self._latest_by_key().get((task_id, definition_sha256, prompt_sha256))

    def latest_for_row(self, row: TaskRow) -> TaskReview | None:
        """The latest row for the row's current definition and prompt key.

        A row from a release table has no definition hash until the index
        attaches one, so the store's definition map is the fallback.
        """

        definition_sha256 = row.definition_sha256 or self.definition_hashes.get(
            row.task_id
        )
        return self.latest_for(row.task_id, definition_sha256, row.prompt_sha256)

    def append(
        self,
        row: TaskRow,
        verdict: ReviewVerdict,
        defect_note: str | None,
        scene_sha256: str,
        scene_version: int,
    ) -> TaskReview:
        """Append one verdict for a release row and return the written row."""

        reason = self.reason
        if reason is not None:
            raise ValueError(reason)
        definition_sha256 = self.definition_hashes.get(row.task_id)
        if definition_sha256 is None:
            raise ValueError(f"no task definition for {row.task_id}")
        if row.prompt_sha256 is None:
            raise ValueError(f"{row.task_id} has no rendered prompt")
        note = defect_note.strip() if defect_note is not None else None
        if verdict is ReviewVerdict.DEFECT and not note:
            raise ValueError("a defect needs a note")
        review = TaskReview(
            task_id=row.task_id,
            definition_sha256=definition_sha256,
            prompt_sha256=row.prompt_sha256,
            verdict=verdict,
            reviewer=self.reviewer,
            reviewed_at=datetime.now(UTC).strftime("%Y-%m-%dT%H:%M:%SZ"),
            defect_note=note or None,
            scene_sha256=scene_sha256,
            scene_version=scene_version,
        )
        with self._lock:
            existing = (
                pq.read_table(self.ledger_path)
                if self.ledger_path is not None and self.ledger_path.exists()
                else pa.Table.from_pylist([], schema=REVIEW_LEDGER_SCHEMA)
            )
            if not existing.schema.equals(REVIEW_LEDGER_SCHEMA):
                raise ValueError(
                    f"{self.ledger_path} does not have the task review ledger schema"
                )
            written = pa.Table.from_pylist(
                [review.model_dump(mode="json")], schema=REVIEW_LEDGER_SCHEMA
            )
            combined = pa.concat_tables([existing, written])
            assert self.ledger_path is not None
            self.ledger_path.parent.mkdir(parents=True, exist_ok=True)
            temporary = self.ledger_path.with_name(self.ledger_path.name + ".tmp")
            pq.write_table(combined, temporary)
            os.replace(temporary, self.ledger_path)
        self._latest = None
        return review


class ReviewRequest(BaseModel):
    """The body of one approval action."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1, max_length=200)
    verdict: ReviewVerdict
    defect_note: str | None = Field(default=None, max_length=2000)
    scene_sha256: str | None = Field(default=None, min_length=64, max_length=64)
    scene_version: int | None = Field(default=None, ge=1)
