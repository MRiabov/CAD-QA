package construct_task_definitions

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// shortcutFixtureOperation is one solid state producing operation in a synthetic
// shortcut graph. A test states only what the check reads: the method and the
// operation kind.
type shortcutFixtureOperation struct {
	method        string
	operationKind string
}

// shortcutGraph builds a graph with one final state per operation, in program
// order, and returns the final state key. It deliberately has no CadQuery run:
// the shortcut check reads operation provenance, not geometry.
func shortcutGraph(t *testing.T, operations ...shortcutFixtureOperation) (*graphView, uuid.UUID) {
	t.Helper()
	programID := "cadqaprog:shortcut-fixture"
	graph := &graphView{
		programID:     programID,
		programSHA256: "shortcut-fixture",
		identity:      "shortcut-fixture-graph",
		runtimeHash:   "shortcut-fixture-runtime",
		schemaVersion: "cadqa-graph-v5",
		nodes:         map[uuid.UUID]iocontracts.CADGraphEntity{},
		byEntityType:  map[iocontracts.CADGraphEntityType][]uuid.UUID{},
		forward:       map[relationKey][]uuid.UUID{},
		reverse:       map[relationKey][]uuid.UUID{},
		measurements:  map[measurementKey]iocontracts.GraphMeasurement{},
		series:        map[seriesKey]*float64{},
		reads:         map[seriesKey]int{},
	}
	var finalState uuid.UUID
	for index, operation := range operations {
		operationID := fmt.Sprintf("op:%06d", index+1)
		operationKey := uuid.NewSHA1(uuid.NameSpaceOID, []byte(programID+"|operation|"+operationID))
		stateID := "state:" + operationID
		stateKey := uuid.NewSHA1(uuid.NameSpaceOID, []byte(programID+"|state|"+stateID))
		operationNode := iocontracts.CADGraphEntity{
			ProgramID:          programID,
			GraphSchemaVersion: "cadqa-graph-v5",
			EntityKey:          operationKey,
			EntityType:         iocontracts.CADGraphEntityOperation,
			LocalID:            operationID,
			OperationID:        &operationID,
			Label:              operationID,
			Attributes: iocontracts.CADGraphEntityAttributes{Operation: &iocontracts.OperationAttributes{
				OperationKind: operation.operationKind,
				Method:        operation.method,
				Order:         int64(index + 1),
				ProgramLine:   int64(index + 1),
			}},
		}
		stateNode := iocontracts.CADGraphEntity{
			ProgramID:          programID,
			GraphSchemaVersion: "cadqa-graph-v5",
			EntityKey:          stateKey,
			EntityType:         iocontracts.CADGraphEntitySolidState,
			LocalID:            stateID,
			StateID:            &stateID,
			OperationID:        &operationID,
			Label:              stateID,
			Attributes: iocontracts.CADGraphEntityAttributes{SolidState: &iocontracts.SolidStateAttributes{
				SequenceIndex: int64(index),
				IsFinal:       index == len(operations)-1,
				IsSolid:       true,
			}},
		}
		graph.nodes[operationKey] = operationNode
		graph.nodes[stateKey] = stateNode
		graph.byEntityType[iocontracts.CADGraphEntityOperation] = append(graph.byEntityType[iocontracts.CADGraphEntityOperation], operationKey)
		graph.byEntityType[iocontracts.CADGraphEntitySolidState] = append(graph.byEntityType[iocontracts.CADGraphEntitySolidState], stateKey)
		graph.forward[relationKey{entity: operationKey, relation: iocontracts.RelCreates}] = append(
			graph.forward[relationKey{entity: operationKey, relation: iocontracts.RelCreates}], stateKey)
		volume := 1000.0 + float64(index)
		graph.measurements[measurementKey{subject: stateKey, measurementKind: iocontracts.MeasureVolume}] = iocontracts.GraphMeasurement{
			ProgramID:        programID,
			MeasurementID:    uuid.NewSHA1(uuid.NameSpaceOID, []byte(programID+"|volume|"+stateID)),
			SubjectEntityKey: stateKey,
			MeasurementType:  iocontracts.MeasureVolume,
			Value:            iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueScalar, Scalar: &volume},
			Unit:             iocontracts.UnitCubicMillimetre,
		}
		finalState = stateKey
	}
	graph.finalState = graph.nodes[finalState]
	graph.state = graph.finalState
	return graph, finalState
}

