// Package allocate_task_quotas implements 03a allocate task quotas.
//
// This is the first M2-only P0-W5 plan revision. It replaces the W2 one-cell
// skeleton: it derives the program capability census from the graph tables,
// stores it in the plan for 03b, and names only the cells the P0-W4a
// constructor implements (solid_state/volume, face/area, edge/length). The full
// quota allocation over the W4b vocabulary, the support table, and the
// expansion/deficit loop remain P0-W5/P0-W4b work.
package allocate_task_quotas

import (
	"context"
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Input is one 03a pass.
type Input struct {
	Programs               []ProgramGraph
	Balance                shared.BalancePolicy
	BalancePolicySHA256    iocontracts.Sha256
	PlanSeed               int64
	ImplementationScope    iocontracts.ImplementationScope
	OutputPath             string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// ProgramGraph is one program's graph location and family.
type ProgramGraph struct {
	ProgramID                string
	ProgramSHA256            string
	CadevolveProgramFamilyID string
	GraphDirectory           string
}

// Output is the written plan.
type Output struct {
	PartPath     string
	TaskCount    int
	FamilyCount  int
	EntityCounts map[iocontracts.TargetCategory]int
}

// Run derives the census and writes the M2-only task quota plan.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if len(input.Programs) == 0 {
		return Output{}, fmt.Errorf("03a needs at least one program graph")
	}
	programs, err := orderedPrograms(input.Programs)
	if err != nil {
		return Output{}, err
	}
	entries := make([]iocontracts.ProgramCensusEntry, 0, len(programs))
	entriesByProgram := map[string]iocontracts.ProgramCensusEntry{}
	families := map[string][]ProgramGraph{}
	for _, program := range programs {
		graph, err := loadCensusGraph(program)
		if err != nil {
			return Output{}, err
		}
		census, err := deriveCensus(graph)
		if err != nil {
			return Output{}, err
		}
		entry := iocontracts.ProgramCensusEntry{
			ProgramSHA256:       graph.programSHA256,
			GraphIdentitySHA256: graph.identity,
			Census:              census,
		}
		entries = append(entries, entry)
		entriesByProgram[entry.ProgramSHA256] = entry
		families[program.CadevolveProgramFamilyID] = append(families[program.CadevolveProgramFamilyID], program)
	}
	familyIDs := make([]string, 0, len(families))
	for family := range families {
		familyIDs = append(familyIDs, family)
	}
	sort.Strings(familyIDs)

	perProgram := perProgramTaskQuota(input.Balance.Release.TasksMin, len(programs))
	profiles := map[string]iocontracts.FamilyProfile{}
	capacities := map[string]int{}
	for _, family := range familyIDs {
		members := families[family]
		capacity := familyTaskCapacity(len(members), perProgram, 1.0)
		capacities[family] = capacity
		profiles[family] = mergeFamilyProfile(family, members, entriesByProgram, perProgram, capacity)
	}
	support := buildSupport(entries, profiles)
	if len(support.steps) == 0 {
		return Output{}, fmt.Errorf("03a found no M2 cell the current graphs can construct")
	}
	shares, err := stepShares(input.Balance, input.ImplementationScope, support.steps)
	if err != nil {
		return Output{}, err
	}
	quotas := stepQuotas(input.Balance.Release.TasksMin, shares, input.PlanSeed)
	targets, clueQuotas, clueOccurrences := globalTargets(input.Balance, support, quotas, input.Balance.Release.TasksMin, input.PlanSeed)
	releaseSplits := splitTargets(input.Balance, input.Balance.Release.TasksMin, input.PlanSeed)
	assignment := assignFamilySplits(familyIDs, capacities, releaseSplits, input.PlanSeed)
	familyQuotas := allocateFamilyQuotas(familyIDs, capacities, assignment, releaseSplits, input.PlanSeed)

	assignments := map[string]iocontracts.FamilyAssignment{}
	budgets := []iocontracts.ConstructionAttemptBudget{}
	entityCounts := map[iocontracts.TargetCategory]int{}
	plannedTasks := 0
	for _, family := range familyIDs {
		familyProfile := profiles[family]
		split := assignment[family]
		familyProfile.Split = &split
		profiles[family] = familyProfile
		supportedSteps := supportedStepCounts(familyProfile)
		stepQuotas := familyStepQuotas(family, familyQuotas[family], shares, supportedSteps, input.PlanSeed)
		familyTaskQuota := 0
		for _, step := range supportedSteps {
			familyTaskQuota += stepQuotas[step]
		}
		assignments[family] = iocontracts.FamilyAssignment{
			CadevolveProgramFamilyID: family,
			Split:                    split,
			TaskQuota:                familyTaskQuota,
			TaskReasoningStepQuotas:  stepQuotas,
			QuotaTargets:             familyTargets(familyProfile, stepQuotas, input.Balance, input.PlanSeed),
		}
		plannedTasks += familyTaskQuota
		for _, step := range supportedSteps {
			budget := attemptBudget(stepQuotas[step], input.Balance.Construction.AttemptMultiplier)
			if budget <= 0 {
				continue
			}
			budgets = append(budgets, iocontracts.ConstructionAttemptBudget{
				CadevolveProgramFamilyID: family,
				TaskReasoningStepCount:   step,
				AttemptBudget:            budget,
			})
		}
		for category, count := range familyProfile.EntityCounts {
			entityCounts[category] += count
		}
	}
	subsets := map[int]iocontracts.Subset{}
	for _, step := range support.steps {
		subsets[step] = subsetForStep(step)
	}
	parent := ParentPlanVersion
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:                   PlanVersion,
		ParentPlanVersion:             &parent,
		Seed:                          input.PlanSeed,
		BalancePolicyVersion:          input.Balance.Version,
		BalancePolicySHA256:           string(input.BalancePolicySHA256),
		TaskReasoningStepQuotas:       quotas,
		QuotaTargets:                  targets,
		ClueQuotas:                    clueQuotas,
		ClueOccurrences:               clueOccurrences,
		ProgramCensus:                 entries,
		FamilyProfiles:                profiles,
		FamilyAssignment:              assignments,
		ConstructionAttemptBudgets:    budgets,
		ConstructionAttemptMultiplier: input.Balance.Construction.AttemptMultiplier,
		ExpansionTier:                 iocontracts.ExpansionTierC,
		ExpansionRounds:               input.Balance.Expansion.Rounds,
		ExpansionGrowthSharePerRound:  input.Balance.Expansion.GrowthSharePerRound,
		Subset:                        subsets,
	}
	if err := shared.WriteParquetPart(input.OutputPath, []iocontracts.TaskQuotaPlan{plan}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          "cadqa-task-plan-v1",
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return Output{}, err
	}
	return Output{
		PartPath:     input.OutputPath,
		TaskCount:    plannedTasks,
		FamilyCount:  len(familyIDs),
		EntityCounts: entityCounts,
	}, nil
}

