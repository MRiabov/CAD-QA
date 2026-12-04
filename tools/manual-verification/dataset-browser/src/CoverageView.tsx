import type {
  AnswerDimension,
  ClueCombinationProgress,
  ReviewCoverage,
  ReviewPredicate,
  ReviewPredicateProgress,
  ReviewValueProgress,
  SupportTableView,
} from "./types";

interface CoverageViewProps {
  coverage: ReviewCoverage | null;
  support: SupportTableView | null;
  onOpenPredicate: (predicate: ReviewPredicate) => void;
  onOpenAnswer: (dimension: AnswerDimension, value: string) => void;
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

function predicateLabel(predicate: ReviewPredicate): string {
  if (predicate.clue_type === "none") return "no clue";
  const base = `${predicate.clue_type} · ${predicate.clue_operation}`;
  return predicate.clue_reduction_form === null
    ? base
    : `${base} · ${predicate.clue_reduction_form}`;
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

function PredicateRow({
  progress,
  onOpen,
}: {
  progress: ReviewPredicateProgress;
  onOpen: () => void;
}) {
  return (
    <CoverageRow
      label={predicateLabel(progress.predicate)}
      progress={progress}
      title="Open the tasks that carry this review predicate"
      onOpen={onOpen}
    />
  );
}

function ValueRow({
  progress,
  dimension,
  onOpen,
}: {
  progress: ReviewValueProgress;
  dimension: AnswerDimension;
  onOpen: () => void;
}) {
  return (
    <CoverageRow
      label={progress.value}
      progress={progress}
      title={`Open the tasks with this ${dimension.replace("_", " ")}`}
      onOpen={onOpen}
    />
  );
}

function CombinationRow({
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
      title="Open the tasks with exactly this clue combination"
      onOpen={onOpen}
    />
  );
}

export function CoverageView({
  coverage,
  support,
  onOpenPredicate,
  onOpenAnswer,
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

  return (
    <section className="coverage">
      <header className="coverage-head">
        <h2>Review coverage</h2>
        <span className="coverage-summary">
          {coverage.predicate_covered} / {coverage.predicate_total} predicates ·{" "}
          {coverage.answer_meaning_covered} / {coverage.answer_meaning_total} meanings ·{" "}
          {coverage.answer_format_covered} / {coverage.answer_format_total} formats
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
            A defect is a fix, not a review. It blocks even when another task covers
            the same predicate or answer value.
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
                {defect.predicates.length === 0
                  ? "no predicate"
                  : defect.predicates.map(predicateLabel).join("; ")}
              </span>
            </button>
          ))}
        </section>
      )}

      <section className="coverage-clue">
        <h3>
          Predicates
          <span className="coverage-step-count">
            export gate · {coverage.predicate_covered} /{" "}
            {coverage.predicate_total} covered
          </span>
        </h3>
        <p className="coverage-note">
          A review predicate is one clue's type, operation, and reduction form. One
          current pass covers every predicate the task carries; the task reasoning
          step count is not a review dimension.
        </p>
        {coverage.predicates.length === 0 ? (
          <p className="empty">No review predicate is present in this release.</p>
        ) : (
          coverage.predicates.map((item) => (
            <PredicateRow
              key={`${item.predicate.clue_type}|${item.predicate.clue_operation}|${item.predicate.clue_reduction_form ?? ""}`}
              progress={item}
              onOpen={() => onOpenPredicate(item.predicate)}
            />
          ))
        )}
      </section>

      <section className="coverage-clue">
        <h3>
          Answer types
          <span className="coverage-step-count">
            export gate · {coverage.answer_meaning_covered} /{" "}
            {coverage.answer_meaning_total} meanings ·{" "}
            {coverage.answer_format_covered} / {coverage.answer_format_total}{" "}
            formats
          </span>
        </h3>
        <p className="coverage-note">
          Every distinct answer meaning and answer format needs one current pass.
          The two lists are independent, not a cross product.
        </p>

        <h4>Answer meanings</h4>
        {coverage.answer_meanings.map((item) => (
          <ValueRow
            key={`meaning|${item.value}`}
            progress={item}
            dimension="answer_meaning"
            onOpen={() => onOpenAnswer("answer_meaning", item.value)}
          />
        ))}

        <h4>Answer formats</h4>
        {coverage.answer_formats.map((item) => (
          <ValueRow
            key={`format|${item.value}`}
            progress={item}
            dimension="answer_format"
            onOpen={() => onOpenAnswer("answer_format", item.value)}
          />
        ))}
      </section>

      <section className="coverage-clue">
        <h3>
          Clue combinations
          <span className="coverage-step-count">
            advisory · {coverage.clue_combination_covered} /{" "}
            {coverage.clue_combination_total} covered
          </span>
        </h3>
        <p className="coverage-note">
          The exact set of clue types one task carries. This is a composition view
          for finding faulty chains; the predicate and answer rows above are the
          gate.
        </p>
        {coverage.clue_combinations.length === 0 ? (
          <p className="empty">No clue combination is present in this release.</p>
        ) : (
          coverage.clue_combinations.map((item) => (
            <CombinationRow
              key={item.clue_types.join("|")}
              progress={item}
              onOpen={() => onOpenClueCombination(item.clue_types)}
            />
          ))
        )}
      </section>
    </section>
  );
}
