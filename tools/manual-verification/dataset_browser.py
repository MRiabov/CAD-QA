"""Local dataset browser over one task-row schema.

The browser serves the JSON API the Vite+ app in ``dataset-browser/`` reads, and
serves the built app when ``dataset-browser/dist`` exists. It reads one
``release.parquet`` or the checked-in task-construction oracles, maps both into
one ``TaskRow``, paginates the task list, and tessellates a task's final solid
state on demand. One tessellation is cached per program, so tasks that share a
program share a scene.

Run the API and the Vite dev server separately while developing::

    uv run python tools/manual-verification/dataset_browser.py \
        --release runs/run0001/05-validate-and-export-release/current

    uv run python tools/manual-verification/dataset_browser.py \
        --oracles docs/dataset/implementation/pipeline/testing/oracles/task-construction

    cd tools/manual-verification/dataset-browser && pnpm dev

For a single-command review, build the app once and open the API origin::

    cd tools/manual-verification/dataset-browser && pnpm build
    uv run python tools/manual-verification/dataset_browser.py --release ...

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

import argparse
import getpass
import json
import logging
import mimetypes
import random
import threading
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any, override
from urllib.parse import parse_qs, unquote, urlparse

from pydantic import ValidationError
from task_oracles import load_oracle_rows
from task_release import (
    Facets,
    ReviewRequest,
    ReviewStore,
    TaskDetail,
    TaskPage,
    TaskRow,
    default_review_ledger_path,
    detail,
    execute_program,
    load_definition_hashes,
    load_release_rows,
    release_run_dir,
    release_table_path,
    summary,
)
from task_scene import SCENE_VERSION, ScenePayload, scene_digest, scene_from_shape

LOGGER = logging.getLogger("cadqa.dataset_browser")
MAX_PAGE_SIZE = 200

FALLBACK_HTML = """<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>CAD-QA dataset browser</title></head>
<body style="font-family:system-ui;padding:2rem;max-width:46rem">
<h1>Dataset browser is not built</h1>
<p>The API is running, but <code>dataset-browser/dist</code> does not exist.</p>
<p>Build it once with <code>pnpm install &amp;&amp; pnpm build</code> in
<code>tools/manual-verification/dataset-browser</code>, then reload.</p>
<p>For live development run <code>pnpm dev</code> in the same folder and open
the Vite URL. The API is under <code>/api</code>.</p>
</body>
</html>
"""


class BadRequest(ValueError):
    """A request parameter is outside its allowed form."""


class TaskIndex:
    """One row input, its task list, and its scene cache.

    Both inputs map into ``TaskRow``, so the index and the frontend see one
    schema. A gold row has no prompt and carries the record for the detail
    panel.
    """

    def __init__(
        self,
        rows: list[TaskRow],
        cache_dir: Path,
        input_kind: str,
        review_store: ReviewStore | None = None,
    ) -> None:
        self.rows = rows
        self.cache_dir = cache_dir
        self.by_id = {row.task_id: row for row in rows}
        self.scene_lock = threading.Lock()
        self.facets = Facets(
            task_count=len(self.rows),
            input_kind=input_kind,
            splits=sorted({row.split for row in self.rows}),
            subsets=sorted({row.subset for row in self.rows}),
            target_categories=sorted({row.target_category for row in self.rows}),
            answer_meanings=sorted({row.answer_meaning for row in self.rows}),
            review_enabled=review_store.enabled if review_store is not None else False,
            review_reason=(
                review_store.reason
                if review_store is not None
                else "gold mode is read-only"
            ),
        )

    def page(
        self,
        *,
        offset: int,
        limit: int,
        search: str,
        split: str,
        subset: str,
        target_category: str,
        answer_meaning: str,
        order: str,
        seed: str,
    ) -> TaskPage:
        """Filter, order, and slice the task list."""

        rows = self.rows
        if search:
            needle = search.lower()
            rows = [
                row
                for row in rows
                if needle in row.task_id.lower()
                or needle in row.program_id.lower()
                or needle in row.target_category.lower()
                or needle in row.answer_meaning.lower()
                or needle in row.answer.lower()
                or needle in row.preview.lower()
                or (row.prompt is not None and needle in row.prompt.lower())
            ]
        if split:
            rows = [row for row in rows if row.split == split]
        if subset:
            rows = [row for row in rows if row.subset == subset]
        if target_category:
            rows = [row for row in rows if row.target_category == target_category]
        if answer_meaning:
            rows = [row for row in rows if row.answer_meaning == answer_meaning]
        if order == "random":
            rows = list(rows)
            random.Random(seed).shuffle(rows)
        total = len(rows)
        window = rows[offset : offset + limit]
        return TaskPage(
            total=total,
            offset=offset,
            limit=limit,
            tasks=[summary(row) for row in window],
        )

    def detail(self, task_id: str) -> TaskDetail:
        """The detail payload for one task."""

        row = self.by_id.get(task_id)
        if row is None:
            raise KeyError(task_id)
        return detail(row)

    def scene(self, task_id: str) -> ScenePayload:
        """The tessellated final solid state, cached by program."""

        row = self.by_id.get(task_id)
        if row is None:
            raise KeyError(task_id)
        cache_path = self.cache_dir / f"{row.program_sha256}-v{SCENE_VERSION}.json"
        if cache_path.exists():
            return ScenePayload.model_validate_json(
                cache_path.read_text(encoding="utf-8")
            )
        with self.scene_lock:
            if cache_path.exists():
                return ScenePayload.model_validate_json(
                    cache_path.read_text(encoding="utf-8")
                )
            shape = execute_program(row.program)
            payload = scene_from_shape(shape)
            cache_path.parent.mkdir(parents=True, exist_ok=True)
            temporary = cache_path.with_suffix(".tmp")
            temporary.write_text(payload.model_dump_json(), encoding="utf-8")
            temporary.replace(cache_path)
            return payload


def _int_param(query: dict[str, list[str]], name: str, default: int) -> int:
    raw = query.get(name, [""])[0] or str(default)
    try:
        return int(raw)
    except ValueError as error:
        raise BadRequest(f"{name} must be an integer") from error


def _str_param(query: dict[str, list[str]], name: str, default: str = "") -> str:
    return query.get(name, [default])[0] or default


class DatasetBrowserHandler(BaseHTTPRequestHandler):
    """The JSON API and the static app."""

    server_version = "CADQADatasetBrowser/1"
    index: TaskIndex
    web_dist: Path
    review_store: ReviewStore | None = None

    def do_GET(self) -> None:
        parsed = urlparse(self.path)
        path = unquote(parsed.path)
        try:
            if path == "/api/facets":
                self._send_json(self.index.facets.model_dump())
            elif path == "/api/reviews":
                task_id = _str_param(parse_qs(parsed.query), "task_id")
                if not task_id:
                    raise BadRequest("task_id is required")
                review = (
                    self.review_store.latest(task_id)
                    if self.review_store is not None
                    else None
                )
                self._send_json(
                    {
                        "task_id": task_id,
                        "review": review.model_dump(mode="json") if review else None,
                    }
                )
            elif path == "/api/tasks":
                self._send_json(self._tasks(parse_qs(parsed.query)).model_dump())
            elif path.startswith("/api/tasks/") and path.endswith("/scene"):
                task_id = path[len("/api/tasks/") : -len("/scene")]
                self._send_json(self.index.scene(task_id).model_dump())
            elif path.startswith("/api/tasks/"):
                task_id = path[len("/api/tasks/") :]
                self._send_json(self.index.detail(task_id).model_dump())
            else:
                self._serve_static(path)
        except BadRequest as error:
            self._send_error(HTTPStatus.BAD_REQUEST, str(error))
        except KeyError:
            self._send_error(HTTPStatus.NOT_FOUND, "task not found")
        except Exception as error:
            LOGGER.exception("request failed: %s", path)
            self._send_error(HTTPStatus.INTERNAL_SERVER_ERROR, str(error))

    def do_POST(self) -> None:
        parsed = urlparse(self.path)
        path = unquote(parsed.path)
        try:
            if path != "/api/reviews":
                self._send_error(HTTPStatus.NOT_FOUND, "file not found")
                return
            store = self.review_store
            if store is None or not store.enabled:
                reason = store.reason if store is not None else "gold mode is read-only"
                raise BadRequest(reason or "review is unavailable")
            length = int(self.headers.get("Content-Length", "0"))
            body = json.loads(self.rfile.read(length) or b"{}")
            request = ReviewRequest.model_validate(body)
            row = self.index.by_id.get(request.task_id)
            if row is None:
                self._send_error(HTTPStatus.NOT_FOUND, "task not found")
                return
            scene = self.index.scene(row.task_id)
            digest = scene_digest(scene)
            if request.scene_sha256 is not None and request.scene_sha256 != digest:
                raise BadRequest("scene_sha256 does not match the served scene")
            if (
                request.scene_version is not None
                and request.scene_version != scene.scene_version
            ):
                raise BadRequest("scene_version does not match the served scene")
            review = store.append(
                row,
                request.verdict,
                request.defect_note,
                digest,
                scene.scene_version,
            )
            self._send_json(review.model_dump(mode="json"), status=HTTPStatus.CREATED)
        except (BadRequest, ValidationError, ValueError) as error:
            self._send_error(HTTPStatus.BAD_REQUEST, str(error))
        except Exception as error:
            LOGGER.exception("request failed: %s", path)
            self._send_error(HTTPStatus.INTERNAL_SERVER_ERROR, str(error))

    def _tasks(self, query: dict[str, list[str]]) -> TaskPage:
        limit = _int_param(query, "limit", 50)
        limit = max(1, min(limit, MAX_PAGE_SIZE))
        offset = max(0, _int_param(query, "offset", 0))
        return self.index.page(
            offset=offset,
            limit=limit,
            search=_str_param(query, "search"),
            split=_str_param(query, "split"),
            subset=_str_param(query, "subset"),
            target_category=_str_param(query, "target_category"),
            answer_meaning=_str_param(query, "answer_meaning"),
            order=_str_param(query, "order", "file"),
            seed=_str_param(query, "seed", "0"),
        )

    def _serve_static(self, path: str) -> None:
        root = self.web_dist.resolve()
        if not root.is_dir():
            self._send_html(FALLBACK_HTML)
            return
        relative = path.lstrip("/") or "index.html"
        candidate = (root / relative).resolve()
        if not candidate.is_relative_to(root) or not candidate.is_file():
            if path.startswith("/assets/") or Path(path).suffix:
                self._send_error(HTTPStatus.NOT_FOUND, "file not found")
                return
            candidate = root / "index.html"
        if not candidate.is_file():
            self._send_error(HTTPStatus.NOT_FOUND, "app not built")
            return
        content_type = (
            mimetypes.guess_type(candidate.name)[0] or "application/octet-stream"
        )
        self._send_bytes(candidate.read_bytes(), content_type)

    def _send_json(self, value: Any, *, status: HTTPStatus = HTTPStatus.OK) -> None:
        body = json.dumps(value, separators=(",", ":")).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("Access-Control-Allow-Origin", "*")
        self.end_headers()
        self.wfile.write(body)

    def _send_html(self, value: str) -> None:
        self._send_bytes(value.encode("utf-8"), "text/html; charset=utf-8")

    def _send_bytes(self, body: bytes, content_type: str) -> None:
        self.send_response(HTTPStatus.OK)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def _send_error(self, status: HTTPStatus, message: str) -> None:
        self._send_json({"error": message}, status=status)

    @override
    def log_message(self, format: str, *args: Any) -> None:
        LOGGER.info("%s - %s", self.address_string(), format % args)


def build_handler(
    index: TaskIndex,
    web_dist: Path,
    review_store: ReviewStore | None = None,
) -> type[DatasetBrowserHandler]:
    """Bind one task index, web build, and review ledger to a handler class."""

    return type(
        "BoundDatasetBrowserHandler",
        (DatasetBrowserHandler,),
        {"index": index, "web_dist": web_dist, "review_store": review_store},
    )


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
    inputs = parser.add_mutually_exclusive_group(required=True)
    inputs.add_argument(
        "--release",
        type=Path,
        help="release directory, current symlink, or release.parquet",
    )
    inputs.add_argument(
        "--oracles",
        type=Path,
        help="directory of task-construction gold records",
    )
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8765)
    parser.add_argument(
        "--cache-dir",
        type=Path,
        default=Path("runs/manual_verification/dataset_browser/cache"),
        help="scene cache; one JSON per program",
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
        help="task-definition parts used to key the review ledger",
    )
    parser.add_argument(
        "--review-ledger",
        type=Path,
        help="review ledger path; defaults to the run's 05 stage directory",
    )
    parser.add_argument(
        "--reviewer",
        default=getpass.getuser(),
        help="reviewer name recorded in the ledger",
    )
    return parser


def build_review_store(args: argparse.Namespace) -> ReviewStore:
    """Resolve the definition parts and ledger path for one release."""

    definitions = args.definitions
    if definitions is None:
        run_dir = release_run_dir(args.release)
        if run_dir is not None:
            candidate = run_dir / "03b-construct-task-definitions"
            if candidate.is_dir():
                definitions = candidate
    hashes = load_definition_hashes(definitions) if definitions is not None else {}
    ledger = args.review_ledger or default_review_ledger_path(args.release)
    return ReviewStore(ledger, hashes, args.reviewer)


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)s %(name)s: %(message)s",
    )
    review_store: ReviewStore | None = None
    if args.oracles is not None:
        rows = load_oracle_rows(args.oracles)
        index = TaskIndex(rows, args.cache_dir, input_kind="gold")
        input_line = f"Gold oracles: {args.oracles}"
        title = "CAD-QA gold oracle review"
    else:
        table_path = release_table_path(args.release)
        rows = load_release_rows(table_path)
        review_store = build_review_store(args)
        index = TaskIndex(
            rows,
            args.cache_dir,
            input_kind="release",
            review_store=review_store,
        )
        input_line = f"Release table: {table_path}"
        title = "CAD-QA dataset browser"
    server = ThreadingHTTPServer(
        (args.host, args.port),
        build_handler(index, args.web_dist, review_store),
    )
    url = f"http://{args.host}:{server.server_port}"
    built = "built" if args.web_dist.is_dir() else "not built; run pnpm build"
    print(f"Serving {title} at {url}")
    print(input_line)
    print(f"Rows: {len(index.rows)}")
    print(f"Scene cache: {args.cache_dir}")
    print(f"Web app: {args.web_dist} ({built})")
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


if __name__ == "__main__":
    raise SystemExit(main())
