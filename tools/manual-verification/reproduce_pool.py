"""Pinned inputs for the CAD-QA reproduction CLI.

The module owns the three-program fixture pool, the pinned 100-program
CADEvolve slice, and the HTTP range reader that fetches only the row groups the
slice names. It writes no artifact into the repository; every output path is
given by the caller.
"""

from __future__ import annotations

import io
import json
import subprocess
import urllib.parse
import urllib.request
from collections.abc import Sequence
from pathlib import Path
from typing import Any, override

import pyarrow as pa
import pyarrow.compute as pc
import pyarrow.parquet as pq
import yaml
from pydantic import BaseModel, ConfigDict, Field

REPO_ROOT = Path(__file__).resolve().parents[2]
TOOL_ROOT = Path(__file__).resolve().parent
REPRO_ROOT = TOOL_ROOT / "repro"
FIXTURES = (
    REPO_ROOT
    / "docs"
    / "dataset"
    / "implementation"
    / "pipeline"
    / "testing"
    / "fixtures"
)
PIPELINE_POOL = FIXTURES / "pipeline-pool.json"
SKELETON_CHECKS = FIXTURES / "release-checks-skeleton.yaml"
COVERAGE_FIXTURES = FIXTURES / "coverage-fixtures.json"
DEV_SAMPLE_SELECTION = REPRO_ROOT / "dev-sample-selection.yaml"
DEV_SAMPLE_POOL = REPRO_ROOT / "dev-sample-pool.json"

CACHE_COLUMNS = (
    "source_id",
    "normalized_archive_member_path",
    "normalized_code",
    "source_subtree",
    "source_collection",
    "path_family",
    "source_feature_tags",
    "generator_id",
    "normalized_source_code_hash",
)

CAD_EVOLVE_REPO = "MRiabov/cadevolve-parquet"
CAD_EVOLVE_FILE = "cadevolve_sources.parquet"
DEFAULT_CACHE_REVISION = (
    "sha256:957313d5bfd1320b393ef458046d2f5308875131c6b593311fe05119b7e14a44"
)
CAD_EVOLVE_REVISION = "8add14c5e069c73a1aa5c1449ae24c00278d3e0f"


def run_checked(command: Sequence[str], root: Path, env: dict[str, str]) -> None:
    """Run one child process and stop on a non-zero exit code."""

    print("$ " + " ".join(command), flush=True)
    completed = subprocess.run(list(command), cwd=root, env=env, check=False)
    if completed.returncode != 0:
        raise SystemExit(f"command failed with exit code {completed.returncode}")


class PinnedRow(BaseModel):
    """One program in the pinned dev-sample pool."""

    model_config = ConfigDict(extra="forbid")

    cadevolve_id: str = Field(min_length=1, max_length=100)
    row_index: int = Field(ge=0)
    row_group: int = Field(ge=0)
    normalized_source_code_hash: str = Field(min_length=1, max_length=100)


class PoolManifest(BaseModel):
    """The pinned map from selected programs to CADEvolve row groups."""

    model_config = ConfigDict(extra="forbid")

    schema_version: int = Field(ge=1)
    hf_repo: str = Field(min_length=1, max_length=200)
    hf_revision: str = Field(min_length=1, max_length=100)
    parquet_file: str = Field(min_length=1, max_length=200)
    cache_revision: str = Field(min_length=1, max_length=200)
    cache_schema_version: str = Field(min_length=1, max_length=100)
    pool_repo: str | None = Field(default=None, max_length=200)
    pool_file: str | None = Field(default=None, max_length=200)
    rows: list[PinnedRow] = Field(min_length=1)


class PipelineProgram(BaseModel):
    """One row of the committed fixture pool."""

    model_config = ConfigDict(extra="forbid", populate_by_name=True)

    cadevolve_id: str = Field(alias="source_id", min_length=1)
    normalized_archive_member_path: str = Field(min_length=1)
    subtree: str = Field(alias="source_subtree", min_length=1)
    collection: str = Field(alias="source_collection", min_length=1)
    path_family: str = Field(min_length=1)
    feature_tags: list[str] = Field(alias="source_feature_tags", default_factory=list)
    generator_id: str = Field(min_length=1)
    normalized_source_code_hash: str = Field(min_length=1)
    normalized_code: str = Field(min_length=1)
    normalized_text: str = Field(min_length=1)
    program_sha256: str = Field(min_length=64, max_length=64)
    tier: str = Field(default="C", min_length=1, max_length=1)


