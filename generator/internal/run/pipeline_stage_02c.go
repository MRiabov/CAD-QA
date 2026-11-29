package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
)

// buildGraph is a seam for the 02c failure test; production uses the builder.
var buildGraph = build_cad_graph.Build

// cadGraphShardResult is one 02c shard pass: the rows it committed, the units
// it reused and recomputed, and the program rejections it saw.
type cadGraphShardResult struct {
	Shard           int
	Reused          bool
	Rows            int64
	UnitsReused     int
	UnitsRecomputed int
	Failures        []shared.FailureRecord
	Outputs         map[string]string
}

func (e *environment) pipelineStage02c(ctx context.Context) (pipelineStageResult, error) {
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return pipelineStageResult{}, err
	}
	scope, err := e.cadqueryScopeConstants()
	if err != nil {
		return pipelineStageResult{}, err
	}
	pipelineIdentity := e.pipelineStageIdentityValue(iocontracts.Stem02cBuildCADGraph)
	shardCount := e.manifest.JournalShardCount
	if shardCount < 1 {
		shardCount = 1
	}
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02cBuildCADGraph)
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

	// The cache key is the program's graph identity, not the run-level
	// identity: a release seed, a plan seed, or an unrelated component version
	// cannot change a graph. A shard is keyed by its sorted unit identities.
	unitIdentities, err := e.cadGraphUnitIdentities(normalized, scope)
	if err != nil {
		return pipelineStageResult{}, err
	}
	shardKeys := map[int]iocontracts.Sha256{}
	for _, shard := range shardIndexes {
		shardKeys[shard] = cadGraphShardIdentity(shards[shard], unitIdentities)
	}
	if err := e.sweepCadGraphParts(partsDirectory, shardKeys); err != nil {
		return pipelineStageResult{}, err
	}

	// One pass owns one shard, and the number of passes is the concurrency
	// the contract documents (DS-ADR-10, run-contract.md#45).
	jobs := e.options.PipelineStageConcurrency(iocontracts.Stem02cBuildCADGraph)
	if jobs > len(shardIndexes) {
		jobs = len(shardIndexes)
	}
	if jobs < 1 {
		jobs = 1
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan cadGraphShardResult, len(shardIndexes))
	errs := make(chan error, len(shardIndexes))
	sem := make(chan struct{}, jobs)
	var group sync.WaitGroup
	for _, shard := range shardIndexes {
		group.Add(1)
		go func(shard int) {
			defer group.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			result, shardErr := e.cadGraphShard(ctx, shard, shards[shard], shardCount, partsDirectory, pipelineIdentity, shardKeys[shard], unitIdentities, scope)
			if shardErr != nil {
				errs <- shardErr
				cancel()
				return
			}
			results <- result
		}(shard)
	}
	group.Wait()
	close(results)
	close(errs)
	for shardErr := range errs {
		if shardErr != nil && !errors.Is(shardErr, context.Canceled) {
			return pipelineStageResult{}, shardErr
		}
	}

	result := pipelineStageResult{Outputs: map[string]string{}}
	for shardResult := range results {
		result.RowCount += shardResult.Rows
		result.UnitsReused += shardResult.UnitsReused
		result.UnitsRecomputed += shardResult.UnitsRecomputed
		for key, value := range shardResult.Outputs {
			result.Outputs[key] = value
		}
	}
	if isInterrupted(e.options.Interrupt) {
		return pipelineStageResult{}, context.Canceled
	}
	// Each shard owns its failure part, so a reused shard keeps the rejections
	// its pass already recorded and a rebuilt shard replaces its own file. The
	// result reports the rows it reads, not the rows this pass happened to build.
	failures, err := e.failureRecords(iocontracts.Stem02cBuildCADGraph)
	if err != nil {
		return pipelineStageResult{}, err
	}
	result.FailureCount = len(failures)
	return result, nil
}

