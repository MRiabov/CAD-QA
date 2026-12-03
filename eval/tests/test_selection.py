from __future__ import annotations

from pathlib import Path

import pytest

from eval.contracts import RunSelection, Split
from eval.errors import InputError
from eval.selection import (
    read_prompt_only,
    read_release_meta,
    select_tasks,
    task_set_sha256,
)
from eval.tests.helpers import write_prompt_only, write_release


def _fixture(
    directory: Path,
) -> tuple[list[dict[str, object]], list[dict[str, object]]]:
    tasks: list[dict[str, object]] = []
    for index in range(6):
        tasks.append(
            {
                "task_id": f"cadqatask:test-{index}",
                "split": "test",
                "answer_meaning": "position" if index < 3 else "distance",
                "answer_format": "number" if index % 2 == 0 else "coordinate",
                "step": 1 + index % 2,
                "target": "face" if index % 2 == 0 else "edge",
                "clue_types": ["measurement", "relation"]
                if index % 2 == 0
                else ["measurement"],
            }
        )
    tasks.append(
        {
            "task_id": "cadqatask:train-0",
            "split": "train",
            "answer_meaning": "position",
            "answer_format": "number",
            "step": 2,
            "target": "face",
            "clue_types": ["measurement"],
        }
    )
    tasks.append(
        {
            "task_id": "cadqatask:train-1",
            "split": "train",
            "answer_meaning": "position",
            "answer_format": "number",
            "step": 2,
            "target": "face",
            "clue_types": ["measurement"],
        }
    )
    return tasks, tasks


def test_selection_filters_and_is_deterministic(tmp_path: Path) -> None:
    prompt_path = tmp_path / "prompt-only.parquet"
    release_path = tmp_path / "release.parquet"
    prompt_tasks, release_tasks = _fixture(tmp_path)
    write_prompt_only(prompt_path, prompt_tasks)
    write_release(release_path, release_tasks)

    rows = read_prompt_only(prompt_path)
    meta = read_release_meta(release_path)
    selection = RunSelection(split=Split.TEST, limit=4, sample_seed=7, trials=1)

    first = select_tasks(rows, meta, selection)
    second = select_tasks(rows, meta, selection)

    assert [row.task_id for row in first] == [row.task_id for row in second]
    assert len(first) == 4
    assert all(row.split is Split.TEST for row in first)
    assert len({row.task_id for row in first}) == 4


def test_explicit_task_list_is_validated(tmp_path: Path) -> None:
    prompt_path = tmp_path / "prompt-only.parquet"
    release_path = tmp_path / "release.parquet"
    prompt_tasks, release_tasks = _fixture(tmp_path)
    write_prompt_only(prompt_path, prompt_tasks)
    write_release(release_path, release_tasks)
    rows = read_prompt_only(prompt_path)
    meta = read_release_meta(release_path)

    selected = select_tasks(
        rows,
        meta,
        RunSelection(
            split=Split.TEST,
            trials=1,
            task_ids=["cadqatask:test-2", "cadqatask:test-0"],
        ),
    )
    assert [row.task_id for row in selected] == [
        "cadqatask:test-0",
        "cadqatask:test-2",
    ]

    with pytest.raises(InputError):
        select_tasks(
            rows, meta, RunSelection(split=Split.TEST, trials=1, task_ids=["missing"])
        )
    with pytest.raises(InputError):
        select_tasks(
            rows,
            meta,
            RunSelection(split=Split.TEST, trials=1, task_ids=["cadqatask:train-0"]),
        )


def test_task_set_hash_ignores_order() -> None:
    assert task_set_sha256(["b", "a"]) == task_set_sha256(["a", "b"])
