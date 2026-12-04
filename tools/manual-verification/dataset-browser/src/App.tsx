import { useEffect, useState } from "react";
import type { CSSProperties, PointerEvent as ReactPointerEvent } from "react";
import {
  fetchAbsenceLedger,
  fetchDistribution,
  fetchFacets,
  fetchReleaseSelection,
  fetchResidualLedger,
  fetchReview,
  fetchReviewCoverage,
  fetchReviewQueue,
  fetchScene,
  fetchSupportTable,
  fetchTask,
  fetchTaskTrace,
  fetchTaskTraces,
  fetchTasks,
  submitGoldVerdict,
  submitReview,
  fetchTargetLedger,
} from "./api";
import type { TaskQuery } from "./api";
import { CoverageView } from "./CoverageView";
import { DistributionView } from "./DistributionView";
import { distributionFilter } from "./distribution";
import { unavailableSupport } from "./support";
import { LedgerView } from "./LedgerView";
import type { LedgerColumn } from "./LedgerView";
import { SceneView } from "./SceneView";
import { SupportView } from "./SupportView";
import { TaskDetail } from "./TaskDetail";
import { TaskList } from "./TaskList";
import { TraceView } from "./TraceView";
import type {
  AbsenceLedgerRow,
  AnswerDimension,
  DistributionDimension,
  Facets,
  GoldVerdict,
  LedgerPage,
  ReleaseSelectionRow,
  ResidualLedgerRow,
  ReviewCoverage,
  ReviewQueuePage,
  ReviewVerdict,
  ScenePayload,
  SupportTableView,
  TaskDetail as TaskDetailType,
  TaskDistribution,
  ReviewPredicate,
  TargetLedgerRow,
  TaskPage,
  TaskReview,
  TaskTraceDetail,
  TaskTracePage,
  TaskTraceSummary,
  TraceSelection,
} from "./types";

type View =
  | "tasks"
  | "distribution"
  | "coverage"
  | "support"
  | "absence"
  | "residual"
  | "targets"
  | "selection";
type RightPane = "task" | "traces";

const TRACE_WIDTH_KEY = "cadqa.datasetBrowser.traceWidth";

function traceKey(selection: TraceSelection): string {
  return `${selection.runId}\u0000${selection.trial}\u0000${selection.retry}`;
}

function traceSelection(summary: TaskTraceSummary): TraceSelection {
  return {
    runId: summary.run_id,
    trial: summary.trial,
    retry: summary.retry_index,
  };
}

function initialTraceWidth(): number {
  const stored = Number(window.localStorage.getItem(TRACE_WIDTH_KEY));
  if (Number.isFinite(stored) && stored >= 360) return stored;
  return Math.round(window.innerWidth * 0.42);
}

const INITIAL_QUERY: TaskQuery = {
  offset: 0,
  limit: 50,
  search: "",
  splits: [],
  subsets: [],
  targetCategories: [],
  answerMeanings: [],
  answerFormats: [],
  clueTypes: [],
  clueOperations: [],
  clueKinds: [],
  cluePredicates: [],
  clueMatch: "any",
  clueCountMin: "",
  clueCountMax: "",
  steps: [],
  reviewStates: [],
  programFamilies: [],
  geometryRequired: "",
  evalTraces: "",
  runs: [],
  harnesses: [],
  possibleAnswerMin: "",
  possibleAnswerMax: "",
  stateScopes: [],
  order: "file",
  seed: "0",
};

const LEDGER_LIMIT = 50;

const ABSENCE_COLUMNS: LedgerColumn[] = [
  { key: "pipeline_stage", label: "pipeline stage" },
  { key: "subject_kind", label: "kind" },
  { key: "subject_identity", label: "subject" },
  { key: "deficit_class", label: "deficit" },
  { key: "reason_code", label: "reason" },
  { key: "disposition", label: "disposition" },
  { key: "evidence", label: "evidence" },
];

