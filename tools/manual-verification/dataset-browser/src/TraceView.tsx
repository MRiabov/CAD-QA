import { useEffect, useState } from "react";
import type {
  EvalMode,
  TaskTraceDetail,
  TaskTracePage,
  TaskTraceSummary,
  TraceMessage,
  TraceToolCall,
} from "./types";

interface TraceViewProps {
  page: TaskTracePage | null;
  pageError: string | null;
  detail: TaskTraceDetail | null;
  detailError: string | null;
  selectionKey: string | null;
  onSelect: (trace: TaskTraceSummary) => void;
}

function traceKey(summary: TaskTraceSummary): string {
  return `${summary.run_id}\u0000${summary.trial}\u0000${summary.retry_index}`;
}

function formatDuration(milliseconds: number): string {
  return `${(milliseconds / 1000).toFixed(1)}s`;
}

function formatCost(cost: number | null): string {
  return cost === null ? "—" : `$${cost.toFixed(4)}`;
}

function argumentText(value: unknown): string {
  if (typeof value === "string") return value;
  if (value === null || value === undefined) return "";
  return JSON.stringify(value, null, 2);
}

function toolInput(call: TraceToolCall): { command: string; isShell: boolean } {
  if (call.name === "bash") {
    return { command: argumentText(call.arguments.command), isShell: true };
  }
  if (call.name === "submit_answer") {
    return { command: argumentText(call.arguments.answer), isShell: false };
  }
  return { command: JSON.stringify(call.arguments, null, 2), isShell: false };
}

function ToolBlock({ call, result }: { call: TraceToolCall | null; result: TraceMessage | null }) {
  const name = call?.name ?? result?.tool_name ?? "tool";
  const input = call === null ? null : toolInput(call);
  const failed = result !== null && (result.timed_out || (result.exit_code ?? 0) !== 0);
  return (
    <section className={`trace-tool ${failed ? "failed" : ""}`}>
      <header className="trace-tool-head">
        <span className="trace-tool-name">{name}</span>
        {result === null ? null : result.timed_out ? (
          <span className="trace-exit bad">timed out</span>
        ) : (
          <span className={`trace-exit ${result.exit_code === 0 ? "ok" : "bad"}`}>
            exit {result.exit_code ?? "?"}
          </span>
        )}
      </header>
      {input === null ? null : (
        <pre className="trace-tool-input">
          {input.isShell ? `$ ${input.command}` : input.command}
        </pre>
      )}
      {result === null ? (
        call?.name === "submit_answer" ? null : (
          <p className="trace-tool-pending">No result recorded.</p>
        )
      ) : (
        <pre className="trace-tool-output">{result.content || "[no output]"}</pre>
      )}
    </section>
  );
}

function AssistantMessage({
  message,
  results,
}: {
  message: TraceMessage;
  results: Map<string, TraceMessage>;
}) {
  const usage =
    message.prompt_tokens === null
      ? null
      : `${message.prompt_tokens} in · ${message.completion_tokens ?? 0} out`;
  return (
    <article className="trace-message assistant">
      <header className="trace-message-head">
        <span className="trace-role">Assistant</span>
        {usage === null ? null : <span className="trace-usage">{usage}</span>}
      </header>
      {message.reasoning ? (
        <details className="trace-thinking">
          <summary>Reasoning · {message.reasoning.length} chars</summary>
          <pre>{message.reasoning}</pre>
        </details>
      ) : null}
      {message.content ? <pre className="trace-text">{message.content}</pre> : null}
      {message.tool_calls.map((call) => (
        <ToolBlock key={call.id} call={call} result={results.get(call.id) ?? null} />
      ))}
    </article>
  );
}

