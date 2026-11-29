package validate_and_export_release

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func TestMustExtractCapabilitiesAreUnique(t *testing.T) {
	capabilities := MustExtractCapabilities()
	counts := map[CapabilityCellKind]int{}
	seen := map[string]bool{}
	for _, capability := range capabilities {
		if capability.Cell == "" {
			t.Fatalf("capability %+v has no cell text", capability)
		}
		if seen[capability.Cell] {
			t.Fatalf("duplicate capability cell %q", capability.Cell)
		}
		seen[capability.Cell] = true
		counts[capability.CellKind]++
	}
	if counts[CapabilityEntity] != 11 {
		t.Errorf("entity cells = %d, want 11", counts[CapabilityEntity])
	}
	if counts[CapabilityRelation] != 15 {
		t.Errorf("relation cells = %d, want 15", counts[CapabilityRelation])
	}
	if counts[CapabilityMeasurement] != 22 {
		t.Errorf("measurement cells = %d, want 22 (only the solid state has a box)", counts[CapabilityMeasurement])
	}
	if counts[CapabilityDerived] != 6 {
		t.Errorf("derived cells = %d, want 6", counts[CapabilityDerived])
	}
}

// TestAbsenceLedgerRecordsEveryRejectedProgram implements the program half of
// the absence ledger contract: one row per rejected program, carrying its reason
// and disposition.
func TestAbsenceLedgerRecordsEveryRejectedProgram(t *testing.T) {
	shaA := "aaaa"
	shaB := "bbbb"
	failures := []shared.FailureRecord{
		failure("cadqaprog:"+shaA, iocontracts.PipelineStage02bExecuteCadquery, "geometry_capture", iocontracts.FailureDispositionCorpusDefect, shaA),
		failure("cadqaprog:"+shaB, iocontracts.PipelineStage02aExtractCadqueryAst, "unsupported_call", iocontracts.FailureDispositionByDesign, shaB),
		failure("cadqaprog:"+shaB, iocontracts.PipelineStage02cBuildCadGraph, "state_size_limit", iocontracts.FailureDispositionByDesign, shaB),
	}

	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     "cadqarun:test",
		ReleaseID: "cadqarel:test",
		Failures:  failures,
		Reports:   []iocontracts.GraphCompletenessReport{completeReport("cadqaprog:ok")},
	})
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(ledger.Rows) != 3 {
		t.Fatalf("rows = %d, want 3: %+v", len(ledger.Rows), ledger.Rows)
	}
	if ledger.Blocked() {
		t.Fatalf("ledger blocked: %s", ledger.Summary())
	}
	for index, row := range ledger.Rows {
		if row.SubjectKind != iocontracts.AbsenceProgram {
			t.Fatalf("row %d subject = %q, want program", index, row.SubjectKind)
		}
		if row.ReasonCode == nil || *row.ReasonCode == "" {
			t.Fatalf("row %d has no reason", index)
		}
		if row.Disposition == nil {
			t.Fatalf("row %d has no disposition", index)
		}
		if row.LedgerID.Version() != 5 {
			t.Fatalf("row %d ledger_id is not UUID v5", index)
		}
	}
	if ledger.Rows[0].PipelineStage != iocontracts.PipelineStage02aExtractCadqueryAst {
		t.Fatalf("rows are not sorted by pipeline stage: %+v", ledger.Rows)
	}
	if got, want := ledger.Rows[0].SubjectIdentity, "program:cadqaprog:bbbb@bbbb"; got != want {
		t.Fatalf("first identity = %q, want %q", got, want)
	}
	counts := map[string]int{}
	for _, row := range ledger.Rows {
		counts[row.SubjectIdentity]++
	}
	if counts["program:cadqaprog:bbbb@bbbb"] != 2 {
		t.Fatalf("one program rejected at two stages must have one row per stage: %v", counts)
	}
	if counts["program:cadqaprog:aaaa@aaaa"] != 1 {
		t.Fatalf("aaaa rows = %d, want 1", counts["program:cadqaprog:aaaa@aaaa"])
	}
}

func TestAbsenceLedgerBlocksAnExtractorGap(t *testing.T) {
	sha := "cccc"
	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     "cadqarun:test",
		ReleaseID: "cadqarel:test",
		Failures: []shared.FailureRecord{
			failure("cadqaprog:"+sha, iocontracts.PipelineStage02bExecuteCadquery, "fingerprint_collision", iocontracts.FailureDispositionExtractorGap, sha),
		},
		Reports: []iocontracts.GraphCompletenessReport{completeReport("cadqaprog:ok")},
	})
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if !ledger.Blocked() {
		t.Fatal("an extractor_gap program row did not block")
	}
	if ledger.Blockers[0].BlockKind != AbsenceBlockExtractorGap {
		t.Fatalf("blocker = %q, want extractor_gap", ledger.Blockers[0].BlockKind)
	}
}

