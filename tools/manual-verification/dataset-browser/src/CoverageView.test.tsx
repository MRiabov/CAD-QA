import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { CoverageView } from "./CoverageView";
import type { ReviewCoverage, SupportTableView } from "./types";

const COVERAGE: ReviewCoverage = {
  available: true,
  reason: null,
  predicate_total: 1,
  predicate_covered: 0,
  predicates: [
    {
      predicate: {
        clue_type: "property",
        clue_operation: "centroid",
        clue_reduction_form: "filtered",
      },
      task_count: 3,
      pass_count: 0,
      pending_count: 0,
      defect_count: 0,
      covered: false,
    },
  ],
  answer_meaning_total: 1,
  answer_meaning_covered: 0,
  answer_meanings: [
    {
      value: "length",
      task_count: 3,
      pass_count: 0,
      pending_count: 0,
      defect_count: 0,
      covered: false,
    },
  ],
  answer_format_total: 1,
  answer_format_covered: 0,
  answer_formats: [
    {
      value: "number",
      task_count: 3,
      pass_count: 0,
      pending_count: 0,
      defect_count: 0,
      covered: false,
    },
  ],
  defects: [],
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
      onOpenPredicate={() => undefined}
      onOpenAnswer={() => undefined}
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

describe("CoverageView review gate", () => {
  it("shows predicate and answer-type coverage", () => {
    const html = markup(SUPPORT);

    expect(html).toContain("Predicates");
    expect(html).toContain("0 / 1 predicates");
    expect(html).toContain("property · centroid · filtered");
    expect(html).toContain("Answer types");
    expect(html).toContain("length");
    expect(html).toContain("number");
  });

  it("keeps clue combinations as an advisory composition view", () => {
    const html = markup(SUPPORT);

    expect(html).toContain("Clue combinations");
    expect(html).toContain("advisory");
    expect(html).toContain("property + relation");
  });

  it("marks a coverage row as uncovered and shows its task count", () => {
    const html = markup(SUPPORT);

    expect(html).toContain("3 tasks · 0 pass");
    expect(html).toContain("uncovered");
  });
});
