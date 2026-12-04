"""Task definitions, CAD graph entities, and clue-bound entity bindings.

The release row carries the prompt and the answer, not the clue-to-entity
binding. This module reads the run's ``TaskDefinition`` set and the ``02c``
CAD graph entities, then maps a definition's target and clue-bound entity keys to
the geometric fingerprints the scene uses for colouring.

A clue reference is a set, not one entity. A comparison turns on the member
whose compared reading is nearest the target's, so the scene labels that
closest member; a relation has no single compared reading, so it labels every
member. A member that is not a face, edge, or vertex on the final solid (a
region, for example) is marked at its graph centroid instead, so a reference is
findable without pretending the final solid carries it.

The target binding names the witness the answer was read from. Every other
member of the last clue's bound set satisfies every clue and gives the same
answer, so it is a possible target: the scene colours it like the target and
labels it ``T?`` while the witness keeps the unique ``T``.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import math
import threading
from dataclasses import dataclass
from pathlib import Path
from typing import Any
from uuid import UUID

import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field
from task_scene import (
    CLUE_COLORS,
    POSSIBLE_TARGET,
    QUESTION_REF,
    REF_SUFFIX,
    TARGET_COLOR,
    ChoiceLabel,
    Highlight,
    LabelGroup,
    merge_highlight,
)

ENTITY_CATEGORIES = frozenset({"face", "edge", "vertex"})
MEASURE_CENTROID = "centroid"


class Point3D(BaseModel):
    """One graph point, as ``02c`` stores it."""

    model_config = ConfigDict(extra="ignore")

    x: float = Field()
    y: float = Field()
    z: float = Field()


class MeasurementValue(BaseModel):
    """The tagged value of one graph measurement."""

    model_config = ConfigDict(extra="ignore")

    value_kind: str = Field(alias="kind", min_length=1)
    scalar: float | None = None
    integer: int | None = None
    point: Point3D | None = None


class GraphMeasurement(BaseModel):
    """One ``measurements.parquet`` row, reduced to what the scene reads."""

    model_config = ConfigDict(extra="ignore")

    measurement_type: str = Field(min_length=1)
    value: MeasurementValue


class AggregationCheck(BaseModel):
    """The reduction a named-set read applies before binding one member."""

    model_config = ConfigDict(extra="ignore")

    aggregation_kind: str = Field(min_length=1)


class ReferenceBinding(BaseModel):
    """A clue's reference or relation object, reduced to how it names its set."""

    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    binding_kind: str = Field(min_length=1, alias="kind")
    reference_set_label: str | None = None
    aggregation: AggregationCheck | None = None


class ComparisonCheck(BaseModel):
    """The measured reading a comparison clue turns on."""

    model_config = ConfigDict(extra="ignore")

    measurement: str = Field(min_length=1)
    comparator: str = Field(min_length=1)
    reference: ReferenceBinding | None = None


class RelationCheck(BaseModel):
    """The relation a clue names; its reference is its object set."""

    model_config = ConfigDict(extra="ignore")

    relation_type: str = Field(min_length=1)
    object: ReferenceBinding | None = None


class AngleRelationCheck(BaseModel):
    """The measured angle relation; its object is a set of faces."""

    model_config = ConfigDict(extra="ignore")

    measurement: str = Field(min_length=1)
    comparator: str = Field(min_length=1)
    object: ReferenceBinding | None = None


class MeasurementCheck(BaseModel):
    """A property or aggregation that reads one measurement."""

    model_config = ConfigDict(extra="ignore")

    measurement: str = Field(min_length=1)


class CategoricalCheck(BaseModel):
    """A clue that reads a categorical feature rather than a measurement."""

    model_config = ConfigDict(extra="ignore")

    feature: str = Field(min_length=1)


class ProvenanceCheck(BaseModel):
    """A clue that states a program-provenance fact."""

    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    program_line: int | None = Field(default=None, ge=1, alias="source_line")


class ClueCheck(BaseModel):
    """The check groups a clue may carry; only some name a reference set."""

    model_config = ConfigDict(extra="ignore")

    comparison: ComparisonCheck | None = None
    relation: RelationCheck | None = None
    angle_relation: AngleRelationCheck | None = None
    property: MeasurementCheck | None = None
    categorical: CategoricalCheck | None = None
    aggregation: MeasurementCheck | None = None
    provenance: ProvenanceCheck | None = None


