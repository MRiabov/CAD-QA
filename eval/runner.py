"""The evaluation run and its tool loop."""

from __future__ import annotations

import random
import threading
import time
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor, as_completed
from dataclasses import dataclass
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

from eval.constants import (
    FORCED_SUBMIT_TIMEOUT_S,
    MAX_INFRASTRUCTURE_RETRIES,
    MAX_TOOL_TURNS,
    TRIAL_WALL_CLOCK_S,
)
from eval.contracts import (
    Attempt,
    AttemptStatus,
    ChatMessage,
    Completion,
    Decoding,
    Mode,
    ModelConfig,
    ModelIdentity,
    PromptOnlyRow,
    ReleaseTaskMeta,
    RunIdentity,
    RunManifest,
    RunSelection,
    RunStatus,
    ServiceTier,
    ShellResult,
    ToolCall,
    TranscriptEntry,
    TranscriptEvent,
)
from eval.errors import ConfigError, InputError, ProviderError, SandboxError
from eval.prompts import (
    BASH_TOOL_NAME,
    PromptSet,
    answer_instruction,
    build_system_prompt,
    nudge_text,
    prompt_set_sha256,
    run_tool_catalog,
    serialize_submission,
    tool_catalog_key,
    tool_schema_sha256,
)
from eval.providers.base import ChatProvider, ProviderContext
from eval.runs import RunDirectory, is_terminal
from eval.sandbox.base import Sandbox
from eval.selection import (
    read_prompt_only,
    read_release_meta,
    select_tasks,
    sha256_file,
    task_set_sha256,
)
from eval.text import tool_text, truncate_output


@dataclass(frozen=True)
class RunRequest:
    """Everything one run needs before its first attempt."""

    prompt_only_path: Path
    release_path: Path | None
    mode: Mode
    model: ModelConfig
    selection: RunSelection
    output_dir: Path
    provider: ChatProvider
    prompt_set: PromptSet
    sandbox_factory: Callable[[], Sandbox] | None = None
    model_config_path: str = ""
    code_commit: str = "unknown"
    mode_env_digest: str = "none"
    max_cost_usd: float | None = 40.0
    require_reported_cost: bool = False
    llm_concurrency: int = 100
    shell_concurrency: int = 8
    max_tool_turns: int = MAX_TOOL_TURNS
    max_shell_calls: int | None = None
    sleep: Callable[[float], None] = time.sleep


def _iso_now() -> datetime:
    return datetime.now(UTC)


def _backoff_sleep(request: RunRequest, retry_index: int) -> None:
    delay = min(2.0**retry_index, 30.0) + random.uniform(0.0, 1.0)
    request.sleep(delay)


def _cost_of(attempts: list[Attempt]) -> float:
    return sum(attempt.cost_usd or 0.0 for attempt in attempts)


def _counts(attempts: list[Attempt]) -> tuple[int, int, int]:
    completed = sum(
        1 for attempt in attempts if attempt.status is AttemptStatus.COMPLETED
    )
    no_submission = sum(
        1 for attempt in attempts if attempt.status is AttemptStatus.NO_SUBMISSION
    )
    infrastructure = sum(
        1
        for attempt in attempts
        if attempt.status is AttemptStatus.INFRASTRUCTURE_FAILURE
    )
    return completed, no_submission, infrastructure


def _identity(
    request: RunRequest,
    tool_catalog: dict[str, dict[str, Any]],
    task_ids: list[str],
) -> RunIdentity:
    return RunIdentity(
        prompt_only_sha256=sha256_file(request.prompt_only_path),
        model=ModelIdentity(
            base_url=request.model.base_url,
            model=request.model.model,
            service_tier=request.model.service_tier,
        ),
        decoding=Decoding(
            temperature=request.model.temperature,
            seed=request.model.seed,
            max_tokens=request.model.max_tokens,
            reasoning_effort=request.model.reasoning_effort,
            stream=request.model.stream,
        ),
        mode=request.mode,
        trials=request.selection.trials,
        max_tool_turns=request.max_tool_turns,
        max_shell_calls=request.max_shell_calls,
        mode_env_digest=request.mode_env_digest,
        system_prompt_sha256=prompt_set_sha256(request.prompt_set),
        tool_schema_sha256=tool_schema_sha256(tool_catalog),
        task_set_sha256=task_set_sha256(task_ids),
        sandbox_policy_version="none"
        if request.mode is Mode.NO_TOOLS
        else "llm-sandbox-bubblewrap-v1",
        code_commit=request.code_commit,
    )


