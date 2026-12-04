package run

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime/debug"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	allocate_task_quotas "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03a-allocate-task-quotas"
)

// censusShardResidentBytes is one decoded 02c part's measured peak footprint.
// A 94-program part measured 246 MiB peak RSS while its census was derived, since
// the scan reads bounded chunks instead of one slice per table; the decode bound
// uses 256 MiB per concurrent part so the census cannot outgrow the host's
// available memory
// (a-support-derivation.md#decode-cost).
const censusShardResidentBytes = 256 << 20

func (e *environment) pipelineStage03a(ctx context.Context) (pipelineStageResult, error) {
	programs, err := e.allocationPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	return e.runAllocation(ctx, programs, e.allocationVersion(), e.topUpOverride())
}

// allocationVersion is the plan revision the 03a pass writes: the initial plan
// or the top-up's next revision.
func (e *environment) allocationVersion() int {
	if e.topUp != nil && e.topUp.Needed {
		return e.topUp.Version
	}
	return allocate_task_quotas.PlanVersion
}

// allocationPrograms projects the accepted graphs and normalized programs into
// the 03a input.
func (e *environment) allocationPrograms() ([]allocate_task_quotas.ProgramGraph, error) {
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return nil, err
	}
	graphPrograms, err := e.graphPrograms()
	if err != nil {
		return nil, err
	}
	byHash := map[string]iocontracts.NormalizedProgram{}
	for _, program := range normalized {
		byHash[program.ProgramSHA256] = program
	}
	programs := make([]allocate_task_quotas.ProgramGraph, 0, len(graphPrograms))
	for _, graph := range graphPrograms {
		program, ok := byHash[graph.ProgramSHA256]
		if !ok {
			return nil, fmt.Errorf("02c part %s has no normalized program", graph.PartPath)
		}
		programs = append(programs, allocate_task_quotas.ProgramGraph{
			ProgramID:                program.ProgramID,
			ProgramSHA256:            graph.ProgramSHA256,
			CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
			GraphDirectory:           graph.PartPath,
		})
	}
	return programs, nil
}

// previousFamilyAssignment is the family-to-split assignment a 03a pass pins
// from the committed plan it replaces. When the plan is gone, the allocator's
// accepted definitions supply the split. A family with accepted tasks keeps its
// split, so a resumed re-derivation cannot move one family into a second split
// (d-replan.md#replanning-after-a-deficit).
func (e *environment) previousFamilyAssignment() (map[string]iocontracts.Split, error) {
	assignment := map[string]iocontracts.Split{}
	parts, err := e.planPartPaths()
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return assignment, nil
	}
	prior, _, err := e.latestPlan()
	if err != nil {
		if e.committedPlanPartsDirectory != "" {
			// A forced pass repairs an unreadable committed plan. It has no
			// assignment to reproduce, so the accepted definitions are the only
			// pin.
			return assignment, nil
		}
		return nil, err
	}
	for family, familyAssignment := range prior.FamilyAssignment {
		assignment[family] = familyAssignment.Split
	}
	return assignment, nil
}

// runAllocation derives one plan revision. The initial pass writes
// allocate_task_quotas.PlanVersion; a slow-loop replan or a top-up writes the
// next version with an explicit target and parent so the fresh derivation stays
// the current work list.
func (e *environment) runAllocation(
	ctx context.Context,
	programs []allocate_task_quotas.ProgramGraph,
	version int,
	override *planOverride,
) (pipelineStageResult, error) {
	balance, err := e.effectiveBalance()
	if err != nil {
		return pipelineStageResult{}, err
	}
	definitions, err := e.taskDefinitions()
	if err != nil {
		return pipelineStageResult{}, err
	}
	acceptedTasks := make([]allocate_task_quotas.AcceptedTask, 0, len(definitions))
	for _, definition := range definitions {
		acceptedTasks = append(acceptedTasks, allocate_task_quotas.AcceptedTask{
			ProgramSHA256:          definition.ProgramSHA256,
			Split:                  definition.Split,
			TaskReasoningStepCount: definition.TaskReasoningStepCount,
			TargetCategory:         definition.TargetCategory,
			AnswerMeaning:          definition.AnswerMeaning,
			AnswerFormat:           definition.AnswerFormat,
		})
	}
	limits, err := e.scopeConstants.ConstructionLimits()
	if err != nil {
		return pipelineStageResult{}, err
	}
	coverageFixtures := e.options.CoverageFixtures
	if coverageFixtures == "" {
		coverageFixtures = coverageFixturesPath
	}
	fixtureRefs, err := loadSupportFixtureRefsFrom(coverageFixtures)
	if err != nil {
		return pipelineStageResult{}, err
	}
	supportFixtures := make([]allocate_task_quotas.SupportFixtureRef, 0, len(fixtureRefs))
	for _, ref := range fixtureRefs {
		supportFixtures = append(supportFixtures, allocate_task_quotas.SupportFixtureRef{
			FixtureID:     ref.FixtureID,
			ProgramSHA256: ref.ProgramSHA256,
		})
	}
	previousFamilyAssignment, err := e.previousFamilyAssignment()
	if err != nil {
		return pipelineStageResult{}, err
	}
	output := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), fmt.Sprintf("task-quota-plan-%d.parquet", version))
	supportPath := filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), "support", "support.parquet")
	jobs := e.options.PipelineStageConcurrency(iocontracts.Stem03aAllocateTaskQuotas)
	// 02c can leave a large heap reserved; return it before reading the bound,
	// or the census sees the previous stage's footprint instead of the host's.
	debug.FreeOSMemory()
	if available := shared.AvailableMemoryBytes(); available > 0 {
		if bound := MemoryBoundJobs(available, censusShardResidentBytes, 0); bound < 1 {
			jobs = 1
		} else if bound < jobs {
			jobs = bound
		}
	}
	input := allocate_task_quotas.Input{
		Programs:                  programs,
		AcceptedTasks:             acceptedTasks,
		Balance:                   balance,
		BalancePolicySHA256:       e.manifest.PolicyFiles.Balance.SHA256,
		PlanSeed:                  e.manifest.PlanSeed,
		ImplementationScope:       e.manifest.ImplementationScope,
		OutputPath:                output,
		TargetLedgerPath:          filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), allocate_task_quotas.TargetLedgerFileName),
		PlanVersion:               version,
		SupportPath:               supportPath,
		SupportFixtures:           supportFixtures,
		SupportFixtureSetSHA256:   e.manifest.SupportFixtures.FixtureSetSHA256,
		PreviousFamilyAssignment:  previousFamilyAssignment,
		Limits:                    limits,
		MaxTaskReasoningStepCount: e.manifest.MaxTaskReasoningStepCount,
		ArtifactIdentitySHA256:    e.pipelineStageIdentityValue(iocontracts.Stem03aAllocateTaskQuotas),
		GeneratorVersion:          e.manifest.GeneratorVersion,
		Jobs:                      jobs,
		Logger:                    e.logger,
		SupportCache:              e.cache,
	}
	if override != nil {
		input.ReleaseTaskCount = override.ReleaseTaskCount
		input.ResetExpansionRound = override.TopUp
		if override.ParentPlanVersion > 0 {
			parent := override.ParentPlanVersion
			input.ParentPlanVersion = &parent
		}
	}
	result, err := allocate_task_quotas.Run(ctx, input)
	if err != nil {
		return pipelineStageResult{}, err
	}
	return pipelineStageResult{RowCount: int64(result.TaskCount), Outputs: map[string]string{"part": result.PartPath}}, nil
}
