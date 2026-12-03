"""Colour a gold record's entities on the executed final solid.

A gold record stores entity descriptors, not CAD graph entity IDs. The browser
resolves those descriptors against the shape the record's program returns, so
the reviewer sees the target and clue references in colour without building a
graph. The filter vocabulary is the one in ``golden/README.md`` section 4 plus
the record extensions ``axis`` and ``clue_id``.

Only a face, edge, or vertex descriptor names an entity on the final solid. A
solid state, region, feature, CadQuery profile, or operation descriptor has no
entity to draw and is left to the clue text. A comparison clue therefore
contributes the set it leaves only when its reference is one of the three
geometric categories; otherwise the step stays in the clue text.

The first evidence reference is the unique target. Every other member of the
answer-equivalent set satisfies every clue too, so it is drawn in the target
colour under the ``T?`` label: it could also be the target, but only one entity
is the one the answer is read from.

A declared named reference set is resolved the same way: its declaration
condition and each of its set clues are applied to the final solid, and the
members left after the last set clue are drawn as ``R1,1,2``: the set label and
the presented items that narrowed it. A member that also carries an answer role
shows the bare set label (``T,R1``), because the set label implies its chain. A
later clue that reads the set by label resolves to those members. Every scene
label cites the presented prompt item, so a named set's declaration item is
never skipped. A set clue
narrows only its own set, never the target candidates. A face-adjacency
relation narrows the target candidates by shared edges, so later clue sets stay
visible; other relation types show only their reference. When a condition or
the member count is not reproducible on the final solid, the set is left
uncoloured rather than drawn with the wrong members.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import hashlib
from dataclasses import dataclass
from decimal import Decimal
from typing import Any

from task_geometry import (
    edge_center,
    edge_fingerprint,
    face_center,
    face_fingerprint,
    seam_entity_fingerprints,
    vertex_fingerprint,
)
from task_oracle_schema import (
    AngleRelationCheck,
    AnswerMeaning,
    CategoricalFeature,
    Clue,
    ClueReductionForm,
    Comparator,
    ComparisonCheck,
    EntityCategory,
    EntityDescriptor,
    MembershipPointParameter,
    NamedRelationCheck,
    PropertyFeatureCheck,
    PropertyMeasurementCheck,
    ReferenceSet,
    RelationType,
    TaskOracle,
)
from task_release import canonical_number
from task_scene import (
    CLUE_COLORS,
    POSSIBLE_TARGET,
    QUESTION_REF,
    REF_SUFFIX,
    TARGET_COLOR,
    Highlight,
    LabelGroup,
    merge_highlight,
)

Point = tuple[float, float, float]

#: The colour of a membership probe point.
PROBE_COLOR = (0.82, 0.18, 0.68)

#: The program axes a face descriptor's ``axis`` filter names.
PROGRAM_AXES: dict[str, Point] = {
    "+x": (1.0, 0.0, 0.0),
    "-x": (-1.0, 0.0, 0.0),
    "+y": (0.0, 1.0, 0.0),
    "-y": (0.0, -1.0, 0.0),
    "+z": (0.0, 0.0, 1.0),
    "-z": (0.0, 0.0, -1.0),
}

GEOMETRIC_CATEGORIES = {
    EntityCategory.FACE,
    EntityCategory.EDGE,
    EntityCategory.VERTEX,
}


@dataclass(frozen=True)
class PresentedClueNumbering:
    """The number each clue and named-set item takes in the rendered prompt."""

    clue_orders: dict[int, int]
    set_items: dict[str, tuple[int, ...]]


def presented_clue_numbering(oracle: TaskOracle) -> PresentedClueNumbering:
    """Map internal clue orders to the numbers the prompt presents.

    The prompt opens each named set's chain with its declaration, then its set
    clues, and then presents the target clues. The record's ``Clue.order``
    excludes declarations, so a scene label that used it directly would be short
    by one for every declared set.
    """

    numbers: dict[int, int] = {}
    set_items: dict[str, tuple[int, ...]] = {}
    clues_by_order = {clue.order: clue for clue in oracle.clues}
    set_clue_orders = {
        order
        for reference_set in oracle.reference_sets
        for order in reference_set.clue_orders
    }
    item = 0
    for reference_set in oracle.reference_sets:
        item += 1
        items = [item]
        for order in reference_set.clue_orders:
            if order not in clues_by_order:
                continue
            item += 1
            numbers[order] = item
            items.append(item)
        set_items[reference_set.label] = tuple(items)
    for clue in oracle.clues:
        if clue.order in set_clue_orders:
            continue
        item += 1
        numbers[clue.order] = item
    return PresentedClueNumbering(clue_orders=numbers, set_items=set_items)


@dataclass(frozen=True)
class SolidIndex:
    """The faces, edges, and vertices of one executed shape."""

    faces: tuple[Any, ...]
    edges: tuple[Any, ...]
    vertices: tuple[Any, ...]
    box_min: Point
    box_max: Point

    @classmethod
    def of(cls, shape: Any) -> SolidIndex:
        """Read one CadQuery shape's entities and bounding box.

        Seam edges and seam endpoints are not candidates, references, or part
        of a narrowing count (``task-structure.md`` section 2.1), so the index
        excludes them. The drawn geometry still comes from the shape itself;
        only the highlight set is filtered.
        """

        box = shape.BoundingBox()
        seam_edges, seam_vertices = seam_entity_fingerprints(shape)
        return cls(
            faces=tuple(shape.Faces()),
            edges=tuple(
                edge
                for edge in shape.Edges()
                if edge_fingerprint(edge) not in seam_edges
            ),
            vertices=tuple(
                vertex
                for vertex in shape.Vertices()
                if vertex_fingerprint(vertex) not in seam_vertices
            ),
            box_min=(float(box.xmin), float(box.ymin), float(box.zmin)),
            box_max=(float(box.xmax), float(box.ymax), float(box.zmax)),
        )

    def entities(self, category: EntityCategory) -> tuple[Any, ...]:
        """The entities of one category, or none when the final solid lacks it."""

        match category:
            case EntityCategory.FACE:
                return self.faces
            case EntityCategory.EDGE:
                return self.edges
            case EntityCategory.VERTEX:
                return self.vertices
            case _:
                return ()

    @property
    def tolerance(self) -> float:
        """A length tolerance for the plane-membership test."""

        extent = max(self.box_max[index] - self.box_min[index] for index in range(3))
        return max(extent, 1.0) * 1e-6


def _text(value: float) -> str:
    """The canonical four-significant-figure text a record filter carries."""

    return canonical_number(value)


def _matches_number(value: float, text: str) -> bool:
    """Whether a reading prints as the filter text, within half its last place.

    The graph stores the rounded reading, so the browser compares the canonical
    text first and falls back to the half-unit window the text stands for. That
    keeps a reading one float epsilon away from the rounding boundary matching
    the record.
    """

    if _text(value) == text:
        return True
    target = Decimal(text)
    exponent = target.as_tuple().exponent
    if not isinstance(exponent, int):
        return False
    half = Decimal(5).scaleb(exponent - 1)
    return abs(Decimal(str(value)) - target) <= half


def _center(category: EntityCategory, entity: Any) -> Point:
    """The centroid the record's ``centroid_*`` filters read."""

    match category:
        case EntityCategory.FACE:
            return face_center(entity)
        case EntityCategory.EDGE:
            return edge_center(entity)
        case _:
            point = entity.Center()
            return (float(point.x), float(point.y), float(point.z))