class PipelinePool(BaseModel):
    """The committed fixture pool document."""

    model_config = ConfigDict(extra="forbid")

    cache_revision: str = Field(min_length=1)
    cache_schema_version: str = Field(min_length=1)
    selection_policy: dict[str, Any]
    programs: list[PipelineProgram] = Field(min_length=1)


class PipelineInputs(BaseModel):
    """The files a quickstart run passes to the generator."""

    model_config = ConfigDict(arbitrary_types_allowed=True)

    directory: Path
    external_dataset: Path
    selection_policy: Path
    coverage_fixtures: Path
    plan_seed: int
    release_seed: int


class HttpRangeFile(io.RawIOBase):
    """A seekable read-only file over HTTP range requests.

    PyArrow reads the Parquet footer and only the row groups it is asked for,
    so the pinned pool costs the selected row groups rather than the whole
    cache file.
    """

    def __init__(self, url: str, timeout_s: float = 60.0) -> None:
        super().__init__()
        self.url = url
        self.timeout_s = timeout_s
        self.position = 0
        request = urllib.request.Request(url, method="HEAD")
        with urllib.request.urlopen(request, timeout=timeout_s) as response:
            self.size = int(response.headers["Content-Length"])

    @override
    def readable(self) -> bool:
        return True

    @override
    def seekable(self) -> bool:
        return True

    @override
    def tell(self) -> int:
        return self.position

    @override
    def seek(self, offset: int, whence: int = io.SEEK_SET) -> int:
        if whence == io.SEEK_SET:
            self.position = offset
        elif whence == io.SEEK_CUR:
            self.position += offset
        else:
            self.position = self.size + offset
        return self.position

    @override
    def readinto(self, buffer: Any) -> int:
        length = len(buffer)
        if length == 0 or self.position >= self.size:
            return 0
        last = min(self.position + length, self.size) - 1
        request = urllib.request.Request(
            self.url,
            headers={"Range": f"bytes={self.position}-{last}"},
        )
        with urllib.request.urlopen(request, timeout=self.timeout_s) as response:
            data = response.read()
        buffer[: len(data)] = data
        self.position += len(data)
        return len(data)

    @override
    def read(self, size: int = -1) -> bytes:
        if size is None or size < 0:
            size = self.size - self.position
        buffer = bytearray(size)
        read = self.readinto(buffer)
        return bytes(buffer[:read])


def load_pipeline_pool(path: Path = PIPELINE_POOL) -> PipelinePool:
    """Read and validate the committed three-program fixture pool."""

    return PipelinePool.model_validate_json(path.read_text("utf-8"))


def write_pipeline_inputs(pool: PipelinePool, directory: Path) -> PipelineInputs:
    """Write the external dataset, selection policy, and coverage fixtures.

    The three files replicate the end-to-end test's input seam: the production
    Parquet reader sees a real cache file, and the coverage fixture set is the
    two programs that are not the AST-rejection fixture.
    """

    directory.mkdir(parents=True, exist_ok=True)
    external = directory / "cadevolve_sources.parquet"
    table = pa.table(
        {
            "source_id": [program.cadevolve_id for program in pool.programs],
            "normalized_archive_member_path": [
                program.normalized_archive_member_path for program in pool.programs
            ],
            "normalized_code": [program.normalized_code for program in pool.programs],
            "source_subtree": [program.subtree for program in pool.programs],
            "source_collection": [program.collection for program in pool.programs],
            "path_family": [program.path_family for program in pool.programs],
            "source_feature_tags": [program.feature_tags for program in pool.programs],
            "generator_id": [program.generator_id for program in pool.programs],
            "normalized_source_code_hash": [
                program.normalized_source_code_hash for program in pool.programs
            ],
        }
    )
    table = table.replace_schema_metadata(
        {
            b"cadqa.cache_revision": pool.cache_revision.encode(),
            b"cadqa.cache_schema_version": pool.cache_schema_version.encode(),
        }
    )
    pq.write_table(table, external)

    selection = directory / "selection-policy.yaml"
    selection.write_text(
        yaml.safe_dump(pool.selection_policy, sort_keys=False), encoding="utf-8"
    )

    coverage = directory / "coverage-fixtures.json"
    coverage.write_text(
        json.dumps(
            {
                "fixture_set_version": 1,
                "cache_revision": pool.cache_revision,
                "cache_schema_version": pool.cache_schema_version,
                "pool_row_count": len(pool.programs),
                "programs": [
                    {
                        "fixture_id": f"pipeline-fixture-{index}",
                        "capabilities": [],
                        "source_id": program.cadevolve_id,
                        "normalized_archive_member_path": (
                            program.normalized_archive_member_path
                        ),
                        "source_subtree": program.subtree,
                        "source_collection": program.collection,
                        "path_family": program.path_family,
                        "source_feature_tags": program.feature_tags,
                        "generator_id": program.generator_id,
                        "normalized_source_code_hash": (
                            program.normalized_source_code_hash
                        ),
                        "normalized_code": program.normalized_code,
                        "normalized_text": program.normalized_text,
                        "program_sha256": program.program_sha256,
                    }
                    for index, program in enumerate(pool.programs[1:])
                ],
            },
            indent=2,
        )
        + "\n",
        encoding="utf-8",
    )
    return PipelineInputs(
        directory=directory,
        external_dataset=external,
        selection_policy=selection,
        coverage_fixtures=coverage,
        plan_seed=7,
        release_seed=11,
    )


