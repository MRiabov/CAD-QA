package run

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestPipelineStage01aRestoresTheMetadataPartFromTheSharedCache pins the
// cache contract for a single-write pipeline stage: the metadata part depends
// only on the external dataset revision, its cache schema, and the metadata
// reader version, so a run that allocates a new run directory restores it
// instead of decoding every metadata row again.
func TestPipelineStage01aRestoresTheMetadataPartFromTheSharedCache(t *testing.T) {
	setup := newEndToEndSetup(t)
	manifest, err := buildManifest(setup.options)
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}
	pipelineStage := iocontracts.Stem01aReadCADEvolveMetadata

	firstDir := filepath.Join(setup.work, "run-first")
	if err := os.MkdirAll(firstDir, 0o755); err != nil {
		t.Fatalf("create first run directory: %v", err)
	}
	first, err := newEnvironment(firstDir, manifest, setup.options, newLogger(LogLevelError, &bytes.Buffer{}))
	if err != nil {
		t.Fatalf("first environment: %v", err)
	}
	firstResult, err := first.pipelineStage01a(context.Background())
	if err != nil {
		t.Fatalf("01a first pass: %v", err)
	}
	if firstResult.RowCount != int64(len(setup.pool.Programs)) {
		t.Fatalf("01a rows = %d, want %d", firstResult.RowCount, len(setup.pool.Programs))
	}
	if firstResult.UnitsReused != 0 || firstResult.UnitsRecomputed != 1 {
		t.Fatalf("01a first pass reused=%d recomputed=%d, want 0/1", firstResult.UnitsReused, firstResult.UnitsRecomputed)
	}
	identity, err := first.pipelineStageIdentity(pipelineStage)
	if err != nil {
		t.Fatalf("01a identity: %v", err)
	}
	if identity == "" {
		t.Fatal("01a identity is empty")
	}
	entry := first.cache.EntryDirectory(pipelineStage, identity)
	entries, err := os.ReadDir(entry)
	if err != nil {
		t.Fatalf("read 01a cache entry: %v", err)
	}
	if len(entries) != 1 || entries[0].IsDir() {
		t.Fatalf("01a cache entry has %d entries, want one part file", len(entries))
	}

	// The external dataset file is now gone, so a second run directory
	// proves the restore happened before the reader touched it.
	if err := os.Remove(setup.options.ExternalDataset); err != nil {
		t.Fatalf("remove external dataset: %v", err)
	}
	secondDir := filepath.Join(setup.work, "run-second")
	if err := os.MkdirAll(secondDir, 0o755); err != nil {
		t.Fatalf("create second run directory: %v", err)
	}
	second, err := newEnvironment(secondDir, manifest, setup.options, newLogger(LogLevelError, &bytes.Buffer{}))
	if err != nil {
		t.Fatalf("second environment: %v", err)
	}
	secondResult, err := second.pipelineStage01a(context.Background())
	if err != nil {
		t.Fatalf("01a re-read the deleted external dataset instead of restoring the cache: %v", err)
	}
	if secondResult.RowCount != firstResult.RowCount {
		t.Fatalf("01a restored rows = %d, want %d", secondResult.RowCount, firstResult.RowCount)
	}
	if secondResult.UnitsReused != 1 || secondResult.UnitsRecomputed != 0 {
		t.Fatalf("01a second pass reused=%d recomputed=%d, want 1/0", secondResult.UnitsReused, secondResult.UnitsRecomputed)
	}
	if fileHash(t, firstResult.Outputs["part"]) != fileHash(t, secondResult.Outputs["part"]) {
		t.Fatal("01a restored part is not byte-identical to the computed part")
	}

	// A changed reader version is a different unit identity, so the entry above
	// must not satisfy it. The external dataset file is gone, so the pass has to fail.
	thirdManifest := manifest
	thirdManifest.ComponentVersions.MetadataReader = "999"
	thirdDir := filepath.Join(setup.work, "run-third")
	if err := os.MkdirAll(thirdDir, 0o755); err != nil {
		t.Fatalf("create third run directory: %v", err)
	}
	third, err := newEnvironment(thirdDir, thirdManifest, setup.options, newLogger(LogLevelError, &bytes.Buffer{}))
	if err != nil {
		t.Fatalf("third environment: %v", err)
	}
	if _, err := third.pipelineStage01a(context.Background()); err == nil {
		t.Fatal("a changed metadata_reader version restored the cached 01a part")
	}
}
