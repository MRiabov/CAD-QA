import type {
  ClueCombinationProgress,
  ClueKind,
  ClueKindProgress,
  ReviewCell,
  ReviewCellProgress,
  ReviewCoverage,
  SupportTableView,
} from "./types";

interface CoverageViewProps {
  coverage: ReviewCoverage | null;
  support: SupportTableView | null;
  onOpenCell: (cell: ReviewCell) => void;
  onOpenClueKind: (kind: ClueKind) => void;
  onOpenClueCombination: (clueTypes: string[]) => void;
  onOpenTask: (taskId: string) => void;
  onOpenSupport: () => void;
}

interface ProgressCounts {
  task_count: number;
  pass_count: number;
  pending_count: number;
  defect_count: number;
  covered: boolean;
}

function cellLabel(cell: ReviewCell): string {
  return `${cell.clue_type} · ${cell.answer_meaning} · ${cell.answer_format}`;
}

function clueKindLabel(kind: ClueKind): string {
  if (kind.clue_type === "none" && kind.clue_operation === "none") return "no clue";
  return `${kind.clue_type} · ${kind.clue_operation}`;
}

function clueCombinationLabel(clueTypes: string[]): string {
  if (clueTypes.length === 1 && clueTypes[0] === "none") return "no clue";
  return clueTypes.join(" + ");
}

function countsLabel(progress: ProgressCounts): string {
  return [
    `${progress.task_count} ${progress.task_count === 1 ? "task" : "tasks"}`,
    `${progress.pass_count} pass`,
    ...(progress.pending_count > 0 ? [`${progress.pending_count} pending`] : []),
    ...(progress.defect_count > 0 ? [`${progress.defect_count} defect`] : []),
  ].join(" · ");
}

function CoverageRow({
  label,
  progress,
  title,
  onOpen,
}: {
  label: string;
  progress: ProgressCounts;
  title: string;
  onOpen: () => void;
}) {
  return (
    <button
      type="button"
      className={`coverage-cell ${progress.covered ? "covered" : "uncovered"}`}
      onClick={onOpen}
      title={title}
    >
      <span className="coverage-box" aria-hidden="true">
        {progress.covered ? "✓" : "○"}
      </span>
      <span className="coverage-tuple">{label}</span>
      <span className="coverage-counts">{countsLabel(progress)}</span>
      <span className="coverage-state">
        {progress.covered ? "covered" : "uncovered"}
      </span>
    </button>
  );
}

function CellRow({ progress, onOpen }: { progress: ReviewCellProgress; onOpen: () => void }) {
  return (
    <CoverageRow
      label={cellLabel(progress.cell)}
      progress={progress}
      title="Open the review queue filtered to this cell"
      onOpen={onOpen}
    />
  );
}

function ClueKindRow({
  progress,
  onOpen,
}: {
  progress: ClueKindProgress;
  onOpen: () => void;
}) {
  return (
    <CoverageRow
      label={clueKindLabel(progress.clue_kind)}
      progress={progress}
      title="Open the review queue filtered to this clue kind"
      onOpen={onOpen}
    />
  );
}

function ClueCombinationRow({
  progress,
  onOpen,
}: {
  progress: ClueCombinationProgress;
  onOpen: () => void;
}) {
  return (
    <CoverageRow
      label={clueCombinationLabel(progress.clue_types)}
      progress={progress}
      title="Open the review queue filtered to exactly this clue combination"
      onOpen={onOpen}
    />
  );
}

export function CoverageView({
  coverage,
  support,
  onOpenCell,
  onOpenClueKind,
  onOpenClueCombination,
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

      <section className="coverage-clue">
        <h3>
          Clue review
          <span className="coverage-step-count">
            advisory · {coverage.clue_kind_covered} / {coverage.clue_kind_total} kinds ·{" "}
            {coverage.clue_combination_covered} / {coverage.clue_combination_total}{" "}
            combinations
          </span>
        </h3>
        <p className="coverage-note">
          Clue coverage reads the same verdicts as the cells. It is advisory: the
          export gate stays the required answer cells, the tier targets, and the
          defect tasks.
        </p>

        <h4>Clue kinds</h4>
        {coverage.clue_kinds.length === 0 ? (
          <p className="empty">No clue kind is present in this release.</p>
        ) : (
          coverage.clue_kinds.map((item) => (
            <ClueKindRow
              key={`${item.clue_kind.clue_type}|${item.clue_kind.clue_operation}`}
              progress={item}
              onOpen={() => onOpenClueKind(item.clue_kind)}
            />
          ))
        )}

        <h4>Clue combinations</h4>
        {coverage.clue_combinations.length === 0 ? (
          <p className="empty">No clue combination is present in this release.</p>
        ) : (
          coverage.clue_combinations.map((item) => (
            <ClueCombinationRow
              key={item.clue_types.join("|")}
              progress={item}
              onOpen={() => onOpenClueCombination(item.clue_types)}
            />
          ))
        )}
      </section>

      <section className="coverage-cells">
        <h3>
          Answer cells
          <span className="coverage-step-count">
            export gate · {coverage.cell_covered} / {coverage.cell_total} covered
          </span>
        </h3>
        <p className="coverage-note">
          The export gate uses these answer cells, the 6–10 tier targets, and the
          defect tasks. Steps group the cells for display.
        </p>

        {steps.map((step) => {
          const cells = coverage.cells.filter(
            (item) => item.cell.task_reasoning_step_count === step,
          );
          const covered = cells.filter((item) => item.covered).length;
          return (
            <section className="coverage-step" key={step}>
              <h4>
                Step {step}
                <span className="coverage-step-count">
                  {covered} / {cells.length} cells
                </span>
              </h4>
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
            <h4>Tier targets</h4>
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
    </section>
  );
}
