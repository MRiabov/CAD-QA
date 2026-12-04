"""Reproduce the CAD-QA dataset pipeline and LLM model evaluation.

The tool is written for a person, not for CI: every subcommand has a default
for every input, so the whole run is one short command. It writes under
``runs/manual_verification/reproduction/<command>/`` and prints the paths of the
artifacts it produced.

Subcommands:

``quickstart``
    Run the whole pipeline on the three-program fixture pool, render the
    prompt-only view, and run the scripted LLM evaluation. It produces a real,
    tiny run, not an oracle; it needs no network, no API key, and no large
    download, and finishes in about a minute.

``dev-sample``
    Run the production dev sample (100 programs, 500-task target) over a pinned
    CADEvolve slice. The slice is fetched from the pinned Hugging Face revision
    with HTTP range requests, so only the row groups that hold the selected
    programs are downloaded. A local pool or a small uploaded pool can be used
    instead.

``eval``
    Run the Python evaluation runner against a release. The scripted provider is
    the default; a real OpenAI-compatible endpoint is opt-in and reads its key
    from the environment variable named on the command line.

``review``
    Serve a run or an exported release in the dataset browser and print its URL.
    The CAD graph, support table, derived ledgers, and the reproduction's
    evaluation runs are derived from the input, so the reviewer does not retype
    the browser's path flags. It serves release tasks only; gold records are
    not a review input. The browser never runs the generator or the evaluation.

``verify``
    Read a run or release directory and print the counts and hashes a reviewer
    checks.

``prepare-pool``
    Owner-only: slice a local CADEvolve cache to the selected programs and write
    the small pool plus the pinned manifest that ``dev-sample`` fetches. Print
    the Hugging Face upload command for the slice.

Run ``reproduce.py <subcommand> --help`` for the flags.
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
from collections import Counter
from collections.abc import Sequence
from enum import StrEnum
from pathlib import Path
from typing import Any

import pyarrow.parquet as pq
import yaml
from pydantic import BaseModel, ConfigDict, Field
from reproduce_pool import (
    CAD_EVOLVE_FILE,
    COVERAGE_FIXTURES,
    DEV_SAMPLE_POOL,
    DEV_SAMPLE_SELECTION,
    REPO_ROOT,
    SKELETON_CHECKS,
    PipelineInputs,
    PipelinePool,
    PoolManifest,
    download_pool,
    fetch_pinned_pool,
    load_pipeline_pool,
    pinned_pool_is_valid,
    prepare_pool,
    run_checked,
    write_pipeline_inputs,
)
from reproduce_review import (
    REPRODUCTION_ROOT,
    add_review_flags,
    command_review,
    review_command_line,
)


class Provider(StrEnum):
    """The LLM model response provider."""

    SCRIPTED = "scripted"
    OPENAI = "openai"


class HarnessMode(StrEnum):
    """The LLM harness mode: the tool set and the environment."""

    NO_TOOLS = "no_tools"
    NUMPY = "numpy"
    CADQUERY = "cadquery"


class ReleaseSummary(BaseModel):
    """The counts and identities a reviewer reads from a release."""

    model_config = ConfigDict(extra="forbid")

    release_id: str | None = None
    task_count: int = Field(ge=0)
    failure_count: int = Field(ge=0)
    row_count: int = Field(ge=0)
    distinct_task_count: int = Field(ge=0)
    split_counts: dict[str, int] = Field(default_factory=dict)
    answer_format_counts: dict[str, int] = Field(default_factory=dict)
    task_reasoning_step_counts: dict[str, int] = Field(default_factory=dict)
    run_mode: str | None = None
    release_parquet: str
    release_manifest: str | None = None
    run_manifest: str | None = None


class EvaluationRequest(BaseModel):
    """One LLM model evaluation invocation."""

    model_config = ConfigDict(arbitrary_types_allowed=True)

    release: Path
    prompt_only: Path
    output: Path
    generator: Path
    provider: Provider
    mode: HarnessMode
    mode_env: Path | None = None
    split: str | None = None
    trials: int = Field(ge=1)
    limit: int | None = Field(default=None, ge=1)
    max_cost_usd: float = Field(default=40.0, ge=0.0)
    model_config_path: Path | None = None
    base_url: str | None = None
    llm_model_name: str | None = None
    api_key_env: str = Field(default="OPENAI_API_KEY", min_length=1)
    reasoning_effort: str | None = None
    service_tier: str | None = None
    temperature: float = Field(default=1.0, ge=0.0, le=2.0)
    seed: int | None = Field(default=7, ge=0)
    max_tokens: int = Field(default=128_000, ge=1)
    request_timeout_s: float = Field(default=660.0, gt=0.0)
    llm_concurrency: int = Field(default=100, ge=1)
    shell_concurrency: int = Field(default=8, ge=1)


def build_generator(root: Path, output: Path) -> Path:
    """Build the generator binary into ``output`` and return its path."""

    output.parent.mkdir(parents=True, exist_ok=True)
    try:
        completed = subprocess.run(
            ["go", "build", "-o", str(output), "."],
            cwd=root / "generator",
            check=False,
            text=True,
            capture_output=True,
        )
    except FileNotFoundError as error:
        raise SystemExit(
            "cannot find the Go toolchain; install Go or pass --generator"
        ) from error
    if completed.returncode != 0:
        raise SystemExit(
            "cannot build the generator:\n" + completed.stdout + completed.stderr
        )
    return output


def find_run_directory(runs_root: Path) -> Path:
    """Return the lowest numbered run directory under ``runs_root``."""

    candidates = sorted(
        path for path in runs_root.glob("run[0-9][0-9][0-9][0-9]") if path.is_dir()
    )
    if not candidates:
        raise SystemExit(f"no run directory under {runs_root}")
    return candidates[0]


def generator_environment(python: Path) -> dict[str, str]:
    """Return the environment the generator uses for its Python worker."""

    environment = dict(os.environ)
    environment.setdefault("CADQA_PYTHON", str(python))
    return environment


def generator_run_command(
    generator: Path,
    runs_root: Path,
    external_dataset: Path,
    external_dataset_revision: str,
    selection_policy: Path,
    coverage_fixtures: Path,
    cache_dir: Path | None,
    plan_seed: int,
    release_seed: int,
    jobs: int,
    dev_sample: bool,
    checks: Path | None = None,
    log_level: str = "info",
) -> list[str]:
    """Build the ``generator run`` argument list for one reproduction path."""

    command = [
        str(generator),
        "run",
        "--runs-root",
        str(runs_root),
        "--external-dataset",
        str(external_dataset),
        "--external-dataset-revision",
        external_dataset_revision,
        "--selection-policy",
        str(selection_policy),
        "--plan-seed",
        str(plan_seed),
        "--release-seed",
        str(release_seed),
        "--scope",
        "p0",
        "--balance",
        "generator/config/balance.yaml",
        "--scope-constants",
        "generator/config/scope-constants.yaml",
        "--prompts",
        "generator/config/prompts.yaml",
        "--tolerance-policy",
        "generator/config/tolerance.yaml",
        "--coverage-fixtures",
        str(coverage_fixtures),
        "--jobs",
        str(jobs),
        "--shard-count",
        "16",
        "--log-level",
        log_level,
    ]
    if dev_sample:
        command.append("--dev-sample")
    if cache_dir is None:
        command.append("--no-cache")
    else:
        command.extend(["--cache-dir", str(cache_dir)])
    if checks is not None:
        command.extend(["--checks", str(checks)])
    return command


def prompt_only(generator: Path, release: Path, output: Path, root: Path) -> Path:
    """Write the answer-free prompt-only view of a release."""

    output.parent.mkdir(parents=True, exist_ok=True)
    run_checked(
        [
            str(generator),
            "eval",
            "prompt-only",
            "--release",
            str(release),
            "--out",
            str(output),
        ],
        root,
        dict(os.environ),
    )
    return output


def choose_split(prompt_only_path: Path, requested: str | None) -> str:
    """Return the requested split, or the split with the most rows."""

    if requested is not None:
        return requested
    table = pq.read_table(prompt_only_path, columns=["split"])
    counts = Counter(table.column("split").to_pylist())
    if not counts:
        raise SystemExit(f"prompt-only view {prompt_only_path} has no rows")
    if "test" in counts:
        return "test"
    return counts.most_common(1)[0][0]


def write_model_config(path: Path, request: EvaluationRequest) -> Path:
    """Write a model configuration for an OpenAI-compatible endpoint."""

    document: dict[str, Any] = {
        "base_url": request.base_url,
        "model": request.llm_model_name,
        "api_key_env": request.api_key_env,
        "temperature": request.temperature,
        "seed": request.seed,
        "max_tokens": request.max_tokens,
        "request_timeout_s": request.request_timeout_s,
    }
    if request.reasoning_effort is not None:
        document["reasoning_effort"] = request.reasoning_effort
    if request.service_tier is not None:
        document["service_tier"] = request.service_tier
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(yaml.safe_dump(document, sort_keys=True), encoding="utf-8")
    return path


def run_evaluation(request: EvaluationRequest, root: Path) -> Path:
    """Run the Python evaluation runner and return its report path."""

    split = choose_split(request.prompt_only, request.split)
    command = [
        sys.executable,
        "-m",
        "eval",
        "run",
        "--prompt-only",
        str(request.prompt_only),
        "--release",
        str(request.release),
        "--split",
        split,
        "--mode",
        request.mode,
        "--trials",
        str(request.trials),
        "--generator",
        str(request.generator),
        "--out",
        str(request.output),
        "--max-cost-usd",
        str(request.max_cost_usd),
    ]
    if request.limit is not None:
        command.extend(["--limit", str(request.limit)])
    if request.mode != "no_tools":
        if request.mode_env is None:
            raise SystemExit(f"--mode {request.mode} needs --mode-env")
        command.extend(["--mode-env", str(request.mode_env)])
    if request.provider == "scripted":
        command.extend(["--provider", "scripted"])
    else:
        if request.model_config_path is not None:
            model_config = request.model_config_path
        else:
            if not request.base_url or not request.llm_model_name:
                raise SystemExit(
                    "--provider openai needs --base-url and --model-name, "
                    "or --model-config"
                )
            if request.api_key_env not in os.environ:
                raise SystemExit(
                    f"set {request.api_key_env}, or pass --model-config with an "
                    "endpoint that names its own key variable"
                )
            model_config = write_model_config(request.output / "model.toml", request)
        command.extend(
            [
                "--provider",
                "openai",
                "--model",
                str(model_config),
                "--llm-concurrency",
                str(request.llm_concurrency),
                "--shell-concurrency",
                str(request.shell_concurrency),
            ]
        )
    print(f"evaluating split {split} with the {request.provider} provider", flush=True)
    run_checked(command, root, dict(os.environ))
    return request.output / "report.json"


def summarize_release(
    release_parquet: Path, run_directory: Path | None
) -> ReleaseSummary:
    """Read a release table and its manifest into a reviewer summary."""

    table = pq.read_table(release_parquet)
    release_directory = release_parquet.parent
    manifest_path = release_directory / "manifest.json"
    manifest: dict[str, Any] = {}
    if manifest_path.is_file():
        manifest = json.loads(manifest_path.read_text("utf-8"))
    run_manifest = None
    run_mode = None
    if run_directory is not None and (run_directory / "run.json").is_file():
        run_manifest = str(run_directory / "run.json")
        run_mode = json.loads((run_directory / "run.json").read_text("utf-8")).get(
            "run_mode"
        )
    task_ids = (
        table.column("task_id").to_pylist() if "task_id" in table.column_names else []
    )
    split_counts = (
        dict(Counter(table.column("split").to_pylist()))
        if "split" in table.column_names
        else {}
    )
    format_counts = (
        dict(Counter(table.column("answer_format").to_pylist()))
        if "answer_format" in table.column_names
        else {}
    )
    step_counts = (
        dict(Counter(table.column("task_reasoning_step_count").to_pylist()))
        if "task_reasoning_step_count" in table.column_names
        else {}
    )
    return ReleaseSummary(
        release_id=manifest.get("release_id"),
        task_count=int(manifest.get("task_count", len(task_ids))),
        failure_count=int(manifest.get("failure_count", 0)),
        row_count=table.num_rows,
        distinct_task_count=len(set(task_ids)),
        split_counts={str(key): value for key, value in split_counts.items()},
        answer_format_counts={str(key): value for key, value in format_counts.items()},
        task_reasoning_step_counts={
            str(key): value for key, value in step_counts.items()
        },
        run_mode=run_mode,
        release_parquet=str(release_parquet),
        release_manifest=str(manifest_path) if manifest_path.is_file() else None,
        run_manifest=run_manifest,
    )


def release_path_for(run_directory: Path) -> Path:
    """Return the release table a run's ``current`` link points at."""

    current = run_directory / "release" / "current"
    release_directory = current.resolve()
    if not release_directory.is_dir():
        raise SystemExit(f"{run_directory} has no release directory")
    return release_directory / "release.parquet"