def _reading(category: EntityCategory, entity: Any, name: str) -> float | None:
    """One measurement a descriptor filter names, or none when unsupported."""

    match name:
        case "area" if category == EntityCategory.FACE:
            return float(entity.Area())
        case "length" if category == EntityCategory.EDGE:
            return float(entity.Length())
        case "volume" if category == EntityCategory.SOLID_STATE:
            return float(entity.Volume())
        case "centroid_x":
            return _center(category, entity)[0]
        case "centroid_y":
            return _center(category, entity)[1]
        case "centroid_z":
            return _center(category, entity)[2]
        case _:
            return None


def _face_positions(index: SolidIndex, face: Any) -> set[str]:
    """The state extreme planes a face lies in, as ``02c`` computes them."""

    box = face.BoundingBox()
    minimum = (float(box.xmin), float(box.ymin), float(box.zmin))
    maximum = (float(box.xmax), float(box.ymax), float(box.zmax))
    names = ("x", "y", "z")
    positions: set[str] = set()
    for index_axis, name in enumerate(names):
        extent = maximum[index_axis] - minimum[index_axis]
        if abs(extent) > index.tolerance:
            continue
        if abs(minimum[index_axis] - index.box_min[index_axis]) <= index.tolerance:
            positions.add(f"min_{name}")
        if abs(minimum[index_axis] - index.box_max[index_axis]) <= index.tolerance:
            positions.add(f"max_{name}")
    return positions


