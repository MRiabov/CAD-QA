"""Tests for the construction-yield report tool.

The contract is ``docs/dataset/implementation/devtools/yield-report.md`` section
7. The tests use synthetic definition, failure, plan, and graph rows; they never
run ``03b``.
"""

from __future__ import annotations

import hashlib
import json
import sys
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from yield_report import build_report, draw, main

RUN_ID = "cadqarun:test"


def write_json(path: Path, document: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(document) + "\n", encoding="utf-8")


def write_parquet(path: Path, rows: list[dict[str, Any]], schema: pa.Schema) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    pq.write_table(pa.Table.from_pylist(rows, schema=schema), path)


def program_graph_schema() -> pa.Schema:
    program = pa.struct(
        [
            ("program_sha256", pa.string()),
            ("normalization_version", pa.string()),
            ("extractor_version", pa.string()),
            ("runtime_extraction_result_sha256", pa.string()),
            ("graph_identity_sha256", pa.string()),
        ]
    )
    return pa.schema(
        [
            ("node_type", pa.string()),
            ("attributes", pa.struct([("cadquery_program", program)])),
        ]
    )


def make_run(
    root: Path,
    programs: list[tuple[str, str]],
    definitions: list[dict[str, Any]],
    failures: list[dict[str, Any]] | None = None,
    ledger: dict[str, Any] | None = None,
    plan_version: int = 3,
) -> Path:
    """Write one synthetic accepted-graph run."""

    run_dir = root / "run0001"
    write_json(
        run_dir / "run.json",
        {
            "run_id": RUN_ID,
            "implementation_scope": "p0",
            "component_versions": {"constructor": "03b-m3-v1"},
            "policy_files": {"scope_constants": {"version": 4, "sha256": "scope-sha"}},
        },
    )
    write_parquet(
        run_dir / "01d-normalize-programs" / "parts" / "shard-00.parquet",
        [
            {"program_sha256": sha, "cadevolve_program_family_id": family}
            for sha, family in programs
        ],
        pa.schema(
            [
                ("program_sha256", pa.string()),
                ("cadevolve_program_family_id", pa.string()),
            ]
        ),
    )
    nodes: list[dict[str, Any]] = []
    for sha, _family in programs:
        nodes.append(
            {
                "node_type": "cadquery_program",
                "attributes": {
                    "cadquery_program": {
                        "program_sha256": sha,
                        "normalization_version": "v1",
                        "extractor_version": "5",
                        "runtime_extraction_result_sha256": "runtime",
                        "graph_identity_sha256": "graph-" + sha,
                    }
                },
            }
        )
    nodes.append({"node_type": "solid_state", "attributes": None})
    write_parquet(
        run_dir / "02c-build-cad-graph" / "parts" / "shard-00" / "nodes.parquet",
        nodes,
        program_graph_schema(),
    )
    write_parquet(
        run_dir / "03a-allocate-task-quotas" / "parts" / "shard-00.parquet",
        [{"plan_version": plan_version}],
        pa.schema([("plan_version", pa.int64())]),
    )
    definition_schema = pa.schema(
        [
            ("task_id", pa.string()),
            ("program_sha256", pa.string()),
            ("cadevolve_program_family_id", pa.string()),
            ("task_reasoning_step_count", pa.int64()),
            (
                "provenance",
                pa.struct(
                    [
                        ("plan_version", pa.int64()),
                        ("constructor_version", pa.string()),
                    ]
                ),
            ),
        ]
    )
    write_parquet(
        run_dir / "03b-construct-task-definitions" / "parts" / "shard-00.parquet",
        definitions,
        definition_schema,
    )
    failure_schema = pa.schema(
        [
            ("program_id", pa.string()),
            ("reason_code", pa.string()),
            ("occurrence_count", pa.int64()),
        ]
    )
    write_parquet(
        run_dir / "03b-construct-task-definitions" / "failures" / "shard-00.parquet",
        failures or [],
        failure_schema,
    )
    if ledger is not None:
        write_json(run_dir / "03b-construct-task-definitions" / "deficits.json", ledger)
    return run_dir


def definition(
    task_id: str, sha: str, family: str, plan_version: int = 3, step: int = 2
) -> dict[str, Any]:
    return {
        "task_id": task_id,
        "program_sha256": sha,
        "cadevolve_program_family_id": family,
        "task_reasoning_step_count": step,
        "provenance": {
            "plan_version": plan_version,
            "constructor_version": "03b-m3-v1",
        },
    }


