package run

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
	construct_task_definitions "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03b-construct-task-definitions"
)

// pipelineStageResult is one pipeline stage's aggregate result.
type pipelineStageResult struct {
	UnitCount       int
	RowCount        int64
	FailureCount    int
	FlushCount      int
	UnitsReused     int
	UnitsRecomputed int
	MemoHits        int
	MemoSearches    int
	Outputs         map[string]string
}

// environment is the per-run orchestration state.
type environment struct {
	runDir   string
	manifest iocontracts.RunManifest
	options  RunOptions
	logger   *slog.Logger
	cache    shared.Cache
	// scopeConstants is the typed record the graph limits and probe constants
	// come from. It is loaded once per run from the policy file named in the
	// manifest.
	scopeConstants shared.ScopeConstants
	// invalidationRules are the declared dev cache rules this run reads. They
	// are a work list, not content: they never enter a unit identity.
	invalidationRules []invalidationRule
	// committedPartsDirectory and committedFailuresDirectory are set while a
	// forced append-only pipeline stage runs: the live directories are moved
	// aside, so that pipeline stage reads the committed rows and part layout from
	// the backup.
	committedPartsDirectory    string
	committedFailuresDirectory string
	// committedPlanPartsDirectory is set while a forced 03a pass recomputes the
	// plan. The live parts are moved aside, so the committed revisions are read
	// from the backup to reproduce the committed family assignment.
	committedPlanPartsDirectory string
	// topUp is the `--add-tasks` decision: the plan revision the run appends
	// before it continues through 03b, 03d, 04, and 05.
	topUp *topUpPlan
}

// flushPolicy is the run's Parquet commit cadence for stages that hold rows.
func (e *environment) flushPolicy() shared.FlushPolicy {
	return shared.FlushPolicy{Interval: e.options.FlushInterval, Rows: e.options.FlushRows}
}

// cadqueryScopeConstants are the scope-record numbers 02b and 02c read.
type cadqueryScopeConstants struct {
	maxStateEntities         int
	maxAnchorClassSize       int
	probeGridMM              float64
	probeSamplingToleranceMM float64
	probeOffsetLimitMM       float64
	probeAttemptLimit        int
}

// cadqueryScopeConstants reads the state and reference-class bounds, and the
// four probe constants, from the run's scope record.
func (e *environment) cadqueryScopeConstants() (cadqueryScopeConstants, error) {
	maxStateEntities, err := e.scopeConstants.MaxStateEntities()
	if err != nil {
		return cadqueryScopeConstants{}, err
	}
	maxAnchorClassSize, err := e.scopeConstants.MaxAnchorClassSize()
	if err != nil {
		return cadqueryScopeConstants{}, err
	}
	probeGridMM, err := e.scopeConstants.ProbeGridMM()
	if err != nil {
		return cadqueryScopeConstants{}, err
	}
	probeSamplingToleranceMM, err := e.scopeConstants.ProbeSamplingToleranceMM()
	if err != nil {
		return cadqueryScopeConstants{}, err
	}
	probeOffsetLimitMM, err := e.scopeConstants.ProbeOffsetLimitMM()
	if err != nil {
		return cadqueryScopeConstants{}, err
	}
	probeAttemptLimit, err := e.scopeConstants.ProbeAttemptLimit()
	if err != nil {
		return cadqueryScopeConstants{}, err
	}
	return cadqueryScopeConstants{
		maxStateEntities:         maxStateEntities,
		maxAnchorClassSize:       maxAnchorClassSize,
		probeGridMM:              probeGridMM,
		probeSamplingToleranceMM: probeSamplingToleranceMM,
		probeOffsetLimitMM:       probeOffsetLimitMM,
		probeAttemptLimit:        probeAttemptLimit,
	}, nil
}

func (e *environment) flushIntervalMilliseconds() int {
	return int(e.options.FlushInterval / time.Millisecond)
}

func (e *environment) flushRows() int {
	return int(e.options.FlushRows)
}

