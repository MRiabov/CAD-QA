package run

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func writeDevCacheTestPart(t *testing.T, directory string, status iocontracts.RuntimeStatus) {
	t.Helper()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("create part directory: %v", err)
	}
	path := filepath.Join(directory, "runtime_program.parquet")
	if err := shared.WriteParquetPart(path, []iocontracts.RuntimeProgramRow{{
		ProgramID:     "cadqaprog:" + strings.Repeat("a", 64),
		RuntimeStatus: status,
	}}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02bExecuteCadQuery,
		UnitKey:                "unit",
		ArtifactIdentitySHA256: "identity",
		SchemaVersion:          "cadqa-runtime-v3",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write part: %v", err)
	}
}

func devCacheFixture(t *testing.T) *environment {
	t.Helper()
	environment := identityFixtureEnvironment(t)
	environment.runDir = t.TempDir()
	environment.cache = shared.Cache{Root: t.TempDir()}
	environment.manifest.RunID = "cadqarun:dev-test"
	environment.options.CacheMode = CacheModeDev
	return environment
}

func devCacheKeys(t *testing.T, environment *environment, programSHA256, astResult string) (iocontracts.Sha256, iocontracts.Sha256, iocontracts.Sha256) {
	t.Helper()
	plan := runtimeCapturePlan{CapturedStates: 1, ProbedStates: 1}
	exactKey, err := environment.runtimeUnitIdentity(programSHA256, astResult, plan)
	if err != nil {
		t.Fatalf("exact key: %v", err)
	}
	legacyKey, err := environment.legacyRuntimeUnitIdentity(programSHA256, astResult)
	if err != nil {
		t.Fatalf("legacy key: %v", err)
	}
	devKey, err := environment.runtimeDevKey(programSHA256, astResult)
	if err != nil {
		t.Fatalf("dev key: %v", err)
	}
	return exactKey, legacyKey, devKey
}

// TestRuntimeDevKeyNamesOnlyTheStructuralInputs pins the dev key. The atoms a
// declared rule narrows must not rewrite it; the structural versions must.
func TestRuntimeDevKeyNamesOnlyTheStructuralInputs(t *testing.T) {
	fixture := identityFixtureEnvironment(t)
	base, err := fixture.runtimeDevKey("program", "ast-result")
	if err != nil {
		t.Fatalf("dev key: %v", err)
	}

	for _, change := range []struct {
		name   string
		change func(*environment)
	}{
		{"runtime extractor", func(e *environment) { e.manifest.ComponentVersions.RuntimeExtractor = "6" }},
		{"AST extractor", func(e *environment) { e.manifest.ComponentVersions.ASTExtractor = "4" }},
		{"cadquery", func(e *environment) { e.manifest.ComponentVersions.CadQuery = "2.9.0" }},
		{"python", func(e *environment) { e.manifest.ComponentVersions.Python = "3.13.0" }},
		{"OCP", func(e *environment) { e.manifest.ComponentVersions.OCP = "7.9.0" }},
		{"memory limit", func(e *environment) { e.manifest.ExecutionEnvironment.MemoryLimitBytes = 1 << 30 }},
		{"timeout", func(e *environment) { e.manifest.ExecutionEnvironment.TimeoutSeconds = 90 }},
		{"worker request limit", func(e *environment) { e.manifest.ExecutionEnvironment.WorkerRequestLimit = 32 }},
		{"scope record", func(e *environment) {
			e.manifest.PolicyFiles.ScopeConstants.SHA256 = iocontracts.Sha256("b" + strings.Repeat("0", 63))
		}},
		{"implementation scope", func(e *environment) { e.manifest.ImplementationScope = iocontracts.ScopeP1 }},
	} {
		fresh := identityFixtureEnvironment(t)
		change.change(fresh)
		got, err := fresh.runtimeDevKey("program", "ast-result")
		if err != nil {
			t.Fatalf("%s: %v", change.name, err)
		}
		if got != base {
			t.Fatalf("%s changed the dev key", change.name)
		}
	}

	other, err := fixture.runtimeDevKey("other-program", "ast-result")
	if err != nil {
		t.Fatalf("other program: %v", err)
	}
	if other == base {
		t.Fatal("the program did not change the dev key")
	}
	otherAST, err := fixture.runtimeDevKey("program", "other-ast-result")
	if err != nil {
		t.Fatalf("other AST: %v", err)
	}
	if otherAST == base {
		t.Fatal("the AST result did not change the dev key")
	}

	structural, err := runtimeDevKeyFor("program", "ast-result", "cadqa-runtime-v4", iocontracts.CanonicalizationVersion)
	if err != nil {
		t.Fatalf("structural key: %v", err)
	}
	if structural == base {
		t.Fatal("the runtime schema did not change the dev key")
	}
	canonical, err := runtimeDevKeyFor("program", "ast-result", iocontracts.RuntimeSchemaVersion, "other-canonicalization")
	if err != nil {
		t.Fatalf("canonical key: %v", err)
	}
	if canonical == base {
		t.Fatal("canonicalization did not change the dev key")
	}
}

