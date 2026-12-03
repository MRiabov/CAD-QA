"""Local dataset browser over one task-row schema.

The browser serves the JSON API the Vite+ app in ``dataset-browser/`` reads, and
serves the built app when ``dataset-browser/dist`` exists. It reads a fresh
run's ``04`` rendered parts, an exported ``release.parquet``, or the checked-in
task-construction oracles, maps all three into one ``TaskRow``, paginates the
task list, orders the coverage-gap review queue, and tessellates a task's final
solid state on demand. One scene is cached per program and task definition, or
per gold record's scene inputs, so tasks that share both share a scene.

Run the API and the Vite dev server separately while developing::

    uv run python tools/manual-verification/dataset_browser.py \
        --run runs/run0001 \
        --graph runs/run0001/02c-build-cad-graph/parts

    uv run python tools/manual-verification/dataset_browser.py \
        --release runs/run0001/05-validate-and-export-release/current \
        --graph runs/run0001/02c-build-cad-graph/parts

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
from task_bindings import (
    GraphIndex,
    TaskDefinitionRow,
    build_highlights,
    definition_hashes,
    graph_entity_paths,
    load_task_definitions,
)
from task_distribution import TaskDistribution, build_distribution
from task_eval_traces import EvalTraceIndex, task_trace, task_traces
from task_filters import (
    BadRequest,
    ClueMatch,
    TaskFilter,
    filters_from_query,
    int_param,
    str_param,
)
from task_ledgers import (
    AbsenceLedgerPage,
    AbsenceLedgerRow,
    ReleaseSelection,
    ReleaseSelectionPage,
    ResidualLedgerPage,
    ResidualLedgerRow,
    TargetLedgerPage,
    TargetLedgerRow,
    absence_page,
    load_absence_ledger,
    load_release_selection,
    load_residual_ledger,
    load_target_ledger,
    release_selection_page,
    residual_page,
    target_ledger_page,
)
from task_operations import operations_of_definition
from task_oracle_highlights import oracle_highlights
from task_oracles import (
    GoldStore,
    GoldVerdictRequest,
    load_oracle_rows,
    oracle_diagnostics,
    oracle_scene_sha256,
)
from task_release import (
    Facets,
    GoldProgress,
    ReviewRequest,
    ReviewStore,
    RowReviewState,
    TaskDetail,
    TaskPage,
    TaskReview,
    TaskRow,
    detail,
    execute_program,
    load_release_rows,
    load_run_rows,
    release_run_dir,
    release_table_path,
    resolve_run_dir,
    summary,
)
from task_review_queue import (
    NO_CLUE,
    GoldReviewQueue,
    ReviewCoverage,
    ReviewQueue,
    ReviewQueuePage,
    SupportTable,
    load_support_table,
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


class LedgerStore:
    """The read-only control records the browser shows."""

    def __init__(
        self,
        absence_path: Path | None,
        residual_path: Path | None,
        target_ledger_path: Path | None = None,
        selection_path: Path | None = None,
    ) -> None:
        self.absence_path = absence_path
        self.residual_path = residual_path
        self.target_ledger_path = target_ledger_path
        self.selection_path = selection_path
        self.absence_rows: list[AbsenceLedgerRow] | None = (
            load_absence_ledger(absence_path) if absence_path is not None else None
        )
        self.residual_rows: list[ResidualLedgerRow] | None = (
            load_residual_ledger(residual_path) if residual_path is not None else None
        )
        self.target_ledger_rows: list[TargetLedgerRow] | None = (
            load_target_ledger(target_ledger_path)
            if target_ledger_path is not None
            else None
        )
        self.selection: ReleaseSelection | None = (
            load_release_selection(selection_path)
            if selection_path is not None
            else None
        )

    def absence(self, *, offset: int, limit: int) -> AbsenceLedgerPage:
        if self.absence_path is None:
            return AbsenceLedgerPage(
                available=False,
                path="",
                reason="the derived ledgers are unavailable in gold mode",
                total=0,
                offset=offset,
                limit=limit,
            )
        return absence_page(
            self.absence_path, self.absence_rows, offset=offset, limit=limit
        )

    def residual(self, *, offset: int, limit: int) -> ResidualLedgerPage:
        if self.residual_path is None:
            return ResidualLedgerPage(
                available=False,
                path="",
                reason="the derived ledgers are unavailable in gold mode",
                total=0,
                offset=offset,
                limit=limit,
            )
        return residual_page(
            self.residual_path, self.residual_rows, offset=offset, limit=limit
        )

    def target_ledger(self, *, offset: int, limit: int) -> TargetLedgerPage:
        if self.target_ledger_path is None:
            return TargetLedgerPage(
                available=False,
                path="",
                reason="the target ledger is unavailable outside a release run",
                total=0,
                offset=offset,
                limit=limit,
            )
        return target_ledger_page(
            self.target_ledger_path,
            self.target_ledger_rows,
            offset=offset,
            limit=limit,
        )

    def release_selection(self, *, offset: int, limit: int) -> ReleaseSelectionPage:
        if self.selection_path is None:
            return ReleaseSelectionPage(
                available=False,
                path="",
                reason="the release selection is unavailable outside a release run",
                total=0,
                offset=offset,
                limit=limit,
            )
        return release_selection_page(
            self.selection_path, self.selection, offset=offset, limit=limit
        )


def _gold_progress(rows: list[TaskRow]) -> GoldProgress:
    """Count the gold records in each verdict state for the header."""

    counts = {"verified": 0, "proposed": 0, "rejected": 0, "stale": 0}
    for row in rows:
        oracle = row.oracle
        if oracle is None:
            continue
        verification = oracle.verification
        if verification.rejection is not None:
            counts["rejected"] += 1
        else:
            counts[verification.status.value] += 1
    return GoldProgress(**counts)


class TaskIndex:
    """One row input, its task list, its review queue, and its scene cache.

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
        definitions: dict[str, TaskDefinitionRow] | None = None,
        graph: GraphIndex | None = None,
        review_queue: ReviewQueue | GoldReviewQueue | None = None,
        queue_reason: str | None = None,
        gold_store: GoldStore | None = None,
        eval_traces: EvalTraceIndex | None = None,
        input_path: str = "",
    ) -> None:
        self.rows = rows
        self.cache_dir = cache_dir
        self.by_id = {row.task_id: row for row in rows}
        self.scene_lock = threading.Lock()
        self.definitions = definitions or {}
        self.graph = graph
        self.review_store = review_store
        self.review_queue = review_queue
        self.gold_store = gold_store
        self.eval_traces = eval_traces
        for row in self.rows:
            definition = self.definitions.get(row.task_id)
            if definition is not None:
                row.definition_sha256 = definition.definition_sha256
                row.clue_operations = operations_of_definition(definition)
        self.facets = Facets(
            task_count=len(self.rows),
            input_kind=input_kind,
            input_path=input_path,
            splits=sorted({row.split for row in self.rows}),
            subsets=sorted({row.subset for row in self.rows}),
            target_categories=sorted({row.target_category for row in self.rows}),
            answer_meanings=sorted({row.answer_meaning for row in self.rows}),
            answer_formats=sorted({row.answer_format for row in self.rows}),
            clue_types=sorted(
                {clue for row in self.rows for clue in row.clue_types}
                | ({NO_CLUE} if any(not row.clue_types for row in self.rows) else set())
            ),
            clue_operations=sorted(
                {operation for row in self.rows for operation in row.clue_operations}
            ),
            steps=sorted({row.task_reasoning_step_count for row in self.rows}),
            program_families=sorted(
                {row.program_family for row in self.rows if row.program_family}
            ),
            review_states=(
                [
                    state.value
                    for state in (
                        RowReviewState.UNREVIEWED,
                        RowReviewState.PENDING,
                        RowReviewState.PASS,
                        RowReviewState.DEFECT,
                    )
                ]
                if input_kind != "gold"
                else [
                    state.value
                    for state in (
                        RowReviewState.PROPOSED,
                        RowReviewState.VERIFIED,
                        RowReviewState.STALE,
                        RowReviewState.REJECTED,
                    )
                ]
            ),
            state_scopes=sorted(
                {row.state_scope for row in self.rows if row.state_scope}
            ),
            review_enabled=(
                review_store.enabled
                if review_store is not None
                else gold_store is not None
            ),
            review_reason=(
                review_store.reason
                if review_store is not None
                else (
                    None
                    if gold_store is not None
                    else "review is unavailable for this input"
                )
            ),
            review_queue_enabled=review_queue is not None,
            review_queue_reason=(
                (queue_reason or "no support table configured")
                if review_queue is None
                else None
            ),
            eval_traces_enabled=eval_traces is not None and eval_traces.available,
            gold_progress=(_gold_progress(self.rows) if input_kind == "gold" else None),
        )

    def filtered(self, filters: TaskFilter) -> list[TaskRow]:
        """Apply the task-list filters; the list, queue, and cells use this.

        A value list ORs its values; the dimensions AND. The clue selection can
        require every selected type instead, and ``none`` selects the rows that
        carry no clue.
        """

        rows = self.rows
        if filters.search:
            needle = filters.search.lower()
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
        if filters.splits:
            rows = [row for row in rows if row.split in filters.splits]
        if filters.subsets:
            rows = [row for row in rows if row.subset in filters.subsets]
        if filters.target_categories:
            rows = [
                row for row in rows if row.target_category in filters.target_categories
            ]
        if filters.answer_meanings:
            rows = [
                row for row in rows if row.answer_meaning in filters.answer_meanings
            ]
        if filters.answer_formats:
            rows = [row for row in rows if row.answer_format in filters.answer_formats]
        if filters.clue_types:
            wanted = set(filters.clue_types)
            no_clue = NO_CLUE in wanted
            if filters.clue_match is ClueMatch.ALL:
                if no_clue and len(wanted) > 1:
                    return []
                rows = [
                    row
                    for row in rows
                    if (
                        not row.clue_types if no_clue else wanted <= set(row.clue_types)
                    )
                ]
            else:
                rows = [
                    row
                    for row in rows
                    if (no_clue and not row.clue_types)
                    or bool(wanted & set(row.clue_types))
                ]
        if filters.clue_count_min:
            rows = [
                row
                for row in rows
                if len(set(row.clue_types)) >= filters.clue_count_min
            ]
        if filters.clue_count_max:
            rows = [
                row
                for row in rows
                if len(set(row.clue_types)) <= filters.clue_count_max
            ]
        if filters.clue_operations:
            operations = set(filters.clue_operations)
            rows = [row for row in rows if operations & set(row.clue_operations)]
        if filters.steps:
            rows = [
                row for row in rows if row.task_reasoning_step_count in filters.steps
            ]
        if filters.review_states:
            states = set(filters.review_states)
            rows = [row for row in rows if self._review_state(row) in states]
        if filters.program_families:
            rows = [
                row for row in rows if row.program_family in filters.program_families
            ]
        if filters.geometry_required is not None:
            rows = [
                row
                for row in rows
                if row.geometry_required is filters.geometry_required
            ]
        if filters.possible_answer_min:
            rows = [
                row
                for row in rows
                if row.possible_answer_count is not None
                and row.possible_answer_count >= filters.possible_answer_min
            ]
        if filters.possible_answer_max:
            rows = [
                row
                for row in rows
                if row.possible_answer_count is not None
                and row.possible_answer_count <= filters.possible_answer_max
            ]
        if filters.state_scopes:
            rows = [row for row in rows if row.state_scope in filters.state_scopes]
        return rows

    def _latest_review(self, row: TaskRow) -> TaskReview | None:
        """One task's current verdict, or none when the ledger has no row for it."""

        if self.review_store is None:
            return None
        return self.review_store.latest_for_row(row)

    def _review_state(self, row: TaskRow) -> RowReviewState:
        """One row's verdict state, from its ledger row or its gold record."""

        oracle = row.oracle
        if oracle is not None:
            if oracle.verification.rejection is not None:
                return RowReviewState.REJECTED
            return RowReviewState(oracle.verification.status.value)
        review = self._latest_review(row)
        if review is None:
            return RowReviewState.UNREVIEWED
        return RowReviewState(review.verdict.value)

    def page(
        self,
        *,
        offset: int,
        limit: int,
        order: str,
        seed: str,
        filters: TaskFilter | None = None,
    ) -> TaskPage:
        """Filter, order, and slice the task list."""

        rows = self.filtered(filters or TaskFilter())
        if order == "random":
            rows = list(rows)
            random.Random(seed).shuffle(rows)
        total = len(rows)
        window = rows[offset : offset + limit]
        return TaskPage(
            total=total,
            offset=offset,
            limit=limit,
            tasks=[summary(row, self._latest_review(row)) for row in window],
        )

    def queue(
        self,
        *,
        offset: int,
        limit: int,
        filters: TaskFilter | None = None,
    ) -> ReviewQueuePage:
        """Order the filtered task list by coverage gap or verdict state."""

        if self.review_queue is None:
            raise BadRequest(
                self.facets.review_queue_reason or "review queue unavailable"
            )
        rows = self.filtered(filters or TaskFilter())
        return self.review_queue.page(rows, offset=offset, limit=limit)

    def distribution(self) -> TaskDistribution:
        """The whole-input task distribution, independent of the list filters."""

        return build_distribution(self.rows)

    def coverage(self) -> ReviewCoverage:
        """The whole-release coverage aggregation, or why it is unavailable."""

        if not isinstance(self.review_queue, ReviewQueue):
            reason = (
                "gold records have no review coverage matrix"
                if isinstance(self.review_queue, GoldReviewQueue)
                else (self.facets.review_queue_reason or "review coverage unavailable")
            )
            return ReviewCoverage(
                available=False,
                reason=reason,
                cell_total=0,
                cell_covered=0,
                blocked=False,
            )
        return self.review_queue.coverage()

    def detail(self, task_id: str) -> TaskDetail:
        """The detail payload for one task."""

        row = self.by_id.get(task_id)
        if row is None:
            raise KeyError(task_id)
        return detail(row)

    def gold_verdict(self, request: GoldVerdictRequest) -> TaskDetail:
        """Apply one accept or reject verdict and return the updated detail."""

        if self.gold_store is None:
            raise BadRequest("gold review is unavailable")
        row = self.by_id.get(request.task_id)
        if row is None:
            raise KeyError(request.task_id)
        oracle = self.gold_store.verdict(request.task_id, request.verdict, request.note)
        row.oracle = oracle
        row.diagnostics = list(oracle_diagnostics(oracle))
        self.facets.gold_progress = _gold_progress(self.rows)
        return detail(row)

    def scene(self, task_id: str) -> ScenePayload:
        """The tessellated final solid state, cached by program and definition."""

        row = self.by_id.get(task_id)
        if row is None:
            raise KeyError(task_id)
        graph_identity = (
            self.graph.identity(row.program_id) if self.graph is not None else None
        )
        identity = (
            f"gold-{oracle_scene_sha256(row.oracle)}"
            if row.oracle is not None
            else row.definition_sha256 or "neutral"
        )
        cache_path = self.cache_dir / (
            f"{row.program_sha256}-{identity}-{graph_identity or 'neutral'}"
            f"-v{SCENE_VERSION}.json"
        )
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
            if row.oracle is not None:
                highlights = oracle_highlights(row.oracle, shape)
            else:
                highlights = build_highlights(
                    self.definitions.get(row.task_id), self.graph
                )
            payload = scene_from_shape(shape, highlights)
            cache_path.parent.mkdir(parents=True, exist_ok=True)
            temporary = cache_path.with_suffix(".tmp")
            temporary.write_text(payload.model_dump_json(), encoding="utf-8")
            temporary.replace(cache_path)
            return payload


