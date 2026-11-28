"""Re-derive the shape-derived 02b tables from BREP and compare them.

The tool is the `O4` determinism and cost check in
``plans/nov-28/extraction-rerun-optimization.md``. It executes each selected
program exactly as ``02b`` does, exports every solid state to BREP, reads the
BREP back, and re-derives the shape-derived runtime tables with the worker's own
capture functions. It reports per-table equality; it is a measurement, not a
pass/fail check.
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import time
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq
import yaml

from cadqa_dataset_generator import s02b_execute_cadquery as stage
from cadqa_dataset_generator.canonicalization import (
    canonical_json,
    round_double,
    sha256_canonical,
)
from cadqa_dataset_generator.contracts import S02bExecuteCadqueryRequest
from cadqa_dataset_generator.s02b_pair_distances import capture_pair_distances
from cadqa_dataset_generator.s02b_point_probes import (
    bindable_state_ids,
    capture_point_probes,
)
from cadqa_dataset_generator.s02b_regions import capture_region, region_sign
from cadqa_dataset_generator.schemas import RUNTIME_TABLES

PROJECT_ROOT = Path(__file__).resolve().parents[2]
SCOPE_CONSTANTS_PATH = PROJECT_ROOT / "generator" / "config" / "scope-constants.yaml"
SHAPE_DERIVED_TABLES = (
    "runtime_states.parquet",
    "runtime_entities.parquet",
    "runtime_topology.parquet",
    "runtime_effects.parquet",
    "runtime_regions.parquet",
    "runtime_point_probes.parquet",
    "runtime_pair_distances.parquet",
)
EXECUTION_BOUND_TABLES = (
    "runtime_workplanes.parquet",
    "runtime_selectors.parquet",
    "runtime_profile_areas.parquet",
    "runtime_recordings.parquet",
)
COMPARED_TABLES = SHAPE_DERIVED_TABLES + ("runtime_program.parquet",)


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-dir", required=True, type=Path)
    parser.add_argument(
        "--limit",
        type=int,
        default=None,
        help="compare at most this many AST-accepted programs",
    )
    parser.add_argument(
        "--program-id",
        action="append",
        default=[],
        help="compare only this program; may be repeated",
    )
    parser.add_argument("--output", type=Path, default=None)
    return parser.parse_args(argv)


def read_rows(
    paths: list[Path], columns: list[str] | None = None
) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    for path in paths:
        table = pq.read_table(path, columns=columns)
        rows.extend(table.to_pylist())
    return rows


def load_programs(run_dir: Path) -> list[dict[str, Any]]:
    parts = sorted((run_dir / "01d-normalize-programs" / "parts").glob("*.parquet"))
    if not parts:
        raise SystemExit(f"no normalized program parts under {run_dir}")
    return read_rows(parts)


def load_ast(
    run_dir: Path, program_ids: set[str], ast_dir: Path
) -> dict[str, dict[str, Any]]:
    parts = sorted(
        (run_dir / "02a-extract-cadquery-ast" / "parts").glob("*/ast_program.parquet")
    )
    if not parts:
        raise SystemExit(f"no AST parts under {run_dir}")
    tables = [pq.read_table(path) for path in parts]
    combined = pa.concat_tables(tables)
    selected = combined.filter(
        pa.array([row["program_id"] in program_ids for row in combined.to_pylist()])
    )
    ast_dir.mkdir(parents=True, exist_ok=True)
    pq.write_table(selected, ast_dir / "ast_program.parquet")
    return {row["program_id"]: row for row in selected.to_pylist()}


def load_scope_constants(run_dir: Path) -> tuple[dict[str, Any], dict[str, Any]]:
    data = SCOPE_CONSTANTS_PATH.read_bytes()
    document = yaml.safe_load(data)
    constants = document["constants"]
    manifest = json.loads((run_dir / "run.json").read_text())
    recorded = manifest.get("policy_files", {}).get("scope_constants", {})
    import hashlib

    digest = hashlib.sha256(data).hexdigest()
    if (
        recorded.get("version") is not None
        and recorded["version"] != document["version"]
    ):
        print(
            f"warning: scope-constants version {document['version']} differs from the "
            f"run manifest's {recorded['version']}",
            file=sys.stderr,
        )
    if recorded.get("sha256") and recorded["sha256"] != digest:
        print(
            "warning: scope-constants file hash differs from the run manifest's",
            file=sys.stderr,
        )
    names = (
        "max_anchor_class_size",
        "probe_grid_mm",
        "probe_sampling_tolerance_mm",
        "probe_offset_limit_mm",
        "probe_attempt_limit",
    )
    values = {name: constants[name]["value"] for name in names}
    values["max_anchor_class_size"] = int(values["max_anchor_class_size"])
    values["probe_attempt_limit"] = int(values["probe_attempt_limit"])
    for name in names[1:4]:
        values[name] = float(values[name])
    recorded_values = {
        "version": document["version"],
        "sha256": digest,
        "values": values,
    }
    return values, recorded_values


def make_request(
    values: dict[str, Any], normalized_part: Path, ast_dir: Path, output_dir: Path
) -> S02bExecuteCadqueryRequest:
    return S02bExecuteCadqueryRequest(
        artifact_identity_sha256="0" * 64,
        generator_version="brep-projection-spike",
        normalized_part_path=str(normalized_part),
        ast_part_directory=str(ast_dir),
        output_directory=str(output_dir),
        max_anchor_class_size=values["max_anchor_class_size"],
        probe_grid_mm=values["probe_grid_mm"],
        probe_sampling_tolerance_mm=values["probe_sampling_tolerance_mm"],
        probe_offset_limit_mm=values["probe_offset_limit_mm"],
        probe_attempt_limit=values["probe_attempt_limit"],
    )


def read_brep(path: Path) -> Any:
    import cadquery as cq
    from OCP.BRep import BRep_Builder  # pyrefly: ignore[missing-module-attribute]
    from OCP.BRepTools import BRepTools  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopoDS import TopoDS_Shape  # pyrefly: ignore[missing-module-attribute]

    shape = TopoDS_Shape()
    builder = BRep_Builder()
    if not BRepTools.Read_s(shape, str(path), builder):
        raise ValueError(f"BRepTools.Read_s could not read {path}")
    return cq.Shape.cast(shape)


def zstd_size(path: Path) -> int | None:
    if shutil.which("zstd") is None:
        return None
    result = subprocess.run(
        ["zstd", "-q", "-19", "-c", str(path)],
        check=True,
        capture_output=True,
    )
    return len(result.stdout)


def export_state_breps(
    original_capture: Any, brep_dir: Path
) -> tuple[Any, dict[str, dict[str, Any]]]:
    captured: dict[str, dict[str, Any]] = {}

    def wrapped(
        program_id: str,
        program_sha256: str,
        state_id: str,
        operation_id: str,
        span: dict[str, int] | None,
        shape: Any,
    ) -> Any:
        result = original_capture(
            program_id, program_sha256, state_id, operation_id, span, shape
        )
        path = brep_dir / f"{len(captured):03d}.brep"
        started = time.perf_counter()
        shape.exportBrep(str(path))
        write_ms = (time.perf_counter() - started) * 1000.0
        captured[state_id] = {
            "path": path,
            "write_ms": write_ms,
            "operations": (operation_id, span),
        }
        return result

    return wrapped, captured


def state_operations(ast_row: dict[str, Any]) -> dict[str, dict[str, Any]]:
    document = json.loads(ast_row["ast_json"])
    operations = document["operations"]
    return {
        f"state:{operation['operation_id']}": operation
        for operation in operations
        if operation["is_state_producing"]
    }


def reproject(
    program: dict[str, Any],
    ast_row: dict[str, Any],
    request: S02bExecuteCadqueryRequest,
    rows: dict[str, list[dict[str, Any]]],
    captured: dict[str, dict[str, Any]],
) -> tuple[dict[str, list[dict[str, Any]]], dict[str, Any]]:
    program_id = program["program_id"]
    program_sha256 = program["program_sha256"]
    operations = {
        op["operation_id"]: op for op in json.loads(ast_row["ast_json"])["operations"]
    }
    state_ops = state_operations(ast_row)

    read_ms = 0.0
    shapes: dict[str, Any] = {}
    raw_bytes = 0
    compressed_bytes = 0
    for state_id, entry in captured.items():
        started = time.perf_counter()
        shapes[state_id] = read_brep(entry["path"])
        read_ms += (time.perf_counter() - started) * 1000.0
        raw_bytes += entry["path"].stat().st_size
        size = zstd_size(entry["path"])
        if size is not None:
            compressed_bytes += size

    states: list[dict[str, Any]] = []
    entities_by_state: dict[str, list[dict[str, Any]]] = {}
    lookup_by_state: dict[str, Any] = {}
    re_rows: dict[str, list[dict[str, Any]]] = {name: [] for name in RUNTIME_TABLES}
    for original_state in rows["runtime_states.parquet"]:
        state_id = original_state["state_id"]
        operation = state_ops[state_id]
        state_row, entity_rows, topology_rows, lookup = stage._state_shape_snapshot(
            program_id,
            program_sha256,
            state_id,
            operation["operation_id"],
            operation["source_span"],
            shapes[state_id],
        )
        states.append(state_row)
        entities_by_state[state_id] = entity_rows
        lookup_by_state[state_id] = lookup
        re_rows["runtime_states.parquet"].append(state_row)
        re_rows["runtime_entities.parquet"].extend(entity_rows)
        re_rows["runtime_topology.parquet"].extend(topology_rows)

    state_by_id = {row["state_id"]: row for row in states}

    def volume_of(state_id: str | None) -> float:
        return 0.0 if state_id is None else state_by_id[state_id]["volume"]

    for effect in rows["runtime_effects.parquet"]:
        before_state_id = effect["before_state_id"]
        re_rows["runtime_effects.parquet"].append(
            {
                "program_id": program_id,
                "program_sha256": program_sha256,
                "effect_id": effect["effect_id"],
                "operation_id": effect["operation_id"],
                "before_state_id": before_state_id,
                "after_state_id": effect["after_state_id"],
                "volume_change": (
                    round_double(
                        state_by_id[effect["after_state_id"]]["volume"]
                        - volume_of(before_state_id)
                    )
                    if before_state_id
                    else None
                ),
                "bbox_change": None,
                "topology_change": None,
            }
        )

    for effect in rows["runtime_effects.parquet"]:
        operation = operations[effect["operation_id"]]
        feature_kind = operation["feature_kind"]
        if feature_kind is None or region_sign(feature_kind) is None:
            continue
        before_state_id = effect["before_state_id"]
        region = capture_region(
            program_id=program_id,
            program_sha256=program_sha256,
            operation_id=operation["operation_id"],
            feature_kind=feature_kind,
            before_state_id=before_state_id,
            before_shape=shapes[before_state_id] if before_state_id else None,
            after_state_id=effect["after_state_id"],
            after_shape=shapes[effect["after_state_id"]],
        )
        if region is not None:
            re_rows["runtime_regions.parquet"].append(region)
    re_rows["runtime_regions.parquet"].sort(key=lambda row: row["region_id"])

    bindable = bindable_state_ids(request.implementation_scope, states)
    bboxes = {state_id: stage._bbox(shapes[state_id]) for state_id in shapes}
    for state_id, _shape, span in (
        (
            row["state_id"],
            shapes[row["state_id"]],
            state_ops[row["state_id"]]["source_span"],
        )
        for row in states
    ):
        if state_id not in bindable:
            continue
        re_rows["runtime_point_probes.parquet"].extend(
            capture_point_probes(
                program_id=program_id,
                program_sha256=program_sha256,
                state_id=state_id,
                shape=shapes[state_id],
                bbox=bboxes[state_id],
                span=span,
                grid_mm=request.probe_grid_mm,
                sampling_tolerance_mm=request.probe_sampling_tolerance_mm,
                offset_limit_mm=request.probe_offset_limit_mm,
                attempt_limit=request.probe_attempt_limit,
            )
        )

    for state_id in (row["state_id"] for row in states):
        if state_id not in bindable:
            continue
        re_rows["runtime_pair_distances.parquet"].extend(
            capture_pair_distances(
                program_id=program_id,
                program_sha256=program_sha256,
                state_id=state_id,
                state_bbox=bboxes[state_id],
                entities=entities_by_state[state_id],
                lookup=lookup_by_state[state_id],
                max_anchor_class_size=request.max_anchor_class_size,
            )
        )

    for name in RUNTIME_TABLES:
        if name in SHAPE_DERIVED_TABLES:
            continue
        re_rows[name] = rows[name]

    program_row = dict(rows["runtime_program.parquet"][0])
    executed_hash = program_row["runtime_extraction_result_sha256"]
    program_row["runtime_extraction_result_sha256"] = None
    re_rows["runtime_program.parquet"] = [program_row]
    re_hash = sha256_canonical(re_rows)

    stats = {
        "brep_raw_bytes": raw_bytes,
        "brep_zstd19_bytes": compressed_bytes,
        "state_write_ms": sum(entry["write_ms"] for entry in captured.values()),
        "state_read_ms": read_ms,
        "states": len(captured),
        "executed_runtime_hash": executed_hash,
        "re_projected_runtime_hash": re_hash,
        "runtime_hash_identical": executed_hash == re_hash,
    }
    return re_rows, stats


def first_difference(
    re_rows: list[dict[str, Any]],
    original_rows: list[dict[str, Any]],
) -> dict[str, Any] | None:
    for index in range(min(len(re_rows), len(original_rows))):
        left = canonical_json(re_rows[index])
        right = canonical_json(original_rows[index])
        if left == right:
            continue
        fields = set(re_rows[index]) | set(original_rows[index])
        for field in sorted(fields):
            if canonical_json(re_rows[index].get(field)) != canonical_json(
                original_rows[index].get(field)
            ):
                return {
                    "row_index": index,
                    "field": field,
                    "executed": original_rows[index].get(field),
                    "re_projected": re_rows[index].get(field),
                }
        return {
            "row_index": index,
            "field": None,
            "executed": None,
            "re_projected": None,
        }
    if len(re_rows) != len(original_rows):
        return {
            "row_index": min(len(re_rows), len(original_rows)),
            "field": "<row_count>",
            "executed": len(original_rows),
            "re_projected": len(re_rows),
        }
    return None


def compare_program(
    program: dict[str, Any],
    rows: dict[str, list[dict[str, Any]]],
    re_rows: dict[str, list[dict[str, Any]]],
) -> tuple[dict[str, str], dict[str, Any] | None]:
    statuses: dict[str, str] = {}
    first: dict[str, Any] | None = None
    for table in COMPARED_TABLES:
        if table == "runtime_program.parquet":
            left = [dict(row) for row in re_rows[table]]
            right = [dict(row) for row in rows[table]]
            for row in left + right:
                row["runtime_extraction_result_sha256"] = None
        else:
            left = re_rows[table]
            right = rows[table]
        if canonical_json(left) == canonical_json(right):
            statuses[table] = "identical"
            continue
        statuses[table] = "differs"
        if first is None:
            difference = first_difference(left, right)
            first = {
                "program_id": program["program_id"],
                "table": table,
                **(difference or {}),
            }
    return statuses, first


def run(args: argparse.Namespace) -> int:
    run_dir = args.run_dir.resolve()
    run_manifest = json.loads((run_dir / "run.json").read_text())
    run_id = run_manifest["run_id"]
    output = args.output or (
        PROJECT_ROOT / "runs" / "manual_verification" / "brep-projection" / run_id
    )
    output = output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    ast_dir = output / "ast"
    brep_root = output / "brep"

    programs = load_programs(run_dir)
    if args.program_id:
        wanted = set(args.program_id)
        programs = [program for program in programs if program["program_id"] in wanted]
    if args.limit is not None:
        programs = programs[: args.limit]
    program_ids = {program["program_id"] for program in programs}
    ast_rows = load_ast(run_dir, program_ids, ast_dir)
    values, scope_record = load_scope_constants(run_dir)

    selected = [
        program
        for program in programs
        if ast_rows.get(program["program_id"], {}).get("ast_status") == "success"
    ]
    print(
        f"run {run_id}: {len(selected)} AST-accepted programs of {len(programs)}; "
        f"output {output}"
    )

    table_status: dict[str, str] = {table: "identical" for table in COMPARED_TABLES}
    table_rows: dict[str, int] = {table: 0 for table in COMPARED_TABLES}
    first_difference_record: dict[str, Any] | None = None
    program_reports: list[dict[str, Any]] = [
        {
            "program_id": program["program_id"],
            "status": "skipped",
            "detail": f"ast: {ast_rows.get(program['program_id'], {}).get('ast_status', 'missing')}",
        }
        for program in programs
        if ast_rows.get(program["program_id"], {}).get("ast_status") != "success"
    ]
    totals = {
        "brep_raw_bytes": 0,
        "brep_zstd19_bytes": 0,
        "state_write_ms": 0.0,
        "state_read_ms": 0.0,
    }
    compared = 0
    skipped = len(programs) - len(selected)
    failed = 0

    for program in selected:
        sha = program["program_sha256"]
        brep_dir = brep_root / sha
        brep_dir.mkdir(parents=True, exist_ok=True)
        ast_row = ast_rows[program["program_id"]]
        request = make_request(values, output / "normalized.parquet", ast_dir, output)
        original_capture = stage._state_shape_snapshot
        wrapped, captured = export_state_breps(original_capture, brep_dir)
        stage._state_shape_snapshot = wrapped
        try:
            rows = stage.execute(program, ast_dir, request)
        except stage.RuntimeFailure as exc:
            skipped += 1
            program_reports.append(
                {
                    "program_id": program["program_id"],
                    "status": "skipped",
                    "detail": f"{exc.error_kind}: {exc.message}",
                }
            )
            stage._state_shape_snapshot = original_capture
            continue
        except Exception as exc:  # noqa: BLE001 - the tool records the failure
            failed += 1
            program_reports.append(
                {
                    "program_id": program["program_id"],
                    "status": "failed",
                    "detail": f"{type(exc).__name__}: {exc}",
                }
            )
            stage._state_shape_snapshot = original_capture
            continue
        finally:
            stage._state_shape_snapshot = original_capture

        try:
            re_rows, stats = reproject(program, ast_row, request, rows, captured)
        except Exception as exc:  # noqa: BLE001 - the tool records the failure
            failed += 1
            program_reports.append(
                {
                    "program_id": program["program_id"],
                    "status": "failed",
                    "detail": f"{type(exc).__name__}: {exc}",
                }
            )
            continue

        statuses, first = compare_program(program, rows, re_rows)
        compared += 1
        for table, status in statuses.items():
            if status == "differs":
                table_status[table] = "differs"
            table_rows[table] += len(rows[table])
        if first_difference_record is None and first is not None:
            first_difference_record = first
        for key in totals:
            totals[key] += stats[key]
        program_reports.append(
            {
                "program_id": program["program_id"],
                "status": "compared",
                "tables": statuses,
                "states": stats["states"],
                **stats,
            }
        )

    for table in EXECUTION_BOUND_TABLES:
        table_status[table] = "execution_bound"

    report = {
        "run_id": run_id,
        "run_number": run_manifest.get("run_number"),
        "implementation_scope": run_manifest.get("implementation_scope"),
        "generator_versions": run_manifest.get("component_versions"),
        "scope_constants": scope_record,
        "programs_attempted": len(programs),
        "programs_compared": compared,
        "programs_failed": failed,
        "programs_skipped": skipped,
        "tables": {
            table: {
                "status": table_status[table],
                "rows": table_rows.get(table),
            }
            for table in COMPARED_TABLES + EXECUTION_BOUND_TABLES
        },
        "brep": {
            "raw_bytes": totals["brep_raw_bytes"],
            "zstd19_bytes": totals["brep_zstd19_bytes"],
            "write_ms": round(totals["state_write_ms"], 3),
            "read_ms": round(totals["state_read_ms"], 3),
        },
        "first_difference": first_difference_record,
        "programs": program_reports,
    }
    report_path = output / "report.json"
    temporary = output / f".report.json.tmp-{os.getpid()}"
    temporary.write_text(json.dumps(report, indent=2, sort_keys=True))
    temporary.replace(report_path)
    print(f"wrote {report_path}")
    if first_difference_record is not None:
        print(
            f"first difference: {json.dumps(first_difference_record, sort_keys=True)}"
        )
    return 0


def main(argv: list[str] | None = None) -> int:
    return run(parse_args(argv))


if __name__ == "__main__":
    raise SystemExit(main())
