"""Load the harness prompt data and build the tool declarations."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
from typing import Any

import yaml
from pydantic import BaseModel, ConfigDict, Field, model_validator

from eval.contracts import AnswerFormat, Mode, PromptOnlyRow
from eval.errors import ConfigError

DEFAULT_PROMPTS_PATH = Path(__file__).parent / "prompts" / "prompts.yaml"
BASH_TOOL_NAME = "bash"

SUBMIT_TOOL_NAMES: dict[AnswerFormat, str] = {
    AnswerFormat.MULTIPLE_CHOICE: "submit_choice",
    AnswerFormat.NUMBER: "submit_number",
    AnswerFormat.INTEGER: "submit_integer",
    AnswerFormat.BOOLEAN: "submit_boolean",
    AnswerFormat.COORDINATE: "submit_coordinate",
    AnswerFormat.BOUNDING_BOX: "submit_bbox",
    AnswerFormat.STRUCTURED: "submit_structured",
}


def _vec3_object(description: str) -> dict[str, Any]:
    """A three-component vector whose components are canonical decimal text.

    The structured answer stores components as strings so exact comparison does
    not depend on a float round-trip. The structured registry keeps that shape.
    """

    return {
        "type": "object",
        "description": description,
        "properties": {
            "x": {"type": "string", "description": "Canonical decimal text."},
            "y": {"type": "string", "description": "Canonical decimal text."},
            "z": {"type": "string", "description": "Canonical decimal text."},
        },
        "required": ["x", "y", "z"],
        "additionalProperties": False,
    }


_STRUCTURED_SCHEMAS: dict[tuple[str, str], dict[str, Any]] = {
    ("cadqa-answer-v2", "cadquery_workplane_state"): {
        "type": "object",
        "properties": {
            "origin": _vec3_object("The workplane origin in the program frame."),
            "x_direction": _vec3_object(
                "The workplane local +x axis in the program frame."
            ),
            "normal": _vec3_object("The workplane normal in the program frame."),
        },
        "required": ["origin", "x_direction", "normal"],
        "additionalProperties": False,
    }
}


class PromptSet(BaseModel):
    """The prompt data in ``eval/prompts/prompts.yaml``."""

    model_config = ConfigDict(extra="forbid")

    version: int = Field(ge=1)
    system: str = Field(min_length=1)
    nudge: str = Field(min_length=1)
    forced_submit: str = Field(min_length=1)
    modes: dict[Mode, str] = Field(min_length=1)
    formats: dict[AnswerFormat, str]

    @model_validator(mode="after")
    def _check_every_variant(self) -> PromptSet:
        missing_formats = [
            answer_format.value
            for answer_format in AnswerFormat
            if answer_format not in self.formats
        ]
        missing_modes = [mode.value for mode in Mode if mode not in self.modes]
        if missing_formats:
            raise ValueError(f"prompt set is missing answer formats: {missing_formats}")
        if missing_modes:
            raise ValueError(f"prompt set is missing modes: {missing_modes}")
        return self


def load_prompts(path: Path | None = None) -> PromptSet:
    """Read the prompt YAML and validate it."""

    prompt_path = path or DEFAULT_PROMPTS_PATH
    try:
        data = yaml.safe_load(prompt_path.read_text(encoding="utf-8"))
    except OSError as error:
        raise ConfigError(f"cannot read prompts {prompt_path}: {error}") from error
    except yaml.YAMLError as error:
        raise ConfigError(f"invalid prompts {prompt_path}: {error}") from error
    try:
        return PromptSet.model_validate(data)
    except ValueError as error:
        raise ConfigError(f"invalid prompts {prompt_path}: {error}") from error


def prompt_set_sha256(prompt_set: PromptSet) -> str:
    """Hash the prompt data that is part of the run identity."""

    encoded = json.dumps(
        prompt_set.model_dump(mode="json"), sort_keys=True, separators=(",", ":")
    ).encode()
    return hashlib.sha256(encoded).hexdigest()


def mode_tool_text(prompt_set: PromptSet, mode: Mode) -> str:
    """The mode-specific text inserted into the system prompt."""

    return prompt_set.modes[mode]


def build_system_prompt(prompt_set: PromptSet, mode: Mode) -> str:
    """Render the fixed system prompt for one mode."""

    return prompt_set.system.replace("{tools}", mode_tool_text(prompt_set, mode))


def answer_instruction(prompt_set: PromptSet, answer_format: AnswerFormat) -> str:
    """Return the per-format answer instruction."""

    return prompt_set.formats[answer_format]


def nudge_text(prompt_set: PromptSet, remaining: int, budget: int) -> str:
    """Render the limit nudge."""

    return prompt_set.nudge.replace("{remaining}", str(remaining)).replace(
        "{budget}", str(budget)
    )


def _function(
    name: str, description: str, parameters: dict[str, Any]
) -> dict[str, Any]:
    return {
        "type": "function",
        "function": {
            "name": name,
            "description": description,
            "parameters": parameters,
        },
    }


def _object_schema(properties: dict[str, Any], required: list[str]) -> dict[str, Any]:
    return {
        "type": "object",
        "properties": properties,
        "required": required,
        "additionalProperties": False,
    }


def _vec3_array() -> dict[str, Any]:
    return {
        "type": "array",
        "items": {"type": "number"},
        "minItems": 3,
        "maxItems": 3,
    }


def bash_tool_schema() -> dict[str, Any]:
    return _function(
        BASH_TOOL_NAME,
        (
            "Run one command with bash in the sandbox and return its output and "
            "exit code. The workspace at /sandbox is private and persists for the "
            "trial; the network is off. Every call starts in /sandbox with a "
            "fresh environment, so a directory change or an exported variable "
            "does not carry to the next call. Several calls in one message run "
            "in parallel."
        ),
        _object_schema(
            {"command": {"type": "string", "description": "The bash command to run."}},
            ["command"],
        ),
    )


def submit_tool_name(answer_format: AnswerFormat) -> str:
    """The one submit tool name for an answer format."""

    return SUBMIT_TOOL_NAMES[answer_format]


def _structured_schema(task: PromptOnlyRow) -> dict[str, Any]:
    key = (task.answer_schema_version, task.answer_meaning)
    schema = _STRUCTURED_SCHEMAS.get(key)
    if schema is None:
        raise ConfigError(
            "no structured submit schema for answer_schema_version "
            f"{task.answer_schema_version!r} and answer_meaning "
            f"{task.answer_meaning!r}"
        )
    return schema


def submit_tool_schema(task: PromptOnlyRow) -> dict[str, Any]:
    """Build the typed submit tool selected by the row's answer format."""

    name = submit_tool_name(task.answer_format)
    match task.answer_format:
        case AnswerFormat.MULTIPLE_CHOICE:
            description = "Submit the choice label and end the trial."
            parameters = _object_schema(
                {
                    "label": {
                        "type": "string",
                        "description": "The label of the correct choice, such as B.",
                    }
                },
                ["label"],
            )
        case AnswerFormat.NUMBER:
            description = "Submit one number and end the trial."
            parameters = _object_schema(
                {"value": {"type": "number", "description": "The numeric answer."}},
                ["value"],
            )
        case AnswerFormat.INTEGER:
            description = "Submit one integer and end the trial."
            parameters = _object_schema(
                {"value": {"type": "integer", "description": "The integer answer."}},
                ["value"],
            )
        case AnswerFormat.BOOLEAN:
            description = "Submit true or false and end the trial."
            parameters = _object_schema(
                {"value": {"type": "boolean", "description": "The boolean answer."}},
                ["value"],
            )
        case AnswerFormat.COORDINATE:
            description = "Submit one point and end the trial."
            parameters = _object_schema(
                {
                    "x": {"type": "number", "description": "The x component."},
                    "y": {"type": "number", "description": "The y component."},
                    "z": {"type": "number", "description": "The z component."},
                },
                ["x", "y", "z"],
            )
        case AnswerFormat.BOUNDING_BOX:
            description = "Submit the bounding box and end the trial."
            parameters = _object_schema(
                {
                    "min": {
                        **_vec3_array(),
                        "description": "The minimum corner.",
                    },
                    "max": {
                        **_vec3_array(),
                        "description": "The maximum corner.",
                    },
                },
                ["min", "max"],
            )
        case AnswerFormat.STRUCTURED:
            description = "Submit the structured answer and end the trial."
            parameters = _structured_schema(task)
        case _ as unreachable:
            raise ConfigError(f"no submit tool schema for {unreachable!r}")
    return _function(name, description, parameters)