// TestLegacyRuntimeUnitIdentityMatchesPreO3b pins the one bounded bridge that
// lets a dev run reuse the O3b cache. The literal is the pre-O3b composition,
// refreshed when the AST schema and extractor versions changed with the path
// withdrawal (DS-REQ-50).
func TestLegacyRuntimeUnitIdentityMatchesPreO3b(t *testing.T) {
	environment := identityFixtureEnvironment(t)
	// The legacy namespace was written under the 30-second execution
	// environment. Pin that value: the bridge is tested against the keys it must
	// adopt, and the current 60-second default is a different environment that
	// invalidates those entries.
	environment.manifest.ExecutionEnvironment.TimeoutSeconds = 30
	got, err := environment.legacyRuntimeUnitIdentity("program", "ast-result")
	if err != nil {
		t.Fatalf("legacy key: %v", err)
	}
	const want = "3bd38303e93bbca33b2ade8395626714eaf58c6644003d1b45f32096c30b31ad"
	if got != want {
		t.Fatalf("legacy key = %s, want %s", got, want)
	}
}

func TestDevCacheBootstrapPromotesExactAndLegacy(t *testing.T) {
	t.Run("exact", func(t *testing.T) {
		environment := devCacheFixture(t)
		exactKey, legacyKey, devKey := devCacheKeys(t, environment, "program", "ast-result")
		writeDevCacheTestPart(t, environment.cache.EntryDirectory(iocontracts.Stem02bExecuteCadQuery, exactKey), iocontracts.RuntimeStatusSuccess)

		target := filepath.Join(t.TempDir(), "part")
		lookup, err := environment.restoreRuntimeDev("program", "ast-result", devKey, exactKey, target)
		if err != nil {
			t.Fatalf("restore: %v", err)
		}
		if !lookup.Hit || lookup.From != "exact" || lookup.FromExactKey != exactKey {
			t.Fatalf("lookup = %+v, want exact hit", lookup)
		}
		if succeeded, err := runtimeSucceeded(target); err != nil || !succeeded {
			t.Fatalf("restored part is not a success: %v", err)
		}
		if _, err := os.Stat(environment.cache.DevEntryPartDirectory(iocontracts.Stem02bExecuteCadQuery, devKey)); err != nil {
			t.Fatalf("dev entry was not promoted: %v", err)
		}
		if legacyKey == exactKey {
			t.Fatal("legacy and exact keys unexpectedly match")
		}
	})

	t.Run("legacy", func(t *testing.T) {
		environment := devCacheFixture(t)
		exactKey, legacyKey, devKey := devCacheKeys(t, environment, "program", "ast-result")
		writeDevCacheTestPart(t, environment.cache.EntryDirectory(iocontracts.Stem02bExecuteCadQuery, legacyKey), iocontracts.RuntimeStatusSuccess)

		target := filepath.Join(t.TempDir(), "part")
		lookup, err := environment.restoreRuntimeDev("program", "ast-result", devKey, exactKey, target)
		if err != nil {
			t.Fatalf("restore: %v", err)
		}
		if !lookup.Hit || lookup.From != "legacy" || lookup.FromExactKey != legacyKey {
			t.Fatalf("lookup = %+v, want legacy hit", lookup)
		}
		if succeeded, err := runtimeSucceeded(target); err != nil || !succeeded {
			t.Fatalf("restored part is not a success: %v", err)
		}
		if _, err := os.Stat(environment.cache.DevEntryPartDirectory(iocontracts.Stem02bExecuteCadQuery, devKey)); err != nil {
			t.Fatalf("dev entry was not promoted: %v", err)
		}
	})
}

