import type { TaskQuery } from "./api";
import type { DistributionDimension, DistributionSection, TaskDistribution } from "./types";

/** A value's share of the task count, as the view and the copy message print it. */
export function shareText(count: number, denominator: number): string {
  if (denominator === 0) return "0%";
  const percent = (count / denominator) * 100;
  return `${percent < 10 ? percent.toFixed(1) : Math.round(percent)}%`;
}

function summarySection(section: DistributionSection, denominator: number): string[] {
  const heading = section.multi_valued
    ? `## ${section.label} (a task can carry more than one)`
    : `## ${section.label}`;
  return [
    heading,
    ...section.values.map(
      (value) => `- ${value.value}: ${value.count} (${shareText(value.count, denominator)})`,
    ),
  ];
}

/**
 * One paste-ready Markdown distribution message for an agent.
 *
 * It carries the input, the counts, the counting rule, every whole-input
 * section, and every step group, so an agent can reason about the sample
 * without the browser. It writes nothing and carries no question.
 */
export function buildDistributionSummary(
  distribution: TaskDistribution,
  inputKind: string,
  inputPath: string,
): string {
  const input =
    inputKind === "" ? "unknown" : inputPath === "" ? inputKind : `${inputKind} · ${inputPath}`;
  const lines = [
    "# Dataset distribution",
    "",
    `- input: ${input}`,
    `- tasks: ${distribution.total}`,
    `- distinct programs: ${distribution.distinct_programs}`,
    "- counting: a task counts once per dimension value; clue type and clue operation are multi-valued",
  ];
  for (const section of distribution.sections) {
    lines.push("", ...summarySection(section, distribution.total));
  }
  if (distribution.steps.length > 0) {
    lines.push("", "## Per reasoning step");
  }
  for (const group of distribution.steps) {
    lines.push(
      "",
      `### Step ${group.step} — ${group.task_count} ${group.task_count === 1 ? "task" : "tasks"}`,
    );
    for (const section of group.sections) {
      const values = section.values
        .map(
          (value) => `${value.value} (${value.count}, ${shareText(value.count, group.task_count)})`,
        )
        .join("; ");
      lines.push(`- ${section.label}: ${values}`);
    }
  }
  return lines.join("\n");
}

/** The task-list filter a Distribution value applies when it is opened. */
export function distributionFilter(
  dimension: DistributionDimension,
  value: string,
  step: number | null,
): Partial<TaskQuery> {
  const query: Partial<TaskQuery> = {};
  switch (dimension) {
    case "split":
      query.splits = [value];
      break;
    case "subset":
      query.subsets = [value];
      break;
    case "step":
      query.steps = [value];
      break;
    case "clue_type":
      query.clueTypes = [value];
      query.clueMatch = "any";
      break;
    case "clue_operation":
      query.clueOperations = [value];
      break;
    case "answer_meaning":
      query.answerMeanings = [value];
      break;
    case "answer_format":
      query.answerFormats = [value];
      break;
    case "target_category":
      query.targetCategories = [value];
      break;
    case "program_family":
      query.programFamilies = [value];
      break;
    case "geometry_required":
      query.geometryRequired = value === "yes" ? "yes" : "no";
      break;
    case "state_scope":
      query.stateScopes = [value];
      break;
    case "possible_answer_count":
      query.possibleAnswerMin = value;
      query.possibleAnswerMax = value;
      break;
  }
  if (step !== null) {
    query.steps = [String(step)];
  }
  return query;
}
