# 03 task generation — typed models

> Owning pipeline stages: `03a`, `03b`, `03c`, `03d` (Go).
> Contracts: [`../../../03-task-generation.md`](../../03-task-generation.md),
> [`../../../03-task-generation/03a-allocate-task-quotas/README.md`](../../03-task-generation/03a-allocate-task-quotas/README.md),
> [`../../../03-task-generation/03b-construct-task-definitions/README.md`](../../03-task-generation/03b-construct-task-definitions/README.md),
> [`../../../03-task-generation/03c-resolve-deficits.md`](../../03-task-generation/03c-resolve-deficits.md),
> [`../../../03-task-generation/03d-select-release-tasks.md`](../../03-task-generation/03d-select-release-tasks.md).

## Shared enums

```go
type Split string

const (
	SplitTrain      Split = "train"
	SplitValidation Split = "validation"
	SplitTest       Split = "test"
)

type Subset string

const (
	SubsetWarmup Subset = "warmup"
	SubsetMain   Subset = "main"
)

type QuotaDimension string

const (
	DimensionTargetCategory  QuotaDimension = "target_category"
	DimensionClueType        QuotaDimension = "clue_type"
	DimensionClueReductionForm QuotaDimension = "clue_reduction_form"
	DimensionAnswerMeaning   QuotaDimension = "answer_meaning"
	DimensionAnswerFormat    QuotaDimension = "answer_format"
)

type QuotaPriority string

const (
	PriorityCoverage QuotaPriority = "coverage"
	PriorityBalance  QuotaPriority = "balance"
	PriorityVolume   QuotaPriority = "volume"
)

type ExpansionTier string

const (
	ExpansionTierC  ExpansionTier = "C"
	ExpansionTierCP ExpansionTier = "C+P"
)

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

type AllocationDetail string

const (
	DetailCoverageInfeasible       AllocationDetail = "coverage_infeasible"
	DetailAnswerMeaningInfeasible  AllocationDetail = "answer_meaning_infeasible"
	DetailClueCoverageInfeasible   AllocationDetail = "clue_coverage_infeasible"
	DetailIdentityQuotaInfeasible  AllocationDetail = "identity_quota_infeasible"
	DetailCapConflict              AllocationDetail = "cap_conflict"
	DetailSplitCapacityShort       AllocationDetail = "split_capacity_short"
	DetailQuotaTargetUnassigned    AllocationDetail = "quota_target_unassigned"
	DetailQuotaTargetInfeasible    AllocationDetail = "quota_target_infeasible"
	DetailProgramFloorShort        AllocationDetail = "program_floor_short"
	DetailAttemptGate              AllocationDetail = "attempt_gate"
	DetailSearchBudget             AllocationDetail = "search_budget"
	DetailAnswerCandidatesExhausted AllocationDetail = "answer_candidates_exhausted"
	DetailNoCover                  AllocationDetail = "no_cover"
)

type TargetCategory string

const (
	TargetCadQueryProgram        TargetCategory = "cadquery_program"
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

type ClueType string

const (
	ClueProperty   ClueType = "property"
	ClueRelation   ClueType = "relation"
	ClueComparison ClueType = "comparison"
	ClueAggregation ClueType = "aggregation"
	ClueProvenance ClueType = "provenance"
)

type ClueReductionForm string

const (
	ReductionFiltered              ClueReductionForm = "filtered"
	ReductionSelectedInEarlierClue ClueReductionForm = "selected_in_earlier_clue"
	ReductionAggregated            ClueReductionForm = "aggregated"
	ReductionCrossState            ClueReductionForm = "cross_state"
)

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

type ScoringRule string

const (
	ScoringExact           ScoringRule = "exact"
	ScoringNumericTolerance ScoringRule = "numeric_tolerance"
	ScoringStructuredExact ScoringRule = "structured_exact"
)

type StateScope string

const (
	StateScopeFinal        StateScope = "final"
	StateScopeIntermediate StateScope = "intermediate"
)

// OperationRef names the operation that produced an intermediate state.
type OperationRef struct {
	OperationKind string `parquet:"operation_kind"`
	Method        string `parquet:"method"`
	Order         int64  `parquet:"order"`
	ProgramLine   int64  `parquet:"source_line"`
}

type ProgramRequestMode string

const (
	RequestExtend ProgramRequestMode = "extend"
	RequestTarget ProgramRequestMode = "target"
)
```

