"""Canonical numbers, JSON, and hashes for the extraction artifacts.

The rules are fixed by
``docs/dataset/implementation/pipeline/extraction/canonicalization.md``. A
change to any rule here changes ``CANONICALIZATION_VERSION`` and invalidates
extraction caches and graph artifacts.
"""

from __future__ import annotations

import hashlib
import json
import math
from decimal import ROUND_HALF_EVEN, Decimal
from typing import Any

CANONICALIZATION_VERSION = "cadqa-extract-canonicalization-v1"
DECIMAL_QUANTUM = Decimal("1e-9")


def _reject_non_finite(value: float) -> None:
    if math.isnan(value) or math.isinf(value):
        raise ValueError(f"non-finite number {value!r}")


def round_double(value: float) -> float:
    """Round to 9 decimal places half-to-even and normalize -0.0."""

    _reject_non_finite(value)
    rounded = Decimal(str(value)).quantize(DECIMAL_QUANTUM, rounding=ROUND_HALF_EVEN)
    result = float(rounded)
    return 0.0 if result == 0 else result


def decimal_text(value: float) -> str:
    """Canonical decimal text: no exponent, no trailing zeros, no point."""

    rounded = Decimal(str(round_double(value))).quantize(
        DECIMAL_QUANTUM, rounding=ROUND_HALF_EVEN
    )
    text = format(rounded, "f")
    if "." in text:
        text = text.rstrip("0").rstrip(".")
    if text in {"-0", ""}:
        return "0"
    return text


def canonicalize_value(value: Any) -> Any:
    """Replace floats with canonical decimal text, recursively."""

    if isinstance(value, float):
        return decimal_text(value)
    if isinstance(value, dict):
        return {str(key): canonicalize_value(item) for key, item in value.items()}
    if isinstance(value, (list, tuple)):
        return [canonicalize_value(item) for item in value]
    return value


def canonical_json(value: Any) -> str:
    """UTF-8 JSON with sorted keys, no spaces, canonical float text."""

    return json.dumps(
        canonicalize_value(value),
        sort_keys=True,
        separators=(",", ":"),
        ensure_ascii=True,
        allow_nan=False,
    )


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def sha256_text(text: str) -> str:
    return sha256_bytes(text.encode("utf-8"))


def sha256_canonical(value: Any) -> str:
    return sha256_text(canonical_json(value))


def fingerprint_json(category: str, fields: dict[str, Any]) -> str:
    return canonical_json({"category": category, "fields": fields})


def fingerprint_sha256(category: str, fields: dict[str, Any]) -> str:
    material = fingerprint_json(category, fields)
    return sha256_text("cadqa.fingerprint.v1\0" + material)


def entity_key(state_id: str, category: str, fingerprint_hash: str) -> str:
    return "ent:" + sha256_text(
        "cadqa.entity.v1\0" + state_id + "\0" + category + "\0" + fingerprint_hash
    )


def shape_hash(
    volume: float,
    bbox_min: dict[str, float],
    bbox_max: dict[str, float],
    face_count: int,
    edge_count: int,
    vertex_count: int,
    entities: list[dict[str, str]],
) -> str:
    material = canonical_json(
        {
            "schema": "cadqa.shape.v1",
            "volume": volume,
            "bbox_min": bbox_min,
            "bbox_max": bbox_max,
            "face_count": face_count,
            "edge_count": edge_count,
            "vertex_count": vertex_count,
            "entities": entities,
        }
    )
    return sha256_text("cadqa.shape.v1\0" + material)


def topology_id(
    state_id: str, relation_kind: str, from_entity_key: str, to_entity_key: str
) -> str:
    return "topo:" + sha256_text(
        "cadqa.topology.v1\0"
        + state_id
        + "\0"
        + relation_kind
        + "\0"
        + from_entity_key
        + "\0"
        + to_entity_key
    )


def point(x: float, y: float, z: float) -> dict[str, float]:
    return {"x": round_double(x), "y": round_double(y), "z": round_double(z)}


def shard_for(pass_key: str, shard_count: int) -> int:
    """Return the deterministic shard index: sha256(pass_key) mod shard_count."""

    if shard_count < 1:
        return 0
    return int(sha256_text(pass_key), 16) % shard_count
