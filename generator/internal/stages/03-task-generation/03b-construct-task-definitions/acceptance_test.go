package construct_task_definitions

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bPromptAmbiguousDisagreeingAnswers pins the disagreeing-answer half of
// DS-REQ-35: two definitions that share a prompt identity and disagree on the
// gold answer keep neither.
func Test03bPromptAmbiguousDisagreeingAnswers(t *testing.T) {
	firstEntity := uuid.New()
	secondEntity := uuid.New()
	firstAnswer := "100"
	secondAnswer := "200"
	threshold := "75"
	clue := iocontracts.TaskClue{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueProperty,
		Subject:  targetSubject(),
		Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
			Measurement: measurementArea,
			Comparator:  comparatorLT,
			Threshold:   &threshold,
		}},
	}
	first := iocontracts.TaskDefinition{
		ProgramSHA256:  "program",
		TargetCategory: iocontracts.TargetFace,
		TargetBinding:  iocontracts.TargetBinding{ValueKind: "entity", EntityKey: &firstEntity},
		TaskClues:      []iocontracts.TaskClue{clue},
		AnswerMeaning:  iocontracts.AnswerArea,
		AnswerFormat:   iocontracts.FormatNumber,
		GoldAnswer:     iocontracts.AnswerValue{ValueKind: "number", NumberText: &firstAnswer},
	}
	first.TaskID = mustTaskID(t, first)
	second := first
	second.TargetBinding = iocontracts.TargetBinding{ValueKind: "entity", EntityKey: &secondEntity}
	second.GoldAnswer = iocontracts.AnswerValue{ValueKind: "number", NumberText: &secondAnswer}
	second.TaskID = mustTaskID(t, second)
	if first.TaskID == second.TaskID {
		t.Fatalf("the two witnesses share a task id")
	}
	firstIdentity, err := promptIdentityOf(first)
	if err != nil {
		t.Fatalf("prompt identity: %v", err)
	}
	secondIdentity, err := promptIdentityOf(second)
	if err != nil {
		t.Fatalf("prompt identity: %v", err)
	}
	if firstIdentity != secondIdentity {
		t.Fatalf("the two witnesses do not share a prompt identity")
	}

	bookkeeping := newPromptBookkeeping()
	accepted, err := bookkeeping.offer(first)
	if err != nil {
		t.Fatalf("offer first: %v", err)
	}
	if !accepted.accepted {
		t.Fatalf("the first definition was not accepted")
	}
	ambiguous, err := bookkeeping.offer(second)
	if err != nil {
		t.Fatalf("offer second: %v", err)
	}
	if !ambiguous.ambiguous {
		t.Fatalf("the disagreeing definition was not prompt_ambiguous")
	}
	if ambiguous.removedTaskID != first.TaskID {
		t.Fatalf("removed task id = %q, want %q", ambiguous.removedTaskID, first.TaskID)
	}
	if len(bookkeeping.definitions) != 0 {
		t.Fatalf("an ambiguous group kept %d definitions", len(bookkeeping.definitions))
	}
	if _, ok := bookkeeping.ambiguous[firstIdentity]; !ok {
		t.Fatalf("the ambiguous group was not recorded")
	}

	// An equal-answer pair is a prompt_unique duplicate: one accepted, no
	// ambiguity, no failure.
	equalBookkeeping := newPromptBookkeeping()
	if decision, err := equalBookkeeping.offer(first); err != nil || !decision.accepted {
		t.Fatalf("offer equal first: %#v %v", decision, err)
	}
	equalSecond := second
	equalSecond.GoldAnswer = first.GoldAnswer
	decision, err := equalBookkeeping.offer(equalSecond)
	if err != nil {
		t.Fatalf("offer equal second: %v", err)
	}
	if decision.accepted || decision.ambiguous {
		t.Fatalf("an equal-answer witness was not a prompt_unique duplicate: %#v", decision)
	}
	if len(equalBookkeeping.definitions) != 1 {
		t.Fatalf("the equal-answer group kept %d definitions, want 1", len(equalBookkeeping.definitions))
	}
}

func mustTaskID(t *testing.T, definition iocontracts.TaskDefinition) string {
	t.Helper()
	taskID, err := taskIDOf(definition)
	if err != nil {
		t.Fatalf("task id: %v", err)
	}
	return taskID
}