## 03a — census, plan, and profile

```go
type ProgramCapabilityCensus struct {
	TargetCategories           []TargetCategory                  `parquet:"target_categories"`
	ClueConstructors           []ClueConstructor                 `parquet:"clue_constructors"`
	ClueReductionForms           map[ClueType][]ClueReductionForm    `parquet:"clue_reduction_forms"`
	Measurements               map[string][]string               `parquet:"measurements"`
	AnswerMeanings             []AnswerMeaning                   `parquet:"answer_meanings"`
	MaxTaskReasoningStepCount  []TaskStepBound                   `parquet:"max_task_reasoning_step_count"`
	EntityCounts               map[TargetCategory]int            `parquet:"entity_counts"`
	StatesWithPointProbe       int                               `parquet:"states_with_point_probe"`
}

type TaskStepBound struct {
	TargetCategory TargetCategory `parquet:"target_category"`
	AnswerMeaning  AnswerMeaning  `parquet:"answer_meaning"`
	MaxSteps       int            `parquet:"max_steps"`
}

type ClueConstructor struct {
	ClueType      ClueType    `parquet:"clue_type"`
	RelationType  *string     `parquet:"relation_type"` // null for an angle relation
	Measurement   *string     `parquet:"measurement"`
}

type ProgramCapabilityProfile struct { // Parquet
	ProgramSHA256                       string         `parquet:"program_sha256"`
	GraphIdentitySHA256                 string         `parquet:"graph_identity_sha256"`
	ConstructorVersion                  string         `parquet:"constructor_version"`
	TargetCategory                      TargetCategory `parquet:"target_category"`
	AnswerMeaning                       AnswerMeaning  `parquet:"answer_meaning"`
	MeasuredMaxTaskReasoningStepCount   int            `parquet:"measured_max_task_reasoning_step_count"`
	ProbeStatus                         ProbeStatus    `parquet:"probe_status"`
	AttemptCount                        int            `parquet:"attempt_count"`
	AcceptedCount                       int            `parquet:"accepted_count"`
	ProbeSuccessRate                    float64        `parquet:"probe_success_rate"`
	ExpectedAttempts                    int            `parquet:"expected_attempts"`
}

type FamilyProfile struct {
	CadevolveProgramFamilyID   string                          `parquet:"cadevolve_program_family_id"`
	ProgramCount               int                             `parquet:"program_count"`
	Split                      *Split                          `parquet:"split"`
	TargetCategories           []TargetCategory                `parquet:"target_categories"`
	ClueConstructors           []ClueConstructor               `parquet:"clue_constructors"`
	ClueReductionForms           map[ClueType][]ClueReductionForm  `parquet:"clue_reduction_forms"`
	Measurements               map[string][]string             `parquet:"measurements"`
	AnswerMeanings             []AnswerMeaning                 `parquet:"answer_meanings"`
	AnswerFormats              []AnswerFormat                  `parquet:"answer_formats"`
	MaxTaskReasoningStepCount  []TaskStepBound                 `parquet:"max_task_reasoning_step_count"`
	StatesWithPointProbe       int                             `parquet:"states_with_point_probe"`
	EntityCounts               map[TargetCategory]int          `parquet:"entity_counts"`
	FamilyCapacity             int                             `parquet:"family_capacity"`
}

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

type ClueQuota struct {
	Split                  Split     `parquet:"split"`
	TaskReasoningStepCount int       `parquet:"task_reasoning_step_count"`
	ClueType               ClueType  `parquet:"clue_type"`
	Minimum                int       `parquet:"minimum"`
	ReleaseTargetCount     int       `parquet:"release_target_count"`
	ReleaseMaximum         int       `parquet:"release_maximum"`
	CandidateTargetCount   int       `parquet:"candidate_target_count"`
	CandidateMaximum       int       `parquet:"candidate_maximum"`
}

type FamilyAssignment struct {
	CadevolveProgramFamilyID string `parquet:"cadevolve_program_family_id"`
	Split                    Split  `parquet:"split"`
	ProgramCount             int    `parquet:"program_count"`
	FamilyCapacity           int    `parquet:"family_capacity"`
}

type ProgramCensusEntry struct {
	ProgramSHA256 string                   `parquet:"program_sha256"`
	GraphIdentitySHA256 string             `parquet:"graph_identity_sha256"`
	Census        ProgramCapabilityCensus  `parquet:"census"`
}

type TaskQuotaPlan struct { // Parquet
	PlanVersion                    int                              `parquet:"plan_version"`
	ParentPlanVersion              *int                             `parquet:"parent_plan_version"`
	Seed                           int64                            `parquet:"seed"`
	BalancePolicyVersion           int                              `parquet:"balance_policy_version"`
	BalancePolicySHA256            string                           `parquet:"balance_policy_sha256"`
	ScopeConstantsSHA256           string                           `parquet:"scope_constants_sha256"`
	SupportSchemaVersion           string                           `parquet:"support_schema_version"`
	SupportTableSHA256             string                           `parquet:"support_table_sha256"`
	ReleaseTaskCount               int                              `parquet:"release_task_count"`
	CandidateTaskTarget            int                              `parquet:"candidate_task_target"`
	CandidateOversampling          float64                          `parquet:"candidate_oversampling"`
	ReleaseStepQuotas              map[Split]map[int]int            `parquet:"release_step_quotas"`
	CandidateStepQuotas            map[Split]map[int]int            `parquet:"candidate_step_quotas"`
	QuotaTargets                   []QuotaTarget                    `parquet:"quota_targets"`
	ClueQuotas                     []ClueQuota                      `parquet:"clue_quotas"`
	ReleaseClueOccurrences         map[Split]map[int]int            `parquet:"release_clue_occurrences"`
	CandidateClueOccurrences       map[Split]map[int]int            `parquet:"candidate_clue_occurrences"`
	ProgramCensus                  []ProgramCensusEntry             `parquet:"program_census"`
	FamilyProfiles                 map[string]FamilyProfile         `parquet:"family_profiles"`
	FamilyAssignment               map[string]FamilyAssignment      `parquet:"family_assignment"`
	ExpansionTier                  ExpansionTier                    `parquet:"expansion_tier"`
	ExpansionRounds                int                              `parquet:"expansion_rounds"`
	ExpansionGrowthSharePerRound   float64                          `parquet:"expansion_growth_share_per_round"`
	MaxTaskReasoningStepCount      int                              `parquet:"max_task_reasoning_step_count"` // highest planned step: 5 for a 1-5 plan, up to 10 with the 6-10 tail
	Subset                         map[int]Subset                   `parquet:"subset"`
}
```

