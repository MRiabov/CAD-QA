from __future__ import annotations

from dataclasses import replace
from pathlib import Path

from eval.contracts import (
    AttemptStatus,
    ChatMessage,
    Completion,
    Mode,
    ModelConfig,
    RunSelection,
    RunStatus,
    Split,
    ToolCall,
    TranscriptEvent,
)
from eval.errors import ProviderError
from eval.prompts import load_prompts
from eval.providers.base import ProviderContext
from eval.providers.scripted import ScriptedProvider
from eval.runner import RunRequest, run
from eval.tests.helpers import write_prompt_only, write_release


def _prepare(tmp_path: Path) -> tuple[Path, Path]:
    prompt_path = tmp_path / "prompt-only.parquet"
    release_path = tmp_path / "release.parquet"
    write_prompt_only(
        prompt_path,
        [
            {
                "task_id": "cadqatask:test-0",
                "split": "test",
                "answer_meaning": "position",
                "answer_format": "number",
            }
        ],
    )
    write_release(
        release_path,
        [
            {
                "task_id": "cadqatask:test-0",
                "split": "test",
                "answer_meaning": "position",
                "answer_format": "number",
                "step": 1,
                "target": "face",
            }
        ],
    )
    return prompt_path, release_path


def _submit(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
    del messages
    return Completion(
        tool_calls=[
            ToolCall(
                id=f"submit-{context.trial}",
                name="submit_answer",
                arguments={"answer": '{"answer": 1}'},
            )
        ]
    )


def _no_sleep(seconds: float) -> None:
    del seconds


def _request(tmp_path: Path, prompt_path: Path, release_path: Path) -> RunRequest:
    return RunRequest(
        prompt_only_path=prompt_path,
        release_path=release_path,
        mode=Mode.NO_TOOLS,
        model=ModelConfig(
            base_url="scripted://",
            model="scripted",
            api_key_env="SCRIPTED",
        ),
        selection=RunSelection(split=Split.TEST, trials=1),
        output_dir=tmp_path / "run",
        provider=ScriptedProvider(_submit),
        prompt_set=load_prompts(),
        max_cost_usd=None,
        code_commit="test",
        mode_env_digest="none",
        sleep=_no_sleep,
    )


def test_completed_trial_is_not_repeated(tmp_path: Path) -> None:
    prompt_path, release_path = _prepare(tmp_path)
    request = _request(tmp_path, prompt_path, release_path)

    run_dir = run(request)
    first = run_dir.read_attempts()
    assert len(first) == 1
    assert first[0].status is AttemptStatus.COMPLETED
    manifest = run_dir.read_manifest()
    assert manifest is not None
    assert manifest.status is RunStatus.COMPLETE

    second = run(request)
    assert len(second.read_attempts()) == 1


def test_retryable_provider_error_is_retried(tmp_path: Path) -> None:
    prompt_path, release_path = _prepare(tmp_path)
    calls = {"count": 0}

    def flaky(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del messages
        calls["count"] += 1
        if calls["count"] == 1:
            raise ProviderError("rate limited", retryable=True)
        return Completion(
            tool_calls=[
                ToolCall(
                    id=f"submit-{context.trial}",
                    name="submit_answer",
                    arguments={"answer": '{"answer": 1}'},
                )
            ]
        )

    request = replace(
        _request(tmp_path, prompt_path, release_path),
        provider=ScriptedProvider(flaky),
    )
    run_dir = run(request)
    attempts = run_dir.read_attempts()
    assert len(attempts) == 2
    assert attempts[0].status is AttemptStatus.INFRASTRUCTURE_FAILURE
    assert attempts[0].retry_index == 0
    assert attempts[1].status is AttemptStatus.COMPLETED
    assert attempts[1].retry_index == 1


def test_a_failed_stream_records_the_reasoning_it_received(tmp_path: Path) -> None:
    prompt_path, release_path = _prepare(tmp_path)

    def failing(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
        del context, messages
        raise ProviderError(
            "Request timed out (40 reasoning and 0 content characters were "
            "received before the stream failed)",
            retryable=False,
            partial_reasoning="thought before the stall",
        )

    request = replace(
        _request(tmp_path, prompt_path, release_path),
        provider=ScriptedProvider(failing),
    )
    run_dir = run(request)
    entries = run_dir.read_transcript("cadqatask:test-0", 0)

    partial = [
        entry
        for entry in entries
        if entry.event is TranscriptEvent.ASSISTANT and entry.reasoning
    ]
    assert [entry.reasoning for entry in partial] == ["thought before the stall"]
    errors = [entry for entry in entries if entry.event is TranscriptEvent.ERROR]
    assert len(errors) == 1
    assert "40 reasoning" in errors[0].text