class EvidenceGraphEntity(BaseModel):
    """The CAD graph entity an evidence reference names."""

    model_config = ConfigDict(extra="ignore")

    entity_key: UUID | None = Field(default=None, alias="node_id")


class ClueEvidenceRef(BaseModel):
    """One reference row a clue read; an entity row names a reference member."""

    model_config = ConfigDict(extra="ignore")

    value_kind: str = Field(alias="kind", min_length=1)
    entity: EvidenceGraphEntity | None = Field(default=None, alias="node")


class TargetBinding(BaseModel):
    """The definition's target: one entity or one measurement."""

    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    binding_kind: str = Field(alias="kind", min_length=1)
    entity_key: UUID | None = Field(default=None, alias="node_id")
    measurement_name: str | None = None


class ClueResult(BaseModel):
    """The bound entities, evidence rows, and counts of one clue."""

    model_config = ConfigDict(extra="ignore")

    before_count: int = Field(default=0, ge=0)
    after_count: int = Field(default=0, ge=0)
    bound_entities: list[UUID] = Field(default_factory=list)
    evidence_refs: list[ClueEvidenceRef] = Field(default_factory=list)


class TaskClue(BaseModel):
    """One clue, reduced to what the scene needs."""

    model_config = ConfigDict(extra="ignore")

    clue_id: str = Field(min_length=1)
    order: int = Field(ge=1)
    clue_type: str = Field(min_length=1)
    check: ClueCheck = Field(default_factory=ClueCheck)
    result: ClueResult


class ReferenceSetRow(BaseModel):
    """A declared named reference set and the clues that narrow it."""

    model_config = ConfigDict(extra="ignore")

    label: str = Field(min_length=1)
    category: str = Field(min_length=1)
    state_scope: str = Field(min_length=1)
    declared_count: int = Field(ge=0)
    clue_ids: list[str] = Field(default_factory=list)


class ChoiceCandidate(BaseModel):
    """The typed candidate one option names; only its candidate kind matters."""

    model_config = ConfigDict(extra="ignore")

    candidate_kind: str = Field(alias="kind", min_length=1)


class ChoicePoolEntry(BaseModel):
    """One multiple-choice option and the CAD graph entity it names."""

    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    label: str = Field(min_length=1, max_length=2)
    candidate: ChoiceCandidate
    entity_key: UUID | None = Field(default=None, alias="node_id")


class TaskDefinitionRow(BaseModel):
    """The task-definition columns the browser reads."""

    model_config = ConfigDict(extra="ignore")

    task_id: str = Field(min_length=1)
    definition_sha256: str = Field(min_length=64, max_length=64)
    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)
    target_binding: TargetBinding
    reference_sets: list[ReferenceSetRow] = Field(default_factory=list)
    task_clues: list[TaskClue] = Field(default_factory=list)
    reference_clue_id: str | None = None
    choice_pool: list[ChoicePoolEntry] = Field(default_factory=list)


@dataclass(frozen=True)
class PresentedNumbers:
    """The item number each clue and named-set item takes in the prompt."""

    clue_items: dict[str, int]
    set_items: dict[str, tuple[int, ...]]


def presented_clue_numbers(definition: TaskDefinitionRow) -> PresentedNumbers:
    """Map clue IDs to the item numbers the prompt presents.

    The prompt opens each named set's chain with its declaration, then its set
    clues, and only then the target clues. The definition's clue order omits the
    declaration, so a label that used it directly would be short by one for every
    declared set.
    """

    clues_by_id = {clue.clue_id: clue for clue in definition.task_clues}
    numbers: dict[str, int] = {}
    set_items: dict[str, tuple[int, ...]] = {}
    set_clue_ids: set[str] = set()
    item = 0
    for reference_set in definition.reference_sets:
        item += 1
        items = [item]
        for clue_id in reference_set.clue_ids:
            if clue_id not in clues_by_id:
                continue
            item += 1
            numbers[clue_id] = item
            items.append(item)
            set_clue_ids.add(clue_id)
        set_items[reference_set.label] = tuple(items)
    for clue in sorted(definition.task_clues, key=lambda clue: clue.order):
        if clue.clue_id in set_clue_ids:
            continue
        item += 1
        numbers[clue.clue_id] = item
    return PresentedNumbers(clue_items=numbers, set_items=set_items)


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
    """The final-state entity map, CAD graph entity types, and graph identity."""

    def __init__(
        self,
        entities: dict[UUID, tuple[str, str]],
        identity: str | None = None,
        entity_types: dict[UUID, str] | None = None,
    ) -> None:
        self.entities = entities
        self.identity = identity
        self.entity_types = entity_types or {}


