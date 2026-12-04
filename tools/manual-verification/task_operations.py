"""The clue-operation vocabulary and its derivation from a parsed clue.

A clue operation is the geometric operation a clue predicate applies, independent
of the clue type that states it (`glossary.md#clue-operation`): the three
centroid axes are one ``centroid``, and a comparison and an aggregation that both
read an area are both ``area``. The browser filters on this dimension, so it
reads the same closed vocabulary the generator's ``iocontracts.ClueOperation``
declares instead of the raw measurement names.

The operation is derived from the predicate alone, as the glossary defines it; a
comparison's reference binding does not contribute. A release row needs the run's
``03b`` definitions for its clues, and a gold row carries them in the record.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

from enum import StrEnum

from task_bindings import ClueCheck as DefinitionClueCheck
from task_bindings import TaskDefinitionRow
from task_oracle_schema import (
    AggregationCheck as OracleAggregationCheck,
)
from task_oracle_schema import (
    AngleRelationCheck as OracleAngleRelationCheck,
)
from task_oracle_schema import (
    ComparisonCheck as OracleComparisonCheck,
)
from task_oracle_schema import (
    NamedRelationCheck as OracleNamedRelationCheck,
)
from task_oracle_schema import (
    PropertyFeatureCheck as OraclePropertyFeatureCheck,
)
from task_oracle_schema import (
    PropertyMeasurementCheck as OraclePropertyMeasurementCheck,
)
from task_oracle_schema import (
    ProvenanceCheck as OracleProvenanceCheck,
)
from task_oracle_schema import (
    TaskOracle,
)
from task_release import UNKNOWN_CLUE_OPERATION, ClueKind


class ClueOperation(StrEnum):
    """The closed clue-operation vocabulary, from ``iocontracts.ClueOperation``."""

    CENTROID = "centroid"
    AREA = "area"
    LENGTH = "length"
    VOLUME = "volume"
    ANGLE = "angle"
    HAS_EDGE = "has_edge"
    ADJACENT_TO = "adjacent_to"
    PROVENANCE = "provenance"
    CATEGORICAL = "categorical"


MEASUREMENT_OPERATIONS: dict[str, ClueOperation] = {
    "centroid_x": ClueOperation.CENTROID,
    "centroid_y": ClueOperation.CENTROID,
    "centroid_z": ClueOperation.CENTROID,
    "area": ClueOperation.AREA,
    "length": ClueOperation.LENGTH,
    "volume": ClueOperation.VOLUME,
    "volume_change": ClueOperation.VOLUME,
    "angle": ClueOperation.ANGLE,
}

RELATION_OPERATIONS: dict[str, ClueOperation] = {
    "has_edge": ClueOperation.HAS_EDGE,
    "adjacent_to": ClueOperation.ADJACENT_TO,
}


def operation_of_measurement(name: str) -> ClueOperation | None:
    """Collapse a measurement family to its clue operation."""

    return MEASUREMENT_OPERATIONS.get(name)


def operation_of_relation_type(name: str) -> ClueOperation | None:
    """Map a graph relation to its clue operation."""

    return RELATION_OPERATIONS.get(name)


def operations_of_definition(row: TaskDefinitionRow) -> list[str]:
    """Every distinct clue operation one task definition's clues apply."""

    operations = (
        operation
        for clue in row.task_clues
        if (operation := _definition_operation(clue.check)) is not None
    )
    return [operation.value for operation in dict.fromkeys(operations)]


def _definition_operation(check: DefinitionClueCheck) -> ClueOperation | None:
    if check.categorical is not None:
        return ClueOperation.CATEGORICAL
    if check.provenance is not None:
        return ClueOperation.PROVENANCE
    measurement = _definition_measurement(check)
    if measurement is not None:
        return operation_of_measurement(measurement)
    if check.relation is not None:
        return operation_of_relation_type(check.relation.relation_type)
    if check.angle_relation is not None:
        return ClueOperation.ANGLE
    return None


def _definition_measurement(check: DefinitionClueCheck) -> str | None:
    for group in (check.property, check.comparison, check.aggregation):
        if group is not None:
            return group.measurement
    return None


def operations_of_oracle(oracle: TaskOracle) -> list[str]:
    """Every distinct clue operation one gold record's clues apply."""

    operations = (
        operation
        for clue in oracle.clues
        if (operation := _oracle_operation(clue.check)) is not None
    )
    return [operation.value for operation in dict.fromkeys(operations)]


def operation_profile_of_definition(row: TaskDefinitionRow) -> list[str]:
    """One clue operation per task clue, in clue order.

    The release row carries this sequence as ``clue_operations``. A clue whose
    check names no operation keeps the ``unknown`` marker so the sequence stays
    aligned with the clue types.
    """

    operations: list[str] = []
    for clue in row.task_clues:
        operation = _definition_operation(clue.check)
        operations.append(
            operation.value if operation is not None else UNKNOWN_CLUE_OPERATION
        )
    return operations


def clue_kinds_of_definition(row: TaskDefinitionRow) -> list[ClueKind]:
    """Every distinct clue kind one task definition's clues carry.

    A clue whose check names no operation still contributes its clue type, with
    the operation recorded as ``unknown``, so the coverage view never drops a
    clue.
    """

    clue_kinds = (
        _clue_kind(clue.clue_type, _definition_operation(clue.check))
        for clue in row.task_clues
    )
    return list(dict.fromkeys(clue_kinds))


def clue_kinds_of_oracle(oracle: TaskOracle) -> list[ClueKind]:
    """Every distinct clue kind one gold record's clues carry."""

    clue_kinds = (
        _clue_kind(clue.clue_type.value, _oracle_operation(clue.check))
        for clue in oracle.clues
    )
    return list(dict.fromkeys(clue_kinds))


def _clue_kind(clue_type: str, operation: ClueOperation | None) -> ClueKind:
    return ClueKind(
        clue_type=clue_type,
        clue_operation=(
            operation.value if operation is not None else UNKNOWN_CLUE_OPERATION
        ),
    )


def _oracle_operation(check: object) -> ClueOperation | None:
    match check:
        case OraclePropertyFeatureCheck():
            return ClueOperation.CATEGORICAL
        case OraclePropertyMeasurementCheck():
            return operation_of_measurement(check.measurement)
        case OracleComparisonCheck():
            return operation_of_measurement(check.measurement)
        case OracleAggregationCheck():
            return operation_of_measurement(check.measurement)
        case OracleAngleRelationCheck():
            return ClueOperation.ANGLE
        case OracleNamedRelationCheck():
            return operation_of_relation_type(check.relation_type.value)
        case OracleProvenanceCheck():
            return ClueOperation.PROVENANCE
    return None
