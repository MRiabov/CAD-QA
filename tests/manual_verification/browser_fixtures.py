"""Shared fixtures for the dataset browser tests."""

from __future__ import annotations

import json
import sys
import threading
import urllib.error
import urllib.request
from collections.abc import Generator
from contextlib import contextmanager
from http.server import ThreadingHTTPServer
from pathlib import Path
from typing import Any
from uuid import UUID, uuid5

import pyarrow as pa
import pyarrow.parquet as pq

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
if str(TOOLS) not in sys.path:
    sys.path.insert(0, str(TOOLS))

from dataset_browser import LedgerStore, TaskIndex, build_handler
from task_bindings import (
    AggregationCheck,
    ClueCheck,
    ClueEvidenceRef,
    ClueResult,
    ComparisonCheck,
    EvidenceGraphEntity,
    MeasurementCheck,
    ReferenceBinding,
    ReferenceSetRow,
    RelationCheck,
    TargetBinding,
    TaskClue,
    TaskDefinitionRow,
)
from task_release import (
    ReviewStore,
    TaskRow,
    load_definition_hashes,
    load_release_rows,
)
from task_review_queue import ReviewQueue

PROGRAM = """import cadquery as cq

result = cq.Workplane("XY").box(10, 20, 5)
"""

TASKS = (
    (
        "cadqatask:aaa",
        "train",
        "main",
        "edge",
        "length",
        "How long is the target edge?",
        "1000",
    ),
    (
        "cadqatask:bbb",
        "test",
        "warmup",
        "face",
        "area",
        "What is the target face area?",
        "600",
    ),
    (
        "cadqatask:ccc",
        "train",
        "main",
        "edge",
        "length",
        "How long is the other target edge?",
        "400",
    ),
)


def prompt(question: str) -> str:
    return (
        "Directions use the program frame.\n\n"
        "```python\n" + PROGRAM + "```\n\n" + question + "\n"
    )


def named_set_definition() -> tuple[TaskDefinitionRow, dict[str, UUID]]:
    """A release definition with one declared set and four clues.

    The set's declaration opens the prompt at item 1, its set clue is item 2,
    and the three target clues are items 3, 4, and 5. The definition's own clue
    orders are 1-4, so a label that used them directly would be short by one.
    """

    namespace = UUID("12345678-1234-5678-1234-567812345678")
    keys = {
        "face_a": uuid5(namespace, "face-a"),
        "face_b": uuid5(namespace, "face-b"),
        "target_edge": uuid5(namespace, "target-edge"),
        "other_edge": uuid5(namespace, "other-edge"),
        "third_edge": uuid5(namespace, "third-edge"),
        "reference_edge": uuid5(namespace, "reference-edge"),
    }

    def evidence(key: UUID) -> ClueEvidenceRef:
        return ClueEvidenceRef(kind="node", node=EvidenceGraphEntity(node_id=key))

    definition = TaskDefinitionRow(
        task_id="cadqatask:named-set",
        definition_sha256="a" * 64,
        program_id="cadqaprog:named-set",
        program_sha256="b" * 64,
        target_binding=TargetBinding(kind="entity", node_id=keys["target_edge"]),
        reference_sets=[
            ReferenceSetRow(
                label="R1",
                category="face",
                state_scope="final",
                declared_count=3,
                clue_ids=["clue-1"],
            )
        ],
        task_clues=[
            TaskClue(
                clue_id="clue-1",
                order=1,
                clue_type="property",
                check=ClueCheck(property=MeasurementCheck(measurement="angle")),
                result=ClueResult(
                    before_count=3,
                    after_count=2,
                    bound_entities=[keys["face_a"], keys["face_b"]],
                    evidence_refs=[evidence(keys["face_a"]), evidence(keys["face_b"])],
                ),
            ),
            TaskClue(
                clue_id="clue-2",
                order=2,
                clue_type="comparison",
                check=ClueCheck(
                    comparison=ComparisonCheck(
                        measurement="length",
                        comparator="gt",
                        reference=ReferenceBinding(kind="filtered"),
                    )
                ),
                result=ClueResult(
                    before_count=4,
                    after_count=3,
                    bound_entities=[
                        keys["target_edge"],
                        keys["other_edge"],
                        keys["third_edge"],
                    ],
                    evidence_refs=[evidence(keys["reference_edge"])],
                ),
            ),
            TaskClue(
                clue_id="clue-3",
                order=3,
                clue_type="relation",
                check=ClueCheck(
                    relation=RelationCheck(
                        relation_type="has_edge",
                        object=ReferenceBinding(kind="filtered"),
                    )
                ),
                result=ClueResult(
                    before_count=3,
                    after_count=2,
                    bound_entities=[keys["target_edge"], keys["third_edge"]],
                    evidence_refs=[evidence(keys["face_a"]), evidence(keys["face_b"])],
                ),
            ),
            TaskClue(
                clue_id="clue-4",
                order=4,
                clue_type="relation",
                check=ClueCheck(
                    relation=RelationCheck(
                        relation_type="has_edge",
                        object=ReferenceBinding(
                            kind="reference_set",
                            reference_set_label="R1",
                            aggregation=AggregationCheck(aggregation_kind="rank"),
                        ),
                    )
                ),
                result=ClueResult(
                    before_count=2,
                    after_count=1,
                    bound_entities=[keys["target_edge"]],
                    evidence_refs=[evidence(keys["face_a"])],
                ),
            ),
        ],
    )
    return definition, keys


