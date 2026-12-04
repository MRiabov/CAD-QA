from __future__ import annotations

import json
from dataclasses import replace
from pathlib import Path
from typing import Any, override

from eval.contracts import (
    AnswerFormat,
    AttemptStatus,
    ChatMessage,
    Completion,
    Mode,
    ModelConfig,
    PromptOnlyRow,
    RunSelection,
    ShellResult,
    Split,
    ToolCall,
)
from eval.prompts import load_prompts, run_tool_catalog
from eval.providers.base import ProviderContext
from eval.providers.scripted import Responder, ScriptedProvider
from eval.runner import RunRequest, execute_attempt
from eval.runs import RunDirectory
from eval.sandbox.fake import FakeSandbox
from eval.tests.helpers import prompt_sha


class _RecordingProvider(ScriptedProvider):
    """A scripted provider that records the tool surface of every call."""

    def __init__(self, responder: Responder) -> None:
        super().__init__(responder)
        self.calls: list[dict[str, Any]] = []

    @override
    def complete(
        self,
        messages: list[ChatMessage],
        tools: list[dict[str, Any]],
        context: ProviderContext,
        *,
        force_tool: str | None = None,
        timeout_s: float | None = None,
    ) -> Completion:
        self.calls.append(
            {
                "turn": context.turn,
                "tools": [tool["function"]["name"] for tool in tools],
                "force_tool": force_tool,
                "timeout_s": timeout_s,
            }
        )
        return super().complete(
            messages,
            tools,
            context,
            force_tool=force_tool,
            timeout_s=timeout_s,
        )


def _task() -> PromptOnlyRow:
    prompt = "What is the volume?"
    return PromptOnlyRow(
        task_id="cadqatask:test-0",
        split=Split.TEST,
        prompt=prompt,
        prompt_sha256=prompt_sha(prompt),
        answer_format=AnswerFormat.NUMBER,
        answer_meaning="position",
        answer_schema_version="1",
    )


def _coordinate_task() -> PromptOnlyRow:
    prompt = "Where is the point?"
    return PromptOnlyRow(
        task_id="cadqatask:test-1",
        split=Split.TEST,
        prompt=prompt,
        prompt_sha256=prompt_sha(prompt),
        answer_format=AnswerFormat.COORDINATE,
        answer_meaning="position",
        answer_schema_version="1",
    )


def _structured_task() -> PromptOnlyRow:
    prompt = "What is the workplane frame?"
    return PromptOnlyRow(
        task_id="cadqatask:test-2",
        split=Split.TEST,
        prompt=prompt,
        prompt_sha256=prompt_sha(prompt),
        answer_format=AnswerFormat.STRUCTURED,
        answer_meaning="cadquery_workplane_state",
        answer_schema_version="cadqa-answer-v2",
    )


def _catalog(
    request: RunRequest, task: PromptOnlyRow | None = None
) -> dict[str, dict[str, Any]]:
    return run_tool_catalog(request.mode, [task or _task()])


def _request(tmp_path: Path, mode: Mode, provider: ScriptedProvider) -> RunRequest:
    return RunRequest(
        prompt_only_path=tmp_path / "prompt-only.parquet",
        release_path=None,
        mode=mode,
        model=ModelConfig(
            base_url="scripted://",
            model="scripted",
            api_key_env="SCRIPTED",
        ),
        selection=RunSelection(split=Split.TEST, trials=1),
        output_dir=tmp_path / "run",
        provider=provider,
        prompt_set=load_prompts(),
        max_cost_usd=None,
        code_commit="test",
        mode_env_digest="none",
    )


def _shell_then_submit(
    context: ProviderContext, messages: list[ChatMessage]
) -> Completion:
    del context
    if any(message.role == "tool" for message in messages):
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1",
                    name="submit_number",
                    arguments={"value": 1},
                )
            ]
        )
    return Completion(
        tool_calls=[
            ToolCall(
                id="shell-1",
                name="bash",
                arguments={"command": "python -c 'print(1)'"},
            )
        ]
    )


def _text_only(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
    del context, messages
    return Completion(content="no answer")


def _submit_with(value: Any) -> Responder:
    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1", name="submit_number", arguments={"value": value}
                )
            ]
        )

    return responder


def test_bash_then_submit(tmp_path: Path) -> None:
    sandbox = FakeSandbox(ShellResult(exit_code=0, stdout="ok"))
    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(_shell_then_submit))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert attempt.response == '{"answer": 1}'
    assert attempt.tool_calls == 1
    assert sandbox.commands == ["python -c 'print(1)'"]
    assert run_dir.transcript_path("cadqatask:test-0", 0).exists()


