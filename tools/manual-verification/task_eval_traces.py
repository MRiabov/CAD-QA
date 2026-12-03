"""Read an evaluation run's trial transcripts for the dataset browser.

The browser joins an evaluation run to its task list by ``task_id``. This
module builds that join from the run's own record: ``attempts.jsonl`` names the
attempts, ``transcripts/<task_id>/<trial>.jsonl`` holds each attempt's event
stream, and ``grades/trial-NNN.parquet`` holds the grade the runner wrote. It
projects one attempt into the message stream an agent viewer renders; it does
not re-grade an answer or write into the run.

The transcript is read directly rather than the derived ``traces/`` export: the
transcript is the record and carries the typed tool result and per-completion
usage, while the export is a deterministic projection that may not exist. The
message projection here follows the same chat roles the export uses.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import sys
from collections import defaultdict
from collections.abc import Iterable
from datetime import datetime
from enum import StrEnum
from pathlib import Path
from typing import Any

_REPOSITORY_ROOT = Path(__file__).resolve().parents[2]
if str(_REPOSITORY_ROOT) not in sys.path:
    sys.path.insert(0, str(_REPOSITORY_ROOT))

from pydantic import BaseModel, ConfigDict, Field
from task_filters import BadRequest, TaskFilter, int_param, str_param
from task_release import EvalRunFacet, TaskRow, TaskSummary

from eval.contracts import (
    Attempt,
    AttemptStatus,
    Mode,
    RunStatus,
    TranscriptEntry,
    TranscriptEvent,
)
from eval.errors import InputError
from eval.grading import read_run_grades
from eval.runs import RunDirectory
from eval.text import tool_text
from eval.traces import attempts as split_transcript_attempts


class EvalTraceVerdict(StrEnum):
    """How one attempt reads in the switcher.

    ``pass`` and ``fail`` come from the grade; ``error`` is an infrastructure
    failure, which is not an LLM-model outcome; ``ungraded`` is a terminal
    attempt the run never graded.
    """

    PASS = "pass"
    FAIL = "fail"
    ERROR = "error"
    UNGRADED = "ungraded"


class EvalTraceToolCall(BaseModel):
    """One tool call attached to an assistant message."""

    model_config = ConfigDict(extra="forbid")

    id: str = Field(min_length=1)
    name: str = Field(min_length=1)
    arguments: dict[str, Any] = Field(default_factory=dict)


class EvalTraceMessage(BaseModel):
    """One rendered message in an attempt stream.

    The fields are the rendered chat roles, not the transcript event names: a
    transcript ``nudge`` is a user message with message kind ``nudge``, and
    an ``error`` is a system message with message kind ``error``.
    """

    model_config = ConfigDict(extra="forbid")

    role: str = Field(pattern="^(system|user|assistant|tool)$")
    content: str = ""
    reasoning: str = ""
    message_kind: str | None = Field(default=None, pattern="^(nudge|error)$")
    tool_calls: list[EvalTraceToolCall] = Field(default_factory=list)
    tool_call_id: str = ""
    tool_name: str = ""
    exit_code: int | None = None
    timed_out: bool = False
    timestamp: datetime
    prompt_tokens: int | None = Field(default=None, ge=0)
    completion_tokens: int | None = Field(default=None, ge=0)
    cost_usd: float | None = Field(default=None, ge=0.0)
    service_tier: str | None = None


class EvalRunSummary(BaseModel):
    """One configured evaluation run."""

    model_config = ConfigDict(extra="forbid")

    run_id: str = Field(min_length=1)
    mode: Mode
    llm_model: str = Field(min_length=1)
    status: RunStatus


class TaskTraceSummary(BaseModel):
    """One attempt, as the eval trace switcher lists it."""

    model_config = ConfigDict(extra="forbid")

    run_id: str = Field(min_length=1)
    mode: Mode
    llm_model: str = Field(min_length=1)
    trial: int = Field(ge=0)
    retry_index: int = Field(ge=0)
    attempt_status: AttemptStatus
    grade_status: str | None = Field(default=None, min_length=1)
    verdict: EvalTraceVerdict
    tool_calls: int = Field(ge=0)
    duration_ms: int = Field(ge=0)
    prompt_tokens: int = Field(ge=0)
    completion_tokens: int = Field(ge=0)
    cost_usd: float | None = Field(default=None, ge=0.0)
    started_at: datetime
    reason: str = Field(default="", max_length=2000)


class TaskTracePage(BaseModel):
    """Every terminal attempt for one task across the configured runs."""

    model_config = ConfigDict(extra="forbid")

    available: bool
    reason: str | None = Field(default=None)
    runs: list[EvalRunSummary] = Field(default_factory=list)
    traces: list[TaskTraceSummary] = Field(default_factory=list)


class TaskTraceDetail(BaseModel):
    """One attempt's summary and rendered message stream."""

    model_config = ConfigDict(extra="forbid")

    summary: TaskTraceSummary
    messages: list[EvalTraceMessage] = Field(default_factory=list)


