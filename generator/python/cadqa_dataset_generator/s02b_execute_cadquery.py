# ruff: noqa: S102
"""02b execute CadQuery — runtime captures or a failure tombstone.

The walking skeleton executes the flat program statement by statement in the
worker process and captures solid states, entity fingerprints, incidence,
effects, and the point probes of the bindable states. The 30-second child-process
isolation and the dense pair distances are the 02b depth work (P0-W3); see
``docs/dataset/implementation/pipeline/02b-execute-cadquery.md``.
"""

from __future__ import annotations

import ast
import importlib.metadata
import json
import platform
import shutil
import uuid
from pathlib import Path
from typing import Any

import pyarrow.parquet as pq

from cadqa_dataset_generator.canonicalization import (
    CANONICALIZATION_VERSION,
    canonical_json,
    entity_key,
    fingerprint_sha256,
    point,
    round_double,
    sha256_canonical,
    shape_hash,
    topology_id,
)
from cadqa_dataset_generator.contracts import (
    S02bExecuteCadqueryRequest,
    S02bExecuteCadqueryResult,
)
from cadqa_dataset_generator.parquet_writer import (
    replace_directory,
    sync_directory,
    table_from_rows,
    write_parquet_atomic,
)
from cadqa_dataset_generator.s02a_extract_cadquery_ast.extract import (
    AST_SCHEMA_VERSION,
)
from cadqa_dataset_generator.s02b_child_process import run_in_child
from cadqa_dataset_generator.s02b_pair_distances import capture_pair_distances
from cadqa_dataset_generator.s02b_point_probes import (
    bindable_state_ids,
    capture_point_probes,
)
from cadqa_dataset_generator.s02b_profile_areas import capture_profile_area
from cadqa_dataset_generator.s02b_regions import capture_region, region_sign
from cadqa_dataset_generator.schemas import (
    FAILURE_RECORD,
    RUNTIME_TABLES,
)

PIPELINE_STAGE = "02b_execute_cadquery"
RUNTIME_SCHEMA_VERSION = "cadqa-runtime-v3"
EXTRACTOR_VERSION = "5"
FAILURE_NAMESPACE = uuid.uuid5(
    uuid.NAMESPACE_URL, "https://github.com/MRiabov/CAD-QA/failure-record"
)
REASON_DISPOSITION = {
    "timeout": "corpus_defect",
    "memory": "corpus_defect",
    "cadquery_exception": "corpus_defect",
    "recorder": "extractor_gap",
    "result_kind": "corpus_defect",
    "non_solid_result": "corpus_defect",
    "missing_state": "extractor_gap",
    "missing_shape": "corpus_defect",
    "unmapped_entity": "extractor_gap",
    "fingerprint_collision": "extractor_gap",
    "no_state": "corpus_defect",
    "geometry_capture": "corpus_defect",
    "internal": "extractor_gap",
}
FACE_SURFACE_KIND = {
    "PLANE": "plane",
    "CYLINDER": "cylinder",
    "CONE": "cone",
    "SPHERE": "sphere",
    "TORUS": "torus",
    "BSPLINE": "bspline",
}
EDGE_CURVE_KIND = {
    "LINE": "line",
    "CIRCLE": "circle",
    "ELLIPSE": "ellipse",
    "HYPERBOLA": "hyperbola",
    "PARABOLA": "parabola",
    "BSPLINE": "bspline",
}
CATEGORY_RANK = {"vertex": 0, "edge": 1, "face": 2}


class RuntimeFailure(Exception):
    """A terminal 02b rejection."""

    def __init__(
        self,
        error_kind: str,
        message: str,
        operation_id: str | None = None,
        line: int | None = None,
    ) -> None:
        super().__init__(message)
        self.error_kind = error_kind
        self.message = message
        self.operation_id = operation_id
        self.line = line


def _bbox(shape: Any) -> dict[str, Any]:
    box = shape.BoundingBox()
    return {
        "min": point(box.xmin, box.ymin, box.zmin),
        "max": point(box.xmax, box.ymax, box.zmax),
    }


def _vector(value: Any) -> dict[str, float]:
    return point(value.x, value.y, value.z)


def _edge_fingerprint_fields(edge: Any) -> dict[str, Any]:
    """Return the canonical edge fingerprint fields.

    The two endpoints are an unordered pair: a face traverses an edge in the
    opposite direction from the shape, so the pair is sorted before hashing.
    Otherwise one topological edge would get two IDs and the face topology
    would not resolve against the entity table.
    """

    endpoints = sorted(
        (_vector(edge.startPoint()), _vector(edge.endPoint())),
        key=lambda endpoint: (endpoint["x"], endpoint["y"], endpoint["z"]),
    )
    return {
        "start": endpoints[0],
        "end": endpoints[1],
        "length": round_double(edge.Length()),
        "centroid": _vector(edge.Center()),
    }