class DatasetBrowserHandler(BaseHTTPRequestHandler):
    """The JSON API and the static app."""

    server_version = "CADQADatasetBrowser/1"
    index: TaskIndex
    ledger_store: LedgerStore
    web_dist: Path
    review_store: ReviewStore | None = None
    eval_traces: EvalTraceIndex | None = None

    def do_GET(self) -> None:
        parsed = urlparse(self.path)
        path = unquote(parsed.path)
        try:
            query = parse_qs(parsed.query)
            if path == "/api/facets":
                self._send_json(self.index.facets.model_dump())
            elif path == "/api/reviews":
                task_id = str_param(query, "task_id")
                if not task_id:
                    raise BadRequest("task_id is required")
                review = self._review(task_id)
                self._send_json(
                    {
                        "task_id": task_id,
                        "review": review.model_dump(mode="json")
                        if review is not None
                        else None,
                    }
                )
            elif path == "/api/tasks":
                self._send_json(self._tasks(query).model_dump())
            elif path == "/api/review-queue":
                self._send_json(self._queue(query).model_dump())
            elif path == "/api/review-coverage":
                self._send_json(self.index.coverage().model_dump())
            elif path == "/api/distribution":
                self._send_json(self.index.distribution().model_dump())
            elif path == "/api/task-traces":
                task_id = str_param(query, "task_id")
                if not task_id:
                    raise BadRequest("task_id is required")
                self._send_json(
                    task_traces(self.eval_traces, task_id).model_dump(mode="json")
                )
            elif path == "/api/task-trace":
                self._send_json(
                    task_trace(self.eval_traces, query).model_dump(mode="json")
                )
            elif path == "/api/absence-ledger":
                offset, limit = self._page_params(query)
                self._send_json(
                    self.ledger_store.absence(offset=offset, limit=limit).model_dump(
                        mode="json"
                    )
                )
            elif path == "/api/residual-ledger":
                offset, limit = self._page_params(query)
                self._send_json(
                    self.ledger_store.residual(offset=offset, limit=limit).model_dump(
                        mode="json"
                    )
                )
            elif path == "/api/target-ledger":
                offset, limit = self._page_params(query)
                self._send_json(
                    self.ledger_store.target_ledger(
                        offset=offset, limit=limit
                    ).model_dump(mode="json")
                )
            elif path == "/api/release-selection":
                offset, limit = self._page_params(query)
                self._send_json(
                    self.ledger_store.release_selection(
                        offset=offset, limit=limit
                    ).model_dump(mode="json")
                )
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
        except ValidationError as error:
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
            if path == "/api/gold-verdict":
                length = int(self.headers.get("Content-Length", "0"))
                body = json.loads(self.rfile.read(length) or b"{}")
                request = GoldVerdictRequest.model_validate(body)
                updated = self.index.gold_verdict(request)
                self._send_json(updated.model_dump(), status=HTTPStatus.CREATED)
                return
            if path != "/api/reviews":
                self._send_error(HTTPStatus.NOT_FOUND, "file not found")
                return
            store = self.review_store
            if store is None or not store.enabled:
                reason = (
                    store.reason
                    if store is not None
                    else "gold records use /api/gold-verdict"
                )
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
        except KeyError:
            self._send_error(HTTPStatus.NOT_FOUND, "task not found")
        except Exception as error:
            LOGGER.exception("request failed: %s", path)
            self._send_error(HTTPStatus.INTERNAL_SERVER_ERROR, str(error))

    def _review(self, task_id: str) -> Any:
        if self.review_store is None:
            return None
        row = self.index.by_id.get(task_id)
        if row is None:
            return None
        definition_sha256 = (
            row.definition_sha256 or self.review_store.definition_hashes.get(task_id)
        )
        return self.review_store.latest_for(
            task_id, definition_sha256, row.prompt_sha256
        )

    def _tasks(self, query: dict[str, list[str]]) -> TaskPage:
        offset, limit = self._page_params(query)
        return self.index.page(
            offset=offset,
            limit=limit,
            order=str_param(query, "order", "file"),
            seed=str_param(query, "seed", "0"),
            filters=filters_from_query(query),
        )

    def _queue(self, query: dict[str, list[str]]) -> ReviewQueuePage:
        offset, limit = self._page_params(query)
        return self.index.queue(
            offset=offset,
            limit=limit,
            filters=filters_from_query(query),
        )

    def _page_params(self, query: dict[str, list[str]]) -> tuple[int, int]:
        limit = int_param(query, "limit", 50)
        limit = max(1, min(limit, MAX_PAGE_SIZE))
        offset = max(0, int_param(query, "offset", 0))
        return offset, limit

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
    ledger_store: LedgerStore | None = None,
    eval_traces: EvalTraceIndex | None = None,
) -> type[DatasetBrowserHandler]:
    """Bind one task index, web build, and ledgers to a handler class."""

    return type(
        "BoundDatasetBrowserHandler",
        (DatasetBrowserHandler,),
        {
            "index": index,
            "web_dist": web_dist,
            "review_store": review_store,
            "ledger_store": ledger_store or LedgerStore(None, None),
            "eval_traces": eval_traces,
        },
    )


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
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


