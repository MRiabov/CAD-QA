"""Publish a run's trial transcripts in the Hub's session trace format.

The transcript under ``transcripts/`` is the append-only evidence a run writes
while it works. This module projects each trial into the Hub's Session Trace
Simple Format (``STS-Format``), one JSONL file per trial, so a published run
opens in the Hub trace viewer and in a reader of the same shape without a
bespoke parser.

The projection is one-way and deterministic: the same transcript and ledger
produce the same file bytes, so regenerating it never invents a record. The
format's own fields are ``role``, ``content``, ``reasoningContent``,
``toolCalls``, ``toolCallId``, and ``timestamp``; the runner's fields
(``promptTokens``, ``completionTokens``, ``costUsd``, ``serviceTier``,
``exitCode``, ``timedOut``) sit beside them and are ignored by a viewer that
does not know them.
"""

from __future__ import annotations

import json
from dataclasses import dataclass
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

from eval.contracts import (
    Attempt,
    RunManifest,
    TranscriptEntry,
    TranscriptEvent,
)
from eval.errors import InputError
from eval.runs import RunDirectory, atomic_write, safe_task_id, trace_filename
from eval.text import tool_text

HARNESS_ID = "cadqa.eval"
REPOSITORY_URL = "https://github.com/MRiabov/CAD-QA"
CONTRACT_URL = f"{REPOSITORY_URL}/blob/main/docs/eval/implementation/runner.md"


@dataclass(frozen=True)
class ExportedTraces:
    """Where a run's session traces were written, and how many."""

    directory: Path
    sessions: int


def _epoch_ms(value: datetime) -> int:
    moment = value if value.tzinfo is not None else value.replace(tzinfo=UTC)
    return int(moment.timestamp() * 1000)


def _tool_call(entry: TranscriptEntry) -> dict[str, Any]:
    return {
        "id": entry.tool_call_id,
        "function": {
            "name": entry.tool_name,
            "arguments": json.dumps(entry.arguments or {}, separators=(",", ":")),
        },
    }


def _assistant_message(entry: TranscriptEntry) -> dict[str, Any]:
    message: dict[str, Any] = {
        "role": "assistant",
        "content": entry.text,
        "timestamp": _epoch_ms(entry.timestamp),
    }
    if entry.reasoning:
        message["reasoningContent"] = entry.reasoning
    if entry.prompt_tokens is not None:
        message["promptTokens"] = entry.prompt_tokens
    if entry.completion_tokens is not None:
        message["completionTokens"] = entry.completion_tokens
    if entry.cost_usd is not None:
        message["costUsd"] = entry.cost_usd
    if entry.service_tier is not None:
        message["serviceTier"] = entry.service_tier.value
    return message


def _tool_message(entry: TranscriptEntry) -> dict[str, Any]:
    message: dict[str, Any] = {
        "role": "tool",
        "toolCallId": entry.tool_call_id,
        "content": tool_text(entry.result) if entry.result is not None else "",
        "timestamp": _epoch_ms(entry.timestamp),
    }
    if entry.result is not None:
        message["exitCode"] = entry.result.exit_code
        message["timedOut"] = entry.result.timed_out
    return message


def messages(entries: list[TranscriptEntry]) -> list[dict[str, Any]]:
    """Project one attempt's event stream onto the trace message list.

    A tool call belongs to the assistant message that emitted it, so a call
    entry is attached to the assistant message directly before it. A call
    without such a message keeps its own empty assistant message rather than
    being dropped.
    """

    projected: list[dict[str, Any]] = []
    for entry in entries:
        match entry.event:
            case TranscriptEvent.SYSTEM:
                projected.append(
                    {
                        "role": "system",
                        "content": entry.text,
                        "timestamp": _epoch_ms(entry.timestamp),
                    }
                )
            case TranscriptEvent.USER:
                projected.append(
                    {
                        "role": "user",
                        "content": entry.text,
                        "timestamp": _epoch_ms(entry.timestamp),
                    }
                )
            case TranscriptEvent.NUDGE:
                projected.append(
                    {
                        "role": "user",
                        "content": entry.text,
                        "kind": "nudge",
                        "timestamp": _epoch_ms(entry.timestamp),
                    }
                )
            case TranscriptEvent.ASSISTANT:
                projected.append(_assistant_message(entry))
            case TranscriptEvent.TOOL_CALL:
                call = _tool_call(entry)
                if projected and projected[-1]["role"] == "assistant":
                    projected[-1].setdefault("toolCalls", []).append(call)
                else:
                    projected.append(
                        {
                            "role": "assistant",
                            "content": "",
                            "toolCalls": [call],
                            "timestamp": _epoch_ms(entry.timestamp),
                        }
                    )
            case TranscriptEvent.TOOL_RESULT:
                projected.append(_tool_message(entry))
            case TranscriptEvent.ERROR:
                projected.append(
                    {
                        "role": "system",
                        "content": entry.text,
                        "kind": "error",
                        "timestamp": _epoch_ms(entry.timestamp),
                    }
                )
    return projected


