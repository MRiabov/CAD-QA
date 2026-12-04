package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
	construct_task_definitions "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03b-construct-task-definitions"
	render_prompt_and_choices "github.com/MRiabov/CAD-QA/generator/internal/stages/04-render-prompt-and-choices"
)

// ErrNotImplemented marks a pipeline stage whose thin body has not landed yet.
var ErrNotImplemented = errors.New("pipeline stage is not implemented yet")

// Run executes one run: it loads the declared inputs, allocates or resumes the
// run directory, acquires the run lock, and runs the selected pipeline stages
// in dependency order.
func Run(ctx context.Context, options RunOptions, stdout io.Writer) error {
	options = options.normalized()
	logger := newLogger(options.LogLevel, stdout)
	manifest, err := buildManifest(options)
	if err != nil {
		return err
	}

	runDir, manifest, release, err := resolveRunDirectory(options, manifest)
	if err != nil {
		return err
	}
	defer func() { _ = release() }()

	runLock, err := shared.AcquireRunLock(runDir, manifest.RunID)
	if err != nil {
		return &BlockedError{Message: err.Error()}
	}
	defer func() { _ = runLock() }()

	if err := shared.RemoveStaleTemporaryPaths(runDir); err != nil {
		return &BlockedError{Message: err.Error()}
	}

	environment, err := newEnvironment(runDir, manifest, options, logger)
	if err != nil {
		return err
	}
	if err := environment.prepareTopUp(); err != nil {
		return err
	}
	if err := environment.checkPrerequisites(); err != nil {
		return err
	}

	for _, pipelineStage := range environment.selectedStages() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if isInterrupted(options.Interrupt) {
			return context.Canceled
		}
		identity, err := environment.pipelineStageIdentity(pipelineStage)
		if err != nil {
			return err
		}
		forced := options.isForced(pipelineStage)
		// A top-up appends a plan revision even when the initial 03a marker is
		// complete. It is an append, not a forced byte-identical recompute.
		topUpRevision := environment.topUp != nil && environment.topUp.Needed &&
			pipelineStage == iocontracts.Stem03aAllocateTaskQuotas
		marker, err := shared.ReadPipelineStageMarker(runDir, pipelineStage)
		if err != nil {
			return &BlockedError{Message: err.Error()}
		}
		complete, err := shared.VerifyPipelineStageMarker(runDir, marker, identity)
		if err != nil {
			if !forced {
				return &BlockedError{Message: err.Error()}
			}
			// A forced pipeline stage repairs a corrupt or missing part; the
			// force compares the recomputed part against the marker itself.
			complete = false
		}
		if complete && !forced && !topUpRevision {
			logger.Info("pipeline stage skipped", "pipeline_stage", pipelineStage, "event", "skip")
			if pipelineStage == iocontracts.Stem03bConstructTaskDefinitions {
				if err := environment.resolveDeficits(ctx, environment.options.isForced(iocontracts.Stem03cResolveDeficits)); err != nil {
					return &BlockedError{Message: fmt.Sprintf("03c resolve deficits: %v", err)}
				}
			}
			continue
		}

		start := time.Now()
		logger.Info("pipeline stage start", "pipeline_stage", pipelineStage, "event", "start")
		pipelineStageCtx, cancelPipelineStage := context.WithCancel(ctx)
		pipelineStageDone := make(chan struct{})
		go watchInterrupt(options.Interrupt, pipelineStageDone, environment.interruptBudget(pipelineStage), cancelPipelineStage)
		planStage := options.DryRun && pipelineStage == iocontracts.Stem02bExecuteCadQuery
		var result pipelineStageResult
		if planStage {
			// The plan is not a result: it must not delete a stale part or
			// commit a part, so it skips the forced/stale handling entirely.
			result, err = environment.runPipelineStage(pipelineStageCtx, pipelineStage)
		} else if topUpRevision {
			result, err = environment.runPipelineStage(pipelineStageCtx, pipelineStage)
		} else {
			result, err = environment.runPipelineStageWithForce(pipelineStageCtx, pipelineStage, forced)
		}
		close(pipelineStageDone)
		cancelPipelineStage()
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return err
			}
			return &BlockedError{Message: fmt.Sprintf("pipeline stage %s: %v", pipelineStage, err)}
		}
		if !planStage {
			if err := environment.writeMarker(pipelineStage, identity, result); err != nil {
				return &BlockedError{Message: err.Error()}
			}
		}
		logger.Info(
			"pipeline stage finish",
			"pipeline_stage", pipelineStage,
			"event", "finish",
			"duration_ms", time.Since(start).Milliseconds(),
			"row_count", result.RowCount,
			"flush_count", result.FlushCount,
			"units_reused", result.UnitsReused,
			"units_recomputed", result.UnitsRecomputed,
			"memo_hits", result.MemoHits,
			"memo_searches", result.MemoSearches,
		)
		if planStage {
			return nil
		}
		if pipelineStage == iocontracts.Stem03bConstructTaskDefinitions {
			if err := environment.resolveDeficits(ctx, environment.options.isForced(iocontracts.Stem03cResolveDeficits)); err != nil {
				return &BlockedError{Message: fmt.Sprintf("03c resolve deficits: %v", err)}
			}
		}
	}
	return nil
}

