package construct_task_definitions

import (
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// The named reference set vocabulary. A set is a base set from one condition
// and up to maxNamedSetClues further conditions; a read contributes one step for
// every condition, so a set with three conditions contributes three reference
// steps. These constants are part of ConstructorVersion.
const (
	maxNamedSetClues        = 2
	maxNamedSetFacts        = 96
	maxNamedSetDeclarations = 2
)

// namedSetClue is one condition a set clue states, with the set it leaves.
type namedSetClue struct {
	clueType iocontracts.ClueType
	check    iocontracts.ClueCheck
	before   int
	after    int
	members  []uuid.UUID
}

// namedSetSpec is one declared set and the conditions that narrow it. It is
// evaluation state for the constructor; the persisted form is
// iocontracts.NamedReferenceSet plus the set clues in TaskClues.
type namedSetSpec struct {
	label       string
	category    iocontracts.TargetCategory
	declaration iocontracts.BindingRef
	base        []uuid.UUID
	clues       []namedSetClue
	members     []uuid.UUID
}

// namedReferenceSetSpecs builds the named reference set readers a P1 projection
// can use. A set is declared with one condition (a filtered reference under a
// label) and narrowed by one or two set clues; a target clue then reads it.
func namedReferenceSetSpecs(graph *graphView, projection *projection) []factSpec {
	categories := namedSetCategories(projection.category)
	if len(categories) == 0 {
		return nil
	}
	facts := make([]factSpec, 0, maxNamedSetFacts)
	seenChecks := map[string]struct{}{}
	declared := 0
	conditions := graph.objectSets()
	perDeclaration := maxNamedSetFacts / maxNamedSetDeclarations
	for _, set := range conditions {
		if len(facts) >= maxNamedSetFacts || declared >= maxNamedSetDeclarations {
			break
		}
		if !containsTargetCategory(categories, set.category) {
			continue
		}
		if _, _, ok := checkForObjectSet(set); !ok {
			continue
		}
		candidates := graph.candidates(set.category)
		if len(set.members) < 2 || len(set.members) >= len(candidates) {
			// A declaration condition must leave a set to narrow, and must not
			// name every candidate in the category.
			continue
		}
		before := len(facts)
		label := fmt.Sprintf("R%d", declared+1)
		declaration := set.binding()
		spec := &namedSetSpec{
			label:       label,
			category:    set.category,
			declaration: declaration,
			base:        set.members,
			members:     set.members,
		}
		expandNamedSet(graph, projection, spec, 0, before+perDeclaration, conditions, &facts, seenChecks)
		if len(facts) > before {
			declared++
		}
	}
	return facts
}

// namedSetCategories are the set categories a target category can read in the
// implemented vocabulary. A face reads a face set; an edge reads a face set
// through has_edge or an edge set through a measurement; a vertex reads a vertex
// set through a measurement.
func namedSetCategories(category iocontracts.TargetCategory) []iocontracts.TargetCategory {
	switch category {
	case iocontracts.TargetFace:
		return []iocontracts.TargetCategory{iocontracts.TargetFace}
	case iocontracts.TargetEdge:
		return []iocontracts.TargetCategory{iocontracts.TargetFace, iocontracts.TargetEdge}
	case iocontracts.TargetVertex:
		return []iocontracts.TargetCategory{iocontracts.TargetVertex}
	default:
		return nil
	}
}

func containsTargetCategory(values []iocontracts.TargetCategory, value iocontracts.TargetCategory) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// expandNamedSet appends the readers a set chain supports and recurses once more
// while the chain is below the cap. factLimit is the declaration's share of the
// fact budget, so one large declaration cannot crowd out its sibling set.
func expandNamedSet(graph *graphView, projection *projection, spec *namedSetSpec, depth, factLimit int, conditions []objectSet, facts *[]factSpec, seen map[string]struct{}) {
	if len(*facts) >= factLimit || len(*facts) >= maxNamedSetFacts {
		return
	}
	if len(spec.clues) > 0 {
		appendNamedSetReaders(graph, projection, spec, factLimit, facts, seen)
	}
	if depth >= maxNamedSetClues {
		return
	}
	for _, condition := range conditions {
		if condition.category != spec.category {
			continue
		}
		check, clueType, ok := checkForObjectSet(condition)
		if !ok {
			continue
		}
		members := intersectEntities(spec.members, condition.members)
		if len(members) == 0 || len(members) >= len(spec.members) {
			continue
		}
		next := &namedSetSpec{
			label:       spec.label,
			category:    spec.category,
			declaration: spec.declaration,
			base:        spec.base,
			clues: append(append([]namedSetClue{}, spec.clues...), namedSetClue{
				clueType: clueType,
				check:    check,
				before:   len(spec.members),
				after:    len(members),
				members:  members,
			}),
			members: members,
		}
		expandNamedSet(graph, projection, next, depth+1, factLimit, conditions, facts, seen)
		if len(*facts) >= factLimit || len(*facts) >= maxNamedSetFacts {
			return
		}
	}
}

// appendNamedSetReaders adds one fact per target clue that reads the set. A set
// clue is kept only when removing it changes the reader's extension: the set
// would otherwise shrink without changing the answer (task-structure.md 2.2).
func appendNamedSetReaders(graph *graphView, projection *projection, spec *namedSetSpec, factLimit int, facts *[]factSpec, seen map[string]struct{}) {
	binding := namedReferenceBinding(spec)
	for _, check := range namedReaderChecks(graph, projection, spec) {
		if len(*facts) >= factLimit || len(*facts) >= maxNamedSetFacts {
			return
		}
		bindings := map[string][]uuid.UUID{spec.label: spec.members}
		extension, err := evaluateCheckFor(graph, projection, check, bindings)
		if err != nil || extension.empty() || extension.equal(projection.all()) {
			continue
		}
		if !namedSetCluesNecessary(graph, projection, spec, check, extension) {
			continue
		}
		hash := clueHash(check)
		key := spec.label + "|" + hash
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		reference := binding
		if checkReference, ok := referenceOfCheck(check); ok {
			// An aggregated read carries the reduction on the check's reference,
			// not on the set's bare label binding.
			reference = checkReference
		}
		*facts = append(*facts, factSpec{
			clueType:  namedReaderClueType(check),
			check:     check,
			reference: &reference,
			namedSet:  spec,
		})
	}
}

// namedReaderChecks enumerates the clue shapes that can read a named set for one
// target projection: a relation, a comparison, or a measured angle, and the
// aggregated relation and same-category size comparison. Direct reads come
// first, so the fact cap never drops them for an aggregated read.
func namedReaderChecks(graph *graphView, projection *projection, spec *namedSetSpec) []iocontracts.ClueCheck {
	checks := make([]iocontracts.ClueCheck, 0, 32)
	binding := namedReferenceBinding(spec)
	if relation := namedRelationCheck(projection.category, spec.category); relation != nil {
		check := *relation
		check.Object = binding
		checks = append(checks, iocontracts.ClueCheck{Relation: &check})
	}
	for _, measurement := range acceptedMeasurementNames(projection.category) {
		if !setHasMeasurement(graph, spec.members, measurement) {
			continue
		}
		for _, comparator := range []string{comparatorLT, comparatorGT} {
			check := iocontracts.ComparisonCheck{
				Measurement: measurement,
				Comparator:  comparator,
				Reference:   binding,
			}
			checks = append(checks, iocontracts.ClueCheck{Comparison: &check})
		}
	}
	if projection.category == iocontracts.TargetFace && spec.category == iocontracts.TargetFace {
		values := make([]float64, 0, projection.size()*len(spec.members))
		for _, row := range projection.rows {
			left, ok := graph.faceNormal(row.entityKey)
			if !ok {
				continue
			}
			for _, member := range spec.members {
				right, ok := graph.faceNormal(member)
				if !ok {
					continue
				}
				values = append(values, angleDegrees(left, right))
			}
		}
		for _, angleSpec := range thresholdSpecsFromValues(measurementAngle, values) {
			if angleSpec.check.Property == nil || angleSpec.check.Property.Threshold == nil {
				continue
			}
			check := iocontracts.AngleRelationCheck{
				Measurement: measurementAngle,
				Comparator:  angleSpec.check.Property.Comparator,
				Threshold:   *angleSpec.check.Property.Threshold,
				Object:      binding,
			}
			checks = append(checks, iocontracts.ClueCheck{AngleRelation: &check})
		}
	}
	checks = append(checks, namedAggregatedReaderChecks(graph, projection, spec)...)
	return checks
}

// namedAggregatedReaderChecks enumerates the readers that reduce the set to one
// entity before reading it, as "the target face is adjacent to the second
// largest of the faces in R1" (reference-forms.md, task-structure.md 2.2). The
// reference phrase states the direction and ordinal but not the ordering
// measurement, so the reduction orders the set by its category's size scalar: a
// face set by area and an edge set by length. A vertex set has no size scalar
// and gets no aggregated read (Q12). The reduction adds one reference condition
// step; the clue states the relation or comparison it reads.
func namedAggregatedReaderChecks(graph *graphView, projection *projection, spec *namedSetSpec) []iocontracts.ClueCheck {
	measurement, ok := namedSetSizeMeasurement(spec.category)
	if !ok || len(spec.members) < 2 || !setHasMeasurement(graph, spec.members, measurement) {
		return nil
	}
	checks := make([]iocontracts.ClueCheck, 0, 32)
	for _, reduction := range namedSetReductions(measurement, len(spec.members)) {
		aggregation := reduction
		binding := namedReferenceBinding(spec)
		binding.Aggregation = &aggregation
		form := string(iocontracts.ReductionAggregated)
		binding.ClueReductionForm = &form
		if relation := namedRelationCheck(projection.category, spec.category); relation != nil {
			check := *relation
			check.Object = binding
			checks = append(checks, iocontracts.ClueCheck{Relation: &check})
		}
		if projection.category != spec.category {
			// A cross-category comparison would compare a metric the reduced
			// member does not carry, or one the phrase's ordering does not name.
			continue
		}
		for _, comparator := range []string{comparatorLT, comparatorGT} {
			checks = append(checks, iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
				Measurement: measurement,
				Comparator:  comparator,
				Reference:   binding,
			}})
		}
	}
	return checks
}

