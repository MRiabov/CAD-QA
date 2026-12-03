"""Tests for the eval trace pane's run join and message projection."""

from __future__ import annotations

import json
import sys
import threading
import urllib.request
from collections.abc import Iterator
from datetime import UTC, datetime
from http.server import ThreadingHTTPServer
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq
import pytest

TOOLS = Path(__file__).resolve().parents[2] / "tools" / "manual-verification"
sys.path.insert(0, str(TOOLS))

from browser_fixtures import write_release
from dataset_browser import TaskIndex, build_handler
from task_eval_traces import EvalTraceIndex, EvalTraceVerdict, project_messages
from task_release import load_release_rows

from eval.contracts import (
    Attempt,
    AttemptStatus,
    Decoding,
    Mode,
    ModelIdentity,
    RunIdentity,
    RunManifest,
    RunStatus,
    ShellResult,
    TranscriptEntry,
    TranscriptEvent,
)
from eval.runs import RunDirectory

TASK_ID = "cadqatask:aaa"
RUN_ID = "run-trace-test"
NOW = datetime(2026, 12, 3, 9, 0, tzinfo=UTC)


def _entry(event: TranscriptEvent, **values: Any) -> TranscriptEntry:
    return TranscriptEntry(event=event, timestamp=NOW, **values)


def _identity() -> RunIdentity:
    return RunIdentity(
        prompt_only_sha256="a" * 64,
        model=ModelIdentity(base_url="http://localhost:8000", model="test-model"),
        decoding=Decoding(temperature=1.0, seed=None, max_tokens=1000),
        mode=Mode.NUMPY,
        trials=1,
        mode_env_digest="none",
        system_prompt_sha256="b" * 64,
        tool_schema_sha256="c" * 64,
        task_set_sha256="d" * 64,
        sandbox_policy_version="test",
        code_commit="test",
    )


def _attempt(
    retry_index: int, status: AttemptStatus, *, duration_ms: int = 100
) -> Attempt:
    return Attempt(
        task_id=TASK_ID,
        trial=0,
        mode=Mode.NUMPY,
        status=status,
        retry_index=retry_index,
        started_at=NOW,
        duration_ms=duration_ms,
        tool_calls=1 if status is not AttemptStatus.INFRASTRUCTURE_FAILURE else 0,
        prompt_tokens=10,
        completion_tokens=5,
        cost_usd=0.01,
        response="42" if status is AttemptStatus.COMPLETED else "",
    )


def _write_grade(run: RunDirectory, status: str) -> None:
    pq.write_table(
        pa.table({"task_id": [TASK_ID], "status": [status]}),
        run.grades_path(0),
    )


def _write_transcript(run: RunDirectory, retry_index: int) -> None:
    entries = [
        _entry(TranscriptEvent.SYSTEM, text=f"system {retry_index}"),
        _entry(TranscriptEvent.USER, text="question"),
        _entry(
            TranscriptEvent.ASSISTANT,
            text="running the check",
            reasoning="the volume is a box",
            prompt_tokens=10,
            completion_tokens=5,
            cost_usd=0.01,
        ),
        _entry(
            TranscriptEvent.TOOL_CALL,
            tool_name="bash",
            tool_call_id=f"call-{retry_index}",
            arguments={"command": "python -c 'print(42)'"},
        ),
        _entry(
            TranscriptEvent.TOOL_RESULT,
            tool_name="bash",
            tool_call_id=f"call-{retry_index}",
            result=ShellResult(exit_code=0, stdout="42\n"),
        ),
    ]
    for entry in entries:
        run.append_transcript(TASK_ID, 0, entry)


def write_eval_run(
    root: Path,
    *,
    grade: str | None = "correct",
    retry: bool = True,
) -> EvalTraceIndex:
    """Write one run with an optional infrastructure retry and one grade."""

    run = RunDirectory(root)
    run.create()
    run.write_manifest(
        RunManifest(
            run_id=RUN_ID,
            identity=_identity(),
            status=RunStatus.COMPLETE,
            created_at=NOW,
            updated_at=NOW,
            prompt_only_path="prompt-only.parquet",
            mode=Mode.NUMPY,
            trials=1,
            task_count=1,
            task_ids=[TASK_ID],
            attempt_count=2 if retry else 1,
            completed_count=1,
        )
    )
    if retry:
        run.append_attempt(
            _attempt(0, AttemptStatus.INFRASTRUCTURE_FAILURE, duration_ms=0)
        )
        _write_transcript(run, 0)
        run.append_attempt(_attempt(1, AttemptStatus.COMPLETED))
        _write_transcript(run, 1)
    else:
        run.append_attempt(_attempt(0, AttemptStatus.COMPLETED))
        _write_transcript(run, 0)
    if grade is not None:
        _write_grade(run, grade)
    return EvalTraceIndex([root])


def test_task_traces_pair_retries_and_grade(tmp_path: Path) -> None:
    index = write_eval_run(tmp_path / "run")

    page = index.task(TASK_ID)

    assert page.available is True
    assert page.reason is None
    assert [eval_trace.verdict for eval_trace in page.traces] == [
        EvalTraceVerdict.ERROR,
        EvalTraceVerdict.PASS,
    ]
    assert [eval_trace.retry_index for eval_trace in page.traces] == [0, 1]
    assert page.traces[0].grade_status is None
    assert page.traces[1].grade_status == "correct"
    assert page.traces[1].llm_model == "test-model"
    assert page.runs[0].run_id == RUN_ID


