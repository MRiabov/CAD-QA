from __future__ import annotations

from eval.contracts import AnswerFormat, Mode
from eval.prompts import (
    answer_instruction,
    build_system_prompt,
    load_prompts,
    nudge_text,
    prompt_set_sha256,
    tool_schema_sha256,
    tool_schemas,
)


def test_every_format_has_an_instruction() -> None:
    prompt_set = load_prompts()
    for answer_format in AnswerFormat:
        assert answer_instruction(prompt_set, answer_format).strip()


def test_system_prompt_is_mode_specific() -> None:
    prompt_set = load_prompts()
    no_tools = build_system_prompt(prompt_set, Mode.NO_TOOLS)
    numpy = build_system_prompt(prompt_set, Mode.NUMPY)
    assert "no compute tool" in no_tools
    assert "you do not have to" in numpy
    assert "Do not search" in numpy
    assert "CadQuery" in build_system_prompt(prompt_set, Mode.CADQUERY)


def test_the_mode_text_is_part_of_the_prompt_hash() -> None:
    prompt_set = load_prompts()
    before = prompt_set_sha256(prompt_set)
    prompt_set.modes[Mode.NUMPY] += "\nChanged."
    assert prompt_set_sha256(prompt_set) != before


def test_tool_declarations() -> None:
    assert [tool["function"]["name"] for tool in tool_schemas(Mode.NO_TOOLS)] == [
        "submit_answer"
    ]
    assert [tool["function"]["name"] for tool in tool_schemas(Mode.NUMPY)] == [
        "bash",
        "submit_answer",
    ]


def test_the_bash_tool_takes_one_command_string() -> None:
    bash = tool_schemas(Mode.CADQUERY)[0]["function"]
    assert bash["parameters"]["required"] == ["command"]
    assert bash["parameters"]["properties"]["command"]["type"] == "string"


def test_hashes_are_stable() -> None:
    prompt_set = load_prompts()
    assert prompt_set_sha256(prompt_set) == prompt_set_sha256(load_prompts())
    first = tool_schema_sha256(tool_schemas(Mode.CADQUERY))
    second = tool_schema_sha256(tool_schemas(Mode.CADQUERY))
    assert first == second


def test_the_system_prompt_requires_a_submit_tool_call() -> None:
    prompt_set = load_prompts()
    for mode in Mode:
        text = build_system_prompt(prompt_set, mode)
        assert "submit_answer" in text
        assert "not a submission" in text


def test_nudge_names_the_budget() -> None:
    prompt_set = load_prompts()
    text = nudge_text(prompt_set, remaining=2, budget=10)
    assert "2" in text
    assert "10" in text
