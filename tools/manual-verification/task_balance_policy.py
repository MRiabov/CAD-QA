"""The balance-policy subset the Distribution view compares against.

The generator's ``balance.yaml`` carries every quota and balance number, and
``05`` enforces it. The Distribution view reads only the bounds and targets a
whole-input count can be compared with, so this module models that subset and
keeps the rest of the document out of the browser's way. Unknown keys are
ignored: the policy file is the generator's record, not this tool's.

The policy is a release document. Gold records are not a release composition,
so the browser does not load one for a gold input.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

from pathlib import Path
from typing import Literal

import yaml
from pydantic import BaseModel, ConfigDict, Field

TargetShare = float | Literal["equal"]


class ReleaseBalance(BaseModel):
    """The release-level floors and split shares the view compares with."""

    model_config = ConfigDict(extra="ignore", frozen=True)

    splits: dict[str, float] = Field(default_factory=dict)
    share_tolerance: float = Field(default=0.0, ge=0.0, le=1.0)
    built_shape_min_share: float = Field(default=0.0, ge=0.0, le=1.0)


class ValueBalance(BaseModel):
    """One dimension value's override of the dimension bounds."""

    model_config = ConfigDict(extra="ignore", frozen=True, populate_by_name=True)

    minimum: float | None = Field(default=None, alias="min", ge=0.0, le=1.0)
    maximum: float | None = Field(default=None, alias="max", ge=0.0, le=1.0)
    target: TargetShare | None = None


class DimensionBalance(BaseModel):
    """The default bounds and per-value overrides of one coverage dimension."""

    model_config = ConfigDict(extra="ignore", frozen=True, populate_by_name=True)

    minimum: float | None = Field(default=None, alias="min", ge=0.0, le=1.0)
    maximum: float | None = Field(default=None, alias="max", ge=0.0, le=1.0)
    target: TargetShare | None = None
    values: dict[str, ValueBalance] = Field(default_factory=dict)

    def minimum_of(self, value: str) -> float | None:
        """One dimension value's minimum share, with its override taking precedence."""

        override = self.values.get(value)
        if override is not None and override.minimum is not None:
            return override.minimum
        return self.minimum

    def target_of(self, value: str) -> float | None:
        """One dimension value's numeric target share, or none for ``equal`` and absent."""

        override = self.values.get(value)
        target = override.target if override is not None else None
        if target is None:
            target = self.target
        if isinstance(target, float):
            return target
        return None


class BalancePolicy(BaseModel):
    """The balance-policy subset the Distribution view reads."""

    model_config = ConfigDict(extra="ignore", frozen=True)

    version: int = Field(ge=1)
    release: ReleaseBalance = Field(default_factory=ReleaseBalance)
    dimensions: dict[str, DimensionBalance] = Field(default_factory=dict)

    def operation_targets(self) -> dict[str, float]:
        """Every targeted clue operation and its share, before normalization."""

        operation = self.dimensions.get("operation")
        if operation is None:
            return {}
        targets: dict[str, float] = {}
        for value in operation.values:
            target = operation.target_of(value)
            if target is not None:
                targets[value] = target
        return targets

def load_balance_policy(path: Path) -> BalancePolicy:
    """Read one balance policy, keeping only the subset the view compares with."""

    document = yaml.safe_load(path.read_text(encoding="utf-8"))
    if not isinstance(document, dict):
        raise TypeError(f"{path} is not a balance policy mapping")
    return BalancePolicy.model_validate(document)
