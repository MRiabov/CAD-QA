package validate_and_export_release

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// CheckInput is one release-check evaluation. The evaluator reads the release
// table, the task reasoning step support table, the two policy files, the
// accepted graph completeness reports, and the owner's accepted misses. It
// holds no share of its own: every number comes from balance.yaml, and every
// feasible set comes from the support table
// (05-validate-and-export-release/release-checks.md).
type CheckInput struct {
	Table        iocontracts.ReleaseTable
	Support      []iocontracts.TaskReasoningStepSupportRow
	Scope        iocontracts.ImplementationScope
	Balance      shared.BalancePolicy
	Policy       shared.CheckPolicy
	Completeness []iocontracts.GraphCompletenessReport
	KnownMisses  []iocontracts.KnownMiss
}

// CheckEvaluation is the manifest's checks and known_misses pair.
type CheckEvaluation struct {
	Checks      []iocontracts.CheckReportRow
	KnownMisses []iocontracts.KnownMiss
}

// EvaluateChecks runs every check in the policy and returns the report rows.
// An enforced miss without a matching accepted known miss is an error: the
// export is refused, and no manifest is written.
func EvaluateChecks(input CheckInput) (CheckEvaluation, error) {
	rows, err := EvaluateChecksRows(input)
	if err != nil {
		return CheckEvaluation{}, err
	}
	if len(rows) == 0 {
		return CheckEvaluation{}, nil
	}
	return acceptMisses(rows, input.KnownMisses)
}

// EvaluateChecksRows runs every check in the policy and returns its report rows
// without the accepted-miss gate. `05` calls it through EvaluateChecks, so the
// export gate and the rows are the same arithmetic. `03d` calls it on the
// synthetic release view its selection produces: the selection records what the
// rows mean, and it never accepts a miss on the owner's behalf (TG-19).
func EvaluateChecksRows(input CheckInput) ([]iocontracts.CheckReportRow, error) {
	if len(input.Policy.Checks) == 0 {
		return nil, nil
	}
	if err := input.requireSupportTable(); err != nil {
		return nil, err
	}
	resolved, err := resolveChecks(input.Policy, input.Balance)
	if err != nil {
		return nil, err
	}
	evaluator := &checkEvaluator{input: input}
	rows := []iocontracts.CheckReportRow{}
	for _, check := range resolved {
		checkRows, err := evaluator.rows(check)
		if err != nil {
			return nil, fmt.Errorf("check %q: %w", check.policy.ID, err)
		}
		rows = append(rows, checkRows...)
	}
	sortCheckRows(rows)
	return rows, nil
}

// requireSupportTable refuses a policy that names a support dimension when the
// evaluator was handed no support table. A silently empty supported set would
// turn a missing input into a coverage pass.
func (input CheckInput) requireSupportTable() error {
	needsSupport := false
	for _, check := range input.Policy.Checks {
		spec, err := specFor(check.Dimension)
		if err != nil {
			return err
		}
		if spec.support != "" {
			needsSupport = true
			break
		}
	}
	if needsSupport && len(input.Support) == 0 {
		return fmt.Errorf("05: the check policy names a support dimension but no support table was read")
	}
	return nil
}

// checkEvaluator holds one evaluated release.
type checkEvaluator struct {
	input CheckInput
}

// scope is one report scope: the release as a whole, one task reasoning step
// count, or one release split.
type scope struct {
	label string
	step  int
	split iocontracts.Split
}

// denominatorKind is the counted population a balance row is a share of.
type denominatorKind int

const (
	denominatorTasks denominatorKind = iota
	denominatorClueOccurrences
	denominatorReferenceClues
	denominatorNone
)

// dimensionSpec is one counted dimension: whether the support table carries it
// and what its share denominator is.
type dimensionSpec struct {
	name            string
	support         iocontracts.SupportDimension
	denominator     denominatorKind
	highCardinality bool
}

const (
	dimensionTaskCount            = "task_count"
	dimensionStepCount            = "task_reasoning_step_count"
	dimensionProgram              = "program_id"
	dimensionGeometryRequired     = "geometry_required"
	dimensionSplit                = "split"
	dimensionWarmup               = "warmup"
	dimensionCorrectAnswer        = "correct_answer"
	dimensionExtractionCapability = "extraction_capability"
	dimensionProgramReport        = "program"
)

