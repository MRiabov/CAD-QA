package validate_and_export_release

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

const (
	testDefinitionSHA = "1111111111111111111111111111111111111111111111111111111111111111"
	testPromptSHA     = "2222222222222222222222222222222222222222222222222222222222222222"
)

func writeReviewLedger(t *testing.T, rows []iocontracts.TaskReviewLedgerRow) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "review-ledger.parquet")
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem05ValidateAndExportRelease,
		SchemaVersion:    "cadqa-task-review-ledger-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write review ledger: %v", err)
	}
	return path
}

func reviewRow(taskID string, verdict iocontracts.TaskReviewVerdict, reviewedAt string) iocontracts.TaskReviewLedgerRow {
	return iocontracts.TaskReviewLedgerRow{
		TaskID:           taskID,
		DefinitionSHA256: testDefinitionSHA,
		PromptSHA256:     testPromptSHA,
		Verdict:          verdict,
		Reviewer:         "reviewer",
		ReviewedAt:       reviewedAt,
	}
}

// reviewTable returns one row whose cell the support table supports.
func reviewTable() iocontracts.ReleaseTable {
	row := baseRow("cadqatask:a", 1)
	row.DefinitionSHA256 = testDefinitionSHA
	row.PromptSHA256 = testPromptSHA
	return iocontracts.ReleaseTable{row}
}

func reviewSupport(step int) []iocontracts.TaskReasoningStepSupportRow {
	return []iocontracts.TaskReasoningStepSupportRow{
		supportRow(iocontracts.SupportClueType, string(iocontracts.ClueProperty), step, true, ""),
		supportRow(iocontracts.SupportAnswerMeaning, string(iocontracts.AnswerArea), step, true, ""),
		supportRow(iocontracts.SupportAnswerFormat, string(iocontracts.FormatNumber), step, true, ""),
	}
}

func TestReviewGateRequiresACurrentPassForEveryCell(t *testing.T) {
	table := reviewTable()
	support := reviewSupport(1)
	path := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		reviewRow("cadqatask:a", iocontracts.TaskReviewPass, "2026-11-30T10:00:00Z"),
	})
	if _, err := evaluateTaskReviewGate(path, table, support); err != nil {
		t.Fatalf("passing review gate: %v", err)
	}

	// A pending verdict is not an approval, so the cell is uncovered.
	pending := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		reviewRow("cadqatask:a", iocontracts.TaskReviewPending, "2026-11-30T10:00:00Z"),
	})
	_, err := evaluateTaskReviewGate(pending, table, support)
	if err == nil || !strings.Contains(err.Error(), "missing pass for step_1/property") {
		t.Fatalf("pending verdict error = %v, want the missing cell named", err)
	}
}

func TestReviewGateDefectBlocksAReleaseRow(t *testing.T) {
	path := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		reviewRow("cadqatask:a", iocontracts.TaskReviewDefect, "2026-11-30T10:00:00Z"),
	})
	_, err := evaluateTaskReviewGate(path, reviewTable(), reviewSupport(1))
	if err == nil || !strings.Contains(err.Error(), "defect verdict for cadqatask:a") {
		t.Fatalf("defect error = %v, want the defect named", err)
	}
}

func TestReviewGateStaleKeyDoesNotCoverTheRow(t *testing.T) {
	stale := reviewRow("cadqatask:a", iocontracts.TaskReviewPass, "2026-11-30T10:00:00Z")
	stale.DefinitionSHA256 = iocontracts.Sha256(strings.Repeat("3", 64))
	path := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{stale})
	_, err := evaluateTaskReviewGate(path, reviewTable(), reviewSupport(1))
	if err == nil || !strings.Contains(err.Error(), "missing pass") {
		t.Fatalf("stale review error = %v, want a missing cell", err)
	}
}

func TestReviewGateLatestVerdictWins(t *testing.T) {
	path := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		reviewRow("cadqatask:a", iocontracts.TaskReviewDefect, "2026-11-30T10:00:00Z"),
		reviewRow("cadqatask:a", iocontracts.TaskReviewPass, "2026-11-30T11:00:00Z"),
	})
	if _, err := evaluateTaskReviewGate(path, reviewTable(), reviewSupport(1)); err != nil {
		t.Fatalf("latest pass should supersede the defect: %v", err)
	}
}