def test_tool_result_is_terminal_text(tmp_path: Path) -> None:
    sandbox = FakeSandbox(ShellResult(exit_code=2, stdout="partial\n", stderr="boom\n"))
    seen: list[str] = []

    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context
        tool_messages = [m for m in messages if m.role == "tool"]
        if tool_messages:
            seen.extend(message.content or "" for message in tool_messages)
            return Completion(
                tool_calls=[
                    ToolCall(
                        id="submit-1",
                        name="submit_number",
                        arguments={"value": 1},
                    )
                ]
            )
        return Completion(
            tool_calls=[
                ToolCall(id="bash-1", name="bash", arguments={"command": "false"})
            ]
        )

    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(responder))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)
    assert seen == ["partial\nboom\n[exit code 2]"]


def test_parallel_bash_calls_run_as_one_batch(tmp_path: Path) -> None:
    sandbox = FakeSandbox(
        responder=lambda command: ShellResult(exit_code=0, stdout=command)
    )

    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context
        if any(message.role == "tool" for message in messages):
            return Completion(
                tool_calls=[
                    ToolCall(
                        id="submit-1",
                        name="submit_number",
                        arguments={"value": 1},
                    )
                ]
            )
        return Completion(
            tool_calls=[
                ToolCall(
                    id=f"bash-{i}", name="bash", arguments={"command": f"step-{i}"}
                )
                for i in range(3)
            ]
        )

    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(responder))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert attempt.tool_calls == 3
    assert sandbox.commands == ["step-0", "step-1", "step-2"]
    assert sandbox.batches == [["step-0", "step-1", "step-2"]]


def test_many_bash_calls_in_one_turn_all_run(tmp_path: Path) -> None:
    sandbox = FakeSandbox(ShellResult(exit_code=0))

    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context
        if any(message.role == "tool" for message in messages):
            return Completion(
                tool_calls=[
                    ToolCall(
                        id="submit-1",
                        name="submit_number",
                        arguments={"value": 1},
                    )
                ]
            )
        return Completion(
            tool_calls=[
                ToolCall(id=f"bash-{i}", name="bash", arguments={"command": f"c{i}"})
                for i in range(12)
            ]
        )

    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(responder))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)

    # One assistant turn carries 12 bash calls. They all run; the turn budget,
    # not the number of calls in the turn, is what ends the tool loop.
    assert attempt.status is AttemptStatus.COMPLETED
    assert attempt.tool_calls == 12
    assert sandbox.commands == [f"c{i}" for i in range(12)]


def test_ten_tool_turns_leave_one_turn_to_submit(tmp_path: Path) -> None:
    sandbox = FakeSandbox(ShellResult(exit_code=0))
    model_turns = 0

    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        nonlocal model_turns
        del context, messages
        model_turns += 1
        if model_turns <= 10:
            return Completion(
                tool_calls=[
                    ToolCall(
                        id=f"bash-{model_turns}",
                        name="bash",
                        arguments={"command": f"c{model_turns}"},
                    )
                ]
            )
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1",
                    name="submit_number",
                    arguments={"value": 1},
                )
            ]
        )

    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(responder))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert attempt.tool_calls == 10
    assert model_turns == 11
    assert sandbox.commands == [f"c{i}" for i in range(1, 11)]


def test_the_submission_turn_offers_only_submit(tmp_path: Path) -> None:
    sandbox = FakeSandbox(ShellResult(exit_code=0))

    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        return Completion(
            tool_calls=[
                ToolCall(id="bash-1", name="bash", arguments={"command": "false"})
            ]
        )

    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(responder))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)

    # Ten tool-use turns run; the eleventh turn offers only submit_number, so
    # the bash call is recorded but not executed.
    assert len(sandbox.commands) == 10
    assert attempt.status is AttemptStatus.NO_SUBMISSION
    assert attempt.tool_calls == 10
    entries = [
        json.loads(line)
        for line in run_dir.transcript_path("cadqatask:test-0", 0)
        .read_text()
        .splitlines()
    ]
    nudges = [entry for entry in entries if entry["event"] == "nudge"]
    assert any("submission turn" in entry["text"] for entry in nudges)
    refusals = [
        entry
        for entry in entries
        if entry["event"] == "tool_result"
        and entry["result"]["stderr"] == "tool turn budget exhausted"
    ]
    assert refusals == []


