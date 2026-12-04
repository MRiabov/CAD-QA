"""A deterministic provider for the scripted smoke test and the E2E test."""

from __future__ import annotations

from collections.abc import Callable
from typing import Any

from eval.contracts import ChatMessage, Completion, ToolCall
from eval.providers.base import ProviderContext

Responder = Callable[[ProviderContext, list[ChatMessage]], Completion]


def _zero_value(schema: dict[str, Any]) -> Any:
    match schema.get("type"):
        case "string":
            return ""
        case "number" | "integer":
            return 0
        case "boolean":
            return False
        case "array":
            item = schema.get("items", {})
            return [_zero_value(item) for _ in range(schema.get("minItems", 0))]
        case "object":
            return _zero_arguments(schema)
    return None


def _zero_arguments(schema: dict[str, Any]) -> dict[str, Any]:
    properties = schema.get("properties", {})
    return {name: _zero_value(spec) for name, spec in properties.items()}


def _default_submission(
    context: ProviderContext, tools: list[dict[str, Any]]
) -> Completion:
    """Submit a shape-valid but deliberately wrong answer through the row's tool."""

    submit = next(
        (tool for tool in tools if tool["function"]["name"].startswith("submit_")),
        None,
    )
    if submit is None:
        return Completion(content="Scripted provider found no submit tool.")
    function = submit["function"]
    return Completion(
        content="Scripted submission.",
        tool_calls=[
            ToolCall(
                id=f"scripted-{context.task_id}-{context.trial}-{context.turn}",
                name=function["name"],
                arguments=_zero_arguments(function["parameters"]),
            )
        ],
    )


class ScriptedProvider:
    """A provider that returns a caller-supplied response.

    With no responder, it calls the task's submit tool with zero-valued typed
    arguments. That proves the loop, the ledger, the responses file, and the
    grader handoff without a network call; the answer is intentionally wrong.
    """

    def __init__(self, responder: Responder | None = None) -> None:
        self._responder = responder

    def complete(
        self,
        messages: list[ChatMessage],
        tools: list[dict[str, Any]],
        context: ProviderContext,
        *,
        force_tool: str | None = None,
        timeout_s: float | None = None,
    ) -> Completion:
        del force_tool, timeout_s
        if self._responder is None:
            return _default_submission(context, tools)
        return self._responder(context, messages)
