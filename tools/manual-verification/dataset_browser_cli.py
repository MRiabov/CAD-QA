"""The dataset browser's command line: the flags and the server start.

``dataset_browser`` owns the task index, the HTTP handler, and the input
readers. This module owns the flags and the one command that starts the server,
so the library module stays under the repository's file-length ceiling and the
script entry point remains ``dataset_browser.py``.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import argparse
import getpass
import logging
from http.server import ThreadingHTTPServer
from pathlib import Path

from dataset_browser import (
    TaskIndex,
    build_balance,
    build_handler,
    build_queue,
    build_review_store,
    build_support,
    default_ledger_path,
    load_definitions,
    run_artifact,
    run_ledger_path,
    run_mode_of,
)
from task_bindings import GraphIndex, graph_entity_paths
from task_eval_traces import EvalTraceIndex
from task_ledger_store import LedgerStore
from task_oracles import GoldStore, load_oracle_rows
from task_release import (
    ReviewStore,
    load_release_rows,
    load_run_rows,
    release_run_dir,
    release_table_path,
    resolve_run_dir,
)
from task_review_queue import GoldReviewQueue


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Local dataset browser over one task-row schema."
    )
    inputs = parser.add_mutually_exclusive_group(required=True)
    inputs.add_argument(
        "--run",
        type=Path,
        help="run directory whose 04 rendered parts are the review table",
    )
    inputs.add_argument(
        "--release",
        type=Path,
        help="exported release directory, current symlink, or release.parquet",
    )
    inputs.add_argument(
        "--oracles",
        type=Path,
        help="directory of task-construction gold records",
    )
    parser.add_argument(
        "--oracles-recursive",
        action="store_true",
        help=(
            "also load gold records in subdirectories, so the P0 parent and "
            "the P1 design set share one review queue"
        ),
    )
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8765)
    parser.add_argument(
        "--cache-dir",
        type=Path,
        default=Path("runs/manual_verification/dataset_browser/cache"),
        help="scene cache; one JSON per program and definition",
    )
    parser.add_argument(
        "--web-dist",
        type=Path,
        default=Path(__file__).with_name("dataset-browser") / "dist",
        help="built Vite+ app to serve",
    )
    parser.add_argument(
        "--definitions",
        type=Path,
        help="task-definition parts used to key the review ledger and scene",
    )
    parser.add_argument(
        "--review-ledger",
        type=Path,
        help="review ledger path; defaults to the run's 05 pipeline stage directory",
    )
    parser.add_argument(
        "--reviewer",
        default=getpass.getuser(),
        help="reviewer name recorded in the ledger",
    )
    parser.add_argument(
        "--support-table",
        type=Path,
        help="task reasoning step support table for the review queue",
    )
    parser.add_argument(
        "--balance",
        type=Path,
        help=(
            "balance policy the Distribution view compares against; defaults to "
            "the run's implementation scope under generator/config, or p1"
        ),
    )
    parser.add_argument(
        "--graph",
        type=Path,
        help="02c CAD graph entities directory used for clue colours",
    )
    parser.add_argument(
        "--absence-ledger",
        type=Path,
        help="absence ledger path; defaults to the release or run directory",
    )
    parser.add_argument(
        "--residual-ledger",
        type=Path,
        help="geometry residual ledger path; defaults to the release or run directory",
    )
    parser.add_argument(
        "--target-ledger",
        type=Path,
        help="live target ledger JSON; defaults to the run's 03a pipeline stage directory",
    )
    parser.add_argument(
        "--release-selection",
        type=Path,
        help="release selection JSON; defaults to the run's 03d pipeline stage directory",
    )
    parser.add_argument(
        "--eval-run",
        type=Path,
        action="append",
        default=[],
        metavar="DIR",
        help=(
            "evaluation run directory whose transcripts and grades the trace "
            "pane reads; repeat to compare runs"
        ),
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)s %(name)s: %(message)s",
    )
    review_store: ReviewStore | None = None
    gold_store: GoldStore | None = None
    ledger_store = LedgerStore(None, None)
    graph: GraphIndex | None = None
    try:
        eval_traces = EvalTraceIndex(args.eval_run)
    except Exception as error:
        raise SystemExit(f"cannot read evaluation run: {error}") from error
    if args.oracles_recursive and args.oracles is None:
        raise SystemExit("--oracles-recursive needs --oracles")
    if args.oracles is not None:
        rows = load_oracle_rows(args.oracles, recursive=args.oracles_recursive)
        gold_store = GoldStore(
            args.oracles, args.reviewer, recursive=args.oracles_recursive
        )
        index = TaskIndex(
            rows,
            args.cache_dir,
            input_kind="gold",
            gold_store=gold_store,
            review_queue=GoldReviewQueue(rows),
            eval_traces=eval_traces,
            input_path=str(args.oracles),
            support_reason="gold records have no support table",
        )
        input_line = f"Gold oracles: {args.oracles}"
        title = "CAD-QA gold oracle review"
        queue_line = "Review queue: unreviewed records first"
    else:
        if args.run is not None:
            run_dir = resolve_run_dir(args.run)
            rows, table_path = load_run_rows(run_dir)
            input_line = f"Run rendered table: {table_path}"
        else:
            run_dir = release_run_dir(args.release)
            table_path = release_table_path(args.release)
            rows = load_release_rows(table_path)
            input_line = f"Release table: {table_path}"
        definitions = load_definitions(args, run_dir)
        if args.graph is not None:
            graph = GraphIndex(graph_entity_paths(args.graph))
        review_store = build_review_store(args, definitions, run_dir)
        support, support_reason = build_support(args, run_dir)
        balance, balance_path = build_balance(args, run_dir, "release")
        mode = run_mode_of(run_dir)
        queue, queue_reason = build_queue(rows, review_store, run_dir)
        index = TaskIndex(
            rows,
            args.cache_dir,
            input_kind="release",
            review_store=review_store,
            definitions=definitions,
            graph=graph,
            review_queue=queue,
            queue_reason=queue_reason,
            eval_traces=eval_traces,
            input_path=str(table_path),
            support=support,
            support_reason=support_reason,
            balance=balance,
            balance_path=balance_path,
            run_mode=mode,
        )
        if args.run is not None:
            absence_path = args.absence_ledger or run_ledger_path(
                run_dir, "absence-ledger.parquet"
            )
            residual_path = args.residual_ledger or run_ledger_path(
                run_dir, "residual-ledger.parquet"
            )
        else:
            absence_path = args.absence_ledger or default_ledger_path(
                args.release, "absence-ledger.parquet"
            )
            residual_path = args.residual_ledger or default_ledger_path(
                args.release, "residual-ledger.parquet"
            )
        ledger_store = LedgerStore(
            absence_path,
            residual_path,
            args.target_ledger
            or run_artifact(run_dir, "03a-allocate-task-quotas/target-ledger.json"),
            args.release_selection
            or run_artifact(run_dir, "03d-select-release-tasks/release-selection.json"),
        )
        title = "CAD-QA dataset browser"
        queue_line = (
            "Review queue: available"
            if queue is not None
            else f"Review queue: unavailable ({queue_reason})"
        )
    server = ThreadingHTTPServer(
        (args.host, args.port),
        build_handler(
            index,
            args.web_dist,
            review_store,
            ledger_store,
            eval_traces,
        ),
    )
    url = f"http://{args.host}:{server.server_port}"
    built = "built" if args.web_dist.is_dir() else "not built; run pnpm build"
    print(f"Serving {title} at {url}")
    print(input_line)
    print(f"Rows: {len(index.rows)}")
    print(queue_line)
    support_view = index.support_table()
    if support_view.available:
        total = support_view.supported_count + support_view.unsupported_count
        print(
            f"Support table: {support_view.supported_count} / {total} cells "
            f"supported ({support_view.open_count} open, "
            f"{support_view.structural_count} structural)"
        )
    else:
        print(f"Support table: unavailable ({support_view.reason})")
    print(f"Balance policy: {index.balance_path or 'unavailable'}")
    if args.oracles is not None:
        print("Clue colours: from the record's entity descriptors")
    else:
        print(f"Clue colours: {'available' if graph is not None else 'neutral scene'}")
    print(f"Scene cache: {args.cache_dir}")
    print(
        "Eval traces: "
        + (
            f"{len(eval_traces.runs)} run(s)"
            if eval_traces.available
            else "disabled (no --eval-run)"
        )
    )
    print(f"Web app: {args.web_dist} ({built})")
    if gold_store is not None:
        print(f"Review: accept/reject as {gold_store.reviewer}")
    else:
        print(
            f"Review: {'enabled' if review_store and review_store.enabled else 'read-only'}"
        )
    if review_store is not None and review_store.reason is not None:
        print(f"Review unavailable: {review_store.reason}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\nStopping dataset browser")
    finally:
        server.server_close()
    return 0
