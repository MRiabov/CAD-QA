"""The run directory: manifest, attempts ledger, responses, transcripts, traces."""

from __future__ import annotations

import json
import os
import re
import threading
from pathlib import Path

from eval.constants import MAX_INFRASTRUCTURE_RETRIES
from eval.contracts import (
    Attempt,
    AttemptStatus,
    PromptOnlyRow,
    Report,
    ResponseLine,
    RunManifest,
    TranscriptEntry,
)
from eval.errors import InputError

SAFE_TASK_ID = re.compile(r"[^A-Za-z0-9_.:-]+")


def safe_task_id(task_id: str) -> str:
    return SAFE_TASK_ID.sub("_", task_id)


def atomic_write(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(text, encoding="utf-8")
    os.replace(temporary, path)


def trace_filename(trial: int, retry_index: int = 0) -> str:
    suffix = "" if retry_index == 0 else f".retry-{retry_index}"
    return f"trial-{trial:03d}{suffix}.jsonl"


def is_terminal(attempt: Attempt) -> bool:
    """Whether an attempt ends the resume search for its key."""

    if attempt.status is not AttemptStatus.INFRASTRUCTURE_FAILURE:
        return True
    if attempt.reason.startswith("non-retryable:"):
        return True
    return attempt.retry_index >= MAX_INFRASTRUCTURE_RETRIES


class RunDirectory:
    """One ``eval/runs/<run_id>`` directory."""

    def __init__(self, root: Path) -> None:
        self.root = root
        self.responses_dir = root / "responses"
        self.transcripts_dir = root / "transcripts"
        self.traces_dir = root / "traces"
        self.grades_dir = root / "grades"
        self.manifest_path = root / "manifest.json"
        self.attempts_path = root / "attempts.jsonl"
        self.report_path = root / "report.json"
        self._lock = threading.RLock()

    def create(self) -> None:
        for directory in (
            self.root,
            self.responses_dir,
            self.transcripts_dir,
            self.traces_dir,
            self.grades_dir,
        ):
            directory.mkdir(parents=True, exist_ok=True)

    def responses_path(self, trial: int) -> Path:
        return self.responses_dir / f"trial-{trial:03d}.jsonl"

    def grades_path(self, trial: int) -> Path:
        return self.grades_dir / f"trial-{trial:03d}.parquet"

    def transcript_path(self, task_id: str, trial: int) -> Path:
        return self.transcripts_dir / safe_task_id(task_id) / f"{trial:03d}.jsonl"

    def trace_path(self, task_id: str, trial: int, retry_index: int = 0) -> Path:
        name = trace_filename(trial, retry_index)
        return self.traces_dir / safe_task_id(task_id) / name

    def write_manifest(self, manifest: RunManifest) -> None:
        with self._lock:
            atomic_write(
                self.manifest_path,
                json.dumps(manifest.model_dump(mode="json"), indent=2, sort_keys=True)
                + "\n",
            )

    def read_manifest(self) -> RunManifest | None:
        with self._lock:
            if not self.manifest_path.exists():
                return None
            try:
                return RunManifest.model_validate_json(
                    self.manifest_path.read_text("utf-8")
                )
            except ValueError as error:
                raise InputError(
                    f"invalid manifest {self.manifest_path}: {error}"
                ) from error

    def append_attempt(self, attempt: Attempt) -> None:
        line = json.dumps(attempt.model_dump(mode="json"), sort_keys=True) + "\n"
        with self._lock, self.attempts_path.open("a", encoding="utf-8") as handle:
            handle.write(line)
            handle.flush()
            os.fsync(handle.fileno())

    def read_attempts(self) -> list[Attempt]:
        with self._lock:
            if not self.attempts_path.exists():
                return []
            attempts: list[Attempt] = []
            for number, line in enumerate(
                self.attempts_path.read_text("utf-8").splitlines(), start=1
            ):
                if not line.strip():
                    continue
                try:
                    attempts.append(Attempt.model_validate_json(line))
                except ValueError as error:
                    raise InputError(
                        f"invalid attempt line {number} in {self.attempts_path}: {error}"
                    ) from error
            return attempts

    def latest_attempts(self) -> dict[tuple[str, int], Attempt]:
        with self._lock:
            latest: dict[tuple[str, int], Attempt] = {}
            for attempt in self.read_attempts():
                latest[(attempt.task_id, attempt.trial)] = attempt
            return latest

    def append_transcript(
        self, task_id: str, trial: int, entry: TranscriptEntry
    ) -> None:
        path = self.transcript_path(task_id, trial)
        line = json.dumps(entry.model_dump(mode="json"), sort_keys=True) + "\n"
        with self._lock:
            path.parent.mkdir(parents=True, exist_ok=True)
            with path.open("a", encoding="utf-8") as handle:
                handle.write(line)

    def read_transcript(self, task_id: str, trial: int) -> list[TranscriptEntry]:
        path = self.transcript_path(task_id, trial)
        entries: list[TranscriptEntry] = []
        with self._lock:
            if not path.exists():
                return entries
            for number, raw in enumerate(path.read_text("utf-8").splitlines(), start=1):
                if not raw.strip():
                    continue
                try:
                    entries.append(TranscriptEntry.model_validate_json(raw))
                except ValueError as error:
                    raise InputError(
                        f"invalid transcript line {number} in {path}: {error}"
                    ) from error
            return entries

    def write_report(self, report: Report) -> None:
        with self._lock:
            atomic_write(
                self.report_path,
                json.dumps(report.model_dump(mode="json"), indent=2, sort_keys=True)
                + "\n",
            )

    def write_responses_from_ledger(
        self, selected: list[PromptOnlyRow], trial: int
    ) -> None:
        """Rewrite one trial's responses under the run lock.

        A concurrent attempt for another task in the same trial cannot leave a
        stale file: the snapshot and the write happen in one critical section.
        """

        with self._lock:
            latest = self.latest_attempts()
            lines: list[ResponseLine] = []
            for row in selected:
                attempt = latest.get((row.task_id, trial))
                if attempt is None or not is_terminal(attempt):
                    continue
                if attempt.status is AttemptStatus.INFRASTRUCTURE_FAILURE:
                    continue
                lines.append(
                    ResponseLine(task_id=row.task_id, response=attempt.response)
                )
            self.write_responses(trial, lines)

    def write_responses(self, trial: int, lines: list[ResponseLine]) -> None:
        ordered = sorted(lines, key=lambda line: line.task_id)
        text = "".join(
            json.dumps(line.model_dump(mode="json"), sort_keys=True) + "\n"
            for line in ordered
        )
        with self._lock:
            atomic_write(self.responses_path(trial), text)

    def responses_for_trial(self, trial: int) -> list[ResponseLine]:
        path = self.responses_path(trial)
        with self._lock:
            if not path.exists():
                return []
            lines: list[ResponseLine] = []
            for number, raw in enumerate(path.read_text("utf-8").splitlines(), start=1):
                if not raw.strip():
                    continue
                try:
                    lines.append(ResponseLine.model_validate_json(raw))
                except ValueError as error:
                    raise InputError(
                        f"invalid response line {number} in {path}: {error}"
                    ) from error
            return lines
