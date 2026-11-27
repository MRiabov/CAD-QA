// Package allocate_task_quotas implements 03a allocate task quotas.
//
// The walking skeleton emits a one-cell plan: one task per fixture program at
// task reasoning step count 1, target category solid_state, answer meaning
// volume, answer format number. The plan is typed from the 03a contract; quota
// competition and the support table are P0-W5 work.
package allocate_task_quotas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// PlanVersion is the version of the one-cell W2 plan.
const PlanVersion = 1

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

// Run writes the one-cell task quota plan.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if len(input.Programs) == 0 {
		return Output{}, fmt.Errorf("03a needs at least one program graph")
	}
	programs := slices.Clone(input.Programs)
	slices.SortFunc(programs, func(left, right ProgramGraph) int {
		return compare(proposed(left), proposed(right))
	})
	census := make([]iocontracts.ProgramCensusEntry, 0, len(programs))
	for _, program := range programs {
		entry, err := censusFor(program)
		if err != nil {
			return Output{}, err
		}
		census = append(census, entry)
	}
	families := familiesOf(programs)
	splitCounts := largestRemainder(len(families), input.Balance.Release.Splits, input.PlanSeed, "split")
	splitByFamily := assignSplits(families, input.Balance.Release.Splits, input.PlanSeed)
	profiles := map[string]iocontracts.FamilyProfile{}
	assignments := map[string]iocontracts.FamilyAssignment{}
	quotaTargets := oneCellTargets()
	budgets := make([]iocontracts.ConstructionAttemptBudget, 0, len(families))
	entityCounts := map[iocontracts.TargetCategory]int{}
	for _, family := range families {
		members := programsOf(programs, family)
		cadQueryProfile := mergeProfiles(family, members, census)
		split := splitByFamily[family]
		cadQueryProfile.Split = &split
		profiles[family] = cadQueryProfile
		stepQuotas := map[int]int{1: len(members)}
		assignments[family] = iocontracts.FamilyAssignment{
			CadevolveProgramFamilyID: family,
			Split:                    split,
			TaskQuota:                len(members),
			TaskReasoningStepQuotas:  stepQuotas,
			QuotaTargets:             quotaTargets,
		}
		budget := int(math.Ceil(float64(len(members)) * input.Balance.Construction.AttemptMultiplier))
		if budget < 1 {
			budget = 1
		}
		budgets = append(budgets, iocontracts.ConstructionAttemptBudget{
			CadevolveProgramFamilyID: family,
			TaskReasoningStepCount:   1,
			AttemptBudget:            budget,
		})
		for category, count := range cadQueryProfile.EntityCounts {
			entityCounts[category] += count
		}
	}
	_ = splitCounts
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:                   PlanVersion,
		Seed:                          input.PlanSeed,
		BalancePolicyVersion:          input.Balance.Version,
		BalancePolicySHA256:           string(input.BalancePolicySHA256),
		TaskReasoningStepQuotas:       map[int]int{1: len(programs)},
		QuotaTargets:                  quotaTargets,
		ClueQuotas:                    nil,
		ClueOccurrences:               map[int]int{1: 0},
		ProgramCensus:                 census,
		FamilyProfiles:                profiles,
		FamilyAssignment:              assignments,
		ConstructionAttemptBudgets:    budgets,
		ConstructionAttemptMultiplier: input.Balance.Construction.AttemptMultiplier,
		ExpansionTier:                 iocontracts.ExpansionTierC,
		ExpansionRounds:               input.Balance.Expansion.Rounds,
		ExpansionGrowthSharePerRound:  input.Balance.Expansion.GrowthSharePerRound,
		Subset:                        map[int]iocontracts.Subset{1: iocontracts.SubsetWarmup},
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
		TaskCount:    len(programs),
		FamilyCount:  len(families),
		EntityCounts: entityCounts,
	}, nil
}