def print_summary(summary: ReleaseSummary, extra: dict[str, Any] | None = None) -> None:
    """Print the reviewer summary as one indented JSON document."""

    document = summary.model_dump(mode="json")
    if extra:
        document.update(extra)
    print(json.dumps(document, indent=2, sort_keys=True))


def evaluation_request_from_args(
    args: argparse.Namespace, generator: Path
) -> EvaluationRequest:
    """Build the typed request from the evaluation flags."""

    return EvaluationRequest(
        release=args.release,
        prompt_only=args.prompt_only or Path(),
        output=args.out.resolve() / "eval",
        generator=generator,
        provider=Provider(args.provider),
        mode=HarnessMode(args.mode),
        mode_env=args.mode_env,
        split=args.split,
        trials=args.trials,
        limit=args.limit,
        max_cost_usd=args.max_cost_usd,
        model_config_path=args.model_config,
        base_url=args.base_url,
        llm_model_name=args.model_name,
        api_key_env=args.api_key_env,
        reasoning_effort=args.reasoning_effort,
        service_tier=args.service_tier,
        temperature=args.temperature,
        seed=args.seed,
        max_tokens=args.max_tokens,
        request_timeout_s=args.request_timeout_s,
        llm_concurrency=args.llm_concurrency,
        shell_concurrency=args.shell_concurrency,
    )


