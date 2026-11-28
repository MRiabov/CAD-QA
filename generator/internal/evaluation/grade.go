package evaluation

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// comparisonTolerance is one row's scoring tolerance in exact rational form.
type comparisonTolerance struct {
	toleranceKind iocontracts.ToleranceKind
	value         *big.Rat
}

// Grade scores every response against its release row. A task with no response
// is `missing`; a response that does not parse under its format is
// `unparseable`. A duplicate or unknown task id, a duplicate release row, or a
// release-definition defect is an error.
func Grade(table iocontracts.ReleaseTable, responses []ResponseRow) (GradeResult, error) {
	byTask := make(map[string]iocontracts.ReleaseRow, len(table))
	for _, row := range table {
		if err := validateReleaseRow(row); err != nil {
			return GradeResult{}, err
		}
		if _, duplicate := byTask[row.TaskID]; duplicate {
			return GradeResult{}, fmt.Errorf("release table repeats task_id %q", row.TaskID)
		}
		byTask[row.TaskID] = row
	}

	byResponse := make(map[string]string, len(responses))
	for _, response := range responses {
		if strings.TrimSpace(response.TaskID) == "" {
			return GradeResult{}, errors.New("response row has an empty task_id")
		}
		if _, known := byTask[response.TaskID]; !known {
			return GradeResult{}, fmt.Errorf("response task_id %q is not in the release table", response.TaskID)
		}
		if _, duplicate := byResponse[response.TaskID]; duplicate {
			return GradeResult{}, fmt.Errorf("responses repeat task_id %q", response.TaskID)
		}
		byResponse[response.TaskID] = response.Response
	}

	taskIDs := make([]string, 0, len(byTask))
	for taskID := range byTask {
		taskIDs = append(taskIDs, taskID)
	}
	sort.Strings(taskIDs)

	rows := make([]GradeRow, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		row := byTask[taskID]
		response, answered := byResponse[taskID]
		if !answered {
			rows = append(rows, GradeRow{
				TaskID:       taskID,
				AnswerFormat: row.AnswerFormat,
				Status:       GradeMissing,
				Detail:       "no response",
			})
			continue
		}
		rows = append(rows, gradeResponse(row, response))
	}
	return GradeResult{Rows: rows, Summary: summarize(rows)}, nil
}

func gradeResponse(row iocontracts.ReleaseRow, response string) GradeRow {
	answer, err := parseAnswer(row.AnswerFormat, extractAnswerRaw(response))
	if err != nil {
		return GradeRow{
			TaskID:       row.TaskID,
			AnswerFormat: row.AnswerFormat,
			Status:       GradeUnparseable,
			Detail:       err.Error(),
		}
	}
	correct, err := compareAnswer(row, answer)
	if err != nil {
		return GradeRow{
			TaskID:       row.TaskID,
			AnswerFormat: row.AnswerFormat,
			Status:       GradeUnparseable,
			Detail:       err.Error(),
		}
	}
	result := GradeRow{
		TaskID:          row.TaskID,
		AnswerFormat:    row.AnswerFormat,
		Status:          GradeIncorrect,
		Detail:          "differs from gold",
		SubmittedAnswer: answer.display,
	}
	if correct {
		result.Status = GradeCorrect
		result.Detail = "matches gold"
	}
	return result
}

func summarize(rows []GradeRow) GradeSummary {
	summary := GradeSummary{Total: len(rows)}
	for _, row := range rows {
		switch row.Status {
		case GradeCorrect:
			summary.Correct++
		case GradeIncorrect:
			summary.Incorrect++
		case GradeUnparseable:
			summary.Unparseable++
		case GradeMissing:
			summary.Missing++
		}
	}
	accuracy := 0.0
	if summary.Total > 0 {
		accuracy = float64(summary.Correct) / float64(summary.Total)
	}
	summary.Accuracy = strconv.FormatFloat(accuracy, 'f', 4, 64)
	return summary
}

