import type { TaskQuery } from "./api";
import type {
  DistributionDimension,
  DistributionSection,
  DistributionValue,
  TaskDistribution,
} from "./types";

/** A value's share of the task count, as the view and the copy message print it. */
export function shareText(count: number, denominator: number): string {
  if (count === 0 || denominator === 0) return "0%";
  const percent = (count / denominator) * 100;
  return `${percent < 10 ? percent.toFixed(1) : Math.round(percent)}%`;
}

/** A policy share in [0, 1] as the view and the copy message print it. */
export function percentText(share: number): string {
  const percent = share * 100;
  return `${percent < 10 ? percent.toFixed(1) : Math.round(percent)}%`;
}

/** Why a whole-input value carries a gap marker. */
export function flagLabel(value: DistributionValue): string {
  if (value.flag === "missing") return "missing";
  if (value.bound === null) return "below";
  return `below ${percentText(value.bound)}`;
}

/** The hover explanation for a gap marker. */
export function flagTitle(
  value: DistributionValue,
  dimension: DistributionDimension,
): string {
  switch (value.flag) {
    case "missing":
      return "Expected from the support table or balance policy, but no task in the input carries it.";
    case "below_minimum":
      return `Under the balance policy floor of ${percentText(value.bound ?? 0)}.`;
    case "below_target":
      if (dimension === "clue_operation" && value.target !== null) {
        return `Under the acceptable lower bound of ${percentText(
          value.bound ?? 0,
        )} (target ${percentText(value.target)}).`;
      }
      return `Under the Split task target of ${percentText(value.bound ?? 0)}.`;
    default:
      return "";
  }
}

function summarySection(section: DistributionSection): string[] {
  const heading = section.multi_valued
    ? `## ${section.label} (a task can carry more than one)`
    : `## ${section.label}`;
  return [
    heading,
    ...section.values.map((value) => {
      const flag = value.flag === null ? "" : ` — ${flagLabel(value)}`;
      return `- ${value.value}: ${value.count} (${shareText(
        value.count,
        section.share_total,
      )})${flag}`;
    }),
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
    `- coverage: ${distribution.expected_basis ?? "not compared"}`,
    `- gaps: ${distribution.flagged_count}`,
    "- counting: a task counts once per dimension value; clue type and clue operation are multi-valued",
    "- shares: task count, except clue operation, which divides by clue-operation occurrences",
  ];
  for (const section of distribution.sections) {
    lines.push("", ...summarySection(section));
  }
  const gaps = distribution.sections.flatMap((section) =>
    section.values
      .filter((value) => value.flag !== null)
      .map(
        (value) =>
          `- ${section.label} · ${value.value}: ${value.count} (${shareText(
            value.count,
            section.share_total,
          )}) — ${flagLabel(value)}`,
      ),
  );
  if (gaps.length > 0) {
    lines.push("", "## Coverage gaps", ...gaps);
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
          (value) =>
            `${value.value} (${value.count}, ${shareText(value.count, section.share_total)})`,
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