// cadGraphShard builds one journal shard. The shard is assembled in memory and
// written once; a per-program part is not a step in the pass.
func (e *environment) cadGraphShard(
	ctx context.Context,
	shard int,
	programs []iocontracts.NormalizedProgram,
	shardCount int,
	partsDirectory string,
	pipelineIdentity iocontracts.Sha256,
	shardIdentity iocontracts.Sha256,
	unitIdentities map[string]iocontracts.Sha256,
	scope cadqueryScopeConstants,
) (cadGraphShardResult, error) {
	if isInterrupted(e.options.Interrupt) {
		return cadGraphShardResult{}, context.Canceled
	}
	partPath := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s", shard, shardIdentity))
	result := cadGraphShardResult{Shard: shard, Outputs: map[string]string{}}
	if metadata, metadataErr := shared.ReadPartMetadata(partPath); metadataErr == nil &&
		metadata["cadqa.artifact_identity_sha256"] == string(shardIdentity) &&
		metadata["cadqa.complete"] == "true" {
		reports, reportErr := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(partPath, "completeness.parquet"))
		if reportErr != nil {
			return cadGraphShardResult{}, reportErr
		}
		result.Rows = int64(len(reports))
		result.UnitsReused = len(reports)
		result.Reused = true
		for _, report := range reports {
			result.Outputs[strings.TrimPrefix(report.ProgramID, "cadqaprog:")] = partPath
		}
		return result, nil
	}
	if hit, cacheErr := e.cache.RestoreDirectory(iocontracts.Stem02cBuildCADGraph, shardIdentity, partPath); cacheErr != nil {
		e.logger.Warn("cache restore failed", "pipeline_stage", iocontracts.Stem02cBuildCADGraph, "shard", shard, "error", cacheErr)
	} else if hit {
		reports, reportErr := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(partPath, "completeness.parquet"))
		if reportErr != nil {
			return cadGraphShardResult{}, reportErr
		}
		result.Rows = int64(len(reports))
		result.UnitsReused = len(reports)
		result.Reused = true
		for _, report := range reports {
			result.Outputs[strings.TrimPrefix(report.ProgramID, "cadqaprog:")] = partPath
		}
		return result, nil
	}
	if err := os.RemoveAll(partPath); err != nil {
		return cadGraphShardResult{}, fmt.Errorf("remove an incomplete 02c shard: %w", err)
	}
	var merged build_cad_graph.Shard
	for _, program := range programs {
		if isInterrupted(e.options.Interrupt) {
			return cadGraphShardResult{}, context.Canceled
		}
		runtimePart := filepath.Join(shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256)
		if _, statErr := os.Stat(runtimePart); statErr != nil {
			continue
		}
		succeeded, runtimeErr := runtimeSucceeded(runtimePart)
		if runtimeErr != nil {
			return cadGraphShardResult{}, runtimeErr
		}
		if !succeeded {
			continue
		}
		unitIdentity, known := unitIdentities[program.ProgramSHA256]
		if !known {
			continue
		}
		tables, _, buildErr := buildGraph(ctx, build_cad_graph.Input{
			ProgramID:              program.ProgramID,
			ProgramSHA256:          program.ProgramSHA256,
			ASTDirectory:           e.astDirectory(program.ProgramSHA256),
			RuntimeDirectory:       runtimePart,
			ArtifactIdentitySHA256: unitIdentity,
			GeneratorVersion:       e.manifest.GeneratorVersion,
			MaxStateEntities:       scope.maxStateEntities,
			TolerancePolicyVersion: e.manifest.TolerancePolicyVersion,
			TolerancePolicySHA256:  e.manifest.TolerancePolicySHA256,
			ScopeConstantsDigest:   cadGraphScopeDigest(scope),
			ImplementationScope:    e.manifest.ImplementationScope,
			GraphBuilderVersion:    e.manifest.ComponentVersions.GraphBuilder,
		})
		if buildErr != nil {
			result.Failures = append(result.Failures, cadGraphFailure(program, buildErr))
			continue
		}
		merged.Add(tables)
		result.UnitsRecomputed++
		result.Outputs[program.ProgramSHA256] = partPath
	}
	result.Rows = int64(len(merged.Reports))
	failurePath := filepath.Join(shared.PipelineStageFailuresDirectory(e.runDir, iocontracts.Stem02cBuildCADGraph), fmt.Sprintf("shard-%02d-%s.parquet", shard, pipelineIdentity))
	if len(result.Failures) == 0 {
		if err := os.Remove(failurePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return cadGraphShardResult{}, err
		}
	} else {
		shared.SortFailureRecords(result.Failures)
		if err := shared.WriteParquetPart(failurePath, result.Failures, shared.PartMetadata{
			PipelineStage:          iocontracts.Stem02cBuildCADGraph,
			Shard:                  fmt.Sprintf("%02d-of-%02d", shard, shardCount),
			ArtifactIdentitySHA256: pipelineIdentity,
			SchemaVersion:          build_cad_graph.GraphSchemaVersion,
			GeneratorVersion:       e.manifest.GeneratorVersion,
			Complete:               true,
		}); err != nil {
			return cadGraphShardResult{}, err
		}
	}
	if merged.Empty() {
		return result, nil
	}
	if err := build_cad_graph.WriteShard(partPath, merged, shardIdentity, e.manifest.GeneratorVersion, shard, shardCount, true); err != nil {
		return cadGraphShardResult{}, err
	}
	if err := e.cache.StoreDirectory(iocontracts.Stem02cBuildCADGraph, shardIdentity, partPath); err != nil {
		e.logger.Warn("cache store failed", "pipeline_stage", iocontracts.Stem02cBuildCADGraph, "shard", shard, "error", err)
	}
	return result, nil
}

