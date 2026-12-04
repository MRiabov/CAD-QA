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
	parallelGraphTest(t)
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

// Test03bRankFactsExcludeTheAnswerMeasurementAggregation pins the rank
// shortcut: the last clue identifies the target in the penultimate set, so an
// aggregation on the answer's own ordering measurement would state the answer
// position from its ordinal and the set size. A rank projection keeps its other
// facts, and a volume answer still carries the volume aggregation
// (task-structure.md section 2.2).
func Test03bRankFactsExcludeTheAnswerMeasurementAggregation(t *testing.T) {
	const programText = "import cadquery as cq\n\nwp1 = cq.Workplane(\"XY\")\nwp2 = wp1.box(100, 50, 20)\nwp3 = wp2.faces(\">Z\")\nwp4 = wp3.workplane()\nwp5 = wp4.hole(4)\nwp6 = wp5.faces(\">Z\")\nwp7 = wp6.workplane()\nwp8 = wp7.rect(10, 4)\nwp9 = wp8.cutThruAll()\nresult = wp9\n"
	directory, program := buildGraphForScope(t, programText, iocontracts.ScopeP1)
	graph, err := loadGraph(directory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	ranked, err := projectAnswers(graph, iocontracts.TargetFeature, iocontracts.AnswerRank, iocontracts.FormatInteger)
	if err != nil {
		t.Fatalf("project rank answers: %v", err)
	}
	if ranked.size() != 2 {
		t.Fatalf("feature rank projection has %d candidates, want 2", ranked.size())
	}
	rankSpecs, err := factSpecs(graph, ranked)
	if err != nil {
		t.Fatalf("feature rank facts: %v", err)
	}
	for _, spec := range rankSpecs {
		if spec.check.Aggregation != nil {
			t.Fatalf("a rank answer's fact set carries a %s aggregation", spec.check.Aggregation.Measurement)
		}
	}

	volume, err := projectAnswers(graph, iocontracts.TargetFeature, iocontracts.AnswerVolume, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project volume answers: %v", err)
	}
	volumeSpecs, err := factSpecs(graph, volume)
	if err != nil {
		t.Fatalf("feature volume facts: %v", err)
	}
	aggregations := 0
	for _, spec := range volumeSpecs {
		if spec.check.Aggregation != nil {
			aggregations++
		}
	}
	if aggregations == 0 {
		t.Fatal("a volume answer lost its feature aggregation facts")
	}
}

// Test03bFeatureRankChainDoesNotEndInAVolumeAggregation pins the review
// defect: a feature rank task used the second-smallest removed-material volume
// as its last clue, which stated the answer position for a two-feature ranked
// set. The same program may now yield no feature rank task, because removing
// the aggregation exposes the ranked set; what it must never yield is a chain
// that carries a volume aggregation.
func Test03bFeatureRankChainDoesNotEndInAVolumeAggregation(t *testing.T) {
	const programText = `import cadquery as cq

wp1 = cq.Workplane("XY")
wp2 = wp1.rect(200, 113)
wp3 = wp2.extrude(32)
wp4 = wp3.faces(">Z")
wp5 = wp4.workplane()
wp6 = wp5.pushPoints(
    [
        [-83, -19],
        [-83, 19],
        [-28, -19],
        [-28, 19],
        [28, -19],
        [28, 19],
        [83, -19],
        [83, 19],
    ]
)
wp7 = wp6.hole(3)
wp8 = cq.Workplane("YZ")
wp9 = wp8.rect(52, 78)
wp10 = wp9.extrude(17)
wp11 = wp10.faces("<X")
wp12 = wp11.workplane()
wp13 = wp12.rect(32, 6)
wp14 = wp13.cutThruAll()
wp15 = cq.Workplane("YZ")
wp16 = wp15.rect(87, 35)
wp17 = wp16.extrude(17)
wp18 = wp17.faces(">X")
wp19 = wp18.workplane()
wp20 = wp19.hole(3)
wp21 = wp20.faces(">X")
wp22 = wp21.workplane()
wp23 = wp22.rect(32, 6)
wp24 = wp23.cutThruAll()
wp25 = wp7.union(wp14)
wp26 = wp25.union(wp24)
result = wp26
`
	directory, program := buildGraphForScope(t, programText, iocontracts.ScopeP1)
	graph, err := loadGraph(directory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	ranked, err := projectAnswers(graph, iocontracts.TargetFeature, iocontracts.AnswerRank, iocontracts.FormatInteger)
	if err != nil {
		t.Fatalf("project rank answers: %v", err)
	}
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           directory,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
	pass.scope = iocontracts.ScopeP1
	for witness := range ranked.rows {
		definition, rejected, err := pass.constructWitness(ranked, witness, 2)
		if err != nil {
			t.Fatalf("construct feature rank witness %d: %v", witness, err)
		}
		if rejected != nil {
			continue
		}
		for _, clue := range definition.TaskClues {
			if clue.Check.Aggregation != nil && clue.Check.Aggregation.Measurement == measurementVolume {
				t.Fatal("a feature rank chain carries a removed-material volume aggregation")
			}
		}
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
