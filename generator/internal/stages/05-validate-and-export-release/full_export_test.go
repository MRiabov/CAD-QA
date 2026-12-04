package validate_and_export_release

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// fullExportRow is a valid release row for the synthetic full-mode export.
func fullExportRow() iocontracts.ReleaseRow {
	prompt := promptWithProgram("What is the area of the target face?")
	evidence := numberAnswer("1.0")
	return iocontracts.ReleaseRow{
		TaskID:                   "cadqatask:a",
		DefinitionSHA256:         testDefinitionSHA,
		Split:                    iocontracts.SplitTrain,
		Subset:                   iocontracts.SubsetMain,
		Prompt:                   prompt,
		PromptSHA256:             sha256Text(prompt),
		ProgramID:                "cadqaprog:a",
		ProgramSHA256:            strings.Repeat("a", 64),
		CadevolveProgramFamilyID: "family:a",
		TaskReasoningStepCount:   1,
		TargetCategory:           iocontracts.TargetFace,
		ClueTypes:                []iocontracts.ClueType{iocontracts.ClueProperty},
		ClueReductionFormProfile: []iocontracts.ClueReductionFormEntry{
			{ClueType: iocontracts.ClueProperty},
		},
		ClueOperations:      []iocontracts.ClueOperation{iocontracts.OperationArea},
		AnswerFormat:        iocontracts.FormatNumber,
		AnswerMeaning:       iocontracts.AnswerArea,
		GeometryRequired:    true,
		GoldAnswer:          numberAnswer("1.0"),
		ScoringRule:         iocontracts.ScoringExact,
		AnswerSchemaVersion: "1",
		AnswerSHA256:        strings.Repeat("b", 64),
		AnswerEvidence: iocontracts.ReleaseAnswerEvidence{
			EvidenceKind:           iocontracts.EvidenceMeasured,
			EvidenceRule:           "face area",
			AnswerEquivalentCount:  1,
			AnswerEquivalentAnswer: evidence,
		},
	}
}

func fullExportSupport(t *testing.T, runDir string) (string, string) {
	t.Helper()
	tablePath := filepath.Join(runDir, "03a-allocate-task-quotas", "support", "support.parquet")
	rows := []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportClueType, string(iocontracts.ClueProperty), 1, true, ""),
		supportRow(iocontracts.SupportAnswerMeaning, string(iocontracts.AnswerArea), 1, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), 1, true, ""),
	}
	if err := shared.WriteParquetPart(tablePath, rows, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		SchemaVersion:    iocontracts.SupportSchemaVersion,
		GeneratorVersion: "test",
		Complete:         true,
		Extra: map[string]string{
			iocontracts.SupportMetadataSchemaVersion:       iocontracts.SupportSchemaVersion,
			iocontracts.SupportMetadataVocabularyVersion:   iocontracts.SupportVocabularyVersion,
			iocontracts.SupportMetadataConstructorVersion:  "03b-m3-v1",
			iocontracts.SupportMetadataDerivationVersion:   iocontracts.SupportDerivationVersion,
			iocontracts.SupportMetadataImplementationScope: string(iocontracts.ScopeP0),
			iocontracts.SupportMetadataFixtureSetSHA256:    "fixture-set-sha",
		},
	}); err != nil {
		t.Fatalf("write support table: %v", err)
	}
	hash, err := shared.SHA256File(tablePath)
	if err != nil {
		t.Fatalf("hash support table: %v", err)
	}
	planPath := filepath.Join(runDir, "03a-allocate-task-quotas", "parts", "task-quota-plan-1.parquet")
	if err := shared.WriteParquetPart(planPath, []iocontracts.TaskQuotaPlan{{
		PlanVersion:          1,
		SupportSchemaVersion: iocontracts.SupportSchemaVersion,
		SupportTableSHA256:   string(hash),
	}}, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		SchemaVersion:    "cadqa-task-plan-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write plan: %v", err)
	}
	return tablePath, planPath
}

