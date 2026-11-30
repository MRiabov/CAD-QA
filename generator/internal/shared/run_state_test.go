package shared

import (
	"os"
	"path/filepath"
	"slices"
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

func TestListPartPathsIgnoresAHiddenTemporaryPath(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "part-000.parquet"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A child killed by the wall-clock limit leaves the temporary directory it
	// was writing into the parent's parts directory.
	if err := os.MkdirAll(filepath.Join(directory, ".part-001.tmp-2f1c"), 0o755); err != nil {
		t.Fatal(err)
	}
	paths, err := ListPartPaths(directory)
	if err != nil {
		t.Fatalf("a leftover temporary directory failed the parts scan: %v", err)
	}
	if len(paths) != 1 || filepath.Base(paths[0]) != "part-000.parquet" {
		t.Fatalf("parts are %v, want the one committed part", paths)
	}
	// A visible temporary name is still a contract breach.
	if err := os.WriteFile(filepath.Join(directory, "part-001.tmp-2f1c"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListPartPaths(directory); err == nil {
		t.Fatal("a visible temporary path did not fail the parts scan")
	}
}

func TestScanPipelineStagePartsIgnoresAHiddenTemporaryPath(t *testing.T) {
	runDir := t.TempDir()
	partsDirectory := PipelineStagePartsDirectory(runDir, iocontracts.Stem02bExecuteCadQuery)
	if err := os.MkdirAll(partsDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partsDirectory, "part-000.parquet"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A child killed by the wall-clock limit leaves the temporary directory it
	// was writing into the parent's parts directory.
	if err := os.MkdirAll(filepath.Join(partsDirectory, ".part-001.tmp-2f1c"), 0o755); err != nil {
		t.Fatal(err)
	}
	failuresDirectory := PipelineStageFailuresDirectory(runDir, iocontracts.Stem02bExecuteCadQuery)
	if err := os.MkdirAll(failuresDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(failuresDirectory, "failure-000.parquet"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(failuresDirectory, ".failure-001.tmp-3c4d"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	set, err := ScanPipelineStageParts(runDir, iocontracts.Stem02bExecuteCadQuery)
	if err != nil {
		t.Fatalf("a leftover temporary path failed the parts scan: %v", err)
	}
	if len(set.SuccessParts) != 1 || filepath.Base(set.SuccessParts[0]) != "part-000.parquet" {
		t.Fatalf("success parts = %v, want the one committed part", set.SuccessParts)
	}
	if len(set.FailureParts) != 1 || filepath.Base(set.FailureParts[0]) != "failure-000.parquet" {
		t.Fatalf("failure parts = %v, want the one committed failure", set.FailureParts)
	}
	// A visible temporary name is still a contract breach.
	if err := os.WriteFile(filepath.Join(partsDirectory, "part-002.tmp-3d4e"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanPipelineStageParts(runDir, iocontracts.Stem02bExecuteCadQuery); err == nil {
		t.Fatal("a visible temporary path did not fail the parts scan")
	}
}

func TestRemoveStaleTemporaryPathsSweepsAFileAndADirectory(t *testing.T) {
	runDir := t.TempDir()
	partsDirectory := filepath.Join(runDir, "02b-execute-cadquery", "parts")
	if err := os.MkdirAll(filepath.Join(partsDirectory, ".part-a.tmp-1f2e"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partsDirectory, ".part-a.tmp-1f2e", "table.parquet"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partsDirectory, ".part-b.tmp-3c4d"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partsDirectory, "part-c.parquet"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveStaleTemporaryPaths(runDir); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	entries, err := os.ReadDir(partsDirectory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "part-c.parquet" {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("parts after the sweep are %v, want only part-c.parquet", names)
	}
}

func TestScanPipelineStagePartsFindsInPartFailures(t *testing.T) {
	runDir := t.TempDir()
	part := filepath.Join(PipelineStagePartsDirectory(runDir, iocontracts.Stem02aExtractCadQueryAST), "shard-00-"+string(iocontracts.Sha256("a")))
	if err := os.MkdirAll(part, 0o755); err != nil {
		t.Fatal(err)
	}
	inPart := filepath.Join(part, FailureTableName)
	if err := WriteParquetPart(inPart, []FailureRecord{}, PartMetadata{
		PipelineStage:          iocontracts.Stem02aExtractCadQueryAST,
		ArtifactIdentitySHA256: "a",
		SchemaVersion:          "test",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write in-part failure table: %v", err)
	}
	legacy := filepath.Join(PipelineStageFailuresDirectory(runDir, iocontracts.Stem02aExtractCadQueryAST), "shard-00-a.parquet")
	if err := WriteParquetPart(legacy, []FailureRecord{}, PartMetadata{
		PipelineStage:          iocontracts.Stem02aExtractCadQueryAST,
		ArtifactIdentitySHA256: "a",
		SchemaVersion:          "test",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write legacy failure part: %v", err)
	}

	set, err := ScanPipelineStageParts(runDir, iocontracts.Stem02aExtractCadQueryAST)
	if err != nil {
		t.Fatalf("scan parts: %v", err)
	}
	if len(set.SuccessParts) != 1 || set.SuccessParts[0] != part {
		t.Fatalf("success parts = %v, want %s", set.SuccessParts, part)
	}
	wantFailures := []string{inPart, legacy}
	slices.Sort(wantFailures)
	if !slices.Equal(set.FailureParts, wantFailures) {
		t.Fatalf("failure parts = %v, want %v", set.FailureParts, wantFailures)
	}
}

func TestVerifyPipelineStageMarkerRejectsAPartWithoutTheFailureTable(t *testing.T) {
	runDir := t.TempDir()
	part := filepath.Join(PipelineStagePartsDirectory(runDir, iocontracts.Stem02aExtractCadQueryAST), "shard-00-"+"a")
	if err := os.MkdirAll(part, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteParquetPart(filepath.Join(part, "ast_program.parquet"), []iocontracts.ASTProgramRow{}, PartMetadata{
		PipelineStage:          iocontracts.Stem02aExtractCadQueryAST,
		ArtifactIdentitySHA256: "a",
		SchemaVersion:          "test",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write AST part: %v", err)
	}
	partsHash, err := HashParts([]string{part})
	if err != nil {
		t.Fatalf("hash parts: %v", err)
	}
	marker := iocontracts.PipelineStageCompletionMarker{
		PipelineStage:               iocontracts.Stem02aExtractCadQueryAST,
		PipelineStageIdentitySHA256: "a",
		PartsSHA256:                 partsHash,
		PartCount:                   1,
		Complete:                    true,
	}
	if err := WritePipelineStageMarker(runDir, marker); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	complete, err := VerifyPipelineStageMarker(runDir, &marker, "a")
	if err != nil {
		t.Fatalf("verify marker: %v", err)
	}
	if complete {
		t.Fatalf("a part without %s was accepted as complete", FailureTableName)
	}
}
