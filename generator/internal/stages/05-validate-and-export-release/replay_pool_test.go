package validate_and_export_release

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestReplay05FullOverPoolRun runs pipeline stage 05 over a real run and
// writes the release into a temporary root. It is an env-gated replay, not a
// production export: the runs it names are not release-ready, so the check gate
// refuses them before the review gate runs. It skips without CADQA_W6B_RUN_DIR.
func TestReplay05FullOverPoolRun(t *testing.T) {
	runDir := os.Getenv("CADQA_W6B_RUN_DIR")
	if runDir == "" {
		t.Skip("CADQA_W6B_RUN_DIR is not set; skipping the 05 replay")
	}
	manifest, err := shared.ReadRunManifest(runDir)
	if err != nil {
		t.Fatalf("read run manifest: %v", err)
	}
	checks, err := shared.LoadCheckPolicy(filepath.Join(configRoot(t), "config", "release-checks.yaml"))
	if err != nil {
		t.Fatalf("load check policy: %v", err)
	}
	balance, err := shared.LoadBalancePolicy(filepath.Join(configRoot(t), "config", "balance.yaml"))
	if err != nil {
		t.Fatalf("load balance policy: %v", err)
	}

	overlay := t.TempDir()
	for _, stem := range []iocontracts.PipelineStageStem{
		iocontracts.Stem01bSelectProgramPool,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
		iocontracts.Stem03bConstructTaskDefinitions,
		iocontracts.Stem04RenderPromptAndChoices,
	} {
		fromPath := filepath.Join(shared.PipelineStageDirectory(runDir, stem), "stage.json")
		destination := filepath.Join(shared.PipelineStageDirectory(overlay, stem), "stage.json")
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			t.Fatalf("create overlay %s: %v", stem, err)
		}
		copyReplayFile(t, fromPath, destination)
	}
	outputStage := shared.PipelineStageDirectory(overlay, iocontracts.Stem05ValidateAndExportRelease)
	if err := os.MkdirAll(outputStage, 0o755); err != nil {
		t.Fatalf("create overlay 05: %v", err)
	}

	tableParts := scanParts(t, runDir, iocontracts.Stem04RenderPromptAndChoices).SuccessParts
	tableParts = withDefinitionHashes(t, runDir, tableParts)
	planParts := scanParts(t, runDir, iocontracts.Stem03aAllocateTaskQuotas).SuccessParts
	graphParts := scanParts(t, runDir, iocontracts.Stem02cBuildCADGraph).SuccessParts
	completeness := make([]string, 0, len(graphParts))
	for _, part := range graphParts {
		completeness = append(completeness, filepath.Join(part, "completeness.parquet"))
	}
	var failureParts []string
	for _, stem := range []iocontracts.PipelineStageStem{
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
		iocontracts.Stem03bConstructTaskDefinitions,
		iocontracts.Stem04RenderPromptAndChoices,
	} {
		failureParts = append(failureParts, scanParts(t, runDir, stem).FailureParts...)
	}

	releaseRoot := filepath.Join(t.TempDir(), "release")
	output, err := Run(context.Background(), Input{
		RunDir:                 overlay,
		RunNumber:              manifest.RunNumber,
		Manifest:               manifest,
		Checks:                 checks,
		Balance:                balance,
		PromptTemplateVersion:  manifest.PolicyFiles.Prompts.Version,
		ExternalManifestPath:   filepath.Join(shared.PipelineStageDirectory(runDir, iocontracts.Stem01eWriteExternalDatasetManifest), "external-dataset-manifest.json"),
		ReleaseTableParts:      tableParts,
		FailurePartPaths:       failureParts,
		CompletenessParts:      completeness,
		TargetLedgerPath:       filepath.Join(shared.PipelineStageDirectory(runDir, iocontracts.Stem03bConstructTaskDefinitions), "deficit-ledger.json"),
		SupportTablePath:       filepath.Join(shared.PipelineStageDirectory(runDir, iocontracts.Stem03aAllocateTaskQuotas), "support", "support.parquet"),
		PlanPartPaths:          planParts,
		ReleaseRoot:            releaseRoot,
		ArtifactIdentitySHA256: "w6b-replay",
		GeneratorVersion:       manifest.GeneratorVersion,
	})
	if err != nil {
		if !strings.Contains(err.Error(), "enforced release check miss(es) without an accepted known miss") {
			t.Fatalf("replay 05 full failed before the check gate: %v", err)
		}
		// The run is not release-ready, so 05 must refuse it. That is the
		// contract working; the miss list is the owner's decision input.
		t.Logf("05 refused the release at the check gate, as it must: %v", err)
		manifests, walkErr := filepath.Glob(filepath.Join(releaseRoot, "*", "manifest.json"))
		if walkErr != nil {
			t.Fatalf("glob release manifests: %v", walkErr)
		}
		if len(manifests) != 0 {
			t.Fatalf("a blocked release wrote a manifest: %v", manifests)
		}
		return
	}
	t.Logf("release %s at %s: %d tasks, %d failures", output.ReleaseID, output.ReleasePath, output.TaskCount, output.FailureCount)

	rows, err := shared.ReadParquet[iocontracts.ReleaseRow](filepath.Join(output.ReleasePath, "release.parquet"))
	if err != nil {
		t.Fatalf("read release.parquet: %v", err)
	}
	if len(rows) != output.TaskCount {
		t.Fatalf("release rows = %d, TaskCount = %d", len(rows), output.TaskCount)
	}
	registry, err := shared.ReadParquet[iocontracts.FamilySplitRegistryRow](filepath.Join(output.ReleasePath, "family-split-registry.parquet"))
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}
	if len(registry) == 0 {
		t.Fatal("registry is empty")
	}
	absence, err := shared.ReadParquet[iocontracts.AbsenceLedgerRow](filepath.Join(output.ReleasePath, "absence-ledger.parquet"))
	if err != nil {
		t.Fatalf("read absence ledger: %v", err)
	}
	manifestData, err := os.ReadFile(filepath.Join(output.ReleasePath, "manifest.json"))
	if err != nil {
		t.Fatalf("read release manifest: %v", err)
	}
	var releaseManifest iocontracts.ReleaseManifest
	if err := shared.UnmarshalJSONStrict(manifestData, &releaseManifest); err != nil {
		t.Fatalf("decode release manifest: %v", err)
	}
	card, err := os.ReadFile(filepath.Join(output.ReleasePath, "dataset-card.md"))
	if err != nil {
		t.Fatalf("read dataset card: %v", err)
	}
	t.Logf("registry rows: %d, absence rows: %d, check rows: %d, card bytes: %d",
		len(registry), len(absence), len(releaseManifest.Checks), len(card))
	for _, row := range releaseManifest.Checks {
		if row.Outcome == iocontracts.CheckOutcomeMiss && row.Disposition == "enforced" {
			t.Errorf("enforced miss survived the export: %s at %s value %q: %s", row.CheckID, row.Scope, row.Value, row.Detail)
		}
	}
	if releaseManifest.FamilySplitRegistrySHA256 == nil || *releaseManifest.FamilySplitRegistrySHA256 == "" {
		t.Error("manifest has no family_split_registry_sha256")
	}
	if releaseManifest.DistinctAnswerCount == 0 {
		t.Error("manifest has no distinct_answer_count")
	}
	if releaseManifest.AbsenceLedgerSHA256 == nil || *releaseManifest.AbsenceLedgerSHA256 == "" {
		t.Error("manifest has no absence_ledger_sha256")
	}
}

