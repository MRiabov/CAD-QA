"""Invoke the existing grader and read its Parquet output."""

from __future__ import annotations

import subprocess
from pathlib import Path

from pyarrow import parquet

from eval.errors import GraderError, InputError
from eval.runs import RunDirectory


def grade_run(
    run_dir: RunDirectory,
    release_path: Path,
    *,
    generator_path: str = "generator",
) -> None:
    """Grade every responses file in the run directory.

    The runner never parses an answer; this shell-out is the only scoring path.
    """

    manifest = run_dir.read_manifest()
    if manifest is None:
        raise GraderError(f"{run_dir.root} has no manifest")
    for trial in range(manifest.trials):
        responses = run_dir.responses_path(trial)
        if not responses.exists():
            continue
        output = run_dir.grades_path(trial)
        try:
            completed = subprocess.run(
                [
                    generator_path,
                    "eval",
                    "grade",
                    "--release",
                    str(release_path),
                    "--responses",
                    str(responses),
                    "--out",
                    str(output),
                ],
                check=True,
                capture_output=True,
                text=True,
            )
        except FileNotFoundError as error:
            raise GraderError(
                f"cannot find the generator binary {generator_path!r}; "
                "pass --generator or build it"
            ) from error
        except subprocess.CalledProcessError as error:
            raise GraderError(
                f"grader failed for trial {trial}: {error.stderr.strip()}"
            ) from error
        del completed


def read_grades(path: Path) -> dict[str, str]:
    """Return ``task_id -> status`` from one grades Parquet file."""

    try:
        table = parquet.read_table(path)
    except Exception as error:
        raise InputError(f"cannot read grades {path}: {error}") from error
    if "task_id" not in table.column_names or "status" not in table.column_names:
        raise InputError(f"grades {path} is missing task_id or status")
    return {
        str(row["task_id"]): str(row["status"])
        for row in table.select(["task_id", "status"]).to_pylist()
    }


def read_run_grades(run_dir: RunDirectory) -> dict[tuple[int, str], str]:
    """Return ``(trial, task_id) -> status`` for every grades file."""

    manifest = run_dir.read_manifest()
    if manifest is None:
        raise InputError(f"{run_dir.root} has no manifest")
    grades: dict[tuple[int, str], str] = {}
    for trial in range(manifest.trials):
        path = run_dir.grades_path(trial)
        if not path.exists():
            continue
        for task_id, status in read_grades(path).items():
            grades[(trial, task_id)] = status
    return grades
