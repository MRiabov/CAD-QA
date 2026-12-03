"""Typed contracts for the evaluation run directory.

The runner writes JSON only for control documents: ``manifest.json``,
``attempts.jsonl``, ``responses/trial-NNN.jsonl``, ``transcripts/...``, and
``report.json``. A transcript is a JSONL event stream. Grading and report
tables stay Parquet and are owned by the existing grader and the report writer.
The published session trace under ``traces/`` is JSONL because the Hub's trace
viewer reads that format; it is derived from the transcript, not a second
record.

The field names and statuses are the contract in
``docs/eval/implementation/runner.md`` and ``report.md``; this module is their
executable form.
"""

from __future__ import annotations

from datetime import datetime
from enum import StrEnum
from typing import Any

from pydantic import BaseModel, ConfigDict, Field

from eval.constants import MAX_TOOL_TURNS


class Mode(StrEnum):
    """The LLM harness mode: the tool set plus the environment."""

    NO_TOOLS = "no_tools"
    NUMPY = "numpy"
    CADQUERY = "cadquery"


class Split(StrEnum):
    """The release split a task belongs to."""

    TRAIN = "train"
    VALIDATION = "validation"
    TEST = "test"


class ServiceTier(StrEnum):
    """The provider scheduling tier requested for every completion.

    ``flex`` is the cheaper, best-effort tier (DeepInfra bills it at 0.8x and
    may hold a request for up to ten minutes before answering 429); ``priority``
    is the premium tier. OpenAI-compatible endpoints that do not know the
    parameter either ignore it or ignore the value, so the served tier is read
    back from the response rather than assumed.
    """

    DEFAULT = "default"
    FLEX = "flex"
    PRIORITY = "priority"


class ReasoningEffort(StrEnum):
    """The provider's reasoning-depth control, when the endpoint has one.

    DeepInfra accepts these values on ``reasoning_effort``. ``none`` turns
    thinking off; the other values raise the reasoning budget. The value is
    part of the run identity, so an unset field is not silently replaced by a
    provider default on resume.
    """

    NONE = "none"
    MINIMAL = "minimal"
    LOW = "low"
    MEDIUM = "medium"
    HIGH = "high"
    XHIGH = "xhigh"
    MAX = "max"


class AnswerFormat(StrEnum):
    """The answer representation the prompt asks the LLM model to return."""

    MULTIPLE_CHOICE = "multiple_choice"
    NUMBER = "number"
    INTEGER = "integer"
    BOOLEAN = "boolean"
    COORDINATE = "coordinate"
    BOUNDING_BOX = "bounding_box"
    STRUCTURED = "structured"


class AttemptStatus(StrEnum):
    """The terminal status of one launch of a trial."""

    COMPLETED = "completed"
    NO_SUBMISSION = "no_submission"
    INFRASTRUCTURE_FAILURE = "infrastructure_failure"


class RunStatus(StrEnum):
    """The lifecycle state recorded in the manifest."""

    RUNNING = "running"
    COMPLETE = "complete"
    STOPPED = "stopped"


class CellLabel(StrEnum):
    """The failure-rule label of one report cell."""

    STRONG_FAILURE = "strong_failure"
    CONSISTENT_FAILURE = "consistent_failure"
    NOT_FAILURE = "not_failure"
    UNDERPOWERED = "underpowered"
    NOT_ESCALATED = "not_escalated"


class TranscriptEvent(StrEnum):
    """One event kind in a trial transcript."""

    SYSTEM = "system"
    USER = "user"
    ASSISTANT = "assistant"
    TOOL_CALL = "tool_call"
    TOOL_RESULT = "tool_result"
    NUDGE = "nudge"
    ERROR = "error"


