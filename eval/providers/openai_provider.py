"""The OpenAI-compatible provider.

The ``openai`` package is imported late so the scripted runner and the unit
tests do not need it installed. A real run uses the same client for OpenAI,
OpenRouter, DeepSeek, and a local vLLM server by changing ``base_url``.
"""

from __future__ import annotations

import importlib
import json
from typing import Any

from eval.config import api_key_for
from eval.contracts import ChatMessage, Completion, ModelConfig, ServiceTier, ToolCall
from eval.errors import ConfigError, ProviderError
from eval.providers.base import ProviderContext


def _as_dict(value: Any) -> dict[str, Any]:
    if isinstance(value, dict):
        return value
    model_dump = getattr(value, "model_dump", None)
    if callable(model_dump):
        dumped = model_dump()
        if isinstance(dumped, dict):
            return dumped
    try:
        return dict(vars(value))
    except TypeError:
        return {}


def reported_cost(usage: Any) -> float | None:
    """Return the provider-reported cost from a usage object.

    The field name is provider-specific. OpenRouter returns ``cost``; another
    compatible endpoint may use another usage field. The first numeric field
    whose name contains ``cost`` wins. There is no local price table.
    """

    data = _as_dict(usage)
    extra = data.get("model_extra")
    if isinstance(extra, dict):
        data = {**data, **extra}
    for name, value in data.items():
        if "cost" not in name.lower():
            continue
        if isinstance(value, bool):
            continue
        if isinstance(value, (int, float)):
            return float(value)
        if isinstance(value, str):
            try:
                return float(value)
            except ValueError:
                continue
    return None


def served_service_tier(response: Any) -> ServiceTier | None:
    """Return the tier the provider says served this completion.

    A provider that ignores the request either omits the field or echoes the
    standard tier, so the value is read back rather than assumed from the
    config.
    """

    raw = getattr(response, "service_tier", None)
    if not isinstance(raw, str):
        return None
    try:
        return ServiceTier(raw)
    except ValueError:
        return None


def _reasoning_parts(value: Any) -> str:
    """Join one reasoning field, which is a string or a list of text blocks."""

    if isinstance(value, str):
        return value.strip()
    if isinstance(value, list):
        parts: list[str] = []
        for item in value:
            data = item if isinstance(item, dict) else _as_dict(item)
            text = data.get("text")
            if isinstance(text, str) and text.strip():
                parts.append(text.strip())
        return "\n\n".join(parts)
    return ""


def reasoning_text(message: Any) -> str:
    """Return the reasoning the endpoint exposed for one completion.

    The field name is provider-specific: vLLM-style endpoints (DeepInfra,
    DeepSeek) return ``reasoning_content``; OpenRouter returns ``reasoning``
    plus ``reasoning_details`` blocks. The assistant message carries it, so it
    is read from the message rather than from a provider extension.
    """

    data = _as_dict(message)
    for name in ("reasoning_content", "reasoning", "reasoning_text"):
        text = _reasoning_parts(data.get(name))
        if text:
            return text
    return _reasoning_parts(data.get("reasoning_details"))


def _stream_reasoning(data: dict[str, Any]) -> str:
    """Return the reasoning fragment carried by one stream delta.

    A stream delta is a fragment, not a complete value, so it is concatenated
    rather than joined with separators. OpenRouter sends text blocks in
    ``reasoning_details``; vLLM-style endpoints send ``reasoning_content``.
    """

    for name in ("reasoning_content", "reasoning", "reasoning_text"):
        value = data.get(name)
        if isinstance(value, str):
            return value
    details = data.get("reasoning_details")
    if isinstance(details, list):
        parts: list[str] = []
        for item in details:
            block = item if isinstance(item, dict) else _as_dict(item)
            text = block.get("text")
            if isinstance(text, str):
                parts.append(text)
        return "".join(parts)
    return ""


