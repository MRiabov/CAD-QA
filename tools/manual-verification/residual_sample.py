"""Draw the dataset release geometry residual sample and write its ledger.

The task review ledger is stratified by what the team already knows to look for;
the absence ledger is exhaustive over what is known to be missing. Neither finds
a defect class nobody named. This tool draws programs from the pinned program
pool and compares the persisted CAD graph's final state with a plain
CadQuery/OCP recomputation, so the release carries a stated bound on the share of
the pool with a detectable defect.

The contract is ``docs/dataset/implementation/devtools/residual-sample.md``.
The ledger schema and the sampling policy are owned by
``docs/dataset/requirements/release-dataset-contract.md``.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import math
import os
import sys
import tempfile
from collections.abc import Sequence
from decimal import Decimal
from enum import StrEnum
from pathlib import Path
from typing import Any
from uuid import NAMESPACE_URL, UUID, uuid5

import pyarrow.parquet as pq
import yaml
from pydantic import BaseModel, ConfigDict, Field, field_validator

_TOOLS = Path(__file__).resolve().parent
if str(_TOOLS) not in sys.path:
    sys.path.insert(0, str(_TOOLS))

from task_geometry import (
    edge_fingerprint,
    face_fingerprint,
    vertex_fingerprint,
)

from cadqa_dataset_generator.canonicalization import round_double

DIFFERENTIAL_VERSION = "cadqa-graph-differential-v2"
LEDGER_NAMESPACE = uuid5(
    NAMESPACE_URL, "https://github.com/MRiabov/CAD-QA/dataset-review-ledger"
)
BOUND_P = Decimal("0.01")
DEFAULT_SEED = "cadqa-residual-v1"
LEDGER_SCHEMA_VERSION = "cadqa-residual-ledger-v1"


class ToleranceKind(StrEnum):
    RELATIVE = "relative"
    ABSOLUTE = "absolute"
    EXACT = "exact"


class SampleKind(StrEnum):
    SAMPLE = "sample"
    CENSUS = "census"


class ResidualStatus(StrEnum):
    MATCH = "match"
    MISMATCH = "mismatch"


class Tolerance(BaseModel):
    # The policy file's own key names the tolerance category; the field states
    # which tolerance it is.
    model_config = ConfigDict(extra="forbid", populate_by_name=True)

    tolerance_kind: ToleranceKind = Field(alias="kind")
    value: Decimal | None = None

    @field_validator("value")
    @classmethod
    def _value_matches_kind(cls, value: Decimal | None, info: Any) -> Decimal | None:
        tolerance_kind = info.data.get("tolerance_kind")
        if tolerance_kind == ToleranceKind.EXACT and value is not None:
            raise ValueError("an exact tolerance has no value")
        if (
            tolerance_kind in (ToleranceKind.RELATIVE, ToleranceKind.ABSOLUTE)
            and value is None
        ):
            raise ValueError(f"a {tolerance_kind} tolerance needs a value")
        return value

    def within(self, expected: float, actual: float) -> bool:
        if self.tolerance_kind == ToleranceKind.EXACT:
            return expected == actual
        if self.tolerance_kind == ToleranceKind.ABSOLUTE:
            limit = float(self.value or 0)
        else:
            # The graph stores canonical 1e-9-quantized decimals, so a
            # near-zero component cannot be compared by relative error alone.
            limit = max(float(self.value or 0) * abs(expected), 1e-9)
        return abs(actual - expected) <= limit


class TolerancePolicy(BaseModel):
    model_config = ConfigDict(extra="forbid")

    millimetre: Tolerance
    square_millimetre: Tolerance
    cubic_millimetre: Tolerance
    degree: Tolerance
    radian: Tolerance
    unitless: Tolerance

    def for_unit(self, unit: str) -> Tolerance:
        return getattr(self, unit)


class PoolProgram(BaseModel):
    model_config = ConfigDict(frozen=True)

    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)


class Draw(BaseModel):
    seed: str = Field(min_length=1)
    pool: list[PoolProgram]
    pool_sha256: str
    sample_size: int = Field(ge=0)
    sample_kind: SampleKind
    programs: list[PoolProgram]
    draw_sha256: str


class Mismatch(BaseModel):
    mismatch_kind: str = Field(min_length=1)
    detail: str = Field(min_length=1)


class Comparison(BaseModel):
    program_id: str
    program_sha256: str
    differential_version: str = DIFFERENTIAL_VERSION
    tolerance_policy_sha256: str
    status: ResidualStatus
    mismatches: list[Mismatch] = Field(default_factory=list)
    compared: dict[str, int] = Field(default_factory=dict)

    @property
    def mismatch_kinds(self) -> list[str]:
        return sorted({mismatch.mismatch_kind for mismatch in self.mismatches})


def canonical_json(value: Any) -> bytes:
    """Canonical JSON: sorted keys, no spaces, UTF-8, no trailing newline."""

    return json.dumps(
        value, sort_keys=True, separators=(",", ":"), ensure_ascii=False
    ).encode("utf-8")


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def sha256_canonical(value: Any) -> str:
    return sha256_bytes(canonical_json(value))


def load_tolerance_policy(path: Path) -> TolerancePolicy:
    document = yaml.safe_load(path.read_text(encoding="utf-8"))
    if not isinstance(document, dict) or "policy" not in document:
        raise ValueError(f"{path} has no policy table")
    return TolerancePolicy.model_validate(document["policy"])


def release_id(run_dir: Path) -> str:
    """The id the release from this run will have, per release-dataset-contract §7.1."""

    manifest = json.loads((run_dir / "run.json").read_text(encoding="utf-8"))
    external_path = (
        run_dir
        / "01e-write-external-dataset-manifest"
        / "external-dataset-manifest.json"
    )
    external = json.loads(external_path.read_text(encoding="utf-8"))
    external["created_at"] = ""
    inputs = {
        "generator_version": manifest["generator_version"],
        "implementation_scope": manifest["implementation_scope"],
        "external_dataset_manifest_sha256": sha256_canonical(external),
        "balance_policy_sha256": manifest["policy_files"]["balance"]["sha256"],
        "prompt_template_version": manifest["policy_files"]["prompts"]["version"],
        "prompts_yaml_sha256": manifest["policy_files"]["prompts"]["sha256"],
        "release_seed": manifest["release_seed"],
    }
    return "cadqarel:" + sha256_canonical(inputs)


def read_normalized_programs(run_dir: Path) -> dict[str, tuple[str, str]]:
    """program_id -> (program_sha256, canonical_text) from the 01d parts."""

    programs: dict[str, tuple[str, str]] = {}
    directory = run_dir / "01d-normalize-programs" / "parts"
    for path in sorted(directory.glob("*.parquet")):
        table = pq.read_table(
            path, columns=["program_id", "program_sha256", "canonical_text"]
        )
        for row in table.to_pylist():
            programs[row["program_id"]] = (
                row["program_sha256"],
                row["canonical_text"],
            )
    return programs


def graph_program_parts(run_dir: Path) -> dict[str, tuple[Path, str]]:
    """program_id -> (02c shard part, graph artifact SHA-256).

    The artifact hash keys the differential cache. A graph rebuilt from the same
    program can carry different measurements, so the cache cannot be keyed by
    the program alone.
    """

    programs: dict[str, tuple[Path, str]] = {}
    directory = run_dir / "02c-build-cad-graph" / "parts"
    for path in sorted(directory.glob("*/completeness.parquet")):
        for row in pq.read_table(
            path, columns=["program_id", "graph_artifact_sha256"]
        ).to_pylist():
            programs[row["program_id"]] = (path.parent, row["graph_artifact_sha256"])
    return programs


def release_table_path(run_dir: Path) -> Path | None:
    """The current release table, when this run has exported one.

    `05` writes `release/<release_id>/release.parquet` and replaces
    `release/current` with a symlink to that directory. The `05` pipeline stage
    directory holds no release table, so a reader that looks there always sees
    the pre-release accepted-graph pool even after a release exists.
    """

    path = run_dir / "release" / "current" / "release.parquet"
    return path if path.is_file() else None


def build_pool(run_dir: Path) -> list[PoolProgram]:
    """The pinned program pool, pre-release.

    A release table narrows the pool to the programs the release draws tasks
    from. Before the first release, the pool is the accepted-graph set, which is
    a superset of any release's program set: a clean census bounds the release
    pool too.
    """

    normalized = read_normalized_programs(run_dir)
    graph_programs = sorted(graph_program_parts(run_dir))
    release_path = release_table_path(run_dir)
    if release_path is not None:
        release_programs = {
            row["program_id"]
            for row in pq.read_table(release_path, columns=["program_id"]).to_pylist()
        }
        graph_programs = [
            program for program in graph_programs if program in release_programs
        ]
    pool = []
    for program_id in graph_programs:
        if program_id not in normalized:
            raise ValueError(f"graph program {program_id} has no 01d normalized row")
        pool.append(
            PoolProgram(program_id=program_id, program_sha256=normalized[program_id][0])
        )
    pool.sort(key=lambda program: program.program_id)
    return pool


def draw(pool: list[PoolProgram], seed: str, sample_kind: SampleKind) -> Draw:
    if not pool:
        raise ValueError("the program pool is empty")
    policy_size = math.ceil(Decimal(3) / BOUND_P)
    if sample_kind == SampleKind.CENSUS:
        sample_size = len(pool)
    else:
        sample_size = min(len(pool), policy_size)
    ordered = sorted(
        pool,
        key=lambda program: sha256_bytes((seed + program.program_id).encode("utf-8")),
    )
    programs = ordered[:sample_size]
    pairs = [[program.program_id, program.program_sha256] for program in pool]
    drawn = [[program.program_id, program.program_sha256] for program in programs]
    return Draw(
        seed=seed,
        pool=pool,
        pool_sha256=sha256_canonical(sorted(pairs)),
        sample_size=sample_size,
        sample_kind=sample_kind,
        programs=programs,
        draw_sha256=sha256_canonical(drawn),
    )


def execute_final_shape(text: str) -> Any:
    """Execute a normalized program and return its final shape."""

    import cadquery as cq

    namespace: dict[str, Any] = {"__name__": "__residual_sample__"}
    exec(compile(text, "<residual-program>", "exec"), namespace)  # noqa: S102
    candidate = namespace.get("result")
    if isinstance(candidate, cq.Workplane):
        candidate = candidate.val()
    if isinstance(candidate, cq.Shape):
        return candidate
    if isinstance(candidate, (list, tuple)):
        for item in candidate:
            if isinstance(item, cq.Workplane):
                item = item.val()
            if isinstance(item, cq.Shape):
                return item
    raise ValueError("program produced no final shape")


def kernel_state(shape: Any) -> dict[str, Any]:
    box = shape.BoundingBox()
    center = shape.Center()
    return {
        "volume": shape.Volume(),
        "bounding_box": (
            (box.xmin, box.ymin, box.zmin),
            (box.xmax, box.ymax, box.zmax),
        ),
        "centroid": (center.x, center.y, center.z),
        "face_count": len(shape.Faces()),
        "edge_count": len(shape.Edges()),
        "vertex_count": len(shape.Vertices()),
    }


def _point(values: Any) -> tuple[float, float, float]:
    return (float(values["x"]), float(values["y"]), float(values["z"]))


def _bbox(values: Any) -> tuple[tuple[float, float, float], tuple[float, float, float]]:
    return (
        (
            float(values["min"]["x"]),
            float(values["min"]["y"]),
            float(values["min"]["z"]),
        ),
        (
            float(values["max"]["x"]),
            float(values["max"]["y"]),
            float(values["max"]["z"]),
        ),
    )


def measurement_value(value: dict[str, Any]) -> Any:
    measurement_kind = value["kind"]
    if measurement_kind == "scalar":
        return float(value["scalar"])
    if measurement_kind == "integer":
        return int(value["integer"])
    if measurement_kind == "point":
        return _point(value["point"])
    if measurement_kind == "bounding_box":
        return _bbox(value["bounding_box"])
    raise ValueError(f"unsupported measurement value kind {measurement_kind}")


def compare_scalar(
    label: str,
    expected: float,
    actual: float,
    tolerance: Tolerance,
    mismatches: list[Mismatch],
) -> None:
    expected = round_double(expected)
    if not tolerance.within(expected, actual):
        mismatches.append(
            Mismatch(mismatch_kind=label, detail=f"expected {expected}, got {actual}")
        )


def compare_point(
    label: str,
    expected: tuple[float, float, float],
    actual: Sequence[float],
    tolerance: Tolerance,
    mismatches: list[Mismatch],
) -> None:
    expected = (
        round_double(expected[0]),
        round_double(expected[1]),
        round_double(expected[2]),
    )
    if any(
        not tolerance.within(value, other)
        for value, other in zip(expected, actual, strict=True)
    ):
        mismatches.append(
            Mismatch(
                mismatch_kind=label, detail=f"expected {expected}, got {tuple(actual)}"
            )
        )


def compare_bbox(
    label: str,
    expected: tuple[tuple[float, float, float], tuple[float, float, float]],
    actual: Sequence[Sequence[float]],
    tolerance: Tolerance,
    mismatches: list[Mismatch],
) -> None:
    if len(actual) != 2:
        mismatches.append(
            Mismatch(mismatch_kind=label, detail=f"malformed bounding box {actual}")
        )
        return
    expected_values = tuple(round_double(value) for value in expected[0] + expected[1])
    actual_values = tuple(actual[0]) + tuple(actual[1])
    if any(
        not tolerance.within(value, other)
        for value, other in zip(expected_values, actual_values, strict=True)
    ):
        mismatches.append(
            Mismatch(
                mismatch_kind=label, detail=f"expected {expected}, got {tuple(actual)}"
            )
        )


class GraphProgram(BaseModel):
    """The final-state rows of one program.

    Faces, edges, and vertices are keyed by the canonical fingerprint the graph
    persists in each entity node's attributes; that is the identity the builder
    matched against the runtime extraction result.
    """

    final_state_id: UUID
    faces: dict[str, UUID]
    edges: dict[str, UUID]
    vertices: dict[str, UUID]
    measurements: dict[UUID, dict[str, dict[str, Any]]]
    has_edge: set[tuple[UUID, UUID]]
    has_vertex: set[tuple[UUID, UUID]]


def load_graph_program(
    nodes: list[dict[str, Any]],
    relations: list[dict[str, Any]],
    measurements: list[dict[str, Any]],
) -> GraphProgram | None:
    final_states = [
        graph_entity
        for graph_entity in nodes
        if graph_entity["node_type"] == "solid_state"
        and graph_entity["attributes"]
        and graph_entity["attributes"]["solid_state"]["is_final"]
    ]
    if len(final_states) != 1:
        return None
    final = final_states[0]
    entities = [
        graph_entity
        for graph_entity in nodes
        if graph_entity["state_id"] == final["local_id"]
    ]
    faces = {
        graph_entity["attributes"]["face"]["fingerprint_sha256"]: graph_entity[
            "node_id"
        ]
        for graph_entity in entities
        if graph_entity["node_type"] == "face"
    }
    edges = {
        graph_entity["attributes"]["edge"]["fingerprint_sha256"]: graph_entity[
            "node_id"
        ]
        for graph_entity in entities
        if graph_entity["node_type"] == "edge"
    }
    vertices = {
        graph_entity["attributes"]["vertex"]["fingerprint_sha256"]: graph_entity[
            "node_id"
        ]
        for graph_entity in entities
        if graph_entity["node_type"] == "vertex"
    }
    final_entities = set(faces.values()) | set(edges.values()) | set(vertices.values())
    final_entities.add(final["node_id"])
    measured: dict[UUID, dict[str, dict[str, Any]]] = {}
    for row in measurements:
        if row["subject_node_id"] not in final_entities:
            continue
        measured.setdefault(row["subject_node_id"], {})[row["measurement_type"]] = row[
            "value"
        ]
    has_edge: set[tuple[UUID, UUID]] = set()
    has_vertex: set[tuple[UUID, UUID]] = set()
    for relation in relations:
        if relation["from_node_id"] not in final_entities:
            continue
        if relation["relation_type"] == "has_edge":
            has_edge.add((relation["from_node_id"], relation["to_node_id"]))
        elif relation["relation_type"] == "has_vertex":
            has_vertex.add((relation["from_node_id"], relation["to_node_id"]))
    return GraphProgram(
        final_state_id=final["node_id"],
        faces=faces,
        edges=edges,
        vertices=vertices,
        measurements=measured,
        has_edge=has_edge,
        has_vertex=has_vertex,
    )


def compare_program(
    shape: Any,
    graph: GraphProgram,
    policy: TolerancePolicy,
    compared: dict[str, int],
) -> list[Mismatch]:
    mismatches: list[Mismatch] = []
    millimetre = policy.for_unit("millimetre")
    area_unit = policy.for_unit("square_millimetre")
    volume_unit = policy.for_unit("cubic_millimetre")
    unitless = policy.for_unit("unitless")

    state = kernel_state(shape)
    state_measurements = graph.measurements.get(graph.final_state_id, {})
    for measurement_kind in (
        "volume",
        "bounding_box",
        "centroid",
        "face_count",
        "edge_count",
        "vertex_count",
    ):
        compared[f"state_{measurement_kind}"] = (
            compared.get(f"state_{measurement_kind}", 0) + 1
        )
        if measurement_kind not in state_measurements:
            mismatches.append(
                Mismatch(
                    mismatch_kind=f"missing_state_{measurement_kind}",
                    detail="no graph measurement",
                )
            )
            continue
        actual = measurement_value(state_measurements[measurement_kind])
        if measurement_kind == "volume":
            compare_scalar(
                "state_volume",
                state[measurement_kind],
                float(actual),
                volume_unit,
                mismatches,
            )
        elif measurement_kind == "bounding_box":
            compare_bbox(
                "state_bounding_box",
                state[measurement_kind],
                actual,
                millimetre,
                mismatches,
            )
        elif measurement_kind == "centroid":
            compare_point(
                "state_centroid",
                state[measurement_kind],
                actual,
                millimetre,
                mismatches,
            )
        else:
            compare_scalar(
                f"state_{measurement_kind}",
                state[measurement_kind],
                float(actual),
                unitless,
                mismatches,
            )

    expected_faces = {face_fingerprint(face): face for face in shape.Faces()}
    expected_edges = {edge_fingerprint(edge): edge for edge in shape.Edges()}
    expected_vertices = {
        vertex_fingerprint(vertex): vertex for vertex in shape.Vertices()
    }

    for entity_kind, expected_map, actual_map in (
        ("face", expected_faces, graph.faces),
        ("edge", expected_edges, graph.edges),
        ("vertex", expected_vertices, graph.vertices),
    ):
        for identity in expected_map:
            if identity not in actual_map:
                mismatches.append(
                    Mismatch(mismatch_kind=f"missing_{entity_kind}", detail=identity)
                )
        for identity in actual_map:
            if identity not in expected_map:
                mismatches.append(
                    Mismatch(mismatch_kind=f"orphan_{entity_kind}", detail=identity)
                )

    for fingerprint, face in expected_faces.items():
        entity_node_id = graph.faces.get(fingerprint)
        if entity_node_id is None:
            continue
        rows = graph.measurements.get(entity_node_id, {})
        center = face.Center()
        compared["face_area"] = compared.get("face_area", 0) + 1
        if "area" not in rows:
            mismatches.append(
                Mismatch(mismatch_kind="missing_face_area", detail=fingerprint)
            )
        else:
            compare_scalar(
                "face_area",
                face.Area(),
                float(measurement_value(rows["area"])),
                area_unit,
                mismatches,
            )
        compared["face_centroid"] = compared.get("face_centroid", 0) + 1
        if "centroid" not in rows:
            mismatches.append(
                Mismatch(mismatch_kind="missing_face_centroid", detail=fingerprint)
            )
        else:
            compare_point(
                "face_centroid",
                (center.x, center.y, center.z),
                measurement_value(rows["centroid"]),
                millimetre,
                mismatches,
            )

    for key, edge in expected_edges.items():
        entity_node_id = graph.edges.get(key)
        if entity_node_id is None:
            continue
        rows = graph.measurements.get(entity_node_id, {})
        center = edge.Center()
        label = key
        compared["edge_length"] = compared.get("edge_length", 0) + 1
        if "length" not in rows:
            mismatches.append(
                Mismatch(mismatch_kind="missing_edge_length", detail=label)
            )
        else:
            compare_scalar(
                "edge_length",
                edge.Length(),
                float(measurement_value(rows["length"])),
                millimetre,
                mismatches,
            )
        compared["edge_centroid"] = compared.get("edge_centroid", 0) + 1
        if "centroid" not in rows:
            mismatches.append(
                Mismatch(mismatch_kind="missing_edge_centroid", detail=label)
            )
        else:
            compare_point(
                "edge_centroid",
                (center.x, center.y, center.z),
                measurement_value(rows["centroid"]),
                millimetre,
                mismatches,
            )

    for fingerprint, vertex in expected_vertices.items():
        entity_node_id = graph.vertices.get(fingerprint)
        if entity_node_id is None:
            continue
        rows = graph.measurements.get(entity_node_id, {})
        center = vertex.Center()
        compared["vertex_centroid"] = compared.get("vertex_centroid", 0) + 1
        if "centroid" not in rows:
            mismatches.append(
                Mismatch(mismatch_kind="missing_vertex_centroid", detail=fingerprint)
            )
        else:
            compare_point(
                "vertex_centroid",
                (center.x, center.y, center.z),
                measurement_value(rows["centroid"]),
                millimetre,
                mismatches,
            )

    expected_has_edge = {
        (graph.faces[face_fingerprint(face)], graph.edges[edge_fingerprint(edge)])
        for face in expected_faces.values()
        for edge in face.Edges()
        if face_fingerprint(face) in graph.faces
        and edge_fingerprint(edge) in graph.edges
    }
    expected_has_vertex: set[tuple[UUID, UUID]] = set()
    for key, edge in expected_edges.items():
        edge_node = graph.edges.get(key)
        if edge_node is None:
            continue
        for vertex in edge.Vertices():
            vertex_node = graph.vertices.get(vertex_fingerprint(vertex))
            if vertex_node is not None:
                expected_has_vertex.add((edge_node, vertex_node))
    for label, expected_pairs, actual_pairs in (
        ("has_edge", expected_has_edge, graph.has_edge),
        ("has_vertex", expected_has_vertex, graph.has_vertex),
    ):
        compared[label] = compared.get(label, 0) + len(expected_pairs)
        for pair in expected_pairs - actual_pairs:
            mismatches.append(
                Mismatch(mismatch_kind=f"missing_{label}", detail=str(pair))
            )
        for pair in actual_pairs - expected_pairs:
            mismatches.append(
                Mismatch(mismatch_kind=f"orphan_{label}", detail=str(pair))
            )
    return mismatches


GRAPH_ENTITY_TYPES = ("solid_state", "face", "edge", "vertex")
GRAPH_RELATION_TYPES = ("has_edge", "has_vertex")
GRAPH_MEASUREMENT_TYPES = (
    "volume",
    "bounding_box",
    "centroid",
    "face_count",
    "edge_count",
    "vertex_count",
    "area",
    "length",
)


def graph_rows_by_program(
    part: Path,
) -> dict[str, tuple[list[dict[str, Any]], list[dict[str, Any]], list[dict[str, Any]]]]:
    """Read one shard part and keep only the differential's compared rows."""

    import pyarrow as pa
    import pyarrow.compute as pc

    nodes_table = pq.read_table(part / "nodes.parquet")
    nodes_table = nodes_table.filter(
        pc.is_in(  # pyrefly: ignore[missing-attribute]
            nodes_table["node_type"], value_set=pa.array(GRAPH_ENTITY_TYPES)
        )
    )
    relations_table = pq.read_table(part / "relations.parquet")
    relations_table = relations_table.filter(
        pc.is_in(  # pyrefly: ignore[missing-attribute]
            relations_table["relation_type"], value_set=pa.array(GRAPH_RELATION_TYPES)
        )
    )
    measurements_table = pq.read_table(part / "measurements.parquet")
    measurements_table = measurements_table.filter(
        pc.is_in(  # pyrefly: ignore[missing-attribute]
            measurements_table["measurement_type"],
            value_set=pa.array(GRAPH_MEASUREMENT_TYPES),
        )
    )
    nodes = nodes_table.to_pylist()
    relations = relations_table.to_pylist()
    measurements = measurements_table.to_pylist()
    grouped: dict[
        str, tuple[list[dict[str, Any]], list[dict[str, Any]], list[dict[str, Any]]]
    ] = {}
    for row in nodes:
        grouped.setdefault(row["program_id"], ([], [], []))[0].append(row)
    for row in relations:
        if row["program_id"] in grouped:
            grouped[row["program_id"]][1].append(row)
    for row in measurements:
        if row["program_id"] in grouped:
            grouped[row["program_id"]][2].append(row)
    return grouped