def pinned_pool_is_valid(path: Path, manifest: PoolManifest) -> bool:
    """Whether an existing pool file holds exactly the pinned programs."""

    try:
        table = pq.read_table(
            path, columns=["source_id", "normalized_source_code_hash"]
        )
    except (OSError, pa.ArrowException):
        return False
    if table.num_rows != len(manifest.rows):
        return False
    observed = dict(
        zip(
            table.column("source_id").to_pylist(),
            table.column("normalized_source_code_hash").to_pylist(),
            strict=True,
        )
    )
    return all(
        observed.get(row.cadevolve_id) == row.normalized_source_code_hash
        for row in manifest.rows
    )


def fetch_pinned_pool(
    manifest: PoolManifest,
    destination: Path,
    repo: str | None = None,
    revision: str | None = None,
) -> Path:
    """Fetch only the pinned row groups from the CADEvolve Parquet cache."""

    if destination.is_file() and pinned_pool_is_valid(destination, manifest):
        return destination
    if destination.is_file():
        destination.unlink()
    repo = repo or manifest.hf_repo
    revision = revision or manifest.hf_revision
    url = (
        f"https://huggingface.co/datasets/{repo}/resolve/{revision}/"
        f"{manifest.parquet_file}"
    )
    print(f"fetching {len(manifest.rows)} pinned programs from {url}", flush=True)
    wanted = {row.cadevolve_id: row for row in manifest.rows}
    row_groups = sorted({row.row_group for row in manifest.rows})
    remote_file = HttpRangeFile(url)
    parquet = pq.ParquetFile(remote_file)
    tables: list[pa.Table] = []
    for index, row_group in enumerate(row_groups, start=1):
        print(f"  row group {row_group} ({index}/{len(row_groups)})", flush=True)
        tables.append(parquet.read_row_group(row_group, columns=list(CACHE_COLUMNS)))
    table = pa.concat_tables(tables)
    mask = pc.is_in(  # pyrefly: ignore[missing-attribute]
        table.column("source_id"), value_set=pa.array(list(wanted))
    )
    table = table.filter(mask)
    if table.num_rows != len(wanted):
        raise SystemExit(
            f"pinned pool has {table.num_rows} rows, want {len(wanted)}; "
            "the upstream revision moved"
        )
    observed = dict(
        zip(
            table.column("source_id").to_pylist(),
            table.column("normalized_source_code_hash").to_pylist(),
            strict=True,
        )
    )
    drift = [
        cadevolve_id
        for cadevolve_id, row in wanted.items()
        if observed.get(cadevolve_id) != row.normalized_source_code_hash
    ]
    if drift:
        raise SystemExit(f"pinned source code hash drifted: {drift[:5]}")
    table = table.replace_schema_metadata(
        {
            b"cadqa.cache_revision": manifest.cache_revision.encode(),
            b"cadqa.cache_schema_version": manifest.cache_schema_version.encode(),
        }
    )
    destination.parent.mkdir(parents=True, exist_ok=True)
    pq.write_table(table, destination)
    print(f"wrote {table.num_rows} programs to {destination}", flush=True)
    return destination