func newEnvironment(
	runDir string,
	manifest iocontracts.RunManifest,
	options RunOptions,
	logger *slog.Logger,
) (*environment, error) {
	cacheRoot := options.CacheDir
	if cacheRoot == "" {
		cacheRoot = filepath.Join(options.RunsRoot, "cache")
	}
	scopeConstants, _, _, err := shared.LoadScopeConstants(options.ScopeConstants)
	if err != nil {
		return nil, err
	}
	rules, err := loadInvalidations(options.Invalidations)
	if err != nil {
		return nil, err
	}
	return &environment{
		runDir:            runDir,
		manifest:          manifest,
		options:           options,
		logger:            logger,
		cache:             shared.Cache{Root: cacheRoot, Disabled: options.NoCache},
		scopeConstants:    scopeConstants,
		invalidationRules: rules,
	}, nil
}

func (e *environment) selectedStages() []iocontracts.PipelineStageStem {
	from, to := e.options.rangeBounds()
	fromIndex, _ := selectableIndex(from)
	toIndex, _ := selectableIndex(to)
	// A dry run plans 02b and stops there, whatever --to asks for.
	if e.options.DryRun {
		toIndex, _ = selectableIndex(iocontracts.Stem02bExecuteCadQuery)
		if fromIndex > toIndex {
			return nil
		}
	}
	return append([]iocontracts.PipelineStageStem{}, iocontracts.SelectableStages[fromIndex:toIndex+1]...)
}

// prerequisiteStages is the DAG edges before each selectable pipeline stage.
var prerequisiteStages = map[iocontracts.PipelineStageStem][]iocontracts.PipelineStageStem{
	iocontracts.Stem01aReadCADEvolveMetadata: nil,
	iocontracts.Stem01bSelectProgramPool:     {iocontracts.Stem01aReadCADEvolveMetadata},
	iocontracts.Stem01cFetchProgramPool:      {iocontracts.Stem01bSelectProgramPool},
	iocontracts.Stem01dNormalizePrograms:     {iocontracts.Stem01cFetchProgramPool},
	iocontracts.Stem01eWriteExternalDatasetManifest: {
		iocontracts.Stem01aReadCADEvolveMetadata,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
	},
	iocontracts.Stem02aExtractCadQueryAST: {iocontracts.Stem01dNormalizePrograms},
	iocontracts.Stem02bExecuteCadQuery:    {iocontracts.Stem02aExtractCadQueryAST},
	iocontracts.Stem02cBuildCADGraph:      {iocontracts.Stem02aExtractCadQueryAST, iocontracts.Stem02bExecuteCadQuery},
	iocontracts.Stem03aAllocateTaskQuotas: {
		iocontracts.Stem02cBuildCADGraph,
		iocontracts.Stem01aReadCADEvolveMetadata,
		iocontracts.Stem01bSelectProgramPool,
	},
	iocontracts.Stem03bConstructTaskDefinitions: {
		iocontracts.Stem03aAllocateTaskQuotas,
		iocontracts.Stem02cBuildCADGraph,
	},
	iocontracts.Stem03dSelectReleaseTasks: {
		iocontracts.Stem03aAllocateTaskQuotas,
		iocontracts.Stem03bConstructTaskDefinitions,
	},
	iocontracts.Stem04RenderPromptAndChoices: {
		iocontracts.Stem03bConstructTaskDefinitions,
		iocontracts.Stem03dSelectReleaseTasks,
		iocontracts.Stem01dNormalizePrograms,
	},
	iocontracts.Stem05ValidateAndExportRelease: {iocontracts.Stem04RenderPromptAndChoices},
}

func (e *environment) checkPrerequisites() error {
	for _, pipelineStage := range e.selectedStages() {
		for _, prerequisite := range prerequisiteStages[pipelineStage] {
			if slices.Contains(e.selectedStages(), prerequisite) {
				continue
			}
			identity, err := e.pipelineStageIdentity(prerequisite)
			if err != nil {
				return err
			}
			marker, err := shared.ReadPipelineStageMarker(e.runDir, prerequisite)
			if err != nil {
				return &BlockedError{Message: err.Error()}
			}
			complete, err := shared.VerifyPipelineStageMarker(e.runDir, marker, identity)
			if err != nil {
				return &BlockedError{Message: err.Error()}
			}
			if !complete {
				return &UsageError{Message: fmt.Sprintf(
					"pipeline stage %s requires a complete %s", pipelineStage, prerequisite,
				)}
			}
		}
	}
	return nil
}

