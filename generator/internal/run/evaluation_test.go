package run

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/evaluation"
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func evaluationReleaseRow(taskID, prompt, numberText string) iocontracts.ReleaseRow {
	toleranceText := "0.005"
	return iocontracts.ReleaseRow{
		TaskID:              taskID,
		Split:               iocontracts.SplitTest,
		Prompt:              prompt,
		PromptSHA256:        string(shared.SHA256Bytes([]byte(prompt))),
		AnswerFormat:        iocontracts.FormatNumber,
		AnswerMeaning:       iocontracts.AnswerVolume,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "number", NumberText: &numberText},
		Tolerance:           &iocontracts.AnswerTolerance{ValueKind: iocontracts.ToleranceAbsolute, ValueText: &toleranceText},
		ScoringRule:         iocontracts.ScoringNumericTolerance,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func TestEvalCLI(t *testing.T) {
	directory := t.TempDir()
	releasePath := filepath.Join(directory, "release.parquet")
	table := iocontracts.ReleaseTable{
		evaluationReleaseRow("cadqatask:gold", "prompt one", "25.13"),
		evaluationReleaseRow("cadqatask:near", "prompt two", "25.13"),
	}
	if err := shared.WriteParquetAtomic(releasePath, shared.ArtifactIdentity{
		Name:          "test.release",
		SchemaVersion: "v1",
		Inputs:        map[string]string{"test": "1"},
	}, table); err != nil {
		t.Fatalf("write release: %v", err)
	}
	responsesPath := filepath.Join(directory, "responses.jsonl")
	responses := `{"task_id": "cadqatask:gold", "response": "{\"answer\": 25.13}"}` + "\n" +
		`{"task_id": "cadqatask:near", "response": "{\"answer\": 25.14}"}` + "\n"
	if err := os.WriteFile(responsesPath, []byte(responses), 0o644); err != nil {
		t.Fatalf("write responses: %v", err)
	}

	outputPath := filepath.Join(directory, "grades.parquet")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), []string{
		"eval", "grade",
		"--release", releasePath,
		"--responses", responsesPath,
		"--out", outputPath,
	}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit code = %d (stderr: %s)", code, stderr.String())
	}
	var summary evaluation.GradeSummary
	if err := json.Unmarshal(stdout.Bytes(), &summary); err != nil {
		t.Fatalf("decode summary %q: %v", stdout.String(), err)
	}
	if summary.Total != 2 || summary.Correct != 1 || summary.Incorrect != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	grades, err := shared.ReadParquet[evaluation.GradeRow](outputPath)
	if err != nil {
		t.Fatalf("read grades: %v", err)
	}
	if len(grades) != 2 {
		t.Fatalf("grade rows = %d, want 2", len(grades))
	}

	promptOnlyPath := filepath.Join(directory, "prompt-only.parquet")
	stdout.Reset()
	stderr.Reset()
	code = Main(context.Background(), []string{
		"eval", "prompt-only",
		"--release", releasePath,
		"--out", promptOnlyPath,
	}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("prompt-only exit code = %d (stderr: %s)", code, stderr.String())
	}
	view, err := shared.ReadParquet[evaluation.PromptOnlyRow](promptOnlyPath)
	if err != nil {
		t.Fatalf("read prompt-only view: %v", err)
	}
	if len(view) != 2 || view[0].Prompt == "" {
		t.Fatalf("prompt-only rows = %+v", view)
	}
}

func TestEvalCLIRequiresFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), []string{"eval", "grade"}, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("--release")) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}
