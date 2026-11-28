package validate_and_export_release

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestReleaseIDFixtureMatchesResidualSampleTool pins the release id of one
// documented input set. The residual sample tool computes the same id from the
// same run manifest before a release exists; the Python test in
// tests/manual_verification/test_residual_sample.py pins this constant too, so
// the two implementations cannot drift.
func TestReleaseIDFixtureMatchesResidualSampleTool(t *testing.T) {
	const want = "cadqarel:6cfcaead5e485a749e24beb5f1cbcfe2d9bf7f522b3be5ff17a82eb2aee33aab"
	manifest := iocontracts.ExternalDatasetManifest{
		ManifestVersion:        1,
		Status:                 iocontracts.ManifestComplete,
		CacheRevision:          "sha256:revision",
		CacheURI:               "/cache/cadevolve.parquet",
		CacheSchemaVersion:     "cadevolve-parquet-v1",
		SelectionPolicyVersion: 1,
		Seed:                   7,
		ActiveCount:            3,
		ReserveCount:           1,
		Exclusions:             map[iocontracts.ExclusionReason]int{},
		CountsByTier:           map[iocontracts.Tier]int{},
		CountsByCollection:     map[iocontracts.UpstreamCollection]int{},
		CountsByFamily:         map[string]int{},
		NormalizedProgramCount: 3,
		DistinctProgramCount:   3,
		NormalizationVersion:   "cadqa-normalize-v1",
		InputHashSummary:       "input",
		OutputHashSummary:      "output",
		RejectionCounts:        map[string]int{},
		RejectionReasons:       map[string]int{},
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "external-dataset-manifest.json")
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	got, err := releaseID(Input{
		Manifest: iocontracts.RunManifest{
			ImplementationScope: "p0",
			ReleaseSeed:         7,
			PolicyFiles: iocontracts.PolicyFiles{
				Balance: iocontracts.PolicyFileRef{Version: 1, SHA256: "balance"},
				Prompts: iocontracts.PromptFileRef{Version: "cadqa_prompt_v1", SHA256: "prompts"},
			},
		},
		PromptTemplateVersion: "cadqa_prompt_v1",
		ExternalManifestPath:  path,
		GeneratorVersion:      "cadqa-generator/0.1.0",
	})
	if err != nil {
		t.Fatalf("release id: %v", err)
	}
	if string(data) != "" {
		t.Logf("external manifest: %s", string(data))
	}
	t.Logf("release id: %s", got)
	if got != want {
		t.Fatalf("release id = %s, want %s", got, want)
	}
}
