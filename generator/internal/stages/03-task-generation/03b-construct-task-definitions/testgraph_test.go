package construct_task_definitions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
)

// buildGraph runs the committed 02a, 02b, and 02c stages over one program text
// and returns the persisted graph directory. The golden record's graph is the
// pipeline's graph, not a checked-in copy, so a graph-schema change surfaces
// here instead of in a stale fixture.
func buildGraph(t *testing.T, programText string) (string, iocontracts.NormalizedProgram) {
	t.Helper()
	root := repositoryRoot(t)
	work := t.TempDir()
	programSHA256 := sha256Text(programText)
	program := iocontracts.NormalizedProgram{
		ProgramID:                "cadqaprog:" + programSHA256,
		ProgramSHA256:            programSHA256,
		RawProgramSHA256:         programSHA256,
		NormalizationVersion:     normalizationVersion(t, root),
		CanonicalText:            programText,
		CadevolveProgramFamilyID: "fixture-family",
	}
	normalizedPath := filepath.Join(work, "normalized.parquet")
	writePart(t, normalizedPath, []iocontracts.NormalizedProgram{program}, iocontracts.Stem01dNormalizePrograms)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var astResult shared.S02aExtractCadqueryAstResult
	runWorker(t, ctx, root, "02a_extract_cadquery_ast", shared.S02aExtractCadqueryAstRequest{
		NormalizedPartPaths: []string{normalizedPath},
		OutputDirectory:     filepath.Join(work, "ast"),
		ShardIndex:          0,
		ShardCount:          1,
	}, &astResult)
	if astResult.SuccessCount != 1 {
		detail := ""
		if rows, readErr := shared.ReadParquet[shared.FailureRecord](astResult.FailurePartPath); readErr == nil {
			for _, row := range rows {
				detail = detail + row.ReasonCode + ": " + row.Detail + "\n"
			}
		}
		t.Fatalf("02a accepted %d programs, want 1:\n%s", astResult.SuccessCount, detail)
	}
	runtimeDirectory := filepath.Join(work, "runtime")
	scope := loadScopeConstantsForTest(t, root)
	maxAnchor, err := scope.MaxAnchorClassSize()
	if err != nil {
		t.Fatalf("scope constants max_anchor_class_size: %v", err)
	}
	probeGrid, err := scope.ProbeGridMM()
	if err != nil {
		t.Fatalf("scope constants probe_grid_mm: %v", err)
	}
	probeSampling, err := scope.ProbeSamplingToleranceMM()
	if err != nil {
		t.Fatalf("scope constants probe_sampling_tolerance_mm: %v", err)
	}
	probeOffset, err := scope.ProbeOffsetLimitMM()
	if err != nil {
		t.Fatalf("scope constants probe_offset_limit_mm: %v", err)
	}
	probeAttempts, err := scope.ProbeAttemptLimit()
	if err != nil {
		t.Fatalf("scope constants probe_attempt_limit: %v", err)
	}
	var runtimeResult shared.S02bExecuteCadqueryResult
	runWorker(t, ctx, root, "02b_execute_cadquery", shared.S02bExecuteCadqueryRequest{
		ArtifactIdentitySHA256:   strings.Repeat("0", 64),
		GeneratorVersion:         "test",
		NormalizedPartPath:       normalizedPath,
		ASTPartDirectory:         astResult.ASTPartDirectory,
		OutputDirectory:          runtimeDirectory,
		TimeoutSeconds:           60,
		MemoryLimitBytes:         1 << 30,
		ImplementationScope:      string(iocontracts.ScopeP0),
		MaxAnchorClassSize:       maxAnchor,
		ProbeGridMM:              probeGrid,
		ProbeSamplingToleranceMM: probeSampling,
		ProbeOffsetLimitMM:       probeOffset,
		ProbeAttemptLimit:        probeAttempts,
	}, &runtimeResult)
	if runtimeResult.RuntimeStatus != "success" {
		detail := ""
		if rows, readErr := shared.ReadParquet[shared.FailureRecord](runtimeResult.FailurePartPath); readErr == nil {
			for _, row := range rows {
				detail = detail + row.ReasonCode + ": " + row.Detail + "\n"
			}
		}
		t.Fatalf("02b runtime status is %q, want success:\n%s", runtimeResult.RuntimeStatus, detail)
	}
	graphDirectory := filepath.Join(work, "graph")
	if _, err := build_cad_graph.Run(ctx, build_cad_graph.Input{
		ProgramID:              program.ProgramID,
		ProgramSHA256:          programSHA256,
		ASTDirectory:           astResult.ASTPartDirectory,
		RuntimeDirectory:       runtimeResult.RuntimePartDirectory,
		OutputDirectory:        graphDirectory,
		ArtifactIdentitySHA256: iocontracts.Sha256(sha256Text("graph-fixture")),
		GeneratorVersion:       "test",
		MaxStateEntities:       500,
		TolerancePolicyVersion: 1,
		TolerancePolicySHA256:  iocontracts.Sha256(sha256Text("tolerance-fixture")),
	}); err != nil {
		t.Fatalf("02c build graph: %v", err)
	}
	return graphDirectory, program
}

func runWorker(t *testing.T, ctx context.Context, root, pipelineStage string, request any, response any) {
	t.Helper()
	worker := shared.NewPythonWorker(pipelineStage)
	worker.Python = pythonExecutable(t, root)
	worker.Env = append(worker.Env, "PYTHONPATH="+filepath.Join(root, "generator", "python"))
	if err := worker.Start(ctx); err != nil {
		t.Fatalf("start %s worker: %v", pipelineStage, err)
	}
	defer func() { _ = worker.Close() }()
	if response == nil {
		var result map[string]any
		response = &result
	}
	if err := worker.Run(ctx, request, response); err != nil {
		t.Fatalf("%s worker: %v", pipelineStage, err)
	}
}

func writePart[T any](t *testing.T, path string, rows []T, pipelineStage iocontracts.PipelineStageStem) {
	t.Helper()
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:    pipelineStage,
		SchemaVersion:    "test",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// normalizationVersion asks the 01d module for the version it stamps, so the
// test never hardcodes a Python or Ruff version.
func normalizationVersion(t *testing.T, root string) string {
	t.Helper()
	command := exec.Command(pythonExecutable(t, root), "-c",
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
		t.Fatalf("read normalization version: %v %s", err, detail)
	}
	version := strings.TrimSpace(string(output))
	if version == "" {
		t.Fatalf("normalization version is empty")
	}
	return version
}

func pythonExecutable(t *testing.T, root string) string {
	t.Helper()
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
