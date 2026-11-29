package construct_task_definitions

import (
	"os"
	"path/filepath"
	"testing"
)

// The golden-record file shape is defined in
// docs/dataset/implementation/pipeline/testing/golden/README.md. The structs
// decode with DisallowUnknownFields, so a misspelled or extra key fails.
type goldenRecord struct {
	SchemaVersion int                `json:"schema_version"`
	GoldenID      string             `json:"golden_id"`
	Construction  goldenConstruction `json:"construction"`
	Program       goldenProgram      `json:"program"`
	Task          goldenTask         `json:"task"`
	Clues         []goldenClue       `json:"clues"`
	Answer        goldenAnswer       `json:"answer"`
}

type goldenConstruction struct {
	ConstructorVersion      string `json:"constructor_version"`
	ConstructionSeed        int64  `json:"construction_seed"`
	DefinitionSchemaVersion string `json:"definition_schema_version"`
	GraphSchemaVersion      string `json:"graph_schema_version"`
}

type goldenProgram struct {
	ProgramID     string `json:"program_id"`
	ProgramSHA256 string `json:"program_sha256"`
	Text          string `json:"text"`
}

type goldenTask struct {
	TargetCategory         string `json:"target_category"`
	StateScope             string `json:"state_scope"`
	PossibleAnswerCount    int    `json:"possible_answer_count"`
	TaskReasoningStepCount int    `json:"task_reasoning_step_count"`
	AnswerMeaning          string `json:"answer_meaning"`
	NativeAnswerFormat     string `json:"native_answer_format"`
	AnswerFormat           string `json:"answer_format"`
	GeometryRequired       bool   `json:"geometry_required"`
}

type goldenClue struct {
	Order             int           `json:"order"`
	ClueType          string        `json:"clue_type"`
	ClueReductionForm *string       `json:"clue_reduction_form"`
	Statement         string        `json:"statement"`
	Subject           goldenSubject `json:"subject"`
	Check             goldenCheck   `json:"check"`
	Narrows           goldenNarrows `json:"narrows"`
}

type goldenSubject struct {
	SubjectKind string `json:"kind"`
}

type goldenCheck struct {
	PredicateKind string            `json:"predicate_kind"`
	RelationShape string            `json:"relation_shape"`
	RelationType  string            `json:"relation_type"`
	Direction     string            `json:"direction"`
	Object        *goldenDescriptor `json:"object"`
	PropertyShape string            `json:"property_shape"`
	Measurement   string            `json:"measurement"`
	Comparator    string            `json:"comparator"`
	Threshold     *string           `json:"threshold"`
	Axis          *string           `json:"axis"`
	Feature       string            `json:"feature"`
	Value         string            `json:"value"`
	RangeMinimum  *string           `json:"range_min"`
	RangeMaximum  *string           `json:"range_max"`
}

type goldenDescriptor struct {
	Category string            `json:"category"`
	Filters  map[string]string `json:"filters"`
}

type goldenNarrows struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

type goldenAnswer struct {
	GoldAnswer          string           `json:"gold_answer"`
	Choices             []goldenChoice   `json:"choices"`
	Tolerance           *goldenTolerance `json:"tolerance"`
	ScoringRule         string           `json:"scoring_rule"`
	AnswerSchemaVersion string           `json:"answer_schema_version"`
	AnswerEvidence      goldenEvidence   `json:"answer_evidence"`
}

// goldenChoice is one option of a multiple-choice pool. A numeric pool carries
// canonical decimal text. An identity pool names the option entity in subject,
// because the option description is rendered text and belongs to the 04 render
// test (golden/README.md §3.5).
type goldenChoice struct {
	Label     string            `json:"label"`
	Candidate *string           `json:"candidate,omitempty"`
	Subject   *goldenDescriptor `json:"subject,omitempty"`
}

type goldenTolerance struct {
	ToleranceKind string `json:"kind"`
	ValueText     string `json:"value_text"`
	Unit          string `json:"unit"`
}

type goldenEvidence struct {
	EvidenceKind        string                  `json:"evidence_kind"`
	EvidenceRule        string                  `json:"evidence_rule"`
	EvidenceRefs        []goldenEvidenceRef     `json:"evidence_refs"`
	AnswerEquivalentSet []goldenEquivalentEntry `json:"answer_equivalent_set"`
	PointProbe          *goldenPointProbe       `json:"point_probe"`
}

type goldenEvidenceRef struct {
	ReferenceKind string            `json:"kind"`
	Subject       goldenDescriptor  `json:"subject"`
	Object        *goldenDescriptor `json:"object"`
	Measurement   string            `json:"measurement"`
}

type goldenEquivalentEntry struct {
	Subject goldenDescriptor `json:"subject"`
	Answer  *string          `json:"answer"`
}

type goldenPointProbe struct {
	Point    map[string]string `json:"point"`
	Location string            `json:"location"`
}

// repositoryRoot walks up from the test's working directory to the repository
// root (the directory holding pyproject.toml and generator/go.mod).
func repositoryRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "pyproject.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("repository root not found")
		}
		dir = parent
	}
}
