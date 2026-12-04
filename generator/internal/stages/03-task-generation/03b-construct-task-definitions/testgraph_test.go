package construct_task_definitions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/fixturecache"
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
)

// graphFixtureCache memoizes one graph per distinct program text and input
// version for the test binary. Many buildGraph sites name the same program, and
// each build starts two Python workers; the memo removes the repeated OCP
// import and geometry execution without turning a graph-schema or
// scope-constants change into a stale hit.
var graphFixtureCache struct {
	once        sync.Once
	root        string
	cache       fixturecache.Cache
	contentHash string
	prepareErr  error
	mu          sync.Mutex
	entries     map[string]*graphFixtureEntry
}

// graphFixtureEntry is one memoized build. done closes when the build either
// produced a graph or failed, so a concurrent caller with the same key waits
// instead of starting a second worker pair.
type graphFixtureEntry struct {
	directory string
	program   iocontracts.NormalizedProgram
	err       error
	done      chan struct{}
}

var normalizationVersionCache struct {
	once  sync.Once
	value string
	err   error
}

// graphBuildConcurrency bounds how many coverage-fixture graphs one witness
// tier builds at once. A build is a pair of Python workers, one with CadQuery
// loaded, plus the in-process 02c pass, so the bound keeps the tier's worker
// memory modest while still overlapping the startup cost that dominates a
// serial fixture build.
const graphBuildConcurrency = 4

// graphTestSlots bounds the parallel tail's graph builds to the same worker
// count one witness tier uses.
var graphTestSlots = make(chan struct{}, graphBuildConcurrency)

// parallelGraphTest admits one graph-building test into the package's parallel
// tail. It must be the test's first statement: Parallel pauses the test until
// the sequential tests finish, and the slot then bounds how many CadQuery
// worker pairs run together.
func parallelGraphTest(t *testing.T) {
	t.Helper()
	t.Parallel()
	graphTestSlots <- struct{}{}
	t.Cleanup(func() { <-graphTestSlots })
}

// TestMain removes the package-scoped graph fixture directory after the tier.
// The root is created lazily by buildGraph, so -run TestX never pays a preflight.
func TestMain(m *testing.M) {
	code := m.Run()
	if graphFixtureCache.root != "" {
		_ = os.RemoveAll(graphFixtureCache.root)
	}
	os.Exit(code)
}

// buildGraph runs the committed 02a, 02b, and 02c stages over one program text
// and returns the persisted graph directory. The golden record's graph is the
// pipeline's graph, not a checked-in copy, so a graph-schema change surfaces
// here instead of in a stale fixture. The result is memoized per program text
// and input version for the life of the test binary.
func buildGraph(t *testing.T, programText string) (string, iocontracts.NormalizedProgram) {
	return buildGraphForScope(t, programText, iocontracts.ScopeP0)
}

// buildGraphForScope runs the same stages with an explicit implementation
// scope. P1 records need the P1 graph entities and measurements.
func buildGraphForScope(t *testing.T, programText string, implementationScope iocontracts.ImplementationScope) (string, iocontracts.NormalizedProgram) {
	t.Helper()
	if testing.Short() {
		t.Skip("geometry tier skipped in -short")
	}
	prepareGraphFixtures(t)
	directory, program, err := graphFixtureFor(repositoryRoot(t), programText, implementationScope)
	if err != nil {
		t.Fatalf("%v", err)
	}
	return directory, program
}

// buildGraphsForScope builds several programs at one scope, up to
// graphBuildConcurrency at a time, and returns the results in input order. The
// witness tier builds the whole coverage fixture set before deriving, so
// overlapping the worker startup and the 02c pass is what keeps a cold tier
// proportional to its fixture count instead of to the number of sequential
// builds.
func buildGraphsForScope(t *testing.T, programTexts []string, implementationScope iocontracts.ImplementationScope) []graphFixtureEntry {
	t.Helper()
	if testing.Short() {
		t.Skip("geometry tier skipped in -short")
	}
	prepareGraphFixtures(t)
	root := repositoryRoot(t)
	results := make([]graphFixtureEntry, len(programTexts))
	jobs := graphBuildConcurrency
	if jobs > len(programTexts) {
		jobs = len(programTexts)
	}
	if jobs < 1 {
		jobs = 1
	}
	semaphore := make(chan struct{}, jobs)
	var wait sync.WaitGroup
	for index, programText := range programTexts {
		wait.Add(1)
		go func(index int, programText string) {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			results[index].directory, results[index].program, results[index].err =
				graphFixtureFor(root, programText, implementationScope)
		}(index, programText)
	}
	wait.Wait()
	return results
}

