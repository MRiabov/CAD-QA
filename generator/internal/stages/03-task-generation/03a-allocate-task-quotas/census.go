package allocate_task_quotas

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// censusGraph is the loaded and indexed form of one program's CAD graph. The
// shard loader decodes a 02c part once and builds one censusGraph per program
// it holds (a-support-derivation.md).
type censusGraph struct {
	programID     string
	programSHA256 string
	identity      string
	// stateIDs maps an entity to its state scope. An entity with no state row
	// has no entry.
	stateIDs     map[uuid.UUID]string
	byEntityType map[iocontracts.CADGraphEntityType][]uuid.UUID
	finalState   uuid.UUID
	// finalStateScope is the final state's state id, or its local id when the
	// row carries no state id.
	finalStateScope string
	relations       map[relationKey]struct{}
	targets         map[relationKey][]uuid.UUID
	measurements    map[measurementKey]censusMeasurement
	// hasOperation records whether any graph entity carries an operation id.
	// Provenance is a fact about the operation that created an entity; the
	// shard projection keeps the id but not the operation attributes.
	hasOperation bool
}

type relationKey struct {
	entity   uuid.UUID
	relation iocontracts.RelationType
}

type measurementKey struct {
	subject         uuid.UUID
	measurementKind iocontracts.MeasurementType
}

// censusMeasurement is the part of a graph measurement the census reads. The
// value is a tagged union; the loader keeps the arms a value answer can return
// so the canonical text matches `03b`'s `same_answer`.
type censusMeasurement struct {
	scalar        *float64
	integer       *int64
	point         *iocontracts.Point3D
	boundingBox   *iocontracts.BoundingBox
	topologyDelta *iocontracts.TopologyDelta
}

// newCensusGraph returns the empty indexes for one program in a shard.
func newCensusGraph(program ProgramGraph) *censusGraph {
	return &censusGraph{
		programID:     program.ProgramID,
		programSHA256: program.ProgramSHA256,
		stateIDs:      map[uuid.UUID]string{},
		byEntityType:  map[iocontracts.CADGraphEntityType][]uuid.UUID{},
		relations:     map[relationKey]struct{}{},
		targets:       map[relationKey][]uuid.UUID{},
		measurements:  map[measurementKey]censusMeasurement{},
	}
}

// finalStateID is the state id every candidate belongs to.
func (g *censusGraph) finalStateID() string {
	return g.finalStateScope
}

// candidates returns the entities of one target category in the final state
// scope. The solid state category binds the single final state.
func (g *censusGraph) candidates(category iocontracts.TargetCategory) []uuid.UUID {
	if category == iocontracts.TargetSolidState {
		return []uuid.UUID{g.finalState}
	}
	entityType := iocontracts.CADGraphEntityType(category)
	result := make([]uuid.UUID, 0, len(g.byEntityType[entityType]))
	state := g.finalStateID()
	for _, key := range g.byEntityType[entityType] {
		if stateID, ok := g.stateIDs[key]; ok && stateID != state {
			continue
		}
		result = append(result, key)
	}
	return result
}

// hasRelation reports whether the relation row exists in either direction.
func (g *censusGraph) hasRelation(entity uuid.UUID, relation iocontracts.RelationType) bool {
	_, ok := g.relations[relationKey{entity: entity, relation: relation}]
	return ok
}

// measuredValue returns the canonical float of one task-level measurement name
// on one entity, or false when the graph does not measure it. A measurement
// name is a task-level reading of a graph row: `centroid_x` reads the x
// component of the `centroid` measurement.
func (g *censusGraph) measuredValue(entity uuid.UUID, name string) (float64, bool) {
	switch name {
	case measurementCentroidX, measurementCentroidY, measurementCentroidZ:
		row, ok := g.measurement(entity, iocontracts.MeasureCentroid)
		if !ok || row.point == nil {
			return 0, false
		}
		switch name {
		case measurementCentroidX:
			return row.point.X, true
		case measurementCentroidY:
			return row.point.Y, true
		default:
			return row.point.Z, true
		}
	case measurementArea:
		return g.scalarMeasurement(entity, iocontracts.MeasureArea)
	case measurementLength:
		return g.scalarMeasurement(entity, iocontracts.MeasureLength)
	case measurementVolume:
		return g.scalarMeasurement(entity, iocontracts.MeasureVolume)
	case measurementFaceCount:
		return g.integerMeasurement(entity, iocontracts.MeasureFaceCount)
	case measurementEdgeCount:
		return g.integerMeasurement(entity, iocontracts.MeasureEdgeCount)
	case measurementVertexCount:
		return g.integerMeasurement(entity, iocontracts.MeasureVertexCount)
	default:
		return 0, false
	}
}

