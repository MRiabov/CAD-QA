package construct_task_definitions

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/fixturecache"
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// coverageFixtureDocument is the committed fixture set's shape. 03b's witness
// tier reads it directly: the fixture graph is derived here, not committed.
type coverageFixtureDocument struct {
	Programs []coverageFixtureProgram `json:"programs"`
}

type coverageFixtureProgram struct {
	FixtureID      string `json:"fixture_id"`
	CADEvolveID    string `json:"source_id"`
	NormalizedText string `json:"normalized_text"`
	ProgramSHA256  string `json:"program_sha256"`
}

// coverageSupportFixtures builds every committed fixture's graph through 02a,
// 02b, and 02c at one scope and returns the support fixtures plus the fixture
// set hash. The builds run concurrently, so the tier pays the Python worker
// startup once per fixture pair rather than once for the whole set.
func coverageSupportFixtures(t *testing.T, root string, scope iocontracts.ImplementationScope) ([]SupportFixture, string) {
	t.Helper()
	documentPath := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "coverage-fixtures.json")
	data, err := os.ReadFile(documentPath)
	if err != nil {
		t.Fatalf("read coverage fixtures: %v", err)
	}
	var document coverageFixtureDocument
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode coverage fixtures: %v", err)
	}
	if len(document.Programs) == 0 {
		t.Fatal("the coverage fixture set is empty")
	}
	texts := make([]string, len(document.Programs))
	for index, program := range document.Programs {
		texts[index] = program.NormalizedText
	}
	graphs := buildGraphsForScope(t, texts, scope)
	fixtures := make([]SupportFixture, 0, len(document.Programs))
	hashes := make([]string, 0, len(document.Programs))
	for index, program := range document.Programs {
		built := graphs[index]
		if built.err != nil {
			t.Fatalf("fixture %s graph: %v", program.FixtureID, built.err)
		}
		normalized := built.program
		if normalized.ProgramSHA256 != program.ProgramSHA256 {
			t.Fatalf("fixture %s graph hash %s, want %s", program.FixtureID, normalized.ProgramSHA256, program.ProgramSHA256)
		}
		fixtures = append(fixtures, SupportFixture{
			FixtureID:                program.FixtureID,
			ProgramID:                normalized.ProgramID,
			ProgramSHA256:            normalized.ProgramSHA256,
			CadevolveProgramFamilyID: normalized.CadevolveProgramFamilyID,
			GraphDirectory:           built.directory,
		})
		hashes = append(hashes, normalized.ProgramSHA256)
	}
	fixtureSetSHA256, err := shared.SHA256Canonical(sortedStrings(hashes))
	if err != nil {
		t.Fatalf("hash fixture set: %v", err)
	}
	return fixtures, string(fixtureSetSHA256)
}

// TestSupportTableOverCoverageFixtures is the P0 witness tier: it builds each
// committed fixture's graph, runs the derivation, and compares the result with
// the checked-in expected table.
//
// Set CADQA_SUPPORT_TABLE_OUT to regenerate the expected table after an
// intentional vocabulary or constructor change; review the diff before
// committing it.
func TestSupportTableOverCoverageFixtures(t *testing.T) {
	runSupportTableTier(t, supportTableTier{
		scope:              iocontracts.ScopeP0,
		steps:              []int{1, 2, 3, 4, 5},
		scopeConstantsPath: "generator/config/scope-constants.yaml",
		expectedFile:       "support-table.json",
		regenerateEnv:      "CADQA_SUPPORT_TABLE_OUT",
	})
}

// TestSupportTableOverCoverageFixturesP1 is the P1 witness tier. P1 runs the
// scope-only shortcut-resistance gate, so its expected table is derived at P1
// scope and covers the P1 tail through the policy's highest step.
//
// Set CADQA_SUPPORT_TABLE_P1_OUT to regenerate the expected table after an
// intentional fixture, vocabulary, or constructor change; review the diff
// before committing it.
func TestSupportTableOverCoverageFixturesP1(t *testing.T) {
	if os.Getenv("CADQA_P1_SUPPORT_TIER") == "" && os.Getenv("CADQA_SUPPORT_TABLE_P1_OUT") == "" {
		t.Skip("set CADQA_P1_SUPPORT_TIER=1 to run the P1 support witness tier")
	}
	runSupportTableTier(t, supportTableTier{
		scope:              iocontracts.ScopeP1,
		steps:              []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		scopeConstantsPath: "generator/config/p1/scope-constants.yaml",
		expectedFile:       "support-table-p1.json",
		regenerateEnv:      "CADQA_SUPPORT_TABLE_P1_OUT",
	})
}

