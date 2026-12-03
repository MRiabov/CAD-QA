"""Fixed limits shared by the runner and the report."""

from __future__ import annotations

MAX_TOOL_CALLS = 10
MAX_PARALLEL_SHELL_CALLS = 8
MAX_INFRASTRUCTURE_RETRIES = 3
TRIAL_WALL_CLOCK_S = 900.0
SHELL_TIMEOUT_S = 30.0
NUDGE_AFTER_TOOL_CALLS = 8
OUTPUT_LIMIT_BYTES = 64 * 1024