def _face_fingerprint_fields(face: Any) -> dict[str, Any]:
    """Return the canonical face fingerprint fields."""

    return {
        "centroid": _vector(face.Center()),
        "area": round_double(face.Area()),
        "normal": _vector(face.normalAt()) if face.geomType() == "PLANE" else None,
        "bbox": _bbox(face),
    }


def _cad_entity_identity(
    entity_category: str, value: Any
) -> tuple[dict[str, Any], str]:
    """Return the canonical fingerprint fields and hash for one kernel entity."""

    if entity_category == "face":
        fields = _face_fingerprint_fields(value)
    elif entity_category == "edge":
        fields = _edge_fingerprint_fields(value)
    elif entity_category == "vertex":
        fields = {"point": _vector(value.Center())}
    else:
        raise RuntimeFailure(
            "unmapped_entity", f"unknown entity category {entity_category!r}"
        )
    return fields, fingerprint_sha256(entity_category, fields)


def _version(package: str) -> str:
    try:
        return importlib.metadata.version(package)
    except importlib.metadata.PackageNotFoundError:
        return "unknown"


def _ocp_version() -> str:
    try:
        import OCP

        return str(getattr(OCP, "__version__", "unknown"))
    except ImportError:
        return "unknown"


def _is_shape_like(value: Any) -> bool:
    return hasattr(value, "Volume") and hasattr(value, "Faces")


def _is_solid_state(shape: Any) -> bool:
    """Return whether a state-producing value is a solid state.

    A solid state contains at least one solid; a shell, face, edge, wire, or
    vertex does not, even though each is a `cadquery.Shape`
    (`geometry-classification.md`). Volume is not the test: a degenerate solid
    can close with zero volume and is still a solid state.
    """

    if not _is_shape_like(shape):
        return False
    return len(shape.Solids()) >= 1


def _shape_of(value: Any) -> Any:
    if hasattr(value, "val"):
        return value.val()
    return value


def capture_entities(
    state_id: str, shape: Any
) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    """Build the state entity table and its lookup maps."""

    rows: list[dict[str, Any]] = []
    objects: dict[str, Any] = {}
    seen: set[tuple[str, str]] = set()
    for face in shape.Faces():
        value_kind = FACE_SURFACE_KIND.get(face.geomType(), "other")
        fields = _face_fingerprint_fields(face)
        fhash = fingerprint_sha256("face", fields)
        if ("face", fhash) in seen:
            raise RuntimeFailure(
                "fingerprint_collision", "two faces share a fingerprint"
            )
        seen.add(("face", fhash))
        face_entity_key = entity_key(state_id, "face", fhash)
        objects[face_entity_key] = face
        rows.append(
            {
                "entity_id": face_entity_key,
                "entity_category": "face",
                "fingerprint": fields,
                "fingerprint_sha256": fhash,
                "face_surface_kind": value_kind,
                "edge_curve_kind": None,
                "is_closed": None,
            }
        )
    for edge in shape.Edges():
        fields = _edge_fingerprint_fields(edge)
        fhash = fingerprint_sha256("edge", fields)
        if ("edge", fhash) in seen:
            raise RuntimeFailure(
                "fingerprint_collision", "two edges share a fingerprint"
            )
        seen.add(("edge", fhash))
        edge_entity_key = entity_key(state_id, "edge", fhash)
        objects[edge_entity_key] = edge
        rows.append(
            {
                "entity_id": edge_entity_key,
                "entity_category": "edge",
                "fingerprint": fields,
                "fingerprint_sha256": fhash,
                "face_surface_kind": None,
                "edge_curve_kind": EDGE_CURVE_KIND.get(edge.geomType(), "other"),
                "is_closed": bool(getattr(edge, "IsClosed", lambda: False)()),
            }
        )
    for vertex in shape.Vertices():
        fields = {"point": _vector(vertex.Center())}
        fhash = fingerprint_sha256("vertex", fields)
        if ("vertex", fhash) in seen:
            raise RuntimeFailure(
                "fingerprint_collision", "two vertices share a fingerprint"
            )
        seen.add(("vertex", fhash))
        vertex_entity_key = entity_key(state_id, "vertex", fhash)
        objects[vertex_entity_key] = vertex
        rows.append(
            {
                "entity_id": vertex_entity_key,
                "entity_category": "vertex",
                "fingerprint": fields,
                "fingerprint_sha256": fhash,
                "face_surface_kind": None,
                "edge_curve_kind": None,
                "is_closed": None,
            }
        )
    rows.sort(
        key=lambda row: (
            CATEGORY_RANK[row["entity_category"]],
            row["fingerprint_sha256"],
            row["entity_id"],
        )
    )
    lookup = {
        "by_category_hash": {
            (row["entity_category"], row["fingerprint_sha256"]): row["entity_id"]
            for row in rows
        },
        "by_category_point": {},
        "by_entity_id": objects,
    }
    for row in rows:
        category = row["entity_category"]
        fingerprint = row["fingerprint"]
        if category == "vertex":
            key = (
                fingerprint["point"]["x"],
                fingerprint["point"]["y"],
                fingerprint["point"]["z"],
            )
        elif category == "edge":
            key = (
                fingerprint["start"]["x"],
                fingerprint["start"]["y"],
                fingerprint["start"]["z"],
                fingerprint["end"]["x"],
                fingerprint["end"]["y"],
                fingerprint["end"]["z"],
            )
        else:
            continue
        lookup["by_category_point"][(category, key)] = row["entity_id"]
    return rows, lookup


