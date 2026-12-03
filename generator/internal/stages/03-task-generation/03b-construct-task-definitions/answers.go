package construct_task_definitions

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// answerKind is how one meaning's answer is read from a candidate row.
type answerKind string

const (
	answerScalar    answerKind = "scalar"
	answerInteger   answerKind = "integer"
	answerBoolean   answerKind = "boolean"
	answerPoint     answerKind = "point"
	answerBox       answerKind = "bounding_box"
	answerEntity    answerKind = "entity"
	answerTopology  answerKind = "topology_delta"
	answerPairValue answerKind = "pair"
)

// answerSupport is the graph reading of one (target category, answer meaning)
// cell (b-answer-semantics.md#answer-resolver).
type answerSupport struct {
	valueKind    answerKind
	measurement  iocontracts.MeasurementType
	unit         iocontracts.MeasurementUnit
	evidenceRule string
	// pointKind is the declared position point for a Position answer.
	pointKind string
	// pair is true for Distance and pair Angle, whose value depends on the
	// reference set a clue bound.
	pair bool
}

// projection is one pass's candidate rows for one target category and answer
// meaning. Answers are resolved once here and never recomputed inside the
// witness or cover loop (TG-11). A pair answer is one projection per reference
// set, keyed by the binding, because the answer value depends on the set.
type projection struct {
	category     iocontracts.TargetCategory
	meaning      iocontracts.AnswerMeaning
	format       iocontracts.AnswerFormat
	unit         iocontracts.MeasurementUnit
	rows         []candidateRow
	scoring      iocontracts.ScoringRule
	evidenceRule string
	support      answerSupport
	// graph is the graph the rows were projected from. A rank answer reads its
	// ordering measurement from it after the chain, because the ranked set is
	// the penultimate set.
	graph *graphView
	// rankAware enables the rank-aware chain-necessity rule in the cover
	// search. P1 and P2 runs set it; a P0 run keeps the per-entity answer text
	// so its support table does not move with the P1 rank vocabulary.
	rankAware bool
	// reference is the bound reference a pair answer reads, with its members.
	reference        *iocontracts.BindingRef
	referenceMembers []uuid.UUID
	// answerMeasurement is the measurement an admissible choice fact may not
	// state: the answer's own measurement, when the meaning has one.
	answerMeasurement string
	// axis is the directed program axis of a face-axis angle answer.
	axis string
	// rankMeasurement and rankDirection are the declared order of a rank
	// answer. The question names both, and the answer is the 1-based position.
	rankMeasurement string
	rankDirection   string
	// probePoint is the point a membership task names, when it names one.
	probePoint *iocontracts.Point3D
}

// candidateRow is one entity and its canonical same_answer key.
type candidateRow struct {
	entityKey  uuid.UUID
	entityType iocontracts.CADGraphEntityType
	text       string
	answer     iocontracts.AnswerValue
	subject    uuid.UUID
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
	return p.rows[index].answer
}

