import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { TraceView } from "./TraceView";
import type { TaskTraceDetail, TaskTracePage, TaskTraceSummary } from "./types";

const PASS: TaskTraceSummary = {
  run_id: "run-live-check",
  mode: "cadquery",
  llm_model: "deepseek-test",
  trial: 0,
  retry_index: 0,
  attempt_status: "completed",
  grade_status: "correct",
  verdict: "pass",
  tool_calls: 1,
  duration_ms: 4200,
  prompt_tokens: 900,
  completion_tokens: 120,
  cost_usd: 0.0021,
  started_at: "2026-12-03T09:00:00Z",
  reason: "",
};

const FAIL: TaskTraceSummary = {
  ...PASS,
  trial: 1,
  grade_status: "incorrect",
  verdict: "fail",
};

const PAGE: TaskTracePage = {
  available: true,
  reason: null,
  runs: [
    {
      run_id: "run-live-check",
      mode: "cadquery",
      llm_model: "deepseek-test",
      status: "complete",
    },
  ],
  traces: [PASS, FAIL],
};

const DETAIL: TaskTraceDetail = {
  summary: FAIL,
  messages: [
    {
      role: "system",
      content: "system prompt",
      reasoning: "",
      message_kind: null,
      tool_calls: [],
      tool_call_id: "",
      tool_name: "",
      exit_code: null,
      timed_out: false,
      timestamp: "2026-12-03T09:00:00Z",
      prompt_tokens: null,
      completion_tokens: null,
      cost_usd: null,
      service_tier: null,
    },
    {
      role: "assistant",
      content: "running the check",
      reasoning: "the volume is a box",
      message_kind: null,
      tool_calls: [{ id: "call-1", name: "bash", arguments: { command: "print(42)" } }],
      tool_call_id: "",
      tool_name: "",
      exit_code: null,
      timed_out: false,
      timestamp: "2026-12-03T09:00:01Z",
      prompt_tokens: 900,
      completion_tokens: 40,
      cost_usd: 0.001,
      service_tier: null,
    },
    {
      role: "tool",
      content: "42",
      reasoning: "",
      message_kind: null,
      tool_calls: [],
      tool_call_id: "call-1",
      tool_name: "bash",
      exit_code: 0,
      timed_out: false,
      timestamp: "2026-12-03T09:00:02Z",
      prompt_tokens: null,
      completion_tokens: null,
      cost_usd: null,
      service_tier: null,
    },
  ],
};

function markup(page: TaskTracePage, detail: TaskTraceDetail | null): string {
  return renderToStaticMarkup(
    <TraceView
      page={page}
      pageError={null}
      detail={detail}
      detailError={null}
      selectionKey={`run-live-check\u00001\u00000`}
      onSelect={() => undefined}
    />,
  );
}

describe("TraceView", () => {
  it("labels each switchable attempt with its verdict", () => {
    const html = markup(PAGE, DETAIL);

    expect(html).toContain("trial 1");
    expect(html).toContain("trial 2");
    expect(html).toContain("trace-badge pass");
    expect(html).toContain("trace-badge fail");
    expect(html).toContain("1 failed");
  });

  it("renders reasoning, the shell call, and the tool result", () => {
    const html = markup(PAGE, DETAIL);

    expect(html).toContain("the volume is a box");
    expect(html).toContain("$ print(42)");
    expect(html).toContain("42");
    expect(html).toContain("exit 0");
  });

  it("names the reason when no evaluation run is configured", () => {
    const html = markup(
      { available: false, reason: "pass --eval-run", runs: [], traces: [] },
      null,
    );

    expect(html).toContain("pass --eval-run");
  });
});
