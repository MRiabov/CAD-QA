package construct_task_definitions

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestWriteDeficitLedger pins the 03b ledger document: the pass replaces the
// entries, keeps the decisions an earlier controller wrote, and increments the
// update sequence so a reader can tell the revisions apart.
func TestWriteDeficitLedger(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "deficit-ledger.json")
	detail := iocontracts.DetailConstructionBudget
	class := iocontracts.DeficitConstruction
	family := "family-a"
	entries := []iocontracts.DeficitEntry{{
		QuotaTarget:              iocontracts.QuotaTargetRef{TaskReasoningStepCount: 4, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: "face"},
		CadevolveProgramFamilyID: &family,
		AcceptedCount:            2,
		RejectedCount:            3,
		RemainingCount:           1,
		DeficitClass:             &class,
		AllocationDetail:         &detail,
		RejectionCounts:          map[string]int{"no_cover": 3},
		AttemptCount:             5,
	}}
	input := Input{Plan: iocontracts.TaskQuotaPlan{PlanVersion: 3}, LedgerPath: path}
	if err := writeDeficitLedger(input, entries); err != nil {
		t.Fatalf("write ledger: %v", err)
	}
	first, err := readLedgerForTest(t, path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if first.PlanVersion != 3 || first.UpdateSequence != 1 {
		t.Fatalf("ledger version/sequence = %d/%d, want 3/1", first.PlanVersion, first.UpdateSequence)
	}
	if len(first.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(first.Entries))
	}
	entry := first.Entries[0]
	if entry.AcceptedCount != 2 || entry.RejectedCount != 3 || entry.AttemptCount != 5 {
		t.Fatalf("entry counts = %+v", entry)
	}
	if entry.CadevolveProgramFamilyID == nil || *entry.CadevolveProgramFamilyID != family {
		t.Fatalf("entry family = %v, want %q", entry.CadevolveProgramFamilyID, family)
	}

	// A same-version rewrite keeps the controller's decision; a replan drops it.
	first.Decisions = []iocontracts.DeficitDecision{{
		DecisionKind: iocontracts.DecisionNoRequest,
		QuotaTarget:  entry.QuotaTarget,
		DeficitClass: iocontracts.DeficitConstruction,
		Note:         "constructor fix",
	}}
	if err := shared.WriteJSONAtomic(path, first); err != nil {
		t.Fatalf("seed decision: %v", err)
	}
	if err := writeDeficitLedger(input, entries); err != nil {
		t.Fatalf("rewrite same version: %v", err)
	}
	sameVersion, err := readLedgerForTest(t, path)
	if err != nil {
		t.Fatalf("read same-version ledger: %v", err)
	}
	if len(sameVersion.Decisions) != 1 || sameVersion.Decisions[0].Note != "constructor fix" {
		t.Fatalf("same-version decisions were not preserved: %+v", sameVersion.Decisions)
	}
	if err := writeDeficitLedger(Input{Plan: iocontracts.TaskQuotaPlan{PlanVersion: 4}, LedgerPath: path}, entries); err != nil {
		t.Fatalf("replan ledger: %v", err)
	}
	second, err := readLedgerForTest(t, path)
	if err != nil {
		t.Fatalf("read replanned ledger: %v", err)
	}
	if second.PlanVersion != 4 || second.UpdateSequence != 3 {
		t.Fatalf("replanned version/sequence = %d/%d, want 4/3", second.PlanVersion, second.UpdateSequence)
	}
	if len(second.Decisions) != 0 {
		t.Fatalf("a replan kept stale decisions: %+v", second.Decisions)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove ledger: %v", err)
	}
	if err := writeDeficitLedger(input, nil); err != nil {
		t.Fatalf("write empty ledger: %v", err)
	}
	empty, err := readLedgerForTest(t, path)
	if err != nil {
		t.Fatalf("read empty ledger: %v", err)
	}
	if empty.Entries == nil || len(empty.Entries) != 0 {
		t.Fatalf("empty ledger entries = %v, want an empty list", empty.Entries)
	}
}

func readLedgerForTest(t *testing.T, path string) (iocontracts.DeficitLedger, error) {
	t.Helper()
	var ledger iocontracts.DeficitLedger
	if err := shared.ReadJSONFile(path, &ledger); err != nil {
		return iocontracts.DeficitLedger{}, err
	}
	return ledger, nil
}