// supportTableTier is one scope's witness-tier derivation.
type supportTableTier struct {
	scope              iocontracts.ImplementationScope
	steps              []int
	scopeConstantsPath string
	expectedFile       string
	regenerateEnv      string
}

func runSupportTableTier(t *testing.T, tier supportTableTier) {
	t.Helper()
	root := repositoryRoot(t)
	buildStart := time.Now()
	fixtures, fixtureSetSHA256 := coverageSupportFixtures(t, root, tier.scope)
	t.Logf("built %d fixture graphs in %s", len(fixtures), time.Since(buildStart).Round(time.Millisecond))
	scopeConstants, _, _, err := shared.LoadScopeConstants(filepath.Join(root, tier.scopeConstantsPath))
	if err != nil {
		t.Fatalf("load scope constants: %v", err)
	}
	limits, err := scopeConstants.ConstructionLimits()
	if err != nil {
		t.Fatalf("scope construction limits: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	input := SupportInput{
		Fixtures:         fixtures,
		Scope:            tier.scope,
		Steps:            tier.steps,
		Seed:             7,
		Jobs:             runtime.NumCPU(),
		PlanVersion:      3,
		Limits:           limits,
		FixtureSetSHA256: fixtureSetSHA256,
	}
	cache := fixturecache.Open(root)
	key, err := supportFixtureCacheKey(cache, root, input)
	if err != nil {
		t.Fatalf("support fixture cache key: %v", err)
	}
	restoreStart := time.Now()
	var output SupportOutput
	hit, err := cache.RestoreJSON("support-table", key, &output)
	if err != nil {
		// The cache is an optimization; a broken entry degrades to a derivation.
		t.Logf("fixture cache: restore support table: %v", err)
	}
	if hit {
		t.Logf("restored %d support rows in %s", len(output.Rows), time.Since(restoreStart).Round(time.Millisecond))
	} else {
		deriveStart := time.Now()
		output, err = DeriveSupportTable(ctx, input)
		if err != nil {
			t.Fatalf("derive support table: %v", err)
		}
		t.Logf("derived %d support rows in %s", len(output.Rows), time.Since(deriveStart).Round(time.Millisecond))
		if err := cache.StoreJSON("support-table", key, output); err != nil {
			t.Logf("fixture cache: store support table: %v", err)
		}
	}
	for _, row := range output.Rows {
		if row.Supported && (row.WitnessProgramSHA256 == nil || row.ReasonCode != nil) {
			t.Fatalf("supported row %s/%s/%d is not witness-only", row.Dimension, row.Value, row.TaskReasoningStepCount)
		}
		if !row.Supported && (row.ReasonCode == nil || row.WitnessProgramSHA256 != nil) {
			t.Fatalf("unsupported row %s/%s/%d is not reason-only", row.Dimension, row.Value, row.TaskReasoningStepCount)
		}
	}
	expectedPath := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", tier.expectedFile)
	if out := os.Getenv(tier.regenerateEnv); out != "" {
		encoded, err := json.MarshalIndent(output.Rows, "", "  ")
		if err != nil {
			t.Fatalf("encode expected table: %v", err)
		}
		if err := os.WriteFile(out, append(encoded, '\n'), 0o644); err != nil {
			t.Fatalf("write expected table: %v", err)
		}
		return
	}
	expectedData, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("read expected support table: %v", err)
	}
	var expected []iocontracts.TaskReasoningStepSupportRow
	if err := json.Unmarshal(expectedData, &expected); err != nil {
		t.Fatalf("decode expected support table: %v", err)
	}
	if !reflect.DeepEqual(expected, output.Rows) {
		t.Fatalf("the coverage fixture set produced a different %s support table; regenerate with %s", tier.expectedFile, tier.regenerateEnv)
	}
}

// supportFixtureCacheKey names one derivation by its declared key plus the
// content of the input closure that computes it. SupportCacheKey already names
// the graph identities, scope, steps, seed, limits, scope constants, and the
// declared versions; the content hash catches a constructor edit that did not
// bump a version.
func supportFixtureCacheKey(cache fixturecache.Cache, root string, input SupportInput) (string, error) {
	declared, err := SupportCacheKey(input)
	if err != nil {
		return "", err
	}
	contentHash, err := supportContentHash(root)
	if err != nil {
		return "", err
	}
	return cache.Key("support-table", string(declared), contentHash), nil
}

func supportContentHash(root string) (string, error) {
	return fixturecache.ContentHash(root, fixturecache.Spec{
		Trees: []string{
			"generator/internal/stages/03-task-generation",
			"generator/internal/iocontracts",
			"generator/internal/shared",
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

func sortedStrings(values []string) []string {
	ordered := append([]string(nil), values...)
	sort.Strings(ordered)
	return ordered
}