// tolerance is the gold answer's grading tolerance: half a unit in the last
// place its stated precision reaches (DS-REQ-14). The place is derived from the
// value and the precision, never from the printed text: canonical text strips
// trailing zeros, so a value of 2 prints as "2" and would otherwise claim the
// units place and a tolerance of 0.5. It belongs to the chosen answer, not to
// the projection: two candidates with different precision have different last
// stated places. An exact answer has no tolerance.
func (p *projection) tolerance(index int) iocontracts.AnswerTolerance {
	unit := string(p.unit)
	value := ""
	switch p.rows[index].answer.ValueKind {
	case "number":
		number, err := strconv.ParseFloat(p.rows[index].text, 64)
		if err != nil {
			return iocontracts.AnswerTolerance{ValueKind: iocontracts.ToleranceExact}
		}
		value = toleranceText(number)
	case "point":
		if p.rows[index].answer.Point != nil {
			point := *p.rows[index].answer.Point
			value = coarsestToleranceText(point.X, point.Y, point.Z)
		}
	case "bounding_box":
		if p.rows[index].answer.BoundingBox != nil {
			box := *p.rows[index].answer.BoundingBox
			value = coarsestToleranceText(box.Min.X, box.Min.Y, box.Min.Z, box.Max.X, box.Max.Y, box.Max.Z)
		}
	default:
		return iocontracts.AnswerTolerance{ValueKind: iocontracts.ToleranceExact}
	}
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

// answerSupportFor maps an answer meaning and target category to the graph
// reading of one candidate (b-answer-semantics.md#answer-resolver).
func answerSupportFor(category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) (answerSupport, bool) {
	switch {
	case meaning == iocontracts.AnswerVolume && category == iocontracts.TargetSolidState:
		return answerSupport{valueKind: answerScalar, measurement: iocontracts.MeasureVolume, unit: iocontracts.UnitCubicMillimetre, evidenceRule: "volume"}, true
	case meaning == iocontracts.AnswerVolume && category == iocontracts.TargetRegion:
		return answerSupport{valueKind: answerScalar, measurement: iocontracts.MeasureVolume, unit: iocontracts.UnitCubicMillimetre, evidenceRule: "volume"}, true
	case meaning == iocontracts.AnswerVolume && category == iocontracts.TargetFeature:
		// A feature's volume is the positive volume of the region it adds or
		// removes, not the operation's signed material change (DS-REQ-48).
		return answerSupport{valueKind: answerScalar, measurement: iocontracts.MeasureVolume, unit: iocontracts.UnitCubicMillimetre, evidenceRule: "volume"}, true
	case meaning == iocontracts.AnswerArea && category == iocontracts.TargetFace:
		return answerSupport{valueKind: answerScalar, measurement: iocontracts.MeasureArea, unit: iocontracts.UnitSquareMillimetre, evidenceRule: "area"}, true
	case meaning == iocontracts.AnswerArea && category == iocontracts.TargetCadQueryProfile:
		return answerSupport{valueKind: answerScalar, measurement: iocontracts.MeasureArea, unit: iocontracts.UnitSquareMillimetre, evidenceRule: "area"}, true
	case meaning == iocontracts.AnswerLength && category == iocontracts.TargetEdge:
		return answerSupport{valueKind: answerScalar, measurement: iocontracts.MeasureLength, unit: iocontracts.UnitMillimetre, evidenceRule: "length"}, true
	case meaning == iocontracts.AnswerCount && category == iocontracts.TargetSolidState:
		return answerSupport{valueKind: answerInteger, measurement: iocontracts.MeasureFaceCount, unit: iocontracts.UnitUnitless, evidenceRule: "face_count"}, true
	case meaning == iocontracts.AnswerCount && category == iocontracts.TargetFace:
		// A face's count is its number of boundary edges (capability-coverage.md).
		return answerSupport{valueKind: answerInteger, measurement: iocontracts.MeasureEdgeCount, unit: iocontracts.UnitUnitless, evidenceRule: "edge_count"}, true
	case meaning == iocontracts.AnswerCount && category == iocontracts.TargetCadQuerySelectorResult:
		return answerSupport{valueKind: answerInteger, measurement: iocontracts.MeasureSelectedCount, unit: iocontracts.UnitUnitless, evidenceRule: "selected_count"}, true
	case meaning == iocontracts.AnswerMembership && category == iocontracts.TargetSolidState:
		return answerSupport{valueKind: answerBoolean, unit: iocontracts.UnitUnitless, evidenceRule: "membership"}, true
	case meaning == iocontracts.AnswerPosition && category == iocontracts.TargetSolidState:
		return answerSupport{valueKind: answerPoint, measurement: iocontracts.MeasureCentroid, unit: iocontracts.UnitMillimetre, evidenceRule: "centroid", pointKind: "solid_state_centroid"}, true
	case meaning == iocontracts.AnswerPosition && category == iocontracts.TargetFace:
		return answerSupport{valueKind: answerPoint, measurement: iocontracts.MeasureCentroid, unit: iocontracts.UnitMillimetre, evidenceRule: "centroid", pointKind: "face_centroid"}, true
	case meaning == iocontracts.AnswerPosition && category == iocontracts.TargetEdge:
		return answerSupport{valueKind: answerPoint, measurement: iocontracts.MeasureCentroid, unit: iocontracts.UnitMillimetre, evidenceRule: "centroid", pointKind: "edge_centroid"}, true
	case meaning == iocontracts.AnswerPosition && category == iocontracts.TargetVertex:
		return answerSupport{valueKind: answerPoint, measurement: iocontracts.MeasureCentroid, unit: iocontracts.UnitMillimetre, evidenceRule: "centroid", pointKind: "vertex_point"}, true
	case meaning == iocontracts.AnswerPosition && category == iocontracts.TargetRegion:
		return answerSupport{valueKind: answerPoint, measurement: iocontracts.MeasureCentroid, unit: iocontracts.UnitMillimetre, evidenceRule: "centroid", pointKind: "region_centroid"}, true
	case meaning == iocontracts.AnswerExtent && category == iocontracts.TargetSolidState:
		return answerSupport{valueKind: answerBox, measurement: iocontracts.MeasureBoundingBox, unit: iocontracts.UnitMillimetre, evidenceRule: "bounding_box"}, true
	case meaning == iocontracts.AnswerMaterialChange && category == iocontracts.TargetOperation:
		return answerSupport{valueKind: answerScalar, measurement: iocontracts.MeasureVolumeChange, unit: iocontracts.UnitCubicMillimetre, evidenceRule: "volume_change"}, true
	case meaning == iocontracts.AnswerTopologyChange && category == iocontracts.TargetOperation:
		return answerSupport{valueKind: answerTopology, measurement: iocontracts.MeasureTopologyChange, unit: iocontracts.UnitUnitless, evidenceRule: "topology_change"}, true
	case meaning == iocontracts.AnswerRank && category == iocontracts.TargetFace:
		return answerSupport{valueKind: answerInteger, measurement: iocontracts.MeasureArea, unit: iocontracts.UnitUnitless, evidenceRule: "rank"}, true
	case meaning == iocontracts.AnswerRank && category == iocontracts.TargetEdge:
		return answerSupport{valueKind: answerInteger, measurement: iocontracts.MeasureLength, unit: iocontracts.UnitUnitless, evidenceRule: "rank"}, true
	case meaning == iocontracts.AnswerRank && category == iocontracts.TargetFeature:
		return answerSupport{valueKind: answerInteger, measurement: iocontracts.MeasureVolume, unit: iocontracts.UnitUnitless, evidenceRule: "rank"}, true
	case meaning == iocontracts.AnswerDistance && category == iocontracts.TargetFace:
		return answerSupport{valueKind: answerPairValue, measurement: iocontracts.MeasureDistance, unit: iocontracts.UnitMillimetre, evidenceRule: "distance", pair: true}, true
	case meaning == iocontracts.AnswerAngle && category == iocontracts.TargetFace:
		return answerSupport{valueKind: answerPairValue, unit: iocontracts.UnitDegree, evidenceRule: "angle", pair: true}, true
	default:
		return answerSupport{}, false
	}
}

// answerMeaningsFor is the answer meanings the P0 constructor resolves for a
// category. Identity is offered for every entity category because a choice pool
// over entities is the answer's presentation.
func answerMeaningsFor(category iocontracts.TargetCategory) []iocontracts.AnswerMeaning {
	meanings := []iocontracts.AnswerMeaning{iocontracts.AnswerIdentity}
	for _, meaning := range []iocontracts.AnswerMeaning{
		iocontracts.AnswerVolume,
		iocontracts.AnswerArea,
		iocontracts.AnswerLength,
		iocontracts.AnswerDistance,
		iocontracts.AnswerAngle,
		iocontracts.AnswerCount,
		iocontracts.AnswerRank,
		iocontracts.AnswerMembership,
		iocontracts.AnswerPosition,
		iocontracts.AnswerExtent,
		iocontracts.AnswerMaterialChange,
		iocontracts.AnswerTopologyChange,
	} {
		if _, ok := answerSupportFor(category, meaning); ok {
			meanings = append(meanings, meaning)
		}
	}
	return meanings
}

// searchableAnswerMeaningsFor is the answer meanings the clue search can
// construct for a category. A pair distance depends on a reference set a clue
// bound and is constructed through the pair path, not the ordinary search; a
// face–axis angle has a non-pair form, so it stays searchable. Identity needs at
// least five real options for a choice pool.
func searchableAnswerMeaningsFor(category iocontracts.TargetCategory, candidates int) []iocontracts.AnswerMeaning {
	meanings := make([]iocontracts.AnswerMeaning, 0, 8)
	for _, meaning := range answerMeaningsFor(category) {
		if meaning == iocontracts.AnswerIdentity && candidates < choiceMinimum {
			continue
		}
		support, ok := answerSupportFor(category, meaning)
		if ok && support.pair && meaning != iocontracts.AnswerAngle {
			continue
		}
		meanings = append(meanings, meaning)
	}
	return meanings
}

// errNoAnswerableCandidate marks a projection with no candidate in the final
// state. It is a cell-level capability miss, not a constructor defect: the seam
// filter can leave an edge or vertex category empty, and a program that does
// not build the category at all looks the same.
var errNoAnswerableCandidate = errors.New("no answerable candidate")

// projectAnswers resolves the answer of every candidate of one target category
// once. A candidate without the required graph measurement rejects the
// projection instead of dropping the candidate: a missing graph element is an
// extractor gap, not a smaller answer candidate set.
func projectAnswers(graph *graphView, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, format iocontracts.AnswerFormat) (*projection, error) {
	native, err := nativeAnswerFormat(meaning)
	if err != nil {
		return nil, err
	}
	if format != native && format != iocontracts.FormatMultipleChoice {
		return nil, fmt.Errorf("answer format %q is not the native format %q of meaning %q", format, native, meaning)
	}
	if meaning == iocontracts.AnswerIdentity {
		return projectIdentity(graph, category, format)
	}
	support, ok := answerSupportFor(category, meaning)
	if !ok {
		return nil, fmt.Errorf("answer meaning %q is not resolved for target category %q", meaning, category)
	}
	if support.pair {
		if meaning == iocontracts.AnswerAngle {
			return projectAxisAngle(graph, category, format, "+z")
		}
		return nil, fmt.Errorf("answer meaning %q needs a bound reference set", meaning)
	}
	members := graph.answerCandidates(category, support)
	if len(members) == 0 {
		return nil, fmt.Errorf("%w: target category %q has no answerable candidate in the final state", errNoAnswerableCandidate, category)
	}
	members = stableCandidateOrder(graph.programSHA256, members)
	projected := &projection{
		category:          category,
		meaning:           meaning,
		format:            format,
		unit:              support.unit,
		scoring:           scoringFor(support),
		evidenceRule:      support.evidenceRule,
		support:           support,
		answerMeasurement: string(support.measurement),
	}
	if meaning == iocontracts.AnswerMembership {
		return projectMembership(graph, category, format, nil)
	}
	if meaning == iocontracts.AnswerRank {
		return projectRank(graph, category, format, support)
	}
	for _, member := range members {
		row, err := graph.answerRow(member, support, projected.answerMeasurement)
		if err != nil {
			return nil, err
		}
		projected.rows = append(projected.rows, row)
	}
	return projected, nil
}

// projectRank resolves a rank answer: the target's 1-based position when the
// candidates are ordered by one declared measurement and direction. The order
// is declared in the question, so it is part of the answer parameter
// (task-structure.md section 2.2). The default direction is largest.
func projectRank(graph *graphView, category iocontracts.TargetCategory, format iocontracts.AnswerFormat, support answerSupport) (*projection, error) {
	measurement := rankMeasurementFor(category)
	if measurement == "" {
		return nil, fmt.Errorf("target category %q has no rank ordering measurement", category)
	}
	members := graph.answerCandidates(category, support)
	if len(members) < 2 {
		return nil, fmt.Errorf("%w: target category %q has fewer than two rank candidates", errNoAnswerableCandidate, category)
	}
	type reading struct {
		member uuid.UUID
		value  float64
	}
	readings := make([]reading, 0, len(members))
	for _, member := range members {
		value, ok := graph.orderingValue(member, measurement)
		if !ok {
			continue
		}
		readings = append(readings, reading{member: member, value: value})
	}
	if len(readings) < 2 {
		return nil, fmt.Errorf("%w: target category %q has fewer than two measurable rank candidates", errNoAnswerableCandidate, category)
	}
	sort.SliceStable(readings, func(left, right int) bool {
		if readings[left].value == readings[right].value {
			return readings[left].member.String() < readings[right].member.String()
		}
		return readings[left].value > readings[right].value
	})
	projected := &projection{
		category:        category,
		meaning:         iocontracts.AnswerRank,
		format:          format,
		unit:            iocontracts.UnitUnitless,
		scoring:         iocontracts.ScoringExact,
		evidenceRule:    "rank",
		support:         support,
		graph:           graph,
		rankMeasurement: measurement,
		rankDirection:   "largest",
	}
	for index, reading := range readings {
		position := int64(index + 1)
		projected.rows = append(projected.rows, candidateRow{
			entityKey:  reading.member,
			entityType: graph.nodes[reading.member].EntityType,
			text:       strconv.FormatInt(position, 10),
			answer:     iocontracts.AnswerValue{ValueKind: "integer", Integer: &position},
			subject:    reading.member,
		})
	}
	return projected, nil
}

// rankAnswer is the target's 1-based position in the penultimate answer candidate
// set (task-structure.md section 2.2). The set is the set the last
// target-identifying clue found, not the whole final state. The rank is exact,
// so a tie at the target's position is ambiguous and rejects the task.
func (p *projection) rankAnswer(graph *graphView, witness int, set mask) (int64, error) {
	if p.meaning != iocontracts.AnswerRank {
		return 0, fmt.Errorf("rank answer requested for answer meaning %q", p.meaning)
	}
	if p.rankMeasurement == "" || p.rankDirection == "" {
		return 0, errors.New("rank answer has no ordering measurement and direction")
	}
	if set.count() < 2 || set.count() > 10 {
		return 0, fmt.Errorf("ranked set holds %d candidates, want 2 to 10", set.count())
	}
	type reading struct {
		index int
		value float64
	}
	readings := make([]reading, 0, set.count())
	for _, index := range set.indices() {
		value, ok := graph.orderingValue(p.rows[index].entityKey, p.rankMeasurement)
		if !ok {
			return 0, fmt.Errorf("entity %s has no %s measurement", p.rows[index].entityKey, p.rankMeasurement)
		}
		readings = append(readings, reading{index: index, value: value})
	}
	sort.SliceStable(readings, func(left, right int) bool {
		if readings[left].value == readings[right].value {
			return p.rows[readings[left].index].entityKey.String() < p.rows[readings[right].index].entityKey.String()
		}
		if p.rankDirection == "smallest" {
			return readings[left].value < readings[right].value
		}
		return readings[left].value > readings[right].value
	})
	position := -1
	for index, reading := range readings {
		if reading.index == witness {
			position = index
			break
		}
	}
	if position < 0 {
		return 0, errors.New("the target is not in the ranked set")
	}
	for _, neighbour := range []int{position - 1, position + 1} {
		if neighbour < 0 || neighbour >= len(readings) {
			continue
		}
		if relativeDistance(readings[position].value, readings[neighbour].value) < predicateMargin {
			return 0, fmt.Errorf("the rank is decided by a neighbour within the clear-case margin")
		}
	}
	return int64(position + 1), nil
}

// answerTextForChain is the canonical answer text a chain produces for the
// witness. A fixed per-entity answer reads its projected row; a rank answer is
// read from the chain's penultimate set, so it is computed here.
func (p *projection) answerTextForChain(witness int, possible mask, chain []evaluatedClue) (string, bool) {
	if p.meaning != iocontracts.AnswerRank {
		return p.rows[witness].text, true
	}
	if p.graph == nil {
		return "", false
	}
	penultimate := possible.clone()
	if len(chain) > 0 {
		penultimate = applyClues(possible, chain[:len(chain)-1])
	}
	rank, err := p.rankAnswer(p.graph, witness, penultimate)
	if err != nil {
		return "", false
	}
	return strconv.FormatInt(rank, 10), true
}

// rankAnswerEvidence records the ranked set and the target's position in it, so
// the answer is reproducible without the chain. The answer-equivalent set is
// the identified target: the rank itself is one answer, not one answer per
// ranked member.
func (p *projection) rankAnswerEvidence(graph *graphView, witness int, set mask, rank int64) (iocontracts.AnswerEvidence, error) {
	entity := p.rows[witness].entityKey
	evidence := iocontracts.AnswerEvidence{
		EvidenceKind: iocontracts.EvidenceDerived,
		EvidenceRule: "rank",
		EvidenceRefs: []iocontracts.EvidenceRef{graphEntityEvidence(entity)},
	}
	for _, index := range set.indices() {
		member := p.rows[index].entityKey
		if member != entity {
			evidence.EvidenceRefs = append(evidence.EvidenceRefs, graphEntityEvidence(member))
		}
		refs, err := p.rankMemberEvidence(graph, member)
		if err != nil {
			return iocontracts.AnswerEvidence{}, err
		}
		evidence.EvidenceRefs = append(evidence.EvidenceRefs, refs...)
	}
	evidence.AnswerEquivalentSet = []iocontracts.AnswerEquivalentEntry{{
		Subject: entity.String(),
		Answer:  integerAnswer(rank),
	}}
	return evidence, nil
}

// rankMemberEvidence names the measurement row a ranked member is ordered by.
// A feature's volume is the volume of the region it removes (DS-REQ-48), so
// the row belongs to the region, not to the feature node.
func (p *projection) rankMemberEvidence(graph *graphView, member uuid.UUID) ([]iocontracts.EvidenceRef, error) {
	if p.rankMeasurement == measurementVolume && p.category == iocontracts.TargetFeature {
		region, ok := graph.featureRemovedRegion(member)
		if !ok {
			return nil, fmt.Errorf("feature %s has no removed region", member)
		}
		row, ok := graph.measurement(region, iocontracts.MeasureVolume)
		if !ok {
			return nil, fmt.Errorf("region %s has no volume measurement", region)
		}
		return []iocontracts.EvidenceRef{graphEntityEvidence(region), measurementEvidence(row.MeasurementID)}, nil
	}
	row, ok := graph.measurement(member, measureForName(p.rankMeasurement))
	if !ok {
		// The ordering value is derived and has no stored row; the entity
		// reference and the rule are the evidence.
		return nil, nil
	}
	return []iocontracts.EvidenceRef{measurementEvidence(row.MeasurementID)}, nil
}

func integerAnswer(value int64) iocontracts.AnswerValue {
	return iocontracts.AnswerValue{ValueKind: "integer", Integer: &value}
}

// rankMeasurementFor is the per-entity scalar a rank answer orders for one
// category. A feature is ordered by its removed-material volume (DS-REQ-48).
func rankMeasurementFor(category iocontracts.TargetCategory) string {
	switch category {
	case iocontracts.TargetFace:
		return measurementArea
	case iocontracts.TargetEdge:
		return measurementLength
	case iocontracts.TargetFeature:
		return measurementVolume
	default:
		return ""
	}
}

// projectMembership resolves a membership answer. point selects the probe the
// question names; a nil point takes the stable first surviving probe of each
// state.
func projectMembership(graph *graphView, category iocontracts.TargetCategory, format iocontracts.AnswerFormat, point *iocontracts.Point3D) (*projection, error) {
	if category != iocontracts.TargetSolidState {
		return nil, fmt.Errorf("a membership answer needs a solid-state target, not %q", category)
	}
	members := graph.candidates(category)
	if len(members) == 0 {
		return nil, fmt.Errorf("%w: target category %q has no candidate in the final state", errNoAnswerableCandidate, category)
	}
	members = stableCandidateOrder(graph.programSHA256, members)
	projected := &projection{
		category:     category,
		meaning:      iocontracts.AnswerMembership,
		format:       format,
		unit:         iocontracts.UnitUnitless,
		scoring:      iocontracts.ScoringExact,
		evidenceRule: "membership",
		support:      answerSupport{valueKind: answerBoolean, unit: iocontracts.UnitUnitless, evidenceRule: "membership"},
		probePoint:   point,
	}
	for _, member := range members {
		evidence, ok := graph.pointProbeEvidenceNear(member, point)
		if !ok {
			continue
		}
		inside := strings.EqualFold(evidence.location, "inside")
		text := strconv.FormatBool(inside)
		projected.rows = append(projected.rows, candidateRow{
			entityKey:  member,
			entityType: iocontracts.CADGraphEntitySolidState,
			text:       text,
			answer:     iocontracts.AnswerValue{ValueKind: "boolean", Boolean: &inside},
			subject:    member,
		})
	}
	if len(projected.rows) == 0 {
		return nil, fmt.Errorf("no solid state has the requested point probe")
	}
	return projected, nil
}

// projectIdentity projects one row per entity. The answer is the entity itself,
// so every candidate is its own same_answer group.
func projectIdentity(graph *graphView, category iocontracts.TargetCategory, format iocontracts.AnswerFormat) (*projection, error) {
	members := graph.candidates(category)
	if len(members) == 0 {
		return nil, fmt.Errorf("%w: target category %q has no candidate in the final state", errNoAnswerableCandidate, category)
	}
	members = stableCandidateOrder(graph.programSHA256, members)
	projected := &projection{
		category:     category,
		meaning:      iocontracts.AnswerIdentity,
		format:       format,
		unit:         iocontracts.UnitUnitless,
		scoring:      iocontracts.ScoringExact,
		evidenceRule: "identity",
		support:      answerSupport{valueKind: answerEntity},
	}
	for _, member := range members {
		entity := graph.nodes[member]
		row := candidateRow{
			entityKey:  member,
			entityType: entity.EntityType,
			text:       entity.EntityKey.String(),
			answer: iocontracts.AnswerValue{
				ValueKind: "entity",
				Entity: &iocontracts.EntityAnswer{
					EntityKey:  entity.EntityKey,
					EntityType: entity.EntityType,
				},
			},
			subject: member,
		}
		projected.rows = append(projected.rows, row)
	}
	return projected, nil
}

// projectAxisAngle projects a face–axis angle: the angle between each face's
// outward normal and one directed program axis (DS-REQ-39).
func projectAxisAngle(graph *graphView, category iocontracts.TargetCategory, format iocontracts.AnswerFormat, axis string) (*projection, error) {
	if category != iocontracts.TargetFace {
		return nil, fmt.Errorf("a face-axis angle needs a face target, not %q", category)
	}
	axisVector, ok := programAxis(axis)
	if !ok {
		return nil, fmt.Errorf("program axis %q is not defined", axis)
	}
	members := graph.candidates(category)
	if len(members) == 0 {
		return nil, fmt.Errorf("%w: target category %q has no candidate in the final state", errNoAnswerableCandidate, category)
	}
	members = stableCandidateOrder(graph.programSHA256, members)
	projected := &projection{
		category:     category,
		meaning:      iocontracts.AnswerAngle,
		format:       format,
		unit:         iocontracts.UnitDegree,
		scoring:      iocontracts.ScoringNumericTolerance,
		evidenceRule: "angle",
		support:      answerSupport{valueKind: answerPairValue, unit: iocontracts.UnitDegree, evidenceRule: "angle"},
		axis:         axis,
	}
	for _, member := range members {
		normal, ok := graph.faceNormal(member)
		if !ok {
			// A curved face has no single outward normal, so the angle is not
			// measurable. It stays a candidate with its own answer key and can
			// never equal a measured angle.
			projected.rows = append(projected.rows, unmeasuredRow(member, iocontracts.CADGraphEntityFace))
			continue
		}
		value := angleDegrees(normal, axisVector)
		text := canonicalAnswerText(value)
		projected.rows = append(projected.rows, candidateRow{
			entityKey:  member,
			entityType: iocontracts.CADGraphEntityFace,
			text:       text,
			answer:     numberAnswer(text),
			subject:    member,
		})
	}
	return projected, nil
}

// projectPairAnswers resolves a pair answer against one bound reference set. The
// reference is the set a clue bound; the answer is the distance or angle to its
// nearest member.
func projectPairAnswers(graph *graphView, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, format iocontracts.AnswerFormat, reference iocontracts.BindingRef, members []uuid.UUID) (*projection, error) {
	support, ok := answerSupportFor(category, meaning)
	if !ok || !support.pair {
		return nil, fmt.Errorf("answer meaning %q is not a pair answer for %q", meaning, category)
	}
	if len(members) == 0 {
		return nil, fmt.Errorf("the pair answer has an empty reference set")
	}
	candidates := graph.candidates(category)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("%w: target category %q has no candidate in the final state", errNoAnswerableCandidate, category)
	}
	candidates = stableCandidateOrder(graph.programSHA256, candidates)
	sort.Slice(members, func(left, right int) bool { return members[left].String() < members[right].String() })
	projected := &projection{
		category:          category,
		meaning:           meaning,
		format:            format,
		unit:              support.unit,
		scoring:           iocontracts.ScoringNumericTolerance,
		evidenceRule:      support.evidenceRule,
		support:           support,
		reference:         &reference,
		referenceMembers:  members,
		answerMeasurement: string(support.measurement),
	}
	for _, member := range candidates {
		text, ok := graph.pairAnswerText(member, meaning, members)
		if !ok {
			projected.rows = append(projected.rows, unmeasuredRow(member, iocontracts.CADGraphEntityType(category)))
			continue
		}
		projected.rows = append(projected.rows, candidateRow{
			entityKey:  member,
			entityType: iocontracts.CADGraphEntityType(category),
			text:       text,
			answer:     numberAnswer(text),
			subject:    member,
		})
	}
	return projected, nil
}