// validateReleaseRow rejects a release-definition defect instead of grading it.
// The check is on the row alone: the grader does not read the task definition.
func validateReleaseRow(row iocontracts.ReleaseRow) error {
	if strings.TrimSpace(row.TaskID) == "" {
		return errors.New("release row has an empty task_id")
	}
	expectedKind, known := expectedAnswerKind(row.AnswerFormat)
	if !known {
		return fmt.Errorf("task %s: unknown answer format %q", row.TaskID, row.AnswerFormat)
	}
	if row.GoldAnswer.ValueKind != expectedKind {
		return fmt.Errorf("task %s: gold answer kind %q does not match answer format %q", row.TaskID, row.GoldAnswer.ValueKind, row.AnswerFormat)
	}
	if _, err := toleranceFor(row); err != nil {
		return fmt.Errorf("task %s: %w", row.TaskID, err)
	}
	switch row.AnswerFormat {
	case iocontracts.FormatMultipleChoice:
		if row.GoldAnswer.Label == nil {
			return fmt.Errorf("task %s: gold label is null", row.TaskID)
		}
		goldLabel := normalizeLabel(*row.GoldAnswer.Label)
		if goldLabel == "" {
			return fmt.Errorf("task %s: gold label is empty", row.TaskID)
		}
		labels := make(map[string]bool, len(row.Choices))
		for _, choice := range row.Choices {
			label := normalizeLabel(choice.Label)
			if label == "" {
				return fmt.Errorf("task %s: choice label is empty", row.TaskID)
			}
			if labels[label] {
				return fmt.Errorf("task %s: choice label %q repeats", row.TaskID, label)
			}
			labels[label] = true
		}
		if !labels[goldLabel] {
			return fmt.Errorf("task %s: gold label %q is not in choices", row.TaskID, goldLabel)
		}
	case iocontracts.FormatNumber:
		if row.GoldAnswer.NumberText == nil {
			return fmt.Errorf("task %s: gold number_text is null", row.TaskID)
		}
		if _, err := parseDecimal(*row.GoldAnswer.NumberText); err != nil {
			return fmt.Errorf("task %s: gold number_text: %w", row.TaskID, err)
		}
	case iocontracts.FormatInteger:
		if row.GoldAnswer.Integer == nil {
			return fmt.Errorf("task %s: gold integer is null", row.TaskID)
		}
	case iocontracts.FormatBoolean:
		if row.GoldAnswer.Boolean == nil {
			return fmt.Errorf("task %s: gold boolean is null", row.TaskID)
		}
	case iocontracts.FormatCoordinate:
		if row.GoldAnswer.Point == nil {
			return fmt.Errorf("task %s: gold point is null", row.TaskID)
		}
	case iocontracts.FormatBoundingBox:
		if row.GoldAnswer.BoundingBox == nil {
			return fmt.Errorf("task %s: gold bounding_box is null", row.TaskID)
		}
	case iocontracts.FormatStructured:
		if row.GoldAnswer.Structured == nil {
			return fmt.Errorf("task %s: gold structured is null", row.TaskID)
		}
		if _, err := decodeJSONValue([]byte(*row.GoldAnswer.Structured)); err != nil {
			return fmt.Errorf("task %s: gold structured is not JSON: %w", row.TaskID, err)
		}
	}
	return nil
}

func expectedAnswerKind(format iocontracts.AnswerFormat) (string, bool) {
	switch format {
	case iocontracts.FormatMultipleChoice:
		return "label", true
	case iocontracts.FormatNumber:
		return "number", true
	case iocontracts.FormatInteger:
		return "integer", true
	case iocontracts.FormatBoolean:
		return "boolean", true
	case iocontracts.FormatCoordinate:
		return "point", true
	case iocontracts.FormatBoundingBox:
		return "bounding_box", true
	case iocontracts.FormatStructured:
		return "structured", true
	default:
		return "", false
	}
}

func normalizeLabel(label string) string {
	return strings.ToUpper(strings.TrimSpace(label))
}

