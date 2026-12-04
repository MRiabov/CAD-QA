package construct_task_definitions

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// The choice alphabet is fixed A..G (b-answer-semantics.md).
const (
	choiceMinimum = 5
	choiceMaximum = 7
)

var choiceLabels = []string{"A", "B", "C", "D", "E", "F", "G"}

// choiceLabelSalt domain-separates the hash that orders the final pool from the
// hash that selects it. Without it an inserted gold candidate, whose selection
// hash is larger than every kept hash by construction, always sorts last.
const choiceLabelSalt = "choice-label"

// choiceGroup is one distinct answer in the penultimate set.
type choiceGroup struct {
	text      string
	answer    iocontracts.AnswerValue
	subject   uuid.UUID
	rowIndex  int
	hash      string
	labelHash string
}

// buildChoicePool builds the P0 multiple-choice pool from the penultimate
// answer candidate set under MC-15. It returns the pool and the label of the
// gold answer. An identity entry's description point is the subject's centroid;
// a pool with fewer than five real entries, an entry whose centroid or fact is
// missing, or two entries whose description keys collide is rejected by
// choice_pool_valid.
func (p *constructionPass) buildChoicePool(projected *projection, chain []evaluatedClue, witness int, penultimate mask, taskID string) ([]iocontracts.ChoicePoolEntry, string, *rejection) {
	if rejected := choiceSetShortcut(projected, chain); rejected != nil {
		return nil, "", rejected
	}
	groups := distinctChoiceGroups(projected, penultimate)
	if len(groups) < choiceMinimum {
		return nil, "", &rejection{
			reason: "choice_pool_valid",
			detail: fmt.Sprintf("the penultimate set holds %d distinct answers, want at least %d", len(groups), choiceMinimum),
		}
	}
	goldText := projected.rows[witness].text
	groups = selectChoiceGroups(groups, taskID, goldText)

	identity := projected.meaning == iocontracts.AnswerIdentity
	var factSet []evaluatedClue
	var factKinds []choiceFactKind
	if !identity {
		var err error
		factSet, err = p.evaluatedFactSet(projected)
		if err != nil {
			return nil, "", &rejection{reason: "internal", detail: err.Error()}
		}
		factKinds = choiceFactKinds(chain, projected)
	}
	entryRows := make([]int, 0, len(groups))
	for _, group := range groups {
		entryRows = append(entryRows, group.rowIndex)
	}
	pool := make([]iocontracts.ChoicePoolEntry, 0, len(groups))
	seenFacts := map[string]string{}
	seenPoints := map[string]string{}
	goldLabel := ""
	for index, group := range groups {
		subject := group.subject
		if subject == uuid.Nil {
			subject = projected.rows[group.rowIndex].entityKey
		}
		entry := iocontracts.ChoicePoolEntry{
			Label:            choiceLabels[index],
			Candidate:        group.answer,
			SubjectEntityKey: pointerTo(subject),
		}
		if identity {
			point, ok := p.graph.measuredPoint(subject, iocontracts.MeasureCentroid)
			if !ok {
				return nil, "", &rejection{
					reason: "choice_pool_valid",
					detail: fmt.Sprintf("pool entry %s has no centroid measurement", choiceLabels[index]),
				}
			}
			key := pointKey(point)
			if previous, ok := seenPoints[key]; ok {
				return nil, "", &rejection{
					reason: "choice_pool_valid",
					detail: fmt.Sprintf("pool entries %s and %s share a centroid at the stated precision", previous, choiceLabels[index]),
				}
			}
			seenPoints[key] = choiceLabels[index]
			entry.DescriptionPoint = &point
		} else {
			facts := choiceFacts(factSet, factKinds, group.rowIndex, entryRows, projected.answerMeasurement)
			if len(facts) == 0 {
				return nil, "", &rejection{
					reason: "choice_pool_valid",
					detail: "a pool entry has no typed distinguishing fact",
				}
			}
			signature, err := choiceFactSignature(facts)
			if err != nil {
				return nil, "", &rejection{reason: "internal", detail: err.Error()}
			}
			if previous, ok := seenFacts[signature]; ok {
				return nil, "", &rejection{
					reason: "choice_pool_valid",
					detail: fmt.Sprintf("pool entries %s and %s share every distinguishing fact", previous, choiceLabels[index]),
				}
			}
			seenFacts[signature] = choiceLabels[index]
			entry.DistinguishingFacts = facts
		}
		pool = append(pool, entry)
		if group.text == goldText {
			goldLabel = choiceLabels[index]
		}
	}
	if goldLabel == "" {
		return nil, "", &rejection{reason: "choice_pool_valid", detail: "the gold candidate is not in the pool"}
	}
	return pool, goldLabel, nil
}