class PromptOnlyRow(BaseModel):
    """One row of the answer-free prompt-only view."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1, max_length=200)
    split: Split
    prompt: str = Field(min_length=1)
    prompt_sha256: str = Field(min_length=64, max_length=64)
    answer_format: AnswerFormat
    answer_meaning: str = Field(min_length=1, max_length=200)
    answer_schema_version: str = Field(min_length=1, max_length=100)


class ReleaseTaskMeta(BaseModel):
    """The scheduling columns the runner reads from the release table.

    This is not the task context. It is reduced to the declared slice values
    before a task is materialized; no answer column is read.
    """

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1, max_length=200)
    split: Split
    task_reasoning_step_count: int = Field(ge=1)
    target_category: str = Field(min_length=1, max_length=200)
    clue_types: list[str] = Field(default_factory=list)
    clue_operations: list[str] = Field(default_factory=list)
    answer_format: AnswerFormat
    answer_meaning: str = Field(min_length=1, max_length=200)


class ModelConfig(BaseModel):
    """The model configuration loaded from ``eval/configs/<name>.toml``."""

    model_config = ConfigDict(extra="forbid")

    base_url: str = Field(min_length=1, max_length=500)
    model: str = Field(min_length=1, max_length=300)
    api_key_env: str = Field(min_length=1, max_length=100)
    temperature: float = Field(default=1.0, ge=0.0, le=2.0)
    seed: int | None = Field(default=None, ge=0)
    max_tokens: int = Field(default=128_000, ge=1)
    request_timeout_s: float = Field(default=120.0, gt=0.0)
    service_tier: ServiceTier | None = Field(default=None)
    reasoning_effort: ReasoningEffort | None = Field(default=None)
    stream: bool = Field(default=True)


class Decoding(BaseModel):
    """The decoding settings that are part of the run identity."""

    model_config = ConfigDict(extra="forbid")

    temperature: float = Field(ge=0.0, le=2.0)
    seed: int | None = Field(default=None, ge=0)
    max_tokens: int = Field(ge=1)
    reasoning_effort: ReasoningEffort | None = Field(default=None)
    stream: bool = Field(default=True)


class ModelIdentity(BaseModel):
    """The endpoint, LLM model id, and scheduling tier that produced a run."""

    model_config = ConfigDict(extra="forbid")

    base_url: str = Field(min_length=1, max_length=500)
    model: str = Field(min_length=1, max_length=300)
    service_tier: ServiceTier | None = Field(default=None)


class RunIdentity(BaseModel):
    """The immutable inputs that decide whether a run can resume."""

    model_config = ConfigDict(extra="forbid")

    prompt_only_sha256: str = Field(min_length=64, max_length=64)
    model: ModelIdentity
    decoding: Decoding
    mode: Mode
    trials: int = Field(ge=1)
    max_tool_turns: int = Field(default=MAX_TOOL_TURNS, ge=1)
    max_shell_calls: int | None = Field(default=None, ge=1)
    mode_env_digest: str = Field(min_length=1, max_length=200)
    system_prompt_sha256: str = Field(min_length=64, max_length=64)
    tool_schema_sha256: str = Field(min_length=64, max_length=64)
    task_set_sha256: str = Field(min_length=64, max_length=64)
    sandbox_policy_version: str = Field(min_length=1, max_length=200)
    code_commit: str = Field(min_length=1, max_length=200)


class RunSelection(BaseModel):
    """The deterministic task selection for one run."""

    model_config = ConfigDict(extra="forbid")

    split: Split
    limit: int | None = Field(default=None, ge=1)
    sample_seed: int = Field(default=0, ge=0)
    trials: int = Field(default=10, ge=1)
    task_ids: list[str] | None = None


class ShellResult(BaseModel):
    """The result of one ``shell`` tool call."""

    model_config = ConfigDict(extra="forbid")

    exit_code: int
    stdout: str = ""
    stderr: str = ""
    timed_out: bool = False


class ToolCall(BaseModel):
    """One tool call emitted by the LLM model."""

    model_config = ConfigDict(extra="forbid")

    id: str = Field(min_length=1)
    name: str = Field(min_length=1)
    arguments: dict[str, Any] = Field(default_factory=dict)


class ChatMessage(BaseModel):
    """One chat message in the tool loop."""

    model_config = ConfigDict(extra="forbid")

    role: str = Field(pattern="^(system|user|assistant|tool)$")
    content: str | None = None
    tool_calls: list[ToolCall] | None = None
    tool_call_id: str | None = None
    name: str | None = None


class Completion(BaseModel):
    """One provider completion."""

    model_config = ConfigDict(extra="forbid")

    content: str = ""
    reasoning: str = ""
    tool_calls: list[ToolCall] = Field(default_factory=list)
    prompt_tokens: int = Field(default=0, ge=0)
    completion_tokens: int = Field(default=0, ge=0)
    cost_usd: float | None = Field(default=None, ge=0.0)
    service_tier: ServiceTier | None = Field(default=None)


class TranscriptEntry(BaseModel):
    """One line in a trial transcript."""

    model_config = ConfigDict(extra="forbid")

    event: TranscriptEvent
    timestamp: datetime
    text: str = ""
    reasoning: str = ""
    tool_name: str = ""
    tool_call_id: str = ""
    arguments: dict[str, Any] | None = None
    result: ShellResult | None = None
    prompt_tokens: int | None = Field(default=None, ge=0)
    completion_tokens: int | None = Field(default=None, ge=0)
    cost_usd: float | None = Field(default=None, ge=0.0)
    service_tier: ServiceTier | None = Field(default=None)


class Attempt(BaseModel):
    """One line in ``attempts.jsonl``."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1, max_length=200)
    trial: int = Field(ge=0)
    mode: Mode
    status: AttemptStatus
    reason: str = Field(default="", max_length=2000)
    retry_index: int = Field(default=0, ge=0)
    started_at: datetime
    duration_ms: int = Field(ge=0)
    tool_calls: int = Field(ge=0)
    prompt_tokens: int = Field(ge=0)
    completion_tokens: int = Field(ge=0)
    cost_usd: float | None = Field(default=None, ge=0.0)
    response: str = ""


