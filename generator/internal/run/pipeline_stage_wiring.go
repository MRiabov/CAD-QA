package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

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
	result, err := read_cadevolve_metadata.Run(ctx, read_cadevolve_metadata.Input{
		CachePath:              e.options.ExternalDataset,
		ExpectedRevision:       e.options.ExternalDatasetRevision,
		ExpectedSchemaVersion:  e.manifest.ExternalDataset.SchemaVersion,
		OutputPath:             output,
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem01aReadCADEvolveMetadata),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	return pipelineStageResult{RowCount: result.RowCount, Outputs: map[string]string{"part": result.PartPath}}, nil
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
	return pipelineStageResult{RowCount: int64(result.Active), Outputs: map[string]string{"part": result.PartPath}}, nil
}

func (e *environment) pipelineStage01c(ctx context.Context) (pipelineStageResult, error) {
	selectionParts, err := e.successParts(iocontracts.Stem01bSelectProgramPool)
	if err != nil {
		return pipelineStageResult{}, err
	}
	if len(selectionParts) != 1 {
		return pipelineStageResult{}, fmt.Errorf("01c needs one selection part, found %d", len(selectionParts))
	}
	selection, err := fetch_program_pool.ReadSelection(selectionParts[0])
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
	worker := e.pythonWorker("01d_normalize_programs")
	defer func() { _ = worker.Close() }()
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem01dNormalizePrograms)
	for shard := 0; shard < shardCount; shard++ {
		if isInterrupted(e.options.Interrupt) {
			return pipelineStageResult{}, context.Canceled
		}
		part := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s.parquet", shard, identity))
		if metadata, err := shared.ReadPartMetadata(part); err == nil && metadata["cadqa.artifact_identity_sha256"] == string(identity) && metadata["cadqa.complete"] == "true" {
			continue
		}
		cacheIdentity := shared.SHA256Bytes([]byte(fmt.Sprintf("%s\x00%d", identity, shard)))
		if hit, cacheErr := e.cache.RestoreFile(iocontracts.Stem01dNormalizePrograms, cacheIdentity, part); cacheErr != nil {
			e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem01dNormalizePrograms, "shard", shard, "error", cacheErr)
		} else if hit {
			continue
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
			return pipelineStageResult{}, err
		}
		if result.NormalizedPartPath != "" {
			if err := e.cache.StoreFile(iocontracts.Stem01dNormalizePrograms, cacheIdentity, result.NormalizedPartPath); err != nil {
				e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem01dNormalizePrograms, "shard", shard, "error", err)
			}
		}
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
	selectionParts, err := e.successParts(iocontracts.Stem01bSelectProgramPool)
	if err != nil {
		return pipelineStageResult{}, err
	}
	selection, err := fetch_program_pool.ReadSelection(selectionParts[0])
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
	worker := e.pythonWorker("02a_extract_cadquery_ast")
	defer func() { _ = worker.Close() }()
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02aExtractCadQueryAST)
	for shard := 0; shard < shardCount; shard++ {
		if isInterrupted(e.options.Interrupt) {
			return pipelineStageResult{}, context.Canceled
		}
		part := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s", shard, identity))
		if metadata, err := shared.ReadPartMetadata(part); err == nil && metadata["cadqa.artifact_identity_sha256"] == string(identity) && metadata["cadqa.complete"] == "true" {
			continue
		}
		cacheIdentity := shared.SHA256Bytes([]byte(fmt.Sprintf("%s\x00%d", identity, shard)))
		if hit, cacheErr := e.cache.RestoreDirectory(iocontracts.Stem02aExtractCadQueryAST, cacheIdentity, part); cacheErr != nil {
			e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem02aExtractCadQueryAST, "shard", shard, "error", cacheErr)
		} else if hit {
			continue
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
			return pipelineStageResult{}, err
		}
		if result.ASTPartDirectory != "" {
			if err := e.cache.StoreDirectory(iocontracts.Stem02aExtractCadQueryAST, cacheIdentity, result.ASTPartDirectory); err != nil {
				e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02aExtractCadQueryAST, "shard", shard, "error", err)
			}
		}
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

