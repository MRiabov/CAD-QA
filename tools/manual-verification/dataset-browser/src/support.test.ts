import { describe, expect, it } from "vite-plus/test";
import {
  gapGroups,
  reasonKinds,
  reasonLabel,
  stepRanges,
  supportTotal,
  supportedValues,
  unavailableSupport,
  unsupportedValues,
} from "./support";
import type { SupportDimension, SupportTableView } from "./types";

const DIMENSION: SupportDimension = {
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
        { step: 1, supported: false, listed: true, reason_code: "no_valid_construction" },
        { step: 2, supported: false, listed: true, reason_code: "no_valid_construction" },
        { step: 3, supported: false, listed: true, reason_code: "target_not_identifiable" },
        { step: 4, supported: false, listed: false, reason_code: null },
      ],
    },
  ],
};

const VIEW: SupportTableView = {
  available: true,
  reason: null,
  path: "/tmp/support.parquet",
  implementation_scope: "p1",
  supported_count: 2,
  unsupported_count: 4,
  open_count: 3,
  structural_count: 1,
  steps: [1, 2, 3, 4],
  dimensions: [DIMENSION],
  reasons: [
    { reason_code: "no_valid_construction", gap_kind: "open", count: 2 },
    { reason_code: null, gap_kind: "open", count: 1 },
    { reason_code: "target_not_identifiable", gap_kind: "structural", count: 1 },
  ],
};

describe("stepRanges", () => {
  it("coalesces consecutive steps and keeps the gaps", () => {
    expect(stepRanges([1, 2, 3, 5, 7, 8])).toBe("1–3, 5, 7–8");
    expect(stepRanges([2, 2, 1])).toBe("1–2");
    expect(stepRanges([])).toBe("");
  });
});

describe("reasonLabel", () => {
  it("names an unlisted cell and spells a reason code", () => {
    expect(reasonLabel(null)).toBe("not listed");
    expect(reasonLabel("no_valid_construction")).toBe("no valid construction");
  });
});

describe("support totals", () => {
  it("adds the supported and unsupported cells", () => {
    expect(supportTotal(VIEW)).toBe(6);
  });

  it("turns a failed fetch into an unavailable view", () => {
    const view = unavailableSupport("404 not found");

    expect(view.available).toBe(false);
    expect(view.reason).toBe("404 not found");
    expect(supportTotal(view)).toBe(0);
  });
});

describe("support values", () => {
  it("lists the supported steps per value", () => {
    expect(supportedValues(DIMENSION)).toEqual([{ value: "property", steps: [1, 2] }]);
  });

  it("groups unsupported steps by reason inside one bucket", () => {
    const kinds = reasonKinds(VIEW);

    expect(unsupportedValues(DIMENSION, "open", kinds)).toEqual([
      {
        value: "comparison",
        reason_code: "no_valid_construction",
        steps: [1, 2],
      },
      { value: "comparison", reason_code: null, steps: [4] },
    ]);
    expect(unsupportedValues(DIMENSION, "structural", kinds)).toEqual([
      {
        value: "comparison",
        reason_code: "target_not_identifiable",
        steps: [3],
      },
    ]);
  });
});

describe("gap ordering", () => {
  it("puts the larger gap before an alphabetically earlier value", () => {
    const dimension: SupportDimension = {
      dimension: "answer_meaning",
      values: [
        {
          value: "aaa",
          cells: [
            {
              step: 1,
              supported: false,
              listed: true,
              reason_code: "no_valid_construction",
            },
          ],
        },
        {
          value: "zzz",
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
              reason_code: "no_valid_construction",
            },
            {
              step: 3,
              supported: false,
              listed: true,
              reason_code: "no_valid_construction",
            },
          ],
        },
      ],
    };

    expect(unsupportedValues(dimension, "open", reasonKinds(VIEW)).map((row) => row.value)).toEqual(
      ["zzz", "aaa"],
    );
  });

  it("puts the dimension with the most unsupported cells first", () => {
    const small: SupportDimension = {
      dimension: "answer_format",
      values: [
        {
          value: "number",
          cells: [
            {
              step: 1,
              supported: false,
              listed: true,
              reason_code: "no_valid_construction",
            },
          ],
        },
      ],
    };
    const view = { ...VIEW, dimensions: [small, DIMENSION] };

    expect(gapGroups(view, "open").map((group) => group.dimension.dimension)).toEqual([
      "clue_type",
      "answer_format",
    ]);
  });
});
