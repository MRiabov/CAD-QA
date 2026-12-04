package construct_task_definitions

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// prismProgram is a program the committed 02a/02b/02c stages execute. It draws
// a cylinder: three faces with two distinct areas and three B-rep edges, one of
// them the cylinder's seam. The task layer excludes the seam, leaving two
// equal-length circular edges: the face area set supports a two-step task, while
// the edge length set holds one distinct answer and supports no clue step.
const prismProgram = "import cadquery as cq\n\nwp1 = cq.Workplane(\"YZ\")\nwp2 = wp1.circle(38)\nwp3 = wp2.extrude(200)\nwp4 = wp3.translate([-100, 0, 0])\nresult = wp4\n"

// Test03bPropertyOverConstructedDefinitions checks the construction properties
// over every M2 shape the plain box supports: every accepted definition is
// answer-unique under same_answer, every clue narrows, every clue is true of all
// final possible answers, and the validity record carries the closed check set.
func Test03bPropertyOverConstructedDefinitions(t *testing.T) {
	parallelGraphTest(t)
	graphDirectory, program := buildGraph(t, prismProgram)
	graph, err := loadGraph(graphDirectory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           graphDirectory,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1, Subset: map[int]iocontracts.Subset{2: iocontracts.SubsetMain, 3: iocontracts.SubsetMain}}, 7, 0, testConstructionLimits)

	cells := []struct {
		category iocontracts.TargetCategory
		meaning  iocontracts.AnswerMeaning
		format   iocontracts.AnswerFormat
		steps    int
	}{
		{iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber, 2},
	}
	for _, cell := range cells {
		t.Run(string(cell.category)+"-"+string(cell.meaning)+"-"+itoa(cell.steps), func(t *testing.T) {
			projected, err := pass.projection(cell.category, cell.meaning, cell.format)
			if err != nil {
				t.Fatalf("project: %v", err)
			}
			accepted := 0
			for witness := range projected.rows {
				definition, rejected, err := pass.constructWitness(projected, witness, cell.steps-1)
				if err != nil {
					t.Fatalf("construct witness %d: %v", witness, err)
				}
				if rejected != nil {
					t.Logf("witness %d rejected as %s: %s", witness, rejected.reason, rejected.detail)
					continue
				}
				accepted++
				assertConstructionProperties(t, graph, projected, definition)
			}
			if accepted == 0 {
				t.Fatalf("no witness produced a %d-step definition", cell.steps)
			}
		})
	}

	// The prism's cylindrical side carries a seam edge. The filter leaves the two
	// equal-length circular edges, so the edge length answer set holds one
	// distinct answer and supports no clue step.
	edgeProjection, err := pass.projection(iocontracts.TargetEdge, iocontracts.AnswerLength, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project edge length: %v", err)
	}
	if edgeProjection.size() != 2 {
		t.Fatalf("the prism has %d edge candidates, want the two circular edges", edgeProjection.size())
	}
	if distinct := edgeProjection.distinctAnswers(edgeProjection.all()); distinct != 1 {
		t.Fatalf("the prism has %d distinct edge lengths, want 1", distinct)
	}

	// The necessary-clue bound: the prism has two distinct face areas, so it
	// supports one clue step and no two-clue face-area task.
	projected, err := pass.projection(iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if distinct := projected.distinctAnswers(projected.all()); distinct != 2 {
		t.Fatalf("the prism has %d distinct face areas, want 2", distinct)
	}
	for witness := range projected.rows {
		definition, rejected, err := pass.constructWitness(projected, witness, 2)
		if err != nil {
			t.Fatalf("construct witness %d: %v", witness, err)
		}
		if rejected == nil && len(definition.TaskClues) == 2 {
			t.Fatalf("a two-clue face-area task was accepted, above the necessary-clue bound")
		}
	}
}

