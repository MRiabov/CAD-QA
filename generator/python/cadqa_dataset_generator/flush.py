"""Flush cadence for the Python worker stages.

The rule is ``run-contract.md#42-flush-rule``: a shard commits the rows it
holds at most every ``--flush-interval`` or every ``--flush-rows`` rows,
whichever comes first. ``01d`` and ``02a`` own one shard per worker call, so one
tracker per written part is enough.
"""

from __future__ import annotations

import time

DEFAULT_FLUSH_INTERVAL_MS = 30_000
DEFAULT_FLUSH_ROWS = 10_000


class FlushTracker:
    """Answer whether a part has held rows long or numerously enough to commit."""

    def __init__(self, interval_ms: int, rows: int) -> None:
        self._interval_seconds = max(interval_ms, 1) / 1000
        self._rows = max(rows, 1)
        self._last = time.monotonic()
        self._pending = 0

    def add(self, rows: int = 1) -> None:
        self._pending += rows

    def due(self) -> bool:
        if self._pending >= self._rows:
            return True
        return (time.monotonic() - self._last) >= self._interval_seconds

    def reset(self) -> None:
        self._pending = 0
        self._last = time.monotonic()