def capture_topology(
    program_id: str,
    program_sha256: str,
    state_id: str,
    shape: Any,
    lookup: dict[str, Any],
) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    seen: set[tuple[str, str, str]] = set()

    def emit(relation: str, from_id: str, to_id: str) -> None:
        key = (relation, from_id, to_id)
        if key in seen:
            return
        seen.add(key)
        rows.append(
            {
                "program_id": program_id,
                "program_sha256": program_sha256,
                "topology_id": topology_id(state_id, relation, from_id, to_id),
                "state_id": state_id,
                "relation_kind": relation,
                "from_entity_id": from_id,
                "to_entity_id": to_id,
            }
        )

    edge_to_faces: dict[str, list[str]] = {}
    for face in shape.Faces():
        face_hash = fingerprint_sha256("face", _face_fingerprint_fields(face))
        face_id = lookup["by_category_hash"][("face", face_hash)]
        for edge in face.Edges():
            edge_hash = fingerprint_sha256("edge", _edge_fingerprint_fields(edge))
            edge_id = lookup["by_category_hash"].get(("edge", edge_hash))
            if edge_id is None:
                raise RuntimeFailure(
                    "unmapped_entity", "a face edge is missing from the entity table"
                )
            emit("face_has_edge", face_id, edge_id)
            edge_to_faces.setdefault(edge_id, []).append(face_id)
    for edge in shape.Edges():
        edge_id = lookup["by_category_hash"][
            ("edge", fingerprint_sha256("edge", _edge_fingerprint_fields(edge)))
        ]
        for vertex in edge.Vertices():
            vertex_hash = fingerprint_sha256(
                "vertex", {"point": _vector(vertex.Center())}
            )
            vertex_id = lookup["by_category_hash"].get(("vertex", vertex_hash))
            if vertex_id is None:
                raise RuntimeFailure(
                    "unmapped_entity",
                    "an edge endpoint is missing from the entity table",
                )
            emit("edge_has_vertex", edge_id, vertex_id)
    for faces in edge_to_faces.values():
        unique = sorted(set(faces))
        for index, first in enumerate(unique):
            for second in unique[index + 1 :]:
                emit("face_adjacent_to_face", first, second)
    rows.sort(
        key=lambda row: (
            row["relation_kind"],
            row["from_entity_id"],
            row["to_entity_id"],
        )
    )
    return rows


def capture_selector_result(
    program_id: str,
    program_sha256: str,
    cadquery_selector: dict[str, Any],
    state_id: str,
    selected_values: list[Any],
    lookup: dict[str, Any],
) -> dict[str, Any]:
    """Map one evaluated CadQuery selector's membership to stable entity IDs."""

    category = cadquery_selector["selected_entity_category"]
    if category not in CATEGORY_RANK:
        raise RuntimeFailure(
            "unmapped_entity", f"a selector selected unsupported {category!r}"
        )
    selected_ids: list[str] = []
    for value in selected_values:
        _, value_hash = _cad_entity_identity(category, value)
        selected_id = lookup["by_category_hash"].get((category, value_hash))
        if selected_id is None:
            raise RuntimeFailure(
                "unmapped_entity",
                "a selected value is missing from the state entity table",
            )
        selected_ids.append(selected_id)
    ordered = sorted(
        set(selected_ids),
        key=lambda selected_id: (CATEGORY_RANK[category], selected_id),
    )
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "selector_result_id": f"sres:{cadquery_selector['operation_id']}:0",
        "selector_id": cadquery_selector["selector_id"],
        "selected_entity_category": category,
        "state_id": state_id,
        "selected_entity_ids": ordered,
        "count": len(ordered),
        "source_span": cadquery_selector["source_span"],
    }


