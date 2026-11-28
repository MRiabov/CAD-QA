package allocate_task_quotas

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// censusGraph is the loaded and indexed form of one program's CAD graph. 03a
// reads the graph once per program pass and derives the program capability
// census from these indexes (program-capability-census.md).
type censusGraph struct {
	programID     string
	programSHA256 string
	identity      string
	nodes         map[uuid.UUID]iocontracts.CADGraphEntity
	byEntityType  map[iocontracts.CADGraphEntityType][]uuid.UUID
	finalState    iocontracts.CADGraphEntity
	relations     map[relationKey]struct{}
	measurements  map[measurementKey]iocontracts.GraphMeasurement
}

type relationKey struct {
	entity   uuid.UUID
	relation iocontracts.RelationType
}

type measurementKey struct {
	subject         uuid.UUID
	measurementKind iocontracts.MeasurementType
}

// loadCensusGraph reads one program's graph tables and indexes the entities,
// relations, and measurements the census derivation reads.
func loadCensusGraph(program ProgramGraph) (*censusGraph, error) {
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(program.GraphDirectory, "nodes.parquet"))
	if err != nil {
		return nil, fmt.Errorf("program %s: read graph nodes: %w", program.ProgramSHA256, err)
	}
	relations, err := shared.ReadParquetIfExists[iocontracts.GraphRelation](filepath.Join(program.GraphDirectory, "relations.parquet"))
	if err != nil {
		return nil, fmt.Errorf("program %s: read graph relations: %w", program.ProgramSHA256, err)
	}
	measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(program.GraphDirectory, "measurements.parquet"))
	if err != nil {
		return nil, fmt.Errorf("program %s: read graph measurements: %w", program.ProgramSHA256, err)
	}
	graph := &censusGraph{
		programID:     program.ProgramID,
		programSHA256: program.ProgramSHA256,
		nodes:         map[uuid.UUID]iocontracts.CADGraphEntity{},
		byEntityType:  map[iocontracts.CADGraphEntityType][]uuid.UUID{},
		relations:     map[relationKey]struct{}{},
		measurements:  map[measurementKey]iocontracts.GraphMeasurement{},
	}
	for _, entity := range nodes {
		if entity.ProgramID != program.ProgramID {
			continue
		}
		graph.nodes[entity.EntityKey] = entity
		graph.byEntityType[entity.EntityType] = append(graph.byEntityType[entity.EntityType], entity.EntityKey)
		switch {
		case entity.EntityType == iocontracts.CADGraphEntityCadQueryScript && entity.Attributes.CadQueryScript != nil:
			graph.identity = entity.Attributes.CadQueryScript.GraphIdentitySHA256
			if graph.programSHA256 == "" {
				graph.programSHA256 = entity.Attributes.CadQueryScript.ProgramSHA256
			}
		case entity.EntityType == iocontracts.CADGraphEntitySolidState &&
			entity.Attributes.SolidState != nil && entity.Attributes.SolidState.IsFinal:
			graph.finalState = entity
		}
	}
	if graph.identity == "" {
		return nil, fmt.Errorf("program %s graph has no identity", program.ProgramSHA256)
	}
	if graph.finalState.EntityKey == uuid.Nil {
		return nil, fmt.Errorf("program %s graph has no final solid state", program.ProgramSHA256)
	}
	for _, relation := range relations {
		if relation.ProgramID != program.ProgramID {
			continue
		}
		graph.relations[relationKey{entity: relation.FromEntityKey, relation: relation.RelationType}] = struct{}{}
		graph.relations[relationKey{entity: relation.ToEntityKey, relation: relation.RelationType}] = struct{}{}
	}
	for _, measurement := range measurements {
		if measurement.ProgramID != program.ProgramID {
			continue
		}
		key := measurementKey{subject: measurement.SubjectEntityKey, measurementKind: measurement.MeasurementType}
		if _, ok := graph.measurements[key]; !ok {
			graph.measurements[key] = measurement
		}
	}
	for entityType := range graph.byEntityType {
		sort.Slice(graph.byEntityType[entityType], func(left, right int) bool {
			return graph.byEntityType[entityType][left].String() < graph.byEntityType[entityType][right].String()
		})
	}
	return graph, nil
}

// finalStateID is the state id every candidate belongs to.
func (g *censusGraph) finalStateID() string {
	if g.finalState.StateID != nil {
		return *g.finalState.StateID
	}
	return g.finalState.LocalID
}

