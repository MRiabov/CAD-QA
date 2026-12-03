"""Errors the runner distinguishes from a trial outcome."""

from __future__ import annotations


class EvalError(Exception):
    """A runner error that ends the command with a non-zero exit code."""


class ConfigError(EvalError):
    """A model configuration or missing credential."""


class InputError(EvalError):
    """An unreadable or inconsistent input artifact."""


class ProviderError(EvalError):
    """A provider failure.

    ``retryable`` decides whether the attempt is retried. A 429, a 5xx, a
    timeout, and a connection error are retryable; a malformed request or a
    non-retryable HTTP status is not.

    ``partial_reasoning`` and ``partial_content`` carry what a streamed
    completion had emitted before it failed. The runner records them in the
    transcript, so a stall is distinguishable from an endpoint that never
    produced reasoning.
    """

    def __init__(
        self,
        message: str,
        *,
        retryable: bool,
        partial_reasoning: str = "",
        partial_content: str = "",
    ) -> None:
        super().__init__(message)
        self.retryable = retryable
        self.partial_reasoning = partial_reasoning
        self.partial_content = partial_content


class SandboxError(EvalError):
    """A sandbox that cannot start or cannot execute a call."""


class GraderError(EvalError):
    """The grader could not be invoked or returned a configuration error."""
