package shared

import (
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// ExternalDatasetManifestSHA256 hashes the canonical JSON of an external
// dataset manifest with created_at cleared. 01e-write-external-dataset-manifest.md
// states that created_at is not an input to any hash, so two runs over the same
// inputs differ in created_at and in nothing else.
func ExternalDatasetManifestSHA256(manifest iocontracts.ExternalDatasetManifest) (iocontracts.Sha256, error) {
	manifest.CreatedAt = ""
	return SHA256Canonical(manifest)
}
