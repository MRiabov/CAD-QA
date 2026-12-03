"""A deterministic provider for the scripted smoke test and the E2E test."""

from __future__ import annotations

from collections.abc import Callable
from typing import Any

from eval.contracts import ChatMessage, Completion, ToolCall
from eval.providers.base import ProviderContext

Responder = Callable[[ProviderContext, list[ChatMessage]], Completion]


def submit_zero(context: ProviderContext, messages: list[ChatMessage]) -> Completion:
    """Submit a fixed answer without reading the prompt.

    This is the default for ``--provider scripted``: it proves the loop, the
    ledger, the responses file, and the grader handoff without a network call.
    The answer is intentionally not correct for a real task.
    """

    del messages
    return Completion(
        content="Scripted submission.",
        tool_calls=[
            ToolCall(
                id=f"scripted-{context.task_id}-{context.trial}-{context.turn}",
                name="submit_answer",
                arguments={"answer": '{"answer": 0}'},
            )
        ],
    )


class ScriptedProvider:
    """A provider that returns a caller-supplied response.

    The responder receives the attempt context and the current messages. The
    default responder submits ``{"answer": 0}``.
    """

    def __init__(self, responder: Responder | None = None) -> None:
        self._responder = responder or submit_zero

    def complete(
        self,
        messages: list[ChatMessage],
        tools: list[dict[str, Any]],
        context: ProviderContext,
        *,
        force_tool: str | None = None,
        timeout_s: float | None = None,
    ) -> Completion:
        del tools, force_tool, timeout_s
        return self._responder(context, messages)
