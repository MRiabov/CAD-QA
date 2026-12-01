package validate_and_export_release

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	"github.com/MRiabov/CAD-QA/generator/internal/shared/releasecheck"
)

func (e *checkEvaluator) shareRangeRows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	spec, err := specFor(check.policy.Dimension)
	if err != nil {
		return nil, err
	}
	scopes, err := e.scopes(check.policy)
	if err != nil {
		return nil, err
	}
	rows := []iocontracts.CheckReportRow{}
	for _, current := range scopes {
		counts, denominator := e.counts(spec, current)
		supported := e.supportedValues(spec.support, current.step)
		if spec.highCardinality && check.policy.Value == nil && check.policy.MinimumValue == nil {
			row, rowErr := e.highCardinalityRow(check, current, counts, denominator)
			if rowErr != nil {
				return nil, rowErr
			}
			rows = append(rows, row)
			continue
		}
		selected, cumulative := selectValues(check, supported)
		if len(selected) == 0 {
			row := e.row(check, current, "", iocontracts.CheckOutcomeNotApplicable)
			rows = append(rows, row)
			continue
		}
		for _, value := range selected {
			row, err := e.shareRangeRow(check, spec, current, value, cumulative, counts, denominator, supported)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// selectValues returns the measured values and whether they are a cumulative
// tail. Neither selector emits one row per value.
func selectValues(check resolvedCheck, supported []string) ([]string, bool) {
	switch {
	case check.policy.Value != nil:
		return []string{check.policy.Value.Raw}, false
	case check.policy.MinimumValue != nil:
		return []string{check.policy.MinimumValue.Raw}, true
	default:
		return supported, false
	}
}

func (e *checkEvaluator) shareRangeRow(
	check resolvedCheck,
	spec dimensionSpec,
	current scope,
	value string,
	cumulative bool,
	counts map[string]int,
	denominator int,
	supported []string,
) (iocontracts.CheckReportRow, error) {
	row := e.row(check, current, value, iocontracts.CheckOutcomePass)
	row.Count = intPointer(countOf(counts, value, cumulative))
	row.Denominator = intPointer(denominator)
	minimumCount, maximumCount, err := e.boundsFor(check, value, denominator)
	if err != nil {
		return iocontracts.CheckReportRow{}, err
	}
	row.MinimumCount = minimumCount
	row.MaximumCount = maximumCount
	if !cumulative {
		unique := len(supported)
		if unique == 0 {
			unique = 1
		}
		row.SupportedCell, row.ReasonCode = e.supportCell(spec, value, current.step)
		if superseded(*row.Count, denominator, minimumCount, maximumCount, unique) {
			row.Outcome = iocontracts.CheckOutcomeInfeasible
			return row, nil
		}
	}
	if current.step != 0 && len(supported) < 2 {
		row.Outcome = iocontracts.CheckOutcomeNotApplicable
		return row, nil
	}
	if !withinBounds(*row.Count, minimumCount, maximumCount) {
		row.Outcome = iocontracts.CheckOutcomeMiss
	}
	return row, nil
}

// highCardinalityRow reports the extreme value of a program or answer cap and
// the values over the bound, not one row per value.
func (e *checkEvaluator) highCardinalityRow(check resolvedCheck, current scope, counts map[string]int, denominator int) (iocontracts.CheckReportRow, error) {
	extreme := ""
	extremeCount := 0
	over := []string{}
	minimumCount, maximumCount, err := e.boundsFor(check, "", denominator)
	if err != nil {
		return iocontracts.CheckReportRow{}, err
	}
	for value, count := range counts {
		if count > extremeCount || extreme == "" {
			extreme = value
			extremeCount = count
		}
		if maximumCount != nil && count > *maximumCount {
			over = append(over, value)
		}
	}
	sort.Strings(over)
	row := e.row(check, current, extreme, iocontracts.CheckOutcomePass)
	row.Count = intPointer(extremeCount)
	row.Denominator = intPointer(denominator)
	row.MinimumCount = minimumCount
	row.MaximumCount = maximumCount
	if len(over) > 0 {
		row.Outcome = iocontracts.CheckOutcomeMiss
		row.Detail = "over the cap: " + strings.Join(over, ", ")
	}
	return row, nil
}

// boundsFor converts the check's share bounds to integer counts.
func (e *checkEvaluator) boundsFor(check resolvedCheck, value string, denominator int) (*int, *int, error) {
	var minimumCount *int
	var maximumCount *int
	if check.minimum != nil {
		share, ok, err := check.minimum.forValue(value)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, fmt.Errorf("minimum bound does not apply")
		}
		count := releasecheck.MinimumCount(share, denominator)
		minimumCount = &count
	}
	if check.maximum != nil {
		share, ok, err := check.maximum.forValue(value)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, fmt.Errorf("maximum bound does not apply")
		}
		count := releasecheck.MaximumCount(share, denominator)
		maximumCount = &count
	}
	return minimumCount, maximumCount, nil
}

