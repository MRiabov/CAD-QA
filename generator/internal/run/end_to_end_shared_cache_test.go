package run

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// assertCachedReleaseMatches pins the shared-cache contract for the walking
// skeleton. The 03b unit key includes the harvest demand, so a sample that
// needs a deficit replan can recompute 03b and change the selected set. The
// heavy 02b parts are the cache-hit evidence; every release row the cache-hit
// run does render must be the original definition.
func assertCachedReleaseMatches(t *testing.T, original []iocontracts.ReleaseRow, cachedRunDir string) {
	t.Helper()
	cachedReleaseRows, err := shared.ReadParquet[iocontracts.ReleaseRow](
		filepath.Join(cachedRunDir, "release", "current", "release.parquet"),
	)
	if err != nil {
		t.Fatalf("read cache-hit release: %v", err)
	}
	if len(cachedReleaseRows) == 0 {
		t.Fatalf("the cache-hit run exported no task")
	}
	originalByTask := map[string]iocontracts.ReleaseRow{}
	for _, row := range original {
		originalByTask[row.TaskID] = row
	}
	for _, row := range cachedReleaseRows {
		originalRow, ok := originalByTask[row.TaskID]
		if !ok {
			t.Fatalf("the cache-hit run constructed task %s the original run did not", row.TaskID)
		}
		if originalRow.DefinitionSHA256 != row.DefinitionSHA256 ||
			originalRow.AnswerSHA256 != row.AnswerSHA256 ||
			originalRow.PromptSHA256 != row.PromptSHA256 {
			t.Fatalf("task %s changed across the shared cache", row.TaskID)
		}
	}
}