def _manifest(
    request: RunRequest,
    identity: RunIdentity,
    selected: list[PromptOnlyRow],
    attempts: list[Attempt],
    *,
    status: RunStatus,
    stopped_reason: str = "",
    created_at: datetime | None = None,
) -> RunManifest:
    completed, no_submission, infrastructure = _counts(attempts)
    return RunManifest(
        run_id=request.output_dir.name,
        identity=identity,
        status=status,
        created_at=created_at or _iso_now(),
        updated_at=_iso_now(),
        prompt_only_path=str(request.prompt_only_path),
        release_path=str(request.release_path or ""),
        model_config_path=request.model_config_path,
        mode=request.mode,
        trials=request.selection.trials,
        task_count=len(selected),
        task_ids=[row.task_id for row in selected],
        attempt_count=len(attempts),
        completed_count=completed,
        no_submission_count=no_submission,
        infrastructure_failure_count=infrastructure,
        cost_usd=_cost_of(attempts),
        stopped_reason=stopped_reason,
    )


def _write_manifest(
    run_dir: RunDirectory,
    request: RunRequest,
    identity: RunIdentity,
    selected: list[PromptOnlyRow],
    *,
    status: RunStatus,
    stopped_reason: str = "",
    created_at: datetime | None = None,
) -> None:
    attempts = run_dir.read_attempts()
    run_dir.write_manifest(
        _manifest(
            request,
            identity,
            selected,
            attempts,
            status=status,
            stopped_reason=stopped_reason,
            created_at=created_at,
        )
    )


def _transcript(
    run_dir: RunDirectory,
    task_id: str,
    trial: int,
    event: TranscriptEvent,
    *,
    text: str = "",
    reasoning: str = "",
    tool_name: str = "",
    tool_call_id: str = "",
    arguments: dict[str, Any] | None = None,
    result: ShellResult | None = None,
    prompt_tokens: int | None = None,
    completion_tokens: int | None = None,
    cost_usd: float | None = None,
    service_tier: ServiceTier | None = None,
) -> None:
    run_dir.append_transcript(
        task_id,
        trial,
        TranscriptEntry(
            event=event,
            timestamp=_iso_now(),
            text=text,
            reasoning=reasoning,
            tool_name=tool_name,
            tool_call_id=tool_call_id,
            arguments=arguments,
            result=result,
            prompt_tokens=prompt_tokens,
            completion_tokens=completion_tokens,
            cost_usd=cost_usd,
            service_tier=service_tier,
        ),
    )


def _submission_text(task: PromptOnlyRow, call: ToolCall) -> str:
    return serialize_submission(task.answer_format, call.arguments)


def _command_of(call: ToolCall) -> str:
    command = call.arguments.get("command", "")
    return command if isinstance(command, str) else str(command)


def _record_completion(
    request: RunRequest,
    run_dir: RunDirectory,
    task_id: str,
    trial: int,
    completion: Completion,
    messages: list[ChatMessage],
) -> tuple[int, int, float | None, str]:
    """Record one completion and return its token, cost, and text deltas."""

    if (
        request.require_reported_cost
        and completion.cost_usd is None
        and request.max_cost_usd is not None
    ):
        raise ConfigError(
            "the endpoint reported no cost; it is not eligible for a capped study"
        )
    _transcript(
        run_dir,
        task_id,
        trial,
        TranscriptEvent.ASSISTANT,
        text=completion.content,
        reasoning=completion.reasoning,
        prompt_tokens=completion.prompt_tokens,
        completion_tokens=completion.completion_tokens,
        cost_usd=completion.cost_usd,
        service_tier=completion.service_tier,
    )
    messages.append(
        ChatMessage(
            role="assistant",
            content=completion.content or None,
            tool_calls=completion.tool_calls or None,
        )
    )
    return (
        completion.prompt_tokens,
        completion.completion_tokens,
        completion.cost_usd,
        completion.content or "",
    )


