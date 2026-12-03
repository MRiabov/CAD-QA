"""Bounded text helpers shared by the tool loop and the trace export."""

from __future__ import annotations

from eval.constants import SHELL_TIMEOUT_S
from eval.contracts import ShellResult

OUTPUT_LIMIT_BYTES = 64 * 1024


def truncate_output(text: str, limit: int = OUTPUT_LIMIT_BYTES) -> str:
    """Truncate one stream to ``limit`` bytes and mark the cut."""

    encoded = text.encode("utf-8", errors="replace")
    if len(encoded) <= limit:
        return text
    kept = encoded[:limit].decode("utf-8", errors="ignore")
    return f"{kept}\n[truncated at {limit} bytes]"


def tool_text(result: ShellResult) -> str:
    """Render a sandbox result as the terminal text the LLM model reads.

    A common agent harness answers a shell call with the command's output and
    its exit status, not with a JSON envelope, so the tool message is text. The
    trace export uses the same rendering, so a published trace shows the model
    the same result that the loop did.
    """

    parts: list[str] = []
    for stream in (result.stdout, result.stderr):
        if stream.strip():
            parts.append(stream.rstrip("\n"))
    if result.timed_out:
        parts.append(f"[timed out after {SHELL_TIMEOUT_S:g} s]")
    if result.exit_code != 0:
        parts.append(f"[exit code {result.exit_code}]")
    text = "\n".join(parts)
    return text if text else "[no output]"