def _faces_axis(face: Any, axis: str) -> bool:
    """Whether a planar face's outward normal is the named program axis."""

    if face.geomType() != "PLANE":
        return False
    normal = face.normalAt()
    vector = PROGRAM_AXES.get(axis)
    if vector is None:
        return False
    length = (normal.x**2 + normal.y**2 + normal.z**2) ** 0.5
    if length == 0:
        return False
    dot = (normal.x * vector[0] + normal.y * vector[1] + normal.z * vector[2]) / length
    return dot > 1 - 1e-9


def _matches(
    index: SolidIndex,
    category: EntityCategory,
    entity: Any,
    filters: dict[str, str],
) -> bool:
    """Whether one entity satisfies every descriptor filter."""

    for name, text in filters.items():
        match name:
            case "clue_id":
                continue
            case "surface_kind":
                if category != EntityCategory.FACE or entity.geomType().lower() != text:
                    return False
            case "curve_kind":
                if category != EntityCategory.EDGE or entity.geomType().lower() != text:
                    return False
            case "position":
                if category != EntityCategory.FACE or text not in _face_positions(
                    index, entity
                ):
                    return False
            case "axis":
                if category != EntityCategory.FACE or not _faces_axis(entity, text):
                    return False
            case (
                "centroid_x"
                | "centroid_y"
                | "centroid_z"
                | "length"
                | "area"
                | "volume"
            ):
                value = _reading(category, entity, name)
                if value is None or not _matches_number(value, text):
                    return False
            case "measurement" | "comparator" | "threshold":
                # A measured reference is a region or pair predicate; the final
                # solid carries no entity to match it against.
                return False
            case _:
                return False
    return True


def _resolve(
    index: SolidIndex,
    descriptor: EntityDescriptor,
    earlier: dict[str, list[Any]],
    named_sets: dict[str, tuple[EntityCategory, list[Any]]] | None = None,
) -> tuple[EntityCategory, list[Any]]:
    """Resolve one descriptor, a named reference set, or an earlier clue set."""

    category = descriptor.category
    if category not in GEOMETRIC_CATEGORIES:
        return category, []
    label = descriptor.filters.get("reference_set_label")
    if label is not None:
        if named_sets is None:
            return category, []
        return named_sets.get(label, (category, []))
    clue_id = descriptor.filters.get("clue_id")
    if clue_id is not None:
        entities = list(earlier.get(clue_id, []))
        filters = {
            name: text
            for name, text in descriptor.filters.items()
            if name not in {"clue_id", "aggregation", "measurement", "rank"}
        }
        if filters:
            entities = [
                entity
                for entity in entities
                if _matches(index, category, entity, filters)
            ]
        aggregation = descriptor.filters.get("aggregation")
        if aggregation is None:
            return category, entities
        return category, _aggregate(
            category,
            entities,
            aggregation,
            descriptor.filters.get("measurement"),
            descriptor.filters.get("rank"),
        )
    entities = [
        entity
        for entity in index.entities(category)
        if _matches(index, category, entity, descriptor.filters)
    ]
    return category, entities