func (e *environment) pipelineStage02b(ctx context.Context) (pipelineStageResult, error) {
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	inputDirectory := filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), "inputs")
	if err := os.MkdirAll(inputDirectory, 0o755); err != nil {
		return pipelineStageResult{}, err
	}
	completed, err := e.completedUnitKeys(iocontracts.Stem02bExecuteCadQuery)
	if err != nil {
		return pipelineStageResult{}, err
	}
	accepted, err := e.astAcceptedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	programs := make([]iocontracts.NormalizedProgram, 0, len(normalized))
	for _, program := range normalized {
		if _, ok := accepted[program.ProgramSHA256]; ok {
			programs = append(programs, program)
		}
	}
	workers, err := e.executeCadqueryWorkers(ctx, len(programs))
	if err != nil {
		return pipelineStageResult{}, err
	}
	defer func() {
		for _, worker := range workers {
			_ = worker.Close()
		}
	}()

	unitCtx, cancelUnits := context.WithCancel(ctx)
	defer cancelUnits()
	type unitResult struct {
		program iocontracts.NormalizedProgram
		output  string
		success bool
		err     error
	}
	queue := make(chan iocontracts.NormalizedProgram)
	results := make(chan unitResult, 2*len(workers))
	var wait sync.WaitGroup
	for _, worker := range workers {
		wait.Add(1)
		go func(worker *shared.PythonWorker) {
			defer wait.Done()
			for program := range queue {
				output, success, unitErr := e.executeCadqueryUnit(unitCtx, worker, program, inputDirectory, completed)
				results <- unitResult{program: program, output: output, success: success, err: unitErr}
			}
		}(worker)
	}
	go func() {
		defer close(queue)
		for _, program := range programs {
			if isInterrupted(e.options.Interrupt) {
				return
			}
			select {
			case queue <- program:
			case <-unitCtx.Done():
				return
			}
			if e.options.observeUnitStart != nil {
				e.options.observeUnitStart(program)
			}
		}
	}()
	go func() {
		wait.Wait()
		close(results)
	}()

	result := pipelineStageResult{Outputs: map[string]string{}}
	var firstErr error
	for unit := range results {
		if unit.err != nil {
			if firstErr == nil {
				firstErr = unit.err
			}
			if !errors.Is(unit.err, context.Canceled) {
				cancelUnits()
			}
			continue
		}
		if !unit.success {
			result.FailureCount++
			continue
		}
		result.RowCount++
		result.Outputs[unit.program.ProgramSHA256] = unit.output
	}
	if firstErr != nil {
		if errors.Is(firstErr, context.Canceled) {
			return pipelineStageResult{}, context.Canceled
		}
		return pipelineStageResult{}, firstErr
	}
	if isInterrupted(e.options.Interrupt) {
		return pipelineStageResult{}, context.Canceled
	}
	return result, nil
}

// executeCadqueryWorkers starts up to the 02b concurrency bound. The first
// worker is measured after its preload, and the memory bound caps how many
// further workers fit; an unreadable memory figure does not throttle the run.
func (e *environment) executeCadqueryWorkers(ctx context.Context, units int) ([]*shared.PythonWorker, error) {
	if units == 0 {
		return nil, nil
	}
	jobs := e.options.PipelineStageConcurrency(iocontracts.Stem02bExecuteCadQuery)
	if jobs > units {
		jobs = units
	}
	if jobs < 1 {
		jobs = 1
	}
	first := e.pythonWorker("02b_execute_cadquery")
	if err := first.Start(ctx); err != nil {
		return nil, err
	}
	workers := []*shared.PythonWorker{first}
	available := shared.AvailableMemoryBytes()
	resident := first.ResidentBytes()
	if jobs > 1 && available > 0 && resident > 0 {
		bound := MemoryBoundJobs(available, e.manifest.ExecutionEnvironment.MemoryLimitBytes, resident)
		if bound < 1 {
			e.logger.Warn("02b memory bound fits no child; running one", "available_memory", available, "worker_resident", resident)
			bound = 1
		}
		if bound < jobs {
			jobs = bound
		}
	}
	for len(workers) < jobs {
		worker := e.pythonWorker("02b_execute_cadquery")
		if err := worker.Start(ctx); err != nil {
			for _, started := range workers {
				_ = started.Close()
			}
			return nil, err
		}
		workers = append(workers, worker)
	}
	return workers, nil
}