func specFor(name string) (dimensionSpec, error) {
	switch name {
	case string(iocontracts.DimensionTargetCategory):
		return dimensionSpec{name: name, support: iocontracts.SupportTargetCategory, denominator: denominatorTasks}, nil
	case string(iocontracts.DimensionClueType):
		return dimensionSpec{name: name, support: iocontracts.SupportClueType, denominator: denominatorClueOccurrences}, nil
	case string(iocontracts.DimensionClueReductionForm):
		return dimensionSpec{name: name, support: iocontracts.SupportClueReductionForm, denominator: denominatorReferenceClues}, nil
	case string(iocontracts.DimensionAnswerMeaning):
		return dimensionSpec{name: name, support: iocontracts.SupportAnswerMeaning, denominator: denominatorTasks}, nil
	case string(iocontracts.DimensionAnswerFormat):
		return dimensionSpec{name: name, support: iocontracts.SupportAnswerFormat, denominator: denominatorTasks}, nil
	case dimensionTaskCount:
		return dimensionSpec{name: name, denominator: denominatorNone}, nil
	case dimensionStepCount:
		return dimensionSpec{name: name, denominator: denominatorTasks}, nil
	case dimensionProgram:
		return dimensionSpec{name: name, denominator: denominatorTasks, highCardinality: true}, nil
	case dimensionCorrectAnswer:
		return dimensionSpec{name: name, denominator: denominatorTasks, highCardinality: true}, nil
	case dimensionGeometryRequired:
		return dimensionSpec{name: name, denominator: denominatorTasks}, nil
	case dimensionSplit:
		return dimensionSpec{name: name, denominator: denominatorTasks}, nil
	case dimensionWarmup:
		return dimensionSpec{name: name, denominator: denominatorNone}, nil
	case dimensionExtractionCapability:
		return dimensionSpec{name: name, denominator: denominatorNone}, nil
	case dimensionProgramReport:
		return dimensionSpec{name: name, denominator: denominatorNone}, nil
	default:
		return dimensionSpec{}, fmt.Errorf("unknown dimension %q", name)
	}
}

// rows dispatches one resolved check to its arithmetic.
func (e *checkEvaluator) rows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	if check.policy.Scope == shared.CheckScopePerSplit {
		switch check.policy.Dimension {
		case dimensionSplit, dimensionExtractionCapability:
			return nil, fmt.Errorf("dimension %q cannot be measured per split", check.policy.Dimension)
		}
	}
	if check.policy.Disposition == shared.CheckDispositionDeferred {
		return e.deferredRows(check)
	}
	switch check.policy.Arithmetic {
	case shared.CheckArithmeticCoverage:
		return e.coverageRows(check)
	case shared.CheckArithmeticCountFloor:
		return e.countFloorRows(check)
	case shared.CheckArithmeticSetEqual:
		return e.setEqualRows(check)
	case shared.CheckArithmeticShareRange:
		return e.shareRangeRows(check)
	case shared.CheckArithmeticShareTarget:
		return e.shareTargetRows(check)
	case shared.CheckArithmeticRelativeRange:
		return e.relativeRangeRows(check)
	default:
		return nil, fmt.Errorf("unknown arithmetic %q", check.policy.Arithmetic)
	}
}

// scopes returns the report scopes one check emits: the release, every in-scope
// task reasoning step count, or every requested release split.
func (e *checkEvaluator) scopes(check shared.ReleaseCheck) ([]scope, error) {
	switch check.Scope {
	case shared.CheckScopeRelease:
		return []scope{{label: "release"}}, nil
	case shared.CheckScopePerStep:
		steps, err := iocontracts.SupportStepCounts(e.input.Balance.PlanStepCounts())
		if err != nil {
			return nil, err
		}
		scopes := make([]scope, 0, len(steps))
		for _, step := range steps {
			scopes = append(scopes, scope{label: "step_" + strconv.Itoa(step), step: step})
		}
		return scopes, nil
	case shared.CheckScopePerSplit:
		splits := check.Splits
		if len(splits) == 0 {
			splits = []shared.Split{shared.SplitTrain, shared.SplitValidation, shared.SplitTest}
		}
		scopes := make([]scope, 0, len(splits))
		for _, split := range splits {
			scopes = append(scopes, scope{label: "split_" + string(split), split: iocontracts.Split(split)})
		}
		return scopes, nil
	default:
		return nil, fmt.Errorf("unknown scope %q", check.Scope)
	}
}