def write_release(
    path: Path,
    *,
    tasks: tuple[tuple[str, str, str, str, str, str, str], ...] = TASKS,
    clue_types: list[list[str]] | None = None,
    clue_operations: list[list[str]] | None = None,
    clue_reduction_form_profile: list[list[dict[str, str | None]]] | None = None,
    answer_formats: list[str] | None = None,
    steps: list[int] | None = None,
    answers: list[dict[str, Any]] | None = None,
    geometry_required: list[bool] | None = None,
    families: list[str] | None = None,
) -> None:
    clue_types = clue_types or [[] for _ in tasks]
    clue_operations = clue_operations or [[] for _ in tasks]
    clue_reduction_form_profile = clue_reduction_form_profile or [[] for _ in tasks]
    answer_formats = answer_formats or ["number" for _ in tasks]
    steps = steps or [1, 2, 3][: len(tasks)]
    answers = answers or [{"kind": "number", "number_text": task[6]} for task in tasks]
    geometry_required = geometry_required or [True] * len(tasks)
    families = families or ["family"] * len(tasks)
    point = pa.struct([("x", pa.float64()), ("y", pa.float64()), ("z", pa.float64())])
    bbox = pa.struct([("min", point), ("max", point)])
    answer = pa.struct(
        [
            ("kind", pa.string()),
            ("label", pa.string()),
            ("number_text", pa.string()),
            ("integer", pa.int64()),
            ("boolean", pa.bool_()),
            ("point", point),
            ("bounding_box", bbox),
            ("structured", pa.string()),
        ]
    )
    tolerance = pa.struct(
        [("kind", pa.string()), ("value_text", pa.string()), ("unit", pa.string())]
    )
    clue_reduction = pa.struct(
        [("clue_type", pa.string()), ("clue_reduction_form", pa.string())]
    )
    choice = pa.struct([("label", pa.string()), ("candidate", pa.string())])
    table = pa.table(
        {
            "task_id": [task[0] for task in tasks],
            "split": [task[1] for task in tasks],
            "subset": [task[2] for task in tasks],
            "prompt": [prompt(task[5]) for task in tasks],
            "prompt_sha256": [f"{index:064x}" for index in range(1, len(tasks) + 1)],
            "program_id": ["cadqaprog:shared"] * len(tasks),
            "program_sha256": ["b" * 64] * len(tasks),
            "cadevolve_program_family_id": families,
            "task_reasoning_step_count": steps,
            "target_category": [task[3] for task in tasks],
            "clue_types": pa.array(clue_types, type=pa.list_(pa.string())),
            "clue_reduction_form_profile": pa.array(
                clue_reduction_form_profile, type=pa.list_(clue_reduction)
            ),
            "clue_operations": pa.array(clue_operations, type=pa.list_(pa.string())),
            "answer_format": answer_formats,
            "answer_meaning": [task[4] for task in tasks],
            "geometry_required": geometry_required,
            "gold_answer": pa.array(answers, type=answer),
            "tolerance": pa.array(
                [{"kind": "absolute", "value_text": "0.5", "unit": "millimetre"}]
                * len(tasks),
                type=tolerance,
            ),
            "scoring_rule": ["numeric_tolerance"] * len(tasks),
            "answer_sha256": ["c" * 64] * len(tasks),
            "choices": pa.array([[] for _ in tasks], type=pa.list_(choice)),
        }
    )
    pq.write_table(table, path)