// namedSetSizeMeasurement is the ordering scalar an aggregated read of a named
// set uses, or false when the set category has no size scalar. It is the graph
// measurement an extreme aggregation states for the same category.
func namedSetSizeMeasurement(category iocontracts.TargetCategory) (string, bool) {
	switch category {
	case iocontracts.TargetFace:
		return measurementArea, true
	case iocontracts.TargetEdge:
		return measurementLength, true
	default:
		return "", false
	}
}

// namedSetReductions names the extreme and rank reductions of one set, in a
// stable order. An extreme comes first, then the rank ordinals second through
// fifth, each direction. The ordinal cap matches the rank clue vocabulary.
func namedSetReductions(measurement string, size int) []iocontracts.AggregationCheck {
	reductions := make([]iocontracts.AggregationCheck, 0, 2*size)
	for _, extreme := range []string{"max", "min"} {
		value := extreme
		reductions = append(reductions, iocontracts.AggregationCheck{
			Scope:           "reference",
			AggregationKind: "extreme",
			Measurement:     measurement,
			Extreme:         &value,
		})
	}
	for ordinal := 2; ordinal <= size && ordinal <= 5; ordinal++ {
		for _, extreme := range []string{"max", "min"} {
			value := extreme
			rank := ordinal
			reductions = append(reductions, iocontracts.AggregationCheck{
				Scope:           "reference",
				AggregationKind: "rank",
				Measurement:     measurement,
				Extreme:         &value,
				Rank:            &rank,
			})
		}
	}
	return reductions
}

