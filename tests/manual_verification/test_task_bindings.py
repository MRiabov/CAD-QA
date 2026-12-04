"""Tests for release-scene clue bindings."""

from __future__ import annotations

import sys
from pathlib import Path
from typing import cast
from uuid import UUID

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import named_set_definition
from task_bindings import (
    GraphIndex,
    GraphMeasurement,
    ProgramEntities,
    build_highlights,
    presented_clue_numbers,
)


class FakeGraph:
    """A graph index with the entities and measurements one test supplies."""

    def __init__(
        self,
        entities: dict[UUID, tuple[str, str]],
        measurements: dict[tuple[UUID, str], GraphMeasurement] | None = None,
    ) -> None:
        self.program = ProgramEntities(entities)
        self._measurements = measurements or {}

    def entities(self, program_id: str) -> ProgramEntities:
        return self.program

    def measurements(
        self, program_id: str
    ) -> dict[tuple[UUID, str], GraphMeasurement]:
        return self._measurements


def _graph(keys: dict[str, UUID]) -> GraphIndex:
    entities: dict[UUID, tuple[str, str]] = {}
    for name, key in keys.items():
        category = "face" if name.startswith("face") else "edge"
        entities[key] = (category, name.replace("_", "-"))
    return cast(GraphIndex, FakeGraph(entities))


def test_presented_numbers_shift_by_the_declaration() -> None:
    definition, _ = named_set_definition()

    numbers = presented_clue_numbers(definition)

    assert numbers.clue_items == {
        "clue-1": 2,
        "clue-2": 3,
        "clue-3": 4,
        "clue-4": 5,
    }
    assert numbers.set_items == {"R1": (1, 2)}


def test_named_set_members_use_the_set_label_and_presented_items() -> None:
    definition, keys = named_set_definition()

    highlights = build_highlights(definition, _graph(keys))

    assert highlights[("face", "face-a")].label == "R1,1,2,4-ref,5-ref"
    assert highlights[("face", "face-b")].label == "R1,1,2,4-ref"
    assert highlights[("edge", "target-edge")].label == "T,3,4,5"
    assert highlights[("edge", "other-edge")].label == "3"
    assert highlights[("edge", "third-edge")].label == "3,4"
    assert highlights[("edge", "reference-edge")].label == "3-ref"
    assert not any(
        "1-ref" in highlight.label or "2-ref" in highlight.label
        for highlight in highlights.values()
    )


def test_a_direct_named_set_read_does_not_repeat_the_set_as_ref() -> None:
    definition, keys = named_set_definition()
    last = definition.task_clues[-1]
    assert last.check.relation is not None
    assert last.check.relation.object is not None
    last.check.relation.object.aggregation = None

    highlights = build_highlights(definition, _graph(keys))

    assert highlights[("face", "face-a")].label == "R1,1,2,4-ref"
    assert "5-ref" not in highlights[("face", "face-a")].label
    assert "5-ref" not in highlights[("face", "face-b")].label
