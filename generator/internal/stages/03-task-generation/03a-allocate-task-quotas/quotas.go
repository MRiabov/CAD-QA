package allocate_task_quotas

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// PlanVersion is the demand-led plan revision. It replaces the M2-only revision
// (version 2) and allocates the release and candidate targets of
// c-quota-allocation.md.
const PlanVersion = 3

// ParentPlanVersion is the M2-only plan this revision replaces.
const ParentPlanVersion = 2

// p0WarmupStep is the warmup subset's task reasoning step count.
const p0WarmupStep = 1

// planSupport is the plan's supported projection: the dimension values, clue
// categories, and reduction forms the support table marks supported at each
// task reasoning step count.
type planSupport struct {
	steps                []int
	categoriesByStep     map[int][]iocontracts.TargetCategory
	meaningsByStep       map[int][]iocontracts.AnswerMeaning
	formatsByStep        map[int][]iocontracts.AnswerFormat
	clueTypesByStep      map[int][]iocontracts.ClueType
	reductionFormsByStep map[int][]iocontracts.ClueReductionForm
	// jointByStep is the support derivation's joint rows: one constructible
	// category-and-meaning pair per step. A pair absent here is not a cell the
	// plan may demand (TG-32).
	jointByStep map[int][]jointCell
	// operationsByCell is each admitted cell's witness operation set, and
	// operationsByStep is their union at the step. The union is the support the
	// operation target is normalized over; an operation absent from it has no
	// target at that step.
	operationsByCell map[int]map[jointCell][]iocontracts.ClueOperation
	operationsByStep map[int][]iocontracts.ClueOperation
	// censusBySplit is each split's program census. A joint pair is planned
	// only when one program in the split has a bound at the step.
	censusBySplit map[iocontracts.Split][]iocontracts.ProgramCapabilityCensus
}

// jointCell is one constructible target category and answer meaning at a step.
type jointCell struct {
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
}

// censusBySplit groups the program census by the split each program is assigned
// to. It is the pool half of the joint admission test.
func censusBySplit(
	entries map[string]iocontracts.ProgramCensusEntry,
	programs []ProgramGraph,
	assignment map[string]iocontracts.Split,
) map[iocontracts.Split][]iocontracts.ProgramCapabilityCensus {
	bySplit := map[iocontracts.Split][]iocontracts.ProgramCapabilityCensus{}
	for _, program := range programs {
		entry, ok := entries[program.ProgramSHA256]
		if !ok {
			continue
		}
		split := assignment[program.CadevolveProgramFamilyID]
		bySplit[split] = append(bySplit[split], entry.Census)
	}
	return bySplit
}

// plannedCells returns the joint cells a split may plan at one step: a pair is
// admitted only when the support derivation witnessed it and at least one
// program in the split has a census bound at that step. When the caller supplies
// no census (a hand-built package test), only the support half applies.
func plannedCells(support planSupport, split iocontracts.Split, step int) []jointCell {
	cells := make([]jointCell, 0, len(support.jointByStep[step]))
	for _, cell := range support.jointByStep[step] {
		if censuses, ok := support.censusBySplit[split]; ok && len(censuses) > 0 && !censusHasCell(censuses, cell, step) {
			continue
		}
		cells = append(cells, cell)
	}
	sort.Slice(cells, func(left, right int) bool {
		if cells[left].category != cells[right].category {
			return cells[left].category < cells[right].category
		}
		return cells[left].meaning < cells[right].meaning
	})
	return cells
}

func censusHasCell(censuses []iocontracts.ProgramCapabilityCensus, cell jointCell, step int) bool {
	for _, census := range censuses {
		for _, bound := range census.MaxTaskReasoningStepCount {
			if bound.TargetCategory == cell.category && bound.AnswerMeaning == cell.meaning && bound.MaxSteps >= step {
				return true
			}
		}
	}
	return false
}