def _aggregate(
    category: EntityCategory,
    entities: list[Any],
    aggregation: str,
    measurement: str | None,
    rank_text: str | None,
) -> list[Any]:
    """Reduce a resolved set to the entity an aggregated reference names."""

    if measurement is None:
        return []
    readings: list[tuple[Any, float]] = []
    for entity in entities:
        value = _reading(category, entity, measurement)
        if value is None:
            return []
        readings.append((entity, value))
    match aggregation:
        case "max" | "min":
            if not readings:
                return []
            extreme = (
                max(value for _, value in readings)
                if aggregation == "max"
                else min(value for _, value in readings)
            )
            return [entity for entity, value in readings if value == extreme]
        case "rank":
            if rank_text is None:
                return []
            try:
                rank = int(rank_text)
            except ValueError:
                return []
            if rank < 1:
                return []
            ordered = sorted(readings, key=lambda item: item[1], reverse=True)
            return [ordered[rank - 1][0]] if rank <= len(ordered) else []
        case _:
            return []


def _fingerprint(category: EntityCategory, entity: Any) -> str:
    """The scene key of one resolved entity, as the release path computes it."""

    match category:
        case EntityCategory.FACE:
            return face_fingerprint(entity)
        case EntityCategory.EDGE:
            return edge_fingerprint(entity)
        case _:
            return vertex_fingerprint(entity)


def _holds(value: float, check: PropertyMeasurementCheck) -> bool:
    """Whether one reading satisfies a property measurement check."""

    match check.comparator:
        case Comparator.EQ:
            return check.threshold is not None and _matches_number(
                value, check.threshold
            )
        case Comparator.GT:
            return check.threshold is not None and value > float(check.threshold)
        case Comparator.GE:
            return check.threshold is not None and value >= float(check.threshold)
        case Comparator.LT:
            return check.threshold is not None and value < float(check.threshold)
        case Comparator.LE:
            return check.threshold is not None and value <= float(check.threshold)
        case Comparator.BETWEEN:
            if check.range_min is None or check.range_max is None:
                return False
            return float(check.range_min) <= value <= float(check.range_max)
    return False


FEATURE_FILTERS: dict[CategoricalFeature, str] = {
    CategoricalFeature.FACE_SURFACE_KIND: "surface_kind",
    CategoricalFeature.POSITION: "position",
}


def _check_holds(
    index: SolidIndex,
    category: EntityCategory,
    entity: Any,
    check: Any,
) -> bool:
    """Whether one entity satisfies a property check on the final solid."""

    match check:
        case PropertyMeasurementCheck() as measurement:
            value = _reading(category, entity, measurement.measurement)
            return value is not None and _holds(value, measurement)
        case PropertyFeatureCheck() as feature:
            return _matches(
                index,
                category,
                entity,
                {FEATURE_FILTERS[feature.feature]: feature.value},
            )
        case _:
            return False


def _measurement_condition(filters: dict[str, str]) -> PropertyMeasurementCheck | None:
    """The typed measured condition a reference set's declaration carries."""

    measurement = filters.get("measurement")
    comparator = filters.get("comparator")
    if measurement is None or comparator is None:
        return None
    try:
        return PropertyMeasurementCheck(
            measurement=measurement,
            comparator=Comparator(comparator),
            threshold=filters.get("threshold"),
            range_min=filters.get("range_min"),
            range_max=filters.get("range_max"),
        )
    except ValueError:
        return None


