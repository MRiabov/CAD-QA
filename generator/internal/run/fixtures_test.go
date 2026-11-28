package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// coverageCapabilitySet is the closed capability list of
// pipeline/testing/fixtures/README.md.
var coverageCapabilitySet = []FixtureCapability{
	FixtureSeveralSolidStates,
	FixturePairRelation,
	FixtureCadQueryProfile,
	FixtureCadQueryWorkplane,
	FixtureFeatureAddedRegion,
}

// unrealizedCapabilities names every capability no committed fixture declares
// and why. A capability is added here only with the extraction gap that stops a
// fixture from exercising it, so growing the closed list fails this test until
// the fixture or the gap is recorded.
var unrealizedCapabilities = map[FixtureCapability]string{
	FixturePairRelation: "02b does not write runtime_pair_distances yet, so no program has a pair measurement",
}

func TestCoverageFixturesAreWellFormed(t *testing.T) {
	document := readCoverageFixtures(t)

	if document.FixtureSetVersion != 1 {
		t.Fatalf("fixture_set_version is %d, want 1", document.FixtureSetVersion)
	}
	for name, value := range map[string]string{
		"cache_revision":       document.CacheRevision,
		"cache_schema_version": document.CacheSchemaVersion,
	} {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("%s is empty", name)
		}
	}
	if document.PoolRowCount <= 0 {
		t.Fatalf("pool_row_count is %d, want a positive count", document.PoolRowCount)
	}
	if len(document.Programs) == 0 {
		t.Fatal("coverage fixture set has no programs")
	}

	fixtureIDs := map[string]bool{}
	cadevolveIDs := map[string]bool{}
	hashes := map[string]bool{}
	for _, program := range document.Programs {
		if program.FixtureID == "" {
			t.Fatal("fixture_id is empty")
		}
		if fixtureIDs[program.FixtureID] {
			t.Fatalf("fixture_id %s repeats", program.FixtureID)
		}
		fixtureIDs[program.FixtureID] = true
		if cadevolveIDs[program.CADEvolveID] {
			t.Fatalf("source_id %s appears in two fixtures", program.CADEvolveID)
		}
		cadevolveIDs[program.CADEvolveID] = true
		if hashes[program.ProgramSHA256] {
			t.Fatalf("program_sha256 %s appears in two fixtures", program.ProgramSHA256)
		}
		hashes[program.ProgramSHA256] = true

		if !sha256Pattern.MatchString(program.ProgramSHA256) {
			t.Fatalf("fixture %s: program_sha256 %q is not a sha256", program.FixtureID, program.ProgramSHA256)
		}
		if got := string(shared.SHA256Bytes([]byte(program.NormalizedText))); got != program.ProgramSHA256 {
			t.Fatalf("fixture %s: program_sha256 does not hash normalized_text", program.FixtureID)
		}
		if !strings.HasSuffix(program.NormalizedText, "\n") || strings.HasSuffix(program.NormalizedText, "\n\n") {
			t.Fatalf("fixture %s: normalized_text does not end with exactly one newline", program.FixtureID)
		}
		if program.FeatureTags == nil {
			t.Fatalf("fixture %s: source_feature_tags is null, want a list", program.FixtureID)
		}
		if program.UpstreamSubtree != "CADEvolve-C" && program.UpstreamSubtree != "CADEvolve-P" {
			t.Fatalf("fixture %s: source_subtree %q is not a CADEvolve subtree", program.FixtureID, program.UpstreamSubtree)
		}
		for _, capability := range program.Capabilities {
			if !isFixtureCapability(capability) {
				t.Fatalf("fixture %s: capability %q is not in the closed set", program.FixtureID, capability)
			}
		}
	}
}

func TestCoverageFixturesDeclareEveryCapability(t *testing.T) {
	document := readCoverageFixtures(t)

	declared := map[string]bool{}
	for _, program := range document.Programs {
		if len(program.Capabilities) == 0 {
			t.Fatalf("fixture %s declares no capability", program.FixtureID)
		}
		for _, capability := range program.Capabilities {
			declared[capability] = true
		}
	}
	for _, capability := range coverageCapabilitySet {
		if declared[string(capability)] {
			if _, unrealized := unrealizedCapabilities[capability]; unrealized {
				t.Fatalf("capability %q is both declared and listed as unrealized", capability)
			}
			continue
		}
		if reason, unrealized := unrealizedCapabilities[capability]; unrealized {
			if strings.TrimSpace(reason) == "" {
				t.Fatalf("capability %q is unrealized with no recorded reason", capability)
			}
			continue
		}
		t.Fatalf("capability %q is neither declared by a fixture nor recorded as unrealized", capability)
	}
}