def command_quickstart(args: argparse.Namespace) -> int:
    """Run the three-program pipeline and the scripted evaluation."""

    output = args.out.resolve()
    if output.exists() and not args.keep:
        shutil.rmtree(output)
    output.mkdir(parents=True, exist_ok=True)
    generator = args.generator or build_generator(REPO_ROOT, output / "generator")
    pool: PipelinePool = load_pipeline_pool()
    inputs: PipelineInputs = write_pipeline_inputs(pool, output / "inputs")
    command = generator_run_command(
        generator=generator,
        runs_root=output / "runs",
        external_dataset=inputs.external_dataset,
        external_dataset_revision=pool.cache_revision,
        selection_policy=inputs.selection_policy,
        coverage_fixtures=inputs.coverage_fixtures,
        cache_dir=None,
        plan_seed=inputs.plan_seed,
        release_seed=inputs.release_seed,
        jobs=1,
        dev_sample=False,
        checks=SKELETON_CHECKS,
        log_level=args.log_level,
    )
    run_checked(command, REPO_ROOT, generator_environment(args.python))
    run_directory = find_run_directory(output / "runs")
    release = release_path_for(run_directory)
    prompt_only_path = prompt_only(
        generator, release, output / "prompt-only.parquet", REPO_ROOT
    )
    report = run_evaluation(
        EvaluationRequest(
            release=release,
            prompt_only=prompt_only_path,
            output=output / "eval",
            generator=generator,
            provider="scripted",
            mode="no_tools",
            trials=1,
            limit=5,
            max_cost_usd=0.0,
        ),
        REPO_ROOT,
    )
    print_summary(
        summarize_release(release, run_directory),
        {
            "command": "quickstart",
            "run_directory": str(run_directory),
            "prompt_only": str(prompt_only_path),
            "eval_report": str(report),
            "review_command": review_command_line("--run", run_directory),
        },
    )
    return 0