def _state_shape_snapshot(
    program_id: str,
    program_sha256: str,
    state_id: str,
    operation_id: str,
    span: dict[str, int],
    shape: Any,
) -> tuple[dict[str, Any], list[dict[str, Any]], list[dict[str, Any]], dict[str, Any]]:
    entities, lookup = capture_entities(state_id, shape)
    topology = capture_topology(program_id, program_sha256, state_id, shape, lookup)
    bbox = _bbox(shape)
    material = [
        {
            "category": row["entity_category"],
            "fingerprint_sha256": row["fingerprint_sha256"],
        }
        for row in entities
    ]
    state_row = {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "state_id": state_id,
        "operation_id": operation_id,
        "shape_hash": shape_hash(
            shape.Volume(),
            bbox["min"],
            bbox["max"],
            len(shape.Faces()),
            len(shape.Edges()),
            len(shape.Vertices()),
            material,
        ),
        "is_solid": _is_solid_state(shape),
        "is_valid": bool(shape.isValid()),
        "volume": round_double(shape.Volume()),
        "bbox_min": bbox["min"],
        "bbox_max": bbox["max"],
        "centroid": _vector(shape.Center()),
        "face_count": len(shape.Faces()),
        "edge_count": len(shape.Edges()),
        "vertex_count": len(shape.Vertices()),
        "entity_table_ref": f"entity:{state_id}",
        "source_span": span,
    }
    entity_rows = [
        {
            "program_id": program_id,
            "program_sha256": program_sha256,
            "state_id": state_id,
            **{key: value for key, value in row.items()},
        }
        for row in entities
    ]
    return state_row, entity_rows, topology, lookup


def failure_record(
    program_id: str, program_sha256: str, failure: RuntimeFailure
) -> dict[str, Any]:
    key = {
        "input_sha256": program_sha256,
        "pipeline_stage": PIPELINE_STAGE,
        "program_id": program_id,
        "reason_code": failure.error_kind,
        "task_id": None,
    }
    return {
        "failure_id": uuid.uuid5(FAILURE_NAMESPACE, canonical_json(key)),
        "pipeline_stage": PIPELINE_STAGE,
        "program_id": program_id,
        "task_id": None,
        "input_sha256": program_sha256,
        "reason_code": failure.error_kind,
        "disposition": REASON_DISPOSITION[failure.error_kind],
        "detail": failure.message[:500],
        "program_line": failure.line,
        "program_span": None,
        "occurrence_count": 1,
    }


def _runtime_program_row(
    *,
    program_id: str,
    program_sha256: str,
    normalization_version: str,
    ast_hash: str,
    request: S02bExecuteCadqueryRequest,
    status: str,
    runtime_hash: str | None,
    cache_key: str,
) -> dict[str, Any]:
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "normalization_version": normalization_version,
        "extractor_version": EXTRACTOR_VERSION,
        "runtime_schema_version": RUNTIME_SCHEMA_VERSION,
        "canonicalization_version": CANONICALIZATION_VERSION,
        "ast_extraction_result_sha256": ast_hash,
        "runtime_status": status,
        "runtime_extraction_result_sha256": runtime_hash,
        "python_version": platform.python_version(),
        "cadquery_version": _version("cadquery"),
        "ocp_version": _ocp_version(),
        "timeout_seconds": request.timeout_seconds,
        "memory_bytes": request.memory_limit_bytes,
        "environment_id": f"{platform.system().lower()}/{platform.machine()}",
        "cache_key": cache_key,
    }


def _decode_point(value: dict[str, str] | None) -> dict[str, float] | None:
    """Decode a point whose coordinates are canonical decimal strings.

    `ast_json` is canonical JSON, which stores every double as its canonical
    decimal string (`canonicalization.md`). The runtime tables keep doubles.
    """

    if value is None:
        return None
    return {axis: float(coordinate) for axis, coordinate in value.items()}


def _cache_key(request: S02bExecuteCadqueryRequest) -> str:
    """Return the caller's unit identity, which is the cache key.

    The orchestrator composes it from the program, its AST result, the versions
    and limits in the manifest, and the scope record, so one value serves as the
    cache key, the part identity, and the program's recorded `cache_key`.
    """
    if not request.artifact_identity_sha256:
        raise RuntimeFailure("internal", "02b request carries no artifact identity")
    return request.artifact_identity_sha256


