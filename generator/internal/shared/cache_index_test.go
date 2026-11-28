package shared

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func writeCacheTestPart(t *testing.T, path string) {
	t.Helper()
	rows := []iocontracts.ProgramMetadata{{
		CADEvolveID:                 "fixture-0",
		NormalizedArchiveMemberPath: "program.py",
		UpstreamSubtree:             "cadevolve",
		UpstreamCollection:          iocontracts.CollectionCADEvolveCore,
	}}
	if err := WriteParquetPart(path, rows, PartMetadata{
		PipelineStage:          iocontracts.Stem01aReadCADEvolveMetadata,
		ArtifactIdentitySHA256: "identity",
		SchemaVersion:          "cadqa-metadata-v1",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write part %s: %v", path, err)
	}
}

func assertSameFile(t *testing.T, left, right string) {
	t.Helper()
	leftInfo, err := os.Stat(left)
	if err != nil {
		t.Fatalf("stat %s: %v", left, err)
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		t.Fatalf("stat %s: %v", right, err)
	}
	if !os.SameFile(leftInfo, rightInfo) {
		t.Fatalf("%s and %s are different files", left, right)
	}
}

func assertSameBytes(t *testing.T, left, right string) {
	t.Helper()
	leftBytes, err := os.ReadFile(left)
	if err != nil {
		t.Fatalf("read %s: %v", left, err)
	}
	rightBytes, err := os.ReadFile(right)
	if err != nil {
		t.Fatalf("read %s: %v", right, err)
	}
	if string(leftBytes) != string(rightBytes) {
		t.Fatalf("%s and %s differ", left, right)
	}
}

func TestCacheFileStoreAndRestoreHardlinkOnOneFilesystem(t *testing.T) {
	root := t.TempDir()
	cache := Cache{Root: filepath.Join(root, "cache")}
	runPart := filepath.Join(root, "run", "part.parquet")
	writeCacheTestPart(t, runPart)

	entry := filepath.Join(cache.EntryDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "identity"), "part.parquet")
	if err := cache.StoreFile(iocontracts.Stem01aReadCADEvolveMetadata, "identity", runPart); err != nil {
		t.Fatalf("store file: %v", err)
	}
	assertSameFile(t, runPart, entry)

	restored := filepath.Join(root, "restored", "part.parquet")
	hit, err := cache.RestoreFile(iocontracts.Stem01aReadCADEvolveMetadata, "identity", restored)
	if err != nil {
		t.Fatalf("restore file: %v", err)
	}
	if !hit {
		t.Fatalf("restore missed a stored entry")
	}
	assertSameFile(t, entry, restored)
	assertSameBytes(t, runPart, restored)
}

func TestCacheDirectoryStoreAndRestoreHardlinkOnOneFilesystem(t *testing.T) {
	root := t.TempDir()
	cache := Cache{Root: filepath.Join(root, "cache")}
	runPart := filepath.Join(root, "run", "part")
	if err := os.MkdirAll(runPart, 0o755); err != nil {
		t.Fatalf("create run part: %v", err)
	}
	for _, name := range []string{"nodes.parquet", "measurements.parquet"} {
		writeCacheTestPart(t, filepath.Join(runPart, name))
	}

	if err := cache.StoreDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "identity", runPart); err != nil {
		t.Fatalf("store directory: %v", err)
	}
	entry := cache.EntryDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "identity")
	for _, name := range []string{"nodes.parquet", "measurements.parquet"} {
		assertSameFile(t, filepath.Join(runPart, name), filepath.Join(entry, name))
	}

	restored := filepath.Join(root, "restored", "part")
	hit, err := cache.RestoreDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "identity", restored)
	if err != nil {
		t.Fatalf("restore directory: %v", err)
	}
	if !hit {
		t.Fatalf("restore missed a stored entry")
	}
	for _, name := range []string{"nodes.parquet", "measurements.parquet"} {
		assertSameFile(t, filepath.Join(entry, name), filepath.Join(restored, name))
		assertSameBytes(t, filepath.Join(runPart, name), filepath.Join(restored, name))
	}
}

func TestCacheCopyFallbackWhenLinkingCrossesFilesystems(t *testing.T) {
	original := linkFile
	linkFile = func(_, _ string) error { return syscall.EXDEV }
	t.Cleanup(func() { linkFile = original })

	root := t.TempDir()
	cache := Cache{Root: filepath.Join(root, "cache")}
	runPart := filepath.Join(root, "run", "part")
	if err := os.MkdirAll(runPart, 0o755); err != nil {
		t.Fatalf("create run part: %v", err)
	}
	writeCacheTestPart(t, filepath.Join(runPart, "nodes.parquet"))

	if err := cache.StoreDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "identity", runPart); err != nil {
		t.Fatalf("store directory across filesystems: %v", err)
	}
	entry := cache.EntryDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "identity")
	assertSameBytes(t, filepath.Join(runPart, "nodes.parquet"), filepath.Join(entry, "nodes.parquet"))

	restored := filepath.Join(root, "restored", "part")
	hit, err := cache.RestoreDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "identity", restored)
	if err != nil {
		t.Fatalf("restore directory across filesystems: %v", err)
	}
	if !hit {
		t.Fatalf("restore missed a stored entry")
	}
	assertSameBytes(t, filepath.Join(runPart, "nodes.parquet"), filepath.Join(restored, "nodes.parquet"))
}
