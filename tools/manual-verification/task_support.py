"""The task reasoning step support table and its browser projection.

``03a`` produces one row per dimension value and task reasoning step count,
marked supported or unsupported with a reason code. The review queue reads only
the supported cells; this module keeps the whole table so the browser can show
the cells the generator does not support, and why.

The reason codes themselves are defined in ``task-step-support.md``. This module
only groups them for display: a structural reason means the cell cannot be
supported by definition, while an open reason is a construction gap that can
still close.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

from enum import StrEnum
from pathlib import Path

import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field

SUPPORT_COLUMNS = {
    "dimension",
    "dimension_value",
    "task_reasoning_step_count",
    "supported",
}
SUPPORT_DIMENSIONS = {"clue_type", "answer_meaning", "answer_format"}
SUPPORT_DIMENSION_ORDER = (
    "clue_type",
    "clue_reduction_form",
    "answer_meaning",
    "answer_format",
    "target_category",
)
STRUCTURAL_REASONS = frozenset(
    {
        "task_reasoning_step_count_too_low",
        "task_reasoning_step_count_too_high",
        "prior_candidates_required",
        "reference_entity_required",
        "answer_format_incompatible",
        "target_not_identifiable",
        "ambiguous_target",
    }
)
NOT_LISTED = "not listed"


class SupportRow(BaseModel):
    """One produced support-table row, supported or not."""

    model_config = ConfigDict(extra="forbid", frozen=True)

    dimension: str = Field(min_length=1)
    value: str = Field(min_length=1)
    step: int = Field(ge=1, le=10)
    supported: bool
    implementation_scope: str = Field(min_length=1)
    reason_code: str | None = Field(default=None)
    witness_program_sha256: str | None = Field(default=None)


class SupportTable(BaseModel):
    """The supported values of the dimensions the review matrix reads."""

    model_config = ConfigDict(extra="forbid")

    supported: set[tuple[str, str, int]] = Field(default_factory=set)
    rows: list[SupportRow] = Field(default_factory=list)
    path: str = Field(min_length=1)

    def supports(self, dimension: str, value: str, step_count: int) -> bool:
        """Whether the table marks one dimension value supported at a step count."""

        return (dimension, value, step_count) in self.supported


def load_support_table(path: Path) -> SupportTable:
    """Read the produced support table, or fail with the missing columns named."""

    if not path.is_file():
        raise SystemExit(f"support table does not exist: {path}")
    table = pq.read_table(path)
    missing = SUPPORT_COLUMNS - set(table.schema.names)
    if missing:
        raise SystemExit(
            f"{path} is not a task reasoning step support table; missing "
            + ", ".join(sorted(missing))
        )
    rows: list[SupportRow] = []
    supported: set[tuple[str, str, int]] = set()
    for record in table.to_pylist():
        reason_code = record.get("reason_code")
        witness = record.get("witness_program_sha256")
        row = SupportRow(
            dimension=str(record["dimension"]),
            value=str(record["dimension_value"]),
            step=int(record["task_reasoning_step_count"]),
            supported=bool(record["supported"]),
            implementation_scope=str(record.get("implementation_scope") or "unknown"),
            reason_code=None if reason_code is None else str(reason_code),
            witness_program_sha256=None if witness is None else str(witness),
        )
        rows.append(row)
        if row.supported and row.dimension in SUPPORT_DIMENSIONS:
            supported.add((row.dimension, row.value, row.step))
    return SupportTable(supported=supported, rows=rows, path=str(path))


class SupportGapKind(StrEnum):
    """How an unsupported cell relates to the implemented capability."""

    OPEN = "open"
    STRUCTURAL = "structural"


class SupportCell(BaseModel):
    """One dimension value at one task reasoning step count."""

    model_config = ConfigDict(extra="forbid", frozen=True)

    step: int = Field(ge=1, le=10)
    supported: bool
    listed: bool = Field(
        default=True,
        description="False when the table has no row for this value and step.",
    )
    reason_code: str | None = Field(default=None)


class SupportValue(BaseModel):
    """One dimension value and its cell at every step count in the table."""

    model_config = ConfigDict(extra="forbid")

    value: str = Field(min_length=1)
    cells: list[SupportCell] = Field(default_factory=list)


class SupportDimension(BaseModel):
    """One support dimension and its values."""

    model_config = ConfigDict(extra="forbid")

    dimension: str = Field(min_length=1)
    values: list[SupportValue] = Field(default_factory=list)


class SupportReasonCount(BaseModel):
    """How many unsupported cells carry one reason code."""

    model_config = ConfigDict(extra="forbid")

    reason_code: str | None = Field(default=None)
    gap_kind: SupportGapKind
    count: int = Field(ge=0)


class SupportTableView(BaseModel):
    """The whole produced table as the browser renders it."""

    model_config = ConfigDict(extra="forbid")

    available: bool = True
    reason: str | None = Field(default=None)
    path: str | None = Field(default=None)
    implementation_scope: str | None = Field(default=None)
    supported_count: int = Field(default=0, ge=0)
    unsupported_count: int = Field(default=0, ge=0)
    open_count: int = Field(default=0, ge=0)
    structural_count: int = Field(default=0, ge=0)
    steps: list[int] = Field(default_factory=list)
    dimensions: list[SupportDimension] = Field(default_factory=list)
    reasons: list[SupportReasonCount] = Field(default_factory=list)


def gap_kind(reason_code: str | None) -> SupportGapKind:
    """Classify one unsupported reason as structural or an open gap."""

    if reason_code in STRUCTURAL_REASONS:
        return SupportGapKind.STRUCTURAL
    return SupportGapKind.OPEN


def build_support_view(
    support: SupportTable | None, reason: str | None = None
) -> SupportTableView:
    """Project the whole support table into dimension/value/step cells."""

    if support is None:
        return SupportTableView(available=False, reason=reason)

    steps = sorted({row.step for row in support.rows})
    by_key = {(row.dimension, row.value, row.step): row for row in support.rows}
    present = {row.dimension for row in support.rows}
    ordered = [item for item in SUPPORT_DIMENSION_ORDER if item in present]
    ordered += sorted(present - set(SUPPORT_DIMENSION_ORDER))

    dimensions: list[SupportDimension] = []
    supported_count = 0
    unsupported_count = 0
    open_count = 0
    structural_count = 0
    reason_counts: dict[tuple[str | None, SupportGapKind], int] = {}
    for dimension in ordered:
        values: list[SupportValue] = []
        for value in sorted(
            {row.value for row in support.rows if row.dimension == dimension}
        ):
            cells: list[SupportCell] = []
            for step in steps:
                row = by_key.get((dimension, value, step))
                if row is None:
                    cell = SupportCell(step=step, supported=False, listed=False)
                else:
                    cell = SupportCell(
                        step=step,
                        supported=row.supported,
                        listed=True,
                        reason_code=row.reason_code,
                    )
                cells.append(cell)
                if cell.supported:
                    supported_count += 1
                    continue
                unsupported_count += 1
                cell_kind = gap_kind(cell.reason_code)
                if cell_kind is SupportGapKind.STRUCTURAL:
                    structural_count += 1
                else:
                    open_count += 1
                key = (cell.reason_code, cell_kind)
                reason_counts[key] = reason_counts.get(key, 0) + 1
            values.append(SupportValue(value=value, cells=cells))
        dimensions.append(SupportDimension(dimension=dimension, values=values))

    reasons = [
        SupportReasonCount(reason_code=reason_code, gap_kind=cell_kind, count=count)
        for (reason_code, cell_kind), count in reason_counts.items()
    ]
    reasons.sort(
        key=lambda item: (
            item.gap_kind is SupportGapKind.STRUCTURAL,
            -item.count,
            item.reason_code or "",
        )
    )

    scopes = sorted({row.implementation_scope for row in support.rows})
    return SupportTableView(
        available=True,
        path=support.path,
        implementation_scope=", ".join(scopes) if scopes else None,
        supported_count=supported_count,
        unsupported_count=unsupported_count,
        open_count=open_count,
        structural_count=structural_count,
        steps=steps,
        dimensions=dimensions,
        reasons=reasons,
    )
