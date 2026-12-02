package construct_task_definitions

// Oracle record shapes (schema_version 3).

// The checked-in oracle record shape (schema_version 3).
type taskOracleRecord struct {
	SchemaVersion int                      `json:"schema_version"`
	OracleKind    string                   `json:"oracle_kind"`
	Slug          string                   `json:"slug"`
	Verification  taskOracleVerification   `json:"verification"`
	Environment   taskOracleEnvironment    `json:"environment"`
	Program       taskOracleProgram        `json:"program"`
	Task          taskOracleTask           `json:"task"`
	Clues         []taskOracleClue         `json:"clues"`
	ReferenceSets []taskOracleReferenceSet `json:"reference_sets"`
	Answer        taskOracleAnswer         `json:"answer"`
	GoldQuery     taskOracleGoldQuery      `json:"gold_query"`
	Covers        taskOracleCovers         `json:"covers"`
	Excluded      []taskOracleExclusion    `json:"excluded"`
	Notes         []string                 `json:"notes"`
	// ShortcutResistance is the hand-authored R-5 verdict. It is decoded so a
	// P1 record is schema-checked, but construction does not read it.
	ShortcutResistance map[string]any `json:"shortcut_resistance"`
}

// taskOracleReferenceSet is one declared named reference set (P1-W7).
type taskOracleReferenceSet struct {
	Label         string `json:"label"`
	Category      string `json:"category"`
	StateScope    string `json:"state_scope"`
	Statement     string `json:"statement"`
	Declaration   any    `json:"declaration"`
	DeclaredCount int    `json:"declared_count"`
	ClueOrders    []int  `json:"clue_orders"`
}

type taskOracleVerification struct {
	Status     string `json:"status"`
	VerifiedBy string `json:"verified_by"`
	VerifiedAt string `json:"verified_at"`
	Rationale  string `json:"rationale"`
	GoldQuery  struct {
		Status    string `json:"status"`
		Stdout    string `json:"stdout"`
		CheckedAt string `json:"checked_at"`
	} `json:"gold_query"`
	Rejection *taskOracleRejection `json:"rejection"`
}

// A refuted record stays proposed; the rejection names the blocking reason.
type taskOracleRejection struct {
	Reason     string `json:"reason"`
	RejectedBy string `json:"rejected_by"`
	RejectedAt string `json:"rejected_at"`
}

type taskOracleEnvironment struct {
	CadQueryVersion   string `json:"cadquery_version"`
	OCPVersion        string `json:"ocp_version"`
	PythonVersion     string `json:"python_version"`
	OracleToolVersion string `json:"oracle_tool_version"`
}

type taskOracleProgram struct {
	ProgramID string `json:"program_id"`
	SHA256    string `json:"program_sha256"`
	Text      string `json:"text"`
}

type taskOracleTask struct {
	TargetCategory         string                `json:"target_category"`
	Question               string                `json:"question"`
	StateScope             string                `json:"state_scope"`
	StateOperation         *taskOracleDescriptor `json:"state_operation"`
	ConventionNote         string                `json:"convention_note"`
	PossibleAnswerCount    int                   `json:"possible_answer_count"`
	TaskReasoningStepCount int                   `json:"task_reasoning_step_count"`
	AnswerMeaning          string                `json:"answer_meaning"`
	NativeAnswerFormat     string                `json:"native_answer_format"`
	AnswerFormat           string                `json:"answer_format"`
	GeometryRequired       bool                  `json:"geometry_required"`
	Uniqueness             string                `json:"uniqueness"`
}

type taskOracleClue struct {
	Order             int                `json:"order"`
	ClueType          string             `json:"clue_type"`
	ClueReductionForm *string            `json:"clue_reduction_form"`
	Statement         string             `json:"statement"`
	Subject           *taskOracleSubject `json:"subject"`
	Check             taskOracleCheck    `json:"check"`
	Narrows           taskOracleNarrows  `json:"narrows"`
}

// taskOracleSubject names the clue subject. A target-subject clue omits it; a
// P1-W7 set clue carries {"subject_kind":"reference_set","label":"R1"}.
type taskOracleSubject struct {
	SubjectKind string `json:"subject_kind"`
	Label       string `json:"label"`
}

type taskOracleNarrows struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

type taskOracleCheck struct {
	PredicateKind   string                `json:"predicate_kind"`
	PropertyShape   string                `json:"property_shape"`
	Measurement     string                `json:"measurement"`
	Comparator      string                `json:"comparator"`
	Threshold       *string               `json:"threshold"`
	RangeMin        *string               `json:"range_min"`
	RangeMax        *string               `json:"range_max"`
	Axis            *string               `json:"axis"`
	Feature         string                `json:"feature"`
	Value           string                `json:"value"`
	RelationShape   string                `json:"relation_shape"`
	RelationType    string                `json:"relation_type"`
	Direction       string                `json:"direction"`
	Object          *taskOracleDescriptor `json:"object"`
	Reference       *taskOracleDescriptor `json:"reference"`
	Operation       *taskOracleDescriptor `json:"operation"`
	CadQueryProfile *taskOracleDescriptor `json:"cadquery_profile"`
	Scope           string                `json:"scope"`
	AggregationKind string                `json:"aggregation_kind"`
	Extreme         *string               `json:"extreme"`
	Rank            *int                  `json:"rank"`
}

type taskOracleDescriptor struct {
	Category string            `json:"category"`
	Filters  map[string]string `json:"filters"`
}

type taskOracleAnswer struct {
	ValueKind           string                      `json:"value_kind"`
	Value               any                         `json:"value"`
	Unit                *string                     `json:"unit"`
	Tolerance           *taskOracleTolerance        `json:"tolerance"`
	ScoringRule         string                      `json:"scoring_rule"`
	Parameter           map[string]any              `json:"parameter"`
	PointProbe          map[string]any              `json:"point_probe"`
	EvidenceKind        string                      `json:"evidence_kind"`
	EvidenceRule        string                      `json:"evidence_rule"`
	EvidenceRefs        []taskOracleEvidenceRef     `json:"evidence_refs"`
	AnswerEquivalentSet []taskOracleEquivalentEntry `json:"answer_equivalent_set"`
}

type taskOracleTolerance struct {
	ToleranceKind string `json:"tolerance_kind"`
	ValueText     string `json:"value_text"`
}

type taskOracleEvidenceRef struct {
	ReferenceKind string                `json:"reference_kind"`
	Subject       taskOracleDescriptor  `json:"subject"`
	Object        *taskOracleDescriptor `json:"object"`
	Measurement   *string               `json:"measurement"`
}

type taskOracleEquivalentEntry struct {
	Subject taskOracleDescriptor `json:"subject"`
	Value   any                  `json:"value"`
}

type taskOracleGoldQuery struct {
	Language       string `json:"language"`
	Code           string `json:"code"`
	ExpectedStdout string `json:"expected_stdout"`
	SHA256         string `json:"sha256"`
}

type taskOracleCovers struct {
	TargetCategory         string   `json:"target_category"`
	ClueTypes              []string `json:"clue_types"`
	ClueReductionForms     []string `json:"clue_reduction_forms"`
	AnswerMeaning          string   `json:"answer_meaning"`
	AnswerFormat           string   `json:"answer_format"`
	TaskReasoningStepCount int      `json:"task_reasoning_step_count"`
}

type taskOracleExclusion struct {
	ExclusionKind string  `json:"exclusion_kind"`
	Reason        string  `json:"reason"`
	LocalID       *string `json:"local_id"`
}