// namedRelationCheck names the relation a target category reads from a set
// category, or nil when the graph has no such relation phrase.
func namedRelationCheck(target, set iocontracts.TargetCategory) *iocontracts.RelationCheck {
	switch {
	case target == iocontracts.TargetFace && set == iocontracts.TargetFace:
		return &iocontracts.RelationCheck{RelationType: string(iocontracts.RelAdjacentTo), Direction: "subject_to_object"}
	case target == iocontracts.TargetEdge && set == iocontracts.TargetFace:
		return &iocontracts.RelationCheck{RelationType: string(iocontracts.RelHasEdge), Direction: "object_to_subject"}
	default:
		return nil
	}
}

// namedReaderClueType maps a reader check to its clue type.
func namedReaderClueType(check iocontracts.ClueCheck) iocontracts.ClueType {
	switch {
	case check.Relation != nil, check.AngleRelation != nil:
		return iocontracts.ClueRelation
	case check.Comparison != nil:
		return iocontracts.ClueComparison
	default:
		return iocontracts.ClueProperty
	}
}

// namedSetCluesNecessary decides the set-clue necessity rule for one reader: for
// every set clue, removing it must change the reader's extension. Removing a
// clue cannot add a member, so a changed extension also changes which target
// candidates the clue selects.
func namedSetCluesNecessary(graph *graphView, projection *projection, spec *namedSetSpec, check iocontracts.ClueCheck, final mask) bool {
	for skip := range spec.clues {
		members := applyNamedSetClues(spec.base, spec.clues, skip)
		if checkReferenceAggregates(check) && len(members) < 2 {
			// Without the clue the reduction has no order to read, so the
			// clue is necessary rather than removable.
			continue
		}
		bindings := map[string][]uuid.UUID{spec.label: members}
		extension, err := evaluateCheckFor(graph, projection, check, bindings)
		if err != nil {
			if errors.Is(err, errReductionUndefined) {
				// The clue is what makes the reduction readable, so removing
				// it does not leave the same reader extension.
				continue
			}
			return false
		}
		if extension.equal(final) {
			return false
		}
	}
	return true
}

