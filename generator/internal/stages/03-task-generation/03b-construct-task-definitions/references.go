package construct_task_definitions

// Reference resolution: a clue's typed reference binding and the set it names,
// including an aggregated reduction of an earlier bound set or a named set.

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// referenceSet resolves a filtered reference binding to the graph entities it
// names. A reference is one category plus at most one condition (DS-REQ-31).
func (g *graphView) referenceSet(reference iocontracts.BindingRef) ([]uuid.UUID, error) {
	return g.referenceSetFor(reference, nil)
}

// referenceSetFor resolves a reference binding, including the set an earlier
// task clue bound and an aggregated reduction of it. bindings maps a clue ID to
// the set that clue bound.
func (g *graphView) referenceSetFor(reference iocontracts.BindingRef, bindings map[string][]uuid.UUID) ([]uuid.UUID, error) {
	if reference.ValueKind == "reference_set" {
		if reference.ReferenceSetLabel == nil || *reference.ReferenceSetLabel == "" {
			return nil, fmt.Errorf("a named reference set binding has no label")
		}
		if bindings == nil {
			return nil, fmt.Errorf("named reference set %q has no resolved members", *reference.ReferenceSetLabel)
		}
		members, ok := bindings[*reference.ReferenceSetLabel]
		if !ok {
			return nil, fmt.Errorf("named reference set %q is not declared", *reference.ReferenceSetLabel)
		}
		if reference.Aggregation != nil {
			member, err := g.aggregateMembers(members, *reference.Aggregation)
			if err != nil {
				return nil, err
			}
			return []uuid.UUID{member}, nil
		}
		return append([]uuid.UUID{}, members...), nil
	}
	if reference.ClueID != nil {
		if reference.ValueKind != "selected_in_earlier_clue" && reference.Aggregation == nil {
			return nil, fmt.Errorf("clue_id reference kind %q is not selected_in_earlier_clue", reference.ValueKind)
		}
		if bindings == nil {
			return nil, fmt.Errorf("clue_id reference %q has no bound set", *reference.ClueID)
		}
		members, ok := bindings[*reference.ClueID]
		if !ok {
			keys := make([]string, 0, len(bindings))
			for key := range bindings {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			return nil, fmt.Errorf("clue_id reference %q names no earlier bound set (have %v)", *reference.ClueID, keys)
		}
		if reference.Aggregation != nil {
			member, err := g.aggregateMembers(members, *reference.Aggregation)
			if err != nil {
				return nil, err
			}
			return []uuid.UUID{member}, nil
		}
		return append([]uuid.UUID{}, members...), nil
	}
	if reference.Category == nil {
		return nil, fmt.Errorf("reference binding has no category")
	}
	if reference.MeasurementName != nil || reference.Literal != nil || reference.Provenance != nil ||
		reference.StateScope != nil {
		return nil, fmt.Errorf("reference binding %q carries an unsupported condition", *reference.Category)
	}
	conditions := 0
	for _, condition := range []bool{
		reference.FaceSurfaceKind != nil,
		reference.Position != nil,
		reference.Axis != nil,
		reference.Predicate != nil,
	} {
		if condition {
			conditions++
		}
	}
	if conditions > 1 {
		return nil, fmt.Errorf("reference binding states %d conditions, want at most one", conditions)
	}
	category := iocontracts.TargetCategory(*reference.Category)
	var members []uuid.UUID
	if category == iocontracts.TargetRegion {
		// A region reference is a set of eligible regions of one sign. The
		// sign is part of the category, not a second condition, so it filters
		// the answer candidate set before the condition does (DS-REQ-47,
		// reference-forms.md). Resolving a removed reference over every region
		// would let added material into a clue that says "removes".
		if reference.RegionSign == nil {
			return nil, fmt.Errorf("region reference has no region sign")
		}
		members = g.regionCandidates(*reference.RegionSign)
	} else {
		if reference.RegionSign != nil {
			return nil, fmt.Errorf("reference binding %q carries a region sign", *reference.Category)
		}
		members = g.candidates(category)
	}
	result := make([]uuid.UUID, 0, len(members))
	for _, member := range members {
		entity := g.nodes[member]
		switch {
		case reference.FaceSurfaceKind != nil:
			if entity.Attributes.Face == nil || string(entity.Attributes.Face.FaceSurfaceKind) != *reference.FaceSurfaceKind {
				continue
			}
		case reference.Position != nil:
			if entity.Attributes.Face == nil || !slices.Contains(entity.Attributes.Face.Position, iocontracts.FramePosition(*reference.Position)) {
				continue
			}
		case reference.Axis != nil:
			normal, ok := g.faceNormal(member)
			if !ok || !facesAxis(normal, *reference.Axis) {
				continue
			}
		case reference.Predicate != nil:
			value, ok := g.measurementReading(member, reference.Predicate.Measurement, reference.Predicate.Axis)
			if !ok || !comparisonHolds(value, *reference.Predicate) {
				continue
			}
		}
		result = append(result, member)
	}
	if reference.Aggregation != nil {
		member, err := g.aggregateMembers(result, *reference.Aggregation)
		if err != nil {
			return nil, err
		}
		return []uuid.UUID{member}, nil
	}
	return result, nil
}

// errReductionUndefined marks an extreme or rank that cannot select one entity:
// fewer than two readings, an ordinal past the set, or a tie inside the
// clear-case margin. A named set's clue-necessity check treats it as a reading
// that needs the clue, not as a constructor defect.
var errReductionUndefined = errors.New("aggregation reduction is undefined")

// aggregateMembers reduces a reference set to the one entity an extreme or rank
// selects (aggregated clue reduction form). The set is the reference's own set,
// not the target's remaining set, so this reads graph values directly.
func (g *graphView) aggregateMembers(members []uuid.UUID, check iocontracts.AggregationCheck) (uuid.UUID, error) {
	type reading struct {
		key   uuid.UUID
		value float64
	}
	readings := make([]reading, 0, len(members))
	for _, member := range members {
		value, ok := g.orderingValue(member, check.Measurement)
		if !ok {
			continue
		}
		readings = append(readings, reading{key: member, value: value})
	}
	if len(readings) < 2 {
		return uuid.Nil, fmt.Errorf("%w: aggregation measurement %q has fewer than two readings", errReductionUndefined, check.Measurement)
	}
	direction := aggregationDirection(check.Extreme)
	sort.SliceStable(readings, func(left, right int) bool {
		if readings[left].value == readings[right].value {
			return readings[left].key.String() < readings[right].key.String()
		}
		if direction == "min" {
			return readings[left].value < readings[right].value
		}
		return readings[left].value > readings[right].value
	})
	position := 0
	switch check.AggregationKind {
	case "extreme":
	case "rank":
		if check.Rank == nil || *check.Rank < 2 {
			return uuid.Nil, fmt.Errorf("a rank reference uses ordinal 2 or later")
		}
		position = *check.Rank - 1
	default:
		return uuid.Nil, fmt.Errorf("aggregation kind %q is not extreme or rank", check.AggregationKind)
	}
	if position >= len(readings) {
		return uuid.Nil, fmt.Errorf("%w: rank %d exceeds the %d readings", errReductionUndefined, position+1, len(readings))
	}
	chosen := readings[position]
	for _, neighbour := range []int{position - 1, position + 1} {
		if neighbour < 0 || neighbour >= len(readings) {
			continue
		}
		if relativeDistance(chosen.value, readings[neighbour].value) < predicateMargin {
			return uuid.Nil, fmt.Errorf("%w: aggregation readings do not clear the clear-case margin", errReductionUndefined)
		}
	}
	return chosen.key, nil
}

// measurementReading reads one task-level measurement name on an entity. An
// `angle` reading with an axis is the derived face–axis angle (DS-REQ-39).
func (g *graphView) measurementReading(entity uuid.UUID, name string, axis *string) (float64, bool) {
	if name == measurementAngle && axis != nil {
		normal, ok := g.faceNormal(entity)
		if !ok {
			return 0, false
		}
		axisVector, ok := programAxis(*axis)
		if !ok {
			return 0, false
		}
		return angleDegrees(normal, axisVector), true
	}
	return g.measuredValue(entity, name)
}

// facesAxis reports whether a normal points along a directed program axis.
func facesAxis(normal iocontracts.Vector3D, axis string) bool {
	axisVector, ok := programAxis(axis)
	if !ok {
		return false
	}
	length := math.Sqrt(normal.X*normal.X + normal.Y*normal.Y + normal.Z*normal.Z)
	if length == 0 {
		return false
	}
	dot := (normal.X*axisVector.X + normal.Y*axisVector.Y + normal.Z*axisVector.Z) / length
	return dot > 1-1e-9
}

// comparisonHolds applies a property check's comparator to one reading.
func comparisonHolds(value float64, check iocontracts.PropertyCheck) bool {
	switch check.Comparator {
	case comparatorEQ:
		return check.Threshold != nil && floatTextEquals(value, *check.Threshold)
	case comparatorGT:
		return check.Threshold != nil && value > parseFloat(*check.Threshold)
	case comparatorGE:
		return check.Threshold != nil && value >= parseFloat(*check.Threshold)
	case comparatorLT:
		return check.Threshold != nil && value < parseFloat(*check.Threshold)
	case comparatorLE:
		return check.Threshold != nil && value <= parseFloat(*check.Threshold)
	case comparatorBetween:
		if check.Range == nil {
			return false
		}
		return value >= parseFloat(check.Range.Minimum) && value <= parseFloat(check.Range.Maximum)
	default:
		return false
	}
}

func parseFloat(text string) float64 {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return math.NaN()
	}
	return value
}

func floatTextEquals(value float64, text string) bool {
	return canonicalAnswerText(value) == text
}