def command_dev_sample(args: argparse.Namespace) -> int:
    """Run the production dev sample over the pinned 100-program slice."""

    output = args.out.resolve()
    if output.exists() and not args.keep:
        shutil.rmtree(output)
    output.mkdir(parents=True, exist_ok=True)
    generator = args.generator or build_generator(REPO_ROOT, output / "generator")
    manifest = PoolManifest.model_validate_json(
        args.pool_manifest.resolve().read_text("utf-8")
    )
    selection = args.selection.resolve()
    if args.pool is not None:
        external = args.pool.resolve()
    elif args.pool_repo is not None:
        external = download_pool(
            repo=args.pool_repo,
            revision=args.pool_revision,
            file_name=manifest.pool_file or CAD_EVOLVE_FILE,
            destination=output / "inputs" / CAD_EVOLVE_FILE,
        )
        if not pinned_pool_is_valid(external, manifest):
            raise SystemExit(
                f"downloaded pool {external} does not match the pinned manifest"
            )
    else:
        external = fetch_pinned_pool(
            manifest,
            output / "inputs" / CAD_EVOLVE_FILE,
        )
    command = generator_run_command(
        generator=generator,
        runs_root=output / "runs",
        external_dataset=external,
        external_dataset_revision=manifest.cache_revision,
        selection_policy=selection,
        coverage_fixtures=COVERAGE_FIXTURES,
        cache_dir=None if args.no_cache else args.cache_dir.resolve(),
        plan_seed=args.plan_seed,
        release_seed=args.release_seed,
        jobs=args.jobs,
        dev_sample=True,
        log_level=args.log_level,
    )
    run_checked(command, REPO_ROOT, generator_environment(args.python))
    run_directory = find_run_directory(output / "runs")
    release = release_path_for(run_directory)
    print_summary(
        summarize_release(release, run_directory),
        {
            "command": "dev-sample",
            "run_directory": str(run_directory),
            "review_command": review_command_line("--run", run_directory),
        },
    )
    return 0


