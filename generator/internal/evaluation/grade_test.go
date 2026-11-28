package evaluation

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

const testTaskID = "cadqatask:test"

func stringPointer(value string) *string { return &value }
func int64Pointer(value int64) *int64    { return &value }
func boolPointer(value bool) *bool       { return &value }

func numberRow(numberText, toleranceText string) iocontracts.ReleaseRow {
	scoring := iocontracts.ScoringNumericTolerance
	tolerance := iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: stringPointer(toleranceText),
	}
	return iocontracts.ReleaseRow{
		TaskID:              testTaskID,
		AnswerFormat:        iocontracts.FormatNumber,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "number", NumberText: stringPointer(numberText)},
		Tolerance:           &tolerance,
		ScoringRule:         scoring,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func multipleChoiceRow(goldLabel string) iocontracts.ReleaseRow {
	choices := []iocontracts.ReleaseChoice{
		{Label: "A", Candidate: "face-1"},
		{Label: "B", Candidate: "face-2"},
		{Label: "C", Candidate: "face-3"},
		{Label: "D", Candidate: "face-4"},
		{Label: "E", Candidate: "face-5"},
	}
	return iocontracts.ReleaseRow{
		TaskID:              testTaskID,
		AnswerFormat:        iocontracts.FormatMultipleChoice,
		Choices:             choices,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "label", Label: stringPointer(goldLabel)},
		ScoringRule:         iocontracts.ScoringExact,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func integerRow(value int64) iocontracts.ReleaseRow {
	return iocontracts.ReleaseRow{
		TaskID:              testTaskID,
		AnswerFormat:        iocontracts.FormatInteger,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "integer", Integer: int64Pointer(value)},
		ScoringRule:         iocontracts.ScoringExact,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func booleanRow(value bool) iocontracts.ReleaseRow {
	return iocontracts.ReleaseRow{
		TaskID:              testTaskID,
		AnswerFormat:        iocontracts.FormatBoolean,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "boolean", Boolean: boolPointer(value)},
		ScoringRule:         iocontracts.ScoringExact,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func coordinateRow(point iocontracts.Point3D, toleranceText string) iocontracts.ReleaseRow {
	tolerance := iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: stringPointer(toleranceText),
	}
	return iocontracts.ReleaseRow{
		TaskID:              testTaskID,
		AnswerFormat:        iocontracts.FormatCoordinate,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "point", Point: &point},
		Tolerance:           &tolerance,
		ScoringRule:         iocontracts.ScoringNumericTolerance,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func boundingBoxRow(box iocontracts.BoundingBox, toleranceText string) iocontracts.ReleaseRow {
	tolerance := iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: stringPointer(toleranceText),
	}
	return iocontracts.ReleaseRow{
		TaskID:              testTaskID,
		AnswerFormat:        iocontracts.FormatBoundingBox,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "bounding_box", BoundingBox: &box},
		Tolerance:           &tolerance,
		ScoringRule:         iocontracts.ScoringNumericTolerance,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func structuredRow(structured string) iocontracts.ReleaseRow {
	return iocontracts.ReleaseRow{
		TaskID:              testTaskID,
		AnswerFormat:        iocontracts.FormatStructured,
		GoldAnswer:          iocontracts.AnswerValue{ValueKind: "structured", Structured: stringPointer(structured)},
		ScoringRule:         iocontracts.ScoringStructuredExact,
		AnswerSchemaVersion: "cadqa-answer-v1",
	}
}

func gradeOne(t *testing.T, row iocontracts.ReleaseRow, response string) GradeRow {
	t.Helper()
	result, err := Grade(iocontracts.ReleaseTable{row}, []ResponseRow{{TaskID: row.TaskID, Response: response}})
	if err != nil {
		t.Fatalf("Grade: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("grade rows = %d, want 1", len(result.Rows))
	}
	return result.Rows[0]
}

func TestGradeScoresGoldAndNearMiss(t *testing.T) {
	row := numberRow("25.13", "0.005")
	gold := gradeOne(t, row, `The final volume is 25.13 cubic millimetres.
{"answer": 25.13}`)
	if gold.Status != GradeCorrect {
		t.Fatalf("gold status = %q (%s), want correct", gold.Status, gold.Detail)
	}
	nearMiss := gradeOne(t, row, `{"answer": 25.14}`)
	if nearMiss.Status != GradeIncorrect {
		t.Fatalf("near-miss status = %q (%s), want incorrect", nearMiss.Status, nearMiss.Detail)
	}
}

func TestGradeFormats(t *testing.T) {
	point := iocontracts.Point3D{X: 1, Y: 2, Z: 3}
	box := iocontracts.BoundingBox{
		Min: iocontracts.Point3D{X: 0, Y: 0, Z: 0},
		Max: iocontracts.Point3D{X: 10, Y: 10, Z: 10},
	}
	cases := []struct {
		name     string
		row      iocontracts.ReleaseRow
		response string
		status   GradeStatus
	}{
		{"multiple choice gold", multipleChoiceRow("B"), `{"answer": "b"}`, GradeCorrect},
		{"multiple choice near miss", multipleChoiceRow("B"), `{"answer": "C"}`, GradeIncorrect},
		{"multiple choice unknown label", multipleChoiceRow("B"), `{"answer": "Z"}`, GradeUnparseable},
		{"number inside tolerance", numberRow("25.13", "0.005"), `{"answer": 25.134}`, GradeCorrect},
		{"number at tolerance", numberRow("25.13", "0.005"), `{"answer": 25.135}`, GradeCorrect},
		{"number outside tolerance", numberRow("25.13", "0.005"), `{"answer": 25.1351}`, GradeIncorrect},
		{"number bare text", numberRow("25.13", "0.005"), `25.13`, GradeCorrect},
		{"number malformed", numberRow("25.13", "0.005"), `{"answer": "twenty-five"}`, GradeUnparseable},
		{"integer", integerRow(3), `{"answer": 3}`, GradeCorrect},
		{"integer string", integerRow(3), `{"answer": "3"}`, GradeCorrect},
		{"integer wrong", integerRow(3), `{"answer": 4}`, GradeIncorrect},
		{"integer fraction", integerRow(3), `{"answer": 3.5}`, GradeUnparseable},
		{"boolean", booleanRow(true), `{"answer": true}`, GradeCorrect},
		{"boolean yes", booleanRow(true), `{"answer": "yes"}`, GradeCorrect},
		{"boolean wrong", booleanRow(true), `{"answer": false}`, GradeIncorrect},
		{"coordinate", coordinateRow(point, "0.005"), `{"answer": [1.001, 2, 3]}`, GradeCorrect},
		{"coordinate near miss", coordinateRow(point, "0.005"), `{"answer": [1.01, 2, 3]}`, GradeIncorrect},
		{"coordinate wrong length", coordinateRow(point, "0.005"), `{"answer": [1, 2]}`, GradeUnparseable},
		{"bounding box", boundingBoxRow(box, "0.005"), `{"answer": {"min": [0, 0, 0], "max": [10, 10, 10]}}`, GradeCorrect},
		{"bounding box near miss", boundingBoxRow(box, "0.005"), `{"answer": {"min": [0, 0, 0], "max": [10, 10, 10.01]}}`, GradeIncorrect},
		{"structured reordered", structuredRow(`{"origin":[0,0,0],"normal":[0,0,1]}`), `{"answer": {"normal": [0, 0, 1.0], "origin": [0, 0, 0]}}`, GradeCorrect},
		{"structured changed", structuredRow(`{"origin":[0,0,0],"normal":[0,0,1]}`), `{"answer": {"origin": [0, 0, 0], "normal": [0, 1, 0]}}`, GradeIncorrect},
		{"unparseable", numberRow("25.13", "0.005"), `I cannot answer that.`, GradeUnparseable},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := gradeOne(t, testCase.row, testCase.response)
			if result.Status != testCase.status {
				t.Fatalf("status = %q (%s), want %q", result.Status, result.Detail, testCase.status)
			}
		})
	}
}

func TestGradeStructuredTolerance(t *testing.T) {
	row := structuredRow(`{"origin":[0,0,0],"normal":[0,0,1]}`)
	row.Tolerance = &iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: stringPointer("0.005"),
	}
	if result := gradeOne(t, row, `{"answer": {"origin": [0.001, 0, 0], "normal": [0, 0, 1]}}`); result.Status != GradeCorrect {
		t.Fatalf("inside structured tolerance: %q (%s)", result.Status, result.Detail)
	}
	if result := gradeOne(t, row, `{"answer": {"origin": [0.01, 0, 0], "normal": [0, 0, 1]}}`); result.Status != GradeIncorrect {
		t.Fatalf("outside structured tolerance: %q (%s)", result.Status, result.Detail)
	}
}

func TestGradeRelativeTolerance(t *testing.T) {
	row := numberRow("100", "0")
	row.Tolerance = &iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceRelative,
		ValueText: stringPointer("0.01"),
	}
	if result := gradeOne(t, row, `{"answer": 100.5}`); result.Status != GradeCorrect {
		t.Fatalf("inside relative tolerance: %q (%s)", result.Status, result.Detail)
	}
	if result := gradeOne(t, row, `{"answer": 101.1}`); result.Status != GradeIncorrect {
		t.Fatalf("outside relative tolerance: %q (%s)", result.Status, result.Detail)
	}
}

