"""Tests for the residual sample tool: draw, identity, and the differential."""

from __future__ import annotations

import hashlib
import json
import sys
from pathlib import Path
from typing import Any
from uuid import uuid4

import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

import residual_sample as sample
from task_geometry import edge_fingerprint, face_fingerprint, vertex_fingerprint

REPO = Path(__file__).resolve().parents[2]
POLICY = sample.load_tolerance_policy(REPO / "generator" / "config" / "tolerance.yaml")

RELEASE_ID_WANT = (
    "cadqarel:6cfcaead5e485a749e24beb5f1cbcfe2d9bf7f522b3be5ff17a82eb2aee33aab"
)
EXTERNAL_MANIFEST: dict[str, Any] = {
    "manifest_version": 1,
    "created_at": "",
    "status": "complete",
    "cache_revision": "sha256:revision",
    "cache_uri": "/cache/cadevolve.parquet",
    "cache_schema_version": "cadevolve-parquet-v1",
    "selection_policy_version": 1,
    "seed": 7,
    "active_count": 3,
    "reserve_count": 1,
    "exclusions": {},
    "counts_by_tier": {},
    "counts_by_collection": {},
    "counts_by_family": {},
    "normalized_program_count": 3,
    "distinct_program_count": 3,
    "normalization_version": "cadqa-normalize-v1",
    "input_hash_summary": "input",
    "output_hash_summary": "output",
    "rejection_counts": {},
    "rejection_reasons": {},
}
RUN_MANIFEST: dict[str, Any] = {
    "run_id": "cadqarun:fixture",
    "generator_version": "cadqa-generator/0.1.0",
    "implementation_scope": "p0",
    "release_seed": 7,
    "policy_files": {
        "balance": {"version": 1, "sha256": "balance"},
        "prompts": {"version": "cadqa_prompt_v1", "sha256": "prompts"},
    },
}


def pool(size: int) -> list[sample.PoolProgram]:
    return [
        sample.PoolProgram(
            program_id=f"cadqaprog:{index:064x}",
            program_sha256=f"{index:064x}",
        )
        for index in range(size)
    ]


# test_residual_sample_draw_is_uniform_without_replacement
def test_residual_sample_draw_is_uniform_without_replacement() -> None:
    programs = pool(1000)
    draw = sample.draw(programs, "seed-a", sample.SampleKind.SAMPLE)

    assert draw.sample_size == 300
    assert len(draw.programs) == 300
    assert len({program.program_id for program in draw.programs}) == 300

    order = sorted(
        programs,
        key=lambda program: hashlib.sha256(
            ("seed-a" + program.program_id).encode("utf-8")
        ).hexdigest(),
    )
    assert [program.program_id for program in draw.programs] == [
        program.program_id for program in order[:300]
    ]

    pairs = sorted([program.program_id, program.program_sha256] for program in programs)
    assert draw.pool_sha256 == sample.sha256_canonical(pairs)
    drawn = [[program.program_id, program.program_sha256] for program in draw.programs]
    assert draw.draw_sha256 == sample.sha256_canonical(drawn)


# test_residual_sample_census_is_exact
def test_residual_sample_census_is_exact(tmp_path: Path) -> None:
    programs = pool(12)
    draw = sample.draw(programs, "seed-a", sample.SampleKind.CENSUS)

    assert draw.sample_kind == sample.SampleKind.CENSUS
    assert draw.sample_size == 12
    assert len(draw.programs) == 12
    assert {program.program_id for program in draw.programs} == {
        program.program_id for program in programs
    }

    rows = [
        sample.ledger_row(
            draw_result=draw,
            comparison=sample.Comparison(
                program_id=program.program_id,
                program_sha256=program.program_sha256,
                tolerance_policy_sha256="policy",
                status=sample.ResidualStatus.MATCH,
            ),
            draw_index=index,
            run_id="cadqarun:fixture",
            release="cadqarel:fixture",
            policy_sha256="policy",
            evidence=None,
        )
        for index, program in enumerate(draw.programs)
    ]
    path = tmp_path / "residual-ledger.parquet"
    sample.write_ledger(path, rows)

    import pyarrow.parquet as pq

    written = pq.read_table(path).to_pylist()
    assert len(written) == 12
    assert {row["sample_kind"] for row in written} == {"census"}
    assert {row["sample_size"] for row in written} == {12}
    assert {row["draw_index"] for row in written} == set(range(12))


