package iocontracts

import "github.com/google/uuid"

// File task.go declares the 03 task generation typed models.

// Split is a release split name.
type Split string

const (
	SplitTrain      Split = "train"
	SplitValidation Split = "validation"
	SplitTest       Split = "test"
)

// Subset is the warmup or main label.
type Subset string

const (
	SubsetWarmup Subset = "warmup"
	SubsetMain   Subset = "main"
)

// QuotaDimension is one planned quota dimension.
type QuotaDimension string

const (
	DimensionTargetCategory    QuotaDimension = "target_category"
	DimensionClueType          QuotaDimension = "clue_type"
	DimensionClueReductionForm QuotaDimension = "clue_reduction_form"
	DimensionAnswerMeaning     QuotaDimension = "answer_meaning"
	DimensionAnswerFormat      QuotaDimension = "answer_format"
	// DimensionOperation counts clue-operation occurrences at a step. It is a
	// balance row, not a task dimension: one task contributes every operation
	// its clues apply.
	DimensionOperation QuotaDimension = "operation"
)

// QuotaPriority is the allocation priority.
type QuotaPriority string

const (
	PriorityCoverage QuotaPriority = "coverage"
	PriorityBalance  QuotaPriority = "balance"
	PriorityVolume   QuotaPriority = "volume"
)

// ExpansionTier is the current data tier.
type ExpansionTier string

const (
	ExpansionTierC  ExpansionTier = "C"
	ExpansionTierCP ExpansionTier = "C+P"
)

// TargetCategory is a task target category.
type TargetCategory string

const (
	TargetCadQueryScript         TargetCategory = "cadquery_program"
	TargetOperation              TargetCategory = "operation"
	TargetFeature                TargetCategory = "feature"
	TargetSolidState             TargetCategory = "solid_state"
	TargetFace                   TargetCategory = "face"
	TargetEdge                   TargetCategory = "edge"
	TargetVertex                 TargetCategory = "vertex"
	TargetEdgeEndpoint           TargetCategory = "edge_endpoint"
	TargetCadQueryProfile        TargetCategory = "cadquery_profile"
	TargetCadQueryWorkplane      TargetCategory = "cadquery_workplane"
	TargetRegion                 TargetCategory = "region"
	TargetCadQuerySelectorResult TargetCategory = "cadquery_selector_result"
	TargetScalarValue            TargetCategory = "scalar_value"
)

// ClueType is a task clue category.
type ClueType string

const (
	ClueProperty    ClueType = "property"
	ClueRelation    ClueType = "relation"
	ClueComparison  ClueType = "comparison"
	ClueAggregation ClueType = "aggregation"
	ClueProvenance  ClueType = "provenance"
)

// ClueOperation is the geometric operation a clue predicate applies,
// independent of the clue type that states it. The balance plan calls it the
// operation; the code name qualifies it because a CadQuery operation is a
// different thing.
type ClueOperation string

const (
	OperationCentroid    ClueOperation = "centroid"
	OperationArea        ClueOperation = "area"
	OperationLength      ClueOperation = "length"
	OperationVolume      ClueOperation = "volume"
	OperationAngle       ClueOperation = "angle"
	OperationHasEdge     ClueOperation = "has_edge"
	OperationAdjacentTo  ClueOperation = "adjacent_to"
	OperationProvenance  ClueOperation = "provenance"
	OperationCategorical ClueOperation = "categorical"
)

// ClueOperations returns the closed clue-operation vocabulary in declaration
// order. The order is the order a policy may refer to when it declares no
// preference of its own.
func ClueOperations() []ClueOperation {
	return []ClueOperation{
		OperationCentroid,
		OperationArea,
		OperationLength,
		OperationVolume,
		OperationAngle,
		OperationHasEdge,
		OperationAdjacentTo,
		OperationProvenance,
		OperationCategorical,
	}
}

// IsClueOperation reports whether a value is in the closed vocabulary.
func IsClueOperation(value ClueOperation) bool {
	for _, known := range ClueOperations() {
		if value == known {
			return true
		}
	}
	return false
}

// ClueReductionForm describes how a clue's reference is reduced.
type ClueReductionForm string

const (
	ReductionFiltered              ClueReductionForm = "filtered"
	ReductionSelectedInEarlierClue ClueReductionForm = "selected_in_earlier_clue"
	ReductionNamedReferenceSet     ClueReductionForm = "named_reference_set"
	ReductionAggregated            ClueReductionForm = "aggregated"
	ReductionCrossState            ClueReductionForm = "cross_state"
)

// AnswerMeaning is what the answer is about.
type AnswerMeaning string

