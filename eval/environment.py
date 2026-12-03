"""Run-identity helpers for the environment and the code revision."""

from __future__ import annotations

import hashlib
import subprocess
import sys
from pathlib import Path

from eval.contracts import Mode
from eval.sandbox.llm_sandbox import SANDBOX_POLICY_VERSION


def code_commit(repo_root: Path) -> str:
    """Return ``HEAD`` with a dirty marker, or ``unknown`` outside git."""

    try:
        head = subprocess.run(
            ["git", "rev-parse", "HEAD"],
            cwd=repo_root,
            check=True,
            capture_output=True,
            text=True,
        ).stdout.strip()
        dirty = subprocess.run(
            ["git", "status", "--porcelain"],
            cwd=repo_root,
            check=True,
            capture_output=True,
            text=True,
        ).stdout.strip()
    except (OSError, subprocess.CalledProcessError):
        return "unknown"
    return f"{head}-dirty" if dirty else head


def mode_env_digest(mode: Mode, env_dir: Path | None, lockfile: Path) -> str:
    """Hash the interpreter, lockfile, and mode environment identity."""

    if mode is Mode.NO_TOOLS:
        return "none"
    try:
        lock_bytes = lockfile.read_bytes()
    except OSError:
        lock_bytes = b"missing-lockfile"
    lock_digest = hashlib.sha256(lock_bytes).hexdigest()
    value = f"{mode.value}|{sys.version}|{lock_digest}|{env_dir or ''}"
    return hashlib.sha256(value.encode()).hexdigest()


def sandbox_policy_version(mode: Mode) -> str:
    """Return the sandbox policy identity for the mode."""

    if mode is Mode.NO_TOOLS:
        return "none"
    return SANDBOX_POLICY_VERSION