// resolvedValue reads a task-level measurement, resolving a feature's volume
// through the region it removes (DS-REQ-48).
func (g *censusGraph) resolvedValue(entity uuid.UUID, name string) (float64, bool) {
	if name == measurementVolume {
		if region, ok := g.featureRemovedRegion(entity); ok {
			return g.measuredValue(region, measurementVolume)
		}
	}
	return g.measuredValue(entity, name)
}

// featureRemovedRegion returns the region a feature removes.
func (g *censusGraph) featureRemovedRegion(feature uuid.UUID) (uuid.UUID, bool) {
	for _, region := range g.targets[relationKey{entity: feature, relation: iocontracts.RelRemovesMaterial}] {
		if _, ok := g.measuredValue(region, measurementVolume); ok {
			return region, true
		}
	}
	return uuid.Nil, false
}

func (g *censusGraph) featureRegionVolume(feature uuid.UUID) (float64, bool) {
	region, ok := g.featureRemovedRegion(feature)
	if !ok {
		return 0, false
	}
	return g.measuredValue(region, measurementVolume)
}

// rankMeasurementFor is the ordering measurement a rank answer declares for one
// category.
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

func (g *censusGraph) measurement(subject uuid.UUID, measurementKind iocontracts.MeasurementType) (censusMeasurement, bool) {
	row, ok := g.measurements[measurementKey{subject: subject, measurementKind: measurementKind}]
	return row, ok
}

func (g *censusGraph) scalarMeasurement(entity uuid.UUID, measurementKind iocontracts.MeasurementType) (float64, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.scalar == nil {
		return 0, false
	}
	return *row.scalar, true
}

func (g *censusGraph) integerMeasurement(entity uuid.UUID, measurementKind iocontracts.MeasurementType) (float64, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.integer == nil {
		return 0, false
	}
	return float64(*row.integer), true
}

// p0TargetCategories is the P0 target-category set (capability-coverage.md). A
// CadQuery workplane is P1 and a scalar value is not a target, so neither is
// listed.
var p0TargetCategories = []iocontracts.TargetCategory{
	iocontracts.TargetSolidState,
	iocontracts.TargetFace,
	iocontracts.TargetEdge,
	iocontracts.TargetVertex,
	iocontracts.TargetFeature,
	iocontracts.TargetOperation,
	iocontracts.TargetCadQueryProfile,
	iocontracts.TargetRegion,
	iocontracts.TargetCadQuerySelectorResult,
}

// choiceMinimum is the smallest multiple-choice pool. An identity task whose
// penultimate set is smaller than this is rejected by 03b's choice_pool_valid,
// so the census does not claim it.
const choiceMinimum = 5

// answerMeaningsForCategory is the P0 answer-meaning set of one target category
// (capability-coverage.md#p0-answer-meanings). Identity reaches every category.
func answerMeaningsForCategory(category iocontracts.TargetCategory) []iocontracts.AnswerMeaning {
	switch category {
	case iocontracts.TargetSolidState:
		return []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity, iocontracts.AnswerVolume, iocontracts.AnswerCount,
			iocontracts.AnswerMembership, iocontracts.AnswerPosition, iocontracts.AnswerExtent,
		}
	case iocontracts.TargetFace:
		return []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity, iocontracts.AnswerArea, iocontracts.AnswerAngle,
			iocontracts.AnswerCount, iocontracts.AnswerDistance, iocontracts.AnswerPosition,
			iocontracts.AnswerRank,
		}
	case iocontracts.TargetEdge:
		return []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity, iocontracts.AnswerLength, iocontracts.AnswerPosition,
			iocontracts.AnswerRank,
		}
	case iocontracts.TargetVertex:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerIdentity, iocontracts.AnswerPosition}
	case iocontracts.TargetFeature:
		return []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity, iocontracts.AnswerVolume, iocontracts.AnswerRank,
		}
	case iocontracts.TargetOperation:
		return []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity, iocontracts.AnswerMaterialChange,
			iocontracts.AnswerTopologyChange,
		}
	case iocontracts.TargetCadQueryProfile:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerIdentity, iocontracts.AnswerArea}
	case iocontracts.TargetRegion:
		return []iocontracts.AnswerMeaning{
			iocontracts.AnswerIdentity, iocontracts.AnswerVolume, iocontracts.AnswerPosition,
		}
	case iocontracts.TargetCadQuerySelectorResult:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerIdentity, iocontracts.AnswerCount}
	default:
		return nil
	}
}