func toleranceFor(row iocontracts.ReleaseRow) (comparisonTolerance, error) {
	exact := comparisonTolerance{toleranceKind: iocontracts.ToleranceExact}
	switch row.ScoringRule {
	case iocontracts.ScoringExact, iocontracts.ScoringNumericTolerance, iocontracts.ScoringStructuredExact:
	default:
		return exact, fmt.Errorf("unknown scoring_rule %q", row.ScoringRule)
	}
	if row.Tolerance == nil {
		if row.ScoringRule == iocontracts.ScoringNumericTolerance {
			return exact, fmt.Errorf("scoring_rule %q has no tolerance", row.ScoringRule)
		}
		return exact, nil
	}
	tolerance := *row.Tolerance
	switch tolerance.ValueKind {
	case iocontracts.ToleranceExact, "":
		return exact, nil
	case iocontracts.ToleranceAbsolute, iocontracts.ToleranceRelative:
	default:
		return exact, fmt.Errorf("unknown tolerance kind %q", tolerance.ValueKind)
	}
	if row.ScoringRule == iocontracts.ScoringExact {
		return exact, fmt.Errorf("scoring_rule %q does not accept tolerance %q", row.ScoringRule, tolerance.ValueKind)
	}
	if row.ScoringRule != iocontracts.ScoringNumericTolerance && row.ScoringRule != iocontracts.ScoringStructuredExact {
		return exact, fmt.Errorf("unknown scoring_rule %q", row.ScoringRule)
	}
	if tolerance.ValueText == nil || strings.TrimSpace(*tolerance.ValueText) == "" {
		return exact, fmt.Errorf("tolerance kind %q has no value_text", tolerance.ValueKind)
	}
	value, err := parseDecimal(*tolerance.ValueText)
	if err != nil {
		return exact, fmt.Errorf("tolerance value_text: %w", err)
	}
	if value.Sign() < 0 {
		return exact, fmt.Errorf("tolerance value_text %q is negative", *tolerance.ValueText)
	}
	return comparisonTolerance{toleranceKind: tolerance.ValueKind, value: value}, nil
}

func compareAnswer(row iocontracts.ReleaseRow, answer parsedAnswer) (bool, error) {
	switch row.AnswerFormat {
	case iocontracts.FormatMultipleChoice:
		goldLabel := normalizeLabel(*row.GoldAnswer.Label)
		submittedLabel := normalizeLabel(answer.label)
		if _, found := choiceCandidate(row.Choices, submittedLabel); !found {
			return false, fmt.Errorf("label %q is not in choices", submittedLabel)
		}
		return submittedLabel == goldLabel, nil
	case iocontracts.FormatNumber:
		gold, err := parseDecimal(*row.GoldAnswer.NumberText)
		if err != nil {
			return false, err
		}
		tolerance, err := toleranceFor(row)
		if err != nil {
			return false, err
		}
		return within(answer.number, gold, tolerance), nil
	case iocontracts.FormatInteger:
		return answer.integer.Cmp(big.NewInt(*row.GoldAnswer.Integer)) == 0, nil
	case iocontracts.FormatBoolean:
		return answer.boolean == *row.GoldAnswer.Boolean, nil
	case iocontracts.FormatCoordinate:
		tolerance, err := toleranceFor(row)
		if err != nil {
			return false, err
		}
		for index, component := range []float64{row.GoldAnswer.Point.X, row.GoldAnswer.Point.Y, row.GoldAnswer.Point.Z} {
			if !within(answer.point[index], decimalRat(component), tolerance) {
				return false, nil
			}
		}
		return true, nil
	case iocontracts.FormatBoundingBox:
		tolerance, err := toleranceFor(row)
		if err != nil {
			return false, err
		}
		gold := []float64{
			row.GoldAnswer.BoundingBox.Min.X, row.GoldAnswer.BoundingBox.Min.Y, row.GoldAnswer.BoundingBox.Min.Z,
			row.GoldAnswer.BoundingBox.Max.X, row.GoldAnswer.BoundingBox.Max.Y, row.GoldAnswer.BoundingBox.Max.Z,
		}
		for index, component := range gold {
			if !within(answer.boundingBox[index], decimalRat(component), tolerance) {
				return false, nil
			}
		}
		return true, nil
	case iocontracts.FormatStructured:
		gold, err := decodeJSONValue([]byte(*row.GoldAnswer.Structured))
		if err != nil {
			return false, err
		}
		tolerance, err := toleranceFor(row)
		if err != nil {
			return false, err
		}
		return jsonEqual(answer.structured, gold, tolerance), nil
	default:
		return false, fmt.Errorf("unknown answer format %q", row.AnswerFormat)
	}
}

// choiceCandidate resolves a label to the answer value it denotes. A label
// absent from the pool is a parse error, because an LLM model that submits an
// invented position did not answer the multiple-choice task.
func choiceCandidate(choices []iocontracts.ReleaseChoice, label string) (string, bool) {
	for _, choice := range choices {
		if normalizeLabel(choice.Label) == label {
			return choice.Candidate, true
		}
	}
	return "", false
}

// decimalRat converts a gold float component to the shortest decimal that
// round-trips, then to an exact rational. It avoids comparing a submitted
// decimal against the binary expansion of a float.
func decimalRat(value float64) *big.Rat {
	text := strconv.FormatFloat(value, 'g', -1, 64)
	number, err := parseDecimal(text)
	if err != nil {
		return new(big.Rat)
	}
	return number
}

