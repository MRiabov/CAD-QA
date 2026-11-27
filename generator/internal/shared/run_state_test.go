package shared

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestAllocateRunDirectoryForIDSharesTheRun(t *testing.T) {
	root := t.TempDir()
	manifest := iocontracts.RunManifest{
		SchemaVersion:       1,
		GeneratorVersion:    "test",
		ImplementationScope: iocontracts.ScopeP0,
		PlanSeed:            7,
		ReleaseSeed:         11,
		JournalShardCount:   16,
	}
	runID, err := RunID(manifest.Identity())
	if err != nil {
		t.Fatalf("compute run id: %v", err)
	}
	manifest.RunID = runID

	dir, number, existing, release, err := AllocateRunDirectoryForID(root, runID, true)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	if existing {
		t.Fatalf("first allocation reported an existing run")
	}
	manifest.RunNumber = number
	if err := WriteRunManifest(dir, manifest); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := release(); err != nil {
		t.Fatalf("release: %v", err)
	}

	sharedDir, sharedNumber, existing, release, err := AllocateRunDirectoryForID(root, runID, true)
	if err != nil {
		t.Fatalf("second allocation: %v", err)
	}
	if !existing || sharedDir != dir || sharedNumber != number {
		t.Fatalf("second allocation = (%s, %d, %t), want (%s, %d, true)", sharedDir, sharedNumber, existing, dir, number)
	}
	if err := release(); err != nil {
		t.Fatalf("release: %v", err)
	}

	freshDir, freshNumber, existing, release, err := AllocateRunDirectoryForID(root, runID, false)
	if err != nil {
		t.Fatalf("fresh allocation: %v", err)
	}
	if existing || freshDir == dir || freshNumber != number+1 {
		t.Fatalf("fresh allocation = (%s, %d, %t), want a new run after %s", freshDir, freshNumber, existing, dir)
	}
	if err := release(); err != nil {
		t.Fatalf("release: %v", err)
	}
}

func TestWriteMultiFilePartReplacesAnExistingDirectory(t *testing.T) {
	target := filepath.Join(t.TempDir(), "part")
	write := func(value string) map[string]func(string) error {
		return map[string]func(string) error{
			"value.txt": func(path string) error {
				return os.WriteFile(path, []byte(value), 0o644)
			},
		}
	}
	if err := WriteMultiFilePart(target, write("first")); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if err := WriteMultiFilePart(target, write("second")); err != nil {
		t.Fatalf("second write: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(target, "value.txt"))
	if err != nil {
		t.Fatalf("read replaced file: %v", err)
	}
	if string(data) != "second" {
		t.Fatalf("replaced file = %q, want second", data)
	}
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatalf("read parent: %v", err)
	}
	for _, entry := range entries {
		if entry.Name() != filepath.Base(target) {
			t.Fatalf("parent has leftover %q", entry.Name())
		}
	}
}

func TestValidatePartRejectsATruncatedPart(t *testing.T) {
	part := filepath.Join(t.TempDir(), "program-metadata.parquet")
	rows := []iocontracts.ProgramMetadata{{
		CADEvolveID:                 "fixture-0",
		NormalizedArchiveMemberPath: "program.py",
		UpstreamSubtree:             "cadevolve",
		UpstreamCollection:          iocontracts.CollectionCADEvolveCore,
	}}
	if err := WriteParquetPart(part, rows, PartMetadata{
		PipelineStage:          iocontracts.Stem01aReadCADEvolveMetadata,
		ArtifactIdentitySHA256: "identity",
		SchemaVersion:          "cadqa-metadata-v1",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := ValidatePart(part); err != nil {
		t.Fatalf("valid part: %v", err)
	}
	if err := os.Truncate(part, 32); err != nil {
		t.Fatalf("truncate part: %v", err)
	}
	if err := ValidatePart(part); err == nil {
		t.Fatalf("a truncated part validated")
	}
}

func TestCacheRestoreRemovesACorruptEntry(t *testing.T) {
	root := t.TempDir()
	cache := Cache{Root: root}
	rows := []iocontracts.ProgramMetadata{{
		CADEvolveID:                 "fixture-0",
		NormalizedArchiveMemberPath: "program.py",
		UpstreamSubtree:             "cadevolve",
		UpstreamCollection:          iocontracts.CollectionCADEvolveCore,
	}}
	write := func(path string) {
		if err := WriteParquetPart(path, rows, PartMetadata{
			PipelineStage:          iocontracts.Stem01aReadCADEvolveMetadata,
			ArtifactIdentitySHA256: "identity",
			SchemaVersion:          "cadqa-metadata-v1",
			GeneratorVersion:       "test",
			Complete:               true,
		}); err != nil {
			t.Fatalf("write cache part: %v", err)
		}
	}

	fileEntry := cache.EntryDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "file")
	if err := os.MkdirAll(fileEntry, 0o755); err != nil {
		t.Fatalf("create file entry: %v", err)
	}
	write(filepath.Join(fileEntry, "part.parquet"))
	if err := os.Truncate(filepath.Join(fileEntry, "part.parquet"), 24); err != nil {
		t.Fatalf("truncate file entry: %v", err)
	}
	if _, err := cache.RestoreFile(iocontracts.Stem01aReadCADEvolveMetadata, "file", filepath.Join(t.TempDir(), "part.parquet")); err == nil {
		t.Fatalf("a corrupt file entry was restored")
	}
	if _, err := os.Stat(fileEntry); !os.IsNotExist(err) {
		t.Fatalf("a corrupt file entry was not removed: %v", err)
	}

	directoryEntry := cache.EntryDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "directory")
	if err := os.MkdirAll(directoryEntry, 0o755); err != nil {
		t.Fatalf("create directory entry: %v", err)
	}
	write(filepath.Join(directoryEntry, "nodes.parquet"))
	if err := os.Truncate(filepath.Join(directoryEntry, "nodes.parquet"), 24); err != nil {
		t.Fatalf("truncate directory entry: %v", err)
	}
	if _, err := cache.RestoreDirectory(iocontracts.Stem01aReadCADEvolveMetadata, "directory", filepath.Join(t.TempDir(), "part")); err == nil {
		t.Fatalf("a corrupt directory entry was restored")
	}
	if _, err := os.Stat(directoryEntry); !os.IsNotExist(err) {
		t.Fatalf("a corrupt directory entry was not removed: %v", err)
	}
}
