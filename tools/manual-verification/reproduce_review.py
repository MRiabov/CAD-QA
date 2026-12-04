"""The dataset browser launcher behind ``reproduce.py review``.

The command turns a run or an exported release into the dataset browser's
flags: a run's CAD graph, support table, and derived ledgers come from the run
directory, and the evaluation runs a reproduction output wrote are attached to
the eval trace pane. It starts the browser as a child process, so the browser
keeps its own contract and the generator never imports it. It serves release
tasks only; gold records are the oracle workflow's input, not a review input.

This is a manual-verification devtool.
"""

from __future__ import annotations

import argparse
import getpass
import os
import shutil
import socket
import subprocess
import sys
import threading
import time
import webbrowser
from pathlib import Path

from pydantic import BaseModel, ConfigDict, Field
from reproduce_pool import REPO_ROOT, run_checked
from task_release import release_run_dir

REPRODUCTION_ROOT = REPO_ROOT / "runs" / "manual_verification" / "reproduction"
TOOLS_ROOT = Path(__file__).resolve().parent
DATASET_BROWSER = TOOLS_ROOT / "dataset_browser.py"
BROWSER_APP = TOOLS_ROOT / "dataset-browser"
BROWSER_DIST = BROWSER_APP / "dist"
BROWSER_CACHE = REPO_ROOT / "runs" / "manual_verification" / "dataset_browser" / "cache"
DEFAULT_REVIEWER = getpass.getuser()


class ReviewTarget(BaseModel):
    """The one input the dataset browser reads."""

    model_config = ConfigDict(arbitrary_types_allowed=True)

    run: Path | None = None
    release: Path | None = None
    eval_runs: list[Path] = Field(default_factory=list)

    @property
    def browser_run(self) -> Path | None:
        """The run directory the input belongs to, when one can be resolved."""

        if self.run is not None:
            return self.run
        if self.release is not None:
            return release_run_dir(self.release)
        return None


class ReviewRequest(BaseModel):
    """One dataset browser launch."""

    model_config = ConfigDict(arbitrary_types_allowed=True)

    target: ReviewTarget
    web_dist: Path = BROWSER_DIST
    cache_dir: Path = BROWSER_CACHE
    host: str = Field(default="127.0.0.1", min_length=1)
    port: int = Field(default=8765, ge=0, le=65535)
    reviewer: str = Field(default_factory=getpass.getuser, min_length=1)
    build_missing_app: bool = True
    open_browser: bool = False


def run_recency(run: Path) -> float:
    """Return when a run last wrote its manifest, or its directory time."""

    manifest = run / "run.json"
    return (manifest if manifest.is_file() else run).stat().st_mtime


def latest_reproduction_run(root: Path | None = None) -> Path | None:
    """Return the most recently written run under a reproduction output."""

    root = REPRODUCTION_ROOT if root is None else root
    if not root.is_dir():
        return None
    runs = [
        path
        for output in root.iterdir()
        if (output / "runs").is_dir()
        for path in (output / "runs").glob("run[0-9][0-9][0-9][0-9]")
        if path.is_dir()
    ]
    return max(runs, key=run_recency, default=None)


def output_for_run(run: Path | None) -> Path | None:
    """Return the ``--out`` directory a run was written under."""

    if run is None or run.parent.name != "runs":
        return None
    return run.parent.parent


def eval_runs_under(output: Path | None) -> list[Path]:
    """Return the evaluation runs one reproduction output wrote, oldest first."""

    if output is None:
        return []
    eval_dir = output / "eval"
    if not eval_dir.is_dir():
        return []
    candidates: list[Path] = []
    if (eval_dir / "manifest.json").is_file():
        candidates.append(eval_dir)
    candidates.extend(sorted(path.parent for path in eval_dir.glob("*/manifest.json")))
    return candidates


def review_target_from_args(args: argparse.Namespace) -> ReviewTarget:
    """Resolve the browser input and the evaluation runs the input belongs to."""

    if args.run is not None:
        target = ReviewTarget(run=args.run.resolve())
    elif args.release is not None:
        target = ReviewTarget(release=args.release.resolve())
    else:
        run = latest_reproduction_run()
        if run is None:
            raise SystemExit(
                "pass --run or --release; no reproduction run was "
                f"found under {REPRODUCTION_ROOT}"
            )
        target = ReviewTarget(run=run.resolve())
    eval_runs: list[Path] = []
    for output in (output_for_run(target.browser_run), REPRODUCTION_ROOT / "eval"):
        eval_runs.extend(eval_runs_under(output))
    eval_runs.extend(path.resolve() for path in args.eval_run)
    target.eval_runs = list(dict.fromkeys(eval_runs))
    return target


