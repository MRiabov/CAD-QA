package select_release_tasks

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	validate_and_export_release "github.com/MRiabov/CAD-QA/generator/internal/stages/05-validate-and-export-release"
)

// dimensionExtractionCapability is the release-level capability check. Its
// evidence is the set of accepted graph completeness reports, which is `05`'s
// input and not the selection's: the selection sees a synthetic view without
// them, so recording a miss here would describe the view, not the release.
const dimensionExtractionCapability = "extraction_capability"

// evaluate runs the one release-check evaluator on the selected release view.
func (s *state) evaluate() ([]iocontracts.CheckReportRow, error) {
	if len(s.input.Checks.Checks) == 0 {
		return nil, nil
	}
	return validate_and_export_release.EvaluateChecksRows(validate_and_export_release.CheckInput{
		Table:   s.releaseTable(),
		Support: s.supportRows(),
		// A release selection keeps P0 values, so the release-check set is
		// evaluated at the P0 scope (03d-select-release-tasks.md).
		Scope:   iocontracts.ScopeP0,
		Balance: s.input.Balance,
		Policy:  s.input.Checks,
	})
}

// releaseTable projects the selected definitions into the release view the
// evaluator reads. It carries the columns the checks count; the prompt and
// choice columns belong to `04` and are not read by a check.
func (s *state) releaseTable() iocontracts.ReleaseTable {
	definitions := make([]iocontracts.TaskDefinition, 0, s.selectedCount)
	for position := range s.candidates {
		if s.selected[position] {
			definitions = append(definitions, s.candidates[position].Definition)
		}
	}
	return releaseView(definitions)
}

// releaseView projects definitions into the release rows the evaluator reads.
func releaseView(definitions []iocontracts.TaskDefinition) iocontracts.ReleaseTable {
	table := make(iocontracts.ReleaseTable, 0, len(definitions))
	for _, definition := range definitions {
		table = append(table, iocontracts.ReleaseRow{
			TaskID:                   definition.TaskID,
			DefinitionSHA256:         definition.DefinitionSHA256,
			Split:                    definition.Split,
			Subset:                   definition.Subset,
			ProgramID:                definition.ProgramID,
			ProgramSHA256:            definition.ProgramSHA256,
			CadevolveProgramFamilyID: definition.CadevolveProgramFamilyID,
			TaskReasoningStepCount:   definition.TaskReasoningStepCount,
			TargetCategory:           definition.TargetCategory,
			ClueTypes:                clueTypes(definition),
			ClueReductionFormProfile: definition.ClueReductionFormProfile,
			AnswerFormat:             definition.AnswerFormat,
			AnswerMeaning:            definition.AnswerMeaning,
			GeometryRequired:         definition.GeometryRequired,
			GoldAnswer:               definition.GoldAnswer,
		})
	}
	return table
}

// clueTypes is the distinct clue type list the release row carries, in first
// appearance order.
func clueTypes(definition iocontracts.TaskDefinition) []iocontracts.ClueType {
	seen := map[iocontracts.ClueType]struct{}{}
	clueTypeList := make([]iocontracts.ClueType, 0, len(definition.TaskClues))
	for _, clue := range definition.TaskClues {
		if _, present := seen[clue.ClueType]; present {
			continue
		}
		seen[clue.ClueType] = struct{}{}
		clueTypeList = append(clueTypeList, clue.ClueType)
	}
	return clueTypeList
}

// supportRows derives the support table from the plan's quota targets: `03a`
// publishes one target per supported value at a step count, so the plan is the
// same support set the run's support table carries.
func (s *state) supportRows() []iocontracts.TaskReasoningStepSupportRow {
	return supportRowsOf(s.input.Plan)
}

// supportRowsOf derives the support table from a plan's quota targets.
func supportRowsOf(plan iocontracts.TaskQuotaPlan) []iocontracts.TaskReasoningStepSupportRow {
	seen := map[rowKey]struct{}{}
	rows := make([]iocontracts.TaskReasoningStepSupportRow, 0, len(plan.QuotaTargets))
	for _, target := range plan.QuotaTargets {
		if target.TaskReasoningStepCount <= 0 {
			continue
		}
		support := iocontracts.SupportDimension(target.QuotaDimension)
		switch support {
		case iocontracts.SupportTargetCategory,
			iocontracts.SupportClueType,
			iocontracts.SupportClueReductionForm,
			iocontracts.SupportAnswerMeaning,
			iocontracts.SupportAnswerFormat:
		default:
			continue
		}
		key := rowKey{Dimension: target.QuotaDimension, Step: target.TaskReasoningStepCount, Value: target.DimensionValue}
		if _, present := seen[key]; present {
			continue
		}
		seen[key] = struct{}{}
		rows = append(rows, iocontracts.TaskReasoningStepSupportRow{
			Dimension:              support,
			Value:                  target.DimensionValue,
			TaskReasoningStepCount: int16(target.TaskReasoningStepCount),
			Supported:              true,
			ImplementationScope:    iocontracts.ScopeP0,
		})
	}
	sort.Slice(rows, func(left, right int) bool {
		if rows[left].Dimension != rows[right].Dimension {
			return rows[left].Dimension < rows[right].Dimension
		}
		if rows[left].TaskReasoningStepCount != rows[right].TaskReasoningStepCount {
			return rows[left].TaskReasoningStepCount < rows[right].TaskReasoningStepCount
		}
		return rows[left].Value < rows[right].Value
	})
	return rows
}