def run_artifact(run_dir: Path | None, relative: str) -> Path | None:
    """A run-level control record, for a run directory or a release inside one."""

    if run_dir is None:
        return None
    return run_dir / relative


def run_support_table(run_dir: Path | None) -> Path | None:
    """The run's produced support table, when the input belongs to a run."""

    return run_artifact(run_dir, "03a-allocate-task-quotas/support/support.parquet")


def run_ledger_path(run_dir: Path | None, name: str) -> Path | None:
    """The run's ``05`` ledger path, whether or not the export has written it."""

    return run_artifact(run_dir, f"05-validate-and-export-release/{name}")


def default_ledger_path(release: Path, name: str) -> Path | None:
    """Look for a derived ledger in the release, then in the run's 05 pipeline stage."""

    release_dir = release_table_path(release).parent
    candidate = release_dir / name
    if candidate.is_file():
        return candidate
    return run_ledger_path(release_run_dir(release), name) or candidate


def release_seed(run_dir: Path | None) -> str:
    """The release seed for the stable queue order, or ``0`` outside a run."""

    if run_dir is None:
        return "0"
    manifest = run_dir / "run.json"
    if not manifest.is_file():
        return "0"
    try:
        value = json.loads(manifest.read_text(encoding="utf-8")).get("release_seed")
    except (OSError, ValueError):
        return "0"
    return "0" if value is None else str(value)