// executeCadqueryUnit runs one program on one worker and reports whether a
// runtime capture was written. A rejected program is a failure unit, not an
// error.
func (e *environment) executeCadqueryUnit(
	ctx context.Context,
	worker *shared.PythonWorker,
	program iocontracts.NormalizedProgram,
	inputDirectory string,
	completed map[string]struct{},
) (string, bool, error) {
	partDirectory := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256)
	if _, done := completed[program.ProgramSHA256]; done {
		if _, statErr := os.Stat(partDirectory); statErr == nil {
			return partDirectory, true, nil
		}
		return "", false, nil
	}
	cacheIdentity := shared.SHA256Bytes([]byte(string(e.pipelineStageIdentityValue(iocontracts.Stem02bExecuteCadQuery)) + "\x00" + program.ProgramSHA256))
	if hit, cacheErr := e.cache.RestoreDirectory(iocontracts.Stem02bExecuteCadQuery, cacheIdentity, partDirectory); cacheErr != nil {
		e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", cacheErr)
	} else if hit {
		return partDirectory, true, nil
	}
	inputPath := filepath.Join(inputDirectory, program.ProgramSHA256+".parquet")
	if err := shared.WriteParquetPart(inputPath, []iocontracts.NormalizedProgram{program}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02bExecuteCadQuery,
		UnitKey:                program.ProgramSHA256,
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem02bExecuteCadQuery),
		SchemaVersion:          "cadqa-normalized-v1",
		GeneratorVersion:       e.manifest.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return "", false, err
	}
	astDirectory := e.astDirectory(program.ProgramSHA256)
	if _, statErr := os.Stat(astDirectory); statErr != nil {
		return "", false, fmt.Errorf("02b: program %s has no AST part: %w", program.ProgramSHA256, statErr)
	}
	if e.options.observeUnitExecution != nil {
		e.options.observeUnitExecution(program)
	}
	scope, err := e.cadqueryScopeConstants()
	if err != nil {
		return "", false, err
	}
	var response shared.S02bExecuteCadqueryResult
	if err := worker.Run(ctx, shared.S02bExecuteCadqueryRequest{
		NormalizedPartPath:       inputPath,
		ASTPartDirectory:         astDirectory,
		OutputDirectory:          shared.PipelineStageDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery),
		TimeoutSeconds:           int64(e.manifest.ExecutionEnvironment.TimeoutSeconds),
		MemoryLimitBytes:         e.manifest.ExecutionEnvironment.MemoryLimitBytes,
		ImplementationScope:      string(e.manifest.ImplementationScope),
		MaxAnchorClassSize:       scope.maxAnchorClassSize,
		ProbeGridMM:              scope.probeGridMM,
		ProbeSamplingToleranceMM: scope.probeSamplingToleranceMM,
		ProbeOffsetLimitMM:       scope.probeOffsetLimitMM,
		ProbeAttemptLimit:        scope.probeAttemptLimit,
		ArtifactIdentitySHA256:   string(e.pipelineStageIdentityValue(iocontracts.Stem02bExecuteCadQuery)),
		GeneratorVersion:         e.manifest.GeneratorVersion,
	}, &response); err != nil {
		return "", false, err
	}
	if response.RuntimeStatus != string(iocontracts.RuntimeStatusSuccess) {
		return "", false, nil
	}
	if err := e.cache.StoreDirectory(iocontracts.Stem02bExecuteCadQuery, cacheIdentity, response.RuntimePartDirectory); err != nil {
		e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", err)
	}
	return response.RuntimePartDirectory, true, nil
}

// buildGraph is a seam for the 02c failure test; production uses the builder.
var buildGraph = build_cad_graph.Run

