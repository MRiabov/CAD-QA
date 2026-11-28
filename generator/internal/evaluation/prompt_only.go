package evaluation

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// PromptOnlyView projects a release table onto the answer-free serving columns.
// It rejects a row whose prompt_sha256 does not cover the prompt bytes, because
// the view exists to let a harness identify a prompt without re-hashing it.
func PromptOnlyView(table iocontracts.ReleaseTable) ([]PromptOnlyRow, error) {
	rows := make([]PromptOnlyRow, 0, len(table))
	for _, row := range table {
		hash := string(shared.SHA256Bytes([]byte(row.Prompt)))
		if row.PromptSHA256 != hash {
			return nil, fmt.Errorf("task %s prompt_sha256 %q does not match prompt bytes %q", row.TaskID, row.PromptSHA256, hash)
		}
		rows = append(rows, PromptOnlyRow{
			TaskID:              row.TaskID,
			Split:               row.Split,
			Prompt:              row.Prompt,
			PromptSHA256:        row.PromptSHA256,
			AnswerFormat:        row.AnswerFormat,
			AnswerMeaning:       row.AnswerMeaning,
			AnswerSchemaVersion: row.AnswerSchemaVersion,
		})
	}
	return rows, nil
}

// WritePromptOnlyView reads a release table, projects it, and writes
// prompt-only.parquet atomically.
func WritePromptOnlyView(input PromptOnlyInput) (PromptOnlyOutput, error) {
	table, err := shared.ReadParquet[iocontracts.ReleaseRow](input.ReleasePath)
	if err != nil {
		return PromptOnlyOutput{}, err
	}
	rows, err := PromptOnlyView(table)
	if err != nil {
		return PromptOnlyOutput{}, err
	}
	releaseSHA256, err := shared.SHA256File(input.ReleasePath)
	if err != nil {
		return PromptOnlyOutput{}, err
	}
	identity := shared.ArtifactIdentity{
		Name:          "evaluation.prompt_only",
		SchemaVersion: PromptOnlySchemaVersion,
		Inputs: map[string]string{
			"release_table_sha256": string(releaseSHA256),
			"grader_version":       GraderVersion,
		},
	}
	if err := shared.WriteParquetAtomic(input.OutputPath, identity, rows); err != nil {
		return PromptOnlyOutput{}, err
	}
	return PromptOnlyOutput{Path: input.OutputPath, Rows: len(rows)}, nil
}