# test_residual_sample_seed_cycle
def test_residual_sample_seed_cycle() -> None:
    programs = pool(100)
    first = sample.draw(programs, "seed-a", sample.SampleKind.SAMPLE)
    again = sample.draw(programs, "seed-a", sample.SampleKind.SAMPLE)
    other = sample.draw(programs, "seed-b", sample.SampleKind.SAMPLE)

    assert first.draw_sha256 == again.draw_sha256
    assert first.draw_sha256 != other.draw_sha256
    assert [p.program_id for p in first.programs] != [
        p.program_id for p in other.programs
    ]


# test_residual_sample_release_id_agrees_with_export
def test_residual_sample_release_id_agrees_with_export(tmp_path: Path) -> None:
    run_dir = tmp_path / "run0001"
    (run_dir / "01e-write-external-dataset-manifest").mkdir(parents=True)
    (run_dir / "run.json").write_text(json.dumps(RUN_MANIFEST), encoding="utf-8")
    (
        run_dir
        / "01e-write-external-dataset-manifest"
        / "external-dataset-manifest.json"
    ).write_text(json.dumps(EXTERNAL_MANIFEST), encoding="utf-8")

    # Pinned in release_id_fixture_test.go in the 05 package: the same inputs
    # produce the same id in both implementations.
    assert sample.release_id(run_dir) == RELEASE_ID_WANT


# test_residual_sample_pool_uses_the_current_release
def test_residual_sample_pool_uses_the_current_release(tmp_path: Path) -> None:
    import pyarrow as pa
    import pyarrow.parquet as pq

    run_dir = tmp_path / "run0001"
    all_programs = [f"cadqaprog:{index:064x}" for index in range(3)]
    normalized = run_dir / "01d-normalize-programs" / "parts"
    normalized.mkdir(parents=True)
    pq.write_table(
        pa.table(
            {
                "program_id": all_programs,
                "program_sha256": [program.split(":")[1] for program in all_programs],
                "canonical_text": ["result = None" for _ in all_programs],
            }
        ),
        normalized / "shard-00.parquet",
    )
    shard = run_dir / "02c-build-cad-graph" / "parts" / "shard-00"
    shard.mkdir(parents=True)
    pq.write_table(
        pa.table(
            {
                "program_id": all_programs,
                "graph_artifact_sha256": ["a" * 64 for _ in all_programs],
            }
        ),
        shard / "completeness.parquet",
    )

    assert sample.release_table_path(run_dir) is None
    assert [
        program.program_id for program in sample.build_pool(run_dir)
    ] == all_programs

    release_dir = run_dir / "release" / "cadqarel:fixture"
    release_dir.mkdir(parents=True)
    pq.write_table(
        pa.table({"program_id": all_programs[:2]}), release_dir / "release.parquet"
    )
    (run_dir / "release" / "current").symlink_to("cadqarel:fixture")

    assert sample.release_table_path(run_dir) == (
        run_dir / "release" / "current" / "release.parquet"
    )
    assert [program.program_id for program in sample.build_pool(run_dir)] == (
        all_programs[:2]
    )


# test_residual_sample_differential_version
def test_residual_sample_differential_version(tmp_path: Path) -> None:
    program = pool(1)[0]
    cache_dir = tmp_path / "cache"
    graph_sha = "a" * 64
    cache_path = (
        cache_dir
        / program.program_sha256
        / f"{sample.DIFFERENTIAL_VERSION}-{graph_sha}-policy.json"
    )
    cache_path.parent.mkdir(parents=True)
    cache_path.write_text(
        json.dumps(
            {
                "program_id": program.program_id,
                "program_sha256": program.program_sha256,
                "differential_version": "cadqa-graph-differential-v0",
                "tolerance_policy_sha256": "policy",
                "status": "match",
                "mismatches": [],
                "compared": {},
            }
        ),
        encoding="utf-8",
    )

    with pytest.raises(ValueError, match="cadqa-graph-differential-v0"):
        sample.differential_report(
            program=program,
            text="",
            graph_artifact_sha256=graph_sha,
            nodes=[],
            relations=[],
            measurements=[],
            policy=POLICY,
            report_path=tmp_path / "report.json",
            cache_dir=cache_dir,
            policy_sha256="policy",
        )

    # A rebuilt graph must not reuse the previous graph's report. The second
    # call misses the cache, executes the empty program, records
    # execution_failed, and writes a distinct cache entry.
    comparison = sample.differential_report(
        program=program,
        text="result = None",
        graph_artifact_sha256="b" * 64,
        nodes=[],
        relations=[],
        measurements=[],
        policy=POLICY,
        report_path=tmp_path / "report-b.json",
        cache_dir=cache_dir,
        policy_sha256="policy",
    )
    assert comparison.status == sample.ResidualStatus.MISMATCH
    assert {mismatch.mismatch_kind for mismatch in comparison.mismatches} == {
        "missing_final_state"
    }
    assert (
        cache_dir
        / program.program_sha256
        / f"{sample.DIFFERENTIAL_VERSION}-{'b' * 64}-policy.json"
    ).is_file()