## 03a/03b/03c — TargetLedger

```go
type TargetLedger struct { // JSON
	PlanVersion       int               `json:"plan_version"`
	UpdateSequence    int64             `json:"update_sequence"`
	ExpansionRound    int               `json:"expansion_round"`
	PlanContentSHA256 string            `json:"plan_content_sha256"`
	FillComplete      bool              `json:"fill_complete"`
	AttemptsSpent     int               `json:"attempts_spent"`
	ExpansionsSpent   int               `json:"expansions_spent"`
	Reassignments     map[string]int    `json:"reassignments"`
	ProgramAttempts   map[string]int    `json:"program_attempts"`
	ProgramProbes     map[string]int    `json:"program_probes"`
	Entries           []TargetRow       `json:"rows"`
	Decisions         []DeficitDecision `json:"decisions"`
}

type TargetRow struct {
	PipelineStage            PipelineStageStem  `json:"pipeline_stage"`
	QuotaTarget              QuotaTargetRef     `json:"quota_target"`
	CadevolveProgramFamilyID *string            `json:"cadevolve_program_family_id"`
	AcceptedCount            int                `json:"accepted_count"`
	RejectedCount            int                `json:"rejected_count"`
	RemainingCount           int                `json:"remaining_count"`
	DeficitClass             *DeficitClass      `json:"deficit_class"`
	AllocationDetail         *AllocationDetail  `json:"allocation_detail"`
	RejectionCounts          map[string]int     `json:"rejection_counts"`
	AttemptCount             int                `json:"attempt_count"`
}

type QuotaTargetRef struct {
	Split                  Split          `json:"split"`
	TaskReasoningStepCount int            `json:"task_reasoning_step_count"`
	QuotaDimension         QuotaDimension `json:"quota_dimension"`
	DimensionValue         string         `json:"dimension_value"`
}

// ProgramFloorTarget is the synthetic target for a pool below usable_floor.
var ProgramFloorTarget = QuotaTargetRef{SplitTrain, 0, DimensionTargetCategory, "pool"}
```

