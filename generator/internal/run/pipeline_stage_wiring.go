package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	read_cadevolve_metadata "github.com/MRiabov/CAD-QA/generator/internal/stages/01-external-dataset-etl/01a-read-cadevolve-metadata"
	select_program_pool "github.com/MRiabov/CAD-QA/generator/internal/stages/01-external-dataset-etl/01b-select-program-pool"
	fetch_program_pool "github.com/MRiabov/CAD-QA/generator/internal/stages/01-external-dataset-etl/01c-fetch-program-pool"
	write_external_dataset_manifest "github.com/MRiabov/CAD-QA/generator/internal/stages/01-external-dataset-etl/01e-write-external-dataset-manifest"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
	allocate_task_quotas "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03a-allocate-task-quotas"
	construct_task_definitions "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03b-construct-task-definitions"
	render_prompt_and_choices "github.com/MRiabov/CAD-QA/generator/internal/stages/04-render-prompt-and-choices"
	validate_and_export_release "github.com/MRiabov/CAD-QA/generator/internal/stages/05-validate-and-export-release"
)

func (e *environment) runPipelineStageImpl(ctx context.Context, pipelineStage iocontracts.PipelineStageStem) (pipelineStageResult, error) {
	switch pipelineStage {
	case iocontracts.Stem01aReadCADEvolveMetadata:
		return e.pipelineStage01a(ctx)
	case iocontracts.Stem01bSelectProgramPool:
		return e.pipelineStage01b(ctx)
	case iocontracts.Stem01cFetchProgramPool:
		return e.pipelineStage01c(ctx)
	case iocontracts.Stem01dNormalizePrograms:
		return e.pipelineStage01d(ctx)
	case iocontracts.Stem01eWriteExternalDatasetManifest:
		return e.pipelineStage01e(ctx)
	case iocontracts.Stem02aExtractCadQueryAST:
		return e.pipelineStage02a(ctx)
	case iocontracts.Stem02bExecuteCadQuery:
		return e.pipelineStage02b(ctx)
	case iocontracts.Stem02cBuildCADGraph:
		return e.pipelineStage02c(ctx)
	case iocontracts.Stem03aAllocateTaskQuotas:
		return e.pipelineStage03a(ctx)
	case iocontracts.Stem03bConstructTaskDefinitions:
		return e.pipelineStage03b(ctx)
	case iocontracts.Stem03dSelectReleaseTasks:
		return e.pipelineStage03d(ctx)
	case iocontracts.Stem04RenderPromptAndChoices:
		return e.pipelineStage04(ctx)
	case iocontracts.Stem05ValidateAndExportRelease:
		return e.pipelineStage05(ctx)
	default:
		return pipelineStageResult{}, fmt.Errorf("%w: %s", ErrNotImplemented, pipelineStage)
	}
}

func (e *environment) pipelineStage01a(ctx context.Context) (pipelineStageResult, error) {
	output := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem01aReadCADEvolveMetadata), "program-metadata.parquet")
	// The metadata part depends only on the external dataset revision, its cache
	// schema, and the metadata reader version, so it survives a run that changes
	// a balance, a seed, or a selection. Restore it before decoding a million
	// rows again.
	identity := e.pipelineStageIdentityValue(iocontracts.Stem01aReadCADEvolveMetadata)
	if identity != "" {
		if hit, cacheErr := e.cache.RestoreFile(iocontracts.Stem01aReadCADEvolveMetadata, identity, output); cacheErr != nil {
			e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem01aReadCADEvolveMetadata, "error", cacheErr)
		} else if hit {
			rowCount, err := shared.CountParquetRows(output)
			if err != nil {
				return pipelineStageResult{}, err
			}
			return pipelineStageResult{RowCount: rowCount, UnitsReused: 1, Outputs: map[string]string{"part": output}}, nil
		}
	}
	result, err := read_cadevolve_metadata.Run(ctx, read_cadevolve_metadata.Input{
		CachePath:              e.options.ExternalDataset,
		ExpectedRevision:       e.options.ExternalDatasetRevision,
		ExpectedSchemaVersion:  e.manifest.ExternalDataset.SchemaVersion,
		OutputPath:             output,
		ArtifactIdentitySHA256: identity,
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	if identity != "" {
		if err := e.cache.StoreFile(iocontracts.Stem01aReadCADEvolveMetadata, identity, result.PartPath); err != nil {
			e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem01aReadCADEvolveMetadata, "error", err)
		}
	}
	return pipelineStageResult{RowCount: result.RowCount, UnitsRecomputed: 1, Outputs: map[string]string{"part": result.PartPath}}, nil
}