def _reference_set_members(
    index: SolidIndex,
    reference_set: ReferenceSet,
    clues: list[Clue],
) -> list[Any]:
    """Resolve a named set's declaration and set clues against the final solid.

    The record's counts are the cross-check: a declaration or set clue the final
    solid does not reproduce leaves the set empty, so the viewer never draws a
    set that disagrees with its own record.
    """

    category = reference_set.category
    if category not in GEOMETRIC_CATEGORIES:
        return []
    filters = reference_set.declaration.filters
    condition = _measurement_condition(filters)
    if condition is None:
        members = [
            entity
            for entity in index.entities(category)
            if _matches(index, category, entity, filters)
        ]
    else:
        members = [
            entity
            for entity in index.entities(category)
            if _check_holds(index, category, entity, condition)
        ]
    if len(members) != reference_set.declared_count:
        return []
    for clue in sorted(clues, key=lambda item: item.order):
        if (
            clue.subject.subject_kind != "reference_set"
            or clue.subject.label != reference_set.label
        ):
            continue
        members = [
            entity
            for entity in members
            if _check_holds(index, category, entity, clue.check)
        ]
        if len(members) != clue.narrows.after:
            return []
    return members


def _comparison_holds(
    value: float,
    comparator: Comparator,
    reference_values: list[float],
) -> bool:
    """Whether a reading compares to at least one reference reading."""

    match comparator:
        case Comparator.GT:
            return any(value > reference for reference in reference_values)
        case Comparator.GE:
            return any(value >= reference for reference in reference_values)
        case Comparator.LT:
            return any(value < reference for reference in reference_values)
        case Comparator.LE:
            return any(value <= reference for reference in reference_values)
        case Comparator.EQ:
            return any(
                _matches_number(value, _text(reference))
                for reference in reference_values
            )
        case Comparator.BETWEEN:
            return False
    return False


def _adjacent_faces(faces: list[Any], references: list[Any]) -> list[Any]:
    """The faces that share an edge with a different reference face."""

    reference_edges = {
        face_fingerprint(face): {edge_fingerprint(edge) for edge in face.Edges()}
        for face in references
    }
    adjacent: list[Any] = []
    for face in faces:
        own = face_fingerprint(face)
        edges = {edge_fingerprint(edge) for edge in face.Edges()}
        if any(
            other != own and bool(edges & other_edges)
            for other, other_edges in reference_edges.items()
        ):
            adjacent.append(face)
    return adjacent


def _relation_targets(
    index: SolidIndex,
    category: EntityCategory,
    candidates: list[Any],
    check: NamedRelationCheck,
    form: ClueReductionForm | None,
    earlier: dict[str, list[Any]],
    named_sets: dict[str, tuple[EntityCategory, list[Any]]] | None,
) -> list[Any] | None:
    """Narrow target candidates by a relation the final solid can evaluate."""

    if check.relation_type != RelationType.ADJACENT_TO:
        return None
    if category != EntityCategory.FACE:
        return None
    reference_category, references = _resolve(index, check.object, earlier, named_sets)
    if reference_category != EntityCategory.FACE or not references:
        return None
    if form in {
        ClueReductionForm.NAMED_REFERENCE_SET,
        ClueReductionForm.AGGREGATED,
    }:
        reference_keys = {face_fingerprint(face) for face in references}
        candidates = [
            face for face in candidates if face_fingerprint(face) not in reference_keys
        ]
    return _adjacent_faces(candidates, references)