`TargetRow` carries the live counts and the decision; the immutable target
fields live in `TaskQuotaPlan.QuotaTargets`, keyed by `QuotaTargetRef`. `03b`
replaces its own construction and probe rows and keeps the `03a` allocation
rows, so a pool-floor row survives the next construction pass. `DeficitClass` is
owned by `03c`; `03b` records it directly when it knows it. `AllocationDetail`
is owned by `03a`. A task contributes to several quota targets, so accepted
counts are independent and are never summed across dimensions. `03b` replaces
`rows` and keeps `decisions` and `expansion_round`; `03c` writes one decision
for every row at its plan version, replacing an earlier decision set for that
same version and incrementing `update_sequence`. `expansion_round` is the
controller loop's resume point: a program request increments it, and a round at
or beyond the plan's `expansion_rounds` records accepted misses. `reassignments`
counts the fast-loop changes already tried per quota target, so a capacity
deficit that a reassignment did not fill escalates to the slow loop instead of
repeating. The ledger is the only artifact the controller writes. The measured
`ProgramCapabilityProfile` is a separate Parquet table, not a ledger field.

## 03b — TaskDefinition

```go
type TaskDefinition struct { // Parquet
	TaskID                     string                    `parquet:"task_id"`
	DefinitionSHA256           string                    `parquet:"definition_sha256"`
	AnswerSHA256               string                    `parquet:"answer_sha256"`
	ProgramID                  string                    `parquet:"program_id"`
	ProgramSHA256              string                    `parquet:"program_sha256"`
	CadevolveProgramFamilyID   string                    `parquet:"cadevolve_program_family_id"`
	Split                      Split                     `parquet:"split"`
	Subset                     Subset                    `parquet:"subset"`
	GraphSchemaVersion         string                    `parquet:"graph_schema_version"`
	DefinitionSchemaVersion    string                    `parquet:"definition_schema_version"`
	StateScope                 StateScope                `parquet:"state_scope"`
	StateOperation             *OperationRef             `parquet:"state_operation,optional"` // the operation an intermediate state follows; null for final
	PossibleAnswerCount        int                       `parquet:"possible_answer_count"`
	TargetCategory             TargetCategory            `parquet:"target_category"`
	TargetBinding              TargetBinding             `parquet:"target_binding"`
	TaskClues                  []TaskClue                `parquet:"task_clues"`
	ClueReductionFormProfile     []ClueReductionFormEntry    `parquet:"clue_reduction_form_profile"`
	AnswerMeaning              AnswerMeaning             `parquet:"answer_meaning"`
	TaskAnswerStep             int                       `parquet:"task_answer_step"`
	AnswerParameter            *AnswerParameter          `parquet:"answer_parameter"`
	ReferenceClueID            *string                   `parquet:"reference_clue_id"` // the clue whose bound set a pair answer reads; null otherwise
	NativeAnswerFormat         AnswerFormat              `parquet:"native_answer_format"`
	AnswerFormat               AnswerFormat              `parquet:"answer_format"`
	GoldAnswer                 AnswerValue               `parquet:"gold_answer"`
	Tolerance                  *AnswerTolerance          `parquet:"tolerance"`
	ScoringRule                ScoringRule               `parquet:"scoring_rule"`
	AnswerSchemaVersion        string                    `parquet:"answer_schema_version"`
	AnswerEvidence             AnswerEvidence            `parquet:"answer_evidence"`
	ChoicePool                 []ChoicePoolEntry         `parquet:"choice_pool"`
	TaskClueStepCount          int                       `parquet:"task_clue_step_count"`
	TaskReasoningStepCount     int                       `parquet:"task_reasoning_step_count"`
	GeometryRequired           bool                      `parquet:"geometry_required"`
	ValidityRecord             ValidityRecord            `parquet:"validity_record"`
	Provenance                 Provenance                `parquet:"provenance"`
}

type TargetBinding struct { // exactly one group is non-null, matching Kind
	Kind            string      `parquet:"kind"` // "entity" | "measurement"
	NodeID          *uuid.UUID  `parquet:"node_id"`
	MeasurementName *string     `parquet:"measurement_name"`
	RegionSign      *RegionSign `parquet:"region_sign"` // region target: added or removed
}

type TaskClue struct {
	ClueID  string       `parquet:"clue_id"`
	Order   int          `parquet:"order"`
	ClueType ClueType    `parquet:"clue_type"`
	Subject BindingRef   `parquet:"subject"`
	Check   ClueCheck    `parquet:"check"`
	Result  ClueResult   `parquet:"result"`
}

type BindingRef struct { // exactly one group is non-null, matching Kind
	Kind              string          `parquet:"kind"` // "target" | "earlier_clue" | "filtered" | "literal"
	ClueReductionForm *string         `parquet:"clue_reduction_form"` // filtered | selected_in_earlier_clue | aggregated | cross_state
	ClueID            *string         `parquet:"clue_id"`             // earlier_clue: the clue whose set this reads
	Category          *string         `parquet:"category"`            // filtered: the graph entity category the class is drawn from
	RegionSign        *RegionSign     `parquet:"region_sign"`         // filtered region: added or removed material
	FaceSurfaceKind   *string         `parquet:"face_surface_kind"`   // filtered: a FaceSurfaceKind value
	Position          *string         `parquet:"position"`            // filtered: a frame extreme, min_x … max_z
	Axis              *string         `parquet:"axis"`                // filtered: the program axis a direction condition names
	Predicate         *PropertyCheck  `parquet:"predicate"`           // filtered: the measured-value condition, when the phrase states one
	Aggregation       *AggregationCheck `parquet:"aggregation"`       // aggregated: the extreme or rank that reduces the set
	StateScope        *string         `parquet:"state_scope"`         // cross_state: the state pair the set is read in
	MeasurementName   *string         `parquet:"measurement_name"`    // target: the measured property the answer reads
	Literal           *string         `parquet:"literal"`             // literal: a value, not an entity set
}

type ClueCheck struct { // exactly one group is non-null; Property/Categorical and Relation/AngleRelation are the two shapes of their clue type
	Property      *PropertyCheck      `parquet:"property"`
	Categorical   *CategoricalCheck   `parquet:"categorical"`
	Relation      *RelationCheck      `parquet:"relation"`
	AngleRelation *AngleRelationCheck `parquet:"angle_relation"`
	Comparison    *ComparisonCheck    `parquet:"comparison"`
	Aggregation   *AggregationCheck   `parquet:"aggregation"`
	Provenance    *ProvenanceCheck    `parquet:"provenance"`
}

type PropertyCheck struct {
	Measurement string     `parquet:"measurement"`
	Comparator  string     `parquet:"comparator"`
	Threshold   *string    `parquet:"threshold"`
	Range       *ValueRange `parquet:"range"`
}

type CategoricalCheck struct {
	Feature string `parquet:"feature"` // "face_surface_kind" | "position"
	Value   string `parquet:"value"`
}

type ValueRange struct {
	Minimum string `parquet:"minimum"`
	Maximum string `parquet:"maximum"`
}

type RelationCheck struct {
	RelationType string      `parquet:"relation_type"`
	Direction    string      `parquet:"direction"` // "object_to_subject" | "subject_to_object"
	Object       BindingRef  `parquet:"object"`
}

type AngleRelationCheck struct {
	Measurement string     `parquet:"measurement"` // "angle"
	Comparator  string     `parquet:"comparator"`
	Threshold   string     `parquet:"threshold"`
	Object      BindingRef `parquet:"object"`
}

type ComparisonCheck struct {
	Measurement string     `parquet:"measurement"`
	Comparator  string     `parquet:"comparator"`
	Reference   BindingRef `parquet:"reference"`
}

type AggregationCheck struct {
	Scope           string     `parquet:"scope"`
	AggregationKind string     `parquet:"aggregation_kind"`
	Measurement     string     `parquet:"measurement"`
	Rank            *int       `parquet:"rank"`
	Extreme         *string    `parquet:"extreme"`
}

type ProvenanceCheck struct { // exactly one group is non-null
	Kind            string                      `parquet:"kind"` // "operation" | "cadquery_profile"
	Operation       *OperationProvenance        `parquet:"operation"`
	CadQueryProfile *CadQueryProfileProvenance  `parquet:"profile"`
}

// OperationProvenance names a program operation by its expression, not its graph ID.
type OperationProvenance struct {
	Method        string `parquet:"method"`
	OperationKind string `parquet:"operation_kind"`
	Order         int64  `parquet:"order"`
	ProgramLine   int64  `parquet:"program_line"`
}

// CadQueryProfileProvenance names a sketch profile by its expression, not its graph ID.
type CadQueryProfileProvenance struct {
	CadQueryProfileKind CadQueryProfileKind `parquet:"profile_kind"`
	Order               int64               `parquet:"order"`
	ProgramLine         int64               `parquet:"program_line"`
}

type ClueResult struct {
	BeforeCount     int                `parquet:"before_count"`
	AfterCount      int                `parquet:"after_count"`
	BoundEntities   []uuid.UUID        `parquet:"bound_entities"`
	ClueReductionForm *ClueReductionForm   `parquet:"clue_reduction_form"`
	EvidenceRefs    []EvidenceRef      `parquet:"evidence_refs"`
}

type ClueReductionFormEntry struct {
	ClueType        ClueType         `parquet:"clue_type"`
	ClueReductionForm *ClueReductionForm `parquet:"clue_reduction_form"`
}
```

