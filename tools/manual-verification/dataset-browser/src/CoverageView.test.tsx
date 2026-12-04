import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { CoverageView } from "./CoverageView";
import type { ReviewCoverage, SupportTableView } from "./types";

const COVERAGE: ReviewCoverage = {
  available: true,
  reason: null,
  cell_total: 1,
  cell_covered: 0,
  cells: [
    {
      cell: {
        clue_type: "property",
        answer_meaning: "length",
        answer_format: "number",
        task_reasoning_step_count: 2,
      },
      task_count: 3,
      pass_count: 0,
      pending_count: 0,
      defect_count: 0,
      covered: false,
    },
  ],
  tiers: [],
  defects: [],
  clue_kind_total: 1,
  clue_kind_covered: 0,
  clue_kinds: [
    {
      clue_kind: { clue_type: "property", clue_operation: "centroid" },
      task_count: 3,
      pass_count: 0,
      pending_count: 0,
      defect_count: 0,
      covered: false,
    },
  ],
  clue_combination_total: 1,
  clue_combination_covered: 0,
  clue_combinations: [
    {
      clue_types: ["property", "relation"],
      task_count: 3,
      pass_count: 0,
      pending_count: 0,
      defect_count: 0,
      covered: false,
    },
  ],
  blocked: true,
};

const SUPPORT: SupportTableView = {
  available: true,
  reason: null,
  path: "/tmp/support.parquet",
  implementation_scope: "p1",
  supported_count: 4,
  unsupported_count: 2,
  open_count: 2,
  structural_count: 0,
  steps: [2],
  dimensions: [],
  reasons: [{ reason_code: "no_valid_construction", gap_kind: "open", count: 2 }],
};

function markup(support: SupportTableView | null): string {
  return renderToStaticMarkup(
    <CoverageView
      coverage={COVERAGE}
      support={support}
      onOpenCell={() => undefined}
      onOpenClueKind={() => undefined}
      onOpenClueCombination={() => undefined}
      onOpenTask={() => undefined}
      onOpenSupport={() => undefined}
    />,
  );
}

describe("CoverageView support hand-off", () => {
  it("offers the unsupported-cell count as a button", () => {
    const html = markup(SUPPORT);

    expect(html).toContain("Support table: 2 unsupported cells");
    expect(html).toContain("<button");
  });

  it("says so when every cell is supported", () => {
    expect(markup({ ...SUPPORT, unsupported_count: 0 })).toContain(
      "Support table: all cells supported",
    );
  });

  it("omits the hand-off when the input has no support table", () => {
    expect(markup(null)).not.toContain("Support table:");
  });
});

describe("CoverageView clue review", () => {
  it("shows the clue-kind and clue-combination summaries", () => {
    const html = markup(SUPPORT);

    expect(html).toContain("Clue review");
    expect(html).toContain("advisory");
    expect(html).toContain("0 / 1 kinds");
    expect(html).toContain("0 / 1 combinations");
    expect(html).toContain("property · centroid");
    expect(html).toContain("property + relation");
  });

  it("separates the clue review from the gated answer cells", () => {
    const html = markup(SUPPORT);

    expect(html).toContain("Answer cells");
    expect(html).toContain("export gate");
    expect(html).toContain("Step 2");
  });

  it("marks a clue row as uncovered and shows its task count", () => {
    const html = markup(SUPPORT);

    expect(html).toContain("3 tasks · 0 pass");
    expect(html).toContain("uncovered");
  });
});