// runtimeResultRow projects the columns the graph identity needs. The runtime
// program part also carries the environment and versions, which the identity
// already names through the inputs it declares.
type runtimeResultRow struct {
	RuntimeStatus                 iocontracts.RuntimeStatus `parquet:"runtime_status"`
	RuntimeExtractionResultSHA256 *string                   `parquet:"runtime_extraction_result_sha256,optional"`
}

// runtimeResultHashes returns the runtime extraction result hash of every
// accepted capture, keyed by program hash. A rejection has no hash and is not
// part of a graph.
func (e *environment) runtimeResultHashes() (map[string]string, error) {
	directory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery)
	entries, err := os.ReadDir(directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	hashes := map[string]string{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		rows, err := shared.ReadParquet[runtimeResultRow](filepath.Join(directory, entry.Name(), "runtime_program.parquet"))
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 || rows[0].RuntimeStatus != iocontracts.RuntimeStatusSuccess || rows[0].RuntimeExtractionResultSHA256 == nil {
			continue
		}
		hashes[entry.Name()] = *rows[0].RuntimeExtractionResultSHA256
	}
	return hashes, nil
}

// cadGraphScopeDigest names only the scope constants 02c reads.
func cadGraphScopeDigest(scope cadqueryScopeConstants) iocontracts.Sha256 {
	return shared.SHA256Bytes([]byte(fmt.Sprintf("max_state_entities=%d\x00max_anchor_class_size=%d", scope.maxStateEntities, scope.maxAnchorClassSize)))
}

// cadGraphUnitIdentities computes every captured program's graph identity from
// the extraction results, not from the run-level stage identity.
func (e *environment) cadGraphUnitIdentities(programs []iocontracts.NormalizedProgram, scope cadqueryScopeConstants) (map[string]iocontracts.Sha256, error) {
	acceptedAST, err := e.astAcceptedPrograms()
	if err != nil {
		return nil, err
	}
	runtimeHashes, err := e.runtimeResultHashes()
	if err != nil {
		return nil, err
	}
	digest := cadGraphScopeDigest(scope)
	units := map[string]iocontracts.Sha256{}
	for _, program := range programs {
		ast, hasAST := acceptedAST[program.ProgramSHA256]
		runtimeHash, hasRuntime := runtimeHashes[program.ProgramSHA256]
		if !hasAST || !hasRuntime {
			continue
		}
		astHash := ast.ExtractionResultSHA256
		identity, err := build_cad_graph.GraphIdentity(build_cad_graph.IdentityInput{
			ProgramSHA256:                 program.ProgramSHA256,
			ASTExtractionResultSHA256:     astHash,
			RuntimeExtractionResultSHA256: runtimeHash,
			TolerancePolicySHA256:         e.manifest.TolerancePolicySHA256,
			ScopeConstantsDigest:          digest,
			ImplementationScope:           e.manifest.ImplementationScope,
			GraphBuilderVersion:           e.manifest.ComponentVersions.GraphBuilder,
		})
		if err != nil {
			return nil, err
		}
		units[program.ProgramSHA256] = identity
	}
	return units, nil
}

// cadGraphShardIdentity hashes the shard's sorted unit identities. The order of
// programs inside the shard is not content.
func cadGraphShardIdentity(programs []iocontracts.NormalizedProgram, units map[string]iocontracts.Sha256) iocontracts.Sha256 {
	pairs := make([]string, 0, len(programs))
	for _, program := range programs {
		if identity, ok := units[program.ProgramSHA256]; ok {
			pairs = append(pairs, program.ProgramSHA256+"\x00"+string(identity))
		}
	}
	slices.Sort(pairs)
	return shared.SHA256Bytes([]byte(strings.Join(pairs, "\n")))
}

// sweepCadGraphParts removes committed shard parts whose identity is not one of
// the shard keys this pass computes. A part from an earlier revision would
// otherwise be read as an accepted graph and hashed into the completion marker.
func (e *environment) sweepCadGraphParts(partsDirectory string, expected map[int]iocontracts.Sha256) error {
	entries, err := os.ReadDir(partsDirectory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	keep := map[string]struct{}{}
	for _, identity := range expected {
		keep[string(identity)] = struct{}{}
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(partsDirectory, entry.Name())
		metadata, metadataErr := shared.ReadPartMetadata(path)
		if metadataErr == nil {
			if _, ok := keep[metadata["cadqa.artifact_identity_sha256"]]; ok {
				continue
			}
		}
		e.logger.Info("remove stale part", "pipeline_stage", iocontracts.Stem02cBuildCADGraph, "part", path)
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	return nil
}