def _verdict(attempt: Attempt, grade: str | None) -> EvalTraceVerdict:
    """Project one attempt's status and grade onto the switcher verdict."""

    if attempt.status is AttemptStatus.INFRASTRUCTURE_FAILURE:
        return EvalTraceVerdict.ERROR
    match grade:
        case None:
            return EvalTraceVerdict.UNGRADED
        case "correct":
            return EvalTraceVerdict.PASS
        case _:
            return EvalTraceVerdict.FAIL


def _tool_call(entry: TranscriptEntry) -> EvalTraceToolCall:
    return EvalTraceToolCall(
        id=entry.tool_call_id or "call",
        name=entry.tool_name or "tool",
        arguments=entry.arguments or {},
    )


def project_messages(entries: list[TranscriptEntry]) -> list[EvalTraceMessage]:
    """Project one attempt's transcript chunk onto rendered chat messages.

    A tool call belongs to the assistant message that emitted it, so it is
    attached there; a call without a preceding assistant message keeps its own
    empty assistant message rather than being dropped.
    """

    messages: list[EvalTraceMessage] = []
    for entry in entries:
        match entry.event:
            case TranscriptEvent.SYSTEM:
                messages.append(
                    EvalTraceMessage(
                        role="system",
                        content=entry.text,
                        timestamp=entry.timestamp,
                    )
                )
            case TranscriptEvent.USER:
                messages.append(
                    EvalTraceMessage(
                        role="user",
                        content=entry.text,
                        timestamp=entry.timestamp,
                    )
                )
            case TranscriptEvent.NUDGE:
                messages.append(
                    EvalTraceMessage(
                        role="user",
                        content=entry.text,
                        message_kind="nudge",
                        timestamp=entry.timestamp,
                    )
                )
            case TranscriptEvent.ASSISTANT:
                messages.append(
                    EvalTraceMessage(
                        role="assistant",
                        content=entry.text,
                        reasoning=entry.reasoning,
                        timestamp=entry.timestamp,
                        prompt_tokens=entry.prompt_tokens,
                        completion_tokens=entry.completion_tokens,
                        cost_usd=entry.cost_usd,
                        service_tier=(
                            entry.service_tier.value
                            if entry.service_tier is not None
                            else None
                        ),
                    )
                )
            case TranscriptEvent.TOOL_CALL:
                call = _tool_call(entry)
                previous = messages[-1] if messages else None
                if (
                    previous is not None
                    and previous.role == "assistant"
                    and previous.message_kind is None
                ):
                    previous.tool_calls.append(call)
                else:
                    messages.append(
                        EvalTraceMessage(
                            role="assistant",
                            tool_calls=[call],
                            timestamp=entry.timestamp,
                        )
                    )
            case TranscriptEvent.TOOL_RESULT:
                messages.append(
                    EvalTraceMessage(
                        role="tool",
                        content=(
                            tool_text(entry.result) if entry.result is not None else ""
                        ),
                        tool_call_id=entry.tool_call_id,
                        tool_name=entry.tool_name,
                        exit_code=(
                            entry.result.exit_code if entry.result is not None else None
                        ),
                        timed_out=(
                            entry.result.timed_out
                            if entry.result is not None
                            else False
                        ),
                        timestamp=entry.timestamp,
                    )
                )
            case TranscriptEvent.ERROR:
                messages.append(
                    EvalTraceMessage(
                        role="system",
                        content=entry.text,
                        message_kind="error",
                        timestamp=entry.timestamp,
                    )
                )
    return messages


