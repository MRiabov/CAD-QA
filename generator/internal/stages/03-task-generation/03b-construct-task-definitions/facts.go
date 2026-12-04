package construct_task_definitions

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// factSpecs enumerates the clue predicates the implemented vocabulary can state
// over one projection. The list is independent of the witness: a fact is a
// property of the graph, and the witness filter is applied per candidate. The
// vocabulary is one implemented set, not a release-scoped subset (TG-33).
func factSpecs(graph *graphView, projection *projection) ([]factSpec, error) {
	specs := make([]factSpec, 0, 64)
	specs = append(specs, categoricalSpecs(graph, projection)...)
	measurementFacts, err := measurementSpecs(graph, projection)
	if err != nil {
		return nil, err
	}
	specs = append(specs, measurementFacts...)
	specs = append(specs, directionSpecs(graph, projection)...)
	specs = append(specs, relationSpecs(graph, projection)...)
	specs = append(specs, comparisonSpecs(graph, projection)...)
	specs = append(specs, angleRelationSpecs(graph, projection)...)
	specs = append(specs, provenanceSpecs(graph, projection)...)
	specs = append(specs, aggregationSpecs(graph, projection)...)
	specs = append(specs, namedReferenceSetSpecs(graph, projection)...)
	for index := range specs {
		specs[index].operation = iocontracts.OperationOf(specs[index].check)
	}
	return specs, nil
}

// aggregationSpecs builds the extreme and rank clues over the target's
// remaining set. The extension is evaluated at the chain position, so the
// enumeration only names the admissible (measurement, direction, ordinal)
// triples; evaluatedFactSet attaches the dynamic evaluator.
func aggregationSpecs(graph *graphView, projection *projection) []factSpec {
	specs := make([]factSpec, 0, 16)
	for _, measurement := range aggregationMeasurements(projection.category) {
		if projection.meaning == iocontracts.AnswerRank && measurement == projection.rankMeasurement {
			// A rank answer reads the target's position in the penultimate
			// answer candidate set, and its last clue identifies the target in
			// that same set. An aggregation on the answer's ordering
			// measurement would state that position through its ordinal and the
			// set size, so it is not a fact a rank projection may use
			// (task-structure.md section 2.2).
			continue
		}
		values := make([]float64, 0, projection.size())
		for _, row := range projection.rows {
			value, ok := graph.orderingValue(row.entityKey, measurement)
			if ok {
				values = append(values, value)
			}
		}
		distinct := distinctValues(values)
		if len(distinct) < 2 || len(distinct) > 10 {
			continue
		}
		for _, extreme := range []string{"max", "min"} {
			extremeText := extreme
			specs = append(specs, factSpec{
				clueType: iocontracts.ClueAggregation,
				check: iocontracts.ClueCheck{Aggregation: &iocontracts.AggregationCheck{
					Scope:           "remaining",
					AggregationKind: "extreme",
					Measurement:     measurement,
					Extreme:         &extremeText,
				}},
			})
			for ordinal := 2; ordinal <= len(distinct) && ordinal <= 5; ordinal++ {
				rank := ordinal
				specs = append(specs, factSpec{
					clueType: iocontracts.ClueAggregation,
					check: iocontracts.ClueCheck{Aggregation: &iocontracts.AggregationCheck{
						Scope:           "remaining",
						AggregationKind: "rank",
						Measurement:     measurement,
						Extreme:         &extremeText,
						Rank:            &rank,
					}},
				})
			}
		}
	}
	return specs
}

