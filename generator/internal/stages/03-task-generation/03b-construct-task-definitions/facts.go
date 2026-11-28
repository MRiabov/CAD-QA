package construct_task_definitions

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// factSpecs enumerates the clue predicates the P0-W4a vocabulary can state
// over one projection. The list is independent of the witness: a fact is a
// property of the graph, and the witness filter is applied per candidate.
func factSpecs(graph *graphView, projection *projection) ([]factSpec, error) {
	specs := make([]factSpec, 0, 64)
	specs = append(specs, categoricalSpecs(graph, projection)...)
	measurementFacts, err := measurementSpecs(graph, projection)
	if err != nil {
		return nil, err
	}
	specs = append(specs, measurementFacts...)
	specs = append(specs, relationSpecs(graph, projection)...)
	return specs, nil
}

func categoricalSpecs(graph *graphView, projection *projection) []factSpec {
	specs := make([]factSpec, 0, 8)
	if projection.category != iocontracts.TargetFace {
		return specs
	}
	faceSurfaceKindValues := map[string]struct{}{}
	positions := map[string]struct{}{}
	for _, row := range projection.rows {
		face := graph.nodes[row.entityKey].Attributes.Face
		if face == nil || face.FaceSurfaceKind == iocontracts.FaceSurfaceOther {
			// `other` has no adjective in prompts.yaml, so it cannot be a clue.
			continue
		}
		faceSurfaceKindValues[string(face.FaceSurfaceKind)] = struct{}{}
		for _, position := range face.Position {
			positions[string(position)] = struct{}{}
		}
	}
	for _, faceSurfaceKind := range sortedKeys(faceSurfaceKindValues) {
		specs = append(specs, factSpec{
			clueType: iocontracts.ClueProperty,
			check: iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
				Feature: featureFaceSurfaceKind,
				Value:   faceSurfaceKind,
			}},
			statement: fmt.Sprintf("the target face's surface kind is %s", faceSurfaceKind),
		})
	}
	for _, position := range sortedKeys(positions) {
		specs = append(specs, factSpec{
			clueType: iocontracts.ClueProperty,
			check: iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
				Feature: featurePosition,
				Value:   position,
			}},
			statement: fmt.Sprintf("the target face touches the %s side of the bounding box", position),
		})
	}
	return specs
}

// measurementSpecs builds the threshold and range predicates of every accepted
// measurement. A threshold is the canonical midpoint between two adjacent
// distinct candidate values, and it is emitted only when it is at least the
// clear-case margin from both (DS-REQ-31, TG-13).
func measurementSpecs(graph *graphView, projection *projection) ([]factSpec, error) {
	specs := make([]factSpec, 0, 32)
	for _, name := range acceptedMeasurementNames(projection.category) {
		values := make([]float64, 0, projection.size())
		missing := false
		for _, row := range projection.rows {
			value, ok := graph.measuredValue(row.entityKey, name)
			if !ok {
				missing = true
				break
			}
			values = append(values, value)
		}
		if missing || len(values) == 0 {
			continue
		}
		distinct := distinctValues(values)
		if len(distinct) < 2 {
			continue
		}
		for index := 0; index+1 < len(distinct); index++ {
			text, ok := cutThreshold(distinct[index], distinct[index+1])
			if !ok {
				continue
			}
			specs = append(specs,
				factSpec{
					clueType: iocontracts.ClueProperty,
					check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
						Measurement: name,
						Comparator:  comparatorLT,
						Threshold:   &text,
					}},
					statement: fmt.Sprintf("the target's %s is less than %s", displayMeasurement(name), text),
				},
				factSpec{
					clueType: iocontracts.ClueProperty,
					check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
						Measurement: name,
						Comparator:  comparatorGT,
						Threshold:   &text,
					}},
					statement: fmt.Sprintf("the target's %s is greater than %s", displayMeasurement(name), text),
				})
		}
		// A range around an interior value states equality as an interval, the form
		// a hand-authored record uses.
		for index := 1; index+1 < len(distinct); index++ {
			lower, lowerOK := cutThreshold(distinct[index-1], distinct[index])
			upper, upperOK := cutThreshold(distinct[index], distinct[index+1])
			if !lowerOK || !upperOK {
				continue
			}
			rangeCheck := iocontracts.ValueRange{Minimum: lower, Maximum: upper}
			specs = append(specs, factSpec{
				clueType: iocontracts.ClueProperty,
				check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
					Measurement: name,
					Comparator:  comparatorBetween,
					Range:       &rangeCheck,
				}},
				statement: fmt.Sprintf("the target's %s is between %s and %s", displayMeasurement(name), lower, upper),
			})
		}
	}
	return specs, nil
}

func displayMeasurement(name string) string {
	return strings.ReplaceAll(name, "_", " ")
}

func distinctValues(values []float64) []float64 {
	seen := map[string]float64{}
	for _, value := range values {
		seen[canonicalAnswerText(value)] = value
	}
	distinct := make([]float64, 0, len(seen))
	for _, value := range seen {
		distinct = append(distinct, value)
	}
	sort.Float64s(distinct)
	return distinct
}

// cutThreshold returns the canonical midpoint between two adjacent distinct
// values when it is strictly between them and at least the clear-case margin
// from each.
func cutThreshold(lower, upper float64) (string, bool) {
	middle := (lower + upper) / 2
	text := canonicalAnswerText(middle)
	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return "", false
	}
	if !(lower < parsed && parsed < upper) {
		return "", false
	}
	if relativeDistance(lower, parsed) < predicateMargin || relativeDistance(upper, parsed) < predicateMargin {
		return "", false
	}
	return text, true
}

