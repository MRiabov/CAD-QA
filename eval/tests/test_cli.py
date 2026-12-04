from __future__ import annotations

import json
from pathlib import Path

import pytest

from eval.cli import main
from eval.runs import RunDirectory
from eval.tests.helpers import write_prompt_only


def test_scripted_no_tools_smoke(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    prompt_path = tmp_path / "prompt-only.parquet"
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
    out = tmp_path / "run"
    code = main(
        [
            "run",
            "--prompt-only",
            str(prompt_path),
            "--mode",
            "no_tools",
            "--provider",
            "scripted",
            "--split",
            "test",
            "--trials",
            "1",
            "--limit",
            "1",
            "--out",
            str(out),
        ]
    )
    assert code == 0
    summary = json.loads(capsys.readouterr().out)
    assert summary["attempts"] == 1
    assert summary["status"] == "complete"
    run_dir = RunDirectory(out)
    manifest = run_dir.read_manifest()
    assert manifest is not None
    assert manifest.completed_count == 1


def test_llm_concurrency_above_one_runs(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    prompt_path = tmp_path / "prompt-only.parquet"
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
    out = tmp_path / "run"
    code = main(
        [
            "run",
            "--prompt-only",
            str(prompt_path),
            "--mode",
            "no_tools",
            "--provider",
            "scripted",
            "--trials",
            "1",
            "--limit",
            "1",
            "--out",
            str(out),
            "--llm-concurrency",
            "2",
        ]
    )
    assert code == 0
    summary = json.loads(capsys.readouterr().out)
    assert summary["attempts"] == 1
    manifest = RunDirectory(out).read_manifest()
    assert manifest is not None
    assert manifest.completed_count == 1


def test_scripted_coordinate_task_uses_the_typed_tool(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    prompt_path = tmp_path / "prompt-only.parquet"
    write_prompt_only(
        prompt_path,
        [
            {
                "task_id": "cadqatask:test-0",
                "split": "test",
                "answer_meaning": "position",
                "answer_format": "coordinate",
            }
        ],
    )
    out = tmp_path / "run"
    code = main(
        [
            "run",
            "--prompt-only",
            str(prompt_path),
            "--mode",
            "no_tools",
            "--provider",
            "scripted",
            "--split",
            "test",
            "--trials",
            "1",
            "--limit",
            "1",
            "--out",
            str(out),
        ]
    )
    assert code == 0
    capsys.readouterr()
    run_dir = RunDirectory(out)
    responses = run_dir.responses_for_trial(0)
    assert json.loads(responses[0].response) == {"answer": [0, 0, 0]}
