package construct_task_definitions

import (
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// constructionRequest is one cell the plan assigns to one program at one task
// reasoning step count.
type constructionRequest struct {
	family   string
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
	format   iocontracts.AnswerFormat
	steps    int
	quota    int
}

func (r constructionRequest) key() string {
	return fmt.Sprintf("%d|%s|%s|%s", r.steps, r.category, r.meaning, r.format)
}

// familyShare is the per-program share of a family's plan quotas. The plan
// budgets per family and step count (TG-10); a program pass gets a deterministic
// share of it, so parallel program passes cannot race for one counter.
type familyShare struct {
	quotaPerProgram    map[int]int
	attemptsPerProgram map[int]int
}

// planShare divides the family's task and attempt budgets across its member
// programs. The split is exact and deterministic: by the member's position in
// the stable program order, the first `remainder` members take one extra unit,
// so the shares sum to the family quota and parallel passes cannot race for a
// shared counter.
func planShare(plan iocontracts.TaskQuotaPlan, family string, members, memberIndex int) familyShare {
	share := familyShare{quotaPerProgram: map[int]int{}, attemptsPerProgram: map[int]int{}}
	if members < 1 {
		members = 1
	}
	if memberIndex < 0 || memberIndex >= members {
		memberIndex = 0
	}
	assignment, ok := plan.FamilyAssignment[family]
	if ok {
		for step, quota := range assignment.TaskReasoningStepQuotas {
			share.quotaPerProgram[step] = shareOf(quota, members, memberIndex)
		}
	}
	for _, budget := range plan.ConstructionAttemptBudgets {
		if budget.CadevolveProgramFamilyID != family {
			continue
		}
		share.attemptsPerProgram[budget.TaskReasoningStepCount] = shareOf(budget.AttemptBudget, members, memberIndex)
	}
	return share
}

// probeDeficitFor records an un-attempted membership request: the bound state
// has no surviving point probe, so no definition was attempted and no failure
// row exists (a-construction.md#deficits, 03c resolve deficits).
func probeDeficitFor(request constructionRequest) iocontracts.DeficitEntry {
	class := iocontracts.DeficitProbe
	family := request.family
	return iocontracts.DeficitEntry{
		QuotaTarget:              quotaTargetRef(request),
		CadevolveProgramFamilyID: &family,
		RemainingCount:           request.quota,
		DeficitClass:             &class,
	}
}

// quotaTargetRef names the plan cell a request fills.
func quotaTargetRef(request constructionRequest) iocontracts.QuotaTargetRef {
	return iocontracts.QuotaTargetRef{
		TaskReasoningStepCount: request.steps,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(request.category),
	}
}

// shareOf returns one member's exact share of a family budget.
func shareOf(total, members, memberIndex int) int {
	if members < 1 {
		members = 1
	}
	base := total / members
	if memberIndex < total%members {
		base++
	}
	return base
}

// requestsFor derives the construction requests of one program from the plan's
// quota targets. The plan names the dimensions independently (c-quota-allocation),
// so the request set is the supported (target category, answer meaning) pairs it
// names, at a format the meaning actually uses. A step count the program's census
// does not support is skipped before any construction attempt.
func requestsFor(plan iocontracts.TaskQuotaPlan, family string, familyShare familyShare, census iocontracts.ProgramCapabilityCensus) []constructionRequest {
	assignment, ok := plan.FamilyAssignment[family]
	targets := plan.QuotaTargets
	if ok && len(assignment.QuotaTargets) > 0 {
		targets = assignment.QuotaTargets
	}
	steps := make([]int, 0, len(familyShare.quotaPerProgram))
	for step, quota := range familyShare.quotaPerProgram {
		if quota > 0 && familyShare.attemptsPerProgram[step] > 0 {
			steps = append(steps, step)
		}
	}
	sort.Ints(steps)
	requests := make([]constructionRequest, 0, len(steps)*2)
	for _, step := range steps {
		shapes := shapesAt(targets, census, step)
		quota := familyShare.quotaPerProgram[step]
		counts := distributeQuota(quota, len(shapes))
		for index, shape := range shapes {
			if counts[index] == 0 {
				continue
			}
			requests = append(requests, constructionRequest{
				family:   family,
				category: shape.category,
				meaning:  shape.meaning,
				format:   shape.format,
				steps:    step,
				quota:    counts[index],
			})
		}
	}
	return requests
}

type shape struct {
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
	format   iocontracts.AnswerFormat
}

// shapesAt projects the plan's independent quota targets into the cells the
// constructor can attempt at one step count.
func shapesAt(targets []iocontracts.QuotaTarget, census iocontracts.ProgramCapabilityCensus, step int) []shape {
	categories := make([]iocontracts.TargetCategory, 0, 4)
	meanings := make([]iocontracts.AnswerMeaning, 0, 4)
	formats := map[iocontracts.AnswerFormat]struct{}{}
	for _, target := range targets {
		if target.TaskReasoningStepCount != step {
			continue
		}
		switch target.QuotaDimension {
		case iocontracts.DimensionTargetCategory:
			categories = appendUnique(categories, iocontracts.TargetCategory(target.DimensionValue))
		case iocontracts.DimensionAnswerMeaning:
			meanings = appendUnique(meanings, iocontracts.AnswerMeaning(target.DimensionValue))
		case iocontracts.DimensionAnswerFormat:
			formats[iocontracts.AnswerFormat(target.DimensionValue)] = struct{}{}
		}
	}
	if len(categories) == 0 {
		categories = census.TargetCategories
	}
	shapes := make([]shape, 0, len(categories)*len(meanings))
	for _, category := range categories {
		candidates := meanings
		if len(candidates) == 0 {
			candidates = searchableAnswerMeaningsFor(category, census.EntityCounts[category])
		}
		for _, meaning := range candidates {
			native, err := nativeAnswerFormat(meaning)
			if err != nil {
				continue
			}
			if !censusSupports(census, category, meaning, step) {
				continue
			}
			if len(formats) > 0 {
				if _, ok := formats[native]; !ok {
					continue
				}
			}
			shapes = append(shapes, shape{category: category, meaning: meaning, format: native})
		}
	}
	return shapes
}

func appendUnique[T comparable](values []T, value T) []T {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// distributeQuota gives one unit to every shape before it gives a second unit to
// any, so a coverage floor is never starved by a later shape (TG-2's
// scarcity-first intent at the single-program scale).
func distributeQuota(quota, shapes int) []int {
	counts := make([]int, shapes)
	for index := 0; index < quota && shapes > 0; index++ {
		counts[index%shapes]++
	}
	return counts
}
