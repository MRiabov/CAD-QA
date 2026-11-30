package validate_and_export_release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestAbsenceLedgerOverPoolRun derives the absence ledger over a real
// pre-release pool run and, when CADQA_W3C_ABSENCE_OUT names a directory, writes
// the ledger for the dataset browser. It is the W3c pool verification: the run
// directory is repository-external state, so the test skips when it is not
// supplied.
//
//	go test ./internal/stages/05-validate-and-export-release \
//	  -run TestAbsenceLedgerOverPoolRun \
//	  -args -pool-run=/path/to/run0001 -out=/path/to/absence
func TestAbsenceLedgerOverPoolRun(t *testing.T) {
	runDir := os.Getenv("CADQA_W3C_RUN_DIR")
	if runDir == "" {
		t.Skip("CADQA_W3C_RUN_DIR is not set; skipping the pool run")
	}
	manifest, err := shared.ReadRunManifest(runDir)
	if err != nil {
		t.Fatalf("read run manifest: %v", err)
	}
	set, err := shared.ScanPipelineStageParts(runDir, iocontracts.Stem02cBuildCADGraph)
	if err != nil {
		t.Fatalf("scan 02c parts: %v", err)
	}
	if len(set.SuccessParts) == 0 {
		t.Fatalf("run %s has no 02c parts", runDir)
	}
	var reports []iocontracts.GraphCompletenessReport
	for _, part := range set.SuccessParts {
		rows, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(part, "completeness.parquet"))
		if err != nil {
			t.Fatalf("read completeness from %s: %v", part, err)
		}
		reports = append(reports, rows...)
	}
	var failures []shared.FailureRecord
	for _, pipelineStage := range []iocontracts.PipelineStageStem{
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
	} {
		parts, err := shared.ScanPipelineStageParts(runDir, pipelineStage)
		if err != nil {
			t.Fatalf("scan %s failures: %v", pipelineStage, err)
		}
		for _, path := range parts.FailureParts {
			rows, err := shared.ReadParquet[shared.FailureRecord](path)
			if err != nil {
				t.Fatalf("read failure part %s: %v", path, err)
			}
			failures = append(failures, rows...)
		}
	}
	release, err := releaseID(Input{
		Manifest:              manifest,
		PromptTemplateVersion: manifest.PolicyFiles.Prompts.Version,
		ExternalManifestPath:  filepath.Join(shared.PipelineStageDirectory(runDir, iocontracts.Stem01eWriteExternalDatasetManifest), "external-dataset-manifest.json"),
		GeneratorVersion:      manifest.GeneratorVersion,
	})
	if err != nil {
		t.Fatalf("release id: %v", err)
	}
	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     manifest.RunID,
		ReleaseID: release,
		Failures:  failures,
		Reports:   reports,
	})
	if err != nil {
		t.Fatalf("derive absence ledger: %v", err)
	}

	if len(reports) == 0 {
		t.Fatal("the pool has no accepted graph report")
	}
	t.Logf("reports: %d, failure rows: %d", len(reports), len(failures))
	bySubjectKind := map[iocontracts.AbsenceSubjectKind]int{}
	byReason := map[string]int{}
	byDisposition := map[iocontracts.FailureDisposition]int{}
	blockers := map[AbsenceBlockKind]int{}
	for _, row := range ledger.Rows {
		bySubjectKind[row.SubjectKind]++
		if row.ReasonCode != nil {
			byReason[*row.ReasonCode]++
		}
		if row.Disposition != nil {
			byDisposition[*row.Disposition]++
		}
		if row.SubjectKind == iocontracts.AbsenceProgram && (row.ReasonCode == nil || *row.ReasonCode == "") {
			t.Errorf("program row %s carries no failure reason", row.SubjectIdentity)
		}
	}
	for _, blocker := range ledger.Blockers {
		blockers[blocker.BlockKind]++
	}
	// The pool run is repository-external state, so its failure distribution is
	// not pinned here: a code revision changes which programs are rejected. The
	// invariant is exhaustive accounting, one row per failure record, and one
	// blocker per row whose disposition is extractor_gap.
	if bySubjectKind[iocontracts.AbsenceProgram] != len(failures) {
		t.Errorf("program rows = %d, want one per failure row (%d); reasons: %v", bySubjectKind[iocontracts.AbsenceProgram], len(failures), byReason)
	}
	if bySubjectKind[iocontracts.AbsenceProgram] == 0 {
		t.Error("the pool has no rejected program; the run does not exercise the program rows")
	}
	if bySubjectKind[iocontracts.AbsenceCapability] != 0 {
		t.Errorf("capability rows = %d, want 0; the full pool realizes every declared cell", bySubjectKind[iocontracts.AbsenceCapability])
	}
	if bySubjectKind[iocontracts.AbsenceCapacity] != 0 {
		t.Errorf("capacity rows = %d, want 0; this derivation passes no deficit ledger", bySubjectKind[iocontracts.AbsenceCapacity])
	}
	extractorGap := byDisposition[iocontracts.FailureDispositionExtractorGap]
	if blockers[AbsenceBlockExtractorGap] != extractorGap {
		t.Errorf("extractor_gap blockers = %d, want one per extractor_gap row (%d); reasons: %v", blockers[AbsenceBlockExtractorGap], extractorGap, byReason)
	}
	if ledger.Blocked() != (extractorGap > 0) {
		t.Errorf("ledger.Blocked() = %v, want %v for %d extractor_gap rows", ledger.Blocked(), extractorGap > 0, extractorGap)
	}
	t.Logf("program rows: %d, extractor_gap rows: %d, reasons: %v", bySubjectKind[iocontracts.AbsenceProgram], extractorGap, byReason)

	out := os.Getenv("CADQA_W3C_ABSENCE_OUT")
	if out == "" {
		return
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatalf("create output directory: %v", err)
	}
	path := filepath.Join(out, "absence-ledger.parquet")
	if err := WriteAbsenceLedger(path, ledger.Rows, "w3c-pool", manifest.GeneratorVersion); err != nil {
		t.Fatalf("write absence ledger: %v", err)
	}
	roundTrip, err := shared.ReadParquet[iocontracts.AbsenceLedgerRow](path)
	if err != nil {
		t.Fatalf("read back absence ledger: %v", err)
	}
	if len(roundTrip) != len(ledger.Rows) {
		t.Fatalf("round-trip rows = %d, want %d", len(roundTrip), len(ledger.Rows))
	}
	t.Logf("wrote %s (%d rows, %d blockers)", path, len(roundTrip), len(ledger.Blockers))
}