func fullExportPolicy() shared.CheckPolicy {
	minimum := "1"
	return shared.CheckPolicy{
		Version:        1,
		ValidationMode: shared.ValidationModeFull,
		Checks: []shared.ReleaseCheck{{
			ID:          "release_task_count",
			Requirement: []string{"R-8"},
			Arithmetic:  shared.CheckArithmeticCountFloor,
			Scope:       shared.CheckScopeRelease,
			Dimension:   dimensionTaskCount,
			Minimum:     &shared.Bound{Raw: minimum},
			Disposition: shared.CheckDispositionEnforced,
		}},
	}
}

func fullExportInput(t *testing.T, runDir string) Input {
	t.Helper()
	table := iocontracts.ReleaseTable{fullExportRow()}
	tablePath := filepath.Join(runDir, "04-render-prompt-and-choices", "parts",
		"shard-00-"+strings.Repeat("c", 64)+".parquet")
	if err := shared.WriteParquetPart(tablePath, table, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem04RenderPromptAndChoices,
		SchemaVersion:    "cadqa-release-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write release table: %v", err)
	}
	completenessPath := filepath.Join(runDir, "02c-build-cad-graph", "completeness.parquet")
	if err := shared.WriteParquetPart(completenessPath, []iocontracts.GraphCompletenessReport{
		completeReport("cadqaprog:a"),
	}, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem02cBuildCADGraph,
		SchemaVersion:    "cadqa-graph-completeness-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write completeness: %v", err)
	}
	writeMarkers(t, runDir, map[iocontracts.PipelineStageStem]int64{
		iocontracts.Stem01bSelectProgramPool:        1,
		iocontracts.Stem01cFetchProgramPool:         1,
		iocontracts.Stem01dNormalizePrograms:        1,
		iocontracts.Stem02aExtractCadQueryAST:       1,
		iocontracts.Stem02bExecuteCadQuery:          1,
		iocontracts.Stem02cBuildCADGraph:            1,
		iocontracts.Stem03bConstructTaskDefinitions: 1,
		iocontracts.Stem04RenderPromptAndChoices:    1,
	})
	externalPath := filepath.Join(runDir, "01e-write-external-dataset-manifest", "external-dataset-manifest.json")
	if err := os.MkdirAll(filepath.Dir(externalPath), 0o755); err != nil {
		t.Fatalf("create 01e directory: %v", err)
	}
	if err := os.WriteFile(externalPath, []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write external manifest: %v", err)
	}
	deficitPath := filepath.Join(runDir, "03a-allocate-task-quotas", "target-ledger.json")
	if err := shared.WriteJSONAtomic(deficitPath, iocontracts.TargetLedger{}); err != nil {
		t.Fatalf("write target ledger: %v", err)
	}
	reviewPath := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		func() iocontracts.TaskReviewLedgerRow {
			review := reviewRow("cadqatask:a", iocontracts.TaskReviewPass, "2026-11-30T10:00:00Z")
			review.PromptSHA256 = iocontracts.Sha256(table[0].PromptSHA256)
			return review
		}(),
	})
	residualPath := ""
	supportPath, planPath := fullExportSupport(t, runDir)
	input := Input{
		RunDir:                 runDir,
		RunNumber:              1,
		Manifest:               fullExportManifest("cadqarun:test"),
		Checks:                 fullExportPolicy(),
		Balance:                testBalance(),
		PromptTemplateVersion:  "test",
		ExternalManifestPath:   externalPath,
		ReleaseTableParts:      []string{tablePath},
		CompletenessParts:      []string{completenessPath},
		TargetLedgerPath:       deficitPath,
		SupportTablePath:       supportPath,
		PlanPartPaths:          []string{planPath},
		ReviewLedgerPath:       reviewPath,
		ReleaseRoot:            filepath.Join(runDir, "release"),
		ArtifactIdentitySHA256: "full-export-test",
		GeneratorVersion:       "dev",
	}
	id, err := releaseID(input)
	if err != nil {
		t.Fatalf("compute release id: %v", err)
	}
	residualPath = writeResidualLedger(t, []iocontracts.ResidualLedgerRow{
		{
			RunID:                 "cadqarun:test",
			ReleaseID:             id,
			DrawIndex:             0,
			ProgramID:             "cadqaprog:a",
			ProgramSHA256:         iocontracts.Sha256(strings.Repeat("a", 64)),
			Status:                iocontracts.ResidualMatch,
			SampleSeed:            "cadqa-residual-v1",
			PoolSHA256:            iocontracts.Sha256(strings.Repeat("d", 64)),
			PoolSize:              1,
			SampleSize:            1,
			SampleKind:            iocontracts.ResidualSample,
			BoundP:                "0.01",
			DrawSHA256:            iocontracts.Sha256(strings.Repeat("e", 64)),
			DifferentialVersion:   "cadqa-graph-differential-v2",
			TolerancePolicySHA256: iocontracts.Sha256(strings.Repeat("f", 64)),
		},
	})
	input.ResidualLedgerPath = residualPath
	return input
}

