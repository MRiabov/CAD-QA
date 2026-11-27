package shared

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestS01dContractRoundTrip(t *testing.T) {
	request := S01dNormalizeProgramsRequest{
		OutputDirectory:      "runs/run0001/01d",
		ProgramPoolPartPaths: []string{"runs/run0001/01c/pool-000.parquet"},
		ShardIndex:           0,
	}
	result := S01dNormalizeProgramsResult{
		NormalizedPartPath:   "runs/run0001/01d/normalized-000.parquet",
		FailurePartPath:      "runs/run0001/01d/failures-000.parquet",
		NormalizedCount:      10,
		FailureCount:         1,
		NormalizationVersion: "01d-v1",
	}

	payload, err := json.Marshal(S01dNormalizeProgramsContract{Request: request, Result: result})
	if err != nil {
		t.Fatalf("marshal contract: %v", err)
	}

	var decoded S01dNormalizeProgramsContract
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal contract: %v", err)
	}
	if !reflect.DeepEqual(decoded, S01dNormalizeProgramsContract{Request: request, Result: result}) {
		t.Fatalf("round trip = %#v, want request %#v and result %#v", decoded, request, result)
	}
}

func TestPythonWorkerAcceptsTypedS01dRequest(t *testing.T) {
	worker := pythonWorkerForTest(t)

	directory := t.TempDir()
	poolPath := filepath.Join(directory, "pool.parquet")
	pool := iocontracts.ProgramPool{Rows: []iocontracts.ProgramPoolRow{
		{
			CADEvolveID:              "src_test",
			ProgramText:              "import cadquery as cq\nresult = cq.Workplane(\"XY\").box(1, 1, 1)\n",
			CadevolveProgramFamilyID: "cadevolve:box",
			Status:                   iocontracts.PoolActive,
		},
	}}
	if err := WriteParquetPart(poolPath, []iocontracts.ProgramPool{pool}, PartMetadata{
		PipelineStage:    iocontracts.Stem01cFetchProgramPool,
		SchemaVersion:    "cadqa-program-pool-v1",
		GeneratorVersion: GeneratorVersion,
		Complete:         true,
	}); err != nil {
		t.Fatalf("write pool: %v", err)
	}

	request := S01dNormalizeProgramsRequest{
		OutputDirectory:      filepath.Join(directory, "01d"),
		ProgramPoolPartPaths: []string{poolPath},
		ShardIndex:           0,
	}
	var response S01dNormalizeProgramsResult
	if err := worker.Run(context.Background(), request, &response); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if response.NormalizedCount != 1 || response.FailureCount != 0 {
		t.Fatalf("counts = %d normalized, %d failed; want 1 and 0", response.NormalizedCount, response.FailureCount)
	}
	if response.NormalizationVersion == "" || response.NormalizedPartPath == "" {
		t.Fatalf("result = %#v, want paths and a version", response)
	}
}

func TestPythonWorkerRejectsInvalidS01dRequest(t *testing.T) {
	worker := pythonWorkerForTest(t)

	var response map[string]any
	err := worker.Run(context.Background(), map[string]any{}, &response)
	if err == nil {
		t.Fatal("invalid request returned no error")
	}

	var workerError *WorkerError
	if !errors.As(err, &workerError) {
		t.Fatalf("error = %v, want *WorkerError", err)
	}
	if workerError.Code != "invalid_request" {
		t.Fatalf("error code = %q, want invalid_request", workerError.Code)
	}
}