def write_definitions(
    path: Path,
    *,
    tasks: tuple[tuple[str, str, str, str, str, str, str], ...] = TASKS,
    hashes: list[str] | None = None,
    bindings: dict[str, tuple[UUID | None, list[tuple[int, str, list[UUID]]]]]
    | None = None,
    checks: dict[str, dict[int, dict[str, Any]]] | None = None,
    references: dict[str, dict[int, list[UUID]]] | None = None,
    reference_clue_ids: dict[str, str] | None = None,
    choices: dict[str, list[tuple[str, UUID]]] | None = None,
) -> None:
    hashes = hashes or [f"{index:064x}" for index in range(4, 4 + len(tasks))]
    bindings = bindings or {}
    checks = checks or {}
    references = references or {}
    reference_clue_ids = reference_clue_ids or {}
    choices = choices or {}
    target = pa.struct(
        [
            ("kind", pa.string()),
            ("node_id", pa.uuid()),
            ("measurement_name", pa.string()),
        ]
    )
    target_binary = pa.struct(
        [
            ("kind", pa.string()),
            ("node_id", pa.binary(16)),
            ("measurement_name", pa.string()),
        ]
    )
    binding = pa.struct(
        [
            ("kind", pa.string()),
            ("reference_set_label", pa.string()),
            (
                "aggregation",
                pa.struct([("aggregation_kind", pa.string())]),
            ),
        ]
    )
    comparison = pa.struct(
        [
            ("measurement", pa.string()),
            ("comparator", pa.string()),
            ("reference", binding),
        ]
    )
    relation = pa.struct([("relation_type", pa.string()), ("object", binding)])
    angle_relation = pa.struct(
        [
            ("measurement", pa.string()),
            ("comparator", pa.string()),
            ("object", binding),
        ]
    )
    property_check = pa.struct(
        [("measurement", pa.string()), ("comparator", pa.string())]
    )
    categorical_check = pa.struct([("feature", pa.string()), ("value", pa.string())])
    aggregation_check = pa.struct(
        [("measurement", pa.string()), ("aggregation_kind", pa.string())]
    )
    provenance_check = pa.struct(
        [("operation", pa.string()), ("source_line", pa.int64())]
    )
    check = pa.struct(
        [
            ("comparison", comparison),
            ("relation", relation),
            ("angle_relation", angle_relation),
            ("property", property_check),
            ("categorical", categorical_check),
            ("aggregation", aggregation_check),
            ("provenance", provenance_check),
        ]
    )
    evidence_node = pa.struct([("node_id", pa.uuid())])
    evidence_node_binary = pa.struct([("node_id", pa.binary(16))])
    evidence_ref = pa.struct([("kind", pa.string()), ("node", evidence_node)])
    evidence_ref_binary = pa.struct(
        [("kind", pa.string()), ("node", evidence_node_binary)]
    )
    clue_result = pa.struct(
        [
            ("before_count", pa.int64()),
            ("after_count", pa.int64()),
            ("bound_entities", pa.list_(pa.uuid())),
            ("evidence_refs", pa.list_(evidence_ref)),
        ]
    )
    clue_binary_result = pa.struct(
        [
            ("before_count", pa.int64()),
            ("after_count", pa.int64()),
            ("bound_entities", pa.list_(pa.binary(16))),
            ("evidence_refs", pa.list_(evidence_ref_binary)),
        ]
    )
    clue = pa.struct(
        [
            ("clue_id", pa.string()),
            ("order", pa.int64()),
            ("clue_type", pa.string()),
            ("check", check),
            ("result", clue_result),
        ]
    )
    clue_binary = pa.struct(
        [
            ("clue_id", pa.string()),
            ("order", pa.int64()),
            ("clue_type", pa.string()),
            ("check", check),
            ("result", clue_binary_result),
        ]
    )
    choice_candidate = pa.struct([("kind", pa.string())])
    choice_pool = pa.struct(
        [
            ("label", pa.string()),
            ("candidate", choice_candidate),
            ("node_id", pa.uuid()),
        ]
    )
    choice_pool_binary = pa.struct(
        [
            ("label", pa.string()),
            ("candidate", choice_candidate),
            ("node_id", pa.binary(16)),
        ]
    )
    target_values: list[dict[str, Any]] = []
    clue_values: list[list[dict[str, Any]]] = []
    choice_values: list[list[dict[str, Any]]] = []
    for task in tasks:
        target_node, clues = bindings.get(task[0], (None, []))
        target_values.append(
            {
                "kind": "entity" if target_node is not None else "measurement",
                "node_id": target_node.bytes if target_node is not None else None,
                "measurement_name": None,
            }
        )
        task_checks = checks.get(task[0], {})
        task_references = references.get(task[0], {})
        clue_values.append(
            [
                {
                    "clue_id": f"{task[0]}:clue-{order}",
                    "order": order,
                    "clue_type": clue_type,
                    "check": {
                        "comparison": None,
                        "relation": None,
                        "angle_relation": None,
                        "property": None,
                        "categorical": None,
                        "aggregation": None,
                        "provenance": None,
                        **task_checks.get(order, {}),
                    },
                    "result": {
                        "before_count": 0,
                        "after_count": 0,
                        "bound_entities": [key.bytes for key in keys],
                        "evidence_refs": [
                            {"kind": "node", "node": {"node_id": key.bytes}}
                            for key in task_references.get(order, [])
                        ],
                    },
                }
                for order, clue_type, keys in clues
            ]
        )
        choice_values.append(
            [
                {
                    "label": label,
                    "candidate": {"kind": "entity"},
                    "node_id": entity_key.bytes,
                }
                for label, entity_key in choices.get(task[0], [])
            ]
        )
    table = pa.table(
        {
            "task_id": [task[0] for task in tasks],
            "definition_sha256": hashes,
            "program_id": ["cadqaprog:shared"] * len(tasks),
            "program_sha256": ["b" * 64] * len(tasks),
            "target_binding": pa.array(target_values, type=target_binary).cast(target),
            "task_clues": pa.array(clue_values, type=pa.list_(clue_binary)).cast(
                pa.list_(clue)
            ),
            "reference_clue_id": [reference_clue_ids.get(task[0]) for task in tasks],
            "choice_pool": pa.array(
                choice_values, type=pa.list_(choice_pool_binary)
            ).cast(pa.list_(choice_pool)),
        }
    )
    pq.write_table(table, path)