```go
type AnswerValue struct { // exactly one group is non-null, matching Kind
	Kind         string      `parquet:"kind"` // label | number | integer | boolean | point | bounding_box | structured | entity
	Label        *string     `parquet:"label"`
	NumberText   *string     `parquet:"number_text"`
	Integer      *int64      `parquet:"integer"`
	Boolean      *bool       `parquet:"boolean"`
	Point        *Point3D    `parquet:"point"`
	BoundingBox  *BoundingBox `parquet:"bounding_box"`
	Structured   *string     `parquet:"structured"`
	Entity       *EntityAnswerValue `parquet:"entity"`
}

// EntityAnswerValue is an identity candidate's audit identity: the entity
// itself, not its label. It carries no text; the option description is rendered
// by 04 from the entry's typed facts.
type EntityAnswerValue struct {
	NodeID     uuid.UUID          `parquet:"node_id"`
	EntityType CADGraphEntityType `parquet:"node_type"`
}

type AnswerTolerance struct { // answer scoring, not a measurement tolerance
	Kind      ToleranceKind `parquet:"kind"`
	ValueText *string       `parquet:"value_text"`
	Unit      *string       `parquet:"unit"`
}

type AnswerParameter struct { // exactly one group is non-null, matching Kind
	Kind          string                 `parquet:"kind"` // "point" | "category" | "position_point"
	Point         *Point3D               `parquet:"point"`
	Category      *string                `parquet:"category"`
	PositionPoint *PositionPointParameter `parquet:"position_point"`
}

// PositionPointParameter names the declared point a Position answer reports.
type PositionPointParameter struct {
	PointKind PositionPointKind `parquet:"point_kind"`
}

type PositionPointKind string

const (
	PointFaceCentroid        PositionPointKind = "face_centroid"
	PointEdgeCentroid        PositionPointKind = "edge_centroid"
	PointVertexPoint         PositionPointKind = "vertex_point"
	PointRegionCentroid      PositionPointKind = "region_centroid"
	PointSolidStateCentroid  PositionPointKind = "solid_state_centroid"
)

type AnswerEvidence struct {
	EvidenceKind           EvidenceKind            `parquet:"evidence_kind"`
	EvidenceRule           string                  `parquet:"evidence_rule"`
	EvidenceRefs           []EvidenceRef           `parquet:"evidence_refs"`
	AnswerEquivalentSet    []AnswerEquivalentEntry `parquet:"answer_equivalent_set"`
	PointProbe             *AnswerPointProbe       `parquet:"point_probe"`
}

type AnswerEquivalentEntry struct {
	Subject string      `parquet:"subject"`
	Answer  AnswerValue `parquet:"answer"`
}

type AnswerPointProbe struct {
	Point            Point3D `parquet:"point"`
	Location         string  `parquet:"location"` // "inside" | "outside"
	DistanceToFaceSurface string `parquet:"distance_to_face_surface"`
	Classifier       string  `parquet:"classifier"`
	Margin           string  `parquet:"margin"`
}

type ChoicePoolEntry struct {
	Label               string          `parquet:"label"` // A..G
	Candidate           AnswerValue     `parquet:"candidate"`
	SubjectEntityKey    *uuid.UUID      `parquet:"subject_entity_key"` // the entity the candidate describes; null for a scalar target
	DescriptionPoint    *Point3D        `parquet:"description_point"` // identity: the candidate's centroid; null otherwise
	DistinguishingFacts []ChoiceFact    `parquet:"distinguishing_facts"` // non-identity: the typed facts the description renders from
	ErrorMode           *string         `parquet:"error_mode"`
}

// ChoiceFact is one typed graph fact a choice description is rendered from.
type ChoiceFact struct { // exactly one group is non-null, matching Kind
	Kind        string             `parquet:"kind"` // categorical | measurement | relation | provenance
	Categorical *CategoricalCheck  `parquet:"categorical"`
	Measurement *PropertyCheck     `parquet:"measurement"`
	Relation    *RelationCheck     `parquet:"relation"`
	Provenance  *ProvenanceCheck   `parquet:"provenance"`
}

type ValidityRecord struct {
	Checks                 []ValidityCheck `parquet:"checks"`
	AnswerEquivalentSize   int             `parquet:"answer_equivalent_size"`
	SameAnswerHolds        bool            `parquet:"same_answer_holds"`
}

type ValidityCheck struct {
	Name    string `parquet:"name"`
	Outcome string `parquet:"outcome"` // "pass" | "fail"
	Detail  string `parquet:"detail"`
}

type Provenance struct {
	RuntimeExtractionSHA256 string `parquet:"runtime_extraction_sha256"`
	GraphIdentitySHA256     string `parquet:"graph_identity_sha256"`
	ConstructorVersion      string `parquet:"constructor_version"`
	ConstructionSeed        int64  `parquet:"construction_seed"`
	PlanVersion             int    `parquet:"plan_version"`
	BalancePolicyVersion    int    `parquet:"balance_policy_version"`
}
```

