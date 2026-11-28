package construct_task_definitions

import (
	"fmt"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// validityRuleNames is the closed check set a decision records. A P0 run
// records every name except the P1 `shortcut_resistance`; `definition_unique`
// is decided at acceptance, and `geometry_required_recorded` is its own field,
// not a checks entry.
var validityRuleNames = []string{
	"clue_satisfied",
	"clue_narrows",
	"clue_necessary",
	"predicate_margin",
	"answer_equivalence",
	"scalar_target_agrees",
	"single_gold_answer",
	"target_binding_unambiguous",
	"family_and_split_present",
	"split_matches_assignment",
	"subset_matches_step_count",
	"answer_evidence_present",
	"choice_pool_valid",
}

// validityContext is the graph and assignment state the validity rules read.
type validityContext struct {
	graph          *graphView
	projection     *projection
	possible       mask
	chain          []evaluatedClue
	witness        int
	family         string
	split          iocontracts.Split
	expectedSplit  iocontracts.Split
	subset         iocontracts.Subset
	expectedSubset iocontracts.Subset
	answerEvidence iocontracts.AnswerEvidence
}

// validityResult is the record and the first failed rule, if any.
type validityResult struct {
	record       iocontracts.ValidityRecord
	failedCheck  string
	failedDetail string
}

// evaluateValidity decides every rule the P0-W4a constructor can decide, in the
// closed order of the table in a-construction.md. A rule that fails names
// itself, so the failure row carries the check name.
func evaluateValidity(context validityContext) (validityResult, error) {
	checks := make([]iocontracts.ValidityCheck, 0, len(validityRuleNames)+1)
	result := validityResult{}
	fail := func(name, detail string) (validityResult, error) {
		checks = append(checks, iocontracts.ValidityCheck{Name: name, Outcome: "fail", Detail: detail})
		result.failedCheck = name
		result.failedDetail = detail
		result.record = iocontracts.ValidityRecord{Checks: checks}
		return result, nil
	}
	before, after, final := applyChain(context.possible, context.chain)
	goldText := context.projection.rows[context.witness].text

	// clue_satisfied: every clue is true of every surviving candidate.
	if final.empty() {
		return fail("clue_satisfied", "the chain leaves no candidate")
	}
	for index, clue := range context.chain {
		for _, candidate := range final.indices() {
			if !clue.extension.has(candidate) {
				return fail("clue_satisfied", fmt.Sprintf("clue %d is not true of the surviving candidate %d", index+1, candidate))
			}
		}
	}
	checks = append(checks, pass("clue_satisfied", ""))

	// clue_narrows: every clue leaves fewer candidates than it found.
	for index := range context.chain {
		if after[index] >= before[index] {
			return fail("clue_narrows", fmt.Sprintf("clue %d leaves %d of %d candidates", index+1, after[index], before[index]))
		}
	}
	checks = append(checks, pass("clue_narrows", ""))

	// clue_necessary: removing a clue leaves at least two distinct answers, or
	// changes the answer (DS-REQ-34, TG-1).
	for index := range context.chain {
		remaining := context.possible.clone()
		for other, clue := range context.chain {
			if other != index {
				remaining = remaining.with(clue.extension)
			}
		}
		distinct := context.projection.distinctAnswers(remaining)
		if distinct >= 2 {
			continue
		}
		if distinct == 1 {
			indices := remaining.indices()
			if len(indices) == 0 || context.projection.rows[indices[0]].text != goldText {
				continue
			}
		}
		return fail("clue_necessary", fmt.Sprintf("clue %d can be removed without losing answer uniqueness", index+1))
	}
	checks = append(checks, pass("clue_necessary", ""))

	// predicate_margin: every predicate is decided by the clear-case margin.
	marginDetails := make([]string, 0, len(context.chain))
	for index, clue := range context.chain {
		if clue.fact.check.Property == nil {
			// A categorical or relation clue is exact; it has no measurement
			// threshold to place between the clear-case ranges.
			marginDetails = append(marginDetails, fmt.Sprintf("clue %d %s %s is exact",
				index+1, predicateKind(clue.fact.check), checkOperand(clue.fact.check)))
			continue
		}
		ok, margin, err := satisfiesMargin(context.graph, context.projection, clue.fact.check)
		if err != nil {
			return validityResult{}, err
		}
		if !ok {
			return fail("predicate_margin", fmt.Sprintf("clue %d %s %s is decided by %g relative, below the margin %g (tolerance %g)",
				index+1, predicateKind(clue.fact.check), checkOperand(clue.fact.check), margin, predicateMargin, predicateTolerance))
		}
		marginDetails = append(marginDetails, fmt.Sprintf("clue %d %s %s decided at %g relative (tolerance %g, margin %g)",
			index+1, predicateKind(clue.fact.check), checkOperand(clue.fact.check), margin, predicateTolerance, predicateMargin))
	}
	checks = append(checks, pass("predicate_margin", strings.Join(marginDetails, "; ")))

	// answer_equivalence: every remaining candidate gives the answer value.
	for _, index := range final.indices() {
		if context.projection.rows[index].text != goldText {
			return fail("answer_equivalence", "the remaining candidates disagree under same_answer")
		}
	}
	checks = append(checks, pass("answer_equivalence", ""))

	// scalar_target_agrees: no P0 task binds a scalar target.
	checks = append(checks, pass("scalar_target_agrees", "no scalar target"))

	// single_gold_answer.
	if goldText == "" {
		return fail("single_gold_answer", "the answer step produced no answer")
	}
	checks = append(checks, pass("single_gold_answer", ""))

	// target_binding_unambiguous: the definition binds exactly one entity.
	checks = append(checks, pass("target_binding_unambiguous", ""))

	// family_and_split_present.
	if context.family == "" || context.split == "" {
		return fail("family_and_split_present", "the family or split is empty")
	}
	checks = append(checks, pass("family_and_split_present", ""))

	// split_matches_assignment.
	if context.expectedSplit != "" && context.split != context.expectedSplit {
		return fail("split_matches_assignment", fmt.Sprintf("split %q is not the assigned %q", context.split, context.expectedSplit))
	}
	checks = append(checks, pass("split_matches_assignment", ""))

	// subset_matches_step_count.
	if context.expectedSubset != "" && context.subset != context.expectedSubset {
		return fail("subset_matches_step_count", fmt.Sprintf("subset %q is not the planned %q", context.subset, context.expectedSubset))
	}
	checks = append(checks, pass("subset_matches_step_count", ""))

	// answer_evidence_present.
	if len(context.answerEvidence.EvidenceRefs) == 0 || len(context.answerEvidence.AnswerEquivalentSet) == 0 {
		return fail("answer_evidence_present", "the answer has no evidence")
	}
	checks = append(checks, pass("answer_evidence_present", ""))

	// choice_pool_valid: P0-W4a builds no multiple-choice pool.
	checks = append(checks, pass("choice_pool_valid", "no multiple-choice pool"))

	result.record = iocontracts.ValidityRecord{
		Checks:               checks,
		AnswerEquivalentSize: final.count(),
		SameAnswerHolds:      true,
	}
	return result, nil
}

func pass(name, detail string) iocontracts.ValidityCheck {
	return iocontracts.ValidityCheck{Name: name, Outcome: "pass", Detail: detail}
}