def write_support_table(
    path: Path,
    rows: list[tuple[str, str, int, bool]],
) -> None:
    table = pa.table(
        {
            "dimension": [row[0] for row in rows],
            "dimension_value": [row[1] for row in rows],
            "task_reasoning_step_count": pa.array(
                [row[2] for row in rows], type=pa.int16()
            ),
            "supported": [row[3] for row in rows],
            "implementation_scope": ["P0"] * len(rows),
            "reason_code": [
                None if row[3] else "no_valid_construction" for row in rows
            ],
            "witness_program_sha256": ["b" * 64 if row[3] else None for row in rows],
        }
    )
    pq.write_table(table, path)


GRAPH_NAMESPACE = UUID("09097f5d-9da1-540a-8bf7-20aed4f8a370")


def cad_graph_key(program_id: str, category: str, fingerprint: str) -> UUID:
    """The deterministic entity key the graph fixture writes."""

    return uuid5(GRAPH_NAMESPACE, f"{program_id}\0{category}\0{fingerprint}")


def write_cad_graph_entities(
    path: Path,
    *,
    program_id: str = "cadqaprog:shared",
    state_id: str = "state-1",
    entities: list[tuple[str, str]],
    regions: list[UUID] | None = None,
) -> None:
    point = pa.struct([("x", pa.float64()), ("y", pa.float64()), ("z", pa.float64())])
    bbox = pa.struct([("min", point), ("max", point)])
    face = pa.struct(
        [("fingerprint_sha256", pa.string()), ("area", pa.float64()), ("bbox", bbox)]
    )
    edge = pa.struct([("fingerprint_sha256", pa.string()), ("length", pa.float64())])
    vertex = pa.struct([("fingerprint_sha256", pa.string())])
    solid_state = pa.struct(
        [
            ("sequence_index", pa.int64()),
            ("is_final", pa.bool_()),
            ("is_solid", pa.bool_()),
            ("shape_hash", pa.string()),
        ]
    )
    attributes = pa.struct(
        [
            ("face", face),
            ("edge", edge),
            ("vertex", vertex),
            ("solid_state", solid_state),
        ]
    )
    cad_graph_keys: list[UUID] = []
    entity_categories: list[str] = []
    state_ids: list[str | None] = []
    attribute_values: list[dict[str, Any]] = []
    state_entity = cad_graph_key(program_id, "solid_state", "")
    cad_graph_keys.append(state_entity)
    entity_categories.append("solid_state")
    state_ids.append(state_id)
    attribute_values.append(
        {
            "face": None,
            "edge": None,
            "vertex": None,
            "solid_state": {
                "sequence_index": 0,
                "is_final": True,
                "is_solid": True,
                "shape_hash": None,
            },
        }
    )
    for category, fingerprint in entities:
        graph_key = cad_graph_key(program_id, category, fingerprint)
        cad_graph_keys.append(graph_key)
        entity_categories.append(category)
        state_ids.append(state_id)
        group: dict[str, Any] = {
            "face": None,
            "edge": None,
            "vertex": None,
            "solid_state": None,
        }
        if category == "face":
            group["face"] = {
                "fingerprint_sha256": fingerprint,
                "area": 0.0,
                "bbox": None,
            }
        elif category == "edge":
            group["edge"] = {"fingerprint_sha256": fingerprint, "length": 0.0}
        else:
            group["vertex"] = {"fingerprint_sha256": fingerprint}
        attribute_values.append(group)
    for region_key in regions or []:
        cad_graph_keys.append(region_key)
        entity_categories.append("region")
        state_ids.append(None)
        attribute_values.append(
            {
                "face": None,
                "edge": None,
                "vertex": None,
                "solid_state": None,
            }
        )
    table = pa.table(
        {
            "program_id": [program_id] * len(cad_graph_keys),
            "node_id": pa.array(cad_graph_keys, type=pa.uuid()),
            "node_type": entity_categories,
            "state_id": state_ids,
            "attributes": pa.array(attribute_values, type=attributes),
        }
    )
    pq.write_table(table, path)


