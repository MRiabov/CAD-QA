package validate_and_export_release

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestReleaseChecksOverPoolRun evaluates the production check policy over a real
// release and logs every row. It is the P0-W6b pool verification: run state is
// repository-external, so it skips without CADQA_W6B_RUN_DIR. The assertion is
// structural (every listed check produces a row, rows are sorted); whether a
// row passes is data, and an enforced miss is named in the log for the owner's
// known-miss decision.
//
//	CADQA_W6B_RUN_DIR=/path/to/run0007 \
//	  (cd generator && go test -count=1 \
//	    ./internal/stages/05-validate-and-export-release/ \
//	    -run TestReleaseChecksOverPoolRun -v)
func TestReleaseChecksOverPoolRun(t *testing.T) {
	runDir := os.Getenv("CADQA_W6B_RUN_DIR")
	if runDir == "" {
		t.Skip("CADQA_W6B_RUN_DIR is not set; skipping the release check pass")
	}
	releaseDir, err := filepath.EvalSymlinks(filepath.Join(runDir, "release", "current"))
	if err != nil {
		t.Fatalf("resolve release/current: %v", err)
	}
	table, err := shared.ReadParquet[iocontracts.ReleaseRow](filepath.Join(releaseDir, "release.parquet"))
	if err != nil {
		t.Fatalf("read release table: %v", err)
	}
	support, err := shared.ReadParquet[iocontracts.TaskReasoningStepSupportRow](filepath.Join(runDir, "03a-allocate-task-quotas", "support", "support.parquet"))
	if err != nil {
		t.Fatalf("read support table: %v", err)
	}
	set, err := shared.ScanPipelineStageParts(runDir, iocontracts.Stem02cBuildCADGraph)
	if err != nil {
		t.Fatalf("scan 02c parts: %v", err)
	}
	var completeness []iocontracts.GraphCompletenessReport
	for _, part := range set.SuccessParts {
		rows, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(part, "completeness.parquet"))
		if err != nil {
			t.Fatalf("read completeness from %s: %v", part, err)
		}
		completeness = append(completeness, rows...)
	}
	runManifest, err := shared.ReadRunManifest(runDir)
	if err != nil {
		t.Fatalf("read run manifest: %v", err)
	}
	balance, err := shared.LoadBalancePolicy(filepath.Join(configRoot(t), "config", "balance.yaml"))
	if err != nil {
		t.Fatalf("load balance policy: %v", err)
	}
	policy, err := shared.LoadCheckPolicy(filepath.Join(configRoot(t), "config", "release-checks.yaml"))
	if err != nil {
		t.Fatalf("load check policy: %v", err)
	}

	// Evaluate with every disposition reported so the rows survive an enforced
	// miss; the production disposition is copied back from the policy map. The
	// slice is cloned, because assigning the policy struct alone would alias the
	// same backing array and silently change the production dispositions too.
	debugPolicy := policy
	debugPolicy.Checks = append([]shared.ReleaseCheck(nil), policy.Checks...)
	for index := range debugPolicy.Checks {
		debugPolicy.Checks[index].Disposition = shared.CheckDispositionReported
	}
	evaluation, err := EvaluateChecks(CheckInput{
		Table:        table,
		Support:      support,
		Scope:        runManifest.ImplementationScope,
		Balance:      balance,
		Policy:       debugPolicy,
		Completeness: completeness,
	})
	if err != nil {
		t.Fatalf("evaluate checks: %v", err)
	}
	enforced := map[string]shared.CheckDisposition{}
	for _, check := range policy.Checks {
		enforced[check.ID] = check.Disposition
	}
	seen := map[string]int{}
	misses := 0
	for _, row := range evaluation.Checks {
		seen[row.CheckID]++
		if row.Outcome == iocontracts.CheckOutcomeMiss && enforced[row.CheckID] == shared.CheckDispositionEnforced {
			misses++
			t.Logf("enforced miss: %s at %s value %q count=%s denominator=%s detail=%s",
				row.CheckID, row.Scope, row.Value, intText(row.Count), intText(row.Denominator), row.Detail)
		}
	}
	for _, check := range policy.Checks {
		if seen[check.ID] == 0 {
			t.Errorf("check %s produced no report row", check.ID)
		}
	}
	for index := 1; index < len(evaluation.Checks); index++ {
		previous := evaluation.Checks[index-1]
		current := evaluation.Checks[index]
		if previous.CheckID > current.CheckID ||
			(previous.CheckID == current.CheckID && previous.Scope > current.Scope) ||
			(previous.CheckID == current.CheckID && previous.Scope == current.Scope && previous.Value > current.Value) {
			t.Errorf("report rows are not sorted at index %d: %+v before %+v", index, previous, current)
		}
	}
	t.Logf("release tasks: %d, support rows: %d, completeness reports: %d, report rows: %d, enforced misses: %d",
		len(table), len(support), len(completeness), len(evaluation.Checks), misses)
}

func intText(value *int) string {
	if value == nil {
		return "null"
	}
	return strconv.Itoa(*value)
}
