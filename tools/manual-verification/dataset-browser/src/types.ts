export type Color = [number, number, number];
export type Point3 = [number, number, number];

export interface Facets {
  task_count: number;
  input_kind: "release" | "gold";
  input_path: string;
  splits: string[];
  target_categories: string[];
  answer_meanings: string[];
  answer_formats: string[];
  clue_types: string[];
  clue_operations: string[];
  steps: number[];
  program_families: string[];
  review_states: string[];
  state_scopes: string[];
  review_enabled: boolean;
  review_reason: string | null;
  review_queue_enabled: boolean;
  review_queue_reason: string | null;
  eval_traces_enabled: boolean;
  eval_runs: EvalRunFacet[];
  gold_progress: GoldProgress | null;
}

export type TraceVerdict = "pass" | "fail" | "error" | "ungraded";

export type EvalMode = "no_tools" | "numpy" | "cadquery";

export interface EvalRunFacet {
  run_id: string;
  mode: EvalMode;
  index: number;
}

export interface TraceToolCall {
  id: string;
  name: string;
  arguments: Record<string, unknown>;
}

export interface TraceMessage {
  role: "system" | "user" | "assistant" | "tool";
  content: string;
  reasoning: string;
  message_kind: "nudge" | "error" | null;
  tool_calls: TraceToolCall[];
  tool_call_id: string;
  tool_name: string;
  exit_code: number | null;
  timed_out: boolean;
  timestamp: string;
  prompt_tokens: number | null;
  completion_tokens: number | null;
  cost_usd: number | null;
  service_tier: string | null;
}

export interface EvalRunSummary {
  run_id: string;
  mode: EvalMode;
  llm_model: string;
  status: "running" | "complete" | "stopped";
}

export interface TaskTraceSummary {
  run_id: string;
  mode: EvalMode;
  llm_model: string;
  trial: number;
  retry_index: number;
  attempt_status: "completed" | "no_submission" | "infrastructure_failure";
  grade_status: string | null;
  verdict: TraceVerdict;
  tool_calls: number;
  duration_ms: number;
  prompt_tokens: number;
  completion_tokens: number;
  cost_usd: number | null;
  started_at: string;
  reason: string;
}

export interface TaskTracePage {
  available: boolean;
  reason: string | null;
  runs: EvalRunSummary[];
  traces: TaskTraceSummary[];
}

export interface TaskTraceDetail {
  summary: TaskTraceSummary;
  messages: TraceMessage[];
}

export interface TraceSelection {
  runId: string;
  trial: number;
  retry: number;
}

export interface GoldProgress {
  verified: number;
  proposed: number;
  rejected: number;
  stale: number;
}

export type GoldVerdict = "accept" | "reject";

export interface GoldRejection {
  reason: string;
  rejected_by: string;
  rejected_at: string;
}

export interface GoldVerdictRequest {
  task_id: string;
  verdict: GoldVerdict;
  note: string | null;
}

export type ReviewVerdict = "pending" | "pass" | "defect";

export interface TaskReview {
  task_id: string;
  definition_sha256: string;
  prompt_sha256: string;
  verdict: ReviewVerdict;
  reviewer: string;
  reviewed_at: string;
  defect_note: string | null;
  scene_sha256: string | null;
  scene_version: number | null;
}

export interface ReviewRequest {
  task_id: string;
  verdict: ReviewVerdict;
  defect_note: string | null;
}

export interface TaskSummary {
  task_id: string;
  split: string;
  target_category: string;
  answer_format: string;
  answer_meaning: string;
  answer: string;
  task_reasoning_step_count: number;
  clue_types: string[];
  clue_operations: string[];
  program_id: string;
  preview: string;
  review_verdict: ReviewVerdict | null;
  verification_status: VerificationStatus | null;
  rejection_reason: string | null;
  eval_trace_trials: number;
  eval_trace_attempts: number;
}

export interface TaskPage {
  total: number;
  offset: number;
  limit: number;
  tasks: TaskSummary[];
}

export interface Diagnostic {
  label: string;
  value: string;
}

export interface Choice {
  label: string;
  candidate: string;
}

export type VerificationStatus = "proposed" | "verified" | "stale";

export interface OracleClue {
  order: number;
  clue_type: string;
  clue_reduction_form: string | null;
  subject?: { subject_kind: string; label: string | null };
  statement: string;
  narrows: { before: number; after: number };
}

