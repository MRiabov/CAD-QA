package run

import (
	"path/filepath"
	"testing"
)

func TestDefaultRunOptionsUseP1(t *testing.T) {
	options := defaultRunOptions().normalized()
	if options.Scope != ScopeP1 {
		t.Fatalf("default scope = %q, want %q", options.Scope, ScopeP1)
	}
	if want := filepath.Join("generator", "config", "p1", "balance.yaml"); options.Balance != want {
		t.Fatalf("default balance = %q, want %q", options.Balance, want)
	}
	if want := filepath.Join("generator", "config", "p1", "scope-constants.yaml"); options.ScopeConstants != want {
		t.Fatalf("default scope constants = %q, want %q", options.ScopeConstants, want)
	}
}

func TestNormalizedKeepsP0PolicyFiles(t *testing.T) {
	options := RunOptions{Scope: ScopeP0}.normalized()
	if want := filepath.Join("generator", "config", "p0", "balance.yaml"); options.Balance != want {
		t.Fatalf("p0 balance = %q, want %q", options.Balance, want)
	}
	if want := filepath.Join("generator", "config", "scope-constants.yaml"); options.ScopeConstants != want {
		t.Fatalf("p0 scope constants = %q, want %q", options.ScopeConstants, want)
	}
}
