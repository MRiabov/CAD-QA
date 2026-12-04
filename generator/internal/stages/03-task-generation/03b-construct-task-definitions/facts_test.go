package construct_task_definitions

import (
	"fmt"
	"sort"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// syntheticFace is one face the synthetic graph carries.
type syntheticFace struct {
	area            float64
	edgeCount       *int64
	vertexCount     *int64
	faceSurfaceKind iocontracts.FaceSurfaceKind
	positions       []iocontracts.FramePosition
}

// syntheticGraph builds a graph view with one final solid state and the given
// faces, so a fact-vocabulary test needs no CadQuery run.
func syntheticGraph(t *testing.T, faces []syntheticFace) (*graphView, []uuid.UUID) {
	t.Helper()
	programID := "cadqaprog:synthetic"
	stateID := "state-final"
	state := iocontracts.CADGraphEntity{
		ProgramID:          programID,
		GraphSchemaVersion: "cadqa-graph-v5",
		EntityKey:          uuid.New(),
		EntityType:         iocontracts.CADGraphEntitySolidState,
		LocalID:            stateID,
		StateID:            &stateID,
		Label:              stateID,
		Attributes: iocontracts.CADGraphEntityAttributes{SolidState: &iocontracts.SolidStateAttributes{
			SequenceIndex: 0,
			IsFinal:       true,
			IsSolid:       true,
		}},
	}
	graph := &graphView{
		programID:     programID,
		programSHA256: "synthetic-program",
		identity:      "synthetic-graph",
		runtimeHash:   "synthetic-runtime",
		schemaVersion: "cadqa-graph-v5",
		finalState:    state,
		nodes:         map[uuid.UUID]iocontracts.CADGraphEntity{state.EntityKey: state},
		byEntityType:  map[iocontracts.CADGraphEntityType][]uuid.UUID{iocontracts.CADGraphEntitySolidState: {state.EntityKey}},
		forward:       map[relationKey][]uuid.UUID{},
		reverse:       map[relationKey][]uuid.UUID{},
		measurements:  map[measurementKey]iocontracts.GraphMeasurement{},
		series:        map[seriesKey]*float64{},
	}
	keys := make([]uuid.UUID, 0, len(faces))
	for index, face := range faces {
		key := uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("%s|face|%d|%+v", programID, index, face)))
		entity := iocontracts.CADGraphEntity{
			ProgramID:          programID,
			GraphSchemaVersion: "cadqa-graph-v5",
			EntityKey:          key,
			EntityType:         iocontracts.CADGraphEntityFace,
			LocalID:            key.String(),
			StateID:            &stateID,
			Label:              key.String(),
			Attributes: iocontracts.CADGraphEntityAttributes{Face: &iocontracts.FaceAttributes{
				FaceSurfaceKind: face.faceSurfaceKind,
				Position:        face.positions,
			}},
		}
		graph.nodes[key] = entity
		graph.byEntityType[iocontracts.CADGraphEntityFace] = append(graph.byEntityType[iocontracts.CADGraphEntityFace], key)
		value := face.area
		graph.measurements[measurementKey{subject: key, measurementKind: iocontracts.MeasureArea}] = iocontracts.GraphMeasurement{
			ProgramID:        programID,
			MeasurementID:    uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("%s|measure|%d", programID, index))),
			SubjectEntityKey: key,
			MeasurementType:  iocontracts.MeasureArea,
			Value:            iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueScalar, Scalar: &value},
			Unit:             iocontracts.UnitSquareMillimetre,
		}
		keys = append(keys, key)
		if face.edgeCount != nil {
			addIntegerMeasurement(graph, key, iocontracts.MeasureEdgeCount, *face.edgeCount)
		}
		if face.vertexCount != nil {
			addIntegerMeasurement(graph, key, iocontracts.MeasureVertexCount, *face.vertexCount)
		}
	}
	volume := 1000.0
	graph.measurements[measurementKey{subject: state.EntityKey, measurementKind: iocontracts.MeasureVolume}] = iocontracts.GraphMeasurement{
		ProgramID:        programID,
		MeasurementID:    uuid.New(),
		SubjectEntityKey: state.EntityKey,
		MeasurementType:  iocontracts.MeasureVolume,
		Value:            iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueScalar, Scalar: &volume},
		Unit:             iocontracts.UnitCubicMillimetre,
	}
	return graph, keys
}