// orderedPrograms sorts programs by program hash and rejects a program that
// appears under two families, because one task cannot sit in two splits.
func orderedPrograms(programs []ProgramGraph) ([]ProgramGraph, error) {
	ordered := append([]ProgramGraph(nil), programs...)
	sort.Slice(ordered, func(left, right int) bool {
		if ordered[left].ProgramSHA256 != ordered[right].ProgramSHA256 {
			return ordered[left].ProgramSHA256 < ordered[right].ProgramSHA256
		}
		return ordered[left].CadevolveProgramFamilyID < ordered[right].CadevolveProgramFamilyID
	})
	result := make([]ProgramGraph, 0, len(ordered))
	seen := map[string]ProgramGraph{}
	for _, program := range ordered {
		if previous, ok := seen[program.ProgramSHA256]; ok {
			if previous.CadevolveProgramFamilyID != program.CadevolveProgramFamilyID {
				return nil, fmt.Errorf(
					"program %s appears in families %s and %s",
					program.ProgramSHA256,
					previous.CadevolveProgramFamilyID,
					program.CadevolveProgramFamilyID,
				)
			}
			continue
		}
		seen[program.ProgramSHA256] = program
		result = append(result, program)
	}
	return result, nil
}

// supportedStepCounts is the step counts one family's census can construct.
func supportedStepCounts(familyProfile iocontracts.FamilyProfile) []int {
	byStep := cellsByStep(familyProfile.EntityCounts, familyProfile.MaxTaskReasoningStepCount)
	steps := make([]int, 0, len(byStep))
	for step := range byStep {
		steps = append(steps, step)
	}
	sort.Ints(steps)
	return steps
}

