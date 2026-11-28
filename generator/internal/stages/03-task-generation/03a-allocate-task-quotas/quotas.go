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

// PlanVersion is the first M2-only P0-W5 plan revision. It replaces the W2
// one-cell skeleton (version 1) and names only the cells the P0-W4a
// constructor implements.
const PlanVersion = 2

// ParentPlanVersion is the W2 one-cell plan this revision replaces.
const ParentPlanVersion = 1

// m2MaxPlanStep is the highest task reasoning step count the M2 constructor
// reaches: the M2 golden records are a 1-step volume task, a 2-step area task,
// and a 3-step length task.
const m2MaxPlanStep = 3

// m2WarmupStep is the warmup subset's task reasoning step count.
const m2WarmupStep = 1

// m2Cell is one target category and answer meaning the P0-W4a constructor
// constructs. The plan names only these cells; a W4b cell would reach 03b as a
// request it cannot construct.
type m2Cell struct {
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
	format   iocontracts.AnswerFormat
}

func (c m2Cell) key() string {
	return string(c.category) + "|" + string(c.meaning) + "|" + string(c.format)
}

// m2Cells is the closed P0-W4a construction set (03b a-construction.md).
var m2Cells = []m2Cell{
	{category: iocontracts.TargetSolidState, meaning: iocontracts.AnswerVolume, format: iocontracts.FormatNumber},
	{category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea, format: iocontracts.FormatNumber},
	{category: iocontracts.TargetEdge, meaning: iocontracts.AnswerLength, format: iocontracts.FormatNumber},
}

// m2Support is the plan's supported M2 projection: the cells, dimension
// values, clue types, and reduction forms the pool can construct at each
// task reasoning step count.
type m2Support struct {
	steps                []int
	cellsByStep          map[int][]m2Cell
	categoriesByStep     map[int][]iocontracts.TargetCategory
	meaningsByStep       map[int][]iocontracts.AnswerMeaning
	formatsByStep        map[int][]iocontracts.AnswerFormat
	clueTypesByStep      map[int][]iocontracts.ClueType
	reductionFormsByStep map[int][]iocontracts.ClueReductionForm
}

// cellsByStep projects one census's capabilities into the M2 cells it can
// construct and the step counts it can construct them at. A value answer needs
// an answer step; when the target category has more than one candidate the
// first step count needs one clue to bind it.
func cellsByStep(entityCounts map[iocontracts.TargetCategory]int, bounds []iocontracts.TaskStepBound) map[int][]m2Cell {
	byStep := map[int][]m2Cell{}
	for _, cell := range m2Cells {
		bound, ok := censusBound(bounds, cell.category, cell.meaning)
		if !ok {
			continue
		}
		minimum := minBuildStep(cell.category, entityCounts)
		maximum := bound
		if maximum > m2MaxPlanStep {
			maximum = m2MaxPlanStep
		}
		for step := minimum; step <= maximum; step++ {
			byStep[step] = appendCell(byStep[step], cell)
		}
	}
	return byStep
}

func censusBound(bounds []iocontracts.TaskStepBound, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) (int, bool) {
	for _, bound := range bounds {
		if bound.TargetCategory == category && bound.AnswerMeaning == meaning {
			return bound.MaxSteps, true
		}
	}
	return 0, false
}

func minBuildStep(category iocontracts.TargetCategory, entityCounts map[iocontracts.TargetCategory]int) int {
	if category == iocontracts.TargetSolidState {
		return 1
	}
	if entityCounts[category] <= 1 {
		return 1
	}
	return 2
}

func appendCell(cells []m2Cell, cell m2Cell) []m2Cell {
	for _, existing := range cells {
		if existing.key() == cell.key() {
			return cells
		}
	}
	return append(cells, cell)
}