// aggregationMeasurements are the per-entity scalars an extreme or rank may
// order. A feature's volume is the volume of the region it adds or removes
// (DS-REQ-48).
func aggregationMeasurements(category iocontracts.TargetCategory) []string {
	switch category {
	case iocontracts.TargetFace:
		return []string{measurementArea, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetEdge:
		return []string{measurementLength, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetVertex:
		return []string{measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetFeature:
		return []string{measurementVolume}
	default:
		return nil
	}
}

// directionSpecs builds the face-direction property facts: the angle between
// the outward normal and one program axis, cut at the canonical midpoints of the
// distinct angles (DS-REQ-30, TG-14).
func directionSpecs(graph *graphView, projection *projection) []factSpec {
	specs := make([]factSpec, 0, 12)
	if projection.category != iocontracts.TargetFace {
		return specs
	}
	for _, axis := range programAxes() {
		values := make([]float64, 0, projection.size())
		complete := true
		for _, row := range projection.rows {
			normal, ok := graph.faceNormal(row.entityKey)
			if !ok {
				complete = false
				break
			}
			axisVector, _ := programAxis(axis)
			values = append(values, angleDegrees(normal, axisVector))
		}
		if !complete {
			continue
		}
		for _, spec := range thresholdSpecsFromValues(measurementAngle, values) {
			if spec.check.Property == nil || spec.check.Property.Threshold == nil {
				// A direction is a one-sided predicate; the two-sided range is
				// not a direction fact.
				continue
			}
			axisText := axis
			spec.check.Property.Axis = &axisText
			specs = append(specs, spec)
		}
	}
	return specs
}

// programAxes is the fixed directed-axis order.
func programAxes() []string { return []string{"+x", "-x", "+y", "-y", "+z", "-z"} }

// thresholdSpecsFromValues turns one measurement's distinct values into the
// one-sided and two-sided threshold predicates (TG-13). The values come from
// the projection, so a fact is only emitted when the graph holds the reading.
func thresholdSpecsFromValues(name string, values []float64) []factSpec {
	specs := make([]factSpec, 0, 8)
	distinct := distinctValues(values)
	if len(distinct) < 2 {
		return specs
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
					Measurement: name, Comparator: comparatorLT, Threshold: &text,
				}},
			},
			factSpec{
				clueType: iocontracts.ClueProperty,
				check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
					Measurement: name, Comparator: comparatorGT, Threshold: &text,
				}},
			})
	}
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
				Measurement: name, Comparator: comparatorBetween, Range: &rangeCheck,
			}},
		})
	}
	return specs
}

// comparisonSpecs builds comparison facts: the target's measurement compares to
// the measurements of a bound reference set. The two values themselves are the
// comparison, so no cut is generated.
func comparisonSpecs(graph *graphView, projection *projection) []factSpec {
	specs := make([]factSpec, 0, 16)
	for _, name := range acceptedMeasurementNames(projection.category) {
		for _, set := range graph.objectSets() {
			if len(set.members) == 0 || !set.hasMeasurement(graph, name) {
				continue
			}
			for _, comparator := range []string{comparatorLT, comparatorGT} {
				check := iocontracts.ComparisonCheck{Measurement: name, Comparator: comparator, Reference: set.binding()}
				binding := set.binding()
				specs = append(specs, factSpec{
					clueType:  iocontracts.ClueComparison,
					check:     iocontracts.ClueCheck{Comparison: &check},
					reference: &binding,
				})
			}
		}
	}
	return specs
}

// angleRelationSpecs builds measured-angle relation facts: the angle between
// the target face and a bound reference set, cut at the canonical midpoints of
// the distinct angles (TG-14).
func angleRelationSpecs(graph *graphView, projection *projection) []factSpec {
	specs := make([]factSpec, 0, 16)
	if projection.category != iocontracts.TargetFace {
		return specs
	}
	for _, set := range graph.objectSets() {
		if set.category != iocontracts.TargetFace || len(set.members) == 0 {
			continue
		}
		values := make([]float64, 0, projection.size()*len(set.members))
		for _, row := range projection.rows {
			left, ok := graph.faceNormal(row.entityKey)
			if !ok {
				continue
			}
			for _, member := range set.members {
				right, ok := graph.faceNormal(member)
				if !ok {
					continue
				}
				values = append(values, angleDegrees(left, right))
			}
		}
		for _, spec := range thresholdSpecsFromValues(measurementAngle, values) {
			if spec.check.Property == nil || spec.check.Property.Threshold == nil {
				continue
			}
			check := iocontracts.AngleRelationCheck{
				Measurement: measurementAngle,
				Comparator:  spec.check.Property.Comparator,
				Threshold:   *spec.check.Property.Threshold,
				Object:      set.binding(),
			}
			binding := set.binding()
			specs = append(specs, factSpec{
				clueType:  iocontracts.ClueRelation,
				check:     iocontracts.ClueCheck{AngleRelation: &check},
				reference: &binding,
			})
		}
	}
	return specs
}