func (e *environment) pipelineStage01b(ctx context.Context) (pipelineStageResult, error) {
	metadataParts, err := e.successParts(iocontracts.Stem01aReadCADEvolveMetadata)
	if err != nil {
		return pipelineStageResult{}, err
	}
	var metadata []iocontracts.ProgramMetadata
	for _, path := range metadataParts {
		rows, err := shared.ReadParquet[iocontracts.ProgramMetadata](path)
		if err != nil {
			return pipelineStageResult{}, err
		}
		metadata = append(metadata, rows...)
	}
	output := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem01bSelectProgramPool), "program-selection-initial.parquet")
	result, err := select_program_pool.Run(ctx, select_program_pool.Input{
		MetadataRows:           metadata,
		Policy:                 e.manifest.Selection.Policy,
		OutputPath:             output,
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem01bSelectProgramPool),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	if e.manifest.RunMode == iocontracts.RunModeDevSample && result.Active < DevSampleProgramFloor {
		return pipelineStageResult{}, &UsageError{Message: fmt.Sprintf(
			"--dev-sample needs at least %d programs; the selection policy supplied %d",
			DevSampleProgramFloor, result.Active,
		)}
	}
	return pipelineStageResult{RowCount: int64(result.Active), Outputs: map[string]string{"part": result.PartPath}}, nil
}

func (e *environment) pipelineStage01c(ctx context.Context) (pipelineStageResult, error) {
	selection, err := e.selection()
	if err != nil {
		return pipelineStageResult{}, err
	}
	output := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem01cFetchProgramPool), fmt.Sprintf("part-000-%s.parquet", e.pipelineStageIdentityValue(iocontracts.Stem01cFetchProgramPool)))
	result, err := fetch_program_pool.Run(ctx, fetch_program_pool.Input{
		Selection:              selection,
		CachePath:              e.options.ExternalDataset,
		CacheRevision:          e.options.ExternalDatasetRevision,
		OutputPath:             output,
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem01cFetchProgramPool),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	if result.Missing > 0 {
		return pipelineStageResult{}, fmt.Errorf("01c: %d selected programs are missing from the cache", result.Missing)
	}
	return pipelineStageResult{RowCount: int64(result.RowCount), Outputs: map[string]string{"part": result.PartPath}}, nil
}

func (e *environment) pipelineStage01d(ctx context.Context) (pipelineStageResult, error) {
	poolParts, err := e.successParts(iocontracts.Stem01cFetchProgramPool)
	if err != nil {
		return pipelineStageResult{}, err
	}
	identity := e.pipelineStageIdentityValue(iocontracts.Stem01dNormalizePrograms)
	shardCount := e.manifest.JournalShardCount
	if shardCount < 1 {
		shardCount = 1
	}
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem01dNormalizePrograms)
	pending := make([]int, 0, shardCount)
	for shard := 0; shard < shardCount; shard++ {
		if isInterrupted(e.options.Interrupt) {
			return pipelineStageResult{}, context.Canceled
		}
		part := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s.parquet", shard, identity))
		if metadata, err := shared.ReadPartMetadata(part); err == nil && metadata["cadqa.artifact_identity_sha256"] == string(identity) && metadata["cadqa.complete"] == "true" {
			continue
		}
		pending = append(pending, shard)
	}
	if err := e.runShardWorkers(ctx, "01d_normalize_programs", pending, e.options.PipelineStageConcurrency(iocontracts.Stem01dNormalizePrograms), func(ctx context.Context, worker *shared.PythonWorker, shard int) error {
		part := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s.parquet", shard, identity))
		cacheIdentity := shared.SHA256Bytes([]byte(fmt.Sprintf("%s\x00%d", identity, shard)))
		if hit, cacheErr := e.cache.RestoreFile(iocontracts.Stem01dNormalizePrograms, cacheIdentity, part); cacheErr != nil {
			e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem01dNormalizePrograms, "shard", shard, "error", cacheErr)
		} else if hit {
			return nil
		}
		var result shared.S01dNormalizeProgramsResult
		if err := worker.Run(ctx, shared.S01dNormalizeProgramsRequest{
			ProgramPoolPartPaths:   poolParts,
			OutputDirectory:        shared.PipelineStageDirectory(e.runDir, iocontracts.Stem01dNormalizePrograms),
			ShardIndex:             shard,
			ShardCount:             shardCount,
			FlushIntervalMs:        e.flushIntervalMilliseconds(),
			FlushRows:              e.flushRows(),
			ArtifactIdentitySha256: string(identity),
			GeneratorVersion:       e.manifest.GeneratorVersion,
		}, &result); err != nil {
			return err
		}
		if result.NormalizedPartPath != "" {
			if err := e.cache.StoreFile(iocontracts.Stem01dNormalizePrograms, cacheIdentity, result.NormalizedPartPath); err != nil {
				e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem01dNormalizePrograms, "shard", shard, "error", err)
			}
		}
		return nil
	}); err != nil {
		return pipelineStageResult{}, err
	}
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	failures, err := e.failureRecords(iocontracts.Stem01dNormalizePrograms)
	if err != nil {
		return pipelineStageResult{}, err
	}
	return pipelineStageResult{
		RowCount:     int64(len(normalized)),
		FailureCount: len(failures),
		Outputs:      map[string]string{"part_count": fmt.Sprintf("%d", len(normalized))},
	}, nil
}

