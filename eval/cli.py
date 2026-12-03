"""Command line for the evaluation runner."""

from __future__ import annotations

import argparse
import json
import sys
from datetime import UTC, datetime
from functools import partial
from pathlib import Path

from eval.config import load_model_config
from eval.constants import MAX_TOOL_TURNS
from eval.contracts import Mode, ModelConfig, RunSelection, Split
from eval.environment import code_commit, mode_env_digest
from eval.errors import ConfigError, EvalError
from eval.grading import grade_run
from eval.prompts import load_prompts
from eval.providers.openai_provider import OpenAIProvider
from eval.providers.scripted import ScriptedProvider
from eval.report import build_report, write_report
from eval.runner import RunRequest, run
from eval.runs import RunDirectory
from eval.sandbox.llm_sandbox import LlmSandbox, ShellPool
from eval.traces import export_traces

REPO_ROOT = Path(__file__).resolve().parent.parent


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="python -m eval")
    subparsers = parser.add_subparsers(dest="command", required=True)

    run_parser = subparsers.add_parser("run", help="run or resume one mode")
    run_parser.add_argument("--prompt-only", type=Path, required=True)
    run_parser.add_argument("--release", type=Path)
    run_parser.add_argument(
        "--mode", choices=[mode.value for mode in Mode], required=True
    )
    run_parser.add_argument("--model", type=Path)
    run_parser.add_argument(
        "--provider", choices=("openai", "scripted"), default="openai"
    )
    run_parser.add_argument(
        "--split", choices=[split.value for split in Split], default="test"
    )
    run_parser.add_argument("--trials", type=int, default=10)
    run_parser.add_argument("--limit", type=int)
    run_parser.add_argument("--sample-seed", type=int, default=0)
    run_parser.add_argument("--task-list", type=Path)
    run_parser.add_argument("--max-cost-usd", type=float, default=40.0)
    run_parser.add_argument("--out", type=Path)
    run_parser.add_argument("--generator", default="generator")
    run_parser.add_argument("--mode-env", type=Path)
    run_parser.add_argument("--lockfile", type=Path, default=REPO_ROOT / "uv.lock")
    run_parser.add_argument("--llm-concurrency", type=int, default=100)
    run_parser.add_argument("--shell-concurrency", type=int, default=8)
    run_parser.add_argument("--max-tool-turns", type=int, default=MAX_TOOL_TURNS)
    run_parser.add_argument("--max-shell-calls", type=int)
    run_parser.add_argument("--prompts", type=Path)
    run_parser.add_argument("--no-grade", action="store_true")

    grade_parser = subparsers.add_parser("grade", help="grade a run directory")
    grade_parser.add_argument("--run", type=Path, required=True)
    grade_parser.add_argument("--release", type=Path, required=True)
    grade_parser.add_argument("--generator", default="generator")

    report_parser = subparsers.add_parser("report", help="build a report")
    report_parser.add_argument("--run", type=Path, action="append", required=True)
    report_parser.add_argument("--out", type=Path)

    traces_parser = subparsers.add_parser(
        "traces", help="export a run's session traces"
    )
    traces_parser.add_argument("--run", type=Path, required=True)
    traces_parser.add_argument("--out", type=Path)

    return parser


def _task_ids(path: Path | None) -> list[str] | None:
    if path is None:
        return None
    try:
        lines = path.read_text("utf-8").splitlines()
    except OSError as error:
        raise ConfigError(f"cannot read task list {path}: {error}") from error
    return [line.strip() for line in lines if line.strip() and not line.startswith("#")]


def _default_output(mode: Mode) -> Path:
    stamp = datetime.now(UTC).strftime("%Y%m%dT%H%M%SZ")
    return REPO_ROOT / "eval" / "runs" / f"{mode.value}-{stamp}"