def write_cad_graph_measurements(
    path: Path,
    *,
    program_id: str = "cadqaprog:shared",
    measurements: list[tuple[UUID, str, dict[str, Any]]],
) -> None:
    """Write the CAD graph entity measurements the scene reads for references."""

    point = pa.struct([("x", pa.float64()), ("y", pa.float64()), ("z", pa.float64())])
    value = pa.struct(
        [
            ("kind", pa.string()),
            ("scalar", pa.float64()),
            ("integer", pa.int64()),
            ("boolean", pa.bool_()),
            ("point", point),
        ]
    )
    values = [
        {
            "kind": "scalar",
            "scalar": None,
            "integer": None,
            "boolean": None,
            "point": None,
            **measurement,
        }
        for _, _, measurement in measurements
    ]
    table = pa.table(
        {
            "program_id": [program_id] * len(measurements),
            "subject_node_id": pa.array(
                [entity_key for entity_key, _, _ in measurements], type=pa.uuid()
            ),
            "measurement_type": [
                measurement_kind for _, measurement_kind, _ in measurements
            ],
            "value": pa.array(values, type=value),
        }
    )
    pq.write_table(table, path)


def write_absence_ledger(
    path: Path,
    rows: list[dict[str, Any]],
) -> None:
    """Write a schema-shaped absence ledger for the read-only view tests."""

    table = pa.table(
        {
            "ledger_id": pa.array([row["ledger_id"] for row in rows], type=pa.uuid()),
            "run_id": [row["run_id"] for row in rows],
            "release_id": [row["release_id"] for row in rows],
            "pipeline_stage": [row["pipeline_stage"] for row in rows],
            "subject_kind": [row["subject_kind"] for row in rows],
            "subject_identity": [row["subject_identity"] for row in rows],
            "deficit_class": [row.get("deficit_class") for row in rows],
            "reason_code": [row.get("reason_code") for row in rows],
            "disposition": [row.get("disposition") for row in rows],
            "evidence": [row["evidence"] for row in rows],
            "evidence_sha256": [row.get("evidence_sha256") for row in rows],
        }
    )
    pq.write_table(table, path)


