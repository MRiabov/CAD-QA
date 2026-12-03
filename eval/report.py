"""Build the failure-rule report from attempts and grades."""

from __future__ import annotations

import json
import math
from dataclasses import dataclass
from datetime import UTC, datetime
from pathlib import Path

from eval.contracts import (
    AttemptStatus,
    CellLabel,
    CellResult,
    Mode,
    Report,
    TransitionRow,
)
from eval.grading import read_run_grades
from eval.runs import RunDirectory, is_terminal
from eval.selection import read_prompt_only, read_release_meta

MODE_ORDER = (Mode.NO_TOOLS, Mode.NUMPY, Mode.CADQUERY)
PASS_THRESHOLD = 0.5
MIN_TASKS = 5
MIN_OUTCOMES = 10


@dataclass(frozen=True)
class TaskOutcomes:
    """One task's pooled outcomes in one mode."""

    task_id: str
    answer_meaning: str
    answer_format: str
    step: int
    clue_types: tuple[str, ...]
    clue_operations: tuple[str, ...]
    outcomes: int
    correct: int

    @property
    def rate(self) -> float:
        return self.correct / self.outcomes if self.outcomes else 0.0


def _interval(rate: float, tasks: int) -> tuple[float, float]:
    if tasks <= 0:
        return (0.0, 1.0)
    margin = 1.96 * math.sqrt(max(rate * (1.0 - rate), 0.0) / tasks)
    return (max(0.0, rate - margin), min(1.0, rate + margin))


def _label(
    rate: float,
    tasks: int,
    outcomes: int,
    five_trial_tasks: int,
) -> CellLabel:
    if tasks < MIN_TASKS or outcomes < MIN_OUTCOMES:
        return CellLabel.UNDERPOWERED
    if five_trial_tasks == tasks and rate >= 0.70:
        return CellLabel.NOT_ESCALATED
    if rate < 0.40:
        return CellLabel.STRONG_FAILURE
    if rate < 0.70:
        return CellLabel.CONSISTENT_FAILURE
    return CellLabel.NOT_FAILURE


def _task_outcomes(run_dir: RunDirectory) -> list[TaskOutcomes]:
    manifest = run_dir.read_manifest()
    if manifest is None:
        return []
    prompt_rows = read_prompt_only(Path(manifest.prompt_only_path))
    prompt_by_id = {row.task_id: row for row in prompt_rows}
    meta = (
        read_release_meta(Path(manifest.release_path)) if manifest.release_path else {}
    )
    latest = run_dir.latest_attempts()
    grades = read_run_grades(run_dir)
    tasks: list[TaskOutcomes] = []
    for task_id in manifest.task_ids:
        row = prompt_by_id.get(task_id)
        if row is None:
            continue
        statuses: list[str] = []
        for trial in range(manifest.trials):
            attempt = latest.get((task_id, trial))
            if attempt is None or not is_terminal(attempt):
                continue
            if attempt.status is AttemptStatus.INFRASTRUCTURE_FAILURE:
                continue
            statuses.append(grades.get((trial, task_id), "missing"))
        if not statuses:
            continue
        meta_row = meta.get(task_id)
        tasks.append(
            TaskOutcomes(
                task_id=task_id,
                answer_meaning=(
                    meta_row.answer_meaning
                    if meta_row is not None
                    else row.answer_meaning
                ),
                answer_format=(
                    meta_row.answer_format.value
                    if meta_row is not None
                    else row.answer_format.value
                ),
                step=meta_row.task_reasoning_step_count if meta_row is not None else 1,
                clue_types=tuple(meta_row.clue_types) if meta_row is not None else (),
                clue_operations=(
                    tuple(meta_row.clue_operations) if meta_row is not None else ()
                ),
                outcomes=len(statuses),
                correct=sum(1 for status in statuses if status == "correct"),
            )
        )
    return tasks