func fullExportManifest(runID string) iocontracts.RunManifest {
	return iocontracts.RunManifest{
		RunID:               runID,
		RunNumber:           1,
		SchemaVersion:       1,
		ImplementationScope: iocontracts.ScopeP0,
		SupportFixtures:     iocontracts.SupportFixtures{FixtureSetSHA256: "fixture-set-sha", Count: 1},
		PolicyFiles: iocontracts.PolicyFiles{
			Balance: iocontracts.PolicyFileRef{Version: 1, SHA256: iocontracts.Sha256(strings.Repeat("1", 64))},
			Checks:  iocontracts.PolicyFileRef{Version: 1, SHA256: iocontracts.Sha256(strings.Repeat("2", 64))},
			Prompts: iocontracts.PromptFileRef{Version: "1", SHA256: iocontracts.Sha256(strings.Repeat("3", 64))},
		},
	}
}

func TestReleaseRowRequiresDefinitionSHA256(t *testing.T) {
	row := fullExportRow()
	if err := validateRow(row); err != nil {
		t.Fatalf("valid row: %v", err)
	}
	row.DefinitionSHA256 = ""
	if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "definition_sha256 is empty") {
		t.Fatalf("missing definition_sha256 error = %v", err)
	}
}

// TestRunFullExportWritesTheThreeReviewLedgers pins the full-mode export path:
// the release carries the three ledgers and the accepted-absence provenance,
// and the manifest records their hashes.
func TestRunFullExportWritesTheThreeReviewLedgers(t *testing.T) {
	runDir := t.TempDir()
	input := fullExportInput(t, runDir)
	output, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("full export: %v", err)
	}
	rows, err := shared.ReadParquet[iocontracts.ReleaseRow](filepath.Join(output.ReleasePath, "release.parquet"))
	if err != nil {
		t.Fatalf("read release table: %v", err)
	}
	if len(rows) != 1 || rows[0].DefinitionSHA256 != testDefinitionSHA {
		t.Fatalf("release row definition hash = %q", rows[0].DefinitionSHA256)
	}
	for _, name := range []string{
		"review-ledger.parquet",
		"absence-ledger.parquet",
		"residual-ledger.parquet",
		"manifest.json",
		"dataset-card.md",
	} {
		if _, err := os.Stat(filepath.Join(output.ReleasePath, name)); err != nil {
			t.Fatalf("release artifact %s: %v", name, err)
		}
	}
	manifestData, err := os.ReadFile(filepath.Join(output.ReleasePath, "manifest.json"))
	if err != nil {
		t.Fatalf("read release manifest: %v", err)
	}
	var manifest iocontracts.ReleaseManifest
	if err := shared.UnmarshalJSONStrict(manifestData, &manifest); err != nil {
		t.Fatalf("decode release manifest: %v", err)
	}
	if manifest.ReviewLedgerSHA256 == nil || *manifest.ReviewLedgerSHA256 == "" {
		t.Error("manifest has no review_ledger_sha256")
	}
	if manifest.AbsenceLedgerSHA256 == nil || *manifest.AbsenceLedgerSHA256 == "" {
		t.Error("manifest has no absence_ledger_sha256")
	}
	if manifest.ResidualLedgerSHA256 == nil || *manifest.ResidualLedgerSHA256 == "" {
		t.Error("manifest has no residual_ledger_sha256")
	}
	if manifest.AcceptedAbsencesSHA256 != nil || manifest.AcceptedAbsenceCount != 0 {
		t.Errorf("manifest accepted absences = %v/%d, want null/0", manifest.AcceptedAbsencesSHA256, manifest.AcceptedAbsenceCount)
	}
}