type pipelineStageIdentityDocument struct {
	PipelineStage     iocontracts.PipelineStageStem `json:"pipeline_stage"`
	SchemaVersion     string                        `json:"schema_version"`
	InputHashes       map[string]string             `json:"input_hashes"`
	ComponentVersions map[string]string             `json:"component_versions"`
	PolicyHashes      map[string]string             `json:"policy_hashes"`
}

func (e *environment) pipelineStageIdentity(pipelineStage iocontracts.PipelineStageStem) (iocontracts.Sha256, error) {
	inputs, err := e.pipelineStageInputs(pipelineStage)
	if err != nil {
		return "", err
	}
	if pipelineStage == iocontracts.Stem02cBuildCADGraph {
		// The graph rule set is part of every unit's graph identity. Without it
		// here a rule-table bump leaves the completed stage marker valid and the
		// resume skips 02c, so the run keeps graphs built by the old rules.
		inputs["graph_rule_set_version"] = build_cad_graph.GraphRuleSetVersion
	}
	policyHashes := pipelineStagePolicyHashes(pipelineStage, e.manifest)
	document := pipelineStageIdentityDocument{
		PipelineStage:     pipelineStage,
		SchemaVersion:     pipelineStageSchemaVersion(pipelineStage),
		InputHashes:       inputs,
		ComponentVersions: pipelineStageComponentVersions(pipelineStage, e.manifest.ComponentVersions),
		PolicyHashes:      policyHashes,
	}
	return shared.SHA256Canonical(document)
}

// pipelineStageInputs returns the run-level inputs one pipeline stage's identity
// names, plus the hashes of its prerequisite parts. The `01a`-`02a` identities
// name only what their rows read ([run-contract.md#6]); a release seed, a plan
// seed, or an unrelated component version does not re-run a pipeline stage whose rows
// cannot change.
func (e *environment) pipelineStageInputs(pipelineStage iocontracts.PipelineStageStem) (map[string]string, error) {
	inputs := map[string]string{}
	if pipelineStageNarrowsToContractInputs(pipelineStage) {
		// `01d` and `02a` are sharded, and their shard cache key is the
		// identity plus the shard index. Two shard counts would collide on
		// `shard-00`, so the count stays until the shard key is the shard's
		// sorted unit identities ([DS-ADR-08]).
		switch pipelineStage {
		case iocontracts.Stem01aReadCADEvolveMetadata:
			inputs["external_dataset_revision"] = e.manifest.ExternalDataset.Revision
			inputs["external_dataset_schema"] = e.manifest.ExternalDataset.SchemaVersion
		case iocontracts.Stem01cFetchProgramPool:
			inputs["external_dataset_revision"] = e.manifest.ExternalDataset.Revision
		case iocontracts.Stem01bSelectProgramPool:
			inputs["selection_policy_sha256"] = string(e.manifest.Selection.PolicySHA256)
		case iocontracts.Stem01dNormalizePrograms, iocontracts.Stem02aExtractCadQueryAST:
			inputs["journal_shard_count"] = fmt.Sprintf("%d", e.manifest.JournalShardCount)
		}
	} else {
		inputs["external_dataset_revision"] = e.manifest.ExternalDataset.Revision
		inputs["external_dataset_uri"] = e.manifest.ExternalDataset.URI
		inputs["external_dataset_schema"] = e.manifest.ExternalDataset.SchemaVersion
		inputs["plan_seed"] = fmt.Sprintf("%d", e.manifest.PlanSeed)
		inputs["release_seed"] = fmt.Sprintf("%d", e.manifest.ReleaseSeed)
		inputs["journal_shard_count"] = fmt.Sprintf("%d", e.manifest.JournalShardCount)
		inputs["implementation_scope"] = string(e.manifest.ImplementationScope)
		inputs["selection_policy_sha256"] = string(e.manifest.Selection.PolicySHA256)
	}
	for _, prerequisite := range prerequisiteStages[pipelineStage] {
		if pipelineStage == iocontracts.Stem04RenderPromptAndChoices &&
			prerequisite == iocontracts.Stem03dSelectReleaseTasks {
			// The explicit release-selection task-set hash below names the
			// only 03d output 04 reads. Hashing the whole selection record would
			// re-render a plan revision that selects the same tasks.
			continue
		}
		hash, err := e.pipelineStagePartsHash(prerequisite)
		if err != nil {
			return nil, err
		}
		inputs[string(prerequisite)] = string(hash)
	}
	if pipelineStage == iocontracts.Stem02bExecuteCadQuery {
		environmentHash, err := shared.SHA256Canonical(e.manifest.ExecutionEnvironment)
		if err != nil {
			return nil, err
		}
		inputs["execution_environment"] = string(environmentHash)
	}
	if pipelineStage == iocontracts.Stem03dSelectReleaseTasks {
		// The live target ledger is not a run input: run.json is written before
		// 03a creates it. It names the selection instead
		// (run-contract.md#912-scheduler-inputs). The hash covers the rows the
		// selection reads, not the controller's audit sequence.
		hash, err := e.targetLedgerIdentityHash()
		if err != nil {
			return nil, err
		}
		inputs["target_ledger_sha256"] = string(hash)
	}
	if pipelineStage == iocontracts.Stem04RenderPromptAndChoices {
		// 04 renders the 03d selected set. A plan revision that selects the same
		// tasks must not re-render them, so the identity names the set, not the
		// whole selection record.
		hash, err := e.releaseSelectionTaskSetHash()
		if err != nil {
			return nil, err
		}
		inputs["release_selection_task_set_sha256"] = string(hash)
	}
	return inputs, nil
}