const (
	AnswerIdentity       AnswerMeaning = "identity"
	AnswerVolume         AnswerMeaning = "volume"
	AnswerArea           AnswerMeaning = "area"
	AnswerLength         AnswerMeaning = "length"
	AnswerDistance       AnswerMeaning = "distance"
	AnswerAngle          AnswerMeaning = "angle"
	AnswerCount          AnswerMeaning = "count"
	AnswerRank           AnswerMeaning = "rank"
	AnswerMembership     AnswerMeaning = "membership"
	AnswerValidity       AnswerMeaning = "validity"
	AnswerPosition       AnswerMeaning = "position"
	AnswerExtent         AnswerMeaning = "extent"
	AnswerWorkplaneState AnswerMeaning = "cadquery_workplane_state"
	AnswerMaterialChange AnswerMeaning = "material_change"
	AnswerTopologyChange AnswerMeaning = "topology_change"
)

// AnswerFormat is the answer representation the prompt requests.
type AnswerFormat string

const (
	FormatMultipleChoice AnswerFormat = "multiple_choice"
	FormatNumber         AnswerFormat = "number"
	FormatInteger        AnswerFormat = "integer"
	FormatBoolean        AnswerFormat = "boolean"
	FormatCoordinate     AnswerFormat = "coordinate"
	FormatBoundingBox    AnswerFormat = "bounding_box"
	FormatStructured     AnswerFormat = "structured"
)

// ScoringRule is the answer scoring rule.
type ScoringRule string

const (
	ScoringExact            ScoringRule = "exact"
	ScoringNumericTolerance ScoringRule = "numeric_tolerance"
	ScoringStructuredExact  ScoringRule = "structured_exact"
)

// StateScope is which solid states a task may refer to.
type StateScope string

const (
	StateScopeFinal        StateScope = "final"
	StateScopeIntermediate StateScope = "intermediate"
)

// OperationRef names one operation by its typed attributes, never by a graph
// entity key. An intermediate-state task carries it so the prompt can name the
// solid state the operation produced (DS-REQ-08).
type OperationRef struct {
	OperationKind string `json:"operation_kind" parquet:"operation_kind"`
	Method        string `json:"method"         parquet:"method"`
	Order         int64  `json:"order"          parquet:"order"`
	ProgramLine   int64  `json:"source_line"    parquet:"source_line"`
}

// TaskStepBound is one maximum achievable step count.
type TaskStepBound struct {
	TargetCategory TargetCategory `parquet:"target_category"`
	AnswerMeaning  AnswerMeaning  `parquet:"answer_meaning"`
	MaxSteps       int            `parquet:"max_steps"`
}

// ClueConstructor names one clue shape a graph can construct.
type ClueConstructor struct {
	ClueType     ClueType `parquet:"clue_type"`
	RelationType *string  `parquet:"relation_type,optional"`
	Measurement  *string  `parquet:"measurement,optional"`
}

// ProgramCapabilityCensus summarizes the task shapes a graph can support.
type ProgramCapabilityCensus struct {
	TargetCategories          []TargetCategory                 `parquet:"target_categories"`
	ClueConstructors          []ClueConstructor                `parquet:"clue_constructors"`
	ClueReductionForms        map[ClueType][]ClueReductionForm `parquet:"clue_reduction_forms"`
	Measurements              map[string][]string              `parquet:"measurements"`
	AnswerMeanings            []AnswerMeaning                  `parquet:"answer_meanings"`
	MaxTaskReasoningStepCount []TaskStepBound                  `parquet:"max_task_reasoning_step_count"`
	EntityCounts              map[TargetCategory]int           `parquet:"entity_counts"`
	StatesWithPointProbe      int                              `parquet:"states_with_point_probe"`
}

// FamilyProfile is the union of a family's member-program capabilities. It is a
// roll-up for 03c, not a quota.
type FamilyProfile struct {
	CadevolveProgramFamilyID  string                           `parquet:"cadevolve_program_family_id"`
	ProgramCount              int                              `parquet:"program_count"`
	Split                     *Split                           `parquet:"split,optional"`
	TargetCategories          []TargetCategory                 `parquet:"target_categories"`
	ClueConstructors          []ClueConstructor                `parquet:"clue_constructors"`
	ClueReductionForms        map[ClueType][]ClueReductionForm `parquet:"clue_reduction_forms"`
	Measurements              map[string][]string              `parquet:"measurements"`
	AnswerMeanings            []AnswerMeaning                  `parquet:"answer_meanings"`
	AnswerFormats             []AnswerFormat                   `parquet:"answer_formats"`
	MaxTaskReasoningStepCount []TaskStepBound                  `parquet:"max_task_reasoning_step_count"`
	StatesWithPointProbe      int                              `parquet:"states_with_point_probe"`
	EntityCounts              map[TargetCategory]int           `parquet:"entity_counts"`
	FamilyTaskCapacity        int                              `parquet:"family_capacity"`
}