// TestRunFullExportSkippedGateExportsWithoutReviewLedgers pins the declared
// bootstrap: a full-mode policy with review_gate: skipped still derives the
// absence ledger for the browser but writes a release with no task review or
// residual ledger input.
func TestRunFullExportSkippedGateExportsWithoutReviewLedgers(t *testing.T) {
	runDir := t.TempDir()
	input := fullExportInput(t, runDir)
	input.Checks.ReviewGate = shared.ReviewGateSkipped
	input.ReviewLedgerPath = ""
	input.ResidualLedgerPath = ""
	output, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("full export with a skipped review gate: %v", err)
	}
	for _, name := range []string{
		"release.parquet",
		"absence-ledger.parquet",
		"manifest.json",
	} {
		if _, err := os.Stat(filepath.Join(output.ReleasePath, name)); err != nil {
			t.Fatalf("release artifact %s: %v", name, err)
		}
	}
	manifestData, err := os.ReadFile(filepath.Join(output.ReleasePath, "manifest.json"))
	if err != nil {
		t.Fatalf("read release manifest: %v", err)
	}
	var manifest iocontracts.ReleaseManifest
	if err := shared.UnmarshalJSONStrict(manifestData, &manifest); err != nil {
		t.Fatalf("decode release manifest: %v", err)
	}
	if manifest.AbsenceLedgerSHA256 == nil || *manifest.AbsenceLedgerSHA256 == "" {
		t.Error("manifest has no absence_ledger_sha256")
	}
	if manifest.ReviewLedgerSHA256 != nil {
		t.Errorf("manifest review_ledger_sha256 = %q, want null", *manifest.ReviewLedgerSHA256)
	}
	if manifest.ResidualLedgerSHA256 != nil {
		t.Errorf("manifest residual_ledger_sha256 = %q, want null", *manifest.ResidualLedgerSHA256)
	}
}

// TestRunFullExportRejectsAcceptedAbsencesWhenReviewGateIsSkipped keeps the
// policy honest: an accepted-absence document is review-gate input, so a policy
// that skips the review gate cannot silently ignore it.
func TestRunFullExportRejectsAcceptedAbsencesWhenReviewGateIsSkipped(t *testing.T) {
	runDir := t.TempDir()
	input := fullExportInput(t, runDir)
	input.Checks.ReviewGate = shared.ReviewGateSkipped
	input.AcceptedAbsencesPath = filepath.Join(runDir, "accepted-absences.json")
	_, err := Run(context.Background(), input)
	if err == nil || !strings.Contains(err.Error(), "review_gate is skipped") {
		t.Fatalf("full export error = %v, want the skipped review gate", err)
	}
}

// TestRunFullExportBlocksWithoutAReviewPass keeps the review gate honest: removing the
// pass leaves the export refused and writes no release.
func TestRunFullExportBlocksWithoutAReviewPass(t *testing.T) {
	runDir := t.TempDir()
	input := fullExportInput(t, runDir)
	input.ReviewLedgerPath = writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		func() iocontracts.TaskReviewLedgerRow {
			review := reviewRow("cadqatask:a", iocontracts.TaskReviewPending, "2026-11-30T10:00:00Z")
			review.PromptSHA256 = iocontracts.Sha256(fullExportRow().PromptSHA256)
			return review
		}(),
	})
	_, err := Run(context.Background(), input)
	if err == nil || !strings.Contains(err.Error(), "missing pass for predicate property/area") {
		t.Fatalf("full export error = %v, want the missing review predicate", err)
	}
	manifests, globErr := filepath.Glob(filepath.Join(input.ReleaseRoot, "*", "manifest.json"))
	if globErr != nil {
		t.Fatalf("glob manifests: %v", globErr)
	}
	if len(manifests) != 0 {
		t.Fatalf("a blocked export wrote a manifest: %v", manifests)
	}
}