// meaningMeasurement maps an answer meaning and target category to the graph
// measurement that supplies it. Identity and membership have no measurement:
// identity reads the target binding and membership reads the point probe.
func meaningMeasurement(category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) (iocontracts.MeasurementType, bool) {
	switch meaning {
	case iocontracts.AnswerVolume:
		return iocontracts.MeasureVolume, true
	case iocontracts.AnswerArea:
		return iocontracts.MeasureArea, true
	case iocontracts.AnswerLength:
		return iocontracts.MeasureLength, true
	case iocontracts.AnswerCount:
		if category == iocontracts.TargetFace {
			return iocontracts.MeasureEdgeCount, true
		}
		if category == iocontracts.TargetCadQuerySelectorResult {
			return iocontracts.MeasureSelectedCount, true
		}
		return iocontracts.MeasureFaceCount, true
	case iocontracts.AnswerPosition:
		return iocontracts.MeasureCentroid, true
	case iocontracts.AnswerExtent:
		return iocontracts.MeasureBoundingBox, true
	case iocontracts.AnswerMaterialChange:
		return iocontracts.MeasureVolumeChange, true
	case iocontracts.AnswerTopologyChange:
		return iocontracts.MeasureTopologyChange, true
	default:
		return "", false
	}
}

// measurementAnswerText is the canonical same_answer text of one measurement
// reading. Points, bounding boxes, and topology deltas are compared by their
// canonical text, so two candidates share an answer exactly when 03b's
// same_answer does.
func measurementAnswerText(graph *censusGraph, entity uuid.UUID, measurementKind iocontracts.MeasurementType) (string, bool) {
	row, ok := graph.measurement(entity, measurementKind)
	if !ok {
		return "", false
	}
	switch {
	case row.scalar != nil:
		return canonicalAnswerText(*row.scalar), true
	case row.integer != nil:
		return strconv.FormatInt(*row.integer, 10), true
	case row.point != nil:
		return canonicalPointText(*row.point), true
	case row.boundingBox != nil:
		return canonicalBoxText(*row.boundingBox), true
	case row.topologyDelta != nil:
		delta := row.topologyDelta
		return fmt.Sprintf("%d|%d|%d", delta.FaceDelta, delta.EdgeDelta, delta.VertexDelta), true
	default:
		return "", false
	}
}

func canonicalPointText(point iocontracts.Point3D) string {
	return canonicalAnswerText(point.X) + "|" + canonicalAnswerText(point.Y) + "|" + canonicalAnswerText(point.Z)
}

func canonicalBoxText(box iocontracts.BoundingBox) string {
	return canonicalPointText(box.Min) + "|" + canonicalPointText(box.Max)
}

