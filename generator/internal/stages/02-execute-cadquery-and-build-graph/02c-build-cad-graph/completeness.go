package build_cad_graph

import (
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// buildReport compares the persisted graph with the expected set derived from
// the upstream extraction records and the W2 rule table. It never reads the
// graph artifact as an expectation.
func buildReport(records extraction, built graph, input Input) iocontracts.GraphCompletenessReport {
	nodesByID := map[uuid.UUID]iocontracts.CADGraphEntity{}
	for _, graphEntity := range built.Nodes {
		nodesByID[graphEntity.EntityKey] = graphEntity
	}
	actualNodes := countEntities(built.Nodes)
	actualRelations := countRelations(built.Relations)
	actualMeasurements := countMeasurements(built.Measurements, nodesByID)
	expectedNodes, expectedRelations, expectedMeasurements := expectedCounts(records)

	report := iocontracts.GraphCompletenessReport{
		ProgramID:               input.ProgramID,
		GraphArtifactSHA256:     string(built.ArtifactSHA256),
		ExtractorVersion:        records.Program.ExtractorVersion,
		CanonicalizationVersion: records.Program.CanonicalizationVersion,
		TolerancePolicyVersion:  input.TolerancePolicyVersion,
		TolerancePolicySHA256:   string(input.TolerancePolicySHA256),
		Disposition:             iocontracts.CompletenessComplete,
	}
	totalMissing := int64(0)
	for _, valueKind := range allEntityTypes() {
		expected := expectedNodes[valueKind]
		actual := actualNodes[valueKind]
		missing, orphan := difference(expected, actual)
		totalMissing += missing
		report.EntityRows = append(report.EntityRows, iocontracts.CADGraphEntityCompleteness{
			EntityType:     valueKind,
			ExpectedCount:  expected,
			ActualCount:    actual,
			MissingCount:   missing,
			OrphanCount:    orphan,
			ExpectedOrigin: iocontracts.ExpectedUpstreamRecord,
			ActualOrigin:   iocontracts.ExpectedGraphArtifact,
		})
	}
	for _, relation := range allRelationKinds() {
		expected := expectedRelations[relation]
		actual := actualRelations[relation]
		missing, orphan := difference(expected, actual)
		totalMissing += missing
		report.Rows = append(report.Rows, iocontracts.RelationCompleteness{
			RelationKind:   relation,
			ExpectedCount:  expected,
			ActualCount:    actual,
			MissingCount:   missing,
			OrphanCount:    orphan,
			ExpectedOrigin: iocontracts.ExpectedUpstreamRecord,
			ActualOrigin:   iocontracts.ExpectedGraphArtifact,
		})
	}
	for _, key := range allMeasurementKeys() {
		expected := expectedMeasurements[key]
		actual := actualMeasurements[key]
		missing, orphan := difference(expected, actual)
		totalMissing += missing
		subject, measurement := splitMeasurementKey(key)
		report.MeasurementRows = append(report.MeasurementRows, iocontracts.MeasurementCompleteness{
			SubjectKind:     subject,
			MeasurementKind: measurement,
			ExpectedCount:   expected,
			ActualCount:     actual,
			MissingCount:    missing,
			OrphanCount:     orphan,
			ExpectedOrigin:  iocontracts.ExpectedUpstreamRecord,
			ActualOrigin:    iocontracts.ExpectedGraphArtifact,
		})
	}
	if totalMissing > 0 {
		report.Disposition = iocontracts.CompletenessExtractorGap
	}
	sort.Slice(report.Rows, func(left, right int) bool {
		return report.Rows[left].RelationKind < report.Rows[right].RelationKind
	})
	sort.Slice(report.EntityRows, func(left, right int) bool {
		return report.EntityRows[left].EntityType < report.EntityRows[right].EntityType
	})
	sort.Slice(report.MeasurementRows, func(left, right int) bool {
		if report.MeasurementRows[left].SubjectKind != report.MeasurementRows[right].SubjectKind {
			return report.MeasurementRows[left].SubjectKind < report.MeasurementRows[right].SubjectKind
		}
		return report.MeasurementRows[left].MeasurementKind < report.MeasurementRows[right].MeasurementKind
	})
	return report
}

func difference(expected, actual int64) (int64, int64) {
	if actual < expected {
		return expected - actual, 0
	}
	return 0, actual - expected
}

func expectedCounts(records extraction) (map[iocontracts.CADGraphEntityType]int64, map[iocontracts.RelationType]int64, map[string]int64) {
	nodes := map[iocontracts.CADGraphEntityType]int64{}
	relations := map[iocontracts.RelationType]int64{}
	measurements := map[string]int64{}

	faces, edges, vertices := int64(0), int64(0), int64(0)
	for _, entity := range records.Entities {
		switch entity.EntityCategory {
		case "face":
			faces++
		case "edge":
			edges++
		case "vertex":
			vertices++
		}
	}
	stateOperations := int64(0)
	adds, removes := int64(0), int64(0)
	cadQueryProfileUses, cadQueryWorkplaneUses := int64(0), int64(0)
	regionOperations := map[string]bool{}
	for _, region := range records.Regions {
		regionOperations[region.OperationID] = true
	}
	for _, operation := range records.Ops {
		if !operation.IsStateProducing {
			continue
		}
		stateOperations++
		if operation.FeatureKind != nil && regionOperations[operation.OperationID] {
			switch *operation.FeatureKind {
			case "add_material", "construction":
				adds++
			case "remove_material":
				removes++
			}
		}
		chain := chainOf(records, operation)
		cadQueryProfileUses += int64(len(chain.cadQueryProfileIDs))
		if chain.cadQueryWorkplaneID != "" {
			cadQueryWorkplaneUses++
		}
	}
	cadQueryProfileWorkplane, pathWorkplane := int64(0), int64(0)
	for _, cadQueryProfile := range records.Profiles {
		if cadQueryProfile.CadQueryWorkplaneID != nil {
			cadQueryProfileWorkplane++
		}
	}
	for _, path := range records.Paths {
		if path.CadQueryWorkplaneID != nil {
			pathWorkplane++
		}
	}
	nodes[iocontracts.CADGraphEntityCadQueryScript] = 1
	nodes[iocontracts.CADGraphEntityOperation] = int64(len(records.Ops))
	nodes[iocontracts.CADGraphEntityFeature] = stateOperations
	nodes[iocontracts.CADGraphEntitySolidState] = int64(len(records.States))
	nodes[iocontracts.CADGraphEntityFace] = faces
	nodes[iocontracts.CADGraphEntityEdge] = edges
	nodes[iocontracts.CADGraphEntityVertex] = vertices
	nodes[iocontracts.CADGraphEntityEdgeEndpoint] = 2 * edges
	nodes[iocontracts.CADGraphEntityCadQueryProfile] = int64(len(records.Profiles))
	nodes[iocontracts.CADGraphEntityCadQueryWorkplane] = int64(len(records.CadQueryWorkplanes))
	nodes[iocontracts.CADGraphEntityCadQueryPath] = int64(len(records.Paths))
	nodes[iocontracts.CADGraphEntityRegion] = adds + removes
	// CadQuery selector results are P1, so a P0 graph carries none (DS-REQ-40).
	nodes[iocontracts.CADGraphEntityCadQuerySelectorResult] = 0
	nodes[iocontracts.CADGraphEntityPointProbe] = int64(len(records.Probes))

	consecutive := int64(len(records.Ops) - 1)
	if consecutive < 0 {
		consecutive = 0
	}
	relations[iocontracts.RelBefore] = consecutive
	relations[iocontracts.RelAfter] = consecutive
	relations[iocontracts.RelCreates] = stateOperations + int64(len(records.States))
	relations[iocontracts.RelUses] = cadQueryProfileUses + cadQueryWorkplaneUses
	relations[iocontracts.RelDerivedFrom] = cadQueryProfileWorkplane + pathWorkplane
	relations[iocontracts.RelHasFace] = faces
	relations[iocontracts.RelEndpointOf] = 2 * edges
	relations[iocontracts.RelAddsMaterial] = adds
	relations[iocontracts.RelRemovesMaterial] = removes
	relations[iocontracts.RelPartOf] = adds + removes
	relations[iocontracts.RelHasPointProbe] = int64(len(records.Probes))
	for _, relation := range records.Topology {
		switch relation.RelationKind {
		case "face_has_edge":
			relations[iocontracts.RelHasEdge]++
		case "edge_has_vertex":
			relations[iocontracts.RelHasVertex]++
		case "face_adjacent_to_face":
			relations[iocontracts.RelAdjacentTo]++
		}
	}

	for range records.States {
		for _, valueKind := range solidStateMeasurementKinds() {
			measurements[relationKey(iocontracts.CADGraphEntitySolidState, valueKind)]++
		}
	}
	for _, entity := range records.Entities {
		switch entity.EntityCategory {
		case "face":
			for _, valueKind := range faceMeasurementKinds() {
				measurements[relationKey(iocontracts.CADGraphEntityFace, valueKind)]++
			}
		case "edge":
			for _, valueKind := range edgeMeasurementKinds() {
				measurements[relationKey(iocontracts.CADGraphEntityEdge, valueKind)]++
			}
		case "vertex":
			measurements[relationKey(iocontracts.CADGraphEntityVertex, iocontracts.MeasureCentroid)]++
		}
	}
	for range records.Probes {
		for _, valueKind := range probeMeasurementKinds() {
			measurements[relationKey(iocontracts.CADGraphEntityPointProbe, valueKind)]++
		}
	}
	for range records.Regions {
		for _, valueKind := range regionMeasurementKinds() {
			measurements[relationKey(iocontracts.CADGraphEntityRegion, valueKind)]++
		}
	}
	for range records.CadQueryProfileAreas {
		measurements[relationKey(iocontracts.CADGraphEntityCadQueryProfile, iocontracts.MeasureArea)]++
	}
	for _, effect := range records.Effects {
		if effect.VolumeChange != nil {
			measurements[relationKey(iocontracts.CADGraphEntityOperation, iocontracts.MeasureVolumeChange)]++
		}
		if effect.BeforeStateID != nil {
			measurements[relationKey(iocontracts.CADGraphEntityOperation, iocontracts.MeasureTopologyChange)]++
		}
	}
	return nodes, relations, measurements
}

type chain struct {
	cadQueryWorkplaneID string
	cadQueryProfileIDs  []string
}

func chainOf(records extraction, operation iocontracts.ASTOperationRow) chain {
	byVar := map[string]iocontracts.ASTOperationRow{}
	cadQueryWorkplaneByOp := map[string]string{}
	cadQueryProfileByOp := map[string]string{}
	for _, row := range records.Ops {
		byVar[row.ResultVar] = row
	}
	for _, row := range records.CadQueryWorkplanes {
		cadQueryWorkplaneByOp[row.OperationID] = row.CadQueryWorkplaneID
	}
	for _, row := range records.Profiles {
		cadQueryProfileByOp[row.OperationID] = row.CadQueryProfileID
	}
	var result chain
	seen := map[string]bool{}
	current := operation.ReceiverVar
	for current != nil && !seen[*current] {
		name := *current
		seen[name] = true
		row, ok := byVar[name]
		if !ok {
			break
		}
		if result.cadQueryWorkplaneID == "" {
			result.cadQueryWorkplaneID = cadQueryWorkplaneByOp[row.OperationID]
		}
		if cadQueryProfileID, ok := cadQueryProfileByOp[row.OperationID]; ok {
			result.cadQueryProfileIDs = append(result.cadQueryProfileIDs, cadQueryProfileID)
		}
		current = row.ReceiverVar
	}
	return result
}

func solidStateMeasurementKinds() []iocontracts.MeasurementType {
	return []iocontracts.MeasurementType{
		iocontracts.MeasureVolume,
		iocontracts.MeasureBoundingBox,
		iocontracts.MeasureCentroid,
		iocontracts.MeasureFaceCount,
		iocontracts.MeasureEdgeCount,
		iocontracts.MeasureVertexCount,
	}
}

func regionMeasurementKinds() []iocontracts.MeasurementType {
	return []iocontracts.MeasurementType{
		iocontracts.MeasureVolume,
		iocontracts.MeasureArea,
		iocontracts.MeasureBoundingBox,
		iocontracts.MeasureCentroid,
	}
}

func probeMeasurementKinds() []iocontracts.MeasurementType {
	return []iocontracts.MeasurementType{
		iocontracts.MeasureProbePoint,
		iocontracts.MeasureDistanceToFaceSurface,
	}
}

func faceMeasurementKinds() []iocontracts.MeasurementType {
	return []iocontracts.MeasurementType{
		iocontracts.MeasureArea,
		iocontracts.MeasureBoundingBox,
		iocontracts.MeasureCentroid,
		iocontracts.MeasureEdgeCount,
		iocontracts.MeasureVertexCount,
	}
}

func edgeMeasurementKinds() []iocontracts.MeasurementType {
	return []iocontracts.MeasurementType{
		iocontracts.MeasureLength,
		iocontracts.MeasureBoundingBox,
		iocontracts.MeasureCentroid,
	}
}

func allRelationKinds() []iocontracts.RelationType {
	return []iocontracts.RelationType{
		iocontracts.RelBefore,
		iocontracts.RelAfter,
		iocontracts.RelCreates,
		iocontracts.RelUses,
		iocontracts.RelDerivedFrom,
		iocontracts.RelHasFace,
		iocontracts.RelHasEdge,
		iocontracts.RelHasVertex,
		iocontracts.RelAdjacentTo,
		iocontracts.RelEndpointOf,
		iocontracts.RelAddsMaterial,
		iocontracts.RelRemovesMaterial,
		iocontracts.RelPartOf,
		iocontracts.RelHasPointProbe,
	}
}

func allMeasurementKeys() []string {
	keys := []string{}
	for _, valueKind := range solidStateMeasurementKinds() {
		keys = append(keys, relationKey(iocontracts.CADGraphEntitySolidState, valueKind))
	}
	for _, valueKind := range faceMeasurementKinds() {
		keys = append(keys, relationKey(iocontracts.CADGraphEntityFace, valueKind))
	}
	for _, valueKind := range edgeMeasurementKinds() {
		keys = append(keys, relationKey(iocontracts.CADGraphEntityEdge, valueKind))
	}
	keys = append(keys,
		relationKey(iocontracts.CADGraphEntityVertex, iocontracts.MeasureCentroid),
		relationKey(iocontracts.CADGraphEntityOperation, iocontracts.MeasureVolumeChange),
		relationKey(iocontracts.CADGraphEntityOperation, iocontracts.MeasureTopologyChange),
	)
	for _, valueKind := range probeMeasurementKinds() {
		keys = append(keys, relationKey(iocontracts.CADGraphEntityPointProbe, valueKind))
	}
	for _, valueKind := range regionMeasurementKinds() {
		keys = append(keys, relationKey(iocontracts.CADGraphEntityRegion, valueKind))
	}
	keys = append(keys, relationKey(iocontracts.CADGraphEntityCadQueryProfile, iocontracts.MeasureArea))
	sort.Strings(keys)
	return keys
}

func splitMeasurementKey(key string) (iocontracts.CADGraphEntityType, iocontracts.MeasurementType) {
	for index := 0; index < len(key); index++ {
		if key[index] == '|' {
			return iocontracts.CADGraphEntityType(key[:index]), iocontracts.MeasurementType(key[index+1:])
		}
	}
	return "", ""
}
