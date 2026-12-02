package iocontracts

// This file declares the 03 target ledger and the 03c control records.

// DeficitClass is the closed deficit classification owned by 03c resolve
// deficits. 03b records a class directly when it knows it; 03c classifies the
// allocation detail 03a records.
type DeficitClass string

const (
	DeficitCapability   DeficitClass = "capability_deficit"
	DeficitProbe        DeficitClass = "probe_deficit"
	DeficitCapacity     DeficitClass = "capacity_deficit"
	DeficitConstruction DeficitClass = "construction_deficit"
	DeficitConstructor  DeficitClass = "constructor_deficit"
	DeficitPlanConflict DeficitClass = "plan_conflict"
	DeficitStructural   DeficitClass = "structural_deficit"
)

// AllocationDetail is the closed detail 03a records on an underfilled quota
// target, plus the construction stop details 03b records. It names the obstacle;
// 03c chooses the class.
type AllocationDetail string

const (
	DetailCoverageInfeasible        AllocationDetail = "coverage_infeasible"
	DetailAnswerMeaningInfeasible   AllocationDetail = "answer_meaning_infeasible"
	DetailClueCoverageInfeasible    AllocationDetail = "clue_coverage_infeasible"
	DetailIdentityQuotaInfeasible   AllocationDetail = "identity_quota_infeasible"
	DetailCapConflict               AllocationDetail = "cap_conflict"
	DetailSplitCapacityShort        AllocationDetail = "split_capacity_short"
	DetailQuotaTargetUnassigned     AllocationDetail = "quota_target_unassigned"
	DetailQuotaTargetInfeasible     AllocationDetail = "quota_target_infeasible"
	DetailProgramFloorShort         AllocationDetail = "program_floor_short"
	DetailAttemptGate               AllocationDetail = "attempt_gate"
	DetailSearchBudget              AllocationDetail = "search_budget"
	DetailAnswerCandidatesExhausted AllocationDetail = "answer_candidates_exhausted"
	DetailNoCover                   AllocationDetail = "no_cover"
)

// QuotaTargetRef identifies one quota target: split, task reasoning step count,
// quota dimension, and dimension value.
type QuotaTargetRef struct {
	Split                  Split          `json:"split"`
	TaskReasoningStepCount int            `json:"task_reasoning_step_count"`
	QuotaDimension         QuotaDimension `json:"quota_dimension"`
	DimensionValue         string         `json:"dimension_value"`
}

// ProgramFloorTarget is the synthetic quota target for a pool below the
// selection policy's usable floor. Step 0 and value "pool" keep it out of the
// task-cell vocabulary: it is a controller-level capacity row, not a task.
var ProgramFloorTarget = QuotaTargetRef{
	Split:                  SplitTrain,
	TaskReasoningStepCount: 0,
	QuotaDimension:         DimensionTargetCategory,
	DimensionValue:         "pool",
}

// TargetRow is one live target count. The immutable target fields live in
// TaskQuotaPlan.QuotaTargets, keyed by QuotaTargetRef; this row carries the
// accepted, rejected, and remaining counts and the controller's decision.
type TargetRow struct {
	PipelineStage            PipelineStageStem `json:"pipeline_stage"`
	QuotaTarget              QuotaTargetRef    `json:"quota_target"`
	CadevolveProgramFamilyID *string           `json:"cadevolve_program_family_id"`
	AcceptedCount            int               `json:"accepted_count"`
	RejectedCount            int               `json:"rejected_count"`
	RemainingCount           int               `json:"remaining_count"`
	DeficitClass             *DeficitClass     `json:"deficit_class"`
	AllocationDetail         *AllocationDetail `json:"allocation_detail"`
	RejectionCounts          map[string]int    `json:"rejection_counts"`
	AttemptCount             int               `json:"attempt_count"`
}