// pipelineStageNarrowsToContractInputs reports whether a pipeline stage's
// identity names only the inputs its rows read, per the `run-contract.md#6`
// table. The later stages keep the full run-level input set until their rows are
// audited the same way.
func pipelineStageNarrowsToContractInputs(pipelineStage iocontracts.PipelineStageStem) bool {
	switch pipelineStage {
	case iocontracts.Stem01aReadCADEvolveMetadata,
		iocontracts.Stem01bSelectProgramPool,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem01eWriteExternalDatasetManifest,
		iocontracts.Stem02aExtractCadQueryAST:
		return true
	default:
		return false
	}
}

// pipelineStageComponentVersions returns the component versions whose code one
// pipeline stage reads. A version bump that cannot change its rows does not
// re-run it.
func pipelineStageComponentVersions(
	pipelineStage iocontracts.PipelineStageStem,
	versions iocontracts.ComponentVersions,
) map[string]string {
	switch pipelineStage {
	case iocontracts.Stem01aReadCADEvolveMetadata:
		return map[string]string{"metadata_reader": versions.MetadataReader}
	case iocontracts.Stem01bSelectProgramPool:
		return map[string]string{"selection": versions.Selection}
	case iocontracts.Stem01cFetchProgramPool:
		return map[string]string{"fetcher": versions.Fetcher}
	case iocontracts.Stem01dNormalizePrograms:
		return map[string]string{"normalization": versions.Normalization}
	case iocontracts.Stem01eWriteExternalDatasetManifest:
		return map[string]string{
			"external_dataset_manifest_schema": versions.ExternalDatasetManifestSchema,
		}
	case iocontracts.Stem02aExtractCadQueryAST:
		return map[string]string{
			"ast_extractor":    versions.ASTExtractor,
			"canonicalization": versions.Canonicalization,
		}
	default:
		return componentVersionMap(versions)
	}
}

