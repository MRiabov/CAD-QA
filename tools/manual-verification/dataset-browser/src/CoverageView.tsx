import type { ReviewCell, ReviewCellProgress, ReviewCoverage, SupportTableView } from "./types";

interface CoverageViewProps {
  coverage: ReviewCoverage | null;
  support: SupportTableView | null;
  onOpenCell: (cell: ReviewCell) => void;
  onOpenTask: (taskId: string) => void;
  onOpenSupport: () => void;
}

function cellLabel(cell: ReviewCell): string {
  return `${cell.clue_type} · ${cell.answer_meaning} · ${cell.answer_format}`;
}

function CellRow({ progress, onOpen }: { progress: ReviewCellProgress; onOpen: () => void }) {
  const counts = [
    `${progress.task_count} ${progress.task_count === 1 ? "task" : "tasks"}`,
    `${progress.pass_count} pass`,
    ...(progress.pending_count > 0 ? [`${progress.pending_count} pending`] : []),
    ...(progress.defect_count > 0 ? [`${progress.defect_count} defect`] : []),
  ];
  return (
    <button
      type="button"
      className={`coverage-cell ${progress.covered ? "covered" : "uncovered"}`}
      onClick={onOpen}
      title="Open the review queue filtered to this cell"
    >
      <span className="coverage-box" aria-hidden="true">
        {progress.covered ? "✓" : "○"}
      </span>
      <span className="coverage-tuple">{cellLabel(progress.cell)}</span>
      <span className="coverage-counts">{counts.join(" · ")}</span>
      <span className="coverage-state">{progress.covered ? "covered" : "uncovered"}</span>
    </button>
  );
}

export function CoverageView({
  coverage,
  support,
  onOpenCell,
  onOpenTask,
  onOpenSupport,
}: CoverageViewProps) {
  if (coverage === null) {
    return (
      <section className="coverage">
        <p className="empty">Loading review coverage…</p>
      </section>
    );
  }
  if (!coverage.available) {
    return (
      <section className="coverage">
        <h2>Review coverage</h2>
        <p className="empty">
          {coverage.reason ?? "Review coverage is unavailable for this input."}
        </p>
      </section>
    );
  }

  const steps = [
    ...new Set(coverage.cells.map((item) => item.cell.task_reasoning_step_count)),
  ].sort((left, right) => left - right);

  return (
    <section className="coverage">
      <header className="coverage-head">
        <h2>Review coverage</h2>
        <span className="coverage-summary">
          {coverage.cell_covered} / {coverage.cell_total} cells covered
        </span>
        <span className={`coverage-gate ${coverage.blocked ? "blocked" : "clear"}`}>
          {coverage.blocked ? "gate blocked" : "gate satisfied"}
        </span>
        {support?.available ? (
          <button
            type="button"
            className="coverage-support"
            onClick={onOpenSupport}
            title="Open the support table"
          >
            {support.unsupported_count > 0
              ? `Support table: ${support.unsupported_count} unsupported cells`
              : "Support table: all cells supported"}
          </button>
        ) : null}
      </header>

      {coverage.defects.length === 0 ? null : (
        <section className="coverage-defects">
          <h3>
            {coverage.defects.length} defect
            {coverage.defects.length === 1 ? "" : "s"} blocking the export
          </h3>
          <p className="coverage-note">
            A defect is a fix, not a review. It blocks even when another task covers the same cell.
          </p>
          {coverage.defects.map((defect) => (
            <button
              type="button"
              className="defect-row"
              key={defect.task.task_id}
              onClick={() => onOpenTask(defect.task.task_id)}
              title="Open the task; its detail panel carries Copy diagnostics"
            >
              <span className="defect-task">{defect.task.task_id}</span>
              <span className="defect-note">{defect.note ?? "(no note recorded)"}</span>
              <span className="defect-cells">
                {defect.cells.length === 0
                  ? "no required cell"
                  : defect.cells.map(cellLabel).join("; ")}
              </span>
            </button>
          ))}
        </section>
      )}

      {steps.map((step) => {
        const cells = coverage.cells.filter((item) => item.cell.task_reasoning_step_count === step);
        const covered = cells.filter((item) => item.covered).length;
        return (
          <section className="coverage-step" key={step}>
            <h3>
              Step {step}
              <span className="coverage-step-count">
                {covered} / {cells.length} cells
              </span>
            </h3>
            {cells.map((item) => (
              <CellRow
                key={`${item.cell.clue_type}|${item.cell.answer_meaning}|${item.cell.answer_format}|${item.cell.task_reasoning_step_count}`}
                progress={item}
                onOpen={() => onOpenCell(item.cell)}
              />
            ))}
          </section>
        );
      })}

      {coverage.tiers.length === 0 ? null : (
        <section className="coverage-tiers">
          <h3>Tier targets</h3>
          {coverage.tiers.map((tier) => (
            <div className="tier-row" key={tier.step}>
              <span>Step {tier.step}</span>
              <progress value={tier.pass_count} max={Math.max(1, tier.target)} />
              <span>
                {tier.pass_count} / {tier.target} passes
              </span>
            </div>
          ))}
        </section>
      )}
    </section>
  );
}