class _EvalRun:
    """One evaluation run directory and its indexed attempts."""

    def __init__(self, root: Path) -> None:
        self.directory = RunDirectory(root)
        manifest = self.directory.read_manifest()
        if manifest is None:
            raise InputError(f"{root} has no manifest; it is not an evaluation run")
        self.manifest = manifest
        self.attempts = self.directory.read_attempts()
        self.grades = read_run_grades(self.directory)
        self.terminal_retries: dict[tuple[str, int], int] = {}
        for attempt in self.attempts:
            key = (attempt.task_id, attempt.trial)
            self.terminal_retries[key] = max(
                self.terminal_retries.get(key, -1),
                attempt.retry_index,
            )

    def summary(self, attempt: Attempt) -> TaskTraceSummary:
        grade = self.grades.get((attempt.trial, attempt.task_id))
        if self.terminal_retries.get((attempt.task_id, attempt.trial)) != (
            attempt.retry_index
        ):
            grade = None
        return TaskTraceSummary(
            run_id=self.manifest.run_id,
            mode=attempt.mode,
            llm_model=self.manifest.identity.model.model,
            trial=attempt.trial,
            retry_index=attempt.retry_index,
            attempt_status=attempt.status,
            grade_status=grade,
            verdict=_verdict(attempt, grade),
            tool_calls=attempt.tool_calls,
            duration_ms=attempt.duration_ms,
            prompt_tokens=attempt.prompt_tokens,
            completion_tokens=attempt.completion_tokens,
            cost_usd=attempt.cost_usd,
            started_at=attempt.started_at,
            reason=attempt.reason,
        )

    def run_summary(self) -> EvalRunSummary:
        return EvalRunSummary(
            run_id=self.manifest.run_id,
            mode=self.manifest.mode,
            llm_model=self.manifest.identity.model.model,
            status=self.manifest.status,
        )

    def chunk(
        self, task_id: str, trial: int, retry_index: int
    ) -> list[TranscriptEntry]:
        entries = self.directory.read_transcript(task_id, trial)
        chunks = split_transcript_attempts(entries)
        if retry_index < len(chunks):
            return chunks[retry_index]
        return []


class EvalTraceIndex:
    """The configured evaluation runs, joined to tasks by ``task_id``."""

    def __init__(self, run_dirs: list[Path]) -> None:
        self.runs = [_EvalRun(Path(run_dir)) for run_dir in run_dirs]
        self.by_task: dict[str, list[tuple[int, _EvalRun, Attempt]]] = defaultdict(list)
        for run_index, run in enumerate(self.runs):
            for attempt in run.attempts:
                self.by_task[attempt.task_id].append((run_index, run, attempt))

    @property
    def available(self) -> bool:
        return bool(self.runs)

    def has_traces(self, task_id: str) -> bool:
        """Whether any configured run recorded an attempt for the task."""

        return bool(self.by_task.get(task_id))

    def task_run_ids(self, task_id: str) -> set[str]:
        """The ids of the runs that recorded an attempt for the task."""

        return {
            self.runs[run_index].manifest.run_id
            for run_index, _, _ in self.by_task.get(task_id, [])
        }

    def task_harnesses(self, task_id: str) -> set[str]:
        """The modes of the runs that recorded an attempt for the task."""

        return {
            self.runs[run_index].manifest.mode.value
            for run_index, _, _ in self.by_task.get(task_id, [])
        }

    def counts(self, task_id: str) -> tuple[int, int]:
        """The task's trials and attempts across the configured runs.

        A trial is one ``(run, trial)`` pair, so the same trial number in two
        runs is two trials and a retried trial stays one. An attempt is one
        ledger row, so a retried trial counts more attempts than trials.
        """

        entries = self.by_task.get(task_id, [])
        trials = {(run_index, attempt.trial) for run_index, _, attempt in entries}
        return len(trials), len(entries)

    def _run(self, run_id: str) -> _EvalRun | None:
        return next(
            (run for run in self.runs if run.manifest.run_id == run_id),
            None,
        )

    def task(self, task_id: str) -> TaskTracePage:
        """Every terminal attempt for the task, ordered by run, trial, retry."""

        if not self.runs:
            return TaskTracePage(
                available=False,
                reason="no evaluation run configured; pass --eval-run",
            )
        entries = sorted(
            self.by_task.get(task_id, []),
            key=lambda entry: (
                entry[0],
                entry[2].trial,
                entry[2].retry_index,
            ),
        )
        return TaskTracePage(
            available=True,
            runs=[run.run_summary() for run in self.runs],
            traces=[run.summary(attempt) for _, run, attempt in entries],
        )

    def session(
        self, task_id: str, run_id: str, trial: int, retry_index: int
    ) -> TaskTraceDetail:
        """One attempt's summary and rendered stream, or ``KeyError``."""

        run = self._run(run_id)
        if run is None:
            raise KeyError(run_id)
        attempt = next(
            (
                candidate
                for candidate in run.attempts
                if candidate.task_id == task_id
                and candidate.trial == trial
                and candidate.retry_index == retry_index
            ),
            None,
        )
        if attempt is None:
            raise KeyError(f"{run_id}/{task_id}/{trial}/{retry_index}")
        return TaskTraceDetail(
            summary=run.summary(attempt),
            messages=project_messages(run.chunk(task_id, trial, retry_index)),
        )


