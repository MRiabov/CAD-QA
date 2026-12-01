package validate_and_export_release

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestCheckOutcomes pins test_05_check_outcomes: a pass, a reported miss, and
// a not_applicable row proceed, and an enforced miss blocks.
func TestCheckOutcomes(t *testing.T) {
	table := iocontracts.ReleaseTable{baseRow("t1", 1)}
	support := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportTargetCategory, string(iocontracts.TargetFace), 1, true, ""),
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		check("coverage_pass", shared.CheckArithmeticCoverage, shared.CheckScopePerStep, "target_category", shared.CheckDispositionEnforced),
		withMinimum(check("reported_miss", shared.CheckArithmeticCountFloor, shared.CheckScopeRelease, "task_count", shared.CheckDispositionReported), "100"),
		check("not_applicable", shared.CheckArithmeticCoverage, shared.CheckScopePerStep, "answer_format", shared.CheckDispositionEnforced),
	}}

	evaluation, err := evaluate(t, table, support, policy)
	if err != nil {
		t.Fatalf("a reported miss blocked the export: %v", err)
	}
	if got := outcomeOf(t, evaluation, "coverage_pass", "step_1", ""); got != iocontracts.CheckOutcomePass {
		t.Fatalf("coverage_pass outcome = %q, want pass", got)
	}
	if got := outcomeOf(t, evaluation, "reported_miss", "release", ""); got != iocontracts.CheckOutcomeMiss {
		t.Fatalf("reported_miss outcome = %q, want miss", got)
	}
	if got := outcomeOf(t, evaluation, "not_applicable", "step_1", ""); got != iocontracts.CheckOutcomeNotApplicable {
		t.Fatalf("not_applicable outcome = %q, want not_applicable", got)
	}

	policy.Checks[1].Disposition = shared.CheckDispositionEnforced
	if _, err := evaluate(t, table, support, policy); err == nil {
		t.Fatal("an enforced miss did not block the export")
	} else if !strings.Contains(err.Error(), "reported_miss") {
		t.Fatalf("the blocking error does not name the check: %v", err)
	}
}

