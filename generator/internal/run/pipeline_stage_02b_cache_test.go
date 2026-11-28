package run

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func TestRuntimeFailureCacheRoundTripsTheTombstoneAndTheRow(t *testing.T) {
	root := t.TempDir()
	environment := &environment{
		runDir: filepath.Join(root, "run"),
		cache:  shared.Cache{Root: filepath.Join(root, "cache")},
		logger: newLogger(LogLevelError, io.Discard),
	}
	program := iocontracts.NormalizedProgram{ProgramID: "cadqaprog:fixture", ProgramSHA256: "program"}
	unitIdentity := iocontracts.Sha256("unit-identity")
	metadata := shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02bExecuteCadQuery,
		ArtifactIdentitySHA256: unitIdentity,
		SchemaVersion:          "cadqa-runtime-v1",
		GeneratorVersion:       "test",
		Complete:               true,
	}
	tombstone := filepath.Join(shared.PipelineStagePartsDirectory(environment.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256)
	if err := os.MkdirAll(tombstone, 0o755); err != nil {
		t.Fatalf("create tombstone: %v", err)
	}
	if err := shared.WriteParquetPart(filepath.Join(tombstone, "runtime_program.parquet"), []iocontracts.RuntimeProgramRow{{
		ProgramID:     program.ProgramID,
		ProgramSHA256: program.ProgramSHA256,
		RuntimeStatus: iocontracts.RuntimeStatusFailure,
	}}, metadata); err != nil {
		t.Fatalf("write tombstone part: %v", err)
	}
	failurePath := filepath.Join(shared.PipelineStageFailuresDirectory(environment.runDir, iocontracts.Stem02bExecuteCadQuery), program.ProgramSHA256+".parquet")
	if err := os.MkdirAll(filepath.Dir(failurePath), 0o755); err != nil {
		t.Fatalf("create failure directory: %v", err)
	}
	inputSHA := program.ProgramSHA256
	if err := shared.WriteParquetPart(failurePath, []shared.FailureRecord{{
		FailureID:       uuid.New(),
		PipelineStage:   shared.PipelineStage(iocontracts.Stem02bExecuteCadQuery),
		ProgramID:       program.ProgramID,
		InputSHA256:     &inputSHA,
		ReasonCode:      "runtime_failure",
		Disposition:     shared.FailureDispositionCorpusDefect,
		Detail:          "test rejection",
		OccurrenceCount: 1,
	}}, metadata); err != nil {
		t.Fatalf("write failure row: %v", err)
	}

	if err := environment.storeRuntimeFailure(program, unitIdentity, tombstone, failurePath); err != nil {
		t.Fatalf("store runtime failure: %v", err)
	}
	if err := os.RemoveAll(tombstone); err != nil {
		t.Fatalf("remove the run tombstone: %v", err)
	}
	if err := os.Remove(failurePath); err != nil {
		t.Fatalf("remove the run failure row: %v", err)
	}

	hit, err := environment.cache.RestoreDirectory(iocontracts.Stem02bExecuteCadQuery, unitIdentity, tombstone)
	if err != nil || !hit {
		t.Fatalf("restore the tombstone: hit=%v err=%v", hit, err)
	}
	if err := environment.restoreRuntimeFailure(program, unitIdentity); err != nil {
		t.Fatalf("restore the rejection row: %v", err)
	}
	rows, err := shared.ReadParquet[iocontracts.RuntimeProgramRow](filepath.Join(tombstone, "runtime_program.parquet"))
	if err != nil {
		t.Fatalf("read the restored tombstone: %v", err)
	}
	if len(rows) != 1 || rows[0].RuntimeStatus != iocontracts.RuntimeStatusFailure {
		t.Fatalf("restored tombstone rows = %#v", rows)
	}
	failures, err := shared.ReadParquet[shared.FailureRecord](failurePath)
	if err != nil {
		t.Fatalf("read the restored failure row: %v", err)
	}
	if len(failures) != 1 || failures[0].ReasonCode != "runtime_failure" {
		t.Fatalf("restored failure rows = %#v", failures)
	}
}
