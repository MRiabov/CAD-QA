"""Measure construction yield for one accepted-graph run.

The report answers the capacity question directly: on a 50–100-program draw of
real accepted graphs, how many distinct task definitions does one construction
pass over one program produce, and how many construction attempts does one
accepted definition cost?

The contract is ``docs/dataset/implementation/devtools/yield-report.md``; the
report schema is ``docs/dataset/implementation/scope-constants.md`` section 5.
The tool is read-only over the run and writes one control document. It is a
manual-verification devtool; the generator never imports it.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
import tempfile
from enum import StrEnum
from pathlib import Path
from typing import Any

import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field

SCHEMA_VERSION = "cadqa-yield-report-v1"
DEFAULT_SAMPLE_SEED = "cadqa-yield-v1"
MIN_SAMPLE_SIZE = 50
MAX_SAMPLE_SIZE = 100


class SampleKind(StrEnum):
    SAMPLE = "sample"
    CENSUS = "census"


class ProgramYield(BaseModel):
    """One sampled program's accepted definitions and attempts."""

    model_config = ConfigDict(extra="forbid")

    program_id: str = Field(min_length=1)
    program_sha256: str = Field(min_length=1)
    accepted_definitions: int = Field(ge=0)
    attempt_count: int = Field(ge=0)
    budget_exhausted: bool
    rejection_counts: dict[str, int] = Field(default_factory=dict)


class GroupYield(BaseModel):
    """One family and task reasoning step count."""

    model_config = ConfigDict(extra="forbid")

    cadevolve_program_family_id: str = Field(min_length=1)
    task_reasoning_step_count: int = Field(ge=1)
    accepted_definitions: int = Field(ge=0)
    programs_attempted: int = Field(ge=0)
    attempt_count: int = Field(ge=0)


class Totals(BaseModel):
    """The sample-level counts and the two ratios the report answers."""

    model_config = ConfigDict(extra="forbid")

    accepted_definitions: int = Field(ge=0)
    programs_attempted: int = Field(ge=0)
    attempt_count: int = Field(ge=0)
    yield_per_program: float | None
    attempts_per_accepted_task: float | None


class YieldReport(BaseModel):
    """The ``report.json`` document."""

    model_config = ConfigDict(extra="forbid")

    schema_version: str = Field(min_length=1)
    run_id: str = Field(min_length=1)
    plan_version: int = Field(ge=1)
    constructor_version: str = Field(min_length=1)
    scope_constants_sha256: str = Field(min_length=1)
    sample_seed: str = Field(min_length=1)
    pool_sha256: str = Field(min_length=1)
    pool_size: int = Field(ge=0)
    sample_size: int = Field(ge=0)
    sample_kind: SampleKind
    program_yield: list[ProgramYield]
    group_yield: list[GroupYield]
    totals: Totals


# ---------------------------------------------------------------------------
# Reading the run


def read_json(path: Path) -> dict[str, Any]:
    return json.loads(path.read_text(encoding="utf-8"))


def parquet_parts(directory: Path) -> list[Path]:
    if not directory.is_dir():
        return []
    return sorted(directory.glob("*.parquet"))


def read_table(
    directory: Path, columns: list[str] | None = None
) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    for part in parquet_parts(directory):
        rows.extend(pq.read_table(part, columns=columns).to_pylist())
    return rows


def read_plan(run_dir: Path) -> dict[str, Any]:
    rows = read_table(run_dir / "03a-allocate-task-quotas" / "parts")
    if not rows:
        raise SystemExit(f"no 03a plan rows in {run_dir}")
    return max(rows, key=lambda row: int(row.get("plan_version") or 0))


def read_program_families(run_dir: Path) -> dict[str, str]:
    """Map program_sha256 to family from the normalized-program table."""

    families: dict[str, str] = {}
    for row in read_table(
        run_dir / "01d-normalize-programs" / "parts",
        columns=["program_sha256", "cadevolve_program_family_id"],
    ):
        sha = row.get("program_sha256")
        family = row.get("cadevolve_program_family_id")
        if sha and family:
            families[sha] = family
    return families