def _tool_call(index: int, call_id: str, name: str, raw_arguments: str) -> ToolCall:
    """Build one tool call from its accumulated id, name, and JSON arguments."""

    if not name:
        raise ProviderError("tool call has no function name", retryable=False)
    try:
        arguments = json.loads(raw_arguments or "{}")
    except json.JSONDecodeError as error:
        raise ProviderError(
            f"tool call {name!r} has non-JSON arguments", retryable=False
        ) from error
    if not isinstance(arguments, dict):
        raise ProviderError(
            f"tool call {name!r} arguments are not an object", retryable=False
        )
    return ToolCall(
        id=call_id or f"call-{index}",
        name=name,
        arguments=arguments,
    )


class _StreamAccumulator:
    """Accumulate one streamed completion from its chunk deltas.

    The endpoint sends content, reasoning, and tool calls as fragments: a tool
    call's id arrives once, its name may arrive once, and its JSON arguments
    arrive in pieces keyed by index. Usage and the served tier arrive on a
    final chunk (usage only when the request asked for it).
    """

    def __init__(self) -> None:
        self._content: list[str] = []
        self._reasoning: list[str] = []
        self._calls: dict[int, dict[str, str]] = {}
        self.prompt_tokens = 0
        self.completion_tokens = 0
        self.cost_usd: float | None = None
        self.service_tier: ServiceTier | None = None

    @property
    def content(self) -> str:
        return "".join(self._content)

    @property
    def reasoning(self) -> str:
        return "".join(self._reasoning)

    def add(self, chunk: Any) -> None:
        tier = served_service_tier(chunk)
        if tier is not None:
            self.service_tier = tier
        usage = getattr(chunk, "usage", None)
        if usage is not None:
            self.prompt_tokens = int(getattr(usage, "prompt_tokens", 0) or 0)
            self.completion_tokens = int(getattr(usage, "completion_tokens", 0) or 0)
            self.cost_usd = reported_cost(usage)
        for choice in getattr(chunk, "choices", None) or []:
            delta = getattr(choice, "delta", None)
            if delta is None:
                continue
            data = _as_dict(delta)
            text = data.get("content")
            if isinstance(text, str):
                self._content.append(text)
            reasoning = _stream_reasoning(data)
            if reasoning:
                self._reasoning.append(reasoning)
            for raw_call in data.get("tool_calls") or []:
                self._add_call(raw_call)

    def _add_call(self, raw_call: Any) -> None:
        data = _as_dict(raw_call)
        index = data.get("index")
        if not isinstance(index, int):
            index = len(self._calls)
        call = self._calls.setdefault(index, {"id": "", "name": "", "arguments": ""})
        call_id = data.get("id")
        if isinstance(call_id, str) and call_id:
            call["id"] = call_id
        function = _as_dict(data.get("function"))
        name = function.get("name")
        if isinstance(name, str):
            call["name"] += name
        arguments = function.get("arguments")
        if isinstance(arguments, str):
            call["arguments"] += arguments

    def completion(self) -> Completion:
        calls = [
            _tool_call(index, call["id"], call["name"], call["arguments"])
            for index, call in sorted(self._calls.items())
        ]
        return Completion(
            content=self.content,
            reasoning=self.reasoning,
            tool_calls=calls,
            prompt_tokens=self.prompt_tokens,
            completion_tokens=self.completion_tokens,
            cost_usd=self.cost_usd,
            service_tier=self.service_tier,
        )


def _message_dict(message: ChatMessage) -> dict[str, Any]:
    data: dict[str, Any] = {"role": message.role}
    if message.content is not None:
        data["content"] = message.content
    if message.tool_calls:
        data["tool_calls"] = [
            {
                "id": tool_call.id,
                "type": "function",
                "function": {
                    "name": tool_call.name,
                    "arguments": json.dumps(tool_call.arguments),
                },
            }
            for tool_call in message.tool_calls
        ]
    if message.tool_call_id is not None:
        data["tool_call_id"] = message.tool_call_id
    if message.name is not None:
        data["name"] = message.name
    return data