def command_eval(args: argparse.Namespace) -> int:
    """Run the LLM model evaluation against one release."""

    output = args.out.resolve()
    output.mkdir(parents=True, exist_ok=True)
    generator = args.generator or build_generator(REPO_ROOT, output / "generator")
    release = args.release.resolve()
    if release.is_dir():
        release = release / "release.parquet"
    if args.prompt_only is None:
        prompt_only_path = prompt_only(
            generator, release, output / "prompt-only.parquet", REPO_ROOT
        )
    else:
        prompt_only_path = args.prompt_only.resolve()
    request = evaluation_request_from_args(args, generator)
    request.release = release
    request.prompt_only = prompt_only_path
    request.generator = generator
    report = run_evaluation(request, REPO_ROOT)
    print(
        json.dumps(
            {
                "command": "eval",
                "release": str(release),
                "prompt_only": str(prompt_only_path),
                "eval_report": str(report),
                "review_command": review_command_line(
                    "--release", release, eval_run=request.output
                ),
            },
            indent=2,
            sort_keys=True,
        )
    )
    return 0


def command_verify(args: argparse.Namespace) -> int:
    """Print the counts and identities of a run or release."""

    if args.run is not None:
        run_directory = args.run
        release = release_path_for(run_directory)
    else:
        release = args.release
        if release.is_dir():
            release = release / "release.parquet"
        run_directory = None
    summary = summarize_release(release, run_directory)
    failures = []
    if summary.row_count == 0:
        failures.append("release has no rows")
    if summary.distinct_task_count != summary.row_count:
        failures.append("release has duplicate task ids")
    if summary.task_count != summary.row_count:
        failures.append("release manifest task_count disagrees with the table")
    print_summary(summary, {"command": "verify", "failures": failures})
    return 1 if failures else 0


def command_prepare_pool(args: argparse.Namespace) -> int:
    """Slice a local cache to the selected programs and print the upload hint."""

    manifest = prepare_pool(
        full_cache=args.full_cache,
        selection_part=args.selection,
        manifest_path=args.manifest,
        pool_path=args.pool,
    )
    if args.pool is not None:
        repository = manifest.pool_repo or manifest.hf_repo
        file_name = manifest.pool_file or args.pool.name
        print(
            "upload with:\n"
            f"  hf upload {repository} {args.pool} {file_name} --repo-type dataset"
        )
    return 0


def add_evaluation_flags(parser: argparse.ArgumentParser) -> None:
    """Add the flags the evaluation runner reads."""

    parser.add_argument(
        "--provider",
        choices=[provider.value for provider in Provider],
        default="scripted",
    )
    parser.add_argument(
        "--mode", choices=[mode.value for mode in HarnessMode], default="no_tools"
    )
    parser.add_argument("--mode-env", type=Path)
    parser.add_argument("--split", default=None)
    parser.add_argument("--trials", type=int, default=1)
    parser.add_argument("--limit", type=int)
    parser.add_argument("--max-cost-usd", type=float, default=40.0)
    parser.add_argument("--model-config", type=Path)
    parser.add_argument("--base-url")
    parser.add_argument("--model-name")
    parser.add_argument("--api-key-env", default="OPENAI_API_KEY")
    parser.add_argument("--reasoning-effort")
    parser.add_argument("--service-tier")
    parser.add_argument("--temperature", type=float, default=1.0)
    parser.add_argument("--seed", type=int, default=7)
    parser.add_argument("--max-tokens", type=int, default=128_000)
    parser.add_argument("--request-timeout-s", type=float, default=660.0)
    parser.add_argument("--llm-concurrency", type=int, default=100)
    parser.add_argument("--shell-concurrency", type=int, default=8)