// unmeasuredAnswerText is the answer key of a candidate whose predicate the
// graph cannot measure. It is a key of its own, never equal to a measured
// answer, and the search rejects it as a witness.
const unmeasuredAnswerText = "unmeasured"

func unmeasuredRow(entity uuid.UUID, entityType iocontracts.CADGraphEntityType) candidateRow {
	return candidateRow{entityKey: entity, entityType: entityType, text: unmeasuredAnswerText, subject: entity}
}

// answerRow resolves one candidate's answer for a single-entity meaning.
func (graph *graphView) answerRow(member uuid.UUID, support answerSupport, answerMeasurement string) (candidateRow, error) {
	entity := graph.nodes[member]
	row := candidateRow{
		entityKey:  member,
		entityType: entity.EntityType,
		subject:    member,
	}
	switch support.valueKind {
	case answerScalar:
		value, ok := graph.orderingValue(member, string(support.measurement))
		if !ok {
			return candidateRow{}, fmt.Errorf("entity %s has no %s measurement", member, support.measurement)
		}
		text := canonicalAnswerText(value)
		row.text = text
		row.answer = numberAnswer(text)
	case answerInteger:
		value, ok := graph.measuredValue(member, string(support.measurement))
		if !ok {
			return candidateRow{}, fmt.Errorf("entity %s has no %s measurement", member, support.measurement)
		}
		integer := int64(math.Round(value))
		row.text = strconv.FormatInt(integer, 10)
		row.answer = iocontracts.AnswerValue{ValueKind: "integer", Integer: &integer}
	case answerBoolean:
		evidence, ok := graph.pointProbeEvidence(member)
		if !ok {
			return candidateRow{}, fmt.Errorf("solid state %s has no surviving point probe", member)
		}
		inside := strings.EqualFold(evidence.location, "inside")
		row.text = strconv.FormatBool(inside)
		row.answer = iocontracts.AnswerValue{ValueKind: "boolean", Boolean: &inside}
	case answerPoint:
		point, ok := graph.measuredPoint(member, support.measurement)
		if !ok {
			return candidateRow{}, fmt.Errorf("entity %s has no %s point measurement", member, support.measurement)
		}
		row.text = pointKey(point)
		row.answer = iocontracts.AnswerValue{ValueKind: "point", Point: &point}
	case answerBox:
		box, ok := graph.measuredBox(member, support.measurement)
		if !ok {
			return candidateRow{}, fmt.Errorf("entity %s has no %s measurement", member, support.measurement)
		}
		row.text = boxKey(box)
		row.answer = iocontracts.AnswerValue{ValueKind: "bounding_box", BoundingBox: &box}
	case answerTopology:
		delta, ok := graph.topologyDelta(member)
		if !ok {
			return candidateRow{}, fmt.Errorf("operation %s has no topology change", member)
		}
		value, category := topologyComponent(delta)
		row.text = strconv.FormatInt(value, 10)
		row.answer = iocontracts.AnswerValue{ValueKind: "integer", Integer: &value}
		row.subject = member
		_ = category
	default:
		return candidateRow{}, fmt.Errorf("answer kind %q is not resolved for one candidate", support.valueKind)
	}
	return row, nil
}

