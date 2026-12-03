import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { DistributionView } from "./DistributionView";
import type { TaskDistribution } from "./types";

const DISTRIBUTION: TaskDistribution = {
  total: 5,
  distinct_programs: 1,
  sections: [
    {
      dimension: "clue_type",
      label: "Clue types",
      multi_valued: true,
      values: [
        { value: "property", count: 3 },
        { value: "none", count: 1 },
      ],
    },
    {
      dimension: "answer_meaning",
      label: "Answer meaning",
      multi_valued: false,
      values: [
        { value: "length", count: 3 },
        { value: "area", count: 2 },
      ],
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
          values: [
            { value: "edge", count: 1 },
            { value: "face", count: 1 },
          ],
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
          values: [{ value: "vertex", count: 2 }],
        },
      ],
    },
  ],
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

  it("offers the paste-ready copy action", () => {
    expect(markup(DISTRIBUTION)).toContain("Copy distribution");
  });

  it("shows the loading state before the payload arrives", () => {
    expect(markup(null)).toContain("Loading distribution");
  });
});