func TestRejectionFixturesAreWellFormed(t *testing.T) {
	document := readRejectionFixtures(t)

	if document.FixtureSetVersion != 1 {
		t.Fatalf("fixture_set_version is %d, want 1", document.FixtureSetVersion)
	}
	if len(document.Programs) == 0 {
		t.Fatal("rejection fixture set has no programs")
	}
	coverageHashes := map[string]bool{}
	for _, program := range readCoverageFixtures(t).Programs {
		coverageHashes[program.ProgramSHA256] = true
	}

	fixtureIDs := map[string]bool{}
	for _, program := range document.Programs {
		if program.FixtureID == "" {
			t.Fatal("fixture_id is empty")
		}
		if fixtureIDs[program.FixtureID] {
			t.Fatalf("fixture_id %s repeats", program.FixtureID)
		}
		fixtureIDs[program.FixtureID] = true

		if !isPipelineStageStem(program.RejectsAt) {
			t.Fatalf("fixture %s: rejects_at %q is not a pipeline stage stem", program.FixtureID, program.RejectsAt)
		}
		if strings.TrimSpace(program.ExpectedReasonCode) == "" {
			t.Fatalf("fixture %s has no expected_reason_code", program.FixtureID)
		}
		if !program.ExpectedDisposition.IsValid() {
			t.Fatalf("fixture %s: expected_disposition %q is not in the closed set", program.FixtureID, program.ExpectedDisposition)
		}
		if !sha256Pattern.MatchString(program.ProgramSHA256) {
			t.Fatalf("fixture %s: program_sha256 %q is not a sha256", program.FixtureID, program.ProgramSHA256)
		}
		if got := string(shared.SHA256Bytes([]byte(program.ProgramText))); got != program.ProgramSHA256 {
			t.Fatalf("fixture %s: program_sha256 does not hash program_text", program.FixtureID)
		}
		if coverageHashes[program.ProgramSHA256] {
			t.Fatalf("fixture %s is in both the coverage and rejection sets", program.FixtureID)
		}
	}
}

func TestSupportFixturesHashTheCoverageSet(t *testing.T) {
	root := testRepositoryRoot(t)
	document := readCoverageFixtures(t)

	fixtures, err := loadSupportFixturesFrom(filepath.Join(root, coverageFixturesPath))
	if err != nil {
		t.Fatalf("load support fixtures: %v", err)
	}
	if fixtures.Count != len(document.Programs) {
		t.Fatalf("fixture count is %d, want %d", fixtures.Count, len(document.Programs))
	}

	hashes := make([]string, 0, len(document.Programs))
	for _, program := range document.Programs {
		hashes = append(hashes, program.ProgramSHA256)
	}
	want, err := supportFixturesFromHashes(hashes)
	if err != nil {
		t.Fatalf("hash fixture set: %v", err)
	}
	if fixtures.FixtureSetSHA256 != want.FixtureSetSHA256 {
		t.Fatalf("fixture_set_sha256 is %s, want %s", fixtures.FixtureSetSHA256, want.FixtureSetSHA256)
	}

	reversed := make([]string, len(hashes))
	for index, hash := range hashes {
		reversed[len(hashes)-1-index] = hash
	}
	shuffled, err := supportFixturesFromHashes(reversed)
	if err != nil {
		t.Fatalf("hash reversed fixture set: %v", err)
	}
	if shuffled.FixtureSetSHA256 != fixtures.FixtureSetSHA256 {
		t.Fatal("fixture_set_sha256 depends on the fixture order")
	}
}

// TestSupportFixturesIgnoreThePipelinePool proves the run manifest hashes the
// coverage set, not the three-row end-to-end pool: the two sets are different
// contracts and a shared count would hide one being swapped for the other.
func TestSupportFixturesIgnoreTheEndToEndPool(t *testing.T) {
	root := testRepositoryRoot(t)
	poolPath := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "pipeline-pool.json")
	data, err := os.ReadFile(poolPath)
	if err != nil {
		t.Fatalf("read pipeline pool: %v", err)
	}
	var pool struct {
		Programs []struct {
			ProgramSHA256 string `json:"program_sha256"`
		} `json:"programs"`
	}
	if err := json.Unmarshal(data, &pool); err != nil {
		t.Fatalf("decode pipeline pool: %v", err)
	}
	hashes := make([]string, 0, len(pool.Programs))
	for _, program := range pool.Programs {
		hashes = append(hashes, program.ProgramSHA256)
	}
	poolFixtures, err := supportFixturesFromHashes(hashes)
	if err != nil {
		t.Fatalf("hash pipeline pool: %v", err)
	}
	coverageFixtures, err := loadSupportFixturesFrom(filepath.Join(root, coverageFixturesPath))
	if err != nil {
		t.Fatalf("load support fixtures: %v", err)
	}
	if len(pool.Programs) == 0 || poolFixtures.FixtureSetSHA256 == coverageFixtures.FixtureSetSHA256 {
		t.Fatal("the coverage set and the pipeline pool hash to the same fixture set")
	}
}

func readCoverageFixtures(t *testing.T) coverageFixtureDocument {
	t.Helper()
	root := testRepositoryRoot(t)
	document, err := loadCoverageFixturesFrom(filepath.Join(root, coverageFixturesPath))
	if err != nil {
		t.Fatalf("load coverage fixtures: %v", err)
	}
	return document
}

func readRejectionFixtures(t *testing.T) rejectionFixtureDocument {
	t.Helper()
	root := testRepositoryRoot(t)
	document, err := loadRejectionFixturesFrom(filepath.Join(root, rejectionFixturesPath))
	if err != nil {
		t.Fatalf("load rejection fixtures: %v", err)
	}
	return document
}

func isFixtureCapability(value string) bool {
	for _, capability := range coverageCapabilitySet {
		if string(capability) == value {
			return true
		}
	}
	return false
}

func isPipelineStageStem(value iocontracts.PipelineStageStem) bool {
	for _, stem := range iocontracts.AllStages {
		if stem == value {
			return true
		}
	}
	return false
}