class GraphIndex:
    """Lazy program-scoped reader over the ``02c`` CAD graph entities."""

    def __init__(self, paths: list[Path]) -> None:
        self.paths = paths
        self._lock = threading.Lock()
        self._cache: dict[str, ProgramEntities] = {}
        self._measurements: dict[str, dict[tuple[UUID, str], GraphMeasurement]] = {}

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
        entity_types: dict[UUID, str] = {}
        for row in rows:
            cad_graph_key = row.get("node_id")
            if cad_graph_key is not None:
                entity_types[cad_graph_key] = row["node_type"]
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
        result = ProgramEntities(entities, graph_identity, entity_types)
        with self._lock:
            self._cache[program_id] = result
        return result

    def identity(self, program_id: str) -> str | None:
        """The graph identity of one program, when the graph carries it."""

        return self.entities(program_id).identity

    def measurements(self, program_id: str) -> dict[tuple[UUID, str], GraphMeasurement]:
        """Read one program's measurement rows, keyed by CAD graph entity and type."""

        with self._lock:
            cached = self._measurements.get(program_id)
        if cached is not None:
            return cached
        rows: list[dict[str, Any]] = []
        for path in self.paths:
            measurement_path = path.with_name("measurements.parquet")
            if not measurement_path.is_file():
                continue
            table = pq.read_table(
                measurement_path,
                columns=[
                    "program_id",
                    "subject_node_id",
                    "measurement_type",
                    "value",
                ],
                filters=[("program_id", "=", program_id)],
            )
            rows.extend(table.to_pylist())
        measurements: dict[tuple[UUID, str], GraphMeasurement] = {}
        for row in rows:
            entity_key = row.get("subject_node_id")
            if entity_key is None:
                continue
            measurement = GraphMeasurement.model_validate(row)
            measurements[(entity_key, measurement.measurement_type)] = measurement
        with self._lock:
            self._measurements[program_id] = measurements
        return measurements


def _reading(
    measurements: dict[tuple[UUID, str], GraphMeasurement],
    entity_key: UUID,
    name: str,
) -> float | None:
    """One task-level measurement name on one CAD graph entity, or none.

    This mirrors ``03b``'s ``graphView.measuredValue`` for the names a
    comparison uses: ``centroid_x`` reads the x component of the ``centroid``
    row, and the count names read the integer value.
    """

    match name:
        case "centroid_x" | "centroid_y" | "centroid_z":
            measurement = measurements.get((entity_key, MEASURE_CENTROID))
            if measurement is None or measurement.value.point is None:
                return None
            point = measurement.value.point
            match name:
                case "centroid_x":
                    return point.x
                case "centroid_y":
                    return point.y
                case _:
                    return point.z
        case "area" | "length" | "volume" | "volume_change":
            measurement = measurements.get((entity_key, name))
            if measurement is None or measurement.value.scalar is None:
                return None
            return measurement.value.scalar
        case "face_count" | "edge_count" | "vertex_count":
            measurement = measurements.get((entity_key, name))
            if measurement is None or measurement.value.integer is None:
                return None
            return float(measurement.value.integer)
        case _:
            return None


def _comparison_holds(left: float, comparator: str, right: float) -> bool:
    """Whether the target reading stands in the named relation to a member."""

    match comparator:
        case "lt":
            return left < right
        case "le":
            return left <= right
        case "gt":
            return left > right
        case "ge":
            return left >= right
        case "eq":
            return math.isclose(left, right, rel_tol=1e-9, abs_tol=1e-9)
        case _:
            return False


def reference_members(clue: TaskClue) -> list[UUID]:
    """The reference set a clue read, from the entity evidence rows it recorded."""

    members: list[UUID] = []
    for reference in clue.result.evidence_refs:
        if reference.value_kind != "node" or reference.entity is None:
            continue
        entity_key = reference.entity.entity_key
        if entity_key is not None and entity_key not in members:
            members.append(entity_key)
    return members


def _clue_reference_binding(clue: TaskClue) -> ReferenceBinding | None:
    """The reference or relation object a clue names, when it has one."""

    if clue.check.comparison is not None:
        return clue.check.comparison.reference
    if clue.check.relation is not None:
        return clue.check.relation.object
    if clue.check.angle_relation is not None:
        return clue.check.angle_relation.object
    return None


