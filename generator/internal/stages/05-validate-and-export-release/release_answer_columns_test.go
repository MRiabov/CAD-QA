package validate_and_export_release

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/evaluation"
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestAnswerColumnsAreTheGraderInputs pins the answer-column review: the typed
// answer columns survive a Parquet round trip, and the grader scores the same
// row's gold answer as correct and a near miss as incorrect. A second answer
// representation, or a column the writer drops, breaks this test.
func TestAnswerColumnsAreTheGraderInputs(t *testing.T) {
	tolerance := iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: stringPointer("0.01"),
	}
	number := baseRow("number-task", 2)
	number.AnswerFormat = iocontracts.FormatNumber
	number.AnswerMeaning = iocontracts.AnswerArea
	number.GoldAnswer = iocontracts.AnswerValue{ValueKind: "number", NumberText: stringPointer("12.5")}
	number.Tolerance = &tolerance
	number.ScoringRule = iocontracts.ScoringNumericTolerance
	number.AnswerSchemaVersion = "cadqa-answer-v1"
	number.AnswerSHA256 = "answer-hash"
	number.AnswerEvidence = iocontracts.ReleaseAnswerEvidence{
		EvidenceKind:           iocontracts.EvidenceMeasured,
		EvidenceRule:           "measurement:area@face",
		AnswerEquivalentCount:  1,
		AnswerEquivalentAnswer: number.GoldAnswer,
	}

	choice := baseRow("choice-task", 1)
	choice.AnswerFormat = iocontracts.FormatMultipleChoice
	choice.AnswerMeaning = iocontracts.AnswerIdentity
	choice.Choices = []iocontracts.ReleaseChoice{
		{Label: "A", Candidate: "face-1"},
		{Label: "B", Candidate: "face-2"},
		{Label: "C", Candidate: "face-3"},
		{Label: "D", Candidate: "face-4"},
		{Label: "E", Candidate: "face-5"},
	}
	choice.GoldAnswer = iocontracts.AnswerValue{ValueKind: "label", Label: stringPointer("B")}
	choice.ScoringRule = iocontracts.ScoringExact
	choice.AnswerSchemaVersion = "cadqa-answer-v1"
	choice.AnswerSHA256 = "choice-hash"
	choice.AnswerEvidence = iocontracts.ReleaseAnswerEvidence{
		EvidenceKind:           iocontracts.EvidenceDerived,
		EvidenceRule:           "identity",
		AnswerEquivalentCount:  1,
		AnswerEquivalentAnswer: iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
	}

	table := iocontracts.ReleaseTable{number, choice}
	path := filepath.Join(t.TempDir(), "release.parquet")
	if err := shared.WriteParquetPart(path, table, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem05ValidateAndExportRelease,
		SchemaVersion:    "cadqa-release-v2",
		GeneratorVersion: "cadqa-generator/test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write release table: %v", err)
	}
	read, err := shared.ReadParquet[iocontracts.ReleaseRow](path)
	if err != nil {
		t.Fatalf("read release table: %v", err)
	}
	if len(read) != 2 {
		t.Fatalf("read rows = %d, want 2", len(read))
	}
	gotNumber := read[0]
	if gotNumber.AnswerFormat != iocontracts.FormatNumber || gotNumber.AnswerMeaning != iocontracts.AnswerArea {
		t.Fatalf("number answer columns = %s/%s", gotNumber.AnswerFormat, gotNumber.AnswerMeaning)
	}
	if gotNumber.GoldAnswer.NumberText == nil || *gotNumber.GoldAnswer.NumberText != "12.5" {
		t.Fatalf("gold_answer = %+v", gotNumber.GoldAnswer)
	}
	if gotNumber.Tolerance == nil || gotNumber.Tolerance.ValueText == nil || *gotNumber.Tolerance.ValueText != "0.01" {
		t.Fatalf("tolerance = %+v", gotNumber.Tolerance)
	}
	if gotNumber.ScoringRule != iocontracts.ScoringNumericTolerance || gotNumber.AnswerSHA256 != "answer-hash" {
		t.Fatalf("scoring rule or answer hash changed: %+v", gotNumber)
	}
	if gotNumber.AnswerEvidence.EvidenceKind != iocontracts.EvidenceMeasured ||
		gotNumber.AnswerEvidence.AnswerEquivalentCount != 1 {
		t.Fatalf("answer_evidence = %+v", gotNumber.AnswerEvidence)
	}
	gotChoice := read[1]
	if len(gotChoice.Choices) != 5 || gotChoice.Choices[1].Candidate != "face-2" {
		t.Fatalf("choices = %+v", gotChoice.Choices)
	}
	if gotChoice.GoldAnswer.Label == nil || *gotChoice.GoldAnswer.Label != "B" {
		t.Fatalf("gold label = %+v", gotChoice.GoldAnswer)
	}

	result, err := evaluation.Grade(read, []evaluation.ResponseRow{
		{TaskID: "number-task", Response: `{"answer": 12.505}`},
		{TaskID: "choice-task", Response: `{"answer": "B"}`},
	})
	if err != nil {
		t.Fatalf("grade: %v", err)
	}
	for _, row := range result.Rows {
		if row.Status != evaluation.GradeCorrect {
			t.Fatalf("task %s status = %s, want correct", row.TaskID, row.Status)
		}
	}

	nearMiss, err := evaluation.Grade(read, []evaluation.ResponseRow{
		{TaskID: "number-task", Response: `{"answer": 12.6}`},
		{TaskID: "choice-task", Response: `{"answer": "A"}`},
	})
	if err != nil {
		t.Fatalf("grade near miss: %v", err)
	}
	for _, row := range nearMiss.Rows {
		if row.Status != evaluation.GradeIncorrect {
			t.Fatalf("task %s status = %s, want incorrect", row.TaskID, row.Status)
		}
	}
}