// prepareGraphFixtures creates the package-scoped fixture root and reads the
// normalization version. It runs on the test goroutine before any build
// starts, so a build goroutine never has to fail the test. The version comes
// from the repository root, not the fixture root: the 01d module lives under
// `generator/python`, and the fixture root is only a temporary work directory.
func prepareGraphFixtures(t *testing.T) {
	t.Helper()
	root := repositoryRoot(t)
	graphFixtureCache.once.Do(func() {
		directory, err := os.MkdirTemp("", "cadqa-03b-graph-fixtures-")
		if err != nil {
			graphFixtureCache.prepareErr = err
			return
		}
		graphFixtureCache.root = directory
		graphFixtureCache.entries = map[string]*graphFixtureEntry{}
		graphFixtureCache.cache = fixturecache.Open(root)
		graphFixtureCache.contentHash, err = graphContentHash(root)
		if err != nil {
			graphFixtureCache.prepareErr = err
			return
		}
	})
	if graphFixtureCache.prepareErr != nil {
		t.Fatalf("create graph fixture root: %v", graphFixtureCache.prepareErr)
	}
	normalizationVersionCache.once.Do(func() {
		normalizationVersionCache.value, normalizationVersionCache.err =
			normalizationVersion(repositoryRoot(t))
	})
	if normalizationVersionCache.err != nil {
		t.Fatalf("read normalization version: %v", normalizationVersionCache.err)
	}
}

// graphFixtureFor returns the memoized graph for one program and scope.
// Distinct keys build in parallel; a key that is already building is waited on
// rather than built twice.
func graphFixtureFor(root, programText string, implementationScope iocontracts.ImplementationScope) (string, iocontracts.NormalizedProgram, error) {
	programSHA256 := sha256Text(programText)
	_, _, scopeSHA, err := shared.LoadScopeConstants(filepath.Join(root, "generator", "config", "scope-constants.yaml"))
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("load scope constants: %w", err)
	}
	key := graphFixtureKey(programSHA256, normalizationVersionCache.value, string(scopeSHA), implementationScope)
	entryKey := graphFixtureCache.cache.Key("02c-graph", key, graphFixtureCache.contentHash)
	graphFixtureCache.mu.Lock()
	if entry, ok := graphFixtureCache.entries[entryKey]; ok {
		graphFixtureCache.mu.Unlock()
		<-entry.done
		return entry.directory, entry.program, entry.err
	}
	entry := &graphFixtureEntry{done: make(chan struct{})}
	graphFixtureCache.entries[entryKey] = entry
	graphFixtureCache.mu.Unlock()
	entry.directory, entry.program, entry.err = graphFixture(root, programText, programSHA256, entryKey, implementationScope)
	close(entry.done)
	return entry.directory, entry.program, entry.err
}

// graphFixtureRequestVersion pins the 02a/02b/02c request this file issues:
// the timeout, memory limit, state cap, artifact identity, generator version,
// and tolerance identity. Bump it when any of those change; the production
// inputs are hashed automatically, and this constant is the test's own input.
const graphFixtureRequestVersion = "graph-fixture-request-v1"

// graphContentHash names the input closure of a fixture graph. The scope
// constants are already in graphFixtureKey, so generator/config is not a tree
// here: a balance edit must not rebuild a graph. The test file is not in the
// closure either; graphFixtureRequestVersion pins its request.
func graphContentHash(root string) (string, error) {
	return fixturecache.ContentHash(root, fixturecache.Spec{
		Trees: []string{
			"generator/python",
			"generator/internal/stages/02-execute-cadquery-and-build-graph",
			"generator/internal/iocontracts",
			"generator/internal/shared",
			"contracts/worker/v1",
		},
		Files: []string{
			"generator/go.mod",
			"generator/go.sum",
			"uv.lock",
			"pyproject.toml",
		},
		SkipTestFiles: true,
	})
}

// graphFixture restores one fixture graph from the fixture cache or builds it
// and stores the result. A restored entry is hardlinked, so the caller treats
// the graph directory as read-only.
func graphFixture(root, programText, programSHA256, key string, implementationScope iocontracts.ImplementationScope) (string, iocontracts.NormalizedProgram, error) {
	work := filepath.Join(graphFixtureCache.root, sha256Text(key))
	program := iocontracts.NormalizedProgram{
		ProgramID:                "cadqaprog:" + programSHA256,
		ProgramSHA256:            programSHA256,
		RawProgramSHA256:         programSHA256,
		NormalizationVersion:     normalizationVersionCache.value,
		CanonicalText:            programText,
		CadevolveProgramFamilyID: "fixture-family",
	}
	hit, err := graphFixtureCache.cache.RestoreDirectory("02c-graph", key, work)
	if err != nil {
		// The cache is an optimization; a broken entry degrades to a rebuild.
		log.Printf("fixture cache: restore graph %s: %v", key, err)
	}
	if hit {
		return filepath.Join(work, "graph"), program, nil
	}
	directory, built, err := buildGraphPart(root, program, work, implementationScope)
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, err
	}
	if err := graphFixtureCache.cache.StoreDirectory("02c-graph", key, work); err != nil {
		log.Printf("fixture cache: store graph %s: %v", key, err)
	}
	return directory, built, nil
}