// stepShares filters the one task reasoning step mapping to the release scope
// and normalizes the in-scope weights to one (Q12, TG-20). There is no second
// P0 fallback mapping.
func stepShares(policy shared.BalancePolicy, steps []int) (map[int]float64, error) {
	shares := map[int]float64{}
	total := 0.0
	for _, step := range steps {
		share, ok := policy.TaskReasoningStepShare[step]
		if !ok || share <= 0 {
			return nil, fmt.Errorf("balance policy has no positive step share for task reasoning step %d", step)
		}
		shares[step] = share
		total += share
	}
	if total <= 0 {
		return nil, fmt.Errorf("balance policy step shares sum to %g", total)
	}
	for step := range shares {
		shares[step] /= total
	}
	return shares, nil
}

// stepQuotas allocates an exact task count over the supported steps with one
// largest-remainder pass.
func stepQuotas(total int, shares map[int]float64, seed int64) map[int]int {
	weights := map[string]float64{}
	for step, share := range shares {
		weights[strconv.Itoa(step)] = share
	}
	remainders := largestRemainder(total, weights, seed, "step")
	quotas := map[int]int{}
	for step := range shares {
		quotas[step] = remainders[strconv.Itoa(step)]
	}
	return quotas
}

// largestRemainder normalizes the weights, floors each weighted share, then
// distributes the remaining units one at a time to the largest fractional
// remainders, breaking ties by sha256(seed || key || value).
func largestRemainder(total int, weights map[string]float64, seed int64, key string) map[string]int {
	counts := map[string]int{}
	keys := make([]string, 0, len(weights))
	sum := 0.0
	for value, weight := range weights {
		keys = append(keys, value)
		sum += weight
	}
	sort.Strings(keys)
	if total <= 0 || len(keys) == 0 || sum <= 0 {
		return counts
	}
	type remainder struct {
		value    string
		fraction float64
		tieBreak string
	}
	remainders := make([]remainder, 0, len(keys))
	assigned := 0
	for _, value := range keys {
		exact := float64(total) * weights[value] / sum
		floor := int(math.Floor(exact))
		counts[value] = floor
		assigned += floor
		remainders = append(remainders, remainder{
			value:    value,
			fraction: exact - float64(floor),
			tieBreak: tieBreak(seed, key+"|"+value),
		})
	}
	slices.SortFunc(remainders, func(left, right remainder) int {
		if left.fraction != right.fraction {
			if left.fraction > right.fraction {
				return -1
			}
			return 1
		}
		return strings.Compare(left.tieBreak, right.tieBreak)
	})
	for index := 0; assigned < total; index++ {
		counts[remainders[index%len(remainders)].value]++
		assigned++
	}
	return counts
}

func tieBreak(seed int64, key string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", seed, key)))
	return hex.EncodeToString(digest[:])
}

// coverageCounts allocates one unit to every value before it allocates a
// second, so the coverage floor is never starved by a later value (TG-2).
func coverageCounts(total int, weights map[string]float64, seed int64, key string) map[string]int {
	counts := map[string]int{}
	for value := range weights {
		counts[value] = 0
	}
	if total <= 0 || len(weights) == 0 {
		return counts
	}
	if total < len(weights) {
		// The quota cannot cover every value: the largest-weight values take
		// one task each and the rest take zero (TG-32, c-quota-allocation.md).
		keys := make([]string, 0, len(weights))
		for value := range weights {
			keys = append(keys, value)
		}
		sort.Slice(keys, func(left, right int) bool {
			if weights[keys[left]] != weights[keys[right]] {
				return weights[keys[left]] > weights[keys[right]]
			}
			return tieBreak(seed, key+"|"+keys[left]) < tieBreak(seed, key+"|"+keys[right])
		})
		for _, value := range keys[:total] {
			counts[value] = 1
		}
		return counts
	}
	remainders := largestRemainder(total-len(weights), weights, seed, key)
	for value := range weights {
		counts[value] = 1 + remainders[value]
	}
	return counts
}