// Test03bNecessaryClueBound pins the m-distinct-answer bound: three distinct
// answers support at most two necessary clues, so at most four clue and
// reference condition steps, and a request above that bound is a
// no_cover/census exclusion and never a redundant clue.
func Test03bNecessaryClueBound(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane},
	})
	projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
	distinct := projected.distinctAnswers(projected.all())
	if distinct != 3 {
		t.Fatalf("the graph has %d distinct face areas, want 3", distinct)
	}
	if maximumClueSteps(projected) != distinct-1 {
		t.Fatalf("maximumClueSteps = %d, want %d", maximumClueSteps(projected), distinct-1)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
	// The bound depends on the largest reference a fact carries, so evaluate the
	// fact set before reading it; the search evaluates the same set.
	if _, err := pass.evaluatedFactSet(projected); err != nil {
		t.Fatalf("facts: %v", err)
	}
	for witness := range projected.rows {
		_, rejected, err := pass.constructWitness(projected, witness, maximumClueStepCount(projected)+1)
		if err != nil {
			t.Fatalf("construct witness %d: %v", witness, err)
		}
		if rejected == nil || rejected.reason != "no_cover" {
			t.Fatalf("a request above the %d-step bound returned %#v, want no_cover", maximumClueStepCount(projected), rejected)
		}
		if !strings.Contains(rejected.detail, "bound") {
			t.Fatalf("the no_cover detail %q does not name the necessary-clue bound", rejected.detail)
		}
	}

	// The census excludes a step count above the bound before construction.
	census := deriveCensus(graph)
	if !censusSupports(census, iocontracts.TargetFace, iocontracts.AnswerArea, maximumTaskSteps(projected)) {
		t.Fatalf("the census does not support its own %d-step bound", maximumTaskSteps(projected))
	}
	if censusSupports(census, iocontracts.TargetFace, iocontracts.AnswerArea, maximumTaskSteps(projected)+1) {
		t.Fatalf("the census supports %d steps on %d distinct answers", maximumTaskSteps(projected)+1, distinct)
	}

	// A target at the two-step bound is accepted only when every clue is
	// necessary. Two clue steps may be one clue with a reference condition or
	// two clues without one, so the clue count is at most the bound.
	accepted := 0
	for witness := range projected.rows {
		definition, rejected, err := pass.constructWitness(projected, witness, maximumClueSteps(projected))
		if err != nil {
			t.Fatalf("construct witness %d: %v", witness, err)
		}
		if rejected != nil {
			continue
		}
		accepted++
		if definition.TaskClueStepCount != maximumClueSteps(projected) {
			t.Fatalf("a chain at the bound measures %d clue steps, want %d", definition.TaskClueStepCount, maximumClueSteps(projected))
		}
		if len(definition.TaskClues) > maximumClueSteps(projected) {
			t.Fatalf("a chain at the bound holds %d clues, want at most %d", len(definition.TaskClues), maximumClueSteps(projected))
		}
		for index := 1; index < len(definition.TaskClues); index++ {
			if definition.TaskClues[index].Result.AfterCount >= definition.TaskClues[index].Result.BeforeCount {
				t.Fatalf("clue %d does not narrow its position", index+1)
			}
		}
	}
	if accepted == 0 {
		t.Fatalf("no chain at the necessary-clue bound was accepted")
	}
}

// Test03bZeroClueProfileTargetIsRejected pins that a 0-clue CadQuery
// capabilityProfile task is a 2D sketch area, a shortcut, so construction stops
// with no_cover instead of writing the definition. A clue-bearing profile task
// is also ineligible under DS-REQ-49; that rejection is UF-8.
func Test03bZeroClueProfileTargetIsRejected(t *testing.T) {
	parallelGraphTest(t)
	programText := "import cadquery as cq\n\nwp = cq.Workplane(\"XY\")\nbox = wp.box(10, 20, 5)\ntop = box.faces(\">Z\")\nplane = top.workplane()\nhole = plane.circle(2)\nresult = hole.cutBlind(-2)\n"
	graphDirectory, program := buildGraph(t, programText)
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
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
	projected, err := pass.projection(iocontracts.TargetCadQueryProfile, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project capabilityProfile answers: %v", err)
	}
	if projected.size() != 1 {
		t.Fatalf("capabilityProfile candidates = %d, want 1", projected.size())
	}
	builds := []struct {
		name string
		run  func() (iocontracts.TaskDefinition, *rejection, error)
	}{
		{"witness", func() (iocontracts.TaskDefinition, *rejection, error) {
			return pass.constructWitness(projected, 0, 0)
		}},
		{"given", func() (iocontracts.TaskDefinition, *rejection, error) {
			return pass.constructGiven(projected, nil)
		}},
	}
	for _, build := range builds {
		definition, rejected, err := build.run()
		if err != nil {
			t.Fatalf("%s: construct: %v", build.name, err)
		}
		if rejected == nil {
			t.Fatalf("%s: a 0-clue capabilityProfile task was constructed as %s", build.name, definition.TaskID)
		}
		if rejected.reason != "no_cover" {
			t.Fatalf("%s: rejection = %q, want no_cover", build.name, rejected.reason)
		}
		if !strings.Contains(rejected.detail, "capabilityProfile") || !strings.Contains(rejected.detail, "clue") {
			t.Fatalf("%s: detail %q does not name the capabilityProfile target's missing clue", build.name, rejected.detail)
		}
	}
}