def execute(
    program: dict[str, Any],
    ast_directory: Path,
    request: S02bExecuteCadqueryRequest,
) -> dict[str, list[dict[str, Any]]]:
    program_id = program["program_id"]
    program_sha256 = program["program_sha256"]
    normalization_version = program["normalization_version"]
    code = program["canonical_text"]

    program_table = pq.read_table(ast_directory / "ast_program.parquet").to_pylist()
    ast_row = next(row for row in program_table if row["program_id"] == program_id)
    if ast_row["ast_status"] != "success":
        raise RuntimeFailure(
            "internal", "02a rejected the program but wrote no failure"
        )
    ast_hash = ast_row["ast_extraction_result_sha256"]
    if ast_row["ast_schema_version"] != AST_SCHEMA_VERSION:
        raise RuntimeFailure(
            "internal",
            f"unknown AST schema version {ast_row['ast_schema_version']!r}",
        )
    if not ast_row["ast_json"] or not ast_hash:
        raise RuntimeFailure("internal", "02a success row has no AST document")
    try:
        document = json.loads(ast_row["ast_json"])
    except json.JSONDecodeError as exc:
        raise RuntimeFailure("internal", f"AST document is not JSON: {exc}") from exc
    envelope = {
        key: value
        for key, value in ast_row.items()
        if key not in ("ast_json", "ast_extraction_result_sha256")
    }
    if sha256_canonical({"program": envelope, "document": document}) != ast_hash:
        raise RuntimeFailure("internal", "AST document hash does not match its row")
    operations = document["operations"]
    workplanes = document["workplanes"]
    selectors = document["selectors"]
    profiles = document["profiles"]
    for cadquery_workplane in workplanes:
        cadquery_workplane["origin"] = _decode_point(cadquery_workplane["origin"])
        cadquery_workplane["x_direction"] = _decode_point(
            cadquery_workplane["x_direction"]
        )
        cadquery_workplane["normal"] = _decode_point(cadquery_workplane["normal"])
    cadquery_selector_by_operation = {row["operation_id"]: row for row in selectors}
    cadquery_profile_by_operation = {row["operation_id"]: row for row in profiles}

    cache_key = _cache_key(request)

    rows: dict[str, list[dict[str, Any]]] = {name: [] for name in RUNTIME_TABLES}
    states: list[dict[str, Any]] = []
    # Probe capture needs the shape after the program finishes, so the state
    # shapes are kept until then. Only bindable states are probed.
    state_shapes: list[tuple[str, Any, dict[str, int] | None]] = []
    state_shapes_by_id: dict[str, Any] = {}
    state_lookups: dict[str, dict[str, Any]] = {}
    state_entities: dict[str, list[dict[str, Any]]] = {}
    state_var: dict[str, str] = {}
    operation_by_var = {row["result_var"]: row for row in operations}

    import cadquery as cq

    namespace: dict[str, Any] = {"cq": cq}
    tree = ast.parse(code)
    last_state_id: str | None = None
    for statement in tree.body:
        if isinstance(statement, (ast.Import, ast.ImportFrom)):
            exec(
                compile(
                    ast.Module(body=[statement], type_ignores=[]), "<program>", "exec"
                ),
                namespace,
            )
            continue
        if not isinstance(statement, ast.Assign):
            continue
        target = statement.targets[0]
        assert isinstance(target, ast.Name), "02a normalizes every target to a name"
        variable = target.id
        try:
            exec(
                compile(
                    ast.Module(body=[statement], type_ignores=[]), "<program>", "exec"
                ),
                namespace,
            )
        except Exception as exc:
            operation = operation_by_var.get(variable)
            raise RuntimeFailure(
                "cadquery_exception",
                f"{type(exc).__name__}: {exc}",
                operation_id=operation["operation_id"] if operation else None,
                line=statement.lineno,
            ) from exc
        operation = operation_by_var.get(variable)
        if operation is None:
            continue
        value = namespace[variable]
        result_kind = _classify(value)
        state_id = None
        cadquery_selector_result_id = None
        if operation["is_state_producing"]:
            shape = _shape_of(value)
            if not _is_solid_state(shape):
                raise RuntimeFailure(
                    "non_solid_result",
                    f"{operation['method']} returned no solid state",
                    operation_id=operation["operation_id"],
                    line=statement.lineno,
                )
            state_id = f"state:{operation['operation_id']}"
            shape_snapshot, entity_rows, topology_rows, lookup = _state_shape_snapshot(
                program_id,
                program_sha256,
                state_id,
                operation["operation_id"],
                operation["source_span"],
                shape,
            )
            state_lookups[state_id] = lookup
            state_entities[state_id] = entity_rows
            rows["runtime_states.parquet"].append(shape_snapshot)
            rows["runtime_entities.parquet"].extend(entity_rows)
            rows["runtime_topology.parquet"].extend(topology_rows)
            states.append(shape_snapshot)
            state_shapes.append((state_id, shape, operation["source_span"]))
            state_shapes_by_id[state_id] = shape
            previous = (
                state_var.get(operation["receiver_var"])
                if operation["receiver_var"]
                else None
            )
            rows["runtime_effects.parquet"].append(
                {
                    "program_id": program_id,
                    "program_sha256": program_sha256,
                    "effect_id": f"effect:{operation['operation_id']}",
                    "operation_id": operation["operation_id"],
                    "before_state_id": previous,
                    "after_state_id": state_id,
                    "volume_change": (
                        round_double(
                            shape_snapshot["volume"] - _volume_of(rows, previous)
                        )
                        if previous
                        else None
                    ),
                    "bbox_change": None,
                    "topology_change": None,
                }
            )
            state_var[variable] = state_id
            last_state_id = state_id
        elif operation["operation_kind"] == "workplane":
            for cadquery_workplane in workplanes:
                if cadquery_workplane["operation_id"] == operation["operation_id"]:
                    rows["runtime_workplanes.parquet"].append(
                        {
                            "program_id": program_id,
                            "program_sha256": program_sha256,
                            "workplane_id": cadquery_workplane["workplane_id"],
                            "operation_id": operation["operation_id"],
                            "origin": cadquery_workplane["origin"],
                            "x_direction": cadquery_workplane["x_direction"],
                            "normal": cadquery_workplane["normal"],
                            "workplane_kind": cadquery_workplane["workplane_kind"],
                            "named_plane": cadquery_workplane["named_plane"],
                            "source_span": cadquery_workplane["source_span"],
                        }
                    )
        elif operation["operation_kind"] == "sketch":
            cadquery_profile = cadquery_profile_by_operation.get(
                operation["operation_id"]
            )
            if cadquery_profile is not None:
                try:
                    cadquery_profile_row = capture_profile_area(
                        program_id=program_id,
                        program_sha256=program_sha256,
                        cadquery_profile=cadquery_profile,
                        value=value,
                    )
                except Exception as exc:
                    raise RuntimeFailure(
                        "geometry_capture",
                        f"{type(exc).__name__}: {exc}",
                        operation_id=operation["operation_id"],
                        line=statement.lineno,
                    ) from exc
                if cadquery_profile_row is not None:
                    rows["runtime_profile_areas.parquet"].append(cadquery_profile_row)
        elif operation["operation_kind"] == "cadquery_selector":
            cadquery_selector = cadquery_selector_by_operation.get(
                operation["operation_id"]
            )
            if cadquery_selector is None:
                raise RuntimeFailure(
                    "internal",
                    "02a recorded no CadQuery selector for the selector operation",
                    operation_id=operation["operation_id"],
                    line=statement.lineno,
                )
            receiver_state_id = (
                state_var.get(operation["receiver_var"])
                if operation["receiver_var"]
                else None
            )
            if receiver_state_id is None:
                raise RuntimeFailure(
                    "missing_state",
                    "a CadQuery selector has no receiver state",
                    operation_id=operation["operation_id"],
                    line=statement.lineno,
                )
            try:
                selected_values = value.vals()
            except Exception as exc:
                raise RuntimeFailure(
                    "cadquery_exception",
                    f"{type(exc).__name__}: {exc}",
                    operation_id=operation["operation_id"],
                    line=statement.lineno,
                ) from exc
            cadquery_selector_row = capture_selector_result(
                program_id,
                program_sha256,
                cadquery_selector,
                receiver_state_id,
                selected_values,
                state_lookups[receiver_state_id],
            )
            rows["runtime_selectors.parquet"].append(cadquery_selector_row)
            cadquery_selector_result_id = cadquery_selector_row["selector_result_id"]
        if (
            state_id is None
            and operation["receiver_var"]
            and operation["receiver_var"] in state_var
        ):
            state_var[variable] = state_var[operation["receiver_var"]]
        rows["runtime_recordings.parquet"].append(
            {
                "program_id": program_id,
                "program_sha256": program_sha256,
                "operation_id": operation["operation_id"],
                "result_var": variable,
                "result_kind": result_kind,
                "state_id": state_id,
                "selector_result_id": cadquery_selector_result_id,
                "source_span": operation["source_span"],
            }
        )

    if not states:
        raise RuntimeFailure("no_state", "the program produced no solid state")
    final_state_id = states[-1]["state_id"]
    if last_state_id != final_state_id:
        raise RuntimeFailure(
            "missing_state", "the final state is not the last shape_snapshot"
        )

    bindable = bindable_state_ids(request.implementation_scope, states)
    state_bboxes = {state_id: _bbox(shape) for state_id, shape, _span in state_shapes}

    operation_by_id = {row["operation_id"]: row for row in operations}
    for effect in rows["runtime_effects.parquet"]:
        operation = operation_by_id[effect["operation_id"]]
        feature_kind = operation["feature_kind"]
        if feature_kind is None or region_sign(feature_kind) is None:
            continue
        before_state_id = effect["before_state_id"]
        try:
            region_row = capture_region(
                program_id=program_id,
                program_sha256=program_sha256,
                operation_id=operation["operation_id"],
                feature_kind=feature_kind,
                before_state_id=before_state_id,
                before_shape=(
                    state_shapes_by_id[before_state_id] if before_state_id else None
                ),
                after_state_id=effect["after_state_id"],
                after_shape=state_shapes_by_id[effect["after_state_id"]],
            )
        except Exception as exc:
            raise RuntimeFailure(
                "geometry_capture",
                f"{type(exc).__name__}: {exc}",
                operation_id=operation["operation_id"],
                line=operation["source_span"]["start_line"],
            ) from exc
        if region_row is not None:
            rows["runtime_regions.parquet"].append(region_row)
    rows["runtime_profile_areas.parquet"].sort(key=lambda row: row["profile_id"])
    rows["runtime_regions.parquet"].sort(key=lambda row: row["region_id"])
    try:
        for state_id, shape, span in state_shapes:
            if state_id not in bindable:
                continue
            rows["runtime_point_probes.parquet"].extend(
                capture_point_probes(
                    program_id=program_id,
                    program_sha256=program_sha256,
                    state_id=state_id,
                    shape=shape,
                    bbox=state_bboxes[state_id],
                    span=span,
                    grid_mm=request.probe_grid_mm,
                    sampling_tolerance_mm=request.probe_sampling_tolerance_mm,
                    offset_limit_mm=request.probe_offset_limit_mm,
                    attempt_limit=request.probe_attempt_limit,
                )
            )
    except Exception as exc:
        raise RuntimeFailure(
            "geometry_capture", f"{type(exc).__name__}: {exc}"
        ) from exc

    try:
        for state_id, _shape, _span in state_shapes:
            if state_id not in bindable:
                continue
            rows["runtime_pair_distances.parquet"].extend(
                capture_pair_distances(
                    program_id=program_id,
                    program_sha256=program_sha256,
                    state_id=state_id,
                    state_bbox=state_bboxes[state_id],
                    entities=state_entities[state_id],
                    lookup=state_lookups[state_id],
                    max_anchor_class_size=request.max_anchor_class_size,
                )
            )
    except Exception as exc:
        raise RuntimeFailure(
            "cadquery_exception", f"{type(exc).__name__}: {exc}"
        ) from exc

    program_row = _runtime_program_row(
        program_id=program_id,
        program_sha256=program_sha256,
        normalization_version=normalization_version,
        ast_hash=ast_hash,
        request=request,
        status="success",
        runtime_hash=None,
        cache_key=cache_key,
    )
    material = {name: rows[name] for name in RUNTIME_TABLES}
    material["runtime_program.parquet"] = [program_row]
    runtime_hash = sha256_canonical(material)
    rows["runtime_program.parquet"].append(
        _runtime_program_row(
            program_id=program_id,
            program_sha256=program_sha256,
            normalization_version=normalization_version,
            ast_hash=ast_hash,
            request=request,
            status="success",
            runtime_hash=runtime_hash,
            cache_key=cache_key,
        )
    )
    return rows