def read_accepted_graphs(run_dir: Path) -> dict[str, str]:
    """Return program_sha256 -> program_id for the run's accepted graphs.

    ``02c`` writes one part directory per journal shard; the CadQuery program
    entity carries the accepted program identity. A program with no accepted graph
    is not in this set, which is exactly the draw's pool.
    """

    graphs: dict[str, str] = {}
    parts_root = run_dir / "02c-build-cad-graph" / "parts"
    if not parts_root.is_dir():
        return graphs
    for part in sorted(parts_root.iterdir()):
        nodes = part / "nodes.parquet"
        if not nodes.is_file():
            continue
        table = pq.read_table(
            nodes, columns=["node_type", "attributes.cadquery_program"]
        )
        for row in table.to_pylist():
            program = row.get("cadquery_program")
            if not program:
                continue
            sha = program.get("program_sha256")
            if sha:
                graphs[sha] = "cadqaprog:" + sha
    return graphs


def read_definitions(run_dir: Path) -> list[dict[str, Any]]:
    return read_table(run_dir / "03b-construct-task-definitions" / "parts")


def read_failures(run_dir: Path) -> list[dict[str, Any]]:
    return read_table(run_dir / "03b-construct-task-definitions" / "failures")


def read_ledger(run_dir: Path) -> dict[str, Any] | None:
    """Read the deficit ledger when a pipeline stage wrote one.

    ``03c`` owns the ledger; until it lands, a run may carry none and the tool
    derives attempt counts from the failure parts and the accepted definitions.
    """

    for candidate in (
        run_dir / "03c-resolve-deficits" / "deficits.json",
        run_dir / "03b-construct-task-definitions" / "deficits.json",
    ):
        if candidate.is_file():
            return read_json(candidate)
    return None


# ---------------------------------------------------------------------------
# Draw and counting


def order_key(seed: str, program_sha256: str) -> str:
    return hashlib.sha256((seed + program_sha256).encode("utf-8")).hexdigest()


def draw(pool: list[str], seed: str, size: int) -> list[str]:
    ordered = sorted(pool, key=lambda sha: order_key(seed, sha))
    return ordered[:size]


def pool_sha256(graphs: dict[str, str]) -> str:
    pairs = sorted([program_id, sha] for sha, program_id in graphs.items())
    payload = json.dumps(pairs, separators=(",", ":"), ensure_ascii=False).encode(
        "utf-8"
    )
    return hashlib.sha256(payload).hexdigest()


def accepted_by_program(
    definitions: list[dict[str, Any]], sample: set[str], plan_version: int
) -> dict[str, dict[str, Any]]:
    """Count distinct accepted task ids per sampled program at the plan version."""

    counted: dict[str, dict[str, Any]] = {}
    for definition in definitions:
        sha = definition.get("program_sha256")
        if sha not in sample:
            continue
        provenance = definition.get("provenance") or {}
        if int(provenance.get("plan_version") or 0) != plan_version:
            continue
        entry = counted.setdefault(
            sha,
            {
                "task_ids": set(),
                "family": definition.get("cadevolve_program_family_id"),
                "constructor_version": provenance.get("constructor_version"),
                "steps": set(),
                "by_step": {},
            },
        )
        task_id = definition.get("task_id")
        if task_id in entry["task_ids"]:
            continue
        entry["task_ids"].add(task_id)
        step = int(definition.get("task_reasoning_step_count") or 0)
        if step > 0:
            entry["steps"].add(step)
            entry["by_step"][step] = entry["by_step"].get(step, 0) + 1
    return counted


