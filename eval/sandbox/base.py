"""The sandbox boundary for the ``bash`` tool."""

from __future__ import annotations

from typing import Protocol

from eval.contracts import ShellResult


class Sandbox(Protocol):
    """One trial-scoped sandbox."""

    def run_shell(self, command: str) -> ShellResult:
        """Run one command and return its bounded result."""
        ...

    def run_shells(self, commands: list[str]) -> list[ShellResult]:
        """Run one batch of commands and return results in argument order."""
        ...

    def close(self) -> None:
        """Release the sandbox."""
        ...