// buildSupport unions the per-program cells into the plan's supported set and
// derives the independent dimension values and clue shapes at each step. The
// clue shapes are the family profiles' constructors; a constructor no family
// has is not a supported clue type.
func buildSupport(entries []iocontracts.ProgramCensusEntry, profiles map[string]iocontracts.FamilyProfile) m2Support {
	support := m2Support{
		cellsByStep:          map[int][]m2Cell{},
		categoriesByStep:     map[int][]iocontracts.TargetCategory{},
		meaningsByStep:       map[int][]iocontracts.AnswerMeaning{},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{},
		clueTypesByStep:      map[int][]iocontracts.ClueType{},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
	}
	stepSet := map[int]struct{}{}
	for _, entry := range entries {
		for step, cells := range cellsByStep(entry.Census.EntityCounts, entry.Census.MaxTaskReasoningStepCount) {
			stepSet[step] = struct{}{}
			for _, cell := range cells {
				support.cellsByStep[step] = appendCell(support.cellsByStep[step], cell)
			}
		}
	}
	for step := range stepSet {
		support.steps = append(support.steps, step)
	}
	sort.Ints(support.steps)
	property, relation := familyClueShapes(profiles)
	for _, step := range support.steps {
		cells := support.cellsByStep[step]
		for _, cell := range cells {
			support.categoriesByStep[step] = appendUniqueValue(support.categoriesByStep[step], cell.category)
			support.meaningsByStep[step] = appendUniqueValue(support.meaningsByStep[step], cell.meaning)
			support.formatsByStep[step] = appendUniqueValue(support.formatsByStep[step], cell.format)
		}
		if step < 2 {
			continue
		}
		if property {
			support.clueTypesByStep[step] = appendUniqueValue(support.clueTypesByStep[step], iocontracts.ClueProperty)
		}
		if relation {
			support.clueTypesByStep[step] = appendUniqueValue(support.clueTypesByStep[step], iocontracts.ClueRelation)
			support.reductionFormsByStep[step] = appendUniqueValue(
				support.reductionFormsByStep[step],
				iocontracts.ReductionFiltered,
			)
		}
	}
	return support
}

// familyClueShapes reports whether any family familyProfile has a property or
// relation constructor.
func familyClueShapes(profiles map[string]iocontracts.FamilyProfile) (property, relation bool) {
	for _, familyProfile := range profiles {
		for _, constructor := range familyProfile.ClueConstructors {
			switch constructor.ClueType {
			case iocontracts.ClueProperty:
				property = true
			case iocontracts.ClueRelation:
				relation = true
			}
		}
	}
	return property, relation
}

// familyClueTypes is the clue types one family familyProfile can construct.
func familyClueTypes(familyProfile iocontracts.FamilyProfile) []iocontracts.ClueType {
	values := []iocontracts.ClueType{}
	for _, constructor := range familyProfile.ClueConstructors {
		values = appendUniqueValue(values, constructor.ClueType)
	}
	sort.Slice(values, func(left, right int) bool { return values[left] < values[right] })
	return values
}

