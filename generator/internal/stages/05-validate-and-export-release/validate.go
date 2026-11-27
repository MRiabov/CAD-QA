package validate_and_export_release

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

var labelSequence = []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"}

// validateTable enforces the release-table rules the skeleton mode keeps.
func validateTable(table iocontracts.ReleaseTable, completeness []iocontracts.GraphCompletenessReport) error {
	if len(table) == 0 {
		return fmt.Errorf("release table validation: release has no rows")
	}
	familySplits := map[string]iocontracts.Split{}
	for _, row := range table {
		if err := validateRow(row); err != nil {
			return fmt.Errorf("release table validation: task %s: %w", row.TaskID, err)
		}
		if previous, ok := familySplits[row.CadevolveProgramFamilyID]; ok && previous != row.Split {
			return fmt.Errorf(
				"split isolation: family %s is in both %s and %s",
				row.CadevolveProgramFamilyID, previous, row.Split,
			)
		}
		familySplits[row.CadevolveProgramFamilyID] = row.Split
	}
	return validateCompleteness(completeness)
}

func validateRow(row iocontracts.ReleaseRow) error {
	if strings.TrimSpace(row.Prompt) == "" {
		return fmt.Errorf("prompt is empty")
	}
	if !strings.HasPrefix(row.Prompt, "Directions use the program frame:") {
		return fmt.Errorf("prompt has no frame convention")
	}
	if answerAppearsInPrompt(row.Prompt, row.GoldAnswer) {
		return fmt.Errorf("prompt contains the gold answer")
	}
	if sha256Text(row.Prompt) != row.PromptSHA256 {
		return fmt.Errorf("prompt_sha256 does not recompute")
	}
	if err := validateAnswerFormat(row); err != nil {
		return err
	}
	if row.ScoringRule != iocontracts.ScoringExact && row.Tolerance == nil {
		return fmt.Errorf("non-exact answer has no tolerance")
	}
	if row.AnswerEvidence.AnswerEquivalentCount < 1 {
		return fmt.Errorf("answer evidence has no answer-equivalent entry")
	}
	if canonicalAnswerText(row.AnswerEvidence.AnswerEquivalentAnswer) != canonicalAnswerText(row.GoldAnswer) {
		return fmt.Errorf("answer evidence disagrees with gold_answer")
	}
	derivedClueTypes := make([]iocontracts.ClueType, 0, len(row.ClueReductionFormProfile))
	for _, entry := range row.ClueReductionFormProfile {
		derivedClueTypes = append(derivedClueTypes, entry.ClueType)
	}
	if len(derivedClueTypes) != len(row.ClueTypes) {
		return fmt.Errorf("clue_types does not match clue_reduction_form_profile")
	}
	for index := range derivedClueTypes {
		if derivedClueTypes[index] != row.ClueTypes[index] {
			return fmt.Errorf("clue_types does not match clue_reduction_form_profile")
		}
	}
	return validateChoices(row)
}

func validateAnswerFormat(row iocontracts.ReleaseRow) error {
	switch row.AnswerFormat {
	case iocontracts.FormatNumber:
		if row.GoldAnswer.ValueKind != "number" || row.GoldAnswer.NumberText == nil {
			return fmt.Errorf("number answer has no number_text")
		}
	case iocontracts.FormatInteger:
		if row.GoldAnswer.ValueKind != "integer" || row.GoldAnswer.Integer == nil {
			return fmt.Errorf("integer answer has no integer")
		}
	case iocontracts.FormatBoolean:
		if row.GoldAnswer.ValueKind != "boolean" || row.GoldAnswer.Boolean == nil {
			return fmt.Errorf("boolean answer has no boolean")
		}
	case iocontracts.FormatMultipleChoice:
		if row.GoldAnswer.ValueKind != "label" || row.GoldAnswer.Label == nil {
			return fmt.Errorf("multiple-choice answer has no label")
		}
	case iocontracts.FormatCoordinate:
		if row.GoldAnswer.ValueKind != "point" || row.GoldAnswer.Point == nil {
			return fmt.Errorf("coordinate answer has no point")
		}
	case iocontracts.FormatBoundingBox:
		if row.GoldAnswer.ValueKind != "bounding_box" || row.GoldAnswer.BoundingBox == nil {
			return fmt.Errorf("bounding-box answer has no bounding box")
		}
	case iocontracts.FormatStructured:
		if row.GoldAnswer.ValueKind != "structured" || row.GoldAnswer.Structured == nil {
			return fmt.Errorf("structured answer has no structured value")
		}
	default:
		return fmt.Errorf("unknown answer format %q", row.AnswerFormat)
	}
	return nil
}