// TestBoundConversion pins test_05_bound_conversion: a share becomes an integer
// count with the documented rounding, and 5% of 10,000 is exactly 500.
func TestBoundConversion(t *testing.T) {
	if got := shared.CeilShare(0.05, 10000); got != 500 {
		t.Fatalf("ceil(0.05 * 10000) = %d, want 500", got)
	}
	if got := shared.FloorShare(0.05, 10000); got != 500 {
		t.Fatalf("floor(0.05 * 10000) = %d, want 500", got)
	}

	table := iocontracts.ReleaseTable{}
	for index := 0; index < 10; index++ {
		row := baseRow("t"+string(rune('a'+index)), 1)
		if index < 2 {
			row.AnswerFormat = iocontracts.FormatInteger
			row.GoldAnswer = iocontracts.AnswerValue{ValueKind: "integer", Integer: int64Pointer(1)}
		}
		table = append(table, row)
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMaximum(
			withMinimum(check("format_share", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "answer_format", shared.CheckDispositionEnforced), "0.05"),
			"0.25",
		),
	}}
	formatSupport := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatInteger), 1, true, ""),
	}
	evaluation, err := evaluate(t, table, formatSupport, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	row := rowOf(t, evaluation, "format_share", "release", string(iocontracts.FormatInteger))
	if row.MinimumCount == nil || *row.MinimumCount != 1 {
		t.Fatalf("minimum_count = %v, want 1 (ceil 0.05 * 10)", row.MinimumCount)
	}
	if row.MaximumCount == nil || *row.MaximumCount != 2 {
		t.Fatalf("maximum_count = %v, want 2 (floor 0.25 * 10)", row.MaximumCount)
	}
	if row.Count == nil || *row.Count != 2 {
		t.Fatalf("count = %v, want 2", row.Count)
	}

	// A relative range uses the reference share, with a floor of one task.
	relative := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withAbove(withBelow(check("format_mix", shared.CheckArithmeticRelativeRange, shared.CheckScopeRelease, "answer_format", shared.CheckDispositionEnforced), "0.5"), "2"),
	}}
	relativeTable := iocontracts.ReleaseTable{}
	for index := 0; index < 9; index++ {
		row := baseRow("r"+string(rune('a'+index)), 1)
		switch {
		case index < 3:
			row.AnswerFormat = iocontracts.FormatNumber
		case index < 6:
			row.AnswerFormat = iocontracts.FormatInteger
		default:
			row.AnswerFormat = iocontracts.FormatBoolean
		}
		relativeTable = append(relativeTable, row)
	}
	support := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatInteger), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatBoolean), 1, true, ""),
	}
	evaluation, err = evaluate(t, relativeTable, support, relative)
	if err != nil {
		t.Fatalf("evaluate relative: %v", err)
	}
	relativeRow := rowOf(t, evaluation, "format_mix", "release", string(iocontracts.FormatNumber))
	if relativeRow.MinimumCount == nil || *relativeRow.MinimumCount != 2 {
		t.Fatalf("relative minimum_count = %v, want 2 (ceil 0.5 * 1/3 * 9)", relativeRow.MinimumCount)
	}
	if relativeRow.MaximumCount == nil || *relativeRow.MaximumCount != 6 {
		t.Fatalf("relative maximum_count = %v, want 6 (floor 2 * 1/3 * 9)", relativeRow.MaximumCount)
	}

	// A share target converts the target plus or minus the tolerance.
	target := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withTarget(withTolerance(check("split_share", shared.CheckArithmeticShareTarget, shared.CheckScopeRelease, "split", shared.CheckDispositionReported), "release.share_tolerance"), "release.splits"),
	}}
	evaluation, err = evaluate(t, table, nil, target)
	if err != nil {
		t.Fatalf("evaluate target: %v", err)
	}
	splitRow := rowOf(t, evaluation, "split_share", "release", string(shared.SplitTrain))
	if splitRow.Count == nil || *splitRow.Count != 10 {
		t.Fatalf("split count = %v, want 10", splitRow.Count)
	}
	if splitRow.MinimumCount == nil || *splitRow.MinimumCount != 7 {
		t.Fatalf("split minimum_count = %d, want 7 (ceil 0.69 * 10)", valueOrZero(splitRow.MinimumCount))
	}
	if splitRow.MaximumCount == nil || *splitRow.MaximumCount != 7 {
		t.Fatalf("split maximum_count = %d, want 7 (floor 0.71 * 10)", valueOrZero(splitRow.MaximumCount))
	}
}

// TestMeasuredValueSelection pins test_05_check_selector: value measures one value and
// minimum_value measures a cumulative tail; neither emits one row per value.
func TestMeasuredValueSelection(t *testing.T) {
	table := iocontracts.ReleaseTable{}
	for index := 0; index < 4; index++ {
		row := baseRow("t"+string(rune('a'+index)), index+1)
		row.GeometryRequired = index < 2
		table = append(table, row)
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMinimum(withValue(check("built_shape", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "geometry_required", shared.CheckDispositionEnforced), "true"), "0.5"),
		withMinimum(withMinimumValue(check("three_steps", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "task_reasoning_step_count", shared.CheckDispositionEnforced), "3"), "0.5"),
	}}
	evaluation, err := evaluate(t, table, nil, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	builtShapeRows := rowsFor(evaluation, "built_shape")
	if len(builtShapeRows) != 1 {
		t.Fatalf("built_shape emitted %d rows, want 1", len(builtShapeRows))
	}
	if builtShapeRows[0].Value != "true" || builtShapeRows[0].Count == nil || *builtShapeRows[0].Count != 2 {
		t.Fatalf("built_shape row = %+v, want value true and count 2", builtShapeRows[0])
	}
	stepRows := rowsFor(evaluation, "three_steps")
	if len(stepRows) != 1 {
		t.Fatalf("three_steps emitted %d rows, want 1", len(stepRows))
	}
	if stepRows[0].Value != "3" || stepRows[0].Count == nil || *stepRows[0].Count != 2 {
		t.Fatalf("three_steps row = %+v, want value 3 and count 2", stepRows[0])
	}
}