// choiceSetShortcut reports a multiple-choice task whose option list answers its
// last (discriminating) clue by itself, so the answer is selectable from the
// choices without the program. The pool is the penultimate answer candidate set,
// so every option already satisfies every earlier clue; only the last clue
// selects among them. An identity choice description prints the candidate's
// centroid point, so a last property threshold or range over X, Y, or Z, or a
// last aggregation over them, is readable from the printed coordinates. A
// non-identity choice candidate prints the answer value, so an extreme over that
// same measurement reads the largest or smallest option. A rank answer's options
// are ordinal positions, not the ranked measurement, so a rank aggregation is
// not exposed there. The record is a choice-set shortcut, not an R-5 pass
// (shortcut-resistance.md, Gold-task review).
func choiceSetShortcut(projected *projection, chain []evaluatedClue) *rejection {
	if projected.format != iocontracts.FormatMultipleChoice || len(chain) == 0 {
		return nil
	}
	last := chain[len(chain)-1].fact.check
	if projected.meaning == iocontracts.AnswerIdentity {
		if property := last.Property; property != nil && isCoordinateMeasurement(property.Measurement) {
			return &rejection{
				reason: "choice_set_shortcut",
				detail: fmt.Sprintf("an identity choice description prints every candidate's centroid, so the last clue's property predicate on %s is readable from the choices", property.Measurement),
			}
		}
		if aggregation := last.Aggregation; aggregation != nil && isCoordinateMeasurement(aggregation.Measurement) {
			return &rejection{
				reason: "choice_set_shortcut",
				detail: fmt.Sprintf("an identity choice description prints every candidate's centroid, so the last clue's aggregation over %s is readable from the choices", aggregation.Measurement),
			}
		}
	}
	if aggregation := last.Aggregation; aggregation != nil &&
		aggregation.AggregationKind == "extreme" &&
		projected.meaning != iocontracts.AnswerRank &&
		aggregation.Measurement == projected.answerMeasurement {
		return &rejection{
			reason: "choice_set_shortcut",
			detail: fmt.Sprintf("a choice candidate prints the %s value, so an extreme over the same measurement is readable from the choices", aggregation.Measurement),
		}
	}
	return nil
}

func isCoordinateMeasurement(measurement string) bool {
	switch measurement {
	case "centroid_x", "centroid_y", "centroid_z":
		return true
	default:
		return false
	}
}

// selectChoiceGroups applies the >7 rule: it hashes each group by the task and
// the group's answer text, keeps the seven smallest hashes, and replaces the
// largest kept hash with the gold group when the gold group fell outside. It
// then orders the final pool by a domain-separated label hash, so the selected
// order and the label order are independent and the gold position is uniform.
func selectChoiceGroups(groups []choiceGroup, taskID, goldText string) []choiceGroup {
	for index := range groups {
		groups[index].hash = string(shared.SHA256Bytes([]byte(taskID + "\x00" + groups[index].text)))
		groups[index].labelHash = string(shared.SHA256Bytes([]byte(taskID + "\x00" + choiceLabelSalt + "\x00" + groups[index].text)))
	}
	if len(groups) > choiceMaximum {
		sort.SliceStable(groups, func(left, right int) bool { return groups[left].hash < groups[right].hash })
		kept := append([]choiceGroup{}, groups[:choiceMaximum]...)
		if !containsChoiceGroup(kept, goldText) {
			// Replace the kept candidate with the largest hash by the gold group.
			largest := 0
			for index := range kept {
				if kept[index].hash > kept[largest].hash {
					largest = index
				}
			}
			for _, group := range groups {
				if group.text == goldText {
					kept[largest] = group
					break
				}
			}
		}
		groups = kept
	}
	sort.SliceStable(groups, func(left, right int) bool { return groups[left].labelHash < groups[right].labelHash })
	return groups
}