func TestReviewGateSixToTenTierCountsTasks(t *testing.T) {
	first := baseRow("cadqatask:a", 6)
	first.DefinitionSHA256 = testDefinitionSHA
	first.PromptSHA256 = testPromptSHA
	second := baseRow("cadqatask:b", 6)
	second.DefinitionSHA256 = testDefinitionSHA
	second.PromptSHA256 = testPromptSHA
	table := iocontracts.ReleaseTable{first, second}

	onePass := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		reviewRow("cadqatask:a", iocontracts.TaskReviewPass, "2026-11-30T10:00:00Z"),
	})
	_, err := evaluateTaskReviewGate(onePass, table, nil)
	if err == nil || !strings.Contains(err.Error(), "step_6 has 1 of 2 passing tasks") {
		t.Fatalf("tier gap error = %v, want the short tier named", err)
	}

	bothPass := writeReviewLedger(t, []iocontracts.TaskReviewLedgerRow{
		reviewRow("cadqatask:a", iocontracts.TaskReviewPass, "2026-11-30T10:00:00Z"),
		reviewRow("cadqatask:b", iocontracts.TaskReviewPass, "2026-11-30T10:00:00Z"),
	})
	if _, err := evaluateTaskReviewGate(bothPass, table, nil); err != nil {
		t.Fatalf("both tier tasks passed: %v", err)
	}
}

func writeAcceptedAbsences(t *testing.T, entries []AcceptedAbsence) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "accepted-absences.json")
	var builder strings.Builder
	builder.WriteString(`{"accepted_absences":[`)
	for index, entry := range entries {
		if index > 0 {
			builder.WriteString(",")
		}
		fmt.Fprintf(&builder,
			`{"pipeline_stage":%q,"subject_kind":%q,"subject_identity":%q,"reason":%q,"owner":%q}`,
			entry.PipelineStage, entry.SubjectKind, entry.SubjectIdentity, entry.Reason, entry.Owner,
		)
	}
	builder.WriteString("]}")
	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		t.Fatalf("write accepted absences: %v", err)
	}
	return path
}

func extractorGapLedger() AbsenceLedger {
	row := iocontracts.AbsenceLedgerRow{
		RunID:           "cadqarun:test",
		ReleaseID:       "cadqarel:test",
		PipelineStage:   iocontracts.PipelineStage02bExecuteCadquery,
		SubjectKind:     iocontracts.AbsenceProgram,
		SubjectIdentity: "program:cadqaprog:a@aaaa",
	}
	disposition := iocontracts.FailureDispositionExtractorGap
	row.Disposition = &disposition
	return AbsenceLedger{
		Rows: []iocontracts.AbsenceLedgerRow{row},
		Blockers: []AbsenceBlocker{{
			BlockKind:       AbsenceBlockExtractorGap,
			PipelineStage:   row.PipelineStage,
			SubjectKind:     row.SubjectKind,
			SubjectIdentity: row.SubjectIdentity,
		}},
	}
}

func TestAcceptedAbsenceWaivesAnExtractorGapRow(t *testing.T) {
	path := writeAcceptedAbsences(t, []AcceptedAbsence{{
		PipelineStage:   iocontracts.PipelineStage02bExecuteCadquery,
		SubjectKind:     iocontracts.AbsenceProgram,
		SubjectIdentity: "program:cadqaprog:a@aaaa",
		Reason:          "degenerate geometry",
		Owner:           "owner",
	}})
	document, err := loadAcceptedAbsenceDocument(path)
	if err != nil {
		t.Fatalf("load document: %v", err)
	}
	ledger, err := applyAcceptedAbsences(extractorGapLedger(), document)
	if err != nil {
		t.Fatalf("apply document: %v", err)
	}
	if ledger.Blocked() {
		t.Fatalf("accepted extractor_gap still blocks: %s", ledger.Summary())
	}
	if len(ledger.Rows) != 1 {
		t.Fatalf("accepted row left the ledger: %d rows", len(ledger.Rows))
	}
	if document.SHA256 == "" || len(document.Entries) != 1 {
		t.Fatalf("document provenance = %+v", document)
	}
}

