"""Typed read-only views over the two derived dataset release ledgers.

The dataset browser shows the dataset release absence ledger and the dataset
release geometry residual ledger and never asks for a verdict on either. Their
rows are derived from upstream artifacts; the task review ledger is the only
ledger the browser writes.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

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