// ProbeStatus is the bounded maximum-step probe result. Only measured moves the
// measured maximum; none blocks the step for the plan revision, and
// unknown_budget may retry with a larger search cap.
type ProbeStatus string

const (
	ProbeNotRun        ProbeStatus = "not_run"
	ProbeMeasured      ProbeStatus = "measured"
	ProbeNone          ProbeStatus = "none"
	ProbeUnknownBudget ProbeStatus = "unknown_budget"
)

// ProgramCapabilityProfile is the measured lower bound and yield of one program
// and cell. It is a Parquet table written by 03b and read by the next plan or
// fill round; policy, seed, target, split, and family are scheduling inputs, not
// identity (DS-ADR-07).
// CapabilityCompletion is the closed completion status of one measured cell. It
// separates a proved absence from a search that ran out of budget (TG-36): only
// a complete `no_cover` may set a hard measured maximum.
type CapabilityCompletion string

const (
	CompletionMeasured     CapabilityCompletion = "measured"
	CompletionNoCover      CapabilityCompletion = "no_cover"
	CompletionSearchBudget CapabilityCompletion = "search_budget"
	CompletionAttemptGate  CapabilityCompletion = "attempt_gate"
	CompletionRejected     CapabilityCompletion = "rejected"
	CompletionNotAttempted CapabilityCompletion = "not_attempted"
)

type ProgramCapabilityProfile struct {
	ProgramSHA256                     string         `parquet:"program_sha256"`
	GraphIdentitySHA256               string         `parquet:"graph_identity_sha256"`
	ConstructorVersion                string         `parquet:"constructor_version"`
	TargetCategory                    TargetCategory `parquet:"target_category"`
	AnswerMeaning                     AnswerMeaning  `parquet:"answer_meaning"`
	MeasuredMaxTaskReasoningStepCount int            `parquet:"measured_max_task_reasoning_step_count"`
	ProbeStatus                       ProbeStatus    `parquet:"probe_status"`
	// CompletionStatus and LastStop say why the measured maximum is what it is.
	// A `no_cover` cell is capped; a budget cut or gate is unknown and stays
	// eligible for a larger per-request budget.
	CompletionStatus CapabilityCompletion `parquet:"completion_status"`
	LastStop         *AllocationDetail    `parquet:"last_stop,optional"`
	AttemptCount     int                  `parquet:"attempt_count"`
	AcceptedCount    int                  `parquet:"accepted_count"`
	ProbeSuccessRate float64              `parquet:"probe_success_rate"`
	ExpectedAttempts int                  `parquet:"expected_attempts"`
}

// ClueQuota is one planned clue-occurrence target.
type ClueQuota struct {
	Split                  Split    `parquet:"split"`
	TaskReasoningStepCount int      `parquet:"task_reasoning_step_count"`
	ClueType               ClueType `parquet:"clue_type"`
	Minimum                int      `parquet:"minimum"`
	ReleaseTargetCount     int      `parquet:"release_target_count"`
	ReleaseMaximum         int      `parquet:"release_maximum"`
	CandidateTargetCount   int      `parquet:"candidate_target_count"`
	CandidateMaximum       int      `parquet:"candidate_maximum"`
}

// QuotaTarget is one count target for a split, step count, and dimension value.
// The release fields are the PRD bounds 03d enforces; the candidate fields are
// the fill bounds 03b uses while building the candidate pool.
type QuotaTarget struct {
	Split                  Split          `parquet:"split"`
	TaskReasoningStepCount int            `parquet:"task_reasoning_step_count"`
	QuotaDimension         QuotaDimension `parquet:"quota_dimension"`
	DimensionValue         string         `parquet:"dimension_value"`
	Minimum                int            `parquet:"minimum"`
	ReleaseTargetCount     int            `parquet:"release_target_count"`
	ReleaseMaximum         int            `parquet:"release_maximum"`
	CandidateTargetCount   int            `parquet:"candidate_target_count"`
	CandidateMaximum       int            `parquet:"candidate_maximum"`
	Priority               QuotaPriority  `parquet:"priority"`
}

// FamilyAssignment is one family's split. It carries no task quota.
type FamilyAssignment struct {
	CadevolveProgramFamilyID string `parquet:"cadevolve_program_family_id"`
	Split                    Split  `parquet:"split"`
	ProgramCount             int    `parquet:"program_count"`
	FamilyTaskCapacity       int    `parquet:"family_capacity"`
}