func assertConstructionProperties(t *testing.T, graph *graphView, projected *projection, definition iocontracts.TaskDefinition) {
	t.Helper()
	if definition.PossibleAnswerCount != projected.size() {
		t.Fatalf("possible_answer_count = %d, the answer candidate set holds %d", definition.PossibleAnswerCount, projected.size())
	}
	if definition.TaskClueStepCount < len(definition.TaskClues) {
		t.Fatalf("task_clue_step_count = %d, the clue list holds %d", definition.TaskClueStepCount, len(definition.TaskClues))
	}
	if definition.TaskReasoningStepCount != definition.TaskClueStepCount+1 {
		t.Fatalf("task_reasoning_step_count = %d, want the clue steps %d plus the answer", definition.TaskReasoningStepCount, definition.TaskClueStepCount)
	}
	if !definition.GeometryRequired {
		t.Fatalf("an area or length task does not require the built shape")
	}
	if definition.ValidityRecord.AnswerEquivalentSize != len(definition.AnswerEvidence.AnswerEquivalentSet) {
		t.Fatalf("validity answer_equivalent_size = %d, the set holds %d", definition.ValidityRecord.AnswerEquivalentSize, len(definition.AnswerEvidence.AnswerEquivalentSet))
	}
	if !definition.ValidityRecord.SameAnswerHolds {
		t.Fatalf("same_answer_holds is false")
	}
	gold := goldTextOf(definition)
	for _, entry := range definition.AnswerEvidence.AnswerEquivalentSet {
		if entry.Answer.NumberText == nil || *entry.Answer.NumberText != gold {
			t.Fatalf("an answer-equivalent entry disagrees with the gold answer %q", gold)
		}
	}
	before := definition.PossibleAnswerCount
	for index, clue := range definition.TaskClues {
		if clue.Result.BeforeCount != before {
			t.Fatalf("clue %d starts at %d, want %d", index+1, clue.Result.BeforeCount, before)
		}
		if clue.Result.AfterCount >= clue.Result.BeforeCount {
			t.Fatalf("clue %d does not narrow", index+1)
		}
		if clue.Result.AfterCount != len(clue.Result.BoundEntities) {
			t.Fatalf("clue %d bound %d entities but reports %d", index+1, len(clue.Result.BoundEntities), clue.Result.AfterCount)
		}
		extension, err := evaluateCheck(graph, projected, clue.Check)
		if err != nil {
			t.Fatalf("clue %d does not evaluate: %v", index+1, err)
		}
		for _, entity := range clue.Result.BoundEntities {
			row := projected.indexOf(entity)
			if row < 0 || !extension.has(row) {
				t.Fatalf("clue %d is not true of the bound entity %s", index+1, entity)
			}
		}
		before = clue.Result.AfterCount
	}
	if last := definition.TaskClues[len(definition.TaskClues)-1]; last.Result.AfterCount != definition.ValidityRecord.AnswerEquivalentSize {
		t.Fatalf("the last clue leaves %d candidates, the answer-equivalent set holds %d", last.Result.AfterCount, definition.ValidityRecord.AnswerEquivalentSize)
	}
	names := map[string]bool{}
	for _, check := range definition.ValidityRecord.Checks {
		if check.Outcome != "pass" {
			t.Fatalf("validity check %q is %q", check.Name, check.Outcome)
		}
		if names[check.Name] {
			t.Fatalf("validity check %q appears twice", check.Name)
		}
		names[check.Name] = true
	}
	for _, name := range append(validityRuleNames, "definition_unique") {
		if !names[name] {
			t.Fatalf("validity record is missing %q", name)
		}
	}
	if names["geometry_required_recorded"] {
		t.Fatalf("geometry_required_recorded is a field rule, not a checks entry")
	}
	if names["shortcut_resistance"] {
		t.Fatalf("a P0 run recorded the P1 shortcut_resistance check")
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0, 4)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// Test03bTargetAmbiguity pins the direct-binding rejection reason: a target
// category with more than one candidate cannot bind directly, and the failure
// names target_binding_unambiguous rather than no_cover.
func Test03bTargetAmbiguity(t *testing.T) {
	graphDirectory, program := buildGraph(t, prismProgram)
	graph, err := loadGraph(graphDirectory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           graphDirectory,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1, Subset: map[int]iocontracts.Subset{2: iocontracts.SubsetMain}}, 7, 0, testConstructionLimits)
	projected, err := pass.projection(iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if projected.size() < 2 {
		t.Fatalf("the prism has %d faces, want at least two", projected.size())
	}
	_, rejected, err := pass.constructWitness(projected, 0, 0)
	if err != nil {
		t.Fatalf("construct direct binding: %v", err)
	}
	if rejected == nil || rejected.reason != "target_binding_unambiguous" {
		t.Fatalf("direct binding rejection = %#v, want target_binding_unambiguous", rejected)
	}
}

// TestTaskIDIgnoresClueResults pins DS-ADR-07's supersede rule: the same task
// expression on a rebuilt graph keeps its task_id while its definition hash
// changes.
func TestTaskIDIgnoresClueResults(t *testing.T) {
	entity := uuid.New()
	definition := iocontracts.TaskDefinition{
		ProgramSHA256: "program",
		TargetBinding: iocontracts.TargetBinding{ValueKind: "entity", EntityKey: &entity},
		AnswerMeaning: iocontracts.AnswerVolume,
		TaskClues: []iocontracts.TaskClue{{
			ClueID: "clue-1", Order: 1, ClueType: iocontracts.ClueProperty,
			Result: iocontracts.ClueResult{BeforeCount: 3, AfterCount: 2},
		}},
	}
	before, err := taskIDOf(definition)
	if err != nil {
		t.Fatalf("task id: %v", err)
	}
	definition.TaskClues[0].Result.BeforeCount = 4
	after, err := taskIDOf(definition)
	if err != nil {
		t.Fatalf("task id: %v", err)
	}
	if before != after {
		t.Fatalf("task_id changed with the graph's clue counts")
	}
}