def task_has_traces(index: EvalTraceIndex | None, task_id: str) -> bool:
    """Whether a configured run recorded an attempt for the task."""

    return index is not None and index.has_traces(task_id)


def task_harnesses(index: EvalTraceIndex | None, task_id: str) -> set[str]:
    """The harness modes that ran the task, or none without a configured run."""

    return index.task_harnesses(task_id) if index is not None else set()


def task_run_ids(index: EvalTraceIndex | None, task_id: str) -> set[str]:
    """The configured runs that recorded an attempt for the task."""

    return index.task_run_ids(task_id) if index is not None else set()


def filter_trace_rows(
    index: EvalTraceIndex | None, rows: list[TaskRow], filters: TaskFilter
) -> list[TaskRow]:
    """Keep the rows the presence and harness filters select.

    The presence value is a three-state switch: absent keeps a row, and without
    a configured run no row has an eval trace. The harness list keeps a row one
    of the named modes ran.
    """

    if filters.eval_traces is None and not filters.harnesses and not filters.runs:
        return rows
    wanted = set(filters.harnesses)
    wanted_runs = set(filters.runs)
    kept: list[TaskRow] = []
    for row in rows:
        present = task_has_traces(index, row.task_id)
        if filters.eval_traces is not None and present is not filters.eval_traces:
            continue
        if wanted and not wanted & task_harnesses(index, row.task_id):
            continue
        if wanted_runs and not wanted_runs & task_run_ids(index, row.task_id):
            continue
        kept.append(row)
    return kept


def run_facets(
    index: EvalTraceIndex | None, task_ids: Iterable[str]
) -> list[EvalRunFacet]:
    """The configured runs that recorded an attempt for the given rows.

    The index is the run's position in the configured run list, which is the
    number the eval trace pane and the task filter both show.
    """

    if index is None:
        return []
    ran = {run_id for task_id in task_ids for run_id in index.task_run_ids(task_id)}
    return [
        EvalRunFacet(
            run_id=run.manifest.run_id, mode=run.manifest.mode.value, index=position
        )
        for position, run in enumerate(index.runs, start=1)
        if run.manifest.run_id in ran
    ]


def label_traces(index: EvalTraceIndex | None, tasks: list[TaskSummary]) -> None:
    """Write each card's eval trace trial and attempt counts in place.

    A card carries the counts its configured runs recorded for the task, so the
    task list can tell which tasks the eval trace pane has a session for
    without opening the pane.
    """

    if index is None:
        return
    for task in tasks:
        task.eval_trace_trials, task.eval_trace_attempts = index.counts(task.task_id)


def task_traces(index: EvalTraceIndex | None, task_id: str) -> TaskTracePage:
    """The task's attempts, or the reason the pane is unavailable."""

    if index is None:
        return TaskTracePage(
            available=False,
            reason="no evaluation run configured; pass --eval-run",
        )
    return index.task(task_id)


def task_trace(
    index: EvalTraceIndex | None, query: dict[str, list[str]]
) -> TaskTraceDetail:
    """One attempt selected by the request's task, run, trial, and retry."""

    task_id = str_param(query, "task_id")
    run_id = str_param(query, "run_id")
    trial = int_param(query, "trial", -1)
    retry_index = int_param(query, "retry", -1)
    if not task_id or not run_id or trial < 0 or retry_index < 0:
        raise BadRequest("task_id, run_id, trial, and retry are required")
    if index is None:
        raise BadRequest("no evaluation run configured; pass --eval-run")
    return index.session(task_id, run_id, trial, retry_index)