// ProgramCensusEntry is one program's census in the plan.
type ProgramCensusEntry struct {
	ProgramSHA256       string                  `parquet:"program_sha256"`
	GraphIdentitySHA256 string                  `parquet:"graph_identity_sha256"`
	Census              ProgramCapabilityCensus `parquet:"census"`
}

// TaskQuotaPlan is the 03a Parquet plan.
type TaskQuotaPlan struct {
	PlanVersion                  int                         `parquet:"plan_version"`
	ParentPlanVersion            *int                        `parquet:"parent_plan_version,optional"`
	Seed                         int64                       `parquet:"seed"`
	BalancePolicyVersion         int                         `parquet:"balance_policy_version"`
	BalancePolicySHA256          string                      `parquet:"balance_policy_sha256"`
	ScopeConstantsSHA256         string                      `parquet:"scope_constants_sha256"`
	SupportSchemaVersion         string                      `parquet:"support_schema_version"`
	SupportTableSHA256           string                      `parquet:"support_table_sha256"`
	ReleaseTaskCount             int                         `parquet:"release_task_count"`
	CandidateTaskTarget          int                         `parquet:"candidate_task_target"`
	CandidateOversampling        float64                     `parquet:"candidate_oversampling"`
	ReleaseStepQuotas            map[Split]map[int]int       `parquet:"release_step_quotas"`
	CandidateStepQuotas          map[Split]map[int]int       `parquet:"candidate_step_quotas"`
	QuotaTargets                 []QuotaTarget               `parquet:"quota_targets"`
	ClueQuotas                   []ClueQuota                 `parquet:"clue_quotas"`
	ReleaseClueOccurrences       map[Split]map[int]int       `parquet:"release_clue_occurrences"`
	CandidateClueOccurrences     map[Split]map[int]int       `parquet:"candidate_clue_occurrences"`
	ProgramCensus                []ProgramCensusEntry        `parquet:"program_census"`
	FamilyProfiles               map[string]FamilyProfile    `parquet:"family_profiles"`
	FamilyAssignment             map[string]FamilyAssignment `parquet:"family_assignment"`
	ExpansionTier                ExpansionTier               `parquet:"expansion_tier"`
	ExpansionRounds              int                         `parquet:"expansion_rounds"`
	ExpansionGrowthSharePerRound float64                     `parquet:"expansion_growth_share_per_round"`
	MaxTaskReasoningStepCount    int                         `parquet:"max_task_reasoning_step_count"`
	Subset                       map[int]Subset              `parquet:"subset"`
}

// ReleaseSelection is the 03d control record. It names the selected task ids,
// the unselected candidates, and the per-target outcome; 04 renders only the
// selected tasks.
type ReleaseSelection struct {
	PlanVersion        int                `json:"plan_version"`
	ReleaseSeed        int64              `json:"release_seed"`
	PolicySHA256       string             `json:"policy_sha256"`
	TargetLedgerSHA256 string             `json:"target_ledger_sha256"`
	Scope              string             `json:"scope"`
	SelectedTaskIDs    []string           `json:"selected_task_ids"`
	UnselectedTaskIDs  []string           `json:"unselected_task_ids"`
	RepairSwaps        int                `json:"repair_swaps"`
	Outcomes           []SelectionOutcome `json:"outcomes"`
}

// SelectionDisposition is the closed release-selection outcome.
type SelectionDisposition string

const (
	SelectionMet         SelectionDisposition = "met"
	SelectionUnderfilled SelectionDisposition = "underfilled"
	SelectionInfeasible  SelectionDisposition = "infeasible"
	SelectionKnownMiss   SelectionDisposition = "known_miss"
)

// SelectionOutcome is one target's selection result.
type SelectionOutcome struct {
	QuotaTarget        QuotaTargetRef       `json:"quota_target"`
	ReleaseTargetCount int                  `json:"release_target_count"`
	ReleaseMaximum     int                  `json:"release_maximum"`
	SelectedCount      int                  `json:"selected_count"`
	Disposition        SelectionDisposition `json:"disposition"`
	Detail             string               `json:"detail,omitempty"`
}

// TargetBinding is a tagged union: entity or measurement.
type TargetBinding struct {
	ValueKind       string     `json:"kind"             parquet:"kind"`
	EntityKey       *uuid.UUID `json:"node_id"          parquet:"node_id,optional"`
	MeasurementName *string    `json:"measurement_name" parquet:"measurement_name,optional"`
	// RegionSign is added or removed for a region target. The prompt names the
	// target by its material, never by the graph noun (DS-REQ-47).
	RegionSign *RegionSign `json:"region_sign,omitempty" parquet:"region_sign,optional"`
}

