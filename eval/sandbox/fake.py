"""A deterministic sandbox for tests and the scripted smoke test."""

from __future__ import annotations

from collections.abc import Callable

from eval.contracts import ShellResult


class FakeSandbox:
    """Return canned shell results and record the commands it saw."""

    def __init__(
        self,
        result: ShellResult | None = None,
        responder: Callable[[str], ShellResult] | None = None,
    ) -> None:
        self._result = result or ShellResult(exit_code=0)
        self._responder = responder
        self.commands: list[str] = []
        self.batches: list[list[str]] = []
        self.closed = False

    def run_shell(self, command: str) -> ShellResult:
        self.commands.append(command)
        if self._responder is not None:
            return self._responder(command)
        return self._result

    def run_shells(self, commands: list[str]) -> list[ShellResult]:
        self.batches.append(list(commands))
        return [self.run_shell(command) for command in commands]

    def close(self) -> None:
        self.closed = True
