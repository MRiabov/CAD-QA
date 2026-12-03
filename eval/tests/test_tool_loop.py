from __future__ import annotations

import json
from pathlib import Path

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
from eval.prompts import load_prompts
from eval.providers.base import ProviderContext
from eval.providers.scripted import Responder, ScriptedProvider
from eval.runner import RunRequest, execute_attempt
from eval.runs import RunDirectory
from eval.sandbox.fake import FakeSandbox
from eval.tests.helpers import prompt_sha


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
                    name="submit_answer",
                    arguments={"answer": '{"answer": 1}'},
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


def _submit_with(answer: str) -> Responder:
    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        return Completion(
            tool_calls=[
                ToolCall(
                    id="submit-1", name="submit_answer", arguments={"answer": answer}
                )
            ]
        )

    return responder


def test_bash_then_submit(tmp_path: Path) -> None:
    sandbox = FakeSandbox(ShellResult(exit_code=0, stdout="ok"))
    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(_shell_then_submit))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, [], sandbox, run_dir)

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
                        name="submit_answer",
                        arguments={"answer": '{"answer": 1}'},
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
    execute_attempt(request, _task(), 0, [], sandbox, run_dir)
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
                        name="submit_answer",
                        arguments={"answer": '{"answer": 1}'},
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
    attempt = execute_attempt(request, _task(), 0, [], sandbox, run_dir)

    assert attempt.status is AttemptStatus.COMPLETED
    assert attempt.tool_calls == 3
    assert sandbox.commands == ["step-0", "step-1", "step-2"]
    assert sandbox.batches == [["step-0", "step-1", "step-2"]]


def test_calls_beyond_the_budget_are_answered_without_running(tmp_path: Path) -> None:
    sandbox = FakeSandbox(ShellResult(exit_code=0))

    def responder(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        return Completion(
            tool_calls=[
                ToolCall(id=f"bash-{i}", name="bash", arguments={"command": f"c{i}"})
                for i in range(12)
            ]
        )

    request = _request(tmp_path, Mode.NUMPY, ScriptedProvider(responder))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, [], sandbox, run_dir)

    # Ten calls run; the two beyond the budget are answered but never seen,
    # because reaching the budget ends the trial.
    assert len(sandbox.commands) == 10
    assert attempt.status is AttemptStatus.NO_SUBMISSION
    assert attempt.tool_calls == 12
    entries = [
        json.loads(line)
        for line in run_dir.transcript_path("cadqatask:test-0", 0)
        .read_text()
        .splitlines()
    ]
    refusals = [
        entry
        for entry in entries
        if entry["event"] == "tool_result"
        and entry["result"]["stderr"] == "tool call budget exhausted"
    ]
    assert len(refusals) == 2


def test_text_without_submit_is_no_submission(tmp_path: Path) -> None:
    request = _request(tmp_path, Mode.NO_TOOLS, ScriptedProvider(_text_only))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, [], None, run_dir)
    assert attempt.status is AttemptStatus.NO_SUBMISSION
    assert attempt.response == "no answer"


def test_submit_answer_is_verbatim(tmp_path: Path) -> None:
    answer = '{"answer": 25.13}'
    request = _request(tmp_path, Mode.NO_TOOLS, ScriptedProvider(_submit_with(answer)))
    run_dir = RunDirectory(request.output_dir)
    run_dir.create()
    attempt = execute_attempt(request, _task(), 0, [], None, run_dir)
    assert attempt.status is AttemptStatus.COMPLETED
    assert attempt.response == answer
