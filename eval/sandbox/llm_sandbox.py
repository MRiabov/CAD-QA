"""The ``llm-sandbox`` bubblewrap adapter.

The package is optional: a scripted run and the unit tests do not install it.
A real ``numpy`` or ``cadquery`` run needs it and a prepared mode environment.

A command runs as ``/bin/bash -c <command>`` inside the sandbox. ``llm-sandbox``
starts every command with ``/bin/sh``, which is ``dash`` on the host and which an
agent that expects a normal bash tool reads as a broken environment; the adapter
therefore wraps the command itself.
"""

from __future__ import annotations

import importlib
import shlex
from concurrent.futures import ThreadPoolExecutor, as_completed
from contextlib import suppress
from pathlib import Path
from typing import Any

from eval.constants import MAX_PARALLEL_SHELL_CALLS
from eval.contracts import ShellResult
from eval.errors import SandboxError

SANDBOX_POLICY_VERSION = "llm-sandbox-bubblewrap-v2"
SHELL_TIMEOUT_S = 30.0
CPU_TIME_LIMIT_S = 60
ADDRESS_SPACE_LIMIT_BYTES = 2 * 1024 * 1024 * 1024
OPEN_FILES_LIMIT = 256
FILE_SIZE_LIMIT_BYTES = 100 * 1024 * 1024
OUTPUT_LIMIT_BYTES = 64 * 1024


def bash_command(command: str) -> str:
    """Wrap a command so the sandbox runs it under bash, not dash."""

    return "/bin/bash -c " + shlex.quote(command)


class LlmSandbox:
    """One bubblewrap session from ``llm-sandbox``."""

    def __init__(
        self, env_dir: Path, *, execution_timeout_s: float = SHELL_TIMEOUT_S
    ) -> None:
        try:
            llm_sandbox_module = importlib.import_module("llm_sandbox")
            local_config_module = importlib.import_module("llm_sandbox.local.config")
            self._LocalSandboxConfig = llm_sandbox_module.LocalSandboxConfig
            self._SandboxSession = llm_sandbox_module.SandboxSession
            DEFAULT_READ_ONLY_PATHS = local_config_module.DEFAULT_READ_ONLY_PATHS
        except (ImportError, AttributeError) as error:
            raise SandboxError(
                "the llm-sandbox package is not installed; install the eval "
                "extra before running numpy or cadquery mode"
            ) from error

        read_only_paths = [*DEFAULT_READ_ONLY_PATHS, str(env_dir)]
        interpreter = (env_dir / "bin" / "python").resolve()
        python_root = interpreter.parent.parent
        for path in (python_root.parent, python_root):
            # A uv-managed venv points at a Python under ~/.local/share/uv.
            # Both the versioned directory and the stable symlink beside it
            # must be visible at their original paths inside the sandbox.
            if path != env_dir and str(path) not in read_only_paths:
                read_only_paths.append(str(path))

        self._execution_timeout_s = execution_timeout_s
        self._config = self._LocalSandboxConfig(
            network="none",
            read_only_paths=tuple(read_only_paths),
            python_executable=f"{env_dir}/bin/python",
            env={
                "PATH": f"{env_dir}/bin:/usr/bin:/bin",
                "PYTHONNOUSERSITE": "1",
            },
            cpu_time_limit=CPU_TIME_LIMIT_S,
            memory_limit_bytes=ADDRESS_SPACE_LIMIT_BYTES,
            file_size_limit=FILE_SIZE_LIMIT_BYTES,
            open_files_limit=OPEN_FILES_LIMIT,
            max_output_bytes=OUTPUT_LIMIT_BYTES,
        )
        self._session: Any = self._open_session()

    def _open_session(self) -> Any:
        try:
            session = self._SandboxSession(
                backend="bubblewrap",
                lang="python",
                sandbox_config=self._config,
                skip_environment_setup=True,
                execution_timeout=self._execution_timeout_s,
            )
            session.__enter__()
        except Exception as error:
            raise SandboxError(f"cannot start the mode sandbox: {error}") from error
        return session

    def _peer_session(self) -> Any:
        """Open a second session bound to this trial's workspace and /tmp.

        ``llm-sandbox`` serialises commands per session and gives every session
        its own private workspace, so a parallel call needs its own session that
        is rebound to the first one's directories. The peer still owns (and
        removes on close) its own unused temp root.
        """

        peer = self._open_session()
        peer.workspace = self._session.workspace
        peer.tempdir = self._session.tempdir
        peer.container = peer.workspace
        return peer

    @staticmethod
    def _result(session: Any, command: str) -> ShellResult:
        try:
            result = session.execute_command(bash_command(command))
        except Exception as error:
            raise SandboxError(f"sandbox execution failed: {error}") from error
        exit_code = getattr(result, "exit_code", None)
        if exit_code is None:
            exit_code = 0 if getattr(result, "success", False) else 1
        return ShellResult(
            exit_code=int(exit_code),
            stdout=str(getattr(result, "stdout", "") or ""),
            stderr=str(getattr(result, "stderr", "") or ""),
            timed_out=bool(
                getattr(result, "timed_out", False) or getattr(result, "timeout", False)
            ),
        )

    def run_shell(self, command: str) -> ShellResult:
        return self._result(self._session, command)

    def run_shells(self, commands: list[str]) -> list[ShellResult]:
        """Run the commands concurrently and return results in argument order.

        The model may emit several tool calls in one assistant message; they are
        one batch of independent commands, which is how a terminal agent issues
        them.
        """

        if len(commands) <= 1:
            return [self.run_shell(command) for command in commands]
        results: list[ShellResult | None] = [None] * len(commands)

        def run(index: int, command: str) -> tuple[int, ShellResult]:
            peer = self._peer_session()
            try:
                return index, self._result(peer, command)
            finally:
                with suppress(Exception):
                    peer.__exit__(None, None, None)

        with ThreadPoolExecutor(
            max_workers=min(len(commands), MAX_PARALLEL_SHELL_CALLS)
        ) as pool:
            futures = [
                pool.submit(run, index, command)
                for index, command in enumerate(commands)
            ]
            for future in as_completed(futures):
                index, result = future.result()
                results[index] = result
        return [result for result in results if result is not None]

    def close(self) -> None:
        with suppress(Exception):
            self._session.__exit__(None, None, None)