The validity check names are the closed set in
[`../../../03-task-generation/03b-construct-task-definitions/a-construction.md`](../../03-task-generation/03b-construct-task-definitions/a-construction.md#validity):
`clue_satisfied`, `clue_narrows`, `clue_necessary`, `predicate_margin`,
`answer_equivalence`, `scalar_target_agrees`, `single_gold_answer`,
`target_binding_unambiguous`, `family_and_split_present`,
`split_matches_assignment`, `subset_matches_step_count`,
`answer_evidence_present`, `choice_pool_valid`, `geometry_required_recorded`,
`definition_unique`, and the P2 `near_miss_valid`.

## 03c — control records

```go
type QuotaCapability struct {
	Dimension QuotaDimension `json:"quota_dimension"`
	Value     string         `json:"dimension_value"`
}

type ReassignmentKind string

const (
	ReassignmentAddFamilyCapacity  ReassignmentKind = "add_family_capacity"
	ReassignmentRelaxTarget        ReassignmentKind = "relax_target"
	ReassignmentRaiseRequestAttempts ReassignmentKind = "raise_request_attempts"
	ReassignmentNoChange           ReassignmentKind = "no_change"
)

type ReassignmentChange struct {
	ChangeKind               ReassignmentKind `json:"kind"` // the closed set above
	CadevolveProgramFamilyID string           `json:"cadevolve_program_family_id"`
	TaskReasoningStepCount   int              `json:"task_reasoning_step_count"`
	Count                    int              `json:"count"` // capacity, target count, or attempt budget
}

type ProgramReassignmentRequest struct { // JSON control record
	QuotaTarget             QuotaTargetRef     `json:"quota_target"`
	CurrentFamilyAssignment FamilyAssignment  `json:"current_family_assignment"`
	AcceptedCounts          map[string]int     `json:"accepted_counts"`
	RemainingCounts         map[string]int     `json:"remaining_counts"`
	UnassignedFamilies      []string           `json:"unassigned_families"`
	UnusedCapacity          map[string]int     `json:"unused_capacity"`
	RequestedChange         ReassignmentChange `json:"requested_change"`
	RetryBudget             int                `json:"retry_budget"`
	PlanVersion             int                `json:"plan_version"`
}

type ProgramRequest struct { // JSON control record
	QuotaTarget            QuotaTargetRef    `json:"quota_target"`
	MissingCapability      QuotaCapability   `json:"missing_capability"`
	AcceptedCounts         map[string]int    `json:"accepted_counts"`
	RemainingCounts        map[string]int    `json:"remaining_counts"`
	FeatureTags            []FeatureTag      `json:"feature_tags"`
	Collections            []string          `json:"collections"`
	FamilyConstraints      []string          `json:"family_constraints"`
	Mode                   ProgramRequestMode `json:"mode"`
	RequestedProgramCount  int               `json:"requested_program_count"`
	MaxGraphBuildBudget    int               `json:"max_graph_build_budget"`
	Reason                 string            `json:"reason"`
	PlanVersion            int               `json:"plan_version"`
}

type AcceptedMiss struct { // JSON control record
	QuotaTarget    QuotaTargetRef `json:"quota_target"`
	RemainingCount int            `json:"remaining_count"`
	Reason         string         `json:"reason"`
	Owner          string         `json:"owner"`
	PlanVersion    int            `json:"plan_version"`
}

type DeficitDecisionKind string

const (
	DecisionReassignment  DeficitDecisionKind = "program_reassignment_request"
	DecisionProgramRequest DeficitDecisionKind = "program_request"
	DecisionAcceptedMiss  DeficitDecisionKind = "accepted_miss"
	DecisionNoRequest     DeficitDecisionKind = "no_request"
)

type DeficitDecision struct {
	DecisionKind    DeficitDecisionKind         `json:"kind"`
	QuotaTarget     QuotaTargetRef              `json:"quota_target"`
	DeficitClass    DeficitClass                `json:"deficit_class"`
	RemainingCount  int                         `json:"remaining_count"`
	Reassignment    *ProgramReassignmentRequest `json:"reassignment,omitempty"`
	ProgramRequest  *ProgramRequest             `json:"program_request,omitempty"`
	Miss            *AcceptedMiss               `json:"miss,omitempty"`
	Note            string                      `json:"note,omitempty"`
}
```

`ProgramRequest` is answered by `01b` with a `ProgramSelectionDelta`; the
request itself is not a selection artifact. Every decision is appended to the
`TargetLedger` the controller read, so the request, the accepted miss, and the
no-request ruling are all recorded with their plan version.

`RemainingCount` is the row's remaining count when the decision was made, and a
settled ruling (`accepted_miss` or `no_request`) applies only while the row has
not gained demand. The scheduler does not schedule a row whose remaining count
is at or below a settled ruling's, so a resume, a rerun, or a plan revision that
keeps the same target does not retry a deficit the controller already settled. A
ruling is dropped when the row's remaining count grows (a top-up, a revised
target, or a deleted definition part) or when replaying the committed
definitions finds fewer accepted rows behind it than the ledger recorded.

