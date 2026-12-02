package construct_task_definitions

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// addSyntheticEdge appends one edge with a length measurement to a synthetic
// graph, so a relation or projection test needs no CadQuery run.
func addSyntheticEdge(t *testing.T, graph *graphView, length float64) uuid.UUID {
	t.Helper()
	stateID := graph.finalStateID()
	key := uuid.New()
	entity := iocontracts.CADGraphEntity{
		ProgramID:          graph.programID,
		GraphSchemaVersion: graph.schemaVersion,
		EntityKey:          key,
		EntityType:         iocontracts.CADGraphEntityEdge,
		LocalID:            key.String(),
		StateID:            &stateID,
		Label:              key.String(),
		Attributes: iocontracts.CADGraphEntityAttributes{Edge: &iocontracts.EdgeAttributes{
			EdgeCurveKind: iocontracts.CurveLine,
		}},
	}
	graph.nodes[key] = entity
	graph.byEntityType[iocontracts.CADGraphEntityEdge] = append(graph.byEntityType[iocontracts.CADGraphEntityEdge], key)
	value := length
	graph.measurements[measurementKey{subject: key, measurementKind: iocontracts.MeasureLength}] = iocontracts.GraphMeasurement{
		ProgramID:        graph.programID,
		MeasurementID:    uuid.New(),
		SubjectEntityKey: key,
		MeasurementType:  iocontracts.MeasureLength,
		Value:            iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueScalar, Scalar: &value},
		Unit:             iocontracts.UnitMillimetre,
	}
	return key
}

func addSyntheticRelation(graph *graphView, from, to uuid.UUID, relation iocontracts.RelationType) {
	graph.forward[relationKey{entity: from, relation: relation}] = append(
		graph.forward[relationKey{entity: from, relation: relation}], to)
	graph.reverse[relationKey{entity: to, relation: relation}] = append(
		graph.reverse[relationKey{entity: to, relation: relation}], from)
}

