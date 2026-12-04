import { describe, expect, it } from "vite-plus/test";
import { buildDistributionSummary, distributionFilter, shareText } from "./distribution";
import type { DistributionValue, TaskDistribution } from "./types";

function value(name: string, count: number): DistributionValue {
  return { value: name, count, expected: false, flag: null, bound: null, target: null };
}

const DISTRIBUTION: TaskDistribution = {
  total: 5,
  distinct_programs: 1,
  sections: [
    {
      dimension: "clue_type",
      label: "Clue types",
      multi_valued: true,
      values: [value("property", 3), value("none", 1)],
      flagged_count: 0,
      share_total: 5,
    },
    {
      dimension: "answer_meaning",
      label: "Answer meaning",
      multi_valued: false,
      values: [value("length", 3), value("area", 2)],
      flagged_count: 0,
      share_total: 5,
    },
    {
      dimension: "answer_format",
      label: "Answer format",
      multi_valued: false,
      values: [
        value("number", 4),
        { value: "bounding_box", count: 0, expected: true, flag: "missing", bound: null, target: null },
      ],
      flagged_count: 1,
      share_total: 5,
    },
  ],
  steps: [
    {
      step: 1,
      task_count: 2,
      sections: [
        {
          dimension: "target_category",
          label: "Target category",
          multi_valued: false,
          values: [value("edge", 1), value("face", 1)],
          flagged_count: 0,
          share_total: 2,
        },
      ],
    },
    {
      step: 7,
      task_count: 2,
      sections: [
        {
          dimension: "target_category",
          label: "Target category",
          multi_valued: false,
          values: [value("vertex", 2)],
          flagged_count: 0,
          share_total: 2,
        },
      ],
    },
  ],
  flagged_count: 1,
  expected_basis: "support table and balance policy",
  policy_path: "generator/config/p1/balance.yaml",
};

describe("buildDistributionSummary", () => {
  it("writes the input, the counts, and the counting rule", () => {
    const summary = buildDistributionSummary(DISTRIBUTION, "release", "/tmp/release.parquet");

    expect(summary).toContain("# Dataset distribution");
    expect(summary).toContain("- input: release · /tmp/release.parquet");
    expect(summary).toContain("- tasks: 5");
    expect(summary).toContain("- distinct programs: 1");
    expect(summary).toContain("- coverage: support table and balance policy");
    expect(summary).toContain("- gaps: 1");
    expect(summary).toContain("clue type and clue operation are multi-valued");
  });

  it("writes every section with its share of the tasks", () => {
    const summary = buildDistributionSummary(DISTRIBUTION, "release", "");

    expect(summary).toContain("## Clue types (a task can carry more than one)");
    expect(summary).toContain("- property: 3 (60%)");
    expect(summary).toContain("## Answer meaning");
    expect(summary).toContain("- area: 2 (40%)");
  });

  it("marks a gap inline and collects the gaps for an agent", () => {
    const summary = buildDistributionSummary(DISTRIBUTION, "release", "");

    expect(summary).toContain("- bounding_box: 0 (0%) — missing");
    expect(summary).toContain("## Coverage gaps");
    expect(summary).toContain("- Answer format · bounding_box: 0 (0%) — missing");
  });

  it("writes one compact group per reasoning step", () => {
    const summary = buildDistributionSummary(DISTRIBUTION, "release", "");

    expect(summary).toContain("## Per reasoning step");
    expect(summary).toContain("### Step 1 — 2 tasks");
    expect(summary).toContain("- Target category: edge (1, 50%); face (1, 50%)");
    expect(summary).toContain("### Step 7 — 2 tasks");
    expect(summary).toContain("- Target category: vertex (2, 100%)");
  });

  it("names an unknown input instead of leaving a blank", () => {
    expect(buildDistributionSummary(DISTRIBUTION, "", "")).toContain("- input: unknown");
    expect(buildDistributionSummary(DISTRIBUTION, "gold", "")).toContain("- input: gold");
  });
});

describe("shareText", () => {
  it("rounds a share of at least ten percent and keeps one decimal below", () => {
    expect(shareText(3, 5)).toBe("60%");
    expect(shareText(1, 12)).toBe("8.3%");
    expect(shareText(1, 0)).toBe("0%");
  });
});

describe("distributionFilter", () => {
  it("maps a clue value to the clue-type filter", () => {
    expect(distributionFilter("clue_type", "property", null)).toEqual({
      clueTypes: ["property"],
      clueMatch: "any",
    });
  });

  it("maps a per-step value to the value and the step count", () => {
    expect(distributionFilter("target_category", "edge", 7)).toEqual({
      targetCategories: ["edge"],
      steps: ["7"],
    });
  });

  it("maps the geometry and possible-answer dimensions", () => {
    expect(distributionFilter("geometry_required", "no", null)).toEqual({
      geometryRequired: "no",
    });
    expect(distributionFilter("possible_answer_count", "3", null)).toEqual({
      possibleAnswerMin: "3",
      possibleAnswerMax: "3",
    });
  });
});