def attempts(entries: list[TranscriptEntry]) -> list[list[TranscriptEntry]]:
    """Split one transcript file into one chunk per launched attempt.

    A retried attempt appends a fresh system message to the trial's transcript,
    so the stream carries two sessions. Each chunk lines up with the ledger row
    at the same retry index.
    """

    chunks: list[list[TranscriptEntry]] = []
    for entry in entries:
        if entry.event is TranscriptEvent.SYSTEM and chunks and chunks[-1]:
            chunks.append([])
        if not chunks:
            chunks.append([])
        chunks[-1].append(entry)
    return chunks


def session_header(
    manifest: RunManifest, attempt: Attempt, retry_index: int
) -> dict[str, Any]:
    """Build the first line of one trace: the session header and its metadata."""

    identity = manifest.identity
    header: dict[str, Any] = {
        "type": "session",
        "harness": HARNESS_ID,
        "id": f"{manifest.run_id}/{attempt.task_id}/trial-{attempt.trial:03d}"
        + (f"/retry-{retry_index}" if retry_index else ""),
        "name": f"{attempt.task_id} ({attempt.mode.value}, trial {attempt.trial})"
        + (f" retry {retry_index}" if retry_index else ""),
        "run_id": manifest.run_id,
        "task_id": attempt.task_id,
        "trial": attempt.trial,
        "retry_index": retry_index,
        "mode": attempt.mode.value,
        "status": attempt.status.value,
        "model": identity.model.model,
        "prompt_tokens": attempt.prompt_tokens,
        "completion_tokens": attempt.completion_tokens,
        "duration_ms": attempt.duration_ms,
        "started_at": attempt.started_at.isoformat(),
        "response": attempt.response,
    }
    if identity.model.service_tier is not None:
        header["service_tier"] = identity.model.service_tier.value
    if attempt.cost_usd is not None:
        header["cost_usd"] = attempt.cost_usd
    if attempt.reason:
        header["reason"] = attempt.reason
    return header


def _session_file(header: dict[str, Any], entries: list[TranscriptEntry]) -> str:
    lines = [
        header,
        *({"type": "message", "message": message} for message in messages(entries)),
    ]
    return "".join(json.dumps(line, ensure_ascii=False) + "\n" for line in lines)


def dataset_card(manifest: RunManifest) -> str:
    """Build the dataset card that makes the trace directory a Hub dataset."""

    identity = manifest.identity
    return f"""---
tags:
- agent-traces
- cad
- cadquery
pretty_name: CAD-QA evaluation traces
---

# CAD-QA evaluation traces

One `*.jsonl` file per trial, in the Hub's
[Session Trace Simple Format](https://huggingface.co/docs/hub/en/session-traces-format)
with `harness` `{HARNESS_ID}`: a `session` header line, then one `message` line
per chat message. Assistant messages carry `reasoningContent` and `toolCalls`;
tool messages carry `toolCallId`. The runner's own fields (`promptTokens`,
`completionTokens`, `costUsd`, `serviceTier`, `exitCode`, `timedOut`, `status`,
`response`) sit beside the standard ones and are ignored by a viewer that does
not know them.

A trace holds the task prompt, the harness system prompt, the LLM model's
reasoning and output, and the sandbox command output. It holds no gold answer,
choice list, tolerance, or scoring rule.

Recorded run `{manifest.run_id}`: `{identity.model.model}` in `{manifest.mode.value}`
mode, {manifest.trials} trial(s) over {manifest.task_count} task(s),
{manifest.attempt_count} attempt(s), {manifest.cost_usd:.4f} USD. Harness
contract: {CONTRACT_URL}
"""


def export_traces(run_dir: RunDirectory, out: Path | None = None) -> ExportedTraces:
    """Write the run's session traces, overwriting an earlier export.

    ``out`` defaults to the run's ``traces`` directory. A run never exports on
    its own: the transcript is the record, and publishing is a decision.
    """

    directory = out or run_dir.traces_dir
    manifest = run_dir.read_manifest()
    if manifest is None:
        raise InputError(f"{run_dir.root} has no manifest; it is not a run directory")
    ledger = {
        (attempt.task_id, attempt.trial, attempt.retry_index): attempt
        for attempt in run_dir.read_attempts()
    }
    sessions = 0
    for task_id in manifest.task_ids:
        for trial in range(manifest.trials):
            if not run_dir.transcript_path(task_id, trial).exists():
                continue
            chunks = attempts(run_dir.read_transcript(task_id, trial))
            for retry_index, chunk in enumerate(chunks):
                attempt = ledger.get((task_id, trial, retry_index))
                if attempt is None:
                    continue
                header = session_header(manifest, attempt, retry_index)
                atomic_write(
                    directory
                    / safe_task_id(task_id)
                    / trace_filename(trial, retry_index),
                    _session_file(header, chunk),
                )
                sessions += 1
    atomic_write(directory / "README.md", dataset_card(manifest))
    return ExportedTraces(directory=directory, sessions=sessions)
