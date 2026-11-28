package construct_task_definitions

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// AnswerSignificantFigures is the default numeric-answer precision (DS-REQ-14).
const AnswerSignificantFigures = 4

// projection is one pass's candidate rows for one target category and answer
// meaning. Answers are resolved once here and never recomputed inside the
// witness or cover loop (TG-11).
type projection struct {
	category     iocontracts.TargetCategory
	meaning      iocontracts.AnswerMeaning
	format       iocontracts.AnswerFormat
	unit         iocontracts.MeasurementUnit
	rows         []candidateRow
	scoring      iocontracts.ScoringRule
	evidenceRule string
}

// candidateRow is one entity and its canonical answer text.
type candidateRow struct {
	entityKey uuid.UUID
	text      string
}

func (p *projection) size() int { return len(p.rows) }

// indexOf returns the row position of an entity.
func (p *projection) indexOf(entity uuid.UUID) int {
	for index, row := range p.rows {
		if row.entityKey == entity {
			return index
		}
	}
	return -1
}

// all is the mask of every candidate.
func (p *projection) all() mask {
	result := newMask(p.size())
	for index := range p.rows {
		result.set(index)
	}
	return result
}

// answerGroup is the mask of rows sharing the witness's answer under
// same_answer. same_answer is canonical equality at the answer's precision.
func (p *projection) answerGroup(witness int) mask {
	result := newMask(p.size())
	for index, row := range p.rows {
		if row.text == p.rows[witness].text {
			result.set(index)
		}
	}
	return result
}

// distinctAnswers counts the same_answer groups in a mask.
func (p *projection) distinctAnswers(rows mask) int {
	seen := map[string]struct{}{}
	for _, index := range rows.indices() {
		seen[p.rows[index].text] = struct{}{}
	}
	return len(seen)
}

// answerValue is the typed answer of one row.
func (p *projection) answerValue(index int) iocontracts.AnswerValue {
	text := p.rows[index].text
	return iocontracts.AnswerValue{ValueKind: "number", NumberText: &text}
}

// tolerance is the gold answer's grading tolerance: half a unit in its last
// stated place. It belongs to the chosen answer, not to the projection: two
// candidates with different precision have different last stated places
// (decisions.md DS-REQ-14).
func (p *projection) tolerance(index int) iocontracts.AnswerTolerance {
	value := halfUnitText(p.rows[index].text)
	unit := string(p.unit)
	return iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: &value,
		Unit:      &unit,
	}
}

// nativeAnswerFormat is the answer meaning's native format (03b b-answer-semantics).
func nativeAnswerFormat(meaning iocontracts.AnswerMeaning) (iocontracts.AnswerFormat, error) {
	switch meaning {
	case iocontracts.AnswerVolume, iocontracts.AnswerArea, iocontracts.AnswerLength,
		iocontracts.AnswerDistance, iocontracts.AnswerAngle, iocontracts.AnswerMaterialChange:
		return iocontracts.FormatNumber, nil
	case iocontracts.AnswerCount, iocontracts.AnswerRank, iocontracts.AnswerTopologyChange:
		return iocontracts.FormatInteger, nil
	case iocontracts.AnswerMembership, iocontracts.AnswerValidity:
		return iocontracts.FormatBoolean, nil
	case iocontracts.AnswerPosition:
		return iocontracts.FormatCoordinate, nil
	case iocontracts.AnswerExtent:
		return iocontracts.FormatBoundingBox, nil
	case iocontracts.AnswerWorkplaneState:
		return iocontracts.FormatStructured, nil
	case iocontracts.AnswerIdentity:
		return iocontracts.FormatMultipleChoice, nil
	default:
		return "", fmt.Errorf("answer meaning %q has no native format", meaning)
	}
}

// maximumClueSteps is the necessary-clue bound of task-structure.md 2.2: a
// answer candidate set with m distinct answers supports at most m-1 clue steps. An
// identity answer uses the candidate count instead, so the bound is the
// candidate count minus one.
func maximumClueSteps(projected *projection) int {
	bound := projected.distinctAnswers(projected.all())
	if projected.meaning == iocontracts.AnswerIdentity {
		bound = projected.size()
	}
	if bound < 1 {
		return 0
	}
	return bound - 1
}

// answerStepCount is 0 only for an identity answer.
func answerStepCount(meaning iocontracts.AnswerMeaning) int {
	if meaning == iocontracts.AnswerIdentity {
		return 0
	}
	return 1
}

// projectAnswers resolves the answer of every candidate of one target category
// once. A candidate without the required graph measurement rejects the
// projection instead of dropping the candidate: a missing graph element is an
// extractor gap, not a smaller answer candidate set.
func projectAnswers(graph *graphView, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, format iocontracts.AnswerFormat) (*projection, error) {
	native, err := nativeAnswerFormat(meaning)
	if err != nil {
		return nil, err
	}
	if format != native {
		return nil, fmt.Errorf("answer format %q is not the native format %q of meaning %q", format, native, meaning)
	}
	measurement, unit, ok := answerMeasurement(category, meaning)
	if !ok {
		return nil, fmt.Errorf("answer meaning %q is not resolved for target category %q", meaning, category)
	}
	members := graph.candidates(category)
	if len(members) == 0 {
		return nil, fmt.Errorf("target category %q has no candidate in the final state", category)
	}
	members = stableCandidateOrder(graph.programSHA256, members)
	rows := make([]candidateRow, 0, len(members))
	for _, member := range members {
		value, present := graph.measuredValue(member, string(measurement))
		if !present {
			return nil, fmt.Errorf("entity %s has no %s measurement", member, measurement)
		}
		rows = append(rows, candidateRow{entityKey: member, text: canonicalAnswerText(value)})
	}
	projection := &projection{
		category:     category,
		meaning:      meaning,
		format:       format,
		unit:         unit,
		rows:         rows,
		scoring:      iocontracts.ScoringNumericTolerance,
		evidenceRule: string(measurement),
	}
	return projection, nil
}

