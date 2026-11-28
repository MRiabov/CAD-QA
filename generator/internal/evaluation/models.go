// Package evaluation owns the P0 evaluation material: the answer-free
// prompt-only view of a release table and the deterministic grader.
//
// The LLM model-invocation harness is external (DS-ADR-20). A harness reads the
// prompt-only view, writes one response per task, and calls this package's
// grader through `generator eval grade`. The grader is the release's scoring
// predicate: it parses a submitted answer under its answer format and compares
// it with the gold answer using same_answer, never binary float equality.
//
// The contract is docs/dataset/implementation/evaluation.md.
package evaluation

import "github.com/MRiabov/CAD-QA/generator/internal/iocontracts"

const (
	// PromptOnlySchemaVersion versions the prompt-only Parquet row.
	PromptOnlySchemaVersion = "cadqa-evaluation-prompt-only-v1"
	// GradesSchemaVersion versions the grades Parquet row.
	GradesSchemaVersion = "cadqa-evaluation-grades-v1"
	// GraderVersion identifies the parse and comparison rules. A rule change
	// bumps it, because it changes the artifact identity.
	GraderVersion = "cadqa-grader/0.1.0"
)

// PromptOnlyRow is one answer-free serving row. It is a projection of
// ReleaseRow and never carries an answer column.
type PromptOnlyRow struct {
	TaskID              string                    `parquet:"task_id"`
	Split               iocontracts.Split         `parquet:"split"`
	Prompt              string                    `parquet:"prompt"`
	PromptSHA256        string                    `parquet:"prompt_sha256"`
	AnswerFormat        iocontracts.AnswerFormat  `parquet:"answer_format"`
	AnswerMeaning       iocontracts.AnswerMeaning `parquet:"answer_meaning"`
	AnswerSchemaVersion string                    `parquet:"answer_schema_version"`
}

// ResponseRow is one harness response line: the LLM model's complete final response
// for one task, unparsed.
type ResponseRow struct {
	TaskID   string `json:"task_id"`
	Response string `json:"response"`
}

// GradeStatus is one grading outcome.
type GradeStatus string

const (
	// GradeCorrect means the parsed answer satisfies the gold answer.
	GradeCorrect GradeStatus = "correct"
	// GradeIncorrect means the parsed answer does not satisfy the gold answer.
	GradeIncorrect GradeStatus = "incorrect"
	// GradeUnparseable means the response did not parse under its answer format.
	GradeUnparseable GradeStatus = "unparseable"
	// GradeMissing means the responses file has no row for the task.
	GradeMissing GradeStatus = "missing"
)

// GradeRow is one grades.parquet row.
type GradeRow struct {
	TaskID          string                   `parquet:"task_id"`
	AnswerFormat    iocontracts.AnswerFormat `parquet:"answer_format"`
	Status          GradeStatus              `parquet:"status"`
	Detail          string                   `parquet:"detail"`
	SubmittedAnswer string                   `parquet:"submitted_answer"`
}

// GradeSummary is the CLI's standard-output document.
type GradeSummary struct {
	Total       int    `json:"total"`
	Correct     int    `json:"correct"`
	Incorrect   int    `json:"incorrect"`
	Unparseable int    `json:"unparseable"`
	Missing     int    `json:"missing"`
	Accuracy    string `json:"accuracy"`
	Path        string `json:"path"`
}

// GradeResult is the in-memory grade table and its counts.
type GradeResult struct {
	Rows    []GradeRow
	Summary GradeSummary
}

// PromptOnlyInput is one `eval prompt-only` invocation.
type PromptOnlyInput struct {
	ReleasePath string
	OutputPath  string
}

// PromptOnlyOutput is the result of one prompt-only projection.
type PromptOnlyOutput struct {
	Path string
	Rows int
}

// GradeInput is one `eval grade` invocation.
type GradeInput struct {
	ReleasePath   string
	ResponsesPath string
	OutputPath    string
}

// GradeOutput is the result of one grade pass.
type GradeOutput struct {
	Path    string
	Summary GradeSummary
}