func subjectOf(entity uuid.UUID) shortcutSubject {
	return shortcutSubject{
		GeometryRequired: true,
		EntityKey:        &entity,
	}
}

// Test03bShortcutResistanceVerdicts pins the four verdicts and the chain
// arithmetic from shortcut-resistance.md#verdict.
func Test03bShortcutResistanceVerdicts(t *testing.T) {
	if shortcutResistanceVersion != "r5-v1" {
		t.Fatalf("shortcut resistance check version = %q, want r5-v1", shortcutResistanceVersion)
	}
	box := shortcutFixtureOperation{method: "box", operationKind: "solid"}
	translate := shortcutFixtureOperation{method: "translate", operationKind: "transform"}
	cut := shortcutFixtureOperation{method: "cut", operationKind: "boolean"}

	t.Run("one operation fails", func(t *testing.T) {
		graph, state := shortcutGraph(t, box)
		result := evaluateShortcutResistance(subjectOf(state), graph)
		if result.Verdict != shortcutFail || result.OperationCount != 1 || result.TopologyDependency {
			t.Fatalf("result = %+v, want fail with one operation and no topology", result)
		}
		if result.Reason != "below_min_without_topology" {
			t.Fatalf("reason = %q", result.Reason)
		}
	})

	t.Run("three moves pass by depth", func(t *testing.T) {
		graph, state := shortcutGraph(t, box, translate, translate)
		result := evaluateShortcutResistance(subjectOf(state), graph)
		if result.Verdict != shortcutPass || result.OperationCount != 3 || result.TopologyDependency {
			t.Fatalf("result = %+v, want pass with three operations and no topology", result)
		}
		if result.Reason != "operation_floor" {
			t.Fatalf("reason = %q", result.Reason)
		}
	})

	t.Run("a cut passes on topology below the floor", func(t *testing.T) {
		graph, state := shortcutGraph(t, box, cut)
		result := evaluateShortcutResistance(subjectOf(state), graph)
		if result.Verdict != shortcutPass || result.OperationCount != 2 || !result.TopologyDependency {
			t.Fatalf("result = %+v, want pass with two operations and topology", result)
		}
		if result.Reason != "topology_dependency" {
			t.Fatalf("reason = %q", result.Reason)
		}
	})

	t.Run("a non-shape task is not applicable", func(t *testing.T) {
		graph, state := shortcutGraph(t, box)
		subject := subjectOf(state)
		subject.GeometryRequired = false
		result := evaluateShortcutResistance(subject, graph)
		if result.Verdict != shortcutNotApplicable || result.OperationCount != 0 || result.TopologyDependency {
			t.Fatalf("result = %+v, want not_applicable with zero count", result)
		}
	})

	t.Run("an unresolved subject is unknown", func(t *testing.T) {
		graph, _ := shortcutGraph(t, box)
		result := evaluateShortcutResistance(shortcutSubject{GeometryRequired: true}, graph)
		if result.Verdict != shortcutUnknown || result.Reason != "subject_unresolved" {
			t.Fatalf("result = %+v, want unknown subject_unresolved", result)
		}
	})

	t.Run("the closure cap is unknown", func(t *testing.T) {
		operations := make([]shortcutFixtureOperation, shortcutMaxDependencyOperations+1)
		for index := range operations {
			operations[index] = translate
		}
		graph, state := shortcutGraph(t, operations...)
		result := evaluateShortcutResistance(subjectOf(state), graph)
		if result.Verdict != shortcutUnknown || result.Reason != "closure_cap" {
			t.Fatalf("result = %+v, want unknown closure_cap", result)
		}
	})
}