class ResponseLine(BaseModel):
    """One line in ``responses/trial-NNN.jsonl``."""

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1, max_length=200)
    response: str


class RunManifest(BaseModel):
    """``manifest.json``: run identity and live counts."""

    model_config = ConfigDict(extra="forbid")

    run_id: str = Field(min_length=1, max_length=200)
    identity: RunIdentity
    status: RunStatus
    created_at: datetime
    updated_at: datetime
    prompt_only_path: str = Field(min_length=1)
    release_path: str = Field(default="", max_length=5000)
    model_config_path: str = Field(default="")
    mode: Mode
    trials: int = Field(ge=1)
    task_count: int = Field(ge=0)
    task_ids: list[str] = Field(default_factory=list)
    attempt_count: int = Field(default=0, ge=0)
    completed_count: int = Field(default=0, ge=0)
    no_submission_count: int = Field(default=0, ge=0)
    infrastructure_failure_count: int = Field(default=0, ge=0)
    cost_usd: float = Field(default=0.0, ge=0.0)
    stopped_reason: str = Field(default="", max_length=2000)


class CellResult(BaseModel):
    """One mode-by-slice cell in ``report.json``."""

    model_config = ConfigDict(extra="forbid")

    mode: Mode
    slice_name: str = Field(min_length=1, max_length=100)
    slice_value: str = Field(min_length=1, max_length=300)
    tasks: int = Field(ge=0)
    outcomes: int = Field(ge=0)
    correct: int = Field(ge=0)
    rate: float | None = Field(default=None, ge=0.0, le=1.0)
    interval_low: float | None = Field(default=None, ge=0.0, le=1.0)
    interval_high: float | None = Field(default=None, ge=0.0, le=1.0)
    label: CellLabel
    five_trial_tasks: int = Field(default=0, ge=0)
    ten_trial_tasks: int = Field(default=0, ge=0)


class TransitionRow(BaseModel):
    """One row of the mode transition table."""

    model_config = ConfigDict(extra="forbid")

    pattern: str = Field(min_length=1, max_length=200)
    tasks: int = Field(ge=0)
    reading: str = Field(min_length=1, max_length=500)


class Report(BaseModel):
    """``report.json``: the failure-rule output for one or more mode runs."""

    model_config = ConfigDict(extra="forbid")

    run_ids: list[str] = Field(min_length=1)
    generated_at: datetime
    cells: list[CellResult] = Field(default_factory=list)
    transitions: list[TransitionRow] = Field(default_factory=list)
    total_tasks: int = Field(ge=0)
    total_outcomes: int = Field(ge=0)
    total_correct: int = Field(ge=0)
    cost_usd: float = Field(default=0.0, ge=0.0)