def _volume_of(rows: dict[str, list[dict[str, Any]]], state_id: str | None) -> float:
    if state_id is None:
        return 0.0
    for row in rows["runtime_states.parquet"]:
        if row["state_id"] == state_id:
            return row["volume"]
    return 0.0


def _classify(value: Any) -> str:
    """Classify a runtime result into its `ResultKind`.

    A CadQuery workplane is classified from its own runtime value, never from
    `val()`: a CadQuery workplane over several selected faces has no single
    value, and reading one would both lose the classification and raise on a
    multi-selection.
    """

    if hasattr(value, "val") and hasattr(value, "objects"):
        return "workplane"
    if hasattr(value, "val"):
        inner = value.val()
        if _is_shape_like(inner):
            return "shape"
        if inner is None:
            return "none"
        if isinstance(inner, list):
            return "list"
        name = type(inner).__name__
        if name == "Wire":
            return "wire"
        if name == "Edge":
            return "edge"
        return "workplane"
    if _is_shape_like(value):
        return "shape"
    if isinstance(value, list):
        return "shape_list"
    if isinstance(value, (int, float)):
        return "scalar"
    return "none"


def write_failure(
    output: Path,
    program: dict[str, Any],
    request: S02bExecuteCadqueryRequest,
    failure: RuntimeFailure,
    ast_hash: str,
    cache_key: str,
) -> tuple[str, str]:
    program_id = program["program_id"]
    program_sha256 = program["program_sha256"]
    rows: dict[str, list[dict[str, Any]]] = {name: [] for name in RUNTIME_TABLES}
    rows["runtime_program.parquet"].append(
        _runtime_program_row(
            program_id=program_id,
            program_sha256=program_sha256,
            normalization_version=program["normalization_version"],
            ast_hash=ast_hash,
            request=request,
            status="failure",
            runtime_hash=None,
            cache_key=cache_key,
        )
    )
    rows["runtime_failures.parquet"].append(
        {
            "program_id": program_id,
            "program_sha256": program_sha256,
            "error_kind": failure.error_kind,
            "operation_id": failure.operation_id,
            "message": failure.message,
            "source_line": failure.line,
            "source_span": None,
            "cache_key": cache_key,
        }
    )
    part_directory = output / "parts" / program_sha256
    _write_tables(part_directory, rows, request)
    failure_part = output / "failures" / f"{program_sha256}.parquet"
    write_parquet_atomic(
        failure_part,
        table_from_rows(
            [failure_record(program_id, program_sha256, failure)], FAILURE_RECORD
        ),
        _metadata(request, program_sha256, complete=True),
    )
    return str(part_directory), str(failure_part)