def prepare_pool(
    full_cache: Path,
    selection_part: Path,
    manifest_path: Path,
    pool_path: Path | None,
) -> PoolManifest:
    """Slice a local CADEvolve cache to the selected programs.

    The selection part is the ``01b`` initial part of a run; it names the active
    programs the run selected. The manifest pins each program's row group so a
    reviewer fetches only those groups.
    """

    table = pq.read_table(selection_part)
    rows = table.column("rows").to_pylist()[0]
    selected = sorted(row["source_id"] for row in rows if row["status"] == "active")
    if not selected:
        raise SystemExit(f"{selection_part} has no active programs")
    parquet = pq.ParquetFile(full_cache)
    offsets: list[tuple[int, int, int]] = []
    position = 0
    for index in range(parquet.num_row_groups):
        count = parquet.metadata.row_group(index).num_rows
        offsets.append((position, position + count, index))
        position += count

    def row_group_of(row_index: int) -> int:
        low, high = 0, len(offsets) - 1
        while low <= high:
            middle = (low + high) // 2
            start, end, index = offsets[middle]
            if row_index < start:
                high = middle - 1
            elif row_index >= end:
                low = middle + 1
            else:
                return index
        raise SystemExit(f"row index {row_index} is outside {full_cache}")

    ids: list[str] = []
    hashes: list[str] = []
    for index in range(parquet.num_row_groups):
        part = parquet.read_row_group(
            index, columns=["source_id", "normalized_source_code_hash"]
        )
        ids.extend(part.column("source_id").to_pylist())
        hashes.extend(part.column("normalized_source_code_hash").to_pylist())
    index_by_id = {cadevolve_id: index for index, cadevolve_id in enumerate(ids)}
    missing = [
        cadevolve_id for cadevolve_id in selected if cadevolve_id not in index_by_id
    ]
    if missing:
        raise SystemExit(f"{len(missing)} selected programs are not in {full_cache}")
    pinned = [
        PinnedRow(
            cadevolve_id=cadevolve_id,
            row_index=index_by_id[cadevolve_id],
            row_group=row_group_of(index_by_id[cadevolve_id]),
            normalized_source_code_hash=hashes[index_by_id[cadevolve_id]],
        )
        for cadevolve_id in selected
    ]
    manifest = PoolManifest(
        schema_version=1,
        hf_repo=CAD_EVOLVE_REPO,
        hf_revision=CAD_EVOLVE_REVISION,
        parquet_file=CAD_EVOLVE_FILE,
        cache_revision=DEFAULT_CACHE_REVISION,
        cache_schema_version="cadevolve-parquet-v1",
        pool_repo="MRiabov/cadqa-repro",
        pool_file="dev-sample-pool.parquet",
        rows=pinned,
    )
    manifest_path.parent.mkdir(parents=True, exist_ok=True)
    manifest_path.write_text(
        manifest.model_dump_json(indent=1) + "\n", encoding="utf-8"
    )
    groups = sorted({row.row_group for row in pinned})
    print(
        f"wrote {manifest_path}: {len(pinned)} programs in {len(groups)} row groups",
        flush=True,
    )
    if pool_path is not None:
        write_local_pool(
            full_cache=full_cache,
            selected=selected,
            row_groups=groups,
            destination=pool_path,
            cache_revision=manifest.cache_revision,
            cache_schema_version=manifest.cache_schema_version,
        )
    return manifest


def write_local_pool(
    full_cache: Path,
    selected: Sequence[str],
    row_groups: Sequence[int],
    destination: Path,
    cache_revision: str,
    cache_schema_version: str,
) -> Path:
    """Write the selected rows of a local cache as a small Parquet file."""

    parquet = pq.ParquetFile(full_cache)
    tables = [
        parquet.read_row_group(row_group, columns=list(CACHE_COLUMNS))
        for row_group in row_groups
    ]
    table = pa.concat_tables(tables)
    mask = pc.is_in(  # pyrefly: ignore[missing-attribute]
        table.column("source_id"), value_set=pa.array(list(selected))
    )
    table = table.filter(mask)
    if table.num_rows != len(selected):
        raise SystemExit(f"local pool has {table.num_rows} rows, want {len(selected)}")
    table = table.replace_schema_metadata(
        {
            b"cadqa.cache_revision": cache_revision.encode(),
            b"cadqa.cache_schema_version": cache_schema_version.encode(),
        }
    )
    destination.parent.mkdir(parents=True, exist_ok=True)
    pq.write_table(table, destination)
    print(f"wrote {table.num_rows} programs to {destination}", flush=True)
    return destination


def download_pool(
    repo: str,
    revision: str | None,
    file_name: str,
    destination: Path,
) -> Path:
    """Download a small uploaded pool without fetching the whole cache."""

    reference = revision or "main"
    url = f"https://huggingface.co/datasets/{repo}/resolve/{reference}/{file_name}"
    print(f"downloading {url}", flush=True)
    destination.parent.mkdir(parents=True, exist_ok=True)
    urllib.request.urlretrieve(url, destination)
    return destination