// TestRunFullExportRecordsAnAcceptedAbsence pins the accepted-absence path: the
// document waives the extractor_gap blocker, stays out of the ledger rows, and
// its hash and count reach the manifest.
func TestRunFullExportRecordsAnAcceptedAbsence(t *testing.T) {
	runDir := t.TempDir()
	input := fullExportInput(t, runDir)
	writeMarkers(t, runDir, map[iocontracts.PipelineStageStem]int64{
		iocontracts.Stem01bSelectProgramPool:        2,
		iocontracts.Stem01cFetchProgramPool:         2,
		iocontracts.Stem01dNormalizePrograms:        2,
		iocontracts.Stem02aExtractCadQueryAST:       2,
		iocontracts.Stem02bExecuteCadQuery:          1,
		iocontracts.Stem02cBuildCADGraph:            1,
		iocontracts.Stem03bConstructTaskDefinitions: 1,
		iocontracts.Stem04RenderPromptAndChoices:    1,
	})
	inputSha := "bbbb"
	failurePart := filepath.Join(t.TempDir(), "failures.parquet")
	if err := shared.WriteParquetPart(failurePart, []shared.FailureRecord{{
		FailureID:       uuid.New(),
		PipelineStage:   iocontracts.PipelineStage02bExecuteCadquery,
		ProgramID:       "cadqaprog:b",
		InputSHA256:     &inputSha,
		ReasonCode:      "missing_state",
		Disposition:     iocontracts.FailureDispositionExtractorGap,
		Detail:          "a selector on a sketch workplane has no solid state",
		OccurrenceCount: 1,
	}}, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem02bExecuteCadQuery,
		SchemaVersion:    "cadqa-failure-record-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write failure part: %v", err)
	}
	input.FailurePartPaths = []string{failurePart}
	input.AcceptedAbsencesPath = writeAcceptedAbsences(t, []AcceptedAbsence{{
		PipelineStage:   iocontracts.PipelineStage02bExecuteCadquery,
		SubjectKind:     iocontracts.AbsenceProgram,
		SubjectIdentity: "program:cadqaprog:b@bbbb",
		Reason:          "a selector on a sketch workplane has no solid state",
		Owner:           "owner",
	}})
	output, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("full export with an accepted absence: %v", err)
	}
	manifestData, err := os.ReadFile(filepath.Join(output.ReleasePath, "manifest.json"))
	if err != nil {
		t.Fatalf("read release manifest: %v", err)
	}
	var manifest iocontracts.ReleaseManifest
	if err := shared.UnmarshalJSONStrict(manifestData, &manifest); err != nil {
		t.Fatalf("decode release manifest: %v", err)
	}
	if manifest.AcceptedAbsencesSHA256 == nil || *manifest.AcceptedAbsencesSHA256 == "" {
		t.Error("manifest has no accepted_absences_sha256")
	}
	if manifest.AcceptedAbsenceCount != 1 {
		t.Errorf("accepted_absence_count = %d, want 1", manifest.AcceptedAbsenceCount)
	}
	if _, err := os.Stat(filepath.Join(output.ReleasePath, "accepted-absences.json")); err != nil {
		t.Fatalf("release has no accepted-absences.json: %v", err)
	}
	absence, err := shared.ReadParquet[iocontracts.AbsenceLedgerRow](
		filepath.Join(output.ReleasePath, "absence-ledger.parquet"),
	)
	if err != nil {
		t.Fatalf("read absence ledger: %v", err)
	}
	found := false
	for _, row := range absence {
		if row.SubjectIdentity == "program:cadqaprog:b@bbbb" {
			found = true
		}
	}
	if !found {
		t.Error("the accepted row left the absence ledger")
	}
}
