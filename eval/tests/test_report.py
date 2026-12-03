from __future__ import annotations

from pathlib import Path

from eval.contracts import (
    CellLabel,
    ChatMessage,
    Completion,
    Mode,
    ModelConfig,
    RunSelection,
    Split,
    ToolCall,
)
from eval.prompts import load_prompts
from eval.providers.base import ProviderContext
from eval.providers.scripted import ScriptedProvider
from eval.report import build_report
from eval.runner import RunRequest, run
from eval.tests.helpers import write_grades, write_prompt_only, write_release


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


def test_cell_rate_is_the_mean_of_task_rates(tmp_path: Path) -> None:
    prompt_path = tmp_path / "prompt-only.parquet"
    release_path = tmp_path / "release.parquet"
    tasks = [
        {
            "task_id": f"cadqatask:test-{index}",
            "split": "test",
            "answer_meaning": "position",
            "answer_format": "number",
            "step": 1,
            "target": "face",
        }
        for index in range(5)
    ]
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
        sleep=_no_sleep,
    )
    run_dir = run(request)
    write_grades(
        run_dir.grades_path(0),
        {
            "cadqatask:test-0": "correct",
            "cadqatask:test-1": "correct",
            "cadqatask:test-2": "incorrect",
            "cadqatask:test-3": "incorrect",
            "cadqatask:test-4": "correct",
        },
    )
    write_grades(
        run_dir.grades_path(1),
        {
            "cadqatask:test-0": "correct",
            "cadqatask:test-1": "correct",
            "cadqatask:test-2": "incorrect",
            "cadqatask:test-3": "incorrect",
            "cadqatask:test-4": "incorrect",
        },
    )

    report = build_report([run_dir])
    meaning = next(
        cell
        for cell in report.cells
        if cell.slice_name == "answer_meaning" and cell.slice_value == "position"
    )
    assert meaning.tasks == 5
    assert meaning.outcomes == 10
    assert meaning.correct == 5
    assert meaning.rate == 0.5
    assert meaning.label is CellLabel.CONSISTENT_FAILURE
    assert report.total_tasks == 5
    assert report.total_outcomes == 10
    assert report.total_correct == 5


def test_few_tasks_are_underpowered(tmp_path: Path) -> None:
    prompt_path = tmp_path / "prompt-only.parquet"
    release_path = tmp_path / "release.parquet"
    tasks = [
        {
            "task_id": "cadqatask:test-0",
            "split": "test",
            "answer_meaning": "position",
            "answer_format": "number",
            "step": 1,
            "target": "face",
        }
    ]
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
        selection=RunSelection(split=Split.TEST, trials=1),
        output_dir=tmp_path / "run",
        provider=ScriptedProvider(_submit),
        prompt_set=load_prompts(),
        max_cost_usd=None,
        code_commit="test",
        mode_env_digest="none",
        sleep=_no_sleep,
    )
    run_dir = run(request)
    write_grades(run_dir.grades_path(0), {"cadqatask:test-0": "correct"})
    report = build_report([run_dir])
    meaning = next(
        cell
        for cell in report.cells
        if cell.slice_name == "answer_meaning" and cell.slice_value == "position"
    )
    assert meaning.label is CellLabel.UNDERPOWERED