export interface OracleReferenceSet {
  label: string;
  category: string;
  state_scope: string;
  statement: string;
  declaration: { category: string; filters: Record<string, string> };
  declared_count: number;
  clue_orders: number[];
}

export interface OracleRecord {
  slug: string;
  verification: {
    status: VerificationStatus;
    verified_by: string | null;
    verified_at: string | null;
    rationale: string;
    gold_query: {
      status: string;
      stdout: string | null;
      checked_at: string | null;
    };
    rejection: GoldRejection | null;
  };
  environment: {
    cadquery_version: string;
    ocp_version: string;
    python_version: string;
    oracle_tool_version: string;
  };
  program: { program_id: string; program_sha256: string; text: string };
  task: {
    target_category: string;
    question: string;
    state_scope: string;
    state_operation?: { category: string; filters: Record<string, string> } | null;
    convention_note?: string | null;
    possible_answer_count: number;
    task_reasoning_step_count: number;
    answer_meaning: string;
    answer_format: string;
    native_answer_format: string;
    geometry_required: boolean;
    uniqueness: string;
  };
  reference_sets: OracleReferenceSet[];
  clues: OracleClue[];
  answer: {
    value_kind: string;
    value: unknown;
    unit: string | null;
    tolerance: { tolerance_kind: string; value_text: string } | null;
    scoring_rule: string;
    parameter?: unknown;
    evidence_kind: string;
    evidence_rule: string;
    answer_equivalent_set: { subject: unknown; value: unknown }[];
  };
  gold_query: {
    language: string;
    code: string;
    expected_stdout: string;
    sha256: string;
  };
  covers: {
    target_category: string;
    clue_types: string[];
    clue_reduction_forms: string[];
    answer_meaning: string;
    answer_format: string;
    task_reasoning_step_count: number;
  };
  excluded: { exclusion_kind: string; reason: string }[];
  notes: string[];
}

export interface TaskDetail {
  task_id: string;
  split: string;
  target_category: string;
  answer_format: string;
  answer_meaning: string;
  answer: string;
  prompt: string | null;
  prompt_sha256: string | null;
  program_id: string;
  program_sha256: string;
  program: string;
  definition_sha256: string | null;
  choices: Choice[];
  diagnostics: Diagnostic[];
  program_lines: number[];
  oracle: OracleRecord | null;
}

export type PrimitiveKind = "triangles" | "lines";

export interface MeshPart {
  primitive_kind: PrimitiveKind;
  color: Color;
  key: string | null;
  marker: boolean;
  positions: number[];
}

export interface LegendEntry {
  key: string;
  label: string;
  detail: string;
  color: Color;
}

export interface ScenePayload {
  scene_version: number;
  parts: MeshPart[];
  legend: LegendEntry[];
  labels: SceneLabel[];
  choices: SceneChoice[];
  bounds_min: Point3;
  bounds_max: Point3;
  triangle_count: number;
  segment_count: number;
}

export interface SceneLabel {
  text: string;
  detail: string;
  position: Point3;
  color: Color;
}

export interface SceneChoice {
  label: string;
  detail: string;
  position: Point3;
}

export type DistributionDimension =
  | "split"
  | "step"
  | "clue_type"
  | "clue_operation"
  | "answer_meaning"
  | "answer_format"
  | "target_category"
  | "program_family"
  | "geometry_required"
  | "state_scope"
  | "possible_answer_count";

export type DistributionFlag = "missing" | "below_minimum" | "below_target";

export interface DistributionValue {
  value: string;
  count: number;
  expected: boolean;
  flag: DistributionFlag | null;
  bound: number | null;
  target: number | null;
}

export interface DistributionSection {
  dimension: DistributionDimension;
  label: string;
  multi_valued: boolean;
  values: DistributionValue[];
  flagged_count: number;
  share_total: number;
}

export interface DistributionStep {
  step: number;
  task_count: number;
  sections: DistributionSection[];
}

export interface TaskDistribution {
  total: number;
  distinct_programs: number;
  sections: DistributionSection[];
  steps: DistributionStep[];
  flagged_count: number;
  expected_basis: string | null;
  policy_path: string | null;
}

export type SupportGapKind = "open" | "structural";

export interface SupportCell {
  step: number;
  supported: boolean;
  listed: boolean;
  reason_code: string | null;
}

export interface SupportValue {
  value: string;
  cells: SupportCell[];
}

export interface SupportDimension {
  dimension: string;
  values: SupportValue[];
}

