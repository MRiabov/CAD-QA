"""Task definitions, CAD graph entities, and clue-bound entity bindings.

The release row carries the prompt and the answer, not the clue-to-entity
binding. This module reads the run's ``TaskDefinition`` set and the ``02c``
CAD graph entities, then maps a definition's target and clue-bound entity keys to
the geometric fingerprints the scene uses for colouring.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import threading
from pathlib import Path
from typing import Any
from uuid import UUID

import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field
from task_scene import CLUE_COLORS, TARGET_COLOR, Highlight, merge_highlight

ENTITY_CATEGORIES = frozenset({"face", "edge", "vertex"})


class TargetBinding(BaseModel):
    """The definition's target: one entity or one measurement."""

    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    binding_kind: str = Field(alias="kind", min_length=1)
    entity_key: UUID | None = Field(default=None, alias="node_id")
    measurement_name: str | None = None


class ClueResult(BaseModel):
    """The bound entities and counts of one clue."""

    model_config = ConfigDict(extra="ignore")

    bound_entities: list[UUID] = Field(default_factory=list)


class TaskClue(BaseModel):
    """One clue, reduced to what the scene needs."""

    model_config = ConfigDict(extra="ignore")

    clue_id: str = Field(min_length=1)
    order: int = Field(ge=1)
    clue_type: str = Field(min_length=1)
    result: ClueResult


class TaskDefinitionRow(BaseModel):
    """The task-definition columns the browser reads."""

    model_config = ConfigDict(extra="ignore")

    task_id: str = Field(min_length=1)
    definition_sha256: str = Field(min_length=64, max_length=64)
    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)
    target_binding: TargetBinding
    task_clues: list[TaskClue] = Field(default_factory=list)


def definition_part_paths(definitions: Path) -> list[Path]:
    """Resolve a task-definition pipeline stage directory, parts directory, or file."""

    if definitions.is_file():
        return [definitions]
    if not definitions.is_dir():
        raise SystemExit(f"definitions path does not exist: {definitions}")
    parts = definitions / "parts"
    if parts.is_dir():
        return sorted(parts.glob("*.parquet"))
    return sorted(definitions.glob("*.parquet"))


def load_task_definitions(definitions: Path) -> dict[str, TaskDefinitionRow]:
    """Read the task definitions keyed by ``task_id``."""

    by_task: dict[str, TaskDefinitionRow] = {}
    for path in definition_part_paths(definitions):
        table = pq.read_table(path)
        for record in table.to_pylist():
            row = TaskDefinitionRow.model_validate(record)
            if row.task_id in by_task:
                raise SystemExit(
                    f"task definition {row.task_id} is in more than one part"
                )
            by_task[row.task_id] = row
    if not by_task:
        raise SystemExit(f"no task definitions under {definitions}")
    return by_task


def definition_hashes(definitions: dict[str, TaskDefinitionRow]) -> dict[str, str]:
    """The ``task_id`` to ``definition_sha256`` map the review ledger keys on."""

    return {task_id: row.definition_sha256 for task_id, row in definitions.items()}


def graph_entity_paths(graph: Path) -> list[Path]:
    """Resolve one graph part directory or a parts directory of parts."""

    if graph.is_file():
        if graph.name != "nodes.parquet":
            raise SystemExit(f"graph file is not nodes.parquet: {graph}")
        return [graph]
    if not graph.is_dir():
        raise SystemExit(f"graph path does not exist: {graph}")
    direct = graph / "nodes.parquet"
    if direct.is_file():
        return [direct]
    paths = sorted(graph.glob("*/nodes.parquet"))
    if not paths:
        raise SystemExit(f"{graph} has no nodes.parquet")
    return paths


class ProgramEntities:
    """The final-state entity key to ``(category, fingerprint)`` map of one program."""

    def __init__(
        self,
        entities: dict[UUID, tuple[str, str]],
        identity: str | None = None,
    ) -> None:
        self.entities = entities
        self.identity = identity


class GraphIndex:
    """Lazy program-scoped reader over the ``02c`` CAD graph entities."""

    def __init__(self, paths: list[Path]) -> None:
        self.paths = paths
        self._lock = threading.Lock()
        self._cache: dict[str, ProgramEntities] = {}

    def entities(self, program_id: str) -> ProgramEntities:
        """Read the final state's face, edge, and vertex entities for one program."""
        with self._lock:
            cached = self._cache.get(program_id)
        if cached is not None:
            return cached
        rows: list[dict[str, Any]] = []
        for path in self.paths:
            table = pq.read_table(
                path,
                columns=[
                    "program_id",
                    "node_id",
                    "node_type",
                    "state_id",
                    "attributes",
                ],
                filters=[("program_id", "=", program_id)],
            )
            rows.extend(table.to_pylist())
        final_state: str | None = None
        graph_identity: str | None = None
        for row in rows:
            if row["node_type"] == "cadquery_program" and graph_identity is None:
                attributes = row.get("attributes") or {}
                program_attributes = attributes.get("cadquery_program") or {}
                graph_identity = program_attributes.get("graph_identity_sha256")
                continue
            if row["node_type"] != "solid_state" or final_state is not None:
                continue
            attributes = row.get("attributes") or {}
            state = attributes.get("solid_state") or {}
            if state.get("is_final"):
                final_state = row.get("state_id")
        entities: dict[UUID, tuple[str, str]] = {}
        if final_state is not None:
            for row in rows:
                entity_type = row["node_type"]
                if entity_type not in ENTITY_CATEGORIES:
                    continue
                if row.get("state_id") != final_state:
                    continue
                attributes = row.get("attributes") or {}
                category_attributes = attributes.get(entity_type) or {}
                fingerprint = category_attributes.get("fingerprint_sha256")
                cad_graph_key = row.get("node_id")
                if fingerprint is None or cad_graph_key is None:
                    continue
                entities[cad_graph_key] = (entity_type, fingerprint)
        result = ProgramEntities(entities, graph_identity)
        with self._lock:
            self._cache[program_id] = result
        return result

    def identity(self, program_id: str) -> str | None:
        """The graph identity of one program, when the graph carries it."""

        return self.entities(program_id).identity


def build_highlights(
    definition: TaskDefinitionRow | None,
    graph: GraphIndex | None,
) -> dict[tuple[str, str], Highlight]:
    """Map a definition's bound entities to scene colours and labels."""

    if definition is None or graph is None:
        return {}
    entities = graph.entities(definition.program_id).entities
    if not entities:
        return {}
    highlights: dict[tuple[str, str], Highlight] = {}

    def bind(cad_graph_key: UUID | None, highlight: Highlight) -> None:
        if cad_graph_key is None:
            return
        entity = entities.get(cad_graph_key)
        if entity is None:
            return
        existing = highlights.get(entity)
        highlights[entity] = (
            highlight if existing is None else merge_highlight(existing, highlight)
        )

    for clue in sorted(definition.task_clues, key=lambda item: item.order):
        color = CLUE_COLORS[(clue.order - 1) % len(CLUE_COLORS)]
        highlight = Highlight(
            key=f"clue-{clue.order}",
            label=str(clue.order),
            detail=f"clue {clue.order}: {clue.clue_type}",
            color=color,
            rank=clue.order + 1,
        )
        for cad_graph_key in clue.result.bound_entities:
            bind(cad_graph_key, highlight)

    target = definition.target_binding
    if target.binding_kind == "entity":
        bind(
            target.entity_key,
            Highlight(
                key="target",
                label="T",
                detail="target entity",
                color=TARGET_COLOR,
                rank=0,
            ),
        )
    return highlights
