package render_prompt_and_choices

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

const (
	renderFirstRevision  = iocontracts.Sha256("1111111111111111111111111111111111111111111111111111111111111111")
	renderSecondRevision = iocontracts.Sha256("2222222222222222222222222222222222222222222222222222222222222222")
)

func TestRenderResumeAppendsARevisionAndSupersedes(t *testing.T) {
	templates, err := shared.LoadPromptTemplates(filepath.Join("..", "..", "..", "config", "prompts.yaml"))
	if err != nil {
		t.Fatalf("load prompts: %v", err)
	}
	parts := t.TempDir()
	definition := renderDefinition("12.5")
	input := Input{
		Definitions:            []iocontracts.TaskDefinition{definition},
		ProgramText:            map[string]string{definition.ProgramSHA256: "import cadquery as cq\nBox(10, 10, 10)\n"},
		Templates:              templates,
		ReleaseSeed:            7,
		PartsDirectory:         parts,
		ShardCount:             1,
		Jobs:                   1,
		ArtifactIdentitySHA256: renderFirstRevision,
		GeneratorVersion:       "test",
	}

	first, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	if len(first.PartPaths) != 1 {
		t.Fatalf("first pass wrote %d parts, want 1", len(first.PartPaths))
	}
	committed := committedRenderBytes(t, parts)
	assertRenderUnitSetMetadata(t, parts)

	// A render revision with the same definition and inputs appends nothing.
	input.Sequence = 1
	input.ArtifactIdentitySHA256 = renderSecondRevision
	input.Accepted = acceptedReleaseRows(t, parts)
	second, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if len(second.PartPaths) != 0 {
		t.Fatalf("an unchanged render appended %d parts, want none", len(second.PartPaths))
	}
	assertRenderPartsUnchanged(t, committed)

	// A changed gold answer keeps the task_id and supersedes the row.
	definition = renderDefinition("99")
	input.Definitions = []iocontracts.TaskDefinition{definition}
	third, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("superseding pass: %v", err)
	}
	if len(third.PartPaths) != 1 {
		t.Fatalf("superseding pass wrote %d parts, want 1", len(third.PartPaths))
	}
	assertRenderPartsUnchanged(t, committed)
	rows := readRenderRows(t, third.PartPaths[0])
	if len(rows) != 1 || rows[0].GoldAnswer.NumberText == nil || *rows[0].GoldAnswer.NumberText != "99" {
		t.Fatalf("the superseding part does not carry the changed answer")
	}
}

func TestRenderIdentityChangesWithTheDefinition(t *testing.T) {
	first, err := RowIdentity(iocontracts.ReleaseRow{TaskID: "cadqatask:a", PromptSHA256: "p", AnswerSHA256: "a"})
	if err != nil {
		t.Fatalf("hash row: %v", err)
	}
	second, err := RowIdentity(iocontracts.ReleaseRow{TaskID: "cadqatask:a", PromptSHA256: "p", AnswerSHA256: "b"})
	if err != nil {
		t.Fatalf("hash changed row: %v", err)
	}
	if first == second {
		t.Fatalf("row identity ignores the answer")
	}
}

func renderDefinition(answer string) iocontracts.TaskDefinition {
	number := answer
	tolerance := iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: ptr("0.05"),
		Unit:      ptr(string(iocontracts.UnitCubicMillimetre)),
	}
	answerValue := iocontracts.AnswerValue{ValueKind: "number", NumberText: &number}
	taskID := "cadqatask:" + answer
	return iocontracts.TaskDefinition{
		TaskID:                 taskID,
		DefinitionSHA256:       "definition-" + answer,
		AnswerSHA256:           "answer-" + answer,
		ProgramID:              "cadqaprog:program",
		ProgramSHA256:          "program",
		Split:                  iocontracts.SplitTrain,
		Subset:                 iocontracts.SubsetWarmup,
		TargetCategory:         iocontracts.TargetSolidState,
		AnswerMeaning:          iocontracts.AnswerVolume,
		AnswerFormat:           iocontracts.FormatNumber,
		NativeAnswerFormat:     iocontracts.FormatNumber,
		GoldAnswer:             answerValue,
		Tolerance:              &tolerance,
		ScoringRule:            iocontracts.ScoringNumericTolerance,
		AnswerSchemaVersion:    "cadqa-answer-v1",
		TaskReasoningStepCount: 1,
		TaskClueStepCount:      0,
		PossibleAnswerCount:    1,
		StateScope:             iocontracts.StateScopeFinal,
		TargetBinding:          iocontracts.TargetBinding{ValueKind: "entity"},
		AnswerEvidence: iocontracts.AnswerEvidence{
			EvidenceKind: iocontracts.EvidenceMeasured,
			EvidenceRule: "kernel_volume",
			AnswerEquivalentSet: []iocontracts.AnswerEquivalentEntry{{
				Subject: "final",
				Answer:  answerValue,
			}},
		},
	}
}

func ptr[T any](value T) *T {
	return &value
}

func acceptedReleaseRows(t *testing.T, partsDirectory string) map[string]string {
	t.Helper()
	accepted := map[string]string{}
	for _, path := range renderPartPaths(t, partsDirectory) {
		for _, row := range readRenderRows(t, path) {
			identity, err := RowIdentity(row)
			if err != nil {
				t.Fatalf("hash row: %v", err)
			}
			accepted[row.TaskID] = string(identity)
		}
	}
	return accepted
}

func committedRenderBytes(t *testing.T, partsDirectory string) map[string][]byte {
	t.Helper()
	committed := map[string][]byte{}
	for _, path := range renderPartPaths(t, partsDirectory) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		committed[path] = data
	}
	return committed
}

func assertRenderPartsUnchanged(t *testing.T, committed map[string][]byte) {
	t.Helper()
	for path, want := range committed {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s changed", path)
		}
	}
}

func assertRenderUnitSetMetadata(t *testing.T, partsDirectory string) {
	t.Helper()
	for _, path := range renderPartPaths(t, partsDirectory) {
		rows := readRenderRows(t, path)
		units := make([]shared.UnitIdentity, 0, len(rows))
		for _, row := range rows {
			identity, err := RowIdentity(row)
			if err != nil {
				t.Fatalf("hash row: %v", err)
			}
			units = append(units, shared.UnitIdentity{Key: row.TaskID, Identity: string(identity)})
		}
		want, err := shared.UnitSetIdentity(units)
		if err != nil {
			t.Fatalf("hash units: %v", err)
		}
		metadata, err := shared.ReadPartMetadata(path)
		if err != nil {
			t.Fatalf("read metadata: %v", err)
		}
		if metadata["cadqa.artifact_identity_sha256"] != string(want) {
			t.Fatalf("%s metadata identity = %s, want the unit set %s", path, metadata["cadqa.artifact_identity_sha256"], want)
		}
	}
}

func renderPartPaths(t *testing.T, partsDirectory string) []string {
	t.Helper()
	entries, err := os.ReadDir(partsDirectory)
	if err != nil {
		t.Fatalf("read parts: %v", err)
	}
	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() {
			paths = append(paths, filepath.Join(partsDirectory, entry.Name()))
		}
	}
	return paths
}

func readRenderRows(t *testing.T, path string) []iocontracts.ReleaseRow {
	t.Helper()
	rows, err := shared.ReadParquet[iocontracts.ReleaseRow](path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return rows
}
