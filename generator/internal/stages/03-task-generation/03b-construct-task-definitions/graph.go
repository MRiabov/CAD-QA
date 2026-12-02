package construct_task_definitions

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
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
	// state is the solid state a task binds. It is the final state unless a
	// projection was built on one named intermediate state (DS-REQ-08).
	state        iocontracts.CADGraphEntity
	nodes        map[uuid.UUID]iocontracts.CADGraphEntity
	byEntityType map[iocontracts.CADGraphEntityType][]uuid.UUID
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

// loadGraph reads the three graph tables of one part and indexes the trees 03b
// reads. A pass reads the part once and builds every program's view from that
// decode (shard_graph.go); this entry point is for one-program callers.
func loadGraph(directory, programID, programSHA256 string) (*graphView, error) {
	tables, err := readGraphTables(directory)
	if err != nil {
		return nil, err
	}
	return buildGraphView(programID, programSHA256, tables.nodes, tables.relations, tables.measurements)
}

// buildGraphView indexes one program's rows into the trees 03b reads.
func buildGraphView(programID, programSHA256 string, nodes []iocontracts.CADGraphEntity, relations []iocontracts.GraphRelation, measurements []iocontracts.GraphMeasurement) (*graphView, error) {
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
	view.state = view.finalState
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

// withState returns a view bound to one solid state. The indexes are shared
// read-only; only the bound state changes, so a projection over an intermediate
// state costs no re-decode.
func (g *graphView) withState(state iocontracts.CADGraphEntity) *graphView {
	scoped := *g
	scoped.state = state
	return &scoped
}

// finalStateID is the state id the final state's candidates belong to.
func (g *graphView) finalStateID() string {
	return stateIDOf(g.finalState)
}

// boundState is the state a projection reads. A view built without the explicit
// bound state reads the final state.
func (g *graphView) boundState() iocontracts.CADGraphEntity {
	if g.state.EntityKey == uuid.Nil {
		return g.finalState
	}
	return g.state
}

// stateID is the state id the bound state's candidates belong to.
func (g *graphView) stateID() string {
	return stateIDOf(g.boundState())
}

func stateIDOf(state iocontracts.CADGraphEntity) string {
	if state.StateID != nil {
		return *state.StateID
	}
	return state.LocalID
}

// candidates returns the entities of a target category in the final state
// scope. The order is ascending entity key; the pass reorders by stable hash.
func (g *graphView) candidates(category iocontracts.TargetCategory) []uuid.UUID {
	if category == iocontracts.TargetSolidState {
		return []uuid.UUID{g.boundState().EntityKey}
	}
	entityType := iocontracts.CADGraphEntityType(category)
	result := make([]uuid.UUID, 0, len(g.byEntityType[entityType]))
	state := g.stateID()
	for _, key := range g.byEntityType[entityType] {
		entity := g.nodes[key]
		if entity.StateID != nil && *entity.StateID != state {
			continue
		}
		if category == iocontracts.TargetRegion {
			region := entity.Attributes.Region
			if region == nil || !region.InFinalChain {
				continue
			}
		}
		if category == iocontracts.TargetEdge && g.isSeamEdge(key) {
			continue
		}
		if category == iocontracts.TargetVertex && g.isSeamVertex(key) {
			continue
		}
		result = append(result, key)
	}
	return result
}

// regionCandidates returns the eligible regions of one sign. A region is
// eligible only when its after state is the final state or an ancestor of it,
// which candidates already enforces (DS-REQ-47).
func (g *graphView) regionCandidates(sign iocontracts.RegionSign) []uuid.UUID {
	members := g.candidates(iocontracts.TargetRegion)
	result := make([]uuid.UUID, 0, len(members))
	for _, key := range members {
		region := g.nodes[key].Attributes.Region
		if region != nil && region.RegionSign == sign {
			result = append(result, key)
		}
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

// isSeamEdge reports whether an edge is a kernel seam: an edge with exactly one
// adjacent face. A closed solid bounds every non-seam edge with two faces; on a
// periodic surface the kernel stores the seam as one edge with one face. The
// seam is a representation artifact, not a geometric edge, so a task never names
// it (task-structure.md section 2.1).
func (g *graphView) isSeamEdge(edge uuid.UUID) bool {
	return len(g.sources(edge, iocontracts.RelHasEdge)) == 1
}

// isSeamVertex reports whether a vertex is an endpoint of a seam edge.
func (g *graphView) isSeamVertex(vertex uuid.UUID) bool {
	for _, edge := range g.sources(vertex, iocontracts.RelHasVertex) {
		if g.isSeamEdge(edge) {
			return true
		}
	}
	return false
}

// related returns the entities one target stands in a relation to. An
// adjacent_to relation is symmetric, so its stored orientation is a topology
// artifact and both indexes are read; a containment relation reads the stated
// direction.
func (g *graphView) related(entity uuid.UUID, relation iocontracts.RelationType, direction string) []uuid.UUID {
	if relation == iocontracts.RelAdjacentTo {
		related := append([]uuid.UUID{}, g.targets(entity, relation)...)
		return append(related, g.sources(entity, relation)...)
	}
	if direction == "subject_to_object" {
		return g.targets(entity, relation)
	}
	return g.sources(entity, relation)
}

// hasPointProbe reports whether the final state carries a surviving point
// probe, so a membership answer can bind it (census, `states_with_point_probe`).
func (g *graphView) hasPointProbe() bool {
	return g.hasRelation(g.boundState().EntityKey, iocontracts.RelHasPointProbe)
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
	case measurementVolumeChange:
		return scalarMeasurement(g, entity, iocontracts.MeasureVolumeChange)
	case measurementFaceCount:
		return integerMeasurement(g, entity, iocontracts.MeasureFaceCount)
	case measurementEdgeCount:
		return integerMeasurement(g, entity, iocontracts.MeasureEdgeCount)
	case measurementVertexCount:
		return integerMeasurement(g, entity, iocontracts.MeasureVertexCount)
	case measurementSelectedCount:
		return integerMeasurement(g, entity, iocontracts.MeasureSelectedCount)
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
// task-structure.md. The order is the canonical fact order. Counts are not in
// the list: a count is an answer meaning, not a task clue (DS-REQ-45), so a
// count stays out of a property, comparison, aggregation, or reference
// condition even though the graph stores it.
func acceptedMeasurementNames(category iocontracts.TargetCategory) []string {
	switch category {
	case iocontracts.TargetFace:
		return []string{measurementArea, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetEdge:
		return []string{measurementLength, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetVertex:
		return []string{measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetRegion:
		return []string{measurementVolume, measurementArea, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	case iocontracts.TargetCadQueryProfile:
		return []string{measurementArea}
	case iocontracts.TargetOperation:
		return []string{measurementVolumeChange}
	case iocontracts.TargetFeature:
		return nil
	case iocontracts.TargetSolidState:
		return []string{measurementVolume, measurementCentroidX, measurementCentroidY, measurementCentroidZ}
	default:
		return nil
	}
}

// answerCandidates is the possible-answer set of one cell: every entity of the
// target category that can carry the meaning's answer. An operation without a
// volume change or topology change, or an open CadQuery capabilityProfile without an
// area, is not an answer candidate; it could not produce an answer at all.
func (g *graphView) answerCandidates(category iocontracts.TargetCategory, support answerSupport) []uuid.UUID {
	members := g.candidates(category)
	switch {
	case category == iocontracts.TargetOperation:
		filtered := make([]uuid.UUID, 0, len(members))
		for _, member := range members {
			if _, ok := g.measurement(member, support.measurement); ok {
				filtered = append(filtered, member)
			}
		}
		return filtered
	case category == iocontracts.TargetCadQueryProfile && support.measurement == iocontracts.MeasureArea:
		filtered := make([]uuid.UUID, 0, len(members))
		for _, member := range members {
			if _, ok := g.measurement(member, iocontracts.MeasureArea); ok {
				filtered = append(filtered, member)
			}
		}
		return filtered
	case category == iocontracts.TargetCadQuerySelectorResult && support.measurement == iocontracts.MeasureSelectedCount:
		filtered := make([]uuid.UUID, 0, len(members))
		for _, member := range members {
			if _, ok := g.measurement(member, iocontracts.MeasureSelectedCount); ok {
				filtered = append(filtered, member)
			}
		}
		return filtered
	case category == iocontracts.TargetFeature && support.measurement == iocontracts.MeasureVolume:
		filtered := make([]uuid.UUID, 0, len(members))
		for _, member := range members {
			if _, ok := g.featureRegionVolume(member); ok {
				filtered = append(filtered, member)
			}
		}
		return filtered
	case category == iocontracts.TargetSolidState && support.valueKind == answerBoolean:
		filtered := make([]uuid.UUID, 0, len(members))
		for _, member := range members {
			if _, ok := g.firstPointProbe(member); ok {
				filtered = append(filtered, member)
			}
		}
		return filtered
	default:
		return members
	}
}

// firstPointProbe returns the stable first surviving point probe of a state.
func (g *graphView) firstPointProbe(state uuid.UUID) (iocontracts.CADGraphEntity, bool) {
	probes := g.targets(state, iocontracts.RelHasPointProbe)
	if len(probes) == 0 {
		return iocontracts.CADGraphEntity{}, false
	}
	sort.Slice(probes, func(left, right int) bool { return probes[left].String() < probes[right].String() })
	return g.nodes[probes[0]], true
}

// probeEvidence is the recorded evidence of one point probe.
type probeEvidence struct {
	probeKey   uuid.UUID
	point      iocontracts.Point3D
	location   string
	distance   string
	classifier string
	margin     string
}

// pointProbeEvidence reads the probe's point, classification, distance, and the
// margin it was tested against. The constructor copies these values; it never
// re-derives them (a-construction.md#clear-case-margin).
func (g *graphView) pointProbeEvidence(state uuid.UUID) (probeEvidence, bool) {
	return g.pointProbeEvidenceNear(state, nil)
}

// pointProbeEvidenceNear reads the probe at one point, or the stable first probe
// when the point is nil.
func (g *graphView) pointProbeEvidenceNear(state uuid.UUID, want *iocontracts.Point3D) (probeEvidence, bool) {
	probes := g.targets(state, iocontracts.RelHasPointProbe)
	sort.Slice(probes, func(left, right int) bool { return probes[left].String() < probes[right].String() })
	var probe iocontracts.CADGraphEntity
	found := false
	for _, key := range probes {
		candidate := g.nodes[key]
		if candidate.Attributes.PointProbe == nil {
			continue
		}
		point, ok := g.measuredPoint(key, iocontracts.MeasureProbePoint)
		if !ok {
			continue
		}
		if want != nil && !samePoint(*want, point) {
			continue
		}
		probe = candidate
		found = true
		break
	}
	if !found {
		return probeEvidence{}, false
	}
	point, ok := g.measuredPoint(probe.EntityKey, iocontracts.MeasureProbePoint)
	if !ok {
		return probeEvidence{}, false
	}
	distance := ""
	if row, ok := g.measurement(probe.EntityKey, iocontracts.MeasureDistanceToFaceSurface); ok && row.Value.Scalar != nil {
		distance = canonicalAnswerText(*row.Value.Scalar)
	}
	location := "outside"
	if probe.Attributes.PointProbe.IsInside {
		location = "inside"
	}
	return probeEvidence{
		probeKey:   probe.EntityKey,
		point:      point,
		location:   location,
		distance:   distance,
		classifier: string(probe.Attributes.PointProbe.Classifier),
		margin:     canonicalAnswerText(probe.Attributes.PointProbe.Margin),
	}, true
}

// faceNormal returns a face's outward normal.
func (g *graphView) faceNormal(entity uuid.UUID) (iocontracts.Vector3D, bool) {
	face := g.nodes[entity].Attributes.Face
	if face == nil || face.OutwardNormal == nil {
		return iocontracts.Vector3D{}, false
	}
	return *face.OutwardNormal, true
}

// measuredPoint returns a point measurement on one entity.
func (g *graphView) measuredPoint(entity uuid.UUID, measurementKind iocontracts.MeasurementType) (iocontracts.Point3D, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.Value.Point == nil {
		return iocontracts.Point3D{}, false
	}
	return *row.Value.Point, true
}

// measuredBox returns a bounding-box measurement on one entity.
func (g *graphView) measuredBox(entity uuid.UUID, measurementKind iocontracts.MeasurementType) (iocontracts.BoundingBox, bool) {
	row, ok := g.measurement(entity, measurementKind)
	if !ok || row.Value.BoundingBox == nil {
		return iocontracts.BoundingBox{}, false
	}
	return *row.Value.BoundingBox, true
}

// topologyDelta returns an operation's signed topology change.
func (g *graphView) topologyDelta(entity uuid.UUID) (iocontracts.TopologyDelta, bool) {
	row, ok := g.measurement(entity, iocontracts.MeasureTopologyChange)
	if !ok || row.Value.TopologyDelta == nil {
		return iocontracts.TopologyDelta{}, false
	}
	return *row.Value.TopologyDelta, true
}

// topologyComponent is the topology-change answer and the category it declares:
// the first count that changed, in the fixed face, edge, vertex order.
func topologyComponent(delta iocontracts.TopologyDelta) (int64, string) {
	switch {
	case delta.FaceDelta != 0:
		return delta.FaceDelta, string(iocontracts.TargetFace)
	case delta.EdgeDelta != 0:
		return delta.EdgeDelta, string(iocontracts.TargetEdge)
	default:
		return delta.VertexDelta, string(iocontracts.TargetVertex)
	}
}

// pairDistanceRow returns the measured distance row between two entities. The
// graph stores one row per unordered pair, so both directions are tried.
func (g *graphView) pairDistanceRow(entity uuid.UUID, members []uuid.UUID) (iocontracts.GraphMeasurement, bool) {
	for _, member := range members {
		if member == entity {
			continue
		}
		for _, key := range []measurementKey{
			{subject: entity, object: member.String(), measurementKind: iocontracts.MeasureDistance},
			{subject: member, object: entity.String(), measurementKind: iocontracts.MeasureDistance},
		} {
			if row, ok := g.measurements[key]; ok && row.Value.Scalar != nil {
				return row, true
			}
		}
	}
	return iocontracts.GraphMeasurement{}, false
}

// pairAnswerText returns the distance or angle between a candidate and the
// nearest member of the reference set. An angle takes the smallest angle, which
// is the member closest in orientation.
func (g *graphView) pairAnswerText(entity uuid.UUID, meaning iocontracts.AnswerMeaning, members []uuid.UUID) (string, bool) {
	switch meaning {
	case iocontracts.AnswerDistance:
		value := math.Inf(1)
		found := false
		for _, member := range members {
			if member == entity {
				// A pair answer reads the nearest member. The target itself is a
				// member at distance zero, which keeps every candidate in the
				// possible-answer set answerable.
				value = 0
				found = true
				continue
			}
			row, ok := g.pairDistanceRow(entity, []uuid.UUID{member})
			if !ok || row.Value.Scalar == nil {
				continue
			}
			if *row.Value.Scalar < value {
				value = *row.Value.Scalar
			}
			found = true
		}
		if !found {
			return "", false
		}
		return canonicalAnswerText(value), true
	case iocontracts.AnswerAngle:
		normal, ok := g.faceNormal(entity)
		if !ok {
			return "", false
		}
		value := math.Inf(1)
		found := false
		for _, member := range members {
			if member == entity {
				value = 0
				found = true
				continue
			}
			other, ok := g.faceNormal(member)
			if !ok {
				continue
			}
			if candidate := angleDegrees(normal, other); candidate < value {
				value = candidate
			}
			found = true
		}
		if !found {
			return "", false
		}
		return canonicalAnswerText(value), true
	default:
		return "", false
	}
}

// programAxis is the unit vector of a directed program axis.
func programAxis(axis string) (iocontracts.Vector3D, bool) {
	switch axis {
	case "+x":
		return iocontracts.Vector3D{X: 1}, true
	case "-x":
		return iocontracts.Vector3D{X: -1}, true
	case "+y":
		return iocontracts.Vector3D{Y: 1}, true
	case "-y":
		return iocontracts.Vector3D{Y: -1}, true
	case "+z":
		return iocontracts.Vector3D{Z: 1}, true
	case "-z":
		return iocontracts.Vector3D{Z: -1}, true
	default:
		return iocontracts.Vector3D{}, false
	}
}

// angleDegrees is the 0–180 degree angle between two directions.
func angleDegrees(left, right iocontracts.Vector3D) float64 {
	leftLength := math.Sqrt(left.X*left.X + left.Y*left.Y + left.Z*left.Z)
	rightLength := math.Sqrt(right.X*right.X + right.Y*right.Y + right.Z*right.Z)
	if leftLength == 0 || rightLength == 0 {
		return 0
	}
	cosine := (left.X*right.X + left.Y*right.Y + left.Z*right.Z) / (leftLength * rightLength)
	if cosine > 1 {
		cosine = 1
	}
	if cosine < -1 {
		cosine = -1
	}
	value := math.Acos(cosine) * 180 / math.Pi
	if value < 1e-9 {
		return 0
	}
	return value
}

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
		return uuid.Nil, fmt.Errorf("aggregation measurement %q has fewer than two readings", check.Measurement)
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
		return uuid.Nil, fmt.Errorf("rank %d exceeds the %d readings", position+1, len(readings))
	}
	chosen := readings[position]
	for _, neighbour := range []int{position - 1, position + 1} {
		if neighbour < 0 || neighbour >= len(readings) {
			continue
		}
		if relativeDistance(chosen.value, readings[neighbour].value) < predicateMargin {
			return uuid.Nil, fmt.Errorf("aggregation readings do not clear the clear-case margin")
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

// objectSets enumerates the filtered reference sets the fact vocabulary may
// name: the category alone plus one condition value the graph actually holds.
// The W4b conditions are a face direction, a measured value, and (per chain) an
// earlier clue's bound set, which is not enumerable here.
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
		if category == iocontracts.TargetFace {
			sets = append(sets, g.faceObjectSets(members)...)
		}
		sets = append(sets, g.measuredObjectSets(category, members, "")...)
	}
	for _, sign := range []iocontracts.RegionSign{iocontracts.RegionAdded, iocontracts.RegionRemoved} {
		members := g.regionCandidates(sign)
		if len(members) == 0 {
			continue
		}
		sets = append(sets, objectSet{category: iocontracts.TargetRegion, regionSign: sign, members: members})
		sets = append(sets, g.measuredObjectSets(iocontracts.TargetRegion, members, sign)...)
	}
	return sets
}

// faceObjectSets enumerates the face conditions: face surface kind, bounding-box
// position, and direction.
func (g *graphView) faceObjectSets(members []uuid.UUID) []objectSet {
	sets := make([]objectSet, 0, 16)
	faceSurfaceKinds := map[iocontracts.FaceSurfaceKind]struct{}{}
	positions := map[string]struct{}{}
	for _, member := range members {
		face := g.nodes[member].Attributes.Face
		if face == nil {
			continue
		}
		// An unlabeled kind cannot name a filter, a fact, or a choice.
		if iocontracts.LabeledFaceSurfaceKind(face.FaceSurfaceKind) {
			faceSurfaceKinds[face.FaceSurfaceKind] = struct{}{}
		}
		for _, position := range face.Position {
			positions[string(position)] = struct{}{}
		}
	}
	for _, faceSurfaceKind := range sortedKeys(faceSurfaceKinds) {
		sets = append(sets, objectSet{category: iocontracts.TargetFace, faceSurfaceKind: string(faceSurfaceKind), members: g.filterFaces(func(face *iocontracts.FaceAttributes) bool {
			return face.FaceSurfaceKind == faceSurfaceKind
		})})
	}
	for _, position := range sortedKeys(positions) {
		sets = append(sets, objectSet{category: iocontracts.TargetFace, position: position, members: g.filterFaces(func(face *iocontracts.FaceAttributes) bool {
			return slices.Contains(face.Position, iocontracts.FramePosition(position))
		})})
	}
	for _, axis := range sortedKeys(map[string]struct{}{"+x": {}, "-x": {}, "+y": {}, "-y": {}, "+z": {}, "-z": {}}) {
		facing := make([]uuid.UUID, 0, len(members))
		for _, member := range members {
			if normal, ok := g.faceNormal(member); ok && facesAxis(normal, axis) {
				facing = append(facing, member)
			}
		}
		if len(facing) > 0 {
			sets = append(sets, objectSet{category: iocontracts.TargetFace, axis: axis, members: facing})
		}
	}
	return sets
}

// measuredObjectSets enumerates the reference sets a measured-value condition
// names. Each cut of a measurement's distinct values supplies a less-than and a
// greater-than set; a bounded number of the most separating cuts per measurement
// keeps the vocabulary finite and the cost predictable.
func (g *graphView) measuredObjectSets(category iocontracts.TargetCategory, members []uuid.UUID, regionSign iocontracts.RegionSign) []objectSet {
	sets := make([]objectSet, 0, 16)
	for _, name := range acceptedMeasurementNames(category) {
		values := make([]float64, 0, len(members))
		complete := true
		for _, member := range members {
			value, ok := g.measuredValue(member, name)
			if !ok {
				complete = false
				break
			}
			values = append(values, value)
		}
		if !complete || len(values) == 0 {
			continue
		}
		distinct := distinctValues(values)
		if len(distinct) < 2 {
			continue
		}
		type cut struct {
			index  int
			lower  float64
			upper  float64
			margin int
		}
		cuts := make([]cut, 0, len(distinct)-1)
		for index := 0; index+1 < len(distinct); index++ {
			text, ok := cutThreshold(distinct[index], distinct[index+1])
			if !ok {
				continue
			}
			lower, _ := strconv.ParseFloat(text, 64)
			below, above := 0, 0
			for _, value := range values {
				if value < lower {
					below++
				} else {
					above++
				}
			}
			margin := below
			if above < margin {
				margin = above
			}
			cuts = append(cuts, cut{index: index, lower: lower, margin: margin})
		}
		sort.SliceStable(cuts, func(left, right int) bool {
			if cuts[left].margin != cuts[right].margin {
				return cuts[left].margin > cuts[right].margin
			}
			return cuts[left].index < cuts[right].index
		})
		if len(cuts) > maxReferenceCutsPerMeasurement {
			cuts = cuts[:maxReferenceCutsPerMeasurement]
		}
		for _, cut := range cuts {
			threshold := canonicalAnswerText(cut.lower)
			for _, comparator := range []string{comparatorLT, comparatorGT} {
				check := iocontracts.PropertyCheck{Measurement: name, Comparator: comparator, Threshold: &threshold}
				subsets := make([]uuid.UUID, 0, len(members))
				for _, member := range members {
					value, ok := g.measuredValue(member, name)
					if !ok || !comparisonHolds(value, check) {
						continue
					}
					subsets = append(subsets, member)
				}
				if len(subsets) == 0 || len(subsets) == len(members) {
					continue
				}
				condition := check
				sets = append(sets, objectSet{
					category:   category,
					regionSign: regionSign,
					predicate:  &condition,
					members:    subsets,
				})
			}
		}
	}
	return sets
}

// maxReferenceCutsPerMeasurement bounds the measured-value reference sets one
// measurement contributes. The cuts with the largest smaller side come first,
// so the bound keeps the most discriminating sets.
const maxReferenceCutsPerMeasurement = 4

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
	axis            string
	regionSign      iocontracts.RegionSign
	predicate       *iocontracts.PropertyCheck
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
	if s.axis != "" {
		axis := s.axis
		reference.Axis = &axis
	}
	if s.regionSign != "" {
		regionSign := s.regionSign
		reference.RegionSign = &regionSign
	}
	if s.predicate != nil {
		predicate := *s.predicate
		reference.Predicate = &predicate
	}
	return reference
}

func (s objectSet) key() string {
	key := string(s.category) + "|" + s.faceSurfaceKind + "|" + s.position + "|" + s.axis + "|" + string(s.regionSign)
	if s.predicate != nil {
		key += "|" + s.predicate.Measurement + "|" + s.predicate.Comparator
		if s.predicate.Threshold != nil {
			key += "|" + *s.predicate.Threshold
		}
	}
	return key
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
	measurementArea          = iocontracts.MeasurementArea
	measurementLength        = iocontracts.MeasurementLength
	measurementVolume        = iocontracts.MeasurementVolume
	measurementVolumeChange  = iocontracts.MeasurementVolumeChange
	measurementAngle         = iocontracts.MeasurementAngle
	measurementFaceCount     = iocontracts.MeasurementFaceCount
	measurementEdgeCount     = iocontracts.MeasurementEdgeCount
	measurementVertexCount   = iocontracts.MeasurementVertexCount
	measurementSelectedCount = iocontracts.MeasurementSelectedCount
	measurementCentroidX     = iocontracts.MeasurementCentroidX
	measurementCentroidY     = iocontracts.MeasurementCentroidY
	measurementCentroidZ     = iocontracts.MeasurementCentroidZ
)

// relationTypes are the named relations a P0-W4a relation fact may use. A
// relation is listed only when prompts.yaml has a phrase for it and the fact
// reads in a direction that phrase supports.
var relationTypes = []iocontracts.RelationType{
	iocontracts.RelHasEdge,
	iocontracts.RelAdjacentTo,
	iocontracts.RelSelectedBy,
}
