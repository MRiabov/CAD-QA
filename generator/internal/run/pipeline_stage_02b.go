package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func (e *environment) pipelineStage02b(ctx context.Context) (pipelineStageResult, error) {
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	inputDirectory := filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), "inputs")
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
	// A dry run reports the reuse/recompute set and stops. It starts no worker,
	// creates no input part, and leaves the cache and the run directory as they
	// were, so the next real run plans nothing anew.
	if e.options.DryRun {
		plan, err := e.planDevReuse(programs, accepted, completed)
		if err != nil {
			return pipelineStageResult{}, err
		}
		e.logger.Info(
			"dev reuse plan",
			"pipeline_stage", iocontracts.Stem02bExecuteCadQuery,
			"path", e.planFilePath(),
			"reuse", plan.Reuse,
			"recompute", plan.Recompute,
			"undeclared", plan.Undeclared,
			"miss", plan.Miss,
		)
		return pipelineStageResult{
			RowCount:        int64(len(plan.Entries)),
			UnitsReused:     plan.Reuse,
			UnitsRecomputed: plan.Recompute,
		}, nil
	}
	if err := os.MkdirAll(inputDirectory, 0o755); err != nil {
		return pipelineStageResult{}, err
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
		timing  iocontracts.RuntimeTimingRow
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
				output, success, timing, unitErr := e.executeCadqueryUnit(unitCtx, worker, program, inputDirectory, completed, accepted)
				results <- unitResult{program: program, output: output, success: success, timing: timing, err: unitErr}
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
	timings := make([]iocontracts.RuntimeTimingRow, 0, len(programs))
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
		timings = append(timings, unit.timing)
		if unit.timing.CacheStatus == "cache_hit" {
			result.UnitsReused++
		} else {
			result.UnitsRecomputed++
		}
		if !unit.success {
			result.FailureCount++
			continue
		}
		result.RowCount++
		result.Outputs[unit.program.ProgramSHA256] = unit.output
	}
	timingErr := e.writeExecuteCadqueryTimings(timings)
	if firstErr != nil {
		if errors.Is(firstErr, context.Canceled) {
			return pipelineStageResult{}, context.Canceled
		}
		return pipelineStageResult{}, firstErr
	}
	if timingErr != nil {
		return pipelineStageResult{}, timingErr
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
	// The selection and extraction stages can leave a large heap reserved. Return
	// it before reading the memory bound, or the bound sees the heap of the
	// previous pipeline stage and admits fewer children than the host can hold.
	debug.FreeOSMemory()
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
// error. The timing row is written for every selected program, including a cache
// hit, whose timings are null.
func (e *environment) executeCadqueryUnit(
	ctx context.Context,
	worker *shared.PythonWorker,
	program iocontracts.NormalizedProgram,
	inputDirectory string,
	completed map[string]struct{},
	acceptedAST map[string]astAcceptedProgram,
) (string, bool, iocontracts.RuntimeTimingRow, error) {
	timing := iocontracts.RuntimeTimingRow{
		TimingSchemaVersion: "cadqa-02b-timing-v1",
		ProgramID:           program.ProgramID,
		ProgramSHA256:       program.ProgramSHA256,
		TimeoutSeconds:      int64(e.manifest.ExecutionEnvironment.TimeoutSeconds),
		MemoryLimitBytes:    e.manifest.ExecutionEnvironment.MemoryLimitBytes,
		EnvironmentID:       e.manifest.ExecutionEnvironment.OSArch,
	}
	partDirectory := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256)
	if _, done := completed[program.ProgramSHA256]; done {
		if _, statErr := os.Stat(partDirectory); statErr == nil {
			// A committed part may be a failure tombstone: reporting it as a
			// success overstates the accepted count and hides a rejection.
			succeeded, err := runtimeSucceeded(partDirectory)
			if err != nil {
				return "", false, timing, err
			}
			timing.CacheStatus = "cache_hit"
			if succeeded {
				timing.Status = string(iocontracts.RuntimeStatusSuccess)
				return partDirectory, true, timing, nil
			}
			timing.Status = string(iocontracts.RuntimeStatusFailure)
			return partDirectory, false, timing, nil
		}
		timing.Status = string(iocontracts.RuntimeStatusFailure)
		timing.CacheStatus = "cache_hit"
		return "", false, timing, nil
	}
	ast := acceptedAST[program.ProgramSHA256]
	unitIdentity, err := e.runtimeUnitIdentity(program.ProgramSHA256, ast.ExtractionResultSHA256, ast.CapturePlan)
	if err != nil {
		return "", false, timing, err
	}
	scope, err := e.cadqueryScopeConstants()
	if err != nil {
		return "", false, timing, err
	}
	var devKey iocontracts.Sha256
	var lookup runtimeDevLookup
	if e.options.CacheMode == CacheModeDev {
		devKey, err = e.runtimeDevKey(program.ProgramSHA256, ast.ExtractionResultSHA256)
		if err != nil {
			return "", false, timing, err
		}
		recompute, ruleID, atom, undeclared, decisionErr := e.devRecomputeDecision(program.ProgramSHA256, ast.Selection, devKey)
		if decisionErr != nil {
			e.logger.Warn("dev cache decision failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", decisionErr)
		}
		if recompute {
			e.logger.Info("dev cache recompute", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "rule", ruleID, "atom", atom)
		} else {
			if len(undeclared) > 0 {
				e.logger.Warn("dev cache reuse with undeclared change", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "atoms", strings.Join(undeclared, ","))
			}
			lookup, err = e.restoreRuntimeDev(program.ProgramSHA256, ast.ExtractionResultSHA256, devKey, unitIdentity, partDirectory)
			if err != nil {
				e.logger.Warn("dev cache restore failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", err)
				lookup = runtimeDevLookup{}
			}
		}
	} else if hit, cacheErr := e.cache.RestoreDirectory(iocontracts.Stem02bExecuteCadQuery, unitIdentity, partDirectory); cacheErr != nil {
		e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", cacheErr)
	} else if hit {
		lookup = runtimeDevLookup{Hit: true, From: "exact", FromExactKey: unitIdentity}
	}
	if lookup.Hit {
		// A cached tombstone is a result for the same key: restore the part and
		// the rejection row, and report the failure it recorded.
		succeeded, statusErr := runtimeSucceeded(partDirectory)
		if statusErr != nil {
			return "", false, timing, statusErr
		}
		status := iocontracts.RuntimeStatusFailure
		if succeeded {
			status = iocontracts.RuntimeStatusSuccess
		}
		timing.CacheStatus = "cache_hit"
		timing.Status = string(status)
		if e.options.CacheMode == CacheModeDev {
			if lookup.From != "dev" {
				e.writeRuntimeDevProvenance(devKey, program.ProgramSHA256, ast.ExtractionResultSHA256, status, scope, ast.CapturePlan, ast.Selection, lookup.From, lookup.FromExactKey)
			}
			if !succeeded {
				if restoreErr := e.restoreRuntimeDevFailure(program, devKey, lookup); restoreErr != nil {
					return "", false, timing, restoreErr
				}
			}
		} else if !succeeded {
			if restoreErr := e.restoreRuntimeFailure(program, unitIdentity); restoreErr != nil {
				return "", false, timing, restoreErr
			}
		}
		return partDirectory, succeeded, timing, nil
	}
	inputPath := filepath.Join(inputDirectory, program.ProgramSHA256+".parquet")
	if err := shared.WriteParquetPart(inputPath, []iocontracts.NormalizedProgram{program}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02bExecuteCadQuery,
		UnitKey:                program.ProgramSHA256,
		ArtifactIdentitySHA256: unitIdentity,
		SchemaVersion:          "cadqa-normalized-v1",
		GeneratorVersion:       e.manifest.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return "", false, timing, err
	}
	astDirectory := e.astDirectory(program.ProgramSHA256)
	if _, statErr := os.Stat(astDirectory); statErr != nil {
		return "", false, timing, fmt.Errorf("02b: program %s has no AST part: %w", program.ProgramSHA256, statErr)
	}
	if e.options.observeUnitExecution != nil {
		e.options.observeUnitExecution(program)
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
		ArtifactIdentitySHA256:   string(unitIdentity),
		GeneratorVersion:         e.manifest.GeneratorVersion,
	}, &response); err != nil {
		return "", false, timing, err
	}
	timing.Status = response.RuntimeStatus
	timing.CacheStatus = "executed"
	timing.WorkerReadyMS = response.WorkerReadyMS
	timing.ImportMS = worker.ImportMS()
	timing.ExecutionWallMS = response.ExecutionWallMS
	timing.CPUMs = response.CPUMs
	timing.PeakRSSBytes = response.PeakRSSBytes
	if response.RuntimeStatus != string(iocontracts.RuntimeStatusSuccess) {
		// A rejection is a result for the same unit key. Cache the tombstone and
		// its rejection row so a later pass does not pay the execution again.
		tombstone := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256)
		if err := e.storeRuntimeFailure(program, unitIdentity, tombstone, response.FailurePartPath); err != nil {
			e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", err)
		}
		if e.options.CacheMode == CacheModeDev {
			if err := e.cache.StoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, devKey, tombstone, true); err != nil {
				e.logger.Warn("dev cache store failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", err)
			}
			if err := e.cache.StoreDevFailure(iocontracts.Stem02bExecuteCadQuery, devKey, response.FailurePartPath); err != nil {
				e.logger.Warn("dev cache failure store failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", err)
			}
			e.writeRuntimeDevProvenance(devKey, program.ProgramSHA256, ast.ExtractionResultSHA256, iocontracts.RuntimeStatusFailure, scope, ast.CapturePlan, ast.Selection, "", "")
		}
		return "", false, timing, nil
	}
	if err := e.cache.StoreDirectory(iocontracts.Stem02bExecuteCadQuery, unitIdentity, response.RuntimePartDirectory); err != nil {
		e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", err)
	}
	if e.options.CacheMode == CacheModeDev {
		if err := e.cache.StoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, devKey, response.RuntimePartDirectory, true); err != nil {
			e.logger.Warn("dev cache store failed", "pipeline_stage", iocontracts.Stem02bExecuteCadQuery, "unit", program.ProgramSHA256, "error", err)
		}
		e.writeRuntimeDevProvenance(devKey, program.ProgramSHA256, ast.ExtractionResultSHA256, iocontracts.RuntimeStatusSuccess, scope, ast.CapturePlan, ast.Selection, "", "")
	}
	return response.RuntimePartDirectory, true, timing, nil
}