def _run(args: argparse.Namespace) -> int:
    mode = Mode(args.mode)
    prompt_set = load_prompts(args.prompts)
    output_dir = args.out or _default_output(mode)
    selection = RunSelection(
        split=Split(args.split),
        limit=args.limit,
        sample_seed=args.sample_seed,
        trials=args.trials,
        task_ids=_task_ids(args.task_list),
    )

    if args.provider == "scripted":
        model = ModelConfig(
            base_url="scripted://",
            model="scripted",
            api_key_env="SCRIPTED",
            temperature=1.0,
            max_tokens=128_000,
        )
        provider = ScriptedProvider()
        max_cost_usd = None
        require_reported_cost = False
        model_config_path = ""
    else:
        if args.model is None:
            raise ConfigError("--model is required for --provider openai")
        model = load_model_config(args.model)
        provider = OpenAIProvider(model)
        max_cost_usd = args.max_cost_usd
        require_reported_cost = args.max_cost_usd > 0
        model_config_path = str(args.model)

    sandbox_factory = None
    if mode is not Mode.NO_TOOLS:
        if args.mode_env is None:
            raise ConfigError(f"{mode.value} mode needs --mode-env")
        shell_pool = ShellPool(args.shell_concurrency)
        sandbox_factory = partial(LlmSandbox, args.mode_env, shell_pool=shell_pool)

    request = RunRequest(
        prompt_only_path=args.prompt_only,
        release_path=args.release,
        mode=mode,
        model=model,
        selection=selection,
        output_dir=output_dir,
        provider=provider,
        prompt_set=prompt_set,
        sandbox_factory=sandbox_factory,
        model_config_path=model_config_path,
        code_commit=code_commit(REPO_ROOT),
        mode_env_digest=mode_env_digest(mode, args.mode_env, args.lockfile),
        max_cost_usd=max_cost_usd,
        require_reported_cost=require_reported_cost,
        llm_concurrency=args.llm_concurrency,
        shell_concurrency=args.shell_concurrency,
        max_tool_turns=args.max_tool_turns,
        max_shell_calls=args.max_shell_calls,
    )
    run_dir = run(request)
    if args.release is not None and not args.no_grade:
        grade_run(run_dir, args.release, generator_path=args.generator)
        report = build_report([run_dir])
        write_report(report, run_dir.report_path)
    manifest = run_dir.read_manifest()
    print(
        json.dumps(
            {
                "run_id": run_dir.root.name,
                "path": str(run_dir.root),
                "attempts": manifest.attempt_count if manifest else 0,
                "status": manifest.status.value if manifest else "unknown",
                "cost_usd": manifest.cost_usd if manifest else 0.0,
                "report": str(run_dir.report_path)
                if run_dir.report_path.exists()
                else "",
            },
            sort_keys=True,
        )
    )
    return 0


def _grade(args: argparse.Namespace) -> int:
    run_dir = RunDirectory(args.run)
    grade_run(run_dir, args.release, generator_path=args.generator)
    print(
        json.dumps(
            {"path": str(args.run), "grades": str(run_dir.grades_dir)}, sort_keys=True
        )
    )
    return 0


def _report(args: argparse.Namespace) -> int:
    run_dirs = [RunDirectory(path) for path in args.run]
    report = build_report(run_dirs)
    output = args.out or run_dirs[0].report_path
    write_report(report, output)
    print(json.dumps({"path": str(output), "cells": len(report.cells)}, sort_keys=True))
    return 0


def _traces(args: argparse.Namespace) -> int:
    exported = export_traces(RunDirectory(args.run), args.out)
    print(
        json.dumps(
            {"path": str(exported.directory), "sessions": exported.sessions},
            sort_keys=True,
        )
    )
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = _parser()
    args = parser.parse_args(argv)
    try:
        match args.command:
            case "run":
                return _run(args)
            case "grade":
                return _grade(args)
            case "report":
                return _report(args)
            case "traces":
                return _traces(args)
            case _:
                parser.error(f"unknown command {args.command}")
    except (EvalError, ValueError) as error:
        print(f"eval: {error}", file=sys.stderr)
        return 1
    return 1