class OpenAIProvider:
    """One configured OpenAI-compatible chat-completions client."""

    def __init__(self, config: ModelConfig) -> None:
        self._config = config
        try:
            openai_module = importlib.import_module("openai")
        except ImportError as error:
            raise ConfigError(
                "the openai package is not installed; install the eval extra "
                "or use --provider scripted"
            ) from error
        self._openai: Any = openai_module
        self._client: Any = openai_module.OpenAI(
            api_key=api_key_for(config),
            base_url=config.base_url,
            timeout=config.request_timeout_s,
        )

    def complete(
        self,
        messages: list[ChatMessage],
        tools: list[dict[str, Any]],
        context: ProviderContext,
        *,
        force_tool: str | None = None,
        timeout_s: float | None = None,
    ) -> Completion:
        del context
        request: dict[str, Any] = {
            "model": self._config.model,
            "messages": [_message_dict(message) for message in messages],
            "temperature": self._config.temperature,
            "max_tokens": self._config.max_tokens,
            "timeout": (
                timeout_s if timeout_s is not None else self._config.request_timeout_s
            ),
        }
        if self._config.seed is not None:
            request["seed"] = self._config.seed
        if self._config.service_tier is not None:
            request["service_tier"] = self._config.service_tier.value
        if self._config.reasoning_effort is not None:
            request["extra_body"] = {
                "reasoning_effort": self._config.reasoning_effort.value
            }
        if tools:
            request["tools"] = tools
            request["tool_choice"] = (
                {"type": "function", "function": {"name": force_tool}}
                if force_tool is not None
                else "auto"
            )
        if self._config.stream:
            return self._stream_completion(request)
        return self._one_shot_completion(request)

    def _retryable(self, error: Exception) -> bool:
        if isinstance(error, self._openai.RateLimitError):
            return True
        if isinstance(error, self._openai.APIStatusError):
            return error.status_code >= 500 or error.status_code == 429
        return isinstance(
            error, (self._openai.APITimeoutError, self._openai.APIConnectionError)
        )

    def _failure(
        self, error: Exception, accumulator: _StreamAccumulator
    ) -> ProviderError:
        received = (
            f"{len(accumulator.reasoning)} reasoning and "
            f"{len(accumulator.content)} content characters were received "
            "before the stream failed"
        )
        return ProviderError(
            f"{error} ({received})",
            retryable=self._retryable(error),
            partial_reasoning=accumulator.reasoning,
            partial_content=accumulator.content,
        )

    def _stream_completion(self, request: dict[str, Any]) -> Completion:
        accumulator = _StreamAccumulator()
        try:
            stream = self._client.chat.completions.create(
                **request,
                stream=True,
                stream_options={"include_usage": True},
            )
            for chunk in stream:
                accumulator.add(chunk)
        except Exception as error:
            raise self._failure(error, accumulator) from error
        return accumulator.completion()

    def _one_shot_completion(self, request: dict[str, Any]) -> Completion:
        try:
            response = self._client.chat.completions.create(**request)
        except Exception as error:
            raise ProviderError(str(error), retryable=self._retryable(error)) from error

        choices = getattr(response, "choices", None) or []
        if not choices:
            raise ProviderError("provider returned no choices", retryable=True)
        message = getattr(choices[0], "message", None)
        if message is None:
            raise ProviderError("provider returned no message", retryable=True)
        tool_calls = self._parse_tool_calls(getattr(message, "tool_calls", None))
        usage = getattr(response, "usage", None)
        return Completion(
            content=getattr(message, "content", None) or "",
            reasoning=reasoning_text(message),
            tool_calls=tool_calls,
            prompt_tokens=int(getattr(usage, "prompt_tokens", 0) or 0),
            completion_tokens=int(getattr(usage, "completion_tokens", 0) or 0),
            cost_usd=reported_cost(usage),
            service_tier=served_service_tier(response),
        )

    def _parse_tool_calls(self, raw_calls: Any) -> list[ToolCall]:
        calls: list[ToolCall] = []
        for index, raw_call in enumerate(raw_calls or []):
            function = getattr(raw_call, "function", None)
            if function is None:
                continue
            name = getattr(function, "name", "")
            raw_arguments = getattr(function, "arguments", "") or "{}"
            calls.append(
                _tool_call(
                    index, getattr(raw_call, "id", "") or "", name, raw_arguments
                )
            )
        return calls
