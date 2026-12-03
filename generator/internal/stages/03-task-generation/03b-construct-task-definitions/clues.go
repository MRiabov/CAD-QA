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
	// A threshold must print differently from every value it separates. Answers
	// and thresholds are printed to four significant figures, so one printing
	// quantum is five parts in ten thousand of the leading digit; 1e-3 leaves a
	// factor of two of headroom. At 1e-4 a threshold of 142.2 could sit three
	// ten-thousandths above a value of 142.2, print as the same text, and both
	// leak the answer and be false for the target. One percent was tried and
	// rejected: it dropped 1,135 more tasks than the printing rule requires.
	predicateMargin = 1e-3
)

// evaluatedClue is one typed clue and the answer candidate set it selects.
type evaluatedClue struct {
	fact      factSpec
	extension mask
	hash      string
	// extend re-evaluates a clue whose extension depends on the chain position.
	// An aggregation clue reduces the target's remaining set, so its extension
	// is not a fixed property of the graph (task-structure.md section 2.2).
	extend func(mask) mask
}

// apply returns the clue's extension in one chain position. A fixed clue returns
// its stored extension; an aggregation re-evaluates against the remaining set.
func (c evaluatedClue) apply(current mask) mask {
	if c.extend != nil {
		return c.extend(current)
	}
	return c.extension
}

// factSpec is one clue the fact vocabulary can state, without its extension.
type factSpec struct {
	clueType  iocontracts.ClueType
	operation iocontracts.ClueOperation
	check     iocontracts.ClueCheck
	// reference is the set expression the check names, if any.
	reference *iocontracts.BindingRef
	// namedSet carries the declared set a named-reference clue reads. It is nil
	// for every other reference.
	namedSet *namedSetSpec
}

// clueReferenceSteps is the number of reference condition steps one clue
// contributes: one for an inline reference, none for an earlier-clue reference,
// and the named set's condition count c for a read of a named reference set.
func (spec factSpec) clueReferenceSteps() int {
	if spec.reference == nil {
		return 0
	}
	if spec.namedSet != nil {
		steps := 1 + len(spec.namedSet.clues)
		if spec.reference.Aggregation != nil {
			// An aggregated read of a named set adds the reduction as one more
			// reference condition, on top of the set's own conditions.
			steps++
		}
		return steps
	}
	return referenceConditionSteps(spec.reference)
}

// evaluateCheck resolves one typed check to the mask of candidates it selects.
// The same evaluator serves the fact enumeration, a given clue chain, and the
// validity rechecks, so the three cannot disagree about a predicate.
func evaluateCheck(graph *graphView, projection *projection, check iocontracts.ClueCheck) (mask, error) {
	return evaluateCheckFor(graph, projection, check, nil)
}

// evaluateCheckFor resolves a check whose reference may name an earlier clue's
// bound set. bindings maps a clue ID to the set that clue bound. current is the
// set an aggregation clue reduces; it defaults to every candidate when the
// caller does not carry a chain position.
func evaluateCheckFor(graph *graphView, projection *projection, check iocontracts.ClueCheck, bindings map[string][]uuid.UUID, currents ...mask) (mask, error) {
	selected := newMask(projection.size())
	current := projection.all()
	if len(currents) > 0 {
		current = currents[0]
	}
	switch {
	case check.Categorical != nil:
		return evaluateCategorical(graph, projection, *check.Categorical)
	case check.Property != nil:
		return evaluateMeasurement(graph, projection, *check.Property)
	case check.Relation != nil:
		return evaluateRelation(graph, projection, *check.Relation, bindings)
	case check.Comparison != nil:
		return evaluateComparison(graph, projection, *check.Comparison, bindings)
	case check.AngleRelation != nil:
		return evaluateAngleRelation(graph, projection, *check.AngleRelation, bindings)
	case check.Provenance != nil:
		return evaluateProvenance(graph, projection, *check.Provenance)
	case check.Aggregation != nil:
		return evaluateAggregation(graph, projection, *check.Aggregation, current)
	default:
		return selected, fmt.Errorf("clue check has no variant")
	}
}

