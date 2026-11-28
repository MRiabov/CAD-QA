package construct_task_definitions

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// graphView is the loaded and indexed form of one program's CAD graph. 03b
// reads the graph once per program pass (TG-10) and every candidate projection,
// fact, and clue evaluation reads these indexes instead of re-reading Parquet.
type graphView struct {
	programID     string
	programSHA256 string
	identity      string
	runtimeHash   string
	schemaVersion string
	finalState    iocontracts.CADGraphEntity
	nodes         map[uuid.UUID]iocontracts.CADGraphEntity
	byEntityType  map[iocontracts.CADGraphEntityType][]uuid.UUID
	// forward and reverse relation indexes, keyed by CAD graph relation type.
	forward map[relationKey][]uuid.UUID
	reverse map[relationKey][]uuid.UUID
	// measurements holds the first row per (subject, object, measurement kind); a missing
	// key is a missing graph element, never a zero value.
	measurements map[measurementKey]iocontracts.GraphMeasurement
	// series caches the canonical value of a measurement per entity.
	series map[seriesKey]*float64
	// reads counts the underlying measurement reads that missed the series
	// cache, per entity and measurement name. A pass projects each candidate's
	// answer once, so the count is at most one per candidate and answer meaning
	// (TG-11); the test reads it to prove the projection is not recomputed per
	// witness.
	reads map[seriesKey]int
}

type relationKey struct {
	entity   uuid.UUID
	relation iocontracts.RelationType
}

type measurementKey struct {
	subject         uuid.UUID
	object          string
	measurementKind iocontracts.MeasurementType
}

type seriesKey struct {
	entity uuid.UUID
	name   string
}

// loadGraph reads the three graph tables and indexes the trees 03b reads.
func loadGraph(directory, programID, programSHA256 string) (*graphView, error) {
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(directory, "nodes.parquet"))
	if err != nil {
		return nil, fmt.Errorf("read graph nodes: %w", err)
	}
	relations, err := shared.ReadParquetIfExists[iocontracts.GraphRelation](filepath.Join(directory, "relations.parquet"))
	if err != nil {
		return nil, fmt.Errorf("read graph relations: %w", err)
	}
	measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(directory, "measurements.parquet"))
	if err != nil {
		return nil, fmt.Errorf("read graph measurements: %w", err)
	}
	view := &graphView{
		programID:     programID,
		programSHA256: programSHA256,
		nodes:         map[uuid.UUID]iocontracts.CADGraphEntity{},
		byEntityType:  map[iocontracts.CADGraphEntityType][]uuid.UUID{},
		forward:       map[relationKey][]uuid.UUID{},
		reverse:       map[relationKey][]uuid.UUID{},
		measurements:  map[measurementKey]iocontracts.GraphMeasurement{},
		series:        map[seriesKey]*float64{},
		reads:         map[seriesKey]int{},
	}
	for _, entity := range nodes {
		if entity.ProgramID != programID {
			continue
		}
		view.nodes[entity.EntityKey] = entity
		view.byEntityType[entity.EntityType] = append(view.byEntityType[entity.EntityType], entity.EntityKey)
		if entity.GraphSchemaVersion != "" {
			view.schemaVersion = entity.GraphSchemaVersion
		}
		switch {
		case entity.EntityType == iocontracts.CADGraphEntityCadQueryScript && entity.Attributes.CadQueryScript != nil:
			view.identity = entity.Attributes.CadQueryScript.GraphIdentitySHA256
			view.runtimeHash = entity.Attributes.CadQueryScript.RuntimeExtractionResultSHA256
			if view.programSHA256 == "" {
				view.programSHA256 = entity.Attributes.CadQueryScript.ProgramSHA256
			}
		case entity.EntityType == iocontracts.CADGraphEntitySolidState && entity.Attributes.SolidState != nil && entity.Attributes.SolidState.IsFinal:
			view.finalState = entity
		}
	}
	if view.identity == "" {
		return nil, fmt.Errorf("program %s graph has no identity", programSHA256)
	}
	if view.finalState.EntityKey == uuid.Nil {
		return nil, fmt.Errorf("program %s graph has no final solid state", programSHA256)
	}
	for _, relation := range relations {
		if relation.ProgramID != programID {
			continue
		}
		view.forward[relationKey{entity: relation.FromEntityKey, relation: relation.RelationType}] =
			append(view.forward[relationKey{entity: relation.FromEntityKey, relation: relation.RelationType}], relation.ToEntityKey)
		view.reverse[relationKey{entity: relation.ToEntityKey, relation: relation.RelationType}] =
			append(view.reverse[relationKey{entity: relation.ToEntityKey, relation: relation.RelationType}], relation.FromEntityKey)
	}
	for _, measurement := range measurements {
		if measurement.ProgramID != programID {
			continue
		}
		key := measurementKey{subject: measurement.SubjectEntityKey, object: "", measurementKind: measurement.MeasurementType}
		if measurement.ObjectEntityKey != nil {
			key.object = measurement.ObjectEntityKey.String()
		}
		if _, ok := view.measurements[key]; !ok {
			view.measurements[key] = measurement
		}
	}
	for entityType := range view.byEntityType {
		sort.Slice(view.byEntityType[entityType], func(left, right int) bool {
			return view.byEntityType[entityType][left].String() < view.byEntityType[entityType][right].String()
		})
	}
	return view, nil
}