def write_json_atomic(path: Path, document: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    handle, temporary = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.tmp-")
    os.close(handle)
    try:
        Path(temporary).write_text(
            json.dumps(document, indent=2, sort_keys=True) + "\n", encoding="utf-8"
        )
        os.replace(temporary, path)
    finally:
        Path(temporary).unlink(missing_ok=True)


def ledger_row(
    *,
    draw_result: Draw,
    comparison: Comparison,
    draw_index: int,
    run_id: str,
    release: str,
    policy_sha256: str,
    evidence: str | None,
) -> dict[str, Any]:
    return {
        "ledger_id": str(
            uuid5(LEDGER_NAMESPACE, canonical_json([run_id, comparison.program_id]))
        ),
        "run_id": run_id,
        "release_id": release,
        "draw_index": draw_index,
        "program_id": comparison.program_id,
        "program_sha256": comparison.program_sha256,
        "status": comparison.status.value,
        "mismatch_count": len(comparison.mismatches),
        "mismatch_kinds": comparison.mismatch_kinds,
        "evidence": evidence,
        "sample_seed": draw_result.seed,
        "pool_sha256": draw_result.pool_sha256,
        "pool_size": len(draw_result.pool),
        "sample_size": draw_result.sample_size,
        "sample_kind": draw_result.sample_kind.value,
        "bound_p": str(BOUND_P),
        "draw_sha256": draw_result.draw_sha256,
        "differential_version": DIFFERENTIAL_VERSION,
        "tolerance_policy_sha256": policy_sha256,
    }


def write_ledger(path: Path, rows: list[dict[str, Any]]) -> None:
    import pyarrow as pa

    table = pa.table(
        {
            "ledger_id": pa.array(
                [UUID(row["ledger_id"]) for row in rows], type=pa.uuid()
            ),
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
            "evidence": [row["evidence"] for row in rows],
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
    path.parent.mkdir(parents=True, exist_ok=True)
    handle, temporary = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.tmp-")
    os.close(handle)
    try:
        pq.write_table(table, temporary)
        os.replace(temporary, path)
    finally:
        Path(temporary).unlink(missing_ok=True)


def run(args: argparse.Namespace) -> int:
    run_dir = Path(args.run_dir).resolve()
    manifest = json.loads((run_dir / "run.json").read_text(encoding="utf-8"))
    run_id = manifest["run_id"]
    output = (
        Path(args.output).resolve()
        if args.output
        else Path("runs/manual_verification/residual-sample") / run_id
    )
    policy = load_tolerance_policy(Path(args.tolerance_policy))
    policy_sha256 = manifest["tolerance_policy_sha256"]
    release = release_id(run_dir)

    pool = build_pool(run_dir)
    sample_kind = SampleKind(args.sample_kind)
    draw_result = draw(pool, args.sample_seed, sample_kind)
    sample_size = args.sample_size or draw_result.sample_size
    if sample_size != draw_result.sample_size:
        draw_result.sample_size = sample_size
        draw_result.programs = draw_result.programs[:sample_size]
        draw_result.sample_kind = SampleKind.SAMPLE
        drawn = [
            [program.program_id, program.program_sha256]
            for program in draw_result.programs
        ]
        draw_result.draw_sha256 = sha256_canonical(drawn)

    programs = read_normalized_programs(run_dir)
    cache_dir = Path(args.differential_cache) if args.differential_cache else None
    differential_dir = output / "differential"
    rows: list[dict[str, Any]] = []
    mismatches = 0
    selected = {program.program_id: program for program in draw_result.programs}
    draw_indexes = {
        program.program_id: index for index, program in enumerate(draw_result.programs)
    }
    program_parts = graph_program_parts(run_dir)
    parts = sorted({program_parts[program_id][0] for program_id in selected})
    for part in parts:
        grouped = graph_rows_by_program(part)
        for program_id, (nodes, relations, measurements) in grouped.items():
            program = selected.get(program_id)
            if program is None:
                continue
            report_path = differential_dir / f"{program.program_sha256}.json"
            comparison = differential_report(
                program=program,
                text=programs[program_id][1],
                graph_artifact_sha256=program_parts[program_id][1],
                nodes=nodes,
                relations=relations,
                measurements=measurements,
                policy=policy,
                report_path=report_path,
                cache_dir=cache_dir,
                policy_sha256=policy_sha256,
            )
            if comparison.status == ResidualStatus.MISMATCH:
                mismatches += 1
            rows.append(
                ledger_row(
                    draw_result=draw_result,
                    comparison=comparison,
                    draw_index=draw_indexes[program_id],
                    run_id=run_id,
                    release=release,
                    policy_sha256=policy_sha256,
                    evidence=str(report_path) if report_path.is_file() else None,
                )
            )
    missing = set(selected) - {row["program_id"] for row in rows}
    if missing:
        raise ValueError(f"{len(missing)} drawn programs have no 02c rows")
    rows.sort(key=lambda row: row["draw_index"])
    write_ledger(output / "residual-ledger.parquet", rows)
    write_json_atomic(
        output / "draw.json",
        {
            "run_dir": str(run_dir),
            "run_id": run_id,
            "release_id": release,
            "pool": "release"
            if release_table_path(run_dir) is not None
            else "accepted_graphs",
            "sample_seed": draw_result.seed,
            "pool_sha256": draw_result.pool_sha256,
            "pool_size": len(draw_result.pool),
            "sample_size": draw_result.sample_size,
            "sample_kind": draw_result.sample_kind.value,
            "draw_sha256": draw_result.draw_sha256,
            "output": str(output),
        },
    )
    print(f"run directory: {run_dir}")
    print(f"release id: {release}")
    print(f"pool: {len(draw_result.pool)} programs, sha256 {draw_result.pool_sha256}")
    print(
        f"draw: {draw_result.sample_size} programs, seed {draw_result.seed}, sha256 {draw_result.draw_sha256}"
    )
    print(f"status: {mismatches} mismatch(es) in {len(rows)} programs")
    print(f"ledger: {output / 'residual-ledger.parquet'}")
    return 1 if mismatches else 0


def differential_report(
    *,
    program: PoolProgram,
    text: str,
    graph_artifact_sha256: str,
    nodes: list[dict[str, Any]],
    relations: list[dict[str, Any]],
    measurements: list[dict[str, Any]],
    policy: TolerancePolicy,
    report_path: Path,
    cache_dir: Path | None,
    policy_sha256: str,
) -> Comparison:
    if cache_dir is not None:
        cache_path = (
            cache_dir
            / program.program_sha256
            / f"{DIFFERENTIAL_VERSION}-{graph_artifact_sha256}-{policy_sha256}.json"
        )
        if cache_path.is_file():
            document = json.loads(cache_path.read_text(encoding="utf-8"))
            if document.get("differential_version") != DIFFERENTIAL_VERSION:
                raise ValueError(
                    f"cached differential {cache_path} names "
                    f"{document.get('differential_version')}, want {DIFFERENTIAL_VERSION}"
                )
            if document.get("tolerance_policy_sha256") != policy_sha256:
                raise ValueError(
                    f"cached differential {cache_path} uses another tolerance policy"
                )
            write_json_atomic(report_path, document)
            return Comparison.model_validate(document)
    graph = load_graph_program(nodes, relations, measurements)
    compared: dict[str, int] = {}
    if graph is None:
        comparison = Comparison(
            program_id=program.program_id,
            program_sha256=program.program_sha256,
            tolerance_policy_sha256=policy_sha256,
            status=ResidualStatus.MISMATCH,
            mismatches=[
                Mismatch(
                    mismatch_kind="missing_final_state",
                    detail="no single final solid state",
                )
            ],
            compared=compared,
        )
    else:
        try:
            shape = execute_final_shape(text)
        except Exception as error:  # noqa: BLE001 - a failure is a row
            comparison = Comparison(
                program_id=program.program_id,
                program_sha256=program.program_sha256,
                tolerance_policy_sha256=policy_sha256,
                status=ResidualStatus.MISMATCH,
                mismatches=[
                    Mismatch(mismatch_kind="execution_failed", detail=str(error))
                ],
                compared=compared,
            )
        else:
            found = compare_program(shape, graph, policy, compared)
            comparison = Comparison(
                program_id=program.program_id,
                program_sha256=program.program_sha256,
                tolerance_policy_sha256=policy_sha256,
                status=ResidualStatus.MISMATCH if found else ResidualStatus.MATCH,
                mismatches=found,
                compared=compared,
            )
    write_json_atomic(report_path, comparison.model_dump(mode="json"))
    if cache_dir is not None:
        write_json_atomic(
            cache_dir
            / program.program_sha256
            / f"{DIFFERENTIAL_VERSION}-{graph_artifact_sha256}-{policy_sha256}.json",
            comparison.model_dump(mode="json"),
        )
    return comparison


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-dir", required=True, type=Path)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--sample-size", type=int)
    parser.add_argument("--sample-seed", default=DEFAULT_SEED)
    parser.add_argument(
        "--sample-kind",
        choices=[sample_kind.value for sample_kind in SampleKind],
        default="sample",
    )
    parser.add_argument("--tolerance-policy", default="generator/config/tolerance.yaml")
    parser.add_argument("--differential-cache", type=Path)
    return run(parser.parse_args())


if __name__ == "__main__":
    raise SystemExit(main())
