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
  TaskDetail,
  TargetLedgerRow,
  TaskPage,
  TaskReview,
} from "./types";

export interface TaskQuery {
  offset: number;
  limit: number;
  search: string;
  split: string;
  subset: string;
  targetCategory: string;
  answerMeaning: string;
  clueType: string;
  answerFormat: string;
  step: string;
  order: "file" | "random";
  seed: string;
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
  const params = new URLSearchParams();
  params.set("offset", String(query.offset));
  params.set("limit", String(query.limit));
  if (query.search) params.set("search", query.search);
  if (query.split) params.set("split", query.split);
  if (query.subset) params.set("subset", query.subset);
  if (query.targetCategory) params.set("target_category", query.targetCategory);
  if (query.answerMeaning) params.set("answer_meaning", query.answerMeaning);
  if (query.clueType) params.set("clue_type", query.clueType);
  if (query.answerFormat) params.set("answer_format", query.answerFormat);
  if (query.step) params.set("step", query.step);
  params.set("order", query.order);
  if (query.order === "random") params.set("seed", query.seed);
  return getJson<TaskPage>(`/api/tasks?${params.toString()}`);
}

export function fetchReviewQueue(query: TaskQuery): Promise<ReviewQueuePage> {
  const params = new URLSearchParams();
  params.set("offset", String(query.offset));
  params.set("limit", String(query.limit));
  if (query.search) params.set("search", query.search);
  if (query.split) params.set("split", query.split);
  if (query.subset) params.set("subset", query.subset);
  if (query.targetCategory) params.set("target_category", query.targetCategory);
  if (query.answerMeaning) params.set("answer_meaning", query.answerMeaning);
  if (query.clueType) params.set("clue_type", query.clueType);
  if (query.answerFormat) params.set("answer_format", query.answerFormat);
  if (query.step) params.set("step", query.step);
  return getJson<ReviewQueuePage>(`/api/review-queue?${params.toString()}`);
}

export function fetchReviewCoverage(): Promise<ReviewCoverage> {
  return getJson<ReviewCoverage>("/api/review-coverage");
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