function TraceStream({ detail }: { detail: TaskTraceDetail }) {
  const results = new Map<string, TraceMessage>();
  const paired = new Set<string>();
  for (const message of detail.messages) {
    if (message.role === "tool" && message.tool_call_id) {
      results.set(message.tool_call_id, message);
    }
  }
  for (const message of detail.messages) {
    if (message.role !== "assistant") continue;
    for (const call of message.tool_calls) {
      if (results.has(call.id)) paired.add(call.id);
    }
  }

  return (
    <div className="trace-stream">
      {detail.messages.map((message, index) => {
        const key = `${index}-${message.timestamp}`;
        if (message.role === "tool") {
          if (message.tool_call_id && paired.has(message.tool_call_id)) return null;
          return <ToolBlock key={key} call={null} result={message} />;
        }
        if (message.role === "system") {
          if (message.message_kind === "error") {
            return (
              <article key={key} className="trace-message error">
                <header className="trace-message-head">
                  <span className="trace-role">Harness error</span>
                </header>
                <pre className="trace-text">{message.content}</pre>
              </article>
            );
          }
          return (
            <details key={key} className="trace-system">
              <summary>System prompt · {message.content.length} chars</summary>
              <pre>{message.content}</pre>
            </details>
          );
        }
        if (message.role === "user") {
          return (
            <article key={key} className={`trace-message user ${message.message_kind ?? ""}`}>
              <header className="trace-message-head">
                <span className="trace-role">
                  {message.message_kind === "nudge" ? "Nudge" : "User"}
                </span>
              </header>
              <pre className="trace-text">{message.content}</pre>
            </article>
          );
        }
        return <AssistantMessage key={key} message={message} results={results} />;
      })}
    </div>
  );
}

function TraceSummary({ detail }: { detail: TaskTraceDetail }) {
  const summary = detail.summary;
  return (
    <div className="trace-summary">
      <dl>
        <div>
          <dt>run</dt>
          <dd>{summary.run_id}</dd>
        </div>
        <div>
          <dt>mode</dt>
          <dd>{summary.mode}</dd>
        </div>
        <div>
          <dt>LLM model</dt>
          <dd>{summary.llm_model}</dd>
        </div>
        <div>
          <dt>attempt</dt>
          <dd>
            {summary.attempt_status} · {summary.grade_status ?? "ungraded"}
          </dd>
        </div>
        <div>
          <dt>tokens</dt>
          <dd>
            {summary.prompt_tokens} in · {summary.completion_tokens} out
          </dd>
        </div>
        <div>
          <dt>cost</dt>
          <dd>{formatCost(summary.cost_usd)}</dd>
        </div>
        <div>
          <dt>duration</dt>
          <dd>{formatDuration(summary.duration_ms)}</dd>
        </div>
        <div>
          <dt>tool calls</dt>
          <dd>{summary.tool_calls}</dd>
        </div>
      </dl>
      {summary.reason ? <p className="trace-reason">{summary.reason}</p> : null}
    </div>
  );
}