// provenanceSpecs builds provenance facts from the typed operation and CadQuery
// capabilityProfile expressions the graph holds. An expression is a property of
// the program, never a graph entity key (MC-99) and never a program position: a
// method name or a CadQuery profile kind, so the prompt names the operation or
// CadQuery profile
// without asking the reader to count lines. Two candidates whose expression
// renders the same sentence share one fact.
func provenanceSpecs(graph *graphView, projection *projection) []factSpec {
	specs := make([]factSpec, 0, 8)
	seen := map[string]struct{}{}
	add := func(check iocontracts.ProvenanceCheck) {
		key := check.ValueKind + ":" + derefText(check.Method) + ":" + derefText(check.CadQueryProfileKind) + ":" + strconv.FormatBool(check.Unique)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		specs = append(specs, factSpec{
			clueType: iocontracts.ClueProvenance,
			check:    iocontracts.ClueCheck{Provenance: &check},
		})
	}
	for _, candidate := range projection.rows {
		entity := graph.nodes[candidate.entityKey]
		if entity.OperationID != nil {
			if operation, ok := graph.creatingOperation(entity.EntityKey); ok {
				add(iocontracts.ProvenanceCheck{
					ValueKind: "operation",
					Method:    pointerTo(operation.Method),
					Unique:    graph.operationMethodUnique(operation.Method),
				})
			}
		}
		if entity.EntityType == iocontracts.CADGraphEntityCadQueryProfile {
			if cadqueryProfile, ok := graph.cadqueryProfileExpression(entity.EntityKey); ok {
				add(cadqueryProfile)
			}
		}
		for _, cadqueryProfileKey := range graph.targets(entity.EntityKey, iocontracts.RelUses) {
			if cadqueryProfile, ok := graph.cadqueryProfileExpression(cadqueryProfileKey); ok {
				add(cadqueryProfile)
			}
		}
	}
	return specs
}

// operationMethodUnique reports whether the program holds exactly one operation
// with the method, so the provenance label can take the definite article.
func (g *graphView) operationMethodUnique(method string) bool {
	count := 0
	for _, candidate := range g.byEntityType[iocontracts.CADGraphEntityOperation] {
		operation := g.nodes[candidate].Attributes.Operation
		if operation == nil || operation.Method != method {
			continue
		}
		count++
		if count > 1 {
			return false
		}
	}
	return count == 1
}

// cadqueryProfileExpression builds a CadQuery capabilityProfile expression. An
// `other` CadQuery capabilityProfile has no label in prompts.yaml, so it cannot
// be a clue; the renderer rejects it and the task is a render-time task defect,
// matching the rule for face values.
func (g *graphView) cadqueryProfileExpression(entity uuid.UUID) (iocontracts.ProvenanceCheck, bool) {
	attributes := g.nodes[entity].Attributes.CadQueryProfile
	if attributes == nil || !iocontracts.LabeledCadQueryProfileKind(attributes.CadQueryProfileKind) {
		return iocontracts.ProvenanceCheck{}, false
	}
	return iocontracts.ProvenanceCheck{
		ValueKind:           "profile",
		CadQueryProfileKind: pointerTo(string(attributes.CadQueryProfileKind)),
	}, true
}

// hasMeasurement reports whether every member of a reference set carries one
// measurement, which is what a measured-value condition needs.
func (s objectSet) hasMeasurement(graph *graphView, name string) bool {
	for _, member := range s.members {
		if _, ok := graph.measuredValue(member, name); !ok {
			return false
		}
	}
	return true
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
		if face == nil || !iocontracts.LabeledFaceSurfaceKind(face.FaceSurfaceKind) {
			// An unlabeled face value cannot be a clue.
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
		})
	}
	for _, position := range sortedKeys(positions) {
		specs = append(specs, factSpec{
			clueType: iocontracts.ClueProperty,
			check: iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
				Feature: featurePosition,
				Value:   position,
			}},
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
		for _, row := range projection.rows {
			value, ok := graph.measuredValue(row.entityKey, name)
			if !ok {
				// A candidate without the measurement is not selected by a
				// threshold on it (evaluateMeasurement skips it), so the fact
				// still narrows the cell. Dropping the whole measurement for
				// one missing candidate left operation cells with only
				// single-extension provenance facts.
				continue
			}
			values = append(values, value)
		}
		if len(values) < 2 {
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
				},
				factSpec{
					clueType: iocontracts.ClueProperty,
					check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
						Measurement: name,
						Comparator:  comparatorGT,
						Threshold:   &text,
					}},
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
			})
		}
	}
	return specs, nil
}