const TARGET_LEDGER_COLUMNS: LedgerColumn[] = [
  { key: "split", label: "split" },
  { key: "task_reasoning_step_count", label: "steps" },
  { key: "quota_dimension", label: "dimension" },
  { key: "dimension_value", label: "value" },
  { key: "accepted_count", label: "accepted" },
  { key: "rejected_count", label: "rejected" },
  { key: "remaining_count", label: "remaining" },
  { key: "deficit_class", label: "deficit" },
  { key: "allocation_detail", label: "detail" },
  { key: "cadevolve_program_family_id", label: "family" },
];

const RELEASE_SELECTION_COLUMNS: LedgerColumn[] = [
  { key: "split", label: "split" },
  { key: "task_reasoning_step_count", label: "steps" },
  { key: "quota_dimension", label: "dimension" },
  { key: "dimension_value", label: "value" },
  { key: "selected_count", label: "selected" },
  { key: "release_target_count", label: "target" },
  { key: "release_maximum", label: "maximum" },
  { key: "disposition", label: "disposition" },
  { key: "detail", label: "detail" },
];

const RESIDUAL_COLUMNS: LedgerColumn[] = [
  { key: "draw_index", label: "#" },
  { key: "program_id", label: "program" },
  { key: "status", label: "status" },
  { key: "mismatch_count", label: "mismatches" },
  { key: "mismatch_kinds", label: "kinds" },
  { key: "sample_size", label: "sample" },
  { key: "pool_size", label: "pool" },
  { key: "bound_p", label: "bound_p" },
];

interface LoadedDetail {
  taskId: string;
  value: TaskDetailType;
}

interface LoadedScene {
  taskId: string;
  value: ScenePayload | null;
  error: string | null;
}

interface LoadedReview {
  taskId: string;
  value: TaskReview | null;
}

interface SelectedTrace {
  taskId: string;
  value: TraceSelection;
}

