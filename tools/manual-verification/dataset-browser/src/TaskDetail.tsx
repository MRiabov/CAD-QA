import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Code } from "./Code";
import { buildDiagnostics, fullPrompt } from "./diagnostics";
import { PromptCode } from "./PromptCode";
import type {
  ClueNarrowing,
  Facets,
  GoldVerdict,
  OracleRecord,
  ReviewVerdict,
  ScenePayload,
  TaskDetail as TaskDetailType,
  TaskReview,
} from "./types";

interface TaskDetailProps {
  detail: TaskDetailType | null;
  scene: ScenePayload | null;
  sceneError: string | null;
  review: TaskReview | null;
  facets: Facets | null;
  reviewEnabled: boolean;
  reviewReason: string | null;
  onReview: (verdict: ReviewVerdict, note: string) => Promise<void>;
  onGoldVerdict: (verdict: GoldVerdict, note: string) => Promise<void>;
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="group">
      <h2 className="group-title">{title}</h2>
      {children}
    </section>
  );
}

function Panel({
  id,
  title,
  open,
  onToggle,
  action,
  children,
}: {
  id: string;
  title: string;
  open: boolean;
  onToggle: (id: string, open: boolean) => void;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <details
      className="panel"
      open={open}
      onToggle={(event) => onToggle(id, event.currentTarget.open)}
    >
      <summary className={action === undefined ? undefined : "with-action"}>
        {title}
        {action === undefined ? null : <span className="panel-action">{action}</span>}
      </summary>
      {children}
    </details>
  );
}

function OracleStatus({ oracle }: { oracle: OracleRecord }) {
  const check = oracle.verification.gold_query;
  const stdout = check.stdout === null ? "" : ` (${check.stdout})`;
  const checked = check.checked_at === null ? "" : ` · ${check.checked_at}`;
  return (
    <p className={`oracle-status ${oracle.verification.status}`}>
      {oracle.verification.status} · gold query {check.status}
      {stdout}
      {checked}
    </p>
  );
}

function VerificationContent({ oracle }: { oracle: OracleRecord }) {
  return (
    <>
      <dl>
        <div>
          <dt>status</dt>
          <dd>{oracle.verification.status}</dd>
        </div>
        <div>
          <dt>verified by</dt>
          <dd>{oracle.verification.verified_by ?? "—"}</dd>
        </div>
        <div>
          <dt>verified at</dt>
          <dd>{oracle.verification.verified_at ?? "—"}</dd>
        </div>
        <div>
          <dt>gold query</dt>
          <dd>
            {oracle.verification.gold_query.status} ·{" "}
            {oracle.verification.gold_query.checked_at ?? "not recorded"}
          </dd>
        </div>
      </dl>
      <p>{oracle.verification.rationale}</p>
    </>
  );
}

function TaskDescriptionContent({ oracle }: { oracle: OracleRecord }) {
  const task = oracle.task;
  const answer = oracle.answer;
  const tolerance =
    answer.tolerance === null
      ? "exact"
      : `${answer.tolerance.tolerance_kind} ${answer.tolerance.value_text}`;
  const state =
    task.state_scope === "intermediate" && task.state_operation
      ? `intermediate (after ${task.state_operation.filters.method ?? "the named operation"})`
      : task.state_scope;

  return (
    <>
      <dl>
        <div>
          <dt>target category</dt>
          <dd>{task.target_category}</dd>
        </div>
        <div>
          <dt>state scope</dt>
          <dd>{state}</dd>
        </div>
        <div>
          <dt>possible answers</dt>
          <dd>{task.possible_answer_count}</dd>
        </div>
        <div>
          <dt>reasoning steps</dt>
          <dd>{task.task_reasoning_step_count}</dd>
        </div>
        <div>
          <dt>answer</dt>
          <dd>
            {task.answer_format} ({task.answer_meaning}), native {task.native_answer_format}
          </dd>
        </div>
        <div>
          <dt>geometry required</dt>
          <dd>{task.geometry_required ? "yes" : "no"}</dd>
        </div>
        <div>
          <dt>uniqueness</dt>
          <dd>{task.uniqueness}</dd>
        </div>
      </dl>
      <p className="meta">
        {answer.evidence_kind} · {answer.evidence_rule} · scoring {answer.scoring_rule} · tolerance{" "}
        {tolerance} · {answer.answer_equivalent_set.length} answer-equivalent entries
      </p>
    </>
  );
}

