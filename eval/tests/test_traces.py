from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import pytest

from eval.cli import main
from eval.contracts import (
    Attempt,
    AttemptStatus,
    ChatMessage,
    Completion,
    Mode,
    ModelConfig,
    RunSelection,
    ShellResult,
    Split,
    ToolCall,
    TranscriptEntry,
    TranscriptEvent,
)
from eval.prompts import load_prompts
from eval.providers.base import ProviderContext
from eval.providers.scripted import Responder, ScriptedProvider
from eval.runner import RunRequest, run
from eval.runs import RunDirectory
from eval.sandbox.fake import FakeSandbox
from eval.tests.helpers import write_prompt_only
from eval.traces import HARNESS_ID, export_traces

TASK_ID = "cadqatask:test-0"


def _write_prompt(tmp_path: Path) -> Path:
    path = tmp_path / "prompt-only.parquet"
    write_prompt_only(
        path,
        [
            {
                "task_id": TASK_ID,
                "split": "test",
                "answer_meaning": "position",
                "answer_format": "number",
            }
        ],
    )
    return path


def _request(
    tmp_path: Path,
    provider: ScriptedProvider,
    result: ShellResult | None = None,
) -> RunRequest:
    return RunRequest(
        prompt_only_path=_write_prompt(tmp_path),
        release_path=None,
        mode=Mode.NUMPY,
        model=ModelConfig(
            base_url="scripted://", model="scripted", api_key_env="SCRIPTED"
        ),
        selection=RunSelection(split=Split.TEST, trials=1),
        output_dir=tmp_path / "run",
        provider=provider,
        prompt_set=load_prompts(),
        sandbox_factory=lambda: FakeSandbox(
            result or ShellResult(exit_code=0, stdout="ok")
        ),
        max_cost_usd=None,
        code_commit="test",
        mode_env_digest="none",
    )


def _bash_then_submit(result: ShellResult) -> Responder:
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
            content="Computing the volume.",
            reasoning="A box volume is the product of its three edges.",
            tool_calls=[
                ToolCall(id="bash-1", name="bash", arguments={"command": "echo ok"})
            ],
        )

    return responder


def _run_and_export(
    tmp_path: Path,
    responder: Responder,
    result: ShellResult | None = None,
) -> RunDirectory:
    run_dir = run(_request(tmp_path, ScriptedProvider(responder), result))
    export_traces(run_dir)
    return run_dir


def _lines(path: Path) -> list[dict[str, Any]]:
    return [json.loads(line) for line in path.read_text().splitlines()]


def _messages(path: Path) -> list[dict[str, Any]]:
    return [line["message"] for line in _lines(path)[1:]]


def test_a_trial_becomes_a_session_trace(tmp_path: Path) -> None:
    run_dir = _run_and_export(tmp_path, _bash_then_submit(ShellResult(exit_code=0)))
    path = run_dir.trace_path(TASK_ID, 0)

    lines = _lines(path)
    header = lines[0]
    assert header["type"] == "session"
    assert header["harness"] == HARNESS_ID
    assert str(header["id"]).endswith("/trial-000")
    assert header["task_id"] == TASK_ID
    assert header["status"] == "completed"
    assert header["response"] == '{"answer": 1}'
    assert header["model"] == "scripted"

    messages = _messages(path)
    assert [message["role"] for message in messages] == [
        "system",
        "user",
        "assistant",
        "tool",
        "assistant",
    ]
    assistant = messages[2]
    assert assistant["content"] == "Computing the volume."
    assert assistant["reasoningContent"] == (
        "A box volume is the product of its three edges."
    )
    call = assistant["toolCalls"][0]
    assert call["id"] == "bash-1"
    assert call["function"]["name"] == "bash"
    assert json.loads(call["function"]["arguments"]) == {"command": "echo ok"}

    tool = messages[3]
    assert tool["toolCallId"] == "bash-1"
    assert tool["exitCode"] == 0
    assert messages[4]["toolCalls"][0]["function"]["name"] == "submit_answer"