func (e *environment) pipelineStage01e(ctx context.Context) (pipelineStageResult, error) {
	selection, err := e.selection()
	if err != nil {
		return pipelineStageResult{}, err
	}
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	failures, err := e.failureRecords(iocontracts.Stem01dNormalizePrograms)
	if err != nil {
		return pipelineStageResult{}, err
	}
	normalizationVersion := ""
	if len(normalized) > 0 {
		normalizationVersion = normalized[0].NormalizationVersion
	}
	path := filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem01eWriteExternalDatasetManifest), "external-dataset-manifest.json")
	result, err := write_external_dataset_manifest.Run(ctx, write_external_dataset_manifest.Input{
		Selection:              selection,
		Normalized:             normalized,
		Failures:               failures,
		CacheRevision:          e.options.ExternalDatasetRevision,
		CacheURI:               e.options.ExternalDataset,
		CacheSchema:            e.manifest.ExternalDataset.SchemaVersion,
		NormalizationVersion:   normalizationVersion,
		OutputPath:             path,
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem01eWriteExternalDatasetManifest),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	return pipelineStageResult{RowCount: int64(len(normalized)), Outputs: map[string]string{"manifest": result.Path}}, nil
}

func (e *environment) pipelineStage02a(ctx context.Context) (pipelineStageResult, error) {
	normalizedParts, err := e.successParts(iocontracts.Stem01dNormalizePrograms)
	if err != nil {
		return pipelineStageResult{}, err
	}
	identity := e.pipelineStageIdentityValue(iocontracts.Stem02aExtractCadQueryAST)
	shardCount := e.manifest.JournalShardCount
	if shardCount < 1 {
		shardCount = 1
	}
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02aExtractCadQueryAST)
	pending := make([]int, 0, shardCount)
	for shard := 0; shard < shardCount; shard++ {
		if isInterrupted(e.options.Interrupt) {
			return pipelineStageResult{}, context.Canceled
		}
		part := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s", shard, identity))
		if metadata, err := shared.ReadPartMetadata(part); err == nil && metadata["cadqa.artifact_identity_sha256"] == string(identity) && metadata["cadqa.complete"] == "true" && shared.PartHasFailureTable(part) {
			continue
		}
		pending = append(pending, shard)
	}
	if err := e.runShardWorkers(ctx, "02a_extract_cadquery_ast", pending, e.options.PipelineStageConcurrency(iocontracts.Stem02aExtractCadQueryAST), func(ctx context.Context, worker *shared.PythonWorker, shard int) error {
		part := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s", shard, identity))
		cacheIdentity := shared.SHA256Bytes([]byte(fmt.Sprintf("%s\x00%d", identity, shard)))
		if hit, cacheErr := e.cache.RestoreDirectory(iocontracts.Stem02aExtractCadQueryAST, cacheIdentity, part); cacheErr != nil {
			e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem02aExtractCadQueryAST, "shard", shard, "error", cacheErr)
		} else if hit {
			if shared.PartHasFailureTable(part) {
				return nil
			}
			// A pre-fix cache entry stored only the success rows. Remove it so
			// the rebuild replaces it instead of leaving the rejections behind.
			e.logger.Warn("cache entry has no in-part failure table", "pipeline_stage", iocontracts.Stem02aExtractCadQueryAST, "shard", shard)
			if err := e.cache.RemoveEntry(iocontracts.Stem02aExtractCadQueryAST, cacheIdentity); err != nil {
				return err
			}
		}
		var result shared.S02aExtractCadqueryAstResult
		if err := worker.Run(ctx, shared.S02aExtractCadqueryAstRequest{
			NormalizedPartPaths:    normalizedParts,
			OutputDirectory:        shared.PipelineStageDirectory(e.runDir, iocontracts.Stem02aExtractCadQueryAST),
			ShardIndex:             shard,
			ShardCount:             shardCount,
			FlushIntervalMs:        e.flushIntervalMilliseconds(),
			FlushRows:              e.flushRows(),
			ArtifactIdentitySHA256: string(identity),
			GeneratorVersion:       e.manifest.GeneratorVersion,
		}, &result); err != nil {
			return err
		}
		if result.ASTPartDirectory != "" {
			if err := e.cache.StoreDirectory(iocontracts.Stem02aExtractCadQueryAST, cacheIdentity, result.ASTPartDirectory); err != nil {
				e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02aExtractCadQueryAST, "shard", shard, "error", err)
			}
		}
		return nil
	}); err != nil {
		return pipelineStageResult{}, err
	}
	successes, err := e.astSuccessCount()
	if err != nil {
		return pipelineStageResult{}, err
	}
	failures, err := e.failureRecords(iocontracts.Stem02aExtractCadQueryAST)
	if err != nil {
		return pipelineStageResult{}, err
	}
	return pipelineStageResult{
		RowCount:     int64(successes),
		FailureCount: len(failures),
		Outputs:      map[string]string{"part_count": fmt.Sprintf("%d", successes)},
	}, nil
}