func newLogger(level LogLevel, output io.Writer) *slog.Logger {
	var threshold slog.Level
	switch level {
	case LogLevelDebug:
		threshold = slog.LevelDebug
	case LogLevelWarn:
		threshold = slog.LevelWarn
	case LogLevelError:
		threshold = slog.LevelError
	default:
		threshold = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: threshold}))
}

// buildManifest loads the declared inputs and computes the run identity.
func buildManifest(options RunOptions) (iocontracts.RunManifest, error) {
	selection, err := shared.LoadSelectionPolicy(options.SelectionPolicy)
	if err != nil {
		return iocontracts.RunManifest{}, &UsageError{Message: err.Error()}
	}
	// The coverage fixtures are pinned into the active pool before the policy is
	// hashed, so the selection documents the pool it actually produced and the
	// support table always has its fixture graphs.
	coverageFixtures := options.CoverageFixtures
	if coverageFixtures == "" {
		coverageFixtures = coverageFixturesPath
	}
	fixtures, err := loadSupportFixtureRefsFrom(coverageFixtures)
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	mode := iocontracts.RunModeRelease
	sample := (*iocontracts.DevSample)(nil)
	if options.DevSample {
		mode = iocontracts.RunModeDevSample
		sample = devSample(mode)
		selection = applyDevSampleSelection(selection)
	}
	selection.RequiredIDs = make([]string, 0, len(fixtures))
	for _, fixture := range fixtures {
		selection.RequiredIDs = append(selection.RequiredIDs, fixture.CADEvolveID)
	}
	selectionHash, err := shared.SHA256Canonical(selection)
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	balance, err := shared.LoadBalancePolicy(options.Balance)
	if err != nil {
		return iocontracts.RunManifest{}, &UsageError{Message: err.Error()}
	}
	checks, err := shared.LoadCheckPolicy(options.Checks)
	if err != nil {
		return iocontracts.RunManifest{}, &UsageError{Message: err.Error()}
	}
	prompts, err := shared.LoadPromptTemplates(options.Prompts)
	if err != nil {
		return iocontracts.RunManifest{}, &UsageError{Message: err.Error()}
	}
	toleranceVersion, tolerancePolicy, toleranceFileHash, tolerancePolicyHash, err := shared.LoadTolerancePolicy(options.TolerancePolicy)
	if err != nil {
		return iocontracts.RunManifest{}, &UsageError{Message: err.Error()}
	}
	scopeConstants, scopeConstantsVersion, scopeConstantsHash, err := shared.LoadScopeConstants(options.ScopeConstants)
	if err != nil {
		return iocontracts.RunManifest{}, &UsageError{Message: err.Error()}
	}
	if scopeConstants.ImplementationScope != string(options.Scope) {
		return iocontracts.RunManifest{}, &UsageError{Message: fmt.Sprintf(
			"scope constants implementation_scope is %q, run scope is %q",
			scopeConstants.ImplementationScope, options.Scope,
		)}
	}
	balanceRef, err := shared.PolicyFileRefFrom(options.Balance, balance.Version)
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	checksRef, err := shared.PolicyFileRefFrom(options.Checks, checks.Version)
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	promptsRef, err := shared.PromptFileRefFrom(options.Prompts, prompts.Version)
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	toleranceRef := iocontracts.TolerancePolicyFileRef{SHA256: toleranceFileHash}

	var benchmark *iocontracts.ExternalBenchmark
	if options.ExternalBenchmark != "" {
		hash, err := shared.SHA256File(options.ExternalBenchmark)
		if err != nil {
			return iocontracts.RunManifest{}, &UsageError{Message: err.Error()}
		}
		benchmark = &iocontracts.ExternalBenchmark{
			URI:              options.ExternalBenchmark,
			ID:               options.ExternalBenchmarkID,
			Revision:         options.ExternalBenchmarkRevision,
			Split:            options.ExternalBenchmarkSplit,
			ProgramSetSHA256: hash,
		}
	}
	supportFixtures, err := loadSupportFixturesFrom(coverageFixtures)
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	environment := executionEnvironment()
	manifest := iocontracts.RunManifest{
		SchemaVersion:             iocontracts.RunManifestSchemaVersion,
		GeneratorVersion:          shared.GeneratorVersion,
		ImplementationScope:       options.Scope,
		RunMode:                   mode,
		DevSample:                 sample,
		MaxTaskReasoningStepCount: balance.MaxPlanStep(),
		ExternalDataset: iocontracts.ExternalDatasetRef{
			URI:           options.ExternalDataset,
			Revision:      options.ExternalDatasetRevision,
			SchemaVersion: "cadevolve-parquet-v1",
		},
		Selection:              iocontracts.SelectionRef{Policy: selection, PolicySHA256: selectionHash},
		PlanSeed:               *options.PlanSeed,
		ReleaseSeed:            *options.ReleaseSeed,
		JournalShardCount:      options.ShardCount,
		ExternalBenchmark:      benchmark,
		SupportFixtures:        supportFixtures,
		ComponentVersions:      componentVersions(),
		ExecutionEnvironment:   environment,
		TolerancePolicy:        tolerancePolicy,
		TolerancePolicyVersion: toleranceVersion,
		TolerancePolicySHA256:  tolerancePolicyHash,
		PolicyFiles: iocontracts.PolicyFiles{
			Balance:        balanceRef,
			Checks:         checksRef,
			Prompts:        promptsRef,
			Tolerance:      toleranceRef,
			ScopeConstants: iocontracts.PolicyFileRef{Version: scopeConstantsVersion, SHA256: scopeConstantsHash},
		},
	}
	runID, err := shared.RunID(manifest.Identity())
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	manifest.RunID = runID
	return manifest, nil
}