// buildGraphPart runs 02a, 02b, and 02c for one program. It returns an error
// instead of failing the test, because a witness tier may call it from several
// goroutines at once.
func buildGraphPart(root string, program iocontracts.NormalizedProgram, work string, implementationScope iocontracts.ImplementationScope) (string, iocontracts.NormalizedProgram, error) {
	if err := os.MkdirAll(work, 0o755); err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("create graph fixture work directory: %w", err)
	}
	normalizedPath := filepath.Join(work, "normalized.parquet")
	if err := writePartResult(normalizedPath, []iocontracts.NormalizedProgram{program}, iocontracts.Stem01dNormalizePrograms); err != nil {
		return "", iocontracts.NormalizedProgram{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var astResult shared.S02aExtractCadqueryAstResult
	if err := runWorkerResult(ctx, root, "02a_extract_cadquery_ast", shared.S02aExtractCadqueryAstRequest{
		NormalizedPartPaths: []string{normalizedPath},
		OutputDirectory:     filepath.Join(work, "ast"),
		ShardIndex:          0,
		ShardCount:          1,
	}, &astResult); err != nil {
		return "", iocontracts.NormalizedProgram{}, err
	}
	if astResult.SuccessCount != 1 {
		detail := ""
		if rows, readErr := shared.ReadParquet[shared.FailureRecord](astResult.FailurePartPath); readErr == nil {
			for _, row := range rows {
				detail = detail + row.ReasonCode + ": " + row.Detail + "\n"
			}
		}
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("02a accepted %d programs, want 1:\n%s", astResult.SuccessCount, detail)
	}
	runtimeDirectory := filepath.Join(work, "runtime")
	scope, _, _, err := shared.LoadScopeConstants(filepath.Join(root, "generator", "config", "scope-constants.yaml"))
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("load scope constants: %w", err)
	}
	maxAnchor, err := scope.MaxAnchorClassSize()
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("scope constants max_anchor_class_size: %w", err)
	}
	probeGrid, err := scope.ProbeGridMM()
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("scope constants probe_grid_mm: %w", err)
	}
	probeSampling, err := scope.ProbeSamplingToleranceMM()
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("scope constants probe_sampling_tolerance_mm: %w", err)
	}
	probeOffset, err := scope.ProbeOffsetLimitMM()
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("scope constants probe_offset_limit_mm: %w", err)
	}
	probeAttempts, err := scope.ProbeAttemptLimit()
	if err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("scope constants probe_attempt_limit: %w", err)
	}
	var runtimeResult shared.S02bExecuteCadqueryResult
	if err := runWorkerResult(ctx, root, "02b_execute_cadquery", shared.S02bExecuteCadqueryRequest{
		ArtifactIdentitySHA256:   strings.Repeat("0", 64),
		GeneratorVersion:         "test",
		NormalizedPartPath:       normalizedPath,
		ASTPartDirectory:         astResult.ASTPartDirectory,
		OutputDirectory:          runtimeDirectory,
		TimeoutSeconds:           60,
		MemoryLimitBytes:         1 << 30,
		ImplementationScope:      string(implementationScope),
		MaxAnchorClassSize:       maxAnchor,
		ProbeGridMM:              probeGrid,
		ProbeSamplingToleranceMM: probeSampling,
		ProbeOffsetLimitMM:       probeOffset,
		ProbeAttemptLimit:        probeAttempts,
	}, &runtimeResult); err != nil {
		return "", iocontracts.NormalizedProgram{}, err
	}
	if runtimeResult.RuntimeStatus != "success" {
		detail := ""
		if rows, readErr := shared.ReadParquet[shared.FailureRecord](runtimeResult.FailurePartPath); readErr == nil {
			for _, row := range rows {
				detail = detail + row.ReasonCode + ": " + row.Detail + "\n"
			}
		}
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("02b runtime status is %q, want success:\n%s", runtimeResult.RuntimeStatus, detail)
	}
	graphDirectory := filepath.Join(work, "graph")
	if _, err := build_cad_graph.Run(ctx, build_cad_graph.Input{
		ProgramID:              program.ProgramID,
		ProgramSHA256:          program.ProgramSHA256,
		ASTDirectory:           astResult.ASTPartDirectory,
		RuntimeDirectory:       runtimeResult.RuntimePartDirectory,
		OutputDirectory:        graphDirectory,
		ArtifactIdentitySHA256: iocontracts.Sha256(sha256Text("graph-fixture")),
		GeneratorVersion:       "test",
		MaxStateEntities:       500,
		ImplementationScope:    implementationScope,
		TolerancePolicyVersion: 1,
		TolerancePolicySHA256:  iocontracts.Sha256(sha256Text("tolerance-fixture")),
	}); err != nil {
		return "", iocontracts.NormalizedProgram{}, fmt.Errorf("02c build graph: %w", err)
	}
	return graphDirectory, program, nil
}