// stepShares selects the task reasoning step mix for the run scope and
// renormalizes it over the steps the M2 cells support. The 6-10 tail is P1, so
// a P0 run uses the fallback mix; the M2 revision is narrower again because it
// plans only the cells the constructor implements.
func stepShares(policy shared.BalancePolicy, scope iocontracts.ImplementationScope, steps []int) (map[int]float64, error) {
	taskReasoningStepShare := policy.TaskReasoningStepShare
	if scope == iocontracts.ScopeP0 {
		taskReasoningStepShare = policy.TaskReasoningStepShareP0Fallback
	}
	shares := map[int]float64{}
	total := 0.0
	for _, step := range steps {
		share, ok := taskReasoningStepShare[step]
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

// stepQuotas allocates the exact release task count over the supported steps
// with one largest-remainder pass.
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
		for value := range weights {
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

// conditionalShares normalizes the global quota shares over the values
// supported at one task reasoning step count (03a b-balance.md).
func conditionalShares(policy shared.BalancePolicy, dimension string, values []string) map[string]float64 {
	shares := map[string]float64{}
	sum := 0.0
	for _, value := range values {
		share := dimensionShare(policy, dimension, value)
		shares[value] = share
		sum += share
	}
	if sum <= 0 {
		for _, value := range values {
			shares[value] = 1
		}
		sum = float64(len(values))
	}
	for _, value := range values {
		shares[value] /= sum
	}
	return shares
}

// dimensionShare returns the global share target for one dimension value. A
// dimension or value with no target uses an equal share, which is represented
// as 1 before normalization.
func dimensionShare(policy shared.BalancePolicy, dimension, value string) float64 {
	dimensionPolicy := policy.Dimensions[dimension]
	target := dimensionPolicy.Target
	if override, ok := dimensionPolicy.Values[value]; ok && override.Target != nil {
		target = override.Target
	}
	if target == nil || target.Equal {
		return 1
	}
	return target.Share
}

// dimensionBounds returns the acceptance range for one dimension value. A
// lower bound rounds up and an upper bound rounds down (c-quota-allocation.md).
// The plan caps and the plan minimum are release-level shares; clue type is
// capped over the step's planned clue occurrences.
func dimensionBounds(policy shared.BalancePolicy, dimension, value string, targetCount, total, releaseTasks int) (int, int) {
	dimensionPolicy := policy.Dimensions[dimension]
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
	maximum := total
	switch dimension {
	case string(iocontracts.DimensionTargetCategory):
		minimum = 1
		maximum = floorShare(maxShare, releaseTasks, releaseTasks)
	case string(iocontracts.DimensionClueType):
		minimum = 1
		maximum = floorShare(maxShare, total, total)
	case string(iocontracts.DimensionClueReductionForm):
		minimum = 1
		maximum = maxInt(1, total)
	case string(iocontracts.DimensionAnswerFormat), string(iocontracts.DimensionAnswerMeaning):
		minimum = maxInt(1, ceilHalf(targetCount))
		if minShare != nil {
			minimum = maxInt(minimum, ceilShare(*minShare, releaseTasks))
		}
		maximum = minInt(2*targetCount, releaseTasks)
		if maxShare != nil {
			maximum = minInt(maximum, floorShare(maxShare, releaseTasks, releaseTasks))
		}
	}
	maximum = minInt(maximum, total)
	if maximum < minimum {
		maximum = minimum
	}
	return minimum, maximum
}

func floorShare(share *float64, total int, fallback int) int {
	if share == nil {
		return fallback
	}
	return int(math.Floor(*share * float64(total)))
}

func ceilShare(share float64, total int) int {
	return int(math.Ceil(share * float64(total)))
}

func ceilHalf(value int) int {
	return int(math.Ceil(0.5 * float64(value)))
}

// globalTargets allocates the independent quota dimension targets and clue
// quotas for every supported step count.
func globalTargets(policy shared.BalancePolicy, support m2Support, quotas map[int]int, releaseTasks int, seed int64) ([]iocontracts.QuotaTarget, []iocontracts.ClueQuota, map[int]int) {
	targets := []iocontracts.QuotaTarget{}
	clueQuotas := []iocontracts.ClueQuota{}
	clueOccurrences := map[int]int{}
	for _, step := range support.steps {
		total := quotas[step]
		occurrences := total * (step - 1)
		clueOccurrences[step] = occurrences
		targets = append(targets, dimensionTargets(policy, step, iocontracts.DimensionTargetCategory,
			targetCategoryStrings(support.categoriesByStep[step]), total, releaseTasks, seed)...)
		if occurrences > 0 {
			clueTargets := dimensionTargets(policy, step, iocontracts.DimensionClueType,
				clueTypeStrings(support.clueTypesByStep[step]), occurrences, releaseTasks, seed)
			targets = append(targets, clueTargets...)
			clueQuotas = append(clueQuotas, clueQuotaRows(clueTargets)...)
			targets = append(targets, dimensionTargets(policy, step, iocontracts.DimensionClueReductionForm,
				reductionFormStrings(support.reductionFormsByStep[step]), occurrences, releaseTasks, seed)...)
		}
		targets = append(targets, dimensionTargets(policy, step, iocontracts.DimensionAnswerMeaning,
			answerMeaningStrings(support.meaningsByStep[step]), total, releaseTasks, seed)...)
		targets = append(targets, dimensionTargets(policy, step, iocontracts.DimensionAnswerFormat,
			answerFormatStrings(support.formatsByStep[step]), total, releaseTasks, seed)...)
	}
	return targets, clueQuotas, clueOccurrences
}

// dimensionTargets allocates one dimension's independent targets at one step.
func dimensionTargets(policy shared.BalancePolicy, step int, dimension iocontracts.QuotaDimension, values []string, total, releaseTasks int, seed int64) []iocontracts.QuotaTarget {
	if len(values) == 0 {
		return nil
	}
	sorted := slices.Clone(values)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	shares := conditionalShares(policy, string(dimension), sorted)
	counts := coverageCounts(total, shares, seed, fmt.Sprintf("dimension|%s|%d", dimension, step))
	targets := make([]iocontracts.QuotaTarget, 0, len(sorted))
	for _, value := range sorted {
		minimum, maximum := dimensionBounds(policy, string(dimension), value, counts[value], total, releaseTasks)
		count := counts[value]
		if count < minimum {
			count = minimum
		}
		if count > maximum {
			count = maximum
		}
		targets = append(targets, iocontracts.QuotaTarget{
			TaskReasoningStepCount: step,
			QuotaDimension:         dimension,
			DimensionValue:         value,
			Minimum:                minimum,
			QuotaTargetCount:       count,
			Maximum:                maximum,
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	return targets
}

// clueQuotaRows is the clue-occurrence view of the clue type targets. It reads
// the same targets the plan publishes, so the two views cannot disagree.
func clueQuotaRows(targets []iocontracts.QuotaTarget) []iocontracts.ClueQuota {
	if len(targets) == 0 {
		return nil
	}
	rows := make([]iocontracts.ClueQuota, 0, len(targets))
	for _, target := range targets {
		rows = append(rows, iocontracts.ClueQuota{
			TaskReasoningStepCount: target.TaskReasoningStepCount,
			ClueType:               iocontracts.ClueType(target.DimensionValue),
			Minimum:                target.Minimum,
			TargetCount:            target.QuotaTargetCount,
			Maximum:                target.Maximum,
		})
	}
	return rows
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

// familyStepQuotas divides one family's task quota over the step counts its
// own census supports, so a quota is never assigned to a step the family cannot
// construct.
func familyStepQuotas(family string, familyTaskQuota int, shares map[int]float64, supportedSteps []int, seed int64) map[int]int {
	weights := map[string]float64{}
	for _, step := range supportedSteps {
		if share, ok := shares[step]; ok {
			weights[strconv.Itoa(step)] = share
		}
	}
	quotas := map[int]int{}
	if len(weights) == 0 {
		return quotas
	}
	counts := largestRemainder(familyTaskQuota, weights, seed, "family-step|"+family)
	for _, step := range supportedSteps {
		quotas[step] = counts[strconv.Itoa(step)]
	}
	return quotas
}

// familyTargets projects the independent quota dimensions into one family's
// assignment at the family's step quotas. The counts are the family-scale
// coverage allocation; the global plan's counts are the release-scale target.
func familyTargets(familyProfile iocontracts.FamilyProfile, quotas map[int]int, policy shared.BalancePolicy, seed int64) []iocontracts.QuotaTarget {
	targets := []iocontracts.QuotaTarget{}
	supported := cellsByStep(familyProfile.EntityCounts, familyProfile.MaxTaskReasoningStepCount)
	steps := make([]int, 0, len(quotas))
	for step := range quotas {
		steps = append(steps, step)
	}
	sort.Ints(steps)
	clueTypes := familyClueTypes(familyProfile)
	for _, step := range steps {
		total := quotas[step]
		if total <= 0 {
			continue
		}
		cells := supported[step]
		if len(cells) == 0 {
			continue
		}
		categories := []iocontracts.TargetCategory{}
		meanings := []iocontracts.AnswerMeaning{}
		formats := []iocontracts.AnswerFormat{}
		for _, cell := range cells {
			categories = appendUniqueValue(categories, cell.category)
			meanings = appendUniqueValue(meanings, cell.meaning)
			formats = appendUniqueValue(formats, cell.format)
		}
		targets = append(targets, familyDimensionTargets(policy, step, iocontracts.DimensionTargetCategory,
			targetCategoryStrings(categories), total, familyProfile.CadevolveProgramFamilyID, seed)...)
		occurrences := total * (step - 1)
		if occurrences > 0 {
			targets = append(targets, familyDimensionTargets(policy, step, iocontracts.DimensionClueType,
				clueTypeStrings(clueTypes), occurrences, familyProfile.CadevolveProgramFamilyID, seed)...)
			if containsClueType(clueTypes, iocontracts.ClueRelation) {
				targets = append(targets, iocontracts.QuotaTarget{
					TaskReasoningStepCount: step,
					QuotaDimension:         iocontracts.DimensionClueReductionForm,
					DimensionValue:         string(iocontracts.ReductionFiltered),
					Minimum:                1,
					QuotaTargetCount:       1,
					Maximum:                maxInt(1, occurrences),
					Priority:               iocontracts.PriorityCoverage,
				})
			}
		}
		targets = append(targets, familyDimensionTargets(policy, step, iocontracts.DimensionAnswerMeaning,
			answerMeaningStrings(meanings), total, familyProfile.CadevolveProgramFamilyID, seed)...)
		targets = append(targets, familyDimensionTargets(policy, step, iocontracts.DimensionAnswerFormat,
			answerFormatStrings(formats), total, familyProfile.CadevolveProgramFamilyID, seed)...)
	}
	return targets
}

func familyDimensionTargets(policy shared.BalancePolicy, step int, dimension iocontracts.QuotaDimension, values []string, total int, family string, seed int64) []iocontracts.QuotaTarget {
	if len(values) == 0 {
		return nil
	}
	sorted := slices.Clone(values)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	shares := conditionalShares(policy, string(dimension), sorted)
	counts := coverageCounts(total, shares, seed, fmt.Sprintf("family-dimension|%s|%s|%d", family, dimension, step))
	targets := make([]iocontracts.QuotaTarget, 0, len(sorted))
	for _, value := range sorted {
		count := counts[value]
		targets = append(targets, iocontracts.QuotaTarget{
			TaskReasoningStepCount: step,
			QuotaDimension:         dimension,
			DimensionValue:         value,
			Minimum:                1,
			QuotaTargetCount:       count,
			Maximum:                maxInt(1, total),
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	return targets
}

func containsClueType(values []iocontracts.ClueType, want iocontracts.ClueType) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// assignFamilySplits assigns each family to exactly one split with
// deterministic greedy balancing: order by capacity descending then by
// sha256(seed || family_id), and place each family in the split with the
// largest remaining task shortfall.
func assignFamilySplits(families []string, capacities map[string]int, targets map[iocontracts.Split]int, seed int64) map[string]iocontracts.Split {
	order := slices.Clone(families)
	sort.Slice(order, func(left, right int) bool {
		if capacities[order[left]] != capacities[order[right]] {
			return capacities[order[left]] > capacities[order[right]]
		}
		return tieBreak(seed, "family|"+order[left]) < tieBreak(seed, "family|"+order[right])
	})
	remaining := map[iocontracts.Split]int{}
	assigned := map[iocontracts.Split]int{}
	for _, split := range splitOrder() {
		remaining[split] = targets[split]
	}
	assignment := map[string]iocontracts.Split{}
	for _, family := range order {
		split := iocontracts.SplitTrain
		best := math.Inf(-1)
		for _, candidate := range splitOrder() {
			if targets[candidate] <= 0 {
				continue
			}
			share := float64(remaining[candidate]) / float64(targets[candidate])
			if share > best {
				best = share
				split = candidate
			}
		}
		assignment[family] = split
		assigned[split] += capacities[family]
		remaining[split] -= capacities[family]
	}
	return assignment
}

// allocateFamilyQuotas allocates each Split task target over its families by
// capacity, capped by each family's task capacity.
func allocateFamilyQuotas(families []string, capacities map[string]int, assignment map[string]iocontracts.Split, targets map[iocontracts.Split]int, seed int64) map[string]int {
	quotas := map[string]int{}
	for _, split := range splitOrder() {
		members := []string{}
		for _, family := range families {
			if assignment[family] == split {
				members = append(members, family)
			}
		}
		if len(members) == 0 {
			continue
		}
		weights := map[string]float64{}
		for _, family := range members {
			weights[family] = float64(capacities[family])
		}
		counts := largestRemainder(targets[split], weights, seed, "family-quota|"+string(split))
		for _, family := range members {
			quota := counts[family]
			if quota > capacities[family] {
				quota = capacities[family]
			}
			quotas[family] = quota
		}
	}
	return quotas
}

// splitOrder is the fixed split iteration order.
func splitOrder() []iocontracts.Split {
	return []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest}
}

// splitTargets allocates the exact release task count over the release splits.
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

// perProgramTaskQuota caps one program's task quota by the CAD-model share and
// gives each program enough average quota to reach the release size
// (c-quota-allocation.md#family-task-capacity).
func perProgramTaskQuota(tasks, usablePrograms int) int {
	cap := maxInt(1, int(math.Floor(0.01*float64(tasks))))
	average := maxInt(1, int(math.Ceil(float64(tasks)/float64(maxInt(1, usablePrograms)))))
	if cap < average {
		return cap
	}
	return average
}

// familyTaskCapacity is the family task capacity: program count times the
// per-program quota times the probe success rate, which is 1.0 when no probe
// ran.
func familyTaskCapacity(programCount, perProgram int, probeSuccessRate float64) int {
	if programCount <= 0 {
		return 0
	}
	if probeSuccessRate <= 0 {
		probeSuccessRate = 1.0
	}
	return int(math.Floor(float64(programCount) * float64(perProgram) * probeSuccessRate))
}

// attemptBudget is the construction batch budget for one family and step
// count: ceil(quota * attempt_multiplier).
func attemptBudget(quota int, multiplier float64) int {
	if quota <= 0 {
		return 0
	}
	return int(math.Ceil(float64(quota) * multiplier))
}

// subsetForStep is the warmup and main rule: warmup at step 1, main otherwise.
func subsetForStep(step int) iocontracts.Subset {
	if step == m2WarmupStep {
		return iocontracts.SubsetWarmup
	}
	return iocontracts.SubsetMain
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

func appendUniqueValue[T comparable](values []T, value T) []T {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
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