def sha(label: str) -> str:
    return hashlib.sha256(label.encode("utf-8")).hexdigest()


def test_yield_report_draw(tmp_path: Path) -> None:
    programs = [(sha(f"program-{index}"), "family-a") for index in range(60)]
    run_dir = make_run(tmp_path, programs, [])
    report = build_report(run_dir, 50, "cadqa-yield-v1", allow_small_sample=False)
    assert report.sample_size == 50
    assert report.pool_size == 60
    assert report.sample_kind == "sample"
    drawn = [row.program_sha256 for row in report.program_yield]
    assert len(drawn) == len(set(drawn)) == 50
    assert drawn == draw(sorted(sha for sha, _family in programs), "cadqa-yield-v1", 50)
    again = build_report(run_dir, 50, "cadqa-yield-v1", allow_small_sample=False)
    assert [row.program_sha256 for row in again.program_yield] == drawn


def test_yield_report_counts(tmp_path: Path) -> None:
    programs = [(sha("one"), "family-a"), (sha("two"), "family-a")]
    definitions = [
        definition("task-1", sha("one"), "family-a"),
        definition("task-2", sha("one"), "family-a"),
        definition("task-3", sha("two"), "family-a"),
    ]
    ledger = {
        "plan_version": 3,
        "update_sequence": 1,
        "entries": [
            {
                "quota_target": {
                    "task_reasoning_step_count": 2,
                    "quota_dimension": "target_category",
                    "dimension_value": "face",
                },
                "cadevolve_program_family_id": "family-a",
                "attempt_count": 6,
            }
        ],
    }
    run_dir = make_run(tmp_path, programs, definitions, ledger=ledger)
    report = build_report(run_dir, 50, "cadqa-yield-v1", allow_small_sample=True)
    assert report.totals.accepted_definitions == 3
    assert report.totals.programs_attempted == 2
    assert report.totals.yield_per_program == 1.5
    assert report.totals.attempts_per_accepted_task == 2.0
    groups = {
        (row.cadevolve_program_family_id, row.task_reasoning_step_count): row
        for row in report.group_yield
    }
    group = groups[("family-a", 2)]
    assert group.accepted_definitions == 3
    assert group.programs_attempted == 2
    assert group.attempt_count == 6


def test_yield_report_plan_version_filter(tmp_path: Path) -> None:
    programs = [(sha("one"), "family-a")]
    definitions = [
        definition("task-old", sha("one"), "family-a", plan_version=2),
        definition("task-new", sha("one"), "family-a", plan_version=3),
    ]
    run_dir = make_run(tmp_path, programs, definitions, plan_version=3)
    report = build_report(run_dir, 50, "cadqa-yield-v1", allow_small_sample=True)
    assert report.plan_version == 3
    assert report.totals.accepted_definitions == 1
    assert report.program_yield[0].accepted_definitions == 1


def test_yield_report_budget_exhaustion(tmp_path: Path) -> None:
    programs = [(sha("one"), "family-a")]
    definitions = [definition("task-1", sha("one"), "family-a")]
    ledger = {
        "plan_version": 3,
        "update_sequence": 1,
        "entries": [
            {
                "quota_target": {
                    "task_reasoning_step_count": 2,
                    "quota_dimension": "target_category",
                    "dimension_value": "face",
                },
                "cadevolve_program_family_id": "family-a",
                "attempt_count": 4,
                "allocation_detail": "construction_budget",
            }
        ],
    }
    run_dir = make_run(tmp_path, programs, definitions, ledger=ledger)
    report = build_report(run_dir, 50, "cadqa-yield-v1", allow_small_sample=True)
    assert report.program_yield[0].budget_exhausted is True


def test_yield_report_sample_size(tmp_path: Path) -> None:
    programs = [(sha(f"program-{index}"), "family-a") for index in range(40)]
    run_dir = make_run(tmp_path, programs, [])
    output = tmp_path / "report.json"
    code = main(
        [
            "--run-dir",
            str(run_dir),
            "--sample-size",
            "50",
            "--output",
            str(output),
        ]
    )
    assert code != 0
    assert not output.exists()
