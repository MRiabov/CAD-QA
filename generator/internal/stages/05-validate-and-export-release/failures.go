package validate_and_export_release

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// mergeFailures reads every per-pipeline stage failure partition, merges duplicates by
// failure_id, sums occurrence_count, and sorts deterministically.
func mergeFailures(paths []string) ([]shared.FailureRecord, error) {
	var records []shared.FailureRecord
	for _, path := range paths {
		rows, err := shared.ReadParquet[shared.FailureRecord](path)
		if err != nil {
			return nil, fmt.Errorf("read failure partition %s: %w", path, err)
		}
		records = append(records, rows...)
	}
	for _, record := range records {
		if err := record.Validate(); err != nil {
			return nil, fmt.Errorf("failure record %s: %w", record.FailureID, err)
		}
	}
	merged, err := shared.MergeFailureRecords(records)
	if err != nil {
		return nil, err
	}
	return merged, nil
}