// deriveCensus summarizes what one graph can support. It is the 03a copy of the
// program capability census derivation in program-capability-census.md; 03b
// reads the persisted entry when its graph hash matches.
func deriveCensus(graph *censusGraph) (iocontracts.ProgramCapabilityCensus, error) {
	census := iocontracts.ProgramCapabilityCensus{
		TargetCategories:          []iocontracts.TargetCategory{},
		ClueConstructors:          []iocontracts.ClueConstructor{},
		ClueReductionForms:        map[iocontracts.ClueType][]iocontracts.ClueReductionForm{},
		Measurements:              map[string][]string{},
		AnswerMeanings:            []iocontracts.AnswerMeaning{},
		MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{},
		EntityCounts:              map[iocontracts.TargetCategory]int{},
	}
	meanings := map[iocontracts.AnswerMeaning]struct{}{}
	for _, category := range p0TargetCategories {
		members := graph.candidates(category)
		if len(members) == 0 {
			continue
		}
		census.TargetCategories = append(census.TargetCategories, category)
		census.EntityCounts[category] = len(members)
		for _, meaning := range answerMeaningsForCategory(category) {
			bound, ok, err := stepBoundFor(graph, category, meaning, members)
			if err != nil {
				return iocontracts.ProgramCapabilityCensus{}, fmt.Errorf("program %s: %w", graph.programSHA256, err)
			}
			if !ok {
				continue
			}
			meanings[meaning] = struct{}{}
			census.MaxTaskReasoningStepCount = append(census.MaxTaskReasoningStepCount, bound)
		}
		census.Measurements[string(category)] = presentMeasurements(graph, category, members)
	}
	census.AnswerMeanings = sortedAnswerMeanings(meanings)
	census.ClueConstructors = clueConstructors(graph, p0TargetCategories)
	census.ClueReductionForms[iocontracts.ClueProperty] = nil
	census.ClueReductionForms[iocontracts.ClueRelation] = []iocontracts.ClueReductionForm{
		iocontracts.ReductionFiltered, iocontracts.ReductionSelectedInEarlierClue, iocontracts.ReductionNamedReferenceSet,
	}
	census.ClueReductionForms[iocontracts.ClueComparison] = []iocontracts.ClueReductionForm{
		iocontracts.ReductionFiltered, iocontracts.ReductionNamedReferenceSet,
	}
	census.ClueReductionForms[iocontracts.ClueProvenance] = nil
	census.ClueReductionForms[iocontracts.ClueAggregation] = nil
	for _, member := range graph.candidates(iocontracts.TargetSolidState) {
		if graph.hasRelation(member, iocontracts.RelHasPointProbe) {
			census.StatesWithPointProbe++
		}
	}
	return census, nil
}

// stepBoundFor decides whether one answer meaning is supported on one category
// and how long a chain the graph can carry. Identity uses the candidate count,
// membership needs a surviving point probe, and a value answer uses the number
// of distinct answers under same_answer. Each necessary clue can carry one
// inline reference condition, so a chain of k clues supports at most 2k clue
// steps. All cap at the release maximum.
func stepBoundFor(graph *censusGraph, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, members []uuid.UUID) (iocontracts.TaskStepBound, bool, error) {
	bound := iocontracts.TaskStepBound{TargetCategory: category, AnswerMeaning: meaning}
	namedSetAllowanceFor := func(clues int) int {
		if !namedSetTargetCategory(category) {
			return 0
		}
		return namedSetStepAllowance(clues)
	}
	switch meaning {
	case iocontracts.AnswerIdentity:
		if len(members) < choiceMinimum {
			return bound, false, nil
		}
		// The answer step is the choice itself, so an identity cell with n
		// candidates carries at most n-1 clues, each with at most one reference
		// condition (task-structure.md 2.2 and 2.5).
		bound.MaxSteps = capSteps(2*(len(members)-1) + namedSetAllowanceFor(len(members)-1))
		return bound, true, nil
	case iocontracts.AnswerMembership:
		if !graph.hasPointProbe(category, members) {
			return bound, false, nil
		}
		bound.MaxSteps = 1
		return bound, true, nil
	case iocontracts.AnswerRank:
		// Every candidate that carries the ordering measurement has its own
		// 1-based position, so a ranked set of n supports n-1 clues.
		measurement := rankMeasurementFor(category)
		if measurement == "" {
			return bound, false, nil
		}
		measured := 0
		for _, member := range members {
			if _, ok := graph.resolvedValue(member, measurement); ok {
				measured++
			}
		}
		if measured < 2 {
			return bound, false, nil
		}
		bound.MaxSteps = capSteps(2*(measured-1) + 1)
		return bound, true, nil
	case iocontracts.AnswerAngle, iocontracts.AnswerDistance:
		// A face–axis angle and a pair distance both have at most one distinct
		// answer per target face, so the candidate count is the upper bound on
		// necessary clues. The constructor's own projection decides the actual
		// support; this only admits the pair cell to the plan.
		if category != iocontracts.TargetFace || len(members) < 2 {
			return bound, false, nil
		}
		bound.MaxSteps = capSteps(2*(len(members)-1) + 1)
		return bound, true, nil
	}
	if category == iocontracts.TargetFeature {
		distinct := map[string]struct{}{}
		for _, member := range members {
			value, ok := graph.featureRegionVolume(member)
			if !ok {
				return bound, false, nil
			}
			distinct[canonicalAnswerText(value)] = struct{}{}
		}
		if len(distinct) < 2 {
			return bound, false, nil
		}
		bound.MaxSteps = capSteps(2*(len(distinct)-1) + 1)
		return bound, true, nil
	}
	measurementKind, ok := meaningMeasurement(category, meaning)
	if !ok {
		return bound, false, nil
	}
	distinct := map[string]struct{}{}
	for _, member := range members {
		text, ok := measurementAnswerText(graph, member, measurementKind)
		if !ok {
			return bound, false, nil
		}
		distinct[text] = struct{}{}
	}
	// m distinct answers support m-1 clues, each with at most one reference
	// condition, plus the answer step.
	bound.MaxSteps = capSteps(2*(len(distinct)-1) + 1 + namedSetAllowanceFor(len(distinct)-1))
	return bound, true, nil
}