// addIntegerMeasurement stores one count reading on a synthetic entity.
func addIntegerMeasurement(graph *graphView, subject uuid.UUID, measurementType iocontracts.MeasurementType, value int64) {
	graph.measurements[measurementKey{subject: subject, measurementKind: measurementType}] = iocontracts.GraphMeasurement{
		ProgramID:        graph.programID,
		MeasurementID:    uuid.New(),
		SubjectEntityKey: subject,
		MeasurementType:  measurementType,
		Value:            iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueInteger, Integer: &value},
		Unit:             iocontracts.UnitUnitless,
	}
}

// countMeasurements are the stored count readings. A count is an answer
// meaning, not a task clue (DS-REQ-45).
func countMeasurements() []string {
	return []string{measurementFaceCount, measurementEdgeCount, measurementVertexCount}
}

func TestCountsAreNotTaskClues(t *testing.T) {
	four, five := int64(4), int64(5)
	graph, keys := syntheticGraph(t, []syntheticFace{
		{area: 50, edgeCount: &four, vertexCount: &four, faceSurfaceKind: iocontracts.FaceSurfaceCylinder},
		{area: 100, edgeCount: &five, vertexCount: &five, faceSurfaceKind: iocontracts.FaceSurfaceCone},
	})
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	counts := countMeasurements()
	for _, category := range []iocontracts.TargetCategory{
		iocontracts.TargetSolidState, iocontracts.TargetFace, iocontracts.TargetEdge,
		iocontracts.TargetVertex, iocontracts.TargetRegion, iocontracts.TargetOperation,
	} {
		for _, name := range acceptedMeasurementNames(category) {
			for _, count := range counts {
				if name == count {
					t.Fatalf("acceptedMeasurementNames(%q) still offers the count %q as a clue", category, name)
				}
			}
		}
	}
	specs, err := factSpecs(graph, projected)
	if err != nil {
		t.Fatalf("fact specs: %v", err)
	}
	for _, spec := range specs {
		if spec.check.Property != nil && isCountName(spec.check.Property.Measurement, counts) {
			t.Fatalf("a count property fact was emitted: %#v", spec.check.Property)
		}
		if spec.check.Relation != nil && spec.check.Relation.Object.Predicate != nil &&
			isCountName(spec.check.Relation.Object.Predicate.Measurement, counts) {
			t.Fatalf("a count reference fact was emitted: %#v", spec.check.Relation.Object.Predicate)
		}
	}
	for _, set := range graph.measuredObjectSets(iocontracts.TargetFace, keys, "") {
		if set.predicate != nil && isCountName(set.predicate.Measurement, counts) {
			t.Fatalf("a count reference set was emitted: %#v", set.predicate)
		}
	}
}

func isCountName(name string, counts []string) bool {
	for _, count := range counts {
		if name == count {
			return true
		}
	}
	return false
}

