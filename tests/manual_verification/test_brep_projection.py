"""Tests for the BREP projection tool."""

from __future__ import annotations

import hashlib
import json
import sys
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq
import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

import brep_projection as projection

from cadqa_dataset_generator.contracts import S02aExtractCadqueryAstRequest
from cadqa_dataset_generator.s02a_extract_cadquery_ast import run as run_02a
from cadqa_dataset_generator.schemas import NORMALIZED_PROGRAM

BOX = (
    "import cadquery as cq\n"
    "\n"
    'wp1 = cq.Workplane("XY")\n'
    "wp2 = wp1.box(10, 20, 30)\n"
    "result = wp2\n"
)
REJECTED = "import os\n\nvalue = os.getcwd()\nresult = value\n"


def normalized_row(text: str) -> dict[str, str]:
    canonical = text if text.endswith("\n") else text + "\n"
    digest = hashlib.sha256(canonical.encode()).hexdigest()
    return {
        "program_id": f"cadqaprog:{digest}",
        "program_sha256": digest,
        "raw_program_sha256": digest,
        "normalization_version": "01d-v1",
        "canonical_text": canonical,
        "cadevolve_program_family_id": "family:0",
    }


def make_run(tmp_path: Path, texts: list[str]) -> Path:
    run_dir = tmp_path / "run"
    parts = run_dir / "01d-normalize-programs" / "parts"
    parts.mkdir(parents=True)
    rows = [normalized_row(text) for text in texts]
    normalized = parts / "shard-00-test.parquet"
    pq.write_table(pa.Table.from_pylist(rows, schema=NORMALIZED_PROGRAM), normalized)
    run_02a(
        S02aExtractCadqueryAstRequest(
            artifact_identity_sha256="a" * 64,
            generator_version="test",
            normalized_part_paths=[str(normalized)],
            output_directory=str(run_dir / "02a-extract-cadquery-ast"),
            shard_index=0,
        )
    )
    (run_dir / "run.json").write_text(
        json.dumps(
            {
                "run_id": "cadqarun:test",
                "run_number": 1,
                "implementation_scope": "p0",
                "component_versions": {"ocp": "7.8.0"},
                "policy_files": {},
            }
        )
    )
    return run_dir


def run_tool(run_dir: Path, output: Path) -> dict[str, Any]:
    assert projection.main(["--run-dir", str(run_dir), "--output", str(output)]) == 0
    return json.loads((output / "report.json").read_text())


def test_brep_projection_identical(tmp_path: Path) -> None:
    report = run_tool(make_run(tmp_path, [BOX]), tmp_path / "out")

    assert report["programs_compared"] == 1
    assert report["programs_failed"] == 0
    assert report["programs_skipped"] == 0
    assert report["first_difference"] is None
    assert report["programs"][0]["runtime_hash_identical"] is True
    for table in projection.SHAPE_DERIVED_TABLES:
        assert report["tables"][table]["status"] == "identical", table


def test_brep_projection_reports_a_difference(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    import cadquery as cq

    original = projection.read_brep

    def shifted(path: Path) -> Any:
        return original(path).translate(cq.Vector(5, 0, 0))

    monkeypatch.setattr(projection, "read_brep", shifted)
    report = run_tool(make_run(tmp_path, [BOX]), tmp_path / "out")

    assert report["programs_compared"] == 1
    assert report["first_difference"] is not None
    assert report["first_difference"]["table"] == "runtime_states.parquet"
    assert report["tables"]["runtime_states.parquet"]["status"] == "differs"
    assert report["programs"][0]["runtime_hash_identical"] is False


def test_brep_projection_skips_rejections(tmp_path: Path) -> None:
    report = run_tool(make_run(tmp_path, [REJECTED]), tmp_path / "out")

    assert report["programs_attempted"] == 1
    assert report["programs_compared"] == 0
    assert report["programs_skipped"] == 1
    assert report["programs"][0]["status"] == "skipped"


def test_brep_projection_output_schema(tmp_path: Path) -> None:
    report = run_tool(make_run(tmp_path, [BOX]), tmp_path / "out")

    for field in (
        "run_id",
        "run_number",
        "implementation_scope",
        "generator_versions",
        "programs_attempted",
        "programs_compared",
        "programs_failed",
        "programs_skipped",
        "tables",
        "brep",
        "first_difference",
    ):
        assert field in report
    for table in projection.EXECUTION_BOUND_TABLES:
        assert report["tables"][table]["status"] == "execution_bound"
    for field in ("raw_bytes", "zstd19_bytes", "write_ms", "read_ms"):
        assert field in report["brep"]
    assert (tmp_path / "out" / "brep").is_dir()
