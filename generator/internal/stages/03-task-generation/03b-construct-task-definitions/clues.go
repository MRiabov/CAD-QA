package construct_task_definitions

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Clue comparators. `between` is the range comparator; the others are the
// label.comparator keys in task-structure.md.
const (
	comparatorEQ      = "eq"
	comparatorGT      = "gt"
	comparatorGE      = "ge"
	comparatorLT      = "lt"
	comparatorLE      = "le"
	comparatorBetween = "between"
)

// Categorical feature names a property clue may state.
const (
	featureFaceSurfaceKind = "face_surface_kind"
	featurePosition        = "position"
)

// The clear-case ranges of a task predicate, relative to the compared value
// (graph-content.md 4.2). The search keeps a wide relative margin; a predicate
// between the ranges is undecided and fails `predicate_margin`.
const (
	predicateTolerance = 0.0
	predicateMargin    = 1e-4
)

// evaluatedClue is one typed clue and the answer candidate set it selects.
type evaluatedClue struct {
	fact      factSpec
	extension mask
	hash      string
}

// factSpec is one clue the fact vocabulary can state, without its extension.
type factSpec struct {
	clueType  iocontracts.ClueType
	check     iocontracts.ClueCheck
	reference *iocontracts.BindingRef
	statement string
}

// evaluateCheck resolves one typed check to the mask of candidates it selects.
// The same evaluator serves the fact enumeration, a given clue chain, and the
// validity rechecks, so the three cannot disagree about a predicate.
func evaluateCheck(graph *graphView, projection *projection, check iocontracts.ClueCheck) (mask, error) {
	selected := newMask(projection.size())
	switch {
	case check.Categorical != nil:
		return evaluateCategorical(graph, projection, *check.Categorical)
	case check.Property != nil:
		return evaluateMeasurement(graph, projection, *check.Property)
	case check.Relation != nil:
		return evaluateRelation(graph, projection, *check.Relation)
	case check.Comparison != nil, check.AngleRelation != nil, check.Aggregation != nil, check.Provenance != nil:
		return selected, fmt.Errorf("clue check %s is not in the P0-W4a fact vocabulary", predicateKind(check))
	default:
		return selected, fmt.Errorf("clue check has no variant")
	}
}

// checkOperand names the graph operand a clue check reads, so a margin detail
// states what was compared.
func checkOperand(check iocontracts.ClueCheck) string {
	switch {
	case check.Categorical != nil:
		return check.Categorical.Feature + "=" + check.Categorical.Value
	case check.Property != nil:
		return check.Property.Measurement
	case check.Relation != nil:
		return string(check.Relation.RelationType)
	case check.Comparison != nil:
		return check.Comparison.Measurement
	case check.AngleRelation != nil:
		return check.AngleRelation.Measurement
	case check.Aggregation != nil:
		return check.Aggregation.Measurement
	case check.Provenance != nil:
		return "provenance"
	default:
		return "unknown"
	}
}

func predicateKind(check iocontracts.ClueCheck) string {
	switch {
	case check.Categorical != nil:
		return "categorical"
	case check.Property != nil:
		return "property"
	case check.Relation != nil:
		return "relation"
	case check.Comparison != nil:
		return "comparison"
	case check.AngleRelation != nil:
		return "angle_relation"
	case check.Aggregation != nil:
		return "aggregation"
	case check.Provenance != nil:
		return "provenance"
	default:
		return "empty"
	}
}

func evaluateCategorical(graph *graphView, projection *projection, check iocontracts.CategoricalCheck) (mask, error) {
	selected := newMask(projection.size())
	for index, row := range projection.rows {
		entity := graph.nodes[row.entityKey]
		switch check.Feature {
		case featureFaceSurfaceKind:
			if entity.Attributes.Face != nil && string(entity.Attributes.Face.FaceSurfaceKind) == check.Value {
				selected.set(index)
			}
		case featurePosition:
			if entity.Attributes.Face != nil {
				for _, position := range entity.Attributes.Face.Position {
					if string(position) == check.Value {
						selected.set(index)
						break
					}
				}
			}
		default:
			return selected, fmt.Errorf("categorical feature %q is not a face feature", check.Feature)
		}
	}
	return selected, nil
}

func evaluateMeasurement(graph *graphView, projection *projection, check iocontracts.PropertyCheck) (mask, error) {
	selected := newMask(projection.size())
	threshold, rangeMinimum, rangeMaximum, err := compareBounds(check)
	if err != nil {
		return selected, err
	}
	for index, row := range projection.rows {
		value, ok := graph.measuredValue(row.entityKey, check.Measurement)
		if !ok {
			continue
		}
		if compareMeasurement(value, check.Comparator, threshold, rangeMinimum, rangeMaximum) {
			selected.set(index)
		}
	}
	return selected, nil
}

func compareBounds(check iocontracts.PropertyCheck) (threshold, minimum, maximum float64, err error) {
	if check.Comparator == comparatorBetween {
		if check.Range == nil {
			return 0, 0, 0, fmt.Errorf("between comparator has no range")
		}
		minimum, err = strconv.ParseFloat(check.Range.Minimum, 64)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("range minimum %q: %w", check.Range.Minimum, err)
		}
		maximum, err = strconv.ParseFloat(check.Range.Maximum, 64)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("range maximum %q: %w", check.Range.Maximum, err)
		}
		if minimum > maximum {
			return 0, 0, 0, fmt.Errorf("range minimum exceeds maximum")
		}
		return 0, minimum, maximum, nil
	}
	if check.Threshold == nil {
		return 0, 0, 0, fmt.Errorf("comparator %q has no threshold", check.Comparator)
	}
	threshold, err = strconv.ParseFloat(*check.Threshold, 64)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("threshold %q: %w", *check.Threshold, err)
	}
	return threshold, 0, 0, nil
}

