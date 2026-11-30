import type { Facets, OracleRecord, ScenePayload, TaskDetail, TaskReview } from "./types";

// The fixed prompt prefix from `prompt-content.md` section 1.1. A gold record
// has no `04` render, so the review pane states the same convention the model
// receives; if the prefix changes, this line and the doc change together.
const FRAME_CONVENTION = "Directions use the program frame: +x is right, +y is back, +z is up.";

export interface DiagnosticsInput {
  detail: TaskDetail;
  scene: ScenePayload | null;
  sceneError: string | null;
  review: TaskReview | null;
  facets: Facets | null;
  reviewEnabled: boolean;
  reviewReason: string | null;
}

/** The block the `Full prompt` panel shows: the release prompt, or the record as Markdown. */
export function fullPrompt(detail: TaskDetail): string {
  if (detail.prompt !== null) return detail.prompt;
  const oracle = detail.oracle;
  if (oracle === null) return detail.program;
  const lines = [
    FRAME_CONVENTION,
    "",
    "```python",
    detail.program.trimEnd(),
    "```",
    "",
    oracle.task.question,
  ];
  if (oracle.clues.length > 0) {
    lines.push("", ...oracle.clues.map((clue) => `${clue.order}. ${clue.statement}`));
  }
  return lines.join("\n");
}

function sceneLine(scene: ScenePayload | null, sceneError: string | null): string {
  if (scene !== null) {
    return `${scene.triangle_count} triangles · ${scene.segment_count} line segments · scene v${scene.scene_version}`;
  }
  if (sceneError !== null) return `unavailable — ${sceneError}`;
  return "still loading";
}

function reviewLines(review: TaskReview | null): string[] {
  if (review === null) return ["- no verdict recorded yet"];
  const lines = [`- latest: ${review.verdict} by ${review.reviewer} at ${review.reviewed_at}`];
  if (review.defect_note !== null) lines.push(`- note: ${review.defect_note}`);
  if (review.scene_sha256 !== null) {
    lines.push(`- reviewed scene: v${review.scene_version ?? "?"} · ${review.scene_sha256}`);
  }
  return lines;
}

function goldLines(oracle: OracleRecord): string[] {
  const verification = oracle.verification;
  const rejection = verification.rejection;
  const check = verification.gold_query;
  const lines = [
    `- status: ${rejection === null ? verification.status : `${verification.status} (rejected)`}`,
  ];
  if (verification.verified_by !== null) {
    lines.push(
      `- verified by: ${verification.verified_by} at ${verification.verified_at ?? "unknown"}`,
    );
  }
  lines.push(`- gold query: ${check.status}${check.stdout === null ? "" : ` · ${check.stdout}`}`);
  if (check.checked_at !== null) lines.push(`- gold query checked: ${check.checked_at}`);
  if (rejection !== null) {
    lines.push(
      `- rejection: ${rejection.reason} (by ${rejection.rejected_by} at ${rejection.rejected_at})`,
    );
  }
  lines.push(
    `- environment: CadQuery ${oracle.environment.cadquery_version} · OCP ${oracle.environment.ocp_version} · Python ${oracle.environment.python_version} · oracle tool ${oracle.environment.oracle_tool_version}`,
  );
  return lines;
}

/**
 * One paste-ready Markdown message for an agent.
 *
 * It carries the task identity, its input, the full prompt, the answer, the
 * hidden diagnostics rows, the current verdict, and the served scene state, so
 * an agent can reproduce the view without the browser. It writes nothing.
 */
export function buildDiagnostics(input: DiagnosticsInput): string {
  const { detail, scene, sceneError, review, facets, reviewEnabled, reviewReason } = input;
  const oracle = detail.oracle;
  const lines: string[] = [
    `# Dataset browser diagnostics: ${detail.task_id}`,
    "",
    "## Task",
    `- task_id: ${detail.task_id}`,
  ];

  if (facets !== null) {
    const path = facets.source_path === "" ? "" : ` · ${facets.source_path}`;
    lines.push(`- input: ${facets.input_kind}${path}`);
  }
  lines.push(`- split / subset: ${detail.split} / ${detail.subset}`);
  lines.push(`- program_id: ${detail.program_id}`);
  lines.push(`- program_sha256: ${detail.program_sha256}`);
  if (detail.prompt_sha256 !== null) lines.push(`- prompt_sha256: ${detail.prompt_sha256}`);
  if (detail.definition_sha256 !== null) {
    lines.push(`- definition_sha256: ${detail.definition_sha256}`);
  }
  lines.push(`- scene: ${sceneLine(scene, sceneError)}`);

  // Four backticks: the release prompt already contains a ```python fence.
  lines.push("", "## Full prompt", "", "````text", fullPrompt(detail).trimEnd(), "````");
  lines.push("", "## Answer", "", detail.answer);

  if (detail.diagnostics.length > 0) {
    lines.push("", "## Diagnostics");
    for (const entry of detail.diagnostics) lines.push(`- ${entry.label}: ${entry.value}`);
  }
  if (detail.choices.length > 0) {
    lines.push("", "## Choices");
    for (const choice of detail.choices) lines.push(`- ${choice.label}: ${choice.candidate}`);
  }

  if (oracle !== null) {
    lines.push("", "## Gold record", ...goldLines(oracle));
  } else if (reviewEnabled) {
    lines.push("", "## Current review", ...reviewLines(review));
  } else {
    lines.push(
      "",
      "## Current review",
      `- review unavailable: ${reviewReason ?? "read-only input"}`,
    );
  }

  return lines.join("\n");
}