// Test03bClueCapability is the parametric capability test: every clue kind the
// constructor can emit has a graph case where it narrows a set, and a predicate
// that does not depend on the answer candidate set is not a fact.
func Test03bClueCapability(t *testing.T) {
	t.Run("property measurement threshold and range", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 400, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
		threshold := "75"
		selected := mustEvaluate(t, graph, projected, iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
			Measurement: measurementArea,
			Comparator:  comparatorGT,
			Threshold:   &threshold,
		}})
		assertLeavesSet(t, selected, projected.size(), "the area threshold")
		rangeCheck := iocontracts.ValueRange{Minimum: "75", Maximum: "250"}
		selected = mustEvaluate(t, graph, projected, iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
			Measurement: measurementArea,
			Comparator:  comparatorBetween,
			Range:       &rangeCheck,
		}})
		assertLeavesSet(t, selected, projected.size(), "the area range")
	})

	t.Run("property categorical feature and position", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
			{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
			{area: 200, faceSurfaceKind: iocontracts.FaceSurfaceCylinder, positions: []iocontracts.FramePosition{iocontracts.PositionMaxZ}},
		})
		projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
		selected := mustEvaluate(t, graph, projected, iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
			Feature: featureFaceSurfaceKind,
			Value:   string(iocontracts.FaceSurfacePlane),
		}})
		assertLeavesSet(t, selected, projected.size(), "the face surface kind")
		selected = mustEvaluate(t, graph, projected, iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
			Feature: featurePosition,
			Value:   string(iocontracts.PositionMinZ),
		}})
		assertLeavesSet(t, selected, projected.size(), "the face position")
	})

	t.Run("relation", func(t *testing.T) {
		graph, faces := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
			{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMaxZ}},
			{area: 25, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		edges := []uuid.UUID{
			addSyntheticEdge(t, graph, 10),
			addSyntheticEdge(t, graph, 20),
			addSyntheticEdge(t, graph, 30),
			addSyntheticEdge(t, graph, 40),
		}
		addSyntheticRelation(graph, faces[0], edges[0], iocontracts.RelHasEdge)
		addSyntheticRelation(graph, faces[0], edges[1], iocontracts.RelHasEdge)
		addSyntheticRelation(graph, faces[1], edges[2], iocontracts.RelHasEdge)
		addSyntheticRelation(graph, faces[1], edges[3], iocontracts.RelHasEdge)
		// Every synthetic edge needs a second face so it is not a seam edge.
		addSyntheticRelation(graph, faces[2], edges[0], iocontracts.RelHasEdge)
		addSyntheticRelation(graph, faces[2], edges[1], iocontracts.RelHasEdge)
		addSyntheticRelation(graph, faces[2], edges[2], iocontracts.RelHasEdge)
		addSyntheticRelation(graph, faces[2], edges[3], iocontracts.RelHasEdge)

		projected := mustProject(t, graph, iocontracts.TargetEdge, iocontracts.AnswerLength)
		category := string(iocontracts.TargetFace)
		position := string(iocontracts.PositionMinZ)
		reduction := string(iocontracts.ReductionFiltered)
		reference := iocontracts.BindingRef{
			ValueKind:         "filtered",
			Category:          &category,
			Position:          &position,
			ClueReductionForm: &reduction,
		}
		selected := mustEvaluate(t, graph, projected, iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
			RelationType: string(iocontracts.RelHasEdge),
			Direction:    "object_to_subject",
			Object:       reference,
		}})
		assertLeavesSet(t, selected, projected.size(), "the named relation")
	})

	t.Run("a computed selection is an aggregation fact", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
		rank := 2
		aggregation := iocontracts.ClueCheck{Aggregation: &iocontracts.AggregationCheck{
			Scope:           "remaining",
			AggregationKind: "rank",
			Measurement:     measurementArea,
			Rank:            &rank,
		}}
		selected, err := evaluateCheck(graph, projected, aggregation)
		if err != nil {
			t.Fatalf("a rank aggregation clue was not evaluated: %v", err)
		}
		if selected.count() != 1 {
			t.Fatalf("the rank clue selected %d candidates, want 1", selected.count())
		}
		specs, err := factSpecs(graph, projected)
		if err != nil {
			t.Fatalf("fact specs: %v", err)
		}
		found := false
		for _, spec := range specs {
			if spec.check.Aggregation != nil {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("the fact vocabulary emitted no aggregation clue")
		}
	})

	t.Run("a global identity name is not a fact", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
		zero := "0"
		globalCheck := iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
			Measurement: measurementArea,
			Comparator:  comparatorGT,
			Threshold:   &zero,
		}}
		extension := mustEvaluate(t, graph, projected, globalCheck)
		if !extension.equal(projected.all()) {
			t.Fatalf("the synthetic global predicate does not select every candidate")
		}
		facts, err := evaluatedFactSet(graph, projected, []factSpec{{
			clueType: iocontracts.ClueProperty,
			check:    globalCheck,
		}})
		if err != nil {
			t.Fatalf("evaluated fact set: %v", err)
		}
		if len(facts) != 0 {
			t.Fatalf("a predicate that selects every candidate was kept as a fact")
		}
	})

	t.Run("a direct binding is not a clue", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		projected := mustProject(t, graph, iocontracts.TargetSolidState, iocontracts.AnswerVolume)
		if projected.size() != 1 {
			t.Fatalf("the solid-state projection holds %d candidates, want 1", projected.size())
		}
		pass := newConstructionPass(graph, ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}, iocontracts.TaskQuotaPlan{PlanVersion: 1}, 1, 0, testConstructionLimits)
		definition, rejected, err := pass.constructWitness(projected, 0, 0)
		if err != nil {
			t.Fatalf("construct direct binding: %v", err)
		}
		if rejected != nil {
			t.Fatalf("the direct binding was rejected as %s: %s", rejected.reason, rejected.detail)
		}
		if len(definition.TaskClues) != 0 {
			t.Fatalf("a direct binding produced %d clues, want none", len(definition.TaskClues))
		}
	})
}

func mustProject(t *testing.T, graph *graphView, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) *projection {
	t.Helper()
	projected, err := projectAnswers(graph, category, meaning, nativeFormatFor(meaning))
	if err != nil {
		t.Fatalf("project %s/%s: %v", category, meaning, err)
	}
	return projected
}

func mustEvaluate(t *testing.T, graph *graphView, projected *projection, check iocontracts.ClueCheck) mask {
	t.Helper()
	selected, err := evaluateCheck(graph, projected, check)
	if err != nil {
		t.Fatalf("evaluate check: %v", err)
	}
	return selected
}

// assertLeavesSet pins the set-narrowing capability: a clue leaves at least two
// candidates and never every candidate.
func assertLeavesSet(t *testing.T, selected mask, total int, description string) {
	t.Helper()
	if selected.count() < 2 {
		t.Fatalf("%s leaves %d candidates, want at least two", description, selected.count())
	}
	if selected.count() >= total {
		t.Fatalf("%s leaves every one of %d candidates, so it narrows nothing", description, total)
	}
}