// answerMeasurement maps an answer meaning and target category to the graph
// measurement that supplies it.
func answerMeasurement(category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) (iocontracts.MeasurementType, iocontracts.MeasurementUnit, bool) {
	switch {
	case category == iocontracts.TargetSolidState && meaning == iocontracts.AnswerVolume:
		return iocontracts.MeasureVolume, iocontracts.UnitCubicMillimetre, true
	case category == iocontracts.TargetFace && meaning == iocontracts.AnswerArea:
		return iocontracts.MeasureArea, iocontracts.UnitSquareMillimetre, true
	case category == iocontracts.TargetEdge && meaning == iocontracts.AnswerLength:
		return iocontracts.MeasureLength, iocontracts.UnitMillimetre, true
	default:
		return "", "", false
	}
}

// answerMeaningsFor is the answer meanings P0-W4a resolves for a category.
func answerMeaningsFor(category iocontracts.TargetCategory) []iocontracts.AnswerMeaning {
	switch category {
	case iocontracts.TargetSolidState:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerVolume}
	case iocontracts.TargetFace:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerArea}
	case iocontracts.TargetEdge:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerLength}
	default:
		return nil
	}
}

// answerEvidence builds the typed evidence for the answer of one row: the
// entity, the measurement row, the remaining answer candidate set, and the point
// probe when the meaning is membership.
func (p *projection) answerEvidence(graph *graphView, witness int, remaining mask) (iocontracts.AnswerEvidence, error) {
	measurement, _, ok := answerMeasurement(p.category, p.meaning)
	if !ok {
		return iocontracts.AnswerEvidence{}, fmt.Errorf("answer meaning %q is not resolved for %q", p.meaning, p.category)
	}
	entity := p.rows[witness].entityKey
	row, ok := graph.measurement(entity, measurement)
	if !ok {
		return iocontracts.AnswerEvidence{}, fmt.Errorf("entity %s has no %s row", entity, measurement)
	}
	refs := []iocontracts.EvidenceRef{graphEntityEvidence(entity), measurementEvidence(row.MeasurementID)}
	entries := make([]iocontracts.AnswerEquivalentEntry, 0, remaining.count())
	for _, index := range remaining.indices() {
		entries = append(entries, iocontracts.AnswerEquivalentEntry{
			Subject: p.rows[index].entityKey.String(),
			Answer:  p.answerValue(index),
		})
	}
	return iocontracts.AnswerEvidence{
		EvidenceKind:        iocontracts.EvidenceMeasured,
		EvidenceRule:        p.evidenceRule,
		EvidenceRefs:        refs,
		AnswerEquivalentSet: entries,
	}, nil
}

// answerSHA256 is the hash of the answer and scoring fields (c-definition-identity).
func answerSHA256(answer iocontracts.AnswerValue, tolerance iocontracts.AnswerTolerance, scoring iocontracts.ScoringRule) (iocontracts.Sha256, error) {
	return shared.SHA256Canonical(struct {
		Answer              iocontracts.AnswerValue     `json:"gold_answer"`
		Tolerance           iocontracts.AnswerTolerance `json:"tolerance"`
		ScoringRule         iocontracts.ScoringRule     `json:"scoring_rule"`
		AnswerSchemaVersion string                      `json:"answer_schema_version"`
	}{answer, tolerance, scoring, AnswerSchemaVersion})
}

// canonicalAnswerText formats a measurement value at the default precision.
func canonicalAnswerText(value float64) string {
	if math.Abs(value) < 1e-9 {
		return "0"
	}
	return strconv.FormatFloat(value, 'g', AnswerSignificantFigures, 64)
}

// halfUnitText is the absolute tolerance of half a unit in the last stated
// place of canonical text.
func halfUnitText(text string) string {
	mantissa := text
	exponent := 0
	if index := strings.IndexAny(text, "eE"); index >= 0 {
		mantissa = text[:index]
		if parsed, err := strconv.Atoi(text[index+1:]); err == nil {
			exponent = parsed
		}
	}
	digitsAfterPoint := 0
	if point := strings.IndexByte(mantissa, '.'); point >= 0 {
		digitsAfterPoint = len(mantissa) - point - 1
	}
	half := 0.5 * math.Pow(10, float64(exponent-digitsAfterPoint))
	return strconv.FormatFloat(half, 'f', -1, 64)
}

// stableCandidateOrder orders witnesses by a stable hash, which is the pass's
// canonical candidate order (TG-11).
func stableCandidateOrder(programSHA256 string, members []uuid.UUID) []uuid.UUID {
	ordered := make([]uuid.UUID, len(members))
	copy(ordered, members)
	keys := make(map[uuid.UUID]string, len(members))
	for _, member := range members {
		keys[member] = string(shared.SHA256Bytes([]byte(programSHA256 + "\x00" + member.String())))
	}
	sort.SliceStable(ordered, func(left, right int) bool {
		return keys[ordered[left]] < keys[ordered[right]]
	})
	return ordered
}
