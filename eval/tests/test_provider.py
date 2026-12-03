from __future__ import annotations

import sys
import types
from typing import Any

import pytest

from eval.contracts import (
    ChatMessage,
    ModelConfig,
    ReasoningEffort,
    ServiceTier,
    ToolCall,
)
from eval.errors import ConfigError, ProviderError
from eval.providers.base import ProviderContext
from eval.providers.openai_provider import (
    OpenAIProvider,
    reasoning_text,
    served_service_tier,
)


class _FakeStatusError(Exception):
    """Stand-in for ``openai.APIStatusError``."""

    def __init__(self, status_code: int, message: str) -> None:
        super().__init__(message)
        self.status_code = status_code


class _FakeRateLimitError(Exception):
    """Stand-in for ``openai.RateLimitError``."""


class _FakeClasses:
    RateLimitError = _FakeRateLimitError
    APIStatusError = _FakeStatusError
    APITimeoutError = TimeoutError
    APIConnectionError = ConnectionError


class _FakeResponse:
    def __init__(
        self,
        *,
        content: str = "",
        tool_calls: list[Any] | None = None,
        service_tier: str | None = None,
        usage: Any = None,
        reasoning_content: Any = None,
        reasoning: Any = None,
        reasoning_details: Any = None,
    ) -> None:
        message = types.SimpleNamespace(content=content, tool_calls=tool_calls or [])
        if reasoning_content is not None:
            message.reasoning_content = reasoning_content
        if reasoning is not None:
            message.reasoning = reasoning
        if reasoning_details is not None:
            message.reasoning_details = reasoning_details
        self.choices = [types.SimpleNamespace(message=message)]
        self.usage = usage
        self.service_tier = service_tier


class _FakeStream:
    """An iterable of chunks that may fail after the ones it yields."""

    def __init__(self, chunks: list[Any], error: Exception | None = None) -> None:
        self.chunks = chunks
        self.error = error

    def __iter__(self) -> Any:
        yield from self.chunks
        if self.error is not None:
            raise self.error


def _chunk(
    *,
    content: str | None = None,
    reasoning: str | None = None,
    tool_calls: list[Any] | None = None,
    usage: Any = None,
    service_tier: str | None = None,
) -> Any:
    delta = types.SimpleNamespace(content=content, tool_calls=tool_calls or [])
    if reasoning is not None:
        delta.reasoning_content = reasoning
    return types.SimpleNamespace(
        choices=[types.SimpleNamespace(delta=delta, finish_reason=None)],
        usage=usage,
        service_tier=service_tier,
    )


class _FakeCompletions:
    def __init__(self, response: Any) -> None:
        self.response = response
        self.requests: list[dict[str, Any]] = []

    def create(self, **kwargs: Any) -> Any:
        self.requests.append(kwargs)
        if isinstance(self.response, Exception):
            raise self.response
        return self.response


class _FakeClient:
    def __init__(self, response: Any) -> None:
        self.chat = types.SimpleNamespace(completions=_FakeCompletions(response))


def _install_fake_openai(monkeypatch: pytest.MonkeyPatch, response: Any) -> _FakeClient:
    client = _FakeClient(response)
    module = types.ModuleType("openai")
    module.OpenAI = lambda **_: client  # type: ignore[attr-defined]
    for name in (
        "RateLimitError",
        "APIStatusError",
        "APITimeoutError",
        "APIConnectionError",
    ):
        setattr(module, name, getattr(_FakeClasses, name))
    monkeypatch.setitem(sys.modules, "openai", module)
    return client


def _config(**overrides: Any) -> ModelConfig:
    values: dict[str, Any] = {
        "base_url": "https://example.invalid/v1",
        "model": "test-model",
        "api_key_env": "EVAL_TEST_KEY",
        "stream": False,
    }
    values.update(overrides)
    return ModelConfig(**values)


def _context() -> ProviderContext:
    return ProviderContext(task_id="cadqatask:test", trial=0, turn=0)


def test_served_service_tier_reads_the_echoed_value() -> None:
    assert served_service_tier(_FakeResponse(service_tier="flex")) is ServiceTier.FLEX
    assert served_service_tier(_FakeResponse(service_tier="flex")) is not None
    assert served_service_tier(types.SimpleNamespace()) is None
    assert served_service_tier(_FakeResponse(service_tier="unknown")) is None


