package validate_and_export_release

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// writeMarkers writes one completion marker per stage with the given row count.
func writeMarkers(t *testing.T, runDir string, rows map[iocontracts.PipelineStageStem]int64) {
	t.Helper()
	for pipelineStage, rowCount := range rows {
		marker := iocontracts.PipelineStageCompletionMarker{
			PipelineStage:      pipelineStage,
			RowCount:           rowCount,
			Complete:           true,
			PartCount:          1,
			Outputs:            map[string]string{},
			FailurePartsSHA256: nil,
		}
		if err := shared.WritePipelineStageMarker(runDir, marker); err != nil {
			t.Fatalf("write %s marker: %v", pipelineStage, err)
		}
	}
}

// selectionWithReservePassesReconciliation pins the case run0007 hit: 01b
// selects the active 1500, 01c fetches 1499 more reserve rows, and 01d
// normalizes only the active set. Reserve rows are fetched, not normalized, so
// they must not count as entered.
func TestReserveRowsDoNotBreakFailureReconciliation(t *testing.T) {
	runDir := t.TempDir()
	writeMarkers(t, runDir, map[iocontracts.PipelineStageStem]int64{
		iocontracts.Stem01bSelectProgramPool:        1500,
		iocontracts.Stem01cFetchProgramPool:         1950,
		iocontracts.Stem01dNormalizePrograms:        1500,
		iocontracts.Stem02aExtractCadQueryAST:       1500,
		iocontracts.Stem02bExecuteCadQuery:          1500,
		iocontracts.Stem02cBuildCADGraph:            1500,
		iocontracts.Stem03bConstructTaskDefinitions: 0,
		iocontracts.Stem04RenderPromptAndChoices:    0,
	})

	if err := reconcile(Input{RunDir: runDir}, iocontracts.ReleaseTable{}, nil); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
}

// TestLostProgramWithoutFailureRowFails stays honest: a pipeline stage that
// really loses a program still has to record it.
func TestLostProgramWithoutFailureRowFails(t *testing.T) {
	runDir := t.TempDir()
	writeMarkers(t, runDir, map[iocontracts.PipelineStageStem]int64{
		iocontracts.Stem01bSelectProgramPool:        1500,
		iocontracts.Stem01cFetchProgramPool:         1950,
		iocontracts.Stem01dNormalizePrograms:        1400,
		iocontracts.Stem02aExtractCadQueryAST:       1400,
		iocontracts.Stem02bExecuteCadQuery:          1400,
		iocontracts.Stem02cBuildCADGraph:            1400,
		iocontracts.Stem03bConstructTaskDefinitions: 0,
		iocontracts.Stem04RenderPromptAndChoices:    0,
	})

	err := reconcile(Input{RunDir: runDir}, iocontracts.ReleaseTable{}, nil)
	if err == nil || !strings.Contains(err.Error(), "failure reconciliation at 01d-normalize-programs") {
		t.Fatalf("reconcile error = %v, want a reconciliation failure at 01d", err)
	}
}