// BindingRef is the set expression a clue reads.
type BindingRef struct {
	ValueKind         string  `json:"kind"               parquet:"kind"`
	ClueReductionForm *string `json:"clue_reduction_form" parquet:"clue_reduction_form,optional"`
	ClueID            *string `json:"clue_id"            parquet:"clue_id,optional"`
	Category          *string `json:"category"           parquet:"category,optional"`
	// ReferenceSetLabel names a declared named reference set. A clue reads the
	// set by this label; the declaration is carried on TaskDefinition.
	ReferenceSetLabel *string `json:"reference_set_label,omitempty" parquet:"reference_set_label,optional"`
	// RegionSign is added or removed for a region reference. The prompt renders
	// the material a CadQuery operation adds or removes (DS-REQ-47).
	RegionSign      *RegionSign       `json:"region_sign,omitempty" parquet:"region_sign,optional"`
	FaceSurfaceKind *string           `json:"face_surface_kind"  parquet:"face_surface_kind,optional"`
	Position        *string           `json:"position"           parquet:"position,optional"`
	Provenance      *string           `json:"provenance"         parquet:"provenance,optional"`
	Axis            *string           `json:"axis"               parquet:"axis,optional"`
	Predicate       *PropertyCheck    `json:"predicate"          parquet:"predicate,optional"`
	Aggregation     *AggregationCheck `json:"aggregation"        parquet:"aggregation,optional"`
	StateScope      *string           `json:"state_scope"        parquet:"state_scope,optional"`
	MeasurementName *string           `json:"measurement_name"   parquet:"measurement_name,optional"`
	Literal         *string           `json:"literal"            parquet:"literal,optional"`
}

// PropertyCheck is a measurement comparator. Axis is the directed program axis
// a direction property measures against, and is null for every other
// measurement.
type PropertyCheck struct {
	Measurement string      `json:"measurement" parquet:"measurement"`
	Comparator  string      `json:"comparator"  parquet:"comparator"`
	Threshold   *string     `json:"threshold"   parquet:"threshold,optional"`
	Range       *ValueRange `json:"range"       parquet:"range,optional"`
	Axis        *string     `json:"axis"        parquet:"axis,optional"`
}

// CategoricalCheck is a feature value condition.
type CategoricalCheck struct {
	Feature string `json:"feature" parquet:"feature"`
	Value   string `json:"value"   parquet:"value"`
}

// ValueRange is an inclusive value range.
type ValueRange struct {
	Minimum string `json:"minimum" parquet:"minimum"`
	Maximum string `json:"maximum" parquet:"maximum"`
}

// RelationCheck is a named relation condition.
type RelationCheck struct {
	RelationType string     `json:"relation_type" parquet:"relation_type"`
	Direction    string     `json:"direction"     parquet:"direction"`
	Object       BindingRef `json:"object"        parquet:"object"`
}

// AngleRelationCheck is an angle condition against a bound reference.
type AngleRelationCheck struct {
	Measurement string     `json:"measurement" parquet:"measurement"`
	Comparator  string     `json:"comparator"  parquet:"comparator"`
	Threshold   string     `json:"threshold"   parquet:"threshold"`
	Object      BindingRef `json:"object"      parquet:"object"`
}

// ComparisonCheck compares the target to a bound reference.
type ComparisonCheck struct {
	Measurement string     `json:"measurement" parquet:"measurement"`
	Comparator  string     `json:"comparator"  parquet:"comparator"`
	Reference   BindingRef `json:"reference"   parquet:"reference"`
}

// AggregationCheck reduces a set to one entity.
type AggregationCheck struct {
	Scope           string  `json:"scope"            parquet:"scope"`
	AggregationKind string  `json:"aggregation_kind" parquet:"aggregation_kind"`
	Measurement     string  `json:"measurement"      parquet:"measurement"`
	Rank            *int    `json:"rank"             parquet:"rank,optional"`
	Extreme         *string `json:"extreme"          parquet:"extreme,optional"`
}

