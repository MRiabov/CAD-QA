from __future__ import annotations

import json

import pytest

from eval.contracts import AnswerFormat, Mode, PromptOnlyRow, Split
from eval.errors import ConfigError
from eval.prompts import (
    answer_instruction,
    build_system_prompt,
    load_prompts,
    nudge_text,
    prompt_set_sha256,
    run_tool_catalog,
    serialize_submission,
    submit_tool_schema,
    tool_catalog_key,
    tool_schema_sha256,
    tool_schemas,
)
from eval.tests.helpers import prompt_sha

EXPECTED_TOOL_NAMES = {
    AnswerFormat.MULTIPLE_CHOICE: "submit_choice",
    AnswerFormat.NUMBER: "submit_number",
    AnswerFormat.INTEGER: "submit_integer",
    AnswerFormat.BOOLEAN: "submit_boolean",
    AnswerFormat.COORDINATE: "submit_coordinate",
    AnswerFormat.BOUNDING_BOX: "submit_bbox",
    AnswerFormat.STRUCTURED: "submit_structured",
}


def _task(
    answer_format: AnswerFormat = AnswerFormat.NUMBER,
    answer_meaning: str = "position",
    answer_schema_version: str = "1",
) -> PromptOnlyRow:
    prompt = "What is the volume?"
    return PromptOnlyRow(
        task_id="cadqatask:test-0",
        split=Split.TEST,
        prompt=prompt,
        prompt_sha256=prompt_sha(prompt),
        answer_format=answer_format,
        answer_meaning=answer_meaning,
        answer_schema_version=answer_schema_version,
    )


def _structured_task() -> PromptOnlyRow:
    return _task(
        AnswerFormat.STRUCTURED,
        answer_meaning="cadquery_workplane_state",
        answer_schema_version="cadqa-answer-v2",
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


def test_the_system_prompt_does_not_name_the_dataset() -> None:
    prompt_set = load_prompts()
    for mode in Mode:
        assert "CAD-QA" not in build_system_prompt(prompt_set, mode)


def test_the_mode_text_is_part_of_the_prompt_hash() -> None:
    prompt_set = load_prompts()
    before = prompt_set_sha256(prompt_set)
    prompt_set.modes[Mode.NUMPY] += "\nChanged."
    assert prompt_set_sha256(prompt_set) != before


def test_each_format_selects_one_submit_tool() -> None:
    for answer_format, tool_name in EXPECTED_TOOL_NAMES.items():
        task = (
            _structured_task()
            if answer_format is AnswerFormat.STRUCTURED
            else _task(answer_format)
        )
        tools = tool_schemas(Mode.NO_TOOLS, task)
        assert [tool["function"]["name"] for tool in tools] == [tool_name]


def test_tool_declarations_include_bash_in_tool_modes() -> None:
    task = _task()
    assert [tool["function"]["name"] for tool in tool_schemas(Mode.NUMPY, task)] == [
        "bash",
        "submit_number",
    ]


def test_the_bash_tool_takes_one_command_string() -> None:
    bash = tool_schemas(Mode.CADQUERY, _task())[0]["function"]
    assert bash["parameters"]["required"] == ["command"]
    assert bash["parameters"]["properties"]["command"]["type"] == "string"


def test_the_coordinate_tool_takes_three_numbers() -> None:
    parameters = submit_tool_schema(_task(AnswerFormat.COORDINATE))["function"][
        "parameters"
    ]
    assert parameters["required"] == ["x", "y", "z"]
    for component in ("x", "y", "z"):
        assert parameters["properties"][component]["type"] == "number"


def test_the_bbox_tool_takes_two_vectors() -> None:
    parameters = submit_tool_schema(_task(AnswerFormat.BOUNDING_BOX))["function"][
        "parameters"
    ]
    assert parameters["required"] == ["min", "max"]
    for corner in ("min", "max"):
        assert parameters["properties"][corner]["minItems"] == 3
        assert parameters["properties"][corner]["maxItems"] == 3


def test_the_structured_schema_is_built_from_the_registry() -> None:
    parameters = submit_tool_schema(_structured_task())["function"]["parameters"]
    assert parameters["required"] == ["origin", "x_direction", "normal"]
    origin = parameters["properties"]["origin"]
    assert origin["required"] == ["x", "y", "z"]
    assert origin["properties"]["x"]["type"] == "string"


def test_an_unknown_structured_schema_is_a_config_error() -> None:
    task = _task(
        AnswerFormat.STRUCTURED, answer_meaning="unknown", answer_schema_version="1"
    )
    with pytest.raises(ConfigError, match="no structured submit schema"):
        submit_tool_schema(task)


def test_the_structured_catalog_key_names_version_and_meaning() -> None:
    task = _structured_task()
    assert (
        tool_catalog_key(task)
        == "submit_structured:cadqa-answer-v2:cadquery_workplane_state"
    )


def test_the_run_catalog_covers_every_used_format() -> None:
    catalog = run_tool_catalog(
        Mode.NUMPY, [_task(), _task(AnswerFormat.COORDINATE), _structured_task()]
    )
    assert list(catalog) == [
        "bash",
        "submit_coordinate",
        "submit_number",
        "submit_structured:cadqa-answer-v2:cadquery_workplane_state",
    ]


def test_serialization_writes_the_response_envelope() -> None:
    cases = [
        (AnswerFormat.MULTIPLE_CHOICE, {"label": "B"}, "B"),
        (AnswerFormat.NUMBER, {"value": 25.13}, 25.13),
        (AnswerFormat.INTEGER, {"value": 7}, 7),
        (AnswerFormat.BOOLEAN, {"value": True}, True),
        (AnswerFormat.COORDINATE, {"x": 1, "y": 2, "z": 3}, [1, 2, 3]),
        (
            AnswerFormat.BOUNDING_BOX,
            {"min": [0, 0, 0], "max": [1, 1, 1]},
            {"min": [0, 0, 0], "max": [1, 1, 1]},
        ),
        (
            AnswerFormat.STRUCTURED,
            {"origin": {"x": "1", "y": "2", "z": "3"}},
            {"origin": {"x": "1", "y": "2", "z": "3"}},
        ),
    ]
    for answer_format, arguments, expected in cases:
        assert json.loads(serialize_submission(answer_format, arguments)) == {
            "answer": expected
        }


def test_hashes_are_stable() -> None:
    prompt_set = load_prompts()
    assert prompt_set_sha256(prompt_set) == prompt_set_sha256(load_prompts())
    first = tool_schema_sha256(run_tool_catalog(Mode.CADQUERY, [_task()]))
    second = tool_schema_sha256(run_tool_catalog(Mode.CADQUERY, [_task()]))
    assert first == second


def test_the_system_prompt_requires_a_submit_tool_call() -> None:
    prompt_set = load_prompts()
    for mode in Mode:
        text = " ".join(build_system_prompt(prompt_set, mode).split())
        assert "submit tool" in text
        assert "not a submission" in text


def test_nudge_names_the_budget() -> None:
    prompt_set = load_prompts()
    text = nudge_text(prompt_set, remaining=2, budget=10)
    assert "2" in text
    assert "10" in text