def test_a_tool_result_keeps_its_exit_code(tmp_path: Path) -> None:
    result = ShellResult(exit_code=2, stdout="partial\n", stderr="boom\n")
    run_dir = _run_and_export(tmp_path, _bash_then_submit(result), result)
    tool = _messages(run_dir.trace_path(TASK_ID, 0))[3]
    assert tool["content"] == "partial\nboom\n[exit code 2]"
    assert tool["exitCode"] == 2
    assert tool["timedOut"] is False


def test_a_run_does_not_export_on_its_own(tmp_path: Path) -> None:
    run_dir = run(
        _request(
            tmp_path, ScriptedProvider(_bash_then_submit(ShellResult(exit_code=0)))
        )
    )
    assert run_dir.transcript_path(TASK_ID, 0).exists()
    assert not run_dir.trace_path(TASK_ID, 0).exists()


def test_the_dataset_card_names_the_harness(tmp_path: Path) -> None:
    run_dir = _run_and_export(tmp_path, _bash_then_submit(ShellResult(exit_code=0)))
    card = (run_dir.traces_dir / "README.md").read_text()
    assert card.startswith("---\n")
    assert HARNESS_ID in card
    assert "agent-traces" in card


def test_the_export_is_deterministic(tmp_path: Path) -> None:
    run_dir = _run_and_export(tmp_path, _bash_then_submit(ShellResult(exit_code=0)))
    path = run_dir.trace_path(TASK_ID, 0)
    first = path.read_text()
    export_traces(run_dir)
    assert path.read_text() == first


def test_the_trace_holds_no_answer_surface(tmp_path: Path) -> None:
    run_dir = _run_and_export(tmp_path, _bash_then_submit(ShellResult(exit_code=0)))
    text = run_dir.trace_path(TASK_ID, 0).read_text()
    for name in ("gold_answer", "tolerance", "choices", "scoring_rule"):
        assert name not in text


def test_a_retried_attempt_is_its_own_session(tmp_path: Path) -> None:
    run_dir = _run_and_export(tmp_path, _bash_then_submit(ShellResult(exit_code=0)))
    run_dir.append_attempt(
        Attempt(
            task_id=TASK_ID,
            trial=0,
            mode=Mode.NUMPY,
            status=AttemptStatus.NO_SUBMISSION,
            retry_index=1,
            started_at="2026-12-03T00:00:00+00:00",  # type: ignore[arg-type]
            duration_ms=5,
            tool_calls=0,
            prompt_tokens=1,
            completion_tokens=1,
            response="",
        )
    )
    for event, text in (
        (TranscriptEvent.SYSTEM, "system again"),
        (TranscriptEvent.USER, "prompt again"),
    ):
        run_dir.append_transcript(
            TASK_ID,
            0,
            TranscriptEntry(
                event=event,
                timestamp="2026-12-03T00:00:00+00:00",  # type: ignore[arg-type]
                text=text,
            ),
        )

    exported = export_traces(run_dir)
    assert exported.sessions == 2
    header = _lines(run_dir.trace_path(TASK_ID, 0, 1))[0]
    assert str(header["id"]).endswith("/retry-1")
    assert header["status"] == "no_submission"


def test_the_traces_command_writes_an_export(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    run_dir = run(
        _request(
            tmp_path, ScriptedProvider(_bash_then_submit(ShellResult(exit_code=0)))
        )
    )
    assert not run_dir.trace_path(TASK_ID, 0).exists()
    capsys.readouterr()

    assert main(["traces", "--run", str(run_dir.root)]) == 0
    summary = json.loads(capsys.readouterr().out)
    assert summary["sessions"] == 1
    assert run_dir.trace_path(TASK_ID, 0).exists()


def test_an_export_can_go_to_another_directory(tmp_path: Path) -> None:
    run_dir = _run_and_export(tmp_path, _bash_then_submit(ShellResult(exit_code=0)))
    out = tmp_path / "published"
    exported = export_traces(run_dir, out)
    assert exported.directory == out
    assert (out / "README.md").exists()
    assert (out / "cadqatask:test-0" / "trial-000.jsonl").exists()
