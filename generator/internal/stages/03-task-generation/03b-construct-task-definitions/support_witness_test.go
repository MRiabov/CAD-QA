package construct_task_definitions

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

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

// TestSupportTableOverCoverageFixtures is the witness tier: it builds each
// committed fixture's graph through 02a, 02b, and 02c, runs the derivation, and
// compares the result with the checked-in expected table.
//
// Set CADQA_SUPPORT_TABLE_OUT to regenerate the expected table after an
// intentional vocabulary or constructor change; review the diff before
// committing it.
func TestSupportTableOverCoverageFixtures(t *testing.T) {
	root := repositoryRoot(t)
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
	fixtures := make([]SupportFixture, 0, len(document.Programs))
	hashes := make([]string, 0, len(document.Programs))
	for _, program := range document.Programs {
		directory, normalized := buildGraph(t, program.NormalizedText)
		if normalized.ProgramSHA256 != program.ProgramSHA256 {
			t.Fatalf("fixture %s graph hash %s, want %s", program.FixtureID, normalized.ProgramSHA256, program.ProgramSHA256)
		}
		fixtures = append(fixtures, SupportFixture{
			FixtureID:                program.FixtureID,
			ProgramID:                normalized.ProgramID,
			ProgramSHA256:            normalized.ProgramSHA256,
			CadevolveProgramFamilyID: normalized.CadevolveProgramFamilyID,
			GraphDirectory:           directory,
		})
		hashes = append(hashes, normalized.ProgramSHA256)
	}
	fixtureSetSHA256, err := shared.SHA256Canonical(sortedStrings(hashes))
	if err != nil {
		t.Fatalf("hash fixture set: %v", err)
	}
	limits, err := loadScopeConstantsForTest(t, root).ConstructionLimits()
	if err != nil {
		t.Fatalf("scope construction limits: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	output, err := DeriveSupportTable(ctx, SupportInput{
		Fixtures:         fixtures,
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1, 2, 3, 4, 5},
		Seed:             7,
		PlanVersion:      3,
		Limits:           limits,
		FixtureSetSHA256: string(fixtureSetSHA256),
	})
	if err != nil {
		t.Fatalf("derive support table: %v", err)
	}
	for _, row := range output.Rows {
		if row.Supported && (row.WitnessProgramSHA256 == nil || row.ReasonCode != nil) {
			t.Fatalf("supported row %s/%s/%d is not witness-only", row.Dimension, row.Value, row.TaskReasoningStepCount)
		}
		if !row.Supported && (row.ReasonCode == nil || row.WitnessProgramSHA256 != nil) {
			t.Fatalf("unsupported row %s/%s/%d is not reason-only", row.Dimension, row.Value, row.TaskReasoningStepCount)
		}
	}
	expectedPath := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "support-table.json")
	if out := os.Getenv("CADQA_SUPPORT_TABLE_OUT"); out != "" {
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
		t.Fatalf("the coverage fixture set produced a different support table; regenerate with CADQA_SUPPORT_TABLE_OUT")
	}
}

func sortedStrings(values []string) []string {
	ordered := append([]string(nil), values...)
	sort.Strings(ordered)
	return ordered
}
