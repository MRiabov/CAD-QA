import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { SupportCoverageCard, SupportView } from "./SupportView";
import type { SupportTableView } from "./types";

const SUPPORT: SupportTableView = {
  available: true,
  reason: null,
  path: "/tmp/support.parquet",
  implementation_scope: "p1",
  supported_count: 2,
  unsupported_count: 2,
  open_count: 1,
  structural_count: 1,
  steps: [1, 2],
  dimensions: [
    {
      dimension: "clue_type",
      values: [
        {
          value: "property",
          cells: [
            { step: 1, supported: true, listed: true, reason_code: null },
            { step: 2, supported: true, listed: true, reason_code: null },
          ],
        },
        {
          value: "comparison",
          cells: [
            {
              step: 1,
              supported: false,
              listed: true,
              reason_code: "no_valid_construction",
            },
            {
              step: 2,
              supported: false,
              listed: true,
              reason_code: "target_not_identifiable",
            },
          ],
        },
      ],
    },
  ],
  reasons: [
    { reason_code: "no_valid_construction", gap_kind: "open", count: 1 },
    { reason_code: "target_not_identifiable", gap_kind: "structural", count: 1 },
  ],
};

describe("SupportView", () => {
  it("summarises supported cells and both unsupported buckets", () => {
    const html = renderToStaticMarkup(<SupportView support={SUPPORT} />);

    expect(html).toContain("2 / 4 cells supported");
    expect(html).toContain("50%");
    expect(html).toContain("1 open gaps");
    expect(html).toContain("1 not expected to support");
    expect(html).toContain("Open gaps");
    expect(html).toContain("no valid construction");
    expect(html).toContain("Not expected to support");
    expect(html).toContain("target not identifiable");
    expect(html).toContain("Supported cells");
    expect(html).toContain("/tmp/support.parquet");
  });

  it("names why the table is unavailable", () => {
    const html = renderToStaticMarkup(
      <SupportView
        support={{
          ...SUPPORT,
          available: false,
          reason: "gold records have no support table",
        }}
      />,
    );

    expect(html).toContain("gold records have no support table");
  });

  it("shows the loading state before the payload arrives", () => {
    expect(renderToStaticMarkup(<SupportView support={null} />)).toContain("Loading support table");
  });
});

describe("SupportCoverageCard", () => {
  it("shows the aggregate and opens the full table", () => {
    const html = renderToStaticMarkup(
      <SupportCoverageCard support={SUPPORT} onOpen={() => undefined} />,
    );

    expect(html).toContain("Support coverage");
    expect(html).toContain("2 / 4 cells supported");
    expect(html).toContain("1 open");
    expect(html).toContain("1 not expected");
    expect(html).toContain("Open support table");
  });

  it("stays out of the distribution when the input has no support table", () => {
    expect(
      renderToStaticMarkup(<SupportCoverageCard support={null} onOpen={() => undefined} />),
    ).toBe("");
  });
});