// withDefinitionHashes patches a pre-W6c run's release parts with the
// definition_sha256 the review key needs. The column became required in W6c, so
// a run produced before it cannot pass schema validation; the definition hash is
// recorded in the 03b parts and the test supplies it without changing the run.
func withDefinitionHashes(t *testing.T, runDir string, tableParts []string) []string {
	t.Helper()
	hashes := map[string]string{}
	for _, part := range scanParts(t, runDir, iocontracts.Stem03bConstructTaskDefinitions).SuccessParts {
		definitions, err := shared.ReadParquet[iocontracts.TaskDefinition](part)
		if err != nil {
			t.Fatalf("read definitions %s: %v", part, err)
		}
		for _, definition := range definitions {
			hashes[definition.TaskID] = definition.DefinitionSHA256
		}
	}
	directory := filepath.Join(t.TempDir(), "patched-04")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("create patched table directory: %v", err)
	}
	patched := make([]string, 0, len(tableParts))
	for _, part := range tableParts {
		rows, err := shared.ReadParquet[iocontracts.ReleaseRow](part)
		if err != nil {
			t.Fatalf("read release table %s: %v", part, err)
		}
		for index := range rows {
			if rows[index].DefinitionSHA256 != "" {
				continue
			}
			hash, ok := hashes[rows[index].TaskID]
			if !ok {
				t.Fatalf("task %s has no 03b definition", rows[index].TaskID)
			}
			rows[index].DefinitionSHA256 = hash
		}
		target := filepath.Join(directory, filepath.Base(part))
		if err := shared.WriteParquetPart(target, rows, shared.PartMetadata{
			PipelineStage:    iocontracts.Stem04RenderPromptAndChoices,
			SchemaVersion:    "cadqa-release-v1",
			GeneratorVersion: "test",
			Complete:         true,
		}); err != nil {
			t.Fatalf("write patched table %s: %v", target, err)
		}
		patched = append(patched, target)
	}
	return patched
}

func scanParts(t *testing.T, runDir string, stem iocontracts.PipelineStageStem) shared.PartSet {
	t.Helper()
	set, err := shared.ScanPipelineStageParts(runDir, stem)
	if err != nil {
		t.Fatalf("scan %s: %v", stem, err)
	}
	if len(set.SuccessParts) == 0 {
		t.Fatalf("run has no %s success parts", stem)
	}
	return set
}

func copyReplayFile(t *testing.T, fromPath, destination string) {
	t.Helper()
	data, err := os.ReadFile(fromPath)
	if err != nil {
		t.Fatalf("read %s: %v", fromPath, err)
	}
	if err := os.WriteFile(destination, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", destination, err)
	}
}