def tool_schemas(mode: Mode, task: PromptOnlyRow) -> list[dict[str, Any]]:
    """Return the tool declarations sent for one task.

    One submit tool is selected from ``answer_format``; the LLM model never
    chooses among submit tools. Tool names and schemas are part of the run
    identity, so a change starts a new run.
    """

    submit = submit_tool_schema(task)
    if mode is Mode.NO_TOOLS:
        return [submit]
    return [bash_tool_schema(), submit]


def tool_catalog_key(task: PromptOnlyRow) -> str:
    """The identity key of a task's submit tool.

    A structured schema depends on the answer schema version and meaning, not
    only on the tool name, so both are part of the key.
    """

    name = submit_tool_name(task.answer_format)
    if task.answer_format is AnswerFormat.STRUCTURED:
        return f"{name}:{task.answer_schema_version}:{task.answer_meaning}"
    return name


def run_tool_catalog(
    mode: Mode, tasks: list[PromptOnlyRow]
) -> dict[str, dict[str, Any]]:
    """Every distinct tool schema one run can send, keyed for the identity hash."""

    catalog: dict[str, dict[str, Any]] = {}
    if mode is not Mode.NO_TOOLS:
        catalog[BASH_TOOL_NAME] = bash_tool_schema()
    for task in tasks:
        catalog[tool_catalog_key(task)] = submit_tool_schema(task)
    return dict(sorted(catalog.items()))


def serialize_submission(answer_format: AnswerFormat, arguments: dict[str, Any]) -> str:
    """Write a typed submit call as the response envelope the grader reads."""

    answer: Any = None
    match answer_format:
        case AnswerFormat.MULTIPLE_CHOICE:
            answer = arguments.get("label")
        case AnswerFormat.NUMBER | AnswerFormat.INTEGER | AnswerFormat.BOOLEAN:
            answer = arguments.get("value")
        case AnswerFormat.COORDINATE:
            answer = [arguments.get("x"), arguments.get("y"), arguments.get("z")]
        case AnswerFormat.BOUNDING_BOX:
            answer = {"min": arguments.get("min"), "max": arguments.get("max")}
        case AnswerFormat.STRUCTURED:
            answer = dict(arguments)
        case _ as unreachable:
            raise ValueError(f"unknown answer format {unreachable!r}")
    return json.dumps({"answer": answer}, sort_keys=True)


def tool_schema_sha256(catalog: dict[str, dict[str, Any]]) -> str:
    """Hash the exact tool declarations that are part of the run identity."""

    encoded = json.dumps(catalog, sort_keys=True, separators=(",", ":")).encode()
    return hashlib.sha256(encoded).hexdigest()
