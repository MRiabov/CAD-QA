package run

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Status prints one run's state. It takes no lock and is safe while a run is
// active.
func Status(ctx context.Context, runDir string, output io.Writer) error {
	_ = ctx
	manifest, err := shared.ReadRunManifest(runDir)
	if err != nil {
		return &BlockedError{Message: err.Error()}
	}
	fmt.Fprintf(output, "run_id: %s\n", manifest.RunID)
	fmt.Fprintf(output, "run_number: %d\n", manifest.RunNumber)
	fmt.Fprintf(output, "scope: %s\n", manifest.ImplementationScope)
	fmt.Fprintf(output, "external_dataset_revision: %s\n", manifest.ExternalDataset.Revision)

	writer := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "pipeline stage\tstate\tparts\tunits_or_rows\tfailures")
	releaseID := ""
	for _, pipelineStage := range iocontracts.SelectableStages {
		marker, err := shared.ReadPipelineStageMarker(runDir, pipelineStage)
		if err != nil {
			return &BlockedError{Message: err.Error()}
		}
		if marker != nil {
			if release, ok := marker.Outputs["release_id"]; ok {
				releaseID = release
			}
			fmt.Fprintf(writer, "%s\tcomplete\t%d\t%d\t%d\n", pipelineStage, marker.PartCount, marker.RowCount, marker.FailureCount)
			continue
		}
		set, err := shared.ScanPipelineStageParts(runDir, pipelineStage)
		if err != nil {
			return &BlockedError{Message: err.Error()}
		}
		if len(set.SuccessParts) == 0 && len(set.FailureParts) == 0 {
			fmt.Fprintf(writer, "%s\tmissing\t0\t0\t0\n", pipelineStage)
			continue
		}
		var rows, failures int64
		for _, part := range set.SuccessParts {
			count, err := shared.CountParquetRows(part)
			if err != nil {
				return &BlockedError{Message: err.Error()}
			}
			// An in-part failure table is part of the failure partition, not
			// the success row count.
			if shared.PartHasFailureTable(part) {
				failureRows, err := shared.CountParquetRows(filepath.Join(part, shared.FailureTableName))
				if err != nil {
					return &BlockedError{Message: err.Error()}
				}
				count -= failureRows
			}
			rows += count
		}
		for _, part := range set.FailureParts {
			count, err := shared.CountParquetRows(part)
			if err != nil {
				return &BlockedError{Message: err.Error()}
			}
			failures += count
		}
		fmt.Fprintf(writer, "%s\tpartial\t%d\t%d\t%d\n", pipelineStage, len(set.SuccessParts), rows, failures)
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	if releaseID != "" {
		fmt.Fprintf(output, "release_id: %s\n", releaseID)
	}
	return nil
}

// List prints the runs under a runs root, sorted by run number.
func List(ctx context.Context, runsRoot string, output io.Writer) error {
	_ = ctx
	entries, err := os.ReadDir(runsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &BlockedError{Message: fmt.Sprintf("scan runs root %s: %v", runsRoot, err)}
	}
	invalid := false
	for _, entry := range entries {
		if !entry.IsDir() || !runDirectoryPattern.MatchString(entry.Name()) {
			continue
		}
		dir := filepath.Join(runsRoot, entry.Name())
		manifest, err := shared.ReadRunManifest(dir)
		if err != nil {
			fmt.Fprintf(output, "%s\tinvalid\t%s\n", entry.Name(), err)
			invalid = true
			continue
		}
		number, err := shared.RunNumberFromDirectory(entry.Name())
		if err != nil || number != manifest.RunNumber {
			fmt.Fprintf(output, "%s\tinvalid\trun_number mismatch\n", entry.Name())
			invalid = true
			continue
		}
		fmt.Fprintf(
			output,
			"%s\t%s\t%s\t%s\t%s\t%s\n",
			entry.Name(),
			manifest.RunID,
			manifest.ImplementationScope,
			manifest.ExternalDataset.Revision,
			runState(dir),
			releaseID(dir),
		)
	}
	if invalid {
		return &BlockedError{Message: "one or more run directories are invalid"}
	}
	return nil
}

func runState(runDir string) string {
	marker, err := shared.ReadPipelineStageMarker(runDir, iocontracts.Stem05ValidateAndExportRelease)
	if err != nil {
		return "invalid"
	}
	if marker != nil {
		return "complete"
	}
	return "partial"
}

func releaseID(runDir string) string {
	marker, err := shared.ReadPipelineStageMarker(runDir, iocontracts.Stem05ValidateAndExportRelease)
	if err != nil || marker == nil {
		return ""
	}
	return marker.Outputs["release_id"]
}