// evaluateAggregation reduces the candidates a chain position leaves to the one
// entity that an extreme or rank selects (task-structure.md section 2.2). The
// set is the target's remaining set, so the clue is evaluated against the
// chain position, not the whole projection.
func evaluateAggregation(graph *graphView, projection *projection, check iocontracts.AggregationCheck, current mask) (mask, error) {
	selected := newMask(projection.size())
	if check.Scope != "remaining" {
		return selected, fmt.Errorf("aggregation scope %q is not remaining", check.Scope)
	}
	direction := aggregationDirection(check.Extreme)
	type reading struct {
		index int
		value float64
	}
	readings := make([]reading, 0, current.count())
	for _, index := range current.indices() {
		value, ok := graph.orderingValue(projection.rows[index].entityKey, check.Measurement)
		if !ok {
			continue
		}
		readings = append(readings, reading{index: index, value: value})
	}
	if len(readings) < 2 {
		return selected, fmt.Errorf("aggregation measurement %q has fewer than two readings", check.Measurement)
	}
	sort.SliceStable(readings, func(left, right int) bool {
		if readings[left].value == readings[right].value {
			return projection.rows[readings[left].index].entityKey.String() < projection.rows[readings[right].index].entityKey.String()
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
		if check.Rank == nil {
			return selected, fmt.Errorf("a rank aggregation has no ordinal")
		}
		position = *check.Rank - 1
		if position < 1 {
			return selected, fmt.Errorf("a rank clue uses ordinal 2 or later, got %d", *check.Rank)
		}
	default:
		return selected, fmt.Errorf("aggregation kind %q is not extreme or rank", check.AggregationKind)
	}
	if position >= len(readings) {
		return selected, fmt.Errorf("rank %d exceeds the %d readings", position+1, len(readings))
	}
	chosen := readings[position]
	for _, neighbour := range []int{position - 1, position + 1} {
		if neighbour < 0 || neighbour >= len(readings) {
			continue
		}
		if relativeDistance(chosen.value, readings[neighbour].value) < predicateMargin {
			return selected, fmt.Errorf("aggregation readings do not clear the clear-case margin")
		}
	}
	selected.set(chosen.index)
	return selected, nil
}

// aggregationDirection maps the clue's extreme spelling to max or min. A rank
// clue without a direction reads from the largest value.
func aggregationDirection(extreme *string) string {
	if extreme == nil {
		return "max"
	}
	switch *extreme {
	case "min", "smallest":
		return "min"
	default:
		return "max"
	}
}

// orderingValue reads the per-entity scalar an extreme or rank orders. A
// feature's volume is the volume of the region it adds or removes, not a
// measurement stored on the feature node (DS-REQ-48).
func (g *graphView) orderingValue(entity uuid.UUID, measurement string) (float64, bool) {
	if measurement == measurementVolume && g.nodes[entity].EntityType == iocontracts.CADGraphEntityFeature {
		return g.featureRegionVolume(entity)
	}
	return g.measuredValue(entity, measurement)
}

// featureRegionVolume returns the positive volume of the region a feature
// removes. The P1 feature volume answer is the removed-material volume
// (DS-REQ-48); a feature that only adds material carries no removed region and
// is not an answer candidate.
func (g *graphView) featureRegionVolume(feature uuid.UUID) (float64, bool) {
	region, ok := g.featureRemovedRegion(feature)
	if !ok {
		return 0, false
	}
	return g.measuredValue(region, measurementVolume)
}

// featureRemovedRegion returns the region a feature removes.
func (g *graphView) featureRemovedRegion(feature uuid.UUID) (uuid.UUID, bool) {
	regions := g.targets(feature, iocontracts.RelRemovesMaterial)
	if len(regions) == 0 {
		return uuid.Nil, false
	}
	return regions[0], true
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
		value, ok := graph.measurementReading(row.entityKey, check.Measurement, check.Axis)
		if !ok {
			continue
		}
		if compareMeasurement(value, check.Comparator, threshold, rangeMinimum, rangeMaximum) {
			selected.set(index)
		}
	}
	return selected, nil
}

// evaluateComparison compares the target's measurement to a bound reference
// set's measurements. The comparison is existential: some member satisfying it
// selects the candidate.
func evaluateComparison(graph *graphView, projection *projection, check iocontracts.ComparisonCheck, bindings map[string][]uuid.UUID) (mask, error) {
	selected := newMask(projection.size())
	reference, err := graph.referenceSetFor(check.Reference, bindings)
	if err != nil {
		return selected, err
	}
	values := make([]float64, 0, len(reference))
	for _, member := range reference {
		if value, ok := graph.measuredValue(member, check.Measurement); ok {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return selected, fmt.Errorf("comparison reference has no %s value", check.Measurement)
	}
	for index, row := range projection.rows {
		value, ok := graph.measuredValue(row.entityKey, check.Measurement)
		if !ok {
			continue
		}
		for _, referenceValue := range values {
			if compareValues(value, referenceValue, check.Comparator) {
				selected.set(index)
				break
			}
		}
	}
	return selected, nil
}

// evaluateAngleRelation compares the angle between the target face and every
// member of a bound reference set against a threshold. The relation is
// existential over the reference set.
func evaluateAngleRelation(graph *graphView, projection *projection, check iocontracts.AngleRelationCheck, bindings map[string][]uuid.UUID) (mask, error) {
	selected := newMask(projection.size())
	reference, err := graph.referenceSetFor(check.Object, bindings)
	if err != nil {
		return selected, err
	}
	if len(reference) == 0 {
		return selected, fmt.Errorf("angle relation reference set is empty")
	}
	threshold, err := strconv.ParseFloat(check.Threshold, 64)
	if err != nil {
		return selected, fmt.Errorf("angle threshold %q: %w", check.Threshold, err)
	}
	for index, row := range projection.rows {
		left, ok := graph.faceNormal(row.entityKey)
		if !ok {
			continue
		}
		for _, member := range reference {
			right, ok := graph.faceNormal(member)
			if !ok {
				continue
			}
			if compareMeasurement(angleDegrees(left, right), check.Comparator, threshold, 0, 0) {
				selected.set(index)
				break
			}
		}
	}
	return selected, nil
}

// evaluateProvenance matches the candidate's typed operation or CadQuery capabilityProfile
// expression. An entity created by an operation carries its operation ID; a
// feature also uses the CadQuery profiles its operation chain read.
func evaluateProvenance(graph *graphView, projection *projection, check iocontracts.ProvenanceCheck) (mask, error) {
	selected := newMask(projection.size())
	for index, row := range projection.rows {
		if graph.provenanceMatches(row.entityKey, check) {
			selected.set(index)
		}
	}
	return selected, nil
}

// provenanceMatches reports whether one candidate matches a provenance
// expression. An operation expression matches the entity's creating operation;
// a CadQuery capabilityProfile expression matches the entity itself when it is a CadQuery
// CadQuery capabilityProfile, or a CadQuery capabilityProfile the entity uses.
func (g *graphView) provenanceMatches(entity uuid.UUID, check iocontracts.ProvenanceCheck) bool {
	switch check.ValueKind {
	case "operation":
		operation, ok := g.creatingOperation(entity)
		if !ok {
			return false
		}
		return operation.OperationKind == derefText(check.OperationKind) &&
			operation.Method == derefText(check.Method) &&
			operation.Order == check.Order &&
			operation.ProgramLine == check.ProgramLine
	case "capabilityProfile":
		for _, cadqueryProfile := range g.usedProfiles(entity) {
			attributes := g.nodes[cadqueryProfile].Attributes.CadQueryProfile
			operation, ok := g.creatingOperation(cadqueryProfile)
			if !ok || attributes == nil {
				continue
			}
			if string(attributes.CadQueryProfileKind) == derefText(check.CadQueryProfileKind) &&
				operation.Order == check.Order &&
				operation.ProgramLine == check.ProgramLine {
				return true
			}
		}
	default:
		return false
	}
	return false
}

func (g *graphView) creatingOperation(entity uuid.UUID) (iocontracts.OperationAttributes, bool) {
	operationID := g.nodes[entity].OperationID
	if operationID == nil {
		return iocontracts.OperationAttributes{}, false
	}
	for _, candidate := range g.byEntityType[iocontracts.CADGraphEntityOperation] {
		operation := g.nodes[candidate]
		if operation.LocalID == *operationID || operation.Label == *operationID {
			if operation.Attributes.Operation != nil {
				return *operation.Attributes.Operation, true
			}
		}
	}
	return iocontracts.OperationAttributes{}, false
}

// usedProfiles returns the CadQuery capabilityProfile of the entity itself, plus the
// CadQuery profiles a feature uses.
func (g *graphView) usedProfiles(entity uuid.UUID) []uuid.UUID {
	profiles := make([]uuid.UUID, 0, 2)
	if g.nodes[entity].EntityType == iocontracts.CADGraphEntityCadQueryProfile {
		profiles = append(profiles, entity)
	}
	profiles = append(profiles, g.targets(entity, iocontracts.RelUses)...)
	return profiles
}

func derefText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// compareValues compares two measured values through one comparator. A
// comparison has no cut of its own; the two values themselves are compared.
func compareValues(left, right float64, comparator string) bool {
	switch comparator {
	case comparatorEQ:
		return canonicalAnswerText(left) == canonicalAnswerText(right)
	case comparatorGT:
		return left > right
	case comparatorGE:
		return left >= right
	case comparatorLT:
		return left < right
	case comparatorLE:
		return left <= right
	default:
		return false
	}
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
		// An exact predicate compares canonical text, so a derived angle of
		// 180.00000000000003 degrees is still the 180-degree rendering.
		return canonicalAnswerText(value) == canonicalAnswerText(threshold)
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

func evaluateRelation(graph *graphView, projection *projection, check iocontracts.RelationCheck, bindings map[string][]uuid.UUID) (mask, error) {
	reference, err := graph.referenceSetFor(check.Object, bindings)
	if err != nil {
		return newMask(projection.size()), err
	}
	objects := map[uuid.UUID]struct{}{}
	for _, member := range reference {
		objects[member] = struct{}{}
	}
	selected := newMask(projection.size())
	for index, row := range projection.rows {
		switch check.Direction {
		case "subject_to_object", "object_to_subject":
		default:
			return selected, fmt.Errorf("relation direction %q is not defined", check.Direction)
		}
		related := graph.related(row.entityKey, iocontracts.RelationType(check.RelationType), check.Direction)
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
		current = current.with(clue.apply(current))
		after[index] = current.count()
	}
	return before, after, current
}

// applyClues is the mask-valued replay of a chain. A caller that needs the set
// a prefix of the chain leaves uses it instead of recomputing the clue
// extensions itself.
func applyClues(possible mask, clues []evaluatedClue) mask {
	current := possible.clone()
	for _, clue := range clues {
		current = current.with(clue.apply(current))
	}
	return current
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
		value, ok := graph.measurementReading(row.entityKey, check.Measurement, check.Axis)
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