func scoringFor(support answerSupport) iocontracts.ScoringRule {
	switch support.valueKind {
	case answerScalar, answerPoint, answerBox, answerPairValue:
		return iocontracts.ScoringNumericTolerance
	default:
		return iocontracts.ScoringExact
	}
}

func numberAnswer(text string) iocontracts.AnswerValue {
	return iocontracts.AnswerValue{ValueKind: "number", NumberText: &text}
}

// answerEvidence builds the typed evidence for the answer of one row: the
// entity, the graph row or derived rule, the remaining answer candidate set,
// and the point probe when the meaning is membership.
func (p *projection) answerEvidence(graph *graphView, witness int, remaining mask) (iocontracts.AnswerEvidence, error) {
	entity := p.rows[witness].entityKey
	evidence := iocontracts.AnswerEvidence{
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: p.evidenceRule,
	}
	refs := []iocontracts.EvidenceRef{graphEntityEvidence(entity)}
	switch p.meaning {
	case iocontracts.AnswerIdentity:
		refs = []iocontracts.EvidenceRef{graphEntityEvidence(entity)}
	case iocontracts.AnswerMembership:
		probe, ok := graph.pointProbeEvidenceNear(entity, p.probePoint)
		if !ok {
			return iocontracts.AnswerEvidence{}, fmt.Errorf("solid state %s has no surviving point probe", entity)
		}
		evidence.EvidenceRule = "membership"
		evidence.PointProbe = &iocontracts.AnswerPointProbe{
			Point:                 probe.point,
			Location:              probe.location,
			DistanceToFaceSurface: probe.distance,
			Classifier:            probe.classifier,
			Margin:                probe.margin,
		}
		refs = append(refs, graphEntityEvidence(probe.probeKey))
	case iocontracts.AnswerDistance:
		refs = p.pairEvidenceRefs(graph, entity, refs)
		evidence.EvidenceKind = iocontracts.EvidenceMeasured
		evidence.EvidenceRule = "distance"
	case iocontracts.AnswerAngle:
		if p.axis != "" {
			evidence.EvidenceKind = iocontracts.EvidenceDerived
			evidence.EvidenceRule = "angle"
			evidence.EvidenceRefs = refs
			evidence.AnswerEquivalentSet = equivalentEntries(p, remaining)
			return evidence, nil
		}
		evidence.EvidenceKind = iocontracts.EvidenceDerived
		evidence.EvidenceRule = "angle"
		refs = p.pairEvidenceRefs(graph, entity, refs)
	case iocontracts.AnswerRank:
		evidence.EvidenceKind = iocontracts.EvidenceDerived
		evidence.EvidenceRule = "rank"
		if row, ok := graph.measurement(entity, measureForName(p.rankMeasurement)); ok {
			refs = append(refs, measurementEvidence(row.MeasurementID))
		}
	case iocontracts.AnswerTopologyChange:
		row, ok := graph.measurement(entity, iocontracts.MeasureTopologyChange)
		if !ok {
			return iocontracts.AnswerEvidence{}, fmt.Errorf("operation %s has no topology change row", entity)
		}
		refs = append(refs, measurementEvidence(row.MeasurementID))
	case iocontracts.AnswerVolume:
		if p.category == iocontracts.TargetFeature {
			region, ok := graph.featureRemovedRegion(entity)
			if !ok {
				return iocontracts.AnswerEvidence{}, fmt.Errorf("feature %s has no removed region", entity)
			}
			row, ok := graph.measurement(region, iocontracts.MeasureVolume)
			if !ok {
				return iocontracts.AnswerEvidence{}, fmt.Errorf("feature region %s has no volume row", region)
			}
			refs = append(refs, graphEntityEvidence(region), measurementEvidence(row.MeasurementID))
			break
		}
		row, ok := graph.measurement(entity, p.support.measurement)
		if !ok {
			return iocontracts.AnswerEvidence{}, fmt.Errorf("entity %s has no %s row", entity, p.support.measurement)
		}
		refs = append(refs, measurementEvidence(row.MeasurementID))
	default:
		row, ok := graph.measurement(entity, p.support.measurement)
		if !ok {
			return iocontracts.AnswerEvidence{}, fmt.Errorf("entity %s has no %s row", entity, p.support.measurement)
		}
		refs = append(refs, measurementEvidence(row.MeasurementID))
	}
	evidence.EvidenceRefs = refs
	evidence.AnswerEquivalentSet = equivalentEntries(p, remaining)
	return evidence, nil
}

