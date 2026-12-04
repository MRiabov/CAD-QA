import type { TaskQuery } from "./api";
import { FiltersPanel } from "./FiltersPanel";
import type {
  Facets,
  ReviewQueueEntry,
  ReviewQueuePage,
  ReviewVerdict,
  TaskPage,
  TaskSummary,
} from "./types";

interface TaskListProps {
  facets: Facets | null;
  page: TaskPage | null;
  queue: ReviewQueuePage | null;
  queueMode: boolean;
  query: TaskQuery;
  activeId: string | null;
  onQueryChange: (query: TaskQuery) => void;
  onClearCell: () => void;
  onToggleQueue: () => void;
  onSelect: (taskId: string) => void;
}

function QueueMeta({ entry }: { entry: ReviewQueueEntry }) {
  const primary =
    entry.predicate !== null
      ? `${entry.predicate.clue_type} · ${entry.predicate.clue_operation}${
          entry.predicate.clue_reduction_form === null
            ? ""
            : ` · ${entry.predicate.clue_reduction_form}`
        }`
      : entry.answer_gaps.length > 0
        ? entry.answer_gaps
            .map((gap) => `${gap.dimension.replace("_", " ")}: ${gap.value}`)
            .join(" · ")
        : "no gap";
  return (
    <span className="task-card-queue">
      <span className="queue-cell">{primary}</span>
      <span className="queue-reason">{entry.reason.replaceAll("_", " ")}</span>
    </span>
  );
}

interface VerdictBadge {
  label: string;
  className: ReviewVerdict;
}

function verdictBadge(task: TaskSummary): VerdictBadge | null {
  // A release row's ledger verdict and a gold record's record state are the
  // same thing to the reviewer: the card's verdict. Read either into one badge.
  if (task.review_verdict !== null) {
    return { label: task.review_verdict, className: task.review_verdict };
  }
  if (task.verification_status === null) return null;
  if (task.rejection_reason !== null) {
    return { label: "rejected", className: "defect" };
  }
  return {
    label: task.verification_status,
    className: task.verification_status === "verified" ? "pass" : "pending",
  };
}

function TaskCard({
  task,
  active,
  onSelect,
  entry,
  gold,
}: {
  task: TaskSummary;
  active: boolean;
  onSelect: () => void;
  entry: ReviewQueueEntry | null;
  gold: boolean;
}) {
  const badge = verdictBadge(task);
  const steps = `${task.task_reasoning_step_count} ${task.task_reasoning_step_count === 1 ? "step" : "steps"}`;
  return (
    <button type="button" className={`task-card${active ? " active" : ""}`} onClick={onSelect}>
      <span className="task-card-head">
        <span className="task-card-meta">
          {gold
            ? `${task.target_category} · ${task.answer_format} · ${steps}`
            : `${task.split} · ${task.subset} · ${task.target_category} · ${task.answer_format} · ${steps}`}
        </span>
        <span className="task-card-badges">
          {task.eval_trace_trials === 0 ? null : (
            <span
              className="eval-trace-badge"
              title={`${task.eval_trace_trials} trials, ${task.eval_trace_attempts} attempts in the configured eval runs`}
            >
              {task.eval_trace_trials} {task.eval_trace_trials === 1 ? "trial" : "trials"} run
            </span>
          )}
          {badge === null ? null : (
            <span className={`verdict-badge ${badge.className}`}>{badge.label}</span>
          )}
        </span>
      </span>
      <span className="task-card-prompt">{task.preview}</span>
      <span className="task-card-answer">{task.answer}</span>
      {task.clue_types.length === 0 ? null : (
        <span className="task-card-clues">clues: {task.clue_types.join(", ")}</span>
      )}
      {entry === null ? null : <QueueMeta entry={entry} />}
    </button>
  );
}

