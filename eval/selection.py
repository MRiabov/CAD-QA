"""Read the prompt-only view and select a deterministic task set."""

from __future__ import annotations

import hashlib
from collections import defaultdict
from pathlib import Path

import pyarrow as pa
from pyarrow import parquet

from eval.contracts import PromptOnlyRow, ReleaseTaskMeta, RunSelection
from eval.errors import InputError

PROMPT_ONLY_COLUMNS = (
    "task_id",
    "split",
    "prompt",
    "prompt_sha256",
    "answer_format",
    "answer_meaning",
    "answer_schema_version",
)
RELEASE_META_COLUMNS = (
    "task_id",
    "split",
    "task_reasoning_step_count",
    "target_category",
    "clue_types",
    "clue_operations",
    "answer_format",
    "answer_meaning",
)


def sha256_file(path: Path) -> str:
    """Hash a file's bytes for the run identity."""

    try:
        return hashlib.sha256(path.read_bytes()).hexdigest()
    except OSError as error:
        raise InputError(f"cannot read {path}: {error}") from error


def _read_table(path: Path) -> pa.Table:
    try:
        return parquet.read_table(path)
    except Exception as error:
        raise InputError(f"cannot read parquet {path}: {error}") from error


def read_prompt_only(path: Path) -> list[PromptOnlyRow]:
    """Read and validate the answer-free prompt-only view."""

    table = _read_table(path)
    missing = [name for name in PROMPT_ONLY_COLUMNS if name not in table.column_names]
    if missing:
        raise InputError(f"prompt-only view {path} is missing columns: {missing}")
    try:
        rows = [
            PromptOnlyRow.model_validate(row)
            for row in table.select(PROMPT_ONLY_COLUMNS).to_pylist()
        ]
    except ValueError as error:
        raise InputError(f"invalid prompt-only row in {path}: {error}") from error
    return sorted(rows, key=lambda row: row.task_id)


def read_release_meta(path: Path) -> dict[str, ReleaseTaskMeta]:
    """Read only the scheduling columns from the release table.

    No answer column is selected. ``clue_operations`` is not a release column
    yet; when it is absent the field stays empty and the report records that
    the predicate/operation slice is missing.
    """

    table = _read_table(path)
    available = set(table.column_names)
    required = (
        "task_id",
        "split",
        "task_reasoning_step_count",
        "target_category",
        "clue_types",
        "answer_format",
        "answer_meaning",
    )
    missing = [name for name in required if name not in available]
    if missing:
        raise InputError(f"release table {path} is missing columns: {missing}")
    columns = [name for name in RELEASE_META_COLUMNS if name in available]
    meta: dict[str, ReleaseTaskMeta] = {}
    for row in table.select(columns).to_pylist():
        if "clue_operations" not in row:
            row["clue_operations"] = []
        try:
            parsed = ReleaseTaskMeta.model_validate(row)
        except ValueError as error:
            raise InputError(
                f"invalid release scheduling row in {path}: {error}"
            ) from error
        meta[parsed.task_id] = parsed
    return meta


def _meta_for(row: PromptOnlyRow, meta: dict[str, ReleaseTaskMeta]) -> ReleaseTaskMeta:
    found = meta.get(row.task_id)
    if found is not None:
        return found
    return ReleaseTaskMeta(
        task_id=row.task_id,
        split=row.split,
        task_reasoning_step_count=1,
        target_category="unknown",
        clue_types=[],
        clue_operations=[],
        answer_format=row.answer_format,
        answer_meaning=row.answer_meaning,
    )


def _stratum_order(key: tuple[str, int], seed: int) -> str:
    encoded = f"{seed}:{key[0]}:{key[1]}".encode()
    return hashlib.sha256(encoded).hexdigest()


def select_tasks(
    rows: list[PromptOnlyRow],
    meta: dict[str, ReleaseTaskMeta],
    selection: RunSelection,
) -> list[PromptOnlyRow]:
    """Select tasks deterministically.

    An explicit ``task_ids`` list is used verbatim after validation. Otherwise
    the split is filtered and the result is a seeded round-robin over
    ``(answer_meaning, task_reasoning_step_count)`` strata. Inside a stratum the
    tasks are ordered by target category, answer format, and a seeded order, so
    a larger limit spreads those axes before it repeats one.
    """

    by_id = {row.task_id: row for row in rows}
    if selection.task_ids is not None:
        selected: list[PromptOnlyRow] = []
        for task_id in sorted(selection.task_ids):
            row = by_id.get(task_id)
            if row is None:
                raise InputError(f"task_id {task_id!r} is not in the prompt-only view")
            if row.split is not selection.split:
                raise InputError(
                    f"task_id {task_id!r} is in split {row.split.value}, "
                    f"not {selection.split.value}"
                )
            selected.append(row)
        if selection.limit is not None:
            selected = selected[: selection.limit]
        return selected

    candidates = [row for row in rows if row.split is selection.split]
    if selection.limit is None or selection.limit >= len(candidates):
        return sorted(candidates, key=lambda row: row.task_id)

    strata: dict[tuple[str, int], list[PromptOnlyRow]] = defaultdict(list)
    for row in candidates:
        task_meta = _meta_for(row, meta)
        strata[(row.answer_meaning, task_meta.task_reasoning_step_count)].append(row)

    for key, group in strata.items():
        group.sort(
            key=lambda row: (
                _meta_for(row, meta).target_category,
                row.answer_format.value,
                _stratum_order(key, selection.sample_seed),
                row.task_id,
            )
        )

    order = sorted(strata, key=lambda key: _stratum_order(key, selection.sample_seed))
    selected = []
    position = 0
    while len(selected) < selection.limit:
        progressed = False
        for key in order:
            group = strata[key]
            if position < len(group):
                selected.append(group[position])
                progressed = True
                if len(selected) >= selection.limit:
                    break
        if not progressed:
            break
        position += 1
    return selected


def task_set_sha256(task_ids: list[str]) -> str:
    """Hash the sorted selected task ids."""

    joined = "\n".join(sorted(task_ids))
    return hashlib.sha256(joined.encode()).hexdigest()