func componentVersions() iocontracts.ComponentVersions {
	return iocontracts.ComponentVersions{
		MetadataReader:                    "2",
		Selection:                         "5",
		Fetcher:                           "2",
		Normalization:                     "1",
		ExternalDatasetManifestSchema:     "1",
		ExternalBenchmarkProgramSetSchema: "1",
		ASTExtractor:                      "2",
		RuntimeExtractor:                  "7",
		Canonicalization:                  iocontracts.CanonicalizationVersion,
		GraphBuilder:                      "8",
		Planner:                           "1",
		Constructor:                       construct_task_definitions.ConstructorVersion,
		SupportDerivation:                 "1",
		DeficitController:                 "1",
		Renderer:                          render_prompt_and_choices.RendererVersion,
		Exporter:                          "1",
		GraphSchema:                       build_cad_graph.GraphSchemaVersion,
		TaskDefinitionSchema:              construct_task_definitions.TaskDefinitionSchemaVersion,
		ReleaseSchema:                     "cadqa-release-v2",
		CadQuery:                          "2.8.0",
		OCP:                               "7.8.0",
		Python:                            detectPythonVersion(),
		Go:                                runtime.Version(),
	}
}

func executionEnvironment() iocontracts.ExecutionEnvironment {
	return iocontracts.ExecutionEnvironment{
		OSArch:             runtime.GOOS + "/" + runtime.GOARCH,
		TimeoutSeconds:     60,
		MemoryLimitBytes:   2 * 1024 * 1024 * 1024,
		WorkerPreload:      true,
		WorkerRequestLimit: shared.DefaultWorkerRequestLimit,
	}
}