func (e *environment) pipelineStage03b(ctx context.Context) (pipelineStageResult, error) {
	plan, _, err := e.latestPlan()
	if err != nil {
		return pipelineStageResult{}, err
	}
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	graphPrograms, err := e.graphPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	byHash := map[string]iocontracts.NormalizedProgram{}
	for _, program := range normalized {
		byHash[program.ProgramSHA256] = program
	}
	programs := make([]construct_task_definitions.ProgramGraph, 0, len(graphPrograms))
	for _, graph := range graphPrograms {
		program, ok := byHash[graph.ProgramSHA256]
		if !ok {
			return pipelineStageResult{}, fmt.Errorf("02c part %s has no normalized program", graph.PartPath)
		}
		assignment, ok := plan.FamilyAssignment[program.CadevolveProgramFamilyID]
		if !ok {
			return pipelineStageResult{}, fmt.Errorf("plan has no assignment for family %s", program.CadevolveProgramFamilyID)
		}
		programs = append(programs, construct_task_definitions.ProgramGraph{
			ProgramID:                program.ProgramID,
			ProgramSHA256:            graph.ProgramSHA256,
			CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
			Split:                    assignment.Split,
			GraphDirectory:           graph.PartPath,
		})
	}
	resume, err := e.taskDefinitionResume()
	if err != nil {
		return pipelineStageResult{}, err
	}
	limits, err := e.scopeConstants.ConstructionLimits()
	if err != nil {
		return pipelineStageResult{}, err
	}
	balance, err := e.effectiveBalance()
	if err != nil {
		return pipelineStageResult{}, err
	}
	acceptedDefinitions, err := e.taskDefinitions()
	if err != nil {
		return pipelineStageResult{}, err
	}
	pipelineStageDir := shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03bConstructTaskDefinitions)
	// The question memo is shared across runs through the cache, so a config
	// switch that allocates a new run directory reuses the answers it already
	// has. A no-cache run re-searches.
	memoPath := ""
	if !e.cache.Disabled && e.cache.Root != "" {
		memoPath = filepath.Join(e.cache.Root, string(iocontracts.Stem03bConstructTaskDefinitions), "memo", construct_task_definitions.QuestionMemoFileName)
	}
	result, err := construct_task_definitions.Run(ctx, construct_task_definitions.Input{
		Programs:                  programs,
		ImplementationScope:       e.manifest.ImplementationScope,
		Plan:                      plan,
		OutputDirectory:           shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem03bConstructTaskDefinitions),
		FailureDirectory:          shared.PipelineStageFailuresDirectory(e.runDir, iocontracts.Stem03bConstructTaskDefinitions),
		Sequence:                  resume.Sequence,
		Accepted:                  resume.Accepted,
		Rejected:                  resume.Rejected,
		Targets:                   resume.Targets,
		CommittedDirectory:        resume.CommittedPartsDirectory,
		CommittedFailureDirectory: resume.CommittedFailuresDirectory,
		FailureTarget:             resume.FailureTarget,
		ShardCount:                e.manifest.JournalShardCount,
		Jobs:                      e.options.Jobs,
		FlushPolicy:               e.flushPolicy(),
		ArtifactIdentitySHA256:    e.pipelineStageIdentityValue(iocontracts.Stem03bConstructTaskDefinitions),
		GeneratorVersion:          e.manifest.GeneratorVersion,
		ConstructionSeed:          e.manifest.PlanSeed,
		Limits:                    limits,
		LedgerPath:                filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), allocate_task_quotas.TargetLedgerFileName),
		CapabilityProfilePath:     filepath.Join(pipelineStageDir, construct_task_definitions.CapabilityProfileFileName),
		CostsPath:                 filepath.Join(pipelineStageDir, construct_task_definitions.CostsFileName),
		MemoPath:                  memoPath,
		Fill:                      balance.Fill,
		ProgramTaskCap:            programTaskCapFor(plan.ReleaseTaskCount, balance.Release.CadModelMaxShare),
		AcceptedDefinitions:       acceptedDefinitions,
		Dev:                       e.definitionDevCache(plan),
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	outputs := map[string]string{
		"part_count":       fmt.Sprintf("%d", len(result.PartPaths)),
		"deficit_count":    fmt.Sprintf("%d", result.DeficitCount),
		"fill_rounds":      fmt.Sprintf("%d", result.Rounds),
		"budget_spent":     fmt.Sprintf("%t", result.BudgetSpent),
		"profile_rows":     fmt.Sprintf("%d", result.CapabilityProfileRows),
		"memo_hits":        fmt.Sprintf("%d", result.MemoHits),
		"memo_searches":    fmt.Sprintf("%d", result.MemoSearches),
		"target_ledger":    filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), allocate_task_quotas.TargetLedgerFileName),
		"capability_table": filepath.Join(pipelineStageDir, construct_task_definitions.CapabilityProfileFileName),
	}
	for reason, count := range result.RejectionCounts {
		outputs["rejected_"+reason] = fmt.Sprintf("%d", count)
	}
	if result.DeficitCount > 0 {
		e.logger.Warn("03b left quota targets underfilled", "deficit_count", result.DeficitCount)
	}
	return pipelineStageResult{
		RowCount:        int64(len(result.TaskIDs)),
		FailureCount:    result.FailureCount,
		FlushCount:      result.FlushCount,
		UnitsReused:     result.UnitsReused,
		UnitsRecomputed: result.UnitsRecomputed,
		MemoHits:        result.MemoHits,
		MemoSearches:    result.MemoSearches,
		Outputs:         outputs,
	}, nil
}