export interface SupportReasonCount {
  reason_code: string | null;
  gap_kind: SupportGapKind;
  count: number;
}

export interface SupportTableView {
  available: boolean;
  reason: string | null;
  path: string | null;
  implementation_scope: string | null;
  supported_count: number;
  unsupported_count: number;
  open_count: number;
  structural_count: number;
  steps: number[];
  dimensions: SupportDimension[];
  reasons: SupportReasonCount[];
}

export interface ReviewPredicate {
  clue_type: string;
  clue_operation: string;
  clue_reduction_form: string | null;
}

export type AnswerDimension = "answer_meaning" | "answer_format";

export interface ReviewAnswerGap {
  dimension: AnswerDimension;
  value: string;
}

export type ReviewQueueReason =
  | "predicate_gap"
  | "answer_gap"
  | "stable_order"
  | "unreviewed"
  | "rejected"
  | "stale"
  | "verified";

export interface ReviewQueueEntry {
  task: TaskSummary;
  predicate: ReviewPredicate | null;
  answer_gaps: ReviewAnswerGap[];
  verdict: ReviewVerdict;
  reviewed_at: string | null;
  coverage_gap: boolean;
  reason: ReviewQueueReason;
}

export interface ReviewQueuePage {
  total: number;
  offset: number;
  limit: number;
  entries: ReviewQueueEntry[];
}

export interface ReviewPredicateProgress {
  predicate: ReviewPredicate;
  task_count: number;
  pass_count: number;
  pending_count: number;
  defect_count: number;
  covered: boolean;
}

export interface ReviewValueProgress {
  value: string;
  task_count: number;
  pass_count: number;
  pending_count: number;
  defect_count: number;
  covered: boolean;
}

export interface ClueCombinationProgress {
  clue_types: string[];
  task_count: number;
  pass_count: number;
  pending_count: number;
  defect_count: number;
  covered: boolean;
}

export interface ReviewDefect {
  task: TaskSummary;
  predicates: ReviewPredicate[];
  note: string | null;
  reviewer: string;
  reviewed_at: string;
}

export interface ReviewCoverage {
  available: boolean;
  reason: string | null;
  predicate_total: number;
  predicate_covered: number;
  predicates: ReviewPredicateProgress[];
  answer_meaning_total: number;
  answer_meaning_covered: number;
  answer_meanings: ReviewValueProgress[];
  answer_format_total: number;
  answer_format_covered: number;
  answer_formats: ReviewValueProgress[];
  defects: ReviewDefect[];
  clue_combination_total: number;
  clue_combination_covered: number;
  clue_combinations: ClueCombinationProgress[];
  blocked: boolean;
}

export interface LedgerPage<Row> {
  available: boolean;
  path: string;
  reason: string | null;
  summary?: string | null;
  total: number;
  offset: number;
  limit: number;
  rows: Row[];
}

export interface AbsenceLedgerRow {
  ledger_id: string;
  run_id: string;
  release_id: string;
  pipeline_stage: string;
  subject_kind: string;
  subject_identity: string;
  deficit_class: string | null;
  reason_code: string | null;
  disposition: string | null;
  evidence: string;
  evidence_sha256: string | null;
  [key: string]: unknown;
}

export interface ResidualLedgerRow {
  ledger_id: string;
  run_id: string;
  release_id: string;
  draw_index: number;
  program_id: string;
  program_sha256: string;
  status: string;
  mismatch_count: number;
  mismatch_kinds: string[];
  evidence: string | null;
  sample_seed: string;
  pool_sha256: string;
  pool_size: number;
  sample_size: number;
  sample_kind: string;
  bound_p: string;
  draw_sha256: string;
  differential_version: string;
  tolerance_policy_sha256: string;
  [key: string]: unknown;
}

export interface TargetLedgerRow {
  pipeline_stage: string;
  split: string;
  task_reasoning_step_count: number;
  quota_dimension: string;
  dimension_value: string;
  cadevolve_program_family_id: string | null;
  accepted_count: number;
  rejected_count: number;
  remaining_count: number;
  deficit_class: string | null;
  allocation_detail: string | null;
  attempt_count: number;
}

export interface ReleaseSelectionRow {
  split: string;
  task_reasoning_step_count: number;
  quota_dimension: string;
  dimension_value: string;
  release_target_count: number;
  release_maximum: number;
  selected_count: number;
  disposition: string;
  detail: string | null;
}
