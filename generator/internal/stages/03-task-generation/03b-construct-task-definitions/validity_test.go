package construct_task_definitions

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bValidityRecordIsComplete pins the closed validity-record set and
// independently re-evaluates every rule an accepted definition decides.
func Test03bValidityRecordIsComplete(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMinZ}},
		{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane, positions: []iocontracts.FramePosition{iocontracts.PositionMaxX}},
		{area: 200, faceSurfaceKind: iocontracts.FaceSurfaceCylinder, positions: []iocontracts.FramePosition{iocontracts.PositionMaxZ}},
	})
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 7, 0, testConstructionLimits)
	projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
	accepted := 0
	for witness := range projected.rows {
		definition, rejected, err := pass.constructWitness(projected, witness, 1)
		if err != nil {
			t.Fatalf("construct witness %d: %v", witness, err)
		}
		if rejected != nil {
			t.Logf("witness %d rejected as %s: %s", witness, rejected.reason, rejected.detail)
			continue
		}
		accepted++
		assertValidityRecordComplete(t, graph, projected, definition)
	}
	if accepted == 0 {
		t.Fatalf("no accepted definition to check")
	}
}

// assertValidityRecordComplete checks the record's closed set and recomputes
// each rule from the graph and the typed clues, so a constructor that records a
// pass it did not earn fails here.
func assertValidityRecordComplete(t *testing.T, graph *graphView, projected *projection, definition iocontracts.TaskDefinition) {
	t.Helper()
	checks := map[string]iocontracts.ValidityCheck{}
	for _, check := range definition.ValidityRecord.Checks {
		if _, ok := checks[check.Name]; ok {
			t.Fatalf("validity check %q appears twice", check.Name)
		}
		checks[check.Name] = check
	}
	for _, name := range validityRuleNames {
		check, ok := checks[name]
		if !ok {
			t.Fatalf("validity record is missing %q", name)
		}
		if check.Outcome != "pass" {
			t.Fatalf("validity check %q is %q, want pass", name, check.Outcome)
		}
	}
	if _, ok := checks["definition_unique"]; !ok {
		t.Fatalf("validity record is missing definition_unique")
	}
	if _, ok := checks["geometry_required_recorded"]; ok {
		t.Fatalf("geometry_required_recorded is a field rule, not a checks entry")
	}
	if _, ok := checks["shortcut_resistance"]; ok {
		t.Fatalf("a P0 run recorded the P1 shortcut_resistance check")
	}

	chain := make([]evaluatedClue, len(definition.TaskClues))
	for index, clue := range definition.TaskClues {
		extension, err := evaluateCheck(graph, projected, clue.Check)
		if err != nil {
			t.Fatalf("clue %d does not evaluate: %v", index+1, err)
		}
		chain[index] = evaluatedClue{fact: factSpec{clueType: clue.ClueType, check: clue.Check}, extension: extension}
	}
	possible := projected.all()
	before, after, final := applyChain(possible, chain)
	gold := goldTextOf(definition)

	// clue_satisfied
	for index, clue := range chain {
		for _, candidate := range final.indices() {
			if !clue.extension.has(candidate) {
				t.Fatalf("clue %d is not true of the surviving candidate %d", index+1, candidate)
			}
		}
	}

	// clue_narrows and the recorded counts.
	for index, clue := range definition.TaskClues {
		if after[index] >= before[index] {
			t.Fatalf("clue %d leaves %d of %d candidates", index+1, after[index], before[index])
		}
		if clue.Result.BeforeCount != before[index] || clue.Result.AfterCount != after[index] {
			t.Fatalf("clue %d records %d -> %d, the graph computes %d -> %d",
				index+1, clue.Result.BeforeCount, clue.Result.AfterCount, before[index], after[index])
		}
	}

	// clue_necessary.
	for skipped := range chain {
		remaining := possible.clone()
		for index, clue := range chain {
			if index != skipped {
				remaining = remaining.with(clue.extension)
			}
		}
		distinct := projected.distinctAnswers(remaining)
		if distinct >= 2 {
			continue
		}
		if distinct == 1 {
			indices := remaining.indices()
			if len(indices) > 0 && projected.rows[indices[0]].text != gold {
				continue
			}
		}
		t.Fatalf("clue %d can be removed without losing answer uniqueness", skipped+1)
	}

	// predicate_margin and its detail.
	marginDetail := checks["predicate_margin"].Detail
	for index, clue := range definition.TaskClues {
		ok, margin, err := satisfiesMargin(graph, projected, clue.Check, nil)
		if err != nil {
			t.Fatalf("clue %d margin: %v", index+1, err)
		}
		if !ok {
			t.Fatalf("clue %d is decided by %g relative, below the margin", index+1, margin)
		}
		if clue.Check.Property != nil {
			if !strings.Contains(marginDetail, "property") ||
				!strings.Contains(marginDetail, checkOperand(clue.Check)) ||
				!strings.Contains(marginDetail, "tolerance") ||
				!strings.Contains(marginDetail, "margin") {
				t.Fatalf("predicate_margin detail %q does not name the predicate, operand, and ranges", marginDetail)
			}
		}
	}

	// answer_equivalence.
	for _, index := range final.indices() {
		if projected.rows[index].text != gold {
			t.Fatalf("the remaining candidates disagree under same_answer")
		}
	}

	// single_gold_answer, answer evidence, and the answer-equivalent set.
	if gold == "" {
		t.Fatalf("the answer step produced no answer")
	}
	if len(definition.AnswerEvidence.EvidenceRefs) == 0 {
		t.Fatalf("the answer has no evidence reference")
	}
	if len(definition.AnswerEvidence.AnswerEquivalentSet) != final.count() {
		t.Fatalf("the answer-equivalent set holds %d entries, the chain leaves %d candidates",
			len(definition.AnswerEvidence.AnswerEquivalentSet), final.count())
	}
	if definition.ValidityRecord.AnswerEquivalentSize != final.count() {
		t.Fatalf("validity answer_equivalent_size = %d, the chain leaves %d", definition.ValidityRecord.AnswerEquivalentSize, final.count())
	}
	if !definition.ValidityRecord.SameAnswerHolds {
		t.Fatalf("same_answer_holds is false")
	}

	// target_binding_unambiguous, family_and_split_present, split/subset, and
	// geometry_required_recorded.
	if definition.TargetBinding.EntityKey == nil {
		t.Fatalf("the target binding does not resolve to an entity")
	}
	if definition.CadevolveProgramFamilyID == "" || definition.Split == "" {
		t.Fatalf("the family or split is empty")
	}
	if definition.Subset == "" {
		t.Fatalf("the subset is empty")
	}
	if definition.GeometryRequired != geometryRequired(definition.TaskClues, definition.AnswerMeaning) {
		t.Fatalf("geometry_required = %t, the solution sequence computes %t",
			definition.GeometryRequired, geometryRequired(definition.TaskClues, definition.AnswerMeaning))
	}
}
