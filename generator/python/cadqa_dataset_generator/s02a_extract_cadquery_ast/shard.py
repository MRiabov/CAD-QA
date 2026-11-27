"""02a shard writer: extract one shard of normalized programs into parts.

The extractor is in :mod:`extract`; this module reads the `01d` normalized
parts, writes the AST tables and the failure part, and returns the 02a result.
"""

from __future__ import annotations

import os
import shutil
import uuid
from collections.abc import Mapping
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq

from cadqa_dataset_generator.canonicalization import (
    CANONICALIZATION_VERSION,
    shard_for,
)
from cadqa_dataset_generator.contracts import (
    S02aExtractCadqueryAstRequest,
    S02aExtractCadqueryAstResult,
)
from cadqa_dataset_generator.flush import FlushTracker
from cadqa_dataset_generator.parquet_writer import (
    PartWriter,
    replace_directory,
    table_from_rows,
    write_parquet_atomic,
)
from cadqa_dataset_generator.s02a_extract_cadquery_ast.extract import (
    AST_SCHEMA_VERSION,
    EXTRACTOR_VERSION,
    PIPELINE_STAGE,
    AstRejection,
    Extractor,
    ProgramAst,
    failure_record,
)
from cadqa_dataset_generator.schemas import AST_TABLES, FAILURE_RECORD


def run(request: S02aExtractCadqueryAstRequest) -> S02aExtractCadqueryAstResult:
    """Extract AST structure for the programs in the supplied normalized parts."""

    rows: list[dict[str, Any]] = []
    for path in request.normalized_part_paths:
        table = pq.read_table(
            path,
            columns=[
                "program_id",
                "program_sha256",
                "normalization_version",
                "canonical_text",
            ],
        )
        rows.extend(table.to_pylist())
    rows.sort(key=lambda row: row["program_sha256"])
    rows = [
        row
        for row in rows
        if shard_for(row["program_sha256"], request.shard_count) == request.shard_index
    ]

    ast_rows: dict[str, list[dict[str, Any]]] = {name: [] for name in AST_TABLES}
    failure_rows: list[dict[str, Any]] = []
    success_count = 0

    output = Path(request.output_directory)
    part_directory = (
        output
        / "parts"
        / f"shard-{request.shard_index:02d}-{request.artifact_identity_sha256}"
    )
    failure_part = (
        output
        / "failures"
        / f"shard-{request.shard_index:02d}-{request.artifact_identity_sha256}.parquet"
    )
    part_directory.parent.mkdir(parents=True, exist_ok=True)
    success_tracker = FlushTracker(request.flush_interval_ms, request.flush_rows)
    failure_tracker = FlushTracker(request.flush_interval_ms, request.flush_rows)

    writer = PartWriter()

    def write_part(complete: bool) -> None:
        if any(ast_rows.values()):
            tables = {
                name: table_from_rows(ast_rows.get(name, []), schema)
                for name, schema in AST_TABLES.items()
            }
            writer.submit(
                lambda: _write_tables(part_directory, tables, request, complete)
            )
        if failure_rows:
            table = table_from_rows(failure_rows, FAILURE_RECORD)
            metadata = {
                "cadqa.pipeline_stage": PIPELINE_STAGE,
                "cadqa.shard": f"{request.shard_index:02d}-of-{request.shard_count:02d}",
                "cadqa.artifact_identity_sha256": request.artifact_identity_sha256,
                "cadqa.schema_version": AST_SCHEMA_VERSION,
                "cadqa.generator_version": request.generator_version,
                "cadqa.complete": "true" if complete else "false",
            }
            writer.submit(lambda: write_parquet_atomic(failure_part, table, metadata))

    def flush_if_due() -> None:
        if success_tracker.due() or failure_tracker.due():
            write_part(False)
            success_tracker.reset()
            failure_tracker.reset()

    try:
        for row in rows:
            extractor = Extractor(
                row["program_id"],
                row["program_sha256"],
                row["normalization_version"],
            )
            try:
                result = extractor.extract(row["canonical_text"])
            except AstRejection as exc:
                rejected = ProgramAst(
                    row["program_id"],
                    row["program_sha256"],
                    row["normalization_version"],
                )
                rejected.program_rows.append(
                    {
                        "program_id": row["program_id"],
                        "program_sha256": row["program_sha256"],
                        "normalization_version": row["normalization_version"],
                        "extractor_version": EXTRACTOR_VERSION,
                        "ast_schema_version": AST_SCHEMA_VERSION,
                        "canonicalization_version": CANONICALIZATION_VERSION,
                        "ast_status": "failure",
                        "import_alias": None,
                        "ast_extraction_result_sha256": None,
                        "failure_kind": exc.reason,
                        "failure_message": exc.detail,
                        "failure_line": exc.line,
                    }
                )
                ast_rows["ast_program.parquet"].extend(rejected.program_rows)
                ast_rows["ast_failures.parquet"].append(
                    {
                        "program_id": row["program_id"],
                        "program_sha256": row["program_sha256"],
                        "failure_kind": exc.reason,
                        "message": exc.detail,
                        "source_line": exc.line,
                    }
                )
                failure_rows.append(
                    failure_record(
                        row["program_id"],
                        row["program_sha256"],
                        exc.reason,
                        exc.detail,
                        exc.line,
                    )
                )
                failure_tracker.add()
                flush_if_due()
                continue
            success_count += 1
            ast_rows["ast_program.parquet"].extend(result.program_rows)
            ast_rows["ast_operations.parquet"].extend(result.operations)
            ast_rows["ast_aliases.parquet"].extend(result.aliases)
            ast_rows["ast_workplanes.parquet"].extend(result.workplanes)
            ast_rows["ast_profiles.parquet"].extend(result.profiles)
            ast_rows["ast_paths.parquet"].extend(result.paths)
            ast_rows["ast_selectors.parquet"].extend(result.selectors)
            success_tracker.add()
            flush_if_due()

        write_part(True)
    finally:
        writer.close()
    part_path = str(part_directory) if any(ast_rows.values()) else ""
    failure_path = str(failure_part) if failure_rows else ""
    return S02aExtractCadqueryAstResult(
        ast_part_directory=part_path,
        failure_part_path=failure_path,
        success_count=success_count,
        failure_count=len(failure_rows),
        ast_schema_version=AST_SCHEMA_VERSION,
    )


def _write_tables(
    part_directory: Path,
    tables: Mapping[str, pa.Table],
    request: S02aExtractCadqueryAstRequest,
    complete: bool = True,
) -> None:
    part_directory.parent.mkdir(parents=True, exist_ok=True)
    temporary = part_directory.parent / f".{part_directory.name}.tmp-{uuid.uuid4().hex}"
    temporary.mkdir(parents=True, exist_ok=False)
    try:
        for file_name in AST_TABLES:
            write_parquet_atomic(
                temporary / file_name,
                tables[file_name],
                {
                    "cadqa.pipeline_stage": PIPELINE_STAGE,
                    "cadqa.shard": f"{request.shard_index:02d}-of-{request.shard_count:02d}",
                    "cadqa.artifact_identity_sha256": request.artifact_identity_sha256,
                    "cadqa.schema_version": AST_SCHEMA_VERSION,
                    "cadqa.generator_version": request.generator_version,
                    "cadqa.complete": "true" if complete else "false",
                },
            )
        descriptor = os.open(temporary, os.O_RDONLY)
        try:
            os.fsync(descriptor)
        finally:
            os.close(descriptor)
        replace_directory(temporary, part_directory)
    finally:
        if temporary.exists():
            shutil.rmtree(temporary, ignore_errors=True)