func oneCellTargets() []iocontracts.QuotaTarget {
	count := 1
	return []iocontracts.QuotaTarget{
		{
			TaskReasoningStepCount: 1,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         string(iocontracts.TargetSolidState),
			Minimum:                count,
			QuotaTargetCount:       count,
			Maximum:                count,
			Priority:               iocontracts.PriorityCoverage,
		},
		{
			TaskReasoningStepCount: 1,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         string(iocontracts.AnswerVolume),
			Minimum:                count,
			QuotaTargetCount:       count,
			Maximum:                count,
			Priority:               iocontracts.PriorityCoverage,
		},
		{
			TaskReasoningStepCount: 1,
			QuotaDimension:         iocontracts.DimensionAnswerFormat,
			DimensionValue:         string(iocontracts.FormatNumber),
			Minimum:                count,
			QuotaTargetCount:       count,
			Maximum:                count,
			Priority:               iocontracts.PriorityCoverage,
		},
	}
}

func censusFor(program ProgramGraph) (iocontracts.ProgramCensusEntry, error) {
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(program.GraphDirectory, "nodes.parquet"))
	if err != nil {
		return iocontracts.ProgramCensusEntry{}, err
	}
	measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(program.GraphDirectory, "measurements.parquet"))
	if err != nil {
		return iocontracts.ProgramCensusEntry{}, err
	}
	nodes = slices.DeleteFunc(nodes, func(row iocontracts.CADGraphEntity) bool {
		return row.ProgramID != program.ProgramID
	})
	measurements = slices.DeleteFunc(measurements, func(row iocontracts.GraphMeasurement) bool {
		return row.ProgramID != program.ProgramID
	})
	graphIdentity := ""
	counts := map[iocontracts.TargetCategory]int{}
	for _, graphEntity := range nodes {
		counts[iocontracts.TargetCategory(graphEntity.EntityType)]++
		if graphEntity.EntityType == iocontracts.CADGraphEntityCadQueryScript && graphEntity.Attributes.CadQueryScript != nil {
			graphIdentity = graphEntity.Attributes.CadQueryScript.GraphIdentitySHA256
		}
	}
	if graphIdentity == "" {
		return iocontracts.ProgramCensusEntry{}, fmt.Errorf("program %s graph has no identity", program.ProgramSHA256)
	}
	stateNodes := map[uuid.UUID]struct{}{}
	for _, graphEntity := range nodes {
		if graphEntity.EntityType == iocontracts.CADGraphEntitySolidState {
			stateNodes[graphEntity.EntityKey] = struct{}{}
		}
	}
	stateMeasurements := map[string]struct{}{}
	for _, measurement := range measurements {
		if _, ok := stateNodes[measurement.SubjectEntityKey]; ok {
			stateMeasurements[string(measurement.MeasurementType)] = struct{}{}
		}
	}
	values := make([]string, 0, len(stateMeasurements))
	for value := range stateMeasurements {
		values = append(values, value)
	}
	sort.Strings(values)
	return iocontracts.ProgramCensusEntry{
		ProgramSHA256:       program.ProgramSHA256,
		GraphIdentitySHA256: graphIdentity,
		Census: iocontracts.ProgramCapabilityCensus{
			TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetSolidState},
			AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerVolume},
			MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
				TargetCategory: iocontracts.TargetSolidState,
				AnswerMeaning:  iocontracts.AnswerVolume,
				MaxSteps:       1,
			}},
			Measurements: map[string][]string{
				string(iocontracts.TargetSolidState): values,
			},
			EntityCounts: map[iocontracts.TargetCategory]int{
				iocontracts.TargetSolidState: counts[iocontracts.TargetSolidState],
			},
		},
	}, nil
}

func familiesOf(programs []ProgramGraph) []string {
	seen := map[string]struct{}{}
	families := make([]string, 0)
	for _, program := range programs {
		if _, ok := seen[program.CadevolveProgramFamilyID]; ok {
			continue
		}
		seen[program.CadevolveProgramFamilyID] = struct{}{}
		families = append(families, program.CadevolveProgramFamilyID)
	}
	sort.Strings(families)
	return families
}

