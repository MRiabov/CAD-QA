package shared

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestExternalDatasetManifestSHA256IgnoresCreatedAt pins
// 01e-write-external-dataset-manifest.md: created_at is not an input to any
// hash, so a re-export keeps its release id.
func TestExternalDatasetManifestSHA256IgnoresCreatedAt(t *testing.T) {
	manifest := iocontracts.ExternalDatasetManifest{
		ManifestVersion:        1,
		CreatedAt:              "2026-11-27T00:00:00Z",
		CacheRevision:          "fixture",
		NormalizedProgramCount: 3,
	}
	first, err := ExternalDatasetManifestSHA256(manifest)
	if err != nil {
		t.Fatalf("hash first: %v", err)
	}
	manifest.CreatedAt = "2026-11-28T00:00:00Z"
	second, err := ExternalDatasetManifestSHA256(manifest)
	if err != nil {
		t.Fatalf("hash second: %v", err)
	}
	if first != second {
		t.Fatalf("created_at changed the manifest hash")
	}
	manifest.NormalizedProgramCount = 4
	third, err := ExternalDatasetManifestSHA256(manifest)
	if err != nil {
		t.Fatalf("hash third: %v", err)
	}
	if third == first {
		t.Fatalf("a count change did not change the manifest hash")
	}
}