def _candidate_set(
    index: SolidIndex,
    oracle: TaskOracle,
    order: int,
    earlier: dict[str, list[Any]],
    named_sets: dict[str, tuple[EntityCategory, list[Any]]] | None = None,
) -> list[Any] | None:
    """The target candidates left after a clue, or none when not reconstructible.

    A property narrows the target by a reading the final solid still carries. A
    comparison narrows it the same way when its reference resolves to a face,
    edge, or vertex on the final solid, so the reference readings are available.
    A face-adjacency relation narrows it when both sides resolve; any other
    relation, provenance, or unresolvable comparison is left uncoloured rather
    than guessing which earlier set the clue meant. A clue whose subject is a
    named reference set narrows that set, not the target.
    """

    category = EntityCategory(oracle.task.target_category)
    if category not in GEOMETRIC_CATEGORIES:
        return None
    candidates = list(index.entities(category))
    for clue in oracle.clues:
        if clue.order > order:
            break
        if clue.subject.subject_kind != "target":
            continue
        match clue.check:
            case PropertyMeasurementCheck() as check:
                kept: list[Any] = []
                for entity in candidates:
                    value = _reading(category, entity, check.measurement)
                    if value is None:
                        return None
                    if _holds(value, check):
                        kept.append(entity)
                candidates = kept
            case ComparisonCheck() as check:
                if check.comparator == Comparator.BETWEEN:
                    return None
                reference_category, references = _resolve(
                    index, check.reference, earlier, named_sets
                )
                if reference_category not in GEOMETRIC_CATEGORIES or not references:
                    return None
                reference_values: list[float] = []
                for entity in references:
                    value = _reading(reference_category, entity, check.measurement)
                    if value is None:
                        return None
                    reference_values.append(value)
                kept = []
                for entity in candidates:
                    value = _reading(category, entity, check.measurement)
                    if value is None:
                        return None
                    if _comparison_holds(value, check.comparator, reference_values):
                        kept.append(entity)
                candidates = kept
            case NamedRelationCheck() as check:
                narrowed = _relation_targets(
                    index,
                    category,
                    candidates,
                    check,
                    clue.clue_reduction_form,
                    earlier,
                    named_sets,
                )
                if narrowed is None:
                    return None
                candidates = narrowed
            case _:
                return None
    return candidates


def _clue_descriptors(clue: Clue) -> list[EntityDescriptor]:
    """The descriptors a clue names as a reference."""

    check = clue.check
    match check:
        case ComparisonCheck():
            return [check.reference]
        case NamedRelationCheck() | AngleRelationCheck():
            return [check.object]
        case _:
            return []


def _add(
    highlights: dict[tuple[str, str], Highlight],
    category: EntityCategory,
    entity: Any,
    highlight: Highlight,
) -> None:
    """Record one entity's colour under the key the scene looks it up by."""

    key = (category.value, _fingerprint(category, entity))
    existing = highlights.get(key)
    highlights[key] = (
        highlight if existing is None else merge_highlight(existing, highlight)
    )