// candidates returns the entities of one target category in the final state
// scope. The solid state category binds the single final state.
func (g *censusGraph) candidates(category iocontracts.TargetCategory) []uuid.UUID {
	if category == iocontracts.TargetSolidState {
		return []uuid.UUID{g.finalState.EntityKey}
	}
	entityType := iocontracts.CADGraphEntityType(category)
	result := make([]uuid.UUID, 0, len(g.byEntityType[entityType]))
	state := g.finalStateID()
	for _, key := range g.byEntityType[entityType] {
		entity := g.nodes[key]
		if entity.StateID != nil && *entity.StateID != state {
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
		if !ok || row.Value.Point == nil {
			return 0, false
		}
		switch name {
		case measurementCentroidX:
			return row.Value.Point.X, true
		case measurementCentroidY:
			return row.Value.Point.Y, true
		default:
			return row.Value.Point.Z, true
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

func (g *censusGraph) measurement(subject uuid.UUID, measurementKind iocontracts.MeasurementType) (iocontracts.GraphMeasurement, bool) {
	row, ok := g.measurements[measurementKey{subject: subject, measurementKind: measurementKind}]
	return row, ok
}

func (g *censusGraph) scalarMeasurement(entity uuid.UUID, measurementKind iocontracts.MeasurementType) (float64, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.Value.Scalar == nil {
		return 0, false
	}
	return *row.Value.Scalar, true
}

func (g *censusGraph) integerMeasurement(entity uuid.UUID, measurementKind iocontracts.MeasurementType) (float64, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.Value.Integer == nil {
		return 0, false
	}
	return float64(*row.Value.Integer), true
}

// m2AnswerMeanings is the answer meaning the P0-W4a constructor resolves for
// each M2 target category (03b b-answer-semantics). The 03a M2 revision plans
// only these cells.
func m2AnswerMeanings(category iocontracts.TargetCategory) []iocontracts.AnswerMeaning {
	switch category {
	case iocontracts.TargetSolidState:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerVolume}
	case iocontracts.TargetFace:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerArea}
	case iocontracts.TargetEdge:
		return []iocontracts.AnswerMeaning{iocontracts.AnswerLength}
	default:
		return nil
	}
}

// answerMeasurement maps an answer meaning and target category to the graph
// measurement that supplies it.
func answerMeasurement(category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) (iocontracts.MeasurementType, bool) {
	switch {
	case category == iocontracts.TargetSolidState && meaning == iocontracts.AnswerVolume:
		return iocontracts.MeasureVolume, true
	case category == iocontracts.TargetFace && meaning == iocontracts.AnswerArea:
		return iocontracts.MeasureArea, true
	case category == iocontracts.TargetEdge && meaning == iocontracts.AnswerLength:
		return iocontracts.MeasureLength, true
	default:
		return "", false
	}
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
	categories := []iocontracts.TargetCategory{
		iocontracts.TargetSolidState,
		iocontracts.TargetFace,
		iocontracts.TargetEdge,
	}
	meanings := map[iocontracts.AnswerMeaning]struct{}{}
	for _, category := range categories {
		members := graph.candidates(category)
		if len(members) == 0 {
			continue
		}
		census.TargetCategories = append(census.TargetCategories, category)
		census.EntityCounts[category] = len(members)
		for _, meaning := range m2AnswerMeanings(category) {
			measurement, ok := answerMeasurement(category, meaning)
			if !ok {
				continue
			}
			distinct, err := distinctAnswers(graph, members, string(measurement))
			if err != nil {
				return iocontracts.ProgramCapabilityCensus{}, fmt.Errorf("program %s: %w", graph.programSHA256, err)
			}
			meanings[meaning] = struct{}{}
			census.MaxTaskReasoningStepCount = append(census.MaxTaskReasoningStepCount, iocontracts.TaskStepBound{
				TargetCategory: category,
				AnswerMeaning:  meaning,
				MaxSteps:       maxStepsFor(distinct),
			})
		}
		census.Measurements[string(category)] = presentMeasurements(graph, category, members)
	}
	census.AnswerMeanings = sortedAnswerMeanings(meanings)
	census.ClueConstructors = clueConstructors(graph, categories)
	census.ClueReductionForms[iocontracts.ClueProperty] = nil
	census.ClueReductionForms[iocontracts.ClueRelation] = []iocontracts.ClueReductionForm{iocontracts.ReductionFiltered}
	for _, member := range graph.candidates(iocontracts.TargetSolidState) {
		if graph.hasRelation(member, iocontracts.RelHasPointProbe) {
			census.StatesWithPointProbe++
		}
	}
	return census, nil
}

// distinctAnswers counts the same_answer groups over the candidates' measured
// values. The canonical answer text is the `same_answer` key (DS-REQ-15).
func distinctAnswers(graph *censusGraph, members []uuid.UUID, measurement string) (int, error) {
	seen := map[string]struct{}{}
	for _, member := range members {
		value, present := graph.measuredValue(member, measurement)
		if !present {
			return 0, fmt.Errorf("entity %s has no %s measurement", member, measurement)
		}
		seen[canonicalAnswerText(value)] = struct{}{}
	}
	return len(seen), nil
}

// maxStepsFor is the necessary-clue bound: a value answer with m distinct
// answers supports at most m task reasoning steps, capped at the release
// maximum of 10.
func maxStepsFor(distinct int) int {
	if distinct > maxCensusSteps {
		return maxCensusSteps
	}
	if distinct < 1 {
		return 1
	}
	return distinct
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
	return constructors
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
	for _, member := range graph.candidates(category) {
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
	case iocontracts.TargetSolidState:
		return []string{measurementVolume, measurementFaceCount, measurementEdgeCount, measurementVertexCount, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	default:
		return nil
	}
}

// canonicalAnswerText formats a measurement value at the default precision.
func canonicalAnswerText(value float64) string {
	if value == 0 {
		return "0"
	}
	return strings.TrimSpace(strconv.FormatFloat(value, 'g', answerSignificantFigures, 64))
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

// maxCensusSteps is the release maximum task reasoning step count
// (a-construction.md).
const maxCensusSteps = 10

// answerSignificantFigures is the default numeric-answer precision
// (DS-REQ-14).
const answerSignificantFigures = 4

// relationTypes are the named relations the P0-W4a relation fact may use. A
// relation is listed only when prompts.yaml has a phrase for it and the fact
// reads in a direction that phrase supports.
var relationTypes = []iocontracts.RelationType{
	iocontracts.RelHasEdge,
	iocontracts.RelAdjacentTo,
}
