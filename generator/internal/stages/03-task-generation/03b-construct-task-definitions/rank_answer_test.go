package construct_task_definitions

import (
	"math"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

const rankAnswerChamferProgram = "import cadquery as cq\n\nwp = cq.Workplane(\"XY\")\nbox = wp.box(20, 10, 5)\ntop_front = box.edges(\">Z and >Y\")\nchamfer1 = top_front.chamfer(1)\ntop_right = chamfer1.edges(\">Z and >X\")\nresult = top_right.chamfer(2)\n"

// Test03bRankAnswerUsesThePenultimateSet pins the rank answer's set: the
// target's 1-based position in the penultimate answer candidate set, not in the
// whole final state (task-structure.md section 2.2).
func Test03bRankAnswerUsesThePenultimateSet(t *testing.T) {
	graph, _ := rankAnswerGraph(t, rankAnswerChamferProgram)
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerRank, iocontracts.FormatInteger)
	if err != nil {
		t.Fatalf("project rank answers: %v", err)
	}
	target := rankAnswerRowByArea(t, graph, projected, 49.5)
	penultimate := rankAnswerSetBelow(t, graph, projected, 100)
	if got, err := projected.rankAnswer(graph, target, penultimate); err != nil || got != 3 {
		t.Fatalf("penultimate rank = %d, %v; want 3", got, err)
	}
	if got, err := projected.rankAnswer(graph, target, projected.all()); err != nil || got != 5 {
		t.Fatalf("whole-state rank = %d, %v; want 5", got, err)
	}
	single := newMask(projected.size())
	single.set(target)
	if _, err := projected.rankAnswer(graph, target, single); err == nil {
		t.Fatal("a one-face ranked set was accepted")
	}
}

// Test03bRankAnswerRejectsATiedPosition pins the clear-case margin: a tie at the
// target's position is ambiguous, so the task is rejected rather than ordered by
// an internal entity key.
func Test03bRankAnswerRejectsATiedPosition(t *testing.T) {
	graph, _ := rankAnswerGraph(t, "import cadquery as cq\n\nwp = cq.Workplane(\"XY\")\nresult = wp.box(20, 10, 5)\n")
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerRank, iocontracts.FormatInteger)
	if err != nil {
		t.Fatalf("project rank answers: %v", err)
	}
	first := rankAnswerRowByArea(t, graph, projected, 200)
	tied := newMask(projected.size())
	tied.set(first)
	for _, index := range projected.all().indices() {
		if index == first {
			continue
		}
		if value, ok := graph.orderingValue(projected.rows[index].entityKey, measurementArea); ok && math.Abs(value-200) < 1e-9 {
			tied.set(index)
		}
	}
	if tied.count() != 2 {
		t.Fatalf("the box has %d faces of area 200, want 2", tied.count())
	}
	if _, err := projected.rankAnswer(graph, first, tied); err == nil {
		t.Fatal("a tied rank position was accepted")
	}
}

func Test03bRankSearchKeepsThePenultimateSet(t *testing.T) {
	directory, program := buildGraphForScope(t, rankAnswerChamferProgram, iocontracts.ScopeP1)
	graph, err := loadGraph(directory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           directory,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
	pass.scope = iocontracts.ScopeP1
	projected, err := pass.projection(iocontracts.TargetFace, iocontracts.AnswerRank, iocontracts.FormatInteger)
	if err != nil {
		t.Fatalf("project rank answers: %v", err)
	}
	target := rankAnswerRowByArea(t, graph, projected, 49.5)
	definition, rejected, err := pass.constructWitness(projected, target, 2)
	if err != nil {
		t.Fatalf("construct rank witness: %v", err)
	}
	if rejected != nil {
		t.Fatalf("the rank chain was rejected as %s: %s", rejected.reason, rejected.detail)
	}
	if definition.AnswerMeaning != iocontracts.AnswerRank {
		t.Fatalf("answer meaning = %q, want rank", definition.AnswerMeaning)
	}
	if definition.PossibleAnswerCount >= projected.size() {
		t.Fatalf("possible_answer_count = %d, want a strict subset of the %d-face state", definition.PossibleAnswerCount, projected.size())
	}
	if definition.GoldAnswer.Integer == nil || *definition.GoldAnswer.Integer == 5 {
		t.Fatalf("gold answer = %v, want the penultimate rank, not the whole-state rank 5", definition.GoldAnswer.Integer)
	}
}

func rankAnswerGraph(t *testing.T, programText string) (*graphView, string) {
	t.Helper()
	directory, program := buildGraphForScope(t, programText, iocontracts.ScopeP1)
	graph, err := loadGraph(directory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	return graph, directory
}

func rankAnswerRowByArea(t *testing.T, graph *graphView, projected *projection, want float64) int {
	t.Helper()
	for index, row := range projected.rows {
		value, ok := graph.orderingValue(row.entityKey, measurementArea)
		if ok && math.Abs(value-want) < 1e-6 {
			return index
		}
	}
	t.Fatalf("no projected face has area %g", want)
	return -1
}

func rankAnswerSetBelow(t *testing.T, graph *graphView, projected *projection, limit float64) mask {
	t.Helper()
	set := newMask(projected.size())
	for index, row := range projected.rows {
		value, ok := graph.orderingValue(row.entityKey, measurementArea)
		if ok && value < limit {
			set.set(index)
		}
	}
	return set
}