def rejections_by_program(
    failures: list[dict[str, Any]], sample: set[str]
) -> dict[str, dict[str, int]]:
    counts: dict[str, dict[str, int]] = {}
    for failure in failures:
        program_id = failure.get("program_id")
        if not isinstance(program_id, str) or not program_id.startswith("cadqaprog:"):
            continue
        sha = program_id.removeprefix("cadqaprog:")
        if sha not in sample:
            continue
        reason = failure.get("reason_code") or "unknown"
        occurrences = int(failure.get("occurrence_count") or 0)
        by_reason = counts.setdefault(sha, {})
        by_reason[reason] = by_reason.get(reason, 0) + occurrences
    return counts


def ledger_groups(
    ledger: dict[str, Any] | None,
) -> tuple[dict[tuple[str, int], int], set[tuple[str, int]]]:
    """Return attempt counts and budget-exhausted groups from the ledger."""

    attempts: dict[tuple[str, int], int] = {}
    exhausted: set[tuple[str, int]] = set()
    if not ledger:
        return attempts, exhausted
    for entry in ledger.get("entries") or []:
        family = entry.get("cadevolve_program_family_id")
        quota = entry.get("quota_target") or {}
        step = int(quota.get("task_reasoning_step_count") or 0)
        if not family or step <= 0:
            continue
        key = (str(family), step)
        attempts[key] = attempts.get(key, 0) + int(entry.get("attempt_count") or 0)
        if entry.get("allocation_detail") == "construction_budget":
            exhausted.add(key)
    return attempts, exhausted


def build_report(
    run_dir: Path,
    sample_size: int,
    sample_seed: str,
    allow_small_sample: bool,
) -> YieldReport:
    manifest = read_json(run_dir / "run.json")
    plan = read_plan(run_dir)
    plan_version = int(plan.get("plan_version") or 0)
    if plan_version < 1:
        raise SystemExit("the plan has no plan_version")

    graphs = read_accepted_graphs(run_dir)
    if not graphs:
        raise SystemExit(f"no accepted graphs in {run_dir}")
    pool_size = len(graphs)
    size = min(sample_size, pool_size)
    if size < MIN_SAMPLE_SIZE and not allow_small_sample:
        raise SystemExit(
            f"sample_size {size} is below {MIN_SAMPLE_SIZE}; pass --allow-small-sample for a dry run"
        )
    if (
        size > MAX_SAMPLE_SIZE
        and not allow_small_sample
        and sample_size > MAX_SAMPLE_SIZE
    ):
        raise SystemExit(
            f"sample_size must be between {MIN_SAMPLE_SIZE} and {MAX_SAMPLE_SIZE}"
        )

    sample = draw(sorted(graphs), sample_seed, size)
    sample_set = set(sample)
    sample_kind = SampleKind.CENSUS if size == pool_size else SampleKind.SAMPLE

    definitions = read_definitions(run_dir)
    counted = accepted_by_program(definitions, sample_set, plan_version)
    rejections = rejections_by_program(read_failures(run_dir), sample_set)
    ledger = read_ledger(run_dir)
    ledger_attempts, ledger_exhausted = ledger_groups(ledger)

    families = read_program_families(run_dir)
    constructor_version = str(
        manifest.get("component_versions", {}).get("constructor") or ""
    )
    scope_constants_sha256 = str(
        (manifest.get("policy_files") or {}).get("scope_constants", {}).get("sha256")
        or ""
    )
    for entry in counted.values():
        if entry.get("constructor_version"):
            constructor_version = str(entry["constructor_version"])
            break

    program_rows: list[ProgramYield] = []
    accepted_total = 0
    attempt_total = 0
    for sha in sample:
        entry = counted.get(sha, {})
        accepted = len(entry.get("task_ids", set()))
        rejection_counts = rejections.get(sha, {})
        rejected = sum(rejection_counts.values())
        attempts = accepted + rejected
        family = entry.get("family") or families.get(sha)
        exhausted = False
        if family:
            for family_key, _step in ledger_exhausted:
                if family_key == family:
                    exhausted = True
        program_rows.append(
            ProgramYield(
                program_id=graphs[sha],
                program_sha256=sha,
                accepted_definitions=accepted,
                attempt_count=attempts,
                budget_exhausted=exhausted,
                rejection_counts=rejection_counts,
            )
        )
        accepted_total += accepted
        attempt_total += attempts

    used_ledger = bool(ledger_attempts)
    if used_ledger:
        attempt_total = sum(ledger_attempts.values())

    group_accepted: dict[tuple[str, int], int] = {}
    for sha, entry in counted.items():
        family = entry.get("family") or families.get(sha)
        if not family:
            continue
        for step, accepted in entry.get("by_step", {}).items():
            key = (str(family), int(step))
            group_accepted[key] = group_accepted.get(key, 0) + accepted

    programs_per_family: dict[str, int] = {}
    for sha in sample:
        family = families.get(sha)
        if family:
            programs_per_family[family] = programs_per_family.get(family, 0) + 1

    group_rows: list[GroupYield] = []
    for key in sorted(group_accepted):
        family, step = key
        attempts = (
            ledger_attempts.get(key, group_accepted[key])
            if used_ledger
            else group_accepted[key]
        )
        group_rows.append(
            GroupYield(
                cadevolve_program_family_id=family,
                task_reasoning_step_count=step,
                accepted_definitions=group_accepted[key],
                programs_attempted=programs_per_family.get(family, 0),
                attempt_count=attempts,
            )
        )

    totals = Totals(
        accepted_definitions=accepted_total,
        programs_attempted=len(sample),
        attempt_count=attempt_total,
        yield_per_program=accepted_total / len(sample) if sample else None,
        attempts_per_accepted_task=(
            attempt_total / accepted_total if accepted_total else None
        ),
    )
    return YieldReport(
        schema_version=SCHEMA_VERSION,
        run_id=str(manifest["run_id"]),
        plan_version=plan_version,
        constructor_version=constructor_version or "unknown",
        scope_constants_sha256=scope_constants_sha256 or "unknown",
        sample_seed=sample_seed,
        pool_sha256=pool_sha256(graphs),
        pool_size=pool_size,
        sample_size=len(sample),
        sample_kind=sample_kind,
        program_yield=program_rows,
        group_yield=group_rows,
        totals=totals,
    )


