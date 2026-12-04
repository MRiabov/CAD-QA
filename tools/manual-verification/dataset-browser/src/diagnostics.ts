import type { Facets, OracleRecord, ScenePayload, TaskDetail, TaskReview } from "./types";

// The fixed prompt prefix from `prompt-content.md` section 1.1. A gold record
// has no `04` render, so the review pane states the same convention the model
// receives; if the prefix changes, this line and the doc change together.
const FRAME_CONVENTION = "Directions use the program frame: +x is right, +y is back, +z is up.";

// The state sentence that completes the fixed part of the conventions block. `04` composes it from the
// typed `state_scope`; a scope the release renderer does not name yet keeps the
// block frame-only rather than inventing a phrase.
const STATE_SCOPE_PHRASE: Record<string, string> = {
  final: "the final solid state",
};

// The conditional sentence that defines added and removed material
// (`prompt-content.md` section 1.1). A gold record has no `04` render, so the
// review pane states it when the target or a reference set names material.
const REGION_MATERIAL_CONVENTION =
  "Added material is the material a CadQuery operation's result contains that the state before it did not; removed material is the material the state before it contained that the result does not. Example: from a state holding a 2 mm cube to a later state holding a 5 mm cube that contains it, the operation between them added 125 - 8 = 117 cubic millimetres of material.";

// The conditional sentence for an answer-equivalent set with more than one
// entry (`prompt-content.md` section 1.1). A gold record has no `04` render, so
// the review pane states it when the record's own set holds several
// equal-answer candidates.
const ANSWER_EQUIVALENT_CONVENTION =
  "More than one candidate can satisfy the clues, and every one that does has the same answer. The target is one of them; give the answer for one target, not a total over all of them.";

function namesMaterial(oracle: OracleRecord): boolean {
  return (
    oracle.task.target_category === "region" ||
    oracle.reference_sets.some(
      (set) => set.category === "region" || set.declaration.category === "region",
    )
  );
}

// The full conventions block a prompt puts before the program: the frame and
// state sentences, the material definition when the task names material, then
// the record's conditional note. The note is the task's own data, so the review
// pane never derives a prompt sentence from a category.
function conventionsBlock(oracle: OracleRecord): string {
  const scope = STATE_SCOPE_PHRASE[oracle.task.state_scope];
  const lines = [
    scope === undefined
      ? FRAME_CONVENTION
      : `${FRAME_CONVENTION} Faces, edges, and vertices are those of ${scope}.`,
  ];
  if (namesMaterial(oracle)) lines.push(REGION_MATERIAL_CONVENTION);
  if (oracle.task.convention_note) lines.push(oracle.task.convention_note);
  if (oracle.answer.answer_equivalent_set.length > 1) {
    lines.push(ANSWER_EQUIVALENT_CONVENTION);
  }
  return lines.join("\n");
}

// The category display words the reference-set preamble and group headers use.
// `prompts.yaml` owns them; these tables mirror `label.target_category` and
// `label.category_plural` for a gold record, which has no `04` render.
const CATEGORY_LABEL: Record<string, string> = {
  operation: "operation",
  feature: "feature",
  solid_state: "solid state",
  face: "face",
  edge: "edge",
  vertex: "vertex",
  cadquery_profile: "CadQuery profile",
  cadquery_workplane: "CadQuery workplane",
  region_added: "added material",
  region_removed: "removed material",
  scalar_value: "measured value",
  cadquery_program: "CadQuery program",
  edge_endpoint: "edge endpoint",
  path: "path",
  path_point: "path point",
  path_segment: "path segment",
  cadquery_selector_result: "CadQuery selector result",
};

const CATEGORY_PLURAL: Record<string, string> = {
  operation: "operations",
  feature: "features",
  solid_state: "solid states",
  face: "faces",
  edge: "edges",
  vertex: "vertices",
  cadquery_profile: "CadQuery profiles",
  cadquery_workplane: "CadQuery workplanes",
  region_added: "added material",
  region_removed: "removed material",
  scalar_value: "measured values",
  cadquery_program: "CadQuery programs",
  edge_endpoint: "edge endpoints",
  path: "paths",
  path_point: "path points",
  path_segment: "path segments",
  cadquery_selector_result: "CadQuery selector results",
};

export interface DiagnosticsInput {
  detail: TaskDetail;
  scene: ScenePayload | null;
  sceneError: string | null;
  review: TaskReview | null;
  facets: Facets | null;
  reviewEnabled: boolean;
  reviewReason: string | null;
}

function categoryLabel(category: string): string {
  return CATEGORY_LABEL[category] ?? category.replaceAll("_", " ");
}

function categoryPlural(category: string): string {
  return CATEGORY_PLURAL[category] ?? `${categoryLabel(category)}s`;
}

function capitalize(text: string): string {
  return text.length === 0 ? text : text[0].toUpperCase() + text.slice(1);
}

