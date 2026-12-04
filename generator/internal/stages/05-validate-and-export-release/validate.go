package validate_and_export_release

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

var labelSequence = []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"}

// seamDefinitionPhrase is the opening of the seam convention sentence in
// prompts.yaml. The sentence is a convention, so it must appear in the block
// before the program text; an edge or vertex prompt without it there is refused
// (prompt-content.md sections 1.1 and 1.2).
const seamDefinitionPhrase = "Assume a seam that a curved surface uses to close on itself"

// seamConsequencePhrase is the closing of the seam convention sentence. It says
// what the seam artifact means for the task, so a solver knows the excluded
// entity never appears as a candidate, a reference, or part of an answer.
const seamConsequencePhrase = "never a candidate, a reference, or part of an answer"

// cadQueryWorkplaneFrameDefinitionPhrase is the opening of the conditional CadQuery workplane
// convention in the prompt preamble. A CadQuery workplane-state prompt without it is
// refused, so the answer's local x direction is never left undefined
// (prompt-content.md section 1.1).
const cadQueryWorkplaneFrameDefinitionPhrase = "A CadQuery workplane's x direction is its local +x axis"

// regionMaterialDefinitionPhrase is the opening of the conditional region
// convention in the prompt preamble. A region-target prompt without it names
// "the target added material" before the prompt defines the material words, so
// it is refused (prompt-content.md section 1.1, DS-REQ-47).
const regionMaterialDefinitionPhrase = "Added material is the material a CadQuery operation's result contains"

// answerEquivalentDefinitionPhrase is the opening of the conditional
// answer-equivalent target convention in the prompt preamble. A row whose
// answer-equivalent count exceeds one names a definite target that stands for
// several equal-answer candidates, so a prompt without this sentence is refused
// (prompt-content.md section 1.1, DS-REQ-15).
const answerEquivalentDefinitionPhrase = "More than one candidate can satisfy the clues"

// answerEquivalentConsequencePhrase is the closing of the answer-equivalent
// target convention. It says the answer is one target's measurement, not a
// total over every matching candidate.
const answerEquivalentConsequencePhrase = "not a total over all of them"

// materialVolumeSignPhrase is the opening of the conditional material-volume
// sign convention in the prompt preamble. A Volume prompt over added or removed
// material without it can be answered with the operation's negative material
// change, so it is refused (prompt-content.md section 1.1, DS-REQ-48).
const materialVolumeSignPhrase = "The volume of added or removed material is a positive magnitude"

// faceAngleDefinitionPhrase is the opening of the conditional face-angle
// convention in the prompt preamble. A face–face or face–axis angle prompt
// without it leaves the angle reading undefined, so it is refused
// (prompt-content.md section 1.1).
const faceAngleDefinitionPhrase = "An angle between two planar faces is the angle between their outward normals"

// faceAngleAxisPhrase is the face–axis half of the face-angle convention. The
// face–axis form reads a directed program axis, never a curved face's axis.
const faceAngleAxisPhrase = "an angle between a planar face and a directed program axis"

// faceAngleCurvedPhrase is the consequence of the face-angle convention: only a
// planar face has a single outward normal, so a curved face is not part of the
// comparison.
const faceAngleCurvedPhrase = "a curved face is not part of an angle"

// validateTable enforces the release-table rules the skeleton mode keeps. The
// answer-freedom scan is advisory (DS-ADR-29): a row whose authored prompt
// prints the answer value returns a message, and the export continues.
func validateTable(table iocontracts.ReleaseTable, completeness []iocontracts.GraphCompletenessReport) ([]string, error) {
	if len(table) == 0 {
		return nil, fmt.Errorf("release table validation: release has no rows")
	}
	familySplits := map[string]iocontracts.Split{}
	advisories := make([]string, 0)
	for _, row := range table {
		if answerAppearsInPrompt(row) {
			advisories = append(advisories, fmt.Sprintf(
				"task %s: the authored prompt prints the answer %q; this is advisory (DS-ADR-29)",
				row.TaskID, canonicalAnswerText(row.GoldAnswer),
			))
		}
		if err := validateRow(row); err != nil {
			return nil, fmt.Errorf("release table validation: task %s: %w", row.TaskID, err)
		}
		if previous, ok := familySplits[row.CadevolveProgramFamilyID]; ok && previous != row.Split {
			return nil, fmt.Errorf(
				"split isolation: family %s is in both %s and %s",
				row.CadevolveProgramFamilyID, previous, row.Split,
			)
		}
		familySplits[row.CadevolveProgramFamilyID] = row.Split
	}
	if err := validateCompleteness(completeness); err != nil {
		return nil, err
	}
	return advisories, nil
}