// outcomes builds one outcome per planned target, plus one for every evaluator
// row that names no planned target, so a release-level bound is recorded rather
// than dropped.
func (s *state) outcomes(checks []iocontracts.CheckReportRow) ([]iocontracts.SelectionOutcome, error) {
	lookup := newReportLookup(checks)
	consumed := map[string]struct{}{}
	ledger := newLedgerLookup(s.input.Ledger)
	outcomes := make([]iocontracts.SelectionOutcome, 0, len(s.rows)+len(checks))
	for position, row := range s.rows {
		if !row.Planned {
			continue
		}
		report := lookup.find(row.Ref)
		if report != nil {
			consumed[reportKey(*report)] = struct{}{}
		}
		outcomes = append(outcomes, s.outcomeFor(position, row, report, ledger))
	}
	for _, report := range checks {
		if _, present := consumed[reportKey(report)]; present {
			continue
		}
		if report.Dimension == dimensionExtractionCapability {
			continue
		}
		if !isRecordable(report) {
			continue
		}
		outcomes = append(outcomes, synthesizedOutcome(report))
	}
	sortOutcomes(outcomes)
	return outcomes, nil
}

// isRecordable reports whether a report row is one the selection records: an
// impossible bound, or a miss an enforced check blocks on.
func isRecordable(row iocontracts.CheckReportRow) bool {
	if row.Outcome == iocontracts.CheckOutcomeInfeasible {
		return true
	}
	return row.Outcome == iocontracts.CheckOutcomeMiss && row.Disposition == "enforced"
}

// outcomeFor is one planned target's disposition.
func (s *state) outcomeFor(position int, row row, report *iocontracts.CheckReportRow, ledger ledgerLookup) iocontracts.SelectionOutcome {
	count := s.counts[position]
	outcome := iocontracts.SelectionOutcome{
		QuotaTarget:        row.Ref,
		ReleaseTargetCount: row.Target,
		ReleaseMaximum:     row.Maximum,
		SelectedCount:      count,
	}
	switch {
	case report != nil && report.Outcome == iocontracts.CheckOutcomeInfeasible:
		// Only the evaluator emits infeasible: the coverage floor makes the
		// bound impossible, so there is nothing to accept (TG-19).
		outcome.Disposition = iocontracts.SelectionInfeasible
		outcome.Detail = joinDetail("infeasible: the coverage floor makes the bound impossible", report.Detail, s.residual(row, count))
	case report != nil && isRecordable(*report):
		outcome.Disposition = iocontracts.SelectionKnownMiss
		outcome.Detail = joinDetail(proposedMiss(*report), ledger.class(row.Ref), s.residual(row, count))
	case row.Target <= 0 || count >= row.Target:
		outcome.Disposition = iocontracts.SelectionMet
		outcome.Detail = s.residual(row, count)
	default:
		outcome.Disposition = iocontracts.SelectionUnderfilled
		outcome.Detail = joinDetail(fmt.Sprintf("selected %d of release target %d", count, row.Target), ledger.class(row.Ref), s.residual(row, count))
	}
	return outcome
}

// residual names a soft row's remaining violation, so a met target with an
// overfilled clue row is not a silent pass.
func (s *state) residual(row row, count int) string {
	if row.Rule != rowSoft || row.softViolation(count) == 0 {
		return ""
	}
	return fmt.Sprintf("residual soft violation: count %d, minimum %d, maximum %d", count, row.Minimum, row.Maximum)
}

// synthesizedOutcome records a release-level evaluator row that names no planned
// target, such as a split step mix or the three-or-more-step floor.
func synthesizedOutcome(report iocontracts.CheckReportRow) iocontracts.SelectionOutcome {
	ref := iocontracts.QuotaTargetRef{
		QuotaDimension: iocontracts.QuotaDimension(report.Dimension),
		DimensionValue: report.Value,
	}
	switch {
	case strings.HasPrefix(report.Scope, "split_"):
		ref.Split = iocontracts.Split(strings.TrimPrefix(report.Scope, "split_"))
	case strings.HasPrefix(report.Scope, "step_"):
		step, err := strconv.Atoi(strings.TrimPrefix(report.Scope, "step_"))
		if err == nil {
			ref.TaskReasoningStepCount = step
		}
	}
	outcome := iocontracts.SelectionOutcome{QuotaTarget: ref}
	if report.MinimumCount != nil {
		outcome.ReleaseTargetCount = *report.MinimumCount
	}
	if report.MaximumCount != nil {
		outcome.ReleaseMaximum = *report.MaximumCount
	}
	if report.Count != nil {
		outcome.SelectedCount = *report.Count
	}
	if report.Outcome == iocontracts.CheckOutcomeInfeasible {
		outcome.Disposition = iocontracts.SelectionInfeasible
		outcome.Detail = joinDetail("infeasible: the coverage floor makes the bound impossible", report.Detail)
		return outcome
	}
	outcome.Disposition = iocontracts.SelectionKnownMiss
	outcome.Detail = proposedMiss(report)
	return outcome
}

