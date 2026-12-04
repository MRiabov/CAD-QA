package build_cad_graph

import (
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// relationIdentity is one relation report cell: the relation kind and its two
// endpoint node kinds. It is the same identity the must-extract capability set
// names as relation:<relation_kind>@<subject_kind>-><object_kind>.
type relationIdentity struct {
	RelationKind iocontracts.RelationType
	Subject      iocontracts.CADGraphEntityType
	Object       iocontracts.CADGraphEntityType
}

// measurementIdentity is one measurement report cell: the measurement kind and
// its subject kind. It is the same identity the must-extract capability set
// names as measurement:<measurement_kind>@<subject_kind>.
type measurementIdentity struct {
	MeasurementKind iocontracts.MeasurementType
	Subject         iocontracts.CADGraphEntityType
}

// buildReport compares the persisted graph with the expected set derived from
// the upstream extraction records and the W2 rule table. It never reads the
// graph artifact as an expectation. Every report row carries the identity the
// must-extract capability set uses, and a realized identity the declared table
// does not name is reported as its own orphan row rather than folded into
// another one.
func buildReport(records extraction, built graph, input Input) iocontracts.GraphCompletenessReport {
	nodesByID := map[uuid.UUID]iocontracts.CADGraphEntity{}
	for _, graphEntity := range built.Nodes {
		nodesByID[graphEntity.EntityKey] = graphEntity
	}
	actualNodes := countEntities(built.Nodes)
	actualRelations := countRelations(built.Relations, nodesByID)
	actualMeasurements := countMeasurements(built.Measurements, nodesByID)
	expectedNodes, expectedRelations, expectedMeasurements := expectedCountsForScope(records, input.ImplementationScope)

	report := iocontracts.GraphCompletenessReport{
		ProgramID:               input.ProgramID,
		GraphArtifactSHA256:     string(built.ArtifactSHA256),
		GraphArtifactHashScheme: GraphArtifactHashScheme,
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
	for _, identity := range relationReportIdentities(actualRelations, input.ImplementationScope) {
		expected := expectedRelations[identity]
		actual := actualRelations[identity]
		missing, orphan := difference(expected, actual)
		totalMissing += missing
		report.Rows = append(report.Rows, iocontracts.RelationCompleteness{
			RelationKind:   identity.RelationKind,
			SubjectKind:    identity.Subject,
			ObjectKind:     identity.Object,
			ExpectedCount:  expected,
			ActualCount:    actual,
			MissingCount:   missing,
			OrphanCount:    orphan,
			ExpectedOrigin: iocontracts.ExpectedUpstreamRecord,
			ActualOrigin:   iocontracts.ExpectedGraphArtifact,
		})
	}
	for _, identity := range measurementReportIdentities(actualMeasurements, input.ImplementationScope) {
		expected := expectedMeasurements[identity]
		actual := actualMeasurements[identity]
		missing, orphan := difference(expected, actual)
		totalMissing += missing
		report.MeasurementRows = append(report.MeasurementRows, iocontracts.MeasurementCompleteness{
			SubjectKind:     identity.Subject,
			MeasurementKind: identity.MeasurementKind,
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
	return report
}

func difference(expected, actual int64) (int64, int64) {
	if actual < expected {
		return expected - actual, 0
	}
	return 0, actual - expected
}

func expectedCounts(records extraction) (map[iocontracts.CADGraphEntityType]int64, map[relationIdentity]int64, map[measurementIdentity]int64) {
	return expectedCountsForScope(records, iocontracts.ScopeP0)
}

func expectedCountsForScope(records extraction, scope iocontracts.ImplementationScope) (map[iocontracts.CADGraphEntityType]int64, map[relationIdentity]int64, map[measurementIdentity]int64) {
	nodes := map[iocontracts.CADGraphEntityType]int64{}
	relations := map[relationIdentity]int64{}
	measurements := map[measurementIdentity]int64{}

	addRelation := func(relationKind iocontracts.RelationType, subject, object iocontracts.CADGraphEntityType, count int64) {
		if count == 0 {
			return
		}
		relations[relationIdentity{RelationKind: relationKind, Subject: subject, Object: object}] += count
	}
	addMeasurement := func(subject iocontracts.CADGraphEntityType, measurementKind iocontracts.MeasurementType, count int64) {
		if count == 0 {
			return
		}
		measurements[measurementIdentity{MeasurementKind: measurementKind, Subject: subject}] += count
	}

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
	for _, region := range records.Regions {
		switch iocontracts.RegionSign(region.RegionSign) {
		case iocontracts.RegionAdded:
			adds++
		case iocontracts.RegionRemoved:
			removes++
		}
	}
	for _, operation := range records.Ops {
		if !operation.IsStateProducing {
			continue
		}
		stateOperations++
		chain := chainOf(records, operation)
		cadQueryProfileUses += int64(len(chain.cadQueryProfileIDs))
		if chain.cadQueryWorkplaneID != "" {
			cadQueryWorkplaneUses++
		}
	}
	cadQueryProfileWorkplane := int64(0)
	for _, cadQueryProfile := range records.Profiles {
		if cadQueryProfile.CadQueryWorkplaneID != nil {
			cadQueryProfileWorkplane++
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
	nodes[iocontracts.CADGraphEntityRegion] = adds + removes
	// CadQuery selector results are P1, so a P0 graph carries none (DS-REQ-40).
	nodes[iocontracts.CADGraphEntityCadQuerySelectorResult] = 0
	if scope == iocontracts.ScopeP1 || scope == iocontracts.ScopeP2 {
		nodes[iocontracts.CADGraphEntityCadQuerySelectorResult] = int64(len(records.RuntimeSelectors))
		selectedByCategory := map[iocontracts.CADGraphEntityType]int64{}
		selectedFrom := int64(0)
		for _, cadQuerySelector := range records.RuntimeSelectors {
			selectedByCategory[iocontracts.CADGraphEntityType(cadQuerySelector.SelectedEntityCategory)] += int64(len(cadQuerySelector.SelectedEntityIDs))
			if cadQuerySelector.StateID != "" {
				selectedFrom++
			}
		}
		for category, count := range selectedByCategory {
			addRelation(iocontracts.RelSelectedBy, category, iocontracts.CADGraphEntityCadQuerySelectorResult, count)
		}
		addRelation(iocontracts.RelSelectedFrom, iocontracts.CADGraphEntityCadQuerySelectorResult, iocontracts.CADGraphEntitySolidState, selectedFrom)
		for range records.RuntimeSelectors {
			addMeasurement(iocontracts.CADGraphEntityCadQuerySelectorResult, iocontracts.MeasureSelectedCount, 1)
		}
	}
	nodes[iocontracts.CADGraphEntityPointProbe] = int64(len(records.Probes))

	consecutive := int64(len(records.Ops) - 1)
	if consecutive < 0 {
		consecutive = 0
	}
	addRelation(iocontracts.RelBefore, iocontracts.CADGraphEntityOperation, iocontracts.CADGraphEntityOperation, consecutive)
	addRelation(iocontracts.RelAfter, iocontracts.CADGraphEntityOperation, iocontracts.CADGraphEntityOperation, consecutive)
	addRelation(iocontracts.RelCreates, iocontracts.CADGraphEntityOperation, iocontracts.CADGraphEntityFeature, stateOperations)
	addRelation(iocontracts.RelCreates, iocontracts.CADGraphEntityOperation, iocontracts.CADGraphEntitySolidState, int64(len(records.States)))
	addRelation(iocontracts.RelUses, iocontracts.CADGraphEntityFeature, iocontracts.CADGraphEntityCadQueryProfile, cadQueryProfileUses)
	addRelation(iocontracts.RelUses, iocontracts.CADGraphEntityFeature, iocontracts.CADGraphEntityCadQueryWorkplane, cadQueryWorkplaneUses)
	addRelation(iocontracts.RelDerivedFrom, iocontracts.CADGraphEntityCadQueryProfile, iocontracts.CADGraphEntityCadQueryWorkplane, cadQueryProfileWorkplane)
	addRelation(iocontracts.RelHasFace, iocontracts.CADGraphEntitySolidState, iocontracts.CADGraphEntityFace, faces)
	addRelation(iocontracts.RelEndpointOf, iocontracts.CADGraphEntityEdgeEndpoint, iocontracts.CADGraphEntityEdge, 2*edges)
	addRelation(iocontracts.RelAddsMaterial, iocontracts.CADGraphEntityFeature, iocontracts.CADGraphEntityRegion, adds)
	addRelation(iocontracts.RelRemovesMaterial, iocontracts.CADGraphEntityFeature, iocontracts.CADGraphEntityRegion, removes)
	addRelation(iocontracts.RelPartOf, iocontracts.CADGraphEntityRegion, iocontracts.CADGraphEntityFeature, adds+removes)
	addRelation(iocontracts.RelHasPointProbe, iocontracts.CADGraphEntitySolidState, iocontracts.CADGraphEntityPointProbe, int64(len(records.Probes)))
	for _, topology := range records.Topology {
		switch topology.RelationKind {
		case "face_has_edge":
			addRelation(iocontracts.RelHasEdge, iocontracts.CADGraphEntityFace, iocontracts.CADGraphEntityEdge, 1)
		case "edge_has_vertex":
			addRelation(iocontracts.RelHasVertex, iocontracts.CADGraphEntityEdge, iocontracts.CADGraphEntityVertex, 1)
		case "face_adjacent_to_face":
			addRelation(iocontracts.RelAdjacentTo, iocontracts.CADGraphEntityFace, iocontracts.CADGraphEntityFace, 1)
		}
	}

	for range records.States {
		for _, valueKind := range solidStateMeasurementKinds() {
			addMeasurement(iocontracts.CADGraphEntitySolidState, valueKind, 1)
		}
	}
	for _, entity := range records.Entities {
		switch entity.EntityCategory {
		case "face":
			for _, valueKind := range faceMeasurementKinds() {
				addMeasurement(iocontracts.CADGraphEntityFace, valueKind, 1)
			}
		case "edge":
			for _, valueKind := range edgeMeasurementKinds() {
				addMeasurement(iocontracts.CADGraphEntityEdge, valueKind, 1)
			}
		case "vertex":
			addMeasurement(iocontracts.CADGraphEntityVertex, iocontracts.MeasureCentroid, 1)
		}
	}
	for range records.Probes {
		for _, valueKind := range probeMeasurementKinds() {
			addMeasurement(iocontracts.CADGraphEntityPointProbe, valueKind, 1)
		}
	}
	for range records.Regions {
		for _, valueKind := range regionMeasurementKinds() {
			addMeasurement(iocontracts.CADGraphEntityRegion, valueKind, 1)
		}
	}
	for range records.CadQueryProfileAreas {
		addMeasurement(iocontracts.CADGraphEntityCadQueryProfile, iocontracts.MeasureArea, 1)
	}
	for _, effect := range records.Effects {
		if effect.VolumeChange != nil {
			addMeasurement(iocontracts.CADGraphEntityOperation, iocontracts.MeasureVolumeChange, 1)
		}
		if effect.BeforeStateID != nil {
			addMeasurement(iocontracts.CADGraphEntityOperation, iocontracts.MeasureTopologyChange, 1)
		}
	}
	// The stored pair residue is the kernel distance for a pair with a face or a
	// curved edge; the report's subject is the synthetic `pair` subject.
	addMeasurement(iocontracts.CADGraphEntityPair, iocontracts.MeasureDistance, int64(len(records.Pairs)))
	return nodes, relations, measurements
}

// relationReportIdentities returns every declared relation cell plus every
// identity the graph actually realizes, sorted. An undeclared realized identity
// is reported with its own row so it cannot hide behind a declared kind.
func relationReportIdentities(actual map[relationIdentity]int64, scope iocontracts.ImplementationScope) []relationIdentity {
	seen := map[relationIdentity]bool{}
	identities := make([]relationIdentity, 0, len(actual)+len(declaredRelationIdentitiesForScope(scope)))
	for _, identity := range declaredRelationIdentitiesForScope(scope) {
		if seen[identity] {
			continue
		}
		seen[identity] = true
		identities = append(identities, identity)
	}
	for identity := range actual {
		if seen[identity] {
			continue
		}
		seen[identity] = true
		identities = append(identities, identity)
	}
	sort.Slice(identities, func(left, right int) bool {
		if identities[left].RelationKind != identities[right].RelationKind {
			return identities[left].RelationKind < identities[right].RelationKind
		}
		if identities[left].Subject != identities[right].Subject {
			return identities[left].Subject < identities[right].Subject
		}
		return identities[left].Object < identities[right].Object
	})
	return identities
}

// measurementReportIdentities is relationReportIdentities for measurement cells.
func measurementReportIdentities(actual map[measurementIdentity]int64, scope iocontracts.ImplementationScope) []measurementIdentity {
	seen := map[measurementIdentity]bool{}
	identities := make([]measurementIdentity, 0, len(actual)+len(declaredMeasurementIdentitiesForScope(scope)))
	for _, identity := range declaredMeasurementIdentitiesForScope(scope) {
		if seen[identity] {
			continue
		}
		seen[identity] = true
		identities = append(identities, identity)
	}
	for identity := range actual {
		if seen[identity] {
			continue
		}
		seen[identity] = true
		identities = append(identities, identity)
	}
	sort.Slice(identities, func(left, right int) bool {
		if identities[left].Subject != identities[right].Subject {
			return identities[left].Subject < identities[right].Subject
		}
		return identities[left].MeasurementKind < identities[right].MeasurementKind
	})
	return identities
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
	// A solid state producing operation consumes the pending sketch on its
	// receiver chain, so the CadQuery profiles below it belong to that
	// operation. The CadQuery workplane search continues because the consuming
	// operation still builds in the CadQuery workplane the sketch was drawn on.
	pendingSketch := true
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
		if row.IsStateProducing {
			pendingSketch = false
		}
		if cadQueryProfileID, ok := cadQueryProfileByOp[row.OperationID]; ok && pendingSketch {
			result.cadQueryProfileIDs = append(result.cadQueryProfileIDs, cadQueryProfileID)
		}
		current = row.ReceiverVar
	}
	sort.Strings(result.cadQueryProfileIDs)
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
		iocontracts.MeasureCentroid,
		iocontracts.MeasureEdgeCount,
		iocontracts.MeasureVertexCount,
	}
}

func edgeMeasurementKinds() []iocontracts.MeasurementType {
	return []iocontracts.MeasurementType{
		iocontracts.MeasureLength,
		iocontracts.MeasureCentroid,
	}
}

// declaredRelationIdentities is the P0 relation cell table the builder enforces:
// every relation graph-completeness.md §4 declares at P0 whose endpoint kinds the
// P0 graph carries. The 15 must-extract relation cells are a subset; endpoint_of
// is declared but not must-extract.
func declaredRelationIdentities() []relationIdentity {
	return declaredRelationIdentitiesForScope(iocontracts.ScopeP0)
}

func declaredRelationIdentitiesForScope(scope iocontracts.ImplementationScope) []relationIdentity {
	operation := iocontracts.CADGraphEntityOperation
	feature := iocontracts.CADGraphEntityFeature
	identities := []relationIdentity{
		{RelationKind: iocontracts.RelBefore, Subject: operation, Object: operation},
		{RelationKind: iocontracts.RelAfter, Subject: operation, Object: operation},
		{RelationKind: iocontracts.RelCreates, Subject: operation, Object: feature},
		{RelationKind: iocontracts.RelCreates, Subject: operation, Object: iocontracts.CADGraphEntitySolidState},
		{RelationKind: iocontracts.RelUses, Subject: feature, Object: iocontracts.CADGraphEntityCadQueryProfile},
		{RelationKind: iocontracts.RelUses, Subject: feature, Object: iocontracts.CADGraphEntityCadQueryWorkplane},
		{RelationKind: iocontracts.RelDerivedFrom, Subject: iocontracts.CADGraphEntityCadQueryProfile, Object: iocontracts.CADGraphEntityCadQueryWorkplane},
		{RelationKind: iocontracts.RelHasFace, Subject: iocontracts.CADGraphEntitySolidState, Object: iocontracts.CADGraphEntityFace},
		{RelationKind: iocontracts.RelHasEdge, Subject: iocontracts.CADGraphEntityFace, Object: iocontracts.CADGraphEntityEdge},
		{RelationKind: iocontracts.RelHasVertex, Subject: iocontracts.CADGraphEntityEdge, Object: iocontracts.CADGraphEntityVertex},
		{RelationKind: iocontracts.RelAdjacentTo, Subject: iocontracts.CADGraphEntityFace, Object: iocontracts.CADGraphEntityFace},
		{RelationKind: iocontracts.RelHasPointProbe, Subject: iocontracts.CADGraphEntitySolidState, Object: iocontracts.CADGraphEntityPointProbe},
		{RelationKind: iocontracts.RelEndpointOf, Subject: iocontracts.CADGraphEntityEdgeEndpoint, Object: iocontracts.CADGraphEntityEdge},
		{RelationKind: iocontracts.RelAddsMaterial, Subject: feature, Object: iocontracts.CADGraphEntityRegion},
		{RelationKind: iocontracts.RelRemovesMaterial, Subject: feature, Object: iocontracts.CADGraphEntityRegion},
		{RelationKind: iocontracts.RelPartOf, Subject: iocontracts.CADGraphEntityRegion, Object: feature},
	}
	if scope == iocontracts.ScopeP1 || scope == iocontracts.ScopeP2 {
		cadQuerySelector := iocontracts.CADGraphEntityCadQuerySelectorResult
		for _, subject := range []iocontracts.CADGraphEntityType{
			iocontracts.CADGraphEntityFace,
			iocontracts.CADGraphEntityEdge,
			iocontracts.CADGraphEntityVertex,
		} {
			identities = append(identities, relationIdentity{
				RelationKind: iocontracts.RelSelectedBy,
				Subject:      subject,
				Object:       cadQuerySelector,
			})
		}
		identities = append(identities, relationIdentity{
			RelationKind: iocontracts.RelSelectedFrom,
			Subject:      cadQuerySelector,
			Object:       iocontracts.CADGraphEntitySolidState,
		})
	}
	return identities
}

// declaredMeasurementIdentities is the P0 measurement cell table in
// graph-completeness.md §5. It includes the stored `pair` distance residue.
func declaredMeasurementIdentities() []measurementIdentity {
	return declaredMeasurementIdentitiesForScope(iocontracts.ScopeP0)
}

func declaredMeasurementIdentitiesForScope(scope iocontracts.ImplementationScope) []measurementIdentity {
	identities := []measurementIdentity{}
	for _, valueKind := range solidStateMeasurementKinds() {
		identities = append(identities, measurementIdentity{Subject: iocontracts.CADGraphEntitySolidState, MeasurementKind: valueKind})
	}
	for _, valueKind := range faceMeasurementKinds() {
		identities = append(identities, measurementIdentity{Subject: iocontracts.CADGraphEntityFace, MeasurementKind: valueKind})
	}
	for _, valueKind := range edgeMeasurementKinds() {
		identities = append(identities, measurementIdentity{Subject: iocontracts.CADGraphEntityEdge, MeasurementKind: valueKind})
	}
	for _, valueKind := range probeMeasurementKinds() {
		identities = append(identities, measurementIdentity{Subject: iocontracts.CADGraphEntityPointProbe, MeasurementKind: valueKind})
	}
	for _, valueKind := range regionMeasurementKinds() {
		identities = append(identities, measurementIdentity{Subject: iocontracts.CADGraphEntityRegion, MeasurementKind: valueKind})
	}
	identities = append(identities,
		measurementIdentity{Subject: iocontracts.CADGraphEntityVertex, MeasurementKind: iocontracts.MeasureCentroid},
		measurementIdentity{Subject: iocontracts.CADGraphEntityOperation, MeasurementKind: iocontracts.MeasureVolumeChange},
		measurementIdentity{Subject: iocontracts.CADGraphEntityOperation, MeasurementKind: iocontracts.MeasureTopologyChange},
		measurementIdentity{Subject: iocontracts.CADGraphEntityCadQueryProfile, MeasurementKind: iocontracts.MeasureArea},
		measurementIdentity{Subject: iocontracts.CADGraphEntityPair, MeasurementKind: iocontracts.MeasureDistance},
	)
	if scope == iocontracts.ScopeP1 || scope == iocontracts.ScopeP2 {
		identities = append(identities, measurementIdentity{
			Subject:         iocontracts.CADGraphEntityCadQuerySelectorResult,
			MeasurementKind: iocontracts.MeasureSelectedCount,
		})
	}
	return identities
}