func compareMeasurement(value float64, comparator string, threshold, minimum, maximum float64) bool {
	switch comparator {
	case comparatorEQ:
		return value == threshold
	case comparatorGT:
		return value > threshold
	case comparatorGE:
		return value >= threshold
	case comparatorLT:
		return value < threshold
	case comparatorLE:
		return value <= threshold
	case comparatorBetween:
		return value >= minimum && value <= maximum
	default:
		return false
	}
}

func evaluateRelation(graph *graphView, projection *projection, check iocontracts.RelationCheck) (mask, error) {
	reference, err := graph.referenceSet(check.Object)
	if err != nil {
		return newMask(projection.size()), err
	}
	objects := map[uuid.UUID]struct{}{}
	for _, member := range reference {
		objects[member] = struct{}{}
	}
	selected := newMask(projection.size())
	for index, row := range projection.rows {
		var related []uuid.UUID
		switch check.Direction {
		case "subject_to_object":
			related = graph.targets(row.entityKey, iocontracts.RelationType(check.RelationType))
		case "object_to_subject":
			related = graph.sources(row.entityKey, iocontracts.RelationType(check.RelationType))
		default:
			return selected, fmt.Errorf("relation direction %q is not defined", check.Direction)
		}
		for _, other := range related {
			if _, ok := objects[other]; ok {
				selected.set(index)
				break
			}
		}
	}
	return selected, nil
}

// applyChain intersects the possible set with every clue extension in the given
// order and returns the before and after counts per clue and the final mask.
func applyChain(possible mask, clues []evaluatedClue) (before []int, after []int, final mask) {
	current := possible.clone()
	before = make([]int, len(clues))
	after = make([]int, len(clues))
	for index, clue := range clues {
		before[index] = current.count()
		current = current.with(clue.extension)
		after[index] = current.count()
	}
	return before, after, current
}

// canonicalChain orders a chain by dependency first, then by the size of the
// narrowed set descending, with the stable hash of the typed check as the
// tie-break (TG-7). P0-W4a has no clue that refers to an earlier one, so the
// dependency term is empty. The caller recomputes the progressive counts in the
// returned order.
func canonicalChain(possible mask, clues []evaluatedClue) []evaluatedClue {
	ordered := make([]evaluatedClue, len(clues))
	copy(ordered, clues)
	afterByHash := map[string]int{}
	for _, clue := range ordered {
		_, after, _ := applyChain(possible, []evaluatedClue{clue})
		afterByHash[clue.hash] = after[0]
	}
	sort.SliceStable(ordered, func(left, right int) bool {
		leftAfter := afterByHash[ordered[left].hash]
		rightAfter := afterByHash[ordered[right].hash]
		if leftAfter != rightAfter {
			return leftAfter > rightAfter
		}
		return ordered[left].hash < ordered[right].hash
	})
	return ordered
}

// clueHash is the stable hash of one typed check.
func clueHash(check iocontracts.ClueCheck) string {
	hash, err := shared.SHA256Canonical(check)
	if err != nil {
		return ""
	}
	return string(hash)
}

// targetSubject is the binding of a clue about the task target.
func targetSubject() iocontracts.BindingRef {
	return iocontracts.BindingRef{ValueKind: "target"}
}

// taskClue renders one evaluated clue as a typed task clue with its result.
func taskClue(order int, clue evaluatedClue, before, after int, bound []uuid.UUID, evidence []iocontracts.EvidenceRef, reduction *iocontracts.ClueReductionForm) iocontracts.TaskClue {
	return iocontracts.TaskClue{
		ClueID:   fmt.Sprintf("clue-%d", order),
		Order:    order,
		ClueType: clue.fact.clueType,
		Subject:  targetSubject(),
		Check:    clue.fact.check,
		Result: iocontracts.ClueResult{
			BeforeCount:       before,
			AfterCount:        after,
			BoundEntities:     bound,
			ClueReductionForm: reduction,
			EvidenceRefs:      evidence,
		},
	}
}

// measurementPredicateMargin is the smallest relative distance between a
// measurement predicate and any candidate value it was evaluated against.
func measurementPredicateMargin(graph *graphView, projection *projection, check iocontracts.PropertyCheck) (float64, error) {
	threshold, minimum, maximum, err := compareBounds(check)
	if err != nil {
		return 0, err
	}
	boundaries := []float64{threshold}
	if check.Comparator == comparatorBetween {
		boundaries = []float64{minimum, maximum}
	}
	margin := math.Inf(1)
	for _, row := range projection.rows {
		value, ok := graph.measuredValue(row.entityKey, check.Measurement)
		if !ok {
			continue
		}
		for _, boundary := range boundaries {
			distance := relativeDistance(value, boundary)
			if distance < margin {
				margin = distance
			}
		}
	}
	if math.IsInf(margin, 1) {
		return 0, fmt.Errorf("measurement %q has no candidate value", check.Measurement)
	}
	return margin, nil
}

func relativeDistance(left, right float64) float64 {
	scale := math.Max(math.Abs(left), math.Abs(right))
	if scale == 0 {
		return 0
	}
	return math.Abs(left-right) / scale
}
