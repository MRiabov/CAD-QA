"""01d normalize programs — canonical text and identity.

The normalized text is the program identity input: ``ast.unparse`` followed by
the pinned ``ruff format``, with exactly one trailing newline. See
``docs/dataset/implementation/pipeline/streamlined/01d-normalize-programs.md``.
"""

from __future__ import annotations

import ast
import importlib.metadata
import platform
import subprocess
import sys
import uuid
from pathlib import Path
from typing import Any

import pyarrow.parquet as pq

from cadqa_dataset_generator.canonicalization import (
    canonical_json,
    sha256_bytes,
    sha256_text,
    shard_for,
)
from cadqa_dataset_generator.contracts import (
    S01dNormalizeProgramsRequest,
    S01dNormalizeProgramsResult,
)
from cadqa_dataset_generator.flush import FlushTracker
from cadqa_dataset_generator.parquet_writer import (
    PartWriter,
    table_from_rows,
    write_parquet_atomic,
)
from cadqa_dataset_generator.schemas import FAILURE_RECORD, NORMALIZED_PROGRAM

PIPELINE_STAGE = "01d_normalize_programs"
NORMALIZATION_VERSION = "cadqa-normalize-v1"
FAILURE_NAMESPACE = uuid.uuid5(
    uuid.NAMESPACE_URL, "https://github.com/MRiabov/CAD-QA/failure-record"
)
REASON_DISPOSITION = {
    "invalid_utf8": "corpus_defect",
    "syntax_error": "corpus_defect",
    "format_failure": "extractor_gap",
}


def _final_newline(text: str) -> str:
    return text.rstrip("\n") + "\n"


def normalization_version() -> str:
    ruff_version = importlib.metadata.version("ruff")
    return (
        f"{NORMALIZATION_VERSION};python={platform.python_version()};"
        f"ruff={ruff_version};ruff_config={sha256_text('')}"
    )


def normalize(text: str) -> str:
    """Return canonical program text, or raise a rejection reason."""

    tree = ast.parse(text)
    unparsed = ast.unparse(tree) + "\n"
    try:
        result = subprocess.run(
            [sys.executable, "-m", "ruff", "format", "--isolated", "-"],
            input=unparsed,
            capture_output=True,
            text=True,
            check=True,
        )
    except subprocess.CalledProcessError as exc:
        raise NormalizationRejection(
            "format_failure", exc.stderr.strip()[:500] or "ruff format failed"
        ) from exc
    return _final_newline(result.stdout)


class NormalizationRejection(Exception):
    """A terminal 01d rejection."""

    def __init__(self, reason: str, detail: str, line: int | None = None) -> None:
        super().__init__(detail)
        self.reason = reason
        self.detail = detail
        self.line = line


def failure_record(
    *,
    program_id: str,
    input_sha256: str,
    reason: str,
    detail: str,
    line: int | None,
) -> dict[str, Any]:
    key = {
        "input_sha256": input_sha256,
        "pipeline_stage": PIPELINE_STAGE,
        "program_id": program_id,
        "reason_code": reason,
        "task_id": None,
    }
    failure_id = uuid.uuid5(FAILURE_NAMESPACE, canonical_json(key))
    return {
        "failure_id": failure_id,
        "pipeline_stage": PIPELINE_STAGE,
        "program_id": program_id,
        "task_id": None,
        "input_sha256": input_sha256,
        "reason_code": reason,
        "disposition": REASON_DISPOSITION[reason],
        "detail": detail[:500],
        "program_line": line,
        "program_span": None,
        "occurrence_count": 1,
    }


def _read_pool_rows(paths: list[str]) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    for path in paths:
        table = pq.read_table(path)
        # 01c writes one ProgramPool row: a nested list of program rows plus a
        # missing-ID list. A flat part is accepted so a pipeline stage seam test can feed
        # one row directly.
        if "rows" in table.column_names:
            for pool in table.to_pylist():
                for row in pool["rows"] or []:
                    if row["status"] == "active":
                        rows.append(row)
        else:
            for row in table.to_pylist():
                if row["status"] == "active":
                    rows.append(row)
    rows.sort(key=lambda row: row["source_id"])
    return rows


def _decodes(value: bytes) -> bool:
    try:
        value.decode("utf-8")
    except UnicodeDecodeError:
        return False
    return True