// Test03bShortcutResistanceSubjectStates covers the entity kinds whose state is
// resolved through StateID or through their producing operation.
func Test03bShortcutResistanceSubjectStates(t *testing.T) {
	box := shortcutFixtureOperation{method: "box", operationKind: "solid"}
	cut := shortcutFixtureOperation{method: "cut", operationKind: "boolean"}
	graph, state := shortcutGraph(t, box, cut)

	stateEntity := graph.nodes[state]
	t.Run("a face follows its state", func(t *testing.T) {
		faceID := "face:1"
		faceKey := uuid.NewSHA1(uuid.NameSpaceOID, []byte(graph.programID+"|face|1"))
		graph.nodes[faceKey] = iocontracts.CADGraphEntity{
			ProgramID:          graph.programID,
			GraphSchemaVersion: "cadqa-graph-v5",
			EntityKey:          faceKey,
			EntityType:         iocontracts.CADGraphEntityFace,
			LocalID:            faceID,
			StateID:            stateEntity.StateID,
			Label:              faceID,
			Attributes:         iocontracts.CADGraphEntityAttributes{Face: &iocontracts.FaceAttributes{FaceSurfaceKind: iocontracts.FaceSurfacePlane}},
		}
		result := evaluateShortcutResistance(subjectOf(faceKey), graph)
		if result.Verdict != shortcutPass || result.OperationCount != 2 || !result.TopologyDependency {
			t.Fatalf("result = %+v, want the final state's two-operation chain", result)
		}
	})

	t.Run("a feature follows its operation", func(t *testing.T) {
		operationID := "op:000002"
		featureID := operationID + ":feature"
		featureKey := uuid.NewSHA1(uuid.NameSpaceOID, []byte(graph.programID+"|feature|"+featureID))
		graph.nodes[featureKey] = iocontracts.CADGraphEntity{
			ProgramID:          graph.programID,
			GraphSchemaVersion: "cadqa-graph-v5",
			EntityKey:          featureKey,
			EntityType:         iocontracts.CADGraphEntityFeature,
			LocalID:            featureID,
			OperationID:        &operationID,
			Label:              featureID,
			Attributes:         iocontracts.CADGraphEntityAttributes{Feature: &iocontracts.FeatureAttributes{FeatureKind: "remove_material"}},
		}
		result := evaluateShortcutResistance(subjectOf(featureKey), graph)
		if result.Verdict != shortcutPass || result.OperationCount != 2 || !result.TopologyDependency {
			t.Fatalf("result = %+v, want the producing operation's chain", result)
		}
	})
}

