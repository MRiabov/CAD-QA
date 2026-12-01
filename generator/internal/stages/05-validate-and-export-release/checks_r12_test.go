package validate_and_export_release

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// categoryTable returns n rows distributed over the five target categories.
func categoryTable(counts map[iocontracts.TargetCategory]int) iocontracts.ReleaseTable {
	table := iocontracts.ReleaseTable{}
	index := 0
	for _, category := range []iocontracts.TargetCategory{
		iocontracts.TargetEdge, iocontracts.TargetFace, iocontracts.TargetRegion,
		iocontracts.TargetVertex, iocontracts.TargetOperation,
	} {
		for entry := 0; entry < counts[category]; entry++ {
			row := baseRow("c"+string(rune('a'+index)), 1)
			row.TargetCategory = category
			table = append(table, row)
			index++
		}
	}
	return table
}

func categorySupport() []iocontracts.TaskReasoningStepSupportRow {
	support := []iocontracts.TaskReasoningStepSupportRow{}
	for _, category := range []iocontracts.TargetCategory{
		iocontracts.TargetEdge, iocontracts.TargetFace, iocontracts.TargetRegion,
		iocontracts.TargetVertex, iocontracts.TargetOperation,
	} {
		support = append(support, supportRow(iocontracts.SupportTargetCategory, string(category), 1, true, ""))
	}
	return support
}

// TestTargetCategoryShareCap pins the enabled R-12 target category row: the cap
// is 25% of the release, a value inside it passes, and a value above it is an
// enforced miss that blocks the export.
func TestTargetCategoryShareCap(t *testing.T) {
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMaximum(
			check("target_category_share_cap", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "target_category", shared.CheckDispositionEnforced),
			"0.25",
		),
	}}
	balanced := categoryTable(map[iocontracts.TargetCategory]int{
		iocontracts.TargetEdge: 2, iocontracts.TargetFace: 2, iocontracts.TargetRegion: 2,
		iocontracts.TargetVertex: 2, iocontracts.TargetOperation: 2,
	})
	evaluation, err := evaluate(t, balanced, categorySupport(), policy)
	if err != nil {
		t.Fatalf("an exact 25%% cap blocked the export: %v", err)
	}
	if got := outcomeOf(t, evaluation, "target_category_share_cap", "release", string(iocontracts.TargetEdge)); got != iocontracts.CheckOutcomePass {
		t.Fatalf("edge at 2 of 10 = %q, want pass", got)
	}

	skewed := categoryTable(map[iocontracts.TargetCategory]int{
		iocontracts.TargetEdge: 3, iocontracts.TargetFace: 1, iocontracts.TargetRegion: 2,
		iocontracts.TargetVertex: 2, iocontracts.TargetOperation: 2,
	})
	if _, err := evaluate(t, skewed, categorySupport(), policy); err == nil {
		t.Fatal("an enforced edge miss did not block the export")
	}
	if got := rowsOutcome(t, skewed, categorySupport(), policy, "target_category_share_cap", string(iocontracts.TargetEdge)); got != iocontracts.CheckOutcomeMiss {
		t.Fatalf("edge at 3 of 10 = %q, want miss", got)
	}
}

// TestClueTypeShareCapIsInfeasible pins the one-sided infeasibility test: three
// clue types capped at 25% can cover only 75% of the clues, so the row is
// `infeasible` and does not block, rather than a silent pass. The P0 vocabulary
// has those three types; P1-W6 adds aggregation and provenance, and five types
// at 25% cover 125%, so the P1 row is feasible.
func TestClueTypeShareCapIsInfeasible(t *testing.T) {
	table := iocontracts.ReleaseTable{}
	support := []iocontracts.TaskReasoningStepSupportRow{}
	for index, clueType := range []iocontracts.ClueType{
		iocontracts.ClueComparison, iocontracts.ClueProperty, iocontracts.ClueRelation,
	} {
		support = append(support, supportRow(iocontracts.SupportClueType, string(clueType), 1, true, ""))
		for occurrence := 0; occurrence < 3; occurrence++ {
			row := baseRow("clue"+string(rune('a'+index*3+occurrence)), 1)
			row.ClueTypes = []iocontracts.ClueType{clueType}
			table = append(table, row)
		}
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMaximum(
			check("clue_type_share_cap", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "clue_type", shared.CheckDispositionEnforced),
			"0.25",
		),
	}}
	evaluation, err := evaluate(t, table, support, policy)
	if err != nil {
		t.Fatalf("an infeasible clue type cap blocked the export: %v", err)
	}
	if got := outcomeOf(t, evaluation, "clue_type_share_cap", "release", string(iocontracts.ClueComparison)); got != iocontracts.CheckOutcomeInfeasible {
		t.Fatalf("three clue types at 25%% = %q, want infeasible", got)
	}
}