// namedSetStepAllowance is the extra steps named reference sets add over the
// one inline reference the base bound assumes. The constructor declares at most
// maxNamedSetReaders sets and constructs one reader per set, so at most that
// many clues read a set; each read contributes the set's declaration and two
// set clues, two steps more than the inline reference it replaces.
func namedSetStepAllowance(clues int) int {
	readers := maxNamedSetReaders
	if clues < readers {
		readers = clues
	}
	if readers < 0 {
		return 0
	}
	return readers * namedSetStepsPerReader
}

const (
	maxNamedSetReaders     = 2
	namedSetStepsPerReader = 2
)

// namedSetTargetCategory reports whether a target category can read a named
// reference set in the implemented P1 vocabulary.
func namedSetTargetCategory(category iocontracts.TargetCategory) bool {
	switch category {
	case iocontracts.TargetFace, iocontracts.TargetEdge, iocontracts.TargetVertex:
		return true
	default:
		return false
	}
}

// capSteps keeps a census bound positive. The plan max, not the census,
// decides which step counts are attempted.
func capSteps(steps int) int {
	if steps < 1 {
		return 1
	}
	return steps
}

func (g *censusGraph) hasPointProbe(category iocontracts.TargetCategory, members []uuid.UUID) bool {
	if category != iocontracts.TargetSolidState {
		return false
	}
	for _, member := range members {
		if g.hasRelation(member, iocontracts.RelHasPointProbe) {
			return true
		}
	}
	return false
}

func presentMeasurements(graph *censusGraph, category iocontracts.TargetCategory, members []uuid.UUID) []string {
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

func clueConstructors(graph *censusGraph, categories []iocontracts.TargetCategory) []iocontracts.ClueConstructor {
	constructors := make([]iocontracts.ClueConstructor, 0, 16)
	seen := map[string]struct{}{}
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
		constructor := iocontracts.ClueConstructor{ClueType: iocontracts.ClueRelation, RelationType: &relationType}
		if _, ok := seen[constructorKey(constructor)]; ok {
			continue
		}
		seen[constructorKey(constructor)] = struct{}{}
		constructors = append(constructors, constructor)
	}
	for _, category := range categories {
		for _, name := range acceptedMeasurementNames(category) {
			if !measurementPresent(graph, category, name) {
				continue
			}
			measurement := name
			constructor := iocontracts.ClueConstructor{ClueType: iocontracts.ClueProperty, Measurement: &measurement}
			if _, ok := seen[constructorKey(constructor)]; ok {
				continue
			}
			seen[constructorKey(constructor)] = struct{}{}
			constructors = append(constructors, constructor)
		}
	}
	if graph.hasFaceTargets() {
		constructors = append(constructors, iocontracts.ClueConstructor{ClueType: iocontracts.ClueComparison})
	}
	if graph.hasProvenanceTargets() {
		constructors = append(constructors, iocontracts.ClueConstructor{ClueType: iocontracts.ClueProvenance})
	}
	if graph.hasAggregationTargets(categories) {
		constructors = append(constructors, iocontracts.ClueConstructor{ClueType: iocontracts.ClueAggregation})
	}
	return constructors
}

