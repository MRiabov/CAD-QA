"""The provider boundary shared by the real and scripted providers."""

from __future__ import annotations

from typing import Any, Protocol

from pydantic import BaseModel, ConfigDict, Field

from eval.contracts import ChatMessage, Completion


class ProviderContext(BaseModel):
    """The attempt a completion belongs to.

    The OpenAI provider ignores this context; the scripted provider uses it to
    return deterministic tool calls without inspecting the prompt text.
    """

    model_config = ConfigDict(extra="forbid")

    task_id: str = Field(min_length=1, max_length=200)
    trial: int = Field(ge=0)
    turn: int = Field(ge=0)


class ChatProvider(Protocol):
    """One chat-completions endpoint."""

    def complete(
        self,
        messages: list[ChatMessage],
        tools: list[dict[str, Any]],
        context: ProviderContext,
        *,
        force_tool: str | None = None,
        timeout_s: float | None = None,
    ) -> Completion:
        """Return one assistant completion.

        ``force_tool`` makes the endpoint call that tool rather than choose;
        the submission turn uses it. ``timeout_s`` overrides the configured
        request timeout for this call only.
        """
        ...