`AcceptedCounts`, `RemainingCounts`, `UnusedCapacity`, and the ledger's
`Reassignments` use the canonical target key
`split|task_reasoning_step_count|quota_dimension|dimension_value`.
`RejectionCounts` is keyed by the rejection reason.

## 03d — ReleaseSelection

```go
type ReleaseSelection struct { // JSON
	PlanVersion       int               `json:"plan_version"`
	ReleaseSeed       int64             `json:"release_seed"`
	PolicySHA256      string            `json:"policy_sha256"`
	TargetLedgerSHA256 string           `json:"target_ledger_sha256"`
	Scope             string            `json:"scope"`
	SelectedTaskIDs   []string          `json:"selected_task_ids"`
	UnselectedTaskIDs []string          `json:"unselected_task_ids"`
	RepairSwaps       int               `json:"repair_swaps"`
	Outcomes          []SelectionOutcome `json:"outcomes"`
}

type SelectionDisposition string

const (
	SelectionMet         SelectionDisposition = "met"
	SelectionUnderfilled SelectionDisposition = "underfilled"
	SelectionInfeasible  SelectionDisposition = "infeasible"
	SelectionKnownMiss   SelectionDisposition = "known_miss"
)

type SelectionOutcome struct {
	QuotaTarget        QuotaTargetRef       `json:"quota_target"`
	ReleaseTargetCount int                  `json:"release_target_count"`
	ReleaseMaximum     int                  `json:"release_maximum"`
	SelectedCount      int                  `json:"selected_count"`
	Disposition        SelectionDisposition `json:"disposition"`
	Detail             string               `json:"detail,omitempty"`
}
```

The selection record names the selected task IDs, the unselected candidates,
and the number of one-for-one repair swaps. `RepairSwaps` is zero when the
passes left no clue-row soft violation. `infeasible` is emitted only by the
shared release-check evaluator; a satisfiable shortfall is a proposed
`known_miss` that the owner accepts. The record is written before `04` renders
the selected definitions.