def execute_attempt(
    request: RunRequest,
    task: PromptOnlyRow,
    trial: int,
    tool_catalog: dict[str, dict[str, Any]],
    sandbox: Sandbox | None,
    run_dir: RunDirectory,
) -> Attempt:
    """Run one trial once, without the retry loop."""

    started = _iso_now()
    started_monotonic = time.monotonic()
    messages = [
        ChatMessage(
            role="system",
            content=(
                build_system_prompt(request.prompt_set, request.mode)
                + "\n\n"
                + answer_instruction(request.prompt_set, task.answer_format)
            ),
        ),
        ChatMessage(role="user", content=task.prompt),
    ]
    _transcript(
        run_dir,
        task.task_id,
        trial,
        TranscriptEvent.SYSTEM,
        text=messages[0].content or "",
    )
    _transcript(
        run_dir,
        task.task_id,
        trial,
        TranscriptEvent.USER,
        text=task.prompt,
    )

    prompt_tokens = 0
    completion_tokens = 0
    cost_usd: float | None = None
    tool_calls = 0
    shell_calls_used = 0
    tool_turns = 0
    turns = 0
    last_content = ""
    deadline = started_monotonic + TRIAL_WALL_CLOCK_S
    max_turns = 1 if request.mode is Mode.NO_TOOLS else request.max_tool_turns + 1
    nudge_after = max(1, request.max_tool_turns - 2)
    nudged_limit = False
    submission_attempted = False
    submit_tool = tool_catalog[tool_catalog_key(task)]
    submit_name = submit_tool["function"]["name"]
    tools = (
        [tool_catalog[BASH_TOOL_NAME], submit_tool]
        if request.mode is not Mode.NO_TOOLS
        else [submit_tool]
    )

    def _completed(answer: str) -> Attempt:
        return Attempt(
            task_id=task.task_id,
            trial=trial,
            mode=request.mode,
            status=AttemptStatus.COMPLETED,
            started_at=started,
            duration_ms=int((time.monotonic() - started_monotonic) * 1000),
            tool_calls=tool_calls,
            prompt_tokens=prompt_tokens,
            completion_tokens=completion_tokens,
            cost_usd=cost_usd,
            response=answer,
        )

    while turns < max_turns and time.monotonic() < deadline:
        turns += 1
        submission_turn = request.mode is not Mode.NO_TOOLS and turns == max_turns
        if submission_turn:
            submission_attempted = True
            messages.append(
                ChatMessage(role="user", content=request.prompt_set.forced_submit)
            )
            _transcript(
                run_dir,
                task.task_id,
                trial,
                TranscriptEvent.NUDGE,
                text=request.prompt_set.forced_submit,
            )
        completion = request.provider.complete(
            messages,
            [submit_tool] if submission_turn else tools,
            ProviderContext(task_id=task.task_id, trial=trial, turn=turns - 1),
            force_tool=submit_name if submission_turn else None,
            timeout_s=FORCED_SUBMIT_TIMEOUT_S if submission_turn else None,
        )
        added_prompt, added_completion, added_cost, content = _record_completion(
            request, run_dir, task.task_id, trial, completion, messages
        )
        prompt_tokens += added_prompt
        completion_tokens += added_completion
        if added_cost is not None:
            cost_usd = (cost_usd or 0.0) + added_cost
        last_content = content or last_content

        if not completion.tool_calls:
            if request.mode is Mode.NO_TOOLS or submission_turn:
                break
            messages.append(
                ChatMessage(
                    role="user",
                    content=nudge_text(
                        request.prompt_set,
                        max(0, request.max_tool_turns - tool_turns),
                        request.max_tool_turns,
                    ),
                )
            )
            _transcript(
                run_dir,
                task.task_id,
                trial,
                TranscriptEvent.NUDGE,
                text=messages[-1].content or "",
            )
            continue

        calls = completion.tool_calls
        for call in calls:
            _transcript(
                run_dir,
                task.task_id,
                trial,
                TranscriptEvent.TOOL_CALL,
                tool_name=call.name,
                tool_call_id=call.id,
                arguments=call.arguments,
            )

        submit_call = next((call for call in calls if call.name == submit_name), None)
        if submit_call is not None:
            return _completed(_submission_text(task, submit_call))

        if submission_turn:
            break

        over_turn_budget = tool_turns >= request.max_tool_turns
        bash_calls: list[ToolCall] = (
            []
            if over_turn_budget
            else [call for call in calls if call.name == BASH_TOOL_NAME]
        )
        if request.max_shell_calls is None:
            batch = bash_calls
            refused: list[ToolCall] = []
        else:
            remaining_calls = max(0, request.max_shell_calls - shell_calls_used)
            batch = bash_calls[:remaining_calls]
            refused = bash_calls[remaining_calls:]
        results: dict[str, ShellResult] = {
            call.id: ShellResult(exit_code=127, stderr="tool call budget exhausted")
            for call in refused
        }
        if batch and sandbox is None:
            for call in batch:
                results[call.id] = ShellResult(
                    exit_code=127, stderr="bash is not available in this mode"
                )
        elif batch and sandbox is not None:
            commands = [_command_of(call) for call in batch]
            for call, raw in zip(batch, sandbox.run_shells(commands), strict=True):
                results[call.id] = ShellResult(
                    exit_code=raw.exit_code,
                    stdout=truncate_output(raw.stdout),
                    stderr=truncate_output(raw.stderr),
                    timed_out=raw.timed_out,
                )
        shell_calls_used += len(batch)

        for call in calls:
            if over_turn_budget:
                result = ShellResult(exit_code=127, stderr="tool turn budget exhausted")
            elif call.name == BASH_TOOL_NAME:
                result = results[call.id]
            else:
                result = ShellResult(
                    exit_code=127,
                    stderr=f"unknown tool {call.name!r}",
                )
            messages.append(
                ChatMessage(
                    role="tool",
                    content=tool_text(result),
                    tool_call_id=call.id,
                    name=call.name,
                )
            )
            _transcript(
                run_dir,
                task.task_id,
                trial,
                TranscriptEvent.TOOL_RESULT,
                tool_name=call.name,
                tool_call_id=call.id,
                result=result,
            )
            tool_calls += 1

        if over_turn_budget:
            break
        tool_turns += 1
        if (
            not nudged_limit
            and request.max_tool_turns > 2
            and tool_turns >= nudge_after
        ):
            nudged_limit = True
            messages.append(
                ChatMessage(
                    role="user",
                    content=nudge_text(
                        request.prompt_set,
                        max(0, request.max_tool_turns - tool_turns),
                        request.max_tool_turns,
                    ),
                )
            )
            _transcript(
                run_dir,
                task.task_id,
                trial,
                TranscriptEvent.NUDGE,
                text=messages[-1].content or "",
            )

    if request.mode is not Mode.NO_TOOLS and not submission_attempted:
        submission_attempted = True
        messages.append(
            ChatMessage(role="user", content=request.prompt_set.forced_submit)
        )
        _transcript(
            run_dir,
            task.task_id,
            trial,
            TranscriptEvent.NUDGE,
            text=request.prompt_set.forced_submit,
        )
        try:
            completion = request.provider.complete(
                messages,
                [submit_tool],
                ProviderContext(task_id=task.task_id, trial=trial, turn=turns),
                force_tool=submit_name,
                timeout_s=FORCED_SUBMIT_TIMEOUT_S,
            )
        except ProviderError as error:
            _transcript(
                run_dir,
                task.task_id,
                trial,
                TranscriptEvent.ERROR,
                text=f"forced submission failed: {error}",
            )
        else:
            added_prompt, added_completion, added_cost, content = _record_completion(
                request, run_dir, task.task_id, trial, completion, messages
            )
            prompt_tokens += added_prompt
            completion_tokens += added_completion
            if added_cost is not None:
                cost_usd = (cost_usd or 0.0) + added_cost
            last_content = content or last_content
            for call in completion.tool_calls:
                _transcript(
                    run_dir,
                    task.task_id,
                    trial,
                    TranscriptEvent.TOOL_CALL,
                    tool_name=call.name,
                    tool_call_id=call.id,
                    arguments=call.arguments,
                )
            submit_call = next(
                (call for call in completion.tool_calls if call.name == submit_name),
                None,
            )
            if submit_call is not None:
                return _completed(_submission_text(task, submit_call))

    reason = "wall clock" if time.monotonic() >= deadline else "no submission"
    if submission_attempted:
        reason = f"{reason}; submission turn did not submit"
    return Attempt(
        task_id=task.task_id,
        trial=trial,
        mode=request.mode,
        status=AttemptStatus.NO_SUBMISSION,
        reason=reason,
        started_at=started,
        duration_ms=int((time.monotonic() - started_monotonic) * 1000),
        tool_calls=tool_calls,
        prompt_tokens=prompt_tokens,
        completion_tokens=completion_tokens,
        cost_usd=cost_usd,
        response=last_content,
    )


