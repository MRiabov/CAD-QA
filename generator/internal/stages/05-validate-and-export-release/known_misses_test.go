package validate_and_export_release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadKnownMisses copies the decision and rejects an incomplete or measured
// entry. The measured counts are the report's, never the file's.
func TestLoadKnownMisses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "known-misses.json")
	document := `{"known_misses":[{"check_id":"release_task_count","scope":"release","value":"","reason":"pool is smaller than the target","owner":"owner"}]}`
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatalf("write known misses: %v", err)
	}
	known, err := LoadKnownMisses(path)
	if err != nil {
		t.Fatalf("load known misses: %v", err)
	}
	if len(known) != 1 {
		t.Fatalf("known = %d, want 1", len(known))
	}
	if known[0].Reason != "pool is smaller than the target" || known[0].Owner != "owner" {
		t.Fatalf("decision was not copied: %+v", known[0])
	}

	for name, body := range map[string]string{
		"missing reason": `{"known_misses":[{"check_id":"release_task_count","scope":"release","owner":"owner"}]}`,
		"missing owner":  `{"known_misses":[{"check_id":"release_task_count","scope":"release","reason":"why"}]}`,
		"measured count": `{"known_misses":[{"check_id":"release_task_count","scope":"release","reason":"why","owner":"owner","count":3}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			bad := filepath.Join(t.TempDir(), "known-misses.json")
			if err := os.WriteFile(bad, []byte(body), 0o644); err != nil {
				t.Fatalf("write known misses: %v", err)
			}
			if _, err := LoadKnownMisses(bad); err == nil {
				t.Fatal("incomplete known miss was accepted")
			} else if name == "missing reason" && !strings.Contains(err.Error(), "reason") {
				t.Fatalf("error does not name reason: %v", err)
			}
		})
	}
}
