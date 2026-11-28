"""02b child-process boundary tests.

The fork, the ready signal, and the wall-clock kill are pure process mechanics,
so they are tested without CadQuery. The program path is exercised by
`TestPipelineEndToEnd`.
"""

from __future__ import annotations

import os
import signal
import time

from cadqa_dataset_generator import s02b_child_process as boundary


def test_wait_ready_reports_a_missed_deadline() -> None:
    read_fd, write_fd = os.pipe()
    try:
        started = time.monotonic()
        assert boundary._wait_ready(read_fd, 0.05) is False
        assert time.monotonic() - started >= 0.04
    finally:
        os.close(read_fd)
        os.close(write_fd)


def test_wait_ready_accepts_the_ready_byte() -> None:
    read_fd, write_fd = os.pipe()
    try:
        os.write(write_fd, b"R")
        assert boundary._wait_ready(read_fd, 1.0) is True
    finally:
        os.close(read_fd)
        os.close(write_fd)


import pytest


@pytest.mark.filterwarnings("ignore:This process.*fork:DeprecationWarning")
def test_wait_child_kills_a_runaway_child() -> None:
    pid = os.fork()
    if pid == 0:
        time.sleep(30)
        os._exit(0)
    status, _usage, timed_out = boundary._wait_child(pid, 0.05)

    assert timed_out
    assert os.WIFSIGNALED(status)
    assert os.WTERMSIG(status) == signal.SIGKILL


def test_address_space_limit_adds_the_execution_budget() -> None:
    budget = 2 * 1024**3

    limit = boundary._address_space_limit(budget)

    assert limit is not None
    assert limit > budget