// deferredRows emits one visible row per scope value and measures nothing.
func (e *checkEvaluator) deferredRows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	scopes, err := e.scopes(check.policy)
	if err != nil {
		return nil, err
	}
	rows := make([]iocontracts.CheckReportRow, 0, len(scopes))
	for _, current := range scopes {
		rows = append(rows, e.row(check, current, "", iocontracts.CheckOutcomeDeferred))
	}
	return rows, nil
}

// row builds the identity half of a report row.
func (e *checkEvaluator) row(check resolvedCheck, current scope, value string, outcome iocontracts.CheckOutcome) iocontracts.CheckReportRow {
	return iocontracts.CheckReportRow{
		CheckID:     check.policy.ID,
		Arithmetic:  string(check.policy.Arithmetic),
		Scope:       current.label,
		Dimension:   check.policy.Dimension,
		Value:       value,
		Outcome:     outcome,
		Disposition: string(check.policy.Disposition),
	}
}

// coverageRows compares the supported values with the observed values at every

func (e *checkEvaluator) coverageRows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	if check.policy.Scope != shared.CheckScopePerStep && check.policy.Scope != shared.CheckScopePerSplit {
		return nil, fmt.Errorf("a coverage check is per_step or per_split; there is no whole-release coverage row")
	}
	spec, err := specFor(check.policy.Dimension)
	if err != nil {
		return nil, err
	}
	if spec.support == "" {
		return nil, fmt.Errorf("dimension %q is not carried by the support table", check.policy.Dimension)
	}
	scopes, err := e.scopes(check.policy)
	if err != nil {
		return nil, err
	}
	rows := make([]iocontracts.CheckReportRow, 0, len(scopes))
	for _, current := range scopes {
		// At per_split scope the supported set is the union over step counts and
		// the observed set is the split's rows; per_step uses one step count for
		// both (release-checks.md#per-split-scope).
		supported := e.supportedValues(spec.support, current.step)
		observedCounts, _ := e.counts(spec, current)
		observed := sortedKeys(observedCounts)
		row := e.row(check, current, "", iocontracts.CheckOutcomePass)
		row.Supported = supported
		row.Observed = observed
		row.Missing = difference(supported, observed)
		row.Unexpected = difference(observed, supported)
		switch {
		case len(supported) == 0:
			row.Outcome = iocontracts.CheckOutcomeNotApplicable
		case len(row.Missing) > 0 || len(row.Unexpected) > 0:
			row.Outcome = iocontracts.CheckOutcomeMiss
			row.Detail = setDetail(row.Missing, row.Unexpected)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// countFloorRows compares one count with its floor: the release, or one split.
func (e *checkEvaluator) countFloorRows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	spec, err := specFor(check.policy.Dimension)
	if err != nil {
		return nil, err
	}
	if check.policy.Scope != shared.CheckScopeRelease && check.policy.Scope != shared.CheckScopePerSplit {
		return nil, fmt.Errorf("a count_floor check is release-scoped or per_split")
	}
	if check.minimum == nil || check.minimum.scalar == nil {
		return nil, fmt.Errorf("a count_floor check needs a numeric minimum")
	}
	minimum, integerErr := integerBound(*check.minimum.scalar)
	if integerErr != nil {
		return nil, integerErr
	}
	scopes, err := e.scopes(check.policy)
	if err != nil {
		return nil, err
	}
	rows := make([]iocontracts.CheckReportRow, 0, len(scopes))
	for _, current := range scopes {
		count, countErr := e.releaseCount(spec, current.split)
		if countErr != nil {
			return nil, countErr
		}
		row := e.row(check, current, "", iocontracts.CheckOutcomePass)
		row.Count = intPointer(count)
		row.MinimumCount = intPointer(minimum)
		if count < minimum {
			row.Outcome = iocontracts.CheckOutcomeMiss
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// releaseCount is the counted population of a release-scope count floor,
// restricted to one split when split is not empty.
func (e *checkEvaluator) releaseCount(spec dimensionSpec, split iocontracts.Split) (int, error) {
	switch spec.name {
	case dimensionTaskCount:
		return splitRowCount(e.input.Table, split), nil
	case dimensionProgram:
		distinct := map[string]struct{}{}
		for _, row := range e.input.Table {
			if split != "" && row.Split != split {
				continue
			}
			distinct[row.ProgramID] = struct{}{}
		}
		return len(distinct), nil
	case dimensionCorrectAnswer:
		distinct := map[string]struct{}{}
		for _, row := range e.input.Table {
			if split != "" && row.Split != split {
				continue
			}
			distinct[correctAnswerKey(row)] = struct{}{}
		}
		return len(distinct), nil
	default:
		return 0, fmt.Errorf("a count_floor check cannot count dimension %q", spec.name)
	}
}

func splitRowCount(table iocontracts.ReleaseTable, split iocontracts.Split) int {
	if split == "" {
		return len(table)
	}
	count := 0
	for _, row := range table {
		if row.Split == split {
			count++
		}
	}
	return count
}

// setEqualRows compares the release value set with a declared set: the policy's
// values, the one-step tasks, or the declared extraction capabilities.

func (e *checkEvaluator) setEqualRows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	spec, err := specFor(check.policy.Dimension)
	if err != nil {
		return nil, err
	}
	scopes, err := e.scopes(check.policy)
	if err != nil {
		return nil, err
	}
	rows := make([]iocontracts.CheckReportRow, 0, len(scopes))
	for _, current := range scopes {
		supported, observed, subErr := e.declaredAndObserved(check, spec, current)
		if subErr != nil {
			return nil, subErr
		}
		row := e.row(check, current, "", iocontracts.CheckOutcomePass)
		row.Supported = supported
		row.Observed = observed
		row.Missing = difference(supported, observed)
		row.Unexpected = difference(observed, supported)
		if len(row.Missing) > 0 || len(row.Unexpected) > 0 {
			row.Outcome = iocontracts.CheckOutcomeMiss
			row.Detail = setDetail(row.Missing, row.Unexpected)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (e *checkEvaluator) declaredAndObserved(check resolvedCheck, spec dimensionSpec, current scope) ([]string, []string, error) {
	if check.policy.To != nil {
		switch *check.policy.To {
		case "one_step_tasks":
			supported := []string{}
			observed := []string{}
			for _, row := range e.input.Table {
				if current.split != "" && row.Split != current.split {
					continue
				}
				if row.TaskReasoningStepCount == 1 {
					supported = append(supported, row.TaskID)
				}
				if row.Subset == iocontracts.SubsetWarmup {
					observed = append(observed, row.TaskID)
				}
			}
			sort.Strings(supported)
			sort.Strings(observed)
			return supported, observed, nil
		case "must_extract_capabilities":
			return e.capabilitySets()
		default:
			return nil, nil, fmt.Errorf("unknown derived set %q", *check.policy.To)
		}
	}
	supported := make([]string, 0, len(check.policy.Values))
	for _, value := range check.policy.Values {
		supported = append(supported, value.Raw)
	}
	sort.Strings(supported)
	observedCounts, _ := e.counts(spec, current)
	return supported, sortedKeys(observedCounts), nil
}

// capabilitySets returns the declared capability cells and the declared cells
// at least one accepted graph realizes. Both sides are drawn from the declared
// set, so a realized P1 cell is never an unexpected value.
func (e *checkEvaluator) capabilitySets() ([]string, []string, error) {
	declared := MustExtractCapabilities()
	observed := map[string]struct{}{}
	for _, report := range e.input.Completeness {
		for _, row := range report.EntityRows {
			if row.ActualCount > 0 {
				observed["entity:"+string(row.EntityType)] = struct{}{}
			}
		}
		for _, row := range report.Rows {
			if row.ActualCount > 0 {
				observed["relation:"+string(row.RelationKind)+"@"+string(row.SubjectKind)+"->"+string(row.ObjectKind)] = struct{}{}
			}
		}
		for _, row := range report.MeasurementRows {
			if row.ActualCount > 0 {
				observed["measurement:"+string(row.MeasurementKind)+"@"+string(row.SubjectKind)] = struct{}{}
			}
		}
		for _, row := range report.DerivedRows {
			if row.Present && row.Disposition == iocontracts.CompletenessComplete {
				observed["derived:"+row.Predicate+"@"+row.Form] = struct{}{}
			}
		}
	}
	supported := make([]string, 0, len(declared))
	declaredCells := make(map[string]struct{}, len(declared))
	for _, capability := range declared {
		supported = append(supported, capability.Cell)
		declaredCells[capability.Cell] = struct{}{}
	}
	realized := []string{}
	for cell := range observed {
		if _, declaredCell := declaredCells[cell]; !declaredCell {
			continue
		}
		realized = append(realized, cell)
	}
	sort.Strings(supported)
	sort.Strings(realized)
	return supported, realized, nil
}

// shareRangeRows measures one value, a cumulative tail, or every supported
// value against an interval bound.

func acceptMisses(rows []iocontracts.CheckReportRow, known []iocontracts.KnownMiss) (CheckEvaluation, error) {
	byKey := map[string]iocontracts.KnownMiss{}
	for _, entry := range known {
		key := entry.CheckID + "\x00" + entry.Scope + "\x00" + entry.Value
		if _, duplicate := byKey[key]; duplicate {
			return CheckEvaluation{}, fmt.Errorf("known miss %s/%s/%s is listed twice", entry.CheckID, entry.Scope, entry.Value)
		}
		byKey[key] = entry
	}
	accepted := []iocontracts.KnownMiss{}
	unaccepted := []string{}
	for _, row := range rows {
		if row.Outcome != iocontracts.CheckOutcomeMiss || row.Disposition != string(shared.CheckDispositionEnforced) {
			continue
		}
		key := row.CheckID + "\x00" + row.Scope + "\x00" + row.Value
		entry, ok := byKey[key]
		if !ok {
			unaccepted = append(unaccepted, describeMiss(row))
			continue
		}
		delete(byKey, key)
		entry.Count = row.Count
		entry.Denominator = row.Denominator
		entry.MinimumCount = row.MinimumCount
		entry.MaximumCount = row.MaximumCount
		accepted = append(accepted, entry)
	}
	stale := make([]string, 0, len(byKey))
	for _, entry := range byKey {
		stale = append(stale, entry.CheckID+"/"+entry.Scope+"/"+entry.Value)
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		return CheckEvaluation{}, fmt.Errorf("known_misses names a miss the release does not have: %s", strings.Join(stale, ", "))
	}
	if len(unaccepted) > 0 {
		return CheckEvaluation{}, fmt.Errorf(
			"%d enforced release check miss(es) without an accepted known miss: %s",
			len(unaccepted), strings.Join(unaccepted, "; "),
		)
	}
	sort.Slice(accepted, func(left, right int) bool {
		if accepted[left].CheckID != accepted[right].CheckID {
			return accepted[left].CheckID < accepted[right].CheckID
		}
		if accepted[left].Scope != accepted[right].Scope {
			return accepted[left].Scope < accepted[right].Scope
		}
		return accepted[left].Value < accepted[right].Value
	})
	return CheckEvaluation{Checks: rows, KnownMisses: accepted}, nil
}

func describeMiss(row iocontracts.CheckReportRow) string {
	measured := ""
	if row.Count != nil {
		measured = " count " + strconv.Itoa(*row.Count)
	}
	detail := ""
	if row.Detail != "" {
		detail = " (" + row.Detail + ")"
	}
	return row.CheckID + " at " + row.Scope + " value " + row.Value + measured + detail
}

// setDetail renders the missing and unexpected values of a set comparison, so
// a blocking error names the cell it refuses the release for.
func setDetail(missing, unexpected []string) string {
	parts := []string{}
	if len(missing) > 0 {
		parts = append(parts, "missing: "+strings.Join(missing, ", "))
	}
	if len(unexpected) > 0 {
		parts = append(parts, "unexpected: "+strings.Join(unexpected, ", "))
	}
	return strings.Join(parts, "; ")
}

// sortCheckRows orders the report by check name, scope, and value, so two runs
// over the same release produce the same manifest bytes.
func sortCheckRows(rows []iocontracts.CheckReportRow) {
	sort.Slice(rows, func(left, right int) bool {
		if rows[left].CheckID != rows[right].CheckID {
			return rows[left].CheckID < rows[right].CheckID
		}
		if rows[left].Scope != rows[right].Scope {
			return rows[left].Scope < rows[right].Scope
		}
		return rows[left].Value < rows[right].Value
	})
}
