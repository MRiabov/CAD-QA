package run

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
	construct_task_definitions "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03b-construct-task-definitions"
)

func baseRunArgs() []string {
	return []string{
		"run",
		"--external-dataset", "cache",
		"--external-dataset-revision", "rev",
		"--selection-policy", "selection.yaml",
		"--plan-seed", "1",
		"--release-seed", "2",
	}
}

func fullRunArgs() []string {
	return append(baseRunArgs(),
		"--scope", "p1",
		"--external-benchmark", "bench",
		"--external-benchmark-id", "bench-id",
		"--external-benchmark-revision", "bench-rev",
		"--external-benchmark-split", "bench-split",
	)
}

func TestMainVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), []string{"version"}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generator") {
		t.Fatalf("version output = %q", stdout.String())
	}
}

func TestMainUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), []string{"nope"}, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRequiresExternalDataset(t *testing.T) {
	args := []string{"run"}
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
	if !strings.Contains(stderr.String(), "--external-dataset") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsNewRunWithRunDir(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run0001")
	if err := os.Mkdir(runDir, 0o755); err != nil {
		t.Fatalf("create run directory: %v", err)
	}

	args := append(baseRunArgs(), "--new-run", "--run-dir", runDir)
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
	if !strings.Contains(stderr.String(), "incompatible") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsFromAfterTo(t *testing.T) {
	args := append(fullRunArgs(),
		"--from", "02a-extract-cadquery-ast",
		"--to", "01a-read-cadevolve-metadata",
	)
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
}

func TestRunRejectsUnknownForce(t *testing.T) {
	args := append(fullRunArgs(), "--force", "not-a-stage")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
}

// TestRunDoesNotRequireAnExternalBenchmarkForRelease pins that a P1 run whose
// range includes 05 validates without a benchmark set. 05 reads no check that
// would use one at P1 and records null identity fields, so the requirement was
// removed (DS-ADR-19, amended 2026-12-01). The run itself still fails on the
// missing dataset path; only the flag requirement is under test.
func TestRunDoesNotRequireAnExternalBenchmarkForRelease(t *testing.T) {
	var stdout, stderr bytes.Buffer
	Main(context.Background(), append(baseRunArgs(), "--scope", "p1"), &stdout, &stderr)
	if strings.Contains(stderr.String(), "--external-benchmark") {
		t.Fatalf("a P1 release run still requires a benchmark set: %q", stderr.String())
	}
}

func TestRunReportsMissingSelectionPolicy(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), fullRunArgs(), &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
	if !strings.Contains(stderr.String(), "selection policy") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsInvalidScope(t *testing.T) {
	args := append(fullRunArgs(), "--scope", "p9")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
}

func TestStatusRequiresRunDir(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), []string{"status"}, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
}

func TestSelects(t *testing.T) {
	options := RunOptions{From: "01c-fetch-program-pool", To: "03b-construct-task-definitions"}
	cases := map[string]bool{
		"01a-read-cadevolve-metadata":    false,
		"01c-fetch-program-pool":         true,
		"02b-execute-cadquery":           true,
		"03b-construct-task-definitions": true,
		"04-render-prompt-and-choices":   false,
		"03c-resolve-deficits":           false,
	}
	for pipelineStage, want := range cases {
		if got := options.Selects(pipelineStage); got != want {
			t.Errorf("Selects(%q) = %v, want %v", pipelineStage, got, want)
		}
	}
}

func TestValidateRunDir(t *testing.T) {
	root := t.TempDir()
	valid := filepath.Join(root, "run0001")
	if err := os.Mkdir(valid, 0o755); err != nil {
		t.Fatalf("create valid run directory: %v", err)
	}
	short := filepath.Join(root, "run25")
	if err := os.Mkdir(short, 0o755); err != nil {
		t.Fatalf("create short run directory: %v", err)
	}

	if err := validateRunDir(valid); err != nil {
		t.Fatalf("valid run directory rejected: %v", err)
	}
	if err := validateRunDir(short); err == nil {
		t.Fatal("two-digit run directory was accepted")
	}
	if err := validateRunDir(filepath.Join(root, "run0002")); err == nil {
		t.Fatal("missing run directory was accepted")
	}
}

func TestRunDirMustExist(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run0001")
	args := append(baseRunArgs(), "--run-dir", runDir, "--to", "04-render-prompt-and-choices")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
	if !strings.Contains(stderr.String(), "does not exist") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestSplitForce(t *testing.T) {
	if got := splitForce(""); got != nil {
		t.Fatalf("splitForce(\"\") = %v, want nil", got)
	}
	got := splitForce("01a-read-cadevolve-metadata, 02b-execute-cadquery")
	if len(got) != 2 || got[0] != "01a-read-cadevolve-metadata" || got[1] != "02b-execute-cadquery" {
		t.Fatalf("splitForce = %v", got)
	}
}

func TestPipelineStageConcurrencyCapsShardedStages(t *testing.T) {
	options := RunOptions{Jobs: 8, ShardCount: 3}
	if got := options.PipelineStageConcurrency("01d-normalize-programs"); got != 3 {
		t.Fatalf("01d concurrency = %d, want 3", got)
	}
	if got := options.PipelineStageConcurrency("01c-fetch-program-pool"); got != 8 {
		t.Fatalf("01c concurrency = %d, want 8", got)
	}
}

func TestPipelineStageConcurrencyUsesCPUWhenJobsIsZero(t *testing.T) {
	options := RunOptions{ShardCount: 16}
	if got := options.PipelineStageConcurrency("01c-fetch-program-pool"); got != runtime.NumCPU() {
		t.Fatalf("01c concurrency = %d, want %d", got, runtime.NumCPU())
	}
}

func TestCadQueryConcurrencyIsSeparateFromLogicJobs(t *testing.T) {
	options := RunOptions{Jobs: 8, CadQueryJobs: 4, ShardCount: 16}
	if got := options.PipelineStageConcurrency(iocontracts.Stem02bExecuteCadQuery); got != 4 {
		t.Fatalf("02b concurrency = %d, want 4", got)
	}
	if got := options.PipelineStageConcurrency(iocontracts.Stem03bConstructTaskDefinitions); got != 8 {
		t.Fatalf("03b concurrency = %d, want 8", got)
	}
	// An omitted --cadquery-jobs follows --jobs.
	follows := RunOptions{Jobs: 5, ShardCount: 16}
	if got := follows.PipelineStageConcurrency(iocontracts.Stem02bExecuteCadQuery); got != 5 {
		t.Fatalf("02b concurrency = %d, want 5", got)
	}
	// The shard cap still applies to the child bound.
	capped := RunOptions{Jobs: 8, CadQueryJobs: 4, ShardCount: 2}
	if got := capped.PipelineStageConcurrency(iocontracts.Stem02bExecuteCadQuery); got != 2 {
		t.Fatalf("02b concurrency = %d, want 2", got)
	}
}

func TestMemoryBoundJobs(t *testing.T) {
	const (
		gib = int64(1 << 30)
		mib = int64(1 << 20)
	)
	if got := MemoryBoundJobs(16*gib, 2*gib, 451*mib); got != 6 {
		t.Fatalf("memory-bound jobs = %d, want 6", got)
	}
	if got := MemoryBoundJobs(1*gib, 2*gib, 451*mib); got != 0 {
		t.Fatalf("memory-bound jobs = %d, want 0", got)
	}
}

func TestRunRejectsInvalidShardCount(t *testing.T) {
	args := append(baseRunArgs(), "--shard-count", "0")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
	if !strings.Contains(stderr.String(), "--shard-count") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsNegativeJobs(t *testing.T) {
	args := append(baseRunArgs(), "--jobs", "-1")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
	if !strings.Contains(stderr.String(), "--jobs") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsNegativeCadQueryJobs(t *testing.T) {
	args := append(baseRunArgs(), "--cadquery-jobs", "-1")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
	if !strings.Contains(stderr.String(), "--cadquery-jobs") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunAcceptsCadQueryJobs(t *testing.T) {
	args := append(fullRunArgs(), "--jobs", "8", "--cadquery-jobs", "4")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
	// The run still fails on its missing inputs, but not on flag parsing: the
	// separate child bound is an accepted flag.
	if strings.Contains(stderr.String(), "flag provided but not defined") ||
		strings.Contains(stderr.String(), "--cadquery-jobs") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunAcceptsJobsAndShardCount(t *testing.T) {
	args := append(fullRunArgs(), "--jobs", "2", "--shard-count", "4")
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
}

func TestStageIdentityIncludesThe02bExecutionEnvironment(t *testing.T) {
	environment := &environment{
		runDir: t.TempDir(),
		logger: newLogger(LogLevelError, &bytes.Buffer{}),
		manifest: iocontracts.RunManifest{
			ExecutionEnvironment: iocontracts.ExecutionEnvironment{
				OSArch:             "linux/amd64",
				TimeoutSeconds:     60,
				MemoryLimitBytes:   2 << 30,
				WorkerPreload:      true,
				WorkerRequestLimit: 32,
			},
		},
	}
	before, err := environment.pipelineStageIdentity(iocontracts.Stem02bExecuteCadQuery)
	if err != nil {
		t.Fatalf("02b identity: %v", err)
	}
	renderBefore, err := environment.pipelineStageIdentity(iocontracts.Stem04RenderPromptAndChoices)
	if err != nil {
		t.Fatalf("04 identity: %v", err)
	}
	environment.manifest.ExecutionEnvironment.TimeoutSeconds = 90
	after, err := environment.pipelineStageIdentity(iocontracts.Stem02bExecuteCadQuery)
	if err != nil {
		t.Fatalf("02b identity after a change: %v", err)
	}
	renderAfter, err := environment.pipelineStageIdentity(iocontracts.Stem04RenderPromptAndChoices)
	if err != nil {
		t.Fatalf("04 identity after a change: %v", err)
	}
	if before == after {
		t.Fatalf("a changed execution environment did not change the 02b identity")
	}
	if renderBefore != renderAfter {
		t.Fatalf("a changed execution environment changed the 04 identity")
	}
}

func TestRemoveStalePartsKeepsCurrentIdentity(t *testing.T) {
	environment := identityFixtureEnvironment(t)
	environment.runDir = t.TempDir()
	partsDirectory := filepath.Join(environment.runDir, "02b-execute-cadquery", "parts")
	current, err := environment.runtimeUnitIdentity("current", "", runtimeCapturePlan{})
	if err != nil {
		t.Fatalf("unit identity: %v", err)
	}
	for _, part := range []struct {
		name     string
		identity string
	}{
		{name: "stale", identity: "stale-identity"},
		{name: "current", identity: string(current)},
	} {
		path := filepath.Join(partsDirectory, part.name, "runtime_program.parquet")
		if err := shared.WriteParquetPart(path, []iocontracts.RuntimeProgramRow{{ProgramID: "cadqaprog:" + part.name}}, shared.PartMetadata{
			PipelineStage:          iocontracts.Stem02bExecuteCadQuery,
			UnitKey:                part.name,
			ArtifactIdentitySHA256: iocontracts.Sha256(part.identity),
			SchemaVersion:          "cadqa-runtime-v1",
			GeneratorVersion:       "test",
			Complete:               true,
		}); err != nil {
			t.Fatalf("write %s part: %v", part.name, err)
		}
	}
	if err := environment.removeStaleParts(iocontracts.Stem02bExecuteCadQuery); err != nil {
		t.Fatalf("remove stale parts: %v", err)
	}
	if _, err := os.Stat(filepath.Join(partsDirectory, "stale")); !os.IsNotExist(err) {
		t.Fatalf("stale part was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(partsDirectory, "current")); err != nil {
		t.Fatalf("current part was removed: %v", err)
	}

	// A capture is stale when its own inputs change. An unrelated component
	// version, which the identity of a pipeline stage still names, must not delete it:
	// that would re-execute every CadQuery program after a metadata-reader bump.
	environment.manifest.ComponentVersions.Selection = "99"
	if err := environment.removeStaleParts(iocontracts.Stem02bExecuteCadQuery); err != nil {
		t.Fatalf("remove stale parts after a version bump: %v", err)
	}
	if _, err := os.Stat(filepath.Join(partsDirectory, "current")); err != nil {
		t.Fatalf("an unrelated version bump removed the current part: %v", err)
	}
}

func TestReportErrorMapsTheExitCodes(t *testing.T) {
	var stderr bytes.Buffer

	if code := reportError(&UsageError{Message: "bad flag"}, &stderr); code != ExitBlocked {
		t.Fatalf("usage error exit code = %d, want %d", code, ExitBlocked)
	}
	if !strings.HasPrefix(stderr.String(), "usage: ") {
		t.Fatalf("usage error message = %q, want a usage prefix", stderr.String())
	}

	stderr.Reset()
	if code := reportError(&BlockedError{Message: "run is locked"}, &stderr); code != ExitBlocked {
		t.Fatalf("blocked run exit code = %d, want %d", code, ExitBlocked)
	}
	if strings.HasPrefix(stderr.String(), "usage: ") {
		t.Fatalf("blocked run message = %q, want no usage prefix", stderr.String())
	}

	stderr.Reset()
	canceled := fmt.Errorf("pipeline stage: %w", context.Canceled)
	if code := reportError(canceled, &stderr); code != ExitInterrupted {
		t.Fatalf("interrupt exit code = %d, want %d", code, ExitInterrupted)
	}
}

func TestStageIdentityIncludesTheScopeConstants(t *testing.T) {
	environment := &environment{
		runDir: t.TempDir(),
		logger: newLogger(LogLevelError, &bytes.Buffer{}),
		manifest: iocontracts.RunManifest{
			PolicyFiles: iocontracts.PolicyFiles{
				ScopeConstants: iocontracts.PolicyFileRef{SHA256: iocontracts.Sha256("a" + strings.Repeat("0", 63))},
			},
		},
	}
	before, err := environment.pipelineStageIdentity(iocontracts.Stem02bExecuteCadQuery)
	if err != nil {
		t.Fatalf("02b identity: %v", err)
	}
	environment.manifest.PolicyFiles.ScopeConstants.SHA256 = iocontracts.Sha256("b" + strings.Repeat("0", 63))
	after, err := environment.pipelineStageIdentity(iocontracts.Stem02bExecuteCadQuery)
	if err != nil {
		t.Fatalf("02b identity after a scope change: %v", err)
	}
	if before == after {
		t.Fatal("a changed scope-constants file did not change the 02b identity")
	}
}

func TestCadGraphFailureMapsTheStateSizeBound(t *testing.T) {
	program := iocontracts.NormalizedProgram{
		ProgramID:     "cadqaprog:" + strings.Repeat("a", 64),
		ProgramSHA256: strings.Repeat("a", 64),
	}
	record := cadGraphFailure(program, &build_cad_graph.StateSizeError{
		StateID:     "state:op:000002",
		EntityCount: 600,
		Limit:       500,
	})
	if record.ReasonCode != "state_size_limit" {
		t.Fatalf("reason = %q, want state_size_limit", record.ReasonCode)
	}
	if record.Disposition != iocontracts.FailureDispositionByDesign {
		t.Fatalf("disposition = %q, want by_design", record.Disposition)
	}
	if !strings.Contains(record.Detail, "state:op:000002") {
		t.Fatalf("detail = %q, want the state named", record.Detail)
	}
}

func TestCadGraphFailureMapsAnInvalidFinalState(t *testing.T) {
	program := iocontracts.NormalizedProgram{
		ProgramID:     "cadqaprog:" + strings.Repeat("a", 64),
		ProgramSHA256: strings.Repeat("a", 64),
	}
	record := cadGraphFailure(program, &build_cad_graph.InvalidFinalStateError{
		StateID:     "state:op:000003",
		OperationID: "op:000003",
	})
	if record.ReasonCode != "invalid_final_state" {
		t.Fatalf("reason = %q, want invalid_final_state", record.ReasonCode)
	}
	if record.Disposition != iocontracts.FailureDispositionCorpusDefect {
		t.Fatalf("disposition = %q, want corpus_defect", record.Disposition)
	}
	if !strings.Contains(record.Detail, "state:op:000003") {
		t.Fatalf("detail = %q, want the state named", record.Detail)
	}
}

func TestCadGraphFailureMapsADegenerateFinalState(t *testing.T) {
	program := iocontracts.NormalizedProgram{
		ProgramID:     "cadqaprog:" + strings.Repeat("a", 64),
		ProgramSHA256: strings.Repeat("a", 64),
	}
	record := cadGraphFailure(program, &build_cad_graph.DegenerateFinalStateError{
		StateID:     "state:op:000003",
		OperationID: "op:000003",
		Volume:      0,
		BBoxMin:     iocontracts.Point3D{X: -100, Y: 0, Z: -100},
		BBoxMax:     iocontracts.Point3D{X: 100, Y: 0, Z: 100},
	})
	if record.ReasonCode != "degenerate_final_state" {
		t.Fatalf("reason = %q, want degenerate_final_state", record.ReasonCode)
	}
	if record.Disposition != iocontracts.FailureDispositionCorpusDefect {
		t.Fatalf("disposition = %q, want corpus_defect", record.Disposition)
	}
	if !strings.Contains(record.Detail, "state:op:000003") {
		t.Fatalf("detail = %q, want the state named", record.Detail)
	}
}

func TestStageIdentityNamesOnlyItsPolicyFiles(t *testing.T) {
	environment := &environment{
		runDir: t.TempDir(),
		logger: newLogger(LogLevelError, &bytes.Buffer{}),
		manifest: iocontracts.RunManifest{
			PolicyFiles: iocontracts.PolicyFiles{
				Balance:        iocontracts.PolicyFileRef{SHA256: iocontracts.Sha256("a" + strings.Repeat("0", 63))},
				Checks:         iocontracts.PolicyFileRef{SHA256: iocontracts.Sha256("b" + strings.Repeat("0", 63))},
				Prompts:        iocontracts.PromptFileRef{SHA256: iocontracts.Sha256("c" + strings.Repeat("0", 63))},
				ScopeConstants: iocontracts.PolicyFileRef{SHA256: iocontracts.Sha256("d" + strings.Repeat("0", 63))},
				Tolerance:      iocontracts.TolerancePolicyFileRef{SHA256: iocontracts.Sha256("e" + strings.Repeat("0", 63))},
			},
		},
	}
	identity := func(pipelineStage iocontracts.PipelineStageStem) iocontracts.Sha256 {
		t.Helper()
		value, err := environment.pipelineStageIdentity(pipelineStage)
		if err != nil {
			t.Fatalf("%s identity: %v", pipelineStage, err)
		}
		return value
	}

	astBefore := identity(iocontracts.Stem02aExtractCadQueryAST)
	executeBefore := identity(iocontracts.Stem02bExecuteCadQuery)
	planBefore := identity(iocontracts.Stem03aAllocateTaskQuotas)
	renderBefore := identity(iocontracts.Stem04RenderPromptAndChoices)

	environment.manifest.PolicyFiles.ScopeConstants.SHA256 = iocontracts.Sha256("f" + strings.Repeat("0", 63))
	if identity(iocontracts.Stem02aExtractCadQueryAST) != astBefore {
		t.Fatal("the scope record changed the 02a identity, which does not name it")
	}
	if identity(iocontracts.Stem02bExecuteCadQuery) == executeBefore {
		t.Fatal("the scope record did not change the 02b identity, which names it")
	}

	executeScope := identity(iocontracts.Stem02bExecuteCadQuery)
	planScope := identity(iocontracts.Stem03aAllocateTaskQuotas)
	environment.manifest.PolicyFiles.Balance.SHA256 = iocontracts.Sha256("1" + strings.Repeat("0", 63))
	if identity(iocontracts.Stem02bExecuteCadQuery) != executeScope {
		t.Fatal("the balance policy changed the 02b identity, which does not name it")
	}
	if identity(iocontracts.Stem03aAllocateTaskQuotas) == planScope {
		t.Fatal("the balance policy did not change the 03a identity, which names it")
	}

	planBalance := identity(iocontracts.Stem03aAllocateTaskQuotas)
	environment.manifest.PolicyFiles.Prompts.SHA256 = iocontracts.Sha256("2" + strings.Repeat("0", 63))
	if identity(iocontracts.Stem03aAllocateTaskQuotas) != planBalance {
		t.Fatal("the prompts policy changed the 03a identity, which does not name it")
	}
	if identity(iocontracts.Stem04RenderPromptAndChoices) == renderBefore {
		t.Fatal("the prompts policy did not change the 04 identity, which names it")
	}
	if identity(iocontracts.Stem02aExtractCadQueryAST) != astBefore {
		t.Fatal("a policy change altered the 02a identity, which names no policy")
	}
	_ = planBefore
}

// TestStageIdentityNamesOnlyTheInputsItsRowsRead pins the `01a`-`02a` identity
// inputs against `run-contract.md#6`. A release seed, a plan seed, the
// implementation scope, or an unrelated component version must not re-run a
// pipeline stage whose rows cannot change.
func TestStageIdentityNamesOnlyTheInputsItsRowsRead(t *testing.T) {
	stages := []iocontracts.PipelineStageStem{
		iocontracts.Stem01aReadCADEvolveMetadata,
		iocontracts.Stem01bSelectProgramPool,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem01eWriteExternalDatasetManifest,
		iocontracts.Stem02aExtractCadQueryAST,
	}
	fixture := func() *environment {
		return &environment{
			runDir: t.TempDir(),
			logger: newLogger(LogLevelError, &bytes.Buffer{}),
			manifest: iocontracts.RunManifest{
				ExternalDataset: iocontracts.ExternalDatasetRef{
					URI:           "file:///dataset.parquet",
					Revision:      "sha256:revision-1",
					SchemaVersion: "cadevolve-parquet-v1",
				},
				Selection: iocontracts.SelectionRef{
					PolicySHA256: iocontracts.Sha256("a" + strings.Repeat("0", 63)),
				},
				PlanSeed:            7,
				ReleaseSeed:         11,
				JournalShardCount:   4,
				ImplementationScope: "p0",
				ComponentVersions: iocontracts.ComponentVersions{
					MetadataReader:                "1",
					Selection:                     "2",
					Fetcher:                       "3",
					Normalization:                 "4",
					ExternalDatasetManifestSchema: "5",
					ASTExtractor:                  "6",
					Canonicalization:              iocontracts.CanonicalizationVersion,
					Renderer:                      "7",
				},
			},
		}
	}
	identities := func(environment *environment) map[iocontracts.PipelineStageStem]iocontracts.Sha256 {
		values := map[iocontracts.PipelineStageStem]iocontracts.Sha256{}
		for _, pipelineStage := range stages {
			value, err := environment.pipelineStageIdentity(pipelineStage)
			if err != nil {
				t.Fatalf("%s identity: %v", pipelineStage, err)
			}
			values[pipelineStage] = value
		}
		return values
	}

	unrelated := []struct {
		name   string
		mutate func(*environment)
	}{
		{"release seed", func(e *environment) { e.manifest.ReleaseSeed++ }},
		{"plan seed", func(e *environment) { e.manifest.PlanSeed++ }},
		{"implementation scope", func(e *environment) { e.manifest.ImplementationScope = "p1" }},
		{"external dataset URI", func(e *environment) { e.manifest.ExternalDataset.URI = "file:///other.parquet" }},
		{"renderer version", func(e *environment) { e.manifest.ComponentVersions.Renderer = "99" }},
	}
	for _, testCase := range unrelated {
		environment := fixture()
		before := identities(environment)
		testCase.mutate(environment)
		after := identities(environment)
		for _, pipelineStage := range stages {
			if before[pipelineStage] != after[pipelineStage] {
				t.Errorf("%s changed the %s identity, which does not read it", testCase.name, pipelineStage)
			}
		}
	}

	named := []struct {
		name    string
		mutate  func(*environment)
		changes []iocontracts.PipelineStageStem
	}{
		{
			"external dataset revision",
			func(e *environment) { e.manifest.ExternalDataset.Revision = "sha256:revision-2" },
			[]iocontracts.PipelineStageStem{
				iocontracts.Stem01aReadCADEvolveMetadata,
				iocontracts.Stem01cFetchProgramPool,
			},
		},
		{
			"external dataset schema",
			func(e *environment) { e.manifest.ExternalDataset.SchemaVersion = "cadevolve-parquet-v2" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem01aReadCADEvolveMetadata},
		},
		{
			"selection policy hash",
			func(e *environment) {
				e.manifest.Selection.PolicySHA256 = iocontracts.Sha256("b" + strings.Repeat("0", 63))
			},
			[]iocontracts.PipelineStageStem{iocontracts.Stem01bSelectProgramPool},
		},
		{
			"journal shard count",
			func(e *environment) { e.manifest.JournalShardCount = 8 },
			[]iocontracts.PipelineStageStem{
				iocontracts.Stem01dNormalizePrograms,
				iocontracts.Stem02aExtractCadQueryAST,
			},
		},
		{
			"metadata reader version",
			func(e *environment) { e.manifest.ComponentVersions.MetadataReader = "9" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem01aReadCADEvolveMetadata},
		},
		{
			"selection version",
			func(e *environment) { e.manifest.ComponentVersions.Selection = "9" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem01bSelectProgramPool},
		},
		{
			"fetcher version",
			func(e *environment) { e.manifest.ComponentVersions.Fetcher = "9" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem01cFetchProgramPool},
		},
		{
			"normalization version",
			func(e *environment) { e.manifest.ComponentVersions.Normalization = "9" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem01dNormalizePrograms},
		},
		{
			"external dataset manifest schema version",
			func(e *environment) { e.manifest.ComponentVersions.ExternalDatasetManifestSchema = "9" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem01eWriteExternalDatasetManifest},
		},
		{
			"ast extractor version",
			func(e *environment) { e.manifest.ComponentVersions.ASTExtractor = "9" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem02aExtractCadQueryAST},
		},
		{
			"canonicalization version",
			func(e *environment) { e.manifest.ComponentVersions.Canonicalization = "cadqa-v2" },
			[]iocontracts.PipelineStageStem{iocontracts.Stem02aExtractCadQueryAST},
		},
	}
	for _, testCase := range named {
		environment := fixture()
		before := identities(environment)
		testCase.mutate(environment)
		after := identities(environment)
		changed := map[iocontracts.PipelineStageStem]bool{}
		for _, pipelineStage := range testCase.changes {
			changed[pipelineStage] = true
		}
		for _, pipelineStage := range stages {
			if changed[pipelineStage] && before[pipelineStage] == after[pipelineStage] {
				t.Errorf("%s did not change the %s identity, which reads it", testCase.name, pipelineStage)
			}
			if !changed[pipelineStage] && before[pipelineStage] != after[pipelineStage] {
				t.Errorf("%s changed the %s identity, which does not read it", testCase.name, pipelineStage)
			}
		}
	}
}

// TestComponentVersionsNameTheConstructorPass pins that the run manifest's
// constructor version is the 03b pass version. The plan and unit identities read
// it, so a hardcoded value would survive a constructor change and reuse records
// the new constructor did not produce.
func TestComponentVersionsNameTheConstructorPass(t *testing.T) {
	versions := componentVersions()
	if versions.Constructor != construct_task_definitions.ConstructorVersion {
		t.Fatalf("manifest constructor version is %q, want %q", versions.Constructor, construct_task_definitions.ConstructorVersion)
	}
}