// proposedMiss names the check and the measured count an owner must accept. The
// selection proposes a known miss; it never accepts one.
func proposedMiss(report iocontracts.CheckReportRow) string {
	count := "unknown"
	if report.Count != nil {
		count = strconv.Itoa(*report.Count)
	}
	bounds := ""
	if report.MinimumCount != nil {
		bounds += fmt.Sprintf(", minimum %d", *report.MinimumCount)
	}
	if report.MaximumCount != nil {
		bounds += fmt.Sprintf(", maximum %d", *report.MaximumCount)
	}
	return fmt.Sprintf("proposed known_miss %s at %s (%q): count %s%s", report.CheckID, report.Scope, report.Value, count, bounds)
}

func joinDetail(parts ...string) string {
	present := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			present = append(present, part)
		}
	}
	return strings.Join(present, "; ")
}

// reportLookup indexes report rows by dimension, value, and scope.
type reportLookup struct {
	rows []iocontracts.CheckReportRow
}

func newReportLookup(rows []iocontracts.CheckReportRow) reportLookup {
	return reportLookup{rows: rows}
}

// find returns the row that measures one planned target. The expected scope is
// the split for a split-scoped target, the step for a step-scoped target, and
// the release otherwise; a target without a scope match falls back to the one
// row that names its dimension and value.
func (l reportLookup) find(ref iocontracts.QuotaTargetRef) *iocontracts.CheckReportRow {
	expected := "release"
	switch {
	case ref.Split != "":
		expected = "split_" + string(ref.Split)
	case ref.TaskReasoningStepCount > 0:
		expected = "step_" + strconv.Itoa(ref.TaskReasoningStepCount)
	}
	var fallback *iocontracts.CheckReportRow
	for index := range l.rows {
		row := &l.rows[index]
		if row.Dimension != string(ref.QuotaDimension) || row.Value != ref.DimensionValue {
			continue
		}
		if row.Scope == expected {
			return row
		}
		if fallback == nil {
			fallback = row
		}
	}
	return fallback
}

func reportKey(row iocontracts.CheckReportRow) string {
	return row.CheckID + "\x00" + row.Scope + "\x00" + row.Value
}

// ledgerLookup reads the target ledger's deficit class for one target, so an
// underfill the pool could not supply is named as the recorded capability miss
// it is.
type ledgerLookup struct {
	rows []iocontracts.TargetRow
}

func newLedgerLookup(ledger iocontracts.TargetLedger) ledgerLookup {
	return ledgerLookup{rows: ledger.Rows}
}

// class returns a recorded capability or capacity miss, or the empty string.
func (l ledgerLookup) class(ref iocontracts.QuotaTargetRef) string {
	for _, row := range l.rows {
		if row.QuotaTarget.QuotaDimension != ref.QuotaDimension ||
			row.QuotaTarget.DimensionValue != ref.DimensionValue ||
			row.QuotaTarget.TaskReasoningStepCount != ref.TaskReasoningStepCount {
			continue
		}
		if row.DeficitClass == nil {
			return ""
		}
		switch *row.DeficitClass {
		case iocontracts.DeficitCapability, iocontracts.DeficitCapacity:
			return "recorded capability miss: " + string(*row.DeficitClass)
		}
	}
	for _, row := range l.rows {
		if row.QuotaTarget.QuotaDimension != ref.QuotaDimension ||
			row.QuotaTarget.DimensionValue != ref.DimensionValue {
			continue
		}
		if row.DeficitClass != nil {
			switch *row.DeficitClass {
			case iocontracts.DeficitCapability, iocontracts.DeficitCapacity:
				return "recorded capability miss: " + string(*row.DeficitClass)
			}
		}
	}
	return ""
}

// sortOutcomes orders the record by target and disposition, so two runs over
// the same pool write the same bytes.
func sortOutcomes(outcomes []iocontracts.SelectionOutcome) {
	sort.SliceStable(outcomes, func(left, right int) bool {
		a, b := outcomes[left].QuotaTarget, outcomes[right].QuotaTarget
		if a.Split != b.Split {
			return a.Split < b.Split
		}
		if a.TaskReasoningStepCount != b.TaskReasoningStepCount {
			return a.TaskReasoningStepCount < b.TaskReasoningStepCount
		}
		if a.QuotaDimension != b.QuotaDimension {
			return a.QuotaDimension < b.QuotaDimension
		}
		if a.DimensionValue != b.DimensionValue {
			return a.DimensionValue < b.DimensionValue
		}
		if outcomes[left].Disposition != outcomes[right].Disposition {
			return outcomes[left].Disposition < outcomes[right].Disposition
		}
		return outcomes[left].Detail < outcomes[right].Detail
	})
}
