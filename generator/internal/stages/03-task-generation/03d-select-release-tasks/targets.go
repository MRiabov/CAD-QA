package select_release_tasks

import (
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Two synthetic row dimensions the plan does not publish as quota targets. The
// split task target and the split's task reasoning step quota are hard rows: a selection that
// exceeds them is not the plan's release.
const (
	dimensionSplit iocontracts.QuotaDimension = "split"
	dimensionStep  iocontracts.QuotaDimension = "step"
)

// rowRule is whether a row is a hard admission rule or a soft score weight.
type rowRule int

const (
	// rowHard is a named row: split, step, target category, answer meaning, or
	// answer format. An action that would push it above its release maximum is
	// not taken in the balance or volume pass.
	rowHard rowRule = iota
	// rowSoft is a clue row: clue type or clue reduction form. It adds a soft
	// penalty and is repaired after the passes; it never vetoes an action.
	rowSoft
)

// rowKey names one release-level row. A plan quota target keys by dimension,
// step, and value; the split is empty because `03a` plans the release-level
// targets. The synthetic split and step rows carry a split.
type rowKey struct {
	Dimension iocontracts.QuotaDimension
	Split     iocontracts.Split
	Step      int
	Value     string
}

// row is one counted release-level row.
type row struct {
	Key     rowKey
	Minimum int
	Target  int
	Maximum int
	Rule    rowRule
	Ref     iocontracts.QuotaTargetRef
	// Planned is true for a row the plan published, so the selection records an
	// outcome for it. The synthetic split and step rows are internal limits.
	Planned bool
}

// softViolation is the repair's objective for one soft row: overfill plus
// underfill, in counts.
func (r row) softViolation(count int) int {
	violation := 0
	if r.Maximum > 0 && count > r.Maximum {
		violation += count - r.Maximum
	}
	if count < r.Minimum {
		violation += r.Minimum - count
	}
	return violation
}

// buildRows returns the release-level rows the selection fills: the plan's
// quota targets plus the split and step limits the plan's task reasoning step quotas imply.
func buildRows(plan iocontracts.TaskQuotaPlan, balance shared.BalancePolicy, releaseTarget int) ([]row, map[rowKey]int) {
	rows := make([]row, 0, len(plan.QuotaTargets)+2*len(plan.ReleaseStepQuotas))
	index := map[rowKey]int{}
	add := func(entry row) {
		if position, exists := index[entry.Key]; exists {
			// A duplicate key is one row; keep the tighter bound so a plan
			// cannot widen a row by publishing it twice.
			existing := &rows[position]
			existing.Minimum = max(existing.Minimum, entry.Minimum)
			if entry.Maximum > 0 && (existing.Maximum == 0 || entry.Maximum < existing.Maximum) {
				existing.Maximum = entry.Maximum
			}
			existing.Target = min(existing.Target, entry.Target)
			return
		}
		index[entry.Key] = len(rows)
		rows = append(rows, entry)
	}
	for _, target := range plan.QuotaTargets {
		add(planRow(target))
	}
	for split, steps := range splitStepQuotas(plan, balance, releaseTarget) {
		total := 0
		for _, step := range sortedSteps(steps) {
			quota := steps[step]
			total += quota
			if step <= 0 {
				// A plan with no step-quota map falls back to a split total
				// only; there is no per-step limit to add.
				continue
			}
			add(row{
				Key:     rowKey{Dimension: dimensionStep, Split: split, Step: step},
				Target:  quota,
				Maximum: quota,
				Rule:    rowHard,
			})
		}
		if total == 0 {
			continue
		}
		add(row{
			Key:     rowKey{Dimension: dimensionSplit, Split: split},
			Target:  total,
			Maximum: total,
			Rule:    rowHard,
		})
	}
	return rows, index
}

// planRow converts one planned quota target into a release row. A clue
// dimension is a soft row; every other dimension is a hard named row. A
// priority the plan marks as coverage is still a hard row at the release level:
// the pass order, not the row, decides when it is filled.
func planRow(target iocontracts.QuotaTarget) row {
	rule := rowHard
	switch target.QuotaDimension {
	case iocontracts.DimensionClueType, iocontracts.DimensionClueReductionForm,
		iocontracts.DimensionOperation:
		rule = rowSoft
	}
	return row{
		Key: rowKey{
			Dimension: target.QuotaDimension,
			Split:     target.Split,
			Step:      target.TaskReasoningStepCount,
			Value:     target.DimensionValue,
		},
		Minimum: target.Minimum,
		Target:  target.ReleaseTargetCount,
		Maximum: target.ReleaseMaximum,
		Rule:    rule,
		Ref: iocontracts.QuotaTargetRef{
			Split:                  target.Split,
			TaskReasoningStepCount: target.TaskReasoningStepCount,
			QuotaDimension:         target.QuotaDimension,
			DimensionValue:         target.DimensionValue,
		},
		Planned: true,
	}
}

// splitStepQuotas returns the release task target of every split and step. The
// plan publishes it; a plan that does not is scaled from the balance split
// shares, so a selection still stops at the split task target.
func splitStepQuotas(plan iocontracts.TaskQuotaPlan, balance shared.BalancePolicy, releaseTarget int) map[iocontracts.Split]map[int]int {
	if len(plan.ReleaseStepQuotas) > 0 {
		return plan.ReleaseStepQuotas
	}
	quotas := map[iocontracts.Split]map[int]int{}
	for split, count := range largestRemainderSplit(releaseTarget, balance.Release.Splits) {
		quotas[split] = map[int]int{0: count}
	}
	return quotas
}

// largestRemainderSplit distributes a total over splits by their shares, with a
// stable order. It mirrors the plan's own allocation so a selection made without
// a step-quota map still stops at each split's share.
func largestRemainderSplit(total int, shares map[shared.Split]float64) map[iocontracts.Split]int {
	result := map[iocontracts.Split]int{}
	if total <= 0 || len(shares) == 0 {
		return result
	}
	splits := make([]shared.Split, 0, len(shares))
	sum := 0.0
	for split := range shares {
		splits = append(splits, split)
		sum += shares[split]
	}
	sort.Slice(splits, func(left, right int) bool { return splits[left] < splits[right] })
	if sum <= 0 {
		return result
	}
	assigned := 0
	remainders := make([]struct {
		split     shared.Split
		remainder float64
	}, 0, len(splits))
	for _, split := range splits {
		exact := float64(total) * shares[split] / sum
		count := int(exact)
		result[iocontracts.Split(split)] = count
		assigned += count
		remainders = append(remainders, struct {
			split     shared.Split
			remainder float64
		}{split: split, remainder: exact - float64(count)})
	}
	sort.SliceStable(remainders, func(left, right int) bool {
		return remainders[left].remainder > remainders[right].remainder
	})
	for index := 0; assigned < total; index++ {
		result[iocontracts.Split(remainders[index%len(remainders)].split)]++
		assigned++
	}
	return result
}

func sortedSteps(steps map[int]int) []int {
	values := make([]int, 0, len(steps))
	for step := range steps {
		values = append(values, step)
	}
	sort.Ints(values)
	return values
}
