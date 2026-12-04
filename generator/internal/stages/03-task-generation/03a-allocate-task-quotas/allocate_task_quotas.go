// Package allocate_task_quotas implements 03a allocate task quotas.
//
// The package derives the program capability census and the task reasoning step
// support table, allocates the release and candidate targets of
// c-quota-allocation.md, assigns each program family to one split with a
// capacity, and initializes the live target ledger. The plan stores immutable
// targets; the ledger carries the accepted and remaining counts.
package allocate_task_quotas

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Input is one 03a pass.
type Input struct {
	Programs            []ProgramGraph
	Balance             shared.BalancePolicy
	BalancePolicySHA256 iocontracts.Sha256
	PlanSeed            int64
	ImplementationScope iocontracts.ImplementationScope
	OutputPath          string
	// TargetLedgerPath is where the plan's live target ledger is initialized.
	// 03b updates it and 03c rewrites its decisions, so it is required.
	TargetLedgerPath string
	// PlanVersion is the revision this derive writes. Zero uses the initial
	// PlanVersion; a slow-loop replan or a top-up passes the prior revision plus
	// one.
	PlanVersion int
	// ParentPlanVersion names the plan this revision replaces. Nil uses the
	// initial parent.
	ParentPlanVersion *int
	// ReleaseTaskCount overrides the balance policy's release target. Zero uses
	// release.tasks_min; a top-up passes the previous plan's target plus N.
	ReleaseTaskCount int
	// MaxTaskReasoningStepCount is the manifest's configured step cap. Zero
	// takes the highest step the support table supports. The plan never exceeds
	// the support table's steps.
	MaxTaskReasoningStepCount int
	// ResetExpansionRound starts a top-up's expansion budget afresh. A slow-loop
	// replan keeps the round, because one plan's budget bounds that loop; a
	// top-up is new demand for the same graphs.
	ResetExpansionRound bool
	// SupportPath is where the derivation writes support/support.parquet. The
	// plan records its hash, so it is required.
	SupportPath string
	// SupportCache is the shared cache the support table is restored from and
	// stored in. Its zero value disables the cache.
	SupportCache shared.Cache
	// SupportFixtures is the committed coverage fixture set the support table is
	// an observation over. Every fixture must have an accepted graph in the pool.
	SupportFixtures []SupportFixtureRef
	// SupportFixtureSetSHA256 is the manifest's hash of the fixture program set.
	SupportFixtureSetSHA256 iocontracts.Sha256
	// AcceptedTasks is the committed 03b projection the supply check reads on a
	// plan revision. The initial plan passes none.
	AcceptedTasks []AcceptedTask
	// PreviousFamilyAssignment is the split every family had in the plan this
	// revision replaces. A family with accepted tasks keeps its split
	// (d-replan.md#replanning-after-a-deficit); when no plan names the family,
	// AcceptedTasks supplies the split, so a moved plan part cannot unpin it.
	PreviousFamilyAssignment map[string]iocontracts.Split
	// Limits are the constructor's four count bounds, read from the
	// scope-constants record. The support derivation runs the same constructor.
	Limits                 shared.ConstructionLimits
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
	// Jobs bounds how many 02c shard parts decode at once and how many support
	// fixtures derive at once. Zero or negative decodes one part at a time.
	Jobs int
	// Logger records shard progress. A nil logger discards.
	Logger *slog.Logger
}

// SupportFixtureRef names one coverage fixture by its stable ID and program
// hash. The graph is found in the run's 02c output by the hash.
type SupportFixtureRef struct {
	FixtureID     string
	ProgramSHA256 string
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
	PartPath         string
	TaskCount        int
	CandidateCount   int
	PlanVersion      int
	FamilyCount      int
	QuotaTargetCount int
	EntityCounts     map[iocontracts.TargetCategory]int
}

