import type { TaskQuery } from "./api";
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

function Select({
  label,
  value,
  values,
  onChange,
}: {
  label: string;
  value: string;
  values: string[];
  onChange: (value: string) => void;
}) {
  return (
    <label className="filter">
      <span>{label}</span>
      <select value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">All</option>
        {values.map((item) => (
          <option key={item} value={item}>
            {item}
          </option>
        ))}
      </select>
    </label>
  );
}

function QueueMeta({ entry }: { entry: ReviewQueueEntry }) {
  const cell = entry.cell;
  return (
    <span className="task-card-queue">
      <span className="queue-cell">
        {cell.clue_type} · {cell.answer_meaning} · {cell.answer_format} · step {entry.tier}
      </span>
      <span className="queue-reason">
        {entry.coverage_gap ? "coverage gap" : entry.reason.replaceAll("_", " ")}
      </span>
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
  return (
    <button type="button" className={`task-card${active ? " active" : ""}`} onClick={onSelect}>
      <span className="task-card-head">
        <span className="task-card-meta">
          {gold
            ? `${task.target_category} · ${task.task_reasoning_step_count} ${task.task_reasoning_step_count === 1 ? "step" : "steps"}`
            : `${task.split} · ${task.subset} · ${task.target_category} · ${task.task_reasoning_step_count} ${task.task_reasoning_step_count === 1 ? "step" : "steps"}`}
        </span>
        {badge === null ? null : (
          <span className={`verdict-badge ${badge.className}`}>{badge.label}</span>
        )}
      </span>
      <span className="task-card-prompt">{task.preview}</span>
      <span className="task-card-answer">{task.answer}</span>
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
  const cellParts = [
    query.step ? `step ${query.step}` : "",
    query.clueType,
    query.answerMeaning,
    query.answerFormat,
  ].filter(Boolean);
  const cellFilter = Boolean(query.clueType || query.answerFormat || query.step);

  return (
    <section className="task-list">
      <div className="filters">
        <input
          className="search"
          type="search"
          placeholder="Search previews, answers, IDs"
          value={query.search}
          onChange={(event) => update({ search: event.target.value, offset: 0 })}
        />
        {(facets?.splits.length ?? 0) < 2 ? null : (
          <Select
            label="Split"
            value={query.split}
            values={facets?.splits ?? []}
            onChange={(split) => update({ split, offset: 0 })}
          />
        )}
        {(facets?.subsets.length ?? 0) < 2 ? null : (
          <Select
            label="Subset"
            value={query.subset}
            values={facets?.subsets ?? []}
            onChange={(subset) => update({ subset, offset: 0 })}
          />
        )}
        <Select
          label="Target"
          value={query.targetCategory}
          values={facets?.target_categories ?? []}
          onChange={(targetCategory) => update({ targetCategory, offset: 0 })}
        />
        <Select
          label="Answer"
          value={query.answerMeaning}
          values={facets?.answer_meanings ?? []}
          onChange={(answerMeaning) => update({ answerMeaning, offset: 0 })}
        />
        <div className="filter-actions">
          <button
            type="button"
            className={`queue-toggle${queueMode ? " active" : ""}`}
            disabled={facets === null || !facets.review_queue_enabled}
            title={
              facets?.review_queue_reason ??
              (gold ? "Unreviewed records first" : "Order by coverage gap")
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

      {cellFilter ? (
        <div className="cell-chip">
          <span>Cell: {cellParts.join(" · ")}</span>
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