// finalStateID is the state id every candidate belongs to.
func (g *graphView) finalStateID() string {
	if g.finalState.StateID != nil {
		return *g.finalState.StateID
	}
	return g.finalState.LocalID
}

// candidates returns the entities of a target category in the final state
// scope. The order is ascending entity key; the pass reorders by stable hash.
func (g *graphView) candidates(category iocontracts.TargetCategory) []uuid.UUID {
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

// entity returns one CAD graph entity.
func (g *graphView) entity(key uuid.UUID) (iocontracts.CADGraphEntity, bool) {
	entity, ok := g.nodes[key]
	return entity, ok
}

// measurement returns the first row for a subject and measurement kind.
func (g *graphView) measurement(subject uuid.UUID, measurementKind iocontracts.MeasurementType) (iocontracts.GraphMeasurement, bool) {
	row, ok := g.measurements[measurementKey{subject: subject, measurementKind: measurementKind}]
	return row, ok
}

// targets returns the entities the relation points at.
func (g *graphView) targets(entity uuid.UUID, relation iocontracts.RelationType) []uuid.UUID {
	return g.forward[relationKey{entity: entity, relation: relation}]
}

// sources returns the entities whose relation points at the entity.
func (g *graphView) sources(entity uuid.UUID, relation iocontracts.RelationType) []uuid.UUID {
	return g.reverse[relationKey{entity: entity, relation: relation}]
}

// hasRelation reports whether the relation row exists in either index.
func (g *graphView) hasRelation(entity uuid.UUID, relation iocontracts.RelationType) bool {
	return len(g.forward[relationKey{entity: entity, relation: relation}]) > 0 ||
		len(g.reverse[relationKey{entity: entity, relation: relation}]) > 0
}

// hasPointProbe reports whether the final state carries a surviving point
// probe, so a membership answer can bind it (census, `states_with_point_probe`).
func (g *graphView) hasPointProbe() bool {
	return g.hasRelation(g.finalState.EntityKey, iocontracts.RelHasPointProbe)
}

// measureReadCount is the number of underlying graph reads of one measurement
// name on one entity. A cached read does not count, so a pass's answer
// projection is one read per candidate and answer meaning.
func (g *graphView) measureReadCount(entity uuid.UUID, name string) int {
	return g.reads[seriesKey{entity: entity, name: name}]
}

// measuredValue returns the canonical float of one measurement name on one
// entity, or false when the graph does not measure it. A measurement name is a
// task-level reading of a graph row: `centroid_x` reads the x component of the
// `centroid` measurement.
func (g *graphView) measuredValue(entity uuid.UUID, name string) (float64, bool) {
	key := seriesKey{entity: entity, name: name}
	if value, ok := g.series[key]; ok {
		if value == nil {
			return 0, false
		}
		return *value, true
	}
	value, ok := g.readMeasurementName(entity, name)
	if !ok {
		g.series[key] = nil
		return 0, false
	}
	stored := value
	g.series[key] = &stored
	return stored, true
}

func (g *graphView) readMeasurementName(entity uuid.UUID, name string) (float64, bool) {
	if g.reads == nil {
		g.reads = map[seriesKey]int{}
	}
	g.reads[seriesKey{entity: entity, name: name}]++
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
		return scalarMeasurement(g, entity, iocontracts.MeasureArea)
	case measurementLength:
		return scalarMeasurement(g, entity, iocontracts.MeasureLength)
	case measurementVolume:
		return scalarMeasurement(g, entity, iocontracts.MeasureVolume)
	case measurementFaceCount:
		return integerMeasurement(g, entity, iocontracts.MeasureFaceCount)
	case measurementEdgeCount:
		return integerMeasurement(g, entity, iocontracts.MeasureEdgeCount)
	case measurementVertexCount:
		return integerMeasurement(g, entity, iocontracts.MeasureVertexCount)
	default:
		return 0, false
	}
}

func scalarMeasurement(g *graphView, entity uuid.UUID, measurementKind iocontracts.MeasurementType) (float64, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.Value.Scalar == nil {
		return 0, false
	}
	return *row.Value.Scalar, true
}

