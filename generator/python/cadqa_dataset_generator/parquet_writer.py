"""Immutable Parquet part writer for the Python worker stages.

The rule is the Go writer's rule: write a temporary file in the destination
directory, fsync it, rename it, and fsync the directory. A visible part is
complete. A multi-table part writes each table under the part directory and the
caller renames the directory.
"""

from __future__ import annotations

import os
import queue
import shutil
import threading
import uuid
from collections.abc import Callable, Iterable, Mapping
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq

PART_METADATA_KEYS = (
    "cadqa.pipeline_stage",
    "cadqa.shard",
    "cadqa.unit_key",
    "cadqa.artifact_identity_sha256",
    "cadqa.schema_version",
    "cadqa.generator_version",
    "cadqa.complete",
)


def sync_directory(directory: Path) -> None:
    """Fsync a directory entry after a rename.

    ``Path.open`` cannot open a directory, so the descriptor is taken with
    ``os.open`` and released in a ``finally``. That is the only way to make a
    directory entry durable on Linux; the raw descriptor has no ``with``
    protocol.
    """

    descriptor = os.open(directory, os.O_RDONLY)
    try:
        os.fsync(descriptor)
    finally:
        os.close(descriptor)


def write_parquet_atomic(
    path: str | Path,
    table: pa.Table,
    metadata: Mapping[str, str],
    *,
    compression: str = "zstd",
) -> None:
    """Write one Parquet table atomically with the contract metadata."""

    target = Path(path)
    target.parent.mkdir(parents=True, exist_ok=True)
    schema_metadata = {
        key.encode("utf-8"): value.encode("utf-8")
        for key, value in metadata.items()
        if value is not None
    }
    table = table.replace_schema_metadata(
        {**(table.schema.metadata or {}), **schema_metadata}
    )
    temporary = target.parent / f".{target.name}.tmp-{uuid.uuid4().hex}"
    try:
        pq.write_table(
            table,
            temporary,
            compression=compression,
            use_dictionary=True,
            version="2.6",
            data_page_version="2.0",
            write_statistics=True,
        )
        with open(temporary, "rb") as handle:
            os.fsync(handle.fileno())
        os.replace(temporary, target)
        sync_directory(target.parent)
    finally:
        if temporary.exists():
            temporary.unlink(missing_ok=True)


def table_from_rows(rows: Iterable[Mapping[str, Any]], schema: pa.Schema) -> pa.Table:
    """Build a table from row dicts with an explicit schema.

    Explicit schemas keep an empty table readable: inference would turn an
    empty list of optional groups into ``null`` and the reader would reject the
    table.
    """

    materialized = list(rows)
    if not materialized:
        return schema.empty_table()
    return pa.Table.from_pylist(materialized, schema=schema)


def part_directory_name(prefix: str) -> str:
    return f"{prefix}-{uuid.uuid4().hex[:12]}"


def replace_directory(temporary: Path, target: Path) -> None:
    """Move a completed temporary part directory onto its target idempotently."""

    backup: Path | None = None
    if target.exists():
        backup = target.parent / f".{target.name}.old-{uuid.uuid4().hex}"
        os.replace(target, backup)
    try:
        os.replace(temporary, target)
    except Exception:
        if backup is not None:
            os.replace(backup, target)
        raise
    if backup is not None:
        shutil.rmtree(backup, ignore_errors=True)


class PartWriter:
    """One shard's asynchronous Parquet writer.

    The rule is run-contract.md#43-async-writer: the compute loop submits a
    closure that writes a complete part, a bounded queue applies backpressure,
    and ``close`` drains the queue and raises the first write error. Writes run
    in submission order, so a complete part submitted last replaces an earlier
    intermediate flush.
    """

    def __init__(self, queue_depth: int = 2) -> None:
        self._queue: queue.Queue[Callable[[], None] | None] = queue.Queue(
            maxsize=max(queue_depth, 1)
        )
        self._first_error: BaseException | None = None
        self._closed = False
        self._thread = threading.Thread(target=self._run, daemon=True)
        self._thread.start()

    def submit(self, write: Callable[[], None]) -> None:
        """Queue one durable write. The caller must copy its rows into a table first."""

        if self._closed:
            raise RuntimeError("part writer is closed")
        self._queue.put(write)

    def close(self) -> None:
        """Drain the queue, stop the thread, and raise the first write error."""

        if self._closed:
            return
        self._closed = True
        self._queue.put(None)
        self._thread.join()
        if self._first_error is not None:
            raise self._first_error

    def _run(self) -> None:
        while True:
            write = self._queue.get()
            if write is None:
                return
            try:
                write()
            except BaseException as exc:  # noqa: BLE001 - report the first failure
                if self._first_error is None:
                    self._first_error = exc