// runtimeFailureCacheIdentity keys a rejection row under the unit that produced
// it. The tombstone part and the rejection row are separate files, so they need
// separate cache entries; both are results for the same unit identity.
func runtimeFailureCacheIdentity(unit iocontracts.Sha256) iocontracts.Sha256 {
	return shared.SHA256Bytes([]byte(string(unit) + "\x00failure"))
}

// storeRuntimeFailure caches a tombstone part and, when the worker wrote one,
// the rejection row. The tombstone and the row are separate files, so they need
// separate cache entries; both are results for the same unit identity.
func (e *environment) storeRuntimeFailure(program iocontracts.NormalizedProgram, unitIdentity iocontracts.Sha256, tombstone, failurePartPath string) error {
	if err := e.cache.StoreDirectory(iocontracts.Stem02bExecuteCadQuery, unitIdentity, tombstone); err != nil {
		return err
	}
	if failurePartPath == "" {
		return nil
	}
	if err := e.cache.StoreFile(iocontracts.Stem02bExecuteCadQuery, runtimeFailureCacheIdentity(unitIdentity), failurePartPath); err != nil {
		return err
	}
	e.logger.Info("cached runtime failure", "unit", program.ProgramSHA256)
	return nil
}

// restoreRuntimeFailure materializes the rejection row of a cached tombstone.
func (e *environment) restoreRuntimeFailure(program iocontracts.NormalizedProgram, unitIdentity iocontracts.Sha256) error {
	target := filepath.Join(shared.PipelineStageFailuresDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256+".parquet")
	hit, err := e.cache.RestoreFile(iocontracts.Stem02bExecuteCadQuery, runtimeFailureCacheIdentity(unitIdentity), target)
	if err != nil {
		return err
	}
	if !hit {
		// An older cache entry stored the tombstone before the rejection row was
		// cached. The next execution stores it; the run still reports the
		// rejection from the tombstone in the timing row.
		e.logger.Warn("cached runtime failure has no rejection row", "unit", program.ProgramSHA256)
	}
	return nil
}