def load_definitions(
    args: argparse.Namespace, run_dir: Path | None
) -> dict[str, TaskDefinitionRow] | None:
    """Resolve and read the task definitions for one release or run."""

    definitions = args.definitions
    if definitions is None:
        candidate = run_artifact(run_dir, "03b-construct-task-definitions")
        if candidate is not None and candidate.is_dir():
            definitions = candidate
    if definitions is None:
        return None
    return load_task_definitions(definitions)


def build_review_store(
    args: argparse.Namespace,
    definitions: dict[str, TaskDefinitionRow] | None,
    run_dir: Path | None,
) -> ReviewStore:
    """Resolve the definition hashes and ledger path for one release or run."""

    hashes = definition_hashes(definitions) if definitions is not None else {}
    ledger = args.review_ledger or run_ledger_path(run_dir, "review-ledger.parquet")
    return ReviewStore(ledger, hashes, args.reviewer)


def build_queue(
    args: argparse.Namespace,
    rows: list[TaskRow],
    review_store: ReviewStore,
    run_dir: Path | None,
) -> tuple[ReviewQueue | None, str | None]:
    """Build the review queue, or name why it is unavailable."""

    if not review_store.enabled:
        return None, review_store.reason
    support_path = args.support_table or run_support_table(run_dir)
    if support_path is None:
        return None, "the input is not inside a run; pass --support-table"
    if not support_path.is_file():
        if args.support_table is not None:
            raise SystemExit(f"support table does not exist: {support_path}")
        return None, f"no support table at {support_path}; pass --support-table"
    support: SupportTable = load_support_table(support_path)
    return (
        ReviewQueue(rows, review_store, support, release_seed(run_dir)),
        None,
    )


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
        queue, queue_reason = build_queue(args, rows, review_store, run_dir)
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


if __name__ == "__main__":
    raise SystemExit(main())