def test_the_submission_turn_is_forced_to_submit(tmp_path: Path) -> None:
    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        return Completion(content="still thinking")

    provider = _RecordingProvider(responder)
    request = _request(tmp_path, Mode.NUMPY, provider)
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(
        request,
        _task(),
        0,
        _catalog(request),
        FakeSandbox(ShellResult(exit_code=0)),
        run_dir,
    )

    assert attempt.status is AttemptStatus.NO_SUBMISSION
    last = provider.calls[-1]
    assert last["tools"] == ["submit_number"]
    assert last["force_tool"] == "submit_number"
    assert last["timeout_s"] == 120.0


def test_one_shell_call_and_one_submission_turn(tmp_path: Path) -> None:
    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del messages
        if context.turn == 0:
            return Completion(
                tool_calls=[
                    ToolCall(id="bash-1", name="bash", arguments={"command": "first"}),
                    ToolCall(id="bash-2", name="bash", arguments={"command": "second"}),
                ]
            )
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1",
                    name="submit_number",
                    arguments={"value": 1},
                )
            ]
        )

    provider = ScriptedProvider(responder)
    request = replace(
        _request(tmp_path, Mode.CADQUERY, provider),
        max_tool_turns=1,
        max_shell_calls=1,
    )
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    sandbox = FakeSandbox(ShellResult(exit_code=0))
    attempt = execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert sandbox.commands == ["first"]
    assert attempt.tool_calls == 2
    entries = [
        json.loads(line)
        for line in run_dir.transcript_path("cadqatask:test-0", 0)
        .read_text()
        .splitlines()
    ]
    refused = [
        entry
        for entry in entries
        if entry["event"] == "tool_result"
        and entry["result"]["stderr"] == "tool call budget exhausted"
    ]
    assert len(refused) == 1


def test_the_tool_turn_budget_is_a_run_setting(tmp_path: Path) -> None:
    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del messages
        if context.turn < 2:
            return Completion(
                tool_calls=[
                    ToolCall(
                        id=f"bash-{context.turn}",
                        name="bash",
                        arguments={"command": f"c{context.turn}"},
                    )
                ]
            )
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1",
                    name="submit_number",
                    arguments={"value": 1},
                )
            ]
        )

    request = replace(
        _request(tmp_path, Mode.CADQUERY, ScriptedProvider(responder)),
        max_tool_turns=2,
    )
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    sandbox = FakeSandbox(ShellResult(exit_code=0))
    attempt = execute_attempt(request, _task(), 0, _catalog(request), sandbox, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert sandbox.commands == ["c0", "c1"]


def test_text_without_submit_is_no_submission(tmp_path: Path) -> None:
    request = _request(tmp_path, Mode.NO_TOOLS, ScriptedProvider(_text_only))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, _catalog(request), None, run_dir)
    assert attempt.status is AttemptStatus.NO_SUBMISSION
    assert attempt.response == "no answer"


def test_a_typed_submission_is_serialized(tmp_path: Path) -> None:
    request = _request(tmp_path, Mode.NO_TOOLS, ScriptedProvider(_submit_with(25.13)))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, _catalog(request), None, run_dir)
    assert attempt.status is AttemptStatus.COMPLETED
    assert attempt.response == '{"answer": 25.13}'


def test_a_coordinate_task_uses_submit_coordinate(tmp_path: Path) -> None:
    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1",
                    name="submit_coordinate",
                    arguments={"x": 1, "y": 2, "z": 3},
                )
            ]
        )

    provider = _RecordingProvider(responder)
    request = _request(tmp_path, Mode.NO_TOOLS, provider)
    task = _coordinate_task()
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, task, 0, _catalog(request, task), None, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert json.loads(attempt.response) == {"answer": [1, 2, 3]}
    assert provider.calls[0]["tools"] == ["submit_coordinate"]


def test_a_structured_task_uses_the_registry_schema(tmp_path: Path) -> None:
    frame = {
        "origin": {"x": "1", "y": "2", "z": "3"},
        "x_direction": {"x": "1", "y": "0", "z": "0"},
        "normal": {"x": "0", "y": "0", "z": "1"},
    }

    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1",
                    name="submit_structured",
                    arguments=frame,
                )
            ]
        )

    provider = _RecordingProvider(responder)
    request = _request(tmp_path, Mode.NO_TOOLS, provider)
    task = _structured_task()
    catalog = _catalog(request, task)
    schema = catalog["submit_structured:cadqa-answer-v2:cadquery_workplane_state"]
    assert schema["function"]["parameters"]["required"] == [
        "origin",
        "x_direction",
        "normal",
    ]
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, task, 0, catalog, None, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert json.loads(attempt.response) == {"answer": frame}
    assert provider.calls[0]["tools"] == ["submit_structured"]