// checkReferenceAggregates reports whether a clue's reference reduces its set
// with an extreme or rank.
func checkReferenceAggregates(check iocontracts.ClueCheck) bool {
	switch {
	case check.Relation != nil:
		return check.Relation.Object.Aggregation != nil
	case check.Comparison != nil:
		return check.Comparison.Reference.Aggregation != nil
	case check.AngleRelation != nil:
		return check.AngleRelation.Object.Aggregation != nil
	default:
		return false
	}
}

// applyNamedSetClues applies every set clue except one. The order is the set
// clue order, so the result is the set the chain would hold without that clue.
func applyNamedSetClues(base []uuid.UUID, clues []namedSetClue, skip int) []uuid.UUID {
	members := append([]uuid.UUID{}, base...)
	for index, clue := range clues {
		if index == skip {
			continue
		}
		members = intersectEntities(members, clue.members)
	}
	return members
}

// setHasMeasurement reports whether every member of a set carries a measurement.
func setHasMeasurement(graph *graphView, members []uuid.UUID, measurement string) bool {
	if len(members) == 0 {
		return false
	}
	for _, member := range members {
		if _, ok := graph.measuredValue(member, measurement); !ok {
			return false
		}
	}
	return true
}

// intersectEntities returns the members of left that also occur in right,
// preserving left's stable order.
func intersectEntities(left, right []uuid.UUID) []uuid.UUID {
	inRight := make(map[uuid.UUID]struct{}, len(right))
	for _, member := range right {
		inRight[member] = struct{}{}
	}
	result := make([]uuid.UUID, 0, len(left))
	for _, member := range left {
		if _, ok := inRight[member]; ok {
			result = append(result, member)
		}
	}
	return result
}

// namedReferenceBinding is the set expression a reader names. The label is the
// identity; the category is carried so the renderer can qualify the phrase.
func namedReferenceBinding(spec *namedSetSpec) iocontracts.BindingRef {
	label := spec.label
	category := string(spec.category)
	form := string(iocontracts.ReductionNamedReferenceSet)
	return iocontracts.BindingRef{
		ValueKind:         "reference_set",
		ClueReductionForm: &form,
		Category:          &category,
		ReferenceSetLabel: &label,
	}
}

// checkForObjectSet turns one filtered object set into the clue check that
// states its condition. A bare category set has no condition and is not a set
// clue or a named set declaration.
func checkForObjectSet(set objectSet) (iocontracts.ClueCheck, iocontracts.ClueType, bool) {
	switch {
	case set.faceSurfaceKind != "":
		return iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
			Feature: featureFaceSurfaceKind,
			Value:   set.faceSurfaceKind,
		}}, iocontracts.ClueProperty, true
	case set.position != "":
		return iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
			Feature: featurePosition,
			Value:   set.position,
		}}, iocontracts.ClueProperty, true
	case set.axis != "":
		axis := set.axis
		threshold := "0"
		return iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
			Measurement: measurementAngle,
			Comparator:  comparatorEQ,
			Threshold:   &threshold,
			Axis:        &axis,
		}}, iocontracts.ClueProperty, true
	case set.predicate != nil:
		predicate := *set.predicate
		return iocontracts.ClueCheck{Property: &predicate}, iocontracts.ClueProperty, true
	default:
		return iocontracts.ClueCheck{}, "", false
	}
}

// namedSetClueTask renders one set clue. The subject is the set binding, and
// the result counts the set's members, not the target candidates.
func namedSetClueTask(order int, label string, category iocontracts.TargetCategory, clue namedSetClue, evidence []iocontracts.EvidenceRef, reduction *iocontracts.ClueReductionForm) iocontracts.TaskClue {
	subject := namedReferenceBinding(&namedSetSpec{label: label, category: category})
	bound := append([]uuid.UUID{}, clue.members...)
	return iocontracts.TaskClue{
		ClueID:   fmt.Sprintf("clue-%d", order),
		Order:    order,
		ClueType: clue.clueType,
		Subject:  subject,
		Check:    clue.check,
		Result: iocontracts.ClueResult{
			BeforeCount:       clue.before,
			AfterCount:        clue.after,
			BoundEntities:     bound,
			ClueReductionForm: reduction,
			EvidenceRefs:      evidence,
		},
	}
}