def write_report(report: YieldReport, path: Path) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    payload = (
        json.dumps(report.model_dump(mode="json"), indent=2, sort_keys=False) + "\n"
    )
    with tempfile.NamedTemporaryFile(
        "w", encoding="utf-8", dir=path.parent, delete=False
    ) as handle:
        handle.write(payload)
        temporary = handle.name
    os.replace(temporary, path)


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-dir", required=True, type=Path)
    parser.add_argument("--sample-size", type=int, default=MAX_SAMPLE_SIZE)
    parser.add_argument("--sample-seed", default=DEFAULT_SAMPLE_SEED)
    parser.add_argument("--output", type=Path, default=None)
    parser.add_argument("--allow-small-sample", action="store_true")
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    run_dir = args.run_dir
    if not run_dir.is_dir():
        print(f"yield_report: no run directory at {run_dir}", file=sys.stderr)
        return 1
    try:
        report = build_report(
            run_dir,
            sample_size=args.sample_size,
            sample_seed=args.sample_seed,
            allow_small_sample=args.allow_small_sample,
        )
    except SystemExit as error:
        print(f"yield_report: {error}", file=sys.stderr)
        return 1
    output = args.output or (
        Path("runs/manual_verification/yield-report") / report.run_id / "report.json"
    )
    write_report(report, output)
    print(f"run_id: {report.run_id}")
    print(f"plan_version: {report.plan_version}")
    print(f"sample_size: {report.sample_size}")
    print(f"pool_sha256: {report.pool_sha256}")
    print(f"output: {output}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