def graph_for_shape(shape: Any) -> sample.GraphProgram:
    state_id = uuid4()
    faces = {face_fingerprint(face): uuid4() for face in shape.Faces()}
    vertices = {vertex_fingerprint(vertex): uuid4() for vertex in shape.Vertices()}
    edges = {edge_fingerprint(edge): uuid4() for edge in shape.Edges()}
    measurements: dict[Any, dict[str, dict[str, Any]]] = {}

    def put(entity_node: Any, measurement_kind: str, value: dict[str, Any]) -> None:
        measurements.setdefault(entity_node, {})[measurement_kind] = value

    def point_tuple(point: Any) -> dict[str, Any]:
        return {"x": point.x, "y": point.y, "z": point.z}

    def bbox(shape_or_entity: Any) -> dict[str, Any]:
        box = shape_or_entity.BoundingBox()
        return {
            "min": {"x": box.xmin, "y": box.ymin, "z": box.zmin},
            "max": {"x": box.xmax, "y": box.ymax, "z": box.zmax},
        }

    state = sample.kernel_state(shape)
    put(state_id, "volume", {"kind": "scalar", "scalar": state["volume"]})
    put(state_id, "bounding_box", {"kind": "bounding_box", "bounding_box": bbox(shape)})
    put(state_id, "centroid", {"kind": "point", "point": point_tuple(shape.Center())})
    for measurement_kind in ("face_count", "edge_count", "vertex_count"):
        put(
            state_id,
            measurement_kind,
            {"kind": "integer", "integer": state[measurement_kind]},
        )

    for fingerprint, face in ((face_fingerprint(f), f) for f in shape.Faces()):
        entity_node = faces[fingerprint]
        put(entity_node, "area", {"kind": "scalar", "scalar": face.Area()})
        put(
            entity_node,
            "centroid",
            {"kind": "point", "point": point_tuple(face.Center())},
        )
    for edge in shape.Edges():
        entity_node = edges[edge_fingerprint(edge)]
        put(entity_node, "length", {"kind": "scalar", "scalar": edge.Length()})
        put(
            entity_node,
            "centroid",
            {"kind": "point", "point": point_tuple(edge.Center())},
        )
    for fingerprint, vertex in ((vertex_fingerprint(v), v) for v in shape.Vertices()):
        put(
            vertices[fingerprint],
            "centroid",
            {"kind": "point", "point": point_tuple(vertex.Center())},
        )

    has_edge = {
        (faces[face_fingerprint(face)], edges[edge_fingerprint(edge)])
        for face in shape.Faces()
        for edge in face.Edges()
    }
    has_vertex = {
        (edges[edge_fingerprint(edge)], vertices[vertex_fingerprint(vertex)])
        for edge in shape.Edges()
        for vertex in edge.Vertices()
    }
    return sample.GraphProgram(
        final_state_id=state_id,
        faces=faces,
        edges=edges,
        vertices=vertices,
        measurements=measurements,
        has_edge=has_edge,
        has_vertex=has_vertex,
    )


# test_residual_sample_mismatch_names_kinds
def test_residual_sample_mismatch_names_kinds(tmp_path: Path) -> None:
    import cadquery as cq

    shape: Any = cq.Workplane("XY").box(10, 20, 30).val()
    graph = graph_for_shape(shape)

    compared: dict[str, int] = {}
    assert sample.compare_program(shape, graph, POLICY, compared) == []
    assert compared["face_area"] == len(shape.Faces())

    face_node = next(iter(graph.faces.values()))
    del graph.measurements[face_node]["centroid"]
    graph.edges["f" * 64] = uuid4()

    mismatches = sample.compare_program(shape, graph, POLICY, {})
    mismatch_kinds = {mismatch.mismatch_kind for mismatch in mismatches}
    assert "missing_face_centroid" in mismatch_kinds
    assert "orphan_edge" in mismatch_kinds

    comparison = sample.Comparison(
        program_id="cadqaprog:" + "0" * 64,
        program_sha256="0" * 64,
        tolerance_policy_sha256="policy",
        status=sample.ResidualStatus.MISMATCH,
        mismatches=mismatches,
        compared={},
    )
    assert "missing_face_centroid" in comparison.mismatch_kinds
    assert "orphan_edge" in comparison.mismatch_kinds