// shareTargetRows compares each value's share with its policy target and
// tolerance.
func (e *checkEvaluator) shareTargetRows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	spec, err := specFor(check.policy.Dimension)
	if err != nil {
		return nil, err
	}
	if check.target == nil || check.target.mapping == nil {
		return nil, fmt.Errorf("a share_target check needs a target mapping")
	}
	if check.tolerance == nil || check.tolerance.scalar == nil {
		return nil, fmt.Errorf("a share_target check needs a numeric tolerance")
	}
	values, err := e.targetValues(spec, check)
	if err != nil {
		return nil, err
	}
	targets := make(map[string]float64, len(values))
	for _, value := range values {
		target, ok := check.target.mapping[value]
		if !ok {
			return nil, fmt.Errorf("the target mapping has no entry for %q", value)
		}
		targets[value] = target
	}
	if spec.name == dimensionStepCount {
		targets = normalizedTargets(targets, values)
	}
	scopes, err := e.scopes(check.policy)
	if err != nil {
		return nil, err
	}
	rows := []iocontracts.CheckReportRow{}
	tolerance := *check.tolerance.scalar
	for _, current := range scopes {
		counts, denominator := e.counts(spec, current)
		for _, value := range values {
			target := targets[value]
			minimum := shared.CeilShare(target-tolerance, denominator)
			if minimum < 0 {
				minimum = 0
			}
			maximum := shared.FloorShare(target+tolerance, denominator)
			row := e.row(check, current, value, iocontracts.CheckOutcomePass)
			row.Count = intPointer(counts[value])
			row.Denominator = intPointer(denominator)
			row.MinimumCount = intPointer(minimum)
			row.MaximumCount = intPointer(maximum)
			if !withinBounds(counts[value], row.MinimumCount, row.MaximumCount) {
				row.Outcome = iocontracts.CheckOutcomeMiss
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// normalizedTargets normalizes the task reasoning step share over the in-scope
// steps, as release-checks.md requires: a P0 release compares the 1-5 weights
// normalized to one, not the raw mapping that also carries the P1 tail. An empty
// or non-positive sum leaves the mapping alone, so a policy error surfaces as a
// bound miss rather than a silent zero.
func normalizedTargets(targets map[string]float64, values []string) map[string]float64 {
	sum := 0.0
	for _, value := range values {
		sum += targets[value]
	}
	if sum <= 0 {
		return targets
	}
	normalized := make(map[string]float64, len(targets))
	for _, value := range values {
		normalized[value] = targets[value] / sum
	}
	return normalized
}

// targetValues returns the in-scope values a target mapping covers. A target
// key above the release scope is ignored, as balance.yaml says.
func (e *checkEvaluator) targetValues(spec dimensionSpec, check resolvedCheck) ([]string, error) {
	if check.target == nil || check.target.mapping == nil {
		return nil, fmt.Errorf("a share_target check needs a target mapping")
	}
	switch spec.name {
	case dimensionSplit:
		return check.target.keys(), nil
	case dimensionStepCount:
		steps, err := iocontracts.SupportStepCounts(e.input.Balance.PlanStepCounts())
		if err != nil {
			return nil, err
		}
		values := make([]string, 0, len(steps))
		for _, step := range steps {
			values = append(values, strconv.Itoa(step))
		}
		return values, nil
	default:
		return e.supportedValues(spec.support, 0), nil
	}
}

// relativeRangeRows compares each value's share with a multiple of its
// reference share.
func (e *checkEvaluator) relativeRangeRows(check resolvedCheck) ([]iocontracts.CheckReportRow, error) {
	spec, err := specFor(check.policy.Dimension)
	if err != nil {
		return nil, err
	}
	if spec.support == "" {
		return nil, fmt.Errorf("a relative_range check needs a support dimension")
	}
	if check.below == nil || check.below.scalar == nil || check.above == nil || check.above.scalar == nil {
		return nil, fmt.Errorf("a relative_range check needs below and above multiplies")
	}
	scopes, err := e.scopes(check.policy)
	if err != nil {
		return nil, err
	}
	rows := []iocontracts.CheckReportRow{}
	for _, current := range scopes {
		supported := e.supportedValues(spec.support, current.step)
		if len(supported) < 2 {
			row := e.row(check, current, "", iocontracts.CheckOutcomeNotApplicable)
			rows = append(rows, row)
			continue
		}
		counts, denominator := e.counts(spec, current)
		shares := shared.ConditionalShares(e.input.Balance, spec.name, supported)
		minimumCounts := map[string]int{}
		for _, value := range supported {
			minimumCounts[value] = maxInt(1, releasecheck.MinimumCount(*check.below.scalar*shares[value], denominator))
		}
		mixSuperseded := releasecheck.MixInfeasible(countsOf(minimumCounts), denominator)
		for _, value := range supported {
			row := e.row(check, current, value, iocontracts.CheckOutcomePass)
			minimum := minimumCounts[value]
			maximum := shared.FloorShare(*check.above.scalar*shares[value], denominator)
			row.Count = intPointer(counts[value])
			row.Denominator = intPointer(denominator)
			row.MinimumCount = intPointer(minimum)
			row.MaximumCount = intPointer(maximum)
			row.SupportedCell, row.ReasonCode = e.supportCell(spec, value, current.step)
			switch {
			case mixSuperseded:
				row.Outcome = iocontracts.CheckOutcomeInfeasible
			case !withinBounds(counts[value], row.MinimumCount, row.MaximumCount):
				row.Outcome = iocontracts.CheckOutcomeMiss
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func withinBounds(count int, minimum, maximum *int) bool {
	if minimum != nil && count < *minimum {
		return false
	}
	if maximum != nil && count > *maximum {
		return false
	}
	return true
}

// superseded reports whether the coverage floor makes an interval bound
// impossible, so the release is not at fault (TG-19). The arithmetic lives in
// shared/releasecheck so 03a, 03d, and 05 cannot disagree about it.
func superseded(count, denominator int, minimum, maximum *int, unique int) bool {
	return releasecheck.BoundInfeasible(minimum, maximum, unique, denominator)
}

func countOf(counts map[string]int, value string, cumulative bool) int {
	if !cumulative {
		return counts[value]
	}
	count := 0
	for observed, occurrences := range counts {
		if atLeast(observed, value) {
			count += occurrences
		}
	}
	return count
}

// atLeast compares two dimension values numerically when both are numbers.
func atLeast(observed, floor string) bool {
	observedNumber, observedErr := strconv.ParseFloat(observed, 64)
	floorNumber, floorErr := strconv.ParseFloat(floor, 64)
	if observedErr == nil && floorErr == nil {
		return observedNumber >= floorNumber
	}
	return observed >= floor
}

func integerBound(number float64) (int, error) {
	if number != float64(int(number)) {
		return 0, fmt.Errorf("bound %v is not an integer count", number)
	}
	return int(number), nil
}

func sortedKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func difference(left, right []string) []string {
	excluded := map[string]struct{}{}
	for _, value := range right {
		excluded[value] = struct{}{}
	}
	result := []string{}
	for _, value := range left {
		if _, ok := excluded[value]; !ok {
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func sumInts(values map[string]int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}

// countsOf returns a map's values in sorted-key order, so the mix test does not
// depend on map iteration order.
func countsOf(values map[string]int) []int {
	keys := sortedKeys(values)
	counts := make([]int, 0, len(keys))
	for _, key := range keys {
		counts = append(counts, values[key])
	}
	return counts
}
