import type { SupportDimension, SupportGapKind, SupportTableView } from "./types";

export interface SupportValueSteps {
  value: string;
  steps: number[];
}

export interface SupportReasonSteps {
  value: string;
  reason_code: string | null;
  steps: number[];
}

export interface SupportDimensionGaps {
  dimension: SupportDimension;
  rows: SupportReasonSteps[];
}

export function stepRanges(steps: number[]): string {
  const ordered = [...new Set(steps)].sort((left, right) => left - right);
  if (ordered.length === 0) return "";
  const parts: string[] = [];
  let start = ordered[0];
  let previous = ordered[0];
  for (const step of ordered.slice(1)) {
    if (step === previous + 1) {
      previous = step;
      continue;
    }
    parts.push(start === previous ? `${start}` : `${start}–${previous}`);
    start = step;
    previous = step;
  }
  parts.push(start === previous ? `${start}` : `${start}–${previous}`);
  return parts.join(", ");
}

export function reasonLabel(reasonCode: string | null): string {
  if (reasonCode === null) return "not listed";
  return reasonCode.replaceAll("_", " ");
}

export function dimensionLabel(dimension: string): string {
  return dimension.replaceAll("_", " ");
}

export function supportTotal(view: SupportTableView): number {
  return view.supported_count + view.unsupported_count;
}

export function unavailableSupport(reason: string): SupportTableView {
  return {
    available: false,
    reason,
    path: null,
    implementation_scope: null,
    supported_count: 0,
    unsupported_count: 0,
    open_count: 0,
    structural_count: 0,
    steps: [],
    dimensions: [],
    reasons: [],
  };
}

export function reasonKinds(view: SupportTableView): Map<string | null, SupportGapKind> {
  return new Map(view.reasons.map((item) => [item.reason_code, item.gap_kind]));
}

export function supportedValues(dimension: SupportDimension): SupportValueSteps[] {
  return dimension.values
    .map((value) => ({
      value: value.value,
      steps: value.cells.filter((cell) => cell.supported).map((cell) => cell.step),
    }))
    .filter((value) => value.steps.length > 0);
}

export function unsupportedValues(
  dimension: SupportDimension,
  bucket: SupportGapKind,
  kinds: Map<string | null, SupportGapKind>,
): SupportReasonSteps[] {
  const rows: SupportReasonSteps[] = [];
  for (const value of dimension.values) {
    const byReason = new Map<string | null, number[]>();
    for (const cell of value.cells) {
      if (cell.supported) continue;
      if ((kinds.get(cell.reason_code) ?? "open") !== bucket) continue;
      const steps = byReason.get(cell.reason_code) ?? [];
      steps.push(cell.step);
      byReason.set(cell.reason_code, steps);
    }
    for (const [reasonCode, steps] of byReason) {
      rows.push({ value: value.value, reason_code: reasonCode, steps });
    }
  }
  rows.sort(
    (left, right) =>
      right.steps.length - left.steps.length ||
      left.value.localeCompare(right.value) ||
      (left.reason_code ?? "").localeCompare(right.reason_code ?? ""),
  );
  return rows;
}

export function gapGroups(
  support: SupportTableView,
  bucket: SupportGapKind,
): SupportDimensionGaps[] {
  const kinds = reasonKinds(support);
  return support.dimensions
    .map((dimension, index) => ({
      dimension,
      rows: unsupportedValues(dimension, bucket, kinds),
      index,
    }))
    .filter((item) => item.rows.length > 0)
    .sort(
      (left, right) =>
        right.rows.reduce((total, row) => total + row.steps.length, 0) -
          left.rows.reduce((total, row) => total + row.steps.length, 0) || left.index - right.index,
    )
    .map(({ dimension, rows }) => ({ dimension, rows }));
}
