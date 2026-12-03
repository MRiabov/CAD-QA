from __future__ import annotations

import json
from pathlib import Path

from eval.contracts import (
    ChatMessage,
    Completion,
    Mode,
    ModelConfig,
    RunSelection,
    RunStatus,
    Split,
    ToolCall,
)
from eval.prompts import load_prompts
from eval.providers.base import ProviderContext
from eval.providers.scripted import ScriptedProvider
from eval.runner import RunRequest, run
from eval.tests.helpers import write_prompt_only, write_release


def _submit(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
    del messages
    return Completion(
        tool_calls=[
            ToolCall(
                id=f"submit-{context.task_id}-{context.trial}",
                name="submit_answer",
                arguments={"answer": '{"answer": 1}'},
            )
        ]
    )


def _no_sleep(seconds: float) -> None:
    del seconds


def test_concurrent_attempts_fill_every_trial(tmp_path: Path) -> None:
    tasks = [
        {
            "task_id": f"cadqatask:test-{index}",
            "split": "test",
            "answer_meaning": "position",
            "answer_format": "number",
            "step": 1,
            "target": "face",
        }
        for index in range(4)
    ]
    prompt_path = tmp_path / "prompt-only.parquet"
    release_path = tmp_path / "release.parquet"
    write_prompt_only(prompt_path, tasks)
    write_release(release_path, tasks)
    request = RunRequest(
        prompt_only_path=prompt_path,
        release_path=release_path,
        mode=Mode.NO_TOOLS,
        model=ModelConfig(
            base_url="scripted://",
            model="scripted",
            api_key_env="SCRIPTED",
        ),
        selection=RunSelection(split=Split.TEST, trials=2),
        output_dir=tmp_path / "run",
        provider=ScriptedProvider(_submit),
        prompt_set=load_prompts(),
        max_cost_usd=None,
        code_commit="test",
        mode_env_digest="none",
        llm_concurrency=4,
        sleep=_no_sleep,
    )
    run_dir = run(request)
    manifest = run_dir.read_manifest()
    assert manifest is not None
    assert manifest.status is RunStatus.COMPLETE
    assert len(run_dir.read_attempts()) == 8
    for trial in range(2):
        lines = run_dir.responses_path(trial).read_text("utf-8").splitlines()
        assert len(lines) == 4
        assert all(
            json.loads(line)["task_id"].startswith("cadqatask:") for line in lines
        )