func (e *environment) pipelineStage04(ctx context.Context) (pipelineStageResult, error) {
	definitions, err := e.taskDefinitions()
	if err != nil {
		return pipelineStageResult{}, err
	}
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	programText := map[string]string{}
	for _, program := range normalized {
		programText[program.ProgramSHA256] = program.CanonicalText
	}
	templates, err := shared.LoadPromptTemplates(e.options.Prompts)
	if err != nil {
		return pipelineStageResult{}, err
	}
	// 04 renders the 03d selection. The selection record is optional until
	// 03d is a selectable stage: a run that has not produced one renders the
	// whole pool, which is the dev path.
	selectionPath := ""
	if _, statErr := os.Stat(e.releaseSelectionPath()); statErr == nil {
		selectionPath = e.releaseSelectionPath()
	}
	if selectionPath != "" && e.committedPartsDirectory == "" {
		// The release table is derived from the selected set, not an append-only
		// content table. When 04 runs with a selection, replace the prior table;
		// otherwise a re-selection that drops a task leaves the dropped row in
		// an older revision and the release no longer matches the selection.
		partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem04RenderPromptAndChoices)
		if err := os.RemoveAll(partsDirectory); err != nil {
			return pipelineStageResult{}, fmt.Errorf("clear the 04 release table: %w", err)
		}
	}
	resume, err := e.releaseRowResume()
	if err != nil {
		return pipelineStageResult{}, err
	}
	result, err := render_prompt_and_choices.Run(ctx, render_prompt_and_choices.Input{
		Definitions:            definitions,
		ProgramText:            programText,
		Templates:              templates,
		ReleaseSeed:            iocontracts.RenderSeed(e.manifest.ReleaseSeed),
		PartsDirectory:         shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem04RenderPromptAndChoices),
		Sequence:               resume.Sequence,
		Accepted:               resume.Accepted,
		Targets:                resume.Targets,
		CommittedDirectory:     resume.CommittedPartsDirectory,
		ShardCount:             e.manifest.JournalShardCount,
		Jobs:                   e.options.Jobs,
		FlushPolicy:            e.flushPolicy(),
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem04RenderPromptAndChoices),
		GeneratorVersion:       e.manifest.GeneratorVersion,
		SelectionPath:          selectionPath,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	return pipelineStageResult{
		RowCount:   int64(result.RowCount),
		FlushCount: result.FlushCount,
		Outputs:    map[string]string{"part_count": fmt.Sprintf("%d", len(result.PartPaths))},
	}, nil
}