def test_session_projects_assistant_reasoning_and_tool_result(tmp_path: Path) -> None:
    index = write_eval_run(tmp_path / "run", retry=False)

    detail = index.session(TASK_ID, RUN_ID, 0, 0)

    assert detail.summary.verdict is EvalTraceVerdict.PASS
    assert [message.role for message in detail.messages] == [
        "system",
        "user",
        "assistant",
        "tool",
    ]
    assistant = detail.messages[2]
    assert assistant.content == "running the check"
    assert assistant.reasoning == "the volume is a box"
    assert assistant.tool_calls[0].name == "bash"
    assert assistant.tool_calls[0].arguments == {"command": "python -c 'print(42)'"}
    tool = detail.messages[3]
    assert tool.content == "42"
    assert tool.exit_code == 0
    assert tool.timed_out is False


@pytest.mark.parametrize(
    ("grade", "verdict"),
    [
        ("correct", EvalTraceVerdict.PASS),
        ("incorrect", EvalTraceVerdict.FAIL),
        ("unparseable", EvalTraceVerdict.FAIL),
        (None, EvalTraceVerdict.UNGRADED),
    ],
)
def test_grade_projects_onto_verdict(
    tmp_path: Path, grade: str | None, verdict: EvalTraceVerdict
) -> None:
    index = write_eval_run(tmp_path / "run", grade=grade, retry=False)

    page = index.task(TASK_ID)

    assert page.traces[0].verdict is verdict


def test_no_eval_run_is_unavailable(tmp_path: Path) -> None:
    page = EvalTraceIndex([]).task(TASK_ID)

    assert page.available is False
    assert page.reason is not None
    assert page.traces == []


def test_trace_counts_are_trials_and_attempts(tmp_path: Path) -> None:
    index = write_eval_run(tmp_path / "run")

    assert index.has_traces(TASK_ID) is True
    assert index.has_traces("another-task") is False
    assert index.task_run_ids(TASK_ID) == {RUN_ID}
    assert index.task_harnesses(TASK_ID) == {"numpy"}
    assert index.counts(TASK_ID) == (1, 2)
    assert index.counts("another-task") == (0, 0)


def test_missing_task_is_an_empty_available_page(tmp_path: Path) -> None:
    index = write_eval_run(tmp_path / "run")

    page = index.task("another-task")

    assert page.available is True
    assert page.traces == []


def test_error_and_nudge_are_rendered_as_roles() -> None:
    messages = project_messages(
        [
            _entry(TranscriptEvent.NUDGE, text="submit soon"),
            _entry(TranscriptEvent.ERROR, text="provider failed"),
        ]
    )

    assert messages[0].role == "user"
    assert messages[0].message_kind == "nudge"
    assert messages[1].role == "system"
    assert messages[1].message_kind == "error"


@pytest.fixture()
def eval_trace_api(tmp_path: Path) -> Iterator[str]:
    table = tmp_path / "release.parquet"
    write_release(table)
    eval_traces = write_eval_run(tmp_path / "run", retry=False)
    index = TaskIndex(
        load_release_rows(table),
        tmp_path / "cache",
        "release",
        eval_traces=eval_traces,
    )
    server = ThreadingHTTPServer(
        ("127.0.0.1", 0),
        build_handler(index, tmp_path / "dist", eval_traces=eval_traces),
    )
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}"
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def _get_json(url: str) -> dict[str, Any]:
    with urllib.request.urlopen(url) as response:
        return json.loads(response.read())


def test_trace_routes(eval_trace_api: str) -> None:
    page = _get_json(f"{eval_trace_api}/api/task-traces?task_id={TASK_ID}")
    assert page["available"] is True
    assert page["traces"][0]["verdict"] == "pass"

    detail = _get_json(
        f"{eval_trace_api}/api/task-trace?task_id={TASK_ID}&run_id={RUN_ID}&trial=0&retry=0"
    )
    assert detail["summary"]["run_id"] == RUN_ID
    assert detail["messages"][2]["reasoning"] == "the volume is a box"

    facets = _get_json(f"{eval_trace_api}/api/facets")
    assert facets["eval_traces_enabled"] is True
    assert facets["eval_runs"] == [{"run_id": RUN_ID, "mode": "numpy", "index": 1}]


def test_task_list_labels_and_filters_traces(eval_trace_api: str) -> None:
    page = _get_json(f"{eval_trace_api}/api/tasks?limit=10")
    by_id = {task["task_id"]: task for task in page["tasks"]}
    assert by_id[TASK_ID]["eval_trace_trials"] == 1
    assert by_id[TASK_ID]["eval_trace_attempts"] == 1
    assert [
        task["eval_trace_trials"]
        for task_id, task in by_id.items()
        if task_id != TASK_ID
    ] == [0, 0]

    traced = _get_json(f"{eval_trace_api}/api/tasks?eval_traces=yes&limit=10")
    assert traced["total"] == 1
    assert [task["task_id"] for task in traced["tasks"]] == [TASK_ID]

    untraced = _get_json(f"{eval_trace_api}/api/tasks?eval_traces=no&limit=10")
    assert untraced["total"] == 2
    assert TASK_ID not in {task["task_id"] for task in untraced["tasks"]}


def test_task_list_filters_by_run_and_harness(eval_trace_api: str) -> None:
    def total(query: str) -> int:
        return _get_json(f"{eval_trace_api}/api/tasks?{query}&limit=10")["total"]

    assert total(f"run={RUN_ID}") == 1
    assert total("run=another-run") == 0
    assert total("harness=numpy") == 1
    assert total("harness=cadquery") == 0
    assert total(f"run={RUN_ID}&harness=numpy") == 1
    assert total(f"run={RUN_ID}&harness=cadquery") == 0
