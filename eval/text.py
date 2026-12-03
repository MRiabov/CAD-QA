"""Bounded text helpers shared by the tool loop."""

from __future__ import annotations

OUTPUT_LIMIT_BYTES = 64 * 1024


def truncate_output(text: str, limit: int = OUTPUT_LIMIT_BYTES) -> str:
    """Truncate one stream to ``limit`` bytes and mark the cut."""

    encoded = text.encode("utf-8", errors="replace")
    if len(encoded) <= limit:
        return text
    kept = encoded[:limit].decode("utf-8", errors="ignore")
    return f"{kept}\n[truncated at {limit} bytes]"
