package construct_task_definitions

import "testing"

// TestCanonicalFailureDetailKeepsShortcutResistanceStable pins the failure
// merge. A program's shortcut-resistance rejections vary by dependency count
// and reason but share one dedupe key, so the detail must not vary; otherwise a
// later plan revision writes a conflicting row and 05 blocks the export
// (failure-record.md#dedupe-key).
func TestCanonicalFailureDetailKeepsShortcutResistanceStable(t *testing.T) {
	unknown := canonicalFailureDetail(
		"shortcut_resistance",
		"verdict=unknown count=0 topology=false reason=state_unresolved",
	)
	failed := canonicalFailureDetail(
		"shortcut_resistance",
		"verdict=fail count=2 topology=false reason=below_min_without_topology",
	)
	if unknown != failed {
		t.Fatalf("shortcut_resistance details differ: %q vs %q", unknown, failed)
	}
	if unknown == "" {
		t.Fatal("shortcut_resistance has no canonical detail")
	}
}