def test_service_tier_is_sent_and_the_served_tier_is_read(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    client = _install_fake_openai(
        monkeypatch,
        _FakeResponse(
            content="done",
            service_tier="flex",
            usage=types.SimpleNamespace(
                prompt_tokens=11, completion_tokens=3, estimated_cost=0.25
            ),
        ),
    )
    provider = OpenAIProvider(_config(service_tier=ServiceTier.FLEX))
    completion = provider.complete(
        [ChatMessage(role="user", content="hello")], [], _context()
    )
    request = client.chat.completions.requests[0]
    assert request["service_tier"] == "flex"
    assert completion.service_tier is ServiceTier.FLEX
    assert completion.cost_usd == pytest.approx(0.25)


def test_service_tier_is_omitted_when_unset(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    client = _install_fake_openai(monkeypatch, _FakeResponse(content="done"))
    provider = OpenAIProvider(_config())
    provider.complete([ChatMessage(role="user", content="hello")], [], _context())
    assert "service_tier" not in client.chat.completions.requests[0]


def test_reasoning_effort_is_sent_in_extra_body(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    client = _install_fake_openai(monkeypatch, _FakeResponse(content="done"))
    provider = OpenAIProvider(_config(reasoning_effort=ReasoningEffort.HIGH))
    provider.complete([ChatMessage(role="user", content="hello")], [], _context())
    assert client.chat.completions.requests[0]["extra_body"] == {
        "reasoning_effort": "high"
    }


def test_reasoning_effort_is_omitted_when_unset(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    client = _install_fake_openai(monkeypatch, _FakeResponse(content="done"))
    provider = OpenAIProvider(_config())
    provider.complete([ChatMessage(role="user", content="hello")], [], _context())
    assert "extra_body" not in client.chat.completions.requests[0]


def test_tool_calls_are_parsed(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    raw_call = types.SimpleNamespace(
        id="call-1",
        function=types.SimpleNamespace(
            name="submit_answer", arguments='{"answer": "1"}'
        ),
    )
    _install_fake_openai(monkeypatch, _FakeResponse(tool_calls=[raw_call]))
    provider = OpenAIProvider(_config())
    completion = provider.complete(
        [ChatMessage(role="user", content="hello")], [], _context()
    )
    assert completion.tool_calls == [
        ToolCall(id="call-1", name="submit_answer", arguments={"answer": "1"})
    ]


def test_a_429_is_retryable_and_a_400_is_not(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    _install_fake_openai(monkeypatch, _FakeRateLimitError("slow down"))
    with pytest.raises(ProviderError) as limited:
        OpenAIProvider(_config()).complete([], [], _context())
    assert limited.value.retryable is True

    _install_fake_openai(monkeypatch, _FakeStatusError(400, "bad request"))
    with pytest.raises(ProviderError) as rejected:
        OpenAIProvider(_config()).complete([], [], _context())
    assert rejected.value.retryable is False

    _install_fake_openai(monkeypatch, _FakeStatusError(503, "unavailable"))
    with pytest.raises(ProviderError) as down:
        OpenAIProvider(_config()).complete([], [], _context())
    assert down.value.retryable is True


def test_a_missing_key_is_a_config_error(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("EVAL_TEST_KEY", raising=False)
    _install_fake_openai(monkeypatch, _FakeResponse(content="done"))
    with pytest.raises(ConfigError):
        OpenAIProvider(_config())


def test_reasoning_content_is_read_from_the_message() -> None:
    response = _FakeResponse(reasoning_content="  think first  ")
    message = response.choices[0].message
    assert reasoning_text(message) == "think first"


def test_openrouter_reasoning_details_are_joined() -> None:
    message = types.SimpleNamespace(
        reasoning_details=[
            {"type": "reasoning.text", "text": "first block"},
            {"type": "reasoning.text", "text": "second block"},
        ]
    )
    assert reasoning_text(message) == "first block\n\nsecond block"


def test_a_message_without_reasoning_has_none() -> None:
    message = types.SimpleNamespace(content="done")
    assert reasoning_text(message) == ""


def test_a_streamed_completion_is_accumulated(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    first_call = types.SimpleNamespace(
        index=0,
        id="call-1",
        function=types.SimpleNamespace(name="submit_", arguments='{"ans'),
    )
    second_call = types.SimpleNamespace(
        index=0,
        id=None,
        function=types.SimpleNamespace(name="answer", arguments='wer": "4"}'),
    )
    stream = _FakeStream(
        [
            _chunk(reasoning="think "),
            _chunk(reasoning="more", tool_calls=[first_call]),
            _chunk(tool_calls=[second_call]),
            _chunk(
                usage=types.SimpleNamespace(
                    prompt_tokens=10,
                    completion_tokens=5,
                    estimated_cost=0.01,
                ),
                service_tier="flex",
            ),
        ]
    )
    client = _install_fake_openai(monkeypatch, stream)
    provider = OpenAIProvider(_config(stream=True))
    completion = provider.complete(
        [ChatMessage(role="user", content="hello")], [], _context()
    )

    request = client.chat.completions.requests[0]
    assert request["stream"] is True
    assert request["stream_options"] == {"include_usage": True}
    assert completion.reasoning == "think more"
    assert completion.tool_calls == [
        ToolCall(
            id="call-1",
            name="submit_answer",
            arguments={"answer": "4"},
        )
    ]
    assert completion.prompt_tokens == 10
    assert completion.completion_tokens == 5
    assert completion.cost_usd == pytest.approx(0.01)
    assert completion.service_tier is ServiceTier.FLEX


def test_a_stream_failure_keeps_what_it_received(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    stream = _FakeStream(
        [_chunk(reasoning="think "), _chunk(reasoning="harder")],
        error=TimeoutError("Request timed out."),
    )
    _install_fake_openai(monkeypatch, stream)
    provider = OpenAIProvider(_config(stream=True))
    with pytest.raises(ProviderError) as failed:
        provider.complete([ChatMessage(role="user", content="hello")], [], _context())

    assert failed.value.retryable is True
    assert failed.value.partial_reasoning == "think harder"
    assert "12 reasoning and 0 content characters" in str(failed.value)


def test_a_stream_with_no_reasoning_records_none(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setenv("EVAL_TEST_KEY", "key")
    stream = _FakeStream([_chunk(content="answer"), _chunk()])
    _install_fake_openai(monkeypatch, stream)
    provider = OpenAIProvider(_config(stream=True))
    completion = provider.complete(
        [ChatMessage(role="user", content="hello")], [], _context()
    )
    assert completion.reasoning == ""
    assert completion.content == "answer"