// exportRelease is a seam for the 05 failure test; production uses the exporter.
var exportRelease = validate_and_export_release.Run

func (e *environment) pipelineStage05(ctx context.Context) (pipelineStageResult, error) {
	checks, err := shared.LoadCheckPolicy(e.options.Checks)
	if err != nil {
		return pipelineStageResult{}, err
	}
	balance, err := e.effectiveBalance()
	if err != nil {
		return pipelineStageResult{}, err
	}
	knownMisses := []iocontracts.KnownMiss{}
	if e.options.KnownMisses != "" {
		knownMisses, err = validate_and_export_release.LoadKnownMisses(e.options.KnownMisses)
		if err != nil {
			return pipelineStageResult{}, err
		}
	}
	reviewLedgerPath := e.options.ReviewLedger
	if reviewLedgerPath == "" {
		reviewLedgerPath = filepath.Join(
			shared.PipelineStageDirectory(e.runDir, iocontracts.Stem05ValidateAndExportRelease),
			"review-ledger.parquet",
		)
	}
	residualLedgerPath := e.options.ResidualLedger
	if residualLedgerPath == "" {
		residualLedgerPath = filepath.Join(
			shared.PipelineStageDirectory(e.runDir, iocontracts.Stem05ValidateAndExportRelease),
			"residual-ledger.parquet",
		)
	}
	tableParts, err := e.successParts(iocontracts.Stem04RenderPromptAndChoices)
	if err != nil {
		return pipelineStageResult{}, err
	}
	selectionPath := ""
	if _, statErr := os.Stat(e.releaseSelectionPath()); statErr == nil {
		selectionPath = e.releaseSelectionPath()
	}
	failureParts, err := e.allFailureParts()
	if err != nil {
		return pipelineStageResult{}, err
	}
	graphParts, err := e.successParts(iocontracts.Stem02cBuildCADGraph)
	if err != nil {
		return pipelineStageResult{}, err
	}
	completenessParts := make([]string, 0, len(graphParts))
	for _, part := range graphParts {
		completenessParts = append(completenessParts, filepath.Join(part, "completeness.parquet"))
	}
	templates, err := shared.LoadPromptTemplates(e.options.Prompts)
	if err != nil {
		return pipelineStageResult{}, err
	}
	planParts, err := e.successParts(iocontracts.Stem03aAllocateTaskQuotas)
	if err != nil {
		return pipelineStageResult{}, err
	}
	result, err := exportRelease(ctx, validate_and_export_release.Input{
		RunDir:                 e.runDir,
		RunNumber:              e.manifest.RunNumber,
		Manifest:               e.manifest,
		Checks:                 checks,
		Balance:                balance,
		PromptTemplateVersion:  templates.Version,
		ExternalManifestPath:   filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem01eWriteExternalDatasetManifest), "external-dataset-manifest.json"),
		ReleaseTableParts:      tableParts,
		SelectionPath:          selectionPath,
		FailurePartPaths:       failureParts,
		CompletenessParts:      completenessParts,
		TargetLedgerPath:       filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), allocate_task_quotas.TargetLedgerFileName),
		SupportTablePath:       filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), "support", "support.parquet"),
		PlanPartPaths:          planParts,
		KnownMisses:            knownMisses,
		ReviewLedgerPath:       reviewLedgerPath,
		ResidualLedgerPath:     residualLedgerPath,
		AcceptedAbsencesPath:   e.options.AcceptedAbsences,
		ReleaseRoot:            filepath.Join(e.runDir, "release"),
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem05ValidateAndExportRelease),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	for _, advisory := range result.Advisories {
		e.logger.Warn("05 answer-freedom advisory",
			"pipeline_stage", iocontracts.Stem05ValidateAndExportRelease,
			"detail", advisory,
		)
	}
	return pipelineStageResult{
		RowCount: int64(result.TaskCount),
		Outputs:  map[string]string{"release": result.ReleasePath, "release_id": result.ReleaseID},
	}, nil
}

