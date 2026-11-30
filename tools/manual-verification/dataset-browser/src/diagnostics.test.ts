import { describe, expect, it } from "vite-plus/test";
import { buildDiagnostics } from "./diagnostics";
import type { Facets, OracleRecord, ScenePayload, TaskDetail, TaskReview } from "./types";

const FACETS: Facets = {
  task_count: 3,
  input_kind: "release",
  source_path: "runs/run0001/release.parquet",
  splits: ["train"],
  subsets: ["main"],
  target_categories: ["edge"],
  answer_meanings: ["length"],
  review_enabled: true,
  review_reason: null,
  review_queue_enabled: true,
  review_queue_reason: null,
  gold_progress: null,
};

const DETAIL: TaskDetail = {
  task_id: "cadqatask:aaa",
  split: "train",
  subset: "main",
  target_category: "edge",
  answer_format: "number",
  answer_meaning: "length",
  answer: "1000",
  prompt: "Directions use the program frame.\n\n```python\nresult = 1\n```\n\nHow long?",
  prompt_sha256: "a".repeat(64),
  program_id: "cadqaprog:shared",
  program_sha256: "b".repeat(64),
  program: "result = 1\n",
  definition_sha256: "c".repeat(64),
  choices: [],
  diagnostics: [{ label: "target category", value: "edge" }],
  oracle: null,
};

const REVIEW: TaskReview = {
  task_id: "cadqatask:aaa",
  definition_sha256: "c".repeat(64),
  prompt_sha256: "a".repeat(64),
  verdict: "defect",
  reviewer: "maksym",
  reviewed_at: "2026-11-30T10:00:00Z",
  defect_note: "the target edge is not the one the clue names",
  scene_sha256: "d".repeat(64),
  scene_version: 1,
};

function scene(): ScenePayload {
  return {
    scene_version: 1,
    parts: [],
    legend: [],
    labels: [],
    bounds_min: [0, 0, 0],
    bounds_max: [1, 1, 1],
    triangle_count: 12,
    segment_count: 34,
  };
}

describe("buildDiagnostics", () => {
  it("carries only the reproducing context", () => {
    const message = buildDiagnostics({
      detail: DETAIL,
      scene: scene(),
      sceneError: null,
      review: REVIEW,
      facets: FACETS,
      reviewEnabled: true,
      reviewReason: null,
    });

    expect(message).toContain("# Dataset browser diagnostics: cadqatask:aaa");
    expect(message).not.toContain("## Question");
    expect(message).toContain("- input: release · runs/run0001/release.parquet");
    expect(message).toContain("- program_sha256: " + "b".repeat(64));
    expect(message).toContain("- scene: 12 triangles · 34 line segments · scene v1");
    expect(message).toContain("````text\nDirections use the program frame.");
    expect(message).toContain("- target category: edge");
    expect(message).toContain("## Answer\n\n1000");
    expect(message).toContain("- latest: defect by maksym at 2026-11-30T10:00:00Z");
    expect(message).toContain("- note: the target edge is not the one the clue names");
  });

  it("names the scene error instead of counts", () => {
    const message = buildDiagnostics({
      detail: DETAIL,
      scene: null,
      sceneError: "program execution failed",
      review: null,
      facets: FACETS,
      reviewEnabled: true,
      reviewReason: null,
    });

    expect(message).toContain("- scene: unavailable — program execution failed");
    expect(message).toContain("- no verdict recorded yet");
  });

  it("reports a read-only input", () => {
    const message = buildDiagnostics({
      detail: DETAIL,
      scene: null,
      sceneError: null,
      review: null,
      facets: null,
      reviewEnabled: false,
      reviewReason: "read-only input",
    });

    expect(message).toContain("- scene: still loading");
    expect(message).toContain("- review unavailable: read-only input");
  });

  it("reports the gold record state instead of a review verdict", () => {
    const oracle = {
      slug: "box-volume",
      verification: {
        status: "proposed",
        verified_by: null,
        verified_at: null,
        rationale: "no verdict",
        gold_query: { status: "passed", stdout: "1000", checked_at: "2026-11-27" },
        rejection: {
          reason: "the clue chain is not narrowing",
          rejected_by: "maksym",
          rejected_at: "2026-11-28",
        },
      },
      environment: {
        cadquery_version: "2.5",
        ocp_version: "7.8",
        python_version: "3.12",
        oracle_tool_version: "1",
      },
      program: { program_id: "p", program_sha256: "e".repeat(64), text: "result = 1\n" },
      task: {
        target_category: "face",
        question: "What is the target face area?",
        state_scope: "final",
        possible_answer_count: 1,
        task_reasoning_step_count: 1,
        answer_meaning: "area",
        answer_format: "number",
        native_answer_format: "number",
        geometry_required: true,
        uniqueness: "unique",
      },
      clues: [],
      answer: {
        value_kind: "number",
        value: "600",
        unit: "square_millimetre",
        tolerance: null,
        scoring_rule: "exact",
        evidence_kind: "face",
        evidence_rule: "area",
        answer_equivalent_set: [],
      },
      gold_query: {
        language: "python",
        code: "print(600)",
        expected_stdout: "600",
        sha256: "f".repeat(64),
      },
      covers: {
        target_category: "face",
        clue_types: [],
        clue_reduction_forms: [],
        answer_meaning: "area",
        answer_format: "number",
        task_reasoning_step_count: 1,
      },
      excluded: [],
      notes: [],
    } satisfies OracleRecord;
    const detail: TaskDetail = { ...DETAIL, oracle };

    const message = buildDiagnostics({
      detail,
      scene: scene(),
      sceneError: null,
      review: null,
      facets: { ...FACETS, input_kind: "gold", source_path: "oracles" },
      reviewEnabled: true,
      reviewReason: null,
    });

    expect(message).toContain("- input: gold · oracles");
    expect(message).toContain("## Gold record");
    expect(message).toContain("- status: proposed (rejected)");
    expect(message).toContain(
      "- rejection: the clue chain is not narrowing (by maksym at 2026-11-28)",
    );
    expect(message).not.toContain("## Current review");
    expect(message).toContain("Directions use the program frame.");
  });
});