// mergeFamilyProfile unions the member programs' capabilities and sums their
// entity counts (03a c-quota-allocation.md#family-profiles).
func mergeFamilyProfile(family string, members []ProgramGraph, entries map[string]iocontracts.ProgramCensusEntry, perProgram, capacity int) iocontracts.FamilyProfile {
	familyProfile := iocontracts.FamilyProfile{
		CadevolveProgramFamilyID:     family,
		ProgramCount:                 len(members),
		ClueReductionForms:           map[iocontracts.ClueType][]iocontracts.ClueReductionForm{},
		Measurements:                 map[string][]string{},
		EntityCounts:                 map[iocontracts.TargetCategory]int{},
		TaskQuotaPerProgram:          perProgram,
		FamilyTaskCapacity:           capacity,
		ProbeSuccessRate:             1.0,
		QuotaTargetProbeSuccessRates: map[string]float64{},
	}
	stepBounds := map[string]iocontracts.TaskStepBound{}
	for _, member := range members {
		census := entries[member.ProgramSHA256].Census
		for _, category := range census.TargetCategories {
			familyProfile.TargetCategories = appendUniqueValue(familyProfile.TargetCategories, category)
		}
		for _, meaning := range census.AnswerMeanings {
			familyProfile.AnswerMeanings = appendUniqueValue(familyProfile.AnswerMeanings, meaning)
			format, ok := nativeAnswerFormat(meaning)
			if ok {
				familyProfile.AnswerFormats = appendUniqueValue(familyProfile.AnswerFormats, format)
			}
		}
		for _, constructor := range census.ClueConstructors {
			familyProfile.ClueConstructors = appendConstructor(familyProfile.ClueConstructors, constructor)
		}
		for clueType, forms := range census.ClueReductionForms {
			for _, form := range forms {
				familyProfile.ClueReductionForms[clueType] = appendUniqueValue(familyProfile.ClueReductionForms[clueType], form)
			}
		}
		for category, names := range census.Measurements {
			for _, name := range names {
				familyProfile.Measurements[category] = appendUniqueValue(familyProfile.Measurements[category], name)
			}
		}
		for _, bound := range census.MaxTaskReasoningStepCount {
			key := string(bound.TargetCategory) + "|" + string(bound.AnswerMeaning)
			if existing, ok := stepBounds[key]; !ok || bound.MaxSteps > existing.MaxSteps {
				stepBounds[key] = bound
			}
		}
		for category, count := range census.EntityCounts {
			familyProfile.EntityCounts[category] += count
		}
		familyProfile.StatesWithPointProbe += census.StatesWithPointProbe
	}
	for _, bound := range stepBounds {
		familyProfile.MaxTaskReasoningStepCount = append(familyProfile.MaxTaskReasoningStepCount, bound)
	}
	sort.Slice(familyProfile.MaxTaskReasoningStepCount, func(left, right int) bool {
		if familyProfile.MaxTaskReasoningStepCount[left].TargetCategory != familyProfile.MaxTaskReasoningStepCount[right].TargetCategory {
			return familyProfile.MaxTaskReasoningStepCount[left].TargetCategory < familyProfile.MaxTaskReasoningStepCount[right].TargetCategory
		}
		return familyProfile.MaxTaskReasoningStepCount[left].AnswerMeaning < familyProfile.MaxTaskReasoningStepCount[right].AnswerMeaning
	})
	sort.Slice(familyProfile.TargetCategories, func(left, right int) bool {
		return familyProfile.TargetCategories[left] < familyProfile.TargetCategories[right]
	})
	sort.Slice(familyProfile.AnswerMeanings, func(left, right int) bool {
		return familyProfile.AnswerMeanings[left] < familyProfile.AnswerMeanings[right]
	})
	sort.Slice(familyProfile.AnswerFormats, func(left, right int) bool {
		return familyProfile.AnswerFormats[left] < familyProfile.AnswerFormats[right]
	})
	sort.Slice(familyProfile.ClueConstructors, func(left, right int) bool {
		return constructorKey(familyProfile.ClueConstructors[left]) < constructorKey(familyProfile.ClueConstructors[right])
	})
	for clueType := range familyProfile.ClueReductionForms {
		sort.Slice(familyProfile.ClueReductionForms[clueType], func(left, right int) bool {
			return familyProfile.ClueReductionForms[clueType][left] < familyProfile.ClueReductionForms[clueType][right]
		})
	}
	for category := range familyProfile.Measurements {
		sort.Strings(familyProfile.Measurements[category])
	}
	return familyProfile
}

func appendConstructor(constructors []iocontracts.ClueConstructor, constructor iocontracts.ClueConstructor) []iocontracts.ClueConstructor {
	key := constructorKey(constructor)
	for _, existing := range constructors {
		if constructorKey(existing) == key {
			return constructors
		}
	}
	return append(constructors, constructor)
}

// nativeAnswerFormat is the answer meaning's native format. It mirrors the 03b
// answer projection for the M2 meanings and is total over the meanings the
// census can carry.
func nativeAnswerFormat(meaning iocontracts.AnswerMeaning) (iocontracts.AnswerFormat, bool) {
	switch meaning {
	case iocontracts.AnswerVolume, iocontracts.AnswerArea, iocontracts.AnswerLength:
		return iocontracts.FormatNumber, true
	default:
		return "", false
	}
}
