package construct_task_definitions

import (
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Shortcut-resistance policy. The check version covers the closure rule, the
// verdict spelling, and the validity-detail shape; the operation floor and the
// walk cap are policy, not PRD constants
// (shortcut-resistance.md#policy). A change to either the class or the version
// is a new check version, not a silent edit.
const (
	shortcutResistanceVersion = "r5-v1"
	// shortcutDependencyOperationMin is the provisional floor. A chain below it
	// with no topology dependency fails.
	shortcutDependencyOperationMin = 3
	// shortcutMaxDependencyOperations caps the state-chain walk. A containing
	// state whose prefix is longer is unknown with reason closure_cap, and the
	// chain is never stored.
	shortcutMaxDependencyOperations = 64
)

// shortcutTopologyChangingMethods is the closed topology-changing operation
// class. It contains the boolean operations and the state-producing modifiers
// that add, remove, merge, split, or reorder faces, edges, or vertices, plus the
// assembly operations that combine solids. Primitive and other solid
// construction, transforms, workplanes, sketches, paths, selectors, and
// accessors are not in the class: they create a subject or move it without
// changing its topology. A new allowlisted method joins the class only with a
// check-version change.
var shortcutTopologyChangingMethods = map[string]struct{}{
	// Boolean operations.
	"union":     {},
	"cut":       {},
	"intersect": {},
	// Assembly operations that merge or add solids.
	"combine": {},
	"fuse":    {},
	"add":     {},
	// State-producing modifiers that remove material.
	"cutBlind":   {},
	"cutThruAll": {},
	"hole":       {},
	"cskHole":    {},
	"cboreHole":  {},
	// State-producing modifiers that change the boundary or pattern.
	"fillet":  {},
	"chamfer": {},
	"shell":   {},
	"split":   {},
	"clean":   {},
	"rarray":  {},
}

// shortcutVerdict is the closed check outcome (shortcut-resistance.md#verdict).
type shortcutVerdict string

const (
	shortcutPass          shortcutVerdict = "pass"
	shortcutFail          shortcutVerdict = "fail"
	shortcutNotApplicable shortcutVerdict = "not_applicable"
	shortcutUnknown       shortcutVerdict = "unknown"
)

// shortcutResistanceResult is the four-field detail the validity record carries:
// the dependency operation count, the topology flag, the verdict, and a short
// reason. The dependency chain and its operation ids are never stored.
type shortcutResistanceResult struct {
	OperationCount     int
	TopologyDependency bool
	Verdict            shortcutVerdict
	Reason             string
}

// detail renders the result in the stable key=value form the validity record
// uses. The reason is a short code, never a sentence and never a source variable.
func (result shortcutResistanceResult) detail() string {
	return fmt.Sprintf("verdict=%s count=%d topology=%t reason=%s",
		result.Verdict, result.OperationCount, result.TopologyDependency, result.Reason)
}

// runsShortcutResistance reports whether a run's declared scope evaluates the
// P1 quality gate. P0 does not claim R-5 and records no entry; P1 and P2 do.
func runsShortcutResistance(scope iocontracts.ImplementationScope) bool {
	return scope == iocontracts.ScopeP1 || scope == iocontracts.ScopeP2
}

// shortcutSubject is the part of a definition the answer dependency chain
// needs: the target entity and the computed geometry flag. A scalar target has
// no entity, so it has no chain and is unknown.
type shortcutSubject struct {
	GeometryRequired bool
	EntityKey        *uuid.UUID
}

// evaluateShortcutResistance resolves the answer dependency chain of one
// definition from the graph's operation provenance. It does not execute
// CadQuery, does not interpret the program AST, and does not store the chain.
//
// The chain is the state chain of the subject's containing solid state: the
// operation that produced that state and every earlier solid state producing operation
// in the state sequence. P0 and P1 use independent topology per solid state and
// no cross-state entity identity (graph-content.md Q1), so a subject that
// appears in an earlier state is a different entity with its own fingerprint;
// the containing state's operation is therefore the operation that produces or
// changes the measured subject. Travelling the state sequence prefix is the
// conservative floor: it cannot miss an ancestor operation, and a multi-operation
// closed form can still pass (shortcut-resistance.md#what-is-not-checked).
func evaluateShortcutResistance(subject shortcutSubject, graph *graphView) shortcutResistanceResult {
	if !subject.GeometryRequired {
		return shortcutResistanceResult{
			Verdict: shortcutNotApplicable,
			Reason:  "geometry_not_required",
		}
	}
	state, reason := containingState(graph, subject)
	if reason != "" {
		return shortcutResistanceResult{Verdict: shortcutUnknown, Reason: reason}
	}
	operations, reason := dependencyOperations(graph, state)
	if reason != "" {
		return shortcutResistanceResult{Verdict: shortcutUnknown, Reason: reason}
	}
	result := shortcutResistanceResult{
		OperationCount: len(operations),
		Verdict:        shortcutFail,
		Reason:         "below_min_without_topology",
	}
	for _, operationID := range operations {
		operation, ok := graph.operationByID(operationID)
		if !ok || operation.Attributes.Operation == nil {
			return shortcutResistanceResult{Verdict: shortcutUnknown, Reason: "operation_unresolved"}
		}
		if _, changesTopology := shortcutTopologyChangingMethods[operation.Attributes.Operation.Method]; changesTopology {
			result.TopologyDependency = true
			break
		}
	}
	switch {
	case result.TopologyDependency:
		result.Verdict = shortcutPass
		result.Reason = "topology_dependency"
	case result.OperationCount >= shortcutDependencyOperationMin:
		result.Verdict = shortcutPass
		result.Reason = "operation_floor"
	}
	return result
}

// solidStateByID returns the solid state whose state id is stateID. State ids
// are the stable local name a graph entity points at through StateID; a graph
// can hold many states, so the lookup filters the solid-state index rather than
// treating the id as an entity key.
func (g *graphView) solidStateByID(stateID string) (iocontracts.CADGraphEntity, bool) {
	for _, key := range g.byEntityType[iocontracts.CADGraphEntitySolidState] {
		state := g.nodes[key]
		if stateIDOf(state) == stateID {
			return state, true
		}
	}
	return iocontracts.CADGraphEntity{}, false
}

// operationByID returns the operation whose operation id is operationID. The
// operation id is the program-local provenance name, never a graph entity key.
func (g *graphView) operationByID(operationID string) (iocontracts.CADGraphEntity, bool) {
	for _, key := range g.byEntityType[iocontracts.CADGraphEntityOperation] {
		operation := g.nodes[key]
		if operation.OperationID != nil && *operation.OperationID == operationID {
			return operation, true
		}
	}
	return iocontracts.CADGraphEntity{}, false
}

// containingState returns the solid state the subject belongs to. A face, edge,
// vertex, CadQuery selector result, or solid state carries its state id; a feature,
// region, operation, CadQuery profile, or CadQuery workplane is resolved through
// the operation that produced it and the state that operation created. A
// program-stated or face-derived CadQuery workplane has no state link in a P0 or
// P1 graph, so it is unresolved rather than silently accepted.
func containingState(graph *graphView, subject shortcutSubject) (iocontracts.CADGraphEntity, string) {
	if subject.EntityKey == nil {
		return iocontracts.CADGraphEntity{}, "subject_unresolved"
	}
	entity, ok := graph.entity(*subject.EntityKey)
	if !ok {
		return iocontracts.CADGraphEntity{}, "subject_unresolved"
	}
	if entity.StateID != nil {
		if state, ok := graph.solidStateByID(*entity.StateID); ok {
			return state, ""
		}
		return iocontracts.CADGraphEntity{}, "state_unresolved"
	}
	if entity.OperationID != nil {
		operation, ok := graph.operationByID(*entity.OperationID)
		if !ok {
			return iocontracts.CADGraphEntity{}, "operation_unresolved"
		}
		states := append([]uuid.UUID{}, graph.targets(operation.EntityKey, iocontracts.RelCreates)...)
		slices.SortFunc(states, func(left, right uuid.UUID) int {
			if left.String() < right.String() {
				return -1
			}
			if left.String() > right.String() {
				return 1
			}
			return 0
		})
		for _, key := range states {
			state, ok := graph.entity(key)
			if ok && state.EntityType == iocontracts.CADGraphEntitySolidState {
				return state, ""
			}
		}
		return iocontracts.CADGraphEntity{}, "state_unresolved"
	}
	return iocontracts.CADGraphEntity{}, "state_unresolved"
}

// dependencyOperations returns the distinct solid state producing operations from the
// start of the state sequence through the subject's containing state. The result
// is deterministic: a total order in state sequence and then operation id.
func dependencyOperations(graph *graphView, state iocontracts.CADGraphEntity) ([]string, string) {
	attributes := state.Attributes.SolidState
	if attributes == nil {
		return nil, "state_unresolved"
	}
	states := make([]iocontracts.CADGraphEntity, 0, len(graph.byEntityType[iocontracts.CADGraphEntitySolidState]))
	for _, key := range graph.byEntityType[iocontracts.CADGraphEntitySolidState] {
		candidate := graph.nodes[key]
		candidateAttributes := candidate.Attributes.SolidState
		if candidateAttributes == nil || !candidateAttributes.IsSolid {
			continue
		}
		if candidateAttributes.SequenceIndex > attributes.SequenceIndex {
			continue
		}
		if candidate.OperationID == nil {
			return nil, "operation_unresolved"
		}
		states = append(states, candidate)
	}
	slices.SortFunc(states, func(left, right iocontracts.CADGraphEntity) int {
		leftAttributes := left.Attributes.SolidState
		rightAttributes := right.Attributes.SolidState
		if leftAttributes.SequenceIndex != rightAttributes.SequenceIndex {
			if leftAttributes.SequenceIndex < rightAttributes.SequenceIndex {
				return -1
			}
			return 1
		}
		if *left.OperationID < *right.OperationID {
			return -1
		}
		if *left.OperationID > *right.OperationID {
			return 1
		}
		return 0
	})
	operations := make([]string, 0, len(states))
	seen := make(map[string]struct{}, len(states))
	for _, candidate := range states {
		operationID := *candidate.OperationID
		if _, duplicate := seen[operationID]; duplicate {
			continue
		}
		seen[operationID] = struct{}{}
		operations = append(operations, operationID)
		if len(operations) > shortcutMaxDependencyOperations {
			return nil, "closure_cap"
		}
	}
	if len(operations) == 0 {
		return nil, "state_unresolved"
	}
	return operations, ""
}