func TestAbsenceLedgerIgnoresTaskFailures(t *testing.T) {
	sha := "dddd"
	taskID := "cadqatask:1"
	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     "cadqarun:test",
		ReleaseID: "cadqarel:test",
		Failures: []shared.FailureRecord{
			{
				FailureID:     uuid.New(),
				PipelineStage: iocontracts.PipelineStage03bConstructTaskDefinitions,
				ProgramID:     "cadqaprog:" + sha,
				TaskID:        &taskID,
				InputSHA256:   &sha,
				ReasonCode:    "ambiguous_target",
				Disposition:   iocontracts.FailureDispositionCorpusDefect,
			},
		},
		Reports: []iocontracts.GraphCompletenessReport{completeReport("cadqaprog:ok")},
	})
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(ledger.Rows) != 0 {
		t.Fatalf("task failure produced program rows: %+v", ledger.Rows)
	}
}

func TestAbsenceLedgerDuplicateProgramFailureBlocks(t *testing.T) {
	sha := "eeee"
	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     "cadqarun:test",
		ReleaseID: "cadqarel:test",
		Failures: []shared.FailureRecord{
			failure("cadqaprog:"+sha, iocontracts.PipelineStage02bExecuteCadquery, "geometry_capture", iocontracts.FailureDispositionCorpusDefect, sha),
			failure("cadqaprog:"+sha, iocontracts.PipelineStage02bExecuteCadquery, "timeout", iocontracts.FailureDispositionCorpusDefect, sha),
		},
		Reports: []iocontracts.GraphCompletenessReport{completeReport("cadqaprog:ok")},
	})
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(ledger.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(ledger.Rows))
	}
	if !hasBlocker(ledger, AbsenceBlockDuplicateProgram) {
		t.Fatalf("no duplicate blocker: %s", ledger.Summary())
	}
}

func TestAbsenceLedgerCapabilityCellWithoutGraph(t *testing.T) {
	report := completeReport("cadqaprog:ok")
	for index := range report.EntityRows {
		if report.EntityRows[index].EntityType == iocontracts.CADGraphEntityPointProbe {
			report.EntityRows[index].ActualCount = 0
		}
	}
	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     "cadqarun:test",
		ReleaseID: "cadqarel:test",
		Reports:   []iocontracts.GraphCompletenessReport{report},
	})
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(ledger.Rows) != 1 {
		t.Fatalf("rows = %d, want 1: %+v", len(ledger.Rows), ledger.Rows)
	}
	row := ledger.Rows[0]
	if row.SubjectIdentity != "extraction:entity:point_probe" {
		t.Fatalf("identity = %q", row.SubjectIdentity)
	}
	if row.SubjectKind != iocontracts.AbsenceCapability {
		t.Fatalf("subject kind = %q, want capability", row.SubjectKind)
	}
	if row.Disposition != nil || row.ReasonCode != nil || row.DeficitClass != nil {
		t.Fatalf("capability row carries a disposition, reason, or deficit class: %+v", row)
	}
	if row.Evidence != "completeness:entity:point_probe" {
		t.Fatalf("evidence = %q", row.Evidence)
	}
	if !hasBlocker(ledger, AbsenceBlockCapability) {
		t.Fatalf("capability row did not block: %s", ledger.Summary())
	}
}

// TestAbsenceLedgerRequiresEveryDeclaredCell pins the W3c dependency on the
// completeness report: a report set that cannot name a declared cell is an
// error, not a silent capability absence.
func TestAbsenceLedgerRequiresEveryDeclaredCell(t *testing.T) {
	report := completeReport("cadqaprog:ok")
	trimmed := report.MeasurementRows[:0]
	for _, row := range report.MeasurementRows {
		if row.SubjectKind == iocontracts.CADGraphEntityPair && row.MeasurementKind == iocontracts.MeasureDistance {
			continue
		}
		trimmed = append(trimmed, row)
	}
	report.MeasurementRows = trimmed

	_, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     "cadqarun:test",
		ReleaseID: "cadqarel:test",
		Reports:   []iocontracts.GraphCompletenessReport{report},
	})
	if err == nil {
		t.Fatal("a report set without measurement:distance@pair did not fail")
	}
	if got := err.Error(); !strings.Contains(got, "measurement:distance@pair") {
		t.Fatalf("error does not name the missing cell: %v", err)
	}
}