// Run derives the census and writes the target plan and the live target ledger.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if len(input.Programs) == 0 {
		return Output{}, fmt.Errorf("03a needs at least one program graph")
	}
	if input.TargetLedgerPath == "" {
		return Output{}, fmt.Errorf("03a needs a target ledger path")
	}
	programs, err := orderedPrograms(input.Programs)
	if err != nil {
		return Output{}, err
	}
	releaseTaskCount := input.Balance.Release.TasksMin
	if input.ReleaseTaskCount > 0 {
		releaseTaskCount = input.ReleaseTaskCount
	}
	planVersion := PlanVersion
	if input.PlanVersion > 0 && input.PlanVersion != PlanVersion {
		planVersion = input.PlanVersion
	}
	parentVersion := ParentPlanVersion
	if input.ParentPlanVersion != nil {
		parentVersion = *input.ParentPlanVersion
	} else if planVersion != PlanVersion {
		parentVersion = planVersion - 1
	}
	oversampling := input.Balance.Release.CandidateOversampling
	censusStart := time.Now()
	entriesByProgram, err := censusPrograms(ctx, input, programs)
	if err != nil {
		return Output{}, err
	}
	logPhase(input, "03a census", censusStart, "programs", len(programs))
	entries := make([]iocontracts.ProgramCensusEntry, 0, len(programs))
	families := map[string][]ProgramGraph{}
	for _, program := range programs {
		entries = append(entries, entriesByProgram[program.ProgramSHA256])
		families[program.CadevolveProgramFamilyID] = append(families[program.CadevolveProgramFamilyID], program)
	}
	familyIDs := make([]string, 0, len(families))
	for family := range families {
		familyIDs = append(familyIDs, family)
	}
	sort.Strings(familyIDs)

	perProgramCap := programTaskCapForRelease(input.Balance, releaseTaskCount)
	profiles := map[string]iocontracts.FamilyProfile{}
	capacities := map[string]int{}
	for _, family := range familyIDs {
		members := families[family]
		capacity := familyTaskCapacity(len(members), perProgramCap)
		capacities[family] = capacity
		profiles[family] = mergeFamilyProfile(family, members, entriesByProgram, capacity)
	}
	supportStart := time.Now()
	support, supportSchemaVersion, supportTableSHA256, err := deriveRunSupport(ctx, input, programs)
	if err != nil {
		return Output{}, err
	}
	logPhase(input, "03a support table", supportStart, "steps", len(support.steps), "fixtures", len(input.SupportFixtures))
	writeStart := time.Now()
	if len(support.steps) == 0 {
		return Output{}, fmt.Errorf("03a found no supported cell the coverage fixture set can construct")
	}
	shares, err := stepShares(input.Balance, support.steps)
	if err != nil {
		return Output{}, err
	}
	candidateCount := candidateTaskTarget(releaseTaskCount, oversampling)
	releaseSplits := splitTargets(input.Balance, releaseTaskCount, input.PlanSeed)
	candidateSplits := splitTargets(input.Balance, candidateCount, input.PlanSeed)
	releaseStepQuotas := map[iocontracts.Split]map[int]int{}
	candidateStepQuotas := map[iocontracts.Split]map[int]int{}
	for _, split := range splitOrder() {
		releaseStepQuotas[split] = stepQuotas(releaseSplits[split], shares, input.PlanSeed)
		candidateStepQuotas[split] = stepQuotas(candidateSplits[split], shares, input.PlanSeed)
	}
	acceptedByProgram := map[string]int{}
	acceptedSplitByProgram := map[string]iocontracts.Split{}
	for _, task := range input.AcceptedTasks {
		acceptedByProgram[task.ProgramSHA256]++
		acceptedSplitByProgram[task.ProgramSHA256] = task.Split
	}
	pinnedFamilies := map[string]iocontracts.Split{}
	for _, family := range familyIDs {
		for _, program := range families[family] {
			if acceptedByProgram[program.ProgramSHA256] == 0 {
				continue
			}
			// The plan names the split this revision replaces. When that plan
			// part is gone, the accepted definition is the durable record of the
			// split the family's tasks were stamped with, so the family cannot
			// move into a second split (d-replan.md#replanning-after-a-deficit).
			if split, ok := input.PreviousFamilyAssignment[family]; ok {
				pinnedFamilies[family] = split
			} else if split, ok := acceptedSplitByProgram[program.ProgramSHA256]; ok {
				pinnedFamilies[family] = split
			}
			break
		}
	}
	// The split must be known before allocation: a joint cell is planned only
	// when a program assigned to that split has a census bound for it (TG-32).
	assignment := assignFamilySplits(familyIDs, capacities, releaseSplits, input.PlanSeed, pinnedFamilies)
	support.censusBySplit = censusBySplit(entriesByProgram, programs, assignment)
	allocation := allocateQuotaTargets(
		input.Balance, support, releaseStepQuotas, candidateStepQuotas,
		releaseSplits, input.PlanSeed, oversampling,
	)

	entityCounts := map[iocontracts.TargetCategory]int{}
	familyAssignments := map[string]iocontracts.FamilyAssignment{}
	splitCapacity := map[iocontracts.Split]int{}
	for _, family := range familyIDs {
		familyProfile := profiles[family]
		split := assignment[family]
		familyProfile.Split = &split
		profiles[family] = familyProfile
		familyAssignments[family] = iocontracts.FamilyAssignment{
			CadevolveProgramFamilyID: family,
			Split:                    split,
			ProgramCount:             familyProfile.ProgramCount,
			FamilyTaskCapacity:       capacities[family],
		}
		splitCapacity[split] += capacities[family]
		for category, count := range familyProfile.EntityCounts {
			entityCounts[category] += count
		}
	}
	// A split whose capacity is below its task target is not repairable by
	// moving a family across splits; record the obstacle on each of its rows.
	for _, split := range splitOrder() {
		if splitCapacity[split] >= releaseSplits[split] {
			continue
		}
		for _, target := range allocation.targets {
			if target.Split != split || target.CandidateTargetCount <= 0 {
				continue
			}
			allocation.details = append(allocation.details, allocationDetail{
				quotaTarget: quotaRef(split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue),
				detail:      iocontracts.DetailSplitCapacityShort,
			})
		}
	}

	// A revision bounds only its new demand against the accepted work already
	// in the cell. The initial plan has no existing ledger.
	acceptedInCell := map[iocontracts.QuotaTargetRef]int{}
	var existingLedger iocontracts.TargetLedger
	hasExistingLedger := false
	if planVersion > PlanVersion {
		existingLedger, hasExistingLedger, err = readExistingTargetLedger(input.TargetLedgerPath)
		if err != nil {
			return Output{}, err
		}
		if hasExistingLedger {
			for _, row := range existingLedger.Rows {
				acceptedInCell[row.QuotaTarget] = row.AcceptedCount
			}
		}
	}
	supplyDetails, supplyRemaining := supplyCheck(
		planVersion, allocation.targets, programs, assignment, entriesByProgram,
		perProgramCap, acceptedByProgram, acceptedInCell,
	)
	allocation.details = append(allocation.details, supplyDetails...)

	maxStep := support.steps[len(support.steps)-1]
	if input.MaxTaskReasoningStepCount > 0 && input.MaxTaskReasoningStepCount < maxStep {
		maxStep = input.MaxTaskReasoningStepCount
	}
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:                  planVersion,
		ParentPlanVersion:            &parentVersion,
		Seed:                         input.PlanSeed,
		BalancePolicyVersion:         input.Balance.Version,
		BalancePolicySHA256:          string(input.BalancePolicySHA256),
		ScopeConstantsSHA256:         "",
		SupportSchemaVersion:         supportSchemaVersion,
		SupportTableSHA256:           supportTableSHA256,
		ReleaseTaskCount:             releaseTaskCount,
		CandidateTaskTarget:          candidateCount,
		CandidateOversampling:        oversampling,
		ReleaseStepQuotas:            releaseStepQuotas,
		CandidateStepQuotas:          candidateStepQuotas,
		QuotaTargets:                 allocation.targets,
		ClueQuotas:                   allocation.clueQuotas,
		ReleaseClueOccurrences:       allocation.releaseOccurrences,
		CandidateClueOccurrences:     allocation.candidateOccurrences,
		ProgramCensus:                entries,
		FamilyProfiles:               profiles,
		FamilyAssignment:             familyAssignments,
		ExpansionTier:                iocontracts.ExpansionTierC,
		ExpansionRounds:              input.Balance.Expansion.Rounds,
		ExpansionGrowthSharePerRound: input.Balance.Expansion.GrowthSharePerRound,
		MaxTaskReasoningStepCount:    maxStep,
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
	ledger := initializeTargetLedger(plan, allocation.details, supplyRemaining)
	if hasExistingLedger {
		ledger = revisionTargetLedger(existingLedger, plan, allocation.details, supplyRemaining, input.ResetExpansionRound)
	}
	if err := writeTargetLedger(input.TargetLedgerPath, ledger); err != nil {
		return Output{}, err
	}
	logPhase(input, "03a plan written", writeStart, "quota_targets", len(plan.QuotaTargets), "ledger_rows", len(ledger.Rows))
	return Output{
		PartPath:         input.OutputPath,
		TaskCount:        releaseTaskCount,
		CandidateCount:   candidateCount,
		PlanVersion:      plan.PlanVersion,
		FamilyCount:      len(familyIDs),
		QuotaTargetCount: len(plan.QuotaTargets),
		EntityCounts:     entityCounts,
	}, nil
}