// TestAnswerMeaningShareRange pins the enabled answer meaning row: 1% to 10%
// over the release. The interval is feasible with twelve meanings over twenty
// tasks, and a meaning above 10% is an enforced miss.
func TestAnswerMeaningShareRange(t *testing.T) {
	meanings := []iocontracts.AnswerMeaning{
		iocontracts.AnswerIdentity, iocontracts.AnswerVolume, iocontracts.AnswerArea,
		iocontracts.AnswerLength, iocontracts.AnswerDistance, iocontracts.AnswerAngle,
		iocontracts.AnswerCount, iocontracts.AnswerMembership, iocontracts.AnswerPosition,
		iocontracts.AnswerExtent, iocontracts.AnswerMaterialChange, iocontracts.AnswerTopologyChange,
	}
	support := []iocontracts.TaskReasoningStepSupportRow{}
	for _, meaning := range meanings {
		support = append(support, supportRow(iocontracts.SupportAnswerMeaning, string(meaning), 1, true, ""))
	}
	table := iocontracts.ReleaseTable{}
	index := 0
	add := func(meaning iocontracts.AnswerMeaning, count int) {
		for entry := 0; entry < count; entry++ {
			row := baseRow("m"+string(rune('a'+index)), 1)
			row.AnswerMeaning = meaning
			table = append(table, row)
			index++
		}
	}
	// Twenty tasks: position takes four (20%); five other meanings take two and
	// six take one, so the other interval rows stay inside 1-10%.
	add(iocontracts.AnswerPosition, 4)
	added := 0
	for _, meaning := range meanings {
		if meaning == iocontracts.AnswerPosition {
			continue
		}
		count := 1
		if added < 5 {
			count = 2
			added++
		}
		add(meaning, count)
	}

	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMaximum(
			withMinimum(
				check("answer_meaning_share_range", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "answer_meaning", shared.CheckDispositionEnforced),
				"0.01",
			),
			"0.10",
		),
	}}
	if _, err := evaluate(t, table, support, policy); err == nil {
		t.Fatal("an enforced position miss did not block the export")
	}
	row := rowsRow(t, table, support, policy, "answer_meaning_share_range", string(iocontracts.AnswerPosition))
	if row.Outcome != iocontracts.CheckOutcomeMiss {
		t.Fatalf("position at 4 of 20 = %q, want miss", row.Outcome)
	}
	if row.MaximumCount == nil || *row.MaximumCount != 2 {
		t.Fatalf("maximum_count = %v, want 2 (floor 0.10 * 20)", row.MaximumCount)
	}
}

// evaluateRows runs the checks without the accepted-miss gate, so a test can
// inspect the miss row that blocked EvaluateChecks.
func evaluateRows(t *testing.T, table iocontracts.ReleaseTable, support []iocontracts.TaskReasoningStepSupportRow, policy shared.CheckPolicy) []iocontracts.CheckReportRow {
	t.Helper()
	rows, err := EvaluateChecksRows(CheckInput{
		Table:   table,
		Support: support,
		Scope:   iocontracts.ScopeP0,
		Balance: testBalance(),
		Policy:  policy,
	})
	if err != nil {
		t.Fatalf("evaluate rows: %v", err)
	}
	return rows
}

func rowsOutcome(t *testing.T, table iocontracts.ReleaseTable, support []iocontracts.TaskReasoningStepSupportRow, policy shared.CheckPolicy, checkID, value string) iocontracts.CheckOutcome {
	t.Helper()
	return rowsRow(t, table, support, policy, checkID, value).Outcome
}

func rowsRow(t *testing.T, table iocontracts.ReleaseTable, support []iocontracts.TaskReasoningStepSupportRow, policy shared.CheckPolicy, checkID, value string) iocontracts.CheckReportRow {
	t.Helper()
	for _, row := range evaluateRows(t, table, support, policy) {
		if row.CheckID == checkID && row.Value == value {
			return row
		}
	}
	t.Fatalf("no report row for %s/%s", checkID, value)
	return iocontracts.CheckReportRow{}
}
