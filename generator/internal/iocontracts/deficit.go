package iocontracts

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
// target. It names the obstacle; 03c chooses the class.
type AllocationDetail string

const (
	DetailCoverageInfeasible      AllocationDetail = "coverage_infeasible"
	DetailAnswerMeaningInfeasible AllocationDetail = "answer_meaning_infeasible"
	DetailClueCoverageInfeasible  AllocationDetail = "clue_coverage_infeasible"
	DetailIdentityQuotaInfeasible AllocationDetail = "identity_quota_infeasible"
	DetailCapConflict             AllocationDetail = "cap_conflict"
	DetailSplitCapacityShort      AllocationDetail = "split_capacity_short"
	DetailFamilyQuotaShort        AllocationDetail = "family_quota_short"
	DetailQuotaTargetUnassigned   AllocationDetail = "quota_target_family_unassigned"
	DetailFamilyTargetConflict    AllocationDetail = "family_quota_target_conflict"
	DetailProgramFloorShort       AllocationDetail = "program_floor_short"
	DetailConstructionBudget      AllocationDetail = "construction_budget"
)

// DeficitEntry is one quota target's remaining work.
type DeficitEntry struct {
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

// QuotaTargetRef identifies one quota target.
type QuotaTargetRef struct {
	TaskReasoningStepCount int            `json:"task_reasoning_step_count"`
	QuotaDimension         QuotaDimension `json:"quota_dimension"`
	DimensionValue         string         `json:"dimension_value"`
}

// ProgramFloorTarget is the synthetic quota target for a pool below the
// selection policy's usable floor. Step 0 and value "pool" keep it out of the
// task-cell vocabulary: it is a controller-level capacity row, not a task.
var ProgramFloorTarget = QuotaTargetRef{
	TaskReasoningStepCount: 0,
	QuotaDimension:         DimensionTargetCategory,
	DimensionValue:         "pool",
}

// DeficitLedger is the 03b/03c control document. The ledger is the only
// artifact 03c writes: entries come from 03b and decisions from 03c.
type DeficitLedger struct {
	PlanVersion    int               `json:"plan_version"`
	UpdateSequence int64             `json:"update_sequence"`
	ExpansionRound int               `json:"expansion_round"`
	Reassignments  map[string]int    `json:"reassignments"`
	Entries        []DeficitEntry    `json:"entries"`
	Decisions      []DeficitDecision `json:"decisions"`
}

// ProgramRequestMode is how a ProgramRequest asks 01b to expand the pool.
type ProgramRequestMode string

const (
	RequestExtend ProgramRequestMode = "extend"
	RequestTarget ProgramRequestMode = "target"
)

// QuotaCapability is the quota dimension and value no family profile can
// supply. A capability is not a clue constructor: an answer meaning or answer
// format has no constructor of its own.
type QuotaCapability struct {
	Dimension QuotaDimension `json:"quota_dimension"`
	Value     string         `json:"dimension_value"`
}

// ReassignmentKind is the closed change a ProgramReassignmentRequest asks 03a
// to apply to the current plan.
type ReassignmentKind string

const (
	ReassignmentRaiseAttemptBudget ReassignmentKind = "raise_attempt_budget"
	ReassignmentAddFamilyQuota     ReassignmentKind = "add_family_quota"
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
	CurrentFamilyQuota      int                `json:"current_family_quota"`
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

// AcceptedMiss is one unfilled quota target the loop stops on.
type AcceptedMiss struct {
	QuotaTarget    QuotaTargetRef `json:"quota_target"`
	RemainingCount int            `json:"remaining_count"`
	Reason         string         `json:"reason"`
	Owner          string         `json:"owner"`
	PlanVersion    int            `json:"plan_version"`
}

// DeficitDecisionKind is the closed response to one deficit entry.
type DeficitDecisionKind string

const (
	DecisionReassignment   DeficitDecisionKind = "program_reassignment_request"
	DecisionProgramRequest DeficitDecisionKind = "program_request"
	DecisionAcceptedMiss   DeficitDecisionKind = "accepted_miss"
	DecisionNoRequest      DeficitDecisionKind = "no_request"
)

// DeficitDecision is 03c's ruling on one deficit entry. Exactly one payload is
// non-nil for a request or miss; a no-request ruling carries only its note.
type DeficitDecision struct {
	DecisionKind   DeficitDecisionKind         `json:"kind"`
	QuotaTarget    QuotaTargetRef              `json:"quota_target"`
	DeficitClass   DeficitClass                `json:"deficit_class"`
	Reassignment   *ProgramReassignmentRequest `json:"reassignment,omitempty"`
	ProgramRequest *ProgramRequest             `json:"program_request,omitempty"`
	Miss           *AcceptedMiss               `json:"accepted_miss,omitempty"`
	Note           string                      `json:"note,omitempty"`
}