def preload() -> None:
    """Load CadQuery before the ready document.

    The orchestrator measures the resident size of one preloaded worker to size
    the 02b memory bound; the measurement is only meaningful after this import.
    """

    import cadquery  # noqa: F401


def run(request: S02bExecuteCadqueryRequest) -> S02bExecuteCadqueryResult:
    """Execute one program in a forked child and return its captures or tombstone."""

    normalized = pq.read_table(request.normalized_part_path).to_pylist()
    if len(normalized) != 1:
        raise RuntimeFailure("internal", "02b requires exactly one normalized program")
    program = normalized[0]
    output = Path(request.output_directory)
    ast_directory = Path(request.ast_part_directory)
    ast_row = next(
        row
        for row in pq.read_table(ast_directory / "ast_program.parquet").to_pylist()
        if row["program_id"] == program["program_id"]
    )
    ast_hash = ast_row["ast_extraction_result_sha256"] or ""
    cache_key = _cache_key(request)
    return run_in_child(
        program_sha256=program["program_sha256"],
        request=request,
        output=output,
        work=lambda: _child_work(
            program=program,
            ast_directory=ast_directory,
            request=request,
            output=output,
            ast_hash=ast_hash,
            cache_key=cache_key,
        ),
        on_failure=lambda error_kind, message, timing: _failure_result(
            program=program,
            request=request,
            output=output,
            ast_hash=ast_hash,
            cache_key=cache_key,
            error_kind=error_kind,
            message=message,
            timing=timing,
        ),
    )


