package build_cad_graph

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func (b *builder) stateMeasurements() error {
	for _, state := range b.records.States {
		subject, err := b.stateNode(state.StateID)
		if err != nil {
			return err
		}
		box := iocontracts.BoundingBox{Min: state.BBoxMin, Max: state.BBoxMax}
		measurements := []struct {
			valueKind iocontracts.MeasurementType
			value     iocontracts.MeasurementValue
			unit      iocontracts.MeasurementUnit
		}{
			{iocontracts.MeasureVolume, scalarValue(state.Volume), iocontracts.UnitCubicMillimetre},
			{iocontracts.MeasureBoundingBox, boundingBoxValue(box), iocontracts.UnitMillimetre},
			{iocontracts.MeasureCentroid, pointValue(state.Centroid), iocontracts.UnitMillimetre},
			{iocontracts.MeasureFaceCount, integerValue(state.FaceCount), iocontracts.UnitUnitless},
			{iocontracts.MeasureEdgeCount, integerValue(state.EdgeCount), iocontracts.UnitUnitless},
			{iocontracts.MeasureVertexCount, integerValue(state.VertexCount), iocontracts.UnitUnitless},
		}
		for _, measurement := range measurements {
			if err := b.addMeasurement(subject, nil, measurement.valueKind, measurement.value, measurement.unit, "runtime_state_measurement"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *builder) entityMeasurements() error {
	edgeCounts, vertexCounts := b.entityIncidenceCounts()
	for _, entity := range b.records.Entities {
		subject, ok := b.entityKeys[entity.EntityKey]
		if !ok {
			return fmt.Errorf("entity %q has no CAD graph entity", entity.EntityKey)
		}
		fingerprint := entity.Fingerprint
		switch entity.EntityCategory {
		case "face":
			if fingerprint.Area == nil || fingerprint.BBox == nil || fingerprint.Centroid == nil {
				return fmt.Errorf("face %q is missing a required measurement", entity.EntityKey)
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureArea, scalarValue(*fingerprint.Area), iocontracts.UnitSquareMillimetre, "runtime_entity_measurement"); err != nil {
				return err
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureBoundingBox, boundingBoxValue(*fingerprint.BBox), iocontracts.UnitMillimetre, "runtime_entity_measurement"); err != nil {
				return err
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureCentroid, pointValue(*fingerprint.Centroid), iocontracts.UnitMillimetre, "runtime_entity_measurement"); err != nil {
				return err
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureEdgeCount, integerValue(edgeCounts[entity.EntityKey]), iocontracts.UnitUnitless, "runtime_relation_count"); err != nil {
				return err
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureVertexCount, integerValue(vertexCounts[entity.EntityKey]), iocontracts.UnitUnitless, "runtime_relation_count"); err != nil {
				return err
			}
		case "edge":
			if fingerprint.Length == nil || fingerprint.Start == nil || fingerprint.End == nil {
				return fmt.Errorf("edge %q is missing a required measurement", entity.EntityKey)
			}
			box, centroid := segmentBox(*fingerprint.Start, *fingerprint.End)
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureLength, scalarValue(*fingerprint.Length), iocontracts.UnitMillimetre, "runtime_entity_measurement"); err != nil {
				return err
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureBoundingBox, boundingBoxValue(box), iocontracts.UnitMillimetre, "derived_entity_measurement"); err != nil {
				return err
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureCentroid, pointValue(centroid), iocontracts.UnitMillimetre, "derived_entity_measurement"); err != nil {
				return err
			}
		case "vertex":
			if fingerprint.Point == nil {
				return fmt.Errorf("vertex %q is missing a required measurement", entity.EntityKey)
			}
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureCentroid, pointValue(*fingerprint.Point), iocontracts.UnitMillimetre, "runtime_entity_measurement"); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown entity category %q", entity.EntityCategory)
		}
	}
	return nil
}

// entityIncidenceCounts returns per-face edge and vertex counts derived from
// the runtime topology records.
func (b *builder) entityIncidenceCounts() (map[string]int64, map[string]int64) {
	edgeCounts := map[string]int64{}
	vertexCounts := map[string]int64{}
	edgesByFace := map[string]map[string]struct{}{}
	verticesByEdge := map[string]map[string]struct{}{}
	for _, relation := range b.records.Topology {
		switch relation.RelationKind {
		case "face_has_edge":
			if edgesByFace[relation.FromEntityKey] == nil {
				edgesByFace[relation.FromEntityKey] = map[string]struct{}{}
			}
			edgesByFace[relation.FromEntityKey][relation.ToEntityKey] = struct{}{}
		case "edge_has_vertex":
			if verticesByEdge[relation.FromEntityKey] == nil {
				verticesByEdge[relation.FromEntityKey] = map[string]struct{}{}
			}
			verticesByEdge[relation.FromEntityKey][relation.ToEntityKey] = struct{}{}
		}
	}
	for face, edges := range edgesByFace {
		edgeCounts[face] = int64(len(edges))
	}
	for face, edges := range edgesByFace {
		vertices := map[string]struct{}{}
		for edge := range edges {
			for vertex := range verticesByEdge[edge] {
				vertices[vertex] = struct{}{}
			}
		}
		vertexCounts[face] = int64(len(vertices))
	}
	return edgeCounts, vertexCounts
}

func segmentBox(start, end iocontracts.Point3D) (iocontracts.BoundingBox, iocontracts.Point3D) {
	box := iocontracts.BoundingBox{
		Min: iocontracts.Point3D{X: minFloat(start.X, end.X), Y: minFloat(start.Y, end.Y), Z: minFloat(start.Z, end.Z)},
		Max: iocontracts.Point3D{X: maxFloat(start.X, end.X), Y: maxFloat(start.Y, end.Y), Z: maxFloat(start.Z, end.Z)},
	}
	centroid := iocontracts.Point3D{
		X: (start.X + end.X) / 2,
		Y: (start.Y + end.Y) / 2,
		Z: (start.Z + end.Z) / 2,
	}
	return box, centroid
}

func minFloat(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

func maxFloat(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}

func (b *builder) operationMeasurements() error {
	stateByID := map[string]iocontracts.RuntimeStateRow{}
	for _, state := range b.records.States {
		stateByID[state.StateID] = state
	}
	for _, effect := range b.records.Effects {
		subject, ok := b.entityKeys[effect.OperationID]
		if !ok {
			return fmt.Errorf("effect operation %q has no node", effect.OperationID)
		}
		if effect.VolumeChange != nil {
			if err := b.addMeasurement(subject, nil, iocontracts.MeasureVolumeChange, scalarValue(*effect.VolumeChange), iocontracts.UnitCubicMillimetre, "runtime_effect"); err != nil {
				return err
			}
		}
		if effect.BeforeStateID == nil {
			continue
		}
		before, ok := stateByID[*effect.BeforeStateID]
		if !ok {
			return fmt.Errorf("effect before state %q does not resolve", *effect.BeforeStateID)
		}
		after, ok := stateByID[effect.AfterStateID]
		if !ok {
			return fmt.Errorf("effect after state %q does not resolve", effect.AfterStateID)
		}
		delta := iocontracts.TopologyDelta{
			FaceDelta:   after.FaceCount - before.FaceCount,
			EdgeDelta:   after.EdgeCount - before.EdgeCount,
			VertexDelta: after.VertexCount - before.VertexCount,
		}
		if err := b.addMeasurement(subject, nil, iocontracts.MeasureTopologyChange, topologyValue(delta), iocontracts.UnitUnitless, "runtime_effect"); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) probeMeasurements() error {
	for _, probe := range b.records.Probes {
		subject, ok := b.entityKeys[probe.ProbeID]
		if !ok {
			return fmt.Errorf("point probe %q has no CAD graph entity", probe.ProbeID)
		}
		if err := b.addMeasurement(subject, nil, iocontracts.MeasureProbePoint, pointValue(probe.Point), iocontracts.UnitMillimetre, "runtime_point_probe"); err != nil {
			return err
		}
		if err := b.addMeasurement(subject, nil, iocontracts.MeasureDistanceToFaceSurface, scalarValue(probe.DistanceToFaceSurface), iocontracts.UnitMillimetre, "runtime_point_probe"); err != nil {
			return err
		}
	}
	return nil
}

// pairMeasurements copies the dense residue distance rows. The stored identity
// orders the two endpoints by CAD graph entity key, so the pair's stored order does not
// depend on which side happened to be the reference-class member.
func (b *builder) pairMeasurements() error {
	for _, pair := range b.records.Pairs {
		subject, ok := b.entityKeys[pair.SubjectEntityKey]
		if !ok {
			return fmt.Errorf("pair subject %q has no CAD graph entity", pair.SubjectEntityKey)
		}
		object, ok := b.entityKeys[pair.ObjectEntityKey]
		if !ok {
			return fmt.Errorf("pair object %q has no CAD graph entity", pair.ObjectEntityKey)
		}
		if subject.String() > object.String() {
			subject, object = object, subject
		}
		if err := b.addMeasurement(subject, &object, iocontracts.MeasureDistance, scalarValue(pair.Distance), iocontracts.UnitMillimetre, "runtime_pair_distance"); err != nil {
			return err
		}
	}
	return nil
}

// regionMeasurements copies the region solid's volume, area, bounding box, and
// centroid. `02b` measures them with the kernel boolean difference; `02c` does
// not derive them from consecutive states.
func (b *builder) regionMeasurements() error {
	for _, region := range b.records.Regions {
		subject, ok := b.entityKeys[region.OperationID+":region"]
		if !ok {
			return fmt.Errorf("region %q has no CAD graph entity", region.RegionID)
		}
		box := iocontracts.BoundingBox{Min: region.BBoxMin, Max: region.BBoxMax}
		measurements := []struct {
			valueKind iocontracts.MeasurementType
			value     iocontracts.MeasurementValue
			unit      iocontracts.MeasurementUnit
		}{
			{iocontracts.MeasureVolume, scalarValue(region.Volume), iocontracts.UnitCubicMillimetre},
			{iocontracts.MeasureArea, scalarValue(region.Area), iocontracts.UnitSquareMillimetre},
			{iocontracts.MeasureBoundingBox, boundingBoxValue(box), iocontracts.UnitMillimetre},
			{iocontracts.MeasureCentroid, pointValue(region.Centroid), iocontracts.UnitMillimetre},
		}
		for _, measurement := range measurements {
			if err := b.addMeasurement(subject, nil, measurement.valueKind, measurement.value, measurement.unit, "runtime_region_measurement"); err != nil {
				return err
			}
		}
	}
	return nil
}

// cadQueryProfileAreaMeasurements copies the sketch face area `02b` measured
// before the solid-producing operation consumed the CadQuery profile.
func (b *builder) cadQueryProfileAreaMeasurements() error {
	for _, area := range b.records.CadQueryProfileAreas {
		subject, ok := b.entityKeys[area.CadQueryProfileID]
		if !ok {
			return fmt.Errorf("CadQuery profile %q has no CAD graph entity", area.CadQueryProfileID)
		}
		if err := b.addMeasurement(subject, nil, iocontracts.MeasureArea, scalarValue(area.Area), iocontracts.UnitSquareMillimetre, "runtime_profile_area"); err != nil {
			return err
		}
	}
	return nil
}

func allEntityTypes() []iocontracts.CADGraphEntityType {
	return []iocontracts.CADGraphEntityType{
		iocontracts.CADGraphEntityCadQueryScript,
		iocontracts.CADGraphEntityOperation,
		iocontracts.CADGraphEntityFeature,
		iocontracts.CADGraphEntitySolidState,
		iocontracts.CADGraphEntityFace,
		iocontracts.CADGraphEntityEdge,
		iocontracts.CADGraphEntityVertex,
		iocontracts.CADGraphEntityEdgeEndpoint,
		iocontracts.CADGraphEntityCadQueryProfile,
		iocontracts.CADGraphEntityCadQueryWorkplane,
		iocontracts.CADGraphEntityCadQueryPath,
		iocontracts.CADGraphEntityRegion,
		iocontracts.CADGraphEntityCadQuerySelectorResult,
		iocontracts.CADGraphEntityPointProbe,
	}
}

func countEntities(nodes []iocontracts.CADGraphEntity) map[iocontracts.CADGraphEntityType]int64 {
	counts := map[iocontracts.CADGraphEntityType]int64{}
	for _, graphEntity := range nodes {
		counts[graphEntity.EntityType]++
	}
	return counts
}

func countRelations(relations []iocontracts.GraphRelation) map[iocontracts.RelationType]int64 {
	counts := map[iocontracts.RelationType]int64{}
	for _, relation := range relations {
		counts[relation.RelationType]++
	}
	return counts
}

func relationKey(subject iocontracts.CADGraphEntityType, valueKind iocontracts.MeasurementType) string {
	return string(subject) + "|" + string(valueKind)
}

func countMeasurements(measurements []iocontracts.GraphMeasurement, nodesByID map[uuid.UUID]iocontracts.CADGraphEntity) map[string]int64 {
	counts := map[string]int64{}
	for _, measurement := range measurements {
		graphEntity, ok := nodesByID[measurement.SubjectEntityKey]
		if !ok {
			continue
		}
		counts[relationKey(graphEntity.EntityType, measurement.MeasurementType)]++
	}
	return counts
}