func TestMeasurementFactsUseMarginSafeMidpoints(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
		{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMaxX}},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfaceCylinder, positions: []iocontracts.FramePosition{iocontracts.PositionMaxZ}},
	})
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if projected.size() != 3 {
		t.Fatalf("projection holds %d candidates, want 3", projected.size())
	}
	specs, err := factSpecs(graph, projected)
	if err != nil {
		t.Fatalf("fact specs: %v", err)
	}
	thresholds := map[string]string{}
	for _, spec := range specs {
		if spec.check.Property == nil || spec.check.Property.Comparator == comparatorBetween {
			continue
		}
		thresholds[spec.check.Property.Comparator+":"+*spec.check.Property.Threshold] = spec.check.Property.Measurement
	}
	for _, want := range []string{"lt:75", "gt:75", "lt:150", "gt:150"} {
		if _, ok := thresholds[want]; !ok {
			t.Fatalf("missing the %s threshold fact, got %v", want, thresholds)
		}
	}

	witness := 0 // the 50 mm2 face; rows are ordered by stable hash
	factSet, err := evaluatedFactSet(graph, projected, specs)
	if err != nil {
		t.Fatalf("evaluated fact set: %v", err)
	}
	facts := factsTrueOf(factSet, witness, testConstructionLimits.Facts)
	if len(facts) == 0 {
		t.Fatalf("no facts are true of the witness")
	}
	previous := 0
	for _, fact := range facts {
		count := fact.extension.count()
		if count < previous {
			t.Fatalf("facts are not ordered by extension size ascending")
		}
		previous = count
		if fact.extend == nil && !fact.extension.has(witness) {
			t.Fatalf("a fact that is not true of the witness was kept")
		}
		if fact.extension.empty() || fact.extension.equal(projected.all()) {
			t.Fatalf("a fact that does not narrow was kept")
		}
		ok, margin, err := satisfiesMargin(graph, projected, fact.fact.check, nil)
		if err != nil {
			t.Fatalf("margin: %v", err)
		}
		if !ok {
			t.Fatalf("a fact is decided by %g relative, below the clear-case margin", margin)
		}
	}
}

func TestCategoricalFactsNameOneCondition(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfaceCylinder, positions: []iocontracts.FramePosition{iocontracts.PositionMaxZ}},
	})
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	specs, err := factSpecs(graph, projected)
	if err != nil {
		t.Fatalf("fact specs: %v", err)
	}
	conditions := map[string]int{}
	for _, spec := range specs {
		if spec.check.Categorical == nil {
			continue
		}
		conditions[spec.check.Categorical.Feature]++
	}
	if conditions[featureFaceSurfaceKind] != 2 || conditions[featurePosition] != 2 {
		t.Fatalf("categorical facts = %v, want one per surface kind and one per position", conditions)
	}
}

func TestCensusReportsMeasuredStepBounds(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfaceCylinder},
	})
	census := deriveCensus(graph)
	if !censusSupports(census, iocontracts.TargetFace, iocontracts.AnswerArea, 3) {
		t.Fatalf("three distinct face areas do not support a three-step area task")
	}
	if !censusSupports(census, iocontracts.TargetFace, iocontracts.AnswerArea, 9) {
		t.Fatalf("three distinct face areas do not support the nine-step bound: two necessary clues, each reading a named set, plus the answer step")
	}
	if censusSupports(census, iocontracts.TargetFace, iocontracts.AnswerArea, 10) {
		t.Fatalf("three distinct face areas support a ten-step area task above the necessary-clue bound")
	}
	if !censusSupports(census, iocontracts.TargetSolidState, iocontracts.AnswerVolume, 1) {
		t.Fatalf("a solid state with one volume does not support a one-step volume task")
	}
	if census.EntityCounts[iocontracts.TargetFace] != 3 {
		t.Fatalf("entity_counts[face] = %d, want 3", census.EntityCounts[iocontracts.TargetFace])
	}
	categoryNames := make([]string, 0, len(census.TargetCategories))
	for _, category := range census.TargetCategories {
		categoryNames = append(categoryNames, string(category))
	}
	sort.Strings(categoryNames)
	if len(categoryNames) != 2 || categoryNames[0] != string(iocontracts.TargetFace) || categoryNames[1] != string(iocontracts.TargetSolidState) {
		t.Fatalf("target categories = %v, want face and solid_state (the graph has no edge)", categoryNames)
	}
}