export function ChoicesContent({
  choices,
  answer,
}: {
  choices: TaskDetailType["choices"];
  answer: string;
}) {
  const gold = answer.trim();
  return (
    <ul className="choice-list">
      {choices.map((choice) => {
        const correct = choice.label === gold;
        return (
          <li key={choice.label} className={correct ? "choice correct" : "choice"}>
            <span className="choice-label">{choice.label}</span>
            <span className="choice-candidate">{choice.candidate}</span>
            {correct ? <span className="choice-mark">correct</span> : null}
          </li>
        );
      })}
    </ul>
  );
}

function ReferenceSetsContent({ oracle }: { oracle: OracleRecord }) {
  if (oracle.reference_sets.length === 0) {
    return <p>The task binds no named reference set.</p>;
  }
  return (
    <ul className="clues">
      {oracle.reference_sets.map((set) => (
        <li key={set.label}>
          <span className="clue-statement">{set.statement}</span>
          <span className="clue-meta">
            {set.label} · {set.category} · {set.state_scope} · {set.declared_count} members after
            the declaration · set clues {set.clue_orders.join(", ")}
          </span>
        </li>
      ))}
    </ul>
  );
}

function ClueChainContent({ oracle }: { oracle: OracleRecord }) {
  if (oracle.clues.length === 0) {
    return <p>The question names the target directly; there is no clue.</p>;
  }
  return (
    <ol className="clues">
      {oracle.clues.map((clue) => (
        <li key={clue.order}>
          <span className="clue-statement">{clue.statement}</span>
          <span className="clue-meta">
            {clue.subject?.subject_kind === "reference_set"
              ? `set ${clue.subject.label ?? "?"}`
              : "target"}{" "}
            · {clue.clue_type}
            {clue.clue_reduction_form === null ? "" : ` · ${clue.clue_reduction_form}`}
            {` · narrows ${clue.narrows.before} → ${clue.narrows.after}`}
          </span>
        </li>
      ))}
    </ol>
  );
}

function ClueNarrowingContent({
  clues,
  answerMeaning,
}: {
  clues: ClueNarrowing[];
  answerMeaning: string;
}) {
  return (
    <>
      <ol className="clues">
        {clues.map((clue) => (
          <li key={clue.order}>
            <span className="clue-meta">
              clue {clue.order} · {clue.clue_type} · narrows {clue.before} → {clue.after}
              {clue.program_line === null ? "" : ` · line ${clue.program_line}`}
            </span>
          </li>
        ))}
      </ol>
      {answerMeaning === "rank" ? (
        <p className="meta">
          A rank answer orders the candidates that remain before the last clue; the last clue
          identifies the target.
        </p>
      ) : null}
    </>
  );
}

function GoldQueryContent({ oracle }: { oracle: OracleRecord }) {
  return (
    <>
      <Code code={oracle.gold_query.code} language="python" />
      <dl>
        <div>
          <dt>expected stdout</dt>
          <dd>{oracle.gold_query.expected_stdout}</dd>
        </div>
        <div>
          <dt>sha256</dt>
          <dd>{oracle.gold_query.sha256}</dd>
        </div>
      </dl>
    </>
  );
}

function CoverageContent({ oracle }: { oracle: OracleRecord }) {
  return (
    <dl>
      <div>
        <dt>target category</dt>
        <dd>{oracle.covers.target_category}</dd>
      </div>
      <div>
        <dt>clue types</dt>
        <dd>{oracle.covers.clue_types.join(", ") || "none"}</dd>
      </div>
      <div>
        <dt>reduction forms</dt>
        <dd>{oracle.covers.clue_reduction_forms.join(", ") || "none"}</dd>
      </div>
      <div>
        <dt>answer</dt>
        <dd>
          {oracle.covers.answer_format} ({oracle.covers.answer_meaning})
        </dd>
      </div>
      <div>
        <dt>reasoning steps</dt>
        <dd>{oracle.covers.task_reasoning_step_count}</dd>
      </div>
    </dl>
  );
}