def run(request: S01dNormalizeProgramsRequest) -> S01dNormalizeProgramsResult:
    """Normalize the active programs in the supplied pool part(s)."""

    version = normalization_version()
    output_directory = Path(request.output_directory)
    parts_directory = output_directory / "parts"
    failures_directory = output_directory / "failures"
    parts_directory.mkdir(parents=True, exist_ok=True)
    failures_directory.mkdir(parents=True, exist_ok=True)

    suffix = (
        f"shard-{request.shard_index:02d}-{request.artifact_identity_sha256}.parquet"
    )
    normalized_part = parts_directory / suffix
    failure_part = failures_directory / suffix

    def metadata(complete: bool) -> dict[str, str]:
        return {
            "cadqa.pipeline_stage": PIPELINE_STAGE,
            "cadqa.shard": f"{request.shard_index:02d}-of-{request.shard_count:02d}",
            "cadqa.artifact_identity_sha256": request.artifact_identity_sha256,
            "cadqa.schema_version": "cadqa-normalized-v1",
            "cadqa.generator_version": request.generator_version,
            "cadqa.complete": "true" if complete else "false",
        }

    normalized_rows: list[dict[str, Any]] = []
    failure_rows: list[dict[str, Any]] = []
    normalized_tracker = FlushTracker(request.flush_interval_ms, request.flush_rows)
    failure_tracker = FlushTracker(request.flush_interval_ms, request.flush_rows)

    writer = PartWriter()

    def write_parts(complete: bool) -> None:
        if normalized_rows:
            table = table_from_rows(normalized_rows, NORMALIZED_PROGRAM)
            part_metadata = metadata(complete)
            writer.submit(
                lambda: write_parquet_atomic(normalized_part, table, part_metadata)
            )
        if failure_rows:
            table = table_from_rows(failure_rows, FAILURE_RECORD)
            part_metadata = metadata(complete)
            writer.submit(
                lambda: write_parquet_atomic(failure_part, table, part_metadata)
            )

    def flush_if_due() -> None:
        if normalized_tracker.due() or failure_tracker.due():
            write_parts(False)
            normalized_tracker.reset()
            failure_tracker.reset()

    try:
        for row in _read_pool_rows(request.program_pool_part_paths):
            raw_value = row["program_text"]
            shard_key = (
                sha256_bytes(raw_value)
                if isinstance(raw_value, bytes) and not _decodes(raw_value)
                else sha256_text(
                    raw_value.lstrip("\ufeff").replace("\r\n", "\n").replace("\r", "\n")
                    if isinstance(raw_value, str)
                    else raw_value.decode("utf-8")
                )
            )
            if shard_for(shard_key, request.shard_count) != request.shard_index:
                continue
            raw_text = raw_value
            try:
                if isinstance(raw_text, bytes):
                    raw_text = raw_text.decode("utf-8")
                else:
                    raw_text = str(raw_text)
                raw_text = (
                    raw_text.lstrip("\ufeff").replace("\r\n", "\n").replace("\r", "\n")
                )
            except UnicodeDecodeError as exc:
                reason, detail, line = "invalid_utf8", str(exc)[:500], None
            else:
                try:
                    canonical = normalize(raw_text)
                except NormalizationRejection as exc:
                    reason, detail, line = exc.reason, exc.detail, exc.line
                except SyntaxError as exc:
                    reason, detail, line = "syntax_error", str(exc)[:500], exc.lineno
                else:
                    raw_hash = sha256_text(raw_text)
                    program_hash = sha256_text(canonical)
                    normalized_rows.append(
                        {
                            "program_id": f"cadqaprog:{program_hash}",
                            "program_sha256": program_hash,
                            "raw_program_sha256": raw_hash,
                            "normalization_version": version,
                            "canonical_text": canonical,
                            "cadevolve_program_family_id": row[
                                "cadevolve_program_family_id"
                            ],
                        }
                    )
                    normalized_tracker.add()
                    flush_if_due()
                    continue
            raw_hash = sha256_text(str(raw_text))
            failure_rows.append(
                failure_record(
                    program_id=f"cadqaprog:{raw_hash}",
                    input_sha256=raw_hash,
                    reason=reason,
                    detail=detail,
                    line=line,
                )
            )
            failure_tracker.add()
            flush_if_due()

        write_parts(True)
    finally:
        writer.close()
    normalized_path = str(normalized_part) if normalized_rows else ""
    failure_path = str(failure_part) if failure_rows else ""

    return S01dNormalizeProgramsResult(
        normalized_part_path=normalized_path,
        failure_part_path=failure_path,
        normalized_count=len(normalized_rows),
        failure_count=len(failure_rows),
        normalization_version=version,
    )