// TestCoverageRows pins test_05_coverage_rows: a coverage row carries the four
// value sets, and a release-scope coverage check is a policy error.
func TestCoverageRows(t *testing.T) {
	table := iocontracts.ReleaseTable{
		baseRow("t1", 1),
		unexpectedCategoryRow("t2", 1),
	}
	support := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportTargetCategory, string(iocontracts.TargetFace), 1, true, ""),
		supportRow(iocontracts.SupportTargetCategory, string(iocontracts.TargetSolidState), 1, true, ""),
		supportRow(iocontracts.SupportTargetCategory, string(iocontracts.TargetEdge), 1, false, iocontracts.SupportReasonTargetNotIdentifiable),
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		check("category_coverage", shared.CheckArithmeticCoverage, shared.CheckScopePerStep, "target_category", shared.CheckDispositionReported),
	}}
	evaluation, err := evaluate(t, table, support, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	row := rowOf(t, evaluation, "category_coverage", "step_1", "")
	if strings.Join(row.Supported, ",") != "face,solid_state" {
		t.Fatalf("supported = %v, want [face solid_state]", row.Supported)
	}
	if strings.Join(row.Observed, ",") != "face,vertex" {
		t.Fatalf("observed = %v, want [face vertex]", row.Observed)
	}
	if strings.Join(row.Missing, ",") != "solid_state" {
		t.Fatalf("missing = %v, want [solid_state]", row.Missing)
	}
	if strings.Join(row.Unexpected, ",") != "vertex" {
		t.Fatalf("unexpected = %v, want [vertex]", row.Unexpected)
	}
	if row.Outcome != iocontracts.CheckOutcomeMiss {
		t.Fatalf("outcome = %q, want miss", row.Outcome)
	}

	policy.Checks[0].Scope = shared.CheckScopeRelease
	if _, err := evaluate(t, table, support, policy); err == nil {
		t.Fatal("a release-scope coverage check was accepted")
	}
}