// logPhase records one timed phase of a 03a pass. A nil logger discards.
func logPhase(input Input, message string, started time.Time, args ...any) {
	logger := input.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	logger.Info(message, append([]any{"duration", time.Since(started)}, args...)...)
}

// censusPrograms groups programs by their 02c part and derives every census
// from one decode per part. A part holds many programs, so grouping is what
// turns per-program reads into a per-part read (TG-15). Parts decode
// concurrently up to Jobs and the resulting entries merge in program order, so
// the plan does not depend on the schedule.
func censusPrograms(ctx context.Context, input Input, programs []ProgramGraph) (map[string]iocontracts.ProgramCensusEntry, error) {
	byShard := map[string][]ProgramGraph{}
	shardOrder := make([]string, 0, len(programs))
	for _, program := range programs {
		if _, ok := byShard[program.GraphDirectory]; !ok {
			shardOrder = append(shardOrder, program.GraphDirectory)
		}
		byShard[program.GraphDirectory] = append(byShard[program.GraphDirectory], program)
	}
	sort.Strings(shardOrder)
	jobs := input.Jobs
	if jobs < 1 {
		jobs = 1
	}
	if jobs > len(shardOrder) {
		jobs = len(shardOrder)
	}
	logger := input.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	type shardOutcome struct {
		entries map[string]iocontracts.ProgramCensusEntry
		err     error
	}
	outcomes := make([]shardOutcome, len(shardOrder))
	semaphore := make(chan struct{}, jobs)
	var wait sync.WaitGroup
	for index, shard := range shardOrder {
		wait.Add(1)
		go func(index int, shard string) {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			if err := ctx.Err(); err != nil {
				outcomes[index].err = err
				return
			}
			started := time.Now()
			members := byShard[shard]
			graphs, err := loadShardCensusGraphs(ctx, shard, members)
			if err != nil {
				outcomes[index].err = fmt.Errorf("03a shard %s: %w", filepath.Base(shard), err)
				return
			}
			entries := make(map[string]iocontracts.ProgramCensusEntry, len(members))
			for _, program := range members {
				if err := ctx.Err(); err != nil {
					outcomes[index].err = err
					return
				}
				census, err := deriveCensus(graphs[program.ProgramSHA256])
				if err != nil {
					outcomes[index].err = err
					return
				}
				entries[program.ProgramSHA256] = iocontracts.ProgramCensusEntry{
					ProgramSHA256:       program.ProgramSHA256,
					GraphIdentitySHA256: graphs[program.ProgramSHA256].identity,
					Census:              census,
				}
			}
			logger.Info("03a census shard decoded",
				"shard", filepath.Base(shard),
				"programs", len(members),
				"duration", time.Since(started))
			outcomes[index].entries = entries
		}(index, shard)
	}
	wait.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	merged := make(map[string]iocontracts.ProgramCensusEntry, len(programs))
	for index := range shardOrder {
		if outcomes[index].err != nil {
			return nil, outcomes[index].err
		}
		for programSHA256, entry := range outcomes[index].entries {
			merged[programSHA256] = entry
		}
	}
	return merged, nil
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

// mergeFamilyProfile unions the member programs' capabilities and sums their
// entity counts. It is a roll-up for 03c, not a quota.
func mergeFamilyProfile(family string, members []ProgramGraph, entries map[string]iocontracts.ProgramCensusEntry, capacity int) iocontracts.FamilyProfile {
	familyProfile := iocontracts.FamilyProfile{
		CadevolveProgramFamilyID: family,
		ProgramCount:             len(members),
		ClueReductionForms:       map[iocontracts.ClueType][]iocontracts.ClueReductionForm{},
		Measurements:             map[string][]string{},
		EntityCounts:             map[iocontracts.TargetCategory]int{},
		FamilyTaskCapacity:       capacity,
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
// answer projection and is total over the P0 meanings the census can carry.
func nativeAnswerFormat(meaning iocontracts.AnswerMeaning) (iocontracts.AnswerFormat, bool) {
	switch meaning {
	case iocontracts.AnswerVolume, iocontracts.AnswerArea, iocontracts.AnswerLength,
		iocontracts.AnswerDistance, iocontracts.AnswerAngle, iocontracts.AnswerMaterialChange:
		return iocontracts.FormatNumber, true
	case iocontracts.AnswerCount, iocontracts.AnswerRank, iocontracts.AnswerTopologyChange:
		return iocontracts.FormatInteger, true
	case iocontracts.AnswerMembership, iocontracts.AnswerValidity:
		return iocontracts.FormatBoolean, true
	case iocontracts.AnswerPosition:
		return iocontracts.FormatCoordinate, true
	case iocontracts.AnswerExtent:
		return iocontracts.FormatBoundingBox, true
	case iocontracts.AnswerWorkplaneState:
		return iocontracts.FormatStructured, true
	case iocontracts.AnswerIdentity:
		return iocontracts.FormatMultipleChoice, true
	default:
		return "", false
	}
}