def oracle_highlights(
    oracle: TaskOracle,
    shape: Any,
) -> dict[tuple[str, str], Highlight]:
    """Map a gold record's target, clue references, and probe to scene colours."""

    index = SolidIndex.of(shape)
    numbering = presented_clue_numbering(oracle)
    highlights: dict[tuple[str, str], Highlight] = {}
    named_sets: dict[str, tuple[EntityCategory, list[Any]]] = {
        reference_set.label: (
            reference_set.category,
            _reference_set_members(index, reference_set, oracle.clues),
        )
        for reference_set in oracle.reference_sets
    }
    earlier: dict[str, list[Any]] = {}
    for clue in oracle.clues:
        if clue.subject.subject_kind != "target":
            continue
        candidates = _candidate_set(index, oracle, clue.order, earlier, named_sets)
        earlier[f"clue-{clue.order}"] = candidates or []
    for clue in sorted(oracle.clues, key=lambda item: item.order):
        presented = numbering.clue_orders[clue.order]
        color = CLUE_COLORS[(clue.order - 1) % len(CLUE_COLORS)]
        # A property, comparison, or evaluable face-adjacency chain narrows the
        # target set, so the set each reconstructible step leaves is available
        # and the reviewer can see every step. A provenance or unresolvable
        # relation or comparison step is left to its reference rather than
        # guessing the set it meant.
        for entity in earlier.get(f"clue-{clue.order}", []):
            _add(
                highlights,
                EntityCategory(oracle.task.target_category),
                entity,
                Highlight(
                    key=f"set-{clue.order}",
                    label=str(presented),
                    detail=f"the target set after clue {presented}",
                    color=color,
                    rank=clue.order + 1,
                ),
            )
        for descriptor in _clue_descriptors(clue):
            # A clue that reads a named set names it by label, and the set is
            # already drawn under that label; a second <order>-ref binding would
            # only add noise to the same entities.
            if "reference_set_label" in descriptor.filters:
                continue
            category, entities = _resolve(index, descriptor, earlier, named_sets)
            if not entities:
                continue
            for entity in entities:
                _add(
                    highlights,
                    category,
                    entity,
                    Highlight(
                        key=f"clue-{clue.order}",
                        label=f"{presented}{REF_SUFFIX}",
                        detail=clue.statement[:120],
                        color=color,
                        rank=clue.order + 1,
                    ),
                )
    for reference_set in oracle.reference_sets:
        category, entities = named_sets[reference_set.label]
        if not entities:
            continue
        last_order = max(reference_set.clue_orders)
        items = numbering.set_items[reference_set.label]
        group = LabelGroup(role=reference_set.label, orders=items)
        ordered = sorted(entities, key=lambda entity: _fingerprint(category, entity))
        for member_number, entity in enumerate(ordered, start=1):
            _add(
                highlights,
                category,
                entity,
                Highlight(
                    key=f"set-{reference_set.label}-{member_number}",
                    label=group.text(),
                    detail=(
                        f"a member of reference set {reference_set.label} "
                        f"after items {', '.join(str(item) for item in items)}"
                    ),
                    color=CLUE_COLORS[(last_order - 1) % len(CLUE_COLORS)],
                    rank=last_order + 1,
                    groups=(group,),
                ),
            )
    # The first evidence reference is the unique entity the answer is read from.
    target_highlight = Highlight(
        key="target",
        label="T",
        detail="the entity the answer is read from",
        color=TARGET_COLOR,
        rank=0,
    )
    target_keys: set[tuple[str, str]] = set()
    descriptor = oracle.answer.evidence_refs[0].subject
    if descriptor is not None:
        category, entities = _resolve(index, descriptor, earlier, named_sets)
        for entity in entities:
            _add(highlights, category, entity, target_highlight)
            target_keys.add((category.value, _fingerprint(category, entity)))
    # Every other member of the answer-equivalent set satisfies every clue, so
    # it could also be the target. It shares the target colour but keeps the
    # distinct T? label, so the one target stays unique.
    possible_target = Highlight(
        key="possible-target",
        label=POSSIBLE_TARGET,
        detail="a possible target",
        color=TARGET_COLOR,
        rank=1,
    )
    for entry in oracle.answer.answer_equivalent_set:
        category, entities = _resolve(index, entry.subject, earlier, named_sets)
        for entity in entities:
            key = (category.value, _fingerprint(category, entity))
            if key in target_keys:
                continue
            _add(highlights, category, entity, possible_target)
    # A pair answer reads the target and the reference the question names. The
    # second evidence reference is that reference end, so it carries its own
    # answer role in addition to the clues that reference it.
    if (
        oracle.task.answer_meaning
        in {
            AnswerMeaning.DISTANCE,
            AnswerMeaning.ANGLE,
        }
        and len(oracle.answer.evidence_refs) > 1
    ):
        descriptor = oracle.answer.evidence_refs[1].subject
        if descriptor is not None:
            category, entities = _resolve(index, descriptor, earlier, named_sets)
            for entity in entities:
                _add(
                    highlights,
                    category,
                    entity,
                    Highlight(
                        key="question-ref",
                        label=QUESTION_REF,
                        detail="the reference the question names",
                        color=TARGET_COLOR,
                        rank=1,
                    ),
                )
    _add_probe(oracle, highlights)
    return highlights


def _add_probe(
    oracle: TaskOracle,
    highlights: dict[tuple[str, str], Highlight],
) -> None:
    """Draw the membership probe point, when the record carries one."""

    parameter = oracle.answer.parameter
    if not isinstance(parameter, MembershipPointParameter):
        return
    point = parameter.point
    center: Point = (float(point.x), float(point.y), float(point.z))
    text = f"{point.x},{point.y},{point.z}"
    key = hashlib.sha256(text.encode("utf-8")).hexdigest()[:16]
    location = (
        oracle.answer.point_probe.location
        if oracle.answer.point_probe is not None
        else "probe"
    )
    highlights[("point", key)] = Highlight(
        key="probe",
        label="P",
        detail=f"the probe point ({location} the final solid)",
        color=PROBE_COLOR,
        rank=0,
        center=center,
    )