func (e *environment) astDirectory(programSHA256 string) string {
	shard := shared.ShardFor(programSHA256, e.manifest.JournalShardCount)
	identity := e.pipelineStageIdentityValue(iocontracts.Stem02aExtractCadQueryAST)
	return filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02aExtractCadQueryAST), fmt.Sprintf("shard-%02d-%s", shard, identity))
}

func (e *environment) astSuccessCount() (int, error) {
	parts, err := e.successParts(iocontracts.Stem02aExtractCadQueryAST)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, part := range parts {
		rows, err := shared.ReadParquet[iocontracts.ASTProgramRow](filepath.Join(part, "ast_program.parquet"))
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			if row.ASTStatus == "success" {
				count++
			}
		}
	}
	return count, nil
}

func (e *environment) completedUnitKeys(pipelineStage iocontracts.PipelineStageStem) (map[string]struct{}, error) {
	set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
	if err != nil {
		return nil, err
	}
	keys := map[string]struct{}{}
	for _, part := range set.SuccessParts {
		metadata, err := shared.ReadPartMetadata(part)
		if err != nil {
			return nil, err
		}
		key := metadata["cadqa.unit_key"]
		if key == "" {
			key = filepath.Base(part)
		}
		keys[key] = struct{}{}
	}
	for _, path := range set.FailureParts {
		rows, err := shared.ReadParquet[shared.FailureRecord](path)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.InputSHA256 != nil {
				keys[*row.InputSHA256] = struct{}{}
			}
		}
	}
	return keys, nil
}

func cadGraphFailure(program iocontracts.NormalizedProgram, cause error) shared.FailureRecord {
	record := shared.FailureRecord{
		PipelineStage:   iocontracts.PipelineStage02cBuildCadGraph,
		ProgramID:       program.ProgramID,
		InputSHA256:     &program.ProgramSHA256,
		ReasonCode:      "internal",
		Disposition:     iocontracts.FailureDispositionExtractorGap,
		Detail:          cause.Error(),
		OccurrenceCount: 1,
	}
	var sizeError *build_cad_graph.StateSizeError
	if errors.As(cause, &sizeError) {
		record.ReasonCode = "state_size_limit"
		record.Disposition = iocontracts.FailureDispositionByDesign
	}
	var invalidFinal *build_cad_graph.InvalidFinalStateError
	if errors.As(cause, &invalidFinal) {
		record.ReasonCode = "invalid_final_state"
		record.Disposition = iocontracts.FailureDispositionCorpusDefect
	}
	var degenerateFinal *build_cad_graph.DegenerateFinalStateError
	if errors.As(cause, &degenerateFinal) {
		record.ReasonCode = "degenerate_final_state"
		record.Disposition = iocontracts.FailureDispositionCorpusDefect
	}
	_ = record.AssignFailureID()
	return record
}

// graphProgram is one program's location inside a sharded 02c part.
type graphProgram struct {
	ProgramID     string
	ProgramSHA256 string
	PartPath      string
}

// graphPrograms enumerates the programs in the committed 02c shard parts. The
// completeness report carries one row per program, so the part is read through
// it rather than through a part name.
func (e *environment) graphPrograms() ([]graphProgram, error) {
	parts, err := e.successParts(iocontracts.Stem02cBuildCADGraph)
	if err != nil {
		return nil, err
	}
	var programs []graphProgram
	for _, part := range parts {
		reports, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(part, "completeness.parquet"))
		if err != nil {
			return nil, err
		}
		for _, report := range reports {
			programs = append(programs, graphProgram{
				ProgramID:     report.ProgramID,
				ProgramSHA256: strings.TrimPrefix(report.ProgramID, "cadqaprog:"),
				PartPath:      part,
			})
		}
	}
	slices.SortFunc(programs, func(left, right graphProgram) int {
		return strings.Compare(left.ProgramSHA256, right.ProgramSHA256)
	})
	return programs, nil
}

// astAcceptedProgram is one accepted 02a extraction: the AST result hash 02c
// keys a graph by, and the capture plan 02b's unit identity names.
type astAcceptedProgram struct {
	ExtractionResultSHA256 string
	CapturePlan            runtimeCapturePlan
	Selection              runtimeSelection
}

