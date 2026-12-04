package allocate_task_quotas

import (
	"math"
	"slices"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// splitShareBudget is one split's cap for a share-bearing task dimension. The
// cap is a share of the split task target, so it is a single budget shared by
// the dimension's step rows
// (c-quota-allocation.md#coverage-bounds-and-plan-caps).
type splitShareBudget struct {
	caps      map[string]int
	steps     []int
	quotas    map[int]int
	supported map[int][]string
	used      map[string]int
	reported  map[string]bool
}

// newSplitShareBudget reads the dimension's release cap from the policy once
// per split. A value without a cap is absent from the map, which the allocator
// reads as unlimited. The candidate level scales the release cap by the
// oversampling factor, so the two levels use the same rule.
func newSplitShareBudget(
	policy shared.BalancePolicy,
	dimension iocontracts.QuotaDimension,
	values []string,
	steps []int,
	quotas map[int]int,
	supported map[int][]string,
	splitTaskTarget int,
	oversampling float64,
) *splitShareBudget {
	caps := map[string]int{}
	dimensionPolicy := policy.Dimensions[string(dimension)]
	for _, value := range values {
		maxShare := dimensionPolicy.Max
		if override, ok := dimensionPolicy.Values[value]; ok && override.Max != nil {
			maxShare = override.Max
		}
		if maxShare == nil {
			continue
		}
		cap := shared.FloorShare(*maxShare, splitTaskTarget)
		caps[value] = int(math.Ceil(oversampling * float64(cap)))
	}
	return &splitShareBudget{
		caps:      caps,
		steps:     steps,
		quotas:    quotas,
		supported: supported,
		used:      map[string]int{},
		reported:  map[string]bool{},
	}
}

// room returns the units a value may still take at this step before its split
// cap, after the later steps' spend and the coverage floor the earlier steps
// cannot avoid. It returns false when the dimension value has no cap.
func (b *splitShareBudget) room(step int, value string) (int, bool) {
	cap, ok := b.caps[value]
	if !ok {
		return 0, false
	}
	room := cap - b.used[value] - b.reserve(step, value)
	if room < 1 {
		room = 1
	}
	return room, true
}

// capacity returns the dimension value's split cap, when it has one.
func (b *splitShareBudget) capacity(value string) (int, bool) {
	cap, ok := b.caps[value]
	return cap, ok
}

// commit records one step's spend of a dimension value.
func (b *splitShareBudget) commit(value string, count int) {
	b.used[value] += count
}

// apply caps one step row against the dimension value's remaining split budget.
// It returns the allocated counts, which keep the raw total, and the values whose
// split total has just crossed their cap. A step where the dimension value is the only
// supported one cannot move a unit elsewhere, so it takes its raw count and the
// conflict is recorded here.
func (b *splitShareBudget) apply(step int, raw, floors map[string]int) (map[string]int, []string) {
	values := sortedCountKeys(raw)
	total := 0
	for _, value := range values {
		total += raw[value]
	}
	if total <= 0 {
		return raw, nil
	}
	if len(b.supported[step]) == 1 {
		for _, value := range values {
			b.used[value] += raw[value]
		}
		return raw, b.newlyOver(values)
	}
	ceilings := make(map[string]int, len(values))
	for _, value := range values {
		cap, ok := b.caps[value]
		if !ok {
			ceilings[value] = total
			continue
		}
		room := cap - b.used[value] - b.reserve(step, value)
		if room < 1 {
			room = 1
		}
		ceilings[value] = room
	}
	counts := cappedCounts(raw, floors, ceilings)
	for _, value := range values {
		b.used[value] += counts[value]
	}
	return counts, b.newlyOver(values)
}

// reserve is the coverage floor the earlier steps cannot avoid: one task per
// earlier step where the dimension value is supported, or the whole of that
// step's Task reasoning step quota when it is the only supported value there.
// Steps are allocated high to low, so the earlier steps have not spent their
// floor yet. A step the split does not plan reserves nothing.
func (b *splitShareBudget) reserve(step int, value string) int {
	reserved := 0
	for _, earlier := range b.steps {
		if earlier >= step {
			continue
		}
		quota := b.quotas[earlier]
		if quota <= 0 {
			continue
		}
		supported := b.supported[earlier]
		if len(supported) == 1 && supported[0] == value {
			reserved += quota
			continue
		}
		if slices.Contains(supported, value) {
			reserved++
		}
	}
	return reserved
}

// newlyOver reports each value once, at the step where its split total first
// crosses its cap.
func (b *splitShareBudget) newlyOver(values []string) []string {
	over := []string{}
	for _, value := range values {
		cap, ok := b.caps[value]
		if !ok || b.reported[value] || b.used[value] <= cap {
			continue
		}
		b.reported[value] = true
		over = append(over, value)
	}
	return over
}

// cappedCounts redistributes one step's raw counts under per-value ceilings
// while keeping the raw total and every value's floor. It fills toward the raw
// count, and when no value has room under its ceiling it keeps adding to the
// value furthest below its raw count; the caller records the cap conflict if
// that leaves the split total over the cap.
func cappedCounts(raw, floors, ceilings map[string]int) map[string]int {
	values := sortedCountKeys(raw)
	total := 0
	for _, value := range values {
		total += raw[value]
	}
	counts := make(map[string]int, len(values))
	assigned := 0
	for _, value := range values {
		floor := floors[value]
		if floor < 0 {
			floor = 0
		}
		if floor > total {
			floor = total
		}
		counts[value] = floor
		assigned += floor
	}
	for assigned < total {
		pick := ""
		bestDeficit := -total - 1
		for _, value := range values {
			if counts[value] >= ceilings[value] {
				continue
			}
			deficit := raw[value] - counts[value]
			if deficit > bestDeficit || (deficit == bestDeficit && (pick == "" || value < pick)) {
				pick = value
				bestDeficit = deficit
			}
		}
		if pick == "" {
			for _, value := range values {
				deficit := raw[value] - counts[value]
				if pick == "" || deficit > bestDeficit || (deficit == bestDeficit && value < pick) {
					pick = value
					bestDeficit = deficit
				}
			}
		}
		counts[pick]++
		assigned++
	}
	return counts
}

// supportedByStep returns each step's supported values and the union over the
// split, so the cap lookup covers a value the step set does not mention.
func supportedByStep[T ~string](steps []int, byStep map[int][]T) (map[int][]string, []string) {
	supported := map[int][]string{}
	union := []string{}
	for _, step := range steps {
		values := make([]string, 0, len(byStep[step]))
		for _, value := range byStep[step] {
			values = append(values, string(value))
			if !slices.Contains(union, string(value)) {
				union = append(union, string(value))
			}
		}
		supported[step] = values
	}
	slices.Sort(union)
	return supported, union
}

func sortedCountKeys[V any](counts map[string]V) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