class _CostState:
    """The shared cost cap and stop flag for one run."""

    def __init__(self, cap: float | None, spent: float) -> None:
        self.cap = cap
        self.spent = spent
        self._lock = threading.Lock()
        self.stopped = threading.Event()

    def can_start(self) -> bool:
        with self._lock:
            if self.stopped.is_set():
                return False
            if self.cap is not None and self.spent >= self.cap:
                self.stopped.set()
                return False
            return True

    def add(self, cost: float | None) -> None:
        with self._lock:
            if cost:
                self.spent += cost
            if self.cap is not None and self.spent >= self.cap:
                self.stopped.set()


def run(request: RunRequest) -> RunDirectory:
    """Run or resume one mode over one selected task set."""

    if request.mode is not Mode.NO_TOOLS and request.sandbox_factory is None:
        raise ConfigError(f"{request.mode.value} mode needs a sandbox factory")
    if request.max_cost_usd is not None and request.max_cost_usd <= 0:
        raise ConfigError("--max-cost-usd must be positive")
    if request.llm_concurrency < 1:
        raise ConfigError("--llm-concurrency must be at least 1")
    if request.mode is not Mode.NO_TOOLS and request.shell_concurrency < 1:
        raise ConfigError("--shell-concurrency must be at least 1")
    if request.max_tool_turns < 1:
        raise ConfigError("--max-tool-turns must be at least 1")
    if request.max_shell_calls is not None and request.max_shell_calls < 1:
        raise ConfigError("--max-shell-calls must be at least 1")

    rows = read_prompt_only(request.prompt_only_path)
    meta: dict[str, ReleaseTaskMeta] = (
        read_release_meta(request.release_path) if request.release_path else {}
    )
    selected = select_tasks(rows, meta, request.selection)
    if not selected:
        raise InputError("the selection produced no tasks")

    tool_catalog = run_tool_catalog(request.mode, selected)
    identity = _identity(request, tool_catalog, [row.task_id for row in selected])
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    existing = run_dir.read_manifest()
    if existing is not None and existing.identity != identity:
        raise InputError(
            f"{request.output_dir} belongs to a different run identity; "
            "a changed identity starts a new run directory"
        )
    if existing is None and run_dir.read_attempts():
        raise InputError(
            f"{request.output_dir} has attempts but no manifest; "
            "refusing to append to an unidentified run"
        )
    created_at = existing.created_at if existing else _iso_now()
    _write_manifest(
        run_dir,
        request,
        identity,
        selected,
        status=RunStatus.RUNNING,
        created_at=created_at,
    )

    existing_attempts = run_dir.read_attempts()
    state = _CostState(request.max_cost_usd, _cost_of(existing_attempts))
    latest = run_dir.latest_attempts()
    keys: list[tuple[PromptOnlyRow, int]] = []
    for trial in range(request.selection.trials):
        for task in selected:
            attempt = latest.get((task.task_id, trial))
            if attempt is None or not is_terminal(attempt):
                keys.append((task, trial))

    def process(task: PromptOnlyRow, trial: int) -> None:
        latest_attempt = run_dir.latest_attempts().get((task.task_id, trial))
        if latest_attempt is not None and is_terminal(latest_attempt):
            return
        start_retry = (
            latest_attempt.retry_index + 1
            if latest_attempt is not None
            and latest_attempt.status is AttemptStatus.INFRASTRUCTURE_FAILURE
            else 0
        )
        for retry_index in range(start_retry, MAX_INFRASTRUCTURE_RETRIES + 1):
            if not state.can_start():
                return
            sandbox: Sandbox | None = None
            try:
                if (
                    request.mode is not Mode.NO_TOOLS
                    and request.sandbox_factory is not None
                ):
                    sandbox = request.sandbox_factory()
                attempt = execute_attempt(
                    request, task, trial, tool_catalog, sandbox, run_dir
                )
            except (ProviderError, SandboxError) as error:
                retryable = isinstance(error, SandboxError) or (
                    isinstance(error, ProviderError) and error.retryable
                )
                reason = str(error) if retryable else f"non-retryable: {error}"
                if isinstance(error, ProviderError) and (
                    error.partial_reasoning or error.partial_content
                ):
                    _transcript(
                        run_dir,
                        task.task_id,
                        trial,
                        TranscriptEvent.ASSISTANT,
                        text=error.partial_content,
                        reasoning=error.partial_reasoning,
                    )
                _transcript(
                    run_dir,
                    task.task_id,
                    trial,
                    TranscriptEvent.ERROR,
                    text=reason,
                )
                attempt = Attempt(
                    task_id=task.task_id,
                    trial=trial,
                    mode=request.mode,
                    status=AttemptStatus.INFRASTRUCTURE_FAILURE,
                    reason=reason,
                    retry_index=retry_index,
                    started_at=_iso_now(),
                    duration_ms=0,
                    tool_calls=0,
                    prompt_tokens=0,
                    completion_tokens=0,
                    cost_usd=None,
                    response="",
                )
                run_dir.append_attempt(attempt)
                state.add(attempt.cost_usd)
                run_dir.write_responses_from_ledger(selected, trial)
                _write_manifest(
                    run_dir,
                    request,
                    identity,
                    selected,
                    status=RunStatus.RUNNING,
                    created_at=created_at,
                )
                if not retryable or retry_index >= MAX_INFRASTRUCTURE_RETRIES:
                    break
                _backoff_sleep(request, retry_index)
                continue
            finally:
                if sandbox is not None:
                    sandbox.close()
            attempt.retry_index = retry_index
            run_dir.append_attempt(attempt)
            state.add(attempt.cost_usd)
            run_dir.write_responses_from_ledger(selected, trial)
            _write_manifest(
                run_dir,
                request,
                identity,
                selected,
                status=RunStatus.RUNNING,
                created_at=created_at,
            )
            break

    if request.llm_concurrency <= 1 or len(keys) <= 1:
        for task, trial in keys:
            process(task, trial)
    else:
        with ThreadPoolExecutor(max_workers=request.llm_concurrency) as pool:
            futures = [pool.submit(process, task, trial) for task, trial in keys]
            for future in as_completed(futures):
                future.result()

    attempts = run_dir.read_attempts()
    run_dir.write_manifest(
        _manifest(
            request,
            identity,
            selected,
            attempts,
            status=RunStatus.STOPPED if state.stopped.is_set() else RunStatus.COMPLETE,
            stopped_reason="cost cap" if state.stopped.is_set() else "",
            created_at=created_at,
        )
    )
    return run_dir
