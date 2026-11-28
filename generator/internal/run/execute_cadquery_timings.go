package run

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// writeExecuteCadqueryTimings merges this pass's rows into the run-level timing
// table. A later pass replaces a row for the same program.
func (e *environment) writeExecuteCadqueryTimings(rows []iocontracts.RuntimeTimingRow) error {
	if len(rows) == 0 {
		return nil
	}
	path := filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), "timings.parquet")
	existing, err := shared.ReadParquetIfExists[iocontracts.RuntimeTimingRow](path)
	if err != nil {
		return fmt.Errorf("02b: read timing table: %w", err)
	}
	merged := make(map[string]iocontracts.RuntimeTimingRow, len(existing)+len(rows))
	for _, row := range existing {
		merged[row.ProgramSHA256] = row
	}
	for _, row := range rows {
		merged[row.ProgramSHA256] = row
	}
	ordered := make([]iocontracts.RuntimeTimingRow, 0, len(merged))
	for _, row := range merged {
		ordered = append(ordered, row)
	}
	slices.SortFunc(ordered, func(left, right iocontracts.RuntimeTimingRow) int {
		return strings.Compare(left.ProgramSHA256, right.ProgramSHA256)
	})
	identity := shared.ArtifactIdentity{
		Name:          "02b-execution-timings",
		SchemaVersion: "cadqa-02b-timing-v1",
		Inputs: map[string]string{
			"pipeline_stage": string(iocontracts.Stem02bExecuteCadQuery),
			"run_id":         e.manifest.RunID,
		},
	}
	if err := shared.WriteParquetAtomic(path, identity, ordered); err != nil {
		return fmt.Errorf("02b: write timing table: %w", err)
	}
	return nil
}
