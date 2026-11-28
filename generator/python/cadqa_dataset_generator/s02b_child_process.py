"""02b child-process boundary.

One program runs in a fresh child forked from the preloaded worker. The child
sets the address-space budget, signals ready, and writes its tables to a
temporary part; the parent enforces the ready and wall-clock bounds with
`wait4`, records the child's CPU and peak resident set, and commits the part. A
timeout, a signal, or a status-less child becomes a tombstone written by the
parent, so a handled rejection and a dead process never look alike
(`docs/dataset/implementation/pipeline/02b-execute-cadquery.md`).
"""

from __future__ import annotations

import json
import os
import select
import signal
import time
from collections.abc import Callable
from pathlib import Path
from typing import Any

import pyarrow.parquet as pq

from cadqa_dataset_generator.contracts import (
    S02bExecuteCadqueryRequest,
    S02bExecuteCadqueryResult,
)
from cadqa_dataset_generator.parquet_writer import replace_directory, sync_directory
from cadqa_dataset_generator.schemas import RUNTIME_TABLES

# Fixed startup bound outside the execution budget: a forked child signals ready
# in milliseconds unless the process is unhealthy.
READY_TIMEOUT_SECONDS = 10
CHILD_STATUS_VERSION = 1
# Signals a forked child commonly dies from when the address-space limit blocks
# an allocation. The parent records them as `memory`, not as an internal crash.
MEMORY_LIMIT_SIGNALS = frozenset({signal.SIGSEGV, signal.SIGABRT, signal.SIGBUS})

# The child returns this document instead of raising across the fork.
ChildWork = Callable[[], dict[str, Any]]
# Builds the parent-written tombstone for a child that left no result.
FailureFactory = Callable[
    [str, str, "dict[str, int] | None"], S02bExecuteCadqueryResult
]


def run_in_child(
    *,
    program_sha256: str,
    request: S02bExecuteCadqueryRequest,
    output: Path,
    work: ChildWork,
    on_failure: FailureFactory,
) -> S02bExecuteCadqueryResult:
    """Fork one child, enforce its bounds, and commit or reject its output."""

    part_directory = output / "parts" / program_sha256
    status_path = (
        output / f".status-{program_sha256}-{os.getpid()}-{os.urandom(8).hex()}.json"
    )
    read_fd, write_fd = os.pipe()
    fork_started = time.monotonic()
    parent_pid = os.getpid()
    pid = os.fork()
    if pid == 0:
        os.close(read_fd)
        _child_main(
            write_fd=write_fd,
            status_path=status_path,
            memory_budget_bytes=request.memory_limit_bytes,
            parent_pid=parent_pid,
            work=work,
        )
    os.close(write_fd)
    try:
        if not _wait_ready(read_fd, READY_TIMEOUT_SECONDS):
            _kill_and_reap(pid)
            document = _read_status(status_path) or {}
            message = str(document.get("message") or "the child did not signal ready")
            return on_failure("internal", message, None)
        ready_at = time.monotonic()
        exit_status, usage, timed_out = _wait_child(pid, request.timeout_seconds)
        finished_at = time.monotonic()
        timing = {
            "worker_ready_ms": int((ready_at - fork_started) * 1000),
            "execution_wall_ms": int((finished_at - ready_at) * 1000),
            "cpu_ms": int((usage.ru_utime + usage.ru_stime) * 1000),
            "peak_rss_bytes": max(int(usage.ru_maxrss) * 1024, 0),
        }
        if timed_out:
            return on_failure(
                "timeout",
                f"execution exceeded {request.timeout_seconds} seconds",
                timing,
            )
        if os.WIFSIGNALED(exit_status):
            signal_number = os.WTERMSIG(exit_status)
            error_kind = (
                "memory" if signal_number in MEMORY_LIMIT_SIGNALS else "internal"
            )
            return on_failure(
                error_kind,
                f"the child was killed by signal {signal_number}",
                timing,
            )
        if not os.WIFEXITED(exit_status) or os.WEXITSTATUS(exit_status) != 0:
            return on_failure("internal", "the child exited without a result", timing)
        document = _read_status(status_path) or {}
        state = document.get("status")
        if state == "success":
            temporary = Path(str(document.get("temporary", "")))
            try:
                _commit_temporary(temporary, part_directory)
            except (OSError, ValueError) as exc:
                return on_failure(
                    "internal",
                    f"the child part is not complete: {exc}",
                    timing,
                )
            return S02bExecuteCadqueryResult(
                runtime_part_directory=str(part_directory),
                failure_part_path="",
                runtime_status="success",
                **timing,
            )
        if state == "failure":
            return S02bExecuteCadqueryResult(
                runtime_part_directory="",
                failure_part_path=str(
                    output / "failures" / f"{program_sha256}.parquet"
                ),
                runtime_status="failure",
                **timing,
            )
        error_kind = "memory" if state == "memory" else "internal"
        message = str(
            document.get("message")
            or (
                "the child reached the memory limit"
                if state == "memory"
                else "the child wrote no result"
            )
        )
        return on_failure(error_kind, message, timing)
    finally:
        os.close(read_fd)
        status_path.unlink(missing_ok=True)


