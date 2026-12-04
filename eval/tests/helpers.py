"""Small Parquet fixtures for the runner tests."""

from __future__ import annotations

import hashlib
from pathlib import Path
from typing import Any

import pyarrow as pa
from pyarrow import parquet


def prompt_sha(text: str) -> str:
    return hashlib.sha256(text.encode()).hexdigest()


def write_prompt_only(path: Path, tasks: list[dict[str, Any]]) -> None:
    table = pa.table(
        {
            "task_id": [task["task_id"] for task in tasks],
            "split": [task.get("split", "test") for task in tasks],
            "prompt": [
                task.get("prompt", f"prompt {task['task_id']}") for task in tasks
            ],
            "prompt_sha256": [
                prompt_sha(task.get("prompt", f"prompt {task['task_id']}"))
                for task in tasks
            ],
            "answer_format": [task.get("answer_format", "number") for task in tasks],
            "answer_meaning": [
                task.get("answer_meaning", "position") for task in tasks
            ],
            "answer_schema_version": [
                task.get("answer_schema_version", "1") for task in tasks
            ],
        }
    )
    path.parent.mkdir(parents=True, exist_ok=True)
    parquet.write_table(table, path)


def write_release(path: Path, tasks: list[dict[str, Any]]) -> None:
    table = pa.table(
        {
            "task_id": [task["task_id"] for task in tasks],
            "split": [task.get("split", "test") for task in tasks],
            "task_reasoning_step_count": [task.get("step", 1) for task in tasks],
            "target_category": [task.get("target", "face") for task in tasks],
            "clue_types": pa.array(
                [list(task.get("clue_types", ["measurement"])) for task in tasks],
                type=pa.list_(pa.string()),
            ),
            "answer_format": [task.get("answer_format", "number") for task in tasks],
            "answer_meaning": [
                task.get("answer_meaning", "position") for task in tasks
            ],
        }
    )
    path.parent.mkdir(parents=True, exist_ok=True)
    parquet.write_table(table, path)


def write_grades(path: Path, statuses: dict[str, str]) -> None:
    table = pa.table(
        {
            "task_id": list(statuses),
            "status": list(statuses.values()),
        }
    )
    path.parent.mkdir(parents=True, exist_ok=True)
    parquet.write_table(table, path)
