"""Load the harness prompt data and build the tool declarations."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
from typing import Any

import yaml
from pydantic import BaseModel, ConfigDict, Field, model_validator

from eval.contracts import AnswerFormat, Mode
from eval.errors import ConfigError

DEFAULT_PROMPTS_PATH = Path(__file__).parent / "prompts" / "prompts.yaml"
BASH_TOOL_NAME = "bash"
SUBMIT_TOOL_NAME = "submit_answer"


class PromptSet(BaseModel):
    """The prompt data in ``eval/prompts/prompts.yaml``."""

    model_config = ConfigDict(extra="forbid")

    version: int = Field(ge=1)
    system: str = Field(min_length=1)
    nudge: str = Field(min_length=1)
    formats: dict[AnswerFormat, str]

    @model_validator(mode="after")
    def _check_every_format(self) -> PromptSet:
        missing = [
            answer_format.value
            for answer_format in AnswerFormat
            if answer_format not in self.formats
        ]
        if missing:
            raise ValueError(f"prompt set is missing answer formats: {missing}")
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


def mode_tool_text(mode: Mode) -> str:
    """The mode-specific sentence inserted into the system prompt."""

    match mode:
        case Mode.NO_TOOLS:
            return (
                "There is no compute tool in this mode. Answer from the prompt alone."
            )
        case Mode.NUMPY:
            return (
                "You may call bash(command) to run Python with NumPy. "
                "There is no CadQuery and no network."
            )
        case Mode.CADQUERY:
            return (
                "You may call bash(command) to run Python with CadQuery and OCP. "
                "There is no network."
            )


def build_system_prompt(prompt_set: PromptSet, mode: Mode) -> str:
    """Render the fixed system prompt for one mode."""

    return prompt_set.system.replace("{tools}", mode_tool_text(mode))


def answer_instruction(prompt_set: PromptSet, answer_format: AnswerFormat) -> str:
    """Return the per-format answer instruction."""

    return prompt_set.formats[answer_format]


def nudge_text(prompt_set: PromptSet, remaining: int, budget: int) -> str:
    """Render the limit nudge."""

    return prompt_set.nudge.replace("{remaining}", str(remaining)).replace(
        "{budget}", str(budget)
    )


def tool_schemas(mode: Mode) -> list[dict[str, Any]]:
    """Return the tool declarations sent with every completion.

    The surface follows the common agent convention: a ``bash`` tool taking one
    command string, and a terminal ``submit_answer`` tool whose argument is the
    answer text. Tool names are part of the run identity, so a rename starts a
    new run.
    """

    submit: dict[str, Any] = {
        "type": "function",
        "function": {
            "name": SUBMIT_TOOL_NAME,
            "description": "Submit the final answer and end the trial.",
            "parameters": {
                "type": "object",
                "properties": {
                    "answer": {
                        "type": "string",
                        "description": (
                            "A JSON object with an answer key, such as "
                            '{"answer": 25.13}. The runner writes it verbatim.'
                        ),
                    }
                },
                "required": ["answer"],
                "additionalProperties": False,
            },
        },
    }
    if mode is Mode.NO_TOOLS:
        return [submit]
    shell: dict[str, Any] = {
        "type": "function",
        "function": {
            "name": BASH_TOOL_NAME,
            "description": (
                "Run one command with bash in the sandbox and return its output "
                "and exit code. The workspace at /sandbox is private and "
                "persists for the trial; the network is off. Every call starts "
                "in /sandbox with a fresh environment, so a directory change or "
                "an exported variable does not carry to the next call. Several "
                "calls in one message run in parallel."
            ),
            "parameters": {
                "type": "object",
                "properties": {
                    "command": {
                        "type": "string",
                        "description": "The bash command to run.",
                    }
                },
                "required": ["command"],
                "additionalProperties": False,
            },
        },
    }
    return [shell, submit]


def tool_schema_sha256(tools: list[dict[str, Any]]) -> str:
    """Hash the exact tool declarations that are part of the run identity."""

    encoded = json.dumps(tools, sort_keys=True, separators=(",", ":")).encode()
    return hashlib.sha256(encoded).hexdigest()