func containsChoiceGroup(groups []choiceGroup, text string) bool {
	for _, group := range groups {
		if group.text == text {
			return true
		}
	}
	return false
}

// distinctChoiceGroups keeps one representative per same_answer group, in
// stable candidate order.
func distinctChoiceGroups(projected *projection, rows mask) []choiceGroup {
	groups := make([]choiceGroup, 0, rows.count())
	seen := map[string]struct{}{}
	for _, index := range rows.indices() {
		text := projected.rows[index].text
		if _, ok := seen[text]; ok {
			continue
		}
		seen[text] = struct{}{}
		groups = append(groups, choiceGroup{
			text:     text,
			answer:   projected.answerValue(index),
			subject:  projected.rows[index].subject,
			rowIndex: index,
		})
	}
	return groups
}

// choiceFactKind is one fact shape the chain uses. A choice description may use
// the same typed checks the chain's clues use, evaluated on the pool entry.
type choiceFactKind struct {
	valueKind   string
	feature     string
	measurement string
	relation    string
	axis        string
	fact        iocontracts.ChoiceFact
}

// choiceFactKinds is the closed set of fact shapes one chain admits. The choice
// descriptions use these shapes, so a pool entry is described by the same
// vocabulary the clues narrowed with, not by free prose.
func choiceFactKinds(chain []evaluatedClue, projected *projection) []choiceFactKind {
	factKinds := make([]choiceFactKind, 0, len(chain))
	add := func(factKind choiceFactKind) {
		for _, existing := range factKinds {
			if existing == factKind {
				return
			}
		}
		factKinds = append(factKinds, factKind)
	}
	for _, clue := range chain {
		check := clue.fact.check
		switch {
		case check.Categorical != nil:
			add(choiceFactKind{valueKind: "categorical", feature: check.Categorical.Feature})
		case check.Property != nil:
			if check.Property.Measurement == projected.answerMeasurement {
				continue
			}
			add(choiceFactKind{valueKind: "property", measurement: check.Property.Measurement, axis: derefText(check.Property.Axis)})
		case check.Comparison != nil:
			if check.Comparison.Measurement == projected.answerMeasurement {
				continue
			}
			add(choiceFactKind{valueKind: "comparison", measurement: check.Comparison.Measurement})
		case check.Relation != nil:
			add(choiceFactKind{valueKind: "relation", relation: check.Relation.RelationType})
		case check.AngleRelation != nil:
			add(choiceFactKind{valueKind: "angle_relation"})
		case check.Provenance != nil:
			add(choiceFactKind{valueKind: "provenance", relation: check.Provenance.ValueKind})
		}
	}
	return factKinds
}

// choiceFacts collects the typed facts true of one pool entry, false of at
// least one other entry, and drawn from the chain's fact shapes.
func choiceFacts(factSet []evaluatedClue, factKinds []choiceFactKind, entry int, entries []int, answerMeasurement string) []iocontracts.ChoiceFact {
	facts := make([]iocontracts.ChoiceFact, 0, len(factKinds))
	seen := map[string]struct{}{}
	for _, fact := range factSet {
		if !fact.extension.has(entry) {
			continue
		}
		factKind, ok := classifyChoiceFact(fact.fact.check)
		if !ok || !containsChoiceKind(factKinds, factKind) {
			continue
		}
		if answerMeasurement != "" && factKind.measurement == answerMeasurement {
			continue
		}
		distinguishes := false
		for _, other := range entries {
			if other == entry {
				continue
			}
			if !fact.extension.has(other) {
				distinguishes = true
				break
			}
		}
		if !distinguishes {
			continue
		}
		hash := clueHash(fact.fact.check)
		if _, ok := seen[hash]; ok {
			continue
		}
		seen[hash] = struct{}{}
		facts = append(facts, factKind.fact)
	}
	sort.SliceStable(facts, func(left, right int) bool {
		return choiceFactHash(facts[left]) < choiceFactHash(facts[right])
	})
	return facts
}