// numericAnswerText returns the printed text of a numeric answer, or the empty
// string for another answer kind.
func numericAnswerText(answer iocontracts.AnswerValue) string {
	switch answer.ValueKind {
	case "number":
		if answer.NumberText == nil {
			return ""
		}
		value, err := strconv.ParseFloat(*answer.NumberText, 64)
		if err != nil {
			return ""
		}
		return canonicalAnswerText(value)
	case "integer":
		if answer.Integer == nil {
			return ""
		}
		return strconv.FormatInt(*answer.Integer, 10)
	}
	return ""
}

// factStatesValue reports whether any number a fact prints reads as the answer.
// The number may be the fact's own threshold or range bound, the threshold of a
// reference filter ("a face whose edge count is greater than 14"), or the
// threshold of an angle or comparison clue; a prompt shows all of them, so all
// of them can leak.
func factStatesValue(fact factSpec, answerText string) bool {
	return checkStatesValue(fact.check, answerText)
}

// checkStatesValue reports whether one clue check prints the answer value.
func checkStatesValue(check iocontracts.ClueCheck, answerText string) bool {
	for _, text := range clueNumberTexts(check) {
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil {
			continue
		}
		if canonicalAnswerText(parsed) == answerText {
			return true
		}
	}
	return false
}

// clueNumberTexts lists every number a clue check prints.
func clueNumberTexts(check iocontracts.ClueCheck) []string {
	texts := make([]string, 0, 6)
	addProperty := func(property *iocontracts.PropertyCheck) {
		if property == nil {
			return
		}
		if property.Threshold != nil {
			texts = append(texts, *property.Threshold)
		}
		if property.Range != nil {
			texts = append(texts, property.Range.Minimum, property.Range.Maximum)
		}
	}
	addBinding := func(ref iocontracts.BindingRef) {
		addProperty(ref.Predicate)
	}
	addProperty(check.Property)
	if check.Relation != nil {
		addBinding(check.Relation.Object)
	}
	if check.Comparison != nil {
		addBinding(check.Comparison.Reference)
	}
	if check.AngleRelation != nil {
		texts = append(texts, check.AngleRelation.Threshold)
		addBinding(check.AngleRelation.Object)
	}
	return texts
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
				})
			}
		}
	}
	return specs
}

