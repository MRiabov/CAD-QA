"""Load the model configuration and its API key."""

from __future__ import annotations

import os
import tomllib
from pathlib import Path

from eval.contracts import ModelConfig
from eval.errors import ConfigError


def load_model_config(path: Path) -> ModelConfig:
    """Read a TOML model configuration.

    The file has the fields in :class:`eval.contracts.ModelConfig` at its top
    level. The API key is never in the file.
    """

    try:
        data = tomllib.loads(path.read_text(encoding="utf-8"))
    except OSError as error:
        raise ConfigError(f"cannot read model config {path}: {error}") from error
    except tomllib.TOMLDecodeError as error:
        raise ConfigError(f"invalid model config {path}: {error}") from error
    try:
        return ModelConfig.model_validate(data)
    except ValueError as error:
        raise ConfigError(f"invalid model config {path}: {error}") from error


def api_key_for(config: ModelConfig) -> str:
    """Return the API key named by ``api_key_env``.

    A scripted provider does not need a key; the caller decides that before
    this function is called.
    """

    value = os.environ.get(config.api_key_env)
    if not value:
        raise ConfigError(
            f"environment variable {config.api_key_env} is not set; "
            "the model config names it and never stores the key"
        )
    return value