// dimensionBounds returns the acceptance range for one dimension value. A
// lower bound rounds up and an upper bound rounds down (c-quota-allocation.md).
// splitReleaseTarget is the split's release task target; for clue type the
// denominator is the step's planned clue occurrences.
func dimensionBounds(
	policy shared.BalancePolicy,
	dimension iocontracts.QuotaDimension,
	value string,
	targetCount, denominator, splitReleaseTarget int, oversampling float64,
) (int, int, int) {
	dimensionPolicy := policy.Dimensions[string(dimension)]
	minShare := dimensionPolicy.Min
	maxShare := dimensionPolicy.Max
	if override, ok := dimensionPolicy.Values[value]; ok {
		if override.Min != nil {
			minShare = override.Min
		}
		if override.Max != nil {
			maxShare = override.Max
		}
	}
	minimum := 1
	releaseMaximum := denominator
	switch dimension {
	case iocontracts.DimensionTargetCategory:
		minimum = 1
		releaseMaximum = floorShareOr(maxShare, splitReleaseTarget, denominator)
	case iocontracts.DimensionClueType, iocontracts.DimensionOperation:
		minimum = 1
		releaseMaximum = floorShareOr(maxShare, denominator, denominator)
	case iocontracts.DimensionClueReductionForm:
		minimum = 1
		releaseMaximum = maxInt(1, denominator)
	case iocontracts.DimensionAnswerFormat, iocontracts.DimensionAnswerMeaning:
		minimum = maxInt(1, ceilHalf(targetCount))
		if minShare != nil {
			minimum = maxInt(minimum, shared.CeilShare(*minShare, splitReleaseTarget))
		}
		releaseMaximum = minInt(maxInt(1, 2*targetCount), splitReleaseTarget)
		if maxShare != nil {
			releaseMaximum = minInt(releaseMaximum, shared.FloorShare(*maxShare, splitReleaseTarget))
		}
	}
	if releaseMaximum < minimum {
		// Do not drop a supported value to satisfy a cap: coverage wins and the
		// conflict is recorded on the row.
		releaseMaximum = minimum
	}
	candidateMaximum := int(math.Ceil(float64(oversampling) * float64(releaseMaximum)))
	if candidateMaximum < releaseMaximum {
		candidateMaximum = releaseMaximum
	}
	return minimum, releaseMaximum, candidateMaximum
}

func floorShareOr(share *float64, total, fallback int) int {
	if share == nil {
		return maxInt(1, fallback)
	}
	return maxInt(1, shared.FloorShare(*share, total))
}

func ceilHalf(value int) int {
	return int(math.Ceil(0.5 * float64(value)))
}

// priorityFor classifies a target row into the shared deficit-fill tier. A row
// whose target is the coverage floor is coverage; a share-bearing target is
// balance; a capped target with no headroom is volume.
func priorityFor(targetCount, minimum, releaseMaximum int) iocontracts.QuotaPriority {
	switch {
	case targetCount <= minimum:
		return iocontracts.PriorityCoverage
	case releaseMaximum > targetCount:
		return iocontracts.PriorityBalance
	default:
		return iocontracts.PriorityVolume
	}
}

// subsetForStep is the warmup and main rule: warmup at step 1, main otherwise.
func subsetForStep(step int) iocontracts.Subset {
	if step == p0WarmupStep {
		return iocontracts.SubsetWarmup
	}
	return iocontracts.SubsetMain
}

func splitOrder() []iocontracts.Split {
	return []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest}
}

// splitTargets allocates an exact task count over the release splits.
func splitTargets(policy shared.BalancePolicy, total int, seed int64) map[iocontracts.Split]int {
	weights := map[string]float64{}
	for split, share := range policy.Release.Splits {
		weights[string(split)] = share
	}
	counts := largestRemainder(total, weights, seed, "split")
	result := map[iocontracts.Split]int{}
	for _, split := range splitOrder() {
		result[split] = counts[string(split)]
	}
	return result
}

