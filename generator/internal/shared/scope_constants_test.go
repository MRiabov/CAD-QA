package shared

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func scopeConstantsPath(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "config", "scope-constants.yaml")
}

func TestLoadScopeConstants(t *testing.T) {
	document, version, hash, err := LoadScopeConstants(scopeConstantsPath(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if version != 5 {
		t.Fatalf("version = %d, want the committed revision 5", version)
	}
	if hash == "" {
		t.Fatalf("file hash is empty")
	}
	if document.ImplementationScope != "p0" {
		t.Fatalf("implementation_scope = %q, want p0", document.ImplementationScope)
	}
	maxStateEntities, err := document.MaxStateEntities()
	if err != nil || maxStateEntities != 2100 {
		t.Fatalf("max_state_entities = %d, %v, want the measured 2100", maxStateEntities, err)
	}
	maxAnchorClassSize, err := document.MaxAnchorClassSize()
	if err != nil || maxAnchorClassSize != 8 {
		t.Fatalf("max_anchor_class_size = %d, %v, want 8", maxAnchorClassSize, err)
	}
	probeGrid, err := document.ProbeGridMM()
	if err != nil || probeGrid != 0.1 {
		t.Fatalf("probe_grid_mm = %v, %v, want 0.1", probeGrid, err)
	}
	attempts, err := document.ProbeAttemptLimit()
	if err != nil || attempts != 32 {
		t.Fatalf("probe_attempt_limit = %d, %v, want 32", attempts, err)
	}
}

func TestLoadScopeConstantsRejectsUnknownField(t *testing.T) {
	path := writeScopeConstants(t, `
schema_version: 1
version: 1
implementation_scope: p0
measured_from:
  program_pool_sha256: null
  program_count: 0
  measured_at: null
constants:
  max_state_entities:
    value: 500
    source: contract_default
    distribution: null
    surprise: 1
`)
	if _, _, _, err := LoadScopeConstants(path); err == nil {
		t.Fatalf("unknown constant field was accepted")
	}
}

func TestLoadScopeConstantsRejectsAMissingConstant(t *testing.T) {
	path := writeScopeConstants(t, `
schema_version: 1
version: 1
implementation_scope: p0
measured_from:
  program_pool_sha256: null
  program_count: 0
  measured_at: null
constants:
  max_state_entities:
    value: 500
    source: contract_default
    distribution: null
`)
	if _, _, _, err := LoadScopeConstants(path); err == nil || !strings.Contains(err.Error(), "constants has 1 entries") {
		t.Fatalf("missing constant error = %v", err)
	}
}

func TestScopeConstantEntryRejectsDefaultWithDistribution(t *testing.T) {
	entry := ScopeConstantEntry{
		Value:      500,
		Provenance: "contract_default",
		Distribution: &ScopeConstantDistribution{
			Statistic:  "max",
			SampleSize: 3,
			Minimum:    "1",
			Maximum:    "3",
			SHA256:     "abc",
		},
	}
	if err := entry.validate(ScopeMeasuredFrom{}); err == nil || !strings.Contains(err.Error(), "null distribution") {
		t.Fatalf("default with a distribution error = %v", err)
	}
}

func TestScopeConstantEntryRejectsMeasuredWithoutPool(t *testing.T) {
	entry := ScopeConstantEntry{
		Value:      500,
		Provenance: "measured",
		Distribution: &ScopeConstantDistribution{
			Statistic:  "max",
			SampleSize: 3,
			Minimum:    "1",
			Maximum:    "3",
			SHA256:     "abc",
		},
	}
	if err := entry.validate(ScopeMeasuredFrom{}); err == nil || !strings.Contains(err.Error(), "program_pool_sha256") {
		t.Fatalf("measured without a pool error = %v", err)
	}
}

func TestScopeConstantIntegerRejectsAFraction(t *testing.T) {
	document := ScopeConstants{Constants: map[string]ScopeConstantEntry{
		"max_state_entities": {Value: "1.5", Provenance: "contract_default"},
	}}
	if _, err := document.MaxStateEntities(); err == nil {
		t.Fatalf("a fractional max_state_entities was accepted")
	}
}

func writeScopeConstants(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scope-constants.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write scope constants: %v", err)
	}
	return path
}
