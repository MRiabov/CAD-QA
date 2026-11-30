package validate_and_export_release

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// withSplits narrows a per_split check to the named splits.
func withSplits(check shared.ReleaseCheck, splits ...shared.Split) shared.ReleaseCheck {
	check.Splits = splits
	return check
}

// TestPerSplitCoverageUnionsSteps pins the per-split coverage rule: a value is
// covered in the split when any step count in that split carries it, and the
// release is not the measured population.
func TestPerSplitCoverageUnionsSteps(t *testing.T) {
	table := iocontracts.ReleaseTable{
		testRow("t1", 1, iocontracts.FormatNumber),
		testRow("t2", 2, iocontracts.FormatNumber),
		trainRow("r1", 1, iocontracts.FormatInteger),
	}
	support := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatInteger), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), 2, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatInteger), 2, true, ""),
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withSplits(
			check("test_format_coverage", shared.CheckArithmeticCoverage, shared.CheckScopePerSplit, "answer_format", shared.CheckDispositionReported),
			shared.SplitTest,
		),
	}}
	evaluation, err := evaluate(t, table, support, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	row := rowOf(t, evaluation, "test_format_coverage", "split_test", "")
	if row.Outcome != iocontracts.CheckOutcomeMiss {
		t.Fatalf("test split outcome = %q, want miss", row.Outcome)
	}
	if len(row.Missing) != 1 || row.Missing[0] != string(iocontracts.FormatInteger) {
		t.Fatalf("missing = %v, want [integer]", row.Missing)
	}
	for _, reportRow := range evaluation.Checks {
		if reportRow.Scope == "split_train" {
			t.Fatalf("splits: [test] emitted a %s row", reportRow.Scope)
		}
	}
}

// TestPerSplitStepShareCatchesOmittedStep pins the check that per-split
// coverage cannot replace: a split whose rows are all one step count misses its
// step mix even though every supported value is present.
func TestPerSplitStepShareCatchesOmittedStep(t *testing.T) {
	table := iocontracts.ReleaseTable{
		testRow("t1", 1, iocontracts.FormatNumber),
		testRow("t2", 1, iocontracts.FormatNumber),
	}
	support := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), 1, true, ""),
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withSplits(
			withTarget(
				withTolerance(
					check("test_step_share", shared.CheckArithmeticShareTarget, shared.CheckScopePerSplit, "task_reasoning_step_count", shared.CheckDispositionReported),
					"release.share_tolerance",
				),
				"task_reasoning_step_share",
			),
			shared.SplitTest,
		),
	}}
	evaluation, err := evaluate(t, table, support, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got := outcomeOf(t, evaluation, "test_step_share", "split_test", "1"); got != iocontracts.CheckOutcomeMiss {
		t.Fatalf("step 1 outcome = %q, want miss", got)
	}
	if got := outcomeOf(t, evaluation, "test_step_share", "split_test", "3"); got != iocontracts.CheckOutcomeMiss {
		t.Fatalf("step 3 outcome = %q, want miss", got)
	}
}

// TestPerSplitDefaultMeasuresEverySplit pins the default split set and the
// per-split count floor.
func TestPerSplitDefaultMeasuresEverySplit(t *testing.T) {
	table := iocontracts.ReleaseTable{
		trainRow("r1", 1, iocontracts.FormatNumber),
		validationRow("v1", 1, iocontracts.FormatNumber),
		testRow("t1", 1, iocontracts.FormatNumber),
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMinimum(
			check("per_split_count", shared.CheckArithmeticCountFloor, shared.CheckScopePerSplit, "task_count", shared.CheckDispositionReported),
			"2",
		),
	}}
	evaluation, err := evaluate(t, table, nil, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	for _, split := range []string{"train", "validation", "test"} {
		row := rowOf(t, evaluation, "per_split_count", "split_"+split, "")
		if row.Count == nil || *row.Count != 1 {
			t.Fatalf("split_%s count = %v, want 1", split, row.Count)
		}
		if row.Outcome != iocontracts.CheckOutcomeMiss {
			t.Fatalf("split_%s outcome = %q, want miss", split, row.Outcome)
		}
	}
}

// TestPerSplitRejectsPartitioningDimensions pins the policy error: a split is
// the population per_split partitions, and a capability belongs to accepted
// graphs, not to a release split.
func TestPerSplitRejectsPartitioningDimensions(t *testing.T) {
	for _, dimension := range []string{"split", "extraction_capability"} {
		policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
			check("bad", shared.CheckArithmeticCountFloor, shared.CheckScopePerSplit, dimension, shared.CheckDispositionReported),
		}}
		if _, err := evaluate(t, iocontracts.ReleaseTable{testRow("t1", 1, iocontracts.FormatNumber)}, nil, policy); err == nil {
			t.Fatalf("per_split on %q was accepted", dimension)
		} else if !strings.Contains(err.Error(), dimension) {
			t.Fatalf("error does not name %q: %v", dimension, err)
		}
	}
}

func testRow(id string, step int, format iocontracts.AnswerFormat) iocontracts.ReleaseRow {
	row := baseRow(id, step)
	row.Split = iocontracts.SplitTest
	row.AnswerFormat = format
	return row
}

func trainRow(id string, step int, format iocontracts.AnswerFormat) iocontracts.ReleaseRow {
	row := baseRow(id, step)
	row.Split = iocontracts.SplitTrain
	row.AnswerFormat = format
	return row
}

func validationRow(id string, step int, format iocontracts.AnswerFormat) iocontracts.ReleaseRow {
	row := baseRow(id, step)
	row.Split = iocontracts.SplitValidation
	row.AnswerFormat = format
	return row
}