func (e *environment) pipelineStage02c(ctx context.Context) (pipelineStageResult, error) {
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	identity := e.pipelineStageIdentityValue(iocontracts.Stem02cBuildCADGraph)
	shardCount := e.manifest.JournalShardCount
	if shardCount < 1 {
		shardCount = 1
	}
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02cBuildCADGraph)
	scratchRoot := filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem02cBuildCADGraph), "inputs")
	shards := map[int][]iocontracts.NormalizedProgram{}
	for _, program := range normalized {
		shard := shared.ShardFor(program.ProgramSHA256, shardCount)
		shards[shard] = append(shards[shard], program)
	}
	shardIndexes := make([]int, 0, len(shards))
	for shard := range shards {
		shardIndexes = append(shardIndexes, shard)
	}
	slices.Sort(shardIndexes)

	result := pipelineStageResult{Outputs: map[string]string{}}
	var failures []shared.FailureRecord
	type pendingCache struct {
		identity iocontracts.Sha256
		path     string
	}
	var pendingCaches []pendingCache
	writer := shared.NewPartWriter(ctx, 2)
	defer func() { _ = writer.Close() }()
	var submitErr error
	submit := func(write func() error) {
		if submitErr != nil {
			return
		}
		if err := writer.Submit(write); err != nil {
			submitErr = err
		}
	}
	for _, shard := range shardIndexes {
		if isInterrupted(e.options.Interrupt) {
			return pipelineStageResult{}, context.Canceled
		}
		partPath := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s", shard, identity))
		if metadata, metadataErr := shared.ReadPartMetadata(partPath); metadataErr == nil &&
			metadata["cadqa.artifact_identity_sha256"] == string(identity) &&
			metadata["cadqa.complete"] == "true" {
			reports, reportErr := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(partPath, "completeness.parquet"))
			if reportErr != nil {
				return pipelineStageResult{}, reportErr
			}
			result.RowCount += int64(len(reports))
			for _, report := range reports {
				result.Outputs[strings.TrimPrefix(report.ProgramID, "cadqaprog:")] = partPath
			}
			continue
		}
		shardCacheIdentity := shared.SHA256Bytes([]byte(string(identity) + "\x00" + strconv.Itoa(shard)))
		if hit, cacheErr := e.cache.RestoreDirectory(iocontracts.Stem02cBuildCADGraph, shardCacheIdentity, partPath); cacheErr != nil {
			e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem02cBuildCADGraph, "shard", shard, "error", cacheErr)
		} else if hit {
			reports, reportErr := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(partPath, "completeness.parquet"))
			if reportErr != nil {
				return pipelineStageResult{}, reportErr
			}
			result.RowCount += int64(len(reports))
			for _, report := range reports {
				result.Outputs[strings.TrimPrefix(report.ProgramID, "cadqaprog:")] = partPath
			}
			continue
		}
		if err := os.RemoveAll(partPath); err != nil {
			return pipelineStageResult{}, fmt.Errorf("remove an incomplete 02c shard: %w", err)
		}
		var merged build_cad_graph.Shard
		tracker := shared.NewFlushTracker(e.flushPolicy())
		for _, program := range shards[shard] {
			if isInterrupted(e.options.Interrupt) {
				return pipelineStageResult{}, context.Canceled
			}
			runtimePart := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256)
			if _, statErr := os.Stat(runtimePart); statErr != nil {
				continue
			}
			succeeded, runtimeErr := runtimeSucceeded(runtimePart)
			if runtimeErr != nil {
				return pipelineStageResult{}, runtimeErr
			}
			if !succeeded {
				continue
			}
			scratch := filepath.Join(scratchRoot, program.ProgramSHA256)
			if err := os.RemoveAll(scratch); err != nil {
				return pipelineStageResult{}, err
			}
			cacheIdentity := shared.SHA256Bytes([]byte(string(identity) + "\x00" + program.ProgramSHA256))
			cached := false
			if hit, cacheErr := e.cache.RestoreDirectory(iocontracts.Stem02cBuildCADGraph, cacheIdentity, scratch); cacheErr != nil {
				e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem02cBuildCADGraph, "unit", program.ProgramSHA256, "error", cacheErr)
			} else {
				cached = hit
			}
			if !cached {
				graph, buildErr := buildGraph(ctx, build_cad_graph.Input{
					ProgramID:              program.ProgramID,
					ProgramSHA256:          program.ProgramSHA256,
					ASTDirectory:           e.astDirectory(program.ProgramSHA256),
					RuntimeDirectory:       runtimePart,
					OutputDirectory:        scratch,
					ArtifactIdentitySHA256: identity,
					GeneratorVersion:       e.manifest.GeneratorVersion,
					TolerancePolicyVersion: e.manifest.TolerancePolicyVersion,
					TolerancePolicySHA256:  e.manifest.TolerancePolicySHA256,
				})
				if buildErr != nil {
					failures = append(failures, cadGraphFailure(program, buildErr))
					continue
				}
				if err := e.cache.StoreDirectory(iocontracts.Stem02cBuildCADGraph, cacheIdentity, graph.PartPath); err != nil {
					e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02cBuildCADGraph, "unit", program.ProgramSHA256, "error", err)
				}
			}
			tables, readErr := build_cad_graph.ReadTables(scratch)
			if readErr != nil {
				return pipelineStageResult{}, fmt.Errorf("02c: read scratch part for %s: %w", program.ProgramSHA256, readErr)
			}
			merged.Add(tables)
			tracker.Add(1)
			if tracker.Due() {
				flushed := merged.Clone()
				submit(func() error {
					return build_cad_graph.WriteShard(partPath, flushed, identity, e.manifest.GeneratorVersion, shard, shardCount, false)
				})
				tracker.Reset()
			}
			if err := os.RemoveAll(scratch); err != nil {
				return pipelineStageResult{}, err
			}
		}
		if merged.Empty() {
			continue
		}
		final := merged.Clone()
		submit(func() error {
			return build_cad_graph.WriteShard(partPath, final, identity, e.manifest.GeneratorVersion, shard, shardCount, true)
		})
		pendingCaches = append(pendingCaches, pendingCache{identity: shardCacheIdentity, path: partPath})
		for _, report := range merged.Reports {
			result.RowCount++
			result.Outputs[strings.TrimPrefix(report.ProgramID, "cadqaprog:")] = partPath
		}
	}
	if err := writer.Close(); err != nil {
		return pipelineStageResult{}, err
	}
	if submitErr != nil {
		return pipelineStageResult{}, submitErr
	}
	for _, pending := range pendingCaches {
		if err := e.cache.StoreDirectory(iocontracts.Stem02cBuildCADGraph, pending.identity, pending.path); err != nil {
			e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02cBuildCADGraph, "error", err)
		}
	}
	if len(failures) > 0 {
		path := filepath.Join(shared.PipelineStageFailuresDirectory(e.runDir, iocontracts.Stem02cBuildCADGraph), fmt.Sprintf("shard-00-%s.parquet", identity))
		shared.SortFailureRecords(failures)
		if err := shared.WriteParquetPart(path, failures, shared.PartMetadata{
			PipelineStage:          iocontracts.Stem02cBuildCADGraph,
			ArtifactIdentitySHA256: identity,
			SchemaVersion:          build_cad_graph.GraphSchemaVersion,
			GeneratorVersion:       e.manifest.GeneratorVersion,
			Complete:               true,
		}); err != nil {
			return pipelineStageResult{}, err
		}
	}
	result.FailureCount = len(failures)
	return result, nil
}

