import { describe, expect, it } from "vite-plus/test";
import { buildDiagnostics, fullPrompt } from "./diagnostics";
import type { Facets, OracleRecord, ScenePayload, TaskDetail, TaskReview } from "./types";

const FACETS: Facets = {
  task_count: 3,
  input_kind: "release",
  input_path: "runs/run0001/release.parquet",
  splits: ["train"],
  target_categories: ["edge"],
  answer_meanings: ["length"],
  answer_formats: ["number"],
  clue_types: ["property"],
  clue_operations: ["area"],
  steps: [1],
  program_families: ["family"],
  review_states: ["unreviewed", "pending", "pass", "defect"],
  state_scopes: [],
  review_enabled: true,
  review_reason: null,
  review_queue_enabled: true,
  review_queue_reason: null,
  eval_traces_enabled: false,
  eval_runs: [],
  gold_progress: null,
};

const DETAIL: TaskDetail = {
  task_id: "cadqatask:aaa",
  split: "train",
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
  program_lines: [],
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
    choices: [],
    bounds_min: [0, 0, 0],
    bounds_max: [1, 1, 1],
    triangle_count: 12,
    segment_count: 34,
  };
}

// goldRecord is the minimal accepted gold record. A test overrides the task,
// reference sets, clues, or covers that its assertion needs.
function goldRecord(overrides: Partial<OracleRecord> = {}): OracleRecord {
  return {
    slug: "box-volume",
    verification: {
      status: "proposed",
      verified_by: null,
      verified_at: null,
      rationale: "no verdict",
      gold_query: { status: "passed", stdout: "1000", checked_at: "2026-11-27" },
      rejection: {
        reason: "the clue chain is not narrowing\n\nI expect each clue to drop a member.",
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
    reference_sets: [],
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
    ...overrides,
  };
}

describe("fullPrompt", () => {
  it("uses the record's convention note for the conventions block", () => {
    const base = goldRecord();
    const oracle = goldRecord({
      task: {
        ...base.task,
        target_category: "cadquery_workplane",
        answer_meaning: "cadquery_workplane_state",
        question: "What are the origin, x direction, and normal of the target CadQuery workplane?",
        convention_note:
          "A CadQuery workplane's x direction is its local +x axis; its origin, x direction, and normal are in the program frame.",
      },
    });
    const detail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      oracle,
      program: oracle.program.text,
    };

    const prompt = fullPrompt(detail);
    expect(prompt).toContain("Directions use the program frame:");
    expect(prompt).toContain("Faces, edges, and vertices are those of the final solid state.");
    expect(prompt).toContain("A CadQuery workplane's x direction is its local +x axis");
    expect(prompt.indexOf("Directions use")).toBeLessThan(
      prompt.indexOf("Faces, edges, and vertices"),
    );
    expect(prompt.indexOf("Faces, edges, and vertices")).toBeLessThan(
      prompt.indexOf("A CadQuery workplane's"),
    );

    const plainDetail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      oracle: goldRecord(),
      program: goldRecord().program.text,
    };
    const plainPrompt = fullPrompt(plainDetail);
    expect(plainPrompt).toContain("Faces, edges, and vertices are those of the final solid state.");
    expect(plainPrompt).not.toContain("A CadQuery workplane's");
  });

  it("puts the record's seam convention before the program", () => {
    const base = goldRecord();
    const note =
      "Assume a seam that a curved surface uses to close on itself is not a vertex of the solid. For this CadQuery solid, a seam marks where the curved surface's parameterization closes: it is a representation artifact of the kernel that built the solid, never a candidate, a reference, or part of an answer.";
    const oracle = goldRecord({
      task: {
        ...base.task,
        target_category: "vertex",
        answer_meaning: "position",
        convention_note: note,
      },
    });
    const detail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      oracle,
      program: oracle.program.text,
    };

    const prompt = fullPrompt(detail);
    expect(prompt).toContain(note);
    expect(prompt.indexOf(note)).toBeLessThan(prompt.indexOf("```python"));
  });

  it("defines added and removed material for a record that names a region", () => {
    const base = goldRecord();
    const oracle = goldRecord({
      task: {
        ...base.task,
        target_category: "region",
        question: "What is the volume of the target added material?",
      },
    });
    const detail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      oracle,
      program: oracle.program.text,
    };

    const prompt = fullPrompt(detail);
    expect(prompt).toContain(
      "Added material is the material a CadQuery operation's result contains that the state before it did not; removed material is the material the state before it contained that the result does not. Example: from a state holding a 2 mm cube to a later state holding a 5 mm cube that contains it, the operation between them added 125 - 8 = 117 cubic millimetres of material.",
    );
    expect(prompt.indexOf("Faces, edges, and vertices")).toBeLessThan(
      prompt.indexOf("Added material is the material"),
    );
    expect(prompt.indexOf("Added material is the material")).toBeLessThan(
      prompt.indexOf("```python"),
    );

    const faceDetail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      oracle: goldRecord(),
      program: goldRecord().program.text,
    };
    expect(fullPrompt(faceDetail)).not.toContain("Added material is the material");
  });

  it("states that an answer-equivalent target is one candidate", () => {
    const base = goldRecord();
    const oracle = goldRecord({
      task: {
        ...base.task,
        target_category: "face",
        answer_meaning: "area",
        question: "What is the area of the target face?",
      },
      answer: {
        ...base.answer,
        answer_equivalent_set: [
          { subject: "face-a", value: "1051.773086954" },
          { subject: "face-b", value: "1051.773086954" },
        ],
      },
    });
    const detail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      oracle,
      program: oracle.program.text,
    };

    const prompt = fullPrompt(detail);
    const sentence =
      "More than one candidate can satisfy the clues, and every one that does has the same answer. The target is one of them; give the answer for one target, not a total over all of them.";
    expect(prompt).toContain(sentence);
    expect(prompt.indexOf("Faces, edges, and vertices")).toBeLessThan(prompt.indexOf(sentence));
    expect(prompt.indexOf(sentence)).toBeLessThan(prompt.indexOf("```python"));

    const single = goldRecord({
      task: {
        ...base.task,
        target_category: "face",
        answer_meaning: "area",
        question: "What is the area of the target face?",
      },
      answer: {
        ...base.answer,
        answer_equivalent_set: [{ subject: "face-a", value: "600" }],
      },
    });
    const singleDetail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      oracle: single,
      program: single.program.text,
    };
    expect(fullPrompt(singleDetail)).not.toContain(sentence);
  });
});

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
    expect(message).toContain("## Review\n- latest: defect by maksym at 2026-11-30T10:00:00Z");
    expect(message).toContain("````markdown\nthe target edge is not the one the clue names\n````");
    expect(message).not.toContain("- note:");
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
    const oracle = goldRecord();
    const detail: TaskDetail = { ...DETAIL, oracle };

    const message = buildDiagnostics({
      detail,
      scene: scene(),
      sceneError: null,
      review: null,
      facets: { ...FACETS, input_kind: "gold", input_path: "oracles" },
      reviewEnabled: true,
      reviewReason: null,
    });

    expect(message).toContain("- input: gold · oracles");
    expect(message).toContain("## Gold record");
    expect(message).toContain("- status: proposed (rejected)");
    // The reviewer's note is a separate fenced block, so a multi-line reason is
    // not mistaken for another diagnostics row.
    expect(message).toContain(
      "## Review\n- rejected by maksym at 2026-11-28\n\n````markdown\n" +
        "the clue chain is not narrowing\n\nI expect each clue to drop a member.\n````",
    );
    expect(message).not.toContain("- rejection:");
    expect(message).not.toContain("## Current review");
    expect(message).toContain("Directions use the program frame.");
  });

  it("groups a named-set prompt by subject with continuous numbering", () => {
    const oracle = goldRecord({
      task: {
        target_category: "face",
        question: "What is the area of the target face?",
        state_scope: "final",
        possible_answer_count: 8,
        task_reasoning_step_count: 7,
        answer_meaning: "area",
        answer_format: "number",
        native_answer_format: "number",
        geometry_required: true,
        uniqueness: "unique",
      },
      reference_sets: [
        {
          label: "R1",
          category: "face",
          state_scope: "final",
          statement: "Face R1 is a face whose area is greater than 30.",
          declaration: {
            category: "face",
            filters: { measurement: "area", comparator: "gt", threshold: "30" },
          },
          declared_count: 5,
          clue_orders: [1, 2],
        },
      ],
      clues: [
        {
          order: 1,
          clue_type: "property",
          clue_reduction_form: null,
          subject: { subject_kind: "reference_set", label: "R1" },
          statement: "Face R1 has an area less than 150.",
          narrows: { before: 5, after: 3 },
        },
        {
          order: 2,
          clue_type: "property",
          clue_reduction_form: null,
          subject: { subject_kind: "reference_set", label: "R1" },
          statement: "Face R1 has an area greater than 60.",
          narrows: { before: 3, after: 2 },
        },
        {
          order: 3,
          clue_type: "relation",
          clue_reduction_form: "named_reference_set",
          subject: { subject_kind: "target", label: null },
          statement: "The target face is adjacent to face R1 from clue 3.",
          narrows: { before: 8, after: 6 },
        },
        {
          order: 4,
          clue_type: "property",
          clue_reduction_form: null,
          statement: "The area of the target face is greater than 100.",
          narrows: { before: 6, after: 2 },
        },
        {
          order: 5,
          clue_type: "property",
          clue_reduction_form: null,
          statement: "The area of the target face is less than 180.",
          narrows: { before: 2, after: 1 },
        },
      ],
      covers: {
        target_category: "face",
        clue_types: ["property", "property", "relation", "property", "property"],
        clue_reduction_forms: ["named_reference_set"],
        answer_meaning: "area",
        answer_format: "number",
        task_reasoning_step_count: 7,
      },
    });
    const detail: TaskDetail = {
      ...DETAIL,
      prompt: null,
      prompt_sha256: null,
      oracle,
    };

    const message = buildDiagnostics({
      detail,
      scene: scene(),
      sceneError: null,
      review: null,
      facets: { ...FACETS, input_kind: "gold", input_path: "oracles" },
      reviewEnabled: true,
      reviewReason: null,
    });

    expect(message).toContain(
      "What is the area of the target face? Face R1 is a reference face, and you need it to find the target:",
    );
    expect(message).toContain(
      "Face R1:\n1. Face R1 is a face whose area is greater than 30.\n" +
        "2. Face R1 has an area less than 150.\n3. Face R1 has an area greater than 60.",
    );
    expect(message).toContain(
      "Target face:\n4. The target face is adjacent to face R1 from clue 3.\n" +
        "5. The area of the target face is greater than 100.\n" +
        "6. The area of the target face is less than 180.",
    );
  });
});