func within(submitted, gold *big.Rat, tolerance comparisonTolerance) bool {
	if tolerance.toleranceKind == iocontracts.ToleranceExact || tolerance.toleranceKind == "" {
		return submitted.Cmp(gold) == 0
	}
	difference := new(big.Rat).Sub(submitted, gold)
	difference.Abs(difference)
	limit := new(big.Rat)
	switch tolerance.toleranceKind {
	case iocontracts.ToleranceAbsolute:
		limit.Set(tolerance.value)
	case iocontracts.ToleranceRelative:
		limit.Abs(gold)
		limit.Mul(limit, tolerance.value)
	default:
		return false
	}
	return difference.Cmp(limit) <= 0
}

// jsonEqual compares two decoded JSON values componentwise. Numbers follow the
// row's tolerance; strings, booleans, nulls, and container shapes must match
// exactly.
func jsonEqual(left, right any, tolerance comparisonTolerance) bool {
	switch typed := left.(type) {
	case nil:
		return right == nil
	case bool:
		value, ok := right.(bool)
		return ok && typed == value
	case string:
		value, ok := right.(string)
		return ok && typed == value
	case json.Number:
		leftNumber, leftErr := parseDecimal(string(typed))
		rightNumber, rightErr := numberValue(right)
		return leftErr == nil && rightErr == nil && within(leftNumber, rightNumber, tolerance)
	case []any:
		value, ok := right.([]any)
		if !ok || len(typed) != len(value) {
			return false
		}
		for index := range typed {
			if !jsonEqual(typed[index], value[index], tolerance) {
				return false
			}
		}
		return true
	case map[string]any:
		value, ok := right.(map[string]any)
		if !ok || len(typed) != len(value) {
			return false
		}
		for key, leftValue := range typed {
			rightValue, present := value[key]
			if !present || !jsonEqual(leftValue, rightValue, tolerance) {
				return false
			}
		}
		return true
	case float64:
		leftNumber := decimalRat(typed)
		rightNumber, err := numberValue(right)
		return err == nil && within(leftNumber, rightNumber, tolerance)
	default:
		return false
	}
}

func numberValue(value any) (*big.Rat, error) {
	switch typed := value.(type) {
	case json.Number:
		return parseDecimal(string(typed))
	case float64:
		return decimalRat(typed), nil
	default:
		return nil, fmt.Errorf("expected a number, got %T", value)
	}
}

// ReadResponses reads the harness's JSONL responses file. An empty line is
// ignored; a malformed line is an input error.
func ReadResponses(path string) ([]ResponseRow, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open responses %s: %w", path, err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	rows := make([]ResponseRow, 0)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var row ResponseRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("responses %s line %d: %w", path, lineNumber, err)
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read responses %s: %w", path, err)
	}
	return rows, nil
}

// GradeFile reads a release table and a responses file, grades every task, and
// writes grades.parquet atomically.
func GradeFile(input GradeInput) (GradeOutput, error) {
	table, err := shared.ReadParquet[iocontracts.ReleaseRow](input.ReleasePath)
	if err != nil {
		return GradeOutput{}, err
	}
	responses, err := ReadResponses(input.ResponsesPath)
	if err != nil {
		return GradeOutput{}, err
	}
	result, err := Grade(table, responses)
	if err != nil {
		return GradeOutput{}, err
	}
	releaseSHA256, err := shared.SHA256File(input.ReleasePath)
	if err != nil {
		return GradeOutput{}, err
	}
	responsesSHA256, err := shared.SHA256File(input.ResponsesPath)
	if err != nil {
		return GradeOutput{}, err
	}
	identity := shared.ArtifactIdentity{
		Name:          "evaluation.grades",
		SchemaVersion: GradesSchemaVersion,
		Inputs: map[string]string{
			"release_table_sha256": string(releaseSHA256),
			"responses_sha256":     string(responsesSHA256),
			"grader_version":       GraderVersion,
		},
	}
	if err := shared.WriteParquetAtomic(input.OutputPath, identity, result.Rows); err != nil {
		return GradeOutput{}, err
	}
	summary := result.Summary
	summary.Path = input.OutputPath
	return GradeOutput{Path: input.OutputPath, Summary: summary}, nil
}