export function TaskList({
  facets,
  page,
  queue,
  queueMode,
  query,
  activeId,
  onQueryChange,
  onClearCell,
  onToggleQueue,
  onSelect,
}: TaskListProps) {
  const update = (patch: Partial<TaskQuery>) => onQueryChange({ ...query, ...patch });

  const total = queueMode ? (queue?.total ?? 0) : (page?.total ?? 0);
  const count = queueMode ? (queue?.entries.length ?? 0) : (page?.tasks.length ?? 0);
  const first = count === 0 ? 0 : query.offset + 1;
  const last = query.offset + count;
  const gold = facets?.input_kind === "gold";
  const predicateFilter = query.cluePredicates.length > 0;
  const predicateLabel = query.cluePredicates
    .map((value) => {
      const [clueType, clueOperation, clueReductionForm] = value.split(":");
      return [clueType, clueOperation, clueReductionForm || null]
        .filter((part): part is string => part !== null && part !== "")
        .join(" · ");
    })
    .join(", ");
  const kindFilter = query.clueKinds.length > 0;
  const kindLabel = query.clueKinds.map((value) => value.replace(":", " · ")).join(", ");
  const combinationFilter =
    !predicateFilter &&
    !kindFilter &&
    query.clueTypes.length > 0 &&
    query.clueMatch === "exact";
  const combinationLabel =
    query.clueTypes.length === 1 && query.clueTypes[0] === "none"
      ? "no clue"
      : query.clueTypes.join(" + ");
  const answerMeaningFilter =
    query.answerMeanings.length === 1 && query.answerFormats.length === 0;
  const answerFormatFilter =
    query.answerFormats.length === 1 && query.answerMeanings.length === 0;
  const answerLabel = answerMeaningFilter
    ? `meaning: ${query.answerMeanings[0]}`
    : answerFormatFilter
      ? `format: ${query.answerFormats[0]}`
      : "";

  return (
    <section className="task-list">
      <div className="filters">
        <div className="filter-bar">
          <input
            className="search"
            type="search"
            placeholder="Search previews, answers, IDs"
            value={query.search}
            onChange={(event) => update({ search: event.target.value, offset: 0 })}
          />
          <FiltersPanel facets={facets} query={query} gold={gold} onChange={onQueryChange} />
        </div>
        <div className="filter-actions">
          <button
            type="button"
            className={`queue-toggle${queueMode ? " active" : ""}`}
            disabled={facets === null || !facets.review_queue_enabled}
            title={
              facets?.review_queue_reason ??
              (gold ? "Unreviewed records first" : "Order by predicate and answer gap")
            }
            onClick={onToggleQueue}
          >
            Review queue
          </button>
          <button
            type="button"
            disabled={queueMode}
            onClick={() =>
              update({
                order: "random",
                offset: 0,
                seed: `${Date.now()}`,
              })
            }
          >
            Shuffle
          </button>
        </div>
      </div>

      {predicateFilter ? (
        <div className="cell-chip">
          <span>Predicate: {predicateLabel}</span>
          <button type="button" onClick={onClearCell}>
            Clear
          </button>
        </div>
      ) : null}
      {answerMeaningFilter || answerFormatFilter ? (
        <div className="cell-chip">
          <span>Answer {answerLabel}</span>
          <button type="button" onClick={onClearCell}>
            Clear
          </button>
        </div>
      ) : null}
      {kindFilter ? (
        <div className="cell-chip">
          <span>Clue kind: {kindLabel}</span>
          <button type="button" onClick={onClearCell}>
            Clear
          </button>
        </div>
      ) : null}
      {combinationFilter ? (
        <div className="cell-chip">
          <span>Clue combination: {combinationLabel}</span>
          <button type="button" onClick={onClearCell}>
            Clear
          </button>
        </div>
      ) : null}

      <div className="task-cards">
        {queueMode
          ? queue?.entries.map((entry) => (
              <TaskCard
                key={entry.task.task_id}
                task={entry.task}
                entry={entry}
                gold={gold}
                active={entry.task.task_id === activeId}
                onSelect={() => onSelect(entry.task.task_id)}
              />
            ))
          : page?.tasks.map((task) => (
              <TaskCard
                key={task.task_id}
                task={task}
                entry={null}
                gold={gold}
                active={task.task_id === activeId}
                onSelect={() => onSelect(task.task_id)}
              />
            ))}
        {queueMode && queue !== null && queue.entries.length === 0 ? (
          <p className="empty">The review queue is empty for these filters.</p>
        ) : null}
        {!queueMode && page !== null && page.tasks.length === 0 ? (
          <p className="empty">No tasks match these filters.</p>
        ) : null}
      </div>

      <div className="pager">
        <button
          type="button"
          disabled={query.offset <= 0}
          onClick={() => update({ offset: Math.max(0, query.offset - query.limit) })}
        >
          Prev
        </button>
        <span>
          {first}–{last} of {total}
        </span>
        <button
          type="button"
          disabled={query.offset + query.limit >= total}
          onClick={() => update({ offset: query.offset + query.limit })}
        >
          Next
        </button>
      </div>
    </section>
  );
}