def drawn_reference_members(
    clue: TaskClue,
    target_key: UUID | None,
    measurements: dict[tuple[UUID, str], GraphMeasurement],
) -> list[UUID]:
    """The reference members the scene labels for one clue.

    A comparison turns on one member: the one whose compared reading is nearest
    the target's and still satisfies the comparator, so the labels do not spread
    over the whole set. A relation names its whole object set, and a comparison
    whose measurements the graph does not carry falls back to the whole set.
    """

    members = reference_members(clue)
    check = clue.check.comparison
    if check is None or target_key is None or len(members) < 2:
        return members
    target_value = _reading(measurements, target_key, check.measurement)
    if target_value is None:
        return members
    candidates: list[tuple[float, float, UUID]] = []
    for member in members:
        value = _reading(measurements, member, check.measurement)
        if value is None:
            continue
        if not _comparison_holds(target_value, check.comparator, value):
            continue
        candidates.append((abs(value - target_value), value, member))
    if not candidates:
        return members
    candidates.sort(key=lambda item: (item[0], item[1]))
    return [candidates[0][2]]


def build_highlights(
    definition: TaskDefinitionRow | None,
    graph: GraphIndex | None,
) -> dict[tuple[str, str], Highlight]:
    """Map a definition's target, bound sets, and references to scene colours."""

    if definition is None or graph is None:
        return {}
    program = graph.entities(definition.program_id)
    entities = program.entities
    if not entities:
        return {}
    measurements = graph.measurements(definition.program_id)
    target_key = (
        definition.target_binding.entity_key
        if definition.target_binding.binding_kind == "entity"
        else None
    )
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

    def bind_point(cad_graph_key: UUID, highlight: Highlight) -> None:
        """Mark a member that has no geometry on the final solid."""

        measurement = measurements.get((cad_graph_key, MEASURE_CENTROID))
        if measurement is None or measurement.value.point is None:
            return
        point = measurement.value.point
        entity_type = program.entity_types.get(cad_graph_key, "CAD graph entity")
        marker = Highlight(
            key=highlight.key,
            label=highlight.label,
            detail=f"{highlight.detail} ({entity_type})",
            color=highlight.color,
            rank=highlight.rank,
            center=(point.x, point.y, point.z),
        )
        key = ("point", str(cad_graph_key))
        existing = highlights.get(key)
        highlights[key] = (
            marker if existing is None else merge_highlight(existing, marker)
        )

    def bind_or_point(cad_graph_key: UUID | None, highlight: Highlight) -> None:
        """Bind final-solid geometry, or mark a non-geometric entity's centroid.

        A region target or reference has no face, edge, or vertex on the final
        solid. Its graph centroid is still a shape-derived point, so the
        solution overlay can name it without pretending the solid carries it.
        """

        if cad_graph_key is None:
            return
        if cad_graph_key in entities:
            bind(cad_graph_key, highlight)
        else:
            bind_point(cad_graph_key, highlight)

    presented = presented_clue_numbers(definition)
    clues_by_id = {clue.clue_id: clue for clue in definition.task_clues}
    set_clue_ids = {
        clue_id
        for reference_set in definition.reference_sets
        for clue_id in reference_set.clue_ids
    }
    for clue in sorted(definition.task_clues, key=lambda item: item.order):
        color = CLUE_COLORS[(clue.order - 1) % len(CLUE_COLORS)]
        order = presented.clue_items.get(clue.clue_id, clue.order)
        # A set clue narrows its named set; the set is drawn once below with
        # every member and the presented items that narrowed it, so it never
        # also appears under its bare order.
        if clue.clue_id not in set_clue_ids:
            set_highlight = Highlight(
                key=f"clue-{order}",
                label=str(order),
                detail=f"clue {order}: {clue.clue_type}",
                color=color,
                rank=clue.order + 1,
            )
            for cad_graph_key in clue.result.bound_entities:
                bind_or_point(cad_graph_key, set_highlight)
        binding = _clue_reference_binding(clue)
        if binding is None:
            # A property, categorical, aggregation, or provenance clue names no
            # reference; the evidence rows it records are its own subject set,
            # not a second entity to label.
            continue
        if binding.reference_set_label is not None and binding.aggregation is None:
            # A direct read of a named set names the set, which is already drawn
            # under its label; a second <order>-ref binding would only duplicate
            # the same members. An aggregated read selects one member, so it
            # keeps its <order>-ref label below.
            continue
        reference_highlight = Highlight(
            key=f"clue-{order}-ref",
            label=f"{order}{REF_SUFFIX}",
            detail=f"the reference of clue {order}: {clue.clue_type}",
            color=color,
            rank=clue.order + 1,
        )
        for cad_graph_key in drawn_reference_members(clue, target_key, measurements):
            bind_or_point(cad_graph_key, reference_highlight)

    for reference_set in definition.reference_sets:
        set_clues = [
            clues_by_id[clue_id]
            for clue_id in reference_set.clue_ids
            if clue_id in clues_by_id
        ]
        if not set_clues:
            # The declaration's members are not stored in a release definition,
            # so a set with no set clue cannot be resolved here.
            continue
        last_clue = max(set_clues, key=lambda clue: clue.order)
        if len(last_clue.result.bound_entities) != last_clue.result.after_count:
            # The graph and the definition disagree; drawing the set would
            # pretend the final solid carries members it does not.
            continue
        items = presented.set_items.get(reference_set.label, ())
        group = LabelGroup(role=reference_set.label, orders=items)
        color = CLUE_COLORS[(last_clue.order - 1) % len(CLUE_COLORS)]
        for member_number, cad_graph_key in enumerate(
            last_clue.result.bound_entities, start=1
        ):
            bind_or_point(
                cad_graph_key,
                Highlight(
                    key=f"set-{reference_set.label}-{member_number}",
                    label=group.text(),
                    detail=(
                        f"a member of reference set {reference_set.label} "
                        f"after items {', '.join(str(item) for item in items)}"
                    ),
                    color=color,
                    rank=last_clue.order + 1,
                    groups=(group,),
                ),
            )

    # A pair answer question names a set as its other end; the definition
    # records the clue that bound it.
    if definition.reference_clue_id is not None:
        reference_clue = next(
            (
                clue
                for clue in definition.task_clues
                if clue.clue_id == definition.reference_clue_id
            ),
            None,
        )
        if reference_clue is not None:
            question_reference = Highlight(
                key="question-ref",
                label=QUESTION_REF,
                detail="the reference the question names",
                color=TARGET_COLOR,
                rank=1,
            )
            for cad_graph_key in reference_clue.result.bound_entities:
                bind(cad_graph_key, question_reference)

    # The definition binds one witness the answer is read from. Every other
    # member of the last clue's bound set also satisfies every clue, so it is a
    # possible target and shares the target colour under the distinct T? label.
    target_highlight = Highlight(
        key="target",
        label="T",
        detail="an entity the answer is read from",
        color=TARGET_COLOR,
        rank=0,
    )
    bind_or_point(target_key, target_highlight)
    target_clues = [
        clue for clue in definition.task_clues if clue.clue_id not in set_clue_ids
    ]
    if target_clues:
        possible_target = Highlight(
            key="possible-target",
            label=POSSIBLE_TARGET,
            detail="a possible target",
            color=TARGET_COLOR,
            rank=1,
        )
        final_clue = max(target_clues, key=lambda item: item.order)
        for cad_graph_key in final_clue.result.bound_entities:
            if cad_graph_key == target_key:
                continue
            bind_or_point(cad_graph_key, possible_target)
    return highlights


def build_choice_labels(
    definition: TaskDefinitionRow | None,
    graph: GraphIndex | None,
) -> dict[tuple[str, str], ChoiceLabel]:
    """Map each multiple-choice option to the final-solid entity it names.

    Only an entity candidate has a place on the scene; a numeric or structured
    option has no geometry to badge and stays in the choices panel. The option
    badge is separate from the clue labels, so the letter never hides the
    answer or a clue role.
    """

    if definition is None or graph is None or not definition.choice_pool:
        return {}
    entities = graph.entities(definition.program_id).entities
    labels: dict[tuple[str, str], ChoiceLabel] = {}
    for choice in definition.choice_pool:
        if choice.candidate.candidate_kind != "entity" or choice.entity_key is None:
            continue
        entity = entities.get(choice.entity_key)
        if entity is None:
            continue
        labels[entity] = ChoiceLabel(
            label=choice.label,
            detail="a multiple-choice option",
        )
    return labels