export default function App() {
  const [facets, setFacets] = useState<Facets | null>(null);
  const [view, setView] = useState<View>("tasks");
  const [query, setQuery] = useState<TaskQuery>(INITIAL_QUERY);
  const [queueMode, setQueueMode] = useState(false);
  const [queueDefaulted, setQueueDefaulted] = useState(false);
  const [queueVersion, setQueueVersion] = useState(0);
  const [pageVersion, setPageVersion] = useState(0);
  const [page, setPage] = useState<TaskPage | null>(null);
  const [queue, setQueue] = useState<ReviewQueuePage | null>(null);
  const [coverage, setCoverage] = useState<ReviewCoverage | null>(null);
  const [distribution, setDistribution] = useState<TaskDistribution | null>(null);
  const [supportTable, setSupportTable] = useState<SupportTableView | null>(null);
  const [ledgerOffset, setLedgerOffset] = useState(0);
  const [absence, setAbsence] = useState<LedgerPage<AbsenceLedgerRow> | null>(null);
  const [residual, setResidual] = useState<LedgerPage<ResidualLedgerRow> | null>(null);
  const [targets, setTargets] = useState<LedgerPage<TargetLedgerRow> | null>(null);
  const [selection, setSelection] = useState<LedgerPage<ReleaseSelectionRow> | null>(null);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [loadedDetail, setLoadedDetail] = useState<LoadedDetail | null>(null);
  const [loadedScene, setLoadedScene] = useState<LoadedScene | null>(null);
  const [loadedReview, setLoadedReview] = useState<LoadedReview | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [rightPane, setRightPane] = useState<RightPane>("task");
  const [paneChosen, setPaneChosen] = useState(false);
  const [traceWidth, setTraceWidth] = useState(initialTraceWidth);
  const [loadedTraces, setLoadedTraces] = useState<{
    taskId: string;
    value: TaskTracePage;
  } | null>(null);
  const [tracePageError, setTracePageError] = useState<{
    taskId: string;
    message: string;
  } | null>(null);
  const [selectedTrace, setSelectedTrace] = useState<SelectedTrace | null>(null);
  const [loadedTrace, setLoadedTrace] = useState<{
    key: string;
    value: TaskTraceDetail;
  } | null>(null);
  const [traceDetailError, setTraceDetailError] = useState<{
    key: string;
    message: string;
  } | null>(null);

  const detail =
    loadedDetail !== null && loadedDetail.taskId === activeId ? loadedDetail.value : null;
  const scene = loadedScene !== null && loadedScene.taskId === activeId ? loadedScene.value : null;
  const sceneError =
    loadedScene !== null && loadedScene.taskId === activeId ? loadedScene.error : null;
  const review =
    loadedReview !== null && loadedReview.taskId === activeId ? loadedReview.value : null;
  const tracesEnabled = facets?.eval_traces_enabled ?? false;
  const rightPaneView: RightPane = paneChosen ? rightPane : tracesEnabled ? "traces" : "task";
  const tracePage =
    loadedTraces !== null && loadedTraces.taskId === activeId ? loadedTraces.value : null;
  const tracePageErrorView =
    tracePageError !== null && tracePageError.taskId === activeId ? tracePageError.message : null;
  const activeSelection =
    selectedTrace !== null && selectedTrace.taskId === activeId ? selectedTrace.value : null;
  const activeSelectionKey = activeSelection === null ? null : traceKey(activeSelection);
  const traceDetail =
    loadedTrace !== null && activeSelectionKey !== null && loadedTrace.key === activeSelectionKey
      ? loadedTrace.value
      : null;
  const traceDetailErrorView =
    traceDetailError !== null && traceDetailError.key === activeSelectionKey
      ? traceDetailError.message
      : null;

  const chooseRightPane = (next: RightPane) => {
    setRightPane(next);
    setPaneChosen(true);
  };

  useEffect(() => {
    fetchFacets()
      .then(setFacets)
      .catch((reason: unknown) => setError(String(reason)));
  }, []);

  useEffect(() => {
    if (queueDefaulted) return;
    if (facets?.input_kind !== "gold" || !facets.review_queue_enabled) return;
    setQueueMode(true);
    setQueueDefaulted(true);
    setActiveId(null);
  }, [facets, queueDefaulted]);

  useEffect(() => {
    let cancelled = false;
    fetchTasks(query)
      .then((next) => {
        if (cancelled) return;
        setPage(next);
        setError(null);
        if (!queueMode) {
          setActiveId((current) => {
            if (current !== null && next.tasks.some((task) => task.task_id === current)) {
              return current;
            }
            return next.tasks[0]?.task_id ?? null;
          });
        }
      })
      .catch((reason: unknown) => {
        if (!cancelled) setError(String(reason));
      });
    return () => {
      cancelled = true;
    };
  }, [query, queueMode, pageVersion]);

  useEffect(() => {
    if (!queueMode) return;
    let cancelled = false;
    fetchReviewQueue(query)
      .then((next) => {
        if (cancelled) return;
        setQueue(next);
        setError(null);
        setActiveId((current) => {
          if (current !== null && next.entries.some((entry) => entry.task.task_id === current)) {
            return current;
          }
          return next.entries[0]?.task.task_id ?? null;
        });
      })
      .catch((reason: unknown) => {
        if (!cancelled) setError(String(reason));
      });
    return () => {
      cancelled = true;
    };
  }, [query, queueMode, queueVersion]);

  useEffect(() => {
    if (view !== "distribution") return;
    let cancelled = false;
    fetchDistribution()
      .then((next) => {
        if (!cancelled) {
          setDistribution(next);
          setError(null);
        }
      })
      .catch((reason: unknown) => {
        if (!cancelled) setError(String(reason));
      });
    return () => {
      cancelled = true;
    };
  }, [view]);

  useEffect(() => {
    let cancelled = false;
    fetchSupportTable()
      .then((next) => {
        if (!cancelled) setSupportTable(next);
      })
      .catch((reason: unknown) => {
        if (!cancelled) setSupportTable(unavailableSupport(String(reason)));
      });
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (view !== "coverage") return;
    let cancelled = false;
    fetchReviewCoverage()
      .then((next) => {
        if (!cancelled) {
          setCoverage(next);
          setError(null);
        }
      })
      .catch((reason: unknown) => {
        if (!cancelled) setError(String(reason));
      });
    return () => {
      cancelled = true;
    };
  }, [view, pageVersion, queueVersion]);

  useEffect(() => {
    if (view !== "absence" && view !== "residual" && view !== "targets" && view !== "selection") {
      return;
    }
    let cancelled = false;
    const loader =
      view === "absence"
        ? fetchAbsenceLedger(ledgerOffset, LEDGER_LIMIT).then((value) => {
            if (!cancelled) setAbsence(value);
          })
        : view === "residual"
          ? fetchResidualLedger(ledgerOffset, LEDGER_LIMIT).then((value) => {
              if (!cancelled) setResidual(value);
            })
          : view === "targets"
            ? fetchTargetLedger(ledgerOffset, LEDGER_LIMIT).then((value) => {
                if (!cancelled) setTargets(value);
              })
            : fetchReleaseSelection(ledgerOffset, LEDGER_LIMIT).then((value) => {
                if (!cancelled) setSelection(value);
              });
    loader.catch((reason: unknown) => {
      if (!cancelled) setError(String(reason));
    });
    return () => {
      cancelled = true;
    };
  }, [view, ledgerOffset]);

  useEffect(() => {
    if (activeId === null) return;
    let cancelled = false;
    fetchTask(activeId)
      .then((value) => {
        if (!cancelled) setLoadedDetail({ taskId: activeId, value });
      })
      .catch((reason: unknown) => {
        if (!cancelled) setError(String(reason));
      });
    fetchReview(activeId)
      .then((value) => {
        if (!cancelled) setLoadedReview({ taskId: activeId, value });
      })
      .catch((reason: unknown) => {
        if (!cancelled) setError(String(reason));
      });
    fetchScene(activeId)
      .then((value) => {
        if (!cancelled) {
          setLoadedScene({ taskId: activeId, value, error: null });
        }
      })
      .catch((reason: unknown) => {
        if (!cancelled) {
          setLoadedScene({
            taskId: activeId,
            value: null,
            error: String(reason),
          });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [activeId]);

  useEffect(() => {
    if (activeId === null || !tracesEnabled) return;
    let cancelled = false;
    fetchTaskTraces(activeId)
      .then((value) => {
        if (cancelled) return;
        setLoadedTraces({ taskId: activeId, value });
        setSelectedTrace((current) => {
          if (value.traces.length === 0) return null;
          const previous = current !== null && current.taskId === activeId ? current.value : null;
          if (previous !== null) {
            const exact = value.traces.find(
              (trace) =>
                trace.run_id === previous.runId &&
                trace.trial === previous.trial &&
                trace.retry_index === previous.retry,
            );
            if (exact !== undefined) {
              return { taskId: activeId, value: traceSelection(exact) };
            }
            const sameTrial = value.traces.find(
              (trace) => trace.run_id === previous.runId && trace.trial === previous.trial,
            );
            if (sameTrial !== undefined) {
              return { taskId: activeId, value: traceSelection(sameTrial) };
            }
          }
          const failed = value.traces.find(
            (trace) => trace.verdict === "fail" || trace.verdict === "error",
          );
          return {
            taskId: activeId,
            value: traceSelection(failed ?? value.traces[0]),
          };
        });
      })
      .catch((reason: unknown) => {
        if (!cancelled) {
          setTracePageError({ taskId: activeId, message: String(reason) });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [activeId, tracesEnabled]);

  useEffect(() => {
    if (activeId === null || activeSelection === null) return;
    let cancelled = false;
    const key = traceKey(activeSelection);
    fetchTaskTrace(activeId, activeSelection.runId, activeSelection.trial, activeSelection.retry)
      .then((value) => {
        if (cancelled) return;
        setLoadedTrace({ key, value });
      })
      .catch((reason: unknown) => {
        if (!cancelled) {
          setTraceDetailError({ key, message: String(reason) });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [activeId, activeSelection]);

  const selectTrace = (trace: TaskTraceSummary) => {
    if (activeId === null) return;
    setSelectedTrace({ taskId: activeId, value: traceSelection(trace) });
  };

  const startTraceResize = (event: ReactPointerEvent<HTMLDivElement>) => {
    event.preventDefault();
    const startX = event.clientX;
    const startWidth = traceWidth;
    let latest = startWidth;
    const minimum = Math.min(380, window.innerWidth * 0.7);
    const maximum = Math.max(minimum, Math.min(window.innerWidth * 0.72, window.innerWidth - 340));
    const onMove = (moveEvent: PointerEvent) => {
      latest = Math.max(minimum, Math.min(maximum, startWidth - (moveEvent.clientX - startX)));
      setTraceWidth(latest);
    };
    const onUp = () => {
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onUp);
      document.body.style.userSelect = "";
      window.localStorage.setItem(TRACE_WIDTH_KEY, String(latest));
    };
    document.body.style.userSelect = "none";
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
  };

  const handleReview = async (verdict: ReviewVerdict, note: string) => {
    const taskId = activeId;
    if (taskId === null) return;
    const value = await submitReview({
      task_id: taskId,
      verdict,
      defect_note: note.trim() === "" ? null : note.trim(),
    });
    setLoadedReview({ taskId, value });
    setPageVersion((current) => current + 1);
    setQueueVersion((current) => current + 1);
  };

  const handleGoldVerdict = async (verdict: GoldVerdict, note: string) => {
    const taskId = activeId;
    if (taskId === null) return;
    const updated = await submitGoldVerdict({
      task_id: taskId,
      verdict,
      note: note.trim() === "" ? null : note.trim(),
    });
    setLoadedDetail({ taskId, value: updated });
    setPageVersion((current) => current + 1);
    setQueueVersion((current) => current + 1);
    setError(null);
    fetchFacets()
      .then(setFacets)
      .catch((reason: unknown) => setError(String(reason)));
  };

  const openPredicate = (predicate: ReviewPredicate) => {
    setQuery((current) => ({
      ...current,
      clueTypes: [],
      clueOperations: [],
      clueKinds: [],
      cluePredicates: [
        `${predicate.clue_type}:${predicate.clue_operation}:${predicate.clue_reduction_form ?? ""}`,
      ],
      clueMatch: "any",
      answerMeanings: [],
      answerFormats: [],
      steps: [],
      offset: 0,
    }));
    setQueueMode(false);
    setView("tasks");
    setActiveId(null);
  };

  const openAnswer = (dimension: AnswerDimension, value: string) => {
    setQuery((current) => ({
      ...current,
      clueTypes: [],
      clueOperations: [],
      clueKinds: [],
      cluePredicates: [],
      clueMatch: "any",
      answerMeanings: dimension === "answer_meaning" ? [value] : [],
      answerFormats: dimension === "answer_format" ? [value] : [],
      steps: [],
      offset: 0,
    }));
    setQueueMode(false);
    setView("tasks");
    setActiveId(null);
  };

  const openClueCombination = (clueTypes: string[]) => {
    setQuery((current) => ({
      ...current,
      clueTypes,
      clueOperations: [],
      clueKinds: [],
      cluePredicates: [],
      clueMatch: "exact",
      answerMeanings: [],
      answerFormats: [],
      steps: [],
      offset: 0,
    }));
    setQueueMode(false);
    setView("tasks");
    setActiveId(null);
  };

  const openCoverageTask = (taskId: string) => {
    setQuery((current) => ({
      ...current,
      search: taskId,
      clueTypes: [],
      clueOperations: [],
      clueKinds: [],
      cluePredicates: [],
      clueMatch: "any",
      answerMeanings: [],
      answerFormats: [],
      steps: [],
      offset: 0,
    }));
    setQueueMode(false);
    setView("tasks");
    setActiveId(taskId);
  };

  const clearCellFilter = () => {
    setQuery((current) => ({
      ...current,
      clueTypes: [],
      clueOperations: [],
      clueKinds: [],
      cluePredicates: [],
      clueMatch: "any",
      answerMeanings: [],
      answerFormats: [],
      steps: [],
      offset: 0,
    }));
  };

  const ledgerView =
    view === "absence" || view === "residual" || view === "targets" || view === "selection"
      ? view
      : "";

  const openDistributionValue = (
    dimension: DistributionDimension,
    value: string,
    step: number | null,
  ) => {
    setQuery({ ...INITIAL_QUERY, ...distributionFilter(dimension, value, step) });
    setQueueMode(false);
    setView("tasks");
    setActiveId(null);
  };

  const chooseView = (next: View) => {
    setView(next);
    setLedgerOffset(0);
    if (next !== "tasks") {
      setQueueMode(false);
    }
  };

  const gold = facets?.input_kind === "gold";
  const title = gold ? "CAD-QA gold oracle review" : "CAD-QA dataset browser";
  const countLabel =
    facets === null
      ? "loading…"
      : gold
        ? `${facets.task_count} gold ${facets.task_count === 1 ? "record" : "records"}`
        : `${facets.task_count} ${facets.task_count === 1 ? "task" : "tasks"}`;
  const progress = gold ? (facets?.gold_progress ?? null) : null;
  const progressLabel =
    progress === null
      ? null
      : [
          `${progress.verified} verified`,
          `${progress.proposed} proposed`,
          ...(progress.rejected > 0 ? [`${progress.rejected} rejected`] : []),
          ...(progress.stale > 0 ? [`${progress.stale} stale`] : []),
        ].join(" · ");

  return (
    <div className="app">
      <header className="topbar">
        <h1>{title}</h1>
        <span className="topbar-meta">{countLabel}</span>
        {progressLabel === null ? null : <span className="topbar-meta">{progressLabel}</span>}
        <nav className="topbar-nav">
          <button
            type="button"
            className={view === "tasks" ? "active" : ""}
            onClick={() => chooseView("tasks")}
          >
            Tasks
          </button>
          <button
            type="button"
            className={view === "distribution" ? "active" : ""}
            onClick={() => chooseView("distribution")}
          >
            Distribution
          </button>
          <button
            type="button"
            className={view === "coverage" ? "active" : ""}
            onClick={() => chooseView("coverage")}
          >
            Review coverage
          </button>
          <button
            type="button"
            className={view === "support" ? "active" : ""}
            onClick={() => chooseView("support")}
          >
            Support table
          </button>
          <select value={ledgerView} onChange={(event) => chooseView(event.target.value as View)}>
            <option value="" disabled>
              Other…
            </option>
            <option value="absence">Absence ledger</option>
            <option value="residual">Residual ledger</option>
            <option value="targets">Target ledger</option>
            <option value="selection">Release selection</option>
          </select>
        </nav>
      </header>
      {error === null ? null : <div className="error-banner">{error}</div>}
      {view === "tasks" ? (
        <main
          className="layout"
          style={
            {
              "--right-width": `${tracesEnabled && rightPaneView === "traces" ? traceWidth : 360}px`,
            } as CSSProperties
          }
        >
          <TaskList
            facets={facets}
            page={page}
            queue={queue}
            queueMode={queueMode}
            query={query}
            activeId={activeId}
            onQueryChange={setQuery}
            onClearCell={clearCellFilter}
            onToggleQueue={() => {
              const next = !queueMode;
              setQueueMode(next);
              if (!next) setQueue(null);
              setQuery((current) => ({ ...current, offset: 0 }));
            }}
            onSelect={setActiveId}
          />
          <section className="stage">
            <SceneView scene={scene} />
            {sceneError === null ? null : <p className="scene-error">{sceneError}</p>}
          </section>
          <aside className="right-pane">
            {tracesEnabled ? (
              <nav className="pane-tabs">
                <button
                  type="button"
                  className={rightPaneView === "task" ? "active" : ""}
                  onClick={() => chooseRightPane("task")}
                >
                  Task
                </button>
                <button
                  type="button"
                  className={rightPaneView === "traces" ? "active" : ""}
                  onClick={() => chooseRightPane("traces")}
                >
                  Traces
                  {tracePage === null ? null : (
                    <span className="tab-count">{tracePage.traces.length}</span>
                  )}
                </button>
              </nav>
            ) : null}
            <div className="pane-body">
              <div className="pane-view" hidden={tracesEnabled && rightPaneView === "traces"}>
                <TaskDetail
                  detail={detail}
                  scene={scene}
                  sceneError={sceneError}
                  review={review}
                  facets={facets}
                  reviewEnabled={facets?.review_enabled ?? false}
                  reviewReason={facets?.review_reason ?? null}
                  onReview={handleReview}
                  onGoldVerdict={handleGoldVerdict}
                />
              </div>
              {tracesEnabled ? (
                <div className="pane-view trace-view" hidden={rightPaneView !== "traces"}>
                  <TraceView
                    page={tracePage}
                    pageError={tracePageErrorView}
                    detail={traceDetail}
                    detailError={traceDetailErrorView}
                    selectionKey={activeSelectionKey}
                    onSelect={selectTrace}
                  />
                </div>
              ) : null}
            </div>
            {tracesEnabled && rightPaneView === "traces" ? (
              <div
                className="trace-resize"
                role="separator"
                aria-orientation="vertical"
                aria-label="Resize eval trace pane"
                onPointerDown={startTraceResize}
              />
            ) : null}
          </aside>
        </main>
      ) : view === "distribution" ? (
        <main className="distribution-layout">
          <DistributionView
            distribution={distribution}
            facets={facets}
            support={supportTable}
            onOpen={openDistributionValue}
            onOpenSupport={() => chooseView("support")}
          />
        </main>
      ) : view === "coverage" ? (
        <main className="coverage-layout">
          <CoverageView
            coverage={coverage}
            support={supportTable}
            onOpenPredicate={openPredicate}
            onOpenAnswer={openAnswer}
            onOpenClueCombination={openClueCombination}
            onOpenTask={openCoverageTask}
            onOpenSupport={() => chooseView("support")}
          />
        </main>
      ) : view === "support" ? (
        <main className="support-layout">
          <SupportView support={supportTable} />
        </main>
      ) : (
        <main className="ledger-layout">
          {view === "absence" ? (
            <LedgerView
              title="Dataset release absence ledger"
              description="Why each absent program, capability, or capacity was dropped. Derived and read-only."
              page={absence as LedgerPage<Record<string, unknown>> | null}
              columns={ABSENCE_COLUMNS}
              offset={ledgerOffset}
              limit={LEDGER_LIMIT}
              onPage={setLedgerOffset}
            />
          ) : view === "residual" ? (
            <LedgerView
              title="Dataset release geometry residual ledger"
              description="The CAD graph kernel-oracle differential result per drawn program. Derived and read-only."
              page={residual as LedgerPage<Record<string, unknown>> | null}
              columns={RESIDUAL_COLUMNS}
              offset={ledgerOffset}
              limit={LEDGER_LIMIT}
              onPage={setLedgerOffset}
            />
          ) : view === "targets" ? (
            <LedgerView
              title="Live target ledger"
              description="Accepted, rejected, and remaining counts per quota target, with the controller's deficit class and allocation detail. Read-only."
              page={targets as LedgerPage<Record<string, unknown>> | null}
              columns={TARGET_LEDGER_COLUMNS}
              offset={ledgerOffset}
              limit={LEDGER_LIMIT}
              onPage={setLedgerOffset}
            />
          ) : (
            <LedgerView
              title="Release selection"
              description="How each release target was filled from the accepted candidate pool, with the disposition and bound. Read-only."
              page={selection as LedgerPage<Record<string, unknown>> | null}
              columns={RELEASE_SELECTION_COLUMNS}
              offset={ledgerOffset}
              limit={LEDGER_LIMIT}
              onPage={setLedgerOffset}
            />
          )}
        </main>
      )}
    </div>
  );
}
