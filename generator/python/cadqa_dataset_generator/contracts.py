"""Typed contracts for the JSON documents exchanged with the Go orchestrator.

The Go orchestrator and the Python worker share no process memory. Bulk data
crosses the boundary as typed Parquet tables; the small control request and
response documents cross standard input and standard output as JSON. This module
is the Python executable form of those documents. The checked-in JSON Schema
files under ``contracts/worker/v1/`` are the language-neutral form.

Each pipeline stage doc owns the meaning of each field. A contract change here
is a schema change: bump :data:`WORKER_PROTOCOL_VERSION` for a breaking change
and regenerate the schema.
"""

from __future__ import annotations

from typing import Any, NamedTuple, Self

from pydantic import BaseModel, ConfigDict, Field, model_validator

from cadqa_dataset_generator.flush import DEFAULT_FLUSH_INTERVAL_MS, DEFAULT_FLUSH_ROWS

# The wire version of the request and response documents. It is independent of
# pipeline stage schema versions and of the generator version.
WORKER_PROTOCOL_VERSION = 1


class WorkerError(BaseModel):
    """A structured worker error returned as data."""

    model_config = ConfigDict(title="WorkerError", extra="forbid")

    code: str = Field(min_length=1, max_length=100)
    message: str = Field(min_length=1, max_length=2000)


class WorkerResponse(BaseModel):
    """The one JSON document a worker writes to standard output.

    A response is either a success carrying ``result`` or a failure carrying
    ``error``. The validator keeps the two shapes from being mixed.
    """

    model_config = ConfigDict(title="WorkerResponse", extra="forbid")

    ok: bool
    protocol_version: int = Field(ge=1)
    result: dict[str, Any] | None = None
    error: WorkerError | None = None

    @model_validator(mode="after")
    def _check_outcome(self) -> Self:
        if self.ok:
            if self.result is None:
                raise ValueError("a successful worker response requires result")
            if self.error is not None:
                raise ValueError("a successful worker response cannot carry error")
        else:
            if self.error is None:
                raise ValueError("a failed worker response requires error")
            if self.result is not None:
                raise ValueError("a failed worker response cannot carry result")
        return self


class PipelineStageRequest(BaseModel):
    """Fields every pipeline stage request carries for the part metadata."""

    model_config = ConfigDict(extra="forbid")

    artifact_identity_sha256: str = Field(default="", max_length=64)
    generator_version: str = Field(default="", max_length=200)


class S01dNormalizeProgramsRequest(PipelineStageRequest):
    """The 01d request: which program pool parts to normalize and where to write."""

    model_config = ConfigDict(title="S01dNormalizeProgramsRequest")

    program_pool_part_paths: list[str] = Field(min_length=1)
    output_directory: str = Field(min_length=1)
    shard_index: int = Field(ge=0)
    shard_count: int = Field(default=1, ge=1)
    flush_interval_ms: int = Field(default=DEFAULT_FLUSH_INTERVAL_MS, ge=1)
    flush_rows: int = Field(default=DEFAULT_FLUSH_ROWS, ge=1)


class S01dNormalizeProgramsResult(BaseModel):
    """The 01d result: the written parts, their counts, and the normalization version."""

    model_config = ConfigDict(title="S01dNormalizeProgramsResult", extra="forbid")

    normalized_part_path: str = Field(default="", max_length=4000)
    failure_part_path: str = Field(default="", max_length=4000)
    normalized_count: int = Field(ge=0)
    failure_count: int = Field(ge=0)
    normalization_version: str = Field(min_length=1)


class S01dNormalizeProgramsContract(BaseModel):
    """The 01d request and result pair, exported as one JSON Schema document."""

    model_config = ConfigDict(title="S01dNormalizeProgramsContract")

    request: S01dNormalizeProgramsRequest
    result: S01dNormalizeProgramsResult