function GoldReviewContent({
  oracle,
  onVerdict,
}: {
  oracle: OracleRecord;
  onVerdict: (verdict: GoldVerdict, note: string) => Promise<void>;
}) {
  const [note, setNote] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const verification = oracle.verification;
  const rejection = verification.rejection;

  const submit = async (verdict: GoldVerdict) => {
    if (verdict === "reject" && note.trim() === "") {
      setError("A rejection needs a reason.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await onVerdict(verdict, note.trim());
      setNote("");
    } catch (reason) {
      setError(String(reason));
    } finally {
      setBusy(false);
    }
  };

  const status =
    rejection !== null
      ? `Rejected by ${rejection.rejected_by} at ${rejection.rejected_at}`
      : verification.status === "verified"
        ? `Verified by ${verification.verified_by} at ${verification.verified_at}`
        : "Not reviewed yet.";

  return (
    <section className="answer-block">
      <h2>Oracle verdict</h2>
      <p className="meta">{status}</p>
      {rejection !== null ? <p className="review-note-text">{rejection.reason}</p> : null}
      <textarea
        className="review-note"
        value={note}
        onChange={(event) => setNote(event.currentTarget.value)}
        placeholder="Rejection reason (required to reject)"
        rows={3}
      />
      <div className="review-actions">
        <button type="button" disabled={busy} onClick={() => void submit("accept")}>
          accept
        </button>
        <button type="button" disabled={busy} onClick={() => void submit("reject")}>
          reject
        </button>
      </div>
      {error === null ? null : <p className="review-error">{error}</p>}
    </section>
  );
}

function CopyDiagnosticsButton({
  detail,
  scene,
  sceneError,
  review,
  facets,
  reviewEnabled,
  reviewReason,
}: {
  detail: TaskDetailType;
  scene: ScenePayload | null;
  sceneError: string | null;
  review: TaskReview | null;
  facets: Facets | null;
  reviewEnabled: boolean;
  reviewReason: string | null;
}) {
  const [status, setStatus] = useState<"idle" | "copied" | "failed">("idle");

  useEffect(() => {
    if (status === "idle") return;
    const timer = window.setTimeout(() => setStatus("idle"), 2000);
    return () => window.clearTimeout(timer);
  }, [status]);

  const copy = async () => {
    const message = buildDiagnostics({
      detail,
      scene,
      sceneError,
      review,
      facets,
      reviewEnabled,
      reviewReason,
    });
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
      className="copy-diagnostics"
      title="Copy a paste-ready diagnostics message for an agent"
      onClick={(event) => {
        // The button lives in a <summary>; never let the click toggle the panel.
        event.preventDefault();
        event.stopPropagation();
        void copy();
      }}
    >
      {status === "copied" ? "Copied" : status === "failed" ? "Copy failed" : "Copy diagnostics"}
    </button>
  );
}

function ReviewContent({
  review,
  onReview,
}: {
  review: TaskReview | null;
  onReview: (verdict: ReviewVerdict, note: string) => Promise<void>;
}) {
  const [note, setNote] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (verdict: ReviewVerdict) => {
    if (verdict === "defect" && note.trim() === "") {
      setError("A defect needs a note.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await onReview(verdict, note);
      setNote("");
    } catch (reason) {
      setError(String(reason));
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="answer-block">
      <h2>Review</h2>
      <p className="meta">
        {review === null
          ? "No verdict yet."
          : `Latest: ${review.verdict} by ${review.reviewer} at ${review.reviewed_at}`}
      </p>
      {review?.defect_note ? <p className="review-note-text">{review.defect_note}</p> : null}
      <textarea
        className="review-note"
        value={note}
        onChange={(event) => setNote(event.currentTarget.value)}
        placeholder="Defect note (required for a defect)"
        rows={3}
      />
      <div className="review-actions">
        <button type="button" disabled={busy} onClick={() => void submit("pass")}>
          pass
        </button>
        <button type="button" disabled={busy} onClick={() => void submit("pending")}>
          pending
        </button>
        <button type="button" disabled={busy} onClick={() => void submit("defect")}>
          defect
        </button>
      </div>
      {error === null ? null : <p className="review-error">{error}</p>}
    </section>
  );
}

export function TaskDetail({
  detail,
  scene,
  sceneError,
  review,
  facets,
  reviewEnabled,
  reviewReason,
  onReview,
  onGoldVerdict,
}: TaskDetailProps) {
  const [openPanels, setOpenPanels] = useState<Record<string, boolean>>({
    verification: true,
  });
  const togglePanel = (id: string, open: boolean) =>
    setOpenPanels((current) => ({ ...current, [id]: open }));
  const panel = (id: string, title: string, children: ReactNode) => (
    <Panel id={id} title={title} open={openPanels[id] ?? false} onToggle={togglePanel}>
      {children}
    </Panel>
  );

  if (detail === null) {
    return (
      <aside className="detail-pane">
        <p className="empty">Select a task.</p>
      </aside>
    );
  }

  const oracle = detail.oracle;
  const citedLines = detail.clues.flatMap((clue) =>
    clue.program_line === null ? [] : [clue.program_line],
  );
  const counts =
    scene === null
      ? (sceneError ?? "loading scene…")
      : `${scene.triangle_count} triangles · ${scene.segment_count} line segments`;

  return (
    <aside className="detail-pane">
      <Group title="Task">
        {panel("full-prompt", "Full prompt", <PromptCode prompt={fullPrompt(detail)} numbered highlightedLines={citedLines} />)}
        {oracle === null
          ? null
          : panel("question", "Question", <p className="question">{oracle.task.question}</p>)}
        {panel("program", "Program", <Code code={detail.program} language="python" numbered highlightedLines={citedLines} />)}
        {oracle === null
          ? null
          : panel("clues", "Clue chain", <ClueChainContent oracle={oracle} />)}
        {oracle !== null
          ? null
          : detail.clues.length > 0
            ? panel(
                "clues",
                "Clue narrowing",
                <ClueNarrowingContent clues={detail.clues} answerMeaning={detail.answer_meaning} />,
              )
            : null}
        {oracle === null || oracle.reference_sets.length === 0
          ? null
          : panel("reference-sets", "Reference sets", <ReferenceSetsContent oracle={oracle} />)}
      </Group>

      <Group title="Solution">
        {detail.choices.length === 0 ? null : (
          <section className="answer-block">
            <h2>Choices</h2>
            <ChoicesContent choices={detail.choices} answer={detail.answer} />
          </section>
        )}
        <section className="answer-block">
          <h2>Answer</h2>
          <p className="answer">{detail.answer}</p>
          {oracle === null ? null : <OracleStatus oracle={oracle} />}
        </section>
        {oracle !== null && reviewEnabled ? (
          <GoldReviewContent oracle={oracle} onVerdict={onGoldVerdict} />
        ) : oracle === null && reviewEnabled ? (
          <ReviewContent review={review} onReview={onReview} />
        ) : (
          <p className="meta">Review unavailable: {reviewReason ?? "read-only input"}</p>
        )}
        {oracle === null
          ? null
          : panel("verification", "Verification", <VerificationContent oracle={oracle} />)}
        {oracle === null
          ? null
          : panel("gold-query", "Gold query", <GoldQueryContent oracle={oracle} />)}
      </Group>

      <Group title="Other">
        {oracle === null
          ? null
          : panel(
              "task-description",
              "Task description",
              <TaskDescriptionContent oracle={oracle} />,
            )}
        {oracle === null
          ? null
          : panel("coverage", "Coverage", <CoverageContent oracle={oracle} />)}
        {oracle === null ? null : (
          <Panel
            id="excluded"
            title="Excluded"
            open={openPanels.excluded ?? false}
            onToggle={togglePanel}
          >
            <ul className="choices">
              {oracle.excluded.map((entry) => (
                <li key={`${entry.exclusion_kind}:${entry.reason}`}>
                  <strong>{entry.exclusion_kind}</strong> {entry.reason}
                </li>
              ))}
            </ul>
          </Panel>
        )}
        {oracle === null || oracle.notes.length === 0 ? null : (
          <Panel id="notes" title="Notes" open={openPanels.notes ?? false} onToggle={togglePanel}>
            <ul className="choices">
              {oracle.notes.map((note) => (
                <li key={note}>{note}</li>
              ))}
            </ul>
          </Panel>
        )}
        {oracle === null ? null : (
          <Panel
            id="environment"
            title="Environment"
            open={openPanels.environment ?? false}
            onToggle={togglePanel}
          >
            <p className="meta">
              CadQuery {oracle.environment.cadquery_version} · OCP {oracle.environment.ocp_version}{" "}
              · Python {oracle.environment.python_version} · oracle tool{" "}
              {oracle.environment.oracle_tool_version}
            </p>
          </Panel>
        )}
        <Panel
          id="diagnostics"
          title="Diagnostics"
          open={openPanels.diagnostics ?? false}
          onToggle={togglePanel}
          action={
            <CopyDiagnosticsButton
              detail={detail}
              scene={scene}
              sceneError={sceneError}
              review={review}
              facets={facets}
              reviewEnabled={reviewEnabled}
              reviewReason={reviewReason}
            />
          }
        >
          <dl>
            {detail.diagnostics.map((entry) => (
              <div key={entry.label}>
                <dt>{entry.label}</dt>
                <dd>{entry.value}</dd>
              </div>
            ))}
          </dl>
          <p className="meta">{counts}</p>
        </Panel>
        <Panel id="usage" title="Usage" open={openPanels.usage ?? false} onToggle={togglePanel}>
          <p>Left-drag orbits. Right-drag or Shift-drag pans. The wheel zooms.</p>
          <p className="axes">Axes: X (red), Y (green), Z (blue)</p>
        </Panel>
      </Group>
    </aside>
  );
}