// pipelineStagePolicyHashes returns the policy-file hashes the run-contract
// identity table names for one pipeline stage. A pipeline stage that does not
// read a policy file is not invalidated by a change to it.
func pipelineStagePolicyHashes(pipelineStage iocontracts.PipelineStageStem, manifest iocontracts.RunManifest) map[string]string {
	hashes := map[string]string{}
	switch pipelineStage {
	case iocontracts.Stem02bExecuteCadQuery:
		hashes["scope_constants"] = string(manifest.PolicyFiles.ScopeConstants.SHA256)
	case iocontracts.Stem02cBuildCADGraph:
		hashes["scope_constants"] = string(manifest.PolicyFiles.ScopeConstants.SHA256)
		hashes["tolerance"] = string(manifest.PolicyFiles.Tolerance.SHA256)
		hashes["tolerance_policy"] = string(manifest.TolerancePolicySHA256)
	case iocontracts.Stem03aAllocateTaskQuotas:
		hashes["balance"] = string(manifest.PolicyFiles.Balance.SHA256)
		hashes["scope_constants"] = string(manifest.PolicyFiles.ScopeConstants.SHA256)
	case iocontracts.Stem04RenderPromptAndChoices:
		hashes["prompts"] = string(manifest.PolicyFiles.Prompts.SHA256)
	case iocontracts.Stem05ValidateAndExportRelease:
		hashes["balance"] = string(manifest.PolicyFiles.Balance.SHA256)
		hashes["checks"] = string(manifest.PolicyFiles.Checks.SHA256)
		hashes["prompts"] = string(manifest.PolicyFiles.Prompts.SHA256)
		hashes["scope_constants"] = string(manifest.PolicyFiles.ScopeConstants.SHA256)
	}
	return hashes
}

func (e *environment) pipelineStagePartsHash(pipelineStage iocontracts.PipelineStageStem) (iocontracts.Sha256, error) {
	set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
	if err != nil {
		return "", err
	}
	return shared.HashParts(set.SuccessParts)
}

func pipelineStageSchemaVersion(pipelineStage iocontracts.PipelineStageStem) string {
	switch pipelineStage {
	case iocontracts.Stem02aExtractCadQueryAST:
		return iocontracts.ASTSchemaVersion
	case iocontracts.Stem02bExecuteCadQuery:
		return iocontracts.RuntimeSchemaVersion
	case iocontracts.Stem02cBuildCADGraph:
		return build_cad_graph.GraphSchemaVersion
	case iocontracts.Stem03bConstructTaskDefinitions:
		return construct_task_definitions.TaskDefinitionSchemaVersion
	case iocontracts.Stem05ValidateAndExportRelease:
		return "cadqa-release-v2"
	default:
		return "1"
	}
}

func componentVersionMap(versions iocontracts.ComponentVersions) map[string]string {
	return map[string]string{
		"metadata_reader":                       versions.MetadataReader,
		"selection":                             versions.Selection,
		"fetcher":                               versions.Fetcher,
		"normalization":                         versions.Normalization,
		"external_dataset_manifest_schema":      versions.ExternalDatasetManifestSchema,
		"external_benchmark_program_set_schema": versions.ExternalBenchmarkProgramSetSchema,
		"ast_extractor":                         versions.ASTExtractor,
		"runtime_extractor":                     versions.RuntimeExtractor,
		"canonicalization":                      versions.Canonicalization,
		"graph_builder":                         versions.GraphBuilder,
		"planner":                               versions.Planner,
		"constructor":                           versions.Constructor,
		"support_derivation":                    versions.SupportDerivation,
		"deficit_controller":                    versions.DeficitController,
		"renderer":                              versions.Renderer,
		"exporter":                              versions.Exporter,
		"graph_schema":                          versions.GraphSchema,
		"task_definition_schema":                versions.TaskDefinitionSchema,
		"release_schema":                        versions.ReleaseSchema,
		"cadquery":                              versions.CadQuery,
		"ocp":                                   versions.OCP,
		"python":                                versions.Python,
		"go":                                    versions.Go,
	}
}

