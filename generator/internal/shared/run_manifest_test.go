package shared_test

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// manifest returns a manifest with distinct values in the fields the tests
// change, so a difference is attributable.
func manifest() iocontracts.RunManifest {
	return iocontracts.RunManifest{
		RunID:               "cadqarun:stored",
		RunNumber:           1,
		SchemaVersion:       1,
		GeneratorVersion:    "generator",
		ImplementationScope: iocontracts.ScopeP0,
		ExternalDataset: iocontracts.ExternalDatasetRef{
			URI:           "cadevolve.parquet",
			Revision:      "revision-1",
			SchemaVersion: "schema-1",
		},
		Selection: iocontracts.SelectionRef{
			PolicySHA256: "selection-hash",
		},
		PlanSeed:          7,
		ReleaseSeed:       11,
		JournalShardCount: 16,
		ComponentVersions: iocontracts.ComponentVersions{
			Planner:     "planner-1",
			Constructor: "constructor-1",
		},
		PolicyFiles: iocontracts.PolicyFiles{
			Checks:  iocontracts.PolicyFileRef{Version: 1, SHA256: "checks-1"},
			Prompts: iocontracts.PromptFileRef{Version: "prompt-v1", SHA256: "prompts-1"},
		},
	}
}

func TestRunIdentityDifferenceNamesTheChangedField(t *testing.T) {
	stored := manifest()

	if difference := shared.RunIdentityDifference(stored, stored); difference != "" {
		t.Fatalf("identical manifests differ at %q", difference)
	}

	changed := manifest()
	changed.ReleaseSeed = 12
	if difference := shared.RunIdentityDifference(stored, changed); difference != "release_seed" {
		t.Fatalf("release seed difference = %q, want release_seed", difference)
	}

	changed = manifest()
	changed.ComponentVersions.Constructor = "constructor-2"
	if difference := shared.RunIdentityDifference(stored, changed); difference != "component_versions.constructor" {
		t.Fatalf("constructor difference = %q, want component_versions.constructor", difference)
	}

	changed = manifest()
	changed.PolicyFiles.Checks.SHA256 = "checks-2"
	if difference := shared.RunIdentityDifference(stored, changed); difference != "policy_files.checks.sha256" {
		t.Fatalf("checks policy difference = %q, want policy_files.checks.sha256", difference)
	}

	changed = manifest()
	benchmark := iocontracts.ExternalBenchmark{ID: "benchmark"}
	changed.ExternalBenchmark = &benchmark
	if difference := shared.RunIdentityDifference(stored, changed); difference != "external_benchmark" {
		t.Fatalf("benchmark difference = %q, want external_benchmark", difference)
	}
}