// TargetLedger is the 03a/03b/03c control document. It replaces the deficit
// ledger (Q14): a deficit is target - accepted, so there is no second count
// document. The measured ProgramCapabilityProfile is a separate Parquet table.
type TargetLedger struct {
	PlanVersion    int   `json:"plan_version"`
	UpdateSequence int64 `json:"update_sequence"`
	// SupplyIdentity names the program set, graphs, capability profiles,
	// constructor, and support table the current ledger was scored against. A
	// settled ruling is valid only under the identity it was made under; a
	// changed identity reopens construction and capacity rulings (TG-31).
	SupplyIdentity string `json:"supply_identity"`
	// PlanContentSHA256 names the plan content without its version. A 03b pass
	// with the same content is a no-op: a plan version bump alone must not
	// construct new definitions (00-end-to-end.md#walking-skeleton).
	PlanContentSHA256 string `json:"plan_content_sha256"`
	// FillComplete is true once the pass has run for PlanContentSHA256, even
	// when it stopped on a round or budget bound.
	FillComplete    bool           `json:"fill_complete"`
	ExpansionRound  int            `json:"expansion_round"`
	AttemptsSpent   int            `json:"attempts_spent"`
	ExpansionsSpent int            `json:"expansions_spent"`
	Reassignments   map[string]int `json:"reassignments"`
	// ProgramAttempts is the actual construction and probe attempt spend per
	// program in the current plan revision, keyed by program_sha256. It is the
	// home of the per-program effort ceiling's remaining count.
	ProgramAttempts map[string]int `json:"program_attempts"`
	// ProgramProbes counts the bounded maximum-step probes per program in the
	// current plan revision, keyed by program_sha256.
	ProgramProbes map[string]int    `json:"program_probes"`
	Rows          []TargetRow       `json:"rows"`
	Decisions     []DeficitDecision `json:"decisions"`
}

// ProgramRequestMode is how a ProgramRequest asks 01b to expand the pool.
type ProgramRequestMode string

const (
	RequestExtend ProgramRequestMode = "extend"
	RequestTarget ProgramRequestMode = "target"
)

// QuotaCapability is the quota dimension and value no measured capability
// table can supply.
type QuotaCapability struct {
	Dimension QuotaDimension `json:"quota_dimension"`
	Value     string         `json:"dimension_value"`
}

// ReassignmentKind is the closed change a ProgramReassignmentRequest asks 03a
// to apply to the current plan.
type ReassignmentKind string

const (
	ReassignmentAddFamilyTaskCapacity ReassignmentKind = "add_family_capacity"
	ReassignmentRelaxTarget           ReassignmentKind = "relax_target"
	ReassignmentRaiseRequestAttempts  ReassignmentKind = "raise_request_attempts"
	ReassignmentNoChange              ReassignmentKind = "no_change"
)

// ReassignmentChange is one residual plan change. The fast loop applies it
// without fetching, normalizing, or executing anything.
type ReassignmentChange struct {
	ChangeKind               ReassignmentKind `json:"kind"`
	CadevolveProgramFamilyID string           `json:"cadevolve_program_family_id"`
	TaskReasoningStepCount   int              `json:"task_reasoning_step_count"`
	Count                    int              `json:"count"`
}

// ProgramReassignmentRequest asks 03a to change the current plan.
type ProgramReassignmentRequest struct {
	QuotaTarget             QuotaTargetRef     `json:"quota_target"`
	CurrentFamilyAssignment FamilyAssignment   `json:"current_family_assignment"`
	AcceptedCounts          map[string]int     `json:"accepted_counts"`
	RemainingCounts         map[string]int     `json:"remaining_counts"`
	UnassignedFamilies      []string           `json:"unassigned_families"`
	UnusedCapacity          map[string]int     `json:"unused_capacity"`
	RequestedChange         ReassignmentChange `json:"requested_change"`
	RetryBudget             int                `json:"retry_budget"`
	PlanVersion             int                `json:"plan_version"`
}