// hasAggregationTargets reports whether one category carries a per-entity
// scalar with at least two distinct readings, so an extreme or rank exists.
func (g *censusGraph) hasAggregationTargets(categories []iocontracts.TargetCategory) bool {
	for _, category := range categories {
		for _, measurement := range aggregationMeasurementsFor(category) {
			values := map[float64]struct{}{}
			for _, member := range g.candidates(category) {
				if value, ok := g.resolvedValue(member, measurement); ok {
					values[value] = struct{}{}
				}
			}
			if len(values) >= 2 {
				return true
			}
		}
	}
	return false
}

// aggregationMeasurementsFor is the per-entity scalar set an extreme or rank may
// order.
func aggregationMeasurementsFor(category iocontracts.TargetCategory) []string {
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

// hasFaceTargets reports whether the graph holds a face that can carry a
// direction or measured-angle fact.
func (g *censusGraph) hasFaceTargets() bool {
	return len(g.candidates(iocontracts.TargetFace)) > 0
}

// hasProvenanceTargets reports whether any entity names a creating operation.
// The shard projection keeps the operation id but not the operation
// attributes; a provenance fact also needs the operation node, which `03b`
// checks when it builds the fact.
func (g *censusGraph) hasProvenanceTargets() bool {
	return g.hasOperation
}

func constructorKey(constructor iocontracts.ClueConstructor) string {
	relation := ""
	if constructor.RelationType != nil {
		relation = *constructor.RelationType
	}
	measurement := ""
	if constructor.Measurement != nil {
		measurement = *constructor.Measurement
	}
	return string(constructor.ClueType) + "|" + relation + "|" + measurement
}

func measurementPresent(graph *censusGraph, category iocontracts.TargetCategory, name string) bool {
	members := graph.candidates(category)
	if len(members) == 0 {
		return false
	}
	for _, member := range members {
		if _, ok := graph.measuredValue(member, name); !ok {
			return false
		}
	}
	return true
}

func sortedAnswerMeanings(values map[iocontracts.AnswerMeaning]struct{}) []iocontracts.AnswerMeaning {
	meanings := make([]iocontracts.AnswerMeaning, 0, len(values))
	for meaning := range values {
		meanings = append(meanings, meaning)
	}
	sort.Slice(meanings, func(left, right int) bool { return meanings[left] < meanings[right] })
	return meanings
}

// acceptedMeasurementNames are the measurement readings a property clue may
// name for a target category, from the closed task-clue measurement list in
// task-structure.md. The order is the canonical fact order.
func acceptedMeasurementNames(category iocontracts.TargetCategory) []string {
	switch category {
	case iocontracts.TargetFace:
		return []string{measurementArea, measurementCentroidX, measurementCentroidY, measurementCentroidZ, measurementEdgeCount, measurementVertexCount}
	case iocontracts.TargetEdge:
		return []string{measurementLength, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetVertex:
		return []string{measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetRegion:
		return []string{measurementVolume, measurementArea, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetCadQueryProfile:
		return []string{measurementArea}
	case iocontracts.TargetSolidState:
		return []string{measurementVolume, measurementFaceCount, measurementEdgeCount, measurementVertexCount, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	default:
		return nil
	}
}

// canonicalAnswerText formats a measurement value at the default precision as
// plain decimal text with no exponent (DS-REQ-14). It matches `03b`'s answer
// text, so the census counts the answers the release will write.
func canonicalAnswerText(value float64) string {
	return shared.CanonicalDecimalText(value, answerSignificantFigures)
}

// Task-clue measurement names. They are the task-level reading, not the graph
// column name.
const (
	measurementArea        = "area"
	measurementLength      = "length"
	measurementVolume      = "volume"
	measurementFaceCount   = "face_count"
	measurementEdgeCount   = "edge_count"
	measurementVertexCount = "vertex_count"
	measurementCentroidX   = "centroid_x"
	measurementCentroidY   = "centroid_y"
	measurementCentroidZ   = "centroid_z"
)

// answerSignificantFigures is the default numeric-answer precision
// (DS-REQ-14).
const answerSignificantFigures = 4

// relationTypes are the named relations the P0-W4a relation fact may use. A
// relation is listed only when prompts.yaml has a phrase for it and the fact
// reads in a direction that phrase supports.
var relationTypes = []iocontracts.RelationType{
	iocontracts.RelHasEdge,
	iocontracts.RelAdjacentTo,
	iocontracts.RelSelectedBy,
}