func (e *environment) pipelineStage03a(ctx context.Context) (pipelineStageResult, error) {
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
	programs := make([]allocate_task_quotas.ProgramGraph, 0, len(graphPrograms))
	for _, graph := range graphPrograms {
		program, ok := byHash[graph.ProgramSHA256]
		if !ok {
			return pipelineStageResult{}, fmt.Errorf("02c part %s has no normalized program", graph.PartPath)
		}
		programs = append(programs, allocate_task_quotas.ProgramGraph{
			ProgramID:                program.ProgramID,
			ProgramSHA256:            graph.ProgramSHA256,
			CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
			GraphDirectory:           graph.PartPath,
		})
	}
	balance, err := shared.LoadBalancePolicy(e.options.Balance)
	if err != nil {
		return pipelineStageResult{}, err
	}
	output := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas), fmt.Sprintf("task-quota-plan-%d.parquet", allocate_task_quotas.PlanVersion))
	result, err := allocate_task_quotas.Run(ctx, allocate_task_quotas.Input{
		Programs:               programs,
		Balance:                balance,
		BalancePolicySHA256:    e.manifest.PolicyFiles.Balance.SHA256,
		PlanSeed:               e.manifest.PlanSeed,
		ImplementationScope:    e.manifest.ImplementationScope,
		OutputPath:             output,
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem03aAllocateTaskQuotas),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	return pipelineStageResult{RowCount: int64(result.TaskCount), Outputs: map[string]string{"part": result.PartPath}}, nil
}