// ProgramRequest asks 01b for a supplemental selection.
type ProgramRequest struct {
	QuotaTarget           QuotaTargetRef     `json:"quota_target"`
	MissingCapability     QuotaCapability    `json:"missing_capability"`
	AcceptedCounts        map[string]int     `json:"accepted_counts"`
	RemainingCounts       map[string]int     `json:"remaining_counts"`
	FeatureTags           []FeatureTag       `json:"feature_tags"`
	Collections           []string           `json:"collections"`
	FamilyConstraints     []string           `json:"family_constraints"`
	Mode                  ProgramRequestMode `json:"mode"`
	RequestedProgramCount int                `json:"requested_program_count"`
	MaxGraphBuildBudget   int                `json:"max_graph_build_budget"`
	Reason                string             `json:"reason"`
	PlanVersion           int                `json:"plan_version"`
}

// MissReason is the closed reason an accepted miss records. It names the
// obstacle of the row, not the outcome of the request that returned an empty
// delta: a request names a capability, but supplemental selection can only
// filter metadata, so its empty answer does not speak for every row.
type MissReason string

const (
	// MissReasonNoEligibleProgram: no family roll-up or measured capability
	// table reports the capability.
	MissReasonNoEligibleProgram MissReason = "no_eligible_program"
	// MissReasonNoSpareCapacity: a capable program exists, but the plan has no
	// capacity left for it.
	MissReasonNoSpareCapacity MissReason = "no_spare_capacity"
	// MissReasonReserveExhausted: the program-floor request expected a reserve
	// row to promote and none was left.
	MissReasonReserveExhausted MissReason = "reserve_exhausted"
	// MissReasonExpansionRoundsExhausted: the plan's expansion round budget
	// ended the loop before the row was answered.
	MissReasonExpansionRoundsExhausted MissReason = "expansion_rounds_exhausted"
)

// AcceptedMiss is one unfilled quota target the loop stops on.
type AcceptedMiss struct {
	QuotaTarget    QuotaTargetRef `json:"quota_target"`
	RemainingCount int            `json:"remaining_count"`
	Reason         MissReason     `json:"reason"`
	Owner          string         `json:"owner"`
	PlanVersion    int            `json:"plan_version"`
	// SupplyIdentity is the supply the miss was accepted under. A changed
	// supply is a reason to resolve the row again (TG-31).
	SupplyIdentity string `json:"supply_identity"`
}

// DeficitDecisionKind is the closed response to one ledger row.
type DeficitDecisionKind string

const (
	DecisionReassignment   DeficitDecisionKind = "program_reassignment_request"
	DecisionProgramRequest DeficitDecisionKind = "program_request"
	DecisionAcceptedMiss   DeficitDecisionKind = "accepted_miss"
	DecisionNoRequest      DeficitDecisionKind = "no_request"
)

// DeficitDecision is 03c's ruling on one ledger row. Exactly one payload is
// non-nil for a request or miss; a no-request ruling carries only its note.
type DeficitDecision struct {
	DecisionKind DeficitDecisionKind `json:"kind"`
	QuotaTarget  QuotaTargetRef      `json:"quota_target"`
	DeficitClass DeficitClass        `json:"deficit_class"`
	// RemainingCount is the row's remaining count when the decision was made.
	// A settled ruling (accepted miss or no request) applies only while the row
	// has not gained demand; a larger remaining count reopens it.
	RemainingCount int `json:"remaining_count"`
	// SupplyIdentity is the supply the ruling was made under. A settled ruling
	// applies only while the ledger's identity still matches (TG-31).
	SupplyIdentity string                      `json:"supply_identity"`
	Reassignment   *ProgramReassignmentRequest `json:"reassignment,omitempty"`
	ProgramRequest *ProgramRequest             `json:"program_request,omitempty"`
	Miss           *AcceptedMiss               `json:"miss,omitempty"`
	Note           string                      `json:"note,omitempty"`
}