// Test03bShortcutResistanceRejectsAtConstruction pins the definition-level rule:
// a one-operation shape-required definition is a failure row, not a persisted
// definition, and an accepted P1 definition carries the check without a chain.
func Test03bShortcutResistanceRejectsAtConstruction(t *testing.T) {
	box := shortcutFixtureOperation{method: "box", operationKind: "solid"}
	translate := shortcutFixtureOperation{method: "translate", operationKind: "transform"}

	t.Run("one operation is rejected", func(t *testing.T) {
		graph, _ := shortcutGraph(t, box)
		pass := newConstructionPass(graph, ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 7, 0, testConstructionLimits)
		pass.scope = iocontracts.ScopeP1
		projected, err := pass.projection(iocontracts.TargetSolidState, iocontracts.AnswerVolume, iocontracts.FormatNumber)
		if err != nil {
			t.Fatalf("project: %v", err)
		}
		definition, rejected, err := pass.constructGiven(projected, nil)
		if err != nil {
			t.Fatalf("construct: %v", err)
		}
		if rejected == nil || rejected.reason != "shortcut_resistance" {
			t.Fatalf("rejected = %+v, want shortcut_resistance", rejected)
		}
		if definition.TaskID != "" {
			t.Fatalf("a rejected definition was persisted: %s", definition.TaskID)
		}
		if !strings.Contains(rejected.detail, "verdict=fail") ||
			!strings.Contains(rejected.detail, "count=1") ||
			!strings.Contains(rejected.detail, "topology=false") {
			t.Fatalf("failure detail %q does not carry the verdict, count, and topology flag", rejected.detail)
		}
	})

	t.Run("three operations pass and record the check", func(t *testing.T) {
		graph, _ := shortcutGraph(t, box, translate, translate)
		pass := newConstructionPass(graph, ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 7, 0, testConstructionLimits)
		pass.scope = iocontracts.ScopeP1
		projected, err := pass.projection(iocontracts.TargetSolidState, iocontracts.AnswerVolume, iocontracts.FormatNumber)
		if err != nil {
			t.Fatalf("project: %v", err)
		}
		definition, rejected, err := pass.constructGiven(projected, nil)
		if err != nil {
			t.Fatalf("construct: %v", err)
		}
		if rejected != nil {
			t.Fatalf("rejected: %s: %s", rejected.reason, rejected.detail)
		}
		for _, name := range validityRuleNames {
			check, ok := validityCheckNamed(definition.ValidityRecord, name)
			if !ok || check.Outcome != "pass" {
				t.Fatalf("an accepted P1 definition is missing the passing check %q", name)
			}
		}
		if _, ok := validityCheckNamed(definition.ValidityRecord, "definition_unique"); !ok {
			t.Fatalf("an accepted P1 definition has no definition_unique check")
		}
		if _, ok := validityCheckNamed(definition.ValidityRecord, "geometry_required_recorded"); ok {
			t.Fatalf("geometry_required_recorded must not be a checks entry")
		}
		check, ok := validityCheckNamed(definition.ValidityRecord, "shortcut_resistance")
		if !ok {
			t.Fatalf("an accepted P1 definition has no shortcut_resistance check")
		}
		if check.Outcome != "pass" ||
			!strings.Contains(check.Detail, "verdict=pass") ||
			!strings.Contains(check.Detail, "count=3") ||
			!strings.Contains(check.Detail, "topology=false") ||
			!strings.Contains(check.Detail, "reason=operation_floor") {
			t.Fatalf("check = %+v, want the pass detail", check)
		}
		for _, operation := range graph.byEntityType[iocontracts.CADGraphEntityOperation] {
			if strings.Contains(check.Detail, graph.nodes[operation].LocalID) {
				t.Fatalf("the validity detail stores an operation id: %q", check.Detail)
			}
		}
	})

	t.Run("a P0 run records no check", func(t *testing.T) {
		graph, _ := shortcutGraph(t, box)
		pass := newConstructionPass(graph, ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 7, 0, testConstructionLimits)
		projected, err := pass.projection(iocontracts.TargetSolidState, iocontracts.AnswerVolume, iocontracts.FormatNumber)
		if err != nil {
			t.Fatalf("project: %v", err)
		}
		definition, rejected, err := pass.constructGiven(projected, nil)
		if err != nil {
			t.Fatalf("construct: %v", err)
		}
		if rejected != nil {
			t.Fatalf("a P0 run applied the P1 quality gate: %s: %s", rejected.reason, rejected.detail)
		}
		if _, ok := validityCheckNamed(definition.ValidityRecord, "shortcut_resistance"); ok {
			t.Fatalf("a P0 run recorded shortcut_resistance")
		}
	})
}

func validityCheckNamed(record iocontracts.ValidityRecord, name string) (iocontracts.ValidityCheck, bool) {
	for _, check := range record.Checks {
		if check.Name == name {
			return check, true
		}
	}
	return iocontracts.ValidityCheck{}, false
}