// candidateTaskTarget is release.tasks_min * candidate_oversampling. The factor
// is a policy value, so the candidate pool can be larger than the release.
func candidateTaskTarget(tasksMin int, oversampling float64) int {
	return int(math.Round(float64(tasksMin) * oversampling))
}

// programTaskCap is the 1% cap: a ceiling on one program's release tasks, not a
// quota (c-quota-allocation.md#program-capacity-and-split-assignment).
func programTaskCap(policy shared.BalancePolicy) int {
	return maxInt(1, shared.FloorShare(policy.Release.CadModelMaxShare, policy.Release.TasksMin))
}

// programTaskCapForRelease is the 1% cap at a release target. A top-up raises
// the target, so the cap is computed from the new release count, not the
// policy file's tasks_min.
func programTaskCapForRelease(policy shared.BalancePolicy, releaseTaskCount int) int {
	return maxInt(1, shared.FloorShare(policy.Release.CadModelMaxShare, releaseTaskCount))
}

// familyTaskCapacity is program count times the per-program cap.
func familyTaskCapacity(programCount, perProgramCap int) int {
	if programCount <= 0 {
		return 0
	}
	return programCount * perProgramCap
}

// familyClueTypes is the clue types one family capabilityProfile can construct.
func familyClueTypes(familyProfile iocontracts.FamilyProfile) []iocontracts.ClueType {
	values := []iocontracts.ClueType{}
	for _, constructor := range familyProfile.ClueConstructors {
		values = appendUniqueValue(values, constructor.ClueType)
	}
	sort.Slice(values, func(left, right int) bool { return values[left] < values[right] })
	return values
}

// assignFamilySplits assigns each family to exactly one split with
// deterministic greedy balancing: order by capacity descending then by
// sha256(seed || family_id), and place each family in the split with the
// largest positive task shortfall, breaking ties in train, validation, test
// order. When every split is at or above its target, the family goes to the
// split with the largest remaining need.
func assignFamilySplits(families []string, capacities map[string]int, targets map[iocontracts.Split]int, seed int64, pinned map[string]iocontracts.Split) map[string]iocontracts.Split {
	assignment := map[string]iocontracts.Split{}
	assigned := map[iocontracts.Split]int{}
	order := make([]string, 0, len(families))
	for _, family := range families {
		split, ok := pinned[family]
		if !ok {
			order = append(order, family)
			continue
		}
		if _, valid := targets[split]; !valid {
			order = append(order, family)
			continue
		}
		assignment[family] = split
		assigned[split] += capacities[family]
	}
	sort.Slice(order, func(left, right int) bool {
		if capacities[order[left]] != capacities[order[right]] {
			return capacities[order[left]] > capacities[order[right]]
		}
		return tieBreak(seed, "family|"+order[left]) < tieBreak(seed, "family|"+order[right])
	})
	for _, family := range order {
		split := iocontracts.SplitTrain
		best := math.Inf(-1)
		for _, candidate := range splitOrder() {
			need := targets[candidate] - assigned[candidate]
			if need > 0 && float64(need) > best {
				best = float64(need)
				split = candidate
			}
		}
		if best < 0 {
			best = math.Inf(-1)
			for _, candidate := range splitOrder() {
				need := targets[candidate] - assigned[candidate]
				if float64(need) > best {
					best = float64(need)
					split = candidate
				}
			}
		}
		assignment[family] = split
		assigned[split] += capacities[family]
	}
	return assignment
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func containsValue[T comparable](values []T, want T) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func appendUniqueValue[T comparable](values []T, value T) []T {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func operationStrings(values []iocontracts.ClueOperation) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}

func targetCategoryStrings(values []iocontracts.TargetCategory) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}

func answerMeaningStrings(values []iocontracts.AnswerMeaning) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}

func answerFormatStrings(values []iocontracts.AnswerFormat) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}

func clueTypeStrings(values []iocontracts.ClueType) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}

func reductionFormStrings(values []iocontracts.ClueReductionForm) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}