def _child_work(
    *,
    program: dict[str, Any],
    ast_directory: Path,
    request: S02bExecuteCadqueryRequest,
    output: Path,
    ast_hash: str,
    cache_key: str,
) -> dict[str, Any]:
    """Run in the child and return the status document the parent reads."""

    try:
        rows = execute(program, ast_directory, request)
    except RuntimeFailure as failure:
        write_failure(output, program, request, failure, ast_hash, cache_key)
        return {"status": "failure"}
    part_directory = output / "parts" / program["program_sha256"]
    temporary = _write_tables(part_directory, rows, request, commit=False)
    return {"status": "success", "temporary": str(temporary)}


def _failure_result(
    *,
    program: dict[str, Any],
    request: S02bExecuteCadqueryRequest,
    output: Path,
    ast_hash: str,
    cache_key: str,
    error_kind: str,
    message: str,
    timing: dict[str, int] | None,
) -> S02bExecuteCadqueryResult:
    """Write the tombstone for a child that failed outside its own code."""

    _, failure_part = write_failure(
        output,
        program,
        request,
        RuntimeFailure(error_kind, message),
        ast_hash,
        cache_key,
    )
    return S02bExecuteCadqueryResult(
        runtime_part_directory="",
        failure_part_path=failure_part,
        runtime_status="failure",
        **(timing or {}),
    )


def _metadata(
    request: S02bExecuteCadqueryRequest, unit_key: str, *, complete: bool
) -> dict[str, str]:
    return {
        "cadqa.pipeline_stage": PIPELINE_STAGE,
        "cadqa.unit_key": unit_key,
        "cadqa.artifact_identity_sha256": request.artifact_identity_sha256,
        "cadqa.schema_version": RUNTIME_SCHEMA_VERSION,
        "cadqa.generator_version": request.generator_version,
        "cadqa.complete": "true" if complete else "false",
    }


def _write_tables(
    part_directory: Path,
    rows: dict[str, list[dict[str, Any]]],
    request: S02bExecuteCadqueryRequest,
    *,
    commit: bool = True,
) -> Path:
    """Write the runtime tables to a temporary part and optionally commit it.

    The child writes the temporary directory and leaves it; the parent validates
    it and performs the rename and directory fsync. A direct call commits, which
    the failure tombstone path uses for its own part.
    """

    part_directory.parent.mkdir(parents=True, exist_ok=True)
    temporary = part_directory.parent / f".{part_directory.name}.tmp-{uuid.uuid4().hex}"
    temporary.mkdir(parents=True, exist_ok=False)
    try:
        unit_key = part_directory.name
        for file_name, schema in RUNTIME_TABLES.items():
            write_parquet_atomic(
                temporary / file_name,
                table_from_rows(rows.get(file_name, []), schema),
                _metadata(request, unit_key, complete=True),
            )
        sync_directory(temporary)
        if not commit:
            return temporary
        replace_directory(temporary, part_directory)
        sync_directory(part_directory.parent)
        return part_directory
    except BaseException:
        if temporary.exists():
            shutil.rmtree(temporary, ignore_errors=True)
        raise