// TestNonNarrowingClueIsRejected pins the rule that a chain is never padded: a
// clue that does not narrow its position is rejected by name, not dropped
// silently.
func TestNonNarrowingClueIsRejected(t *testing.T) {
	graph, keys := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
		{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMaxX}},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfaceCylinder, positions: []iocontracts.FramePosition{iocontracts.PositionMaxZ}},
	})
	_ = keys
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                "cadqaprog:synthetic",
		ProgramSHA256:            "synthetic-program",
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1}, 1, 0, testConstructionLimits)

	threshold := "150"
	wide := iocontracts.TaskClue{
		ClueID: "clue-1", Order: 1, ClueType: iocontracts.ClueProperty, Subject: targetSubject(),
		Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{Measurement: measurementArea, Comparator: comparatorGT, Threshold: &threshold}},
	}
	cylinder := "cylinder"
	faceSurfaceKindClue := iocontracts.TaskClue{
		ClueID: "clue-2", Order: 2, ClueType: iocontracts.ClueProperty, Subject: targetSubject(),
		Check: iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{Feature: featureFaceSurfaceKind, Value: cylinder}},
	}
	if _, rejected, err := pass.constructGiven(projected, []iocontracts.TaskClue{wide, faceSurfaceKindClue}); err != nil {
		t.Fatalf("construct: %v", err)
	} else if rejected == nil || rejected.reason != "clue_narrows" {
		t.Fatalf("rejection = %+v, want clue_narrows", rejected)
	}
}

// TestPromptIdentityGroupsEqualAnswerWitnesses pins DS-REQ-35's grouping: two
// witnesses with the same canonical clue sequence share a prompt identity, so
// only one definition is accepted.
func TestPromptIdentityGroupsEqualAnswerWitnesses(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMaxX}},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfaceCylinder, positions: []iocontracts.FramePosition{iocontracts.PositionMaxZ}},
	})
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                "cadqaprog:synthetic",
		ProgramSHA256:            "synthetic-program",
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1}, 1, 0, testConstructionLimits)
	identities := map[string]string{}
	for witness := range projected.rows {
		definition, rejected, err := pass.constructWitness(projected, witness, 1)
		if err != nil {
			t.Fatalf("construct witness %d: %v", witness, err)
		}
		if rejected != nil {
			continue
		}
		identity, err := promptIdentityOf(definition)
		if err != nil {
			t.Fatalf("prompt identity: %v", err)
		}
		if existing, ok := identities[identity]; ok && existing != goldTextOf(definition) {
			t.Fatalf("one prompt identity holds two gold answers")
		}
		identities[identity] = goldTextOf(definition)
	}
	if len(identities) != 2 {
		t.Fatalf("prompt identities = %d, want one per answer group", len(identities))
	}
}

// TestPromptIdentitySeparatesRegionSigns pins the region target's material term
// in the prompt identity: added and removed material render different questions
// (DS-REQ-47).
func TestPromptIdentitySeparatesRegionSigns(t *testing.T) {
	added := iocontracts.RegionAdded
	definition := iocontracts.TaskDefinition{
		ProgramSHA256:  "synthetic-program",
		TargetCategory: iocontracts.TargetRegion,
		TargetBinding:  iocontracts.TargetBinding{ValueKind: "entity", RegionSign: &added},
		AnswerMeaning:  iocontracts.AnswerVolume,
		AnswerFormat:   iocontracts.FormatNumber,
	}
	addedIdentity, err := promptIdentityOf(definition)
	if err != nil {
		t.Fatalf("added prompt identity: %v", err)
	}
	removed := iocontracts.RegionRemoved
	definition.TargetBinding.RegionSign = &removed
	removedIdentity, err := promptIdentityOf(definition)
	if err != nil {
		t.Fatalf("removed prompt identity: %v", err)
	}
	if addedIdentity == removedIdentity {
		t.Fatal("added and removed material share a prompt identity")
	}
	definition.TargetBinding.RegionSign = &added
	repeatedIdentity, err := promptIdentityOf(definition)
	if err != nil {
		t.Fatalf("repeated added prompt identity: %v", err)
	}
	if repeatedIdentity != addedIdentity {
		t.Fatal("the same region sign changed the prompt identity")
	}
}