def write_residual_ledger(
    path: Path,
    rows: list[dict[str, Any]],
) -> None:
    """Write a schema-shaped geometry residual ledger for the view tests."""

    table = pa.table(
        {
            "ledger_id": pa.array([row["ledger_id"] for row in rows], type=pa.uuid()),
            "run_id": [row["run_id"] for row in rows],
            "release_id": [row["release_id"] for row in rows],
            "draw_index": [row["draw_index"] for row in rows],
            "program_id": [row["program_id"] for row in rows],
            "program_sha256": [row["program_sha256"] for row in rows],
            "status": [row["status"] for row in rows],
            "mismatch_count": [row["mismatch_count"] for row in rows],
            "mismatch_kinds": pa.array(
                [row["mismatch_kinds"] for row in rows], type=pa.list_(pa.string())
            ),
            "evidence": [row.get("evidence") for row in rows],
            "sample_seed": [row["sample_seed"] for row in rows],
            "pool_sha256": [row["pool_sha256"] for row in rows],
            "pool_size": [row["pool_size"] for row in rows],
            "sample_size": [row["sample_size"] for row in rows],
            "sample_kind": [row["sample_kind"] for row in rows],
            "bound_p": [row["bound_p"] for row in rows],
            "draw_sha256": [row["draw_sha256"] for row in rows],
            "differential_version": [row["differential_version"] for row in rows],
            "tolerance_policy_sha256": [row["tolerance_policy_sha256"] for row in rows],
        }
    )
    pq.write_table(table, path)


def get_json(url: str) -> dict[str, Any]:
    with urllib.request.urlopen(url, timeout=10) as response:
        return json.loads(response.read())


def post_json(url: str, payload: dict[str, Any]) -> tuple[int, dict[str, Any]]:
    request = urllib.request.Request(
        url,
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return response.status, json.loads(response.read())
    except urllib.error.HTTPError as error:
        return error.code, json.loads(error.read())


# The review-queue fixtures live here because the queue, coverage, and API
# tests share them.

QUEUE_TASKS = (
    ("cadqatask:a", "train", "main", "edge", "length", "q1", "1"),
    ("cadqatask:b", "train", "main", "edge", "length", "q2", "2"),
    ("cadqatask:c", "train", "main", "face", "area", "q3", "3"),
    ("cadqatask:d", "test", "main", "edge", "length", "q4", "4"),
    ("cadqatask:e", "test", "main", "edge", "length", "q5", "5"),
)
QUEUE_CLUES = [
    ["property"],
    ["property"],
    ["relation"],
    ["property"],
    ["property"],
]
QUEUE_STEPS = [1, 1, 2, 7, 7]
SUPPORT_ROWS = [
    ("clue_type", "property", 1, True),
    ("clue_type", "property", 7, True),
    ("clue_type", "relation", 2, False),
    ("answer_meaning", "length", 1, True),
    ("answer_meaning", "length", 7, True),
    ("answer_meaning", "area", 2, True),
    ("answer_format", "number", 1, True),
    ("answer_format", "number", 2, True),
    ("answer_format", "number", 7, True),
]


def build_queue(
    tmp_path: Path,
) -> tuple[ReviewQueue, ReviewStore, list[TaskRow]]:
    table = tmp_path / "release.parquet"
    write_release(
        table,
        tasks=QUEUE_TASKS,
        clue_types=QUEUE_CLUES,
        steps=QUEUE_STEPS,
    )
    definitions = tmp_path / "definitions.parquet"
    write_definitions(definitions, tasks=QUEUE_TASKS)
    support_path = tmp_path / "support.parquet"
    write_support_table(support_path, SUPPORT_ROWS)
    store = ReviewStore(
        tmp_path / "review-ledger.parquet",
        load_definition_hashes(definitions),
        "reviewer",
    )
    queue = ReviewQueue(
        load_release_rows(table),
        store,
        "seed",
    )
    return queue, store, load_release_rows(table)


@contextmanager
def serve(
    index: TaskIndex,
    *,
    review_store: ReviewStore | None = None,
    ledger_store: LedgerStore | None = None,
) -> Generator[str]:
    dist = Path(index.cache_dir).parent / "dist"
    server = ThreadingHTTPServer(
        ("127.0.0.1", 0),
        build_handler(index, dist, review_store, ledger_store),
    )
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}"
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)