func TestGradeMissingAndSummary(t *testing.T) {
	rows := iocontracts.ReleaseTable{numberRow("25.13", "0.005"), multipleChoiceRow("B")}
	rows[1].TaskID = "cadqatask:second"
	result, err := Grade(rows, []ResponseRow{{TaskID: testTaskID, Response: `{"answer": 25.13}`}})
	if err != nil {
		t.Fatalf("Grade: %v", err)
	}
	if len(result.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(result.Rows))
	}
	if result.Rows[0].Status != GradeMissing {
		t.Fatalf("first status = %q, want missing", result.Rows[0].Status)
	}
	if result.Summary.Total != 2 || result.Summary.Correct != 1 || result.Summary.Missing != 1 {
		t.Fatalf("summary = %+v", result.Summary)
	}
	if result.Summary.Accuracy != "0.5000" {
		t.Fatalf("accuracy = %q, want 0.5000", result.Summary.Accuracy)
	}
}

func TestGradeRejectsDefinitionDefects(t *testing.T) {
	missingGoldLabel := multipleChoiceRow("B")
	missingGoldLabel.Choices = missingGoldLabel.Choices[:1]

	answerFormatMismatch := numberRow("25.13", "0.005")
	answerFormatMismatch.GoldAnswer.ValueKind = "label"

	exactWithTolerance := numberRow("25.13", "0.005")
	exactWithTolerance.ScoringRule = iocontracts.ScoringExact

	numericWithoutTolerance := numberRow("25.13", "0.005")
	numericWithoutTolerance.Tolerance = nil

	unknownScoring := numberRow("25.13", "0.005")
	unknownScoring.ScoringRule = "approx"

	for name, row := range map[string]iocontracts.ReleaseRow{
		"gold label absent":     missingGoldLabel,
		"gold kind mismatch":    answerFormatMismatch,
		"exact with tolerance":  exactWithTolerance,
		"numeric without value": numericWithoutTolerance,
		"unknown scoring rule":  unknownScoring,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Grade(iocontracts.ReleaseTable{row}, nil); err == nil {
				t.Fatal("Grade accepted a definition defect")
			}
		})
	}
}

func TestGradeRejectsResponseMismatch(t *testing.T) {
	row := numberRow("25.13", "0.005")
	if _, err := Grade(iocontracts.ReleaseTable{row}, []ResponseRow{
		{TaskID: testTaskID, Response: `{"answer": 25.13}`},
		{TaskID: testTaskID, Response: `{"answer": 25.13}`},
	}); err == nil || !strings.Contains(err.Error(), "repeat") {
		t.Fatalf("duplicate response error = %v", err)
	}
	if _, err := Grade(iocontracts.ReleaseTable{row}, []ResponseRow{
		{TaskID: "cadqatask:unknown", Response: `{"answer": 25.13}`},
	}); err == nil || !strings.Contains(err.Error(), "not in the release") {
		t.Fatalf("unknown response error = %v", err)
	}
}
