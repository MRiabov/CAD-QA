import type {
  AbsenceLedgerRow,
  Facets,
  GoldVerdictRequest,
  LedgerPage,
  ReleaseSelectionRow,
  ResidualLedgerRow,
  ReviewCoverage,
  ReviewQueuePage,
  ReviewRequest,
  ScenePayload,
  SupportTableView,
  TaskDetail,
  TaskDistribution,
  TargetLedgerRow,
  TaskPage,
  TaskReview,
  TaskTraceDetail,
  TaskTracePage,
} from "./types";

export type ClueMatch = "any" | "all" | "exact";
export type Presence = "" | "yes" | "no";

export interface TaskQuery {
  offset: number;
  limit: number;
  search: string;
  splits: string[];
  subsets: string[];
  targetCategories: string[];
  answerMeanings: string[];
  answerFormats: string[];
  clueTypes: string[];
  clueOperations: string[];
  clueKinds: string[];
  cluePredicates: string[];
  clueMatch: ClueMatch;
  clueCountMin: string;
  clueCountMax: string;
  steps: string[];
  reviewStates: string[];
  programFamilies: string[];
  geometryRequired: Presence;
  evalTraces: Presence;
  runs: string[];
  harnesses: string[];
  possibleAnswerMin: string;
  possibleAnswerMax: string;
  stateScopes: string[];
  order: "file" | "random";
  seed: string;
}

function appendValues(params: URLSearchParams, name: string, values: string[]): void {
  for (const value of values) params.append(name, value);
}

function taskParams(query: TaskQuery): URLSearchParams {
  const params = new URLSearchParams();
  params.set("offset", String(query.offset));
  params.set("limit", String(query.limit));
  if (query.search) params.set("search", query.search);
  appendValues(params, "split", query.splits);
  appendValues(params, "subset", query.subsets);
  appendValues(params, "target_category", query.targetCategories);
  appendValues(params, "answer_meaning", query.answerMeanings);
  appendValues(params, "answer_format", query.answerFormats);
  appendValues(params, "clue_type", query.clueTypes);
  appendValues(params, "clue_operation", query.clueOperations);
  appendValues(params, "clue_kind", query.clueKinds);
  appendValues(params, "clue_predicate", query.cluePredicates);
  if (query.clueMatch !== "any") params.set("clue_match", query.clueMatch);
  if (query.clueCountMin) params.set("clue_count_min", query.clueCountMin);
  if (query.clueCountMax) params.set("clue_count_max", query.clueCountMax);
  appendValues(params, "step", query.steps);
  appendValues(params, "review_state", query.reviewStates);
  appendValues(params, "program_family", query.programFamilies);
  if (query.geometryRequired) {
    params.set("geometry_required", query.geometryRequired);
  }
  if (query.evalTraces) params.set("eval_traces", query.evalTraces);
  appendValues(params, "run", query.runs);
  appendValues(params, "harness", query.harnesses);
  if (query.possibleAnswerMin) {
    params.set("possible_answer_min", query.possibleAnswerMin);
  }
  if (query.possibleAnswerMax) {
    params.set("possible_answer_max", query.possibleAnswerMax);
  }
  appendValues(params, "state_scope", query.stateScopes);
  return params;
}

async function getJson<T>(url: string): Promise<T> {
  const response = await fetch(url);
  if (!response.ok) {
    const body = await response.text();
    throw new Error(body || `${response.status} ${response.statusText}`);
  }
  return (await response.json()) as T;
}

export function fetchFacets(): Promise<Facets> {
  return getJson<Facets>("/api/facets");
}

export function fetchTasks(query: TaskQuery): Promise<TaskPage> {
  const params = taskParams(query);
  params.set("order", query.order);
  if (query.order === "random") params.set("seed", query.seed);
  return getJson<TaskPage>(`/api/tasks?${params.toString()}`);
}

export function fetchReviewQueue(query: TaskQuery): Promise<ReviewQueuePage> {
  return getJson<ReviewQueuePage>(`/api/review-queue?${taskParams(query).toString()}`);
}

export function fetchReviewCoverage(): Promise<ReviewCoverage> {
  return getJson<ReviewCoverage>("/api/review-coverage");
}

export function fetchDistribution(): Promise<TaskDistribution> {
  return getJson<TaskDistribution>("/api/distribution");
}

export function fetchSupportTable(): Promise<SupportTableView> {
  return getJson<SupportTableView>("/api/support-table");
}

export function fetchAbsenceLedger(
  offset: number,
  limit: number,
): Promise<LedgerPage<AbsenceLedgerRow>> {
  return getJson<LedgerPage<AbsenceLedgerRow>>(
    `/api/absence-ledger?offset=${offset}&limit=${limit}`,
  );
}

export function fetchResidualLedger(
  offset: number,
  limit: number,
): Promise<LedgerPage<ResidualLedgerRow>> {
  return getJson<LedgerPage<ResidualLedgerRow>>(
    `/api/residual-ledger?offset=${offset}&limit=${limit}`,
  );
}

export function fetchTargetLedger(
  offset: number,
  limit: number,
): Promise<LedgerPage<TargetLedgerRow>> {
  return getJson<LedgerPage<TargetLedgerRow>>(`/api/target-ledger?offset=${offset}&limit=${limit}`);
}

export function fetchReleaseSelection(
  offset: number,
  limit: number,
): Promise<LedgerPage<ReleaseSelectionRow>> {
  return getJson<LedgerPage<ReleaseSelectionRow>>(
    `/api/release-selection?offset=${offset}&limit=${limit}`,
  );
}

export function fetchTask(taskId: string): Promise<TaskDetail> {
  return getJson<TaskDetail>(`/api/tasks/${encodeURIComponent(taskId)}`);
}

export function fetchScene(taskId: string): Promise<ScenePayload> {
  return getJson<ScenePayload>(`/api/tasks/${encodeURIComponent(taskId)}/scene`);
}

export function fetchTaskTraces(taskId: string): Promise<TaskTracePage> {
  return getJson<TaskTracePage>(`/api/task-traces?task_id=${encodeURIComponent(taskId)}`);
}

export function fetchTaskTrace(
  taskId: string,
  runId: string,
  trial: number,
  retry: number,
): Promise<TaskTraceDetail> {
  const params = new URLSearchParams({
    task_id: taskId,
    run_id: runId,
    trial: String(trial),
    retry: String(retry),
  });
  return getJson<TaskTraceDetail>(`/api/task-trace?${params.toString()}`);
}

export function fetchReview(taskId: string): Promise<TaskReview | null> {
  return getJson<{ review: TaskReview | null }>(
    `/api/reviews?task_id=${encodeURIComponent(taskId)}`,
  ).then((payload) => payload.review);
}

export async function submitReview(request: ReviewRequest): Promise<TaskReview> {
  const response = await fetch("/api/reviews", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    const body = await response.text();
    throw new Error(body || `${response.status} ${response.statusText}`);
  }
  return (await response.json()) as TaskReview;
}

export async function submitGoldVerdict(request: GoldVerdictRequest): Promise<TaskDetail> {
  const response = await fetch("/api/gold-verdict", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    const body = await response.text();
    throw new Error(body || `${response.status} ${response.statusText}`);
  }
  return (await response.json()) as TaskDetail;
}
