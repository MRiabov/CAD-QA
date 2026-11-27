"""Flush cadence tests for the Python worker stages.

The rule is ``run-contract.md#42-flush-rule``; the Go tracker is tested in
``generator/internal/shared/flush_test.go`` and obeys the same contract.
"""

from __future__ import annotations

import time

from cadqa_dataset_generator.flush import FlushTracker


def test_flush_tracker_triggers_on_rows() -> None:
    tracker = FlushTracker(interval_ms=60_000, rows=2)
    assert not tracker.due()
    tracker.add()
    assert not tracker.due()
    tracker.add()
    assert tracker.due()
    tracker.reset()
    assert not tracker.due()


def test_flush_tracker_triggers_on_interval() -> None:
    tracker = FlushTracker(interval_ms=1, rows=1_000)
    tracker.add()
    time.sleep(0.01)
    assert tracker.due()


def test_part_writer_commits_in_submission_order() -> None:
    from cadqa_dataset_generator.parquet_writer import PartWriter

    committed: list[int] = []
    writer = PartWriter(queue_depth=1)
    for index in range(5):
        writer.submit(lambda index=index: committed.append(index))
    writer.close()
    assert committed == [0, 1, 2, 3, 4]


def test_part_writer_close_raises_the_first_write_error() -> None:
    from cadqa_dataset_generator.parquet_writer import PartWriter

    writer = PartWriter()

    def fail() -> None:
        raise OSError("disk is full")

    writer.submit(fail)
    writer.submit(lambda: None)
    try:
        writer.close()
    except OSError as exc:
        assert "disk is full" in str(exc)
    else:
        raise AssertionError("close did not raise the write failure")