class S02aExtractCadqueryAstRequest(PipelineStageRequest):
    """The 02a request: which normalized programs to extract and where to write."""

    model_config = ConfigDict(title="S02aExtractCadqueryAstRequest")

    normalized_part_paths: list[str] = Field(min_length=1)
    output_directory: str = Field(min_length=1)
    shard_index: int = Field(ge=0)
    shard_count: int = Field(default=1, ge=1)
    flush_interval_ms: int = Field(default=DEFAULT_FLUSH_INTERVAL_MS, ge=1)
    flush_rows: int = Field(default=DEFAULT_FLUSH_ROWS, ge=1)


class S02aExtractCadqueryAstResult(BaseModel):
    """The 02a result: the AST table directory and the failure part."""

    model_config = ConfigDict(title="S02aExtractCadqueryAstResult", extra="forbid")

    ast_part_directory: str = Field(default="", max_length=4000)
    failure_part_path: str = Field(default="", max_length=4000)
    success_count: int = Field(ge=0)
    failure_count: int = Field(ge=0)
    ast_schema_version: str = Field(min_length=1)


class S02aExtractCadqueryAstContract(BaseModel):
    """The 02a request and result pair."""

    model_config = ConfigDict(title="S02aExtractCadqueryAstContract")

    request: S02aExtractCadqueryAstRequest
    result: S02aExtractCadqueryAstResult


class S02bExecuteCadqueryRequest(PipelineStageRequest):
    """The 02b request: one normalized program and its AST result."""

    model_config = ConfigDict(title="S02bExecuteCadqueryRequest")

    normalized_part_path: str = Field(min_length=1)
    ast_part_directory: str = Field(min_length=1)
    output_directory: str = Field(min_length=1)
    timeout_seconds: int = Field(default=30, gt=0)
    memory_limit_bytes: int = Field(default=2 * 1024 * 1024 * 1024, gt=0)
    implementation_scope: str = Field(default="p0", min_length=1)
    max_anchor_class_size: int = Field(ge=1)
    probe_grid_mm: float = Field(gt=0)
    probe_sampling_tolerance_mm: float = Field(gt=0)
    probe_offset_limit_mm: float = Field(gt=0)
    probe_attempt_limit: int = Field(ge=1)


class S02bExecuteCadqueryResult(BaseModel):
    """The 02b result: the runtime table directory or the failure part."""

    model_config = ConfigDict(title="S02bExecuteCadqueryResult", extra="forbid")

    runtime_part_directory: str = ""
    failure_part_path: str = ""
    runtime_status: str = Field(pattern=r"^(success|failure)$")
    worker_ready_ms: int | None = Field(default=None, ge=0)
    execution_wall_ms: int | None = Field(default=None, ge=0)
    cpu_ms: int | None = Field(default=None, ge=0)
    peak_rss_bytes: int | None = Field(default=None, ge=0)


class S02bExecuteCadqueryContract(BaseModel):
    """The 02b request and result pair."""

    model_config = ConfigDict(title="S02bExecuteCadqueryContract")

    request: S02bExecuteCadqueryRequest
    result: S02bExecuteCadqueryResult


class PipelineStageContract(NamedTuple):
    """The request and result models for one pipeline stage."""

    request: type[BaseModel]
    result: type[BaseModel]


PIPELINE_STAGE_CONTRACTS: dict[str, PipelineStageContract] = {
    "01d_normalize_programs": PipelineStageContract(
        request=S01dNormalizeProgramsRequest,
        result=S01dNormalizeProgramsResult,
    ),
    "02a_extract_cadquery_ast": PipelineStageContract(
        request=S02aExtractCadqueryAstRequest,
        result=S02aExtractCadqueryAstResult,
    ),
    "02b_execute_cadquery": PipelineStageContract(
        request=S02bExecuteCadqueryRequest,
        result=S02bExecuteCadqueryResult,
    ),
}

# The models exported to `contracts/worker/v1/`. The key is the file stem.
SCHEMA_MODELS: dict[str, type[BaseModel]] = {
    "envelope": WorkerResponse,
    "s01d_normalize_programs": S01dNormalizeProgramsContract,
    "s02a_extract_cadquery_ast": S02aExtractCadqueryAstContract,
    "s02b_execute_cadquery": S02bExecuteCadqueryContract,
}