func resolveRunDirectory(
	options RunOptions,
	manifest iocontracts.RunManifest,
) (string, iocontracts.RunManifest, func() error, error) {
	if options.RunDir != "" {
		number, err := shared.RunNumberFromDirectory(options.RunDir)
		if err != nil {
			return "", manifest, nil, &UsageError{Message: err.Error()}
		}
		stored, err := shared.ReadRunManifest(options.RunDir)
		if err != nil {
			return "", manifest, nil, &BlockedError{Message: err.Error()}
		}
		if stored.RunID != manifest.RunID {
			changed := shared.RunIdentityDifference(stored, manifest)
			if changed == "" {
				changed = "run_id"
			}
			return "", manifest, nil, &BlockedError{Message: fmt.Sprintf(
				"--run-dir %s does not match the request: %s differs (stored run_id %s, requested %s)",
				options.RunDir, changed, stored.RunID, manifest.RunID,
			)}
		}
		if stored.RunNumber != number {
			return "", manifest, nil, &BlockedError{
				Message: fmt.Sprintf("run manifest run_number %d does not match directory %s", stored.RunNumber, options.RunDir),
			}
		}
		return options.RunDir, stored, func() error { return nil }, nil
	}

	dir, number, existing, release, err := shared.AllocateRunDirectoryForID(options.RunsRoot, manifest.RunID, !options.NewRun)
	if err != nil {
		return "", manifest, nil, &BlockedError{Message: err.Error()}
	}
	if existing {
		if err := release(); err != nil {
			return "", manifest, nil, &BlockedError{Message: err.Error()}
		}
		return dir, manifest, func() error { return nil }, nil
	}
	manifest.RunNumber = number
	if err := shared.WriteRunManifest(dir, manifest); err != nil {
		_ = release()
		return "", manifest, nil, &BlockedError{Message: err.Error()}
	}
	if err := release(); err != nil {
		return "", manifest, nil, &BlockedError{Message: err.Error()}
	}
	return dir, manifest, func() error { return nil }, nil
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func detectPythonVersion() string {
	python := os.Getenv("CADQA_PYTHON")
	if python == "" {
		python = "python3"
	}
	output, err := exec.Command(
		python, "-c",
		"import sys; print(f'{sys.version_info.major}.{sys.version_info.minor}.{sys.version_info.micro}')",
	).Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(output))
}

// isInterrupted reports whether the first SIGINT has arrived.
func isInterrupted(interrupt <-chan struct{}) bool {
	select {
	case <-interrupt:
		return true
	default:
		return false
	}
}

// watchInterrupt lets an in-flight unit run for its shutdown budget after the
// first SIGINT, then cancels the context of that pipeline stage. A completed
// pipeline stage closes done first, so a normal finish never cancels anything.
func watchInterrupt(
	interrupt <-chan struct{},
	done <-chan struct{},
	budget time.Duration,
	cancel context.CancelFunc,
) {
	if interrupt == nil {
		return
	}
	select {
	case <-interrupt:
	case <-done:
		return
	}
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-timer.C:
		cancel()
	case <-done:
	}
}