// pairEvidenceRefs appends the reference entities and the pair row when the
// resolver found one. A derived angle has no stored row, so its evidence is the
// rule and the two entities.
func (p *projection) pairEvidenceRefs(graph *graphView, entity uuid.UUID, refs []iocontracts.EvidenceRef) []iocontracts.EvidenceRef {
	members := append([]uuid.UUID{}, p.referenceMembers...)
	sort.Slice(members, func(left, right int) bool { return members[left].String() < members[right].String() })
	for _, member := range members {
		refs = append(refs, graphEntityEvidence(member))
	}
	if p.meaning == iocontracts.AnswerDistance && len(members) > 0 {
		if row, ok := graph.pairDistanceRow(entity, members); ok {
			refs = append(refs, measurementEvidence(row.MeasurementID))
		}
	}
	return refs
}

func equivalentEntries(p *projection, remaining mask) []iocontracts.AnswerEquivalentEntry {
	entries := make([]iocontracts.AnswerEquivalentEntry, 0, remaining.count())
	for _, index := range remaining.indices() {
		entries = append(entries, iocontracts.AnswerEquivalentEntry{
			Subject: p.rows[index].entityKey.String(),
			Answer:  p.answerValue(index),
		})
	}
	return entries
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

// canonicalAnswerText formats a measurement value at the default precision as
// plain decimal text with no exponent (DS-REQ-14).
func canonicalAnswerText(value float64) string {
	return shared.CanonicalDecimalText(value, shared.AnswerSignificantFigures)
}

// toleranceText is the absolute tolerance of one value: half a unit in the last
// place the default precision states for it.
func toleranceText(value float64) string {
	return halfUnitText(lastStatedPlace(value))
}

// coarsestToleranceText is the largest component tolerance of a point or a
// bounding box. The answer carries one tolerance, so the component with the
// coarsest stated place sets it.
func coarsestToleranceText(values ...float64) string {
	place := lastStatedPlace(values[0])
	for _, value := range values[1:] {
		if candidate := lastStatedPlace(value); candidate > place {
			place = candidate
		}
	}
	return halfUnitText(place)
}

// lastStatedPlace is the decimal exponent of the last place the default
// precision states for a number. It rounds first, so 9.9999 states the
// hundredths place of 10.00, not the ten-thousandths place of 9.999.
func lastStatedPlace(value float64) int {
	rounded := strconv.FormatFloat(value, 'e', shared.AnswerSignificantFigures-1, 64)
	index := strings.IndexAny(rounded, "eE")
	exponent, err := strconv.Atoi(rounded[index+1:])
	if err != nil {
		return -(shared.AnswerSignificantFigures - 1)
	}
	return exponent - (shared.AnswerSignificantFigures - 1)
}

// halfUnitText is half a unit in the given decimal place, as canonical text.
func halfUnitText(place int) string {
	return strconv.FormatFloat(0.5*math.Pow(10, float64(place)), 'f', -1, 64)
}

// samePoint is the canonical point equality a probe selection uses.
func samePoint(left, right iocontracts.Point3D) bool {
	return canonicalAnswerText(left.X) == canonicalAnswerText(right.X) &&
		canonicalAnswerText(left.Y) == canonicalAnswerText(right.Y) &&
		canonicalAnswerText(left.Z) == canonicalAnswerText(right.Z)
}

// pointKey is the same_answer key of a point: its components at the answer
// precision, component by component.
func pointKey(point iocontracts.Point3D) string {
	return canonicalAnswerText(point.X) + "\x00" + canonicalAnswerText(point.Y) + "\x00" + canonicalAnswerText(point.Z)
}

// boxKey is the same_answer key of a bounding box.
func boxKey(box iocontracts.BoundingBox) string {
	return pointKey(box.Min) + "\x00" + pointKey(box.Max)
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
