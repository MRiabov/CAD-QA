package validate_and_export_release

import (
	"fmt"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestStepShareNormalizesTheInScopeTarget pins release-checks.md's bound rule: a
// P0 release compares the 1-5 weights normalized to one. The fixture follows the
// normalized mix (3/6/18/15/9 of 51) with the raw mapping in the policy, so a
// raw comparison would miss every step.
func TestStepShareNormalizesTheInScopeTarget(t *testing.T) {
	table := iocontracts.ReleaseTable{}
	index := 0
	for step, count := range map[int]int{1: 3, 2: 6, 3: 18, 4: 15, 5: 9} {
		for occurrence := 0; occurrence < count; occurrence++ {
			row := baseRow(fmt.Sprintf("t%d", index), step)
			row.GoldAnswer.NumberText = stringPointer(fmt.Sprintf("%d", index))
			table = append(table, row)
			index++
		}
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withTarget(
			withTolerance(
				check("step_share", shared.CheckArithmeticShareTarget, shared.CheckScopeRelease, "task_reasoning_step_count", shared.CheckDispositionEnforced),
				"release.share_tolerance",
			),
			"task_reasoning_step_share",
		),
	}}
	evaluation, err := evaluate(t, table, nil, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	for step, minimum := range map[string]int{"1": 3, "3": 18, "5": 9} {
		for _, row := range evaluation.Checks {
			if row.CheckID != "step_share" || row.Value != step {
				continue
			}
			if row.Outcome != iocontracts.CheckOutcomePass {
				t.Fatalf("step %s outcome = %q, want pass", step, row.Outcome)
			}
			if row.MinimumCount == nil || *row.MinimumCount != minimum {
				t.Fatalf("step %s minimum = %v, want %d", step, row.MinimumCount, minimum)
			}
		}
	}
}
