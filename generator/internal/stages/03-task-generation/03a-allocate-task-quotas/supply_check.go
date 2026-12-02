package allocate_task_quotas

import "github.com/MRiabov/CAD-QA/generator/internal/iocontracts"

// AcceptedTask is the projection of one committed 03b definition the supply
// check reads. The check needs the program, split, step, and the candidate each
// task contributes to a task-count dimension; it does not read the definition
// body.
type AcceptedTask struct {
	ProgramSHA256          string
	Split                  iocontracts.Split
	TaskReasoningStepCount int
	TargetCategory         iocontracts.TargetCategory
	AnswerMeaning          iocontracts.AnswerMeaning
	AnswerFormat           iocontracts.AnswerFormat
}

// programStepSupply is one program's candidate supply at one step count.
// Membership in a map means the program supports that candidate; the count is
// the number of entities the program can supply.
type programStepSupply struct {
	categories map[iocontracts.TargetCategory]int
	meanings   map[iocontracts.AnswerMeaning]int
	formats    map[iocontracts.AnswerFormat]int
}

func (supply programStepSupply) candidate(dimension iocontracts.QuotaDimension, value string) (int, bool) {
	switch dimension {
	case iocontracts.DimensionTargetCategory:
		count, ok := supply.categories[iocontracts.TargetCategory(value)]
		return count, ok
	case iocontracts.DimensionAnswerMeaning:
		count, ok := supply.meanings[iocontracts.AnswerMeaning(value)]
		return count, ok
	case iocontracts.DimensionAnswerFormat:
		count, ok := supply.formats[iocontracts.AnswerFormat(value)]
		return count, ok
	default:
		return 0, false
	}
}

// supplyCheck applies the per-row task-count supply bound of
// c-quota-allocation.md#supply-check. It returns the details it records and the
// ledger remaining override for each row it changes. A row with no override
// keeps its normal candidate target (or its revision remainder). A row the
// check marks unassigned starts at 0; an infeasible row is capped at its
// constructible supply so the feasible part is still constructed.
func supplyCheck(
	planVersion int,
	targets []iocontracts.QuotaTarget,
	programs []ProgramGraph,
	assignment map[string]iocontracts.Split,
	entries map[string]iocontracts.ProgramCensusEntry,
	perProgramCap int,
	acceptedByProgram map[string]int,
	acceptedInCell map[iocontracts.QuotaTargetRef]int,
) ([]allocationDetail, map[iocontracts.QuotaTargetRef]int) {
	steps := map[int]struct{}{}
	for _, target := range targets {
		if isTaskCountDimension(target.QuotaDimension) {
			steps[target.TaskReasoningStepCount] = struct{}{}
		}
	}
	supplies := make(map[int]map[string]programStepSupply, len(steps))
	for step := range steps {
		supplies[step] = stepSupplies(step, programs, entries)
	}

	var details []allocationDetail
	remaining := map[iocontracts.QuotaTargetRef]int{}
	for _, target := range targets {
		if !isTaskCountDimension(target.QuotaDimension) {
			continue
		}
		ref := quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue)
		newDemand := target.CandidateTargetCount
		if planVersion > PlanVersion {
			newDemand = maxInt(0, target.CandidateTargetCount-acceptedInCell[ref])
		}
		if newDemand <= 0 {
			continue
		}
		supply := 0
		eligible := false
		for _, program := range programs {
			if assignment[program.CadevolveProgramFamilyID] != target.Split {
				continue
			}
			stepSupply, ok := supplies[target.TaskReasoningStepCount][program.ProgramSHA256]
			if !ok {
				continue
			}
			candidate, ok := stepSupply.candidate(target.QuotaDimension, target.DimensionValue)
			if !ok {
				continue
			}
			eligible = true
			supply += minInt(candidate, maxInt(0, perProgramCap-acceptedByProgram[program.ProgramSHA256]))
		}
		if !eligible {
			details = append(details, allocationDetail{
				quotaTarget: ref,
				detail:      iocontracts.DetailQuotaTargetUnassigned,
			})
			remaining[ref] = 0
			continue
		}
		if newDemand > supply {
			details = append(details, allocationDetail{
				quotaTarget: ref,
				detail:      iocontracts.DetailQuotaTargetInfeasible,
			})
			remaining[ref] = supply
			continue
		}
		remaining[ref] = newDemand
	}
	return details, remaining
}

// stepSupplies builds every program's candidate supply at one step count. A
// value is present only when a max_task_reasoning_step_count bound reaches the
// step, so an absent value is a capability miss rather than a zero count.
func stepSupplies(step int, programs []ProgramGraph, entries map[string]iocontracts.ProgramCensusEntry) map[string]programStepSupply {
	supplies := make(map[string]programStepSupply, len(programs))
	for _, program := range programs {
		census := entries[program.ProgramSHA256].Census
		supplies[program.ProgramSHA256] = buildProgramStepSupply(census, step)
	}
	return supplies
}

func buildProgramStepSupply(census iocontracts.ProgramCapabilityCensus, step int) programStepSupply {
	supply := programStepSupply{
		categories: map[iocontracts.TargetCategory]int{},
		meanings:   map[iocontracts.AnswerMeaning]int{},
		formats:    map[iocontracts.AnswerFormat]int{},
	}
	meaningCategories := map[iocontracts.AnswerMeaning]map[iocontracts.TargetCategory]struct{}{}
	formatCategories := map[iocontracts.AnswerFormat]map[iocontracts.TargetCategory]struct{}{}
	supportedCategories := map[iocontracts.TargetCategory]struct{}{}
	for _, bound := range census.MaxTaskReasoningStepCount {
		if bound.MaxSteps < step {
			continue
		}
		category := bound.TargetCategory
		supportedCategories[category] = struct{}{}
		if _, ok := supply.categories[category]; !ok {
			supply.categories[category] = census.EntityCounts[category]
		}
		if meaningCategories[bound.AnswerMeaning] == nil {
			meaningCategories[bound.AnswerMeaning] = map[iocontracts.TargetCategory]struct{}{}
		}
		meaningCategories[bound.AnswerMeaning][category] = struct{}{}
		if format, ok := nativeAnswerFormat(bound.AnswerMeaning); ok {
			if formatCategories[format] == nil {
				formatCategories[format] = map[iocontracts.TargetCategory]struct{}{}
			}
			formatCategories[format][category] = struct{}{}
		}
	}
	for category := range supportedCategories {
		if census.EntityCounts[category] < 5 {
			continue
		}
		if formatCategories[iocontracts.FormatMultipleChoice] == nil {
			formatCategories[iocontracts.FormatMultipleChoice] = map[iocontracts.TargetCategory]struct{}{}
		}
		formatCategories[iocontracts.FormatMultipleChoice][category] = struct{}{}
	}
	for meaning, categories := range meaningCategories {
		for category := range categories {
			supply.meanings[meaning] += census.EntityCounts[category]
		}
	}
	for format, categories := range formatCategories {
		for category := range categories {
			if format == iocontracts.FormatMultipleChoice && census.EntityCounts[category] < 5 {
				continue
			}
			supply.formats[format] += census.EntityCounts[category]
		}
	}
	return supply
}

func isTaskCountDimension(dimension iocontracts.QuotaDimension) bool {
	switch dimension {
	case iocontracts.DimensionTargetCategory,
		iocontracts.DimensionAnswerMeaning:
		return true
	default:
		// Answer format is the meaning's native format (TG-35), so its count is
		// already bounded by the meaning supply; it is not a second demand.
		return false
	}
}