// TestReportIsSorted pins test_05_report_is_sorted: rows are ordered by check
// name, scope, and value, so two input orders produce the same bytes.
func TestReportIsSorted(t *testing.T) {
	table := iocontracts.ReleaseTable{
		unexpectedCategoryRow("t2", 1),
		baseRow("t1", 1),
	}
	support := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportTargetCategory, string(iocontracts.TargetFace), 1, true, ""),
		supportRow(iocontracts.SupportTargetCategory, string(iocontracts.TargetVertex), 1, true, ""),
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		check("zeta", shared.CheckArithmeticCoverage, shared.CheckScopePerStep, "target_category", shared.CheckDispositionReported),
		check("alpha", shared.CheckArithmeticCoverage, shared.CheckScopePerStep, "target_category", shared.CheckDispositionReported),
	}}
	first, err := evaluate(t, table, support, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	reversed := iocontracts.ReleaseTable{table[1], table[0]}
	second, err := evaluate(t, reversed, support, policy)
	if err != nil {
		t.Fatalf("evaluate reversed: %v", err)
	}
	firstBytes, err := json.Marshal(first.Checks)
	if err != nil {
		t.Fatalf("marshal first: %v", err)
	}
	secondBytes, err := json.Marshal(second.Checks)
	if err != nil {
		t.Fatalf("marshal second: %v", err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Fatalf("the report depends on table order:\n%s\n%s", firstBytes, secondBytes)
	}
	last := ""
	for _, row := range first.Checks {
		current := row.CheckID + "/" + row.Scope + "/" + row.Value
		if current < last {
			t.Fatalf("rows are not sorted: %q after %q", current, last)
		}
		last = current
	}
}

// TestNoShareOfItsOwn pins test_05_no_share_of_its_own: the policy number, not
// a constant in 05, decides the outcome.
func TestNoShareOfItsOwn(t *testing.T) {
	table := iocontracts.ReleaseTable{}
	for index := 0; index < 10; index++ {
		row := baseRow("t"+string(rune('a'+index)), 1)
		switch {
		case index < 6:
			row.AnswerFormat = iocontracts.FormatNumber
		case index < 8:
			row.AnswerFormat = iocontracts.FormatInteger
			row.GoldAnswer = iocontracts.AnswerValue{ValueKind: "integer", Integer: int64Pointer(1)}
		case index < 9:
			row.AnswerFormat = iocontracts.FormatBoolean
		default:
			row.AnswerFormat = iocontracts.FormatCoordinate
		}
		table = append(table, row)
	}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMaximum(check("format_cap", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "answer_format", shared.CheckDispositionReported), "dimensions.answer_format.max"),
	}}
	balance := testBalance()
	tight := balance.Dimensions[string(iocontracts.DimensionAnswerFormat)]
	tight.Max = floatPointer(0.3)
	balance.Dimensions[string(iocontracts.DimensionAnswerFormat)] = tight

	formatSupport := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatInteger), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatBoolean), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatCoordinate), 1, true, ""),
	}
	tightEvaluation, err := EvaluateChecks(CheckInput{Table: table, Support: formatSupport, Scope: iocontracts.ScopeP0, Balance: balance, Policy: policy})
	if err != nil {
		t.Fatalf("evaluate tight: %v", err)
	}
	if got := outcomeOf(t, tightEvaluation, "format_cap", "release", string(iocontracts.FormatNumber)); got != iocontracts.CheckOutcomeMiss {
		t.Fatalf("a 60%% share with a 30%% cap = %q, want miss", got)
	}

	loose := testBalance()
	looseDimension := loose.Dimensions[string(iocontracts.DimensionAnswerFormat)]
	looseDimension.Max = floatPointer(0.9)
	loose.Dimensions[string(iocontracts.DimensionAnswerFormat)] = looseDimension
	looseEvaluation, err := EvaluateChecks(CheckInput{Table: table, Support: formatSupport, Scope: iocontracts.ScopeP0, Balance: loose, Policy: policy})
	if err != nil {
		t.Fatalf("evaluate loose: %v", err)
	}
	if got := outcomeOf(t, looseEvaluation, "format_cap", "release", string(iocontracts.FormatNumber)); got != iocontracts.CheckOutcomePass {
		t.Fatalf("a 20%% share with a 90%% cap = %q, want pass", got)
	}
}

func rowsFor(evaluation CheckEvaluation, checkID string) []iocontracts.CheckReportRow {
	rows := []iocontracts.CheckReportRow{}
	for _, row := range evaluation.Checks {
		if row.CheckID == checkID {
			rows = append(rows, row)
		}
	}
	return rows
}

func unexpectedCategoryRow(id string, step int) iocontracts.ReleaseRow {
	row := baseRow(id, step)
	row.TargetCategory = iocontracts.TargetVertex
	return row
}

func withMinimum(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.Minimum = bound(raw)
	return check
}

func withMaximum(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.Maximum = bound(raw)
	return check
}

func withValue(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.Value = bound(raw)
	return check
}

func withMinimumValue(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.MinimumValue = bound(raw)
	return check
}

func withTarget(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.Target = bound(raw)
	return check
}

func withTolerance(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.Tolerance = bound(raw)
	return check
}

func withBelow(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.Below = bound(raw)
	return check
}

func withAbove(check shared.ReleaseCheck, raw string) shared.ReleaseCheck {
	check.Above = bound(raw)
	return check
}

func floatPointer(value float64) *float64 { return &value }

func int64Pointer(value int64) *int64 { return &value }

func valueOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