func TestAbsenceLedgerCapacityFromDeficit(t *testing.T) {
	family := "fam-1"
	capacity := iocontracts.DeficitCapacity
	probe := iocontracts.DeficitProbe
	detail := iocontracts.DetailFamilyQuotaShort
	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     "cadqarun:test",
		ReleaseID: "cadqarel:test",
		Reports:   []iocontracts.GraphCompletenessReport{completeReport("cadqaprog:ok")},
		Deficit: &iocontracts.DeficitLedger{Entries: []iocontracts.DeficitEntry{
			{
				QuotaTarget:              iocontracts.QuotaTargetRef{TaskReasoningStepCount: 3, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: "volume"},
				CadevolveProgramFamilyID: &family,
				RemainingCount:           4,
				DeficitClass:             &capacity,
				AllocationDetail:         &detail,
			},
			{
				QuotaTarget:    iocontracts.QuotaTargetRef{TaskReasoningStepCount: 2, QuotaDimension: iocontracts.DimensionClueType, DimensionValue: "membership"},
				RemainingCount: 2,
				DeficitClass:   &probe,
			},
			{
				QuotaTarget:    iocontracts.QuotaTargetRef{TaskReasoningStepCount: 1, QuotaDimension: iocontracts.DimensionClueType, DimensionValue: "position"},
				RemainingCount: 0,
				DeficitClass:   &probe,
			},
		}},
	})
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(ledger.Rows) != 2 {
		t.Fatalf("rows = %d, want 2: %+v", len(ledger.Rows), ledger.Rows)
	}
	capacityRow := ledger.Rows[1]
	if capacityRow.SubjectKind != iocontracts.AbsenceCapacity {
		t.Fatalf("capacity subject kind = %q", capacityRow.SubjectKind)
	}
	if got, want := capacityRow.SubjectIdentity, "capacity:answer_meaning=volume@fam-1@3"; got != want {
		t.Fatalf("capacity identity = %q, want %q", got, want)
	}
	if capacityRow.ReasonCode == nil || *capacityRow.ReasonCode != string(detail) {
		t.Fatalf("capacity reason = %v, want %q", capacityRow.ReasonCode, detail)
	}
	capabilityRow := ledger.Rows[0]
	if got, want := capabilityRow.SubjectIdentity, "capability:clue_type=membership@unassigned@2@probe_deficit"; got != want {
		t.Fatalf("capability identity = %q, want %q", got, want)
	}
	if capabilityRow.DeficitClass == nil || *capabilityRow.DeficitClass != probe {
		t.Fatalf("capability deficit class = %v", capabilityRow.DeficitClass)
	}
}

func failure(programID string, pipelineStage iocontracts.PipelineStage, reason string, disposition iocontracts.FailureDisposition, sha string) shared.FailureRecord {
	hash := sha
	return shared.FailureRecord{
		FailureID:     uuid.New(),
		PipelineStage: pipelineStage,
		ProgramID:     programID,
		InputSHA256:   &hash,
		ReasonCode:    reason,
		Disposition:   disposition,
	}
}

func completeReport(programID string) iocontracts.GraphCompletenessReport {
	report := iocontracts.GraphCompletenessReport{
		ProgramID:   programID,
		Disposition: iocontracts.CompletenessComplete,
	}
	for _, capability := range MustExtractCapabilities() {
		switch capability.CellKind {
		case CapabilityEntity:
			report.EntityRows = append(report.EntityRows, iocontracts.CADGraphEntityCompleteness{
				EntityType:    *capability.EntityKind,
				ActualCount:   1,
				ExpectedCount: 1,
			})
		case CapabilityRelation:
			report.Rows = append(report.Rows, iocontracts.RelationCompleteness{
				RelationKind:  *capability.RelationKind,
				SubjectKind:   *capability.SubjectKind,
				ObjectKind:    *capability.ObjectKind,
				ActualCount:   1,
				ExpectedCount: 1,
			})
		case CapabilityMeasurement:
			report.MeasurementRows = append(report.MeasurementRows, iocontracts.MeasurementCompleteness{
				SubjectKind:     *capability.SubjectKind,
				MeasurementKind: *capability.MeasurementKind,
				ActualCount:     1,
				ExpectedCount:   1,
			})
		}
	}
	return report
}

func hasBlocker(ledger AbsenceLedger, blockKind AbsenceBlockKind) bool {
	for _, blocker := range ledger.Blockers {
		if blocker.BlockKind == blockKind {
			return true
		}
	}
	return false
}
