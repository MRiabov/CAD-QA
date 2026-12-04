package construct_task_definitions

import (
	"fmt"
	"strings"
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

// Test03bGoldLabelDoesNotTrackSelection pins the label-order rule: the final
// pool is ordered by a label hash that is independent of the selection hash, so
// a gold candidate inserted after falling outside the kept set is not forced
// into the last label. With 40 candidates the gold group falls outside the kept
// seven in most draws, which is the case that used to make G the usual answer.
func Test03bGoldLabelDoesNotTrackSelection(t *testing.T) {
	groups := make([]choiceGroup, 0, 40)
	for index := 0; index < 40; index++ {
		groups = append(groups, choiceGroup{text: fmt.Sprintf("candidate-%02d", index), rowIndex: index})
	}
	goldText := groups[len(groups)-1].text
	const draws = 200
	last := 0
	labels := map[string]struct{}{}
	for draw := 0; draw < draws; draw++ {
		selected := selectChoiceGroups(append([]choiceGroup{}, groups...), fmt.Sprintf("task-%d", draw), goldText)
		if len(selected) != choiceMaximum {
			t.Fatalf("selected %d groups, want %d", len(selected), choiceMaximum)
		}
		found := false
		for index, group := range selected {
			if group.text != goldText {
				continue
			}
			found = true
			labels[choiceLabels[index]] = struct{}{}
			if index == len(selected)-1 {
				last++
			}
		}
		if !found {
			t.Fatalf("draw %d dropped the gold group", draw)
		}
	}
	if last*100 > draws*40 {
		t.Fatalf("the gold group took the last label in %d of %d draws, want at most 40%%", last, draws)
	}
	if len(labels) < choiceMaximum-2 {
		t.Fatalf("the gold group took only %d distinct labels over %d draws", len(labels), draws)
	}
}

// Test03bChoicePoolRejectsSmallPenultimate pins the five-choice floor: a
// penultimate set of four distinct answers is a rejection, not a shorter pool.
func Test03bChoicePoolRejectsSmallPenultimate(t *testing.T) {
	parallelGraphTest(t)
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

// Test03bChoicePoolRejectsSharedCentroid pins the identity description rule: a
// pool whose entries include two concentric edges shares a centroid and is
// rejected, not described by a conjunction.
func Test03bChoicePoolRejectsSharedCentroid(t *testing.T) {
	parallelGraphTest(t)
	dir, program := buildGraph(t, "import cadquery as cq\n\nwp = cq.Workplane(\"XY\")\nwp2 = wp.circle(10)\nwp3 = wp2.circle(5)\ntube = wp3.extrude(5)\nflange_wp = cq.Workplane(\"XY\")\nflange = flange_wp.box(30, 30, 1)\nresult = tube.union(flange)\n")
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
	projected, err := pass.projection(iocontracts.TargetEdge, iocontracts.AnswerIdentity, iocontracts.FormatMultipleChoice)
	if err != nil {
		t.Fatalf("project identity: %v", err)
	}
	if projected.size() < choiceMinimum {
		t.Fatalf("the tube has %d edges, want at least %d", projected.size(), choiceMinimum)
	}
	seen := map[string]int{}
	first, second := -1, -1
	for index, row := range projected.rows {
		point, ok := graph.measuredPoint(row.entityKey, iocontracts.MeasureCentroid)
		if !ok {
			continue
		}
		key := pointKey(point)
		if other, ok := seen[key]; ok {
			first, second = other, index
			break
		}
		seen[key] = index
	}
	if first < 0 {
		t.Fatalf("the tube has no two edges with the same centroid")
	}
	penultimate := newMask(projected.size())
	penultimate.set(0)
	penultimate.set(first)
	penultimate.set(second)
	for index := 1; index < projected.size() && penultimate.count() < choiceMinimum; index++ {
		penultimate.set(index)
	}
	_, _, rejected := pass.buildChoicePool(projected, nil, 0, penultimate, "task-id")
	if rejected == nil || rejected.reason != "choice_pool_valid" || !strings.Contains(rejected.detail, "centroid") {
		t.Fatalf("a shared-centroid pool was not rejected: %+v", rejected)
	}
}

// Test03bChoicePoolRejectsCoordinateAggregation pins the choice-set shortcut
// rule: an identity pool prints every candidate's centroid, so an aggregation
// over a coordinate is answered by the option list alone and is rejected.
func Test03bChoicePoolRejectsCoordinateAggregation(t *testing.T) {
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
	for index := 0; index < projected.size(); index++ {
		penultimate.set(index)
	}
	extreme := "max"
	coordinateChain := []evaluatedClue{{fact: factSpec{check: iocontracts.ClueCheck{
		Aggregation: &iocontracts.AggregationCheck{
			Scope:           "remaining",
			AggregationKind: "extreme",
			Measurement:     "centroid_x",
			Extreme:         &extreme,
		},
	}}}}
	_, _, rejected := pass.buildChoicePool(projected, coordinateChain, 0, penultimate, "task-id")
	if rejected == nil || rejected.reason != "choice_set_shortcut" {
		t.Fatalf("a coordinate aggregation pool was not rejected: %+v", rejected)
	}

	areaChain := []evaluatedClue{{fact: factSpec{check: iocontracts.ClueCheck{
		Aggregation: &iocontracts.AggregationCheck{
			Scope:           "remaining",
			AggregationKind: "extreme",
			Measurement:     "area",
			Extreme:         &extreme,
		},
	}}}}
	if _, _, rejected := pass.buildChoicePool(projected, areaChain, 0, penultimate, "task-id"); rejected != nil && rejected.reason == "choice_set_shortcut" {
		t.Fatalf("an area aggregation against identity choices was read as a coordinate leak: %+v", rejected)
	}
}

// Test03bChoicePoolRejectsCoordinateProperty pins the literal choice-set
// shortcut: an identity pool prints every candidate's centroid, so a last clue
// that is a property threshold or range on a printed coordinate selects the
// answer from the option list alone. A property on a measurement the option text
// does not print, or a coordinate property that is not the last clue, does not
// select among the options and is not a choice-set shortcut.
func Test03bChoicePoolRejectsCoordinateProperty(t *testing.T) {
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
	for index := 0; index < projected.size(); index++ {
		penultimate.set(index)
	}

	coordinateChain := []evaluatedClue{
		{fact: factSpec{check: propertyCheck("centroid_z", "lt", "-21.25")}},
		{fact: factSpec{check: propertyCheck("centroid_y", "gt", "48.84")}},
	}
	_, _, rejected := pass.buildChoicePool(projected, coordinateChain, 0, penultimate, "task-id")
	if rejected == nil || rejected.reason != "choice_set_shortcut" {
		t.Fatalf("a last coordinate property pool was not rejected: %+v", rejected)
	}

	rangeChain := []evaluatedClue{{fact: factSpec{check: iocontracts.ClueCheck{
		Property: &iocontracts.PropertyCheck{
			Measurement: "centroid_x",
			Comparator:  "between",
			Range:       &iocontracts.ValueRange{Minimum: "-3", Maximum: "3"},
		},
	}}}}
	if _, _, rejected := pass.buildChoicePool(projected, rangeChain, 0, penultimate, "task-id"); rejected == nil || rejected.reason != "choice_set_shortcut" {
		t.Fatalf("a last coordinate range pool was not rejected: %+v", rejected)
	}

	areaChain := []evaluatedClue{{fact: factSpec{check: propertyCheck("area", "gt", "1")}}}
	if _, _, rejected := pass.buildChoicePool(projected, areaChain, 0, penultimate, "task-id"); rejected != nil && rejected.reason == "choice_set_shortcut" {
		t.Fatalf("a non-coordinate property against identity choices was read as a coordinate leak: %+v", rejected)
	}

	earlierCoordinate := []evaluatedClue{
		{fact: factSpec{check: propertyCheck("centroid_z", "lt", "-21.25")}},
		{fact: factSpec{check: propertyCheck("area", "gt", "1")}},
	}
	if _, _, rejected := pass.buildChoicePool(projected, earlierCoordinate, 0, penultimate, "task-id"); rejected != nil && rejected.reason == "choice_set_shortcut" {
		t.Fatalf("an earlier coordinate property was read as a last-clue leak: %+v", rejected)
	}
}

func propertyCheck(measurement, comparator, threshold string) iocontracts.ClueCheck {
	return iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: measurement,
		Comparator:  comparator,
		Threshold:   &threshold,
	}}
}
