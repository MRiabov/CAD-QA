package select_program_pool

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func requiredFixtureRows() []iocontracts.ProgramMetadata {
	rows := make([]iocontracts.ProgramMetadata, 0, 5)
	for index := 0; index < 5; index++ {
		rows = append(rows, testMetadata(
			"prog-"+string(rune('a'+index)),
			"hash-"+string(rune('a'+index)),
		))
	}
	return rows
}

func TestRequiredIDsAreSelectedFirst(t *testing.T) {
	policy := testPolicy(7, 2)
	policy.RequiredIDs = []string{"prog-e"}
	selection := runSelection(t, requiredFixtureRows(), policy)
	if len(selection.ActiveIDs) != 2 {
		t.Fatalf("active ids = %v, want 2", selection.ActiveIDs)
	}
	found := false
	for _, id := range selection.ActiveIDs {
		if id == "prog-e" {
			found = true
		}
	}
	if !found {
		t.Fatalf("active ids = %v, want the required prog-e", selection.ActiveIDs)
	}
}

func TestRequiredIDsCountTowardTheActiveCount(t *testing.T) {
	policy := testPolicy(7, 1)
	policy.RequiredIDs = []string{"prog-a", "prog-b"}
	output := filepath.Join(t.TempDir(), "program-selection-initial.parquet")
	_, err := Run(context.Background(), Input{
		MetadataRows:           requiredFixtureRows(),
		Policy:                 policy,
		OutputPath:             output,
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err == nil || !strings.Contains(err.Error(), "does not fit the active count") {
		t.Fatalf("error = %v, want an active-count error", err)
	}
}

func TestRequiredIDOutsideTheScopeIsAnError(t *testing.T) {
	policy := testPolicy(7, 3)
	policy.RequiredIDs = []string{"prog-missing"}
	output := filepath.Join(t.TempDir(), "program-selection-initial.parquet")
	_, err := Run(context.Background(), Input{
		MetadataRows:           requiredFixtureRows(),
		Policy:                 policy,
		OutputPath:             output,
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	})
	if err == nil || !strings.Contains(err.Error(), "prog-missing") {
		t.Fatalf("error = %v, want one naming prog-missing", err)
	}
}