func containsChoiceKind(factKinds []choiceFactKind, want choiceFactKind) bool {
	for _, factKind := range factKinds {
		if factKind.valueKind != want.valueKind {
			continue
		}
		switch factKind.valueKind {
		case "categorical":
			return factKind.feature == want.feature
		case "property", "comparison":
			return factKind.measurement == want.measurement && factKind.axis == want.axis
		case "relation":
			return factKind.relation == want.relation
		case "provenance":
			return factKind.relation == want.relation
		default:
			return true
		}
	}
	return false
}

// classifyChoiceFact turns one typed check into a choice fact and its shape key.
func classifyChoiceFact(check iocontracts.ClueCheck) (choiceFactKind, bool) {
	switch {
	case check.Categorical != nil:
		return choiceFactKind{
			valueKind: "categorical",
			feature:   check.Categorical.Feature,
			fact:      iocontracts.ChoiceFact{ValueKind: "categorical", Categorical: check.Categorical},
		}, true
	case check.Property != nil:
		return choiceFactKind{
			valueKind:   "property",
			measurement: check.Property.Measurement,
			axis:        derefText(check.Property.Axis),
			fact:        iocontracts.ChoiceFact{ValueKind: "measurement", Measurement: check.Property},
		}, true
	case check.Comparison != nil:
		return choiceFactKind{
			valueKind:   "comparison",
			measurement: check.Comparison.Measurement,
			fact:        iocontracts.ChoiceFact{ValueKind: "comparison", Comparison: check.Comparison},
		}, true
	case check.Relation != nil:
		return choiceFactKind{
			valueKind: "relation",
			relation:  check.Relation.RelationType,
			fact:      iocontracts.ChoiceFact{ValueKind: "relation", Relation: check.Relation},
		}, true
	case check.AngleRelation != nil:
		return choiceFactKind{
			valueKind: "angle_relation",
			fact:      iocontracts.ChoiceFact{ValueKind: "angle_relation", AngleRelation: check.AngleRelation},
		}, true
	case check.Provenance != nil:
		return choiceFactKind{
			valueKind: "provenance",
			relation:  check.Provenance.ValueKind,
			fact:      iocontracts.ChoiceFact{ValueKind: "provenance", Provenance: check.Provenance},
		}, true
	default:
		return choiceFactKind{}, false
	}
}

func choiceFactHash(fact iocontracts.ChoiceFact) string {
	hash, err := shared.SHA256Canonical(fact)
	if err != nil {
		return ""
	}
	return string(hash)
}

func choiceFactSignature(facts []iocontracts.ChoiceFact) (string, error) {
	hash, err := shared.SHA256Canonical(facts)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// choiceAnswerText is the canonical text of a choice candidate, used for
// construction-time comparison. An identity candidate compares by its entity
// key, which is audit data and is never rendered: the option text is the
// description 04 renders from the entry's typed facts (DS-REQ-44).
func choiceAnswerText(answer iocontracts.AnswerValue) string {
	switch answer.ValueKind {
	case "entity":
		if answer.Entity == nil {
			return ""
		}
		return answer.Entity.EntityKey.String()
	case "number":
		return derefText(answer.NumberText)
	case "integer":
		if answer.Integer == nil {
			return ""
		}
		return strconv.FormatInt(*answer.Integer, 10)
	case "boolean":
		if answer.Boolean == nil {
			return ""
		}
		return strconv.FormatBool(*answer.Boolean)
	case "point":
		if answer.Point == nil {
			return ""
		}
		return pointKey(*answer.Point)
	case "bounding_box":
		if answer.BoundingBox == nil {
			return ""
		}
		return boxKey(*answer.BoundingBox)
	default:
		return derefText(answer.Label)
	}
}
