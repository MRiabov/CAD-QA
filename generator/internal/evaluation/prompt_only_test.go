package evaluation

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func releaseRowWithPrompt(prompt string) iocontracts.ReleaseRow {
	row := numberRow("25.13", "0.005")
	row.Prompt = prompt
	row.PromptSHA256 = string(shared.SHA256Bytes([]byte(prompt)))
	row.Split = iocontracts.SplitTest
	row.AnswerMeaning = iocontracts.AnswerVolume
	return row
}

func TestPromptOnlyViewOmitsAnswers(t *testing.T) {
	row := releaseRowWithPrompt("Write a CadQuery program.\nWhat is the volume?")
	view, err := PromptOnlyView(iocontracts.ReleaseTable{row})
	if err != nil {
		t.Fatalf("PromptOnlyView: %v", err)
	}
	if len(view) != 1 {
		t.Fatalf("view rows = %d, want 1", len(view))
	}
	if view[0].TaskID != row.TaskID ||
		view[0].Prompt != row.Prompt ||
		view[0].PromptSHA256 != row.PromptSHA256 ||
		view[0].AnswerFormat != row.AnswerFormat ||
		view[0].AnswerMeaning != row.AnswerMeaning ||
		view[0].Split != row.Split {
		t.Fatalf("view row = %+v", view[0])
	}
	if view[0].AnswerSchemaVersion != row.AnswerSchemaVersion {
		t.Fatalf("answer schema version = %q", view[0].AnswerSchemaVersion)
	}
}

func TestPromptOnlyViewRejectsCorruptedPromptHash(t *testing.T) {
	row := releaseRowWithPrompt("prompt")
	row.PromptSHA256 = strings.Repeat("0", 64)
	if _, err := PromptOnlyView(iocontracts.ReleaseTable{row}); err == nil {
		t.Fatal("PromptOnlyView accepted a prompt_sha256 mismatch")
	}
}

func TestWritePromptOnlyViewRoundTrip(t *testing.T) {
	releasePath := filepath.Join(t.TempDir(), "release.parquet")
	row := releaseRowWithPrompt("prompt body")
	if err := shared.WriteParquetAtomic(releasePath, shared.ArtifactIdentity{
		Name:          "test.release",
		SchemaVersion: "v1",
		Inputs:        map[string]string{"test": "1"},
	}, iocontracts.ReleaseTable{row}); err != nil {
		t.Fatalf("write release: %v", err)
	}
	outputPath := filepath.Join(t.TempDir(), "prompt-only.parquet")
	output, err := WritePromptOnlyView(PromptOnlyInput{ReleasePath: releasePath, OutputPath: outputPath})
	if err != nil {
		t.Fatalf("WritePromptOnlyView: %v", err)
	}
	if output.Rows != 1 {
		t.Fatalf("rows = %d, want 1", output.Rows)
	}
	rows, err := shared.ReadParquet[PromptOnlyRow](outputPath)
	if err != nil {
		t.Fatalf("read prompt-only view: %v", err)
	}
	if len(rows) != 1 || rows[0].TaskID != row.TaskID || rows[0].Prompt != row.Prompt {
		t.Fatalf("rows = %+v", rows)
	}
	metadata, err := shared.ReadPartMetadata(outputPath)
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if metadata[shared.ArtifactNameMetadataKey] != "evaluation.prompt_only" {
		t.Fatalf("artifact name = %q", metadata[shared.ArtifactNameMetadataKey])
	}
	if metadata[shared.SchemaVersionMetadataKey] != PromptOnlySchemaVersion {
		t.Fatalf("schema version = %q", metadata[shared.SchemaVersionMetadataKey])
	}
}