func validateRow(row iocontracts.ReleaseRow) error {
	if strings.TrimSpace(row.DefinitionSHA256) == "" {
		return fmt.Errorf("definition_sha256 is empty")
	}
	if strings.TrimSpace(row.Prompt) == "" {
		return fmt.Errorf("prompt is empty")
	}
	if !strings.HasPrefix(row.Prompt, "Directions use the program frame:") {
		return fmt.Errorf("prompt has no frame convention")
	}
	preamble := promptPreamble(row.Prompt)
	if (row.TargetCategory == iocontracts.TargetEdge || row.TargetCategory == iocontracts.TargetVertex) &&
		(!strings.Contains(preamble, seamDefinitionPhrase) ||
			!strings.Contains(preamble, seamConsequencePhrase)) {
		return fmt.Errorf("%s prompt has no seam definition in the conventions block", row.TargetCategory)
	}
	if faceAngleRow(row) &&
		(!strings.Contains(preamble, faceAngleDefinitionPhrase) ||
			!strings.Contains(preamble, faceAngleAxisPhrase) ||
			!strings.Contains(preamble, faceAngleCurvedPhrase)) {
		return fmt.Errorf("face-angle prompt has no face-angle convention in the conventions block")
	}
	if row.AnswerMeaning == iocontracts.AnswerWorkplaneState &&
		!strings.Contains(preamble, cadQueryWorkplaneFrameDefinitionPhrase) {
		return fmt.Errorf("CadQuery workplane state prompt has no frame definition")
	}
	if row.TargetCategory == iocontracts.TargetRegion &&
		!strings.Contains(preamble, regionMaterialDefinitionPhrase) {
		return fmt.Errorf("region target prompt has no material definition")
	}
	if row.AnswerEvidence.AnswerEquivalentCount > 1 &&
		(!strings.Contains(preamble, answerEquivalentDefinitionPhrase) ||
			!strings.Contains(preamble, answerEquivalentConsequencePhrase)) {
		return fmt.Errorf("answer-equivalent prompt has no answer-equivalent convention in the conventions block")
	}
	if materialVolumeSignRow(row) && !strings.Contains(preamble, materialVolumeSignPhrase) {
		return fmt.Errorf("volume prompt over added or removed material has no material-volume sign convention")
	}
	if err := validateDecimalNotation(row); err != nil {
		return err
	}
	if sha256Text(row.Prompt) != row.PromptSHA256 {
		return fmt.Errorf("prompt_sha256 does not recompute")
	}
	if err := validateAnswerFormat(row); err != nil {
		return err
	}
	if row.AnswerEvidence.AnswerEquivalentCount < 1 {
		return fmt.Errorf("answer evidence has no answer-equivalent entry")
	}
	if canonicalAnswerText(row.AnswerEvidence.AnswerEquivalentAnswer) != canonicalAnswerText(row.GoldAnswer) &&
		row.AnswerFormat != iocontracts.FormatMultipleChoice {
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
	if len(row.ClueOperations) != len(row.ClueTypes) {
		return fmt.Errorf("clue_operations does not match clue_types")
	}
	for _, operation := range row.ClueOperations {
		if !iocontracts.IsClueOperation(operation) {
			return fmt.Errorf("clue_operations carries an unknown operation %q", operation)
		}
	}
	return validateChoices(row)
}

// materialVolumeSignRow reports whether the row answers a volume over added or
// removed material. A feature's volume is the volume of its removed region
// (DS-REQ-48), and a region target always carries a material sign, so both need
// the sign convention. A solid-state volume has no material sign.
func materialVolumeSignRow(row iocontracts.ReleaseRow) bool {
	if row.AnswerMeaning != iocontracts.AnswerVolume {
		return false
	}
	return row.TargetCategory == iocontracts.TargetFeature || row.TargetCategory == iocontracts.TargetRegion
}

// faceAngleRow reports whether the row carries a face–face or face–axis angle
// clue or answer. An edge–edge angle uses the acute angle between lines and
// does not carry the face-angle convention.
func faceAngleRow(row iocontracts.ReleaseRow) bool {
	if row.TargetCategory != iocontracts.TargetFace {
		return false
	}
	if row.AnswerMeaning == iocontracts.AnswerAngle {
		return true
	}
	return slices.Contains(row.ClueOperations, iocontracts.OperationAngle)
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
		if choice.Candidate == "" {
			return fmt.Errorf("choice %s has no candidate text", choice.Label)
		}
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
	if row.AnswerMeaning == iocontracts.AnswerIdentity {
		// An identity choice's candidate is the rendered description and the
		// evidence answer is the entity, so the two are not comparable as text.
		// The pool checks above are the release rule; the description is pinned
		// by the 04 render test (DS-REQ-44).
		if row.AnswerEvidence.AnswerEquivalentAnswer.ValueKind != "entity" {
			return fmt.Errorf("identity pool has a non-entity answer evidence")
		}
		if row.AnswerEvidence.AnswerEquivalentCount != 1 {
			return fmt.Errorf(
				"identity answer has %d answer-equivalent entries, want 1",
				row.AnswerEvidence.AnswerEquivalentCount,
			)
		}
		return nil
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

// authoredPromptText returns the prompt parts the answer must not appear in.
//
// The prompt is the frame line, the program text, the question, the clue list,
// and the choice list (prompt-content.md section 1). The program is input the
// LLM model reasons about, so a numeric answer that happens to be one of the
// program's literals is not a leak; the choice list is answer data, and listing
// the gold answer among the choices is the task rather than a leak. Both are
// removed, leaving the frame line, the question, and the clues.
func authoredPromptText(row iocontracts.ReleaseRow) string {
	return dropChoiceLines(dropFencedBlock(row.Prompt), row.Choices)
}

// promptPreamble returns the prompt text before the fenced program block. Every
// convention sentence belongs there, so a convention phrase found only after the
// program does not count (prompt-content.md section 1.1).
func promptPreamble(prompt string) string {
	if open := strings.Index(prompt, "```"); open >= 0 {
		return prompt[:open]
	}
	return prompt
}

// dropFencedBlock removes the first fenced code block, which the prompt shell
// places the program text in.
func dropFencedBlock(prompt string) string {
	open := strings.Index(prompt, "```")
	if open < 0 {
		return prompt
	}
	body := prompt[open+len("```"):]
	closing := strings.Index(body, "```")
	if closing < 0 {
		return prompt
	}
	return prompt[:open] + body[closing+len("```"):]
}

// dropChoiceLines removes the lines the choice list contributes. The label comes
// from the release row, so the check never has to guess the renderer's wording;
// the separators are the ones the choice-description templates use. A line
// without a label is left in the checked region.
func dropChoiceLines(text string, choices []iocontracts.ReleaseChoice) string {
	if len(choices) == 0 {
		return text
	}
	prefixes := make([]string, 0, 3*len(choices))
	for _, choice := range choices {
		prefixes = append(prefixes, choice.Label+". ", choice.Label+": ", choice.Label+") ")
	}
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		drop := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(trimmed, prefix) {
				drop = true
				break
			}
		}
		if !drop {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// answerAppearsInPrompt reports whether the checked region states the answer. A
// label answer is resolved to the answer value it stands for, because the label is
// index into the choice list.
func answerAppearsInPrompt(row iocontracts.ReleaseRow) bool {
	text := canonicalAnswerText(row.GoldAnswer)
	if row.GoldAnswer.ValueKind == "label" {
		text = choiceCandidate(row.Choices, derefString(row.GoldAnswer.Label))
	}
	if text == "" {
		return false
	}
	region := authoredPromptText(row)
	if row.GoldAnswer.ValueKind == "number" || row.GoldAnswer.ValueKind == "integer" {
		// Compare numbers as numbers. A digit-boundary pattern reads the `5` in
		// `-5e-08` as a standalone five, so an answer of 5 was reported as a
		// leak by any clue that bounds a coordinate in exponent notation.
		want, ok := parseNumberToken(text)
		if !ok {
			return false
		}
		// The clue list's own numbering is formatting, not content: a gold
		// answer of 3 must not match the third clue's `3.` marker.
		region = listMarkerPattern.ReplaceAllString(region, "")
		// A clue reference is structural, like the list marker: a rank answer
		// of 2 must not match the `2` in `from clue 2`.
		region = clueReferencePattern.ReplaceAllString(region, "")
		for _, match := range numberTokenPattern.FindAllStringIndex(region, -1) {
			// A digit inside a label or identifier is not a number the prompt
			// states: the answer 1 must not match the named set `R1` or the
			// program variable `wp1` (a code block is excluded already, but a
			// label is authored text).
			if numberInsideIdentifier(region, match[0], match[1]) {
				continue
			}
			if got, parsed := parseNumberToken(region[match[0]:match[1]]); parsed && got == want {
				return true
			}
		}
		return false
	}
	return strings.Contains(region, text)
}

// choiceCandidate returns the answer value one label stands for.
func choiceCandidate(choices []iocontracts.ReleaseChoice, label string) string {
	for _, choice := range choices {
		if choice.Label == label {
			return choice.Candidate
		}
	}
	return ""
}

// listMarkerPattern matches the enumeration marker that starts a prompt line,
// such as `1. ` or `12) `.
var listMarkerPattern = regexp.MustCompile(`(?m)^[ \t]*[0-9]+[.)][ \t]+`)

// clueReferencePattern matches a reference to an earlier clue, such as
// `clue 2` or `Clue 10`. The number names a clue position, not a value.
var clueReferencePattern = regexp.MustCompile(`(?i)\bclue[ \t]+[0-9]+`)

// numberTokenPattern matches one number as a prompt writes it: an optional
// sign, an integer part, an optional fraction, and an optional exponent. The
// whole token is one number, so `-5e-08` never yields a match for `5`.
var numberTokenPattern = regexp.MustCompile(`[-+]?[0-9]+(?:\.[0-9]+)?(?:[eE][-+]?[0-9]+)?`)

// numberInsideIdentifier reports whether a number token is part of a longer
// identifier, such as the `1` in `R1` or in `wp1`. A letter or underscore on
// either side makes the token an identifier rather than a stated number.
func numberInsideIdentifier(text string, start, end int) bool {
	if start > 0 && isIdentifierByte(text[start-1]) {
		return true
	}
	return end < len(text) && isIdentifierByte(text[end])
}

func isIdentifierByte(value byte) bool {
	return value == '_' || (value >= 'A' && value <= 'Z') || (value >= 'a' && value <= 'z')
}

// parseNumberToken reads one number token. A gold answer that is not a number
// never matches.
func parseNumberToken(token string) (float64, bool) {
	value, err := strconv.ParseFloat(token, 64)
	return value, err == nil
}

func canonicalAnswerText(answer iocontracts.AnswerValue) string {
	switch answer.ValueKind {
	case "label":
		return derefString(answer.Label)
	case "number":
		if answer.NumberText == nil {
			return ""
		}
		value, err := strconv.ParseFloat(*answer.NumberText, 64)
		if err != nil {
			return ""
		}
		return shared.CanonicalDecimalText(value, shared.AnswerSignificantFigures)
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
	case "point":
		if answer.Point == nil {
			return ""
		}
		return strings.Join([]string{
			shared.CanonicalDecimalText(answer.Point.X, shared.AnswerSignificantFigures),
			shared.CanonicalDecimalText(answer.Point.Y, shared.AnswerSignificantFigures),
			shared.CanonicalDecimalText(answer.Point.Z, shared.AnswerSignificantFigures),
		}, " ")
	default:
		return derefString(answer.Structured)
	}
}

// exponentNumberPattern matches a number written in exponent form, such as
// `1e-09` or `2.238e+04`.
var exponentNumberPattern = regexp.MustCompile(`[-+]?[0-9]+(?:\.[0-9]+)?[eE][-+]?[0-9]+`)

// validateDecimalNotation enforces DS-REQ-14 on the numbers a row writes. A
// prompt number outside the program fence, a choice candidate, the exact gold
// number text, and the point-probe text are plain decimal notation with no
// exponent; the program text keeps the program's own arithmetic untouched.
func validateDecimalNotation(row iocontracts.ReleaseRow) error {
	if token := exponentNumberPattern.FindString(dropFencedBlock(row.Prompt)); token != "" {
		return fmt.Errorf("prompt states %q in exponent form", token)
	}
	for _, choice := range row.Choices {
		if token := exponentNumberPattern.FindString(choice.Candidate); token != "" {
			return fmt.Errorf("choice %s states %q in exponent form", choice.Label, token)
		}
	}
	numberText := []struct {
		column string
		text   *string
	}{
		{"gold_answer.number_text", row.GoldAnswer.NumberText},
		{"answer_evidence.answer_equivalent_answer.number_text", row.AnswerEvidence.AnswerEquivalentAnswer.NumberText},
	}
	for _, field := range numberText {
		if field.text == nil {
			continue
		}
		if token := exponentNumberPattern.FindString(*field.text); token != "" {
			return fmt.Errorf("%s states %q in exponent form", field.column, token)
		}
	}
	if probe := row.AnswerEvidence.PointProbe; probe != nil {
		probeText := []struct {
			column string
			text   string
		}{
			{"answer_evidence.point_probe.distance_to_face_surface", probe.DistanceToFaceSurface},
			{"answer_evidence.point_probe.margin", probe.Margin},
		}
		for _, field := range probeText {
			if token := exponentNumberPattern.FindString(field.text); token != "" {
				return fmt.Errorf("%s states %q in exponent form", field.column, token)
			}
		}
	}
	return nil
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
