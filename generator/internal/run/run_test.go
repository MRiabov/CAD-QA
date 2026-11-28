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

func TestRunRequiresExternalBenchmarkForRelease(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), append(baseRunArgs(), "--scope", "p1"), &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
	if !strings.Contains(stderr.String(), "--external-benchmark") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRequiresExternalBenchmarkSplitForRelease(t *testing.T) {
	args := []string{
		"run",
		"--external-dataset", "cache",
		"--external-dataset-revision", "rev",
		"--selection-policy", "selection.yaml",
		"--plan-seed", "1",
		"--release-seed", "2",
		"--scope", "p1",
		"--external-benchmark", "bench",
		"--external-benchmark-id", "bench-id",
		"--external-benchmark-revision", "bench-rev",
	}
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, &stdout, &stderr)
	if code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, ExitBlocked, stderr.String())
	}
	if !strings.Contains(stderr.String(), "--external-benchmark-split") {
		t.Fatalf("stderr = %q", stderr.String())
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
				TimeoutSeconds:     30,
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
	environment.manifest.ExecutionEnvironment.TimeoutSeconds = 60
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
	environment := identityFixtureEnvironment()
	environment.runDir = t.TempDir()
	partsDirectory := filepath.Join(environment.runDir, "02b-execute-cadquery", "parts")
	current, err := environment.runtimeUnitIdentity("current", "")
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