def _cells(tasks: list[TaskOutcomes], mode: Mode) -> list[CellResult]:
    groups: dict[tuple[str, str], list[TaskOutcomes]] = {}
    for task in tasks:
        groups.setdefault(("answer_meaning", task.answer_meaning), []).append(task)
        groups.setdefault(("answer_format", task.answer_format), []).append(task)
        groups.setdefault(("task_reasoning_step_count", str(task.step)), []).append(
            task
        )
        for clue_type in task.clue_types:
            groups.setdefault(("clue_type", clue_type), []).append(task)
        for operation in task.clue_operations:
            groups.setdefault(("clue_operation", operation), []).append(task)

    cells: list[CellResult] = []
    for (slice_name, slice_value), group in sorted(groups.items()):
        task_count = len(group)
        outcomes = sum(task.outcomes for task in group)
        correct = sum(task.correct for task in group)
        rate = sum(task.rate for task in group) / task_count
        low, high = _interval(rate, task_count)
        five = sum(1 for task in group if task.outcomes <= 5)
        cells.append(
            CellResult(
                mode=mode,
                slice_name=slice_name,
                slice_value=slice_value,
                tasks=task_count,
                outcomes=outcomes,
                correct=correct,
                rate=rate,
                interval_low=low,
                interval_high=high,
                label=_label(rate, task_count, outcomes, five),
                five_trial_tasks=five,
                ten_trial_tasks=task_count - five,
            )
        )
    return cells


def _transitions(run_dirs: list[RunDirectory]) -> list[TransitionRow]:
    rates: dict[str, dict[Mode, float]] = {}
    for run_dir in run_dirs:
        manifest = run_dir.read_manifest()
        if manifest is None:
            continue
        for task in _task_outcomes(run_dir):
            rates.setdefault(task.task_id, {})[manifest.mode] = task.rate
    counts: dict[str, int] = {}
    for task_id in sorted(rates):
        states = []
        for mode in MODE_ORDER:
            rate = rates[task_id].get(mode)
            state = (
                "unknown"
                if rate is None
                else ("pass" if rate >= PASS_THRESHOLD else "fail")
            )
            states.append(f"{mode.value}={state}")
        pattern = ",".join(states)
        counts[pattern] = counts.get(pattern, 0) + 1
    readings = {
        "no_tools=fail,numpy=pass,cadquery=fail": (
            "Arithmetic or scripting compute is the limit."
        ),
        "no_tools=fail,numpy=fail,cadquery=pass": (
            "The task needs the CAD kernel, not just arithmetic."
        ),
        "no_tools=fail,numpy=fail,cadquery=fail": (
            "Reasoning, entity selection, or representation; the interesting set."
        ),
        "no_tools=pass,numpy=pass,cadquery=pass": (
            "Saturated; not evidence of a failure."
        ),
    }
    return [
        TransitionRow(
            pattern=pattern,
            tasks=count,
            reading=readings.get(pattern, "Not one of the documented transitions."),
        )
        for pattern, count in sorted(counts.items())
    ]


def build_report(run_dirs: list[RunDirectory]) -> Report:
    """Combine one or more mode runs into one report."""

    if not run_dirs:
        raise ValueError("a report needs at least one run directory")
    cells: list[CellResult] = []
    run_ids: list[str] = []
    per_run_tasks: list[list[TaskOutcomes]] = []
    cost_usd = 0.0
    for run_dir in run_dirs:
        manifest = run_dir.read_manifest()
        if manifest is None:
            continue
        run_ids.append(manifest.run_id)
        cost_usd += manifest.cost_usd
        tasks = _task_outcomes(run_dir)
        per_run_tasks.append(tasks)
        cells.extend(_cells(tasks, manifest.mode))
    if not run_ids:
        raise ValueError("no run manifest found")
    all_task_ids = {task.task_id for tasks in per_run_tasks for task in tasks}
    return Report(
        run_ids=run_ids,
        generated_at=datetime.now(UTC),
        cells=cells,
        transitions=_transitions(run_dirs),
        total_tasks=len(all_task_ids),
        total_outcomes=sum(task.outcomes for tasks in per_run_tasks for task in tasks),
        total_correct=sum(task.correct for tasks in per_run_tasks for task in tasks),
        cost_usd=cost_usd,
    )


def write_report(report: Report, path: Path) -> None:
    """Write ``report.json`` atomically."""

    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(
        json.dumps(report.model_dump(mode="json"), indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    temporary.replace(path)
