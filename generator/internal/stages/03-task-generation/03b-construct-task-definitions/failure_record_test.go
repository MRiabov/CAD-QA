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

// TestCanonicalFailureDetailKeepsChoiceSetShortcutStable pins the same merge
// rule for the coordinate shortcut. The same program can reject a last clue on
// centroid_x, centroid_y, and centroid_z across plan revisions, but those rows
// share one dedupe key, so the detail must not name the coordinate.
func TestCanonicalFailureDetailKeepsChoiceSetShortcutStable(t *testing.T) {
	x := canonicalFailureDetail(
		"choice_set_shortcut",
		"an identity choice description prints every candidate's centroid, so the last clue's property predicate on centroid_x is readable from the choices",
	)
	y := canonicalFailureDetail(
		"choice_set_shortcut",
		"an identity choice description prints every candidate's centroid, so the last clue's property predicate on centroid_y is readable from the choices",
	)
	z := canonicalFailureDetail(
		"choice_set_shortcut",
		"an identity choice description prints every candidate's centroid, so the last clue's property predicate on centroid_z is readable from the choices",
	)
	if x != y || y != z {
		t.Fatalf("choice_set_shortcut details differ: %q vs %q vs %q", x, y, z)
	}
	if x == "" {
		t.Fatal("choice_set_shortcut has no canonical detail")
	}
}