// namedSetCluesNecessaryForChain decides the set-clue necessity rule against the
// final answer: removing one set clue must leave at least two distinct answers
// or change the answer. The reader-extension test at fact enumeration is a
// cheaper first filter; this recheck catches a set clue another target clue
// already subsumes.
func namedSetCluesNecessaryForChain(graph *graphView, projected *projection, possible mask, chain []evaluatedClue, witness int) (bool, error) {
	goldText, ok := projected.answerTextForChain(witness, possible, chain)
	if !ok {
		return false, fmt.Errorf("the chain has no answer for the witness")
	}
	for index, clue := range chain {
		if clue.fact.namedSet == nil {
			continue
		}
		spec := clue.fact.namedSet
		for skip := range spec.clues {
			members := applyNamedSetClues(spec.base, spec.clues, skip)
			if checkReferenceAggregates(clue.fact.check) && len(members) < 2 {
				// Without the clue the reduction has no order to read, so the
				// clue is necessary rather than removable.
				continue
			}
			bindings := map[string][]uuid.UUID{spec.label: members}
			extension, err := evaluateCheckFor(graph, projected, clue.fact.check, bindings)
			if err != nil {
				if errors.Is(err, errReductionUndefined) {
					continue
				}
				return false, err
			}
			modified := append([]evaluatedClue{}, chain...)
			modified[index].extension = extension
			_, _, final := applyChain(possible, modified)
			distinct := projected.distinctAnswers(final)
			if distinct >= 2 {
				continue
			}
			if distinct == 1 {
				indices := final.indices()
				if len(indices) == 0 {
					continue
				}
				if projected.meaning == iocontracts.AnswerRank {
					if indices[0] != witness {
						continue
					}
					answer, ok := projected.answerTextForChain(witness, possible, modified)
					if !ok || answer != goldText {
						continue
					}
				} else if projected.rows[indices[0]].text != goldText {
					continue
				}
			}
			return false, nil
		}
	}
	return true, nil
}

// namedSetVersionCheck records the last set clue that narrowed the set on a
// reader's binding, so the renderer can say `the face R1 from clue n`. The
// extension is unchanged: the label still names the set.
func namedSetVersionCheck(check iocontracts.ClueCheck, setClues []iocontracts.TaskClue, label string) iocontracts.ClueCheck {
	version := ""
	for _, clue := range setClues {
		if clue.Subject.ReferenceSetLabel != nil && *clue.Subject.ReferenceSetLabel == label {
			version = clue.ClueID
		}
	}
	if version == "" {
		return check
	}
	switch {
	case check.Relation != nil:
		relation := *check.Relation
		relation.Object.ClueID = &version
		check.Relation = &relation
	case check.AngleRelation != nil:
		angle := *check.AngleRelation
		angle.Object.ClueID = &version
		check.AngleRelation = &angle
	case check.Comparison != nil:
		comparison := *check.Comparison
		comparison.Reference.ClueID = &version
		check.Comparison = &comparison
	}
	return check
}

// namedSetDeclarations maps the chain's named sets to their persisted
// declarations, with the set clue ids in the order they appear in the task.
func namedSetDeclarations(chain []evaluatedClue, taskClues []iocontracts.TaskClue) []iocontracts.NamedReferenceSet {
	seen := map[string]struct{}{}
	declarations := make([]iocontracts.NamedReferenceSet, 0, 1)
	for _, clue := range chain {
		if clue.fact.namedSet == nil {
			continue
		}
		spec := clue.fact.namedSet
		if _, ok := seen[spec.label]; ok {
			continue
		}
		seen[spec.label] = struct{}{}
		clueIDs := make([]string, 0, len(spec.clues))
		for _, taskClue := range taskClues {
			if taskClue.Subject.ReferenceSetLabel != nil && *taskClue.Subject.ReferenceSetLabel == spec.label {
				clueIDs = append(clueIDs, taskClue.ClueID)
			}
		}
		declarations = append(declarations, iocontracts.NamedReferenceSet{
			Label:         spec.label,
			Category:      spec.category,
			StateScope:    iocontracts.StateScopeFinal,
			Declaration:   spec.declaration,
			DeclaredCount: len(spec.base),
			ClueIDs:       clueIDs,
		})
	}
	sort.SliceStable(declarations, func(left, right int) bool { return declarations[left].Label < declarations[right].Label })
	return declarations
}