func validateChoices(row iocontracts.ReleaseRow) error {
	if row.AnswerFormat != iocontracts.FormatMultipleChoice {
		if len(row.Choices) != 0 {
			return fmt.Errorf("non-multiple-choice row carries a choices pool")
		}
		return nil
	}
	if len(row.Choices) < 5 {
		return fmt.Errorf("choices pool has %d entries, want at least 5", len(row.Choices))
	}
	seenLabels := map[string]struct{}{}
	seenCandidates := map[string]struct{}{}
	goldCandidate := ""
	for index, choice := range row.Choices {
		if index >= len(labelSequence) || choice.Label != labelSequence[index] {
			return fmt.Errorf("choice labels are not contiguous from A")
		}
		if _, duplicate := seenLabels[choice.Label]; duplicate {
			return fmt.Errorf("choice label %s repeats", choice.Label)
		}
		seenLabels[choice.Label] = struct{}{}
		if _, duplicate := seenCandidates[choice.Candidate]; duplicate {
			return fmt.Errorf("choice answer values are not distinct")
		}
		seenCandidates[choice.Candidate] = struct{}{}
		if row.GoldAnswer.Label != nil && choice.Label == *row.GoldAnswer.Label {
			goldCandidate = choice.Candidate
		}
	}
	if _, ok := seenLabels[*row.GoldAnswer.Label]; !ok {
		return fmt.Errorf("gold answer label %q is not in the choices pool", *row.GoldAnswer.Label)
	}
	if goldCandidate != canonicalAnswerText(row.AnswerEvidence.AnswerEquivalentAnswer) {
		return fmt.Errorf("gold choice candidate disagrees with the answer evidence")
	}
	return nil
}

func validateCompleteness(reports []iocontracts.GraphCompletenessReport) error {
	if len(reports) == 0 {
		return fmt.Errorf("graph_completeness: no report was found")
	}
	for _, report := range reports {
		if report.Disposition != iocontracts.CompletenessComplete {
			return fmt.Errorf(
				"graph_completeness: program %s is %s", report.ProgramID, report.Disposition,
			)
		}
		for _, row := range report.EntityRows {
			if row.MissingCount != 0 || row.OrphanCount != 0 || row.UnclassifiedCount != 0 {
				return fmt.Errorf("graph_completeness: program %s node %s is incomplete", report.ProgramID, row.EntityType)
			}
		}
		for _, row := range report.Rows {
			if row.MissingCount != 0 || row.OrphanCount != 0 || row.UnclassifiedCount != 0 {
				return fmt.Errorf("graph_completeness: program %s relation %s is incomplete", report.ProgramID, row.RelationKind)
			}
		}
		for _, row := range report.MeasurementRows {
			if row.MissingCount != 0 || row.OrphanCount != 0 || row.UnclassifiedCount != 0 {
				return fmt.Errorf(
					"graph_completeness: program %s measurement %s/%s is incomplete",
					report.ProgramID, row.SubjectKind, row.MeasurementKind,
				)
			}
		}
	}
	return nil
}

func answerAppearsInPrompt(prompt string, answer iocontracts.AnswerValue) bool {
	text := canonicalAnswerText(answer)
	if text == "" {
		return false
	}
	if answer.ValueKind == "number" || answer.ValueKind == "integer" {
		pattern := regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(text) + `([^0-9.]|$)`)
		return pattern.MatchString(prompt)
	}
	return strings.Contains(prompt, text)
}

func canonicalAnswerText(answer iocontracts.AnswerValue) string {
	switch answer.ValueKind {
	case "label":
		return derefString(answer.Label)
	case "number":
		return derefString(answer.NumberText)
	case "integer":
		if answer.Integer == nil {
			return ""
		}
		return fmt.Sprintf("%d", *answer.Integer)
	case "boolean":
		if answer.Boolean == nil {
			return ""
		}
		return fmt.Sprintf("%t", *answer.Boolean)
	default:
		return derefString(answer.Structured)
	}
}

func sha256Text(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
