package run

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestRunTopUpAppendsAPlanRevisionWithoutRerunningThePool pins the RB11 wiring:
// --add-tasks re-enters at 03a, appends a plan revision whose release target is
// the previous target plus N, leaves 01/02 and the accepted definitions
// untouched, and a repeat is a no-op (run-contract.md#911-dev-sample-mode-and-top-up).
func TestRunTopUpAppendsAPlanRevisionWithoutRerunningThePool(t *testing.T) {
	t.Parallel()
	setup := newEndToEndSetup(t)
	if err := Run(context.Background(), setup.options, io.Discard); err != nil {
		t.Fatalf("first run: %v", err)
	}
	runDir := filepath.Join(setup.options.RunsRoot, "run0001")
	poolHash := pipelineStageSetHash(t, runDir,
		iocontracts.Stem01aReadCADEvolveMetadata,
		iocontracts.Stem01bSelectProgramPool,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem01eWriteExternalDatasetManifest,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
	)
	definitionsHash := pipelineStageSetHash(t, runDir, iocontracts.Stem03bConstructTaskDefinitions)
	plansHash := pipelineStageSetHash(t, runDir, iocontracts.Stem03aAllocateTaskQuotas)
	basePlan := latestPlanRow(t, runDir)
	markerBefore := markerHashes(t, runDir)

	options := setup.options
	options.AddTasks = 50
	options.To = string(iocontracts.Stem03aAllocateTaskQuotas)
	if err := Run(context.Background(), options, io.Discard); err != nil {
		t.Fatalf("top-up run: %v", err)
	}
	if got := pipelineStageSetHash(t, runDir,
		iocontracts.Stem01aReadCADEvolveMetadata,
		iocontracts.Stem01bSelectProgramPool,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem01eWriteExternalDatasetManifest,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
	); got != poolHash {
		t.Fatal("a top-up rewrote the program pool or its graphs")
	}
	if got := pipelineStageSetHash(t, runDir, iocontracts.Stem03bConstructTaskDefinitions); got != definitionsHash {
		t.Fatal("a top-up rewrote an accepted definition part")
	}
	if got := pipelineStageSetHash(t, runDir, iocontracts.Stem03aAllocateTaskQuotas); got == plansHash {
		t.Fatal("a top-up did not append a plan revision")
	}
	for _, pipelineStage := range []iocontracts.PipelineStageStem{
		iocontracts.Stem01aReadCADEvolveMetadata,
		iocontracts.Stem01bSelectProgramPool,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem02cBuildCADGraph,
	} {
		path := filepath.Join(runDir, string(pipelineStage), "stage.json")
		if got := fileHash(t, path); got != markerBefore[string(pipelineStage)] {
			t.Fatalf("%s was re-run by a top-up", pipelineStage)
		}
	}
	topUp := latestPlanRow(t, runDir)
	wantTarget := basePlan.ReleaseTaskCount + 50
	if topUp.ReleaseTaskCount != wantTarget {
		t.Fatalf("top-up release target = %d, want %d", topUp.ReleaseTaskCount, wantTarget)
	}
	if topUp.PlanVersion != basePlan.PlanVersion+1 || topUp.ParentPlanVersion == nil || *topUp.ParentPlanVersion != basePlan.PlanVersion {
		t.Fatalf("top-up version %d parent %v, want %d and %d",
			topUp.PlanVersion, topUp.ParentPlanVersion, basePlan.PlanVersion+1, basePlan.PlanVersion)
	}
	wantCandidate := int(float64(wantTarget)*balanceOversampling(t, setup.options) + 0.5)
	if topUp.CandidateTaskTarget != wantCandidate {
		t.Fatalf("top-up candidate target = %d, want %d", topUp.CandidateTaskTarget, wantCandidate)
	}

	markerAfter := markerHashes(t, runDir)
	countAfter := partCount(t, runDir)
	if err := Run(context.Background(), options, io.Discard); err != nil {
		t.Fatalf("repeat top-up: %v", err)
	}
	if got := partCount(t, runDir); got != countAfter {
		t.Fatalf("a repeated --add-tasks wrote parts: %d, was %d", got, countAfter)
	}
	if got := markerHashes(t, runDir); !equalMaps(markerAfter, got) {
		t.Fatal("a repeated --add-tasks changed a marker")
	}
}

// pipelineStageSetHash hashes the committed part set of the named pipeline stages. A
// part may be a file or a directory, so this uses the shared part hash.
func pipelineStageSetHash(t *testing.T, runDir string, stages ...iocontracts.PipelineStageStem) iocontracts.Sha256 {
	t.Helper()
	var paths []string
	for _, pipelineStage := range stages {
		set, err := shared.ScanPipelineStageParts(runDir, pipelineStage)
		if err != nil {
			t.Fatalf("scan %s: %v", pipelineStage, err)
		}
		paths = append(paths, set.SuccessParts...)
		paths = append(paths, set.FailureParts...)
	}
	hash, err := shared.HashParts(paths)
	if err != nil {
		t.Fatalf("hash parts: %v", err)
	}
	return hash
}

// latestPlanRow reads the highest plan revision.
func latestPlanRow(t *testing.T, runDir string) iocontracts.TaskQuotaPlan {
	t.Helper()
	parts, err := shared.ListPartPaths(filepath.Join(runDir, string(iocontracts.Stem03aAllocateTaskQuotas), "parts"))
	if err != nil {
		t.Fatalf("list plans: %v", err)
	}
	latest := iocontracts.TaskQuotaPlan{PlanVersion: -1}
	for _, path := range parts {
		rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](path)
		if err != nil {
			t.Fatalf("read plan %s: %v", path, err)
		}
		for _, row := range rows {
			if row.PlanVersion > latest.PlanVersion {
				latest = row
			}
		}
	}
	if latest.PlanVersion < 0 {
		t.Fatal("no plan part")
	}
	return latest
}

// balanceOversampling reads the run's candidate oversampling factor.
func balanceOversampling(t *testing.T, options RunOptions) float64 {
	t.Helper()
	balance, err := shared.LoadBalancePolicy(options.Balance)
	if err != nil {
		t.Fatalf("load balance: %v", err)
	}
	return balance.Release.CandidateOversampling
}