func (e *environment) pipelineStage03b(ctx context.Context) (pipelineStageResult, error) {
	plans, err := e.successParts(iocontracts.Stem03aAllocateTaskQuotas)
	if err != nil {
		return pipelineStageResult{}, err
	}
	if len(plans) != 1 {
		return pipelineStageResult{}, fmt.Errorf("03b needs one plan part, found %d", len(plans))
	}
	planRows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](plans[0])
	if err != nil {
		return pipelineStageResult{}, err
	}
	if len(planRows) != 1 {
		return pipelineStageResult{}, fmt.Errorf("plan part has %d rows, want 1", len(planRows))
	}
	plan := planRows[0]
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
	result, err := construct_task_definitions.Run(ctx, construct_task_definitions.Input{
		Programs:                  programs,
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
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	outputs := map[string]string{
		"part_count":    fmt.Sprintf("%d", len(result.PartPaths)),
		"deficit_count": fmt.Sprintf("%d", result.DeficitCount),
	}
	for reason, count := range result.RejectionCounts {
		outputs["rejected_"+reason] = fmt.Sprintf("%d", count)
	}
	if result.DeficitCount > 0 {
		e.logger.Warn("03b left quota targets underfilled", "deficit_count", result.DeficitCount)
	}
	return pipelineStageResult{
		RowCount:     int64(len(result.TaskIDs)),
		FailureCount: result.FailureCount,
		FlushCount:   result.FlushCount,
		Outputs:      outputs,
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
	if checks.EffectiveValidationMode() != shared.ValidationModeSkeleton {
		return pipelineStageResult{}, fmt.Errorf("05: the %s validation mode is not implemented in the walking skeleton; pass --checks with a skeleton policy", checks.EffectiveValidationMode())
	}
	tableParts, err := e.successParts(iocontracts.Stem04RenderPromptAndChoices)
	if err != nil {
		return pipelineStageResult{}, err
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
	result, err := exportRelease(ctx, validate_and_export_release.Input{
		RunDir:                 e.runDir,
		RunNumber:              e.manifest.RunNumber,
		Manifest:               e.manifest,
		Checks:                 checks,
		PromptTemplateVersion:  templates.Version,
		ExternalManifestPath:   filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem01eWriteExternalDatasetManifest), "external-dataset-manifest.json"),
		ReleaseTableParts:      tableParts,
		FailurePartPaths:       failureParts,
		CompletenessParts:      completenessParts,
		ReleaseRoot:            filepath.Join(e.runDir, "release"),
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem05ValidateAndExportRelease),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return pipelineStageResult{}, err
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

// astAcceptedPrograms returns the programs whose 02a extraction succeeded.
// 02b must not schedule an AST-rejected program: its 02a failure row is the
// rejection, and a second 02b failure would double-count it.
func (e *environment) astAcceptedPrograms() (map[string]struct{}, error) {
	parts, err := e.successParts(iocontracts.Stem02aExtractCadQueryAST)
	if err != nil {
		return nil, err
	}
	accepted := map[string]struct{}{}
	for _, part := range parts {
		rows, err := shared.ReadParquet[iocontracts.ASTProgramRow](filepath.Join(part, "ast_program.parquet"))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.ASTStatus == "success" {
				accepted[row.ProgramSHA256] = struct{}{}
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
