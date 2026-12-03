package construct_task_definitions

import (
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// deriveCensus summarizes what one graph can support. It is a function of the
// graph, not an artifact (TG-9), and 03a stores the same projection in the plan
// so 03b reads it instead of deriving it twice.
func deriveCensus(graph *graphView) iocontracts.ProgramCapabilityCensus {
	census := iocontracts.ProgramCapabilityCensus{
		TargetCategories:          []iocontracts.TargetCategory{},
		ClueConstructors:          []iocontracts.ClueConstructor{},
		ClueReductionForms:        map[iocontracts.ClueType][]iocontracts.ClueReductionForm{},
		Measurements:              map[string][]string{},
		AnswerMeanings:            []iocontracts.AnswerMeaning{},
		MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{},
		EntityCounts:              map[iocontracts.TargetCategory]int{},
	}
	categories := []iocontracts.TargetCategory{
		iocontracts.TargetSolidState,
		iocontracts.TargetFace,
		iocontracts.TargetEdge,
		iocontracts.TargetVertex,
		iocontracts.TargetOperation,
		iocontracts.TargetFeature,
		iocontracts.TargetCadQueryProfile,
		iocontracts.TargetRegion,
		iocontracts.TargetCadQuerySelectorResult,
	}
	answerMeanings := map[iocontracts.AnswerMeaning]struct{}{}
	for _, category := range categories {
		members := graph.candidates(category)
		if len(members) == 0 {
			continue
		}
		census.TargetCategories = append(census.TargetCategories, category)
		census.EntityCounts[category] = len(members)
		for _, meaning := range searchableAnswerMeaningsFor(category, len(members)) {
			projection, err := projectAnswers(graph, category, meaning, nativeFormatFor(meaning))
			if err != nil {
				continue
			}
			answerMeanings[meaning] = struct{}{}
			census.MaxTaskReasoningStepCount = append(census.MaxTaskReasoningStepCount, iocontracts.TaskStepBound{
				TargetCategory: category,
				AnswerMeaning:  meaning,
				MaxSteps:       maxStepsFor(projection),
			})
		}
		// Distance is a pair answer: its projection needs the reference set a
		// clue binds, so the census bounds it from the target's area projection
		// instead of projecting it without a reference. The constructible
		// minimum is one clue plus its reference condition plus the answer step.
		if category == iocontracts.TargetFace && len(members) > 1 {
			if base, err := projectAnswers(graph, category, iocontracts.AnswerArea, iocontracts.FormatNumber); err == nil {
				answerMeanings[iocontracts.AnswerDistance] = struct{}{}
				census.MaxTaskReasoningStepCount = append(census.MaxTaskReasoningStepCount, iocontracts.TaskStepBound{
					TargetCategory: category,
					AnswerMeaning:  iocontracts.AnswerDistance,
					MaxSteps:       maxStepsForPair(base),
				})
			}
		}
		census.Measurements[string(category)] = presentMeasurements(graph, category, members)
	}
	census.AnswerMeanings = sortedAnswerMeanings(answerMeanings)
	census.ClueConstructors = clueConstructors(graph, categories)
	census.ClueReductionForms[iocontracts.ClueProperty] = nil
	census.ClueReductionForms[iocontracts.ClueRelation] = []iocontracts.ClueReductionForm{
		iocontracts.ReductionFiltered, iocontracts.ReductionSelectedInEarlierClue, iocontracts.ReductionNamedReferenceSet,
	}
	census.ClueReductionForms[iocontracts.ClueComparison] = []iocontracts.ClueReductionForm{
		iocontracts.ReductionFiltered, iocontracts.ReductionNamedReferenceSet,
	}
	census.ClueReductionForms[iocontracts.ClueProvenance] = nil
	census.StatesWithPointProbe = 0
	for _, member := range graph.candidates(iocontracts.TargetSolidState) {
		if graph.hasRelation(member, iocontracts.RelHasPointProbe) {
			census.StatesWithPointProbe++
		}
	}
	return census
}

// nativeFormatFor is the native answer format of one meaning.
func nativeFormatFor(meaning iocontracts.AnswerMeaning) iocontracts.AnswerFormat {
	format, err := nativeAnswerFormat(meaning)
	if err != nil {
		return ""
	}
	return format
}

// maxStepsFor is the census's upper bound: m - 1 necessary clues, each with at
// most one inline reference condition, plus the answer step. A value answer with
// `m` distinct answers supports at most `2(m - 1) + 1` steps; an identity answer
// uses the candidate count and supports at most `2(n - 1)`. A named reference
// set replaces one inline reference with its declaration and set clues, which
// maximumClueStepCount accounts for. The plan max, not the census, decides which
// step counts are attempted.
func maxStepsFor(projection *projection) int {
	return maximumTaskSteps(projection)
}

// maxStepsForPair bounds a pair answer from its target's non-pair projection.
// The pair answer has at most one distinct value per target candidate, so the
// target supports at most size-1 necessary clues; each may carry a reference
// condition. A pair answer needs at least one clue and its reference condition,
// so the bound is floored at three.
func maxStepsForPair(base *projection) int {
	maxClues := base.size() - 1
	steps := 2*maxClues + 1
	if steps < 3 {
		return 3
	}
	return steps
}

func presentMeasurements(graph *graphView, category iocontracts.TargetCategory, members []uuid.UUID) []string {
	present := make([]string, 0, 8)
	for _, name := range acceptedMeasurementNames(category) {
		complete := true
		for _, member := range members {
			if _, ok := graph.measuredValue(member, name); !ok {
				complete = false
				break
			}
		}
		if complete {
			present = append(present, name)
		}
	}
	return present
}

func clueConstructors(graph *graphView, categories []iocontracts.TargetCategory) []iocontracts.ClueConstructor {
	constructors := make([]iocontracts.ClueConstructor, 0, 16)
	for _, relation := range relationTypes {
		present := false
		for _, category := range categories {
			for _, member := range graph.candidates(category) {
				if graph.hasRelation(member, relation) {
					present = true
					break
				}
			}
			if present {
				break
			}
		}
		if !present {
			continue
		}
		relationType := string(relation)
		constructors = append(constructors, iocontracts.ClueConstructor{
			ClueType:     iocontracts.ClueRelation,
			RelationType: &relationType,
		})
	}
	for _, category := range categories {
		for _, name := range acceptedMeasurementNames(category) {
			measurement := name
			constructors = append(constructors, iocontracts.ClueConstructor{
				ClueType:    iocontracts.ClueProperty,
				Measurement: &measurement,
			})
		}
	}
	if graph.hasFaceTargets() {
		constructors = append(constructors, iocontracts.ClueConstructor{ClueType: iocontracts.ClueComparison})
	}
	if graph.hasProvenanceTargets() {
		constructors = append(constructors, iocontracts.ClueConstructor{ClueType: iocontracts.ClueProvenance})
	}
	return constructors
}

// hasFaceTargets reports whether the graph holds a face that can carry a
// direction or measured-angle fact.
func (g *graphView) hasFaceTargets() bool {
	return len(g.candidates(iocontracts.TargetFace)) > 0
}

// hasProvenanceTargets reports whether any entity names a creating operation or
// a CadQuery capabilityProfile expression.
func (g *graphView) hasProvenanceTargets() bool {
	for _, entityType := range []iocontracts.CADGraphEntityType{
		iocontracts.CADGraphEntityOperation,
		iocontracts.CADGraphEntityFeature,
		iocontracts.CADGraphEntitySolidState,
		iocontracts.CADGraphEntityRegion,
		iocontracts.CADGraphEntityCadQueryProfile,
	} {
		for _, key := range g.byEntityType[entityType] {
			if g.nodes[key].OperationID != nil {
				return true
			}
		}
	}
	return false
}

func sortedAnswerMeanings(values map[iocontracts.AnswerMeaning]struct{}) []iocontracts.AnswerMeaning {
	meanings := make([]iocontracts.AnswerMeaning, 0, len(values))
	for meaning := range values {
		meanings = append(meanings, meaning)
	}
	sort.Slice(meanings, func(left, right int) bool { return meanings[left] < meanings[right] })
	return meanings
}

// planCensus reads the plan's census entry when it names the graph under test.
// A stale entry keyed to another graph identity is ignored, so a plan cannot make
// 03b construct a shape the graph lost. The caller derives the census from the
// graph when the plan holds no entry.
func planCensus(plan iocontracts.TaskQuotaPlan, programSHA256, graphIdentity string) (iocontracts.ProgramCapabilityCensus, bool) {
	for _, entry := range plan.ProgramCensus {
		if entry.ProgramSHA256 == programSHA256 && entry.GraphIdentitySHA256 == graphIdentity {
			return entry.Census, true
		}
	}
	return iocontracts.ProgramCapabilityCensus{}, false
}

// censusSupports reports whether the census lets the program attempt a task at
// the requested step count. An empty bound list is treated as unsupported, so a
// stale or partial census cannot widen the plan.
func censusSupports(census iocontracts.ProgramCapabilityCensus, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, steps int) bool {
	for _, bound := range census.MaxTaskReasoningStepCount {
		if bound.TargetCategory == category && bound.AnswerMeaning == meaning {
			return bound.MaxSteps >= steps
		}
	}
	return false
}