func TestDevCacheReplaceSupersedesAnOlderResult(t *testing.T) {
	cache := shared.Cache{Root: t.TempDir()}
	key := iocontracts.Sha256("dev-key")
	success := t.TempDir()
	writeDevCacheTestPart(t, success, iocontracts.RuntimeStatusSuccess)
	if err := cache.StoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, key, success, true); err != nil {
		t.Fatalf("store success: %v", err)
	}
	failure := t.TempDir()
	writeDevCacheTestPart(t, failure, iocontracts.RuntimeStatusFailure)
	if err := cache.StoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, key, failure, true); err != nil {
		t.Fatalf("replace with failure: %v", err)
	}
	target := filepath.Join(t.TempDir(), "part")
	hit, err := cache.RestoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, key, target)
	if err != nil || !hit {
		t.Fatalf("restore replaced entry: hit=%v err=%v", hit, err)
	}
	if succeeded, err := runtimeSucceeded(target); err != nil || succeeded {
		t.Fatalf("replaced entry is still a success: %v", err)
	}
}

func TestDevCacheBootstrapMissingLegacyIsAMiss(t *testing.T) {
	environment := devCacheFixture(t)
	exactKey, _, devKey := devCacheKeys(t, environment, "program", "ast-result")
	target := filepath.Join(t.TempDir(), "part")
	lookup, err := environment.restoreRuntimeDev("program", "ast-result", devKey, exactKey, target)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if lookup.Hit {
		t.Fatalf("lookup = %+v, want a miss", lookup)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("a miss wrote the target: %v", err)
	}
}

func TestDevCachePromotesARejectionRow(t *testing.T) {
	environment := devCacheFixture(t)
	exactKey, _, devKey := devCacheKeys(t, environment, "program", "ast-result")
	writeDevCacheTestPart(t, environment.cache.EntryDirectory(iocontracts.Stem02bExecuteCadQuery, exactKey), iocontracts.RuntimeStatusFailure)

	target := filepath.Join(t.TempDir(), "part")
	lookup, err := environment.restoreRuntimeDev("program", "ast-result", devKey, exactKey, target)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !lookup.Hit || lookup.From != "exact" {
		t.Fatalf("lookup = %+v, want exact hit", lookup)
	}
	program := iocontracts.NormalizedProgram{ProgramID: "cadqaprog:test", ProgramSHA256: "program"}
	if err := environment.restoreRuntimeDevFailure(program, devKey, lookup); err != nil {
		t.Fatalf("restore failure row: %v", err)
	}
}

// TestRuntimeDevKeySelectsThreeOfAThousand pins the record-level selectivity:
// changing three program hashes changes exactly three dev keys.
func TestRuntimeDevKeySelectsThreeOfAThousand(t *testing.T) {
	keys := make(map[iocontracts.Sha256]string, 1000)
	for index := 0; index < 1000; index++ {
		program := fmt.Sprintf("program-%04d", index)
		key, err := runtimeDevKeyFor(program, "ast-"+program, iocontracts.RuntimeSchemaVersion, iocontracts.CanonicalizationVersion)
		if err != nil {
			t.Fatalf("dev key %d: %v", index, err)
		}
		keys[key] = program
	}
	changed := map[string]bool{}
	for index := 0; index < 3; index++ {
		program := fmt.Sprintf("program-%04d", index)
		key, err := runtimeDevKeyFor(program+"-changed", "ast-"+program+"-changed", iocontracts.RuntimeSchemaVersion, iocontracts.CanonicalizationVersion)
		if err != nil {
			t.Fatalf("changed key %d: %v", index, err)
		}
		if _, exists := keys[key]; exists {
			t.Fatalf("changed record %d collided with an unchanged key", index)
		}
		changed[program] = true
	}
	if len(changed) != 3 {
		t.Fatalf("changed %d records, want 3", len(changed))
	}
}