// relationDirections returns the directions a relation fact may read. A
// containment phrase reads with the task target on the contained side; an
// adjacent_to phrase is symmetric, so one direction is enough and evaluation
// reads both stored orientations.
func relationDirections(relation iocontracts.RelationType) []string {
	switch relation {
	case iocontracts.RelHasEdge:
		return []string{"object_to_subject"}
	case iocontracts.RelAdjacentTo:
		return []string{"subject_to_object"}
	default:
		return nil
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
		for _, other := range g.related(row.entityKey, relation, direction) {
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
		var bindings map[string][]uuid.UUID
		if spec.namedSet != nil {
			bindings = map[string][]uuid.UUID{spec.namedSet.label: spec.namedSet.members}
		}
		extension, err := evaluateCheckFor(graph, projection, spec.check, bindings)
		if err != nil {
			if spec.check.Aggregation != nil {
				// An aggregation whose readings tie inside the clear-case margin
				// is not admissible; it is not a fact, not a constructor defect.
				continue
			}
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
		clue := evaluatedClue{fact: spec, extension: extension, hash: hash}
		if spec.check.Aggregation != nil {
			aggregation := *spec.check.Aggregation
			clue.extend = func(current mask) mask {
				selected, err := evaluateAggregation(graph, projection, aggregation, current)
				if err != nil {
					return newMask(projection.size())
				}
				return selected
			}
		}
		facts = append(facts, clue)
	}
	return facts, nil
}

// factsTrueOf returns the factSet facts true of one witness, in canonical order:
// extension size ascending, then the stable hash of the typed check, capped at
// maxFacts (TG-13).
func factsTrueOf(factSet []evaluatedClue, witness, maxFacts int) []evaluatedClue {
	facts := make([]evaluatedClue, 0, len(factSet))
	for _, fact := range factSet {
		// An aggregation whose extension depends on the chain position may
		// select the witness after an earlier clue narrows the set, so it is
		// always a candidate fact for every witness.
		if fact.extend != nil || fact.extension.has(witness) {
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
		// A provenance clue is single-valued and binds no reference set, so it
		// has no clue reduction form (task-structure.md section 2.2, Q7).
		return nil
	}
	if spec.reference.ClueReductionForm != nil {
		form := iocontracts.ClueReductionForm(*spec.reference.ClueReductionForm)
		return &form
	}
	form := iocontracts.ReductionFiltered
	return &form
}

// satisfiesMargin reports whether every measurement predicate of a clue is at
// least the clear-case margin from every candidate value it was evaluated
// against.
func satisfiesMargin(graph *graphView, projection *projection, check iocontracts.ClueCheck, bindings map[string][]uuid.UUID) (bool, float64, error) {
	switch {
	case check.Property != nil:
		if check.Property.Comparator == comparatorEQ {
			// An equality predicate is exact (a parallel or perpendicular
			// rendering), not a threshold between candidate values.
			return true, math.Inf(1), nil
		}
		margin, err := measurementPredicateMargin(graph, projection, *check.Property)
		if err != nil {
			return false, 0, err
		}
		return margin >= predicateMargin, margin, nil
	case check.Comparison != nil:
		margin, err := comparisonPredicateMargin(graph, projection, *check.Comparison, bindings)
		if err != nil {
			return false, 0, err
		}
		return margin >= predicateMargin, margin, nil
	case check.AngleRelation != nil:
		if check.AngleRelation.Comparator == comparatorEQ {
			return true, math.Inf(1), nil
		}
		margin, err := anglePredicateMargin(graph, projection, *check.AngleRelation, bindings)
		if err != nil {
			return false, 0, err
		}
		return margin >= predicateMargin, margin, nil
	default:
		// A categorical, relation, or provenance predicate is exact.
		return true, math.Inf(1), nil
	}
}

// comparisonPredicateMargin is the smallest relative difference between the
// target values and the reference values a comparison reads. A comparison has
// no cut of its own; the two measured values must clear the margin.
func comparisonPredicateMargin(graph *graphView, projection *projection, check iocontracts.ComparisonCheck, bindings map[string][]uuid.UUID) (float64, error) {
	reference, err := graph.referenceSetFor(check.Reference, bindings)
	if err != nil {
		return 0, err
	}
	margin := math.Inf(1)
	for _, member := range reference {
		referenceValue, ok := graph.measuredValue(member, check.Measurement)
		if !ok {
			continue
		}
		for _, row := range projection.rows {
			value, ok := graph.measuredValue(row.entityKey, check.Measurement)
			if !ok {
				continue
			}
			if !compareValues(value, referenceValue, check.Comparator) {
				continue
			}
			if distance := relativeDistance(value, referenceValue); distance < margin {
				margin = distance
			}
		}
	}
	if math.IsInf(margin, 1) {
		return 0, fmt.Errorf("comparison measurement %q has no value", check.Measurement)
	}
	return margin, nil
}

// anglePredicateMargin is the smallest relative distance between an angle
// threshold and the angles it separates.
func anglePredicateMargin(graph *graphView, projection *projection, check iocontracts.AngleRelationCheck, bindings map[string][]uuid.UUID) (float64, error) {
	reference, err := graph.referenceSetFor(check.Object, bindings)
	if err != nil {
		return 0, err
	}
	threshold, err := strconv.ParseFloat(check.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("angle threshold %q: %w", check.Threshold, err)
	}
	margin := math.Inf(1)
	for _, row := range projection.rows {
		left, ok := graph.faceNormal(row.entityKey)
		if !ok {
			continue
		}
		for _, member := range reference {
			right, ok := graph.faceNormal(member)
			if !ok {
				continue
			}
			angle := angleDegrees(left, right)
			if !compareMeasurement(angle, check.Comparator, threshold, 0, 0) {
				continue
			}
			if distance := relativeDistance(angle, threshold); distance < margin {
				margin = distance
			}
		}
	}
	if math.IsInf(margin, 1) {
		return 0, fmt.Errorf("angle predicate has no candidate angle")
	}
	return margin, nil
}
