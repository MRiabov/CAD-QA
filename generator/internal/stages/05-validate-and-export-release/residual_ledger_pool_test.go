package validate_and_export_release

import (
	"os"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestResidualLedgerFromToolReadsInGo reads a ledger the Python tool wrote. The
// tool and `05` are separate languages with separate Parquet writers, so the
// schema agreement is not implied by the tool's own tests. The run directory is
// repository-external state, so the test skips unless the ledger path is set.
//
//	go test ./internal/stages/05-validate-and-export-release \
//	  -run TestResidualLedgerFromToolReadsInGo \
//	  -args ...
//
// with CADQA_W3C_RESIDUAL_LEDGER naming the ledger.
func TestResidualLedgerFromToolReadsInGo(t *testing.T) {
	path := os.Getenv("CADQA_W3C_RESIDUAL_LEDGER")
	if path == "" {
		t.Skip("CADQA_W3C_RESIDUAL_LEDGER is not set; skipping the residual ledger")
	}
	rows, err := shared.ReadParquet[iocontracts.ResidualLedgerRow](path)
	if err != nil {
		t.Fatalf("read residual ledger: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("residual ledger has no rows")
	}
	sampleSize := rows[0].SampleSize
	runID := rows[0].RunID
	releaseID := rows[0].ReleaseID
	if sampleSize != len(rows) {
		t.Fatalf("sample_size = %d, rows = %d", sampleSize, len(rows))
	}
	seen := map[int]bool{}
	for _, row := range rows {
		if row.RunID != runID || row.ReleaseID != releaseID {
			t.Fatalf("row %s carries another run or release", row.ProgramID)
		}
		if seen[row.DrawIndex] {
			t.Fatalf("draw index %d repeats", row.DrawIndex)
		}
		seen[row.DrawIndex] = true
		if row.Status != iocontracts.ResidualMatch && row.Status != iocontracts.ResidualMismatch {
			t.Fatalf("row %s has status %q", row.ProgramID, row.Status)
		}
		if row.Status == iocontracts.ResidualMismatch && len(row.MismatchKinds) == 0 {
			t.Fatalf("mismatch row %s names no kind", row.ProgramID)
		}
		if row.Status == iocontracts.ResidualMatch && len(row.MismatchKinds) != 0 {
			t.Fatalf("match row %s names a mismatch kind", row.ProgramID)
		}
		if row.SampleKind != iocontracts.ResidualSample && row.SampleKind != iocontracts.ResidualCensus {
			t.Fatalf("row %s has sample kind %q", row.ProgramID, row.SampleKind)
		}
	}
	t.Logf("rows: %d, mismatches: %d", len(rows), countMismatches(rows))
}

func countMismatches(rows []iocontracts.ResidualLedgerRow) int {
	count := 0
	for _, row := range rows {
		if row.Status == iocontracts.ResidualMismatch {
			count++
		}
	}
	return count
}