func TestAcceptedAbsenceRejectsACapabilityRow(t *testing.T) {
	ledger := AbsenceLedger{
		Rows: []iocontracts.AbsenceLedgerRow{{
			PipelineStage:   iocontracts.PipelineStage02cBuildCadGraph,
			SubjectKind:     iocontracts.AbsenceCapability,
			SubjectIdentity: "extraction:entity:point_probe",
		}},
	}
	path := writeAcceptedAbsences(t, []AcceptedAbsence{{
		PipelineStage:   iocontracts.PipelineStage02cBuildCadGraph,
		SubjectKind:     iocontracts.AbsenceCapability,
		SubjectIdentity: "extraction:entity:point_probe",
		Reason:          "accepted",
		Owner:           "owner",
	}})
	document, err := loadAcceptedAbsenceDocument(path)
	if err != nil {
		t.Fatalf("load document: %v", err)
	}
	_, err = applyAcceptedAbsences(ledger, document)
	if err == nil || !strings.Contains(err.Error(), "capability row is never acceptable") {
		t.Fatalf("capability acceptance error = %v", err)
	}
}

func TestAcceptedAbsenceMatchingNoRowIsAnInputError(t *testing.T) {
	path := writeAcceptedAbsences(t, []AcceptedAbsence{{
		PipelineStage:   iocontracts.PipelineStage02bExecuteCadquery,
		SubjectKind:     iocontracts.AbsenceProgram,
		SubjectIdentity: "program:cadqaprog:missing@bbbb",
		Reason:          "accepted",
		Owner:           "owner",
	}})
	document, err := loadAcceptedAbsenceDocument(path)
	if err != nil {
		t.Fatalf("load document: %v", err)
	}
	_, err = applyAcceptedAbsences(extractorGapLedger(), document)
	if err == nil || !strings.Contains(err.Error(), "matches no derived absence row") {
		t.Fatalf("unmatched acceptance error = %v", err)
	}
}

func TestAcceptedAbsenceRequiresReasonOwnerAndUniqueKey(t *testing.T) {
	base := AcceptedAbsence{
		PipelineStage:   iocontracts.PipelineStage02bExecuteCadquery,
		SubjectKind:     iocontracts.AbsenceProgram,
		SubjectIdentity: "program:cadqaprog:a@aaaa",
		Reason:          "degenerate geometry",
		Owner:           "owner",
	}
	for name, entry := range map[string]AcceptedAbsence{
		"no reason": func() AcceptedAbsence { copy := base; copy.Reason = ""; return copy }(),
		"no owner":  func() AcceptedAbsence { copy := base; copy.Owner = " "; return copy }(),
	} {
		path := writeAcceptedAbsences(t, []AcceptedAbsence{entry})
		if _, err := loadAcceptedAbsenceDocument(path); err == nil {
			t.Errorf("%s: document loaded without the missing field", name)
		}
	}
	path := writeAcceptedAbsences(t, []AcceptedAbsence{base, base})
	if _, err := loadAcceptedAbsenceDocument(path); err == nil {
		t.Error("repeated key loaded as two entries")
	}
}

func residualRow(index int, runID, releaseID string, status iocontracts.ResidualStatus, mismatch int) iocontracts.ResidualLedgerRow {
	return iocontracts.ResidualLedgerRow{
		RunID:                 runID,
		ReleaseID:             releaseID,
		DrawIndex:             index,
		ProgramID:             fmt.Sprintf("cadqaprog:%d", index),
		ProgramSHA256:         iocontracts.Sha256(fmt.Sprintf("%064d", index)),
		Status:                status,
		MismatchCount:         mismatch,
		SampleSeed:            "cadqa-residual-v1",
		PoolSHA256:            iocontracts.Sha256(strings.Repeat("4", 64)),
		PoolSize:              2,
		SampleSize:            2,
		SampleKind:            iocontracts.ResidualSample,
		BoundP:                "0.01",
		DrawSHA256:            iocontracts.Sha256(strings.Repeat("5", 64)),
		DifferentialVersion:   "cadqa-graph-differential-v2",
		TolerancePolicySHA256: iocontracts.Sha256(strings.Repeat("6", 64)),
	}
}

func writeResidualLedger(t *testing.T, rows []iocontracts.ResidualLedgerRow) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "residual-ledger.parquet")
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem05ValidateAndExportRelease,
		SchemaVersion:    "cadqa-residual-ledger-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write residual ledger: %v", err)
	}
	return path
}

func residualTable(programs int) iocontracts.ReleaseTable {
	table := make(iocontracts.ReleaseTable, 0, programs)
	for index := 0; index < programs; index++ {
		table = append(table, iocontracts.ReleaseRow{ProgramID: fmt.Sprintf("cadqaprog:%d", index)})
	}
	return table
}

