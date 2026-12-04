import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { DistributionView } from "./DistributionView";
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
        { value: "number", count: 1, expected: true, flag: "below_minimum", bound: 0.05, target: null },
        { value: "bounding_box", count: 0, expected: true, flag: "missing", bound: null, target: null },
      ],
      flagged_count: 2,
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
  flagged_count: 2,
  expected_basis: "support table and balance policy",
  policy_path: "generator/config/p1/balance.yaml",
};

function markup(distribution: TaskDistribution | null): string {
  return renderToStaticMarkup(
    <DistributionView
      distribution={distribution}
      facets={null}
      support={null}
      onOpen={() => undefined}
      onOpenSupport={() => undefined}
    />,
  );
}

describe("DistributionView", () => {
  it("renders each section with its counts and share of the tasks", () => {
    const html = markup(DISTRIBUTION);

    expect(html).toContain("5 tasks");
    expect(html).toContain("1 distinct program");
    expect(html).toContain("Clue types");
    expect(html).toContain("a task can carry more than one");
    expect(html).toContain("property");
    expect(html).toContain("60%");
    expect(html).toContain("Answer meaning");
  });

  it("repeats the review dimensions at each reasoning step", () => {
    const html = markup(DISTRIBUTION);

    expect(html).toContain("Per reasoning step");
    expect(html).toContain("Step 1");
    expect(html).toContain("Step 7");
    expect(html).toContain("vertex");
    expect(html).toContain("100%");
  });

  it("marks a missing value and a value under its balance floor", () => {
    const html = markup(DISTRIBUTION);

    expect(html).toContain("bounding_box");
    expect(html).toContain("distribution-row flagged");
    expect(html).toContain("missing");
    expect(html).toContain("below 5.0%");
    expect(html).toContain("2 coverage gaps");
    expect(html).toContain("2 gaps");
  });

  it("divides clue-operation shares by occurrences and names the target", () => {
    const html = markup({
      ...DISTRIBUTION,
      sections: [
        {
          dimension: "clue_operation",
          label: "Clue operations",
          multi_valued: true,
          values: [
            {
              value: "angle",
              count: 24,
              expected: true,
              flag: "below_target",
              bound: 0.065,
              target: 0.13,
            },
          ],
          flagged_count: 1,
          share_total: 554,
        },
      ],
      flagged_count: 1,
    });

    expect(html).toContain("shares are of clue-operation occurrences");
    expect(html).toContain("4.3%");
    expect(html).toContain("target 13%");
    expect(html).toContain("below 6.5%");
  });

  it("says coverage was not compared without a support table or policy", () => {
    const html = markup({
      ...DISTRIBUTION,
      sections: DISTRIBUTION.sections.map((section) => ({
        ...section,
        values: section.values.map((item) => ({
          ...item,
          expected: false,
          flag: null,
          bound: null,
        })),
        flagged_count: 0,
      })),
      flagged_count: 0,
      expected_basis: null,
      policy_path: null,
    });

    expect(html).toContain("coverage not compared");
    expect(html).not.toContain("distribution-row flagged");
  });

  it("offers the paste-ready copy action", () => {
    expect(markup(DISTRIBUTION)).toContain("Copy distribution");
  });

  it("shows the loading state before the payload arrives", () => {
    expect(markup(null)).toContain("Loading distribution");
  });
});