// relationSpecs builds one predicate per relation type, direction, and filtered
// reference set. A reference set is one category plus at most one condition
// (DS-REQ-31); a direction is included only when the graph has the relation.
func relationSpecs(graph *graphView, projection *projection) []factSpec {
	specs := make([]factSpec, 0, 32)
	for _, relation := range relationTypes {
		for _, set := range graph.objectSets() {
			if len(set.members) == 0 {
				continue
			}
			for _, direction := range relationDirections(relation) {
				if !graph.relationReaches(projection, relation, direction, set) {
					continue
				}
				binding := set.binding()
				reference := binding
				specs = append(specs, factSpec{
					clueType: iocontracts.ClueRelation,
					check: iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
						RelationType: string(relation),
						Direction:    direction,
						Object:       binding,
					}},
					reference: &reference,
					statement: fmt.Sprintf("the target %s a %s", relationPhrase(relation, direction), describeObjectSet(set)),
				})
			}
		}
	}
	return specs
}

// relationDirections returns the directions a relation fact may read. A
// containment phrase reads with the task target on the contained side; an
// adjacent_to phrase is symmetric and either stored direction is the same
// clue.
func relationDirections(relation iocontracts.RelationType) []string {
	switch relation {
	case iocontracts.RelHasEdge:
		return []string{"object_to_subject"}
	case iocontracts.RelAdjacentTo:
		return []string{"subject_to_object", "object_to_subject"}
	default:
		return nil
	}
}

func relationPhrase(relation iocontracts.RelationType, direction string) string {
	switch relation {
	case iocontracts.RelHasEdge:
		return "is an edge of"
	case iocontracts.RelAdjacentTo:
		return "is adjacent to"
	default:
		return string(relation)
	}
}

func describeObjectSet(set objectSet) string {
	noun := nounForCategory(set.category)
	if set.faceSurfaceKind != "" {
		return fmt.Sprintf("%s %s face", noun, set.faceSurfaceKind)
	}
	if set.position != "" {
		return fmt.Sprintf("%s touching the %s side of the bounding box", noun, set.position)
	}
	return noun
}

func nounForCategory(category iocontracts.TargetCategory) string {
	switch category {
	case iocontracts.TargetFace:
		return "face"
	case iocontracts.TargetEdge:
		return "edge"
	case iocontracts.TargetVertex:
		return "vertex"
	case iocontracts.TargetSolidState:
		return "solid state"
	default:
		return string(category)
	}
}

// relationReaches reports whether at least one candidate stands in the relation
// to at least one member of the reference set.
func (g *graphView) relationReaches(projection *projection, relation iocontracts.RelationType, direction string, set objectSet) bool {
	objects := map[uuid.UUID]struct{}{}
	for _, member := range set.members {
		objects[member] = struct{}{}
	}
	for _, row := range projection.rows {
		var related []uuid.UUID
		if direction == "subject_to_object" {
			related = g.targets(row.entityKey, relation)
		} else {
			related = g.sources(row.entityKey, relation)
		}
		for _, other := range related {
			if _, ok := objects[other]; ok {
				return true
			}
		}
	}
	return false
}

// evaluatedFactSet evaluates every spec once per projection. A fact's extension is a
// property of the graph, not of the witness, so the pass evaluates the vocabulary
// once and the witness loop only filters it (TG-10, TG-11).
func evaluatedFactSet(graph *graphView, projection *projection, specs []factSpec) ([]evaluatedClue, error) {
	possible := projection.all()
	facts := make([]evaluatedClue, 0, len(specs))
	seen := map[string]struct{}{}
	for _, spec := range specs {
		extension, err := evaluateCheck(graph, projection, spec.check)
		if err != nil {
			return nil, err
		}
		if extension.empty() || extension.equal(possible) {
			continue
		}
		hash := clueHash(spec.check)
		if _, ok := seen[hash]; ok {
			continue
		}
		seen[hash] = struct{}{}
		facts = append(facts, evaluatedClue{fact: spec, extension: extension, hash: hash})
	}
	return facts, nil
}

// factsTrueOf returns the factSet facts true of one witness, in canonical order:
// extension size ascending, then the stable hash of the typed check, capped at
// maxFacts (TG-13).
func factsTrueOf(factSet []evaluatedClue, witness, maxFacts int) []evaluatedClue {
	facts := make([]evaluatedClue, 0, len(factSet))
	for _, fact := range factSet {
		if fact.extension.has(witness) {
			facts = append(facts, fact)
		}
	}
	sort.SliceStable(facts, func(left, right int) bool {
		leftCount := facts[left].extension.count()
		rightCount := facts[right].extension.count()
		if leftCount != rightCount {
			return leftCount < rightCount
		}
		return facts[left].hash < facts[right].hash
	})
	if maxFacts > 0 && len(facts) > maxFacts {
		facts = facts[:maxFacts]
	}
	return facts
}

// clueReductionForm is the reduction form a fact's reference carries, if any.
func (spec factSpec) clueReductionForm() *iocontracts.ClueReductionForm {
	if spec.reference == nil {
		return nil
	}
	form := iocontracts.ReductionFiltered
	return &form
}

// satisfiesMargin reports whether every measurement predicate of a clue is at
// least the clear-case margin from every candidate value it was evaluated
// against.
func satisfiesMargin(graph *graphView, projection *projection, check iocontracts.ClueCheck) (bool, float64, error) {
	if check.Property == nil {
		return true, math.Inf(1), nil
	}
	margin, err := measurementPredicateMargin(graph, projection, *check.Property)
	if err != nil {
		return false, 0, err
	}
	return margin >= predicateMargin, margin, nil
}