func integerMeasurement(g *graphView, entity uuid.UUID, measurementKind iocontracts.MeasurementType) (float64, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.Value.Integer == nil {
		return 0, false
	}
	return float64(*row.Value.Integer), true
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

// referenceSet resolves a filtered reference binding to the graph entities it
// names. A reference is one category plus at most one condition (DS-REQ-31).
func (g *graphView) referenceSet(reference iocontracts.BindingRef) ([]uuid.UUID, error) {
	if reference.Category == nil {
		return nil, fmt.Errorf("reference binding has no category")
	}
	if reference.MeasurementName != nil || reference.Predicate != nil || reference.Literal != nil ||
		reference.Provenance != nil || reference.Axis != nil || reference.Aggregation != nil ||
		reference.StateScope != nil || reference.ClueID != nil {
		return nil, fmt.Errorf("reference binding %q carries an unsupported condition", *reference.Category)
	}
	conditions := 0
	if reference.FaceSurfaceKind != nil {
		conditions++
	}
	if reference.Position != nil {
		conditions++
	}
	if conditions > 1 {
		return nil, fmt.Errorf("reference binding states %d conditions, want at most one", conditions)
	}
	category := iocontracts.TargetCategory(*reference.Category)
	members := g.candidates(category)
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
		}
		result = append(result, member)
	}
	return result, nil
}

// objectSets enumerates the filtered reference sets the fact vocabulary may
// name: the category alone plus one condition value the graph actually holds.
func (g *graphView) objectSets() []objectSet {
	sets := make([]objectSet, 0, 32)
	categories := []iocontracts.TargetCategory{
		iocontracts.TargetSolidState,
		iocontracts.TargetFace,
		iocontracts.TargetEdge,
		iocontracts.TargetVertex,
	}
	for _, category := range categories {
		members := g.candidates(category)
		if len(members) == 0 {
			continue
		}
		sets = append(sets, objectSet{category: category, members: members})
		if category != iocontracts.TargetFace {
			continue
		}
		faceSurfaceKinds := map[iocontracts.FaceSurfaceKind]struct{}{}
		positions := map[iocontracts.FramePosition]struct{}{}
		for _, member := range members {
			face := g.nodes[member].Attributes.Face
			if face == nil {
				continue
			}
			faceSurfaceKinds[face.FaceSurfaceKind] = struct{}{}
			for _, position := range face.Position {
				positions[position] = struct{}{}
			}
		}
		for _, faceSurfaceKind := range sortedKeys(faceSurfaceKinds) {
			sets = append(sets, objectSet{category: category, faceSurfaceKind: string(faceSurfaceKind), members: g.filterFaces(func(face *iocontracts.FaceAttributes) bool {
				return face.FaceSurfaceKind == faceSurfaceKind
			})})
		}
		for _, position := range sortedKeys(positions) {
			sets = append(sets, objectSet{category: category, position: string(position), members: g.filterFaces(func(face *iocontracts.FaceAttributes) bool {
				return slices.Contains(face.Position, position)
			})})
		}
	}
	return sets
}

func (g *graphView) filterFaces(keep func(face *iocontracts.FaceAttributes) bool) []uuid.UUID {
	result := make([]uuid.UUID, 0, 8)
	for _, member := range g.candidates(iocontracts.TargetFace) {
		face := g.nodes[member].Attributes.Face
		if face != nil && keep(face) {
			result = append(result, member)
		}
	}
	return result
}

// objectSet is one filtered reference set and the single condition it states.
type objectSet struct {
	category        iocontracts.TargetCategory
	faceSurfaceKind string
	position        string
	members         []uuid.UUID
}

func (s objectSet) binding() iocontracts.BindingRef {
	category := string(s.category)
	reference := iocontracts.BindingRef{ValueKind: "filtered", Category: &category}
	reduction := string(iocontracts.ReductionFiltered)
	reference.ClueReductionForm = &reduction
	if s.faceSurfaceKind != "" {
		faceSurfaceKind := s.faceSurfaceKind
		reference.FaceSurfaceKind = &faceSurfaceKind
	}
	if s.position != "" {
		position := s.position
		reference.Position = &position
	}
	return reference
}

func (s objectSet) key() string {
	return string(s.category) + "|" + s.faceSurfaceKind + "|" + s.position
}

func sortedKeys[T ~string](values map[T]struct{}) []T {
	keys := make([]T, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool { return keys[left] < keys[right] })
	return keys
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

// relationTypes are the named relations a P0-W4a relation fact may use. A
// relation is listed only when prompts.yaml has a phrase for it and the fact
// reads in a direction that phrase supports.
var relationTypes = []iocontracts.RelationType{
	iocontracts.RelHasEdge,
	iocontracts.RelAdjacentTo,
}
