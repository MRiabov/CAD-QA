from __future__ import annotations

import importlib.util
import shutil
import sys
import time
from pathlib import Path

import pytest

from eval.sandbox.llm_sandbox import LlmSandbox

pytestmark = pytest.mark.skipif(
    shutil.which("bwrap") is None or importlib.util.find_spec("llm_sandbox") is None,
    reason="llm-sandbox and bwrap are not installed on this host",
)


def test_session_opens_on_first_command() -> None:
    sandbox = LlmSandbox(Path(sys.prefix))
    try:
        assert sandbox._session is None
        result = sandbox.run_shell("echo lazy")
        assert result.exit_code == 0
        assert sandbox._session is not None
    finally:
        sandbox.close()


def test_sandbox_runs_python() -> None:
    sandbox = LlmSandbox(Path(sys.prefix))
    try:
        result = sandbox.run_shell("python -c 'print(6 * 7)'")
    finally:
        sandbox.close()
    assert result.exit_code == 0
    assert "42" in result.stdout
    assert result.timed_out is False


def test_a_timed_out_command_is_a_result() -> None:
    sandbox = LlmSandbox(Path(sys.prefix), execution_timeout_s=0.3)
    try:
        result = sandbox.run_shell("sleep 3")
    finally:
        sandbox.close()
    assert result.timed_out is True
    assert result.exit_code == 124


def test_sandbox_enforces_the_address_space_limit() -> None:
    sandbox = LlmSandbox(Path(sys.prefix))
    try:
        result = sandbox.run_shell(
            "python -c 'bytearray(3 * 1024**3); print(\"allocated\")'"
        )
    finally:
        sandbox.close()
    assert result.exit_code != 0
    assert "allocated" not in result.stdout
    assert "MemoryError" in result.stderr


def test_commands_run_under_bash() -> None:
    sandbox = LlmSandbox(Path(sys.prefix))
    try:
        result = sandbox.run_shell("[[ -n x ]] && echo bash-ok")
    finally:
        sandbox.close()
    assert result.exit_code == 0
    assert "bash-ok" in result.stdout


def test_parallel_calls_share_the_workspace_and_overlap() -> None:
    sandbox = LlmSandbox(Path(sys.prefix))
    try:
        sandbox.run_shell("echo shared > /sandbox/probe.txt")
        started = time.monotonic()
        results = sandbox.run_shells(
            [
                "sleep 2; cat /sandbox/probe.txt",
                "sleep 2; echo second",
            ]
        )
        elapsed = time.monotonic() - started
    finally:
        sandbox.close()
    assert [result.exit_code for result in results] == [0, 0]
    assert "shared" in results[0].stdout
    assert "second" in results[1].stdout
    assert elapsed < 3.6