func TestResidualLedgerAcceptsACleanDraw(t *testing.T) {
	rows := []iocontracts.ResidualLedgerRow{
		residualRow(0, "cadqarun:test", "cadqarel:test", iocontracts.ResidualMatch, 0),
		residualRow(1, "cadqarun:test", "cadqarel:test", iocontracts.ResidualMatch, 0),
	}
	path := writeResidualLedger(t, rows)
	if _, err := evaluateResidualLedger(path, "cadqarun:test", "cadqarel:test", residualTable(2)); err != nil {
		t.Fatalf("clean draw blocked: %v", err)
	}
}

func TestResidualLedgerShortSampleBlocks(t *testing.T) {
	rows := make([]iocontracts.ResidualLedgerRow, 299)
	for index := range rows {
		rows[index] = residualRow(index, "cadqarun:test", "cadqarel:test", iocontracts.ResidualMatch, 0)
		rows[index].PoolSize = 300
		rows[index].SampleSize = 299
		rows[index].PoolSHA256 = iocontracts.Sha256(strings.Repeat("4", 64))
	}
	path := writeResidualLedger(t, rows)
	_, err := evaluateResidualLedger(path, "cadqarun:test", "cadqarel:test", residualTable(1))
	if err == nil || !strings.Contains(err.Error(), "below min(pool_size, 300) = 300") {
		t.Fatalf("short sample error = %v", err)
	}
}

func TestResidualLedgerMismatchBlocks(t *testing.T) {
	rows := []iocontracts.ResidualLedgerRow{
		residualRow(0, "cadqarun:test", "cadqarel:test", iocontracts.ResidualMismatch, 1),
		residualRow(1, "cadqarun:test", "cadqarel:test", iocontracts.ResidualMatch, 0),
	}
	path := writeResidualLedger(t, rows)
	_, err := evaluateResidualLedger(path, "cadqarun:test", "cadqarel:test", residualTable(2))
	if err == nil || !strings.Contains(err.Error(), "has a mismatch: cadqaprog:0") {
		t.Fatalf("mismatch error = %v", err)
	}
}

func TestResidualLedgerRejectsAnImpossibleDraw(t *testing.T) {
	rows := []iocontracts.ResidualLedgerRow{
		residualRow(0, "cadqarun:test", "cadqarel:test", iocontracts.ResidualMatch, 0),
		residualRow(1, "cadqarun:test", "cadqarel:test", iocontracts.ResidualMatch, 0),
	}
	for index := range rows {
		rows[index].PoolSize = 1
	}
	path := writeResidualLedger(t, rows)
	_, err := evaluateResidualLedger(path, "cadqarun:test", "cadqarel:test", residualTable(1))
	if err == nil || !strings.Contains(err.Error(), "draws 2 programs from a pool of 1") {
		t.Fatalf("impossible draw error = %v", err)
	}
}

func TestResidualLedgerNamesTheRunReleaseAndPool(t *testing.T) {
	rows := []iocontracts.ResidualLedgerRow{
		residualRow(0, "cadqarun:other", "cadqarel:test", iocontracts.ResidualMatch, 0),
		residualRow(1, "cadqarun:other", "cadqarel:test", iocontracts.ResidualMatch, 0),
	}
	path := writeResidualLedger(t, rows)
	if _, err := evaluateResidualLedger(path, "cadqarun:test", "cadqarel:test", residualTable(2)); err == nil {
		t.Fatal("a ledger for another run passed")
	}

	rows[0].RunID = "cadqarun:test"
	rows[1].RunID = "cadqarun:test"
	rows[0].ReleaseID = "cadqarel:other"
	rows[1].ReleaseID = "cadqarel:other"
	path = writeResidualLedger(t, rows)
	if _, err := evaluateResidualLedger(path, "cadqarun:test", "cadqarel:test", residualTable(2)); err == nil {
		t.Fatal("a ledger for another release passed")
	}

	rows[0].ReleaseID = "cadqarel:test"
	rows[1].ReleaseID = "cadqarel:test"
	path = writeResidualLedger(t, rows)
	if _, err := evaluateResidualLedger(path, "cadqarun:test", "cadqarel:test", residualTable(3)); err == nil {
		t.Fatal("a pool smaller than the release passed")
	}
}