def run_graph_parts(run: Path | None) -> Path | None:
    """Return the run's ``02c`` CAD graph parts, when it built them."""

    if run is None:
        return None
    parts = run / "02c-build-cad-graph" / "parts"
    return parts if parts.is_dir() else None


def browser_argv(request: ReviewRequest) -> list[str]:
    """Build the dataset browser argument list for one review request."""

    target = request.target
    argv = [sys.executable, str(DATASET_BROWSER)]
    if target.run is not None:
        argv.extend(["--run", str(target.run)])
    else:
        assert target.release is not None
        argv.extend(["--release", str(target.release)])
    graph = run_graph_parts(target.browser_run)
    if graph is not None:
        argv.extend(["--graph", str(graph)])
    for eval_run in target.eval_runs:
        argv.extend(["--eval-run", str(eval_run)])
    argv.extend(
        [
            "--host",
            request.host,
            "--port",
            str(request.port),
            "--reviewer",
            request.reviewer,
            "--web-dist",
            str(request.web_dist),
            "--cache-dir",
            str(request.cache_dir),
        ]
    )
    return argv


def ensure_web_dist(request: ReviewRequest) -> None:
    """Build the one-command review app when its build is missing."""

    if request.web_dist.is_dir():
        return
    if not request.build_missing_app:
        return
    if request.web_dist.resolve() != BROWSER_DIST.resolve():
        raise SystemExit(
            f"the web app is missing at {request.web_dist}; build it or drop --web-dist"
        )
    pnpm = shutil.which("pnpm")
    if pnpm is None:
        raise SystemExit(
            "the dataset browser is not built and pnpm is not on PATH; run "
            f"`cd {BROWSER_APP} && pnpm install && pnpm build`"
        )
    if not (BROWSER_APP / "node_modules").is_dir():
        run_checked([pnpm, "install"], BROWSER_APP, dict(os.environ))
    run_checked([pnpm, "build"], BROWSER_APP, dict(os.environ))


def review_command_line(flag: str, path: Path, eval_run: Path | None = None) -> str:
    """Return the ``review`` command a reviewer runs for one artifact."""

    parts = [
        "uv",
        "run",
        "python",
        "tools/manual-verification/reproduce.py",
        "review",
        flag,
        str(path),
    ]
    if eval_run is not None:
        parts.extend(["--eval-run", str(eval_run)])
    return " ".join(parts)


def add_review_flags(parser: argparse.ArgumentParser) -> None:
    """Add the dataset browser input and server flags to the review parser."""

    target = parser.add_mutually_exclusive_group()
    target.add_argument(
        "--run",
        type=Path,
        help="run directory; defaults to the newest reproduction run",
    )
    target.add_argument(
        "--release",
        type=Path,
        help="release directory, current symlink, or release.parquet",
    )
    parser.add_argument(
        "--eval-run",
        type=Path,
        action="append",
        default=[],
        metavar="DIR",
        help=(
            "evaluation run directory the eval trace pane reads; repeat to compare. "
            "A reproduction output's eval runs are added automatically."
        ),
    )
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8765)
    parser.add_argument("--reviewer", default=DEFAULT_REVIEWER)
    parser.add_argument("--web-dist", type=Path, default=BROWSER_DIST)
    parser.add_argument("--cache-dir", type=Path, default=BROWSER_CACHE)
    parser.add_argument(
        "--no-build",
        action="store_true",
        help="do not build the frontend when its build is missing",
    )
    parser.add_argument(
        "--open",
        action="store_true",
        help="open the review URL once the server listens (needs a fixed --port)",
    )


def open_when_listening(host: str, port: int) -> None:
    """Open the browser URL once the server accepts a connection."""

    url = f"http://{host}:{port}"
    deadline = time.monotonic() + 60
    while time.monotonic() < deadline:
        try:
            with socket.create_connection((host, port), timeout=0.5):
                webbrowser.open(url)
                return
        except OSError:
            time.sleep(0.5)


def command_review(args: argparse.Namespace) -> int:
    """Serve a run or an exported release in the dataset browser."""

    request = ReviewRequest(
        target=review_target_from_args(args),
        web_dist=args.web_dist,
        cache_dir=args.cache_dir,
        host=args.host,
        port=args.port,
        reviewer=args.reviewer,
        build_missing_app=not args.no_build,
        open_browser=args.open,
    )
    ensure_web_dist(request)
    argv = browser_argv(request)
    print("$ " + " ".join(argv), flush=True)
    if request.open_browser and request.port:
        threading.Thread(
            target=open_when_listening,
            args=(request.host, request.port),
            daemon=True,
        ).start()
    environment = dict(os.environ)
    environment["PYTHONUNBUFFERED"] = "1"
    return subprocess.run(argv, cwd=REPO_ROOT, env=environment, check=False).returncode