// astAcceptedPrograms returns the programs whose 02a extraction succeeded,
// their AST extraction result hash, and the capture plan their AST document and
// the run's scope select. 02b must not schedule an AST-rejected program: its
// 02a failure row is the rejection, and a second 02b failure would
// double-count it.
func (e *environment) astAcceptedPrograms() (map[string]astAcceptedProgram, error) {
	parts, err := e.successParts(iocontracts.Stem02aExtractCadQueryAST)
	if err != nil {
		return nil, err
	}
	accepted := map[string]astAcceptedProgram{}
	for _, part := range parts {
		rows, err := shared.ReadParquet[iocontracts.ASTProgramRow](filepath.Join(part, "ast_program.parquet"))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.ASTStatus != iocontracts.ASTStatusSuccess || row.ASTExtractionResultSHA256 == nil {
				continue
			}
			// A success row without a document is rejected by the 02b reader.
			// It still reaches 02b with a zero plan so the rejection is
			// recorded there rather than silently dropped here.
			plan := runtimeCapturePlan{}
			selection := runtimeSelection{}
			if row.ASTJSON != nil {
				var document iocontracts.ASTDocument
				if err := json.Unmarshal([]byte(*row.ASTJSON), &document); err != nil {
					return nil, fmt.Errorf("decode ast_json for %s: %w", row.ProgramID, err)
				}
				plan = capturePlan(document, e.manifest.ImplementationScope)
				selection = runtimeSelectionFromDocument(document, plan)
			}
			accepted[row.ProgramSHA256] = astAcceptedProgram{
				ExtractionResultSHA256: *row.ASTExtractionResultSHA256,
				CapturePlan:            plan,
				Selection:              selection,
			}
		}
	}
	return accepted, nil
}

// runtimeSucceeded reports whether a committed 02b part holds a runtime capture
// rather than a failure tombstone. 02c must skip a rejected program: its 02b
// failure row is the rejection.
func runtimeSucceeded(directory string) (bool, error) {
	rows, err := shared.ReadParquet[iocontracts.RuntimeProgramRow](filepath.Join(directory, "runtime_program.parquet"))
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if row.RuntimeStatus == iocontracts.RuntimeStatusSuccess {
			return true, nil
		}
	}
	return false, nil
}

func (e *environment) successParts(pipelineStage iocontracts.PipelineStageStem) ([]string, error) {
	set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
	if err != nil {
		return nil, err
	}
	parts := append([]string{}, set.SuccessParts...)
	sort.Strings(parts)
	return parts, nil
}

func (e *environment) allFailureParts() ([]string, error) {
	stages := []iocontracts.PipelineStageStem{
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
		iocontracts.Stem03bConstructTaskDefinitions,
	}
	var paths []string
	for _, pipelineStage := range stages {
		set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
		if err != nil {
			return nil, err
		}
		paths = append(paths, set.FailureParts...)
	}
	sort.Strings(paths)
	return paths, nil
}

func (e *environment) failureRecords(pipelineStage iocontracts.PipelineStageStem) ([]shared.FailureRecord, error) {
	set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
	if err != nil {
		return nil, err
	}
	var records []shared.FailureRecord
	for _, path := range set.FailureParts {
		rows, err := shared.ReadParquet[shared.FailureRecord](path)
		if err != nil {
			return nil, err
		}
		records = append(records, rows...)
	}
	return records, nil
}

func (e *environment) normalizedPrograms() ([]iocontracts.NormalizedProgram, error) {
	parts, err := e.successParts(iocontracts.Stem01dNormalizePrograms)
	if err != nil {
		return nil, err
	}
	var programs []iocontracts.NormalizedProgram
	for _, path := range parts {
		rows, err := shared.ReadParquet[iocontracts.NormalizedProgram](path)
		if err != nil {
			return nil, err
		}
		programs = append(programs, rows...)
	}
	sort.Slice(programs, func(left, right int) bool {
		return programs[left].ProgramSHA256 < programs[right].ProgramSHA256
	})
	return programs, nil
}

func (e *environment) pipelineStageIdentityValue(pipelineStage iocontracts.PipelineStageStem) iocontracts.Sha256 {
	identity, err := e.pipelineStageIdentity(pipelineStage)
	if err != nil {
		return ""
	}
	return identity
}

// programTaskCapFor is the per-program cap at a release target: the release 1%
// guard, or the dev 5% share. A top-up raises the target, so the cap reads the
// plan's release count, not the policy file's.
func programTaskCapFor(releaseTaskCount int, share float64) int {
	cap := shared.FloorShare(share, releaseTaskCount)
	if cap < 1 {
		return 1
	}
	return cap
}