// ProvenanceCheck names the operation that produced the subject by its method,
// or the CadQuery profile the subject uses by its CadQuery profile kind, never
// by a graph entity key (MC-99) and never by a program position. The expression
// is what the prompt says: a method name or a CadQuery profile kind, not a line
// the reader must count.
type ProvenanceCheck struct {
	ValueKind           string  `json:"kind"                 parquet:"kind"`
	Method              *string `json:"method"               parquet:"method,optional"`
	CadQueryProfileKind *string `json:"profile_kind"         parquet:"profile_kind,optional"`
	// Unique is true when the program holds exactly one operation with this
	// method, so the prompt can say "the cutBlind operation". A program with
	// several says "a cutBlind operation", because the expression names the
	// method, not one operation. A CadQuery profile label is always indefinite.
	Unique bool `json:"unique" parquet:"unique"`
}

// ClueCheck is a tagged union of clue checks.
type ClueCheck struct {
	Property      *PropertyCheck      `json:"property"       parquet:"property,optional"`
	Categorical   *CategoricalCheck   `json:"categorical"    parquet:"categorical,optional"`
	Relation      *RelationCheck      `json:"relation"       parquet:"relation,optional"`
	AngleRelation *AngleRelationCheck `json:"angle_relation" parquet:"angle_relation,optional"`
	Comparison    *ComparisonCheck    `json:"comparison"     parquet:"comparison,optional"`
	Aggregation   *AggregationCheck   `json:"aggregation"    parquet:"aggregation,optional"`
	Provenance    *ProvenanceCheck    `json:"provenance"     parquet:"provenance,optional"`
}

// ClueResult is the evaluation state of one clue.
type ClueResult struct {
	BeforeCount       int                `json:"before_count"        parquet:"before_count"`
	AfterCount        int                `json:"after_count"         parquet:"after_count"`
	BoundEntities     []uuid.UUID        `json:"bound_entities"      parquet:"bound_entities"`
	ClueReductionForm *ClueReductionForm `json:"clue_reduction_form" parquet:"clue_reduction_form,optional"`
	EvidenceRefs      []EvidenceRef      `json:"evidence_refs"       parquet:"evidence_refs"`
}

// TaskClue is one typed predicate.
type TaskClue struct {
	ClueID   string     `json:"clue_id"   parquet:"clue_id"`
	Order    int        `json:"order"     parquet:"order"`
	ClueType ClueType   `json:"clue_type" parquet:"clue_type"`
	Subject  BindingRef `json:"subject"   parquet:"subject"`
	Check    ClueCheck  `json:"check"     parquet:"check"`
	Result   ClueResult `json:"result"    parquet:"result"`
}

// ClueReductionFormEntry is one cadQueryProfile entry.
type ClueReductionFormEntry struct {
	ClueType          ClueType           `json:"clue_type"            parquet:"clue_type"`
	ClueReductionForm *ClueReductionForm `json:"clue_reduction_form"  parquet:"clue_reduction_form,optional"`
}

// EntityAnswer is the identity answer's entity group: the CAD graph entity and
// its entity type. It is audit identity, not the answer: an identity answer is
// the multiple-choice label, and the option text is the description 04 renders
// from the entry's typed facts (b-answer-semantics.md, DS-REQ-44).
type EntityAnswer struct {
	EntityKey  uuid.UUID          `json:"node_id"    parquet:"node_id"`
	EntityType CADGraphEntityType `json:"node_type"  parquet:"node_type"`
}

// AnswerValue is a tagged union; exactly one group matches ValueKind.
type AnswerValue struct {
	ValueKind   string        `json:"kind"         parquet:"kind"`
	Label       *string       `json:"label"        parquet:"label,optional"`
	NumberText  *string       `json:"number_text"  parquet:"number_text,optional"`
	Integer     *int64        `json:"integer"      parquet:"integer,optional"`
	Boolean     *bool         `json:"boolean"      parquet:"boolean,optional"`
	Point       *Point3D      `json:"point"        parquet:"point,optional"`
	BoundingBox *BoundingBox  `json:"bounding_box" parquet:"bounding_box,optional"`
	Structured  *string       `json:"structured"   parquet:"structured,optional"`
	Entity      *EntityAnswer `json:"entity"       parquet:"entity,optional"`
}

// AnswerTolerance is answer scoring, not a measurement tolerance.
type AnswerTolerance struct {
	ValueKind ToleranceKind `json:"kind"       parquet:"kind"`
	ValueText *string       `json:"value_text" parquet:"value_text,optional"`
	Unit      *string       `json:"unit"       parquet:"unit,optional"`
}

// AnswerParameter is the question parameter for position, membership, topology
// change, or a face-axis angle. A position carries the point kind, never the
// coordinates, so the question does not render the answer.
type AnswerParameter struct {
	ValueKind   string   `json:"kind"        parquet:"kind"`
	Point       *Point3D `json:"point"       parquet:"point,optional"`
	Category    *string  `json:"category"    parquet:"category,optional"`
	PointKind   *string  `json:"point_kind"  parquet:"point_kind,optional"`
	Axis        *string  `json:"axis"        parquet:"axis,optional"`
	Measurement *string  `json:"measurement" parquet:"measurement,optional"`
	Direction   *string  `json:"direction"   parquet:"direction,optional"`
}