// runPipelineStageWithForce runs one pipeline stage and, when forced, checks that the recompute
// is byte-identical to the committed parts.
func (e *environment) runPipelineStageWithForce(
	ctx context.Context,
	pipelineStage iocontracts.PipelineStageStem,
	forced bool,
) (pipelineStageResult, error) {
	marker, err := shared.ReadPipelineStageMarker(e.runDir, pipelineStage)
	if err != nil {
		return pipelineStageResult{}, err
	}
	if !forced || marker == nil {
		if err := e.removeStaleParts(pipelineStage); err != nil {
			return pipelineStageResult{}, err
		}
		return e.runPipelineStage(ctx, pipelineStage)
	}
	if pipelineStage == iocontracts.Stem05ValidateAndExportRelease {
		return e.forceRelease(ctx, pipelineStage, marker)
	}

	partsDir := shared.PipelineStagePartsDirectory(e.runDir, pipelineStage)
	failuresDir := shared.PipelineStageFailuresDirectory(e.runDir, pipelineStage)
	backupParts := partsDir + ".force-backup"
	backupFailures := failuresDir + ".force-backup"
	for _, pair := range [][2]string{{partsDir, backupParts}, {failuresDir, backupFailures}} {
		if _, err := os.Stat(pair[0]); err == nil {
			if err := os.Rename(pair[0], pair[1]); err != nil {
				return pipelineStageResult{}, fmt.Errorf("back up forced pipeline stage: %w", err)
			}
		}
	}
	restore := func() {
		_ = os.RemoveAll(partsDir)
		_ = os.RemoveAll(failuresDir)
		_ = os.Rename(backupParts, partsDir)
		_ = os.Rename(backupFailures, failuresDir)
	}

	restoreCommitted := func() {}
	if appendOnlyPipelineStage(pipelineStage) {
		e.committedPartsDirectory = backupParts
		e.committedFailuresDirectory = backupFailures
		restoreCommitted = func() {
			e.committedPartsDirectory = ""
			e.committedFailuresDirectory = ""
		}
	}
	restoreCommittedPlan := func() {}
	if pipelineStage == iocontracts.Stem03aAllocateTaskQuotas {
		e.committedPlanPartsDirectory = backupParts
		restoreCommittedPlan = func() {
			e.committedPlanPartsDirectory = ""
		}
	}
	result, runErr := e.runPipelineStage(ctx, pipelineStage)
	restoreCommittedPlan()
	restoreCommitted()
	if runErr != nil {
		restore()
		return pipelineStageResult{}, runErr
	}
	set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
	if err != nil {
		restore()
		return pipelineStageResult{}, err
	}
	newHash, err := shared.HashParts(set.SuccessParts)
	if err != nil {
		restore()
		return pipelineStageResult{}, err
	}
	committedParts, err := listPartPaths(backupParts)
	if err != nil {
		restore()
		return pipelineStageResult{}, err
	}
	committedHash, err := shared.HashParts(committedParts)
	if err != nil {
		restore()
		return pipelineStageResult{}, err
	}
	if committedHash == newHash {
		_ = os.RemoveAll(backupParts)
		_ = os.RemoveAll(backupFailures)
		return result, nil
	}
	// The recompute differs from the committed bytes. Unless it reproduces the
	// accepted artifact and the committed set is corrupt or incomplete, that is
	// a determinism failure: a valid but altered part must abort.
	if newHash != marker.PartsSHA256 {
		restore()
		return pipelineStageResult{}, fmt.Errorf(
			"forced recompute of %s produced different parts (%s, was %s)",
			pipelineStage, newHash, marker.PartsSHA256,
		)
	}
	corrupt, corruptErr := firstCorruptPart(backupParts)
	if corruptErr != nil {
		restore()
		return pipelineStageResult{}, corruptErr
	}
	if corrupt == "" && len(committedParts) == marker.PartCount {
		restore()
		return pipelineStageResult{}, fmt.Errorf(
			"forced recompute of %s found a valid but altered committed part set",
			pipelineStage,
		)
	}
	if corrupt != "" {
		e.logger.Warn("replacing a corrupt part", "pipeline_stage", pipelineStage, "part", corrupt)
	}
	_ = os.RemoveAll(backupParts)
	_ = os.RemoveAll(backupFailures)
	return result, nil
}

