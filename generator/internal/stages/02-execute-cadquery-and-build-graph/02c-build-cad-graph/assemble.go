package build_cad_graph

import (
	"fmt"
	"slices"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

type graph struct {
	Nodes               []iocontracts.CADGraphEntity
	Relations           []iocontracts.GraphRelation
	Measurements        []iocontracts.GraphMeasurement
	entityKeys          map[string]uuid.UUID
	entityTypes         map[string]iocontracts.CADGraphEntityType
	cadQueryProfileKeys map[string]uuid.UUID
	stateNodeIDs        map[string]uuid.UUID
	Identity            iocontracts.Sha256
	ArtifactSHA256      iocontracts.Sha256
}

type builder struct {
	graph
	programID           string
	programSHA256       string
	implementationScope iocontracts.ImplementationScope
	records             extraction
}

func assemble(records extraction, input Input) (graph, error) {
	identity, err := graphIdentity(records, input)
	if err != nil {
		return graph{}, err
	}
	b := &builder{
		graph: graph{
			entityKeys:          map[string]uuid.UUID{},
			entityTypes:         map[string]iocontracts.CADGraphEntityType{},
			cadQueryProfileKeys: map[string]uuid.UUID{},
			stateNodeIDs:        map[string]uuid.UUID{},
			Identity:            identity,
		},
		programID:           input.ProgramID,
		programSHA256:       input.ProgramSHA256,
		implementationScope: input.ImplementationScope,
		records:             records,
	}
	if err := b.programNode(); err != nil {
		return graph{}, err
	}
	if err := b.operationNodes(); err != nil {
		return graph{}, err
	}
	if err := b.astNodes(); err != nil {
		return graph{}, err
	}
	if err := b.stateNodes(); err != nil {
		return graph{}, err
	}
	if err := b.entityNodes(); err != nil {
		return graph{}, err
	}
	if err := b.endpointNodes(); err != nil {
		return graph{}, err
	}
	if err := b.regionNodes(); err != nil {
		return graph{}, err
	}
	if err := b.probeNodes(); err != nil {
		return graph{}, err
	}
	if err := b.cadQuerySelectorResultNodes(); err != nil {
		return graph{}, err
	}
	if err := b.provenanceRelations(); err != nil {
		return graph{}, err
	}
	if err := b.topologyRelations(); err != nil {
		return graph{}, err
	}
	if err := b.materialRelations(); err != nil {
		return graph{}, err
	}
	if err := b.stateMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.entityMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.operationMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.probeMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.pairMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.regionMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.cadQueryProfileAreaMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.cadQuerySelectorMeasurements(); err != nil {
		return graph{}, err
	}
	if err := b.finalize(); err != nil {
		return graph{}, err
	}
	return b.graph, nil
}

func graphIdentity(records extraction, input Input) (iocontracts.Sha256, error) {
	return GraphIdentity(IdentityInput{
		ProgramSHA256:                 input.ProgramSHA256,
		ASTExtractionResultSHA256:     derefString(records.Program.ASTExtractionResultSHA256),
		RuntimeExtractionResultSHA256: derefString(records.Runtime.RuntimeExtractionResultSHA256),
		TolerancePolicySHA256:         input.TolerancePolicySHA256,
		ScopeConstantsDigest:          input.ScopeConstantsDigest,
		ImplementationScope:           input.ImplementationScope,
		GraphBuilderVersion:           input.GraphBuilderVersion,
	})
}

func (b *builder) addEntity(entityType iocontracts.CADGraphEntityType, localID, label string, stateID, operationID *string, attributes iocontracts.CADGraphEntityAttributes) error {
	id, err := entityKey(b.programSHA256, entityType, localID)
	if err != nil {
		return err
	}
	if _, duplicate := b.entityTypes[localID]; duplicate {
		return fmt.Errorf("duplicate graph node local ID %q", localID)
	}
	b.entityKeys[localID] = id
	b.entityTypes[localID] = entityType
	if entityType == iocontracts.CADGraphEntityCadQueryProfile {
		b.cadQueryProfileKeys[localID] = id
	}
	b.Nodes = append(b.Nodes, iocontracts.CADGraphEntity{
		ProgramID:          b.programID,
		GraphSchemaVersion: GraphSchemaVersion,
		EntityKey:          id,
		EntityType:         entityType,
		LocalID:            localID,
		StateID:            stateID,
		OperationID:        operationID,
		Label:              label,
		Attributes:         attributes,
	})
	return nil
}

func (b *builder) addRelation(relationType iocontracts.RelationType, from, to uuid.UUID, rule string, refs []iocontracts.EvidenceRef) error {
	id, err := relationID(b.programSHA256, relationType, from, to)
	if err != nil {
		return err
	}
	b.Relations = append(b.Relations, iocontracts.GraphRelation{
		ProgramID:          b.programID,
		GraphSchemaVersion: GraphSchemaVersion,
		RelationID:         id,
		RelationType:       relationType,
		FromEntityKey:      from,
		ToEntityKey:        to,
		EvidenceKind:       iocontracts.EvidenceDerived,
		EvidenceRule:       rule,
		EvidenceRefs:       refs,
	})
	return nil
}

func (b *builder) addMeasurement(
	subject uuid.UUID,
	object *uuid.UUID,
	valueKind iocontracts.MeasurementType,
	value iocontracts.MeasurementValue,
	unit iocontracts.MeasurementUnit,
	rule string,
) error {
	id, err := measurementID(b.programSHA256, subject, object, valueKind)
	if err != nil {
		return err
	}
	b.Measurements = append(b.Measurements, iocontracts.GraphMeasurement{
		ProgramID:          b.programID,
		GraphSchemaVersion: GraphSchemaVersion,
		MeasurementID:      id,
		SubjectEntityKey:   subject,
		ObjectEntityKey:    object,
		MeasurementType:    valueKind,
		Value:              value,
		Unit:               unit,
		EvidenceKind:       iocontracts.EvidenceMeasured,
		EvidenceRule:       rule,
		EvidenceRefs:       []iocontracts.EvidenceRef{graphEntityRef(subject)},
	})
	return nil
}

func (b *builder) programNode() error {
	return b.addEntity(
		iocontracts.CADGraphEntityCadQueryScript,
		b.programID,
		b.programID,
		nil,
		nil,
		iocontracts.CADGraphEntityAttributes{CadQueryScript: &iocontracts.CadQueryScriptAttributes{
			ProgramSHA256:                 b.programSHA256,
			NormalizationVersion:          b.records.Program.NormalizationVersion,
			ExtractorVersion:              b.records.Program.ExtractorVersion,
			RuntimeExtractionResultSHA256: derefString(b.records.Runtime.RuntimeExtractionResultSHA256),
			GraphIdentitySHA256:           string(b.Identity),
		}},
	)
}

func (b *builder) operationNodes() error {
	operations := slices.Clone(b.records.Ops)
	slices.SortFunc(operations, func(left, right iocontracts.ASTOperationRow) int {
		if left.Order != right.Order {
			return int(left.Order - right.Order)
		}
		return compareStrings(left.OperationID, right.OperationID)
	})
	for _, operation := range operations {
		resultVar := operation.ResultVar
		if err := b.addEntity(
			iocontracts.CADGraphEntityOperation,
			operation.OperationID,
			operation.OperationID,
			nil,
			&operation.OperationID,
			iocontracts.CADGraphEntityAttributes{Operation: &iocontracts.OperationAttributes{
				OperationKind: operation.OperationKind,
				Method:        operation.Method,
				Order:         operation.Order,
				ProgramLine:   operation.ProgramLine,
				ResultVar:     &resultVar,
			}},
		); err != nil {
			return err
		}
		if operation.IsStateProducing {
			featureLocal := operation.OperationID + ":feature"
			if err := b.addEntity(
				iocontracts.CADGraphEntityFeature,
				featureLocal,
				featureLocal,
				nil,
				&operation.OperationID,
				iocontracts.CADGraphEntityAttributes{Feature: &iocontracts.FeatureAttributes{
					FeatureKind: derefString(operation.FeatureKind),
				}},
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *builder) astNodes() error {
	for _, ap := range b.records.CadQueryWorkplanes {
		cadQueryWorkplaneID := ap.CadQueryWorkplaneID
		if err := b.addEntity(
			iocontracts.CADGraphEntityCadQueryWorkplane,
			cadQueryWorkplaneID,
			cadQueryWorkplaneID,
			nil,
			&ap.OperationID,
			iocontracts.CADGraphEntityAttributes{CadQueryWorkplane: &iocontracts.CadQueryWorkplaneAttributes{
				CadQueryWorkplaneKind: ap.CadQueryWorkplaneKind,
				NamedPlane:            ap.NamedPlane,
			}},
		); err != nil {
			return err
		}
	}
	areasByCadQueryProfile := map[string]iocontracts.RuntimeProfileAreaRow{}
	for _, area := range b.records.CadQueryProfileAreas {
		areasByCadQueryProfile[area.CadQueryProfileID] = area
	}
	for _, cadQueryProfile := range b.records.Profiles {
		_, hasArea := areasByCadQueryProfile[cadQueryProfile.CadQueryProfileID]
		if cadQueryProfile.IsClosed && !hasArea {
			return fmt.Errorf("CadQuery profile %q has no runtime area row", cadQueryProfile.CadQueryProfileID)
		}
		if !cadQueryProfile.IsClosed && hasArea {
			return fmt.Errorf("open CadQuery profile %q has an area row", cadQueryProfile.CadQueryProfileID)
		}
		cadQueryProfileID := cadQueryProfile.CadQueryProfileID
		if err := b.addEntity(
			iocontracts.CADGraphEntityCadQueryProfile,
			cadQueryProfileID,
			cadQueryProfileID,
			nil,
			&cadQueryProfile.OperationID,
			iocontracts.CADGraphEntityAttributes{CadQueryProfile: &iocontracts.CadQueryProfileAttributes{
				CadQueryProfileKind: cadQueryProfile.CadQueryProfileKind,
				IsClosed:            cadQueryProfile.IsClosed,
			}},
		); err != nil {
			return err
		}
		if cadQueryProfile.CadQueryWorkplaneID == nil {
			continue
		}
		cadQueryWorkplaneEntity, err := requireNode(b.entityKeys, *cadQueryProfile.CadQueryWorkplaneID)
		if err != nil {
			return err
		}
		if err := b.addRelation(
			iocontracts.RelDerivedFrom,
			b.cadQueryProfileKeys[cadQueryProfileID],
			cadQueryWorkplaneEntity,
			"profile_derived_from_workplane",
			[]iocontracts.EvidenceRef{operationRef(cadQueryProfile.OperationID)},
		); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) stateNodes() error {
	states := orderedStates(b.records.States)
	for index, state := range states {
		stateID := state.StateID
		operationID := state.OperationID
		attributes := &iocontracts.SolidStateAttributes{
			SequenceIndex: int64(index),
			IsFinal:       index == len(states)-1,
			IsSolid:       state.IsSolid,
		}
		if state.ShapeHash != "" {
			shapeHash := state.ShapeHash
			attributes.ShapeHash = &shapeHash
		}
		if err := b.addEntity(
			iocontracts.CADGraphEntitySolidState,
			stateID,
			stateID,
			&stateID,
			&operationID,
			iocontracts.CADGraphEntityAttributes{SolidState: attributes},
		); err != nil {
			return err
		}
		b.stateNodeIDs[stateID] = b.entityKeys[stateID]
		featureLocal := operationID + ":feature"
		featureNode, err := requireNode(b.entityKeys, featureLocal)
		if err != nil {
			return err
		}
		if err := b.addRelation(
			iocontracts.RelCreates,
			b.entityKeys[operationID],
			featureNode,
			"operation_creates_feature",
			[]iocontracts.EvidenceRef{operationRef(operationID)},
		); err != nil {
			return err
		}
		if err := b.addRelation(
			iocontracts.RelCreates,
			b.entityKeys[operationID],
			b.entityKeys[stateID],
			"operation_creates_solid_state",
			[]iocontracts.EvidenceRef{operationRef(operationID)},
		); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) entityNodes() error {
	stateByID := make(map[string]iocontracts.RuntimeStateRow, len(b.records.States))
	for _, state := range b.records.States {
		stateByID[state.StateID] = state
	}
	for _, entity := range b.records.Entities {
		state, ok := stateByID[entity.StateID]
		if !ok {
			return fmt.Errorf(
				"entity %q has no runtime state %q",
				entity.EntityKey,
				entity.StateID,
			)
		}
		entityType, attributes, err := entityNode(entity, state)
		if err != nil {
			return err
		}
		stateID := entity.StateID
		entityKey := entity.EntityKey
		if err := b.addEntity(entityType, entityKey, entityKey, &stateID, nil, attributes); err != nil {
			return err
		}
	}
	for _, entity := range b.records.Entities {
		if entity.EntityCategory != "face" {
			continue
		}
		stateNode, err := b.stateNode(entity.StateID)
		if err != nil {
			return err
		}
		if err := b.addRelation(
			iocontracts.RelHasFace,
			stateNode,
			b.entityKeys[entity.EntityKey],
			"state_has_face",
			[]iocontracts.EvidenceRef{graphEntityRef(b.entityKeys[entity.EntityKey])},
		); err != nil {
			return err
		}
	}
	return nil
}

func entityNode(entity iocontracts.RuntimeEntityRow, state iocontracts.RuntimeStateRow) (iocontracts.CADGraphEntityType, iocontracts.CADGraphEntityAttributes, error) {
	switch entity.EntityCategory {
	case "face":
		position := facePositions(entity, state)
		return iocontracts.CADGraphEntityFace, iocontracts.CADGraphEntityAttributes{Face: &iocontracts.FaceAttributes{
			FingerprintSHA256: entity.FingerprintSHA256,
			FaceSurfaceKind:   iocontracts.FaceSurfaceKind(derefString(entity.FaceSurfaceKind)),
			OutwardNormal:     entity.Fingerprint.Normal,
			Position:          position,
		}}, nil
	case "edge":
		return iocontracts.CADGraphEntityEdge, iocontracts.CADGraphEntityAttributes{Edge: &iocontracts.EdgeAttributes{
			FingerprintSHA256: entity.FingerprintSHA256,
			EdgeCurveKind:     iocontracts.EdgeCurveKind(derefString(entity.EdgeCurveKind)),
			IsClosed:          entity.IsClosed != nil && *entity.IsClosed,
		}}, nil
	case "vertex":
		return iocontracts.CADGraphEntityVertex, iocontracts.CADGraphEntityAttributes{Vertex: &iocontracts.VertexAttributes{
			FingerprintSHA256: entity.FingerprintSHA256,
		}}, nil
	default:
		return "", iocontracts.CADGraphEntityAttributes{}, fmt.Errorf("unknown entity category %q", entity.EntityCategory)
	}
}

// facePositions returns every axis-aligned bounding-box extreme plane of the
// solid state that the face lies in. A face lies in a plane only when every one
// of its points shares that coordinate, so its own bounding box must have zero
// extent on the axis and sit on the state's extreme. A side face that merely
// reaches the top does not lie in the top plane and gets no max_z.
func facePositions(entity iocontracts.RuntimeEntityRow, state iocontracts.RuntimeStateRow) []iocontracts.FramePosition {
	if entity.Fingerprint.BBox == nil {
		return nil
	}
	box := *entity.Fingerprint.BBox
	positions := make([]iocontracts.FramePosition, 0, 6)
	atMinimum, atMaximum := facePositionAt(box.Min.X, box.Max.X, state.BBoxMin.X, state.BBoxMax.X)
	if atMinimum {
		positions = append(positions, iocontracts.PositionMinX)
	}
	if atMaximum {
		positions = append(positions, iocontracts.PositionMaxX)
	}
	atMinimum, atMaximum = facePositionAt(box.Min.Y, box.Max.Y, state.BBoxMin.Y, state.BBoxMax.Y)
	if atMinimum {
		positions = append(positions, iocontracts.PositionMinY)
	}
	if atMaximum {
		positions = append(positions, iocontracts.PositionMaxY)
	}
	atMinimum, atMaximum = facePositionAt(box.Min.Z, box.Max.Z, state.BBoxMin.Z, state.BBoxMax.Z)
	if atMinimum {
		positions = append(positions, iocontracts.PositionMinZ)
	}
	if atMaximum {
		positions = append(positions, iocontracts.PositionMaxZ)
	}
	return positions
}

// facePositionAt reports whether a face with the given extent on one axis lies
// in the state's minimum or maximum plane on that axis. Zero extent means every
// point of the face shares the coordinate; a face spanning the axis lies in
// neither plane.
func facePositionAt(faceMinimum, faceMaximum, stateMinimum, stateMaximum float64) (bool, bool) {
	if !roughlyEqual(faceMinimum, faceMaximum) {
		return false, false
	}
	return roughlyEqual(faceMinimum, stateMinimum), roughlyEqual(faceMinimum, stateMaximum)
}

func roughlyEqual(left, right float64) bool {
	difference := left - right
	if difference < 0 {
		difference = -difference
	}
	return difference <= 1e-9
}

func (b *builder) endpointNodes() error {
	for _, entity := range b.records.Entities {
		if entity.EntityCategory != "edge" {
			continue
		}
		for _, end := range []iocontracts.EdgeEnd{iocontracts.EdgeEndStart, iocontracts.EdgeEndEnd} {
			localID := entity.EntityKey + ":" + string(end)
			if err := b.addEntity(
				iocontracts.CADGraphEntityEdgeEndpoint,
				localID,
				localID,
				nil,
				nil,
				iocontracts.CADGraphEntityAttributes{EdgeEndpoint: &iocontracts.EdgeEndpointAttributes{End: end}},
			); err != nil {
				return err
			}
			if err := b.addRelation(
				iocontracts.RelEndpointOf,
				b.entityKeys[localID],
				b.entityKeys[entity.EntityKey],
				"edge_endpoint_of_edge",
				[]iocontracts.EvidenceRef{graphEntityRef(b.entityKeys[entity.EntityKey])},
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// cadQuerySelectorResultNodes emits the P1 CadQuery selector result entities. A P0
// graph carries none (DS-REQ-40); a P1 graph emits one result per evaluated
// CadQuery selector result, its selected entity links, the state it was selected from, and its
// selected count.
func (b *builder) cadQuerySelectorResultNodes() error {
	if b.implementationScope != iocontracts.ScopeP1 && b.implementationScope != iocontracts.ScopeP2 {
		return nil
	}
	astSelectorByID := map[string]iocontracts.ASTSelectorRow{}
	for _, cadQuerySelector := range b.records.Selectors {
		astSelectorByID[cadQuerySelector.CadQuerySelectorID] = cadQuerySelector
	}
	for _, cadQuerySelector := range b.records.RuntimeSelectors {
		stateNode, err := b.stateNode(cadQuerySelector.StateID)
		if err != nil {
			return err
		}
		attributes := iocontracts.CadQuerySelectorResultAttributes{
			CadQuerySelectorID:   cadQuerySelector.CadQuerySelectorID,
			CadQuerySelectorKind: iocontracts.CadQuerySelectorImplicit,
			ProgramLine:          cadQuerySelector.TextSpan.StartLine,
		}
		if astSelector, ok := astSelectorByID[cadQuerySelector.CadQuerySelectorID]; ok {
			attributes.CadQuerySelectorKind = astSelector.CadQuerySelectorKind
			attributes.CadQuerySelectorExpression = astSelector.CadQuerySelectorExpression
			if attributes.ProgramLine == 0 {
				attributes.ProgramLine = astSelector.TextSpan.StartLine
			}
		}
		stateID := cadQuerySelector.StateID
		if err := b.addEntity(
			iocontracts.CADGraphEntityCadQuerySelectorResult,
			cadQuerySelector.CadQuerySelectorResultID,
			cadQuerySelector.CadQuerySelectorResultID,
			&stateID,
			nil,
			iocontracts.CADGraphEntityAttributes{CadQuerySelectorResult: &attributes},
		); err != nil {
			return err
		}
		cadQuerySelectorNode := b.entityKeys[cadQuerySelector.CadQuerySelectorResultID]
		if err := b.addRelation(
			iocontracts.RelSelectedFrom,
			cadQuerySelectorNode,
			stateNode,
			"selector_result_from_state",
			[]iocontracts.EvidenceRef{graphEntityRef(cadQuerySelectorNode)},
		); err != nil {
			return err
		}
		for _, selected := range cadQuerySelector.SelectedEntityIDs {
			selectedNode, ok := b.entityKeys[selected]
			if !ok {
				return fmt.Errorf("selected entity %q has no CAD graph entity", selected)
			}
			if err := b.addRelation(
				iocontracts.RelSelectedBy,
				selectedNode,
				cadQuerySelectorNode,
				"entity_selected_by_selector",
				[]iocontracts.EvidenceRef{graphEntityRef(cadQuerySelectorNode)},
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *builder) regionNodes() error {
	regionByOperation := map[string]iocontracts.RuntimeRegionRow{}
	for _, region := range b.records.Regions {
		regionByOperation[region.OperationID] = region
	}
	effectByOperation := map[string]iocontracts.RuntimeEffectRow{}
	for _, effect := range b.records.Effects {
		effectByOperation[effect.OperationID] = effect
	}
	finalChain, err := finalStateChain(b.records.States, b.records.Effects)
	if err != nil {
		return err
	}
	for _, operation := range b.records.Ops {
		if !operation.IsStateProducing {
			continue
		}
		effect, hasEffect := effectByOperation[operation.OperationID]
		if !hasEffect {
			return fmt.Errorf("operation %q has no runtime effect row", operation.OperationID)
		}
		hasChange, err := hasMaterialChange(effect)
		if err != nil {
			return err
		}
		region, hasRow := regionByOperation[operation.OperationID]
		if !hasChange {
			if hasRow {
				return fmt.Errorf("volume-neutral operation %q has a runtime region row", operation.OperationID)
			}
			continue
		}
		if !hasRow {
			return fmt.Errorf("operation %q has a material change but no runtime region row", operation.OperationID)
		}
		sign := iocontracts.RegionSign(region.RegionSign)
		if effect.BeforeStateID == nil && sign != iocontracts.RegionAdded {
			return fmt.Errorf("first-state operation %q has a %q region, want added", operation.OperationID, sign)
		}
		localID := operation.OperationID + ":region"
		if err := b.addEntity(
			iocontracts.CADGraphEntityRegion,
			localID,
			localID,
			nil,
			&operation.OperationID,
			iocontracts.CADGraphEntityAttributes{Region: &iocontracts.RegionAttributes{
				RegionSign:   sign,
				InFinalChain: finalChain[region.AfterStateID],
			}},
		); err != nil {
			return err
		}
	}
	return nil
}

// finalStateChain returns the final state and every state it was computed from,
// following each effect's before state. A tool body's after state is not on this
// chain, so its region is not a candidate (DS-REQ-47).
func finalStateChain(states []iocontracts.RuntimeStateRow, effects []iocontracts.RuntimeEffectRow) (map[string]bool, error) {
	final, ok := finalState(states)
	if !ok {
		return nil, fmt.Errorf("runtime has no solid state")
	}
	beforeByAfter := make(map[string]string, len(effects))
	for _, effect := range effects {
		if effect.BeforeStateID == nil {
			continue
		}
		beforeByAfter[effect.AfterStateID] = *effect.BeforeStateID
	}
	chain := map[string]bool{}
	for state := final.StateID; state != ""; {
		if chain[state] {
			return nil, fmt.Errorf("runtime effect chain repeats state %q", state)
		}
		chain[state] = true
		state = beforeByAfter[state]
	}
	return chain, nil
}

// probeNodes creates one point_probe entity per runtime point probe, the
// has_point_probe relation from its solid state, and the probe point and
// distance measurements (graph-construction.md step 8).
func (b *builder) probeNodes() error {
	operationByState := map[string]string{}
	for _, state := range b.records.States {
		operationByState[state.StateID] = state.OperationID
	}
	for _, probe := range b.records.Probes {
		operationID, ok := operationByState[probe.StateID]
		if !ok {
			return fmt.Errorf("point probe %q has no runtime state %q", probe.ProbeID, probe.StateID)
		}
		stateID := probe.StateID
		attributes := &iocontracts.PointProbeAttributes{
			ProbeIndex: int(probe.ProbeIndex),
			IsInside:   probe.IsInside,
			Classifier: iocontracts.ProbeClassifier(probe.Classifier),
			Margin:     probe.Margin,
		}
		if err := b.addEntity(
			iocontracts.CADGraphEntityPointProbe,
			probe.ProbeID,
			probe.ProbeID,
			&stateID,
			&operationID,
			iocontracts.CADGraphEntityAttributes{PointProbe: attributes},
		); err != nil {
			return err
		}
		stateNode, err := b.stateNode(probe.StateID)
		if err != nil {
			return err
		}
		if err := b.addRelation(
			iocontracts.RelHasPointProbe,
			stateNode,
			b.entityKeys[probe.ProbeID],
			"state_has_point_probe",
			[]iocontracts.EvidenceRef{graphEntityRef(b.entityKeys[probe.ProbeID])},
		); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) provenanceRelations() error {
	operations := slices.Clone(b.records.Ops)
	slices.SortFunc(operations, func(left, right iocontracts.ASTOperationRow) int {
		return int(left.Order - right.Order)
	})
	for index := 1; index < len(operations); index++ {
		previous := b.entityKeys[operations[index-1].OperationID]
		current := b.entityKeys[operations[index].OperationID]
		if err := b.addRelation(iocontracts.RelBefore, previous, current, "operation_order", nil); err != nil {
			return err
		}
		if err := b.addRelation(iocontracts.RelAfter, current, previous, "operation_order", nil); err != nil {
			return err
		}
	}
	for _, operation := range b.records.Ops {
		if !operation.IsStateProducing {
			continue
		}
		cadQueryWorkplaneID, cadQueryProfileIDs := b.operationChain(operation)
		featureNode, err := requireNode(b.entityKeys, operation.OperationID+":feature")
		if err != nil {
			return err
		}
		if cadQueryWorkplaneID != "" {
			cadQueryWorkplaneEntity, err := requireNode(b.entityKeys, cadQueryWorkplaneID)
			if err != nil {
				return err
			}
			if err := b.addRelation(
				iocontracts.RelUses,
				featureNode,
				cadQueryWorkplaneEntity,
				"feature_uses_workplane",
				[]iocontracts.EvidenceRef{operationRef(operation.OperationID)},
			); err != nil {
				return err
			}
		}
		for _, cadQueryProfileID := range cadQueryProfileIDs {
			cadQueryProfileEntity, err := requireNode(b.cadQueryProfileKeys, cadQueryProfileID)
			if err != nil {
				return err
			}
			if err := b.addRelation(
				iocontracts.RelUses,
				featureNode,
				cadQueryProfileEntity,
				"feature_uses_profile",
				[]iocontracts.EvidenceRef{operationRef(operation.OperationID)},
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// operationChain walks a solid state producing operation's receiver chain to find
// the cadQueryWorkplane and cadQueryProfile records it reads.
func (b *builder) operationChain(operation iocontracts.ASTOperationRow) (string, []string) {
	byVar := map[string]iocontracts.ASTOperationRow{}
	cadQueryWorkplaneByOp := map[string]string{}
	for _, row := range b.records.Ops {
		byVar[row.ResultVar] = row
	}
	for _, row := range b.records.CadQueryWorkplanes {
		cadQueryWorkplaneByOp[row.OperationID] = row.CadQueryWorkplaneID
	}
	cadQueryProfileByOp := map[string]string{}
	for _, row := range b.records.Profiles {
		cadQueryProfileByOp[row.OperationID] = row.CadQueryProfileID
	}
	cadQueryWorkplaneID := ""
	var cadQueryProfileIDs []string
	seen := map[string]bool{}
	current := operation.ReceiverVar
	for current != nil && !seen[*current] {
		name := *current
		seen[name] = true
		row, ok := byVar[name]
		if !ok {
			break
		}
		if cadQueryWorkplaneID == "" {
			cadQueryWorkplaneID = cadQueryWorkplaneByOp[row.OperationID]
		}
		if cadQueryProfileID, ok := cadQueryProfileByOp[row.OperationID]; ok {
			cadQueryProfileIDs = append(cadQueryProfileIDs, cadQueryProfileID)
		}
		current = row.ReceiverVar
	}
	sort.Strings(cadQueryProfileIDs)
	return cadQueryWorkplaneID, cadQueryProfileIDs
}

func (b *builder) topologyRelations() error {
	for _, relation := range b.records.Topology {
		from, ok := b.entityKeys[relation.FromEntityKey]
		if !ok {
			return fmt.Errorf("topology from entity %q has no node", relation.FromEntityKey)
		}
		to, ok := b.entityKeys[relation.ToEntityKey]
		if !ok {
			return fmt.Errorf("topology to entity %q has no node", relation.ToEntityKey)
		}
		switch relation.RelationKind {
		case "face_has_edge":
			if err := b.addRelation(iocontracts.RelHasEdge, from, to, "face_has_edge", nil); err != nil {
				return err
			}
		case "edge_has_vertex":
			if err := b.addRelation(iocontracts.RelHasVertex, from, to, "edge_has_vertex", nil); err != nil {
				return err
			}
		case "face_adjacent_to_face":
			if err := b.addRelation(iocontracts.RelAdjacentTo, from, to, "face_adjacent_to_face", nil); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown topology relation %q", relation.RelationKind)
		}
	}
	return nil
}

func (b *builder) materialRelations() error {
	regionByOperation := map[string]iocontracts.RuntimeRegionRow{}
	for _, region := range b.records.Regions {
		regionByOperation[region.OperationID] = region
	}
	for _, operation := range b.records.Ops {
		if !operation.IsStateProducing {
			continue
		}
		region, hasRegion := regionByOperation[operation.OperationID]
		if !hasRegion {
			continue
		}
		featureNode, err := requireNode(b.entityKeys, operation.OperationID+":feature")
		if err != nil {
			return err
		}
		regionNode, err := requireNode(b.entityKeys, operation.OperationID+":region")
		if err != nil {
			return err
		}
		relation := iocontracts.RelAddsMaterial
		if iocontracts.RegionSign(region.RegionSign) == iocontracts.RegionRemoved {
			relation = iocontracts.RelRemovesMaterial
		}
		if err := b.addRelation(
			relation,
			featureNode,
			regionNode,
			"feature_material_change",
			[]iocontracts.EvidenceRef{operationRef(operation.OperationID)},
		); err != nil {
			return err
		}
		if err := b.addRelation(
			iocontracts.RelPartOf,
			regionNode,
			featureNode,
			"region_part_of_feature",
			[]iocontracts.EvidenceRef{operationRef(operation.OperationID)},
		); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) stateNode(stateID string) (uuid.UUID, error) {
	id, ok := b.stateNodeIDs[stateID]
	if !ok {
		return uuid.Nil, fmt.Errorf("state %q has no graph node", stateID)
	}
	return id, nil
}

func (b *builder) finalize() error {
	sortGraphRows(b.Nodes, b.Relations, b.Measurements)
	b.ArtifactSHA256 = ArtifactSHA256(b.Nodes, b.Relations, b.Measurements)
	return nil
}

func compareStrings(left, right string) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