// AnswerEquivalentEntry is one remaining candidate and its answer.
type AnswerEquivalentEntry struct {
	Subject string      `json:"subject" parquet:"subject"`
	Answer  AnswerValue `json:"answer"  parquet:"answer"`
}

// AnswerPointProbe is the membership probe evidence.
type AnswerPointProbe struct {
	Point                 Point3D `json:"point"                   parquet:"point"`
	Location              string  `json:"location"                parquet:"location"`
	DistanceToFaceSurface string  `json:"distance_to_face_surface" parquet:"distance_to_face_surface"`
	Classifier            string  `json:"classifier"              parquet:"classifier"`
	Margin                string  `json:"margin"                  parquet:"margin"`
}

// AnswerEvidence is the definition's full answer evidence.
type AnswerEvidence struct {
	EvidenceKind        EvidenceKind            `json:"evidence_kind"         parquet:"evidence_kind"`
	EvidenceRule        string                  `json:"evidence_rule"         parquet:"evidence_rule"`
	EvidenceRefs        []EvidenceRef           `json:"evidence_refs"         parquet:"evidence_refs"`
	AnswerEquivalentSet []AnswerEquivalentEntry `json:"answer_equivalent_set" parquet:"answer_equivalent_set"`
	PointProbe          *AnswerPointProbe       `json:"point_probe"           parquet:"point_probe,optional"`
}

// ChoiceFact is one typed fact a choice description is rendered from. The
// groups are the typed checks a clue uses; a raw identifier or free text is not
// a choice fact (b-answer-semantics.md).
type ChoiceFact struct {
	ValueKind     string              `json:"kind"          parquet:"kind"`
	Categorical   *CategoricalCheck   `json:"categorical"   parquet:"categorical,optional"`
	Measurement   *PropertyCheck      `json:"measurement"   parquet:"measurement,optional"`
	Comparison    *ComparisonCheck    `json:"comparison"    parquet:"comparison,optional"`
	Relation      *RelationCheck      `json:"relation"      parquet:"relation,optional"`
	AngleRelation *AngleRelationCheck `json:"angle_relation" parquet:"angle_relation,optional"`
	Provenance    *ProvenanceCheck    `json:"provenance"    parquet:"provenance,optional"`
}

// ChoicePoolEntry is one labeled multiple-choice option.
type ChoicePoolEntry struct {
	Label               string       `json:"label"                parquet:"label"`
	Candidate           AnswerValue  `json:"candidate"            parquet:"candidate"`
	SubjectEntityKey    *uuid.UUID   `json:"node_id"              parquet:"node_id,optional"`
	DescriptionPoint    *Point3D     `json:"description_point"    parquet:"description_point,optional"`
	DistinguishingFacts []ChoiceFact `json:"distinguishing_facts" parquet:"distinguishing_facts"`
	ErrorMode           *string      `json:"error_mode"           parquet:"error_mode,optional"`
}

// ValidityCheck is one validity rule outcome.
type ValidityCheck struct {
	Name    string `json:"name"    parquet:"name"`
	Outcome string `json:"outcome" parquet:"outcome"`
	Detail  string `json:"detail"  parquet:"detail"`
}

// ValidityRecord is the typed validity evidence.
type ValidityRecord struct {
	Checks               []ValidityCheck `json:"checks"                 parquet:"checks"`
	AnswerEquivalentSize int             `json:"answer_equivalent_size" parquet:"answer_equivalent_size"`
	SameAnswerHolds      bool            `json:"same_answer_holds"      parquet:"same_answer_holds"`
}

// Provenance records the inputs a definition hash depends on.
type Provenance struct {
	RuntimeExtractionSHA256 string `json:"runtime_extraction_sha256" parquet:"runtime_extraction_sha256"`
	GraphIdentitySHA256     string `json:"graph_identity_sha256"     parquet:"graph_identity_sha256"`
	ConstructorVersion      string `json:"constructor_version"       parquet:"constructor_version"`
	ConstructionSeed        int64  `json:"construction_seed"         parquet:"construction_seed"`
	PlanVersion             int    `json:"plan_version"              parquet:"plan_version"`
	BalancePolicyVersion    int    `json:"balance_policy_version"    parquet:"balance_policy_version"`
}