export function TraceView({
  page,
  pageError,
  detail,
  detailError,
  selectionKey,
  onSelect,
}: TraceViewProps) {
  const [runId, setRunId] = useState<string>("");
  const [mode, setMode] = useState<EvalMode | "">("");
  const traces = page?.traces ?? [];
  const runChoices = (page?.runs ?? []).filter((run) =>
    traces.some((trace) => trace.run_id === run.run_id),
  );
  const modeChoices = [...new Set(traces.map((trace) => trace.mode))];
  const activeRun = runChoices.some((run) => run.run_id === runId) ? runId : "";
  const activeMode = activeRun === "" && mode !== "" && modeChoices.includes(mode) ? mode : "";
  const visible = traces.filter((trace) =>
    activeRun !== "" ? trace.run_id === activeRun : activeMode === "" || trace.mode === activeMode,
  );
  const firstVisible = visible[0] ?? null;

  useEffect(() => {
    if (firstVisible === null) return;
    if (visible.some((trace) => traceKey(trace) === selectionKey)) return;
    onSelect(firstVisible);
  }, [firstVisible, visible, selectionKey, onSelect]);

  if (pageError !== null) {
    return <p className="empty">{pageError}</p>;
  }
  if (page === null) {
    return <p className="empty">Loading eval traces…</p>;
  }
  if (!page.available) {
    return (
      <p className="empty">
        Eval traces unavailable: {page.reason ?? "no evaluation run configured"}.
      </p>
    );
  }
  if (page.traces.length === 0) {
    return (
      <p className="empty">
        No eval attempt for this task in {page.runs.length}{" "}
        {page.runs.length === 1 ? "run" : "runs"}.
      </p>
    );
  }

  const multipleRuns = page.runs.length > 1;
  const failed = visible.filter(
    (trace) => trace.verdict === "fail" || trace.verdict === "error",
  ).length;
  const runNumber = (candidate: string) =>
    page.runs.findIndex((run) => run.run_id === candidate) + 1;
  const chooseRun = (next: string) => {
    setRunId(next);
    setMode("");
  };
  const chooseMode = (next: EvalMode | "") => {
    setMode(next);
    setRunId("");
  };

  return (
    <section className="trace-pane">
      <header className="trace-pane-head">
        <h2>Eval traces</h2>
        <span className="meta">
          {visible.length === traces.length
            ? `${traces.length} ${traces.length === 1 ? "attempt" : "attempts"}`
            : `${visible.length} of ${traces.length} attempts`}{" "}
          · {failed} failed
        </span>
      </header>
      {runChoices.length > 1 || modeChoices.length > 1 ? (
        <div className="trace-filters">
          {runChoices.length > 1 ? (
            <div className="trace-filter" role="group" aria-label="Filter eval attempts by run">
              <span className="trace-filter-label">run</span>
              <button
                type="button"
                className={activeRun === "" ? "active" : ""}
                onClick={() => chooseRun("")}
              >
                all
              </button>
              {runChoices.map((run) => (
                <button
                  key={run.run_id}
                  type="button"
                  title={run.run_id}
                  className={activeRun === run.run_id ? "active" : ""}
                  onClick={() => chooseRun(run.run_id)}
                >
                  run {runNumber(run.run_id)}
                </button>
              ))}
            </div>
          ) : null}
          {modeChoices.length > 1 ? (
            <div className="trace-filter" role="group" aria-label="Filter eval attempts by harness">
              <span className="trace-filter-label">harness</span>
              <button
                type="button"
                className={activeMode === "" ? "active" : ""}
                onClick={() => chooseMode("")}
              >
                all
              </button>
              {modeChoices.map((choice) => (
                <button
                  key={choice}
                  type="button"
                  className={activeMode === choice ? "active" : ""}
                  onClick={() => chooseMode(choice)}
                >
                  {choice}
                </button>
              ))}
            </div>
          ) : null}
        </div>
      ) : null}
      <div className="trace-switcher" role="tablist" aria-label="Eval attempts">
        {visible.map((trace) => {
          const runIndex = page.runs.findIndex((run) => run.run_id === trace.run_id) + 1;
          const label = [
            ...(multipleRuns ? [`run ${runIndex}`] : []),
            `trial ${trace.trial + 1}`,
            ...(trace.retry_index > 0 ? [`retry ${trace.retry_index}`] : []),
          ].join(" · ");
          const active = traceKey(trace) === selectionKey;
          return (
            <button
              key={traceKey(trace)}
              type="button"
              role="tab"
              aria-selected={active}
              className={active ? "trace-tab active" : "trace-tab"}
              title={`${trace.run_id} · ${trace.mode} · ${trace.llm_model}`}
              onClick={() => onSelect(trace)}
            >
              <span className="trace-tab-label">{label}</span>
              <span className={`trace-badge ${trace.verdict}`}>{trace.verdict}</span>
            </button>
          );
        })}
      </div>
      {detailError !== null ? <p className="empty">{detailError}</p> : null}
      {detail === null ? (
        <p className="empty">Loading selected attempt…</p>
      ) : (
        <>
          <TraceSummary detail={detail} />
          <TraceStream detail={detail} />
        </>
      )}
    </section>
  );
}