// forceRelease recomputes 05 around its release directory. The previous release
// is moved aside so the exporter can write the same release id; the new
// release.parquet must match the committed one byte for byte, unless the
// committed release is corrupt, which the force replaces.
func (e *environment) forceRelease(
	ctx context.Context,
	pipelineStage iocontracts.PipelineStageStem,
	marker *iocontracts.PipelineStageCompletionMarker,
) (pipelineStageResult, error) {
	releaseID := marker.Outputs["release_id"]
	if releaseID == "" {
		return e.runPipelineStage(ctx, pipelineStage)
	}
	releaseRoot := filepath.Join(e.runDir, "release")
	releasePath := filepath.Join(releaseRoot, releaseID)
	backup := filepath.Join(releaseRoot, ".force-backup-"+releaseID)
	if err := os.RemoveAll(backup); err != nil {
		return pipelineStageResult{}, err
	}
	existing := false
	if _, err := os.Stat(releasePath); err == nil {
		if err := os.Rename(releasePath, backup); err != nil {
			return pipelineStageResult{}, fmt.Errorf("back up release %s: %w", releaseID, err)
		}
		existing = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return pipelineStageResult{}, err
	}
	result, runErr := e.runPipelineStage(ctx, pipelineStage)
	if runErr != nil {
		_ = os.RemoveAll(releasePath)
		if existing {
			_ = os.Rename(backup, releasePath)
		}
		return pipelineStageResult{}, runErr
	}
	if !existing {
		return result, nil
	}
	newHash, newErr := shared.SHA256File(filepath.Join(releasePath, "release.parquet"))
	oldHash, oldErr := shared.SHA256File(filepath.Join(backup, "release.parquet"))
	if newErr == nil && oldErr == nil && newHash == oldHash {
		_ = os.RemoveAll(backup)
		return result, nil
	}
	if oldErr != nil {
		e.logger.Warn("replacing a corrupt release", "pipeline_stage", pipelineStage, "release", releaseID)
		_ = os.RemoveAll(backup)
		return result, nil
	}
	_ = os.RemoveAll(releasePath)
	_ = os.Rename(backup, releasePath)
	return pipelineStageResult{}, fmt.Errorf(
		"forced recompute of %s produced different release bytes", pipelineStage,
	)
}

// listPartPaths lists the committed part paths directly under a parts
// directory. A missing directory is an empty set.
func listPartPaths(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, filepath.Join(directory, entry.Name()))
	}
	return paths, nil
}