// The reference-set preamble continues the question's paragraph
// (`prompt-content.md` section 4.3). One set reads singular; several read
// plural, with the first set's category as the predicate noun.
function referenceSetPreamble(oracle: OracleRecord): string | null {
  const sets = oracle.reference_sets;
  if (sets.length === 0) return null;
  const list = capitalize(
    sets.map((set) => `${categoryLabel(set.category)} ${set.label}`).join(", "),
  );
  if (sets.length === 1) {
    return ` ${list} is a reference ${categoryLabel(sets[0].category)}, and you need it to find the target:`;
  }
  return ` ${list} are reference ${categoryPlural(sets[0].category)}, and you need them to find the target:`;
}

// The target chain header drops the target phrase's determiner
// (prompt-content.md section 4.3).
function targetChainHeader(oracle: OracleRecord): string {
  const category = oracle.task.target_category;
  const phrase =
    category === "solid_state" ? "final solid state" : `target ${categoryLabel(category)}`;
  return capitalize(phrase);
}

interface ClueChain {
  header: string;
  items: string[];
}

// Builds one clue chain per subject: a named set's chain opens with its
// declaration and then its set clues, and the target's chain starts with its
// first target clue. The chain header names the subject.
function clueChains(oracle: OracleRecord): ClueChain[] {
  const chains: ClueChain[] = [];
  const setOrders = new Set<number>();
  for (const set of oracle.reference_sets) {
    const setClues = set.clue_orders.flatMap((order) => {
      const clue = oracle.clues.find((entry) => entry.order === order);
      return clue === undefined ? [] : [clue.statement];
    });
    for (const order of set.clue_orders) setOrders.add(order);
    chains.push({
      header: capitalize(`${categoryLabel(set.category)} ${set.label}`),
      items: [set.statement, ...setClues],
    });
  }
  const targetClues = oracle.clues
    .filter((clue) => !setOrders.has(clue.order))
    .map((clue) => clue.statement);
  if (targetClues.length > 0) {
    chains.push({ header: targetChainHeader(oracle), items: targetClues });
  }
  return chains;
}

/** The block the `Full prompt` panel shows: the release prompt, or the record as Markdown. */
export function fullPrompt(detail: TaskDetail): string {
  if (detail.prompt !== null) return detail.prompt;
  const oracle = detail.oracle;
  if (oracle === null) return detail.program;
  const lines = [
    conventionsBlock(oracle),
    "",
    "```python",
    detail.program.trimEnd(),
    "```",
    "",
    oracle.task.question + (referenceSetPreamble(oracle) ?? ""),
  ];
  if (oracle.reference_sets.length > 0) {
    let number = 0;
    for (const chain of clueChains(oracle)) {
      lines.push("", `${chain.header}:`);
      for (const item of chain.items) {
        number += 1;
        lines.push(`${number}. ${item}`);
      }
    }
  } else if (oracle.clues.length > 0) {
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

//: The reviewer's own words are fenced, so a multi-line note never reads as
//: another diagnostics row and a Markdown or code fence inside it stays intact.
function noteBlock(note: string): string[] {
  return ["", "````markdown", note.trimEnd(), "````"];
}

function reviewLines(review: TaskReview | null): string[] {
  if (review === null) return ["- no verdict recorded yet"];
  const lines = [`- latest: ${review.verdict} by ${review.reviewer} at ${review.reviewed_at}`];
  if (review.scene_sha256 !== null) {
    lines.push(`- reviewed scene: v${review.scene_version ?? "?"} · ${review.scene_sha256}`);
  }
  if (review.defect_note !== null) lines.push(...noteBlock(review.defect_note));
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
  lines.push(
    `- environment: CadQuery ${oracle.environment.cadquery_version} · OCP ${oracle.environment.ocp_version} · Python ${oracle.environment.python_version} · oracle tool ${oracle.environment.oracle_tool_version}`,
  );
  return lines;
}

function goldReviewLines(oracle: OracleRecord): string[] | null {
  const rejection = oracle.verification.rejection;
  if (rejection === null) return null;
  return [
    `- rejected by ${rejection.rejected_by} at ${rejection.rejected_at}`,
    ...noteBlock(rejection.reason),
  ];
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
    const path = facets.input_path === "" ? "" : ` · ${facets.input_path}`;
    lines.push(`- input: ${facets.input_kind}${path}`);
  }
  lines.push(`- split: ${detail.split}`);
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
    const goldReview = goldReviewLines(oracle);
    if (goldReview !== null) lines.push("", "## Review", ...goldReview);
  } else if (reviewEnabled) {
    lines.push("", "## Review", ...reviewLines(review));
  } else {
    lines.push("", "## Review", `- review unavailable: ${reviewReason ?? "read-only input"}`);
  }

  return lines.join("\n");
}