func programsOf(programs []ProgramGraph, family string) []ProgramGraph {
	var members []ProgramGraph
	for _, program := range programs {
		if program.CadevolveProgramFamilyID == family {
			members = append(members, program)
		}
	}
	return members
}

func mergeProfiles(family string, members []ProgramGraph, census []iocontracts.ProgramCensusEntry) iocontracts.FamilyProfile {
	byProgram := map[string]iocontracts.ProgramCapabilityCensus{}
	for _, entry := range census {
		byProgram[entry.ProgramSHA256] = entry.Census
	}
	cadQueryProfile := iocontracts.FamilyProfile{
		CadevolveProgramFamilyID: family,
		ProgramCount:             len(members),
		TargetCategories:         []iocontracts.TargetCategory{iocontracts.TargetSolidState},
		AnswerMeanings:           []iocontracts.AnswerMeaning{iocontracts.AnswerVolume},
		AnswerFormats:            []iocontracts.AnswerFormat{iocontracts.FormatNumber},
		MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
			TargetCategory: iocontracts.TargetSolidState,
			AnswerMeaning:  iocontracts.AnswerVolume,
			MaxSteps:       1,
		}},
		EntityCounts:                 map[iocontracts.TargetCategory]int{},
		Measurements:                 map[string][]string{},
		QuotaTargetProbeSuccessRates: map[string]float64{},
		TaskQuotaPerProgram:          1,
		FamilyTaskCapacity:           len(members),
	}
	for _, member := range members {
		cadQueryProfile.EntityCounts[iocontracts.TargetSolidState] += byProgram[member.ProgramSHA256].EntityCounts[iocontracts.TargetSolidState]
	}
	cadQueryProfile.Measurements[string(iocontracts.TargetSolidState)] = []string{
		string(iocontracts.MeasureVolume),
		string(iocontracts.MeasureBoundingBox),
		string(iocontracts.MeasureCentroid),
	}
	return cadQueryProfile
}

func assignSplits(families []string, shares map[shared.Split]float64, seed int64) map[string]iocontracts.Split {
	order := []shared.Split{shared.SplitTrain, shared.SplitValidation, shared.SplitTest}
	counts := largestRemainder(len(families), shares, seed, "split")
	assignment := map[string]iocontracts.Split{}
	index := 0
	for _, split := range order {
		for range counts[split] {
			if index >= len(families) {
				break
			}
			assignment[families[index]] = iocontracts.Split(split)
			index++
		}
	}
	for ; index < len(families); index++ {
		assignment[families[index]] = iocontracts.SplitTrain
	}
	return assignment
}

func largestRemainder(total int, weights map[shared.Split]float64, seed int64, key string) map[shared.Split]int {
	order := []shared.Split{shared.SplitTrain, shared.SplitValidation, shared.SplitTest}
	counts := map[shared.Split]int{}
	if total == 0 {
		return counts
	}
	sum := 0.0
	for _, split := range order {
		sum += weights[split]
	}
	if sum == 0 {
		counts[order[0]] = total
		return counts
	}
	type remainder struct {
		split    shared.Split
		fraction float64
		tieBreak string
	}
	remainders := make([]remainder, 0, len(order))
	assigned := 0
	for _, split := range order {
		exact := float64(total) * weights[split] / sum
		floor := int(math.Floor(exact))
		counts[split] = floor
		assigned += floor
		remainders = append(remainders, remainder{
			split:    split,
			fraction: exact - float64(floor),
			tieBreak: tieBreak(seed, key+"|"+string(split)),
		})
	}
	slices.SortFunc(remainders, func(left, right remainder) int {
		if left.fraction != right.fraction {
			if left.fraction > right.fraction {
				return -1
			}
			return 1
		}
		return compare(left.tieBreak, right.tieBreak)
	})
	for index := 0; assigned < total; index++ {
		counts[remainders[index%len(remainders)].split]++
		assigned++
	}
	return counts
}

func tieBreak(seed int64, key string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", seed, key)))
	return hex.EncodeToString(digest[:])
}

func proposed(program ProgramGraph) string { return program.ProgramSHA256 }

func compare(left, right string) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}
