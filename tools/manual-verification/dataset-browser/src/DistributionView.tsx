import { useEffect, useState } from "react";
import { buildDistributionSummary, flagLabel, flagTitle, shareText } from "./distribution";
import { SupportCoverageCard } from "./SupportView";
import type {
  DistributionDimension,
  DistributionSection,
  Facets,
  SupportTableView,
  TaskDistribution,
} from "./types";

interface DistributionViewProps {
  distribution: TaskDistribution | null;
  facets: Facets | null;
  support: SupportTableView | null;
  onOpen: (dimension: DistributionDimension, value: string, step: number | null) => void;
  onOpenSupport: () => void;
}

function CopyDistribution({
  distribution,
  facets,
}: {
  distribution: TaskDistribution;
  facets: Facets | null;
}) {
  const [status, setStatus] = useState<"idle" | "copied" | "failed">("idle");

  useEffect(() => {
    if (status === "idle") return;
    const timer = window.setTimeout(() => setStatus("idle"), 2000);
    return () => window.clearTimeout(timer);
  }, [status]);

  const copy = async () => {
    const message = buildDistributionSummary(
      distribution,
      facets?.input_kind ?? "",
      facets?.input_path ?? "",
    );
    try {
      await navigator.clipboard.writeText(message);
      setStatus("copied");
    } catch {
      setStatus("failed");
    }
  };

  return (
    <button
      type="button"
      className="copy-distribution"
      title="Copy a paste-ready distribution message for an agent"
      onClick={() => void copy()}
    >
      {status === "copied" ? "Copied" : status === "failed" ? "Copy failed" : "Copy distribution"}
    </button>
  );
}

function SectionRow({
  section,
  step,
  onOpen,
}: {
  section: DistributionSection;
  step: number | null;
  onOpen: DistributionViewProps["onOpen"];
}) {
  const widest = section.values.reduce((maximum, value) => Math.max(maximum, value.count), 1);
  return (
    <section className="distribution-section">
      <header className="distribution-section-head">
        <h3>{section.label}</h3>
        {section.multi_valued ? (
          <span className="distribution-note">
            {section.dimension === "clue_operation"
              ? "shares are of clue-operation occurrences"
              : "a task can carry more than one"}
          </span>
        ) : null}
        {section.flagged_count === 0 ? null : (
          <span className="distribution-flagged">
            {section.flagged_count} {section.flagged_count === 1 ? "gap" : "gaps"}
          </span>
        )}
      </header>
      <div className="distribution-values">
        {section.values.map((value) => (
          <button
            type="button"
            className={`distribution-row${value.flag === null ? "" : " flagged"}`}
            key={value.value}
            onClick={() => onOpen(section.dimension, value.value, step)}
            title={`Open the tasks with ${section.label.toLowerCase()} ${value.value}`}
          >
            <span className="distribution-value">
              <span className="distribution-value-name">{value.value}</span>
              {value.flag === null ? null : (
                <span
                  className={`distribution-flag ${value.flag}`}
                  title={flagTitle(value, section.dimension)}
                >
                  {flagLabel(value)}
                </span>
              )}
            </span>
            <span className="distribution-bar" aria-hidden="true">
              <span
                className="distribution-fill"
                style={{ width: `${(value.count / widest) * 100}%` }}
              />
            </span>
            <span className="distribution-count">{value.count}</span>
            <span className="distribution-share">
              {shareText(value.count, section.share_total)}
            </span>
          </button>
        ))}
      </div>
    </section>
  );
}

export function DistributionView({
  distribution,
  facets,
  support,
  onOpen,
  onOpenSupport,
}: DistributionViewProps) {
  if (distribution === null) {
    return (
      <section className="distribution">
        <p className="empty">Loading distribution…</p>
      </section>
    );
  }
  if (distribution.total === 0) {
    return (
      <section className="distribution">
        <h2>Distribution</h2>
        <p className="empty">The input has no task rows.</p>
      </section>
    );
  }

  return (
    <section className="distribution">
      <header className="distribution-head">
        <h2>Distribution</h2>
        <span className="distribution-summary">
          {distribution.total} {distribution.total === 1 ? "task" : "tasks"} ·{" "}
          {distribution.distinct_programs}{" "}
          {distribution.distinct_programs === 1 ? "distinct program" : "distinct programs"}
        </span>
        {distribution.expected_basis === null ? (
          <span className="distribution-note">
            coverage not compared: no support table or balance policy
          </span>
        ) : (
          <span
            className={`distribution-gaps${distribution.flagged_count > 0 ? " bad" : ""}`}
            title={distribution.policy_path ?? distribution.expected_basis}
          >
            {distribution.flagged_count === 0
              ? "no coverage gaps"
              : `${distribution.flagged_count} coverage ${
                  distribution.flagged_count === 1 ? "gap" : "gaps"
                }`}
          </span>
        )}
        <span className="distribution-note">
          counts cover the whole input; click a value to open those tasks
        </span>
        <CopyDistribution distribution={distribution} facets={facets} />
      </header>

      <div className="distribution-grid">
        {distribution.sections.map((section) => (
          <SectionRow
            key={section.dimension}
            section={section}
            step={null}
            onOpen={onOpen}
          />
        ))}
        <SupportCoverageCard support={support} onOpen={onOpenSupport} />
      </div>

      <h2 className="distribution-subhead">Per reasoning step</h2>
      {distribution.steps.map((group) => (
        <section className="distribution-step" key={group.step}>
          <header className="distribution-step-head">
            <h3>Step {group.step}</h3>
            <span className="distribution-step-count">
              {group.task_count} {group.task_count === 1 ? "task" : "tasks"}
            </span>
          </header>
          <div className="distribution-grid">
            {group.sections.map((section) => (
              <SectionRow
                key={section.dimension}
                section={section}
                step={group.step}
                onOpen={onOpen}
              />
            ))}
          </div>
        </section>
      ))}
    </section>
  );
}
