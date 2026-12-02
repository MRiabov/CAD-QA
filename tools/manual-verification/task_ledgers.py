"""Typed read-only views over the generator's control ledgers.

The dataset browser shows the dataset release absence ledger, the dataset
release geometry residual ledger, the live target ledger, and the release
selection. It never asks for a verdict on any of them: their rows are derived
from upstream artifacts, and the task review ledger is the only ledger the
browser writes.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import json
from pathlib import Path
from uuid import UUID

import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field

ABSENCE_COLUMNS = {
    "ledger_id",
    "run_id",
    "release_id",
    "pipeline_stage",
    "subject_kind",
    "subject_identity",
    "deficit_class",
    "reason_code",
    "disposition",
    "evidence",
    "evidence_sha256",
}
RESIDUAL_COLUMNS = {
    "ledger_id",
    "run_id",
    "release_id",
    "draw_index",
    "program_id",
    "program_sha256",
    "status",
    "mismatch_count",
    "mismatch_kinds",
    "evidence",
    "sample_seed",
    "pool_sha256",
    "pool_size",
    "sample_size",
    "sample_kind",
    "bound_p",
    "draw_sha256",
    "differential_version",
    "tolerance_policy_sha256",
}


class AbsenceLedgerRow(BaseModel):
    """One dataset release absence ledger row."""

    model_config = ConfigDict(extra="ignore")

    ledger_id: UUID
    run_id: str = Field(min_length=1)
    release_id: str = Field(min_length=1)
    pipeline_stage: str = Field(min_length=1)
    subject_kind: str = Field(min_length=1)
    subject_identity: str = Field(min_length=1)
    deficit_class: str | None = None
    reason_code: str | None = None
    disposition: str | None = None
    evidence: str = Field(min_length=1)
    evidence_sha256: str | None = None


class ResidualLedgerRow(BaseModel):
    """One dataset release geometry residual ledger row."""

    model_config = ConfigDict(extra="ignore")

    ledger_id: UUID
    run_id: str = Field(min_length=1)
    release_id: str = Field(min_length=1)
    draw_index: int = Field(ge=0)
    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)
    status: str = Field(min_length=1)
    mismatch_count: int = Field(ge=0)
    mismatch_kinds: list[str] = Field(default_factory=list)
    evidence: str | None = None
    sample_seed: str = Field(min_length=1)
    pool_sha256: str = Field(min_length=64, max_length=64)
    pool_size: int = Field(ge=1)
    sample_size: int = Field(ge=1)
    sample_kind: str = Field(min_length=1)
    bound_p: str = Field(min_length=1)
    draw_sha256: str = Field(min_length=64, max_length=64)
    differential_version: str = Field(min_length=1)
    tolerance_policy_sha256: str = Field(min_length=64, max_length=64)


class AbsenceLedgerPage(BaseModel):
    """One page of the absence ledger."""

    model_config = ConfigDict(extra="forbid")

    available: bool
    path: str
    reason: str | None = Field(default=None)
    total: int = Field(ge=0)
    offset: int = Field(ge=0)
    limit: int = Field(ge=1)
    rows: list[AbsenceLedgerRow] = Field(default_factory=list)


class ResidualLedgerPage(BaseModel):
    """One page of the geometry residual ledger."""

    model_config = ConfigDict(extra="forbid")

    available: bool
    path: str
    reason: str | None = Field(default=None)
    total: int = Field(ge=0)
    offset: int = Field(ge=0)
    limit: int = Field(ge=1)
    rows: list[ResidualLedgerRow] = Field(default_factory=list)


class TargetLedgerRow(BaseModel):
    """One live target ledger row, with its quota target flattened."""

    model_config = ConfigDict(extra="ignore")

    pipeline_stage: str = Field(min_length=1)
    split: str = Field(min_length=1)
    task_reasoning_step_count: int = Field(ge=0)
    quota_dimension: str = Field(min_length=1)
    dimension_value: str = Field(min_length=1)
    cadevolve_program_family_id: str | None = None
    accepted_count: int = Field(ge=0)
    rejected_count: int = Field(ge=0)
    remaining_count: int = Field(ge=0)
    deficit_class: str | None = None
    allocation_detail: str | None = None
    attempt_count: int = Field(default=0, ge=0)


class TargetLedgerPage(BaseModel):
    """One page of the live target ledger."""

    model_config = ConfigDict(extra="forbid")

    available: bool
    path: str
    reason: str | None = Field(default=None)
    summary: str | None = Field(default=None)
    total: int = Field(ge=0)
    offset: int = Field(ge=0)
    limit: int = Field(ge=1)
    rows: list[TargetLedgerRow] = Field(default_factory=list)


class ReleaseSelectionRow(BaseModel):
    """One release-selection outcome, with its quota target flattened."""

    model_config = ConfigDict(extra="ignore")

    # A quota target is scoped by a split, a reasoning-step count, or neither;
    # a step-scoped target carries no split, so the field is empty, not absent.
    split: str = ""
    task_reasoning_step_count: int = Field(ge=0)
    quota_dimension: str = Field(min_length=1)
    dimension_value: str = Field(min_length=1)
    release_target_count: int = Field(ge=0)
    release_maximum: int = Field(ge=0)
    selected_count: int = Field(ge=0)
    disposition: str = Field(min_length=1)
    detail: str | None = None


class ReleaseSelection(BaseModel):
    """The release selection control record, with its outcomes as rows."""

    model_config = ConfigDict(extra="forbid")

    selected_count: int = Field(ge=0)
    unselected_count: int = Field(ge=0)
    repair_swaps: int = Field(ge=0)
    outcomes: list[ReleaseSelectionRow] = Field(default_factory=list)


class ReleaseSelectionPage(BaseModel):
    """One page of the release selection."""

    model_config = ConfigDict(extra="forbid")

    available: bool
    path: str
    reason: str | None = Field(default=None)
    summary: str | None = Field(default=None)
    total: int = Field(ge=0)
    offset: int = Field(ge=0)
    limit: int = Field(ge=1)
    rows: list[ReleaseSelectionRow] = Field(default_factory=list)


def _require_columns(path: Path, required: set[str]) -> None:
    names = set(pq.read_schema(path).names)
    missing = required - names
    if missing:
        raise ValueError(
            f"{path} is not the expected ledger; missing " + ", ".join(sorted(missing))
        )


def load_absence_ledger(path: Path) -> list[AbsenceLedgerRow] | None:
    """Read the absence ledger, or return none when the file does not exist."""

    if not path.is_file():
        return None
    _require_columns(path, ABSENCE_COLUMNS)
    return [
        AbsenceLedgerRow.model_validate(record)
        for record in pq.read_table(path).to_pylist()
    ]


def load_residual_ledger(path: Path) -> list[ResidualLedgerRow] | None:
    """Read the residual ledger, or return none when the file does not exist."""

    if not path.is_file():
        return None
    _require_columns(path, RESIDUAL_COLUMNS)
    return [
        ResidualLedgerRow.model_validate(record)
        for record in pq.read_table(path).to_pylist()
    ]


def absence_page(
    path: Path,
    rows: list[AbsenceLedgerRow] | None,
    *,
    offset: int,
    limit: int,
) -> AbsenceLedgerPage:
    """Slice the absence ledger into one read-only page."""

    if rows is None:
        return AbsenceLedgerPage(
            available=False,
            path=str(path),
            reason=f"no absence ledger at {path}",
            total=0,
            offset=offset,
            limit=limit,
        )
    return AbsenceLedgerPage(
        available=True,
        path=str(path),
        total=len(rows),
        offset=offset,
        limit=limit,
        rows=rows[offset : offset + limit],
    )


def residual_page(
    path: Path,
    rows: list[ResidualLedgerRow] | None,
    *,
    offset: int,
    limit: int,
) -> ResidualLedgerPage:
    """Slice the residual ledger into one read-only page."""

    if rows is None:
        return ResidualLedgerPage(
            available=False,
            path=str(path),
            reason=f"no residual ledger at {path}",
            total=0,
            offset=offset,
            limit=limit,
        )
    return ResidualLedgerPage(
        available=True,
        path=str(path),
        total=len(rows),
        offset=offset,
        limit=limit,
        rows=rows[offset : offset + limit],
    )


def load_target_ledger(path: Path) -> list[TargetLedgerRow] | None:
    """Read the live target ledger, or return none when the file does not exist."""

    if not path.is_file():
        return None
    payload = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(payload, dict) or not isinstance(payload.get("rows"), list):
        raise ValueError(f"{path} is not a target ledger; it carries no rows")
    return [
        TargetLedgerRow.model_validate(_flatten_quota_target(record))
        for record in payload["rows"]
    ]


def load_release_selection(path: Path) -> ReleaseSelection | None:
    """Read the release selection, or return none when the file does not exist."""

    if not path.is_file():
        return None
    payload = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(payload, dict) or not isinstance(payload.get("outcomes"), list):
        raise ValueError(f"{path} is not a release selection; it carries no outcomes")
    selection = ReleaseSelection.model_validate(
        {
            "selected_count": len(payload.get("selected_task_ids", [])),
            "unselected_count": len(payload.get("unselected_task_ids", [])),
            "repair_swaps": payload.get("repair_swaps", 0),
            "outcomes": [
                _flatten_quota_target(outcome) for outcome in payload["outcomes"]
            ],
        }
    )
    return selection


def _flatten_quota_target(record: dict[str, object]) -> dict[str, object]:
    target = record.get("quota_target")
    if not isinstance(target, dict):
        raise ValueError("a ledger record carries no quota target")
    flattened = dict(record)
    flattened.pop("quota_target", None)
    flattened.update(target)
    return flattened


def target_ledger_page(
    path: Path,
    rows: list[TargetLedgerRow] | None,
    *,
    offset: int,
    limit: int,
) -> TargetLedgerPage:
    """Slice the target ledger into one read-only page."""

    if rows is None:
        return TargetLedgerPage(
            available=False,
            path=str(path),
            reason=f"no target ledger at {path}",
            total=0,
            offset=offset,
            limit=limit,
        )
    remaining = sum(row.remaining_count for row in rows)
    return TargetLedgerPage(
        available=True,
        path=str(path),
        summary=f"{len(rows)} live rows · {remaining} remaining",
        total=len(rows),
        offset=offset,
        limit=limit,
        rows=rows[offset : offset + limit],
    )


def release_selection_page(
    path: Path,
    selection: ReleaseSelection | None,
    *,
    offset: int,
    limit: int,
) -> ReleaseSelectionPage:
    """Slice the release selection outcomes into one read-only page."""

    if selection is None:
        return ReleaseSelectionPage(
            available=False,
            path=str(path),
            reason=f"no release selection at {path}",
            total=0,
            offset=offset,
            limit=limit,
        )
    return ReleaseSelectionPage(
        available=True,
        path=str(path),
        summary=(
            f"{selection.selected_count} selected · "
            f"{selection.unselected_count} unselected · "
            f"{selection.repair_swaps} repair swaps"
        ),
        total=len(selection.outcomes),
        offset=offset,
        limit=limit,
        rows=selection.outcomes[offset : offset + limit],
    )
