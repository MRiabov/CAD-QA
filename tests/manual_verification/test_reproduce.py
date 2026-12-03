"""Tests for the reproduction CLI's inputs, summary, and defaults."""

from __future__ import annotations

import json
import sys
from pathlib import Path

import pyarrow as pa
import pyarrow.parquet as pq
import pytest
import yaml

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

import reproduce
import reproduce_pool


def test_load_smoke_pool_names_the_three_fixture_programs() -> None:
    pool = reproduce_pool.load_smoke_pool()

    assert len(pool.programs) == 3
    assert len({program.cadevolve_id for program in pool.programs}) == 3
    assert all(len(program.program_sha256) == 64 for program in pool.programs)


def test_write_smoke_inputs_replicates_the_end_to_end_seam(tmp_path: Path) -> None:
    pool = reproduce_pool.load_smoke_pool()
    inputs = reproduce_pool.write_smoke_inputs(pool, tmp_path / "inputs")

    table = pq.read_table(inputs.external_dataset)
    assert table.num_rows == 3
    assert table.column("source_id").to_pylist() == [
        program.cadevolve_id for program in pool.programs
    ]
    metadata = table.schema.metadata
    assert metadata[b"cadqa.cache_revision"] == pool.cache_revision.encode()

    selection = yaml.safe_load(inputs.selection_policy.read_text("utf-8"))
    assert selection == pool.selection_policy

    coverage = json.loads(inputs.coverage_fixtures.read_text("utf-8"))
    assert coverage["pool_row_count"] == 3
    assert [program["source_id"] for program in coverage["programs"]] == [
        program.cadevolve_id for program in pool.programs[1:]
    ]
    assert inputs.plan_seed == 7
    assert inputs.release_seed == 11


def test_pinned_pool_manifest_is_unique_and_complete() -> None:
    manifest = reproduce_pool.PoolManifest.model_validate_json(
        reproduce_pool.DEV_SAMPLE_POOL.read_text("utf-8")
    )

    assert len(manifest.rows) == 100
    assert len({row.cadevolve_id for row in manifest.rows}) == 100
    assert len({row.row_group for row in manifest.rows}) > 1
    assert manifest.hf_revision == reproduce_pool.CAD_EVOLVE_REVISION
    assert manifest.cache_revision == reproduce_pool.DEFAULT_CACHE_REVISION
    assert all(row.normalized_source_code_hash for row in manifest.rows)


def test_dev_sample_selection_requires_the_coverage_fixtures() -> None:
    policy = yaml.safe_load(reproduce_pool.DEV_SAMPLE_SELECTION.read_text("utf-8"))
    manifest = reproduce_pool.PoolManifest.model_validate_json(
        reproduce_pool.DEV_SAMPLE_POOL.read_text("utf-8")
    )
    pinned = {row.cadevolve_id for row in manifest.rows}

    assert policy["required_ids"]
    assert set(policy["required_ids"]).issubset(pinned)
    assert policy["active_count"] == 100
    assert policy["usable_floor"] == 50


def test_choose_split_prefers_test_then_the_largest_split(tmp_path: Path) -> None:
    asked = tmp_path / "asked.parquet"
    pq.write_table(pa.table({"split": ["train"]}), asked)
    assert reproduce.choose_split(asked, "validation") == "validation"

    with_test = tmp_path / "with-test.parquet"
    pq.write_table(pa.table({"split": ["train", "train", "test"]}), with_test)
    assert reproduce.choose_split(with_test, None) == "test"

    no_test = tmp_path / "no-test.parquet"
    pq.write_table(pa.table({"split": ["train", "validation", "validation"]}), no_test)
    assert reproduce.choose_split(no_test, None) == "validation"


def test_summarize_release_reads_the_table_and_manifest(tmp_path: Path) -> None:
    release_directory = tmp_path / "release" / "cadqarel:test"
    release_directory.mkdir(parents=True)
    pq.write_table(
        pa.table(
            {
                "task_id": ["a", "b", "c"],
                "split": ["train", "train", "test"],
                "answer_format": ["number", "integer", "number"],
                "task_reasoning_step_count": [1, 2, 2],
            }
        ),
        release_directory / "release.parquet",
    )
    (release_directory / "manifest.json").write_text(
        json.dumps(
            {
                "release_id": "cadqarel:test",
                "task_count": 3,
                "failure_count": 1,
            }
        ),
        encoding="utf-8",
    )

    summary = reproduce.summarize_release(release_directory / "release.parquet", None)

    assert summary.release_id == "cadqarel:test"
    assert summary.row_count == 3
    assert summary.distinct_task_count == 3
    assert summary.task_count == 3
    assert summary.failure_count == 1
    assert summary.split_counts == {"train": 2, "test": 1}
    assert summary.answer_format_counts == {"number": 2, "integer": 1}
    assert summary.task_reasoning_step_counts == {"1": 1, "2": 2}


def test_generator_run_command_carries_the_mode_and_cache_choice(
    tmp_path: Path,
) -> None:
    command = reproduce.generator_run_command(
        generator=tmp_path / "generator",
        runs_root=tmp_path / "runs",
        external_dataset=tmp_path / "pool.parquet",
        external_dataset_revision="sha256:test",
        selection_policy=tmp_path / "selection.yaml",
        coverage_fixtures=tmp_path / "coverage.json",
        cache_dir=None,
        plan_seed=7,
        release_seed=7,
        jobs=4,
        dev_sample=True,
    )

    assert "--dev-sample" in command
    assert "--no-cache" in command
    assert "--scope" in command
    assert command[command.index("--scope") + 1] == "p0"
    assert command[command.index("--jobs") + 1] == "4"


def test_parser_defaults_point_at_the_reproduction_root(
    tmp_path: Path,
) -> None:
    args = reproduce.parser().parse_args(["smoke", "--out", str(tmp_path / "smoke")])
    assert args.command == "smoke"
    assert args.out == tmp_path / "smoke"

    args = reproduce.parser().parse_args(["verify", "--release", "release.parquet"])
    assert args.command == "verify"


def test_evaluation_request_uses_the_built_generator(tmp_path: Path) -> None:
    args = reproduce.parser().parse_args(
        [
            "eval",
            "--release",
            str(tmp_path / "release.parquet"),
            "--provider",
            "scripted",
            "--out",
            str(tmp_path),
        ]
    )
    request = reproduce.evaluation_request_from_args(args, tmp_path / "generator")

    assert request.generator == tmp_path / "generator"
    assert request.output == tmp_path / "eval"
    assert request.provider is reproduce.Provider.SCRIPTED
    assert request.mode is reproduce.HarnessMode.NO_TOOLS


def test_evaluation_request_rejects_a_bad_provider() -> None:
    with pytest.raises(ValueError):
        reproduce.EvaluationRequest(
            release=Path("release.parquet"),
            prompt_only=Path("prompt-only.parquet"),
            output=Path("eval"),
            generator=Path("generator"),
            provider="local",
            mode="no_tools",
            trials=1,
        )