// graphFixtureKey names every input that determines a cached graph. A
// graph-schema, rule-set, AST/runtime, normalization, or scope-constants change
// misses the cache instead of reusing a stale graph.
func graphFixtureKey(programSHA256, normalizationVersion, scopeSHA string, implementationScope iocontracts.ImplementationScope) string {
	return strings.Join([]string{
		programSHA256,
		iocontracts.ASTSchemaVersion,
		iocontracts.RuntimeSchemaVersion,
		build_cad_graph.GraphSchemaVersion,
		build_cad_graph.GraphRuleSetVersion,
		normalizationVersion,
		string(implementationScope),
		scopeSHA,
		graphFixtureRequestVersion,
	}, "|")
}

// TestGraphFixtureKeyNamesEveryInput pins the cache key's invalidation surface.
// The compile-time schema and rule-set versions are in the key by construction;
// the test covers the dynamic program, normalization, and scope inputs.
func TestGraphFixtureKeyNamesEveryInput(t *testing.T) {
	base := graphFixtureKey("program", "normalization", "scope", iocontracts.ScopeP0)
	if base == graphFixtureKey("other-program", "normalization", "scope", iocontracts.ScopeP0) {
		t.Fatal("a changed program hash did not change the graph fixture key")
	}
	if base == graphFixtureKey("program", "other-normalization", "scope", iocontracts.ScopeP0) {
		t.Fatal("a changed normalization version did not change the graph fixture key")
	}
	if base == graphFixtureKey("program", "normalization", "other-scope", iocontracts.ScopeP0) {
		t.Fatal("a changed scope-constants hash did not change the graph fixture key")
	}
	if !strings.Contains(base, graphFixtureRequestVersion) {
		t.Fatal("the graph fixture key does not name the build request version")
	}
}

func runWorkerResult(ctx context.Context, root, pipelineStage string, request any, response any) error {
	worker := shared.NewPythonWorker(pipelineStage)
	worker.Python = pythonExecutable(root)
	worker.Env = append(worker.Env, "PYTHONPATH="+filepath.Join(root, "generator", "python"))
	if err := worker.Start(ctx); err != nil {
		return fmt.Errorf("start %s worker: %w", pipelineStage, err)
	}
	defer func() { _ = worker.Close() }()
	if response == nil {
		var result map[string]any
		response = &result
	}
	if err := worker.Run(ctx, request, response); err != nil {
		return fmt.Errorf("%s worker: %w", pipelineStage, err)
	}
	return nil
}

func writePart[T any](t *testing.T, path string, rows []T, pipelineStage iocontracts.PipelineStageStem) {
	t.Helper()
	if err := writePartResult(path, rows, pipelineStage); err != nil {
		t.Fatalf("%v", err)
	}
}

func writePartResult[T any](path string, rows []T, pipelineStage iocontracts.PipelineStageStem) error {
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:    pipelineStage,
		SchemaVersion:    "test",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// normalizationVersion asks the 01d module for the version it stamps, so the
// test never hardcodes a Python or Ruff version.
func normalizationVersion(root string) (string, error) {
	command := exec.Command(pythonExecutable(root), "-c",
		"from cadqa_dataset_generator.s01d_normalize_programs import normalization_version; print(normalization_version())")
	command.Dir = root
	command.Env = append(os.Environ(), "PYTHONPATH="+filepath.Join(root, "generator", "python"))
	output, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		detail := ""
		if errors.As(err, &exit) {
			detail = string(exit.Stderr)
		}
		return "", fmt.Errorf("read normalization version: %w %s", err, detail)
	}
	version := strings.TrimSpace(string(output))
	if version == "" {
		return "", fmt.Errorf("normalization version is empty")
	}
	return version, nil
}

func pythonExecutable(root string) string {
	if fromEnv := os.Getenv("CADQA_PYTHON"); fromEnv != "" {
		return fromEnv
	}
	candidate := filepath.Join(root, ".venv", "bin", "python")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return "python3"
}

func sha256Text(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// loadScopeConstantsForTest loads the committed scope record, so the test
// reads the same probe and reference-class constants a run reads.
func loadScopeConstantsForTest(t *testing.T, root string) shared.ScopeConstants {
	t.Helper()
	scope, _, _, err := shared.LoadScopeConstants(filepath.Join(root, "generator", "config", "scope-constants.yaml"))
	if err != nil {
		t.Fatalf("load scope constants: %v", err)
	}
	return scope
}