def add_output_flag(parser: argparse.ArgumentParser, name: str) -> None:
    """Add the defaulted output directory for one subcommand."""

    parser.add_argument(
        "--out",
        type=Path,
        default=REPRODUCTION_ROOT / name,
        help=f"output directory (default: {REPRODUCTION_ROOT / name})",
    )


def parser() -> argparse.ArgumentParser:
    """Build the command line parser."""

    root = argparse.ArgumentParser(description=__doc__)
    subparsers = root.add_subparsers(dest="command", required=True)

    quickstart = subparsers.add_parser(
        "quickstart", help="three-program trial run of the whole pipeline"
    )
    add_output_flag(quickstart, "quickstart")
    quickstart.add_argument(
        "--keep", action="store_true", help="resume the previous output"
    )
    quickstart.add_argument("--generator", type=Path)
    quickstart.add_argument("--python", type=Path, default=Path(sys.executable))
    quickstart.add_argument("--log-level", default="info")
    quickstart.set_defaults(handler=command_quickstart)

    dev = subparsers.add_parser("dev-sample", help="100-program production dev sample")
    add_output_flag(dev, "dev-sample")
    dev.add_argument("--keep", action="store_true", help="resume the previous output")
    dev.add_argument("--generator", type=Path)
    dev.add_argument("--python", type=Path, default=Path(sys.executable))
    dev.add_argument("--pool", type=Path, help="local pool parquet to use instead")
    dev.add_argument("--pool-manifest", type=Path, default=DEV_SAMPLE_POOL)
    dev.add_argument("--pool-repo", help="Hugging Face dataset repository")
    dev.add_argument("--pool-revision", help="Hugging Face revision")
    dev.add_argument("--selection", type=Path, default=DEV_SAMPLE_SELECTION)
    dev.add_argument("--plan-seed", type=int, default=7)
    dev.add_argument("--release-seed", type=int, default=7)
    dev.add_argument("--jobs", type=int, default=4)
    dev.add_argument("--cache-dir", type=Path, default=REPO_ROOT / "runs" / "cache")
    dev.add_argument("--no-cache", action="store_true")
    dev.add_argument("--log-level", default="info")
    dev.set_defaults(handler=command_dev_sample)

    evaluate = subparsers.add_parser("eval", help="run the LLM model evaluation")
    add_output_flag(evaluate, "eval")
    evaluate.add_argument("--release", type=Path, required=True)
    evaluate.add_argument("--prompt-only", type=Path)
    evaluate.add_argument("--generator", type=Path)
    add_evaluation_flags(evaluate)
    evaluate.set_defaults(handler=command_eval)

    verify = subparsers.add_parser("verify", help="print a run or release summary")
    group = verify.add_mutually_exclusive_group(required=True)
    group.add_argument("--run", type=Path)
    group.add_argument("--release", type=Path)
    verify.set_defaults(handler=command_verify)

    review = subparsers.add_parser(
        "review", help="serve a run or release in the dataset browser"
    )
    add_review_flags(review)
    review.set_defaults(handler=command_review)

    prepare = subparsers.add_parser(
        "prepare-pool", help="slice a local cache for upload"
    )
    prepare.add_argument("--full-cache", type=Path, required=True)
    prepare.add_argument("--selection", type=Path, required=True)
    prepare.add_argument("--manifest", type=Path, default=DEV_SAMPLE_POOL)
    prepare.add_argument("--pool", type=Path)
    prepare.set_defaults(handler=command_prepare_pool)
    return root


def main(argv: Sequence[str] | None = None) -> int:
    """Run one subcommand and return its exit code."""

    args = parser().parse_args(argv)
    return args.handler(args)


if __name__ == "__main__":
    raise SystemExit(main())