// NamedReferenceSet is one declared set a multi-step reference binds. It is not
// the task target: its declaration condition and its set clues narrow the set,
// and later clues or the answer read it by label (task-structure.md section 2.2).
// DeclaredCount is the set's size after the declaration condition and before any
// set clue; the renderer takes the declaration's determiner from it, because it
// has no graph to count the members (DS-ADR-26).
type NamedReferenceSet struct {
	Label         string         `json:"label"          parquet:"label"`
	Category      TargetCategory `json:"category"       parquet:"category"`
	StateScope    StateScope     `json:"state_scope"    parquet:"state_scope"`
	Declaration   BindingRef     `json:"declaration"    parquet:"declaration"`
	DeclaredCount int            `json:"declared_count" parquet:"declared_count"`
	ClueIDs       []string       `json:"clue_ids"       parquet:"clue_ids"`
}

// TaskDefinition is the persisted, answer-bearing construction record.
type TaskDefinition struct {
	TaskID                   string                   `json:"task_id"                       parquet:"task_id"`
	DefinitionSHA256         string                   `json:"definition_sha256"             parquet:"definition_sha256"`
	AnswerSHA256             string                   `json:"answer_sha256"                 parquet:"answer_sha256"`
	ProgramID                string                   `json:"program_id"                    parquet:"program_id"`
	ProgramSHA256            string                   `json:"program_sha256"                parquet:"program_sha256"`
	CadevolveProgramFamilyID string                   `json:"cadevolve_program_family_id"   parquet:"cadevolve_program_family_id"`
	Split                    Split                    `json:"split"                         parquet:"split"`
	Subset                   Subset                   `json:"subset"                        parquet:"subset"`
	GraphSchemaVersion       string                   `json:"graph_schema_version"          parquet:"graph_schema_version"`
	DefinitionSchemaVersion  string                   `json:"definition_schema_version"     parquet:"definition_schema_version"`
	StateScope               StateScope               `json:"state_scope"                   parquet:"state_scope"`
	StateOperation           *OperationRef            `json:"state_operation"               parquet:"state_operation,optional"`
	PossibleAnswerCount      int                      `json:"possible_answer_count"         parquet:"possible_answer_count"`
	TargetCategory           TargetCategory           `json:"target_category"               parquet:"target_category"`
	TargetBinding            TargetBinding            `json:"target_binding"                parquet:"target_binding"`
	ReferenceSets            []NamedReferenceSet      `json:"reference_sets"                parquet:"reference_sets"`
	TaskClues                []TaskClue               `json:"task_clues"                    parquet:"task_clues"`
	ClueReductionFormProfile []ClueReductionFormEntry `json:"clue_reduction_form_profile"    parquet:"clue_reduction_form_profile"`
	AnswerMeaning            AnswerMeaning            `json:"answer_meaning"                parquet:"answer_meaning"`
	TaskAnswerStep           int                      `json:"task_answer_step"              parquet:"task_answer_step"`
	ReferenceClueID          *string                  `json:"reference_clue_id"             parquet:"reference_clue_id,optional"`
	ReferenceSetLabel        *string                  `json:"reference_set_label"           parquet:"reference_set_label,optional"`
	AnswerParameter          *AnswerParameter         `json:"answer_parameter"              parquet:"answer_parameter,optional"`
	NativeAnswerFormat       AnswerFormat             `json:"native_answer_format"          parquet:"native_answer_format"`
	AnswerFormat             AnswerFormat             `json:"answer_format"                 parquet:"answer_format"`
	GoldAnswer               AnswerValue              `json:"gold_answer"                   parquet:"gold_answer"`
	Tolerance                *AnswerTolerance         `json:"tolerance"                     parquet:"tolerance,optional"`
	ScoringRule              ScoringRule              `json:"scoring_rule"                  parquet:"scoring_rule"`
	AnswerSchemaVersion      string                   `json:"answer_schema_version"          parquet:"answer_schema_version"`
	AnswerEvidence           AnswerEvidence           `json:"answer_evidence"               parquet:"answer_evidence"`
	ChoicePool               []ChoicePoolEntry        `json:"choice_pool"                   parquet:"choice_pool"`
	TaskClueStepCount        int                      `json:"task_clue_step_count"          parquet:"task_clue_step_count"`
	TaskReasoningStepCount   int                      `json:"task_reasoning_step_count"      parquet:"task_reasoning_step_count"`
	GeometryRequired         bool                     `json:"geometry_required"             parquet:"geometry_required"`
	ValidityRecord           ValidityRecord           `json:"validity_record"               parquet:"validity_record"`
	Provenance               Provenance               `json:"provenance"                    parquet:"provenance"`
}
