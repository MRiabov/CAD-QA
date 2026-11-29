package construct_task_definitions

import (
	"fmt"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bMultipleChoicePoolSelection pins the >7 selection rule: ten real
// candidates keep seven, keep the gold candidate, give contiguous labels, and
// select the same seven for the same task identity.
func Test03bMultipleChoicePoolSelection(t *testing.T) {
	groups := make([]choiceGroup, 0, 10)
	for index := 0; index < 10; index++ {
		groups = append(groups, choiceGroup{text: fmt.Sprintf("candidate-%d", index), rowIndex: index})
	}
	goldText := groups[9].text
	first := selectChoiceGroups(append([]choiceGroup{}, groups...), "task-id", goldText)
	if len(first) != choiceMaximum {
		t.Fatalf("selected %d groups, want %d", len(first), choiceMaximum)
	}
	if !containsChoiceGroup(first, goldText) {
		t.Fatalf("the gold group fell out of the kept set")
	}
	seen := map[string]struct{}{}
	for _, group := range first {
		if _, ok := seen[group.text]; ok {
			t.Fatalf("a group was selected twice: %q", group.text)
		}
		seen[group.text] = struct{}{}
	}
	second := selectChoiceGroups(append([]choiceGroup{}, groups...), "task-id", goldText)
	for index := range first {
		if first[index].text != second[index].text {
			t.Fatalf("selection is not deterministic at %d: %q then %q", index, first[index].text, second[index].text)
		}
	}
}

// Test03bChoicePoolRejectsSmallPenultimate pins the five-choice floor: a
// penultimate set of four distinct answers is a rejection, not a shorter pool.
func Test03bChoicePoolRejectsSmallPenultimate(t *testing.T) {
	dir, program := buildGraph(t, "import cadquery as cq\n\nwp = cq.Workplane(\"XY\")\nresult = wp.box(10, 20, 5)\n")
	graph, err := loadGraph(dir, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: "family",
		Split:                    iocontracts.SplitTrain,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1}, 1, 0, testConstructionLimits)
	projected, err := pass.projection(iocontracts.TargetFace, iocontracts.AnswerIdentity, iocontracts.FormatMultipleChoice)
	if err != nil {
		t.Fatalf("project identity: %v", err)
	}
	penultimate := newMask(projected.size())
	for index := 0; index < choiceMinimum-1; index++ {
		penultimate.set(index)
	}
	_, _, rejected := pass.buildChoicePool(projected, nil, 0, penultimate, "task-id")
	if rejected == nil || rejected.reason != "choice_pool_valid" {
		t.Fatalf("a four-choice pool was not rejected: %+v", rejected)
	}
}

func propertyCheck(measurement, comparator, threshold string) iocontracts.ClueCheck {
	return iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: measurement,
		Comparator:  comparator,
		Threshold:   &threshold,
	}}
}