def _child_main(
    *,
    write_fd: int,
    status_path: Path,
    memory_budget_bytes: int,
    parent_pid: int,
    work: ChildWork,
) -> None:
    """Run one program in the forked child and exit without the parent's cleanup."""

    try:
        _set_parent_death_signal()
        if os.getppid() != parent_pid:
            os._exit(0)
        limit = _address_space_limit(memory_budget_bytes)
        if limit is not None:
            import resource

            resource.setrlimit(resource.RLIMIT_AS, (limit, limit))
        os.write(write_fd, b"R")
        os.close(write_fd)
        write_fd = -1
        _write_status(status_path, work())
    except MemoryError as exc:
        _write_status(
            status_path,
            {"status": "memory", "message": str(exc) or "memory limit reached"},
        )
    except BaseException as exc:  # noqa: BLE001 - the child reports, then exits
        _write_status(
            status_path,
            {"status": "internal", "message": f"{type(exc).__name__}: {exc}"},
        )
    finally:
        if write_fd >= 0:
            try:
                os.close(write_fd)
            except OSError:
                pass
        os._exit(0)


def _wait_ready(read_fd: int, timeout_seconds: float) -> bool:
    """Wait for the child's one-byte ready signal, or report a missed deadline."""

    no_write: list[int] = []
    no_error: list[int] = []
    readable, _, _ = select.select([read_fd], no_write, no_error, timeout_seconds)
    if not readable:
        return False
    try:
        return os.read(read_fd, 1) == b"R"
    except OSError:
        return False


def _wait_child(pid: int, timeout_seconds: float) -> tuple[int, Any, bool]:
    """Wait for the child under the wall-clock bound and return its wait4 usage."""

    deadline = time.monotonic() + timeout_seconds
    while True:
        finished, status, usage = os.wait4(pid, os.WNOHANG)
        if finished == pid:
            return status, usage, False
        if time.monotonic() >= deadline:
            try:
                os.kill(pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            finished, status, usage = os.wait4(pid, 0)
            return status, usage, True
        time.sleep(0.01)


def _kill_and_reap(pid: int) -> None:
    try:
        os.kill(pid, signal.SIGKILL)
    except ProcessLookupError:
        return
    try:
        os.wait4(pid, 0)
    except ChildProcessError:
        pass


def _set_parent_death_signal() -> None:
    """Ask the kernel to kill the child if its worker dies, so no orphan runs on."""

    try:
        import ctypes

        libc = ctypes.CDLL("libc.so.6", use_errno=True)
        libc.prctl(1, signal.SIGKILL)  # PR_SET_PDEATHSIG
    except (OSError, AttributeError):
        return


def _address_space_limit(memory_budget_bytes: int) -> int | None:
    """Return the preloaded address space plus the declared execution budget."""

    current = _vm_size_bytes()
    if current is None or memory_budget_bytes <= 0:
        return None
    return current + memory_budget_bytes


def _vm_size_bytes() -> int | None:
    try:
        with open("/proc/self/status", encoding="ascii") as status:
            for line in status:
                if line.startswith("VmSize:"):
                    return int(line.split()[1]) * 1024
    except OSError:
        return None
    return None


def _write_status(path: Path, document: dict[str, Any]) -> None:
    path.write_text(
        json.dumps(
            {"status_version": CHILD_STATUS_VERSION, **document}, sort_keys=True
        ),
        encoding="utf-8",
    )


def _read_status(path: Path) -> dict[str, Any] | None:
    try:
        document = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return None
    return document if isinstance(document, dict) else None


def _commit_temporary(temporary: Path, part_directory: Path) -> None:
    """Validate the child's temporary part, then rename it into place."""

    if not temporary.is_dir():
        raise ValueError("the child left no temporary part")
    for file_name in RUNTIME_TABLES:
        if not (temporary / file_name).is_file():
            raise ValueError(f"the child left no {file_name}")
    rows = pq.read_table(temporary / "runtime_program.parquet").to_pylist()
    if len(rows) != 1:
        raise ValueError("the child runtime_program table has no single row")
    if (
        rows[0]["runtime_status"] != "success"
        or not rows[0]["runtime_extraction_result_sha256"]
    ):
        raise ValueError("the child runtime_program row is not a committed success")
    replace_directory(temporary, part_directory)
    sync_directory(part_directory.parent)