// firstCorruptPart returns the first backed-up part that does not parse. An
// empty result means every committed part is structurally valid.
func firstCorruptPart(partsDir string) (string, error) {
	entries, err := os.ReadDir(partsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	for _, entry := range entries {
		path := filepath.Join(partsDir, entry.Name())
		if err := shared.ValidatePart(path); err != nil {
			return path, nil
		}
	}
	return "", nil
}

func (e *environment) writeMarker(
	pipelineStage iocontracts.PipelineStageStem,
	identity iocontracts.Sha256,
	result pipelineStageResult,
) error {
	set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
	if err != nil {
		return err
	}
	partsHash, err := shared.HashParts(set.SuccessParts)
	if err != nil {
		return err
	}
	var failureHash *iocontracts.Sha256
	if len(set.FailureParts) > 0 {
		hash, err := shared.HashParts(set.FailureParts)
		if err != nil {
			return err
		}
		failureHash = &hash
	}
	outputs := result.Outputs
	if outputs == nil {
		outputs = map[string]string{}
	}
	return shared.WritePipelineStageMarker(e.runDir, iocontracts.PipelineStageCompletionMarker{
		PipelineStage:               pipelineStage,
		PipelineStageIdentitySHA256: identity,
		PartsSHA256:                 partsHash,
		PartCount:                   len(set.SuccessParts),
		RowCount:                    result.RowCount,
		FailurePartsSHA256:          failureHash,
		FailureCount:                result.FailureCount,
		Outputs:                     outputs,
		Complete:                    true,
	})
}

// appendOnlyPipelineStage reports whether a pipeline stage appends a revision
// part instead of rewriting a shard (DS-ADR-07).
func appendOnlyPipelineStage(pipelineStage iocontracts.PipelineStageStem) bool {
	switch pipelineStage {
	case iocontracts.Stem03bConstructTaskDefinitions, iocontracts.Stem04RenderPromptAndChoices:
		return true
	default:
		return false
	}
}

// runPipelineStage dispatches one pipeline stage. The per-pipeline stage bodies live in
// stage_wiring.go.
func (e *environment) runPipelineStage(ctx context.Context, pipelineStage iocontracts.PipelineStageStem) (pipelineStageResult, error) {
	return e.runPipelineStageImpl(ctx, pipelineStage)
}

// ensure errors is used by future pipeline stage wiring.
var _ = errors.New

// interruptBudget is how long the first SIGINT lets an in-flight unit finish.
// A 02b unit is one program execution, so its own execution timeout bounds it;
// every other unit is bounded by the flush interval (run-contract.md#43-async-writer).
func (e *environment) interruptBudget(pipelineStage iocontracts.PipelineStageStem) time.Duration {
	if pipelineStage == iocontracts.Stem02bExecuteCadQuery {
		if timeout := time.Duration(e.manifest.ExecutionEnvironment.TimeoutSeconds) * time.Second; timeout > 0 {
			return timeout
		}
	}
	return e.flushPolicy().Interval
}

// removeStaleParts deletes this pipeline stage's own parts whose identity no
// longer matches the current one. Resume recomputes those units; a part with
// the current identity is valid partial progress and is kept. A stale part left
// in place would otherwise be hashed into the next completion marker and read
// by the next pipeline stage.
//
// 03b and 04 are append-only: a part from an earlier revision holds accepted
// rows, so it is never stale work. Their row-level resume decides what to
// recompute (DS-ADR-07), and the completion marker covers the whole union.
func (e *environment) removeStaleParts(pipelineStage iocontracts.PipelineStageStem) error {
	if appendOnlyPipelineStage(pipelineStage) {
		return nil
	}
	identity := e.pipelineStageIdentityValue(pipelineStage)
	set, err := shared.ScanPipelineStageParts(e.runDir, pipelineStage)
	if err != nil {
		return err
	}
	if pipelineStage == iocontracts.Stem02aExtractCadQueryAST || pipelineStage == iocontracts.Stem02cBuildCADGraph {
		// 02a and 02c now carry their failure rows inside the shard part. A
		// standalone failure part from the earlier layout is superseded; the
		// pipeline stage rebuilds a part that lacks the in-part table.
		if err := e.removeLegacyFailureParts(pipelineStage); err != nil {
			return err
		}
		if pipelineStage == iocontracts.Stem02cBuildCADGraph {
			// A 02c success part is keyed by the shard's sorted unit identities
			// and swept by the 02c pass itself.
			return nil
		}
		set.FailureParts = nil
	}
	// 02b writes one part per program and records that program's unit identity,
	// not the identity of its pipeline stage: the unit is what the cache key names, and
	// an unrelated version bump must not delete a capture whose inputs are
	// unchanged. Staleness is therefore checked against the unit identity.
	acceptedAST := map[string]astAcceptedProgram{}
	if pipelineStage == iocontracts.Stem02bExecuteCadQuery {
		acceptedAST, err = e.astAcceptedPrograms()
		if err != nil {
			return err
		}
	}
	parts := append(append([]string{}, set.SuccessParts...), set.FailureParts...)
	for _, part := range parts {
		metadata, err := shared.ReadPartMetadata(part)
		if err != nil {
			return err
		}
		expected := string(identity)
		if pipelineStage == iocontracts.Stem02bExecuteCadQuery {
			unitKey := metadata["cadqa.unit_key"]
			if unitKey == "" {
				unitKey = filepath.Base(part)
			}
			ast := acceptedAST[unitKey]
			unit, err := e.runtimeUnitIdentity(unitKey, ast.ExtractionResultSHA256, ast.CapturePlan)
			if err != nil {
				return err
			}
			expected = string(unit)
		}
		if metadata["cadqa.artifact_identity_sha256"] == expected {
			continue
		}
		e.logger.Info("remove stale part", "pipeline_stage", pipelineStage, "part", part)
		if err := os.RemoveAll(part); err != nil {
			return err
		}
	}
	return nil
}

// removeLegacyFailureParts removes a pipeline stage's standalone failure parts
// after 02a or 02c moved its failure records inside the shard part. A missing
// directory is empty.
func (e *environment) removeLegacyFailureParts(pipelineStage iocontracts.PipelineStageStem) error {
	directory := shared.PipelineStageFailuresDirectory(e.runDir, pipelineStage)
	parts, err := shared.ListPartPaths(directory)
	if err != nil {
		return err
	}
	for _, part := range parts {
		e.logger.Info("remove legacy failure part", "pipeline_stage", pipelineStage, "part", part)
		if err := os.RemoveAll(part); err != nil {
			return err
		}
	}
	return nil
}
